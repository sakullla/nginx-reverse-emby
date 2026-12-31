package policy

import (
	"context"
	"strings"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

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

	outbox := NewPolicyEventOutbox(64)
	mod := mockEnrichModuleEvaluator{
		fn: func(ctx context.Context, req ModuleRequest) (ModuleResponse, error) {
			if err := req.Host.EmitEvent(ctx, pluginsdk.PolicySecurityEvent{
				Code:   pluginsdk.PolicySecurityEventCodeWAFRuleMatch,
				Action: pluginsdk.PolicySecurityEventActionDeny,
			}); err != nil {
				return ModuleResponse{}, err
			}
			// The heartbeat may read the outbox while the guest is still evaluating.
			if events := outbox.Snapshot(64); len(events) != 0 {
				t.Errorf("event visible before enrichment: %+v", events)
			}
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

	in := testInput(t, ExtensionHTTP, map[string][]byte{
		FieldRequestHost:   []byte("waf.example.test"),
		FieldRequestPath:   []byte("/v1/query"),
		FieldRequestMethod: []byte("POST"),
	}, testCompleteBody(t, nil))
	decision := evaluator.Evaluate(t.Context(), &model.PolicyRef{ID: "waf-atomic"}, in)
	if decision.Action != ActionDeny || decision.StatusCode != 429 || decision.RetryAfterSec != 30 || decision.ResponseMessage != "Too many malicious requests" || decision.EventID == "" {
		t.Fatalf("decision = %+v", decision)
	}
	events := outbox.Snapshot(64)
	if len(events) != 1 {
		t.Fatalf("expected exactly one event after evaluation: %+v", events)
	}
	event := events[0]
	if event.EventID != decision.EventID || event.RuleID != "managed-sqli-union" || event.Reason != "anomaly_threshold" || event.Category != "sqli" || event.Score != 10 || event.Digest == "" || event.Target != "body" || event.Method != "POST" {
		t.Fatalf("incomplete event: %+v", event)
	}
	if strings.Contains(event.MatchedSample, "leaked-secret-token-xyz") {
		t.Fatal("matched sample contains the request credential")
	}
}
