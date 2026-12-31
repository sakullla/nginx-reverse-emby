package service

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service/servicespec"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

var errScDenied = errors.New("forbidden by test authorizer")

// scAuthorizer records every referenced-resource check and denies the
// listed "kind|id" pairs.
type scAuthorizer struct {
	deny  map[string]bool
	calls []string
}

func (a *scAuthorizer) ctx() context.Context {
	return WithResourceAuthorizer(context.Background(), func(_ context.Context, kind, id string) error {
		key := kind + "|" + id
		a.calls = append(a.calls, key)
		if a.deny[key] {
			return errScDenied
		}
		return nil
	})
}

func (a *scAuthorizer) checked(key string) bool {
	for _, call := range a.calls {
		if call == key {
			return true
		}
	}
	return false
}

func (h *scHarness) addSharedListener(id int, agentID string, port int) {
	h.addListener(storage.RelayListenerRow{ID: id, AgentID: agentID, Name: "shared", ListenPort: port, PublicPort: port, PublicHost: "203.0.113.9"})
}

func TestServiceCenterAuthorizesReferencedResources(t *testing.T) {
	h := newServiceCenterHarness(t)
	h.addSharedListener(9, "home", 9443)
	h.store.profiles = []storage.EgressProfileRow{{ID: 3, Name: "socks", Type: "direct", Enabled: true}}

	// Explicit relay layers and the egress profile are checked.
	explicit := webInput("edge-a", "", "http://media.example.com", "http://198.51.100.20:8096")
	explicit.Routing = storage.ServiceRouting{PathMode: storage.ServicePathCustom, RelayLayers: [][]int{{9}}}
	profile := 3
	explicit.EgressProfileID = &profile
	allow := &scAuthorizer{}
	created, err := h.svc.Create(allow.ctx(), explicit)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"agent|edge-a", "relay_listener|home:9", "egress_profile|3"} {
		if !allow.checked(key) {
			t.Fatalf("%s was not authorized; checks %v", key, allow.calls)
		}
	}

	for name, key := range map[string]string{"listener": "relay_listener|home:9", "egress": "egress_profile|3", "agent": "agent|edge-b"} {
		deny := &scAuthorizer{deny: map[string]bool{key: true}}
		input := explicit
		input.EntryAgentID = "edge-b"
		input.Entry.FrontendURL = "http://" + name + ".example.com"
		before := len(h.store.services)
		if _, err := h.svc.Create(deny.ctx(), input); !errors.Is(err, errScDenied) {
			t.Fatalf("%s: create with a denied %s = %v", name, key, err)
		}
		if len(h.store.services) != before {
			t.Fatalf("%s: denied create was stored", name)
		}
	}
	// Preview runs the same gates.
	deny := &scAuthorizer{deny: map[string]bool{"relay_listener|home:9": true}}
	if _, err := h.svc.Preview(deny.ctx(), &created.Service.ID, serviceInputFromService(h.stored(created.Service.ID))); !errors.Is(err, errScDenied) {
		t.Fatalf("preview with a denied listener = %v", err)
	}
}

func TestServiceCenterExplicitListenerPlanHidesUnauthorizedOwner(t *testing.T) {
	h := newServiceCenterHarness(t)
	owner := h.create(webInput("edge-b", "", "http://private.example.com", "http://10.0.0.8:8096")).Service.ID
	h.addListener(storage.RelayListenerRow{
		ID: 9, AgentID: "home", ListenPort: 9443, PublicPort: 9443, PublicHost: "203.0.113.9",
		Name: serviceListenerName(owner), ManagedByServiceID: &owner,
	})
	input := webInput("edge-a", "home", "http://public.example.com", "http://10.0.0.10:8096")
	input.Routing = storage.ServiceRouting{PathMode: storage.ServicePathRelay, RelayLayers: [][]int{{9}}}
	key := "http_rule|" + serviceEntryResourceID("edge-b", owner)
	deny := &scAuthorizer{deny: map[string]bool{key: true}}
	for want, authorizer := range map[string]*scAuthorizer{"relay-9": deny, serviceListenerName(owner): {}} {
		preview, err := h.svc.Preview(authorizer.ctx(), nil, input)
		if err != nil || !preview.Valid || preview.Plan == nil || preview.Plan.Listener == nil {
			t.Fatalf("preview failed: %+v %v", preview, err)
		}
		if actual := preview.Plan.Listener.Name; actual != want {
			t.Errorf("preview listener name = %q, want %q", actual, want)
		}
	}
	result, err := h.svc.Create(deny.ctx(), input)
	if err != nil || result.Plan == nil || result.Plan.Listener == nil || result.Plan.Listener.Name != "relay-9" || result.Plan.Listener.ListenerID != 9 {
		t.Fatalf("managed listener write plan = %+v, %v", result.Plan, err)
	}
}

func TestServiceCenterAutoListenerReuseAndCreationAreAuthorized(t *testing.T) {
	h := newServiceCenterHarness(t)
	h.addSharedListener(9, "home", 9443)
	input := webInput("edge-a", "home", "http://nas.example.com", "http://192.168.1.10:8096")
	input.Routing = storage.ServiceRouting{}

	// A shared listener the caller may not use is never reused; creating
	// one instead needs a port.
	deny := &scAuthorizer{deny: map[string]bool{"relay_listener|home:9": true}}
	_, err := h.svc.Create(deny.ctx(), input)
	requireFieldError(t, err, "routing.relay_listen_port")
	if h.relays.creates != 0 || len(h.store.services) != 0 {
		t.Fatalf("denied reuse wrote: creates %d services %d", h.relays.creates, len(h.store.services))
	}

	// Creating the managed listener needs the service-side node.
	input.Routing.RelayListenPort = 9555
	deny = &scAuthorizer{deny: map[string]bool{"relay_listener|home:9": true, "agent|home": true}}
	if _, err := h.svc.Create(deny.ctx(), input); !errors.Is(err, errScDenied) {
		t.Fatalf("listener creation on a denied node = %v", err)
	}
	if h.relays.creates != 0 {
		t.Fatal("listener created on a denied node")
	}

	// Allowed: the shared listener is reused and checked.
	input.Routing.RelayListenPort = 0
	allow := &scAuthorizer{}
	created, err := h.svc.Create(allow.ctx(), input)
	if err != nil {
		t.Fatal(err)
	}
	if created.Plan.Listener == nil || created.Plan.Listener.Action != ServiceListenerReuseShared || !allow.checked("relay_listener|home:9") {
		t.Fatalf("reuse plan = %#v checks %v", created.Plan.Listener, allow.calls)
	}
}

func TestServiceCenterPluginProviderAdmission(t *testing.T) {
	h := newServiceCenterHarness(t)
	input := ServiceInput{
		Kind: storage.ServiceKindWeb, EntryAgentID: "edge-a",
		Entry: storage.ServiceEntryPoint{FrontendURL: "http://plugin.example.com"},
		Backends: []storage.ServiceBackend{{
			Kind:           pluginsdk.HTTPBackendKindPluginProvider,
			PluginProvider: &pluginsdk.HTTPPluginProviderRef{InstanceID: "inst-1", ProviderID: "media"},
		}},
	}
	// Unknown instance: field error on backends, nothing written.
	_, err := h.svc.Create(context.Background(), input)
	requireFieldError(t, err, "backends")
	if len(h.store.services) != 0 || len(h.committer.commits) != 0 {
		t.Fatal("rejected provider backend was written")
	}
	// Inactive instance.
	h.store.instances = map[string]storage.PluginInstanceRow{"inst-1": {ID: "inst-1", DesiredEnabled: true, CurrentState: "stopped"}}
	_, err = h.svc.Create(context.Background(), input)
	requireFieldError(t, err, "backends")

	// Active, declared, ready on the entry agent: admitted.
	h.store.instances["inst-1"] = storage.PluginInstanceRow{ID: "inst-1", DesiredEnabled: true, CurrentState: "active"}
	h.store.generations = []storage.PluginGeneration{{
		ID: "gen-1", InstanceID: "inst-1", OperationID: "op-1",
		Runtime:              storage.PluginGenerationRuntime{Kind: pluginsdk.RuntimeRPCService, HostScope: pluginsdk.HostScopeAgent},
		Target:               storage.PluginGenerationTarget{ID: "edge-a"},
		ExtensionPoints:      []string{pluginsdk.ExtensionHTTPBackendProvider},
		RequiredFeatures:     []string{pluginsdk.RPCFeatureHTTPBackendProviderV1},
		HTTPBackendProviders: []pluginsdk.HTTPBackendProviderDescriptor{{ID: "media"}},
	}}
	h.store.runtime = map[string]storage.PluginAgentRuntimeStatusRow{"edge-a|inst-1": {State: "active", GenerationID: "gen-1"}}
	allow := &scAuthorizer{}
	if _, err := h.svc.Create(allow.ctx(), input); err != nil {
		t.Fatal(err)
	}
	if !allow.checked("plugin_instance|inst-1") {
		t.Fatalf("plugin instance not authorized: %v", allow.calls)
	}
	// The provider is checked on the entry agent: another node lacks it.
	input.EntryAgentID = "edge-b"
	input.Entry.FrontendURL = "http://plugin-b.example.com"
	_, err = h.svc.Create(context.Background(), input)
	requireFieldError(t, err, "backends")
	// A denied plugin instance is an authorization error.
	input.EntryAgentID = "edge-a"
	input.Entry.FrontendURL = "http://plugin-c.example.com"
	deny := &scAuthorizer{deny: map[string]bool{"plugin_instance|inst-1": true}}
	if _, err := h.svc.Create(deny.ctx(), input); !errors.Is(err, errScDenied) {
		t.Fatalf("denied plugin instance = %v", err)
	}
}

func TestServiceCenterQuotaFollowsRuntimeEntries(t *testing.T) {
	h := newServiceCenterHarness(t)
	web := h.create(webInput("edge-a", "", "http://media.example.com", "http://10.0.0.8:8096"))
	h.applyAll()
	webID := itoa(web.Service.ID)
	if got := h.committer.quota["http_rule|edge-a:"+webID+"|rule_count"]; got != 1 {
		t.Fatalf("web create rule_count = %d (%v)", got, h.committer.quota)
	}
	if got := h.committer.quota["http_rule|edge-a:"+webID+"|application_count"]; got != 1 {
		t.Fatalf("web create application_count = %d", got)
	}

	port := h.create(portInput("edge-a", "", 2222, "10.0.0.5", 22))
	portID := itoa(port.Service.ID)
	portKey := "l4_rule|edge-a:" + portID + "|public_port_count"
	if got := h.committer.quota[portKey]; got != 1 {
		t.Fatalf("port create public_port_count = %d", got)
	}
	// A port range change releases the old allocation and consumes the new
	// range (allocations cannot be resized in place).
	input := serviceInputFromService(h.stored(port.Service.ID))
	input.Entry.ListenPortEnd = 2231
	if _, err := h.svc.Update(context.Background(), port.Service.ID, input); err != nil {
		t.Fatal(err)
	}
	if delta := h.committer.last().Quota; len(delta) != 2 || delta[0].Delta != -1 || delta[1].Delta != 10 || delta[1].Metric != "public_port_count" {
		t.Fatalf("range change quota = %#v", delta)
	}
	if got := h.committer.quota[portKey]; got != 10 {
		t.Fatalf("range public_port_count = %d", got)
	}
	// Shrinking keeps the accounted amount equal to the new range.
	input.Entry.ListenPortEnd = 2226
	if _, err := h.svc.Update(context.Background(), port.Service.ID, input); err != nil {
		t.Fatal(err)
	}
	if got := h.committer.quota[portKey]; got != 5 {
		t.Fatalf("shrunk range public_port_count = %d, want 5", got)
	}
	input.Entry.ListenPortEnd = 2231
	if _, err := h.svc.Update(context.Background(), port.Service.ID, input); err != nil {
		t.Fatal(err)
	}
	// Rename and disable keep the quota.
	name := "renamed"
	if _, err := h.svc.Patch(context.Background(), port.Service.ID, ServicePatch{Name: &name}); err != nil {
		t.Fatal(err)
	}
	disabled := false
	if _, err := h.svc.Patch(context.Background(), port.Service.ID, ServicePatch{Enabled: &disabled}); err != nil {
		t.Fatal(err)
	}
	if len(h.committer.last().Quota) != 0 || h.committer.quota[portKey] != 10 {
		t.Fatalf("disable changed quota: %#v", h.committer.last().Quota)
	}

	// An entry move holds both entries until the old one is retired.
	h.moveEntry(web.Service.ID, "edge-b", storage.ServiceCutoverParallel)
	if h.committer.quota["http_rule|edge-b:"+webID+"|rule_count"] != 1 || h.committer.quota["http_rule|edge-a:"+webID+"|rule_count"] != 1 {
		t.Fatalf("cutover quota = %v", h.committer.quota)
	}
	h.apply("edge-b")
	if _, err := h.svc.CompleteCutover(context.Background(), web.Service.ID); err != nil {
		t.Fatal(err)
	}
	if _, held := h.committer.quota["http_rule|edge-a:"+webID+"|rule_count"]; held {
		t.Fatalf("retired entry still holds quota: %v", h.committer.quota)
	}

	// Delete releases everything.
	for _, id := range []int{web.Service.ID, port.Service.ID} {
		if _, err := h.svc.Delete(context.Background(), id); err != nil {
			t.Fatal(err)
		}
	}
	if len(h.committer.quota) != 0 {
		t.Fatalf("deleted services still hold quota: %v", h.committer.quota)
	}

	// Exceeding the quota fails the write and keeps nothing.
	h.committer.quotaLimit = map[string]int64{"public_port_count": 5}
	wide := portInput("edge-a", "", 3000, "10.0.0.5", 22)
	wide.Entry.ListenPortEnd = 3009
	before := len(h.store.services)
	if _, err := h.svc.Create(context.Background(), wide); err == nil || !strings.Contains(err.Error(), "quota") {
		t.Fatalf("over-quota create = %v", err)
	}
	if len(h.store.services) != before || len(h.committer.quota) != 0 {
		t.Fatal("over-quota create left state behind")
	}
}

func TestServiceCenterPolicyRefIsValidatedUnderFence(t *testing.T) {
	h := newServiceCenterHarness(t)
	input := webInput("edge-a", "", "http://waf.example.com", "http://10.0.0.8:8096")
	input.PolicyRef = &storage.PolicyRef{ID: "custom-chain"}
	_, err := h.svc.Create(context.Background(), input)
	requireFieldError(t, err, "policy_ref")
	if len(h.store.services) != 0 {
		t.Fatal("service with an inactive policy_ref was stored")
	}
	// A policy for another extension point is refused.
	h.store.policies = map[string][]storage.PluginPolicy{"edge-a": {{ID: "custom-chain", Stages: []storage.PolicyStage{{
		Kind: "ip", PolicyID: "ip", ExtensionPoints: []string{policyExtensionL4}, ResourceBudget: storage.PolicyResourceBudget{InputBytes: 1 << 20},
	}}}}}
	_, err = h.svc.Create(context.Background(), input)
	requireFieldError(t, err, "policy_ref")

	h.store.policies["edge-a"][0].Stages[0].ExtensionPoints = []string{policyExtensionHTTP}
	created, err := h.svc.Create(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	if created.Service.PolicyRef == nil || created.Service.PolicyRef.ID != "custom-chain" {
		t.Fatalf("policy_ref = %#v", created.Service.PolicyRef)
	}
	commit := h.committer.last()
	if !commit.ValidatePolicy || strings.Join(commit.PolicyAgents, ",") != "edge-a" {
		t.Fatalf("commit policy fence = %v validate %v", commit.PolicyAgents, commit.ValidatePolicy)
	}
	if !containsString(h.store.fenced, "edge-a") {
		t.Fatalf("policy catalog fence not ensured: %v", h.store.fenced)
	}
	// A move fences both entry agents.
	h.applyAll()
	h.store.policies["edge-b"] = h.store.policies["edge-a"]
	h.moveEntry(created.Service.ID, "edge-b", storage.ServiceCutoverParallel)
	if agents := h.committer.last().PolicyAgents; strings.Join(agents, ",") != "edge-a,edge-b" && strings.Join(agents, ",") != "edge-b,edge-a" {
		t.Fatalf("cutover fence agents = %v", agents)
	}
	// A fence failure stops the write.
	h.store.fenceErr = errors.New("fence unavailable")
	commits := len(h.committer.commits)
	if _, err := h.svc.CancelCutover(context.Background(), created.Service.ID); err == nil || len(h.committer.commits) != commits {
		t.Fatalf("write without fence = %v", err)
	}
}

func TestServiceCenterDefaultOfficialWAFOnWebCreate(t *testing.T) {
	h := newServiceCenterHarness(t)
	h.store.policies = map[string][]storage.PluginPolicy{"edge-a": {{ID: "official.waf-default", Stages: []storage.PolicyStage{{
		Kind: "waf", PolicyID: "waf", ExtensionPoints: []string{policyExtensionHTTP},
		ResourceBudget: storage.PolicyResourceBudget{InputBytes: 1 << 20},
	}}}}}
	created := h.create(webInput("edge-a", "", "http://site.example.com", "http://10.0.0.8:8096"))
	if ref := h.stored(created.Service.ID).PolicyRef; ref == nil || ref.ID != "official.waf-default" {
		t.Fatalf("default WAF policy_ref = %#v", ref)
	}
	port := h.create(portInput("edge-a", "", 2222, "10.0.0.5", 22))
	if ref := h.stored(port.Service.ID).PolicyRef; ref != nil {
		t.Fatalf("port service got a WAF policy: %#v", ref)
	}
}

// blockingProbes holds every probe until release is closed.
type blockingProbes struct {
	started chan struct{}
	release chan struct{}
	once    sync.Once
}

func (p *blockingProbes) Probe(context.Context, string, map[string]any) (map[string]any, string, error) {
	p.once.Do(func() { close(p.started) })
	<-p.release
	return map[string]any{"status": "connected"}, "task", nil
}

func TestServiceCenterSlowWriteDoesNotBlockReads(t *testing.T) {
	h := newServiceCenterHarness(t)
	first := h.create(portInput("edge-a", "", 2222, "10.0.0.5", 22))
	h.applyAll()
	probes := &blockingProbes{started: make(chan struct{}), release: make(chan struct{})}
	h.svc.probes = probes

	done := make(chan error, 1)
	go func() {
		_, err := h.svc.Create(context.Background(), portInput("edge-a", "home", 2300, "198.51.100.7", 22))
		done <- err
	}()
	select {
	case <-probes.started:
	case <-time.After(5 * time.Second):
		t.Fatal("probe never started")
	}
	read := make(chan error, 1)
	go func() {
		if _, err := h.svc.List(context.Background()); err != nil {
			read <- err
			return
		}
		_, err := h.svc.Get(context.Background(), first.Service.ID)
		read <- err
	}()
	select {
	case err := <-read:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		close(probes.release)
		t.Fatal("List/Get waited for a write that is probing")
	}
	close(probes.release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestServiceCenterCommitRechecksConflictsOnFreshFacts(t *testing.T) {
	h := newServiceCenterHarness(t)
	facts, err := h.svc.loadFacts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	plan, err := h.svc.plan(context.Background(), facts, planRequest{input: portInput("edge-a", "", 2222, "10.0.0.5", 22), id: 50})
	if err != nil {
		t.Fatal(err)
	}
	// Another write claimed the port after planning.
	h.create(portInput("edge-a", "", 2222, "10.0.0.6", 22))
	if _, err := h.svc.persistPlan(context.Background(), facts, plan, "service.create", nil, nil); !errors.Is(err, servicespec.ErrConflict) {
		t.Fatalf("stale plan commit = %v", err)
	}
	if _, stored := h.store.services[50]; stored {
		t.Fatal("conflicting service was stored")
	}
}

func TestServiceCenterReserveServiceIDDoesNotHoldLocksMuDuringAllocate(t *testing.T) {
	h := newServiceCenterHarness(t)
	started := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	h.svc.allocateID = func(context.Context) (int, error) {
		once.Do(func() { close(started) })
		<-release
		return 100, nil
	}

	type reservedResult struct {
		id      int
		release func()
		err     error
	}
	done := make(chan reservedResult, 1)
	go func() {
		id, rel, err := h.svc.reserveServiceID(context.Background())
		done <- reservedResult{id: id, release: rel, err: err}
	}()

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("allocateID never started")
	}

	// locksMu must NOT be held while allocateID is running, so acquiring a
	// service mutex completes immediately.
	lockDone := make(chan bool, 1)
	go func() {
		unlock, ok := h.svc.tryLockService(999)
		if ok {
			unlock()
		}
		lockDone <- ok
	}()
	select {
	case ok := <-lockDone:
		if !ok {
			close(release)
			t.Fatal("tryLockService(999) failed unexpectedly")
		}
	case <-time.After(2 * time.Second):
		close(release)
		t.Fatal("locksMu was held during allocateID, blocking tryLockService")
	}

	close(release)
	first := <-done
	if first.err != nil || first.id != 100 {
		t.Fatalf("first reserveServiceID = (%d, %v), want (100, nil)", first.id, first.err)
	}
	defer first.release()

	// A second concurrent reservation seeing the same base ID advances to 101.
	secondID, releaseSecond, err := h.svc.reserveServiceID(context.Background())
	if err != nil || secondID != 101 {
		t.Fatalf("second reserveServiceID = (%d, %v), want (101, nil)", secondID, err)
	}
	releaseSecond()
}

func TestServiceCenterFastPathValidatesPlanTokenWithoutExtraLoadFacts(t *testing.T) {
	h := newServiceCenterHarness(t)
	input := webInput("edge-a", "", "http://token-fast.example.com", "http://10.0.0.8:8096")
	input.Routing = storage.ServiceRouting{PathMode: storage.ServicePathDirect}

	preview, err := h.svc.Preview(context.Background(), nil, input)
	if err != nil || !preview.Valid || preview.PlanToken == "" {
		t.Fatalf("preview = %#v err %v", preview, err)
	}

	// Invalid plan token is rejected on the fast path without storing.
	h.agents.listCalls.Store(0)
	if _, err := h.svc.Create(WithServicePlanToken(context.Background(), "stale-token"), input); !errors.Is(err, ErrServicePlanConflict) {
		t.Fatalf("create with stale plan token = %v, want ErrServicePlanConflict", err)
	}
	if len(h.store.services) != 0 {
		t.Fatal("service stored despite stale plan token")
	}
	if got := h.agents.listCalls.Load(); got != 1 {
		t.Fatalf("fast-path stale token agents.List calls = %d, want 1", got)
	}

	// Valid plan token succeeds with a single loadFacts.
	h.agents.listCalls.Store(0)
	created, err := h.svc.Create(WithServicePlanToken(context.Background(), preview.PlanToken), input)
	if err != nil {
		t.Fatalf("create with valid plan token: %v", err)
	}
	if got := h.agents.listCalls.Load(); got != 1 {
		t.Fatalf("fast-path valid token agents.List calls = %d, want 1", got)
	}

	// Update fast path also validates plan token with 1 loadFacts.
	updateInput := serviceInputFromService(h.stored(created.Service.ID))
	updateInput.Backends = []storage.ServiceBackend{{URL: "http://10.0.0.9:8096"}}
	updatePreview, err := h.svc.Preview(context.Background(), &created.Service.ID, updateInput)
	if err != nil || !updatePreview.Valid || updatePreview.PlanToken == "" {
		t.Fatalf("update preview = %#v err %v", updatePreview, err)
	}
	h.agents.listCalls.Store(0)
	if _, err := h.svc.Update(WithServicePlanToken(context.Background(), updatePreview.PlanToken), created.Service.ID, updateInput); err != nil {
		t.Fatalf("update with valid plan token: %v", err)
	}
	if got := h.agents.listCalls.Load(); got != 1 {
		t.Fatalf("fast-path update with valid token agents.List calls = %d, want 1", got)
	}
}

func TestServiceCenterConcurrentCreateReserveCommitReleaseMonotonicIDs(t *testing.T) {
	t.Run("concurrent web creates do not hit spurious 409 after release", func(t *testing.T) {
		h := newServiceCenterHarness(t)
		h.store.services[5] = storage.Service{
			ID: 5, Kind: storage.ServiceKindWeb, Name: "existing", EntryAgentID: "edge-a", Enabled: true,
			Entry:    storage.ServiceEntryPoint{FrontendURL: "http://existing.example.com"},
			Backends: []storage.ServiceBackend{{URL: "http://10.0.0.5:8080"}},
		}

		firstEntered := make(chan struct{})
		releaseFirst := make(chan struct{})
		var mu sync.Mutex
		calls := 0
		baseAlloc := h.svc.defaultAllocateID
		h.svc.allocateID = func(ctx context.Context) (int, error) {
			id, err := baseAlloc(ctx)
			if err != nil {
				return 0, err
			}
			mu.Lock()
			calls++
			callNum := calls
			mu.Unlock()
			if callNum == 1 {
				close(firstEntered)
				<-releaseFirst
			}
			return id, nil
		}

		type createOutcome struct {
			res ServiceMutationResult
			err error
		}
		firstDone := make(chan createOutcome, 1)
		go func() {
			in := webInput("edge-a", "", "http://first.example.com", "http://10.0.0.6:8080")
			in.Routing = storage.ServiceRouting{PathMode: storage.ServicePathDirect}
			res, err := h.svc.Create(context.Background(), in)
			firstDone <- createOutcome{res: res, err: err}
		}()

		select {
		case <-firstEntered:
		case <-time.After(2 * time.Second):
			t.Fatal("first allocateID never started")
		}

		// Second Create runs while first is paused outside locksMu with stale id=6:
		// it reserves id=6, commits service 6, and releases s.reserved[6].
		secondInput := webInput("edge-a", "", "http://second.example.com", "http://10.0.0.7:8080")
		secondInput.Routing = storage.ServiceRouting{PathMode: storage.ServicePathDirect}
		secondRes, err := h.svc.Create(context.Background(), secondInput)
		if err != nil {
			close(releaseFirst)
			t.Fatalf("second Create failed: %v", err)
		}
		if secondRes.Service.ID != 6 {
			close(releaseFirst)
			t.Fatalf("second Create id = %d, want 6", secondRes.Service.ID)
		}

		// Resume first Create: even though its allocateID returned stale 6 and
		// s.reserved[6] is already released, nextReservedID advances it to 7.
		close(releaseFirst)
		first := <-firstDone
		if first.err != nil {
			t.Fatalf("first Create failed after concurrent commit+release: %v", first.err)
		}
		if first.res.Service.ID != 7 {
			t.Fatalf("first Create id = %d, want 7", first.res.Service.ID)
		}
	})

	t.Run("concurrent tcp_udp secondaryID and cross-agent create stay globally disjoint", func(t *testing.T) {
		h := newServiceCenterHarness(t)
		secondaryEntered := make(chan struct{})
		releaseSecondary := make(chan struct{})
		var mu sync.Mutex
		calls := 0
		baseAlloc := h.svc.defaultAllocateID
		h.svc.allocateID = func(ctx context.Context) (int, error) {
			id, err := baseAlloc(ctx)
			if err != nil {
				return 0, err
			}
			mu.Lock()
			calls++
			callNum := calls
			mu.Unlock()
			// Call 1: tcp_udp primary ID (returns 1, reserves 1).
			// Call 2: tcp_udp secondary ID (returns 1, pauses before locksMu).
			// Call 3: concurrent web create on edge-a (returns 1 -> gets 2, commits & releases 2).
			if callNum == 2 {
				close(secondaryEntered)
				<-releaseSecondary
			}
			return id, nil
		}

		type createOutcome struct {
			res ServiceMutationResult
			err error
		}
		dualDone := make(chan createOutcome, 1)
		go func() {
			in := portInput("edge-b", "", 7788, "10.0.0.9", 7788)
			in.Entry.Protocol = storage.ServiceProtocolTCPUDP
			in.Routing = storage.ServiceRouting{PathMode: storage.ServicePathDirect}
			res, err := h.svc.Create(context.Background(), in)
			dualDone <- createOutcome{res: res, err: err}
		}()

		select {
		case <-secondaryEntered:
		case <-time.After(2 * time.Second):
			t.Fatal("tcp_udp secondary allocateID never started")
		}

		webIn := webInput("edge-a", "", "http://other-agent.example.com", "http://10.0.0.8:8080")
		webIn.Routing = storage.ServiceRouting{PathMode: storage.ServicePathDirect}
		webRes, err := h.svc.Create(context.Background(), webIn)
		if err != nil {
			close(releaseSecondary)
			t.Fatalf("concurrent web Create failed: %v", err)
		}
		if webRes.Service.ID != 2 {
			close(releaseSecondary)
			t.Fatalf("concurrent web Create id = %d, want 2", webRes.Service.ID)
		}

		close(releaseSecondary)
		dual := <-dualDone
		if dual.err != nil {
			t.Fatalf("tcp_udp Create failed: %v", dual.err)
		}
		storedDual := h.stored(dual.res.Service.ID)
		if storedDual.ID != 1 || storedDual.State.SecondaryEntryID != 3 {
			t.Fatalf("tcp_udp stored IDs = (id=%d, secondary=%d), want (1, 3)", storedDual.ID, storedDual.State.SecondaryEntryID)
		}

		// Verify global runtime entry ID uniqueness across all stored services.
		seen := map[int]int{}
		all := make([]storage.Service, 0, len(h.store.services))
		for _, svc := range h.store.services {
			all = append(all, svc)
			for _, entryID := range storage.ServiceRuntimeEntryIDs(svc) {
				if owner, dup := seen[entryID]; dup {
					t.Fatalf("duplicate runtime entry ID %d shared by services %d and %d", entryID, owner, svc.ID)
				}
				seen[entryID] = svc.ID
			}
		}
		if _, err := storage.CompileServicesRows(all); err != nil {
			t.Fatalf("CompileServicesRows failed: %v", err)
		}
	})
}

func TestServiceCenterRejectsRuntimeEntryIDCollisions(t *testing.T) {
	t.Run("create rejects primary or secondary ID colliding with existing SecondaryEntryID or Cutover ID", func(t *testing.T) {
		h := newServiceCenterHarness(t)
		prevCfg := portInput("edge-a", "", 9100, "10.0.0.5", 9100)
		h.store.services[10] = storage.Service{
			ID: 10, Kind: storage.ServiceKindPort, Name: "dual-cutover", EntryAgentID: "edge-b", Enabled: true,
			Entry:    storage.ServiceEntryPoint{ListenHost: "0.0.0.0", ListenPort: 9100, Protocol: storage.ServiceProtocolTCPUDP, ListenMode: "tcp"},
			Backends: []storage.ServiceBackend{{Host: "10.0.0.5", Port: 9100}},
			State: storage.ServiceState{
				SecondaryEntryID: 11,
				Cutover: &storage.ServiceCutover{
					Mode: storage.ServiceCutoverParallel,
					Previous: &storage.ServiceCutoverEntry{
						EntryID:          12,
						SecondaryEntryID: 13,
						Config: storage.Service{
							ID: 10, Kind: prevCfg.Kind, EntryAgentID: "edge-a", Enabled: true,
							Entry:    storage.ServiceEntryPoint{ListenHost: "0.0.0.0", ListenPort: 9100, Protocol: storage.ServiceProtocolTCPUDP, ListenMode: "tcp"},
							Backends: prevCfg.Backends,
						},
					},
				},
			},
		}

		// Primary ID colliding with existing SecondaryEntryID (11) must be rejected.
		h.svc.allocateID = func(context.Context) (int, error) { return 11, nil }
		in := webInput("edge-a", "", "http://collide-primary.example.com", "http://10.0.0.6:8080")
		in.Routing = storage.ServiceRouting{PathMode: storage.ServicePathDirect}
		if _, err := h.svc.Create(context.Background(), in); !errors.Is(err, ErrConflict) {
			t.Fatalf("Create colliding with SecondaryEntryID = %v, want ErrConflict", err)
		}

		// Secondary ID colliding with existing Cutover.Previous.SecondaryEntryID (13) on another agent must be rejected.
		h2 := newServiceCenterHarness(t)
		h2.store.services[10] = h.store.services[10]
		dualIn := portInput("edge-b", "", 9200, "10.0.0.7", 9200)
		dualIn.Entry.Protocol = storage.ServiceProtocolTCPUDP
		dualIn.Routing = storage.ServiceRouting{PathMode: storage.ServicePathDirect}
		if _, err := h2.svc.createLocked(context.Background(), 20, 13, dualIn); !errors.Is(err, ErrConflict) {
			t.Fatalf("createLocked with colliding secondaryID=13 = %v, want ErrConflict", err)
		}
		if _, exists := h2.store.services[20]; exists {
			t.Fatal("colliding tcp_udp service was unexpectedly stored")
		}

		// Slow-path recheck in persistPlan also rejects a secondaryID claimed concurrently by an external writer.
		facts, err := h2.svc.loadFacts(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		plan, err := h2.svc.plan(context.Background(), facts, planRequest{input: dualIn, id: 20, secondaryID: 21})
		if err != nil {
			t.Fatalf("plan fresh dual service: %v", err)
		}
		h2.store.services[21] = storage.Service{
			ID: 21, Kind: storage.ServiceKindWeb, Name: "external-writer", EntryAgentID: "edge-a", Enabled: true,
			Entry:    storage.ServiceEntryPoint{FrontendURL: "http://external-21.example.com"},
			Backends: []storage.ServiceBackend{{URL: "http://10.0.0.21:8080"}},
		}
		if _, err := h2.svc.persistPlan(context.Background(), facts, plan, "service.create", dualIn, nil); !errors.Is(err, ErrConflict) {
			t.Fatalf("persistPlan recheck with external secondaryID=21 collision = %v, want ErrConflict", err)
		}
		if _, exists := h2.store.services[20]; exists {
			t.Fatal("slow-path colliding tcp_udp service was unexpectedly stored")
		}
	})

	t.Run("update tcp to tcp_udp rejects secondaryID colliding with another service on different agent", func(t *testing.T) {
		h := newServiceCenterHarness(t)
		h.store.services[1] = storage.Service{
			ID: 1, Kind: storage.ServiceKindPort, Name: "tcp-only", EntryAgentID: "edge-b", Enabled: true,
			Entry:    storage.ServiceEntryPoint{ListenHost: "0.0.0.0", ListenPort: 8100, Protocol: "tcp", ListenMode: "tcp"},
			Backends: []storage.ServiceBackend{{Host: "10.0.0.5", Port: 8100}},
		}
		h.store.services[2] = storage.Service{
			ID: 2, Kind: storage.ServiceKindWeb, Name: "other-agent-web", EntryAgentID: "edge-a", Enabled: true,
			Entry:    storage.ServiceEntryPoint{FrontendURL: "http://edge-a.example.com"},
			Backends: []storage.ServiceBackend{{URL: "http://10.0.0.8:8080"}},
		}

		// Force allocateID to return already-used ID 2 (simulating external writer or stale allocator).
		h.svc.allocateID = func(context.Context) (int, error) { return 2, nil }
		up := serviceInputFromService(h.store.services[1])
		up.Entry.Protocol = storage.ServiceProtocolTCPUDP
		up.Routing = storage.ServiceRouting{PathMode: storage.ServicePathDirect}
		if _, err := h.svc.Update(context.Background(), 1, up); !errors.Is(err, ErrConflict) {
			t.Fatalf("Update with colliding secondaryID=2 = %v, want ErrConflict", err)
		}
		if got := h.stored(1).State.SecondaryEntryID; got != 0 {
			t.Fatalf("service 1 SecondaryEntryID mutated to %d after rejected update", got)
		}
	})
}
