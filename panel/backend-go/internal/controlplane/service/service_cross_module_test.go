package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

// Cross-module references to services (R15) and service center write
// guards, fast tier.

func officialWAFPolicies(agentIDs ...string) map[string][]storage.PluginPolicy {
	policies := map[string][]storage.PluginPolicy{}
	for _, agentID := range agentIDs {
		policies[agentID] = []storage.PluginPolicy{{ID: "official.waf-" + agentID, Stages: []storage.PolicyStage{{
			Kind: "waf", PolicyID: "waf", ExtensionPoints: []string{policyExtensionHTTP},
			ResourceBudget: storage.PolicyResourceBudget{InputBytes: 1 << 20},
		}}}}
	}
	return policies
}

// Rule-era semantics: the official WAF is attached in observe mode on every
// web write without a policy attachment (create and update, including an
// entry node change), and an explicit attachment is never replaced.
func TestServiceCenterDefaultOfficialWAFOnUpdateAndEntryMove(t *testing.T) {
	h := newServiceCenterHarness(t)
	created := h.create(webInput("edge-a", "", "http://site.example.com", "http://10.0.0.8:8096"))
	if ref := h.stored(created.Service.ID).PolicyRef; ref != nil {
		t.Fatalf("no WAF installed, policy_ref = %#v", ref)
	}

	// The official WAF appears on both nodes; an update without policy_ref
	// attaches it.
	h.store.policies = officialWAFPolicies("edge-a", "edge-b")
	input := serviceInputFromService(h.stored(created.Service.ID))
	input.PolicyRef = nil
	if _, err := h.svc.Update(context.Background(), created.Service.ID, input); err != nil {
		t.Fatal(err)
	}
	if ref := h.stored(created.Service.ID).PolicyRef; ref == nil || ref.ID != "official.waf-edge-a" || !strings.Contains(string(ref.Overlay), "observe") {
		t.Fatalf("update default WAF policy_ref = %#v", ref)
	}

	// An entry node change while the attachment is cleared picks the WAF of
	// the new entry node.
	h.applyAll()
	input = serviceInputFromService(h.stored(created.Service.ID))
	input.EntryAgentID = "edge-b"
	input.PolicyRef = nil
	if _, err := h.svc.Update(context.Background(), created.Service.ID, input); err != nil {
		t.Fatal(err)
	}
	if ref := h.stored(created.Service.ID).PolicyRef; ref == nil || ref.ID != "official.waf-edge-b" {
		t.Fatalf("entry move default WAF policy_ref = %#v", ref)
	}

	// An explicit attachment is kept as given.
	other := h.create(webInput("edge-a", "", "http://other.example.com", "http://10.0.0.9:8096"))
	input = serviceInputFromService(h.stored(other.Service.ID))
	input.PolicyRef = &storage.PolicyRef{ID: "official.waf-edge-a", Overlay: []byte(`{"mode":"deny"}`)}
	if _, err := h.svc.Update(context.Background(), other.Service.ID, input); err != nil {
		t.Fatal(err)
	}
	if ref := h.stored(other.Service.ID).PolicyRef; ref == nil || !strings.Contains(string(ref.Overlay), "deny") {
		t.Fatalf("explicit policy_ref replaced: %#v", ref)
	}

	// Port services never get the HTTP WAF.
	port := h.create(portInput("edge-a", "", 2222, "10.0.0.5", 22))
	portInputUpdate := serviceInputFromService(h.stored(port.Service.ID))
	if _, err := h.svc.Update(context.Background(), port.Service.ID, portInputUpdate); err != nil {
		t.Fatal(err)
	}
	if ref := h.stored(port.Service.ID).PolicyRef; ref != nil {
		t.Fatalf("port service got a WAF policy: %#v", ref)
	}
}

// Nodes are authorized before planning asks any node to probe: a caller
// without access to a node gets the authorization error from preview and
// create, and no probe task is dispatched.
func TestServiceCenterAuthorizesNodesBeforeProbing(t *testing.T) {
	h := newServiceCenterHarness(t)
	for _, tc := range []struct {
		name  string
		input ServiceInput
		deny  string
	}{
		{"entry", webInput("edge-b", "", "http://denied-entry.example.com", "http://10.0.0.8:8096"), "agent|edge-b"},
		{"service node", webInput("edge-a", "edge-b", "http://denied-service.example.com", "http://10.0.0.8:8096"), "agent|edge-b"},
		{"port", portInput("edge-b", "", 2300, "10.0.0.5", 22), "agent|edge-b"},
	} {
		deny := &scAuthorizer{deny: map[string]bool{tc.deny: true}}
		h.probes.calls = nil
		if _, err := h.svc.Preview(deny.ctx(), nil, tc.input); !errors.Is(err, errScDenied) {
			t.Fatalf("%s: preview = %v, want denied", tc.name, err)
		}
		if _, err := h.svc.Create(deny.ctx(), tc.input); !errors.Is(err, errScDenied) {
			t.Fatalf("%s: create = %v, want denied", tc.name, err)
		}
		if len(h.probes.calls) != 0 {
			t.Fatalf("%s: probes dispatched before authorization: %v", tc.name, h.probes.calls)
		}
		if len(h.store.services) != 0 {
			t.Fatalf("%s: denied create was stored", tc.name)
		}
	}
}

// Metadata writes (no revision) refuse to bring back a service deleted by a
// concurrent writer, or to overwrite a concurrent change.
func TestServiceCenterMetadataWriteRejectsConcurrentChange(t *testing.T) {
	h := newServiceCenterHarness(t)
	created := h.create(webInput("edge-a", "", "http://meta.example.com", "http://10.0.0.8:8096"))
	expected := h.stored(created.Service.ID)

	renamed := expected
	renamed.Name = "renamed"
	changed := expected
	changed.Revision++
	h.store.services[created.Service.ID] = changed
	if err := h.svc.saveServiceIfCurrent(context.Background(), renamed, expected); !errors.Is(err, ErrConflict) {
		t.Fatalf("save over a concurrent change = %v, want conflict", err)
	}
	delete(h.store.services, created.Service.ID)
	if err := h.svc.saveServiceIfCurrent(context.Background(), renamed, expected); !errors.Is(err, ErrConflict) {
		t.Fatalf("save of a deleted service = %v, want conflict", err)
	}
	if _, found := h.store.services[created.Service.ID]; found {
		t.Fatal("deleted service was written back")
	}
}

func TestServiceReferencesResolveListenersAgentsAndCertificates(t *testing.T) {
	web := storage.Service{ID: 7, Name: "Media", Kind: storage.ServiceKindWeb, EntryAgentID: "edge-a", ServiceAgentID: "home",
		Entry:   storage.ServiceEntryPoint{FrontendURL: "https://media.example.com"},
		Routing: storage.ServiceRouting{PathMode: storage.ServicePathRelay, RelayLayers: [][]int{{9}}}}
	moving := storage.Service{ID: 8, Name: "Moving", Kind: storage.ServiceKindWeb, EntryAgentID: "edge-b",
		Entry:   storage.ServiceEntryPoint{FrontendURL: "https://app.example.com"},
		Routing: storage.ServiceRouting{PathMode: storage.ServicePathDirect}}
	moving.State.Cutover = &storage.ServiceCutover{Mode: "replace", Previous: &storage.ServiceCutoverEntry{Config: storage.Service{
		Kind: storage.ServiceKindWeb, EntryAgentID: "edge-a", Entry: storage.ServiceEntryPoint{FrontendURL: "https://app.example.com"},
		Routing: storage.ServiceRouting{PathMode: storage.ServicePathCustom, RelayLayers: [][]int{{9}}},
	}}}
	port := storage.Service{ID: 9, Name: "SSH", Kind: storage.ServiceKindPort, EntryAgentID: "edge-c",
		Entry: storage.ServiceEntryPoint{Protocol: "tcp", ListenPort: 2222}}
	deleting := web
	deleting.ID = 10
	deleting.State.Deletion = &storage.ServiceDeletion{Pending: true}
	services := []storage.Service{web, moving, port, deleting}

	ids := func(refs []ServiceReference) []int {
		out := []int{}
		for _, ref := range refs {
			out = append(out, ref.ID)
		}
		return out
	}
	if got := ids(servicesReferencingListener(services, 9, "")); len(got) != 2 || got[0] != 7 || got[1] != 8 {
		t.Fatalf("listener 9 users = %v, want [7 8] (cutover previous entry included, deleting excluded)", got)
	}
	if got := ids(servicesReferencingListener(services, 9, "edge-a")); len(got) != 0 {
		t.Fatalf("listener users excluding edge-a = %v", got)
	}
	if got := ids(servicesOnAgent(services, "edge-a")); len(got) != 2 {
		t.Fatalf("services on edge-a = %v, want entry and cutover previous", got)
	}
	if got := ids(servicesOnAgent(services, "home")); len(got) != 1 || got[0] != 7 {
		t.Fatalf("services served by home = %v", got)
	}
	wildcard := ManagedCertificate{Domain: "*.example.com", Enabled: true, Usage: "https", Scope: "domain"}
	if got := ids(servicesUsingCertificate(services, wildcard)); len(got) != 2 {
		t.Fatalf("wildcard certificate users = %v", got)
	}
	exact := ManagedCertificate{Domain: "media.example.com", Enabled: true, Usage: "https", Scope: "domain"}
	if refs := servicesUsingCertificate(services, exact); len(refs) != 1 || refs[0].ID != 7 || refs[0].Name != "Media" {
		t.Fatalf("exact certificate users = %+v", refs)
	}
	relayCA := ManagedCertificate{Domain: "media.example.com", Enabled: true, Usage: "relay_ca"}
	if refs := servicesUsingCertificate(services, relayCA); len(refs) != 0 {
		t.Fatalf("relay CA used by services: %+v", refs)
	}
	err := &ServiceReferenceError{Message: "relay listener 9 is used by services " + serviceReferenceList(servicesReferencingListener(services, 9, ""))}
	if !errors.Is(err, ErrInvalidArgument) || !strings.Contains(err.Error(), "Media (#7)") || !strings.Contains(err.Error(), "Moving (#8)") {
		t.Fatalf("reference error = %v", err)
	}
}

func TestTrafficSamplesAreFiledUnderServiceScope(t *testing.T) {
	samples := parseHeartbeatTrafficStats(AgentStats{"traffic": map[string]any{
		"http_rules":      map[string]any{"7": map[string]any{"rx_bytes": float64(10), "tx_bytes": float64(20)}},
		"l4_rules":        map[string]any{"9": map[string]any{"rx_bytes": float64(1), "tx_bytes": float64(2)}},
		"relay_listeners": map[string]any{"3": map[string]any{"rx_bytes": float64(5), "tx_bytes": float64(5)}},
	}})
	scopes := map[string]bool{}
	for _, sample := range samples {
		mapped := serviceTrafficSample(sample)
		scopes[mapped.scopeType+"/"+mapped.scopeID] = true
	}
	for _, want := range []string{"service/7", "service/9", "relay_listener/3"} {
		if !scopes[want] {
			t.Fatalf("scopes %v lack %s", scopes, want)
		}
	}
	if normalizeTrafficQueryScopeType("http_rule") != storage.ServiceTrafficScopeType || normalizeTrafficQueryScopeType("l4_rule") != storage.ServiceTrafficScopeType ||
		normalizeTrafficQueryScopeType("relay_listener") != "relay_listener" {
		t.Fatal("legacy traffic scope types are not mapped to the service scope")
	}
}

func TestAgentSummaryReportsServicesCountAndConfigBlocked(t *testing.T) {
	svc := NewAgentService(config.Config{}, &heartbeatPKIRevisionStore{})
	row := storage.AgentRow{ID: "edge-old", Name: "edge-old", CapabilitiesJSON: `["http_rules","l4"]`}
	summary := svc.agentSummaryFromInputs(row, storage.AgentSummaryInputs{
		WebServiceCounts: map[string]int{"edge-old": 3}, PortServiceCounts: map[string]int{"edge-old": 2},
	})
	if summary.ServicesCount.Web != 3 || summary.ServicesCount.Port != 2 {
		t.Fatalf("services_count = %+v", summary.ServicesCount)
	}
	if summary.ConfigBlocked != storage.AgentConfigBlockedNeedsUpgrade {
		t.Fatalf("config_blocked = %q", summary.ConfigBlocked)
	}
	encoded, err := json.Marshal(summary)
	if err != nil {
		t.Fatal(err)
	}
	wire := string(encoded)
	if !strings.Contains(wire, `"services_count":{"web":3,"port":2}`) || strings.Contains(wire, "http_rules_count") || strings.Contains(wire, "l4_rules_count") {
		t.Fatalf("agent summary wire = %s", wire)
	}
}

// Restrict names only the visible services of a reference error and counts
// the others, re-rendering the message without the hidden names.
func TestServiceReferenceErrorRestrictHidesInvisibleServices(t *testing.T) {
	refs := []ServiceReference{
		{ID: 7, Name: "Media", Kind: storage.ServiceKindWeb, EntryAgentID: "edge-a"},
		{ID: 8, Name: "Secret", Kind: storage.ServiceKindWeb, EntryAgentID: "edge-b"},
		{ID: 9, Name: "Other secret", Kind: storage.ServiceKindPort, EntryAgentID: "edge-b"},
	}
	err := newServiceReferenceError(refs, func(list string) string {
		return "relay listener 4 is used by " + list + "; delete is not allowed"
	})
	if !strings.Contains(err.Error(), "Secret (#8)") {
		t.Fatalf("unrestricted error = %v", err)
	}
	visibleOn := func(agentID string) func(ServiceReference) (bool, error) {
		return func(ref ServiceReference) (bool, error) { return ref.EntryAgentID == agentID, nil }
	}
	restricted, restrictErr := err.Restrict(visibleOn("edge-a"))
	if restrictErr != nil {
		t.Fatal(restrictErr)
	}
	want := "relay listener 4 is used by services Media (#7) and 2 other services not visible to you; delete is not allowed"
	if restricted.Message != want || len(restricted.Services) != 1 || restricted.HiddenCount != 2 || !errors.Is(restricted, ErrInvalidArgument) {
		t.Fatalf("restricted = %+v", restricted)
	}
	none, _ := err.Restrict(visibleOn("edge-c"))
	if none.Message != "relay listener 4 is used by 3 services not visible to you; delete is not allowed" || len(none.Services) != 0 || none.HiddenCount != 3 {
		t.Fatalf("all hidden = %+v", none)
	}
	all, _ := err.Restrict(func(ServiceReference) (bool, error) { return true, nil })
	if all.Message != err.Message || len(all.Services) != 3 || all.HiddenCount != 0 {
		t.Fatalf("all visible = %+v", all)
	}
	// Without a template the hidden names are still dropped.
	plain := &ServiceReferenceError{Message: "used by Secret (#8)", Services: refs[1:2]}
	if got, _ := plain.Restrict(visibleOn("edge-a")); strings.Contains(got.Message, "Secret") || got.HiddenCount != 1 {
		t.Fatalf("plain restricted = %+v", got)
	}
	failing := errors.New("authz down")
	if _, got := err.Restrict(func(ServiceReference) (bool, error) { return false, failing }); !errors.Is(got, failing) {
		t.Fatalf("restrict error = %v", got)
	}
}
