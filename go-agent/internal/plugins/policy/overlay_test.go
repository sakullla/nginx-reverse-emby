//go:build !integration

package policy

import (
	"encoding/json"
	"strings"
	"testing"

	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

func TestValidateWAFPolicyOverlayAcceptsEmptyObserveDenyAndStructuredFields(t *testing.T) {
	t.Parallel()
	for _, overlay := range []json.RawMessage{
		nil,
		json.RawMessage(""),
		json.RawMessage("null"),
		json.RawMessage(`{"mode":"observe"}`),
		json.RawMessage(`{"mode":"deny"}`),
		json.RawMessage(`{"mode":"deny","profile":"strict","anomaly_threshold":10,"truncated_body_action":"observe_skip","disabled_groups":["scanner-ua"],"rule_overrides":{"managed-sqli-union":{"enabled":false}},"exclusions":[{"id":"ex-1"}],"rate_rules":[{"id":"rl-1"}],"block_response":{"status_code":403}}`),
	} {
		if err := ValidateWAFPolicyOverlay(overlay); err != nil {
			t.Fatalf("overlay %s error = %v", overlay, err)
		}
	}

	// Within 32 KiB structured overlay budget.
	largeAllowed := json.RawMessage(`{"block_response":{"message":"` + strings.Repeat("a", 20*1024) + `"}}`)
	if err := ValidateWAFPolicyOverlay(largeAllowed); err != nil {
		t.Fatalf("20KiB structured overlay error = %v", err)
	}
	oversized := json.RawMessage(`{"block_response":{"message":"` + strings.Repeat("a", pluginsdk.PolicyStageOverlayMaxBytes) + `"}}`)
	if err := ValidateWAFPolicyOverlay(oversized); err == nil {
		t.Fatal("overlay exceeding 32KiB was accepted")
	}
}

func TestValidateWAFPolicyOverlayRejectsUnknownModeAndExtraFields(t *testing.T) {
	t.Parallel()
	for _, overlay := range []json.RawMessage{
		json.RawMessage(`{}`),
		json.RawMessage(`{"mode":"block"}`),
		json.RawMessage(`{"mode":"deny","extra":true}`),
		json.RawMessage(`{"mode":"observe","mode":"deny"}`),
		json.RawMessage(`{"mode":"","mode":"deny"}`),
		json.RawMessage(`{"mode":" observe "}`),
		json.RawMessage(`{"mode":"deny"} {"mode":"observe"}`),
		json.RawMessage(`{"profile":"paranoid"}`),
		json.RawMessage(`{"anomaly_threshold":0}`),
		json.RawMessage(`{"truncated_body_action":"drop"}`),
		json.RawMessage(`[]`),
		json.RawMessage(`not-json`),
	} {
		if err := ValidateWAFPolicyOverlay(overlay); err == nil {
			t.Fatalf("overlay %s was accepted", overlay)
		}
	}
}
