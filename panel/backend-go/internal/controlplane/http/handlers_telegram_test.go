package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/secrets"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
)

func TestTelegramHandlersCRUDAuthWebhookPairingConflictAndAuditRedaction(t *testing.T) {
	t.Parallel()
	store, err := newHTTPTestSQLiteStore(t, t.TempDir())
	if err != nil {
		t.Fatalf("newHTTPTestSQLiteStore failed: %v", err)
	}
	defer func() { _ = store.Close() }()

	key := bytes.Repeat([]byte{0x51}, 32)
	vault, err := secrets.NewVault(store, secrets.Keyring{
		CurrentKeyID: "k1",
		Keys:         map[string][]byte{"k1": key},
	})
	if err != nil {
		t.Fatalf("NewVault failed: %v", err)
	}

	accessMgr := authz.NewManager(store, authz.Options{})
	if err := accessMgr.EnsureDefaults(context.Background()); err != nil {
		t.Fatalf("EnsureDefaults failed: %v", err)
	}

	// Create a non-admin operator user to verify system.admin RBAC enforcement on /telegram/*
	opUser, err := accessMgr.CreateUser(context.Background(), "operator1", "Operator 1", "VeryStrongPass123!", []string{authz.RoleOperator})
	if err != nil {
		t.Fatalf("CreateUser failed: %v", err)
	}
	loginRes, err := accessMgr.Login(context.Background(), opUser.Username, "VeryStrongPass123!")
	if err != nil {
		t.Fatalf("Login operator failed: %v", err)
	}

	var (
		tgMu             sync.Mutex
		capturedWebhookS string
	)
	fakeTG := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		method := parts[len(parts)-1]
		var payload map[string]any
		_ = json.NewDecoder(r.Body).Decode(&payload)
		switch method {
		case "getMe":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ok": true,
				"result": map[string]any{
					"id":         5005,
					"is_bot":     true,
					"first_name": "HTTP Test Bot",
					"username":   "http_test_bot",
				},
			})
		case "setWebhook":
			tgMu.Lock()
			capturedWebhookS, _ = payload["secret_token"].(string)
			tgMu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": true})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": map[string]any{"message_id": 1}})
		}
	}))
	defer fakeTG.Close()

	alertSvc := service.NewAlertService(store, vault, service.AlertServiceOptions{AllowPrivateTargets: true})
	defer func() { _ = alertSvc.Close() }()

	tgSvc := service.NewTelegramBotService(store, vault, service.TelegramBotServiceOptions{
		AccessManager:       accessMgr,
		AuditStore:          store,
		Alerts:              alertSvc,
		AllowPrivateTargets: true,
	})
	defer func() { _ = tgSvc.Close() }()
	alertSvc.SetTelegramBotResolver(tgSvc)

	cfg := config.Default()
	cfg.DataDir = newWritableTestDataDir(t)
	cfg.PanelToken = "panel-admin-token"
	handler, err := NewRouter(Dependencies{
		Config:             cfg,
		AlertService:       alertSvc,
		TelegramBotService: tgSvc,
		AccessManager:      accessMgr,
		AuditStore:         store,
		SecretVault:        vault,
	})
	if err != nil {
		t.Fatalf("NewRouter failed: %v", err)
	}
	if closer, ok := handler.(interface{ Close() error }); ok {
		defer func() { _ = closer.Close() }()
	}

	doReq := func(method, path string, body any, headers map[string]string) *httptest.ResponseRecorder {
		var reader *bytes.Reader
		if body != nil {
			encoded, _ := json.Marshal(body)
			reader = bytes.NewReader(encoded)
		} else {
			reader = bytes.NewReader(nil)
		}
		req := httptest.NewRequest(method, path, reader)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	adminHeaders := map[string]string{"X-Panel-Token": cfg.PanelToken}
	opHeaders := map[string]string{"X-Panel-Session": loginRes.Token}

	// 1. Auth & RBAC: unauthenticated -> 401; non-admin operator -> 403.
	if rec := doReq(http.MethodGet, "/panel-api/telegram/bots", nil, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", rec.Code)
	}
	if rec := doReq(http.MethodGet, "/panel-api/telegram/bots", nil, opHeaders); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for operator on /telegram/bots, got %d: %s", rec.Code, rec.Body.String())
	}

	// 2. Draft verify endpoint works and does not leak secrets.
	verifyRec := doReq(http.MethodPost, "/panel-api/telegram/bots/verify", map[string]any{
		"api_base_url": fakeTG.URL,
		"secrets": map[string]string{
			"bot_token": "777:DRAFT_VERIFY_TOKEN",
		},
	}, adminHeaders)
	if verifyRec.Code != http.StatusOK || !strings.Contains(verifyRec.Body.String(), "http_test_bot") || strings.Contains(verifyRec.Body.String(), "DRAFT_VERIFY_TOKEN") {
		t.Fatalf("unexpected verify response: code=%d body=%s", verifyRec.Code, verifyRec.Body.String())
	}

	// 3. Create Webhook bot; verify response never exposes bot_token or webhook_secret.
	createRec := doReq(http.MethodPost, "/panel-api/telegram/bots", map[string]any{
		"name":             "HTTP Ops Bot",
		"mode":             "webhook",
		"api_base_url":     fakeTG.URL,
		"webhook_base_url": "https://panel.example.com",
		"secrets": map[string]string{
			"bot_token": "777:SUPER_SECRET_HTTP_TOKEN",
		},
	}, adminHeaders)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 create bot, got %d: %s", createRec.Code, createRec.Body.String())
	}
	if strings.Contains(createRec.Body.String(), "SUPER_SECRET_HTTP_TOKEN") {
		t.Fatalf("create bot response leaked bot_token: %s", createRec.Body.String())
	}
	var created struct {
		OK  bool                `json:"ok"`
		Bot service.TelegramBot `json:"bot"`
	}
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil || !created.OK || created.Bot.ID == "" {
		t.Fatalf("unexpected create bot payload: %s", createRec.Body.String())
	}
	botID := created.Bot.ID

	tgMu.Lock()
	webhookSecret := capturedWebhookS
	tgMu.Unlock()
	if webhookSecret == "" {
		t.Fatalf("expected setWebhook called with secret_token")
	}

	// 4. Sync commands & test endpoints.
	if rec := doReq(http.MethodPost, "/panel-api/telegram/bots/"+botID+"/test", nil, adminHeaders); rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on bot test, got %d: %s", rec.Code, rec.Body.String())
	}
	if rec := doReq(http.MethodPost, "/panel-api/telegram/bots/"+botID+"/sync-commands", nil, adminHeaders); rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on sync-commands, got %d: %s", rec.Code, rec.Body.String())
	}

	// 5. Pairing code create -> public webhook /bind claim (NO panel token!) -> approve.
	pairRec := doReq(http.MethodPost, "/panel-api/telegram/bots/"+botID+"/pairing-codes", nil, adminHeaders)
	if pairRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 create pairing code, got %d: %s", pairRec.Code, pairRec.Body.String())
	}
	var pairResp struct {
		OK          bool                        `json:"ok"`
		PairingCode service.TelegramPairingCode `json:"pairing_code"`
	}
	if err := json.Unmarshal(pairRec.Body.Bytes(), &pairResp); err != nil || pairResp.PairingCode.Code == "" {
		t.Fatalf("unexpected pairing code payload: %s", pairRec.Body.String())
	}

	bindUpdate := map[string]any{
		"update_id": 1,
		"message": map[string]any{
			"message_id": 1,
			"chat":       map[string]any{"id": 9001, "type": "private", "first_name": "Admin"},
			"from":       map[string]any{"id": 9001, "username": "admin_tg"},
			"text":       "/bind " + pairResp.PairingCode.Code,
		},
	}
	// Missing/wrong webhook secret -> 401
	if rec := doReq(http.MethodPost, "/panel-api/telegram/webhook/"+botID, bindUpdate, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on missing webhook secret, got %d", rec.Code)
	}
	if rec := doReq(http.MethodPost, "/panel-api/telegram/webhook/"+botID, bindUpdate, map[string]string{
		"X-Telegram-Bot-Api-Secret-Token": "wrong-token",
	}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on wrong webhook secret, got %d", rec.Code)
	}
	// Valid webhook secret (without panel token) -> 200
	if rec := doReq(http.MethodPost, "/panel-api/telegram/webhook/"+botID, bindUpdate, map[string]string{
		"X-Telegram-Bot-Api-Secret-Token": webhookSecret,
	}); rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on valid webhook, got %d: %s", rec.Code, rec.Body.String())
	}

	// Approve claimed pairing code
	approveRec := doReq(http.MethodPost, "/panel-api/telegram/bots/"+botID+"/pairing-codes/"+pairResp.PairingCode.Code+"/approve", map[string]any{
		"role": "operator",
	}, adminHeaders)
	if approveRec.Code != http.StatusOK {
		t.Fatalf("expected 200 approve pairing, got %d: %s", approveRec.Code, approveRec.Body.String())
	}

	// 6. Create an alert channel referencing this managed bot -> DELETE bot returns 409 with affected channels!
	chRec := doReq(http.MethodPost, "/panel-api/alerts/channels", map[string]any{
		"name":   "TG Managed Alert",
		"type":   "telegram",
		"events": []string{"mcp.service_changed", "mcp.client_revoked"},
		"config": map[string]any{
			"bot_id":            botID,
			"chat_id":           "9001",
			"message_thread_id": 12,
			"parse_mode":        "html",
			"inline_actions":    true,
		},
	}, adminHeaders)
	if chRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 create managed telegram alert channel, got %d: %s", chRec.Code, chRec.Body.String())
	}

	delConflictRec := doReq(http.MethodDelete, "/panel-api/telegram/bots/"+botID, nil, adminHeaders)
	if delConflictRec.Code != http.StatusConflict || !strings.Contains(delConflictRec.Body.String(), "telegram_bot_in_use") || !strings.Contains(delConflictRec.Body.String(), "TG Managed Alert") {
		t.Fatalf("expected 409 telegram_bot_in_use with affected channel, got %d: %s", delConflictRec.Code, delConflictRec.Body.String())
	}

	// 7. Query /panel-api/telegram/audit and verify zero secret leakage!
	auditRec := doReq(http.MethodGet, "/panel-api/telegram/audit?bot_id="+botID, nil, adminHeaders)
	if auditRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /telegram/audit, got %d: %s", auditRec.Code, auditRec.Body.String())
	}
	auditBody := auditRec.Body.String()
	if strings.Contains(auditBody, "SUPER_SECRET_HTTP_TOKEN") || strings.Contains(auditBody, webhookSecret) {
		t.Fatalf("audit endpoint leaked secret: %s", auditBody)
	}
	var auditResp struct {
		OK     bool               `json:"ok"`
		Events []authz.AuditEvent `json:"events"`
		Total  int64              `json:"total"`
	}
	if err := json.Unmarshal(auditRec.Body.Bytes(), &auditResp); err != nil || !auditResp.OK || auditResp.Total == 0 {
		t.Fatalf("expected non-empty telegram audit events, got %s", auditBody)
	}

	// 8. Force delete succeeds and cleans up bot.
	if rec := doReq(http.MethodDelete, "/panel-api/telegram/bots/"+botID+"?force=true", nil, adminHeaders); rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on force delete, got %d: %s", rec.Code, rec.Body.String())
	}

	// 9. Verify audit middleware redacts proxy_url, bot_token, webhook_secret.
	sanitized := sanitizeAuditMap(map[string]any{
		"secrets": map[string]any{
			"bot_token":      "123:ABC",
			"webhook_secret": "xyz123",
			"proxy_url":      "socks5://user:pass@proxy.example.com:1080",
		},
		"proxy_url": "http://u:p@1.2.3.4:8080",
	})
	sanitizedJSON, _ := json.Marshal(sanitized)
	if strings.Contains(string(sanitizedJSON), "123:ABC") || strings.Contains(string(sanitizedJSON), "xyz123") || strings.Contains(string(sanitizedJSON), "pass") || strings.Contains(string(sanitizedJSON), "u:p") {
		t.Fatalf("audit sanitization leaked secrets: %s", string(sanitizedJSON))
	}
}
