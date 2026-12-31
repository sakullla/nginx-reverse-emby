package http

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/secrets"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func TestAlertHandlersDraftTestMutePaginationRetryAndAudit(t *testing.T) {
	t.Parallel()
	store, err := newHTTPTestSQLiteStore(t, t.TempDir())
	if err != nil {
		t.Fatalf("NewSQLiteStore failed: %v", err)
	}
	defer func() { _ = store.Close() }()

	key := bytes.Repeat([]byte{0x55}, 32)
	vault, err := secrets.NewVault(store, secrets.Keyring{
		CurrentKeyID: "k1",
		Keys:         map[string][]byte{"k1": key},
	})
	if err != nil {
		t.Fatalf("NewVault failed: %v", err)
	}

	var shouldFail atomic.Bool
	targetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if shouldFail.Load() {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer targetSrv.Close()

	alertSvc := service.NewAlertService(store, vault, service.AlertServiceOptions{
		AllowPrivateTargets: true,
	})
	defer func() { _ = alertSvc.Close() }()

	cfg := config.Default()
	cfg.DataDir = newWritableTestDataDir(t)
	cfg.PanelToken = "panel-secret-token"
	handler, err := NewRouter(Dependencies{
		Config:       cfg,
		AlertService: alertSvc,
		SecretVault:  vault,
		AuditStore:   store,
	})
	if err != nil {
		t.Fatalf("NewRouter failed: %v", err)
	}
	if closer, ok := handler.(interface{ Close() error }); ok {
		defer func() { _ = closer.Close() }()
	}

	doReq := func(method, path string, body any) *httptest.ResponseRecorder {
		var reader *bytes.Reader
		if body != nil {
			encoded, _ := json.Marshal(body)
			reader = bytes.NewReader(encoded)
		} else {
			reader = bytes.NewReader(nil)
		}
		req := httptest.NewRequest(method, path, reader)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Panel-Token", cfg.PanelToken)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	// 1. Pre-save draft test endpoint + audit redaction
	draftRec := doReq(http.MethodPost, "/api/alerts/channels/test", map[string]any{
		"name":   "Draft Feishu",
		"type":   "webhook",
		"config": map[string]any{"url": targetSrv.URL, "preset": "feishu"},
		"secrets": map[string]string{
			"secret": "draft-super-secret-value",
		},
	})
	if draftRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on draft test, got %d: %s", draftRec.Code, draftRec.Body.String())
	}
	if strings.Contains(draftRec.Body.String(), "draft-super-secret-value") {
		t.Fatalf("draft test response leaked secret")
	}

	draftAudit, err := store.QueryAuditEvents(t.Context(), storage.AuditEventFilter{
		Action: "alert_channel.test_draft",
		Limit:  5,
	})
	if err != nil || len(draftAudit.Events) != 1 {
		t.Fatalf("expected 1 alert_channel.test_draft audit event, got len=%d err=%v", len(draftAudit.Events), err)
	}
	if strings.Contains(draftAudit.Events[0].MetadataJSON, "draft-super-secret-value") {
		t.Fatalf("audit metadata leaked draft secret: %s", draftAudit.Events[0].MetadataJSON)
	}

	// 2. Global mute GET / PUT / DELETE + validation + audit classification
	if rec := doReq(http.MethodPut, "/api/alerts/mute", map[string]any{
		"muted_until": time.Now().UTC().Add(-5 * time.Minute).Format(time.RFC3339),
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for past mute_until, got %d: %s", rec.Code, rec.Body.String())
	}

	mutePutRec := doReq(http.MethodPut, "/api/alerts/mute", map[string]any{
		"duration_seconds": 1800,
		"reason":           "maintenance",
	})
	if mutePutRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on PUT /api/alerts/mute, got %d: %s", mutePutRec.Code, mutePutRec.Body.String())
	}
	var muteResp struct {
		OK   bool                   `json:"ok"`
		Mute service.AlertMuteState `json:"mute"`
	}
	if err := json.Unmarshal(mutePutRec.Body.Bytes(), &muteResp); err != nil || !muteResp.OK || !muteResp.Mute.Active || muteResp.Mute.Reason != "maintenance" {
		t.Fatalf("unexpected PUT mute response: %s", mutePutRec.Body.String())
	}

	muteGetRec := doReq(http.MethodGet, "/api/alerts/mute", nil)
	if muteGetRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on GET /api/alerts/mute, got %d", muteGetRec.Code)
	}
	muteDelRec := doReq(http.MethodDelete, "/api/alerts/mute", nil)
	if muteDelRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on DELETE /api/alerts/mute, got %d", muteDelRec.Code)
	}

	// 3. Create channel, generate deliveries, check last_delivery & paginated search
	createRec := doReq(http.MethodPost, "/api/alerts/channels", map[string]any{
		"name":   "Ops Webhook",
		"type":   "webhook",
		"config": map[string]any{"url": targetSrv.URL, "preset": "generic"},
	})
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create failed: %d %s", createRec.Code, createRec.Body.String())
	}
	var createResp struct {
		Channel service.AlertChannel `json:"channel"`
	}
	_ = json.Unmarshal(createRec.Body.Bytes(), &createResp)
	chID := createResp.Channel.ID

	// Generate 2 sent + 1 failed delivery
	for i := 0; i < 2; i++ {
		if rec := doReq(http.MethodPost, "/api/alerts/channels/"+chID+"/test", nil); rec.Code != http.StatusOK {
			t.Fatalf("test[%d] failed: %d", i, rec.Code)
		}
	}
	shouldFail.Store(true)
	failTestRec := doReq(http.MethodPost, "/api/alerts/channels/"+chID+"/test", nil)
	if failTestRec.Code != http.StatusOK {
		t.Fatalf("failed test call returned %d", failTestRec.Code)
	}
	var failResp struct {
		Delivery service.AlertDelivery `json:"delivery"`
	}
	_ = json.Unmarshal(failTestRec.Body.Bytes(), &failResp)
	failedID := failResp.Delivery.ID

	// ListChannels includes last_delivery
	listChRec := doReq(http.MethodGet, "/api/alerts/channels", nil)
	var listChResp struct {
		Channels []service.AlertChannel `json:"channels"`
	}
	if err := json.Unmarshal(listChRec.Body.Bytes(), &listChResp); err != nil || len(listChResp.Channels) != 1 || listChResp.Channels[0].LastDelivery == nil || listChResp.Channels[0].LastDelivery.Status != "failed" {
		t.Fatalf("expected last_delivery on ListChannels, got %s", listChRec.Body.String())
	}

	// Paginated & filtered GET /api/alerts/deliveries
	page1Rec := doReq(http.MethodGet, "/api/alerts/deliveries?page=1&page_size=2&q=Ops", nil)
	if page1Rec.Code != http.StatusOK {
		t.Fatalf("GET deliveries page 1 failed: %d %s", page1Rec.Code, page1Rec.Body.String())
	}
	var page1Resp struct {
		OK         bool                    `json:"ok"`
		Deliveries []service.AlertDelivery `json:"deliveries"`
		Total      int64                   `json:"total"`
		Page       int                     `json:"page"`
		PageSize   int                     `json:"page_size"`
		HasMore    bool                    `json:"has_more"`
	}
	if err := json.Unmarshal(page1Rec.Body.Bytes(), &page1Resp); err != nil || page1Resp.Total != 3 || len(page1Resp.Deliveries) != 2 || !page1Resp.HasMore || page1Resp.Page != 1 || page1Resp.PageSize != 2 {
		t.Fatalf("unexpected page 1 response: %s", page1Rec.Body.String())
	}

	// Invalid timestamps return 400
	if rec := doReq(http.MethodGet, "/api/alerts/deliveries?from=not-a-date", nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid from, got %d", rec.Code)
	}

	// 4. Retry delivery: disabled -> 409, enabled -> 200, deleted -> 404
	if rec := doReq(http.MethodPut, "/api/alerts/channels/"+chID, map[string]any{
		"name":    "Ops Webhook",
		"type":    "webhook",
		"enabled": false,
		"config":  map[string]any{"url": targetSrv.URL},
	}); rec.Code != http.StatusOK {
		t.Fatalf("disable channel failed: %d", rec.Code)
	}
	if rec := doReq(http.MethodPost, "/api/alerts/deliveries/"+strconv.FormatUint(failedID, 10)+"/retry", nil); rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 for disabled channel retry, got %d: %s", rec.Code, rec.Body.String())
	}

	// Re-enable and recover target -> 200 OK
	if rec := doReq(http.MethodPut, "/api/alerts/channels/"+chID, map[string]any{
		"name":    "Ops Webhook",
		"type":    "webhook",
		"enabled": true,
		"config":  map[string]any{"url": targetSrv.URL},
	}); rec.Code != http.StatusOK {
		t.Fatalf("enable channel failed: %d", rec.Code)
	}
	shouldFail.Store(false)
	retryRec := doReq(http.MethodPost, "/api/alerts/deliveries/"+strconv.FormatUint(failedID, 10)+"/retry", nil)
	if retryRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on retry, got %d: %s", retryRec.Code, retryRec.Body.String())
	}
	var retryResp struct {
		OK       bool                  `json:"ok"`
		Delivery service.AlertDelivery `json:"delivery"`
	}
	if err := json.Unmarshal(retryRec.Body.Bytes(), &retryResp); err != nil || !retryResp.OK || retryResp.Delivery.Status != "sent" {
		t.Fatalf("unexpected retry response: %s", retryRec.Body.String())
	}

	// Delete channel -> retry returns 404
	if rec := doReq(http.MethodDelete, "/api/alerts/channels/"+chID, nil); rec.Code != http.StatusOK {
		t.Fatalf("delete channel failed: %d", rec.Code)
	}
	if rec := doReq(http.MethodPost, "/api/alerts/deliveries/"+strconv.FormatUint(failedID, 10)+"/retry", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on retry after channel delete, got %d: %s", rec.Code, rec.Body.String())
	}

	// Verify audit route classification for new routes
	for _, tc := range []struct {
		method     string
		path       string
		wantAction string
		wantKind   string
		wantID     string
	}{
		{http.MethodPost, "/api/alerts/channels/test", "alert_channel.test_draft", "alert_channel", "draft"},
		{http.MethodPost, "/panel-api/alerts/deliveries/42/retry", "alert_delivery.retry", "alert_delivery", "42"},
		{http.MethodPut, "/api/alerts/mute", "alert_mute.update", "alert_mute", "global"},
		{http.MethodDelete, "/panel-api/alerts/mute", "alert_mute.clear", "alert_mute", "global"},
		{http.MethodPost, "/panel-api/telegram/bots", "telegram.bot.create", "telegram_bot", ""},
		{http.MethodPost, "/panel-api/telegram/bots/verify", "telegram.bot.verify", "telegram_bot", "draft"},
		{http.MethodPost, "/panel-api/telegram/bots/tgbot_1/sync-commands", "telegram.bot.sync_commands", "telegram_bot", "tgbot_1"},
		{http.MethodPost, "/panel-api/telegram/bots/tgbot_1/pairing-codes/ABCD1234/approve", "telegram.pairing.approve", "telegram_bot", "tgbot_1"},
	} {
		action, kind, id, ok := classifyCRUDAuditRoute(tc.method, tc.path)
		if !ok || action != tc.wantAction || kind != tc.wantKind || id != tc.wantID {
			t.Fatalf("classifyCRUDAuditRoute(%s, %s) = (%q, %q, %q, %v), want (%q, %q, %q, true)",
				tc.method, tc.path, action, kind, id, ok, tc.wantAction, tc.wantKind, tc.wantID)
		}
	}
	if _, _, _, ok := classifyCRUDAuditRoute(http.MethodPost, "/panel-api/telegram/webhook/tgbot_1"); ok {
		t.Fatalf("expected webhook ingress skipped by CRUD audit middleware")
	}
}

func TestAlertRuleScopeAuthorizationForRestrictedCaller(t *testing.T) {
	f := newServiceReferenceFixture(t)
	now := time.Now().UTC()

	// Seed a channel directly in store
	if err := f.store.SaveAlertChannel(f.ctx, storage.AlertChannelRow{
		ID: "alch_scope", Name: "Scope Hook", Type: service.AlertChannelTypeWebhook, Enabled: true,
		ConfigJSON: `{"url":"https://alerts.example.com/hook"}`, EventsJSON: `[]`, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	doJSON := func(method, path string, body any, admin bool) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req := httptest.NewRequest(method, path, &buf)
		req.Header.Set("Content-Type", "application/json")
		if admin {
			req.Header.Set("X-Panel-Token", serviceReferenceAdminToken)
		} else {
			req.Header.Set("X-Panel-Session", f.session)
		}
		rec := httptest.NewRecorder()
		f.handler.ServeHTTP(rec, req)
		return rec
	}

	// Restricted caller CANNOT create global (mode=all) rule -> 403
	if rec := doJSON(http.MethodPost, "/panel-api/alerts/rules", map[string]any{
		"name": "Global CPU", "trigger_type": "node.cpu_high",
		"scope": map[string]any{"mode": "all"}, "channel_ids": []string{"alch_scope"},
	}, false); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for restricted global rule, got %d: %s", rec.Code, rec.Body.String())
	}

	// Restricted caller CANNOT create rule targeting hidden-edge -> 403
	if rec := doJSON(http.MethodPost, "/panel-api/alerts/rules", map[string]any{
		"name": "Hidden Edge CPU", "trigger_type": "node.cpu_high",
		"scope": map[string]any{"mode": "nodes", "node_ids": []string{"hidden-edge"}}, "channel_ids": []string{"alch_scope"},
	}, false); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for restricted hidden-edge rule, got %d: %s", rec.Code, rec.Body.String())
	}

	// Restricted caller CAN create rule targeting visible-edge -> 201
	visRec := doJSON(http.MethodPost, "/panel-api/alerts/rules", map[string]any{
		"name": "Visible Edge CPU", "trigger_type": "node.cpu_high",
		"scope": map[string]any{"mode": "nodes", "node_ids": []string{"visible-edge"}}, "channel_ids": []string{"alch_scope"},
	}, false)
	if visRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 for restricted visible-edge rule, got %d: %s", visRec.Code, visRec.Body.String())
	}

	// Restricted caller CANNOT create rule targeting hidden service 2 -> 403
	if rec := doJSON(http.MethodPost, "/panel-api/alerts/rules", map[string]any{
		"name": "Hidden Service Alert", "trigger_type": "service.backend_unhealthy",
		"scope": map[string]any{"mode": "services", "service_ids": []int{2}}, "channel_ids": []string{"alch_scope"},
	}, false); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for restricted hidden service rule, got %d: %s", rec.Code, rec.Body.String())
	}

	// Restricted caller CAN create rule targeting visible service 1 -> 201
	visSvcRec := doJSON(http.MethodPost, "/panel-api/alerts/rules", map[string]any{
		"name": "Visible Service Alert", "trigger_type": "service.backend_unhealthy",
		"scope": map[string]any{"mode": "services", "service_ids": []int{1}}, "channel_ids": []string{"alch_scope"},
	}, false)
	if visSvcRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 for restricted visible service rule, got %d: %s", visSvcRec.Code, visSvcRec.Body.String())
	}

	// Restricted caller CANNOT create pki.alert or tags-scoped rule -> 403
	if rec := doJSON(http.MethodPost, "/panel-api/alerts/rules", map[string]any{
		"name": "PKI Alert", "trigger_type": "pki.alert",
		"scope": map[string]any{"mode": "nodes", "node_ids": []string{"visible-edge"}}, "channel_ids": []string{"alch_scope"},
	}, false); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for restricted pki.alert rule, got %d: %s", rec.Code, rec.Body.String())
	}
	if rec := doJSON(http.MethodPost, "/panel-api/alerts/rules", map[string]any{
		"name": "Tag Scope Alert", "trigger_type": "node.cpu_high",
		"scope": map[string]any{"mode": "tags", "tags": []string{"prod"}}, "channel_ids": []string{"alch_scope"},
	}, false); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for restricted tags-scoped rule, got %d: %s", rec.Code, rec.Body.String())
	}

	// Admin creates a hidden-edge rule -> restricted caller cannot see it in list or get/update/delete it
	hidRec := doJSON(http.MethodPost, "/panel-api/alerts/rules", map[string]any{
		"name": "Admin Hidden Rule", "trigger_type": "node.cpu_high",
		"scope": map[string]any{"mode": "nodes", "node_ids": []string{"hidden-edge"}}, "channel_ids": []string{"alch_scope"},
	}, true)
	if hidRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 for admin hidden rule, got %d: %s", hidRec.Code, hidRec.Body.String())
	}
	var hidResp struct {
		Rule service.AlertRule `json:"rule"`
	}
	_ = json.Unmarshal(hidRec.Body.Bytes(), &hidResp)
	hiddenRuleID := hidResp.Rule.ID

	listRec := doJSON(http.MethodGet, "/panel-api/alerts/rules", nil, false)
	if listRec.Code != http.StatusOK || strings.Contains(listRec.Body.String(), "Admin Hidden Rule") || !strings.Contains(listRec.Body.String(), "Visible Edge CPU") {
		t.Fatalf("restricted list rules leaked or missed rules: %d %s", listRec.Code, listRec.Body.String())
	}
	if rec := doJSON(http.MethodGet, "/panel-api/alerts/rules/"+hiddenRuleID, nil, false); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on restricted get hidden rule, got %d", rec.Code)
	}
	if rec := doJSON(http.MethodDelete, "/panel-api/alerts/rules/"+hiddenRuleID, nil, false); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on restricted delete hidden rule, got %d", rec.Code)
	}
	if rec := doJSON(http.MethodPost, "/panel-api/alerts/rules/"+hiddenRuleID+"/test", nil, false); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on restricted test hidden rule, got %d", rec.Code)
	}

	// --- Finding 1 & Finding 2: Delivery filtering, channel last_delivery redaction, and retry 403 ---
	// Read actual persisted ConfigVersion generations for visible service 1 and hidden service 2
	svcs, err := f.store.ListServices(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	var genVis, genHid string
	for _, svc := range svcs {
		gen, _, _ := strings.Cut(svc.ConfigVersion, ".")
		if svc.ID == 1 {
			genVis = gen
		} else if svc.ID == 2 {
			genHid = gen
		}
	}
	if genVis == "" || genHid == "" {
		t.Fatalf("expected non-empty service generations, got genVis=%q genHid=%q", genVis, genHid)
	}

	// Seed deliveries for:
	// 1) Visible service 1 rule health alert with cooldown > 0 (rule:<id>:service.backend_unhealthy:<genVis>:1)
	visCooldownRow, err := f.store.RecordAlertDelivery(f.ctx, storage.AlertDeliveryRow{
		ChannelID: "alch_scope", ChannelName: "Scope Hook", ChannelType: service.AlertChannelTypeWebhook,
		RuleID: "alrl_vis_cd", RuleName: "Visible Service Rule",
		EventType: service.AlertEventBackendUnhealthy, TargetID: "1",
		DedupKey: "rule:alrl_vis_cd:service.backend_unhealthy:" + genVis + ":1",
		Severity: "critical", Title: "Visible backend down", Summary: "service 1 down",
		Status: "sent", Attempts: 1, CreatedAt: now.Add(time.Second),
	})
	if err != nil {
		t.Fatal(err)
	}
	// 2) Hidden service 2 rule health alert
	hidHealthRow, err := f.store.RecordAlertDelivery(f.ctx, storage.AlertDeliveryRow{
		ChannelID: "alch_scope", ChannelName: "Scope Hook", ChannelType: service.AlertChannelTypeWebhook,
		RuleID: hiddenRuleID, RuleName: "Admin Hidden Rule",
		EventType: service.AlertEventBackendUnhealthy, TargetID: "2",
		DedupKey: "rule:" + hiddenRuleID + ":service.backend_unhealthy:" + genHid + ":2",
		Severity: "critical", Title: "Hidden backend down", Summary: "service 2 down",
		Status: "sent", Attempts: 1, CreatedAt: now.Add(2 * time.Second),
	})
	if err != nil {
		t.Fatal(err)
	}
	// 3) PKI alert delivery (must require SystemAdmin)
	pkiRow, err := f.store.RecordAlertDelivery(f.ctx, storage.AlertDeliveryRow{
		ChannelID: "alch_scope", ChannelName: "Scope Hook", ChannelType: service.AlertChannelTypeWebhook,
		EventType: service.AlertEventPKIAlert, TargetID: "ca-root",
		DedupKey: "pki.alert:ca-root",
		Severity: "critical", Title: "Internal PKI secret alert", Summary: "CA expiring",
		Status: "sent", Attempts: 1, CreatedAt: now.Add(3 * time.Second),
	})
	if err != nil {
		t.Fatal(err)
	}
	// 4) Deleted rule test delivery (RuleID missing in DB -> must be hidden from restricted non-admin)
	deletedRuleTestRow, err := f.store.RecordAlertDelivery(f.ctx, storage.AlertDeliveryRow{
		ChannelID: "alch_scope", ChannelName: "Scope Hook", ChannelType: service.AlertChannelTypeWebhook,
		RuleID: "alrl_deleted_secret", RuleName: "Deleted Secret Rule",
		EventType: service.AlertEventTest, TargetID: "alrl_deleted_secret",
		DedupKey: "alert.test:rule:alrl_deleted_secret:1",
		Severity: "warning", Title: "[测试] Deleted Secret Rule", Summary: "secret test",
		Status: "sent", Attempts: 1, CreatedAt: now.Add(4 * time.Second),
	})
	if err != nil {
		t.Fatal(err)
	}
	// 5) Hidden rule test delivery (newest delivery on alch_scope -> must redact channel last_delivery!)
	hiddenRuleTestRow, err := f.store.RecordAlertDelivery(f.ctx, storage.AlertDeliveryRow{
		ChannelID: "alch_scope", ChannelName: "Scope Hook", ChannelType: service.AlertChannelTypeWebhook,
		RuleID: hiddenRuleID, RuleName: "Admin Hidden Rule",
		EventType: service.AlertEventTest, TargetID: hiddenRuleID,
		DedupKey: "alert.test:rule:" + hiddenRuleID + ":2",
		Severity: "warning", Title: "[测试] Admin Hidden Rule", Summary: "hidden rule test",
		Status: "sent", Attempts: 1, CreatedAt: now.Add(5 * time.Second),
	})
	if err != nil {
		t.Fatal(err)
	}

	// Restricted caller: ?service_id=1 sees visible service rule delivery (with AffectedServices populated)
	svc1Rec := doJSON(http.MethodGet, "/panel-api/alerts/deliveries?service_id=1", nil, false)
	if svc1Rec.Code != http.StatusOK || !strings.Contains(svc1Rec.Body.String(), "Visible backend down") {
		t.Fatalf("expected restricted caller to see service 1 rule delivery via ?service_id=1, got %d: %s", svc1Rec.Code, svc1Rec.Body.String())
	}
	// Restricted caller: unfiltered deliveries must ONLY contain visible service 1 delivery (no hidden health, no pki, no deleted/hidden rule test)
	allDelsRec := doJSON(http.MethodGet, "/panel-api/alerts/deliveries", nil, false)
	if allDelsRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on restricted deliveries, got %d: %s", allDelsRec.Code, allDelsRec.Body.String())
	}
	body := allDelsRec.Body.String()
	if !strings.Contains(body, "Visible backend down") ||
		strings.Contains(body, "Hidden backend down") ||
		strings.Contains(body, "Internal PKI secret alert") ||
		strings.Contains(body, "Deleted Secret Rule") ||
		strings.Contains(body, "Admin Hidden Rule") {
		t.Fatalf("restricted deliveries leaked unauthorized alert records: %s", body)
	}

	// Restricted caller: channel list/get must REDACT last_delivery when it's a hidden rule test delivery or pki.alert
	chListRec := doJSON(http.MethodGet, "/panel-api/alerts/channels", nil, false)
	if chListRec.Code != http.StatusOK || strings.Contains(chListRec.Body.String(), "last_delivery") || strings.Contains(chListRec.Body.String(), "Admin Hidden Rule") {
		t.Fatalf("restricted channel list leaked hidden rule test last_delivery: %d %s", chListRec.Code, chListRec.Body.String())
	}

	// Disable alch_scope so authorized retry reaches RetryDelivery (409) without outbound HTTP,
	// while unauthorized retries are blocked earlier with 403 Forbidden.
	if err := f.store.SaveAlertChannel(f.ctx, storage.AlertChannelRow{
		ID: "alch_scope", Name: "Scope Hook", Type: service.AlertChannelTypeWebhook, Enabled: false,
		ConfigJSON: `{"url":"https://alerts.example.com/hook"}`, EventsJSON: `[]`, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if retryVis := doJSON(http.MethodPost, "/panel-api/alerts/deliveries/"+strconv.FormatUint(visCooldownRow.ID, 10)+"/retry", nil, false); retryVis.Code != http.StatusConflict {
		t.Fatalf("expected 409 (authorized, channel disabled) on restricted retry for visible service rule delivery, got %d: %s", retryVis.Code, retryVis.Body.String())
	}

	// Restricted caller: retry on hidden health, pki, deleted-rule test, and hidden-rule test MUST all return 403
	for name, rowID := range map[string]uint64{
		"hidden-health":     hidHealthRow.ID,
		"pki":               pkiRow.ID,
		"deleted-rule-test": deletedRuleTestRow.ID,
		"hidden-rule-test":  hiddenRuleTestRow.ID,
	} {
		retryRec := doJSON(http.MethodPost, "/panel-api/alerts/deliveries/"+strconv.FormatUint(rowID, 10)+"/retry", nil, false)
		if retryRec.Code != http.StatusForbidden {
			t.Fatalf("expected 403 on restricted retry for %s (id=%d), got %d: %s", name, rowID, retryRec.Code, retryRec.Body.String())
		}
	}

	// Admin still sees all deliveries and channel last_delivery
	adminChRec := doJSON(http.MethodGet, "/panel-api/alerts/channels", nil, true)
	if adminChRec.Code != http.StatusOK || !strings.Contains(adminChRec.Body.String(), "Admin Hidden Rule") {
		t.Fatalf("expected admin to see channel last_delivery, got %d: %s", adminChRec.Code, adminChRec.Body.String())
	}
}
