package http

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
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
		writeJSON(w, http.StatusCreated, map[string]any{
			"ok":      true,
			"channel": channel,
		})
	default:
		http.NotFound(w, r)
	}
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
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"channel": channel,
		})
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
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"channel": channel,
		})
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
	tested := []service.AlertDelivery{delivery}
	if err := d.filterAlertDeliveryServices(r.Context(), tested); err != nil {
		writeAccessError(w, err)
		return
	}
	delivery = tested[0]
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
		actor, _ := actorFromRequest(r)
		if (orig.EventType == service.AlertEventMCPClientRevoked || orig.EventType == service.AlertEventMCPClientRotated) && !actor.Has(authz.PermissionSystemAdmin) {
			writeJSON(w, http.StatusForbidden, errorPayloadCode("forbidden", "forbidden"))
			return
		}
		hadAffected := len(orig.AffectedServices) > 0
		checked := []service.AlertDelivery{orig}
		if err := d.filterAlertDeliveryServices(r.Context(), checked); err != nil {
			writeAccessError(w, err)
			return
		}
		if ((orig.EventType == service.AlertEventBackendUnhealthy || orig.EventType == service.AlertEventBackendRecovered || orig.EventType == service.AlertEventMCPServiceChanged) && len(checked[0].AffectedServices) == 0) ||
			(hadAffected && len(checked[0].AffectedServices) == 0) {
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
	retried := []service.AlertDelivery{delivery}
	if err := d.filterAlertDeliveryServices(r.Context(), retried); err != nil {
		writeAccessError(w, err)
		return
	}
	delivery = retried[0]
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
			// Affected services follow the caller's scope: services in other
			// resource groups are not named.
			if err := d.filterAlertDeliveryServices(r.Context(), deliveries); err != nil {
				writeAccessError(w, err)
				return
			}
			// A backend/MCP-service delivery's target and summary identify its service even
			// when all of its references have been filtered out.
			actor, _ := actorFromRequest(r)
			visible := make([]service.AlertDelivery, 0, len(deliveries))
			for _, item := range deliveries {
				if (item.EventType == service.AlertEventBackendUnhealthy || item.EventType == service.AlertEventBackendRecovered || item.EventType == service.AlertEventMCPServiceChanged) && len(item.AffectedServices) == 0 {
					continue
				}
				if (item.EventType == service.AlertEventMCPClientRevoked || item.EventType == service.AlertEventMCPClientRotated) && !actor.Has(authz.PermissionSystemAdmin) {
					continue
				}
				if serviceID > 0 && !alertDeliveryContainsService(item, serviceID) {
					continue
				}
				visible = append(visible, item)
			}
			total = int64(len(visible))
			start := (page - 1) * pageSize
			if start > len(visible) {
				start = len(visible)
			}
			end := start + pageSize
			if end > len(visible) {
				end = len(visible)
			}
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
