package http

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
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

type capturedTGCall struct {
	Method  string
	Payload map[string]any
}

type fakeTelegramAPI struct {
	server *httptest.Server
	mu     sync.Mutex
	calls  []capturedTGCall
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
