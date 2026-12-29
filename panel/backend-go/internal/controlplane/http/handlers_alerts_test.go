package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	m "github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/mcpserver"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/secrets"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func TestAlertHandlersCRUDTestDeliveryAndRedaction(t *testing.T) {
	t.Parallel()
	store, err := newHTTPTestSQLiteStore(t, t.TempDir())
	if err != nil {
		t.Fatalf("NewSQLiteStore failed: %v", err)
	}
	defer func() { _ = store.Close() }()

	key := bytes.Repeat([]byte{0x42}, 32)
	vault, err := secrets.NewVault(store, secrets.Keyring{
		CurrentKeyID: "k1",
		Keys:         map[string][]byte{"k1": key},
	})
	if err != nil {
		t.Fatalf("NewVault failed: %v", err)
	}

	webhookHit := false
	targetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		webhookHit = true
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
	})
	if err != nil {
		t.Fatalf("NewRouter failed: %v", err)
	}
	if closer, ok := handler.(interface{ Close() error }); ok {
		defer func() { _ = closer.Close() }()
	}

	doReq := func(method, path string, body any, authed bool) *httptest.ResponseRecorder {
		var reader *bytes.Reader
		if body != nil {
			encoded, _ := json.Marshal(body)
			reader = bytes.NewReader(encoded)
		} else {
			reader = bytes.NewReader(nil)
		}
		req := httptest.NewRequest(method, path, reader)
		req.Header.Set("Content-Type", "application/json")
		if authed {
			req.Header.Set("X-Panel-Token", cfg.PanelToken)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	// Unauthenticated request is rejected
	if rec := doReq(http.MethodGet, "/api/alerts/channels", nil, false); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", rec.Code)
	}

	// Create channel with Vault secret
	createRec := doReq(http.MethodPost, "/api/alerts/channels", map[string]any{
		"name":   "Primary Hook",
		"type":   "webhook",
		"events": []string{"node.offline", "cert.renewal_failed"},
		"config": map[string]any{"url": targetSrv.URL},
		"secrets": map[string]string{
			"secret": "super-secret-hmac",
		},
	}, true)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 on create, got %d: %s", createRec.Code, createRec.Body.String())
	}
	if strings.Contains(createRec.Body.String(), "super-secret-hmac") {
		t.Fatalf("create response leaked secret: %s", createRec.Body.String())
	}
	var createResp struct {
		OK      bool                 `json:"ok"`
		Channel service.AlertChannel `json:"channel"`
	}
	if err := json.Unmarshal(createRec.Body.Bytes(), &createResp); err != nil || !createResp.OK || createResp.Channel.ID == "" {
		t.Fatalf("unexpected create response: %s", createRec.Body.String())
	}
	chID := createResp.Channel.ID

	// List channels redacts secret
	listRec := doReq(http.MethodGet, "/api/alerts/channels", nil, true)
	if listRec.Code != http.StatusOK || strings.Contains(listRec.Body.String(), "super-secret-hmac") {
		t.Fatalf("unexpected list response: code=%d body=%s", listRec.Code, listRec.Body.String())
	}

	// Test delivery endpoint
	testRec := doReq(http.MethodPost, "/api/alerts/channels/"+chID+"/test", nil, true)
	if testRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on test send, got %d: %s", testRec.Code, testRec.Body.String())
	}
	if !webhookHit {
		t.Fatalf("expected webhook target to receive test request")
	}

	// List deliveries shows the test delivery
	delRec := doReq(http.MethodGet, "/api/alerts/deliveries?channel_id="+chID+"&limit=10", nil, true)
	if delRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on deliveries, got %d: %s", delRec.Code, delRec.Body.String())
	}
	var delResp struct {
		OK         bool                    `json:"ok"`
		Deliveries []service.AlertDelivery `json:"deliveries"`
	}
	if err := json.Unmarshal(delRec.Body.Bytes(), &delResp); err != nil || len(delResp.Deliveries) != 1 || delResp.Deliveries[0].Status != "sent" {
		t.Fatalf("unexpected deliveries response: %s", delRec.Body.String())
	}

	// Delete channel
	if delChRec := doReq(http.MethodDelete, "/api/alerts/channels/"+chID, nil, true); delChRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on delete, got %d: %s", delChRec.Code, delChRec.Body.String())
	}

	// Subsequent get returns 404
	if getRec := doReq(http.MethodGet, "/api/alerts/channels/"+chID, nil, true); getRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 after delete, got %d", getRec.Code)
	}
}

func TestAlertHandlersClearDeliveriesAndAuditClassification(t *testing.T) {
	t.Parallel()
	store, err := newHTTPTestSQLiteStore(t, t.TempDir())
	if err != nil {
		t.Fatalf("NewSQLiteStore failed: %v", err)
	}
	defer func() { _ = store.Close() }()

	key := bytes.Repeat([]byte{0x42}, 32)
	vault, err := secrets.NewVault(store, secrets.Keyring{
		CurrentKeyID: "k1",
		Keys:         map[string][]byte{"k1": key},
	})
	if err != nil {
		t.Fatalf("NewVault failed: %v", err)
	}

	targetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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

	doReq := func(method, path string, body any, authed bool) *httptest.ResponseRecorder {
		var reader *bytes.Reader
		if body != nil {
			encoded, _ := json.Marshal(body)
			reader = bytes.NewReader(encoded)
		} else {
			reader = bytes.NewReader(nil)
		}
		req := httptest.NewRequest(method, path, reader)
		req.Header.Set("Content-Type", "application/json")
		if authed {
			req.Header.Set("X-Panel-Token", cfg.PanelToken)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	// Unauthenticated DELETE is rejected
	if rec := doReq(http.MethodDelete, "/api/alerts/deliveries", nil, false); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on unauthenticated DELETE /api/alerts/deliveries, got %d", rec.Code)
	}
	if rec := doReq(http.MethodDelete, "/panel-api/alerts/deliveries", nil, false); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on unauthenticated DELETE /panel-api/alerts/deliveries, got %d", rec.Code)
	}

	// Unsupported method returns 404
	if rec := doReq(http.MethodPost, "/api/alerts/deliveries", nil, true); rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on POST /api/alerts/deliveries, got %d", rec.Code)
	}

	// Create channel and generate 2 deliveries
	createRec := doReq(http.MethodPost, "/api/alerts/channels", map[string]any{
		"name":   "Clearable Hook",
		"type":   "webhook",
		"events": []string{"node.offline"},
		"config": map[string]any{"url": targetSrv.URL},
	}, true)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 on create, got %d: %s", createRec.Code, createRec.Body.String())
	}
	var createResp struct {
		Channel service.AlertChannel `json:"channel"`
	}
	if err := json.Unmarshal(createRec.Body.Bytes(), &createResp); err != nil || createResp.Channel.ID == "" {
		t.Fatalf("unexpected create response: %s", createRec.Body.String())
	}
	chID := createResp.Channel.ID

	for i := 0; i < 2; i++ {
		if rec := doReq(http.MethodPost, "/api/alerts/channels/"+chID+"/test", nil, true); rec.Code != http.StatusOK {
			t.Fatalf("test delivery %d failed: %d %s", i, rec.Code, rec.Body.String())
		}
	}

	// Clear via /api/alerts/deliveries
	clearAPIRec := doReq(http.MethodDelete, "/api/alerts/deliveries", nil, true)
	if clearAPIRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on DELETE /api/alerts/deliveries, got %d: %s", clearAPIRec.Code, clearAPIRec.Body.String())
	}
	var clearResp struct {
		OK      bool  `json:"ok"`
		Deleted int64 `json:"deleted"`
	}
	if err := json.Unmarshal(clearAPIRec.Body.Bytes(), &clearResp); err != nil || !clearResp.OK || clearResp.Deleted != 2 {
		t.Fatalf("unexpected clear /api response: %s", clearAPIRec.Body.String())
	}

	// Deliveries are empty while channel remains intact
	listRec := doReq(http.MethodGet, "/api/alerts/deliveries", nil, true)
	var listResp struct {
		OK         bool                    `json:"ok"`
		Deliveries []service.AlertDelivery `json:"deliveries"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &listResp); err != nil || !listResp.OK || len(listResp.Deliveries) != 0 {
		t.Fatalf("expected empty deliveries after clear, got: %s", listRec.Body.String())
	}
	if chRec := doReq(http.MethodGet, "/api/alerts/channels/"+chID, nil, true); chRec.Code != http.StatusOK {
		t.Fatalf("expected channel preserved after clear, got %d", chRec.Code)
	}

	// Generate 1 more delivery and clear via /panel-api/alerts/deliveries
	if rec := doReq(http.MethodPost, "/panel-api/alerts/channels/"+chID+"/test", nil, true); rec.Code != http.StatusOK {
		t.Fatalf("panel-api test delivery failed: %d %s", rec.Code, rec.Body.String())
	}
	clearPanelRec := doReq(http.MethodDelete, "/panel-api/alerts/deliveries", nil, true)
	if clearPanelRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on DELETE /panel-api/alerts/deliveries, got %d: %s", clearPanelRec.Code, clearPanelRec.Body.String())
	}
	clearResp = struct {
		OK      bool  `json:"ok"`
		Deleted int64 `json:"deleted"`
	}{}
	if err := json.Unmarshal(clearPanelRec.Body.Bytes(), &clearResp); err != nil || !clearResp.OK || clearResp.Deleted != 1 {
		t.Fatalf("unexpected clear /panel-api response: %s", clearPanelRec.Body.String())
	}

	// Verify audit events recorded for both clear operations
	auditPage, err := store.QueryAuditEvents(t.Context(), storage.AuditEventFilter{
		Action: "alert_delivery.clear",
		Limit:  10,
	})
	if err != nil {
		t.Fatalf("QueryAuditEvents failed: %v", err)
	}
	if len(auditPage.Events) != 2 {
		t.Fatalf("expected 2 alert_delivery.clear audit events, got %d: %+v", len(auditPage.Events), auditPage.Events)
	}
	for _, ev := range auditPage.Events {
		if ev.TargetKind != "alert_delivery" || ev.TargetID != "all" || ev.Result != "succeeded" {
			t.Fatalf("unexpected alert_delivery.clear audit event: %+v", ev)
		}
	}

	// Verify route classification directly
	for _, path := range []string{"/api/alerts/deliveries", "/panel-api/alerts/deliveries"} {
		action, targetKind, targetID, ok := classifyCRUDAuditRoute(http.MethodDelete, path)
		if !ok || action != "alert_delivery.clear" || targetKind != "alert_delivery" || targetID != "all" {
			t.Fatalf("classifyCRUDAuditRoute(DELETE, %s) = (%q, %q, %q, %v)", path, action, targetKind, targetID, ok)
		}
	}
}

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

func TestAlertDeliveryRetryDeniesNonAdminForMCPClientEvents(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store, err := newHTTPTestSQLiteStore(t, t.TempDir())
	if err != nil {
		t.Fatalf("newHTTPTestSQLiteStore failed: %v", err)
	}
	defer func() { _ = store.Close() }()

	key := bytes.Repeat([]byte{0x63}, 32)
	vault, err := secrets.NewVault(store, secrets.Keyring{
		CurrentKeyID: "k1",
		Keys:         map[string][]byte{"k1": key},
	})
	if err != nil {
		t.Fatalf("NewVault failed: %v", err)
	}

	accessMgr := authz.NewManager(store, authz.Options{})
	if err := accessMgr.EnsureDefaults(ctx); err != nil {
		t.Fatalf("EnsureDefaults failed: %v", err)
	}
	opUser, err := accessMgr.CreateUser(ctx, "ops_non_admin", "Ops Non Admin", "VeryStrongPass123!", []string{authz.RoleOperator})
	if err != nil {
		t.Fatalf("CreateUser failed: %v", err)
	}
	opLogin, err := accessMgr.Login(ctx, opUser.Username, "VeryStrongPass123!")
	if err != nil {
		t.Fatalf("Login operator failed: %v", err)
	}

	var hitCount atomic.Int32
	targetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hitCount.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer targetSrv.Close()

	alertSvc := service.NewAlertService(store, vault, service.AlertServiceOptions{
		AllowPrivateTargets: true,
	})
	defer func() { _ = alertSvc.Close() }()

	ch, err := alertSvc.CreateChannel(ctx, service.AlertChannelInput{
		Name:   "MCP Admin Channel",
		Type:   service.AlertChannelTypeWebhook,
		Events: []string{service.AlertEventMCPClientRevoked, service.AlertEventMCPClientRotated},
		Config: map[string]any{"url": targetSrv.URL},
	})
	if err != nil {
		t.Fatalf("CreateChannel failed: %v", err)
	}

	for _, ev := range []struct {
		eventType string
		title     string
	}{
		{service.AlertEventMCPClientRevoked, "MCP client revoked secret summary"},
		{service.AlertEventMCPClientRotated, "MCP client rotated secret summary"},
	} {
		if _, err := store.RecordAlertDelivery(ctx, storage.AlertDeliveryRow{
			ChannelID: ch.ID,
			EventType: ev.eventType,
			Severity:  "warning",
			TargetID:  "mcp_client_1",
			Title:     ev.title,
			Summary:   ev.title,
			Status:    "failed",
			CreatedAt: time.Now().UTC(),
		}); err != nil {
			t.Fatalf("RecordAlertDelivery(%s) failed: %v", ev.eventType, err)
		}
	}
	page, err := alertSvc.QueryDeliveries(ctx, service.AlertDeliveryQuery{Unbounded: true})
	if err != nil || len(page.Deliveries) != 2 {
		t.Fatalf("QueryDeliveries failed: len=%d err=%v", len(page.Deliveries), err)
	}

	cfg := config.Default()
	cfg.DataDir = newWritableTestDataDir(t)
	cfg.PanelToken = "panel-admin-token"
	handler, err := NewRouter(Dependencies{
		Config:        cfg,
		AlertService:  alertSvc,
		AccessManager: accessMgr,
		AuditStore:    store,
		SecretVault:   vault,
	})
	if err != nil {
		t.Fatalf("NewRouter failed: %v", err)
	}
	if closer, ok := handler.(interface{ Close() error }); ok {
		defer func() { _ = closer.Close() }()
	}

	for _, del := range page.Deliveries {
		path := "/panel-api/alerts/deliveries/" + strconv.FormatUint(del.ID, 10) + "/retry"

		// Non-system.admin operator with resource.write must get 403 Forbidden and must NOT trigger delivery.
		reqOp := httptest.NewRequest(http.MethodPost, path, nil)
		reqOp.Header.Set("Authorization", "Bearer "+opLogin.Token)
		recOp := httptest.NewRecorder()
		handler.ServeHTTP(recOp, reqOp)
		if recOp.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for non-admin retry of %s, got %d: %s", del.EventType, recOp.Code, recOp.Body.String())
		}
		if strings.Contains(recOp.Body.String(), "secret summary") {
			t.Fatalf("403 response leaked hidden delivery title: %s", recOp.Body.String())
		}
	}
	if hitCount.Load() != 0 {
		t.Fatalf("expected 0 outbound webhook hits from forbidden retries, got %d", hitCount.Load())
	}

	// Admin (bootstrap token with system.admin) can retry successfully.
	adminPath := "/panel-api/alerts/deliveries/" + strconv.FormatUint(page.Deliveries[0].ID, 10) + "/retry"
	reqAdmin := httptest.NewRequest(http.MethodPost, adminPath, nil)
	reqAdmin.Header.Set("X-Panel-Token", cfg.PanelToken)
	recAdmin := httptest.NewRecorder()
	handler.ServeHTTP(recAdmin, reqAdmin)
	if recAdmin.Code != http.StatusOK {
		t.Fatalf("expected 200 for admin retry of %s, got %d: %s", page.Deliveries[0].EventType, recAdmin.Code, recAdmin.Body.String())
	}
	if hitCount.Load() != 1 {
		t.Fatalf("expected 1 outbound webhook hit from admin retry, got %d", hitCount.Load())
	}
}

func TestAlertCertificateHistoryAfterIssuerReassignment(t *testing.T) {
	f := newServiceReferenceFixture(t)
	// Certificate 3 is now assigned only to visible-edge. A previous
	// HTTP-01 attempt on hidden-edge must not follow that reassignment.
	const history = "/panel-api/alerts/deliveries"
	const channels = "/panel-api/alerts/channels"
	now := time.Now().UTC()
	for i, tc := range []struct {
		title, summary string
		visible        bool
	}{
		{"private issuer", "节点 hidden-edge 上的公网 HTTP-01 证书 *.example.com (#3) 签发/续签失败：timeout", false},
		{"private legacy", "签发节点 Old name · 公网 HTTP-01 证书 *.example.com (#3) 签发/续签失败：timeout", false},
		{"public issuer", "节点 visible-edge 上的公网 HTTP-01 证书 *.example.com (#3) 签发/续签失败：timeout", true},
		{"public control plane", "证书 *.example.com (#3) 续签失败：timeout", true},
	} {
		ch := "issuer-" + strconv.Itoa(i)
		if err := f.store.SaveAlertChannel(f.ctx, storage.AlertChannelRow{
			ID: ch, Name: ch, Type: service.AlertChannelTypeWebhook, CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			t.Fatal(err)
		}
		row, err := f.store.RecordAlertDelivery(f.ctx, storage.AlertDeliveryRow{
			ChannelID: ch, EventType: service.AlertEventCertRenewalFailed, TargetID: "3", Title: tc.title,
			Summary: tc.summary, Status: "failed", CreatedAt: now.Add(-time.Duration(i) * time.Second),
		})
		if err != nil {
			t.Fatal(err)
		}
		rec := f.do(t, http.MethodGet, channels+"/"+ch, "")
		if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"last_delivery"`) != tc.visible {
			t.Fatalf("channel %s returned %d: %s", ch, rec.Code, rec.Body.String())
		}
		// Disabled channels distinguish a permitted retry from one denied
		// before reaching the sender, without contacting any destination.
		path := history + "/" + strconv.FormatUint(row.ID, 10) + "/retry"
		want := http.StatusForbidden
		if tc.visible {
			want = http.StatusConflict
		}
		if retry := f.do(t, http.MethodPost, path, ""); retry.Code != want {
			t.Fatalf("retry %s returned %d: %s", ch, retry.Code, retry.Body.String())
		}
		if retry := f.do(t, http.MethodPost, path, serviceReferenceAdminToken); retry.Code != http.StatusConflict {
			t.Fatalf("admin retry returned %d: %s", retry.Code, retry.Body.String())
		}
	}
	for _, path := range []string{history, channels} {
		rec := f.do(t, http.MethodGet, path, "")
		if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "private") || strings.Count(rec.Body.String(), "public ") != 2 {
			t.Fatalf("restricted %s returned %d: %s", path, rec.Code, rec.Body.String())
		}
		admin := f.do(t, http.MethodGet, path, serviceReferenceAdminToken)
		if admin.Code != http.StatusOK || strings.Count(admin.Body.String(), "private") != 2 {
			t.Fatalf("admin %s returned %d: %s", path, admin.Code, admin.Body.String())
		}
	}
	cfg := config.Default()
	agents := service.NewAgentService(cfg, f.store)
	alerts := service.NewAlertService(f.store, nil, service.AlertServiceOptions{Agents: agents})
	defer alerts.Close()
	backend := mcpBackend{d: Dependencies{
		AccessManager: authz.NewManager(f.store, authz.Options{}),
		AlertService:  alerts, AgentService: agents, CertificateService: service.NewCertificateService(cfg, f.store),
	}}
	for _, tc := range []struct {
		grant m.Grant
		query string
		total int
	}{
		{m.Grant{ResourceScope: m.ResourceScopeAll}, "", 4},
		{m.Grant{ResourceScope: m.ResourceScopeSelected, AgentIDs: []string{"visible-edge"}}, "", 2},
		{m.Grant{ResourceScope: m.ResourceScopeSelected, AgentIDs: []string{"visible-edge"}}, "private", 0},
	} {
		result, err := backend.alertsList(f.ctx, authz.BootstrapActor(), m.Client{Grant: tc.grant}, m.Call{Page: 1, PageSize: 20, Query: tc.query})
		if err != nil || result.Data["total"] != tc.total {
			t.Fatalf("MCP %+v returned %+v, %v", tc, result.Data, err)
		}
	}
}

func TestAlertTargetVisibilityAcrossDeliveriesAndChannels(t *testing.T) {
	f := newServiceReferenceFixture(t)
	// Certificate 4 belongs to another group. Certificate 5 no longer exists.
	certs, err := f.store.ListManagedCertificates(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	hidden := certs[0]
	hidden.ID, hidden.Domain, hidden.TargetAgentIDs = 4, "private.example.net", `["hidden-edge"]`
	if err := f.store.SaveManagedCertificates(f.ctx, append(certs, hidden)); err != nil {
		t.Fatal(err)
	}
	binding, err := f.store.GetResourceBinding(f.ctx, "agent", "hidden-edge")
	if err != nil {
		t.Fatal(err)
	}
	if err := f.store.BindResource(f.ctx, storage.ResourceBindingRow{
		ID: "cert-4", ResourceKind: "certificate", ResourceID: "4", ResourceGroupID: binding.ResourceGroupID, UpdatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	const channelPath = "/panel-api/alerts/channels"
	const deliveriesPath = "/panel-api/alerts/deliveries"
	const channelConfig = `{"url":"https://alerts.example.com/hook"}`
	assertSafe := func(rec *httptest.ResponseRecorder, want int) {
		t.Helper()
		if rec.Code != want || strings.Contains(rec.Body.String(), "private") || strings.Contains(rec.Body.String(), "hidden-edge") {
			t.Fatalf("unexpected response %d: %s", rec.Code, rec.Body.String())
		}
	}
	for i, tc := range []struct {
		event, target, title string
		visible              bool
	}{
		{service.AlertEventNodeOffline, "hidden-edge", "private node", false},
		{service.AlertEventCertExpiring, "3", "public certificate", true},
		{service.AlertEventTrafficQuotaBlocked, "hidden-edge", "private traffic", false},
		{service.AlertEventCertRenewalFailed, "4", "private certificate", false},
		{service.AlertEventNodeRecovered, "visible-edge", "public node", true},
		{service.AlertEventCertExpiring, "5", "private retired certificate", false},
	} {
		channelID := "ops-" + strconv.Itoa(i)
		if err := f.store.SaveAlertChannel(f.ctx, storage.AlertChannelRow{
			ID: channelID, Name: channelID, Type: service.AlertChannelTypeWebhook, ConfigJSON: channelConfig, EventsJSON: `["node.offline"]`, CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			t.Fatal(err)
		}
		row, err := f.store.RecordAlertDelivery(f.ctx, storage.AlertDeliveryRow{
			ChannelID: channelID, EventType: tc.event, TargetID: tc.target, Title: tc.title, Summary: tc.title, ErrorMessage: tc.title, Status: "failed", CreatedAt: now.Add(-time.Duration(i) * time.Second),
		})
		if err != nil {
			t.Fatal(err)
		}
		path := channelPath + "/" + channelID
		admin := f.do(t, http.MethodGet, path, serviceReferenceAdminToken)
		if admin.Code != http.StatusOK || !strings.Contains(admin.Body.String(), tc.title) {
			t.Fatalf("missing admin summary: %s", admin.Body.String())
		}
		single := f.do(t, http.MethodGet, path, "")
		assertSafe(single, http.StatusOK)
		if strings.Contains(single.Body.String(), `"last_delivery"`) != tc.visible {
			t.Fatalf("wrong summary visibility: %s", single.Body.String())
		}
		if tc.visible {
			continue
		}
		// Channels are disabled. Reaching RetryDelivery would return 409.
		retry := f.do(t, http.MethodPost, deliveriesPath+"/"+strconv.FormatUint(row.ID, 10)+"/retry", "")
		assertSafe(retry, http.StatusForbidden)
		req := httptest.NewRequest(http.MethodPut, path, strings.NewReader(`{"name":"Updated","type":"webhook","events":["node.offline"],"config":`+channelConfig+`}`))
		req.Header.Set("X-Panel-Session", f.session)
		rec := httptest.NewRecorder()
		f.handler.ServeHTTP(rec, req)
		assertSafe(rec, http.StatusOK)
		if strings.Contains(rec.Body.String(), `"last_delivery"`) || !strings.Contains(rec.Body.String(), "Updated") {
			t.Fatal("channel update disclosed a hidden delivery or failed to persist")
		}
	}
	list := f.do(t, http.MethodGet, channelPath, "")
	assertSafe(list, http.StatusOK)
	if strings.Count(list.Body.String(), `"last_delivery"`) != 2 {
		t.Fatalf("incorrect visible channel summaries: %s", list.Body.String())
	}
	for i, want := range []string{"public certificate", "public node"} {
		rec := f.do(t, http.MethodGet, deliveriesPath+"?page_size=1&page="+strconv.Itoa(i+1), "")
		assertSafe(rec, http.StatusOK)
		var page service.AlertDeliveryPage
		if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil || page.Total != 2 || page.HasMore != (i == 0) || len(page.Deliveries) != 1 || page.Deliveries[0].Title != want {
			t.Fatalf("wrong filtered page: %s", rec.Body.String())
		}
	}
}

func TestAlertRuleHandlersCRUDTestAndDeliveryFilter(t *testing.T) {
	t.Parallel()
	store, err := newHTTPTestSQLiteStore(t, t.TempDir())
	if err != nil {
		t.Fatalf("NewSQLiteStore failed: %v", err)
	}
	defer func() { _ = store.Close() }()

	vault, err := secrets.NewVault(store, secrets.Keyring{
		CurrentKeyID: "k1",
		Keys:         map[string][]byte{"k1": bytes.Repeat([]byte{0x44}, 32)},
	})
	if err != nil {
		t.Fatalf("NewVault failed: %v", err)
	}

	var webhookHits atomic.Int64
	targetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		webhookHits.Add(1)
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
	})
	if err != nil {
		t.Fatalf("NewRouter failed: %v", err)
	}
	if closer, ok := handler.(interface{ Close() error }); ok {
		defer func() { _ = closer.Close() }()
	}

	doReq := func(method, path string, body any, authed bool) *httptest.ResponseRecorder {
		var reader *bytes.Reader
		if body != nil {
			encoded, _ := json.Marshal(body)
			reader = bytes.NewReader(encoded)
		} else {
			reader = bytes.NewReader(nil)
		}
		req := httptest.NewRequest(method, path, reader)
		req.Header.Set("Content-Type", "application/json")
		if authed {
			req.Header.Set("X-Panel-Token", cfg.PanelToken)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	// Unauthenticated request returns 401
	if rec := doReq(http.MethodGet, "/panel-api/alerts/rules", nil, false); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", rec.Code)
	}

	// Create channel first
	chRec := doReq(http.MethodPost, "/panel-api/alerts/channels", map[string]any{
		"name":   "Rule Hook",
		"type":   "webhook",
		"config": map[string]any{"url": targetSrv.URL},
	}, true)
	if chRec.Code != http.StatusCreated {
		t.Fatalf("create channel failed: %d %s", chRec.Code, chRec.Body.String())
	}
	var chResp struct {
		Channel service.AlertChannel `json:"channel"`
	}
	_ = json.Unmarshal(chRec.Body.Bytes(), &chResp)
	chID := chResp.Channel.ID

	// Invalid rule returns 400
	badRec := doReq(http.MethodPost, "/panel-api/alerts/rules", map[string]any{
		"name":         "Invalid CPU",
		"trigger_type": "node.cpu_high",
		"condition":    map[string]any{"threshold_percent": 150},
		"channel_ids":  []string{chID},
	}, true)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid threshold, got %d: %s", badRec.Code, badRec.Body.String())
	}

	// Create rule returns 201
	createRec := doReq(http.MethodPost, "/panel-api/alerts/rules", map[string]any{
		"name":             "CPU High Alert",
		"trigger_type":     "node.cpu_high",
		"condition":        map[string]any{"threshold_percent": 85, "duration_seconds": 120},
		"scope":            map[string]any{"mode": "all"},
		"severity":         "critical",
		"channel_ids":      []string{chID},
		"cooldown_seconds": 300,
		"notify_recovery":  true,
	}, true)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 on create rule, got %d: %s", createRec.Code, createRec.Body.String())
	}
	var createResp struct {
		OK   bool              `json:"ok"`
		Rule service.AlertRule `json:"rule"`
	}
	if err := json.Unmarshal(createRec.Body.Bytes(), &createResp); err != nil || !createResp.OK || createResp.Rule.ID == "" {
		t.Fatalf("unexpected create rule response: %s", createRec.Body.String())
	}
	ruleID := createResp.Rule.ID

	// Get and List rule
	if rec := doReq(http.MethodGet, "/panel-api/alerts/rules/"+ruleID, nil, true); rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on get rule, got %d: %s", rec.Code, rec.Body.String())
	}
	if rec := doReq(http.MethodGet, "/panel-api/alerts/rules", nil, true); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), ruleID) {
		t.Fatalf("expected rule in list, got %d: %s", rec.Code, rec.Body.String())
	}

	// Update rule
	updRec := doReq(http.MethodPut, "/panel-api/alerts/rules/"+ruleID, map[string]any{
		"name":         "CPU High Alert v2",
		"trigger_type": "node.cpu_high",
		"condition":    map[string]any{"threshold_percent": 90, "duration_seconds": 60},
		"scope":        map[string]any{"mode": "all"},
		"severity":     "warning",
		"channel_ids":  []string{chID},
	}, true)
	if updRec.Code != http.StatusOK || !strings.Contains(updRec.Body.String(), "CPU High Alert v2") {
		t.Fatalf("expected 200 on update rule, got %d: %s", updRec.Code, updRec.Body.String())
	}

	// Test rule endpoint
	testRec := doReq(http.MethodPost, "/panel-api/alerts/rules/"+ruleID+"/test", nil, true)
	if testRec.Code != http.StatusOK || webhookHits.Load() != 1 {
		t.Fatalf("expected 200 and 1 webhook hit on test rule, got %d hits=%d body=%s", testRec.Code, webhookHits.Load(), testRec.Body.String())
	}

	// Filter deliveries by rule_id
	delRec := doReq(http.MethodGet, "/panel-api/alerts/deliveries?rule_id="+ruleID, nil, true)
	if delRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on deliveries?rule_id, got %d: %s", delRec.Code, delRec.Body.String())
	}
	var delResp struct {
		OK         bool                    `json:"ok"`
		Deliveries []service.AlertDelivery `json:"deliveries"`
		Total      int64                   `json:"total"`
	}
	if err := json.Unmarshal(delRec.Body.Bytes(), &delResp); err != nil || delResp.Total != 1 || len(delResp.Deliveries) != 1 || delResp.Deliveries[0].RuleID != ruleID {
		t.Fatalf("unexpected deliveries filtered by rule_id: %s", delRec.Body.String())
	}

	// Delete rule and verify 404 on subsequent get
	if rec := doReq(http.MethodDelete, "/panel-api/alerts/rules/"+ruleID, nil, true); rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on delete rule, got %d: %s", rec.Code, rec.Body.String())
	}
	if rec := doReq(http.MethodGet, "/panel-api/alerts/rules/"+ruleID, nil, true); rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 after delete rule, got %d", rec.Code)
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
