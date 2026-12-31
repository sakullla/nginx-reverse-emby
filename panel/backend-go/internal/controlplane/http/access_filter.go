package http

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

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

// listAccess checks the visibility of the items of one list with the
// answers of visibleResource. For more than one item of a restricted caller
// it reads the resource bindings of the involved kinds once
// (authz.ResourceAccess) and checks each item in memory.
type listAccess struct {
	ctx        context.Context
	restricted bool
	manager    *authz.Manager
	actor      authz.Actor
	batch      *authz.ResourceAccess
}

// listAccess prepares the visibility checks of about items resources of
// the given kinds.
func (d Dependencies) listAccess(ctx context.Context, items int, kinds ...string) (*listAccess, error) {
	if !d.accessFilteringActive(ctx) {
		return &listAccess{ctx: ctx}, nil
	}
	actor, _ := ctx.Value(actorContextKey{}).(authz.Actor)
	access := &listAccess{ctx: ctx, restricted: true, manager: d.AccessManager, actor: actor}
	if items < 2 {
		return access, nil
	}
	batch, err := d.AccessManager.ResourceAccess(ctx, actor, kinds...)
	if err != nil {
		return nil, err
	}
	access.batch = batch
	return access, nil
}

func (a *listAccess) visible(kind, id string) (bool, error) {
	if !a.restricted {
		return true, nil
	}
	if a.batch != nil {
		return a.batch.CanAccess(a.ctx, kind, id)
	}
	return a.manager.CanAccessResource(a.ctx, a.actor, kind, id)
}

// serviceReferenceVisible: services are authorized through their runtime
// entry, as in serviceVisible.
func (a *listAccess) serviceReferenceVisible(ref service.ServiceReference) (bool, error) {
	return a.visible(serviceReferenceKind(ref), resourceKey(ref.EntryAgentID, ref.ID))
}

func (a *listAccess) serviceReferences(refs []service.ServiceReference) ([]service.ServiceReference, error) {
	result := make([]service.ServiceReference, 0, len(refs))
	for _, ref := range refs {
		visible, err := a.serviceReferenceVisible(ref)
		if err != nil {
			return nil, err
		}
		if visible {
			result = append(result, ref)
		}
	}
	return result, nil
}

// serviceAccessKinds are the binding kinds that authorize services.
var serviceAccessKinds = []string{"http_rule", "l4_rule"}

func serviceReferenceKind(ref service.ServiceReference) string {
	if ref.Kind == storage.ServiceKindPort {
		return "l4_rule"
	}
	return "http_rule"
}

// filterVisible keeps the items the caller may see; key returns the
// resource kind and id of an item.
func filterVisible[T any](access *listAccess, items []T, key func(T) (string, string)) ([]T, error) {
	result := make([]T, 0, len(items))
	for _, item := range items {
		visible, err := access.visible(key(item))
		if err != nil {
			return nil, err
		}
		if visible {
			result = append(result, item)
		}
	}
	return result, nil
}

func (d Dependencies) filterAgents(ctx context.Context, items []service.AgentSummary) ([]service.AgentSummary, error) {
	access, err := d.listAccess(ctx, len(items), "agent")
	if err != nil {
		return nil, err
	}
	return filterVisible(access, items, func(item service.AgentSummary) (string, string) { return "agent", item.ID })
}

func (d Dependencies) filterHTTPRules(ctx context.Context, items []service.HTTPRule) ([]service.HTTPRule, error) {
	access, err := d.listAccess(ctx, len(items), "http_rule")
	if err != nil {
		return nil, err
	}
	return filterVisible(access, items, func(item service.HTTPRule) (string, string) {
		return "http_rule", resourceKey(item.AgentID, item.ID)
	})
}

func (d Dependencies) filterRelayListeners(ctx context.Context, items []service.RelayListener) ([]service.RelayListener, error) {
	access, err := d.listAccess(ctx, len(items), "relay_listener")
	if err != nil {
		return nil, err
	}
	return filterVisible(access, items, func(item service.RelayListener) (string, string) {
		return "relay_listener", resourceKey(item.AgentID, item.ID)
	})
}

// relayListenerAccess checks relay listeners one by one in memory (options
// lists, whose size is only known while filtering).
func (d Dependencies) relayListenerAccess(ctx context.Context) (func(service.RelayListener) (bool, error), error) {
	access, err := d.listAccess(ctx, 2, "relay_listener")
	if err != nil {
		return nil, err
	}
	return func(listener service.RelayListener) (bool, error) {
		return access.visible("relay_listener", resourceKey(listener.AgentID, listener.ID))
	}, nil
}

// filterCertificates keeps the certificates the caller may see: the
// certificate itself and every target agent must be visible. Their
// Reports may also belong to implicit HTTPS targets and previous targets.
func (d Dependencies) filterCertificates(ctx context.Context, _ string, items []service.ManagedCertificate) ([]service.ManagedCertificate, error) {
	checks := 0
	for _, item := range items {
		checks += 1 + len(item.TargetAgentIDs) + len(item.UsedByServices) + len(item.AgentReports)
	}
	access, err := d.listAccess(ctx, checks, "certificate", "agent", "http_rule", "l4_rule")
	if err != nil {
		return nil, err
	}
	result := make([]service.ManagedCertificate, 0, len(items))
	for _, item := range items {
		visible, err := access.certificateVisible(item)
		if err != nil {
			return nil, err
		}
		if visible {
			item.AgentReports, err = visibleCertificateReports(access, item.AgentReports)
			if err != nil {
				return nil, err
			}
			if item.UsedByServices != nil {
				refs, err := access.serviceReferences(item.UsedByServices)
				if err != nil {
					return nil, err
				}
				item.UsedByServices = refs
			}
			result = append(result, item)
		}
	}
	return result, nil
}

// Preserve the shared inventory. Reports are typed on a fresh response
// and decoded JSON objects on an idempotency replay.
func visibleCertificateReports[T any](access *listAccess, reports map[string]T) (map[string]T, error) {
	if len(reports) == 0 || !access.restricted || access.actor.Has(authz.PermissionAll) {
		return reports, nil
	}
	visible := make(map[string]T)
	for id, report := range reports {
		if strings.TrimSpace(id) == "" {
			continue
		}
		if ok, err := access.visible("agent", id); err != nil {
			return nil, err
		} else if ok {
			visible[id] = report
		}
	}
	return visible, nil
}

// A write has already succeeded. Omit the reports if their scope can no
// longer be established instead of turning the receipt into another write.
func mutationCertificateReports[T any](ctx context.Context, d Dependencies, reports map[string]T) map[string]T {
	if len(reports) == 0 {
		return reports
	}
	access, err := d.listAccess(ctx, len(reports), "agent")
	if err != nil {
		return nil
	}
	visible, _ := visibleCertificateReports(access, reports)
	return visible
}

func (a *listAccess) certificateVisible(cert service.ManagedCertificate) (bool, error) {
	if ok, err := a.visible("certificate", strconv.Itoa(cert.ID)); err != nil || !ok {
		return false, err
	}
	for _, id := range cert.TargetAgentIDs {
		if ok, err := a.visible("agent", id); err != nil || !ok {
			return false, err
		}
	}
	return true, nil
}

// A service may use a certificate managed outside the caller's scope.
// Resolve the complete certificate audience once, lazily, for the response.
type serviceCertificateAccess func(int) bool

func (d Dependencies) serviceCertificateAccess(ctx context.Context) serviceCertificateAccess {
	if !d.accessFilteringActive(ctx) {
		return nil
	}
	var visible map[int]bool
	return func(id int) bool {
		if visible == nil {
			visible = map[int]bool{}
			if d.CertificateService == nil {
				return false
			}
			certs, err := d.CertificateService.List(ctx, "")
			if err != nil {
				return false
			}
			access, err := d.listAccess(ctx, 2, "certificate", "agent")
			if err != nil {
				return false
			}
			for _, cert := range certs {
				ok, err := access.certificateVisible(cert)
				visible[cert.ID] = err == nil && ok
			}
		}
		return visible[id]
	}
}

func (visible serviceCertificateAccess) projectState(state storage.ServiceState) storage.ServiceState {
	if cert := state.Certificate; cert != nil && visible != nil && (cert.CertificateID <= 0 || !visible(cert.CertificateID)) {
		state.Certificate = nil
	}
	if original := state.Cutover; original != nil {
		cutover := *original
		cutover.LastError = service.PublicCutoverMessage(original.LastError)
		if previous := original.Previous; previous != nil && (previous.Config.State.Certificate != nil || previous.Config.State.Cutover != nil) {
			// Historical configs may still contain a former entry's state.
			projected := *previous
			projected.Config.State = storage.ServiceState{}
			cutover.Previous = &projected
		}
		if cutover.LastError != original.LastError || cutover.Previous != original.Previous {
			state.Cutover = &cutover
		}
	}
	return state
}

// Keep the service-level outcome and issue indexes while withholding
// certificate details. Views and their checks can belong to a shared snapshot.
func (visible serviceCertificateAccess) project(view service.ServiceView) service.ServiceView {
	// A previous cutover error can outlive the policy that produced it.
	// Never infer its audience from the currently installed certificate.
	view.State = visible.projectState(view.State)
	view.StatusReason = service.PublicCutoverMessage(view.StatusReason)
	if cutover := view.Cutover; cutover != nil {
		if message := service.PublicCutoverMessage(cutover.LastError); message != cutover.LastError {
			projected := *cutover
			projected.LastError = message
			view.Cutover = &projected
		}
	}
	current := 0
	hiddenCertificate := false
	if cert := view.Certificate; visible != nil && cert != nil {
		current = cert.CertificateID
		if (current > 0 && !visible(current)) || (current <= 0 && cert.LastError != "") {
			hiddenCertificate = true
			view.Certificate = &storage.ServiceCertificateState{State: cert.State}
			if strings.HasPrefix(view.StatusReason, "certificate failed:") {
				view.StatusReason = "certificate failed"
			} else if strings.HasPrefix(view.StatusReason, "certificate for "+cert.Domain+" is ") {
				view.StatusReason = "certificate is " + cert.State
			}
		}
	}
	if visible != nil && current <= 0 && strings.HasPrefix(view.StatusReason, "certificate failed:") {
		view.StatusReason = "certificate failed"
	}
	copied := false
	for i, check := range view.Checks {
		switch check.Kind {
		case service.ServiceCheckCutover:
			check.Message = service.PublicCutoverMessage(check.Message)
			if check.Message == view.Checks[i].Message {
				continue
			}
		case service.ServiceCheckCertificate, service.ServiceCheckCertificateIssuance:
			id := check.CertificateID
			if id == 0 {
				id = current // older receipts did not identify the certificate on a check
			}
			if visible == nil || (id > 0 && visible(id)) || (id <= 0 && check.Status != service.ServiceCheckFailed) {
				continue
			}
			hiddenCertificate = true
			check = service.ServiceCheck{Kind: check.Kind, AgentID: check.AgentID, Status: check.Status, Stale: check.Stale}
		default:
			continue
		}
		if !copied {
			view.Checks = slices.Clone(view.Checks)
			copied = true
		}
		view.Checks[i] = check
	}
	if hiddenCertificate {
		view.Remediations = service.BuildServiceRemediations(view)
	}
	return view
}

func (visible serviceCertificateAccess) plan(plan *service.ServicePlan) *service.ServicePlan {
	if plan == nil {
		return plan
	}
	projected := *plan
	projected.Service.State = visible.projectState(plan.Service.State)
	if cert := plan.Certificate; visible != nil && cert != nil && cert.CertificateID > 0 && !visible(cert.CertificateID) {
		projected.Certificate = nil
	}
	return &projected
}

// serviceReferenceVisible reports whether the caller may see the referenced
// service; services are authorized through their runtime entry, as in
// serviceVisible.
func (d Dependencies) serviceReferenceVisible(ctx context.Context, ref service.ServiceReference) (bool, error) {
	return d.visibleResource(ctx, serviceReferenceKind(ref), resourceKey(ref.EntryAgentID, ref.ID))
}

// serviceViewAccess checks service views one by one in memory (service
// lists, whose size is only known while filtering).
func (d Dependencies) serviceViewAccess(ctx context.Context) (func(service.ServiceView) (bool, error), error) {
	access, err := d.listAccess(ctx, 2, serviceAccessKinds...)
	if err != nil {
		return nil, err
	}
	return func(view service.ServiceView) (bool, error) {
		return access.serviceReferenceVisible(service.ServiceReference{ID: view.ID, Kind: view.Kind, EntryAgentID: view.EntryAgentID})
	}, nil
}

// filterServiceReferences keeps the references the caller may see.
func (d Dependencies) filterServiceReferences(ctx context.Context, refs []service.ServiceReference) ([]service.ServiceReference, error) {
	if !d.accessFilteringActive(ctx) {
		return refs, nil
	}
	access, err := d.listAccess(ctx, len(refs), serviceAccessKinds...)
	if err != nil {
		return nil, err
	}
	return access.serviceReferences(refs)
}

// visibleServiceIDSet returns the IDs of the services the caller may see,
// including secondary runtime entry IDs (such as the UDP rule ID of a tcp_udp
// service). restricted is false when no filtering applies (unrestricted caller
// or no service center); the set is then nil.
func (d Dependencies) visibleServiceIDSet(ctx context.Context) (map[int]struct{}, bool, error) {
	if !d.accessFilteringActive(ctx) || d.ServiceService == nil {
		return nil, false, nil
	}
	services, err := d.dashboardServices(ctx)
	if err != nil {
		return nil, false, err
	}
	visible := make(map[int]struct{}, len(services))
	for _, view := range services {
		for _, id := range storage.ServiceRuntimeEntryIDs(view.Service) {
			visible[id] = struct{}{}
		}
	}
	return visible, true, nil
}

// withVisibleTrafficServices restricts per-service traffic breakdowns to the
// services the caller may see.
func (d Dependencies) withVisibleTrafficServices(ctx context.Context) (context.Context, error) {
	visible, restricted, err := d.visibleServiceIDSet(ctx)
	if err != nil || !restricted {
		return ctx, err
	}
	ids := make([]int, 0, len(visible))
	for id := range visible {
		ids = append(ids, id)
	}
	return service.WithVisibleTrafficServices(ctx, ids), nil
}

func serviceAlert(event string) bool {
	switch event {
	case service.AlertEventBackendUnhealthy, service.AlertEventBackendRecovered, service.AlertEventMCPServiceChanged:
		return true
	}
	return false
}

// Titles and summaries can identify the target even when all service
// references are hidden. Check the target first, then prune the references.
type alertAccess struct {
	*listAccess
	deps         Dependencies
	certificates CertificateService
	visibleCerts map[string]bool
	visibleRules map[string]bool
	agents       AgentService
	issuerIDs    map[string]struct{}
}

// A single alert can involve multiple assigned nodes and services.
func (d Dependencies) alertAccess(ctx context.Context) (*alertAccess, error) {
	access, err := d.listAccess(ctx, 2, "agent", "certificate", "http_rule", "l4_rule")
	if err != nil {
		return nil, err
	}
	return &alertAccess{listAccess: access, deps: d, certificates: d.CertificateService, agents: d.AgentService}, nil
}

func (a *alertAccess) targetVisible(event, target string) (bool, error) {
	if !a.restricted || a.actor.Has(authz.PermissionAll) {
		return true, nil
	}
	target = strings.TrimSpace(target)
	switch {
	case strings.HasPrefix(event, "node."), strings.HasPrefix(event, "traffic."):
		if target == "" {
			return false, nil
		}
		return a.visible("agent", target)
	case strings.HasPrefix(event, "cert."):
		if target == "" || a.certificates == nil {
			return false, nil
		}
		// Match the certificate list, including every assigned node. Load
		// the inventory only once and only if a certificate alert exists.
		if a.visibleCerts == nil {
			certs, err := a.certificates.List(a.ctx, "")
			if err != nil {
				return false, err
			}
			a.visibleCerts = make(map[string]bool, len(certs))
			for _, cert := range certs {
				ok, err := a.certificateVisible(cert)
				if err != nil {
					return false, err
				}
				a.visibleCerts[strconv.Itoa(cert.ID)] = ok
			}
		}
		return a.visibleCerts[target], nil
	case event == service.AlertEventPKIAlert, event == service.AlertEventMCPClientRevoked, event == service.AlertEventMCPClientRotated:
		return a.actor.Has(authz.PermissionSystemAdmin), nil
	}
	return true, nil
}

func (a *alertAccess) ruleVisible(ruleID string) (bool, error) {
	if !a.restricted || a.actor.Has(authz.PermissionAll) {
		return true, nil
	}
	ruleID = strings.TrimSpace(ruleID)
	if ruleID == "" {
		return true, nil
	}
	if a.visibleRules != nil {
		if ok, cached := a.visibleRules[ruleID]; cached {
			return ok, nil
		}
	}
	if a.deps.AlertService == nil {
		return a.actor.Has(authz.PermissionSystemAdmin), nil
	}
	rule, err := a.deps.AlertService.GetRule(a.ctx, ruleID)
	if errors.Is(err, service.ErrAlertRuleNotFound) {
		allowed := a.actor.Has(authz.PermissionSystemAdmin)
		if a.visibleRules == nil {
			a.visibleRules = map[string]bool{}
		}
		a.visibleRules[ruleID] = allowed
		return allowed, nil
	}
	if err != nil {
		return false, err
	}
	allowed, err := a.deps.alertRuleScopeAllowed(a.ctx, rule.Scope, rule.TriggerType)
	if err != nil {
		return false, err
	}
	if a.visibleRules == nil {
		a.visibleRules = map[string]bool{}
	}
	a.visibleRules[ruleID] = allowed
	return allowed, nil
}

// A reassignment does not change who issued an earlier certificate. Check
// existence too: a deleted agent without a binding would inherit the default group.
func (a *alertAccess) issuerVisible(delivery *service.AlertDelivery) (bool, error) {
	id, verified := delivery.CertificateIssuer()
	if !verified || id == "" {
		return verified, nil
	}
	if a.agents == nil {
		return false, nil
	}
	if ok, err := a.visible("agent", id); err != nil || !ok {
		return false, err
	}
	if a.issuerIDs == nil {
		agents, err := a.agents.List(a.ctx)
		if err != nil {
			return false, err
		}
		a.issuerIDs = make(map[string]struct{}, len(agents))
		for _, agent := range agents {
			a.issuerIDs[agent.ID] = struct{}{}
		}
	}
	_, found := a.issuerIDs[id]
	return found, nil
}

func (a *alertAccess) filter(delivery *service.AlertDelivery) (bool, error) {
	if !a.restricted {
		return true, nil
	}
	if ok, err := a.targetVisible(delivery.EventType, delivery.TargetID); err != nil || !ok {
		return false, err
	}
	if delivery.EventType == service.AlertEventTest && strings.TrimSpace(delivery.RuleID) != "" {
		if ok, err := a.ruleVisible(delivery.RuleID); err != nil || !ok {
			return false, err
		}
	}
	if !a.actor.Has(authz.PermissionAll) {
		if ok, err := a.issuerVisible(delivery); err != nil || !ok {
			return false, err
		}
		// Access to the current service does not grant access to a former
		// entry. Keep the event but omit an inaccessible log destination.
		if delivery.AgentID != "" {
			visible, err := a.visible("agent", delivery.AgentID)
			if err != nil {
				return false, err
			}
			if !visible {
				delivery.AgentID = ""
			}
		}
	}
	if len(delivery.AffectedServices) > 0 {
		refs, err := a.serviceReferences(delivery.AffectedServices)
		if err != nil {
			return false, err
		}
		if len(refs) == 0 {
			refs = nil
		}
		delivery.AffectedServices = refs
	}
	return !serviceAlert(delivery.EventType) || len(delivery.AffectedServices) > 0, nil
}

func (d Dependencies) filterAlertDelivery(ctx context.Context, item *service.AlertDelivery) error {
	access, err := d.alertAccess(ctx)
	if err != nil {
		return err
	}
	ok, err := access.filter(item)
	if err != nil {
		return err
	}
	if !ok {
		return authz.ErrForbidden
	}
	return nil
}

// A channel remains visible when its latest delivery is outside the grant.
func (d Dependencies) filterChannelDeliveries(ctx context.Context, channels []service.AlertChannel) error {
	if !d.accessFilteringActive(ctx) {
		return nil
	}
	access, err := d.alertAccess(ctx)
	if err != nil || access.actor.Has(authz.PermissionAll) {
		return err
	}
	for i := range channels {
		last := channels[i].LastDelivery
		if last == nil {
			continue
		}
		ok, err := access.targetVisible(last.EventType, last.TargetID)
		if err != nil {
			return err
		}
		if ok && (serviceAlert(last.EventType) || last.EventType == service.AlertEventCertRenewalFailed || last.EventType == service.AlertEventTest || last.EventType == service.AlertEventPKIAlert) {
			// The channel summary lacks service references, rule_id, and the original issuer.
			item, err := d.AlertService.GetDelivery(ctx, last.ID)
			if errors.Is(err, service.ErrAlertDeliveryNotFound) {
				channels[i].LastDelivery = nil
				continue
			}
			if err != nil {
				return err
			}
			ok, err = access.filter(&item)
			if err != nil {
				return err
			}
		}
		if !ok {
			channels[i].LastDelivery = nil
		}
	}
	return nil
}

func alertRuleTriggerRequiresSystemAdmin(triggerType string) bool {
	switch strings.TrimSpace(triggerType) {
	case service.AlertEventPKIAlert, service.AlertEventMCPClientRevoked, service.AlertEventMCPClientRotated:
		return true
	default:
		return false
	}
}

func (d Dependencies) alertRuleScopeAllowed(ctx context.Context, scope service.AlertRuleScope, triggerType string) (bool, error) {
	var access alertRuleScopeAccess
	return access.allowed(ctx, d, scope, triggerType)
}

// Node bindings and visible service IDs are shared by every rule in one
// response. Rules may overlap, so loading each inventory per rule is costly.
type alertRuleScopeAccess struct {
	batch    bool
	agents   *listAccess
	services map[int]bool
}

func (a *alertRuleScopeAccess) allowed(ctx context.Context, d Dependencies, scope service.AlertRuleScope, triggerType string) (bool, error) {
	if !d.accessFilteringActive(ctx) {
		return true, nil
	}
	actor, _ := ctx.Value(actorContextKey{}).(authz.Actor)
	if actor.Has(authz.PermissionAll) {
		return true, nil
	}
	if alertRuleTriggerRequiresSystemAdmin(triggerType) && !actor.Has(authz.PermissionSystemAdmin) {
		return false, nil
	}
	mode := strings.ToLower(strings.TrimSpace(scope.Mode))
	if mode == "" {
		mode = service.AlertRuleScopeAll
	}
	switch mode {
	case service.AlertRuleScopeAll, service.AlertRuleScopeTags:
		return actor.Has(authz.PermissionSystemAdmin), nil
	case service.AlertRuleScopeNodes:
		if len(scope.NodeIDs) == 0 {
			return false, nil
		}
		if a.agents == nil {
			checks := len(scope.NodeIDs)
			if a.batch {
				checks = max(checks, 2)
			}
			access, err := d.listAccess(ctx, checks, "agent")
			if err != nil {
				return false, err
			}
			a.agents = access
		}
		for _, nodeID := range scope.NodeIDs {
			ok, err := a.agents.visible("agent", strings.TrimSpace(nodeID))
			if err != nil || !ok {
				return false, err
			}
		}
		return true, nil
	case service.AlertRuleScopeServices:
		if len(scope.ServiceIDs) == 0 {
			return false, nil
		}
		if d.ServiceService == nil {
			return actor.Has(authz.PermissionSystemAdmin), nil
		}
		if a.services == nil {
			services, err := d.dashboardServices(ctx)
			if err != nil {
				return false, err
			}
			a.services = make(map[int]bool, len(services))
			for _, view := range services {
				a.services[view.ID] = true
			}
		}
		for _, svcID := range scope.ServiceIDs {
			if !a.services[svcID] {
				return false, nil
			}
		}
		return true, nil
	default:
		return false, nil
	}
}

func (d Dependencies) filterAlertRules(ctx context.Context, rules []service.AlertRule) ([]service.AlertRule, error) {
	if !d.accessFilteringActive(ctx) {
		return rules, nil
	}
	visible := make([]service.AlertRule, 0, len(rules))
	access := alertRuleScopeAccess{batch: len(rules) > 1}
	for _, rule := range rules {
		ok, err := access.allowed(ctx, d, rule.Scope, rule.TriggerType)
		if err != nil {
			return nil, err
		}
		if ok {
			visible = append(visible, rule)
		}
	}
	return visible, nil
}

func (d Dependencies) authorizeAlertRule(ctx context.Context, scope service.AlertRuleScope, triggerType string) error {
	ok, err := d.alertRuleScopeAllowed(ctx, scope, triggerType)
	if err != nil {
		return err
	}
	if !ok {
		return authz.ErrForbidden
	}
	return nil
}

// restrictServiceReferenceError names only the services the caller may see
// in a resource-in-use error; the others are counted. Other errors pass
// through unchanged.
func (d Dependencies) restrictServiceReferenceError(ctx context.Context, err error) error {
	var referenceErr *service.ServiceReferenceError
	if err == nil || !d.accessFilteringActive(ctx) || !errors.As(err, &referenceErr) {
		return err
	}
	access, accessErr := d.listAccess(ctx, len(referenceErr.Services), serviceAccessKinds...)
	if accessErr != nil {
		return accessErr
	}
	restricted, restrictErr := referenceErr.Restrict(access.serviceReferenceVisible)
	if restrictErr != nil {
		return restrictErr
	}
	return restricted
}

// listPageRequest describes one paged list served by authorizedListPage.
type listPageRequest[T any] struct {
	query service.ListQuery
	// tagFacet asks for the tag counts over every filter except tags.
	tagFacet bool
	// listAll returns every item matching the query filters, sorted,
	// without paging (ListFiltered).
	listAll func(service.ListQuery) ([]T, error)
	// filter, when set, keeps the items the caller may see.
	filter func([]T) ([]T, error)
	tags   func(T) []string
}

// authorizedListPage serves one page in a single list pass: one filtered
// load, one visibility pass over it, then the tag facet, the tag filter and
// the page. With a tag facet the load ignores the tag filter, which is
// applied in memory after the facet is counted.
func authorizedListPage[T any](request listPageRequest[T]) ([]T, service.PageMeta, map[string]map[string]int, error) {
	requested := service.NormalizeListQuery(request.query)
	load := requested
	if request.tagFacet {
		load.Tags = nil
	}
	all, err := request.listAll(load)
	if err != nil {
		return nil, service.PageMeta{}, nil, err
	}
	if request.filter != nil {
		if all, err = request.filter(all); err != nil {
			return nil, service.PageMeta{}, nil, err
		}
	}
	var facets map[string]map[string]int
	if request.tagFacet {
		facets = map[string]map[string]int{service.ServiceFacetTags: service.TagFacet(all, request.tags)}
		all = service.FilterByAnyTag(all, requested.Tags, request.tags)
	}
	page, meta := service.ApplyPage(all, requested)
	return page, meta, facets, nil
}

// wantsTagFacet reports whether facets= (a comma list) asks for tags.
func wantsTagFacet(raw string) bool {
	for _, facet := range parseCSVQuery(raw) {
		if strings.EqualFold(facet, service.ServiceFacetTags) {
			return true
		}
	}
	return false
}

func (d Dependencies) filterEgressProfiles(ctx context.Context, items []service.EgressProfile) ([]service.EgressProfile, error) {
	access, err := d.listAccess(ctx, len(items), "egress_profile")
	if err != nil {
		return nil, err
	}
	return filterVisible(access, items, func(item service.EgressProfile) (string, string) {
		return "egress_profile", strconv.Itoa(item.ID)
	})
}
