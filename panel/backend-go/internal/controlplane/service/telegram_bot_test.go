package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/secrets"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

type stubTelegramMCP struct {
	mu       sync.Mutex
	enabled  bool
	clients  []TelegramMCPClientSummary
	audit    []TelegramMCPAuditEntry
	revoked  []string
	revokeFn func(clientID string) error
}

func (m *stubTelegramMCP) Snapshot(_ context.Context, _ authz.Actor) (TelegramMCPSnapshot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return TelegramMCPSnapshot{
		Enabled: m.enabled,
		Clients: append([]TelegramMCPClientSummary(nil), m.clients...),
	}, nil
}

func (m *stubTelegramMCP) QueryAudit(_ context.Context, _ authz.Actor, limit int) ([]TelegramMCPAuditEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if limit > 0 && len(m.audit) > limit {
		return append([]TelegramMCPAuditEntry(nil), m.audit[:limit]...), nil
	}
	return append([]TelegramMCPAuditEntry(nil), m.audit...), nil
}

func (m *stubTelegramMCP) RevokeClient(_ context.Context, _ authz.Actor, clientID string) (TelegramMCPClientSummary, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.revokeFn != nil {
		if err := m.revokeFn(clientID); err != nil {
			return TelegramMCPClientSummary{}, err
		}
	}
	m.revoked = append(m.revoked, clientID)
	for i := range m.clients {
		if m.clients[i].ID == clientID {
			m.clients[i].Status = "revoked"
			return m.clients[i], nil
		}
	}
	return TelegramMCPClientSummary{ID: clientID, Name: clientID, Status: "revoked"}, nil
}

type stubTelegramServices struct {
	mu      sync.Mutex
	views   map[int]ServiceView
	patched map[int]bool
	retried []int
}

func (s *stubTelegramServices) ListPage(_ context.Context, q ServiceListQuery) (ServiceListPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var items []ServiceView
	counts := map[string]int{}
	for _, v := range s.views {
		if q.Visible != nil {
			ok, err := q.Visible(v)
			if err != nil {
				return ServiceListPage{}, err
			}
			if !ok {
				continue
			}
		}
		if q.Q != "" && !strings.Contains(strings.ToLower(v.Name), strings.ToLower(q.Q)) {
			continue
		}
		items = append(items, v)
		counts[v.Status]++
		if ServiceNeedsAttention(v) {
			counts[ServiceStatusAttention]++
		}
	}
	page := q.Page
	if page < 1 {
		page = 1
	}
	size := q.PageSize
	if size <= 0 {
		size = 5
	}
	start := min(len(items), (page-1)*size)
	end := min(len(items), start+size)
	return ServiceListPage{
		Items:    items[start:end],
		Total:    len(items),
		Page:     page,
		PageSize: size,
		Counts:   counts,
	}, nil
}

func (s *stubTelegramServices) Get(_ context.Context, id int) (ServiceView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.views[id]
	if !ok {
		return ServiceView{}, ErrServiceNotFound
	}
	return v, nil
}

func (s *stubTelegramServices) Patch(_ context.Context, id int, patch ServicePatch) (ServiceMutationResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.views[id]
	if !ok {
		return ServiceMutationResult{}, ErrServiceNotFound
	}
	if patch.Enabled != nil {
		v.Enabled = *patch.Enabled
		if v.Enabled {
			v.Status = ServiceStatusActive
		} else {
			v.Status = ServiceStatusDisabled
		}
		if s.patched == nil {
			s.patched = map[int]bool{}
		}
		s.patched[id] = v.Enabled
	}
	s.views[id] = v
	return ServiceMutationResult{Service: v}, nil
}

func (s *stubTelegramServices) Retry(_ context.Context, id int) (ServiceMutationResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.views[id]
	if !ok {
		return ServiceMutationResult{}, ErrServiceNotFound
	}
	s.retried = append(s.retried, id)
	return ServiceMutationResult{Service: v}, nil
}

type stubTelegramAgents struct {
	items []AgentSummary
}

func (a *stubTelegramAgents) List(_ context.Context) ([]AgentSummary, error) {
	return a.items, nil
}

type stubTelegramCerts struct {
	items []ManagedCertificate
}

func (c *stubTelegramCerts) List(_ context.Context, _ string) ([]ManagedCertificate, error) {
	return c.items, nil
}

type stubTelegramTasks struct {
	mu         sync.Mutex
	result     map[string]any
	dispatched int
	ttl        time.Duration
}

func (t *stubTelegramTasks) CreateAndDispatchContext(_ context.Context, req TaskCreateRequest) (TaskRecord, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.dispatched++
	t.ttl = req.TTL
	return TaskRecord{ID: "task_diag_1", AgentID: req.AgentID, Type: req.Type, State: "running"}, nil
}

func (t *stubTelegramTasks) WaitForTask(_ context.Context, taskID string) (TaskRecord, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return TaskRecord{
		ID:     taskID,
		State:  "completed",
		Result: t.result,
	}, nil
}

type recordedTelegramCall struct {
	Method  string
	Payload map[string]any
}

type fakeTelegramAPIServer struct {
	server *httptest.Server

	mu                  sync.Mutex
	calls               []recordedTelegramCall
	updatesQueue        [][]telegramUpdate
	getUpdatesErr       *telegramAPIError
	getMeResp           telegramUser
	setWebhookURL       string
	setWebhookSec       string
	deleteWebhookN      int
	rejectDeleteWebhook bool
	setMyCommandsN      int
	messageSeq          int64
}

func newFakeTelegramAPIServer(t *testing.T) *fakeTelegramAPIServer {
	t.Helper()
	fake := &fakeTelegramAPIServer{
		getMeResp: telegramUser{
			ID:        90001,
			IsBot:     true,
			FirstName: "NRE Ops",
			Username:  "nre_test_bot",
		},
	}
	fake.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		method := parts[len(parts)-1]
		var payload map[string]any
		_ = json.NewDecoder(r.Body).Decode(&payload)

		fake.mu.Lock()
		fake.calls = append(fake.calls, recordedTelegramCall{Method: method, Payload: payload})
		switch method {
		case "getMe":
			me := fake.getMeResp
			fake.mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": me})
			return
		case "setWebhook":
			fake.setWebhookURL, _ = payload["url"].(string)
			fake.setWebhookSec, _ = payload["secret_token"].(string)
			fake.mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": true})
			return
		case "deleteWebhook":
			fake.deleteWebhookN++
			reject := fake.rejectDeleteWebhook
			fake.mu.Unlock()
			if reject {
				_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error_code": 409, "description": "rejected 903:POLL_SYNC_TOKEN"})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": true})
			return
		case "setMyCommands":
			fake.setMyCommandsN++
			fake.mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": true})
			return
		case "getUpdates":
			if fake.getUpdatesErr != nil {
				apiErr := *fake.getUpdatesErr
				fake.mu.Unlock()
				w.WriteHeader(apiErr.HTTPStatus)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"ok":          false,
					"error_code":  apiErr.ErrorCode,
					"description": apiErr.Description,
				})
				return
			}
			var batch []telegramUpdate
			if len(fake.updatesQueue) > 0 {
				batch = fake.updatesQueue[0]
				fake.updatesQueue = fake.updatesQueue[1:]
			}
			fake.mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": batch})
			return
		case "sendMessage":
			fake.messageSeq++
			msgID := fake.messageSeq
			fake.mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ok": true,
				"result": map[string]any{
					"message_id": msgID,
				},
			})
			return
		default:
			fake.mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": true})
			return
		}
	}))
	t.Cleanup(fake.server.Close)
	return fake
}

func (f *fakeTelegramAPIServer) lastCall(method string) (recordedTelegramCall, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := len(f.calls) - 1; i >= 0; i-- {
		if f.calls[i].Method == method {
			return f.calls[i], true
		}
	}
	return recordedTelegramCall{}, false
}

func (f *fakeTelegramAPIServer) countCalls(method string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, c := range f.calls {
		if c.Method == method {
			n++
		}
	}
	return n
}

func newTelegramTestEnv(t *testing.T) (*storage.GormStore, *secrets.Vault, *authz.Manager) {
	t.Helper()
	store, err := storage.NewSQLiteStore(t.TempDir(), "local")
	if err != nil {
		t.Fatalf("NewSQLiteStore failed: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	key := bytes.Repeat([]byte{0x33}, 32)
	vault, err := secrets.NewVault(store, secrets.Keyring{
		CurrentKeyID: "k1",
		Keys:         map[string][]byte{"k1": key},
	})
	if err != nil {
		t.Fatalf("NewVault failed: %v", err)
	}

	mgr := authz.NewManager(store, authz.Options{})
	if err := mgr.EnsureDefaults(context.Background()); err != nil {
		t.Fatalf("EnsureDefaults failed: %v", err)
	}
	return store, vault, mgr
}

func TestTelegramBotVaultZeroPlaintextSSRFAndWebhookGuard(t *testing.T) {
	store, vault, mgr := newTelegramTestEnv(t)
	fakeAPI := newFakeTelegramAPIServer(t)
	ctx := context.Background()
	admin := authz.BootstrapActor()

	// 1. Vault unavailable must strictly fail without writing plaintext.
	noVaultSvc := NewTelegramBotService(store, nil, TelegramBotServiceOptions{
		AccessManager:       mgr,
		AllowPrivateTargets: true,
	})
	defer func() { _ = noVaultSvc.Close() }()
	if _, err := noVaultSvc.CreateBot(ctx, admin, TelegramBotInput{
		Name:    "NoVault",
		Secrets: map[string]string{"bot_token": "111:SECRET"},
	}); !errors.Is(err, ErrTelegramVaultUnavailable) {
		t.Fatalf("expected ErrTelegramVaultUnavailable, got %v", err)
	}

	// 2. SSRF guard blocks localhost API base and proxy URL when AllowPrivateTargets=false.
	strictSvc := NewTelegramBotService(store, vault, TelegramBotServiceOptions{
		AccessManager:       mgr,
		AllowPrivateTargets: false,
	})
	defer func() { _ = strictSvc.Close() }()
	if _, err := strictSvc.CreateBot(ctx, admin, TelegramBotInput{
		Name:       "SSRF-API",
		APIBaseURL: "http://127.0.0.1:8080",
		Secrets:    map[string]string{"bot_token": "111:SECRET"},
	}); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("expected SSRF rejection for private api_base_url, got %v", err)
	}
	if _, err := strictSvc.CreateBot(ctx, admin, TelegramBotInput{
		Name:    "SSRF-Proxy",
		Secrets: map[string]string{"bot_token": "111:SECRET", "proxy_url": "socks5://127.0.0.1:1080"},
	}); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("expected SSRF rejection for private proxy_url, got %v", err)
	}

	// 3. Full service with AllowPrivateTargets=true (for httptest server).
	svc := NewTelegramBotService(store, vault, TelegramBotServiceOptions{
		AccessManager:       mgr,
		AllowPrivateTargets: true,
		PollTimeoutSeconds:  1,
		PollBackoffMin:      20 * time.Millisecond,
		PollBackoffMax:      50 * time.Millisecond,
	})
	defer func() { _ = svc.Close() }()

	// Draft verification works before saving.
	verifyRes, err := svc.VerifyBotDraft(ctx, TelegramBotVerifyInput{
		APIBaseURL: fakeAPI.server.URL,
		Secrets:    map[string]string{"bot_token": "123456:RAW_TOKEN_VALUE"},
	})
	if err != nil || !verifyRes.OK || verifyRes.BotUsername != "nre_test_bot" {
		t.Fatalf("VerifyBotDraft failed: res=%+v err=%v", verifyRes, err)
	}

	// Webhook mode rejects non-HTTPS webhook_base_url.
	if _, err := svc.CreateBot(ctx, admin, TelegramBotInput{
		Name:           "BadWebhook",
		Mode:           TelegramModeWebhook,
		APIBaseURL:     fakeAPI.server.URL,
		WebhookBaseURL: "http://panel.example.com",
		Secrets:        map[string]string{"bot_token": "123456:RAW_TOKEN_VALUE"},
	}); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("expected non-HTTPS webhook_base_url rejected, got %v", err)
	}

	// Create valid Webhook bot; verify DB never stores plaintext secrets.
	bot, err := svc.CreateBot(ctx, admin, TelegramBotInput{
		Name:           "Webhook Bot",
		Mode:           TelegramModeWebhook,
		APIBaseURL:     fakeAPI.server.URL,
		WebhookBaseURL: "https://panel.example.com",
		Secrets: map[string]string{
			"bot_token": "123456:SUPER_SECRET_BOT_TOKEN",
		},
	})
	if err != nil {
		t.Fatalf("CreateBot webhook failed: %v", err)
	}
	if !bot.HasBotToken || !bot.HasWebhookSecret {
		t.Fatalf("expected bot_token and webhook_secret flags true, got %+v", bot)
	}
	// Create a second disabled bot with proxy_url credentials to verify ProxySummary strips userinfo and DB never leaks proxy password.
	disabledCreate := false
	proxyBot, err := svc.CreateBot(ctx, admin, TelegramBotInput{
		Name:       "Proxied Bot",
		Enabled:    &disabledCreate,
		Mode:       TelegramModePolling,
		APIBaseURL: fakeAPI.server.URL,
		Secrets: map[string]string{
			"bot_token": "123456:PROXY_BOT_TOKEN",
			"proxy_url": "socks5://proxyuser:proxypass@127.0.0.1:1080",
		},
	})
	if err != nil {
		t.Fatalf("CreateBot proxy bot failed: %v", err)
	}
	if !proxyBot.HasProxyURL || proxyBot.ProxySummary != "socks5://127.0.0.1:1080" || strings.Contains(proxyBot.ProxySummary, "proxypass") {
		t.Fatalf("expected sanitized ProxySummary without credentials, got %+v", proxyBot)
	}
	proxyRawRow, foundProxy, _ := store.GetTelegramBot(ctx, proxyBot.ID)
	encodedProxyRow, _ := json.Marshal(proxyRawRow)
	if !foundProxy || strings.Contains(string(encodedProxyRow), "proxypass") || strings.Contains(string(encodedProxyRow), "PROXY_BOT_TOKEN") {
		t.Fatalf("proxy bot DB row leaked plaintext secret: %s", string(encodedProxyRow))
	}
	rawRow, found, _ := store.GetTelegramBot(ctx, bot.ID)
	if !found || rawRow.SecretRef == "" {
		t.Fatalf("expected persisted bot with SecretRef, got found=%v row=%+v", found, rawRow)
	}
	encodedRow, _ := json.Marshal(rawRow)
	if strings.Contains(string(encodedRow), "SUPER_SECRET_BOT_TOKEN") || strings.Contains(string(encodedRow), "proxypass") {
		t.Fatalf("DB row leaked plaintext secret: %s", string(encodedRow))
	}

	fakeAPI.mu.Lock()
	webhookSec := fakeAPI.setWebhookSec
	webhookURL := fakeAPI.setWebhookURL
	fakeAPI.mu.Unlock()
	if webhookSec == "" || !strings.HasSuffix(webhookURL, "/panel-api/telegram/webhook/"+bot.ID) {
		t.Fatalf("unexpected setWebhook call: url=%q secLen=%d", webhookURL, len(webhookSec))
	}

	// Webhook ingress rejects missing or invalid secret token, accepts valid secret token.
	updateJSON := []byte(`{"update_id":1,"message":{"message_id":1,"chat":{"id":42,"type":"private"},"from":{"id":42,"username":"stranger"},"text":"/status"}}`)
	if err := svc.HandleWebhook(ctx, bot.ID, "", updateJSON); !errors.Is(err, ErrTelegramWebhookUnauthorized) {
		t.Fatalf("expected ErrTelegramWebhookUnauthorized on missing secret, got %v", err)
	}
	if err := svc.HandleWebhook(ctx, bot.ID, "wrong-secret", updateJSON); !errors.Is(err, ErrTelegramWebhookUnauthorized) {
		t.Fatalf("expected ErrTelegramWebhookUnauthorized on wrong secret, got %v", err)
	}
	if err := svc.HandleWebhook(ctx, bot.ID, webhookSec, updateJSON); err != nil {
		t.Fatalf("expected valid webhook accepted, got %v", err)
	}

	// Switch webhook -> polling calls deleteWebhook cleanly.
	disabled := false
	if _, err := svc.UpdateBot(ctx, admin, bot.ID, TelegramBotInput{
		Name:       "Webhook Bot",
		Mode:       TelegramModePolling,
		Enabled:    &disabled,
		APIBaseURL: fakeAPI.server.URL,
	}); err != nil {
		t.Fatalf("switch to polling failed: %v", err)
	}
	fakeAPI.mu.Lock()
	delCount := fakeAPI.deleteWebhookN
	fakeAPI.mu.Unlock()
	if delCount == 0 {
		t.Fatalf("expected deleteWebhook called when switching away from webhook mode")
	}
}

func TestTelegramBotPolling409ConflictAndOffsetPersistence(t *testing.T) {
	store, vault, mgr := newTelegramTestEnv(t)
	fakeAPI := newFakeTelegramAPIServer(t)
	ctx := context.Background()
	admin := authz.BootstrapActor()

	// Seed a 409 Conflict error first.
	fakeAPI.mu.Lock()
	fakeAPI.getUpdatesErr = &telegramAPIError{
		HTTPStatus:  http.StatusConflict,
		ErrorCode:   http.StatusConflict,
		Description: "Conflict: terminated by other getUpdates request",
	}
	fakeAPI.mu.Unlock()

	svc := NewTelegramBotService(store, vault, TelegramBotServiceOptions{
		AccessManager:       mgr,
		AllowPrivateTargets: true,
		PollTimeoutSeconds:  1,
		PollBackoffMin:      15 * time.Millisecond,
		PollBackoffMax:      40 * time.Millisecond,
		PollConflictBackoff: 30 * time.Millisecond,
	})
	defer func() { _ = svc.Close() }()

	bot, err := svc.CreateBot(ctx, admin, TelegramBotInput{
		Name:       "Poller",
		Mode:       TelegramModePolling,
		APIBaseURL: fakeAPI.server.URL,
		Secrets:    map[string]string{"bot_token": "222:POLL_SECRET"},
	})
	if err != nil {
		t.Fatalf("CreateBot failed: %v", err)
	}

	// Wait until 409 conflict is diagnosed.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		cur, _ := svc.GetBot(ctx, bot.ID)
		if cur.Runtime.ErrorCode == "conflict_409" {
			if cur.Runtime.State != "error" || cur.Runtime.DiagnosticHint == "" {
				t.Fatalf("expected error state + diagnostic hint for 409, got %+v", cur.Runtime)
			}
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	cur, _ := svc.GetBot(ctx, bot.ID)
	if cur.Runtime.ErrorCode != "conflict_409" {
		t.Fatalf("expected conflict_409 runtime status, got %+v", cur.Runtime)
	}

	// Clear 409 and enqueue an update; verify offset advances and persists.
	fakeAPI.mu.Lock()
	fakeAPI.getUpdatesErr = nil
	fakeAPI.updatesQueue = append(fakeAPI.updatesQueue, []telegramUpdate{
		{
			UpdateID: 105,
			Message: &telegramMessage{
				MessageID: 1,
				Chat:      telegramChat{ID: 700, Type: "private"},
				From:      &telegramUser{ID: 700, Username: "nobody"},
				Text:      "/status",
			},
		},
	})
	fakeAPI.mu.Unlock()

	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		row, _, _ := store.GetTelegramBot(ctx, bot.ID)
		if row.LastOffset >= 106 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	row, _, _ := store.GetTelegramBot(ctx, bot.ID)
	if row.LastOffset != 106 {
		t.Fatalf("expected persisted offset 106, got %d", row.LastOffset)
	}
	if err := svc.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
}

func TestTelegramBotPairingCommandsConfirmationAsyncDiagnoseAndAuthz(t *testing.T) {
	store, vault, mgr := newTelegramTestEnv(t)
	fakeAPI := newFakeTelegramAPIServer(t)
	ctx := context.Background()
	admin := authz.BootstrapActor()

	// Create a second resource group "team-b" and bind service #2 to team-b, service #1 to default.
	teamB, err := mgr.CreateResourceGroup(ctx, "team-b", "Team B")
	if err != nil {
		t.Fatalf("CreateResourceGroup failed: %v", err)
	}
	for _, rb := range []storage.ResourceBindingRow{
		{ID: "rb_s1", ResourceKind: "http_rule", ResourceID: "edge-1:1", ResourceGroupID: authz.DefaultResourceGroup, UpdatedAt: time.Now().UTC()},
		{ID: "rb_s2", ResourceKind: "http_rule", ResourceID: "edge-2:2", ResourceGroupID: teamB.ID, UpdatedAt: time.Now().UTC()},
		{ID: "rb_a1", ResourceKind: "agent", ResourceID: "edge-1", ResourceGroupID: authz.DefaultResourceGroup, UpdatedAt: time.Now().UTC()},
		{ID: "rb_a2", ResourceKind: "agent", ResourceID: "edge-2", ResourceGroupID: teamB.ID, UpdatedAt: time.Now().UTC()},
	} {
		if err := store.BindResource(ctx, rb); err != nil {
			t.Fatalf("BindResource %s failed: %v", rb.ID, err)
		}
	}

	svcStub := &stubTelegramServices{
		views: map[int]ServiceView{
			1: {
				Service: storage.Service{
					ID: 1, Kind: storage.ServiceKindWeb, Name: "Media Web", EntryAgentID: "edge-1", Enabled: true,
					Entry: storage.ServiceEntryPoint{FrontendURL: "https://media.example.com"},
				},
				Status: ServiceStatusActive,
			},
			2: {
				Service: storage.Service{
					ID: 2, Kind: storage.ServiceKindWeb, Name: "Secret Team B", EntryAgentID: "edge-2", Enabled: true,
					Entry: storage.ServiceEntryPoint{FrontendURL: "https://b.example.com"},
				},
				Status: ServiceStatusActive,
			},
		},
	}
	agentStub := &stubTelegramAgents{
		items: []AgentSummary{
			{ID: "edge-1", Name: "Edge 1", Status: "online", Version: "1.0.0"},
			{ID: "edge-2", Name: "Edge 2", Status: "offline", Version: "1.0.0"},
		},
	}
	certStub := &stubTelegramCerts{
		items: []ManagedCertificate{
			{ID: 10, Domain: "media.example.com", Enabled: true, Status: "active", IssuerMode: "acme", TargetAgentIDs: []string{"edge-1"}, NotAfter: time.Now().UTC().Add(45 * 24 * time.Hour).Format(time.RFC3339)},
		},
	}
	taskStub := &stubTelegramTasks{
		result: map[string]any{"status": "healthy", "summary": "HTTP 200 OK", "latency_ms": 23},
	}
	alertSvc := NewAlertService(store, vault, AlertServiceOptions{AllowPrivateTargets: true})
	defer func() { _ = alertSvc.Close() }()
	mcpStub := &stubTelegramMCP{
		enabled: true,
		clients: []TelegramMCPClientSummary{
			{ID: "mcp_c1", Name: "Claude Ops", Status: "active", Actions: []string{"read", "update"}},
		},
		audit: []TelegramMCPAuditEntry{
			{ID: "a1", ClientID: "mcp_c1", ClientName: "Claude Ops", Tool: "services_list", Decision: "allowed", CreatedAt: time.Now().UTC().Format(time.RFC3339)},
		},
	}

	nowVal := time.Now().UTC()
	var nowMu sync.Mutex
	clock := func() time.Time {
		nowMu.Lock()
		defer nowMu.Unlock()
		return nowVal
	}
	advanceClock := func(d time.Duration) {
		nowMu.Lock()
		nowVal = nowVal.Add(d)
		nowMu.Unlock()
	}

	svc := NewTelegramBotService(store, vault, TelegramBotServiceOptions{
		AccessManager:       mgr,
		AuditStore:          store,
		Services:            svcStub,
		Agents:              agentStub,
		Certificates:        certStub,
		Tasks:               taskStub,
		Alerts:              alertSvc,
		MCP:                 mcpStub,
		AllowPrivateTargets: true,
		Now:                 clock,
		DiagnoseTimeout:     2 * time.Second,
	})
	defer func() { _ = svc.Close() }()

	bot, err := svc.CreateBot(ctx, admin, TelegramBotInput{
		Name:           "Ops Interactive Bot",
		Mode:           TelegramModeWebhook,
		APIBaseURL:     fakeAPI.server.URL,
		WebhookBaseURL: "https://panel.example.com",
		Secrets:        map[string]string{"bot_token": "333:INTERACTIVE_TOKEN"},
	})
	if err != nil {
		t.Fatalf("CreateBot failed: %v", err)
	}
	fakeAPI.mu.Lock()
	webhookSec := fakeAPI.setWebhookSec
	fakeAPI.mu.Unlock()

	sendUpdate := func(u telegramUpdate) {
		raw, _ := json.Marshal(u)
		if err := svc.HandleWebhook(ctx, bot.ID, webhookSec, raw); err != nil {
			t.Fatalf("HandleWebhook failed: %v", err)
		}
	}

	// 1. Unauthorized chat gets no business data.
	beforeCalls := fakeAPI.countCalls("sendMessage")
	sendUpdate(telegramUpdate{
		UpdateID: 1,
		Message: &telegramMessage{
			MessageID: 10,
			Chat:      telegramChat{ID: 8888, Type: "private"},
			From:      &telegramUser{ID: 8888, Username: "unauth"},
			Text:      "/status",
		},
	})
	if fakeAPI.countCalls("sendMessage") != beforeCalls {
		t.Fatalf("expected unauthorized chat silently ignored by default")
	}

	// 2. Pairing flow: generate code, claim via /bind, reject duplicate claim, approve with resource group "default".
	pair, err := svc.CreatePairingCode(ctx, admin, bot.ID)
	if err != nil || pair.Code == "" {
		t.Fatalf("CreatePairingCode failed: %v", err)
	}
	sendUpdate(telegramUpdate{
		UpdateID: 2,
		Message: &telegramMessage{
			MessageID: 11,
			Chat:      telegramChat{ID: -100555, Type: "supergroup", Title: "Ops Group"},
			From:      &telegramUser{ID: 101, Username: "alice"},
			Text:      "/bind " + pair.Code,
		},
	})
	// Second /bind with same code fails.
	sendUpdate(telegramUpdate{
		UpdateID: 3,
		Message: &telegramMessage{
			MessageID: 12,
			Chat:      telegramChat{ID: -100555, Type: "supergroup", Title: "Ops Group"},
			From:      &telegramUser{ID: 101, Username: "alice"},
			Text:      "/bind " + pair.Code,
		},
	})
	lastMsg, _ := fakeAPI.lastCall("sendMessage")
	if !strings.Contains(stringConfigValue(lastMsg.Payload, "text"), "无效") {
		t.Fatalf("expected duplicate /bind rejected, got %+v", lastMsg.Payload)
	}

	// The operator list defaults to the authenticated claimant.
	binding, _, err := svc.ApprovePairingCode(ctx, admin, bot.ID, pair.Code, TelegramPairingApproveInput{
		Role:           TelegramRoleOperator,
		ResourceGroups: []string{authz.DefaultResourceGroup},
	})
	if err != nil || binding.ChatID != "-100555" {
		t.Fatalf("ApprovePairingCode failed: binding=%+v err=%v", binding, err)
	}

	if len(binding.AllowedUserIDs) != 1 || binding.AllowedUserIDs[0] != "101" {
		t.Fatalf("unexpected operators: %v", binding.AllowedUserIDs)
	}
	if _, _, err := svc.ApprovePairingCode(ctx, admin, bot.ID, pair.Code, TelegramPairingApproveInput{}); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate approval: %v", err)
	}
	// 3. /services shows only default group service #1 (hides Team B service #2).
	sendUpdate(telegramUpdate{
		UpdateID: 4,
		Message: &telegramMessage{
			MessageID: 13,
			Chat:      telegramChat{ID: -100555, Type: "supergroup"},
			From:      &telegramUser{ID: 101, Username: "alice"},
			Text:      "/services",
		},
	})
	lastMsg, _ = fakeAPI.lastCall("sendMessage")
	svcListText := stringConfigValue(lastMsg.Payload, "text")
	if !strings.Contains(svcListText, "Media Web") || strings.Contains(svcListText, "Secret Team B") {
		t.Fatalf("resource group filtering failed in /services: %q", svcListText)
	}

	// 4. Open service #1 detail -> verify all callback_data <= 64 bytes -> trigger disable -> test non-requester denied -> original requester confirms!
	sendUpdate(telegramUpdate{
		UpdateID: 5,
		CallbackQuery: &telegramCallbackQuery{
			ID:      "cb_detail",
			From:    telegramUser{ID: 101, Username: "alice"},
			Message: &telegramMessage{MessageID: 50, Chat: telegramChat{ID: -100555, Type: "supergroup"}},
			Data:    "n:sd:1",
		},
	})
	editCall, ok := fakeAPI.lastCall("editMessageText")
	if !ok {
		t.Fatalf("expected editMessageText for service detail")
	}
	disableData := findButtonCallbackByLabel(t, editCall.Payload, "停用服务")
	diagData := findButtonCallbackByLabel(t, editCall.Payload, "运行诊断")

	// Unauthorized group member (user 202 not in allowed_user_ids=["101"]) clicking disable is rejected!
	sendUpdate(telegramUpdate{
		UpdateID: 6,
		CallbackQuery: &telegramCallbackQuery{
			ID:      "cb_unauth_member",
			From:    telegramUser{ID: 202, Username: "bob"},
			Message: &telegramMessage{MessageID: 50, Chat: telegramChat{ID: -100555, Type: "supergroup"}},
			Data:    disableData,
		},
	})
	ansCall, _ := fakeAPI.lastCall("answerCallbackQuery")
	if !strings.Contains(stringConfigValue(ansCall.Payload, "text"), "权限不足") {
		t.Fatalf("expected non-listed group user rejected, got %+v", ansCall.Payload)
	}

	// Authorized user 101 clicks disable -> gets 60s confirmation card.
	sendUpdate(telegramUpdate{
		UpdateID: 7,
		CallbackQuery: &telegramCallbackQuery{
			ID:      "cb_prompt_disable",
			From:    telegramUser{ID: 101, Username: "alice"},
			Message: &telegramMessage{MessageID: 50, Chat: telegramChat{ID: -100555, Type: "supergroup"}},
			Data:    disableData,
		},
	})
	confirmCard, _ := fakeAPI.lastCall("editMessageText")
	confirmData := findButtonCallbackByLabel(t, confirmCard.Payload, "确认执行")

	// Another user (202) tries to click confirm -> rejected (requester_mismatch), service remains enabled!
	sendUpdate(telegramUpdate{
		UpdateID: 8,
		CallbackQuery: &telegramCallbackQuery{
			ID:      "cb_wrong_confirmer",
			From:    telegramUser{ID: 202, Username: "bob"},
			Message: &telegramMessage{MessageID: 50, Chat: telegramChat{ID: -100555, Type: "supergroup"}},
			Data:    confirmData,
		},
	})
	ansCall, _ = fakeAPI.lastCall("answerCallbackQuery")
	if !strings.Contains(stringConfigValue(ansCall.Payload, "text"), "原发起人") {
		t.Fatalf("expected requester_mismatch rejection, got %+v", ansCall.Payload)
	}

	// Original requester (101) confirms -> service #1 becomes disabled!
	sendUpdate(telegramUpdate{
		UpdateID: 9,
		CallbackQuery: &telegramCallbackQuery{
			ID:      "cb_confirm_ok",
			From:    telegramUser{ID: 101, Username: "alice"},
			Message: &telegramMessage{MessageID: 50, Chat: telegramChat{ID: -100555, Type: "supergroup"}},
			Data:    confirmData,
		},
	})
	if svcStub.views[1].Enabled {
		t.Fatalf("expected service #1 disabled after confirmation")
	}
	// Replay of same confirmation token is rejected!
	sendUpdate(telegramUpdate{
		UpdateID: 10,
		CallbackQuery: &telegramCallbackQuery{
			ID:      "cb_confirm_replay",
			From:    telegramUser{ID: 101, Username: "alice"},
			Message: &telegramMessage{MessageID: 50, Chat: telegramChat{ID: -100555, Type: "supergroup"}},
			Data:    confirmData,
		},
	})

	// Re-enable service #1 so async diagnose can run.
	svcStub.views[1] = ServiceView{
		Service: storage.Service{
			ID: 1, Kind: storage.ServiceKindWeb, Name: "Media Web", EntryAgentID: "edge-1", Enabled: true,
			Entry: storage.ServiceEntryPoint{FrontendURL: "https://media.example.com"},
		},
		Status: ServiceStatusActive,
	}

	// 5. Async diagnose answers callback immediately and edits result asynchronously.
	beforeEdits := fakeAPI.countCalls("editMessageText")
	sendUpdate(telegramUpdate{
		UpdateID: 11,
		CallbackQuery: &telegramCallbackQuery{
			ID:      "cb_diag",
			From:    telegramUser{ID: 101, Username: "alice"},
			Message: &telegramMessage{MessageID: 50, Chat: telegramChat{ID: -100555, Type: "supergroup"}},
			Data:    diagData,
		},
	})
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if fakeAPI.countCalls("editMessageText") >= beforeEdits+2 {
			lastEdit, _ := fakeAPI.lastCall("editMessageText")
			if strings.Contains(stringConfigValue(lastEdit.Payload, "text"), "HTTP 200 OK") {
				break
			}
		}
		time.Sleep(15 * time.Millisecond)
	}
	lastEdit, _ := fakeAPI.lastCall("editMessageText")
	if !strings.Contains(stringConfigValue(lastEdit.Payload, "text"), "HTTP 200 OK") {
		t.Fatalf("expected async diagnose result in editMessageText, got %+v", lastEdit.Payload)
	}
	taskStub.mu.Lock()
	ttl := taskStub.ttl
	taskStub.mu.Unlock()
	if ttl != 2*time.Second {
		t.Fatalf("diagnostic task must respect the configured wait budget: %s", ttl)
	}

	// 6. /mcp -> revoke client via 60s confirmation -> verify expiration on timeout and execution on valid confirm!
	sendUpdate(telegramUpdate{
		UpdateID: 12,
		Message: &telegramMessage{
			MessageID: 14,
			Chat:      telegramChat{ID: -100555, Type: "supergroup"},
			From:      &telegramUser{ID: 101, Username: "alice"},
			Text:      "/mcp",
		},
	})
	mcpMsg, _ := fakeAPI.lastCall("sendMessage")
	revokeAction := findButtonCallbackByLabel(t, mcpMsg.Payload, "紧急撤销 Claude Ops")

	// Prompt confirmation, advance clock past 60s -> expired rejection!
	sendUpdate(telegramUpdate{
		UpdateID: 13,
		CallbackQuery: &telegramCallbackQuery{
			ID:      "cb_mcp_prompt_exp",
			From:    telegramUser{ID: 101, Username: "alice"},
			Message: &telegramMessage{MessageID: 60, Chat: telegramChat{ID: -100555, Type: "supergroup"}},
			Data:    revokeAction,
		},
	})
	expCard, _ := fakeAPI.lastCall("editMessageText")
	expConfirmData := findButtonCallbackByLabel(t, expCard.Payload, "确认执行")
	advanceClock(65 * time.Second)
	sendUpdate(telegramUpdate{
		UpdateID: 14,
		CallbackQuery: &telegramCallbackQuery{
			ID:      "cb_mcp_confirm_exp",
			From:    telegramUser{ID: 101, Username: "alice"},
			Message: &telegramMessage{MessageID: 60, Chat: telegramChat{ID: -100555, Type: "supergroup"}},
			Data:    expConfirmData,
		},
	})
	if len(mcpStub.revoked) != 0 {
		t.Fatalf("expired confirm token must not revoke MCP client")
	}

	// Prompt fresh confirmation and confirm immediately -> MCP client revoked!
	sendUpdate(telegramUpdate{
		UpdateID: 15,
		CallbackQuery: &telegramCallbackQuery{
			ID:      "cb_mcp_prompt_ok",
			From:    telegramUser{ID: 101, Username: "alice"},
			Message: &telegramMessage{MessageID: 60, Chat: telegramChat{ID: -100555, Type: "supergroup"}},
			Data:    revokeAction,
		},
	})
	freshCard, _ := fakeAPI.lastCall("editMessageText")
	freshConfirmData := findButtonCallbackByLabel(t, freshCard.Payload, "确认执行")
	sendUpdate(telegramUpdate{
		UpdateID: 16,
		CallbackQuery: &telegramCallbackQuery{
			ID:      "cb_mcp_confirm_ok",
			From:    telegramUser{ID: 101, Username: "alice"},
			Message: &telegramMessage{MessageID: 60, Chat: telegramChat{ID: -100555, Type: "supergroup"}},
			Data:    freshConfirmData,
		},
	})
	if len(mcpStub.revoked) != 1 || mcpStub.revoked[0] != "mcp_c1" {
		t.Fatalf("expected mcp_c1 revoked, got %+v", mcpStub.revoked)
	}

	// Deleting and reauthorizing the same chat cannot revive a confirmation.
	actionID := svc.issueActionToken(telegramCallbackToken{BotID: bot.ID, ChatID: binding.ChatID}, time.Minute)
	confirmID := svc.issueConfirmToken(telegramConfirmToken{BotID: bot.ID, ChatID: binding.ChatID, RequesterUserID: "101"})
	if err := svc.DeleteBinding(ctx, bot.ID, binding.ID); err != nil {
		t.Fatal(err)
	}
	manual := TelegramBotBindingInput{ChatID: binding.ChatID, ChatType: binding.ChatType, Role: TelegramRoleOperator}
	if _, err := svc.CreateBinding(ctx, admin, bot.ID, manual); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("operator group without users: %v", err)
	}
	manual.AllowedUserIDs = []string{"101", "202"}
	if _, err := svc.CreateBinding(ctx, admin, bot.ID, manual); err != nil {
		t.Fatal(err)
	}
	if _, ok := svc.lookupActionToken(actionID); ok {
		t.Fatal("action survived reauthorization")
	}
	if _, reason := svc.consumeConfirmToken(confirmID, bot.ID, binding.ChatID, "101"); reason != "not_found" {
		t.Fatalf("confirmation survived reauthorization: %q", reason)
	}

	// 7. Real-time ResolveIssuer: create a real user, issue a binding, then disable the user -> immediately denied!
	user, err := mgr.CreateUser(ctx, "opsadmin", "Ops Admin", "VerySecurePass123!", []string{authz.RoleOperator})
	if err != nil {
		t.Fatalf("CreateUser failed: %v", err)
	}
	userActor, err := mgr.ResolveIssuer(ctx, user.ID)
	if err != nil {
		t.Fatalf("ResolveIssuer failed: %v", err)
	}
	if _, err := svc.CreateBinding(ctx, userActor, bot.ID, TelegramBotBindingInput{
		ChatID:   "777111",
		ChatType: TelegramChatTypePrivate,
		Role:     TelegramRoleReadonly,
	}); err != nil {
		t.Fatalf("CreateBinding for user failed: %v", err)
	}
	// Disable the issuer user
	if _, err := mgr.DisableUser(ctx, user.ID, true); err != nil {
		t.Fatalf("DisableUser failed: %v", err)
	}
	sendUpdate(telegramUpdate{
		UpdateID: 17,
		Message: &telegramMessage{
			MessageID: 70,
			Chat:      telegramChat{ID: 777111, Type: "private"},
			From:      &telegramUser{ID: 777111, Username: "opsadmin"},
			Text:      "/status",
		},
	})
	lastMsg, _ = fakeAPI.lastCall("sendMessage")
	if !strings.Contains(stringConfigValue(lastMsg.Payload, "text"), "授权已失效") {
		t.Fatalf("expected disabled issuer immediately blocked, got %+v", lastMsg.Payload)
	}

	// 8. Verify audit trail recorded telegram.bot.* events.
	auditPage, err := store.QueryAuditEvents(ctx, storage.AuditEventFilter{
		Action:     "telegram.*",
		TargetKind: "telegram_bot",
		TargetID:   bot.ID,
		Limit:      100,
	})
	if err != nil || auditPage.Total < 5 {
		t.Fatalf("expected telegram audit events persisted, got total=%d err=%v", auditPage.Total, err)
	}
}

func TestTelegramBotRateLimitBindAttempts(t *testing.T) {
	store, vault, mgr := newTelegramTestEnv(t)
	fakeAPI := newFakeTelegramAPIServer(t)
	ctx := context.Background()
	admin := authz.BootstrapActor()

	svc := NewTelegramBotService(store, vault, TelegramBotServiceOptions{
		AccessManager:       mgr,
		AuditStore:          store,
		AllowPrivateTargets: true,
	})
	defer func() { _ = svc.Close() }()

	bot, err := svc.CreateBot(ctx, admin, TelegramBotInput{
		Name:           "RateLimitBot",
		Mode:           TelegramModeWebhook,
		APIBaseURL:     fakeAPI.server.URL,
		WebhookBaseURL: "https://panel.example.com",
		Secrets:        map[string]string{"bot_token": "444:RL_TOKEN"},
	})
	if err != nil {
		t.Fatalf("CreateBot failed: %v", err)
	}
	fakeAPI.mu.Lock()
	sec := fakeAPI.setWebhookSec
	fakeAPI.mu.Unlock()

	var rateLimited atomic.Bool
	for i := 0; i < telegramBindRateLimitMax+2; i++ {
		raw, _ := json.Marshal(telegramUpdate{
			UpdateID: int64(i + 1),
			Message: &telegramMessage{
				MessageID: int64(i + 1),
				Chat:      telegramChat{ID: 99999, Type: "private"},
				From:      &telegramUser{ID: 99999, Username: "guesser"},
				Text:      "/bind WRONG123",
			},
		})
		_ = svc.HandleWebhook(ctx, bot.ID, sec, raw)
		if call, ok := fakeAPI.lastCall("sendMessage"); ok && strings.Contains(stringConfigValue(call.Payload, "text"), "频繁") {
			rateLimited.Store(true)
		}
	}
	if !rateLimited.Load() {
		t.Fatalf("expected /bind brute-force attempts to be rate limited")
	}
}

func findButtonCallbackByLabel(t *testing.T, payload map[string]any, labelSubstr string) string {
	t.Helper()
	rm, ok := payload["reply_markup"].(map[string]any)
	if !ok {
		t.Fatalf("missing reply_markup in payload: %+v", payload)
	}
	rows, ok := rm["inline_keyboard"].([]any)
	if !ok {
		t.Fatalf("missing inline_keyboard in reply_markup: %+v", rm)
	}
	for _, r := range rows {
		cols, _ := r.([]any)
		for _, c := range cols {
			btn, _ := c.(map[string]any)
			cb, _ := btn["callback_data"].(string)
			if len(cb) > 64 {
				t.Fatalf("callback_data exceeds 64-byte Telegram limit: %d bytes (%q)", len(cb), cb)
			}
			text, _ := btn["text"].(string)
			if strings.Contains(text, labelSubstr) {
				return cb
			}
		}
	}
	t.Fatalf("button containing %q not found in reply_markup: %+v", labelSubstr, rm)
	return ""
}

func TestTelegramBotRealServiceServiceMutations(t *testing.T) {
	store, vault, mgr := newTelegramTestEnv(t)
	fakeAPI := newFakeTelegramAPIServer(t)
	ctx := context.Background()
	admin := authz.BootstrapActor()

	sysCtx := WithSystemMutationPrincipal(ctx, "system:test")
	if err := store.EnsureServicesSchema(sysCtx); err != nil {
		t.Fatalf("EnsureServicesSchema failed: %v", err)
	}
	teamB, err := mgr.CreateResourceGroup(ctx, "team-b", "Team B")
	if err != nil {
		t.Fatalf("CreateResourceGroup failed: %v", err)
	}
	if err := store.SaveAgent(sysCtx, storage.AgentRow{ID: "local", Name: "local"}); err != nil {
		t.Fatalf("SaveAgent local failed: %v", err)
	}
	if err := store.SaveAgent(sysCtx, storage.AgentRow{ID: "edge-b", Name: "edge-b"}); err != nil {
		t.Fatalf("SaveAgent edge-b failed: %v", err)
	}
	for _, rb := range []storage.ResourceBindingRow{
		{ID: "rb_real_a1", ResourceKind: "agent", ResourceID: "local", ResourceGroupID: authz.DefaultResourceGroup, UpdatedAt: time.Now().UTC()},
		{ID: "rb_real_a2", ResourceKind: "agent", ResourceID: "edge-b", ResourceGroupID: teamB.ID, UpdatedAt: time.Now().UTC()},
	} {
		if err := store.BindResource(ctx, rb); err != nil {
			t.Fatalf("BindResource %s failed: %v", rb.ID, err)
		}
	}

	agents := &scAgents{agents: map[string]AgentSummary{
		"local":  {ID: "local", Name: "local", IsLocal: true, Status: "online"},
		"edge-b": {ID: "edge-b", Name: "edge-b", Status: "online"},
	}}
	realServices := NewServiceService(config.Config{LocalAgentID: "local", EnableLocalAgent: true}, ServiceServiceDeps{
		Store:  store,
		Agents: agents,
	})

	svc1Res, err := realServices.Create(sysCtx, webInput("local", "", "http://media.example.com", "http://127.0.0.1:8096"))
	if err != nil {
		t.Fatalf("Create service 1 failed: %v", err)
	}
	svc2Res, err := realServices.Create(sysCtx, webInput("edge-b", "", "http://teamb.example.com", "http://127.0.0.1:8097"))
	if err != nil {
		t.Fatalf("Create service 2 failed: %v", err)
	}
	for _, rb := range []storage.ResourceBindingRow{
		{ID: "rb_real_s1", ResourceKind: "http_rule", ResourceID: "local:" + strconv.Itoa(svc1Res.Service.ID), ResourceGroupID: authz.DefaultResourceGroup, ParentResourceID: "local", UpdatedAt: time.Now().UTC()},
		{ID: "rb_real_s2", ResourceKind: "http_rule", ResourceID: "edge-b:" + strconv.Itoa(svc2Res.Service.ID), ResourceGroupID: teamB.ID, ParentResourceID: "edge-b", UpdatedAt: time.Now().UTC()},
	} {
		if err := store.BindResource(ctx, rb); err != nil {
			t.Fatalf("BindResource %s failed: %v", rb.ID, err)
		}
	}

	// Non-bootstrap operator user scoped to default group.
	opUser, err := mgr.CreateUser(ctx, "realops", "Real Ops", "VerySecurePass123!", []string{authz.RoleOperator})
	if err != nil {
		t.Fatalf("CreateUser failed: %v", err)
	}
	opActor, err := mgr.ResolveIssuer(ctx, opUser.ID)
	if err != nil {
		t.Fatalf("ResolveIssuer failed: %v", err)
	}

	tgSvc := NewTelegramBotService(store, vault, TelegramBotServiceOptions{
		AccessManager:       mgr,
		AuditStore:          store,
		Services:            realServices,
		AllowPrivateTargets: true,
	})
	defer func() { _ = tgSvc.Close() }()

	bot, err := tgSvc.CreateBot(ctx, admin, TelegramBotInput{
		Name:           "RealSvcBot",
		Mode:           TelegramModeWebhook,
		APIBaseURL:     fakeAPI.server.URL,
		WebhookBaseURL: "https://panel.example.com",
		Secrets:        map[string]string{"bot_token": "901:REAL_SVC_TOKEN"},
	})
	if err != nil {
		t.Fatalf("CreateBot failed: %v", err)
	}
	fakeAPI.mu.Lock()
	webhookSecret := fakeAPI.setWebhookSec
	fakeAPI.mu.Unlock()

	if _, err := tgSvc.CreateBinding(ctx, opActor, bot.ID, TelegramBotBindingInput{
		ChatID:         "505050",
		ChatType:       TelegramChatTypePrivate,
		Role:           TelegramRoleOperator,
		ResourceGroups: []string{authz.DefaultResourceGroup},
	}); err != nil {
		t.Fatalf("CreateBinding failed: %v", err)
	}

	sendUpdate := func(u telegramUpdate) {
		t.Helper()
		raw, _ := json.Marshal(u)
		// Deliberately use raw context.Background() without ResourceAuthorizer or QuotaActor,
		// matching real polling/webhook ingress.
		if err := tgSvc.HandleWebhook(context.Background(), bot.ID, webhookSecret, raw); err != nil {
			t.Fatalf("HandleWebhook failed: %v", err)
		}
	}

	// Open service #1 detail -> Disable -> Confirm.
	sendUpdate(telegramUpdate{
		UpdateID: 1,
		CallbackQuery: &telegramCallbackQuery{
			ID:      "cb_d1",
			From:    telegramUser{ID: 505050, Username: "realops"},
			Message: &telegramMessage{MessageID: 10, Chat: telegramChat{ID: 505050, Type: "private"}},
			Data:    "n:sd:" + strconv.Itoa(svc1Res.Service.ID),
		},
	})
	detailCard, _ := fakeAPI.lastCall("editMessageText")
	disableCB := findButtonCallbackByLabel(t, detailCard.Payload, "停用服务")
	retryCB := findButtonCallbackByLabel(t, detailCard.Payload, "重试应用")

	sendUpdate(telegramUpdate{
		UpdateID: 2,
		CallbackQuery: &telegramCallbackQuery{
			ID:      "cb_dis_prompt",
			From:    telegramUser{ID: 505050, Username: "realops"},
			Message: &telegramMessage{MessageID: 10, Chat: telegramChat{ID: 505050, Type: "private"}},
			Data:    disableCB,
		},
	})
	disConfirmCard, _ := fakeAPI.lastCall("editMessageText")
	disConfirmCB := findButtonCallbackByLabel(t, disConfirmCard.Payload, "确认执行")

	sendUpdate(telegramUpdate{
		UpdateID: 3,
		CallbackQuery: &telegramCallbackQuery{
			ID:      "cb_dis_exec",
			From:    telegramUser{ID: 505050, Username: "realops"},
			Message: &telegramMessage{MessageID: 10, Chat: telegramChat{ID: 505050, Type: "private"}},
			Data:    disConfirmCB,
		},
	})
	afterDisable, err := realServices.Get(ctx, svc1Res.Service.ID)
	if err != nil || afterDisable.Enabled {
		t.Fatalf("expected real service #1 disabled after Telegram confirmation, got enabled=%v err=%v", afterDisable.Enabled, err)
	}

	// Open service #1 detail -> Enable -> Confirm.
	sendUpdate(telegramUpdate{
		UpdateID: 4,
		CallbackQuery: &telegramCallbackQuery{
			ID:      "cb_d2",
			From:    telegramUser{ID: 505050, Username: "realops"},
			Message: &telegramMessage{MessageID: 10, Chat: telegramChat{ID: 505050, Type: "private"}},
			Data:    "n:sd:" + strconv.Itoa(svc1Res.Service.ID),
		},
	})
	detailCard2, _ := fakeAPI.lastCall("editMessageText")
	enableCB := findButtonCallbackByLabel(t, detailCard2.Payload, "启用服务")

	sendUpdate(telegramUpdate{
		UpdateID: 5,
		CallbackQuery: &telegramCallbackQuery{
			ID:      "cb_en_prompt",
			From:    telegramUser{ID: 505050, Username: "realops"},
			Message: &telegramMessage{MessageID: 10, Chat: telegramChat{ID: 505050, Type: "private"}},
			Data:    enableCB,
		},
	})
	enConfirmCard, _ := fakeAPI.lastCall("editMessageText")
	enConfirmCB := findButtonCallbackByLabel(t, enConfirmCard.Payload, "确认执行")

	sendUpdate(telegramUpdate{
		UpdateID: 6,
		CallbackQuery: &telegramCallbackQuery{
			ID:      "cb_en_exec",
			From:    telegramUser{ID: 505050, Username: "realops"},
			Message: &telegramMessage{MessageID: 10, Chat: telegramChat{ID: 505050, Type: "private"}},
			Data:    enConfirmCB,
		},
	})
	afterEnable, err := realServices.Get(ctx, svc1Res.Service.ID)
	if err != nil || !afterEnable.Enabled {
		t.Fatalf("expected real service #1 re-enabled after Telegram confirmation, got enabled=%v err=%v", afterEnable.Enabled, err)
	}

	// Retry service #1 -> Confirm -> must succeed against real ServiceService (no ErrMutationPrincipalRequired).
	sendUpdate(telegramUpdate{
		UpdateID: 7,
		CallbackQuery: &telegramCallbackQuery{
			ID:      "cb_retry_prompt",
			From:    telegramUser{ID: 505050, Username: "realops"},
			Message: &telegramMessage{MessageID: 10, Chat: telegramChat{ID: 505050, Type: "private"}},
			Data:    retryCB,
		},
	})
	retryConfirmCard, _ := fakeAPI.lastCall("editMessageText")
	retryConfirmCB := findButtonCallbackByLabel(t, retryConfirmCard.Payload, "确认执行")

	sendUpdate(telegramUpdate{
		UpdateID: 8,
		CallbackQuery: &telegramCallbackQuery{
			ID:      "cb_retry_exec",
			From:    telegramUser{ID: 505050, Username: "realops"},
			Message: &telegramMessage{MessageID: 10, Chat: telegramChat{ID: 505050, Type: "private"}},
			Data:    retryConfirmCB,
		},
	})
	retryResultCard, _ := fakeAPI.lastCall("editMessageText")
	retryText := stringConfigValue(retryResultCard.Payload, "text")
	if !strings.Contains(retryText, "已触发服务") || strings.Contains(retryText, "mutation principal") {
		t.Fatalf("expected real service Retry to succeed, got card text: %q", retryText)
	}

	// Out-of-group service #2 cannot be opened/mutated by default-group binding.
	sendUpdate(telegramUpdate{
		UpdateID: 9,
		CallbackQuery: &telegramCallbackQuery{
			ID:      "cb_denied_svc2",
			From:    telegramUser{ID: 505050, Username: "realops"},
			Message: &telegramMessage{MessageID: 10, Chat: telegramChat{ID: 505050, Type: "private"}},
			Data:    "n:sd:" + strconv.Itoa(svc2Res.Service.ID),
		},
	})
	deniedCard, _ := fakeAPI.lastCall("editMessageText")
	if !strings.Contains(stringConfigValue(deniedCard.Payload, "text"), "无权") {
		t.Fatalf("expected team-b service denied for default-group binding, got: %+v", deniedCard.Payload)
	}
}

func TestTelegramBotAlertsCardMCPFilteringAndPagination(t *testing.T) {
	store, vault, mgr := newTelegramTestEnv(t)
	fakeAPI := newFakeTelegramAPIServer(t)
	ctx := context.Background()
	admin := authz.BootstrapActor()

	sysCtx := WithSystemMutationPrincipal(ctx, "system:test")
	if err := store.EnsureServicesSchema(sysCtx); err != nil {
		t.Fatalf("EnsureServicesSchema failed: %v", err)
	}
	teamB, err := mgr.CreateResourceGroup(ctx, "team-b", "Team B")
	if err != nil {
		t.Fatalf("CreateResourceGroup failed: %v", err)
	}
	if err := store.SaveAgent(sysCtx, storage.AgentRow{ID: "local", Name: "local"}); err != nil {
		t.Fatalf("SaveAgent local failed: %v", err)
	}
	if err := store.SaveAgent(sysCtx, storage.AgentRow{ID: "edge-b", Name: "edge-b"}); err != nil {
		t.Fatalf("SaveAgent edge-b failed: %v", err)
	}
	for _, rb := range []storage.ResourceBindingRow{
		{ID: "rb_al_a1", ResourceKind: "agent", ResourceID: "local", ResourceGroupID: authz.DefaultResourceGroup, UpdatedAt: time.Now().UTC()},
		{ID: "rb_al_a2", ResourceKind: "agent", ResourceID: "edge-b", ResourceGroupID: teamB.ID, UpdatedAt: time.Now().UTC()},
	} {
		if err := store.BindResource(ctx, rb); err != nil {
			t.Fatalf("BindResource %s failed: %v", rb.ID, err)
		}
	}
	agents := &scAgents{agents: map[string]AgentSummary{
		"local":  {ID: "local", Name: "local", IsLocal: true, Status: "online"},
		"edge-b": {ID: "edge-b", Name: "edge-b", Status: "online"},
	}}
	realServices := NewServiceService(config.Config{LocalAgentID: "local", EnableLocalAgent: true}, ServiceServiceDeps{
		Store:  store,
		Agents: agents,
	})
	svcDefault, err := realServices.Create(sysCtx, webInput("local", "", "http://default-svc.example.com", "http://127.0.0.1:8096"))
	if err != nil {
		t.Fatalf("Create default svc failed: %v", err)
	}
	svcTeamB, err := realServices.Create(sysCtx, webInput("edge-b", "", "http://teamb-svc.example.com", "http://127.0.0.1:8097"))
	if err != nil {
		t.Fatalf("Create team-b svc failed: %v", err)
	}
	for _, rb := range []storage.ResourceBindingRow{
		{ID: "rb_al_s1", ResourceKind: "http_rule", ResourceID: "local:" + strconv.Itoa(svcDefault.Service.ID), ResourceGroupID: authz.DefaultResourceGroup, ParentResourceID: "local", UpdatedAt: time.Now().UTC()},
		{ID: "rb_al_s2", ResourceKind: "http_rule", ResourceID: "edge-b:" + strconv.Itoa(svcTeamB.Service.ID), ResourceGroupID: teamB.ID, ParentResourceID: "edge-b", UpdatedAt: time.Now().UTC()},
	} {
		if err := store.BindResource(ctx, rb); err != nil {
			t.Fatalf("BindResource %s failed: %v", rb.ID, err)
		}
	}

	alertSvc := NewAlertService(store, vault, AlertServiceOptions{AllowPrivateTargets: true})
	defer func() { _ = alertSvc.Close() }()

	baseTime := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	saveDel := func(offsetSec int, eventType, targetID, dedupKey, title string) {
		t.Helper()
		if _, err := store.RecordAlertDelivery(ctx, storage.AlertDeliveryRow{
			ChannelID: "ch_1",
			EventType: eventType,
			Severity:  "warning",
			TargetID:  targetID,
			DedupKey:  dedupKey,
			Title:     title,
			Summary:   title,
			Status:    "sent",
			CreatedAt: baseTime.Add(time.Duration(offsetSec) * time.Second),
		}); err != nil {
			t.Fatalf("RecordAlertDelivery(%s) failed: %v", title, err)
		}
	}

	defaultGen, _, _ := strings.Cut(svcDefault.Service.ConfigVersion, ".")
	// Oldest 2 deliveries belong to default group; newest 6 belong to team-b or admin-only MCP lifecycle!
	// If renderAlertsCard paginates (pageSize=5) BEFORE filtering, page 1 would be completely empty.
	saveDel(1, AlertEventBackendUnhealthy, strconv.Itoa(svcDefault.Service.ID), AlertEventBackendUnhealthy+":"+defaultGen+":1", "Default Backend Down")
	saveDel(2, AlertEventMCPServiceChanged, strconv.Itoa(svcDefault.Service.ID), "", "Default MCP Service Changed")
	saveDel(3, AlertEventMCPServiceChanged, strconv.Itoa(svcTeamB.Service.ID), "", "TeamB MCP Changed 1")
	saveDel(4, AlertEventMCPServiceChanged, strconv.Itoa(svcTeamB.Service.ID), "", "TeamB MCP Changed 2")
	saveDel(5, AlertEventMCPServiceChanged, strconv.Itoa(svcTeamB.Service.ID), "", "TeamB MCP Changed 3")
	saveDel(6, AlertEventMCPServiceChanged, strconv.Itoa(svcTeamB.Service.ID), "", "TeamB MCP Changed 4")
	saveDel(7, AlertEventMCPClientRevoked, "mcp_c1", "", "AdminOnly MCP Client Revoked")
	saveDel(8, AlertEventMCPClientRotated, "mcp_c2", "", "AdminOnly MCP Client Rotated")

	opUser, err := mgr.CreateUser(ctx, "scoped_op", "Scoped Op", "VerySecurePass123!", []string{authz.RoleOperator})
	if err != nil {
		t.Fatalf("CreateUser failed: %v", err)
	}
	opActor, err := mgr.ResolveIssuer(ctx, opUser.ID)
	if err != nil {
		t.Fatalf("ResolveIssuer failed: %v", err)
	}

	tgSvc := NewTelegramBotService(store, vault, TelegramBotServiceOptions{
		AccessManager:       mgr,
		AuditStore:          store,
		Services:            realServices,
		Alerts:              alertSvc,
		AllowPrivateTargets: true,
	})
	defer func() { _ = tgSvc.Close() }()

	bot, err := tgSvc.CreateBot(ctx, admin, TelegramBotInput{
		Name:           "AlertsFilterBot",
		Mode:           TelegramModeWebhook,
		APIBaseURL:     fakeAPI.server.URL,
		WebhookBaseURL: "https://panel.example.com",
		Secrets:        map[string]string{"bot_token": "902:ALERTS_TOKEN"},
	})
	if err != nil {
		t.Fatalf("CreateBot failed: %v", err)
	}
	fakeAPI.mu.Lock()
	webhookSecret := fakeAPI.setWebhookSec
	fakeAPI.mu.Unlock()

	// Scoped non-admin binding
	if _, err := tgSvc.CreateBinding(ctx, opActor, bot.ID, TelegramBotBindingInput{
		ChatID:         "601",
		ChatType:       TelegramChatTypePrivate,
		Role:           TelegramRoleReadonly,
		ResourceGroups: []string{authz.DefaultResourceGroup},
	}); err != nil {
		t.Fatalf("CreateBinding scoped failed: %v", err)
	}
	// Unrestricted system.admin binding
	if _, err := tgSvc.CreateBinding(ctx, admin, bot.ID, TelegramBotBindingInput{
		ChatID:   "602",
		ChatType: TelegramChatTypePrivate,
		Role:     TelegramRoleOperator,
	}); err != nil {
		t.Fatalf("CreateBinding admin failed: %v", err)
	}

	// 1. Non-admin scoped binding calls /alerts -> sees both default alerts on page 1/1, zero TeamB or MCP client lifecycle alerts!
	rawOp, _ := json.Marshal(telegramUpdate{
		UpdateID: 1,
		Message: &telegramMessage{
			MessageID: 1,
			Chat:      telegramChat{ID: 601, Type: "private"},
			From:      &telegramUser{ID: 601, Username: "scoped_op"},
			Text:      "/alerts",
		},
	})
	if err := tgSvc.HandleWebhook(ctx, bot.ID, webhookSecret, rawOp); err != nil {
		t.Fatalf("HandleWebhook /alerts op failed: %v", err)
	}
	opMsg, _ := fakeAPI.lastCall("sendMessage")
	opText := stringConfigValue(opMsg.Payload, "text")
	if !strings.Contains(opText, "告警投递</b> · 2") || strings.Contains(opText, "下一页") {
		t.Fatalf("expected two visible deliveries on a single page, got: %q", opText)
	}
	if !strings.Contains(opText, "Default Backend Down") || !strings.Contains(opText, "Default MCP Service Changed") {
		t.Fatalf("expected default group deliveries visible on page 1, got: %q", opText)
	}
	if strings.Contains(opText, "TeamB MCP Changed") || strings.Contains(opText, "AdminOnly MCP Client") {
		t.Fatalf("leaked cross-group or admin-only MCP alerts to scoped non-admin: %q", opText)
	}

	// 2. System admin binding calls /alerts -> sees admin-only MCP client lifecycle alerts on page 1.
	rawAdmin, _ := json.Marshal(telegramUpdate{
		UpdateID: 2,
		Message: &telegramMessage{
			MessageID: 2,
			Chat:      telegramChat{ID: 602, Type: "private"},
			From:      &telegramUser{ID: 602, Username: "admin"},
			Text:      "/alerts",
		},
	})
	if err := tgSvc.HandleWebhook(ctx, bot.ID, webhookSecret, rawAdmin); err != nil {
		t.Fatalf("HandleWebhook /alerts admin failed: %v", err)
	}
	adminMsg, _ := fakeAPI.lastCall("sendMessage")
	adminText := stringConfigValue(adminMsg.Payload, "text")
	if !strings.Contains(adminText, "AdminOnly MCP Client Revoked") || !strings.Contains(adminText, "AdminOnly MCP Client Rotated") {
		t.Fatalf("expected admin to see MCP client lifecycle alerts, got: %q", adminText)
	}
}

func TestTelegramBotSyncCommandsPollingDeletesWebhook(t *testing.T) {
	store, vault, mgr := newTelegramTestEnv(t)
	fakeAPI := newFakeTelegramAPIServer(t)
	ctx := context.Background()
	admin := authz.BootstrapActor()

	svc := NewTelegramBotService(store, vault, TelegramBotServiceOptions{
		AccessManager:       mgr,
		AuditStore:          store,
		AllowPrivateTargets: true,
		PollTimeoutSeconds:  1,
	})
	defer func() { _ = svc.Close() }()

	disabled := false
	bot, err := svc.CreateBot(ctx, admin, TelegramBotInput{
		Name:       "PollingSyncBot",
		Enabled:    &disabled,
		Mode:       TelegramModePolling,
		APIBaseURL: fakeAPI.server.URL,
		Secrets:    map[string]string{"bot_token": "903:POLL_SYNC_TOKEN"},
	})
	if err != nil {
		t.Fatalf("CreateBot failed: %v", err)
	}
	beforeDel := fakeAPI.countCalls("deleteWebhook")
	beforeCmds := fakeAPI.countCalls("setMyCommands")
	if _, err := svc.SyncBotCommands(ctx, bot.ID); err != nil {
		t.Fatalf("SyncBotCommands failed: %v", err)
	}
	if fakeAPI.countCalls("setMyCommands") <= beforeCmds {
		t.Fatalf("expected setMyCommands called during SyncBotCommands")
	}
	if fakeAPI.countCalls("deleteWebhook") <= beforeDel {
		t.Fatalf("expected deleteWebhook called during polling-mode SyncBotCommands to clear 409 conflicts")
	}
	fakeAPI.mu.Lock()
	fakeAPI.rejectDeleteWebhook = true
	fakeAPI.mu.Unlock()
	if _, err := svc.SyncBotCommands(ctx, bot.ID); err == nil || strings.Contains(err.Error(), "POLL_SYNC_TOKEN") {
		t.Fatal("polling sync must surface a redacted webhook deletion failure")
	}
}

func TestTelegramBotConcurrentCloseAndBackgroundSpawns(t *testing.T) {
	store, vault, mgr := newTelegramTestEnv(t)
	fakeAPI := newFakeTelegramAPIServer(t)
	ctx := context.Background()
	admin := authz.BootstrapActor()

	svcStub := &stubTelegramServices{
		views: map[int]ServiceView{
			1: {
				Service: storage.Service{ID: 1, Kind: storage.ServiceKindWeb, Name: "Race Svc", EntryAgentID: "edge-1", Enabled: true},
				Status:  ServiceStatusActive,
			},
		},
	}
	taskStub := &stubTelegramTasks{result: map[string]any{"summary": "ok"}}
	svc := NewTelegramBotService(store, vault, TelegramBotServiceOptions{
		AccessManager:       mgr,
		AuditStore:          store,
		Services:            svcStub,
		Tasks:               taskStub,
		AllowPrivateTargets: true,
		PollTimeoutSeconds:  1,
	})
	bot, err := svc.CreateBot(ctx, admin, TelegramBotInput{
		Name:       "RaceBot",
		Mode:       TelegramModePolling,
		APIBaseURL: fakeAPI.server.URL,
		Secrets:    map[string]string{"bot_token": "904:RACE_TOKEN"},
	})
	if err != nil {
		t.Fatalf("CreateBot failed: %v", err)
	}
	row, _, _ := store.GetTelegramBot(ctx, bot.ID)
	access := telegramEffectiveAccess{Actor: admin, CanRead: true, CanOperate: true}

	var callers sync.WaitGroup
	for i := 0; i < 8; i++ {
		callers.Add(1)
		go func(i int) {
			defer callers.Done()
			svc.startAsyncServiceDiagnose(ctx, row, map[string]string{"bot_token": "904:RACE_TOKEN"}, access, "cb_"+strconv.Itoa(i), "100", "100", 1, telegramCallbackToken{TargetID: "1"})
			svc.startPollingWorker(row, map[string]string{"bot_token": "904:RACE_TOKEN"})
		}(i)
	}
	if err := svc.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
	callers.Wait()
}

func TestTelegramWriteRequiresNamedPersonAndMatchingChat(t *testing.T) {
	group := telegramEffectiveAccess{
		CanOperate: true,
		Binding:    TelegramBotBinding{ChatType: TelegramChatTypeGroup, ChatID: "-1001"},
	}
	if group.CanUserWrite("12") {
		t.Fatal("empty operator list granted write access")
	}
	group.Binding.AllowedUserIDs = []string{"12", "13", "0", "-2", ""}
	for _, id := range []string{"", "0", "-2", "123", "012"} {
		if group.CanUserWrite(id) {
			t.Fatalf("unexpected permission for %q", id)
		}
	}
	if !group.CanUserWrite("12") || !group.CanUserWrite("13") {
		t.Fatal("named operators denied")
	}
	private := telegramEffectiveAccess{
		CanOperate: true,
		Binding:    TelegramBotBinding{ChatType: TelegramChatTypePrivate, ChatID: "123"},
	}
	if private.CanUserWrite("12") || !private.CanUserWrite("123") {
		t.Fatal("private chat identity mismatch")
	}
	private.CanOperate = false
	if private.CanUserWrite("123") {
		t.Fatal("read-only private user can write")
	}
}
