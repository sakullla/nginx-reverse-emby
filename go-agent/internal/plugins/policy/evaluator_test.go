package policy

import (
	"context"
	"net"
	"reflect"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

type scriptedModule struct {
	calls     []model.PolicyKind
	responses map[model.PolicyKind]ModuleResponse
	errors    map[model.PolicyKind]error
	inspect   func(ModuleRequest)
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
