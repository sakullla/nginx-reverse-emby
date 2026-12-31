package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

// ---- R2: web service creation ---------------------------------------------

func TestServiceCenterAutoPathUsesProbes(t *testing.T) {
	h := newServiceCenterHarness(t)
	// Public TCP backend reachable from the entry: direct, no listener.
	h.probes.script["edge-a|tcp"] = map[string]any{"status": "connected", "latency_ms": 8}
	direct := h.create(portInput("edge-a", "home", 2222, "198.51.100.7", 22))
	if direct.Plan.Path.Mode != storage.ServicePathDirect || !direct.Plan.Path.Determined || h.relays.creates != 0 {
		t.Fatalf("reachable entry path = %#v creates %d", direct.Plan.Path, h.relays.creates)
	}
	if strings.Join(h.probes.calls, ",") != "edge-a|tcp" {
		t.Fatalf("probe calls = %v", h.probes.calls)
	}
	if probes := h.stored(direct.Service.ID).State.Probes; len(probes) != 1 || probes[0].Mode != "tcp" || probes[0].Target != "198.51.100.7:22" || probes[0].LatencyMs != 8 {
		t.Fatalf("stored probes = %#v", probes)
	}

	// Web backend unreachable from entry but reachable from the service node: relay.
	h.probes.calls = nil
	h.probes.script["edge-b|http"] = map[string]any{"status": "network_error", "error": "connect: connection refused"}
	h.probes.script["home|http"] = map[string]any{"status": "http_status", "http_status_code": 200}
	relay := h.create(webInput("edge-b", "home", "http://relay.example.com", "http://198.51.100.8:8096"))
	if relay.Plan.Path.Mode != storage.ServicePathRelay || relay.Plan.Listener.Action != ServiceListenerCreate || h.relays.creates != 1 {
		t.Fatalf("relay path = %#v listener %#v", relay.Plan.Path, relay.Plan.Listener)
	}
	if strings.Join(h.probes.calls, ",") != "edge-b|http,home|http" {
		t.Fatalf("probe calls = %v", h.probes.calls)
	}
	h.applyAll()
	if view := h.get(relay.Service.ID); view.Status != ServiceStatusActive || !view.Path.Determined {
		t.Fatalf("relay view = %s %#v", view.Status, view.Path)
	}

	// No probe answer: direct by default, shown as undetermined.
	pending := h.create(webInput("edge-a", "home", "http://unknown.example.com", "http://198.51.100.9:8096"))
	if pending.Plan.Path.Determined || pending.Plan.Path.Mode != storage.ServicePathDirect {
		t.Fatalf("unanswered probe path = %#v", pending.Plan.Path)
	}
	if check := findCheck(pending.Service, ServiceCheckPath, ""); check == nil || check.Status != ServiceCheckUntested {
		t.Fatalf("path check = %#v", check)
	}

	// UDP cannot be probed: direct, marked undetermined, no probe dispatched.
	h.probes.calls = nil
	udp := portInput("edge-a", "home", 27015, "198.51.100.10", 27015)
	udp.Entry.Protocol = "udp"
	game := h.create(udp)
	if game.Plan.Path.Determined || game.Plan.Path.Mode != storage.ServicePathDirect || len(h.probes.calls) != 0 || !strings.Contains(game.Plan.Path.Reason, "UDP") {
		t.Fatalf("udp path = %#v calls %v", game.Plan.Path, h.probes.calls)
	}
	// The user can choose relay manually.
	input := serviceInputFromService(h.stored(game.Service.ID))
	input.Routing.PathMode = storage.ServicePathRelay
	input.Routing.RelayListenPort = 9445
	manual, err := h.svc.Update(context.Background(), game.Service.ID, input)
	if err != nil {
		t.Fatal(err)
	}
	if manual.Plan.Path.Mode != storage.ServicePathRelay || manual.Plan.Listener == nil {
		t.Fatalf("manual relay = %#v", manual.Plan)
	}
}

func TestServiceCenterHTTPSIssuanceFailureDoesNotDowngrade(t *testing.T) {
	h := newServiceCenterHarness(t)
	h.planner.err = errors.New("no available unified certificate issuer for media.example.com")
	_, err := h.svc.Create(context.Background(), webInput("edge-a", "", "https://media.example.com", "http://10.0.0.8:8096"))
	requireFieldError(t, err, "entry.frontend_url")
	if !strings.Contains(err.Error(), "not downgraded") || len(h.store.services) != 0 || len(h.committer.commits) != 0 {
		t.Fatalf("issuance failure = %v services %d", err, len(h.store.services))
	}
	preview, err := h.svc.Preview(context.Background(), nil, webInput("edge-a", "", "https://media.example.com", "http://10.0.0.8:8096"))
	if err != nil || preview.Valid || preview.Errors[0].Field != "entry.frontend_url" {
		t.Fatalf("preview = %#v err %v", preview, err)
	}

	// Issuance that fails after the save keeps https and reports the step.
	h.planner.err = nil
	created := h.create(webInput("edge-a", "", "https://media.example.com", "http://10.0.0.8:8096"))
	h.certs.items = []ManagedCertificate{{ID: 3, Domain: "media.example.com", Enabled: true, Status: "error", LastError: "acme: 403 unauthorized", TargetAgentIDs: []string{"edge-a"}, Usage: "https"}}
	h.applyAll()
	view := h.get(created.Service.ID)
	if view.Status != ServiceStatusDegraded || !strings.Contains(view.StatusReason, "certificate") || view.Entry.FrontendURL != "https://media.example.com" {
		t.Fatalf("certificate failure view = %s (%s) %s", view.Status, view.StatusReason, view.Entry.FrontendURL)
	}
	if check := findCheck(view, ServiceCheckCertificate, "edge-a"); check == nil || check.Status != ServiceCheckFailed || !strings.Contains(check.Message, "403") {
		t.Fatalf("certificate check = %#v", check)
	}
	// Retry keeps the configuration and re-publishes.
	commits := len(h.committer.commits)
	retried, err := h.svc.Retry(context.Background(), created.Service.ID)
	if err != nil || retried.Operation == nil || len(h.committer.commits) != commits+1 || !h.committer.last().Force {
		t.Fatalf("retry = %#v err %v", retried.Operation, err)
	}
	// ... and reschedules the failed certificate issuance.
	if len(h.certs.issued) != 1 || h.certs.issued[0] != 3 {
		t.Fatalf("retry did not reissue the failed certificate: %v", h.certs.issued)
	}
	if retried.Service.Certificate == nil || retried.Service.Certificate.State != "issuing" {
		t.Fatalf("certificate after retry = %#v", retried.Service.Certificate)
	}
	// A refused reissue is a warning; the re-publish still happened.
	h.certs.items[0].Status = "error"
	h.certs.issueErr = errors.New("manual issue is not allowed")
	again, err := h.svc.Retry(context.Background(), created.Service.ID)
	if err != nil || again.Operation == nil || len(again.Warnings) == 0 || !strings.Contains(again.Warnings[len(again.Warnings)-1], "not allowed") {
		t.Fatalf("retry with refused reissue = %#v err %v", again.Warnings, err)
	}
}

func itoa(value int) string {
	encoded, _ := json.Marshal(value)
	return string(encoded)
}
