package policy

import (
	"context"
	"encoding/binary"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/module"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/plugins/hostapi"
	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

func TestPolicyEventOutboxBoundsSanitizesAndAcknowledges(t *testing.T) {
	outbox := NewPolicyEventOutbox(3)
	longPath := "/" + strings.Repeat("a", model.MaxPolicyEventPathBytes+50) + "?secret=1#frag"
	outbox.Enqueue(model.PluginPolicyEventReport{
		PluginID: "waf",
		Code:     "waf.rule_match",
		Action:   "deny",
		Site:     "app.example.com\r\nX-Injected: 1",
		Path:     longPath,
	})
	outbox.Enqueue(model.PluginPolicyEventReport{PluginID: "waf", Code: "waf.rule_match", Action: "observe", Path: "/p2?token=abc"})
	outbox.Enqueue(model.PluginPolicyEventReport{PluginID: "waf", Code: "waf.rule_match", Action: "deny", Path: "/p3"})
	outbox.Enqueue(model.PluginPolicyEventReport{PluginID: "waf", Code: "waf.rule_match", Action: "deny", Path: "/p4"})

	if outbox.Len() != 3 {
		t.Fatalf("bounded outbox len = %d, want 3", outbox.Len())
	}
	snap := outbox.Snapshot(2)
	if len(snap) != 2 || snap[0].Path != "/p2" || snap[1].Path != "/p3" {
		t.Fatalf("snapshot = %+v", snap)
	}
	if snap[0].CreatedAt.IsZero() || snap[0].EventID == "" || snap[0].Sequence >= snap[1].Sequence {
		t.Fatalf("snapshot metadata invalid: %+v", snap)
	}
	// New event arrives before acknowledgement.
	outbox.Enqueue(model.PluginPolicyEventReport{PluginID: "waf", Code: "waf.rule_match", Action: "deny", Path: "/p5"})
	outbox.Acknowledge(snap)
	remaining := outbox.Snapshot(10)
	if len(remaining) != 2 || remaining[0].Path != "/p4" || remaining[1].Path != "/p5" {
		t.Fatalf("remaining after partial ack = %+v", remaining)
	}

	// Verify path stripping and length truncation directly.
	cleanPath := sanitizePolicyEventPath(longPath)
	if strings.ContainsAny(cleanPath, "?#\r\n") || len(cleanPath) != model.MaxPolicyEventPathBytes {
		t.Fatalf("sanitized path invalid: len=%d path=%q", len(cleanPath), cleanPath[:32])
	}
}

func TestRequestHostMonotonicClockAndAtomicStateCAS(t *testing.T) {
	input := testInput(t, ExtensionHTTP, nil, testCompleteBody(t, nil))
	clock := hostapi.NewMonotonicClock()
	state := newGenerationState(clock)

	denied := &requestHost{
		input:        input,
		generationID: "gen-1",
		instanceID:   "rate-limit-1",
		policyID:     "policy-1",
		state:        state,
		clock:        clock,
		stage: model.PolicyStage{
			PluginID:        "rate-limit",
			ResourceGroupID: "default",
			DeclaredScopes:  []string{"policy.read", "event.emit"},
			GrantedScopes:   []string{"policy.read", "event.emit"},
		},
	}
	if _, err := denied.MonotonicNow(t.Context()); !isPermissionDenied(err) {
		t.Fatalf("MonotonicNow without capability error = %v", err)
	}
	if _, err := denied.StateCompareAndSwap(t.Context(), pluginsdk.PolicyStateCASRequest{Key: "k", NewValue: []byte("1")}); !isPermissionDenied(err) {
		t.Fatalf("StateCompareAndSwap without capability error = %v", err)
	}

	// Notice policy.write is NOT granted: rate-limit only declares policy.read, event.emit, policy.atomic-state, policy.monotonic-clock.
	scopes := []string{"policy.read", "event.emit", string(pluginsdk.CapabilityPolicyAtomicState), string(pluginsdk.CapabilityPolicyMonotonicClock)}
	newAllowedHost := func() *requestHost {
		return &requestHost{
			input:        input,
			generationID: "gen-1",
			instanceID:   "rate-limit-1",
			policyID:     "policy-1",
			state:        state,
			clock:        clock,
			stage: model.PolicyStage{
				PluginID:        "rate-limit",
				ResourceGroupID: "default",
				DeclaredScopes:  scopes,
				GrantedScopes:   scopes,
			},
		}
	}

	host := newAllowedHost()
	t1, err := host.MonotonicNow(t.Context())
	if err != nil {
		t.Fatalf("MonotonicNow() error = %v", err)
	}
	t2, err := host.MonotonicNow(t.Context())
	if err != nil || t2 < t1 {
		t.Fatalf("MonotonicNow() regressed: t1=%d t2=%d err=%v", t1, t2, err)
	}

	// Concurrent CAS across separate requestHost instances sharing generation state.
	var wg sync.WaitGroup
	const goroutines = 6
	const increments = 15
	wg.Add(goroutines)
	for g := 0; g < goroutines; g++ {
		go func() {
			defer wg.Done()
			for i := 0; i < increments; i++ {
				h := newAllowedHost()
				for {
					cur, found, getErr := h.StateGet(context.Background(), "bucket:1")
					if getErr != nil {
						t.Errorf("StateGet error: %v", getErr)
						return
					}
					var val uint64 = 1
					if found && len(cur) == 8 {
						val = binary.BigEndian.Uint64(cur) + 1
					}
					next := make([]byte, 8)
					binary.BigEndian.PutUint64(next, val)
					res, casErr := h.StateCompareAndSwap(context.Background(), pluginsdk.PolicyStateCASRequest{
						Key:             "bucket:1",
						ExpectedPresent: found,
						ExpectedValue:   cur,
						NewValue:        next,
						TTLMilliseconds: 60_000,
					})
					if casErr != nil {
						t.Errorf("StateCompareAndSwap error: %v", casErr)
						return
					}
					if res.Swapped {
						break
					}
				}
			}
		}()
	}
	wg.Wait()

	finalVal, found, err := host.StateGet(t.Context(), "bucket:1")
	if err != nil || !found || binary.BigEndian.Uint64(finalVal) != goroutines*increments {
		t.Fatalf("shared generation CAS count = %v (found=%v, err=%v), want %d", finalVal, found, err, goroutines*increments)
	}

	// Initialization host must reject monotonic clock and CAS.
	initHost := NewInitializationHost("gen-1", host.stage, nil)
	if _, err := initHost.(pluginsdk.PolicyMonotonicClockHost).MonotonicNow(t.Context()); err == nil {
		t.Fatal("initializationHost allowed MonotonicNow")
	}
	if _, err := initHost.(pluginsdk.PolicyAtomicStateHost).StateCompareAndSwap(t.Context(), pluginsdk.PolicyStateCASRequest{Key: "k"}); err == nil {
		t.Fatal("initializationHost allowed StateCompareAndSwap")
	}
}

func TestRequestHostEmitEventCapturesTimestampAndPathIntoOutbox(t *testing.T) {
	input := testInput(t, ExtensionHTTP, map[string][]byte{
		FieldRequestHost: []byte("media.example.com"),
		FieldRequestPath: []byte("/admin/login?token=secret"),
	}, testCompleteBody(t, nil))
	outbox := NewPolicyEventOutbox(16)
	host := &requestHost{
		input:        input,
		generationID: "gen-2",
		instanceID:   "waf-inst",
		policyID:     "policy-waf",
		state:        newGenerationState(),
		eventOutbox:  outbox,
		stage: model.PolicyStage{
			PluginID:        "waf",
			ResourceGroupID: "default",
			DeclaredScopes:  []string{"event.emit"},
			GrantedScopes:   []string{"event.emit"},
		},
	}
	before := time.Now().UTC().Add(-time.Second)
	err := host.EmitEvent(t.Context(), pluginsdk.PolicySecurityEvent{
		Code:      pluginsdk.PolicySecurityEventCodeWAFRuleMatch,
		Action:    pluginsdk.PolicySecurityEventActionDeny,
		RuleIndex: 7,
	})
	if err != nil {
		t.Fatalf("EmitEvent() error = %v", err)
	}
	events := outbox.Snapshot(10)
	if len(events) != 1 {
		t.Fatalf("outbox events = %+v", events)
	}
	got := events[0]
	if got.PluginID != "waf" || got.Site != "media.example.com" || got.Path != "/admin/login" || got.Code != "waf.rule_match" || got.Action != "deny" || got.Disposition != "deny" || got.RuleIndex != 7 || got.RuleID != "7" || got.SourceAddress != "198.51.100.10" {
		t.Fatalf("captured policy event = %+v", got)
	}
	if got.CreatedAt.Before(before) {
		t.Fatalf("captured CreatedAt = %v, want >= %v", got.CreatedAt, before)
	}
}

func TestRequestHostEnrichPolicyEventsFromDelimitedAndJSONPayloads(t *testing.T) {
	t.Run("delimited-rule-match", func(t *testing.T) {
		outbox := NewPolicyEventOutbox(8)
		host := &requestHost{
			input:        testInput(t, ExtensionHTTP, map[string][]byte{FieldRequestHost: []byte("cpa.953699.xyz"), FieldRequestPath: []byte("/v1/responses")}, testCompleteBody(t, nil)),
			generationID: "gen-1",
			instanceID:   "waf-default",
			policyID:     "waf-default",
			state:        newGenerationState(),
			eventOutbox:  outbox,
			stage: model.PolicyStage{
				PluginID:        "waf",
				ResourceGroupID: "default",
				DeclaredScopes:  []string{"event.emit"},
				GrantedScopes:   []string{"event.emit"},
			},
		}
		if err := host.EmitEvent(t.Context(), pluginsdk.PolicySecurityEvent{
			Code:   pluginsdk.PolicySecurityEventCodeWAFRuleMatch,
			Action: pluginsdk.PolicySecurityEventActionObserve,
		}); err != nil {
			t.Fatalf("EmitEvent() error = %v", err)
		}
		host.enrichPolicyEvents([]byte("cpa.953699.xyz|managed-sqli-union|0123456789abcdef|observe|rule_matched"))
		events := outbox.Snapshot(8)
		if len(events) != 1 {
			t.Fatalf("events = %+v", events)
		}
		got := events[0]
		if got.RuleID != "managed-sqli-union" || got.Reason != "rule_matched" || got.Digest != "0123456789abcdef" || got.Site != "cpa.953699.xyz" || got.Path != "/v1/responses" {
			t.Fatalf("enriched delimited event = %+v", got)
		}
	})

	t.Run("delimited-body-window-skipped", func(t *testing.T) {
		outbox := NewPolicyEventOutbox(8)
		host := &requestHost{
			input:        testInput(t, ExtensionHTTP, map[string][]byte{FieldRequestHost: []byte("cpa.953699.xyz"), FieldRequestPath: []byte("/v1/messages")}, testCompleteBody(t, nil)),
			generationID: "gen-1",
			instanceID:   "waf-default",
			policyID:     "waf-default",
			state:        newGenerationState(),
			eventOutbox:  outbox,
			stage: model.PolicyStage{
				PluginID:        "waf",
				ResourceGroupID: "default",
				DeclaredScopes:  []string{"event.emit"},
				GrantedScopes:   []string{"event.emit"},
			},
		}
		if err := host.EmitEvent(t.Context(), pluginsdk.PolicySecurityEvent{
			Code:   pluginsdk.PolicySecurityEventCodeWAFRuleMatch,
			Action: pluginsdk.PolicySecurityEventActionObserve,
		}); err != nil {
			t.Fatalf("EmitEvent() error = %v", err)
		}
		host.enrichPolicyEvents([]byte("cpa.953699.xyz||fedcba9876543210|observe|body_window_skipped"))
		events := outbox.Snapshot(8)
		if len(events) != 1 || events[0].RuleID != "" || events[0].Reason != "body_window_skipped" || events[0].Digest != "fedcba9876543210" {
			t.Fatalf("enriched skipped event = %+v", events)
		}
	})

	t.Run("json-payload", func(t *testing.T) {
		outbox := NewPolicyEventOutbox(8)
		host := &requestHost{
			input:        testInput(t, ExtensionHTTP, map[string][]byte{FieldRequestPath: []byte("/api/test")}, testCompleteBody(t, nil)),
			generationID: "gen-1",
			instanceID:   "waf-default",
			policyID:     "waf-default",
			state:        newGenerationState(),
			eventOutbox:  outbox,
			stage: model.PolicyStage{
				PluginID:        "waf",
				ResourceGroupID: "default",
				DeclaredScopes:  []string{"event.emit"},
				GrantedScopes:   []string{"event.emit"},
			},
		}
		if err := host.EmitEvent(t.Context(), pluginsdk.PolicySecurityEvent{
			Code:   pluginsdk.PolicySecurityEventCodeWAFRuleMatch,
			Action: pluginsdk.PolicySecurityEventActionDeny,
		}); err != nil {
			t.Fatalf("EmitEvent() error = %v", err)
		}
		host.enrichPolicyEvents([]byte(`{"site":"api.example.com","rule_id":"custom-block","digest":"abcd1234","reason":"rule_matched"}`))
		events := outbox.Snapshot(8)
		if len(events) != 1 || events[0].Site != "api.example.com" || events[0].RuleID != "custom-block" || events[0].Digest != "abcd1234" || events[0].Reason != "rule_matched" {
			t.Fatalf("enriched json event = %+v", events)
		}
	})
}

func TestPolicyEventDoubleRedactionAndExtendedFields(t *testing.T) {
	outbox := NewPolicyEventOutbox(8)
	outbox.Enqueue(model.PluginPolicyEventReport{
		PluginID:      "waf",
		Code:          "waf.rule_match",
		Action:        "deny",
		Method:        "post",
		Path:          "/api/login?password=supersecret",
		Target:        "headers",
		Category:      "sqli",
		Score:         15,
		RuleID:        "managed-sqli-union",
		RuleIDs:       "managed-sqli-union,custom-1",
		RequestID:     "req-12345",
		MatchedSample: "Authorization: Bearer super_secret_token_value\nCookie: sid=topsecret123; theme=dark\nX-Api-Key: k_live_99999\npassword=my_raw_pass&user=alice {\"secret\":\"json_secret_val\"} eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.signature_part_xyz",
	})
	events := outbox.Snapshot(8)
	if len(events) != 1 {
		t.Fatalf("events = %+v", events)
	}
	got := events[0]
	if got.Method != "POST" || got.Target != "headers" || got.Category != "sqli" || got.Score != 15 || got.RuleIDs != "managed-sqli-union,custom-1" || got.RequestID != "req-12345" {
		t.Fatalf("extended fields = %+v", got)
	}
	for _, secret := range []string{"super_secret_token_value", "topsecret123", "k_live_99999", "my_raw_pass", "json_secret_val", "signature_part_xyz"} {
		if strings.Contains(got.MatchedSample, secret) {
			t.Fatalf("MatchedSample leaked secret %q: %q", secret, got.MatchedSample)
		}
	}
	if !strings.Contains(got.MatchedSample, "[REDACTED]") {
		t.Fatalf("MatchedSample missing [REDACTED] marker: %q", got.MatchedSample)
	}
	if len(got.MatchedSample) > maxPolicyEventMatchedSampleBytes {
		t.Fatalf("MatchedSample length = %d, want <= %d", len(got.MatchedSample), maxPolicyEventMatchedSampleBytes)
	}
}

func TestSanitizePolicyEventMatchedSampleEdgeCases(t *testing.T) {
	cases := []struct {
		name           string
		input          string
		mustNotContain []string
		mustContain    []string
	}{
		{
			name:           "truncated-json-secret-without-closing-quote",
			input:          `{"q":"union select","password":"mySuperSecret123`,
			mustNotContain: []string{"mySuperSecret123"},
			mustContain:    []string{`"q":"union select"`, `"password":"[REDACTED]"`},
		},
		{
			name:           "truncated-json-secret-trailing-backslash",
			input:          `{"q":"1=1","password":"mySuperSecret\`,
			mustNotContain: []string{"mySuperSecret"},
			mustContain:    []string{`"q":"1=1"`, `"password":"[REDACTED]"`},
		},
		{
			name:           "json-secret-with-escaped-quotes-preserves-next-field",
			input:          `{"password":"p@ss\"w0rd","q":"union select"}`,
			mustNotContain: []string{"p@ss", `\"w0rd`, "w0rd"},
			mustContain:    []string{`"password":"[REDACTED]"`, `"q":"union select"`},
		},
		{
			name:           "json-secret-with-escaped-backslash-before-quote",
			input:          `{"client_secret":"raw_val\\","username":"alice"}`,
			mustNotContain: []string{"raw_val"},
			mustContain:    []string{`"client_secret":"[REDACTED]"`, `"username":"alice"`},
		},
		{
			name:           "json-cookie-auth-sid-session-and-compound-keys",
			input:          `{"authorization":"Basic dXNlcjpwYXNz","proxy-authorization":"Bearer ptok999","cookie":"a=1; b=2","set-cookie":"sc=val9","sid":"sidval88","session_id":"sess77"}`,
			mustNotContain: []string{"dXNlcjpwYXNz", "ptok999", "a=1", "sc=val9", "sidval88", "sess77"},
			mustContain:    []string{`"authorization":"[REDACTED]"`, `"proxy-authorization":"[REDACTED]"`, `"cookie":"[REDACTED]"`, `"set-cookie":"[REDACTED]"`, `"sid":"[REDACTED]"`, `"session_id":"[REDACTED]"`},
		},
		{
			name:           "json-compound-and-hyphenated-secret-names",
			input:          `{"user_password":"upass1","x_auth_token":"xtok2","api-key":"akey3","access_token":"acc4","refresh_token":"ref5","auth_token":"aut6","inside":"safe_inside","rapid":"safe_rapid"}`,
			mustNotContain: []string{"upass1", "xtok2", "akey3", "acc4", "ref5", "aut6"},
			mustContain:    []string{`"user_password":"[REDACTED]"`, `"x_auth_token":"[REDACTED]"`, `"api-key":"[REDACTED]"`, `"inside":"safe_inside"`, `"rapid":"safe_rapid"`},
		},
		{
			name:           "truncated-quoted-kv-double-and-single",
			input:          `q=select&password="mySuperSecret123`,
			mustNotContain: []string{"mySuperSecret123"},
			mustContain:    []string{`q=select`, `password="[REDACTED]"`},
		},
		{
			name:           "truncated-single-quoted-kv",
			input:          `q=select&token='abc123secret`,
			mustNotContain: []string{"abc123secret"},
			mustContain:    []string{`q=select`, `token='[REDACTED]'`},
		},
		{
			name:           "quoted-kv-with-escaped-quote-preserves-trailing",
			input:          `user_password="a\"b secret" x=ok`,
			mustNotContain: []string{`a\"b`, "secret"},
			mustContain:    []string{`user_password="[REDACTED]"`, `x=ok`},
		},
		{
			name:           "kv-cookie-auth-sid-and-compound-keys",
			input:          `authorization=tok_a&proxy-authorization=tok_b&cookie=cval_c&set-cookie=scval_d&sid=sid_e&session_id=sess_f&api-key=ak_g&x_auth_token=xat_h&user_password=up_i&q=keep`,
			mustNotContain: []string{"tok_a", "tok_b", "cval_c", "scval_d", "sid_e", "sess_f", "ak_g", "xat_h", "up_i"},
			mustContain:    []string{"authorization=[REDACTED]", "proxy-authorization=[REDACTED]", "cookie=[REDACTED]", "set-cookie=[REDACTED]", "sid=[REDACTED]", "session_id=[REDACTED]", "api-key=[REDACTED]", "x_auth_token=[REDACTED]", "user_password=[REDACTED]", "q=keep"},
		},
		{
			name:           "url-encoded-basic-kv-with-percent-escapes",
			input:          `authorization=Basic%20dXNlc%2FpYXNz123&q=select`,
			mustNotContain: []string{"dXNlc", "%2FpYXNz123", "pYXNz123"},
			mustContain:    []string{"authorization=[REDACTED]", "q=select"},
		},
		{
			name:           "url-encoded-bearer-kv-with-percent-and-colon",
			input:          `token=Bearer%20abc%2Bsecret_val_999&q=1`,
			mustNotContain: []string{"abc", "%2Bsecret_val_999", "secret_val_999"},
			mustContain:    []string{"token=[REDACTED]", "q=1"},
		},
		{
			name:           "url-encoded-bearer-kv-with-colon-tail",
			input:          `token=Bearer%20tok:super_secret_part&q=1`,
			mustNotContain: []string{"tok:", "super_secret_part"},
			mustContain:    []string{"token=[REDACTED]", "q=1"},
		},
		{
			name:           "form-encoded-bearer-plus-separator",
			input:          `token=Bearer+mySecretToken123&q=1`,
			mustNotContain: []string{"mySecretToken123"},
			mustContain:    []string{"token=[REDACTED]", "q=1"},
		},
		{
			name:           "standalone-encoded-bearer-and-basic-non-secret-key",
			input:          `hdr=Bearer%20abc%2Bsecret_val_999&b=Basic%20dXNlc%2FpYXNz123&c=Bearer+mySecretToken123&d=Bearer%20tok:super_secret_part&q=keep`,
			mustNotContain: []string{"secret_val_999", "pYXNz123", "mySecretToken123", "super_secret_part"},
			mustContain:    []string{"Bearer [REDACTED]", "Basic [REDACTED]", "q=keep"},
		},
		{
			name:           "truncated-two-segment-jwt",
			input:          `eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIiwiZW1haWwiOiJhZG1pbkBleGFtcGxlLmNvbSJ9`,
			mustNotContain: []string{"eyJhbGci", "eyJzdWIi", "LmNvbSJ9"},
			mustContain:    []string{"[REDACTED]"},
		},
		{
			name:           "short-signature-and-mid-payload-truncated-jwt",
			input:          `a=eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.sig12 b=eyJhbGciOiJIUzI1NiJ9.eyJzdW`,
			mustNotContain: []string{"eyJhbGci", "eyJzdWIi", "sig12", "eyJzdW"},
			mustContain:    []string{"a=[REDACTED]", "b=[REDACTED]"},
		},
		{
			name:           "sensitive-headers-session-token-private-key-credential-passwd",
			input:          "X-Session-Id: sess_secret_999\nX-Token-Value: tok_secret_999\nX-Private-Key: priv_secret_999\nX-Credential: cred_secret_999\nX-Passwd: pass_secret_999",
			mustNotContain: []string{"sess_secret_999", "tok_secret_999", "priv_secret_999", "cred_secret_999", "pass_secret_999"},
			mustContain:    []string{"X-Session-Id: [REDACTED]", "X-Token-Value: [REDACTED]", "X-Private-Key: [REDACTED]", "X-Credential: [REDACTED]", "X-Passwd: [REDACTED]"},
		},
		{
			name:           "dot-separated-cookie-and-kv-keys",
			input:          `connect.sid=express_session_secret_999&auth.token=dot_tok_secret_999&api.key=secret_123&private.key=priv_123&session.id=sess_123&q=ok`,
			mustNotContain: []string{"express_session_secret_999", "dot_tok_secret_999", "secret_123", "priv_123", "sess_123"},
			mustContain:    []string{"connect.sid=[REDACTED]", "auth.token=[REDACTED]", "api.key=[REDACTED]", "private.key=[REDACTED]", "session.id=[REDACTED]", "q=ok"},
		},
		{
			name:           "unquoted-space-separated-kv-auth-credentials",
			input:          `authorization=Bearer my_secret_token_123&q=select authorization=Basic dXNlcjpwYXNz&r=ok token=Bearer sk_live_secret_999&q=1`,
			mustNotContain: []string{"my_secret_token_123", "dXNlcjpwYXNz", "sk_live_secret_999"},
			mustContain:    []string{"authorization=[REDACTED]&q=select", "authorization=[REDACTED]&r=ok", "token=[REDACTED]&q=1"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := sanitizePolicyEventMatchedSample(tc.input, 512)
			for _, secret := range tc.mustNotContain {
				if strings.Contains(got, secret) {
					t.Fatalf("sample leaked %q: got=%q (input=%q)", secret, got, tc.input)
				}
			}
			for _, expected := range tc.mustContain {
				if !strings.Contains(got, expected) {
					t.Fatalf("sample missing expected %q: got=%q (input=%q)", expected, got, tc.input)
				}
			}
		})
	}
}

type mockEnrichModuleEvaluator struct {
	fn func(context.Context, ModuleRequest) (ModuleResponse, error)
}

func (m mockEnrichModuleEvaluator) Evaluate(ctx context.Context, req ModuleRequest) (ModuleResponse, error) {
	return m.fn(ctx, req)
}

func TestGenerationEvaluatorBuffersAndAtomicallyEnrichesEventsBeforeOutbox(t *testing.T) {
	def := testPolicy("waf-atomic", model.PolicyKindWAF)
	def.Stages[0].PluginID = "waf"
	def.Stages[0].DeclaredScopes = []string{"http.inspect", "event.emit", string(pluginsdk.CapabilityPolicyTrustedSource)}
	def.Stages[0].GrantedScopes = []string{"http.inspect", "event.emit", string(pluginsdk.CapabilityPolicyTrustedSource)}

	t.Run("heartbeat-snapshot-never-observes-unenriched-event", func(t *testing.T) {
		outbox := NewPolicyEventOutbox(64)
		mod := mockEnrichModuleEvaluator{
			fn: func(ctx context.Context, req ModuleRequest) (ModuleResponse, error) {
				if err := req.Host.EmitEvent(ctx, pluginsdk.PolicySecurityEvent{
					Code:   pluginsdk.PolicySecurityEventCodeWAFRuleMatch,
					Action: pluginsdk.PolicySecurityEventActionDeny,
				}); err != nil {
					return ModuleResponse{}, err
				}
				// Simulate guest work after EmitEvent and before Evaluate returns.
				time.Sleep(2 * time.Millisecond)
				return ModuleResponse{
					Action: ActionDeny,
					Payload: []byte(`{
						"site":"waf.example.test",
						"rule_id":"managed-sqli-union",
						"rule_ids":"managed-sqli-union,managed-sqli-comment",
						"digest":"0123456789abcdef",
						"disposition":"deny",
						"reason":"anomaly_threshold",
						"method":"POST",
						"target":"body",
						"category":"sqli",
						"score":10,
						"matched_sample":"Authorization: Bearer leaked-secret-token-xyz UNION SELECT",
						"status_code":429,
						"retry_after":30,
						"block_message":"Too many malicious requests"
					}`),
				}, nil
			},
		}
		evaluator, err := NewGenerationEvaluator("gen-atomic", []model.PluginPolicy{def}, mod, nil)
		if err != nil {
			t.Fatal(err)
		}
		evaluator.eventOutbox = outbox

		stopSnapshot := make(chan struct{})
		snapshotErr := make(chan string, 1)
		var snapshotWG sync.WaitGroup
		snapshotWG.Add(1)
		go func() {
			defer snapshotWG.Done()
			for {
				select {
				case <-stopSnapshot:
					return
				default:
					for _, ev := range outbox.Snapshot(64) {
						if ev.RuleID == "" || ev.Reason == "" || ev.Digest == "" {
							select {
							case snapshotErr <- "observed un-enriched event before atomic flush":
							default:
							}
							return
						}
					}
				}
			}
		}()

		const iterations = 12
		var lastDecision Decision
		for i := 0; i < iterations; i++ {
			in := testInput(t, ExtensionHTTP, map[string][]byte{
				FieldRequestHost:   []byte("waf.example.test"),
				FieldRequestPath:   []byte("/v1/query"),
				FieldRequestMethod: []byte("POST"),
			}, testCompleteBody(t, nil))
			lastDecision = evaluator.Evaluate(t.Context(), &model.PolicyRef{ID: "waf-atomic"}, in)
			if lastDecision.Action != ActionDeny || lastDecision.StatusCode != 429 || lastDecision.RetryAfterSec != 30 || lastDecision.ResponseMessage != "Too many malicious requests" || lastDecision.EventID == "" {
				t.Fatalf("decision = %+v", lastDecision)
			}
		}
		close(stopSnapshot)
		snapshotWG.Wait()
		select {
		case msg := <-snapshotErr:
			t.Fatal(msg)
		default:
		}

		events := outbox.Snapshot(64)
		if len(events) != iterations {
			t.Fatalf("outbox len = %d, want %d", len(events), iterations)
		}
		lastEvent := events[len(events)-1]
		if lastEvent.EventID != lastDecision.EventID {
			t.Fatalf("decision EventID = %q, last event EventID = %q", lastDecision.EventID, lastEvent.EventID)
		}
		if lastEvent.RuleID != "managed-sqli-union" || lastEvent.Category != "sqli" || lastEvent.Score != 10 || lastEvent.Target != "body" || lastEvent.Method != "POST" || lastEvent.RuleIDs != "managed-sqli-union,managed-sqli-comment" {
			t.Fatalf("enriched event = %+v", lastEvent)
		}
		if strings.Contains(lastEvent.MatchedSample, "leaked-secret-token-xyz") {
			t.Fatalf("MatchedSample leaked secret: %q", lastEvent.MatchedSample)
		}
	})

	t.Run("flushes-buffered-events-on-empty-payload-and-evaluate-error", func(t *testing.T) {
		outbox := NewPolicyEventOutbox(8)
		failOnNext := false
		mod := mockEnrichModuleEvaluator{
			fn: func(ctx context.Context, req ModuleRequest) (ModuleResponse, error) {
				if err := req.Host.EmitEvent(ctx, pluginsdk.PolicySecurityEvent{
					Code:      pluginsdk.PolicySecurityEventCodeWAFRuleMatch,
					Action:    pluginsdk.PolicySecurityEventActionObserve,
					RuleIndex: 3,
				}); err != nil {
					return ModuleResponse{}, err
				}
				if failOnNext {
					return ModuleResponse{}, RuntimeError("trap", nil)
				}
				return ModuleResponse{Action: ActionObserve}, nil
			},
		}
		evaluator, err := NewGenerationEvaluator("gen-flush", []model.PluginPolicy{def}, mod, nil)
		if err != nil {
			t.Fatal(err)
		}
		evaluator.eventOutbox = outbox

		in := testInput(t, ExtensionHTTP, map[string][]byte{FieldRequestPath: []byte("/empty")}, testCompleteBody(t, nil))
		evaluator.Evaluate(t.Context(), &model.PolicyRef{ID: "waf-atomic"}, in)
		failOnNext = true
		evaluator.Evaluate(t.Context(), &model.PolicyRef{ID: "waf-atomic"}, in)

		events := outbox.Snapshot(8)
		if len(events) != 2 {
			t.Fatalf("flushed events count = %d, want 2 (empty payload + evaluate error)", len(events))
		}
	})

	t.Run("deny-without-event-falls-back-to-request-id-and-ignores-non-whitelisted-status", func(t *testing.T) {
		outbox := NewPolicyEventOutbox(8)
		mod := mockEnrichModuleEvaluator{
			fn: func(_ context.Context, _ ModuleRequest) (ModuleResponse, error) {
				return ModuleResponse{
					Action:  ActionDeny,
					Payload: []byte(`{"status_code":200,"retry_after":60,"block_message":"Custom deny"}`),
				}, nil
			},
		}
		evaluator, err := NewGenerationEvaluator("gen-fallback", []model.PluginPolicy{def}, mod, nil)
		if err != nil {
			t.Fatal(err)
		}
		evaluator.eventOutbox = outbox

		in := testInput(t, ExtensionHTTP, map[string][]byte{FieldRequestPath: []byte("/blocked")}, testCompleteBody(t, nil))
		decision := evaluator.Evaluate(t.Context(), &model.PolicyRef{ID: "waf-atomic"}, in)
		if decision.Action != ActionDeny || decision.StatusCode != 403 || decision.RetryAfterSec != 0 || decision.EventID != in.RequestID() || decision.ResponseMessage != "Custom deny" {
			t.Fatalf("unexpected fallback decision = %+v", decision)
		}
	})
}

func TestRequestHostReadNormalizedHTTPPassesMethod(t *testing.T) {
	input := testInput(t, ExtensionHTTP, map[string][]byte{
		FieldRequestMethod: []byte("PUT"),
		FieldRequestPath:   []byte("/v1/items"),
		FieldRequestQuery:  []byte("a=1"),
	}, testCompleteBody(t, []byte("hello")))
	scopes := []string{"http.inspect", string(pluginsdk.CapabilityPolicyTrustedSource)}
	host := &requestHost{
		input:        input,
		generationID: "gen-method",
		instanceID:   "waf-1",
		policyID:     "policy-waf",
		stage: model.PolicyStage{
			PluginID:        "waf",
			ResourceGroupID: "default",
			DeclaredScopes:  scopes,
			GrantedScopes:   scopes,
		},
	}
	snapshot, err := host.ReadNormalizedHTTP(t.Context())
	if err != nil {
		t.Fatalf("ReadNormalizedHTTP() error = %v", err)
	}
	if string(snapshot.Method) != "PUT" || string(snapshot.Path) != "/v1/items" || snapshot.BodyWindowLength != 5 {
		t.Fatalf("snapshot = %+v", snapshot)
	}
}

func TestGenerationEvaluatorPolicyStateListDeleteAndDefaultManager(t *testing.T) {
	registry := module.NewRegistry()
	if err := registry.Register(NewModule(&testGenerationFactory{}, nil)); err != nil {
		t.Fatal(err)
	}
	def := testPolicy("waf-state", model.PolicyKindWAF)
	def.Stages[0].ResourceBudget.InputBytes = MaxPolicyInputBytes
	next := model.Snapshot{
		Revision:       3,
		PluginPolicies: []model.PluginPolicy{def},
		Rules:          []model.HTTPRule{{ID: 1, Enabled: true, PolicyRef: &model.PolicyRef{ID: "waf-state"}}},
	}
	genCtx, err := module.NewGenerationContext(model.Snapshot{}, next)
	if err != nil {
		t.Fatal(err)
	}
	candidate, err := registry.PrepareGeneration(t.Context(), genCtx)
	if err != nil {
		t.Fatal(err)
	}
	if err := candidate.Ready(t.Context()); err != nil {
		t.Fatal(err)
	}
	view, _ := candidate.Publish()
	defer view.Destroy(context.Background())

	provider, ok := view.Resolve(ProviderEvaluator)
	if !ok {
		t.Fatal("missing evaluator provider")
	}
	evaluator := provider.(*GenerationEvaluator)
	instanceID := next.PluginPolicies[0].Stages[0].InstanceID
	if _, _, _, err := evaluator.state.compareAndSwap(instanceID, "waf:ban:e1:198.51.100.7", false, nil, []byte("lvl1"), 30*time.Second); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := evaluator.state.compareAndSwap(instanceID, "waf:q:s:1:198.51.100.7", false, nil, []byte("qps"), 30*time.Second); err != nil {
		t.Fatal(err)
	}

	mgr := DefaultPolicyStateManager()
	entries, truncated, err := mgr.ListPolicyState(instanceID, "waf:ban:", 200)
	if err != nil || truncated || len(entries) != 1 || entries[0].Key != "waf:ban:e1:198.51.100.7" {
		t.Fatalf("ListPolicyState = %+v truncated=%v err=%v", entries, truncated, err)
	}
	if _, _, err := mgr.ListPolicyState(instanceID, "waf:q:", 10); err == nil {
		t.Fatal("ListPolicyState accepted non-waf:ban: prefix")
	}
	if _, _, err := mgr.ListPolicyState(instanceID, "waf:ban:", 201); err == nil {
		t.Fatal("ListPolicyState accepted limit > 200")
	}
	if _, err := mgr.DeletePolicyState(instanceID, "waf:ban:"); err == nil {
		t.Fatal("DeletePolicyState accepted bare waf:ban: prefix")
	}
	deleted, err := mgr.DeletePolicyState(instanceID, "waf:ban:e1:198.51.100.7")
	if err != nil || !deleted {
		t.Fatalf("DeletePolicyState = %v, %v", deleted, err)
	}
	entries, _, err = mgr.ListPolicyState(instanceID, "waf:ban:", 200)
	if err != nil || len(entries) != 0 {
		t.Fatalf("ListPolicyState after delete = %+v, %v", entries, err)
	}
}
