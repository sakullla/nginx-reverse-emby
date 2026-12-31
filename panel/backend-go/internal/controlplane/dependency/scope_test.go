//go:build !integration

package dependency

import (
	"errors"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func TestExternalRelaysPreserveLayerBoundariesAndEgress(t *testing.T) {
	entry := storage.Snapshot{
		Revision: 1,
		L4Rules: []storage.L4Rule{
			{ID: 1, RelayLayers: [][]int{{3}, {2}}},
			{ID: 2, RelayLayers: [][]int{{2}, {3}}, EgressProfileID: intPointer(7)},
		},
		RelayListeners: []storage.RelayListener{
			{ID: 2, AgentID: "relay", Enabled: true}, {ID: 3, AgentID: "other", Enabled: true},
		},
	}
	relay := storage.Snapshot{Revision: 1, RelayListeners: []storage.RelayListener{entry.RelayListeners[0]}}
	build := func() (Plan, error) {
		return BuildMutationPlan("op", ActionApply, []SnapshotRevision{
			{AgentID: "entry", Revision: 1, Snapshot: entry},
			{AgentID: "relay", Revision: 1, Snapshot: relay},
		}, map[string]storage.Snapshot{"entry": entry})
	}
	plan, err := build()
	if err != nil || len(plan.Edges) != 1 || plan.Edges[0].Resource != "l4_rule:entry:2:layer:0" {
		t.Fatalf("external hop was bridged or egress moved: %+v, err = %v", plan, err)
	}
	entry.L4Rules[0].EgressProfileID = intPointer(7)
	if _, err := build(); !errors.Is(err, ErrMissingDependency) {
		t.Fatalf("missing egress on participating final hop: %v", err)
	}
	relay.EgressProfiles = []storage.EgressProfile{{ID: 7, Enabled: true}}
	plan, err = build()
	if err != nil {
		t.Fatal(err)
	}
	assertEdge(t, plan, "entry", "relay", EdgeKindEgressExecutor)
	entry.RelayListeners = append(entry.RelayListeners, storage.RelayListener{ID: 1, AgentID: "entry", Enabled: true})
	relay.Rules = []storage.HTTPRule{{ID: 3, RelayLayers: [][]int{{1}}}}
	if _, err := build(); !errors.Is(err, ErrCycle) {
		t.Fatalf("external hop masked a cycle: %v", err)
	}
	relay.Rules = nil
	relay.RelayListeners[0].Enabled = false
	if _, err := build(); !errors.Is(err, ErrMissingDependency) {
		t.Fatalf("copy substituted for disabled owner listener: %v", err)
	}
	relay.RelayListeners = nil
	if _, err := build(); !errors.Is(err, ErrMissingDependency) {
		t.Fatalf("copy substituted for missing owner listener: %v", err)
	}
}
