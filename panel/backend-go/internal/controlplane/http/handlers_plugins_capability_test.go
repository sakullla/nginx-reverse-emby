package http

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/marketplace"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/plugins"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

type capabilityPluginSeed struct {
	pluginID         string
	name             string
	version          string
	sourceID         string
	sourceKind       string
	desiredLifecycle string
	currentLifecycle string
	runtimeYAML      string
	extensionPoints  []string
	uiRouteID        string
	wasmPolicy       bool
}

func seedCapabilityPlugin(t *testing.T, cacheRoot string, store *storage.GormStore, spec capabilityPluginSeed) storage.InstalledPluginRow {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Second)
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pub := key.Public().(ed25519.PublicKey)
	pubB64 := base64.StdEncoding.EncodeToString(pub)
	fp, err := marketplace.SourceSignerFingerprint(pubB64)
	if err != nil {
		t.Fatal(err)
	}
	pkgDir := t.TempDir()
	var artifactPath string
	var artifactBytes []byte
	var artifactMode string
	var artifactExtra string
	if spec.wasmPolicy {
		artifactPath = "artifacts/policy.wasm"
		encodedWasm, readErr := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "plugin-sdk", "policy", "v1", "testdata", "compatible_guest.wasm.hex"))
		if readErr != nil {
			t.Fatal(readErr)
		}
		var decodeErr error
		artifactBytes, decodeErr = hex.DecodeString(strings.TrimSpace(string(encodedWasm)))
		if decodeErr != nil {
			t.Fatal(decodeErr)
		}
		artifactMode = "wasm"
	} else {
		binName := "plugin"
		if runtime.GOOS == "windows" {
			binName += ".exe"
		}
		artifactPath = "artifacts/" + runtime.GOOS + "-" + runtime.GOARCH + "/" + binName
		artifactBytes = readProjectionTestELFArtifact(t)
		artifactMode = "executable"
		artifactExtra = fmt.Sprintf("    goos: %s\n    goarch: %s\n", runtime.GOOS, runtime.GOARCH)
	}
	if err := os.MkdirAll(filepath.Join(pkgDir, filepath.Dir(artifactPath)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkgDir, artifactPath), artifactBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkgDir, plugins.ConfigSchemaFile), []byte(`{"type":"object","additionalProperties":false}`), 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(artifactBytes)
	extYAML := "[" + strings.Join(spec.extensionPoints, ", ") + "]"
	uiRouteYAML := ""
	if spec.uiRouteID != "" {
		uiRouteYAML = fmt.Sprintf("ui_route_id: %s\n", spec.uiRouteID)
	}
	runtimeYAML := spec.runtimeYAML
	if runtimeYAML == "" {
		if spec.wasmPolicy {
			runtimeYAML = fmt.Sprintf(`  kind: wasm-policy
  abi: nre:policy/v1
  host_scope: agent
  entry: %s
  policy_kind: rate`, artifactPath)
		} else {
			runtimeYAML = `  kind: rpc-service
  abi: nre:rpc/v1
  host_scope: control-plane
  entry: plugin`
		}
	}
	permsYAML := "[http.outbound]"
	timeoutMS := 2000
	budgetExtra := "  cpu_millis: 100\n  restarts: 1\n"
	failureRestart := "on-failure"
	if spec.wasmPolicy {
		permsYAML = "[policy.read, event.emit]"
		timeoutMS = 20
		budgetExtra = ""
		failureRestart = "never"
	}
	manifestYAML := fmt.Sprintf(`schema_version: 1
id: %s
version: %s
name: %q
description: %q
compatibility:
  host: "*"
  agent: "*"
runtime:
%s
artifacts:
  - path: %s
    sha256: %s
    size: %d
    mode: %s
%sextension_points: %s
%spermissions: %s
config_schema: config.schema.json
resource_budget:
  timeout_ms: %d
  memory_bytes: 1048576
  concurrency: 8
  input_bytes: 65536
  output_bytes: 4096
%sfailure_policy:
  on_error: fail-open
  on_budget: fail-open
  restart: %s
  core_fallback: preserve
signature:
  algorithm: ed25519
  key_id: signer-1
  file: package.sig
cleanup:
  instances: delete
  config: delete
  owned_data: delete
  grants: delete
  shared_refs: retain
  audit_events: retain
`, spec.pluginID, spec.version, spec.name, spec.name+" description", runtimeYAML, artifactPath, hex.EncodeToString(sum[:]), len(artifactBytes), artifactMode, artifactExtra, extYAML, uiRouteYAML, permsYAML, timeoutMS, budgetExtra, failureRestart)
	if err := os.WriteFile(filepath.Join(pkgDir, plugins.PackageManifestFile), []byte(manifestYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	digest, err := plugins.ComputePackageDigest(pkgDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkgDir, plugins.PackageDigestFile), []byte(digest+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkgDir, plugins.PackageSignatureFile), []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(key, []byte(digest)))+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	validator := plugins.NewValidator(plugins.ValidatorOptions{
		HostVersion:         "0.0.0-dev",
		TrustedSigners:      map[string]ed25519.PublicKey{"signer-1": pub},
		TrustedSignerPolicy: plugins.TrustedSignerPolicyExact,
	})
	validated, err := validator.ValidatePackage(pkgDir, plugins.PackageExpectation{ID: spec.pluginID, Version: spec.version, SignatureKeyID: "signer-1"})
	if err != nil {
		t.Fatalf("ValidatePackage(%s) error = %v", spec.pluginID, err)
	}
	sourceID := spec.sourceID
	if sourceID == "" {
		sourceID = "custom-cap"
	}
	sourceKind := spec.sourceKind
	if sourceKind == "" {
		sourceKind = marketplace.SourceKindCustom
	}
	trust := marketplace.SignatureTrust{
		SourceID: sourceID, SourceKind: sourceKind,
		KeyID: "signer-1", PublicKey: pubB64, Fingerprint: fp,
	}
	cachePath, err := marketplace.ImportVerifiedPackage(cacheRoot, validated, validator, trust)
	if err != nil {
		t.Fatalf("ImportVerifiedPackage(%s) error = %v", spec.pluginID, err)
	}
	manifestJSON, err := json.Marshal(validated.Manifest)
	if err != nil {
		t.Fatal(err)
	}
	schemaJSON, err := json.Marshal(validated.ConfigSchema)
	if err != nil {
		t.Fatal(err)
	}
	cleanupJSON, err := json.Marshal(validated.Manifest.Cleanup)
	if err != nil {
		t.Fatal(err)
	}
	pkgRow := storage.PluginPackageRow{
		Digest: validated.Digest, PluginID: spec.pluginID, Version: spec.version, SourceID: sourceID, SourceKind: sourceKind,
		SignatureKeyID: "signer-1", SignaturePublicKey: pubB64, SignatureFingerprint: fp,
		CachePath: cachePath, ManifestJSON: string(manifestJSON),
		ConfigSchemaJSON: string(schemaJSON), VerifiedAt: now,
	}
	pkgRow.Identity = storage.PluginPackageIdentity(validated.Digest, sourceID, fp)
	pkgRow, artifacts, err := storage.ProjectPluginPackage(pkgRow, validated.Manifest)
	if err != nil {
		t.Fatal(err)
	}
	opID := "op-install-cap-" + spec.pluginID
	operation := storage.PluginOperationRow{
		ID: opID, PluginID: spec.pluginID, Kind: "install", Status: "succeeded",
		TargetPackageDigest: validated.Digest, TargetPackageIdentity: pkgRow.Identity,
		TargetSignatureKeyID: "signer-1", TargetSignaturePublicKey: pubB64, TargetSignatureFingerprint: fp,
		ActorID: "admin", AgentResultsJSON: `{}`, SourceID: sourceID, SourceKind: sourceKind,
		CreatedAt: now, CompletedAt: &now,
	}
	if err := storage.BindPluginOperationPackage(&operation, pkgRow); err != nil {
		t.Fatal(err)
	}
	desired := spec.desiredLifecycle
	if desired == "" {
		desired = "enabled"
	}
	current := spec.currentLifecycle
	if current == "" {
		current = "active"
	}
	installed := storage.InstalledPluginRow{
		PluginID: spec.pluginID, ActivePackageDigest: validated.Digest, ActivePackageIdentity: pkgRow.Identity,
		RuntimeKind: validated.Manifest.Runtime.Kind, RuntimeABI: validated.Manifest.Runtime.ABI, HostScope: validated.Manifest.Runtime.HostScope,
		ActiveSourceID: sourceID, ActiveSourceKind: sourceKind,
		ActiveSignatureKeyID: "signer-1", ActiveSignaturePublicKey: pubB64, ActiveSignatureFingerprint: fp,
		DesiredLifecycle: desired, CurrentLifecycle: current, CleanupPolicyJSON: string(cleanupJSON),
		LastOperationID: opID, StateVersion: 1, InstalledAt: now, UpdatedAt: now,
	}
	if err := store.InstallPlugin(t.Context(), storage.PluginInstallTransaction{
		Package: pkgRow, Artifacts: artifacts, Installed: installed, Operation: operation,
		Audit: storage.AuditEventRow{
			ID: "audit-install-cap-" + spec.pluginID, ActorID: "admin", Action: "plugin.install",
			TargetKind: "plugin", TargetID: spec.pluginID, Result: "success", MetadataJSON: `{}`, CreatedAt: now,
		},
	}); err != nil {
		t.Fatalf("InstallPlugin(%s) error = %v", spec.pluginID, err)
	}
	return installed
}

func seedCapabilityInstance(t *testing.T, store *storage.GormStore, installed *storage.InstalledPluginRow, instanceID string, targets, policyChains []string) {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Second)
	targetJSON, err := json.Marshal(targets)
	if err != nil {
		t.Fatal(err)
	}
	chainsJSON, err := json.Marshal(policyChains)
	if err != nil {
		t.Fatal(err)
	}
	instance := storage.PluginInstanceRow{
		ID:                instanceID,
		PluginID:          installed.PluginID,
		ResourceGroupID:   "default",
		TargetJSON:        string(targetJSON),
		ConfigJSON:        `{}`,
		ConfigVersion:     1,
		SecretHandlesJSON: `[]`,
		PolicyChainsJSON:  string(chainsJSON),
		BindingsJSON:      `[]`,
		DesiredEnabled:    true,
		CurrentState:      "active",
		StatusSummaryJSON: `{}`,
		StateVersion:      0,
		UpdatedAt:         now,
	}
	opID := "op-cfg-cap-" + instanceID
	expectedVersion := installed.StateVersion
	nextInstalled := *installed
	nextInstalled.StateVersion++
	nextInstalled.LastOperationID = opID
	nextInstalled.UpdatedAt = now
	if err := store.ApplyPluginMutation(t.Context(), storage.PluginMutation{
		PluginID:             installed.PluginID,
		ExpectedActive:       installed.ActivePackageDigest,
		ExpectedStateVersion: expectedVersion,
		Installed:            &nextInstalled,
		ReplaceInstance:      &instance,
		Operation: storage.PluginOperationRow{
			ID: opID, PluginID: installed.PluginID, InstanceID: instanceID, ResourceGroupID: "default",
			Kind: "configure", Status: "succeeded", ActorID: "admin", AgentResultsJSON: `{}`, CreatedAt: now, CompletedAt: &now,
		},
		Audit: storage.AuditEventRow{
			ID: "audit-cfg-cap-" + instanceID, ActorID: "admin", Action: "plugin.configure",
			TargetKind: "plugin", TargetID: installed.PluginID, Result: "success", MetadataJSON: `{}`, CreatedAt: now,
		},
	}); err != nil {
		t.Fatalf("ApplyPluginMutation(%s) error = %v", instanceID, err)
	}
	*installed = nextInstalled
}

func seedCapabilityOfficialCatalog(t *testing.T, root string, store *storage.GormStore, entries []plugins.MarketEntry) {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Second)
	source := marketplace.OfficialSource()
	source.UpdatedAt = now
	if err := store.SaveMarketplaceSource(t.Context(), source); err != nil {
		t.Fatal(err)
	}
	snapshot := marketplace.Snapshot{
		ID:             "snap-official-cap",
		SourceID:       source.ID,
		Commit:         strings.Repeat("a", 40),
		SourceRevision: 1,
		RefKind:        source.RefKind,
		RefName:        source.RefName,
		Path:           filepath.Join(root, "marketplace", "snapshots", source.ID, "snap-official-cap"),
		ValidatedAt:    now,
		Entries:        entries,
	}
	if err := store.PromoteSnapshot(t.Context(), source, snapshot); err != nil {
		t.Fatal(err)
	}
}

type stubCapabilityMarketplaceAPI struct{}

func (stubCapabilityMarketplaceAPI) ListSources(context.Context) ([]marketplace.Source, error) {
	return nil, nil
}
func (stubCapabilityMarketplaceAPI) Source(context.Context, string) (marketplace.Source, error) {
	return marketplace.Source{}, service.ErrMarketplaceSourceNotFound
}
func (stubCapabilityMarketplaceAPI) CurrentCatalog(context.Context, string) (service.MarketplaceCatalog, error) {
	return service.MarketplaceCatalog{}, service.ErrMarketplaceSourceNotFound
}
func (stubCapabilityMarketplaceAPI) AddCustomSource(context.Context, string, string, string, string, string, time.Duration, marketplace.SourceSigner) (marketplace.Source, error) {
	return marketplace.Source{}, nil
}
func (stubCapabilityMarketplaceAPI) AddGitRepositorySource(context.Context, string, string, string, string, string, string, string, time.Duration, marketplace.SourceSigner) (marketplace.Source, error) {
	return marketplace.Source{}, nil
}
func (stubCapabilityMarketplaceAPI) UpdateGitRepositorySource(context.Context, marketplace.Source, uint64) (marketplace.Source, error) {
	return marketplace.Source{}, nil
}
func (stubCapabilityMarketplaceAPI) DeleteSource(context.Context, string) error { return nil }
func (stubCapabilityMarketplaceAPI) Refresh(context.Context, string) (marketplace.Snapshot, error) {
	return marketplace.Snapshot{}, nil
}
func (stubCapabilityMarketplaceAPI) ResolvePackage(context.Context, string, string, string, string) (service.PluginPackageCandidate, error) {
	return service.PluginPackageCandidate{}, nil
}
func (stubCapabilityMarketplaceAPI) AuditSourceFailure(context.Context, string, string, string) error {
	return nil
}

func TestHandlePluginCapabilitiesStatusMarketplaceUnavailableAndFallback(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	store, err := storage.NewSQLiteStore(root, "local")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	cfg := config.Default()
	cfg.DataDir = root
	cfg.PanelToken = "test-panel-token"
	cfg.EnableLocalAgent = false
	cfg.DDNS.Token = "cf-env-fallback-secret"

	cacheRoot := filepath.Join(root, "plugins", "packages")
	t.Cleanup(func() { _ = marketplace.DiscardVerifiedCacheRoot(cacheRoot) })

	// Seed an official source with no snapshot and a refresh error to simulate offline marketplace.
	offlineSource := marketplace.OfficialSource()
	offlineSource.LastError = "dial tcp: lookup github.com: no such host"
	offlineSource.UpdatedAt = time.Now().UTC()
	if err := store.SaveMarketplaceSource(t.Context(), offlineSource); err != nil {
		t.Fatal(err)
	}

	router, err := NewRouter(Dependencies{
		Config:             cfg,
		PluginService:      service.NewPluginService(store, cacheRoot),
		MarketplaceService: stubCapabilityMarketplaceAPI{},
	})
	if err != nil {
		t.Fatalf("NewRouter error = %v", err)
	}
	if closer, ok := router.(interface{ Close() error }); ok {
		t.Cleanup(func() { _ = closer.Close() })
	}

	for _, endpoint := range []string{"/api/plugins/capabilities/status", "/panel-api/plugins/capabilities/status"} {
		req := httptest.NewRequest(http.MethodGet, endpoint, nil)
		req.Header.Set("X-Panel-Token", cfg.PanelToken)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d body = %s", endpoint, rec.Code, rec.Body.String())
		}
		var payload service.PluginCapabilityStatusResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("decode %s: %v", endpoint, err)
		}
		if payload.MarketplaceAvailable {
			t.Fatalf("expected marketplace_available=false when official snapshot is missing")
		}
		if len(payload.Capabilities) != 4 {
			t.Fatalf("capabilities len = %d, want 4", len(payload.Capabilities))
		}
		gotIDs := make([]string, 0, len(payload.Capabilities))
		for _, capItem := range payload.Capabilities {
			gotIDs = append(gotIDs, capItem.PluginID)
			if capItem.State != service.PluginCapabilityStateMarketplaceUnavailable {
				t.Fatalf("%s state = %q, want %q", capItem.PluginID, capItem.State, service.PluginCapabilityStateMarketplaceUnavailable)
			}
			if capItem.MarketplaceInstallable || capItem.InstallCandidate != nil {
				t.Fatalf("%s should not be installable when marketplace is unavailable", capItem.PluginID)
			}
			if capItem.MarketplaceError == "" {
				t.Fatalf("%s expected marketplace_error to surface official source failure", capItem.PluginID)
			}
			if capItem.DetailRoute != "/plugins/"+capItem.PluginID {
				t.Fatalf("%s detail_route = %q", capItem.PluginID, capItem.DetailRoute)
			}
			if capItem.MarketplaceRoute != "/plugins/marketplace/"+capItem.PluginID {
				t.Fatalf("%s marketplace_route = %q", capItem.PluginID, capItem.MarketplaceRoute)
			}
			if capItem.PluginID == "cloudflare-dns" {
				if capItem.DisplayName != "多 DNS 凭证中心" {
					t.Fatalf("cloudflare-dns display_name = %q, want 多 DNS 凭证中心", capItem.DisplayName)
				}
				if !capItem.FallbackConfigured {
					t.Fatalf("cloudflare-dns expected fallback_configured=true when DDNS.Token is set")
				}
			}
		}
		if !slices.Equal(gotIDs, []string{"waf", "ip-policy", "rate-limit", "cloudflare-dns"}) {
			t.Fatalf("default order = %v", gotIDs)
		}
		if strings.Contains(rec.Body.String(), "cf-env-fallback-secret") {
			t.Fatalf("response must never leak DDNS token")
		}
	}
}

func TestHandlePluginCapabilitiesStatusStatesPoliciesAndFiltering(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	store, err := storage.NewSQLiteStore(root, "local")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	if err := store.SaveAgent(t.Context(), storage.AgentRow{ID: "edge-a", Name: "Edge A"}); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveAgent(t.Context(), storage.AgentRow{ID: "edge-b", Name: "Edge B"}); err != nil {
		t.Fatal(err)
	}

	cacheRoot := filepath.Join(root, "plugins", "packages")
	t.Cleanup(func() { _ = marketplace.DiscardVerifiedCacheRoot(cacheRoot) })

	// 1. Official marketplace has all 4 plugins.
	seedCapabilityOfficialCatalog(t, root, store, []plugins.MarketEntry{
		{ID: "waf", Name: "Web 防火墙", Version: "0.1.6", PackageSHA256: strings.Repeat("1", 64), SignatureKeyID: plugins.OfficialSignatureKeyID, Provenance: "official"},
		{ID: "ip-policy", Name: "IP 策略", Version: "0.2.5", PackageSHA256: strings.Repeat("2", 64), SignatureKeyID: plugins.OfficialSignatureKeyID, Provenance: "official"},
		{ID: "rate-limit", Name: "速率限制", Version: "0.1.1", PackageSHA256: strings.Repeat("3", 64), SignatureKeyID: plugins.OfficialSignatureKeyID, Provenance: "official"},
		{ID: "cloudflare-dns", Name: "多 DNS 凭证中心", Version: "0.1.23", PackageSHA256: strings.Repeat("4", 64), SignatureKeyID: plugins.OfficialSignatureKeyID, Provenance: "official"},
	})

	// 2. waf -> NOT installed (should be not_installed + install_candidate).
	// 3. ip-policy -> installed_disabled.
	_ = seedCapabilityPlugin(t, cacheRoot, store, capabilityPluginSeed{
		pluginID:         "ip-policy",
		name:             "IP 策略",
		version:          "0.2.5",
		desiredLifecycle: "disabled",
		currentLifecycle: "disabled",
		extensionPoints:  []string{"ui.route", "http.request", "l4.accept"},
		uiRouteID:        "ip-policy",
	})

	// 4. rate-limit -> enabled wasm-policy with instance bound to edge-a & policy chain "edge-rate".
	rateLimit := seedCapabilityPlugin(t, cacheRoot, store, capabilityPluginSeed{
		pluginID:         "rate-limit",
		name:             "速率限制",
		version:          "0.1.1",
		desiredLifecycle: "enabled",
		currentLifecycle: "active",
		extensionPoints:  []string{"http.request", "l4.accept"},
		wasmPolicy:       true,
	})
	seedCapabilityInstance(t, store, &rateLimit, "rl-edge-a", []string{"edge-a"}, []string{"edge-rate"})

	// 5. cloudflare-dns -> enabled with legacy manifest name "Cloudflare DNS" (must still brand as 多 DNS 凭证中心!).
	multiDNS := seedCapabilityPlugin(t, cacheRoot, store, capabilityPluginSeed{
		pluginID:         "cloudflare-dns",
		name:             "Cloudflare DNS",
		version:          "0.1.23",
		desiredLifecycle: "enabled",
		currentLifecycle: "active",
		extensionPoints:  []string{"dns.provider", "ui.route"},
		uiRouteID:        "cloudflare-dns",
	})
	seedCapabilityInstance(t, store, &multiDNS, "dns-center", []string{}, []string{})

	deps := Dependencies{
		Config:        config.Default(),
		PluginService: service.NewPluginService(store, cacheRoot),
	}
	adminActor := authz.Actor{ID: "admin", Permissions: []string{authz.PermissionSystemAdmin}, Bootstrap: true}

	callStatus := func(rawURL string) (int, service.PluginCapabilityStatusResponse, string) {
		req := httptest.NewRequest(http.MethodGet, rawURL, nil)
		req = req.WithContext(context.WithValue(req.Context(), actorContextKey{}, adminActor))
		rec := httptest.NewRecorder()
		deps.handlePluginCapabilitiesStatus(rec, req)
		var resp service.PluginCapabilityStatusResponse
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		return rec.Code, resp, rec.Body.String()
	}

	// Full query for edge-a + http.request
	code, resp, body := callStatus("/api/plugins/capabilities/status?agent_id=edge-a&extension_point=http.request")
	if code != http.StatusOK {
		t.Fatalf("status = %d body = %s", code, body)
	}
	if !resp.MarketplaceAvailable {
		t.Fatalf("expected marketplace_available=true")
	}
	byID := make(map[string]service.PluginCapabilityStatus, len(resp.Capabilities))
	for _, item := range resp.Capabilities {
		byID[item.PluginID] = item
	}

	// waf: not_installed + installable
	waf := byID["waf"]
	if waf.State != service.PluginCapabilityStateNotInstalled || !waf.MarketplaceInstallable || waf.InstallCandidate == nil {
		t.Fatalf("waf unexpected state = %+v", waf)
	}
	if waf.InstallCandidate.SourceID != marketplace.OfficialSourceID || waf.InstallCandidate.Version != "0.1.6" {
		t.Fatalf("waf install_candidate = %+v", waf.InstallCandidate)
	}

	// ip-policy: installed_disabled
	ipPolicy := byID["ip-policy"]
	if ipPolicy.State != service.PluginCapabilityStateInstalledDisabled || !ipPolicy.Installed || ipPolicy.Enabled {
		t.Fatalf("ip-policy unexpected state = %+v", ipPolicy)
	}
	if ipPolicy.UIHref != "" {
		t.Fatalf("disabled plugin should not expose live ui_href, got %q", ipPolicy.UIHref)
	}

	// rate-limit: enabled + policy edge-rate visible on edge-a
	rl := byID["rate-limit"]
	if rl.State != service.PluginCapabilityStateEnabled || !rl.Enabled || rl.UIHref != "" {
		t.Fatalf("rate-limit unexpected state = %+v", rl)
	}
	if len(rl.Policies) != 1 || rl.Policies[0].PolicyID != "edge-rate" {
		t.Fatalf("rate-limit policies on edge-a = %+v, want [edge-rate]", rl.Policies)
	}
	if rl.InstanceCount != 1 || len(rl.Instances) != 1 || rl.Instances[0].ID != "rl-edge-a" {
		t.Fatalf("rate-limit instances on edge-a = %+v", rl.Instances)
	}

	// cloudflare-dns: enabled + Multi-DNS branding + ui_href + providers
	dns := byID["cloudflare-dns"]
	if dns.State != service.PluginCapabilityStateEnabled || !dns.Enabled {
		t.Fatalf("cloudflare-dns unexpected state = %+v", dns)
	}
	if dns.DisplayName != "多 DNS 凭证中心" {
		t.Fatalf("cloudflare-dns display_name = %q, want 多 DNS 凭证中心", dns.DisplayName)
	}
	if dns.UIHref != "/panel-api/plugins/cloudflare-dns/" {
		t.Fatalf("cloudflare-dns ui_href = %q", dns.UIHref)
	}
	for _, provider := range []string{"cloudflare", "aliyun", "route53", "digitalocean", "hetzner", "porkbun", "webhook"} {
		if !slices.Contains(dns.Providers, provider) {
			t.Fatalf("cloudflare-dns providers = %v, missing %q", dns.Providers, provider)
		}
	}

	// Agent filtering: edge-b should not see edge-a's rate-limit policy or instance.
	code, edgeBResp, body := callStatus("/api/plugins/capabilities/status?ids=rate-limit&agent_id=edge-b&extension_point=l4.accept")
	if code != http.StatusOK {
		t.Fatalf("edge-b status = %d body = %s", code, body)
	}
	if len(edgeBResp.Capabilities) != 1 || edgeBResp.Capabilities[0].PluginID != "rate-limit" {
		t.Fatalf("edge-b capabilities = %+v", edgeBResp.Capabilities)
	}
	if len(edgeBResp.Capabilities[0].Policies) != 0 || edgeBResp.Capabilities[0].InstanceCount != 0 {
		t.Fatalf("edge-b should have 0 rate-limit policies/instances, got %+v", edgeBResp.Capabilities[0])
	}

	// ?ids filtering preserves requested order.
	code, filteredResp, body := callStatus("/api/plugins/capabilities/status?ids=cloudflare-dns,waf")
	if code != http.StatusOK {
		t.Fatalf("filtered status = %d body = %s", code, body)
	}
	if len(filteredResp.Capabilities) != 2 || filteredResp.Capabilities[0].PluginID != "cloudflare-dns" || filteredResp.Capabilities[1].PluginID != "waf" {
		t.Fatalf("filtered order = %+v", filteredResp.Capabilities)
	}
}

func TestHandlePluginCapabilitiesStatusValidationAndAuthErrors(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	store, err := storage.NewSQLiteStore(root, "local")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	cacheRoot := filepath.Join(root, "plugins", "packages")
	t.Cleanup(func() { _ = marketplace.DiscardVerifiedCacheRoot(cacheRoot) })

	deps := Dependencies{
		Config:        config.Default(),
		PluginService: service.NewPluginService(store, cacheRoot),
	}
	adminActor := authz.Actor{ID: "admin", Permissions: []string{authz.PermissionSystemAdmin}, Bootstrap: true}

	// POST rejected with 405.
	req := httptest.NewRequest(http.MethodPost, "/api/plugins/capabilities/status", nil)
	req = req.WithContext(context.WithValue(req.Context(), actorContextKey{}, adminActor))
	rec := httptest.NewRecorder()
	deps.handlePluginCapabilitiesStatus(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST status = %d, want 405", rec.Code)
	}

	// Missing actor rejected with 401.
	req = httptest.NewRequest(http.MethodGet, "/api/plugins/capabilities/status", nil)
	rec = httptest.NewRecorder()
	deps.handlePluginCapabilitiesStatus(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("missing actor status = %d, want 401", rec.Code)
	}

	// Actor without read/admin permission rejected with 403.
	req = httptest.NewRequest(http.MethodGet, "/api/plugins/capabilities/status", nil)
	req = req.WithContext(context.WithValue(req.Context(), actorContextKey{}, authz.Actor{ID: "nobody"}))
	rec = httptest.NewRecorder()
	deps.handlePluginCapabilitiesStatus(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("forbidden actor status = %d, want 403", rec.Code)
	}

	// Unknown plugin ID rejected with 400.
	req = httptest.NewRequest(http.MethodGet, "/api/plugins/capabilities/status?ids=unknown-plugin", nil)
	req = req.WithContext(context.WithValue(req.Context(), actorContextKey{}, adminActor))
	rec = httptest.NewRecorder()
	deps.handlePluginCapabilitiesStatus(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown id status = %d, want 400", rec.Code)
	}

	// Invalid extension_point rejected with 400.
	req = httptest.NewRequest(http.MethodGet, "/api/plugins/capabilities/status?extension_point=invalid.ext", nil)
	req = req.WithContext(context.WithValue(req.Context(), actorContextKey{}, adminActor))
	rec = httptest.NewRecorder()
	deps.handlePluginCapabilitiesStatus(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid extension_point status = %d, want 400", rec.Code)
	}
}

func TestHandlePluginCapabilitiesStatusExtensionPointAndRBAC(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	store, err := storage.NewSQLiteStore(root, "local")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	manager := authz.NewManager(store, authz.Options{})
	if err := manager.EnsureDefaults(t.Context()); err != nil {
		t.Fatal(err)
	}
	groupA, err := manager.CreateResourceGroup(t.Context(), "cap-group-a", "")
	if err != nil {
		t.Fatal(err)
	}
	groupB, err := manager.CreateResourceGroup(t.Context(), "cap-group-b", "")
	if err != nil {
		t.Fatal(err)
	}

	if err := store.SaveAgent(t.Context(), storage.AgentRow{ID: "edge-a", Name: "Edge A"}); err != nil {
		t.Fatal(err)
	}

	cacheRoot := filepath.Join(root, "plugins", "packages")
	t.Cleanup(func() { _ = marketplace.DiscardVerifiedCacheRoot(cacheRoot) })

	// Seed HTTP-only waf policy (wasm-policy with policy_kind: waf and extension_points: [http.request]).
	waf := seedCapabilityPlugin(t, cacheRoot, store, capabilityPluginSeed{
		pluginID:         "waf",
		name:             "Web 防火墙",
		version:          "0.1.6",
		desiredLifecycle: "enabled",
		currentLifecycle: "active",
		extensionPoints:  []string{"http.request"},
		wasmPolicy:       true,
		runtimeYAML: `  kind: wasm-policy
  abi: nre:policy/v1
  host_scope: agent
  entry: artifacts/policy.wasm
  policy_kind: waf`,
	})
	seedCapabilityInstanceWithGroup := func(installed *storage.InstalledPluginRow, instanceID, groupID string, targets, chains []string) {
		now := time.Now().UTC().Truncate(time.Second)
		targetJSON, _ := json.Marshal(targets)
		chainsJSON, _ := json.Marshal(chains)
		inst := storage.PluginInstanceRow{
			ID: instanceID, PluginID: installed.PluginID, ResourceGroupID: groupID,
			TargetJSON: string(targetJSON), ConfigJSON: `{}`, ConfigVersion: 1,
			SecretHandlesJSON: `[]`, PolicyChainsJSON: string(chainsJSON), BindingsJSON: `[]`,
			DesiredEnabled: true, CurrentState: "active", StatusSummaryJSON: `{}`, StateVersion: 0, UpdatedAt: now,
		}
		opID := "op-cfg-rbac-" + instanceID
		next := *installed
		next.StateVersion++
		next.LastOperationID = opID
		next.UpdatedAt = now
		if err := store.ApplyPluginMutation(t.Context(), storage.PluginMutation{
			PluginID: installed.PluginID, ExpectedActive: installed.ActivePackageDigest, ExpectedStateVersion: installed.StateVersion,
			Installed: &next, ReplaceInstance: &inst,
			Operation: storage.PluginOperationRow{ID: opID, PluginID: installed.PluginID, InstanceID: instanceID, ResourceGroupID: groupID, Kind: "configure", Status: "succeeded", ActorID: "admin", AgentResultsJSON: `{}`, CreatedAt: now, CompletedAt: &now},
			Audit:     storage.AuditEventRow{ID: "audit-rbac-" + instanceID, ActorID: "admin", Action: "plugin.configure", TargetKind: "plugin", TargetID: installed.PluginID, Result: "success", MetadataJSON: `{}`, CreatedAt: now},
		}); err != nil {
			t.Fatalf("ApplyPluginMutation(%s) error = %v", instanceID, err)
		}
		*installed = next
	}
	seedCapabilityInstanceWithGroup(&waf, "waf-a", groupA.ID, []string{"edge-a"}, []string{"waf-http-only"})
	seedCapabilityInstanceWithGroup(&waf, "waf-b", groupB.ID, []string{"edge-a"}, []string{"waf-other"})

	deps := Dependencies{
		Config:        config.Default(),
		PluginService: service.NewPluginService(store, cacheRoot),
	}
	viewer := authz.Actor{
		ID:                    "viewer-a",
		Permissions:           []string{authz.PermissionResourceRead},
		VisibleResourceGroups: []string{groupA.ID},
	}

	// HTTP extension point includes waf policies, and RBAC restricts instances to groupA.
	req := httptest.NewRequest(http.MethodGet, "/api/plugins/capabilities/status?ids=waf&agent_id=edge-a&extension_point=http.request", nil)
	req = req.WithContext(context.WithValue(req.Context(), actorContextKey{}, viewer))
	rec := httptest.NewRecorder()
	deps.handlePluginCapabilitiesStatus(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("http extension status = %d body = %s", rec.Code, rec.Body.String())
	}
	var httpResp service.PluginCapabilityStatusResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &httpResp); err != nil {
		t.Fatal(err)
	}
	if len(httpResp.Capabilities) != 1 || httpResp.Capabilities[0].InstanceCount != 1 || httpResp.Capabilities[0].Instances[0].ID != "waf-a" {
		t.Fatalf("expected RBAC-scoped single instance waf-a, got %+v", httpResp.Capabilities)
	}
	if len(httpResp.Capabilities[0].Policies) != 1 || httpResp.Capabilities[0].Policies[0].PolicyID != "waf-http-only" {
		t.Fatalf("expected RBAC-scoped HTTP waf policy [waf-http-only], got %+v", httpResp.Capabilities[0].Policies)
	}

	// L4 extension point excludes HTTP-only WAF policies.
	req = httptest.NewRequest(http.MethodGet, "/api/plugins/capabilities/status?ids=waf&agent_id=edge-a&extension_point=l4.accept", nil)
	req = req.WithContext(context.WithValue(req.Context(), actorContextKey{}, viewer))
	rec = httptest.NewRecorder()
	deps.handlePluginCapabilitiesStatus(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("l4 extension status = %d body = %s", rec.Code, rec.Body.String())
	}
	var l4Resp service.PluginCapabilityStatusResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &l4Resp); err != nil {
		t.Fatal(err)
	}
	if len(l4Resp.Capabilities[0].Policies) != 0 {
		t.Fatalf("expected 0 waf policies for l4.accept, got %+v", l4Resp.Capabilities[0].Policies)
	}
}

func TestHandlePluginCapabilitiesStatusRejectsCustomSourceFallback(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	store, err := storage.NewSQLiteStore(root, "local")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	cacheRoot := filepath.Join(root, "plugins", "packages")
	t.Cleanup(func() { _ = marketplace.DiscardVerifiedCacheRoot(cacheRoot) })

	// Only a custom untrusted marketplace source is present — no official source.
	seedProjectionMarketplaceUpdate(t, root, store, "untrusted-custom", "waf", "9.9.9", strings.Repeat("e", 64))

	deps := Dependencies{
		Config:        config.Default(),
		PluginService: service.NewPluginService(store, cacheRoot),
	}
	adminActor := authz.Actor{ID: "admin", Permissions: []string{authz.PermissionSystemAdmin}, Bootstrap: true}

	req := httptest.NewRequest(http.MethodGet, "/api/plugins/capabilities/status?ids=waf", nil)
	req = req.WithContext(context.WithValue(req.Context(), actorContextKey{}, adminActor))
	rec := httptest.NewRecorder()
	deps.handlePluginCapabilitiesStatus(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
	var resp service.PluginCapabilityStatusResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.MarketplaceAvailable {
		t.Fatalf("expected marketplace_available=false when only custom source exists")
	}
	if len(resp.Capabilities) != 1 {
		t.Fatalf("capabilities len = %d, want 1", len(resp.Capabilities))
	}
	waf := resp.Capabilities[0]
	if waf.State != service.PluginCapabilityStateMarketplaceUnavailable {
		t.Fatalf("waf state = %q, want %q", waf.State, service.PluginCapabilityStateMarketplaceUnavailable)
	}
	if waf.MarketplaceInstallable || waf.InstallCandidate != nil {
		t.Fatalf("custom source candidate must never be offered as official one-click install: %+v", waf)
	}
}

func TestHandlePluginCapabilitiesStatusDegradedAndApplyingStates(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	store, err := storage.NewSQLiteStore(root, "local")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	if err := store.SaveAgent(t.Context(), storage.AgentRow{ID: "edge-a", Name: "Edge A"}); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveAgent(t.Context(), storage.AgentRow{ID: "edge-b", Name: "Edge B"}); err != nil {
		t.Fatal(err)
	}

	cacheRoot := filepath.Join(root, "plugins", "packages")
	t.Cleanup(func() { _ = marketplace.DiscardVerifiedCacheRoot(cacheRoot) })

	// 1. cloudflare-dns with CurrentLifecycle="degraded" must report degraded, enabled=false, empty ui_href.
	_ = seedCapabilityPlugin(t, cacheRoot, store, capabilityPluginSeed{
		pluginID:         "cloudflare-dns",
		name:             "多 DNS 凭证中心",
		version:          "0.1.23",
		desiredLifecycle: "enabled",
		currentLifecycle: "degraded",
		extensionPoints:  []string{"dns.provider", "ui.route"},
		uiRouteID:        "cloudflare-dns",
	})

	// 2. ip-policy with CurrentLifecycle="applying" must report applying, enabled=false, empty ui_href.
	_ = seedCapabilityPlugin(t, cacheRoot, store, capabilityPluginSeed{
		pluginID:         "ip-policy",
		name:             "IP 策略",
		version:          "0.2.5",
		desiredLifecycle: "enabled",
		currentLifecycle: "applying",
		extensionPoints:  []string{"ui.route", "http.request", "l4.accept"},
		uiRouteID:        "ip-policy",
	})

	// 3. rate-limit enabled globally, failed instance on edge-a, active instance on edge-b.
	rateLimit := seedCapabilityPlugin(t, cacheRoot, store, capabilityPluginSeed{
		pluginID:         "rate-limit",
		name:             "速率限制",
		version:          "0.1.1",
		desiredLifecycle: "enabled",
		currentLifecycle: "active",
		extensionPoints:  []string{"http.request", "l4.accept"},
		wasmPolicy:       true,
	})
	seedInstanceWithState := func(installed *storage.InstalledPluginRow, instanceID, currentState string, targets, chains []string) {
		now := time.Now().UTC().Truncate(time.Second)
		targetJSON, _ := json.Marshal(targets)
		chainsJSON, _ := json.Marshal(chains)
		inst := storage.PluginInstanceRow{
			ID: instanceID, PluginID: installed.PluginID, ResourceGroupID: "default",
			TargetJSON: string(targetJSON), ConfigJSON: `{}`, ConfigVersion: 1,
			SecretHandlesJSON: `[]`, PolicyChainsJSON: string(chainsJSON), BindingsJSON: `[]`,
			DesiredEnabled: true, CurrentState: currentState, StatusSummaryJSON: `{}`, StateVersion: 0, UpdatedAt: now,
		}
		opID := "op-state-" + instanceID
		next := *installed
		next.StateVersion++
		next.LastOperationID = opID
		next.UpdatedAt = now
		if err := store.ApplyPluginMutation(t.Context(), storage.PluginMutation{
			PluginID: installed.PluginID, ExpectedActive: installed.ActivePackageDigest, ExpectedStateVersion: installed.StateVersion,
			Installed: &next, ReplaceInstance: &inst,
			Operation: storage.PluginOperationRow{ID: opID, PluginID: installed.PluginID, InstanceID: instanceID, ResourceGroupID: "default", Kind: "configure", Status: "succeeded", ActorID: "admin", AgentResultsJSON: `{}`, CreatedAt: now, CompletedAt: &now},
			Audit:     storage.AuditEventRow{ID: "audit-state-" + instanceID, ActorID: "admin", Action: "plugin.configure", TargetKind: "plugin", TargetID: installed.PluginID, Result: "success", MetadataJSON: `{}`, CreatedAt: now},
		}); err != nil {
			t.Fatalf("ApplyPluginMutation(%s) error = %v", instanceID, err)
		}
		*installed = next
	}
	seedInstanceWithState(&rateLimit, "rl-failed-a", "failed", []string{"edge-a"}, []string{"rl-chain-a"})
	seedInstanceWithState(&rateLimit, "rl-active-b", "active", []string{"edge-b"}, []string{"rl-chain-b"})

	deps := Dependencies{
		Config:        config.Default(),
		PluginService: service.NewPluginService(store, cacheRoot),
	}
	adminActor := authz.Actor{ID: "admin", Permissions: []string{authz.PermissionSystemAdmin}, Bootstrap: true}

	callStatus := func(rawURL string) service.PluginCapabilityStatusResponse {
		req := httptest.NewRequest(http.MethodGet, rawURL, nil)
		req = req.WithContext(context.WithValue(req.Context(), actorContextKey{}, adminActor))
		rec := httptest.NewRecorder()
		deps.handlePluginCapabilitiesStatus(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d body = %s", rawURL, rec.Code, rec.Body.String())
		}
		var resp service.PluginCapabilityStatusResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		return resp
	}

	edgeA := callStatus("/api/plugins/capabilities/status?ids=cloudflare-dns,ip-policy,rate-limit&agent_id=edge-a")
	byID := make(map[string]service.PluginCapabilityStatus, len(edgeA.Capabilities))
	for _, item := range edgeA.Capabilities {
		byID[item.PluginID] = item
	}

	dns := byID["cloudflare-dns"]
	if dns.State != service.PluginCapabilityStateDegraded || dns.Enabled || dns.UIHref != "" || dns.StatusMessage == "" {
		t.Fatalf("cloudflare-dns degraded projection = %+v", dns)
	}
	ipPol := byID["ip-policy"]
	if ipPol.State != service.PluginCapabilityStateApplying || ipPol.Enabled || ipPol.UIHref != "" || ipPol.StatusMessage == "" {
		t.Fatalf("ip-policy applying projection = %+v", ipPol)
	}
	rlA := byID["rate-limit"]
	if rlA.State != service.PluginCapabilityStateDegraded || rlA.Enabled || len(rlA.Policies) != 0 || rlA.StatusMessage == "" {
		t.Fatalf("rate-limit degraded on edge-a projection = %+v", rlA)
	}

	// Same rate-limit plugin is healthy on edge-b.
	edgeB := callStatus("/api/plugins/capabilities/status?ids=rate-limit&agent_id=edge-b")
	if len(edgeB.Capabilities) != 1 || edgeB.Capabilities[0].State != service.PluginCapabilityStateEnabled || !edgeB.Capabilities[0].Enabled || len(edgeB.Capabilities[0].Policies) != 1 {
		t.Fatalf("rate-limit healthy on edge-b projection = %+v", edgeB.Capabilities)
	}
}
