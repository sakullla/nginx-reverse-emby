package dependency

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

type planScope struct {
	opposite  map[string]storage.Snapshot
	committed bool
}

type ruleRoute struct {
	layers [][]int
	egress *int
}

type externalRelays struct {
	listeners map[int]bool
	routes    map[string]ruleRoute
	committed bool
}

// A consumer's snapshot includes the listeners its services dial. A copy
// cannot stand in for an owner participating in this operation, or prove
// that a new reference is valid. Only unchanged external paths need no
// ordering edge. BuildPlan without transaction context remains strict.
func (s planScope) externalRelays(agentID string, snapshot storage.Snapshot, targets map[string]storage.Snapshot) externalRelays {
	other, found := s.opposite[agentID]
	if (!found && !s.committed) || (len(snapshot.Rules) == 0 && len(snapshot.L4Rules) == 0) {
		return externalRelays{}
	}
	external := externalRelays{committed: s.committed}
	var prior map[int]*storage.RelayListener
	for i := range snapshot.RelayListeners {
		listener := &snapshot.RelayListeners[i]
		owner := strings.TrimSpace(listener.AgentID)
		if _, participating := targets[owner]; participating || owner == "" || listener.ID <= 0 {
			continue
		}
		if external.listeners == nil {
			external.listeners = make(map[int]bool)
		}
		if !s.committed && prior == nil {
			prior = uniqueListeners(other.RelayListeners)
		}
		_, duplicate := external.listeners[listener.ID]
		external.listeners[listener.ID] = !duplicate && listener.Enabled &&
			(s.committed || reflect.DeepEqual(prior[listener.ID], listener))
	}
	if len(external.listeners) == 0 || s.committed {
		return external
	}

	external.routes = make(map[string]ruleRoute, len(other.Rules)+len(other.L4Rules))
	for _, rule := range other.Rules {
		if normalizedResourceAgent(agentID, rule.AgentID) != "" {
			external.routes[fmt.Sprintf("http_rule:%s:%d", agentID, rule.ID)] = ruleRoute{rule.RelayLayers, rule.EgressProfileID}
		}
	}
	for _, rule := range other.L4Rules {
		if normalizedResourceAgent(agentID, rule.AgentID) != "" {
			external.routes[fmt.Sprintf("l4_rule:%s:%d", agentID, rule.ID)] = ruleRoute{rule.RelayLayers, rule.EgressProfileID}
		}
	}
	return external
}

// Ambiguous copies on either side of a mutation cannot establish identity.
func uniqueListeners(listeners []storage.RelayListener) map[int]*storage.RelayListener {
	byID := make(map[int]*storage.RelayListener, len(listeners))
	for i := range listeners {
		id := listeners[i].ID
		if _, exists := byID[id]; exists {
			byID[id] = nil
		} else {
			byID[id] = &listeners[i]
		}
	}
	return byID
}

func (e externalRelays) forRule(resource string, layers [][]int, egress *int) map[int]bool {
	if len(e.listeners) == 0 || e.committed {
		return e.listeners
	}
	route, exists := e.routes[resource]
	if !exists || !reflect.DeepEqual(route, ruleRoute{layers, egress}) {
		return nil
	}
	return e.listeners
}
