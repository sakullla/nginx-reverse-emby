package http

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

const (
	maxAuditBodyPreviewBytes = 16 << 10
	auditRedactedValue       = "[REDACTED]"
)

var (
	auditSensitiveKeyFragments = []string{
		"password",
		"passwd",
		"pwd",
		"token",
		"secret",
		"credential",
		"authorization",
		"cookie",
		"private_key",
		"private-key",
		"key_pem",
		"cert_pem",
		"passphrase",
		"api_key",
		"apikey",
		"webhook_secret",
		"bot_token",
		"proxy_url",
		"device_key",
		"smtp_pass",
		"vault_master",
	}
	auditInlineSecretPattern = regexp.MustCompile(`(?i)\b(bearer|basic)\s+[A-Za-z0-9._~+/=-]{4,}`)
	auditURLUserInfoPattern  = regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://)([^/\s@:]+):([^/\s@]+)@`)
)

type auditStatusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *auditStatusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *auditStatusRecorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (r *auditStatusRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}

func (d Dependencies) withCRUDMutationAudit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isMutatingMethod(r.Method) {
			next.ServeHTTP(w, r)
			return
		}
		action, targetKind, targetID, shouldAudit := classifyCRUDAuditRoute(r.Method, r.URL.Path)
		if !shouldAudit {
			next.ServeHTTP(w, r)
			return
		}
		if d.AccessManager == nil && d.AuditStore == nil {
			next.ServeHTTP(w, r)
			return
		}

		// Peek JSON request body (bounded) so we can log a strictly redacted
		// summary while keeping r.Body intact for the handler.
		var bodySummary any
		if r.Body != nil && strings.Contains(strings.ToLower(r.Header.Get("Content-Type")), "application/json") {
			raw, _ := io.ReadAll(io.LimitReader(r.Body, maxAuditBodyPreviewBytes+1))
			if len(raw) > 0 {
				r.Body = io.NopCloser(io.MultiReader(bytes.NewReader(raw), r.Body))
				if len(raw) <= maxAuditBodyPreviewBytes {
					var parsed any
					if json.Unmarshal(raw, &parsed) == nil {
						bodySummary = sanitizeAuditValue("", parsed)
					}
				}
			}
		}

		rec := &auditStatusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)

		actor, ok := actorFromRequest(r)
		if !ok {
			actor = authz.BootstrapActor()
		}
		result := "succeeded"
		errorClass := ""
		switch {
		case rec.status == http.StatusUnauthorized || rec.status == http.StatusForbidden:
			result = "denied"
			errorClass = http.StatusText(rec.status)
		case rec.status >= 400:
			result = "failed"
			errorClass = http.StatusText(rec.status)
		}

		meta := map[string]any{
			"method":      r.Method,
			"path":        sanitizeAuditString(r.URL.Path),
			"status_code": rec.status,
			"remote_ip":   auditRemoteIP(r),
		}
		if bodySummary != nil {
			meta["request"] = bodySummary
		}

		d.recordCRUDAuditEvent(r.Context(), actor, action, targetKind, targetID, result, errorClass, meta)
	})
}

func (d Dependencies) recordCRUDAuditEvent(
	ctx context.Context,
	actor authz.Actor,
	action, targetKind, targetID, result, errorClass string,
	metadata map[string]any,
) {
	redacted := sanitizeAuditMap(metadata)
	encoded, err := json.Marshal(redacted)
	if err != nil {
		encoded = []byte("{}")
	}
	row := storage.AuditEventRow{
		ActorID:         actor.ID,
		SessionID:       actor.SessionID,
		Action:          action,
		TargetKind:      targetKind,
		TargetID:        targetID,
		ResourceGroupID: authz.DefaultResourceGroup,
		CorrelationID:   strings.TrimSpace(rCorrelationID(ctx)),
		Result:          result,
		ErrorClass:      errorClass,
		MetadataJSON:    string(encoded),
		CreatedAt:       time.Now().UTC(),
	}
	if d.AuditStore != nil {
		_ = d.AuditStore.AppendAuditEvent(ctx, row)
		return
	}
	if d.AccessManager != nil {
		_ = d.AccessManager.Audit(ctx, actor, action, targetKind, targetID, authz.DefaultResourceGroup, result, errorClass, redacted)
	}
}

func rCorrelationID(ctx context.Context) string {
	return ""
}

func isMutatingMethod(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

func crudVerbForMethod(method string) string {
	switch method {
	case http.MethodPost:
		return "create"
	case http.MethodPut, http.MethodPatch:
		return "update"
	case http.MethodDelete:
		return "delete"
	default:
		return strings.ToLower(method)
	}
}

func classifyCRUDAuditRoute(method, rawPath string) (action, targetKind, targetID string, ok bool) {
	parts := strings.Split(strings.Trim(rawPath, "/"), "/")
	if len(parts) > 0 && (parts[0] == "api" || parts[0] == "panel-api") {
		parts = parts[1:]
	}
	if len(parts) == 0 {
		return "", "", "", false
	}

	// Auth and access routes already emit explicit structured audit events via AccessManager.
	switch parts[0] {
	case "auth", "access", "health", "metrics":
		return "", "", "", false
	}

	verb := crudVerbForMethod(method)
	switch parts[0] {
	case "agents":
		if len(parts) >= 2 && (parts[1] == "heartbeat" || parts[1] == "task-stream" || parts[1] == "register" || parts[1] == "monitor-stream") {
			return "", "", "", false
		}
		if len(parts) == 2 {
			return "agent." + verb, "agent", parts[1], true
		}
		if len(parts) >= 3 {
			agentID := parts[1]
			switch parts[2] {
			case "relay-listeners":
				id := agentID
				if len(parts) >= 4 {
					id = agentID + ":" + parts[3]
				}
				return "relay_listener." + verb, "relay_listener", id, true
			case "certificates":
				id := agentID
				if len(parts) >= 4 {
					id = parts[3]
				}
				if len(parts) >= 5 && parts[4] == "issue" {
					return "certificate.issue", "certificate", id, true
				}
				return "certificate." + verb, "certificate", id, true
			case "apply":
				return "agent.apply", "agent", agentID, true
			case "revisions":
				if len(parts) >= 4 && parts[3] == "rollback" {
					return "agent.revision_rollback", "agent", agentID, true
				}
				return "agent.revision_" + verb, "agent", agentID, true
			case "traffic-policy":
				return "traffic_policy." + verb, "agent", agentID, true
			case "traffic-calibration":
				return "traffic.calibrate", "agent", agentID, true
			case "traffic-cleanup":
				return "traffic.cleanup", "agent", agentID, true
			}
		}
		return "agent." + verb, "agent", strings.Join(parts[1:], "/"), true

	case "apply":
		return "agent.apply", "agent", "local", true

	case "services":
		return classifyServiceAuditRoute(verb, parts)

	case "certificates":
		id := ""
		if len(parts) >= 2 {
			id = parts[1]
		}
		if len(parts) >= 3 && parts[2] == "issue" {
			return "certificate.issue", "certificate", id, true
		}
		return "certificate." + verb, "certificate", id, true

	case "egress-profiles":
		id := ""
		if len(parts) >= 2 {
			id = parts[1]
		}
		return "egress_profile." + verb, "egress_profile", id, true

	case "alerts":
		if len(parts) >= 2 && parts[1] == "channels" {
			if len(parts) == 3 && parts[2] == "test" {
				return "alert_channel.test_draft", "alert_channel", "draft", true
			}
			id := ""
			if len(parts) >= 3 {
				id = parts[2]
			}
			if len(parts) >= 4 && parts[3] == "test" {
				return "alert_channel.test", "alert_channel", id, true
			}
			return "alert_channel." + verb, "alert_channel", id, true
		}
		if len(parts) == 2 && parts[1] == "deliveries" && method == http.MethodDelete {
			return "alert_delivery.clear", "alert_delivery", "all", true
		}
		if len(parts) >= 4 && parts[1] == "deliveries" && parts[3] == "retry" {
			return "alert_delivery.retry", "alert_delivery", parts[2], true
		}
		if len(parts) == 2 && parts[1] == "mute" {
			if method == http.MethodDelete {
				return "alert_mute.clear", "alert_mute", "global", true
			}
			return "alert_mute." + verb, "alert_mute", "global", true
		}
		return "alert." + verb, "alert", strings.Join(parts[1:], "/"), true

	case "telegram":
		if len(parts) >= 2 && parts[1] == "webhook" {
			return "", "", "", false
		}
		if len(parts) >= 2 && parts[1] == "bots" {
			if len(parts) == 3 && parts[2] == "verify" {
				return "telegram.bot.verify", "telegram_bot", "draft", true
			}
			id := ""
			if len(parts) >= 3 {
				id = parts[2]
			}
			if len(parts) >= 4 {
				switch parts[3] {
				case "test":
					return "telegram.bot.test", "telegram_bot", id, true
				case "sync-commands":
					return "telegram.bot.sync_commands", "telegram_bot", id, true
				case "toggle":
					return "telegram.bot.toggle", "telegram_bot", id, true
				case "bindings":
					return "telegram.binding." + verb, "telegram_bot", id, true
				case "pairing-codes":
					if len(parts) >= 6 && (parts[5] == "approve" || parts[5] == "reject") {
						return "telegram.pairing." + parts[5], "telegram_bot", id, true
					}
					return "telegram.pairing." + verb, "telegram_bot", id, true
				}
			}
			return "telegram.bot." + verb, "telegram_bot", id, true
		}
		return "telegram." + verb, "telegram_bot", strings.Join(parts[1:], "/"), true

	case "version-policies":
		id := ""
		if len(parts) >= 2 {
			id = parts[1]
		}
		return "version_policy." + verb, "version_policy", id, true

	case "datasets":
		id := ""
		if len(parts) >= 2 {
			id = parts[1]
		}
		return "dataset." + verb, "dataset", id, true

	case "system":
		if len(parts) >= 2 && parts[1] == "backup" {
			sub := verb
			if len(parts) >= 3 {
				sub = strings.ReplaceAll(parts[2], "-", "_")
			}
			return "system.backup." + sub, "system", "backup", true
		}
		return "system." + verb, "system", strings.Join(parts[1:], "/"), true

	case "pki":
		id := strings.Join(parts[1:], "/")
		return "pki." + verb, "pki", id, true

	case "plugins":
		id := ""
		if len(parts) >= 2 {
			id = parts[1]
		}
		if len(parts) >= 3 {
			return "plugin." + strings.ReplaceAll(parts[2], "-", "_"), "plugin", id, true
		}
		return "plugin." + verb, "plugin", id, true

	case "marketplace":
		id := ""
		if len(parts) >= 3 {
			id = parts[2]
		}
		return "marketplace." + verb, "marketplace", id, true

	default:
		return parts[0] + "." + verb, parts[0], strings.Join(parts[1:], "/"), true
	}
}

func auditRemoteIP(r *http.Request) string {
	if r == nil {
		return ""
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil {
		return host
	}
	return strings.TrimSpace(r.RemoteAddr)
}

func isAuditSensitiveKey(key string) bool {
	lower := strings.ToLower(strings.TrimSpace(key))
	if lower == "" {
		return false
	}
	switch lower {
	case "secrets", "secret_ref", "basic_auth", "proxy_entry_auth", "users", "value", "key":
		return true
	}
	for _, frag := range auditSensitiveKeyFragments {
		if strings.Contains(lower, frag) {
			return true
		}
	}
	return false
}

func sanitizeAuditString(s string) string {
	s = auditURLUserInfoPattern.ReplaceAllString(s, "${1}"+auditRedactedValue+"@")
	s = auditInlineSecretPattern.ReplaceAllString(s, "${1} "+auditRedactedValue)
	if len(s) > 512 {
		s = s[:512]
	}
	return s
}

func sanitizeAuditMap(m map[string]any) map[string]any {
	if len(m) == 0 {
		return map[string]any{}
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = sanitizeAuditValue(k, v)
	}
	return out
}

func sanitizeAuditValue(key string, value any) any {
	if key != "" && isAuditSensitiveKey(key) {
		return auditRedactedValue
	}
	switch typed := value.(type) {
	case map[string]any:
		return sanitizeAuditMap(typed)
	case []any:
		limit := len(typed)
		if limit > 32 {
			limit = 32
		}
		out := make([]any, 0, limit)
		for i := 0; i < limit; i++ {
			out = append(out, sanitizeAuditValue("", typed[i]))
		}
		return out
	case string:
		return sanitizeAuditString(typed)
	default:
		return value
	}
}

// classifyServiceAuditRoute names service center audit actions:
// service.create/update/delete/retry/diagnose/cutover/batch. Preview and
// preflight are read-only checks and are not audited.
func classifyServiceAuditRoute(verb string, parts []string) (string, string, string, bool) {
	if len(parts) == 1 {
		return "service." + verb, "service", "", true
	}
	switch parts[1] {
	case "preview", "preflight":
		return "", "", "", false
	case "batch":
		return "service.batch", "service", "batch", true
	}
	id := parts[1]
	if len(parts) == 2 {
		return "service." + verb, "service", id, true
	}
	switch parts[2] {
	case "cutover":
		return "service.cutover", "service", id, true
	case "diagnose", "retry":
		return "service." + parts[2], "service", id, true
	}
	return "service." + strings.ReplaceAll(parts[2], "-", "_"), "service", id, true
}
