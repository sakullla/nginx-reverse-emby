package service

import (
	"context"
	"strings"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func (h *scHarness) moveEntry(id int, agentID, mode string) ServiceMutationResult {
	h.t.Helper()
	input := serviceInputFromService(h.stored(id))
	input.EntryAgentID = agentID
	input.CutoverMode = mode
	result, err := h.svc.Update(context.Background(), id, input)
	if err != nil {
		h.t.Fatalf("move entry: %v", err)
	}
	return result
}

func TestServiceCenterReplaceCutoverKeepsOldEntryUntilNewIsLive(t *testing.T) {
	h := newServiceCenterHarness(t)
	created := h.create(webInput("edge-a", "", "http://media.example.com", "http://10.0.0.8:8096"))
	h.applyAll()
	id := created.Service.ID
	oldRevision := h.stored(id).Revision

	moved := h.moveEntry(id, "edge-b", "")
	if moved.Plan.Cutover == nil || moved.Plan.Cutover.Mode != storage.ServiceCutoverReplace {
		t.Fatalf("cutover plan = %#v", moved.Plan.Cutover)
	}
	if targets := sortedTargets(h.committer.last()); strings.Join(targets, ",") != "edge-b" {
		t.Fatalf("cutover start targets = %v, want only the new node", targets)
	}
	if agents := h.runtimeAgents(id); strings.Join(agents, ",") != "edge-a,edge-b" {
		t.Fatalf("runtime entries during cutover = %v", agents)
	}
	stored := h.stored(id)
	if stored.State.Cutover.Previous.Revision != oldRevision || stored.State.Cutover.Previous.Config.EntryAgentID != "edge-a" {
		t.Fatalf("previous entry = %#v", stored.State.Cutover.Previous)
	}
	if moved.Service.Status != ServiceStatusPending || moved.Service.Cutover == nil || !moved.Service.Cutover.OldEntryServing {
		t.Fatalf("moving view = %s %#v", moved.Service.Status, moved.Service.Cutover)
	}

	// New entry fails: the old entry stays and the view says so.
	h.fail("edge-b", "bind: permission denied")
	failed := h.get(id)
	if failed.Status != ServiceStatusDegraded || !strings.Contains(failed.StatusReason, "cutover incomplete") {
		t.Fatalf("failed cutover = %s (%s)", failed.Status, failed.StatusReason)
	}
	if agents := h.runtimeAgents(id); strings.Join(agents, ",") != "edge-a,edge-b" {
		t.Fatalf("old entry removed after a failure: %v", agents)
	}
	if !h.compiledEnabled(id)["edge-a"] {
		t.Fatal("old entry was disabled while its replacement was unavailable")
	}
	if !strings.Contains(h.stored(id).State.Cutover.LastError, "permission denied") {
		t.Fatalf("cutover error not kept: %#v", h.stored(id).State.Cutover)
	}

	// Retry republishes; once applied the old entry is retired automatically.
	if _, err := h.svc.Retry(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	commits := len(h.committer.commits)
	h.apply("edge-b")
	retiring := h.get(id)
	if len(h.committer.commits) != commits+1 || h.committer.last().Kind != "service.cutover.retire" {
		t.Fatalf("no automatic retirement commit: %d commits, last %q", len(h.committer.commits)-commits, h.committer.last().Kind)
	}
	if targets := sortedTargets(h.committer.last()); strings.Join(targets, ",") != "edge-a" {
		t.Fatalf("retire targets = %v", targets)
	}
	if agents := h.runtimeAgents(id); strings.Join(agents, ",") != "edge-b" {
		t.Fatalf("old entry still compiled after retirement: %v", agents)
	}
	if retiring.Status != ServiceStatusPending || retiring.Cutover == nil || retiring.Cutover.Phase != storage.ServiceCutoverPhaseRetiring {
		t.Fatalf("retiring view = %s %#v", retiring.Status, retiring.Cutover)
	}
	h.apply("edge-a")
	done := h.get(id)
	if done.Status != ServiceStatusActive || done.Cutover != nil || h.stored(id).State.Cutover != nil {
		t.Fatalf("finished cutover = %s %#v", done.Status, done.Cutover)
	}
}

func (h *scHarness) compiledEnabled(id int) map[string]bool {
	h.t.Helper()
	rows, err := storage.CompileServiceRows(h.stored(id))
	if err != nil {
		h.t.Fatal(err)
	}
	enabled := map[string]bool{}
	for _, row := range rows.HTTPRules {
		enabled[row.AgentID] = row.Enabled
	}
	for _, row := range rows.L4Rules {
		enabled[row.AgentID] = row.Enabled
	}
	return enabled
}
