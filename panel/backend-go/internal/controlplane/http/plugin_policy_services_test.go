package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

type policyUsagePlugin struct{ PluginAPI }

func (policyUsagePlugin) DetailForActor(context.Context, string, authz.Actor) (service.PluginDetail, error) {
	return service.PluginDetail{Instances: []service.PluginInstanceDetail{{ID: "waf-a"}, {ID: "waf-b"}}}, nil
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
