package service

import (
	"context"
	"errors"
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

func TestServiceCenterSameNodeEntryChangeIsAtomic(t *testing.T) {
	h := newServiceCenterHarness(t)
	created := h.create(webInput("edge-a", "", "http://old.example.com", "http://10.0.0.8:8096"))
	h.applyAll()
	input := serviceInputFromService(h.stored(created.Service.ID))
	input.Entry.FrontendURL = "http://new.example.com"
	updated, err := h.svc.Update(context.Background(), created.Service.ID, input)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Plan.Cutover == nil || !updated.Plan.Cutover.SameNode || h.stored(created.Service.ID).State.Cutover != nil {
		t.Fatalf("same node change = %#v", updated.Plan.Cutover)
	}
	if targets := sortedTargets(h.committer.last()); strings.Join(targets, ",") != "edge-a" {
		t.Fatalf("targets = %v", targets)
	}
	if agents := h.runtimeAgents(created.Service.ID); strings.Join(agents, ",") != "edge-a" {
		t.Fatalf("runtime entries = %v", agents)
	}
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

func TestServiceCenterParallelCutoverNeedsCompletion(t *testing.T) {
	h := newServiceCenterHarness(t)
	created := h.create(webInput("edge-a", "", "http://media.example.com", "http://10.0.0.8:8096"))
	h.applyAll()
	id := created.Service.ID
	h.moveEntry(id, "edge-b", storage.ServiceCutoverParallel)

	if _, err := h.svc.CompleteCutover(context.Background(), id); !errors.Is(err, ErrConflict) {
		t.Fatalf("complete before the new entry is live = %v", err)
	}
	h.apply("edge-b")
	commits := len(h.committer.commits)
	both := h.get(id)
	if len(h.committer.commits) != commits {
		t.Fatal("parallel cutover retired the old entry without confirmation")
	}
	if both.Status != ServiceStatusActive || both.Cutover == nil || !both.Cutover.AwaitingCompletion || !both.Cutover.OldEntryServing {
		t.Fatalf("parallel view = %s %#v", both.Status, both.Cutover)
	}
	if agents := h.runtimeAgents(id); strings.Join(agents, ",") != "edge-a,edge-b" {
		t.Fatalf("parallel entries = %v", agents)
	}
	completed, err := h.svc.CompleteCutover(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if completed.Operation == nil || h.committer.last().Kind != "service.cutover.complete" {
		t.Fatalf("complete = %#v", completed.Operation)
	}
	if agents := h.runtimeAgents(id); strings.Join(agents, ",") != "edge-b" {
		t.Fatalf("entries after complete = %v", agents)
	}
	h.apply("edge-a")
	if view := h.get(id); view.Cutover != nil || view.Status != ServiceStatusActive {
		t.Fatalf("after retirement = %s %#v", view.Status, view.Cutover)
	}
	if _, err := h.svc.CompleteCutover(context.Background(), id); !errors.Is(err, ErrConflict) {
		t.Fatalf("complete without cutover = %v", err)
	}
}

func TestServiceCenterCancelCutoverRestoresOldEntry(t *testing.T) {
	h := newServiceCenterHarness(t)
	created := h.create(webInput("edge-a", "", "http://media.example.com", "http://10.0.0.8:8096"))
	h.applyAll()
	id := created.Service.ID
	h.moveEntry(id, "edge-b", storage.ServiceCutoverParallel)

	// Another entry move while one is in progress is refused.
	input := serviceInputFromService(h.stored(id))
	input.EntryAgentID = "local"
	if _, err := h.svc.Update(context.Background(), id, input); !errors.Is(err, ErrConflict) {
		t.Fatalf("second move = %v", err)
	}

	cancelled, err := h.svc.CancelCutover(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if targets := sortedTargets(h.committer.last()); strings.Join(targets, ",") != "edge-b" {
		t.Fatalf("cancel targets = %v", targets)
	}
	stored := h.stored(id)
	if stored.EntryAgentID != "edge-a" || stored.State.Cutover != nil {
		t.Fatalf("restored = %#v", stored)
	}
	if agents := h.runtimeAgents(id); strings.Join(agents, ",") != "edge-a" {
		t.Fatalf("entries after cancel = %v", agents)
	}
	if cancelled.Service.Status != ServiceStatusActive {
		t.Fatalf("old entry kept serving, status = %s (%s)", cancelled.Service.Status, cancelled.Service.StatusReason)
	}
}

func TestServiceCenterCutoverReleasesNewManagedListenerOnCancel(t *testing.T) {
	h := newServiceCenterHarness(t)
	created := h.create(webInput("edge-a", "", "http://media.example.com", "http://127.0.0.1:8096"))
	h.applyAll()
	id := created.Service.ID
	input := serviceInputFromService(h.stored(id))
	input.EntryAgentID = "edge-b"
	input.ServiceAgentID = "edge-a"
	input.CutoverMode = storage.ServiceCutoverParallel
	moved, err := h.svc.Update(context.Background(), id, input)
	if err != nil {
		t.Fatal(err)
	}
	if moved.Plan.Listener == nil || moved.Plan.Listener.Action != ServiceListenerCreate || moved.Plan.Listener.AgentID != "edge-a" {
		t.Fatalf("move listener plan = %#v", moved.Plan.Listener)
	}
	listenerID := moved.Plan.Listener.ListenerID
	if _, err := h.svc.CancelCutover(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if _, exists := h.listenerRow(listenerID); exists {
		t.Fatal("listener created for the cancelled entry was left behind")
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

func TestServiceCenterDisableDuringParallelCutoverDisablesBothEntries(t *testing.T) {
	h := newServiceCenterHarness(t)
	created := h.create(webInput("edge-a", "", "http://media.example.com", "http://10.0.0.8:8096"))
	h.applyAll()
	id := created.Service.ID
	h.moveEntry(id, "edge-b", storage.ServiceCutoverParallel)
	h.apply("edge-b")

	disabled := false
	result, err := h.svc.Patch(context.Background(), id, ServicePatch{Enabled: &disabled})
	if err != nil {
		t.Fatal(err)
	}
	if targets := sortedTargets(h.committer.last()); strings.Join(targets, ",") != "edge-a,edge-b" {
		t.Fatalf("disable targets = %v, want both entry nodes", targets)
	}
	if enabled := h.compiledEnabled(id); len(enabled) != 2 || enabled["edge-a"] || enabled["edge-b"] {
		t.Fatalf("compiled entries after disable = %v, want both disabled", enabled)
	}
	if result.Service.Status != ServiceStatusDisabled {
		t.Fatalf("status = %s", result.Service.Status)
	}
	// Disabling keeps the cutover; the old entry is not retired by it.
	h.applyAll()
	if stored := h.stored(id); stored.State.Cutover == nil || stored.State.Cutover.Previous == nil {
		t.Fatalf("cutover lost on disable: %#v", stored.State.Cutover)
	}

	enabled := true
	if _, err := h.svc.Patch(context.Background(), id, ServicePatch{Enabled: &enabled}); err != nil {
		t.Fatal(err)
	}
	if targets := sortedTargets(h.committer.last()); strings.Join(targets, ",") != "edge-a,edge-b" {
		t.Fatalf("enable targets = %v", targets)
	}
	if state := h.compiledEnabled(id); !state["edge-a"] || !state["edge-b"] {
		t.Fatalf("compiled entries after enable = %v", state)
	}
}

func TestServiceCenterCutoverErrorClearsWhenNewEntryRecovers(t *testing.T) {
	h := newServiceCenterHarness(t)
	created := h.create(webInput("edge-a", "", "http://media.example.com", "http://10.0.0.8:8096"))
	h.applyAll()
	id := created.Service.ID
	h.moveEntry(id, "edge-b", storage.ServiceCutoverParallel)
	h.fail("edge-b", "bind: permission denied")
	if view := h.get(id); view.Status != ServiceStatusDegraded || h.stored(id).State.Cutover.LastError == "" {
		t.Fatalf("failed new entry = %s %#v", view.Status, h.stored(id).State.Cutover)
	}
	// Fixed by an update instead of a retry: the update clears the error.
	input := serviceInputFromService(h.stored(id))
	input.Backends = []storage.ServiceBackend{{URL: "http://10.0.0.9:8096"}}
	updated, err := h.svc.Update(context.Background(), id, input)
	if err != nil {
		t.Fatal(err)
	}
	if h.stored(id).State.Cutover.LastError != "" || updated.Service.Cutover.LastError != "" {
		t.Fatalf("update kept the old cutover error: %#v", h.stored(id).State.Cutover)
	}
	// A failure that recovers on its own is cleared by observation.
	h.fail("edge-b", "transient")
	h.get(id)
	if h.stored(id).State.Cutover.LastError == "" {
		t.Fatal("failure not recorded")
	}
	h.apply("edge-b")
	view := h.get(id)
	if h.stored(id).State.Cutover.LastError != "" || view.Status != ServiceStatusActive || !view.Cutover.AwaitingCompletion {
		t.Fatalf("recovered new entry = %s (%s) %#v", view.Status, view.StatusReason, view.Cutover)
	}
	if check := findCheck(view, ServiceCheckCutover, ""); check == nil || check.Status == ServiceCheckFailed {
		t.Fatalf("cutover check after recovery = %#v", check)
	}
}
