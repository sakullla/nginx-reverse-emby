package service

import (
	"context"
	"strconv"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	sdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

type entryStatusKey struct {
	kind string
	id   string
}
type appliedPolicyBinding struct {
	binding  string
	settings *sdk.PolicySettingsSnapshot
}

// This index lives only for the current node in one control request. It holds
// no config or traffic data and is discarded on a node or transaction change.
type policyNodeStatusIndex struct {
	node            string
	generation      string
	failed          bool
	applied         map[entryStatusKey]appliedPolicyBinding
	managed         map[string]string
	desiredRevision int64
}

func readPolicyNodeStatus(ctx context.Context, tx *storage.GormStore, node string, stage sdk.PolicyStageIdentity) (*policyNodeStatusIndex, error) {
	idx := &policyNodeStatusIndex{node: node}
	pointer, found, err := tx.GetAgentRevisionPointer(ctx, node)
	if err != nil || !found {
		return idx, err
	}
	idx.desiredRevision = pointer.DesiredRevision
	if pointer.AppliedRevision > 0 {
		snapshot, revision, err := tx.ImmutableAgentSnapshot(ctx, node, pointer.AppliedRevision)
		if err != nil {
			return nil, err
		}
		idx.generation = revision.RuntimeGenerationID
		if idx.generation == "" {
			idx.generation = revision.GenerationID
		}
		idx.applied = make(map[entryStatusKey]appliedPolicyBinding, len(snapshot.Rules)+len(snapshot.L4Rules))
		defaults := make(map[string]*sdk.PolicySettingsSnapshot)
		for _, policy := range snapshot.PluginPolicies {
			for _, item := range policy.Stages {
				if item.Kind == stage.Kind && item.PolicyID == stage.PolicyID && item.PolicySettings != nil {
					defaults[policy.ID] = item.PolicySettings
				}
			}
		}
		add := func(kind, id string, ref *storage.PolicyRef, binding string) {
			if ref == nil {
				return
			}
			settings := defaults[ref.ID]
			for _, mode := range ref.StageModes {
				if mode.Stage == stage {
					copy := mode.Snapshot
					settings = &copy
					break
				}
			}
			if settings != nil {
				idx.applied[entryStatusKey{kind, id}] = appliedPolicyBinding{binding, settings}
			}
		}
		for _, rule := range snapshot.Rules {
			add(sdk.PolicyEntryHTTP, strconv.Itoa(rule.ID), rule.PolicyRef, "rule:"+strconv.FormatInt(max(rule.Revision, 0), 10))
		}
		for _, rule := range snapshot.L4Rules {
			kind := sdk.PolicyEntryTCP
			if rule.Protocol == "udp" {
				kind = sdk.PolicyEntryUDP
			}
			add(kind, strconv.Itoa(rule.ID), rule.PolicyRef, "rule:"+strconv.FormatInt(max(rule.Revision, 0), 10))
		}
		for _, generation := range snapshot.PluginGenerations {
			for protocol, kind := range map[string]string{"tcp": sdk.PolicyEntryManagedTCP, "udp": sdk.PolicyEntryManagedUDP} {
				ref := generation.ManagedNetworkPolicies[protocol]
				if ref == nil {
					ref = generation.ManagedNetworkPolicy
				}
				add(kind, generation.InstanceID, ref, "managed:"+generation.ID)
			}
		}
		if pointer.AppliedRevision == pointer.DesiredRevision {
			idx.indexManaged(snapshot)
			idx.failed = revision.State == storage.AgentRevisionStateFailed
		}
	}
	if pointer.DesiredRevision > 0 && pointer.AppliedRevision != pointer.DesiredRevision {
		desired, _, err := tx.GetCoordinatorRevision(ctx, node, pointer.DesiredRevision)
		if err != nil {
			return nil, err
		}
		idx.failed = desired.State == storage.AgentRevisionStateFailed
	}
	return idx, nil
}

func (idx *policyNodeStatusIndex) indexManaged(snapshot storage.Snapshot) {
	idx.managed = make(map[string]string, len(snapshot.PluginGenerations))
	for _, generation := range snapshot.PluginGenerations {
		idx.managed[generation.InstanceID] = "managed:" + generation.ID
	}
}

func samePolicySettings(a, b sdk.PolicySettingsSnapshot) bool {
	sameMode := func(left, right *sdk.PolicyMode) bool {
		return left == right || (left != nil && right != nil && *left == *right)
	}
	return a.Version == b.Version && a.Settings.Handling == b.Settings.Handling &&
		sameMode(a.Settings.DefaultMode, b.Settings.DefaultMode) && sameMode(a.Settings.EntryMode, b.Settings.EntryMode)
}

func (idx *policyNodeStatusIndex) status(ctx context.Context, tx *storage.GormStore, entry sdk.PolicyEntryTarget, binding string, desired sdk.PolicySettingsSnapshot) (*sdk.PolicySettingsNodeStatus, error) {
	node := &sdk.PolicySettingsNodeStatus{Phase: "unavailable"}
	if idx.node != entry.NodeID || entry.Token == "" {
		return node, nil
	}
	if (entry.Kind == sdk.PolicyEntryManagedTCP || entry.Kind == sdk.PolicyEntryManagedUDP) && idx.desiredRevision > 0 {
		if idx.managed == nil {
			snapshot, _, err := tx.ImmutableAgentSnapshot(ctx, entry.NodeID, idx.desiredRevision)
			if err != nil {
				return nil, err
			}
			idx.indexManaged(snapshot)
		}
		binding = idx.managed[entry.ID]
	}
	applied := idx.applied[entryStatusKey{entry.Kind, entry.ID}]
	if binding != "" && applied.binding == binding && applied.settings != nil {
		copy := *applied.settings
		node.Applied = &copy
		node.Generation = idx.generation
		node.Phase = "preparing"
		if samePolicySettings(copy, desired) {
			node.Phase = "applied"
		}
	}
	if idx.failed {
		node.Phase = "failed"
		node.Failure = "apply-failed"
	}
	return node, nil
}

func policyEntryNodeStatus(ctx context.Context, tx *storage.GormStore, entry sdk.PolicyEntryTarget, stage sdk.PolicyStageIdentity, desired sdk.PolicySettingsSnapshot) (*sdk.PolicySettingsNodeStatus, error) {
	idx, err := readPolicyNodeStatus(ctx, tx, entry.NodeID, stage)
	if err != nil {
		return nil, err
	}
	binding := ""
	switch entry.Kind {
	case sdk.PolicyEntryHTTP:
		id, err := strconv.Atoi(entry.ID)
		if err == nil {
			row, found, err := tx.GetHTTPRule(ctx, entry.NodeID, id)
			if err != nil {
				return nil, err
			}
			if found && row.EntryToken == entry.Token {
				binding = "rule:" + strconv.Itoa(max(row.Revision, 0))
			}
		}
	case sdk.PolicyEntryTCP, sdk.PolicyEntryUDP:
		id, err := strconv.Atoi(entry.ID)
		if err == nil {
			row, found, err := tx.GetL4Rule(ctx, entry.NodeID, id)
			if err != nil {
				return nil, err
			}
			if found && row.EntryToken == entry.Token {
				binding = "rule:" + strconv.Itoa(max(row.Revision, 0))
			}
		}
	case sdk.PolicyEntryManagedTCP, sdk.PolicyEntryManagedUDP:
		row, found, err := tx.GetPluginInstance(ctx, entry.ID)
		if err != nil {
			return nil, err
		}
		if !found || storage.ManagedPolicyEntryToken(row.IncarnationID, entry.NodeID, entry.Kind) != entry.Token {
			entry.Token = ""
		}
	}
	return idx.status(ctx, tx, entry, binding, desired)
}
