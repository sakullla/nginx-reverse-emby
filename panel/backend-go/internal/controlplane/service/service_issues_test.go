package service

import "testing"

func TestServiceIssuesDeduplicateApplyAndCutover(t *testing.T) {
	view := ServiceView{
		Nodes: []ServiceNodeState{{AgentID: "edge", State: ServiceNodePending, Online: true, RequiredRevision: 4, AppliedRevision: 3}},
		Checks: []ServiceCheck{
			{Kind: ServiceCheckApply, AgentID: "edge", Target: "revision 4", Status: ServiceCheckPending},
			{Kind: ServiceCheckCutover, AgentID: "edge", Status: ServiceCheckPending},
			{Kind: ServiceCheckCertificate, AgentID: "edge", Status: ServiceCheckFailed},
			{Kind: ServiceCheckClient, Status: ServiceCheckPending},
			{Kind: ServiceCheckProbe, Status: ServiceCheckFailed, Stale: true},
		},
	}
	for range 2 {
		got := BuildServiceIssues(view)
		if len(got) != 2 || got[0].State != "pending" || *got[0].NodeIndex != 0 || *got[0].CheckIndex != 0 || got[1].Kind != "certificate" {
			t.Fatalf("unexpected issue groups %#v", got)
		}
	}
	view.Nodes[0].State, view.Nodes[0].AppliedRevision = ServiceNodeApplied, 4
	view.Checks[0].Status, view.Checks[1].Status = ServiceCheckOK, ServiceCheckOK
	if got := BuildServiceIssues(view); len(got) != 1 || got[0].Kind != "certificate" {
		t.Fatalf("remaining issues after sync %#v", got)
	}
}

func TestServiceIssuesLatestPerTargetOnActivePath(t *testing.T) {
	view := ServiceView{Checks: []ServiceCheck{
		{Kind: "probe", AgentID: "home", Target: "a", Status: "failed", CheckedAt: "2026-01-01T00:00:00Z"},
		{Kind: "probe", AgentID: "home", Target: "b", Status: "failed"},
		{Kind: "probe", AgentID: "edge", Target: "a", Status: "failed"},
	}}
	view.Path.Mode, view.EntryAgentID, view.ServiceAgentID = "relay", "edge", "home"
	if got := BuildServiceIssues(view); len(got) != 2 || *got[1].CheckIndex != 1 {
		t.Fatalf("targets %#v", got)
	}
	view.Checks = append(view.Checks, ServiceCheck{Kind: "probe", AgentID: "home", Target: "a", Status: "ok", CheckedAt: "2026-01-02T00:00:00Z"}, view.Checks[0])
	if got := BuildServiceIssues(view); len(got) != 1 || *got[0].CheckIndex != 1 {
		t.Fatalf("recovery %#v", got)
	}
}
