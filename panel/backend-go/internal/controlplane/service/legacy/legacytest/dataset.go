// Package legacytest provides a rule-era dataset that exercises every legacy
// rule shape the service center migration must convert: multiple backends,
// HTTPS with redirect/HTTP3, relay (single hop, multi-hop, managed listener),
// basic auth, policy attachments, egress profiles, plugin provider backends,
// port ranges, UDP, tls_sni, proxy entries with auth, PROXY protocol, access
// services (including an in-flight entry cutover) and damaged legacy values.
// It is shared by conversion, compiler-equivalence, migration and backup
// tests.
package legacytest

import (
	"strconv"
	"sync"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	"golang.org/x/crypto/bcrypt"
)

const (
	AgentLocal = "local"
	AgentEdgeA = "edge-a"
	AgentEdgeB = "edge-b"
)

// Rule IDs of the dataset.
const (
	HTTPMultiBackend   = 1
	HTTPSFull          = 2
	HTTPRelaySingleHop = 3
	HTTPRelayMultiHop  = 4
	HTTPDisabled       = 5
	HTTPPluginProvider = 6
	HTTPAccessRelay    = 7
	HTTPAccessOldEntry = 8
	HTTPAccessNewEntry = 9
	HTTPDamaged        = 13

	L4TCPSingle     = 21
	L4TCPRange      = 22
	L4UDPSingle     = 23
	L4TLSSNIHosts   = 24
	L4TLSSNIDefault = 25
	L4ProxyTCP      = 26
	L4ProxyUDP      = 27
	L4ProxyProto    = 28
	L4Disabled      = 29
)

// Relay listener IDs of the dataset.
const (
	ListenerEdgeB1        = 10
	ListenerEdgeB2        = 11
	ListenerLocal         = 12
	ListenerAccessManaged = 20
	ListenerMissing       = 99
)

// Access service IDs of the dataset.
const (
	AccessRelay    = "as-relay"
	AccessCutover  = "as-cutover"
	AccessDeleting = "as-deleting"
	AccessOrphan   = "as-orphan"
)

const PolicyID = "nre.official.waf"

type Dataset struct {
	AgentIDs       []string
	HTTPRules      []storage.HTTPRuleRow
	L4Rules        []storage.L4RuleRow
	AccessServices []storage.AccessServiceRow
	RelayListeners []storage.RelayListenerRow
	EgressProfiles []storage.EgressProfileRow
}

func intPtr(value int) *int    { return &value }
func boolPtr(value bool) *bool { return &value }

var basicAuthHash = sync.OnceValue(func() string {
	hash, err := bcrypt.GenerateFromPassword([]byte("secret"), bcrypt.MinCost)
	if err != nil {
		panic(err)
	}
	return string(hash)
})

// BasicAuthHash returns the bcrypt hash (password "secret") used by the
// dataset; it is stable for the life of the process.
func BasicAuthHash() string { return basicAuthHash() }

// New returns a fresh copy of the dataset.
func New() Dataset {
	hash := BasicAuthHash()
	return Dataset{
		AgentIDs: []string{AgentLocal, AgentEdgeA, AgentEdgeB},
		RelayListeners: []storage.RelayListenerRow{
			listener(ListenerEdgeB1, AgentEdgeB, "edge-b-main", 7443),
			listener(ListenerEdgeB2, AgentEdgeB, "edge-b-alt", 7444),
			listener(ListenerLocal, AgentLocal, "local-hop", 7445),
			listener(ListenerAccessManaged, AgentEdgeB, "service-"+AccessRelay, 7446),
		},
		EgressProfiles: []storage.EgressProfileRow{
			{ID: 1, Name: "socks-out", Type: "socks", ProxyURL: "socks5://10.0.0.9:1080", Enabled: true},
		},
		HTTPRules: []storage.HTTPRuleRow{
			httpRule(HTTPMultiBackend, AgentLocal, "http://media.example.com", func(row *storage.HTTPRuleRow) {
				row.BackendsJSON = `[{"url":"http://10.0.0.2:8096"},{"url":"http://10.0.0.3:8096"}]`
				row.LoadBalancingJSON = `{"strategy":"round_robin"}`
				row.TagsJSON = `["media","emby"]`
				row.CustomHeadersJSON = `[{"name":"X-Forwarded-Proto","value":"http"}]`
			}),
			httpRule(HTTPSFull, AgentEdgeA, "https://secure.example.com", func(row *storage.HTTPRuleRow) {
				row.RedirectHTTPToHTTPS = true
				row.RedirectHTTPStatus = 308
				row.HTTP3Enabled = boolPtr(true)
				row.BasicAuthJSON = `{"enabled":true,"realm":"Members","users":[{"username":"alice","password_hash":"` + hash + `"}]}`
				row.SecurityHeadersJSON = `{"hsts":true,"hsts_max_age":31536000,"x_frame_options":"DENY","referrer_policy":"no-referrer"}`
				row.CORSJSON = `{"enabled":true,"allow_origins":["https://app.example.com"],"allow_methods":["GET","POST"],"max_age":600}`
				row.UpstreamTLSJSON = `{"insecure_skip_verify":true,"server_name":"origin.internal"}`
				row.TimeoutsJSON = `{"dial_ms":5000,"tls_handshake_ms":4000,"response_header_ms":30000}`
				row.TrustedProxyRangesJSON = `["10.0.0.0/8","192.168.1.1/32"]`
				row.ResponseHeadersJSON = `[{"name":"X-Frame","value":"x","operation":"set"},{"name":"Server","operation":"delete"}]`
				row.PolicyRefJSON = `{"id":"` + PolicyID + `","overlay":{"mode":"block"},"overlay_format":"legacy_waf","legacy_policy_id":"waf"}`
				row.EgressProfileID = intPtr(1)
				row.AccessLogEnabled = boolPtr(false)
				row.UserAgent = "NRE/1"
				row.RillightAcceleration = true
				row.ProxyRedirect = false
				row.PassProxyHeaders = false
			}),
			httpRule(HTTPRelaySingleHop, AgentEdgeA, "https://relay.example.com", func(row *storage.HTTPRuleRow) {
				row.RelayLayersJSON = `[[10]]`
				row.RelayObfs = true
			}),
			httpRule(HTTPRelayMultiHop, AgentEdgeA, "https://multi.example.com/app", func(row *storage.HTTPRuleRow) {
				row.RelayLayersJSON = `[[10,11],[12]]`
			}),
			httpRule(HTTPDisabled, AgentLocal, "http://disabled.example.com", func(row *storage.HTTPRuleRow) {
				row.Enabled = false
			}),
			httpRule(HTTPPluginProvider, AgentEdgeA, "https://plugin.example.com", func(row *storage.HTTPRuleRow) {
				row.BackendsJSON = `[{"kind":"plugin_provider","plugin_provider":{"instance_id":"provider-instance","provider_id":"files"}}]`
				row.TagsJSON = `["plugin","plugin:files"]`
			}),
			httpRule(HTTPAccessRelay, AgentEdgeA, "https://jf.example.com", func(row *storage.HTTPRuleRow) {
				row.BackendsJSON = `[{"url":"http://192.168.10.5:8096"}]`
				row.RelayLayersJSON = `[[20]]`
				row.TagsJSON = `["nre-access-service:` + AccessRelay + `","family"]`
			}),
			httpRule(HTTPAccessOldEntry, AgentEdgeA, "https://move.example.com", func(row *storage.HTTPRuleRow) {
				row.BackendsJSON = `[{"url":"https://origin.example.net"}]`
				row.TagsJSON = `["nre-access-service:` + AccessCutover + `"]`
			}),
			httpRule(HTTPAccessNewEntry, AgentEdgeB, "https://move.example.com", func(row *storage.HTTPRuleRow) {
				row.BackendsJSON = `[{"url":"https://origin.example.net"}]`
				row.TagsJSON = `["nre-access-service:` + AccessCutover + `"]`
				row.Revision = 14
			}),
			httpRule(HTTPDamaged, AgentLocal, "http://damaged.example.com", func(row *storage.HTTPRuleRow) {
				row.PolicyRefJSON = `{not-json`
				row.BackendURL = "http://legacy-backend:8080"
				row.RelayChainJSON = `[12]`
				row.RelayLayersJSON = `[[12],[99]]`
				row.CORSJSON = `{broken`
			}),
		},
		L4Rules: []storage.L4RuleRow{
			l4Rule(L4TCPSingle, AgentLocal, "tcp", "tcp", 2222, func(row *storage.L4RuleRow) {
				row.Name = "SSH"
				row.BackendsJSON = `[{"host":"10.0.0.4","port":22}]`
			}),
			l4Rule(L4TCPRange, AgentEdgeA, "tcp", "tcp", 30000, func(row *storage.L4RuleRow) {
				row.ListenPortEnd = 30010
				row.BackendPortMode = "offset"
				row.BackendsJSON = `[{"host":"10.0.0.5","port":40000},{"host":"10.0.0.6","port":40000}]`
				row.LoadBalancingJSON = `{"strategy":"random"}`
			}),
			l4Rule(L4UDPSingle, AgentEdgeA, "udp", "tcp", 5353, func(row *storage.L4RuleRow) {
				row.BackendsJSON = `[{"host":"10.0.0.53","port":53}]`
				row.ListenHost = "127.0.0.1"
			}),
			l4Rule(L4TLSSNIHosts, AgentEdgeB, "tcp", "tls_sni", 8443, func(row *storage.L4RuleRow) {
				row.SNIHostsJSON = `["a.example.com","*.b.example.com"]`
				row.BackendsJSON = `[{"host":"10.0.1.1","port":443}]`
			}),
			l4Rule(L4TLSSNIDefault, AgentEdgeB, "tcp", "tls_sni", 8443, func(row *storage.L4RuleRow) {
				row.SNIDefault = true
				row.BackendsJSON = `[{"host":"10.0.1.2","port":443}]`
			}),
			l4Rule(L4ProxyTCP, AgentEdgeA, "tcp", "proxy", 1080, func(row *storage.L4RuleRow) {
				row.ProxyEntryAuthJSON = `{"enabled":true,"username":"proxy","password":"proxy-pass"}`
				row.BackendsJSON = `[]`
			}),
			l4Rule(L4ProxyUDP, AgentEdgeA, "udp", "proxy", 1080, func(row *storage.L4RuleRow) {
				row.BackendsJSON = `[]`
			}),
			l4Rule(L4ProxyProto, AgentEdgeA, "tcp", "tcp", 3306, func(row *storage.L4RuleRow) {
				row.TuningJSON = `{"proxy_protocol":{"decode":true,"send":true,"trusted_peers":["10.0.0.0/8"]}}`
				row.BackendsJSON = `[{"host":"db.internal","port":3306}]`
				row.RelayLayersJSON = `[[10]]`
				row.RelayObfs = true
				row.PolicyRefJSON = `{"id":"` + PolicyID + `"}`
				row.EgressProfileID = intPtr(1)
				row.AccessLogEnabled = boolPtr(true)
			}),
			l4Rule(L4Disabled, AgentLocal, "tcp", "tcp", 2223, func(row *storage.L4RuleRow) {
				row.Enabled = false
				row.BackendsJSON = `[{"host":"10.0.0.4","port":23}]`
			}),
		},
		AccessServices: []storage.AccessServiceRow{
			{
				ID: AccessRelay, Name: "Jellyfin", EntryAgentID: AgentEdgeA, ServiceAgentID: AgentEdgeB,
				BackendURL: "http://192.168.10.5:8096", EntryURL: "https://jf.example.com",
				RuleAgentID: AgentEdgeA, RuleID: HTTPAccessRelay,
				DedicatedListenerAgentID: AgentEdgeB, DedicatedListenerID: ListenerAccessManaged,
				PathMode: "relay", PathSummary: "edge-a → edge-b → 192.168.10.5:8096",
				ProbeJSON:         `[{"agent_id":"edge-b","target":"http://192.168.10.5:8096","checked_at":"2026-12-01T10:00:00Z","status":"reachable","http_status_code":200,"purpose":"backend"}]`,
				ClientConfirmJSON: `{"confirmed":true,"confirmed_at":"2026-12-01T11:00:00Z","note":"TV works","kind":"user_confirmation"}`,
				RelayListenPort:   7446, RelayPublicHost: "edge-b.example.net",
				CreatedAt: "2026-11-01T00:00:00Z", UpdatedAt: "2026-12-01T11:00:00Z",
			},
			{
				ID: AccessCutover, Name: "Move me", EntryAgentID: AgentEdgeB, ServiceAgentID: AgentEdgeB,
				BackendURL: "https://origin.example.net", EntryURL: "https://move.example.com",
				RuleAgentID: AgentEdgeA, RuleID: HTTPAccessOldEntry,
				PendingRuleAgentID: AgentEdgeB, PendingRuleID: HTTPAccessNewEntry,
				SwitchPhase: "等待新入口生效", PathMode: "direct",
				CreatedAt: "2026-11-02T00:00:00Z", UpdatedAt: "2026-12-02T00:00:00Z",
			},
			{ID: AccessDeleting, Name: "Gone", DeletionPending: true, CreatedAt: "2026-11-03T00:00:00Z"},
			{ID: AccessOrphan, Name: "Orphan", RuleAgentID: AgentLocal, RuleID: 404, CreatedAt: "2026-11-04T00:00:00Z"},
		},
	}
}

func listener(id int, agentID, name string, port int) storage.RelayListenerRow {
	return storage.RelayListenerRow{
		ID: id, AgentID: agentID, Name: name, BindHostsJSON: `["0.0.0.0"]`, ListenHost: "0.0.0.0", ListenPort: port,
		PublicHost: agentID + ".example.net", PublicPort: port, Enabled: true, TLSMode: "pin_or_ca", TransportMode: "tls_tcp",
		ObfsMode: "off", PinSetJSON: `[]`, TrustedCACertificateIDs: `[]`, TagsJSON: `[]`, Revision: 3,
	}
}

func httpRule(id int, agentID, frontendURL string, mutate func(*storage.HTTPRuleRow)) storage.HTTPRuleRow {
	row := storage.HTTPRuleRow{
		ID: id, AgentID: agentID, EntryToken: "token-http-" + strconv.Itoa(id), FrontendURL: frontendURL,
		BackendsJSON: `[{"url":"http://127.0.0.1:8096"}]`, LoadBalancingJSON: `{"strategy":"adaptive"}`,
		Enabled: true, TagsJSON: `[]`, ProxyRedirect: true, RelayChainJSON: `[]`, RelayLayersJSON: `[]`,
		PassProxyHeaders: true, CustomHeadersJSON: `[]`, TrustedProxyRangesJSON: `[]`, ResponseHeadersJSON: `[]`,
		Revision: 7,
	}
	mutate(&row)
	return row
}

func l4Rule(id int, agentID, protocol, mode string, port int, mutate func(*storage.L4RuleRow)) storage.L4RuleRow {
	row := storage.L4RuleRow{
		ID: id, AgentID: agentID, EntryToken: "token-l4-" + strconv.Itoa(id), Protocol: protocol,
		ListenHost: "0.0.0.0", ListenPort: port, BackendsJSON: `[]`, LoadBalancingJSON: `{"strategy":"adaptive"}`,
		TuningJSON: `{"proxy_protocol":{"decode":false,"send":false}}`, RelayChainJSON: `[]`, RelayLayersJSON: `[]`,
		ListenMode: mode, SNIHostsJSON: `[]`, ProxyEntryAuthJSON: `{}`, Enabled: true, TagsJSON: `[]`, Revision: 5,
	}
	mutate(&row)
	return row
}
