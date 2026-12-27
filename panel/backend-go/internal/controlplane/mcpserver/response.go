package mcpserver

import (
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/sanitize"
)

func errorCode(err error) string {
	for _, known := range []error{ErrInvalid, ErrForbidden, ErrConflict, ErrLimited, ErrUnknown, ErrDeliveryFailed} {
		if errors.Is(err, known) {
			return known.Error()
		}
	}
	return ErrUnavailable.Error()
}

func failure(id string, err error) Result {
	code := errorCode(err)
	next := "Check the operation before retrying."
	switch code {
	case "permission_denied":
		next = "Check the client grant and the issuer's permissions."
	case "invalid_arguments":
		next = "Check operation, required fields and target identifiers against the tool schema."
	case "conflict":
		next = "Refresh the target state and compare a new preview. Do not reuse a stale plan."
	case "delivery_failed":
		next = "Check notifications (channels) and the destination before retrying. Delivery was not confirmed."
	case "rate_limited":
		next = "Wait for the current limit window or running diagnostics to end."
	case "result_unknown":
		next = "Query operation_get with the original request_id. Do not submit a new change."
	}
	return Result{ReceiptID: id, Summary: "Tool call failed: " + code, Status: "failed", NextStep: next, Code: code, CheckedAt: time.Now().UTC()}
}

func response(result Result) *mcp.CallToolResult {
	return &mcp.CallToolResult{StructuredContent: result, IsError: result.Code != "", Content: []mcp.Content{&mcp.TextContent{Text: strings.TrimSpace(result.Summary + " " + result.NextStep)}}}
}

var validID = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,128}$`)
var sensitiveText = regexp.MustCompile(`(?i)(nre_mcp_|[0-9]{5,}(:|%3a)[a-z0-9_-]{20,}|/bot[0-9]+(:|%3a)[a-z0-9_-]+|authorization|bearer\s+|cookie|credential|password|private[\s_-]*key|secret|token|api[\s_-]*key|://[^/\s]*@|[?&#][^\s]*=|-----BEGIN\s+[A-Z0-9\s-]*-----)`)

// Older audit records can contain the caller's unverified version. Keep
// those values private even when reading a database created before the fix.
func (a auditRow) MarshalJSON() ([]byte, error) {
	type row auditRow
	if a.Status == "committed" || (a.ServiceID > 0 && catalog[a.Tool].write) {
		a.Before = committedBefore(a.Before, a.After)
	} else {
		a.Before = ""
	}
	a.After = identifier(a.After)
	return json.Marshal(row(a))
}

func identifier(value string) string {
	if !validID.MatchString(value) || sensitiveText.MatchString(value) {
		return ""
	}
	return value
}

func safeText(value string) string {
	if sensitiveText.MatchString(value) {
		return sanitize.Redacted
	}
	if len(value) > 2048 {
		return sanitize.Redacted
	}
	return sanitize.Text(value, nil)
}

// Tool results are business summaries. Unknown fields, arbitrary map keys,
// private options, log lines, headers, notes and full backend URLs are never
// part of the protocol, even when the service implementation returns them.
var allowedFields = func() map[string]bool {
	keys := strings.Fields(`items total page page_size services service_id id name tags kind status state enabled
		version history_id history created_at updated_at applied_at expires_at checked_at from to actor_id source
		nodes agent_id agent_name entry_agent_id entry_agent_name service_agent_id service_agent_name agent_names target_agent_names online roles entry protocol listen_port listen_port_end
		host port domain path_mode strategy mode routing path entry_address address backend_count backends
		certificate certificates valid days_left issuer traffic bytes_in bytes_out rx_bytes tx_bytes requests
		health healthy unhealthy unknown latency_ms checks issues targets target_index http_status_code stale
		alerts logs counts count level severity timestamp observations missing unverified reason_code code
		changes changed_fields fields field before after diff action impact warnings recoverable progress
		operation_id task_id receipt_id applied required applied_revision required_revision desired_revision
		agents selected active cutover phase previous_entry old_entry_serving from_agent_id from_agent_name to_agent_id to_agent_name
		backend last_success last_failure changed_at status_code reason isolated event_id started_at recovered_at timeline retiring_entry
 used_bytes cycle_start cycle_end not_after connection_impact certificate_action revision new_entry_ready awaiting_completion
 plan_token sent succeeded avg_latency_ms samples loss_rate plan no_op replayed pending failed confirmed summary next_step
 platform capabilities current_revision last_apply_status last_seen_at desired_version package_sync_status
 certificate_id issuer_mode scope self_signed not_before days_remaining target_agent_ids used_by_services
 event_type target_id title attempts channel_type affected_services
 bot_id bot_user_id bot_username bot_display_name binding_count pending_pairings alert_channel_count
 has_proxy webhook_active error_code last_error diagnostic_hint last_activity_at
 channel_id uses_managed_bot target_summary cooldown_seconds event_count events
 delivery_health last_delivery_status last_delivery_at reachable
 operation delivery_id duration_seconds muted_until remaining_seconds retry_count next_retry_at
 certificate_type last_issue_at last_known_good_revision attempt_count retry_cycle next_attempt_at
 attention offline expired expiring disabled unavailable incomplete sync_pending muted
 channels bots has_more tools severity next_tool next_operation verify_tool verify_operation`)
	out := make(map[string]bool, len(keys))
	for _, k := range keys {
		out[k] = true
	}
	return out
}()

func project(value any, depth int) any {
	if depth > 10 {
		return nil
	}
	switch v := value.(type) {
	case map[string]any:
		for k, child := range v {
			if !allowedFields[k] {
				delete(v, k)
				continue
			}
			v[k] = project(child, depth+1)
		}
	case []any:
		for i, child := range v {
			v[i] = project(child, depth+1)
		}
	case string:
		return safeText(v)
	}
	return value
}

func safeResult(result Result) Result {
	result.Status = identifier(result.Status)
	if result.Status == "" {
		result.Status = "unknown"
	}
	result.Summary = safeText(result.Summary)
	if result.Summary == "" {
		result.Summary = "Service operation: " + result.Status
	}
	result.NextStep = safeText(result.NextStep)
	result.OperationID = identifier(result.OperationID)
	result.Version = identifier(result.Version)
	result.TaskID = identifier(result.TaskID)
	result.Code = "" // backend errors must use the typed sentinel errors
	if result.CheckedAt.IsZero() {
		result.CheckedAt = time.Now().UTC()
	}
	if result.Data != nil {
		buf, err := json.Marshal(result.Data)
		var data map[string]any
		if err == nil && len(buf) <= 1<<20 && json.Unmarshal(buf, &data) == nil {
			project(data, 0)
			result.Data = data
		} else {
			result.Data = nil
			result.NextStep = "Narrow the requested page or time window."
		}
	}
	return result
}
