package service

import (
	"context"
	"errors"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"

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
			"ok.example.com":        {{IP: net.ParseIP("203.0.113.50")}},
			"cname.example.com":     {{IP: net.ParseIP("198.51.100.7")}},
			"wrong.example.com":     {{IP: net.ParseIP("198.51.100.99")}},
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
		if res.Backend == nil || res.Backend.Checked || res.Backend.ReasonCode != "invalid_target" {
			t.Fatalf("backend = %+v, want invalid_target", res.Backend)
		}
	})
}

type preflightTargets struct{ calls atomic.Int32 }

func (p *preflightTargets) Probe(ctx context.Context, agent string, payload map[string]any) (map[string]any, string, error) {
	p.calls.Add(1)
	switch payload["target_url"] {
	case "https://a":
		return map[string]any{"status": "http_status", "http_status_code": 200}, "", nil
	case "https://b":
		return map[string]any{"status": "http_status", "http_status_code": 503}, "", nil
	case "https://c":
		return nil, "", context.DeadlineExceeded
	case "https://auth":
		return map[string]any{"status": "http_status", "http_status_code": 401}, "", nil
	}
	return map[string]any{"status": "http_status"}, "", nil
}

func TestServiceCenterPreflightPerTarget(t *testing.T) {
	h := newServiceCenterHarness(t)
	p := &preflightTargets{}
	h.svc.probes = p
	input := ServicePreflightInput{Kind: "web", EntryAgentID: "edge-a", ServiceAgentID: "home", ExpectedHTTPStatus: 200, Backends: []storage.ServiceBackend{{URL: "https://a"}, {URL: "https://b"}, {URL: "https://c"}, {URL: "https://auth"}, {URL: "https://missing"}, {Kind: "plugin_provider"}}}
	res, err := h.svc.Preflight(context.Background(), input)
	if err != nil || len(res.Backends) != 6 || res.Backend == nil || res.Backend.HTTPStatusCode != 200 {
		t.Fatalf("preflight %#v %v", res, err)
	}
	for i, r := range res.Backends {
		if r.Index != i || r.AgentID != "home" || r.CheckedAt == "" {
			t.Fatalf("metadata[%d] %#v", i, r)
		}
	}
	rows := res.Backends
	if !rows[0].Checked || !rows[1].Checked || !rows[2].Checked || rows[4].Checked || rows[5].Checked {
		t.Fatalf("unexpected probe coverage %#v", rows)
	}
	if !rows[0].Reachable || !*rows[0].Healthy || !rows[1].Reachable || *rows[1].Healthy || rows[1].HTTPStatusCode != 503 || rows[2].ReasonCode != "timeout" || rows[2].Healthy != nil || rows[4].Reachable || rows[5].ReasonCode != "plugin_backend" {
		t.Fatalf("coverage %#v", rows)
	}
	idx := 3
	input.BackendIndex = &idx
	input.ExpectedHTTPStatus = 401
	input.Routing.PathMode = "direct"
	res, err = h.svc.Preflight(context.Background(), input)
	if err != nil || len(res.Backends) != 1 || res.Backend.Index != 3 || res.Backend.AgentID != "edge-a" || !*res.Backend.Healthy || p.calls.Load() != 6 {
		t.Fatalf("retry %#v %v", res, err)
	}
	input.ExpectedHTTPStatus = 0
	res, err = h.svc.Preflight(context.Background(), input)
	if err != nil || res.Backend.Healthy != nil || res.Backend.HTTPStatusCode != 401 {
		t.Fatalf("network fact %#v %v", res, err)
	}
	input.ExpectedHTTPStatus = 700
	if _, err = h.svc.Preflight(context.Background(), input); err == nil {
		t.Fatal("invalid HTTP status accepted")
	}
	input.ExpectedHTTPStatus = 0
	idx = 6
	if _, err = h.svc.Preflight(context.Background(), input); err == nil {
		t.Fatal("out-of-range backend accepted")
	}
	idx = 0
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	res, err = h.svc.Preflight(ctx, input)
	if err == nil && (res.Backend.Checked || res.Backend.Reachable || res.Backend.ReasonCode != "cancelled") {
		t.Fatalf("cancelled result %#v", res)
	}
	h.setOffline("edge-a", true)
	res, err = h.svc.Preflight(context.Background(), input)
	if err != nil || res.Backend.Checked || res.Backend.Reachable || res.Backend.ReasonCode != "agent_offline" || p.calls.Load() != 7 {
		t.Fatalf("offline %#v %v", res, err)
	}
}

func TestServiceCenterPreflightPortTargets(t *testing.T) {
	h := newServiceCenterHarness(t)
	input := ServicePreflightInput{Kind: "port", EntryAgentID: "edge-a", Entry: storage.ServiceEntryPoint{Protocol: "udp"}, Backends: []storage.ServiceBackend{{Host: "[::1]", Port: 443}, {Host: "test", Port: 53}}}
	res, err := h.svc.Preflight(context.Background(), input)
	if err != nil || len(res.Backends) != 2 || res.Backends[0].Checked || res.Backends[1].Checked || res.Backends[0].Target != "[::1]:443" || res.Backends[1].Target != "test:53" || res.Backends[1].ReasonCode != "udp_connectionless" || len(h.probes.calls) != 0 {
		t.Fatalf("UDP %#v %v", res, err)
	}
	input.Entry.ListenMode = "proxy"
	input.Backends = nil
	res, err = h.svc.Preflight(context.Background(), input)
	if err != nil || len(res.Backends) != 1 || res.Backend.Checked || res.Backend.ReasonCode != "proxy_mode" || len(h.probes.calls) != 0 {
		t.Fatalf("proxy %#v %v", res, err)
	}
}

type preflightBlockingProbe struct{ calls atomic.Int32 }

func (p *preflightBlockingProbe) Probe(ctx context.Context, _ string, _ map[string]any) (map[string]any, string, error) {
	p.calls.Add(1)
	<-ctx.Done()
	return nil, "", ctx.Err()
}

func TestServiceCenterPreflightDeadlineCoverage(t *testing.T) {
	h := newServiceCenterHarness(t)
	p := &preflightBlockingProbe{}
	h.svc.probes = p
	facts, err := h.svc.loadFacts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	input := ServicePreflightInput{Backends: make([]storage.ServiceBackend, servicePreflightParallelism+2)}
	for i := range input.Backends {
		input.Backends[i].URL = "https://slow"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	rows := h.svc.preflightBackends(ctx, facts, "web", "edge-a", "edge-a", input)
	checked := 0
	for _, row := range rows {
		if row.Checked && row.ReasonCode == "timeout" {
			checked++
		} else if row.Checked || row.ReasonCode != "not_started" || row.Status != "untested" {
			t.Fatalf("unexpected row after deadline: %+v", row)
		}
	}
	if checked == 0 || checked > servicePreflightParallelism || checked != int(p.calls.Load()) || len(rows) != len(input.Backends) {
		t.Fatalf("checked=%d calls=%d rows=%+v", checked, p.calls.Load(), rows)
	}
}
