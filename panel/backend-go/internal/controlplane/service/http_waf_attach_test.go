//go:build !integration

package service

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/marketplace"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/plugins"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

func TestOfficialWAFPolicyRefFromCatalogDefaultsObserveAndPreservesExisting(t *testing.T) {
	t.Parallel()
	policies := []storage.PluginPolicy{
		{ID: "ip-chain", Stages: []storage.PolicyStage{{Kind: "ip", ExtensionPoints: []string{policyExtensionHTTP, policyExtensionL4}}}},
		{ID: "official.waf-default", Stages: []storage.PolicyStage{{Kind: "waf", ExtensionPoints: []string{policyExtensionHTTP}}}},
	}
	got := defaultOfficialWAFPolicyRef(policies, nil)
	if got == nil || got.ID != "official.waf-default" || string(got.Overlay) != `{"mode":"observe"}` {
		t.Fatalf("default ref = %+v", got)
	}
	existing := &storage.PolicyRef{ID: "custom-chain", Overlay: json.RawMessage(`{"mode":"deny"}`)}
	kept := defaultOfficialWAFPolicyRef(policies, existing)
	if kept == nil || kept.ID != "custom-chain" || string(kept.Overlay) != `{"mode":"deny"}` {
		t.Fatalf("existing ref overwritten: %+v", kept)
	}
}

func TestOfficialWAFBindingPreservesExistingServices(t *testing.T) {
	t.Parallel()
	for _, inherit := range []bool{false, true} {
		got := officialWAFBinding("official.waf-default", inherit)
		if got == nil || got.ID != "official.waf-default" || (inherit && len(got.Overlay) > 0) || (!inherit && string(got.Overlay) != `{"mode":"observe"}`) {
			t.Fatalf("inherit=%t binding=%+v", inherit, got)
		}
	}
	kept := []storage.HTTPRuleRow{{PolicyRefJSON: `{"id":"custom-chain"}`}}
	if officialWAFHTTPPolicyRefsMutate(kept, "official.waf-default", nil, true) {
		t.Fatal("non-empty reference changed")
	}
}

func TestDetachOfficialWAFPolicyRefJSONClearsMatchingIDs(t *testing.T) {
	t.Parallel()
	ids := map[string]struct{}{"official.waf-default": {}}
	cleared, changed := detachOfficialWAFPolicyRefJSON(`{"id":"official.waf-default","overlay":{"mode":"deny"}}`, ids)
	if !changed || cleared != "" {
		t.Fatalf("matching ref not detached: %q changed=%v", cleared, changed)
	}
	kept, changed := detachOfficialWAFPolicyRefJSON(`{"id":"custom-chain"}`, ids)
	if changed || kept != `{"id":"custom-chain"}` {
		t.Fatalf("foreign ref detached: %q", kept)
	}
}

func TestValidateWAFPolicyOverlay(t *testing.T) {
	t.Parallel()
	structured := json.RawMessage(`{
		"mode":"deny",
		"profile":"strict",
		"anomaly_threshold":12,
		"truncated_body_action":"observe_skip",
		"disabled_groups":["scanner-ua"],
		"rule_overrides":{"sqli-001":"observe"},
		"exclusions":[{"rule_id":"xss-002","path_prefix":"/api/rich"}],
		"rate_rules":[{"id":"rl-login","path_prefix":"/api/login","qps":5}],
		"block_response":{"status_code":403,"message":"blocked by waf"}
	}`)
	// Build a structured overlay just under the 32 KiB limit (PolicyStageOverlayMaxBytes).
	nearLimit := json.RawMessage(`{"mode":"deny","profile":"balanced","exclusions":[{"note":"` + strings.Repeat("a", 30*1024) + `"}]}`)
	if len(nearLimit) <= 16<<10 || len(nearLimit) > pluginsdk.PolicyStageOverlayMaxBytes {
		t.Fatalf("unexpected nearLimit size %d", len(nearLimit))
	}
	overLimit := json.RawMessage(`{"mode":"deny","exclusions":[{"note":"` + strings.Repeat("a", pluginsdk.PolicyStageOverlayMaxBytes) + `"}]}`)

	for _, overlay := range []json.RawMessage{
		nil,
		json.RawMessage(""),
		json.RawMessage("null"),
		json.RawMessage(`{"mode":"observe"}`),
		json.RawMessage(`{"mode":"deny"}`),
		json.RawMessage(`{"profile":"relaxed","anomaly_threshold":20}`),
		structured,
		nearLimit,
	} {
		if err := validateWAFPolicyOverlay(overlay); err != nil {
			t.Fatalf("valid overlay (len=%d) error = %v", len(overlay), err)
		}
	}
	for _, overlay := range []json.RawMessage{
		json.RawMessage(`{}`),
		json.RawMessage(`{"mode":"block"}`),
		json.RawMessage(`{"mode":"deny","extra":true}`),
		json.RawMessage(`{"profile":"paranoid"}`),
		json.RawMessage(`{"anomaly_threshold":0}`),
		json.RawMessage(`{"anomaly_threshold":100001}`),
		json.RawMessage(`{"truncated_body_action":"drop"}`),
		json.RawMessage(`{"disabled_groups":"sqli"}`),
		json.RawMessage(`{"exclusions":["not-an-object"]}`),
		json.RawMessage(`{"rate_rules":["not-an-object"]}`),
		json.RawMessage(`{"block_response":"not-an-object"}`),
		json.RawMessage(`{"mode":"deny","mode":"observe"}`),
		json.RawMessage(`[]`),
		json.RawMessage(`not-json`),
		overLimit,
	} {
		if err := validateWAFPolicyOverlay(overlay); err == nil || !errors.Is(err, ErrInvalidArgument) {
			t.Fatalf("invalid overlay (len=%d) error = %v", len(overlay), err)
		}
	}
}

func TestApplyDefaultOfficialWAFPolicyRefUsesCatalogObserve(t *testing.T) {
	t.Parallel()
	store := staticWAFPolicyCatalogStore{policies: []storage.PluginPolicy{{
		ID:     "official.waf-default",
		Stages: []storage.PolicyStage{{Kind: "waf", ExtensionPoints: []string{policyExtensionHTTP}}},
	}}}
	got, err := applyDefaultOfficialWAFPolicyRef(t.Context(), store, "local", nil)
	if err != nil || got == nil || got.ID != "official.waf-default" || string(got.Overlay) != `{"mode":"observe"}` {
		t.Fatalf("default ref = %+v err=%v", got, err)
	}
	existing := &storage.PolicyRef{ID: "custom-chain"}
	kept, err := applyDefaultOfficialWAFPolicyRef(t.Context(), store, "local", existing)
	if err != nil || kept == nil || kept.ID != "custom-chain" {
		t.Fatalf("existing ref overwritten: %+v err=%v", kept, err)
	}
}

func TestValidateRulePolicyReferenceRejectsInvalidWAFOverlay(t *testing.T) {
	t.Parallel()
	store := staticWAFPolicyCatalogStore{policies: []storage.PluginPolicy{{
		ID: "official.waf-default",
		Stages: []storage.PolicyStage{{
			Kind: "waf", PolicyID: "official.waf-default", ExtensionPoints: []string{policyExtensionHTTP},
			ResourceBudget: storage.PolicyResourceBudget{InputBytes: 65536},
		}},
	}}}
	err := validateRulePolicyReference(t.Context(), store, "local", &storage.PolicyRef{
		ID: "official.waf-default", Overlay: json.RawMessage(`{"mode":"block"}`),
	}, policyExtensionHTTP)
	if err == nil || !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("invalid waf overlay error = %v", err)
	}
	if err := validateRulePolicyReference(t.Context(), store, "local", &storage.PolicyRef{
		ID: "official.waf-default", Overlay: json.RawMessage(`{"mode":"observe"}`),
	}, policyExtensionHTTP); err != nil {
		t.Fatalf("observe overlay error = %v", err)
	}
	structured := json.RawMessage(`{"mode":"deny","profile":"strict","anomaly_threshold":10,"exclusions":[{"note":"` + strings.Repeat("b", 28*1024) + `"}]}`)
	if err := validateRulePolicyReference(t.Context(), store, "local", &storage.PolicyRef{
		ID: "official.waf-default", Overlay: structured,
	}, policyExtensionHTTP); err != nil {
		t.Fatalf("structured 28 KiB overlay error = %v", err)
	}
	overLimit := json.RawMessage(`{"mode":"deny","exclusions":[{"note":"` + strings.Repeat("b", pluginsdk.PolicyStageOverlayMaxBytes) + `"}]}`)
	if err := validateRulePolicyReference(t.Context(), store, "local", &storage.PolicyRef{
		ID: "official.waf-default", Overlay: overLimit,
	}, policyExtensionHTTP); err == nil || !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("over-limit waf overlay error = %v, want ErrInvalidArgument", err)
	}
}

func TestOfficialDualFaceWAFRequiresControlPlaneUIAndAgentPolicy(t *testing.T) {
	t.Parallel()
	dual := plugins.Manifest{Runtime: pluginsdk.Runtime{
		Kind: pluginsdk.RuntimeRPCService, ABI: pluginsdk.RPCABIV1,
		HostScope: pluginsdk.HostScopeControlPlane, PolicyKind: "waf",
		Policy: &pluginsdk.RuntimePolicy{
			Kind: pluginsdk.RuntimeWASMPolicy, ABI: pluginsdk.PolicyABIV1, HostScope: pluginsdk.HostScopeAgent,
			Entry: "artifacts/policy.wasm",
		},
	}}
	if !officialDualFaceWAF(dual) {
		t.Fatal("dual-face waf was not recognized")
	}
	wasmOnly := dual
	wasmOnly.Runtime.Kind = pluginsdk.RuntimeWASMPolicy
	wasmOnly.Runtime.HostScope = pluginsdk.HostScopeAgent
	wasmOnly.Runtime.Policy = nil
	if officialDualFaceWAF(wasmOnly) {
		t.Fatal("wasm-only waf was treated as dual-face")
	}
}

func TestRewriteOfficialWAFHTTPPolicyRefsAttachesAndDetaches(t *testing.T) {
	store := newHTTPWAFAttachStore(t)
	ctx := t.Context()
	if err := store.SaveAgent(ctx, storage.AgentRow{ID: "local", Name: "local"}); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveAgent(ctx, storage.AgentRow{ID: "edge-a", Name: "edge-a", CapabilitiesJSON: `["service_snapshot_v2"]`}); err != nil {
		t.Fatal(err)
	}
	empty := testHTTPWAFRuleRow(1, "local", "")
	kept := testHTTPWAFRuleRow(2, "local", `{"id":"custom-chain"}`)
	if err := store.SeedHTTPRuleServices(ctx, "local", []storage.HTTPRuleRow{empty, kept}); err != nil {
		t.Fatal(err)
	}
	if err := store.SeedHTTPRuleServices(ctx, "edge-a", []storage.HTTPRuleRow{testHTTPWAFRuleRow(3, "edge-a", "")}); err != nil {
		t.Fatal(err)
	}

	service := NewPluginService(store, t.TempDir())
	service.cfg.LocalAgentID = "local"
	if err := service.rewriteOfficialWAFHTTPPolicyRefs(ctx, officialWAFBinding("official.waf-default", false), []string{"official.waf-default"}); err != nil {
		t.Fatalf("attach error = %v", err)
	}
	local, err := store.ListHTTPRules(ctx, "local")
	if err != nil {
		t.Fatal(err)
	}
	attached := httpWAFRuleByID(t, local, 1)
	ref := parseRulePolicyRef(attached.PolicyRefJSON)
	if ref == nil || ref.ID != "official.waf-default" || string(ref.Overlay) != `{"mode":"observe"}` {
		t.Fatalf("attached rule = %+v ref=%s", attached, attached.PolicyRefJSON)
	}
	keptRow := httpWAFRuleByID(t, local, 2)
	if keptRow.PolicyRefJSON != `{"id":"custom-chain"}` {
		t.Fatalf("existing ref overwritten: %+v", keptRow)
	}
	remote, err := store.ListHTTPRules(ctx, "edge-a")
	if err != nil {
		t.Fatal(err)
	}
	remoteRef := parseRulePolicyRef(httpWAFRuleByID(t, remote, 3).PolicyRefJSON)
	if remoteRef == nil || remoteRef.ID != "official.waf-default" {
		t.Fatalf("remote attach = %+v", remote)
	}

	if err := service.rewriteOfficialWAFHTTPPolicyRefs(ctx, nil, []string{"official.waf-default"}); err != nil {
		t.Fatalf("detach error = %v", err)
	}
	local, err = store.ListHTTPRules(ctx, "local")
	if err != nil {
		t.Fatal(err)
	}
	if parseRulePolicyRef(httpWAFRuleByID(t, local, 1).PolicyRefJSON) != nil {
		t.Fatalf("dangling ref after detach: %+v", local)
	}
	if httpWAFRuleByID(t, local, 2).PolicyRefJSON != `{"id":"custom-chain"}` {
		t.Fatalf("foreign ref detached: %+v", local)
	}
}

func TestRewriteOfficialWAFHTTPPolicyRefsPublishesCoordinatorSnapshots(t *testing.T) {
	store := newHTTPWAFAttachStore(t)
	ctx := t.Context()
	if err := store.SaveAgent(ctx, storage.AgentRow{ID: "local", Name: "local"}); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveAgent(ctx, storage.AgentRow{ID: "edge-a", Name: "edge-a", CapabilitiesJSON: `["service_snapshot_v2"]`}); err != nil {
		t.Fatal(err)
	}
	localEmpty := testHTTPWAFRuleRow(1, "local", "")
	localEmpty.FrontendURL = "http://app-a.example"
	localKept := testHTTPWAFRuleRow(2, "local", `{"id":"custom-chain"}`)
	localKept.FrontendURL = "http://app-b.example"
	remoteEmpty := testHTTPWAFRuleRow(3, "edge-a", "")
	remoteEmpty.FrontendURL = "http://app-c.example"
	// A stable relay-only Agent is not part of the WAF policy-ref rollout.
	// Production HTTP rules can still depend on its listener.
	if err := store.SaveAgent(ctx, storage.AgentRow{ID: "relay-only", Name: "relay-only", CapabilitiesJSON: `["service_snapshot_v2"]`}); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveRelayListeners(ctx, "relay-only", []storage.RelayListenerRow{{
		ID: 10, AgentID: "relay-only", Name: "relay", Enabled: true,
		ListenHost: "0.0.0.0", ListenPort: 18443, PublicHost: "relay.example", PublicPort: 18443,
	}}); err != nil {
		t.Fatal(err)
	}
	remoteEmpty.RelayLayersJSON = `[[10]]`
	if err := store.SeedHTTPRuleServices(ctx, "local", []storage.HTTPRuleRow{localEmpty, localKept}); err != nil {
		t.Fatal(err)
	}
	if err := store.SeedHTTPRuleServices(ctx, "edge-a", []storage.HTTPRuleRow{remoteEmpty}); err != nil {
		t.Fatal(err)
	}

	service := NewPluginService(store, t.TempDir())
	service.ConfigureRevisionMutations(config.Config{LocalAgentID: "local", EnableLocalAgent: true}, store)
	if err := service.rewriteOfficialWAFHTTPPolicyRefs(ctx, officialWAFBinding("official.waf-default", false), []string{"official.waf-default"}); err != nil {
		t.Fatalf("attach error = %v; cause = %v", err, errors.Unwrap(err))
	}

	localSnapshot := latestWAFCoordinatorSnapshot(t, store, "local")
	if localSnapshot.Revision <= 1 {
		t.Fatalf("local attach snapshot revision = %d, want above pre-mutation HTTP revision", localSnapshot.Revision)
	}
	localRule := snapshotHTTPRuleByID(t, localSnapshot, 1)
	if localRule.PolicyRef == nil || localRule.PolicyRef.ID != "official.waf-default" || string(localRule.PolicyRef.Overlay) != `{"mode":"observe"}` {
		t.Fatalf("local snapshot missing observe policy_ref: %+v", localRule.PolicyRef)
	}
	if localRule.Revision != localSnapshot.Revision {
		t.Fatalf("local HTTP revision = %d snapshot = %d", localRule.Revision, localSnapshot.Revision)
	}
	kept := snapshotHTTPRuleByID(t, localSnapshot, 2)
	if kept.PolicyRef == nil || kept.PolicyRef.ID != "custom-chain" {
		t.Fatalf("existing ref overwritten in snapshot: %+v", kept.PolicyRef)
	}

	remoteSnapshot := latestWAFCoordinatorSnapshot(t, store, "edge-a")
	if remoteSnapshot.Revision <= 1 {
		t.Fatalf("remote attach snapshot revision = %d, want above pre-mutation HTTP revision", remoteSnapshot.Revision)
	}
	remoteRule := snapshotHTTPRuleByID(t, remoteSnapshot, 3)
	if remoteRule.PolicyRef == nil || remoteRule.PolicyRef.ID != "official.waf-default" {
		t.Fatalf("remote snapshot missing policy_ref: %+v", remoteRule.PolicyRef)
	}

	attachRevision := localSnapshot.Revision
	if err := service.rewriteOfficialWAFHTTPPolicyRefs(ctx, nil, []string{"official.waf-default"}); err != nil {
		t.Fatalf("detach error = %v", err)
	}
	detached := latestWAFCoordinatorSnapshot(t, store, "local")
	if detached.Revision <= attachRevision {
		t.Fatalf("detach snapshot revision = %d, want above attach %d", detached.Revision, attachRevision)
	}
	if snapshotHTTPRuleByID(t, detached, 1).PolicyRef != nil {
		t.Fatalf("dangling ref after detach snapshot: %+v", detached.Rules)
	}
	kept = snapshotHTTPRuleByID(t, detached, 2)
	if kept.PolicyRef == nil || kept.PolicyRef.ID != "custom-chain" {
		t.Fatalf("foreign ref detached from snapshot: %+v", kept.PolicyRef)
	}
	remoteDetached := latestWAFCoordinatorSnapshot(t, store, "edge-a")
	if snapshotHTTPRuleByID(t, remoteDetached, 3).PolicyRef != nil {
		t.Fatalf("remote dangling ref after detach snapshot: %+v", remoteDetached.Rules)
	}
	for _, snapshot := range []storage.Snapshot{remoteSnapshot, remoteDetached} {
		rule := snapshotHTTPRuleByID(t, snapshot, 3)
		if len(rule.RelayLayers) != 1 || len(rule.RelayLayers[0]) != 1 || rule.RelayLayers[0][0] != 10 {
			t.Fatalf("WAF rollout changed relay routing: %+v", rule.RelayLayers)
		}
		if len(snapshot.RelayListeners) != 1 || snapshot.RelayListeners[0].AgentID != "relay-only" {
			t.Fatalf("WAF rollout lost remote listener: %+v", snapshot.RelayListeners)
		}
	}
	if pointer, found, err := store.GetAgentRevisionPointer(ctx, "relay-only"); err != nil || found {
		t.Fatalf("stable relay Agent was rolled out: %+v found=%v err=%v", pointer, found, err)
	}
}

func TestCompleteLifecycleApplyDetachesOfficialWAFHTTPPolicyRefsBeforeDisableMutation(t *testing.T) {
	fixture := newOfficialWAFDisableLifecycleFixture(t)
	ctx := t.Context()
	if _, err := fixture.service.Disable(ctx, fixture.pluginID, "admin"); err != nil {
		t.Fatalf("Disable() error = %v", err)
	}
	fixture.attachHTTPPolicyRefs(t)
	installed := mustInstalledPlugin(t, fixture.store, fixture.pluginID)
	if installed.CurrentLifecycle != "applying" || installed.PendingKind != "disable" || installed.PendingOperationID == "" {
		t.Fatalf("disable did not enter applying: %+v", installed)
	}
	policies, err := fixture.store.LoadAgentPluginPolicies(ctx, "local")
	if err != nil {
		t.Fatal(err)
	}
	if binding := defaultWAFBinding(policies); binding == nil || binding.ID != fixture.instanceID {
		t.Fatalf("catalog before disable complete = %+v", policies)
	}

	completed, err := fixture.service.CompleteLifecycleApply(ctx, PluginApplyResult{
		PluginID: fixture.pluginID, OperationID: installed.PendingOperationID,
		TargetRevision: installed.PendingRevision, TargetDigest: installed.PendingTargetDigest,
		ActorID: "admin", Applied: true, AgentResults: map[string]any{},
	})
	if err != nil {
		t.Fatalf("CompleteLifecycleApply() error = %v", err)
	}
	if completed.CurrentLifecycle != "disabled" {
		t.Fatalf("completed lifecycle = %+v", completed)
	}
	policies, err = fixture.store.LoadAgentPluginPolicies(ctx, "local")
	if err != nil {
		t.Fatal(err)
	}
	if defaultWAFBinding(policies) != nil {
		t.Fatalf("catalog after disable still has waf: %+v", policies)
	}
	local, err := fixture.store.ListHTTPRules(ctx, "local")
	if err != nil {
		t.Fatal(err)
	}
	if parseRulePolicyRef(httpWAFRuleByID(t, local, 1).PolicyRefJSON) != nil {
		t.Fatalf("dangling ref after disable complete: %+v", local)
	}
	if httpWAFRuleByID(t, local, 2).PolicyRefJSON != `{"id":"custom-chain"}` {
		t.Fatalf("foreign ref detached: %+v", local)
	}
	detached := latestWAFCoordinatorSnapshot(t, fixture.store, "local")
	if snapshotHTTPRuleByID(t, detached, 1).PolicyRef != nil {
		t.Fatalf("dangling ref after disable snapshot: %+v", detached.Rules)
	}
}

func TestCompleteLifecycleApplyFailedDisableKeepsOfficialWAFHTTPPolicyRefs(t *testing.T) {
	fixture := newOfficialWAFDisableLifecycleFixture(t)
	ctx := t.Context()
	if _, err := fixture.service.Disable(ctx, fixture.pluginID, "admin"); err != nil {
		t.Fatalf("Disable() error = %v", err)
	}
	fixture.attachHTTPPolicyRefs(t)
	installed := mustInstalledPlugin(t, fixture.store, fixture.pluginID)
	completed, err := fixture.service.CompleteLifecycleApply(ctx, PluginApplyResult{
		PluginID: fixture.pluginID, OperationID: installed.PendingOperationID,
		TargetRevision: installed.PendingRevision, TargetDigest: installed.PendingTargetDigest,
		ActorID: "admin", Applied: false, AgentResults: map[string]any{},
	})
	if err != nil {
		t.Fatalf("CompleteLifecycleApply() error = %v", err)
	}
	if completed.CurrentLifecycle != "degraded" {
		t.Fatalf("failed disable lifecycle = %+v", completed)
	}
	local, err := fixture.store.ListHTTPRules(ctx, "local")
	if err != nil {
		t.Fatal(err)
	}
	ref := parseRulePolicyRef(httpWAFRuleByID(t, local, 1).PolicyRefJSON)
	if ref == nil || ref.ID != fixture.instanceID {
		t.Fatalf("matching ref dropped on failed disable: %+v", local)
	}
}

func TestDisableMutationDetachesOfficialWAFHTTPPolicyRefsBeforeLifecycleMutation(t *testing.T) {
	fixture := newOfficialWAFDisableLifecycleFixture(t)
	ctx := t.Context()
	fixture.attachHTTPPolicyRefs(t)
	summary, err := fixture.service.DisableMutation(ctx, fixture.pluginID, "admin")
	if err != nil {
		t.Fatalf("DisableMutation() error = %v", err)
	}
	if summary.CurrentLifecycle != "applying" && summary.CurrentLifecycle != "disabled" {
		t.Fatalf("DisableMutation lifecycle = %+v", summary)
	}
	local, err := fixture.store.ListHTTPRules(ctx, "local")
	if err != nil {
		t.Fatal(err)
	}
	if parseRulePolicyRef(httpWAFRuleByID(t, local, 1).PolicyRefJSON) != nil {
		t.Fatalf("dangling ref after DisableMutation: %+v", local)
	}
	if httpWAFRuleByID(t, local, 2).PolicyRefJSON != `{"id":"custom-chain"}` {
		t.Fatalf("foreign ref detached: %+v", local)
	}
}

func writeOfficialWAFSignedPackage(t *testing.T, pluginID, version string, key ed25519.PrivateKey) string {
	t.Helper()
	root := t.TempDir()
	writeFile := func(rel, content string) {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(plugins.ConfigSchemaFile, `{"type":"object","properties":{},"additionalProperties":false}`)
	// This upgrade verifies package integrity without starting the RPC.
	// Use the same small native fixture as other lifecycle packages.
	rpcArtifact, err := readTestELFArtifact(t)
	if err != nil {
		t.Fatal(err)
	}
	rpcPath := fmt.Sprintf("artifacts/%s-%s/plugin", runtime.GOOS, runtime.GOARCH)
	if runtime.GOOS == "windows" {
		rpcPath += ".exe"
	}
	writeFile(rpcPath, string(rpcArtifact))
	rpcSum := sha256.Sum256(rpcArtifact)
	encodedWasm, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "plugin-sdk", "policy", "v1", "testdata", "compatible_guest.wasm.hex"))
	if err != nil {
		t.Fatal(err)
	}
	wasm, err := hex.DecodeString(strings.TrimSpace(string(encodedWasm)))
	if err != nil {
		t.Fatal(err)
	}
	writeFile("artifacts/policy.wasm", string(wasm))
	wasmSum := sha256.Sum256(wasm)
	manifest := fmt.Sprintf(`schema_version: 1
id: %s
version: %s
name: Official WAF
compatibility:
  host: "*"
  agent: "*"
runtime:
  kind: rpc-service
  abi: nre:rpc/v1
  host_scope: control-plane
  entry: plugin
  policy_kind: waf
  policy:
    kind: wasm-policy
    abi: nre:policy/v1
    host_scope: agent
    entry: artifacts/policy.wasm
    resource_budget:
      timeout_ms: 2
      memory_bytes: 1048576
      concurrency: 8
      input_bytes: 65536
      output_bytes: 4096
    failure_policy:
      on_error: fail-closed
      on_budget: fail-closed
      restart: never
      core_fallback: preserve
artifacts:
  - path: %s
    sha256: %s
    size: %d
    mode: executable
    goos: %s
    goarch: %s
  - path: artifacts/policy.wasm
    sha256: %s
    size: %d
    mode: wasm
extension_points:
  - ui.route
  - http.request
ui_route_id: waf
permissions:
  - name: http.inspect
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
  on_error: fail-closed
  on_budget: fail-closed
  restart: on-failure
  core_fallback: preserve
signature:
  algorithm: ed25519
  key_id: test-fixture
  file: package.sig
cleanup:
  instances: delete
  config: delete
  owned_data: delete
  grants: delete
  shared_refs: retain
  audit_events: retain
`, pluginID, version, rpcPath, hex.EncodeToString(rpcSum[:]), len(rpcArtifact), runtime.GOOS, runtime.GOARCH, hex.EncodeToString(wasmSum[:]), len(wasm))
	writeFile(plugins.PackageManifestFile, manifest)
	packageDigest, err := plugins.ComputePackageDigest(root)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(plugins.PackageDigestFile, packageDigest+"\n")
	writeFile(plugins.PackageSignatureFile, base64.StdEncoding.EncodeToString(ed25519.Sign(key, []byte(packageDigest)))+"\n")
	return root
}

func importOfficialWAFPackageCandidate(t *testing.T, cacheRoot, pkgRoot string, validator *plugins.Validator, trust marketplace.SignatureTrust) PluginPackageCandidate {
	t.Helper()
	validated, err := validator.ValidatePackage(pkgRoot, plugins.PackageExpectation{SignatureKeyID: trust.KeyID})
	if err != nil {
		t.Fatalf("ValidatePackage() error = %v", err)
	}
	cachePath, err := marketplace.ImportVerifiedPackage(cacheRoot, validated, validator, trust)
	if err != nil {
		t.Fatalf("ImportVerifiedPackage() error = %v", err)
	}
	return PluginPackageCandidate{
		Package: validated, Runtime: validated.Manifest.Runtime, Artifacts: append([]plugins.Artifact(nil), validated.Manifest.Artifacts...),
		SignatureTrust: trust, CachePath: cachePath, validator: validator,
		sourceID: trust.SourceID, sourceKind: trust.SourceKind, sourceRiskLabel: marketplace.UntrustedRiskLabel,
	}
}

func TestCompleteUpgradeAttachesOfficialWAFHTTPPolicyRefs(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite-backed WAF attach scenarios run in the full test tier")
	}
	root := t.TempDir()
	store, err := newServiceSQLiteStore(t, root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	ctx := WithSystemMutationPrincipal(t.Context(), "system:test")
	now := time.Now().UTC()
	if err := store.UpsertBuiltinResourceGroup(ctx, storage.ResourceGroupRow{ID: "default", Name: "default", Builtin: true, CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveAgent(ctx, storage.AgentRow{ID: "local", Name: "local"}); err != nil {
		t.Fatal(err)
	}
	unattached := testHTTPWAFRuleRow(1, "local", "")
	unattached.FrontendURL = "http://app-a.example"
	if err := store.SeedHTTPRuleServices(ctx, "local", []storage.HTTPRuleRow{unattached}); err != nil {
		t.Fatal(err)
	}

	cacheRoot := filepath.Join(root, "plugins", "packages")
	t.Cleanup(func() { _ = marketplace.DiscardVerifiedCacheRoot(cacheRoot) })
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	publicKey := base64.StdEncoding.EncodeToString(pub)
	fingerprint, err := marketplace.SourceSignerFingerprint(publicKey)
	if err != nil {
		t.Fatal(err)
	}
	trust := marketplace.SignatureTrust{
		SourceID: "waf-upgrade-fixture", SourceKind: marketplace.SourceKindCustom,
		KeyID: "test-fixture", PublicKey: publicKey, Fingerprint: fingerprint,
	}
	validator := plugins.NewValidator(plugins.ValidatorOptions{
		TrustedSigners:      map[string]ed25519.PublicKey{"test-fixture": pub},
		TrustedSignerPolicy: plugins.TrustedSignerPolicyExact,
	})
	svc := NewPluginService(store, cacheRoot)
	svc.validator = validator
	// This lifecycle fixture simulates an eligible Host. It never spawns the RPC process.
	svc.SetControlPlanePlatform("linux-amd64")
	svc.ConfigureRevisionMutations(config.Config{LocalAgentID: "local", EnableLocalAgent: true}, store)

	pluginID := "official.waf"
	v1 := importOfficialWAFPackageCandidate(t, cacheRoot, writeOfficialWAFSignedPackage(t, pluginID, "0.2.1", key), validator, trust)
	if _, err := svc.Install(ctx, PluginInstallRequest{Package: v1, ActorID: "admin", RiskAccepted: true, ConfirmedPermissions: []string{"http.inspect"}}); err != nil {
		t.Fatalf("Install() error = %v", err)
	}
	configured, err := svc.Configure(ctx, PluginConfigureRequest{
		PluginID: pluginID, InstanceID: "waf-default", ResourceGroupID: "default", Config: json.RawMessage(`{}`), ActorID: "admin",
	})
	if err != nil {
		t.Fatalf("Configure() error = %v", err)
	}
	installedAfterCfg := mustInstalledPlugin(t, store, pluginID)
	if _, err := svc.CompleteConfigure(ctx, PluginApplyResult{
		PluginID:       pluginID,
		InstanceID:     configured.ID,
		OperationID:    installedAfterCfg.PendingOperationID,
		TargetRevision: installedAfterCfg.PendingRevision,
		TargetDigest:   v1.Package.Digest,
		ConfigVersion:  configured.PendingVersion,
		ActorID:        "admin",
		Applied:        true,
		AgentResults:   map[string]any{"local": map[string]any{"state": "applied"}},
	}); err != nil {
		t.Fatalf("CompleteConfigure() error = %v", err)
	}
	// Simulate an enabled plugin whose prior Enable failed (degraded), leaving
	// HTTP rules unattached before a subsequent Upgrade succeeds.
	enabledStaged, err := svc.Enable(ctx, pluginID, "admin")
	if err != nil {
		t.Fatalf("Enable() error = %v", err)
	}
	if _, err := svc.CompleteLifecycleApply(ctx, PluginApplyResult{
		PluginID:       pluginID,
		InstanceID:     "waf-default",
		OperationID:    enabledStaged.PendingOperationID,
		TargetRevision: enabledStaged.PendingRevision,
		TargetDigest:   v1.Package.Digest,
		ActorID:        "admin",
		Applied:        false,
		AgentResults:   map[string]any{"control-plane-runtime": map[string]any{"state": "failed"}},
	}); err != nil {
		t.Fatalf("CompleteLifecycleApply(failed) error = %v", err)
	}

	v2 := importOfficialWAFPackageCandidate(t, cacheRoot, writeOfficialWAFSignedPackage(t, pluginID, "0.2.2", key), validator, trust)
	staged, err := svc.Upgrade(ctx, PluginUpgradeRequest{PluginID: pluginID, Package: v2, ActorID: "admin", RiskAccepted: true, ConfirmedPermissions: []string{"http.inspect"}})
	if err != nil {
		t.Fatalf("Upgrade() error = %v", err)
	}
	completed, err := svc.CompleteUpgrade(ctx, PluginApplyResult{
		PluginID:       pluginID,
		InstanceID:     "waf-default",
		OperationID:    staged.PendingOperationID,
		TargetRevision: staged.PendingRevision,
		TargetDigest:   v2.Package.Digest,
		ActorID:        "admin",
		Applied:        true,
		AgentResults:   map[string]any{"local": map[string]any{"state": "applied"}},
	})
	if err != nil {
		t.Fatalf("CompleteUpgrade() error = %v", err)
	}
	if completed.CurrentLifecycle != "active" {
		t.Fatalf("CompleteUpgrade lifecycle = %q, want active", completed.CurrentLifecycle)
	}
	local, err := store.ListHTTPRules(ctx, "local")
	if err != nil {
		t.Fatal(err)
	}
	ref := parseRulePolicyRef(httpWAFRuleByID(t, local, 1).PolicyRefJSON)
	if ref == nil || ref.ID != "waf-default" || string(ref.Overlay) != `{"mode":"observe"}` {
		t.Fatalf("expected CompleteUpgrade to attach official WAF policy_ref, got %+v", local)
	}
}

func latestWAFCoordinatorSnapshot(t *testing.T, store *storage.GormStore, agentID string) storage.Snapshot {
	t.Helper()
	pointer, found, err := store.GetAgentRevisionPointer(t.Context(), agentID)
	if err != nil || !found || pointer.DesiredRevision <= 0 {
		t.Fatalf("GetAgentRevisionPointer(%s) = %+v found=%v err=%v", agentID, pointer, found, err)
	}
	runtime, found, err := store.LoadCoordinatorRuntimeSnapshot(t.Context(), agentID, pointer.DesiredRevision)
	if err != nil || !found {
		t.Fatalf("LoadCoordinatorRuntimeSnapshot(%s/%d) found=%v err=%v", agentID, pointer.DesiredRevision, found, err)
	}
	return runtime.Snapshot
}

func snapshotHTTPRuleByID(t *testing.T, snapshot storage.Snapshot, id int) storage.HTTPRule {
	t.Helper()
	for _, rule := range snapshot.Rules {
		if rule.ID == id {
			return rule
		}
	}
	t.Fatalf("snapshot rule %d not found in %+v", id, snapshot.Rules)
	return storage.HTTPRule{}
}

type staticWAFPolicyCatalogStore struct {
	policies []storage.PluginPolicy
}

func (s staticWAFPolicyCatalogStore) LoadAgentPluginPolicies(context.Context, string) ([]storage.PluginPolicy, error) {
	return s.policies, nil
}

func httpWAFRuleByID(t *testing.T, rows []storage.HTTPRuleRow, id int) storage.HTTPRuleRow {
	t.Helper()
	for _, row := range rows {
		if row.ID == id {
			return row
		}
	}
	t.Fatalf("rule %d not found in %+v", id, rows)
	return storage.HTTPRuleRow{}
}

func testHTTPWAFRuleRow(id int, agentID, policyRefJSON string) storage.HTTPRuleRow {
	return storage.HTTPRuleRow{
		ID: id, AgentID: agentID, FrontendURL: "http://app.example",
		BackendsJSON: `[{"url":"http://127.0.0.1:8080"}]`, LoadBalancingJSON: `{"strategy":"adaptive"}`,
		Enabled: true, TagsJSON: "[]", RelayChainJSON: "[]", RelayLayersJSON: "[]",
		CustomHeadersJSON: "[]", TrustedProxyRangesJSON: "[]", PolicyRefJSON: policyRefJSON, Revision: 1,
	}
}

func newHTTPWAFAttachStore(t *testing.T) *storage.GormStore {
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
	return store
}

type officialWAFDisableLifecycleFixture struct {
	store      *storage.GormStore
	service    *PluginService
	pluginID   string
	instanceID string
}

func newOfficialWAFDisableLifecycleFixture(t *testing.T) officialWAFDisableLifecycleFixture {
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
	now := time.Date(2026, 9, 2, 12, 0, 0, 0, time.UTC)
	if err := store.SaveAgent(ctx, storage.AgentRow{ID: "local", Name: "local"}); err != nil {
		t.Fatal(err)
	}

	pluginID := "official.waf"
	instanceID := "official.waf-default"
	publicKey, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	encodedKey := base64.StdEncoding.EncodeToString(publicKey)
	fingerprintSum := sha256.Sum256(publicKey)
	fingerprint := hex.EncodeToString(fingerprintSum[:])
	digest := strings.Repeat("a", 64)
	sourceID := "waf-attach-fixture"
	identity := storage.PluginPackageIdentity(digest, sourceID, fingerprint)
	cacheRoot := filepath.Join(root, "plugins", "packages")
	t.Cleanup(func() { _ = marketplace.DiscardVerifiedCacheRoot(cacheRoot) })
	wasm := []byte("waf-policy-wasm-" + pluginID)
	wasmDigest := sha256.Sum256(wasm)
	rpcDigest := sha256.Sum256([]byte("rpc-" + pluginID))
	artifacts := []plugins.Artifact{
		{Path: "artifacts/linux-amd64/plugin", SHA256: hex.EncodeToString(rpcDigest[:]), Size: 12, Mode: "executable", GOOS: "linux", GOARCH: "amd64"},
		{Path: "artifacts/policy.wasm", SHA256: hex.EncodeToString(wasmDigest[:]), Size: int64(len(wasm)), Mode: "wasm"},
	}
	manifest := plugins.Manifest{
		SchemaVersion: 1, ID: pluginID, Version: "1.0.0", Name: pluginID,
		Runtime: plugins.Runtime{
			Kind: pluginsdk.RuntimeRPCService, ABI: pluginsdk.RPCABIV1,
			HostScope: pluginsdk.HostScopeControlPlane, Entry: "plugin", PolicyKind: "waf",
			Policy: &pluginsdk.RuntimePolicy{
				Kind: pluginsdk.RuntimeWASMPolicy, ABI: pluginsdk.PolicyABIV1, HostScope: pluginsdk.HostScopeAgent,
				Entry:          "artifacts/policy.wasm",
				ResourceBudget: plugins.ResourceBudget{TimeoutMS: 2, MemoryBytes: 1048576, Concurrency: 8, InputBytes: 65536, OutputBytes: 4096},
				FailurePolicy:  plugins.FailurePolicy{OnError: "fail-closed", OnBudget: "fail-closed", Restart: "never", CoreFallback: "preserve"},
			},
		},
		Artifacts:       artifacts,
		ExtensionPoints: []string{pluginsdk.ExtensionUIRoute, pluginsdk.ExtensionHTTPRequest},
		Permissions:     []plugins.Permission{{Name: "http.inspect"}},
		ResourceBudget:  plugins.ResourceBudget{TimeoutMS: 2000, MemoryBytes: 1048576, Concurrency: 8, InputBytes: 65536, OutputBytes: 4096, CPUMillis: 100, Restarts: 1},
		FailurePolicy:   plugins.FailurePolicy{OnError: "fail-closed", OnBudget: "fail-closed", Restart: "on-failure", CoreFallback: "preserve"},
		Signature:       plugins.Signature{Algorithm: "ed25519", KeyID: "test-key"},
	}
	manifestJSON, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	row := storage.PluginPackageRow{
		Identity: identity, Digest: digest, PluginID: pluginID, Version: manifest.Version,
		SignatureKeyID: "test-key", SignaturePublicKey: encodedKey, SignatureFingerprint: fingerprint,
		SourceID: sourceID, SourceKind: marketplace.SourceKindCustom, ManifestJSON: string(manifestJSON),
		ConfigSchemaJSON: `{}`, VerifiedAt: now,
	}
	projected, projectedArtifacts, err := storage.ProjectPluginPackage(row, manifest)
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
	if _, err := marketplace.NewVerifiedCache(cacheRoot, plugins.NewValidator(plugins.ValidatorOptions{}), nil); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = marketplace.DiscardVerifiedCacheRoot(cacheRoot) })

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
	if err := store.InstallPlugin(ctx, storage.PluginInstallTransaction{
		Package: projected, Artifacts: projectedArtifacts, Installed: installed, Operation: installOp,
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
	return officialWAFDisableLifecycleFixture{store: store, service: service, pluginID: pluginID, instanceID: instanceID}
}

func (f officialWAFDisableLifecycleFixture) attachHTTPPolicyRefs(t *testing.T) {
	t.Helper()
	attached := testHTTPWAFRuleRow(1, "local", marshalJSON(officialWAFBinding(f.instanceID, false), ""))
	attached.FrontendURL = "http://app-a.example"
	kept := testHTTPWAFRuleRow(2, "local", `{"id":"custom-chain"}`)
	kept.FrontendURL = "http://app-b.example"
	if err := f.store.SeedHTTPRuleServices(t.Context(), "local", []storage.HTTPRuleRow{attached, kept}); err != nil {
		t.Fatal(err)
	}
}

func mustInstalledPlugin(t *testing.T, store *storage.GormStore, pluginID string) storage.InstalledPluginRow {
	t.Helper()
	installed, found, err := store.GetInstalledPlugin(t.Context(), pluginID)
	if err != nil || !found {
		t.Fatalf("GetInstalledPlugin(%s) found=%v err=%v", pluginID, found, err)
	}
	return installed
}
