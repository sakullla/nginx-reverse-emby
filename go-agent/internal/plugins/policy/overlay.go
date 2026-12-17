package policy

import (
	"encoding/json"

	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

func ValidateWAFPolicyOverlay(overlay json.RawMessage) error {
	return pluginsdk.ValidateWAFPolicyOverlay(overlay)
}
