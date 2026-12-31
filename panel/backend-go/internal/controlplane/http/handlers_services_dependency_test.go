//go:build !fast && !integration

package http

import (
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/coordinator"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/dependency"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

// A service commit publishes a full snapshot of the entry node, even when
// only a subset of the relays used by its other services participate.
func TestServiceRouterIndependentRelayPaths(t *testing.T) {
	if testing.Short() {
		t.Skip("router scenarios on SQLite run in the full test tier")
	}
	handler, store, tasks := newT7TestRouter(t, "", nil)
	h := serviceRouterHarness{t: t, handler: handler, store: store, tasks: tasks}
	ctx := t.Context()
	for _, id := range []string{"entry", "relay-2", "relay-3"} {
		if err := store.SaveAgent(ctx, storage.AgentRow{
			ID: id, Name: id, LastSeenAt: time.Now().UTC().Format(time.RFC3339),
			CapabilitiesJSON: `["http_rules","l4","service_snapshot_v2"]`,
		}); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []int{2, 3} {
		owner := fmt.Sprintf("relay-%d", id)
		listener := storage.RelayListenerRow{
			ID: id, AgentID: owner, Name: owner, Enabled: true,
			ListenHost: "0.0.0.0", ListenPort: 9440 + id, BindHostsJSON: `["0.0.0.0"]`,
			PublicHost: fmt.Sprintf("192.0.2.%d", id), PublicPort: 9440 + id,
			TLSMode: "pin_or_ca", TransportMode: "tls_tcp",
		}
		if err := store.SaveRelayListeners(ctx, owner, []storage.RelayListenerRow{listener}); err != nil {
			t.Fatal(err)
		}
	}

	coord, err := coordinator.New(store, coordinator.Options{})
	if err != nil {
		t.Fatal(err)
	}
	const endpoint = "/panel-api/services"
	submit := func(method, path string, input any, headers map[string]string) map[string]any {
		t.Helper()
		code, body := h.do(method, path, input, headers)
		if code != http.StatusAccepted {
			t.Fatalf("%s %s = %d %v", method, path, code, body)
		}
		return body
	}
	existing := webServiceBody("Existing", "entry", "http://existing.example.com")
	existing["routing"] = map[string]any{"path_mode": "custom", "relay_layers": [][]int{{2, 3}}}
	first := submit(http.MethodPost, endpoint, existing, nil)
	next := webServiceBody("", "entry", "http://192.0.2.10:27382", "media")
	next["enabled"] = true
	next["backends"] = []map[string]any{{"url": "https://media.example.com:443"}}
	next["load_balancing"] = map[string]any{"strategy": "adaptive"}
	next["routing"] = map[string]any{"path_mode": "custom", "relay_layers": [][]int{{2}}}
	next["options"] = map[string]any{"proxy_redirect": true, "pass_proxy_headers": false, "rillight_acceleration": true}
	code, preview := h.do(http.MethodPost, endpoint+"/preview", next, nil)
	if code != http.StatusOK || preview["preview"] == nil {
		t.Fatalf("preview = %d %v", code, preview)
	}
	token, _ := preview["preview"].(map[string]any)["plan_token"].(string)
	if token == "" {
		t.Fatal("preview did not issue a plan token")
	}
	headers := map[string]string{"Idempotency-Key": "svc:independent-relay", "If-Service-Plan": token}
	result := submit(http.MethodPost, endpoint, next, headers)
	replay := submit(http.MethodPost, endpoint, next, headers)
	if result["replayed"] != false || replay["replayed"] != true || replay["operation_id"] != result["operation_id"] {
		t.Fatal("repeated create did not replay the original operation")
	}
	plan, err := coord.LoadDependencyPlan(ctx, result["operation_id"].(string))
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Nodes) != 2 || plan.Nodes[0].AgentID != "entry" || plan.Nodes[1].AgentID != "relay-2" {
		t.Fatalf("unrelated listener owner was pulled into the operation: %+v", plan.Nodes)
	}
	if len(plan.Edges) != 2 {
		t.Fatalf("want both rules to depend on relay-2, got %+v", plan.Edges)
	}
	for _, edge := range plan.Edges {
		if edge.FromAgentID != "entry" || edge.ToAgentID != "relay-2" {
			t.Fatalf("unexpected edge: %+v", edge)
		}
	}
	checkReady := func(response map[string]any, want string) {
		t.Helper()
		eval, err := coord.EvaluateDependencyOperation(ctx, response["operation_id"].(string))
		if err != nil || len(eval.Frontier) != 1 || eval.Frontier[0].AgentID != want {
			t.Fatalf("ready = %+v, want only %s, err = %v", eval.Frontier, want, err)
		}
	}
	checkReady(result, "relay-2")
	// A subset of the original operation must not be mistaken for a
	// complete, validated operation just because the listener was copied.
	initial, err := coord.LoadDependencyPlan(ctx, first["operation_id"].(string))
	if err != nil || len(initial.Nodes) != 3 {
		t.Fatalf("original plan = %+v, err = %v", initial, err)
	}
	if _, err := coord.RebuildDependencyPlan(ctx, initial.OperationID, initial.Action, initial.Nodes[:2]); !errors.Is(err, dependency.ErrMissingDependency) {
		t.Fatalf("partial rebuild error = %v, want a missing dependency", err)
	}
	runtime, found, err := store.LoadCoordinatorRuntimeSnapshot(ctx, "entry", plan.Nodes[0].Revision)
	if err != nil || !found {
		t.Fatalf("entry snapshot found = %v, err = %v", found, err)
	}
	paths := map[string][][]int{}
	for _, rule := range runtime.Snapshot.Rules {
		paths[rule.FrontendURL] = rule.RelayLayers
	}
	if !reflect.DeepEqual(paths, map[string][][]int{"http://existing.example.com": {{2, 3}}, "http://192.0.2.10:27382": {{2}}}) {
		t.Fatalf("entry lost a relay path: %+v", paths)
	}
	listeners := map[int]string{}
	for _, listener := range runtime.Snapshot.RelayListeners {
		listeners[listener.ID] = listener.AgentID
	}
	if !reflect.DeepEqual(listeners, map[int]string{2: "relay-2", 3: "relay-3"}) {
		t.Fatalf("entry lost a listener: %+v", listeners)
	}

	created := result["service"].(map[string]any)
	path := endpoint + "/" + strconv.Itoa(int(created["id"].(float64)))
	next["backends"] = []map[string]any{{"url": "https://replacement.example.com"}}
	updated := submit(http.MethodPut, path, next, map[string]string{"If-Match": created["version"].(string)})
	checkReady(updated, "relay-2")
	version := updated["service"].(map[string]any)["version"].(string)
	checkReady(submit(http.MethodDelete, path, nil, map[string]string{"If-Match": version}), "entry")
	direct := webServiceBody("Direct", "entry", "http://direct.example.com")
	checkReady(submit(http.MethodPost, endpoint, direct, nil), "entry")
	rows, err := store.ListAgentRevisions(ctx, "relay-3")
	if err != nil || len(rows) != 1 || rows[0].OperationID != first["operation_id"] {
		t.Fatalf("unrelated relay revisions = %+v, err = %v", rows, err)
	}
}
