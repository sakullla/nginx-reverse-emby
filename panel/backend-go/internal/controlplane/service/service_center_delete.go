package service

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service/servicespec"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

const (
	serviceRetainedCertificateReason    = "certificates are kept: they may be shared or not owned by this service alone"
	serviceRetainedAgentReason          = "nodes are kept"
	serviceRetainedSharedListenerReason = "shared relay listener is not owned by this service, so it is kept"
)

// Deletion also cleans up owned listeners left behind by earlier entries.
// Check their scope even when they are no longer on the current path.
func (s *ServiceService) deletePlan(ctx context.Context, facts *serviceFacts, current storage.Service) (*servicePlan, error) {
	for _, id := range serviceManagedListenerIDs(current, facts) {
		if row, ok := facts.listener(id); ok {
			if err := authorizeReferencedResource(ctx, s.store, "relay_listener", fmt.Sprintf("%s:%d", row.AgentID, id)); err != nil {
				return nil, err
			}
		}
	}
	return serviceActionPlan(facts, current, current, "delete"), nil
}

// Delete removes the service entries from every node in one revision and
// keeps the row in deleting state until the nodes applied it. Service-owned
// relay listeners that no other service references are removed; shared
// listeners, certificates and nodes are kept with the reason.
func (s *ServiceService) Delete(ctx context.Context, id int) (ServiceMutationResult, error) {
	return s.deleteService(ctx, id, nil)
}

// deleteService deletes one service. batch lists the services deleted
// together with it: TCP/UDP proxy pairs are judged without all of them.
func (s *ServiceService) deleteService(ctx context.Context, id int, batch map[int]struct{}) (ServiceMutationResult, error) {
	unlock := s.lockService(id)
	defer unlock()
	ctx, replay, err := s.startServiceChange(ctx, "service.delete", id, nil)
	if err != nil {
		return ServiceMutationResult{}, err
	}
	if replay != nil {
		return *replay, nil
	}
	service, facts, err := s.loadService(ctx, id)
	if err != nil {
		return ServiceMutationResult{}, err
	}
	if token, _ := ctx.Value(servicePlanKey{}).(string); token != "" {
		if serviceIsDeleting(service) {
			return ServiceMutationResult{}, ErrServicePlanConflict
		}
		plan, err := s.deletePlan(ctx, facts, service)
		if err != nil {
			return ServiceMutationResult{}, err
		}
		if err := s.validateServiceAction(ctx, plan, facts); err != nil {
			return ServiceMutationResult{}, err
		}
	}
	if serviceIsDeleting(service) {
		return s.retryDeletion(ctx, facts, service)
	}
	remaining := make([]storage.Service, 0, len(facts.services))
	for _, other := range facts.servicesExcept(id) {
		if _, together := batch[other.ID]; !together {
			remaining = append(remaining, other)
		}
	}
	if err := servicespec.ValidateUDPProxyPairs(remaining); err != nil {
		return ServiceMutationResult{}, err
	}
	next := cloneService(service)
	next.State.Deletion = &storage.ServiceDeletion{
		Pending: true, RequestedAt: s.timestamp(),
		Retained: serviceRetainedResources(service, facts),
		Note:     "the deletion has not taken effect on every node yet",
	}
	next.UpdatedAt = s.timestamp()
	targets := uniqueAgentIDs(append(serviceRuntimeAgents(service, facts), serviceChangedTargets(&service, next, facts)...))
	result, err := s.commitService(ctx, &service, next, serviceCommit{
		Kind: "service.delete", Request: map[string]any{"service_id": id}, Targets: targets, Delete: true,
		Prepare: func(revisions map[string]int64) []storage.Service {
			stamped := cloneService(next)
			required := map[string]int{}
			for agentID, revision := range revisions {
				required[agentID] = int(revision)
			}
			stamped.State.Deletion.RequiredRevision = required
			return []storage.Service{stamped}
		},
	})
	if err != nil {
		return ServiceMutationResult{}, err
	}
	saved := next
	if len(result.Saved) > 0 {
		saved = result.Saved[0]
	}
	facts.replace(saved)
	ctx = storage.AfterMCPCommit(ctx)
	saved, err = s.cleanupManagedListeners(ctx, facts, saved)
	if err != nil {
		return ServiceMutationResult{}, err
	}
	operation := result.Operation
	return s.deletionResult(ctx, saved, &operation)
}

// serviceRetainedResources lists what a deletion keeps and why: the
// certificate of an https entry, the nodes and every shared relay listener
// the service used. Service-owned listeners are decided by the cleanup.
func serviceRetainedResources(service storage.Service, facts *serviceFacts) []storage.ServiceRetainedResource {
	retained := []storage.ServiceRetainedResource{}
	if serviceUsesHTTPS(service) {
		retained = append(retained, storage.ServiceRetainedResource{Kind: "certificate", Reason: serviceRetainedCertificateReason})
	}
	retained = append(retained, storage.ServiceRetainedResource{Kind: "agent", Reason: serviceRetainedAgentReason})
	managed := map[int]struct{}{}
	for _, id := range serviceManagedListenerIDs(service, facts) {
		managed[id] = struct{}{}
	}
	for _, id := range serviceListenerIDs(service) {
		if _, own := managed[id]; own {
			continue
		}
		retained = append(retained, storage.ServiceRetainedResource{Kind: "relay_listener", ID: strconv.Itoa(id), Reason: serviceRetainedSharedListenerReason})
	}
	return retained
}

// serviceUsesHTTPS reports an https entry, current or previous (cutover).
func serviceUsesHTTPS(service storage.Service) bool {
	https := func(config storage.Service) bool {
		if config.Kind != "" && config.Kind != storage.ServiceKindWeb {
			return false
		}
		scheme, _, ok := parseRuleFrontendTarget(config.Entry.FrontendURL)
		return ok && scheme == "https"
	}
	if service.Kind != storage.ServiceKindWeb {
		return false
	}
	if https(service) {
		return true
	}
	if cutover := service.State.Cutover; cutover != nil && cutover.Previous != nil {
		return https(cutover.Previous.Config)
	}
	return false
}

// retryDeletion retries the cleanup of service-owned listeners and checks
// whether every node applied the removal.
func (s *ServiceService) retryDeletion(ctx context.Context, facts *serviceFacts, service storage.Service) (ServiceMutationResult, error) {
	saved, err := s.cleanupManagedListeners(ctx, facts, service)
	if err != nil {
		return ServiceMutationResult{}, err
	}
	return s.deletionResult(ctx, saved, nil)
}

func (s *ServiceService) deletionResult(ctx context.Context, service storage.Service, operation *ServiceOperation) (ServiceMutationResult, error) {
	facts, err := s.loadFacts(ctx)
	if err != nil {
		return ServiceMutationResult{}, err
	}
	current, gone := service, true
	if stored, found := facts.service(service.ID); found {
		// Advance from the stored row so the guarded writes compare against it.
		current, gone, err = s.refresh(ctx, stored, facts)
		if err != nil {
			return ServiceMutationResult{}, err
		}
	}
	view := s.present(current, facts)
	if gone {
		view.Status = ServiceStatusDeleted
		view.StatusReason = "every node applied the deletion"
	}
	return ServiceMutationResult{Service: view, Operation: operation}, nil
}

// serviceManagedListenerIDs lists listeners owned by the service: the
// managed listener of the current and previous entry and any listener
// marked managed_by_service_id.
func serviceManagedListenerIDs(service storage.Service, facts *serviceFacts) []int {
	seen := map[int]struct{}{}
	add := func(id int) {
		if id > 0 {
			seen[id] = struct{}{}
		}
	}
	add(service.Routing.ManagedListenerID)
	if cutover := service.State.Cutover; cutover != nil && cutover.Previous != nil {
		add(cutover.Previous.Config.Routing.ManagedListenerID)
	}
	for _, row := range facts.listenerRows {
		if row.ManagedByServiceID != nil && *row.ManagedByServiceID == service.ID {
			add(row.ID)
		}
	}
	ids := make([]int, 0, len(seen))
	for id := range seen {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	return ids
}

// serviceListenerUsers returns the other services (not deleting) whose
// runtime entries use listenerID.
func serviceListenerUsers(facts *serviceFacts, listenerID, excludeID int) []int {
	users := []int{}
	for _, other := range facts.services {
		if other.ID == excludeID || serviceIsDeleting(other) {
			continue
		}
		for _, id := range serviceListenerIDs(other) {
			if id == listenerID {
				users = append(users, other.ID)
				break
			}
		}
	}
	return users
}

// cleanupManagedListeners deletes the service-owned listeners nobody else
// uses and records retained ones with the reason. Cleanup failures are kept
// on the deletion state so a retry can finish them.
func (s *ServiceService) cleanupManagedListeners(ctx context.Context, facts *serviceFacts, service storage.Service) (storage.Service, error) {
	next := cloneService(service)
	deletion := next.State.Deletion
	if deletion == nil {
		return service, nil
	}
	if deletion.RequiredRevision == nil {
		deletion.RequiredRevision = map[string]int{}
	}
	managedIDs := serviceManagedListenerIDs(service, facts)
	managed := map[string]struct{}{}
	for _, id := range managedIDs {
		managed[strconv.Itoa(id)] = struct{}{}
	}
	// Shared listeners recorded at deletion stay; the decisions about the
	// service-owned ones are made again below.
	retained := []storage.ServiceRetainedResource{}
	for _, item := range deletion.Retained {
		if _, own := managed[item.ID]; item.Kind == "relay_listener" && own {
			continue
		}
		retained = append(retained, item)
	}
	deleted := map[int]struct{}{}
	for _, id := range deletion.DeletedListenerIDs {
		deleted[id] = struct{}{}
	}
	failures := []string{}
	for _, listenerID := range managedIDs {
		if _, done := deleted[listenerID]; done {
			continue
		}
		row, found := facts.listener(listenerID)
		if !found {
			deletion.DeletedListenerIDs = append(deletion.DeletedListenerIDs, listenerID)
			continue
		}
		if users := serviceListenerUsers(facts, listenerID, service.ID); len(users) > 0 {
			retained = append(retained, storage.ServiceRetainedResource{
				Kind: "relay_listener", ID: strconv.Itoa(listenerID),
				Reason: fmt.Sprintf("relay listener is still used by service #%d, so it is kept", users[0]),
			})
			// The surviving users now share it like any shared listener.
			if err := s.store.SetRelayListenerManagedBy(ctx, listenerID, 0); err != nil {
				return service, err
			}
			continue
		}
		if s.relays == nil {
			failures = append(failures, fmt.Sprintf("relay listener %d: relay listener service is unavailable", listenerID))
			retained = append(retained, storage.ServiceRetainedResource{Kind: "relay_listener", ID: strconv.Itoa(listenerID), Reason: "cleanup failed; retry the deletion"})
			continue
		}
		agentID := strings.TrimSpace(row.AgentID)
		if _, err := s.relays.Delete(withoutMutationIdempotency(ctx), agentID, listenerID); err != nil && !errors.Is(err, ErrRelayListenerNotFound) {
			failures = append(failures, fmt.Sprintf("relay listener %d: %v", listenerID, err))
			retained = append(retained, storage.ServiceRetainedResource{Kind: "relay_listener", ID: strconv.Itoa(listenerID), Reason: "cleanup failed; retry the deletion: " + err.Error()})
			continue
		}
		deletion.DeletedListenerIDs = append(deletion.DeletedListenerIDs, listenerID)
		if agent, err := s.agents.Get(ctx, agentID); err == nil && agent.DesiredRevision > deletion.RequiredRevision[agentID] {
			deletion.RequiredRevision[agentID] = agent.DesiredRevision
		}
	}
	deletion.Retained = retained
	sort.Ints(deletion.DeletedListenerIDs)
	if len(failures) > 0 {
		next.State.LastError = "cleanup incomplete: " + strings.Join(failures, "; ")
	} else {
		next.State.LastError = ""
	}
	next.UpdatedAt = s.timestamp()
	saved, written, gone, err := s.saveObservedState(ctx, facts, next, service)
	if err != nil || written || gone {
		// A row deleted meanwhile (agent deletion cascade) stays deleted.
		return saved, err
	}
	if !serviceIsDeleting(saved) {
		return saved, nil
	}
	// Another writer changed other fields of the deleting row; the deletion
	// state is only written under the service lock, so carry it over once.
	merged := cloneService(saved)
	merged.State.Deletion = next.State.Deletion
	merged.State.LastError = next.State.LastError
	merged.UpdatedAt = s.timestamp()
	saved, _, _, err = s.saveObservedState(ctx, facts, merged, saved)
	return saved, err
}

// releaseUnusedManagedListeners cleans up listeners the service owned before
// a write and no longer uses: deleted when nobody uses them, otherwise
// released to shared. Failures leave the listener in place; they never fail
// the write that already committed.
func (s *ServiceService) releaseUnusedManagedListeners(ctx context.Context, facts *serviceFacts, before, after storage.Service) {
	still := map[int]struct{}{}
	for _, id := range serviceListenerIDs(after) {
		still[id] = struct{}{}
	}
	owned := map[int]struct{}{}
	for _, id := range []int{after.Routing.ManagedListenerID} {
		owned[id] = struct{}{}
	}
	if cutover := after.State.Cutover; cutover != nil && cutover.Previous != nil {
		owned[cutover.Previous.Config.Routing.ManagedListenerID] = struct{}{}
	}
	candidates := []int{before.Routing.ManagedListenerID}
	if cutover := before.State.Cutover; cutover != nil && cutover.Previous != nil {
		candidates = append(candidates, cutover.Previous.Config.Routing.ManagedListenerID)
	}
	for _, listenerID := range candidates {
		if listenerID <= 0 {
			continue
		}
		if _, used := still[listenerID]; used {
			continue
		}
		if _, keep := owned[listenerID]; keep {
			continue
		}
		row, found := facts.listener(listenerID)
		if !found {
			continue
		}
		if users := serviceListenerUsers(facts, listenerID, after.ID); len(users) > 0 {
			_ = s.store.SetRelayListenerManagedBy(ctx, listenerID, 0)
			continue
		}
		if s.relays != nil {
			_, _ = s.relays.Delete(withoutMutationIdempotency(ctx), strings.TrimSpace(row.AgentID), listenerID)
		}
	}
}
