package http

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/revision"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/secrets"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

const panelTokenCookie = "nre_panel_token"

func (d Dependencies) isPanelAuthorized(r *http.Request) bool {
	_, err := d.authenticatePanelRequest(r)
	return err == nil
}

func (d Dependencies) requirePanelToken(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		actor, err := d.authenticatePanelRequest(r)
		if err != nil {
			if shouldRedirectPluginPageToLogin(r) {
				http.Redirect(w, r, d.panelLoginLocation(r), http.StatusFound)
				return
			}
			if errors.Is(err, authz.ErrUnauthorized) || errors.Is(err, authz.ErrInvalidCredentials) {
				writeJSON(w, http.StatusUnauthorized, errorPayloadCode("authentication_required", "Unauthorized: invalid or missing session credential"))
			} else {
				writeAccessError(w, err)
			}
			return
		}
		ctx := context.WithValue(r.Context(), actorContextKey{}, actor)
		correlationID := strings.TrimSpace(r.Header.Get("X-Request-ID"))
		ctx = authz.WithCorrelationID(ctx, correlationID)
		ctx = storage.WithQuotaActor(ctx, storage.QuotaActor{UserID: actor.ID, SessionID: actor.SessionID, CorrelationID: correlationID, Bootstrap: actor.Bootstrap})
		ctx, _ = revision.WithMutationContext(ctx, revision.MutationContextOptions{
			IdempotencyScope: panelIdentityIdempotencyScope(r, actor),
			IdempotencyKey:   r.Header.Get("Idempotency-Key"),
		})
		if d.AccessManager != nil {
			ctx = service.WithResourceAuthorizer(ctx, func(checkCtx context.Context, kind, id string) error {
				if actor.Bootstrap {
					return nil
				}
				return d.AccessManager.AuthorizeResource(checkCtx, actor, authz.PermissionResourceWrite, kind, id)
			})
		}
		r = r.WithContext(ctx)
		if d.AccessManager != nil && !actor.Bootstrap {
			permission := requestPermission(r)
			if kind, id, ok := d.requestResource(r.Method, r.URL.Path); ok {
				kind, id = d.resolveServiceResource(r.Context(), kind, id)
				err = d.AccessManager.AuthorizeResource(r.Context(), actor, permission, kind, id)
			} else {
				err = d.AccessManager.Authorize(r.Context(), actor, permission, "api", r.URL.Path, "")
			}
			if err != nil {
				specializedHandler := strings.Contains(r.URL.Path, "/access/") || strings.Contains(r.URL.Path, "/auth/")
				if !specializedHandler || errors.Is(err, authz.ErrAuditUnavailable) {
					writeAccessError(w, err)
					return
				}
			}
		}
		if d.replayPanelMutation(w, r) {
			return
		}
		d.withCRUDMutationAudit(next).ServeHTTP(w, r)
	})
}

const (
	metricsVaultSecretNamePrimary = "system.metrics_token"
	metricsVaultSecretNameLegacy  = "metrics_token"
	metricsVaultSecretPurpose     = "metrics_scrape"
)

type cachedMetricsVaultToken struct {
	secretID string
	version  uint64
	digest   [32]byte
}

var (
	metricsVaultCacheMu sync.RWMutex
	metricsVaultCache   = map[*secrets.Vault]cachedMetricsVaultToken{}
)

// requireMetricsOrPanelToken allows the dedicated read-only NRE_METRICS_TOKEN
// (from environment or Secret Vault) ONLY on GET/HEAD /api/metrics and
// /panel-api/metrics. All other methods or tokens fall through to
// requirePanelToken, and NRE_METRICS_TOKEN is strictly rejected everywhere else.
func (d Dependencies) requireMetricsOrPanelToken(next http.Handler) http.Handler {
	panelProtected := d.requirePanelToken(next)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			if presented := presentedMetricsToken(r); presented != "" {
				if d.matchesMetricsToken(r.Context(), presented) {
					next.ServeHTTP(w, r)
					return
				}
			}
		}
		panelProtected.ServeHTTP(w, r)
	})
}

func presentedMetricsToken(r *http.Request) string {
	if token := strings.TrimSpace(r.Header.Get("X-Metrics-Token")); token != "" {
		return token
	}
	if auth := strings.TrimSpace(r.Header.Get("Authorization")); len(auth) > len("bearer ") && strings.EqualFold(auth[:len("bearer ")], "bearer ") {
		return strings.TrimSpace(auth[len("bearer "):])
	}
	return ""
}

func (d Dependencies) matchesMetricsToken(ctx context.Context, presented string) bool {
	if presented == "" {
		return false
	}
	if envToken := strings.TrimSpace(d.Config.MetricsToken); envToken != "" {
		return tokenMatches(envToken, presented)
	}
	if d.SecretVault == nil {
		return false
	}
	expectedDigest, ok := d.cachedMetricsTokenDigest(ctx)
	if !ok {
		return false
	}
	presentedDigest := sha256.Sum256([]byte(presented))
	return subtle.ConstantTimeCompare(expectedDigest[:], presentedDigest[:]) == 1
}

// cachedMetricsTokenDigest resolves the Vault-stored metrics token at most once
// per (secret.ID, secret.ActiveVersion), avoiding per-request SQLite writes and
// secret.use audit flooding on repeated or unauthenticated scrapes.
func (d Dependencies) cachedMetricsTokenDigest(ctx context.Context) ([32]byte, bool) {
	items, err := d.SecretVault.List(ctx, nil)
	if err != nil {
		return [32]byte{}, false
	}
	var matched *secrets.Metadata
	for i := range items {
		item := items[i]
		name := strings.ToLower(strings.TrimSpace(item.Name))
		purpose := strings.ToLower(strings.TrimSpace(item.Purpose))
		if name == metricsVaultSecretNamePrimary || name == metricsVaultSecretNameLegacy || purpose == metricsVaultSecretPurpose {
			matched = &item
			break
		}
	}
	if matched == nil {
		metricsVaultCacheMu.Lock()
		delete(metricsVaultCache, d.SecretVault)
		metricsVaultCacheMu.Unlock()
		return [32]byte{}, false
	}

	metricsVaultCacheMu.RLock()
	cached, exists := metricsVaultCache[d.SecretVault]
	metricsVaultCacheMu.RUnlock()
	if exists && cached.secretID == matched.ID && cached.version == matched.ActiveVersion {
		return cached.digest, true
	}

	raw, err := d.SecretVault.Resolve(ctx, secrets.OperationContext{
		ActorID:         "system:metrics-scrape",
		ResourceGroupID: matched.ResourceGroupID,
	}, matched.ID)
	if err != nil {
		return [32]byte{}, false
	}
	token := strings.TrimSpace(string(raw))
	clear(raw)
	if token == "" {
		return [32]byte{}, false
	}
	digest := sha256.Sum256([]byte(token))
	metricsVaultCacheMu.Lock()
	metricsVaultCache[d.SecretVault] = cachedMetricsVaultToken{
		secretID: matched.ID,
		version:  matched.ActiveVersion,
		digest:   digest,
	}
	metricsVaultCacheMu.Unlock()
	return digest, true
}

func panelIdentityIdempotencyScope(r *http.Request, actor authz.Actor) string {
	credentialIdentity := actor.SessionID
	if actor.Bootstrap {
		credentialIdentity = presentedPanelToken(r)
	}
	identity := actor.ID + "\x00" + credentialIdentity
	digest := sha256.Sum256([]byte(identity))
	return service.PanelIdempotencyScope + ".identity." + base64.RawURLEncoding.EncodeToString(digest[:])
}

type actorContextKey struct{}

func actorFromRequest(r *http.Request) (authz.Actor, bool) {
	actor, ok := r.Context().Value(actorContextKey{}).(authz.Actor)
	return actor, ok
}

func (d Dependencies) auditQuotaDenial(r *http.Request, err error, targetKind, targetID string) error {
	if !errors.Is(err, storage.ErrQuotaExceeded) || d.AccessManager == nil {
		return err
	}
	actor, ok := actorFromRequest(r)
	if !ok {
		return err
	}
	metadata := map[string]any(nil)
	resourceGroupID := ""
	var quotaErr *storage.QuotaExceededError
	if errors.As(err, &quotaErr) {
		metadata = map[string]any{"decision": quotaErr.Decision}
		resourceGroupID = quotaErr.Decision.ResourceGroupID
	}
	auditErr := d.AccessManager.Audit(r.Context(), actor, "quota.consume", targetKind, targetID, resourceGroupID, "denied", "quota_exceeded", metadata)
	return errors.Join(err, auditErr)
}

func (d Dependencies) authenticatePanelRequest(r *http.Request) (authz.Actor, error) {
	sessionToken := strings.TrimSpace(r.Header.Get("X-Panel-Session"))
	if authorization := strings.TrimSpace(r.Header.Get("Authorization")); strings.HasPrefix(strings.ToLower(authorization), "bearer ") {
		sessionToken = strings.TrimSpace(authorization[len("Bearer "):])
	}
	if sessionToken != "" && d.AccessManager != nil {
		return d.AccessManager.AuthenticateSession(r.Context(), sessionToken)
	}
	bootstrapEnabled := !strings.EqualFold(strings.TrimSpace(os.Getenv("PANEL_BOOTSTRAP_TOKEN_ENABLED")), "false")
	if bootstrapEnabled && d.Config.PanelToken != "" && tokenMatches(d.Config.PanelToken, presentedPanelToken(r)) {
		return authz.BootstrapActor(), nil
	}
	if d.Config.PanelToken == "" && d.AccessManager == nil {
		return authz.BootstrapActor(), nil
	}
	return authz.Actor{}, authz.ErrUnauthorized
}

func requestPermission(r *http.Request) string {
	path := r.URL.Path
	pluginPath := strings.Contains(path, "/plugins/") || strings.HasSuffix(strings.TrimRight(path, "/"), "/plugins")
	if pluginPath && (r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions) {
		return authz.PermissionResourceRead
	}
	if pluginPath && strings.Contains(path, "/instances/") && strings.Contains(path, "/actions/") {
		return authz.PermissionResourceWrite
	}
	if pluginPath && r.Method == http.MethodDelete && strings.Contains(path, "/instances/") {
		return authz.PermissionResourceWrite
	}
	if pluginPath && r.Method == http.MethodPost && strings.HasSuffix(strings.TrimRight(path, "/"), "/configure") {
		return authz.PermissionResourceWrite
	}
	if strings.Contains(path, "/system/backup/") || strings.Contains(path, "/pki/") || strings.Contains(path, "/marketplace/") || pluginPath ||
		(strings.Contains(path, "/version-policies") && r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions) {
		return authz.PermissionSystemAdmin
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
		return authz.PermissionResourceWrite
	}
	return authz.PermissionResourceRead
}

func (d Dependencies) requestResource(method, path string) (string, string, bool) {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) > 0 && (parts[0] == "api" || parts[0] == "panel-api") {
		parts = parts[1:]
	}
	if len(parts) == 1 {
		switch parts[0] {
		case "stats", "apply":
			return "agent", strings.TrimSpace(d.Config.LocalAgentID), true
		case "egress-profiles":
			if method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions {
				return "", "", false
			}
			return "resource_group", authz.DefaultResourceGroup, true
		}
	}
	if len(parts) < 2 {
		return "", "", false
	}
	kinds := map[string]string{
		"agents": "agent", "services": "service",
		"relay-listeners": "relay_listener", "certificates": "certificate", "egress-profiles": "egress_profile",
	}
	if parts[0] == "agents" && len(parts) >= 4 {
		if nestedKind, found := kinds[parts[2]]; found {
			if nestedKind == "relay_listener" && parts[3] == "options" && len(parts) == 4 {
				// Picker options for one node authorize against that node.
				return "agent", parts[1], true
			}
			if nestedKind == "certificate" {
				return nestedKind, parts[3], true
			}
			return nestedKind, parts[1] + ":" + parts[3], true
		}
	}
	kind, ok := kinds[parts[0]]
	if ok && len(parts) == 2 && parts[1] == "options" && (kind == "agent" || kind == "relay_listener") {
		// /agents/options and /relay-listeners/options are list endpoints:
		// they authorize like /agents and /relay-listeners and filter by
		// visibility in the handler.
		return "", "", false
	}
	if ok && parts[1] != "" && parts[1] != "monitor-stream" && parts[1] != "register" && parts[1] != "heartbeat" {
		if kind == "service" {
			// Collection actions (preview, batch) authorize their targets
			// in the handler.
			if _, err := strconv.Atoi(parts[1]); err != nil {
				return "", "", false
			}
		}
		return kind, parts[1], true
	}
	return "", "", false
}

func presentedPanelToken(r *http.Request) string {
	if token := strings.TrimSpace(r.Header.Get("X-Panel-Token")); token != "" {
		return token
	}
	cookie, err := r.Cookie(panelTokenCookie)
	if err != nil {
		return ""
	}
	presented, decodeErr := url.QueryUnescape(cookie.Value)
	if decodeErr != nil {
		return cookie.Value
	}
	return presented
}

func shouldRedirectPluginPageToLogin(r *http.Request) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	if !isPluginUIPage(r.URL.Path) {
		return false
	}
	accept := r.Header.Get("Accept")
	if strings.Contains(accept, "application/json") && !strings.Contains(accept, "text/html") {
		return false
	}
	return true
}

func (d Dependencies) panelLoginLocation(r *http.Request) string {
	base := strings.TrimRight(strings.TrimSpace(d.Config.PanelPublicPath), "/")
	return base + "/login?return=" + url.QueryEscape(r.URL.RequestURI())
}

func (d Dependencies) isRegisterAuthorized(r *http.Request, registerToken string) bool {
	if d.Config.RegisterToken == "" {
		return true
	}
	if tokenMatches(d.Config.RegisterToken, r.Header.Get("X-Register-Token")) {
		return true
	}
	return tokenMatches(d.Config.RegisterToken, registerToken)
}

func tokenMatches(expected string, presented string) bool {
	if expected == "" || presented == "" {
		return false
	}
	if len(expected) != len(presented) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(expected), []byte(presented)) == 1
}

func errorPayload(message string) map[string]any {
	return map[string]any{
		"ok":      false,
		"message": message,
	}
}

func errorPayloadCode(code, message string) map[string]any {
	return map[string]any{"ok": false, "code": code, "message": message}
}

func quotaErrorPayload(err error) map[string]any {
	payload := errorPayloadCode("quota_exceeded", "quota exceeded")
	var quotaErr *storage.QuotaExceededError
	if errors.As(err, &quotaErr) {
		payload["quota_context"] = quotaErr.Decision
	}
	return payload
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
