package http

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	m "github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/mcpserver"
)

func readMCPCatalog() map[string][]string {
	return map[string][]string{
		"ops_overview":   nil,
		"operation_get":  nil,
		"services":       {"list", "get", "history"},
		"infrastructure": {"nodes", "node", "certificates", "certificate"},
		"notifications":  {"alerts", "channels", "mute", "bots"},
	}
}

func fullMCPCatalog() map[string][]string {
	tools := readMCPCatalog()
	tools["services"] = append(tools["services"], "logs")
	tools["diagnose"] = []string{"service", "result", "telegram"}
	tools["apply"] = []string{
		"service_create", "service_update", "service_enable", "service_disable", "service_retry",
		"service_migrate", "cutover_complete", "cutover_cancel", "service_restore", "service_delete",
		"node_retry", "certificate_create", "certificate_update", "certificate_renew", "alert_channel_test", "alert_delivery_retry",
		"alert_mute_set", "alert_mute_clear", "telegram_bot_sync",
	}
	tools["preview"] = tools["apply"]
	return tools
}

func listMCPOperations(t *testing.T, c *mcp.ClientSession) map[string][]string {
	t.Helper()
	resp, err := c.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	operations := map[string][]string{}
	for _, tool := range resp.Tools {
		if _, exists := operations[tool.Name]; exists {
			t.Fatalf("duplicate tool %s", tool.Name)
		}
		var schema struct {
			Properties map[string]struct{ Enum []string }
			Required   []string
		}
		raw, err := json.Marshal(tool.InputSchema)
		if err != nil || json.Unmarshal(raw, &schema) != nil {
			t.Fatalf("invalid schema for %s", tool.Name)
		}
		op, exists := schema.Properties["operation"]
		if exists != slices.Contains(schema.Required, "operation") || (exists && len(op.Enum) == 0) {
			t.Fatalf("invalid operation selector for %s", tool.Name)
		}
		operations[tool.Name] = op.Enum
	}
	return operations
}

func assertMCPCatalog(t *testing.T, got, want map[string][]string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("unexpected tools: got %v, want %v", got, want)
	}
	for tool, expected := range want {
		actual, ok := got[tool]
		slices.Sort(actual)
		slices.Sort(expected)
		if !ok || !slices.Equal(actual, expected) {
			t.Errorf("tool %s operations: got %v, want %v", tool, actual, expected)
		}
	}
}

func TestMCPDeleteRequiresScopedConfirmationAndRetainsReceipt(t *testing.T) {
	h := newServiceRouterHarness(t)
	if status, _ := h.do("PUT", "/api/mcp/settings", map[string]bool{"enabled": true}, nil); status != 200 {
		t.Fatal(status)
	}
	status, body := h.do("POST", "/panel-api/services", webServiceBody("remove", "edge-v", "http://delete.example.com"), nil)
	if status != 202 {
		t.Fatal(status, body)
	}
	row := body["service"].(map[string]any)
	id := int(row["id"].(float64))
	grant := m.Grant{Name: "limited", ResourceScope: m.ResourceScopeSelected, ServiceIDs: []int{id}, Actions: []string{m.Read, m.Preview, m.Disable}}
	limited, _ := connectMCP(t, h, grant)
	args := map[string]any{"operation": "service_delete", "service_id": id, "request_id": "remove", "version": row["version"]}
	for _, tool := range []string{"preview", "apply"} {
		if slices.Contains(listMCPOperations(t, limited)[tool], "service_delete") {
			t.Fatal("deletion exposed to disable-only grant")
		}
		callMCP(t, limited, tool, args, "permission_denied")
	}
	grant.Name, grant.Actions = "remover", []string{m.Read, m.Preview, m.Delete}
	c, _ := connectMCP(t, h, grant)
	args["service_id"] = id + 1
	callMCP(t, c, "preview", args, "permission_denied")
	args["service_id"], args["version"] = id, "stale"
	callMCP(t, c, "preview", args, "conflict")
	args["version"] = row["version"]
	plan := callMCP(t, c, "preview", args, "")
	if plan.Data["recoverable"] != false || plan.Data["connection_impact"] != true || plan.Data["before"] == nil || plan.Data["after"] != nil || plan.Data["expires_at"] == nil {
		t.Fatal(plan)
	}
	callMCP(t, c, "apply", args, "invalid_arguments")
	args["plan_token"] = plan.Data["plan_token"]
	callMCP(t, c, "apply", args, "invalid_arguments")
	args["confirm"] = false
	callMCP(t, c, "apply", args, "invalid_arguments")
	args["confirm"], args["request_id"] = true, "different"
	callMCP(t, c, "apply", args, "conflict")
	if current, found, err := h.store.GetService(t.Context(), id); err != nil || !found || current.State.Deletion != nil {
		t.Fatal("unconfirmed deletion")
	}
	args["request_id"] = "remove"
	result := callMCP(t, c, "apply", args, "")
	if result.OperationID == "" || result.Data["status"] != "deleting" {
		t.Fatal(result)
	}
	if current, found, err := h.store.GetService(t.Context(), id); err != nil || !found || current.State.Deletion == nil {
		t.Fatal("deletion not pending")
	}
	// Simulate final cleanup after the remote node has applied the removal.
	if err := h.store.DeleteService(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	replay := callMCP(t, c, "apply", args, "")
	if !replay.Replayed || replay.ReceiptID != result.ReceiptID || replay.Data != nil {
		t.Fatal(replay)
	}
	progress := callMCP(t, c, "operation_get", map[string]any{"request_id": "remove"}, "")
	if progress.OperationID != result.OperationID {
		t.Fatal(progress)
	}
	args["plan_token"] = "changed"
	callMCP(t, c, "apply", args, "conflict")
	callMCP(t, limited, "operation_get", map[string]any{"request_id": "remove"}, "permission_denied")
}

func TestMCPRejectsLegacyEntrypointsAndPrivateArguments(t *testing.T) {
	h := newServiceRouterHarness(t)
	if status, _ := h.do("PUT", "/api/mcp/settings", map[string]bool{"enabled": true}, nil); status != 200 {
		t.Fatal(status)
	}
	c, id := connectMCP(t, h, m.Grant{Name: "catalog", ResourceScope: m.ResourceScopeAll, Actions: []string{m.Read, m.Preview, m.AlertMute, m.Create, m.Diagnose}})
	const marker = "PRIVATE_ARGUMENT_MARKER"
	for _, args := range []map[string]any{{}, {"operation": 7}, {"operation": marker}, {"operation": "node"}} {
		callMCP(t, c, "services", args, "invalid_arguments")
	}
	callMCP(t, c, "services", map[string]any{"operation": "logs"}, "permission_denied")
	callMCP(t, c, "preview", map[string]any{"operation": "service_create", "config": map[string]any{"name": "incomplete"}}, "invalid_arguments")
	callMCP(t, c, "preview", map[string]any{"operation": "service_update", "service_id": 1, "config": map[string]any{"entry_agent_id": "new"}}, "permission_denied")
	for _, name := range []string{"services_list", "node_get", "alerts_list", "telegram_bot_test", "service_preview", "service_create", "ops_preview", "alert_mute_set", marker} {
		callMCP(t, c, name, map[string]any{}, "permission_denied")
	}
	for _, args := range []map[string]any{
		{"operation": marker},
		{"operation": "list", "config": map[string]any{"name": marker}},
	} {
		result, err := c.CallTool(t.Context(), &mcp.CallToolParams{Name: "services", Arguments: args})
		if err != nil || !result.IsError {
			t.Fatalf("invalid selector or unexpected argument accepted: %v", err)
		}
		raw, err := json.Marshal(result)
		if err != nil || strings.Contains(string(raw), marker) {
			t.Fatal("failure exposed private input")
		}
	}
	status, audit := h.do("GET", "/panel-api/mcp/audit?client_id="+id, nil, nil)
	raw, err := json.Marshal(audit)
	if status != 200 || err != nil || strings.Contains(string(raw), marker) || !strings.Contains(string(raw), `"decision":"denied"`) {
		t.Fatal("missing denial audit or private input disclosed")
	}
}
