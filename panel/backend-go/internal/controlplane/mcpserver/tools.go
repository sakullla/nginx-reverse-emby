package mcpserver

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type toolSpec struct {
	tool      *mcp.Tool
	validator *jsonschema.Resolved
	action    string
	write     bool
	network   bool
}

// ToolSummary describes a registered MCP tool for settings introspection.
type ToolSummary struct {
	Name        string `json:"name"`
	Action      string `json:"action"`
	Write       bool   `json:"write"`
	Network     bool   `json:"network"`
	Description string `json:"description"`
}

type schema = map[string]any

func object(fields schema, required ...string) schema {
	out := schema{"type": "object", "properties": fields, "additionalProperties": false}
	if len(required) > 0 {
		out["required"] = required
	}
	return out
}

func toolCatalog() map[string]toolSpec {
	text := schema{"type": "string", "minLength": 1, "maxLength": 256}
	id := schema{"type": "string", "maxLength": 128, "pattern": "^[A-Za-z0-9_.:-]+$"}
	number := schema{"type": "integer", "minimum": 1, "maximum": 65535}
	kind := schema{"type": "string", "enum": []string{"web", "port"}}
	target := object(schema{"host": text, "port": number, "url": schema{"type": "string", "maxLength": 2048, "minLength": 1}})
	config := object(schema{
		"kind": kind, "name": text, "tags": schema{"type": "array", "items": text, "maxItems": 64},
		"resource_group_id": id, "entry_agent_id": id, "service_agent_id": id,
		"frontend_url": text, "listen_port": number, "listen_port_end": number,
		"protocol": schema{"type": "string", "enum": []string{"tcp", "udp", "tcp_udp"}},
		"backends": schema{"type": "array", "minItems": 1, "maxItems": 100, "items": target},
		"strategy": id, "path_mode": schema{"type": "string", "enum": []string{"direct", "relay", "auto"}},
		"cutover_mode": schema{"type": "string", "enum": []string{"replace", "parallel"}},
	})
	config["minProperties"] = 1
	entry := object(schema{"entry_agent_id": id, "cutover_mode": config["properties"].(schema)["cutover_mode"]}, "entry_agent_id", "cutover_mode")
	properties := schema{
		"plan_token": text, "action": schema{"type": "string", "enum": []string{"enable", "disable", "retry", "cutover_complete", "cutover_cancel", "restore"}}, "query": text, "kind": kind, "status": id, "event_type": id, "tag": text, "from": text, "to": text,
		"service_id":   schema{"type": "integer", "minimum": 1},
		"bot_id":       id,
		"channel_type": schema{"type": "string", "enum": []string{"webhook", "telegram", "smtp", "bark"}},
		"mode":         schema{"type": "string", "enum": []string{"polling", "webhook"}},
		"version":      text, "request_id": id, "operation_id": id, "task_id": id, "history_id": id,
		"config": config, "page": schema{"type": "integer", "minimum": 1, "maximum": 1000000},
		"page_size": schema{"type": "integer", "minimum": 1, "maximum": 100},
	}
	specs := map[string]toolSpec{}
	add := func(name, action, description, required, optional string, write bool) {
		if write {
			optional += " plan_token"
			required += " request_id"
			if action != Create {
				required += " version"
			}
		}
		fields := schema{}
		for _, key := range strings.Fields(required + " " + optional) {
			fields[key] = properties[key]
		}
		if name == "service_get" {
			fields["page_size"] = schema{"type": "integer", "minimum": 1, "maximum": 50}
		}
		if name == "service_migrate" {
			fields["config"] = entry
		}
		input := object(fields, strings.Fields(required)...)
		b, _ := json.Marshal(input)
		var js jsonschema.Schema
		if err := json.Unmarshal(b, &js); err != nil {
			panic(err)
		}
		resolved, err := js.Resolve(nil)
		if err != nil {
			panic(err)
		}
		network := write || name == "service_diagnose" || name == "telegram_bot_test"
		hint := "No network probes or configuration changes."
		if network {
			hint = "Dispatches a constrained probe. No configuration changes."
		}
		if write {
			hint = "Direct change, may contact agents. Retry with the same request_id. Recover service configuration via history, not external effects."
		}
		specs[name] = toolSpec{action: action, write: write, network: network, validator: resolved, tool: &mcp.Tool{
			Name: name, Description: fmt.Sprintf("%s Permission: %s. %s", description, action, hint), InputSchema: input,
			Annotations: &mcp.ToolAnnotations{ReadOnlyHint: !network, DestructiveHint: &write, OpenWorldHint: &network, IdempotentHint: write},
		}}
	}
	add("services_list", Read, "Search visible services. Disambiguate names by service_id.", "", "query tag kind status page page_size", false)
	add("service_get", Read, "Read service version, nodes, certificate, traffic and health. Page through backends and health targets together (default 20, max 50) until backend_count. Target indices are zero-based.", "service_id", "page page_size", false)
	add("service_history", Read, "Read safe change summaries.", "service_id", "page page_size", false)
	add("alerts_list", Read, "Read visible recent alert deliveries. Filter by status, event_type, service_id or query.", "", "query status event_type service_id page page_size", false)
	add("alert_channels_list", Read, "Read configured alert channel summaries, redacted targets, cooldowns, event counts and recent delivery health without credentials.", "", "query channel_type status page page_size", false)
	add("telegram_bots_list", Read, "Read managed Telegram bot status, mode, binding counts and alert references without credentials or chat details.", "", "query status mode page page_size", false)
	add("nodes_list", Read, "Read visible nodes with status, version, capabilities and revision sync state.", "", "query status tag page page_size", false)
	add("certificates_list", Read, "Read visible certificate metadata, expiration and service bindings without certificate or key material.", "", "query status tag service_id page page_size", false)
	add("service_logs", Logs, "Read bounded, sanitized evidence. Times use RFC3339.", "service_id from to", "page page_size", false)
	add("service_diagnose", Diagnose, "Diagnose the configured service targets.", "service_id", "", false)
	add("telegram_bot_test", Diagnose, "Run a read-only getMe connectivity probe for a managed Telegram bot without changing configuration or sending messages.", "bot_id", "", false)
	add("diagnosis_get", Diagnose, "Read diagnostic status for this service.", "service_id task_id", "", false)
	add("service_preview", Preview, "Offline preview. Supply config for publish/update, or action and service_id for lifecycle actions. Return plan_token to bind the write to this plan.", "", "config service_id version action history_id", false)
	add("service_create", Create, "Publish web or port. Include kind, resource_group_id, entry_agent_id, backends and frontend_url or protocol/listen_port.", "config", "", true)
	add("service_update", Update, "Update supplied fields only. Use service_migrate to move the entry.", "service_id config", "", true)
	add("service_enable", Enable, "Enable an existing service.", "service_id", "", true)
	add("service_disable", Disable, "Stop publishing. Active connections may end.", "service_id", "", true)
	add("service_retry", Retry, "Retry applying the same configuration.", "service_id", "", true)
	add("service_migrate", Cutover, "Move the entry using parallel or replace mode.", "service_id config", "", true)
	add("cutover_complete", Cutover, "Retire the previous entry. Connections may end.", "service_id", "", true)
	add("cutover_cancel", Cutover, "Cancel a parallel migration.", "service_id", "", true)
	add("service_restore", Restore, "Apply an accessible historical configuration as a new change.", "service_id history_id", "", true)
	add("operation_get", Read, "Look up one of this client's writes by request_id or operation_id (including receipt_id).", "", "operation_id request_id", false)
	return specs
}

var catalog = toolCatalog()

func toolCatalogSummary() []ToolSummary {
	items := make([]ToolSummary, 0, len(catalog))
	for _, spec := range catalog {
		items = append(items, ToolSummary{
			Name:        spec.tool.Name,
			Action:      spec.action,
			Write:       spec.write,
			Network:     spec.network,
			Description: spec.tool.Description,
		})
	}
	slices.SortFunc(items, func(a, b ToolSummary) int {
		return strings.Compare(a.Name, b.Name)
	})
	return items
}

func (spec toolSpec) parse(raw json.RawMessage) (Call, error) {
	var call Call
	var obj map[string]any
	if len(raw) == 0 {
		raw = json.RawMessage("{}")
	}
	if json.Unmarshal(raw, &obj) != nil || obj == nil || spec.validator.Validate(obj) != nil {
		return call, ErrInvalid
	}
	// Decode the exact canonical object we validated, never merge duplicate
	// fields from the original JSON into nested structs.
	encoded, err := json.Marshal(obj)
	if err != nil || json.Unmarshal(encoded, &call) != nil {
		return Call{}, ErrInvalid
	}
	call.Tool = spec.tool.Name
	call.Action = spec.action
	if call.Tool == "service_preview" {
		if (call.Config == nil) == (call.PreviewAction == "") || call.PreviewAction != "" && call.ServiceID == 0 || (call.PreviewAction == "restore") != (call.HistoryID != "") {
			return Call{}, ErrInvalid
		}
	}
	if call.Tool == "operation_get" && (call.RequestID == "") == (call.OperationID == "") {
		return Call{}, ErrInvalid
	}
	if call.From != nil && call.To != nil && !call.From.Before(*call.To) {
		return Call{}, ErrInvalid
	}
	if call.Page == 0 {
		call.Page = 1
	}
	if call.PageSize == 0 {
		call.PageSize = 20
	}
	return call, nil
}
