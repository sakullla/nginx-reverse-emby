package service

import (
	"errors"
	"fmt"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func TestServiceUsageIndexesMatchAuthorizedLists(t *testing.T) {
	h := newSnapshotHarness(t, false)
	for id, agent := range map[int]string{1: "edge-a", 2: "home", 3: "edge-b"} {
		h.store.listeners = append(h.store.listeners, storage.RelayListenerRow{ID: id, AgentID: agent})
	}
	oldProfile, newProfile := 7, 8
	row := storage.Service{ID: 1, Kind: storage.ServiceKindWeb, Name: "same", EntryAgentID: "edge-a", ServiceAgentID: "home", Enabled: true,
		EgressProfileID: &newProfile, Routing: storage.ServiceRouting{PathMode: storage.ServicePathCustom, RelayLayers: [][]int{{1, 2}, {2}}}}
	row.State.Cutover = &storage.ServiceCutover{Mode: storage.ServiceCutoverParallel, Previous: &storage.ServiceCutoverEntry{
		Config: storage.Service{EntryAgentID: "local", ServiceAgentID: "home", EgressProfileID: &oldProfile,
			Routing: storage.ServiceRouting{PathMode: storage.ServicePathCustom, RelayLayers: [][]int{{3}, {2}}}},
	}}
	h.store.services[1] = row
	row.ID = 2
	h.store.services[2] = row // Same name and routing, different binding.
	checked := 0
	visible := func(view ServiceView) (bool, error) {
		checked++
		return view.ID == 1, nil
	}
	usage, err := h.svc.ServiceUsage(t.Context(), visible)
	if err != nil {
		t.Fatal(err)
	}
	for _, agent := range []string{"edge-a", "home", "edge-b", "local"} {
		count, err := usage.AgentCount(agent)
		if count != 1 || err != nil {
			t.Fatalf("agent %s count %d err %v", agent, count, err)
		}
		refs, err := usage.AgentReferences(agent)
		if err != nil || len(refs) != 1 || refs[0].ID != 1 {
			t.Fatalf("agent %s refs %v err %v", agent, refs, err)
		}
		entries, err := usage.AgentEntries(agent)
		if err != nil || (entries.Web == 1) != (agent == "edge-a" || agent == "local") {
			t.Fatalf("agent %s entries %v err %v", agent, entries, err)
		}
	}
	for _, id := range []int{1, 2, 3} {
		if count, err := usage.RelayCount(id); count != 1 || err != nil {
			t.Fatalf("listener %d count %d err %v", id, count, err)
		}
	}
	for _, id := range []int{oldProfile, newProfile} {
		if count, err := usage.EgressCount(id); count != 1 || err != nil {
			t.Fatalf("profile %d count %d err %v", id, count, err)
		}
	}
	if checked != 2 {
		t.Fatalf("looked up %d services for two distinct IDs", checked)
	}
	for _, query := range []ServiceListQuery{
		{ViaAgentID: "edge-b"}, {ViaAgentID: "local", AgentID: "edge-a"},
		{EgressProfileID: oldProfile}, {RelayListenerID: 3}, {EgressProfileID: newProfile, RelayListenerID: 2},
	} {
		query.Visible = visible
		if page := h.page(query); page.Total != 1 || page.Items[0].ID != 1 {
			t.Fatalf("query %+v did not match the scoped dependency count: %d", query, page.Total)
		}
	}
	admin, err := h.svc.ServiceUsage(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if count, _ := admin.AgentCount("edge-b"); count != 2 {
		t.Fatalf("scoped lookup modified the shared snapshot: %d", count)
	}
	bindingErr := errors.New("binding unavailable")
	broken, err := h.svc.ServiceUsage(t.Context(), func(ServiceView) (bool, error) { return false, bindingErr })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := broken.RelayCount(2); !errors.Is(err, bindingErr) {
		t.Fatalf("incomplete usage was reported as zero: %v", err)
	}
}

func TestServiceUsagePageDoesNotScanOtherServices(t *testing.T) {
	h := newSnapshotHarness(t, false)
	for id := 1; id <= 5000; id++ {
		agent := fmt.Sprintf("agent-%d", id)
		h.agents.agents[agent] = AgentSummary{ID: agent, Name: "same"}
		h.store.listeners = append(h.store.listeners, storage.RelayListenerRow{ID: id, AgentID: agent})
		if id <= 1000 {
			h.store.services[id] = storage.Service{ID: id, Enabled: true, Kind: storage.ServiceKindPort, EntryAgentID: agent,
				Routing: storage.ServiceRouting{PathMode: storage.ServicePathCustom, RelayLayers: [][]int{{id}}}}
		}
	}
	checked := 0
	usage, err := h.svc.ServiceUsage(t.Context(), func(v ServiceView) (bool, error) {
		checked++
		return v.ID%2 == 0, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for id := 1; id <= 25; id++ {
		count, err := usage.AgentCount(fmt.Sprintf("agent-%d", id))
		relay, relayErr := usage.RelayCount(id)
		if err != nil || relayErr != nil || count != 1-id%2 || count != relay {
			t.Fatalf("id %d: agent=%d relay=%d errors %v/%v", id, count, relay, err, relayErr)
		}
	}
	if checked != 25 || h.agents.calls.Load() != 1 || h.svc.snapshotBuilds.Load() != 1 {
		t.Fatalf("25 rows checked %d services in %d agent lists and %d snapshot builds", checked, h.agents.calls.Load(), h.svc.snapshotBuilds.Load())
	}
}
