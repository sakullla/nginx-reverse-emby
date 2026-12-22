package http

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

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

func (d Dependencies) handleAlertDeliveries(w http.ResponseWriter, r *http.Request) {
	if d.AlertService == nil {
		writeJSON(w, http.StatusServiceUnavailable, errorPayload("alert service unavailable"))
		return
	}
	switch r.Method {
	case http.MethodGet:
		q := r.URL.Query()
		limit := 50
		if rawLimit := strings.TrimSpace(q.Get("limit")); rawLimit != "" {
			parsed, err := strconv.Atoi(rawLimit)
			if err != nil || parsed <= 0 {
				writeJSON(w, http.StatusBadRequest, errorPayload("invalid limit"))
				return
			}
			limit = parsed
		}
		deliveries, err := d.AlertService.ListDeliveries(r.Context(), service.AlertDeliveryQuery{
			ChannelID: strings.TrimSpace(q.Get("channel_id")),
			EventType: strings.TrimSpace(q.Get("event_type")),
			Status:    strings.TrimSpace(q.Get("status")),
			Limit:     limit,
		})
		if err != nil {
			status, payload := mapServiceError(err)
			writeJSON(w, status, payload)
			return
		}
		// Affected services follow the caller's scope: services in other
		// resource groups are not named.
		if err := d.filterAlertDeliveryServices(r.Context(), deliveries); err != nil {
			writeAccessError(w, err)
			return
		}
		// A backend delivery's target and summary identify its service even
		// when all of its references have been filtered out.
		if d.accessFilteringActive(r.Context()) {
			visible := make([]service.AlertDelivery, 0, len(deliveries))
			for _, item := range deliveries {
				if (item.EventType == service.AlertEventBackendUnhealthy || item.EventType == service.AlertEventBackendRecovered) && len(item.AffectedServices) == 0 {
					continue
				}
				visible = append(visible, item)
			}
			deliveries = visible
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":         true,
			"deliveries": deliveries,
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
