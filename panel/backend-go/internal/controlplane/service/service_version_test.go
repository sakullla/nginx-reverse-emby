package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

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
