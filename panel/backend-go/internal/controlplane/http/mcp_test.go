package http

import (
	"database/sql"
	"encoding/json"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	m "github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/mcpserver"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
)

type mcpTestTransport string

func (token mcpTestTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+string(token))
	return http.DefaultTransport.RoundTrip(r)
}

func connectMCP(t *testing.T, h serviceRouterHarness, grant m.Grant) (*mcp.ClientSession, string) {
	t.Helper()
	status, data := h.do("POST", "/panel-api/mcp/clients", grant, nil)
	if status != 200 {
		t.Fatalf("issue client: %d %v", status, data["error"])
	}
	secret := data["token"].(string)
	if status, _ := h.do("GET", "/panel-api/mcp/settings", nil, map[string]string{"Authorization": "Bearer " + secret}); status == 200 {
		t.Fatal("client accepted as panel token")
	}
	server := httptest.NewServer(h.handler)
	t.Cleanup(server.Close)
	client := mcp.NewClient(&mcp.Implementation{Name: "control-plane-test", Version: "1"}, nil)
	session, err := client.Connect(t.Context(), &mcp.StreamableClientTransport{Endpoint: server.URL + "/mcp", HTTPClient: &http.Client{Transport: mcpTestTransport(secret), Timeout: 10 * time.Second}, DisableStandaloneSSE: true, MaxRetries: -1}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session, data["client"].(map[string]any)["id"].(string)
}

func callMCP(t *testing.T, s *mcp.ClientSession, tool string, args map[string]any, code string) m.Result {
	t.Helper()
	result, err := s.CallTool(t.Context(), &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		t.Fatal(tool, err)
	}
	var out m.Result
	data, _ := json.Marshal(result.StructuredContent)
	if json.Unmarshal(data, &out) != nil || out.Status == "" || out.Code != code || result.IsError != (code != "") {
		t.Fatalf("%s expected %q, got %s", tool, code, data)
	}
	return out
}

func TestMCPAuditAndRecoveryFailure(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite restart and storage failure")
	}
	root := newWritableTestDataDir(t)
	cfg := config.Default()
	cfg.PanelToken = "panel-admin-secret-token-123"
	cfg.DataDir = root
	cfg.LocalAgentID = "local"
	cfg.EnableLocalAgent = true
	store, err := storage.NewSQLiteStore(root, "local")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.SaveAgent(t.Context(), storage.AgentRow{ID: "edge", Name: "edge", AgentToken: "fixture", LastSeenAt: time.Now().UTC().Format(time.RFC3339), CapabilitiesJSON: `["http_rules","l4","service_snapshot_v2"]`}); err != nil {
		t.Fatal(err)
	}
	handler, err := NewRouter(Dependencies{Config: cfg, AuditStore: store})
	if err != nil {
		t.Fatal(err)
	}
	if closer, ok := handler.(interface{ Close() error }); ok {
		t.Cleanup(func() { _ = closer.Close() })
	}
	h := serviceRouterHarness{t: t, store: store, handler: handler}
	if status, _ := h.do("PUT", "/api/mcp/settings", map[string]bool{"enabled": true}, nil); status != 200 {
		t.Fatal(status)
	}
	grant := m.Grant{Name: "fixture", Actions: []string{m.Read, m.Create, m.Update}, ResourceGroups: []string{"default"}, AgentIDs: []string{"edge"}, Domains: []string{"fault.example.com"}, Destinations: []string{"127.0.0.1:8096"}}
	c, _ := connectMCP(t, h, grant)
	limited := grant
	limited.Actions = []string{m.Create}
	writer, _ := connectMCP(t, h, limited)
	args := map[string]any{"request_id": "mutation", "config": map[string]any{"kind": "web", "resource_group_id": "default", "name": "original", "entry_agent_id": "edge", "frontend_url": "http://fault.example.com", "path_mode": "direct", "backends": []any{map[string]any{"url": "http://127.0.0.1:8096"}}}}
	db, err := sql.Open("sqlite", root+"/panel.db?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	exec := func(query string) {
		t.Helper()
		if _, err := db.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	exec("CREATE TRIGGER simulate_disconnect BEFORE UPDATE ON mcp_receipts BEGIN SELECT RAISE(ABORT,'lost response'); END")
	callMCP(t, writer, "service_create", args, "result_unknown")
	exec("DROP TRIGGER simulate_disconnect")
	result := callMCP(t, writer, "operation_get", map[string]any{"request_id": "mutation"}, "")
	if result.ServiceID <= 0 || result.OperationID == "" || result.Version == "" {
		t.Fatal("missing committed operation", result)
	}
	if replay := callMCP(t, writer, "service_create", args, ""); !replay.Replayed || replay.ServiceID != result.ServiceID {
		t.Fatal("duplicate")
	}
	update := map[string]any{"service_id": result.ServiceID, "version": result.Version, "request_id": "edit", "config": map[string]any{"name": "blocked"}}
	exec("CREATE TRIGGER deny_audit BEFORE INSERT ON mcp_audit BEGIN SELECT RAISE(ABORT,'no audit'); END")
	callMCP(t, c, "service_update", update, "unavailable")
	exec("DROP TRIGGER deny_audit")
	exec("CREATE TRIGGER deny_commit BEFORE INSERT ON mcp_audit WHEN NEW.status='committed' BEGIN SELECT RAISE(ABORT,'audit unavailable at commit'); END")
	callMCP(t, c, "service_update", update, "unavailable")
	exec("DROP TRIGGER deny_commit")
	update["request_id"] = "history"
	exec("CREATE TRIGGER deny_history BEFORE INSERT ON service_history BEGIN SELECT RAISE(ABORT,'no recovery'); END")
	callMCP(t, c, "service_update", update, "unavailable")
	current, found, err := store.GetService(t.Context(), result.ServiceID)
	if err != nil || !found || current.Name != "original" || current.ConfigVersion != result.Version {
		t.Fatal("mutation persisted without recovery")
	}
}

func TestMCPScopeInvariants(t *testing.T) {
	c := m.Client{Grant: m.Grant{AgentIDs: []string{"node"}, Ports: []string{"1234"}, ServiceIDs: []int{1}}, Generations: map[int]string{1: "previous"}}
	proxy := storage.Service{ID: 1, EntryAgentID: "node", Kind: "port", Entry: storage.ServiceEntryPoint{ListenMode: "proxy", ListenPort: 1234}}
	if allowedServiceTargets(c, proxy) {
		t.Fatal("dynamic proxy accepted without fixed targets")
	}
	b := new(mcpBackend)
	ok, err := b.visible(t.Context(), authz.BootstrapActor(), c, service.ServiceView{Service: proxy, Version: "new.1"})
	if err != nil || ok {
		t.Fatal("reused service ID retained access")
	}
	counts := map[string]any{"sent": 5, "failed": 5, "succeeded": 0}
	report, _ := diagnosticEvidence(service.TaskRecord{State: "completed", Payload: map[string]any{"authorized_targets": []string{"private-value"}}, Result: map[string]any{"summary": counts, "backends": []any{map[string]any{"summary": counts, "backend": "private-value"}}}})
	data, _ := json.Marshal(report)
	if report["health"] != "degraded" || !strings.Contains(string(data), "target_index") || strings.Contains(string(data), "private-value") {
		t.Fatal("incorrect diagnostic projection")
	}
}

func TestMCPDiagnosticTargetOrder(t *testing.T) {
	ok := map[string]any{"sent": 1, "succeeded": 1}
	row := func(name string) any { return map[string]any{"backend": name, "summary": ok} }
	task := service.TaskRecord{State: "completed", Payload: map[string]any{"authorized_targets": []any{"A", "B"}}, Result: map[string]any{"summary": ok, "backends": []any{row("B")}}}
	report, _ := diagnosticEvidence(task)
	checks := report["checks"].([]map[string]any)
	if report["health"] != "unknown" || checks[0]["state"] != "unknown" || checks[1]["state"] != "reachable" {
		t.Fatal(report)
	}
	task.Result["backends"] = []any{row("B"), row("A")}
	report, _ = diagnosticEvidence(task)
	if report["health"] != "reachable" {
		t.Fatal(report)
	}
	task.Payload["authorized_targets"] = []string{"B", "B"}
	report, _ = diagnosticEvidence(task)
	if report["health"] != "unknown" {
		t.Fatal(report)
	}
}

func TestMCPServiceLifecycle(t *testing.T) {
	h := newServiceRouterHarness(t)
	if status, _ := h.do("GET", "/panel-api/mcp/settings", nil, h.restricted()); status != 403 {
		t.Fatal("MCP admin:", status)
	}
	if status, data := h.do("GET", "/panel-api/mcp/settings", nil, nil); status != 200 || data["enabled"] != false {
		t.Fatal("default:", status, data)
	}
	if status, _ := h.do("PUT", "/api/mcp/settings", map[string]bool{"enabled": true}, nil); status != 200 {
		t.Fatal("enable:", status)
	}
	group, err := h.store.GetResourceBinding(t.Context(), "agent", "edge-v")
	if err != nil {
		t.Fatal(err)
	}
	grant := m.Grant{Name: "scoped", ResourceGroups: []string{group.ResourceGroupID}, AgentIDs: []string{"edge-v"}, Destinations: []string{"127.0.0.1:8096-8097"}, Domains: []string{"a.example.com"}, Ports: []string{"19820-19830"}, Actions: []string{m.Read, m.Diagnose, m.Preview, m.Create, m.Update, m.Enable, m.Disable, m.Restore, m.Retry}}
	c, _ := connectMCP(t, h, grant)
	agent, _, err := h.store.GetAgent(t.Context(), "edge-v")
	if err != nil {
		t.Fatal(err)
	}
	agent.CapabilitiesJSON = `["http_rules","l4","service_snapshot_v2","scoped_diagnosis_v1"]`
	if err := h.store.SaveAgent(t.Context(), agent); err != nil {
		t.Fatal(err)
	}
	session := &recordingTaskSession{tasks: h.tasks, agentID: "edge-v"}
	if err := h.tasks.RegisterSession(service.TaskSessionRegistration{AgentID: "edge-v", SessionID: "real", Session: session}); err != nil {
		t.Fatal(err)
	}
	cfg := map[string]any{"kind": "web", "resource_group_id": group.ResourceGroupID, "name": "Shared", "entry_agent_id": "edge-v", "frontend_url": "http://a.example.com", "path_mode": "direct", "backends": []any{map[string]any{"url": "http://127.0.0.1:8096"}}}
	preview := callMCP(t, c, "service_preview", map[string]any{"config": cfg}, "")
	if preview.Data["plan_token"] == nil {
		t.Fatal("missing preview binding")
	}
	callMCP(t, c, "service_create", map[string]any{"config": cfg, "plan_token": "stale", "request_id": "old"}, "conflict")
	if len(session.sent()) != 0 {
		t.Fatal("preview probed")
	}
	args := map[string]any{"config": cfg, "request_id": "create-a", "plan_token": preview.Data["plan_token"]}
	created := callMCP(t, c, "service_create", args, "")
	if created.ServiceID <= 0 || created.Version == "" || created.OperationID == "" {
		t.Fatalf("missing change %+v", created)
	}
	replay := callMCP(t, c, "service_create", args, "")
	if !replay.Replayed || replay.ServiceID != created.ServiceID {
		t.Fatal("duplicate publication")
	}
	cfg["name"] = "different"
	callMCP(t, c, "service_create", args, "conflict")
	id := created.ServiceID
	callMCP(t, c, "operation_get", map[string]any{"request_id": "create-a"}, "")
	update := map[string]any{"service_id": id, "version": created.Version, "request_id": "edit-a", "config": map[string]any{"name": "Edited", "backends": []any{map[string]any{"url": "http://127.0.0.1:8097"}}}}
	changed := callMCP(t, c, "service_update", update, "")
	if changed.Version == created.Version {
		t.Fatal("stale version")
	}
	update["request_id"] = "stale-a"
	callMCP(t, c, "service_update", update, "conflict")
	history := callMCP(t, c, "service_history", map[string]any{"service_id": id}, "")
	if history.Data["total"].(float64) < 2 {
		t.Fatal("missing prior change")
	}
	restored := callMCP(t, c, "service_restore", map[string]any{"service_id": id, "version": changed.Version, "history_id": created.Version, "request_id": "restore-a"}, "")
	if restored.Version == changed.Version {
		t.Fatal("no new version on restore")
	}
	check := callMCP(t, c, "service_preview", map[string]any{"action": "disable", "service_id": id, "version": restored.Version}, "")
	if check.Data["connection_impact"] != true {
		t.Fatal("missing impact")
	}
	disabled := callMCP(t, c, "service_disable", map[string]any{"service_id": id, "version": restored.Version, "request_id": "disable-a", "plan_token": check.Data["plan_token"]}, "")
	callMCP(t, c, "service_enable", map[string]any{"service_id": id, "version": disabled.Version, "request_id": "enable-a"}, "")
	task := callMCP(t, c, "service_diagnose", map[string]any{"service_id": id}, "")
	callMCP(t, c, "diagnosis_get", map[string]any{"service_id": id, "task_id": task.TaskID}, "")
	var other int
	for i, protocol := range []string{"tcp", "udp", "tcp_udp"} {
		port := map[string]any{"kind": "port", "resource_group_id": group.ResourceGroupID, "entry_agent_id": "edge-v", "listen_port": 19820 + i, "protocol": protocol, "path_mode": "direct", "backends": []any{map[string]any{"host": "127.0.0.1", "port": 8096}}}
		other = callMCP(t, c, "service_create", map[string]any{"config": port, "request_id": "port-" + strconv.Itoa(i)}, "").ServiceID
	}
	forbidden := map[string]any{"service_id": id, "request_id": "forbidden", "version": restored.Version, "config": map[string]any{"backends": []any{map[string]any{"url": "http://127.0.0.1:9999"}}}}
	callMCP(t, c, "service_update", forbidden, "permission_denied")
	reader, clientID := connectMCP(t, h, m.Grant{Name: "A", ServiceIDs: []int{id}})
	visible := callMCP(t, reader, "services_list", map[string]any{}, "")
	if visible.Data["total"] != float64(1) {
		t.Fatal("unfiltered count", visible.Data["total"])
	}
	callMCP(t, reader, "service_get", map[string]any{"service_id": other}, "permission_denied")
	callMCP(t, reader, "operation_get", map[string]any{"request_id": "create-a"}, "permission_denied")
	callMCP(t, reader, "service_update", forbidden, "permission_denied")
	group2, err := h.store.GetResourceBinding(t.Context(), "agent", "edge-r")
	if err != nil {
		t.Fatal(err)
	}
	grant.ResourceGroups = append(grant.ResourceGroups, group2.ResourceGroupID)
	grant.AgentIDs = append(grant.AgentIDs, "edge-r")
	grant.Actions = append(grant.Actions, m.Cutover)
	mover, _ := connectMCP(t, h, grant)
	current := callMCP(t, mover, "service_get", map[string]any{"service_id": id}, "")
	move := map[string]any{"service_id": id, "version": current.Version, "request_id": "move", "config": map[string]any{"entry_agent_id": "edge-r", "cutover_mode": "parallel"}}
	moved := callMCP(t, mover, "service_migrate", move, "")
	callMCP(t, c, "service_get", map[string]any{"service_id": id}, "permission_denied")
	callMCP(t, mover, "cutover_cancel", map[string]any{"service_id": id, "version": moved.Version, "request_id": "cancel"}, "")
	if status, _ := h.do("POST", "/api/mcp/clients/"+clientID+"/revoke", nil, nil); status != 200 {
		t.Fatal(status)
	}
	if _, err := reader.ListTools(t.Context(), nil); err == nil {
		t.Fatal("revoked connection survived")
	}
}
