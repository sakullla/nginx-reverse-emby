//go:build !integration

package hostapi

import (
	"context"
	"errors"
	"testing"
	"time"

	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

type auditRecorder struct {
	events []AuditEvent
	err    error
}

func (recorder *auditRecorder) Audit(_ context.Context, event AuditEvent) error {
	recorder.events = append(recorder.events, event)
	return recorder.err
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
