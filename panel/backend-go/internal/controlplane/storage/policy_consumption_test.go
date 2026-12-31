//go:build !fast

package storage

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	goruntime "runtime"
	"sort"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/datasets"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/marketplace"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/plugins"
	sdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
	"github.com/sakullla/nginx-reverse-emby/plugin-sdk/go/compatfixture"
)

func TestPolicyConsumptionCopyDefaultMigrationRows(t *testing.T) {
	t.Parallel()
	source, target := newTrafficTestStore(t, true), newTrafficTestStore(t, true)
	consumptionWritableCache(t, source)
	consumptionWritableCache(t, target)
	instance := consumptionStoreInstance(t, source, "policy-probe", true, `[]`)
	entry := consumptionStoreInstance(t, source, "rpc-probe", false, `["local"]`)
	version := consumptionStoreDataset(t, source, "192.0.2.0/24")
	consumptionStoreBind(t, source, instance.ID, version.Digest, 1, sdk.ExecutionTargetSelection{Mode: sdk.ExecutionTargetsEffective})
	if err := source.SecurityTransaction(t.Context(), func(tx *GormStore) error {
		if err := tx.UpdatePluginConsumptionInstance(t.Context(), instance.ID, instance.StateVersion, json.RawMessage(`{"rules":["cn-44"]}`)); err != nil {
			return err
		}
		if err := tx.PutPluginPolicySettings(t.Context(), PluginPolicySettingsRow{InstanceID: instance.ID, Revision: 2, DefaultMode: "observe"}); err != nil {
			return err
		}
		for _, kind := range []string{"plugin-tcp", "plugin-udp"} {
			if err := tx.PutPluginPolicyEntryMode(t.Context(), PluginPolicyEntryModeRow{InstanceID: instance.ID, NodeID: "local", Kind: kind, EntryID: entry.ID, Mode: "enforce"}, false); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := CopyDefaultMigrationRows(t.Context(), source, target); err != nil {
		t.Fatal(err)
	}
	sourceInstance, sourceFound, sourceErr := source.GetPluginInstance(t.Context(), "instance-policy-probe")
	targetInstance, targetFound, targetErr := target.GetPluginInstance(t.Context(), "instance-policy-probe")
	if sourceErr != nil || targetErr != nil || !sourceFound || !targetFound || sourceInstance.IncarnationID == "" || targetInstance.IncarnationID != sourceInstance.IncarnationID {
		t.Fatalf("migration changed instance incarnation: source=%+v found=%v err=%v target=%+v found=%v err=%v", sourceInstance, sourceFound, sourceErr, targetInstance, targetFound, targetErr)
	}

	// Verify settings, entry modes, bindings and replay records together.
	for _, rowSet := range []struct {
		name, order    string
		source, target any
	}{
		{"settings", "instance_id", &[]PluginPolicySettingsRow{}, &[]PluginPolicySettingsRow{}},
		{"entry modes", "instance_id, node_id, kind, entry_id", &[]PluginPolicyEntryModeRow{}, &[]PluginPolicyEntryModeRow{}},
		{"bindings", "instance_id, source_id", &[]PluginDatasetConsumptionRow{}, &[]PluginDatasetConsumptionRow{}},
		{"operations", "id", &[]PluginConsumptionOperationRow{}, &[]PluginConsumptionOperationRow{}},
	} {
		if err := source.db.Order(rowSet.order).Find(rowSet.source).Error; err != nil {
			t.Fatal(err)
		}
		if err := target.db.Order(rowSet.order).Find(rowSet.target).Error; err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(rowSet.source, rowSet.target) {
			t.Errorf("migration changed %s: source=%+v target=%+v", rowSet.name, rowSet.source, rowSet.target)
		}
		if reflect.ValueOf(rowSet.target).Elem().Len() == 0 {
			t.Errorf("no %s records migrated", rowSet.name)
		}
	}
}

// These tests use the Store mutation boundaries and SDK-valid records. Service
// ownership checks and publication transaction coverage belong to service tests.
func consumptionStoreInstance(t *testing.T, store *GormStore, pluginID string, policyFace bool, targets string) PluginInstanceRow {
	t.Helper()
	now := time.Now().UTC()
	if err := store.UpsertBuiltinResourceGroup(t.Context(), ResourceGroupRow{ID: "default", Name: "Default", Builtin: true, CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	runtime := sdk.Runtime{Kind: sdk.RuntimeRPCService, ABI: sdk.RPCABIV1, HostScope: sdk.HostScopeAgent, Entry: "plugin"}
	rpcPath := "artifacts/" + goruntime.GOOS + "-" + goruntime.GOARCH + "/plugin"
	executable := "/usr/bin/true"
	if goruntime.GOOS == "windows" {
		executable = filepath.Join(os.Getenv("SystemRoot"), "System32", "where.exe")
		rpcPath += ".exe"
	}
	if policyFace {
		runtime.HostScope, runtime.PolicyKind = sdk.HostScopeControlPlane, "ip"
		runtime.Policy = &sdk.RuntimePolicy{Kind: sdk.RuntimeWASMPolicy, ABI: sdk.PolicyABIV1, HostScope: sdk.HostScopeAgent, Entry: "artifacts/policy.wasm",
			ResourceBudget: sdk.ResourceBudget{TimeoutMS: 2, MemoryBytes: 1 << 20, Concurrency: 1, InputBytes: 4096, OutputBytes: 4096},
			FailurePolicy:  sdk.FailurePolicy{OnError: "fail-closed", OnBudget: "fail-closed", Restart: "never", CoreFallback: "preserve"}}
	}
	metadata := map[string]string{}
	if policyFace {
		metadata[sdk.PolicyModeHandlingMetadataKey] = string(sdk.PolicyModeHandlingRaw)
	}
	rpc, err := os.ReadFile(executable)
	if err != nil {
		t.Fatal(err)
	}
	rpcSum := sha256.Sum256(rpc)
	manifest := sdk.Manifest{SchemaVersion: 1, ID: pluginID, Name: pluginID, Version: "1.0.0", Runtime: runtime, Metadata: metadata,
		Compatibility: sdk.Compatibility{Host: ">=1.0.0 <2.0.0", Agent: ">=1.0.0 <2.0.0"}, ConfigSchema: plugins.ConfigSchemaFile,
		Cleanup:         sdk.CleanupPolicy{Instances: "delete", Config: "delete", OwnedData: "delete", Grants: "delete", SharedRefs: "retain", AuditEvents: "retain"},
		Artifacts:       []sdk.Artifact{{Path: rpcPath, SHA256: hex.EncodeToString(rpcSum[:]), Size: int64(len(rpc)), Mode: "executable", GOOS: goruntime.GOOS, GOARCH: goruntime.GOARCH}},
		ExtensionPoints: []string{sdk.ExtensionL4Accept}, ResourceBudget: sdk.ResourceBudget{TimeoutMS: 1000, MemoryBytes: 1 << 20, Concurrency: 1, InputBytes: 4096, OutputBytes: 4096, CPUMillis: 100, Restarts: 1},
		FailurePolicy: sdk.FailurePolicy{OnError: "fail-closed", OnBudget: "fail-closed", Restart: "never", CoreFallback: "preserve"}, Signature: sdk.Signature{Algorithm: "ed25519", KeyID: "fixture", File: plugins.PackageSignatureFile}}
	wasm := compatfixture.PolicyV1GuestWASM()
	if policyFace {
		wasmSum := sha256.Sum256(wasm)
		manifest.Artifacts = append(manifest.Artifacts, sdk.Artifact{Path: runtime.Policy.Entry, SHA256: hex.EncodeToString(wasmSum[:]), Size: int64(len(wasm)), Mode: "wasm"})
		manifest.ExtensionPoints = append(manifest.ExtensionPoints, sdk.ExtensionUIRoute, sdk.ExtensionHTTPRequest)
		manifest.UIRouteID = pluginID
	}
	manifestJSON, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	packageRoot := t.TempDir()
	if err := os.MkdirAll(filepath.Join(packageRoot, "artifacts"), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string][]byte{plugins.PackageManifestFile: manifestJSON, plugins.ConfigSchemaFile: []byte(`{"type":"object"}`), rpcPath: rpc} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(packageRoot, name)), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(packageRoot, name), content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if policyFace {
		if err := os.WriteFile(filepath.Join(packageRoot, runtime.Policy.Entry), wasm, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	digest, err := plugins.ComputePackageDigest(packageRoot)
	if err != nil {
		t.Fatal(err)
	}
	seed := sha256.Sum256([]byte("policy-consumption-storage-test-only-signing-key"))
	key := ed25519.NewKeyFromSeed(seed[:])
	publicKey := base64.StdEncoding.EncodeToString(key.Public().(ed25519.PublicKey))
	fingerprint, err := marketplace.SourceSignerFingerprint(publicKey)
	if err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{plugins.PackageDigestFile: digest + "\n", plugins.PackageSignatureFile: base64.StdEncoding.EncodeToString(ed25519.Sign(key, []byte(digest))) + "\n"} {
		if err := os.WriteFile(filepath.Join(packageRoot, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	trust := marketplace.SignatureTrust{SourceID: "fixture", SourceKind: "custom", KeyID: "fixture", PublicKey: publicKey, Fingerprint: fingerprint}
	validator, err := marketplace.ValidatorForSignatureTrust(trust)
	if err != nil {
		t.Fatal(err)
	}
	validated, err := validator.ValidatePackageIntegrity(packageRoot, plugins.PackageExpectation{SHA256: digest, SignatureKeyID: "fixture"})
	if err != nil {
		t.Fatal(err)
	}
	cachePath, err := marketplace.ImportVerifiedPackage(filepath.Join(store.dataRoot, "plugins", "packages"), validated, validator, trust)
	if err != nil {
		t.Fatal(err)
	}
	pkg, artifacts, err := ProjectPluginPackage(PluginPackageRow{Digest: digest, PluginID: pluginID, Version: "1.0.0", SourceID: trust.SourceID, SourceKind: trust.SourceKind, SignatureKeyID: "fixture", SignaturePublicKey: publicKey, SignatureFingerprint: fingerprint, SignatureVerdict: "verified", ManifestJSON: string(manifestJSON), ConfigSchemaJSON: `{"type":"object"}`, VerifiedAt: now}, manifest)
	if err != nil {
		t.Fatal(err)
	}
	pkg.CachePath = cachePath
	installed := InstalledPluginRow{PluginID: pluginID, ActivePackageDigest: digest, ActivePackageIdentity: pkg.Identity, ActiveSourceID: trust.SourceID, ActiveSourceKind: trust.SourceKind, ActiveSignatureKeyID: pkg.SignatureKeyID, ActiveSignaturePublicKey: publicKey, ActiveSignatureFingerprint: pkg.SignatureFingerprint, RuntimeKind: runtime.Kind, RuntimeABI: runtime.ABI, HostScope: runtime.HostScope, DesiredLifecycle: "enabled", CurrentLifecycle: "active", CleanupPolicyJSON: `{}`, StateVersion: 1, InstalledAt: now, UpdatedAt: now}
	operation := pluginTargetNormalizationOperation("install-"+pluginID, pluginID, "", "succeeded", now)
	operation.Kind = "install"
	if err := store.InstallPlugin(t.Context(), PluginInstallTransaction{Package: pkg, Artifacts: artifacts, Installed: installed, Operation: operation, Audit: AuditEventRow{ID: operation.ID, ActorID: "admin", Action: "plugin.install", TargetKind: "plugin", TargetID: pluginID, Result: "success", MetadataJSON: `{}`, CreatedAt: now}}); err != nil {
		t.Fatal(err)
	}
	instance := pluginTargetNormalizationInstance("instance-"+pluginID, pluginID, now)
	instance.StateVersion, instance.TargetJSON = 0, targets
	consumptionStoreTargets(t, store, &instance, targets)
	return instance
}

func consumptionStoreTargets(t *testing.T, store *GormStore, instance *PluginInstanceRow, targets string) {
	t.Helper()
	instance.TargetJSON = targets
	if instance.StateVersion != 0 {
		instance.ConfigVersion++
	}
	op := pluginTargetNormalizationOperation(fmt.Sprintf("configure-%s-%d", instance.ID, instance.ConfigVersion), instance.PluginID, instance.ID, "succeeded", time.Now().UTC())
	installed, found, err := store.GetInstalledPlugin(t.Context(), instance.PluginID)
	if err != nil || !found {
		t.Fatalf("installed plugin unavailable: %+v %v", installed, err)
	}
	if err := store.ApplyPluginMutation(t.Context(), PluginMutation{PluginID: instance.PluginID, Installed: &installed, ExpectedStateVersion: installed.StateVersion, ReplaceInstance: instance, ExpectedInstanceVersion: instance.StateVersion, Operation: op, Audit: AuditEventRow{ID: op.ID, ActorID: "admin", Action: "plugin.configure", TargetKind: "plugin", TargetID: instance.PluginID, Result: "success", MetadataJSON: `{}`, CreatedAt: op.CreatedAt}}); err != nil {
		t.Fatal(err)
	}
	got, found, err := store.GetPluginInstance(t.Context(), instance.ID)
	if err != nil || !found {
		t.Fatalf("stored instance unavailable: %+v %v", got, err)
	}
	*instance = got
}

func consumptionWritableCache(t *testing.T, store *GormStore) {
	t.Helper()
	// No package processes run in this Store test. Use the cache owner's
	// teardown for the test-owned root, including Windows immutable ACLs.
	t.Cleanup(func() {
		root := filepath.Join(store.dataRoot, "plugins", "packages")
		if _, err := os.Stat(root); errors.Is(err, os.ErrNotExist) {
			return
		}
		if err := marketplace.DiscardVerifiedCacheRoot(root); err != nil {
			t.Errorf("discard fixture cache: %v", err)
		}
	})
}

func consumptionStoreDataset(t *testing.T, store *GormStore, prefix string) DatasetVersionRow {
	t.Helper()
	source := sdk.DatasetSource{ID: "regions", Name: "Regions", Format: sdk.DatasetFormatCIDR}
	encodedSource, _ := json.Marshal(source)
	if err := store.PutDatasetSource(t.Context(), DatasetSourceRow{ID: source.ID, ResourceGroupID: "default", SourceJSON: string(encodedSource), RetrievalJSON: `{}`}); err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(datasets.CIDRDocument{Schema: datasets.CIDRSchema, Classifications: []datasets.CIDRClassification{{Name: "cn-44", Kind: sdk.DatasetClassificationRegion, DisplayName: "广东省", CIDRs: []string{prefix}}}})
	sum := sha256.Sum256(data)
	index, err := datasets.Compile(t.Context(), datasets.Input{Source: source, Revision: prefix, FetchedAt: "2026-09-05T00:00:00Z", ExpectedDigest: "sha256:" + hex.EncodeToString(sum[:]), Data: data}, datasets.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := index.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	row, err := store.StoreDatasetVersion(t.Context(), index.Version(), encoded)
	if err != nil {
		t.Fatal(err)
	}
	return row
}

func consumptionStoreBind(t *testing.T, store *GormStore, instance, digest string, revision uint64, targets sdk.ExecutionTargetSelection) PluginConsumptionOperationRow {
	t.Helper()
	request := sdk.DatasetBindingRequest{Action: sdk.DatasetBindingBind, OperationID: fmt.Sprintf("binding-%s-%d", instance, revision), InstanceID: instance, SourceID: "regions", ExpectedRevision: revision - 1, Targets: targets}
	if revision > 1 {
		request.Action = sdk.DatasetBindingReplace
	}
	row := PluginDatasetConsumptionRow{InstanceID: instance, SourceID: "regions", Revision: revision}
	response := sdk.DatasetBindingResponse{OperationID: request.OperationID, InstanceID: instance, SourceID: "regions", Revision: revision, Targets: []sdk.DatasetBindingTargetStatus{}}
	if digest == "" {
		request.Action = sdk.DatasetBindingUnbind
	} else {
		request.Spec = &sdk.DatasetBindingSpec{VersionDigest: digest, Classifications: []sdk.DatasetClassification{{Name: "cn-44", Kind: sdk.DatasetClassificationRegion}}}
		response.Desired = &sdk.DatasetBindingRecord{InstanceID: instance, SourceID: "regions", Revision: revision, Targets: targets, Spec: *request.Spec}
		encoded, err := json.Marshal(response.Desired)
		if err != nil {
			t.Fatal(err)
		}
		row.RecordJSON = string(encoded)
	}
	requestDigest, err := sdk.DatasetBindingRequestDigest(request)
	if err != nil {
		t.Fatal(err)
	}
	op := PluginConsumptionOperationRow{ID: request.OperationID, Kind: sdk.HostRuntimeDatasetBinding, RequestDigest: requestDigest, ResourceGroupID: "default"}
	if err := store.SecurityTransaction(t.Context(), func(tx *GormStore) error {
		if err := tx.PutPluginDatasetConsumption(t.Context(), row); err != nil {
			return err
		}
		previous, err := tx.ListInstanceDatasetBindings(t.Context(), instance, "regions")
		if err != nil {
			return err
		}
		for _, old := range previous {
			if err := tx.RemoveDatasetBinding(t.Context(), "regions", old.AgentID, instance); err != nil {
				return err
			}
		}
		nodes, err := tx.ListAgents(t.Context())
		if err != nil {
			return err
		}
		candidates := map[string]bool{tx.LocalAgentID(): true}
		for _, node := range nodes {
			candidates[node.ID] = true
		}
		selected := []string{}
		for node := range candidates {
			bindings, err := tx.ResolveDatasetBindings(t.Context(), node)
			if err != nil {
				return err
			}
			for _, binding := range bindings {
				if binding.InstanceID != instance || binding.SourceID != "regions" {
					continue
				}
				binding.Revision = int64(revision)
				if err := tx.PutDatasetBinding(t.Context(), binding); err != nil {
					return err
				}
				selected = append(selected, node)
				response.Targets = append(response.Targets, sdk.DatasetBindingTargetStatus{AgentID: node, State: "pending", Desired: request.Spec})
			}
		}
		sort.Strings(selected)
		if err := response.ValidateFor(request); err != nil {
			return err
		}
		encoded, err := json.Marshal(response)
		if err != nil {
			return err
		}
		resolved, err := json.Marshal(selected)
		if err != nil {
			return err
		}
		op.ResponseJSON, op.TargetsJSON = string(encoded), string(resolved)
		return tx.PutPluginConsumptionOperation(t.Context(), op)
	}); err != nil {
		t.Fatal(err)
	}
	persisted, err := store.GetPluginDatasetConsumption(t.Context(), instance, "regions")
	if err != nil || persisted != row {
		t.Fatalf("binding write changed its revision or logical intent: %+v err=%v", persisted, err)
	}
	if persisted.RecordJSON != "" {
		var record sdk.DatasetBindingRecord
		if err := json.Unmarshal([]byte(persisted.RecordJSON), &record); err != nil || record.Validate() != nil || record.Revision != persisted.Revision {
			t.Fatalf("record and row revisions diverged: %+v row=%+v err=%v", record, persisted, err)
		}
	}
	return op
}
