package embedded

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"strings"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/module"
	pluginpolicy "github.com/sakullla/nginx-reverse-emby/go-agent/internal/plugins/policy"
	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

type embeddedPolicyStateTestFactory struct {
	evalFn func(context.Context, pluginpolicy.ModuleRequest) (pluginpolicy.ModuleResponse, error)
}

func (f embeddedPolicyStateTestFactory) PrepareGeneration(_ context.Context, _ pluginpolicy.GenerationSpec) (pluginpolicy.GenerationRuntime, error) {
	return embeddedPolicyStateTestRuntime{evalFn: f.evalFn}, nil
}

type embeddedPolicyStateTestRuntime struct {
	evalFn func(context.Context, pluginpolicy.ModuleRequest) (pluginpolicy.ModuleResponse, error)
}

func (r embeddedPolicyStateTestRuntime) Evaluate(ctx context.Context, req pluginpolicy.ModuleRequest) (pluginpolicy.ModuleResponse, error) {
	return r.evalFn(ctx, req)
}
func (embeddedPolicyStateTestRuntime) Ready(context.Context) error { return nil }
func (embeddedPolicyStateTestRuntime) Close(context.Context) error { return nil }

func TestEmbeddedHandlePolicyStateTaskListDeleteAndValidation(t *testing.T) {
	scopes := []string{
		"http.inspect",
		"policy.read",
		string(pluginsdk.CapabilityPolicyAtomicState),
		string(pluginsdk.CapabilityPolicyMonotonicClock),
	}
	stage := model.PolicyStage{
		Kind:              model.PolicyKindWAF,
		PolicyID:          "waf-embedded",
		PluginID:          "waf",
		PluginVersion:     "1.0.0",
		InstanceID:        "waf-embedded-inst",
		PackageDigest:     strings.Repeat("a", 64),
		ArtifactPath:      "waf.wasm",
		ArtifactDigest:    strings.Repeat("b", 64),
		SignatureVerified: true,
		SignerKeyID:       "key-1",
		SignerFingerprint: strings.Repeat("c", 64),
		ABI:               model.PolicyABIV1,
		ExtensionPoints:   []string{pluginpolicy.ExtensionHTTP},
		DeclaredScopes:    scopes,
		GrantedScopes:     scopes,
		ResourceGroupID:   "default",
		ResourceBudget: model.PolicyResourceBudget{
			TimeoutMS:   20,
			MemoryBytes: pluginsdk.PolicyV1MaxMemoryBytes,
			Concurrency: 2,
			InputBytes:  pluginpolicy.MaxPolicyInputBytes,
			OutputBytes: pluginpolicy.MaxPolicyOutputBytes,
		},
		FailurePolicy: model.PolicyFailurePolicy{
			OnError:      "fail-closed",
			OnBudget:     "fail-closed",
			Restart:      "never",
			CoreFallback: "preserve",
		},
	}

	factory := embeddedPolicyStateTestFactory{
		evalFn: func(ctx context.Context, req pluginpolicy.ModuleRequest) (pluginpolicy.ModuleResponse, error) {
			casHost := req.Host.(pluginsdk.PolicyAtomicStateHost)
			if _, err := casHost.StateCompareAndSwap(ctx, pluginsdk.PolicyStateCASRequest{
				Key:             "waf:ban:entry-1:198.51.100.7",
				ExpectedPresent: false,
				NewValue:        []byte(`{"level":2}`),
				TTLMilliseconds: 60_000,
			}); err != nil {
				return pluginpolicy.ModuleResponse{}, err
			}
			if _, err := casHost.StateCompareAndSwap(ctx, pluginsdk.PolicyStateCASRequest{
				Key:             "waf:q:s:1:198.51.100.7",
				ExpectedPresent: false,
				NewValue:        []byte("qps"),
				TTLMilliseconds: 60_000,
			}); err != nil {
				return pluginpolicy.ModuleResponse{}, err
			}
			return pluginpolicy.ModuleResponse{Action: pluginpolicy.ActionAllow}, nil
		},
	}

	registry := module.NewRegistry()
	if err := registry.Register(pluginpolicy.NewModule(factory, nil)); err != nil {
		t.Fatal(err)
	}
	next := model.Snapshot{
		Revision: 1,
		PluginPolicies: []model.PluginPolicy{{
			ID:       "waf-embedded",
			Revision: 1,
			Stages:   []model.PolicyStage{stage},
		}},
		Rules: []model.HTTPRule{{ID: 1, Enabled: true, PolicyRef: &model.PolicyRef{ID: "waf-embedded"}}},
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

	provider, ok := view.Resolve(pluginpolicy.ProviderEvaluator)
	if !ok {
		t.Fatal("missing evaluator provider")
	}
	evaluator := provider.(pluginpolicy.Evaluator)
	meta, err := pluginpolicy.NewDirectMetadata(&net.TCPAddr{IP: net.ParseIP("198.51.100.7"), Port: 12345})
	if err != nil {
		t.Fatal(err)
	}
	body, err := pluginpolicy.NewBodyWindow(nil, true, pluginpolicy.BodyNotSkipped)
	if err != nil {
		t.Fatal(err)
	}
	input, err := pluginpolicy.NewInput(pluginpolicy.ExtensionHTTP, "req-1", meta, map[string][]byte{
		pluginpolicy.FieldRequestPath: []byte("/test"),
	}, body)
	if err != nil {
		t.Fatal(err)
	}
	if decision := evaluator.Evaluate(t.Context(), &model.PolicyRef{ID: "waf-embedded"}, input); decision.Action != pluginpolicy.ActionAllow {
		t.Fatalf("Evaluate() = %+v, want allow", decision)
	}

	var rt *Runtime
	listResult, err := rt.HandlePolicyStateTask(t.Context(), TaskTypePolicyStateList, map[string]any{
		"instance_id": "waf-embedded-inst",
		"action":      pluginsdk.PolicyStateManageActionList,
		"prefix":      "waf:ban:",
		"limit":       50,
	})
	if err != nil {
		t.Fatalf("HandlePolicyStateTask(list) error = %v", err)
	}
	encoded, err := json.Marshal(listResult)
	if err != nil {
		t.Fatal(err)
	}
	var decoded pluginsdk.PolicyStateManageResponse
	dec := json.NewDecoder(bytes.NewReader(encoded))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&decoded); err != nil {
		t.Fatalf("decode PolicyStateManageResponse error = %v raw=%s", err, encoded)
	}
	if err := decoded.Validate(); err != nil {
		t.Fatalf("PolicyStateManageResponse.Validate() error = %v", err)
	}
	if decoded.Truncated || len(decoded.Entries) != 1 || decoded.Entries[0].Key != "waf:ban:entry-1:198.51.100.7" || string(decoded.Entries[0].Value) != `{"level":2}` || decoded.Entries[0].TTLMs == 0 {
		t.Fatalf("decoded list = %+v", decoded)
	}

	// Reject non-waf:ban: prefix.
	if _, err := HandlePolicyStateTask(t.Context(), TaskTypePolicyStateList, map[string]any{
		"instance_id": "waf-embedded-inst",
		"prefix":      "waf:q:",
	}); err == nil {
		t.Fatal("accepted non-waf:ban: prefix")
	}

	// Delete the live ban entry via package-level helper.
	delResult, err := HandlePolicyStateTask(t.Context(), TaskTypePolicyStateDelete, map[string]any{
		"instance_id": "waf-embedded-inst",
		"action":      pluginsdk.PolicyStateManageActionDelete,
		"key":         "waf:ban:entry-1:198.51.100.7",
	})
	if err != nil {
		t.Fatalf("HandlePolicyStateTask(delete) error = %v", err)
	}
	if delResult["deleted"] != true {
		t.Fatalf("delete result = %+v, want deleted=true", delResult)
	}

	// Subsequent list returns empty.
	afterList, err := rt.HandlePolicyStateTask(t.Context(), TaskTypePolicyStateList, map[string]any{
		"instance_id": "waf-embedded-inst",
		"prefix":      "waf:ban:",
	})
	if err != nil {
		t.Fatalf("HandlePolicyStateTask(list after delete) error = %v", err)
	}
	entries, ok := afterList["entries"].([]pluginsdk.PolicyStateEntry)
	if !ok || len(entries) != 0 {
		t.Fatalf("afterList = %#v, want empty entries", afterList)
	}
}
