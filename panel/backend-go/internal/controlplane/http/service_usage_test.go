package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

// Exercise the real read snapshot and HTTP permissions without a database.
type usageStore struct {
	*storage.GormStore
	rows  []storage.Service
	reads int
	err   error
}

func (s *usageStore) ReadModelFingerprint(context.Context) (string, error) { return "test", s.err }

func (s *usageStore) ListServices(context.Context) ([]storage.Service, error) {
	s.reads++
	return s.rows, nil
}

func (*usageStore) ListRelayListeners(context.Context, string) ([]storage.RelayListenerRow, error) {
	return []storage.RelayListenerRow{{ID: 10, AgentID: "gateway"}, {ID: 20, AgentID: "gateway"}}, nil
}

func (*usageStore) ListEgressProfiles(context.Context) ([]storage.EgressProfileRow, error) {
	return nil, nil
}

type usageAgents struct{ stubAgentServiceForOptions }

func (s usageAgents) Get(_ context.Context, id string) (service.AgentSummary, error) {
	for _, row := range s.agents {
		if row.ID == id {
			return row, nil
		}
	}
	return service.AgentSummary{}, service.ErrAgentNotFound
}

type usageRelays struct{ RelayListenerService }

func (usageRelays) List(context.Context, string) ([]service.RelayListener, error) {
	owner := 2
	return []service.RelayListener{{ID: 10, AgentID: "gateway", ManagedByServiceID: &owner}, {ID: 20, AgentID: "gateway"}}, nil
}

func (r usageRelays) ListFiltered(ctx context.Context, q service.ListQuery) ([]service.RelayListener, error) {
	return r.List(ctx, "")
}

type usageProfiles struct{ EgressProfileService }

func (usageProfiles) List(context.Context) ([]service.EgressProfile, error) {
	return []service.EgressProfile{{ID: 11}, {ID: 12}}, nil
}

func (usageProfiles) Get(context.Context, int) (service.EgressProfile, error) {
	return service.EgressProfile{ID: 11}, nil
}

type usageCerts struct{ CertificateService }

func (usageCerts) List(context.Context, string) ([]service.ManagedCertificate, error) {
	return []service.ManagedCertificate{
		{ID: 8, Domain: "public.example", TargetAgentIDs: []string{"edge"}, UsedByServices: []service.ServiceReference{
			{ID: 1, Name: "visible", Kind: "web", EntryAgentID: "edge"},
			{ID: 2, Name: "secret", Kind: "web", EntryAgentID: "edge"},
		}},
		{ID: 9, Domain: "secret.example", TargetAgentIDs: []string{"edge", "remote"}},
	}, nil
}

type usageBindings struct{ authz.Store }

func (usageBindings) ListResourceBindingsForKinds(context.Context, []string) ([]storage.ResourceBindingRow, error) {
	return []storage.ResourceBindingRow{
		{ResourceKind: "agent", ResourceID: "edge", ResourceGroupID: "visible"},
		{ResourceKind: "agent", ResourceID: "gateway", ResourceGroupID: "visible"},
		{ResourceKind: "agent", ResourceID: "legacy", ResourceGroupID: "visible"},
		{ResourceKind: "agent", ResourceID: "remote", ResourceGroupID: "hidden"},
		{ResourceKind: "http_rule", ResourceID: "edge:2", ResourceGroupID: "hidden"},
		{ResourceKind: "relay_listener", ResourceID: "gateway:10", ResourceGroupID: "visible"},
		{ResourceKind: "relay_listener", ResourceID: "gateway:20", ResourceGroupID: "visible"},
		{ResourceKind: "relay_listener", ResourceID: "gateway:30", ResourceGroupID: "visible"},
		{ResourceKind: "egress_profile", ResourceID: "11", ResourceGroupID: "visible"},
		{ResourceKind: "egress_profile", ResourceID: "12", ResourceGroupID: "visible"},
		{ResourceKind: "certificate", ResourceID: "8", ResourceGroupID: "visible"},
		{ResourceKind: "certificate", ResourceID: "9", ResourceGroupID: "visible"},
		{ResourceKind: "certificate", ResourceID: "11", ResourceGroupID: "visible"},
	}, nil
}

func (b usageBindings) GetResourceBinding(ctx context.Context, kind, id string) (storage.ResourceBindingRow, error) {
	rows, _ := b.ListResourceBindingsForKinds(ctx, nil)
	for _, row := range rows {
		if row.ResourceKind == kind && row.ResourceID == id {
			return row, nil
		}
	}
	return storage.ResourceBindingRow{}, errors.New("missing test binding")
}

func usageDependencies() (Dependencies, *usageStore) {
	caps := []string{storage.ServiceSnapshotCapability}
	agents := usageAgents{stubAgentServiceForOptions{agents: []service.AgentSummary{
		{ID: "edge", Name: "same", Capabilities: caps, Status: "online", CurrentRevision: 1, LastApplyRevision: 2, LastApplyStatus: "failed", ServicesCount: service.AgentServicesCount{Web: 99}},
		{ID: "gateway", Name: "same", Capabilities: caps, Status: "offline", CurrentRevision: 2, LastApplyRevision: 2, LastApplyStatus: "success"},
		{ID: "legacy", Name: "third", Status: "online"},
		{ID: "remote", Name: "secret", Status: "offline"},
	}}}
	profile := 11
	visible := storage.Service{ID: 1, Enabled: true, Name: "visible", Revision: 2, Kind: "web", EntryAgentID: "edge", ServiceAgentID: "gateway",
		Routing: storage.ServiceRouting{PathMode: storage.ServicePathCustom, RelayLayers: [][]int{{10}, {10}}}, EgressProfileID: &profile, Tags: []string{"red"}}
	shadow := visible
	shadow.ID, shadow.Name, shadow.Tags = 2, "secret", []string{"private"}
	remote := shadow
	remote.ID, remote.EntryAgentID = 3, "remote"
	store := &usageStore{rows: []storage.Service{
		visible, shadow, remote,
		{ID: 4, Enabled: true, Name: "degraded", Revision: 2, Kind: "port", EntryAgentID: "gateway", State: storage.ServiceState{LastError: "error"}, Tags: []string{"blue"}},
		{ID: 5, Enabled: true, Name: "blocked", Revision: 2, Kind: "web", EntryAgentID: "legacy"},
		{ID: 6, Enabled: true, Name: "pending", Revision: 3, Kind: "web", EntryAgentID: "edge", State: storage.ServiceState{Cutover: &storage.ServiceCutover{LastError: "error"}}},
	}}
	center := service.NewServiceService(config.Config{}, service.ServiceServiceDeps{
		Agents: agents, Store: store, Invalidation: service.NewInvalidationBus(), SnapshotTTL: time.Hour,
	})
	return Dependencies{AgentService: agents, ServiceService: center, RelayListenerService: usageRelays{}, EgressProfileService: usageProfiles{},
		CertificateService: usageCerts{}, AccessManager: authz.NewManager(usageBindings{}, authz.Options{})}, store
}

func scopedUsageGet(t *testing.T, path string, handler http.HandlerFunc, result any) string {
	t.Helper()
	ctx := context.WithValue(t.Context(), actorContextKey{}, authz.Actor{ID: "caller", VisibleResourceGroups: []string{"visible"}})
	req := httptest.NewRequest(http.MethodGet, "/panel-api/"+path, nil).WithContext(ctx)
	req.SetPathValue("agentID", "gateway")
	req.SetPathValue("id", "11")
	rec := httptest.NewRecorder()
	handler(rec, req)
	body := rec.Body.String()
	if rec.Code != http.StatusOK || strings.Contains(body, "secret") || strings.Contains(body, "private") || strings.Contains(body, "remote") || strings.Contains(body, `"web":99`) {
		t.Fatalf("%s status %d or unfiltered response: %s", path, rec.Code, body)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), result); err != nil {
		t.Fatal(err)
	}
	return body
}

func TestScopedDashboardGroupsAndServiceDrilldown(t *testing.T) {
	d, store := usageDependencies()
	var dashboard struct {
		Services attentionServiceSummary
		Offline  attentionAgentGroup
	}
	scopedUsageGet(t, "dashboard/attention", d.handleDashboardAttention, &dashboard)
	s := dashboard.Services
	if s.Total != 4 || s.ByStatus["failed"] != 1 || s.ByStatus["degraded"] != 1 || len(s.Impaired) != 2 ||
		len(s.Blocked) != 1 || len(s.Attention) != 4 || len(dashboard.Offline.AffectedServices) != 2 {
		t.Fatalf("dashboard does not match visible services: %+v", dashboard)
	}
	for query, count := range map[string]int{
		"status=impaired&facets=tags&sort=-id&page_size=1&page=2": 2, "status=attention": 4, "status=blocked": 1,
		"via_agent_id=gateway": 2, "agent_id=gateway": 1, "relay_listener_id=10": 1, "egress_profile_id=11": 1,
	} {
		var page struct {
			Services []service.ServiceView
			Total    int
			Counts   map[string]int
			Facets   map[string]map[string]int
		}
		scopedUsageGet(t, "services?"+query, d.handleServices, &page)
		if page.Total != count || page.Counts["all"] != count {
			t.Errorf("%s total %d counts %v", query, page.Total, page.Counts)
		}
		if strings.HasPrefix(query, "status=impaired") && (len(page.Services) != 1 || page.Services[0].ID != 1 || page.Counts["impaired"] != 2 ||
			page.Facets["tags"]["blue"] != 1 || page.Facets["tags"]["red"] != 1 ||
			page.Services[0].Nodes[0].CurrentRevision != 1 || page.Services[0].Nodes[0].AppliedRevision != 2) {
			t.Fatalf("bad impaired page %+v", page)
		}
	}
	if store.reads != 1 {
		t.Errorf("dashboard and drilldowns read %d inventories", store.reads)
	}
}

func TestScopedRelatedServicesCountAndUnavailableUsage(t *testing.T) {
	d, store := usageDependencies()
	type row struct {
		Count   *int                        `json:"related_services_count"`
		Entries *service.AgentServicesCount `json:"services_count"`
		Managed bool                        `json:"managed_by_service"`
		Owner   *int                        `json:"managed_by_service_id"`
	}
	var result struct {
		Agents    []row
		Agent     row
		Listeners []row
		Profiles  []row
		Profile   row
	}
	expect := func(r row, want int) {
		t.Helper()
		if r.Count == nil || *r.Count != want {
			t.Fatalf("count %+v want %d", r, want)
		}
	}
	scopedUsageGet(t, "agents?sort=-services_count", d.handleAgents, &result)
	expect(result.Agents[0], 2)
	if result.Agents[0].Entries.Web != 2 || result.Agents[1].Entries.Port != 1 {
		t.Fatalf("entry counts %v", result.Agents)
	}
	scopedUsageGet(t, "agents/gateway", d.handleAgent, &result)
	expect(result.Agent, 2)
	for path, handler := range map[string]http.HandlerFunc{"relay-listeners": d.handleRelayListenersList, "agents/gateway/relay-listeners": d.handleRelayListeners} {
		scopedUsageGet(t, path, handler, &result)
		expect(result.Listeners[0], 1)
		expect(result.Listeners[1], 0)
		if !result.Listeners[0].Managed || result.Listeners[0].Owner != nil {
			t.Fatal("hidden owner exposed or managed listener reported editable")
		}
	}
	scopedUsageGet(t, "egress-profiles", d.handleEgressProfiles, &result)
	expect(result.Profiles[0], 1)
	expect(result.Profiles[1], 0)
	scopedUsageGet(t, "egress-profiles/11", d.handleEgressProfile, &result)
	expect(result.Profile, 1)
	if store.reads != 1 {
		t.Fatalf("expected one snapshot, got %d", store.reads)
	}
	store.err = errors.New("service read failed")
	for path, handler := range map[string]http.HandlerFunc{"agents": d.handleAgents, "relay-listeners": d.handleRelayListenersList, "egress-profiles": d.handleEgressProfiles} {
		body := scopedUsageGet(t, path, handler, &result)
		if strings.Contains(body, "services_count") || strings.Contains(body, "managed_by_service_id") {
			t.Errorf("%s showed an unverified count or owner", path)
		}
	}
}
