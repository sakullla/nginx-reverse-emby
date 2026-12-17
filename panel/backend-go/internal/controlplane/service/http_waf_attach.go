package service

import (
	"bytes"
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

func officialWAFPolicyID(policies []storage.PluginPolicy) string {
	ids := make([]string, 0, len(policies))
	for _, policy := range policies {
		if !pluginPolicyIsOfficialWAF(policy) {
			continue
		}
		id := strings.TrimSpace(policy.ID)
		if id == "" {
			continue
		}
		ids = append(ids, id)
	}
	slices.Sort(ids)
	if len(ids) == 0 {
		return ""
	}
	return ids[0]
}

func pluginPolicyIsOfficialWAF(policy storage.PluginPolicy) bool {
	if len(policy.Stages) != 1 {
		return false
	}
	stage := policy.Stages[0]
	return strings.EqualFold(strings.TrimSpace(stage.Kind), "waf") &&
		slices.Contains(stage.ExtensionPoints, policyExtensionHTTP)
}

func officialWAFObservePolicyRef(id string) *storage.PolicyRef {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil
	}
	return &storage.PolicyRef{ID: id, Overlay: append(json.RawMessage(nil), officialWAFObserveOverlay...)}
}

func defaultOfficialWAFPolicyRef(policies []storage.PluginPolicy, current *storage.PolicyRef) *storage.PolicyRef {
	if current != nil && strings.TrimSpace(current.ID) != "" {
		return cloneRulePolicyRef(current)
	}
	return officialWAFObservePolicyRef(officialWAFPolicyID(policies))
}

func validateWAFPolicyOverlay(overlay json.RawMessage) error {
	overlay = bytes.TrimSpace(overlay)
	if len(overlay) == 0 || string(overlay) == "null" {
		return nil
	}
	if !json.Valid(overlay) {
		return fmt.Errorf("%w: policy_ref overlay is invalid", ErrInvalidArgument)
	}
	decoder := json.NewDecoder(bytes.NewReader(overlay))
	decoder.DisallowUnknownFields()
	var parsed struct {
		Mode string `json:"mode"`
	}
	if err := decoder.Decode(&parsed); err != nil {
		return fmt.Errorf("%w: policy_ref overlay is invalid", ErrInvalidArgument)
	}
	if decoder.More() {
		return fmt.Errorf("%w: policy_ref overlay is invalid", ErrInvalidArgument)
	}
	switch strings.TrimSpace(parsed.Mode) {
	case officialWAFOverlayModeObserve, officialWAFOverlayModeDeny:
		return nil
	default:
		return fmt.Errorf("%w: policy_ref overlay is invalid", ErrInvalidArgument)
	}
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
	ok, err := s.pluginIsOfficialDualFaceWAF(ctx, pluginID)
	if err != nil || !ok {
		return err
	}
	ids := pluginInstanceIDs(instances)
	if len(ids) == 0 {
		return nil
	}
	return s.rewriteOfficialWAFHTTPPolicyRefs(ctx, ids[0], ids, true)
}

func (s *PluginService) detachOfficialWAFHTTPPolicyRefs(ctx context.Context, instanceIDs []string) error {
	if s == nil || len(instanceIDs) == 0 {
		return nil
	}
	return s.rewriteOfficialWAFHTTPPolicyRefs(ctx, "", instanceIDs, false)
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

func (s *PluginService) pluginIsOfficialDualFaceWAF(ctx context.Context, pluginID string) (bool, error) {
	installed, ok, err := s.store.GetInstalledPlugin(ctx, pluginID)
	if err != nil || !ok {
		return false, err
	}
	packageRow, exists, err := s.storedPackage(ctx, installed.ActivePackageIdentity, installed.ActivePackageDigest)
	if err != nil || !exists {
		return false, err
	}
	var manifest plugins.Manifest
	if err := json.Unmarshal([]byte(packageRow.ManifestJSON), &manifest); err != nil {
		return false, err
	}
	return officialDualFaceWAF(manifest), nil
}

type officialWAFHTTPPolicyRefMutationRequest struct {
	AttachID    string   `json:"attach_id,omitempty"`
	InstanceIDs []string `json:"instance_ids,omitempty"`
	Attach      bool     `json:"attach"`
}

func (s *PluginService) rewriteOfficialWAFHTTPPolicyRefs(ctx context.Context, attachID string, instanceIDs []string, attach bool) error {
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
				AttachID: attachID, InstanceIDs: append([]string(nil), instanceIDs...), Attach: attach,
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
				return txService.persistOfficialWAFHTTPPolicyRefs(ctx, attachID, instanceIDs, attach)
			},
		})
		return err
	}
	return s.persistOfficialWAFHTTPPolicyRefs(ctx, attachID, instanceIDs, attach)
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
func (s *PluginService) persistOfficialWAFHTTPPolicyRefs(ctx context.Context, attachID string, instanceIDs []string, attach bool) error {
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
		current := ""
		if ref != nil {
			encoded, err := json.Marshal(ref)
			if err == nil {
				current = string(encoded)
			}
		}
		var nextJSON string
		var mutated bool
		if attach {
			nextJSON, mutated = attachOfficialWAFPolicyRefJSON(current, attachID)
		} else {
			nextJSON, mutated = detachOfficialWAFPolicyRefJSON(current, detach)
		}
		if !mutated {
			return ref, false
		}
		return parseRulePolicyRef(nextJSON), true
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
			if _, mutated := attachOfficialWAFPolicyRefJSON(row.PolicyRefJSON, attachID); mutated {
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

func attachOfficialWAFPolicyRefJSON(policyRefJSON, policyID string) (string, bool) {
	policyID = strings.TrimSpace(policyID)
	if policyID == "" {
		return policyRefJSON, false
	}
	ref := parseRulePolicyRef(policyRefJSON)
	if ref != nil && strings.TrimSpace(ref.ID) != "" {
		return policyRefJSON, false
	}
	return marshalJSON(officialWAFObservePolicyRef(policyID), ""), true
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
