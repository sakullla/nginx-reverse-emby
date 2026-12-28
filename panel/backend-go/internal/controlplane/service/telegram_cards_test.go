package service

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

// The snapshot counts all, web, port and attention only, not arbitrary statuses.
type telegramSnapshotServices struct{ *stubTelegramServices }

func (s telegramSnapshotServices) ListPage(ctx context.Context, q ServiceListQuery) (ServiceListPage, error) {
	page, err := s.stubTelegramServices.ListPage(ctx, q)
	delete(page.Counts, ServiceStatusActive)
	delete(page.Counts, ServiceStatusDisabled)
	return page, err
}

func TestTelegramTimesFollowPanelAcrossMidnight(t *testing.T) {
	const end = "2026-12-27T17:30:00Z"
	now := time.Date(2026, 12, 27, 17, 15, 0, 0, time.UTC)
	svc := NewTelegramBotService(nil, nil, TelegramBotServiceOptions{Timezone: "Asia/Shanghai", Now: func() time.Time { return now }})
	defer svc.Close()
	status := svc.renderStatusCard(t.Context(), "bot", telegramEffectiveAccess{})
	confirmation := svc.renderConfirmCard(telegramCallbackToken{Kind: tgActMuteClear, MutedUntil: end}, "confirm")
	notification := svc.displayClock.alert(AlertEvent{EventType: AlertEventCertExpiring, Title: "证书临期", OccurredAt: now, Details: map[string]any{"not_after": end}}, true)
	if !strings.Contains(status.Text, "12-28 01:15 +08:00") || !strings.Contains(confirmation.Text, "12-28 01:30 +08:00") || !strings.Contains(notification, "12-28 01:30 +08:00") || !strings.Contains(notification, "12-28 01:15 +08:00") {
		t.Fatalf("mixed display times: %s %s %s", status.Text, confirmation.Text, notification)
	}
	state := telegramCertState{expiry: now.Add(-time.Minute)}
	if got := state.remaining(svc.displayClock.local(now)); got != "2026-12-28" {
		t.Fatal(got)
	}
	if got := newTelegramClock("").timestamp(end); got != "12-27 17:30 UTC" {
		t.Fatal(got)
	}
}

func TestTelegramServiceEntryHint(t *testing.T) {
	view := ServiceView{Service: storage.Service{Kind: storage.ServiceKindWeb}}
	view.Entry.FrontendURL = "https://media.example/path?q=secret"
	for _, name := range []string{"media.example", "media.example:443", "https://media.example/"} {
		view.Name = name
		if hint := telegramServiceEntryHint(view); hint != "" {
			t.Fatalf("duplicated entry %s", hint)
		}
	}
	for _, name := range []string{"影音", "media.example:80", "http://media.example"} {
		view.Name = name
		if hint := telegramServiceEntryHint(view); hint != "https://media.example" {
			t.Fatalf("lost distinct endpoint or exposed path: %s", hint)
		}
	}
}

func TestTelegramOverviewAndCertificatePriority(t *testing.T) {
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	services := telegramSnapshotServices{&stubTelegramServices{views: map[int]ServiceView{
		1: {Status: ServiceStatusActive},
		2: {Status: ServiceStatusDisabled},
		3: {Status: ServiceStatusFailed},
		4: {Status: ServiceStatusActive},
	}}}
	svc := NewTelegramBotService(nil, nil, TelegramBotServiceOptions{
		Services: services,
		Now:      func() time.Time { return now },
		Certificates: &stubTelegramCerts{items: []ManagedCertificate{
			{ID: 1, Enabled: true, Domain: "ok.example", NotAfter: now.Add(90 * 24 * time.Hour).Format(time.RFC3339)},
			{ID: 2, Enabled: true, Domain: "soon.example", NotAfter: now.Add(time.Hour).Format(time.RFC3339)},
			{ID: 3, Enabled: true, Domain: "expired.example", NotAfter: now.Add(-48 * time.Hour).Format(time.RFC3339)},
		}},
	})
	defer svc.Close()
	access := telegramEffectiveAccess{CanRead: true, Actor: authz.BootstrapActor()}
	status := svc.renderStatusCard(t.Context(), "ops", access)
	for _, want := range []string{"正常 2", "停用 1", "需关注 1", "过期 1", "临期 1"} {
		if !strings.Contains(status.Text, want) {
			t.Errorf("overview missing %s: %s", want, status.Text)
		}
	}
	certs := svc.renderCertsCard(t.Context(), access, 1)
	if !strings.Contains(certs.Text, "已过期") || strings.Contains(certs.Text, "剩余 -") || strings.Index(certs.Text, "expired.example") > strings.Index(certs.Text, "soon.example") || strings.Index(certs.Text, "soon.example") > strings.Index(certs.Text, "ok.example") {
		t.Errorf("invalid expiry order or labels: %s", certs.Text)
	}
}

func TestTelegramNodeNamesInCards(t *testing.T) {
	entryID, workerID, relayID := "opaque-entry", "opaque-worker", "opaque-relay"
	view := ServiceView{
		Service: storage.Service{
			ID: 1, Kind: storage.ServiceKindWeb, Name: "影音", EntryAgentID: entryID, ServiceAgentID: workerID,
			Entry: storage.ServiceEntryPoint{FrontendURL: "https://media.example.com"},
		},
		Nodes: []ServiceNodeState{
			{AgentID: entryID, Name: "香港 <入口>"},
			{AgentID: workerID, Name: workerID},
			{AgentID: relayID, Name: "中继 & 备用"},
		},
		Issues: []ServiceIssue{{Kind: ServiceCheckApply, State: ServiceCheckFailed, AgentID: relayID}},
	}
	svc := NewTelegramBotService(nil, nil, TelegramBotServiceOptions{
		Services: &stubTelegramServices{views: map[int]ServiceView{1: view}},
		Agents: &stubTelegramAgents{items: []AgentSummary{
			{ID: entryID, Name: "入口（列表）"},
			{ID: workerID, Name: "上海 & 华东"},
			{ID: "opaque-unnamed"},
			{ID: "opaque-fallback", Name: "opaque-fallback"},
		}},
	})
	defer svc.Close()
	access := telegramEffectiveAccess{CanRead: true, Actor: authz.BootstrapActor()}
	nodes := svc.renderNodesCard(t.Context(), access, 1)
	if strings.Contains(nodes.Text, "opaque-") || strings.Count(nodes.Text, "未命名节点") != 2 || !strings.Contains(nodes.Text, "上海 &amp; 华东") {
		t.Fatalf("unexpected node list: %s", nodes.Text)
	}
	detail := svc.renderServiceDetailCard(t.Context(), "bot", access, 1, 1, "")
	if strings.Contains(detail.Text, "opaque-") || strings.Contains(detail.Text, "入口（列表）") {
		t.Fatalf("node ID or stale name in service detail: %s", detail.Text)
	}
	for _, want := range []string{"入口节点    香港 &lt;入口&gt;", "服务节点    上海 &amp; 华东", "节点应用 · 失败 · 中继 &amp; 备用"} {
		if !strings.Contains(detail.Text, want) {
			t.Errorf("missing %s: %s", want, detail.Text)
		}
	}
}

func TestTelegramNodesShowRunningVersion(t *testing.T) {
	svc := NewTelegramBotService(nil, nil, TelegramBotServiceOptions{
		Agents: &stubTelegramAgents{items: []AgentSummary{
			{ID: "a1", Name: "在线节点", Version: "1.5.36", CurrentRevision: 12, DesiredRevision: 10},
			{ID: "a2", Name: "同步节点", Version: "v2.1", DesiredVersion: "3.0.0", CurrentRevision: 5, DesiredRevision: 6},
			{ID: "a3", Name: "离线节点", Status: "offline", RuntimePackageVersion: "2.0<rc>"},
			{ID: "a4", Name: "新节点", DesiredVersion: "3.0.0"},
			{ID: "a5", Name: "受限节点", ConfigBlocked: "upgrade", Version: "dev & test"},
		}},
	})
	defer svc.Close()
	card := svc.renderNodesCard(t.Context(), telegramEffectiveAccess{CanRead: true, Actor: authz.BootstrapActor()}, 1)
	for _, want := range []string{
		"🟢 在线    <b>在线节点</b> · v1.5.36",
		"🟡 待同步    <b>同步节点</b> · v2.1 · 已锁定 · 同步 5/6",
		"🔴 离线    <b>离线节点</b> · v2.0&lt;rc&gt;",
		"<b>新节点</b> · 版本未上报",
		"🟡 需升级    <b>受限节点</b> · dev &amp; test",
	} {
		if !strings.Contains(card.Text, want) {
			t.Errorf("missing %q in %s", want, card.Text)
		}
	}
	if strings.Contains(card.Text, "3.0.0") || strings.Contains(card.Text, "同步 12/10") {
		t.Fatalf("misleading node state: %s", card.Text)
	}
}

func TestTelegramNodePackageAlignment(t *testing.T) {
	digest := strings.Repeat("ab", 32)
	agents := &stubTelegramAgents{items: []AgentSummary{
		{ID: "local", IsLocal: true, Version: "dev"},
		{ID: "a", Name: "东区", Version: "1", RuntimePackageVersion: "1", RuntimePackageSHA256: digest, DesiredPackageSHA256: digest, PackageSyncStatus: "aligned"},
		{ID: "b", Name: "西区", Version: "1.5.36", RuntimePackageVersion: "1.5.36", RuntimePackageSHA256: strings.ToUpper(digest), DesiredPackageSHA256: digest, PackageSyncStatus: "aligned"},
	}}
	svc := NewTelegramBotService(nil, nil, TelegramBotServiceOptions{Agents: agents})
	defer svc.Close()
	render := func() string {
		return svc.renderNodesCard(t.Context(), telegramEffectiveAccess{CanRead: true, Actor: authz.BootstrapActor()}, 1).Text
	}
	if text := render(); !strings.Contains(text, "2 个远程节点均与面板包一致") || strings.Contains(text, "v1") || strings.Count(text, "abababab") != 1 {
		t.Fatal(text)
	}
	agents.items[1].DesiredVersion = "sha256:" + digest
	if text := render(); strings.Contains(text, "均与面板包一致") || strings.Contains(text, "v1") ||
		!strings.Contains(text, "1 个已锁定") || !strings.Contains(text, "<b>东区</b> · 已锁定") ||
		strings.Count(text, "abababab") != 1 || strings.Contains(text, digest) {
		t.Fatal(text)
	}
	agents.items[1].DesiredVersion = "v2.0"
	agents.items[1].PackageSyncStatus = "unavailable"
	if text := render(); !strings.Contains(text, "固定包不可用") || strings.Contains(text, "均与面板包一致") {
		t.Fatal(text)
	}
	agents.items[1].PackageSyncStatus = "aligned"
	agents.items[1].DesiredVersion = "1"
	if text := render(); strings.Contains(text, "均与面板包一致") || !strings.Contains(text, "v1 · 已锁定") {
		t.Fatal(text)
	}
	agents.items[1].DesiredVersion = ""
	agents.items[2].PackageSyncStatus = "pending"
	agents.items[2].RuntimePackageSHA256 = strings.Repeat("cd", 32)
	if text := render(); strings.Contains(text, "均与面板包一致") || !strings.Contains(text, "包待同步") ||
		!strings.Contains(text, "abababab") || !strings.Contains(text, "cdcdcdcd") {
		t.Fatal(text)
	}
}

func TestTelegramIssueHonorsNodeVisibility(t *testing.T) {
	store, vault, mgr := newTelegramTestEnv(t)
	ctx := t.Context()
	group, err := mgr.CreateResourceGroup(ctx, "other-team", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.BindResource(ctx, storage.ResourceBindingRow{ID: "rb_hidden_node", ResourceKind: "agent", ResourceID: "hidden-id", ResourceGroupID: group.ID, UpdatedAt: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	view := ServiceView{
		Service: storage.Service{ID: 1, Kind: storage.ServiceKindWeb, EntryAgentID: "local", Name: "影音"},
		Nodes:   []ServiceNodeState{{AgentID: "hidden-id", Name: "private relay"}},
		Issues:  []ServiceIssue{{Kind: ServiceCheckApply, State: ServiceCheckFailed, AgentID: "hidden-id"}},
	}
	svc := NewTelegramBotService(store, vault, TelegramBotServiceOptions{
		AccessManager: mgr,
		Services:      &stubTelegramServices{views: map[int]ServiceView{1: view}},
		Agents:        &stubTelegramAgents{items: []AgentSummary{{ID: "hidden-id", Name: "private relay"}, {ID: "visible-id"}, {ID: "unnamed-id"}}},
		Certificates:  &stubTelegramCerts{items: []ManagedCertificate{{ID: 42, TargetAgentIDs: []string{"visible-id"}}}},
		Alerts: telegramAlertProjection{deliveries: []AlertDelivery{
			{EventType: AlertEventNodeOffline, TargetID: "hidden-id", AgentName: "private relay", Title: "节点离线: hidden-id"},
			{EventType: AlertEventTrafficQuotaWarning, TargetID: "visible-id", AgentName: "上海 & 华东", Title: "节点流量配额预警: visible-id"},
			{EventType: AlertEventNodeRecovered, TargetID: "unnamed-id", Title: "节点恢复在线: unnamed-id"},
			{EventType: AlertEventCertRenewalFailed, TargetID: "42", Title: "deleted issuer", issuerAgentID: "gone"},
			{EventType: AlertEventCertRenewalFailed, TargetID: "42", Title: "hidden issuer", issuerAgentID: "hidden-id"},
			{EventType: AlertEventCertRenewalFailed, TargetID: "42", Title: "unknown issuer", Summary: "签发节点 private relay · 公网 HTTP-01 证书 example.test"},
			{EventType: AlertEventCertRenewalFailed, TargetID: "42", Title: "visible issuer", issuerAgentID: "visible-id"},
		}},
	})
	defer svc.Close()
	access := telegramEffectiveAccess{CanRead: true, Actor: authz.BootstrapActor(), RestrictGroups: true, AllowedGroupSet: map[string]struct{}{authz.DefaultResourceGroup: {}}}
	detail := svc.renderServiceDetailCard(ctx, "bot", access, 1, 1, "")
	if strings.Contains(detail.Text, "private relay") || strings.Contains(detail.Text, "hidden-id") || !strings.Contains(detail.Text, "受限节点") || !strings.Contains(detail.Text, "本机节点") {
		t.Fatalf("restricted node in service details: %s", detail.Text)
	}
	alerts := svc.renderAlertsCard(ctx, access, 1, false)
	if !strings.Contains(alerts.Text, "visible issuer") || strings.Contains(alerts.Text, "hidden issuer") || strings.Contains(alerts.Text, "unknown issuer") || strings.Contains(alerts.Text, "deleted issuer") {
		t.Fatal("certificate issuer outside chat scope", alerts.Text)
	}
	if strings.Contains(alerts.Text, "-id") || strings.Contains(alerts.Text, "private relay") || strings.Contains(alerts.Text, "节点离线") || !strings.Contains(alerts.Text, "上海 &amp; 华东") || !strings.Contains(alerts.Text, "未命名节点") {
		t.Fatalf("incorrect visible node names in delivery history: %s", alerts.Text)
	}
}

func TestTelegramStructuredDiagnosisAndAlertContent(t *testing.T) {
	view := ServiceView{Service: storage.Service{ID: 1, Name: "Media & music"}}
	result := map[string]any{
		"summary": map[string]any{"sent": 5, "succeeded": 4, "failed": 1, "avg_latency_ms": 17.5, "extra": "private"},
		"samples": []any{"private"},
	}
	card := formatTelegramDiagnoseResult(view, TaskRecord{State: "completed", Result: result})
	for _, want := range []string{"成功 4", "失败 1", "17.5 ms", "Media &amp; music"} {
		if !strings.Contains(card.Text, want) {
			t.Errorf("missing %s in %s", want, card.Text)
		}
	}
	if strings.Contains(card.Text, "map[") || strings.Contains(card.Text, "private") {
		t.Error("raw task result leaked")
	}
	card = formatTelegramDiagnoseResult(view, TaskRecord{State: "failed", Error: "private error"})
	if strings.Contains(card.Text, "private") {
		t.Error("raw task error leaked")
	}
	event := AlertEvent{
		EventType: AlertEventMCPServiceChanged, Severity: "warning",
		Title: "MCP 服务变更：service_update", TargetID: "87",
		Summary: "User nre_mcp_SENSITIVE changed service #87 via service_update",
		Details: map[string]any{"client_name": "AI <ops>", "service_id": 87, "service_name": "电影 & 音乐", "tool": "service_update", "operation_id": "long_op_id"},
	}
	msg := (telegramClock{}).alert(event, true)
	if !strings.Contains(msg, "电影 &amp; 音乐") || !strings.Contains(msg, "AI &lt;ops&gt;") || strings.Contains(msg, "SENSITIVE") || !strings.Contains(msg, "修改服务") || strings.Contains(msg, "service_update") {
		t.Errorf("wrong projection: %s", msg)
	}
	event = AlertEvent{Title: strings.Repeat("<&测试>", 1600), Summary: strings.Repeat("过长文本 &", 1200), EventType: AlertEventTest}
	msg = (telegramClock{}).alert(event, true)
	var parsed any
	if err := xml.Unmarshal([]byte("<msg>"+msg+"</msg>"), &parsed); err != nil || len([]rune(msg)) > telegramMaxMessageRunes {
		t.Errorf("invalid alert HTML: %v (length %d)", err, len([]rune(msg)))
	}
}

func TestTelegramAlertRejectsNegativeOK(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error_code": 403, "description": "rejected 123:SECRET"})
	}))
	defer api.Close()
	alerts := NewAlertService(nil, nil, AlertServiceOptions{AllowPrivateTargets: true})
	defer alerts.Close()
	err := alerts.sendTelegram(t.Context(), map[string]any{"api_base_url": api.URL, "chat_id": "101"}, map[string]string{"bot_token": "123:SECRET"}, AlertEvent{Title: "test"})
	if err == nil || strings.Contains(err.Error(), "SECRET") {
		t.Fatalf("bot rejected message: %v", err)
	}
}

type telegramAlertProjection struct {
	TelegramAlertAPI
	deliveries []AlertDelivery
}

func (telegramAlertProjection) GetMute(context.Context) (AlertMuteState, error) {
	return AlertMuteState{}, nil
}

func (a telegramAlertProjection) QueryDeliveries(context.Context, AlertDeliveryQuery) (AlertDeliveryPage, error) {
	if a.deliveries != nil {
		return AlertDeliveryPage{Page: 1, Total: int64(len(a.deliveries)), Deliveries: a.deliveries}, nil
	}
	return AlertDeliveryPage{Page: 1, Total: 1, Deliveries: []AlertDelivery{{
		EventType: AlertEventMCPServiceChanged, Title: "Service change", Status: "sent", ChannelName: "private channel",
		AffectedServices: []ServiceReference{{ID: 11, Kind: storage.ServiceKindWeb, EntryAgentID: "local", Name: "private service"}},
	}}}, nil
}

func TestTelegramDeliveryProjectionByScope(t *testing.T) {
	svc := NewTelegramBotService(nil, nil, TelegramBotServiceOptions{Alerts: telegramAlertProjection{}})
	defer svc.Close()
	access := telegramEffectiveAccess{Actor: authz.BootstrapActor(), CanRead: true}
	full := svc.renderAlertsCard(t.Context(), access, 1, false)
	if !strings.Contains(full.Text, "private channel") || !strings.Contains(full.Text, "private service") {
		t.Fatalf("admin needs service and channel: %s", full.Text)
	}
	access.RestrictGroups = true
	access.AllowedGroupSet = map[string]struct{}{authz.DefaultResourceGroup: {}}
	scoped := svc.renderAlertsCard(t.Context(), access, 1, false)
	if strings.Contains(scoped.Text, "private") || !strings.Contains(scoped.Text, "Service change") {
		t.Fatalf("scoped delivery projection: %s", scoped.Text)
	}
}

func TestTelegramManagedAcknowledgement(t *testing.T) {
	for _, body := range []string{"", "<html>Login required</html>", "{\"ok\":false}"} {
		resp := &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}
		if _, err := readTelegramResponse(resp, false); err == nil {
			t.Fatalf("invalid reply counted as success: %q", body)
		}
	}
}

func TestTelegramStatusSensitiveFields(t *testing.T) {
	view := ServiceView{Service: storage.Service{Kind: storage.ServiceKindWeb, Entry: storage.ServiceEntryPoint{
		FrontendURL: "https://user:private@example.org/path?secret=private",
	}}}
	if entry := serviceEntryLabel(view); entry != "https://example.org" {
		t.Errorf("unsafe entry: %s", entry)
	}
	text := telegramText("Bearer private-code token=private-code nre_mcp_private http://user:private@example.org/bot123456:private", 96)
	if strings.Contains(text, "private") {
		t.Errorf("credential in message: %s", text)
	}
	message := strings.Repeat("<b>"+strings.Repeat("&amp;", 32)+"</b>\n", 40)
	clipped := truncateTelegramHTML(message)
	var decoded any
	if err := xml.Unmarshal([]byte("<msg>"+clipped+"</msg>"), &decoded); err != nil || len([]rune(clipped)) > telegramMaxMessageRunes {
		t.Errorf("unbalanced card or too many characters: %v (%d)", err, len([]rune(clipped)))
	}
}

func TestTelegramMCPAuditReportsDeliveryFailure(t *testing.T) {
	ctrl := &stubTelegramMCP{enabled: true, audit: []TelegramMCPAuditEntry{{Tool: "alert_channel_test", Decision: "allowed", Reason: "delivery_failed"}}}
	svc := NewTelegramBotService(nil, nil, TelegramBotServiceOptions{MCP: ctrl})
	defer svc.Close()
	card := svc.renderMCPAuditCard(t.Context(), telegramEffectiveAccess{Actor: authz.BootstrapActor(), CanRead: true}, 1)
	if !strings.Contains(card.Text, "投递失败") || strings.Contains(card.Text, "放行") {
		t.Fatal(card.Text)
	}
}

func TestTelegramDiagnosticsAllowSerialProbes(t *testing.T) {
	svc := NewTelegramBotService(nil, nil, TelegramBotServiceOptions{})
	defer svc.Close()
	view := ServiceView{Service: storage.Service{ID: 9, Enabled: true, Kind: storage.ServiceKindWeb, EntryAgentID: "edge", Backends: []storage.ServiceBackend{{URL: "https://example.com"}}}}
	task, err := ServiceDiagnoseTask(view)
	if err != nil || task.TTL != 65*time.Second || svc.diagnoseTimeout < task.TTL {
		t.Fatalf("HTTP diagnostics trimmed too early: %v %s %s", err, task.TTL, svc.diagnoseTimeout)
	}
	view.Kind = storage.ServiceKindPort
	view.Entry.Protocol = storage.ServiceProtocolTCP
	view.Routing.RelayLayers = [][]int{{1, 2}, {3, 4}}
	task, err = ServiceDiagnoseTask(view)
	if err != nil || task.TTL != 135*time.Second || svc.diagnoseTimeout < task.TTL {
		t.Fatalf("relay diagnostics trimmed too early: %v %s %s", err, task.TTL, svc.diagnoseTimeout)
	}
	view.Entry.Protocol = storage.ServiceProtocolUDP
	if _, err = ServiceDiagnoseTask(view); err == nil {
		t.Fatal("UDP-only service accepted a TCP probe")
	}
}

func TestTelegramMCPKeepsActiveClientsDistinct(t *testing.T) {
	clients := make([]TelegramMCPClientSummary, telegramPageSize)
	for i := range clients {
		clients[i] = TelegramMCPClientSummary{Name: "Expired", Status: "expired"}
	}
	for _, id := range []string{"client-first", "client-second"} {
		clients = append(clients, TelegramMCPClientSummary{ID: id, Name: "Ops", Status: "active", Actions: []string{"read", "logs", "diagnose", "preview", "create", "update", "enable", "disable", "retry", "cutover", "restore", "node_retry"}})
	}
	ctrl := &stubTelegramMCP{enabled: true, clients: clients}
	svc := NewTelegramBotService(nil, nil, TelegramBotServiceOptions{MCP: ctrl})
	defer svc.Close()
	access := telegramEffectiveAccess{Actor: authz.BootstrapActor(), CanRead: true, CanRevokeMCP: true}
	card := svc.renderMCPCard(t.Context(), "bot", access, 1)
	if !strings.Contains(card.Text, "服务运维") || !strings.Contains(card.Text, "节点重试") || !strings.Contains(card.Text, "first") || !strings.Contains(card.Text, "second") || len(card.Buttons) < 2 || card.Buttons[0][0].Text == card.Buttons[1][0].Text {
		t.Fatal("duplicate clients or hidden capabilities", card)
	}
	if got := telegramClientActions([]string{"read", "update"}); got != "读取、修改" {
		t.Fatalf("overstated grant: %q", got)
	}
}

func TestTelegramMCPCardWithoutEffectiveActions(t *testing.T) {
	ctrl := &stubTelegramMCP{enabled: true, clients: []TelegramMCPClientSummary{
		{ID: "client1", Name: "Ops", Status: "active", Actions: []string{}},
	}}
	svc := NewTelegramBotService(nil, nil, TelegramBotServiceOptions{MCP: ctrl})
	defer svc.Close()
	access := telegramEffectiveAccess{Actor: authz.BootstrapActor(), CanRead: true, CanRevokeMCP: true}
	card := svc.renderMCPCard(t.Context(), "bot1", access, 1)
	if strings.Contains(card.Text, "有效") || strings.Count(card.Text, "无可用权限") != 1 {
		t.Fatalf("misleading client status: %s", card.Text)
	}
	if len(card.Buttons) == 0 || len(card.Buttons[0]) == 0 || card.Buttons[0][0].Text != "🚫 紧急撤销 Ops" {
		t.Fatal("administrator should still be able to revoke the token")
	}
}

func TestTelegramReapprovalKeepsChatScope(t *testing.T) {
	store, vault, mgr := newTelegramTestEnv(t)
	svc := NewTelegramBotService(store, vault, TelegramBotServiceOptions{AccessManager: mgr})
	defer svc.Close()
	ctx := t.Context()
	actor := authz.BootstrapActor()
	if err := store.SaveTelegramBot(ctx, storage.TelegramBotRow{ID: "bot", Name: "Ops", Mode: TelegramModePolling}); err != nil {
		t.Fatal(err)
	}
	input := TelegramBotBindingInput{ChatID: "321", ChatType: "private", Role: TelegramRoleReadonly, ResourceGroups: []string{authz.DefaultResourceGroup}}
	owner, err := mgr.CreateUser(ctx, "tg-owner", "TG Owner", "VerySecurePass123!", []string{authz.RoleOperator})
	if err != nil {
		t.Fatal(err)
	}
	issuer, err := mgr.ResolveIssuer(ctx, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	prior, err := svc.CreateBinding(ctx, issuer, "bot", input)
	if err != nil {
		t.Fatal(err)
	}
	input.ResourceGroups = nil
	input.Role = TelegramRoleOperator
	if _, err := svc.CreateBinding(ctx, actor, "bot", input); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate create: %v", err)
	}
	code, err := svc.CreatePairingCode(ctx, actor, "bot")
	if err != nil {
		t.Fatal(err)
	}
	claim := storage.TelegramPairingClaim{ChatID: "321", UserID: "321", ChatType: "private"}
	if _, ok, err := store.ClaimTelegramPairingCode(ctx, code.Code, "bot", claim, time.Now().UTC()); !ok || err != nil {
		t.Fatal("claim", err)
	}
	if _, _, err := svc.ApprovePairingCode(ctx, actor, "bot", code.Code, TelegramPairingApproveInput{Role: TelegramRoleOperator}); !errors.Is(err, ErrConflict) {
		t.Fatalf("approval ignored a newer binding: %v", err)
	}
	binding, _, err := svc.ApprovePairingCode(ctx, actor, "bot", code.Code, TelegramPairingApproveInput{Role: TelegramRoleOperator, BindingVersion: prior.Version})
	if err != nil || binding.ID != prior.ID || binding.IssuerID != owner.ID || binding.Role != TelegramRoleOperator || len(binding.ResourceGroups) != 1 || binding.ResourceGroups[0] != authz.DefaultResourceGroup {
		t.Fatalf("reapproval: %+v %v", binding, err)
	}
	disabled := false
	edited, err := svc.UpdateBinding(ctx, actor, "bot", binding.ID, TelegramBotBindingInput{Role: TelegramRoleReadonly, Enabled: &disabled, BindingVersion: binding.Version})
	if err != nil || edited.Enabled || len(edited.ResourceGroups) != 1 {
		t.Fatalf("edit: %+v %v", edited, err)
	}
	if _, err := svc.UpdateBinding(ctx, actor, "bot", binding.ID, TelegramBotBindingInput{BindingVersion: binding.Version, Role: TelegramRoleOperator}); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale edit restored permissions: %v", err)
	}
	stored, found, err := store.GetTelegramBotBinding(ctx, binding.ID)
	if !found || err != nil || stored.IssuerID != owner.ID || edited.Version != telegramBindingVersion(stored) || stored.Enabled || stored.Role != TelegramRoleReadonly || stored.ResourceGroupsJSON != `["default"]` {
		t.Fatalf("stored grant: %+v %v", stored, err)
	}
	second, err := svc.CreatePairingCode(ctx, actor, "bot")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok, err := store.ClaimTelegramPairingCode(ctx, second.Code, "bot", claim, time.Now().UTC()); !ok || err != nil {
		t.Fatal("reclaim", err)
	}
	if err := svc.DeleteBinding(ctx, "bot", binding.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.ApprovePairingCode(ctx, actor, "bot", second.Code, TelegramPairingApproveInput{BindingVersion: edited.Version}); !errors.Is(err, ErrConflict) {
		t.Fatalf("revoked grant was restored: %v", err)
	}

}

func TestTelegramAlertTopicActions(t *testing.T) {
	store, vault, mgr := newTelegramTestEnv(t)
	api := newFakeTelegramAPIServer(t)
	alerts := NewAlertService(store, vault, AlertServiceOptions{AllowPrivateTargets: true})
	defer alerts.Close()
	svc := NewTelegramBotService(store, vault, TelegramBotServiceOptions{Alerts: alerts, AccessManager: mgr, AllowPrivateTargets: true})
	defer svc.Close()
	alerts.SetTelegramBotResolver(svc)

	ctx := t.Context()
	admin := authz.BootstrapActor()
	bot, err := svc.CreateBot(ctx, admin, TelegramBotInput{
		Name: "Ops", Mode: TelegramModeWebhook, APIBaseURL: api.server.URL,
		WebhookBaseURL: "https://example.org", Secrets: map[string]string{"bot_token": "123:SECRET"},
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.CreateBinding(ctx, admin, bot.ID, TelegramBotBindingInput{
		ChatID: "-752", ChatType: "supergroup", AllowedUserIDs: []string{"101"}, Role: TelegramRoleOperator,
	})
	if err != nil {
		t.Fatal(err)
	}
	channel, err := alerts.CreateChannel(ctx, AlertChannelInput{
		Name: "Ops channel", Type: AlertChannelTypeTelegram,
		Config: map[string]any{"chat_id": "-752", "bot_id": bot.ID, "inline_actions": true, "message_thread_id": 42},
	})
	if err != nil {
		t.Fatal(err)
	}
	if delivery, err := alerts.TestChannel(ctx, channel.ID); err != nil || delivery.Status != "sent" {
		t.Fatalf("test delivery: %v %v", delivery.Status, err)
	}
	api.mu.Lock()
	secret := api.setWebhookSec
	api.mu.Unlock()
	last := func(method string) map[string]any {
		t.Helper()
		call, ok := api.lastCall(method)
		if !ok {
			t.Fatalf("missing %s", method)
		}
		return call.Payload
	}
	press := func(userID, msgID int64, data string) {
		t.Helper()
		raw, err := json.Marshal(telegramUpdate{CallbackQuery: &telegramCallbackQuery{
			ID: "cb", Data: data, From: telegramUser{ID: userID}, Message: &telegramMessage{
				Chat: telegramChat{ID: -752, Type: "supergroup"}, MessageID: msgID, IsTopicMessage: true, ThreadID: 42,
			},
		}})
		if err != nil {
			t.Fatal(err)
		}
		if err := svc.HandleWebhook(ctx, bot.ID, secret, raw); err != nil {
			t.Fatal(err)
		}
	}
	requireMute := func(want bool) {
		t.Helper()
		mute, err := alerts.GetMute(ctx)
		if err != nil || want != mute.Active {
			t.Fatalf("want mute %t: %+v %v", want, mute, err)
		}
	}

	alert := last("sendMessage")
	if !strings.Contains(stringConfigValue(alert, "text"), "Ops channel") {
		t.Fatal("missing channel name")
	}
	press(101, 1, findButtonCallbackByLabel(t, alert, "运行总览"))
	if api.countCalls("editMessageText") != 0 || api.countCalls("sendMessage") != 2 || intConfigValue(last("sendMessage"), "message_thread_id", 0) != 42 {
		t.Fatal("navigation changed the original alert or opened outside the forum topic")
	}
	mute := findButtonCallbackByLabel(t, alert, "全局静默")
	press(202, 1, mute)
	if api.countCalls("sendMessage") != 2 || !strings.Contains(stringConfigValue(last("answerCallbackQuery"), "text"), "权限不足") {
		t.Fatal("unlisted group member opened write prompt")
	}
	press(101, 1, mute)
	requireMute(false)
	prompt := last("sendMessage")
	if api.countCalls("editMessageText") != 0 || intConfigValue(prompt, "message_thread_id", 0) != 42 {
		t.Fatal("mute prompt replaced alert or left topic")
	}
	confirm := findButtonCallbackByLabel(t, prompt, "确认执行")
	press(202, 3, confirm)
	requireMute(false)
	press(101, 3, confirm)
	requireMute(true)
	press(101, 3, findButtonCallbackByLabel(t, last("editMessageText"), "静默设置"))
	press(101, 3, findButtonCallbackByLabel(t, last("editMessageText"), "解除静默"))
	requireMute(true)
	press(101, 3, findButtonCallbackByLabel(t, last("editMessageText"), "确认执行"))
	requireMute(false)

	// The confirmation must not overwrite a window created or extended
	// through another interface while the Telegram prompt was open.
	setMaintenance := func(seconds int) AlertMuteState {
		t.Helper()
		state, err := alerts.SetMute(ctx, AlertMuteInput{DurationSeconds: seconds, Reason: "maintenance"})
		if err != nil {
			t.Fatal(err)
		}
		return state
	}
	requireConflict := func(want AlertMuteState) {
		t.Helper()
		state, err := alerts.GetMute(ctx)
		if err != nil || !state.Active || state.MutedUntil != want.MutedUntil || state.Reason != want.Reason {
			t.Fatalf("concurrent maintenance window changed: %v", err)
		}
		if !strings.Contains(stringConfigValue(last("editMessageText"), "text"), "静默状态已变更") {
			t.Fatal("missing conflict notice")
		}
	}
	press(101, 1, mute)
	confirm = findButtonCallbackByLabel(t, last("sendMessage"), "确认执行")
	window := setMaintenance(14400)
	press(101, 4, confirm)
	requireConflict(window)

	before := api.countCalls("sendMessage")
	press(101, 1, mute)
	if api.countCalls("sendMessage") != before || !strings.Contains(stringConfigValue(last("answerCallbackQuery"), "text"), "/mute") {
		t.Fatal("old alert offered to replace an active maintenance window")
	}
	press(101, 4, "n:mt")
	menu := last("editMessageText")
	clear := findButtonCallbackByLabel(t, menu, "解除静默")
	adjust := findButtonCallbackByLabel(t, menu, "30 分钟")
	press(101, 4, clear)
	prompt = last("editMessageText")
	if !strings.Contains(stringConfigValue(prompt, "text"), svc.displayClock.timestamp(window.MutedUntil)) {
		t.Fatal("clear prompt did not identify the active window")
	}
	confirm = findButtonCallbackByLabel(t, prompt, "确认执行")
	window = setMaintenance(86400)
	press(101, 4, confirm)
	requireConflict(window)
	for _, stale := range []string{clear, adjust} {
		before := api.countCalls("editMessageText")
		press(101, 4, stale)
		if api.countCalls("editMessageText") != before || !strings.Contains(stringConfigValue(last("answerCallbackQuery"), "text"), "静默状态已变更") {
			t.Fatal("stale menu offered to change a different maintenance window")
		}
	}
	press(101, 4, "n:mt")
	press(101, 4, findButtonCallbackByLabel(t, last("editMessageText"), "30 分钟"))
	prompt = last("editMessageText")
	text := stringConfigValue(prompt, "text")
	if !strings.Contains(text, svc.displayClock.timestamp(window.MutedUntil)) || !strings.Contains(text, "30 分钟") || strings.Contains(text, "maintenance") {
		t.Fatal("adjustment prompt should include only the current deadline and new duration")
	}
	press(101, 4, findButtonCallbackByLabel(t, prompt, "确认执行"))
	if state, err := alerts.GetMute(ctx); err != nil || !state.Active || state.RemainingSeconds > 1800 {
		t.Fatalf("current menu failed to adjust mute: %v", err)
	}
	// An expired record is inactive but still has a snapshot in storage.
	if err := store.SaveAlertMute(ctx, storage.AlertMuteRecord{MutedUntil: time.Now().UTC().Add(-time.Hour)}); err != nil {
		t.Fatal(err)
	}
	requireMute(false)
	press(101, 1, mute)
	press(101, 5, findButtonCallbackByLabel(t, last("sendMessage"), "确认执行"))
	requireMute(true)
	if _, err := alerts.ClearMute(ctx); err != nil {
		t.Fatal(err)
	}

	if _, err := store.RecordAlertDelivery(ctx, storage.AlertDeliveryRow{
		ChannelID: channel.ID, Title: "Failed alert", EventType: AlertEventTest, Severity: "warning", Status: "failed", CreatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	press(101, 3, "n:al:1")
	press(101, 3, findButtonCallbackByLabel(t, last("editMessageText"), "仅看失败"))
	filtered := stringConfigValue(last("editMessageText"), "text")
	if !strings.Contains(filtered, "Failed alert") || strings.Contains(filtered, "NRE 告警测试通知") {
		t.Fatalf("incorrect failed filter: %s", filtered)
	}
	press(101, 3, findButtonCallbackByLabel(t, last("editMessageText"), "全部记录"))
	if !strings.Contains(stringConfigValue(last("editMessageText"), "text"), "NRE 告警测试通知") {
		t.Fatal("all deliveries did not restore sent items")
	}
}

func TestTelegramFilteredNavigationAndCancel(t *testing.T) {
	store, vault, mgr := newTelegramTestEnv(t)
	api := newFakeTelegramAPIServer(t)
	services := &stubTelegramServices{views: map[int]ServiceView{}}
	for i := 1; i <= 7; i++ {
		name := fmt.Sprintf("影音 %d", i)
		if i == 7 {
			name = "Unrelated"
		}
		services.views[i] = ServiceView{Service: storage.Service{ID: i, Name: name, Kind: storage.ServiceKindWeb, Enabled: true, EntryAgentID: "local"}, Status: ServiceStatusActive, Version: "v1"}
	}
	svc := NewTelegramBotService(store, vault, TelegramBotServiceOptions{AccessManager: mgr, Services: services, AllowPrivateTargets: true})
	defer svc.Close()
	ctx := t.Context()
	admin := authz.BootstrapActor()
	bot, err := svc.CreateBot(ctx, admin, TelegramBotInput{Name: "Ops", Mode: TelegramModeWebhook, APIBaseURL: api.server.URL, WebhookBaseURL: "https://example.org", Secrets: map[string]string{"bot_token": "123:SECRET"}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.CreateBinding(ctx, admin, bot.ID, TelegramBotBindingInput{ChatID: "-752", ChatType: "supergroup", AllowedUserIDs: []string{"101"}, Role: TelegramRoleOperator})
	if err != nil {
		t.Fatal(err)
	}
	api.mu.Lock()
	secret := api.setWebhookSec
	api.mu.Unlock()
	chat := telegramChat{ID: -752, Type: "supergroup"}
	sender := telegramUser{ID: 101}
	update := func(input any) {
		t.Helper()
		raw, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		if err := svc.HandleWebhook(ctx, bot.ID, secret, raw); err != nil {
			t.Fatal(err)
		}
	}
	command := func(value string) {
		update(map[string]any{"message": map[string]any{"message_id": 40, "message_thread_id": 42, "is_topic_message": true, "chat": chat, "from": sender, "text": value}})
	}
	press := func(data string) {
		update(telegramUpdate{CallbackQuery: &telegramCallbackQuery{ID: "cb", From: sender, Data: data, Message: &telegramMessage{MessageID: 50, Chat: chat}}})
	}
	last := func(method string) map[string]any {
		t.Helper()
		call, ok := api.lastCall(method)
		if !ok {
			t.Fatalf("no %s", method)
		}
		return call.Payload
	}
	command("/services@other_bot")
	if api.countCalls("sendMessage") != 0 {
		t.Error("responded to another bot's command")
	}
	command("/services@NRE_TEST_BOT 影音")
	first := last("sendMessage")
	if intConfigValue(first, "message_thread_id", 0) != 42 {
		t.Error("reply outside the original forum topic")
	}
	next := findButtonCallbackByLabel(t, first, "下一页")
	if strings.Contains(next, "影音") {
		t.Error("query copied into callback payload")
	}
	press(next)
	second := last("editMessageText")
	if !strings.Contains(stringConfigValue(second, "text"), "影音") || strings.Contains(stringConfigValue(second, "text"), "Unrelated") {
		t.Fatalf("filter lost: %v", second)
	}
	press(findButtonCallbackByLabel(t, second, "刷新"))
	if !strings.Contains(stringConfigValue(last("editMessageText"), "text"), "影音") {
		t.Errorf("refresh lost filter")
	}
	press(findButtonCallbackByLabel(t, second, "#"))
	detail := last("editMessageText")
	press(findButtonCallbackByLabel(t, detail, "返回列表"))
	if !strings.Contains(stringConfigValue(last("editMessageText"), "text"), "2/2") {
		t.Error("returned to wrong page")
	}
	press(findButtonCallbackByLabel(t, detail, "停用服务"))
	prompt := last("editMessageText")
	cancel := findButtonCallbackByLabel(t, prompt, "取消")
	press(cancel)
	cancelled := last("editMessageText")
	if !strings.Contains(stringConfigValue(cancelled, "text"), "已取消") {
		t.Errorf("missing cancel: %v", cancelled)
	}
	n := api.countCalls("editMessageText")
	press(cancel)
	press(findButtonCallbackByLabel(t, prompt, "确认执行"))
	if api.countCalls("editMessageText") != n || len(services.patched) != 0 {
		t.Error("consumed token changed message or service")
	}
	press(findButtonCallbackByLabel(t, detail, "停用服务"))
	confirm := findButtonCallbackByLabel(t, last("editMessageText"), "确认执行")
	for id, view := range services.views {
		view.Version = "v2"
		services.views[id] = view
	}
	press(confirm)
	if len(services.patched) != 0 {
		t.Error("stale confirmation mutated a newer service version")
	}
}
