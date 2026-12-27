package http

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/secrets"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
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
	args := map[string]any{"operation": "service_create", "request_id": "mutation", "config": map[string]any{"kind": "web", "name": "original", "entry_agent_id": "edge", "frontend_url": "http://fault.example.com", "path_mode": "direct", "backends": []any{map[string]any{"url": "http://127.0.0.1:8096"}}}}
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
	callMCP(t, writer, "apply", args, "result_unknown")
	exec("DROP TRIGGER simulate_disconnect")
	result := callMCP(t, writer, "operation_get", map[string]any{"request_id": "mutation"}, "")
	if result.ServiceID <= 0 || result.OperationID == "" || result.Version == "" {
		t.Fatal("missing committed operation", result)
	}
	if replay := callMCP(t, writer, "apply", args, ""); !replay.Replayed || replay.ServiceID != result.ServiceID {
		t.Fatal("duplicate")
	}
	update := map[string]any{"operation": "service_update", "service_id": result.ServiceID, "version": result.Version, "request_id": "edit", "config": map[string]any{"name": "blocked"}}
	exec("CREATE TRIGGER deny_audit BEFORE INSERT ON mcp_audit BEGIN SELECT RAISE(ABORT,'no audit'); END")
	callMCP(t, c, "apply", update, "unavailable")
	exec("DROP TRIGGER deny_audit")
	exec("CREATE TRIGGER deny_commit BEFORE INSERT ON mcp_audit WHEN NEW.status='committed' BEGIN SELECT RAISE(ABORT,'audit unavailable at commit'); END")
	callMCP(t, c, "apply", update, "unavailable")
	exec("DROP TRIGGER deny_commit")
	update["request_id"] = "history"
	exec("CREATE TRIGGER deny_history BEFORE INSERT ON service_history BEGIN SELECT RAISE(ABORT,'no recovery'); END")
	callMCP(t, c, "apply", update, "unavailable")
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
	agent.Name = "华东入口"
	agent.CapabilitiesJSON = `["http_rules","l4","service_snapshot_v2","scoped_diagnosis_v1"]`
	if err := h.store.SaveAgent(t.Context(), agent); err != nil {
		t.Fatal(err)
	}
	session := &recordingTaskSession{tasks: h.tasks, agentID: "edge-v"}
	if err := h.tasks.RegisterSession(service.TaskSessionRegistration{AgentID: "edge-v", SessionID: "real", Session: session}); err != nil {
		t.Fatal(err)
	}
	cfg := map[string]any{"kind": "web", "name": "Shared", "entry_agent_id": "edge-v", "frontend_url": "http://a.example.com", "path_mode": "direct", "backends": []any{map[string]any{"url": "http://127.0.0.1:8096"}}}
	preview := callMCP(t, c, "preview", map[string]any{"operation": "service_create", "config": cfg}, "")
	if preview.Data["plan_token"] == nil {
		t.Fatal("missing preview binding")
	}
	callMCP(t, c, "apply", map[string]any{"operation": "service_create", "config": cfg, "plan_token": "stale", "request_id": "old"}, "conflict")
	if len(session.sent()) != 0 {
		t.Fatal("preview probed")
	}
	args := map[string]any{"operation": "service_create", "config": cfg, "request_id": "create-a", "plan_token": preview.Data["plan_token"]}
	created := callMCP(t, c, "apply", args, "")
	if created.ServiceID <= 0 || created.Version == "" || created.OperationID == "" {
		t.Fatalf("missing change %+v", created)
	}
	replay := callMCP(t, c, "apply", args, "")
	if !replay.Replayed || replay.ServiceID != created.ServiceID {
		t.Fatal("duplicate publication")
	}
	cfg["name"] = "different"
	callMCP(t, c, "apply", args, "conflict")
	id := created.ServiceID
	callMCP(t, c, "operation_get", map[string]any{"request_id": "create-a"}, "")
	update := map[string]any{"operation": "service_update", "service_id": id, "version": created.Version, "request_id": "edit-a", "config": map[string]any{"name": "Edited", "backends": []any{map[string]any{"url": "http://127.0.0.1:8097"}}}}
	callMCP(t, c, "preview", update, "")
	changed := callMCP(t, c, "apply", update, "")
	if changed.Version == created.Version {
		t.Fatal("stale version")
	}
	update["request_id"] = "stale-a"
	callMCP(t, c, "apply", update, "conflict")
	history := callMCP(t, c, "services", map[string]any{"operation": "history", "service_id": id}, "")
	if history.Data["total"].(float64) < 2 {
		t.Fatal("missing prior change")
	}
	if raw, _ := json.Marshal(history.Data["items"]); !strings.Contains(string(raw), `"agent_name":"华东入口"`) {
		t.Fatal("missing node name in service history")
	}
	restore := map[string]any{"operation": "service_restore", "service_id": id, "version": changed.Version, "history_id": created.Version, "request_id": "restore-a"}
	callMCP(t, c, "preview", restore, "")
	restored := callMCP(t, c, "apply", restore, "")
	if restored.Version == changed.Version {
		t.Fatal("no new version on restore")
	}
	check := callMCP(t, c, "preview", map[string]any{"operation": "service_disable", "service_id": id, "version": restored.Version}, "")
	if check.Data["connection_impact"] != true {
		t.Fatal("missing impact")
	}
	disabled := callMCP(t, c, "apply", map[string]any{"operation": "service_disable", "service_id": id, "version": restored.Version, "request_id": "disable-a", "plan_token": check.Data["plan_token"]}, "")
	enable := map[string]any{"operation": "service_enable", "service_id": id, "version": disabled.Version, "request_id": "enable-a"}
	callMCP(t, c, "preview", enable, "")
	enabled := callMCP(t, c, "apply", enable, "")
	retry := map[string]any{"operation": "service_retry", "service_id": id, "version": enabled.Version, "request_id": "retry-a"}
	callMCP(t, c, "preview", retry, "")
	callMCP(t, c, "apply", retry, "")
	task := callMCP(t, c, "diagnose", map[string]any{"operation": "service", "service_id": id}, "")
	callMCP(t, c, "diagnose", map[string]any{"operation": "result", "service_id": id, "task_id": task.TaskID}, "")
	var other int
	for i, protocol := range []string{"tcp", "udp", "tcp_udp"} {
		port := map[string]any{"kind": "port", "entry_agent_id": "edge-v", "listen_port": 19820 + i, "protocol": protocol, "path_mode": "direct", "backends": []any{map[string]any{"host": "127.0.0.1", "port": 8096}}}
		other = callMCP(t, c, "apply", map[string]any{"operation": "service_create", "config": port, "request_id": "port-" + strconv.Itoa(i)}, "").ServiceID
	}
	forbidden := map[string]any{"operation": "service_update", "service_id": id, "request_id": "forbidden", "version": restored.Version, "config": map[string]any{"backends": []any{map[string]any{"url": "http://127.0.0.1:9999"}}}}
	callMCP(t, c, "apply", forbidden, "permission_denied")
	reader, clientID := connectMCP(t, h, m.Grant{Name: "A", ServiceIDs: []int{id}})
	visible := callMCP(t, reader, "services", map[string]any{"operation": "list"}, "")
	if visible.Data["total"] != float64(1) {
		t.Fatal("unfiltered count", visible.Data["total"])
	}
	callMCP(t, reader, "services", map[string]any{"operation": "get", "service_id": other}, "permission_denied")
	callMCP(t, reader, "operation_get", map[string]any{"request_id": "create-a"}, "permission_denied")
	callMCP(t, reader, "apply", forbidden, "permission_denied")
	group2, err := h.store.GetResourceBinding(t.Context(), "agent", "edge-r")
	if err != nil {
		t.Fatal(err)
	}
	grant.ResourceGroups = append(grant.ResourceGroups, group2.ResourceGroupID)
	grant.AgentIDs = append(grant.AgentIDs, "edge-r")
	grant.Actions = append(grant.Actions, m.Cutover)
	mover, _ := connectMCP(t, h, grant)
	current := callMCP(t, mover, "services", map[string]any{"operation": "get", "service_id": id}, "")
	move := map[string]any{"operation": "service_migrate", "service_id": id, "version": current.Version, "request_id": "move", "config": map[string]any{"entry_agent_id": "edge-r", "cutover_mode": "parallel"}}
	callMCP(t, mover, "preview", move, "")
	moved := callMCP(t, mover, "apply", move, "")
	callMCP(t, c, "services", map[string]any{"operation": "get", "service_id": id}, "permission_denied")
	cancel := map[string]any{"operation": "cutover_cancel", "service_id": id, "version": moved.Version, "request_id": "cancel"}
	callMCP(t, mover, "preview", cancel, "")
	cancelled := callMCP(t, mover, "apply", cancel, "")
	move["request_id"], move["version"] = "move-again", cancelled.Version
	moved = callMCP(t, mover, "apply", move, "")
	// Simulate the destination heartbeat after it applies the new entry.
	target, found, err := h.store.GetAgent(t.Context(), "edge-r")
	if err != nil || !found {
		t.Fatalf("missing target revision: %v", err)
	}
	stored, found, err := h.store.GetService(t.Context(), id)
	if err != nil || !found || stored.EntryAgentID != "edge-r" {
		t.Fatalf("missing migrated service: %v", err)
	}
	target.DesiredRevision = stored.Revision
	target.LastApplyRevision, target.CurrentRevision = target.DesiredRevision, target.DesiredRevision
	target.LastApplyStatus = "success"
	if err := h.store.SaveAgent(t.Context(), target); err != nil {
		t.Fatal(err)
	}
	service.DefaultInvalidationBus().Invalidate()
	complete := callMCP(t, mover, "preview", map[string]any{"operation": "cutover_complete", "service_id": id, "version": moved.Version}, "")
	callMCP(t, mover, "apply", map[string]any{"operation": "cutover_complete", "service_id": id, "version": moved.Version, "request_id": "finish", "plan_token": complete.Data["plan_token"]}, "")
	if got := callMCP(t, mover, "services", map[string]any{"operation": "get", "service_id": id}, ""); got.Data["entry_agent_id"] != "edge-r" {
		t.Fatal("new entry not retained")
	}
	if status, _ := h.do("POST", "/api/mcp/clients/"+clientID+"/revoke", nil, nil); status != 200 {
		t.Fatal(status)
	}
	if _, err := reader.ListTools(t.Context(), nil); err == nil {
		t.Fatal("revoked connection survived")
	}
}

func TestMCPReadOnlyObservabilityHelpers(t *testing.T) {
	for _, cert := range []service.ManagedCertificate{
		{ID: 1, Domain: "relay.example.com", Usage: "relay_ca"},
		{ID: 2, Domain: "relay.example.com", Usage: "relay_tunnel"},
		{ID: 3, Domain: "internal.example.com", CertificateType: "internal_ca"},
		{ID: 4, Domain: "__relay-ca.internal", Usage: "https"},
		{ID: 5, Domain: "x.example.com", Tags: []string{"system:relay-ca"}},
		{ID: 6, Domain: "y.example.com", Tags: []string{"system", "relay-ca"}},
	} {
		if !isInternalSystemCertificate(cert) {
			t.Fatalf("expected internal certificate to be filtered: %+v", cert)
		}
	}
	if isInternalSystemCertificate(service.ManagedCertificate{ID: 7, Domain: "app.example.com", Usage: "https", CertificateType: "acme"}) {
		t.Fatal("public HTTPS certificate was misclassified as internal")
	}
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	if days, ok := certificateDaysRemaining("2027-01-01T12:00:00Z", now); !ok || days != 10 {
		t.Fatalf("unexpected days_remaining: %d %v", days, ok)
	}
	if _, ok := certificateDaysRemaining("not-a-timestamp", now); ok {
		t.Fatal("accepted invalid timestamp")
	}
	// Query matching must ignore unprojected sensitive fields.
	node := service.AgentSummary{
		ID: "edge-1", Name: "Edge One", Status: "online",
		AgentURL: "https://user:secret@internal.host", OutboundProxyURL: "http://proxy.internal",
		LastApplyMessage: "secret-apply-detail",
	}
	if mcpNodeMatchesQuery(node, "secret-apply-detail") || mcpNodeMatchesQuery(node, "proxy.internal") || mcpNodeMatchesQuery(node, "internal.host") {
		t.Fatal("node query matched unprojected sensitive fields")
	}
	if !mcpNodeMatchesQuery(node, "edge-1") {
		t.Fatal("node query failed to match agent_id")
	}
	cert := service.ManagedCertificate{
		ID: 10, Domain: "public.example.com", Status: "active",
		LastError: "acme-secret-error", MaterialHash: "deadbeef1234",
	}
	if mcpCertificateMatchesQuery(cert, "acme-secret-error") || mcpCertificateMatchesQuery(cert, "deadbeef1234") {
		t.Fatal("certificate query matched unprojected fields")
	}
	alert := service.AlertDelivery{
		EventType: "node.offline", Status: "failed", TargetID: "edge-1",
		Title: "Node offline", Summary: "Edge offline", ChannelType: "webhook",
		ChannelName: "secret-webhook-channel", ErrorMessage: "https://hooks.internal/secret-token",
	}
	if mcpAlertMatchesQuery(alert, nil, "secret-webhook-channel") || mcpAlertMatchesQuery(alert, nil, "hooks.internal") {
		t.Fatal("alert query matched unprojected channel/error fields")
	}

	healthSummary := "服务 #101 的第 1 个后端异常，故障开始于 2026-12-22T12:00:00Z，详情 /services/101?tab=diagnostics"
	wantSanitized := "服务 #101 的第 1 个后端异常，故障开始于 2026-12-22T12:00:00Z，详情 /services/101"
	if got := sanitizeMCPAlertSummary(healthSummary); got != wantSanitized {
		t.Fatalf("sanitizeMCPAlertSummary(%q) = %q, want %q", healthSummary, got, wantSanitized)
	}
	if got := sanitizeMCPAlertSummary("/services/42?tab=diagnostics"); got != "/services/42" {
		t.Fatalf("standalone diagnostics link not sanitized: %q", got)
	}
	for _, untouched := range []string{
		"详情 /services/101?tab=diagnostics&token=secret",
		"详情 /services/101?foo=bar",
		"详情 https://evil.example/services/101?tab=diagnostics",
	} {
		if got := sanitizeMCPAlertSummary(untouched); got != untouched {
			t.Fatalf("sanitizeMCPAlertSummary unexpectedly modified %q -> %q", untouched, got)
		}
	}
	healthAlert := service.AlertDelivery{
		EventType: service.AlertEventBackendUnhealthy, Status: "sent", TargetID: "101",
		Title: "服务后端异常", Summary: healthSummary, ChannelType: "webhook",
	}
	if mcpAlertMatchesQuery(healthAlert, nil, "tab=diagnostics") {
		t.Fatal("alert query matched stripped diagnostics query suffix")
	}
	if !mcpAlertMatchesQuery(healthAlert, nil, "/services/101") || !mcpAlertMatchesQuery(healthAlert, nil, "故障开始于") {
		t.Fatal("alert query failed to match sanitized health summary")
	}
}

func TestMCPReadOnlyObservabilityTools(t *testing.T) {
	ctx := t.Context()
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

	now := time.Now().UTC()
	for _, row := range []storage.AgentRow{
		{
			ID: "edge-v", Name: "Visible Edge", AgentURL: "https://admin:pass@edge-v.internal:9443",
			OutboundProxyURL: "http://proxy.internal:3128", Version: "1.2.3", DesiredVersion: "1.2.4", Platform: "linux-amd64",
			Mode: "pull", DesiredRevision: 5, CurrentRevision: 5, LastApplyStatus: "applied",
			LastApplyMessage: "secret-apply-message-marked", LastSeenAt: now.Format(time.RFC3339),
			AgentToken: "edge-v-secret-token", CapabilitiesJSON: `["http_rules","l4","service_snapshot_v2"]`,
			TagsJSON: `["prod","edge"]`, DdnsConfigJSON: `{"enabled":true,"provider":"cloudflare","api_token":"ddns-secret-marked"}`,
		},
		{
			ID: "edge-v2", Name: "Visible Edge Two", AgentURL: "https://edge-v2.internal:9443",
			Version: "1.2.4", Platform: "linux-arm64", Mode: "pull",
			LastSeenAt: now.Format(time.RFC3339), AgentToken: "edge-v2-secret-token",
			CapabilitiesJSON: `["http_rules","l4","service_snapshot_v2"]`, TagsJSON: `["staging"]`,
		},
		{
			ID: "edge-r", Name: "Hidden Edge", AgentURL: "https://edge-r.internal:9443",
			Version: "1.2.3", Platform: "linux-amd64", Mode: "pull",
			LastSeenAt: now.Format(time.RFC3339), AgentToken: "edge-r-secret-token",
			CapabilitiesJSON: `["http_rules","l4","service_snapshot_v2"]`, TagsJSON: `["hidden"]`,
		},
	} {
		if err := store.SaveAgent(ctx, row); err != nil {
			t.Fatal(err)
		}
	}

	manager := authz.NewManager(store, authz.Options{})
	if err := manager.EnsureDefaults(ctx); err != nil {
		t.Fatal(err)
	}
	visibleGroup, err := manager.CreateResourceGroup(ctx, "visible-obs", "")
	if err != nil {
		t.Fatal(err)
	}
	hiddenGroup, err := manager.CreateResourceGroup(ctx, "hidden-obs", "")
	if err != nil {
		t.Fatal(err)
	}
	adminActor := authz.BootstrapActor()
	if err := manager.BindResource(ctx, adminActor, "agent", "edge-v", visibleGroup.ID); err != nil {
		t.Fatal(err)
	}
	if err := manager.BindResource(ctx, adminActor, "agent", "edge-v2", visibleGroup.ID); err != nil {
		t.Fatal(err)
	}
	if err := manager.BindResource(ctx, adminActor, "agent", "edge-r", hiddenGroup.ID); err != nil {
		t.Fatal(err)
	}

	// Create 2 visible services on edge-v and 1 hidden service on edge-r.
	svcA := storage.Service{
		ID: 101, Revision: 1, ConfigVersion: "genA.1", Kind: storage.ServiceKindWeb,
		Name: "App A", EntryAgentID: "edge-v", Enabled: true,
		Entry:    storage.ServiceEntryPoint{FrontendURL: "https://app-a.example.com"},
		Backends: []storage.ServiceBackend{{URL: "http://127.0.0.1:8096"}},
	}
	svcB := storage.Service{
		ID: 102, Revision: 1, ConfigVersion: "genB.1", Kind: storage.ServiceKindWeb,
		Name: "App B", EntryAgentID: "edge-v", Enabled: true,
		Entry:    storage.ServiceEntryPoint{FrontendURL: "https://app-b.example.com"},
		Backends: []storage.ServiceBackend{{URL: "http://127.0.0.1:8097"}},
	}
	svcHidden := storage.Service{
		ID: 103, Revision: 1, ConfigVersion: "genH.1", Kind: storage.ServiceKindWeb,
		Name: "Secret App", EntryAgentID: "edge-r", Enabled: true,
		Entry:    storage.ServiceEntryPoint{FrontendURL: "https://hidden.example.com"},
		Backends: []storage.ServiceBackend{{URL: "http://127.0.0.1:8098"}},
	}
	if err := store.SaveServices(ctx, []storage.Service{svcA, svcB, svcHidden}); err != nil {
		t.Fatal(err)
	}
	savedA, found, err := store.GetService(ctx, 101)
	if err != nil || !found {
		t.Fatalf("get saved svc 101: %v %v", found, err)
	}
	savedB, found, err := store.GetService(ctx, 102)
	if err != nil || !found {
		t.Fatalf("get saved svc 102: %v %v", found, err)
	}
	savedH, found, err := store.GetService(ctx, 103)
	if err != nil || !found {
		t.Fatalf("get saved svc 103: %v %v", found, err)
	}
	genA, _, _ := strings.Cut(savedA.ConfigVersion, ".")
	genB, _, _ := strings.Cut(savedB.ConfigVersion, ".")
	genH, _, _ := strings.Cut(savedH.ConfigVersion, ".")
	if err := manager.BindResource(ctx, adminActor, "http_rule", "edge-v:101", visibleGroup.ID); err != nil {
		t.Fatal(err)
	}
	if err := manager.BindResource(ctx, adminActor, "http_rule", "edge-v:102", visibleGroup.ID); err != nil {
		t.Fatal(err)
	}
	if err := manager.BindResource(ctx, adminActor, "http_rule", "edge-r:103", hiddenGroup.ID); err != nil {
		t.Fatal(err)
	}

	// Seed certificates: public visible, unused visible, multi-agent (edge-v + edge-v2), hidden, and internal relay CA/tunnel.
	notAfter := now.Add(30 * 24 * time.Hour).Format(time.RFC3339)
	certs := []storage.ManagedCertificateRow{
		{ID: 11, Domain: "app-a.example.com", Enabled: true, Scope: "domain", IssuerMode: "local_http01", TargetAgentIDs: `["edge-v"]`, Status: "active", Usage: "https", CertificateType: "acme", NotAfter: notAfter, TagsJSON: `["prod"]`, MaterialHash: "hash-secret-a"},
		{ID: 12, Domain: "app-b.example.com", Enabled: true, Scope: "domain", IssuerMode: "local_http01", TargetAgentIDs: `["edge-v"]`, Status: "active", Usage: "https", CertificateType: "acme", NotAfter: notAfter, TagsJSON: `["staging"]`, MaterialHash: "hash-secret-b"},
		{ID: 13, Domain: "multi-agent.example.com", Enabled: true, Scope: "domain", IssuerMode: "local_http01", TargetAgentIDs: `["edge-v","edge-v2"]`, Status: "active", Usage: "https", CertificateType: "acme", NotAfter: notAfter},
		{ID: 14, Domain: "hidden.example.com", Enabled: true, Scope: "domain", IssuerMode: "local_http01", TargetAgentIDs: `["edge-r"]`, Status: "active", Usage: "https", CertificateType: "acme", NotAfter: notAfter},
		{ID: 15, Domain: "__relay-ca.internal", Enabled: true, Scope: "domain", IssuerMode: "local_http01", TargetAgentIDs: `["edge-v"]`, Status: "active", Usage: "relay_ca", CertificateType: "internal_ca", SelfSigned: true, NotAfter: notAfter},
		{ID: 16, Domain: "relay-leaf.internal", Enabled: true, Scope: "domain", IssuerMode: "local_http01", TargetAgentIDs: `["edge-v"]`, Status: "active", Usage: "relay_tunnel", CertificateType: "internal_ca", NotAfter: notAfter},
	}
	if err := store.SaveManagedCertificates(ctx, certs); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveManagedCertificateMaterial(ctx, "app-a.example.com", storage.ManagedCertificateBundle{
		Domain:  "app-a.example.com",
		CertPEM: "-----BEGIN CERTIFICATE-----\nPUBLIC-CERT-MATERIAL-MARKED\n-----END CERTIFICATE-----",
		KeyPEM:  "-----BEGIN PRIVATE KEY-----\nPRIVATE-KEY-MATERIAL-MARKED\n-----END PRIVATE KEY-----",
	}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"11", "12", "13", "15", "16"} {
		if err := manager.BindResource(ctx, adminActor, "certificate", id, visibleGroup.ID); err != nil {
			t.Fatal(err)
		}
	}
	if err := manager.BindResource(ctx, adminActor, "certificate", "14", hiddenGroup.ID); err != nil {
		t.Fatal(err)
	}

	// Seed alert deliveries across all event categories, including real serviceHealthAlert summaries.
	deliveries := []storage.AlertDeliveryRow{
		{ChannelID: "ch-1", ChannelName: "secret-hook-channel", ChannelType: "webhook", EventType: service.AlertEventBackendUnhealthy, TargetID: "101", DedupKey: "service.backend_unhealthy:" + genA + ":101", Severity: "critical", Title: "服务后端异常", Summary: "服务 #101 的第 1 个后端异常，故障开始于 2026-12-22T12:00:00Z，详情 /services/101?tab=diagnostics", Status: "sent", Attempts: 1, ErrorMessage: "https://hooks.internal/secret-webhook-token", CreatedAt: now.Add(-1 * time.Minute)},
		{ChannelID: "ch-1", ChannelName: "secret-hook-channel", ChannelType: "webhook", EventType: service.AlertEventBackendRecovered, TargetID: "101", DedupKey: "service.backend_recovered:" + genA + ":101", Severity: "info", Title: "服务后端恢复", Summary: "服务 #101 的第 1 个后端恢复，故障开始于 2026-12-22T12:00:00Z，详情 /services/101?tab=diagnostics", Status: "sent", Attempts: 1, CreatedAt: now.Add(-1*time.Minute - 30*time.Second)},
		{ChannelID: "ch-1", ChannelName: "secret-hook-channel", ChannelType: "webhook", EventType: service.AlertEventBackendUnhealthy, TargetID: "101", DedupKey: "service.backend_unhealthy:oldGen:101", Severity: "critical", Title: "Stale Gen App A", Summary: "Old gen alert", Status: "sent", Attempts: 1, CreatedAt: now.Add(-2 * time.Minute)},
		{ChannelID: "ch-1", ChannelName: "secret-hook-channel", ChannelType: "webhook", EventType: service.AlertEventBackendUnhealthy, TargetID: "102", DedupKey: "service.backend_unhealthy:" + genB + ":102", Severity: "warning", Title: "App B unhealthy", Summary: "Backend B down /services/102?tab=diagnostics&secret=marked-query", Status: "failed", Attempts: 2, CreatedAt: now.Add(-3 * time.Minute)},
		{ChannelID: "ch-1", ChannelName: "secret-hook-channel", ChannelType: "webhook", EventType: service.AlertEventBackendUnhealthy, TargetID: "103", DedupKey: "service.backend_unhealthy:" + genH + ":103", Severity: "critical", Title: "Hidden App unhealthy", Summary: "Hidden down", Status: "sent", Attempts: 1, CreatedAt: now.Add(-4 * time.Minute)},
		{ChannelID: "ch-1", ChannelName: "secret-hook-channel", ChannelType: "webhook", EventType: service.AlertEventNodeOffline, TargetID: "edge-v", DedupKey: "node.offline:edge-v", Severity: "critical", Title: "Visible Edge offline", Summary: "Node edge-v offline", Status: "sent", Attempts: 1, CreatedAt: now.Add(-5 * time.Minute)},
		{ChannelID: "ch-1", ChannelName: "secret-hook-channel", ChannelType: "webhook", EventType: service.AlertEventNodeOffline, TargetID: "edge-v2", DedupKey: "node.offline:edge-v2", Severity: "critical", Title: "Visible Edge Two offline", Summary: "Node edge-v2 offline", Status: "sent", Attempts: 1, CreatedAt: now.Add(-5*time.Minute - 30*time.Second)},
		{ChannelID: "ch-1", ChannelName: "secret-hook-channel", ChannelType: "webhook", EventType: service.AlertEventNodeOffline, TargetID: "edge-r", DedupKey: "node.offline:edge-r", Severity: "critical", Title: "Hidden Edge offline", Summary: "Node edge-r offline", Status: "sent", Attempts: 1, CreatedAt: now.Add(-6 * time.Minute)},
		{ChannelID: "ch-1", ChannelName: "secret-hook-channel", ChannelType: "webhook", EventType: service.AlertEventTrafficQuotaWarning, TargetID: "edge-v", DedupKey: "traffic.quota_warning:edge-v", Severity: "warning", Title: "Visible Edge quota", Summary: "80% used", Status: "sent", Attempts: 1, CreatedAt: now.Add(-7 * time.Minute)},
		{ChannelID: "ch-1", ChannelName: "secret-hook-channel", ChannelType: "webhook", EventType: service.AlertEventCertExpiring, TargetID: "11", DedupKey: "cert.expiring:11", Severity: "warning", Title: "Cert A expiring", Summary: "Expires soon", Status: "sent", Attempts: 1, CreatedAt: now.Add(-8 * time.Minute)},
		{ChannelID: "ch-1", ChannelName: "secret-hook-channel", ChannelType: "webhook", EventType: service.AlertEventCertExpiring, TargetID: "14", DedupKey: "cert.expiring:14", Severity: "warning", Title: "Hidden Cert expiring", Summary: "Hidden cert", Status: "sent", Attempts: 1, CreatedAt: now.Add(-9 * time.Minute)},
		{ChannelID: "ch-1", ChannelName: "secret-hook-channel", ChannelType: "webhook", EventType: service.AlertEventCertExpiring, TargetID: "15", DedupKey: "cert.expiring:15", Severity: "warning", Title: "Internal Relay CA expiring", Summary: "Relay CA", Status: "sent", Attempts: 1, CreatedAt: now.Add(-10 * time.Minute)},
		{ChannelID: "ch-1", ChannelName: "secret-hook-channel", ChannelType: "webhook", EventType: service.AlertEventTest, TargetID: "ch-1", DedupKey: "alert.test:ch-1", Severity: "info", Title: "Test alert", Summary: "Manual channel test", Status: "sent", Attempts: 1, CreatedAt: now.Add(-11 * time.Minute)},
		{ChannelID: "ch-1", ChannelName: "secret-hook-channel", ChannelType: "webhook", EventType: service.AlertEventPKIAlert, TargetID: "pki-root", DedupKey: "pki.alert:root", Severity: "warning", Title: "PKI alert", Summary: "Internal PKI", Status: "sent", Attempts: 1, CreatedAt: now.Add(-12 * time.Minute)},
	}
	for _, d := range deliveries {
		if _, err := store.RecordAlertDelivery(ctx, d); err != nil {
			t.Fatal(err)
		}
	}

	handler, err := NewRouter(Dependencies{Config: cfg, AuditStore: store})
	if err != nil {
		t.Fatal(err)
	}
	if closer, ok := handler.(interface{ Close() error }); ok {
		t.Cleanup(func() { _ = closer.Close() })
	}
	h := serviceRouterHarness{t: t, store: store, handler: handler}

	// Settings report the complete catalog and versions supported by the SDK.
	status, settingsData := h.do("GET", "/panel-api/mcp/settings", nil, nil)
	if status != 200 {
		t.Fatalf("GET settings: %d %v", status, settingsData)
	}
	var tools []m.ToolSummary
	rawTools, err := json.Marshal(settingsData["tools"])
	if err != nil || json.Unmarshal(rawTools, &tools) != nil {
		t.Fatal("invalid settings tool catalog")
	}
	settingsCatalog := map[string][]string{}
	for _, tool := range tools {
		if _, exists := settingsCatalog[tool.Name]; exists {
			t.Fatalf("duplicate tool %s in settings", tool.Name)
		}
		settingsCatalog[tool.Name] = nil
		for _, op := range tool.Operations {
			settingsCatalog[tool.Name] = append(settingsCatalog[tool.Name], op.Name)
		}
	}
	assertMCPCatalog(t, settingsCatalog, fullMCPCatalog())
	if versions, ok := settingsData["protocol_versions"].([]any); !ok || !slices.Contains(versions, any("2026-07-28")) {
		t.Fatal("missing protocol versions")
	}
	if status, _ := h.do("PUT", "/api/mcp/settings", map[string]bool{"enabled": true}, nil); status != 200 {
		t.Fatalf("enable mcp: %d", status)
	}

	// 1) Group + Agent scoped read-only client (visibleGroup intersected with AgentIDs=["edge-v"]).
	scopedClient, _ := connectMCP(t, h, m.Grant{Name: "group-agent-obs", Actions: []string{m.Read}, ResourceGroups: []string{visibleGroup.ID}, AgentIDs: []string{"edge-v"}})

	overview := callMCP(t, scopedClient, "ops_overview", map[string]any{}, "")
	counts := overview.Data["counts"].(map[string]any)
	if counts["nodes"] != float64(1) || counts["certificates"] != float64(2) {
		t.Fatal("incorrect scoped counts", counts)
	}
	node := callMCP(t, scopedClient, "infrastructure", map[string]any{"operation": "node", "agent_id": "edge-v"}, "")
	if node.Data["agent_id"] != "edge-v" {
		t.Fatal("wrong node")
	}
	if _, ok := node.Data["package_sync_status"]; !ok || node.Data["version"] != "1.2.3" || node.Data["desired_version"] != "1.2.4" {
		t.Fatal("missing node package state")
	}
	callMCP(t, scopedClient, "infrastructure", map[string]any{"operation": "node", "agent_id": "edge-v2"}, "permission_denied")
	cert := callMCP(t, scopedClient, "infrastructure", map[string]any{"operation": "certificate", "certificate_id": 11}, "")
	if cert.Data["certificate_id"] != float64(11) {
		t.Fatal("wrong certificate")
	}
	for _, id := range []int{13, 14, 15, 16} {
		callMCP(t, scopedClient, "infrastructure", map[string]any{"operation": "certificate", "certificate_id": id}, "permission_denied")
	}
	views, _ := json.Marshal([]m.Result{overview, node, cert})
	for _, hidden := range []string{"edge-v2", "edge-r", "edge-v.internal", "proxy.internal", "secret-apply-message-marked", "ddns-secret-marked", "material_hash", "private_key", "last_error"} {
		if strings.Contains(string(views), hidden) {
			t.Errorf("scoped read disclosed %s", hidden)
		}
	}

	// nodes_list: sees edge-v only (NOT edge-v2, NOT edge-r), no sensitive fields.
	nodesRes := callMCP(t, scopedClient, "infrastructure", map[string]any{"operation": "nodes"}, "")
	nodesJSON, _ := json.Marshal(nodesRes)
	nodesRaw := string(nodesJSON)
	if nodesRes.Data["total"] != float64(1) || !strings.Contains(nodesRaw, `"agent_id":"edge-v"`) {
		t.Fatalf("unexpected scoped nodes_list: %s", nodesRaw)
	}
	for _, forbidden := range []string{"edge-v2", "edge-r", "edge-v.internal", "proxy.internal", "secret-apply-message-marked", "ddns-secret-marked", "edge-v-secret-token", "agent_url", "outbound_proxy_url", "ddns_config", "last_apply_message"} {
		if strings.Contains(nodesRaw, forbidden) {
			t.Fatalf("nodes_list leaked %q: %s", forbidden, nodesRaw)
		}
	}

	// certificates_list: sees cert 11 and 12 only; excludes multi-agent cert 13 (targets edge-v2 outside AgentIDs), hidden (14), and internal relay certs (15, 16); no PEM/private key.
	certsRes := callMCP(t, scopedClient, "infrastructure", map[string]any{"operation": "certificates"}, "")
	certsJSON, _ := json.Marshal(certsRes)
	certsRaw := string(certsJSON)
	if certsRes.Data["total"] != float64(2) || !strings.Contains(certsRaw, "app-a.example.com") || !strings.Contains(certsRaw, "app-b.example.com") {
		t.Fatalf("unexpected scoped certificates_list: %s", certsRaw)
	}
	for _, forbidden := range []string{"multi-agent.example.com", "hidden.example.com", "__relay-ca.internal", "relay-leaf.internal", "PUBLIC-CERT-MATERIAL-MARKED", "PRIVATE-KEY-MATERIAL-MARKED", "BEGIN PRIVATE KEY", "BEGIN CERTIFICATE", "hash-secret-a"} {
		if strings.Contains(certsRaw, forbidden) {
			t.Fatalf("certificates_list leaked %q: %s", forbidden, certsRaw)
		}
	}
	// Filter certificates_list by service_id=101 -> only cert 11.
	certsSvcA := callMCP(t, scopedClient, "infrastructure", map[string]any{"operation": "certificates", "service_id": 101}, "")
	if certsSvcA.Data["total"] != float64(1) {
		t.Fatalf("expected 1 cert for service 101, got %+v", certsSvcA.Data)
	}
	// Unauthorized service_id=103 rejected.
	callMCP(t, scopedClient, "infrastructure", map[string]any{"operation": "certificates", "service_id": 103}, "permission_denied")

	// alerts_list: sees 101 unhealthy+recovered (current gen), 102, edge-v node.offline, edge-v traffic, cert 11 -> 6 deliveries (excludes edge-v2, edge-r, stale-gen, hidden, internal cert, test, pki).
	alertsRes := callMCP(t, scopedClient, "notifications", map[string]any{"operation": "alerts"}, "")
	alertsJSON, _ := json.Marshal(alertsRes)
	alertsRaw := string(alertsJSON)
	if alertsRes.Data["total"] != float64(6) {
		t.Fatalf("expected 6 visible alerts for scoped client, got %v: %s", alertsRes.Data["total"], alertsRaw)
	}
	for _, forbidden := range []string{"edge-v2", "Stale Gen App A", "Hidden App", "Hidden Edge", "Hidden Cert", "Internal Relay CA", "Test alert", "PKI alert", "secret-hook-channel", "hooks.internal", "secret-webhook-token", "marked-query", "?tab=diagnostics"} {
		if strings.Contains(alertsRaw, forbidden) {
			t.Fatalf("alerts_list leaked %q: %s", forbidden, alertsRaw)
		}
	}
	// Verify real serviceHealthAlert summaries survive output firewall unredacted while arbitrary query strings stay redacted.
	alertItems, _ := alertsRes.Data["items"].([]any)
	var sawUnhealthySummary, sawRecoveredSummary, sawRedactedQuery bool
	for _, rawItem := range alertItems {
		item, _ := rawItem.(map[string]any)
		summary, _ := item["summary"].(string)
		switch item["event_type"] {
		case service.AlertEventBackendUnhealthy:
			if item["target_id"] == "101" {
				if summary != "服务 #101 的第 1 个后端异常，故障开始于 2026-12-22T12:00:00Z，详情 /services/101" {
					t.Fatalf("real unhealthy alert summary unexpectedly modified or redacted: %q", summary)
				}
				sawUnhealthySummary = true
			} else if item["target_id"] == "102" {
				if summary != "[REDACTED]" {
					t.Fatalf("arbitrary query string summary was not redacted: %q", summary)
				}
				sawRedactedQuery = true
			}
		case service.AlertEventBackendRecovered:
			if item["target_id"] == "101" {
				if summary != "服务 #101 的第 1 个后端恢复，故障开始于 2026-12-22T12:00:00Z，详情 /services/101" {
					t.Fatalf("real recovered alert summary unexpectedly modified or redacted: %q", summary)
				}
				sawRecoveredSummary = true
			}
		}
	}
	if !sawUnhealthySummary || !sawRecoveredSummary || !sawRedactedQuery {
		t.Fatalf("missing expected alert summary checks: unhealthy=%v recovered=%v redacted=%v raw=%s", sawUnhealthySummary, sawRecoveredSummary, sawRedactedQuery, alertsRaw)
	}
	// Filtering alerts_list by service_id=101 returns only alerts affecting App A (101 unhealthy, 101 recovered, edge-v node, edge-v traffic, cert 11 = 5 alerts).
	alertsSvcA := callMCP(t, scopedClient, "notifications", map[string]any{"operation": "alerts", "service_id": 101}, "")
	alertsSvcARaw, _ := json.Marshal(alertsSvcA)
	if alertsSvcA.Data["total"] != float64(5) || strings.Contains(string(alertsSvcARaw), "App B unhealthy") {
		t.Fatalf("unexpected alerts_list for service 101: %s", alertsSvcARaw)
	}
	// Querying stripped "?tab=diagnostics" suffix does not match service 101 alerts, whereas querying "/services/101" matches both health alerts.
	if res := callMCP(t, scopedClient, "notifications", map[string]any{"operation": "alerts", "service_id": 101, "query": "tab=diagnostics"}, ""); res.Data["total"] != float64(0) {
		t.Fatalf("expected 0 alerts matching stripped query suffix, got %+v", res.Data)
	}
	if res := callMCP(t, scopedClient, "notifications", map[string]any{"operation": "alerts", "service_id": 101, "query": "/services/101"}, ""); res.Data["total"] != float64(2) {
		t.Fatalf("expected 2 alerts matching sanitized /services/101 summary, got %+v", res.Data)
	}
	callMCP(t, scopedClient, "notifications", map[string]any{"operation": "alerts", "service_id": 103}, "permission_denied")

	// 2) Group-only client sees both edge-v and edge-v2, and cert 13, but never edge-r or internal certs.
	groupOnly, _ := connectMCP(t, h, m.Grant{Name: "group-only-obs", Actions: []string{m.Read}, ResourceGroups: []string{visibleGroup.ID}})
	groupNodes := callMCP(t, groupOnly, "infrastructure", map[string]any{"operation": "nodes"}, "")
	if groupNodes.Data["total"] != float64(2) {
		t.Fatalf("expected 2 nodes in visible group, got %+v", groupNodes.Data)
	}
	groupCerts := callMCP(t, groupOnly, "infrastructure", map[string]any{"operation": "certificates"}, "")
	if groupCerts.Data["total"] != float64(3) {
		t.Fatalf("expected 3 public certs in visible group, got %+v", groupCerts.Data)
	}

	// 3) Service-pinned read-only client (pinned strictly to service 101).
	pinnedStatus, pinnedIssued := h.do("POST", "/panel-api/mcp/clients", m.Grant{Name: "svc101-obs", Actions: []string{m.Read}, ServiceIDs: []int{101}}, nil)
	if pinnedStatus != 200 {
		t.Fatalf("issue pinned client: %d %v", pinnedStatus, pinnedIssued)
	}
	pinnedToken := pinnedIssued["token"].(string)
	connectWithToken := func(handler http.Handler, secret string) *mcp.ClientSession {
		t.Helper()
		srv := httptest.NewServer(handler)
		t.Cleanup(srv.Close)
		client := mcp.NewClient(&mcp.Implementation{Name: "control-plane-test", Version: "1"}, nil)
		sess, err := client.Connect(t.Context(), &mcp.StreamableClientTransport{Endpoint: srv.URL + "/mcp", HTTPClient: &http.Client{Transport: mcpTestTransport(secret), Timeout: 10 * time.Second}, DisableStandaloneSSE: true, MaxRetries: -1}, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = sess.Close() })
		return sess
	}
	pinnedClient := connectWithToken(h.handler, pinnedToken)

	pinnedNodes := callMCP(t, pinnedClient, "infrastructure", map[string]any{"operation": "nodes"}, "")
	pinnedNodesRaw, _ := json.Marshal(pinnedNodes)
	if pinnedNodes.Data["total"] != float64(1) || strings.Contains(string(pinnedNodesRaw), "edge-v2") {
		t.Fatalf("expected only edge-v for pinned service 101, got %s", pinnedNodesRaw)
	}
	pinnedCerts := callMCP(t, pinnedClient, "infrastructure", map[string]any{"operation": "certificates"}, "")
	pinnedCertsRaw, _ := json.Marshal(pinnedCerts)
	if pinnedCerts.Data["total"] != float64(1) || !strings.Contains(string(pinnedCertsRaw), "app-a.example.com") || strings.Contains(string(pinnedCertsRaw), "app-b.example.com") {
		t.Fatalf("pinned client saw unrelated certificate: %s", pinnedCertsRaw)
	}
	pinnedAlerts := callMCP(t, pinnedClient, "notifications", map[string]any{"operation": "alerts"}, "")
	pinnedAlertsRaw, _ := json.Marshal(pinnedAlerts)
	if pinnedAlerts.Data["total"] != float64(5) || strings.Contains(string(pinnedAlertsRaw), "App B") {
		t.Fatalf("pinned client saw unrelated service alert or reference: %s", pinnedAlertsRaw)
	}

	// Verify filtering and pagination across the 3 new tools.
	pagedAlerts := callMCP(t, groupOnly, "notifications", map[string]any{"operation": "alerts", "status": "failed", "event_type": service.AlertEventBackendUnhealthy, "page": 1, "page_size": 1}, "")
	if pagedAlerts.Data["total"] != float64(1) {
		t.Fatalf("expected 1 failed backend alert, got %+v", pagedAlerts.Data)
	}
	pagedNodes := callMCP(t, groupOnly, "infrastructure", map[string]any{"operation": "nodes", "tag": "staging", "page": 1, "page_size": 1}, "")
	pagedNodesRaw, _ := json.Marshal(pagedNodes)
	if pagedNodes.Data["total"] != float64(1) || !strings.Contains(string(pagedNodesRaw), `"agent_id":"edge-v2"`) {
		t.Fatalf("expected edge-v2 for staging tag filter, got %s", pagedNodesRaw)
	}
	pagedCerts := callMCP(t, groupOnly, "infrastructure", map[string]any{"operation": "certificates", "tag": "prod", "query": "app-a", "page": 1, "page_size": 1}, "")
	if pagedCerts.Data["total"] != float64(1) {
		t.Fatalf("expected 1 cert for prod+app-a filter, got %+v", pagedCerts.Data)
	}

	// Reusing service ID 101 with a new generation must hide nodes, certificates and alerts from the old pinned client.
	if err := store.DeleteService(ctx, 101); err != nil {
		t.Fatal(err)
	}
	recreated := svcA
	recreated.ConfigVersion = "genNew.1"
	if err := store.SaveServices(ctx, []storage.Service{recreated}); err != nil {
		t.Fatal(err)
	}
	reloadedA, found, err := store.GetService(ctx, 101)
	if err != nil || !found {
		t.Fatalf("get recreated service 101: %v %v", found, err)
	}
	if newGen, _, _ := strings.Cut(reloadedA.ConfigVersion, "."); newGen == genA {
		t.Fatalf("expected new generation for recreated service 101, still %s", newGen)
	}
	restartedHandler, err := NewRouter(Dependencies{Config: cfg, AuditStore: store})
	if err != nil {
		t.Fatal(err)
	}
	if closer, ok := restartedHandler.(interface{ Close() error }); ok {
		t.Cleanup(func() { _ = closer.Close() })
	}
	pinnedAfterRestart := connectWithToken(restartedHandler, pinnedToken)
	if afterNodes := callMCP(t, pinnedAfterRestart, "infrastructure", map[string]any{"operation": "nodes"}, ""); afterNodes.Data["total"] != float64(0) {
		t.Fatalf("pinned client retained node access after service ID reuse: %+v", afterNodes.Data)
	}
	if afterCerts := callMCP(t, pinnedAfterRestart, "infrastructure", map[string]any{"operation": "certificates"}, ""); afterCerts.Data["total"] != float64(0) {
		t.Fatalf("pinned client retained cert access after service ID reuse: %+v", afterCerts.Data)
	}
	if afterAlerts := callMCP(t, pinnedAfterRestart, "notifications", map[string]any{"operation": "alerts"}, ""); afterAlerts.Data["total"] != float64(0) {
		t.Fatalf("pinned client retained alert access after service ID reuse: %+v", afterAlerts.Data)
	}
}

type mcpProbeFailure struct {
	TelegramBotAPI
	err error
}

func (p mcpProbeFailure) GetBot(context.Context, string) (service.TelegramBot, error) {
	return service.TelegramBot{ID: "tgbot_existing", Enabled: true}, nil
}

func (p mcpProbeFailure) TestBot(context.Context, string) (service.TelegramBotVerifyResult, error) {
	return service.TelegramBotVerifyResult{Error: "private-provider-message", Hint: "private-address", BotUsername: "private-identity"}, p.err
}

func TestMCPTelegramProbeFailureRedaction(t *testing.T) {
	for _, err := range []error{nil, errors.New("private-transport-message"), service.ErrTelegramBotNotFound} {
		backend := mcpBackend{d: Dependencies{TelegramBotService: mcpProbeFailure{err: err}}}
		result, callErr := backend.telegramBotTest(t.Context(), m.Call{BotID: "tgbot_existing"})
		raw, marshalErr := json.Marshal(result)
		if callErr != nil || marshalErr != nil || result.Data["reachable"] != false || strings.Contains(string(raw), "private-") {
			t.Fatal("unsafe probe failure")
		}
		if err == service.ErrTelegramBotNotFound {
			if result.Status != "not_found" || result.Data["bot_id"] != nil {
				t.Fatal("bot disappeared during probe but ID was disclosed")
			}
		} else if result.Status != "unreachable" || result.NextStep == "" {
			t.Fatal("missing actionable failure status")
		}
	}
}

func TestMCPTelegramAndAlertChannelToolsAndMCPAlerts(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite MCP tool tests")
	}
	ctx := t.Context()
	root := newWritableTestDataDir(t)
	store, err := newHTTPTestSQLiteStore(t, root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })

	key := bytes.Repeat([]byte{0x44}, 32)
	vault, err := secrets.NewVault(store, secrets.Keyring{CurrentKeyID: "v1", Keys: map[string][]byte{"v1": key}})
	if err != nil {
		t.Fatal(err)
	}
	manager := authz.NewManager(store, authz.Options{})
	if err := manager.EnsureDefaults(ctx); err != nil {
		t.Fatal(err)
	}

	var rejectNextSend atomic.Bool
	fakeTG := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		method := parts[len(parts)-1]
		if method == "sendMessage" && rejectNextSend.Swap(false) {
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error_code": 400, "description": "rejected"})
			return
		}
		switch method {
		case "getMe":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ok": true,
				"result": map[string]any{
					"id":         778899,
					"is_bot":     true,
					"first_name": "NRE Ops Bot",
					"username":   "nre_ops_bot",
				},
			})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": true})
		}
	}))
	defer fakeTG.Close()

	cfg := config.Default()
	cfg.DataDir = root
	cfg.PanelToken = "panel-admin-secret-token-123"
	cfg.LocalAgentID = "local"
	cfg.EnableLocalAgent = true

	if err := store.SaveAgent(ctx, storage.AgentRow{
		ID:               "edge-1",
		Name:             "edge-1",
		AgentToken:       "edge-1-token",
		LastSeenAt:       time.Now().UTC().Format(time.RFC3339),
		CapabilitiesJSON: `["http_rules","l4","service_snapshot_v2"]`,
	}); err != nil {
		t.Fatal(err)
	}
	visibleGroup, err := manager.CreateResourceGroup(ctx, "visible-mcp-grp", "")
	if err != nil {
		t.Fatal(err)
	}
	hiddenGroup, err := manager.CreateResourceGroup(ctx, "hidden-mcp-grp", "")
	if err != nil {
		t.Fatal(err)
	}
	admin := authz.BootstrapActor()
	if err := manager.BindResource(ctx, admin, "agent", "edge-1", visibleGroup.ID); err != nil {
		t.Fatal(err)
	}
	svcVisible := storage.Service{
		ID: 201, Kind: storage.ServiceKindWeb, Name: "VisibleSvc", EntryAgentID: "edge-1", Enabled: true,
		Entry: storage.ServiceEntryPoint{FrontendURL: "https://vis.example.com"}, Backends: []storage.ServiceBackend{{URL: "http://127.0.0.1:8096"}},
		ConfigVersion: "genV.1",
	}
	svcHidden := storage.Service{
		ID: 202, Kind: storage.ServiceKindWeb, Name: "HiddenSvc", EntryAgentID: "edge-1", Enabled: true,
		Entry: storage.ServiceEntryPoint{FrontendURL: "https://hid.example.com"}, Backends: []storage.ServiceBackend{{URL: "http://127.0.0.1:8097"}},
		ConfigVersion: "genH.1",
	}
	if err := store.SaveServices(ctx, []storage.Service{svcVisible, svcHidden}); err != nil {
		t.Fatal(err)
	}
	if err := manager.BindResource(ctx, admin, "http_rule", "edge-1:201", visibleGroup.ID); err != nil {
		t.Fatal(err)
	}
	if err := manager.BindResource(ctx, admin, "http_rule", "edge-1:202", hiddenGroup.ID); err != nil {
		t.Fatal(err)
	}

	alertSvc := service.NewAlertService(store, vault, service.AlertServiceOptions{AllowPrivateTargets: true})
	t.Cleanup(func() { _ = alertSvc.Close() })
	tgSvc := service.NewTelegramBotService(store, vault, service.TelegramBotServiceOptions{
		AccessManager:       manager,
		AuditStore:          store,
		Alerts:              alertSvc,
		PanelToken:          cfg.PanelToken,
		AllowPrivateTargets: true,
		PollTimeoutSeconds:  1,
	})
	t.Cleanup(func() { _ = tgSvc.Close() })
	alertSvc.SetTelegramBotResolver(tgSvc)

	enabledTrue := true
	enabledFalse := false
	activeBot, err := tgSvc.CreateBot(ctx, admin, service.TelegramBotInput{
		Name:           "Ops Active Bot",
		Enabled:        &enabledTrue,
		Mode:           service.TelegramModeWebhook,
		APIBaseURL:     fakeTG.URL,
		WebhookBaseURL: "https://panel.example.com",
		Secrets: map[string]string{
			"bot_token":      "123456:SECRET_ACTIVE_BOT_TOKEN_XYZ",
			"webhook_secret": "SECRET_WEBHOOK_TOKEN_1234567890",
			"proxy_url":      "http://proxyuser:SECRET_PROXY_PASS@127.0.0.1:18080",
		},
	})
	if err != nil {
		t.Fatalf("create active bot: %v", err)
	}
	// Clear proxy_url on activeBot after checking creation? Actually keep proxy_url only on disabled bot so getMe reaches fakeTG directly without hitting closed 18080!
	activeBot, err = tgSvc.UpdateBot(ctx, admin, activeBot.ID, service.TelegramBotInput{
		Name:           "Ops Active Bot",
		Enabled:        &enabledTrue,
		Mode:           service.TelegramModeWebhook,
		APIBaseURL:     fakeTG.URL,
		WebhookBaseURL: "https://panel.example.com",
		ClearSecrets:   []string{"proxy_url"},
	})
	if err != nil {
		t.Fatalf("update active bot: %v", err)
	}
	if _, err := tgSvc.CreateBinding(ctx, admin, activeBot.ID, service.TelegramBotBindingInput{
		ChatID:         "-1009988776655",
		AllowedUserIDs: []string{"101"},
		ChatType:       service.TelegramChatTypeSupergroup,
		Role:           service.TelegramRoleOperator,
		Enabled:        &enabledTrue,
	}); err != nil {
		t.Fatalf("create binding: %v", err)
	}

	disabledBot, err := tgSvc.CreateBot(ctx, admin, service.TelegramBotInput{
		Name:       "Standby Polling Bot",
		Enabled:    &enabledFalse,
		Mode:       service.TelegramModePolling,
		APIBaseURL: fakeTG.URL,
		Secrets: map[string]string{
			"bot_token": "654321:SECRET_DISABLED_BOT_TOKEN_ABC",
			"proxy_url": "http://proxyuser:SECRET_PROXY_PASS@127.0.0.1:18080",
		},
	})
	if err != nil {
		t.Fatalf("create disabled bot: %v", err)
	}

	// Create alert channels: managed-bot Telegram, webhook with secret path, SMTP with password.
	tgCh, err := alertSvc.CreateChannel(ctx, service.AlertChannelInput{
		Name:    "Ops Managed TG",
		Type:    service.AlertChannelTypeTelegram,
		Enabled: &enabledTrue,
		Events:  []string{service.AlertEventBackendUnhealthy, service.AlertEventMCPServiceChanged, service.AlertEventMCPClientRevoked},
		Config: map[string]any{
			"bot_id":  activeBot.ID,
			"chat_id": "-1009988776655",
		},
	})
	if err != nil {
		t.Fatalf("create tg alert channel: %v", err)
	}
	if _, err := alertSvc.CreateChannel(ctx, service.AlertChannelInput{
		Name:    "Ops Secret Webhook",
		Type:    service.AlertChannelTypeWebhook,
		Enabled: &enabledTrue,
		Events:  []string{service.AlertEventNodeOffline},
		Config: map[string]any{
			"url": "https://hooks.example.com/services/SECRET_WEBHOOK_PATH?key=SECRET_QUERY_VAL",
		},
		Secrets: map[string]string{
			"secret": "SECRET_SIGNING_KEY_999",
		},
	}); err != nil {
		t.Fatalf("create webhook alert channel: %v", err)
	}
	if _, err := alertSvc.CreateChannel(ctx, service.AlertChannelInput{
		Name:    "Ops SMTP",
		Type:    service.AlertChannelTypeSMTP,
		Enabled: &enabledFalse,
		Events:  []string{service.AlertEventCertExpiring},
		Config: map[string]any{
			"host":     "smtp.example.com",
			"port":     587,
			"username": "smtp-secret-user",
			"from":     "alerts@example.com",
			"to":       []string{"ops@example.com"},
		},
		Secrets: map[string]string{
			"password": "SECRET_SMTP_PASSWORD",
		},
	}); err != nil {
		t.Fatalf("create smtp alert channel: %v", err)
	}

	// Seed deliveries for channel health and mcp.* alerts_list projection checks.
	now := time.Now().UTC()
	for _, row := range []storage.AlertDeliveryRow{
		{ChannelID: tgCh.ID, ChannelName: tgCh.Name, ChannelType: "telegram", EventType: service.AlertEventMCPServiceChanged, TargetID: "201", DedupKey: "mcp.service_changed:201:service_update", Severity: "info", Title: "MCP 服务变更：service_update", Summary: "MCP 客户端 ai-ops 变更了服务 #201 (VisibleSvc)", Status: "sent", Attempts: 1, CreatedAt: now.Add(-1 * time.Minute)},
		{ChannelID: tgCh.ID, ChannelName: tgCh.Name, ChannelType: "telegram", EventType: service.AlertEventMCPServiceChanged, TargetID: "202", DedupKey: "mcp.service_changed:202:service_update", Severity: "info", Title: "MCP 服务变更：service_update", Summary: "MCP 客户端 ai-ops 变更了服务 #202 (HiddenSvc)", Status: "sent", Attempts: 1, CreatedAt: now.Add(-2 * time.Minute)},
		{ChannelID: tgCh.ID, ChannelName: tgCh.Name, ChannelType: "telegram", EventType: service.AlertEventMCPClientRevoked, TargetID: "cli_revoked_1", DedupKey: "mcp.client_revoked:cli_revoked_1", Severity: "warning", Title: "MCP 客户端已撤销", Summary: "MCP 客户端 old-bot (cli_revoked_1) 已被管理员撤销", Status: "sent", Attempts: 1, CreatedAt: now.Add(-3 * time.Minute)},
		{ChannelID: tgCh.ID, ChannelName: tgCh.Name, ChannelType: "telegram", EventType: service.AlertEventMCPClientRotated, TargetID: "cli_rotated_1", DedupKey: "mcp.client_rotated:cli_rotated_1", Severity: "info", Title: "MCP 客户端访问密钥已轮换", Summary: "MCP 客户端 rot-bot (cli_rotated_1) 的访问密钥已轮换", Status: "sent", Attempts: 1, CreatedAt: now.Add(-4 * time.Minute)},
	} {
		if _, err := store.RecordAlertDelivery(ctx, row); err != nil {
			t.Fatal(err)
		}
	}

	handler, err := NewRouter(Dependencies{
		Config:             cfg,
		AccessManager:      manager,
		AuditStore:         store,
		SecretVault:        vault,
		AlertService:       alertSvc,
		TelegramBotService: tgSvc,
	})
	if err != nil {
		t.Fatal(err)
	}
	if closer, ok := handler.(interface{ Close() error }); ok {
		t.Cleanup(func() { _ = closer.Close() })
	}
	h := serviceRouterHarness{t: t, store: store, handler: handler}
	if status, _ := h.do("PUT", "/panel-api/mcp/settings", map[string]bool{"enabled": true}, nil); status != 200 {
		t.Fatalf("enable mcp: %d", status)
	}

	// A read-only client can see bot and channel summaries but cannot run probes.
	readClient, _ := connectMCP(t, h, m.Grant{Name: "obs-read", Actions: []string{m.Read}, ResourceScope: m.ResourceScopeAll})
	assertMCPCatalog(t, listMCPOperations(t, readClient), readMCPCatalog())
	callMCP(t, readClient, "diagnose", map[string]any{"operation": "telegram", "bot_id": activeBot.ID}, "permission_denied")

	// 1) telegram_bots_list with zero secret leakage.
	botsRes := callMCP(t, readClient, "notifications", map[string]any{"operation": "bots"}, "")
	botsRawBytes, _ := json.Marshal(botsRes)
	botsRaw := string(botsRawBytes)
	if botsRes.Data["total"] != float64(2) || !strings.Contains(botsRaw, `"bot_username":"nre_ops_bot"`) || !strings.Contains(botsRaw, `"binding_count":1`) || !strings.Contains(botsRaw, `"alert_channel_count":1`) {
		t.Fatalf("unexpected telegram_bots_list result: %s", botsRaw)
	}
	for _, secret := range []string{"SECRET_ACTIVE_BOT_TOKEN_XYZ", "SECRET_DISABLED_BOT_TOKEN_ABC", "SECRET_WEBHOOK_TOKEN_1234567890", "SECRET_PROXY_PASS", "proxyuser", "-1009988776655", "bot_token", "webhook_secret", "proxy_url"} {
		if strings.Contains(botsRaw, secret) {
			t.Fatalf("telegram_bots_list leaked %q: %s", secret, botsRaw)
		}
	}
	// Filter by mode=polling.
	pollingOnly := callMCP(t, readClient, "notifications", map[string]any{"operation": "bots", "mode": "polling", "status": "disabled"}, "")
	if pollingOnly.Data["total"] != float64(1) {
		t.Fatalf("expected 1 disabled polling bot, got %+v", pollingOnly.Data)
	}

	// 2) alert_channels_list with zero secret leakage.
	chRes := callMCP(t, readClient, "notifications", map[string]any{"operation": "channels"}, "")
	chRawBytes, _ := json.Marshal(chRes)
	chRaw := string(chRawBytes)
	if chRes.Data["total"] != float64(3) || !strings.Contains(chRaw, `"uses_managed_bot":true`) || !strings.Contains(chRaw, `"target_summary":"chat:**6655"`) || !strings.Contains(chRaw, `"target_summary":"https://hooks.example.com"`) || !strings.Contains(chRaw, `"target_summary":"smtp.example.com:587"`) || !strings.Contains(chRaw, `"delivery_health":"healthy"`) {
		t.Fatalf("unexpected alert_channels_list result: %s", chRaw)
	}
	for _, secret := range []string{"SECRET_WEBHOOK_PATH", "SECRET_QUERY_VAL", "SECRET_SIGNING_KEY_999", "SECRET_SMTP_PASSWORD", "smtp-secret-user", "-1009988776655", "alerts@example.com", "ops@example.com"} {
		if strings.Contains(chRaw, secret) {
			t.Fatalf("alert_channels_list leaked %q: %s", secret, chRaw)
		}
	}
	tgOnlyCh := callMCP(t, readClient, "notifications", map[string]any{"operation": "channels", "channel_type": "telegram", "status": "enabled"}, "")
	if tgOnlyCh.Data["total"] != float64(1) {
		t.Fatalf("expected 1 enabled telegram channel, got %+v", tgOnlyCh.Data)
	}

	// 3) Full access includes client lifecycle notifications. A group grant
	// can only read service changes in that group.
	alertsRes := callMCP(t, readClient, "notifications", map[string]any{"operation": "alerts"}, "")
	alertsRawBytes, _ := json.Marshal(alertsRes)
	alertsRaw := string(alertsRawBytes)
	if !strings.Contains(alertsRaw, "VisibleSvc") || !strings.Contains(alertsRaw, "cli_revoked_1") || !strings.Contains(alertsRaw, "cli_rotated_1") {
		t.Fatalf("unexpected alerts_list mcp.* projection: %s", alertsRaw)
	}
	groupClient, _ := connectMCP(t, h, m.Grant{Name: "group", Actions: []string{m.Read, m.Diagnose}, ResourceGroups: []string{visibleGroup.ID}})
	groupAlerts := callMCP(t, groupClient, "notifications", map[string]any{"operation": "alerts"}, "")
	visible, _ := json.Marshal(groupAlerts)
	if groupAlerts.Data["total"] != float64(1) || !strings.Contains(string(visible), "VisibleSvc") || strings.Contains(string(visible), "HiddenSvc") {
		t.Fatal("invalid group visibility")
	}
	callMCP(t, groupClient, "diagnose", map[string]any{"operation": "telegram", "bot_id": activeBot.ID}, "permission_denied")
	// Strictly service-pinned client (ServiceIDs=[201]) sees only service 201 mcp.service_changed, NOT global client lifecycle alerts.
	pinnedClient, _ := connectMCP(t, h, m.Grant{Name: "svc201-only", Actions: []string{m.Read}, ServiceIDs: []int{201}})
	pinnedAlerts := callMCP(t, pinnedClient, "notifications", map[string]any{"operation": "alerts"}, "")
	if pinnedAlerts.Data["total"] != float64(1) {
		t.Fatalf("expected 1 alert for service-pinned client, got %+v", pinnedAlerts.Data)
	}

	// 4) telegram_bot_test with diagnose permission: reachable / disabled / not_found + audit recorded.
	diagClient, diagClientID := connectMCP(t, h, m.Grant{Name: "diag-client", Actions: []string{m.Read, m.Diagnose}, ResourceScope: m.ResourceScopeAll})
	diagCatalog := readMCPCatalog()
	diagCatalog["diagnose"] = []string{"service", "result", "telegram"}
	assertMCPCatalog(t, listMCPOperations(t, diagClient), diagCatalog)
	testOK := callMCP(t, diagClient, "diagnose", map[string]any{"operation": "telegram", "bot_id": activeBot.ID}, "")
	testOKRawBytes, _ := json.Marshal(testOK)
	testOKRaw := string(testOKRawBytes)
	if testOK.Status != "reachable" || testOK.Data["reachable"] != true || testOK.Data["bot_username"] != "nre_ops_bot" {
		t.Fatalf("expected reachable telegram_bot_test, got %s", testOKRaw)
	}
	if strings.Contains(testOKRaw, "SECRET_ACTIVE_BOT_TOKEN_XYZ") {
		t.Fatalf("telegram_bot_test leaked bot token: %s", testOKRaw)
	}
	testDisabled := callMCP(t, diagClient, "diagnose", map[string]any{"operation": "telegram", "bot_id": disabledBot.ID}, "")
	if testDisabled.Status != "disabled" || testDisabled.Data["reachable"] != false {
		t.Fatalf("expected structured disabled status, got %+v", testDisabled)
	}
	const mistakenBotID = "123456789:abcDefghi1234567890_AaBbCc"
	for _, id := range []string{"tgbot_does_not_exist", mistakenBotID} {
		testMissing := callMCP(t, diagClient, "diagnose", map[string]any{"operation": "telegram", "bot_id": id}, "")
		raw, err := json.Marshal(testMissing)
		if err != nil || testMissing.Status != "not_found" || testMissing.Data["reachable"] != false || testMissing.Data["bot_id"] != nil || strings.Contains(string(raw), id) {
			t.Fatal("missing bot must report not_found without echoing the supplied ID")
		}
	}

	// Verify telegram_bot_test calls were recorded in MCP audit.
	auditStatus, auditData := h.do("GET", "/panel-api/mcp/audit?client_id="+diagClientID, nil, nil)
	if auditStatus != 200 {
		t.Fatalf("GET mcp audit: %d %v", auditStatus, auditData)
	}
	auditBytes, _ := json.Marshal(auditData)
	if !strings.Contains(string(auditBytes), `"tool":"telegram_bot_test"`) || strings.Contains(string(auditBytes), mistakenBotID) {
		t.Fatal("missing telegram_bot_test audit or leaked input")
	}
	operator, operatorID := connectMCP(t, h, m.Grant{Name: "ops", ResourceScope: m.ResourceScopeAll, Actions: []string{m.Read, m.Preview, m.AlertSend, m.AlertMute, m.TelegramSync}})
	testNotificationOperations(t, h, operator, operatorID, tgCh.ID, activeBot.ID, func() { rejectNextSend.Store(true) })
	// Rotate only the linked bot endpoint. Neither an already signed plan
	// nor a race after the final authorization check may reach that endpoint.
	guarded, _ := connectMCP(t, h, m.Grant{Name: "delivery-guard", ResourceScope: m.ResourceScopeAll, Actions: []string{m.Read, m.Preview, m.AlertSend, m.TelegramSync}})
	send := previewOps(t, guarded, "alert_channel_test", "stale-send", map[string]any{"channel_id": tgCh.ID})
	syncPlan := previewOps(t, guarded, "telegram_bot_sync", "stale-sync", map[string]any{"bot_id": activeBot.ID})
	_, chSnapshot, err := alertSvc.PreviewChannel(ctx, tgCh.ID)
	if err != nil {
		t.Fatal(err)
	}
	_, botSnapshot, err := tgSvc.PreviewBotSync(ctx, activeBot.ID)
	if err != nil {
		t.Fatal(err)
	}
	var hits atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { hits.Add(1); w.WriteHeader(500) }))
	defer other.Close()
	row, found, err := store.GetTelegramBot(ctx, activeBot.ID)
	if err != nil || !found {
		t.Fatal("missing bot")
	}
	row.APIBaseURL = other.URL
	if err := store.SaveTelegramBot(ctx, row); err != nil {
		t.Fatal(err)
	}
	callMCP(t, guarded, "apply", send, "conflict")
	callMCP(t, guarded, "apply", syncPlan, "conflict")
	if _, err := alertSvc.TestChannel(service.WithExpectedNotification(ctx, chSnapshot), tgCh.ID); err != service.ErrConflict {
		t.Fatalf("channel dispatch accepted changed bot: %v", err)
	}
	if _, err := tgSvc.SyncBotCommands(service.WithExpectedNotification(ctx, botSnapshot), activeBot.ID); err != service.ErrConflict {
		t.Fatalf("sync accepted changed bot: %v", err)
	}
	if hits.Load() != 0 {
		t.Fatal("unexpected request to unreviewed bot endpoint")
	}
}

func TestMCPDynamicScopeLifecycle(t *testing.T) {
	h := newServiceRouterHarness(t)
	if status, _ := h.do("PUT", "/panel-api/mcp/settings", map[string]bool{"enabled": true}, nil); status != 200 {
		t.Fatal("enable:", status)
	}
	status, data := h.do("GET", "/panel-api/mcp/settings", nil, nil)
	if status != 200 {
		t.Fatal(status)
	}
	var allowed []string
	for _, action := range data["actions"].([]any) {
		allowed = append(allowed, action.(string))
	}
	if !slices.Contains(allowed, m.Create) || !slices.Contains(allowed, m.Update) {
		t.Fatal(allowed)
	}
	grant := m.Grant{Name: "Codex", ResourceScope: m.ResourceScopeAll, Actions: allowed}
	c, id := connectMCP(t, h, grant)
	assertMCPCatalog(t, listMCPOperations(t, c), fullMCPCatalog())
	cfg := map[string]any{"kind": "web", "entry_agent_id": "edge-v", "name": "Dynamic", "frontend_url": "http://dynamic.example.com", "path_mode": "direct", "backends": []any{map[string]any{"url": "http://127.0.0.1:8096"}}}
	preview := callMCP(t, c, "preview", map[string]any{"operation": "service_create", "config": cfg}, "")
	created := callMCP(t, c, "apply", map[string]any{"operation": "service_create", "config": cfg, "request_id": "dynamic-new", "plan_token": preview.Data["plan_token"]}, "")
	callMCP(t, c, "services", map[string]any{"operation": "get", "service_id": created.ServiceID}, "")
	args := map[string]any{"operation": "service_update", "service_id": created.ServiceID, "version": created.Version, "request_id": "dynamic-edit", "config": map[string]any{"name": "Edited"}}
	updated := callMCP(t, c, "apply", args, "")
	const mistakenVersion = "123456789:abcDefghi1234567890_AaBbCc"
	args["version"], args["request_id"] = mistakenVersion, "bad-version"
	rejected := callMCP(t, c, "apply", args, "conflict")
	auditStatus, audit := h.do("GET", "/panel-api/mcp/audit?client_id="+id, nil, nil)
	raw, err := json.Marshal([]any{rejected, audit})
	if err != nil || auditStatus != 200 || strings.Contains(string(raw), mistakenVersion) {
		t.Fatal("version input leaked in conflict response or audit")
	}
	foundUpdate := false
	for _, entry := range audit["items"].([]any) {
		event := entry.(map[string]any)
		if event["status"] == "committed" && event["tool"] == "service_update" && event["before"] == created.Version && event["after"] == updated.Version {
			foundUpdate = true
		}
	}
	if !foundUpdate {
		t.Fatal("missing verified version transition on committed update")
	}
	cfg["frontend_url"] = "http://second.example.com"
	other := callMCP(t, c, "apply", map[string]any{"operation": "service_create", "config": cfg, "request_id": "second"}, "")
	narrow := m.Grant{Name: "Codex", ResourceScope: m.ResourceScopeSelected, Actions: []string{m.Read}, ServiceIDs: []int{created.ServiceID}, AgentIDs: []string{"edge-v"}}
	path := "/panel-api/mcp/clients/" + id
	if status, _ := h.do("PATCH", path, narrow, nil); status != 200 {
		t.Fatal("restrict", status)
	}
	if status, _ := h.do("PATCH", path, grant, nil); status != 403 {
		t.Fatal("widen", status)
	}
	scoped := readMCPCatalog()
	scoped["notifications"] = []string{"alerts"}
	assertMCPCatalog(t, listMCPOperations(t, c), scoped)
	for _, op := range []string{"bots", "channels", "mute"} {
		callMCP(t, c, "notifications", map[string]any{"operation": op}, "permission_denied")
	}
	overview := callMCP(t, c, "ops_overview", map[string]any{}, "")
	counts := overview.Data["counts"].(map[string]any)
	if counts["channels"] != nil || counts["bots"] != nil || overview.Data["muted"] != nil {
		t.Fatal("global notifications disclosed to a scoped client")
	}
	callMCP(t, c, "services", map[string]any{"operation": "logs", "service_id": created.ServiceID, "from": "2025-01-01T00:00:00Z", "to": "2025-01-01T01:00:00Z"}, "permission_denied")
	callMCP(t, c, "services", map[string]any{"operation": "get", "service_id": other.ServiceID}, "permission_denied")
	callMCP(t, c, "operation_get", map[string]any{"request_id": "second"}, "permission_denied")
	callMCP(t, c, "operation_get", map[string]any{"request_id": "dynamic-new"}, "")
	args["request_id"] = "denied-edit"
	args["version"] = updated.Version
	callMCP(t, c, "apply", args, "permission_denied")
	callMCP(t, c, "services", map[string]any{"operation": "get", "service_id": created.ServiceID}, "")
	if status, _ := h.do("POST", path+"/revoke", nil, nil); status != 200 {
		t.Fatal("revoke", status)
	}
	if _, err := c.ListTools(t.Context(), nil); err == nil {
		t.Fatal("revoked connection survived")
	}
}
