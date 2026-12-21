package http

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/secrets"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func clearSetupTokenEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"NRE_PANEL_TOKEN",
		"API_TOKEN",
		"NRE_REGISTER_TOKEN",
		"MASTER_REGISTER_TOKEN",
		"PANEL_REGISTER_TOKEN",
		"PANEL_VAULT_MASTER_KEY",
		"PANEL_VAULT_KEY_ID",
		"PANEL_VAULT_PREVIOUS_MASTER_KEY",
		"PANEL_VAULT_PREVIOUS_API_TOKEN",
		"PANEL_VAULT_PREVIOUS_KEY_ID",
	} {
		t.Setenv(key, "")
	}
}

func assertBootstrapFileRestricted(t *testing.T, path string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		if err := config.VerifyPrivatePath(path, false); err != nil {
			t.Fatalf("VerifyPrivatePath(%s) error = %v", path, err)
		}
		return
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %s: %v", path, err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("%s permissions = %o, want 0600", path, perm)
	}
}

func TestConfigLoadFromEnvSetupModeAndBootstrapPersistence(t *testing.T) {
	clearSetupTokenEnv(t)
	dataDir := t.TempDir()
	t.Setenv("NRE_CONTROL_PLANE_DATA_DIR", dataDir)

	// Empty dataDir + unset tokens -> SetupMode
	cfg, err := config.LoadFromEnv()
	if err != nil {
		t.Fatalf("LoadFromEnv() error = %v", err)
	}
	if !cfg.SetupMode {
		t.Fatalf("expected SetupMode=true when env tokens unset and bootstrap.json missing")
	}
	if cfg.PanelToken != "" || cfg.RegisterToken != "" {
		t.Fatalf("expected empty tokens in SetupMode, got panel=%q register=%q", cfg.PanelToken, cfg.RegisterToken)
	}

	// Write bootstrap.json atomically with 0600 permissions
	vaultKey, err := secrets.GenerateMasterKey()
	if err != nil {
		t.Fatalf("GenerateMasterKey() error = %v", err)
	}
	if err := config.WriteBootstrapConfig(dataDir, config.BootstrapConfig{
		PanelToken:     "bootstrap-panel-token-1234567890",
		RegisterToken:  "bootstrap-register-token-1234567890",
		VaultMasterKey: vaultKey,
	}); err != nil {
		t.Fatalf("WriteBootstrapConfig() error = %v", err)
	}

	assertBootstrapFileRestricted(t, config.BootstrapFilePath(dataDir))

	// Reload without env tokens -> loads bootstrap.json and exits SetupMode
	reloaded, err := config.LoadFromEnv()
	if err != nil {
		t.Fatalf("LoadFromEnv() after bootstrap error = %v", err)
	}
	if reloaded.SetupMode {
		t.Fatalf("expected SetupMode=false after bootstrap.json exists")
	}
	if reloaded.PanelToken != "bootstrap-panel-token-1234567890" || reloaded.RegisterToken != "bootstrap-register-token-1234567890" || reloaded.VaultMasterKey != vaultKey {
		t.Fatalf("reloaded bootstrap mismatch: %+v", reloaded)
	}

	// Env tokens still override bootstrap.json cleanly
	t.Setenv("API_TOKEN", "env-override-token-1234567890")
	t.Setenv("MASTER_REGISTER_TOKEN", "env-override-register-1234567890")
	overridden, err := config.LoadFromEnv()
	if err != nil {
		t.Fatalf("LoadFromEnv() with env override error = %v", err)
	}
	if overridden.SetupMode || overridden.PanelToken != "env-override-token-1234567890" || overridden.RegisterToken != "env-override-register-1234567890" {
		t.Fatalf("env override mismatch: %+v", overridden)
	}
}

func TestSetupModeLifecycleSecurityAndHotInitialization(t *testing.T) {
	clearSetupTokenEnv(t)
	dataDir := newWritableTestDataDir(t)
	distDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(distDir, "index.html"), []byte("<!doctype html><html><body>NRE</body></html>"), 0o644); err != nil {
		t.Fatalf("write index.html: %v", err)
	}

	var logBuf bytes.Buffer
	setupLogger := log.New(&logBuf, "", 0)
	now := time.Date(2026, 12, 16, 1, 0, 0, 0, time.UTC)

	cfg := config.Default()
	cfg.DataDir = dataDir
	cfg.FrontendDistDir = distDir
	cfg.SetupMode = true
	cfg.EnableLocalAgent = false
	cfg.TrafficStatsEnabled = false

	handler, err := NewRouter(Dependencies{
		Config:             cfg,
		SetupLogger:        setupLogger,
		SetupNow:           func() time.Time { return now },
		SetupMaxAttempts:   3,
		SetupAttemptWindow: time.Minute,
	})
	if err != nil {
		t.Fatalf("NewRouter(SetupMode) error = %v", err)
	}
	if closer, ok := handler.(interface{ Close() error }); ok {
		defer func() { _ = closer.Close() }()
	}

	// Verify 16-byte hex setup_code was logged
	reCode := regexp.MustCompile(`One-time Setup Code:\s+([0-9a-f]{32})`)
	match := reCode.FindStringSubmatch(logBuf.String())
	if len(match) != 2 {
		t.Fatalf("expected 32-hex setup code in startup log, got:\n%s", logBuf.String())
	}
	setupCode := match[1]

	// 1. GET /healthz and /api/health return 200
	for _, path := range []string{"/healthz", "/api/health", "/panel-api/health"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200 (body=%s)", path, rec.Code, rec.Body.String())
		}
	}

	// 2. Static UI routes still serve index.html
	for _, path := range []string{"/", "/setup"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "NRE") {
			t.Fatalf("GET %s status = %d body=%q", path, rec.Code, rec.Body.String())
		}
	}

	// 3. GET /api/setup/status returns setup_required=true and NEVER exposes setup_code
	for _, path := range []string{"/api/setup/status", "/panel-api/setup/status"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200", path, rec.Code)
		}
		if strings.Contains(rec.Body.String(), setupCode) {
			t.Fatalf("GET %s leaked setup_code!", path)
		}
		var payload map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("decode %s: %v", path, err)
		}
		if payload["setup_required"] != true || payload["completed"] != false {
			t.Fatalf("GET %s payload = %+v", path, payload)
		}
	}

	// 4. All other management /api/* and /panel-api/* endpoints return 503
	for _, path := range []string{
		"/api/agents",
		"/panel-api/agents",
		"/api/info",
		"/panel-api/info",
		"/api/auth/verify",
		"/panel-api/auth/verify",
		"/api/metrics",
		"/agent-api/heartbeat",
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("GET %s in SetupMode status = %d, want 503 (body=%s)", path, rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), "setup_required") {
			t.Fatalf("GET %s body = %s, expected setup_required code", path, rec.Body.String())
		}
	}

	// 5. Invalid setup_code -> 403, and rate limiting -> 429 after 3 failures
	for attempt := 1; attempt <= 3; attempt++ {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/setup/complete", strings.NewReader(`{"setup_code":"00000000000000000000000000000000"}`))
		req.RemoteAddr = "198.51.100.10:12345"
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("attempt %d bad setup_code status = %d, want 403", attempt, rec.Code)
		}
	}
	// 4th attempt within window -> 429 even with valid code
	{
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/setup/complete", strings.NewReader(`{"setup_code":"`+setupCode+`"}`))
		req.RemoteAddr = "198.51.100.10:12345"
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusTooManyRequests {
			t.Fatalf("throttled attempt status = %d, want 429 (body=%s)", rec.Code, rec.Body.String())
		}
		if rec.Header().Get("Retry-After") == "" {
			t.Fatalf("expected Retry-After header on 429")
		}
	}

	// Advance clock past attempt window
	now = now.Add(65 * time.Second)

	// 6. Reject too-short / placeholder custom token with 400
	for _, body := range []string{
		`{"setup_code":"` + setupCode + `","panel_token":"short"}`,
		`{"setup_code":"` + setupCode + `","panel_token":"change-this-token"}`,
		`{"setup_code":"` + setupCode + `","register_token":"change-this-register-token"}`,
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/setup/complete", strings.NewReader(body))
		req.RemoteAddr = "198.51.100.10:12345"
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("invalid custom token body=%s status=%d, want 400", body, rec.Code)
		}
	}

	// 7. Complete setup with auto-generated tokens
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/setup/complete", strings.NewReader(`{"setup_code":"`+setupCode+`"}`))
	req.RemoteAddr = "198.51.100.10:12345"
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/setup/complete status = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
	}

	var completeResp struct {
		OK            bool   `json:"ok"`
		SetupRequired bool   `json:"setup_required"`
		Completed     bool   `json:"completed"`
		PanelToken    string `json:"panel_token"`
		RegisterToken string `json:"register_token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &completeResp); err != nil {
		t.Fatalf("decode complete response: %v", err)
	}
	if !completeResp.OK || completeResp.SetupRequired || !completeResp.Completed {
		t.Fatalf("unexpected complete response: %+v", completeResp)
	}
	if len(completeResp.PanelToken) < 32 || len(completeResp.RegisterToken) < 32 {
		t.Fatalf("generated tokens too short: panel=%d register=%d", len(completeResp.PanelToken), len(completeResp.RegisterToken))
	}
	if completeResp.PanelToken == completeResp.RegisterToken {
		t.Fatalf("generated panel and register tokens must be distinct")
	}

	// Verify bootstrap.json exists with restricted permissions and matches returned tokens
	bootstrapPath := config.BootstrapFilePath(dataDir)
	assertBootstrapFileRestricted(t, bootstrapPath)
	persisted, exists, err := config.LoadBootstrapConfig(dataDir)
	if err != nil || !exists {
		t.Fatalf("LoadBootstrapConfig() exists=%v err=%v", exists, err)
	}
	if persisted.PanelToken != completeResp.PanelToken || persisted.RegisterToken != completeResp.RegisterToken || persisted.VaultMasterKey == "" {
		t.Fatalf("persisted bootstrap mismatch: %+v", persisted)
	}

	// 8. SetupMode is permanently locked: status=false, repeat complete -> 409
	{
		statusRec := httptest.NewRecorder()
		handler.ServeHTTP(statusRec, httptest.NewRequest(http.MethodGet, "/api/setup/status", nil))
		if statusRec.Code != http.StatusOK {
			t.Fatalf("post-setup GET /api/setup/status status = %d", statusRec.Code)
		}
		var statusPayload map[string]any
		_ = json.Unmarshal(statusRec.Body.Bytes(), &statusPayload)
		if statusPayload["setup_required"] != false || statusPayload["completed"] != true {
			t.Fatalf("post-setup status payload = %+v", statusPayload)
		}

		repeatRec := httptest.NewRecorder()
		handler.ServeHTTP(repeatRec, httptest.NewRequest(http.MethodPost, "/api/setup/complete", strings.NewReader(`{"setup_code":"`+setupCode+`"}`)))
		if repeatRec.Code != http.StatusConflict {
			t.Fatalf("repeat POST /api/setup/complete status = %d, want 409 (body=%s)", repeatRec.Code, repeatRec.Body.String())
		}
	}

	// 9. Hot-initialized panel auth works immediately with new token (and rejects missing/wrong token)
	{
		unauthRec := httptest.NewRecorder()
		handler.ServeHTTP(unauthRec, httptest.NewRequest(http.MethodGet, "/panel-api/auth/verify", nil))
		if unauthRec.Code != http.StatusUnauthorized {
			t.Fatalf("unauthenticated /panel-api/auth/verify status = %d, want 401", unauthRec.Code)
		}

		authReq := httptest.NewRequest(http.MethodGet, "/panel-api/auth/verify", nil)
		authReq.Header.Set("X-Panel-Token", completeResp.PanelToken)
		authRec := httptest.NewRecorder()
		handler.ServeHTTP(authRec, authReq)
		if authRec.Code != http.StatusOK {
			t.Fatalf("authenticated /panel-api/auth/verify status = %d, want 200 (body=%s)", authRec.Code, authRec.Body.String())
		}
	}

	// 10. Hot-initialized SecretVault is operational and survives restart via bootstrap.json
	{
		createSecretReq := httptest.NewRequest(
			http.MethodPost,
			"/api/access/secrets",
			strings.NewReader(`{"name":"setup-test-secret","purpose":"alert","resource_group_id":"default","value":"super-secret-value"}`),
		)
		createSecretReq.Header.Set("X-Panel-Token", completeResp.PanelToken)
		createSecretRec := httptest.NewRecorder()
		handler.ServeHTTP(createSecretRec, createSecretReq)
		if createSecretRec.Code != http.StatusCreated && createSecretRec.Code != http.StatusOK {
			t.Fatalf("POST /api/access/secrets status = %d, want 200/201 (body=%s)", createSecretRec.Code, createSecretRec.Body.String())
		}

		// Verify a fresh process loading bootstrap.json can decrypt the secret with the persisted vault master key
		t.Setenv("NRE_CONTROL_PLANE_DATA_DIR", dataDir)
		restartedCfg, err := config.LoadFromEnv()
		if err != nil {
			t.Fatalf("restarted LoadFromEnv() error = %v", err)
		}
		if restartedCfg.SetupMode {
			t.Fatalf("restarted config unexpectedly in SetupMode")
		}
		keyring, err := secrets.KeyringFromConfig(restartedCfg.VaultMasterKey, restartedCfg.PanelToken)
		if err != nil {
			t.Fatalf("KeyringFromConfig() error = %v", err)
		}
		store, err := storage.NewConfiguredStore(restartedCfg)
		if err != nil {
			t.Fatalf("open restarted store: %v", err)
		}
		defer func() { _ = store.Close() }()
		vault, err := secrets.NewVault(store, keyring)
		if err != nil {
			t.Fatalf("NewVault() error = %v", err)
		}
		items, err := vault.List(context.Background(), nil)
		if err != nil || len(items) == 0 {
			t.Fatalf("restarted vault.List() len=%d err=%v", len(items), err)
		}
		plain, err := vault.Resolve(context.Background(), secrets.OperationContext{
			ActorID:         "test",
			ResourceGroupID: items[0].ResourceGroupID,
		}, items[0].ID)
		if err != nil {
			t.Fatalf("restarted vault.Resolve() error = %v", err)
		}
		if string(plain) != "super-secret-value" {
			t.Fatalf("decrypted secret = %q, want %q", string(plain), "super-secret-value")
		}
	}
}

func TestNormalModeSetupEndpointsAlwaysLocked(t *testing.T) {
	cfg := config.Default()
	cfg.DataDir = newWritableTestDataDir(t)
	cfg.PanelToken = "normal-env-panel-token-1234567890"
	cfg.RegisterToken = "normal-env-register-token-1234567890"
	cfg.SetupMode = false
	cfg.EnableLocalAgent = false
	cfg.TrafficStatsEnabled = false

	handler, err := NewRouter(Dependencies{Config: cfg})
	if err != nil {
		t.Fatalf("NewRouter() error = %v", err)
	}
	if closer, ok := handler.(interface{ Close() error }); ok {
		defer func() { _ = closer.Close() }()
	}

	statusRec := httptest.NewRecorder()
	handler.ServeHTTP(statusRec, httptest.NewRequest(http.MethodGet, "/api/setup/status", nil))
	if statusRec.Code != http.StatusOK {
		t.Fatalf("GET /api/setup/status status = %d, want 200", statusRec.Code)
	}
	var payload map[string]any
	if err := json.Unmarshal(statusRec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if payload["setup_required"] != false || payload["completed"] != true {
		t.Fatalf("normal mode status = %+v", payload)
	}

	completeRec := httptest.NewRecorder()
	handler.ServeHTTP(completeRec, httptest.NewRequest(http.MethodPost, "/api/setup/complete", strings.NewReader(`{"setup_code":"anything"}`)))
	if completeRec.Code != http.StatusConflict {
		t.Fatalf("normal mode POST /api/setup/complete status = %d, want 409", completeRec.Code)
	}
}

func TestSetupCompleteAcceptsCustomTokens(t *testing.T) {
	clearSetupTokenEnv(t)
	dataDir := newWritableTestDataDir(t)
	cfg := config.Default()
	cfg.DataDir = dataDir
	cfg.SetupMode = true
	cfg.EnableLocalAgent = false
	cfg.TrafficStatsEnabled = false

	var logBuf bytes.Buffer
	handler, err := NewRouter(Dependencies{
		Config:      cfg,
		SetupCode:   "0123456789abcdef0123456789abcdef",
		SetupLogger: log.New(&logBuf, "", 0),
	})
	if err != nil {
		t.Fatalf("NewRouter() error = %v", err)
	}
	if closer, ok := handler.(interface{ Close() error }); ok {
		defer func() { _ = closer.Close() }()
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(
		http.MethodPost,
		"/panel-api/setup/complete",
		strings.NewReader(`{"setup_code":"0123456789abcdef0123456789abcdef","panel_token":"custom-panel-token-1234567890","register_token":"custom-register-token-1234567890"}`),
	)
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /panel-api/setup/complete status = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
	}

	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp["panel_token"] != "custom-panel-token-1234567890" || resp["register_token"] != "custom-register-token-1234567890" {
		t.Fatalf("unexpected custom tokens response: %+v", resp)
	}
}

func TestLoadFromEnvRefusesSetupModeWhenExistingInstanceStateDetected(t *testing.T) {
	t.Run("pre-existing panel.db in DataDir", func(t *testing.T) {
		clearSetupTokenEnv(t)
		dataDir := t.TempDir()
		t.Setenv("NRE_CONTROL_PLANE_DATA_DIR", dataDir)
		t.Setenv("NRE_DATABASE_DRIVER", "")
		t.Setenv("NRE_DATABASE_DSN", "")

		if err := os.WriteFile(filepath.Join(dataDir, "panel.db"), []byte("sqlite"), 0o600); err != nil {
			t.Fatalf("write panel.db: %v", err)
		}

		cfg, err := config.LoadFromEnv()
		if err == nil {
			t.Fatalf("expected error for pre-existing panel.db with unset tokens, got cfg.SetupMode=%v", cfg.SetupMode)
		}
		if !strings.Contains(err.Error(), "NRE_PANEL_TOKEN is required") || !strings.Contains(err.Error(), "panel.db") {
			t.Fatalf("unexpected error = %v", err)
		}
	})

	t.Run("pre-existing custom SQLite NRE_DATABASE_DSN file", func(t *testing.T) {
		clearSetupTokenEnv(t)
		dataDir := t.TempDir()
		dbDir := t.TempDir()
		customDB := filepath.Join(dbDir, "custom.sqlite")
		if err := os.WriteFile(customDB, []byte("sqlite"), 0o600); err != nil {
			t.Fatalf("write custom.sqlite: %v", err)
		}

		t.Setenv("NRE_CONTROL_PLANE_DATA_DIR", dataDir)
		t.Setenv("NRE_DATABASE_DRIVER", "sqlite")
		t.Setenv("NRE_DATABASE_DSN", "file:"+customDB+"?_busy_timeout=5000")

		cfg, err := config.LoadFromEnv()
		if err == nil {
			t.Fatalf("expected error for existing custom SQLite DSN with unset tokens, got cfg.SetupMode=%v", cfg.SetupMode)
		}
		if !strings.Contains(err.Error(), "NRE_PANEL_TOKEN is required") || !strings.Contains(err.Error(), customDB) {
			t.Fatalf("unexpected error = %v", err)
		}
	})

	t.Run("legacy state.json in DataDir", func(t *testing.T) {
		clearSetupTokenEnv(t)
		dataDir := t.TempDir()
		t.Setenv("NRE_CONTROL_PLANE_DATA_DIR", dataDir)
		t.Setenv("NRE_DATABASE_DRIVER", "")
		t.Setenv("NRE_DATABASE_DSN", "")

		if err := os.WriteFile(filepath.Join(dataDir, "state.json"), []byte("{}"), 0o600); err != nil {
			t.Fatalf("write state.json: %v", err)
		}

		if _, err := config.LoadFromEnv(); err == nil || !strings.Contains(err.Error(), "state.json") {
			t.Fatalf("expected error mentioning state.json, got %v", err)
		}
	})

	t.Run("external postgres database driver with unset tokens", func(t *testing.T) {
		clearSetupTokenEnv(t)
		dataDir := t.TempDir()
		t.Setenv("NRE_CONTROL_PLANE_DATA_DIR", dataDir)
		t.Setenv("NRE_DATABASE_DRIVER", "postgres")
		t.Setenv("NRE_DATABASE_DSN", "postgres://user:pass@127.0.0.1:5432/nre?sslmode=disable")

		cfg, err := config.LoadFromEnv()
		if err == nil {
			t.Fatalf("expected error for external postgres driver with unset tokens, got cfg.SetupMode=%v", cfg.SetupMode)
		}
		if !strings.Contains(err.Error(), "NRE_PANEL_TOKEN is required") || !strings.Contains(err.Error(), "postgres") {
			t.Fatalf("unexpected error = %v", err)
		}
	})

	t.Run("POST /api/setup/complete refuses when panel.db appears before completion", func(t *testing.T) {
		clearSetupTokenEnv(t)
		dataDir := t.TempDir()
		cfg := config.Default()
		cfg.DataDir = dataDir
		cfg.SetupMode = true
		cfg.EnableLocalAgent = false
		cfg.TrafficStatsEnabled = false

		var logBuf bytes.Buffer
		handler, err := NewRouter(Dependencies{
			Config:      cfg,
			SetupCode:   "0123456789abcdef0123456789abcdef",
			SetupLogger: log.New(&logBuf, "", 0),
		})
		if err != nil {
			t.Fatalf("NewRouter() error = %v", err)
		}
		if closer, ok := handler.(interface{ Close() error }); ok {
			defer func() { _ = closer.Close() }()
		}

		if err := os.WriteFile(filepath.Join(dataDir, "panel.db"), []byte("sqlite"), 0o600); err != nil {
			t.Fatalf("write panel.db: %v", err)
		}

		rec := httptest.NewRecorder()
		req := httptest.NewRequest(
			http.MethodPost,
			"/api/setup/complete",
			strings.NewReader(`{"setup_code":"0123456789abcdef0123456789abcdef"}`),
		)
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusConflict {
			t.Fatalf("POST /api/setup/complete with pre-existing panel.db status = %d, want 409 (body=%s)", rec.Code, rec.Body.String())
		}
		if _, statErr := os.Stat(config.BootstrapFilePath(dataDir)); !os.IsNotExist(statErr) {
			t.Fatalf("bootstrap.json must not be written when existing state is detected")
		}
	})
}
