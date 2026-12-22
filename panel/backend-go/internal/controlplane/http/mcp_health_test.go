package http

import (
	"strconv"
	"testing"
	"time"

	m "github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/mcpserver"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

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
	list := callMCP(t, client, "services_list", map[string]any{}, "")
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
		result := callMCP(t, client, "service_get", map[string]any{"service_id": 1, "page": page, "page_size": 50}, "")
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
