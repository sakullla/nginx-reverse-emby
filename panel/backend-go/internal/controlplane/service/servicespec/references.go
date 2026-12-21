package servicespec

import (
	"strings"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

// Catalog carries the store facts reference validation needs.
type Catalog struct {
	AgentIDs       []string
	RelayListeners []storage.RelayListenerRow
	EgressProfiles []storage.EgressProfileRow
}

// ValidateReferences checks that the agents, relay listeners and egress
// profile a normalized service refers to exist and are usable:
//   - entry and service agents are known;
//   - every listener of the resolved relay layers exists, is enabled and
//     belongs to a known agent; a managed listener exists;
//   - the egress profile exists, is enabled and has a supported type, and a
//     UDP port service does not use an HTTP egress profile.
//
// Authorization and Agent capability checks stay with the caller.
func ValidateReferences(service storage.Service, catalog Catalog) error {
	errs := &fieldErrors{}
	agents := make(map[string]struct{}, len(catalog.AgentIDs))
	for _, agentID := range catalog.AgentIDs {
		agents[strings.TrimSpace(agentID)] = struct{}{}
	}
	if _, ok := agents[service.EntryAgentID]; !ok && service.EntryAgentID != "" {
		errs.add("entry_agent_id", "agent %q does not exist", service.EntryAgentID)
	}
	if service.ServiceAgentID != "" {
		if _, ok := agents[service.ServiceAgentID]; !ok {
			errs.add("service_agent_id", "agent %q does not exist", service.ServiceAgentID)
		}
	}

	listeners := make(map[int]storage.RelayListenerRow, len(catalog.RelayListeners))
	for _, listener := range catalog.RelayListeners {
		listeners[listener.ID] = listener
	}
	for _, layer := range storage.ServiceRelayLayers(service) {
		for _, listenerID := range layer {
			listener, found := listeners[listenerID]
			switch {
			case !found:
				errs.add("routing.relay_layers", "relay listener not found: %d", listenerID)
			case !listener.Enabled:
				errs.add("routing.relay_layers", "relay listener is disabled: %d", listenerID)
			default:
				if _, ok := agents[strings.TrimSpace(listener.AgentID)]; !ok {
					errs.add("routing.relay_layers", "relay listener belongs to unknown agent: %d", listenerID)
				}
			}
		}
	}
	if listenerID := service.Routing.ManagedListenerID; listenerID > 0 {
		if _, found := listeners[listenerID]; !found {
			errs.add("routing.managed_listener_id", "relay listener not found: %d", listenerID)
		}
	}

	if service.EgressProfileID != nil {
		var profile *storage.EgressProfileRow
		for index := range catalog.EgressProfiles {
			if catalog.EgressProfiles[index].ID == *service.EgressProfileID {
				profile = &catalog.EgressProfiles[index]
				break
			}
		}
		profileType := ""
		if profile != nil {
			profileType = strings.ToLower(strings.TrimSpace(profile.Type))
		}
		switch {
		case profile == nil:
			errs.add("egress_profile_id", "egress profile %d does not exist", *service.EgressProfileID)
		case !profile.Enabled:
			errs.add("egress_profile_id", "egress profile %d is disabled", profile.ID)
		case profileType != "direct" && profileType != "socks" && profileType != "http":
			errs.add("egress_profile_id", "egress profile %d does not support %s services", profile.ID, kindLabel(service.Kind))
		case service.Kind == storage.ServiceKindPort && (strings.EqualFold(service.Entry.Protocol, storage.ServiceProtocolUDP) || strings.EqualFold(service.Entry.Protocol, storage.ServiceProtocolTCPUDP)) && profileType == "http":
			errs.add("egress_profile_id", "UDP services cannot use HTTP egress profiles")
		}
	}
	return errs.err()
}

func kindLabel(kind string) string {
	if kind == storage.ServiceKindPort {
		return "port"
	}
	return "web"
}
