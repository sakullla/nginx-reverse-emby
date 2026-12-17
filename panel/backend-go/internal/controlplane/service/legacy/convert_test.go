package legacy_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service/legacy"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service/legacy/legacytest"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func convertDataset(t *testing.T) ([]storage.Service, map[int]int, legacy.Report) {
	t.Helper()
	data := legacytest.New()
	return legacy.ConvertToServices(data.HTTPRules, data.L4Rules, data.AccessServices, data.RelayListeners)
}

func servicesByID(services []storage.Service) map[int]storage.Service {
	byID := make(map[int]storage.Service, len(services))
	for _, service := range services {
		byID[service.ID] = service
	}
	return byID
}

func TestConvertToServicesKeepsIdentityAndCounts(t *testing.T) {
	services, _, report := convertDataset(t)
	data := legacytest.New()
	// Every rule becomes one service except the old entry of the in-flight
	// cutover, which becomes the previous entry of the new entry's service.
	if want := len(data.HTTPRules) + len(data.L4Rules) - 1; len(services) != want {
		t.Fatalf("services = %d, want %d", len(services), want)
	}
	if report.Services != len(services) || report.WebServices != len(data.HTTPRules)-1 || report.PortServices != len(data.L4Rules) {
		t.Fatalf("report counts = %+v", report)
	}
	if report.HTTPRules != len(data.HTTPRules) || report.L4Rules != len(data.L4Rules) || report.AccessServices != len(data.AccessServices) {
		t.Fatalf("report source counts = %+v", report)
	}
	byID := servicesByID(services)
	for _, row := range data.HTTPRules {
		if row.ID == legacytest.HTTPAccessOldEntry {
			if _, exists := byID[row.ID]; exists {
				t.Fatalf("old cutover entry %d must not be a separate service", row.ID)
			}
			continue
		}
		service, ok := byID[row.ID]
		if !ok || service.Kind != storage.ServiceKindWeb || service.EntryAgentID != row.AgentID || service.EntryToken != row.EntryToken || service.Revision != row.Revision || service.Enabled != row.Enabled {
			t.Fatalf("http rule %d → service %+v", row.ID, service)
		}
	}
	for _, row := range data.L4Rules {
		service, ok := byID[row.ID]
		if !ok || service.Kind != storage.ServiceKindPort || service.EntryAgentID != row.AgentID || service.EntryToken != row.EntryToken || service.Revision != row.Revision || service.Enabled != row.Enabled {
			t.Fatalf("l4 rule %d → service %+v", row.ID, service)
		}
	}
	if len(report.Converted) != len(services) || len(report.Reassigned) != 0 {
		t.Fatalf("converted = %d reassigned = %+v", len(report.Converted), report.Reassigned)
	}
}

func TestConvertToServicesMapsRuleShapes(t *testing.T) {
	services, _, _ := convertDataset(t)
	byID := servicesByID(services)
	tests := []struct {
		name  string
		id    int
		check func(t *testing.T, service storage.Service)
	}{
		{"multiple backends", legacytest.HTTPMultiBackend, func(t *testing.T, s storage.Service) {
			want := []storage.ServiceBackend{{URL: "http://10.0.0.2:8096"}, {URL: "http://10.0.0.3:8096"}}
			if !reflect.DeepEqual(s.Backends, want) || s.LoadBalancing.Strategy != "round_robin" {
				t.Fatalf("backends = %+v lb = %+v", s.Backends, s.LoadBalancing)
			}
			if !reflect.DeepEqual(s.Tags, []string{"media", "emby"}) || len(s.Options.CustomHeaders) != 1 || s.Name != "media.example.com" {
				t.Fatalf("tags/headers/name = %+v %+v %q", s.Tags, s.Options.CustomHeaders, s.Name)
			}
			if s.Routing.PathMode != storage.ServicePathDirect || len(s.Routing.RelayLayers) != 0 {
				t.Fatalf("routing = %+v", s.Routing)
			}
		}},
		{"https with advanced options and policy", legacytest.HTTPSFull, func(t *testing.T, s storage.Service) {
			if !s.Entry.RedirectHTTPToHTTPS || s.Entry.RedirectHTTPStatus != 308 || s.Entry.HTTP3Enabled == nil || !*s.Entry.HTTP3Enabled {
				t.Fatalf("entry = %+v", s.Entry)
			}
			o := s.Options
			if o.BasicAuth == nil || o.BasicAuth.Realm != "Members" || len(o.BasicAuth.Users) != 1 || o.BasicAuth.Users[0].PasswordHash == "" {
				t.Fatalf("basic auth = %+v", o.BasicAuth)
			}
			if o.SecurityHeaders == nil || !o.SecurityHeaders.HSTS || o.CORS == nil || o.UpstreamTLS == nil || o.Timeouts == nil || o.Timeouts.ResponseHeaderMs != 30000 {
				t.Fatalf("options = %+v", o)
			}
			if len(o.ResponseHeaders) != 2 || !reflect.DeepEqual(o.TrustedProxyRanges, []string{"10.0.0.0/8", "192.168.1.1/32"}) {
				t.Fatalf("response headers/trusted ranges = %+v %+v", o.ResponseHeaders, o.TrustedProxyRanges)
			}
			if o.UserAgent != "NRE/1" || !o.RillightAcceleration || o.ProxyRedirect || o.PassProxyHeaders {
				t.Fatalf("scalar options = %+v", o)
			}
			if s.PolicyRef == nil || s.PolicyRef.ID != legacytest.PolicyID || s.PolicyRef.OverlayFormat != "legacy_waf" || string(s.PolicyRef.Overlay) != `{"mode":"block"}` {
				t.Fatalf("policy ref = %+v", s.PolicyRef)
			}
			if s.EgressProfileID == nil || *s.EgressProfileID != 1 || s.AccessLogEnabled == nil || *s.AccessLogEnabled {
				t.Fatalf("egress/access log = %v %v", s.EgressProfileID, s.AccessLogEnabled)
			}
		}},
		{"single hop relay without access service stays custom", legacytest.HTTPRelaySingleHop, func(t *testing.T, s storage.Service) {
			if s.Routing.PathMode != storage.ServicePathCustom || !reflect.DeepEqual(s.Routing.RelayLayers, [][]int{{10}}) || !s.Routing.RelayObfs {
				t.Fatalf("routing = %+v", s.Routing)
			}
		}},
		{"multi hop relay", legacytest.HTTPRelayMultiHop, func(t *testing.T, s storage.Service) {
			if s.Routing.PathMode != storage.ServicePathCustom || !reflect.DeepEqual(s.Routing.RelayLayers, [][]int{{10, 11}, {12}}) {
				t.Fatalf("routing = %+v", s.Routing)
			}
		}},
		{"disabled rule", legacytest.HTTPDisabled, func(t *testing.T, s storage.Service) {
			if s.Enabled {
				t.Fatalf("service must stay disabled")
			}
		}},
		{"plugin provider backend", legacytest.HTTPPluginProvider, func(t *testing.T, s storage.Service) {
			if len(s.Backends) != 1 || s.Backends[0].Kind != "plugin_provider" || s.Backends[0].PluginProvider == nil || s.Backends[0].PluginProvider.ProviderID != "files" {
				t.Fatalf("backends = %+v", s.Backends)
			}
		}},
		{"tcp single port", legacytest.L4TCPSingle, func(t *testing.T, s storage.Service) {
			if s.Name != "SSH" || s.Entry.Protocol != "tcp" || s.Entry.ListenPort != 2222 || s.Entry.ListenMode != "tcp" || !reflect.DeepEqual(s.Backends, []storage.ServiceBackend{{Host: "10.0.0.4", Port: 22}}) {
				t.Fatalf("service = %+v", s)
			}
		}},
		{"port range", legacytest.L4TCPRange, func(t *testing.T, s storage.Service) {
			if s.Entry.ListenPortEnd != 30010 || s.Entry.BackendPortMode != "offset" || len(s.Backends) != 2 || s.LoadBalancing.Strategy != "random" {
				t.Fatalf("service = %+v", s)
			}
		}},
		{"udp single port", legacytest.L4UDPSingle, func(t *testing.T, s storage.Service) {
			if s.Entry.Protocol != "udp" || s.Entry.ListenHost != "127.0.0.1" {
				t.Fatalf("entry = %+v", s.Entry)
			}
		}},
		{"tls sni hosts", legacytest.L4TLSSNIHosts, func(t *testing.T, s storage.Service) {
			if s.Entry.ListenMode != "tls_sni" || !reflect.DeepEqual(s.Entry.SNIHosts, []string{"a.example.com", "*.b.example.com"}) || s.Entry.SNIDefault {
				t.Fatalf("entry = %+v", s.Entry)
			}
		}},
		{"tls sni default", legacytest.L4TLSSNIDefault, func(t *testing.T, s storage.Service) {
			if !s.Entry.SNIDefault || len(s.Entry.SNIHosts) != 0 {
				t.Fatalf("entry = %+v", s.Entry)
			}
		}},
		{"proxy entry with auth", legacytest.L4ProxyTCP, func(t *testing.T, s storage.Service) {
			auth := s.Entry.ProxyEntryAuth
			if s.Entry.ListenMode != "proxy" || auth == nil || !auth.Enabled || auth.Username != "proxy" || auth.Password != "proxy-pass" || len(s.Backends) != 0 {
				t.Fatalf("entry = %+v backends = %+v", s.Entry, s.Backends)
			}
		}},
		{"udp proxy entry", legacytest.L4ProxyUDP, func(t *testing.T, s storage.Service) {
			if s.Entry.ListenMode != "proxy" || s.Entry.Protocol != "udp" {
				t.Fatalf("entry = %+v", s.Entry)
			}
		}},
		{"proxy protocol relay policy egress", legacytest.L4ProxyProto, func(t *testing.T, s storage.Service) {
			tuning := s.Options.Tuning
			if tuning == nil || !tuning.ProxyProtocol.Decode || !tuning.ProxyProtocol.Send || !reflect.DeepEqual(tuning.ProxyProtocol.TrustedPeers, []string{"10.0.0.0/8"}) {
				t.Fatalf("tuning = %+v", tuning)
			}
			if s.Routing.PathMode != storage.ServicePathCustom || !s.Routing.RelayObfs || s.PolicyRef == nil || s.EgressProfileID == nil || s.AccessLogEnabled == nil || !*s.AccessLogEnabled {
				t.Fatalf("service = %+v", s)
			}
		}},
		{"disabled port service", legacytest.L4Disabled, func(t *testing.T, s storage.Service) {
			if s.Enabled {
				t.Fatalf("service must stay disabled")
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service, ok := byID[tt.id]
			if !ok {
				t.Fatalf("service %d missing", tt.id)
			}
			if service.State.Legacy == nil || service.State.Legacy.RuleID != tt.id {
				t.Fatalf("legacy origin = %+v", service.State.Legacy)
			}
			tt.check(t, service)
		})
	}
}

func TestConvertToServicesMergesAccessServices(t *testing.T) {
	services, ownership, report := convertDataset(t)
	byID := servicesByID(services)

	relay := byID[legacytest.HTTPAccessRelay]
	if relay.Name != "Jellyfin" || relay.ServiceAgentID != legacytest.AgentEdgeB {
		t.Fatalf("relay service = %+v", relay)
	}
	if relay.Routing.PathMode != storage.ServicePathRelay || relay.Routing.ManagedListenerID != legacytest.ListenerAccessManaged ||
		relay.Routing.RelayListenPort != 7446 || relay.Routing.RelayPublicHost != "edge-b.example.net" {
		t.Fatalf("relay routing = %+v", relay.Routing)
	}
	if !reflect.DeepEqual(relay.Tags, []string{"family"}) {
		t.Fatalf("access service tag must be removed, tags = %+v", relay.Tags)
	}
	if len(relay.State.Probes) != 1 || relay.State.Probes[0].Mode != "http" || relay.State.ClientCheck == nil || !relay.State.ClientCheck.Confirmed ||
		relay.State.PathSummary == "" || relay.State.Legacy.AccessServiceID != legacytest.AccessRelay || relay.CreatedAt != "2026-11-01T00:00:00Z" {
		t.Fatalf("relay state = %+v created=%q", relay.State, relay.CreatedAt)
	}
	if !reflect.DeepEqual(ownership, map[int]int{legacytest.ListenerAccessManaged: legacytest.HTTPAccessRelay}) {
		t.Fatalf("listener ownership = %+v", ownership)
	}

	moving, ok := byID[legacytest.HTTPAccessNewEntry]
	if !ok {
		t.Fatalf("cutover service must use the new entry rule ID")
	}
	cutover := moving.State.Cutover
	if moving.Name != "Move me" || moving.EntryAgentID != legacytest.AgentEdgeB || cutover == nil || cutover.Mode != storage.ServiceCutoverReplace || cutover.Phase != storage.ServiceCutoverPhaseWaiting {
		t.Fatalf("cutover service = %+v cutover = %+v", moving, cutover)
	}
	previous := cutover.Previous
	if previous == nil || previous.EntryID != legacytest.HTTPAccessOldEntry || previous.Config.EntryAgentID != legacytest.AgentEdgeA ||
		previous.EntryToken != "token-http-8" || previous.Config.Entry.FrontendURL != "https://move.example.com" || len(previous.Config.Tags) != 0 {
		t.Fatalf("previous entry = %+v", previous)
	}

	merged := map[string]legacy.Merge{}
	for _, merge := range report.Merged {
		merged[merge.AccessServiceID] = merge
	}
	if merge := merged[legacytest.AccessRelay]; merge.ServiceID != legacytest.HTTPAccessRelay || merge.ManagedListenerID != legacytest.ListenerAccessManaged {
		t.Fatalf("relay merge = %+v", merge)
	}
	if merge := merged[legacytest.AccessCutover]; merge.ServiceID != legacytest.HTTPAccessNewEntry || !merge.Cutover || merge.PreviousEntryID != legacytest.HTTPAccessOldEntry ||
		!reflect.DeepEqual(merge.RuleIDs, []int{legacytest.HTTPAccessNewEntry, legacytest.HTTPAccessOldEntry}) {
		t.Fatalf("cutover merge = %+v", merge)
	}
	skipped := map[string]bool{}
	for _, issue := range report.Skipped {
		skipped[issue.Source] = true
	}
	if !skipped["access_service "+legacytest.AccessDeleting] || !skipped["access_service "+legacytest.AccessOrphan] || len(report.Skipped) != 2 {
		t.Fatalf("skipped = %+v", report.Skipped)
	}
	if len(report.ManagedListeners) != 1 || report.ManagedListeners[0].ServiceID != legacytest.HTTPAccessRelay {
		t.Fatalf("managed listeners = %+v", report.ManagedListeners)
	}
}

func TestConvertToServicesReportsUnmappedValues(t *testing.T) {
	services, _, report := convertDataset(t)
	damaged := servicesByID(services)[legacytest.HTTPDamaged]
	unmapped := damaged.Options.LegacyUnmapped
	for _, field := range []string{"policy_ref", "backend_url", "relay_chain", "missing_relay_listeners", "cors"} {
		if _, ok := unmapped[field]; !ok {
			t.Fatalf("legacy_unmapped missing %q: %+v", field, unmapped)
		}
	}
	if string(unmapped["backend_url"]) != `"http://legacy-backend:8080"` || string(unmapped["missing_relay_listeners"]) != `[99]` {
		t.Fatalf("legacy_unmapped values = %s %s", unmapped["backend_url"], unmapped["missing_relay_listeners"])
	}
	// The malformed policy attachment stays fail-closed and the layers stay
	// verbatim, so runtime behavior does not change.
	if damaged.PolicyRef == nil || damaged.PolicyRef.ID == "" || !strings.Contains(damaged.PolicyRef.ID, "invalid") {
		t.Fatalf("policy ref = %+v", damaged.PolicyRef)
	}
	if !reflect.DeepEqual(damaged.Routing.RelayLayers, [][]int{{12}, {99}}) {
		t.Fatalf("relay layers = %+v", damaged.Routing.RelayLayers)
	}
	fields := map[string]bool{}
	for _, issue := range report.Unmapped {
		if issue.ServiceID != legacytest.HTTPDamaged || issue.Reason == "" || len(issue.Value) == 0 || !json.Valid(issue.Value) {
			t.Fatalf("unmapped issue = %+v", issue)
		}
		fields[issue.Field] = true
	}
	if len(fields) != 5 {
		t.Fatalf("unmapped report fields = %+v", fields)
	}
}

func TestConvertToServicesReassignsDuplicateIDs(t *testing.T) {
	data := legacytest.New()
	l4 := data.L4Rules[0]
	l4.ID = legacytest.HTTPMultiBackend
	services, _, report := legacy.ConvertToServices(data.HTTPRules[:1], []storage.L4RuleRow{l4}, nil, data.RelayListeners)
	if len(services) != 2 || services[0].ID == services[1].ID {
		t.Fatalf("services = %+v", services)
	}
	if len(report.Reassigned) != 1 || report.Reassigned[0].SourceKind != "l4_rule" || report.Reassigned[0].ServiceID != services[1].ID {
		t.Fatalf("reassigned = %+v", report.Reassigned)
	}
}

func TestConvertToServicesIsDeterministic(t *testing.T) {
	first, _, firstReport := convertDataset(t)
	data := legacytest.New()
	// Reverse every input to prove ordering does not leak into the result.
	reverse := func(n int, swap func(i, j int)) {
		for i, j := 0, n-1; i < j; i, j = i+1, j-1 {
			swap(i, j)
		}
	}
	reverse(len(data.HTTPRules), func(i, j int) { data.HTTPRules[i], data.HTTPRules[j] = data.HTTPRules[j], data.HTTPRules[i] })
	reverse(len(data.L4Rules), func(i, j int) { data.L4Rules[i], data.L4Rules[j] = data.L4Rules[j], data.L4Rules[i] })
	reverse(len(data.AccessServices), func(i, j int) {
		data.AccessServices[i], data.AccessServices[j] = data.AccessServices[j], data.AccessServices[i]
	})
	second, _, secondReport := legacy.ConvertToServices(data.HTTPRules, data.L4Rules, data.AccessServices, data.RelayListeners)
	firstJSON, _ := json.Marshal(struct {
		S []storage.Service
		R legacy.Report
	}{first, firstReport})
	secondJSON, _ := json.Marshal(struct {
		S []storage.Service
		R legacy.Report
	}{second, secondReport})
	if string(firstJSON) != string(secondJSON) {
		t.Fatalf("conversion depends on input order")
	}
}
