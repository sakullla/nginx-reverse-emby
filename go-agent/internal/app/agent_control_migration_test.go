package app

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/control"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	modulepki "github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/pki"
	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/controltunnel"
	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/pkicrypto"
)

const (
	migrationTestDomain    = "migration.test"
	migrationTestAgentID   = "migration-agent"
	migrationTestToken     = "migration-test-private-agent-token"
	migrationRegisterToken = "migration-test-one-time-token"
)

type agentMigrationFixture struct {
	pki            model.PKISecuritySnapshot
	authority      *x509.Certificate
	signer         crypto.Signer
	offer, strict  pkicrypto.SignedControlMigration
	baseURL        string
	legacyAllowed  atomic.Bool
	checkAllowed   atomic.Bool
	notice         atomic.Pointer[pkicrypto.SignedControlMigration]
	legacyCount    atomic.Int32
	innerCount     atomic.Int32
	bootstrapCount atomic.Int32
	serial         atomic.Int64
	listener       *controltunnel.Listener
	taskHello      chan struct{}
	connections    atomic.Int32
	rejectConn     atomic.Int32
	holdRevision   atomic.Bool
	heldRevision   chan int32
}

type migrationFixtureConnID struct{}

func TestAgentMigrationAdoptsOriginalAddressAndResumesStrict(t *testing.T) {
	if testing.Short() {
		t.Skip("uses real HTTP and mutually authenticated TLS")
	}
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 35*time.Second)
	defer cancel()
	fixture := newAgentMigrationFixture(t)
	cfg := Config{DataDir: t.TempDir(), MasterURL: fixture.baseURL, AgentID: migrationTestAgentID, AgentToken: migrationTestToken}
	fixture.seedCredential(t, cfg.DataDir)
	application, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer application.Close()

	sync := func() control.Snapshot {
		t.Helper()
		snapshot, err := application.syncClient.Sync(ctx, control.SyncRequest{RevisionMode: true})
		if err != nil {
			t.Fatal(err)
		}
		return snapshot
	}
	fixture.notice.Store(&fixture.strict)
	sync()
	if application.controlTransportMode() != pkicrypto.TransportCompat {
		t.Fatal("legacy heartbeat activated strict policy")
	}
	fixture.notice.Store(&fixture.offer)
	sync()
	if _, found, err := pkicrypto.LoadAgentControlMigration(cfg.DataDir); err != nil || found {
		t.Fatalf("unconfirmed control probe persisted adoption: found=%v err=%v", found, err)
	}
	fixture.checkAllowed.Store(true)
	acknowledgements := 0
	var innerAtAcknowledgement int32
	snapshot, err := application.syncClient.Sync(ctx, control.SyncRequest{
		RevisionMode: true, PluginLogs: []model.PluginRuntimeLogReport{{}},
		PluginLogsAcknowledged: func() error {
			acknowledgements++
			innerAtAcknowledgement = fixture.innerCount.Load()
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	wantPackage := fixture.baseURL[:len(fixture.baseURL)-len("/panel-api")] + "/api/public/agent-assets/next"
	if snapshot.Revision != 2 || snapshot.DesiredVersion != "next" || snapshot.VersionPackage == nil ||
		snapshot.VersionPackage.URL != wantPackage || snapshot.VersionPackage.SHA256 != fmt.Sprintf("%064d", 2) || fixture.innerCount.Load() != 1 {
		t.Fatalf("cutover heartbeat used the superseded business reply: %+v", snapshot)
	}
	if acknowledgements != 1 || innerAtAcknowledgement != 1 {
		t.Fatalf("log acknowledgements = %d at inner heartbeat %d", acknowledgements, innerAtAcknowledgement)
	}
	state, found, err := pkicrypto.LoadAgentControlMigration(cfg.DataDir)
	if err != nil || !found || !state.MatchesEndpoint(cfg.AgentID, cfg.MasterURL) {
		t.Fatalf("verified carrier was not persisted: %+v, found=%v, err=%v", state, found, err)
	}
	fixture.notice.Store(&fixture.strict)
	fixture.legacyAllowed.Store(false)
	snapshot = sync()
	if application.controlTransportMode() != pkicrypto.TransportStrict || fixture.innerCount.Load() != 2 {
		t.Fatal("first inner heartbeat did not activate strict policy")
	}
	if got := snapshot.VersionPackage.URL; got != wantPackage {
		t.Errorf("public package URL = %q, want %q", got, wantPackage)
	}
	if _, err := application.syncClient.(*control.SyncClient).PullRevision(ctx); err != nil {
		t.Fatalf("revision pull did not survive the control cutover: %v", err)
	}
	taskCtx, cancelTask := context.WithTimeout(ctx, 6*time.Second)
	defer cancelTask()
	taskDone := make(chan error, 1)
	go func() { taskDone <- application.taskClient.Run(taskCtx) }()
	select {
	case <-fixture.taskHello:
		cancelTask()
	case <-taskCtx.Done():
		t.Fatal("task stream did not reconnect over the adopted control tunnel")
	}
	if err := <-taskDone; err != nil {
		t.Fatal(err)
	}

	if err := CheckAgentControl(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	restarted, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer restarted.Close()
	restartedMigration := restarted.remotePKIHeartbeat.controlMigration
	if restarted.controlTransportMode() != pkicrypto.TransportStrict || !restartedMigration.adopted.Load() {
		t.Fatal("restart lost the adopted route or strict floor")
	}
	if _, err := restarted.syncClient.Sync(ctx, control.SyncRequest{RevisionMode: true}); err != nil {
		t.Fatal(err)
	}
	if got := fixture.legacyCount.Load(); got != 3 {
		t.Fatalf("unexpected legacy requests after adoption: %d", got)
	}
}

func TestAgentMigrationRetriesReadableAdoptionAfterPersistenceError(t *testing.T) {
	if testing.Short() {
		t.Skip("uses real HTTP and mutually authenticated TLS")
	}
	t.Parallel()
	fixture := newAgentMigrationFixture(t)
	fixture.notice.Store(&fixture.offer)
	fixture.checkAllowed.Store(true)
	cfg := Config{DataDir: t.TempDir(), MasterURL: fixture.baseURL, AgentID: migrationTestAgentID, AgentToken: migrationTestToken}
	fixture.seedCredential(t, cfg.DataDir)
	application, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer application.Close()
	migration := application.remotePKIHeartbeat.controlMigration
	persist, reconnect := migration.persist, migration.reconnect
	attempts, reconnects := 0, 0
	migration.persist = func(root, endpoint string, verified pkicrypto.VerifiedControlMigration) error {
		attempts++
		if err := persist(root, endpoint, verified); err != nil {
			return err
		}
		if attempts == 1 {
			return errors.New("injected failure after the migration file became readable")
		}
		return nil
	}
	migration.reconnect = func() {
		reconnects++
		reconnect()
	}
	request := control.SyncRequest{RevisionMode: true}
	first, err := application.syncClient.Sync(t.Context(), request)
	if err != nil || first.DesiredVersion != "legacy" || migration.adopted.Load() || reconnects != 0 || fixture.innerCount.Load() != 0 {
		t.Fatalf("unconfirmed publication changed the route: version=%q adopted=%t reconnects=%d inner=%d err=%v",
			first.DesiredVersion, migration.adopted.Load(), reconnects, fixture.innerCount.Load(), err)
	}
	if state, found, err := pkicrypto.LoadAgentControlMigration(cfg.DataDir); err != nil || !found || !state.MatchesEndpoint(cfg.AgentID, cfg.MasterURL) {
		t.Fatalf("test did not produce a readable migration file: %+v, %t, %v", state, found, err)
	}
	second, err := application.syncClient.Sync(t.Context(), request)
	if err != nil || second.DesiredVersion != "next" || !migration.adopted.Load() || attempts != 2 || reconnects != 1 ||
		fixture.legacyCount.Load() != 2 || fixture.innerCount.Load() != 1 {
		t.Fatalf("successful persistence retry did not switch routes: version=%q attempts=%d reconnects=%d legacy=%d inner=%d err=%v",
			second.DesiredVersion, attempts, reconnects, fixture.legacyCount.Load(), fixture.innerCount.Load(), err)
	}
}

func TestAgentMigrationRetiresTunnelAfterUnauthorizedHeartbeat(t *testing.T) {
	if testing.Short() {
		t.Skip("uses real multiplexed HTTP/2 over mutually authenticated TLS")
	}
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	fixture := newAgentMigrationFixture(t)
	fixture.notice.Store(&fixture.offer)
	fixture.checkAllowed.Store(true)
	cfg := Config{DataDir: t.TempDir(), MasterURL: fixture.baseURL, AgentID: migrationTestAgentID, AgentToken: migrationTestToken}
	fixture.seedCredential(t, cfg.DataDir)
	application, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer application.Close()
	syncClient := application.syncClient.(*control.SyncClient)
	request := control.SyncRequest{RevisionMode: true}
	if _, err := syncClient.Sync(ctx, request); err != nil {
		t.Fatal(err)
	}
	fixture.legacyAllowed.Store(false)
	fixture.holdRevision.Store(true)
	revisionCtx, cancelRevision := context.WithCancel(ctx)
	revisionDone := make(chan struct{})
	go func() {
		defer close(revisionDone)
		_, _ = syncClient.PullRevision(revisionCtx)
	}()
	defer func() {
		cancelRevision()
		<-revisionDone
	}()
	select {
	case connection := <-fixture.heldRevision:
		fixture.rejectConn.Store(connection)
	case <-ctx.Done():
		t.Fatal("could not retain an active stream on the existing tunnel")
	}
	before := fixture.innerCount.Load()
	if _, err := syncClient.Sync(ctx, request); err == nil || fixture.innerCount.Load() != before+1 {
		t.Fatalf("unauthorized heartbeat was accepted or replayed: %v", err)
	}
	if snapshot, err := syncClient.Sync(ctx, request); err != nil || snapshot.DesiredVersion != "next" || fixture.legacyCount.Load() != 1 {
		t.Fatalf("next heartbeat did not open a fresh inner connection: version=%q legacy=%d err=%v",
			snapshot.DesiredVersion, fixture.legacyCount.Load(), err)
	}
}

func TestAgentMigrationPreservesDedicatedOnlyAddress(t *testing.T) {
	if testing.Short() {
		t.Skip("uses real outer and inner TLS")
	}
	t.Parallel()
	fixture := newAgentMigrationFixture(t)
	key, err := pkicrypto.GenerateKey(pkicrypto.MLDSA65, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	leaf := fixture.issueLeaf(t, "/control-plane", key.Public(), x509.ExtKeyUsageServerAuth, net.ParseIP("127.0.0.1"), net.ParseIP("::1"))
	roots := x509.NewCertPool()
	roots.AddCert(fixture.authority)
	mux := http.NewServeMux()
	mux.Handle("POST /api"+controltunnel.Path, fixture.listener)
	mux.HandleFunc("POST /api/agents/heartbeat", func(w http.ResponseWriter, req *http.Request) {
		if req.TLS == nil || len(req.TLS.VerifiedChains) == 0 || req.Header.Get("X-Agent-Token") != migrationTestToken {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"sync": map[string]any{"control_migration": fixture.offer}})
	})
	dedicated := httptest.NewUnstartedServer(mux)
	dedicated.TLS = &tls.Config{
		ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: roots,
		Certificates: []tls.Certificate{{Certificate: [][]byte{leaf.Raw, fixture.authority.Raw}, PrivateKey: key, Leaf: leaf}},
	}
	dedicated.StartTLS()
	defer dedicated.Close()
	cfg := Config{
		DataDir: t.TempDir(), AgentControlURL: dedicated.URL, AgentControlCASHA256: fixture.pki.TrustRoots[0].FingerprintSHA256,
		AgentID: migrationTestAgentID, AgentToken: migrationTestToken,
	}
	fixture.seedCredential(t, cfg.DataDir)
	fixture.checkAllowed.Store(true)
	application, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer application.Close()
	if _, err := application.syncClient.Sync(t.Context(), control.SyncRequest{RevisionMode: true}); err != nil {
		t.Fatal(err)
	}
	state, found, err := pkicrypto.LoadAgentControlMigration(cfg.DataDir)
	if err != nil || !found || !state.MatchesEndpoint(cfg.AgentID, dedicated.URL) {
		t.Fatalf("dedicated origin was not carried forward: %+v %v %v", state, found, err)
	}
	if err := CheckAgentControl(t.Context(), cfg); err != nil {
		t.Fatal(err)
	}
}

func TestAgentEnrollmentUsesPinnedOriginalAddressAfterStrictCommit(t *testing.T) {
	if testing.Short() {
		t.Skip("uses real HTTP and mutually authenticated TLS")
	}
	fixture := newAgentMigrationFixture(t)
	fixture.legacyAllowed.Store(false)
	fixture.checkAllowed.Store(true)
	root := t.TempDir()
	t.Setenv("NRE_MASTER_URL", fixture.baseURL)
	t.Setenv("NRE_DATA_DIR", root)
	t.Setenv("NRE_AGENT_CONTROL_URL", "")
	t.Setenv("NRE_CONTROL_TRANSPORT_MODE", "")
	t.Setenv("NRE_AGENT_CONTROL_CA_SHA256", fmt.Sprintf("%064x", 0))
	bootstrapPayload := fmt.Sprintf(`{"register_token":%q}`, migrationRegisterToken)
	var output bytes.Buffer
	if err := EnrollAgentControl(t.Context(), bytes.NewBufferString(bootstrapPayload), &output, false); err == nil || output.Len() != 0 {
		t.Fatal("unknown pin did not block bootstrap")
	}
	if fixture.bootstrapCount.Load() != 0 {
		t.Fatal("invalid pin let the Agent send its enrollment token")
	}

	t.Setenv("NRE_AGENT_CONTROL_CA_SHA256", fixture.pki.TrustRoots[0].FingerprintSHA256)
	if err := EnrollAgentControl(t.Context(), bytes.NewBufferString(bootstrapPayload), &output, false); err != nil {
		t.Fatal(err)
	}
	store := newMigrationTestStore(t, root)
	pending, err := store.LoadPending(remoteAgentPKIStorageIdentity)
	if err != nil || pending.KeyProfile != pkicrypto.MLDSA65 {
		t.Fatalf("pending enrollment did not use ML-DSA-65: %+v %v", pending, err)
	}
	var response struct{ PKI model.PKIRegistrationReply }
	if err := json.Unmarshal(output.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	fixture.activate(t, store, pending, response.PKI.TunnelCredential)
	cfg := Config{DataDir: root, MasterURL: fixture.baseURL, AgentID: migrationTestAgentID, AgentToken: migrationTestToken}
	if err := CheckAgentControl(t.Context(), cfg); err != nil {
		t.Fatal(err)
	}
	if _, found, err := pkicrypto.LoadAgentControlMigration(root); err != nil || !found {
		t.Fatalf("bootstrap did not persist a verified carrier: %v %v", found, err)
	}
	policy, err := pkicrypto.NewTransportPolicy(root, pkicrypto.TransportCompat, true)
	if err != nil {
		t.Fatal(err)
	}
	strict, err := verifyAgentControlMigration(fixture.strict, fixture.pki, migrationTestAgentID)
	if err != nil {
		t.Fatal(err)
	}
	if err := policy.ApplyAgentStrict(strict); err != nil {
		t.Fatal(err)
	}
	output.Reset()
	recovery := fmt.Sprintf(`{"agent_id":%q,"register_token":%q}`, migrationTestAgentID, migrationRegisterToken)
	if err := EnrollAgentControl(t.Context(), bytes.NewBufferString(recovery), &output, true); err != nil {
		t.Fatalf("bound recovery could not reuse original strict address: %v", err)
	}
	recovered, err := store.LoadPending(remoteAgentPKIStorageIdentity)
	if err != nil || recovered.AgentID != migrationTestAgentID || recovered.KeyProfile != pkicrypto.MLDSA65 {
		t.Fatalf("bound recovery lost Agent identity or strict key profile: %+v %v", recovered, err)
	}
}

func newAgentMigrationFixture(t *testing.T) *agentMigrationFixture {
	t.Helper()
	signer, err := pkicrypto.GenerateKey(pkicrypto.MLDSA65, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	template := &x509.Certificate{
		SerialNumber: new(big.Int).Lsh(big.NewInt(1), 127), Subject: pkix.Name{CommonName: "migration-root"},
		NotBefore: now.Add(-time.Hour), NotAfter: now.Add(24 * time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
	}
	root, err := x509.CreateCertificate(rand.Reader, template, template, signer.Public(), signer)
	if err != nil {
		t.Fatal(err)
	}
	authority, err := x509.ParseCertificate(root)
	if err != nil {
		t.Fatal(err)
	}
	fingerprint := sha256.Sum256(root)
	trust := model.PKITrustRoot{
		AuthorityID: "migration-root", Generation: 1, Status: "active", NotBefore: template.NotBefore, NotAfter: template.NotAfter,
		CertificatePEM: certificatePEM(root), FingerprintSHA256: hex.EncodeToString(fingerprint[:]),
	}
	fixture := &agentMigrationFixture{authority: authority, signer: signer, taskHello: make(chan struct{}, 1), heldRevision: make(chan int32, 1), pki: model.PKISecuritySnapshot{
		FormatVersion: pkicrypto.SnapshotV2, PKIDomainID: migrationTestDomain, PKIEpoch: 1, Full: true,
		IssuedAt: now, TrustRoots: []model.PKITrustRoot{trust}, SignerGeneration: trust.Generation,
	}}
	canonical := fmt.Sprintf(
		`{"pki_domain_id":%q,"version":{"version":{"pki_epoch":1,"security_revision":0},"full":true},"issued_at":%q,"trust_generations":[1],"trust_roots":[{"authority_id":%q,"generation":1,"status":"active","fingerprint_sha256":%q,"not_before":%q,"not_after":%q}],"revoked_identity_ids":null,"revoked_serials":null}`,
		migrationTestDomain, now.Format(time.RFC3339), trust.AuthorityID, trust.FingerprintSHA256, trust.NotBefore.Format(time.RFC3339), trust.NotAfter.Format(time.RFC3339),
	)
	fixture.pki.Signature, err = pkicrypto.SignSnapshot(rand.Reader, signer, pkicrypto.SnapshotV2, []byte(canonical))
	if err != nil {
		t.Fatal(err)
	}
	notice := pkicrypto.ControlMigrationNotice{
		Version: pkicrypto.ControlMigrationVersion, DomainID: migrationTestDomain, Epoch: 1, SignerGeneration: 1,
		AgentID: migrationTestAgentID, OperationID: "migration-operation", Carrier: pkicrypto.ControlMigrationCarrierPOST,
		Phase: pkicrypto.ControlMigrationOffer, IssuedAt: now, ExpiresAt: now.Add(5 * time.Minute),
	}
	fixture.offer, err = pkicrypto.SignControlMigration(rand.Reader, signer, notice)
	if err != nil {
		t.Fatal(err)
	}
	notice.Phase = pkicrypto.ControlMigrationStrict
	fixture.strict, err = pkicrypto.SignControlMigration(rand.Reader, signer, notice)
	if err != nil {
		t.Fatal(err)
	}
	fixture.start(t)
	return fixture
}

func (f *agentMigrationFixture) start(t *testing.T) {
	t.Helper()
	serverKey, err := pkicrypto.GenerateKey(pkicrypto.MLDSA65, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	serverCert := f.issueLeaf(t, "/control-plane/agent-control-tunnel", serverKey.Public(), x509.ExtKeyUsageServerAuth)
	roots := x509.NewCertPool()
	roots.AddCert(f.authority)
	serverTLS := &tls.Config{
		ClientAuth: tls.VerifyClientCertIfGiven, ClientCAs: roots,
		Certificates: []tls.Certificate{{Certificate: [][]byte{serverCert.Raw, f.authority.Raw}, PrivateKey: serverKey, Leaf: serverCert}},
	}
	pkicrypto.ApplyStrictTLS(serverTLS)
	listener := controltunnel.NewListener()
	f.listener = listener
	f.legacyAllowed.Store(true)
	heartbeat := func(w http.ResponseWriter, revision int, version string) {
		_ = json.NewEncoder(w).Encode(map[string]any{"sync": map[string]any{
			"control_migration":    f.notice.Load(),
			"desired_revision":     revision,
			"desired_version":      version,
			"version_package":      "/api/public/agent-assets/" + version,
			"version_package_meta": model.VersionPackage{SHA256: fmt.Sprintf("%064d", revision)},
		}})
	}
	inner := &http.Server{TLSConfig: serverTLS, Handler: http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.ProtoMajor != 2 || req.TLS == nil || req.TLS.CurveID != tls.X25519MLKEM768 {
			t.Error("inner request did not use HTTP/2 with hybrid TLS")
		}
		if req.URL.Path == "/api/agent-control/bootstrap" {
			if req.Method == http.MethodHead {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			var input struct {
				Token   string `json:"register_token"`
				AgentID string `json:"agent_id"`
				CSR     string `json:"tunnel_csr_pem"`
			}
			f.bootstrapCount.Add(1)
			if err := json.NewDecoder(req.Body).Decode(&input); err != nil || input.Token != migrationRegisterToken ||
				(input.AgentID != "" && input.AgentID != migrationTestAgentID) {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			reply := model.PKIRegistrationReply{
				AgentID: migrationTestAgentID, AgentToken: migrationTestToken,
				TunnelCredential: f.issueClient(t, input.CSR), SecuritySnapshot: f.pki,
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"pki": reply, "control_migration": f.offer})
			return
		}
		if req.Header.Get("X-Agent-Token") != migrationTestToken || len(req.TLS.VerifiedChains) == 0 {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		switch req.URL.Path {
		case agentControlCheckPath:
			if !f.checkAllowed.Load() {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		case "/api/agents/heartbeat":
			f.innerCount.Add(1)
			connection, _ := req.Context().Value(migrationFixtureConnID{}).(int32)
			if rejected := f.rejectConn.Load(); rejected != 0 && rejected == connection {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			heartbeat(w, 2, "next")
		case "/api/agent-revisions/pull":
			if f.holdRevision.Load() {
				if err := http.NewResponseController(w).Flush(); err != nil {
					t.Error(err)
					return
				}
				f.heldRevision <- req.Context().Value(migrationFixtureConnID{}).(int32)
				<-req.Context().Done()
				return
			}
			_, _ = io.WriteString(w, `{"revision":{"has_update":false}}`)
		case "/api/agents/task-stream":
			w.Header().Set("Content-Type", "application/x-ndjson")
			if req.Method == http.MethodHead {
				return
			}
			var hello control.Message
			if err := json.NewDecoder(req.Body).Decode(&hello); err != nil || hello.Type != "hello" ||
				hello.Hello == nil || hello.Hello.AgentID != migrationTestAgentID {
				t.Errorf("unexpected inner task hello: %v", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if err := http.NewResponseController(w).Flush(); err != nil {
				t.Error(err)
				return
			}
			select {
			case f.taskHello <- struct{}{}:
			default:
			}
			<-req.Context().Done()
		default:
			t.Errorf("unexpected canonical inner request %s", req.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}), ConnContext: func(ctx context.Context, _ net.Conn) context.Context {
		return context.WithValue(ctx, migrationFixtureConnID{}, f.connections.Add(1))
	}}
	go func() { _ = inner.ServeTLS(listener, "", "") }()
	t.Cleanup(func() { _ = inner.Close(); _ = listener.Close() })
	outer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/mount/api/agents/heartbeat" {
			f.legacyCount.Add(1)
			if !f.legacyAllowed.Load() {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			heartbeat(w, 1, "legacy")
			return
		}
		if req.Method != http.MethodPost || req.URL.Path != "/mount/panel-api"+controltunnel.Path || req.URL.RawQuery != "" ||
			req.Header.Get("X-Agent-Token") != "" || req.Header.Get("Authorization") != "" {
			t.Errorf("unexpected outer control request %s %s", req.Method, req.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		body, err := io.ReadAll(req.Body)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if bytes.Contains(body, []byte(migrationTestToken)) || bytes.Contains(body, []byte(migrationRegisterToken)) {
			t.Error("plaintext credential reached the HTTP carrier")
		}
		req.Body = io.NopCloser(bytes.NewReader(body))
		listener.ServeHTTP(w, req)
	}))
	t.Cleanup(outer.Close)
	f.baseURL = outer.URL + "/mount/panel-api"
}

func (f *agentMigrationFixture) issueLeaf(t *testing.T, path string, public crypto.PublicKey, usage x509.ExtKeyUsage, addresses ...net.IP) *x509.Certificate {
	t.Helper()
	identity := &url.URL{Scheme: "spiffe", Host: migrationTestDomain, Path: path}
	serial := new(big.Int).SetInt64(f.serial.Add(1))
	serial.SetBit(serial, 127, 1)
	template := &x509.Certificate{
		SerialNumber: serial, Subject: pkix.Name{CommonName: identity.String()},
		NotBefore: f.pki.IssuedAt.Add(-time.Minute), NotAfter: f.pki.IssuedAt.Add(time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{usage},
		BasicConstraintsValid: true, URIs: []*url.URL{identity}, IPAddresses: addresses,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, f.authority, public, f.signer)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return leaf
}

func (f *agentMigrationFixture) seedCredential(t *testing.T, dataDir string) {
	t.Helper()
	store := newMigrationTestStore(t, dataDir)
	pending, err := store.PrepareEnrollment(t.Context(), modulepki.EnrollmentSpec{
		StorageIdentity: remoteAgentPKIStorageIdentity, DomainID: migrationTestDomain, AgentID: migrationTestAgentID,
		Kind: model.PKIIdentityKindAgent, Purpose: model.PKICertificatePurposeClient, KeyProfile: pkicrypto.MLDSA65,
	})
	if err != nil {
		t.Fatal(err)
	}
	f.activate(t, store, pending, f.issueClient(t, pending.Request.CSRPEM))
}

func (f *agentMigrationFixture) issueClient(t *testing.T, csrPEM string) model.PKITunnelCredential {
	t.Helper()
	block, _ := pem.Decode([]byte(csrPEM))
	if block == nil {
		t.Fatal("missing Agent CSR")
	}
	csr, err := x509.ParseCertificateRequest(block.Bytes)
	if err != nil || csr.CheckSignature() != nil || pkicrypto.KeyProfile(csr.PublicKey) != pkicrypto.MLDSA65 {
		t.Fatalf("invalid ML-DSA-65 Agent CSR: %v", err)
	}
	leaf := f.issueLeaf(t, "/agent/"+migrationTestAgentID, csr.PublicKey, x509.ExtKeyUsageClientAuth)
	fingerprint := sha256.Sum256(leaf.RawSubjectPublicKeyInfo)
	return model.PKITunnelCredential{
		IdentityID: "migration-identity", CertificateID: "migration-certificate-" + leaf.SerialNumber.Text(16), Purpose: model.PKICertificatePurposeClient,
		AuthorityID: f.pki.TrustRoots[0].AuthorityID, CAGeneration: 1, CertificatePEM: certificatePEM(leaf.Raw),
		PublicKeyFingerprint: hex.EncodeToString(fingerprint[:]), NotBefore: leaf.NotBefore, NotAfter: leaf.NotAfter,
	}
}

func (f *agentMigrationFixture) activate(t *testing.T, store *modulepki.Store, pending modulepki.PendingEnrollment, credential model.PKITunnelCredential) {
	t.Helper()
	if _, err := store.ActivateRegistrationCredential(t.Context(), modulepki.ActivateRequest{
		StorageIdentity: pending.StorageIdentity, RequestID: pending.Request.RequestID, Credential: credential, Security: f.pki,
		Expectation: modulepki.CredentialExpectation{
			DomainID: migrationTestDomain, AgentID: migrationTestAgentID, Kind: model.PKIIdentityKindAgent, Purpose: model.PKICertificatePurposeClient,
		},
	}); err != nil {
		t.Fatal(err)
	}
}

func certificatePEM(der []byte) string {
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}

func newMigrationTestStore(t *testing.T, dataDir string) *modulepki.Store {
	t.Helper()
	store, err := modulepki.NewStore(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	return store
}
