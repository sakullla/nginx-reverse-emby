//go:build !integration

package dependency

import (
	"reflect"
	"testing"
)

func TestPlanEvaluationUsesForwardApplyReverseDeleteAndDegradedTerminal(t *testing.T) {
	nodes := []Node{
		{AgentID: "edge-a", Revision: 1},
		{AgentID: "edge-b", Revision: 1},
		{AgentID: "edge-c", Revision: 1},
		{AgentID: "edge-d", Revision: 1},
		{AgentID: "edge-independent", Revision: 1},
	}
	edges := []Edge{
		{FromAgentID: "edge-a", ToAgentID: "edge-b", Kind: EdgeKindRelayLayer},
		{FromAgentID: "edge-a", ToAgentID: "edge-c", Kind: EdgeKindRelayLayer},
		{FromAgentID: "edge-b", ToAgentID: "edge-d", Kind: EdgeKindRelayLayer},
		{FromAgentID: "edge-c", ToAgentID: "edge-d", Kind: EdgeKindRelayLayer},
	}
	apply, err := NewPlan("operation-apply", ActionApply, nodes, edges)
	if err != nil {
		t.Fatalf("NewPlan(apply) error = %v", err)
	}
	states := waitingStates(nodes)
	evaluation := apply.Evaluate(states)
	assertFrontier(t, evaluation, "edge-d", "edge-independent")

	states["edge-d"] = StateSucceeded
	states["edge-independent"] = StateSucceeded
	evaluation = apply.Evaluate(states)
	assertFrontier(t, evaluation, "edge-b", "edge-c")

	states["edge-b"] = StateSucceeded
	states["edge-c"] = StateSucceeded
	evaluation = apply.Evaluate(states)
	assertFrontier(t, evaluation, "edge-a")

	deletePlan, err := NewPlan("operation-delete", ActionDelete, nodes, edges)
	if err != nil {
		t.Fatalf("NewPlan(delete) error = %v", err)
	}
	deleteStates := waitingStates(nodes)
	deleteEvaluation := deletePlan.Evaluate(deleteStates)
	assertFrontier(t, deleteEvaluation, "edge-a", "edge-independent")
	deleteStates["edge-a"] = StateSucceeded
	deleteStates["edge-independent"] = StateSucceeded
	deleteEvaluation = deletePlan.Evaluate(deleteStates)
	assertFrontier(t, deleteEvaluation, "edge-b", "edge-c")

	states = waitingStates(nodes)
	states["edge-d"] = StateSucceeded
	states["edge-b"] = StateSucceeded
	states["edge-c"] = StateFailed
	states["edge-independent"] = StateSucceeded
	evaluation = apply.Evaluate(states)
	if evaluation.Status != StatusDegraded {
		t.Fatalf("degraded status = %q, want %q", evaluation.Status, StatusDegraded)
	}
	if len(evaluation.Frontier) != 0 {
		t.Fatalf("degraded frontier = %+v, want empty", evaluation.Frontier)
	}
	result, ok := evaluation.Result("edge-a")
	if !ok || !reflect.DeepEqual(result.BlockedBy, []string{"edge-c"}) {
		t.Fatalf("edge-a result = %+v, found %v", result, ok)
	}
	if states["edge-b"] != StateSucceeded || states["edge-d"] != StateSucceeded {
		t.Fatal("evaluation mutated successful node facts")
	}

	states = waitingStates(nodes)
	states["edge-d"] = StateFailed
	states["edge-independent"] = StateSucceeded
	evaluation = apply.Evaluate(states)
	if evaluation.Status != StatusDegraded || len(evaluation.Frontier) != 0 {
		t.Fatalf("transitive failure evaluation = %+v, want terminal degraded", evaluation)
	}
	for agentID, wantBlockedBy := range map[string][]string{
		"edge-b": {"edge-d"},
		"edge-c": {"edge-d"},
		"edge-a": {"edge-b", "edge-c"},
	} {
		result, ok := evaluation.Result(agentID)
		if !ok || !reflect.DeepEqual(result.BlockedBy, wantBlockedBy) {
			t.Fatalf("%s transitive result = %+v, found %v; want blocked_by %v", agentID, result, ok, wantBlockedBy)
		}
	}

	states = waitingStates(nodes)
	states["edge-c"] = StateFailed
	states["edge-d"] = StateFailed
	states["edge-independent"] = StateSucceeded
	evaluation = apply.Evaluate(states)
	result, ok = evaluation.Result("edge-a")
	if !ok || !reflect.DeepEqual(result.BlockedBy, []string{"edge-b", "edge-c"}) {
		t.Fatalf("mixed direct/transitive result = %+v, found %v; want edge-b and edge-c", result, ok)
	}
}

func assertEdge(t *testing.T, plan Plan, from, to string, kind EdgeKind) {
	t.Helper()
	for _, edge := range plan.Edges {
		if edge.FromAgentID == from && edge.ToAgentID == to && edge.Kind == kind {
			return
		}
	}
	t.Fatalf("edge %s -> %s (%s) not found in %+v", from, to, kind, plan.Edges)
}

func assertFrontier(t *testing.T, evaluation Evaluation, want ...string) {
	t.Helper()
	got := make([]string, len(evaluation.Frontier))
	for i, node := range evaluation.Frontier {
		got[i] = node.AgentID
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("frontier = %v, want %v", got, want)
	}
}

func waitingStates(nodes []Node) map[string]State {
	states := make(map[string]State, len(nodes))
	for _, node := range nodes {
		states[node.AgentID] = StateWaiting
	}
	return states
}

func intPointer(value int) *int { return &value }
