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
	"strings"
	"testing"
	"time"

	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/marketplace"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/plugins"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func TestPluginPublishedEntryProjectsMatchedInstanceIdentity(t *testing.T) {
	t.Parallel()
	entry := pluginPublishedEntryFromRule(" instance-a ", service.HTTPRule{
		ID: 7, AgentID: "edge-a", FrontendURL: "https://example.test", Enabled: true,
	}, true)
	encoded, err := json.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	if entry.InstanceID != "instance-a" || !strings.Contains(string(encoded), `"instance_id":"instance-a"`) {
		t.Fatalf("published entry wire = %s", encoded)
	}
}

func seedProjectionPlugin(t *testing.T, cacheRoot string, store *storage.GormStore, pluginID, name, version, sourceID string, httpBackend bool) storage.InstalledPluginRow {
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
	binName := "plugin"
	if runtime.GOOS == "windows" {
		binName += ".exe"
	}
	artifactPath := "artifacts/" + runtime.GOOS + "-" + runtime.GOARCH + "/" + binName
	artifactBytes := readProjectionTestELFArtifact(t)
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
	extBlock := "extension_points: [http.request]\n"
	if httpBackend {
		extBlock = "extension_points: [http.backend-provider, ui.route]\nhttp_backend_providers:\n  - {id: web, display_name: Web}\n"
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
  kind: rpc-service
  abi: nre:rpc/v1
  host_scope: agent
  entry: plugin
artifacts:
  - path: %s
    sha256: %s
    size: %d
    mode: executable
    goos: %s
    goarch: %s
%spermissions: [http.outbound]
config_schema: config.schema.json
resource_budget:
  timeout_ms: 2000
  memory_bytes: 1048576
  concurrency: 8
  input_bytes: 65536
  output_bytes: 4096
  cpu_millis: 100
  restarts: 1
failure_policy:
  on_error: fail-open
  on_budget: fail-open
  restart: on-failure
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
`, pluginID, version, name, name+" description", artifactPath, hex.EncodeToString(sum[:]), len(artifactBytes), runtime.GOOS, runtime.GOARCH, extBlock)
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
	validated, err := validator.ValidatePackage(pkgDir, plugins.PackageExpectation{ID: pluginID, Version: version, SignatureKeyID: "signer-1"})
	if err != nil {
		t.Fatalf("ValidatePackage(%s) error = %v", pluginID, err)
	}
	trust := marketplace.SignatureTrust{
		SourceID: sourceID, SourceKind: marketplace.SourceKindCustom,
		KeyID: "signer-1", PublicKey: pubB64, Fingerprint: fp,
	}
	cachePath, err := marketplace.ImportVerifiedPackage(cacheRoot, validated, validator, trust)
	if err != nil {
		t.Fatalf("ImportVerifiedPackage(%s) error = %v", pluginID, err)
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
		Digest: validated.Digest, PluginID: pluginID, Version: version, SourceID: sourceID, SourceKind: marketplace.SourceKindCustom,
		SignatureKeyID: "signer-1", SignaturePublicKey: pubB64, SignatureFingerprint: fp,
		CachePath: cachePath, ManifestJSON: string(manifestJSON),
		ConfigSchemaJSON: string(schemaJSON), VerifiedAt: now,
	}
	pkgRow.Identity = storage.PluginPackageIdentity(validated.Digest, sourceID, fp)
	pkgRow, artifacts, err := storage.ProjectPluginPackage(pkgRow, validated.Manifest)
	if err != nil {
		t.Fatal(err)
	}
	opID := "op-install-" + pluginID
	operation := storage.PluginOperationRow{
		ID: opID, PluginID: pluginID, Kind: "install", Status: "succeeded",
		TargetPackageDigest: validated.Digest, TargetPackageIdentity: pkgRow.Identity,
		TargetSignatureKeyID: "signer-1", TargetSignaturePublicKey: pubB64, TargetSignatureFingerprint: fp,
		ActorID: "admin", AgentResultsJSON: `{}`, SourceID: sourceID, SourceKind: marketplace.SourceKindCustom,
		CreatedAt: now, CompletedAt: &now,
	}
	if err := storage.BindPluginOperationPackage(&operation, pkgRow); err != nil {
		t.Fatal(err)
	}
	installed := storage.InstalledPluginRow{
		PluginID: pluginID, ActivePackageDigest: validated.Digest, ActivePackageIdentity: pkgRow.Identity,
		RuntimeKind: validated.Manifest.Runtime.Kind, RuntimeABI: validated.Manifest.Runtime.ABI, HostScope: validated.Manifest.Runtime.HostScope,
		ActiveSourceID: sourceID, ActiveSourceKind: marketplace.SourceKindCustom,
		ActiveSignatureKeyID: "signer-1", ActiveSignaturePublicKey: pubB64, ActiveSignatureFingerprint: fp,
		DesiredLifecycle: "enabled", CurrentLifecycle: "enabled", CleanupPolicyJSON: string(cleanupJSON),
		LastOperationID: opID, StateVersion: 1, InstalledAt: now, UpdatedAt: now,
	}
	if err := store.InstallPlugin(t.Context(), storage.PluginInstallTransaction{
		Package: pkgRow, Artifacts: artifacts, Installed: installed, Operation: operation,
		Audit: storage.AuditEventRow{
			ID: "audit-install-" + pluginID, ActorID: "admin", Action: "plugin.install",
			TargetKind: "plugin", TargetID: pluginID, Result: "success", MetadataJSON: `{}`, CreatedAt: now,
		},
	}); err != nil {
		t.Fatalf("InstallPlugin(%s) error = %v", pluginID, err)
	}
	return installed
}

func seedProjectionInstance(t *testing.T, store *storage.GormStore, installed *storage.InstalledPluginRow, instanceID, groupID string, targets []string) {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Second)
	targetJSON, err := json.Marshal(targets)
	if err != nil {
		t.Fatal(err)
	}
	instance := storage.PluginInstanceRow{
		ID:                instanceID,
		PluginID:          installed.PluginID,
		ResourceGroupID:   groupID,
		TargetJSON:        string(targetJSON),
		ConfigJSON:        `{}`,
		SecretHandlesJSON: `[]`,
		PolicyChainsJSON:  `[]`,
		BindingsJSON:      `[]`,
		DesiredEnabled:    true,
		CurrentState:      "active",
		StatusSummaryJSON: `{}`,
		StateVersion:      0,
		UpdatedAt:         now,
	}
	opID := "op-cfg-" + instanceID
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
			ID: opID, PluginID: installed.PluginID, InstanceID: instanceID, ResourceGroupID: groupID,
			Kind: "configure", Status: "succeeded", ActorID: "admin", AgentResultsJSON: `{}`, CreatedAt: now, CompletedAt: &now,
		},
		CompleteOperation: false,
		Audit: storage.AuditEventRow{
			ID: "audit-cfg-" + instanceID, ActorID: "admin", Action: "plugin.configure",
			TargetKind: "plugin", TargetID: installed.PluginID, Result: "success", MetadataJSON: `{}`, CreatedAt: now,
		},
	}); err != nil {
		t.Fatalf("ApplyPluginMutation(%s) error = %v", instanceID, err)
	}
	*installed = nextInstalled
}

func seedProjectionMarketplaceUpdate(t *testing.T, root string, store *storage.GormStore, sourceID, pluginID, version, digest string) {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Second)
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pubB64 := base64.StdEncoding.EncodeToString(pub)
	fp, err := marketplace.SourceSignerFingerprint(pubB64)
	if err != nil {
		t.Fatal(err)
	}
	source := marketplace.Source{
		ID: sourceID, Kind: marketplace.SourceKindCustom, Purpose: marketplace.SourcePurposeMarket,
		Name: "Custom Market", URL: "https://example.test/market.git",
		RefKind: marketplace.GitRefKindBranch, RefName: "main",
		SignerKeyID: "key-1", SignerSecretRef: "sec-1", SignerPublicKey: pubB64, SignerFingerprint: fp,
		RiskLabel:      marketplace.UntrustedRiskLabel,
		ConfigRevision: 1, UpdatedAt: now,
	}
	if err := store.SaveMarketplaceSource(t.Context(), source); err != nil {
		t.Fatal(err)
	}
	snapshot := marketplace.Snapshot{
		ID: "snap-" + sourceID, SourceID: sourceID, Commit: strings.Repeat("1", 40),
		SourceRevision: 1, RefKind: source.RefKind, RefName: source.RefName,
		Path: filepath.Join(root, "marketplace", "snapshots", sourceID, "snap-"+sourceID), ValidatedAt: now,
		Entries: []plugins.MarketEntry{{
			ID: pluginID, Version: version, PackageSHA256: digest, SignatureKeyID: "key-1", Provenance: "custom",
		}},
	}
	if err := store.PromoteSnapshot(t.Context(), source, snapshot); err != nil {
		t.Fatal(err)
	}
}

func pluginBackendJSON(t *testing.T, instanceID string) string {
	t.Helper()
	encoded, err := json.Marshal([]service.HTTPRuleBackend{{
		Kind: pluginsdk.HTTPBackendKindPluginProvider,
		PluginProvider: &pluginsdk.HTTPPluginProviderRef{
			InstanceID: instanceID,
			ProviderID: "web",
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	return string(encoded)
}

func TestHandlePluginsProjectsPublishedEntriesAndRBACFiltering(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	store, err := newHTTPTestSQLiteStore(t, root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	manager := authz.NewManager(store, authz.Options{})
	if err := manager.EnsureDefaults(t.Context()); err != nil {
		t.Fatal(err)
	}
	groupA, err := manager.CreateResourceGroup(t.Context(), "group-a", "")
	if err != nil {
		t.Fatal(err)
	}
	groupB, err := manager.CreateResourceGroup(t.Context(), "group-b", "")
	if err != nil {
		t.Fatal(err)
	}
	role, err := manager.CreateRole(t.Context(), "plugin-viewer", "", []string{authz.PermissionResourceRead})
	if err != nil {
		t.Fatal(err)
	}
	user, err := manager.CreateUser(t.Context(), "viewer-a", "", "correct-horse-battery", []string{role.ID})
	if err != nil {
		t.Fatal(err)
	}
	bootstrapAdmin := authz.BootstrapActor()
	if err := manager.GrantResourceGroup(t.Context(), bootstrapAdmin, "user", user.ID, groupA.ID); err != nil {
		t.Fatal(err)
	}

	if err := store.SaveAgent(t.Context(), storage.AgentRow{ID: "edge-a", Name: "Edge A"}); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveAgent(t.Context(), storage.AgentRow{ID: "edge-b", Name: "Edge B"}); err != nil {
		t.Fatal(err)
	}

	cacheRoot := filepath.Join(root, "plugins", "packages")
	t.Cleanup(func() { _ = marketplace.DiscardVerifiedCacheRoot(cacheRoot) })

	webApp := seedProjectionPlugin(t, cacheRoot, store, "web-app", "Web 应用", "1.0.0", "custom-a", true)
	seedProjectionInstance(t, store, &webApp, "inst-a", groupA.ID, []string{"edge-a"})
	seedProjectionInstance(t, store, &webApp, "inst-b", groupB.ID, []string{"edge-b"})

	hiddenApp := seedProjectionPlugin(t, cacheRoot, store, "hidden-app", "隐藏插件", "1.0.0", "custom-a", false)
	seedProjectionInstance(t, store, &hiddenApp, "inst-hidden", groupB.ID, []string{"edge-b"})

	upgradeDigest := strings.Repeat("9", 64)
	seedProjectionMarketplaceUpdate(t, root, store, "custom-a", "web-app", "1.1.0", upgradeDigest)

	// Seed HTTP rules:
	// edge-a:1 -> inst-a, disabled, in group-a
	// edge-a:2 -> inst-a, enabled, in group-a (first accessible URL!)
	// edge-a:3 -> inst-a, enabled, bound to group-b (must be hidden from viewer-a by filterHTTPRules!)
	// edge-b:4 -> inst-b, enabled, bound to group-b
	if err := store.SeedHTTPRuleServices(t.Context(), "edge-a", []storage.HTTPRuleRow{
		{ID: 1, AgentID: "edge-a", FrontendURL: "https://disabled.example.test", BackendsJSON: pluginBackendJSON(t, "inst-a"), Enabled: false, LoadBalancingJSON: `{}`, TagsJSON: `[]`, RelayChainJSON: `[]`, RelayLayersJSON: `[]`, CustomHeadersJSON: `[]`, TrustedProxyRangesJSON: `[]`},
		{ID: 2, AgentID: "edge-a", FrontendURL: "https://a.example.test", BackendsJSON: pluginBackendJSON(t, "inst-a"), Enabled: true, LoadBalancingJSON: `{}`, TagsJSON: `[]`, RelayChainJSON: `[]`, RelayLayersJSON: `[]`, CustomHeadersJSON: `[]`, TrustedProxyRangesJSON: `[]`},
		{ID: 3, AgentID: "edge-a", FrontendURL: "https://secret-b.example.test", BackendsJSON: pluginBackendJSON(t, "inst-a"), Enabled: true, LoadBalancingJSON: `{}`, TagsJSON: `[]`, RelayChainJSON: `[]`, RelayLayersJSON: `[]`, CustomHeadersJSON: `[]`, TrustedProxyRangesJSON: `[]`},
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.SeedHTTPRuleServices(t.Context(), "edge-b", []storage.HTTPRuleRow{
		{ID: 4, AgentID: "edge-b", FrontendURL: "https://b.example.test", BackendsJSON: pluginBackendJSON(t, "inst-b"), Enabled: true, LoadBalancingJSON: `{}`, TagsJSON: `[]`, RelayChainJSON: `[]`, RelayLayersJSON: `[]`, CustomHeadersJSON: `[]`, TrustedProxyRangesJSON: `[]`},
	}); err != nil {
		t.Fatal(err)
	}
	for _, binding := range []struct {
		id, group string
	}{
		{"edge-a:1", groupA.ID},
		{"edge-a:2", groupA.ID},
		{"edge-a:3", groupB.ID},
		{"edge-b:4", groupB.ID},
	} {
		if err := manager.BindResource(t.Context(), bootstrapAdmin, "http_rule", binding.id, binding.group); err != nil {
			t.Fatal(err)
		}
	}

	deps := Dependencies{
		Config:        config.Default(),
		PluginService: service.NewPluginService(store, cacheRoot),
		HTTPEntries:   service.NewServiceHTTPRuleAPI(config.Default(), store),
		AccessManager: manager,
	}

	// 1. Admin GET /panel-api/plugins sees both plugins and all 4 published entries for web-app.
	adminActor := authz.Actor{ID: "admin", Permissions: []string{authz.PermissionSystemAdmin}, Bootstrap: true}
	req := httptest.NewRequest(http.MethodGet, "/panel-api/plugins", nil)
	req = req.WithContext(context.WithValue(req.Context(), actorContextKey{}, adminActor))
	rec := httptest.NewRecorder()
	deps.handlePlugins(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin handlePlugins status = %d body = %s", rec.Code, rec.Body.String())
	}
	var adminResp struct {
		Plugins []service.PluginSummary `json:"plugins"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &adminResp); err != nil {
		t.Fatalf("decode admin response: %v", err)
	}
	if len(adminResp.Plugins) != 2 {
		t.Fatalf("admin plugins len = %d, want 2", len(adminResp.Plugins))
	}
	var adminWeb service.PluginSummary
	for _, item := range adminResp.Plugins {
		if item.PluginID == "web-app" {
			adminWeb = item
		}
	}
	if adminWeb.Summary == nil {
		t.Fatalf("admin web-app summary is nil")
	}
	if adminWeb.Summary.Name != "Web 应用" || !adminWeb.Summary.HasHTTPBackend || adminWeb.Summary.UIRouteID != "web-app" {
		t.Fatalf("admin web-app manifest summary = %+v", adminWeb.Summary)
	}
	if adminWeb.Summary.InstanceCount != 2 || adminWeb.Summary.TargetAgentCount != 2 || adminWeb.Summary.AbnormalAgentCount != 0 {
		t.Fatalf("admin web-app counts = %+v", adminWeb.Summary)
	}
	if adminWeb.Summary.PublishedEntryCount != 4 || adminWeb.Summary.AccessibleEntryCount != 3 || adminWeb.Summary.FirstPublishedURL != "https://a.example.test" {
		t.Fatalf("admin web-app published entries = %+v, want published=4 accessible=3 first=https://a.example.test", adminWeb.Summary)
	}
	if adminWeb.Summary.AvailableUpdate == nil || adminWeb.Summary.AvailableUpdate.Version != "1.1.0" || adminWeb.Summary.AvailableUpdate.Digest != upgradeDigest {
		t.Fatalf("admin web-app available_update = %+v", adminWeb.Summary.AvailableUpdate)
	}

	// 2. Scoped non-admin GET /panel-api/plugins sees only web-app, only group-a instance, and only group-a HTTP rules (edge-a:1, edge-a:2).
	viewerActor := authz.Actor{
		ID:                    user.ID,
		Permissions:           []string{authz.PermissionResourceRead},
		VisibleResourceGroups: []string{groupA.ID},
	}
	viewerReq := httptest.NewRequest(http.MethodGet, "/panel-api/plugins", nil)
	viewerReq = viewerReq.WithContext(context.WithValue(viewerReq.Context(), actorContextKey{}, viewerActor))
	viewerRec := httptest.NewRecorder()
	deps.handlePlugins(viewerRec, viewerReq)
	if viewerRec.Code != http.StatusOK {
		t.Fatalf("viewer handlePlugins status = %d body = %s", viewerRec.Code, viewerRec.Body.String())
	}
	var viewerResp struct {
		Plugins []service.PluginSummary `json:"plugins"`
	}
	if err := json.Unmarshal(viewerRec.Body.Bytes(), &viewerResp); err != nil {
		t.Fatalf("decode viewer response: %v", err)
	}
	if len(viewerResp.Plugins) != 1 || viewerResp.Plugins[0].PluginID != "web-app" {
		t.Fatalf("viewer plugins = %#v, want only web-app", viewerResp.Plugins)
	}
	viewerSummary := viewerResp.Plugins[0].Summary
	if viewerSummary == nil {
		t.Fatalf("viewer summary is nil")
	}
	if viewerSummary.InstanceCount != 1 || viewerSummary.TargetAgentCount != 1 || viewerSummary.PublishedEntryCount != 2 || viewerSummary.AccessibleEntryCount != 1 || viewerSummary.FirstPublishedURL != "https://a.example.test" {
		t.Fatalf("viewer web-app summary = %+v, want instances=1 targets=1 published=2 accessible=1 first=https://a.example.test", viewerSummary)
	}
	if strings.Contains(viewerRec.Body.String(), "secret-b.example.test") || strings.Contains(viewerRec.Body.String(), "b.example.test") || strings.Contains(viewerRec.Body.String(), "hidden-app") {
		t.Fatalf("viewer response leaked unauthorized group data: %s", viewerRec.Body.String())
	}

	for _, tc := range []struct {
		actor authz.Actor
		node  string
		want  string
	}{
		{adminActor, "edge-a", `{"instance_labels":{"inst-a":"Web 应用"}}`},
		{viewerActor, "edge-a", `{"instance_labels":{"inst-a":"Web 应用"}}`},
		{viewerActor, "edge-b", `{"instance_labels":{}}`},
		{adminActor, "edge-b", `{"instance_labels":{"inst-b":"Web 应用","inst-hidden":"隐藏插件"}}`},
	} {
		req := httptest.NewRequest(http.MethodGet, "/panel-api/plugins?view=instance-labels&node_id="+tc.node, nil)
		req = req.WithContext(context.WithValue(req.Context(), actorContextKey{}, tc.actor))
		rec := httptest.NewRecorder()
		deps.handlePlugins(rec, req)
		if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != tc.want {
			t.Fatalf("labels for %s on %s = %d %s", tc.actor.ID, tc.node, rec.Code, rec.Body.String())
		}
	}

	// 3. GET /panel-api/plugins/{id} includes top-level available_update and omits plugin.summary.
	detailMux := http.NewServeMux()
	detailMux.HandleFunc("/panel-api/plugins/{id}", deps.handlePlugin)
	detailReq := httptest.NewRequest(http.MethodGet, "/panel-api/plugins/web-app", nil)
	detailReq = detailReq.WithContext(context.WithValue(detailReq.Context(), actorContextKey{}, adminActor))
	detailRec := httptest.NewRecorder()
	detailMux.ServeHTTP(detailRec, detailReq)
	if detailRec.Code != http.StatusOK {
		t.Fatalf("handlePlugin status = %d body = %s", detailRec.Code, detailRec.Body.String())
	}
	var detailRaw map[string]json.RawMessage
	if err := json.Unmarshal(detailRec.Body.Bytes(), &detailRaw); err != nil {
		t.Fatalf("decode detail raw: %v", err)
	}
	var update service.PluginUpdateSummary
	if err := json.Unmarshal(detailRaw["available_update"], &update); err != nil {
		t.Fatalf("decode available_update: %v (body=%s)", err, detailRec.Body.String())
	}
	if update.Version != "1.1.0" || update.SourceID != "custom-a" || update.SourceKind != marketplace.SourceKindCustom || update.Digest != upgradeDigest {
		t.Fatalf("detail available_update = %+v", update)
	}
	var pluginRaw map[string]json.RawMessage
	if err := json.Unmarshal(detailRaw["plugin"], &pluginRaw); err != nil {
		t.Fatalf("decode detail.plugin: %v", err)
	}
	if _, hasSummary := pluginRaw["summary"]; hasSummary {
		t.Fatalf("GET /plugins/{id} must omit plugin.summary, got %s", detailRaw["plugin"])
	}
}

type listOnlyPluginStub struct {
	stubPluginAPI
	items []service.PluginSummary
}

func (s listOnlyPluginStub) ListForActor(context.Context, authz.Actor) ([]service.PluginSummary, error) {
	return s.items, nil
}

func readProjectionTestELFArtifact(t *testing.T) []byte {
	t.Helper()
	for _, candidate := range []string{"/bin/true", "/usr/bin/true"} {
		if data, err := os.ReadFile(candidate); err == nil && len(data) > 0 {
			return data
		}
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestHandlePluginsFallsBackToListForActorStub(t *testing.T) {
	t.Parallel()
	deps := Dependencies{
		PluginService: listOnlyPluginStub{
			items: []service.PluginSummary{{PluginID: "stub-plugin", ActiveVersion: "1.0.0"}},
		},
	}
	req := httptest.NewRequest(http.MethodGet, "/panel-api/plugins", nil)
	req = req.WithContext(context.WithValue(req.Context(), actorContextKey{}, authz.BootstrapActor()))
	rec := httptest.NewRecorder()
	deps.handlePlugins(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"plugin_id":"stub-plugin"`) {
		t.Fatalf("fallback stub status=%d body=%s", rec.Code, rec.Body.String())
	}
}
