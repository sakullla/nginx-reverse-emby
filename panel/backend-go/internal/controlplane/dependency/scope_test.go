//go:build !integration

package dependency

import (
	"errors"
	"reflect"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func TestMutationPlanScopesExternalRelayCopiesPerRule(t *testing.T) {
	local := storage.RelayListener{ID: 2, AgentID: "relay", Enabled: true}
	remote := storage.RelayListener{ID: 3, AgentID: "other", Enabled: true}
	unchanged := storage.Snapshot{
		Rules:          []storage.HTTPRule{{ID: 1, RelayLayers: [][]int{{2, 3}}}},
		L4Rules:        []storage.L4Rule{{ID: 1, RelayLayers: [][]int{{3}}}},
		RelayListeners: []storage.RelayListener{local, remote},
	}
	for _, action := range []Action{ActionApply, ActionDelete} {
		t.Run(string(action), func(t *testing.T) {
			entry := unchanged
			entry.Revision = 1
			entry.Rules = append(entry.Rules, storage.HTTPRule{ID: 2, RelayLayers: [][]int{{2}}})
			target := int64(1)
			if action == ActionDelete {
				target++
			}
			revisions := []SnapshotRevision{
				{AgentID: "entry", Revision: target, Snapshot: entry},
				{AgentID: "relay", Revision: target, Snapshot: storage.Snapshot{Revision: 1, RelayListeners: []storage.RelayListener{local}}},
			}
			plan, err := BuildMutationPlan("op", action, revisions, map[string]storage.Snapshot{"entry": unchanged})
			if err != nil {
				t.Fatal(err)
			}
			if len(plan.Nodes) != 2 || len(plan.Edges) != 2 {
				t.Fatalf("unexpected plan: %+v", plan)
			}
			assertEdge(t, plan, "entry", "relay", EdgeKindRelayLayer)
			rebuilt, err := RebuildCommittedPlan(plan, revisions)
			if err != nil || !reflect.DeepEqual(plan, rebuilt) {
				t.Fatalf("rebuild = %+v, err = %v, want %+v", rebuilt, err, plan)
			}
			if _, err := RebuildCommittedPlan(plan, revisions[:1]); !errors.Is(err, ErrInvalidPlan) {
				t.Fatalf("incomplete committed snapshots: got %v, want invalid plan", err)
			}
			if _, err := BuildPlan("op", action, revisions); !errors.Is(err, ErrMissingDependency) {
				t.Fatalf("unverified snapshots: got %v, want missing dependency", err)
			}
		})
	}
}

func TestMutationPlanRejectsUnverifiedExternalPaths(t *testing.T) {
	snapshot := func() storage.Snapshot {
		return storage.Snapshot{
			Revision:       1,
			Rules:          []storage.HTTPRule{{ID: 1, RelayLayers: [][]int{{3}}, EgressProfileID: intPointer(7)}},
			RelayListeners: []storage.RelayListener{{ID: 3, Enabled: true, AgentID: "other"}},
		}
	}
	for _, tc := range []struct {
		name   string
		change func(*storage.Snapshot)
	}{
		{"added or removed rule", func(s *storage.Snapshot) { s.Rules = nil }},
		{"different rule", func(s *storage.Snapshot) { s.Rules[0].ID++ }},
		{"different path", func(s *storage.Snapshot) { s.Rules[0].RelayLayers = [][]int{{3, 4}} }},
		{"different egress", func(s *storage.Snapshot) { s.Rules[0].EgressProfileID = intPointer(8) }},
		{"different consumer", func(s *storage.Snapshot) { s.Rules[0].AgentID = "another" }},
		{"L4 rule with same ID", func(s *storage.Snapshot) {
			s.Rules = nil
			s.L4Rules = []storage.L4Rule{{ID: 1, RelayLayers: [][]int{{3}}, EgressProfileID: intPointer(7)}}
		}},
		{"missing copy", func(s *storage.Snapshot) { s.RelayListeners = nil }},
		{"disabled copy", func(s *storage.Snapshot) { s.RelayListeners[0].Enabled = false }},
		{"different owner", func(s *storage.Snapshot) { s.RelayListeners[0].AgentID = "another" }},
		{"changed listener", func(s *storage.Snapshot) { s.RelayListeners[0].PublicPort = 9443 }},
		{"duplicate copy", func(s *storage.Snapshot) { s.RelayListeners = append(s.RelayListeners, s.RelayListeners[0]) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			other := snapshot()
			tc.change(&other)
			for _, action := range []Action{ActionApply, ActionDelete} {
				target := int64(1)
				if action == ActionDelete {
					target++
				}
				revisions := []SnapshotRevision{{AgentID: "entry", Revision: target, Snapshot: snapshot()}}
				_, err := BuildMutationPlan("op", action, revisions, map[string]storage.Snapshot{"entry": other})
				if !errors.Is(err, ErrMissingDependency) {
					t.Fatalf("%s: got %v, want missing dependency", action, err)
				}
			}
		})
	}
}

func TestExternalRelayRequiresOneEnabledCopyOnTheConsumer(t *testing.T) {
	remote := storage.RelayListener{ID: 3, AgentID: "other", Enabled: true}
	disabled := remote
	disabled.Enabled = false
	for _, tc := range []struct {
		name   string
		copies []storage.RelayListener
	}{
		{"only on another consumer", nil},
		{"disabled", []storage.RelayListener{disabled}},
		{"ambiguous", []storage.RelayListener{remote, remote}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			entry := storage.Snapshot{
				Revision: 1, Rules: []storage.HTTPRule{{ID: 1, RelayLayers: [][]int{{3}}}},
				RelayListeners: tc.copies,
			}
			revisions := []SnapshotRevision{
				{AgentID: "a", Revision: 1, Snapshot: entry},
				{AgentID: "b", Revision: 1, Snapshot: storage.Snapshot{Revision: 1, RelayListeners: []storage.RelayListener{remote}}},
			}
			if _, err := BuildMutationPlan("op", ActionApply, revisions, map[string]storage.Snapshot{"a": entry}); !errors.Is(err, ErrMissingDependency) {
				t.Fatalf("mutation: got %v, want missing dependency", err)
			}
			plan, err := NewPlan("op", ActionApply, []Node{{AgentID: "a", Revision: 1}, {AgentID: "b", Revision: 1}}, nil)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := RebuildCommittedPlan(plan, revisions); !errors.Is(err, ErrMissingDependency) {
				t.Fatalf("rebuild: got %v, want missing dependency", err)
			}
		})
	}
}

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
