package http

import (
	"context"
	"errors"
	"strconv"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func (d Dependencies) visibleResource(ctx context.Context, kind, id string) (bool, error) {
	requestActor, found := ctx.Value(actorContextKey{}).(authz.Actor)
	if !found || d.AccessManager == nil || requestActor.Bootstrap {
		return true, nil
	}
	return d.AccessManager.CanAccessResource(ctx, requestActor, kind, id)
}

func (d Dependencies) accessFilteringActive(ctx context.Context) bool {
	actor, found := ctx.Value(actorContextKey{}).(authz.Actor)
	return found && d.AccessManager != nil && !actor.Bootstrap
}

func resourceKey(agentID string, id int) string {
	if agentID == "" {
		return strconv.Itoa(id)
	}
	return agentID + ":" + strconv.Itoa(id)
}

func (d Dependencies) filterAgents(ctx context.Context, items []service.AgentSummary) ([]service.AgentSummary, error) {
	result := make([]service.AgentSummary, 0, len(items))
	for _, item := range items {
		visible, err := d.visibleResource(ctx, "agent", item.ID)
		if err != nil {
			return nil, err
		}
		if visible {
			result = append(result, item)
		}
	}
	return result, nil
}

func (d Dependencies) filterHTTPRules(ctx context.Context, items []service.HTTPRule) ([]service.HTTPRule, error) {
	result := make([]service.HTTPRule, 0, len(items))
	for _, item := range items {
		visible, err := d.visibleResource(ctx, "http_rule", resourceKey(item.AgentID, item.ID))
		if err != nil {
			return nil, err
		}
		if visible {
			result = append(result, item)
		}
	}
	return result, nil
}

func (d Dependencies) filterRelayListeners(ctx context.Context, items []service.RelayListener) ([]service.RelayListener, error) {
	result := make([]service.RelayListener, 0, len(items))
	for _, item := range items {
		visible, err := d.visibleResource(ctx, "relay_listener", resourceKey(item.AgentID, item.ID))
		if err != nil {
			return nil, err
		}
		if visible {
			result = append(result, item)
		}
	}
	return result, nil
}

func (d Dependencies) filterCertificates(ctx context.Context, _ string, items []service.ManagedCertificate) ([]service.ManagedCertificate, error) {
	result := make([]service.ManagedCertificate, 0, len(items))
	for _, item := range items {
		visible, err := d.visibleResource(ctx, "certificate", strconv.Itoa(item.ID))
		if err != nil {
			return nil, err
		}
		if visible {
			for _, agentID := range item.TargetAgentIDs {
				visible, err = d.visibleResource(ctx, "agent", agentID)
				if err != nil {
					return nil, err
				}
				if !visible {
					break
				}
			}
		}
		if visible {
			if item.UsedByServices != nil {
				refs, err := d.filterServiceReferences(ctx, item.UsedByServices)
				if err != nil {
					return nil, err
				}
				if len(refs) == 0 {
					refs = nil
				}
				item.UsedByServices = refs
			}
			result = append(result, item)
		}
	}
	return result, nil
}

// serviceReferenceVisible reports whether the caller may see the referenced
// service; services are authorized through their runtime entry, as in
// serviceVisible.
func (d Dependencies) serviceReferenceVisible(ctx context.Context, ref service.ServiceReference) (bool, error) {
	kind := "http_rule"
	if ref.Kind == storage.ServiceKindPort {
		kind = "l4_rule"
	}
	return d.visibleResource(ctx, kind, resourceKey(ref.EntryAgentID, ref.ID))
}

// filterServiceReferences keeps the references the caller may see.
func (d Dependencies) filterServiceReferences(ctx context.Context, refs []service.ServiceReference) ([]service.ServiceReference, error) {
	if !d.accessFilteringActive(ctx) {
		return refs, nil
	}
	result := make([]service.ServiceReference, 0, len(refs))
	for _, ref := range refs {
		visible, err := d.serviceReferenceVisible(ctx, ref)
		if err != nil {
			return nil, err
		}
		if visible {
			result = append(result, ref)
		}
	}
	return result, nil
}

// restrictServiceReferenceError names only the services the caller may see
// in a resource-in-use error; the others are counted. Other errors pass
// through unchanged.
func (d Dependencies) restrictServiceReferenceError(ctx context.Context, err error) error {
	var referenceErr *service.ServiceReferenceError
	if err == nil || !d.accessFilteringActive(ctx) || !errors.As(err, &referenceErr) {
		return err
	}
	restricted, restrictErr := referenceErr.Restrict(func(ref service.ServiceReference) (bool, error) {
		return d.serviceReferenceVisible(ctx, ref)
	})
	if restrictErr != nil {
		return restrictErr
	}
	return restricted
}

func authorizedListPage[T any](query service.ListQuery, list func(service.ListQuery) ([]T, service.PageMeta, error), filter func([]T) ([]T, error)) ([]T, service.PageMeta, error) {
	requested := service.NormalizeListQuery(query)
	scan := requested
	scan.Page = 1
	scan.PageSize = service.MaxListPageSize
	all := make([]T, 0)
	for {
		items, meta, err := list(scan)
		if err != nil {
			return nil, service.PageMeta{}, err
		}
		all = append(all, items...)
		if len(items) == 0 || len(all) >= meta.Total {
			break
		}
		scan.Page++
	}
	visible, err := filter(all)
	if err != nil {
		return nil, service.PageMeta{}, err
	}
	page, meta := service.ApplyPage(visible, requested)
	return page, meta, nil
}

func (d Dependencies) filterEgressProfiles(ctx context.Context, items []service.EgressProfile) ([]service.EgressProfile, error) {
	result := make([]service.EgressProfile, 0, len(items))
	for _, item := range items {
		visible, err := d.visibleResource(ctx, "egress_profile", strconv.Itoa(item.ID))
		if err != nil {
			return nil, err
		}
		if visible {
			result = append(result, item)
		}
	}
	return result, nil
}
