//go:build !fast && !integration

package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/datasets"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/pluginhost"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/plugins"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	sdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

func newWAFTransferFixture(t *testing.T, enabled bool) (*PluginService, *storage.GormStore) {
	t.Helper()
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
	installConsumptionFixture(t, root, store, "ip-policy", "legacy-ip", enabled)
	if err := store.PutPluginInstanceConfigJSON(ctx, "legacy-ip", json.RawMessage(`{"schema":"sakullla.ip-policy/v1","default_action":"allow","rules":["203.0.113.0/24"]}`)); err != nil {
		t.Fatal(err)
	}
	if err := store.PutPluginPolicySettings(ctx, storage.PluginPolicySettingsRow{InstanceID: "legacy-ip", Revision: 8, DefaultMode: string(sdk.PolicyModeEnforce)}); err != nil {
		t.Fatal(err)
	}
	manager, _ := installConsumptionFixture(t, root, store, "waf", "waf-default", false)
	manager.plugins.SetControlPlanePlatform("linux-amd64")
	return manager.plugins, store
}

func TestWAFUpgradeUsesConfirmedCandidateGrants(t *testing.T) {
	manager, _ := newPolicyConsumptionFixtureFor(t, "waf", "waf-default")
	service := manager.plugins
	service.SetControlPlanePlatform("linux-amd64")
	store := manager.datasets.store
	ctx := WithSystemMutationPrincipal(t.Context(), "system:waf-upgrade")
	active := mustInstalledPlugin(t, store, "waf")
	old, found, err := store.GetPluginPackageByIdentity(ctx, active.ActivePackageIdentity)
	if err != nil || !found {
		t.Fatal("missing installed WAF", err)
	}
	var manifest plugins.Manifest
	if err := json.Unmarshal([]byte(old.ManifestJSON), &manifest); err != nil {
		t.Fatal(err)
	}
	manifest.Version = "2.0.0"
	manifest.Permissions = append(manifest.Permissions, plugins.Permission{Name: "event.emit"})
	wasm, rpc, path, key, lock, data := loadPolicyConsumptionStaticAssets(t)
	root := filepath.Dir(filepath.Dir(service.cacheRoot))
	_, _, candidate := signedPolicyConsumptionPackage(t, store, root, service.cacheRoot, manifest, path, rpc, wasm, key, lock, data, old.VerifiedAt)
	req := PluginUpgradeRequest{PluginID: "waf", Package: candidate, ActorID: "admin"}
	if _, err := service.UpgradeMutation(ctx, req); !errors.Is(err, ErrPluginPermissionConfirmation) {
		t.Fatalf("unconfirmed new grant: got %v, want permission confirmation", err)
	}
	assertActive := func(digest string, upgraded bool) {
		t.Helper()
		policies, err := store.LoadAgentPluginPolicies(ctx, "local")
		if err != nil || len(policies) != 2 {
			t.Fatal("committed policies", len(policies), err)
		}
		for _, policy := range policies {
			stage := policy.Stages[0]
			if stage.PackageDigest != digest || !slices.Contains(stage.GrantedScopes, "http.inspect") || slices.Contains(stage.GrantedScopes, "event.emit") != upgraded {
				t.Fatalf("unexpected active %s grants %v for %s", stage.Kind, stage.GrantedScopes, stage.PackageDigest)
			}
		}
	}
	assertActive(old.Digest, false)
	req.ConfirmedPermissions = normalizedPermissions(manifest.Permissions)
	for _, applied := range []bool{false, true} {
		if _, err := service.UpgradeMutation(ctx, req); err != nil {
			t.Fatal("stage WAF upgrade", err)
		}
		pending := mustInstalledPlugin(t, store, "waf")
		if pending.ActivePackageIdentity != old.Identity || pending.StagedPackageDigest != candidate.Package.Digest || pending.PendingOperationID == "" {
			t.Fatal("upgrade must keep the original WAF active until promotion")
		}
		assertActive(old.Digest, false)
		intent, err := store.LoadAgentIntentSnapshot(ctx, "local", storage.AgentSnapshotInput{})
		if err != nil || len(intent.PluginPolicies) != 2 {
			t.Fatal("staged policies", len(intent.PluginPolicies), err)
		}
		for _, policy := range intent.PluginPolicies {
			stage := policy.Stages[0]
			if stage.PackageDigest != candidate.Package.Digest || !slices.Contains(stage.GrantedScopes, "event.emit") {
				t.Fatalf("unexpected staged %s grants %v for %s", stage.Kind, stage.GrantedScopes, stage.PackageDigest)
			}
		}
		_, err = service.CompleteUpgrade(ctx, PluginApplyResult{
			PluginID: "waf", OperationID: pending.PendingOperationID, ActorID: "admin", Applied: applied,
			TargetDigest: pending.PendingTargetDigest, TargetRevision: pending.PendingRevision, AgentResults: map[string]any{},
		})
		if err != nil {
			t.Fatal("finish WAF upgrade", applied, err)
		}
		if row := mustInstalledPlugin(t, store, "waf"); row.PendingOperationID != "" || row.StagedPackageDigest != "" {
			t.Fatal("WAF upgrade left a pending operation")
		}
		if applied {
			assertActive(candidate.Package.Digest, true)
		} else {
			assertActive(old.Digest, false)
		}
	}
}

func TestWAFAdoptsOldIPOnlyAfterSuccess(t *testing.T) {
	service, store := newWAFTransferFixture(t, true)
	ctx := t.Context()
	const saved = `{"id":"legacy-ip","overlay":{"rules":["192.0.2.90"]},"overlay_format":"legacy-ip","legacy_policy_id":"legacy-ip"}`
	if err := store.SeedHTTPRuleServices(ctx, "local", []storage.HTTPRuleRow{testHTTPWAFRuleRow(1, "local", saved)}); err != nil {
		t.Fatal(err)
	}
	if err := store.SeedL4RuleServices(ctx, "local", []storage.L4RuleRow{{ID: 2, AgentID: "local", Enabled: true, Protocol: "tcp", ListenHost: "127.0.0.1", ListenPort: 4747, BackendsJSON: `[{"host":"127.0.0.1","port":8080}]`, PolicyRefJSON: `{"id":"legacy-ip"}`}}); err != nil {
		t.Fatal(err)
	}
	rule, found, err := store.GetL4Rule(ctx, "local", 2)
	if err != nil || !found || rule.EntryToken == "" {
		t.Fatal(rule, err)
	}
	override := storage.PluginPolicyEntryModeRow{InstanceID: "legacy-ip", NodeID: "local", Kind: sdk.PolicyEntryTCP, EntryID: "2", EntryToken: rule.EntryToken, Mode: string(sdk.PolicyModeEnforce), OverlayJSON: `{"rules":["198.51.100.1"]}`}
	if err := store.PutPluginPolicyEntryMode(ctx, override, false); err != nil {
		t.Fatal(err)
	}

	start := func() storage.InstalledPluginRow {
		t.Helper()
		installed, err := service.Enable(ctx, "waf", "admin")
		if err != nil || installed.PendingOperationID == "" {
			t.Fatal("stage", err)
		}
		return installed
	}
	finish := func(row storage.InstalledPluginRow, ok bool) {
		t.Helper()
		_, err := service.CompleteLifecycleApply(ctx, PluginApplyResult{PluginID: "waf", ActorID: "admin", OperationID: row.PendingOperationID, TargetRevision: row.PendingRevision, TargetDigest: row.PendingTargetDigest, Applied: ok, AgentResults: map[string]any{}})
		if err != nil {
			t.Fatal("finish", ok, err)
		}
	}
	assertSnapshot := func(owner string) {
		t.Helper()
		snapshot, err := store.LoadLocalSnapshot(ctx, "local")
		if err != nil {
			t.Fatal("snapshot", owner, err)
		}
		if len(snapshot.Rules) != 1 || len(snapshot.L4Rules) != 1 {
			t.Fatalf("lost an entry with %s: HTTP=%d L4=%d", owner, len(snapshot.Rules), len(snapshot.L4Rules))
		}
		for _, rule := range []*storage.PolicyRef{snapshot.Rules[0].PolicyRef, snapshot.L4Rules[0].PolicyRef} {
			if rule == nil || len(rule.StageModes) != 1 || rule.StageModes[0].Stage.PolicyID != owner || *rule.StageModes[0].Snapshot.Settings.DefaultMode != sdk.PolicyModeEnforce {
				t.Fatalf("wrong %s policy identity or mode: %+v", owner, rule)
			}
		}
		if !bytes.Contains(snapshot.Rules[0].PolicyRef.Overlay, []byte("192.0.2.90")) || !bytes.Contains(snapshot.L4Rules[0].PolicyRef.Overlay, []byte("198.51.100.1")) ||
			*snapshot.L4Rules[0].PolicyRef.StageModes[0].Snapshot.Settings.EntryMode != sdk.PolicyModeEnforce {
			t.Fatalf("lost IP overlays or mode, owner=%s", owner)
		}
		for _, policy := range snapshot.PluginPolicies {
			for _, stage := range policy.Stages {
				if stage.Kind == "ip" && (stage.InstanceID != owner || !strings.Contains(string(stage.Config), "203.0.113.0/24")) {
					t.Fatalf("unexpected IP stage %s/%s", stage.InstanceID, stage.Config)
				}
			}
		}
	}
	assertSnapshot("legacy-ip")
	first := start()
	if err := store.PutPluginInstanceConfigJSON(ctx, "legacy-ip", json.RawMessage(`{}`)); err == nil {
		t.Fatal("stale edit accepted while transferring")
	}
	assertSnapshot("waf-default")
	active, err := store.LoadAgentPluginPolicies(ctx, "local")
	if err != nil || len(active) != 1 || active[0].Stages[0].InstanceID != "legacy-ip" {
		t.Fatal("old generation lost while applying", err, len(active))
	}
	finish(first, false)
	assertSnapshot("legacy-ip")
	second := start()
	assertSnapshot("waf-default")
	finish(second, true)
	runtime := &ipTransferRuntime{live: true}
	reconciler := &PluginLifecycleReconciler{plugins: service, runtime: runtime}
	op := storage.PluginOperationRow{ID: second.PendingOperationID, PluginID: "waf"}
	if err := reconciler.finishWAFIPTransfer(ctx, op, false, nil); err != nil || !runtime.live {
		t.Fatal("retired before promotion", err)
	}
	if err := reconciler.finishWAFIPTransfer(ctx, op, true, nil); err != nil || runtime.live {
		t.Fatal("old IP process left alive", err)
	}
	if ok, err := service.IntegratedWAFUI(ctx); err != nil || !ok {
		t.Fatal("old bookmarks not redirected", err)
	}
	assertSnapshot("waf-default")
	if _, found, err := store.GetInstalledPlugin(ctx, "ip-policy"); err != nil || found {
		t.Fatal("duplicate registration", err)
	}
	dst, _, err := store.GetPluginInstance(ctx, "waf-default")
	if err != nil || !strings.Contains(dst.ConfigJSON, "203.0.113.0/24") {
		t.Fatal("missing adopted config", err, dst.ConfigJSON)
	}
	if config, retired, err := dst.WAFRuntimeConfig(second.PendingOperationID, dst.ConfigJSON); err != nil || config != dst.ConfigJSON || retired != "legacy-ip" {
		t.Fatal("retirement", retired, err)
	}
	old, found, err := store.GetPluginInstance(ctx, "legacy-ip")
	if err != nil || !found || old.DesiredEnabled || !strings.Contains(old.ConfigJSON, "203.0.113.0/24") {
		t.Fatal("old configuration not retained", err)
	}
	settings, err := store.GetPluginPolicySettings(ctx, "waf-default")
	if err != nil || settings.Revision != 8 || settings.DefaultMode != string(sdk.PolicyModeEnforce) {
		t.Fatal("legacy mode", settings, err)
	}
	modes, err := store.ListPluginPolicyEntryModes(ctx, "waf-default")
	if err != nil || len(modes) != 1 || modes[0].EntryToken != rule.EntryToken {
		t.Fatal("entry incarnation lost", modes, err)
	}
	ref := &storage.PolicyRef{ID: "legacy-ip", OverlayFormat: sdk.PolicyOverlayFormatLegacyIP, LegacyPolicyID: "legacy-ip", Overlay: json.RawMessage(`{"rules":["192.0.2.90"]}`)}
	if err := validateRulePolicyReference(ctx, store, "local", ref, policyExtensionHTTP); err != nil {
		t.Fatal("could not save old binding", err)
	}
}

func TestWAFAdoptionRefusesExistingDestination(t *testing.T) {
	service, store := newWAFTransferFixture(t, true)
	ctx := t.Context()
	if err := store.PutPluginPolicySettings(ctx, storage.PluginPolicySettingsRow{InstanceID: "waf-default", Revision: 4, DefaultMode: "observe"}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Enable(ctx, "waf", "admin"); err == nil {
		t.Fatal("lost existing WAF settings")
	}
	if old, found, err := store.GetInstalledPlugin(ctx, "ip-policy"); err != nil || !found || old.CurrentLifecycle != "active" {
		t.Fatal("old policy unavailable", err)
	}
	if waf, found, err := store.GetInstalledPlugin(ctx, "waf"); err != nil || !found || waf.PendingOperationID != "" || waf.DesiredLifecycle != "disabled" {
		t.Fatal("partial activation", err)
	}
}

func TestWAFAdoptsDatasetWithoutLosingTargets(t *testing.T) {
	service, store := newWAFTransferFixture(t, true)
	ctx := t.Context()
	data := NewDatasetService(service.cfg, store)
	defer data.Close()
	auth := DatasetAuthorization{Administrator: true, Manage: true, ActorID: "admin", ResourceGroupID: "default"}
	source := sdk.DatasetSource{ID: "region", Name: "Region", Format: sdk.DatasetFormatCIDR}
	if err := data.PutSource(ctx, auth, source, DatasetRetrieval{}); err != nil {
		t.Fatal(err)
	}
	document, err := json.Marshal(datasets.CIDRDocument{Schema: datasets.CIDRSchema, Classifications: []datasets.CIDRClassification{{Name: "test", Kind: sdk.DatasetClassificationRegion, CIDRs: []string{"192.0.2.0/24"}}}})
	if err != nil {
		t.Fatal(err)
	}
	uploaded, err := data.Upload(ctx, auth, source.ID, bytes.NewReader(document))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := data.Control(ctx, auth, sdk.DatasetControlRequest{Action: sdk.DatasetControlImport, SourceID: source.ID, Candidate: &sdk.DatasetImportCandidate{Revision: "ip-transfer-fixture", ExpectedDigest: uploaded, ArtifactDigest: uploaded}}); err != nil {
		t.Fatal(err)
	}
	versions, err := store.ListDatasetVersions(ctx, source.ID)
	if err != nil || len(versions) != 1 {
		t.Fatal(err)
	}
	digest := versions[0].Digest
	spec := sdk.DatasetBindingSpec{VersionDigest: digest, Classifications: []sdk.DatasetClassification{{Name: "test", Kind: sdk.DatasetClassificationRegion}}}
	record := sdk.DatasetBindingRecord{InstanceID: "legacy-ip", SourceID: "region", Revision: 7, Targets: sdk.ExecutionTargetSelection{Mode: sdk.ExecutionTargetsSubset, AgentIDs: []string{"local"}}, Spec: spec}
	if err := record.Validate(); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(record)
	if err := store.PutPluginDatasetConsumption(ctx, storage.PluginDatasetConsumptionRow{InstanceID: record.InstanceID, SourceID: record.SourceID, Revision: record.Revision, RecordJSON: string(raw)}); err != nil {
		t.Fatal(err)
	}
	classes, _ := json.Marshal(spec.Classifications)
	if err := store.PutDatasetBinding(ctx, storage.DatasetBindingRow{InstanceID: record.InstanceID, AgentID: "local", SourceID: record.SourceID, VersionDigest: digest, ClassificationsJSON: string(classes), Revision: 3}); err != nil {
		t.Fatal(err)
	}
	check := func(instance string) {
		t.Helper()
		here, err := store.ResolveDatasetBindings(ctx, "local")
		if err != nil || len(here) != 1 || here[0].InstanceID != instance || here[0].VersionDigest != record.Spec.VersionDigest {
			t.Fatalf("binding on local for %s: %+v %v", instance, here, err)
		}
		elsewhere, err := store.ResolveDatasetBindings(ctx, "other")
		if err != nil || len(elsewhere) != 0 {
			t.Fatal("target selection changed", elsewhere, err)
		}
	}
	check(record.InstanceID)
	installed, err := service.Enable(ctx, "waf", "admin")
	if err != nil {
		t.Fatal(err)
	}
	check("waf-default")
	_, err = service.CompleteLifecycleApply(ctx, PluginApplyResult{PluginID: "waf", ActorID: "admin", OperationID: installed.PendingOperationID, TargetRevision: installed.PendingRevision, TargetDigest: installed.PendingTargetDigest, Applied: true, AgentResults: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	check("waf-default")
	moved, err := store.GetPluginDatasetConsumption(ctx, "waf-default", "region")
	var got sdk.DatasetBindingRecord
	if err != nil || moved.Revision != 7 || json.Unmarshal([]byte(moved.RecordJSON), &got) != nil || got.Validate() != nil || got.InstanceID != "waf-default" || got.SourceID != record.SourceID || got.Revision != 7 {
		t.Fatal("logical binding lost", moved, err)
	}
	physical, err := store.ListInstanceDatasetBindings(ctx, "waf-default", "region")
	if err != nil || len(physical) != 1 || physical[0].Revision != 3 || physical[0].VersionDigest != digest {
		t.Fatal("pinned binding lost", physical, err)
	}
}

type ipTransferRuntime struct{ live bool }

func (r *ipTransferRuntime) ActiveGeneration(instance string) (string, bool) {
	return "previous", instance == "legacy-ip" && r.live
}
func (r *ipTransferRuntime) Stop(_ context.Context, instance string) error {
	if instance == "legacy-ip" {
		r.live = false
	}
	return nil
}
func (r *ipTransferRuntime) ActivateBatch(context.Context, []pluginhost.Candidate) ([]*pluginhost.Instance, error) {
	return nil, nil
}

func TestWAFAdoptsDisabledIPWithoutStartingObservation(t *testing.T) {
	service, store := newWAFTransferFixture(t, false)
	ctx := t.Context()
	if err := store.SeedHTTPRuleServices(ctx, "local", []storage.HTTPRuleRow{testHTTPWAFRuleRow(1, "local", "")}); err != nil {
		t.Fatal(err)
	}
	if err := store.SeedL4RuleServices(ctx, "local", []storage.L4RuleRow{{ID: 2, AgentID: "local", Enabled: true, Protocol: "tcp", ListenHost: "127.0.0.1", ListenPort: 4747, BackendsJSON: `[{"host":"127.0.0.1","port":8080}]`, PolicyRefJSON: `{"id":"legacy-ip"}`}}); err != nil {
		t.Fatal(err)
	}
	assertStages := func(ipEnabled bool) {
		t.Helper()
		snapshot, err := store.LoadLocalSnapshot(ctx, "local")
		if err != nil {
			t.Fatal(err)
		}
		if len(snapshot.Rules) != 1 || len(snapshot.L4Rules) != 1 || snapshot.Rules[0].PolicyRef == nil || (snapshot.L4Rules[0].PolicyRef != nil) != ipEnabled {
			t.Fatalf("unexpected HTTP or TCP bindings, ip=%t: %+v %+v", ipEnabled, snapshot.Rules, snapshot.L4Rules)
		}
		var web, ip bool
		for _, chain := range snapshot.PluginPolicies {
			for _, stage := range chain.Stages {
				switch stage.Kind {
				case "waf":
					web = true
				case "ip":
					ip = true
					if stage.InstanceID != "waf-default" || stage.PolicySettings == nil || stage.PolicySettings.Settings.DefaultMode == nil || *stage.PolicySettings.Settings.DefaultMode != sdk.PolicyModeEnforce || !bytes.Contains(stage.Config, []byte("203.0.113.0/24")) {
						t.Fatalf("lost old rules or mode: %+v", stage)
					}
				}
			}
		}
		if !web || ip != ipEnabled {
			t.Fatalf("executing Web=%t IP=%t, expected IP=%t", web, ip, ipEnabled)
		}
	}
	staged, err := service.Enable(ctx, "waf", "admin")
	if err != nil || staged.PendingOperationID == "" {
		t.Fatal("stage", err)
	}
	assertStages(false)
	if _, err := service.CompleteLifecycleApply(ctx, PluginApplyResult{PluginID: "waf", ActorID: "admin", OperationID: staged.PendingOperationID, TargetRevision: staged.PendingRevision, TargetDigest: staged.PendingTargetDigest, Applied: true, AgentResults: map[string]any{}}); err != nil {
		t.Fatal(err)
	}
	assertStages(false)
	dest, found, err := store.GetPluginInstance(ctx, "waf-default")
	if err != nil || !found || !strings.Contains(dest.ConfigJSON, `"ip_disabled":true`) || !strings.Contains(dest.ConfigJSON, "203.0.113.0/24") {
		t.Fatal("disabled state or configuration lost", dest.ConfigJSON, err)
	}
	if err := store.PutPluginInstanceConfigJSON(ctx, dest.ID, json.RawMessage(`{"ip_disabled":false}`)); err != nil {
		t.Fatal(err)
	}
	assertStages(true)
}
