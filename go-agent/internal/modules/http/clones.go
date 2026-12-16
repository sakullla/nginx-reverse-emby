package http

import (
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	moduleegress "github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/egress"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/moduleutil"
)

func cloneHTTPRules(rules []model.HTTPRule) []model.HTTPRule {
	cloned := moduleutil.CloneHTTPRules(rules)
	for i := range cloned {
		cloned[i].TrustedProxyRanges = append([]string(nil), rules[i].TrustedProxyRanges...)
		cloned[i].PolicyRef = clonePolicyRef(rules[i].PolicyRef)
		if rules[i].HTTP3Enabled != nil {
			v := *rules[i].HTTP3Enabled
			cloned[i].HTTP3Enabled = &v
		}
		if rules[i].AccessLogEnabled != nil {
			v := *rules[i].AccessLogEnabled
			cloned[i].AccessLogEnabled = &v
		}
		if rules[i].BasicAuth != nil {
			authCopy := *rules[i].BasicAuth
			authCopy.Users = append([]model.HTTPBasicAuthUser(nil), rules[i].BasicAuth.Users...)
			cloned[i].BasicAuth = &authCopy
		}
		if len(rules[i].ResponseHeaders) > 0 {
			cloned[i].ResponseHeaders = append([]model.HTTPResponseHeader(nil), rules[i].ResponseHeaders...)
		}
		if rules[i].SecurityHeaders != nil {
			secCopy := *rules[i].SecurityHeaders
			cloned[i].SecurityHeaders = &secCopy
		}
		if rules[i].CORS != nil {
			corsCopy := *rules[i].CORS
			corsCopy.AllowOrigins = append([]string(nil), rules[i].CORS.AllowOrigins...)
			corsCopy.AllowMethods = append([]string(nil), rules[i].CORS.AllowMethods...)
			corsCopy.AllowHeaders = append([]string(nil), rules[i].CORS.AllowHeaders...)
			corsCopy.ExposeHeaders = append([]string(nil), rules[i].CORS.ExposeHeaders...)
			cloned[i].CORS = &corsCopy
		}
		if rules[i].UpstreamTLS != nil {
			tlsCopy := *rules[i].UpstreamTLS
			cloned[i].UpstreamTLS = &tlsCopy
		}
		if rules[i].Timeouts != nil {
			timeoutsCopy := *rules[i].Timeouts
			cloned[i].Timeouts = &timeoutsCopy
		}
	}
	return cloned
}

func clonePolicyRef(ref *model.PolicyRef) *model.PolicyRef { return model.ClonePolicyRef(ref) }

func cloneRelayListeners(listeners []model.RelayListener) []model.RelayListener {
	return moduleutil.CloneRelayListeners(listeners)
}

func cloneEgressProfiles(profiles []model.EgressProfile) []model.EgressProfile {
	return moduleegress.CloneProfiles(profiles)
}

func cloneProviders(providers Providers) Providers {
	providers.EgressProfiles = cloneEgressProfiles(providers.EgressProfiles)
	return providers
}

func snapshotProviders(providers Providers, egressProfiles []model.EgressProfile) Providers {
	providers = cloneProviders(providers)
	profiles := cloneEgressProfiles(egressProfiles)
	providers.EgressProfiles = profiles
	providers.EgressResolver = nil
	providers.FinalHopDialer = moduleegress.NewFinalHopDialer(profiles)
	return providers
}
