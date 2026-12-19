package http

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func agentIDsOf(body map[string]any, key string) []string {
	ids := []string{}
	items, _ := body[key].([]any)
	for _, item := range items {
		if record, ok := item.(map[string]any); ok {
			ids = append(ids, record["id"].(string))
		}
	}
	return ids
}

// GET /agents keeps the full-list contract without list parameters and
// serves the paged contract with them; /agents/options serves picker rows.
// Restricted actors only see (and count) the agents they may access.
func TestAgentsListAndOptionsContract(t *testing.T) {
	h := newServiceRouterHarness(t)
	ctx := context.Background()
	// A stale node (offline) tagged for filtering, plus more hidden ones.
	if err := h.store.SaveAgent(ctx, storage.AgentRow{
		ID: "edge-old", Name: "Old edge", AgentToken: "edge-old-token", TagsJSON: `["hk"]`,
		LastSeenAt: time.Now().Add(-24 * time.Hour).UTC().Format(time.RFC3339),
	}); err != nil {
		t.Fatal(err)
	}
	if err := h.store.SaveAgent(ctx, storage.AgentRow{
		ID: "edge-hk", Name: "HK edge", AgentToken: "edge-hk-token", TagsJSON: `["hk"]`, AgentURL: "https://hk.example.com",
		LastSeenAt: time.Now().UTC().Format(time.RFC3339),
	}); err != nil {
		t.Fatal(err)
	}
	// The local agent plus four remote nodes.
	const allAgents = 5

	t.Run("no list params returns the full list as before", func(t *testing.T) {
		code, body := h.do(http.MethodGet, "/panel-api/agents", nil, nil)
		if code != http.StatusOK || len(agentIDsOf(body, "agents")) != allAgents {
			t.Fatalf("full list = %d %v", code, body)
		}
		for _, key := range []string{"total", "page", "page_size", "counts"} {
			if _, present := body[key]; present {
				t.Fatalf("full list carries %s: %v", key, body)
			}
		}
	})

	t.Run("paged mode filters, sorts, pages and counts", func(t *testing.T) {
		for _, tc := range []struct {
			query string
			ids   string
			total float64
		}{
			{"page=1&page_size=2&sort=id", "edge-hk,edge-old", allAgents},
			{"page=2&page_size=2&sort=id", "edge-r,edge-v", allAgents},
			{"page=9&page_size=2&sort=id", "", allAgents},
			{"q=hk.example", "edge-hk", 1},
			{"tag=hk&sort=-name", "edge-old,edge-hk", 2},
			{"status=offline", "edge-old", 1},
			{"tag=hk&status=online", "edge-hk", 1},
			{"q=nothing", "", 0},
			{"sort=name&order=desc&tag=hk", "edge-old,edge-hk", 2},
		} {
			code, body := h.do(http.MethodGet, "/panel-api/agents?"+tc.query, nil, nil)
			if code != http.StatusOK || strings.Join(agentIDsOf(body, "agents"), ",") != tc.ids || body["total"] != tc.total {
				t.Fatalf("%s = %d ids %v total %v", tc.query, code, agentIDsOf(body, "agents"), body["total"])
			}
		}
		code, body := h.do(http.MethodGet, "/panel-api/agents?tag=hk&status=offline", nil, nil)
		counts, _ := body["counts"].(map[string]any)
		if code != http.StatusOK || counts["all"] != float64(2) || counts["online"] != float64(1) || counts["offline"] != float64(1) {
			t.Fatalf("counts follow every filter except status: %d %v", code, counts)
		}
		if code, _ := h.do(http.MethodGet, "/panel-api/agents?page=x", nil, nil); code != http.StatusBadRequest {
			t.Fatalf("invalid page = %d", code)
		}
		if _, body := h.do(http.MethodGet, "/panel-api/agents?page_size=1000", nil, nil); body["page_size"] != float64(100) {
			t.Fatalf("page_size not capped: %v", body["page_size"])
		}
	})

	t.Run("options search, resolve ids and select all", func(t *testing.T) {
		code, body := h.do(http.MethodGet, "/panel-api/agents/options?q=edge", nil, nil)
		ids := agentIDsOf(body, "items")
		// Options are sorted by name by default (edge-r, edge-v, HK edge, Old edge).
		if code != http.StatusOK || strings.Join(ids, ",") != "edge-r,edge-v,edge-hk,edge-old" {
			t.Fatalf("options = %d %v", code, body)
		}
		if body["total"] != float64(4) || len(ids) != 4 {
			t.Fatalf("options total = %v ids %v", body["total"], ids)
		}
		items, _ := body["items"].([]any)
		for _, raw := range items {
			item := raw.(map[string]any)
			for _, field := range []string{"id", "name", "status", "online", "mode", "tags", "host", "last_seen"} {
				if _, ok := item[field]; !ok {
					t.Fatalf("option lacks %s: %v", field, item)
				}
			}
			if item["id"] == "edge-hk" && (item["host"] != "hk.example.com" || item["online"] != true) {
				t.Fatalf("hk option = %v", item)
			}
			if item["id"] == "edge-old" && (item["online"] != false || item["status"] != "offline") {
				t.Fatalf("offline option = %v", item)
			}
		}
		_, body = h.do(http.MethodGet, "/panel-api/agents/options?ids=edge-old,missing,edge-hk", nil, nil)
		if got := agentIDsOf(body, "items"); len(got) != 2 {
			t.Fatalf("ids lookup = %v", got)
		}
		_, body = h.do(http.MethodGet, "/panel-api/agents/options?tag=hk&ids_only=1", nil, nil)
		rawIDs, _ := body["ids"].([]any)
		if len(rawIDs) != 2 || body["total"] != float64(2) || body["truncated"] != false || body["items"] != nil {
			t.Fatalf("ids_only = %v", body)
		}
		_, body = h.do(http.MethodGet, "/panel-api/agents/options?page_size=500&page=1", nil, nil)
		if body["page_size"] != float64(200) || body["page"] != float64(1) {
			t.Fatalf("options page size not capped: %v", body)
		}
		_, body = h.do(http.MethodGet, "/panel-api/agents/options?page_size=2&page=2", nil, nil)
		if len(agentIDsOf(body, "items")) != 2 || body["total"] != float64(allAgents) {
			t.Fatalf("options page 2 = %v", body)
		}
		if code, _ := h.do(http.MethodPost, "/panel-api/agents/options", map[string]any{}, nil); code != http.StatusMethodNotAllowed {
			t.Fatalf("POST options = %d", code)
		}
	})

	t.Run("restricted actors see only their agents", func(t *testing.T) {
		for _, path := range []string{"/panel-api/agents", "/panel-api/agents?page=1", "/panel-api/agents/options", "/panel-api/agents/options?ids=edge-r,edge-v"} {
			key := "agents"
			if strings.Contains(path, "options") {
				key = "items"
			}
			code, body := h.do(http.MethodGet, path, nil, h.restricted())
			ids := agentIDsOf(body, key)
			if code != http.StatusOK {
				t.Fatalf("restricted %s = %d %v", path, code, body)
			}
			joined := "," + strings.Join(ids, ",") + ","
			if strings.Contains(joined, ",edge-r,") || !strings.Contains(joined, ",edge-v,") {
				t.Fatalf("restricted %s ids = %v", path, ids)
			}
			if total, ok := body["total"]; ok && total != float64(len(ids)) {
				t.Fatalf("restricted %s total %v counts hidden agents (ids %v)", path, total, ids)
			}
		}
		_, body := h.do(http.MethodGet, "/panel-api/agents/options?ids_only=1&q=edge-", nil, h.restricted())
		rawIDs, _ := body["ids"].([]any)
		for _, id := range rawIDs {
			if id == "edge-r" {
				t.Fatalf("restricted ids_only leaked edge-r: %v", body)
			}
		}
	})
}
