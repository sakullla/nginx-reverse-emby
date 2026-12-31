package service

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service/legacy"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service/legacy/legacytest"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

const backupV1FixtureDir = "testdata/backup_v1"

// backupV1FixtureFiles is the file order of a v1 package (encodeBackupBundle).
var backupV1FixtureFiles = []string{
	backupManifestFile,
	backupAgentsFile,
	backupHTTPRulesFile,
	backupL4RulesFile,
	backupEgressProfilesFile,
	backupRelayListenersFile,
	backupCertificatesFile,
	backupVersionPoliciesFile,
	backupTrafficPoliciesFile,
	backupTrafficBaselinesFile,
}

// backupV1FixtureMaterials is the certificate material of the v1 fixture.
// It is placeholder text (the material seedLegacyBackupBase stores), written
// into the package at runtime so no PEM file is committed under testdata.
var backupV1FixtureMaterials = map[string]string{
	backupMaterialPath("relay.example.net", "cert.pem"): "cert-pem",
	backupMaterialPath("relay.example.net", "key.pem"):  "key-pem",
}

var backupTestNow = time.Date(2026, 12, 17, 8, 0, 0, 0, time.UTC)

// backupTestBasicAuthHash is a fixed bcrypt hash (password "secret") so the
// committed v1 fixture is stable; legacytest generates a new hash per process.
const backupTestBasicAuthHash = "$2a$04$pO//NJR66fOJzZhXGYVPhOde8p8rg1trygsShBHr0ifCwt01aaegW"

// backupLegacyDataset is the legacytest dataset with a stable basic auth hash.
func backupLegacyDataset() legacytest.Dataset {
	dataset := legacytest.New()
	for index := range dataset.HTTPRules {
		row := &dataset.HTTPRules[index]
		row.BasicAuthJSON = strings.ReplaceAll(row.BasicAuthJSON, legacytest.BasicAuthHash(), backupTestBasicAuthHash)
	}
	return dataset
}

func backupTestContext() context.Context {
	return WithSystemMutationPrincipal(context.Background(), "system:test")
}

func newBackupTestConfig(t *testing.T) config.Config {
	t.Helper()
	return config.Config{LocalAgentID: legacytest.AgentLocal, EnableLocalAgent: true, DataDir: t.TempDir()}
}

func newBackupTestStore(t *testing.T, cfg config.Config) *storage.GormStore {
	t.Helper()
	store, err := newServiceSQLiteStore(t, cfg.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func newBackupTestService(cfg config.Config, store backupStore) *backupService {
	svc := NewBackupService(cfg, store)
	svc.now = func() time.Time { return backupTestNow }
	return svc
}

// backupTestCapabilities is the frozen rule-era capability set of the fixture
// agents (testdata/backup_v1/agents.json); it must not follow later additions
// to defaultLocalCapabilities.
func backupTestCapabilities() string {
	return marshalJSON([]string{
		"http_rules", "local_acme", "cert_install", "managed_certificate_reports_v1", "l4",
		"relay_quic", "egress_profiles", "package_manifest_v1", "plugin_generation_v1",
	}, "[]")
}

// loadBackupV1Fixture packs testdata/backup_v1 into a v1 tar.gz package and
// adds the placeholder certificate material entries (backupV1FixtureMaterials).
func loadBackupV1Fixture(t *testing.T) []byte {
	t.Helper()
	var buffer bytes.Buffer
	gz := gzip.NewWriter(&buffer)
	tw := tar.NewWriter(gz)
	writeEntry := func(name string, content []byte) {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(content)), ModTime: backupTestNow}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(content); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range backupV1FixtureFiles {
		content, err := os.ReadFile(filepath.Join(backupV1FixtureDir, filepath.FromSlash(name)))
		if err != nil {
			t.Fatalf("read fixture %s: %v", name, err)
		}
		writeEntry(name, content)
	}
	materialNames := make([]string, 0, len(backupV1FixtureMaterials))
	for name := range backupV1FixtureMaterials {
		materialNames = append(materialNames, name)
	}
	sort.Strings(materialNames)
	for _, name := range materialNames {
		writeEntry(name, []byte(backupV1FixtureMaterials[name]))
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

// comparableBackupService drops the fields an import legitimately assigns
// anew: entry token, revision and timestamps.
func comparableBackupService(service storage.Service) storage.Service {
	service.EntryToken = ""
	service.Revision = 0
	service.CreatedAt = ""
	service.UpdatedAt = ""
	return service
}

// assertSameBackupService compares services in their persisted JSON form
// (nil and empty collections are equivalent there), ignoring the fields an
// import assigns anew.
func assertSameBackupService(t *testing.T, got, want storage.Service) {
	t.Helper()
	gotJSON, err := json.MarshalIndent(comparableBackupService(got), "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	wantJSON, err := json.MarshalIndent(comparableBackupService(want), "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotJSON, wantJSON) {
		t.Fatalf("service %d differs\n got: %s\nwant: %s", want.ID, gotJSON, wantJSON)
	}
}

func servicesByID(services []storage.Service) map[int]storage.Service {
	out := make(map[int]storage.Service, len(services))
	for _, service := range services {
		out[service.ID] = service
	}
	return out
}

func sortedServiceIDs(services []storage.Service) []int {
	ids := make([]int, 0, len(services))
	for _, service := range services {
		ids = append(ids, service.ID)
	}
	slices.Sort(ids)
	return ids
}

func reportKeys(items []BackupImportItem, kind string) []string {
	keys := []string{}
	for _, item := range items {
		if item.Kind == kind {
			keys = append(keys, item.Key)
		}
	}
	sort.Strings(keys)
	return keys
}

// The v1 rules that cannot become services in the target: the damaged rule
// references a relay listener that does not exist, and the plugin-provider
// rule references a plugin instance that the target does not have.
var backupV1UnconvertibleRules = map[int]string{
	legacytest.HTTPDamaged:        "http://damaged.example.com",
	legacytest.HTTPPluginProvider: "https://plugin.example.com",
}

func TestBackupV1ImportConvertsRulesLikeMigration(t *testing.T) {
	t.Parallel()
	ctx := backupTestContext()
	archive := loadBackupV1Fixture(t)
	dataset := backupLegacyDataset()

	// Expected: the startup migration (legacy.ConvertToServices) applied to
	// the same rule-era rows. A v1 backup carries no access services.
	httpRows := []storage.HTTPRuleRow{}
	for _, row := range dataset.HTTPRules {
		if _, skipped := backupV1UnconvertibleRules[row.ID]; !skipped {
			httpRows = append(httpRows, row)
		}
	}
	expected, _, migrationReport := legacy.ConvertToServices(httpRows, dataset.L4Rules, nil, dataset.RelayListeners)
	if len(migrationReport.Unmapped) != 0 {
		t.Fatalf("fixture rules should convert without unmapped values, got %+v", migrationReport.Unmapped)
	}

	cfg := newBackupTestConfig(t)
	store := newBackupTestStore(t, cfg)
	backup := newBackupTestService(cfg, store)

	preview, err := backup.Preview(ctx, archive)
	if err != nil {
		t.Fatalf("Preview() error = %v", err)
	}
	result, err := backup.Import(ctx, archive)
	if err != nil {
		t.Fatalf("Import() error = %v", err)
	}
	for name, res := range map[string]BackupImportResult{"preview": preview, "import": result} {
		if res.Manifest.PackageVersion != BackupPackageVersionV1 {
			t.Fatalf("%s manifest version = %d", name, res.Manifest.PackageVersion)
		}
		if res.Summary.Imported.Services != len(expected) || res.Summary.Converted != len(expected) {
			t.Fatalf("%s summary = %+v, want %d services converted; report=%+v", name, res.Summary, len(expected), res.Report)
		}
		if len(res.Report.Notes) != 1 || res.Report.Notes[0].Code != BackupImportNoteV1NoAccessServices || !strings.Contains(res.Report.Notes[0].Message, "access service") {
			t.Fatalf("%s must note that v1 packages carry no access service grouping: %+v", name, res.Report.Notes)
		}
		if res.Summary.Imported.HTTPRules != 0 || res.Summary.Imported.L4Rules != 0 {
			t.Fatalf("%s must import services, not rules: %+v", name, res.Summary.Imported)
		}
		if got := len(res.Report.Converted); got != len(expected) {
			t.Fatalf("%s converted section has %d items, want %d", name, got, len(expected))
		}
		unconvertible := map[string]string{}
		for _, item := range res.Report.Unconvertible {
			unconvertible[item.SourceKey] = item.Reason
			if item.SourceKind != "http_rule" || item.Reason == "" || item.Preserved {
				t.Fatalf("%s unexpected unconvertible item %+v", name, item)
			}
		}
		if len(unconvertible) != len(backupV1UnconvertibleRules) || res.Summary.Unconvertible != len(backupV1UnconvertibleRules) {
			t.Fatalf("%s unconvertible = %+v, want %v", name, res.Report.Unconvertible, backupV1UnconvertibleRules)
		}
		for _, key := range backupV1UnconvertibleRules {
			if _, ok := unconvertible[key]; !ok {
				t.Fatalf("%s unconvertible section misses %s: %+v", name, key, res.Report.Unconvertible)
			}
		}
		if !reflect.DeepEqual(reportKeys(res.Report.SkippedInvalid, "http_rule"), []string{"http://damaged.example.com", "https://plugin.example.com"}) {
			t.Fatalf("%s skipped_invalid = %+v", name, res.Report.SkippedInvalid)
		}
	}
	if !reflect.DeepEqual(preview.Report.Converted, result.Report.Converted) {
		t.Fatalf("preview converted section differs from import\npreview=%+v\nimport=%+v", preview.Report.Converted, result.Report.Converted)
	}

	converted := map[int]BackupConvertedItem{}
	for _, item := range result.Report.Converted {
		converted[item.ServiceID] = item
		if item.SourceID != item.ServiceID {
			t.Fatalf("empty target must keep rule IDs: %+v", item)
		}
	}
	if item := converted[legacytest.HTTPSFull]; item.SourceKind != "http_rule" || item.SourceAgentID != legacytest.AgentEdgeA || item.SourceKey != "https://secure.example.com" || item.ServiceKind != storage.ServiceKindWeb {
		t.Fatalf("converted HTTPS rule item = %+v", item)
	}
	if item := converted[legacytest.L4ProxyProto]; item.SourceKind != "l4_rule" || item.ServiceKind != storage.ServiceKindPort || item.PathMode != storage.ServicePathCustom {
		t.Fatalf("converted PROXY protocol rule item = %+v", item)
	}

	services, err := store.ListServices(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := sortedServiceIDs(services), sortedServiceIDs(expected); !reflect.DeepEqual(got, want) {
		t.Fatalf("imported service IDs = %v, want %v", got, want)
	}
	got := servicesByID(services)
	for _, want := range expected {
		imported := got[want.ID]
		if imported.EntryToken == "" || imported.Revision <= 0 || imported.CreatedAt == "" {
			t.Fatalf("service %d was not given a token/revision/timestamp: %+v", want.ID, imported)
		}
		assertSameBackupService(t, imported, want)
	}

	// The imported services compile to the same runtime entries the rules
	// produced before migration (the migration equivalence invariant).
	compiled, err := storage.CompileServicesRows(services)
	if err != nil {
		t.Fatalf("CompileServicesRows() error = %v", err)
	}
	if len(compiled.HTTPRules) != len(httpRows) || len(compiled.L4Rules) != len(dataset.L4Rules) {
		t.Fatalf("compiled %d http / %d l4 entries, want %d / %d", len(compiled.HTTPRules), len(compiled.L4Rules), len(httpRows), len(dataset.L4Rules))
	}

	// Rules are never written to the rule-era tables.
	legacyHTTP, legacyL4, err := store.ListLegacyRuleRows(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(legacyHTTP) != 0 || len(legacyL4) != 0 {
		t.Fatalf("v1 import wrote rule-era rows: %d http, %d l4", len(legacyHTTP), len(legacyL4))
	}

	// Importing the same backup again skips every rule as a conflict and
	// leaves the services untouched.
	again, err := backup.Import(ctx, archive)
	if err != nil {
		t.Fatalf("second Import() error = %v", err)
	}
	if again.Summary.Imported.Services != 0 || again.Summary.SkippedConflict.HTTPRules+again.Summary.SkippedConflict.L4Rules != len(expected) {
		t.Fatalf("second import summary = %+v report=%+v", again.Summary, again.Report)
	}
	after, err := store.ListServices(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(after, services) {
		t.Fatalf("second import changed services")
	}
}
