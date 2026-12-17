package policy

import (
	"context"
	"encoding/binary"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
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
			h := newAllowedHost()
			for i := 0; i < increments; i++ {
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
