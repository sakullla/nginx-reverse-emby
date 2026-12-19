package authz

import (
	"context"
	"strings"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

// resourceBindingBatchStore reads every binding of some resource kinds in
// one query (storage.GormStore.ListResourceBindingsForKinds).
type resourceBindingBatchStore interface {
	ListResourceBindingsForKinds(context.Context, []string) ([]storage.ResourceBindingRow, error)
}

// ResourceAccess answers CanAccessResource for many resources of a few
// kinds with the bindings loaded once: list handlers build one per request
// and check every item in memory. The answers are exactly those of
// CanAccessResource: an explicit binding decides; a rule or relay listener
// without one ("agentID:id") follows the binding of its agent; anything
// else falls back to the default resource group. It does not audit, like
// CanAccessResource.
type ResourceAccess struct {
	manager *Manager
	actor   Actor
	all     bool
	// loaded holds the kinds whose bindings are in bindings; other kinds are
	// answered by CanAccessResource.
	loaded   map[string]struct{}
	bindings map[resourceBindingKey]string
}

type resourceBindingKey struct {
	kind string
	id   string
}

// agentScopedResourceKinds fall back to the binding of their agent.
var agentScopedResourceKinds = map[string]struct{}{"http_rule": {}, "l4_rule": {}, "relay_listener": {}}

// ResourceAccess prepares the access checks of actor on resources of the
// given kinds. Administrators need no binding; otherwise the bindings of the
// kinds (and of agents, when a kind falls back to its agent) are read in one
// query. Stores without the batch read answer per resource.
func (m *Manager) ResourceAccess(ctx context.Context, actor Actor, kinds ...string) (*ResourceAccess, error) {
	access := &ResourceAccess{manager: m, actor: actor}
	if actor.Has(PermissionAll) {
		access.all = true
		return access, nil
	}
	batch, ok := m.store.(resourceBindingBatchStore)
	if !ok {
		return access, nil
	}
	wanted := make([]string, 0, len(kinds)+1)
	loaded := make(map[string]struct{}, len(kinds)+1)
	add := func(kind string) {
		if _, dup := loaded[kind]; dup || kind == "" {
			return
		}
		loaded[kind] = struct{}{}
		wanted = append(wanted, kind)
	}
	for _, kind := range kinds {
		add(kind)
		if _, scoped := agentScopedResourceKinds[kind]; scoped {
			add("agent")
		}
	}
	if len(wanted) == 0 {
		return access, nil
	}
	rows, err := batch.ListResourceBindingsForKinds(ctx, wanted)
	if err != nil {
		return nil, err
	}
	access.loaded = loaded
	access.bindings = make(map[resourceBindingKey]string, len(rows))
	for _, row := range rows {
		key := resourceBindingKey{kind: row.ResourceKind, id: row.ResourceID}
		if _, dup := access.bindings[key]; !dup {
			access.bindings[key] = row.ResourceGroupID
		}
	}
	return access, nil
}

// CanAccess reports whether the actor may access the resource.
func (a *ResourceAccess) CanAccess(ctx context.Context, kind, id string) (bool, error) {
	if a == nil {
		return false, nil
	}
	if a.all {
		return true, nil
	}
	if _, ok := a.loaded[kind]; !ok {
		return a.manager.CanAccessResource(ctx, a.actor, kind, id)
	}
	if group, found := a.bindings[resourceBindingKey{kind: kind, id: id}]; found {
		return a.actor.CanAccessGroup(group), nil
	}
	if _, scoped := agentScopedResourceKinds[kind]; scoped {
		agentID, _, found := strings.Cut(id, ":")
		if agentID = strings.TrimSpace(agentID); found && agentID != "" {
			if group, ok := a.bindings[resourceBindingKey{kind: "agent", id: agentID}]; ok {
				return a.actor.CanAccessGroup(group), nil
			}
		}
	}
	return a.actor.CanAccessGroup(DefaultResourceGroup), nil
}
