package http

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

// TelegramBotAPI is the management and webhook surface backed by TelegramBotService.
type TelegramBotAPI interface {
	ListBots(context.Context) ([]service.TelegramBot, service.TelegramOverview, error)
	GetBot(context.Context, string) (service.TelegramBot, error)
	CreateBot(context.Context, authz.Actor, service.TelegramBotInput) (service.TelegramBot, error)
	UpdateBot(context.Context, authz.Actor, string, service.TelegramBotInput) (service.TelegramBot, error)
	ToggleBot(context.Context, authz.Actor, string, *bool) (service.TelegramBot, error)
	DeleteBot(context.Context, authz.Actor, string, bool) error
	VerifyBotDraft(context.Context, service.TelegramBotVerifyInput) (service.TelegramBotVerifyResult, error)
	TestBot(context.Context, string) (service.TelegramBotVerifyResult, error)
	SyncBotCommands(context.Context, string) (service.TelegramBot, error)
	ListBindings(context.Context, string) ([]service.TelegramBotBinding, error)
	CreateBinding(context.Context, authz.Actor, string, service.TelegramBotBindingInput) (service.TelegramBotBinding, error)
	UpdateBinding(context.Context, authz.Actor, string, string, service.TelegramBotBindingInput) (service.TelegramBotBinding, error)
	DeleteBinding(context.Context, string, string) error
	ListPairingCodes(context.Context, string) ([]service.TelegramPairingCode, error)
	CreatePairingCode(context.Context, authz.Actor, string) (service.TelegramPairingCode, error)
	ApprovePairingCode(context.Context, authz.Actor, string, string, service.TelegramPairingApproveInput) (service.TelegramBotBinding, service.TelegramPairingCode, error)
	RejectPairingCode(context.Context, authz.Actor, string, string) (service.TelegramPairingCode, error)
	HandleWebhook(context.Context, string, string, []byte) error
}

func (d Dependencies) requireTelegramAdmin(w http.ResponseWriter, r *http.Request) (authz.Actor, bool) {
	actor, ok := actorFromRequest(r)
	if !ok {
		writeAccessError(w, authz.ErrUnauthorized)
		return authz.Actor{}, false
	}
	if !actor.Has(authz.PermissionSystemAdmin) {
		writeAccessError(w, authz.ErrForbidden)
		return authz.Actor{}, false
	}
	return actor, true
}

func (d Dependencies) handleTelegramBots(w http.ResponseWriter, r *http.Request) {
	actor, ok := d.requireTelegramAdmin(w, r)
	if !ok {
		return
	}
	if d.TelegramBotService == nil {
		writeJSON(w, http.StatusServiceUnavailable, errorPayload("telegram bot service unavailable"))
		return
	}
	switch r.Method {
	case http.MethodGet:
		bots, overview, err := d.TelegramBotService.ListBots(r.Context())
		if err != nil {
			status, payload := mapServiceError(err)
			writeJSON(w, status, payload)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":       true,
			"bots":     bots,
			"overview": overview,
		})
	case http.MethodPost:
		var input service.TelegramBotInput
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&input); err != nil {
			writeJSON(w, http.StatusBadRequest, errorPayload("invalid JSON body"))
			return
		}
		bot, err := d.TelegramBotService.CreateBot(r.Context(), actor, input)
		if err != nil {
			status, payload := mapServiceError(err)
			writeJSON(w, status, payload)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{
			"ok":  true,
			"bot": bot,
		})
	default:
		http.NotFound(w, r)
	}
}

func (d Dependencies) handleTelegramBotVerify(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	if _, ok := d.requireTelegramAdmin(w, r); !ok {
		return
	}
	if d.TelegramBotService == nil {
		writeJSON(w, http.StatusServiceUnavailable, errorPayload("telegram bot service unavailable"))
		return
	}
	var input service.TelegramBotVerifyInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, errorPayload("invalid JSON body"))
		return
	}
	result, err := d.TelegramBotService.VerifyBotDraft(r.Context(), input)
	if err != nil {
		status, payload := mapServiceError(err)
		writeJSON(w, status, payload)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"result": result,
	})
}

func (d Dependencies) handleTelegramBot(w http.ResponseWriter, r *http.Request) {
	actor, ok := d.requireTelegramAdmin(w, r)
	if !ok {
		return
	}
	if d.TelegramBotService == nil {
		writeJSON(w, http.StatusServiceUnavailable, errorPayload("telegram bot service unavailable"))
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeJSON(w, http.StatusBadRequest, errorPayload("invalid telegram bot id"))
		return
	}
	switch r.Method {
	case http.MethodGet:
		bot, err := d.TelegramBotService.GetBot(r.Context(), id)
		if err != nil {
			status, payload := mapServiceError(err)
			writeJSON(w, status, payload)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":  true,
			"bot": bot,
		})
	case http.MethodPut:
		var input service.TelegramBotInput
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&input); err != nil {
			writeJSON(w, http.StatusBadRequest, errorPayload("invalid JSON body"))
			return
		}
		bot, err := d.TelegramBotService.UpdateBot(r.Context(), actor, id, input)
		if err != nil {
			status, payload := mapServiceError(err)
			writeJSON(w, status, payload)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":  true,
			"bot": bot,
		})
	case http.MethodDelete:
		rawForce := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("force")))
		force := rawForce == "true" || rawForce == "1" || rawForce == "yes"
		if err := d.TelegramBotService.DeleteBot(r.Context(), actor, id, force); err != nil {
			status, payload := mapServiceError(err)
			writeJSON(w, status, payload)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	default:
		http.NotFound(w, r)
	}
}

func (d Dependencies) handleTelegramBotTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	if _, ok := d.requireTelegramAdmin(w, r); !ok {
		return
	}
	if d.TelegramBotService == nil {
		writeJSON(w, http.StatusServiceUnavailable, errorPayload("telegram bot service unavailable"))
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeJSON(w, http.StatusBadRequest, errorPayload("invalid telegram bot id"))
		return
	}
	result, err := d.TelegramBotService.TestBot(r.Context(), id)
	if err != nil {
		status, payload := mapServiceError(err)
		writeJSON(w, status, payload)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"result": result,
	})
}

func (d Dependencies) handleTelegramBotSyncCommands(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	if _, ok := d.requireTelegramAdmin(w, r); !ok {
		return
	}
	if d.TelegramBotService == nil {
		writeJSON(w, http.StatusServiceUnavailable, errorPayload("telegram bot service unavailable"))
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeJSON(w, http.StatusBadRequest, errorPayload("invalid telegram bot id"))
		return
	}
	bot, err := d.TelegramBotService.SyncBotCommands(r.Context(), id)
	if err != nil {
		status, payload := mapServiceError(err)
		writeJSON(w, status, payload)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":  true,
		"bot": bot,
	})
}

func (d Dependencies) handleTelegramBotToggle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	actor, ok := d.requireTelegramAdmin(w, r)
	if !ok {
		return
	}
	if d.TelegramBotService == nil {
		writeJSON(w, http.StatusServiceUnavailable, errorPayload("telegram bot service unavailable"))
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeJSON(w, http.StatusBadRequest, errorPayload("invalid telegram bot id"))
		return
	}
	var body struct {
		Enabled *bool `json:"enabled,omitempty"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body)
	}
	bot, err := d.TelegramBotService.ToggleBot(r.Context(), actor, id, body.Enabled)
	if err != nil {
		status, payload := mapServiceError(err)
		writeJSON(w, status, payload)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":  true,
		"bot": bot,
	})
}

func (d Dependencies) handleTelegramBindings(w http.ResponseWriter, r *http.Request) {
	actor, ok := d.requireTelegramAdmin(w, r)
	if !ok {
		return
	}
	if d.TelegramBotService == nil {
		writeJSON(w, http.StatusServiceUnavailable, errorPayload("telegram bot service unavailable"))
		return
	}
	botID := strings.TrimSpace(r.PathValue("id"))
	if botID == "" {
		writeJSON(w, http.StatusBadRequest, errorPayload("invalid telegram bot id"))
		return
	}
	switch r.Method {
	case http.MethodGet:
		bindings, err := d.TelegramBotService.ListBindings(r.Context(), botID)
		if err != nil {
			status, payload := mapServiceError(err)
			writeJSON(w, status, payload)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":       true,
			"bindings": bindings,
		})
	case http.MethodPost:
		var input service.TelegramBotBindingInput
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&input); err != nil {
			writeJSON(w, http.StatusBadRequest, errorPayload("invalid JSON body"))
			return
		}
		binding, err := d.TelegramBotService.CreateBinding(r.Context(), actor, botID, input)
		if err != nil {
			status, payload := mapServiceError(err)
			writeJSON(w, status, payload)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{
			"ok":      true,
			"binding": binding,
		})
	default:
		http.NotFound(w, r)
	}
}

func (d Dependencies) handleTelegramBinding(w http.ResponseWriter, r *http.Request) {
	actor, ok := d.requireTelegramAdmin(w, r)
	if !ok {
		return
	}
	if d.TelegramBotService == nil {
		writeJSON(w, http.StatusServiceUnavailable, errorPayload("telegram bot service unavailable"))
		return
	}
	botID := strings.TrimSpace(r.PathValue("id"))
	bindingID := strings.TrimSpace(r.PathValue("bindingID"))
	if botID == "" || bindingID == "" {
		writeJSON(w, http.StatusBadRequest, errorPayload("invalid telegram binding id"))
		return
	}
	switch r.Method {
	case http.MethodPut:
		var input service.TelegramBotBindingInput
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&input); err != nil {
			writeJSON(w, http.StatusBadRequest, errorPayload("invalid JSON body"))
			return
		}
		binding, err := d.TelegramBotService.UpdateBinding(r.Context(), actor, botID, bindingID, input)
		if err != nil {
			status, payload := mapServiceError(err)
			writeJSON(w, status, payload)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"binding": binding,
		})
	case http.MethodDelete:
		if err := d.TelegramBotService.DeleteBinding(r.Context(), botID, bindingID); err != nil {
			status, payload := mapServiceError(err)
			writeJSON(w, status, payload)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	default:
		http.NotFound(w, r)
	}
}

func (d Dependencies) handleTelegramPairingCodes(w http.ResponseWriter, r *http.Request) {
	actor, ok := d.requireTelegramAdmin(w, r)
	if !ok {
		return
	}
	if d.TelegramBotService == nil {
		writeJSON(w, http.StatusServiceUnavailable, errorPayload("telegram bot service unavailable"))
		return
	}
	botID := strings.TrimSpace(r.PathValue("id"))
	if botID == "" {
		writeJSON(w, http.StatusBadRequest, errorPayload("invalid telegram bot id"))
		return
	}
	switch r.Method {
	case http.MethodGet:
		codes, err := d.TelegramBotService.ListPairingCodes(r.Context(), botID)
		if err != nil {
			status, payload := mapServiceError(err)
			writeJSON(w, status, payload)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":            true,
			"pairing_codes": codes,
		})
	case http.MethodPost:
		code, err := d.TelegramBotService.CreatePairingCode(r.Context(), actor, botID)
		if err != nil {
			status, payload := mapServiceError(err)
			writeJSON(w, status, payload)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{
			"ok":           true,
			"pairing_code": code,
		})
	default:
		http.NotFound(w, r)
	}
}

func (d Dependencies) handleTelegramPairingApprove(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	actor, ok := d.requireTelegramAdmin(w, r)
	if !ok {
		return
	}
	if d.TelegramBotService == nil {
		writeJSON(w, http.StatusServiceUnavailable, errorPayload("telegram bot service unavailable"))
		return
	}
	botID := strings.TrimSpace(r.PathValue("id"))
	code := strings.TrimSpace(r.PathValue("code"))
	if botID == "" || code == "" {
		writeJSON(w, http.StatusBadRequest, errorPayload("invalid pairing code"))
		return
	}
	var input service.TelegramPairingApproveInput
	if r.Body != nil {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&input); err != nil && err != io.EOF {
			writeJSON(w, http.StatusBadRequest, errorPayload("invalid JSON body"))
			return
		}
	}
	binding, pairingCode, err := d.TelegramBotService.ApprovePairingCode(r.Context(), actor, botID, code, input)
	if err != nil {
		status, payload := mapServiceError(err)
		writeJSON(w, status, payload)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"binding":      binding,
		"pairing_code": pairingCode,
	})
}

func (d Dependencies) handleTelegramPairingReject(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	actor, ok := d.requireTelegramAdmin(w, r)
	if !ok {
		return
	}
	if d.TelegramBotService == nil {
		writeJSON(w, http.StatusServiceUnavailable, errorPayload("telegram bot service unavailable"))
		return
	}
	botID := strings.TrimSpace(r.PathValue("id"))
	code := strings.TrimSpace(r.PathValue("code"))
	if botID == "" || code == "" {
		writeJSON(w, http.StatusBadRequest, errorPayload("invalid pairing code"))
		return
	}
	pairingCode, err := d.TelegramBotService.RejectPairingCode(r.Context(), actor, botID, code)
	if err != nil {
		status, payload := mapServiceError(err)
		writeJSON(w, status, payload)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"pairing_code": pairingCode,
	})
}

func (d Dependencies) handleTelegramAudit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	if _, ok := d.requireTelegramAdmin(w, r); !ok {
		return
	}
	if d.AuditStore == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":          true,
			"events":      []authz.AuditEvent{},
			"total":       0,
			"page":        1,
			"limit":       50,
			"total_pages": 0,
			"has_more":    false,
		})
		return
	}

	q := r.URL.Query()
	action := strings.TrimSpace(q.Get("action"))
	if action == "" {
		action = "telegram.*"
	}
	filter := storage.AuditEventFilter{
		Action:     action,
		TargetKind: "telegram_bot",
		TargetID:   strings.TrimSpace(q.Get("bot_id")),
		Result:     strings.TrimSpace(q.Get("result")),
		Query:      strings.TrimSpace(q.Get("q")),
		Cursor:     strings.TrimSpace(q.Get("cursor")),
	}
	if rawLimit := firstNonEmptyQueryParam(q.Get("limit"), q.Get("page_size")); rawLimit != "" {
		limit, err := strconv.Atoi(rawLimit)
		if err != nil || limit <= 0 {
			writeJSON(w, http.StatusBadRequest, errorPayload("invalid limit"))
			return
		}
		filter.Limit = limit
	}
	if rawPage := strings.TrimSpace(q.Get("page")); rawPage != "" {
		page, err := strconv.Atoi(rawPage)
		if err != nil || page <= 0 {
			writeJSON(w, http.StatusBadRequest, errorPayload("invalid page"))
			return
		}
		filter.Page = page
	}
	if rawSince := firstNonEmptyQueryParam(q.Get("since"), q.Get("from")); rawSince != "" {
		parsed, err := parseAlertQueryTimestamp(rawSince)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, errorPayload("invalid since timestamp"))
			return
		}
		t := parsed.UTC()
		filter.Since = &t
	}
	if rawUntil := firstNonEmptyQueryParam(q.Get("until"), q.Get("to")); rawUntil != "" {
		parsed, err := parseAlertQueryTimestamp(rawUntil)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, errorPayload("invalid until timestamp"))
			return
		}
		t := parsed.UTC()
		filter.Until = &t
	}

	page, err := d.AuditStore.QueryAuditEvents(r.Context(), filter)
	if err != nil {
		writeAccessError(w, err)
		return
	}
	events := make([]authz.AuditEvent, 0, len(page.Events))
	for _, row := range page.Events {
		metadata := map[string]any{}
		_ = json.Unmarshal([]byte(row.MetadataJSON), &metadata)
		events = append(events, authz.AuditEvent{
			ID:              row.ID,
			ActorID:         row.ActorID,
			SessionID:       row.SessionID,
			Action:          row.Action,
			TargetKind:      row.TargetKind,
			TargetID:        row.TargetID,
			ResourceGroupID: row.ResourceGroupID,
			CorrelationID:   row.CorrelationID,
			Result:          row.Result,
			ErrorClass:      row.ErrorClass,
			Metadata:        sanitizeAuditMap(metadata),
			CreatedAt:       row.CreatedAt,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"events":      events,
		"total":       page.Total,
		"page":        page.Page,
		"limit":       page.Limit,
		"total_pages": page.TotalPages,
		"has_more":    page.HasMore,
		"next_cursor": page.NextCursor,
	})
}

// handleTelegramWebhook is a public webhook ingress endpoint (no panel session
// token required) guarded by constant-time X-Telegram-Bot-Api-Secret-Token verification.
func (d Dependencies) handleTelegramWebhook(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		writeJSON(w, http.StatusMethodNotAllowed, errorPayload("method not allowed"))
		return
	}
	if d.TelegramBotService == nil {
		writeJSON(w, http.StatusServiceUnavailable, errorPayload("telegram bot service unavailable"))
		return
	}
	botID := strings.TrimSpace(r.PathValue("id"))
	if botID == "" {
		writeJSON(w, http.StatusBadRequest, errorPayload("invalid telegram bot id"))
		return
	}
	rawBody, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorPayload("failed to read webhook body"))
		return
	}
	secretHeader := r.Header.Get("X-Telegram-Bot-Api-Secret-Token")
	if err := d.TelegramBotService.HandleWebhook(r.Context(), botID, secretHeader, rawBody); err != nil {
		status, payload := mapServiceError(err)
		writeJSON(w, status, payload)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
