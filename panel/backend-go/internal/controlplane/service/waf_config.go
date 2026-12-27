package service

import (
	"context"
	"slices"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/pluginhost"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/revision"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	sdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

// The settings page uses instance.config while the IP editor uses policy.control.
// Both must publish immutable snapshots to the same set of Agents. A catalog
// revision alone does not enqueue an update for already connected Agents.
func (m *PluginCapabilityManager) publishWAFConfig(ctx context.Context, candidate pluginhost.Candidate, operationID string, input sdk.InstanceConfigRequest) error {
	store, ok := m.store.(*storage.GormStore)
	if !ok {
		return errPluginHostUnavailable
	}
	id := candidate.InstanceID
	readOwner := func(ctx context.Context, tx *storage.GormStore) (consumptionOwner, error) {
		owner, err := m.consumptionOwner(ctx, tx, candidate, id)
		if err != nil {
			return owner, err
		}
		if !slices.Contains(owner.grants, sdk.PermissionStorageWrite) || owner.instance.PendingOperationID != "" {
			return owner, errPluginHostDenied
		}
		return owner, nil
	}
	var targets []string
	err := store.SecurityTransaction(ctx, func(tx *storage.GormStore) error {
		owner, err := readOwner(ctx, tx)
		if err != nil {
			return err
		}
		targets = owner.targets
		return nil
	})
	if err != nil {
		return err
	}
	mutation := func(ctx context.Context, tx *storage.GormStore, _ map[string]int64) error {
		owner, err := readOwner(ctx, tx)
		if err != nil {
			return err
		}
		if !slices.Equal(targets, owner.targets) {
			return storage.ErrPluginConflict
		}
		return tx.PutPluginInstanceConfigJSON(ctx, id, input.Config)
	}
	if len(targets) == 0 {
		return store.SecurityTransaction(ctx, func(tx *storage.GormStore) error { return mutation(ctx, tx, nil) })
	}
	executor := newMutationExecutor(m.plugins.cfg, store)
	_, err = executor.Execute(ctx, revision.MutationRequest{
		OperationID: "waf-config-" + pluginHostOperationKey(candidate, operationID),
		Kind:        "plugin.waf_config", ForceRevision: true, Request: input,
		Targets: configMutationTargets(m.plugins.cfg, targets, nil), ResourceState: consumptionResourceState(id), Mutate: mutation,
	})
	return err
}

// webRuleBindings looks up the authorized, signed catalog once per list or
// mutation. A combined WAF may edit its own standalone Web references only.
// A nil map keeps the existing HTTP API for callers without the IP capability.
func (manager *PluginCapabilityManager) webRuleBindings(ctx context.Context, candidate pluginhost.Candidate, agentID string) (map[string]storage.PolicyStage, error) {
	if candidate.Identity.PluginID != "waf" || !slices.Contains(candidate.Grants, "policy.control") {
		return nil, nil
	}
	store, ok := manager.store.(rulePolicyCatalogStore)
	if !ok {
		return nil, errPluginHostUnavailable
	}
	policies, err := store.LoadAgentPluginPolicies(ctx, agentID)
	if err != nil {
		return nil, err
	}
	owned := make(map[string]storage.PolicyStage)
	for _, chain := range policies {
		if len(chain.Stages) != 1 {
			continue
		}
		stage := chain.Stages[0]
		if stage.IsIntegratedWeb() && stage.InstanceID == candidate.InstanceID && stage.PackageDigest == candidate.Identity.PackageDigest && stage.ResourceGroupID == candidate.ResourceGroupID {
			owned[chain.ID] = stage
		}
	}
	return owned, nil
}
