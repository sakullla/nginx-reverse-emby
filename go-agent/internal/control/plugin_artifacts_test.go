//go:build !integration

package control

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"

	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	sdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

const testPluginSnapshotDigest = "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"

type measuredArtifactBody struct {
	*bytes.Reader
	firstRead int
}

func (b *measuredArtifactBody) Read(p []byte) (int, error) {
	if b.firstRead == 0 {
		b.firstRead = len(p)
	}
	return b.Reader.Read(p)
}

func TestBufferedPluginArtifactTransfer(t *testing.T) {
	payload := bytes.Repeat([]byte("test plugin data"), 1<<16)
	var compressed bytes.Buffer
	w := gzip.NewWriter(&compressed)
	if _, err := w.Write(payload); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"gzip", "identity", "resume", "truncated", "oversized", "unknown"} {
		t.Run(mode, func(t *testing.T) {
			var body measuredArtifactBody
			size, offset := int64(len(payload)), int64(0)
			if mode == "resume" {
				offset = 32768
			} else if mode == "oversized" {
				size--
			}
			transport := downloadRoundTrip(func(req *http.Request) (*http.Response, error) {
				resp := &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(&body)}
				data := payload[offset:]
				if offset > 0 {
					if req.Header.Get("Range") != "bytes=32768-" || req.Header.Get("X-NRE-Artifact-Transfer") != "" {
						t.Fatal("resume must use the original byte range")
					}
					resp.StatusCode = http.StatusPartialContent
					resp.Header.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", offset, size-1, size))
				} else if req.Header.Get("Accept-Encoding") != "gzip" || req.Header.Get("X-NRE-Artifact-Transfer") != "buffered" {
					t.Fatal("missing buffered transfer negotiation")
				}
				switch mode {
				case "gzip", "oversized", "truncated":
					data = compressed.Bytes()
					resp.Header.Set("Content-Encoding", "gzip")
					if mode == "truncated" {
						data = data[:len(data)-1]
					}
				case "unknown":
					resp.Header.Set("Content-Encoding", "unknown")
				}
				body.Reader = bytes.NewReader(data)
				resp.ContentLength = int64(len(data))
				return resp, nil
			})
			client := NewSyncClient(SyncClientConfig{}, &http.Client{Transport: transport})
			var got bytes.Buffer
			err := client.downloadPluginArtifactRange(t.Context(), "https://panel.test/api/agent-plugin-artifacts/id", &got, offset, size, "application/octet-stream", time.Second)
			if mode == "truncated" || mode == "oversized" || mode == "unknown" {
				if err == nil || int64(got.Len()) > size+1 {
					t.Fatalf("invalid transfer was not bounded and rejected: %v", err)
				}
				return
			}
			if err != nil || !bytes.Equal(got.Bytes(), payload[offset:]) || body.firstRead < pluginArtifactReadBuffer {
				t.Fatalf("unexpected transfer: read=%d bytes=%d err=%v", body.firstRead, got.Len(), err)
			}
		})
	}
}

func TestPluginArtifactPreparationIsolatesPolicyAndManagedGenerationInputs(t *testing.T) {
	payload := []byte("verified policy and RPC artifact fixture")
	digest := fmt.Sprintf("%x", sha256.Sum256(payload))
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Agent-Token") != "agent-secret" || r.URL.Path != "/api/agent-plugin-artifacts/artifact-1" ||
			r.URL.Query().Get("revision") != "1" || r.URL.Query().Get("snapshot_digest") != testPluginSnapshotDigest {
			http.Error(w, "invalid artifact authority", http.StatusUnauthorized)
			return
		}
		requests.Add(1)
		_, _ = w.Write(payload)
	}))
	t.Cleanup(server.Close)
	fixture := func() model.Snapshot {
		snapshot := pluginArtifactSnapshot("artifact-1", digest, int64(len(payload)))
		defaultMode, entryMode := sdk.PolicyModeObserve, sdk.PolicyModeEnforce
		settings := sdk.PolicySettingsSnapshot{Version: sdk.PolicySettingsVersion{Revision: 4, InstanceVersion: 2},
			Settings: sdk.PolicyModeSettings{Handling: sdk.PolicyModeHandlingRaw, DefaultMode: &defaultMode, EntryMode: &entryMode}}
		stage := &snapshot.PluginPolicies[0].Stages[0]
		stage.PolicySettings = &settings
		stage.Config = []byte(`{"source":"geo"}`)
		stage.DeclaredScopes, stage.GrantedScopes, stage.ExtensionPoints = []string{"dataset.query"}, []string{"dataset.query"}, []string{"l4.accept"}
		ref := &model.PolicyRef{ID: "shared", OverlayFormat: sdk.PolicyOverlayFormatLegacyWAF, LegacyPolicyID: "existing-waf", Overlay: []byte(`{"mode":"deny"}`),
			StageModes: []model.PolicyModeBinding{{Stage: sdk.PolicyStageIdentity{Kind: "ip", PolicyID: "default-ip"}, Snapshot: settings}}}
		// The ordinary signed RPC generation projection goes through validation,
		// authenticated download, verified cache publication and materialized validation.
		snapshot.PluginGenerations = []model.PluginGeneration{{
			ID: "provider-generation", InstanceID: "instance-rpc", OperationID: "operation", Revision: 1, PluginID: "plugin", PluginVersion: "1.0.0", PackageDigest: strings.Repeat("a", 64),
			Runtime:         model.PluginRuntimeDescriptor{Kind: model.PluginRuntimeRPCService, ABI: model.PluginRPCABIV1, HostScope: "agent", Entry: "artifacts/plugin"},
			Artifact:        model.PluginArtifactDescriptor{ArtifactID: "artifact-1", PackageIdentity: "plugin@1.0.0", RelativePath: "artifacts/plugin", SHA256: digest, SizeBytes: int64(len(payload)), Mode: "executable", GOOS: "linux", GOARCH: "amd64", SignatureVerified: true, SignerKeyID: "key", SignerFingerprint: strings.Repeat("c", 64)},
			ExtensionPoints: []string{sdk.ExtensionHTTPBackendProvider}, RequiredFeatures: []string{sdk.RPCFeatureExecutionScopeV1, sdk.RPCFeatureHTTPBackendProviderV1},
			HTTPBackendProviders: []sdk.HTTPBackendProviderDescriptor{{ID: "web", DisplayName: "Web"}},
			ConfigVersion:        1, Config: []byte(`{"enabled":true}`), ManagedNetworkPolicy: ref,
			ManagedNetworkPolicies: map[string]*model.PolicyRef{"tcp": ref, "udp": ref},
			ResourceBudget:         model.PluginResourceBudget{TimeoutMS: 1000, MemoryBytes: 1 << 20, Concurrency: 2, InputBytes: 4096, OutputBytes: 4096, CPUMillis: 100},
			Target:                 model.PluginTargetBinding{Kind: "agent", ID: "edge", ResourceGroupID: "default", Version: 1},
			FailurePolicy:          model.PluginFailurePolicy{OnError: "degraded", OnBudget: "fail-closed", Restart: "never", CoreFallback: "preserve"},
		}}
		return snapshot
	}
	client := NewSyncClient(SyncClientConfig{MasterURL: server.URL, AgentToken: "agent-secret", PluginCacheDir: t.TempDir()}, server.Client())
	input, want := fixture(), fixture()
	prepared := input // preparePluginArtifacts owns replacement of materialized projections.
	if err := client.preparePluginArtifacts(t.Context(), &prepared, 1, testPluginSnapshotDigest); err != nil {
		t.Fatal(err)
	}
	if requests.Load() != 2 {
		t.Fatalf("artifact requests = %d, want separate RPC and policy cache artifacts", requests.Load())
	}
	for _, path := range []string{prepared.PluginGenerations[0].Artifact.LocalPath, prepared.PluginPolicies[0].Stages[0].ArtifactPath} {
		got, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(got, payload) {
			t.Fatalf("materialized artifact = %q, error = %v", got, err)
		}
	}
	want.PluginGenerations[0].Artifact.LocalPath = prepared.PluginGenerations[0].Artifact.LocalPath
	want.PluginPolicies[0].Stages[0].ArtifactPath = prepared.PluginPolicies[0].Stages[0].ArtifactPath
	if !reflect.DeepEqual(prepared, want) {
		t.Fatal("materialization dropped policy settings, Config, scopes or entry mode metadata")
	}
	mutate := func(s model.Snapshot) {
		stage := &s.PluginPolicies[0].Stages[0]
		stage.Config[0] = '!'
		stage.DeclaredScopes[0], stage.GrantedScopes[0], stage.ExtensionPoints[0] = "foreign", "foreign", "foreign"
		stage.PolicySettings.Version.Revision = 99
		*stage.PolicySettings.Settings.DefaultMode = sdk.PolicyModeEnforce
		*stage.PolicySettings.Settings.EntryMode = sdk.PolicyModeObserve
		generation := &s.PluginGenerations[0]
		generation.Config[0] = '!'
		generation.RequiredFeatures[0], generation.ExtensionPoints[0] = "foreign", "foreign"
		generation.HTTPBackendProviders[0].ID = "foreign"
		for _, ref := range []*model.PolicyRef{generation.ManagedNetworkPolicy, generation.ManagedNetworkPolicies["tcp"], generation.ManagedNetworkPolicies["udp"]} {
			ref.Overlay[0] = '!'
			ref.OverlayFormat, ref.LegacyPolicyID = "foreign", "foreign"
			ref.StageModes[0].Stage.PolicyID = "foreign"
			ref.StageModes[0].Snapshot.Version.Revision = 99
			*ref.StageModes[0].Snapshot.Settings.DefaultMode = sdk.PolicyModeEnforce
			*ref.StageModes[0].Snapshot.Settings.EntryMode = sdk.PolicyModeObserve
		}
		delete(generation.ManagedNetworkPolicies, "udp")
	}
	mutate(input)
	if !reflect.DeepEqual(prepared, want) {
		t.Fatal("input mutation changed the materialized policy or managed generation")
	}
	// Mutating the materialized copy must also leave its source projection intact.
	source := fixture()
	second := source
	if err := client.preparePluginArtifacts(t.Context(), &second, 1, testPluginSnapshotDigest); err != nil {
		t.Fatal(err)
	}
	mutate(second)
	if !reflect.DeepEqual(source, fixture()) {
		t.Fatal("materialized copy mutation changed the original policy or managed generation")
	}
	if requests.Load() != 2 {
		t.Fatal("second projection did not reuse verified immutable artifacts")
	}
}

func TestPluginArtifactDownloadDoesNotUseHeartbeatTotalTimeout(t *testing.T) {
	payload := []byte("verified artifact payload")
	digest := fmt.Sprintf("%x", sha256.Sum256(payload))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", fmt.Sprint(len(payload)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(payload[:1])
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
		time.Sleep(50 * time.Millisecond)
		_, _ = w.Write(payload[1:])
	}))
	t.Cleanup(server.Close)

	heartbeatClient := server.Client()
	heartbeatClient.Timeout = 10 * time.Millisecond
	client := NewSyncClient(SyncClientConfig{AgentToken: "agent-secret"}, heartbeatClient)
	var target bytes.Buffer
	if err := client.downloadPluginArtifact(t.Context(), server.URL, &target, digest, int64(len(payload)), "application/octet-stream"); err != nil {
		t.Fatalf("downloadPluginArtifact() error = %v", err)
	}
	if !bytes.Equal(target.Bytes(), payload) {
		t.Fatalf("downloaded payload = %q, want %q", target.Bytes(), payload)
	}
}

func TestPluginArtifactDownloadTimeoutIsSizeBounded(t *testing.T) {
	for _, test := range []struct {
		name string
		size int64
		want time.Duration
	}{
		{name: "small", size: 1, want: 2 * time.Minute},
		{name: "slow 21 MiB", size: 21_499_619, want: 22*time.Minute + 23*time.Second},
		{name: "bounded", size: 1 << 40, want: 30 * time.Minute},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := pluginArtifactDownloadTimeout(test.size); got != test.want {
				t.Fatalf("pluginArtifactDownloadTimeout(%d) = %s, want %s", test.size, got, test.want)
			}
		})
	}
}

func TestPluginArtifactPreparationDownloadsAcrossFilesystemsAndPublishesVerifiedCache(t *testing.T) {
	payload := []byte("verified wasm payload")
	digest := fmt.Sprintf("%x", sha256.Sum256(payload))
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Header.Get("X-Agent-Token") != "agent-secret" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if r.URL.Path != "/api/agent-plugin-artifacts/artifact-1" {
			http.NotFound(w, r)
			return
		}
		if r.URL.Query().Get("revision") != "1" || r.URL.Query().Get("snapshot_digest") != testPluginSnapshotDigest {
			http.Error(w, "invalid revision identity", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/wasm")
		_, _ = w.Write(payload)
	}))
	t.Cleanup(server.Close)

	cacheRoot := t.TempDir()
	client := NewSyncClient(SyncClientConfig{
		MasterURL: server.URL, AgentToken: "agent-secret", PluginCacheDir: cacheRoot,
	}, server.Client())
	snapshot := pluginArtifactSnapshot("artifact-1", digest, int64(len(payload)))
	if err := client.preparePluginArtifacts(t.Context(), &snapshot, snapshot.Revision, testPluginSnapshotDigest); err != nil {
		t.Fatalf("preparePluginArtifacts() error = %v", err)
	}
	localPath := snapshot.PluginPolicies[0].Stages[0].ArtifactPath
	if !strings.HasPrefix(filepath.Clean(localPath), filepath.Clean(cacheRoot)+string(filepath.Separator)) {
		t.Fatalf("local artifact path %q is outside Agent cache %q", localPath, cacheRoot)
	}
	got, err := os.ReadFile(localPath)
	if err != nil || string(got) != string(payload) {
		t.Fatalf("materialized artifact = %q, error = %v", got, err)
	}
	if err := client.preparePluginArtifacts(t.Context(), &snapshot, snapshot.Revision, testPluginSnapshotDigest); err != nil {
		t.Fatalf("reuse verified artifact error = %v", err)
	}
	if requests.Load() != 1 {
		t.Fatalf("artifact requests = %d, want immutable cache reuse", requests.Load())
	}
}

func TestPluginArtifactPreparationResumesPartialDownload(t *testing.T) {
	payload := bytes.Repeat([]byte("resume-artifact-"), 64*1024)
	digest := fmt.Sprintf("%x", sha256.Sum256(payload))
	cut := len(payload) / 2
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		request := requests.Add(1)
		if request == 1 {
			w.Header().Set("Content-Length", fmt.Sprint(len(payload)))
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(payload[:cut])
			return
		}
		if want := fmt.Sprintf("bytes=%d-", cut); r.Header.Get("Range") != want {
			http.Error(w, "missing resume range", http.StatusBadRequest)
			return
		}
		http.ServeContent(w, r, digest, time.Time{}, bytes.NewReader(payload))
	}))
	t.Cleanup(server.Close)

	cacheRoot := t.TempDir()
	client := NewSyncClient(SyncClientConfig{MasterURL: server.URL, AgentToken: "agent-secret", PluginCacheDir: cacheRoot}, server.Client())
	snapshot := pluginArtifactSnapshot("artifact-resume", digest, int64(len(payload)))
	if err := client.preparePluginArtifacts(t.Context(), &snapshot, snapshot.Revision, testPluginSnapshotDigest); err == nil {
		t.Fatal("truncated first artifact download unexpectedly succeeded")
	}
	partials, err := filepath.Glob(filepath.Join(cacheRoot, "sha256", digest[:2], "*.partial"))
	if err != nil || len(partials) != 1 {
		t.Fatalf("partial artifact files = %v, error = %v", partials, err)
	}
	if info, err := os.Stat(partials[0]); err != nil || info.Size() != int64(cut) {
		t.Fatalf("partial artifact size = %v, error = %v, want %d", info, err, cut)
	}

	if err := client.preparePluginArtifacts(t.Context(), &snapshot, snapshot.Revision, testPluginSnapshotDigest); err != nil {
		t.Fatalf("resume artifact download: %v", err)
	}
	got, err := os.ReadFile(snapshot.PluginPolicies[0].Stages[0].ArtifactPath)
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("resumed artifact size = %d, error = %v", len(got), err)
	}
	if requests.Load() != 2 {
		t.Fatalf("artifact requests = %d, want initial plus resume", requests.Load())
	}
}

func TestPluginArtifactPreparationDropsFailedOptionalPolicyAndKeepsRequiredPolicy(t *testing.T) {
	goodPayload := []byte("required policy wasm")
	goodDigest := fmt.Sprintf("%x", sha256.Sum256(goodPayload))
	badPayload := []byte("optional policy wasm")
	badDigest := fmt.Sprintf("%x", sha256.Sum256(badPayload))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/agent-plugin-artifacts/artifact-optional":
			http.Error(w, "optional unavailable", http.StatusServiceUnavailable)
		case "/api/agent-plugin-artifacts/artifact-required":
			_, _ = w.Write(goodPayload)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	requiredSnapshot := pluginArtifactSnapshot("artifact-required", goodDigest, int64(len(goodPayload)))
	optionalSnapshot := pluginArtifactSnapshot("artifact-optional", badDigest, int64(len(badPayload)))
	optional := optionalSnapshot.PluginPolicies[0]
	optional.ID = "optional"
	snapshot := requiredSnapshot
	snapshot.PluginPolicies = []model.PluginPolicy{optional, requiredSnapshot.PluginPolicies[0]}
	client := NewSyncClient(SyncClientConfig{
		MasterURL: server.URL, AgentToken: "agent-secret", PluginCacheDir: t.TempDir(),
	}, server.Client())
	if err := client.preparePluginArtifacts(t.Context(), &snapshot, snapshot.Revision, testPluginSnapshotDigest); err != nil {
		t.Fatalf("preparePluginArtifacts() error = %v", err)
	}
	if len(snapshot.PluginPolicies) != 1 || snapshot.PluginPolicies[0].ID != "shared" {
		t.Fatalf("materialized policies = %+v, want only required policy", snapshot.PluginPolicies)
	}
	if snapshot.PluginPolicies[0].Stages[0].ArtifactPath == "" {
		t.Fatal("required policy was not materialized")
	}
}

func TestPluginArtifactPreparationAuthAndDigestFailuresPreserveLastKnownGood(t *testing.T) {
	oldPayload := []byte("last known good")
	oldDigest := fmt.Sprintf("%x", sha256.Sum256(oldPayload))
	newPayload := []byte("expected replacement")
	newDigest := fmt.Sprintf("%x", sha256.Sum256(newPayload))

	for _, test := range []struct {
		name  string
		token string
		body  []byte
	}{
		{name: "authentication", token: "wrong-token", body: newPayload},
		{name: "digest", token: "agent-secret", body: []byte("tampered")},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("X-Agent-Token") != "agent-secret" {
					http.Error(w, "unauthorized", http.StatusUnauthorized)
					return
				}
				_, _ = w.Write(test.body)
			}))
			t.Cleanup(server.Close)
			cacheRoot := t.TempDir()
			oldDir := filepath.Join(cacheRoot, "sha256", oldDigest[:2])
			if err := os.MkdirAll(oldDir, 0o700); err != nil {
				t.Fatal(err)
			}
			oldPath := filepath.Join(oldDir, oldDigest+".wasm")
			if err := os.WriteFile(oldPath, oldPayload, 0o600); err != nil {
				t.Fatal(err)
			}
			client := NewSyncClient(SyncClientConfig{MasterURL: server.URL, AgentToken: test.token, PluginCacheDir: cacheRoot}, server.Client())
			snapshot := pluginArtifactSnapshot("artifact-new", newDigest, int64(len(newPayload)))
			if err := client.preparePluginArtifacts(t.Context(), &snapshot, snapshot.Revision, testPluginSnapshotDigest); err == nil {
				t.Fatal("preparePluginArtifacts() error = nil")
			}
			got, err := os.ReadFile(oldPath)
			if err != nil || string(got) != string(oldPayload) {
				t.Fatalf("last-known-good artifact changed: %q, error = %v", got, err)
			}
			if snapshot.PluginPolicies[0].Stages[0].ArtifactPath != "" {
				t.Fatal("failed preparation published a runtime artifact path")
			}
		})
	}
}

func pluginArtifactSnapshot(artifactID, digest string, size int64) model.Snapshot {
	return model.Snapshot{Revision: 1, Rules: []model.HTTPRule{{ID: 1, Enabled: true, PolicyRef: &model.PolicyRef{ID: "shared"}}}, PluginGenerations: []model.PluginGeneration{}, PluginDependencies: []model.PluginDependencyEdge{}, PluginPolicies: []model.PluginPolicy{{ID: "shared", Stages: []model.PolicyStage{{
		InstanceID: "instance-1", PackageDigest: strings.Repeat("a", 64), ArtifactDigest: digest,
		ArtifactSource: model.PolicyArtifactSource{
			ArtifactID: artifactID, PackageIdentity: strings.Repeat("b", 64), PackageDigest: strings.Repeat("a", 64),
			RelativePath: "artifacts/policy.wasm", SHA256: digest, SizeBytes: size,
		},
	}}}}}
}

func TestPullRevisionStagesSlowPluginArtifactInBackgroundWithoutBlocking(t *testing.T) {
	payload := []byte("slow-multi-mib-plugin-artifact-fixture")
	digest := fmt.Sprintf("%x", sha256.Sum256(payload))
	snapshot := pluginArtifactSnapshot("artifact-slow", digest, int64(len(payload)))
	snapshot.L4Rules = []model.L4Rule{}
	snapshot.RelayListeners = []model.RelayListener{}
	snapshot.EgressProfiles = []model.EgressProfile{}
	snapshot.Certificates = []model.ManagedCertificateBundle{}
	snapshot.CertificatePolicies = []model.ManagedCertificatePolicy{}
	snapshot.DesiredVersion = "1.7.9"
	rawSnapshot, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	snapshotDigest := fmt.Sprintf("%x", sha256.Sum256(rawSnapshot))

	started := make(chan struct{})
	release := make(chan struct{})
	var pullRequests atomic.Int32
	var artifactRequests atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/agent-revisions/pull":
			pullRequests.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"revision": map[string]any{
					"has_update":       true,
					"desired_revision": snapshot.Revision,
					"lease": model.RevisionLease{
						AgentID:             "edge-1",
						Revision:            snapshot.Revision,
						Attempt:             1,
						LeaseID:             "lease-slow-1",
						SnapshotDigest:      snapshotDigest,
						DesiredVersion:      snapshot.DesiredVersion,
						ApplyTimeoutSeconds: 60,
						DrainTimeoutSeconds: 600,
						DeadlineAt:          time.Now().UTC().Add(time.Minute),
					},
					"snapshot": json.RawMessage(rawSnapshot),
				},
			})
		case "/api/agent-plugin-artifacts/artifact-slow":
			if artifactRequests.Add(1) == 1 {
				close(started)
				<-release
			}
			w.Header().Set("Content-Type", "application/wasm")
			w.Header().Set("Content-Length", fmt.Sprint(len(payload)))
			_, _ = w.Write(payload)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	client := NewSyncClient(SyncClientConfig{
		MasterURL:          server.URL,
		AgentToken:         "agent-secret",
		AgentID:            "edge-1",
		PluginCacheDir:     t.TempDir(),
		ArtifactInlineWait: 20 * time.Millisecond,
	}, server.Client())
	t.Cleanup(client.CancelArtifactStage)

	// First PullRevision pulls the lease, starts background download, and returns
	// ErrPluginArtifactStaging after ArtifactInlineWait instead of stalling heartbeats.
	if _, err := client.PullRevision(t.Context()); !errors.Is(err, ErrPluginArtifactStaging) {
		t.Fatalf("first PullRevision() error = %v, want ErrPluginArtifactStaging", err)
	}
	<-started

	// Subsequent heartbeat polls return ErrPluginArtifactStaging immediately without
	// re-pulling /api/agent-revisions/pull or starting duplicate artifact downloads.
	for range 3 {
		start := time.Now()
		if _, err := client.PullRevision(t.Context()); !errors.Is(err, ErrPluginArtifactStaging) {
			t.Fatalf("polling PullRevision() error = %v, want ErrPluginArtifactStaging", err)
		}
		if elapsed := time.Since(start); elapsed > 100*time.Millisecond {
			t.Fatalf("polling PullRevision() blocked for %s", elapsed)
		}
	}
	if got := pullRequests.Load(); got != 1 {
		t.Fatalf("pull requests while staging = %d, want 1", got)
	}
	if got := artifactRequests.Load(); got != 1 {
		t.Fatalf("artifact requests while staging = %d, want 1", got)
	}

	// Unblock the download; next PullRevision should deliver the verified snapshot
	// immediately using the still-valid lease.
	close(release)
	var ready model.RevisionPull
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		pull, pullErr := client.PullRevision(t.Context())
		if errors.Is(pullErr, ErrPluginArtifactStaging) {
			time.Sleep(10 * time.Millisecond)
			continue
		}
		if pullErr != nil {
			t.Fatalf("ready PullRevision() error = %v", pullErr)
		}
		ready = pull
		break
	}
	if !ready.HasUpdate || ready.Snapshot == nil || ready.Snapshot.PluginPolicies[0].Stages[0].ArtifactPath == "" {
		t.Fatalf("ready pull missing materialized artifact: %+v", ready)
	}
	if got := pullRequests.Load(); got != 1 {
		t.Fatalf("pull requests after staging ready = %d, want 1", got)
	}
	if got := artifactRequests.Load(); got != 1 {
		t.Fatalf("artifact requests after staging ready = %d, want 1", got)
	}
}

func TestPullRevisionRefreshesExpiredLeaseFromCacheAfterBackgroundStaging(t *testing.T) {
	payload := []byte("slow-plugin-artifact-expired-lease")
	digest := fmt.Sprintf("%x", sha256.Sum256(payload))
	snapshot := pluginArtifactSnapshot("artifact-expired", digest, int64(len(payload)))
	snapshot.L4Rules = []model.L4Rule{}
	snapshot.RelayListeners = []model.RelayListener{}
	snapshot.EgressProfiles = []model.EgressProfile{}
	snapshot.Certificates = []model.ManagedCertificateBundle{}
	snapshot.CertificatePolicies = []model.ManagedCertificatePolicy{}
	snapshot.DesiredVersion = "1.7.9"
	rawSnapshot, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	snapshotDigest := fmt.Sprintf("%x", sha256.Sum256(rawSnapshot))

	started := make(chan struct{})
	release := make(chan struct{})
	var pullRequests atomic.Int32
	var artifactRequests atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/agent-revisions/pull":
			call := pullRequests.Add(1)
			leaseTTL := 2 * time.Second // First lease has < pluginArtifactLeaseMargin left.
			leaseID := "lease-first"
			if call > 1 {
				leaseTTL = time.Minute
				leaseID = "lease-fresh"
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"revision": map[string]any{
					"has_update":       true,
					"desired_revision": snapshot.Revision,
					"lease": model.RevisionLease{
						AgentID:             "edge-1",
						Revision:            snapshot.Revision,
						Attempt:             int(call),
						LeaseID:             leaseID,
						SnapshotDigest:      snapshotDigest,
						DesiredVersion:      snapshot.DesiredVersion,
						ApplyTimeoutSeconds: 60,
						DrainTimeoutSeconds: 600,
						DeadlineAt:          time.Now().UTC().Add(leaseTTL),
					},
					"snapshot": json.RawMessage(rawSnapshot),
				},
			})
		case "/api/agent-plugin-artifacts/artifact-expired":
			if artifactRequests.Add(1) == 1 {
				close(started)
				<-release
			}
			w.Header().Set("Content-Type", "application/wasm")
			w.Header().Set("Content-Length", fmt.Sprint(len(payload)))
			_, _ = w.Write(payload)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	client := NewSyncClient(SyncClientConfig{
		MasterURL:          server.URL,
		AgentToken:         "agent-secret",
		AgentID:            "edge-1",
		PluginCacheDir:     t.TempDir(),
		ArtifactInlineWait: 20 * time.Millisecond,
	}, server.Client())
	t.Cleanup(client.CancelArtifactStage)

	if _, err := client.PullRevision(t.Context()); !errors.Is(err, ErrPluginArtifactStaging) {
		t.Fatalf("first PullRevision() error = %v, want ErrPluginArtifactStaging", err)
	}
	<-started
	close(release)

	var ready model.RevisionPull
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		pull, pullErr := client.PullRevision(t.Context())
		if errors.Is(pullErr, ErrPluginArtifactStaging) {
			time.Sleep(10 * time.Millisecond)
			continue
		}
		if pullErr != nil {
			t.Fatalf("refreshed PullRevision() error = %v", pullErr)
		}
		ready = pull
		break
	}
	if ready.Lease == nil || ready.Lease.LeaseID != "lease-fresh" {
		t.Fatalf("expected fresh lease after near-expired background stage, got %+v", ready.Lease)
	}
	if got := pullRequests.Load(); got != 2 {
		t.Fatalf("pull requests = %d, want 2 (initial + refreshed lease)", got)
	}
	if got := artifactRequests.Load(); got != 1 {
		t.Fatalf("artifact requests = %d, want 1 (reused immutable cache on refreshed lease)", got)
	}
}
