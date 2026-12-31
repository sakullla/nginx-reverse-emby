package http

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	m "github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/mcpserver"
)

func previewOps(t *testing.T, c *mcp.ClientSession, name, request string, target map[string]any) map[string]any {
	t.Helper()
	args := maps.Clone(target)
	args["request_id"] = request
	args["operation"] = name
	result := callMCP(t, c, "preview", args, "")
	if result.Status != "valid" || result.Data["plan_token"] == nil || result.Data["impact"] == nil {
		t.Fatalf("incomplete preview %s", name)
	}
	raw, _ := json.Marshal(result)
	for _, s := range []string{"SECRET_", "-1009988776655", "bot_token", "material_hash", "api_base_url", "webhook_base_url"} {
		if strings.Contains(string(raw), s) {
			t.Fatalf("unsafe preview %s", s)
		}
	}
	args["plan_token"] = result.Data["plan_token"]
	args["confirm"] = true
	return args
}

// Use the existing real store, secret vault and loopback Telegram API fixture.
func testNotificationOperations(t *testing.T, h serviceRouterHarness, c *mcp.ClientSession, clientID, channelID, botID string, rejectNext func()) {
	t.Helper()
	limited, _ := connectMCP(t, h, m.Grant{Name: "mute-only", ResourceScope: m.ResourceScopeAll, Actions: []string{m.Read, m.Preview, m.AlertMute}})
	catalog := listMCPOperations(t, limited)
	slices.Sort(catalog["apply"])
	if !slices.Equal(catalog["apply"], []string{"alert_mute_clear", "alert_mute_set"}) || slices.Contains(catalog["preview"], "telegram_bot_sync") {
		t.Fatalf("unexpected actions for mute-only client: %v", catalog)
	}
	callMCP(t, limited, "apply", map[string]any{"operation": "telegram_bot_sync", "bot_id": botID, "request_id": "forbidden"}, "permission_denied")
	callMCP(t, limited, "preview", map[string]any{"operation": "telegram_bot_sync", "bot_id": botID, "request_id": "forbidden"}, "permission_denied")
	set := previewOps(t, c, "alert_mute_set", "start", map[string]any{"duration_seconds": 120})
	callMCP(t, limited, "apply", set, "conflict")
	if got := callMCP(t, c, "notifications", map[string]any{"operation": "mute"}, ""); got.Data["muted"] != false {
		t.Fatal("preview or cross-client attempt muted alerts")
	}
	missing := maps.Clone(set)
	delete(missing, "confirm")
	callMCP(t, c, "apply", missing, "invalid_arguments")
	if got := callMCP(t, c, "apply", set, ""); got.Status != "muted" {
		t.Fatalf("mute state %s", got.Status)
	}
	if got := callMCP(t, c, "apply", set, ""); !got.Replayed {
		t.Fatal("duplicate changed mute")
	}
	if got := callMCP(t, c, "operation_get", map[string]any{"request_id": "start"}, ""); got.Status != "muted" {
		t.Fatalf("mute receipt: %s", got.Status)
	}
	clear := previewOps(t, c, "alert_mute_clear", "stop", map[string]any{})
	if got := callMCP(t, c, "apply", clear, ""); got.Data["muted"] != false {
		t.Fatal("mute did not clear")
	}
	args := previewOps(t, c, "telegram_bot_sync", "sync", map[string]any{"bot_id": botID})
	if got := callMCP(t, c, "apply", args, ""); got.Status != "synced" {
		t.Fatal("sync failed")
	}
	send := previewOps(t, c, "alert_channel_test", "test", map[string]any{"channel_id": channelID})
	if got := callMCP(t, c, "apply", send, ""); got.Status != "sent" {
		t.Fatalf("send returned %s", got.Status)
	}
	if got := callMCP(t, c, "apply", send, ""); !got.Replayed {
		t.Fatal("duplicate notification")
	}
	rejectNext()
	failed := previewOps(t, c, "alert_channel_test", "reject", map[string]any{"channel_id": channelID})
	callMCP(t, c, "apply", failed, "delivery_failed")
	if result := callMCP(t, c, "apply", failed, "delivery_failed"); !result.Replayed {
		t.Fatal("failed send was executed again")
	}
	callMCP(t, c, "operation_get", map[string]any{"request_id": "reject"}, "delivery_failed")
	channels := callMCP(t, c, "notifications", map[string]any{"operation": "channels", "channel_type": "telegram"}, "")
	last := channels.Data["items"].([]any)[0].(map[string]any)
	if last["delivery_id"] == nil || last["delivery_health"] != "degraded" {
		t.Fatal("missing retry target")
	}
	retry := previewOps(t, c, "alert_delivery_retry", "retry", map[string]any{"delivery_id": last["delivery_id"]})
	if got := callMCP(t, c, "apply", retry, ""); got.Status != "sent" {
		t.Fatal("retry did not send")
	}
	const mistakenID = "123456789:abcDefghi1234567890_AaBbCc"
	callMCP(t, c, "preview", map[string]any{"operation": "telegram_bot_sync", "bot_id": mistakenID, "request_id": "wrong-id"}, "permission_denied")
	status, audit := h.do("GET", "/panel-api/mcp/audit?client_id="+clientID, nil, nil)
	data, _ := json.Marshal(audit)
	if status != 200 || !strings.Contains(string(data), "alert_delivery_retry") || strings.Contains(string(data), send["plan_token"].(string)) || strings.Contains(string(data), mistakenID) {
		t.Fatal("missing audit or unsafe plan disclosure")
	}
	revoke := previewOps(t, c, "alert_mute_set", "cancelled", map[string]any{"duration_seconds": 60})
	if status, _ := h.do("PATCH", "/api/mcp/clients/"+clientID, m.Grant{Name: "restricted", ResourceScope: m.ResourceScopeAll, Actions: []string{m.Read, m.Preview}}, nil); status != 200 {
		t.Fatalf("restrict: %d", status)
	}
	callMCP(t, c, "apply", revoke, "permission_denied")
	callMCP(t, c, "operation_get", map[string]any{"request_id": "start"}, "permission_denied")
}
