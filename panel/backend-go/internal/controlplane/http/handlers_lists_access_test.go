package http

import (
	"context"
	"net/http"
	"reflect"
	"strconv"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

// restrictedSteadyStatements is steadyStatements for the restricted session.
func (r *listScaleRouter) restrictedSteadyStatements(path string) int {
	r.t.Helper()
	if code, body, _ := r.get(path, r.restricted); code != http.StatusOK {
		r.t.Fatalf("%s = %d %v", path, code, body)
	}
	best := -1
	for run := 0; run < 3; run++ {
		code, body, statements := r.get(path, r.restricted)
		if code != http.StatusOK {
			r.t.Fatalf("%s = %d %v", path, code, body)
		}
		if best < 0 || statements < best {
			best = statements
		}
	}
	return best
}

// tagListAccessFixture gives the certificates tags (odd/even plus "all")
// and binds certificate 1 to the scoped session's group and certificate 2 to
// the hidden one. It returns the manager and the scoped actor.
func tagListAccessFixture(t *testing.T, r *listScaleRouter) (*authz.Manager, authz.Actor) {
	t.Helper()
	ctx := context.Background()
	certs, err := r.store.ListManagedCertificates(ctx)
	if err != nil {
		t.Fatalf("ListManagedCertificates: %v", err)
	}
	for index := range certs {
		tag := "odd"
		if certs[index].ID%2 == 0 {
			tag = "even"
		}
		certs[index].TagsJSON = `["` + tag + `","all"]`
	}
	if err := r.store.SaveManagedCertificates(ctx, certs); err != nil {
		t.Fatalf("SaveManagedCertificates: %v", err)
	}
	manager := authz.NewManager(r.store, authz.Options{})
	groups, err := manager.ListResourceGroups(ctx, authz.BootstrapActor())
	if err != nil {
		t.Fatalf("ListResourceGroups: %v", err)
	}
	groupID := map[string]string{}
	for _, group := range groups {
		groupID[group.Name] = group.ID
	}
	if err := manager.BindResource(ctx, authz.BootstrapActor(), "certificate", "1", groupID["list-scale-visible"]); err != nil {
		t.Fatalf("bind certificate 1: %v", err)
	}
	if err := manager.BindResource(ctx, authz.BootstrapActor(), "certificate", "2", groupID["list-scale-hidden"]); err != nil {
		t.Fatalf("bind certificate 2: %v", err)
	}
	actor, err := manager.AuthenticateSession(ctx, r.restricted)
	if err != nil {
		t.Fatalf("AuthenticateSession: %v", err)
	}
	return manager, actor
}

func listScaleStringIDs(body map[string]any, key string) []string {
	out := []string{}
	items, _ := body[key].([]any)
	for _, raw := range items {
		if item, ok := raw.(map[string]any); ok {
			switch id := item["id"].(type) {
			case string:
				out = append(out, id)
			case float64:
				out = append(out, strconv.Itoa(int(id)))
			}
		}
	}
	return out
}

func serviceAccessKind(kind any) string {
	if kind == storage.ServiceKindPort {
		return "l4_rule"
	}
	return "http_rule"
}

// Restricted lists keep the per-resource answers of CanAccessResource
// (including the agent fallback of listeners and services, certificate
// target agents and the used-by-services filter).
func TestRestrictedListsBatchAuthorizationWithSameResults(t *testing.T) {
	if testing.Short() {
		t.Skip("router scenarios on SQLite run in the full test tier")
	}
	ctx := context.Background()
	r := newListScaleRouter(t, 12, false)
	manager, actor := tagListAccessFixture(t, r)
	can := func(kind, id string) bool {
		ok, err := manager.CanAccessResource(ctx, actor, kind, id)
		if err != nil {
			t.Fatalf("CanAccessResource(%s, %s): %v", kind, id, err)
		}
		return ok
	}

	// Agents.
	_, adminAgents, _ := r.get("/panel-api/agents?page=1&page_size=100", r.admin)
	wantAgents := []string{}
	for _, id := range listScaleStringIDs(adminAgents, "agents") {
		if can("agent", id) {
			wantAgents = append(wantAgents, id)
		}
	}
	code, body, _ := r.get("/panel-api/agents?page=1&page_size=100", r.restricted)
	if got := listScaleStringIDs(body, "agents"); code != http.StatusOK || !reflect.DeepEqual(got, wantAgents) || len(got) == 0 {
		t.Fatalf("restricted agents = %d %v, want %v", code, got, wantAgents)
	}

	// Relay listeners (agent fallback).
	_, adminListeners, _ := r.get("/panel-api/relay-listeners?page=1&page_size=100", r.admin)
	wantListeners := []int{}
	for _, raw := range adminListeners["listeners"].([]any) {
		item := raw.(map[string]any)
		id := int(item["id"].(float64))
		if can("relay_listener", resourceKey(item["agent_id"].(string), id)) {
			wantListeners = append(wantListeners, id)
		}
	}
	_, body, _ = r.get("/panel-api/relay-listeners?page=1&page_size=100", r.restricted)
	if got := listScaleIntIDs(body, "listeners"); !reflect.DeepEqual(got, wantListeners) || len(got) == 0 {
		t.Fatalf("restricted listeners = %v, want %v", got, wantListeners)
	}

	// Certificates: the certificate and every target agent, and only the
	// visible services in used_by_services.
	_, adminCerts, _ := r.get("/panel-api/certificates?page=1&page_size=100", r.admin)
	wantCerts := []int{}
	wantUsedBy := map[int][]int{}
	for _, raw := range adminCerts["certificates"].([]any) {
		item := raw.(map[string]any)
		id := int(item["id"].(float64))
		visible := can("certificate", strconv.Itoa(id))
		targets, _ := item["target_agent_ids"].([]any)
		for _, target := range targets {
			visible = visible && can("agent", target.(string))
		}
		if !visible {
			continue
		}
		wantCerts = append(wantCerts, id)
		usedBy, _ := item["used_by_services"].([]any)
		for _, rawRef := range usedBy {
			ref := rawRef.(map[string]any)
			refID := int(ref["id"].(float64))
			if can(serviceAccessKind(ref["kind"]), resourceKey(ref["entry_agent_id"].(string), refID)) {
				wantUsedBy[id] = append(wantUsedBy[id], refID)
			}
		}
	}
	_, body, _ = r.get("/panel-api/certificates?page=1&page_size=100", r.restricted)
	if got := listScaleIntIDs(body, "certificates"); !reflect.DeepEqual(got, wantCerts) || !reflect.DeepEqual(got, []int{1}) {
		t.Fatalf("restricted certificates = %v, want %v", got, wantCerts)
	}
	for _, raw := range body["certificates"].([]any) {
		item := raw.(map[string]any)
		id := int(item["id"].(float64))
		got := []int{}
		usedBy, _ := item["used_by_services"].([]any)
		for _, rawRef := range usedBy {
			got = append(got, int(rawRef.(map[string]any)["id"].(float64)))
		}
		want := wantUsedBy[id]
		if want == nil {
			want = []int{}
		}
		if !reflect.DeepEqual(got, want) || len(want) == 0 {
			t.Fatalf("certificate %d used_by_services = %v, want %v", id, got, want)
		}
	}

	// Services (authorized through their entry).
	_, adminServices, _ := r.get("/panel-api/services?page=1&page_size=100", r.admin)
	wantServices := []int{}
	for _, raw := range adminServices["services"].([]any) {
		item := raw.(map[string]any)
		id := int(item["id"].(float64))
		if can(serviceAccessKind(item["kind"]), resourceKey(item["entry_agent_id"].(string), id)) {
			wantServices = append(wantServices, id)
		}
	}
	_, body, _ = r.get("/panel-api/services?page=1&page_size=100", r.restricted)
	if got := listScaleIntIDs(body, "services"); !reflect.DeepEqual(got, wantServices) || len(got) == 0 {
		t.Fatalf("restricted services = %v, want %v", got, wantServices)
	}
}

// Restricted lists read the resource bindings once per request: their SQL
// statement count does not grow with the number of listed resources.
func TestRestrictedListSQLStatementsDoNotGrowWithScale(t *testing.T) {
	if testing.Short() {
		t.Skip("router scenarios on SQLite run in the full test tier")
	}
	small := newListScaleRouter(t, 12, false)
	large := newListScaleRouter(t, 48, false)
	tagListAccessFixture(t, small)
	tagListAccessFixture(t, large)
	for _, path := range []string{
		"/panel-api/agents?page=1&page_size=20&facets=tags",
		"/panel-api/agents/options?page_size=50",
		"/panel-api/relay-listeners?page=1&page_size=20&facets=tags",
		"/panel-api/relay-listeners?page=2&page_size=5",
		"/panel-api/relay-listeners/options?page_size=50",
		"/panel-api/certificates?page=1&page_size=20&facets=tags",
		"/panel-api/certificates?page=1&page_size=20",
		"/panel-api/services?page=1&page_size=20&facets=tags",
	} {
		smallCount := small.restrictedSteadyStatements(path)
		largeCount := large.restrictedSteadyStatements(path)
		t.Logf("%-70s restricted statements: 12 nodes=%d 48 nodes=%d", path, smallCount, largeCount)
		if largeCount > smallCount {
			t.Errorf("%s: %d statements at 48 nodes vs %d at 12 nodes", path, largeCount, smallCount)
		}
	}
}

func facetCounts(t *testing.T, body map[string]any) map[string]int {
	t.Helper()
	facets, ok := body["facets"].(map[string]any)
	if !ok {
		t.Fatalf("no facets in %v", body)
	}
	tags, ok := facets["tags"].(map[string]any)
	if !ok {
		t.Fatalf("no tag facet in %v", facets)
	}
	out := map[string]int{}
	for tag, count := range tags {
		out[tag] = int(count.(float64))
	}
	return out
}

// facets=tags on the paged agent, certificate and relay listener lists
// counts tags over every filter except the tag filter, for the visible
// items only.
func TestPagedListTagFacets(t *testing.T) {
	if testing.Short() {
		t.Skip("router scenarios on SQLite run in the full test tier")
	}
	r := newListScaleRouter(t, 12, false)
	tagListAccessFixture(t, r)
	for _, tc := range []struct {
		name       string
		path       string
		session    string
		collection string
		want       map[string]int
		ids        []int
	}{
		// Listeners: even nodes hk, odd nodes jp; nodes 4 and 9 disabled.
		{"relay all", "/panel-api/relay-listeners?page=1&page_size=1&facets=tags", r.admin, "listeners", map[string]int{"hk": 6, "jp": 6}, []int{1}},
		{"relay ignores tags only", "/panel-api/relay-listeners?page=1&page_size=100&facets=tags&tags=jp&enabled=true", r.admin, "listeners",
			map[string]int{"hk": 5, "jp": 5}, []int{2, 4, 6, 8, 12}},
		{"relay restricted", "/panel-api/relay-listeners?page=1&facets=tags", r.restricted, "listeners", map[string]int{"hk": 1}, []int{1}},
		// Certificates 1..6: odd/even plus all.
		{"certs all", "/panel-api/certificates?page=1&page_size=100&facets=tags&tags=even", r.admin, "certificates",
			map[string]int{"odd": 3, "even": 3, "all": 6}, []int{2, 4, 6}},
		{"certs follow q", "/panel-api/certificates?page=1&facets=tags&q=svc-001", r.admin, "certificates", map[string]int{"even": 1, "all": 1}, []int{2}},
		{"certs restricted", "/panel-api/certificates?facets=tags", r.restricted, "certificates", map[string]int{"odd": 1, "all": 1}, []int{1}},
		{"certs restricted tag", "/panel-api/certificates?facets=tags&tags=even", r.restricted, "certificates", map[string]int{"odd": 1, "all": 1}, []int{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, body, _ := r.get(tc.path, tc.session)
			if code != http.StatusOK {
				t.Fatalf("%s = %d %v", tc.path, code, body)
			}
			if got := facetCounts(t, body); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("facets = %v, want %v", got, tc.want)
			}
			if got := listScaleIntIDs(body, tc.collection); !reflect.DeepEqual(got, tc.ids) {
				t.Fatalf("items = %v, want %v", got, tc.ids)
			}
		})
	}

	// Agents: every node is tagged edge; the facet ignores the tag filter.
	code, body, _ := r.get("/panel-api/agents?page=1&page_size=1&facets=tags&tag=missing", r.admin)
	if code != http.StatusOK || body["total"] != float64(0) {
		t.Fatalf("agents tag=missing = %d %v", code, body)
	}
	if got := facetCounts(t, body); got["edge"] != r.agents {
		t.Fatalf("agent facets = %v", got)
	}
	_, body, _ = r.get("/panel-api/agents?facets=tags", r.restricted)
	if got := facetCounts(t, body); !reflect.DeepEqual(got, map[string]int{"edge": 1}) {
		t.Fatalf("restricted agent facets = %v", got)
	}
	// Without facets= the lists carry no facets.
	for _, path := range []string{"/panel-api/agents?page=1", "/panel-api/certificates?page=1", "/panel-api/relay-listeners?page=1"} {
		if _, body, _ := r.get(path, r.admin); body["facets"] != nil {
			t.Fatalf("%s facets = %v", path, body["facets"])
		}
	}
}
