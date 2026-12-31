package service

import (
	"context"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

// ServiceUsage reads the dependency indexes of a single service snapshot.
// Each request owns its visibility cache. Unrestricted counts are simple
// index lengths, and restricted pages check only the referenced services.
type ServiceUsage struct {
	snapshot *serviceSnapshot
	visible  func(ServiceView) (bool, error)
	checked  map[int]bool
}

func (s *ServiceService) ServiceUsage(ctx context.Context, visible func(ServiceView) (bool, error)) (*ServiceUsage, error) {
	snap, err := s.snapshot(ctx)
	if err != nil {
		return nil, err
	}
	return &ServiceUsage{snapshot: snap, visible: visible, checked: make(map[int]bool)}, nil
}

func (u *ServiceUsage) allowed(index int) (bool, error) {
	if u.visible == nil {
		return true, nil
	}
	if allowed, seen := u.checked[index]; seen {
		return allowed, nil
	}
	allowed, err := u.visible(u.snapshot.views[index])
	if err == nil {
		u.checked[index] = allowed
	}
	return allowed, err
}

// Visible reports whether a service exists and its owner link may be shown.
func (u *ServiceUsage) Visible(serviceID int) (bool, error) {
	index, ok := u.snapshot.byID[serviceID]
	if !ok {
		return false, nil
	}
	return u.allowed(index)
}

func (u *ServiceUsage) count(indexes []int) (int, error) {
	if u.visible == nil {
		return len(indexes), nil
	}
	count := 0
	for _, index := range indexes {
		ok, err := u.allowed(index)
		if err != nil {
			return 0, err
		}
		if ok {
			count++
		}
	}
	return count, nil
}

func (u *ServiceUsage) RelayCount(listenerID int) (int, error) {
	return u.count(u.snapshot.byListener[listenerID])
}

func (u *ServiceUsage) EgressCount(profileID int) (int, error) {
	return u.count(u.snapshot.byProfile[profileID])
}

func (u *ServiceUsage) AgentCount(agentID string) (int, error) {
	return u.count(u.snapshot.byAnyAgent[agentID])
}

// AgentEntries preserves the narrower legacy services_count contract when
// the unfiltered agent snapshot contains entries hidden from the caller.
func (u *ServiceUsage) AgentEntries(agentID string) (AgentServicesCount, error) {
	var counts AgentServicesCount
	for _, index := range u.snapshot.byAnyAgent[agentID] {
		ok, err := u.allowed(index)
		if err != nil {
			return AgentServicesCount{}, err
		}
		view := &u.snapshot.views[index]
		if !ok || !containsString(storage.ServiceEntryAgentIDs(view.Service), agentID) {
			continue
		}
		switch view.Kind {
		case storage.ServiceKindWeb:
			counts.Web++
		case storage.ServiceKindPort:
			counts.Port++
		}
	}
	return counts, nil
}

func (u *ServiceUsage) AgentReferences(agentID string) ([]ServiceReference, error) {
	refs := []ServiceReference{}
	for _, index := range u.snapshot.byAnyAgent[agentID] {
		ok, err := u.allowed(index)
		if err != nil {
			return nil, err
		}
		if ok {
			refs = append(refs, serviceReferenceOf(u.snapshot.views[index].Service))
		}
	}
	return refs, nil
}
