package http

import (
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/pkicrypto"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
)

const maxAgentRegistrationBodyBytes int64 = 1 << 20

func (d Dependencies) handleRegisterAgent(w http.ResponseWriter, r *http.Request) {
	d.registerAgent(w, r, false)
}

func (d Dependencies) registerAgent(w http.ResponseWriter, r *http.Request, bootstrap bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxAgentRegistrationBodyBytes)
	var body map[string]json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeJSON(w, http.StatusRequestEntityTooLarge, errorPayload("registration request body too large"))
			return
		}
		writeJSON(w, http.StatusBadRequest, errorPayload("invalid JSON body"))
		return
	}
	var payload service.RegisterRequest
	if err := decodeRawMessageMap(body, &payload); err != nil {
		writeJSON(w, http.StatusBadRequest, errorPayload("invalid JSON body"))
		return
	}
	_, payload.HasCapabilities = body["capabilities"]
	if bootstrap {
		mode, err := d.effectiveAgentControlMode(r.Context())
		if err != nil {
			writeJSON(w, http.StatusServiceUnavailable, errorPayload("Agent control migration state unavailable"))
			return
		}
		if mode == pkicrypto.TransportStrict && (r.TLS == nil || pkicrypto.ValidateStrictNegotiation(*r.TLS) != nil) {
			writeJSON(w, http.StatusForbidden, errorPayload("Agent enrollment requires a strict TLS handshake"))
			return
		}
		if err := service.ValidateAgentControlBootstrapCSR(payload.TunnelCSRPEM, mode); err != nil {
			writeJSON(w, http.StatusBadRequest, errorPayload(err.Error()))
			return
		}
	}
	// A CSR-bearing request uses the canonical one-time PKI token inside the
	// enrollment transaction. Legacy registration keeps the configured static
	// register-token check for compatibility; neither path adds a listener.
	if strings.TrimSpace(payload.TunnelCSRPEM) == "" {
		payload.RegisterTokenAuthorized = d.isRegisterAuthorized(r, payload.RegisterToken)
		if !payload.RegisterTokenAuthorized {
			if _, err := d.AgentService.GetByToken(r.Context(), r.Header.Get("X-Agent-Token")); err != nil {
				writeJSON(w, http.StatusUnauthorized, errorPayload("Unauthorized: Invalid or missing register token"))
				return
			}
		}
	}

	agent, err := d.AgentService.Register(r.Context(), payload, r.Header.Get("X-Agent-Token"))
	if err != nil {
		status, body := mapServiceError(err)
		writeJSON(w, status, body)
		return
	}

	response := map[string]any{
		"ok":    true,
		"agent": redactAgentSummary(agent),
	}
	if agent.PKIRegistration != nil {
		response["pki"] = agent.PKIRegistration
		if bootstrap && isAgentControlTunnel(r.Context()) && d.AgentControlMigration != nil {
			notice, noticeErr := d.AgentControlMigration.Notice(r.Context(), agent.ID, &agent.PKIRegistration.SecuritySnapshot,
				service.AgentControlMigrationReport{}, true, true)
			if noticeErr != nil || notice == nil {
				writeJSON(w, http.StatusServiceUnavailable, errorPayload("Agent migration offer is temporarily unavailable"))
				return
			}
			response["control_migration"] = notice
		}
	}
	writeJSON(w, http.StatusOK, response)
}

// agentListParams are the query parameters that switch GET /agents to the
// paged list contract.
var agentListParams = []string{"page", "page_size", "q", "status", "connection", "sync", "offline_for", "upgrade", "mode", "tag", "sort", "facets"}

// handleAgents serves GET /agents. Without list parameters it returns the
// full list as before ({agents}); with any list parameter it returns one filtered, sorted page with
// {agents, total, page, page_size, counts}; facets=tags adds
// facets.tags, the tag counts over every filter except tag (as GET
// /services). Restricted actors only see the agents they may access, before
// anything is counted.
func (d Dependencies) handleAgents(w http.ResponseWriter, r *http.Request) {
	agents, err := d.AgentService.List(r.Context())
	if err != nil {
		status, payload := mapServiceError(err)
		writeJSON(w, status, payload)
		return
	}
	agents, err = d.filterAgents(r.Context(), agents)
	if err != nil {
		writeAccessError(w, err)
		return
	}

	values := r.URL.Query()
	paged := false
	for _, name := range agentListParams {
		if values.Has(name) {
			paged = true
			break
		}
	}
	if !paged {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":     true,
			"agents": d.panelAgents(r.Context(), agents, d.serviceUsage(r.Context())),
		})
		return
	}
	query, ok := parseAgentListQuery(w, values, service.DefaultListPageSize, service.MaxListPageSize)
	if !ok {
		return
	}
	query.TagFacet = wantsTagFacet(values.Get("facets"))
	usage, queried := d.prepareAgentServiceSort(r.Context(), agents, query.Sort)
	page := service.FilterAgentList(agents, query)
	if !queried && len(page.Agents) > 0 {
		usage = d.serviceUsage(r.Context())
	}
	payload := map[string]any{
		"ok":        true,
		"agents":    d.panelAgents(r.Context(), page.Agents, usage),
		"total":     page.Total,
		"page":      page.Page,
		"page_size": page.PageSize,
		"counts":    page.Counts,
	}
	if page.Facets != nil {
		payload["facets"] = page.Facets
	}
	writeJSON(w, http.StatusOK, payload)
}

// handleAgentOptions serves GET /agents/options, the lightweight picker
// source: {items:[{id,name,platform,status,online,mode,tags,host,last_seen}],
// total, page, page_size}. ids=a,b resolves selected agents; ids_only=1 returns
// {ids, total} of every match (capped at 10000) for select-all. It is served
// from the agent snapshot with the visibility rules of /agents.
func (d Dependencies) handleAgentOptions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET")
		writeJSON(w, http.StatusMethodNotAllowed, errorPayload("method not allowed"))
		return
	}
	agents, err := d.AgentService.List(r.Context())
	if err != nil {
		status, payload := mapServiceError(err)
		writeJSON(w, status, payload)
		return
	}
	agents, err = d.filterAgents(r.Context(), agents)
	if err != nil {
		writeAccessError(w, err)
		return
	}
	values := r.URL.Query()
	query, ok := parseAgentListQuery(w, values, service.DefaultAgentOptionsPageSize, service.MaxAgentOptionsPageSize)
	if !ok {
		return
	}
	query.IDs = parseCSVQuery(values.Get("ids"))
	if query.Sort == "" {
		query.Sort = "name"
	}
	d.prepareAgentServiceSort(r.Context(), agents, query.Sort)
	if idsOnly := parseOptionalBoolQuery(values.Get("ids_only")); idsOnly != nil && *idsOnly {
		query.Page, query.PageSize = 1, 0
		page := service.FilterAgentList(agents, query)
		ids := make([]string, 0, min(len(page.Matched), service.MaxAgentOptionIDs))
		for _, agent := range page.Matched {
			if len(ids) >= service.MaxAgentOptionIDs {
				break
			}
			ids = append(ids, agent.ID)
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":        true,
			"ids":       ids,
			"total":     page.Total,
			"truncated": page.Total > len(ids),
		})
		return
	}
	page := service.FilterAgentList(agents, query)
	items := make([]service.AgentOption, 0, len(page.Agents))
	for _, agent := range page.Agents {
		items = append(items, service.AgentOptionOf(agent))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"items":     items,
		"total":     page.Total,
		"page":      page.Page,
		"page_size": page.PageSize,
		"counts":    page.Counts,
	})
}

// parseAgentListQuery is shared by /agents and /agents/options so selecting
// all matches cannot widen the current filters. offline_for is in seconds.
func parseAgentListQuery(w http.ResponseWriter, values url.Values, defaultSize, maxSize int) (service.AgentListQuery, bool) {
	query := service.AgentListQuery{
		Q:          strings.TrimSpace(values.Get("q")),
		Status:     strings.TrimSpace(values.Get("status")),
		Connection: strings.ToLower(strings.TrimSpace(values.Get("connection"))),
		Sync:       strings.ToLower(strings.TrimSpace(values.Get("sync"))),
		Upgrade:    parseOptionalBoolQuery(values.Get("upgrade")),
		Mode:       strings.TrimSpace(values.Get("mode")),
		Tag:        strings.TrimSpace(values.Get("tag")),
		Sort:       strings.TrimSpace(values.Get("sort")),
		Page:       1, PageSize: defaultSize,
	}
	invalid := func(name string) (service.AgentListQuery, bool) {
		writeJSON(w, http.StatusBadRequest, errorPayload("invalid "+name))
		return service.AgentListQuery{}, false
	}
	switch query.Connection {
	case "", service.AgentListStatusOnline, service.AgentListStatusOffline:
	default:
		return invalid("connection")
	}
	switch query.Sync {
	case "", service.AgentListStatusFailed, service.AgentListStatusPending, "synced":
	default:
		return invalid("sync")
	}
	if query.Upgrade == nil && strings.TrimSpace(values.Get("upgrade")) != "" {
		return invalid("upgrade")
	}
	if raw := strings.TrimSpace(values.Get("offline_for")); raw != "" {
		seconds, err := strconv.ParseUint(raw, 10, 64)
		if err != nil || seconds > math.MaxInt64/uint64(time.Second) {
			return invalid("offline_for")
		}
		query.OfflineFor = time.Duration(seconds) * time.Second
	}
	if query.Sort != "" && !strings.HasPrefix(query.Sort, "-") && strings.EqualFold(strings.TrimSpace(values.Get("order")), "desc") {
		query.Sort = "-" + query.Sort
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
			return invalid(field.name)
		}
		*field.target = parsed
	}
	if query.Page < 1 {
		query.Page = 1
	}
	if query.PageSize < 1 {
		query.PageSize = defaultSize
	}
	if query.PageSize > maxSize {
		query.PageSize = maxSize
	}
	return query, true
}

func (d Dependencies) handleAgent(w http.ResponseWriter, r *http.Request) {
	agentID := r.PathValue("agentID")

	switch r.Method {
	case http.MethodGet:
		agent, err := d.AgentService.Get(r.Context(), agentID)
		if err != nil {
			status, payload := mapServiceError(err)
			writeJSON(w, status, payload)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":    true,
			"agent": d.panelAgent(r.Context(), agent, d.serviceUsage(r.Context())),
		})
	case http.MethodPut, http.MethodPatch:
		var payload service.UpdateAgentRequest
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			writeJSON(w, http.StatusBadRequest, errorPayload("invalid JSON body"))
			return
		}
		agent, err := d.AgentService.Update(r.Context(), agentID, payload)
		if err != nil {
			status, body := mapServiceError(err)
			writeJSON(w, status, body)
			return
		}
		d.writeMutationResource(w, r, http.StatusOK, "agent", d.panelAgent(r.Context(), agent, nil), nil)
	case http.MethodDelete:
		agent, err := d.AgentService.Delete(r.Context(), agentID)
		if err != nil {
			err = d.restrictServiceReferenceError(r.Context(), err)
			status, body := mapServiceError(err)
			writeJSON(w, status, body)
			return
		}
		d.writeMutationResource(w, r, http.StatusOK, "agent", d.panelAgent(r.Context(), agent, nil), nil)
	default:
		http.NotFound(w, r)
	}
}

// redactAgentSummary strips secrets from an agent summary before it leaves the
// process. Agent tokens never enter the summary (they live only on AgentRow),
// and the DDNS fields (domain/status/reported IPs) are non-sensitive display
// and runtime state — they carry no Cloudflare credential (R7), so they need no
// redaction here. Only the outbound proxy password is masked.
func redactAgentSummary(agent service.AgentSummary) service.AgentSummary {
	return service.RedactAgentSummary(agent)
}

func (d Dependencies) handleAgentStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}

	stats, err := d.AgentService.Stats(r.Context(), r.PathValue("agentID"))
	if err != nil {
		status, payload := mapServiceError(err)
		writeJSON(w, status, payload)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":    true,
		"stats": stats,
	})
}

func (d Dependencies) handleLocalStats(w http.ResponseWriter, r *http.Request) {
	r = r.Clone(r.Context())
	r.SetPathValue("agentID", d.Config.LocalAgentID)
	d.handleAgentStats(w, r)
}

func (d Dependencies) handleApplyAgent(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}

	result, err := d.AgentService.Apply(r.Context(), r.PathValue("agentID"))
	if err != nil {
		status, payload := mapServiceError(err)
		writeJSON(w, status, payload)
		return
	}
	if d.RevisionService != nil {
		status, statusErr := d.RevisionService.GetAgentRevisionStatus(r.Context(), r.PathValue("agentID"), result.DesiredRevision)
		if statusErr != nil {
			d.writeRevisionError(w, statusErr)
			return
		}
		d.writeRevisionAccepted(w, r, status, map[string]any{"message": result.Message})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": result.Message})
}

func (d Dependencies) handleLocalApply(w http.ResponseWriter, r *http.Request) {
	r = r.Clone(r.Context())
	r.SetPathValue("agentID", d.Config.LocalAgentID)
	d.handleApplyAgent(w, r)
}
