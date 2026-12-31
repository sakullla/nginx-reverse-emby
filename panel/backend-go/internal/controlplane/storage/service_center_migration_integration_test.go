//go:build !fast && !integration

// SQLite lifecycle scenarios of the one-time service center migration (full
// tier). They run the migration against a real store seeded with the shared
// legacy dataset.
package storage_test

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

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
