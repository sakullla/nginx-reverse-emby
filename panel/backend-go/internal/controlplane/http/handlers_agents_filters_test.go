package http

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
)

func TestAgentOfflineDurationAndIndependentFilters(t *testing.T) {
	agents := []service.AgentSummary{}
	for _, id := range []string{"old", "new", "future", "unknown", "online", "current", "other-tag"} {
		a := service.AgentSummary{ID: id, Name: "same", Tags: []string{"blue"}, Mode: "pull", Status: "offline",
			LastSeenAt: time.Now().Add(-25 * time.Hour).Format(time.RFC3339), ConfigBlocked: "needs_upgrade",
			DesiredRevision: 4, LastApplyRevision: 4, CurrentRevision: 3, LastApplyStatus: "error"}
		switch id {
		case "new":
			a.LastSeenAt = time.Now().Add(-time.Hour).Format(time.RFC3339)
		case "future":
			a.LastSeenAt = time.Now().Add(time.Hour).Format(time.RFC3339)
		case "unknown":
			a.LastSeenAt = "invalid"
		case "online":
			a.Status = "online"
		case "current":
			a.ConfigBlocked = ""
		case "other-tag":
			a.Tags = []string{"green"}
		}
		agents = append(agents, a)
	}
	d := Dependencies{AgentService: stubAgentServiceForOptions{agents: agents}}
	for _, opt := range []bool{false, true} {
		path, handler := "/panel-api/agents?", d.handleAgents
		if opt {
			path, handler = "/panel-api/agents/options?ids_only=1&", d.handleAgentOptions
		}
		rec := httptest.NewRecorder()
		handler(rec, httptest.NewRequest("GET", path+"q=same&mode=pull&status=offline&tag=blue&offline_for=86400&upgrade=1&sync=failed&facets=tags", nil))
		var got struct {
			Total  int
			Agents []service.AgentSummary
			IDs    []string
			Counts map[string]int
			Facets map[string]map[string]int
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK || got.Total != 1 {
			t.Errorf("options=%t status %d total %d err %v", opt, rec.Code, got.Total, err)
		} else if opt {
			if len(got.IDs) != 1 || got.IDs[0] != "old" {
				t.Errorf("ids_only returned %v", got.IDs)
			}
		} else if len(got.Agents) != 1 || got.Agents[0].ID != "old" || got.Counts["offline"] != 1 ||
			got.Counts["upgrade"] != 1 || got.Facets["tags"]["green"] != 1 || got.Facets["tags"]["blue"] != 1 {
			t.Errorf("unexpected result %s", rec.Body.String())
		}
		for _, invalid := range []string{"offline_for=-1", "offline_for=1h", "offline_for=99.9", "offline_for=9223372037", "sync=invalid", "upgrade=maybe"} {
			rec := httptest.NewRecorder()
			handler(rec, httptest.NewRequest("GET", path+invalid, nil))
			if rec.Code != http.StatusBadRequest {
				t.Errorf("%s returned %d", path+invalid, rec.Code)
			}
		}
	}
}
