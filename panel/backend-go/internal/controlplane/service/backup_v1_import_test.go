package service

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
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

const backupTestRelayCertificateID = 40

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
	store, err := storage.NewSQLiteStore(cfg.DataDir, cfg.LocalAgentID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.EnsureServicesSchema(context.Background()); err != nil {
		t.Fatalf("EnsureServicesSchema() error = %v", err)
	}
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

// seedLegacyBackupBase stores the agents, relay listeners and egress profiles
// of the legacytest dataset.
func seedLegacyBackupBase(t *testing.T, ctx context.Context, store *storage.GormStore, dataset legacytest.Dataset) {
	t.Helper()
	for _, agentID := range []string{legacytest.AgentEdgeA, legacytest.AgentEdgeB} {
		if err := store.SaveAgent(ctx, storage.AgentRow{
			ID: agentID, Name: agentID, AgentToken: "token-" + agentID, Platform: "linux-amd64",
			Version: "2.0.0", TagsJSON: `[]`, CapabilitiesJSON: backupTestCapabilities(),
		}); err != nil {
			t.Fatalf("SaveAgent(%s) error = %v", agentID, err)
		}
	}
	// Enabled relay listeners need a certificate; the dataset rows do not
	// carry one, so attach an uploaded certificate with pin_only TLS.
	if err := store.SaveManagedCertificates(ctx, []storage.ManagedCertificateRow{{
		ID: backupTestRelayCertificateID, Domain: "relay.example.net", Enabled: true, Scope: "domain", IssuerMode: "local_http01",
		TargetAgentIDs: `["edge-b","local"]`, Status: "active", LastIssueAt: "2026-11-01T00:00:00Z", MaterialHash: "relay-hash",
		AgentReports: `{}`, ACMEInfo: `{}`, Usage: "https", CertificateType: "uploaded", TagsJSON: `[]`, Revision: 2,
	}}); err != nil {
		t.Fatalf("SaveManagedCertificates() error = %v", err)
	}
	if err := store.SaveManagedCertificateMaterial(ctx, "relay.example.net", storage.ManagedCertificateBundle{
		Domain: "relay.example.net", CertPEM: "cert-pem", KeyPEM: "key-pem",
	}); err != nil {
		t.Fatalf("SaveManagedCertificateMaterial() error = %v", err)
	}
	listenersByAgent := map[string][]storage.RelayListenerRow{}
	for _, row := range dataset.RelayListeners {
		row.CertificateID = backupIntPtr(backupTestRelayCertificateID)
		row.TLSMode = "pin_only"
		row.PinSetJSON = `[{"type":"spki","value":"pin-` + row.Name + `"}]`
		listenersByAgent[row.AgentID] = append(listenersByAgent[row.AgentID], row)
	}
	for agentID, rows := range listenersByAgent {
		if err := store.SaveRelayListeners(ctx, agentID, rows); err != nil {
			t.Fatalf("SaveRelayListeners(%s) error = %v", agentID, err)
		}
	}
	if err := store.SaveEgressProfiles(ctx, dataset.EgressProfiles); err != nil {
		t.Fatalf("SaveEgressProfiles() error = %v", err)
	}
}

// seedLegacyRules stores the dataset's HTTP and L4 rules in the rule-era
// tables (the pre-migration state).
func seedLegacyRules(t *testing.T, ctx context.Context, store *storage.GormStore, dataset legacytest.Dataset) {
	t.Helper()
	httpByAgent := map[string][]storage.HTTPRuleRow{}
	for _, row := range dataset.HTTPRules {
		httpByAgent[row.AgentID] = append(httpByAgent[row.AgentID], row)
	}
	for agentID, rows := range httpByAgent {
		if err := store.SaveHTTPRules(ctx, agentID, rows); err != nil {
			t.Fatalf("SaveHTTPRules(%s) error = %v", agentID, err)
		}
	}
	l4ByAgent := map[string][]storage.L4RuleRow{}
	for _, row := range dataset.L4Rules {
		l4ByAgent[row.AgentID] = append(l4ByAgent[row.AgentID], row)
	}
	for agentID, rows := range l4ByAgent {
		if err := store.SaveL4Rules(ctx, agentID, rows); err != nil {
			t.Fatalf("SaveL4Rules(%s) error = %v", agentID, err)
		}
	}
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

func readBackupArchiveFiles(t *testing.T, archive []byte) map[string][]byte {
	t.Helper()
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		t.Fatalf("gzip.NewReader() error = %v", err)
	}
	tr := tar.NewReader(gz)
	files := map[string][]byte{}
	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("tar.Next() error = %v", err)
		}
		content, err := io.ReadAll(tr)
		if err != nil {
			t.Fatal(err)
		}
		files[header.Name] = content
	}
	return files
}

func canonicalBackupJSON(t *testing.T, content []byte) string {
	t.Helper()
	var value any
	if err := json.Unmarshal(content, &value); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, content)
	}
	if manifest, ok := value.(map[string]any); ok {
		delete(manifest, "source_app_version")
		delete(manifest, "exported_at")
	}
	canonical, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return string(canonical) + "\n"
}

// TestBackupV1FixtureIsRuleEraExport proves testdata/backup_v1 is exactly what
// the rule-era exporter (ExportLegacyV1Backup) writes for the legacytest
// dataset. Set NRE_UPDATE_BACKUP_V1_FIXTURE=1 to regenerate it.
func TestBackupV1FixtureIsRuleEraExport(t *testing.T) {
	ctx := backupTestContext()
	cfg := newBackupTestConfig(t)
	store := newBackupTestStore(t, cfg)
	dataset := backupLegacyDataset()
	seedLegacyBackupBase(t, ctx, store, dataset)
	seedLegacyRules(t, ctx, store, dataset)

	archive, _, err := newBackupTestService(cfg, store).ExportLegacyV1(ctx)
	if err != nil {
		t.Fatalf("ExportLegacyV1() error = %v", err)
	}
	exported := readBackupArchiveFiles(t, archive)
	if _, ok := exported[backupServicesFile]; ok {
		t.Fatalf("v1 export must not contain %s", backupServicesFile)
	}
	if os.Getenv("NRE_UPDATE_BACKUP_V1_FIXTURE") == "1" {
		if err := os.MkdirAll(backupV1FixtureDir, 0o755); err != nil {
			t.Fatal(err)
		}
		for _, name := range backupV1FixtureFiles {
			if err := os.WriteFile(filepath.Join(backupV1FixtureDir, name), []byte(canonicalBackupJSON(t, exported[name])), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	// Certificate material is not stored under testdata; it must match the
	// placeholder entries loadBackupV1Fixture writes.
	exportedMaterials := map[string]string{}
	for name, content := range exported {
		if strings.HasPrefix(name, backupMaterialPrefix+"/") {
			exportedMaterials[name] = string(content)
		}
	}
	if !reflect.DeepEqual(exportedMaterials, backupV1FixtureMaterials) {
		t.Fatalf("fixture material differs from the rule-era export: got %v, want %v", exportedMaterials, backupV1FixtureMaterials)
	}
	for _, name := range backupV1FixtureFiles {
		content, ok := exported[name]
		if !ok {
			t.Fatalf("v1 export is missing %s", name)
		}
		fixture, err := os.ReadFile(filepath.Join(backupV1FixtureDir, name))
		if err != nil {
			t.Fatalf("read fixture %s: %v", name, err)
		}
		if got, want := canonicalBackupJSON(t, content), canonicalBackupJSON(t, fixture); got != want {
			t.Fatalf("%s differs from the rule-era export\n got: %s\nwant: %s", name, got, want)
		}
	}
	var manifest BackupManifest
	if err := json.Unmarshal(exported[backupManifestFile], &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.PackageVersion != BackupPackageVersionV1 {
		t.Fatalf("legacy export package_version = %d, want 1", manifest.PackageVersion)
	}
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
	for _, agentID := range dataset.AgentIDs {
		rows, err := store.ListHTTPRules(ctx, agentID)
		if err != nil {
			t.Fatal(err)
		}
		l4Rows, err := store.ListL4Rules(ctx, agentID)
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) != 0 || len(l4Rows) != 0 {
			t.Fatalf("v1 import wrote rule-era rows for %s: %d http, %d l4", agentID, len(rows), len(l4Rows))
		}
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

func TestBackupV1ImportRemapsIDsAndAgents(t *testing.T) {
	ctx := backupTestContext()
	archive := loadBackupV1Fixture(t)
	cfg := newBackupTestConfig(t)
	store := newBackupTestStore(t, cfg)

	// The target already uses rule ID 1 for another service and already has a
	// relay listener with ID 10 under a different name; agent edge-a exists
	// under another ID with the same name.
	if err := store.SaveAgent(ctx, storage.AgentRow{ID: "edge-a-target", Name: legacytest.AgentEdgeA, AgentToken: "token-target", TagsJSON: `[]`, CapabilitiesJSON: backupTestCapabilities()}); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveRelayListeners(ctx, "edge-a-target", []storage.RelayListenerRow{{
		ID: 10, AgentID: "edge-a-target", Name: "other", BindHostsJSON: `["0.0.0.0"]`, ListenHost: "0.0.0.0", ListenPort: 9443,
		PublicHost: "other.example.net", PublicPort: 9443, Enabled: true, TLSMode: "pin_or_ca", TransportMode: "tls_tcp",
		ObfsMode: "off", PinSetJSON: `[]`, TrustedCACertificateIDs: `[]`, TagsJSON: `[]`, Revision: 1,
	}}); err != nil {
		t.Fatal(err)
	}
	existing := storage.Service{
		ID: 1, Kind: storage.ServiceKindWeb, Name: "existing", EntryAgentID: legacytest.AgentLocal, Enabled: true,
		Entry:    storage.ServiceEntryPoint{FrontendURL: "http://existing.example.com"},
		Backends: []storage.ServiceBackend{{URL: "http://127.0.0.1:1"}}, Routing: storage.ServiceRouting{PathMode: storage.ServicePathDirect},
	}
	if err := store.SaveServices(ctx, []storage.Service{existing}); err != nil {
		t.Fatal(err)
	}

	result, err := newBackupTestService(cfg, store).Import(ctx, archive)
	if err != nil {
		t.Fatalf("Import() error = %v", err)
	}
	converted := map[string]BackupConvertedItem{}
	for _, item := range result.Report.Converted {
		converted[item.SourceKey] = item
	}
	multi := converted["http://media.example.com"]
	if multi.SourceID != legacytest.HTTPMultiBackend || multi.ServiceID == legacytest.HTTPMultiBackend || multi.ServiceID <= 0 {
		t.Fatalf("rule 1 must be remapped to a free service ID: %+v", multi)
	}
	relay := converted["https://relay.example.com"]
	if relay.EntryAgentID != "edge-a-target" || relay.SourceAgentID != legacytest.AgentEdgeA {
		t.Fatalf("edge-a rules must move to the existing agent with the same name: %+v", relay)
	}
	service, ok, err := store.GetService(ctx, relay.ServiceID)
	if err != nil || !ok {
		t.Fatalf("GetService(%d) ok=%v err=%v", relay.ServiceID, ok, err)
	}
	listeners, err := store.ListRelayListeners(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	listenerIDByName := map[string]int{}
	for _, row := range listeners {
		listenerIDByName[row.Name] = row.ID
	}
	wantLayers := [][]int{{listenerIDByName["edge-b-main"]}}
	if listenerIDByName["edge-b-main"] == 10 || !reflect.DeepEqual(service.Routing.RelayLayers, wantLayers) {
		t.Fatalf("relay layers must follow the remapped listener: got %v want %v (listeners %v)", service.Routing.RelayLayers, wantLayers, listenerIDByName)
	}
	if got, ok, _ := store.GetService(ctx, 1); !ok || got.Name != "existing" {
		t.Fatalf("existing service 1 was changed: %+v", got)
	}
	if !strings.Contains(strings.Join(reportKeys(result.Report.SkippedConflict, "agent"), ","), legacytest.AgentEdgeA) {
		t.Fatalf("edge-a must be reported as an agent conflict: %+v", result.Report.SkippedConflict)
	}
}
