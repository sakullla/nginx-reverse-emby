package service

import (
	"context"
	"strconv"
	"strings"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

type trafficScopeDeletionStore interface {
	DeleteTrafficByScope(context.Context, string, string, string) (int64, error)
}

func deleteTrafficByScopeIfSupported(ctx context.Context, store any, agentID, scopeType string, id int) error {
	deleter, ok := store.(trafficScopeDeletionStore)
	if !ok {
		return nil
	}
	_, err := deleter.DeleteTrafficByScope(ctx, agentID, scopeType, strconv.Itoa(id))
	return err
}

// trafficServiceLister reads services for traffic labels.
type trafficServiceLister interface {
	ListServices(context.Context) ([]storage.Service, error)
}

// trafficServiceIdentity maps a runtime entry scope ID (primary service ID,
// tcp_udp SecondaryEntryID, or cutover entry ID) to its owning service.
type trafficServiceIdentity struct {
	ServiceID int
	Name      string
}

// trafficServiceIdentities maps every runtime entry scope ID of a service to
// its owning service identity. Lookup failures only cost labels/merging,
// never the traffic result.
func (s *trafficService) trafficServiceIdentities(ctx context.Context) map[string]trafficServiceIdentity {
	identities := map[string]trafficServiceIdentity{}
	lister, ok := s.store.(trafficServiceLister)
	if !ok {
		return identities
	}
	services, err := lister.ListServices(ctx)
	if err != nil {
		return identities
	}
	for _, service := range services {
		identity := trafficServiceIdentity{
			ServiceID: service.ID,
			Name:      strings.TrimSpace(service.Name),
		}
		for _, entryID := range storage.ServiceRuntimeEntryIDs(service) {
			identities[strconv.Itoa(entryID)] = identity
		}
	}
	return identities
}

// trafficServiceNames maps a service scope ID (including secondary runtime
// entry IDs such as tcp_udp's UDP rule) to the service name. Lookup failures
// only cost the labels, never the traffic result.
func (s *trafficService) trafficServiceNames(ctx context.Context) map[string]string {
	identities := s.trafficServiceIdentities(ctx)
	names := make(map[string]string, len(identities))
	for scopeID, identity := range identities {
		if identity.Name != "" {
			names[scopeID] = identity.Name
		}
	}
	return names
}
