package mcpserver

import (
	"encoding/json"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
)

type operationSpec struct {
	name        string
	description string
	input       schema
	previewOf   string
	validator   *jsonschema.Resolved
	action      string
	write       bool
	network     bool
}

type schema = map[string]any

// Preview and execution use the same target schema. Adding a new operation
// requires a distinct permission and an explicit description of its effects.
var opsTools = []struct{ name, action, target, description string }{
	{"node_retry", NodeRetry, "agent_id revision", "Retry the current failed revision on this node. Verify with infrastructure (node)."},
	{"certificate_create", CertificateCreate, "agent_id domain issuer_mode", "Create an enabled single-node ACME HTTPS certificate. Issuance consumes quota."},
	{"certificate_update", CertificateUpdate, "agent_id certificate_id issuer_mode", "Switch issuance mode on an existing single-node ACME HTTPS certificate. Issuance may consume quota."},
	{"certificate_renew", CertificateRenew, "certificate_id", "Request renewal of an enabled managed ACME certificate. May consume issuer quota. Check infrastructure (certificate)."},
	{"alert_channel_test", AlertSend, "channel_id", "Send a real test notification to the configured destination."},
	{"alert_delivery_retry", AlertSend, "delivery_id", "Resend one failed alert to its configured channel. This can duplicate a notification."},
	{"alert_mute_set", AlertMute, "duration_seconds", "Mute automatic notifications globally for 1 to 60 minutes. Does not replace an active mute."},
	{"alert_mute_clear", AlertMute, "", "Clear the active global notification mute. Delivery resumes immediately."},
	{"telegram_bot_sync", TelegramSync, "bot_id", "Sync the managed bot command menu and restore its configured webhook or polling mode."},
}

func object(fields schema, required ...string) schema {
	out := schema{"type": "object", "properties": fields, "additionalProperties": false}
	if len(required) > 0 {
		out["required"] = required
	}
	return out
}

func operationCatalog() map[string]operationSpec {
	text := schema{"type": "string", "minLength": 1, "maxLength": 256}
	id := schema{"type": "string", "maxLength": 128, "pattern": "^[A-Za-z0-9_.:-]+$"}
	number := schema{"type": "integer", "minimum": 1, "maximum": 65535}
	kind := schema{"type": "string", "enum": []string{"web", "port"}}
	target := object(schema{"host": text, "port": number, "url": schema{"type": "string", "maxLength": 2048, "minLength": 1}})
	config := object(schema{
		"kind": kind, "name": text, "tags": schema{"type": "array", "items": text, "maxItems": 64},
		"entry_agent_id": id, "service_agent_id": id,
		"frontend_url": text, "listen_port": number, "listen_port_end": number,
		"protocol": schema{"type": "string", "enum": []string{"tcp", "udp", "tcp_udp"}},
		"backends": schema{"type": "array", "minItems": 1, "maxItems": 100, "items": target},
		"strategy": id, "path_mode": schema{"type": "string", "enum": []string{"direct", "relay", "auto"}},
		"cutover_mode": schema{"type": "string", "enum": []string{"replace", "parallel"}},
	})
	config["minProperties"] = 1
	entry := object(schema{"entry_agent_id": id, "cutover_mode": config["properties"].(schema)["cutover_mode"]}, "entry_agent_id", "cutover_mode")
	properties := schema{
		"plan_token": text, "query": text, "kind": kind, "status": id, "event_type": id, "tag": text, "from": text, "to": text,
		"service_id": schema{"type": "integer", "minimum": 1, "maximum": 9007199254740991},
		"bot_id":     id,
		"agent_id":   id, "channel_id": id,
		"revision":         schema{"type": "integer", "minimum": 1, "maximum": 9007199254740991},
		"delivery_id":      schema{"type": "integer", "minimum": 1, "maximum": 9007199254740991},
		"domain":           schema{"type": "string", "minLength": 3, "maxLength": 253},
		"issuer_mode":      schema{"type": "string", "enum": []string{"local_http01", "master_cf_dns"}},
		"certificate_id":   schema{"type": "integer", "minimum": 1, "maximum": 9007199254740991},
		"duration_seconds": schema{"type": "integer", "minimum": 60, "maximum": 3600},
		"confirm":          schema{"type": "boolean", "const": true},
		"channel_type":     schema{"type": "string", "enum": []string{"webhook", "telegram", "smtp", "bark"}},
		"mode":             schema{"type": "string", "enum": []string{"polling", "webhook"}},
		"version":          text, "request_id": id, "operation_id": id, "task_id": id, "history_id": id,
		"config": config, "page": schema{"type": "integer", "minimum": 1, "maximum": 1000000},
		"page_size": schema{"type": "integer", "minimum": 1, "maximum": 100},
	}
	specs := map[string]operationSpec{}
	define := func(name, action, description, required, optional, previewOf string, write bool) operationSpec {
		fields := schema{}
		for _, key := range strings.Fields(required + " " + optional) {
			fields[key] = properties[key]
		}
		if name == "service_get" {
			fields["page_size"] = schema{"type": "integer", "minimum": 1, "maximum": 50}
		}
		if name == "service_migrate" || previewOf == "service_migrate" {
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
		return operationSpec{name: name, action: action, description: description, input: input, validator: resolved, previewOf: previewOf, write: write, network: network}
	}
	add := func(name, action, description, required, optional string, write bool) {
		if write {
			if action == Delete {
				required += " request_id version"
				specs["preview:"+name] = define("service_preview", Preview, description, required, optional, name, false)
				required += " plan_token confirm"
			} else if IsOperationsAction(action) {
				specs["preview:"+name] = define("ops_preview", Preview, description, required+" request_id", optional, name, false)
				required += " request_id plan_token confirm"
			} else {
				specs["preview:"+name] = define("service_preview", Preview, description, required, optional+" request_id version", name, false)
				optional += " plan_token"
				required += " request_id"
				if action != Create {
					required += " version"
				}
			}
		}
		specs[name] = define(name, action, description, required, optional, "", write)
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
	add("service_create", Create, "Publish web or port. Include kind, entry_agent_id, backends and frontend_url or protocol/listen_port.", "config", "", true)
	add("service_update", Update, "Update supplied fields only. Use service_migrate to move the entry.", "service_id config", "", true)
	add("service_enable", Enable, "Enable an existing service.", "service_id", "", true)
	add("service_disable", Disable, "Stop publishing. Active connections may end.", "service_id", "", true)
	add("service_delete", Delete, "Remove a service and its history permanently. Connections may end. Shared resources are retained.", "service_id", "", true)
	add("service_retry", Retry, "Retry applying the same configuration.", "service_id", "", true)
	add("service_migrate", Cutover, "Move the entry using parallel or replace mode.", "service_id config", "", true)
	add("cutover_complete", Cutover, "Retire the previous entry. Connections may end.", "service_id", "", true)
	add("cutover_cancel", Cutover, "Cancel a parallel migration.", "service_id", "", true)
	add("service_restore", Restore, "Apply an accessible historical configuration as a new change.", "service_id history_id", "", true)
	add("operation_get", Read, "Look up one of this client's writes by request_id or operation_id (including receipt_id).", "", "operation_id request_id", false)
	add("ops_overview", Read, "Start here for scoped health, service issues, node sync, certificate expiry, notification failures and next tools. Counts cover visible resources only.", "", "page page_size", false)
	add("node_get", Read, "Inspect one visible node and its desired revision, apply status and retry evidence.", "agent_id", "", false)
	add("certificate_get", Read, "Inspect one visible public certificate, renewal state, target nodes and affected services. No key material.", "certificate_id", "", false)
	add("alert_mute_get", Read, "Check whether automatic notifications are globally muted and when they resume.", "", "", false)
	for _, op := range opsTools {
		optional := ""
		description := op.description
		if op.name == "certificate_renew" {
			optional = "agent_id"
			description += " For local_http01 with multiple targets specify one assigned agent_id. Omit it for master_cf_dns."
		}
		add(op.name, op.action, description, op.target, optional, true)
	}
	return specs
}

var catalog = operationCatalog()

// CertificateHostname restricts MCP issuance to a single DNS hostname.
func CertificateHostname(host string) bool {
	return domain(host) && strings.Contains(host, ".")
}

func (spec operationSpec) parse(raw json.RawMessage) (Call, error) {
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
	call.Tool = spec.name
	call.Action = spec.action
	if spec.previewOf != "" {
		call.Operation = spec.previewOf
	}
	if call.Domain != "" {
		if !CertificateHostname(call.Domain) {
			return Call{}, ErrInvalid
		}
		call.Domain = strings.ToLower(call.Domain)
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
