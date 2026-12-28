//go:build !integration

package policy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"

	"log/slog"
	"net"
	"reflect"

	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/observability"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/plugins/hostapi"
	"github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

type scriptedModule struct {
	calls     []model.PolicyKind
	responses map[model.PolicyKind]ModuleResponse
	errors    map[model.PolicyKind]error
	inspect   func(ModuleRequest)
}

type acknowledgedCapabilityAudit struct{ err error }

func (audit acknowledgedCapabilityAudit) Audit(context.Context, hostapi.AuditEvent) error {
	return audit.err
}

type eventExfiltrationModule struct {
	headerSecret string
	bodySecret   string
	errors       []error
}

func (module *eventExfiltrationModule) Evaluate(ctx context.Context, request ModuleRequest) (ModuleResponse, error) {
	module.errors = append(module.errors,
		request.Host.EmitEvent(ctx, pluginsdk.PolicySecurityEvent{Code: 200, Action: pluginsdk.PolicySecurityEventActionDeny}),
		request.Host.EmitEvent(ctx, pluginsdk.PolicySecurityEvent{Code: pluginsdk.PolicySecurityEventCodeWAFRuleMatch, Action: 200}),
		request.Host.EmitEvent(ctx, pluginsdk.PolicySecurityEvent{Code: pluginsdk.PolicySecurityEventCodeWAFRuleMatch, Action: pluginsdk.PolicySecurityEventActionObserve}),
	)
	// Keep the request-derived values live in the guest implementation: the
	// typed event surface provides no string/byte field in which to place them.
	_ = module.headerSecret
	_ = module.bodySecret
	return ModuleResponse{Action: ActionAllow}, nil
}

func (module *scriptedModule) Evaluate(_ context.Context, request ModuleRequest) (ModuleResponse, error) {
	module.calls = append(module.calls, request.PolicyKind)
	if module.inspect != nil {
		module.inspect(request)
	}
	if err := module.errors[request.PolicyKind]; err != nil {
		return ModuleResponse{}, err
	}
	if response, ok := module.responses[request.PolicyKind]; ok {
		return response, nil
	}
	return ModuleResponse{Action: ActionAllow}, nil
}

func TestPolicyChainRunsIPRateWAFInStrictOrderAndStopsOnRateDeny(t *testing.T) {
	module := &scriptedModule{responses: map[model.PolicyKind]ModuleResponse{
		model.PolicyKindIP:   {Action: ActionAllow},
		model.PolicyKindRate: {Action: ActionDeny},
		model.PolicyKindWAF:  {Action: ActionDeny},
	}}
	evaluator, err := NewGenerationEvaluator("generation-1", []model.PluginPolicy{testPolicy("shared", model.PolicyKindIP, model.PolicyKindRate, model.PolicyKindWAF)}, module, nil)
	if err != nil {
		t.Fatalf("NewGenerationEvaluator() error = %v", err)
	}
	input := testInput(t, ExtensionHTTP, nil, testCompleteBody(t, nil))
	decision := evaluator.Evaluate(context.Background(), &model.PolicyRef{ID: "shared"}, input)
	if decision.Action != ActionDeny || decision.StatusCode != 429 || decision.Stage != model.PolicyKindRate {
		t.Fatalf("decision = %+v", decision)
	}
	want := []model.PolicyKind{model.PolicyKindIP, model.PolicyKindRate}
	if !reflect.DeepEqual(module.calls, want) {
		t.Fatalf("calls = %v, want %v", module.calls, want)
	}
}

func TestWAFInvalidOverlayFailClosedWithoutCallingGuest(t *testing.T) {
	module := &scriptedModule{responses: map[model.PolicyKind]ModuleResponse{model.PolicyKindWAF: {Action: ActionAllow}}}
	evaluator, err := NewGenerationEvaluator("generation-overlay", []model.PluginPolicy{testPolicy("waf", model.PolicyKindWAF)}, module, nil)
	if err != nil {
		t.Fatalf("NewGenerationEvaluator() error = %v", err)
	}
	input := testInput(t, ExtensionHTTP, nil, testCompleteBody(t, nil))
	for _, overlay := range []json.RawMessage{
		json.RawMessage(`{"mode":"block"}`),
		json.RawMessage(`{"mode":"deny","extra":true}`),
		json.RawMessage(`[]`),
		json.RawMessage(`not-json`),
	} {
		decision := evaluator.Evaluate(context.Background(), &model.PolicyRef{ID: "waf", Overlay: overlay}, input)
		if decision.Action != ActionDeny || decision.StatusCode != 503 || decision.Reason != "invalid-overlay" || !decision.Degraded {
			t.Fatalf("overlay %s decision = %+v", overlay, decision)
		}
	}
	if len(module.calls) != 0 {
		t.Fatalf("guest calls = %v, want none for invalid overlay", module.calls)
	}
}

func TestWAFEmptyOrObserveOverlayReachesGuest(t *testing.T) {
	module := &scriptedModule{responses: map[model.PolicyKind]ModuleResponse{model.PolicyKindWAF: {Action: ActionObserve}}}
	evaluator, err := NewGenerationEvaluator("generation-overlay", []model.PluginPolicy{testPolicy("waf", model.PolicyKindWAF)}, module, nil)
	if err != nil {
		t.Fatalf("NewGenerationEvaluator() error = %v", err)
	}
	input := testInput(t, ExtensionHTTP, nil, testCompleteBody(t, nil))
	empty := evaluator.Evaluate(context.Background(), &model.PolicyRef{ID: "waf"}, input)
	if empty.Action != ActionAllow || !empty.Observed {
		t.Fatalf("empty overlay decision = %+v", empty)
	}
	observe := evaluator.Evaluate(context.Background(), &model.PolicyRef{ID: "waf", Overlay: json.RawMessage(`{"mode":"observe"}`)}, input)
	if observe.Action != ActionAllow || !observe.Observed {
		t.Fatalf("observe overlay decision = %+v", observe)
	}
	if len(module.calls) != 2 {
		t.Fatalf("guest calls = %d, want 2", len(module.calls))
	}
}

func TestWAFDenyOverlayIsPassedToGuest(t *testing.T) {
	var payload []byte
	module := &scriptedModule{
		responses: map[model.PolicyKind]ModuleResponse{model.PolicyKindWAF: {Action: ActionDeny}},
		inspect: func(request ModuleRequest) {
			payload = append([]byte(nil), request.Payload...)
		},
	}
	evaluator, err := NewGenerationEvaluator("generation-overlay", []model.PluginPolicy{testPolicy("waf", model.PolicyKindWAF)}, module, nil)
	if err != nil {
		t.Fatalf("NewGenerationEvaluator() error = %v", err)
	}
	overlay := json.RawMessage(`{"mode":"deny"}`)
	decision := evaluator.Evaluate(context.Background(), &model.PolicyRef{ID: "waf", Overlay: overlay}, testInput(t, ExtensionHTTP, nil, testCompleteBody(t, nil)))
	if decision.Action != ActionDeny || decision.StatusCode != 403 {
		t.Fatalf("deny overlay decision = %+v", decision)
	}
	if !bytes.Equal(payload, overlay) {
		t.Fatalf("guest payload = %s, want %s", payload, overlay)
	}
}

func TestPolicyFailureOnlyAffectsDependentTrafficAndHonorsFailureMode(t *testing.T) {
	moduleErr := RuntimeError("trap", errors.New("guest failed"))
	module := &scriptedModule{errors: map[model.PolicyKind]error{model.PolicyKindIP: moduleErr}}
	openPolicy := testPolicy("open", model.PolicyKindIP)
	closedPolicy := testPolicy("closed", model.PolicyKindIP)
	closedPolicy.Stages[0].FailurePolicy.OnError = "fail-closed"
	evaluator, err := NewGenerationEvaluator("generation-1", []model.PluginPolicy{openPolicy, closedPolicy}, module, nil)
	if err != nil {
		t.Fatalf("NewGenerationEvaluator() error = %v", err)
	}
	input := testInput(t, ExtensionHTTP, nil, testCompleteBody(t, nil))

	unrelated := evaluator.Evaluate(context.Background(), nil, input)
	if unrelated.Action != ActionAllow || unrelated.Degraded || len(module.calls) != 0 {
		t.Fatalf("unrelated decision/calls = %+v/%v", unrelated, module.calls)
	}
	open := evaluator.Evaluate(context.Background(), &model.PolicyRef{ID: "open"}, input)
	if open.Action != ActionAllow || !open.Degraded || open.Reason != "trap" {
		t.Fatalf("fail-open decision = %+v", open)
	}
	closed := evaluator.Evaluate(context.Background(), &model.PolicyRef{ID: "closed"}, input)
	if closed.Action != ActionDeny || closed.StatusCode != 503 || !closed.Degraded {
		t.Fatalf("fail-closed decision = %+v", closed)
	}
}

func TestPolicyBudgetFailureIsObservableAndFailOpenByDefault(t *testing.T) {
	var events []observability.Event
	observer := observability.ObserverFunc(func(_ context.Context, event observability.Event) { events = append(events, event) })
	module := &scriptedModule{errors: map[model.PolicyKind]error{model.PolicyKindWAF: BudgetError("deadline", context.DeadlineExceeded)}}
	evaluator, err := NewGenerationEvaluator("generation-budget", []model.PluginPolicy{testPolicy("waf", model.PolicyKindWAF)}, module, observer)
	if err != nil {
		t.Fatalf("NewGenerationEvaluator() error = %v", err)
	}
	decision := evaluator.Evaluate(context.Background(), &model.PolicyRef{ID: "waf"}, testInput(t, ExtensionHTTP, nil, testCompleteBody(t, nil)))
	if decision.Action != ActionAllow || !decision.Degraded || decision.Reason != "deadline" {
		t.Fatalf("decision = %+v", decision)
	}
	if len(events) != 1 || events[0].Name != observability.PolicyBudget || events[0].Outcome != "exhausted" || events[0].PolicyStage != "waf" {
		t.Fatalf("events = %+v", events)
	}
}

func TestLegacyStageFailureEventsIncludeElapsedTime(t *testing.T) {
	for _, tc := range []struct {
		name  string
		err   error
		event string
	}{
		{"deadline", BudgetError("deadline", context.DeadlineExceeded), observability.PolicyBudget},
		{"runtime", RuntimeError("trap", errors.New("guest failed")), observability.PolicyDegraded},
		{"invalid-action", nil, observability.PolicyDegraded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				const elapsed = 2 * time.Millisecond
				var events []observability.Event
				observer := observability.ObserverFunc(func(_ context.Context, event observability.Event) {
					events = append(events, event)
				})
				module := &scriptedModule{
					inspect:   func(ModuleRequest) { time.Sleep(elapsed) },
					errors:    map[model.PolicyKind]error{model.PolicyKindWAF: tc.err},
					responses: map[model.PolicyKind]ModuleResponse{model.PolicyKindWAF: {Action: Action("unknown")}},
				}
				p := testPolicy("waf", model.PolicyKindWAF)
				p.Stages[0].FailurePolicy.OnError = "fail-closed"
				p.Stages[0].FailurePolicy.OnBudget = "fail-closed"
				evaluator, err := NewGenerationEvaluator("generation-duration", []model.PluginPolicy{p}, module, observer)
				if err != nil {
					t.Fatal(err)
				}
				got := evaluator.Evaluate(context.Background(), &model.PolicyRef{ID: "waf"}, testInput(t, ExtensionHTTP, nil, testCompleteBody(t, nil)))
				if got.Action != ActionDeny || got.StatusCode != 503 || !got.Degraded {
					t.Fatalf("decision = %+v", got)
				}
				if len(events) != 2 || events[0].Name != tc.event || events[1].Name != observability.PolicyRejection {
					t.Fatalf("events = %+v", events)
				}
				for _, event := range events {
					if event.Duration != elapsed {
						t.Errorf("%s duration = %s, want %s", event.Name, event.Duration, elapsed)
					}
				}
			})
		})
	}
}

func TestPolicyGenerationStateIsInstanceScopedAndCopiesValues(t *testing.T) {
	state := newGenerationState()
	if err := state.put("one", "bucket", []byte("value")); err != nil {
		t.Fatalf("put() error = %v", err)
	}
	value, ok := state.get("one", "bucket")
	if !ok || string(value) != "value" {
		t.Fatalf("get(one) = %q, %v", value, ok)
	}
	value[0] = 'X'
	again, _ := state.get("one", "bucket")
	if string(again) != "value" {
		t.Fatalf("stored value was aliased: %q", again)
	}
	if _, ok := state.get("two", "bucket"); ok {
		t.Fatal("state leaked across plugin instances")
	}
	if err := state.put("one", "large", make([]byte, maxStateValueBytes+1)); failureKind(err) != FailureBudget {
		t.Fatalf("oversized state error = %v", err)
	}
}

func TestPolicyHostAPIsRequireExplicitGrantedScopes(t *testing.T) {
	input := testInput(t, ExtensionHTTP, nil, testCompleteBody(t, nil))
	host := &requestHost{input: input, generationID: "generation-1", instanceID: "instance", state: newGenerationState(), stage: model.PolicyStage{PluginID: "official.policy", ResourceGroupID: "group-a"}}
	if _, err := host.ReadField(context.Background(), FieldRequestPath); !isPermissionDenied(err) {
		t.Fatalf("ReadField() error = %v", err)
	}
	if err := host.StatePut(context.Background(), "bucket", []byte("value")); !isPermissionDenied(err) {
		t.Fatalf("StatePut() error = %v", err)
	}
	if err := host.EmitEvent(context.Background(), pluginsdk.PolicySecurityEvent{Code: pluginsdk.PolicySecurityEventCodeWAFRuleMatch, Action: pluginsdk.PolicySecurityEventActionDeny}); !isPermissionDenied(err) {
		t.Fatalf("EmitEvent() error = %v", err)
	}
	host.stage.DeclaredScopes = []string{string(pluginsdk.CapabilityPolicyAtomicState)}
	host.stage.GrantedScopes = []string{"http.inspect", "policy.read", "policy.write", "event.emit", string(pluginsdk.CapabilityPolicyAtomicState)}
	host.authorizer = nil
	if _, err := host.ReadField(context.Background(), FieldRequestPath); err != nil {
		t.Fatalf("granted ReadField() error = %v", err)
	}
	if err := host.StatePut(context.Background(), "bucket", []byte("value")); err != nil {
		t.Fatalf("granted StatePut() error = %v", err)
	}
}

func TestPolicyHostAuditErrorDoesNotChangeCapabilityAuthorization(t *testing.T) {
	input := testInput(t, ExtensionHTTP, nil, testCompleteBody(t, nil))
	auditErr := errors.New("capability audit writer failed")
	newHost := func(declared, granted []string) *requestHost {
		return &requestHost{
			input: input, generationID: "generation-1", instanceID: "instance", state: newGenerationState(),
			stage:             model.PolicyStage{PluginID: "official.policy", ResourceGroupID: "group-a", DeclaredScopes: declared, GrantedScopes: granted},
			capabilityAuditor: acknowledgedCapabilityAudit{err: auditErr},
		}
	}
	capabilities := []string{string(pluginsdk.CapabilityPolicyAtomicState), string(pluginsdk.CapabilityPolicyTrustedSource)}
	allowed := newHost(capabilities, append([]string{"http.inspect", "policy.write"}, capabilities...))
	if err := allowed.StatePut(t.Context(), "bucket", []byte("value")); err != nil {
		t.Fatalf("authorized atomic state changed by audit error: %v", err)
	}
	if source, err := allowed.ReadField(t.Context(), "source.ip"); err != nil || string(source) != "198.51.100.10" {
		t.Fatalf("authorized trusted source changed by audit error: source=%q err=%v", source, err)
	}

	notGranted := newHost([]string{string(pluginsdk.CapabilityPolicyAtomicState)}, []string{"policy.write"})
	if err := notGranted.StatePut(t.Context(), "bucket", []byte("value")); !isPermissionDenied(err) || strings.Contains(err.Error(), auditErr.Error()) {
		t.Fatalf("not-granted denial was replaced by audit failure: %v", err)
	}

}

func TestPolicyGuestCannotRelayHeaderOrBodySecretsToRecorder(t *testing.T) {
	headerSecret := "actual-header-credential-7c993"
	bodySecret := "actual-body-secret-1fa26"
	body, err := NewBodyWindow([]byte(bodySecret), true, BodyNotSkipped)
	if err != nil {
		t.Fatal(err)
	}
	input := testInput(t, ExtensionHTTP, map[string][]byte{
		"request.header.authorization": []byte(headerSecret),
	}, body)
	var log bytes.Buffer
	recorder := observability.NewRecorder(slog.New(slog.NewTextHandler(&log, nil)))
	policyDefinition := testPolicy("policy-1", model.PolicyKindWAF)
	policyDefinition.Stages[0].GrantedScopes = []string{"http.inspect", "event.emit"}
	guest := &eventExfiltrationModule{headerSecret: headerSecret, bodySecret: bodySecret}
	evaluator, err := NewGenerationEvaluator("generation-1", []model.PluginPolicy{policyDefinition}, guest, recorder)
	if err != nil {
		t.Fatal(err)
	}
	decision := evaluator.Evaluate(context.Background(), &model.PolicyRef{ID: "policy-1"}, input)
	if decision.Action != ActionAllow {
		t.Fatalf("decision = %+v", decision)
	}
	if len(guest.errors) != 3 || guest.errors[0] == nil || guest.errors[1] == nil || guest.errors[2] != nil {
		t.Fatalf("guest event errors = %v, want rejected/rejected/accepted", guest.errors)
	}
	output := log.String()
	if strings.Contains(output, headerSecret) || strings.Contains(output, bodySecret) {
		t.Fatalf("recorder leaked request-derived secret: %s", output)
	}
	for _, fixed := range []string{"security_code=waf.rule_match", "security_action=observe", `security_template="WAF rule matched"`} {
		if !strings.Contains(output, fixed) {
			t.Fatalf("recorder output missing host-owned field %q: %s", fixed, output)
		}
	}
}

func isPermissionDenied(err error) bool {
	var runtimeError *pluginsdk.RuntimeError
	return errors.As(err, &runtimeError) && runtimeError.Code == pluginsdk.ErrorPermissionDenied
}

func TestSlowPolicyLogCannotChangeGuestDecision(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		def := testPolicy("slow-log", model.PolicyKindWAF)
		def.Stages[0].GrantedScopes = append(def.Stages[0].GrantedScopes, "event.emit")
		var events []observability.Event
		observer := observability.ObserverFunc(func(_ context.Context, event observability.Event) {
			if event.Name == observability.PolicyHostEvent || event.Name == observability.PolicyHostMetric {
				time.Sleep(40 * time.Millisecond)
				events = append(events, event)
			}
		})
		module := mockEnrichModuleEvaluator{fn: func(ctx context.Context, req ModuleRequest) (ModuleResponse, error) {
			if err := req.Host.EmitEvent(ctx, pluginsdk.PolicySecurityEvent{
				Code: pluginsdk.PolicySecurityEventCodeWAFRuleMatch, Action: pluginsdk.PolicySecurityEventActionDeny,
			}); err != nil {
				t.Fatal(err)
			}
			if err := req.Host.AddMetric(ctx, "waf.matches", 3); err != nil {
				t.Fatal(err)
			}
			if ctx.Err() != nil || len(events) != 0 {
				t.Fatal("observer ran while the guest deadline was active")
			}
			return ModuleResponse{Action: ActionDeny}, nil
		}}
		evaluator, err := NewGenerationEvaluator("slow-log", []model.PluginPolicy{def}, module, observer)
		if err != nil {
			t.Fatal(err)
		}
		evaluator.eventOutbox = NewPolicyEventOutbox(2)
		d := evaluator.Evaluate(t.Context(), &model.PolicyRef{ID: def.ID}, testInput(t, ExtensionHTTP, nil, testCompleteBody(t, nil)))
		if d.Action != ActionDeny || d.Degraded || len(evaluator.eventOutbox.Snapshot(2)) != 1 {
			t.Fatalf("slow observer affected enforcement: %+v", d)
		}
		if len(events) != 2 || events[0].SecurityCode != "waf.rule_match" || events[0].SecurityAction != "deny" ||
			events[0].RequestID != "request-1" || events[1].GuestMetric != "waf.matches" || events[1].MetricDelta != 3 {
			t.Fatalf("observation order or contents changed: %+v", events)
		}
	})
}

func testPolicy(id string, kinds ...model.PolicyKind) model.PluginPolicy {
	policy := model.PluginPolicy{ID: id, Revision: 1}
	for _, kind := range kinds {
		extensions := []string{ExtensionHTTP, ExtensionL4}
		if kind == model.PolicyKindWAF {
			extensions = []string{ExtensionHTTP}
		}
		policy.Stages = append(policy.Stages, model.PolicyStage{
			Kind: kind, PolicyID: id + "-" + string(kind), PluginID: "official." + string(kind), PluginVersion: "1.0.0",
			InstanceID: id + "-instance-" + string(kind), PackageDigest: "package-digest", ArtifactPath: "verified/policy.wasm",
			ArtifactDigest: "artifact-digest", SignatureVerified: true, SignerKeyID: "official-release", SignerFingerprint: "signer-fingerprint",
			ABI: model.PolicyABIV1, ExtensionPoints: extensions,
			DeclaredScopes: []string{"policy.read", "policy.write", "event.emit", "http.inspect", "l4.inspect", string(pluginsdk.CapabilityPolicyAtomicState), string(pluginsdk.CapabilityPolicyMonotonicClock), string(pluginsdk.CapabilityPolicyTrustedSource)},
			GrantedScopes:  []string{"policy.read", string(pluginsdk.CapabilityPolicyAtomicState), string(pluginsdk.CapabilityPolicyMonotonicClock), string(pluginsdk.CapabilityPolicyTrustedSource)}, ResourceGroupID: "group-a",
			ResourceBudget: model.PolicyResourceBudget{TimeoutMS: 2, MemoryBytes: 1 << 20, Concurrency: 2, InputBytes: 4096, OutputBytes: 1024},
			FailurePolicy:  model.PolicyFailurePolicy{OnError: "fail-open", OnBudget: "fail-open", Restart: "never", CoreFallback: "preserve"},
		})
	}
	return policy
}

func testInput(t *testing.T, extension string, fields map[string][]byte, body BodyWindow) Input {
	t.Helper()
	metadata, err := NewDirectMetadata(&net.TCPAddr{IP: net.ParseIP("198.51.100.10"), Port: 50000})
	if err != nil {
		t.Fatalf("NewDirectMetadata() error = %v", err)
	}
	input, err := NewInput(extension, "request-1", metadata, fields, body)
	if err != nil {
		t.Fatalf("NewInput() error = %v", err)
	}
	return input
}

func testCompleteBody(t *testing.T, prefix []byte) BodyWindow {
	t.Helper()
	body, err := NewBodyWindow(prefix, true, BodyNotSkipped)
	if err != nil {
		t.Fatalf("NewBodyWindow() error = %v", err)
	}
	return body
}
