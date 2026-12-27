package service

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/plugins"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/revision"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

const (
	officialWAFOverlayModeObserve = "observe"
	officialWAFOverlayModeDeny    = "deny"
)

var officialWAFObserveOverlay = json.RawMessage(`{"mode":"observe"}`)

type httpPolicyAttachStore interface {
	ListAgents(context.Context) ([]storage.AgentRow, error)
	ListHTTPRules(context.Context, string) ([]storage.HTTPRuleRow, error)
	ListServices(context.Context) ([]storage.Service, error)
	SaveServices(context.Context, []storage.Service) error
}

// The official WAF attach/detach rewrites service.policy_ref through the
// production store; a store without these methods silently skips the
// rewrite, so keep the production store conforming at compile time.
var _ httpPolicyAttachStore = (*storage.GormStore)(nil)

func officialDualFaceWAF(manifest plugins.Manifest) bool {
	return pluginsdk.RuntimeProjectsControlPlaneUIAndAgentPolicy(manifest.Runtime) &&
		strings.EqualFold(strings.TrimSpace(manifest.Runtime.PolicyKind), "waf")
}

func defaultWAFBinding(policies []storage.PluginPolicy) *storage.PolicyRef {
	var selected *storage.PolicyRef
	for _, policy := range policies {
		if !pluginPolicyIsOfficialWAF(policy) {
			continue
		}
		id := strings.TrimSpace(policy.ID)
		if id == "" || (selected != nil && id >= selected.ID) {
			continue
		}
		selected = officialWAFBinding(id, policy.Stages[0].IsIntegratedWeb())
	}
	return selected
}

func pluginPolicyIsOfficialWAF(policy storage.PluginPolicy) bool {
	if len(policy.Stages) != 1 {
		return false
	}
	stage := policy.Stages[0]
	return strings.EqualFold(strings.TrimSpace(stage.Kind), "waf") &&
		slices.Contains(stage.ExtensionPoints, policyExtensionHTTP)
}

func officialWAFBinding(id string, inherit bool) *storage.PolicyRef {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil
	}
	// The integrated package starts in observe mode. Do not manufacture a
	// per-site override that prevents later global mode changes from taking
	// effect. Older WAF packages retain their original observe-on-attach rule.
	if inherit {
		return &storage.PolicyRef{ID: id}
	}
	return &storage.PolicyRef{ID: id, Overlay: append(json.RawMessage(nil), officialWAFObserveOverlay...)}
}

func defaultOfficialWAFPolicyRef(policies []storage.PluginPolicy, current *storage.PolicyRef) *storage.PolicyRef {
	if current != nil && strings.TrimSpace(current.ID) != "" {
		return cloneRulePolicyRef(current)
	}
	return defaultWAFBinding(policies)
}

func validateWAFPolicyOverlay(overlay json.RawMessage) error {
	if err := pluginsdk.ValidateWAFPolicyOverlay(overlay); err != nil {
		return fmt.Errorf("%w: policy_ref overlay is invalid: %v", ErrInvalidArgument, err)
	}
	return nil
}

func applyDefaultOfficialWAFPolicyRef(ctx context.Context, store any, agentID string, current *storage.PolicyRef) (*storage.PolicyRef, error) {
	if current != nil && strings.TrimSpace(current.ID) != "" {
		return cloneRulePolicyRef(current), nil
	}
	catalogStore, ok := store.(rulePolicyCatalogStore)
	if !ok {
		return cloneRulePolicyRef(current), nil
	}
	policies, err := catalogStore.LoadAgentPluginPolicies(ctx, agentID)
	if err != nil {
		return nil, fmt.Errorf("resolve default waf policy_ref: %w", err)
	}
	return defaultOfficialWAFPolicyRef(policies, current), nil
}

func pluginInstanceIDs(instances []storage.PluginInstanceRow) []string {
	ids := make([]string, 0, len(instances))
	seen := make(map[string]struct{}, len(instances))
	for _, instance := range instances {
		id := strings.TrimSpace(instance.ID)
		if id == "" {
			continue
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

func (s *PluginService) attachOfficialWAFHTTPPolicyRefs(ctx context.Context, pluginID string, instances []storage.PluginInstanceRow) error {
	if s == nil {
		return nil
	}
	ids := pluginInstanceIDs(instances)
	if len(ids) == 0 {
		return nil
	}
	installed, ok, err := s.store.GetInstalledPlugin(ctx, pluginID)
	if err != nil || !ok {
		return err
	}
	pkg, exists, err := s.storedPackage(ctx, installed.ActivePackageIdentity, installed.ActivePackageDigest)
	if err != nil || !exists {
		return err
	}
	var manifest plugins.Manifest
	if err := json.Unmarshal([]byte(pkg.ManifestJSON), &manifest); err != nil {
		return err
	}
	if !officialDualFaceWAF(manifest) {
		return nil
	}
	ref := officialWAFBinding(ids[0], storage.IsIntegratedWAF(pkg.SourceKind, manifest))
	return s.rewriteOfficialWAFHTTPPolicyRefs(ctx, ref, ids)
}

func (s *PluginService) detachOfficialWAFHTTPPolicyRefs(ctx context.Context, instanceIDs []string) error {
	if s == nil || len(instanceIDs) == 0 {
		return nil
	}
	return s.rewriteOfficialWAFHTTPPolicyRefs(ctx, nil, instanceIDs)
}

func (s *PluginService) syncOfficialWAFHTTPPolicyRefsAfterLifecycle(ctx context.Context, pluginID string, attach bool) error {
	if s == nil {
		return nil
	}
	instances, err := s.store.ListPluginInstances(ctx, pluginID)
	if err != nil {
		return err
	}
	if attach {
		return s.attachOfficialWAFHTTPPolicyRefs(ctx, pluginID, instances)
	}
	return s.detachOfficialWAFHTTPPolicyRefs(ctx, pluginInstanceIDs(instances))
}

type officialWAFHTTPPolicyRefMutationRequest struct {
	AttachID    string   `json:"attach_id,omitempty"`
	InstanceIDs []string `json:"instance_ids,omitempty"`
	Attach      bool     `json:"attach"`
	Inherit     bool     `json:"inherit,omitempty"`
}

func (s *PluginService) rewriteOfficialWAFHTTPPolicyRefs(ctx context.Context, binding *storage.PolicyRef, instanceIDs []string) error {
	attach := binding != nil
	var attachID string
	if attach {
		attachID = binding.ID
	}
	store, ok := s.store.(httpPolicyAttachStore)
	if !ok {
		return nil
	}
	changedAgents, err := s.officialWAFHTTPPolicyRefChangedAgents(ctx, store, attachID, instanceIDs, attach)
	if err != nil || len(changedAgents) == 0 {
		return err
	}
	if s.mutationExecutor != nil && !s.revisionMutation {
		kind := "service.waf_detach"
		if attach {
			kind = "service.waf_attach"
		}
		// Policy-ref changes preserve Relay and Egress routing. Only HTTP
		// consumers participate in this rollout, so a dependency plan would
		// incorrectly require unchanged relay-only Agents to join it.
		_, err = s.mutationExecutor.Execute(ctx, revision.MutationRequest{
			Kind: kind,
			Request: officialWAFHTTPPolicyRefMutationRequest{
				AttachID: attachID, InstanceIDs: append([]string(nil), instanceIDs...), Attach: attach, Inherit: attach && len(binding.Overlay) == 0,
			},
			Targets: configMutationTargets(s.cfg, changedAgents, nil),
			ResourceState: func(ctx context.Context, tx *storage.GormStore, _ revision.Target) (any, error) {
				return serviceRuntimeResourceState(ctx, tx)
			},
			Mutate: func(ctx context.Context, tx *storage.GormStore, revisions map[string]int64) error {
				txService := &PluginService{
					store: tx, validator: s.validator, cacheRoot: s.cacheRoot, now: s.now, cfg: s.cfg,
					revisionMutation: true, revisionNumbers: revisions, secretVault: s.secretVault,
					postCommitActions: s.postCommitActions,
				}
				return txService.persistOfficialWAFHTTPPolicyRefs(ctx, binding, instanceIDs)
			},
		})
		return err
	}
	return s.persistOfficialWAFHTTPPolicyRefs(ctx, binding, instanceIDs)
}

func (s *PluginService) officialWAFHTTPPolicyRefChangedAgents(ctx context.Context, store httpPolicyAttachStore, attachID string, instanceIDs []string, attach bool) ([]string, error) {
	agentIDs, err := s.httpPolicyAttachAgentIDs(ctx, store)
	if err != nil {
		return nil, err
	}
	detach := officialWAFDetachIDs(instanceIDs)
	changed := make([]string, 0, len(agentIDs))
	for _, agentID := range agentIDs {
		rows, err := store.ListHTTPRules(ctx, agentID)
		if err != nil {
			return nil, err
		}
		if officialWAFHTTPPolicyRefsMutate(rows, attachID, detach, attach) {
			changed = append(changed, agentID)
		}
	}
	return uniqueAgentIDs(changed), nil
}

// persistOfficialWAFHTTPPolicyRefs rewrites the policy_ref of web services
// (and of the previous entry kept by a cutover) when the official WAF is
// attached or detached.
func (s *PluginService) persistOfficialWAFHTTPPolicyRefs(ctx context.Context, binding *storage.PolicyRef, instanceIDs []string) error {
	store, ok := s.store.(httpPolicyAttachStore)
	if !ok {
		return nil
	}
	services, err := store.ListServices(ctx)
	if err != nil {
		return err
	}
	detach := officialWAFDetachIDs(instanceIDs)
	rewrite := func(ref *storage.PolicyRef) (*storage.PolicyRef, bool) {
		if binding != nil {
			if ref != nil && strings.TrimSpace(ref.ID) != "" {
				return ref, false
			}
			return cloneRulePolicyRef(binding), true
		}
		if ref != nil {
			if _, ok := detach[strings.TrimSpace(ref.ID)]; ok {
				return nil, true
			}
		}
		return ref, false
	}
	changed := make([]storage.Service, 0)
	for _, service := range services {
		if service.Kind != storage.ServiceKindWeb {
			continue
		}
		next, mutated := rewrite(service.PolicyRef)
		if mutated {
			service.PolicyRef = next
		}
		if cutover := service.State.Cutover; cutover != nil && cutover.Previous != nil {
			if previous, previousMutated := rewrite(cutover.Previous.Config.PolicyRef); previousMutated {
				cutover.Previous.Config.PolicyRef = previous
				if revision := configMutationRevision(s.revisionNumbers, cutover.Previous.Config.EntryAgentID, 0); revision > 0 {
					cutover.Previous.Revision = revision
				}
				mutated = true
			}
		}
		if !mutated {
			continue
		}
		service.Revision = configMutationRevision(s.revisionNumbers, service.EntryAgentID, service.Revision+1)
		changed = append(changed, service)
	}
	if len(changed) == 0 {
		return nil
	}
	return store.SaveServices(ctx, changed)
}

func officialWAFDetachIDs(instanceIDs []string) map[string]struct{} {
	detach := make(map[string]struct{}, len(instanceIDs))
	for _, id := range instanceIDs {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		detach[id] = struct{}{}
	}
	return detach
}

func officialWAFHTTPPolicyRefsMutate(rows []storage.HTTPRuleRow, attachID string, detach map[string]struct{}, attach bool) bool {
	for _, row := range rows {
		if attach {
			ref := parseRulePolicyRef(row.PolicyRefJSON)
			if attachID != "" && (ref == nil || strings.TrimSpace(ref.ID) == "") {
				return true
			}
			continue
		}
		if _, mutated := detachOfficialWAFPolicyRefJSON(row.PolicyRefJSON, detach); mutated {
			return true
		}
	}
	return false
}

func (s *PluginService) httpPolicyAttachAgentIDs(ctx context.Context, store httpPolicyAttachStore) ([]string, error) {
	agents, err := store.ListAgents(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(agents)+1)
	for _, agent := range agents {
		if id := strings.TrimSpace(agent.ID); id != "" {
			ids = append(ids, id)
		}
	}
	if localID, err := s.defaultPluginTargetID(ctx); err == nil && strings.TrimSpace(localID) != "" {
		ids = append(ids, strings.TrimSpace(localID))
	} else if id := strings.TrimSpace(s.cfg.LocalAgentID); id != "" {
		ids = append(ids, id)
	}
	return uniqueAgentIDs(ids), nil
}

func detachOfficialWAFPolicyRefJSON(policyRefJSON string, instanceIDs map[string]struct{}) (string, bool) {
	ref := parseRulePolicyRef(policyRefJSON)
	if ref == nil || strings.TrimSpace(ref.ID) == "" {
		return policyRefJSON, false
	}
	if _, ok := instanceIDs[strings.TrimSpace(ref.ID)]; !ok {
		return policyRefJSON, false
	}
	return "", true
}
