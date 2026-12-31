package service

import (
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

// ServiceIssue references the evidence on one ServiceView, without copying
// untrusted messages, URLs or credentials into notifications or tool output.
// The view supplies the service identity and configuration revision.
type ServiceIssue struct {
	Backend    *int   `json:"backend,omitempty"`
	Kind       string `json:"kind"`
	State      string `json:"state"`
	AgentID    string `json:"agent_id,omitempty"`
	NodeIndex  *int   `json:"node_index,omitempty"`
	CheckIndex *int   `json:"check_index,omitempty"`
}

// BuildServiceIssues folds node state and its apply check into a single
// actionable item. Historical and client-confirmation facts remain visible in
// Checks but never count as an active fault.
func BuildServiceIssues(view ServiceView) []ServiceIssue {
	items := make([]ServiceIssue, 0)
	nodes := make(map[string]int, len(view.Nodes))
	for i, node := range view.Nodes {
		nodes[node.AgentID] = -1
		state := ServiceCheckFailed
		switch {
		case !node.Online || node.Blocked == "needs_upgrade":
		case node.State == ServiceNodeApplied && node.AppliedRevision >= node.RequiredRevision:
			continue
		case node.State == ServiceNodePending || node.State == ServiceNodeApplied:
			state = ServiceCheckPending
		}
		nodes[node.AgentID] = len(items)
		items = append(items, ServiceIssue{Kind: ServiceCheckApply, AgentID: node.AgentID, State: state, NodeIndex: &i})
	}

	if h := view.Health; h != nil && view.Enabled {
		for i, t := range h.Targets {
			state := ServiceCheckFailed
			switch t.State {
			case "healthy":
				if !unexpectedServerError(t) {
					continue
				}
				state = ServiceCheckPending
			case "unknown":
				if t.Reason == "offline" || t.Reason == "disabled" {
					continue
				}
				if i, ok := nodes[h.AgentID]; ok && i >= 0 {
					continue
				}
				state = ServiceCheckPending
				if t.Stale {
					state = "stale"
				}
				if t.Reason == "unsupported" {
					state = ServiceCheckBlocked
				}
			}
			items = append(items, ServiceIssue{Kind: "backend_health", State: state, AgentID: h.AgentID, Backend: &i})
		}
	}
	// Keep the newest observation per checked target. The entry probe
	// rejected by automatic routing is not evidence against the relay path.
	type key struct{ kind, agent, target string }
	latest := make(map[key]int)
	order := make([]key, 0)
	dialAgent := view.EntryAgentID
	if view.Path.Mode == storage.ServicePathRelay {
		dialAgent = view.ServiceAgentID
	}
	for i, check := range view.Checks {
		if check.Stale || check.Kind == ServiceCheckClient {
			continue
		}
		if check.Kind == ServiceCheckProbe && (view.Health != nil || view.Options.HealthCheck != nil) {
			continue
		}
		if check.Kind == ServiceCheckProbe && dialAgent != "" && check.AgentID != "" && check.AgentID != dialAgent {
			continue
		}
		if index, found := nodes[check.AgentID]; found {
			if check.Kind == ServiceCheckApply {
				if index >= 0 {
					items[index].CheckIndex = &i
				}
				continue
			}
			if check.Kind == ServiceCheckCutover && check.Status == ServiceCheckPending && index >= 0 {
				continue
			}
		}
		id := key{check.Kind, check.AgentID, check.Target}
		if prior, ok := latest[id]; ok {
			oldTime, _ := time.Parse(time.RFC3339Nano, view.Checks[prior].CheckedAt)
			newTime, _ := time.Parse(time.RFC3339Nano, check.CheckedAt)
			if oldTime.After(newTime) {
				continue
			}
		} else {
			order = append(order, id)
		}
		latest[id] = i
	}
	for _, id := range order {
		i := latest[id]
		check := view.Checks[i]
		state := ServiceCheckFailed
		switch check.Status {
		case ServiceCheckPending:
			state = ServiceCheckPending
		case ServiceCheckFailed, ServiceCheckBlocked, "error", "timeout":
		default:
			continue
		}
		items = append(items, ServiceIssue{Kind: check.Kind, State: state, AgentID: check.AgentID, CheckIndex: &i})
	}
	return items
}
