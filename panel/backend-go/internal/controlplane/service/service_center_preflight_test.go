package service

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

type fakePreflightDNSResolver struct {
	ips      map[string][]net.IPAddr
	cnames   map[string]string
	ipErr    map[string]error
	cnameErr map[string]error
}

func (f fakePreflightDNSResolver) LookupIPAddr(_ context.Context, host string) ([]net.IPAddr, error) {
	if err, ok := f.ipErr[host]; ok {
		return nil, err
	}
	if addrs, ok := f.ips[host]; ok {
		return addrs, nil
	}
	return nil, errors.New("no such host")
}

func (f fakePreflightDNSResolver) LookupCNAME(_ context.Context, host string) (string, error) {
	if err, ok := f.cnameErr[host]; ok {
		return "", err
	}
	if cname, ok := f.cnames[host]; ok {
		return cname, nil
	}
	return host + ".", nil
}

func boolPtr(v bool) *bool { return &v }

func TestServiceCenterPreflightBackendReachabilityAndErrors(t *testing.T) {
	h := newServiceCenterHarness(t)
	h.agents.agents["edge-a"] = AgentSummary{
		ID:           "edge-a",
		Name:         "Edge A",
		Platform:     "windows-amd64",
		Status:       "online",
		LastSeenIPv4: "203.0.113.10",
		Capabilities: []string{serviceSnapshotV2Capability},
	}
	h.agents.agents["home"] = AgentSummary{
		ID:           "home",
		Name:         "Home Box",
		Platform:     "linux-amd64",
		Status:       "online",
		Capabilities: []string{serviceSnapshotV2Capability},
	}

	t.Run("http reachable on service node", func(t *testing.T) {
		h.probes.script["home|http"] = map[string]any{
			"status":           "http_status",
			"http_status_code": 200,
			"latency_ms":       18,
		}
		res, err := h.svc.Preflight(context.Background(), ServicePreflightInput{
			Kind:           storage.ServiceKindWeb,
			EntryAgentID:   "edge-a",
			ServiceAgentID: "home",
			Entry:          storage.ServiceEntryPoint{FrontendURL: "https://media.example.com"},
			Backends:       []storage.ServiceBackend{{URL: "http://127.0.0.1:8096"}},
			CheckBackend:   boolPtr(true),
			CheckDNS:       boolPtr(false),
		})
		if err != nil {
			t.Fatalf("Preflight() error = %v", err)
		}
		if res.Blocking {
			t.Fatalf("preflight must never block saving")
		}
		if res.EntryAgentPlatform != "windows-amd64" {
			t.Fatalf("entry_agent_platform = %q, want windows-amd64", res.EntryAgentPlatform)
		}
		if !strings.Contains(res.FirewallCommand, "New-NetFirewallRule") {
			t.Fatalf("expected Windows firewall command, got %q", res.FirewallCommand)
		}
		if res.Backend == nil || !res.Backend.Reachable || res.Backend.Status != "reachable" || res.Backend.AgentID != "home" || res.Backend.HTTPStatusCode != 200 || res.Backend.LatencyMs != 18 {
			t.Fatalf("backend result = %+v", res.Backend)
		}
		if res.DNS != nil {
			t.Fatalf("DNS check should be skipped when check_dns=false, got %+v", res.DNS)
		}
	})

	t.Run("tcp and tcp_udp port probe", func(t *testing.T) {
		h.probes.script["edge-a|tcp"] = map[string]any{
			"status":     "connected",
			"latency_ms": 9,
		}
		res, err := h.svc.Preflight(context.Background(), ServicePreflightInput{
			Kind:         storage.ServiceKindPort,
			EntryAgentID: "edge-a",
			Entry:        storage.ServiceEntryPoint{Protocol: storage.ServiceProtocolTCPUDP, ListenPort: 25565},
			Backends:     []storage.ServiceBackend{{Host: "10.0.0.5", Port: 25565}},
			CheckBackend: boolPtr(true),
		})
		if err != nil {
			t.Fatalf("Preflight(tcp_udp) error = %v", err)
		}
		if res.Backend == nil || !res.Backend.Reachable || res.Backend.Mode != "tcp" || !strings.Contains(res.Backend.Message, "UDP") {
			t.Fatalf("tcp_udp backend result = %+v", res.Backend)
		}
		if !strings.Contains(res.FirewallCommand, "-Protocol TCP") || !strings.Contains(res.FirewallCommand, "-Protocol UDP") {
			t.Fatalf("tcp_udp firewall command missing TCP/UDP: %q", res.FirewallCommand)
		}
	})

	t.Run("udp returns clear unsupported explanation", func(t *testing.T) {
		res, err := h.svc.Preflight(context.Background(), ServicePreflightInput{
			Kind:         storage.ServiceKindPort,
			EntryAgentID: "edge-a",
			Entry:        storage.ServiceEntryPoint{Protocol: storage.ServiceProtocolUDP, ListenPort: 51820},
			Backends:     []storage.ServiceBackend{{Host: "10.0.0.5", Port: 51820}},
			CheckBackend: boolPtr(true),
		})
		if err != nil {
			t.Fatalf("Preflight(udp) error = %v", err)
		}
		if res.Blocking {
			t.Fatalf("udp preflight must not block saving")
		}
		if res.Backend == nil || res.Backend.Status != "unsupported" || res.Backend.ReasonCode != "udp_connectionless" || res.Backend.Mode != "udp" {
			t.Fatalf("udp backend result = %+v", res.Backend)
		}
	})

	t.Run("failure classifications do not block saving", func(t *testing.T) {
		cases := []struct {
			name       string
			probeErr   string
			wantReason string
			wantTLS    bool
		}{
			{"refused", "dial tcp 127.0.0.1:9000: connect: connection refused", "connection_refused", false},
			{"timeout", "dial tcp 10.0.0.2:8080: i/o timeout", "timeout", false},
			{"dns", "lookup bad.internal: no such host", "dns_failed", false},
			{"tls", "tls: failed to verify certificate: x509: certificate signed by unknown authority", "tls_error", true},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				target := "https://backend-" + tc.name + ".internal:8443"
				h.probes.script["edge-a|http"] = map[string]any{
					"status": "network_error",
					"error":  tc.probeErr,
				}
				res, err := h.svc.Preflight(context.Background(), ServicePreflightInput{
					Kind:         storage.ServiceKindWeb,
					EntryAgentID: "edge-a",
					Entry:        storage.ServiceEntryPoint{FrontendURL: "https://app.example.com"},
					Backends:     []storage.ServiceBackend{{URL: target}},
					CheckBackend: boolPtr(true),
					CheckDNS:     boolPtr(false),
				})
				if err != nil {
					t.Fatalf("Preflight() error = %v", err)
				}
				if res.Blocking {
					t.Fatalf("failed preflight must never block saving")
				}
				if res.Backend == nil || res.Backend.Reachable || res.Backend.Status != "unreachable" || res.Backend.ReasonCode != tc.wantReason {
					t.Fatalf("backend = %+v, want reason %q", res.Backend, tc.wantReason)
				}
				if tc.wantTLS && res.Backend.TLSWarning == "" {
					t.Fatalf("expected tls_warning on tls_error, got %+v", res.Backend)
				}
			})
		}
	})
}

func TestServiceCenterPreflightDNSChecks(t *testing.T) {
	h := newServiceCenterHarness(t)
	h.agents.agents["edge-a"] = AgentSummary{
		ID:           "edge-a",
		Name:         "Edge A",
		Platform:     "linux-amd64",
		Status:       "online",
		LastSeenIPv4: "203.0.113.50",
		DdnsDomain:   "edge-a.ddns.example.net",
		Capabilities: []string{serviceSnapshotV2Capability},
	}
	h.agents.agents["no-ip"] = AgentSummary{
		ID:           "no-ip",
		Name:         "No IP Node",
		Platform:     "linux-amd64",
		Status:       "online",
		Capabilities: []string{serviceSnapshotV2Capability},
	}
	h.svc.dnsResolver = fakePreflightDNSResolver{
		ips: map[string][]net.IPAddr{
			"ok.example.com":       {{IP: net.ParseIP("203.0.113.50")}},
			"cname.example.com":    {{IP: net.ParseIP("198.51.100.7")}},
			"wrong.example.com":    {{IP: net.ParseIP("198.51.100.99")}},
			"unknownip.example.com": {{IP: net.ParseIP("198.51.100.12")}},
		},
		cnames: map[string]string{
			"cname.example.com": "edge-a.ddns.example.net.",
		},
		ipErr: map[string]error{
			"missing.example.com": errors.New("lookup missing.example.com: no such host"),
			"slow.example.com":    context.DeadlineExceeded,
		},
	}

	t.Run("matched by IP", func(t *testing.T) {
		res, err := h.svc.Preflight(context.Background(), ServicePreflightInput{
			Kind:         storage.ServiceKindWeb,
			EntryAgentID: "edge-a",
			Entry:        storage.ServiceEntryPoint{FrontendURL: "https://ok.example.com"},
			CheckBackend: boolPtr(false),
			CheckDNS:     boolPtr(true),
		})
		if err != nil {
			t.Fatal(err)
		}
		if res.DNS == nil || res.DNS.Status != "matched" || len(res.DNS.ResolvedIPs) != 1 || res.DNS.ResolvedIPs[0] != "203.0.113.50" {
			t.Fatalf("dns = %+v", res.DNS)
		}
	})

	t.Run("matched by DDNS CNAME", func(t *testing.T) {
		res, err := h.svc.Preflight(context.Background(), ServicePreflightInput{
			Kind:         storage.ServiceKindWeb,
			EntryAgentID: "edge-a",
			Entry:        storage.ServiceEntryPoint{FrontendURL: "https://cname.example.com"},
			CheckBackend: boolPtr(false),
			CheckDNS:     boolPtr(true),
		})
		if err != nil {
			t.Fatal(err)
		}
		if res.DNS == nil || res.DNS.Status != "matched" || res.DNS.CNAME != "edge-a.ddns.example.net" {
			t.Fatalf("dns = %+v", res.DNS)
		}
	})

	t.Run("mismatch suggests known entry target", func(t *testing.T) {
		res, err := h.svc.Preflight(context.Background(), ServicePreflightInput{
			Kind:         storage.ServiceKindWeb,
			EntryAgentID: "edge-a",
			Entry:        storage.ServiceEntryPoint{FrontendURL: "https://wrong.example.com"},
			CheckBackend: boolPtr(false),
			CheckDNS:     boolPtr(true),
		})
		if err != nil {
			t.Fatal(err)
		}
		if res.DNS == nil || res.DNS.Status != "mismatch" || res.DNS.SuggestedValue != "edge-a.ddns.example.net" || res.DNS.SuggestedType != "CNAME" {
			t.Fatalf("dns = %+v", res.DNS)
		}
	})

	t.Run("unresolved without known entry IP never fabricates IP", func(t *testing.T) {
		res, err := h.svc.Preflight(context.Background(), ServicePreflightInput{
			Kind:         storage.ServiceKindWeb,
			EntryAgentID: "no-ip",
			Entry:        storage.ServiceEntryPoint{FrontendURL: "https://missing.example.com"},
			CheckBackend: boolPtr(false),
			CheckDNS:     boolPtr(true),
		})
		if err != nil {
			t.Fatal(err)
		}
		if res.DNS == nil || res.DNS.Status != "unresolved" || res.DNS.SuggestedValue != "" || len(res.DNS.ExpectedIPs) != 0 {
			t.Fatalf("dns must not fabricate IP: %+v", res.DNS)
		}
	})

	t.Run("entry_ip_unknown when resolved but entry has no IP", func(t *testing.T) {
		res, err := h.svc.Preflight(context.Background(), ServicePreflightInput{
			Kind:         storage.ServiceKindWeb,
			EntryAgentID: "no-ip",
			Entry:        storage.ServiceEntryPoint{FrontendURL: "https://unknownip.example.com"},
			CheckBackend: boolPtr(false),
			CheckDNS:     boolPtr(true),
		})
		if err != nil {
			t.Fatal(err)
		}
		if res.DNS == nil || res.DNS.Status != "entry_ip_unknown" || res.DNS.SuggestedValue != "" || len(res.DNS.ExpectedIPs) != 0 {
			t.Fatalf("dns = %+v", res.DNS)
		}
	})

	t.Run("timeout classified without blocking", func(t *testing.T) {
		res, err := h.svc.Preflight(context.Background(), ServicePreflightInput{
			Kind:         storage.ServiceKindWeb,
			EntryAgentID: "edge-a",
			Entry:        storage.ServiceEntryPoint{FrontendURL: "https://slow.example.com"},
			CheckBackend: boolPtr(false),
			CheckDNS:     boolPtr(true),
		})
		if err != nil {
			t.Fatal(err)
		}
		if res.Blocking || res.DNS == nil || res.DNS.Status != "timeout" {
			t.Fatalf("dns = %+v blocking=%v", res.DNS, res.Blocking)
		}
	})
}

func TestServiceCenterPreflightBackendTrimsIPv6Brackets(t *testing.T) {
	h := newServiceCenterHarness(t)
	h.probes.script["edge-a|tcp"] = map[string]any{
		"status":     "connected",
		"latency_ms": 7,
	}

	t.Run("bracketed IPv6 literal joins cleanly as [::1]:8080", func(t *testing.T) {
		res, err := h.svc.Preflight(context.Background(), ServicePreflightInput{
			Kind:         storage.ServiceKindPort,
			EntryAgentID: "edge-a",
			Entry:        storage.ServiceEntryPoint{Protocol: storage.ServiceProtocolTCP, ListenPort: 8080},
			Backends:     []storage.ServiceBackend{{Host: "[::1]", Port: 8080}},
			CheckBackend: boolPtr(true),
			CheckDNS:     boolPtr(false),
		})
		if err != nil {
			t.Fatalf("Preflight() error = %v", err)
		}
		if res.Backend == nil || res.Backend.Target != "[::1]:8080" || !res.Backend.Reachable || res.Backend.Status != "reachable" {
			t.Fatalf("backend = %+v, want reachable target [::1]:8080", res.Backend)
		}
	})

	t.Run("malformed IPv6 brackets rejected as invalid_target", func(t *testing.T) {
		res, err := h.svc.Preflight(context.Background(), ServicePreflightInput{
			Kind:         storage.ServiceKindPort,
			EntryAgentID: "edge-a",
			Entry:        storage.ServiceEntryPoint{Protocol: storage.ServiceProtocolTCP, ListenPort: 8080},
			Backends:     []storage.ServiceBackend{{Host: "[::1", Port: 8080}},
			CheckBackend: boolPtr(true),
			CheckDNS:     boolPtr(false),
		})
		if err != nil {
			t.Fatalf("Preflight() error = %v", err)
		}
		if res.Backend == nil || res.Backend.ReasonCode != "invalid_target" {
			t.Fatalf("backend = %+v, want invalid_target", res.Backend)
		}
	})
}
