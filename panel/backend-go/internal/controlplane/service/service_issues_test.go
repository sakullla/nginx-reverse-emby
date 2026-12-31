package service

import "testing"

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
