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
	impact.AffectedAgents = uniqueAgentIDs(append(serviceRuntimeAgents(before, facts), serviceRuntimeAgents(plan.service, facts)...))
	if plan.listener != nil {
		impact.AffectedAgents = uniqueAgentIDs(append(impact.AffectedAgents, plan.listener.AgentID))
	}
	sort.Strings(impact.AffectedAgents)
	impact.ListenerIDs = append(serviceListenerIDs(before), serviceListenerIDs(plan.service)...)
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
	for _, id := range impact.ListenerIDs {
		if row, found := facts.listener(id); found {
			listeners = append(listeners, row)
		}
	}
	var profiles []storage.EgressProfileRow
	for _, row := range facts.egressProfiles {
		if id := plan.service.EgressProfileID; id != nil && row.ID == *id {
			profiles = append(profiles, row)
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
	return serviceDigest([]any{before, plan.inputDigest, impact, plan.path.Mode, plan.path.Determined, listener, plan.certificate, plan.cutover, listeners, profiles})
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
