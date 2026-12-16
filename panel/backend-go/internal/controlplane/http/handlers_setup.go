package http

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/secrets"
)

const (
	setupMaxBodyBytes        = 64 * 1024
	setupMinCustomTokenLen   = 16
	setupDefaultMaxAttempts  = 5
	setupDefaultGlobalMax    = 20
	setupDefaultWindow       = time.Minute
	setupCodeByteLength      = 16
	setupGeneratedTokenBytes = 32
)

type setupCompleteRequest struct {
	SetupCode     string `json:"setup_code"`
	PanelToken    string `json:"panel_token,omitempty"`
	RegisterToken string `json:"register_token,omitempty"`
}

type setupModeHandler struct {
	baseDeps      Dependencies
	setupMux      *http.ServeMux
	onComplete    func(context.Context, config.Config) (http.Handler, error)
	now           func() time.Time
	maxAttempts   int
	globalMax     int
	attemptWindow time.Duration

	mu             sync.Mutex
	setupCode      string
	failedByClient map[string][]time.Time
	failedGlobal   []time.Time
	completed      atomic.Bool
	activeHandler  atomic.Pointer[http.Handler]
}

func newSetupModeHandler(deps Dependencies) (*setupModeHandler, error) {
	setupCode := strings.TrimSpace(deps.SetupCode)
	if setupCode == "" {
		generated, err := generateSetupCode()
		if err != nil {
			return nil, fmt.Errorf("generate setup code: %w", err)
		}
		setupCode = generated
	}
	logger := deps.SetupLogger
	if logger == nil {
		logger = log.Default()
	}
	logger.Println("[setup] ============================================================")
	logger.Println("[setup] First-run Setup Mode is active (no tokens or bootstrap.json)")
	logger.Printf("[setup] One-time Setup Code: %s", setupCode)
	logger.Println("[setup] Open the panel Web UI to complete initial setup.")
	logger.Println("[setup] ============================================================")

	nowFn := deps.SetupNow
	if nowFn == nil {
		nowFn = time.Now
	}
	maxAttempts := deps.SetupMaxAttempts
	if maxAttempts <= 0 {
		maxAttempts = setupDefaultMaxAttempts
	}
	attemptWindow := deps.SetupAttemptWindow
	if attemptWindow <= 0 {
		attemptWindow = setupDefaultWindow
	}

	h := &setupModeHandler{
		baseDeps:       deps,
		onComplete:     deps.SetupOnComplete,
		now:            nowFn,
		maxAttempts:    maxAttempts,
		globalMax:      setupDefaultGlobalMax,
		attemptWindow:  attemptWindow,
		setupCode:      setupCode,
		failedByClient: make(map[string][]time.Time),
	}
	if h.globalMax < h.maxAttempts {
		h.globalMax = h.maxAttempts
	}
	if h.onComplete == nil {
		h.onComplete = func(_ context.Context, completedCfg config.Config) (http.Handler, error) {
			nextDeps := deps
			nextDeps.Config = completedCfg
			nextDeps.Config.SetupMode = false
			nextDeps.SetupCode = ""
			nextDeps.SetupOnComplete = nil
			return NewRouter(nextDeps)
		}
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", h.handleSetupHealth)
	for _, prefix := range []string{"/panel-api", "/api"} {
		mux.HandleFunc(prefix+"/health", h.handleSetupHealth)
		mux.HandleFunc(prefix+"/setup/status", h.handleSetupStatus)
		mux.HandleFunc(prefix+"/setup/complete", h.handleSetupComplete)
		mux.HandleFunc(prefix+"/", handleSetupRequired503)
	}
	mux.HandleFunc("/agent-api/", handleSetupRequired503)
	mux.Handle("/", deps.staticHandler())
	h.setupMux = mux

	return h, nil
}

func (h *setupModeHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h.completed.Load() {
		if next := h.activeHandler.Load(); next != nil {
			(*next).ServeHTTP(w, r)
			return
		}
	}
	h.setupMux.ServeHTTP(w, r)
}

func (h *setupModeHandler) Close() error {
	if next := h.activeHandler.Load(); next != nil {
		if closer, ok := (*next).(interface{ Close() error }); ok {
			return closer.Close()
		}
	}
	return nil
}

func (h *setupModeHandler) handleSetupHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeJSON(w, http.StatusMethodNotAllowed, errorPayload("method not allowed"))
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":             true,
		"role":           "master",
		"setup_required": !h.completed.Load(),
	})
}

func (h *setupModeHandler) handleSetupStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeJSON(w, http.StatusMethodNotAllowed, errorPayload("method not allowed"))
		return
	}
	completed := h.completed.Load()
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":             true,
		"setup_required": !completed,
		"completed":      completed,
	})
}

func handleSetupCompletedStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeJSON(w, http.StatusMethodNotAllowed, errorPayload("method not allowed"))
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":             true,
		"setup_required": false,
		"completed":      true,
	})
}

func handleSetupAlreadyCompleted(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, errorPayload("method not allowed"))
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusConflict, errorPayloadCode("setup_already_completed", "Setup has already been completed"))
}

func handleSetupRequired503(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusServiceUnavailable, errorPayloadCode(
		"setup_required",
		"Control plane setup is not complete. Complete the first-run setup wizard first.",
	))
}

func (h *setupModeHandler) handleSetupComplete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, errorPayload("method not allowed"))
		return
	}
	w.Header().Set("Cache-Control", "no-store")

	if h.completed.Load() {
		writeJSON(w, http.StatusConflict, errorPayloadCode("setup_already_completed", "Setup has already been completed"))
		return
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	if h.completed.Load() {
		writeJSON(w, http.StatusConflict, errorPayloadCode("setup_already_completed", "Setup has already been completed"))
		return
	}

	clientKey := setupClientKey(r)
	now := h.now()
	if retryAfter, throttled := h.checkThrottleLocked(clientKey, now); throttled {
		secs := int(retryAfter.Seconds())
		if secs < 1 {
			secs = 1
		}
		w.Header().Set("Retry-After", strconv.Itoa(secs))
		writeJSON(w, http.StatusTooManyRequests, errorPayloadCode(
			"too_many_attempts",
			"Too many invalid setup attempts. Please wait and try again.",
		))
		return
	}

	limitedBody := io.LimitReader(r.Body, setupMaxBodyBytes+1)
	rawBody, err := io.ReadAll(limitedBody)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorPayload("invalid request body"))
		return
	}
	if len(rawBody) > setupMaxBodyBytes {
		writeJSON(w, http.StatusRequestEntityTooLarge, errorPayload("request body too large"))
		return
	}

	var req setupCompleteRequest
	decoder := json.NewDecoder(strings.NewReader(string(rawBody)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, errorPayload("invalid JSON payload"))
		return
	}

	presentedCode := strings.TrimSpace(req.SetupCode)
	if !constantTimeEqualString(h.setupCode, presentedCode) {
		h.recordFailureLocked(clientKey, now)
		writeJSON(w, http.StatusForbidden, errorPayloadCode("invalid_setup_code", "Invalid setup code"))
		return
	}

	panelToken, err := resolveSetupToken(req.PanelToken, "panel_token")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorPayloadCode("invalid_token", err.Error()))
		return
	}
	registerToken, err := resolveSetupToken(req.RegisterToken, "register_token")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorPayloadCode("invalid_token", err.Error()))
		return
	}

	persistVaultKey := ""
	if strings.TrimSpace(os.Getenv("PANEL_VAULT_MASTER_KEY")) == "" {
		generatedKey, keyErr := secrets.GenerateMasterKey()
		if keyErr != nil {
			writeJSON(w, http.StatusInternalServerError, errorPayload("failed to generate vault master key"))
			return
		}
		persistVaultKey = generatedKey
	}

	bootstrapPath := config.BootstrapFilePath(h.baseDeps.Config.DataDir)
	if bootstrapPath != "" {
		if _, statErr := os.Stat(bootstrapPath); statErr == nil {
			writeJSON(w, http.StatusConflict, errorPayloadCode("setup_already_completed", "Setup has already been completed"))
			return
		}
	}
	if existingReason, stateErr := config.DetectExistingInstanceState(h.baseDeps.Config); stateErr != nil {
		writeJSON(w, http.StatusInternalServerError, errorPayload("failed to inspect existing instance state"))
		return
	} else if existingReason != "" {
		writeJSON(w, http.StatusConflict, errorPayloadCode("setup_already_completed", "Existing control plane state detected; setup is disabled"))
		return
	}

	bootstrap := config.BootstrapConfig{
		PanelToken:     panelToken,
		RegisterToken:  registerToken,
		VaultMasterKey: persistVaultKey,
		CompletedAt:    now.UTC().Format(time.RFC3339),
	}
	if err := config.WriteBootstrapConfig(h.baseDeps.Config.DataDir, bootstrap); err != nil {
		writeJSON(w, http.StatusInternalServerError, errorPayload("failed to persist bootstrap configuration"))
		return
	}

	completedCfg := h.baseDeps.Config
	completedCfg.SetupMode = false
	completedCfg.PanelToken = panelToken
	completedCfg.RegisterToken = registerToken
	completedCfg.VaultMasterKey = persistVaultKey

	nextHandler, err := h.onComplete(r.Context(), completedCfg)
	if err != nil {
		if bootstrapPath != "" {
			_ = os.Remove(bootstrapPath)
		}
		writeJSON(w, http.StatusInternalServerError, errorPayload("failed to initialize control plane: "+err.Error()))
		return
	}
	if nextHandler == nil {
		if bootstrapPath != "" {
			_ = os.Remove(bootstrapPath)
		}
		writeJSON(w, http.StatusInternalServerError, errorPayload("failed to initialize control plane handler"))
		return
	}

	h.activeHandler.Store(&nextHandler)
	h.setupCode = ""
	h.failedByClient = nil
	h.failedGlobal = nil
	h.completed.Store(true)

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":             true,
		"setup_required": false,
		"completed":      true,
		"panel_token":    panelToken,
		"register_token": registerToken,
	})
}

func (h *setupModeHandler) checkThrottleLocked(clientKey string, now time.Time) (time.Duration, bool) {
	cutoff := now.Add(-h.attemptWindow)
	h.failedGlobal = pruneTimestamps(h.failedGlobal, cutoff)
	if len(h.failedGlobal) >= h.globalMax {
		return h.failedGlobal[0].Add(h.attemptWindow).Sub(now), true
	}
	attempts := pruneTimestamps(h.failedByClient[clientKey], cutoff)
	if len(attempts) == 0 {
		delete(h.failedByClient, clientKey)
	} else {
		h.failedByClient[clientKey] = attempts
	}
	if len(attempts) >= h.maxAttempts {
		return attempts[0].Add(h.attemptWindow).Sub(now), true
	}
	return 0, false
}

func (h *setupModeHandler) recordFailureLocked(clientKey string, now time.Time) {
	cutoff := now.Add(-h.attemptWindow)
	h.failedGlobal = append(pruneTimestamps(h.failedGlobal, cutoff), now)
	attempts := pruneTimestamps(h.failedByClient[clientKey], cutoff)
	h.failedByClient[clientKey] = append(attempts, now)
}

func pruneTimestamps(items []time.Time, cutoff time.Time) []time.Time {
	idx := 0
	for idx < len(items) && !items[idx].After(cutoff) {
		idx++
	}
	if idx == 0 {
		return items
	}
	return append([]time.Time(nil), items[idx:]...)
}

func setupClientKey(r *http.Request) string {
	if r == nil {
		return "unknown"
	}
	addr := strings.TrimSpace(r.RemoteAddr)
	if addr == "" {
		return "unknown"
	}
	host, _, err := net.SplitHostPort(addr)
	if err == nil && strings.TrimSpace(host) != "" {
		return strings.TrimSpace(host)
	}
	return addr
}

func constantTimeEqualString(expected, presented string) bool {
	if expected == "" || presented == "" {
		return false
	}
	if len(expected) != len(presented) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(expected), []byte(presented)) == 1
}

func generateSetupCode() (string, error) {
	buf := make([]byte, setupCodeByteLength)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func generateSetupToken() (string, error) {
	buf := make([]byte, setupGeneratedTokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func resolveSetupToken(raw string, fieldName string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		token, err := generateSetupToken()
		if err != nil {
			return "", fmt.Errorf("generate %s: %w", fieldName, err)
		}
		return token, nil
	}
	if len(trimmed) < setupMinCustomTokenLen {
		return "", fmt.Errorf("%s must be at least %d characters", fieldName, setupMinCustomTokenLen)
	}
	if config.IsPlaceholderToken(trimmed) {
		return "", fmt.Errorf("%s must not use a placeholder value", fieldName)
	}
	return trimmed, nil
}
