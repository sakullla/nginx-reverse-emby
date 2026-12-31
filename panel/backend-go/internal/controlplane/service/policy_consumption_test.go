//go:build !fast && !integration

package service

import (
	"bytes"
	"crypto/mldsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/datasets"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/marketplace"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/pluginhost"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/plugins"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
	"go.yaml.in/yaml/v4"
)

var policyConsumptionStaticAssets struct {
	once     sync.Once
	wasm     []byte
	rpc      []byte
	rpcPath  string
	key      *mldsa.PrivateKey
	lock     marketplace.OfficialMarketLock
	lockData []byte
	err      error
}

const policyConsumptionSignerID = "official-policy-consumption-fixture"

func loadPolicyConsumptionStaticAssets(t *testing.T) (wasm, rpc []byte, rpcPath string, key *mldsa.PrivateKey, lock marketplace.OfficialMarketLock, lockData []byte) {
	t.Helper()
	policyConsumptionStaticAssets.once.Do(func() {
		wasmHex, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "plugin-sdk", "policy", "v1", "testdata", "compatible_guest.wasm.hex"))
		if err != nil {
			policyConsumptionStaticAssets.err = err
			return
		}
		wasmBytes, err := hex.DecodeString(strings.TrimSpace(string(wasmHex)))
		if err != nil {
			policyConsumptionStaticAssets.err = err
			return
		}
		nativePath := "/bin/true"
		pluginName := "plugin"
		if runtime.GOOS == "windows" {
			nativePath = filepath.Join(os.Getenv("SystemRoot"), "System32", "where.exe")
			pluginName += ".exe"
		}
		rpcBytes, err := os.ReadFile(nativePath)
		if err != nil {
			policyConsumptionStaticAssets.err = err
			return
		}
		k, err := mldsa.GenerateKey(mldsa.MLDSA65())
		if err != nil {
			policyConsumptionStaticAssets.err = err
			return
		}
		source := marketplace.OfficialSource()
		l := marketplace.OfficialMarketLock{
			SchemaVersion: 1, Repository: source.URL, RefKind: source.RefKind, RefName: source.RefName,
			SDKABIs: []string{pluginsdk.PolicyABIV1, pluginsdk.RPCABIV1}, SignatureKeyID: plugins.OfficialSignatureKeyID,
			PostQuantumSigner: &marketplace.OfficialMarketSigner{
				KeyID: policyConsumptionSignerID, PublicKey: base64.StdEncoding.EncodeToString(k.Public().(*mldsa.PublicKey).Bytes()),
			},
		}
		ld, err := yaml.Marshal(l)
		if err != nil {
			policyConsumptionStaticAssets.err = err
			return
		}
		policyConsumptionStaticAssets.wasm = wasmBytes
		policyConsumptionStaticAssets.rpc = rpcBytes
		policyConsumptionStaticAssets.rpcPath = "artifacts/" + runtime.GOOS + "-" + runtime.GOARCH + "/" + pluginName
		policyConsumptionStaticAssets.key = k
		policyConsumptionStaticAssets.lock = l
		policyConsumptionStaticAssets.lockData = ld
	})
	if policyConsumptionStaticAssets.err != nil {
		t.Fatal(policyConsumptionStaticAssets.err)
	}
	return policyConsumptionStaticAssets.wasm, policyConsumptionStaticAssets.rpc, policyConsumptionStaticAssets.rpcPath, policyConsumptionStaticAssets.key, policyConsumptionStaticAssets.lock, policyConsumptionStaticAssets.lockData
}

func newPolicyConsumptionFixture(t *testing.T, rpcFace ...bool) (*PluginCapabilityManager, pluginhost.Candidate) {
	t.Helper()
	if len(rpcFace) > 0 && rpcFace[0] {
		return newPolicyConsumptionFixtureFor(t, "routing-plugin", "routing-default")
	}
	return newPolicyConsumptionFixtureFor(t, "ip-policy", "ip-default")
}

func newPolicyConsumptionFixtureFor(t *testing.T, pluginID, instanceID string) (*PluginCapabilityManager, pluginhost.Candidate) {
	t.Helper()
	if testing.Short() {
		t.Skip("SQLite-backed WAF attach scenarios run in the full test tier")
	}
	root := t.TempDir()
	store, err := newServiceSQLiteStore(t, root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	ctx := t.Context()
	if err := store.SaveAgent(ctx, storage.AgentRow{ID: "local", Name: "local"}); err != nil {
		t.Fatal(err)
	}

	return installConsumptionFixture(t, root, store, pluginID, instanceID, true)
}

func installConsumptionFixture(t *testing.T, root string, store *storage.GormStore, pluginID, instanceID string, enabled bool) (*PluginCapabilityManager, pluginhost.Candidate) {
	t.Helper()
	ctx := t.Context()
	now := time.Date(2026, 9, 2, 12, 0, 0, 0, time.UTC)
	cacheRoot := filepath.Join(root, "plugins", "packages")
	wasm, rpc, rpcPath, key, lock, lockData := loadPolicyConsumptionStaticAssets(t)
	wasmDigest := sha256.Sum256(wasm)
	rpcDigest := sha256.Sum256(rpc)
	artifacts := []plugins.Artifact{
		{Path: rpcPath, SHA256: hex.EncodeToString(rpcDigest[:]), Size: int64(len(rpc)), Mode: "executable", GOOS: runtime.GOOS, GOARCH: runtime.GOARCH},
		{Path: "artifacts/policy.wasm", SHA256: hex.EncodeToString(wasmDigest[:]), Size: int64(len(wasm)), Mode: "wasm"},
	}
	manifest := plugins.Manifest{
		SchemaVersion: 1, ID: pluginID, Version: "1.0.0", Name: pluginID,
		Compatibility: plugins.Compatibility{Host: "*", Agent: "*"}, ConfigSchema: plugins.ConfigSchemaFile,
		Runtime: plugins.Runtime{
			Kind: pluginsdk.RuntimeRPCService, ABI: pluginsdk.RPCABIV1,
			HostScope: pluginsdk.HostScopeControlPlane, Entry: "plugin", PolicyKind: "ip",
			Policy: &pluginsdk.RuntimePolicy{
				Kind: pluginsdk.RuntimeWASMPolicy, ABI: pluginsdk.PolicyABIV1, HostScope: pluginsdk.HostScopeAgent,
				Entry:          "artifacts/policy.wasm",
				ResourceBudget: plugins.ResourceBudget{TimeoutMS: 2, MemoryBytes: 1048576, Concurrency: 8, InputBytes: 65536, OutputBytes: 4096},
				FailurePolicy:  plugins.FailurePolicy{OnError: "fail-closed", OnBudget: "fail-closed", Restart: "never", CoreFallback: "preserve"},
			},
		},
		Artifacts:       artifacts,
		ExtensionPoints: []string{pluginsdk.ExtensionUIRoute, pluginsdk.ExtensionHTTPRequest, pluginsdk.ExtensionL4Accept},
		Metadata:        map[string]string{pluginsdk.PolicyModeHandlingMetadataKey: string(pluginsdk.PolicyModeHandlingRaw)},
		Permissions:     []plugins.Permission{{Name: "dataset.bind"}, {Name: "policy.control"}, {Name: "policy.entry-overlays"}, {Name: "storage.write"}},
		ResourceBudget:  plugins.ResourceBudget{TimeoutMS: 2000, MemoryBytes: 1048576, Concurrency: 8, InputBytes: 65536, OutputBytes: 4096, CPUMillis: 100, Restarts: 1},
		FailurePolicy:   plugins.FailurePolicy{OnError: "fail-closed", OnBudget: "fail-closed", Restart: "on-failure", CoreFallback: "preserve"},
		UIRouteID:       pluginID,
		Cleanup: pluginsdk.CleanupPolicy{
			Instances: "delete", Config: "delete", OwnedData: "delete", Grants: "delete", SharedRefs: "retain", AuditEvents: "retain",
		},
	}
	if pluginID == "waf" {
		manifest.Runtime.PolicyKind = "waf"
		manifest.Metadata["policy.ip-stage"] = "v1"
		manifest.Permissions = append(manifest.Permissions, plugins.Permission{Name: "http.inspect"}, plugins.Permission{Name: "l4.inspect"})
	}
	if pluginID == "routing-plugin" {
		manifest.Runtime.Policy = nil
		manifest.Runtime.PolicyKind = ""
		manifest.Runtime.HostScopes = []string{pluginsdk.HostScopeControlPlane, pluginsdk.HostScopeAgent}
		manifest.Metadata = nil
		manifest.Artifacts = manifest.Artifacts[:1]
		manifest.ExtensionPoints = []string{pluginsdk.ExtensionUIRoute}
	}
	projected, projectedArtifacts, _ := signedPolicyConsumptionPackage(t, store, root, cacheRoot, manifest, rpcPath, rpc, wasm, key, lock, lockData, now)
	digest, identity := projected.Digest, projected.Identity

	installOp := storage.PluginOperationRow{
		ID: "op-install-" + pluginID, PluginID: pluginID, Kind: "install", Status: "succeeded",
		ActorID: "admin", AgentResultsJSON: `{}`, CreatedAt: now, CompletedAt: &now,
	}
	if err := storage.BindPluginOperationPackage(&installOp, projected); err != nil {
		t.Fatal(err)
	}
	installed := storage.InstalledPluginRow{
		PluginID: pluginID, ActivePackageDigest: digest, ActivePackageIdentity: identity,
		RuntimeKind: projected.RuntimeKind, RuntimeABI: projected.RuntimeABI, HostScope: projected.HostScope,
		ActiveSourceID: projected.SourceID, ActiveSourceKind: projected.SourceKind,
		ActiveSignatureKeyID: projected.SignatureKeyID, ActiveSignaturePublicKey: projected.SignaturePublicKey,
		ActiveSignatureFingerprint: projected.SignatureFingerprint, DesiredLifecycle: "enabled", CurrentLifecycle: "active",
		CleanupPolicyJSON: `{}`, LastOperationID: installOp.ID, StateVersion: 1, InstalledAt: now, UpdatedAt: now,
	}
	if !enabled {
		installed.CurrentLifecycle, installed.DesiredLifecycle = "disabled", "disabled"
	}
	var grants []storage.PluginGrantRow
	for _, permission := range manifest.Permissions {
		grants = append(grants, storage.PluginGrantRow{ID: pluginID + "-" + permission.Name, PluginID: pluginID, PackageDigest: digest, PackageIdentity: identity, Permission: permission.Name})
	}
	if err := store.InstallPlugin(ctx, storage.PluginInstallTransaction{
		Package: projected, Artifacts: projectedArtifacts, Installed: installed, Operation: installOp,
		Grants: grants,
		Audit: storage.AuditEventRow{
			ID: "audit-install-" + pluginID, ActorID: "admin", Action: "plugin.install",
			TargetKind: "plugin", TargetID: pluginID, Result: "success", MetadataJSON: `{}`, CreatedAt: now,
		},
	}); err != nil {
		t.Fatalf("InstallPlugin() error = %v", err)
	}

	installed = mustInstalledPlugin(t, store, pluginID)
	instance := storage.PluginInstanceRow{
		ID: instanceID, PluginID: pluginID, ResourceGroupID: "default", TargetJSON: `[]`,
		PolicyChainsJSON: `[]`, SecretHandlesJSON: `[]`, BindingsJSON: `[]`, ConfigJSON: `{}`,
		ConfigVersion: 1, PendingConfigJSON: "", PendingTargetJSON: "", PendingPolicyChainsJSON: `[]`,
		PendingBindingsJSON: `[]`, PendingSecretHandlesJSON: `[]`, RollbackConfigJSON: "",
		RollbackPolicyChainsJSON: `[]`, RollbackBindingsJSON: `[]`, RollbackSecretHandlesJSON: `[]`,
		DesiredEnabled: true, CurrentState: "active", StatusSummaryJSON: `{}`, UpdatedAt: now,
	}
	if !enabled {
		instance.DesiredEnabled = false
		instance.CurrentState = "disabled"
	}
	configureOp := storage.PluginOperationRow{
		ID: "op-configure-" + pluginID, PluginID: pluginID, Kind: "configure", Status: "succeeded",
		ActorID: "admin", AgentResultsJSON: `{}`, CreatedAt: now, CompletedAt: &now,
	}
	if err := storage.BindPluginOperationPackage(&configureOp, projected); err != nil {
		t.Fatal(err)
	}
	nextInstalled := installed
	nextInstalled.LastOperationID = configureOp.ID
	nextInstalled.UpdatedAt = now
	if err := store.ApplyPluginMutation(ctx, storage.PluginMutation{
		PluginID: pluginID, ExpectedActive: installed.ActivePackageDigest, ExpectedStateVersion: installed.StateVersion,
		Installed: &nextInstalled, ReplaceInstance: &instance,
		Operation: configureOp,
		Audit: storage.AuditEventRow{
			ID: "audit-configure-" + pluginID, ActorID: "admin", Action: "plugin.configure",
			TargetKind: "plugin", TargetID: pluginID, Result: "success", MetadataJSON: `{}`, CreatedAt: now,
		},
	}); err != nil {
		t.Fatalf("seed instance: %v", err)
	}

	service := NewPluginService(store, cacheRoot)
	service.ConfigureRevisionMutations(config.Config{LocalAgentID: "local", EnableLocalAgent: true}, store)
	candidate := pluginhost.Candidate{InstanceID: instanceID, IncarnationID: instance.IncarnationID, ResourceGroupID: "default", Identity: pluginhost.Identity{PluginID: pluginID, Generation: "generation-policy", PackageDigest: digest, Scopes: []string{"dataset.bind", "policy.control", "policy.entry-overlays", "storage.write"}}, Grants: []string{"dataset.bind", "policy.control", "policy.entry-overlays", "storage.write"}}
	if err := store.StagePluginRuntime(ctx, storage.PluginRuntimeInstanceRow{InstanceID: instanceID, PluginID: pluginID, HostScope: pluginsdk.HostScopeControlPlane, CandidateGeneration: candidate.Identity.Generation, CandidatePackageDigest: digest, CandidateResourceGroupID: "default"}); err != nil {
		t.Fatal(err)
	}
	datasets := NewDatasetService(service.cfg, store)
	t.Cleanup(func() { _ = datasets.Close() })
	return &PluginCapabilityManager{store: store, plugins: service, datasets: datasets}, candidate
}

func signedPolicyConsumptionPackage(t *testing.T, store *storage.GormStore, root, cacheRoot string, manifest plugins.Manifest, rpcPath string, rpc, wasm []byte, key *mldsa.PrivateKey, lock marketplace.OfficialMarketLock, lockData []byte, now time.Time) (storage.PluginPackageRow, []storage.PluginArtifactRow, PluginPackageCandidate) {
	t.Helper()
	source := marketplace.OfficialSource()
	const signer = policyConsumptionSignerID
	lockPath := filepath.Join(root, marketplace.OfficialMarketLockFile)
	writeOfficialFixture(t, lockPath, lockData)
	t.Setenv(marketplace.OfficialMarketLockPathEnv, lockPath)
	manifest.Signature = plugins.Signature{Algorithm: pluginsdk.OfficialSignatureAlgorithmV2, KeyID: signer, File: plugins.OfficialPackageSignatureFile}
	manifestData, err := yaml.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{
		plugins.PackageManifestFile: manifestData, rpcPath: rpc,
		plugins.ConfigSchemaFile: []byte(`{"type":"object","properties":{"rules":{"type":"string"}},"additionalProperties":false}`),
		"NOTICE":                 []byte("Isolated policy consumption fixture"), "sbom.spdx.json": []byte("{}"),
	}
	if manifest.ID == "waf" {
		files[plugins.ConfigSchemaFile] = []byte(`{"type":"object","additionalProperties":false,"properties":{"profile":{"type":"string","hostInjected":true},"default_mode":{"enum":["off","observe","deny"],"hostInjected":true},"web_disabled":{"type":"boolean","hostInjected":true},"ip_disabled":{"type":"boolean","hostInjected":true},"ip_policy":{"type":"object","hostInjected":true,"additionalProperties":false,"properties":{"schema":{"const":"sakullla.ip-policy/v1"},"default_action":{"enum":["deny","allow"]},"rules":{"type":"array","items":{"type":"string"}}}}}}`)
	}
	if manifest.Runtime.Policy != nil {
		files[manifest.Runtime.Policy.Entry] = wasm
	}
	records := func() ([32]byte, []any) {
		hasher := sha256.New()
		result := make([]any, 0, len(files))
		for _, name := range slices.Sorted(maps.Keys(files)) {
			mode := "0644"
			if name == rpcPath {
				mode = "0755"
			}
			data := files[name]
			digest := fmt.Sprintf("%x", sha256.Sum256(data))
			fmt.Fprintf(hasher, "%s\x00%s\x00%d\x00%s\n", name, mode, len(data), digest)
			result = append(result, map[string]any{"path": name, "mode": mode, "size": len(data), "sha256": digest})
		}
		return [32]byte(hasher.Sum(nil)), result
	}
	payloadDigest, fileRecords := records()
	files[plugins.OfficialPackageFilesFile] = officialFixtureJSON(t, map[string]any{
		"schema_version": 1, "payload_sha256": hex.EncodeToString(payloadDigest[:]), "files": fileRecords,
	})
	files[plugins.OfficialPackageSignatureFile] = officialFixtureSignature(t, key, signer, pluginsdk.OfficialSignaturePurposePackage, payloadDigest)
	packageDigest, _ := records()
	digest := hex.EncodeToString(packageDigest[:])
	staging := t.TempDir()
	for name, data := range files {
		path := filepath.Join(staging, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		writeOfficialFixture(t, path, data)
	}
	base := plugins.NewValidator(plugins.ValidatorOptions{})
	validator, err := lock.Validator(base)
	if err != nil {
		t.Fatal(err)
	}
	verified, err := validator.ValidatePackage(staging, plugins.PackageExpectation{ID: manifest.ID, Version: manifest.Version, SHA256: digest, SignatureKeyID: signer})
	if err != nil {
		t.Fatal(err)
	}
	trust, err := lock.SignatureTrust(signer)
	if err != nil {
		t.Fatal(err)
	}
	cachePath, err := marketplace.ImportVerifiedPackage(cacheRoot, verified, validator, trust)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = marketplace.DiscardVerifiedCacheRoot(cacheRoot) })
	snapshotID := "snapshot_policy_consumption_" + manifest.ID + "_" + digest[:12]
	snapshot := marketplace.Snapshot{
		ID: snapshotID, SourceID: source.ID, Commit: strings.Repeat("1", 40), ValidatedAt: time.Now().UTC(),
		Path: filepath.Join(root, "marketplace", "snapshots", source.ID, snapshotID),
		Official: &marketplace.OfficialSnapshotEvidence{
			PolicyID: validator.OfficialPolicyID(), SignerKeyID: signer, SignerFingerprint: trust.Fingerprint,
			ProvenanceSHA256: strings.Repeat("2", 64), PackageSigners: map[string]marketplace.SignatureTrust{signer: trust},
		},
		Entries: []plugins.MarketEntry{{
			ID: manifest.ID, Version: manifest.Version, PackageSHA256: digest,
			BlobSHA256: strings.Repeat("3", 64), SignatureKeyID: signer, Official: true,
		}},
	}
	if err := store.PromoteSnapshot(t.Context(), source, snapshot); err != nil {
		t.Fatal(err)
	}
	pkg := storage.PluginPackageRow{
		Digest: digest, PluginID: manifest.ID, Version: manifest.Version, CachePath: cachePath,
		SourceID: source.ID, SourceKind: source.Kind, SignaturePublicKey: trust.PublicKey, SignatureFingerprint: trust.Fingerprint,
		ManifestJSON: string(officialFixtureJSON(t, verified.Manifest)), ConfigSchemaJSON: string(officialFixtureJSON(t, verified.ConfigSchema)), VerifiedAt: now,
	}
	pkg, artifacts, err := storage.ProjectPluginPackage(pkg, verified.Manifest)
	if err != nil {
		t.Fatal(err)
	}
	return pkg, artifacts, PluginPackageCandidate{
		Package: verified, Runtime: verified.Manifest.Runtime, Artifacts: verified.Manifest.Artifacts,
		SignatureTrust: trust, CachePath: cachePath, validator: validator,
		sourceID: source.ID, sourceKind: source.Kind, requireAcquisition: true,
	}
}

func policyStatusSnapshotArtifact(t *testing.T, snapshot storage.Snapshot) storage.GenerationArtifactRow {
	t.Helper()
	payload, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(payload)
	encoded := hex.EncodeToString(digest[:])
	return storage.GenerationArtifactRow{ID: "snapshot-" + encoded, Kind: "agent_snapshot", SHA256: encoded, Payload: payload, SizeBytes: int64(len(payload)), CreatedAt: time.Date(2026, 9, 6, 15, 0, 0, 0, time.UTC)}
}

func TestConsumptionReplayDoesNotCrossDeletedInstanceIncarnation(t *testing.T) {
	manager, candidate := newPolicyConsumptionFixture(t)
	store := manager.datasets.store
	if err := store.SeedHTTPRuleServices(t.Context(), "local", []storage.HTTPRuleRow{testHTTPWAFRuleRow(1, "local", "")}); err != nil {
		t.Fatal(err)
	}
	auth := DatasetAuthorization{Administrator: true, Manage: true, ActorID: "admin", ResourceGroupID: "default"}
	source := pluginsdk.DatasetSource{ID: "incarnation-classes", Name: "Incarnation classes", Format: pluginsdk.DatasetFormatCIDR}
	if err := manager.datasets.PutSource(t.Context(), auth, source, DatasetRetrieval{}); err != nil {
		t.Fatal(err)
	}
	raw := []byte(fmt.Sprintf(`{"schema":"%s","classifications":[{"name":"cn-44","kind":"region","cidrs":["192.0.2.0/24"]}]}`, datasets.CIDRSchema))
	digest, err := manager.datasets.Upload(t.Context(), auth, source.ID, bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.datasets.Control(t.Context(), auth, pluginsdk.DatasetControlRequest{Action: pluginsdk.DatasetControlImport, SourceID: source.ID, Candidate: &pluginsdk.DatasetImportCandidate{Revision: "incarnation-v1", ExpectedDigest: digest, ArtifactDigest: digest}}); err != nil {
		t.Fatal(err)
	}
	versions, err := store.ListDatasetVersions(t.Context(), source.ID)
	if err != nil || len(versions) != 1 {
		t.Fatalf("dataset version unavailable: %+v %v", versions, err)
	}
	client := datasetHostRuntimeClient(t, manager, &candidate)
	entry := &pluginsdk.PolicyEntryTarget{NodeID: "local", Kind: pluginsdk.PolicyEntryHTTP, ID: "1"}
	stage := pluginsdk.PolicyStageIdentity{Kind: "ip", PolicyID: candidate.InstanceID}
	initial, err := client.ControlPolicy(t.Context(), pluginsdk.PolicyControlRequest{Action: pluginsdk.PolicyControlInspect, InstanceID: candidate.InstanceID, Stage: stage, Entry: entry})
	if err != nil {
		t.Fatal(err)
	}
	policyRequest := pluginsdk.PolicyControlRequest{Action: pluginsdk.PolicyControlReplaceEntry, OperationID: "incarnation-policy-operation", InstanceID: candidate.InstanceID, Stage: stage, Entry: entry, Mode: pluginsdk.PolicyModeObserve, ExpectedRevision: &initial.Desired.Version.Revision, ExpectedInstanceVersion: &initial.Desired.Version.InstanceVersion}
	if _, err := client.ControlPolicy(t.Context(), policyRequest); err != nil {
		t.Fatal(err)
	}
	datasetRequest := pluginsdk.DatasetBindingRequest{Action: pluginsdk.DatasetBindingBind, OperationID: "incarnation-dataset-operation", InstanceID: candidate.InstanceID, SourceID: source.ID, Targets: pluginsdk.ExecutionTargetSelection{Mode: pluginsdk.ExecutionTargetsEffective}, Spec: &pluginsdk.DatasetBindingSpec{VersionDigest: versions[0].Digest, Classifications: []pluginsdk.DatasetClassification{{Name: "cn-44", Kind: pluginsdk.DatasetClassificationRegion}}}}
	if _, err := client.ManageDatasetBinding(t.Context(), datasetRequest); err != nil {
		t.Fatal(err)
	}
	oldInstance, found, err := store.GetPluginInstance(t.Context(), candidate.InstanceID)
	if err != nil || !found {
		t.Fatal("old instance unavailable", err)
	}
	oldIncarnation := oldInstance.IncarnationID
	if err := manager.plugins.DeleteInstance(t.Context(), PluginDeleteInstanceRequest{PluginID: oldInstance.PluginID, InstanceID: oldInstance.ID, ActorID: "admin"}); err != nil {
		t.Fatal(err)
	}
	if row, err := store.GetPluginDatasetConsumption(t.Context(), oldInstance.ID, source.ID); err != nil || row.Revision != 0 {
		t.Fatalf("instance deletion retained live dataset mutation: %+v %v", row, err)
	}
	if modes, err := store.ListPluginPolicyEntryModes(t.Context(), oldInstance.ID); err != nil || len(modes) != 0 {
		t.Fatalf("instance deletion retained live policy mutation: %+v %v", modes, err)
	}
	recreated := oldInstance
	recreated.IncarnationID = ""
	recreated.StateVersion = 0
	recreated.ConfigVersion = 1
	recreated.PendingConfigJSON, recreated.PendingTargetJSON, recreated.PendingResourceGroupID, recreated.PendingOperationID = "", "", "", ""
	recreated.PendingVersion = 0
	recreated.PendingPolicyChainsJSON, recreated.PendingBindingsJSON, recreated.PendingSecretHandlesJSON = "[]", "[]", "[]"
	recreated.RollbackConfigJSON, recreated.RollbackResourceGroupID = "", ""
	recreated.RollbackVersion = 0
	recreated.RollbackPolicyChainsJSON, recreated.RollbackBindingsJSON, recreated.RollbackSecretHandlesJSON = "[]", "[]", "[]"
	recreated.CurrentState, recreated.StatusSummaryJSON = "active", "{}"
	installed, found, err := store.GetInstalledPlugin(t.Context(), recreated.PluginID)
	if err != nil || !found {
		t.Fatal("installed plugin unavailable", err)
	}
	operation := manager.plugins.operation(t.Context(), recreated.PluginID, "configure", installed.ActivePackageDigest, "admin")
	if err := bindInstalledActiveOperation(&operation, installed); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	operation.InstanceID, operation.ResourceGroupID, operation.Status, operation.CompletedAt = recreated.ID, recreated.ResourceGroupID, "succeeded", &now
	installed.LastOperationID, installed.UpdatedAt = operation.ID, now
	if err := store.ApplyPluginMutation(t.Context(), storage.PluginMutation{PluginID: recreated.PluginID, ExpectedActive: installed.ActivePackageDigest, ExpectedStateVersion: installed.StateVersion, Installed: &installed, ReplaceInstance: &recreated, Operation: operation, Audit: pluginLifecycleAudit(operation, "admin", "success", "", now)}); err != nil {
		t.Fatal(err)
	}
	if recreated.IncarnationID == "" || recreated.IncarnationID == oldIncarnation {
		t.Fatalf("delete/recreate reused incarnation: old=%q new=%q", oldIncarnation, recreated.IncarnationID)
	}
	candidate.IncarnationID = recreated.IncarnationID
	if _, err := client.ControlPolicy(t.Context(), policyRequest); err != nil {
		t.Fatal("new incarnation could not reuse policy operation ID", err)
	}
	modes, err := store.ListPluginPolicyEntryModes(t.Context(), recreated.ID)
	if err != nil || len(modes) != 1 || modes[0].EntryID != entry.ID {
		t.Fatalf("new policy operation replayed old ACK without mutation: %+v %v", modes, err)
	}
	if _, err := client.ManageDatasetBinding(t.Context(), datasetRequest); err != nil {
		t.Fatal("new incarnation could not reuse dataset operation ID", err)
	}
	binding, err := store.GetPluginDatasetConsumption(t.Context(), recreated.ID, source.ID)
	if err != nil || binding.Revision != 1 || binding.RecordJSON == "" {
		t.Fatalf("new dataset operation replayed old ACK without mutation: %+v %v", binding, err)
	}

	// Verify a recreated managed entry on the same ID/config version does not inherit applied status from an earlier incarnation's snapshot.
	managedEntry := pluginsdk.PolicyEntryTarget{NodeID: "local", Kind: pluginsdk.PolicyEntryManagedTCP, ID: recreated.ID, Token: storage.ManagedPolicyEntryToken(recreated.IncarnationID, "local", pluginsdk.PolicyEntryManagedTCP)}
	managedDesired, err := store.PolicySettingsSnapshot(t.Context(), recreated, pluginsdk.PolicyModeHandlingRaw, &managedEntry)
	if err != nil {
		t.Fatal(err)
	}
	managedRef := &storage.PolicyRef{ID: "effective-policy", StageModes: []storage.PolicyModeBinding{{Stage: stage, Snapshot: managedDesired}}}
	makeSnap := func(revision int64, generationID string) storage.Snapshot {
		return storage.Snapshot{Revision: revision, PluginGenerations: []storage.PluginGeneration{{
			ID: generationID, InstanceID: managedEntry.ID, ConfigVersion: 1,
			ManagedNetworkPolicies: map[string]*storage.PolicyRef{"tcp": managedRef},
		}}}
	}
	oldArtifact := policyStatusSnapshotArtifact(t, makeSnap(101, strings.Repeat("a", 64)))
	recreatedArtifact := policyStatusSnapshotArtifact(t, makeSnap(102, strings.Repeat("b", 64)))
	ledgerNow := time.Date(2026, 9, 6, 15, 0, 0, 0, time.UTC)
	if err := store.CreateRevisionLedger(t.Context(), storage.RevisionLedgerWrite{
		Operation: storage.OperationRow{ID: "managed-incarnation-status", Kind: "plugin.configure", Status: storage.OperationStatusPending, PrimaryAgentID: "local", CreatedAt: ledgerNow, UpdatedAt: ledgerNow},
		Revisions: []storage.AgentRevisionRow{
			{AgentID: "local", Revision: 101, State: storage.AgentRevisionStateApplied, SnapshotArtifactID: oldArtifact.ID, SnapshotDigest: oldArtifact.SHA256, RuntimeGenerationID: strings.Repeat("c", 64), CreatedAt: ledgerNow, UpdatedAt: ledgerNow},
			{AgentID: "local", Revision: 102, State: storage.AgentRevisionStatePending, SnapshotArtifactID: recreatedArtifact.ID, SnapshotDigest: recreatedArtifact.SHA256, CreatedAt: ledgerNow, UpdatedAt: ledgerNow},
		},
		Pointers:  []storage.AgentRevisionPointerRow{{AgentID: "local", DesiredRevision: 102, AppliedRevision: 101, LastKnownGoodRevision: 101, UpdatedAt: ledgerNow}},
		Artifacts: []storage.GenerationArtifactRow{oldArtifact, recreatedArtifact},
	}); err != nil {
		t.Fatal(err)
	}
	managedNode, err := policyEntryNodeStatus(t.Context(), store, managedEntry, stage, managedDesired)
	if err != nil {
		t.Fatal(err)
	}
	if managedNode.Phase != "unavailable" || managedNode.Applied != nil {
		t.Fatalf("same managed ID/config version inherited old incarnation status: %+v", managedNode)
	}
}
