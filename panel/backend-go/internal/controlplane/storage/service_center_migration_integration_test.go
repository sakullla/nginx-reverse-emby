//go:build !fast && !integration

// SQLite lifecycle scenarios of the one-time service center migration (full
// tier). They run the migration against a real store seeded with the shared
// legacy dataset.
package storage_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service/legacy/legacytest"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	"gorm.io/gorm"
)

var fakeV1Archive = []byte("v1-backup-archive")

func newMigrationStore(t *testing.T, dataRoot string) *storage.GormStore {
	t.Helper()
	if testing.Short() {
		t.Skip("SQLite-backed migration scenarios run in the full test tier")
	}
	store, err := storage.NewStore(storage.StoreConfig{
		Driver:              "sqlite",
		DSN:                 filepath.Join(dataRoot, "panel.db") + "?_pragma=busy_timeout(5000)",
		DataRoot:            dataRoot,
		LocalAgentID:        legacytest.AgentLocal,
		TrafficStatsEnabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func seedLegacyDataset(t *testing.T, store *storage.GormStore) legacytest.Dataset {
	t.Helper()
	data := legacytest.New()
	db := storage.RawDBForTest(store)
	// Bootstrap no longer creates the rule-era tables; a pre-migration
	// database still has them.
	if err := db.AutoMigrate(&storage.HTTPRuleRow{}, &storage.L4RuleRow{}, &storage.AccessServiceRow{}, &storage.AccessServiceOperationRow{}); err != nil {
		t.Fatal(err)
	}
	for _, rows := range []any{&data.RelayListeners, &data.EgressProfiles, &data.HTTPRules, &data.L4Rules, &data.AccessServices} {
		if err := db.Create(rows).Error; err != nil {
			t.Fatal(err)
		}
	}
	operation := storage.AccessServiceOperationRow{IdempotencyKey: "k1", Fingerprint: "f", ServiceID: legacytest.AccessRelay, Operation: "create", ResponseJSON: "{}", CreatedAt: "2026-11-01T00:00:00Z"}
	if err := db.Create(&operation).Error; err != nil {
		t.Fatal(err)
	}
	traffic := []storage.AgentTrafficHourlyBucketRow{
		{AgentID: legacytest.AgentEdgeA, ScopeType: "http_rule", ScopeID: "7", BucketStart: "2026-12-01T10:00:00Z", RXBytes: 100, TXBytes: 200},
		{AgentID: legacytest.AgentEdgeA, ScopeType: "l4_rule", ScopeID: "26", BucketStart: "2026-12-01T10:00:00Z", RXBytes: 5, TXBytes: 6},
		// Damaged history: an http_rule and an l4_rule bucket share one scope_id.
		{AgentID: legacytest.AgentLocal, ScopeType: "http_rule", ScopeID: "1", BucketStart: "2026-12-01T11:00:00Z", RXBytes: 10, TXBytes: 20},
		{AgentID: legacytest.AgentLocal, ScopeType: "l4_rule", ScopeID: "1", BucketStart: "2026-12-01T11:00:00Z", RXBytes: 1, TXBytes: 2},
		{AgentID: legacytest.AgentEdgeA, ScopeType: "relay_listener", ScopeID: "10", BucketStart: "2026-12-01T10:00:00Z", RXBytes: 9, TXBytes: 9},
	}
	if err := db.Create(&traffic).Error; err != nil {
		t.Fatal(err)
	}
	cursor := storage.AgentTrafficRawCursorRow{AgentID: legacytest.AgentEdgeA, ScopeType: "http_rule", ScopeID: "7", RXBytes: 1, TXBytes: 1, ObservedAt: "2026-12-01T10:00:00Z"}
	if err := db.Create(&cursor).Error; err != nil {
		t.Fatal(err)
	}
	return data
}

func migrationOptions(dir string) storage.ServiceCenterMigrationOptions {
	return storage.ServiceCenterMigrationOptions{
		BackupDir:     dir,
		LogicalBackup: func(context.Context) ([]byte, error) { return fakeV1Archive, nil },
	}
}

func tableCount(t *testing.T, db *gorm.DB, table string) int64 {
	t.Helper()
	var count int64
	if err := db.Table(table).Count(&count).Error; err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return count
}

func trafficScopes(t *testing.T, db *gorm.DB) map[string]uint64 {
	t.Helper()
	var rows []storage.AgentTrafficHourlyBucketRow
	if err := db.Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	scopes := map[string]uint64{}
	for _, row := range rows {
		scopes[row.AgentID+"/"+row.ScopeType+"/"+row.ScopeID] += row.RXBytes
	}
	return scopes
}

func TestServiceCenterMigrationConvertsLegacyDataset(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	root := t.TempDir()
	store := newMigrationStore(t, root)
	data := seedLegacyDataset(t, store)
	db := storage.RawDBForTest(store)
	backupDir := filepath.Join(root, "backups")

	result, err := store.MigrateServiceCenter(ctx, migrationOptions(backupDir))
	if err != nil {
		t.Fatal(err)
	}
	if !result.Migrated || !reflect.DeepEqual(result.DroppedTables, storage.ServiceCenterLegacyTables) {
		t.Fatalf("result = %+v", result)
	}

	// Backups: the injected v1 archive and a standalone SQLite copy of the
	// pre-migration database.
	archive, err := os.ReadFile(result.Record.Backups.Archive)
	if err != nil || string(archive) != string(fakeV1Archive) || !strings.HasPrefix(filepath.Base(result.Record.Backups.Archive), "pre-service-center-") {
		t.Fatalf("archive %q = %q err=%v", result.Record.Backups.Archive, archive, err)
	}
	snapshotDB, err := gorm.Open(sqlite.Open(result.Record.Backups.Database), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if got := tableCount(t, snapshotDB, "rules"); got != int64(len(data.HTTPRules)) {
		t.Fatalf("SQLite backup rules = %d", got)
	}
	if got := tableCount(t, snapshotDB, "access_services"); got != int64(len(data.AccessServices)) {
		t.Fatalf("SQLite backup access services = %d", got)
	}
	if sqlDB, err := snapshotDB.DB(); err == nil {
		_ = sqlDB.Close()
	}

	// Services: one per rule except the old entry of the in-flight cutover;
	// IDs and agents are the original rule IDs and agents.
	services, err := store.ListServices(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if want := len(data.HTTPRules) + len(data.L4Rules) - 1; len(services) != want {
		t.Fatalf("services = %d, want %d", len(services), want)
	}
	byID := map[int]storage.Service{}
	for _, service := range services {
		byID[service.ID] = service
	}
	for _, row := range data.HTTPRules {
		if row.ID == legacytest.HTTPAccessOldEntry {
			continue
		}
		if service := byID[row.ID]; service.Kind != storage.ServiceKindWeb || service.EntryAgentID != row.AgentID || service.EntryToken != row.EntryToken {
			t.Fatalf("http rule %d → %+v", row.ID, service)
		}
	}
	for _, row := range data.L4Rules {
		if service := byID[row.ID]; service.Kind != storage.ServiceKindPort || service.EntryAgentID != row.AgentID || service.EntryToken != row.EntryToken {
			t.Fatalf("l4 rule %d → %+v", row.ID, service)
		}
	}
	relay := byID[legacytest.HTTPAccessRelay]
	if relay.Name != "Jellyfin" || relay.ServiceAgentID != legacytest.AgentEdgeB || relay.Routing.ManagedListenerID != legacytest.ListenerAccessManaged || relay.CreatedAt == "" {
		t.Fatalf("merged access service = %+v", relay)
	}
	moving := byID[legacytest.HTTPAccessNewEntry]
	if moving.State.Cutover == nil || moving.State.Cutover.Previous == nil || moving.State.Cutover.Previous.EntryID != legacytest.HTTPAccessOldEntry {
		t.Fatalf("cutover service = %+v", moving.State)
	}
	managed, err := store.ListServiceManagedRelayListeners(ctx, legacytest.HTTPAccessRelay)
	if err != nil || len(managed) != 1 || managed[0].ID != legacytest.ListenerAccessManaged {
		t.Fatalf("managed listeners = %+v err=%v", managed, err)
	}

	// Per-agent projection of the stored services equals the legacy rules.
	compiled, err := storage.CompileServicesRows(services)
	if err != nil {
		t.Fatal(err)
	}
	for _, agentID := range data.AgentIDs {
		var httpRows []storage.HTTPRuleRow
		for _, row := range data.HTTPRules {
			if row.AgentID == agentID {
				httpRows = append(httpRows, row)
			}
		}
		sort.Slice(httpRows, func(i, j int) bool { return httpRows[i].ID < httpRows[j].ID })
		var l4Rows []storage.L4RuleRow
		for _, row := range data.L4Rules {
			if row.AgentID == agentID {
				l4Rows = append(l4Rows, row)
			}
		}
		sort.Slice(l4Rows, func(i, j int) bool { return l4Rows[i].ID < l4Rows[j].ID })
		projected := compiled.ForAgent(agentID)
		assertSameJSON(t, agentID+" http", storage.SnapshotHTTPRules(httpRows), storage.SnapshotHTTPRules(projected.HTTPRules))
		assertSameJSON(t, agentID+" l4", storage.SnapshotL4Rules(l4Rows), storage.SnapshotL4Rules(projected.L4Rules))
	}

	// Report is readable from meta and lists conversions, merges and unmapped values.
	record, marked, err := store.LoadServiceCenterMigrationRecord(ctx)
	if err != nil || !marked {
		t.Fatalf("record marked=%v err=%v", marked, err)
	}
	report := record.Report
	if report.Services != len(services) || len(report.Converted) != len(services) || len(report.Merged) != 2 || len(report.Unmapped) == 0 ||
		len(report.ManagedListeners) != 1 || record.Backups != result.Record.Backups || record.MigratedAt == "" {
		t.Fatalf("record = %+v", record)
	}

	// Traffic history moved to the service scope with the same scope IDs.
	scopes := trafficScopes(t, db)
	want := map[string]uint64{
		legacytest.AgentEdgeA + "/service/7":         100,
		legacytest.AgentEdgeA + "/service/26":        5,
		legacytest.AgentLocal + "/service/1":         11,
		legacytest.AgentEdgeA + "/relay_listener/10": 9,
	}
	if !reflect.DeepEqual(scopes, want) {
		t.Fatalf("traffic scopes = %+v", scopes)
	}
	if record.TrafficScopesMerged != 1 || record.TrafficScopesRewritten != 4 {
		t.Fatalf("traffic counters rewritten=%d merged=%d", record.TrafficScopesRewritten, record.TrafficScopesMerged)
	}
	var cursor storage.AgentTrafficRawCursorRow
	if err := db.Where("agent_id = ? AND scope_id = ?", legacytest.AgentEdgeA, "7").First(&cursor).Error; err != nil || cursor.ScopeType != storage.ServiceTrafficScopeType {
		t.Fatalf("cursor = %+v err=%v", cursor, err)
	}

	for _, table := range storage.ServiceCenterLegacyTables {
		if db.Migrator().HasTable(table) {
			t.Fatalf("legacy table %s still exists", table)
		}
	}
}

func assertSameJSON(t *testing.T, label string, want, got any) {
	t.Helper()
	wantJSON, _ := json.Marshal(want)
	gotJSON, _ := json.Marshal(got)
	if string(wantJSON) != string(gotJSON) {
		t.Fatalf("%s projection differs\n got %s\nwant %s", label, gotJSON, wantJSON)
	}
}

func TestServiceCenterMigrationRunsOnceAndAcrossRestarts(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	root := t.TempDir()
	store := newMigrationStore(t, root)
	seedLegacyDataset(t, store)
	first, err := store.MigrateServiceCenter(ctx, migrationOptions(filepath.Join(root, "backups")))
	if err != nil || !first.Migrated {
		t.Fatalf("first run = %+v err=%v", first, err)
	}
	before, err := store.ListServices(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	// A restart bootstraps the schema again; the marker prevents a second
	// conversion and no new backup is taken.
	reopened := newMigrationStore(t, root)
	exported := false
	second, err := reopened.MigrateServiceCenter(ctx, storage.ServiceCenterMigrationOptions{
		BackupDir:     filepath.Join(root, "backups"),
		LogicalBackup: func(context.Context) ([]byte, error) { exported = true; return fakeV1Archive, nil },
	})
	if err != nil || second.Migrated || exported {
		t.Fatalf("second run = %+v exported=%v err=%v", second, exported, err)
	}
	if second.Record.MigratedAt != first.Record.MigratedAt || second.Record.Report.Services != first.Record.Report.Services {
		t.Fatalf("record changed: %+v vs %+v", second.Record, first.Record)
	}
	after, err := reopened.ListServices(ctx)
	if err != nil || !reflect.DeepEqual(after, before) {
		t.Fatalf("services changed on restart err=%v", err)
	}
	entries, err := os.ReadDir(filepath.Join(root, "backups"))
	if err != nil || len(entries) != 2 {
		t.Fatalf("backup files = %d err=%v", len(entries), err)
	}
}

func TestServiceCenterMigrationResumesInterruptedLegacyDrop(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	store := newMigrationStore(t, root)
	seedLegacyDataset(t, store)
	db := storage.RawDBForTest(store)

	interrupted := errors.New("process killed")
	storage.SetServiceCenterMigrationFailpointForTest(t, func(stage string) error {
		if stage == "after_drop:access_services" {
			return interrupted
		}
		return nil
	})
	if _, err := store.MigrateServiceCenter(ctx, migrationOptions(filepath.Join(root, "backups"))); !errors.Is(err, interrupted) {
		t.Fatalf("interrupted drop err = %v", err)
	}
	if _, marked, err := store.LoadServiceCenterMigrationRecord(ctx); err != nil || !marked {
		t.Fatalf("migration must be committed before the drop: marked=%v err=%v", marked, err)
	}
	if db.Migrator().HasTable("access_services") || !db.Migrator().HasTable("rules") || !db.Migrator().HasTable("l4_rules") {
		t.Fatalf("unexpected tables after interruption")
	}
	services, _ := store.ListServices(ctx)

	storage.SetServiceCenterMigrationFailpointForTest(t, nil)
	resumed, err := store.MigrateServiceCenter(ctx, storage.ServiceCenterMigrationOptions{BackupDir: filepath.Join(root, "backups")})
	if err != nil || resumed.Migrated || !reflect.DeepEqual(resumed.DroppedTables, []string{"l4_rules", "rules"}) {
		t.Fatalf("resumed = %+v err=%v", resumed, err)
	}
	after, _ := store.ListServices(ctx)
	if len(after) != len(services) || len(after) == 0 {
		t.Fatalf("services after resume = %d, before = %d", len(after), len(services))
	}
}

type legacyState struct {
	rules, l4Rules, accessServices, operations, services int64
	traffic                                              map[string]uint64
	managedListeners                                     int64
	marked                                               bool
}

func captureLegacyState(t *testing.T, store *storage.GormStore) legacyState {
	t.Helper()
	db := storage.RawDBForTest(store)
	state := legacyState{
		rules:          tableCount(t, db, "rules"),
		l4Rules:        tableCount(t, db, "l4_rules"),
		accessServices: tableCount(t, db, "access_services"),
		operations:     tableCount(t, db, "access_service_operations"),
		services:       tableCount(t, db, "services"),
		traffic:        trafficScopes(t, db),
	}
	if err := db.Model(&storage.RelayListenerRow{}).Where("managed_by_service_id IS NOT NULL").Count(&state.managedListeners).Error; err != nil {
		t.Fatal(err)
	}
	_, state.marked, _ = store.LoadServiceCenterMigrationRecord(context.Background())
	return state
}

func TestServiceCenterMigrationFailureKeepsPreMigrationState(t *testing.T) {
	for _, stage := range []string{"after_write", "before_commit"} {
		t.Run(stage, func(t *testing.T) {
			ctx := context.Background()
			root := t.TempDir()
			store := newMigrationStore(t, root)
			seedLegacyDataset(t, store)
			before := captureLegacyState(t, store)
			if before.marked || before.services != 0 || before.rules == 0 {
				t.Fatalf("unexpected seed state %+v", before)
			}

			injected := errors.New("injected write failure")
			storage.SetServiceCenterMigrationFailpointForTest(t, func(current string) error {
				if current == stage {
					return injected
				}
				return nil
			})
			_, err := store.MigrateServiceCenter(ctx, migrationOptions(filepath.Join(root, "backups")))
			var migrationErr *storage.ServiceCenterMigrationError
			if !errors.As(err, &migrationErr) || !errors.Is(err, injected) {
				t.Fatalf("err = %v", err)
			}
			if migrationErr.Backups.Archive == "" || migrationErr.Backups.Database == "" ||
				!strings.Contains(err.Error(), migrationErr.Backups.Archive) || !strings.Contains(err.Error(), migrationErr.Backups.Database) {
				t.Fatalf("error must name the backups: %v", err)
			}
			for _, path := range []string{migrationErr.Backups.Archive, migrationErr.Backups.Database} {
				if info, statErr := os.Stat(path); statErr != nil || info.Size() == 0 {
					t.Fatalf("backup %s missing: %v", path, statErr)
				}
			}
			if after := captureLegacyState(t, store); !reflect.DeepEqual(after, before) {
				t.Fatalf("state changed after failed migration:\n got %+v\nwant %+v", after, before)
			}

			// Once the failure is gone the next start migrates normally.
			storage.SetServiceCenterMigrationFailpointForTest(t, nil)
			if result, err := store.MigrateServiceCenter(ctx, migrationOptions(filepath.Join(root, "backups"))); err != nil || !result.Migrated {
				t.Fatalf("retry = %+v err=%v", result, err)
			}
		})
	}
}

func TestServiceCenterMigrationRefusesToRunWithoutBackup(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	root := t.TempDir()
	store := newMigrationStore(t, root)
	seedLegacyDataset(t, store)
	before := captureLegacyState(t, store)

	for name, opts := range map[string]storage.ServiceCenterMigrationOptions{
		"no exporter": {BackupDir: filepath.Join(root, "backups")},
		"exporter fails": {BackupDir: filepath.Join(root, "backups"), LogicalBackup: func(context.Context) ([]byte, error) {
			return nil, errors.New("export failed")
		}},
	} {
		_, err := store.MigrateServiceCenter(ctx, opts)
		var migrationErr *storage.ServiceCenterMigrationError
		if !errors.As(err, &migrationErr) || migrationErr.Stage != "backup" {
			t.Fatalf("%s: err = %v", name, err)
		}
		if after := captureLegacyState(t, store); !reflect.DeepEqual(after, before) {
			t.Fatalf("%s: state changed", name)
		}
	}
}

func TestServiceCenterMigrationOfEmptyDatabaseNeedsNoBackup(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	root := t.TempDir()
	store := newMigrationStore(t, root)
	result, err := store.MigrateServiceCenter(ctx, storage.ServiceCenterMigrationOptions{BackupDir: filepath.Join(root, "backups")})
	if err != nil || !result.Migrated || result.Record.Backups.Archive != "" || result.Record.Report.Services != 0 {
		t.Fatalf("result = %+v err=%v", result, err)
	}
	if _, err := os.Stat(filepath.Join(root, "backups")); !os.IsNotExist(err) {
		t.Fatalf("no backup directory expected: %v", err)
	}
	if _, marked, err := store.LoadServiceCenterMigrationRecord(ctx); err != nil || !marked {
		t.Fatalf("marker missing: %v", err)
	}
}

func TestMigrateStorageCopiesServicesAndListenerOwnership(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	sourceRoot := t.TempDir()
	source := newMigrationStore(t, sourceRoot)
	seedLegacyDataset(t, source)
	if _, err := source.MigrateServiceCenter(ctx, migrationOptions(filepath.Join(sourceRoot, "backups"))); err != nil {
		t.Fatal(err)
	}
	sourceServices, err := source.ListServices(ctx)
	if err != nil {
		t.Fatal(err)
	}

	target := newMigrationStore(t, t.TempDir())
	if err := storage.CopyDefaultMigrationRows(ctx, source, target); err != nil {
		t.Fatal(err)
	}
	targetServices, err := target.ListServices(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(targetServices) != len(sourceServices) {
		t.Fatalf("target services = %d, source = %d", len(targetServices), len(sourceServices))
	}
	for index := range sourceServices {
		if !reflect.DeepEqual(targetServices[index], sourceServices[index]) {
			t.Fatalf("service %d differs after copy:\n got %+v\nwant %+v", sourceServices[index].ID, targetServices[index], sourceServices[index])
		}
	}
	managed, err := target.ListServiceManagedRelayListeners(ctx, legacytest.HTTPAccessRelay)
	if err != nil || len(managed) != 1 || managed[0].ID != legacytest.ListenerAccessManaged {
		t.Fatalf("target managed listeners = %+v err=%v", managed, err)
	}
	// The marker travels with meta: the target never converts a second time.
	if record, marked, err := target.LoadServiceCenterMigrationRecord(ctx); err != nil || !marked || record.Report.Services != len(sourceServices) {
		t.Fatalf("target marker = %v %+v err=%v", marked, record, err)
	}
	if result, err := target.MigrateServiceCenter(ctx, storage.ServiceCenterMigrationOptions{}); err != nil || result.Migrated {
		t.Fatalf("target migration = %+v err=%v", result, err)
	}
}

func TestMigrateStorageOfUnmigratedSourceKeepsAccessServicesForTargetMigration(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	source := newMigrationStore(t, t.TempDir())
	data := seedLegacyDataset(t, source)
	targetRoot := t.TempDir()
	target := newMigrationStore(t, targetRoot)
	if err := storage.CopyDefaultMigrationRows(ctx, source, target); err != nil {
		t.Fatal(err)
	}
	if got := tableCount(t, storage.RawDBForTest(target), "access_services"); got != int64(len(data.AccessServices)) {
		t.Fatalf("target access services = %d", got)
	}
	result, err := target.MigrateServiceCenter(ctx, migrationOptions(filepath.Join(targetRoot, "backups")))
	if err != nil || !result.Migrated || len(result.Record.Report.Merged) != 2 {
		t.Fatalf("target migration = %+v err=%v", result, err)
	}
}

func legacyTableRows(t *testing.T, db *gorm.DB) map[string]int64 {
	t.Helper()
	counts := map[string]int64{}
	for _, table := range []string{"rules", "l4_rules", "access_services"} {
		if db.Migrator().HasTable(table) {
			counts[table] = tableCount(t, db, table)
		}
	}
	return counts
}

func assertServicesProjectRules(t *testing.T, services []storage.Service, data legacytest.Dataset) {
	t.Helper()
	compiled, err := storage.CompileServicesRows(services)
	if err != nil {
		t.Fatal(err)
	}
	for _, agentID := range data.AgentIDs {
		var httpRows []storage.HTTPRuleRow
		for _, row := range data.HTTPRules {
			if row.AgentID == agentID {
				httpRows = append(httpRows, row)
			}
		}
		sort.Slice(httpRows, func(i, j int) bool { return httpRows[i].ID < httpRows[j].ID })
		var l4Rows []storage.L4RuleRow
		for _, row := range data.L4Rules {
			if row.AgentID == agentID {
				l4Rows = append(l4Rows, row)
			}
		}
		sort.Slice(l4Rows, func(i, j int) bool { return l4Rows[i].ID < l4Rows[j].ID })
		projected := compiled.ForAgent(agentID)
		assertSameJSON(t, agentID+" http", storage.SnapshotHTTPRules(httpRows), storage.SnapshotHTTPRules(projected.HTTPRules))
		assertSameJSON(t, agentID+" l4", storage.SnapshotL4Rules(l4Rows), storage.SnapshotL4Rules(projected.L4Rules))
	}
}

// Reviewer repro (B2-A1 P1): a target that already carries the marker (a
// fresh install started once) receives the rule-era rows of an unmigrated
// source through migrate-storage. The next start must not drop them: without
// a backup exporter it refuses and keeps them, with one it converts them in a
// guarded increment. The "legacy tables absent" variant is the schema after
// B3b stops creating the rule-era tables: migrate-storage must still deliver
// the rows instead of skipping them.
func TestServiceCenterMigrationConvertsLegacyRowsCopiedIntoMarkedTarget(t *testing.T) {
	t.Parallel()
	for _, dropTargetLegacyTables := range []bool{false, true} {
		name := "legacy tables present"
		if dropTargetLegacyTables {
			name = "legacy tables absent"
		}
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			targetRoot := t.TempDir()
			target := newMigrationStore(t, targetRoot)
			if result, err := target.MigrateServiceCenter(ctx, storage.ServiceCenterMigrationOptions{}); err != nil || !result.Migrated {
				t.Fatalf("fresh target migration = %+v err=%v", result, err)
			}
			targetDB := storage.RawDBForTest(target)
			if dropTargetLegacyTables {
				for _, table := range storage.ServiceCenterLegacyTables {
					if targetDB.Migrator().HasTable(table) {
						t.Fatalf("fresh target still has %s", table)
					}
				}
			} else if err := targetDB.AutoMigrate(&storage.HTTPRuleRow{}, &storage.L4RuleRow{}, &storage.AccessServiceRow{}); err != nil {
				// A restart of an interim build recreates the legacy tables.
				t.Fatal(err)
			}

			source := newMigrationStore(t, t.TempDir())
			data := seedLegacyDataset(t, source)
			if err := storage.CopyDefaultMigrationRows(ctx, source, target); err != nil {
				t.Fatal(err)
			}
			// migrate-storage already left out L4 rules that reference relay
			// listeners it cannot move (pre-existing filter); everything else
			// must arrive.
			var copiedL4 []storage.L4RuleRow
			if err := targetDB.Order("agent_id, id").Find(&copiedL4).Error; err != nil {
				t.Fatal(err)
			}
			if len(copiedL4) == 0 || len(copiedL4) > len(data.L4Rules) {
				t.Fatalf("copied L4 rules = %d", len(copiedL4))
			}
			data.L4Rules = copiedL4
			want := map[string]int64{"rules": int64(len(data.HTTPRules)), "l4_rules": int64(len(data.L4Rules)), "access_services": int64(len(data.AccessServices))}
			if copied := legacyTableRows(t, targetDB); !reflect.DeepEqual(copied, want) {
				t.Fatalf("migrate-storage must deliver the rule-era rows: got %v want %v", copied, want)
			}
			if _, marked, err := target.LoadServiceCenterMigrationRecord(ctx); err != nil || !marked {
				t.Fatalf("target keeps its marker: marked=%v err=%v", marked, err)
			}

			// No exporter: refuse, name the residual rows, keep everything.
			_, err := target.MigrateServiceCenter(ctx, storage.ServiceCenterMigrationOptions{BackupDir: filepath.Join(targetRoot, "backups")})
			var migrationErr *storage.ServiceCenterMigrationError
			if !errors.As(err, &migrationErr) || migrationErr.Stage != "increment_backup" ||
				!strings.Contains(err.Error(), fmt.Sprintf("%d HTTP rules, %d L4 rules and %d access services", len(data.HTTPRules), len(data.L4Rules), len(data.AccessServices))) ||
				!strings.Contains(err.Error(), "legacy tables were kept") {
				t.Fatalf("err = %v", err)
			}
			if got := legacyTableRows(t, targetDB); !reflect.DeepEqual(got, want) {
				t.Fatalf("legacy rows must be kept: %v", got)
			}
			if got := tableCount(t, targetDB, "services"); got != 0 {
				t.Fatalf("services = %d", got)
			}

			// With an exporter: backup, guarded conversion, report appended.
			result, err := target.MigrateServiceCenter(ctx, migrationOptions(filepath.Join(targetRoot, "backups")))
			if err != nil || result.Migrated || result.Increment == nil {
				t.Fatalf("increment = %+v err=%v", result, err)
			}
			increment := result.Increment
			if increment.Backups.Archive == "" || increment.Backups.Database == "" || len(increment.Report.Merged) != 2 ||
				increment.Report.Services != len(data.HTTPRules)+len(data.L4Rules)-1 || len(increment.Report.Reassigned) != 0 {
				t.Fatalf("increment = %+v", increment)
			}
			services, err := target.ListServices(ctx)
			if err != nil || len(services) != increment.Report.Services {
				t.Fatalf("services = %d err=%v", len(services), err)
			}
			assertServicesProjectRules(t, services, data)
			managed, err := target.ListServiceManagedRelayListeners(ctx, legacytest.HTTPAccessRelay)
			if err != nil || len(managed) != 1 || managed[0].ID != legacytest.ListenerAccessManaged {
				t.Fatalf("managed listeners = %+v err=%v", managed, err)
			}
			record, marked, err := target.LoadServiceCenterMigrationRecord(ctx)
			if err != nil || !marked || len(record.Increments) != 1 || record.Increments[0].Report.Services != len(services) || record.Report.Services != 0 {
				t.Fatalf("record = %+v err=%v", record, err)
			}
			for _, table := range storage.ServiceCenterLegacyTables {
				if targetDB.Migrator().HasTable(table) {
					t.Fatalf("legacy table %s must be dropped after the increment", table)
				}
			}
			if again, err := target.MigrateServiceCenter(ctx, storage.ServiceCenterMigrationOptions{}); err != nil || again.Increment != nil || again.Migrated {
				t.Fatalf("third start = %+v err=%v", again, err)
			}
		})
	}
}

// Rows written by an interim or downgraded build after the marker: an
// identical copy of a migrated rule is represented and simply dropped, a new
// rule is converted with its ID, and a rule that reuses the ID of an existing
// service with different content moves to a fresh ID (traffic follows).
func TestServiceCenterMigrationConvertsRowsWrittenAfterMarker(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	store := newMigrationStore(t, root)
	data := seedLegacyDataset(t, store)
	backupDir := filepath.Join(root, "backups")
	if _, err := store.MigrateServiceCenter(ctx, migrationOptions(backupDir)); err != nil {
		t.Fatal(err)
	}
	before, err := store.ListServices(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	// The restart bootstraps the legacy tables again; old code writes to them.
	reopened := newMigrationStore(t, root)
	db := storage.RawDBForTest(reopened)
	if err := db.AutoMigrate(&storage.HTTPRuleRow{}, &storage.L4RuleRow{}, &storage.AccessServiceRow{}); err != nil {
		t.Fatal(err)
	}
	var identical, fresh storage.HTTPRuleRow
	for _, row := range data.HTTPRules {
		if row.ID == legacytest.HTTPMultiBackend {
			identical = row
		}
	}
	fresh = identical
	fresh.ID = 500
	fresh.EntryToken = "token-500"
	fresh.FrontendURL = "https://after-marker.example.com"
	var reused storage.L4RuleRow
	for _, row := range data.L4Rules {
		if row.ID == legacytest.L4TCPSingle {
			reused = row
		}
	}
	reused.EntryToken = "token-downgrade"
	reused.ListenPort = 40000
	reused.Name = "written by a downgraded build"
	if err := db.Create(&[]storage.HTTPRuleRow{identical, fresh}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&reused).Error; err != nil {
		t.Fatal(err)
	}
	bucket := storage.AgentTrafficHourlyBucketRow{AgentID: reused.AgentID, ScopeType: "l4_rule", ScopeID: "21", BucketStart: "2026-12-02T10:00:00Z", RXBytes: 77, TXBytes: 1}
	if err := db.Create(&bucket).Error; err != nil {
		t.Fatal(err)
	}

	_, err = reopened.MigrateServiceCenter(ctx, storage.ServiceCenterMigrationOptions{BackupDir: backupDir})
	var migrationErr *storage.ServiceCenterMigrationError
	if !errors.As(err, &migrationErr) || migrationErr.Stage != "increment_backup" || !strings.Contains(err.Error(), "1 HTTP rules, 1 L4 rules and 0 access services") {
		t.Fatalf("err = %v", err)
	}
	if got := legacyTableRows(t, db); got["rules"] != 2 || got["l4_rules"] != 1 {
		t.Fatalf("legacy rows must be kept without a backup: %v", got)
	}

	// A failing guarded conversion rolls back and keeps the rows as well.
	injected := errors.New("injected increment failure")
	storage.SetServiceCenterMigrationFailpointForTest(t, func(stage string) error {
		if stage == "increment_before_commit" {
			return injected
		}
		return nil
	})
	if _, err := reopened.MigrateServiceCenter(ctx, migrationOptions(backupDir)); !errors.Is(err, injected) || !errors.As(err, &migrationErr) || migrationErr.Stage != "increment_convert" {
		t.Fatalf("failed increment err = %v", err)
	}
	if got := legacyTableRows(t, db); got["rules"] != 2 || got["l4_rules"] != 1 {
		t.Fatalf("legacy rows must be kept after a failed increment: %v", got)
	}
	if after, _ := reopened.ListServices(ctx); !reflect.DeepEqual(after, before) {
		t.Fatalf("services changed by a failed increment")
	}
	storage.SetServiceCenterMigrationFailpointForTest(t, nil)

	result, err := reopened.MigrateServiceCenter(ctx, migrationOptions(backupDir))
	if err != nil || result.Increment == nil {
		t.Fatalf("increment = %+v err=%v", result, err)
	}
	report := result.Increment.Report
	if report.Services != 2 || len(report.Reassigned) != 1 || report.Reassigned[0].SourceKind != "l4_rule" || report.Reassigned[0].SourceID != legacytest.L4TCPSingle {
		t.Fatalf("increment report = %+v", report)
	}
	newID := report.Reassigned[0].ServiceID
	services, err := reopened.ListServices(ctx)
	if err != nil || len(services) != len(before)+2 {
		t.Fatalf("services = %d err=%v", len(services), err)
	}
	byID := map[int]storage.Service{}
	for _, service := range services {
		byID[service.ID] = service
	}
	for _, service := range before {
		if !reflect.DeepEqual(byID[service.ID], service) {
			t.Fatalf("existing service %d changed", service.ID)
		}
	}
	if service := byID[500]; service.Kind != storage.ServiceKindWeb || service.EntryToken != "token-500" {
		t.Fatalf("fresh rule → %+v", service)
	}
	if service := byID[newID]; service.Kind != storage.ServiceKindPort || service.Entry.ListenPort != 40000 || service.EntryToken != "token-downgrade" {
		t.Fatalf("reused-ID rule → %+v", service)
	}
	scopes := trafficScopes(t, db)
	if scopes[reused.AgentID+"/service/"+strconv.Itoa(newID)] != 77 || scopes[reused.AgentID+"/l4_rule/21"] != 0 {
		t.Fatalf("traffic of the moved rule must follow it: %v", scopes)
	}
	record, _, err := reopened.LoadServiceCenterMigrationRecord(ctx)
	if err != nil || len(record.Increments) != 1 || record.Report.Services != len(before) {
		t.Fatalf("record = %+v err=%v", record, err)
	}
	for _, table := range storage.ServiceCenterLegacyTables {
		if db.Migrator().HasTable(table) {
			t.Fatalf("legacy table %s must be dropped", table)
		}
	}
}

// Two instances sharing one database start together: the one that loses
// the race sees the committed marker and treats it as success.
func TestServiceCenterMigrationAcceptsConcurrentlyCommittedMigration(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	store := newMigrationStore(t, root)
	seedLegacyDataset(t, store)
	other := newMigrationStore(t, root)
	backupDir := filepath.Join(root, "backups")

	raced := false
	storage.SetServiceCenterMigrationFailpointForTest(t, func(stage string) error {
		if stage != "before_convert" || raced {
			return nil
		}
		raced = true
		if result, err := other.MigrateServiceCenter(ctx, migrationOptions(backupDir)); err != nil || !result.Migrated {
			t.Errorf("winning instance = %+v err=%v", result, err)
		}
		return nil
	})
	result, err := store.MigrateServiceCenter(ctx, migrationOptions(backupDir))
	if err != nil || result.Migrated || !raced {
		t.Fatalf("losing instance = %+v err=%v", result, err)
	}
	record, marked, err := store.LoadServiceCenterMigrationRecord(ctx)
	if err != nil || !marked || record.MigratedAt != result.Record.MigratedAt || record.Report.Services == 0 {
		t.Fatalf("record = %+v err=%v", record, err)
	}
}

// Rows written after the marker that collide with migrated services (same
// HTTP frontend binding, overlapping L4 port) are converted inside the
// guarded increment and reported as warnings.
func TestServiceCenterMigrationIncrementReportsEntryConflicts(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	root := t.TempDir()
	store := newMigrationStore(t, root)
	data := seedLegacyDataset(t, store)
	backupDir := filepath.Join(root, "backups")
	if _, err := store.MigrateServiceCenter(ctx, migrationOptions(backupDir)); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened := newMigrationStore(t, root)
	db := storage.RawDBForTest(reopened)
	if err := db.AutoMigrate(&storage.HTTPRuleRow{}, &storage.L4RuleRow{}, &storage.AccessServiceRow{}); err != nil {
		t.Fatal(err)
	}
	var httpDup storage.HTTPRuleRow
	for _, row := range data.HTTPRules {
		if row.ID == legacytest.HTTPMultiBackend {
			httpDup = row
		}
	}
	httpDup.ID, httpDup.EntryToken = 601, "token-601"
	var l4Dup storage.L4RuleRow
	for _, row := range data.L4Rules {
		if row.ID == legacytest.L4TCPSingle {
			l4Dup = row
		}
	}
	l4Dup.ID, l4Dup.EntryToken, l4Dup.Name = 602, "token-602", "same port"
	if err := db.Create(&httpDup).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&l4Dup).Error; err != nil {
		t.Fatal(err)
	}

	result, err := reopened.MigrateServiceCenter(ctx, migrationOptions(backupDir))
	if err != nil || result.Increment == nil {
		t.Fatalf("increment = %+v err=%v", result, err)
	}
	warned := map[string]string{}
	for _, warning := range result.Increment.Report.Warnings {
		warned[warning.Source] = warning.Reason
	}
	httpSource := fmt.Sprintf("http_rule %s:%d", httpDup.AgentID, httpDup.ID)
	l4Source := fmt.Sprintf("l4_rule %s:%d", l4Dup.AgentID, l4Dup.ID)
	if !strings.Contains(warned[httpSource], "conflicts with service entry") || !strings.Contains(warned[l4Source], "conflicts with service entry") {
		t.Fatalf("increment warnings = %+v", result.Increment.Report.Warnings)
	}
	record, _, err := reopened.LoadServiceCenterMigrationRecord(ctx)
	if err != nil || len(record.Increments) != 1 || len(record.Increments[0].Report.Warnings) < 2 {
		t.Fatalf("persisted increment = %+v err=%v", record.Increments, err)
	}
}

// Two instances start together and both reach the drop phase: the lagging
// one finds tables already dropped by the other and still succeeds.
func TestServiceCenterMigrationDropToleratesConcurrentlyDroppedTables(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	store := newMigrationStore(t, root)
	seedLegacyDataset(t, store)
	other := newMigrationStore(t, root)
	otherDB := storage.RawDBForTest(other)

	storage.SetServiceCenterMigrationFailpointForTest(t, func(stage string) error {
		if stage != "after_drop:access_service_operations" {
			return nil
		}
		// The other instance drops the remaining legacy tables first.
		for _, table := range []string{"access_services", "l4_rules", "rules"} {
			if err := otherDB.Migrator().DropTable(table); err != nil {
				t.Errorf("concurrent drop %s: %v", table, err)
			}
		}
		return nil
	})
	result, err := store.MigrateServiceCenter(ctx, migrationOptions(filepath.Join(root, "backups")))
	if err != nil || !result.Migrated {
		t.Fatalf("lagging instance = %+v err=%v", result, err)
	}
	if !reflect.DeepEqual(result.DroppedTables, []string{"access_service_operations"}) {
		t.Fatalf("dropped = %v", result.DroppedTables)
	}
	storage.SetServiceCenterMigrationFailpointForTest(t, nil)
	// A later start with every table gone is a no-op.
	again, err := other.MigrateServiceCenter(ctx, storage.ServiceCenterMigrationOptions{BackupDir: filepath.Join(root, "backups")})
	if err != nil || again.Migrated || len(again.DroppedTables) != 0 {
		t.Fatalf("restart = %+v err=%v", again, err)
	}
	if services, err := other.ListServices(ctx); err != nil || len(services) == 0 {
		t.Fatalf("services = %d err=%v", len(services), err)
	}
}

// Damaged data in the first conversion: one ID used by an HTTP and an L4 rule
// on the same agent. The moved rule's traffic history, resource binding and
// quota allocation follow it to its new ID; the kept rule keeps its own.
func TestServiceCenterMigrationFirstConversionMovesReassignedOwnership(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	root := t.TempDir()
	store := newMigrationStore(t, root)
	data := seedLegacyDataset(t, store)
	db := storage.RawDBForTest(store)
	var duplicate storage.L4RuleRow
	for _, row := range data.L4Rules {
		if row.ID == legacytest.L4TCPSingle {
			duplicate = row
		}
	}
	duplicate.ID = legacytest.HTTPMultiBackend
	duplicate.EntryToken = "token-duplicate"
	duplicate.ListenPort = 2299
	if err := db.Create(&duplicate).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	sharedKey := legacytest.AgentLocal + ":" + strconv.Itoa(legacytest.HTTPMultiBackend)
	if err := db.Create(&[]storage.ResourceBindingRow{
		{ID: "rb-l4", ResourceKind: "l4_rule", ResourceID: sharedKey, ResourceGroupID: "group-l4", UpdatedAt: now},
		{ID: "rb-http", ResourceKind: "http_rule", ResourceID: sharedKey, ResourceGroupID: "group-http", UpdatedAt: now},
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&[]storage.QuotaAllocationRow{
		{ID: "qa-l4", ResourceKind: "l4_rule", ResourceID: sharedKey, Metric: "public_port_count", SubjectKind: "user", SubjectID: "u1", ResourceGroupID: "group-l4", Amount: 1, CreatedAt: now},
		{ID: "qa-http", ResourceKind: "http_rule", ResourceID: sharedKey, Metric: "rule_count", SubjectKind: "user", SubjectID: "u1", ResourceGroupID: "group-http", Amount: 1, CreatedAt: now},
	}).Error; err != nil {
		t.Fatal(err)
	}

	result, err := store.MigrateServiceCenter(ctx, migrationOptions(filepath.Join(root, "backups")))
	if err != nil {
		t.Fatal(err)
	}
	reassigned := result.Record.Report.Reassigned
	if len(reassigned) != 1 || reassigned[0].SourceKind != "l4_rule" || reassigned[0].SourceID != legacytest.HTTPMultiBackend {
		t.Fatalf("reassigned = %+v", reassigned)
	}
	newID := reassigned[0].ServiceID
	movedKey := legacytest.AgentLocal + ":" + strconv.Itoa(newID)
	services, err := store.ListServices(ctx)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, service := range services {
		if service.ID == newID {
			found = service.Kind == storage.ServiceKindPort && service.EntryToken == "token-duplicate"
		}
	}
	if !found {
		t.Fatalf("moved rule is not service %d", newID)
	}

	// Traffic: the damaged l4_rule bucket of ID 1 is the moved rule's history.
	scopes := trafficScopes(t, db)
	if scopes[legacytest.AgentLocal+"/service/"+strconv.Itoa(legacytest.HTTPMultiBackend)] != 10 ||
		scopes[legacytest.AgentLocal+"/service/"+strconv.Itoa(newID)] != 1 {
		t.Fatalf("traffic scopes = %+v", scopes)
	}
	if result.Record.TrafficScopesMerged != 0 {
		t.Fatalf("moved history must not be merged: merged=%d", result.Record.TrafficScopesMerged)
	}

	var bindings []storage.ResourceBindingRow
	if err := db.Order("id").Find(&bindings).Error; err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, row := range bindings {
		got[row.ID] = row.ResourceKind + "/" + row.ResourceID
	}
	if got["rb-l4"] != "l4_rule/"+movedKey || got["rb-http"] != "http_rule/"+sharedKey {
		t.Fatalf("resource bindings = %v", got)
	}
	var allocations []storage.QuotaAllocationRow
	if err := db.Order("id").Find(&allocations).Error; err != nil {
		t.Fatal(err)
	}
	got = map[string]string{}
	for _, row := range allocations {
		got[row.ID] = row.ResourceKind + "/" + row.ResourceID
	}
	if got["qa-l4"] != "l4_rule/"+movedKey || got["qa-http"] != "http_rule/"+sharedKey {
		t.Fatalf("quota allocations = %v", got)
	}
}
