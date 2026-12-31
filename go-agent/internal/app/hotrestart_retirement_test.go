//go:build !integration

package app

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/core"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/hotrestart"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
)

type retirementUpdater struct{ activate func(context.Context) error }

func (*retirementUpdater) Stage(context.Context, model.VersionPackage) (string, error) {
	return "/staged/nre-agent", nil
}

func (u *retirementUpdater) Activate(ctx context.Context, _, _ string) error { return u.activate(ctx) }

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
