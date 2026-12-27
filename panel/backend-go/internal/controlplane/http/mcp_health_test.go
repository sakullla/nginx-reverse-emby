package http

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"

	m "github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/mcpserver"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

type mcpLogSession struct {
	*recordingTaskSession
}

func (s *mcpLogSession) SendTask(env service.TaskEnvelope) error {
	if env.Type != service.TaskTypeQueryAccessLogs {
		return s.recordingTaskSession.SendTask(env)
	}
	// Even a buggy agent may return other services, out-of-range records,
	// or credential-bearing fields. Only the selected evidence is public.
	entries := []any{
		map[string]any{"timestamp": "2026-01-01T01:02:03Z", "service_id": 1, "status": 502, "url": "https://invalid.example/?token=SECRET_QUERY"},
		map[string]any{"timestamp": "2026-01-01T01:02:04Z", "service_id": 2, "status": 401},
		map[string]any{"timestamp": "2025-12-31T01:02:03Z", "service_id": 1, "status": 404},
	}
	go func() {
		_ = s.tasks.ApplyUpdate(context.Background(), service.TaskUpdateInput{
			AgentID: s.agentID, TaskID: env.ID, State: "completed", Result: map[string]any{"entries": entries},
		})
	}()
	return nil
}

func TestMCPServiceLogsProjection(t *testing.T) {
	h := newServiceRouterHarness(t)
	svc := storage.Service{ID: 1, Revision: 1, Kind: storage.ServiceKindWeb, Name: "edge", EntryAgentID: "edge-v", Enabled: true}
	svc.Entry.FrontendURL = "http://edge.example.com"
	svc.Backends = []storage.ServiceBackend{{URL: "http://127.0.0.1:8096"}}
	if err := h.store.SaveServices(t.Context(), []storage.Service{svc}); err != nil {
		t.Fatal(err)
	}
	session := &mcpLogSession{&recordingTaskSession{tasks: h.tasks, agentID: "edge-v"}}
	if err := h.tasks.RegisterSession(service.TaskSessionRegistration{AgentID: "edge-v", SessionID: "logs", Session: session}); err != nil {
		t.Fatal(err)
	}
	if status, _ := h.do("PUT", "/api/mcp/settings", map[string]bool{"enabled": true}, nil); status != 200 {
		t.Fatal(status)
	}
	c, _ := connectMCP(t, h, m.Grant{Name: "logs", ServiceIDs: []int{1}, Actions: []string{m.Read, m.Logs}})
	args := map[string]any{"operation": "logs", "service_id": 1, "from": "2025-12-31T01:00:00Z", "to": "2026-01-01T02:00:00Z"}
	callMCP(t, c, "services", args, "invalid_arguments")
	args["from"] = "2026-01-01T01:00:00Z"
	res := callMCP(t, c, "services", args, "")
	raw, _ := json.Marshal(res)
	if res.Status != "ok" || res.Data["total"] != float64(1) || strings.Contains(string(raw), "SECRET_QUERY") {
		t.Fatal("incorrect or unsafe log sample")
	}
	row := res.Data["items"].([]any)[0].(map[string]any)
	if len(row) != 2 || row["http_status_code"] != float64(502) || row["timestamp"] != "2026-01-01T01:02:03Z" {
		t.Fatal("expected only the matching timestamp and status code")
	}
}

// Exercise the real response size limit, not just the pre-sanitization map.
func TestMCPHealthLargeServiceAndDefaultList(t *testing.T) {
	h := newServiceRouterHarness(t)
	ctx := t.Context()
	now := time.Now().UTC()
	var services []storage.Service
	var ids []int
	var observations []storage.HealthObservation
	for id := 1; id <= 20; id++ {
		n := 16
		if id == 1 {
			n = 256
		}
		s := storage.Service{ID: id, Revision: 1, Kind: storage.ServiceKindWeb, Name: "service" + strconv.Itoa(id), EntryAgentID: "edge-v", Enabled: true}
		s.Entry.FrontendURL = "http://" + s.Name + ".example.com"
		s.Options.HealthCheck = &storage.HealthCheck{IntervalSeconds: 2, TimeoutSeconds: 1, Failures: 1, Recoveries: 1}
		for i := 0; i < n; i++ {
			s.Backends = append(s.Backends, storage.ServiceBackend{URL: "http://127.0.0.1:" + strconv.Itoa(8000+i)})
			for j := 0; j < storage.ServiceHealthHistoryLimit; j++ {
				at := now.Add(-time.Duration(j) * 2 * time.Second)
				observations = append(observations, storage.HealthObservation{ServiceID: id, Revision: 1, Backend: i, Protocol: "http", State: "healthy", CheckedAt: at, LastSuccess: at, ChangedAt: at, StatusCode: 200})
			}
		}
		services = append(services, s)
		ids = append(ids, id)
	}
	if err := h.store.SaveServices(ctx, services); err != nil {
		t.Fatal(err)
	}
	if _, changed, err := h.store.RecordServiceHealth(ctx, "edge-v", observations, now); err != nil || !changed {
		t.Fatalf("save observations: changed=%t err=%v", changed, err)
	}
	if status, _ := h.do("PUT", "/api/mcp/settings", map[string]bool{"enabled": true}, nil); status != 200 {
		t.Fatal(status)
	}
	client, _ := connectMCP(t, h, m.Grant{Name: "reader", ServiceIDs: ids})
	list := callMCP(t, client, "services", map[string]any{"operation": "list"}, "")
	items, _ := list.Data["items"].([]any)
	if len(items) != 20 {
		t.Fatalf("got %d services, want 20", len(items))
	}
	for _, item := range items {
		row := item.(map[string]any)
		health := row["health"].(map[string]any)
		if health["state"] == nil || health["targets"] != nil || row["version"] == nil {
			t.Fatal("incomplete or unbounded summary")
		}
	}
	for page := 1; page <= 6; page++ {
		result := callMCP(t, client, "services", map[string]any{"operation": "get", "service_id": 1, "page": page, "page_size": 50}, "")
		if result.Data["backend_count"] != float64(256) || result.Data["nodes"] == nil || result.Version == "" {
			t.Fatal("lost service details")
		}
		targets := result.Data["health"].(map[string]any)["targets"].([]any)
		if len(targets) != min(50, 256-50*(page-1)) || len(result.Data["backends"].([]any)) != len(targets) {
			t.Fatal("incorrect target page")
		}
		for i, target := range targets {
			row := target.(map[string]any)
			if row["backend"] != float64(50*(page-1)+i) || len(row["timeline"].([]any)) != storage.ServiceHealthHistoryLimit {
				t.Fatal("lost or shifted observation")
			}
		}
	}
}
