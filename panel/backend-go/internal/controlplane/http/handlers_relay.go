package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
)

func (d Dependencies) handleRelayListeners(w http.ResponseWriter, r *http.Request) {
	agentID := r.PathValue("agentID")

	switch r.Method {
	case http.MethodGet:
		listeners, err := d.RelayListenerService.List(r.Context(), agentID)
		if err != nil {
			status, payload := mapServiceError(err)
			writeJSON(w, status, payload)
			return
		}
		listeners, err = d.filterRelayListeners(r.Context(), listeners)
		if err != nil {
			writeAccessError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":        true,
			"listeners": d.relayListenerView(r.Context()).rows(listeners),
		})
	case http.MethodPost:
		var body map[string]json.RawMessage
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, errorPayload("invalid JSON body"))
			return
		}
		var payload service.RelayListenerInput
		if err := decodeRawMessageMap(body, &payload); err != nil {
			writeJSON(w, http.StatusBadRequest, errorPayload("invalid JSON body"))
			return
		}
		_, payload.HasCertificateID = body["certificate_id"]
		_, payload.HasTLSMode = body["tls_mode"]
		_, payload.HasPinSet = body["pin_set"]
		_, payload.HasTrustedCACertificateIDs = body["trusted_ca_certificate_ids"]
		_, payload.HasAllowSelfSigned = body["allow_self_signed"]
		listener, err := d.RelayListenerService.Create(r.Context(), agentID, payload)
		if err != nil {
			err = d.auditQuotaDenial(r, err, "agent", agentID)
			status, body := mapServiceError(err)
			writeJSON(w, status, body)
			return
		}
		d.writeMutationResource(w, r, http.StatusCreated, "listener", d.relayListenerView(r.Context()).row(listener), nil)
	default:
		http.NotFound(w, r)
	}
}

func (d Dependencies) handleRelayListener(w http.ResponseWriter, r *http.Request) {
	agentID := r.PathValue("agentID")
	listenerID, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || listenerID <= 0 {
		writeJSON(w, http.StatusBadRequest, errorPayload("invalid relay listener id"))
		return
	}

	switch r.Method {
	case http.MethodPut:
		var body map[string]json.RawMessage
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, errorPayload("invalid JSON body"))
			return
		}
		var payload service.RelayListenerInput
		if err := decodeRawMessageMap(body, &payload); err != nil {
			writeJSON(w, http.StatusBadRequest, errorPayload("invalid JSON body"))
			return
		}
		_, payload.HasCertificateID = body["certificate_id"]
		_, payload.HasTLSMode = body["tls_mode"]
		_, payload.HasPinSet = body["pin_set"]
		_, payload.HasTrustedCACertificateIDs = body["trusted_ca_certificate_ids"]
		_, payload.HasAllowSelfSigned = body["allow_self_signed"]
		listener, err := d.RelayListenerService.Update(r.Context(), agentID, listenerID, payload)
		if err != nil {
			err = d.restrictServiceReferenceError(r.Context(), err)
			status, body := mapServiceError(err)
			writeJSON(w, status, body)
			return
		}
		d.writeMutationResource(w, r, http.StatusOK, "listener", d.relayListenerView(r.Context()).row(listener), nil)
	case http.MethodDelete:
		listener, err := d.RelayListenerService.Delete(r.Context(), agentID, listenerID)
		if err != nil {
			err = d.restrictServiceReferenceError(r.Context(), err)
			status, body := mapServiceError(err)
			writeJSON(w, status, body)
			return
		}
		d.writeMutationResource(w, r, http.StatusOK, "listener", d.relayListenerView(r.Context()).row(listener), nil)
	default:
		http.NotFound(w, r)
	}
}

// handleRelayListenersList serves GET /relay-listeners in paged mode.
// facets=tags adds facets.tags, the tag counts over every filter except tags
// (as GET /services). Restricted actors only see (and count) the listeners
// they may access: one filtered load, one visibility pass, then the page.
func (d Dependencies) handleRelayListenersList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	query := parseListQuery(r)
	tagFacet := wantsTagFacet(r.URL.Query().Get("facets"))
	var listeners []service.RelayListener
	var meta service.PageMeta
	var facets map[string]map[string]int
	var err error
	view := d.relayListenerView(r.Context())
	restricted := view.restricted
	if restricted {
		query.RelayListenerName = view.name
	}
	if restricted || tagFacet {
		request := listPageRequest[service.RelayListener]{
			query:    query,
			tagFacet: tagFacet,
			listAll: func(q service.ListQuery) ([]service.RelayListener, error) {
				return d.RelayListenerService.ListFiltered(r.Context(), q)
			},
			tags: service.RelayListenerTags,
		}
		if restricted {
			request.filter = func(items []service.RelayListener) ([]service.RelayListener, error) {
				return d.filterRelayListeners(r.Context(), items)
			}
		}
		listeners, meta, facets, err = authorizedListPage(request)
	} else {
		listeners, meta, err = d.RelayListenerService.ListPage(r.Context(), query)
	}
	if err != nil {
		if isAccessError(err) {
			writeAccessError(w, err)
			return
		}
		status, payload := mapServiceError(err)
		writeJSON(w, status, payload)
		return
	}
	writeListPageWithFacetsJSON(w, "listeners", view.rows(listeners), meta, facets)
}

// relayListenerOptionsLister serves the picker rows (relayService.Options).
type relayListenerOptionsLister interface {
	Options(context.Context, service.RelayListenerOptionsQuery) (service.RelayListenerOptionsPage, error)
}

// handleRelayListenerOptions serves GET /relay-listeners/options, the
// relay listener picker source: {items:[{id,name,agent_id,agent_name,host,
// port,enabled,status,tags}], total, page, page_size}. q searches id, name,
// host, port, node name and tags; agent_id, enabled, tag (CSV, any of the
// tags), exclude_ids and ids filter; page_size is capped at 200; ids_only=1 returns {ids, total,
// truncated} of every match (capped at 10000). Visibility follows
// /relay-listeners.
func (d Dependencies) handleRelayListenerOptions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET")
		writeJSON(w, http.StatusMethodNotAllowed, errorPayload("method not allowed"))
		return
	}
	lister, ok := d.RelayListenerService.(relayListenerOptionsLister)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errorPayload("relay listener options are unavailable"))
		return
	}
	values := r.URL.Query()
	query := service.RelayListenerOptionsQuery{
		DownloadForAgent: strings.TrimSpace(values.Get("download_for_agent")),

		Q:          strings.TrimSpace(values.Get("q")),
		AgentID:    strings.TrimSpace(values.Get("agent_id")),
		Enabled:    parseOptionalBoolQuery(values.Get("enabled")),
		Tags:       parseCSVQuery(values.Get("tag")),
		ExcludeIDs: parseIntCSVQuery(values.Get("exclude_ids")),
		IDs:        parseIntCSVQuery(values.Get("ids")),
		Sort:       parseSortQuery(values.Get("sort"), values.Get("order")),
		Page:       1,
		PageSize:   service.DefaultRelayListenerOptionsPageSize,
	}
	// tags= (the /relay-listeners spelling) is accepted beside tag=.
	query.Tags = append(query.Tags, parseCSVQuery(values.Get("tags"))...)
	if idsOnly := parseOptionalBoolQuery(values.Get("ids_only")); idsOnly != nil && *idsOnly {
		query.IDsOnly = true
	}
	for _, field := range []struct {
		name   string
		target *int
	}{{"page", &query.Page}, {"page_size", &query.PageSize}} {
		raw := strings.TrimSpace(values.Get(field.name))
		if raw == "" {
			continue
		}
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 0 {
			writeJSON(w, http.StatusBadRequest, errorPayload("invalid "+field.name))
			return
		}
		*field.target = parsed
	}
	if d.accessFilteringActive(r.Context()) {
		visible, err := d.relayListenerAccess(r.Context())
		if err != nil {
			writeAccessError(w, err)
			return
		}
		query.Visible = visible
		query.RelayListenerName = d.relayListenerView(r.Context()).name
	}
	page, err := lister.Options(r.Context(), query)
	if err != nil {
		if isAccessError(err) {
			writeAccessError(w, err)
			return
		}
		status, payload := mapServiceError(err)
		writeJSON(w, status, payload)
		return
	}
	if query.IDsOnly {
		ids := page.IDs
		if ids == nil {
			ids = []int{}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":        true,
			"ids":       ids,
			"total":     page.Total,
			"truncated": page.Truncated,
		})
		return
	}
	items := page.Items
	if items == nil {
		items = []service.RelayListenerOption{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"items":     items,
		"total":     page.Total,
		"page":      page.Page,
		"page_size": page.PageSize,
	})
}

// isAccessError reports the access-control failures of visibility checks
// (401/403/503), which are answered with writeAccessError.
func isAccessError(err error) bool {
	return errors.Is(err, authz.ErrForbidden) || errors.Is(err, authz.ErrUnauthorized) || errors.Is(err, authz.ErrAuditUnavailable)
}
