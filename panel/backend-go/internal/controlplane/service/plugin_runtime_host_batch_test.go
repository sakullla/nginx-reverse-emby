package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/pluginhost"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/plugins"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

type serializedBatchRepo struct {
	*storage.GormStore
	stageDelay   time.Duration
	inFlight     atomic.Int32
	maxInFlight  atomic.Int32
	stageErrors  atomic.Int32
	failErrors   atomic.Int32
	stageCounter atomic.Int32
}

func (r *serializedBatchRepo) StagePluginRuntimeBatch(ctx context.Context, rows []storage.PluginRuntimeInstanceRow) error {
	r.stageCounter.Add(1)
	current := r.inFlight.Add(1)
	for {
		observed := r.maxInFlight.Load()
		if current <= observed || r.maxInFlight.CompareAndSwap(observed, current) {
			break
		}
	}
	if r.stageDelay > 0 {
		time.Sleep(r.stageDelay)
	}
	err := r.GormStore.StagePluginRuntimeBatch(ctx, rows)
	if err != nil {
		r.stageErrors.Add(1)
	}
	return err
}

func (r *serializedBatchRepo) PromotePluginRuntimeBatch(ctx context.Context, promotions []storage.PluginRuntimePromotion) error {
	defer r.inFlight.Add(-1)
	return r.GormStore.PromotePluginRuntimeBatch(ctx, promotions)
}

func (r *serializedBatchRepo) FailPluginRuntimeCandidateBatch(ctx context.Context, failures []storage.PluginRuntimeCandidateFailure) error {
	defer r.inFlight.Add(-1)
	err := r.GormStore.FailPluginRuntimeCandidateBatch(ctx, failures)
	if err != nil {
		r.failErrors.Add(1)
	}
	return err
}

func newBatchTestCandidate(t *testing.T, root, instanceID, generation string, revision int64) pluginhost.Candidate {
	t.Helper()
	artifactPath := filepath.Join(root, "plugin.bin")
	payload := []byte("#!/bin/sh\nexit 0\n")
	if err := os.WriteFile(artifactPath, payload, 0o600); err != nil {
		t.Fatalf("write artifact: %v", err)
	}
	sum := sha256.Sum256(payload)
	packageDigest := strings.Repeat("b", 64)
	requirement, err := pluginhost.SandboxRequirementFromValidatedPackage(plugins.ValidatedPackage{
		Digest: packageDigest,
		Manifest: plugins.Manifest{
			Runtime: plugins.Runtime{
				Kind:      pluginsdk.RuntimeRPCService,
				ABI:       pluginsdk.RPCABIV1,
				HostScope: "control-plane",
				Entry:     "plugin",
			},
			ExtensionPoints: []string{"http.request"},
			ResourceBudget: plugins.ResourceBudget{
				TimeoutMS:   3000,
				MemoryBytes: 256 << 20,
				Concurrency: 4,
				InputBytes:  1 << 20,
				OutputBytes: 1 << 20,
				CPUMillis:   1000,
				Restarts:    0,
			},
		},
	})
	if err != nil {
		t.Fatalf("build sandbox requirement: %v", err)
	}
	return pluginhost.Candidate{
		InstanceID:      instanceID,
		OperationID:     "op-" + generation,
		ResourceGroupID: "rg-default",
		Revision:        revision,
		Artifact: pluginhost.Artifact{
			CachePath: artifactPath,
			SHA256:    hex.EncodeToString(sum[:]),
			GOOS:      runtime.GOOS,
			GOARCH:    runtime.GOARCH,
		},
		Identity: pluginhost.Identity{
			PluginID:      "policy-plugin",
			Version:       "0.2.2",
			PackageDigest: packageDigest,
			Generation:    generation,
		},
		Config:      []byte(`{}`),
		Endpoint:    pluginhost.Endpoint{Network: "unix"},
		Requirement: requirement,
		Deadline:    3 * time.Second,
		GracePeriod: time.Second,
		Declaration: pluginhost.Declaration{
			PluginID:        "policy-plugin",
			ExtensionPoints: []string{"http.request"},
		},
	}
}

type batchErrorLauncher struct{}

func (batchErrorLauncher) Start(_ context.Context, _ string, _ []string, _ []string, _ io.Writer, _ pluginhost.Candidate) (pluginhost.Process, error) {
	return nil, os.ErrInvalid
}

func TestPluginRuntimeHostActivateBatchSerializesPerInstance(t *testing.T) {
	root := t.TempDir()
	store, err := storage.NewSQLiteStore(filepath.Join(root, "panel.db"), "local")
	if err != nil {
		t.Fatalf("NewSQLiteStore: %v", err)
	}
	defer store.Close()

	repo := &serializedBatchRepo{GormStore: store, stageDelay: 25 * time.Millisecond}
	processHost, err := pluginhost.New(filepath.Join(root, "runtime"), batchErrorLauncher{}, pluginhost.GRPCDialer{}, nil)
	if err != nil {
		t.Fatalf("pluginhost.New: %v", err)
	}
	runtimeHost, err := NewPluginRuntimeHost(processHost, repo)
	if err != nil {
		t.Fatalf("NewPluginRuntimeHost: %v", err)
	}
	defer runtimeHost.Close(context.Background())

	const callers = 4
	start := make(chan struct{})
	var wg sync.WaitGroup
	for index := 0; index < callers; index++ {
		index := index
		wg.Add(1)
		go func() {
			defer wg.Done()
			candidate := newBatchTestCandidate(t, root, "policy-default", "gen-"+string(rune('a'+index)), int64(644+index))
			<-start
			_, _ = runtimeHost.ActivateBatch(t.Context(), []pluginhost.Candidate{candidate})
		}()
	}
	close(start)
	wg.Wait()

	if maxOverlap := repo.maxInFlight.Load(); maxOverlap != 1 {
		t.Fatalf("max concurrent staged batch operations for same instance = %d, want 1", maxOverlap)
	}
	if repo.stageErrors.Load() != 0 {
		t.Fatalf("unexpected stage errors: %d", repo.stageErrors.Load())
	}
	if repo.failErrors.Load() != 0 {
		t.Fatalf("unexpected candidate failure report errors (generation race): %d", repo.failErrors.Load())
	}
}
