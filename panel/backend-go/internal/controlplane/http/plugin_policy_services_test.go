package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/marketplace"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

type policyUsagePlugin struct{ PluginAPI }

func (policyUsagePlugin) DetailForActor(context.Context, string, authz.Actor) (service.PluginDetail, error) {
	return service.PluginDetail{
		Package: service.PluginPackageDetail{Runtime: pluginsdk.Runtime{
			Kind: pluginsdk.RuntimeRPCService, HostScope: pluginsdk.HostScopeControlPlane, PolicyKind: "waf",
			Policy: &pluginsdk.RuntimePolicy{Kind: pluginsdk.RuntimeWASMPolicy, ABI: pluginsdk.PolicyABIV1, HostScope: pluginsdk.HostScopeAgent, Entry: "waf.wasm"},
		}},
		Instances: []service.PluginInstanceDetail{{ID: "waf-a", ConfigVersion: 1}, {ID: "waf-b", ConfigVersion: 1}},
	}, nil
}

func TestPluginPolicyUsageIncludesPreviousEntryAndFiltersServicesAndNodes(t *testing.T) {
	deps, store := usageDependencies()
	deps.PluginService = policyUsagePlugin{}
	for i := range store.rows {
		store.rows[i].PolicyRef = &storage.PolicyRef{ID: "unrelated"}
	}
	for _, i := range []int{0, 1, 2} {
		store.rows[i].PolicyRef = &storage.PolicyRef{ID: "waf-a"}
	}
	store.rows[0].State.Cutover = &storage.ServiceCutover{Previous: &storage.ServiceCutoverEntry{Config: storage.Service{
		EntryAgentID: "gateway", Kind: "web", PolicyRef: &storage.PolicyRef{ID: "waf-b"},
	}}}
	store.rows[5].State.Cutover.Previous = &storage.ServiceCutoverEntry{Config: storage.Service{
		EntryAgentID: "remote", Kind: "web", PolicyRef: &storage.PolicyRef{ID: "waf-b"},
	}}
	read := func(deps Dependencies, permissions ...string) *[]service.PluginPolicyService {
		t.Helper()
		ctx := context.WithValue(t.Context(), actorContextKey{}, authz.Actor{ID: "reader", Permissions: permissions, VisibleResourceGroups: []string{"visible"}})
		req := httptest.NewRequest(http.MethodGet, "/panel-api/plugins/waf", nil).WithContext(ctx)
		req.SetPathValue("id", "waf")
		rec := httptest.NewRecorder()
		deps.handlePlugin(rec, req)
		body := rec.Body.String()
		if rec.Code != http.StatusOK || strings.Contains(body, "remote") || strings.Contains(body, "\"secret\"") {
			t.Fatalf("unexpected plugin detail %d: %s", rec.Code, body)
		}
		var result pluginDetailView
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result.PolicyServices
	}
	refs := read(deps, authz.PermissionResourceRead)
	if refs == nil || len(*refs) != 2 {
		t.Fatalf("missing or unfiltered policy references: %+v", refs)
	}
	for i, want := range []struct{ instance, agent string }{{"waf-a", "edge"}, {"waf-b", "gateway"}} {
		ref := (*refs)[i]
		if ref.InstanceID != want.instance || ref.AgentID != want.agent || ref.ServiceID != 1 || ref.Name != "visible" {
			t.Fatalf("unexpected item %+v", ref)
		}
	}
	if store.reads != 1 {
		t.Fatalf("read %d service lists for two instances", store.reads)
	}
	if got := read(deps, authz.PermissionSystemAdmin); got != nil {
		t.Fatal("without resource.read, the service scope must remain unknown")
	}
	deps.ServiceService = nil
	if got := read(deps, authz.PermissionResourceRead); got != nil {
		t.Fatal("missing service data must not look like zero references")
	}
	failed, broken := usageDependencies()
	failed.PluginService = policyUsagePlugin{}
	broken.err = context.Canceled
	if got := read(failed, authz.PermissionResourceRead); got != nil {
		t.Fatal("an unavailable inventory must not present a safe zero")
	}
	same, rows := usageDependencies()
	same.PluginService = policyUsagePlugin{}
	rows.rows[0].PolicyRef = &storage.PolicyRef{ID: "waf-a"}
	rows.rows[0].State.Cutover = &storage.ServiceCutover{Previous: &storage.ServiceCutoverEntry{Config: storage.Service{
		EntryAgentID: "edge", Kind: "web", PolicyRef: &storage.PolicyRef{ID: "waf-a"},
	}}}
	if got := read(same, authz.PermissionResourceRead); got == nil || len(*got) != 1 {
		t.Fatalf("same node must be listed once, got %+v", got)
	}
	empty, _ := usageDependencies()
	empty.PluginService = policyUsagePlugin{}
	if got := read(empty, authz.PermissionResourceRead); got == nil || len(*got) != 0 {
		t.Fatalf("empty policy service scope %+v", got)
	}
}

type namedPolicyUsagePlugin struct {
	PluginAPI
	detail service.PluginDetail
}

func (p namedPolicyUsagePlugin) DetailForActor(context.Context, string, authz.Actor) (service.PluginDetail, error) {
	return p.detail, nil
}

func TestPluginPolicyUsageNamedChainsUseEachGenerationsOwnTargets(t *testing.T) {
	deps, store := usageDependencies()
	deps.Config.LocalAgentID = "edge"
	for _, i := range []int{0, 1, 2, 3} {
		store.rows[i].PolicyRef = &storage.PolicyRef{ID: "waf-http-only"}
	}
	// The name of the instance alone must not imply a policy dependency.
	store.rows[4].PolicyRef = &storage.PolicyRef{ID: "waf-a"}
	store.rows[5].PolicyRef = &storage.PolicyRef{ID: "staged"}
	store.rows[0].State.Cutover = &storage.ServiceCutover{Previous: &storage.ServiceCutoverEntry{Config: storage.Service{
		EntryAgentID: "gateway", Kind: "web", PolicyRef: &storage.PolicyRef{ID: "staged"},
	}}}
	detail := service.PluginDetail{
		Plugin:  service.PluginSummary{PendingOperationID: "update"},
		Package: service.PluginPackageDetail{Runtime: pluginsdk.Runtime{Kind: pluginsdk.RuntimeWASMPolicy, HostScope: pluginsdk.HostScopeAgent, PolicyKind: "waf"}},
		Instances: []service.PluginInstanceDetail{
			{ID: "waf-a", Targets: []string{"edge"}, ConfigVersion: 1, PolicyChains: []string{"waf-http-only"}, DesiredEnabled: true,
				PendingOperationID: "update", PendingVersion: 2, PendingTargets: []string{"gateway"}, PendingPolicyChains: []string{"staged"}},
			{ID: "second", ConfigVersion: 1, PolicyChains: []string{"waf-http-only"}, DesiredEnabled: true,
				PendingOperationID: "update", PendingVersion: 2, PendingPolicyChains: []string{"waf-http-only"}},
			{ID: "retired", Targets: []string{"legacy"}, ConfigVersion: 2, DesiredEnabled: true, PendingOperationID: "abandoned", PendingVersion: 3, PendingTargets: []string{"edge"}, PendingPolicyChains: []string{"staged"}},
			{ID: "staged", Targets: []string{"edge"}, ConfigVersion: 1},
		},
	}
	deps.PluginService = namedPolicyUsagePlugin{detail: detail}
	ctx := context.WithValue(t.Context(), actorContextKey{}, authz.Actor{ID: "reader", Permissions: []string{authz.PermissionResourceRead}, VisibleResourceGroups: []string{"visible"}})
	req := httptest.NewRequest(http.MethodGet, "/panel-api/plugins/waf", nil).WithContext(ctx)
	req.SetPathValue("id", "waf")
	rec := httptest.NewRecorder()
	deps.handlePlugin(rec, req)
	var result pluginDetailView
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &result) != nil || result.PolicyServices == nil {
		t.Fatalf("unavailable policy detail: %d %s", rec.Code, rec.Body.String())
	}
	want := []service.PluginPolicyService{
		{InstanceID: "waf-a", AgentID: "edge", Name: "visible", ServiceID: 1},
		{InstanceID: "second", AgentID: "edge", Name: "visible", ServiceID: 1},
		{InstanceID: "waf-a", AgentID: "gateway", Name: "visible", ServiceID: 1},
	}
	got := *result.PolicyServices
	if len(got) != len(want) || result.PolicyServicesPartial || store.reads != 1 {
		t.Fatalf("references=%+v partial=%t reads=%d", got, result.PolicyServicesPartial, store.reads)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("references=%+v, want %+v", got, want)
		}
	}
}

func TestPluginPolicyUsageNonPolicyFaceDoesNotReadServiceInventory(t *testing.T) {
	deps, store := usageDependencies()
	deps.PluginService = namedPolicyUsagePlugin{detail: service.PluginDetail{
		Package:   service.PluginPackageDetail{Runtime: pluginsdk.Runtime{Kind: pluginsdk.RuntimeRPCService, HostScope: pluginsdk.HostScopeAgent}},
		Instances: []service.PluginInstanceDetail{{ID: "entry", ConfigVersion: 1, Targets: []string{"edge"}}},
	}}
	req := httptest.NewRequest(http.MethodGet, "/panel-api/plugins/rpc", nil)
	req = req.WithContext(context.WithValue(t.Context(), actorContextKey{}, authz.Actor{Bootstrap: true}))
	req.SetPathValue("id", "rpc")
	rec := httptest.NewRecorder()
	deps.handlePlugin(rec, req)
	if rec.Code != http.StatusOK || store.reads != 0 || !strings.Contains(rec.Body.String(), "\"policy_services\":[]") {
		t.Fatalf("ordinary plugin reads=%d status=%d: %s", store.reads, rec.Code, rec.Body.String())
	}
}

func TestPluginPolicyUsageImplicitPoliciesAreNotPresentedAsAnEmptyInventory(t *testing.T) {
	deps, _ := usageDependencies()
	detail, err := (policyUsagePlugin{}).DetailForActor(t.Context(), "waf", authz.Actor{Bootstrap: true})
	if err != nil {
		t.Fatal(err)
	}
	detail.Plugin.ActiveSourceKind = marketplace.SourceKindOfficial
	detail.Plugin.PluginID = "waf"
	deps.PluginService = namedPolicyUsagePlugin{detail: detail}
	req := httptest.NewRequest(http.MethodGet, "/panel-api/plugins/waf", nil)
	req = req.WithContext(context.WithValue(t.Context(), actorContextKey{}, authz.Actor{Bootstrap: true}))
	req.SetPathValue("id", "waf")
	rec := httptest.NewRecorder()
	deps.handlePlugin(rec, req)
	var result pluginDetailView
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &result) != nil || !result.PolicyServicesPartial {
		t.Fatalf("implicit policies require a scope warning: %d %s", rec.Code, rec.Body.String())
	}
}
