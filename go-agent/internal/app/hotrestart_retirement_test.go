//go:build !integration

package app

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/core"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/generation"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/hotrestart"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
)

type retirementUpdater struct{ activate func(context.Context) error }

func (*retirementUpdater) Stage(context.Context, model.VersionPackage) (string, error) {
	return "/staged/nre-agent", nil
}
func (u *retirementUpdater) Activate(ctx context.Context, _, _ string) error { return u.activate(ctx) }

func TestHotRestartRetirementDoesNotWaitForItsOwnPackageActivation(t *testing.T) {
	store, err := core.NewFilesystem(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	desired := Snapshot{Revision: 18}
	if err := store.SaveDesiredSnapshot(desired); err != nil {
		t.Fatal(err)
	}
	digest := mustHotRestartSnapshotDigest(t, desired)
	if err := store.SaveGenerationJournal(model.GenerationJournal{Version: 1, Active: &model.GenerationRecord{
		GenerationID: "generation-18", RuntimeGenerationID: "generation-18", Revision: 18,
		SnapshotDigest: digest, RuntimeSnapshotHash: digest, Phase: model.GenerationPhaseActive,
		Lease: model.RevisionLease{Revision: 18, LeaseID: "lease-18"},
	}}); err != nil {
		t.Fatal(err)
	}
	stages := core.NewPackageStageCoordinator()
	app := &App{store: store, cfg: Config{DataDir: t.TempDir()}, packageStages: stages, runCtx: t.Context()}
	var order []string
	app.hotRestartStart = func(context.Context, hotrestart.Launch) (hotRestartProcess, error) {
		return &recordingHotRestartProcess{order: &order}, nil
	}
	app.hotRestartDrain = func(context.Context, hotrestart.Identity) error { return nil }
	supervised := make(chan struct{})
	app.hotRestartSupervise = func(context.Context, hotRestartProcess, string, hotrestart.Identity) error {
		close(supervised)
		return nil
	}
	updater := &retirementUpdater{activate: func(ctx context.Context) error {
		return app.hotRestartReplacement(ctx, "/staged/nre-agent", nil, nil)
	}}
	pkg := model.VersionPackage{Platform: "linux-amd64", Filename: "nre-agent", URL: "https://example.test/agent", SHA256: strings.Repeat("a", 64), Size: 1024}
	done := make(chan error, 1)
	go func() {
		for {
			err := stages.Handle(t.Context(), updater, pkg, "next")
			if errors.Is(err, core.ErrRestartRequested) {
				done <- err
				return
			}
			select {
			case <-t.Context().Done():
				done <- t.Context().Err()
				return
			case <-time.After(time.Millisecond):
			}
		}
	}()
	select {
	case <-supervised:
	case <-time.After(2 * time.Second):
		t.Fatal("retired parent deadlocked before supervision inside package activation")
	}
	select {
	case err := <-done:
		if !errors.Is(err, core.ErrRestartRequested) {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("package activation did not finish")
	}
	if err := app.Close(); err != nil {
		t.Fatal(err)
	}
	if stages.Pending() {
		t.Fatal("completed coordinator still owns an unfinished update")
	}
}

func (*retirementUpdater) Preflight(model.VersionPackage) error { return nil }

func TestHotRestartRootUnwindsActivationBeforeSupervising(t *testing.T) {
	dir := t.TempDir()
	store, err := core.NewFilesystem(dir)
	if err != nil {
		t.Fatal(err)
	}
	pkg := &model.VersionPackage{Platform: "linux-amd64", Filename: "nre-agent", URL: "https://example.test/agent", SHA256: strings.Repeat("a", 64), Size: 1024}
	desired := Snapshot{Revision: 18, DesiredVersion: "next", VersionPackage: pkg}
	digest := mustHotRestartSnapshotDigest(t, desired)
	if err := store.SaveDesiredSnapshot(desired); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveGenerationJournal(model.GenerationJournal{Version: 1, Active: &model.GenerationRecord{
		GenerationID: "g18", RuntimeGenerationID: "g18", Revision: 18, SnapshotDigest: digest, RuntimeSnapshotHash: digest,
		Phase: model.GenerationPhaseActive, Lease: model.RevisionLease{Revision: 18, LeaseID: "lease18"},
	}}); err != nil {
		t.Fatal(err)
	}
	updater := &retirementUpdater{}
	app := newAppWithAllDeps(Config{DataDir: dir, HeartbeatInterval: time.Millisecond}, store, &slowPackageSyncClient{snapshot: desired}, updater, nil)
	returned := false
	updater.activate = func(ctx context.Context) error {
		defer func() { returned = true }()
		return app.hotRestartReplacement(ctx, "/staged/nre-agent", nil, nil)
	}
	var order []string
	app.hotRestartStart = func(context.Context, hotrestart.Launch) (hotRestartProcess, error) {
		return &recordingHotRestartProcess{order: &order}, nil
	}
	app.hotRestartDrain = func(context.Context, hotrestart.Identity) error { return nil }
	supervised := false
	app.hotRestartSupervise = func(context.Context, hotRestartProcess, string, hotrestart.Identity) error {
		supervised = true
		if !returned || app.packageStages != nil || app.runtime != nil || app.updater != nil || app.rpcProcesses != nil || app.processStreams != nil || app.processPackets != nil {
			t.Fatal("supervisor retained package activation or old data plane")
		}
		return nil
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	if err := app.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if !supervised || !app.RestartRequested() {
		t.Fatal("lost worker supervision")
	}
	if err := app.SyncNow(ctx); !errors.Is(err, core.ErrRestartRequested) {
		t.Fatalf("retired supervisor retried sync: %v", err)
	}
}

func TestHotRestartIntermediateWorkerDoesNotBecomeSupervisor(t *testing.T) {
	store, err := core.NewFilesystem(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	desired := Snapshot{Revision: 18}
	digest := mustHotRestartSnapshotDigest(t, desired)
	if err := store.SaveDesiredSnapshot(desired); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveGenerationJournal(model.GenerationJournal{Version: 1, Active: &model.GenerationRecord{
		GenerationID: "g18", RuntimeGenerationID: "g18", Revision: 18, SnapshotDigest: digest, RuntimeSnapshotHash: digest,
		Phase: model.GenerationPhaseActive, Lease: model.RevisionLease{Revision: 18, LeaseID: "lease18"},
	}}); err != nil {
		t.Fatal(err)
	}
	var order []string
	app := &App{store: store, hotRestartChild: true, hotRestartStart: func(context.Context, hotrestart.Launch) (hotRestartProcess, error) {
		return &recordingHotRestartProcess{order: &order}, nil
	}, hotRestartSupervise: func(context.Context, hotRestartProcess, string, hotrestart.Identity) error {
		t.Fatal("intermediate process became supervisor")
		return nil
	}}
	if err := app.hotRestartReplacement(t.Context(), "/staged/nre-agent", nil, nil); !errors.Is(err, core.ErrRestartRequested) {
		t.Fatal(err)
	}
}

type retirementSession struct{}

func (retirementSession) ForceClose(context.Context, string) error { return nil }
func (retirementSession) Destroy(context.Context) error            { return nil }

func TestHotRestartWaitsForOlderDrainAndPublishesReceipt(t *testing.T) {
	root := t.TempDir()
	store, err := core.NewFilesystem(root)
	if err != nil {
		t.Fatal(err)
	}
	record := func(id string, revision int64) model.GenerationRecord {
		return model.GenerationRecord{GenerationID: id, RuntimeGenerationID: "runtime-" + id, RuntimeSnapshotHash: "hash-" + id, Revision: revision, Acknowledged: true, Phase: model.GenerationPhaseActive, Lease: model.RevisionLease{LeaseID: "lease-" + id, Revision: revision, AgentID: "node"}}
	}
	a, b := record("a", 1), record("b", 2)
	if err := store.SaveGenerationJournal(model.GenerationJournal{Version: 1, AgentID: "node", Active: &b, Draining: []model.GenerationRecord{a}}); err != nil {
		t.Fatal(err)
	}
	app := &App{store: store, generations: core.NewManagedGenerationManager(nil, nil, time.Minute)}
	c := app.generations.DrainController()
	if err := c.Activate(t.Context(), generation.Generation{ID: a.RuntimeGenerationID, Revision: 1, Resource: retirementSession{}}, nil, time.Minute); err != nil {
		t.Fatal(err)
	}
	handle, err := c.RegisterSession(a.RuntimeGenerationID, generation.EntityKey{Module: "l4", ID: "1"}, "stream", retirementSession{})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Activate(t.Context(), generation.Generation{ID: b.RuntimeGenerationID, Revision: 2, Resource: retirementSession{}}, nil, time.Minute); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- app.drainHotRestartParent(ctx, hotrestart.Identity{GenerationID: b.RuntimeGenerationID})
	}()
	waitForAppCondition(t, time.Second, func() bool { return !c.Snapshot().Generations[1].CompletedAt.IsZero() })
	select {
	case err := <-done:
		t.Fatalf("returned with A still serving: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	handle.Finish()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(root, "generation-drain-*.json"))
	if err != nil || len(files) != 1 {
		t.Fatalf("expected one predecessor receipt: %v %v", files, err)
	}
	j, err := store.LoadGenerationJournal()
	if err != nil || j.Active.GenerationID != "b" || len(j.Draining) != 1 || j.Draining[0].DrainResult != nil {
		t.Fatalf("retiring process mutated journal: %+v %v", j, err)
	}
}
