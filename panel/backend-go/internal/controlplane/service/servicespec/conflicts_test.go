package servicespec

import (
	"errors"
	"strings"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func web(id int, agentID, frontendURL string) storage.Service {
	service := webService()
	service.ID = id
	service.EntryAgentID = agentID
	service.Entry.FrontendURL = frontendURL
	return service
}

func port(id int, agentID, protocol, mode string, listenPort int) storage.Service {
	service := portService()
	service.ID = id
	service.EntryAgentID = agentID
	service.Entry = storage.ServiceEntryPoint{Protocol: protocol, ListenMode: mode, ListenHost: "0.0.0.0", ListenPort: listenPort}
	if mode == "proxy" {
		service.Backends = nil
	}
	return service
}

func sni(id int, hosts []string, sniDefault bool) storage.Service {
	service := port(id, "edge-a", "tcp", "tls_sni", 8443)
	service.Entry.SNIHosts = hosts
	service.Entry.SNIDefault = sniDefault
	return service
}

func expectConflict(t *testing.T, err error, contains string) {
	t.Helper()
	var conflict *ConflictError
	if !errors.Is(err, ErrConflict) || !errors.As(err, &conflict) || !strings.Contains(conflict.Message, contains) {
		t.Fatalf("err = %v, want conflict containing %q", err, contains)
	}
}

func TestCheckConflicts(t *testing.T) {
	listener := storage.RelayListenerRow{ID: 9, AgentID: "edge-a", BindHostsJSON: `["0.0.0.0"]`, ListenHost: "0.0.0.0", ListenPort: 7443, Enabled: true, TransportMode: "tls_tcp"}
	withRange := port(31, "edge-a", "tcp", "tcp", 30000)
	withRange.Entry.ListenPortEnd = 30010
	redirect := web(41, "edge-a", "https://media.example.com")
	redirect.Entry.RedirectHTTPToHTTPS = true
	disabledHTTPS := web(43, "edge-a", "https://other.example.com:2222")
	disabledHTTPS.Enabled = false

	tests := []struct {
		name      string
		candidate storage.Service
		others    []storage.Service
		contains  string
	}{
		{"same frontend binding", web(2, "edge-a", "https://MEDIA.example.com/"), []storage.Service{web(1, "edge-a", "https://media.example.com")}, "service #1"},
		{"redirect binding vs http frontend", redirect, []storage.Service{web(1, "edge-a", "http://media.example.com")}, "redirect_http_to_https"},
		{"https on port 80 vs redirect", web(42, "edge-a", "https://x.example.com:80"), []storage.Service{redirect}, "port 80"},
		{"overlapping port range", port(32, "edge-a", "tcp", "tcp", 30005), []storage.Service{withRange}, "service #31"},
		{"overlapping SNI hosts", sni(52, []string{"a.example.com"}, false), []storage.Service{sni(51, []string{"A.example.com", "b.example.com"}, false)}, "conflicting SNI route"},
		{"two SNI defaults", sni(52, nil, true), []storage.Service{sni(51, nil, true)}, "conflicting SNI route"},
		{"udp proxy needs tcp proxy", port(62, "edge-a", "udp", "proxy", 1080), nil, "TCP SOCKS5 proxy"},
		{"port service vs https ingress", port(71, "edge-a", "tcp", "tcp", 443), []storage.Service{web(70, "edge-a", "https://media.example.com")}, "HTTP https ingress"},
		{"http and https share a port", web(73, "edge-a", "http://a.example.com:8443"), []storage.Service{web(72, "edge-a", "https://b.example.com:8443")}, "HTTP https ingress"},
		{"port service vs relay listener", port(81, "edge-a", "tcp", "tcp", 7443), nil, "relay listener 9"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expectConflict(t, CheckConflicts(tt.candidate, tt.others, []storage.RelayListenerRow{listener}), tt.contains)
		})
	}

	allowed := []struct {
		name      string
		candidate storage.Service
		others    []storage.Service
	}{
		{"same frontend on another agent", web(2, "edge-b", "https://media.example.com"), []storage.Service{web(1, "edge-a", "https://media.example.com")}},
		{"different path", web(2, "edge-a", "https://media.example.com/b"), []storage.Service{web(1, "edge-a", "https://media.example.com/a")}},
		{"update of itself", web(1, "edge-a", "https://media.example.com"), []storage.Service{web(1, "edge-a", "https://media.example.com")}},
		{"tcp and udp on one port", port(32, "edge-a", "udp", "tcp", 30005), []storage.Service{withRange}},
		{"disjoint SNI hosts", sni(52, []string{"c.example.com"}, false), []storage.Service{sni(51, []string{"a.example.com"}, true)}},
		{"paired udp proxy", port(62, "edge-a", "udp", "proxy", 1080), []storage.Service{port(61, "edge-a", "tcp", "proxy", 1080)}},
		{"disabled entries hold no listener claim", port(82, "edge-a", "tcp", "tcp", 2222), []storage.Service{disabledHTTPS}},
	}
	for _, tt := range allowed {
		t.Run(tt.name, func(t *testing.T) {
			if err := CheckConflicts(tt.candidate, tt.others, []storage.RelayListenerRow{listener}); err != nil {
				t.Fatalf("unexpected conflict: %v", err)
			}
		})
	}
}

func TestCheckConflictsIncludesCutoverPreviousEntry(t *testing.T) {
	moving := web(10, "edge-b", "https://move.example.com")
	moving.State.Cutover = &storage.ServiceCutover{Mode: storage.ServiceCutoverReplace, Previous: &storage.ServiceCutoverEntry{
		EntryID: 8, Config: web(0, "edge-a", "https://move.example.com"),
	}}
	expectConflict(t, CheckConflicts(web(11, "edge-a", "https://move.example.com"), []storage.Service{moving}, nil), "service #10")
}

func TestValidateUDPProxyPairs(t *testing.T) {
	if err := ValidateUDPProxyPairs([]storage.Service{port(61, "edge-a", "tcp", "proxy", 1080), port(62, "edge-a", "udp", "proxy", 1080)}); err != nil {
		t.Fatal(err)
	}
	expectConflict(t, ValidateUDPProxyPairs([]storage.Service{port(62, "edge-a", "udp", "proxy", 1080)}), "service #62")
}

func TestValidateReferences(t *testing.T) {
	catalog := Catalog{
		AgentIDs: []string{"edge-a", "edge-b"},
		RelayListeners: []storage.RelayListenerRow{
			{ID: 1, AgentID: "edge-b", Enabled: true},
			{ID: 2, AgentID: "edge-b", Enabled: false},
			{ID: 3, AgentID: "gone", Enabled: true},
		},
		EgressProfiles: []storage.EgressProfileRow{
			{ID: 1, Type: "socks", Enabled: true},
			{ID: 2, Type: "http", Enabled: true},
			{ID: 3, Type: "socks", Enabled: false},
			{ID: 4, Type: "wireguard", Enabled: true},
		},
	}
	tests := []struct {
		name     string
		mutate   func(*storage.Service)
		field    string
		contains string
	}{
		{"unknown entry agent", func(s *storage.Service) { s.EntryAgentID = "nope" }, "entry_agent_id", "does not exist"},
		{"unknown service agent", func(s *storage.Service) { s.ServiceAgentID = "nope" }, "service_agent_id", "does not exist"},
		{"missing listener", func(s *storage.Service) {
			s.Routing = storage.ServiceRouting{PathMode: "custom", RelayLayers: [][]int{{99}}}
		}, "routing.relay_layers", "not found: 99"},
		{"disabled listener", func(s *storage.Service) {
			s.Routing = storage.ServiceRouting{PathMode: "custom", RelayLayers: [][]int{{2}}}
		}, "routing.relay_layers", "disabled: 2"},
		{"listener on unknown agent", func(s *storage.Service) {
			s.Routing = storage.ServiceRouting{PathMode: "custom", RelayLayers: [][]int{{3}}}
		}, "routing.relay_layers", "unknown agent: 3"},
		{"missing managed listener", func(s *storage.Service) { s.Routing = storage.ServiceRouting{PathMode: "relay", ManagedListenerID: 98} }, "routing.relay_layers", "not found: 98"},
		{"missing egress", func(s *storage.Service) { s.EgressProfileID = intPtr(9) }, "egress_profile_id", "does not exist"},
		{"disabled egress", func(s *storage.Service) { s.EgressProfileID = intPtr(3) }, "egress_profile_id", "disabled"},
		{"unsupported egress", func(s *storage.Service) { s.EgressProfileID = intPtr(4) }, "egress_profile_id", "does not support"},
		{"udp with http egress", func(s *storage.Service) {
			*s = portService()
			s.Entry.Protocol = "udp"
			s.EgressProfileID = intPtr(2)
		}, "egress_profile_id", "UDP services cannot use HTTP"},
		{"tcp_udp with http egress", func(s *storage.Service) {
			*s = portService()
			s.Entry.Protocol = storage.ServiceProtocolTCPUDP
			s.EgressProfileID = intPtr(2)
		}, "egress_profile_id", "UDP services cannot use HTTP"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service := webService()
			tt.mutate(&service)
			expectField(t, ValidateReferences(service, catalog), tt.field, tt.contains)
		})
	}
	service := webService()
	service.ServiceAgentID = "edge-b"
	service.Routing = storage.ServiceRouting{PathMode: "relay", ManagedListenerID: 1}
	service.EgressProfileID = intPtr(2)
	if err := ValidateReferences(service, catalog); err != nil {
		t.Fatalf("valid references: %v", err)
	}
}

func TestCheckConflictsTCPUDPBidirectional(t *testing.T) {
	existingTCP := port(1, "edge-a", "tcp", "tcp", 5000)
	existingUDP := port(2, "edge-a", "udp", "tcp", 6000)
	existingDual := port(3, "edge-a", storage.ServiceProtocolTCPUDP, "tcp", 7000)
	existingDual.Entry.ListenPortEnd = 7010
	existingDual.State.SecondaryEntryID = 4

	others := []storage.Service{existingTCP, existingUDP, existingDual}

	// Candidate tcp_udp colliding with existing TCP port.
	candTCP := port(10, "edge-a", storage.ServiceProtocolTCPUDP, "tcp", 5000)
	expectConflict(t, CheckConflicts(candTCP, others, nil), "tcp:0.0.0.0:5000")

	// Candidate tcp_udp colliding with existing UDP port.
	candUDP := port(11, "edge-a", storage.ServiceProtocolTCPUDP, "tcp", 6000)
	expectConflict(t, CheckConflicts(candUDP, others, nil), "udp:0.0.0.0:6000")

	// Existing tcp_udp blocks new TCP in its range.
	newTCP := port(12, "edge-a", "tcp", "tcp", 7005)
	expectConflict(t, CheckConflicts(newTCP, others, nil), "conflicts with service #3")

	// Existing tcp_udp blocks new UDP in its range.
	newUDP := port(13, "edge-a", "udp", "tcp", 7005)
	expectConflict(t, CheckConflicts(newUDP, others, nil), "conflicts with service #3")

	// Candidate tcp_udp on port 8443 collides with QUIC (UDP) relay listener.
	quicListener := storage.RelayListenerRow{
		ID: 99, AgentID: "edge-a", Enabled: true, ListenHost: "0.0.0.0", ListenPort: 8443, TransportMode: "quic",
	}
	candQuic := port(14, "edge-a", storage.ServiceProtocolTCPUDP, "tcp", 8443)
	expectConflict(t, CheckConflicts(candQuic, others, []storage.RelayListenerRow{quicListener}), "relay listener 99")

	// Non-overlapping tcp_udp succeeds.
	okDual := port(15, "edge-a", storage.ServiceProtocolTCPUDP, "tcp", 9000)
	if err := CheckConflicts(okDual, others, []storage.RelayListenerRow{quicListener}); err != nil {
		t.Fatalf("non-overlapping tcp_udp failed conflict check: %v", err)
	}
}

func TestEntryOwnersMatchesCompiledRows(t *testing.T) {
	w := web(1, "edge-a", "https://one.example.com")
	dual := port(2, "edge-a", storage.ServiceProtocolTCPUDP, "tcp", 7000)
	dual.State.SecondaryEntryID = 12
	movingDual := port(3, "edge-b", storage.ServiceProtocolTCPUDP, "tcp", 7100)
	movingDual.State.SecondaryEntryID = 13
	prevCfg := port(0, "edge-a", storage.ServiceProtocolTCPUDP, "tcp", 7100)
	prevCfg.Kind = "" // inherit kind from parent service
	movingDual.State.Cutover = &storage.ServiceCutover{
		Mode: storage.ServiceCutoverReplace,
		Previous: &storage.ServiceCutoverEntry{
			EntryID:          23,
			SecondaryEntryID: 33,
			Config:           prevCfg,
		},
	}
	deleting := web(4, "edge-a", "https://gone.example.com")
	deleting.State.Deletion = &storage.ServiceDeletion{Pending: true}

	services := []storage.Service{w, dual, movingDual, deleting}
	rows, err := storage.CompileServicesRows(services)
	if err != nil {
		t.Fatalf("CompileServicesRows() error = %v", err)
	}
	got := entryOwners(services, rows)

	want := map[string]int{}
	for _, svc := range services {
		compiled, err := storage.CompileServiceRows(svc)
		if err != nil {
			t.Fatalf("CompileServiceRows(%d) error = %v", svc.ID, err)
		}
		for _, row := range compiled.HTTPRules {
			want[entryKey(row.AgentID, row.ID)] = svc.ID
		}
		for _, row := range compiled.L4Rules {
			want[entryKey(row.AgentID, row.ID)] = svc.ID
		}
	}
	if len(got) != len(want) {
		t.Fatalf("entryOwners len = %d (%v), want %d (%v)", len(got), got, len(want), want)
	}
	for key, owner := range want {
		if got[key] != owner {
			t.Fatalf("entryOwners[%q] = %d, want %d", key, got[key], owner)
		}
	}

	// Conflict against cutover previous tcp_udp UDP slot reports owning service #3.
	udpCollision := port(50, "edge-a", "udp", "tcp", 7100)
	expectConflict(t, CheckConflicts(udpCollision, services, nil), "service #3")
}
