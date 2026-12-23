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
