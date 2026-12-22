package service

import (
	"context"
	"strings"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

// CompleteCutover retires the old entry of a cutover once the new entry is
// live. It is the confirmation step of parallel mode and may also be used
// to finish a replace cutover early.
func (s *ServiceService) CompleteCutover(ctx context.Context, id int) (ServiceMutationResult, error) {
	unlock := s.lockService(id)
	defer unlock()
	ctx, replay, err := s.startServiceChange(ctx, "service.cutover.complete", id, nil)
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
	plan, err := s.cutoverActionPlan(ctx, facts, service, "cutover/complete")
	if err != nil {
		return ServiceMutationResult{}, err
	}
	if err := s.validateServiceAction(ctx, plan, facts); err != nil {
		return ServiceMutationResult{}, err
	}
	retired, operation, err := s.retirePrevious(ctx, facts, service, "service.cutover.complete")
	if err != nil {
		return ServiceMutationResult{}, err
	}
	return ServiceMutationResult{Service: s.present(retired, facts), Operation: operation}, nil
}

// CancelCutover withdraws the new entry and restores the old configuration,
// which never stopped serving.
func (s *ServiceService) CancelCutover(ctx context.Context, id int) (ServiceMutationResult, error) {
	unlock := s.lockService(id)
	defer unlock()
	ctx, replay, err := s.startServiceChange(ctx, "service.cutover.cancel", id, nil)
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
	plan, err := s.cutoverActionPlan(ctx, facts, service, "cutover/cancel")
	if err != nil {
		return ServiceMutationResult{}, err
	}
	if err := s.validateServiceAction(ctx, plan, facts); err != nil {
		return ServiceMutationResult{}, err
	}
	return s.cancelCutover(ctx, facts, service, plan.service)
}

func (s *ServiceService) cutoverActionPlan(ctx context.Context, facts *serviceFacts, service storage.Service, action string) (*servicePlan, error) {
	cutover := service.State.Cutover
	if cutover == nil || cutover.Previous == nil {
		return nil, newConflictError("service %d has no entry cutover", service.ID)
	}
	// The caller's access to the old node may have changed since the move.
	// Check both sides before disclosing an address or retiring either entry.
	for _, entry := range []*storage.Service{&service, &cutover.Previous.Config} {
		if err := s.authorizeServiceReferences(ctx, facts, entry, nil); err != nil {
			return nil, err
		}
	}
	if action == "cutover/complete" {
		ready, failure := s.newEntryReady(service, facts)
		if failure != "" {
			return nil, newConflictError("the old entry keeps serving because %s", failure)
		}
		if !ready {
			return nil, newConflictError("the new entry is not live yet; the old entry keeps serving")
		}
		return serviceActionPlan(facts, service, s.retiringEntry(service), action), nil
	}
	previous := cutover.Previous
	restored := cloneService(previous.Config)
	restored.ID = service.ID
	restored.Kind = service.Kind
	restored.Name = service.Name
	restored.Tags = append([]string(nil), service.Tags...)
	restored.EntryToken = previous.EntryToken
	if restored.EntryToken == "" {
		restored.EntryToken = service.EntryToken
	}
	restored.Revision = previous.Revision
	restored.CreatedAt = service.CreatedAt
	restored.UpdatedAt = s.timestamp()
	restored.State = cloneService(service).State
	restored.State.SecondaryEntryID = previous.SecondaryEntryID
	restored.State.Cutover = nil
	restored.State.LastError = ""
	restored.State.Probes = []storage.ServiceProbe{}
	restored.State.PathSummary = s.pathSummary(facts, restored, serviceResolvedPathMode(restored))
	if previous.EntryID > 0 && previous.EntryID != service.ID {
		// A migrated in-flight cutover kept the old rule ID for the old
		// entry; the restored entry now runs under the service ID.
		restored.Revision = 0
	}

	return serviceActionPlan(facts, service, restored, action), nil
}

func (s *ServiceService) cancelCutover(ctx context.Context, facts *serviceFacts, service, restored storage.Service) (ServiceMutationResult, error) {
	id := service.ID
	targets := serviceChangedTargets(&service, restored, facts)
	if len(targets) == 0 {
		targets = []string{service.EntryAgentID}
	}
	result, err := s.commitService(ctx, &service, restored, serviceCommit{
		Kind: "service.cutover.cancel", Request: map[string]any{"service_id": id, "action": "cancel"}, Targets: targets,
		Prepare: func(revisions map[string]int64) []storage.Service {
			stamped := cloneService(restored)
			if stamped.Revision <= 0 {
				stampServiceRevision(&stamped, revisions)
			}
			return []storage.Service{stamped}
		},
	})
	if err != nil {
		return ServiceMutationResult{}, err
	}
	saved := restored
	if len(result.Saved) > 0 {
		saved = result.Saved[0]
	}
	facts.replace(saved)
	s.releaseUnusedManagedListeners(ctx, facts, service, saved)
	refreshed, err := s.loadFacts(ctx)
	if err != nil {
		return ServiceMutationResult{}, err
	}
	if current, ok := refreshed.service(saved.ID); ok {
		saved = current
	}
	operation := result.Operation
	return ServiceMutationResult{Service: s.present(saved, refreshed), Operation: &operation}, nil
}

func (s *ServiceService) retiringEntry(service storage.Service) storage.Service {
	cutover := service.State.Cutover
	next := cloneService(service)
	next.State.Cutover = &storage.ServiceCutover{
		Mode: cutover.Mode, Phase: storage.ServiceCutoverPhaseRetiring, StartedAt: cutover.StartedAt,
	}
	next.UpdatedAt = s.timestamp()
	return next
}

// retirePrevious removes the old entry of a cutover in its own revision and
// tracks that revision until the old node applied it (phase retiring).
func (s *ServiceService) retirePrevious(ctx context.Context, facts *serviceFacts, service storage.Service, kind string) (storage.Service, *ServiceOperation, error) {
	cutover := service.State.Cutover
	next := s.retiringEntry(service)
	targets := serviceChangedTargets(&service, next, facts)
	if len(targets) == 0 {
		next.State.Cutover = nil
		// No node changes: a state-only write, guarded against concurrent
		// writers that do not take the service lock.
		if err := s.saveServiceIfCurrent(ctx, next, service); err != nil {
			return service, nil, err
		}
		facts.replace(next)
		return next, nil, nil
	}
	oldAgent := strings.TrimSpace(cutover.Previous.Config.EntryAgentID)
	result, err := s.commitService(ctx, &service, next, serviceCommit{
		Kind: kind, Request: map[string]any{"service_id": service.ID, "retire_agent_id": oldAgent}, Targets: targets,
		Prepare: func(revisions map[string]int64) []storage.Service {
			stamped := cloneService(next)
			required := map[string]int{}
			for agentID, revision := range revisions {
				if agentID != stamped.EntryAgentID {
					required[agentID] = int(revision)
				}
			}
			stamped.State.Cutover.RequiredRevision = required
			return []storage.Service{stamped}
		},
	})
	if err != nil {
		return service, nil, err
	}
	saved := next
	if len(result.Saved) > 0 {
		saved = result.Saved[0]
	}
	facts.replace(saved)
	s.releaseUnusedManagedListeners(ctx, facts, service, saved)
	operation := result.Operation
	return saved, &operation, nil
}
