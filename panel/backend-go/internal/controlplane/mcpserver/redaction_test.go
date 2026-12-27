package mcpserver

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestMCPUnverifiedVersionStaysOutOfAudit(t *testing.T) {
	for _, version := range []string{"123456789:abcDefghi1234567890_AaBbCc", "untrusted.3", "other-generation.1"} {
		event := toolEvent(Client{}, Call{Version: version, Tool: "service_update", Action: Update, ServiceID: 1})
		if event.Before != "" {
			t.Fatal("stored a version before verifying it")
		}
		// Databases upgraded from a previous version may contain caller input.
		event.Before, event.After = version, "current-generation.2"
		for _, status := range []string{"accepted", "conflict", "committed", "saved", "pending"} {
			event.Status = status
			raw, err := json.Marshal(event)
			if err != nil || strings.Contains(string(raw), version) {
				t.Fatalf("exposed unverified version in %s audit", status)
			}
		}
	}
}

func TestMCPTelegramCredentialProjection(t *testing.T) {
	const suffix = "abcDefghi1234567890_AaBbCc"
	for _, value := range []string{"123456789:" + suffix, "123456789%3A" + suffix} {
		result := safeResult(Result{
			Summary: "failed /bot" + value + "/getMe",
			Status:  "failed", Version: value, OperationID: value, TaskID: value,
			Data: map[string]any{"items": []any{map[string]any{"name": "bot " + value, "last_error": value}}},
		})
		raw, err := json.Marshal(response(result))
		if err != nil || strings.Contains(string(raw), suffix) || result.Version != "" || result.OperationID != "" || result.TaskID != "" {
			t.Fatal("projected a Telegram credential in MCP output")
		}
	}
}
