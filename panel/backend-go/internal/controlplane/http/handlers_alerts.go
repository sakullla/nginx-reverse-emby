package http

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
)

func (d Dependencies) handleAlertChannels(w http.ResponseWriter, r *http.Request) {
	if d.AlertService == nil {
		writeJSON(w, http.StatusServiceUnavailable, errorPayload("alert service unavailable"))
		return
	}
	switch r.Method {
	case http.MethodGet:
		channels, err := d.AlertService.ListChannels(r.Context())
		if err != nil {
			status, payload := mapServiceError(err)
			writeJSON(w, status, payload)
			return
		}
		if err := d.filterChannelDeliveries(r.Context(), channels); err != nil {
			writeAccessError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":       true,
			"channels": channels,
		})
	case http.MethodPost:
		var input service.AlertChannelInput
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&input); err != nil {
			writeJSON(w, http.StatusBadRequest, errorPayload("invalid JSON body"))
			return
		}
		channel, err := d.AlertService.CreateChannel(r.Context(), input)
		if err != nil {
			status, payload := mapServiceError(err)
			writeJSON(w, status, payload)
			return
		}
		d.writeAlertChannel(w, r, http.StatusCreated, channel)
	default:
		http.NotFound(w, r)
	}
}

func (d Dependencies) writeAlertChannel(w http.ResponseWriter, r *http.Request, status int, channel service.AlertChannel) {
	channels := []service.AlertChannel{channel}
	if err := d.filterChannelDeliveries(r.Context(), channels); err != nil {
		writeAccessError(w, err)
		return
	}
	writeJSON(w, status, map[string]any{"ok": true, "channel": channels[0]})
}

func (d Dependencies) handleAlertChannel(w http.ResponseWriter, r *http.Request) {
	if d.AlertService == nil {
		writeJSON(w, http.StatusServiceUnavailable, errorPayload("alert service unavailable"))
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeJSON(w, http.StatusBadRequest, errorPayload("invalid alert channel id"))
		return
	}
	switch r.Method {
	case http.MethodGet:
		channel, err := d.AlertService.GetChannel(r.Context(), id)
		if err != nil {
			status, payload := mapServiceError(err)
			writeJSON(w, status, payload)
			return
		}
		d.writeAlertChannel(w, r, http.StatusOK, channel)
	case http.MethodPut:
		var input service.AlertChannelInput
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&input); err != nil {
			writeJSON(w, http.StatusBadRequest, errorPayload("invalid JSON body"))
			return
		}
		channel, err := d.AlertService.UpdateChannel(r.Context(), id, input)
		if err != nil {
			status, payload := mapServiceError(err)
			writeJSON(w, status, payload)
			return
		}
		d.writeAlertChannel(w, r, http.StatusOK, channel)
	case http.MethodDelete:
		if err := d.AlertService.DeleteChannel(r.Context(), id); err != nil {
			status, payload := mapServiceError(err)
			writeJSON(w, status, payload)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok": true,
		})
	default:
		http.NotFound(w, r)
	}
}

func (d Dependencies) handleAlertChannelTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	if d.AlertService == nil {
		writeJSON(w, http.StatusServiceUnavailable, errorPayload("alert service unavailable"))
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeJSON(w, http.StatusBadRequest, errorPayload("invalid alert channel id"))
		return
	}
	delivery, err := d.AlertService.TestChannel(r.Context(), id)
	if err != nil {
		status, payload := mapServiceError(err)
		writeJSON(w, status, payload)
		return
	}
	if err := d.filterAlertDelivery(r.Context(), &delivery); err != nil {
		writeAccessError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"delivery": delivery,
	})
}

func (d Dependencies) handleAlertChannelDraftTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	if d.AlertService == nil {
		writeJSON(w, http.StatusServiceUnavailable, errorPayload("alert service unavailable"))
		return
	}
	var input service.AlertChannelTestInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, errorPayload("invalid JSON body"))
		return
	}
	delivery, err := d.AlertService.TestChannelDraft(r.Context(), input)
	if err != nil {
		status, payload := mapServiceError(err)
		writeJSON(w, status, payload)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"delivery": delivery,
	})
}

func (d Dependencies) handleAlertMute(w http.ResponseWriter, r *http.Request) {
	if d.AlertService == nil {
		writeJSON(w, http.StatusServiceUnavailable, errorPayload("alert service unavailable"))
		return
	}
	switch r.Method {
	case http.MethodGet:
		state, err := d.AlertService.GetMute(r.Context())
		if err != nil {
			status, payload := mapServiceError(err)
			writeJSON(w, status, payload)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":   true,
			"mute": state,
		})
	case http.MethodPut:
		var input service.AlertMuteInput
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&input); err != nil {
			writeJSON(w, http.StatusBadRequest, errorPayload("invalid JSON body"))
			return
		}
		state, err := d.AlertService.SetMute(r.Context(), input)
		if err != nil {
			status, payload := mapServiceError(err)
			writeJSON(w, status, payload)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":   true,
			"mute": state,
		})
	case http.MethodDelete:
		state, err := d.AlertService.ClearMute(r.Context())
		if err != nil {
			status, payload := mapServiceError(err)
			writeJSON(w, status, payload)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":   true,
			"mute": state,
		})
	default:
		http.NotFound(w, r)
	}
}

func (d Dependencies) handleAlertDeliveryRetry(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	if d.AlertService == nil {
		writeJSON(w, http.StatusServiceUnavailable, errorPayload("alert service unavailable"))
		return
	}
	rawID := strings.TrimSpace(r.PathValue("id"))
	id, err := strconv.ParseUint(rawID, 10, 64)
	if err != nil || id == 0 {
		writeJSON(w, http.StatusBadRequest, errorPayload("invalid alert delivery id"))
		return
	}
	if d.accessFilteringActive(r.Context()) {
		orig, err := d.AlertService.GetDelivery(r.Context(), id)
		if err != nil {
			status, payload := mapServiceError(err)
			writeJSON(w, status, payload)
			return
		}
		hadAffected := len(orig.AffectedServices) > 0
		if err := d.filterAlertDelivery(r.Context(), &orig); err != nil {
			writeAccessError(w, err)
			return
		}
		if hadAffected && len(orig.AffectedServices) == 0 {
			writeJSON(w, http.StatusForbidden, errorPayloadCode("forbidden", "forbidden"))
			return
		}
	}
	delivery, err := d.AlertService.RetryDelivery(r.Context(), id)
	if err != nil {
		status, payload := mapServiceError(err)
		writeJSON(w, status, payload)
		return
	}
	if err := d.filterAlertDelivery(r.Context(), &delivery); err != nil {
		writeAccessError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"delivery": delivery,
	})
}

func (d Dependencies) handleAlertDeliveries(w http.ResponseWriter, r *http.Request) {
	if d.AlertService == nil {
		writeJSON(w, http.StatusServiceUnavailable, errorPayload("alert service unavailable"))
		return
	}
	switch r.Method {
	case http.MethodGet:
		q := r.URL.Query()
		page := 1
		if rawPage := strings.TrimSpace(q.Get("page")); rawPage != "" {
			parsed, err := strconv.Atoi(rawPage)
			if err != nil || parsed <= 0 {
				writeJSON(w, http.StatusBadRequest, errorPayload("invalid page"))
				return
			}
			page = parsed
		}
		pageSize := 50
		if rawPageSize := strings.TrimSpace(q.Get("page_size")); rawPageSize != "" {
			parsed, err := strconv.Atoi(rawPageSize)
			if err != nil || parsed <= 0 {
				writeJSON(w, http.StatusBadRequest, errorPayload("invalid page_size"))
				return
			}
			pageSize = parsed
		} else if rawLimit := strings.TrimSpace(q.Get("limit")); rawLimit != "" {
			parsed, err := strconv.Atoi(rawLimit)
			if err != nil || parsed <= 0 {
				writeJSON(w, http.StatusBadRequest, errorPayload("invalid limit"))
				return
			}
			pageSize = parsed
		}
		if pageSize > 200 {
			pageSize = 200
		}

		var since *time.Time
		if rawSince := firstNonEmptyQueryParam(q.Get("from"), q.Get("since")); rawSince != "" {
			parsed, err := parseAlertQueryTimestamp(rawSince)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, errorPayload("invalid from timestamp"))
				return
			}
			t := parsed.UTC()
			since = &t
		}
		var until *time.Time
		if rawUntil := firstNonEmptyQueryParam(q.Get("to"), q.Get("until")); rawUntil != "" {
			parsed, err := parseAlertQueryTimestamp(rawUntil)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, errorPayload("invalid to timestamp"))
				return
			}
			t := parsed.UTC()
			until = &t
		}
		if since != nil && until != nil && since.After(*until) {
			writeJSON(w, http.StatusBadRequest, errorPayload("from timestamp must not be after to timestamp"))
			return
		}

		serviceID := 0
		if rawServiceID := strings.TrimSpace(q.Get("service_id")); rawServiceID != "" {
			parsed, err := strconv.Atoi(rawServiceID)
			if err != nil || parsed <= 0 {
				writeJSON(w, http.StatusBadRequest, errorPayload("invalid service_id"))
				return
			}
			serviceID = parsed
		}

		accessFiltered := d.accessFilteringActive(r.Context())
		svcQuery := service.AlertDeliveryQuery{
			ChannelID: strings.TrimSpace(q.Get("channel_id")),
			RuleID:    strings.TrimSpace(q.Get("rule_id")),
			EventType: strings.TrimSpace(q.Get("event_type")),
			Status:    strings.TrimSpace(q.Get("status")),
			Query:     strings.TrimSpace(q.Get("q")),
			Since:     since,
			Until:     until,
			ServiceID: serviceID,
			Page:      page,
			PageSize:  pageSize,
			Limit:     pageSize,
			Unbounded: accessFiltered,
		}

		pageRes, err := d.AlertService.QueryDeliveries(r.Context(), svcQuery)
		if err != nil {
			status, payload := mapServiceError(err)
			writeJSON(w, status, payload)
			return
		}

		deliveries := pageRes.Deliveries
		total := pageRes.Total
		hasMore := pageRes.HasMore

		if accessFiltered {
			access, err := d.alertAccess(r.Context())
			if err != nil {
				writeAccessError(w, err)
				return
			}
			visible := make([]service.AlertDelivery, 0, len(deliveries))
			for _, item := range deliveries {
				ok, err := access.filter(&item)
				if err != nil {
					writeAccessError(w, err)
					return
				}
				if !ok {
					continue
				}
				if serviceID > 0 && !alertDeliveryContainsService(item, serviceID) {
					continue
				}
				visible = append(visible, item)
			}
			total = int64(len(visible))
			start := len(visible)
			if page-1 <= len(visible)/pageSize {
				start = (page - 1) * pageSize
			}
			end := min(start+pageSize, len(visible))
			deliveries = visible[start:end]
			hasMore = int64(end) < total
		}
		if deliveries == nil {
			deliveries = []service.AlertDelivery{}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":         true,
			"deliveries": deliveries,
			"total":      total,
			"page":       page,
			"page_size":  pageSize,
			"has_more":   hasMore,
		})
	case http.MethodDelete:
		deleted, err := d.AlertService.ClearDeliveries(r.Context())
		if err != nil {
			status, payload := mapServiceError(err)
			writeJSON(w, status, payload)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"deleted": deleted,
		})
	default:
		http.NotFound(w, r)
	}
}

func firstNonEmptyQueryParam(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func parseAlertQueryTimestamp(raw string) (time.Time, error) {
	trimmed := strings.TrimSpace(raw)
	if parsed, err := time.Parse(time.RFC3339Nano, trimmed); err == nil {
		return parsed, nil
	}
	return time.Parse(time.RFC3339, trimmed)
}

func alertDeliveryContainsService(delivery service.AlertDelivery, serviceID int) bool {
	for _, ref := range delivery.AffectedServices {
		if ref.ID == serviceID {
			return true
		}
	}
	return false
}

func (d Dependencies) handleAlertRules(w http.ResponseWriter, r *http.Request) {
	if d.AlertService == nil {
		writeJSON(w, http.StatusServiceUnavailable, errorPayload("alert service unavailable"))
		return
	}
	switch r.Method {
	case http.MethodGet:
		rules, err := d.AlertService.ListRules(r.Context())
		if err != nil {
			status, payload := mapServiceError(err)
			writeJSON(w, status, payload)
			return
		}
		rules, err = d.filterAlertRules(r.Context(), rules)
		if err != nil {
			writeAccessError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":    true,
			"rules": d.panelAlertRules(r.Context(), rules),
		})
	case http.MethodPost:
		var input service.AlertRuleInput
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&input); err != nil {
			writeJSON(w, http.StatusBadRequest, errorPayload("invalid JSON body"))
			return
		}
		if d.accessFilteringActive(r.Context()) {
			scope := service.AlertRuleScope{Mode: service.AlertRuleScopeAll}
			if input.Scope != nil {
				scope = *input.Scope
			}
			if err := d.authorizeAlertRule(r.Context(), scope, input.TriggerType); err != nil {
				writeAccessError(w, err)
				return
			}
		}
		rule, err := d.AlertService.CreateRule(r.Context(), input)
		if err != nil {
			status, payload := mapServiceError(err)
			writeJSON(w, status, payload)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{
			"ok":   true,
			"rule": rule,
		})
	default:
		http.NotFound(w, r)
	}
}

func (d Dependencies) handleAlertRule(w http.ResponseWriter, r *http.Request) {
	if d.AlertService == nil {
		writeJSON(w, http.StatusServiceUnavailable, errorPayload("alert service unavailable"))
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeJSON(w, http.StatusBadRequest, errorPayload("invalid alert rule id"))
		return
	}
	switch r.Method {
	case http.MethodGet:
		rule, err := d.AlertService.GetRule(r.Context(), id)
		if err != nil {
			status, payload := mapServiceError(err)
			writeJSON(w, status, payload)
			return
		}
		if err := d.authorizeAlertRule(r.Context(), rule.Scope, rule.TriggerType); err != nil {
			writeAccessError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":   true,
			"rule": d.panelAlertRules(r.Context(), []service.AlertRule{rule})[0],
		})
	case http.MethodPut:
		var input service.AlertRuleInput
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&input); err != nil {
			writeJSON(w, http.StatusBadRequest, errorPayload("invalid JSON body"))
			return
		}
		if d.accessFilteringActive(r.Context()) {
			existing, err := d.AlertService.GetRule(r.Context(), id)
			if err != nil {
				status, payload := mapServiceError(err)
				writeJSON(w, status, payload)
				return
			}
			if err := d.authorizeAlertRule(r.Context(), existing.Scope, existing.TriggerType); err != nil {
				writeAccessError(w, err)
				return
			}
			nextScope := existing.Scope
			if input.Scope != nil {
				nextScope = *input.Scope
			}
			nextTrigger := existing.TriggerType
			if strings.TrimSpace(input.TriggerType) != "" {
				nextTrigger = input.TriggerType
			}
			if err := d.authorizeAlertRule(r.Context(), nextScope, nextTrigger); err != nil {
				writeAccessError(w, err)
				return
			}
		}
		rule, err := d.AlertService.UpdateRule(r.Context(), id, input)
		if err != nil {
			status, payload := mapServiceError(err)
			writeJSON(w, status, payload)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":   true,
			"rule": d.panelAlertRules(r.Context(), []service.AlertRule{rule})[0],
		})
	case http.MethodDelete:
		if d.accessFilteringActive(r.Context()) {
			existing, err := d.AlertService.GetRule(r.Context(), id)
			if err != nil {
				status, payload := mapServiceError(err)
				writeJSON(w, status, payload)
				return
			}
			if err := d.authorizeAlertRule(r.Context(), existing.Scope, existing.TriggerType); err != nil {
				writeAccessError(w, err)
				return
			}
		}
		if err := d.AlertService.DeleteRule(r.Context(), id); err != nil {
			status, payload := mapServiceError(err)
			writeJSON(w, status, payload)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok": true,
		})
	default:
		http.NotFound(w, r)
	}
}

func (d Dependencies) handleAlertRuleTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	if d.AlertService == nil {
		writeJSON(w, http.StatusServiceUnavailable, errorPayload("alert service unavailable"))
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeJSON(w, http.StatusBadRequest, errorPayload("invalid alert rule id"))
		return
	}
	if d.accessFilteringActive(r.Context()) {
		existing, err := d.AlertService.GetRule(r.Context(), id)
		if err != nil {
			status, payload := mapServiceError(err)
			writeJSON(w, status, payload)
			return
		}
		if err := d.authorizeAlertRule(r.Context(), existing.Scope, existing.TriggerType); err != nil {
			writeAccessError(w, err)
			return
		}
	}
	res, err := d.AlertService.TestRule(r.Context(), id)
	if err != nil {
		status, payload := mapServiceError(err)
		writeJSON(w, status, payload)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"rule_id":    res.RuleID,
		"rule_name":  res.RuleName,
		"deliveries": res.Deliveries,
	})
}
