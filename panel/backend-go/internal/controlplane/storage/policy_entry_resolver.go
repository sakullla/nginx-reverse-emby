package storage

import (
	"context"

	sdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

// ListPolicyEntryRules compiles the service graph once for a list operation.
// The caller supplies the nodes already authorized for the policy owner.
func (s *GormStore) ListPolicyEntryRules(ctx context.Context, nodes []string) (ServiceRuntimeRows, error) {
	if len(nodes) == 0 {
		return ServiceRuntimeRows{}, nil
	}
	all, err := s.loadSnapshotRuntimeRows(ctx)
	if err != nil {
		return ServiceRuntimeRows{}, err
	}
	allowed := make(map[string]bool, len(nodes))
	for _, node := range nodes {
		allowed[node] = true
	}
	selected := ServiceRuntimeRows{}
	for _, rule := range all.HTTPRules {
		if allowed[rule.AgentID] {
			selected.HTTPRules = append(selected.HTTPRules, rule)
		}
	}
	for _, rule := range all.L4Rules {
		if allowed[rule.AgentID] {
			selected.L4Rules = append(selected.L4Rules, rule)
		}
	}
	return selected, nil
}

// PolicyEntryResolver is scoped to a single node in one read transaction.
// Its inputs have already passed the package, grant and instance checks.
type PolicyEntryResolver struct {
	store   *GormStore
	node    string
	catalog *agentPluginPolicyCatalog
	modes   snapshotEntryModes
}

func (s *GormStore) NewPolicyEntryResolver(ctx context.Context, node string, policies []PluginPolicy, target *sdk.PolicyEntryTarget) (*PolicyEntryResolver, error) {
	catalog := &agentPluginPolicyCatalog{policies: policies}
	for _, policy := range policies {
		for _, stage := range policy.Stages {
			if stage.Automatic {
				catalog.automatic = append(catalog.automatic, stage)
			}
		}
	}
	modes, err := s.indexEntryModes(ctx, node, catalog, target)
	if err != nil {
		return nil, err
	}
	return &PolicyEntryResolver{store: s, node: node, catalog: catalog, modes: modes}, nil
}

// Resolve checks the same composition used for a real entry. Returned rows
// are specific to its node, owner, entry kind, ID and incarnation token.
func (r *PolicyEntryResolver) Resolve(ctx context.Context, entry sdk.PolicyEntryTarget, original *PolicyRef, owner sdk.PolicyStageIdentity) (bool, PluginPolicyEntryModeRow, error) {
	if entry.NodeID != r.node || entry.Token == "" {
		return false, PluginPolicyEntryModeRow{}, nil
	}
	ref, composed, err := r.store.composeEntryPolicy(ctx, entry, original, r.catalog.policies, r.catalog.automatic, r.modes)
	if err != nil {
		return false, PluginPolicyEntryModeRow{}, err
	}
	var stages []PolicyStage
	if composed != nil {
		stages = composed.Stages
	} else if ref != nil {
		for _, policy := range r.catalog.policies {
			if policy.ID == ref.ID {
				stages = policy.Stages
				break
			}
		}
	}
	for _, stage := range stages {
		if stage.Kind == owner.Kind && stage.PolicyID == owner.PolicyID && stage.InstanceID == owner.PolicyID {
			row := r.modes[entryModeKey{stage.entryModeOwner(), entry.Kind, entry.ID, entry.Token}]
			return true, row, nil
		}
	}
	return false, PluginPolicyEntryModeRow{}, nil
}
