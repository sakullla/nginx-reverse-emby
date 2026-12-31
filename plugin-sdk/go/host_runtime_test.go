package pluginsdk

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

type hostRuntimeRoundTripFunc func(*http.Request) (*http.Response, error)

func (call hostRuntimeRoundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return call(request)
}

func TestPluginCallAndHTTPRuleRequestsValidateWithoutInterpretingActionNames(t *testing.T) {
	call := PluginCallRequest{AgentID: "edge-a", Name: "compose.apply", Payload: json.RawMessage(`{"yaml":"services:\n  app:\n    image: example\n"}`)}
	if err := call.Validate(); err != nil {
		t.Fatalf("plugin.call envelope: %v", err)
	}
	if err := (HostRuntimeCall{Operation: HostRuntimePluginCall, Payload: json.RawMessage(`{"agent_id":"edge-a","name":"engine.report"}`)}).Validate(); err != nil {
		t.Fatalf("plugin.call host operation: %v", err)
	}
	if err := (PluginCallRequest{AgentID: "edge-a", Name: "contains\nnewline"}).Validate(); err == nil {
		t.Fatal("plugin.call accepted a non-canonical name")
	}
	if err := (HTTPRuleRequest{Action: HTTPRuleActionCreate, AgentID: "edge-a", Domain: "app.example.com", Port: 8096}).Validate(); err != nil {
		t.Fatalf("http.rule create: %v", err)
	}
	if err := (HTTPRuleRequest{Action: HTTPRuleActionCreate, AgentID: "edge-a", Domain: "https://app.example.com/path", Port: 8096}).Validate(); err != nil {
		t.Fatalf("http.rule create https url: %v", err)
	}
	if err := (HTTPRuleRequest{Action: HTTPRuleActionCreate, AgentID: "edge-a", Domain: "https://", Port: 8096}).Validate(); err == nil {
		t.Fatal("http.rule create accepted an empty https url")
	}
	if err := (HTTPRuleRequest{Action: HTTPRuleActionCutover, RuleRef: ""}).Validate(); err == nil {
		t.Fatal("empty rule_ref cutover was accepted")
	}
	if err := (HTTPRuleRequest{Action: HTTPRuleActionCutover, RuleRef: "12"}).Validate(); err != nil {
		t.Fatalf("http.rule cutover: %v", err)
	}
	if err := (HTTPRuleRequest{Action: HTTPRuleActionDelete, RuleRef: "12"}).Validate(); err != nil {
		t.Fatalf("http.rule delete: %v", err)
	}
	if err := (HTTPRuleRequest{Action: HTTPRuleActionDelete, AgentID: "edge-a", RuleRef: "12"}).Validate(); err != nil {
		t.Fatalf("http.rule delete with agent: %v", err)
	}
	if err := (HTTPRuleRequest{Action: HTTPRuleActionDelete}).Validate(); err == nil {
		t.Fatal("http.rule delete without rule_ref was accepted")
	}
	if err := (HTTPRuleRequest{Action: HTTPRuleActionDelete, RuleRef: ""}).Validate(); err == nil {
		t.Fatal("empty rule_ref delete was accepted")
	}
	if err := (HTTPRuleRequest{Action: HTTPRuleActionDelete, RuleRef: "12", Domain: "app.example.com"}).Validate(); err == nil {
		t.Fatal("http.rule delete accepted a domain")
	}
	if err := (HTTPRuleRequest{Action: HTTPRuleActionDelete, RuleRef: "12", Port: 8096}).Validate(); err == nil {
		t.Fatal("http.rule delete accepted a port")
	}
	if err := (HTTPRuleRequest{Action: "retire", RuleRef: "12"}).Validate(); err == nil {
		t.Fatal("http.rule accepted an unsupported action")
	}
	if err := (HTTPRuleRequest{Action: HTTPRuleActionList, AgentID: "edge-a"}).Validate(); err != nil {
		t.Fatalf("http.rule list: %v", err)
	}
	if err := (HTTPRuleRequest{Action: HTTPRuleActionList, AgentID: "edge-a", Domain: "app.example.com"}).Validate(); err == nil {
		t.Fatal("http.rule list accepted a domain")
	}
	if err := (HTTPRuleRequest{Action: HTTPRuleActionCreate, AgentID: "edge-a", Domain: "app.example.com", Port: 8096, Overlay: json.RawMessage(`{"mode":"deny"}`)}).Validate(); err == nil {
		t.Fatal("http.rule create accepted overlay")
	}
	if err := (HTTPRuleRequest{Action: HTTPRuleActionList, AgentID: "edge-a", Overlay: json.RawMessage(`{"mode":"observe"}`)}).Validate(); err == nil {
		t.Fatal("http.rule list accepted overlay")
	}
	if err := (HTTPRuleRequest{Action: HTTPRuleActionDelete, RuleRef: "12", Overlay: json.RawMessage(`{"mode":"deny"}`)}).Validate(); err == nil {
		t.Fatal("http.rule delete accepted overlay")
	}
	if err := (HTTPRuleRequest{Action: HTTPRuleActionCutover, RuleRef: "12", Overlay: json.RawMessage(`{"mode":"deny"}`)}).Validate(); err != nil {
		t.Fatalf("http.rule cutover overlay: %v", err)
	}
	if err := (HTTPRuleRequest{Action: HTTPRuleActionCutover, RuleRef: "12", Overlay: json.RawMessage(`{`)}).Validate(); err == nil {
		t.Fatal("http.rule cutover accepted invalid overlay JSON")
	}
	oversizedOverlay := json.RawMessage(`"` + strings.Repeat("a", PluginHostPayloadMaxBytes) + `"`)
	if err := (HTTPRuleRequest{Action: HTTPRuleActionCutover, RuleRef: "12", Overlay: oversizedOverlay}).Validate(); err == nil {
		t.Fatal("http.rule cutover accepted an oversized overlay")
	}
	if err := (InstanceConfigRequest{}).Validate(); err == nil {
		t.Fatal("empty instance.config was accepted")
	}
	if err := (InstanceConfigRequest{Config: json.RawMessage(`{"mode":"deny"}`)}).Validate(); err != nil {
		t.Fatalf("instance.config: %v", err)
	}
	if err := (InstanceConfigRequest{Config: json.RawMessage(`{`)}).Validate(); err == nil {
		t.Fatal("instance.config accepted invalid JSON")
	}
	if err := (InstanceConfigRequest{Config: oversizedOverlay}).Validate(); err == nil {
		t.Fatal("instance.config accepted an oversized payload")
	}
	if err := (EventListRequest{}).Validate(); err == nil {
		t.Fatal("event.list without agent_id was accepted")
	}
	if err := (EventListRequest{AgentID: "edge-a"}).Validate(); err != nil {
		t.Fatalf("event.list: %v", err)
	}
	if err := (EventListRequest{AgentID: "edge-a", Code: "waf.rule_match"}).Validate(); err != nil {
		t.Fatalf("event.list code: %v", err)
	}
	if err := (EventListRequest{
		AgentID:     "edge-a",
		Code:        "waf.rule_match",
		Path:        "/api/v1/login",
		Disposition: "deny",
		Since:       "2026-12-15T00:00:00Z",
		Until:       "2026-12-15T12:00:00Z",
		Limit:       50,
		Cursor:      "MTIzNDU6Ng",
	}).Validate(); err != nil {
		t.Fatalf("event.list extended filters: %v", err)
	}
	for _, invalid := range []EventListRequest{
		{AgentID: "edge-a", Code: "contains\nnewline"},
		{AgentID: "edge-a", Path: "/bad\npath"},
		{AgentID: "edge-a", Disposition: "bad\nmode"},
		{AgentID: "edge-a", Since: "not-a-timestamp"},
		{AgentID: "edge-a", Until: "not-a-timestamp"},
		{AgentID: "edge-a", Limit: -1},
		{AgentID: "edge-a", Limit: 501},
		{AgentID: "edge-a", Cursor: "bad cursor"},
	} {
		if err := invalid.Validate(); err == nil {
			t.Fatalf("event.list accepted invalid filter %+v", invalid)
		}
	}
	eventResp := EventListResponse{
		Events: []PolicyEvent{{
			EventID:       "evt-123",
			SourceAddress: "203.0.113.10",
			Site:          "app.example.com",
			Path:          "/login",
			Method:        "POST",
			Target:        "body",
			Category:      "sqli",
			Score:         15,
			MatchedSample: "user=admin' OR 1=1--",
			RequestID:     "req-456",
			RuleID:        "sqli-001",
			RuleIDs:       "sqli-001,sqli-002",
			AgentID:       "edge-a",
			CreatedAt:     "2026-12-15T12:00:00Z",
			Disposition:   "deny",
			Code:          "waf.rule_match",
			Action:        "deny",
		}},
		NextCursor: "cursor-1",
	}
	encodedEvents, err := json.Marshal(eventResp)
	if err != nil {
		t.Fatal(err)
	}
	var decodedEvents EventListResponse
	if err := json.Unmarshal(encodedEvents, &decodedEvents); err != nil {
		t.Fatal(err)
	}
	if len(decodedEvents.Events) != 1 ||
		decodedEvents.Events[0].EventID != "evt-123" ||
		decodedEvents.Events[0].SourceAddress != "203.0.113.10" ||
		decodedEvents.Events[0].Method != "POST" ||
		decodedEvents.Events[0].Target != "body" ||
		decodedEvents.Events[0].Category != "sqli" ||
		decodedEvents.Events[0].Score != 15 ||
		decodedEvents.Events[0].MatchedSample != "user=admin' OR 1=1--" ||
		decodedEvents.Events[0].RequestID != "req-456" ||
		decodedEvents.Events[0].RuleIDs != "sqli-001,sqli-002" ||
		decodedEvents.Events[0].CreatedAt != "2026-12-15T12:00:00Z" ||
		decodedEvents.Events[0].Path != "/login" ||
		decodedEvents.Events[0].AgentID != "edge-a" ||
		decodedEvents.NextCursor != "cursor-1" {
		t.Fatalf("event.list response round-trip = %+v", decodedEvents)
	}
	if err := (HostRuntimeCall{Operation: HostRuntimeHTTPRule}).Validate(); err != nil {
		t.Fatalf("http.rule host operation: %v", err)
	}
	if err := (HostRuntimeCall{Operation: HostRuntimeInstanceConfig}).Validate(); err != nil {
		t.Fatalf("instance.config host operation: %v", err)
	}
	if err := (HostRuntimeCall{Operation: HostRuntimeEventList}).Validate(); err != nil {
		t.Fatalf("event.list host operation: %v", err)
	}
	if err := (HostRuntimeCall{Operation: HostRuntimeHTTPBackendOffer}).Validate(); err != nil {
		t.Fatalf("http.backend-offer host operation: %v", err)
	}
	if err := (HostRuntimeCall{Operation: HostRuntimeEventEmit}).Validate(); err != nil {
		t.Fatalf("event.emit host operation: %v", err)
	}
}

func TestL4RuleRequestExtendedValidation(t *testing.T) {
	strSlicePtr := func(items ...string) *[]string {
		s := append([]string{}, items...)
		return &s
	}
	boolPtr := func(v bool) *bool { return &v }

	accessLog := true
	valid := L4RuleRequest{
		Action:     L4RuleActionCreate,
		AgentID:    "edge-a",
		Name:       "https-passthrough",
		Protocol:   L4RuleProtocolTCP,
		ListenHost: "0.0.0.0",
		ListenPort: 443,
		Backends:   []L4RuleBackend{{Host: "127.0.0.1", Port: 20443}},
		ListenMode: "tls_sni",
		SNIHosts:   strSlicePtr("app.example.com", "*.media.example.com"),
		SNIDefault: boolPtr(false),
		Tuning: &L4RuleTuning{
			ProxyProtocol: L4RuleProxyProtocolTuning{
				Decode:       true,
				Send:         true,
				TrustedPeers: []string{"10.0.0.0/8", "127.0.0.1"},
			},
		},
		AccessLogEnabled: &accessLog,
		IPACL: &L4RuleIPACL{
			AllowCIDRs: []string{"192.168.1.0/24", "2001:db8::1"},
			DenyCIDRs:  []string{"192.168.1.99/32"},
		},
		Limits: &L4RuleLimits{
			MaxConnections:     512,
			IdleTimeoutSeconds: 120,
		},
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid extended L4RuleRequest failed: %v", err)
	}

	// Explicit SNI clears on update must serialize as [] and false, while nil omits both for legacy hosts.
	clearReq := L4RuleRequest{
		Action:     L4RuleActionUpdate,
		AgentID:    "edge-a",
		RuleRef:    "12",
		ListenMode: "tcp",
		SNIHosts:   strSlicePtr(),
		SNIDefault: boolPtr(false),
	}
	if err := clearReq.Validate(); err != nil {
		t.Fatalf("valid SNI clear update failed: %v", err)
	}
	clearRaw, err := json.Marshal(clearReq)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(clearRaw), `"sni_hosts":[]`) || !strings.Contains(string(clearRaw), `"sni_default":false`) {
		t.Fatalf("expected explicit empty sni_hosts and false sni_default on wire, got %s", string(clearRaw))
	}
	var clearDecoded L4RuleRequest
	if err := json.Unmarshal(clearRaw, &clearDecoded); err != nil {
		t.Fatal(err)
	}
	if clearDecoded.SNIHosts == nil || len(*clearDecoded.SNIHosts) != 0 || clearDecoded.SNIDefault == nil || *clearDecoded.SNIDefault {
		t.Fatalf("SNI clear round-trip lost explicit clears: %+v", clearDecoded)
	}

	omittedRaw, err := json.Marshal(L4RuleRequest{
		Action:  L4RuleActionUpdate,
		AgentID: "edge-a",
		RuleRef: "12",
		Name:    "rename-only",
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(omittedRaw), "sni_hosts") || strings.Contains(string(omittedRaw), "sni_default") {
		t.Fatalf("nil SNI fields must be omitted on wire for legacy host compatibility, got %s", string(omittedRaw))
	}

	tooManyCIDRs := make([]string, L4RuleMaxIPACLCIDRs+1)
	for i := range tooManyCIDRs {
		tooManyCIDRs[i] = "10.0.0.1/32"
	}

	for _, invalid := range []L4RuleRequest{
		// SNI on UDP is rejected
		{
			Action: L4RuleActionCreate, AgentID: "edge-a", Protocol: L4RuleProtocolUDP, ListenPort: 443,
			Backends: []L4RuleBackend{{Host: "127.0.0.1", Port: 443}}, SNIHosts: strSlicePtr("a.example.com"),
		},
		{
			Action: L4RuleActionCreate, AgentID: "edge-a", Protocol: L4RuleProtocolUDP, ListenPort: 443,
			Backends: []L4RuleBackend{{Host: "127.0.0.1", Port: 443}}, SNIDefault: boolPtr(true),
		},
		// SNI with non-tls_sni listen mode is rejected
		{
			Action: L4RuleActionCreate, AgentID: "edge-a", Protocol: L4RuleProtocolTCP, ListenPort: 443,
			ListenMode: "tcp", Backends: []L4RuleBackend{{Host: "127.0.0.1", Port: 443}}, SNIHosts: strSlicePtr("a.example.com"),
		},
		{
			Action: L4RuleActionCreate, AgentID: "edge-a", Protocol: L4RuleProtocolTCP, ListenPort: 443,
			ListenMode: "tcp", Backends: []L4RuleBackend{{Host: "127.0.0.1", Port: 443}}, SNIDefault: boolPtr(true),
		},
		// Invalid SNI host (IP or double wildcard)
		{
			Action: L4RuleActionCreate, AgentID: "edge-a", Protocol: L4RuleProtocolTCP, ListenPort: 443,
			ListenMode: "tls_sni", Backends: []L4RuleBackend{{Host: "127.0.0.1", Port: 443}}, SNIHosts: strSlicePtr("1.2.3.4"),
		},
		{
			Action: L4RuleActionCreate, AgentID: "edge-a", Protocol: L4RuleProtocolTCP, ListenPort: 443,
			ListenMode: "tls_sni", Backends: []L4RuleBackend{{Host: "127.0.0.1", Port: 443}}, SNIHosts: strSlicePtr("*.*.example.com"),
		},
		// Invalid trusted peers CIDR
		{
			Action: L4RuleActionCreate, AgentID: "edge-a", Protocol: L4RuleProtocolTCP, ListenPort: 443,
			Backends: []L4RuleBackend{{Host: "127.0.0.1", Port: 443}},
			Tuning:   &L4RuleTuning{ProxyProtocol: L4RuleProxyProtocolTuning{Decode: true, TrustedPeers: []string{"not-a-cidr"}}},
		},
		// Invalid IP ACL CIDR / oversized CIDR list
		{
			Action: L4RuleActionCreate, AgentID: "edge-a", Protocol: L4RuleProtocolTCP, ListenPort: 443,
			Backends: []L4RuleBackend{{Host: "127.0.0.1", Port: 443}},
			IPACL:    &L4RuleIPACL{AllowCIDRs: []string{"10.0.0.1/99"}},
		},
		{
			Action: L4RuleActionCreate, AgentID: "edge-a", Protocol: L4RuleProtocolTCP, ListenPort: 443,
			Backends: []L4RuleBackend{{Host: "127.0.0.1", Port: 443}},
			IPACL:    &L4RuleIPACL{DenyCIDRs: tooManyCIDRs},
		},
		// Negative or out-of-range limits
		{
			Action: L4RuleActionCreate, AgentID: "edge-a", Protocol: L4RuleProtocolTCP, ListenPort: 443,
			Backends: []L4RuleBackend{{Host: "127.0.0.1", Port: 443}},
			Limits:   &L4RuleLimits{MaxConnections: -1},
		},
		{
			Action: L4RuleActionCreate, AgentID: "edge-a", Protocol: L4RuleProtocolTCP, ListenPort: 443,
			Backends: []L4RuleBackend{{Host: "127.0.0.1", Port: 443}},
			Limits:   &L4RuleLimits{MaxConnections: L4RuleMaxConnectionsLimit + 1},
		},
		{
			Action: L4RuleActionCreate, AgentID: "edge-a", Protocol: L4RuleProtocolTCP, ListenPort: 443,
			Backends: []L4RuleBackend{{Host: "127.0.0.1", Port: 443}},
			Limits:   &L4RuleLimits{IdleTimeoutSeconds: -5},
		},
		{
			Action: L4RuleActionCreate, AgentID: "edge-a", Protocol: L4RuleProtocolTCP, ListenPort: 443,
			Backends: []L4RuleBackend{{Host: "127.0.0.1", Port: 443}},
			Limits:   &L4RuleLimits{IdleTimeoutSeconds: L4RuleMaxIdleTimeoutSeconds + 1},
		},
	} {
		if err := invalid.Validate(); err == nil {
			t.Fatalf("L4RuleRequest accepted invalid payload: %+v", invalid)
		}
	}
}

func TestChannelReverseExtendedContractValidation(t *testing.T) {
	ensureMulti := ChannelReverseRequest{
		Action:       ChannelReverseActionEnsure,
		EntryAgentID: "entry-a",
		ExitAgentID:  "exit-b",
		Protocol:     L4RuleProtocolTCP,
		Backends: []ChannelReverseBackend{
			{Host: "127.0.0.1", Port: 8080},
			{Host: "127.0.0.1", Port: 8081},
		},
		LoadBalancingStrategy: ChannelReverseLBStrategyFailover,
	}
	if err := ensureMulti.Validate(); err != nil {
		t.Fatalf("multi-backend ensure failed: %v", err)
	}
	statusReq := ChannelReverseRequest{
		Action:           ChannelReverseActionStatus,
		SessionRef:       "channel/entry-a/exit-b",
		IncludeTelemetry: true,
	}
	if err := statusReq.Validate(); err != nil {
		t.Fatalf("status with telemetry failed: %v", err)
	}
	probeReq := ChannelReverseRequest{
		Action:      ChannelReverseActionProbe,
		SessionRef:  "channel/entry-a/exit-b",
		Protocol:    L4RuleProtocolTCP,
		BackendHost: "127.0.0.1",
		BackendPort: 8080,
	}
	if err := probeReq.Validate(); err != nil {
		t.Fatalf("probe request failed: %v", err)
	}

	for _, invalid := range []ChannelReverseRequest{
		{Action: ChannelReverseActionEnsure, EntryAgentID: "entry-a", ExitAgentID: "exit-b", Protocol: L4RuleProtocolTCP},
		{
			Action: ChannelReverseActionEnsure, EntryAgentID: "entry-a", ExitAgentID: "exit-b", Protocol: L4RuleProtocolTCP,
			Backends: []ChannelReverseBackend{{Host: "127.0.0.1", Port: 8080}}, LoadBalancingStrategy: "random",
		},
		{
			Action: ChannelReverseActionEnsure, EntryAgentID: "entry-a", ExitAgentID: "exit-b", Protocol: L4RuleProtocolTCP,
			Backends: []ChannelReverseBackend{{Host: "127.0.0.1", Port: 0}},
		},
		{Action: ChannelReverseActionProbe},
		{Action: ChannelReverseActionProbe, SessionRef: "channel/entry-a/exit-b", Protocol: "icmp"},
	} {
		if err := invalid.Validate(); err == nil {
			t.Fatalf("ChannelReverseRequest accepted invalid payload: %+v", invalid)
		}
	}

	supported := true
	validResp := ChannelReverseResponse{
		SessionRef: "channel/entry-a/exit-b",
		State:      ChannelReverseStateOnline,
		BridgeHost: "127.0.0.1",
		BridgePort: 20443,
		Telemetry: &ChannelReverseTelemetry{
			ActiveConnections: 3,
			BytesIn:           1024,
			BytesOut:          2048,
			RTTMS:             12,
			LastActiveAt:      "2026-12-19T09:00:00Z",
		},
		BackendHealth: &ChannelReverseBackendHealth{
			Reachable:     true,
			LatencyMS:     5,
			CheckedAt:     "2026-12-19T09:00:00Z",
			ActiveBackend: "127.0.0.1:8080",
			Supported:     &supported,
		},
		Capabilities: &ChannelReverseCapabilities{
			Telemetry:    true,
			Probe:        true,
			MultiBackend: true,
		},
	}
	if err := validResp.Validate(); err != nil {
		t.Fatalf("valid extended response failed: %v", err)
	}

	for _, invalid := range []ChannelReverseResponse{
		{SessionRef: "channel/a/b", State: ChannelReverseStateOnline, Telemetry: &ChannelReverseTelemetry{ActiveConnections: -1}},
		{SessionRef: "channel/a/b", State: ChannelReverseStateOnline, Telemetry: &ChannelReverseTelemetry{BytesIn: -1}},
		{SessionRef: "channel/a/b", State: ChannelReverseStateOnline, Telemetry: &ChannelReverseTelemetry{LastActiveAt: "not-rfc3339"}},
		{SessionRef: "channel/a/b", State: ChannelReverseStateOnline, BackendHealth: &ChannelReverseBackendHealth{LatencyMS: -1}},
		{SessionRef: "channel/a/b", State: ChannelReverseStateOnline, BackendHealth: &ChannelReverseBackendHealth{Error: "line1\nline2"}},
		{SessionRef: "channel/a/b", State: ChannelReverseStateOnline, BackendHealth: &ChannelReverseBackendHealth{CheckedAt: "bad"}},
	} {
		if err := invalid.Validate(); err == nil {
			t.Fatalf("ChannelReverseResponse accepted invalid payload: %+v", invalid)
		}
	}
}
