package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/revision"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service/servicespec"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

// serviceRuleStore is the persistence of the rule-shaped service writer.
type serviceRuleStore interface {
	ruleStore
	ListServices(context.Context) ([]storage.Service, error)
	GetService(context.Context, int) (storage.Service, bool, error)
	SaveServices(context.Context, []storage.Service) error
	DeleteService(context.Context, int) error
}

var _ serviceRuleStore = (*storage.GormStore)(nil)

// serviceRuleWriter keeps the rule-shaped HTTP/L4 entry API that plugins use
// (plugin publish and the plugin host http.rule / l4.rule capabilities) on
// top of the services table. Every entry it creates is a service with a
// direct (or user-authored custom relay) path; the rule-era admission gates
// (agent, relay chain, egress profile, plugin provider, policy, quota,
// conflicts, https certificates) apply unchanged. Writes run in one revision
// mutation, or directly when the caller already holds one.
type serviceRuleWriter struct {
	cfg                    config.Config
	store                  serviceRuleStore
	executor               *revision.Executor
	revisionMutation       bool
	revisionNumbers        map[string]int64
	postCommitActions      *[]func()
	pluginPublishAdmission bool
	dnsTokenProviderReady  func() bool
	dnsCredential          func(context.Context, string) (DNSCredential, error)
	now                    func() time.Time
}

func newServiceRuleWriter(cfg config.Config, store serviceRuleStore) *serviceRuleWriter {
	return &serviceRuleWriter{cfg: cfg, store: store, executor: newConfigMutationExecutor(cfg, store), now: time.Now}
}

// NewServiceHTTPRuleAPI returns the rule-shaped HTTP entry API (plugin host
// http.rule capability) backed by services.
func NewServiceHTTPRuleAPI(cfg config.Config, store *storage.GormStore) *ServiceHTTPRuleAPI {
	return &ServiceHTTPRuleAPI{writer: newServiceRuleWriter(cfg, store)}
}

// NewServiceL4RuleAPI returns the rule-shaped L4 entry API (plugin host
// l4.rule capability) backed by services.
func NewServiceL4RuleAPI(cfg config.Config, store *storage.GormStore) *ServiceL4RuleAPI {
	return &ServiceL4RuleAPI{writer: newServiceRuleWriter(cfg, store)}
}

// SetDNSTokenProviderReady and SetDNSCredentialResolver mirror the managed
// certificate issuer selection of https entries.
func (a *ServiceHTTPRuleAPI) SetDNSTokenProviderReady(ready func() bool) {
	a.writer.dnsTokenProviderReady = ready
}

func (a *ServiceHTTPRuleAPI) SetDNSCredentialResolver(resolve func(context.Context, string) (DNSCredential, error)) {
	a.writer.dnsCredential = resolve
}

type ServiceHTTPRuleAPI struct{ writer *serviceRuleWriter }

type ServiceL4RuleAPI struct{ writer *serviceRuleWriter }

func (a *ServiceHTTPRuleAPI) List(ctx context.Context, agentID string) ([]HTTPRule, error) {
	return a.writer.listHTTP(ctx, agentID)
}

func (a *ServiceHTTPRuleAPI) Get(ctx context.Context, agentID string, id int) (HTTPRule, error) {
	return a.writer.getHTTP(ctx, agentID, id)
}

func (a *ServiceHTTPRuleAPI) Create(ctx context.Context, agentID string, input HTTPRuleInput) (HTTPRule, error) {
	return a.writer.createHTTP(ctx, agentID, input)
}

func (a *ServiceHTTPRuleAPI) Update(ctx context.Context, agentID string, id int, input HTTPRuleInput) (HTTPRule, error) {
	return a.writer.updateHTTP(ctx, agentID, id, input)
}

func (a *ServiceHTTPRuleAPI) Delete(ctx context.Context, agentID string, id int) (HTTPRule, error) {
	return a.writer.deleteHTTP(ctx, agentID, id)
}

func (a *ServiceL4RuleAPI) List(ctx context.Context, agentID string) ([]L4Rule, error) {
	return a.writer.listL4(ctx, agentID)
}

func (a *ServiceL4RuleAPI) Get(ctx context.Context, agentID string, id int) (L4Rule, error) {
	return a.writer.getL4(ctx, agentID, id)
}

func (a *ServiceL4RuleAPI) Create(ctx context.Context, agentID string, input L4RuleInput) (L4Rule, error) {
	return a.writer.createL4(ctx, agentID, input)
}

func (a *ServiceL4RuleAPI) Update(ctx context.Context, agentID string, id int, input L4RuleInput) (L4Rule, error) {
	return a.writer.updateL4(ctx, agentID, id, input)
}

func (a *ServiceL4RuleAPI) Delete(ctx context.Context, agentID string, id int) (L4Rule, error) {
	return a.writer.deleteL4(ctx, agentID, id)
}

func (w *serviceRuleWriter) helper() *ruleService {
	return &ruleService{
		cfg: w.cfg, store: w.store, revisionMutation: w.revisionMutation, revisionNumbers: w.revisionNumbers,
		postCommitActions: w.postCommitActions, pluginPublishAdmission: w.pluginPublishAdmission,
		dnsTokenProviderReady: w.dnsTokenProviderReady, dnsCredential: w.dnsCredential,
	}
}

func (w *serviceRuleWriter) timestamp() string {
	now := time.Now
	if w.now != nil {
		now = w.now
	}
	return now().UTC().Format(time.RFC3339)
}

// runtimeRows compiles every service.
func (w *serviceRuleWriter) runtimeRows(ctx context.Context) ([]storage.Service, storage.ServiceRuntimeRows, error) {
	services, err := w.store.ListServices(ctx)
	if err != nil {
		return nil, storage.ServiceRuntimeRows{}, err
	}
	rows, err := storage.CompileServicesRows(services)
	if err != nil {
		return nil, storage.ServiceRuntimeRows{}, err
	}
	return services, rows, nil
}

// owner returns the service whose own entry is (agentID, id) and of kind.
func (w *serviceRuleWriter) owner(ctx context.Context, agentID string, id int, kind string) (storage.Service, error) {
	service, found, err := w.store.GetService(ctx, id)
	if err != nil {
		return storage.Service{}, err
	}
	if !found || service.Kind != kind || service.EntryAgentID != agentID || serviceIsDeleting(service) {
		return storage.Service{}, ErrRuleNotFound
	}
	return service, nil
}

func (w *serviceRuleWriter) listHTTP(ctx context.Context, agentID string) ([]HTTPRule, error) {
	resolvedID, err := w.helper().ensureAgentExists(ctx, agentID)
	if err != nil {
		return nil, err
	}
	_, rows, err := w.runtimeRows(ctx)
	if err != nil {
		return nil, err
	}
	rules := []HTTPRule{}
	for _, row := range rows.ForAgent(resolvedID).HTTPRules {
		rules = append(rules, redactHTTPRule(httpRuleFromRow(row)))
	}
	return rules, nil
}

func (w *serviceRuleWriter) getHTTP(ctx context.Context, agentID string, id int) (HTTPRule, error) {
	resolvedID, err := w.helper().ensureAgentExists(ctx, agentID)
	if err != nil {
		return HTTPRule{}, err
	}
	_, rows, err := w.runtimeRows(ctx)
	if err != nil {
		return HTTPRule{}, err
	}
	for _, row := range rows.ForAgent(resolvedID).HTTPRules {
		if row.ID == id {
			return redactHTTPRule(httpRuleFromRow(row)), nil
		}
	}
	return HTTPRule{}, ErrRuleNotFound
}

func (w *serviceRuleWriter) listL4(ctx context.Context, agentID string) ([]L4Rule, error) {
	resolvedID, err := w.helper().ensureAgentExists(ctx, agentID)
	if err != nil {
		return nil, err
	}
	_, rows, err := w.runtimeRows(ctx)
	if err != nil {
		return nil, err
	}
	rules := []L4Rule{}
	for _, row := range rows.ForAgent(resolvedID).L4Rules {
		rules = append(rules, l4RuleFromRow(row))
	}
	return rules, nil
}

func (w *serviceRuleWriter) getL4(ctx context.Context, agentID string, id int) (L4Rule, error) {
	resolvedID, err := w.helper().ensureAgentExists(ctx, agentID)
	if err != nil {
		return L4Rule{}, err
	}
	_, rows, err := w.runtimeRows(ctx)
	if err != nil {
		return L4Rule{}, err
	}
	for _, row := range rows.ForAgent(resolvedID).L4Rules {
		if row.ID == id {
			return l4RuleFromRow(row), nil
		}
	}
	return L4Rule{}, ErrRuleNotFound
}

// mutate runs fn in one revision mutation targeting agentID and its relay /
// egress dependencies, or directly when the writer already runs inside a
// mutation (or the store opted into the narrow unit-test fallback).
func (w *serviceRuleWriter) mutate(ctx context.Context, kind string, agentID string, request any, deleting bool, fn func(context.Context, *serviceRuleWriter) error) error {
	if w.revisionMutation || w.executor == nil {
		if err := requireConfigMutationStore(w.store, w.executor, w.revisionMutation); err != nil {
			return err
		}
		return fn(ctx, w)
	}
	targets, err := expandConfigDependencyAgentIDs(ctx, w.cfg, w.store, []string{agentID})
	if err != nil {
		return err
	}
	if len(targets) == 0 {
		targets = []string{agentID}
	}
	action := revision.DependencyActionApply
	if deleting {
		action = revision.DependencyActionDelete
	}
	postCommit := []func(){}
	_, err = w.executor.Execute(ctx, revision.MutationRequest{
		Kind:             kind,
		DependencyAction: action,
		Request:          request,
		Targets:          configMutationTargets(w.cfg, targets, nil),
		ResourceState: func(ctx context.Context, tx *storage.GormStore, _ revision.Target) (any, error) {
			return serviceRuntimeResourceState(ctx, tx)
		},
		Mutate: func(ctx context.Context, tx *storage.GormStore, revisions map[string]int64) error {
			txWriter := *w
			txWriter.store = tx
			txWriter.executor = nil
			txWriter.revisionMutation = true
			txWriter.revisionNumbers = revisions
			txWriter.postCommitActions = &postCommit
			return fn(ctx, &txWriter)
		},
	})
	if err != nil {
		return err
	}
	runConfigPostCommitActions(postCommit)
	return nil
}

func (w *serviceRuleWriter) afterCommit(action func()) {
	if w.postCommitActions != nil {
		*w.postCommitActions = append(*w.postCommitActions, action)
		return
	}
	action()
}

// serviceFromRuleRows converts one normalized rule-era entry into a service
// with the migration converter, so the compiled entry equals the rule.
func serviceFromRuleRows(httpRows []storage.HTTPRuleRow, l4Rows []storage.L4RuleRow, listeners []storage.RelayListenerRow) (storage.Service, error) {
	conversion := storage.ConvertLegacyServices(storage.LegacyServiceInput{HTTPRules: httpRows, L4Rules: l4Rows, RelayListeners: listeners})
	if len(conversion.Services) != 1 {
		return storage.Service{}, fmt.Errorf("%w: entry cannot be represented as a service", ErrInvalidArgument)
	}
	service := conversion.Services[0]
	service.State.Legacy = nil
	return service, nil
}

// persist checks conflicts, moves quota and writes after (replacing before).
func (w *serviceRuleWriter) persist(ctx context.Context, before *storage.Service, after storage.Service) (storage.Service, error) {
	services, err := w.store.ListServices(ctx)
	if err != nil {
		return storage.Service{}, err
	}
	listeners, err := w.store.ListRelayListeners(ctx, "")
	if err != nil {
		return storage.Service{}, err
	}
	others := make([]storage.Service, 0, len(services))
	for _, service := range services {
		if service.ID != after.ID {
			others = append(others, service)
		}
	}
	if err := servicespec.CheckConflicts(after, others, listeners); err != nil {
		return storage.Service{}, serviceRuleValidationError(err)
	}
	if err := applyServiceQuota(ctx, w.store, serviceQuotaDeltas(before, &after)); err != nil {
		return storage.Service{}, err
	}
	now := w.timestamp()
	after.UpdatedAt = now
	if after.CreatedAt == "" {
		after.CreatedAt = now
	}
	if err := w.store.SaveServices(ctx, []storage.Service{after}); err != nil {
		return storage.Service{}, err
	}
	if tx, ok := w.store.(*storage.GormStore); ok {
		committer := &revisionServiceCommitter{cfg: w.cfg, dnsTokenProviderReady: w.dnsTokenProviderReady, dnsCredential: w.dnsCredential}
		actions, err := committer.prepareCertificates(ctx, tx, []storage.Service{after})
		if err != nil {
			return storage.Service{}, err
		}
		for _, action := range actions {
			w.afterCommit(action)
		}
	}
	return after, nil
}

// serviceRuleValidationError reports service field errors as rule-era
// invalid-argument errors.
func serviceRuleValidationError(err error) error {
	if err == nil {
		return nil
	}
	if fields := servicespec.FieldErrors(err); len(fields) > 0 {
		messages := make([]string, 0, len(fields))
		for _, field := range fields {
			messages = append(messages, strings.TrimSpace(field.Field+": "+field.Message))
		}
		return fmt.Errorf("%w: %s", ErrInvalidArgument, strings.Join(messages, "; "))
	}
	return err
}

func (w *serviceRuleWriter) allocateID(ctx context.Context, preferred int) (int, error) {
	allocator, err := newConfigIdentityAllocatorFromStore(ctx, w.cfg, w.store)
	if err != nil {
		return 0, err
	}
	return allocator.AllocateServiceID(preferred), nil
}

func (w *serviceRuleWriter) createHTTP(ctx context.Context, agentID string, input HTTPRuleInput) (HTTPRule, error) {
	resolvedID, err := w.helper().ensureAgentExists(ctx, agentID)
	if err != nil {
		return HTTPRule{}, err
	}
	if err := ensureRulePolicyCatalogFence(ctx, w.store, resolvedID); err != nil {
		return HTTPRule{}, err
	}
	var created HTTPRule
	err = w.mutate(ctx, "service.create", resolvedID, input, false, func(ctx context.Context, tx *serviceRuleWriter) error {
		if err := lockRulePolicyCatalogFence(ctx, tx.store, resolvedID, tx.revisionMutation); err != nil {
			return err
		}
		id, err := tx.allocateID(ctx, preferredInt(input.ID))
		if err != nil {
			return err
		}
		normalizedInput := input
		normalizedInput.ID = nil
		rule, err := tx.admitHTTPRule(ctx, resolvedID, normalizedInput, HTTPRule{AgentID: resolvedID}, id)
		if err != nil {
			return err
		}
		listeners, err := tx.store.ListRelayListeners(ctx, "")
		if err != nil {
			return err
		}
		service, err := serviceFromRuleRows([]storage.HTTPRuleRow{httpRuleToRow(rule)}, nil, listeners)
		if err != nil {
			return err
		}
		if _, err := tx.persist(ctx, nil, service); err != nil {
			return err
		}
		created = redactHTTPRule(rule)
		return nil
	})
	return created, err
}

// admitHTTPRule normalizes input onto fallback and runs the rule-era HTTP
// admission gates.
func (w *serviceRuleWriter) admitHTTPRule(ctx context.Context, agentID string, input HTTPRuleInput, fallback HTTPRule, id int) (HTTPRule, error) {
	helper := w.helper()
	rule, err := helper.normalizeHTTPRuleInput(ctx, input, fallback, id)
	if err != nil {
		return HTTPRule{}, err
	}
	rule.AgentID = agentID
	if err := helper.validateHTTPBackendProviders(ctx, agentID, rule.Backends); err != nil {
		return HTTPRule{}, err
	}
	rule.PolicyRef, err = applyDefaultOfficialWAFPolicyRef(ctx, w.store, agentID, rule.PolicyRef)
	if err != nil {
		return HTTPRule{}, err
	}
	if err := validateRulePolicyReference(ctx, w.store, agentID, rule.PolicyRef, policyExtensionHTTP); err != nil {
		return HTTPRule{}, err
	}
	rule.Revision = configMutationRevision(w.revisionNumbers, agentID, fallback.Revision+1)
	return rule, nil
}

func (w *serviceRuleWriter) updateHTTP(ctx context.Context, agentID string, id int, input HTTPRuleInput) (HTTPRule, error) {
	resolvedID, err := w.helper().ensureAgentExists(ctx, agentID)
	if err != nil {
		return HTTPRule{}, err
	}
	if err := ensureRulePolicyCatalogFence(ctx, w.store, resolvedID); err != nil {
		return HTTPRule{}, err
	}
	var updated HTTPRule
	err = w.mutate(ctx, "service.update", resolvedID, input, false, func(ctx context.Context, tx *serviceRuleWriter) error {
		if err := lockRulePolicyCatalogFence(ctx, tx.store, resolvedID, tx.revisionMutation); err != nil {
			return err
		}
		previous, err := tx.owner(ctx, resolvedID, id, storage.ServiceKindWeb)
		if err != nil {
			return err
		}
		if err := rejectRuleWriteDuringCutover(previous); err != nil {
			return err
		}
		compiled, err := storage.CompileServiceRows(serviceWithoutCutover(previous))
		if err != nil || len(compiled.HTTPRules) != 1 {
			return ErrRuleNotFound
		}
		current := httpRuleFromRow(compiled.HTTPRules[0])
		rule, err := tx.admitHTTPRule(ctx, resolvedID, input, current, id)
		if err != nil {
			return err
		}
		listeners, err := tx.store.ListRelayListeners(ctx, "")
		if err != nil {
			return err
		}
		next, err := serviceFromRuleRows([]storage.HTTPRuleRow{httpRuleToRow(rule)}, nil, listeners)
		if err != nil {
			return err
		}
		next = mergeRuleWrittenService(previous, next)
		if _, err := tx.persist(ctx, &previous, next); err != nil {
			return err
		}
		updated = redactHTTPRule(rule)
		return nil
	})
	return updated, err
}

func (w *serviceRuleWriter) deleteHTTP(ctx context.Context, agentID string, id int) (HTTPRule, error) {
	resolvedID, err := w.helper().ensureAgentExists(ctx, agentID)
	if err != nil {
		return HTTPRule{}, err
	}
	var deleted HTTPRule
	err = w.mutate(ctx, "service.delete", resolvedID, map[string]any{"id": id}, true, func(ctx context.Context, tx *serviceRuleWriter) error {
		previous, err := tx.owner(ctx, resolvedID, id, storage.ServiceKindWeb)
		if err != nil {
			return err
		}
		compiled, err := storage.CompileServiceRows(serviceWithoutCutover(previous))
		if err != nil || len(compiled.HTTPRules) != 1 {
			return ErrRuleNotFound
		}
		deleted = httpRuleFromRow(compiled.HTTPRules[0])
		if err := tx.remove(ctx, previous); err != nil {
			return err
		}
		if err := tx.helper().dropHTTPRulePluginBindings(ctx, resolvedID, deleted.ID, pluginProviderInstanceIDs(deleted)); err != nil {
			return err
		}
		deleted = redactHTTPRule(deleted)
		return nil
	})
	return deleted, err
}

// remove deletes a service written through the rule API and releases its
// quota; traffic of the entry is cleaned up like rule deletion did.
func (w *serviceRuleWriter) remove(ctx context.Context, previous storage.Service) error {
	if err := applyServiceQuota(ctx, w.store, serviceQuotaDeltas(&previous, nil)); err != nil {
		return err
	}
	if err := w.store.DeleteService(ctx, previous.ID); err != nil {
		return err
	}
	_ = deleteTrafficByScopeIfSupported(ctx, w.store, previous.EntryAgentID, "service", previous.ID)
	return nil
}

func (w *serviceRuleWriter) ensureAgentSupportsL4(ctx context.Context, agentID string) (string, error) {
	resolvedID := strings.TrimSpace(agentID)
	if resolvedID == "" {
		resolvedID = w.cfg.LocalAgentID
	}
	if w.cfg.EnableLocalAgent && resolvedID == w.cfg.LocalAgentID {
		return resolvedID, nil
	}
	rows, err := w.store.ListAgents(ctx)
	if err != nil {
		return "", err
	}
	for _, row := range rows {
		if row.ID != resolvedID {
			continue
		}
		for _, capability := range parseStringArray(row.CapabilitiesJSON) {
			if strings.EqualFold(capability, "l4") {
				return resolvedID, nil
			}
		}
		return "", ErrL4Unsupported
	}
	return "", ErrAgentNotFound
}

func (w *serviceRuleWriter) ensureAgentSupportsL4ACL(ctx context.Context, agentID string) error {
	resolvedID := strings.TrimSpace(agentID)
	if resolvedID == "" {
		resolvedID = w.cfg.LocalAgentID
	}
	if w.cfg.EnableLocalAgent && resolvedID == w.cfg.LocalAgentID {
		return nil
	}
	rows, err := w.store.ListAgents(ctx)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if row.ID != resolvedID {
			continue
		}
		for _, capability := range parseStringArray(row.CapabilitiesJSON) {
			if strings.EqualFold(capability, l4RuleACLV1Capability) {
				return nil
			}
		}
		return ErrL4ACLUnsupported
	}
	return ErrAgentNotFound
}

// admitL4Rule normalizes input onto fallback and runs the rule-era L4
// admission gates.
func (w *serviceRuleWriter) admitL4Rule(ctx context.Context, agentID string, input L4RuleInput, fallback L4Rule, id int) (L4Rule, error) {
	rule, err := normalizeL4RuleInput(input, fallback, id)
	if err != nil {
		return L4Rule{}, err
	}
	rule.AgentID = agentID
	if l4RuleUsesACLOrLimits(rule) {
		if err := w.ensureAgentSupportsL4ACL(ctx, agentID); err != nil {
			return L4Rule{}, err
		}
	}
	if err := validateRulePolicyReference(ctx, w.store, agentID, rule.PolicyRef, policyExtensionL4); err != nil {
		return L4Rule{}, err
	}
	if err := validateL4EgressProfileReferenceForStore(ctx, w.cfg, w.store, rule); err != nil {
		return L4Rule{}, err
	}
	helper := w.helper()
	if err := helper.validateRelayChain(ctx, agentID, rule.RelayChain); err != nil {
		return L4Rule{}, err
	}
	if err := helper.validateRelayChain(ctx, agentID, flattenRelayLayers(rule.RelayLayers)); err != nil {
		return L4Rule{}, err
	}
	rule.Revision = configMutationRevision(w.revisionNumbers, agentID, fallback.Revision+1)
	return rule, nil
}

func (w *serviceRuleWriter) createL4(ctx context.Context, agentID string, input L4RuleInput) (L4Rule, error) {
	resolvedID, err := w.ensureAgentSupportsL4(ctx, agentID)
	if err != nil {
		return L4Rule{}, err
	}
	if err := ensureRulePolicyCatalogFence(ctx, w.store, resolvedID); err != nil {
		return L4Rule{}, err
	}
	var created L4Rule
	err = w.mutate(ctx, "service.create", resolvedID, input, false, func(ctx context.Context, tx *serviceRuleWriter) error {
		if err := lockRulePolicyCatalogFence(ctx, tx.store, resolvedID, tx.revisionMutation); err != nil {
			return err
		}
		id, err := tx.allocateID(ctx, preferredInt(input.ID))
		if err != nil {
			return err
		}
		normalizedInput := input
		normalizedInput.ID = nil
		rule, err := tx.admitL4Rule(ctx, resolvedID, normalizedInput, L4Rule{}, id)
		if err != nil {
			return err
		}
		listeners, err := tx.store.ListRelayListeners(ctx, "")
		if err != nil {
			return err
		}
		service, err := serviceFromRuleRows(nil, []storage.L4RuleRow{l4RuleToRow(rule)}, listeners)
		if err != nil {
			return err
		}
		if _, err := tx.persist(ctx, nil, service); err != nil {
			return err
		}
		created = rule
		return nil
	})
	return created, err
}

func (w *serviceRuleWriter) updateL4(ctx context.Context, agentID string, id int, input L4RuleInput) (L4Rule, error) {
	resolvedID, err := w.ensureAgentSupportsL4(ctx, agentID)
	if err != nil {
		return L4Rule{}, err
	}
	if err := ensureRulePolicyCatalogFence(ctx, w.store, resolvedID); err != nil {
		return L4Rule{}, err
	}
	var updated L4Rule
	err = w.mutate(ctx, "service.update", resolvedID, input, false, func(ctx context.Context, tx *serviceRuleWriter) error {
		if err := lockRulePolicyCatalogFence(ctx, tx.store, resolvedID, tx.revisionMutation); err != nil {
			return err
		}
		previous, err := tx.owner(ctx, resolvedID, id, storage.ServiceKindPort)
		if err != nil {
			return err
		}
		if err := rejectRuleWriteDuringCutover(previous); err != nil {
			return err
		}
		compiled, err := storage.CompileServiceRows(serviceWithoutCutover(previous))
		if err != nil || len(compiled.L4Rules) != 1 {
			return ErrRuleNotFound
		}
		rule, err := tx.admitL4Rule(ctx, resolvedID, input, l4RuleFromRow(compiled.L4Rules[0]), id)
		if err != nil {
			return err
		}
		listeners, err := tx.store.ListRelayListeners(ctx, "")
		if err != nil {
			return err
		}
		next, err := serviceFromRuleRows(nil, []storage.L4RuleRow{l4RuleToRow(rule)}, listeners)
		if err != nil {
			return err
		}
		next = mergeRuleWrittenService(previous, next)
		if _, err := tx.persist(ctx, &previous, next); err != nil {
			return err
		}
		updated = rule
		return nil
	})
	return updated, err
}

func (w *serviceRuleWriter) deleteL4(ctx context.Context, agentID string, id int) (L4Rule, error) {
	resolvedID, err := w.ensureAgentSupportsL4(ctx, agentID)
	if err != nil {
		return L4Rule{}, err
	}
	var deleted L4Rule
	err = w.mutate(ctx, "service.delete", resolvedID, map[string]any{"id": id}, true, func(ctx context.Context, tx *serviceRuleWriter) error {
		previous, err := tx.owner(ctx, resolvedID, id, storage.ServiceKindPort)
		if err != nil {
			return err
		}
		compiled, err := storage.CompileServiceRows(serviceWithoutCutover(previous))
		if err != nil || len(compiled.L4Rules) != 1 {
			return ErrRuleNotFound
		}
		deleted = l4RuleFromRow(compiled.L4Rules[0])
		return tx.remove(ctx, previous)
	})
	return deleted, err
}

// rejectRuleWriteDuringCutover refuses a rule-API update of a service whose
// entry cutover is in progress: the rule shape only describes the target
// entry, and writing it would silently drop the previous entry (and the
// cutover) the service center still tracks.
func rejectRuleWriteDuringCutover(service storage.Service) error {
	if service.State.Cutover != nil {
		return newConflictError("service %d has an entry cutover in progress; complete or cancel it before updating", service.ID)
	}
	return nil
}

// serviceWithoutCutover is the service's own (target) entry only.
func serviceWithoutCutover(service storage.Service) storage.Service {
	service.State.Cutover = nil
	service.State.Deletion = nil
	return service
}

// mergeRuleWrittenService keeps the service identity and control-plane state
// of previous on a rule-API update: name, creation time, entry token, the
// orchestrated path when the resolved relay layers are unchanged, and state.
func mergeRuleWrittenService(previous, next storage.Service) storage.Service {
	next.ID = previous.ID
	next.CreatedAt = previous.CreatedAt
	next.EntryToken = previous.EntryToken
	next.ServiceAgentID = previous.ServiceAgentID
	if strings.TrimSpace(previous.Name) != "" && previous.Kind == storage.ServiceKindWeb {
		next.Name = previous.Name
	}
	if sameIntLayers(previous.Routing.RelayLayers, next.Routing.RelayLayers) && previous.Routing.RelayObfs == next.Routing.RelayObfs {
		next.Routing = previous.Routing
	}
	state := previous.State
	state.Cutover = nil
	state.Deletion = nil
	state.Legacy = nil
	next.State = state
	return next
}

func sameIntLayers(left, right [][]int) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if len(left[index]) != len(right[index]) {
			return false
		}
		for inner := range left[index] {
			if left[index][inner] != right[index][inner] {
				return false
			}
		}
	}
	return true
}
