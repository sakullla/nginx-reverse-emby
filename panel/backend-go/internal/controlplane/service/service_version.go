package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"sort"
	"strings"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service/servicespec"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

var (
	ErrServiceVersionRequired = errors.New("read the current service and supply its version")
	ErrServiceVersionConflict = errors.New("service configuration changed; compare your edits with the latest version")
	ErrServicePlanConflict    = errors.New("the service plan changed; preview it again")
)

type serviceVersionKey struct{}
type servicePlanKey struct{}
type serviceOfflinePreviewKey struct{}

// WithServiceVersion binds the version seen by the editor to a write. HTTP
// callers must supply a version. Internal reconciliation uses the checked
// before-image inside the same transaction, without a client precondition.
func WithServiceVersion(ctx context.Context, version string) context.Context {
	return context.WithValue(ctx, serviceVersionKey{}, strings.TrimSpace(version))
}

func WithServicePlanToken(ctx context.Context, token string) context.Context {
	return context.WithValue(ctx, servicePlanKey{}, strings.TrimSpace(token))
}

// WithoutServiceProbes allows a caller with only preview permission to run the
// planner without sending reachability tasks. Unverified paths remain unknown.
func WithoutServiceProbes(ctx context.Context) context.Context {
	return context.WithValue(ctx, serviceOfflinePreviewKey{}, true)
}

func checkServiceVersion(ctx context.Context, current storage.Service) error {
	version, required := ctx.Value(serviceVersionKey{}).(string)
	if !required {
		return nil
	}
	if version == "" {
		return ErrServiceVersionRequired
	}
	if version != current.ConfigVersion {
		return ErrServiceVersionConflict
	}
	return nil
}

type ServiceImpact struct {
	ChangedFields     []string         `json:"changed_fields"`
	AffectedAgents    []string         `json:"affected_agents"`
	ListenerIDs       []int            `json:"listener_ids"`
	ConnectionImpact  bool             `json:"connection_impact"`
	CertificateAction string           `json:"certificate_action,omitempty"`
	Before            *storage.Service `json:"before,omitempty"`
	RetiringEntry     *storage.Service `json:"retiring_entry,omitempty"`
	After             storage.Service  `json:"after"`
}

func serviceDigest(value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func serviceImpact(plan *servicePlan, facts *serviceFacts) ServiceImpact {
	before := storage.Service{}
	impact := ServiceImpact{}
	if plan.previous != nil {
		before = *plan.previous
		safe, _ := storage.ServiceHistoryConfig(before)
		impact.Before = &safe
	}
	impact.After, _ = storage.ServiceHistoryConfig(plan.service)
	impact.ChangedFields = storage.ServiceHistoryFields(before, plan.service)
	impact.ConnectionImpact = plan.previous != nil && before.Enabled && serviceForwardingChanged(before, plan.service)
	// Completing a move removes a serving entry even though the active
	// configuration itself is unchanged. Never expose the cutover state.
	if cutover := before.State.Cutover; (plan.action == "cutover/complete" || plan.action == "delete") && cutover != nil && cutover.Previous != nil {
		retiring, _ := storage.ServiceHistoryConfig(cutover.Previous.Config)
		impact.RetiringEntry = &retiring
		impact.ConnectionImpact = before.Enabled || retiring.Enabled
	}
	impact.AffectedAgents = uniqueAgentIDs(append(serviceRuntimeAgents(before, facts), serviceRuntimeAgents(plan.service, facts)...))
	if plan.listener != nil {
		impact.AffectedAgents = uniqueAgentIDs(append(impact.AffectedAgents, plan.listener.AgentID))
	}
	impact.ListenerIDs = append(serviceListenerIDs(before), serviceListenerIDs(plan.service)...)
	if plan.action == "delete" {
		impact.ChangedFields = []string{"deletion"}
		impact.ConnectionImpact = impact.ConnectionImpact || before.Enabled
		impact.CertificateAction = "retain"
		for _, id := range serviceManagedListenerIDs(before, facts) {
			impact.ListenerIDs = append(impact.ListenerIDs, id)
			if row, ok := facts.listener(id); ok {
				impact.AffectedAgents = append(impact.AffectedAgents, row.AgentID)
			}
		}
		impact.AffectedAgents = uniqueAgentIDs(impact.AffectedAgents)
	}
	sort.Strings(impact.AffectedAgents)
	sort.Ints(impact.ListenerIDs)
	impact.ListenerIDs = slices.Compact(impact.ListenerIDs)
	if plan.certificate != nil {
		impact.CertificateAction = plan.certificate.Action
	}
	return impact
}

// Include the actual references and decision, not probe timestamps, runtime
// entry allocations or volatile revision progress. A new preview is needed
// when an old one would affect different resources.
func servicePlanToken(plan *servicePlan, facts *serviceFacts) string {
	impact := serviceImpact(plan, facts)
	var listeners []storage.RelayListenerRow
	// Row JSON deliberately omits lifetime identities. Bind each resource
	// separately, even when another legacy dependency has no identity yet.
	var identities []string
	for _, id := range impact.ListenerIDs {
		if row, found := facts.listener(id); found {
			listeners = append(listeners, row)
			identities = append(identities, row.ServiceIdentity)
		}
	}
	var profiles []storage.EgressProfileRow
	for _, row := range facts.egressProfiles {
		current := plan.service.EgressProfileID
		old := impact.RetiringEntry
		if (current != nil && row.ID == *current) || (old != nil && old.EgressProfileID != nil && row.ID == *old.EgressProfileID) {
			profiles = append(profiles, row)
			identities = append(identities, row.ServiceIdentity)
		}
	}
	var before string
	if plan.previous != nil {
		before = plan.previous.ConfigVersion
	}
	// A create preview uses a provisional service id.
	impact.After.ID = 0
	listener := plan.listener
	if listener.needsCreate() {
		provisional := *listener
		provisional.Name = ""
		listener = &provisional
	}
	// A full edit preview and a PATCH of the same metadata or enabled flag
	// describe the same mutation. Bind client notes without exposing them.
	input := plan.inputDigest
	if plan.previous != nil && plan.action == "" {
		simple := true
		for _, field := range impact.ChangedFields {
			switch field {
			case "name", "tags", "enabled", "client_check":
			default:
				simple = false
			}
		}
		if simple {
			input = ""
			if check := plan.service.State.ClientCheck; check != nil {
				input = serviceDigest([]any{check.Confirmed, check.Note})
			}
		}
	}
	return serviceDigest([]any{before, plan.action, input, impact, plan.path.Mode, plan.path.Determined, listener, plan.certificate, plan.cutover, listeners, profiles, identities})
}

func serviceActionPlan(facts *serviceFacts, previous, next storage.Service, action string) *servicePlan {
	path := serviceObservedPath(next, facts)
	plan := &servicePlan{
		previous: &previous, service: next, action: action,
		path: ServicePathPlan{Mode: path.Mode, Requested: path.Requested, Determined: path.Determined, Summary: path.Summary,
			Reason: path.Reason, EntryAgentID: next.EntryAgentID, ServiceAgentID: next.ServiceAgentID, DialAgentID: next.EntryAgentID},
	}
	if path.Mode == storage.ServicePathRelay {
		plan.path.DialAgentID = next.ServiceAgentID
	}
	if action == "patch" {
		plan.action = ""
	}
	if cutover := previous.State.Cutover; cutover != nil && cutover.Previous != nil {
		plan.cutover = &ServiceCutoverPlan{Mode: cutover.Mode, FromAgentID: cutover.Previous.Config.EntryAgentID, ToAgentID: previous.EntryAgentID}
	}
	return plan
}

func (s *ServiceService) validateServiceAction(ctx context.Context, plan *servicePlan, facts *serviceFacts) error {
	token, _ := ctx.Value(servicePlanKey{}).(string)
	if token == "" {
		return nil
	}
	fresh, err := s.loadFacts(ctx)
	if err != nil {
		return err
	}
	return validatePlannedChange(ctx, plan, facts, fresh)
}

// PreviewAction uses the same candidate as the corresponding partial write.
// It never replaces unspecified fields or converts a PATCH into a PUT.
func (s *ServiceService) PreviewAction(ctx context.Context, id int, action string, patch ServicePatch) (ServicePreview, error) {
	previous, facts, err := s.loadService(ctx, id)
	if err != nil {
		return ServicePreview{}, err
	}
	if serviceIsDeleting(previous) {
		return ServicePreview{}, newConflictError("service %d is being deleted", id)
	}
	var plan *servicePlan
	switch action {
	case "delete":
		if err := servicespec.ValidateUDPProxyPairs(facts.servicesExcept(id)); err != nil {
			return ServicePreview{}, err
		}
		plan, err = s.deletePlan(ctx, facts, previous)
	case "patch", "enable", "disable":
		if action != "patch" {
			enabled := action == "enable"
			patch = ServicePatch{Enabled: &enabled}
		}
		plan, err = s.patchPlan(ctx, facts, previous, patch, true)
	case "retry":
		plan, err = s.plan(ctx, facts, planRequest{input: serviceInputFromService(previous), previous: &previous, id: id, retry: true, dryRun: true})
	case "cutover/complete", "cutover/cancel":
		plan, err = s.cutoverActionPlan(ctx, facts, previous, action)
	default:
		return ServicePreview{}, ErrInvalidArgument
	}
	if err != nil {
		return ServicePreview{}, err
	}
	return buildServicePreview(plan, facts), nil
}

func buildServicePreview(plan *servicePlan, facts *serviceFacts) ServicePreview {
	impact := serviceImpact(plan, facts)
	preview := ServicePreview{Valid: true, Errors: []servicespec.FieldError{}, Plan: plan.public(), Impact: &impact, PlanToken: servicePlanToken(plan, facts)}
	// A diff must not reintroduce live credentials via a second copy of the
	// candidate, the human-readable path or a probe's raw target and error.
	preview.Plan.Service = impact.After
	for i, backend := range plan.service.Backends {
		if backend.URL != impact.After.Backends[i].URL {
			preview.Plan.Path.Summary = strings.ReplaceAll(preview.Plan.Path.Summary, backend.URL, impact.After.Backends[i].URL)
			preview.Plan.Probes = []storage.ServiceProbe{}
		}
	}
	if plan.previous != nil {
		preview.Version = plan.previous.ConfigVersion
	}
	return preview
}

func validatePlannedChange(ctx context.Context, plan *servicePlan, original, fresh *serviceFacts) error {
	if plan.previous != nil {
		current, found := fresh.service(plan.previous.ID)
		if !found || !storage.ServiceVersionMatches(current, *plan.previous) {
			return ErrServiceVersionConflict
		}
	}
	token, _ := ctx.Value(servicePlanKey{}).(string)
	planned := servicePlanToken(plan, original)
	if planned == "" || token != "" && token != planned || planned != servicePlanToken(plan, fresh) {
		return ErrServicePlanConflict
	}
	return nil
}
