package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service/servicespec"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

// ---- R2: web service creation ---------------------------------------------

func TestServiceCenterLocalLoopbackBackendIsDirect(t *testing.T) {
	h := newServiceCenterHarness(t)
	result := h.create(webInput("local", "", "https://media.example.com", "http://127.0.0.1:8096"))
	if result.Plan == nil || result.Plan.Path.Mode != storage.ServicePathDirect || !result.Plan.Path.Determined {
		t.Fatalf("path plan = %#v", result.Plan)
	}
	if result.Plan.Listener != nil || h.relays.creates != 0 || len(h.probes.calls) != 0 {
		t.Fatalf("single node loopback created listener %d or probed %v", h.relays.creates, h.probes.calls)
	}
	if result.Plan.Certificate == nil || result.Plan.Certificate.Action != ServiceCertificateIssue || result.Plan.Certificate.Domain != "media.example.com" {
		t.Fatalf("certificate plan = %#v", result.Plan.Certificate)
	}
	if got := sortedTargets(h.committer.last()); len(got) != 1 || got[0] != "local" {
		t.Fatalf("targets = %v", got)
	}
	stored := h.stored(result.Service.ID)
	if stored.Name != "media.example.com" || !stored.Enabled || !stored.Options.ProxyRedirect || len(storage.ServiceRelayLayers(stored)) != 0 {
		t.Fatalf("stored service = %#v", stored)
	}
	// https: active only once the certificate is ready.
	h.apply("local")
	if view := h.get(result.Service.ID); view.Status != ServiceStatusPending || !strings.Contains(view.StatusReason, "certificate") {
		t.Fatalf("status before certificate = %s (%s)", view.Status, view.StatusReason)
	}
	h.certs.items = []ManagedCertificate{{ID: 7, Domain: "media.example.com", Enabled: true, Status: "active", TargetAgentIDs: []string{"local"}, NotAfter: "2027-03-01T00:00:00Z", Usage: "https"}}
	view := h.get(result.Service.ID)
	if view.Status != ServiceStatusActive || view.Certificate == nil || view.Certificate.State != "ready" {
		t.Fatalf("status with certificate = %s (%s) cert %#v", view.Status, view.StatusReason, view.Certificate)
	}
	if check := findCheck(view, ServiceCheckCertificate, "local"); check == nil || check.Status != ServiceCheckOK || !strings.Contains(check.Message, "2027-03-01") {
		t.Fatalf("certificate check = %#v", check)
	}
}

func TestServiceCenterPrivateBackendOnOtherNodeRelaysThroughServiceNode(t *testing.T) {
	for _, backend := range []string{"http://192.168.1.10:8096", "http://127.0.0.1:8096", "http://localhost:8096"} {
		t.Run(backend, func(t *testing.T) {
			h := newServiceCenterHarness(t)
			result := h.create(webInput("edge-a", "home", "http://media.example.com", backend))
			plan := result.Plan
			if plan.Path.Mode != storage.ServicePathRelay || plan.Path.DialAgentID != "home" || len(h.probes.calls) != 0 {
				t.Fatalf("path = %#v probes %v", plan.Path, h.probes.calls)
			}
			if !strings.Contains(plan.Path.Summary, "edge-a → home → "+backend) {
				t.Fatalf("summary %q does not show the hop through the service node", plan.Path.Summary)
			}
			if plan.Listener == nil || plan.Listener.Action != ServiceListenerCreate || plan.Listener.AgentID != "home" || h.relays.creates != 1 {
				t.Fatalf("listener plan = %#v creates %d", plan.Listener, h.relays.creates)
			}
			listener, ok := h.listenerRow(plan.Listener.ListenerID)
			if !ok || listener.AgentID != "home" || listener.ListenPort != 9443 || listener.PublicHost != "203.0.113.50" || listener.Name != "service-1" {
				t.Fatalf("created listener = %#v", listener)
			}
			if listener.ManagedByServiceID == nil || *listener.ManagedByServiceID != result.Service.ID {
				t.Fatalf("listener not marked as managed by the service: %#v", listener.ManagedByServiceID)
			}
			stored := h.stored(result.Service.ID)
			layers := storage.ServiceRelayLayers(stored)
			if len(layers) != 1 || layers[0][0] != listener.ID || stored.Routing.ManagedListenerID != listener.ID || stored.Routing.PathMode != storage.ServicePathAuto {
				t.Fatalf("routing = %#v", stored.Routing)
			}
			// The entry node never dials the backend itself.
			rows, _ := storage.CompileServiceRows(stored)
			if len(rows.HTTPRules) != 1 || rows.HTTPRules[0].AgentID != "edge-a" || rows.HTTPRules[0].RelayLayersJSON != "[["+itoa(listener.ID)+"]]" {
				t.Fatalf("runtime rows = %#v", rows.HTTPRules)
			}
			if targets := sortedTargets(h.committer.last()); strings.Join(targets, ",") != "edge-a,home" {
				t.Fatalf("targets = %v", targets)
			}
			// Status waits for both the entry and the relay node.
			h.apply("edge-a")
			if view := h.get(result.Service.ID); view.Status != ServiceStatusPending || !strings.Contains(view.StatusReason, "home") {
				t.Fatalf("status with relay unapplied = %s (%s)", view.Status, view.StatusReason)
			}
			h.apply("home")
			if view := h.get(result.Service.ID); view.Status != ServiceStatusActive {
				t.Fatalf("status = %s (%s)", view.Status, view.StatusReason)
			}
		})
	}
}

func TestServiceCenterFieldErrorsKeepNothing(t *testing.T) {
	h := newServiceCenterHarness(t)
	cases := []struct {
		name  string
		input ServiceInput
		field string
	}{
		{"invalid frontend", webInput("edge-a", "", "media.example.com", "http://10.0.0.8:8096"), "entry.frontend_url"},
		{"invalid backend", webInput("edge-a", "", "http://media.example.com", "ftp://10.0.0.8"), "backends[0].url"},
		{"unknown entry", webInput("nowhere", "", "http://media.example.com", "http://10.0.0.8:8096"), "entry_agent_id"},
		{"unknown service node", webInput("edge-a", "ghost", "http://media.example.com", "http://10.0.0.8:8096"), "service_agent_id"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := h.svc.Create(context.Background(), tc.input)
			requireFieldError(t, err, tc.field)
			preview, err := h.svc.Preview(context.Background(), nil, tc.input)
			if err != nil || preview.Valid || len(preview.Errors) == 0 {
				t.Fatalf("preview = %#v err %v", preview, err)
			}
		})
	}
	h.setOffline("edge-b", true)
	_, err := h.svc.Create(context.Background(), webInput("edge-b", "", "http://media.example.com", "http://10.0.0.8:8096"))
	requireFieldError(t, err, "entry_agent_id")
	if !strings.Contains(err.Error(), "offline") {
		t.Fatalf("offline error = %v", err)
	}

	h.create(webInput("edge-a", "", "http://media.example.com", "http://10.0.0.8:8096"))
	_, err = h.svc.Create(context.Background(), webInput("edge-a", "", "http://media.example.com", "http://10.0.0.9:8096"))
	requireFieldError(t, err, "entry.frontend_url")
	if !errors.Is(err, servicespec.ErrConflict) {
		t.Fatalf("duplicate entry error = %v, want conflict", err)
	}
	if len(h.store.services) != 1 || len(h.committer.commits) != 1 {
		t.Fatalf("failed creates wrote data: services %d commits %d", len(h.store.services), len(h.committer.commits))
	}
}

func TestServiceCenterPreviewIsDryRun(t *testing.T) {
	h := newServiceCenterHarness(t)
	preview, err := h.svc.Preview(context.Background(), nil, webInput("edge-a", "home", "https://media.example.com", "http://10.0.0.8:8096"))
	if err != nil {
		t.Fatal(err)
	}
	if !preview.Valid || preview.Plan.Path.Mode != storage.ServicePathRelay || preview.Plan.Listener.Action != ServiceListenerCreate ||
		preview.Plan.Listener.ListenPort != 9443 || preview.Plan.Certificate == nil {
		t.Fatalf("preview = %#v", preview.Plan)
	}
	if len(h.store.services) != 0 || h.relays.creates != 0 || len(h.committer.commits) != 0 {
		t.Fatalf("preview wrote: services %d listeners %d commits %d", len(h.store.services), h.relays.creates, len(h.committer.commits))
	}
}

// ---- R3: port services ------------------------------------------------------

func TestServiceCenterPortServiceScenarios(t *testing.T) {
	h := newServiceCenterHarness(t)
	single := h.create(portInput("edge-a", "", 2222, "10.0.0.5", 22))
	if single.Plan.Path.Mode != storage.ServicePathDirect || h.stored(single.Service.ID).Entry.ListenMode != "tcp" {
		t.Fatalf("tcp single port = %#v", single.Plan.Path)
	}

	ranged := portInput("edge-a", "", 30000, "10.0.0.6", 40000)
	ranged.Entry.ListenPortEnd = 30999
	created := h.create(ranged)
	if entry := h.stored(created.Service.ID).Entry; entry.ListenPortEnd != 30999 || entry.BackendPortMode != "offset" {
		t.Fatalf("port range entry = %#v", entry)
	}
	tooWide := portInput("edge-a", "", 50000, "10.0.0.6", 50000)
	tooWide.Entry.ListenPortEnd = 51000
	_, err := h.svc.Create(context.Background(), tooWide)
	requireFieldError(t, err, "entry.listen_port_end")
	overlap := portInput("edge-a", "", 30500, "10.0.0.7", 22)
	_, err = h.svc.Create(context.Background(), overlap)
	requireFieldError(t, err, "entry.listen_port")
	if !errors.Is(err, servicespec.ErrConflict) {
		t.Fatalf("overlap error = %v", err)
	}

	sni := func(hosts ...string) ServiceInput {
		input := portInput("edge-b", "", 443, "10.0.1.1", 443)
		input.Entry.ListenMode = "tls_sni"
		input.Entry.SNIHosts = hosts
		return input
	}
	h.create(sni("a.example.com"))
	h.create(sni("b.example.com"))
	_, err = h.svc.Create(context.Background(), sni("a.example.com"))
	requireFieldError(t, err, "entry.sni_hosts")

	proxy := ServiceInput{
		Kind: storage.ServiceKindPort, EntryAgentID: "edge-b",
		Entry: storage.ServiceEntryPoint{Protocol: "tcp", ListenPort: 1080, ListenMode: "proxy",
			ProxyEntryAuth: &storage.L4ProxyEntryAuth{Enabled: true, Username: "bob", Password: "pw"}},
	}
	proxied := h.create(proxy)
	if auth := h.stored(proxied.Service.ID).Entry.ProxyEntryAuth; auth == nil || auth.Password != "pw" {
		t.Fatalf("stored proxy auth = %#v", auth)
	}
	if auth := proxied.Service.Entry.ProxyEntryAuth; auth == nil || auth.Username != "bob" || auth.Password != "" {
		t.Fatalf("view proxy auth = %#v", auth)
	}

	udpSNI := portInput("edge-b", "", 8443, "10.0.1.1", 443)
	udpSNI.Entry.Protocol = "udp"
	udpSNI.Entry.ListenMode = "tls_sni"
	udpSNI.Entry.SNIHosts = []string{"c.example.com"}
	_, err = h.svc.Create(context.Background(), udpSNI)
	requireFieldError(t, err, "entry.listen_mode")
}

// ---- R4: automatic path and listeners ------------------------------------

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

func TestServiceCenterReusesSharedListenerWithoutModifyingIt(t *testing.T) {
	h := newServiceCenterHarness(t)
	h.addListener(storage.RelayListenerRow{ID: 9, AgentID: "home", Name: "shared", ListenPort: 9443, PublicHost: "198.51.100.1", PublicPort: 9443, Revision: 3})
	before, _ := h.listenerRow(9)
	result := h.create(webInput("edge-a", "home", "http://shared.example.com", "http://10.0.0.8:8096"))
	if result.Plan.Listener.Action != ServiceListenerReuseShared || result.Plan.Listener.ListenerID != 9 || h.relays.creates != 0 {
		t.Fatalf("listener plan = %#v creates %d", result.Plan.Listener, h.relays.creates)
	}
	after, _ := h.listenerRow(9)
	encodedBefore, _ := json.Marshal(before)
	encodedAfter, _ := json.Marshal(after)
	if string(encodedBefore) != string(encodedAfter) {
		t.Fatalf("shared listener changed:\n%s\n%s", encodedBefore, encodedAfter)
	}
	if stored := h.stored(result.Service.ID); stored.Routing.ManagedListenerID != 0 || storage.ServiceRelayLayers(stored)[0][0] != 9 {
		t.Fatalf("shared listener stored as managed: %#v", stored.Routing)
	}
	// A port service with a private backend reuses the same listener.
	port := h.create(portInput("edge-b", "home", 3306, "10.0.0.20", 3306))
	if port.Plan.Listener.ListenerID != 9 || h.relays.creates != 0 {
		t.Fatalf("port service listener = %#v", port.Plan.Listener)
	}

	// A listener owned by another service is not shared implicitly.
	other := newServiceCenterHarness(t)
	owner := 77
	other.addListener(storage.RelayListenerRow{ID: 9, AgentID: "home", ListenPort: 9443, PublicHost: "198.51.100.1", PublicPort: 9443, ManagedByServiceID: &owner})
	input := webInput("edge-a", "home", "http://own.example.com", "http://10.0.0.8:8096")
	input.Routing.RelayListenPort = 9444
	created := other.create(input)
	if created.Plan.Listener.Action != ServiceListenerCreate || created.Plan.Listener.ListenerID == 9 {
		t.Fatalf("listener of another service reused: %#v", created.Plan.Listener)
	}
}

func TestServiceCenterListenerCreationNeedsPortAndHost(t *testing.T) {
	h := newServiceCenterHarness(t)
	home := h.agents.agents["home"]
	home.LastSeenIPv4 = "192.168.1.2"
	home.LastSeenIP = ""
	h.agents.agents["home"] = home
	input := webInput("edge-a", "home", "http://media.example.com", "http://10.0.0.8:8096")
	input.Routing.RelayListenPort = 0
	_, err := h.svc.Create(context.Background(), input)
	requireFieldError(t, err, "routing.relay_listen_port")
	requireFieldError(t, err, "routing.relay_public_host")
	if h.relays.creates != 0 || len(h.store.services) != 0 {
		t.Fatal("failed plan created resources")
	}
	h.relays.security = AccessRelaySecurity{Ready: false, Reason: "internal PKI is not initialized"}
	input.Routing.RelayListenPort = 9443
	input.Routing.RelayPublicHost = "198.51.100.3"
	_, err = h.svc.Create(context.Background(), input)
	requireFieldError(t, err, "routing.path_mode")
}

func TestServiceCenterFailedCommitRemovesCreatedListener(t *testing.T) {
	h := newServiceCenterHarness(t)
	h.committer.err = errors.New("database is locked")
	if _, err := h.svc.Create(context.Background(), webInput("edge-a", "home", "http://media.example.com", "http://10.0.0.8:8096")); err == nil {
		t.Fatal("commit error swallowed")
	}
	if h.relays.creates != 1 || len(h.relays.deletes) != 1 || len(h.store.listeners) != 0 || len(h.store.services) != 0 {
		t.Fatalf("failed write left resources: creates %d deletes %v listeners %d services %d", h.relays.creates, h.relays.deletes, len(h.store.listeners), len(h.store.services))
	}
}

// ---- R5: https preparation ------------------------------------------------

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

func TestServiceCenterDirectAndCustomHotPathSingleLoadZeroProbes(t *testing.T) {
	h := newServiceCenterHarness(t)
	h.addSharedListener(9, "home", 9443)
	// Seed probe responses so any accidental remote probe would be immediately visible.
	h.probes.script["edge-a|http"] = map[string]any{"status": "http_status", "http_status_code": 200}
	h.probes.script["home|http"] = map[string]any{"status": "http_status", "http_status_code": 200}

	resetCounters := func() {
		h.probes.calls = nil
		h.agents.listCalls.Store(0)
		h.store.listRelaysCalls.Store(0)
		h.store.listProfilesCalls.Store(0)
		h.certs.listCalls.Store(0)
	}

	// 1. Direct path (even with service_agent_id set): 0 probes, 1 loadFacts on Create & Update.
	direct := webInput("edge-a", "home", "http://direct.example.com", "http://198.51.100.10:8096")
	direct.Routing = storage.ServiceRouting{PathMode: storage.ServicePathDirect}
	resetCounters()
	createdDirect := h.create(direct)
	if len(h.probes.calls) != 0 {
		t.Fatalf("direct create dispatched remote probes: %v", h.probes.calls)
	}
	if got := h.agents.listCalls.Load(); got != 1 {
		t.Fatalf("direct create agents.List calls = %d, want 1", got)
	}
	if got := h.store.listRelaysCalls.Load(); got != 1 {
		t.Fatalf("direct create ListRelayListeners calls = %d, want 1", got)
	}
	if got := h.store.listProfilesCalls.Load(); got != 1 {
		t.Fatalf("direct create ListEgressProfiles calls = %d, want 1", got)
	}
	if got := h.certs.listCalls.Load(); got != 1 {
		t.Fatalf("direct create certs.List calls = %d, want 1", got)
	}

	directUpdate := serviceInputFromService(h.stored(createdDirect.Service.ID))
	directUpdate.Backends = []storage.ServiceBackend{{URL: "http://198.51.100.11:8096"}}
	resetCounters()
	if _, err := h.svc.Update(context.Background(), createdDirect.Service.ID, directUpdate); err != nil {
		t.Fatalf("direct update: %v", err)
	}
	if len(h.probes.calls) != 0 {
		t.Fatalf("direct update dispatched remote probes: %v", h.probes.calls)
	}
	if got := h.agents.listCalls.Load(); got != 1 {
		t.Fatalf("direct update agents.List calls = %d, want 1", got)
	}
	if got := h.certs.listCalls.Load(); got != 1 {
		t.Fatalf("direct update certs.List calls = %d, want 1", got)
	}

	// 2. Custom explicit relay path: 0 probes, 1 loadFacts on Create & Update.
	custom := webInput("edge-a", "", "http://custom.example.com", "http://198.51.100.20:8096")
	custom.Routing = storage.ServiceRouting{PathMode: storage.ServicePathCustom, RelayLayers: [][]int{{9}}}
	resetCounters()
	createdCustom := h.create(custom)
	if len(h.probes.calls) != 0 {
		t.Fatalf("custom create dispatched remote probes: %v", h.probes.calls)
	}
	if got := h.agents.listCalls.Load(); got != 1 {
		t.Fatalf("custom create agents.List calls = %d, want 1", got)
	}
	customUpdate := serviceInputFromService(h.stored(createdCustom.Service.ID))
	customUpdate.Backends = []storage.ServiceBackend{{URL: "http://198.51.100.21:8096"}}
	resetCounters()
	if _, err := h.svc.Update(context.Background(), createdCustom.Service.ID, customUpdate); err != nil {
		t.Fatalf("custom update: %v", err)
	}
	if len(h.probes.calls) != 0 {
		t.Fatalf("custom update dispatched remote probes: %v", h.probes.calls)
	}
	if got := h.agents.listCalls.Load(); got != 1 {
		t.Fatalf("custom update agents.List calls = %d, want 1", got)
	}

	// 3. Same-node auto path + HTTPS certificate change during commit:
	// agents.List is called only once (no full reloadFacts), while certs are refreshed.
	h.committer.onCommit = func([]storage.Service) bool {
		h.certs.items = append(h.certs.items, ManagedCertificate{
			ID: 55, Domain: "tls-fast.example.com", Enabled: true, Status: "active",
			TargetAgentIDs: []string{"edge-a"}, Usage: "https",
		})
		return true
	}
	defer func() { h.committer.onCommit = nil }()
	httpsInput := webInput("edge-a", "", "https://tls-fast.example.com", "http://10.0.0.8:8096")
	httpsInput.Routing = storage.ServiceRouting{PathMode: storage.ServicePathDirect}
	resetCounters()
	createdHTTPS := h.create(httpsInput)
	if len(h.probes.calls) != 0 {
		t.Fatalf("https direct create dispatched remote probes: %v", h.probes.calls)
	}
	if got := h.agents.listCalls.Load(); got != 1 {
		t.Fatalf("https direct create agents.List calls = %d, want 1 (must not reload all facts)", got)
	}
	if got := h.certs.listCalls.Load(); got != 2 {
		t.Fatalf("https direct create certs.List calls = %d, want 2 (initial load + cert-only refresh)", got)
	}
	if createdHTTPS.Service.Certificate == nil || createdHTTPS.Service.Certificate.CertificateID != 55 || createdHTTPS.Service.Certificate.State != "ready" {
		t.Fatalf("returned HTTPS view did not reflect refreshed certificate: %#v", createdHTTPS.Service.Certificate)
	}

	// 4. Explicit path_mode=relay creating a dedicated listener:
	// 0 probes, 1 loadFacts, and returned view reflects the newly created relay node.
	h.committer.onCommit = nil
	relayInput := webInput("edge-a", "home", "http://relay-fast.example.com", "http://10.0.0.9:8096")
	relayInput.Routing = storage.ServiceRouting{PathMode: storage.ServicePathRelay, RelayListenPort: 9555}
	resetCounters()
	createdRelay := h.create(relayInput)
	if len(h.probes.calls) != 0 {
		t.Fatalf("relay create dispatched remote probes: %v", h.probes.calls)
	}
	if got := h.agents.listCalls.Load(); got != 1 {
		t.Fatalf("relay create agents.List calls = %d, want 1", got)
	}
	if createdRelay.Plan == nil || createdRelay.Plan.Listener == nil || createdRelay.Plan.Listener.Action != ServiceListenerCreate {
		t.Fatalf("relay create listener plan = %#v", createdRelay.Plan)
	}
	foundHomeNode := false
	for _, node := range createdRelay.Service.Nodes {
		if node.AgentID == "home" {
			foundHomeNode = true
		}
	}
	if !foundHomeNode {
		t.Fatalf("relay create returned view missing newly created relay node home: %#v", createdRelay.Service.Nodes)
	}
}

func TestServiceCenterPlanCertificateReusesLoadedFacts(t *testing.T) {
	h := newServiceCenterHarness(t)
	certRow := storage.ManagedCertificateRow{
		ID:             17,
		Domain:         "reuse.example.com",
		Scope:          "domain",
		IssuerMode:     "local_http01",
		TargetAgentIDs: `["edge-a"]`,
		Status:         "active",
		Enabled:        true,
		Usage:          "https",
	}
	h.store.certs = []storage.ManagedCertificateRow{certRow}
	h.svc.certPlans = ruleCertificatePlanner{store: h.store}

	svc := storage.Service{
		Kind:         storage.ServiceKindWeb,
		EntryAgentID: "edge-a",
		Entry:        storage.ServiceEntryPoint{FrontendURL: "https://reuse.example.com"},
	}

	// With loaded facts.certificates, planCertificate reuses them without querying the store.
	facts := &serviceFacts{certificates: []storage.ManagedCertificateRow{certRow}, certsLoaded: true}
	plan := &servicePlan{}
	h.store.listManagedCertsCalls.Store(0)
	if err := h.svc.planCertificate(context.Background(), facts, &svc, plan); err != nil {
		t.Fatalf("planCertificate with loaded facts: %v", err)
	}
	if got := h.store.listManagedCertsCalls.Load(); got != 0 {
		t.Fatalf("planCertificate queried ListManagedCertificates %d times, want 0", got)
	}
	if plan.certificate == nil || plan.certificate.Action != ServiceCertificateReuse || plan.certificate.CertificateID != 17 {
		t.Fatalf("certificate plan = %#v, want reuse cert #17", plan.certificate)
	}

	// Without loaded facts.certificates, planCertificate falls back to the store.
	fallbackPlan := &servicePlan{}
	if err := h.svc.planCertificate(context.Background(), &serviceFacts{}, &svc, fallbackPlan); err != nil {
		t.Fatalf("planCertificate fallback: %v", err)
	}
	if got := h.store.listManagedCertsCalls.Load(); got != 1 {
		t.Fatalf("planCertificate fallback queried ListManagedCertificates %d times, want 1", got)
	}
	if fallbackPlan.certificate == nil || fallbackPlan.certificate.Action != ServiceCertificateReuse || fallbackPlan.certificate.CertificateID != 17 {
		t.Fatalf("fallback certificate plan = %#v, want reuse cert #17", fallbackPlan.certificate)
	}
}
