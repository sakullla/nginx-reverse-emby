package http

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	m "github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/mcpserver"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/secrets"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func TestTelegramMCPClientShowsOnlyEffectiveActions(t *testing.T) {
	now := time.Now().UTC()
	client := m.Client{Grant: m.Grant{Actions: []string{m.Read, m.Update}}}
	for _, actions := range [][]string{nil, {}} {
		client.EffectiveActions = actions
		summary := telegramMCPClientSummaryFromMCP(client, now)
		if summary.Actions == nil || len(summary.Actions) != 0 {
			t.Fatalf("inactive grant surfaced in Telegram: %#v", summary.Actions)
		}
	}
	client.EffectiveActions = []string{m.Read}
	summary := telegramMCPClientSummaryFromMCP(client, now)
	client.EffectiveActions[0] = m.Update
	if len(summary.Actions) != 1 || summary.Actions[0] != m.Read {
		t.Fatalf("wrong effective grant: %#v", summary.Actions)
	}
}

type capturedTGCall struct {
	Method  string
	Payload map[string]any
}

type fakeTelegramAPI struct {
	server        *httptest.Server
	mu            sync.Mutex
	calls         []capturedTGCall
	webhookSecret string
	pollHits      atomic.Int32
}

func newFakeTelegramAPI(t *testing.T) *fakeTelegramAPI {
	t.Helper()
	fake := &fakeTelegramAPI{}
	fake.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		method := parts[len(parts)-1]
		var payload map[string]any
		_ = json.NewDecoder(r.Body).Decode(&payload)

		fake.mu.Lock()
		fake.calls = append(fake.calls, capturedTGCall{Method: method, Payload: payload})
		if method == "setWebhook" {
			if sec, ok := payload["secret_token"].(string); ok && sec != "" {
				fake.webhookSecret = sec
			}
		}
		fake.mu.Unlock()

		switch method {
		case "getMe":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ok": true,
				"result": map[string]any{
					"id":         99001,
					"is_bot":     true,
					"first_name": "NRE Integration Bot",
					"username":   "nre_int_bot",
				},
			})
		case "getUpdates":
			fake.pollHits.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": []any{}})
		case "sendMessage":
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": map[string]any{"message_id": 42}})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": true})
		}
	}))
	t.Cleanup(fake.server.Close)
	return fake
}

func (f *fakeTelegramAPI) secret() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.webhookSecret
}

func (f *fakeTelegramAPI) snapshotCalls() []capturedTGCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]capturedTGCall, len(f.calls))
	copy(out, f.calls)
	return out
}

func (f *fakeTelegramAPI) lastMessageCall() (capturedTGCall, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := len(f.calls) - 1; i >= 0; i-- {
		if f.calls[i].Method == "sendMessage" || f.calls[i].Method == "editMessageText" {
			return f.calls[i], true
		}
	}
	return capturedTGCall{}, false
}

func extractInlineCallback(call capturedTGCall, prefix string) string {
	markup, _ := call.Payload["reply_markup"].(map[string]any)
	rows, _ := markup["inline_keyboard"].([]any)
	for _, rawRow := range rows {
		row, _ := rawRow.([]any)
		for _, rawBtn := range row {
			btn, _ := rawBtn.(map[string]any)
			cb, _ := btn["callback_data"].(string)
			if strings.HasPrefix(cb, prefix) {
				return cb
			}
		}
	}
	return ""
}

func extractInlineButtonTexts(call capturedTGCall) []string {
	var out []string
	markup, _ := call.Payload["reply_markup"].(map[string]any)
	rows, _ := markup["inline_keyboard"].([]any)
	for _, rawRow := range rows {
		row, _ := rawRow.([]any)
		for _, rawBtn := range row {
			btn, _ := rawBtn.(map[string]any)
			if text, ok := btn["text"].(string); ok {
				out = append(out, text)
			}
		}
	}
	return out
}

func waitForCondition(t *testing.T, timeout time.Duration, check func() bool, desc string) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if check() {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", desc)
}

func TestTelegramMCPCommandAndEmergencyRevokeEndToEnd(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite Telegram + MCP end-to-end test")
	}
	ctx := t.Context()
	root := newWritableTestDataDir(t)
	store, err := newHTTPTestSQLiteStore(t, root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })

	key := bytes.Repeat([]byte{0x61}, 32)
	vault, err := secrets.NewVault(store, secrets.Keyring{CurrentKeyID: "k1", Keys: map[string][]byte{"k1": key}})
	if err != nil {
		t.Fatal(err)
	}
	accessMgr := authz.NewManager(store, authz.Options{})
	if err := accessMgr.EnsureDefaults(ctx); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveAgent(ctx, storage.AgentRow{
		ID:               "edge-1",
		Name:             "edge-1",
		AgentToken:       "edge-1-secret",
		LastSeenAt:       time.Now().UTC().Format(time.RFC3339),
		CapabilitiesJSON: `["http_rules","l4","service_snapshot_v2"]`,
	}); err != nil {
		t.Fatal(err)
	}

	fakeTG := newFakeTelegramAPI(t)
	cfg := config.Default()
	cfg.DataDir = root
	cfg.PanelToken = "panel-admin-secret-token-123"
	cfg.LocalAgentID = "local"
	cfg.EnableLocalAgent = true

	alertSvc := service.NewAlertService(store, vault, service.AlertServiceOptions{AllowPrivateTargets: true})
	alertSvc.Start()
	t.Cleanup(func() { _ = alertSvc.Close() })

	tgSvc := service.NewTelegramBotService(store, vault, service.TelegramBotServiceOptions{
		AccessManager:       accessMgr,
		AuditStore:          store,
		Alerts:              alertSvc,
		PanelToken:          cfg.PanelToken,
		AllowPrivateTargets: true,
	})
	t.Cleanup(func() { _ = tgSvc.Close() })

	handler, err := NewRouter(Dependencies{
		Config:             cfg,
		AccessManager:      accessMgr,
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

	// Create managed Webhook Bot via HTTP API.
	status, botResp := h.do("POST", "/panel-api/telegram/bots", map[string]any{
		"name":             "MCP Guard Bot",
		"enabled":          true,
		"mode":             "webhook",
		"api_base_url":     fakeTG.server.URL,
		"webhook_base_url": "https://panel.example.com",
		"secrets": map[string]string{
			"bot_token":      "99001:SUPER_SECRET_GUARD_BOT_TOKEN",
			"webhook_secret": "guard-webhook-secret-1234567890",
		},
	}, nil)
	if status != http.StatusCreated {
		t.Fatalf("create bot: %d %v", status, botResp)
	}
	botID := botResp["bot"].(map[string]any)["id"].(string)
	webhookSecret := "guard-webhook-secret-1234567890"

	// Add operator binding for chat 777001.
	status, bindResp := h.do("POST", "/panel-api/telegram/bots/"+botID+"/bindings", map[string]any{
		"chat_id":   "777001",
		"chat_type": "private",
		"role":      "operator",
		"enabled":   true,
	}, nil)
	if status != http.StatusCreated {
		t.Fatalf("create binding: %d %v", status, bindResp)
	}

	// Create managed-Bot Telegram alert channel subscribed to mcp.client_revoked.
	status, chResp := h.do("POST", "/panel-api/alerts/channels", map[string]any{
		"name":             "TG MCP Security",
		"type":             "telegram",
		"enabled":          true,
		"cooldown_seconds": 0,
		"events":           []string{service.AlertEventMCPClientRevoked},
		"config": map[string]any{
			"bot_id":         botID,
			"chat_id":        "777001",
			"parse_mode":     "html",
			"inline_actions": true,
		},
	}, nil)
	if status != http.StatusCreated {
		t.Fatalf("create alert channel: %d %v", status, chResp)
	}

	// Enable MCP and issue client "ai-ops".
	if status, _ := h.do("PUT", "/panel-api/mcp/settings", map[string]bool{"enabled": true}, nil); status != 200 {
		t.Fatalf("enable mcp: %d", status)
	}
	status, issued := h.do("POST", "/panel-api/mcp/clients", m.Grant{
		Name:           "ai-ops",
		Actions:        []string{m.Read},
		ResourceGroups: []string{"default"},
	}, nil)
	if status != 200 {
		t.Fatalf("issue mcp client: %d %v", status, issued)
	}
	mcpToken := issued["token"].(string)
	mcpClientID := issued["client"].(map[string]any)["id"].(string)

	// Verify MCP client works and generates an MCP audit record.
	mcpSrv := httptest.NewServer(handler)
	t.Cleanup(mcpSrv.Close)
	client := mcp.NewClient(&mcp.Implementation{Name: "tg-e2e", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint:             mcpSrv.URL + "/mcp",
		HTTPClient:           &http.Client{Transport: mcpTestTransport(mcpToken), Timeout: 10 * time.Second},
		DisableStandaloneSSE: true,
		MaxRetries:           -1,
	}, nil)
	if err != nil {
		t.Fatalf("connect mcp: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	callMCP(t, session, "services", map[string]any{"operation": "list"}, "")

	postWebhook := func(update map[string]any) {
		t.Helper()
		raw, _ := json.Marshal(update)
		req := httptest.NewRequest(http.MethodPost, "/panel-api/telegram/webhook/"+botID, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Telegram-Bot-Api-Secret-Token", webhookSecret)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("webhook returned %d: %s", w.Code, w.Body.String())
		}
	}

	// 1) Send /mcp -> bot replies with MCP status, ai-ops client, and revoke action button.
	postWebhook(map[string]any{
		"update_id": 1001,
		"message": map[string]any{
			"message_id": 10,
			"from":       map[string]any{"id": 777001, "username": "ops_admin"},
			"chat":       map[string]any{"id": 777001, "type": "private"},
			"text":       "/mcp",
		},
	})
	mcpCard, ok := fakeTG.lastMessageCall()
	if !ok {
		t.Fatal("missing /mcp reply message")
	}
	mcpCardText, _ := mcpCard.Payload["text"].(string)
	if !strings.Contains(mcpCardText, "已启用") || !strings.Contains(mcpCardText, "ai-ops") || strings.Contains(mcpCardText, mcpClientID) {
		t.Fatalf("unexpected /mcp card text: %s", mcpCardText)
	}
	revokeActionCB := extractInlineCallback(mcpCard, "a:")
	if revokeActionCB == "" {
		t.Fatalf("missing revoke action callback in /mcp card: %+v", mcpCard.Payload)
	}

	// 2) Click MCP audit button (n:ma:1) -> bot displays recent audit with client name & tool.
	postWebhook(map[string]any{
		"update_id": 1002,
		"callback_query": map[string]any{
			"id":   "cb-audit",
			"from": map[string]any{"id": 777001, "username": "ops_admin"},
			"message": map[string]any{
				"message_id": 42,
				"chat":       map[string]any{"id": 777001, "type": "private"},
			},
			"data": "n:ma:1",
		},
	})
	auditCard, ok := fakeTG.lastMessageCall()
	if !ok {
		t.Fatal("missing MCP audit card")
	}
	auditCardText, _ := auditCard.Payload["text"].(string)
	if !strings.Contains(auditCardText, "ai-ops") || !strings.Contains(auditCardText, "查询服务") {
		t.Fatalf("unexpected MCP audit card text: %s", auditCardText)
	}

	// 3) Click revoke button -> bot prompts 60s original-requester confirmation.
	postWebhook(map[string]any{
		"update_id": 1003,
		"callback_query": map[string]any{
			"id":   "cb-revoke-prompt",
			"from": map[string]any{"id": 777001, "username": "ops_admin"},
			"message": map[string]any{
				"message_id": 42,
				"chat":       map[string]any{"id": 777001, "type": "private"},
			},
			"data": revokeActionCB,
		},
	})
	confirmCard, ok := fakeTG.lastMessageCall()
	if !ok {
		t.Fatal("missing confirm card")
	}
	if prompt, _ := confirmCard.Payload["text"].(string); !strings.Contains(prompt, mcpClientID) || !strings.Contains(prompt, "ai-ops") {
		t.Fatal("ambiguous revocation confirmation")
	}
	confirmCB := extractInlineCallback(confirmCard, "c:")
	if confirmCB == "" {
		t.Fatalf("missing confirm callback in prompt card: %+v", confirmCard.Payload)
	}

	// 4) Another user clicking confirm must be rejected and leave MCP client active.
	postWebhook(map[string]any{
		"update_id": 1004,
		"callback_query": map[string]any{
			"id":   "cb-wrong-user",
			"from": map[string]any{"id": 9999, "username": "other_member"},
			"message": map[string]any{
				"message_id": 42,
				"chat":       map[string]any{"id": 777001, "type": "private"},
			},
			"data": confirmCB,
		},
	})
	// MCP client still works after wrong user attempted confirmation.
	callMCP(t, session, "services", map[string]any{"operation": "list"}, "")

	// 5) Original requester confirms -> client revoked immediately, token rejected, alert delivered.
	postWebhook(map[string]any{
		"update_id": 1005,
		"callback_query": map[string]any{
			"id":   "cb-confirm-ok",
			"from": map[string]any{"id": 777001, "username": "ops_admin"},
			"message": map[string]any{
				"message_id": 42,
				"chat":       map[string]any{"id": 777001, "type": "private"},
			},
			"data": confirmCB,
		},
	})

	// Verify panel MCP clients API shows client revoked.
	status, clientsResp := h.do("GET", "/panel-api/mcp/clients", nil, nil)
	if status != 200 {
		t.Fatalf("GET mcp clients: %d", status)
	}
	items := clientsResp["items"].([]any)
	foundRevoked := false
	for _, raw := range items {
		item := raw.(map[string]any)
		if item["id"] == mcpClientID && item["revoked_at"] != nil {
			foundRevoked = true
		}
	}
	if !foundRevoked {
		t.Fatalf("expected client %s to be revoked in panel API, got %+v", mcpClientID, clientsResp)
	}

	// Verify original MCP Bearer Token is immediately rejected on /mcp!
	if _, err := session.ListTools(ctx, nil); err == nil {
		t.Fatal("revoked MCP client token was still accepted")
	}

	// Verify mcp.client_revoked alert was delivered to Telegram with zero plaintext token.
	if err := alertSvc.WaitIdle(ctx); err != nil {
		t.Fatalf("alert WaitIdle: %v", err)
	}
	var sawRevokedAlert bool
	for _, c := range fakeTG.snapshotCalls() {
		if c.Method != "sendMessage" {
			continue
		}
		text, _ := c.Payload["text"].(string)
		if strings.Contains(text, "nre_mcp_") || strings.Contains(text, mcpToken) {
			t.Fatalf("leaked MCP plaintext token to Telegram: %s", text)
		}
		if strings.Contains(text, "MCP 客户端已撤销") && strings.Contains(text, "ai-ops") {
			sawRevokedAlert = true
		}
	}
	if !sawRevokedAlert {
		t.Fatalf("expected mcp.client_revoked notification in Telegram calls")
	}
}

func TestMCPServiceWriteAndRotateEmitTelegramAlertsWithInlineActions(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite MCP write alert integration test")
	}
	ctx := t.Context()
	root := newWritableTestDataDir(t)
	store, err := newHTTPTestSQLiteStore(t, root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })

	key := bytes.Repeat([]byte{0x62}, 32)
	vault, err := secrets.NewVault(store, secrets.Keyring{CurrentKeyID: "k1", Keys: map[string][]byte{"k1": key}})
	if err != nil {
		t.Fatal(err)
	}
	accessMgr := authz.NewManager(store, authz.Options{})
	if err := accessMgr.EnsureDefaults(ctx); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveAgent(ctx, storage.AgentRow{
		ID:               "edge-1",
		Name:             "edge-1",
		AgentToken:       "edge-1-token",
		LastSeenAt:       time.Now().UTC().Format(time.RFC3339),
		CapabilitiesJSON: `["http_rules","l4","service_snapshot_v2"]`,
	}); err != nil {
		t.Fatal(err)
	}

	fakeTG := newFakeTelegramAPI(t)
	cfg := config.Default()
	cfg.DataDir = root
	cfg.PanelToken = "panel-admin-secret-token-123"
	cfg.LocalAgentID = "local"
	cfg.EnableLocalAgent = true

	alertSvc := service.NewAlertService(store, vault, service.AlertServiceOptions{AllowPrivateTargets: true})
	alertSvc.Start()
	t.Cleanup(func() { _ = alertSvc.Close() })

	tgSvc := service.NewTelegramBotService(store, vault, service.TelegramBotServiceOptions{
		AccessManager:       accessMgr,
		AuditStore:          store,
		Alerts:              alertSvc,
		PanelToken:          cfg.PanelToken,
		AllowPrivateTargets: true,
	})
	t.Cleanup(func() { _ = tgSvc.Close() })

	handler, err := NewRouter(Dependencies{
		Config:             cfg,
		AccessManager:      accessMgr,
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

	// Setup managed Bot, operator binding, and alert channel subscribed to MCP events.
	status, botResp := h.do("POST", "/panel-api/telegram/bots", map[string]any{
		"name":             "Alert Bot",
		"enabled":          true,
		"mode":             "webhook",
		"api_base_url":     fakeTG.server.URL,
		"webhook_base_url": "https://panel.example.com",
		"secrets": map[string]string{
			"bot_token":      "99002:ALERT_BOT_SECRET_TOKEN",
			"webhook_secret": "alert-webhook-secret-1234567890",
		},
	}, nil)
	if status != http.StatusCreated {
		t.Fatalf("create bot: %d %v", status, botResp)
	}
	botID := botResp["bot"].(map[string]any)["id"].(string)
	if status, resp := h.do("POST", "/panel-api/telegram/bots/"+botID+"/bindings", map[string]any{
		"chat_id":   "888001",
		"chat_type": "private",
		"role":      "operator",
		"enabled":   true,
	}, nil); status != http.StatusCreated {
		t.Fatalf("create binding: %d %v", status, resp)
	}
	if status, resp := h.do("POST", "/panel-api/alerts/channels", map[string]any{
		"name":             "TG MCP Audit",
		"type":             "telegram",
		"enabled":          true,
		"cooldown_seconds": 0,
		"events":           []string{service.AlertEventMCPServiceChanged, service.AlertEventMCPClientRotated},
		"config": map[string]any{
			"bot_id":         botID,
			"chat_id":        "888001",
			"parse_mode":     "html",
			"inline_actions": true,
		},
	}, nil); status != http.StatusCreated {
		t.Fatalf("create alert channel: %d %v", status, resp)
	}

	if status, _ := h.do("PUT", "/panel-api/mcp/settings", map[string]bool{"enabled": true}, nil); status != 200 {
		t.Fatalf("enable mcp: %d", status)
	}
	grant := m.Grant{
		Name:           "deploy-agent",
		Actions:        []string{m.Read, m.Create},
		ResourceGroups: []string{"default"},
		AgentIDs:       []string{"edge-1"},
		Domains:        []string{"demo.example.com"},
		Destinations:   []string{"127.0.0.1:8096"},
	}
	session, clientID := connectMCP(t, h, grant)

	// Perform an MCP service_create write -> triggers mcp.service_changed alert to Telegram.
	created := callMCP(t, session, "apply", map[string]any{
		"operation":  "service_create",
		"request_id": "tg-notify-create-1",
		"config": map[string]any{
			"kind":           "web",
			"name":           "MediaApp",
			"entry_agent_id": "edge-1",
			"frontend_url":   "http://demo.example.com",
			"path_mode":      "direct",
			"backends":       []any{map[string]any{"url": "http://127.0.0.1:8096"}},
		},
	}, "")
	if created.ServiceID <= 0 {
		t.Fatalf("unexpected service_create result: %+v", created)
	}

	// Rotate the MCP client -> triggers mcp.client_rotated alert without leaking the new token.
	status, rotResp := h.do("POST", "/panel-api/mcp/clients/"+clientID+"/rotate", nil, nil)
	if status != 200 {
		t.Fatalf("rotate client: %d %v", status, rotResp)
	}
	rotatedToken := rotResp["token"].(string)

	if err := alertSvc.WaitIdle(ctx); err != nil {
		t.Fatalf("alert WaitIdle: %v", err)
	}

	var sawServiceChanged, sawRotated bool
	for _, c := range fakeTG.snapshotCalls() {
		if c.Method != "sendMessage" {
			continue
		}
		text, _ := c.Payload["text"].(string)
		if strings.Contains(text, "nre_mcp_") || strings.Contains(text, rotatedToken) {
			t.Fatalf("Telegram alert leaked plaintext MCP token: %s", text)
		}
		if strings.Contains(text, "MCP 服务变更") && strings.Contains(text, "deploy-agent") && strings.Contains(text, "MediaApp") {
			btns := extractInlineButtonTexts(c)
			joined := strings.Join(btns, "|")
			if !strings.Contains(joined, "查看该服务") || !strings.Contains(joined, "查看 MCP") || !strings.Contains(joined, "撤销该客户端") {
				t.Fatalf("missing expected MCP inline action buttons in %v", btns)
			}
			sawServiceChanged = true
		}
		if strings.Contains(text, "MCP 客户端访问密钥已轮换") && strings.Contains(text, "deploy-agent") {
			sawRotated = true
		}
	}
	if !sawServiceChanged || !sawRotated {
		t.Fatalf("missing expected alerts: serviceChanged=%v rotated=%v", sawServiceChanged, sawRotated)
	}
}

func TestTelegramBotAutoRecoversAfterControlPlaneRestart(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite restart recovery test")
	}
	ctx := t.Context()
	root := newWritableTestDataDir(t)
	store, err := newHTTPTestSQLiteStore(t, root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })

	key := bytes.Repeat([]byte{0x63}, 32)
	vault, err := secrets.NewVault(store, secrets.Keyring{CurrentKeyID: "k1", Keys: map[string][]byte{"k1": key}})
	if err != nil {
		t.Fatal(err)
	}
	accessMgr := authz.NewManager(store, authz.Options{})
	if err := accessMgr.EnsureDefaults(ctx); err != nil {
		t.Fatal(err)
	}

	fakeTG := newFakeTelegramAPI(t)
	cfg := config.Default()
	cfg.DataDir = root
	cfg.PanelToken = "panel-admin-secret-token-123"
	cfg.LocalAgentID = "local"
	cfg.EnableLocalAgent = true

	// Boot 1: create enabled polling bot, confirm it polls, then cleanly shut down.
	tgSvc1 := service.NewTelegramBotService(store, vault, service.TelegramBotServiceOptions{
		AccessManager:       accessMgr,
		AuditStore:          store,
		PanelToken:          cfg.PanelToken,
		AllowPrivateTargets: true,
		PollTimeoutSeconds:  1,
		PollBackoffMin:      10 * time.Millisecond,
		PollBackoffMax:      50 * time.Millisecond,
	})
	tgSvc1.Start()
	enabled := true
	if _, err := tgSvc1.CreateBot(ctx, authz.BootstrapActor(), service.TelegramBotInput{
		Name:       "Restart Recovery Bot",
		Enabled:    &enabled,
		Mode:       service.TelegramModePolling,
		APIBaseURL: fakeTG.server.URL,
		Secrets:    map[string]string{"bot_token": "99003:RESTART_RECOVERY_TOKEN"},
	}); err != nil {
		t.Fatalf("create bot: %v", err)
	}
	waitForCondition(t, 3*time.Second, func() bool {
		return fakeTG.pollHits.Load() >= 1
	}, "initial bot polling before restart")
	if err := tgSvc1.Close(); err != nil {
		t.Fatalf("close tgSvc1: %v", err)
	}

	// Boot 2: fresh TelegramBotService on the same store automatically recovers polling on Start().
	beforeRestartPolls := fakeTG.pollHits.Load()
	tgSvc2 := service.NewTelegramBotService(store, vault, service.TelegramBotServiceOptions{
		AccessManager:       accessMgr,
		AuditStore:          store,
		PanelToken:          cfg.PanelToken,
		AllowPrivateTargets: true,
		PollTimeoutSeconds:  1,
		PollBackoffMin:      10 * time.Millisecond,
		PollBackoffMax:      50 * time.Millisecond,
	})
	defer func() { _ = tgSvc2.Close() }()
	tgSvc2.Start()

	waitForCondition(t, 3*time.Second, func() bool {
		return fakeTG.pollHits.Load() > beforeRestartPolls
	}, "bot polling auto-recovery after restart")
}

func TestTelegramMCPScopedAdminCannotRevokeForeignClient(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite scoped admin MCP isolation test")
	}
	ctx := t.Context()
	root := newWritableTestDataDir(t)
	store, err := newHTTPTestSQLiteStore(t, root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })

	accessMgr := authz.NewManager(store, authz.Options{})
	if err := accessMgr.EnsureDefaults(ctx); err != nil {
		t.Fatal(err)
	}
	role, err := accessMgr.CreateRole(ctx, "scoped-sysadmin", "", []string{
		authz.PermissionSystemAdmin,
		authz.PermissionResourceRead,
		authz.PermissionResourceWrite,
	})
	if err != nil {
		t.Fatal(err)
	}
	scopedUser, err := accessMgr.CreateUser(ctx, "scoped-admin-1", "Scoped Admin", "StrongPass12345!", []string{role.ID})
	if err != nil {
		t.Fatal(err)
	}
	scopedActor, err := accessMgr.ResolveIssuer(ctx, scopedUser.ID)
	if err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.DataDir = root
	cfg.PanelToken = "panel-admin-secret-token-123"
	cfg.LocalAgentID = "local"
	cfg.EnableLocalAgent = true

	var adapter service.TelegramMCPController
	captureTG := &capturingMCPTelegramStub{
		onSetMCP: func(ctrl service.TelegramMCPController) { adapter = ctrl },
	}
	handler, err := NewRouter(Dependencies{
		Config:             cfg,
		AccessManager:      accessMgr,
		AuditStore:         store,
		TelegramBotService: captureTG,
	})
	if err != nil {
		t.Fatal(err)
	}
	if closer, ok := handler.(interface{ Close() error }); ok {
		t.Cleanup(func() { _ = closer.Close() })
	}
	if adapter == nil {
		t.Fatal("expected mountMCP to wire TelegramMCPController adapter")
	}

	h := serviceRouterHarness{t: t, store: store, handler: handler}
	if status, _ := h.do("PUT", "/panel-api/mcp/settings", map[string]bool{"enabled": true}, nil); status != 200 {
		t.Fatalf("enable mcp: %d", status)
	}
	// Bootstrap admin issues client A.
	status, bootIssued := h.do("POST", "/panel-api/mcp/clients", m.Grant{
		Name:           "boot-client",
		Actions:        []string{m.Read},
		ResourceGroups: []string{"default"},
	}, nil)
	if status != 200 {
		t.Fatalf("issue boot client: %d %v", status, bootIssued)
	}
	bootClientID := bootIssued["client"].(map[string]any)["id"].(string)

	// Scoped admin sees zero clients (does not see boot-client) and cannot revoke boot-client.
	scopedSnap, err := adapter.Snapshot(ctx, scopedActor)
	if err != nil {
		t.Fatalf("scoped Snapshot: %v", err)
	}
	if len(scopedSnap.Clients) != 0 {
		t.Fatalf("scoped admin leaked foreign clients: %+v", scopedSnap.Clients)
	}
	if _, err := adapter.RevokeClient(ctx, scopedActor, bootClientID); err == nil {
		t.Fatal("scoped admin was allowed to revoke bootstrap admin's MCP client")
	}

	// Wildcard bootstrap admin CAN see and revoke boot-client.
	bootSnap, err := adapter.Snapshot(ctx, authz.BootstrapActor())
	if err != nil || len(bootSnap.Clients) != 1 || bootSnap.Clients[0].ID != bootClientID {
		t.Fatalf("bootstrap Snapshot unexpected: %+v err=%v", bootSnap, err)
	}
	revoked, err := adapter.RevokeClient(ctx, authz.BootstrapActor(), bootClientID)
	if err != nil || revoked.Status != "revoked" {
		t.Fatalf("bootstrap RevokeClient failed: %+v err=%v", revoked, err)
	}
}

type capturingMCPTelegramStub struct {
	TelegramBotAPI
	onSetMCP func(service.TelegramMCPController)
}

func (s *capturingMCPTelegramStub) SetMCPController(ctrl service.TelegramMCPController) {
	if s.onSetMCP != nil {
		s.onSetMCP(ctrl)
	}
}
