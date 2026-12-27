package policy

import (
	"fmt"
	"reflect"
	"slices"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	sdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

// StageDefinitions deduplicates immutable stage definitions reused by multiple
// entry chains. Storage, grants, data and audit ownership remain instance scoped.
type StageDefinitions map[string][]model.PolicyStage

// Add returns true on the first occurrence of a stage. An instance can serve
// both IP and HTTP checks only from the same WAF package, artifact and grants.
func (d StageDefinitions) Add(stage model.PolicyStage) (bool, error) {
	for _, other := range d[stage.InstanceID] {
		if other.Kind == stage.Kind {
			if reflect.DeepEqual(other, stage) {
				return false, nil
			}
		} else if sharedWAFStages(other, stage) {
			continue
		}
		return false, fmt.Errorf("policy instance %q has conflicting generation definitions", stage.InstanceID)
	}
	d[stage.InstanceID] = append(d[stage.InstanceID], stage)
	return true, nil
}

func sharedWAFStages(ip, web model.PolicyStage) bool {
	if ip.Kind == model.PolicyKindWAF {
		ip, web = web, ip
	}
	if ip.Kind != model.PolicyKindIP || web.Kind != model.PolicyKindWAF ||
		web.PluginID != "waf" || web.PolicyID != web.InstanceID || !web.SignatureVerified ||
		ip.PolicySettings == nil || ip.PolicySettings.Settings.Handling != sdk.PolicyModeHandlingRaw || web.PolicySettings != nil ||
		!slices.Equal(ip.ExtensionPoints, []string{ExtensionHTTP, ExtensionL4}) ||
		!slices.Equal(web.ExtensionPoints, []string{ExtensionHTTP}) {
		return false
	}
	// Only the stage-specific fields may differ. All package evidence, scope
	// sets, budgets and future fields remain subject to the equality check.
	ip.Kind, ip.ExtensionPoints, ip.PolicySettings, ip.Config = web.Kind, web.ExtensionPoints, web.PolicySettings, web.Config
	return reflect.DeepEqual(ip, web)
}
