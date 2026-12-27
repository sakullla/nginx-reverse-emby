package storage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/marketplace"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/plugins"
	sdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

const defaultWAFIPConfig = `{"schema":"sakullla.ip-policy/v1","default_action":"allow","datasets":[],"province_whitelist":[],"rules":[]}`

// IsIntegratedWAF recognizes the signed dual-stage contract. Callers must
// independently verify package identity, trust, lifecycle and grants.
func IsIntegratedWAF(source string, manifest sdk.Manifest) bool {
	return source == marketplace.SourceKindOfficial && manifest.ID == "waf" &&
		sdk.RuntimeProjectsControlPlaneUIAndAgentPolicy(manifest.Runtime) &&
		manifest.Runtime.PolicyKind == "waf" && manifest.Metadata["policy.ip-stage"] == "v1" &&
		manifest.Metadata[sdk.PolicyModeHandlingMetadataKey] == string(sdk.PolicyModeHandlingRaw) &&
		slices.Contains(manifest.ExtensionPoints, sdk.ExtensionHTTPRequest) &&
		slices.Contains(manifest.ExtensionPoints, sdk.ExtensionL4Accept)
}

// The IP chain and Web chain have distinct selectors. Both must retain the
// real instance as the policy identity for scoped grants and entry settings.
func wafIPChainID(instanceID string) string {
	digest := sha256.Sum256([]byte(instanceID))
	return fmt.Sprintf("waf-ip-%x", digest[:16])
}

func decodeWAFConfig(raw json.RawMessage) (map[string]json.RawMessage, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return nil, fmt.Errorf("%w: WAF config must be an object", ErrPluginConflict)
	}
	return fields, nil
}

func wafStageDisabled(fields map[string]json.RawMessage, key string) (bool, error) {
	raw, exists := fields[key]
	delete(fields, key)
	if !exists || bytes.Equal(raw, []byte("false")) {
		return false, nil
	}
	if bytes.Equal(raw, []byte("true")) {
		return true, nil
	}
	return false, fmt.Errorf("%w: invalid WAF switch %q", ErrPluginConflict, key)
}

func splitWAFStages(base PolicyStage, settings sdk.PolicySettingsSnapshot) (PolicyStage, PolicyStage, error) {
	if !base.Automatic || base.Kind != "waf" || base.PluginID != "waf" ||
		settings.Settings.Handling != sdk.PolicyModeHandlingRaw || settings.Validate() != nil {
		return PolicyStage{}, PolicyStage{}, errors.New("integrated WAF requires typed IP settings")
	}
	for _, scope := range []string{"http.inspect", "l4.inspect", "policy.control"} {
		if !slices.Contains(base.DeclaredScopes, scope) || !slices.Contains(base.GrantedScopes, scope) {
			return PolicyStage{}, PolicyStage{}, fmt.Errorf("integrated WAF requires %s", scope)
		}
	}
	fields, err := decodeWAFConfig(base.Config)
	if err != nil {
		return PolicyStage{}, PolicyStage{}, err
	}
	web, ip := base, base
	web.integratedWeb = true
	web.Disabled, err = wafStageDisabled(fields, "web_disabled")
	if err != nil {
		return PolicyStage{}, PolicyStage{}, err
	}
	ip.Disabled, err = wafStageDisabled(fields, "ip_disabled")
	if err != nil {
		return PolicyStage{}, PolicyStage{}, err
	}
	web.ExtensionPoints = []string{sdk.ExtensionHTTPRequest}
	web.PolicySettings = nil
	ip.Kind = "ip"
	ip.ExtensionPoints = []string{sdk.ExtensionHTTPRequest, sdk.ExtensionL4Accept}
	ip.PolicySettings = &settings
	ip.Config = fields["ip_policy"]
	delete(fields, "ip_policy")
	if len(ip.Config) == 0 {
		ip.Config = json.RawMessage(defaultWAFIPConfig)
	}
	var header struct {
		Schema string `json:"schema"`
	}
	if len(ip.Config) > sdk.PolicyControlConfigMaxBytes || json.Unmarshal(ip.Config, &header) != nil || header.Schema != "sakullla.ip-policy/v1" {
		return PolicyStage{}, PolicyStage{}, fmt.Errorf("%w: invalid WAF IP config", ErrPluginConflict)
	}
	web.Config, err = json.Marshal(fields)
	if err != nil {
		return PolicyStage{}, PolicyStage{}, err
	}
	return web, ip, nil
}

// MergeWAFConfig replaces exactly one side of the configuration. Only a
// policy.control write may replace ip_policy. A Web save cannot supply it.
func MergeWAFConfig(current, update json.RawMessage, ipWrite bool, schema map[string]any) (json.RawMessage, error) {
	fields, err := decodeWAFConfig(current)
	if err != nil {
		return nil, err
	}
	if ipWrite {
		var header struct {
			Schema string `json:"schema"`
		}
		if len(update) > sdk.PolicyControlConfigMaxBytes || json.Unmarshal(update, &header) != nil || header.Schema != "sakullla.ip-policy/v1" {
			return nil, fmt.Errorf("%w: invalid WAF IP config", ErrPluginConflict)
		}
		fields["ip_policy"] = update
	} else {
		web, err := decodeWAFConfig(update)
		if err != nil {
			return nil, err
		}
		if _, exists := web["ip_policy"]; exists {
			return nil, fmt.Errorf("%w: IP config requires policy.control", ErrPluginConflict)
		}
		if ip, exists := fields["ip_policy"]; exists {
			web["ip_policy"] = ip
		}
		fields = web
	}
	merged, err := json.Marshal(fields)
	if err != nil || int64(len(merged)) > sdk.PolicyV1MaxInitFrameBytes-4096 || plugins.ValidateConfig(schema, merged) != nil {
		return nil, fmt.Errorf("%w: invalid integrated WAF config", ErrPluginConflict)
	}
	return merged, nil
}

func (s *GormStore) prepareWAFWebConfig(ctx context.Context, instance PluginInstanceRow, config json.RawMessage) (json.RawMessage, error) {
	if instance.PendingOperationID != "" || instance.PendingVersion != 0 {
		return nil, ErrPluginConflict
	}
	installed, found, err := s.GetInstalledPlugin(ctx, instance.PluginID)
	if err != nil {
		return nil, err
	}
	if !found || installed.PendingOperationID != "" {
		return nil, ErrPluginConflict
	}
	pkg, found, err := s.GetPluginPackageByIdentity(ctx, installed.ActivePackageIdentity)
	if err != nil {
		return nil, err
	}
	if !found || pkg.PluginID != instance.PluginID || pkg.Digest != installed.ActivePackageDigest {
		return nil, ErrPluginConflict
	}
	var manifest sdk.Manifest
	if json.Unmarshal([]byte(pkg.ManifestJSON), &manifest) != nil {
		return nil, ErrPluginConflict
	}
	if !IsIntegratedWAF(installed.ActiveSourceKind, manifest) {
		return config, nil
	}
	schema, err := plugins.DecodeConfigSchema([]byte(pkg.ConfigSchemaJSON))
	if err != nil {
		return nil, ErrPluginConflict
	}
	return MergeWAFConfig(json.RawMessage(instance.ConfigJSON), config, false, schema)
}
