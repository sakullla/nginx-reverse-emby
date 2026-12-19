package pluginsdk

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type hostRuntimeRoundTripFunc func(*http.Request) (*http.Response, error)

func TestHostRuntimeBusyResponsePreservesRetryableAdmission(t *testing.T) {
	client := &HostRuntimeClient{
		client: &http.Client{Transport: hostRuntimeRoundTripFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusTooManyRequests, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("busy\n"))}, nil
		})},
		credential: "attempt-cookie",
	}
	err := client.Call(t.Context(), HostRuntimeCall{Operation: "state.get"}, nil)
	var runtimeErr *RuntimeError
	if !errors.As(err, &runtimeErr) || runtimeErr.Code != ErrorResourceExhausted || !runtimeErr.Retryable {
		t.Fatalf("busy host must preserve retryable admission, got %v", err)
	}
}

func (call hostRuntimeRoundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return call(request)
}

func shortUnixSocketDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if len(filepath.Join(dir, "host.sock")) < 100 {
		return dir
	}
	shortDir, err := os.MkdirTemp("/tmp", "nre-hr-*")
	if err != nil {
		return dir
	}
	t.Cleanup(func() { _ = os.RemoveAll(shortDir) })
	return shortDir
}

func TestHostRuntimeClientUsesPrivateEndpointAndCredential(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix sockets are exercised by the packaged Linux runtime")
	}
	directory := shortUnixSocketDir(t)
	socket := filepath.Join(directory, "host.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != PluginHostCallPath || request.Header.Get(HeaderPluginHostCredential) != "attempt-cookie" {
			http.Error(writer, "denied", http.StatusForbidden)
			return
		}
		_ = json.NewEncoder(writer).Encode(HostRuntimeResponse{Payload: json.RawMessage(`{"ready":true}`)})
	})}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	cookieFile := filepath.Join(directory, "cookie")
	if err := os.WriteFile(cookieFile, []byte("attempt-cookie"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(EnvPluginHostEndpoint, "unix:"+socket)
	t.Setenv("NRE_PLUGIN_COOKIE_FILE", cookieFile)
	client, err := NewHostRuntimeClientFromEnvironment()
	if err != nil {
		t.Fatal(err)
	}
	var result struct {
		Ready bool `json:"ready"`
	}
	if err := client.Call(context.Background(), HostRuntimeCall{Operation: "state.get", Payload: json.RawMessage(`{"key":"catalog"}`)}, &result); err != nil {
		t.Fatal(err)
	}
	if !result.Ready {
		t.Fatal("host runtime response was not decoded")
	}
}

func TestHostRuntimeCallRejectsUnboundedOrInvalidPayload(t *testing.T) {
	if err := (HostRuntimeCall{Operation: "state.get", Payload: json.RawMessage(`{"key":`)}).Validate(); err == nil {
		t.Fatal("invalid JSON payload was accepted")
	}
	if err := (HostRuntimeCall{Operation: "state.get", OperationID: "contains\nnewline"}).Validate(); err == nil {
		t.Fatal("invalid operation identity was accepted")
	}
	if err := (&HostRuntimeClient{}).Call(context.Background(), HostRuntimeCall{Operation: "state.get"}, nil); err == nil {
		t.Fatal("unconfigured host runtime client was accepted")
	}
}

func TestHostRuntimeResponseRequiresOneResultAndRejectsTrailingJSON(t *testing.T) {
	for _, response := range []HostRuntimeResponse{
		{},
		{Payload: json.RawMessage(`{}`), Error: &RuntimeError{Code: ErrorInternal, Message: "failed"}},
	} {
		if err := response.Validate(); err == nil {
			t.Fatalf("HostRuntimeResponse.Validate(%+v) accepted an ambiguous result", response)
		}
	}

	client := &HostRuntimeClient{
		client: &http.Client{Transport: hostRuntimeRoundTripFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(`{"payload":{"ready":true}} {"error":{"Code":7}}`)),
			}, nil
		})},
		credential: "attempt-cookie",
	}
	if err := client.Call(t.Context(), HostRuntimeCall{Operation: "state.get"}, nil); err == nil {
		t.Fatal("HostRuntimeClient accepted trailing JSON response data")
	}
}

func TestNewPluginCallRequestEncodesOpaqueInnerPayload(t *testing.T) {
	request, err := NewPluginCallRequest("edge-a", "listen.report", map[string]any{"agent_id": "edge-a"})
	if err != nil {
		t.Fatalf("NewPluginCallRequest() error = %v", err)
	}
	if request.AgentID != "edge-a" || request.Name != "listen.report" || !json.Valid(request.Payload) {
		t.Fatalf("plugin.call request = %+v", request)
	}
	if _, err := NewPluginCallRequest("edge-a", "contains\nnewline", nil); err == nil {
		t.Fatal("NewPluginCallRequest accepted a non-canonical name")
	}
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

func TestNormalizeHTTPRuleFrontendPreservesHTTPSAndStripsPath(t *testing.T) {
	for _, test := range []struct {
		input string
		want  string
	}{
		{input: "app.example.com", want: "http://app.example.com"},
		{input: "http://app.example.com", want: "http://app.example.com"},
		{input: "https://app.example.com", want: "https://app.example.com"},
		{input: "https://app.example.com/path?q=1", want: "https://app.example.com"},
		{input: "https://app.example.com:8443/ingress", want: "https://app.example.com:8443"},
		{input: "app.example.com/root", want: "http://app.example.com"},
	} {
		got, err := NormalizeHTTPRuleFrontend(test.input)
		if err != nil {
			t.Fatalf("NormalizeHTTPRuleFrontend(%q): %v", test.input, err)
		}
		if got != test.want {
			t.Fatalf("NormalizeHTTPRuleFrontend(%q) = %q, want %q", test.input, got, test.want)
		}
	}
	for _, input := range []string{"", "https://", "https:///", "ftp://app.example.com", "/app.example.com"} {
		if _, err := NormalizeHTTPRuleFrontend(input); err == nil {
			t.Fatalf("NormalizeHTTPRuleFrontend(%q) was accepted", input)
		}
	}
}

func TestL4RuleRequestCoversFullLifecycle(t *testing.T) {
	enabled := true
	create := L4RuleRequest{
		Action:     L4RuleActionCreate,
		AgentID:    "edge-a",
		Name:       "mapping-1",
		Protocol:   L4RuleProtocolTCP,
		ListenPort: 18096,
		Backends:   []L4RuleBackend{{Host: "127.0.0.1", Port: 19096}},
		Tuning:     &L4RuleTuning{ProxyProtocol: L4RuleProxyProtocolTuning{Send: true}},
		Enabled:    &enabled,
		Tags:       []string{"plugin/example", "mapping-1"},
	}
	if err := create.Validate(); err != nil {
		t.Fatalf("l4.rule create: %v", err)
	}
	encoded, err := json.Marshal(create)
	if err != nil {
		t.Fatal(err)
	}
	var decoded L4RuleRequest
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	if err := decoded.Validate(); err != nil {
		t.Fatalf("l4.rule create round-trip: %v", err)
	}
	if decoded.Backends[0].Port != 19096 || decoded.Enabled == nil || !*decoded.Enabled {
		t.Fatal("l4.rule create round-trip lost fields")
	}
	for _, action := range []string{L4RuleActionUpdate, L4RuleActionEnable, L4RuleActionDisable, L4RuleActionDelete} {
		if err := (L4RuleRequest{Action: action, RuleRef: "12"}).Validate(); err != nil {
			t.Fatalf("l4.rule %s: %v", action, err)
		}
		if err := (L4RuleRequest{Action: action}).Validate(); err == nil {
			t.Fatalf("l4.rule %s without rule_ref was accepted", action)
		}
	}
	if err := (L4RuleRequest{Action: L4RuleActionCreate, AgentID: "edge-a", Protocol: L4RuleProtocolTCP, ListenPort: 18096, RuleRef: "12"}).Validate(); err == nil {
		t.Fatal("l4.rule create accepted a rule_ref")
	}
	if err := (L4RuleRequest{Action: L4RuleActionCreate, AgentID: "edge-a", Protocol: "icmp", ListenPort: 18096}).Validate(); err == nil {
		t.Fatal("l4.rule accepted an unsupported protocol")
	}
	if err := (L4RuleRequest{Action: L4RuleActionCreate, AgentID: "edge-a", Protocol: L4RuleProtocolUDP, ListenPort: 53, Backends: []L4RuleBackend{{Host: "127.0.0.1"}}}).Validate(); err == nil {
		t.Fatal("l4.rule accepted a backend without a port")
	}
	if err := (L4RuleRequest{Action: "retire", RuleRef: "12"}).Validate(); err == nil {
		t.Fatal("l4.rule accepted an unsupported action")
	}
	if err := (L4RuleResponse{RuleRef: "12", Enabled: true}).Validate(); err != nil {
		t.Fatalf("l4.rule response: %v", err)
	}
	if err := (HostRuntimeCall{Operation: HostRuntimeL4Rule, Payload: encoded}).Validate(); err != nil {
		t.Fatalf("l4.rule host operation: %v", err)
	}
}

func TestChannelReverseRequestLifecycleAndStatus(t *testing.T) {
	ensure := ChannelReverseRequest{
		Action:       ChannelReverseActionEnsure,
		EntryAgentID: "edge-a",
		ExitAgentID:  "edge-b",
		Protocol:     L4RuleProtocolUDP,
		BackendHost:  "192.168.1.10",
		BackendPort:  8096,
		RelayChain:   []int{3, 4},
	}
	if err := ensure.Validate(); err != nil {
		t.Fatalf("channel.reverse ensure: %v", err)
	}
	encoded, err := json.Marshal(ensure)
	if err != nil {
		t.Fatal(err)
	}
	var decoded ChannelReverseRequest
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	if err := decoded.Validate(); err != nil {
		t.Fatalf("channel.reverse ensure round-trip: %v", err)
	}
	if len(decoded.RelayChain) != 2 || decoded.BackendPort != 8096 {
		t.Fatal("channel.reverse ensure round-trip lost fields")
	}
	for _, action := range []string{ChannelReverseActionStatus, ChannelReverseActionTeardown} {
		if err := (ChannelReverseRequest{Action: action, SessionRef: "session-1"}).Validate(); err != nil {
			t.Fatalf("channel.reverse %s: %v", action, err)
		}
		if err := (ChannelReverseRequest{Action: action}).Validate(); err == nil {
			t.Fatalf("channel.reverse %s without session_ref was accepted", action)
		}
	}
	if err := (ChannelReverseRequest{Action: ChannelReverseActionEnsure, EntryAgentID: "edge-a", ExitAgentID: "edge-b", Protocol: L4RuleProtocolTCP, BackendPort: 8096}).Validate(); err == nil {
		t.Fatal("channel.reverse ensure accepted a missing backend host")
	}
	if err := (ChannelReverseRequest{Action: "hold", SessionRef: "session-1"}).Validate(); err == nil {
		t.Fatal("channel.reverse accepted an unsupported action")
	}
	for _, state := range []string{ChannelReverseStateOnline, ChannelReverseStateOffline} {
		if err := (ChannelReverseResponse{SessionRef: "session-1", State: state}).Validate(); err != nil {
			t.Fatalf("channel.reverse status %s: %v", state, err)
		}
	}
	if err := (ChannelReverseResponse{SessionRef: "session-1", State: "degraded"}).Validate(); err == nil {
		t.Fatal("channel.reverse accepted an unsupported state")
	}
	if err := (ChannelReverseResponse{SessionRef: "session-1", State: ChannelReverseStateOnline, BridgeHost: "127.0.0.1", BridgePort: 19096}).Validate(); err != nil {
		t.Fatalf("channel.reverse bridge endpoint: %v", err)
	}
	if err := (ChannelReverseResponse{SessionRef: "session-1", State: ChannelReverseStateOffline, BridgePort: 19096}).Validate(); err == nil {
		t.Fatal("channel.reverse accepted a bridge port without a bridge host")
	}
	if err := (HostRuntimeCall{Operation: HostRuntimeChannelReverse, Payload: encoded}).Validate(); err != nil {
		t.Fatalf("channel.reverse host operation: %v", err)
	}
}

func TestPolicyStateManageRequestAndResponseContract(t *testing.T) {
	listReq := PolicyStateManageRequest{
		Action:  PolicyStateManageActionList,
		AgentID: "edge-a",
		Prefix:  PolicyStateManageAllowedKeyPrefix,
		Limit:   PolicyStateManageMaxListLimit,
	}
	if err := listReq.Validate(); err != nil {
		t.Fatalf("policy.state.manage list: %v", err)
	}
	if err := (PolicyStateManageRequest{
		Action:  PolicyStateManageActionList,
		AgentID: "edge-a",
		Prefix:  "waf:ban:entry-1:",
	}).Validate(); err != nil {
		t.Fatalf("policy.state.manage narrowed list: %v", err)
	}
	deleteReq := PolicyStateManageRequest{
		Action:  PolicyStateManageActionDelete,
		AgentID: "edge-a",
		Key:     "waf:ban:entry-1:203.0.113.10",
	}
	if err := deleteReq.Validate(); err != nil {
		t.Fatalf("policy.state.manage delete: %v", err)
	}
	for _, invalid := range []PolicyStateManageRequest{
		{Action: PolicyStateManageActionList, Prefix: "waf:ban:"},
		{Action: PolicyStateManageActionList, AgentID: "edge-a", Prefix: ""},
		{Action: PolicyStateManageActionList, AgentID: "edge-a", Prefix: "waf:"},
		{Action: PolicyStateManageActionList, AgentID: "edge-a", Prefix: "rl:ban:"},
		{Action: PolicyStateManageActionList, AgentID: "edge-a", Prefix: "waf:ban:", Key: "waf:ban:1"},
		{Action: PolicyStateManageActionList, AgentID: "edge-a", Prefix: "waf:ban:", Limit: -1},
		{Action: PolicyStateManageActionList, AgentID: "edge-a", Prefix: "waf:ban:", Limit: PolicyStateManageMaxListLimit + 1},
		{Action: PolicyStateManageActionDelete, AgentID: "edge-a", Key: "waf:ban:"},
		{Action: PolicyStateManageActionDelete, AgentID: "edge-a", Key: "waf:q:s:1"},
		{Action: PolicyStateManageActionDelete, AgentID: "edge-a", Key: "waf:ban:bad\nkey"},
		{Action: PolicyStateManageActionDelete, AgentID: "edge-a", Key: "waf:ban:1", Prefix: "waf:ban:"},
		{Action: PolicyStateManageActionDelete, AgentID: "edge-a", Key: "waf:ban:1", Limit: 1},
		{Action: "clear", AgentID: "edge-a", Prefix: "waf:ban:"},
	} {
		if err := invalid.Validate(); err == nil {
			t.Fatalf("policy.state.manage accepted invalid request %+v", invalid)
		}
	}

	validResp := PolicyStateManageResponse{
		Entries: []PolicyStateEntry{{
			Key:   "waf:ban:entry-1:203.0.113.10",
			Value: []byte(`{"level":2,"reason":"qps_burst"}`),
			TTLMs: 45000,
		}},
		Truncated: false,
	}
	if err := validResp.Validate(); err != nil {
		t.Fatalf("policy.state.manage response: %v", err)
	}
	oversizedResp := PolicyStateManageResponse{Entries: make([]PolicyStateEntry, PolicyStateManageMaxListLimit+1)}
	for i := range oversizedResp.Entries {
		oversizedResp.Entries[i] = PolicyStateEntry{Key: "waf:ban:k"}
	}
	if err := oversizedResp.Validate(); err == nil {
		t.Fatal("policy.state.manage accepted >200 entries")
	}
	if err := (PolicyStateManageResponse{Entries: []PolicyStateEntry{{Key: "rl:1"}}}).Validate(); err == nil {
		t.Fatal("policy.state.manage accepted non-waf:ban: entry")
	}
	if err := (PolicyStateManageResponse{Entries: []PolicyStateEntry{{Key: "waf:ban:1", Value: make([]byte, PolicyStateManageMaxValueBytes+1)}}}).Validate(); err == nil {
		t.Fatal("policy.state.manage accepted oversized entry value")
	}

	encodedReq, err := json.Marshal(listReq)
	if err != nil {
		t.Fatal(err)
	}
	if err := (HostRuntimeCall{Operation: HostRuntimePolicyStateManage, Payload: encodedReq}).Validate(); err != nil {
		t.Fatalf("policy.state.manage host operation: %v", err)
	}

	client := &HostRuntimeClient{
		client: &http.Client{Transport: hostRuntimeRoundTripFunc(func(req *http.Request) (*http.Response, error) {
			var call HostRuntimeCall
			if err := json.NewDecoder(req.Body).Decode(&call); err != nil {
				return nil, err
			}
			if call.Operation != HostRuntimePolicyStateManage {
				t.Fatalf("unexpected operation %q", call.Operation)
			}
			respPayload, err := json.Marshal(validResp)
			if err != nil {
				return nil, err
			}
			envelope, err := json.Marshal(HostRuntimeResponse{Payload: respPayload})
			if err != nil {
				return nil, err
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(string(envelope))),
			}, nil
		})},
		credential: "attempt-cookie",
	}
	got, err := client.ManagePolicyState(t.Context(), listReq)
	if err != nil {
		t.Fatalf("ManagePolicyState: %v", err)
	}
	if len(got.Entries) != 1 || got.Entries[0].Key != "waf:ban:entry-1:203.0.113.10" || got.Entries[0].TTLMs != 45000 {
		t.Fatalf("ManagePolicyState response = %+v", got)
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
