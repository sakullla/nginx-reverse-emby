//go:build !fast && !integration

package localagent

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	goagentembedded "github.com/sakullla/nginx-reverse-emby/go-agent/embedded"
	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/datasets"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	sdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
	"github.com/sakullla/nginx-reverse-emby/plugin-sdk/go/compatfixture"
)

type datasetDesiredStore struct {
	*storage.GormStore
	desired storage.Snapshot
	reads   atomic.Int32
}

func (store *datasetDesiredStore) LoadLocalSnapshot(context.Context, string) (storage.Snapshot, error) {
	store.reads.Add(1)
	return store.desired, nil
}

func TestDatasetRollbackSurvivesCorruptAndDiscardedCandidate(t *testing.T) {
	store, err := storage.NewSQLiteStore(t.TempDir(), "local")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	source := sdk.DatasetSource{ID: "regions", Name: "Regions", Format: sdk.DatasetFormatCIDR}
	sourceJSON, err := json.Marshal(source)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.PutDatasetSource(t.Context(), storage.DatasetSourceRow{ID: source.ID, ResourceGroupID: "default", SourceJSON: string(sourceJSON), RetrievalJSON: `{}`}); err != nil {
		t.Fatal(err)
	}
	makeDataset := func(revision, prefix string) storage.DatasetSnapshot {
		t.Helper()
		data, err := json.Marshal(datasets.CIDRDocument{Schema: datasets.CIDRSchema, Classifications: []datasets.CIDRClassification{{Name: "cn-44", Kind: sdk.DatasetClassificationRegion, DisplayName: "广东省", CIDRs: []string{prefix}}}})
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(data)
		index, err := datasets.Compile(t.Context(), datasets.Input{Source: source, Revision: revision, FetchedAt: "2026-09-05T00:00:00Z", ExpectedDigest: "sha256:" + hex.EncodeToString(sum[:]), Data: data}, datasets.Limits{})
		if err != nil {
			t.Fatal(err)
		}
		encoded, err := index.MarshalBinary()
		if err != nil {
			t.Fatal(err)
		}
		row, err := store.StoreDatasetVersion(t.Context(), index.Version(), encoded)
		if err != nil {
			t.Fatal(err)
		}
		return storage.DatasetSnapshot{Version: index.Version(), Artifact: storage.DatasetArtifact{ID: row.ArtifactID, Kind: storage.DatasetArtifactKind, SHA256: row.ArtifactSHA256, SizeBytes: row.ArtifactSizeBytes}, Bindings: []storage.DatasetInstanceBinding{{InstanceID: "policy-instance", Classifications: []sdk.DatasetClassification{{Name: "cn-44", Kind: sdk.DatasetClassificationRegion}}}}}
	}
	a := makeDataset("A", "192.0.2.0/24")
	b := makeDataset("B", "198.51.100.0/24")
	bPath, err := store.ResolveLocalDatasetArtifact(t.Context(), b)
	if err != nil {
		t.Fatal(err)
	}
	// An unapproved candidate can become corrupt while an older revision is active.
	if err := os.WriteFile(bPath, []byte("corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	wasm := compatfixture.PolicyV1GuestWASM()
	wasmPath := filepath.Join(t.TempDir(), "policy.wasm")
	if err := os.WriteFile(wasmPath, wasm, 0o600); err != nil {
		t.Fatal(err)
	}
	wasmSum := sha256.Sum256(wasm)
	digest := hex.EncodeToString(wasmSum[:])
	stage := storage.PolicyStage{Kind: "ip", PolicyID: "policy-reference", PluginID: "reference", PluginVersion: "1.0.0", InstanceID: "policy-instance", PackageDigest: digest, ArtifactPath: wasmPath, ArtifactDigest: digest, SignatureVerified: true, SignerKeyID: "test-key", SignerFingerprint: "test-fingerprint", ABI: sdk.PolicyABIV1, ExtensionPoints: []string{"http.request"}, DeclaredScopes: []string{"http.inspect", "state.read"}, GrantedScopes: []string{"http.inspect", "state.read"}, ResourceGroupID: "default", Config: json.RawMessage(`{"mode":"compat"}`), ResourceBudget: storage.PolicyResourceBudget{TimeoutMS: 2, MemoryBytes: 1 << 20, Concurrency: 1, InputBytes: 4096, OutputBytes: 4096}, FailurePolicy: storage.PolicyFailurePolicy{OnError: "fail-closed", OnBudget: "fail-closed", Restart: "never", CoreFallback: "preserve"}}
	approved := storage.Snapshot{Revision: 7, Datasets: []storage.DatasetSnapshot{a}, PluginPolicies: []storage.PluginPolicy{{ID: "policy", Revision: 7, Stages: []storage.PolicyStage{stage}}}}
	desired := approved
	desired.Revision = 9
	desired.Datasets = []storage.DatasetSnapshot{b}
	owner := &datasetDesiredStore{GormStore: store, desired: desired}
	syncSource := NewSyncSource(owner, "local")
	runtimeDir := t.TempDir()
	assertApplied := func(revision int64) {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(runtimeDir, "embedded-agent-state", "applied-snapshot.json"))
		if err != nil {
			t.Fatal(err)
		}
		var snapshot goagentembedded.Snapshot
		if json.Unmarshal(data, &snapshot) != nil || snapshot.Revision != revision || len(snapshot.Datasets) != 1 || snapshot.Datasets[0].Version.Digest != a.Version.Digest {
			t.Fatalf("approved A was not persisted at revision %d: %s", revision, data)
		}
	}
	start := func() (*Runtime, func()) {
		t.Helper()
		embedded, err := goagentembedded.New(goagentembedded.Config{AgentID: "local", AgentName: "local", DataDir: runtimeDir, HeartbeatInterval: time.Hour}, syncSourceAdapter{source: syncSource}, datasetRuntimeSink{})
		if err != nil {
			t.Fatal(err)
		}
		runCtx, cancel := context.WithCancel(t.Context())
		finished := make(chan error, 1)
		go func() { finished <- embedded.Run(runCtx) }()
		outer := &Runtime{runtime: embedded, source: syncSource}
		stop := sync.OnceFunc(func() {
			cancel()
			select {
			case <-finished:
			case <-time.After(5 * time.Second):
				t.Error("embedded runtime failed to stop")
			}
			if err := embedded.Close(); err != nil {
				t.Error(err)
			}
		})
		t.Cleanup(stop)
		return outer, stop
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	first, stop := start()
	if err := first.ApplyRevision(ctx, approved); err != nil {
		t.Fatal("corrupt candidate blocked approved revision", err)
	}
	assertApplied(7)
	if _, err := first.DiagnoseSnapshot(ctx, desired, service.TaskEnvelope{Type: service.TaskTypeDiagnoseHTTPRule, Payload: map[string]any{"rule_id": 1}}); err == nil || !strings.Contains(err.Error(), "dataset") {
		t.Fatalf("diagnosis should reject the corrupt candidate: %v", err)
	}
	rollback := approved
	rollback.Revision = 8
	if err := first.ApplyRevision(ctx, rollback); err != nil {
		t.Fatal("corrupt candidate blocked rollback", err)
	}
	assertApplied(8)
	if owner.reads.Load() < 2 {
		t.Fatal("embedded telemetry never refreshed the desired snapshot after applying revisions")
	}
	stop()

	// The failed candidate is discarded before restart. Recovery only needs the approved artifact.
	if err := os.Remove(bPath); err != nil {
		t.Fatal(err)
	}
	second, _ := start()
	if err := second.ApplyRevision(ctx, rollback); err != nil {
		t.Fatal("missing candidate blocked rollback recovery after restart", err)
	}
	assertApplied(8)
}
