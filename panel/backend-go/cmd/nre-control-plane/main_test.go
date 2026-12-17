package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/localagent"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func serviceCenterStartupConfig(t *testing.T) config.Config {
	t.Helper()
	if testing.Short() {
		t.Skip("SQLite-backed startup migration runs in the full test tier")
	}
	return config.Config{DataDir: t.TempDir(), DatabaseDriver: "sqlite", LocalAgentID: "local", TrafficStatsEnabled: true}
}

func seedStartupLegacyRules(t *testing.T, cfg config.Config) {
	t.Helper()
	ctx := context.Background()
	store, err := storage.NewConfiguredStore(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.InsertLegacyRuleRows(ctx, []storage.HTTPRuleRow{{
		ID: 3, AgentID: "local", EntryToken: "token-3", FrontendURL: "https://media.example.com",
		BackendsJSON: `[{"url":"http://127.0.0.1:8096"}]`, Enabled: true, Revision: 2,
	}}, []storage.L4RuleRow{{
		ID: 4, AgentID: "local", EntryToken: "token-4", Name: "ssh", Protocol: "tcp", ListenPort: 2222,
		BackendsJSON: `[{"host":"10.0.0.4","port":22}]`, ListenMode: "tcp", Enabled: true, Revision: 1,
	}}); err != nil {
		t.Fatal(err)
	}
}

func stubPreServiceCenterBackup(t *testing.T, exporter func(context.Context, config.Config, *storage.GormStore) ([]byte, error)) {
	t.Helper()
	previous := exportPreServiceCenterBackup
	exportPreServiceCenterBackup = exporter
	t.Cleanup(func() { exportPreServiceCenterBackup = previous })
}

func TestInitializeControlPlaneMigratesServiceCenterOnce(t *testing.T) {
	cfg := serviceCenterStartupConfig(t)
	seedStartupLegacyRules(t, cfg)
	exports := 0
	stubPreServiceCenterBackup(t, func(context.Context, config.Config, *storage.GormStore) ([]byte, error) {
		exports++
		return []byte("v1 archive"), nil
	})

	for run := 0; run < 2; run++ {
		if err := initializeControlPlane(context.Background(), cfg); err != nil {
			t.Fatalf("start %d: %v", run, err)
		}
	}
	if exports != 1 {
		t.Fatalf("backup exported %d times, want once", exports)
	}
	entries, err := os.ReadDir(filepath.Join(cfg.DataDir, "backups"))
	if err != nil || len(entries) != 2 {
		t.Fatalf("backups = %v err=%v", entries, err)
	}

	store, err := storage.NewConfiguredStore(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	services, err := store.ListServices(context.Background())
	if err != nil || len(services) != 2 || services[0].ID != 3 || services[0].Kind != storage.ServiceKindWeb || services[1].ID != 4 || services[1].Kind != storage.ServiceKindPort {
		t.Fatalf("services = %+v err=%v", services, err)
	}
	record, marked, err := store.LoadServiceCenterMigrationRecord(context.Background())
	if err != nil || !marked || record.Report.Services != 2 || !strings.HasPrefix(record.Backups.Archive, filepath.Join(cfg.DataDir, "backups")) {
		t.Fatalf("record = %+v marked=%v err=%v", record, marked, err)
	}
}

// The archive written before the service center migration must be a v1
// backup the importer accepts, produced by the production exporter. It keeps
// every rule-era row, including rows of agents deleted earlier.
func TestPreServiceCenterBackupArchiveImportsAsV1(t *testing.T) {
	cfg := serviceCenterStartupConfig(t)
	// The v1 exporter covers the rules of known agents; the embedded local
	// agent is enabled by default in production.
	cfg.EnableLocalAgent = true
	seedStartupLegacyRules(t, cfg)
	ctx := context.Background()
	orphanStore, err := storage.NewConfiguredStore(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := orphanStore.InsertLegacyRuleRows(ctx, []storage.HTTPRuleRow{{
		ID: 9, AgentID: "deleted-edge", EntryToken: "token-9", FrontendURL: "https://orphan.example.com",
		BackendsJSON: `[{"url":"http://10.0.0.9:80"}]`, Enabled: true, Revision: 1,
	}}, nil); err != nil {
		t.Fatal(err)
	}
	_ = orphanStore.Close()
	if err := initializeControlPlane(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	store, err := storage.NewConfiguredStore(cfg)
	if err != nil {
		t.Fatal(err)
	}
	record, marked, err := store.LoadServiceCenterMigrationRecord(ctx)
	_ = store.Close()
	if err != nil || !marked || record.Backups.Archive == "" {
		t.Fatalf("record = %+v marked=%v err=%v", record, marked, err)
	}
	archive, err := os.ReadFile(record.Backups.Archive)
	if err != nil {
		t.Fatal(err)
	}
	inspectCfg := serviceCenterStartupConfig(t)
	inspectStore, err := storage.NewConfiguredStore(inspectCfg)
	if err != nil {
		t.Fatal(err)
	}
	preview, err := service.NewBackupService(inspectCfg, inspectStore).Preview(ctx, archive)
	_ = inspectStore.Close()
	if err != nil {
		t.Fatal(err)
	}
	if counts := preview.Manifest.Counts; counts.HTTPRules != 2 || counts.L4Rules != 1 {
		t.Fatalf("pre-migration archive counts = %+v, want every legacy row including the orphan", counts)
	}

	restoreCfg := serviceCenterStartupConfig(t)
	restoreCfg.EnableLocalAgent = true
	restoreStore, err := storage.NewConfiguredStore(restoreCfg)
	if err != nil {
		t.Fatal(err)
	}
	defer restoreStore.Close()
	result, err := service.NewBackupService(restoreCfg, restoreStore).Import(ctx, archive)
	if err != nil {
		t.Fatalf("import pre-migration archive: %v", err)
	}
	if result.Manifest.PackageVersion != service.BackupPackageVersionV1 {
		t.Fatalf("archive package version = %d, want v1", result.Manifest.PackageVersion)
	}
	services, err := restoreStore.ListServices(ctx)
	// The orphan rule references an agent that no longer exists and is
	// skipped by the importer; the archive still preserves it.
	if err != nil || len(services) != 2 {
		t.Fatalf("restored services = %+v err=%v result=%+v", services, err, result)
	}
	kinds := map[string]storage.Service{}
	for _, item := range services {
		kinds[item.Kind] = item
	}
	if web := kinds[storage.ServiceKindWeb]; web.Entry.FrontendURL != "https://media.example.com" {
		t.Fatalf("restored web service = %+v", web)
	}
	if port := kinds[storage.ServiceKindPort]; port.Entry.ListenPort != 2222 {
		t.Fatalf("restored port service = %+v", port)
	}
}

func TestInitializeControlPlaneAbortsWithoutPreMigrationBackup(t *testing.T) {
	cfg := serviceCenterStartupConfig(t)
	seedStartupLegacyRules(t, cfg)
	for name, exporter := range map[string]func(context.Context, config.Config, *storage.GormStore) ([]byte, error){
		"exporter missing": nil,
		"exporter fails": func(context.Context, config.Config, *storage.GormStore) ([]byte, error) {
			return nil, errors.New("export failed")
		},
	} {
		stubPreServiceCenterBackup(t, exporter)
		err := initializeControlPlane(context.Background(), cfg)
		var migrationErr *storage.ServiceCenterMigrationError
		if !errors.As(err, &migrationErr) || migrationErr.Stage != "backup" {
			t.Fatalf("%s: err = %v", name, err)
		}
	}
	store, err := storage.NewConfiguredStore(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	rules, l4Rules, err := store.ListLegacyRuleRows(context.Background())
	if err != nil || len(rules) != 1 || len(l4Rules) != 1 {
		t.Fatalf("legacy rules must remain: %+v %+v err=%v", rules, l4Rules, err)
	}
	if _, marked, err := store.LoadServiceCenterMigrationRecord(context.Background()); err != nil || marked {
		t.Fatalf("marker must not be written: marked=%v err=%v", marked, err)
	}
}

func TestLocalPluginSecretBindingRejectsMissingOwner(t *testing.T) {
	if err := localPluginSecretServiceBinding(nil)(nil); err == nil {
		t.Fatal("missing local source was accepted")
	}
	source := localagent.NewSyncSource(nil, "local")
	bind := localPluginSecretServiceBinding(source)
	if err := bind(nil); err == nil {
		t.Fatal("missing production service was accepted")
	}
	// The main composition hands off the already-resolved production instance;
	// it does not create another vault/capability owner in the callback.
	if err := bind(service.NewPluginService(nil, "")); err != nil {
		t.Fatal(err)
	}
}
