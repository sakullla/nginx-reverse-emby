package servicespec

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func webService() storage.Service {
	return storage.Service{
		ID: 1, Kind: storage.ServiceKindWeb, EntryAgentID: "edge-a", Enabled: true,
		Entry:    storage.ServiceEntryPoint{FrontendURL: "https://media.example.com"},
		Backends: []storage.ServiceBackend{{URL: "http://127.0.0.1:8096"}},
		Options:  NewWebOptions(),
		Routing:  storage.ServiceRouting{PathMode: storage.ServicePathDirect},
	}
}

func portService() storage.Service {
	return storage.Service{
		ID: 2, Kind: storage.ServiceKindPort, EntryAgentID: "edge-a", Enabled: true,
		Entry:    storage.ServiceEntryPoint{Protocol: "tcp", ListenPort: 2222},
		Backends: []storage.ServiceBackend{{Host: "10.0.0.4", Port: 22}},
		Routing:  storage.ServiceRouting{PathMode: storage.ServicePathDirect},
	}
}

func intPtr(value int) *int    { return &value }
func boolPtr(value bool) *bool { return &value }

func expectField(t *testing.T, err error, field, contains string) {
	t.Helper()
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("err = %v, want ErrInvalid", err)
	}
	for _, fieldErr := range FieldErrors(err) {
		if fieldErr.Field == field && strings.Contains(fieldErr.Message, contains) {
			return
		}
	}
	t.Fatalf("field errors = %+v, want %s containing %q", FieldErrors(err), field, contains)
}

func TestNormalizePortConstraints(t *testing.T) {
	tests := []struct {
		name     string
		mutate   func(*storage.Service)
		field    string
		contains string
	}{
		{"port range above 1000 ports", func(s *storage.Service) { s.Entry.ListenPort, s.Entry.ListenPortEnd = 10000, 11000 }, "entry.listen_port_end", "cannot exceed 1000"},
		{"port range end before start", func(s *storage.Service) { s.Entry.ListenPort, s.Entry.ListenPortEnd = 2000, 1999 }, "entry.listen_port_end", "greater than or equal"},
		{"missing listen port", func(s *storage.Service) { s.Entry.ListenPort = 0 }, "entry.listen_port", "valid port"},
		{"listen port above 65535", func(s *storage.Service) { s.Entry.ListenPort = 70000 }, "entry.listen_port", "valid port"},
		{"bad protocol", func(s *storage.Service) { s.Entry.Protocol = "sctp" }, "entry.protocol", "tcp, udp, or tcp_udp"},
		{"bad listen mode", func(s *storage.Service) { s.Entry.ListenMode = "http" }, "entry.listen_mode", "tcp, proxy, or tls_sni"},
		{"tls_sni only on tcp", func(s *storage.Service) {
			s.Entry.Protocol, s.Entry.ListenMode, s.Entry.SNIHosts = "udp", "tls_sni", []string{"a.example.com"}
		}, "entry.listen_mode", "requires protocol tcp"},
		{"tls_sni rejects tcp_udp", func(s *storage.Service) {
			s.Entry.Protocol, s.Entry.ListenMode, s.Entry.SNIHosts = "tcp_udp", "tls_sni", []string{"a.example.com"}
		}, "entry.listen_mode", "requires protocol tcp"},
		{"proxy rejects tcp_udp", func(s *storage.Service) {
			s.Entry.Protocol, s.Entry.ListenMode = "tcp_udp", "proxy"
		}, "entry.protocol", "proxy does not support protocol tcp_udp"},
		{"tls_sni requires a route", func(s *storage.Service) { s.Entry.ListenMode = "tls_sni" }, "entry.sni_hosts", "at least one"},
		{"tls_sni rejects IP hosts", func(s *storage.Service) {
			s.Entry.ListenMode, s.Entry.SNIHosts = "tls_sni", []string{"10.0.0.1"}
		}, "entry.sni_hosts", "IP address"},
		{"tls_sni rejects inner wildcard", func(s *storage.Service) {
			s.Entry.ListenMode, s.Entry.SNIHosts = "tls_sni", []string{"a.*.example.com"}
		}, "entry.sni_hosts", "must start with '*.'"},
		{"tls_sni has no port range", func(s *storage.Service) {
			s.Entry.ListenMode, s.Entry.SNIDefault, s.Entry.ListenPortEnd = "tls_sni", true, 2300
		}, "entry.listen_port_end", "tls_sni does not support port ranges"},
		{"proxy has no port range", func(s *storage.Service) { s.Entry.ListenMode, s.Entry.ListenPortEnd = "proxy", 2300 }, "entry.listen_port_end", "proxy does not support port ranges"},
		{"backend port mode", func(s *storage.Service) { s.Entry.ListenPortEnd, s.Entry.BackendPortMode = 2300, "spread" }, "entry.backend_port_mode", "offset or fixed"},
		{"offset overflow", func(s *storage.Service) {
			s.Entry.ListenPortEnd = 2300
			s.Backends = []storage.ServiceBackend{{Host: "10.0.0.4", Port: 65500}}
		}, "backends[0].port", "exceeds 65535"},
		{"backend requires host and port", func(s *storage.Service) { s.Backends = []storage.ServiceBackend{{Host: "db", Port: 0}} }, "backends[0].port", "between 1 and 65535"},
		{"backend uses url", func(s *storage.Service) { s.Backends = []storage.ServiceBackend{{URL: "http://x"}} }, "backends[0]", "host and port"},
		{"at least one backend", func(s *storage.Service) { s.Backends = nil }, "backends", "at least one"},
		{"PROXY protocol trusted peers", func(s *storage.Service) {
			s.Options.Tuning = &storage.L4Tuning{ProxyProtocol: storage.L4ProxyProtocolTuning{Decode: true, TrustedPeers: []string{"not-a-cidr"}}}
		}, "options.tuning.proxy_protocol.trusted_peers", "invalid"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service := portService()
			tt.mutate(&service)
			_, err := Normalize(service, nil)
			expectField(t, err, tt.field, tt.contains)
		})
	}
}

func TestNormalizePortCanonicalizes(t *testing.T) {
	service := portService()
	service.Entry.Protocol = "TCP"
	service.Entry.ListenPortEnd = 3221 // exactly 1000 ports
	service.Options.Tuning = &storage.L4Tuning{ProxyProtocol: storage.L4ProxyProtocolTuning{Decode: true, Send: true, TrustedPeers: []string{"10.1.2.3/8", "192.168.1.1", "10.0.0.0/8"}}}
	service.Routing = storage.ServiceRouting{PathMode: storage.ServicePathCustom, RelayLayers: [][]int{{3}}, RelayObfs: true}
	normalized, err := Normalize(service, nil)
	if err != nil {
		t.Fatal(err)
	}
	if normalized.Entry.Protocol != "tcp" || normalized.Entry.ListenHost != "0.0.0.0" || normalized.Entry.ListenMode != "tcp" || normalized.Entry.BackendPortMode != "offset" {
		t.Fatalf("entry = %+v", normalized.Entry)
	}
	if normalized.Name != "TCP 2222-3221" || normalized.LoadBalancing.Strategy != "adaptive" {
		t.Fatalf("name/lb = %q %+v", normalized.Name, normalized.LoadBalancing)
	}
	if got := normalized.Options.Tuning.ProxyProtocol.TrustedPeers; !reflect.DeepEqual(got, []string{"10.0.0.0/8", "192.168.1.1/32"}) {
		t.Fatalf("trusted peers = %v", got)
	}
	if !normalized.Routing.RelayObfs {
		t.Fatalf("tcp relay keeps obfs")
	}

	udp := portService()
	udp.Entry.Protocol = "udp"
	udp.Options.Tuning = &storage.L4Tuning{ProxyProtocol: storage.L4ProxyProtocolTuning{Decode: true}}
	udp.Routing = storage.ServiceRouting{PathMode: storage.ServicePathCustom, RelayLayers: [][]int{{3}}, RelayObfs: true}
	normalized, err = Normalize(udp, nil)
	if err != nil {
		t.Fatal(err)
	}
	if normalized.Options.Tuning != nil || normalized.Routing.RelayObfs {
		t.Fatalf("udp clears PROXY protocol and relay obfs: %+v %+v", normalized.Options.Tuning, normalized.Routing)
	}

	same := portService()
	same.Entry.ListenPortEnd = same.Entry.ListenPort
	same.Entry.BackendPortMode = "fixed"
	if normalized, err = Normalize(same, nil); err != nil || normalized.Entry.ListenPortEnd != 0 || normalized.Entry.BackendPortMode != "" {
		t.Fatalf("single port = %+v err=%v", normalized.Entry, err)
	}

	dual := portService()
	dual.Entry.Protocol = "TCP_UDP"
	dual.Entry.ListenPort = 8000
	dual.Entry.ListenPortEnd = 8010
	dualNormalized, err := Normalize(dual, nil)
	if err != nil {
		t.Fatalf("Normalize(tcp_udp) error = %v", err)
	}
	if dualNormalized.Entry.Protocol != storage.ServiceProtocolTCPUDP || dualNormalized.Name != "TCP+UDP 8000-8010" || dualNormalized.Entry.BackendPortMode != "offset" {
		t.Fatalf("dual normalized = %+v", dualNormalized)
	}
}

func TestNormalizeProxyEntry(t *testing.T) {
	service := portService()
	service.Entry.ListenMode = "proxy"
	service.Entry.ProxyEntryAuth = &storage.L4ProxyEntryAuth{Enabled: true, Username: " user ", Password: "pw"}
	normalized, err := Normalize(service, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(normalized.Backends) != 0 || normalized.Entry.ProxyEntryAuth == nil || normalized.Entry.ProxyEntryAuth.Username != "user" {
		t.Fatalf("proxy entry = %+v backends=%+v", normalized.Entry, normalized.Backends)
	}
	update := normalized
	update.Entry.ProxyEntryAuth = &storage.L4ProxyEntryAuth{Enabled: true, Username: "user"}
	updated, err := Normalize(update, &normalized)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Entry.ProxyEntryAuth.Password != "pw" {
		t.Fatalf("omitted password must keep the stored one: %+v", updated.Entry.ProxyEntryAuth)
	}
	plain := portService()
	plain.Entry.ProxyEntryAuth = &storage.L4ProxyEntryAuth{Enabled: true, Username: "u"}
	if normalized, err = Normalize(plain, nil); err != nil || normalized.Entry.ProxyEntryAuth != nil {
		t.Fatalf("non-proxy entries drop proxy auth: %+v err=%v", normalized.Entry, err)
	}
}

func TestNormalizeWebConstraints(t *testing.T) {
	tests := []struct {
		name     string
		mutate   func(*storage.Service)
		field    string
		contains string
	}{
		{"frontend url", func(s *storage.Service) { s.Entry.FrontendURL = "ftp://x" }, "entry.frontend_url", "http/https"},
		{"redirect only on https", func(s *storage.Service) {
			s.Entry.FrontendURL, s.Entry.RedirectHTTPToHTTPS = "http://media.example.com", true
		}, "entry.redirect_http_to_https", "only supported for https"},
		{"redirect not on port 80", func(s *storage.Service) {
			s.Entry.FrontendURL, s.Entry.RedirectHTTPToHTTPS = "https://media.example.com:80", true
		}, "entry.redirect_http_to_https", "port 80"},
		{"redirect status", func(s *storage.Service) {
			s.Entry.RedirectHTTPToHTTPS, s.Entry.RedirectHTTPStatus = true, 302
		}, "entry.redirect_http_status", "301 or 308"},
		{"http3 only on https", func(s *storage.Service) {
			s.Entry.FrontendURL, s.Entry.HTTP3Enabled = "http://media.example.com", boolPtr(true)
		}, "entry.http3_enabled", "only supported for https"},
		{"backend url", func(s *storage.Service) { s.Backends = []storage.ServiceBackend{{URL: "not a url"}} }, "backends[0].url", "valid http/https"},
		{"backend host/port", func(s *storage.Service) { s.Backends = []storage.ServiceBackend{{Host: "x", Port: 1}} }, "backends[0]", "url or plugin_provider"},
		{"at least one backend", func(s *storage.Service) { s.Backends = []storage.ServiceBackend{{URL: " "}} }, "backends", "at least one"},
		{"plugin provider reference", func(s *storage.Service) { s.Backends = []storage.ServiceBackend{{Kind: "plugin_provider"}} }, "backends", "plugin_provider"},
		{"timeouts ceiling", func(s *storage.Service) { s.Options.Timeouts = &storage.HTTPTimeouts{DialMs: MaxHTTPTimeoutMs + 1} }, "options.timeouts", "between 0 and 3600000"},
		{"response header name", func(s *storage.Service) {
			s.Options.ResponseHeaders = []storage.HTTPResponseHeader{{Name: "Bad Header", Value: "x"}}
		}, "options.response_headers", "invalid"},
		{"security headers frame options", func(s *storage.Service) {
			s.Options.SecurityHeaders = &storage.HTTPSecurityHeaders{XFrameOptions: "ALLOW"}
		}, "options.security_headers", "DENY or SAMEORIGIN"},
		{"cors credentials wildcard", func(s *storage.Service) {
			s.Options.CORS = &storage.HTTPCORSConfig{Enabled: true, AllowCredentials: true, AllowOrigins: []string{"*"}}
		}, "options.cors", "wildcard"},
		{"upstream tls server name", func(s *storage.Service) {
			s.Options.UpstreamTLS = &storage.HTTPUpstreamTLS{ServerName: "https://x"}
		}, "options.upstream_tls", "hostname"},
		{"trusted proxy ranges", func(s *storage.Service) { s.Options.TrustedProxyRanges = []string{"300.1.1.1"} }, "options.trusted_proxy_ranges", "invalid"},
		{"basic auth hash", func(s *storage.Service) {
			s.Options.BasicAuth = &storage.HTTPBasicAuth{Enabled: true, Users: []storage.HTTPBasicAuthUser{{Username: "a", PasswordHash: "plain"}}}
		}, "options.basic_auth", "invalid password hash"},
		{"basic auth needs a user", func(s *storage.Service) { s.Options.BasicAuth = &storage.HTTPBasicAuth{Enabled: true} }, "options.basic_auth", "at least one user"},
		{"kind", func(s *storage.Service) { s.Kind = "dns" }, "kind", "web or port"},
		{"entry agent", func(s *storage.Service) { s.EntryAgentID = " " }, "entry_agent_id", "required"},
		{"egress profile id", func(s *storage.Service) { s.EgressProfileID = intPtr(-1) }, "egress_profile_id", "non-negative"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service := webService()
			tt.mutate(&service)
			_, err := Normalize(service, nil)
			expectField(t, err, tt.field, tt.contains)
		})
	}
}

func TestNormalizeWebCanonicalizes(t *testing.T) {
	service := webService()
	service.Entry.RedirectHTTPToHTTPS = true
	service.Entry.HTTP3Enabled = boolPtr(true)
	service.Entry.ListenPort = 99 // port-only fields are dropped
	service.Backends = []storage.ServiceBackend{{URL: " http://10.0.0.2 "}, {URL: ""}, {Kind: "url", URL: "http://10.0.0.3"}}
	service.Options.SecurityHeaders = &storage.HTTPSecurityHeaders{HSTS: true}
	service.Options.Timeouts = &storage.HTTPTimeouts{}
	service.Options.Tuning = &storage.L4Tuning{ProxyProtocol: storage.L4ProxyProtocolTuning{Decode: true}}
	service.LoadBalancing.Strategy = "ROUND_ROBIN"
	normalized, err := Normalize(service, nil)
	if err != nil {
		t.Fatal(err)
	}
	if normalized.Entry.RedirectHTTPStatus != 301 || normalized.Entry.ListenPort != 0 || normalized.Entry.HTTP3Enabled == nil {
		t.Fatalf("entry = %+v", normalized.Entry)
	}
	if !reflect.DeepEqual(normalized.Backends, []storage.ServiceBackend{{URL: "http://10.0.0.2"}, {URL: "http://10.0.0.3"}}) {
		t.Fatalf("backends = %+v", normalized.Backends)
	}
	if normalized.Options.SecurityHeaders.HSTSMaxAge != 31536000 || normalized.Options.Timeouts != nil || normalized.Options.Tuning != nil {
		t.Fatalf("options = %+v", normalized.Options)
	}
	if normalized.Name != "media.example.com" || normalized.LoadBalancing.Strategy != "round_robin" || !normalized.Options.ProxyRedirect {
		t.Fatalf("name/lb/options = %q %+v %+v", normalized.Name, normalized.LoadBalancing, normalized.Options)
	}
	http := webService()
	http.Entry.FrontendURL = "http://media.example.com"
	http.Entry.HTTP3Enabled = boolPtr(false)
	if normalized, err = Normalize(http, nil); err != nil || normalized.Entry.HTTP3Enabled != nil {
		t.Fatalf("http drops http3 flag: %+v err=%v", normalized.Entry, err)
	}
}

func TestNormalizeRoutingAndRelayLayers(t *testing.T) {
	wide := make([]int, 6)
	for index := range wide {
		wide[index] = index + 1
	}
	wide2 := []int{7, 8, 9, 10, 11, 12}
	tests := []struct {
		name     string
		routing  storage.ServiceRouting
		field    string
		contains string
	}{
		{"more than 32 relay paths", storage.ServiceRouting{PathMode: storage.ServicePathCustom, RelayLayers: [][]int{wide, wide2}}, "routing.relay_layers", "more than 32"},
		{"non-positive listener", storage.ServiceRouting{PathMode: storage.ServicePathCustom, RelayLayers: [][]int{{0}}}, "routing.relay_layers", "positive"},
		{"duplicate in layer", storage.ServiceRouting{PathMode: storage.ServicePathCustom, RelayLayers: [][]int{{1, 1}}}, "routing.relay_layers", "duplicates"},
		{"duplicate across layers", storage.ServiceRouting{PathMode: storage.ServicePathCustom, RelayLayers: [][]int{{1}, {1}}}, "routing.relay_layers", "across layers"},
		{"relay uses one listener", storage.ServiceRouting{PathMode: storage.ServicePathRelay, RelayLayers: [][]int{{1, 2}}}, "routing.relay_layers", "path_mode=custom"},
		{"custom needs layers", storage.ServiceRouting{PathMode: storage.ServicePathCustom}, "routing.relay_layers", "requires relay_layers"},
		{"path mode", storage.ServiceRouting{PathMode: "mesh"}, "routing.path_mode", "auto, direct, relay, or custom"},
		{"relay listen port", storage.ServiceRouting{PathMode: storage.ServicePathAuto, RelayListenPort: 70000}, "routing.relay_listen_port", "between 0 and 65535"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service := webService()
			service.Routing = tt.routing
			_, err := Normalize(service, nil)
			expectField(t, err, tt.field, tt.contains)
		})
	}

	service := webService()
	service.Routing = storage.ServiceRouting{PathMode: storage.ServicePathCustom, RelayLayers: [][]int{{1, 2, 3, 4}, {5, 6, 7, 8}, {}, {9, 10}}}
	normalized, err := Normalize(service, nil)
	if err != nil || len(normalized.Routing.RelayLayers) != 3 {
		t.Fatalf("exactly 32 paths are allowed: %+v err=%v", normalized.Routing, err)
	}
	service.Routing = storage.ServiceRouting{PathMode: storage.ServicePathDirect, RelayLayers: [][]int{{1}}, RelayObfs: true}
	if normalized, err = Normalize(service, nil); err != nil || len(normalized.Routing.RelayLayers) != 0 || normalized.Routing.RelayObfs {
		t.Fatalf("direct clears relay: %+v err=%v", normalized.Routing, err)
	}
	service.Routing = storage.ServiceRouting{RelayObfs: true}
	if normalized, err = Normalize(service, nil); err != nil || normalized.Routing.PathMode != storage.ServicePathAuto || normalized.Routing.RelayObfs {
		t.Fatalf("auto default without layers: %+v err=%v", normalized.Routing, err)
	}
	service.Routing = storage.ServiceRouting{PathMode: storage.ServicePathRelay, ManagedListenerID: 5, RelayObfs: true}
	if normalized, err = Normalize(service, nil); err != nil || !normalized.Routing.RelayObfs {
		t.Fatalf("managed relay keeps obfs: %+v err=%v", normalized.Routing, err)
	}
}

func TestNormalizePolicyRef(t *testing.T) {
	oversized := json.RawMessage(`"` + strings.Repeat("a", MaxPolicyOverlayBytes) + `"`)
	tests := []struct {
		name     string
		ref      *storage.PolicyRef
		contains string
	}{
		{"overlay above 128KiB", &storage.PolicyRef{ID: "waf", Overlay: oversized}, "exceeds"},
		{"overlay not JSON", &storage.PolicyRef{ID: "waf", Overlay: json.RawMessage(`{`)}, "invalid"},
		{"stage modes are Host-owned", &storage.PolicyRef{ID: "waf", StageModes: []storage.PolicyModeBinding{{}}}, "Host-owned"},
		{"overlay metadata is Host-owned", &storage.PolicyRef{ID: "waf", OverlayFormat: "legacy_waf"}, "Host-owned"},
		{"id required with overlay", &storage.PolicyRef{Overlay: json.RawMessage(`{}`)}, "id is required"},
		{"id must be canonical", &storage.PolicyRef{ID: " waf"}, "not canonical"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service := webService()
			service.PolicyRef = tt.ref
			_, err := Normalize(service, nil)
			expectField(t, err, "policy_ref", tt.contains)
		})
	}
	service := webService()
	service.PolicyRef = &storage.PolicyRef{ID: "waf", Overlay: json.RawMessage(`{"a":1}`)}
	if _, err := Normalize(service, nil); err != nil {
		t.Fatal(err)
	}
	stored := webService()
	stored.PolicyRef = &storage.PolicyRef{ID: "waf", Overlay: json.RawMessage(`{"a":1}`), OverlayFormat: "legacy_waf", LegacyPolicyID: "waf"}
	update := stored
	update.Name = "renamed"
	if normalized, err := Normalize(update, &stored); err != nil || normalized.PolicyRef.OverlayFormat != "legacy_waf" {
		t.Fatalf("unchanged Host-filled policy_ref is kept: %+v err=%v", normalized.PolicyRef, err)
	}
	service.PolicyRef = &storage.PolicyRef{}
	if normalized, err := Normalize(service, nil); err != nil || normalized.PolicyRef != nil {
		t.Fatalf("empty policy_ref clears: %+v err=%v", normalized.PolicyRef, err)
	}
}

func TestBasicAuthFromInput(t *testing.T) {
	auth, err := BasicAuthFromInput(&BasicAuthInput{Enabled: true, Users: []BasicAuthUserInput{{Username: "alice", Password: "pw"}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if auth.Realm != "Restricted" || len(auth.Users) != 1 || !strings.HasPrefix(auth.Users[0].PasswordHash, "$2") {
		t.Fatalf("auth = %+v", auth)
	}
	kept, err := BasicAuthFromInput(&BasicAuthInput{Enabled: true, Realm: "R", Users: []BasicAuthUserInput{{Username: "alice"}}}, auth)
	if err != nil || kept.Users[0].PasswordHash != auth.Users[0].PasswordHash {
		t.Fatalf("stored hash must be kept: %+v err=%v", kept, err)
	}
	if _, err := BasicAuthFromInput(&BasicAuthInput{Enabled: true, Users: []BasicAuthUserInput{{Username: "bob"}}}, auth); !errors.Is(err, ErrInvalid) {
		t.Fatalf("new user without password: %v", err)
	}
	if _, err := BasicAuthFromInput(&BasicAuthInput{Enabled: true, Users: []BasicAuthUserInput{{Username: "bob", Password: strings.Repeat("x", 73)}}}, nil); !errors.Is(err, ErrInvalid) {
		t.Fatalf("73-byte password: %v", err)
	}
	if _, err := BasicAuthFromInput(&BasicAuthInput{Enabled: true, Users: []BasicAuthUserInput{{Username: "a", Password: "1"}, {Username: "a", Password: "2"}}}, nil); !errors.Is(err, ErrInvalid) {
		t.Fatalf("duplicate usernames: %v", err)
	}
	service := webService()
	service.Options.BasicAuth = auth
	if _, err := Normalize(service, nil); err != nil {
		t.Fatalf("hashed basic auth must normalize: %v", err)
	}
}

func TestNormalizeCollectsAllFieldErrors(t *testing.T) {
	service := portService()
	service.Entry.ListenPort = 0
	service.Entry.Protocol = "sctp"
	service.Backends = nil
	_, err := Normalize(service, nil)
	if len(FieldErrors(err)) < 3 {
		t.Fatalf("field errors = %+v", FieldErrors(err))
	}
}
