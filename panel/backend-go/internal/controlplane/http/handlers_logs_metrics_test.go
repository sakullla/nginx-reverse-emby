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
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/observability"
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

func TestMetricsTokenScopeAndBusinessMetricsExport(t *testing.T) {
	observability.DefaultBusinessMetricsRegistry().Reset()
	t.Cleanup(observability.DefaultBusinessMetricsRegistry().Reset)

	observability.DefaultBusinessMetricsRegistry().UpdateAgent("remote-1", agentembedded.AgentBusinessMetricsReport{
		Buckets: []float64{0.05, 0.5, 1.0},
		HTTP: []agentembedded.HTTPRuleMetricsReport{
			{
				ServiceID:          77,
				RequestsByStatus:   map[string]uint64{"2xx": 9, "5xx": 1},
				ActiveRequests:     2,
				DurationSumSeconds: 0.45,
				DurationCount:      10,
				DurationBuckets:    []uint64{7, 9, 10},
			},
		},
		L4: []agentembedded.L4RuleMetricsReport{
			{
				ServiceID:            88,
				Protocol:             "tcp",
				ActiveConnections:    3,
				ConnectionsByOutcome: map[string]uint64{"ok": 11},
			},
		},
	})

	metricsToken := "readonly-metrics-token-xyz-999"
	handler, _, _ := newT7TestRouter(t, metricsToken, nil)

	// 1. Allowed: GET/HEAD /api/metrics and /panel-api/metrics with Bearer or X-Metrics-Token.
	for _, tc := range []struct {
		method string
		path   string
		header string
		value  string
	}{
		{http.MethodGet, "/api/metrics", "Authorization", "Bearer " + metricsToken},
		{http.MethodHead, "/api/metrics", "Authorization", "Bearer " + metricsToken},
		{http.MethodGet, "/panel-api/metrics", "X-Metrics-Token", metricsToken},
		{http.MethodHead, "/panel-api/metrics", "X-Metrics-Token", metricsToken},
		{http.MethodGet, "/api/metrics", "X-Panel-Token", "panel-admin-secret-token-123"},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		req.Header.Set(tc.header, tc.value)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s %s with %s failed: status=%d body=%s", tc.method, tc.path, tc.header, rec.Code, rec.Body.String())
		}
		if tc.method == http.MethodGet {
			body := rec.Body.String()
			for _, want := range []string{
				`nre_http_requests_total{agent_id="remote-1",service_id="77",status_class="2xx"} 9`,
				`nre_http_active_requests{agent_id="remote-1",service_id="77"} 2`,
				`nre_l4_active_connections{agent_id="remote-1",service_id="88",protocol="tcp"} 3`,
			} {
				if !strings.Contains(body, want) {
					t.Fatalf("expected metric %q in /api/metrics output:\n%s", want, body)
				}
			}
		}
	}

	// 2. Rejected: wrong metrics token on /api/metrics.
	reqBad := httptest.NewRequest(http.MethodGet, "/api/metrics", nil)
	reqBad.Header.Set("Authorization", "Bearer wrong-metrics-token")
	recBad := httptest.NewRecorder()
	handler.ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for wrong metrics token, got %d", recBad.Code)
	}

	// 3. Rejected: POST /api/metrics with valid metrics token.
	reqPost := httptest.NewRequest(http.MethodPost, "/api/metrics", nil)
	reqPost.Header.Set("X-Metrics-Token", metricsToken)
	recPost := httptest.NewRecorder()
	handler.ServeHTTP(recPost, reqPost)
	if recPost.Code != http.StatusUnauthorized && recPost.Code != http.StatusForbidden {
		t.Fatalf("expected 401/403 for POST /api/metrics with metrics token, got %d", recPost.Code)
	}

	// 4. Strictly rejected on ALL management API endpoints regardless of header used.
	managementPaths := []string{
		"/api/agents",
		"/api/services",
		"/api/access/audit-events",
		"/api/audit-logs",
		"/api/info",
		"/api/alerts/channels",
		"/api/agents/local/access-logs",
		"/api/agents/local/logs",
		"/panel-api/agents",
	}
	for _, path := range managementPaths {
		for _, hdr := range []struct{ k, v string }{
			{"Authorization", "Bearer " + metricsToken},
			{"X-Metrics-Token", metricsToken},
			{"X-Panel-Token", metricsToken},
		} {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			req.Header.Set(hdr.k, hdr.v)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusUnauthorized && rec.Code != http.StatusForbidden {
				t.Fatalf("SECURITY VIOLATION: metrics token accepted on %s via %s (status=%d)", path, hdr.k, rec.Code)
			}
		}
	}
}

func TestVaultBackedMetricsTokenWorksOnlyOnMetrics(t *testing.T) {
	vaultToken := "vault-stored-metrics-token-456"
	var createdVault *secrets.Vault
	var createdSecretID string
	handler, store, _ := newT7TestRouter(t, "", func(vault *secrets.Vault) {
		createdVault = vault
		meta, err := vault.Create(context.Background(), secrets.OperationContext{
			ActorID:         "bootstrap",
			ResourceGroupID: authz.DefaultResourceGroup,
		}, "system.metrics_token", "metrics_scrape", vaultToken)
		if err != nil {
			t.Fatalf("vault.Create: %v", err)
		}
		createdSecretID = meta.ID
	})

	// First valid scrape populates the in-memory digest cache (at most 1 secret.use audit row).
	reqOK := httptest.NewRequest(http.MethodGet, "/api/metrics", nil)
	reqOK.Header.Set("X-Metrics-Token", vaultToken)
	recOK := httptest.NewRecorder()
	handler.ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusOK {
		t.Fatalf("expected 200 with Vault metrics token, got %d: %s", recOK.Code, recOK.Body.String())
	}

	pageBefore, err := store.QueryAuditEvents(context.Background(), storage.AuditEventFilter{Action: "secret.use", Limit: 500})
	if err != nil {
		t.Fatalf("QueryAuditEvents before: %v", err)
	}
	if pageBefore.Total > 1 {
		t.Fatalf("expected at most 1 secret.use audit row after initial resolve, got %d", pageBefore.Total)
	}

	// Repeated valid AND bogus unauthenticated scrapes MUST NOT write additional secret.use audit rows.
	for i := 0; i < 10; i++ {
		reqValid := httptest.NewRequest(http.MethodGet, "/api/metrics", nil)
		reqValid.Header.Set("X-Metrics-Token", vaultToken)
		recValid := httptest.NewRecorder()
		handler.ServeHTTP(recValid, reqValid)
		if recValid.Code != http.StatusOK {
			t.Fatalf("cached scrape %d failed: %d", i, recValid.Code)
		}

		reqBogus := httptest.NewRequest(http.MethodGet, "/api/metrics", nil)
		reqBogus.Header.Set("X-Metrics-Token", "bogus-unauthenticated-probe")
		recBogus := httptest.NewRecorder()
		handler.ServeHTTP(recBogus, reqBogus)
		if recBogus.Code != http.StatusUnauthorized {
			t.Fatalf("bogus scrape %d expected 401, got %d", i, recBogus.Code)
		}
	}

	pageAfter, err := store.QueryAuditEvents(context.Background(), storage.AuditEventFilter{Action: "secret.use", Limit: 500})
	if err != nil {
		t.Fatalf("QueryAuditEvents after: %v", err)
	}
	if pageAfter.Total != pageBefore.Total {
		t.Fatalf("SECURITY/PERF REGRESSION: repeated/bogus /api/metrics scrapes created %d extra secret.use audit rows", pageAfter.Total-pageBefore.Total)
	}

	// Rotating the Vault secret refreshes the cached digest automatically.
	rotatedToken := "vault-rotated-metrics-token-789"
	if _, err := createdVault.Rotate(context.Background(), secrets.OperationContext{
		ActorID:         "bootstrap",
		ResourceGroupID: authz.DefaultResourceGroup,
	}, createdSecretID, rotatedToken); err != nil {
		t.Fatalf("vault.Rotate: %v", err)
	}

	reqOld := httptest.NewRequest(http.MethodGet, "/api/metrics", nil)
	reqOld.Header.Set("X-Metrics-Token", vaultToken)
	recOld := httptest.NewRecorder()
	handler.ServeHTTP(recOld, reqOld)
	if recOld.Code != http.StatusUnauthorized {
		t.Fatalf("expected old rotated metrics token rejected with 401, got %d", recOld.Code)
	}

	reqNew := httptest.NewRequest(http.MethodGet, "/api/metrics", nil)
	reqNew.Header.Set("X-Metrics-Token", rotatedToken)
	recNew := httptest.NewRecorder()
	handler.ServeHTTP(recNew, reqNew)
	if recNew.Code != http.StatusOK {
		t.Fatalf("expected rotated metrics token accepted with 200, got %d", recNew.Code)
	}

	reqDenied := httptest.NewRequest(http.MethodGet, "/api/agents", nil)
	reqDenied.Header.Set("Authorization", "Bearer "+rotatedToken)
	recDenied := httptest.NewRecorder()
	handler.ServeHTTP(recDenied, reqDenied)
	if recDenied.Code != http.StatusUnauthorized && recDenied.Code != http.StatusForbidden {
		t.Fatalf("expected 401/403 for Vault metrics token on /api/agents, got %d", recDenied.Code)
	}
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

func TestPerRuleAccessLogEnabledAndDisabledQueryFlag(t *testing.T) {
	handler, store, taskSvc := newT7TestRouter(t, "", nil)

	// 1. Create a web service with access_log_enabled=false.
	httpBody := `{"kind":"web","entry_agent_id":"local","entry":{"frontend_url":"http://quiet-http.example.com"},"backends":[{"url":"http://127.0.0.1:8096"}],"access_log_enabled":false}`
	reqHTTP := httptest.NewRequest(http.MethodPost, "/api/services", strings.NewReader(httpBody))
	reqHTTP.Header.Set("Content-Type", "application/json")
	reqHTTP.Header.Set("X-Panel-Token", "panel-admin-secret-token-123")
	recHTTP := httptest.NewRecorder()
	handler.ServeHTTP(recHTTP, reqHTTP)
	if recHTTP.Code != http.StatusCreated && recHTTP.Code != http.StatusAccepted && recHTTP.Code != http.StatusOK {
		t.Fatalf("create http rule failed: %d %s", recHTTP.Code, recHTTP.Body.String())
	}
	if !strings.Contains(recHTTP.Body.String(), `"access_log_enabled":false`) {
		t.Fatalf("expected access_log_enabled:false in web service response: %s", recHTTP.Body.String())
	}

	// 2. Create a port service with access_log_enabled=false.
	l4Body := `{"kind":"port","entry_agent_id":"local","entry":{"protocol":"tcp","listen_host":"0.0.0.0","listen_port":19001},"backends":[{"host":"127.0.0.1","port":19002}],"access_log_enabled":false}`
	reqL4 := httptest.NewRequest(http.MethodPost, "/api/services", strings.NewReader(l4Body))
	reqL4.Header.Set("Content-Type", "application/json")
	reqL4.Header.Set("X-Panel-Token", "panel-admin-secret-token-123")
	recL4 := httptest.NewRecorder()
	handler.ServeHTTP(recL4, reqL4)
	if recL4.Code != http.StatusCreated && recL4.Code != http.StatusAccepted && recL4.Code != http.StatusOK {
		t.Fatalf("create l4 rule failed: %d %s", recL4.Code, recL4.Body.String())
	}
	if !strings.Contains(recL4.Body.String(), `"access_log_enabled":false`) {
		t.Fatalf("expected access_log_enabled:false in port service response: %s", recL4.Body.String())
	}

	// Verify snapshot propagation carries access_log_enabled=false for both HTTP and L4 rules.
	snap, err := store.LoadLocalSnapshot(context.Background(), "local")
	if err != nil {
		t.Fatalf("LoadLocalSnapshot: %v", err)
	}
	if len(snap.Rules) == 0 || snap.Rules[0].AccessLogEnabled == nil || *snap.Rules[0].AccessLogEnabled {
		t.Fatalf("expected HTTP rule snapshot access_log_enabled=false, got %+v", snap.Rules)
	}
	if len(snap.L4Rules) == 0 || snap.L4Rules[0].AccessLogEnabled == nil || *snap.L4Rules[0].AccessLogEnabled {
		t.Fatalf("expected L4 rule snapshot access_log_enabled=false, got %+v", snap.L4Rules)
	}

	// 3. Verify enabled=false from task stream is forwarded in /api/agents/{id}/access-logs.
	if err := store.SaveAgent(context.Background(), storage.AgentRow{ID: "edge-disabled", Name: "Quiet Edge", AgentToken: "tok-q"}); err != nil {
		t.Fatalf("SaveAgent: %v", err)
	}
	if err := taskSvc.RegisterSession(service.TaskSessionRegistration{
		AgentID: "edge-disabled", SessionID: "sess-disabled",
		Session: &stubDisabledAccessLogSession{tasks: taskSvc, agentID: "edge-disabled"},
	}); err != nil {
		t.Fatalf("RegisterSession: %v", err)
	}
	reqLogs := httptest.NewRequest(http.MethodGet, "/api/agents/edge-disabled/access-logs", nil)
	reqLogs.Header.Set("X-Panel-Token", "panel-admin-secret-token-123")
	recLogs := httptest.NewRecorder()
	handler.ServeHTTP(recLogs, reqLogs)
	if recLogs.Code != http.StatusOK {
		t.Fatalf("access-logs disabled check failed: %d %s", recLogs.Code, recLogs.Body.String())
	}
	var parsed map[string]any
	if err := json.Unmarshal(recLogs.Body.Bytes(), &parsed); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if parsed["enabled"] != false {
		t.Fatalf("expected enabled=false in response, got %#v", parsed)
	}
}

type stubDisabledAccessLogSession struct {
	tasks   *service.TaskService
	agentID string
}

func (s *stubDisabledAccessLogSession) SendTask(env service.TaskEnvelope) error {
	go func() {
		_ = s.tasks.ApplyUpdate(context.Background(), service.TaskUpdateInput{
			AgentID: s.agentID,
			TaskID:  env.ID,
			State:   "completed",
			Result: map[string]any{
				"entries":   []any{},
				"total":     0,
				"truncated": false,
				"enabled":   false,
			},
		})
	}()
	return nil
}

func (s *stubDisabledAccessLogSession) Close() error { return nil }
