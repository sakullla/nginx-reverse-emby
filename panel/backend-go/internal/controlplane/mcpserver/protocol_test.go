//go:build !fast

package mcpserver

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Exercise the wire formats explicitly. The SDK client can fall back during
// negotiation, so a successful SDK Connect alone cannot establish the version.
func TestMCPProtocolVersions(t *testing.T) {
	s := testServer(t, ":memory:", new(testBackend))
	admin(t, s, "PUT", "settings", `{"enabled":true}`, 200)
	issued := issue(t, s, Read)
	const latest = "2026-07-28"
	type reply struct {
		Result struct {
			ProtocolVersion   string
			ResultType        string
			CacheScope        string
			SupportedVersions []string
			Tools             []struct{ Name string }
			StructuredContent Result
		}
		Error *struct{ Code int }
	}
	request := func(method, version string, params map[string]any, want int) reply {
		t.Helper()
		if version >= latest {
			params["_meta"] = map[string]any{
				mcp.MetaKeyProtocolVersion:    version,
				mcp.MetaKeyClientInfo:         map[string]string{"name": "wire-test", "version": "1"},
				mcp.MetaKeyClientCapabilities: map[string]any{},
			}
		}
		message := map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params}
		if method == "notifications/initialized" {
			delete(message, "id")
		}
		body, _ := json.Marshal(message)
		req := httptest.NewRequest(http.MethodPost, "https://panel.example.com/mcp", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("Authorization", "Bearer "+issued.Token)
		if method != "initialize" {
			req.Header.Set("Mcp-Protocol-Version", version)
		}
		if version >= latest {
			req.Header.Set("Mcp-Method", method)
			if name, ok := params["name"].(string); ok {
				req.Header.Set("Mcp-Name", name)
			}
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s: HTTP %d, want %d", version, method, w.Code, want)
		}
		var parsed reply
		if want != 202 && json.Unmarshal(w.Body.Bytes(), &parsed) != nil {
			t.Fatalf("%s %s: invalid JSON", version, method)
		}
		return parsed
	}
	discover := request("server/discover", latest, map[string]any{}, 200)
	if discover.Result.ResultType != "complete" || !slices.Equal(discover.Result.SupportedVersions, mcp.SupportedProtocolVersions()) {
		t.Fatalf("incorrect discovery: %v", discover.Result.SupportedVersions)
	}
	for _, v := range discover.Result.SupportedVersions {
		t.Run(v, func(t *testing.T) {
			if v < latest {
				init := request("initialize", v, map[string]any{"protocolVersion": v, "capabilities": map[string]any{}, "clientInfo": map[string]string{"name": "legacy", "version": "1"}}, 200)
				if init.Result.ProtocolVersion != v {
					t.Fatalf("negotiated %q", init.Result.ProtocolVersion)
				}
				request("notifications/initialized", v, map[string]any{}, 202)
			}
			list := request("tools/list", v, map[string]any{}, 200)
			if v == latest && list.Result.CacheScope != "private" {
				t.Fatal("tool discovery must be private")
			}
			if len(list.Result.Tools) == 0 {
				t.Fatal("no tools")
			}
			for _, tool := range list.Result.Tools {
				if !slices.Contains([]string{"services", "infrastructure", "notifications", "operation_get", "ops_overview"}, tool.Name) {
					t.Fatalf("exposed %s", tool.Name)
				}
			}
			got := request("tools/call", v, map[string]any{"name": "services", "arguments": map[string]any{"operation": "get", "service_id": 7}}, 200)
			if got.Result.StructuredContent.Status != "healthy" || v == latest && got.Result.ResultType != "complete" {
				t.Fatal("missing structured result")
			}
		})
	}
	bad := request("server/discover", "2099-01-01", map[string]any{}, 400)
	if bad.Error == nil || bad.Error.Code != -32022 {
		t.Fatal("unknown version must report unsupported protocol")
	}
}
