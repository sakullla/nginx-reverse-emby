package l4

import (
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	moduleegress "github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/egress"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/moduleutil"
)

func cloneL4Rules(rules []model.L4Rule) []model.L4Rule {
	cloned := moduleutil.CloneL4Rules(rules)
	for i := range cloned {
		cloned[i].Tuning.ProxyProtocol.TrustedPeers = append([]string(nil), rules[i].Tuning.ProxyProtocol.TrustedPeers...)
		if rules[i].Tuning.IPACL != nil {
			cloned[i].Tuning.IPACL = &model.L4IPACL{
				AllowCIDRs: append([]string(nil), rules[i].Tuning.IPACL.AllowCIDRs...),
				DenyCIDRs:  append([]string(nil), rules[i].Tuning.IPACL.DenyCIDRs...),
			}
		}
		if rules[i].Tuning.Limits != nil {
			limitsCopy := *rules[i].Tuning.Limits
			cloned[i].Tuning.Limits = &limitsCopy
		}
		cloned[i].SNIHosts = append([]string(nil), rules[i].SNIHosts...)
		cloned[i].PolicyRef = clonePolicyRef(rules[i].PolicyRef)
		if rules[i].AccessLogEnabled != nil {
			v := *rules[i].AccessLogEnabled
			cloned[i].AccessLogEnabled = &v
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
	if providers.FinalHopDialer == nil {
		providers.FinalHopDialer = moduleegress.NewFinalHopDialer(profiles)
	}
	return providers
}
