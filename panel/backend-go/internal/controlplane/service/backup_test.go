package service

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service/legacy"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service/legacy/legacytest"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// seedMigratedServices stores the legacytest dataset as the startup migration
// leaves it: services converted by legacy.ConvertToServices (access services
// merged, one in-flight cutover) and service-owned relay listeners.
func seedMigratedServices(t *testing.T, ctx context.Context, store *storage.GormStore) []storage.Service {
	t.Helper()
	dataset := backupLegacyDataset()
	seedLegacyBackupBase(t, ctx, store, dataset)
	services, ownership, _ := legacy.ConvertToServices(dataset.HTTPRules, dataset.L4Rules, dataset.AccessServices, dataset.RelayListeners)
	if err := store.SaveServices(ctx, services); err != nil {
		t.Fatalf("SaveServices() error = %v", err)
	}
	for listenerID, serviceID := range ownership {
		if err := store.SetRelayListenerManagedBy(ctx, listenerID, serviceID); err != nil {
			t.Fatalf("SetRelayListenerManagedBy() error = %v", err)
		}
	}
	stored, err := store.ListServices(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return stored
}

func writeTestBackupArchive(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	gz := gzip.NewWriter(&buffer)
	tw := tar.NewWriter(gz)
	for name, content := range files {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(content)), ModTime: backupTestNow}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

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

func TestBackupV2ExportImportRoundTrip(t *testing.T) {
	t.Parallel()
	ctx := backupTestContext()
	srcCfg := newBackupTestConfig(t)
	srcStore := newBackupTestStore(t, srcCfg)
	source := seedMigratedServices(t, ctx, srcStore)

	archive, filename, err := newBackupTestService(srcCfg, srcStore).Export(ctx)
	if err != nil {
		t.Fatalf("Export() error = %v", err)
	}
	if filename == "" {
		t.Fatal("Export() returned no filename")
	}
	files := readBackupArchiveFiles(t, archive)
	for _, legacyFile := range []string{backupHTTPRulesFile, backupL4RulesFile} {
		if _, ok := files[legacyFile]; ok {
			t.Fatalf("v2 export must not contain %s", legacyFile)
		}
	}
	var manifest BackupManifest
	if err := json.Unmarshal(files[backupManifestFile], &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.PackageVersion != 2 || manifest.Counts.Services != len(source) || manifest.Counts.HTTPRules != 0 || manifest.Counts.L4Rules != 0 {
		t.Fatalf("v2 manifest = %+v, want version 2 with %d services", manifest, len(source))
	}
	var exported []BackupService
	if err := json.Unmarshal(files[backupServicesFile], &exported); err != nil {
		t.Fatalf("services.json: %v", err)
	}
	if len(exported) != len(source) {
		t.Fatalf("services.json has %d services, want %d", len(exported), len(source))
	}
	if bytes.Contains(files[backupServicesFile], []byte("entry_token")) {
		t.Fatal("services.json must not carry entry tokens")
	}
	var listeners []BackupRelayListener
	if err := json.Unmarshal(files[backupRelayListenersFile], &listeners); err != nil {
		t.Fatal(err)
	}
	managedBy := map[int]int{}
	for _, listener := range listeners {
		if listener.ManagedByServiceID != nil {
			managedBy[listener.ID] = *listener.ManagedByServiceID
		}
	}
	if !reflect.DeepEqual(managedBy, map[int]int{legacytest.ListenerAccessManaged: legacytest.HTTPAccessRelay}) {
		t.Fatalf("relay_listeners.json managed_by_service_id = %v", managedBy)
	}

	dstCfg := newBackupTestConfig(t)
	dstStore := newBackupTestStore(t, dstCfg)
	backup := newBackupTestService(dstCfg, dstStore)
	preview, err := backup.Preview(ctx, archive)
	if err != nil {
		t.Fatalf("Preview() error = %v", err)
	}
	result, err := backup.Import(ctx, archive)
	if err != nil {
		t.Fatalf("Import() error = %v", err)
	}

	// The plugin-provider service needs a plugin instance the target does not
	// have, and the damaged service references a relay listener that never
	// existed; every other service is restored.
	wantSkipped := []string{"http://damaged.example.com", "https://plugin.example.com"}
	for name, res := range map[string]BackupImportResult{"preview": preview, "import": result} {
		if res.Manifest.PackageVersion != BackupPackageVersion {
			t.Fatalf("%s manifest = %+v", name, res.Manifest)
		}
		if got := reportKeys(res.Report.SkippedInvalid, "service"); !reflect.DeepEqual(got, wantSkipped) {
			t.Fatalf("%s skipped services = %v, want %v (report %+v)", name, got, wantSkipped, res.Report)
		}
		if len(res.Report.Notes) != 0 {
			t.Fatalf("%s v2 import must not carry v1 notes: %+v", name, res.Report.Notes)
		}
		if res.Summary.Imported.Services != len(source)-len(wantSkipped) || res.Summary.Converted != 0 {
			t.Fatalf("%s summary = %+v", name, res.Summary)
		}
		// The in-flight cutover is reported, not restored.
		if len(res.Report.Unconvertible) != 1 || res.Report.Unconvertible[0].Field != "state.cutover" || res.Report.Unconvertible[0].ServiceID != legacytest.HTTPAccessNewEntry {
			t.Fatalf("%s unconvertible = %+v", name, res.Report.Unconvertible)
		}
	}

	restored, err := dstStore.ListServices(ctx)
	if err != nil {
		t.Fatal(err)
	}
	restoredByID := servicesByID(restored)
	if len(restored) != len(source)-len(wantSkipped) {
		t.Fatalf("restored %d services, want %d", len(restored), len(source)-len(wantSkipped))
	}
	for _, want := range source {
		if want.ID == legacytest.HTTPDamaged || want.ID == legacytest.HTTPPluginProvider {
			continue
		}
		got, ok := restoredByID[want.ID]
		if !ok {
			t.Fatalf("service %d was not restored with its ID", want.ID)
		}
		if got.EntryToken == "" || got.EntryToken == want.EntryToken {
			t.Fatalf("service %d must get a fresh entry token", want.ID)
		}
		want.State = storage.ServiceState{PathSummary: want.State.PathSummary, ClientCheck: want.State.ClientCheck, Legacy: want.State.Legacy}
		assertSameBackupService(t, got, want)
	}
	if relayService := restoredByID[legacytest.HTTPAccessRelay]; relayService.Routing.ManagedListenerID != legacytest.ListenerAccessManaged || relayService.State.ClientCheck == nil || len(relayService.State.Probes) != 0 {
		t.Fatalf("access-merged service not restored as expected: %+v", relayService)
	}
	owned, err := dstStore.ListServiceManagedRelayListeners(ctx, legacytest.HTTPAccessRelay)
	if err != nil {
		t.Fatal(err)
	}
	if len(owned) != 1 || owned[0].ID != legacytest.ListenerAccessManaged {
		t.Fatalf("managed listener ownership not restored: %+v", owned)
	}

	// The restored data exports to the same services again.
	again, _, err := newBackupTestService(dstCfg, dstStore).Export(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var reExported []BackupService
	if err := json.Unmarshal(readBackupArchiveFiles(t, again)[backupServicesFile], &reExported); err != nil {
		t.Fatal(err)
	}
	if len(reExported) != len(restored) {
		t.Fatalf("re-export has %d services, want %d", len(reExported), len(restored))
	}

	// Importing the backup again skips every service as a conflict and
	// leaves services and listeners untouched. (Egress profiles have no
	// conflict key and are imported again, as before services existed.)
	servicesBefore, _ := json.Marshal(restored)
	listenersBefore, err := dstStore.ListRelayListeners(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	second, err := backup.Import(ctx, archive)
	if err != nil {
		t.Fatalf("second Import() error = %v", err)
	}
	if second.Summary.Imported.Services != 0 || second.Summary.SkippedConflict.Services != len(restored) {
		t.Fatalf("second import summary = %+v report=%+v", second.Summary, second.Report)
	}
	servicesAfter, err := dstStore.ListServices(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if encoded, _ := json.Marshal(servicesAfter); !bytes.Equal(encoded, servicesBefore) {
		t.Fatal("second import changed services")
	}
	for index := range servicesAfter {
		if servicesAfter[index].EntryToken != restored[index].EntryToken {
			t.Fatal("second import changed entry tokens")
		}
	}
	listenersAfter, err := dstStore.ListRelayListeners(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	listenersBeforeJSON, _ := json.Marshal(listenersBefore)
	listenersAfterJSON, _ := json.Marshal(listenersAfter)
	if !bytes.Equal(listenersBeforeJSON, listenersAfterJSON) {
		t.Fatalf("second import changed relay listeners\nbefore=%s\nafter=%s", listenersBeforeJSON, listenersAfterJSON)
	}
}

func TestBackupExportSelectiveServices(t *testing.T) {
	t.Parallel()
	ctx := backupTestContext()
	cfg := newBackupTestConfig(t)
	store := newBackupTestStore(t, cfg)
	source := seedMigratedServices(t, ctx, store)
	backup := newBackupTestService(cfg, store)

	withServices, _, err := backup.ExportSelective(ctx, BackupExportOptions{Services: true})
	if err != nil {
		t.Fatal(err)
	}
	var services []BackupService
	if err := json.Unmarshal(readBackupArchiveFiles(t, withServices)[backupServicesFile], &services); err != nil {
		t.Fatal(err)
	}
	if len(services) != len(source) {
		t.Fatalf("selective export has %d services, want %d", len(services), len(source))
	}

	// Rule-era include flags select services for old clients.
	legacyFlags, _, err := backup.ExportSelective(ctx, BackupExportOptions{HTTPRules: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(readBackupArchiveFiles(t, legacyFlags)[backupServicesFile], &services); err != nil {
		t.Fatal(err)
	}
	if len(services) != len(source) {
		t.Fatalf("http_rules include flag exported %d services, want %d", len(services), len(source))
	}

	withoutServices, _, err := backup.ExportSelective(ctx, BackupExportOptions{RelayListeners: true})
	if err != nil {
		t.Fatal(err)
	}
	files := readBackupArchiveFiles(t, withoutServices)
	if err := json.Unmarshal(files[backupServicesFile], &services); err != nil {
		t.Fatal(err)
	}
	var listeners []BackupRelayListener
	if err := json.Unmarshal(files[backupRelayListenersFile], &listeners); err != nil {
		t.Fatal(err)
	}
	if len(services) != 0 || len(listeners) == 0 {
		t.Fatalf("listener-only export: %d services, %d listeners", len(services), len(listeners))
	}
	for _, listener := range listeners {
		if listener.ManagedByServiceID != nil {
			t.Fatalf("listener %d keeps an owner that is not exported", listener.ID)
		}
	}

	counts, err := backup.ResourceCounts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if counts.Services != len(source) || counts.HTTPRules != 0 || counts.L4Rules != 0 {
		t.Fatalf("ResourceCounts() = %+v", counts)
	}
}

func TestBackupRejectsCorruptOrUnknownPackagesWithoutChanges(t *testing.T) {
	t.Parallel()
	ctx := backupTestContext()
	cfg := newBackupTestConfig(t)
	store := newBackupTestStore(t, cfg)
	backup := newBackupTestService(cfg, store)
	if _, err := backup.Import(ctx, loadBackupV1Fixture(t)); err != nil {
		t.Fatalf("seed Import() error = %v", err)
	}
	before := captureBackupStoreState(t, ctx, store)

	manifest := func(version int) string {
		return `{"package_version":` + string(rune('0'+version)) + `,"source_architecture":"pure-go"}`
	}
	cases := map[string][]byte{
		"not gzip":        []byte("definitely not a backup"),
		"no manifest":     writeTestBackupArchive(t, map[string]string{backupServicesFile: `[]`}),
		"unknown version": writeTestBackupArchive(t, map[string]string{backupManifestFile: manifest(3), backupServicesFile: `[]`}),
		"version zero":    writeTestBackupArchive(t, map[string]string{backupManifestFile: `{"package_version":0}`}),
		"bad manifest":    writeTestBackupArchive(t, map[string]string{backupManifestFile: `{`}),
		"bad services":    writeTestBackupArchive(t, map[string]string{backupManifestFile: manifest(2), backupServicesFile: `{`}),
		"v2 with rules": writeTestBackupArchive(t, map[string]string{
			backupManifestFile:  manifest(2),
			backupHTTPRulesFile: `[{"id":900,"agent_id":"local","frontend_url":"http://smuggled.example.com","backends":[{"url":"http://127.0.0.1:1"}],"enabled":true}]`,
		}),
		"v1 with services": writeTestBackupArchive(t, map[string]string{
			backupManifestFile: manifest(1),
			backupServicesFile: `[{"id":900,"kind":"web","entry_agent_id":"local","entry":{"frontend_url":"http://smuggled.example.com"},"backends":[{"url":"http://127.0.0.1:1"}],"enabled":true}]`,
		}),
	}
	for name, archive := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := backup.Preview(ctx, archive); !errors.Is(err, ErrInvalidArgument) {
				t.Fatalf("Preview() error = %v, want ErrInvalidArgument", err)
			}
			if _, err := backup.Import(ctx, archive); !errors.Is(err, ErrInvalidArgument) {
				t.Fatalf("Import() error = %v, want ErrInvalidArgument", err)
			}
			assertBackupStoreStateUnchanged(t, before, captureBackupStoreState(t, ctx, store))
		})
	}
}

// failingServiceSaveStore hides the revision mutation store (the embedded
// interface only promotes backupStore methods) so Import uses its
// capture/restore path, and fails the first service write.
type failingServiceSaveStore struct {
	backupStore
	failures int
}

func (s *failingServiceSaveStore) SaveServices(ctx context.Context, services []storage.Service) error {
	if s.failures > 0 && len(services) > 0 {
		s.failures--
		return errors.New("injected service write failure")
	}
	return s.backupStore.SaveServices(ctx, services)
}

func TestBackupImportRestoresEverythingWhenServiceWriteFails(t *testing.T) {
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
	before := captureBackupStoreState(t, ctx, store)

	failing := &failingServiceSaveStore{backupStore: store, failures: 1}
	backup := newBackupTestService(cfg, failing)
	if backup.mutationStore != nil {
		t.Fatal("test store must use the capture/restore import path")
	}
	if _, err := backup.Import(ctx, loadBackupV1Fixture(t)); err == nil || !bytes.Contains([]byte(err.Error()), []byte("injected service write failure")) {
		t.Fatalf("Import() error = %v, want injected failure", err)
	}
	assertBackupStoreStateUnchanged(t, before, captureBackupStoreState(t, ctx, store))

	// The same package imports once the store works again.
	result, err := newBackupTestService(cfg, store).Import(ctx, loadBackupV1Fixture(t))
	if err != nil {
		t.Fatalf("Import() after failure error = %v", err)
	}
	if result.Summary.Imported.Services == 0 {
		t.Fatalf("expected services after a clean import: %+v", result.Summary)
	}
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

func TestBackupExportImportAlertRulesAndLegacyCompatibility(t *testing.T) {
	t.Parallel()
	ctx := backupTestContext()
	srcCfg := newBackupTestConfig(t)
	srcStore := newBackupTestStore(t, srcCfg)

	now := time.Now().UTC().Truncate(time.Microsecond)
	if err := srcStore.SaveAgent(ctx, storage.AgentRow{
		ID:         "edge-alert",
		Name:       "Edge Alert",
		AgentURL:   "https://edge-alert.example.com",
		AgentToken: "edge-alert-token",
		Mode:       "pull",
	}); err != nil {
		t.Fatalf("SaveAgent failed: %v", err)
	}
	if err := srcStore.SaveAlertRule(ctx, storage.AlertRuleRow{
		ID:              "alrl_backup_cpu",
		Name:            "Backup CPU Rule",
		Description:     "Alert on high CPU",
		Enabled:         true,
		TriggerType:     AlertEventNodeCPUHigh,
		ConditionJSON:   `{"threshold_percent":85,"duration_seconds":120,"hysteresis_percent":5}`,
		ScopeJSON:       `{"mode":"nodes","node_ids":["edge-alert"]}`,
		Severity:        "critical",
		ChannelIDsJSON:  `["alch_ops"]`,
		CooldownSeconds: 300,
		NotifyRecovery:  true,
		QuietHoursJSON:  `{"enabled":true,"start":"23:00","end":"07:00"}`,
		CreatedAt:       now,
		UpdatedAt:       now,
	}); err != nil {
		t.Fatalf("SaveAlertRule failed: %v", err)
	}

	srcBackup := newBackupTestService(srcCfg, srcStore)
	counts, err := srcBackup.ResourceCounts(ctx)
	if err != nil || counts.AlertRules != 1 {
		t.Fatalf("ResourceCounts expected alert_rules=1, got %+v err=%v", counts, err)
	}

	archive, _, err := srcBackup.Export(ctx)
	if err != nil {
		t.Fatalf("Export failed: %v", err)
	}

	// Selective export without AlertRules omits alert_rules
	withoutRules, _, err := srcBackup.ExportSelective(ctx, BackupExportOptions{Agents: true})
	if err != nil {
		t.Fatalf("ExportSelective failed: %v", err)
	}
	decodedNoRules, err := decodeBackupBundle(withoutRules)
	if err != nil || len(decodedNoRules.AlertRules) != 0 {
		t.Fatalf("expected 0 alert_rules in selective export without flag, got %+v err=%v", decodedNoRules.AlertRules, err)
	}

	// Import into clean target restores alert rule
	dstCfg := newBackupTestConfig(t)
	dstStore := newBackupTestStore(t, dstCfg)
	dstBackup := newBackupTestService(dstCfg, dstStore)

	preview, err := dstBackup.Preview(ctx, archive)
	if err != nil || preview.Summary.Imported.AlertRules != 1 {
		t.Fatalf("Preview expected 1 imported alert rule, got %+v err=%v", preview.Summary, err)
	}

	imported, err := dstBackup.Import(ctx, archive)
	if err != nil || imported.Summary.Imported.AlertRules != 1 {
		t.Fatalf("Import expected 1 imported alert rule, got %+v err=%v", imported.Summary, err)
	}

	gotRules, err := dstStore.ListAlertRules(ctx)
	if err != nil || len(gotRules) != 1 || gotRules[0].ID != "alrl_backup_cpu" || gotRules[0].Name != "Backup CPU Rule" {
		t.Fatalf("unexpected imported alert rules: %+v err=%v", gotRules, err)
	}

	// Re-importing the same backup skips duplicate alert rules cleanly
	reimported, err := dstBackup.Import(ctx, archive)
	if err != nil || reimported.Summary.Imported.AlertRules != 0 || reimported.Summary.SkippedConflict.AlertRules != 1 {
		t.Fatalf("expected 1 skipped conflict on re-import, got %+v err=%v", reimported.Summary, err)
	}

	// Legacy backup archive without alert_rules.json imports cleanly without touching existing rules
	legacyRes, err := dstBackup.Import(ctx, withoutRules)
	if err != nil || legacyRes.Summary.Imported.AlertRules != 0 {
		t.Fatalf("legacy backup without alert_rules.json failed: res=%+v err=%v", legacyRes.Summary, err)
	}
	gotRules, err = dstStore.ListAlertRules(ctx)
	if err != nil || len(gotRules) != 1 {
		t.Fatalf("expected existing alert rule preserved after legacy import, got %+v err=%v", gotRules, err)
	}
}

func TestBackupImportRemapsAlertRuleServiceIDs(t *testing.T) {
	t.Parallel()
	ctx := backupTestContext()
	srcCfg := newBackupTestConfig(t)
	srcStore := newBackupTestStore(t, srcCfg)

	now := time.Now().UTC().Truncate(time.Microsecond)
	if err := srcStore.SaveService(ctx, storage.Service{
		ID:           1,
		Kind:         storage.ServiceKindWeb,
		Name:         "From Backup Web",
		EntryAgentID: legacytest.AgentLocal,
		Enabled:      true,
		Entry:        storage.ServiceEntryPoint{FrontendURL: "http://from-backup.example.com"},
		Backends:     []storage.ServiceBackend{{URL: "http://127.0.0.1:8081"}},
		Routing:      storage.ServiceRouting{PathMode: storage.ServicePathDirect},
	}); err != nil {
		t.Fatalf("SaveService src failed: %v", err)
	}
	if err := srcStore.SaveAlertRule(ctx, storage.AlertRuleRow{
		ID:              "alrl_svc_valid",
		Name:            "Backup Service Rule",
		Enabled:         true,
		TriggerType:     AlertEventBackendUnhealthy,
		ConditionJSON:   `{}`,
		ScopeJSON:       `{"mode":"services","service_ids":[1]}`,
		Severity:        "critical",
		ChannelIDsJSON:  `["alch_ops"]`,
		CooldownSeconds: 300,
		NotifyRecovery:  true,
		QuietHoursJSON:  `{}`,
		CreatedAt:       now,
		UpdatedAt:       now,
	}); err != nil {
		t.Fatalf("SaveAlertRule valid failed: %v", err)
	}
	if err := srcStore.SaveAlertRule(ctx, storage.AlertRuleRow{
		ID:              "alrl_svc_missing",
		Name:            "Broken Service Rule",
		Enabled:         true,
		TriggerType:     AlertEventBackendUnhealthy,
		ConditionJSON:   `{}`,
		ScopeJSON:       `{"mode":"services","service_ids":[999]}`,
		Severity:        "warning",
		ChannelIDsJSON:  `["alch_ops"]`,
		CooldownSeconds: 300,
		NotifyRecovery:  true,
		QuietHoursJSON:  `{}`,
		CreatedAt:       now,
		UpdatedAt:       now,
	}); err != nil {
		t.Fatalf("SaveAlertRule missing failed: %v", err)
	}

	archive, _, err := newBackupTestService(srcCfg, srcStore).Export(ctx)
	if err != nil {
		t.Fatalf("Export failed: %v", err)
	}

	// Destination already has an unrelated service using ID 1, forcing ID remapping!
	dstCfg := newBackupTestConfig(t)
	dstStore := newBackupTestStore(t, dstCfg)
	if err := dstStore.SaveService(ctx, storage.Service{
		ID:           1,
		Kind:         storage.ServiceKindWeb,
		Name:         "Existing Dst Web",
		EntryAgentID: legacytest.AgentLocal,
		Enabled:      true,
		Entry:        storage.ServiceEntryPoint{FrontendURL: "http://existing-dst.example.com"},
		Backends:     []storage.ServiceBackend{{URL: "http://127.0.0.1:8080"}},
		Routing:      storage.ServiceRouting{PathMode: storage.ServicePathDirect},
	}); err != nil {
		t.Fatalf("SaveService dst failed: %v", err)
	}

	dstBackup := newBackupTestService(dstCfg, dstStore)
	preview, err := dstBackup.Preview(ctx, archive)
	if err != nil {
		t.Fatalf("Preview failed: %v", err)
	}
	if preview.Summary.Imported.AlertRules != 1 || preview.Summary.SkippedInvalid.AlertRules != 1 {
		t.Fatalf("Preview expected 1 imported + 1 skipped_invalid alert rule, got imported=%+v invalid=%+v", preview.Summary.Imported, preview.Summary.SkippedInvalid)
	}

	imported, err := dstBackup.Import(ctx, archive)
	if err != nil {
		t.Fatalf("Import failed: %v", err)
	}
	if imported.Summary.Imported.AlertRules != 1 || imported.Summary.SkippedInvalid.AlertRules != 1 {
		t.Fatalf("Import expected 1 imported + 1 skipped_invalid alert rule, got imported=%+v invalid=%+v", imported.Summary.Imported, imported.Summary.SkippedInvalid)
	}

	dstServices, err := dstStore.ListServices(ctx)
	if err != nil {
		t.Fatalf("ListServices dst failed: %v", err)
	}
	var remappedServiceID int
	for _, svc := range dstServices {
		if svc.Name == "From Backup Web" {
			remappedServiceID = svc.ID
		}
	}
	if remappedServiceID == 0 || remappedServiceID == 1 {
		t.Fatalf("expected imported service to be remapped away from ID 1, got %d (services=%+v)", remappedServiceID, dstServices)
	}

	gotRules, err := dstStore.ListAlertRules(ctx)
	if err != nil || len(gotRules) != 1 || gotRules[0].ID != "alrl_svc_valid" {
		t.Fatalf("unexpected imported alert rules: %+v err=%v", gotRules, err)
	}
	rule := alertRuleFromRow(gotRules[0])
	if len(rule.Scope.ServiceIDs) != 1 || rule.Scope.ServiceIDs[0] != remappedServiceID {
		t.Fatalf("expected alert rule scope.service_ids remapped to [%d], got %+v", remappedServiceID, rule.Scope.ServiceIDs)
	}
}
