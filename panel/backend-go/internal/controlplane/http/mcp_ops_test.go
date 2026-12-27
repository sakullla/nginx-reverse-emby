package http

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	m "github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/mcpserver"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func previewOps(t *testing.T, c *mcp.ClientSession, name, request string, target map[string]any) map[string]any {
	t.Helper()
	args := maps.Clone(target)
	args["request_id"] = request
	args["operation"] = name
	result := callMCP(t, c, "preview", args, "")
	if result.Status != "valid" || result.Data["plan_token"] == nil || result.Data["impact"] == nil {
		t.Fatalf("incomplete preview %s", name)
	}
	raw, _ := json.Marshal(result)
	for _, s := range []string{"SECRET_", "-1009988776655", "bot_token", "material_hash", "api_base_url", "webhook_base_url"} {
		if strings.Contains(string(raw), s) {
			t.Fatalf("unsafe preview %s", s)
		}
	}
	args["plan_token"] = result.Data["plan_token"]
	args["confirm"] = true
	return args
}

// Use the existing real store, secret vault and loopback Telegram API fixture.
func testNotificationOperations(t *testing.T, h serviceRouterHarness, c *mcp.ClientSession, clientID, channelID, botID string, rejectNext func()) {
	t.Helper()
	limited, _ := connectMCP(t, h, m.Grant{Name: "mute-only", ResourceScope: m.ResourceScopeAll, Actions: []string{m.Read, m.Preview, m.AlertMute}})
	catalog := listMCPOperations(t, limited)
	slices.Sort(catalog["apply"])
	if !slices.Equal(catalog["apply"], []string{"alert_mute_clear", "alert_mute_set"}) || slices.Contains(catalog["preview"], "telegram_bot_sync") {
		t.Fatalf("unexpected actions for mute-only client: %v", catalog)
	}
	callMCP(t, limited, "apply", map[string]any{"operation": "telegram_bot_sync", "bot_id": botID, "request_id": "forbidden"}, "permission_denied")
	callMCP(t, limited, "preview", map[string]any{"operation": "telegram_bot_sync", "bot_id": botID, "request_id": "forbidden"}, "permission_denied")
	set := previewOps(t, c, "alert_mute_set", "start", map[string]any{"duration_seconds": 120})
	callMCP(t, limited, "apply", set, "conflict")
	if got := callMCP(t, c, "notifications", map[string]any{"operation": "mute"}, ""); got.Data["muted"] != false {
		t.Fatal("preview or cross-client attempt muted alerts")
	}
	missing := maps.Clone(set)
	delete(missing, "confirm")
	callMCP(t, c, "apply", missing, "invalid_arguments")
	if got := callMCP(t, c, "apply", set, ""); got.Status != "muted" {
		t.Fatalf("mute state %s", got.Status)
	}
	if got := callMCP(t, c, "apply", set, ""); !got.Replayed {
		t.Fatal("duplicate changed mute")
	}
	if got := callMCP(t, c, "operation_get", map[string]any{"request_id": "start"}, ""); got.Status != "muted" {
		t.Fatalf("mute receipt: %s", got.Status)
	}
	clear := previewOps(t, c, "alert_mute_clear", "stop", map[string]any{})
	if got := callMCP(t, c, "apply", clear, ""); got.Data["muted"] != false {
		t.Fatal("mute did not clear")
	}
	args := previewOps(t, c, "telegram_bot_sync", "sync", map[string]any{"bot_id": botID})
	if got := callMCP(t, c, "apply", args, ""); got.Status != "synced" {
		t.Fatal("sync failed")
	}
	send := previewOps(t, c, "alert_channel_test", "test", map[string]any{"channel_id": channelID})
	if got := callMCP(t, c, "apply", send, ""); got.Status != "sent" {
		t.Fatalf("send returned %s", got.Status)
	}
	if got := callMCP(t, c, "apply", send, ""); !got.Replayed {
		t.Fatal("duplicate notification")
	}
	rejectNext()
	failed := previewOps(t, c, "alert_channel_test", "reject", map[string]any{"channel_id": channelID})
	callMCP(t, c, "apply", failed, "delivery_failed")
	if result := callMCP(t, c, "apply", failed, "delivery_failed"); !result.Replayed {
		t.Fatal("failed send was executed again")
	}
	callMCP(t, c, "operation_get", map[string]any{"request_id": "reject"}, "delivery_failed")
	channels := callMCP(t, c, "notifications", map[string]any{"operation": "channels", "channel_type": "telegram"}, "")
	last := channels.Data["items"].([]any)[0].(map[string]any)
	if last["delivery_id"] == nil || last["delivery_health"] != "degraded" {
		t.Fatal("missing retry target")
	}
	retry := previewOps(t, c, "alert_delivery_retry", "retry", map[string]any{"delivery_id": last["delivery_id"]})
	if got := callMCP(t, c, "apply", retry, ""); got.Status != "sent" {
		t.Fatal("retry did not send")
	}
	const mistakenID = "123456789:abcDefghi1234567890_AaBbCc"
	callMCP(t, c, "preview", map[string]any{"operation": "telegram_bot_sync", "bot_id": mistakenID, "request_id": "wrong-id"}, "permission_denied")
	status, audit := h.do("GET", "/panel-api/mcp/audit?client_id="+clientID, nil, nil)
	data, _ := json.Marshal(audit)
	if status != 200 || !strings.Contains(string(data), "alert_delivery_retry") || strings.Contains(string(data), send["plan_token"].(string)) || strings.Contains(string(data), mistakenID) {
		t.Fatal("missing audit or unsafe plan disclosure")
	}
	revoke := previewOps(t, c, "alert_mute_set", "cancelled", map[string]any{"duration_seconds": 60})
	if status, _ := h.do("PATCH", "/api/mcp/clients/"+clientID, m.Grant{Name: "restricted", ResourceScope: m.ResourceScopeAll, Actions: []string{m.Read, m.Preview}}, nil); status != 200 {
		t.Fatalf("restrict: %d", status)
	}
	callMCP(t, c, "apply", revoke, "permission_denied")
	callMCP(t, c, "operation_get", map[string]any{"request_id": "start"}, "permission_denied")
}

type opsRevisionFixture struct {
	RevisionService
	status  service.AgentRevisionStatus
	retries int
}

func (f *opsRevisionFixture) GetAgentRevisionStatus(context.Context, string, int64) (service.AgentRevisionStatus, error) {
	return f.status, nil
}

func (f *opsRevisionFixture) Retry(_ context.Context, id string, rev int64) (service.AgentRevisionStatus, error) {
	if f.status.AgentID != id || f.status.DesiredRevision != rev {
		return service.AgentRevisionStatus{}, service.ErrRevisionNotFound
	}
	f.retries++
	f.status.ApplyStatus = "pending"
	return f.status, nil
}

type opsCertificateFixture struct {
	CertificateService
	cert    service.ManagedCertificate
	issues  int
	agentID string
}

func (f *opsCertificateFixture) List(context.Context, string) ([]service.ManagedCertificate, error) {
	return []service.ManagedCertificate{f.cert}, nil
}
func (f *opsCertificateFixture) Issue(_ context.Context, id string, certID int) (service.ManagedCertificate, error) {
	if certID != f.cert.ID {
		return service.ManagedCertificate{}, service.ErrCertificateNotFound
	}
	f.issues++
	f.agentID = id
	f.cert.Status = "issuing"
	return f.cert, nil
}

func TestMCPCertificateChanges(t *testing.T) {
	h := newServiceRouterHarness(t)
	if status, _ := h.do("PUT", "/api/mcp/settings", map[string]bool{"enabled": true}, nil); status != 200 {
		t.Fatal(status)
	}
	if err := h.store.SaveAgent(t.Context(), storage.AgentRow{ID: "edge-v", Name: "edge-v", AgentToken: "edge-v-token", LastSeenAt: time.Now().UTC().Format(time.RFC3339), CapabilitiesJSON: "[\"http_rules\",\"cert_install\",\"local_acme\",\"service_snapshot_v2\"]"}); err != nil {
		t.Fatal(err)
	}
	renew, _ := connectMCP(t, h, m.Grant{Name: "renew only", ResourceScope: m.ResourceScopeAll, Actions: []string{m.Read, m.Preview, m.CertificateRenew}})
	c, _ := connectMCP(t, h, m.Grant{Name: "manage cert", ResourceScope: m.ResourceScopeAll, Actions: []string{m.Read, m.Preview, m.CertificateCreate, m.CertificateUpdate}})
	for _, op := range []string{m.CertificateCreate, m.CertificateUpdate} {
		for _, tool := range []string{"preview", "apply"} {
			if slices.Contains(listMCPOperations(t, renew)[tool], op) {
				t.Fatal("renew grant exposes", op)
			}
			callMCP(t, renew, tool, map[string]any{"operation": op}, "permission_denied")
		}
	}
	const host = "restore.example.com"
	create := map[string]any{"domain": host, "issuer_mode": "local_http01", "agent_id": "edge-v"}
	for _, invalid := range []map[string]any{{"domain": "https://restore.example.com"}, {"domain": "*.example.com"}, {"domain": "127.0.0.1"}, {"issuer_mode": "uploaded"}, {"private_key_pem": "SECRET_MATERIAL"}, {"agent_id": ""}} {
		args := maps.Clone(create)
		maps.Copy(args, invalid)
		args["operation"], args["request_id"] = m.CertificateCreate, "invalid"
		callMCP(t, c, "preview", args, "invalid_arguments")
	}
	unsupported := maps.Clone(create)
	unsupported["operation"], unsupported["request_id"], unsupported["agent_id"] = m.CertificateCreate, "unsupported", "edge-r"
	callMCP(t, c, "preview", unsupported, "conflict")
	args := previewOps(t, c, m.CertificateCreate, "create-cert", create)
	unconfirmed := maps.Clone(args)
	delete(unconfirmed, "confirm")
	callMCP(t, c, "apply", unconfirmed, "invalid_arguments")
	if rows, err := h.store.ListManagedCertificates(t.Context()); err != nil || slices.ContainsFunc(rows, func(row storage.ManagedCertificateRow) bool { return row.Domain == host }) {
		t.Fatal("preview modified certificates", err)
	}
	tampered := maps.Clone(args)
	tampered["domain"] = "other.example.com"
	callMCP(t, c, "apply", tampered, "conflict")
	args = previewOps(t, c, m.CertificateCreate, "create-valid", create)
	result := callMCP(t, c, "apply", args, "")
	if result.Status != "accepted" || result.Data["domain"] != host {
		t.Fatal(result)
	}
	if !callMCP(t, c, "apply", args, "").Replayed {
		t.Fatal("duplicate creation")
	}
	args = maps.Clone(create)
	args["operation"], args["request_id"] = m.CertificateCreate, "duplicate"
	callMCP(t, c, "preview", args, "conflict")
	id := int(result.Data["certificate_id"].(float64))
	check := func(mode string) {
		t.Helper()
		rows, err := h.store.ListManagedCertificates(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range rows {
			if row.ID == id && row.Domain == host && row.IssuerMode == mode && row.TargetAgentIDs == "[\"edge-v\"]" && row.Enabled {
				return
			}
		}
		t.Fatal("missing certificate", id, mode)
	}
	check("local_http01")
	update := map[string]any{"certificate_id": id, "agent_id": "edge-v", "issuer_mode": "master_cf_dns"}
	wrong := maps.Clone(update)
	wrong["operation"], wrong["request_id"], wrong["agent_id"] = m.CertificateUpdate, "wrong-node", "edge-r"
	callMCP(t, c, "preview", wrong, "permission_denied")
	// Simulate a failed DNS-01 auto-certificate. The test panel has no DNS
	// provider and must never make real issuer calls.
	rows, err := h.store.ListManagedCertificates(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	idx := slices.IndexFunc(rows, func(r storage.ManagedCertificateRow) bool { return r.ID == id })
	if idx < 0 {
		t.Fatal("created certificate missing")
	}
	rows[idx].IssuerMode = "master_cf_dns"
	rows[idx].Status = "error"
	rows[idx].LastError = "SECRET_ISSUER_ERROR"
	rows[idx].Revision++
	if err := h.store.SaveManagedCertificates(t.Context(), rows); err != nil {
		t.Fatal(err)
	}
	update["issuer_mode"] = "local_http01"
	stale := previewOps(t, c, m.CertificateUpdate, "stale-mode", update)
	rows[idx].Revision++
	if err := h.store.SaveManagedCertificates(t.Context(), rows); err != nil {
		t.Fatal(err)
	}
	callMCP(t, c, "apply", stale, "conflict")
	change := previewOps(t, c, m.CertificateUpdate, "change-mode", update)
	check("master_cf_dns")
	callMCP(t, c, "apply", change, "")
	check("local_http01")
	if !callMCP(t, c, "apply", change, "").Replayed {
		t.Fatal("duplicate update")
	}
}

func TestMCPNodeAndCertificateOperations(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite router")
	}
	cfg := config.Default()
	cfg.PanelToken = "panel-admin-secret-token-123"
	cfg.DataDir = newWritableTestDataDir(t)
	cfg.LocalAgentID = "local"
	store, err := newHTTPTestSQLiteStore(t, cfg.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.SaveAgent(t.Context(), storage.AgentRow{ID: "node-a", Name: "node", AgentToken: "fixture", LastSeenAt: time.Now().UTC().Format(time.RFC3339), DesiredRevision: 3, CurrentRevision: 1, LastApplyStatus: "failed", LastApplyRevision: 3}); err != nil {
		t.Fatal(err)
	}
	rev := &opsRevisionFixture{status: service.AgentRevisionStatus{AgentID: "node-a", ApplyStatus: "failed", DesiredRevision: 3, AppliedRevision: 1, ErrorMessage: "SECRET_RAW_ERROR"}}
	certs := &opsCertificateFixture{cert: service.ManagedCertificate{ID: 7, Domain: "app.example.com", Enabled: true, Scope: "domain", IssuerMode: "master_cf_dns", CertificateType: "acme", TargetAgentIDs: []string{"node-a"}, MaterialHash: "SECRET_KEY", Status: "active", NotAfter: time.Now().Add(24 * time.Hour).Format(time.RFC3339)}}
	handler, err := NewRouter(Dependencies{Config: cfg, AuditStore: store, CertificateService: certs, RevisionService: rev})
	if err != nil {
		t.Fatal(err)
	}
	if closer, ok := handler.(interface{ Close() error }); ok {
		t.Cleanup(func() { _ = closer.Close() })
	}
	h := serviceRouterHarness{t: t, handler: handler, store: store}
	if status, _ := h.do("PUT", "/api/mcp/settings", map[string]bool{"enabled": true}, nil); status != 200 {
		t.Fatal(status)
	}
	c, _ := connectMCP(t, h, m.Grant{Name: "ops", ResourceScope: m.ResourceScopeAll, Actions: []string{m.Read, m.Preview, m.NodeRetry, m.CertificateRenew}})
	node := callMCP(t, c, "infrastructure", map[string]any{"operation": "node", "agent_id": "node-a"}, "")
	progress, ok := node.Data["progress"].(map[string]any)
	detail, _ := json.Marshal(node)
	if !ok || node.Status != "failed" || node.Data["online"] != true || progress["status"] != "failed" || progress["applied_revision"] != float64(1) || strings.Contains(string(detail), "SECRET_") {
		t.Fatal("missing failed revision or disclosed private revision details")
	}
	callMCP(t, c, "preview", map[string]any{"operation": "node_retry", "request_id": "old", "agent_id": "node-a", "revision": 2}, "conflict")
	retry := previewOps(t, c, "node_retry", "retry", map[string]any{"agent_id": "node-a", "revision": 3})
	if rev.retries != 0 {
		t.Fatal("preview performed retry")
	}
	if r := callMCP(t, c, "apply", retry, ""); r.Status != "pending" || r.Data["agent_name"] != "node" {
		t.Fatal("missing retry status or node name")
	}
	if r := callMCP(t, c, "apply", retry, ""); !r.Replayed || rev.retries != 1 {
		t.Fatal("retry not idempotent")
	}
	target := map[string]any{"certificate_id": 7}
	stale := previewOps(t, c, "certificate_renew", "stale", target)
	certs.cert.Revision++
	callMCP(t, c, "apply", stale, "conflict")
	if certs.issues != 0 {
		t.Fatal("stale plan reached issuer")
	}
	renewal := previewOps(t, c, "certificate_renew", "renew", target)
	if r := callMCP(t, c, "apply", renewal, ""); r.Status != "issuing" || certs.issues != 1 {
		t.Fatal("missing renewal")
	}
	callMCP(t, c, "preview", map[string]any{"operation": "certificate_renew", "request_id": "again", "certificate_id": 7}, "conflict")
	certs.cert.Status = "active"
	certs.cert.CertificateType = "uploaded"
	callMCP(t, c, "preview", map[string]any{"operation": "certificate_renew", "request_id": "uploaded", "certificate_id": 7}, "conflict")
	certs.cert.CertificateType = "acme"
	certs.cert.IssuerMode = "local_http01"
	certs.cert.TargetAgentIDs = []string{"node-a", "local"}
	certs.cert.AgentReports = map[string]service.ManagedCertificateAgentReport{
		"node-a":      {Status: "error", LastError: "SECRET_ERROR", MaterialHash: "SECRET_HASH"},
		"local":       {Status: "active", NotAfter: time.Now().Add(90 * 24 * time.Hour).Format(time.RFC3339)},
		"former-node": {Status: "error"},
	}
	report := callMCP(t, c, "infrastructure", map[string]any{"operation": "certificate", "certificate_id": 7}, "")
	overview := callMCP(t, c, "ops_overview", map[string]any{}, "")
	raw, _ := json.Marshal([]m.Result{report, overview})
	if strings.Contains(string(raw), "former-node") || strings.Contains(string(raw), "SECRET_") || len(report.Data["nodes"].([]any)) != 2 {
		t.Fatal("unsafe certificate projection")
	}
	found := false
	for _, item := range overview.Data["items"].([]any) {
		row := item.(map[string]any)
		if row["kind"] == "certificate" && row["agent_id"] == "node-a" && row["status"] == "failed" && row["next_tool"] == "infrastructure" && row["next_operation"] == "certificate" {
			found = true
		}
	}
	if !found {
		t.Fatal("missing per-agent certificate failure")
	}
	callMCP(t, c, "preview", map[string]any{"operation": "certificate_renew", "request_id": "multi", "certificate_id": 7}, "invalid_arguments")
	callMCP(t, c, "preview", map[string]any{"operation": "certificate_renew", "request_id": "other", "certificate_id": 7, "agent_id": "former-node"}, "permission_denied")
	args := previewOps(t, c, "certificate_renew", "scoped-renew", map[string]any{"certificate_id": 7, "agent_id": "node-a"})
	callMCP(t, c, "apply", args, "")
	if certs.agentID != "node-a" || certs.issues != 2 {
		t.Fatal("incorrect local HTTP-01 target")
	}
	certs.cert.Status = "active"
	certs.cert.TargetAgentIDs = []string{"local"}
	single := previewOps(t, c, "certificate_renew", "one-target", map[string]any{"certificate_id": 7})
	heartbeat := certs.cert.AgentReports["local"]
	heartbeat.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	certs.cert.AgentReports["local"] = heartbeat
	callMCP(t, c, "apply", single, "")
	if certs.agentID != "local" || certs.issues != 3 {
		t.Fatal("implicit HTTP-01 target was not pinned")
	}
}

func TestMCPServiceDisplaysNodeNames(t *testing.T) {
	view := service.ServiceView{Service: storage.Service{EntryAgentID: "entry-id", ServiceAgentID: "source-id"}, Nodes: []service.ServiceNodeState{{AgentID: "entry-id", Name: "入口"}}, Health: &service.ServiceHealth{AgentID: "entry-id"}}
	view.Checks = []service.ServiceCheck{{AgentID: "entry-id"}, {AgentID: "other"}}
	view.Issues = []service.ServiceIssue{{AgentID: "source-id"}}
	view.Cutover = &service.ServiceCutoverView{FromAgentID: "source-id", ToAgentID: "entry-id"}
	data := mcpService(view, nil, m.Call{Tool: "service_get", Page: 1, PageSize: 20}, agentLabels{"source-id": "源站", "other": "hidden"})
	if raw, _ := json.Marshal(data); strings.Contains(string(raw), "hidden") {
		t.Fatal("unrelated node name exposed")
	}
	if data["checks"].([]mcpCheck)[0].AgentName != "入口" || data["issues"].([]mcpIssue)[0].AgentName != "源站" || data["cutover"].(*mcpCutover).FromName != "源站" {
		t.Fatal("missing labels in service details")
	}
	if data["entry_agent_name"] != "入口" || data["service_agent_name"] != "源站" || data["health"].(map[string]any)["agent_name"] != "入口" || data["entry_agent_id"] != "entry-id" {
		t.Fatal("missing node names or routing key")
	}
}

func TestMCPNodeStatusAndOverview(t *testing.T) {
	h := newServiceRouterHarness(t)
	if status, _ := h.do("PUT", "/api/mcp/settings", map[string]bool{"enabled": true}, nil); status != 200 {
		t.Fatal(status)
	}
	now := time.Now().UTC()
	// A stale failure cannot be attributed to the new revision. A failed
	// receipt for an already running revision must not trigger a retry.
	nodes := []struct {
		id              string
		current, last   int
		seen            time.Time
		message, status string
	}{
		{"failed-node", 1, 3, now, "SECRET_ERROR", "failed"},
		{"pending-node", 1, 2, now, "SECRET_PREVIOUS_ERROR", "pending"},
		{"offline-node", 1, 3, now.Add(-24 * time.Hour), "SECRET_ERROR", "offline"},
		{"healthy-node", 3, 3, now, "post /api/agent-revisions/3/report failed: SECRET_ERROR", "online"},
	}
	var ids []string
	for _, node := range nodes {
		ids = append(ids, node.id)
		err := h.store.SaveAgent(t.Context(), storage.AgentRow{
			ID: node.id, Name: "Site " + node.id, AgentToken: "SECRET_" + node.id, LastSeenAt: node.seen.Format(time.RFC3339),
			DesiredRevision: 3, CurrentRevision: node.current, LastApplyRevision: node.last, LastApplyStatus: "failed", LastApplyMessage: node.message,
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	c, _ := connectMCP(t, h, m.Grant{Name: "node-reader", ResourceScope: m.ResourceScopeSelected, AgentIDs: ids, Actions: []string{m.Read}})
	for _, node := range nodes {
		list := callMCP(t, c, "infrastructure", map[string]any{"operation": "nodes", "status": node.status}, "")
		item := callMCP(t, c, "infrastructure", map[string]any{"operation": "node", "agent_id": node.id}, "")
		if list.Data["total"] != float64(1) || item.Status != node.status {
			t.Fatalf("incorrect %s detail or filter, status %s, count %v", node.id, item.Status, list.Data["total"])
		}
		for _, row := range []map[string]any{list.Data["items"].([]any)[0].(map[string]any), item.Data} {
			if row["agent_id"] != node.id || row["status"] != node.status || row["online"] != (node.status != "offline") {
				t.Fatalf("inconsistent node state for %s", node.id)
			}
		}
		raw, _ := json.Marshal([]m.Result{list, item})
		if strings.Contains(string(raw), "SECRET_") {
			t.Fatal("node error or credentials exposed")
		}
	}
	want := map[string]string{"failed-node": "failed", "pending-node": "sync_pending", "offline-node": "offline"}
	for page := 1; page <= 2; page++ {
		overview := callMCP(t, c, "ops_overview", map[string]any{"page": page, "page_size": 2}, "")
		data := overview.Data
		if data["counts"].(map[string]any)["nodes"] != float64(4) || data["total"] != float64(3) || data["has_more"] != (page == 1) {
			t.Fatalf("incorrect scoped counts or pagination on page %d", page)
		}
		for _, item := range data["items"].([]any) {
			row := item.(map[string]any)
			id, _ := row["agent_id"].(string)
			if row["agent_name"] != "Site "+id {
				t.Fatal("missing node name in overview")
			}
			expected, ok := want[id]
			if !ok || row["kind"] != "node" || row["status"] != expected || row["next_tool"] != "infrastructure" || row["next_operation"] != "node" || (page == 2) != (expected == "sync_pending") {
				t.Fatalf("wrong overview target, action or priority for %s on page %d", id, page)
			}
			delete(want, id)
		}
	}
	if len(want) > 0 {
		t.Fatal("missing node issues", want)
	}
}

func TestMCPOperationBinding(t *testing.T) {
	now := time.Now().UTC()
	plan := opsPlan{target: map[string]any{"duration_seconds": 600}, state: "revision-one"}
	c := m.Client{ID: "client-a", IssuerID: "admin", Grant: m.Grant{ResourceScope: m.ResourceScopeAll, Actions: []string{m.Read, m.Preview, m.AlertMute}}}
	call := m.Call{Operation: "alert_mute_set", RequestID: "request"}
	call.PlanToken, _ = plan.seal(c, call, now.Add(time.Minute).Unix())
	if !plan.valid(c, call, now) || plan.valid(c, call, now.Add(time.Minute)) {
		t.Fatal("incorrect expiry")
	}
	call.RequestID = "changed"
	if plan.valid(c, call, now) {
		t.Fatal("different request accepted")
	}
	call.RequestID = "request"
	plan.target["duration_seconds"] = 3600
	if plan.valid(c, call, now) {
		t.Fatal("different duration accepted")
	}
	b := mcpBackend{}
	if _, err := b.prepareOperation(t.Context(), authz.Actor{}, c, call); err != m.ErrForbidden {
		t.Fatal("non-admin preview")
	}
}
