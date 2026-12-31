package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	agentembedded "github.com/sakullla/nginx-reverse-emby/go-agent/embedded"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/localagent"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/secrets"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

type stubRemoteLogSession struct {
	tasks   *service.TaskService
	agentID string
	entries []any
}

func (s *stubRemoteLogSession) SendTask(env service.TaskEnvelope) error {
	go func() {
		_ = s.tasks.ApplyUpdate(context.Background(), service.TaskUpdateInput{
			AgentID: s.agentID,
			TaskID:  env.ID,
			State:   "completed",
			Result: map[string]any{
				"entries":   s.entries,
				"total":     len(s.entries),
				"truncated": false,
			},
		})
	}()
	return nil
}

func (s *stubRemoteLogSession) Close() error { return nil }

func newT7TestRouter(t *testing.T, metricsToken string, configureVault func(*secrets.Vault)) (http.Handler, *storage.SQLiteStore, *service.TaskService) {
	t.Helper()
	dataDir := newWritableTestDataDir(t)
	store, err := newHTTPTestSQLiteStore(t, dataDir)
	if err != nil {
		t.Fatalf("NewSQLiteStore: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	cfg := config.Default()
	cfg.DataDir = dataDir
	cfg.PanelToken = "panel-admin-secret-token-123"
	cfg.RegisterToken = "register-secret-token-123"
	cfg.MetricsToken = metricsToken
	cfg.EnableLocalAgent = true
	cfg.LocalAgentID = "local"
	cfg.LocalAgentName = "local"

	var vault *secrets.Vault
	if configureVault != nil {
		rawKey := bytes.Repeat([]byte("k"), 32)
		keyring := secrets.Keyring{CurrentKeyID: "v1", Keys: map[string][]byte{"v1": rawKey}}
		vault, err = secrets.NewVault(store, keyring)
		if err != nil {
			t.Fatalf("NewVault: %v", err)
		}
		configureVault(vault)
	}

	accessMgr := authz.NewManager(store, authz.Options{})
	if err := accessMgr.EnsureDefaults(context.Background()); err != nil {
		t.Fatalf("EnsureDefaults: %v", err)
	}

	taskSvc := service.NewTaskService(service.TaskServiceConfig{})
	t.Cleanup(func() { _ = taskSvc.Close() })

	agentSvc := service.NewAgentService(cfg, store)
	relaySvc := service.NewRelayListenerService(cfg, store)
	certSvc := service.NewCertificateService(cfg, store)
	verSvc := service.NewVersionPolicyService(store)
	egressSvc := service.NewEgressProfileService(store)
	alertSvc := service.NewAlertService(store, vault, service.AlertServiceOptions{})
	t.Cleanup(func() { _ = alertSvc.Close() })

	// Seed service permissions without a concurrent marketplace refresh
	// writing its own lease into the same temporary SQLite database.
	handler, err := NewRouter(Dependencies{
		PluginService:        service.NewPluginService(store, filepath.Join(dataDir, "plugins", "packages")),
		MarketplaceService:   &service.MarketplaceService{},
		Config:               cfg,
		SystemService:        service.NewSystemService(cfg),
		AgentService:         agentSvc,
		VersionPolicyService: verSvc,
		EgressProfileService: egressSvc,
		AlertService:         alertSvc,
		RelayListenerService: relaySvc,
		CertificateService:   certSvc,
		TaskService:          taskSvc,
		AccessManager:        accessMgr,
		AuditStore:           store,
		SecretVault:          vault,
	})
	if err != nil {
		t.Fatalf("NewRouter: %v", err)
	}
	if closer, ok := handler.(interface{ Close() error }); ok {
		t.Cleanup(func() { _ = closer.Close() })
	}
	return handler, store, taskSvc
}

func TestAgentAccessAndRuntimeLogsLocalRemoteAndOffline(t *testing.T) {
	handler, store, taskSvc := newT7TestRouter(t, "", nil)

	// Register a remote agent and an offline remote agent in storage.
	if err := store.SaveAgent(context.Background(), storage.AgentRow{
		ID: "remote-online", Name: "Edge Online", AgentToken: "tok-1",
	}); err != nil {
		t.Fatalf("SaveAgent remote-online: %v", err)
	}
	if err := store.SaveAgent(context.Background(), storage.AgentRow{
		ID: "remote-offline", Name: "Edge Offline", AgentToken: "tok-2",
	}); err != nil {
		t.Fatalf("SaveAgent remote-offline: %v", err)
	}

	// 1. Register LocalTaskSession for embedded local agent.
	localSession := localagent.NewLocalTaskSession("local", taskSvc, store)
	t.Cleanup(func() { _ = localSession.Close() })
	if err := localSession.Register(); err != nil {
		t.Fatalf("localSession.Register: %v", err)
	}
	agentembedded.RecordAccessLog(agentembedded.AccessLogEntry{
		Protocol: "https", ServiceID: 55, ClientIP: "198.51.100.7", Method: "GET",
		Host: "local.example.com", Path: "/video?token=secret-query-val", Status: 200, Outcome: "ok", DurationMs: 12,
	})
	agentembedded.RecordProcessLog("warn", "local-test", "local agent warning token=secret-proc-val")

	reqLocalAccess := httptest.NewRequest(http.MethodGet, "/api/agents/local/access-logs?rule_id=55", nil)
	reqLocalAccess.Header.Set("X-Panel-Token", "panel-admin-secret-token-123")
	recLocalAccess := httptest.NewRecorder()
	handler.ServeHTTP(recLocalAccess, reqLocalAccess)
	if recLocalAccess.Code != http.StatusOK {
		t.Fatalf("local access-logs failed: %d %s", recLocalAccess.Code, recLocalAccess.Body.String())
	}
	if strings.Contains(recLocalAccess.Body.String(), "secret-query-val") {
		t.Fatalf("leaked query secret in local access logs: %s", recLocalAccess.Body.String())
	}
	if !strings.Contains(recLocalAccess.Body.String(), "local.example.com") {
		t.Fatalf("expected local.example.com in response: %s", recLocalAccess.Body.String())
	}

	reqLocalProc := httptest.NewRequest(http.MethodGet, "/api/agents/local/logs?level=warn", nil)
	reqLocalProc.Header.Set("X-Panel-Token", "panel-admin-secret-token-123")
	recLocalProc := httptest.NewRecorder()
	handler.ServeHTTP(recLocalProc, reqLocalProc)
	if recLocalProc.Code != http.StatusOK {
		t.Fatalf("local process logs failed: %d %s", recLocalProc.Code, recLocalProc.Body.String())
	}
	if strings.Contains(recLocalProc.Body.String(), "secret-proc-val") {
		t.Fatalf("leaked secret in local process logs: %s", recLocalProc.Body.String())
	}

	// 2. Register stub task session for remote-online.
	remoteSess := &stubRemoteLogSession{
		tasks:   taskSvc,
		agentID: "remote-online",
		entries: []any{map[string]any{"host": "edge.example.com", "status": 200, "protocol": "https"}},
	}
	if err := taskSvc.RegisterSession(service.TaskSessionRegistration{
		AgentID: "remote-online", SessionID: "sess-remote-1", Session: remoteSess,
	}); err != nil {
		t.Fatalf("RegisterSession remote: %v", err)
	}
	reqRemote := httptest.NewRequest(http.MethodGet, "/api/agents/remote-online/access-logs", nil)
	reqRemote.Header.Set("X-Panel-Token", "panel-admin-secret-token-123")
	recRemote := httptest.NewRecorder()
	handler.ServeHTTP(recRemote, reqRemote)
	if recRemote.Code != http.StatusOK || !strings.Contains(recRemote.Body.String(), "edge.example.com") {
		t.Fatalf("remote access-logs failed: %d %s", recRemote.Code, recRemote.Body.String())
	}

	// 3. Offline remote agent returns 503 with agent_offline: true.
	reqOffline := httptest.NewRequest(http.MethodGet, "/api/agents/remote-offline/access-logs", nil)
	reqOffline.Header.Set("X-Panel-Token", "panel-admin-secret-token-123")
	recOffline := httptest.NewRecorder()
	handler.ServeHTTP(recOffline, reqOffline)
	if recOffline.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 for offline agent, got %d %s", recOffline.Code, recOffline.Body.String())
	}
	var offlineBody map[string]any
	if err := json.Unmarshal(recOffline.Body.Bytes(), &offlineBody); err != nil {
		t.Fatalf("unmarshal offline body: %v", err)
	}
	if offlineBody["code"] != "agent_offline" || offlineBody["agent_offline"] != true {
		t.Fatalf("expected agent_offline payload, got %#v", offlineBody)
	}
}

func TestCRUDMutationAuditMiddlewareRedactsSecretsAndFilters(t *testing.T) {
	handler, _, _ := newT7TestRouter(t, "", nil)

	// Create a web service with a Basic Auth password.
	servicePayload := map[string]any{
		"kind":           "web",
		"entry_agent_id": "local",
		"entry":          map[string]any{"frontend_url": "http://audit-demo.example.com"},
		"backends":       []map[string]any{{"url": "http://127.0.0.1:8096"}},
		"options": map[string]any{"basic_auth": map[string]any{
			"enabled": true,
			"realm":   "Demo",
			"users":   []map[string]any{{"username": "alice", "password": "super-secret-password-999"}},
		}},
	}
	bodyBytes, _ := json.Marshal(servicePayload)
	reqCreate := httptest.NewRequest(http.MethodPost, "/api/services", bytes.NewReader(bodyBytes))
	reqCreate.Header.Set("Content-Type", "application/json")
	reqCreate.Header.Set("X-Panel-Token", "panel-admin-secret-token-123")
	recCreate := httptest.NewRecorder()
	handler.ServeHTTP(recCreate, reqCreate)
	if recCreate.Code != http.StatusCreated && recCreate.Code != http.StatusOK && recCreate.Code != http.StatusAccepted {
		t.Fatalf("create service failed: %d %s", recCreate.Code, recCreate.Body.String())
	}

	// Query filtered audit logs via /api/audit-logs.
	reqAudit := httptest.NewRequest(http.MethodGet, "/api/audit-logs?target_kind=service&action=service.create&limit=10", nil)
	reqAudit.Header.Set("X-Panel-Token", "panel-admin-secret-token-123")
	recAudit := httptest.NewRecorder()
	handler.ServeHTTP(recAudit, reqAudit)
	if recAudit.Code != http.StatusOK {
		t.Fatalf("query audit logs failed: %d %s", recAudit.Code, recAudit.Body.String())
	}
	auditBody := recAudit.Body.String()
	if strings.Contains(auditBody, "super-secret-password-999") || strings.Contains(auditBody, "panel-admin-secret-token-123") {
		t.Fatalf("SECURITY VIOLATION: secret leaked in audit log: %s", auditBody)
	}
	if !strings.Contains(auditBody, "service.create") || !strings.Contains(auditBody, "[REDACTED]") {
		t.Fatalf("expected redacted service.create audit event, got: %s", auditBody)
	}
}
