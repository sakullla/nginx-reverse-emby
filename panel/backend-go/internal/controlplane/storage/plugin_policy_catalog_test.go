//go:build !fast && !integration

package storage

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/marketplace"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/plugins"
	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

func TestLoadAgentPluginPoliciesProjectsDualFaceWAFWithoutSelectingNodes(t *testing.T) {
	store, err := newStorageTestSQLiteStore(t, t.TempDir(), "local", true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	ctx := t.Context()
	now := time.Date(2026, 9, 2, 8, 0, 0, 0, time.UTC)
	cacheRoot := filepath.Join(store.dataRoot, "plugins", "packages")

	dual := seedPolicyCatalogPackage(t, store, cacheRoot, policyCatalogSeed{
		pluginID: "official.waf", instanceID: "official.waf-default", digestSeed: "a",
		runtime: plugins.Runtime{
			Kind: pluginsdk.RuntimeRPCService, ABI: pluginsdk.RPCABIV1,
			HostScope: pluginsdk.HostScopeControlPlane, Entry: "plugin", PolicyKind: "waf",
			Policy: &pluginsdk.RuntimePolicy{
				Kind: pluginsdk.RuntimeWASMPolicy, ABI: pluginsdk.PolicyABIV1, HostScope: pluginsdk.HostScopeAgent,
				Entry:          "artifacts/policy.wasm",
				ResourceBudget: plugins.ResourceBudget{TimeoutMS: 2, MemoryBytes: 1048576, Concurrency: 8, InputBytes: 65536, OutputBytes: 4096},
				FailurePolicy:  plugins.FailurePolicy{OnError: "fail-closed", OnBudget: "fail-closed", Restart: "never", CoreFallback: "preserve"},
			},
		},
		extensions:   []string{pluginsdk.ExtensionUIRoute, pluginsdk.ExtensionHTTPRequest},
		targets:      `[]`,
		policyChains: `[]`,
		desired:      "enabled",
		current:      "active",
	}, now)
	seedPolicyCatalogPackage(t, store, cacheRoot, policyCatalogSeed{
		pluginID: "official.ip", instanceID: "official.ip-1", digestSeed: "b",
		runtime: plugins.Runtime{
			Kind: pluginsdk.RuntimeWASMPolicy, ABI: pluginsdk.PolicyABIV1,
			HostScope: pluginsdk.HostScopeAgent, Entry: "artifacts/policy.wasm", PolicyKind: "ip",
		},
		extensions:   []string{"http.request"},
		targets:      `["edge-a"]`,
		policyChains: `[]`,
		desired:      "enabled",
		current:      "active",
	}, now)
	seedPolicyCatalogPackage(t, store, cacheRoot, policyCatalogSeed{
		pluginID: "docker-app", instanceID: "docker-app-default", digestSeed: "c",
		runtime: plugins.Runtime{
			Kind: pluginsdk.RuntimeRPCService, ABI: pluginsdk.RPCABIV1,
			HostScope: pluginsdk.HostScopeControlPlane, HostScopes: []string{pluginsdk.HostScopeAgent}, Entry: "plugin",
		},
		extensions:   []string{pluginsdk.ExtensionUIRoute},
		targets:      `["edge-a"]`,
		policyChains: `["docker-app-default"]`,
		desired:      "enabled",
		current:      "active",
	}, now)
	if _, err := marketplace.NewVerifiedCache(cacheRoot, plugins.NewValidator(plugins.ValidatorOptions{}), nil); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = marketplace.DiscardVerifiedCacheRoot(cacheRoot) })

	policies, err := store.LoadAgentPluginPolicies(ctx, "edge-a")
	if err != nil {
		t.Fatalf("LoadAgentPluginPolicies(edge-a) = %v", err)
	}
	if len(policies) != 1 || policies[0].ID != "official.waf-default" || len(policies[0].Stages) != 1 {
		t.Fatalf("dual-face catalog = %+v", policies)
	}
	stage := policies[0].Stages[0]
	if stage.Kind != "waf" || stage.PluginID != "official.waf" || stage.InstanceID != "official.waf-default" || stage.ABI != pluginsdk.PolicyABIV1 || stage.ResourceBudget.TimeoutMS != 2 {
		t.Fatalf("dual-face stage = %+v", stage)
	}
	if len(stage.ExtensionPoints) != 1 || stage.ExtensionPoints[0] != pluginsdk.ExtensionHTTPRequest {
		t.Fatalf("dual-face policy-face extensions = %v", stage.ExtensionPoints)
	}
	if stage.ArtifactSource.RelativePath != "artifacts/policy.wasm" {
		t.Fatalf("dual-face wasm entry = %+v", stage.ArtifactSource)
	}

	local, err := store.LoadAgentPluginPolicies(ctx, "local")
	if err != nil {
		t.Fatalf("LoadAgentPluginPolicies(local) = %v", err)
	}
	if len(local) != 1 || local[0].ID != dual.instanceID {
		t.Fatalf("local dual-face catalog = %+v", local)
	}
}

type policyCatalogSeed struct {
	pluginID, instanceID, digestSeed string
	runtime                          plugins.Runtime
	extensions                       []string
	targets, policyChains            string
	desired, current                 string
}

func seedPolicyCatalogPackage(t *testing.T, store *GormStore, cacheRoot string, seed policyCatalogSeed, now time.Time) policyCatalogSeed {
	t.Helper()
	digest := strings.Repeat(seed.digestSeed, 64)
	identity := strings.Repeat(strings.ToUpper(seed.digestSeed), 64)
	fingerprint := strings.Repeat("e", 64)
	wasm := []byte("waf-policy-wasm-" + seed.pluginID)
	wasmDigest := sha256.Sum256(wasm)
	rpcDigest := sha256.Sum256([]byte("rpc-" + seed.pluginID))
	artifacts := []plugins.Artifact{{
		Path: "artifacts/policy.wasm", SHA256: encodeCatalogDigest(wasmDigest), Size: int64(len(wasm)), Mode: "wasm",
	}}
	if seed.runtime.Kind == pluginsdk.RuntimeRPCService {
		artifacts = append([]plugins.Artifact{{
			Path: "artifacts/linux-amd64/plugin", SHA256: encodeCatalogDigest(rpcDigest), Size: 12, Mode: "executable", GOOS: "linux", GOARCH: "amd64",
		}}, artifacts...)
	}
	budget := plugins.ResourceBudget{TimeoutMS: 2, MemoryBytes: 1048576, Concurrency: 8, InputBytes: 65536, OutputBytes: 4096}
	failure := plugins.FailurePolicy{OnError: "fail-closed", OnBudget: "fail-closed", Restart: "never", CoreFallback: "preserve"}
	if seed.runtime.Kind == pluginsdk.RuntimeRPCService {
		budget = plugins.ResourceBudget{TimeoutMS: 2000, MemoryBytes: 1048576, Concurrency: 8, InputBytes: 65536, OutputBytes: 4096, CPUMillis: 100, Restarts: 1}
		failure = plugins.FailurePolicy{OnError: "fail-closed", OnBudget: "fail-closed", Restart: "on-failure", CoreFallback: "preserve"}
	}
	manifest := plugins.Manifest{
		SchemaVersion: 1, ID: seed.pluginID, Version: "1.0.0", Name: seed.pluginID,
		Runtime: seed.runtime, Artifacts: artifacts, ExtensionPoints: append([]string(nil), seed.extensions...),
		Permissions:    []plugins.Permission{{Name: "http.inspect"}},
		ResourceBudget: budget, FailurePolicy: failure,
		Signature: plugins.Signature{Algorithm: "ed25519", KeyID: "fixture"},
	}
	manifestJSON, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	row := PluginPackageRow{
		Identity: identity, Digest: digest, PluginID: seed.pluginID, Version: manifest.Version,
		SignatureKeyID: "fixture", SignaturePublicKey: "pub", SignatureFingerprint: fingerprint, SignatureVerdict: "verified",
		SourceID: "fixture", SourceKind: "custom", CachePath: "", ManifestJSON: string(manifestJSON), ConfigSchemaJSON: `{}`, VerifiedAt: now,
	}
	projected, projectedArtifacts, err := ProjectPluginPackage(row, manifest)
	if err != nil {
		t.Fatal(err)
	}
	cachePath, err := marketplace.SignerCachePath(cacheRoot, digest, fingerprint)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(cachePath, "artifacts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cachePath, "artifacts", "policy.wasm"), wasm, 0o600); err != nil {
		t.Fatal(err)
	}
	projected.CachePath = cachePath
	if err := store.db.Create(&projected).Error; err != nil {
		t.Fatal(err)
	}
	for index := range projectedArtifacts {
		if err := store.db.Create(&projectedArtifacts[index]).Error; err != nil {
			t.Fatal(err)
		}
	}
	installed := InstalledPluginRow{
		PluginID: seed.pluginID, ActivePackageDigest: digest, ActivePackageIdentity: identity,
		RuntimeKind: projected.RuntimeKind, RuntimeABI: projected.RuntimeABI, HostScope: projected.HostScope,
		ActiveSourceID: projected.SourceID, ActiveSourceKind: projected.SourceKind,
		ActiveSignatureKeyID: projected.SignatureKeyID, ActiveSignaturePublicKey: projected.SignaturePublicKey,
		ActiveSignatureFingerprint: projected.SignatureFingerprint, DesiredLifecycle: seed.desired, CurrentLifecycle: seed.current,
		CleanupPolicyJSON: `{}`, LastOperationID: "install-" + seed.pluginID, StateVersion: 1, InstalledAt: now, UpdatedAt: now,
	}
	if err := store.db.Create(&installed).Error; err != nil {
		t.Fatal(err)
	}
	instance := PluginInstanceRow{
		ID: seed.instanceID, PluginID: seed.pluginID, ResourceGroupID: "default", TargetJSON: seed.targets,
		PolicyChainsJSON: seed.policyChains, SecretHandlesJSON: `[]`, BindingsJSON: `[]`, ConfigJSON: `{}`,
		ConfigVersion: 1, PendingConfigJSON: "", PendingTargetJSON: "", PendingPolicyChainsJSON: `[]`,
		PendingBindingsJSON: `[]`, PendingSecretHandlesJSON: `[]`, RollbackConfigJSON: "", RollbackPolicyChainsJSON: `[]`,
		RollbackBindingsJSON: `[]`, RollbackSecretHandlesJSON: `[]`, DesiredEnabled: seed.desired == "enabled",
		CurrentState: "active", StatusSummaryJSON: `{}`, StateVersion: 1, UpdatedAt: now,
	}
	if err := store.db.Create(&instance).Error; err != nil {
		t.Fatal(err)
	}
	return seed
}

func TestPolicyTransitionKeepsHTTPAndL4ReferencesOnTheirOwnAgents(t *testing.T) {
	store, err := newStorageTestSQLiteStore(t, t.TempDir(), "local", true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	ctx := t.Context()
	const ref = `{"id":"shared"}`
	const policy = `[{"id":"shared"}]`
	if err := store.SeedHTTPRuleServices(ctx, "web", []HTTPRuleRow{{
		ID: 1, Enabled: true, FrontendURL: "http://web.example/", BackendURL: "http://127.0.0.1:8080", PolicyRefJSON: ref,
	}}); err != nil {
		t.Fatal(err)
	}
	if err := store.SeedL4RuleServices(ctx, "tcp", []L4RuleRow{{
		ID: 2, Enabled: true, Protocol: "tcp", ListenHost: "127.0.0.1", ListenPort: 4241,
		BackendsJSON: `[{"host":"127.0.0.1","port":8080}]`, PolicyRefJSON: ref,
	}}); err != nil {
		t.Fatal(err)
	}
	before := map[string]string{"web": policy, "tcp": policy, "unused": policy}
	for _, tc := range []struct{ agent, conflict string }{
		{"web", "HTTP rule 1"}, {"tcp", "L4 rule 2"}, {"unused", ""},
	} {
		t.Run(tc.agent, func(t *testing.T) {
			after := map[string]string{"web": policy, "tcp": policy, "unused": policy}
			after[tc.agent] = "[]"
			err := store.validatePluginPolicyReferenceTransition(ctx, before, after)
			if tc.conflict == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if !errors.Is(err, ErrPluginConflict) || !strings.Contains(err.Error(), tc.conflict) {
				t.Fatalf("expected conflict for %s, got %v", tc.conflict, err)
			}
		})
	}
}

func TestLoadAgentIntentSnapshotProjectsPendingPolicyLifecycle(t *testing.T) {
	store, err := newStorageTestSQLiteStore(t, t.TempDir(), "local", true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	ctx := t.Context()
	now := time.Date(2026, 12, 17, 9, 30, 0, 0, time.UTC)
	cacheRoot := filepath.Join(store.dataRoot, "plugins", "packages")

	runtimeSpec := plugins.Runtime{
		Kind: pluginsdk.RuntimeRPCService, ABI: pluginsdk.RPCABIV1,
		HostScope: pluginsdk.HostScopeControlPlane, Entry: "plugin", PolicyKind: "waf",
		Policy: &pluginsdk.RuntimePolicy{
			Kind: pluginsdk.RuntimeWASMPolicy, ABI: pluginsdk.PolicyABIV1, HostScope: pluginsdk.HostScopeAgent,
			Entry:          "artifacts/policy.wasm",
			ResourceBudget: plugins.ResourceBudget{TimeoutMS: 2, MemoryBytes: 1048576, Concurrency: 8, InputBytes: 65536, OutputBytes: 4096},
			FailurePolicy:  plugins.FailurePolicy{OnError: "fail-closed", OnBudget: "fail-closed", Restart: "never", CoreFallback: "preserve"},
		},
	}
	seedPolicyCatalogPackage(t, store, cacheRoot, policyCatalogSeed{
		pluginID: "official.waf", instanceID: "official.waf-default", digestSeed: "a",
		runtime:      runtimeSpec,
		extensions:   []string{pluginsdk.ExtensionUIRoute, pluginsdk.ExtensionHTTPRequest},
		targets:      `[]`,
		policyChains: `[]`,
		desired:      "enabled",
		current:      "active",
	}, now)
	if err := store.db.Create(&PluginGrantRow{
		PluginID:        "official.waf",
		PackageIdentity: strings.Repeat("A", 64),
		PackageDigest:   strings.Repeat("a", 64),
		Permission:      "http.inspect",
		GrantedBy:       "admin",
		GrantedAt:       now,
	}).Error; err != nil {
		t.Fatal(err)
	}

	// Stage a v2 package with distinct WASM bytes and an extra permission.
	v2Digest := strings.Repeat("d", 64)
	v2Identity := strings.Repeat("D", 64)
	fingerprint := strings.Repeat("e", 64)
	v2Wasm := []byte("waf-policy-wasm-v2-fixed")
	v2WasmDigest := encodeCatalogDigest(sha256.Sum256(v2Wasm))
	v2RPCDigest := encodeCatalogDigest(sha256.Sum256([]byte("rpc-official.waf-v2")))
	v2Manifest := plugins.Manifest{
		SchemaVersion: 1, ID: "official.waf", Version: "2.0.0", Name: "official.waf",
		Runtime: runtimeSpec,
		Artifacts: []plugins.Artifact{
			{Path: "artifacts/linux-amd64/plugin", SHA256: v2RPCDigest, Size: 12, Mode: "executable", GOOS: "linux", GOARCH: "amd64"},
			{Path: "artifacts/policy.wasm", SHA256: v2WasmDigest, Size: int64(len(v2Wasm)), Mode: "wasm"},
		},
		ExtensionPoints: []string{pluginsdk.ExtensionUIRoute, pluginsdk.ExtensionHTTPRequest},
		Permissions:     []plugins.Permission{{Name: "http.inspect"}, {Name: "event.emit"}},
		ResourceBudget:  plugins.ResourceBudget{TimeoutMS: 2000, MemoryBytes: 1048576, Concurrency: 8, InputBytes: 65536, OutputBytes: 4096, CPUMillis: 100, Restarts: 1},
		FailurePolicy:   plugins.FailurePolicy{OnError: "fail-closed", OnBudget: "fail-closed", Restart: "on-failure", CoreFallback: "preserve"},
		Signature:       plugins.Signature{Algorithm: "ed25519", KeyID: "fixture"},
	}
	v2ManifestJSON, err := json.Marshal(v2Manifest)
	if err != nil {
		t.Fatal(err)
	}
	v2Row := PluginPackageRow{
		Identity: v2Identity, Digest: v2Digest, PluginID: "official.waf", Version: "2.0.0",
		SignatureKeyID: "fixture", SignaturePublicKey: "pub", SignatureFingerprint: fingerprint, SignatureVerdict: "verified",
		SourceID: "fixture", SourceKind: "custom", ManifestJSON: string(v2ManifestJSON), ConfigSchemaJSON: `{}`, VerifiedAt: now,
	}
	v2Projected, v2Artifacts, err := ProjectPluginPackage(v2Row, v2Manifest)
	if err != nil {
		t.Fatal(err)
	}
	v2CachePath, err := marketplace.SignerCachePath(cacheRoot, v2Digest, fingerprint)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(v2CachePath, "artifacts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(v2CachePath, "artifacts", "policy.wasm"), v2Wasm, 0o600); err != nil {
		t.Fatal(err)
	}
	v2Projected.CachePath = v2CachePath
	if err := store.db.Create(&v2Projected).Error; err != nil {
		t.Fatal(err)
	}
	for index := range v2Artifacts {
		if err := store.db.Create(&v2Artifacts[index]).Error; err != nil {
			t.Fatal(err)
		}
	}
	if _, err := marketplace.NewVerifiedCache(cacheRoot, plugins.NewValidator(plugins.ValidatorOptions{}), nil); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = marketplace.DiscardVerifiedCacheRoot(cacheRoot) })

	pendingGrants, err := json.Marshal([]PluginGenerationGrant{{Name: "http.inspect"}, {Name: "event.emit"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.db.Model(&InstalledPluginRow{}).Where("plugin_id = ?", "official.waf").Updates(map[string]any{
		"current_lifecycle":            "upgrading",
		"desired_lifecycle":            "enabled",
		"pending_operation_id":         "op-upgrade-v2",
		"pending_kind":                 "upgrade",
		"staged_package_identity":      v2Identity,
		"staged_package_digest":        v2Digest,
		"staged_source_id":             "fixture",
		"staged_source_kind":           "custom",
		"staged_signature_key_id":      "fixture",
		"staged_signature_public_key":  "pub",
		"staged_signature_fingerprint": fingerprint,
		"pending_grants_json":          string(pendingGrants),
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := store.db.Model(&PluginInstanceRow{}).Where("id = ?", "official.waf-default").Updates(map[string]any{
		"pending_operation_id": "op-upgrade-v2",
		"pending_version":      2,
		"pending_config_json":  `{"mode":"deny"}`,
	}).Error; err != nil {
		t.Fatal(err)
	}

	// Intent snapshot must project the staged v2 package, artifact, grants, and pending config.
	intent, err := store.LoadAgentIntentSnapshot(ctx, "local", AgentSnapshotInput{})
	if err != nil {
		t.Fatalf("LoadAgentIntentSnapshot(upgrade) = %v", err)
	}
	if len(intent.PluginPolicies) != 1 || len(intent.PluginPolicies[0].Stages) != 1 {
		t.Fatalf("intent upgrade policies = %+v", intent.PluginPolicies)
	}
	stage := intent.PluginPolicies[0].Stages[0]
	if stage.PluginVersion != "2.0.0" || stage.PackageDigest != v2Digest || stage.ArtifactDigest != v2WasmDigest {
		t.Fatalf("intent upgrade stage = %+v, want v2 digest %s / wasm %s", stage, v2Digest, v2WasmDigest)
	}
	if string(stage.Config) != `{"mode":"deny"}` {
		t.Fatalf("intent upgrade config = %s, want pending config", string(stage.Config))
	}
	if len(stage.GrantedScopes) != 2 || stage.GrantedScopes[0] != "event.emit" || stage.GrantedScopes[1] != "http.inspect" {
		t.Fatalf("intent upgrade granted scopes = %v, want [event.emit http.inspect]", stage.GrantedScopes)
	}
	// Committed active catalog must remain at v1 until upgrade completes.
	committed, err := store.LoadAgentPluginPolicies(ctx, "local")
	if err != nil {
		t.Fatalf("LoadAgentPluginPolicies(upgrade) = %v", err)
	}
	if len(committed) != 1 || committed[0].Stages[0].PluginVersion != "1.0.0" {
		t.Fatalf("committed policies during upgrade = %+v, want v1.0.0", committed)
	}

	// An unrelated operation must continue seeing the committed WAF even
	// while a different package and its grants are staged for this Agent.
	for _, test := range []struct {
		pluginID, digest string
		grants           []string
	}{
		{"official.waf", v2Digest, []string{"event.emit", "http.inspect"}},
		{"other", strings.Repeat("a", 64), []string{"http.inspect"}},
	} {
		view := policyCatalogView{pendingPluginID: test.pluginID}
		catalog, err := store.loadAgentPluginPolicyCatalog(ctx, "local", &view)
		if err != nil || len(catalog.policies) != 1 || len(catalog.policies[0].Stages) != 1 {
			t.Fatalf("preflight for %s: catalog=%+v err=%v", test.pluginID, catalog, err)
		}
		got := catalog.policies[0].Stages[0]
		if got.PackageDigest != test.digest || !slices.Equal(got.GrantedScopes, test.grants) {
			t.Fatalf("preflight for %s mixed package %s and grants %v", test.pluginID, got.PackageDigest, got.GrantedScopes)
		}
	}

	// Pending disable: intent snapshot must omit the policy so broken WASM can be cleanly unloaded,
	// while committed active catalog keeps it until disable completes.
	if err := store.db.Model(&InstalledPluginRow{}).Where("plugin_id = ?", "official.waf").Updates(map[string]any{
		"current_lifecycle":       "applying",
		"desired_lifecycle":       "disabled",
		"pending_operation_id":    "op-disable",
		"pending_kind":            "disable",
		"staged_package_identity": "",
		"staged_package_digest":   "",
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := store.db.Model(&PluginInstanceRow{}).Where("id = ?", "official.waf-default").Updates(map[string]any{
		"desired_enabled":      false,
		"pending_operation_id": "",
		"pending_version":      0,
	}).Error; err != nil {
		t.Fatal(err)
	}
	disableIntent, err := store.LoadAgentIntentSnapshot(ctx, "local", AgentSnapshotInput{})
	if err != nil {
		t.Fatalf("LoadAgentIntentSnapshot(disable) = %v", err)
	}
	if len(disableIntent.PluginPolicies) != 0 {
		t.Fatalf("disable intent still included policy stages: %+v", disableIntent.PluginPolicies)
	}
	committedDuringDisable, err := store.LoadAgentPluginPolicies(ctx, "local")
	if err != nil {
		t.Fatalf("LoadAgentPluginPolicies(disable) = %v", err)
	}
	if len(committedDuringDisable) != 1 {
		t.Fatalf("committed policies during disable = %+v, want 1", committedDuringDisable)
	}

	// Pending enable: intent snapshot must include the policy so WASM init is verified before commit.
	if err := store.db.Model(&InstalledPluginRow{}).Where("plugin_id = ?", "official.waf").Updates(map[string]any{
		"current_lifecycle":    "applying",
		"desired_lifecycle":    "enabled",
		"pending_operation_id": "op-enable",
		"pending_kind":         "enable",
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := store.db.Model(&PluginInstanceRow{}).Where("id = ?", "official.waf-default").Updates(map[string]any{
		"desired_enabled": true,
	}).Error; err != nil {
		t.Fatal(err)
	}
	enableIntent, err := store.LoadAgentIntentSnapshot(ctx, "local", AgentSnapshotInput{})
	if err != nil {
		t.Fatalf("LoadAgentIntentSnapshot(enable) = %v", err)
	}
	if len(enableIntent.PluginPolicies) != 1 || enableIntent.PluginPolicies[0].Stages[0].PluginVersion != "1.0.0" {
		t.Fatalf("enable intent policies = %+v, want v1.0.0 stage", enableIntent.PluginPolicies)
	}
	committedDuringEnable, err := store.LoadAgentPluginPolicies(ctx, "local")
	if err != nil {
		t.Fatalf("LoadAgentPluginPolicies(enable) = %v", err)
	}
	if len(committedDuringEnable) != 0 {
		t.Fatalf("committed policies during enable = %+v, want empty", committedDuringEnable)
	}

	// Empty policy catalog after removal must still advance snapshot.Revision to plugin_policy_agent_revisions.
	if err := store.db.Model(&InstalledPluginRow{}).Where("plugin_id = ?", "official.waf").Updates(map[string]any{
		"current_lifecycle":    "disabled",
		"desired_lifecycle":    "disabled",
		"pending_operation_id": "",
		"pending_kind":         "",
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := store.db.Create(&PluginPolicyAgentRevisionRow{AgentID: "edge-a", Revision: 637, UpdatedAt: now}).Error; err != nil {
		t.Fatal(err)
	}
	emptyIntent, err := store.LoadAgentIntentSnapshot(ctx, "edge-a", AgentSnapshotInput{DesiredRevision: 636})
	if err != nil {
		t.Fatalf("LoadAgentIntentSnapshot(empty catalog) = %v", err)
	}
	if len(emptyIntent.PluginPolicies) != 0 {
		t.Fatalf("empty catalog policies = %+v, want empty", emptyIntent.PluginPolicies)
	}
	if emptyIntent.Revision != 637 {
		t.Fatalf("empty catalog snapshot revision = %d, want 637 from plugin_policy_agent_revisions", emptyIntent.Revision)
	}
}

func encodeCatalogDigest(sum [32]byte) string {
	const hexdigits = "0123456789abcdef"
	out := make([]byte, 64)
	for i, b := range sum {
		out[i*2] = hexdigits[b>>4]
		out[i*2+1] = hexdigits[b&0x0f]
	}
	return string(out)
}
