package localagent

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	goagentembedded "github.com/sakullla/nginx-reverse-emby/go-agent/embedded"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

const localTunnelPKIStorageIdentity = "agent"

// TunnelPKIService is the public-only in-process boundary used by the
// embedded agent. It deliberately carries no bootstrap token, control token,
// endpoint private key, or vault key reference.
type TunnelPKIService interface {
	SecuritySnapshot(context.Context, string, *storage.PKISecurityAcknowledgement) (storage.PKISecuritySnapshot, error)
	EnrollLocal(context.Context, service.PKILocalEnrollRequest) (service.PKILocalEnrollmentReply, error)
	PrepareRelayListeners(context.Context, string, []storage.RelayListener) ([]storage.RelayListener, error)
}

type tunnelCredentialStore interface {
	PrepareEnrollment(context.Context, goagentembedded.PKIEnrollmentSpec) (goagentembedded.PKIPendingEnrollment, error)
	RejectPendingEnrollment(string, string, string) error
	ActivateCredential(context.Context, goagentembedded.PKIActivateRequest) (goagentembedded.PKICredentialMetadata, error)
	ActivateRegistrationCredential(context.Context, goagentembedded.PKIActivateRequest) (goagentembedded.PKICredentialMetadata, error)
	LoadActiveCredential(string) (goagentembedded.PKICredentialMetadata, error)
	ApplySecuritySnapshot(goagentembedded.PKISecuritySnapshot) (goagentembedded.PKISecurityState, error)
	SecurityAcknowledgement(string) (goagentembedded.PKISecurityAcknowledgement, error)
}

var (
	_ TunnelPKIService      = (*service.DegradedPKIService)(nil)
	_ tunnelCredentialStore = (*goagentembedded.CredentialStore)(nil)
)

// ConfigureTunnelPKI keeps the stable degraded proxy rather than a concrete
// runtime instance, so supervisor promotion is observed without rebuilding
// the embedded agent. Configuration fails if an adapter erased the embedded
// credential facade.
func (r *Runtime) ConfigureTunnelPKI(pki TunnelPKIService) error {
	if r == nil || pki == nil {
		return errors.New("embedded tunnel PKI service is required")
	}
	if r.credentials == nil {
		return errors.New("embedded tunnel credential store is unavailable")
	}
	if strings.TrimSpace(r.agentID) == "" {
		return errors.New("embedded local agent identity is unavailable")
	}
	if r.source != nil {
		r.source.SetTunnelPKI(pki)
	}
	r.pkiMu.Lock()
	r.tunnelPKI = pki
	r.pkiMu.Unlock()
	return nil
}

func (r *Runtime) tunnelPKIConfigured() bool {
	if r == nil {
		return false
	}
	r.pkiMu.RLock()
	defer r.pkiMu.RUnlock()
	return r.tunnelPKI != nil && r.credentials != nil
}

func (r *Runtime) runTunnelPKIReconciler(ctx context.Context) {
	interval := r.heartbeatInterval
	if interval <= 0 {
		interval = 30 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if err := r.ReconcileTunnelPKI(ctx); err != nil && ctx.Err() == nil {
			log.Printf("[local-agent] tunnel PKI reconciliation failed: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// ReconcileTunnelPKI advances public trust independently from ordinary local
// revision application, reuses a durable key/CSR after response loss, and
// consumes the constrained registration trust-reset path after an emergency
// CA replacement. PKI degradation does not stop the ordinary embedded runtime.
func (r *Runtime) ReconcileTunnelPKI(ctx context.Context) error {
	return r.reconcileTunnelPKI(ctx, "", 0)
}

// ForceRotateTunnelPKI performs the same durable reconciliation while forcing
// exactly one canonical identity to create a fresh key and certificate.
func (r *Runtime) ForceRotateTunnelPKI(ctx context.Context, identityID string, targetGeneration int64) error {
	identityID = strings.TrimSpace(identityID)
	if identityID == "" {
		return errors.New("forced embedded PKI identity is required")
	}
	return r.reconcileTunnelPKI(ctx, identityID, targetGeneration)
}

func (r *Runtime) reconcileTunnelPKI(ctx context.Context, forcedIdentityID string, targetGeneration int64) error {
	if r == nil {
		return errors.New("embedded runtime is required")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	r.pkiReconcileMu.Lock()
	defer r.pkiReconcileMu.Unlock()

	r.pkiMu.RLock()
	pki := r.tunnelPKI
	credentials := r.credentials
	r.pkiMu.RUnlock()
	if pki == nil || credentials == nil {
		return errors.New("embedded tunnel PKI is not configured")
	}

	var acknowledgement *storage.PKISecurityAcknowledgement
	activeForAck, activeForAckErr := credentials.LoadActiveCredential(localTunnelPKIStorageIdentity)
	if activeForAckErr == nil && activeForAck.Manifest.Expectation.AgentID == r.agentID &&
		activeForAck.Manifest.Expectation.Kind == storage.PKIIdentityKindAgent &&
		activeForAck.Manifest.Expectation.Purpose == storage.PKICertificatePurposeClient {
		if activeAck, err := credentials.SecurityAcknowledgement(localTunnelPKIStorageIdentity); err == nil {
			converted := toStoragePKIAcknowledgement(activeAck)
			acknowledgement = &converted
		} else if !errors.Is(err, goagentembedded.ErrPKIActiveCredential) &&
			!errors.Is(err, goagentembedded.ErrPKICredentialInvalid) &&
			!errors.Is(err, goagentembedded.ErrPKISecurityInvalid) {
			return fmt.Errorf("load embedded PKI acknowledgement: %w", err)
		}
	} else if activeForAckErr != nil && !errors.Is(activeForAckErr, goagentembedded.ErrPKIActiveCredential) &&
		!errors.Is(activeForAckErr, goagentembedded.ErrPKICredentialInvalid) {
		return fmt.Errorf("load embedded tunnel credential for acknowledgement: %w", activeForAckErr)
	}

	snapshot, err := pki.SecuritySnapshot(ctx, r.agentID, acknowledgement)
	if err != nil {
		return fmt.Errorf("load canonical embedded PKI snapshot: %w", err)
	}
	if strings.TrimSpace(snapshot.PKIDomainID) == "" {
		return errors.New("canonical embedded PKI snapshot has no domain")
	}
	embeddedSnapshot := toEmbeddedPKISnapshot(snapshot)
	var targetAgentGeneration int64
	registrationTrustReset := false
	if _, err := credentials.ApplySecuritySnapshot(embeddedSnapshot); err != nil {
		switch {
		case errors.Is(err, goagentembedded.ErrPKIActivationCommitted):
			// The durable pointer already references this public snapshot.
		case errors.Is(err, goagentembedded.ErrPKISecurityInvalid):
			// Only registration activation may authorize the narrowly bounded
			// same-epoch emergency trust reset. Continue with a fresh CSR.
			registrationTrustReset = true
		default:
			return fmt.Errorf("apply embedded PKI snapshot: %w", err)
		}
	}

	if !registrationTrustReset {
		active, activeErr := credentials.LoadActiveCredential(localTunnelPKIStorageIdentity)
		forceAgent := activeErr == nil && forcedIdentityID != "" &&
			strings.TrimSpace(active.Manifest.Credential.IdentityID) == forcedIdentityID
		if forceAgent {
			forcedIdentityID = ""
			targetAgentGeneration = targetGeneration
		}
		if activeErr == nil && !forceAgent && !localTunnelCredentialNeedsEnrollment(active, embeddedSnapshot, r.agentID, r.currentTime()) {
			return r.reconcileTunnelPKIListeners(ctx, pki, credentials, snapshot, embeddedSnapshot, forcedIdentityID, targetGeneration)
		}
		if activeErr != nil && !errors.Is(activeErr, goagentembedded.ErrPKIActiveCredential) &&
			!errors.Is(activeErr, goagentembedded.ErrPKICredentialInvalid) {
			return fmt.Errorf("load embedded tunnel credential: %w", activeErr)
		}
	}

	profile, err := goagentembedded.PKIEnrollmentKeyProfile(embeddedSnapshot, targetAgentGeneration)
	if err != nil {
		return fmt.Errorf("select embedded tunnel enrollment profile: %w", err)
	}
	pending, err := credentials.PrepareEnrollment(ctx, goagentembedded.PKIEnrollmentSpec{
		StorageIdentity: localTunnelPKIStorageIdentity,
		DomainID:        snapshot.PKIDomainID,
		AgentID:         r.agentID,
		Kind:            storage.PKIIdentityKindAgent,
		Purpose:         storage.PKICertificatePurposeClient,
		KeyProfile:      profile,
	})
	if err != nil {
		return fmt.Errorf("prepare embedded tunnel enrollment: %w", err)
	}
	if pending.DomainID != snapshot.PKIDomainID || pending.AgentID != r.agentID ||
		pending.Request.Kind != storage.PKIIdentityKindAgent ||
		pending.Request.Purpose != storage.PKICertificatePurposeClient {
		return errors.New("embedded tunnel enrollment owner changed")
	}

	reply, err := pki.EnrollLocal(ctx, service.PKILocalEnrollRequest{
		RequestID: pending.Request.RequestID,
		Kind:      pending.Request.Kind, ListenerID: pending.Request.ListenerID,
		Purpose: pending.Request.Purpose, CSRPEM: pending.Request.CSRPEM,
		DNSNames: pending.Request.DNSNames, IPAddresses: pending.Request.IPAddresses,
	})
	if err != nil {
		if code := localTunnelEnrollmentRejectionCode(err); code != "" {
			rejectErr := credentials.RejectPendingEnrollment(localTunnelPKIStorageIdentity, pending.Request.RequestID, code)
			return errors.Join(fmt.Errorf("enroll embedded tunnel credential: %w", err), rejectErr)
		}
		return fmt.Errorf("enroll embedded tunnel credential: %w", err)
	}

	replySnapshot := toEmbeddedPKISnapshot(reply.SecuritySnapshot)
	_, err = credentials.ActivateRegistrationCredential(ctx, goagentembedded.PKIActivateRequest{
		StorageIdentity: localTunnelPKIStorageIdentity,
		RequestID:       pending.Request.RequestID,
		Credential:      toEmbeddedPKICredential(reply.TunnelCredential),
		Security:        replySnapshot,
		Expectation: goagentembedded.PKICredentialExpectation{
			DomainID: reply.SecuritySnapshot.PKIDomainID, AgentID: r.agentID,
			Kind: pending.Request.Kind, ListenerID: pending.Request.ListenerID,
			Purpose: pending.Request.Purpose, DNSNames: pending.Request.DNSNames,
			IPAddresses: pending.Request.IPAddresses,
		},
	})
	if err != nil {
		if errors.Is(err, goagentembedded.ErrPKIActivationCommitted) {
			return fmt.Errorf("activate embedded tunnel credential: %w", err)
		}
		if errors.Is(err, goagentembedded.ErrPKICredentialInvalid) || errors.Is(err, goagentembedded.ErrPKISecurityInvalid) {
			rejectErr := credentials.RejectPendingEnrollment(localTunnelPKIStorageIdentity, pending.Request.RequestID, "activation_invalid")
			return errors.Join(fmt.Errorf("activate embedded tunnel credential: %w", err), rejectErr)
		}
		return fmt.Errorf("activate embedded tunnel credential: %w", err)
	}

	activeAck, err := credentials.SecurityAcknowledgement(localTunnelPKIStorageIdentity)
	if err != nil {
		return fmt.Errorf("load activated embedded PKI acknowledgement: %w", err)
	}
	convertedAck := toStoragePKIAcknowledgement(activeAck)
	if _, err := pki.SecuritySnapshot(ctx, r.agentID, &convertedAck); err != nil {
		return fmt.Errorf("acknowledge activated embedded PKI snapshot: %w", err)
	}
	if strings.TrimSpace(reply.TunnelCredential.IdentityID) == forcedIdentityID {
		forcedIdentityID = ""
	}
	return r.reconcileTunnelPKIListeners(ctx, pki, credentials, reply.SecuritySnapshot, replySnapshot, forcedIdentityID, targetGeneration)
}

func (r *Runtime) reconcileTunnelPKIListeners(
	ctx context.Context,
	pki TunnelPKIService,
	credentials tunnelCredentialStore,
	security storage.PKISecuritySnapshot,
	embeddedSecurity goagentembedded.PKISecuritySnapshot,
	forcedIdentityID string,
	targetGeneration int64,
) error {
	if r == nil || r.source == nil || r.source.store == nil {
		if forcedIdentityID != "" {
			return fmt.Errorf("forced embedded PKI identity %q is not present in the local snapshot", forcedIdentityID)
		}
		return nil
	}
	var configuredListeners []storage.RelayListener
	var err error
	if r.credentialTargets != nil {
		configuredListeners, err = r.credentialTargets.LoadRelayListenerCredentialTargets(ctx, r.agentID)
	} else {
		var runtimeSnapshot storage.Snapshot
		runtimeSnapshot, err = r.source.store.LoadLocalSnapshot(ctx, r.agentID)
		configuredListeners = runtimeSnapshot.RelayListeners
	}
	if err != nil {
		return fmt.Errorf("load embedded relay listener credential targets: %w", err)
	}
	listeners, err := pki.PrepareRelayListeners(ctx, r.agentID, configuredListeners)
	if err != nil {
		return fmt.Errorf("project embedded relay PKI identities: %w", err)
	}
	for _, listener := range listeners {
		if strings.TrimSpace(listener.PKIIdentityID) == "" {
			if strings.EqualFold(strings.TrimSpace(listener.TLSMode), "pki_mtls") {
				return fmt.Errorf("relay listener %d has no canonical PKI identity", listener.ID)
			}
			continue
		}
		if listener.PKIIdentityState == storage.PKIIdentityStateRevoked {
			return fmt.Errorf("relay listener %d PKI identity is revoked", listener.ID)
		}
		if ownerAgentID := strings.TrimSpace(listener.AgentID); ownerAgentID != "" && ownerAgentID != r.agentID {
			// Referenced relay hops carry the owning listener's public PKI
			// projection for outbound verification. Only the owning execution
			// plane may create or rotate the corresponding server private key.
			continue
		}
		forceListener := forcedIdentityID != "" && strings.TrimSpace(listener.PKIIdentityID) == forcedIdentityID
		if forceListener {
			forcedIdentityID = ""
		}
		dnsNames, ipAddresses, err := localTunnelListenerSANs(listener)
		if err != nil {
			return fmt.Errorf("relay listener %d PKI names: %w", listener.ID, err)
		}
		storageIdentity := "listener-" + strconv.Itoa(listener.ID)
		active, activeErr := credentials.LoadActiveCredential(storageIdentity)
		if activeErr == nil && !forceListener && !localTunnelListenerCredentialNeedsEnrollment(
			active, embeddedSecurity, listener, dnsNames, ipAddresses, r.currentTime(),
		) {
			continue
		}
		if activeErr != nil && !errors.Is(activeErr, goagentembedded.ErrPKIActiveCredential) &&
			!errors.Is(activeErr, goagentembedded.ErrPKICredentialInvalid) {
			return fmt.Errorf("load relay listener %d tunnel credential: %w", listener.ID, activeErr)
		}
		var targetListenerGeneration int64
		if forceListener {
			targetListenerGeneration = targetGeneration
		}
		profile, err := goagentembedded.PKIEnrollmentKeyProfile(embeddedSecurity, targetListenerGeneration)
		if err != nil {
			return fmt.Errorf("select relay listener %d enrollment profile: %w", listener.ID, err)
		}
		pending, err := credentials.PrepareEnrollment(ctx, goagentembedded.PKIEnrollmentSpec{
			StorageIdentity: storageIdentity,
			DomainID:        security.PKIDomainID,
			AgentID:         r.agentID,
			Kind:            storage.PKIIdentityKindListener,
			ListenerID:      strconv.Itoa(listener.ID),
			Purpose:         storage.PKICertificatePurposeServer,
			KeyProfile:      profile,
			DNSNames:        dnsNames,
			IPAddresses:     ipAddresses,
		})
		if err != nil {
			return fmt.Errorf("prepare relay listener %d tunnel enrollment: %w", listener.ID, err)
		}
		if pending.StorageIdentity != storageIdentity || pending.DomainID != security.PKIDomainID ||
			pending.AgentID != r.agentID || pending.Request.Kind != storage.PKIIdentityKindListener ||
			pending.Request.ListenerID != strconv.Itoa(listener.ID) || pending.Request.Purpose != storage.PKICertificatePurposeServer {
			return fmt.Errorf("relay listener %d tunnel enrollment owner changed", listener.ID)
		}
		reply, err := pki.EnrollLocal(ctx, service.PKILocalEnrollRequest{
			RequestID: pending.Request.RequestID, Kind: pending.Request.Kind,
			ListenerID: pending.Request.ListenerID, Purpose: pending.Request.Purpose,
			CSRPEM: pending.Request.CSRPEM, DNSNames: pending.Request.DNSNames,
			IPAddresses: pending.Request.IPAddresses,
		})
		if err != nil {
			if code := localTunnelEnrollmentRejectionCode(err); code != "" {
				rejectErr := credentials.RejectPendingEnrollment(storageIdentity, pending.Request.RequestID, code)
				return errors.Join(fmt.Errorf("enroll relay listener %d tunnel credential: %w", listener.ID, err), rejectErr)
			}
			return fmt.Errorf("enroll relay listener %d tunnel credential: %w", listener.ID, err)
		}
		if reply.TunnelCredential.IdentityID != listener.PKIIdentityID {
			return fmt.Errorf("relay listener %d tunnel credential identity changed", listener.ID)
		}
		replySnapshot := toEmbeddedPKISnapshot(reply.SecuritySnapshot)
		_, err = credentials.ActivateCredential(ctx, goagentembedded.PKIActivateRequest{
			StorageIdentity: storageIdentity,
			RequestID:       pending.Request.RequestID,
			Credential:      toEmbeddedPKICredential(reply.TunnelCredential),
			Security:        replySnapshot,
			Expectation: goagentembedded.PKICredentialExpectation{
				DomainID: reply.SecuritySnapshot.PKIDomainID, AgentID: r.agentID,
				Kind: pending.Request.Kind, ListenerID: pending.Request.ListenerID,
				Purpose: pending.Request.Purpose, DNSNames: slices.Clone(pending.Request.DNSNames),
				IPAddresses: slices.Clone(pending.Request.IPAddresses),
			},
		})
		if err != nil {
			if errors.Is(err, goagentembedded.ErrPKICredentialInvalid) || errors.Is(err, goagentembedded.ErrPKISecurityInvalid) {
				rejectErr := credentials.RejectPendingEnrollment(storageIdentity, pending.Request.RequestID, "activation_invalid")
				return errors.Join(fmt.Errorf("activate relay listener %d tunnel credential: %w", listener.ID, err), rejectErr)
			}
			return fmt.Errorf("activate relay listener %d tunnel credential: %w", listener.ID, err)
		}
	}
	if forcedIdentityID != "" {
		return fmt.Errorf("forced embedded PKI identity %q is not owned by the local runtime", forcedIdentityID)
	}
	acknowledgement, err := r.embeddedPKIAcknowledgement(credentials, listeners)
	if err != nil {
		return err
	}
	if _, err := pki.SecuritySnapshot(ctx, r.agentID, &acknowledgement); err != nil {
		return fmt.Errorf("acknowledge active embedded relay listener credentials: %w", err)
	}
	return nil
}

func (r *Runtime) embeddedPKIAcknowledgement(
	credentials tunnelCredentialStore,
	listeners []storage.RelayListener,
) (storage.PKISecurityAcknowledgement, error) {
	activeAck, err := credentials.SecurityAcknowledgement(localTunnelPKIStorageIdentity)
	if err != nil {
		return storage.PKISecurityAcknowledgement{}, fmt.Errorf("load active embedded PKI acknowledgement: %w", err)
	}
	acknowledgement := toStoragePKIAcknowledgement(activeAck)
	for _, listener := range listeners {
		listenerID := strconv.Itoa(listener.ID)
		identityID := strings.TrimSpace(listener.PKIIdentityID)
		ownerAgentID := strings.TrimSpace(listener.AgentID)
		if listener.ID <= 0 || identityID == "" || ownerAgentID != "" && ownerAgentID != r.agentID {
			continue
		}
		active, err := credentials.LoadActiveCredential("listener-" + listenerID)
		if err != nil {
			if errors.Is(err, goagentembedded.ErrPKIActiveCredential) || errors.Is(err, goagentembedded.ErrPKICredentialInvalid) {
				continue
			}
			return storage.PKISecurityAcknowledgement{}, fmt.Errorf("load embedded relay listener %d active PKI acknowledgement: %w", listener.ID, err)
		}
		expectation := active.Manifest.Expectation
		credential := active.Manifest.Credential
		if active.Manifest.PKIDomainID != acknowledgement.PKIDomainID || expectation.DomainID != acknowledgement.PKIDomainID ||
			expectation.AgentID != r.agentID || expectation.Kind != storage.PKIIdentityKindListener ||
			expectation.ListenerID != listenerID || expectation.Purpose != storage.PKICertificatePurposeServer ||
			credential.IdentityID != identityID || credential.CertificateID == "" ||
			credential.Purpose != storage.PKICertificatePurposeServer || credential.CAGeneration <= 0 {
			continue
		}
		acknowledgement.ListenerCredentials = append(acknowledgement.ListenerCredentials, storage.PKIListenerCredentialAcknowledgement{
			ListenerID: listenerID, IdentityID: identityID,
			CertificateID: credential.CertificateID, CAGeneration: credential.CAGeneration,
		})
	}
	sort.Slice(acknowledgement.ListenerCredentials, func(left, right int) bool {
		if acknowledgement.ListenerCredentials[left].ListenerID != acknowledgement.ListenerCredentials[right].ListenerID {
			return acknowledgement.ListenerCredentials[left].ListenerID < acknowledgement.ListenerCredentials[right].ListenerID
		}
		return acknowledgement.ListenerCredentials[left].IdentityID < acknowledgement.ListenerCredentials[right].IdentityID
	})
	return acknowledgement, nil
}

func localTunnelListenerSANs(listener storage.RelayListener) ([]string, []string, error) {
	dnsSet := make(map[string]struct{})
	ipSet := make(map[string]struct{})
	hosts := append([]string{listener.PublicHost, listener.ListenHost}, listener.BindHosts...)
	for _, rawHost := range hosts {
		host := strings.Trim(strings.TrimSpace(rawHost), "[]")
		if host == "" {
			continue
		}
		if ip := net.ParseIP(host); ip != nil {
			if !ip.IsUnspecified() {
				ipSet[ip.String()] = struct{}{}
			}
			continue
		}
		dnsSet[strings.ToLower(strings.TrimSuffix(host, "."))] = struct{}{}
	}
	dnsNames := make([]string, 0, len(dnsSet))
	for value := range dnsSet {
		if value != "" {
			dnsNames = append(dnsNames, value)
		}
	}
	ipAddresses := make([]string, 0, len(ipSet))
	for value := range ipSet {
		ipAddresses = append(ipAddresses, value)
	}
	sort.Strings(dnsNames)
	sort.Strings(ipAddresses)
	if len(dnsNames) == 0 && len(ipAddresses) == 0 {
		return nil, nil, errors.New("no certificate endpoint is available")
	}
	return dnsNames, ipAddresses, nil
}

func localTunnelListenerCredentialNeedsEnrollment(
	active goagentembedded.PKICredentialMetadata,
	snapshot goagentembedded.PKISecuritySnapshot,
	listener storage.RelayListener,
	dnsNames []string,
	ipAddresses []string,
	now time.Time,
) bool {
	manifest := active.Manifest
	expectation := manifest.Expectation
	credential := manifest.Credential
	if manifest.PKIDomainID != snapshot.PKIDomainID || expectation.DomainID != snapshot.PKIDomainID ||
		expectation.AgentID != listener.AgentID || expectation.Kind != storage.PKIIdentityKindListener ||
		expectation.ListenerID != strconv.Itoa(listener.ID) || expectation.Purpose != storage.PKICertificatePurposeServer ||
		credential.IdentityID != listener.PKIIdentityID || credential.Purpose != storage.PKICertificatePurposeServer ||
		(listener.PKICertificateID != "" && credential.CertificateID != listener.PKICertificateID) ||
		!slices.Equal(expectation.DNSNames, dnsNames) || !slices.Equal(expectation.IPAddresses, ipAddresses) ||
		credential.NotBefore.IsZero() || credential.NotAfter.IsZero() || !credential.NotAfter.After(credential.NotBefore) {
		return true
	}
	lifetime := credential.NotAfter.Sub(credential.NotBefore)
	if !now.Before(credential.NotBefore.Add(lifetime * 2 / 3)) {
		return true
	}
	for _, root := range snapshot.TrustRoots {
		if root.Generation == credential.CAGeneration {
			return root.Status != "active" && root.Status != "prepared" || root.AuthorityID != credential.AuthorityID
		}
	}
	return true
}

func (r *Runtime) currentTime() time.Time {
	if r != nil && r.now != nil {
		return r.now().UTC()
	}
	return time.Now().UTC()
}

func localTunnelCredentialNeedsEnrollment(active goagentembedded.PKICredentialMetadata, snapshot goagentembedded.PKISecuritySnapshot, agentID string, now time.Time) bool {
	manifest := active.Manifest
	credential := manifest.Credential
	if manifest.Expectation.Kind != storage.PKIIdentityKindAgent ||
		manifest.Expectation.Purpose != storage.PKICertificatePurposeClient ||
		manifest.Expectation.AgentID != agentID ||
		manifest.PKIDomainID != snapshot.PKIDomainID || credential.NotBefore.IsZero() ||
		credential.NotAfter.IsZero() || !credential.NotAfter.After(credential.NotBefore) {
		return true
	}
	lifetime := credential.NotAfter.Sub(credential.NotBefore)
	if !now.Before(credential.NotBefore.Add(lifetime * 2 / 3)) {
		return true
	}
	for _, root := range snapshot.TrustRoots {
		if root.Generation == credential.CAGeneration {
			return root.Status != "active" && root.Status != "prepared" || root.AuthorityID != credential.AuthorityID
		}
	}
	return true
}

func localTunnelEnrollmentRejectionCode(err error) string {
	switch {
	case errors.Is(err, service.ErrPKIEnrollmentOwnerMismatch):
		return "owner_mismatch"
	case errors.Is(err, service.ErrPKIEnrollmentPublicKeyReuse):
		return "public_key_reuse"
	case errors.Is(err, service.ErrPKIEnrollmentCSR):
		return "invalid_csr"
	case errors.Is(err, service.ErrPKIEnrollmentRequest):
		return "invalid_request"
	default:
		return ""
	}
}

func toStoragePKIAcknowledgement(value goagentembedded.PKISecurityAcknowledgement) storage.PKISecurityAcknowledgement {
	acknowledgement := storage.PKISecurityAcknowledgement{
		FormatVersion: value.FormatVersion,
		PKIDomainID:   value.PKIDomainID, PKIEpoch: value.PKIEpoch,
		SecurityRevision: value.SecurityRevision, Full: value.Full,
		CertificateID:    value.CertificateID,
		TrustGenerations: slices.Clone(value.TrustGenerations),
	}
	for _, listener := range value.ListenerCredentials {
		acknowledgement.ListenerCredentials = append(acknowledgement.ListenerCredentials, storage.PKIListenerCredentialAcknowledgement{
			ListenerID: listener.ListenerID, IdentityID: listener.IdentityID,
			CertificateID: listener.CertificateID, CAGeneration: listener.CAGeneration,
		})
	}
	return acknowledgement
}

func toEmbeddedPKISnapshot(value storage.PKISecuritySnapshot) goagentembedded.PKISecuritySnapshot {
	roots := make([]goagentembedded.PKITrustRoot, 0, len(value.TrustRoots))
	for _, root := range value.TrustRoots {
		roots = append(roots, goagentembedded.PKITrustRoot{
			AuthorityID: root.AuthorityID, Generation: root.Generation, Status: root.Status,
			CertificatePEM: root.CertificatePEM, FingerprintSHA256: root.FingerprintSHA256,
			NotBefore: root.NotBefore, NotAfter: root.NotAfter,
			RetireDeadline: root.RetireDeadline,
		})
	}
	snapshot := goagentembedded.PKISecuritySnapshot{
		FormatVersion: value.FormatVersion,
		PKIDomainID:   value.PKIDomainID, PKIEpoch: value.PKIEpoch,
		SecurityRevision: value.SecurityRevision, Full: value.Full, IssuedAt: value.IssuedAt,
		TrustRoots:         roots,
		RevokedIdentityIDs: slices.Clone(value.RevokedIdentityIDs),
		RevokedSerials:     slices.Clone(value.RevokedSerials),
		SignerGeneration:   value.SignerGeneration,
		Signature:          append([]byte(nil), value.Signature...),
	}
	if value.MigrationProof != nil {
		snapshot.MigrationProof = &goagentembedded.PKISnapshotMigrationProof{
			SignerGeneration: value.MigrationProof.SignerGeneration,
			Signature:        append([]byte(nil), value.MigrationProof.Signature...),
		}
	}
	return snapshot
}

func toEmbeddedPKICredential(value storage.PKITunnelCredential) goagentembedded.PKITunnelCredential {
	return goagentembedded.PKITunnelCredential{
		IdentityID: value.IdentityID, CertificateID: value.CertificateID, Purpose: value.Purpose,
		CertificatePEM: value.CertificatePEM, PublicKeyFingerprint: value.PublicKeyFingerprint,
		AuthorityID: value.AuthorityID, CAGeneration: value.CAGeneration,
		NotBefore: value.NotBefore, NotAfter: value.NotAfter,
	}
}
