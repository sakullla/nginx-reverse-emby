package service

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sort"
	"strconv"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/pluginhost"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/revision"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	sdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

func (m *PluginCapabilityManager) policyAuthority(ctx context.Context, tx *storage.GormStore, c pluginhost.Candidate, request sdk.PolicyControlRequest, replaying bool) (sdk.PolicyControlAuthority, consumptionOwner, error) {
	return m.policyPageAuthority(ctx, tx, c, request, replaying, nil)
}

func (m *PluginCapabilityManager) policyPageAuthority(ctx context.Context, tx *storage.GormStore, c pluginhost.Candidate, request sdk.PolicyControlRequest, replaying bool, page *policyEntryPage) (sdk.PolicyControlAuthority, consumptionOwner, error) {
	id := request.InstanceID
	if id == "" {
		id = c.InstanceID
	}
	owner, err := m.consumptionOwner(ctx, tx, c, id)
	if err != nil {
		return sdk.PolicyControlAuthority{}, owner, err
	}
	if !sdk.RuntimeProjectsAgentPolicy(owner.manifest.Runtime) {
		return sdk.PolicyControlAuthority{}, owner, errPluginHostDenied
	}
	a := sdk.PolicyControlAuthority{CallerInstanceID: c.InstanceID, CallerPluginID: c.Identity.PluginID, CallerGeneration: c.Identity.Generation, CallerResourceGroupID: c.ResourceGroupID, CallerLive: true, Replaying: replaying, InstanceID: owner.instance.ID, PluginID: owner.instance.PluginID, ResourceGroupID: owner.instance.ResourceGroupID, Stage: sdk.PolicyStageIdentity{Kind: owner.policyKind(), PolicyID: owner.instance.ID}, InstanceVersion: owner.instance.StateVersion, SettingsRevision: owner.settings.Revision, Handling: owner.handling, Grants: owner.grants}
	if owner.settings.DefaultMode != "" {
		mode := sdk.PolicyMode(owner.settings.DefaultMode)
		a.DefaultMode = &mode
	}
	if request.Action == sdk.PolicyControlListEntries {
		if page != nil {
			if !storage.IsIntegratedWAF(owner.packageRow.SourceKind, owner.manifest) || !slices.Contains(owner.targets, page.node) || !slices.Contains(owner.grants, sdk.PermissionPolicyControl) {
				return a, owner, errPluginHostDenied
			}
			owner.targets = []string{page.node}
		} else {
			owner.listing = make(map[sdk.PolicyEntryTarget]policyEntryInfo)
		}
		entries, err := policyEntryTargets(ctx, tx, owner, page)
		if err != nil {
			return a, owner, err
		}
		a.Entries = entries
	} else if request.Entry != nil {
		if !slices.Contains(owner.targets, request.Entry.NodeID) {
			return a, owner, errPluginHostDenied
		}
		entry, original, err := policyEntryOriginal(ctx, tx, *request.Entry)
		if err != nil {
			return a, owner, err
		}
		a.Entry = &entry
		a.EntryAuthorized, err = policyEntryStageAuthorized(ctx, tx, owner, entry, original)
		if err != nil {
			return a, owner, err
		}
	}
	return a, owner, sdk.ValidatePolicyControlAuthority(request, a)
}

func policyEntryOriginal(ctx context.Context, tx *storage.GormStore, entry sdk.PolicyEntryTarget) (sdk.PolicyEntryTarget, *storage.PolicyRef, error) {
	switch entry.Kind {
	case sdk.PolicyEntryHTTP, sdk.PolicyEntryTCP, sdk.PolicyEntryUDP:
		id, err := strconv.Atoi(entry.ID)
		if err != nil || id <= 0 || strconv.Itoa(id) != entry.ID {
			return sdk.PolicyEntryTarget{}, nil, errPluginHostDenied
		}
		if entry.Kind == sdk.PolicyEntryHTTP {
			row, found, err := tx.GetHTTPRule(ctx, entry.NodeID, id)
			if err != nil {
				return sdk.PolicyEntryTarget{}, nil, err
			}
			if found && row.EntryToken != "" {
				return sdk.PolicyEntryTarget{NodeID: row.AgentID, Kind: sdk.PolicyEntryHTTP, ID: entry.ID, Token: row.EntryToken}, parseRulePolicyRef(row.PolicyRefJSON), nil
			}
			break
		}
		row, found, err := tx.GetL4Rule(ctx, entry.NodeID, id)
		if err != nil {
			return sdk.PolicyEntryTarget{}, nil, err
		}
		kind := sdk.PolicyEntryTCP
		if row.Protocol == "udp" {
			kind = sdk.PolicyEntryUDP
		}
		if found && row.EntryToken != "" && kind == entry.Kind {
			return sdk.PolicyEntryTarget{NodeID: row.AgentID, Kind: kind, ID: entry.ID, Token: row.EntryToken}, parseRulePolicyRef(row.PolicyRefJSON), nil
		}
	case sdk.PolicyEntryManagedTCP, sdk.PolicyEntryManagedUDP:
		instance, found, err := tx.GetPluginInstance(ctx, entry.ID)
		if err != nil || !found || !instance.DesiredEnabled {
			return sdk.PolicyEntryTarget{}, nil, errPluginHostDenied
		}
		var targets []string
		if json.Unmarshal([]byte(instance.TargetJSON), &targets) != nil || !slices.Contains(targets, entry.NodeID) {
			return sdk.PolicyEntryTarget{}, nil, errPluginHostDenied
		}
		installed, found, err := tx.GetInstalledPlugin(ctx, instance.PluginID)
		if err != nil || !found || installed.DesiredLifecycle != "enabled" {
			return sdk.PolicyEntryTarget{}, nil, errPluginHostDenied
		}
		pkg, found, err := tx.GetPluginPackageByIdentity(ctx, installed.ActivePackageIdentity)
		if err != nil || !found {
			return sdk.PolicyEntryTarget{}, nil, errPluginHostDenied
		}
		var manifest sdk.Manifest
		if json.Unmarshal([]byte(pkg.ManifestJSON), &manifest) != nil || !sdk.RuntimeProjectsAgentRPC(manifest.Runtime) {
			return sdk.PolicyEntryTarget{}, nil, errPluginHostDenied
		}
		declared := false
		for _, permission := range manifest.Permissions {
			if permission.Name == sdk.PermissionManagedNetworkListen {
				declared = true
			}
		}
		grants, err := tx.ListPluginGrants(ctx, instance.PluginID)
		if err != nil {
			return sdk.PolicyEntryTarget{}, nil, err
		}
		managed := false
		for _, grant := range grants {
			if grant.Permission == sdk.PermissionManagedNetworkListen && grant.PackageDigest == pkg.Digest && (grant.PackageIdentity == "" || grant.PackageIdentity == pkg.Identity) {
				managed = true
			}
		}
		if !declared || !managed {
			return sdk.PolicyEntryTarget{}, nil, errPluginHostDenied
		}
		chains, err := storage.CanonicalPluginPolicyChains(instance.PolicyChainsJSON)
		if err != nil || len(chains) > 1 {
			return sdk.PolicyEntryTarget{}, nil, errPluginHostInvalid
		}
		resolved := sdk.PolicyEntryTarget{NodeID: entry.NodeID, Kind: entry.Kind, ID: instance.ID, Token: storage.ManagedPolicyEntryToken(instance.IncarnationID, entry.NodeID, entry.Kind)}
		if len(chains) == 1 {
			return resolved, &storage.PolicyRef{ID: chains[0]}, nil
		}
		return resolved, nil, nil
	}
	return sdk.PolicyEntryTarget{}, nil, errPluginHostDenied
}

func policyEntryResolver(ctx context.Context, tx *storage.GormStore, owner consumptionOwner, node string, target *sdk.PolicyEntryTarget) (*storage.PolicyEntryResolver, error) {
	catalog, err := tx.LoadAgentPluginPolicies(ctx, node)
	if err != nil {
		return nil, err
	}
	// Editing an inactive IP rule must remain possible. Test ownership
	// against the desired chain without activating it in the Agent snapshot.
	if storage.IsIntegratedWAF(owner.packageRow.SourceKind, owner.manifest) {
		for i := range catalog {
			for j := range catalog[i].Stages {
				stage := &catalog[i].Stages[j]
				if stage.InstanceID == owner.instance.ID && stage.Kind == "ip" {
					stage.Disabled = false
				}
			}
		}
	}
	return tx.NewPolicyEntryResolver(ctx, node, catalog, target)
}

func policyEntryStageAuthorized(ctx context.Context, tx *storage.GormStore, owner consumptionOwner, entry sdk.PolicyEntryTarget, original *storage.PolicyRef) (bool, error) {
	resolver, err := policyEntryResolver(ctx, tx, owner, entry.NodeID, &entry)
	if err != nil {
		return false, err
	}
	ok, _, err := resolver.Resolve(ctx, entry, original, sdk.PolicyStageIdentity{Kind: owner.policyKind(), PolicyID: owner.instance.ID})
	return ok, err
}

type policyEntryInfo struct {
	binding  string
	override storage.PluginPolicyEntryModeRow
}

func policyEntryTargets(ctx context.Context, tx *storage.GormStore, owner consumptionOwner, page *policyEntryPage) ([]sdk.PolicyEntryTarget, error) {
	rows, err := tx.ListPolicyEntryRules(ctx, owner.targets)
	if err != nil {
		return nil, err
	}
	type candidate struct {
		entry    sdk.PolicyEntryTarget
		raw      string
		index    int
		revision int
	}
	candidates := make([]candidate, 0, len(rows.HTTPRules)+len(rows.L4Rules))
	for i, row := range rows.HTTPRules {
		candidates = append(candidates, candidate{index: i, entry: sdk.PolicyEntryTarget{NodeID: row.AgentID, Kind: sdk.PolicyEntryHTTP, ID: strconv.Itoa(row.ID), Token: row.EntryToken}, raw: row.PolicyRefJSON, revision: row.Revision})
	}
	for i, row := range rows.L4Rules {
		kind := sdk.PolicyEntryTCP
		if row.Protocol == "udp" {
			kind = sdk.PolicyEntryUDP
		}
		candidates = append(candidates, candidate{index: i, entry: sdk.PolicyEntryTarget{NodeID: row.AgentID, Kind: kind, ID: strconv.Itoa(row.ID), Token: row.EntryToken}, raw: row.PolicyRefJSON, revision: row.Revision})
	}
	installed, err := tx.ListInstalledPlugins(ctx)
	if err != nil {
		return nil, err
	}
	for _, plugin := range installed {
		if plugin.DesiredLifecycle != "enabled" {
			continue
		}
		instances, err := tx.ListPluginInstances(ctx, plugin.PluginID)
		if err != nil {
			return nil, err
		}
		for _, instance := range instances {
			if !instance.DesiredEnabled || instance.ResourceGroupID != owner.instance.ResourceGroupID {
				continue
			}
			var targets []string
			if json.Unmarshal([]byte(instance.TargetJSON), &targets) != nil {
				continue
			}
			for _, nodeID := range targets {
				if !slices.Contains(owner.targets, nodeID) {
					continue
				}
				for _, kind := range []string{sdk.PolicyEntryManagedTCP, sdk.PolicyEntryManagedUDP} {
					candidates = append(candidates, candidate{entry: sdk.PolicyEntryTarget{NodeID: nodeID, Kind: kind, ID: instance.ID, Token: storage.ManagedPolicyEntryToken(instance.IncarnationID, nodeID, kind)}})
				}
			}
		}
	}
	sort.Slice(candidates, func(i, j int) bool {
		left, right := candidates[i].entry, candidates[j].entry
		if left.NodeID != right.NodeID {
			return left.NodeID < right.NodeID
		}
		if left.Kind != right.Kind {
			return left.Kind < right.Kind
		}
		return left.ID < right.ID
	})
	entries := make([]sdk.PolicyEntryTarget, 0, min(len(candidates), sdk.PolicyControlListMaxEntries))
	// Entries are ordered by node, so only one verified catalog is retained.
	var resolver *storage.PolicyEntryResolver
	var lastNode string
	stage := sdk.PolicyStageIdentity{Kind: owner.policyKind(), PolicyID: owner.instance.ID}
	for _, candidate := range candidates {
		if len(entries) >= sdk.PolicyControlListMaxEntries && page == nil {
			break
		}
		entry := candidate.entry
		if entry.Token == "" || (page != nil && !page.includes(entry)) {
			continue
		}
		if page != nil {
			visible, err := page.visible(ctx, entry)
			if err != nil {
				return nil, err
			}
			if !visible {
				continue
			}
		}
		var original *storage.PolicyRef
		info := policyEntryInfo{}
		if entry.Kind == sdk.PolicyEntryManagedTCP || entry.Kind == sdk.PolicyEntryManagedUDP {
			entry, original, err = policyEntryOriginal(ctx, tx, entry)
			if errors.Is(err, errPluginHostDenied) {
				continue
			}
			if err != nil {
				return nil, err
			}
		} else {
			original = parseRulePolicyRef(candidate.raw)
			info.binding = "rule:" + strconv.Itoa(max(candidate.revision, 0))
		}
		if resolver == nil || entry.NodeID != lastNode {
			resolver, err = policyEntryResolver(ctx, tx, owner, entry.NodeID, nil)
			if err != nil {
				return nil, err
			}
			lastNode = entry.NodeID
		}
		authorized, override, err := resolver.Resolve(ctx, entry, original, stage)
		if err != nil {
			return nil, err
		}
		if authorized {
			if page != nil && len(entries) == sdk.PolicyControlListMaxEntries {
				page.more = true
				break
			}
			entries = append(entries, entry)
			if page != nil {
				page.labels[entry] = entryOptionLabel(rows, entry.Kind, candidate.index)
			}
			if owner.listing != nil {
				info.override = override
				owner.listing[entry] = info
			}
		}
	}
	return entries, nil
}

func (m *PluginCapabilityManager) managePolicyControl(ctx context.Context, c pluginhost.Candidate, call sdk.HostRuntimeCall, request sdk.PolicyControlRequest) (sdk.PolicyControlResponse, error) {
	store, ok := m.store.(*storage.GormStore)
	if !ok || m.plugins == nil {
		return sdk.PolicyControlResponse{}, errPluginHostUnavailable
	}
	id := request.InstanceID
	if id == "" {
		id = c.InstanceID
	}
	// Reads have no operation ID and no replay record. Revalidate both the
	// caller and the resolved target under the same transaction as the read.
	if request.Action == sdk.PolicyControlInspect || request.Action == sdk.PolicyControlListEntries {
		var response sdk.PolicyControlResponse
		err := store.PluginReadTransaction(ctx, func(tx *storage.GormStore) error {
			authority, owner, err := m.policyAuthority(ctx, tx, c, request, false)
			if err != nil {
				return err
			}
			response, err = m.policyResponse(ctx, tx, owner, request, authority)
			return err
		})
		return response, err
	}
	key := pluginHostOperationKey(c, request.OperationID)
	unlock := m.lockOperation("consumption:" + key)
	defer unlock()
	digest := consumptionRequestDigest(call)
	var response sdk.PolicyControlResponse
	var targets []string
	replayed := false
	err := store.SecurityTransaction(ctx, func(tx *storage.GormStore) error {
		row, found, err := tx.GetPluginConsumptionOperation(ctx, key)
		if err != nil {
			return err
		}
		if found && (row.Kind != call.Operation || row.RequestDigest != digest || row.ResourceGroupID != c.ResourceGroupID) {
			return errPluginHostDenied
		}
		authority, owner, err := m.policyAuthority(ctx, tx, c, request, found)
		if err != nil {
			return err
		}
		if found {
			if json.Unmarshal([]byte(row.ResponseJSON), &response) != nil {
				return errPluginHostInvalid
			}
			replayed = true
			return sdk.ValidatePolicyControlResponseAuthority(request, response, authority)
		}
		targets = owner.targets
		if request.Entry != nil {
			targets = []string{request.Entry.NodeID}
		}
		return nil
	})
	if err != nil || replayed {
		return response, err
	}
	mutation := func(ctx context.Context, tx *storage.GormStore, _ map[string]int64) error {
		authority, owner, err := m.policyAuthority(ctx, tx, c, request, false)
		if err != nil {
			return err
		}
		actual := owner.targets
		if request.Entry != nil {
			actual = []string{request.Entry.NodeID}
		}
		if !slices.Equal(actual, targets) {
			return storage.ErrPluginConflict
		}
		config, err := m.consumptionConfig(ctx, tx, owner, request.Config)
		if err != nil {
			return err
		}
		if request.Action == sdk.PolicyControlReplaceInstance {
			if err := m.validateDefaultModeChange(ctx, tx, owner, request.Mode); err != nil {
				return err
			}
		}
		if err := tx.UpdatePluginConsumptionInstance(ctx, id, *request.ExpectedInstanceVersion, config); err != nil {
			return err
		}
		row := owner.settings
		row.Revision++
		if request.Action == sdk.PolicyControlReplaceInstance {
			row.DefaultMode = string(request.Mode)
		} else {
			entry := authority.Entry
			if err := tx.PutPluginPolicyEntryMode(ctx, storage.PluginPolicyEntryModeRow{InstanceID: id, NodeID: entry.NodeID, Kind: entry.Kind, EntryID: entry.ID, EntryToken: entry.Token, Mode: string(request.Mode), OverlayJSON: string(request.Overlay)}, request.Action == sdk.PolicyControlResetEntry); err != nil {
				return err
			}
		}
		return tx.PutPluginPolicySettings(ctx, row)
	}
	beforeCommit := func(ctx context.Context, tx *storage.GormStore) error {
		authority, owner, err := m.policyAuthority(ctx, tx, c, request, true)
		if err != nil {
			return err
		}
		response, err = m.policyResponse(ctx, tx, owner, request, authority)
		if err != nil {
			return err
		}
		data, _ := json.Marshal(response)
		encodedTargets, _ := json.Marshal(targets)
		return tx.PutPluginConsumptionOperation(ctx, storage.PluginConsumptionOperationRow{ID: key, Kind: call.Operation, RequestDigest: digest, ResponseJSON: string(data), TargetsJSON: string(encodedTargets), ResourceGroupID: c.ResourceGroupID})
	}
	if len(targets) == 0 {
		err = store.SecurityTransaction(ctx, func(tx *storage.GormStore) error {
			if err := mutation(ctx, tx, nil); err != nil {
				return err
			}
			return beforeCommit(ctx, tx)
		})
	} else {
		executor := newMutationExecutor(m.plugins.cfg, store)
		_, err = executor.Execute(ctx, revision.MutationRequest{OperationID: "consumption-" + key, Kind: "policy.control", ForceRevision: true, Request: request, Targets: configMutationTargets(m.plugins.cfg, targets, nil), ResourceState: consumptionResourceState(id), Mutate: mutation, BeforeCommit: beforeCommit})
	}
	return response, err
}

func (m *PluginCapabilityManager) policyResponse(ctx context.Context, tx *storage.GormStore, owner consumptionOwner, request sdk.PolicyControlRequest, authority sdk.PolicyControlAuthority) (sdk.PolicyControlResponse, error) {
	settings, err := tx.PolicySettingsSnapshot(ctx, owner.instance, owner.handling, request.Entry)
	if err != nil {
		return sdk.PolicyControlResponse{}, err
	}
	response := sdk.PolicyControlResponse{OperationID: request.OperationID, InstanceID: owner.instance.ID, Stage: sdk.PolicyStageIdentity{Kind: owner.policyKind(), PolicyID: owner.instance.ID}, Entry: request.Entry, Desired: settings}
	if request.Action == sdk.PolicyControlListEntries {
		response.Entries = make([]sdk.PolicyEntrySnapshot, 0, len(authority.Entries))
		var current *policyNodeStatusIndex
		for _, entry := range authority.Entries {
			info, found := owner.listing[entry]
			if !found {
				return sdk.PolicyControlResponse{}, errPluginHostDenied
			}
			desired := settings
			override := info.override
			if override.Mode != "" {
				mode := sdk.PolicyMode(override.Mode)
				desired.Settings.EntryMode = &mode
			}
			if err := desired.Validate(); err != nil {
				return sdk.PolicyControlResponse{}, err
			}
			if current == nil || current.node != entry.NodeID {
				current, err = readPolicyNodeStatus(ctx, tx, entry.NodeID, response.Stage)
				if err != nil {
					return sdk.PolicyControlResponse{}, err
				}
			}
			node, err := current.status(ctx, tx, entry, info.binding, desired)
			if err != nil {
				return sdk.PolicyControlResponse{}, err
			}
			snapshot := sdk.PolicyEntrySnapshot{Entry: entry, Desired: desired, Node: node}
			if override.OverlayJSON != "" {
				snapshot.Overlay = json.RawMessage(override.OverlayJSON)
			}
			response.Entries = append(response.Entries, snapshot)
		}
		return response, sdk.ValidatePolicyControlResponseAuthority(request, response, authority)
	}
	if request.Entry != nil && request.Entry.Token != "" {
		override, found, err := tx.GetPluginPolicyEntryMode(ctx, owner.instance.ID, *authority.Entry)
		if err != nil {
			return sdk.PolicyControlResponse{}, err
		}
		if found && override.OverlayJSON != "" {
			response.Overlay = json.RawMessage(override.OverlayJSON)
		}
	}
	if request.Action == sdk.PolicyControlInspect && request.Entry != nil {
		response.Node, err = policyEntryNodeStatus(ctx, tx, *authority.Entry, response.Stage, response.Desired)
		if err != nil {
			return response, err
		}
	}
	return response, sdk.ValidatePolicyControlResponseAuthority(request, response, authority)
}
