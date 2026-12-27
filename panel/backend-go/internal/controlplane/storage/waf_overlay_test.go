package storage

import (
	"encoding/json"
	"strings"
	"testing"

	sdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

func TestWebEntryOverlayRequiresVerifiedWebStage(t *testing.T) {
	for _, stage := range []PolicyStage{
		{Kind: "waf", PluginID: "waf", PolicyID: "waf"},
		{Kind: "ip", integratedWeb: true, PolicyID: "waf"},
		{Kind: "waf", integratedWeb: true, PolicyID: ""},
	} {
		if _, _, err := stage.WebEntryOverlay(json.RawMessage(`{"mode":"off"}`)); err == nil {
			t.Fatalf("untrusted stage accepted %+v", stage)
		}
	}
}

func TestWebEntryOverlayValidatesGuestFieldsAndBounds(t *testing.T) {
	web := PolicyStage{Kind: "waf", PolicyID: "instance-web", integratedWeb: true}
	for _, raw := range []string{
		`{"mode":"off","body_inspect_max_bytes":4096,"body_truncated_action":"observe_skip","anomaly_threshold":1}`,
		`{"mode":"observe","profile":"balanced","body_inspect_max_bytes":65536,"body_truncated_action":"allow_silent","anomaly_threshold":100}`,
		`{"profile":"strict","disabled_groups":["sqli","scanner-ua","protocol_anomaly"],"block_response":{"status_code":451,"message":"Blocked\trequest"}}`,
		`{"mode":"deny","profile":"relaxed","body_truncated_action":"deny","disabled_groups":[]}`,
		`{"block_response":{"message":"` + strings.Repeat("x", 256) + `"}}`,
	} {
		overlay, off, err := web.WebEntryOverlay(json.RawMessage(raw))
		if err != nil || off != strings.Contains(raw, `"off"`) || string(overlay.Payload) != raw || overlay.PolicyID != web.PolicyID || overlay.Kind != web.Kind {
			t.Fatalf("valid %s: overlay=%+v off=%v err=%v", raw, overlay, off, err)
		}
	}
	for _, tc := range []struct{ name, raw string }{
		{"null", "null"}, {"array", "[]"}, {"empty", "{}"}, {"mixed", `{"mode":"off","ip_disabled":true}`},
		{"duplicate", `{"mode":"off","mode":"deny"}`}, {"nested duplicate", `{"block_response":{"message":"a","message":"b"}}`},
		{"wrong type", `{"mode":false}`}, {"ip mode", `{"mode":"enforce"}`}, {"profile", `{"profile":"none"}`},
		{"short window", `{"body_inspect_max_bytes":4095}`}, {"long window", `{"body_inspect_max_bytes":65537}`},
		{"fraction", `{"body_inspect_max_bytes":8192.5}`}, {"unsupported truncation", `{"body_truncated_action":"skip"}`},
		{"zero threshold", `{"anomaly_threshold":0}`}, {"large threshold", `{"anomaly_threshold":101}`},
		{"null groups", `{"disabled_groups":null}`}, {"unknown group", `{"disabled_groups":["xss","unknown"]}`},
		{"bad response", `{"block_response":null}`}, {"status", `{"block_response":{"status_code":200}}`},
		{"null message", `{"block_response":{"message":null}}`}, {"line break", `{"block_response":{"message":"a\nb"}}`},
		{"message bytes", `{"block_response":{"message":"` + strings.Repeat("问", 86) + `"}}`},
		{"unsupported header", `{"block_response":{"header":"x"}}`},
		{"invalid UTF-8", `{"block_response":{"message":"` + "\xff" + `"}}`},
		{"too large", strings.Repeat(" ", sdk.PolicyStageOverlayMaxBytes) + `{"mode":"off"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, off, err := web.WebEntryOverlay(json.RawMessage(tc.raw)); err == nil || off {
				t.Fatalf("invalid overlay accepted, off=%v err=%v", off, err)
			}
		})
	}
}
