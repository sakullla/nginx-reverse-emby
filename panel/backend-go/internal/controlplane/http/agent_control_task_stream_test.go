package http

import (
	"bufio"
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
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/pkicrypto"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

const taskStreamFixtureAgentID = "remote-task-agent"

func TestAgentControlReadinessRequiresFreshCurrentHandshake(t *testing.T) {
	now := time.Now()
	authority := storage.PKIAuthorityRow{
		ID: "active", FingerprintSHA256: "current", NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour),
	}
	observed := agentControlObservation{
		StrictReady: true, HandshakeAt: now.Add(-time.Second), validUntil: now.Add(time.Minute),
		handshake: service.AgentControlHandshake{AuthorityID: authority.ID, AuthoritySHA256: authority.FingerprintSHA256},
	}
	if !observed.strictReadyFor(authority, pkicrypto.MLDSA65, now) {
		t.Fatal("valid current handshake did not establish readiness")
	}
	stale := observed
	stale.HandshakeAt = now.Add(-agentControlReadinessAge)
	stale.LastSeen = now
	if stale.strictReadyFor(authority, pkicrypto.MLDSA65, now) {
		t.Fatal("a fresh request made an old TLS handshake ready")
	}
	expired := observed
	expired.validUntil = now
	if expired.strictReadyFor(authority, pkicrypto.MLDSA65, now) {
		t.Fatal("an expired chain remained ready")
	}
	authority.FingerprintSHA256 = "replacement"
	if observed.strictReadyFor(authority, pkicrypto.MLDSA65, now) {
		t.Fatal("replaced server trust remained ready")
	}
}

func TestAgentControlTaskStreamsRevalidateTrust(t *testing.T) {
	for _, protocol := range []string{"sse", "ndjson"} {
		for _, condition := range []string{"leaf_expiry", "authority_retirement", "replacement_acknowledged"} {
			t.Run(protocol+"/"+condition, func(t *testing.T) {
				t.Parallel()
				runAgentControlTaskStreamTest(t, protocol, condition)
			})
		}
	}
}

func runAgentControlTaskStreamTest(t *testing.T, protocol, condition string) {
	now := time.Now().UTC().Truncate(time.Second)
	notAfter := now.Add(time.Hour)
	if condition == "leaf_expiry" {
		notAfter = now.Add(8 * time.Second)
	}
	store, ca, pair := makeAgentControlTaskTrust(t, now, notAfter)
	tasks := service.NewTaskService(service.TaskServiceConfig{})
	t.Cleanup(func() { _ = tasks.Close() })
	trust := service.NewAgentControlTLS(pkicrypto.TransportStrict, "127.0.0.1", store, store)
	cfg := config.Default()
	cfg.ControlTransportMode = pkicrypto.TransportStrict
	var handler http.Handler
	d := Dependencies{
		Config: cfg, AgentService: controlTaskStreamAgent{}, TaskService: tasks, AgentControlTLS: trust,
		BindAgentControlHandler: func(value http.Handler) { handler = value },
	}
	d.registerAgentControlRoutes(http.NewServeMux())
	server := httptest.NewUnstartedServer(handler)
	server.TLS = trust.Config()
	server.Config.ConnContext = trust.ConnContext
	server.Config.ConnState = trust.ConnState
	server.EnableHTTP2 = protocol == "ndjson"
	if !server.EnableHTTP2 {
		server.TLS.NextProtos = []string{"http/1.1"}
	}
	server.StartTLS()
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 18*time.Second)
	defer cancel()
	roots := x509.NewCertPool()
	roots.AddCert(ca)
	clientTLS := &tls.Config{RootCAs: roots, Certificates: []tls.Certificate{pair}}
	pkicrypto.ApplyStrictTLS(clientTLS)
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: clientTLS, ForceAttemptHTTP2: true}}
	defer client.CloseIdleConnections()

	method, path := http.MethodGet, "/api/agents/task-session?session_id=1"
	var requestBody io.Reader
	if protocol == "ndjson" {
		method, path = http.MethodPost, "/api/agents/task-stream?session_id=1"
		reader, writer := io.Pipe()
		defer writer.Close()
		defer reader.Close()
		go func() { _, _ = io.WriteString(writer, "{\"type\":\"hello\"}\n") }()
		requestBody = reader
	}
	request, err := http.NewRequestWithContext(ctx, method, server.URL+path, requestBody)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("X-Agent-Token", "fixture-agent-token")
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	wantHTTP := 1
	if protocol == "ndjson" {
		wantHTTP = 2
	}
	if response.StatusCode != http.StatusOK || response.ProtoMajor != wantHTTP || pkicrypto.ValidateStrictConnection(*response.TLS) != nil {
		t.Fatalf("task stream returned %d on %s, TLS group %v", response.StatusCode, response.Proto, response.TLS.CurveID)
	}
	waitForControlStream(t, ctx, func() bool { return tasks.HasSession(taskStreamFixtureAgentID) })
	body := bufio.NewReader(response.Body)
	deliver := func(marker string) {
		t.Helper()
		task, err := tasks.CreateAndDispatch(service.TaskCreateRequest{
			AgentID: taskStreamFixtureAgentID, Type: service.TaskTypeDiagnoseHTTPRule, Payload: map[string]any{"marker": marker},
		})
		if err != nil {
			t.Fatalf("dispatch authorized task: %v", err)
		}
		for {
			line, err := body.ReadString('\n')
			if err != nil {
				t.Fatalf("read authorized task: %v", err)
			}
			if strings.Contains(line, task.ID) && strings.Contains(line, marker) {
				break
			}
		}
	}
	deliver("before-change")

	switch condition {
	case "authority_retirement":
		store.mu.Lock()
		store.authority.Status = "retired"
		store.row.AuthorityStatus = "retired"
		store.mu.Unlock()
	case "replacement_acknowledged":
		store.mu.Lock()
		store.row.Status = storage.PKICertificateStatusSuperseded
		store.row.CurrentCertificate = "replacement"
		replacement := store.row.CurrentCertificate
		store.row.SupersededByID = &replacement
		store.mu.Unlock()
		deliver("during-unacknowledged-overlap")
		ack, err := json.Marshal(storage.PKISecurityAcknowledgement{CertificateID: replacement})
		if err != nil {
			t.Fatal(err)
		}
		store.mu.Lock()
		store.row.Acknowledgement = string(ack)
		store.mu.Unlock()
	}
	// Leave the request and response bodies open. For NDJSON this leaves the
	// server blocked on the next input frame until its security watcher exits.
	closed := make(chan error, 1)
	go func() {
		_, err := io.Copy(io.Discard, body)
		closed <- err
	}()
	closureDeadline := 3 * time.Second
	if condition == "leaf_expiry" {
		closureDeadline += max(0, time.Until(notAfter))
	}
	select {
	case err := <-closed:
		if ctx.Err() != nil {
			t.Fatalf("client cancellation ended the stream: %v", err)
		}
	case <-time.After(closureDeadline):
		t.Fatal("task stream remained open after losing authorized trust")
	}
	waitForControlStream(t, ctx, func() bool { return !tasks.HasSession(taskStreamFixtureAgentID) })
	if _, err := tasks.CreateAndDispatch(service.TaskCreateRequest{
		AgentID: taskStreamFixtureAgentID, Type: service.TaskTypeDiagnoseHTTPRule,
	}); err == nil {
		t.Fatal("task was accepted after trust closed the session")
	}
}

func waitForControlStream(t *testing.T, ctx context.Context, ready func() bool) {
	t.Helper()
	timer := time.NewTicker(10 * time.Millisecond)
	defer timer.Stop()
	for !ready() {
		select {
		case <-timer.C:
		case <-ctx.Done():
			t.Fatalf("wait for session state: %v", ctx.Err())
		}
	}
}

type controlTaskStreamAgent struct{ AgentService }

func (controlTaskStreamAgent) GetByToken(_ context.Context, token string) (service.AgentSummary, error) {
	if token != "fixture-agent-token" {
		return service.AgentSummary{}, service.ErrAgentUnauthorized
	}
	return service.AgentSummary{ID: taskStreamFixtureAgentID}, nil
}

type controlTaskStreamStore struct {
	mu        sync.Mutex
	authority storage.PKIAuthorityRow
	row       storage.AgentControlCertificate
	key       crypto.Signer
}

func (s *controlTaskStreamStore) ListAgentControlAuthorities(context.Context) ([]storage.PKIAuthorityRow, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return []storage.PKIAuthorityRow{s.authority}, nil
}

func (s *controlTaskStreamStore) LoadAgentControlCertificate(_ context.Context, serial string) (storage.AgentControlCertificate, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if serial != s.row.SerialHex {
		return storage.AgentControlCertificate{}, service.ErrAgentUnauthorized
	}
	return s.row, nil
}

func (s *controlTaskStreamStore) LoadSigner(context.Context, storage.PKIAuthorityRow) (crypto.Signer, error) {
	return s.key, nil
}

func makeAgentControlTaskTrust(t *testing.T, now, notAfter time.Time) (*controlTaskStreamStore, *x509.Certificate, tls.Certificate) {
	t.Helper()
	makeKey := func() crypto.Signer {
		key, err := pkicrypto.GenerateKey(pkicrypto.MLDSA65, rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		return key
	}
	issue := func(template, issuer *x509.Certificate, key, signer crypto.Signer) *x509.Certificate {
		der, err := x509.CreateCertificate(rand.Reader, template, issuer, key.Public(), signer)
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := x509.ParseCertificate(der)
		if err != nil {
			t.Fatal(err)
		}
		return parsed
	}
	certPEM := func(certificate *x509.Certificate) string {
		return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certificate.Raw}))
	}
	caKey := makeKey()
	template := &x509.Certificate{
		SerialNumber: big.NewInt(100), Subject: pkix.Name{CommonName: "task fixture CA"},
		NotBefore: now.Add(-time.Minute), NotAfter: now.Add(24 * time.Hour), IsCA: true,
		KeyUsage: x509.KeyUsageCertSign, BasicConstraintsValid: true, SignatureAlgorithm: x509.MLDSA65,
	}
	ca := issue(template, template, caKey, caKey)
	clientKey := makeKey()
	const domain = "task-fixture-domain"
	identity := &url.URL{Scheme: "spiffe", Host: domain, Path: "/agent/" + taskStreamFixtureAgentID}
	leaf := issue(&x509.Certificate{
		SerialNumber: big.NewInt(101), Subject: pkix.Name{CommonName: identity.String()}, URIs: []*url.URL{identity},
		NotBefore: now.Add(-time.Minute), NotAfter: notAfter, KeyUsage: x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}, SignatureAlgorithm: x509.MLDSA65,
	}, ca, clientKey, caKey)
	digest := sha256.Sum256(ca.Raw)
	authority := storage.PKIAuthorityRow{
		ID: "authority", PKIDomainID: domain, Generation: 1, Status: "active", CertificatePEM: certPEM(ca),
		FingerprintSHA256: hex.EncodeToString(digest[:]), NotBefore: ca.NotBefore, NotAfter: ca.NotAfter,
	}
	row := storage.AgentControlCertificate{
		PKICertificateRow: storage.PKICertificateRow{
			ID: "certificate", SerialHex: leaf.SerialNumber.Text(16), AuthorityID: authority.ID, CAGeneration: 1,
			Status: storage.PKICertificateStatusActive, CertificatePEM: certPEM(leaf), NotBefore: leaf.NotBefore, NotAfter: leaf.NotAfter,
		},
		AgentID: taskStreamFixtureAgentID, PKIDomainID: domain, CurrentCertificate: "certificate",
		AuthorityStatus: authority.Status, AuthoritySHA256: authority.FingerprintSHA256,
	}
	return &controlTaskStreamStore{authority: authority, row: row, key: caKey}, ca,
		tls.Certificate{Certificate: [][]byte{leaf.Raw}, Leaf: leaf, PrivateKey: clientKey}
}
