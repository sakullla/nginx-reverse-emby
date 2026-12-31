package http

import (
	"context"
	"strings"
	"sync"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
)

// serviceUsage is optional for older service centers. A missing snapshot or
// visibility lookup must leave the count unknown, never zero or unfiltered.
// The caller can still inspect the resource and retry its exact /services list.
func (d Dependencies) serviceUsage(ctx context.Context) *service.ServiceUsage {
	source, ok := d.ServiceService.(interface {
		ServiceUsage(context.Context, func(service.ServiceView) (bool, error)) (*service.ServiceUsage, error)
	})
	if !ok {
		return nil
	}
	var visible func(service.ServiceView) (bool, error)
	if d.accessFilteringActive(ctx) {
		var err error
		visible, err = d.serviceViewAccess(ctx)
		if err != nil {
			return nil
		}
	}
	usage, err := source.ServiceUsage(ctx, visible)
	if err != nil {
		return nil
	}
	return usage
}

// Keep these projections at the panel boundary. Agent registration, heartbeats,
// picker options and the cached resource summaries need no usage lookup.
type panelAgent struct {
	service.AgentSummary
	ServicesCount        *service.AgentServicesCount `json:"services_count,omitempty"`
	RelatedServicesCount *int                        `json:"related_services_count,omitempty"`
}

func (d Dependencies) panelAgent(ctx context.Context, agent service.AgentSummary, usage *service.ServiceUsage) panelAgent {
	row := panelAgent{AgentSummary: redactAgentSummary(agent)}
	if !d.accessFilteringActive(ctx) {
		row.ServicesCount = &agent.ServicesCount
	} else if usage != nil {
		if entries, err := usage.AgentEntries(agent.ID); err == nil {
			row.ServicesCount = &entries
		}
	}
	if usage != nil {
		if count, err := usage.AgentCount(agent.ID); err == nil {
			row.RelatedServicesCount = &count
		}
	}
	return row
}

func (d Dependencies) panelAgents(ctx context.Context, agents []service.AgentSummary, usage *service.ServiceUsage) []panelAgent {
	rows := make([]panelAgent, len(agents))
	for i, agent := range agents {
		rows[i] = d.panelAgent(ctx, agent, usage)
	}
	return rows
}

// Mask before sorting too, or ordering and page membership could reveal
// entries owned by a different resource group.
func (d Dependencies) prepareAgentServiceSort(ctx context.Context, agents []service.AgentSummary, sort string) (*service.ServiceUsage, bool) {
	if !d.accessFilteringActive(ctx) {
		return nil, false
	}
	switch strings.TrimPrefix(sort, "-") {
	case "services_count", "web_services_count", "http_rules_count", "port_services_count", "l4_rules_count":
	default:
		return nil, false
	}
	usage := d.serviceUsage(ctx)
	for i := range agents {
		agents[i].ServicesCount = service.AgentServicesCount{}
		if usage != nil {
			agents[i].ServicesCount, _ = usage.AgentEntries(agents[i].ID)
		}
	}
	return usage, true
}

type panelCertificate struct {
	service.ManagedCertificate
	RelatedServicesCount *int `json:"related_services_count,omitempty"`
}

func panelCertificates(certs []service.ManagedCertificate) []panelCertificate {
	rows := make([]panelCertificate, len(certs))
	for i, cert := range certs {
		rows[i].ManagedCertificate = cert
		if cert.UsedByServices != nil {
			count := len(cert.UsedByServices)
			rows[i].RelatedServicesCount = &count
		}
	}
	return rows
}

type panelRelayListener struct {
	service.RelayListener
	ManagedByService     bool `json:"managed_by_service,omitempty"`
	RelatedServicesCount *int `json:"related_services_count,omitempty"`
}

// A single visibility cache drives name search, ordering and the final
// response. Unmanaged picker rows and writes do not need a usage lookup.
type relayListenerView struct {
	restricted bool
	usage      func() *service.ServiceUsage
}

func (d Dependencies) relayListenerView(ctx context.Context) relayListenerView {
	return relayListenerView{
		restricted: d.accessFilteringActive(ctx),
		usage:      sync.OnceValue(func() *service.ServiceUsage { return d.serviceUsage(ctx) }),
	}
}

func (v relayListenerView) row(listener service.RelayListener) panelRelayListener {
	row := panelRelayListener{RelayListener: listener}
	owner := listener.ManagedByServiceID
	if owner == nil || *owner <= 0 {
		return row
	}
	row.ManagedByService = true
	if v.restricted {
		if usage := v.usage(); usage != nil {
			if visible, err := usage.Visible(*owner); err == nil && visible {
				return row
			}
		}
		row.Name = listener.NameWithoutOwner()
		row.ManagedByServiceID = nil
	}
	return row
}

func (v relayListenerView) name(listener service.RelayListener) string {
	return v.row(listener).Name
}

func (v relayListenerView) rows(listeners []service.RelayListener) []panelRelayListener {
	rows := make([]panelRelayListener, len(listeners))
	if len(rows) == 0 {
		return rows
	}
	usage := v.usage()
	for i, listener := range listeners {
		row := v.row(listener)
		if usage != nil {
			if count, err := usage.RelayCount(listener.ID); err == nil {
				row.RelatedServicesCount = &count
			}
		}
		rows[i] = row
	}
	return rows
}

type panelEgressProfile struct {
	service.EgressProfile
	RelatedServicesCount *int `json:"related_services_count,omitempty"`
}

func (d Dependencies) panelEgressProfiles(ctx context.Context, profiles []service.EgressProfile) []panelEgressProfile {
	rows := make([]panelEgressProfile, len(profiles))
	if len(rows) == 0 {
		return rows
	}
	usage := d.serviceUsage(ctx)
	for i, profile := range profiles {
		rows[i].EgressProfile = profile
		if usage != nil {
			if count, err := usage.EgressCount(profile.ID); err == nil {
				rows[i].RelatedServicesCount = &count
			}
		}
	}
	return rows
}
