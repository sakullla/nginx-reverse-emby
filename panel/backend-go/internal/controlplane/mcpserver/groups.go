package mcpserver

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type OperationSummary struct {
	Name        string `json:"name"`
	Action      string `json:"action"`
	Description string `json:"description"`
	Write       bool   `json:"write"`
	Network     bool   `json:"network"`
}

type ToolSummary struct {
	Name        string             `json:"name"`
	Description string             `json:"description"`
	Actions     []string           `json:"actions"`
	Operations  []OperationSummary `json:"operations"`
	Write       bool               `json:"write"`
	Network     bool               `json:"network"`
}

// Only these eight names cross the MCP boundary. Internal action keys stay
// granular so permissions, quotas, audit and receipts follow the exact action.
type choice struct{ selector, key string }
type group struct {
	name, description string
	choices           []choice
}

var groups = func() []group {
	var previews, writes []choice
	for key, spec := range catalog {
		if spec.write {
			previews = append(previews, choice{key, "preview:" + key})
			writes = append(writes, choice{key, key})
		}
	}
	byName := func(a, b choice) int { return strings.Compare(a.selector, b.selector) }
	slices.SortFunc(previews, byName)
	slices.SortFunc(writes, byName)
	return []group{
		{"ops_overview", catalog["ops_overview"].description, []choice{{"", "ops_overview"}}},
		{"services", "List or inspect services. Check version before writes. For get, page through all backends (max 50 per page). Log times use RFC3339, at most 24 hours.", []choice{{"list", "services_list"}, {"get", "service_get"}, {"history", "service_history"}, {"logs", "service_logs"}}},
		{"infrastructure", "Inspect visible nodes, revision progress and public certificate renewal state. For nodes, version is a reported label. An empty desired_version means unpinned. Check package_sync_status for binary alignment.", []choice{{"nodes", "nodes_list"}, {"node", "node_get"}, {"certificates", "certificates_list"}, {"certificate", "certificate_get"}}},
		{"notifications", "Read recent alerts, channel delivery health, global mute state and managed Telegram bot status.", []choice{{"alerts", "alerts_list"}, {"channels", "alert_channels_list"}, {"mute", "alert_mute_get"}, {"bots", "telegram_bots_list"}}},
		{"diagnose", "Run constrained probes. Poll a service diagnosis with result. Telegram checks bot identity without sending a message.", []choice{{"service", "service_diagnose"}, {"result", "diagnosis_get"}, {"telegram", "telegram_bot_test"}}},
		{"preview", "Review an intended change without executing it. Use the same operation and target as apply. For non-service operations supply request_id and use the returned plan within five minutes.", previews},
		{"apply", "Execute one authorized change. Keep request_id and arguments stable on retry. Service changes require version except creation. All other changes require a matching preview, plan_token and confirm=true. Verify the resulting state.", writes},
		{"operation_get", catalog["operation_get"].description, []choice{{"", "operation_get"}}},
	}
}()

type binding struct {
	summary  ToolSummary
	input    schema
	variants map[string]operationSpec
	choices  []choice
}

func (g group) bind(c Client) binding {
	summary := ToolSummary{Name: g.name, Description: g.description, Operations: []OperationSummary{}}
	variants := make(map[string]operationSpec)
	fields := schema{}
	var names []string
	for _, ch := range g.choices {
		spec := catalog[ch.key]
		if spec.previewOf == "service_create" && len(c.ServiceIDs) > 0 {
			continue
		}
		if !c.permitsTool(spec.name, spec.action) {
			continue
		}
		permission := spec.action
		if spec.name == "ops_preview" || spec.previewOf == "service_delete" {
			permission = catalog[spec.previewOf].action
			if !c.permitsTool(spec.previewOf, permission) {
				continue
			}
		}
		variants[ch.selector] = spec
		if !slices.Contains(summary.Actions, permission) {
			summary.Actions = append(summary.Actions, permission)
		}
		summary.Write = summary.Write || spec.write
		summary.Network = summary.Network || spec.network
		if ch.selector == "" {
			return binding{summary, spec.input, variants, g.choices}
		}
		names = append(names, ch.selector)
		summary.Operations = append(summary.Operations, OperationSummary{ch.selector, permission, spec.description, spec.write, spec.network})
		for k, v := range spec.input["properties"].(schema) {
			// Keep the broad schema for discovery, then validate the precise branch
			// on dispatch. A service migration accepts a strict subset of config.
			if _, seen := fields[k]; !seen || k == "config" && ch.selector != "service_migrate" {
				fields[k] = v
			}
		}
	}
	fields["operation"] = schema{"type": "string", "enum": names}
	required := []string{"operation"}
	if g.name == "apply" {
		required = append(required, "request_id")
	}
	return binding{summary, object(fields, required...), variants, g.choices}
}

func toolCatalogSummary() []ToolSummary {
	full := Client{Grant: Grant{ResourceScope: ResourceScopeAll, Actions: actions}}
	out := make([]ToolSummary, 0, len(groups))
	for _, g := range groups {
		out = append(out, g.bind(full).summary)
	}
	slices.SortFunc(out, func(a, b ToolSummary) int { return strings.Compare(a.Name, b.Name) })
	return out
}

func (b binding) tool() *mcp.Tool {
	info := b.summary
	desc := info.Description
	if len(info.Operations) > 0 {
		// Use a flat schema for clients that do not implement a top-level union.
		// State the required and optional parameters for each available selector.
		var signatures []string
		selectors := map[string][]string{}
		for _, op := range info.Operations {
			spec := b.variants[op.Name]
			required, _ := spec.input["required"].([]string)
			var optional []string
			for key := range spec.input["properties"].(schema) {
				if !slices.Contains(required, key) {
					optional = append(optional, key)
				}
			}
			slices.Sort(optional)
			args := strings.Join(required, ", ")
			if len(optional) > 0 {
				args += " [" + strings.Join(optional, ", ") + "]"
			}
			signature := "(" + strings.TrimSpace(args) + ")"
			if selectors[signature] == nil {
				signatures = append(signatures, signature)
			}
			selectors[signature] = append(selectors[signature], op.Name)
		}
		var usage []string
		for _, sig := range signatures {
			usage = append(usage, strings.Join(selectors[sig], " | ")+sig)
		}
		desc += " Choose one operation. Pass its fields at top level. Brackets mean optional. " + strings.Join(usage, "; ") + "."
		if _, ok := b.variants["service_create"]; ok {
			desc += " Create config needs entry_agent_id, kind and backends. For web supply frontend_url and {url} targets. For port supply protocol, listen_port and {host,port} targets."
		}
		if _, ok := b.variants["service_update"]; ok {
			desc += " Update only changed config fields. Exclude kind, entry_agent_id and cutover_mode. Backends replace the entire list."
		}
		if _, ok := b.variants["service_migrate"]; ok {
			desc += " Migration config must contain only entry_agent_id and cutover_mode (parallel or replace)."
		}
		if _, ok := b.variants["service_delete"]; ok {
			desc += " Service deletion permanently removes history. Preview with the current version and request_id, then reuse both with plan_token and confirm=true within five minutes."
		}
		_, createCert := b.variants["certificate_create"]
		_, updateCert := b.variants["certificate_update"]
		if createCert || updateCert {
			desc += " For single-node ACME HTTPS use a plain DNS hostname and local_http01 (public port 80 on agent_id) or master_cf_dns (configured DNS credentials). Updates only change issuer_mode on the assigned node."
		}
		if _, ok := b.variants["certificate_renew"]; ok {
			desc += " For multi-node local_http01 renewal select one assigned agent_id. Omit it for master_cf_dns."
		}
	}
	return &mcp.Tool{Name: info.Name, Description: desc, InputSchema: b.input, Annotations: &mcp.ToolAnnotations{
		ReadOnlyHint: !info.Network && !info.Write, DestructiveHint: &info.Write, OpenWorldHint: &info.Network, IdempotentHint: info.Write,
	}}
}

func (b binding) handler(s *Server, who identity) mcp.ToolHandler {
	return func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		raw := req.Params.Arguments
		if spec, ok := b.variants[""]; ok {
			return s.invoke(ctx, who, spec, raw), nil
		}
		var args map[string]json.RawMessage
		var operation string
		if json.Unmarshal(raw, &args) != nil || json.Unmarshal(args["operation"], &operation) != nil ||
			!slices.ContainsFunc(b.choices, func(ch choice) bool { return ch.selector == operation }) {
			// Only the public group name reaches the audit log on malformed input.
			return s.invoke(ctx, who, operationSpec{name: b.summary.Name}, nil), nil
		}
		spec, ok := b.variants[operation]
		if !ok {
			return s.invoke(ctx, who, operationSpec{}, nil), nil
		}
		delete(args, "operation")
		params, _ := json.Marshal(args)
		return s.invoke(ctx, who, spec, params), nil
	}
}
