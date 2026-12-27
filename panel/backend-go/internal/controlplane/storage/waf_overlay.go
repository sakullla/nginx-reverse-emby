package storage

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	sdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

// Only splitWAFStages marks the Web half of a verified dual-stage package.
// Neither an incoming service reference nor a plugin-provided id can set it.
func (s PolicyStage) IsIntegratedWeb() bool { return s.integratedWeb && s.Kind == "waf" }

// WebEntryOverlay binds a flat editor payload to this specific Web stage.
// The generic envelope checks size, shape, duplicate keys and depth. The
// fields below match the combined guest, whose window, truncation and off
// settings are not in the older standalone WAF overlay vocabulary.
func (s PolicyStage) WebEntryOverlay(raw json.RawMessage) (sdk.PolicyStageOverlay, bool, error) {
	overlay := sdk.PolicyStageOverlay{Kind: s.Kind, PolicyID: s.PolicyID, Payload: raw}
	if !s.IsIntegratedWeb() || len(raw) > sdk.PolicyStageOverlayMaxBytes || !utf8.Valid(raw) || overlay.Validate() != nil {
		return overlay, false, errors.New("invalid Web overlay")
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || len(fields) == 0 {
		return overlay, false, errors.New("Web overlay must not be empty")
	}
	var off bool
	for name, value := range fields {
		ok := false
		var str string
		var n int
		switch name {
		case "mode":
			ok = json.Unmarshal(value, &str) == nil && (str == "observe" || str == "deny" || str == "off")
			off = str == "off"
		case "profile":
			ok = json.Unmarshal(value, &str) == nil && (str == "relaxed" || str == "balanced" || str == "strict")
		case "body_truncated_action":
			ok = json.Unmarshal(value, &str) == nil && (str == "allow_silent" || str == "observe_skip" || str == "deny")
		case "anomaly_threshold":
			ok = json.Unmarshal(value, &n) == nil && n >= 1 && n <= 100
		case "body_inspect_max_bytes":
			ok = json.Unmarshal(value, &n) == nil && n >= 4096 && n <= 65536
		case "disabled_groups":
			ok = validWebGroups(value)
		case "block_response":
			ok = validWebBlockResponse(value)
		}
		if !ok {
			return overlay, false, fmt.Errorf("invalid Web overlay field %q", name)
		}
	}
	return overlay, off, nil
}

func validWebGroups(raw json.RawMessage) bool {
	var groups []string
	if json.Unmarshal(raw, &groups) != nil || groups == nil {
		return false
	}
	for _, group := range groups {
		switch strings.ToLower(group) {
		case "sqli", "xss", "rce", "lfi", "ssrf", "xxe", "ssti", "sensitive_file", "sensitive-file", "scanner_ua", "scanner-ua", "protocol_anomaly", "protocol-anomaly":
		default:
			return false
		}
	}
	return true
}

func validWebBlockResponse(raw json.RawMessage) bool {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || fields == nil {
		return false
	}
	for key, value := range fields {
		switch key {
		case "status_code":
			var code int
			if json.Unmarshal(value, &code) != nil {
				return false
			}
			switch code {
			case 400, 403, 406, 429, 451:
			default:
				return false
			}
		case "message":
			var message string
			if bytes.Equal(value, []byte("null")) || json.Unmarshal(value, &message) != nil || len(message) > 256 {
				return false
			}
			for _, ch := range message {
				if ch < 0x20 && ch != '\t' {
					return false
				}
			}
		default:
			return false
		}
	}
	return true
}
