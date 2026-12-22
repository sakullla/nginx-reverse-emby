//go:build !integration

package app

import (
	"context"
	"crypto/sha256"

	"errors"
	"fmt"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/control"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/core"
	"net"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/hotrestart"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	agentmodule "github.com/sakullla/nginx-reverse-emby/go-agent/internal/module"

	modulehttp "github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/http"
	modulel4 "github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/l4"
	modulerelay "github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/relay"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/neterr"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/observability"

	pluginrpc "github.com/sakullla/nginx-reverse-emby/go-agent/internal/plugins/rpc"

	"os"
	"path/filepath"

	"reflect"
	"slices"

	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestHealthReportsBeforeThirtySecondHeartbeat(t *testing.T) {
	store, err := core.NewFilesystem(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		const id = "health-30"
		start := time.Now()
		group := &observability.HealthGroup{}
		group.Add(id, 1, 4, "http", 0, model.HealthCheck{IntervalSeconds: 1, TimeoutSeconds: 1, Failures: 2, Recoveries: 2}, func(context.Context) (int, error) {
			if time.Since(start) < 5*time.Second {
				return 503, nil
			}
			return 200, nil
		})
		group.Start(nil)
		defer group.Stop()
		seenFailure, seenRecovery := false, false
		var last time.Time
		client := syncClientFunc(func(context.Context, SyncRequest) (Snapshot, error) {
			for _, s := range observability.DefaultBusinessMetrics().SnapshotHealth(id) {
				if !s.CheckedAt.After(last) {
					continue
				}
				last = s.CheckedAt
				if s.State == "unhealthy" {
					seenFailure = true
				}
				if seenFailure && s.State == "healthy" {
					seenRecovery = true
				}
			}
			if time.Since(start) >= 30*time.Second {
				cancel()
			}
			return Snapshot{}, nil
		})
		app := newAppWithAllDeps(Config{AgentID: id, DataDir: t.TempDir(), HeartbeatInterval: 30 * time.Second}, store, client, nil, nil)
		defer app.Close()
		if err := app.runControlLoop(ctx, Snapshot{}); err != nil || !seenFailure || !seenRecovery {
			t.Fatalf("heartbeat lost 5s outage and recovery: failure=%t recovery=%t err=%v", seenFailure, seenRecovery, err)
		}
	})
}

type slowPackageSyncClient struct {
	snapshot Snapshot
	calls    atomic.Int32
}

func (c *slowPackageSyncClient) Sync(context.Context, SyncRequest) (Snapshot, error) {
	c.calls.Add(1)
	return c.snapshot, nil
}

type blockingPackageUpdater struct {
	started       chan struct{}
	release       chan struct{}
	startedOnce   sync.Once
	stageCalls    atomic.Int32
	activateCalls atomic.Int32
}

func (u *blockingPackageUpdater) Preflight(model.VersionPackage) error { return nil }

func (u *blockingPackageUpdater) Stage(ctx context.Context, _ model.VersionPackage) (string, error) {
	u.stageCalls.Add(1)
	u.startedOnce.Do(func() { close(u.started) })
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-u.release:
		return "staged/nre-agent", nil
	}
}

func (u *blockingPackageUpdater) Activate(context.Context, string, string) error {
	u.activateCalls.Add(1)
	return core.ErrRestartRequested
}

func TestSlowPackageStageDoesNotBlockPeriodicHeartbeats(t *testing.T) {
	store, err := core.NewFilesystem(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	oldSnapshot := Snapshot{
		Revision: 7, DesiredVersion: "1.0.0",
		Rules: []model.HTTPRule{{ID: 41}}, L4Rules: []model.L4Rule{{ID: 42}},
		EgressProfiles: []model.EgressProfile{}, RelayListeners: []model.RelayListener{},
		Certificates: []model.ManagedCertificateBundle{}, CertificatePolicies: []model.ManagedCertificatePolicy{},
		PluginPolicies: []model.PluginPolicy{}, PluginGenerations: []model.PluginGeneration{},
		PluginDependencies: []model.PluginDependencyEdge{},
	}
	if err := store.SaveDesiredSnapshot(oldSnapshot); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveAppliedSnapshot(oldSnapshot); err != nil {
		t.Fatal(err)
	}

	packageSnapshot := oldSnapshot
	packageSnapshot.Revision = 8
	packageSnapshot.DesiredVersion = "2.0.0"
	packageSnapshot.VersionPackage = &model.VersionPackage{
		URL: "https://updates.example.test/nre-agent", SHA256: strings.Repeat("a", sha256.Size*2),
		Platform: "linux-amd64", Filename: "nre-agent-linux-amd64", Size: 1024,
	}
	client := &slowPackageSyncClient{snapshot: packageSnapshot}
	updater := &blockingPackageUpdater{started: make(chan struct{}), release: make(chan struct{})}
	app := newAppWithAllDeps(Config{
		DataDir: t.TempDir(), HeartbeatInterval: 5 * time.Millisecond,
		RuntimePackageSHA256: strings.Repeat("b", sha256.Size*2),
	}, store, client, updater, nil)
	if err := app.runtime.Apply(t.Context(), Snapshot{}, oldSnapshot); err != nil {
		t.Fatal(err)
	}

	runCtx, cancel := context.WithCancel(t.Context())
	defer cancel()
	runDone := make(chan error, 1)
	go func() { runDone <- app.runControlLoop(runCtx, oldSnapshot) }()

	select {
	case <-updater.started:
	case <-time.After(time.Second):
		t.Fatal("package Stage did not start")
	}
	waitForAppCondition(t, time.Second, func() bool { return client.calls.Load() >= 4 })
	if got := updater.stageCalls.Load(); got != 1 {
		t.Fatalf("Stage calls during slow download = %d, want 1", got)
	}
	if got := updater.activateCalls.Load(); got != 0 {
		t.Fatalf("Activate calls before package ready = %d, want 0", got)
	}
	applied, err := store.LoadAppliedSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	if applied.Revision != oldSnapshot.Revision || app.runtime.ActiveSnapshot().Revision != oldSnapshot.Revision {
		t.Fatalf("staging changed applied/runtime revision: durable=%d runtime=%d", applied.Revision, app.runtime.ActiveSnapshot().Revision)
	}
	if !reflect.DeepEqual(app.runtime.ActiveSnapshot().Rules, oldSnapshot.Rules) ||
		!reflect.DeepEqual(app.runtime.ActiveSnapshot().L4Rules, oldSnapshot.L4Rules) {
		t.Fatal("staging changed the active HTTP/L4 data plane")
	}

	close(updater.release)
	select {
	case err := <-runDone:
		if err != nil {
			t.Fatalf("runControlLoop() error = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("ready package was not activated by a later heartbeat")
	}
	if got := updater.activateCalls.Load(); got != 1 {
		t.Fatalf("Activate calls after package ready = %d, want 1", got)
	}
}

func TestAdoptedAgentRetriesFirstSyncWithNoAppliedSnapshot(t *testing.T) {
	store, err := core.NewFilesystem(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	calls := 0
	client := syncClientFunc(func(context.Context, SyncRequest) (Snapshot, error) {
		calls++
		if calls == 1 {
			return Snapshot{}, errors.New("temporary carrier interruption")
		}
		cancel()
		return Snapshot{}, nil
	})
	app := newAppWithAllDeps(Config{DataDir: t.TempDir(), HeartbeatInterval: 5 * time.Millisecond}, store, client, nil, nil)
	migration := &agentControlMigration{}
	migration.adopted.Store(true)
	app.remotePKIHeartbeat = &remotePKIHeartbeatHandler{controlMigration: migration}
	t.Cleanup(func() {
		app.remotePKIHeartbeat = nil
		_ = app.Close()
	})
	if err := app.runControlLoop(ctx, Snapshot{}); err != nil || calls < 2 {
		t.Fatalf("startup did not retry through the adopted carrier: calls=%d err=%v", calls, err)
	}
}

func waitForAppCondition(t *testing.T, timeout time.Duration, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("condition was not met before timeout")
}

func TestNewWiresRPCHostAsPluginCaller(t *testing.T) {
	t.Parallel()
	app, err := New(Config{DataDir: t.TempDir(), AgentID: "edge-a", AgentName: "edge-a"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })
	if app.taskClient == nil || app.taskClient.PluginCaller() == nil {
		t.Fatal("production TaskClient left PluginCaller unbound")
	}
	if app.taskClient.PluginCaller() != app.PluginRPCHost() {
		t.Fatal("production PluginCaller is not the local RPC host")
	}
	if !app.PluginRPCHost().PublicCertificateTLSBound() {
		t.Fatal("production RPC host has no public certificate TLS terminator")
	}
}

func TestCapabilityAuditDefaultsOffWithoutRuntimeOrFilesystemEffects(t *testing.T) {
	for _, existing := range []bool{false, true} {
		t.Run(map[bool]string{false: "fresh", true: "preexisting file"}[existing], func(t *testing.T) {
			dataDir := t.TempDir()
			auditPath := filepath.Join(dataDir, "audit", "plugin-capabilities.jsonl")
			if existing {
				if err := os.MkdirAll(filepath.Dir(auditPath), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(auditPath, []byte("legacy-audit\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			app, err := New(Config{DataDir: dataDir, AgentID: "edge-a", AgentName: "edge-a"})
			if err != nil {
				t.Fatal(err)
			}
			if app.capabilityAudit != nil || app.CapabilityAuditStatus().Enabled {
				t.Fatal("default-off App created capability audit runtime")
			}
			if err := app.Close(); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(auditPath)
			if existing {
				if err != nil || string(data) != "legacy-audit\n" {
					t.Fatalf("default-off App changed old audit: %q %v", data, err)
				}
			} else if !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("default-off App created audit path: %q %v", data, err)
			}
		})
	}
}

func TestCapabilityAuditEnabledCreatesBoundedAsyncRuntime(t *testing.T) {
	dataDir := t.TempDir()
	cfg := Config{DataDir: dataDir, AgentID: "edge-a", AgentName: "edge-a", CapabilityAudit: model.DefaultCapabilityAuditConfig()}
	cfg.CapabilityAudit.Enabled = true
	app, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if app.capabilityAudit == nil || !app.CapabilityAuditStatus().Enabled {
		t.Fatal("enabled App omitted capability audit runtime")
	}
	auditPath := filepath.Join(dataDir, "audit", "plugin-capabilities.jsonl")
	waitForAppCondition(t, 2*time.Second, func() bool {
		_, err := os.Stat(auditPath)
		return err == nil
	})
	if err := app.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestRPCRuntimeRootIsolatedAcrossHotRestartProcesses(t *testing.T) {
	shared := t.TempDir()
	parentRoot := rpcProcessRuntimeRoot(shared, 101)
	childRoot := rpcProcessRuntimeRoot(shared, 202)
	if parentRoot == childRoot {
		t.Fatal("hot restart parent and child share an RPC runtime root")
	}
	wantBase := filepath.Join(shared, "plugins", "rpc-runtime")
	if filepath.Dir(parentRoot) != wantBase || filepath.Dir(childRoot) != wantBase {
		t.Fatalf("RPC process roots are outside the managed base: parent=%q child=%q", parentRoot, childRoot)
	}

	generation := "accelerator-sources-default-generation-414"
	parentGeneration := filepath.Join(parentRoot, generation)
	childGeneration := filepath.Join(childRoot, generation)
	if err := os.MkdirAll(parentGeneration, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(childGeneration, 0o700); err != nil {
		t.Fatal(err)
	}
	childEndpoint := filepath.Join(childGeneration, "provider.sock")
	if err := os.WriteFile(childEndpoint, []byte("child"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(parentGeneration); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(childEndpoint); err != nil {
		t.Fatalf("retiring the parent generation removed the child endpoint: %v", err)
	}
}

func TestHotRestartReplacementRunsSupervisorActivationDrainAndAuthority(t *testing.T) {
	store, err := core.NewFilesystem(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	desired := Snapshot{Revision: 18, DesiredVersion: "2.0.0"}
	desiredDigest := mustHotRestartSnapshotDigest(t, desired)
	if err := store.SaveDesiredSnapshot(desired); err != nil {
		t.Fatal(err)
	}
	journal := model.GenerationJournal{Version: 1, Candidate: &model.GenerationRecord{
		GenerationID: "attempt-generation-18", RuntimeGenerationID: "runtime-generation-18",
		RuntimeSnapshotHash: desiredDigest, Revision: 18, SnapshotDigest: desiredDigest, Phase: model.GenerationPhaseStarted,
		Lease: model.RevisionLease{Revision: 18, LeaseID: "lease-18"},
	}}
	if err := store.SaveGenerationJournal(journal); err != nil {
		t.Fatal(err)
	}

	var order []string
	process := &recordingHotRestartProcess{order: &order}
	app := &App{cfg: Config{DataDir: t.TempDir()}, store: store, runCtx: t.Context()}
	taskDone := make(chan struct{})
	close(taskDone)
	app.taskRunCancel = func() { order = append(order, "task-stop") }
	app.taskRunDone = taskDone
	app.hotRestartStart = func(_ context.Context, launch hotrestart.Launch) (hotRestartProcess, error) {
		order = append(order, "start")
		if launch.Binary != "/staged/nre-agent" || launch.Identity.Revision != 18 || launch.Identity.GenerationID != "runtime-generation-18" ||
			launch.Identity.LeaseID != "lease-18" || launch.Identity.SnapshotDigest != desiredDigest {
			t.Fatalf("launch = %+v", launch)
		}
		if launch.AuthorityJournal == "" {
			t.Fatal("authority journal path is empty")
		}
		return process, nil
	}
	app.hotRestartDrain = func(context.Context, hotrestart.Identity) error {
		order = append(order, "drain")
		return nil
	}

	err = app.hotRestartReplacement(t.Context(), "/staged/nre-agent", []string{"/staged/nre-agent", "serve"}, []string{"NRE_AGENT_VERSION=2.0.0"})
	if !errors.Is(err, core.ErrRestartRequested) {
		t.Fatalf("hotRestartReplacement() error = %v, want restart requested", err)
	}
	if want := []string{"start", "activate", "authority", "task-stop", "drain", "wait"}; !reflect.DeepEqual(order, want) {
		t.Fatalf("replacement order = %v, want %v", order, want)
	}
}

func TestHotRestartReplacementAbortsAndRetainsParentOnFailure(t *testing.T) {
	store, err := core.NewFilesystem(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	desired := Snapshot{Revision: 18}
	if err := store.SaveDesiredSnapshot(desired); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveGenerationJournal(model.GenerationJournal{Version: 1, Candidate: &model.GenerationRecord{
		GenerationID: "generation-18", RuntimeGenerationID: "generation-18",
		RuntimeSnapshotHash: mustHotRestartSnapshotDigest(t, desired), Revision: 18, SnapshotDigest: mustHotRestartSnapshotDigest(t, desired),
		Phase: model.GenerationPhaseStarted, Lease: model.RevisionLease{Revision: 18, LeaseID: "lease-18"},
	}}); err != nil {
		t.Fatal(err)
	}

	var order []string
	process := &recordingHotRestartProcess{order: &order, activateErr: errors.New("child activation failed")}
	app := &App{cfg: Config{DataDir: t.TempDir()}, store: store, runCtx: t.Context()}
	app.hotRestartStart = func(context.Context, hotrestart.Launch) (hotRestartProcess, error) {
		order = append(order, "start")
		return process, nil
	}
	err = app.hotRestartReplacement(t.Context(), "/staged/nre-agent", nil, nil)
	if err == nil || errors.Is(err, core.ErrRestartRequested) || !strings.Contains(err.Error(), "child activation failed") {
		t.Fatalf("hotRestartReplacement() error = %v", err)
	}
	if want := []string{"start", "activate", "abort"}; !reflect.DeepEqual(order, want) {
		t.Fatalf("failure order = %v, want %v", order, want)
	}
}

func TestHotRestartLaunchStatePreservesLegacySnapshotEncodingAcrossSchemaUpgrade(t *testing.T) {
	root := t.TempDir()
	store, err := core.NewFilesystem(root)
	if err != nil {
		t.Fatal(err)
	}
	legacySnapshot := []byte(`{"desired_version":"","desired_revision":61,"agent_config":{},"ddns_config":{"enabled":true,"domain":"edge.example.com","ipv4":{"enabled":true,"source":"public_api"},"ipv6":{"enabled":false,"source":"public_api"}},"rules":[],"l4_rules":[],"egress_profiles":[],"relay_listeners":[],"certificates":[],"certificate_policies":[]}`)
	legacyDigest := fmt.Sprintf("%x", sha256.Sum256(legacySnapshot))
	if err := os.WriteFile(filepath.Join(root, "desired-snapshot.json"), legacySnapshot, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveGenerationJournal(model.GenerationJournal{Version: 1, Active: &model.GenerationRecord{
		GenerationID: "attempt-generation-61", RuntimeGenerationID: "generation-61-" + legacyDigest[:16],
		RuntimeSnapshotHash: legacyDigest, Revision: 61, SnapshotDigest: "verified-revision-digest",
		Phase: model.GenerationPhaseActive, Lease: model.RevisionLease{Revision: 61, LeaseID: "lease-61"},
	}}); err != nil {
		t.Fatal(err)
	}
	decoded, err := store.LoadDesiredSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	currentDigest := mustHotRestartSnapshotDigest(t, decoded)
	if currentDigest == legacyDigest {
		t.Fatal("test precondition failed: current schema encoding did not change the legacy snapshot digest")
	}

	app := &App{store: store}
	identity, _, err := app.hotRestartLaunchState()
	if err != nil {
		t.Fatalf("hotRestartLaunchState() error = %v", err)
	}
	if identity.SnapshotDigest != "verified-revision-digest" || identity.GenerationID != "generation-61-"+legacyDigest[:16] {
		t.Fatalf("hot restart identity = %+v", identity)
	}
}

func TestHotRestartLaunchStateRecoversDesiredSnapshotAfterFailedCandidate(t *testing.T) {
	store, err := core.NewFilesystem(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	applied := Snapshot{Revision: 682, DesiredVersion: "1.5.36"}
	failedDesired := Snapshot{Revision: 685, DesiredVersion: "1.5.36"}
	if err := store.SaveAppliedSnapshot(applied); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveDesiredSnapshot(failedDesired); err != nil {
		t.Fatal(err)
	}
	activeHash := strings.Repeat("a", sha256.Size*2)
	if err := store.SaveGenerationJournal(model.GenerationJournal{
		Version: 1,
		AgentID: "edge-a",
		Active: &model.GenerationRecord{
			GenerationID:        "generation-682-active",
			RuntimeGenerationID: "generation-682-" + activeHash[:16],
			RuntimeSnapshotHash: activeHash,
			Revision:            682,
			SnapshotDigest:      activeHash,
			Phase:               model.GenerationPhaseActive,
			Lease:               model.RevisionLease{Revision: 682, LeaseID: "lease-682", DrainTimeoutSeconds: 600},
		},
		Candidate: &model.GenerationRecord{
			GenerationID:        "generation-685-failed",
			RuntimeGenerationID: "generation-685-failed",
			RuntimeSnapshotHash: strings.Repeat("b", sha256.Size*2),
			Revision:            685,
			SnapshotDigest:      strings.Repeat("b", sha256.Size*2),
			Phase:               model.GenerationPhaseFailed,
			ErrorCode:           "apply_failed",
			ErrorMessage:        "wasm init: guest_failure",
			Lease:               model.RevisionLease{Revision: 685, LeaseID: "lease-685", DrainTimeoutSeconds: 600},
		},
	}); err != nil {
		t.Fatal(err)
	}

	app := &App{store: store}
	identity, _, err := app.hotRestartLaunchState()
	if err != nil {
		t.Fatalf("hotRestartLaunchState() error = %v", err)
	}
	if identity.Revision != 682 || identity.LeaseID != "lease-682" || identity.GenerationID != "generation-682-"+activeHash[:16] {
		t.Fatalf("hot restart identity = %+v, want active rev 682", identity)
	}
	restoredDesired, err := store.LoadDesiredSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	if restoredDesired.Revision != 682 {
		t.Fatalf("restored desired snapshot revision = %d, want 682", restoredDesired.Revision)
	}
	identity.LaunchEpoch = "epoch-test"
	if err := app.validateHotRestartIdentity(identity, restoredDesired); err != nil {
		t.Fatalf("child validateHotRestartIdentity() error = %v", err)
	}
}

func TestStartupRuntimeIdentityIgnoresUncutoverCandidate(t *testing.T) {
	store, err := core.NewFilesystem(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	activeHash := strings.Repeat("a", sha256.Size*2)
	candidateHash := strings.Repeat("b", sha256.Size*2)
	if err := store.SaveGenerationJournal(model.GenerationJournal{
		Version: 1,
		Active: &model.GenerationRecord{
			Revision: 61, Phase: model.GenerationPhaseActive,
			RuntimeSnapshotHash: activeHash, RuntimeGenerationID: "generation-61-" + activeHash[:16],
		},
		Candidate: &model.GenerationRecord{
			Revision: 61, Phase: model.GenerationPhaseStarted,
			RuntimeSnapshotHash: candidateHash, RuntimeGenerationID: "generation-61-" + candidateHash[:16],
		},
	}); err != nil {
		t.Fatal(err)
	}

	app := &App{store: store}
	got, err := app.durableRuntimeSnapshotHash(61)
	if err != nil {
		t.Fatal(err)
	}
	if got != activeHash {
		t.Fatalf("durableRuntimeSnapshotHash() = %q, want active hash %q", got, activeHash)
	}
}

type recordingHotRestartProcess struct {
	order        *[]string
	activateErr  error
	authorityErr error
	abortErr     error
}

func (p *recordingHotRestartProcess) Activate(context.Context) error {
	*p.order = append(*p.order, "activate")
	return p.activateErr
}

func (p *recordingHotRestartProcess) TransferAuthority(context.Context) error {
	*p.order = append(*p.order, "authority")
	return p.authorityErr
}

func (p *recordingHotRestartProcess) Wait() error {
	*p.order = append(*p.order, "wait")
	return nil
}

func (p *recordingHotRestartProcess) Signal(os.Signal) error {
	*p.order = append(*p.order, "signal")
	return nil
}

func (p *recordingHotRestartProcess) Abort() error {
	*p.order = append(*p.order, "abort")
	return p.abortErr
}

type recordingProcessStreamAuthority struct{ order *[]string }

func (a recordingProcessStreamAuthority) Pause() error {
	*a.order = append(*a.order, "pause")
	return nil
}

func (a recordingProcessStreamAuthority) Resume() error {
	*a.order = append(*a.order, "resume")
	return nil
}

func TestHotRestartStreamActivationResumesParentWhenAbortFails(t *testing.T) {
	var order []string
	abortErr := errors.New("child termination unconfirmed")
	process := &hotRestartStreamProcess{
		hotRestartProcess: &recordingHotRestartProcess{
			order: &order, activateErr: errors.New("activation failed"), abortErr: abortErr,
		},
		parent: recordingProcessStreamAuthority{order: &order},
	}
	if err := process.Activate(t.Context()); !errors.Is(err, abortErr) {
		t.Fatalf("Activate() error = %v, want abort failure", err)
	}
	if want := []string{"pause", "activate", "abort", "resume"}; !reflect.DeepEqual(order, want) {
		t.Fatalf("unconfirmed termination order = %v, want %v", order, want)
	}
}

func mustHotRestartSnapshotDigest(t *testing.T, snapshot Snapshot) string {
	t.Helper()
	digest, err := hotRestartSnapshotDigest(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	return digest
}

func TestSnapshotActivatorRestoresOutboundProxyOnRegistryFailure(t *testing.T) {
	previousProxy := modulerelay.OutboundProxyURL()
	t.Cleanup(func() { modulerelay.SetOutboundProxyURL(previousProxy) })
	modulerelay.SetOutboundProxyURL("socks://127.0.0.1:1080")

	failErr := errors.New("module activation failed")
	registry := agentmodule.NewRegistry()
	mustRegisterAppModule(t, registry, appApplyFuncModule{
		name:  "later",
		apply: func(context.Context, agentmodule.ApplyRequest) error { return failErr },
	})
	activator := appSnapshotActivator(registry)

	err := activator(context.Background(),
		Snapshot{AgentConfig: model.AgentConfig{OutboundProxyURL: "socks://127.0.0.1:1080"}},
		Snapshot{AgentConfig: model.AgentConfig{OutboundProxyURL: "socks://127.0.0.1:2080"}},
	)
	if !errors.Is(err, failErr) {
		t.Fatalf("activator() error = %v, want %v", err, failErr)
	}
	if got := modulerelay.OutboundProxyURL(); got != "socks://127.0.0.1:1080" {
		t.Fatalf("OutboundProxyURL() after failed activation = %q, want previous proxy", got)
	}
}

type appProviderModule struct {
	name     string
	provides agentmodule.ProviderRef
	provider any
}

func (m appProviderModule) Name() string { return m.name }

func (m appProviderModule) Descriptor() agentmodule.ModuleDescriptor {
	return agentmodule.ModuleDescriptor{Name: m.name, Provides: []agentmodule.ProviderRef{m.provides}}
}

func (m appProviderModule) RegisterProviders(reg agentmodule.ProviderRegistry) error {
	return reg.Provide(m.provides, m.provider)
}

func (m appProviderModule) Capabilities(agentmodule.SnapshotView) []agentmodule.Capability {
	return nil
}

func (m appProviderModule) Apply(context.Context, agentmodule.ApplyRequest) error { return nil }

func (m appProviderModule) Stop(context.Context) error { return nil }

type appApplyFuncModule struct {
	name  string
	apply func(context.Context, agentmodule.ApplyRequest) error
}

func (m appApplyFuncModule) Name() string { return m.name }

func (m appApplyFuncModule) Descriptor() agentmodule.ModuleDescriptor {
	return agentmodule.ModuleDescriptor{Name: m.name}
}

func (m appApplyFuncModule) RegisterProviders(agentmodule.ProviderRegistry) error {
	return nil
}

func (m appApplyFuncModule) Capabilities(agentmodule.SnapshotView) []agentmodule.Capability {
	return nil
}

func (m appApplyFuncModule) Apply(ctx context.Context, req agentmodule.ApplyRequest) error {
	if m.apply == nil {
		return nil
	}
	return m.apply(ctx, req)
}

func (m appApplyFuncModule) Stop(context.Context) error { return nil }

func mustRegisterAppModule(t *testing.T, registry *agentmodule.Registry, candidate agentmodule.Module) {
	t.Helper()
	if err := registry.Register(candidate); err != nil {
		t.Fatalf("Register(%s) error = %v", candidate.Name(), err)
	}
}

var _ pluginrpc.SecretRedeemer = (*control.SyncClient)(nil)

func TestAgentCapabilitiesAdvertiseServiceSnapshotV2(t *testing.T) {
	names := core.CapabilityNames(appCapabilitySource{platform: "linux", arch: "amd64"})
	for _, want := range []string{model.ServiceSnapshotCapability, "channel.reverse.v2", "l4.rule.acl.v1", pluginrpc.GenerationCapability} {
		if !slices.Contains(names, want) {
			t.Fatalf("agent capabilities %v lack %q", names, want)
		}
	}
}

func TestAgentCapabilitiesOmitPluginRPCGenerationOnWindows(t *testing.T) {
	for _, arch := range []string{"amd64", "arm64"} {
		t.Run("windows-"+arch, func(t *testing.T) {
			names := core.CapabilityNames(appCapabilitySource{platform: "windows", arch: arch})
			if slices.Contains(names, pluginrpc.GenerationCapability) {
				t.Fatalf("windows agent capabilities %v must not advertise %q", names, pluginrpc.GenerationCapability)
			}
			for _, want := range []string{
				"http_rules",
				"cert_install",
				"local_acme",
				"l4",
				"l4.rule.acl.v1",
				"channel.reverse.v2",
				"relay_quic",
				"egress_profiles",
				model.ServiceSnapshotCapability,
				core.PackageManifestCapability,
			} {
				if !slices.Contains(names, want) {
					t.Fatalf("windows agent capabilities %v lack native capability %q", names, want)
				}
			}
		})
	}
}

func TestModuleListenErrorsAreClassifiedWithNeterr(t *testing.T) {
	t.Run("http tcp conflict", func(t *testing.T) {
		occupied, err := net.Listen("tcp", "0.0.0.0:0")
		if err != nil {
			t.Fatalf("listen tcp: %v", err)
		}
		defer occupied.Close()
		port := occupied.Addr().(*net.TCPAddr).Port

		_, err = modulehttp.Start(t.Context(), []model.HTTPRule{{
			ID:          1,
			FrontendURL: fmt.Sprintf("http://conflict.example.test:%d", port),
			Backends:    []model.HTTPBackend{{URL: "http://127.0.0.1:8080"}},
		}}, nil, modulehttp.Providers{})
		if err == nil {
			t.Skip("OS allowed duplicate wildcard TCP bind; skipping")
		}
		var listenErr *neterr.ListenError
		if !errors.As(err, &listenErr) {
			t.Fatalf("HTTP Start error %T (%v) was not wrapped as *neterr.ListenError", err, err)
		}
		if listenErr.Port != port {
			t.Fatalf("HTTP ListenError.Port = %d, want %d", listenErr.Port, port)
		}
	})

	t.Run("l4 tcp conflict", func(t *testing.T) {
		occupied, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("listen tcp: %v", err)
		}
		defer occupied.Close()
		port := occupied.Addr().(*net.TCPAddr).Port

		_, err = modulel4.NewServer(t.Context(), []model.L4Rule{{
			ID:         10,
			Protocol:   "tcp",
			ListenHost: "127.0.0.1",
			ListenPort: port,
			Backends:   []model.L4Backend{{Host: "127.0.0.1", Port: 19999}},
		}}, nil, nil)
		if err == nil {
			t.Skip("OS allowed duplicate loopback TCP bind; skipping")
		}
		var listenErr *neterr.ListenError
		if !errors.As(err, &listenErr) {
			t.Fatalf("L4 TCP NewServer error %T (%v) was not wrapped as *neterr.ListenError", err, err)
		}
		if listenErr.Port != port {
			t.Fatalf("L4 TCP ListenError.Port = %d, want %d", listenErr.Port, port)
		}
	})

	t.Run("l4 udp conflict", func(t *testing.T) {
		occupied, err := net.ListenPacket("udp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("listen udp: %v", err)
		}
		defer occupied.Close()
		port := occupied.LocalAddr().(*net.UDPAddr).Port

		_, err = modulel4.NewServer(t.Context(), []model.L4Rule{{
			ID:         11,
			Protocol:   "udp",
			ListenHost: "127.0.0.1",
			ListenPort: port,
			Backends:   []model.L4Backend{{Host: "127.0.0.1", Port: 19999}},
		}}, nil, nil)
		if err == nil {
			t.Skip("OS allowed duplicate loopback UDP bind; skipping")
		}
		var listenErr *neterr.ListenError
		if !errors.As(err, &listenErr) {
			t.Fatalf("L4 UDP NewServer error %T (%v) was not wrapped as *neterr.ListenError", err, err)
		}
		if listenErr.Port != port {
			t.Fatalf("L4 UDP ListenError.Port = %d, want %d", listenErr.Port, port)
		}
	})
}
