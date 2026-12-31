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

// Admission gates of service writes. They are the rule-era gates of the
// HTTP/L4 rule CRUD path, applied to services:
//   - referenced resources (agents, relay listeners, egress profiles, plugin
//     instances) are authorized for the caller (authorizeReferencedResource);
//   - quota is counted per runtime entry exactly as rules counted it
//     (http_rule rule_count/application_count, l4_rule public_port_count);
//   - plugin-provider HTTP backends pass validateHTTPBackendProviders;
//   - policy_ref is validated against the entry agent's policy catalog under
//     the per-agent policy catalog fence.

// serviceSystemPrincipal attributes writes the control plane makes on its
// own (automatic retirement, deletion completion) during observation.
const serviceSystemPrincipal = "system:service-center"

// serviceQuotaDelta is one quota counter change of a service write.
type serviceQuotaDelta struct {
	ResourceKind string
	ResourceID   string
	OwnerAgentID string
	Metric       string
	Delta        int64
}

type serviceQuotaKey struct {
	kind   string
	id     string
	owner  string
	metric string
}

// serviceQuotaFootprint is the quota a service holds: one http_rule (rule
// and application) per web entry, the listen ports of each port entry. A
// cutover holds both entries; a deleting service holds none.
func serviceQuotaFootprint(service *storage.Service) map[serviceQuotaKey]int64 {
	footprint := map[serviceQuotaKey]int64{}
	if service == nil {
		return footprint
	}
	rows, err := storage.CompileServiceRows(*service)
	if err != nil {
		return footprint
	}
	for _, row := range rows.HTTPRules {
		agentID := strings.TrimSpace(row.AgentID)
		id := fmt.Sprintf("%s:%d", agentID, row.ID)
		footprint[serviceQuotaKey{kind: "http_rule", id: id, owner: agentID, metric: "rule_count"}]++
		footprint[serviceQuotaKey{kind: "http_rule", id: id, owner: agentID, metric: "application_count"}]++
	}
	for _, row := range rows.L4Rules {
		agentID := strings.TrimSpace(row.AgentID)
		id := fmt.Sprintf("%s:%d", agentID, row.ID)
		footprint[serviceQuotaKey{kind: "l4_rule", id: id, owner: agentID, metric: "public_port_count"}] += int64(l4RulePortCount(l4RuleFromRow(row)))
	}
	return footprint
}

// serviceQuotaDeltas lists the quota changes from before to after. Releases
// come first so a move or a port range change can reuse what it frees.
// ConsumeQuotaForResource keeps one allocation per resource and metric: a
// positive delta on an allocated resource is a no-op and a negative delta
// releases the whole allocation. A changed amount (port range resize) is
// therefore written as a release of the old amount followed by a consume of
// the new one.
func serviceQuotaDeltas(before, after *storage.Service) []serviceQuotaDelta {
	left := serviceQuotaFootprint(before)
	right := serviceQuotaFootprint(after)
	keys := map[serviceQuotaKey]struct{}{}
	for key := range left {
		keys[key] = struct{}{}
	}
	for key := range right {
		keys[key] = struct{}{}
	}
	deltas := []serviceQuotaDelta{}
	for key := range keys {
		if right[key] == left[key] {
			continue
		}
		if left[key] > 0 {
			deltas = append(deltas, serviceQuotaDelta{ResourceKind: key.kind, ResourceID: key.id, OwnerAgentID: key.owner, Metric: key.metric, Delta: -left[key]})
		}
		if right[key] > 0 {
			deltas = append(deltas, serviceQuotaDelta{ResourceKind: key.kind, ResourceID: key.id, OwnerAgentID: key.owner, Metric: key.metric, Delta: right[key]})
		}
	}
	sort.Slice(deltas, func(i, j int) bool {
		if (deltas[i].Delta < 0) != (deltas[j].Delta < 0) {
			return deltas[i].Delta < 0
		}
		if deltas[i].ResourceID != deltas[j].ResourceID {
			return deltas[i].ResourceID < deltas[j].ResourceID
		}
		return deltas[i].Metric < deltas[j].Metric
	})
	return deltas
}

// applyServiceQuota consumes and releases quota inside the revision
// transaction, as rule writes did.
func applyServiceQuota(ctx context.Context, store any, deltas []serviceQuotaDelta) error {
	for _, delta := range deltas {
		if err := consumeResourceQuota(ctx, store, delta.ResourceKind, delta.ResourceID, "agent", delta.OwnerAgentID, delta.Metric, delta.Delta); err != nil {
			return err
		}
	}
	return nil
}

// servicePolicyAgents lists the agents whose policy catalog fence a write
// of before→after must hold: every agent running an entry before or after.
func servicePolicyAgents(before *storage.Service, after storage.Service) []string {
	agents := []string{}
	if before != nil {
		agents = append(agents, storage.ServiceEntryAgentIDs(*before)...)
	}
	agents = append(agents, storage.ServiceEntryAgentIDs(after)...)
	return uniqueAgentIDs(agents)
}

func servicePolicyExtension(service storage.Service) string {
	if service.Kind == storage.ServiceKindPort {
		return policyExtensionL4
	}
	return policyExtensionHTTP
}

// validateServicePolicyRef checks policy_ref against the entry agent's
// active policies. It fills Host-owned overlay metadata like rules did.
func validateServicePolicyRef(ctx context.Context, store any, service *storage.Service) error {
	if service == nil || service.PolicyRef == nil {
		return nil
	}
	return validateRulePolicyReference(ctx, store, service.EntryAgentID, service.PolicyRef, servicePolicyExtension(*service))
}

// prepareCommit attaches the quota deltas and policy fence agents of a
// before→after write to commit and ensures the policy catalog fences (they
// must exist before the revision transaction locks them).
func (s *ServiceService) prepareCommit(ctx context.Context, before *storage.Service, after storage.Service, commit *serviceCommit) error {
	commit.Quota = serviceQuotaDeltas(before, &after)
	commit.PolicyAgents = servicePolicyAgents(before, after)
	for _, agentID := range commit.PolicyAgents {
		if err := ensureRulePolicyCatalogFence(ctx, s.store, agentID); err != nil {
			return err
		}
	}
	return nil
}

// commitService runs one service revision mutation with the admission
// gates of the write attached.
func (s *ServiceService) commitService(ctx context.Context, before *storage.Service, after storage.Service, commit serviceCommit) (serviceCommitResult, error) {
	if err := s.prepareCommit(ctx, before, after, &commit); err != nil {
		return serviceCommitResult{}, err
	}
	if before != nil {
		expected := cloneService(*before)
		commit.Expected = &expected
	}
	return s.committer.Commit(ctx, commit)
}

// Planned listener creation is authorized against its node.
func (s *ServiceService) authorizeServiceReferences(ctx context.Context, facts *serviceFacts, service *storage.Service, plan *servicePlan) error {
	authorize := func(kind, id string) error {
		return authorizeReferencedResource(ctx, s.store, kind, id)
	}
	agents := []string{service.EntryAgentID}
	if agentID := strings.TrimSpace(service.ServiceAgentID); agentID != "" {
		agents = append(agents, agentID)
	}
	if plan != nil && plan.listener.needsCreate() {
		agents = append(agents, plan.listener.AgentID)
	}
	for _, agentID := range uniqueAgentIDs(agents) {
		if err := authorize("agent", agentID); err != nil {
			return err
		}
	}
	for _, layer := range storage.ServiceRelayLayers(*service) {
		for _, listenerID := range layer {
			row, ok := facts.listener(listenerID)
			if !ok {
				continue
			}
			if err := authorize("relay_listener", fmt.Sprintf("%s:%d", strings.TrimSpace(row.AgentID), row.ID)); err != nil {
				return err
			}
		}
	}
	if service.EgressProfileID != nil {
		if err := authorize("egress_profile", strconv.Itoa(*service.EgressProfileID)); err != nil {
			return err
		}
	}
	return nil
}

// admitService runs the planning-time gates on a normalized service: caller
// authorization of every referenced resource, plugin provider admission,
// the default official WAF policy (web create and update) and policy_ref
// validation.
func (s *ServiceService) admitService(ctx context.Context, facts *serviceFacts, service *storage.Service, previous *storage.Service, plan *servicePlan) error {
	if err := s.authorizeServiceReferences(ctx, facts, service, plan); err != nil {
		return err
	}
	var policies []storage.PluginPolicy
	policiesLoaded := false
	if service.Kind == storage.ServiceKindWeb {
		if err := s.admitHTTPProviders(ctx, service.EntryAgentID, service.Backends); err != nil {
			return serviceAdmissionFieldError("backends", err)
		}
		// Rule-era semantics (rules.go create and update): every web write
		// without a policy attachment gets the official WAF of its entry
		// agent in observe mode, on create and on update, including an entry
		// node change. An attachment the input keeps is never replaced.
		if service.PolicyRef == nil || strings.TrimSpace(service.PolicyRef.ID) == "" {
			if catalogStore, ok := s.store.(rulePolicyCatalogStore); ok {
				loaded, err := catalogStore.LoadAgentPluginPolicies(ctx, service.EntryAgentID)
				if err != nil {
					return fmt.Errorf("resolve default waf policy_ref: %w", err)
				}
				policies = loaded
				policiesLoaded = true
				service.PolicyRef = defaultOfficialWAFPolicyRef(policies, nil)
			} else {
				service.PolicyRef = nil
			}
		}
	}
	if service.PolicyRef != nil {
		if policiesLoaded {
			if err := validateRulePolicyReferenceInCatalog(service.EntryAgentID, policies, service.PolicyRef, servicePolicyExtension(*service)); err != nil {
				return serviceAdmissionFieldError("policy_ref", err)
			}
		} else if err := validateServicePolicyRef(ctx, s.store, service); err != nil {
			return serviceAdmissionFieldError("policy_ref", err)
		}
	}
	return nil
}

// admitHTTPProviders runs the rule-era plugin provider admission for the
// plugin-provider backends of a web service on its entry agent.
func (s *ServiceService) admitHTTPProviders(ctx context.Context, agentID string, backends []storage.ServiceBackend) error {
	hasProvider := false
	for _, backend := range backends {
		if backend.PluginProvider != nil {
			hasProvider = true
			break
		}
	}
	if !hasProvider {
		return nil
	}
	store, ok := s.store.(httpProviderAdmissionStore)
	if !ok {
		return fmt.Errorf("%w: HTTP backend provider admission is unavailable", ErrInvalidArgument)
	}
	return validateHTTPBackendProviderAdmission(ctx, s.cfg, store, agentID, backupServiceHTTPBackends(backends), false)
}

// serviceAdmissionFieldError reports an invalid reference as a field error;
// authorization and infrastructure errors pass through unchanged.
func serviceAdmissionFieldError(field string, err error) error {
	if err == nil {
		return nil
	}
	if !errors.Is(err, ErrInvalidArgument) {
		return err
	}
	message := strings.TrimPrefix(err.Error(), ErrInvalidArgument.Error()+": ")
	return &servicespec.ValidationError{Fields: []servicespec.FieldError{{Field: field, Message: message}}}
}

// serviceConditionalSaver saves a service only while the stored row is still
// the version the write was planned from.
type serviceConditionalSaver interface {
	SaveServiceIfCurrent(context.Context, storage.Service, storage.Service) error
}

var _ serviceConditionalSaver = (*storage.GormStore)(nil)

// saveServiceIfCurrent writes a runtime-neutral change (name, tags, state)
// without a revision, refusing to overwrite a concurrent change or to bring
// back a service deleted meanwhile (for example by a plugin cascade).
func (s *ServiceService) saveServiceIfCurrent(ctx context.Context, next storage.Service, expected storage.Service) error {
	if saver, ok := s.store.(serviceConditionalSaver); ok {
		return serviceConcurrentWriteError(saver.SaveServiceIfCurrent(ctx, next, expected))
	}
	current, found, err := s.store.GetService(ctx, expected.ID)
	if err != nil {
		return err
	}
	if !found {
		return newConflictError("service %d was deleted", expected.ID)
	}
	if !storage.ServiceVersionMatches(current, expected) {
		return newConflictError("service %d was modified by another write; reload and retry", expected.ID)
	}
	return s.store.SaveService(ctx, next)
}

// serviceConcurrentWriteError reports a stale-read write as a conflict.
func serviceConcurrentWriteError(err error) error {
	if err != nil && errors.Is(err, storage.ErrServiceChanged) {
		return newConflictError("%s", strings.TrimPrefix(err.Error(), storage.ErrServiceChanged.Error()+": "))
	}
	return err
}

// serviceSystemContext is the context of writes the control plane makes on
// its own while observing: no client idempotency key, system principal.
func serviceSystemContext(ctx context.Context) context.Context {
	return WithSystemMutationPrincipal(withoutMutationIdempotency(ctx), serviceSystemPrincipal)
}
