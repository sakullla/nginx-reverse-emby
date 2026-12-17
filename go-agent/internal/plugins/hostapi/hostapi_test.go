//go:build !integration

package hostapi

import (
	"context"
	"encoding/binary"
	"errors"
	"math"
	"strings"
	"sync"
	"testing"
	"time"

	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

type blockingQuota struct {
	started chan struct{}
	release chan struct{}
}

func (quota *blockingQuota) Consume(ctx context.Context, _ pluginsdk.HostCapabilityCall) error {
	close(quota.started)
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-quota.release:
		return nil
	}
}

type auditRecorder struct {
	events []AuditEvent
	err    error
}

func (recorder *auditRecorder) Audit(_ context.Context, event AuditEvent) error {
	recorder.events = append(recorder.events, event)
	return recorder.err
}

func TestHostAPIAuditAvailabilityNeverChangesAuthorizationOrProtectedHandles(t *testing.T) {
	capability := pluginsdk.CapabilityServiceRevocableResourceHandle
	target := pluginsdk.HostTarget{Kind: "relay", ID: "relay-1", ResourceGroupID: "group-1"}
	call := pluginsdk.HostCapabilityCall{PluginID: "official.reverse", InstanceID: "instance-1", Generation: "generation-1", Capability: capability, Actor: pluginsdk.HostActor{ID: "official.reverse", ResourceGroupID: "group-1"}, Target: target, QuotaMetric: "host.calls", QuotaUnits: 1}
	for _, test := range []struct {
		name    string
		deny    bool
		auditor Auditor
	}{
		{name: "allowed without auditor"},
		{name: "allowed with failed auditor", auditor: &auditRecorder{err: errors.New("audit store unavailable")}},
		{name: "denied without auditor", deny: true},
		{name: "denied with failed auditor", deny: true, auditor: &auditRecorder{err: errors.New("audit store unavailable")}},
	} {
		t.Run(test.name, func(t *testing.T) {
			quota, _ := NewCallQuota(2)
			authorizer := Authorizer{PluginID: call.PluginID, InstanceID: call.InstanceID, Generation: call.Generation, Declared: []pluginsdk.HostCapability{capability}, Granted: []pluginsdk.HostCapability{capability}, Actor: call.Actor, ActorCapabilities: []pluginsdk.HostCapability{capability}, Targets: []pluginsdk.HostTarget{target}, Quota: quota, Auditor: test.auditor}
			if test.deny {
				authorizer.Granted = nil
			}
			handles := NewResourceHandles()
			token, err := handles.Issue(t.Context(), authorizer, call, "protected-effect")
			if test.deny {
				if token != "" || !errors.Is(err, ErrDenied) || len(handles.handles) != 0 {
					t.Fatalf("denied Issue() = token %q error %v handles=%+v", token, err, handles.handles)
				}
				if !strings.Contains(err.Error(), "not_granted") || strings.Contains(err.Error(), "audit store unavailable") {
					t.Fatalf("audit failure changed denial reason: %v", err)
				}
			} else {
				if token == "" || err != nil || len(handles.handles) != 1 {
					t.Fatalf("allowed Issue() = token %q error %v handles=%+v", token, err, handles.handles)
				}
				if resolved, resolveErr := handles.Resolve(t.Context(), token, call); resolveErr != nil || resolved != "protected-effect" {
					t.Fatalf("Resolve() = %v, %v", resolved, resolveErr)
				}
			}
			if recorder, ok := test.auditor.(*auditRecorder); ok {
				if len(recorder.events) == 0 || recorder.events[0].Outcome != map[bool]string{false: "allowed", true: "denied"}[test.deny] {
					t.Fatalf("audit events = %+v", recorder.events)
				}
			}
		})
	}
}

func TestHostAPIAuthorizationChecksDeclarationGrantActorGroupTargetQuotaAndAudit(t *testing.T) {
	capability := pluginsdk.CapabilityPolicyTrustedSource
	target := pluginsdk.HostTarget{Kind: "http.rule", ID: "rule-1", ResourceGroupID: "group-1"}
	call := pluginsdk.HostCapabilityCall{PluginID: "official.ip-policy", InstanceID: "instance-1", Generation: "generation-1", Capability: capability, Actor: pluginsdk.HostActor{ID: "official.ip-policy", ResourceGroupID: "group-1"}, Target: target, QuotaMetric: "host.call", QuotaUnits: 1}
	quota, _ := NewCallQuota(1)
	audit := &auditRecorder{}
	authorizer := Authorizer{PluginID: call.PluginID, InstanceID: call.InstanceID, Generation: call.Generation, Declared: []pluginsdk.HostCapability{capability}, Granted: []pluginsdk.HostCapability{capability}, Actor: call.Actor, ActorCapabilities: []pluginsdk.HostCapability{capability}, Targets: []pluginsdk.HostTarget{target}, Quota: quota, Auditor: audit}
	if err := authorizer.Authorize(t.Context(), call); err != nil {
		t.Fatal(err)
	}
	if err := authorizer.Authorize(t.Context(), call); !errors.Is(err, ErrDenied) {
		t.Fatalf("quota overflow error = %v", err)
	}
	if len(audit.events) != 2 || audit.events[0].Outcome != "allowed" || audit.events[1].Reason != "quota_denied" {
		t.Fatalf("audit events = %+v", audit.events)
	}
	for _, mutate := range []func(*Authorizer, *pluginsdk.HostCapabilityCall){
		func(authorizer *Authorizer, _ *pluginsdk.HostCapabilityCall) { authorizer.Declared = nil },
		func(authorizer *Authorizer, _ *pluginsdk.HostCapabilityCall) { authorizer.Granted = nil },
		func(_ *Authorizer, call *pluginsdk.HostCapabilityCall) { call.Generation = "generation-2" },
		func(_ *Authorizer, call *pluginsdk.HostCapabilityCall) { call.Actor.ID = "other-actor" },
		func(authorizer *Authorizer, _ *pluginsdk.HostCapabilityCall) { authorizer.ActorCapabilities = nil },
		func(_ *Authorizer, call *pluginsdk.HostCapabilityCall) { call.Actor.ResourceGroupID = "group-2" },
		func(_ *Authorizer, call *pluginsdk.HostCapabilityCall) { call.Target.ID = "rule-2" },
	} {
		candidateCall := call
		candidateQuota, _ := NewCallQuota(1)
		candidate := Authorizer{PluginID: call.PluginID, InstanceID: call.InstanceID, Generation: call.Generation, Declared: []pluginsdk.HostCapability{capability}, Granted: []pluginsdk.HostCapability{capability}, Actor: call.Actor, ActorCapabilities: []pluginsdk.HostCapability{capability}, Targets: []pluginsdk.HostTarget{target}, Quota: candidateQuota, Auditor: &auditRecorder{}}
		mutate(&candidate, &candidateCall)
		if err := candidate.Authorize(t.Context(), candidateCall); !errors.Is(err, ErrDenied) {
			t.Fatalf("negative authorization error = %v", err)
		}
	}
}

func TestHostAPIAuthorizationProjectsL4RuleCapability(t *testing.T) {
	capability := pluginsdk.CapabilityL4Rule
	target := pluginsdk.HostTarget{Kind: "l4_rule", ID: "edge-a:7", ResourceGroupID: "group-1"}
	call := pluginsdk.HostCapabilityCall{PluginID: "official.l4-manager", InstanceID: "instance-1", Generation: "generation-1", Capability: capability, Actor: pluginsdk.HostActor{ID: "official.l4-manager", ResourceGroupID: "group-1"}, Target: target, QuotaMetric: "host.calls", QuotaUnits: 1}
	for _, test := range []struct {
		name     string
		declared []pluginsdk.HostCapability
		granted  []pluginsdk.HostCapability
		wantDeny bool
	}{
		{name: "declared and granted", declared: []pluginsdk.HostCapability{capability}, granted: []pluginsdk.HostCapability{capability}},
		{name: "not declared", granted: []pluginsdk.HostCapability{capability}, wantDeny: true},
		{name: "not granted", declared: []pluginsdk.HostCapability{capability}, wantDeny: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			quota, _ := NewCallQuota(4)
			audit := &auditRecorder{}
			authorizer := Authorizer{PluginID: call.PluginID, InstanceID: call.InstanceID, Generation: call.Generation, Declared: test.declared, Granted: test.granted, Actor: call.Actor, ActorCapabilities: []pluginsdk.HostCapability{capability}, Targets: []pluginsdk.HostTarget{target}, Quota: quota, Auditor: audit}
			err := authorizer.Authorize(t.Context(), call)
			if test.wantDeny {
				if !errors.Is(err, ErrDenied) {
					t.Fatalf("Authorize() error = %v, want denial", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Authorize() error = %v", err)
			}
			if len(audit.events) != 1 || audit.events[0].Outcome != "allowed" || audit.events[0].Call.Capability != capability {
				t.Fatalf("audit events = %+v", audit.events)
			}
		})
	}
}

func TestHostAPIAuthorizationProjectsChannelReverseCapability(t *testing.T) {
	capability := pluginsdk.CapabilityChannelReverse
	target := pluginsdk.HostTarget{Kind: "channel_session", ID: "edge-a:session-1", ResourceGroupID: "group-1"}
	call := pluginsdk.HostCapabilityCall{PluginID: "official.channel-manager", InstanceID: "instance-1", Generation: "generation-1", Capability: capability, Actor: pluginsdk.HostActor{ID: "official.channel-manager", ResourceGroupID: "group-1"}, Target: target, QuotaMetric: "host.calls", QuotaUnits: 1}
	for _, test := range []struct {
		name     string
		declared []pluginsdk.HostCapability
		granted  []pluginsdk.HostCapability
		wantDeny bool
	}{
		{name: "declared and granted", declared: []pluginsdk.HostCapability{capability}, granted: []pluginsdk.HostCapability{capability}},
		{name: "not declared", granted: []pluginsdk.HostCapability{capability}, wantDeny: true},
		{name: "not granted", declared: []pluginsdk.HostCapability{capability}, wantDeny: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			quota, _ := NewCallQuota(4)
			audit := &auditRecorder{}
			authorizer := Authorizer{PluginID: call.PluginID, InstanceID: call.InstanceID, Generation: call.Generation, Declared: test.declared, Granted: test.granted, Actor: call.Actor, ActorCapabilities: []pluginsdk.HostCapability{capability}, Targets: []pluginsdk.HostTarget{target}, Quota: quota, Auditor: audit}
			err := authorizer.Authorize(t.Context(), call)
			if test.wantDeny {
				if !errors.Is(err, ErrDenied) {
					t.Fatalf("Authorize() error = %v, want denial", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Authorize() error = %v", err)
			}
			if len(audit.events) != 1 || audit.events[0].Outcome != "allowed" || audit.events[0].Call.Capability != capability {
				t.Fatalf("audit events = %+v", audit.events)
			}
		})
	}
}

func TestHostAPICapabilityRevocableHandleBindsOwnerAndFencesDrainAndTargetRotation(t *testing.T) {
	capability := pluginsdk.CapabilityServiceRevocableResourceHandle
	target := pluginsdk.HostTarget{Kind: "relay", ID: "relay-1", ResourceGroupID: "group-1"}
	call := pluginsdk.HostCapabilityCall{PluginID: "official.reverse", InstanceID: "instance-1", Generation: "generation-1", Capability: capability, Actor: pluginsdk.HostActor{ID: "official.reverse", ResourceGroupID: "group-1"}, Target: target, QuotaMetric: "host.calls", QuotaUnits: 1}
	quota, _ := NewCallQuota(16)
	authorizer := Authorizer{PluginID: call.PluginID, InstanceID: call.InstanceID, Generation: call.Generation, Declared: []pluginsdk.HostCapability{capability}, Granted: []pluginsdk.HostCapability{capability}, Actor: call.Actor, ActorCapabilities: []pluginsdk.HostCapability{capability}, Targets: []pluginsdk.HostTarget{target}, Quota: quota, Auditor: &auditRecorder{}}
	handles := NewResourceHandles()
	resource := &struct{ ID string }{ID: "core-relay"}
	token, err := handles.Issue(t.Context(), authorizer, call, resource)
	if err != nil {
		t.Fatal(err)
	}
	if resolved, err := handles.Resolve(t.Context(), token, call); err != nil || resolved != resource {
		t.Fatalf("Resolve() = (%v, %v)", resolved, err)
	}
	wrong := call
	wrong.Generation = "generation-2"
	if _, err := handles.Resolve(t.Context(), token, wrong); !errors.Is(err, ErrDenied) {
		t.Fatalf("cross-generation Resolve() error = %v", err)
	}
	handles.RevokeGeneration(call.InstanceID, call.Generation)
	if _, err := handles.Resolve(t.Context(), token, call); !errors.Is(err, ErrDenied) {
		t.Fatalf("Resolve(after drain) error = %v", err)
	}
	if _, err := handles.Issue(t.Context(), authorizer, call, resource); !errors.Is(err, ErrDenied) {
		t.Fatalf("Issue(after drain) error = %v", err)
	}

	call.Generation = "generation-2"
	authorizer.Generation = call.Generation
	handles = NewResourceHandles()
	token, err = handles.Issue(t.Context(), authorizer, call, resource)
	if err != nil {
		t.Fatal(err)
	}
	handles.RevokeTarget(target)
	if _, err := handles.Resolve(t.Context(), token, call); !errors.Is(err, ErrDenied) {
		t.Fatalf("Resolve(after target rotation) error = %v", err)
	}
	replacement := &struct{ ID string }{ID: "replacement-relay"}
	replacementToken, err := handles.Issue(t.Context(), authorizer, call, replacement)
	if err != nil {
		t.Fatalf("Issue(after target rotation) error = %v", err)
	}
	if resolved, err := handles.Resolve(t.Context(), replacementToken, call); err != nil || resolved != replacement {
		t.Fatalf("Resolve(replacement target) = (%v, %v)", resolved, err)
	}
}

func TestHostAPICapabilityRevokeCancelsLeaseWithoutWaitingForQuota(t *testing.T) {
	capability := pluginsdk.CapabilityServiceRevocableResourceHandle
	target := pluginsdk.HostTarget{Kind: "relay", ID: "relay-1", ResourceGroupID: "group-1"}
	call := pluginsdk.HostCapabilityCall{PluginID: "official.reverse", InstanceID: "instance-1", Generation: "generation-1", Capability: capability, Actor: pluginsdk.HostActor{ID: "official.reverse", ResourceGroupID: "group-1"}, Target: target, QuotaMetric: "host.calls", QuotaUnits: 1}
	quota, _ := NewCallQuota(16)
	authorizer := Authorizer{PluginID: call.PluginID, InstanceID: call.InstanceID, Generation: call.Generation, Declared: []pluginsdk.HostCapability{capability}, Granted: []pluginsdk.HostCapability{capability}, Actor: call.Actor, ActorCapabilities: []pluginsdk.HostCapability{capability}, Targets: []pluginsdk.HostTarget{target}, Quota: quota, Auditor: &auditRecorder{}}
	handles := NewResourceHandles()
	token, err := handles.Issue(t.Context(), authorizer, call, "resource")
	if err != nil {
		t.Fatal(err)
	}
	handles.handles[token].authorizer.Quota = &blockingQuota{started: make(chan struct{}), release: make(chan struct{})}
	blocking := handles.handles[token].authorizer.Quota.(*blockingQuota)
	done := make(chan error, 1)
	go func() {
		_, resolveErr := handles.Resolve(context.Background(), token, call)
		done <- resolveErr
	}()
	<-blocking.started
	revoked := make(chan struct{})
	go func() { handles.RevokeGeneration(call.InstanceID, call.Generation); close(revoked) }()
	select {
	case <-revoked:
	case <-time.After(time.Second):
		t.Fatal("RevokeGeneration waited for external quota owner")
	}
	select {
	case err := <-done:
		if !errors.Is(err, ErrDenied) {
			t.Fatalf("Resolve() error = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("canceled handle lease did not return")
	}
}

func TestAtomicStateCompareAndSwapValueConcurrencyAndTTLEviction(t *testing.T) {
	state, err := NewAtomicState(AtomicStateLimits{
		TotalEntries:     4,
		NamespaceEntries: 2,
		TotalBytes:       128,
		NamespaceBytes:   64,
		KeyBytes:         32,
		ValueBytes:       32,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Insert absent entry fails if expectedPresent=true.
	swapped, current, present, err := state.CompareAndSwapValue("ns", "k1", true, []byte("v0"), []byte("v1"), 0)
	if err != nil || swapped || present || len(current) != 0 {
		t.Fatalf("absent CAS(expectedPresent=true) = swapped=%v present=%v current=%q err=%v", swapped, present, current, err)
	}
	// Insert absent entry succeeds when expectedPresent=false.
	swapped, current, present, err = state.CompareAndSwapValue("ns", "k1", false, nil, []byte("v1"), 0)
	if err != nil || !swapped || !present || string(current) != "v1" {
		t.Fatalf("absent CAS(expectedPresent=false) = swapped=%v present=%v current=%q err=%v", swapped, present, current, err)
	}
	// Mismatched expected returns current value without mutating.
	swapped, current, present, err = state.CompareAndSwapValue("ns", "k1", true, []byte("wrong"), []byte("v2"), 0)
	if err != nil || swapped || !present || string(current) != "v1" {
		t.Fatalf("mismatched CAS = swapped=%v present=%v current=%q err=%v", swapped, present, current, err)
	}

	// Concurrent CAS counter increments must not lose updates.
	const workers = 8
	const perWorker = 25
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			for j := 0; j < perWorker; j++ {
				for {
					cur, found := state.Get("ns", "counter")
					var next uint64 = 1
					if found && len(cur) == 8 {
						next = binary.BigEndian.Uint64(cur) + 1
					}
					buf := make([]byte, 8)
					binary.BigEndian.PutUint64(buf, next)
					ok, _, _, casErr := state.CompareAndSwapValue("ns", "counter", found, cur, buf, 0)
					if casErr != nil {
						t.Errorf("concurrent CAS error: %v", casErr)
						return
					}
					if ok {
						break
					}
				}
			}
		}()
	}
	wg.Wait()
	finalBytes, ok := state.Get("ns", "counter")
	if !ok || len(finalBytes) != 8 || binary.BigEndian.Uint64(finalBytes) != workers*perWorker {
		t.Fatalf("final counter = %v (ok=%v), want %d", finalBytes, ok, workers*perWorker)
	}

	// TTL eviction reclaims capacity for new keys.
	ttlState, err := NewAtomicState(AtomicStateLimits{
		TotalEntries: 1, NamespaceEntries: 1, TotalBytes: 64, NamespaceBytes: 64, KeyBytes: 32, ValueBytes: 32,
	})
	if err != nil {
		t.Fatal(err)
	}
	swapped, _, _, err = ttlState.CompareAndSwapValue("ns", "ephemeral", false, nil, []byte("a"), 15*time.Millisecond)
	if err != nil || !swapped {
		t.Fatalf("ephemeral insert = swapped=%v err=%v", swapped, err)
	}
	if _, _, _, err := ttlState.CompareAndSwapValue("ns", "other", false, nil, []byte("b"), 0); !errors.Is(err, ErrAtomicStateCapacity) {
		t.Fatalf("expected capacity error before expiry, got %v", err)
	}
	time.Sleep(25 * time.Millisecond)
	if _, found := ttlState.Get("ns", "ephemeral"); found {
		t.Fatal("expired key was still returned by Get")
	}
	swapped, _, _, err = ttlState.CompareAndSwapValue("ns", "other", false, nil, []byte("b"), 0)
	if err != nil || !swapped {
		t.Fatalf("insert after TTL eviction failed: swapped=%v err=%v", swapped, err)
	}
}

func TestAtomicStateLargeTTLSaturatesWithoutSignedOverflow(t *testing.T) {
	clock := NewMonotonicClock()
	// Simulate positive uptime so now + math.MaxInt64 would overflow signed int64 without saturation.
	clock.last.Store(int64(time.Hour))
	state, err := NewAtomicStateWithClock(AtomicStateLimits{
		TotalEntries: 4, NamespaceEntries: 4, TotalBytes: 256, NamespaceBytes: 256, KeyBytes: 32, ValueBytes: 32,
	}, clock)
	if err != nil {
		t.Fatal(err)
	}
	swapped, cur, present, err := state.CompareAndSwapValue("ns", "max-ttl", false, nil, []byte("alive"), time.Duration(math.MaxInt64))
	if err != nil || !swapped || !present || string(cur) != "alive" {
		t.Fatalf("max-TTL insert = swapped=%v present=%v cur=%q err=%v", swapped, present, cur, err)
	}
	if deadline := state.expires["ns"]["max-ttl"]; deadline != math.MaxInt64 {
		t.Fatalf("saturated deadline = %d, want math.MaxInt64 (%d)", deadline, int64(math.MaxInt64))
	}
	got, found := state.Get("ns", "max-ttl")
	if !found || string(got) != "alive" {
		t.Fatalf("max-TTL key prematurely expired: found=%v val=%q", found, got)
	}
}

func TestAtomicStateListByPrefixAndDeleteRespectsNamespacePrefixTTLAndLimit(t *testing.T) {
	state, err := NewAtomicState(AtomicStateLimits{
		TotalEntries: 16, NamespaceEntries: 8, TotalBytes: 1024, NamespaceBytes: 512, KeyBytes: 64, ValueBytes: 64,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := state.CompareAndSwapValue("inst-a", "waf:ban:e1:198.51.100.2", false, nil, []byte("lvl2"), 30*time.Second); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := state.CompareAndSwapValue("inst-a", "waf:ban:e1:198.51.100.1", false, nil, []byte("lvl1"), 60*time.Second); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := state.CompareAndSwapValue("inst-a", "waf:ban:e1:expired", false, nil, []byte("old"), 10*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := state.CompareAndSwapValue("inst-a", "waf:q:s:1:198.51.100.1", false, nil, []byte("qps"), 60*time.Second); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := state.CompareAndSwapValue("inst-b", "waf:ban:e1:203.0.113.9", false, nil, []byte("other"), 60*time.Second); err != nil {
		t.Fatal(err)
	}
	time.Sleep(25 * time.Millisecond)

	entries, truncated := state.ListByPrefix("inst-a", "waf:ban:", 10)
	if truncated || len(entries) != 2 {
		t.Fatalf("ListByPrefix = %+v (truncated=%v), want 2 live entries", entries, truncated)
	}
	if entries[0].Key != "waf:ban:e1:198.51.100.1" || string(entries[0].Value) != "lvl1" || entries[0].TTLMs == 0 {
		t.Fatalf("entries[0] = %+v", entries[0])
	}
	if entries[1].Key != "waf:ban:e1:198.51.100.2" || string(entries[1].Value) != "lvl2" || entries[1].TTLMs == 0 {
		t.Fatalf("entries[1] = %+v", entries[1])
	}

	// Limit truncation.
	limited, truncated := state.ListByPrefix("inst-a", "waf:ban:", 1)
	if !truncated || len(limited) != 1 || limited[0].Key != "waf:ban:e1:198.51.100.1" {
		t.Fatalf("limited ListByPrefix = %+v truncated=%v", limited, truncated)
	}

	// Delete isolates namespaces and returns false for missing keys.
	if state.Delete("inst-a", "waf:ban:e1:203.0.113.9") {
		t.Fatal("Delete removed key from foreign namespace")
	}
	if !state.Delete("inst-a", "waf:ban:e1:198.51.100.1") {
		t.Fatal("Delete returned false for existing live key")
	}
	if state.Delete("inst-a", "waf:ban:e1:198.51.100.1") {
		t.Fatal("second Delete returned true for already-deleted key")
	}
	if _, found := state.Get("inst-a", "waf:ban:e1:198.51.100.1"); found {
		t.Fatal("deleted key still visible in Get")
	}
	if _, found := state.Get("inst-b", "waf:ban:e1:203.0.113.9"); !found {
		t.Fatal("foreign namespace key was affected")
	}
}
