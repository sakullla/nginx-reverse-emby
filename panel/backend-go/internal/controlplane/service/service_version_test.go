package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func TestServiceVersionCompletionShowsRetiringEntry(t *testing.T) {
	t.Parallel()
	h := newServiceCenterHarness(t)
	ctx := context.Background()
	h.addSharedListener(9, "home", 9443)
	profile := 3
	h.store.profiles = []storage.EgressProfileRow{{ID: profile, Name: "egress", Type: "direct", Enabled: true, ServiceIdentity: "original"}}
	old := webInput("edge-a", "", "http://retiring.example", "http://127.0.0.1:9000")
	old.Options.CustomHeaders = []storage.HTTPHeader{{Name: "Authorization", Value: "private-test-value"}}
	old.Routing = storage.ServiceRouting{PathMode: storage.ServicePathCustom, RelayLayers: [][]int{{9}}}
	old.EgressProfileID = &profile
	id := h.create(old).Service.ID
	h.applyAll()
	next := webInput("edge-b", "", "http://retained.example", "http://127.0.0.1:9001")
	next.CutoverMode = storage.ServiceCutoverParallel
	if _, err := h.svc.Update(ctx, id, next); err != nil {
		t.Fatal(err)
	}
	h.applyAll()
	preview, err := h.svc.PreviewAction(ctx, id, "cutover/complete", ServicePatch{})
	if err != nil || preview.Impact == nil || preview.Impact.RetiringEntry == nil {
		t.Fatalf("missing retirement: %v", err)
	}
	impact := preview.Impact
	retiring := impact.RetiringEntry
	if !impact.ConnectionImpact || retiring.EntryAgentID != "edge-a" || retiring.Entry.FrontendURL != old.Entry.FrontendURL ||
		impact.After.EntryAgentID != "edge-b" || impact.After.Entry.FrontendURL != next.Entry.FrontendURL ||
		retiring.EgressProfileID == nil || *retiring.EgressProfileID != profile || len(impact.ListenerIDs) != 1 || impact.ListenerIDs[0] != 9 ||
		strings.Join(impact.AffectedAgents, ",") != "edge-a,edge-b,home" {
		t.Fatalf("retirement impact: %+v", impact)
	}
	raw, err := json.Marshal(preview)
	if err != nil || strings.Contains(string(raw), "private-test-value") {
		t.Fatal("old credentials escaped into cutover preview")
	}
	denied := (&scAuthorizer{deny: map[string]bool{"agent|edge-a": true}}).ctx()
	if _, err := h.svc.PreviewAction(denied, id, "cutover/complete", ServicePatch{}); !errors.Is(err, errScDenied) {
		t.Fatalf("unauthorized preview: %v", err)
	}
	if _, err := h.svc.CompleteCutover(WithServicePlanToken(denied, preview.PlanToken), id); !errors.Is(err, errScDenied) {
		t.Fatalf("revoked access: %v", err)
	}
	h.store.profiles[0].ServiceIdentity = "replacement"
	if _, err := h.svc.CompleteCutover(WithServicePlanToken(ctx, preview.PlanToken), id); !errors.Is(err, ErrServicePlanConflict) {
		t.Fatalf("changed old dependency: %v", err)
	}
	h.store.profiles[0].ServiceIdentity = "original"
	if _, err := h.svc.CompleteCutover(WithServicePlanToken(ctx, preview.PlanToken), id); err != nil {
		t.Fatal(err)
	}
}

func TestServiceVersionActionPreviewTokens(t *testing.T) {
	t.Parallel()
	h := newServiceCenterHarness(t)
	ctx := context.Background()
	id := h.create(webInput("edge-a", "", "http://action.example", "http://127.0.0.1:9000")).Service.ID
	h.applyAll()
	name := "edited"
	disabled, enabled := false, true
	for _, patch := range []ServicePatch{{Name: &name}, {Enabled: &disabled}, {Enabled: &enabled}} {
		preview, err := h.svc.PreviewAction(ctx, id, "patch", patch)
		if err != nil || preview.PlanToken == "" {
			t.Fatalf("patch preview: %+v %v", preview, err)
		}
		input := serviceInputFromService(h.stored(id))
		if patch.Name != nil {
			input.Name = name
		} else {
			input.Enabled = patch.Enabled
		}
		full, err := h.svc.Preview(ctx, &id, input)
		if err != nil || full.PlanToken != preview.PlanToken {
			t.Fatalf("different full and partial previews: %+v %+v %v", full, preview, err)
		}
		if _, err := h.svc.Patch(WithServicePlanToken(ctx, "incorrect"), id, patch); !errors.Is(err, ErrServicePlanConflict) {
			t.Fatalf("bad patch token: %v", err)
		}
		if _, err := h.svc.Patch(WithServicePlanToken(ctx, full.PlanToken), id, patch); err != nil {
			t.Fatal(err)
		}
		h.applyAll()
	}
	for _, action := range []string{"cutover/cancel", "cutover/complete"} {
		h.moveEntry(id, "edge-b", storage.ServiceCutoverParallel)
		h.applyAll()
		preview, err := h.svc.PreviewAction(ctx, id, action, ServicePatch{})
		if err != nil || preview.PlanToken == "" {
			t.Fatalf("cutover preview: %+v %v", preview, err)
		}
		write := h.svc.CancelCutover
		if action == "cutover/complete" {
			write = h.svc.CompleteCutover
		}
		if _, err := write(WithServicePlanToken(ctx, "wrong"), id); !errors.Is(err, ErrServicePlanConflict) {
			t.Fatalf("bad cutover token: %v", err)
		}
		if _, err := write(WithServicePlanToken(ctx, preview.PlanToken), id); err != nil {
			t.Fatal(err)
		}
		h.applyAll()
	}
}

func TestServiceVersionActionRejectsChangedDependency(t *testing.T) {
	t.Parallel()
	h := newServiceCenterHarness(t)
	ctx := context.Background()
	pid := 3
	h.store.profiles = []storage.EgressProfileRow{{ID: pid, Name: "profile", Type: "direct", Enabled: true, ServiceIdentity: "first"}}
	input := webInput("edge-a", "", "http://action.example", "http://127.0.0.1:9000")
	input.EgressProfileID = &pid
	id := h.create(input).Service.ID
	preview, err := h.svc.PreviewAction(ctx, id, "disable", ServicePatch{})
	if err != nil {
		t.Fatal(err)
	}
	h.store.profiles[0].ServiceIdentity = "recreated"
	disabled := false
	if _, err := h.svc.Patch(WithServicePlanToken(ctx, preview.PlanToken), id, ServicePatch{Enabled: &disabled}); !errors.Is(err, ErrServicePlanConflict) || !h.stored(id).Enabled {
		t.Fatalf("recreated dependency not rejected: %v", err)
	}
}

func TestServiceVersionPreviewDoesNotDispatchWithoutProbeGrant(t *testing.T) {
	t.Parallel()
	h := newServiceCenterHarness(t)
	input := webInput("edge-a", "home", "http://preview.example", "http://198.51.100.8:8096")
	preview, err := h.svc.Preview(WithoutServiceProbes(context.Background()), nil, input)
	if err != nil || !preview.Valid || preview.Plan.Path.Determined || len(h.probes.calls) != 0 {
		t.Fatalf("offline preview: %+v, calls %v, error %v", preview, h.probes.calls, err)
	}
}

func TestServiceVersionImpactIncludesNewRelayAndOfflineProgress(t *testing.T) {
	t.Parallel()
	h := newServiceCenterHarness(t)
	ctx := context.Background()
	input := webInput("edge-a", "home", "http://preview.example", "http://127.0.0.1:8096")
	preview, err := h.svc.Preview(ctx, nil, input)
	if err != nil || !preview.Valid || strings.Join(preview.Impact.AffectedAgents, ",") != "edge-a,home" {
		t.Fatalf("new listener impact: %+v, error %v", preview, err)
	}
	created, err := h.svc.Create(WithServicePlanToken(ctx, preview.PlanToken), input)
	if err != nil {
		t.Fatal(err)
	}
	h.applyAll()
	h.setOffline("home", true)
	id := created.Service.ID
	input.Backends[0].URL = "http://127.0.0.1:8097"
	edit, err := h.svc.Preview(ctx, &id, input)
	if err != nil || !edit.Valid || !edit.Impact.ConnectionImpact ||
		strings.Join(edit.Impact.AffectedAgents, ",") != "edge-a,home" ||
		!strings.Contains(strings.Join(edit.Plan.Warnings, " "), "home is offline") {
		t.Fatalf("offline change: %+v, error %v", edit, err)
	}
}

func TestServiceVersionPlanBindsProtectedInput(t *testing.T) {
	t.Parallel()
	h := newServiceCenterHarness(t)
	input := webInput("edge-a", "", "http://preview.example", "http://127.0.0.1:8096")
	input.Options.CustomHeaders = []storage.HTTPHeader{{Name: "Authorization", Value: "hidden-old"}}
	preview, err := h.svc.Preview(context.Background(), nil, input)
	if err != nil || !preview.Valid || preview.PlanToken == "" {
		t.Fatalf("preview: %+v %v", preview, err)
	}
	exposed, err := json.Marshal(preview)
	if err != nil || strings.Contains(string(exposed), "hidden-old") {
		t.Fatal("preview contains protected values")
	}
	ctx := WithServicePlanToken(context.Background(), preview.PlanToken)
	input.Options.CustomHeaders[0].Value = "hidden-new"
	if _, err := h.svc.Create(ctx, input); !errors.Is(err, ErrServicePlanConflict) || len(h.store.services) != 0 {
		t.Fatalf("changed secret: %v, service count %d", err, len(h.store.services))
	}
	input.Options.CustomHeaders[0].Value = "hidden-old"
	if _, err := h.svc.Create(ctx, input); err != nil {
		t.Fatalf("unchanged plan: %v", err)
	}
}

func TestServiceVersionRedactionAndProgress(t *testing.T) {
	t.Parallel()
	before := storage.Service{
		Entry:    storage.ServiceEntryPoint{ProxyEntryAuth: &storage.L4ProxyEntryAuth{Password: "private-proxy"}},
		Backends: []storage.ServiceBackend{{URL: "https://user:private-pw@up.example/path?token=private-query#private-fragment"}},
		State:    storage.ServiceState{ClientCheck: &storage.ServiceClientCheck{Note: "private-note"}, Cutover: &storage.ServiceCutover{Phase: storage.ServiceCutoverPhaseRetiring}},
		Options: storage.ServiceOptions{
			BasicAuth:      &storage.HTTPBasicAuth{Users: []storage.HTTPBasicAuthUser{{PasswordHash: "private-hash"}}},
			LegacyUnmapped: map[string]json.RawMessage{"legacy": json.RawMessage("\"private-legacy\"")},
		},
	}
	safe, digest := storage.ServiceHistoryConfig(before)
	raw, err := json.Marshal(safe)
	if err != nil || digest == "" || strings.Contains(string(raw), "private-") || safe.Backends[0].URL != "https://up.example/path" || safe.Backends[0].URL == before.Backends[0].URL {
		t.Fatal("protected history field leaked or live input mutated")
	}
	after := before
	after.State.Cutover = nil
	after.Revision++
	after.Tags = []string{}
	if fields := storage.ServiceHistoryFields(before, after); len(fields) != 0 {
		t.Fatalf("progress produced a configuration change: %v", fields)
	}
}
