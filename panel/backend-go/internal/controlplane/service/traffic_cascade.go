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

// trafficServiceNames maps a service scope ID to the service name. Lookup
// failures only cost the labels, never the traffic result.
func (s *trafficService) trafficServiceNames(ctx context.Context) map[string]string {
	names := map[string]string{}
	lister, ok := s.store.(trafficServiceLister)
	if !ok {
		return names
	}
	services, err := lister.ListServices(ctx)
	if err != nil {
		return names
	}
	for _, service := range services {
		if name := strings.TrimSpace(service.Name); name != "" {
			names[strconv.Itoa(service.ID)] = name
		}
	}
	return names
}
