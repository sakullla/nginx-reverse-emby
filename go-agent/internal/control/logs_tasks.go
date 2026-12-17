package control

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/observability"
)

// HandleLogQueryTask serves read-only query_access_logs and query_agent_logs
// tasks against the provided access log store and process log buffer.
func HandleLogQueryTask(task TaskMessage, accessLogs *observability.AccessLogStore, processLogs *observability.ProcessLogBuffer) (map[string]any, error) {
	switch strings.TrimSpace(task.TaskType) {
	case TaskTypeQueryAccessLogs:
		if accessLogs == nil {
			accessLogs = observability.DefaultAccessLogStore()
		}
		query, err := parseAccessLogQuery(task.RawPayload)
		if err != nil {
			return nil, err
		}
		result := accessLogs.Query(query)
		return encodeLogQueryResult(result)
	case TaskTypeQueryAgentLogs:
		if processLogs == nil {
			processLogs = observability.DefaultProcessLogBuffer()
		}
		query, err := parseProcessLogQuery(task.RawPayload)
		if err != nil {
			return nil, err
		}
		result := processLogs.Query(query)
		return encodeLogQueryResult(result)
	default:
		return nil, fmt.Errorf("unsupported log query task type %q", task.TaskType)
	}
}

func parseAccessLogQuery(payload map[string]any) (observability.AccessLogQuery, error) {
	q := observability.AccessLogQuery{}
	if len(payload) == 0 {
		return q, nil
	}
	if v, ok := payload["protocol"].(string); ok {
		q.Protocol = strings.TrimSpace(v)
	}
	if v, ok := payload["status_class"].(string); ok {
		q.StatusClass = strings.TrimSpace(v)
	}
	if v, ok := payload["q"].(string); ok {
		q.Keyword = strings.TrimSpace(v)
	} else if v, ok := payload["keyword"].(string); ok {
		q.Keyword = strings.TrimSpace(v)
	}
	if serviceID, ok, err := parsePayloadInt(payload, "service_id"); err != nil {
		return observability.AccessLogQuery{}, fmt.Errorf("invalid service_id: %w", err)
	} else if ok {
		q.ServiceID = serviceID
	} else if ruleID, ok, err := parsePayloadInt(payload, "rule_id"); err != nil {
		// rule_id is accepted from control planes that predate services.
		return observability.AccessLogQuery{}, fmt.Errorf("invalid rule_id: %w", err)
	} else if ok {
		q.ServiceID = ruleID
	}
	if status, ok, err := parsePayloadInt(payload, "status"); err != nil {
		return observability.AccessLogQuery{}, fmt.Errorf("invalid status: %w", err)
	} else if ok {
		q.Status = status
	}
	if limit, ok, err := parsePayloadInt(payload, "limit"); err != nil {
		return observability.AccessLogQuery{}, fmt.Errorf("invalid limit: %w", err)
	} else if ok {
		q.Limit = limit
	}
	if since, err := parsePayloadTime(payload, "since"); err != nil {
		return observability.AccessLogQuery{}, fmt.Errorf("invalid since: %w", err)
	} else if since != nil {
		q.Since = since
	}
	if until, err := parsePayloadTime(payload, "until"); err != nil {
		return observability.AccessLogQuery{}, fmt.Errorf("invalid until: %w", err)
	} else if until != nil {
		q.Until = until
	}
	return q, nil
}

func parseProcessLogQuery(payload map[string]any) (observability.ProcessLogQuery, error) {
	q := observability.ProcessLogQuery{}
	if len(payload) == 0 {
		return q, nil
	}
	if v, ok := payload["level"].(string); ok {
		q.Level = strings.TrimSpace(v)
	}
	if v, ok := payload["q"].(string); ok {
		q.Keyword = strings.TrimSpace(v)
	} else if v, ok := payload["keyword"].(string); ok {
		q.Keyword = strings.TrimSpace(v)
	}
	if limit, ok, err := parsePayloadInt(payload, "limit"); err != nil {
		return observability.ProcessLogQuery{}, fmt.Errorf("invalid limit: %w", err)
	} else if ok {
		q.Limit = limit
	}
	if since, err := parsePayloadTime(payload, "since"); err != nil {
		return observability.ProcessLogQuery{}, fmt.Errorf("invalid since: %w", err)
	} else if since != nil {
		q.Since = since
	}
	if until, err := parsePayloadTime(payload, "until"); err != nil {
		return observability.ProcessLogQuery{}, fmt.Errorf("invalid until: %w", err)
	} else if until != nil {
		q.Until = until
	}
	return q, nil
}

func parsePayloadInt(payload map[string]any, key string) (int, bool, error) {
	raw, exists := payload[key]
	if !exists || raw == nil {
		return 0, false, nil
	}
	switch v := raw.(type) {
	case int:
		return v, true, nil
	case int64:
		return int(v), true, nil
	case float64:
		return int(v), true, nil
	case json.Number:
		n, err := v.Int64()
		return int(n), true, err
	case string:
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			return 0, false, nil
		}
		n, err := strconv.Atoi(trimmed)
		return n, true, err
	default:
		return 0, false, fmt.Errorf("unsupported integer type %T", raw)
	}
}

func parsePayloadTime(payload map[string]any, key string) (*time.Time, error) {
	raw, exists := payload[key]
	if !exists || raw == nil {
		return nil, nil
	}
	str, ok := raw.(string)
	if !ok {
		return nil, fmt.Errorf("expected RFC3339 timestamp string")
	}
	str = strings.TrimSpace(str)
	if str == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339Nano, str)
	if err != nil {
		parsed, err = time.Parse(time.RFC3339, str)
		if err != nil {
			return nil, err
		}
	}
	utc := parsed.UTC()
	return &utc, nil
}

func encodeLogQueryResult(result any) (map[string]any, error) {
	encoded, err := json.Marshal(result)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal(encoded, &out); err != nil {
		return nil, err
	}
	return out, nil
}
