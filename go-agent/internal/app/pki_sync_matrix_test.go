//go:build !integration

package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/control"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	modulepki "github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/pki"
)

type fakeRemotePKIStore struct {
	pending            []modulepki.PendingEnrollment
	staged             map[string]modulepki.StagedRegistration
	stagedPending      map[string]modulepki.PendingEnrollment
	loadStagedErr      error
	stagedActivations  []string
	acknowledgement    model.PKISecurityAcknowledgement
	acknowledgementErr error
	appliedSecurity    []model.PKISecuritySnapshot
	credentialRequests []modulepki.ActivateRequest
	credentialErr      error
	security           modulepki.SecurityState
	securityErr        error
	active             map[string]modulepki.CredentialMetadata
	activeErr          error
	preparedSpecs      []modulepki.EnrollmentSpec
	prepareErr         error
	rejected           []fakeRejectedEnrollment
	rejectErr          error
	rejectAfterCommit  bool
	renewal            map[string]modulepki.RenewalState
	renewalErr         error
	saveRenewalErrors  []error
	savedRenewal       []modulepki.RenewalState
	events             []string
}

type fakeRejectedEnrollment struct {
	storageIdentity string
	requestID       string
	code            string
}

type fakeAppRevisionSyncClient struct {
	pull model.RevisionPull
}

func (c *fakeAppRevisionSyncClient) PullRevision(context.Context) (model.RevisionPull, error) {
	return c.pull, nil
}

func (c *fakeAppRevisionSyncClient) StartRevision(context.Context, model.RevisionStart) error {
	return nil
}

func (c *fakeAppRevisionSyncClient) ReportRevision(context.Context, model.RevisionReport) error {
	return nil
}

func (s *fakeRemotePKIStore) PendingEnrollments() ([]modulepki.PendingEnrollment, error) {
	result := make([]modulepki.PendingEnrollment, len(s.pending))
	for i := range s.pending {
		result[i] = clonePendingEnrollment(s.pending[i])
	}
	return result, nil
}

func (s *fakeRemotePKIStore) PrepareEnrollment(_ context.Context, spec modulepki.EnrollmentSpec) (modulepki.PendingEnrollment, error) {
	s.preparedSpecs = append(s.preparedSpecs, spec)
	if s.prepareErr != nil {
		return modulepki.PendingEnrollment{}, s.prepareErr
	}
	pending := testPendingEnrollment(spec.StorageIdentity, fmt.Sprintf("renewal-%d", len(s.preparedSpecs)), spec.Kind)
	pending.DomainID = spec.DomainID
	pending.AgentID = spec.AgentID
	pending.Request.ListenerID = spec.ListenerID
	pending.Request.Purpose = spec.Purpose
	pending.Request.DNSNames = append([]string(nil), spec.DNSNames...)
	pending.Request.IPAddresses = append([]string(nil), spec.IPAddresses...)
	s.pending = append(s.pending, pending)
	return clonePendingEnrollment(pending), nil
}

func (s *fakeRemotePKIStore) LoadStagedRegistration(storageIdentity string) (modulepki.StagedRegistration, modulepki.PendingEnrollment, error) {
	if s.loadStagedErr != nil {
		return modulepki.StagedRegistration{}, modulepki.PendingEnrollment{}, s.loadStagedErr
	}
	staged, ok := s.staged[storageIdentity]
	if !ok {
		return modulepki.StagedRegistration{}, modulepki.PendingEnrollment{}, modulepki.ErrStagedRegistrationNotFound
	}
	return staged, clonePendingEnrollment(s.stagedPending[storageIdentity]), nil
}

func (s *fakeRemotePKIStore) ActivateStagedRegistration(_ context.Context, storageIdentity string) (modulepki.CredentialMetadata, error) {
	s.stagedActivations = append(s.stagedActivations, storageIdentity)
	staged := s.staged[storageIdentity]
	pending := s.stagedPending[storageIdentity]
	credential := staged.TunnelCredential
	if credential.IdentityID == "" {
		credential.IdentityID = "identity-" + staged.AgentID
	}
	if credential.CertificateID == "" {
		credential.CertificateID = "certificate-" + staged.AgentID
	}
	if credential.NotBefore.IsZero() {
		credential.NotBefore = time.Now().UTC().Add(-time.Hour)
	}
	if credential.NotAfter.IsZero() {
		credential.NotAfter = time.Now().UTC().Add(365 * 24 * time.Hour)
	}
	active := modulepki.CredentialMetadata{
		Manifest: modulepki.CredentialManifest{
			Credential: credential, PKIDomainID: staged.SecuritySnapshot.PKIDomainID,
			Expectation: modulepki.CredentialExpectation{
				DomainID: staged.SecuritySnapshot.PKIDomainID, AgentID: staged.AgentID,
				Kind: pending.Request.Kind, Purpose: pending.Request.Purpose,
			},
		},
		Security: staged.SecuritySnapshot,
	}
	if s.active == nil {
		s.active = make(map[string]modulepki.CredentialMetadata)
	}
	s.active[storageIdentity] = active
	s.security = modulepki.SecurityState{Snapshot: staged.SecuritySnapshot}
	s.activeErr = nil
	remaining := s.pending[:0]
	for _, pending := range s.pending {
		if pending.StorageIdentity != storageIdentity {
			remaining = append(remaining, pending)
		}
	}
	s.pending = remaining
	return active, nil
}

func (s *fakeRemotePKIStore) LoadActiveCredential(storageIdentity string) (modulepki.CredentialMetadata, error) {
	if s.activeErr != nil {
		return modulepki.CredentialMetadata{}, s.activeErr
	}
	active, ok := s.active[storageIdentity]
	if !ok || active.Manifest.Credential.CertificateID == "" {
		return modulepki.CredentialMetadata{}, modulepki.ErrActiveCredential
	}
	return active, nil
}

func (s *fakeRemotePKIStore) LoadSecuritySnapshot() (modulepki.SecurityState, error) {
	if s.securityErr != nil {
		return modulepki.SecurityState{}, s.securityErr
	}
	if s.security.Snapshot.PKIDomainID == "" {
		return modulepki.SecurityState{}, modulepki.ErrSecurityInvalid
	}
	return s.security, nil
}

func (s *fakeRemotePKIStore) SecurityAcknowledgement(storageIdentity string) (model.PKISecurityAcknowledgement, error) {
	if s.acknowledgementErr != nil {
		return model.PKISecurityAcknowledgement{}, s.acknowledgementErr
	}
	active, err := s.LoadActiveCredential(storageIdentity)
	if err != nil {
		return model.PKISecurityAcknowledgement{}, err
	}
	security, err := s.LoadSecuritySnapshot()
	if err != nil {
		return model.PKISecurityAcknowledgement{}, err
	}
	certificateID := active.Manifest.Credential.CertificateID
	if s.acknowledgement.CertificateID != "" && s.acknowledgement.CertificateID != certificateID {
		return model.PKISecurityAcknowledgement{}, modulepki.ErrCredentialInvalid
	}
	trustGenerations := make([]int64, 0, len(security.Snapshot.TrustRoots))
	for _, root := range security.Snapshot.TrustRoots {
		trustGenerations = append(trustGenerations, root.Generation)
	}
	slices.Sort(trustGenerations)
	return model.PKISecurityAcknowledgement{
		PKIDomainID: security.Snapshot.PKIDomainID, PKIEpoch: security.Snapshot.PKIEpoch,
		SecurityRevision: security.Snapshot.SecurityRevision, Full: security.Snapshot.Full,
		CertificateID: certificateID, TrustGenerations: trustGenerations,
	}, nil
}

func (s *fakeRemotePKIStore) ApplySecuritySnapshot(snapshot model.PKISecuritySnapshot) (modulepki.SecurityState, error) {
	s.appliedSecurity = append(s.appliedSecurity, snapshot)
	s.security = modulepki.SecurityState{Snapshot: snapshot}
	return s.security, nil
}

func (s *fakeRemotePKIStore) ActivateCredential(_ context.Context, request modulepki.ActivateRequest) (modulepki.CredentialMetadata, error) {
	s.credentialRequests = append(s.credentialRequests, request)
	if s.credentialErr != nil {
		return modulepki.CredentialMetadata{}, s.credentialErr
	}
	credential := request.Credential
	if credential.NotBefore.IsZero() {
		credential.NotBefore = time.Now().UTC().Add(-time.Hour)
	}
	if credential.NotAfter.IsZero() {
		credential.NotAfter = time.Now().UTC().Add(365 * 24 * time.Hour)
	}
	if s.active == nil {
		s.active = make(map[string]modulepki.CredentialMetadata)
	}
	active := modulepki.CredentialMetadata{
		Manifest: modulepki.CredentialManifest{
			Credential: credential, PKIDomainID: request.Security.PKIDomainID, Expectation: request.Expectation,
		},
		Security: request.Security,
	}
	s.active[request.StorageIdentity] = active
	remaining := s.pending[:0]
	for _, pending := range s.pending {
		if pending.StorageIdentity != request.StorageIdentity || pending.Request.RequestID != request.RequestID {
			remaining = append(remaining, pending)
		}
	}
	s.pending = remaining
	return active, nil
}

func (s *fakeRemotePKIStore) RejectPendingEnrollment(storageIdentity, requestID, code string) error {
	s.events = append(s.events, "reject:"+requestID+":"+code)
	if s.rejectErr != nil && !s.rejectAfterCommit {
		return s.rejectErr
	}
	for _, rejected := range s.rejected {
		if rejected.storageIdentity == storageIdentity && rejected.requestID == requestID {
			if rejected.code == code {
				return nil
			}
			return modulepki.ErrPendingConflict
		}
	}
	remaining := s.pending[:0]
	found := false
	for _, pending := range s.pending {
		if pending.StorageIdentity == storageIdentity && pending.Request.RequestID == requestID {
			found = true
			continue
		}
		remaining = append(remaining, pending)
	}
	if !found {
		return modulepki.ErrPendingNotFound
	}
	s.pending = remaining
	s.rejected = append(s.rejected, fakeRejectedEnrollment{storageIdentity: storageIdentity, requestID: requestID, code: code})
	return s.rejectErr
}

func (s *fakeRemotePKIStore) LoadRenewalState(storageIdentity string) (modulepki.RenewalState, error) {
	if s.renewalErr != nil {
		return modulepki.RenewalState{}, s.renewalErr
	}
	state, ok := s.renewal[storageIdentity]
	if !ok {
		return modulepki.RenewalState{}, modulepki.ErrRenewalStateNotFound
	}
	return state, nil
}

func (s *fakeRemotePKIStore) SaveRenewalState(storageIdentity string, state modulepki.RenewalState) (modulepki.RenewalState, error) {
	s.events = append(s.events, "save:"+state.PendingRejectionRequestID+":"+state.PendingRejectionCode)
	if s.renewalErr != nil {
		return modulepki.RenewalState{}, s.renewalErr
	}
	if len(s.saveRenewalErrors) != 0 {
		err := s.saveRenewalErrors[0]
		s.saveRenewalErrors = s.saveRenewalErrors[1:]
		if err != nil {
			return modulepki.RenewalState{}, err
		}
	}
	if s.renewal == nil {
		s.renewal = make(map[string]modulepki.RenewalState)
	}
	state.Version = 1
	state.UpdatedAt = time.Now().UTC()
	s.renewal[storageIdentity] = state
	s.savedRenewal = append(s.savedRenewal, state)
	return state, nil
}

func TestRelaySecuritySyncPrefetchesNewListenerCredentialBeforeRevisionPull(t *testing.T) {
	now := time.Date(2026, 8, 2, 12, 0, 0, 0, time.UTC)
	security := model.PKISecuritySnapshot{
		PKIDomainID: "domain-1", PKIEpoch: 1, SecurityRevision: 4, Full: true, IssuedAt: now,
		TrustRoots: []model.PKITrustRoot{{AuthorityID: "authority-1", Generation: 3, Status: "active"}},
	}
	store := &fakeRemotePKIStore{
		active: map[string]modulepki.CredentialMetadata{
			remoteAgentPKIStorageIdentity: testAgentCredentialMetadata("agent-1", "agent-certificate", now.Add(-time.Hour), now.Add(90*24*time.Hour)),
		},
		security: modulepki.SecurityState{Snapshot: security},
	}
	handler := newRemotePKIHeartbeatHandler(store, "agent-1")
	handler.now = func() time.Time { return now }
	listener := model.RelayListener{
		ID: 71, AgentID: "agent-1", ListenHost: "0.0.0.0", BindHosts: []string{"0.0.0.0", "192.0.2.71"},
		PublicHost: "relay.example.test", Enabled: true, TLSMode: "pki_mtls",
		PKIIdentityID: "listener-identity-71", PKIIdentityState: "enrollment_required",
	}
	calls := 0
	delegate := syncClientFunc(func(ctx context.Context, _ SyncRequest) (Snapshot, error) {
		calls++
		heartbeat, err := handler.PrepareHeartbeat(ctx)
		if err != nil {
			return Snapshot{}, err
		}
		reply := control.PKIHeartbeatReply{Security: &security}
		for _, request := range heartbeat.EnrollmentRequests {
			if request.Kind != model.PKIIdentityKindListener {
				continue
			}
			reply.Credentials = append(reply.Credentials, model.PKIControlCredential{
				RequestID: request.RequestID,
				Credential: model.PKITunnelCredential{
					IdentityID: listener.PKIIdentityID, CertificateID: "listener-certificate-71",
					AuthorityID: "authority-1", CAGeneration: 3, Purpose: model.PKICertificatePurposeServer,
					NotBefore: now.Add(-time.Hour), NotAfter: now.Add(90 * 24 * time.Hour),
				},
			})
		}
		if err := handler.ApplyHeartbeat(ctx, reply); err != nil {
			return Snapshot{}, err
		}
		if calls < 3 {
			return Snapshot{RelayListeners: []model.RelayListener{}}, nil
		}
		visible := listener
		visible.PKIIdentityState = "active"
		return Snapshot{RelayListeners: []model.RelayListener{visible}}, nil
	})
	base := &relaySecuritySyncClient{delegate: delegate, pki: handler}
	revisionSnapshot := model.Snapshot{RelayListeners: []model.RelayListener{listener}}
	client := &relaySecurityRevisionSyncClient{
		relaySecuritySyncClient: base,
		revision:                &fakeAppRevisionSyncClient{pull: model.RevisionPull{HasUpdate: true, Snapshot: &revisionSnapshot}},
	}

	if _, err := client.Sync(t.Context(), SyncRequest{}); err != nil {
		t.Fatalf("Sync() error = %v", err)
	}
	if calls != 1 {
		t.Fatalf("fail-closed heartbeat calls before revision pull = %d, want 1", calls)
	}
	pull, err := client.PullRevision(t.Context())
	if err != nil || pull.HasUpdate {
		t.Fatalf("PullRevision(fail closed) = %+v, error = %v", pull, err)
	}
	if calls != 2 || len(store.preparedSpecs) != 1 || len(store.credentialRequests) != 1 {
		t.Fatalf("listener prefetch calls=%d specs=%+v activations=%+v", calls, store.preparedSpecs, store.credentialRequests)
	}
	active, err := store.LoadActiveCredential("listener-71")
	if err != nil || active.Manifest.Credential.IdentityID != listener.PKIIdentityID {
		t.Fatalf("prefetched listener credential = %+v, error = %v", active, err)
	}
	if _, err := client.Sync(t.Context(), SyncRequest{}); err != nil {
		t.Fatalf("Sync(restored heartbeat) error = %v", err)
	}
	pull, err = client.PullRevision(t.Context())
	if err != nil || !pull.HasUpdate || pull.Snapshot == nil {
		t.Fatalf("PullRevision(restored) = %+v, error = %v", pull, err)
	}
	if calls != 3 {
		t.Fatalf("restored heartbeat calls = %d, want 3", calls)
	}
}

func TestRemotePKIHeartbeatKeepsOrdinarySyncAvailableWhenDegradedAndRejectsUnrequestedResponses(t *testing.T) {
	pending := testPendingEnrollment("agent", "request-agent", model.PKIIdentityKindAgent)
	store := &fakeRemotePKIStore{
		pending:            []modulepki.PendingEnrollment{pending},
		acknowledgementErr: modulepki.ErrActiveCredential,
	}
	handler := newRemotePKIHeartbeatHandler(store, "agent-1")
	if _, err := handler.PrepareHeartbeat(t.Context()); err != nil {
		t.Fatalf("PrepareHeartbeat() error = %v", err)
	}
	security := model.PKISecuritySnapshot{PKIDomainID: "domain-1", PKIEpoch: 2, SecurityRevision: 8, Full: true}
	err := handler.ApplyHeartbeat(t.Context(), control.PKIHeartbeatReply{
		Security: &security,
		Credentials: []model.PKIControlCredential{{
			RequestID: "request-agent", Credential: model.PKITunnelCredential{CertificateID: "certificate-degraded"},
		}},
		Status: &model.PKIControlStatus{
			Status: "degraded", Code: "runtime_unavailable", RecoveryHint: "retry ordinary control sync",
		},
	})
	if err != nil {
		t.Fatalf("ApplyHeartbeat(degraded) error = %v", err)
	}
	if len(store.appliedSecurity) != 1 {
		t.Fatal("degraded heartbeat did not retain its valid security update")
	}
	if len(store.credentialRequests) != 0 {
		t.Fatal("degraded heartbeat activated a credential")
	}
	replayed, err := handler.PrepareHeartbeat(t.Context())
	if err != nil || len(replayed.EnrollmentRequests) != 1 || replayed.EnrollmentRequests[0].RequestID != "request-agent" {
		t.Fatalf("degraded heartbeat did not preserve replayable enrollment: state=%+v error=%v", replayed, err)
	}

	err = handler.ApplyHeartbeat(t.Context(), control.PKIHeartbeatReply{
		Security: &security,
		Credentials: []model.PKIControlCredential{{
			RequestID: "unsolicited", Credential: model.PKITunnelCredential{CertificateID: "certificate-2"},
		}},
	})
	if !errors.Is(err, modulepki.ErrPendingConflict) {
		t.Fatalf("ApplyHeartbeat(unsolicited) error = %v", err)
	}
}

func testAgentCredentialMetadata(agentID, certificateID string, notBefore, notAfter time.Time) modulepki.CredentialMetadata {
	credential := model.PKITunnelCredential{
		IdentityID: "identity-" + agentID, CertificateID: certificateID,
		PublicKeyFingerprint: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		AuthorityID:          "authority-1", CAGeneration: 3,
		Purpose: model.PKICertificatePurposeClient, NotBefore: notBefore, NotAfter: notAfter,
	}
	return modulepki.CredentialMetadata{
		Manifest: modulepki.CredentialManifest{
			Credential: credential, PKIDomainID: "domain-1",
			Expectation: modulepki.CredentialExpectation{
				DomainID: "domain-1", AgentID: agentID, Kind: model.PKIIdentityKindAgent,
				Purpose: model.PKICertificatePurposeClient,
			},
		},
	}
}

func testPendingEnrollment(storageIdentity, requestID, kind string) modulepki.PendingEnrollment {
	return modulepki.PendingEnrollment{
		StorageIdentity: storageIdentity,
		Request: model.PKIEnrollmentRequest{
			RequestID: requestID, Kind: kind, Purpose: model.PKICertificatePurposeClient, CSRPEM: "PUBLIC CSR",
		},
	}
}
