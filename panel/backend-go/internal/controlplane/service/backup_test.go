package service

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service/legacy/legacytest"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// backupStoreState is the observable state a failed or rejected import must
// leave untouched.
type backupStoreState struct {
	Agents         []storage.AgentRow
	Services       []storage.Service
	Listeners      []storage.RelayListenerRow
	EgressProfiles []storage.EgressProfileRow
	Certificates   []storage.ManagedCertificateRow
}

func captureBackupStoreState(t *testing.T, ctx context.Context, store *storage.GormStore) string {
	t.Helper()
	var state backupStoreState
	var err error
	if state.Agents, err = store.ListAgents(ctx); err != nil {
		t.Fatal(err)
	}
	if state.Services, err = store.ListServices(ctx); err != nil {
		t.Fatal(err)
	}
	if state.Listeners, err = store.ListRelayListeners(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if state.EgressProfiles, err = store.ListEgressProfiles(ctx); err != nil {
		t.Fatal(err)
	}
	if state.Certificates, err = store.ListManagedCertificates(ctx); err != nil {
		t.Fatal(err)
	}
	for index := range state.Services {
		// EntryToken is not serialized by Service JSON; keep it in the
		// comparison explicitly.
		state.Services[index].Name += "|token=" + state.Services[index].EntryToken
	}
	encoded, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	return string(encoded)
}

func assertBackupStoreStateUnchanged(t *testing.T, before, after string) {
	t.Helper()
	if before == after {
		return
	}
	var left, right map[string]json.RawMessage
	_ = json.Unmarshal([]byte(before), &left)
	_ = json.Unmarshal([]byte(after), &right)
	for key := range left {
		if !bytes.Equal(left[key], right[key]) {
			t.Fatalf("store %s changed\nbefore=%s\nafter=%s", key, left[key], right[key])
		}
	}
	t.Fatalf("store changed")
}

// execBackupTestSQL runs statements against the SQLite file of a test store
// through a separate connection (the store exposes no raw database handle).
func execBackupTestSQL(t *testing.T, cfg config.Config, statements ...string) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(cfg.DataDir, "panel.db")), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	for _, statement := range statements {
		if err := db.Exec(statement).Error; err != nil {
			t.Fatalf("exec %q: %v", statement, err)
		}
	}
}

// TestBackupImportRollsBackGormTransactionWhenWriteFails covers the
// production GormStore path (revision mutation transaction): a write failure
// after services, listeners and certificates were written inside the
// transaction leaves the store exactly as before.
func TestBackupImportRollsBackGormTransactionWhenWriteFails(t *testing.T) {
	t.Parallel()
	ctx := backupTestContext()
	cfg := newBackupTestConfig(t)
	store := newBackupTestStore(t, cfg)
	existing := storage.Service{
		ID: 500, Kind: storage.ServiceKindWeb, Name: "existing", EntryAgentID: legacytest.AgentLocal, Enabled: true,
		Entry:    storage.ServiceEntryPoint{FrontendURL: "http://existing.example.com"},
		Backends: []storage.ServiceBackend{{URL: "http://127.0.0.1:1"}}, Routing: storage.ServiceRouting{PathMode: storage.ServicePathDirect},
	}
	if err := store.SaveServices(ctx, []storage.Service{existing}); err != nil {
		t.Fatal(err)
	}
	backup := newBackupTestService(cfg, store)
	if backup.mutationStore == nil {
		t.Fatal("GormStore must use the revision mutation import path")
	}
	before := captureBackupStoreState(t, ctx, store)
	material, ok, err := store.LoadManagedCertificateMaterial(ctx, "relay.example.net")
	if err != nil {
		t.Fatal(err)
	}

	// Agent revisions are only written by the committing transaction, after
	// the planning transaction and every resource write succeeded.
	execBackupTestSQL(t, cfg, `CREATE TRIGGER backup_test_fail_revision BEFORE INSERT ON agent_revisions BEGIN SELECT RAISE(ABORT, 'injected revision write failure'); END`)
	if _, err := backup.Import(ctx, loadBackupV1Fixture(t)); err == nil || !bytes.Contains([]byte(err.Error()), []byte("injected revision write failure")) {
		t.Fatalf("Import() error = %v, want injected failure", err)
	}
	assertBackupStoreStateUnchanged(t, before, captureBackupStoreState(t, ctx, store))
	afterMaterial, afterOK, err := store.LoadManagedCertificateMaterial(ctx, "relay.example.net")
	if err != nil {
		t.Fatal(err)
	}
	if afterOK != ok || !reflect.DeepEqual(afterMaterial, material) {
		t.Fatalf("certificate material changed after a failed import: ok %v -> %v", ok, afterOK)
	}

	execBackupTestSQL(t, cfg, `DROP TRIGGER backup_test_fail_revision`)
	result, err := backup.Import(ctx, loadBackupV1Fixture(t))
	if err != nil {
		t.Fatalf("Import() after failure error = %v", err)
	}
	if result.Summary.Imported.Services == 0 {
		t.Fatalf("expected services after a clean import: %+v", result.Summary)
	}
}
