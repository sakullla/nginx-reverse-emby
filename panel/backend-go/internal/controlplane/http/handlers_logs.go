package http

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

const (
	defaultLogQueryTimeout = 10 * time.Second
	defaultLogQueryLimit   = 200
	maxLogQueryLimit       = 1000
)

type logTaskWaiter interface {
	CreateAndDispatchContext(context.Context, service.TaskCreateRequest) (service.TaskRecord, error)
	WaitForTask(context.Context, string) (service.TaskRecord, error)
}

func (d Dependencies) handleAgentAccessLogs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	agentID := strings.TrimSpace(r.PathValue("agentID"))
	if agentID == "" {
		writeJSON(w, http.StatusBadRequest, errorPayload("agent_id is required"))
		return
	}
	if visible, err := d.visibleResource(r.Context(), "agent", agentID); err != nil {
		writeAccessError(w, err)
		return
	} else if !visible {
		writeJSON(w, http.StatusForbidden, errorPayloadCode("forbidden", "forbidden"))
		return
	}
	if d.AgentService != nil {
		if _, err := d.AgentService.Get(r.Context(), agentID); err != nil {
			status, payload := mapServiceError(err)
			writeJSON(w, status, payload)
			return
		}
	}

	payload, err := buildAccessLogTaskPayload(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorPayload(err.Error()))
		return
	}
	// A restricted caller sees only the access log entries of its services:
	// filtering by a hidden service is refused, and entries of hidden
	// services are dropped from the result.
	visibleServices, restricted, err := d.visibleServiceIDSet(r.Context())
	if err != nil {
		writeAccessError(w, err)
		return
	}
	requestedServiceID, hasServiceID := payload["service_id"].(int)
	if restricted {
		if hasServiceID {
			if _, visible := visibleServices[requestedServiceID]; !visible {
				writeJSON(w, http.StatusForbidden, errorPayloadCode("forbidden", "forbidden"))
				return
			}
		}
		r = r.WithContext(context.WithValue(r.Context(), accessLogVisibleServicesKey{}, visibleServices))
	}
	entryOwnerByID, queryEntryIDs := d.accessLogServiceLookup(r.Context(), requestedServiceID)
	d.dispatchAccessLogQuery(w, r, agentID, payload, queryEntryIDs, entryOwnerByID)
}

func (d Dependencies) handleAgentRuntimeLogs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	agentID := strings.TrimSpace(r.PathValue("agentID"))
	if agentID == "" {
		writeJSON(w, http.StatusBadRequest, errorPayload("agent_id is required"))
		return
	}
	if visible, err := d.visibleResource(r.Context(), "agent", agentID); err != nil {
		writeAccessError(w, err)
		return
	} else if !visible {
		writeJSON(w, http.StatusForbidden, errorPayloadCode("forbidden", "forbidden"))
		return
	}
	if d.AgentService != nil {
		if _, err := d.AgentService.Get(r.Context(), agentID); err != nil {
			status, payload := mapServiceError(err)
			writeJSON(w, status, payload)
			return
		}
	}

	payload, err := buildRuntimeLogTaskPayload(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorPayload(err.Error()))
		return
	}
	d.dispatchAgentLogQuery(w, r, agentID, service.TaskTypeQueryAgentLogs, payload)
}

func (d Dependencies) dispatchAccessLogQuery(
	w http.ResponseWriter,
	r *http.Request,
	agentID string,
	payload map[string]any,
	queryEntryIDs []int,
	entryOwnerByID map[int]int,
) {
	if d.TaskService == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"ok":            false,
			"code":          "agent_offline",
			"agent_offline": true,
			"message":       "agent task stream is unavailable",
		})
		return
	}

	queryCtx, cancel := context.WithTimeout(r.Context(), defaultLogQueryTimeout)
	defer cancel()

	var payloads []map[string]any
	if len(queryEntryIDs) > 1 {
		payloads = make([]map[string]any, 0, len(queryEntryIDs))
		for _, entryID := range queryEntryIDs {
			cloned := cloneLogTaskPayload(payload)
			cloned["service_id"] = entryID
			cloned["rule_id"] = entryID
			payloads = append(payloads, cloned)
		}
	} else {
		payloads = []map[string]any{payload}
	}

	entries := []any{}
	total := 0
	truncated := false
	enabled := false
	sawEnabled := false

	for _, taskPayload := range payloads {
		record, err := d.executeAgentLogQueryTask(queryCtx, agentID, service.TaskTypeQueryAccessLogs, taskPayload)
		if err != nil {
			writeAgentLogQueryError(w, err)
			return
		}
		if record.State != "completed" {
			msg := strings.TrimSpace(record.Error)
			if msg == "" {
				msg = "节点执行日志查询失败"
			}
			writeJSON(w, http.StatusBadGateway, map[string]any{
				"ok":      false,
				"code":    "log_query_failed",
				"message": msg,
			})
			return
		}

		taskEntries, _ := record.Result["entries"].([]any)
		entries = append(entries, taskEntries...)
		switch v := record.Result["total"].(type) {
		case float64:
			total += int(v)
		case int:
			total += v
		}
		if t, _ := record.Result["truncated"].(bool); t {
			truncated = true
		}
		if rawEnabled, exists := record.Result["enabled"]; exists {
			if b, ok := rawEnabled.(bool); ok {
				sawEnabled = true
				if b {
					enabled = true
				}
			}
		} else {
			sawEnabled = true
			enabled = true
		}
	}

	if !sawEnabled {
		enabled = true
	}

	if len(payloads) > 1 {
		sort.SliceStable(entries, func(i, j int) bool {
			ti, oki := parseAccessLogEntryTimestamp(entries[i])
			tj, okj := parseAccessLogEntryTimestamp(entries[j])
			if oki && okj {
				return ti.After(tj)
			}
			return oki && !okj
		})
		if limit, ok := payload["limit"].(int); ok && limit > 0 && len(entries) > limit {
			entries = entries[:limit]
			truncated = true
		}
	}

	normalizeAccessLogEntriesWithOwners(entries, entryOwnerByID)
	if visible, ok := r.Context().Value(accessLogVisibleServicesKey{}).(map[int]struct{}); ok {
		kept, dropped := filterAccessLogEntries(entries, visible)
		entries = kept
		if total -= dropped; total < len(kept) {
			total = len(kept)
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"agent_id":  agentID,
		"entries":   entries,
		"total":     total,
		"truncated": truncated,
		"enabled":   enabled,
	})
}

func (d Dependencies) executeAgentLogQueryTask(ctx context.Context, agentID, taskType string, payload map[string]any) (service.TaskRecord, error) {
	if waiter, ok := d.TaskService.(logTaskWaiter); ok {
		record, err := waiter.CreateAndDispatchContext(ctx, service.TaskCreateRequest{
			AgentID: agentID,
			Type:    taskType,
			Payload: payload,
			TTL:     defaultLogQueryTimeout,
		})
		if err != nil {
			return service.TaskRecord{}, err
		}
		return waiter.WaitForTask(ctx, record.ID)
	}
	record, err := d.TaskService.CreateAndDispatch(service.TaskCreateRequest{
		AgentID: agentID,
		Type:    taskType,
		Payload: payload,
		TTL:     defaultLogQueryTimeout,
	})
	if err != nil {
		return service.TaskRecord{}, err
	}
	return pollTaskUntilTerminal(ctx, d.TaskService, agentID, record.ID)
}

func writeAgentLogQueryError(w http.ResponseWriter, err error) {
	if errors.Is(err, service.ErrAgentNotFound) || strings.Contains(strings.ToLower(err.Error()), "task session unavailable") {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"ok":            false,
			"code":          "agent_offline",
			"agent_offline": true,
			"message":       "节点当前离线或任务通道未连接，无法拉取实时日志",
		})
		return
	}
	if errors.Is(err, context.DeadlineExceeded) {
		writeJSON(w, http.StatusGatewayTimeout, map[string]any{
			"ok":      false,
			"code":    "log_query_timeout",
			"message": "查询节点日志超时",
		})
		return
	}
	status, errBody := mapServiceError(err)
	writeJSON(w, status, errBody)
}

func (d Dependencies) accessLogServiceLookup(ctx context.Context, requestedServiceID int) (map[int]int, []int) {
	if d.ServiceService == nil {
		if requestedServiceID > 0 {
			return nil, []int{requestedServiceID}
		}
		return nil, nil
	}
	entryOwnerByID := map[int]int{}
	var queryEntryIDs []int
	registerView := func(view service.ServiceView) {
		entryIDs := storage.ServiceRuntimeEntryIDs(view.Service)
		matched := requestedServiceID > 0 && view.ID == requestedServiceID
		for _, entryID := range entryIDs {
			entryOwnerByID[entryID] = view.ID
			if requestedServiceID > 0 && entryID == requestedServiceID {
				matched = true
			}
		}
		if matched {
			queryEntryIDs = entryIDs
		}
	}
	if page, err := d.ServiceService.ListPage(ctx, service.ServiceListQuery{Page: 1}); err == nil {
		for _, view := range page.Items {
			registerView(view)
		}
	}
	if requestedServiceID > 0 && len(queryEntryIDs) == 0 {
		if view, err := d.ServiceService.Get(ctx, requestedServiceID); err == nil {
			registerView(view)
		}
	}
	if requestedServiceID > 0 && len(queryEntryIDs) == 0 {
		queryEntryIDs = []int{requestedServiceID}
	}
	return entryOwnerByID, queryEntryIDs
}

func cloneLogTaskPayload(payload map[string]any) map[string]any {
	cloned := make(map[string]any, len(payload))
	for k, v := range payload {
		cloned[k] = v
	}
	return cloned
}

func parseAccessLogEntryTimestamp(raw any) (time.Time, bool) {
	entry, ok := raw.(map[string]any)
	if !ok {
		return time.Time{}, false
	}
	str, ok := entry["timestamp"].(string)
	if !ok {
		return time.Time{}, false
	}
	str = strings.TrimSpace(str)
	if str == "" {
		return time.Time{}, false
	}
	if ts, err := time.Parse(time.RFC3339Nano, str); err == nil {
		return ts, true
	}
	if ts, err := time.Parse(time.RFC3339, str); err == nil {
		return ts, true
	}
	return time.Time{}, false
}

func (d Dependencies) dispatchAgentLogQuery(w http.ResponseWriter, r *http.Request, agentID, taskType string, payload map[string]any) {
	if d.TaskService == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"ok":            false,
			"code":          "agent_offline",
			"agent_offline": true,
			"message":       "agent task stream is unavailable",
		})
		return
	}

	queryCtx, cancel := context.WithTimeout(r.Context(), defaultLogQueryTimeout)
	defer cancel()

	record, err := d.executeAgentLogQueryTask(queryCtx, agentID, taskType, payload)
	if err != nil {
		writeAgentLogQueryError(w, err)
		return
	}

	if record.State != "completed" {
		msg := strings.TrimSpace(record.Error)
		if msg == "" {
			msg = "节点执行日志查询失败"
		}
		writeJSON(w, http.StatusBadGateway, map[string]any{
			"ok":      false,
			"code":    "log_query_failed",
			"message": msg,
		})
		return
	}

	entries, _ := record.Result["entries"].([]any)
	if entries == nil {
		entries = []any{}
	}
	total := 0
	switch v := record.Result["total"].(type) {
	case float64:
		total = int(v)
	case int:
		total = v
	}
	truncated, _ := record.Result["truncated"].(bool)
	payloadResp := map[string]any{
		"ok":        true,
		"agent_id":  agentID,
		"entries":   entries,
		"total":     total,
		"truncated": truncated,
	}
	if taskType == service.TaskTypeQueryAccessLogs {
		normalizeAccessLogEntries(entries)
		if visible, ok := r.Context().Value(accessLogVisibleServicesKey{}).(map[int]struct{}); ok {
			kept, dropped := filterAccessLogEntries(entries, visible)
			payloadResp["entries"] = kept
			if total -= dropped; total < len(kept) {
				total = len(kept)
			}
			payloadResp["total"] = total
		}
		enabled := true
		if rawEnabled, exists := record.Result["enabled"]; exists {
			if b, ok := rawEnabled.(bool); ok {
				enabled = b
			}
		}
		payloadResp["enabled"] = enabled
	}

	writeJSON(w, http.StatusOK, payloadResp)
}

func pollTaskUntilTerminal(ctx context.Context, tasks TaskService, agentID, taskID string) (service.TaskRecord, error) {
	ticker := time.NewTicker(25 * time.Millisecond)
	defer ticker.Stop()
	for {
		rec, err := tasks.Get(ctx, agentID, taskID)
		if err != nil {
			return service.TaskRecord{}, err
		}
		if rec.State == "completed" || rec.State == "failed" {
			return rec, nil
		}
		select {
		case <-ctx.Done():
			return service.TaskRecord{}, ctx.Err()
		case <-ticker.C:
		}
	}
}

// logQueryServiceID reads the service filter of an access log query:
// service_id, or the deprecated rule_id alias. Both may be given only with
// the same value.
func logQueryServiceID(rawServiceID, rawRuleID string) (int, bool, error) {
	parse := func(name, raw string) (int, bool, error) {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return 0, false, nil
		}
		id, err := strconv.Atoi(raw)
		if err != nil || id < 0 {
			return 0, false, errors.New("invalid " + name)
		}
		return id, true, nil
	}
	serviceID, hasService, err := parse("service_id", rawServiceID)
	if err != nil {
		return 0, false, err
	}
	ruleID, hasRule, err := parse("rule_id", rawRuleID)
	if err != nil {
		return 0, false, err
	}
	if hasService && hasRule && serviceID != ruleID {
		return 0, false, errors.New("service_id conflicts with rule_id")
	}
	if hasService {
		return serviceID, true, nil
	}
	return ruleID, hasRule, nil
}

// accessLogVisibleServicesKey carries the service IDs a restricted caller may
// see into the access log result filtering.
type accessLogVisibleServicesKey struct{}

// filterAccessLogEntries drops the entries attributed to a service outside
// visible; entries without a service (unmatched requests) are kept.
func filterAccessLogEntries(entries []any, visible map[int]struct{}) ([]any, int) {
	kept := make([]any, 0, len(entries))
	dropped := 0
	for _, raw := range entries {
		entry, ok := raw.(map[string]any)
		if !ok {
			kept = append(kept, raw)
			continue
		}
		id, has := accessLogEntryServiceID(entry["service_id"])
		if has {
			if _, allowed := visible[id]; !allowed {
				dropped++
				continue
			}
		}
		kept = append(kept, raw)
	}
	return kept, dropped
}

// accessLogEntryServiceID reads an entry's service_id; zero or absent means
// the request matched no service.
func accessLogEntryServiceID(raw any) (int, bool) {
	var id int
	switch value := raw.(type) {
	case float64:
		id = int(value)
	case int:
		id = value
	case int64:
		id = int(value)
	case string:
		parsed, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil {
			return 0, false
		}
		id = parsed
	default:
		return 0, false
	}
	return id, id > 0
}

// normalizeAccessLogEntries gives every access log entry a service_id:
// agents that predate services report rule_id only.
func normalizeAccessLogEntries(entries []any) {
	normalizeAccessLogEntriesWithOwners(entries, nil)
}

// normalizeAccessLogEntriesWithOwners populates service_id from rule_id when
// absent and maps secondary runtime entry IDs (such as tcp_udp's UDP rule ID)
// back to the owning service.ID.
func normalizeAccessLogEntriesWithOwners(entries []any, entryOwnerByID map[int]int) {
	for _, raw := range entries {
		entry, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		if _, has := entry["service_id"]; !has {
			if ruleID, has := entry["rule_id"]; has {
				entry["service_id"] = ruleID
			}
		}
		if len(entryOwnerByID) == 0 {
			continue
		}
		if id, has := accessLogEntryServiceID(entry["service_id"]); has {
			if ownerID, mapped := entryOwnerByID[id]; mapped && ownerID > 0 && ownerID != id {
				entry["service_id"] = ownerID
			}
		}
	}
}

func buildAccessLogTaskPayload(r *http.Request) (map[string]any, error) {
	q := r.URL.Query()
	payload := map[string]any{}
	if protocol := strings.TrimSpace(q.Get("protocol")); protocol != "" {
		payload["protocol"] = protocol
	}
	if statusClass := strings.TrimSpace(q.Get("status_class")); statusClass != "" {
		payload["status_class"] = statusClass
	}
	if keyword := strings.TrimSpace(q.Get("q")); keyword != "" {
		payload["q"] = keyword
	}
	serviceID, hasServiceID, err := logQueryServiceID(q.Get("service_id"), q.Get("rule_id"))
	if err != nil {
		return nil, err
	}
	if hasServiceID {
		// service_id is the current filter; rule_id carries the same ID for
		// agents that predate services (both name the same runtime entry).
		payload["service_id"] = serviceID
		payload["rule_id"] = serviceID
	}
	if rawStatus := strings.TrimSpace(q.Get("status")); rawStatus != "" {
		if strings.HasSuffix(strings.ToLower(rawStatus), "xx") {
			payload["status_class"] = strings.ToLower(rawStatus)
		} else {
			code, err := strconv.Atoi(rawStatus)
			if err != nil || code < 100 || code > 599 {
				return nil, errors.New("invalid status")
			}
			payload["status"] = code
		}
	}
	if since := strings.TrimSpace(q.Get("since")); since != "" {
		if _, err := parseQueryTimestamp(since); err != nil {
			return nil, errors.New("invalid since timestamp")
		}
		payload["since"] = since
	}
	if until := strings.TrimSpace(q.Get("until")); until != "" {
		if _, err := parseQueryTimestamp(until); err != nil {
			return nil, errors.New("invalid until timestamp")
		}
		payload["until"] = until
	}
	limit := defaultLogQueryLimit
	if rawLimit := strings.TrimSpace(q.Get("limit")); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil || parsed <= 0 {
			return nil, errors.New("invalid limit")
		}
		if parsed > maxLogQueryLimit {
			parsed = maxLogQueryLimit
		}
		limit = parsed
	}
	payload["limit"] = limit
	return payload, nil
}

func buildRuntimeLogTaskPayload(r *http.Request) (map[string]any, error) {
	q := r.URL.Query()
	payload := map[string]any{}
	if level := strings.TrimSpace(q.Get("level")); level != "" {
		payload["level"] = strings.ToLower(level)
	}
	if keyword := strings.TrimSpace(q.Get("q")); keyword != "" {
		payload["q"] = keyword
	}
	if since := strings.TrimSpace(q.Get("since")); since != "" {
		if _, err := parseQueryTimestamp(since); err != nil {
			return nil, errors.New("invalid since timestamp")
		}
		payload["since"] = since
	}
	if until := strings.TrimSpace(q.Get("until")); until != "" {
		if _, err := parseQueryTimestamp(until); err != nil {
			return nil, errors.New("invalid until timestamp")
		}
		payload["until"] = until
	}
	limit := defaultLogQueryLimit
	if rawLimit := strings.TrimSpace(q.Get("limit")); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil || parsed <= 0 {
			return nil, errors.New("invalid limit")
		}
		if parsed > maxLogQueryLimit {
			parsed = maxLogQueryLimit
		}
		limit = parsed
	}
	payload["limit"] = limit
	return payload, nil
}

func parseQueryTimestamp(raw string) (time.Time, error) {
	parsed, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		parsed, err = time.Parse(time.RFC3339, raw)
		if err != nil {
			return time.Time{}, err
		}
	}
	return parsed.UTC(), nil
}
