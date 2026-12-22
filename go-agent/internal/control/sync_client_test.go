//go:build !integration

package control

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"

	"fmt"
	"io"
	"net/http"
	"net/http/httptest"

	"strings"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	pluginpolicy "github.com/sakullla/nginx-reverse-emby/go-agent/internal/plugins/policy"
)

func TestHealthHeartbeatBatchesRespectBodyLimitAndStorageAck(t *testing.T) {
	const targets = 2304
	now := time.Now().UTC()
	report := &model.AgentBusinessMetricsReport{AgentID: "edge"}
	for backend := range targets {
		for n := range 16 {
			at := now.Add(time.Duration(n-15) * time.Second)
			s := model.HealthObservation{ServiceID: 1, Revision: 4, Backend: backend, Protocol: "tcp", CheckedAt: at, LastSuccess: at, State: "healthy"}
			if n == 2 {
				s.State, s.Reason, s.LastFailure, s.ChangedAt = "unhealthy", "timeout", at, at
			}
			report.Health = append(report.Health, s)
		}
	}
	first := map[int]int{}
	received := map[int]int{}
	attempt := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ContentLength > 8<<20 {
			t.Errorf("heartbeat exceeds server limit: %d bytes", r.ContentLength)
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			return
		}
		var body struct {
			Report   model.AgentBusinessMetricsReport `json:"business_metrics"`
			Revision int                              `json:"current_revision"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Revision != 4 {
			t.Errorf("lost normal heartbeat: %v", err)
		}
		batch := map[int]int{}
		for _, s := range body.Report.Health {
			batch[s.Backend]++
			if batch[s.Backend] == 3 && s.State != "unhealthy" {
				t.Errorf("transition lost for backend %d", s.Backend)
			}
		}
		for id, count := range batch {
			if count != 16 {
				t.Errorf("split target %d, got %d samples", id, count)
			}
			if attempt == 0 {
				first[id] = count
			} else {
				if attempt == 1 && first[id] != count {
					t.Errorf("skipped unacknowledged target %d", id)
				}
				received[id] += count
			}
		}
		if attempt == 0 && len(batch) == 0 {
			t.Error("empty initial batch")
		}
		if attempt == 1 && len(batch) != len(first) {
			t.Error("incomplete retry")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"sync": map[string]any{"health_ack": attempt > 0}})
		attempt++
	}))
	client := NewSyncClient(SyncClientConfig{MasterURL: server.URL, AgentID: "edge"}, server.Client())
	for range 5 {
		if _, err := client.Sync(t.Context(), SyncRequest{CurrentRevision: 4, BusinessMetrics: report, LastApplyMessage: strings.Repeat("x", 1<<20)}); err != nil {
			server.Close()
			t.Fatal(err)
		}
	}
	server.Close()
	if len(received) != targets || len(report.Health) != targets*16 {
		t.Fatalf("received %d targets, original samples %d", len(received), len(report.Health))
	}
	for id, count := range received {
		if count != 16 {
			t.Fatalf("repeated acknowledged target %d (%d)", id, count)
		}
	}
}

func TestRevisionHeartbeatDeliversUpdateBeforePluginValidation(t *testing.T) {
	generation := model.PluginGeneration{
		ID: "generation", InstanceID: "new-plugin", OperationID: "upgrade", Revision: 7,
		PluginID: "plugin", PluginVersion: "1.0.0", PackageDigest: strings.Repeat("a", 64),
		Runtime:         model.PluginRuntimeDescriptor{Kind: model.PluginRuntimeRPCService, ABI: model.PluginRPCABIV1, HostScope: "agent", Entry: "artifacts/plugin"},
		Artifact:        model.PluginArtifactDescriptor{ArtifactID: "artifact", PackageIdentity: "plugin@1.0.0", RelativePath: "artifacts/plugin", SHA256: strings.Repeat("b", 64), SizeBytes: 100, Mode: "executable", GOOS: "linux", GOARCH: "amd64", SignatureVerified: true, SignerKeyID: "key", SignerFingerprint: strings.Repeat("c", 64)},
		ExtensionPoints: []string{"resource.group"}, ConfigVersion: 1, Config: json.RawMessage(`{}`),
		ResourceBudget: model.PluginResourceBudget{TimeoutMS: 1000, MemoryBytes: 1 << 20, Concurrency: 2, InputBytes: 4096, OutputBytes: 4096, CPUMillis: 100},
		Target:         model.PluginTargetBinding{Kind: "agent", ID: "edge", ResourceGroupID: "default", Version: 1},
		FailurePolicy:  model.PluginFailurePolicy{OnError: "fail-closed", OnBudget: "fail-closed", Restart: "never", CoreFallback: "preserve"},
	}
	if err := generation.Validate(7, false); err != nil {
		t.Fatal(err)
	}
	generation.Grants = []model.PluginGrantProjection{{Name: "future.permission"}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/agents/heartbeat" {
			t.Errorf("unexpected artifact request: %s", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"sync": map[string]any{
			"desired_version": "next", "desired_revision": 7, "snapshot_digest": strings.Repeat("a", 64),
			"version_package_meta": model.VersionPackage{URL: "/panel-api/public/agent-assets/next", SHA256: strings.Repeat("b", 64)},
			"plugin_generations":   []model.PluginGeneration{generation},
		}})
	}))
	defer server.Close()
	client := NewSyncClient(SyncClientConfig{MasterURL: server.URL, AgentToken: "test"}, server.Client())
	for _, revisionMode := range []bool{false, true} {
		acknowledged := false
		snapshot, err := client.Sync(t.Context(), SyncRequest{
			RevisionMode:           revisionMode,
			PluginLogs:             []model.PluginRuntimeLogReport{testPluginRuntimeLogReport(1)},
			PluginLogsAcknowledged: func() error { acknowledged = true; return nil },
		})
		if !revisionMode {
			if err == nil || !strings.Contains(err.Error(), `grant "future.permission" is invalid`) || acknowledged {
				t.Fatal("legacy sync bypassed plugin validation")
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if !acknowledged || snapshot.VersionPackage == nil || snapshot.VersionPackage.URL != server.URL+"/panel-api/public/agent-assets/next" || snapshot.DesiredVersion != "next" {
			t.Fatalf("update delivery blocked by plugin validation: %+v", snapshot.VersionPackage)
		}
	}
}

func TestRevisionProtocolUsesAuthenticatedPathsAndPayloads(t *testing.T) {
	snapshotJSON := []byte(`{"desired_version":"1.2.3","desired_revision":7,"agent_config":{},"rules":[],"l4_rules":[],"relay_listeners":[],"egress_profiles":[],"certificates":[],"certificate_policies":[],"plugin_generations":[],"plugin_dependencies":[],"plugin_policies":[]}`)
	digest := fmt.Sprintf("%x", sha256.Sum256(snapshotJSON))
	deadline := time.Now().Add(time.Minute).UTC().Truncate(time.Second)

	type expectedRequest struct {
		path string
		body any
	}
	expected := []expectedRequest{
		{path: "/api/agent-revisions/pull"},
		{path: "/api/agent-revisions/7/start", body: model.RevisionStart{
			AgentID: "edge-1", Revision: 7, RetryCycle: 2, Attempt: 3,
			LeaseID: "lease-7", GenerationID: "generation-7",
		}},
		{path: "/api/agent-revisions/7/report", body: model.RevisionReport{
			AgentID: "edge-1", Revision: 7, RetryCycle: 2, Attempt: 3,
			LeaseID: "lease-7", GenerationID: "generation-7", Status: "applied",
		}},
	}
	requestIndex := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requestIndex >= len(expected) {
			t.Fatalf("unexpected revision request %s", r.URL.Path)
		}
		want := expected[requestIndex]
		requestIndex++
		if r.Method != http.MethodPost || r.URL.Path != want.path {
			t.Fatalf("request = %s %s, want POST %s", r.Method, r.URL.Path, want.path)
		}
		if got := r.Header.Get("X-Agent-Token"); got != "agent-secret" {
			t.Fatalf("X-Agent-Token = %q, want agent-secret", got)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read request body: %v", err)
		}
		if want.body == nil {
			if len(body) != 0 {
				t.Fatalf("pull body = %s, want empty", body)
			}
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"revision":{"has_update":true,"desired_revision":7,"lease":{"agent_id":"edge-1","revision":7,"retry_cycle":2,"attempt":3,"lease_id":"lease-7","snapshot_digest":"%s","desired_version":"1.2.3","apply_timeout_seconds":30,"drain_timeout_seconds":15,"deadline_at":"%s"},"snapshot":%s}}`, digest, deadline.Format(time.RFC3339), snapshotJSON)
			return
		}
		wantBody, err := json.Marshal(want.body)
		if err != nil {
			t.Fatalf("marshal expected body: %v", err)
		}
		if !bytes.Equal(body, wantBody) {
			t.Fatalf("body = %s, want %s", body, wantBody)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()

	client := NewSyncClient(SyncClientConfig{
		MasterURL: server.URL, AgentToken: "agent-secret", AgentID: "edge-1",
	}, server.Client())
	pull, err := client.PullRevision(t.Context())
	if err != nil {
		t.Fatalf("PullRevision() error = %v", err)
	}
	if pull.Snapshot == nil || pull.Snapshot.Revision != 7 || pull.VerifiedSnapshotDigest != digest {
		t.Fatalf("PullRevision() = %+v, want verified revision 7", pull)
	}
	if err := client.StartRevision(t.Context(), expected[1].body.(model.RevisionStart)); err != nil {
		t.Fatalf("StartRevision() error = %v", err)
	}
	if err := client.ReportRevision(t.Context(), expected[2].body.(model.RevisionReport)); err != nil {
		t.Fatalf("ReportRevision() error = %v", err)
	}
	if requestIndex != len(expected) {
		t.Fatalf("request count = %d, want %d", requestIndex, len(expected))
	}
}

func TestPullRevisionRejectsSnapshotWhoseRawDigestDoesNotMatchLease(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"revision":{"has_update":true,"desired_revision":7,"lease":{"agent_id":"edge-1","revision":7,"attempt":1,"lease_id":"lease-7","snapshot_digest":"ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff","apply_timeout_seconds":60,"drain_timeout_seconds":600,"deadline_at":"2099-01-01T00:00:00Z"},"snapshot":{"desired_version":"1.2.3","desired_revision":7,"agent_config":{},"rules":[],"l4_rules":[],"relay_listeners":[],"egress_profiles":[],"certificates":[],"certificate_policies":[]}}}`))
	}))
	defer server.Close()

	client := NewSyncClient(SyncClientConfig{MasterURL: server.URL, AgentToken: "agent-secret"}, server.Client())
	_, err := client.PullRevision(t.Context())
	if err == nil || !strings.Contains(err.Error(), "snapshot digest") {
		t.Fatalf("PullRevision() error = %v, want snapshot digest mismatch", err)
	}
}

func TestHeartbeatPluginLogsAreAcknowledgedOnlyAfterAuthenticatedDecodedSuccess(t *testing.T) {
	for _, test := range []struct {
		name       string
		statusCode int
		body       string
	}{
		{name: "non-2xx", statusCode: http.StatusUnauthorized, body: `{"message":"unauthorized"}`},
		{name: "malformed response", statusCode: http.StatusOK, body: `{`},
		{name: "malformed sync", statusCode: http.StatusOK, body: `{"sync":[]}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			acknowledged := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(test.statusCode)
				_, _ = io.WriteString(w, test.body)
			}))
			defer server.Close()
			client := NewSyncClient(SyncClientConfig{MasterURL: server.URL, AgentToken: "token", AgentID: "edge-1"}, server.Client())
			_, err := client.Sync(t.Context(), SyncRequest{
				PluginLogs: []model.PluginRuntimeLogReport{testPluginRuntimeLogReport(1)},
				PluginLogsAcknowledged: func() error {
					acknowledged++
					return nil
				},
			})
			if err == nil {
				t.Fatal("Sync() accepted failed heartbeat")
			}
			if acknowledged != 0 {
				t.Fatalf("failed heartbeat acknowledged %d plugin log batches", acknowledged)
			}
		})
	}
}

func testPluginRuntimeLogReport(sequence uint64) model.PluginRuntimeLogReport {
	return model.PluginRuntimeLogReport{
		Revision: 7, GenerationID: "generation-7", InstanceID: "instance-7", PluginID: "example.rpc", AgentID: "edge-1",
		PackageDigest: strings.Repeat("a", 64), ArtifactDigest: strings.Repeat("b", 64), Sequence: sequence,
		Entries: []model.PluginRuntimeLogEntry{{Level: "info", Message: "safe"}},
	}
}

func TestSyncClientRedeemPluginSecretsDoesNotExposeResponseBody(t *testing.T) {
	const secret = "never-expose-response-secret"
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		http.Error(writer, secret, http.StatusForbidden)
	}))
	defer server.Close()
	client := NewSyncClient(SyncClientConfig{MasterURL: server.URL, AgentToken: "agent-token"}, server.Client())
	_, err := client.RedeemPluginSecrets(t.Context(), model.PluginSecretRedemptionRequest{
		Revision: 7, GenerationID: "generation-a", InstanceID: "instance-a", PluginID: "example.rpc", OperationID: "operation-a",
		PackageDigest: strings.Repeat("a", 64), ArtifactDigest: strings.Repeat("b", 64),
		Handles: []model.PluginSecretHandle{{ID: "secret-a", Version: 2, Digest: strings.Repeat("c", 64), Purpose: "plugin-config:instance-a:/token"}},
	})
	if err == nil || strings.Contains(err.Error(), secret) {
		t.Fatalf("redemption error = %v", err)
	}
}

func TestHeartbeatSyncPreservesExplicitEmptyCertificatePayloads(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"sync":{"desired_version":"1.2.3","desired_revision":7,"certificates":[],"certificate_policies":[]}}`)
	}))
	defer server.Close()

	client := NewSyncClient(SyncClientConfig{
		MasterURL:      server.URL,
		AgentToken:     "token",
		AgentID:        "node",
		AgentName:      "local",
		CurrentVersion: "0.1.0",
		Platform:       "linux-amd64",
	}, server.Client())

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	snap, err := client.Sync(ctx, SyncRequest{CurrentRevision: 42})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if snap.Certificates == nil || len(snap.Certificates) != 0 {
		t.Fatalf("expected explicit empty certificates slice, got %+v", snap.Certificates)
	}
	if snap.CertificatePolicies == nil || len(snap.CertificatePolicies) != 0 {
		t.Fatalf("expected explicit empty certificate policies slice, got %+v", snap.CertificatePolicies)
	}
}

func TestHeartbeatForwardsPolicyEventsFromOutboxAndAcknowledgesOnlyOnSuccess(t *testing.T) {
	outbox := pluginpolicy.NewPolicyEventOutbox(16)
	outbox.Enqueue(model.PluginPolicyEventReport{
		PluginID: "waf",
		Site:     "app.example.com",
		Path:     "/login",
		Code:     "waf.rule_match",
		Action:   "deny",
	})

	// Failed heartbeat must NOT acknowledge policy events.
	failServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer failServer.Close()
	failClient := NewSyncClient(SyncClientConfig{
		MasterURL:         failServer.URL,
		AgentToken:        "token",
		AgentID:           "edge-1",
		PolicyEventOutbox: outbox,
	}, failServer.Client())
	if _, err := failClient.Sync(t.Context(), SyncRequest{CurrentRevision: 1}); err == nil {
		t.Fatal("expected failed heartbeat error")
	}
	if outbox.Len() != 1 {
		t.Fatalf("failed heartbeat acknowledged policy events: remaining=%d", outbox.Len())
	}

	// Successful heartbeat delivers policy_events and acknowledges them.
	var received struct {
		PolicyEvents []model.PluginPolicyEventReport `json:"policy_events"`
	}
	okServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&received); err != nil {
			t.Errorf("decode heartbeat body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"sync":{"desired_revision":1}}`)
	}))
	defer okServer.Close()
	okClient := NewSyncClient(SyncClientConfig{
		MasterURL:         okServer.URL,
		AgentToken:        "token",
		AgentID:           "edge-1",
		PolicyEventOutbox: outbox,
	}, okServer.Client())
	if _, err := okClient.Sync(t.Context(), SyncRequest{CurrentRevision: 1}); err != nil {
		t.Fatalf("Sync() error = %v", err)
	}
	if len(received.PolicyEvents) != 1 || received.PolicyEvents[0].Path != "/login" || received.PolicyEvents[0].Site != "app.example.com" || received.PolicyEvents[0].Code != "waf.rule_match" {
		t.Fatalf("received policy_events = %+v", received.PolicyEvents)
	}
	if outbox.Len() != 0 {
		t.Fatalf("outbox not drained after acknowledged heartbeat: remaining=%d", outbox.Len())
	}
}

func TestPullRevisionVerifiesAndProjectsV2ServiceSnapshot(t *testing.T) {
	snapshotJSON := []byte(`{"desired_version":"1.2.3","desired_revision":7,"agent_config":{},"relay_listeners":[],"egress_profiles":[],"certificates":[],"certificate_policies":[],"plugin_generations":[],"plugin_dependencies":[],"plugin_policies":[],"schema_version":2,"services":[{"id":5,"kind":"http","agent_id":"edge-1","enabled":true,"http":{"frontend_url":"http://media.example.com","backends":[{"url":"http://10.0.0.2"}]}},{"id":6,"kind":"l4","agent_id":"edge-1","enabled":true,"l4":{"protocol":"tcp","listen_host":"0.0.0.0","listen_port":2222,"backends":[{"host":"10.0.0.3","port":22}]}}]}`)
	digest := fmt.Sprintf("%x", sha256.Sum256(snapshotJSON))
	deadline := time.Now().Add(time.Minute).UTC().Truncate(time.Second)
	serve := func(leaseDigest string) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"revision":{"has_update":true,"desired_revision":7,"lease":{"agent_id":"edge-1","revision":7,"retry_cycle":0,"attempt":1,"lease_id":"lease-7","snapshot_digest":"%s","desired_version":"1.2.3","apply_timeout_seconds":30,"drain_timeout_seconds":15,"deadline_at":"%s"},"snapshot":%s}}`, leaseDigest, deadline.Format(time.RFC3339), snapshotJSON)
		}))
	}

	server := serve(digest)
	defer server.Close()
	client := NewSyncClient(SyncClientConfig{MasterURL: server.URL, AgentToken: "agent-secret", AgentID: "edge-1"}, server.Client())
	pull, err := client.PullRevision(t.Context())
	if err != nil {
		t.Fatalf("PullRevision(v2) error = %v", err)
	}
	if pull.Snapshot == nil || pull.VerifiedSnapshotDigest != digest || pull.Snapshot.SchemaVersion != model.SnapshotSchemaVersionServices {
		t.Fatalf("PullRevision(v2) = %+v", pull)
	}
	if len(pull.Snapshot.Rules) != 1 || pull.Snapshot.Rules[0].ID != 5 || len(pull.Snapshot.L4Rules) != 1 || pull.Snapshot.L4Rules[0].ListenPort != 2222 {
		t.Fatalf("v2 projection rules=%+v l4=%+v", pull.Snapshot.Rules, pull.Snapshot.L4Rules)
	}

	// The digest covers the v2 wire bytes exactly.
	tampered := serve(strings.Repeat("0", 64))
	defer tampered.Close()
	client = NewSyncClient(SyncClientConfig{MasterURL: tampered.URL, AgentToken: "agent-secret", AgentID: "edge-1"}, tampered.Client())
	if _, err := client.PullRevision(t.Context()); err == nil || !strings.Contains(err.Error(), "digest") {
		t.Fatalf("PullRevision(digest mismatch) error = %v", err)
	}
}
