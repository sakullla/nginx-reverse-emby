package http

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func (d Dependencies) handleAgentTrafficPolicy(w http.ResponseWriter, r *http.Request) {
	if d.writeTrafficDisabledIfNeeded(w) {
		return
	}
	agentID := r.PathValue("agentID")
	switch r.Method {
	case http.MethodGet:
		policy, err := d.TrafficService.GetPolicy(r.Context(), agentID)
		if err != nil {
			status, payload := mapServiceError(err)
			writeJSON(w, status, payload)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":     true,
			"policy": policy,
		})
	case http.MethodPatch:
		var payload service.TrafficPolicy
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			writeJSON(w, http.StatusBadRequest, errorPayload("invalid JSON body"))
			return
		}
		policy, err := d.TrafficService.UpdatePolicy(r.Context(), agentID, payload)
		if err != nil {
			status, body := mapServiceError(err)
			writeJSON(w, status, body)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":     true,
			"policy": policy,
		})
	default:
		http.NotFound(w, r)
	}
}

func (d Dependencies) handleAgentTrafficSummary(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	if d.writeTrafficDisabledIfNeeded(w) {
		return
	}
	ctx, err := d.withVisibleTrafficServices(r.Context())
	if err != nil {
		writeAccessError(w, err)
		return
	}
	summary, err := d.TrafficService.Summary(ctx, r.PathValue("agentID"))
	if err != nil {
		status, payload := mapServiceError(err)
		writeJSON(w, status, payload)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"summary": summary,
	})
}

func (d Dependencies) handleAgentTrafficTrend(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	if d.writeTrafficDisabledIfNeeded(w) {
		return
	}
	query := r.URL.Query()
	granularity := query.Get("granularity")
	switch granularity {
	case "", "hour", "day", "month":
	default:
		status, payload := mapServiceError(fmt.Errorf("%w: unsupported traffic granularity %q", service.ErrInvalidArgument, granularity))
		writeJSON(w, status, payload)
		return
	}
	if !d.trafficTrendScopeVisible(w, r, query.Get("scope_type"), query.Get("scope_id")) {
		return
	}
	points, err := d.TrafficService.Trend(r.Context(), service.TrafficTrendQuery{
		AgentID:     r.PathValue("agentID"),
		Granularity: granularity,
		From:        query.Get("from"),
		To:          query.Get("to"),
		ScopeType:   query.Get("scope_type"),
		ScopeID:     query.Get("scope_id"),
	})
	if err != nil {
		status, payload := mapServiceError(err)
		writeJSON(w, status, payload)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"points": points,
	})
}

func (d Dependencies) handleAgentTrafficCalibration(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	if d.writeTrafficDisabledIfNeeded(w) {
		return
	}
	var payload service.TrafficCalibrationRequest
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeJSON(w, http.StatusBadRequest, errorPayload("invalid JSON body"))
		return
	}
	ctx, err := d.withVisibleTrafficServices(r.Context())
	if err != nil {
		writeAccessError(w, err)
		return
	}
	summary, err := d.TrafficService.Calibrate(ctx, r.PathValue("agentID"), payload)
	if err != nil {
		status, body := mapServiceError(err)
		writeJSON(w, status, body)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"summary": summary,
	})
}

func (d Dependencies) handleAgentTrafficCleanup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	if d.writeTrafficDisabledIfNeeded(w) {
		return
	}
	result, err := d.TrafficService.Cleanup(r.Context(), r.PathValue("agentID"))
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

// trafficTrendScopeVisible refuses a service-scope trend of a service the
// caller may not see (the rule-era scope names resolve to the service
// scope); it reports whether the request may proceed.
func (d Dependencies) trafficTrendScopeVisible(w http.ResponseWriter, r *http.Request, scopeType, scopeID string) bool {
	switch strings.TrimSpace(scopeType) {
	case storage.ServiceTrafficScopeType, "http_rule", "l4_rule":
	default:
		return true
	}
	visible, restricted, err := d.visibleServiceIDSet(r.Context())
	if err != nil {
		writeAccessError(w, err)
		return false
	}
	if !restricted {
		return true
	}
	if id, convErr := strconv.Atoi(strings.TrimSpace(scopeID)); convErr == nil {
		if _, ok := visible[id]; ok {
			return true
		}
	}
	writeAccessError(w, authz.ErrForbidden)
	return false
}

func (d Dependencies) writeTrafficDisabledIfNeeded(w http.ResponseWriter) bool {
	if d.Config.TrafficStatsEnabled {
		return false
	}
	writeJSON(w, http.StatusNotFound, trafficStatsDisabledPayload())
	return true
}

func (d Dependencies) handleTrafficOverview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	if d.writeTrafficDisabledIfNeeded(w) {
		return
	}
	agentFilter := r.URL.Query().Get("agent_id")
	granularity := r.URL.Query().Get("granularity")
	switch granularity {
	case "", "hour", "day", "month":
	default:
		status, payload := mapServiceError(fmt.Errorf("%w: unsupported traffic granularity %q", service.ErrInvalidArgument, granularity))
		writeJSON(w, status, payload)
		return
	}
	if granularity == "" {
		granularity = "day"
	}
	agents, err := d.AgentService.List(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorPayload("failed to list agents"))
		return
	}
	agents, err = d.filterAgents(r.Context(), agents)
	if err != nil {
		writeAccessError(w, err)
		return
	}
	if d.accessFilteringActive(r.Context()) {
		agentIDs := make([]string, 0, len(agents))
		for _, agent := range agents {
			agentIDs = append(agentIDs, agent.ID)
		}
		r = r.WithContext(service.WithVisibleTrafficAgents(r.Context(), agentIDs))
	}
	if agentFilter != "" {
		visible := false
		for _, agent := range agents {
			if agent.ID == agentFilter {
				visible = true
				break
			}
		}
		if !visible {
			writeAccessError(w, authz.ErrForbidden)
			return
		}
	}
	agentNames := make(map[string]string, len(agents))
	for _, a := range agents {
		agentNames[a.ID] = a.Name
	}
	result, err := d.TrafficService.Overview(r.Context(), agentFilter, granularity, agentNames)
	if err != nil {
		status, payload := mapServiceError(err)
		writeJSON(w, status, payload)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"agents":     result.Agents,
		"trend":      result.Trend,
		"host_trend": result.HostTrend,
	})
}

func (d Dependencies) handleTrafficAggregate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	if d.writeTrafficDisabledIfNeeded(w) {
		return
	}
	agentFilter := r.URL.Query().Get("agent_id")
	granularity := r.URL.Query().Get("granularity")
	switch granularity {
	case "", "hour", "day", "month":
	default:
		status, payload := mapServiceError(fmt.Errorf("%w: unsupported traffic granularity %q", service.ErrInvalidArgument, granularity))
		writeJSON(w, status, payload)
		return
	}
	agents, err := d.AgentService.List(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorPayload("failed to list agents"))
		return
	}
	agents, err = d.filterAgents(r.Context(), agents)
	if err != nil {
		writeAccessError(w, err)
		return
	}
	if d.accessFilteringActive(r.Context()) {
		agentIDs := make([]string, 0, len(agents))
		for _, agent := range agents {
			agentIDs = append(agentIDs, agent.ID)
		}
		r = r.WithContext(service.WithVisibleTrafficAgents(r.Context(), agentIDs))
	}
	if agentFilter != "" {
		visible := false
		for _, agent := range agents {
			if agent.ID == agentFilter {
				visible = true
				break
			}
		}
		if !visible {
			writeAccessError(w, authz.ErrForbidden)
			return
		}
	}
	agentNames := make(map[string]string, len(agents))
	for _, a := range agents {
		agentNames[a.ID] = a.Name
	}
	ctx, err := d.withVisibleTrafficServices(r.Context())
	if err != nil {
		writeAccessError(w, err)
		return
	}
	result, err := d.TrafficService.Aggregate(ctx, agentFilter, granularity, agentNames)
	if err != nil {
		status, payload := mapServiceError(err)
		writeJSON(w, status, payload)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":             true,
		"agents":         result.Agents,
		"trend":          result.Trend,
		"category_trend": result.CategoryTrend,
		"top_rules":      result.TopRules,
		"top_nodes":      result.TopNodes,
	})
}

// trafficSummaryBatcher computes lightweight summaries of many agents with
// batched reads (trafficService.Summaries).
type trafficSummaryBatcher interface {
	Summaries(context.Context, []string) (service.TrafficSummaryBatch, error)
}

// handleTrafficSummaries serves GET /traffic-summaries?agent_ids=a,b,...
// (at most 100 ids): {summaries:{agent_id:{used_bytes, quota_bytes,
// remaining_bytes, blocked, direction, cycle_start, cycle_end}}, failed:
// {agent_id: reason}}. Values equal the per-agent traffic summary. Agents
// the caller may not see are left out, as the per-agent summary refuses
// them; an agent that cannot be summarized is listed in failed while the
// others are still answered.
func (d Dependencies) handleTrafficSummaries(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	if d.writeTrafficDisabledIfNeeded(w) {
		return
	}
	ids := uniqueTrafficAgentIDs(parseCSVQuery(r.URL.Query().Get("agent_ids")))
	if len(ids) > service.MaxTrafficSummaryBatch {
		writeJSON(w, http.StatusBadRequest, errorPayload(fmt.Sprintf("at most %d agent_ids are allowed", service.MaxTrafficSummaryBatch)))
		return
	}
	if d.accessFilteringActive(r.Context()) {
		visible := make([]string, 0, len(ids))
		for _, id := range ids {
			ok, err := d.visibleResource(r.Context(), "agent", id)
			if err != nil {
				writeAccessError(w, err)
				return
			}
			if ok {
				visible = append(visible, id)
			}
		}
		ids = visible
	}
	result := service.TrafficSummaryBatch{Summaries: map[string]service.TrafficSummaryLite{}, Failed: map[string]string{}}
	if len(ids) > 0 {
		if batcher, ok := d.TrafficService.(trafficSummaryBatcher); ok {
			batch, err := batcher.Summaries(r.Context(), ids)
			if err != nil {
				status, payload := mapServiceError(err)
				writeJSON(w, status, payload)
				return
			}
			result = batch
		} else {
			var firstErr error
			for _, id := range ids {
				summary, err := d.TrafficService.Summary(r.Context(), id)
				if err != nil {
					if firstErr == nil {
						firstErr = err
					}
					result.Failed[id] = err.Error()
					continue
				}
				result.Summaries[id] = service.TrafficSummaryLite{
					UsedBytes: summary.UsedBytes, QuotaBytes: summary.MonthlyQuotaBytes, RemainingBytes: summary.RemainingBytes,
					Blocked: summary.Blocked, Direction: summary.Policy.Direction, CycleStart: summary.CycleStart, CycleEnd: summary.CycleEnd,
				}
			}
			if len(result.Summaries) == 0 && firstErr != nil {
				status, payload := mapServiceError(firstErr)
				writeJSON(w, status, payload)
				return
			}
		}
	}
	if result.Summaries == nil {
		result.Summaries = map[string]service.TrafficSummaryLite{}
	}
	if result.Failed == nil {
		result.Failed = map[string]string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"summaries": result.Summaries,
		"failed":    result.Failed,
	})
}

func uniqueTrafficAgentIDs(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out
}
