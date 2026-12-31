package service

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"strings"

	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/marketplace"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/pluginhost"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/plugins"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

type pluginMarketplaceSnapshotStore interface {
	ListMarketplaceSources(context.Context) ([]marketplace.Source, error)
	CurrentMarketplaceCatalog(context.Context, string) (marketplace.Source, marketplace.Snapshot, bool, error)
}

type marketplaceUpdateCandidate struct {
	Version     string
	SourceID    string
	SourceKind  string
	Digest      string
	Name        string
	Description string
}

type cachedMarketplaceCatalog struct {
	source          marketplace.Source
	entriesByPlugin map[string][]marketplaceUpdateCandidate
}

type cachedMarketplaceState struct {
	knownSourceIDs       map[string]struct{}
	hasOfficial          bool
	officialCatalogReady bool
	officialLastError    string
	catalogs             []cachedMarketplaceCatalog
}

func (s *PluginService) scopedRead(ctx context.Context, read func(*PluginService) error) error {
	transactions, ok := s.store.(interface {
		PluginReadTransaction(context.Context, func(*storage.GormStore) error) error
	})
	if !ok {
		return errors.New("stable scoped plugin read is unavailable")
	}
	return transactions.PluginReadTransaction(ctx, func(store *storage.GormStore) error {
		scoped := *s
		scoped.store = store
		return read(&scoped)
	})
}

func (s *PluginService) ListForActor(ctx context.Context, actor authz.Actor) ([]PluginSummary, error) {
	projections, err := s.ListProjectionsForActor(ctx, actor)
	if err != nil {
		return nil, err
	}
	result := make([]PluginSummary, 0, len(projections))
	for _, projection := range projections {
		result = append(result, projection.Plugin)
	}
	return result, nil
}

func (s *PluginService) ListProjectionsForActor(ctx context.Context, actor authz.Actor) ([]PluginListProjection, error) {
	if !actor.Has(authz.PermissionResourceRead) && !actor.Has(authz.PermissionSystemAdmin) {
		return nil, authz.ErrForbidden
	}
	var result []PluginListProjection
	err := s.scopedRead(ctx, func(scoped *PluginService) error {
		isAdmin := actor.Has(authz.PermissionSystemAdmin) || actor.Bootstrap
		rows, err := scoped.store.ListInstalledPlugins(ctx)
		if err != nil {
			return err
		}
		marketState := scoped.loadCachedMarketplaceCatalogs(ctx)
		var inventory *pluginAgentInventory
		result = make([]PluginListProjection, 0, len(rows))
		for _, row := range rows {
			packageRow, found, err := scoped.storedPackage(ctx, row.ActivePackageIdentity, row.ActivePackageDigest)
			if err != nil {
				return err
			}
			if !found {
				return errors.New("active plugin package is unavailable")
			}
			instances, err := scoped.store.ListPluginInstances(ctx, row.PluginID)
			if err != nil {
				return err
			}
			visibleInstances := instances
			if !isAdmin {
				visibleInstances = make([]storage.PluginInstanceRow, 0, len(instances))
				for _, instance := range instances {
					if actor.CanAccessGroup(instance.ResourceGroupID) {
						visibleInstances = append(visibleInstances, instance)
					}
				}
				if len(visibleInstances) == 0 {
					continue
				}
			}
			summary, err := scoped.pluginSummaryProjection(ctx, row)
			if err != nil {
				return err
			}
			summary.ActiveVersion = packageRow.Version
			var manifest plugins.Manifest
			if err := json.Unmarshal([]byte(packageRow.ManifestJSON), &manifest); err != nil {
				return ErrPluginReadProjection
			}
			listSummary := &PluginListSummary{
				Name:            strings.TrimSpace(manifest.Name),
				Description:     strings.TrimSpace(manifest.Description),
				HasHTTPBackend:  pluginManifestHasHTTPBackend(manifest),
				UIRouteID:       pluginManifestUIRouteID(row.PluginID, manifest),
				InstanceCount:   len(visibleInstances),
				AvailableUpdate: resolvePluginAvailableUpdateFromCatalogs(summary, marketState),
			}
			var agentStatuses []PluginAgentStatus
			hasAgents := pluginHasAgentExecutionFace(manifest.Runtime)
			if hasAgents && len(visibleInstances) > 0 {
				operations, err := scoped.store.ListPluginOperations(ctx, row.PluginID)
				if err != nil {
					return err
				}
				if inventory == nil {
					inventory, err = scoped.pluginAgentInventory(ctx)
					if err != nil {
						return err
					}
				}
				agentStatuses, err = scoped.pluginAgentStatusesWithInventory(ctx, row, visibleInstances, operations, inventory)
				if err != nil {
					return err
				}
			}
			if hasAgents {
				var ready int
				listSummary.TargetAgentCount, listSummary.AbnormalAgentCount, ready = summarizePluginAgentCounts(agentStatuses)
				listSummary.ReadyAgentCount = &ready
			}
			var instanceRefs []PluginInstanceDetail
			if len(visibleInstances) > 0 {
				instanceRefs, err = scoped.pluginInstanceEntryRefs(ctx, visibleInstances)
				if err != nil {
					return err
				}
			}
			summary.Summary = listSummary
			result = append(result, PluginListProjection{
				Plugin:        summary,
				Instances:     instanceRefs,
				AgentStatuses: agentStatuses,
			})
		}
		return nil
	})
	return result, err
}

func (s *PluginService) pluginInstanceEntryRefs(ctx context.Context, rows []storage.PluginInstanceRow) ([]PluginInstanceDetail, error) {
	result := make([]PluginInstanceDetail, 0, len(rows))
	for _, row := range rows {
		targets, err := pluginExplicitTargetIDs(json.RawMessage(row.TargetJSON))
		if err != nil {
			return nil, ErrPluginReadProjection
		}
		bindings, err := storage.CanonicalPluginInstanceBindings(row.BindingsJSON)
		if err != nil {
			return nil, ErrPluginReadProjection
		}
		detail := PluginInstanceDetail{
			ID:              row.ID,
			PluginID:        row.PluginID,
			ResourceGroupID: row.ResourceGroupID,
			Targets:         targets,
			Bindings:        bindings,
			DesiredEnabled:  row.DesiredEnabled,
			CurrentState:    row.CurrentState,
		}
		if strings.TrimSpace(row.PendingTargetJSON) != "" || strings.TrimSpace(row.PendingResourceGroupID) != "" {
			detail.PendingTargets, err = pluginExplicitTargetIDs(json.RawMessage(row.PendingTargetJSON))
			if err != nil {
				return nil, ErrPluginReadProjection
			}
		}
		result = append(result, detail)
	}
	return s.overlayPublishedHTTPRuleBindings(ctx, result)
}

func pluginManifestHasHTTPBackend(manifest plugins.Manifest) bool {
	for _, provider := range manifest.HTTPBackendProviders {
		if strings.TrimSpace(provider.ID) != "" {
			return true
		}
	}
	return false
}

func pluginManifestUIRouteID(pluginID string, manifest plugins.Manifest) string {
	if hasPluginExtension(manifest.ExtensionPoints, pluginsdk.ExtensionUIRoute) {
		return pluginhost.ResolveUIRouteID(pluginID, manifest.UIRouteID)
	}
	return strings.TrimSpace(manifest.UIRouteID)
}

func summarizePluginAgentCounts(statuses []PluginAgentStatus) (targets, abnormal, ready int) {
	// Match the node view: pending replaces active for the same instance and
	// agent, but a failure in any other instance still affects this agent.
	type target struct{ instanceID, agentID string }
	visible := make(map[target]int, len(statuses))
	for i := range statuses {
		key := target{strings.TrimSpace(statuses[i].InstanceID), strings.TrimSpace(statuses[i].AgentID)}
		if key.agentID == "" {
			continue
		}
		if prev, found := visible[key]; found && strings.EqualFold(strings.TrimSpace(statuses[prev].TargetScope), "pending") &&
			!strings.EqualFold(strings.TrimSpace(statuses[i].TargetScope), "pending") {
			continue
		}
		visible[key] = i
	}
	type nodeState struct{ failed, waiting bool }
	nodes := make(map[string]nodeState, len(visible))
	for key, i := range visible {
		status := &statuses[i]
		node := nodes[key.agentID]
		node.failed = node.failed || pluginListTargetFailed(status)
		node.waiting = node.waiting || !pluginListTargetReady(status)
		nodes[key.agentID] = node
	}
	for _, node := range nodes {
		if node.failed {
			abnormal++
		} else if !node.waiting {
			ready++
		}
	}
	return len(nodes), abnormal, ready
}

// Once failures have been excluded, an instance still needs a current
// revision and a positive execution state. A missing report or an
// in-progress operation does not count as ready.
func pluginListTargetReady(status *PluginAgentStatus) bool {
	if status.ConnectionStatus != "" && status.ConnectionStatus != "online" {
		return false
	}
	if max(int64(status.DesiredRevision), status.TargetRevision) > int64(status.CurrentRevision) {
		return false
	}
	state := strings.TrimSpace(status.RuntimeState)
	if state == "" {
		state = strings.TrimSpace(status.CurrentState)
	}
	switch strings.ToLower(state) {
	case "ready", "applied", "active":
		return true
	default:
		return false
	}
}

func pluginListTargetFailed(status *PluginAgentStatus) bool {
	if !status.Available || status.ConnectionStatus == "offline" {
		return true
	}
	failed := func(state string) bool {
		state = strings.ToLower(strings.TrimSpace(state))
		return state == "offline" || state == "degraded" || strings.Contains(state, "fail") ||
			strings.Contains(state, "error") || strings.Contains(state, "crash")
	}
	// Operation and instance states can be shared by healthy and failed agents.
	if runtime := strings.TrimSpace(status.RuntimeState); runtime != "" {
		return failed(runtime)
	}
	return failed(status.LastApplyStatus) || failed(status.OperationStatus) || failed(status.CurrentState)
}

func pluginAgentStatusAbnormal(status PluginAgentStatus) bool {
	if !status.Available || status.ConnectionStatus == "offline" {
		return true
	}
	if runtimeState := strings.TrimSpace(status.RuntimeState); runtimeState != "" {
		return isAbnormalPluginAgentState(runtimeState)
	}
	return isAbnormalPluginAgentState(status.CurrentState)
}

func isAbnormalPluginAgentState(state string) bool {
	switch strings.ToLower(strings.TrimSpace(state)) {
	case "failed", "degraded", "crashed":
		return true
	default:
		return false
	}
}

func (s *PluginService) loadCachedMarketplaceCatalogs(ctx context.Context) cachedMarketplaceState {
	state := cachedMarketplaceState{
		knownSourceIDs: make(map[string]struct{}),
	}
	if s == nil || s.store == nil {
		return state
	}
	marketStore, ok := s.store.(pluginMarketplaceSnapshotStore)
	if !ok {
		return state
	}
	sources, err := marketStore.ListMarketplaceSources(ctx)
	if err != nil || len(sources) == 0 {
		return state
	}
	sort.Slice(sources, func(i, j int) bool {
		return sources[i].ID < sources[j].ID
	})
	state.catalogs = make([]cachedMarketplaceCatalog, 0, len(sources))
	for _, source := range sources {
		if source.Deleting {
			continue
		}
		state.knownSourceIDs[source.ID] = struct{}{}
		if source.Kind == marketplace.SourceKindOfficial && source.ID == marketplace.OfficialSourceID {
			state.hasOfficial = true
			if lastErr := strings.TrimSpace(source.LastError); lastErr != "" {
				state.officialLastError = lastErr
			}
		}
		if strings.TrimSpace(source.CurrentSnapshot) == "" {
			continue
		}
		currentSource, snapshot, found, err := marketStore.CurrentMarketplaceCatalog(ctx, source.ID)
		if err != nil || !found || currentSource.Deleting {
			continue
		}
		if currentSource.Kind == marketplace.SourceKindOfficial && currentSource.ID == marketplace.OfficialSourceID {
			state.officialCatalogReady = true
		}
		entriesByPlugin := make(map[string][]marketplaceUpdateCandidate)
		for _, entry := range snapshot.Entries {
			pluginID := strings.TrimSpace(entry.ID)
			if pluginID == "" {
				continue
			}
			entriesByPlugin[pluginID] = append(entriesByPlugin[pluginID], marketplaceUpdateCandidate{
				Version:     strings.TrimSpace(entry.Version),
				SourceID:    currentSource.ID,
				SourceKind:  currentSource.Kind,
				Digest:      strings.ToLower(strings.TrimSpace(entry.PackageSHA256)),
				Name:        strings.TrimSpace(entry.Name),
				Description: strings.TrimSpace(entry.Description),
			})
		}
		if snapshot.DirectPlugin != nil {
			pluginID := strings.TrimSpace(snapshot.DirectPlugin.ID)
			if pluginID != "" {
				entriesByPlugin[pluginID] = append(entriesByPlugin[pluginID], marketplaceUpdateCandidate{
					Version:     strings.TrimSpace(snapshot.DirectPlugin.Version),
					SourceID:    currentSource.ID,
					SourceKind:  currentSource.Kind,
					Digest:      strings.ToLower(strings.TrimSpace(snapshot.DirectPlugin.PackageSHA256)),
					Name:        strings.TrimSpace(snapshot.DirectPlugin.Name),
					Description: strings.TrimSpace(snapshot.DirectPlugin.Description),
				})
			}
		}
		if len(entriesByPlugin) == 0 {
			continue
		}
		state.catalogs = append(state.catalogs, cachedMarketplaceCatalog{
			source:          currentSource,
			entriesByPlugin: entriesByPlugin,
		})
	}
	return state
}

func (s *PluginService) resolvePluginAvailableUpdate(ctx context.Context, summary PluginSummary, state *cachedMarketplaceState) *PluginUpdateSummary {
	if state == nil {
		loaded := s.loadCachedMarketplaceCatalogs(ctx)
		state = &loaded
	}
	return resolvePluginAvailableUpdateFromCatalogs(summary, *state)
}

func resolvePluginAvailableUpdateFromCatalogs(summary PluginSummary, state cachedMarketplaceState) *PluginUpdateSummary {
	pluginID := strings.TrimSpace(summary.PluginID)
	if pluginID == "" || len(state.catalogs) == 0 {
		return nil
	}
	var matched []marketplaceUpdateCandidate
	activeSourceID := strings.TrimSpace(summary.ActiveSourceID)
	if activeSourceID != "" {
		activeCatalogReady := false
		for _, catalog := range state.catalogs {
			if catalog.source.ID == activeSourceID {
				activeCatalogReady = true
				if candidates := catalog.entriesByPlugin[pluginID]; len(candidates) > 0 {
					matched = candidates
				}
				break
			}
		}
		if len(matched) == 0 && !activeCatalogReady {
			if _, exists := state.knownSourceIDs[activeSourceID]; exists {
				// Active source still exists but has no fresh snapshot right now;
				// do not fall back to another (potentially untrusted) source.
				return nil
			}
		}
	}
	if len(matched) == 0 {
		officialCatalogReady := false
		for _, catalog := range state.catalogs {
			if catalog.source.Kind == marketplace.SourceKindOfficial || catalog.source.ID == marketplace.OfficialSourceID {
				officialCatalogReady = true
				if candidates := catalog.entriesByPlugin[pluginID]; len(candidates) > 0 {
					matched = candidates
					break
				}
			}
		}
		if len(matched) == 0 && summary.ActiveSourceKind == marketplace.SourceKindOfficial && state.hasOfficial && !officialCatalogReady {
			return nil
		}
	}
	if len(matched) == 0 {
		if summary.ActiveSourceKind == marketplace.SourceKindOfficial && state.hasOfficial {
			return nil
		}
		for _, catalog := range state.catalogs {
			if candidates := catalog.entriesByPlugin[pluginID]; len(candidates) > 0 {
				matched = append(matched, candidates...)
			}
		}
	}
	if len(matched) == 0 {
		return nil
	}
	best := selectBestMarketplaceCandidate(summary, matched)
	if !pluginCandidateIsUpgrade(summary, best) {
		return nil
	}
	return &PluginUpdateSummary{
		Version:    best.Version,
		SourceID:   best.SourceID,
		SourceKind: best.SourceKind,
		Digest:     best.Digest,
	}
}

func selectBestMarketplaceCandidate(summary PluginSummary, candidates []marketplaceUpdateCandidate) marketplaceUpdateCandidate {
	best := candidates[0]
	for _, candidate := range candidates[1:] {
		if marketplaceCandidatePreferred(summary, candidate, best) {
			best = candidate
		}
	}
	return best
}

func marketplaceCandidatePreferred(summary PluginSummary, candidate, current marketplaceUpdateCandidate) bool {
	candSemver, candOK := parsePluginSemver(candidate.Version)
	currSemver, currOK := parsePluginSemver(current.Version)
	if candOK && currOK {
		cmp := comparePluginSemver(candSemver, currSemver)
		if cmp != 0 {
			return cmp > 0
		}
		installedDigest := strings.ToLower(strings.TrimSpace(summary.ActivePackageDigest))
		if installedDigest != "" {
			candDiff := candidate.Digest != "" && candidate.Digest != installedDigest
			currDiff := current.Digest != "" && current.Digest != installedDigest
			if candDiff != currDiff {
				return candDiff
			}
		}
		return false
	}
	if candOK != currOK {
		return candOK
	}
	return false
}

func pluginCandidateIsUpgrade(summary PluginSummary, candidate marketplaceUpdateCandidate) bool {
	installedVersion := strings.TrimSpace(summary.ActiveVersion)
	installedDigest := strings.ToLower(strings.TrimSpace(summary.ActivePackageDigest))
	installedSourceID := strings.TrimSpace(summary.ActiveSourceID)
	marketVersion := strings.TrimSpace(candidate.Version)
	marketDigest := strings.ToLower(strings.TrimSpace(candidate.Digest))
	marketSourceID := strings.TrimSpace(candidate.SourceID)
	sameSource := installedSourceID != "" && installedSourceID == marketSourceID

	if marketVersion == "" && marketDigest == "" {
		return false
	}
	if installedVersion == marketVersion && installedDigest != "" && marketDigest != "" && installedDigest == marketDigest {
		return false
	}
	installedSemver, installedOK := parsePluginSemver(installedVersion)
	marketSemver, marketOK := parsePluginSemver(marketVersion)
	if installedOK && marketOK {
		cmp := comparePluginSemver(marketSemver, installedSemver)
		if cmp > 0 {
			return true
		}
		if cmp < 0 {
			return false
		}
		return sameSource && installedDigest != "" && marketDigest != "" && installedDigest != marketDigest
	}
	if installedVersion != "" && marketVersion != "" {
		if installedVersion != marketVersion {
			return true
		}
		return sameSource && installedDigest != "" && marketDigest != "" && installedDigest != marketDigest
	}
	return installedDigest != "" && marketDigest != "" && installedDigest != marketDigest
}

var pluginSemverPattern = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$`)

type pluginSemver struct {
	core       [3]string
	prerelease []string
}

func parsePluginSemver(raw string) (pluginSemver, bool) {
	value := strings.TrimSpace(raw)
	if value == "" || value != raw {
		return pluginSemver{}, false
	}
	if strings.HasPrefix(value, "v") && len(value) > 1 {
		value = value[1:]
	}
	match := pluginSemverPattern.FindStringSubmatch(value)
	if match == nil {
		return pluginSemver{}, false
	}
	var result pluginSemver
	for index := range result.core {
		result.core[index] = match[index+1]
	}
	trimmed := value
	if plus := strings.IndexByte(trimmed, '+'); plus >= 0 {
		for _, identifier := range strings.Split(trimmed[plus+1:], ".") {
			if identifier == "" {
				return pluginSemver{}, false
			}
		}
		trimmed = trimmed[:plus]
	}
	if dash := strings.IndexByte(trimmed, '-'); dash >= 0 {
		result.prerelease = strings.Split(trimmed[dash+1:], ".")
		for _, identifier := range result.prerelease {
			if identifier == "" || (isPluginSemverDigits(identifier) && len(identifier) > 1 && identifier[0] == '0') {
				return pluginSemver{}, false
			}
		}
	}
	return result, true
}

func comparePluginSemver(a, b pluginSemver) int {
	for i := range a.core {
		if len(a.core[i]) < len(b.core[i]) || (len(a.core[i]) == len(b.core[i]) && a.core[i] < b.core[i]) {
			return -1
		}
		if len(a.core[i]) > len(b.core[i]) || (len(a.core[i]) == len(b.core[i]) && a.core[i] > b.core[i]) {
			return 1
		}
	}
	if len(a.prerelease) == 0 && len(b.prerelease) == 0 {
		return 0
	}
	if len(a.prerelease) == 0 {
		return 1
	}
	if len(b.prerelease) == 0 {
		return -1
	}
	for index := 0; index < len(a.prerelease) && index < len(b.prerelease); index++ {
		left, right := a.prerelease[index], b.prerelease[index]
		if left == right {
			continue
		}
		leftNumeric, rightNumeric := isPluginSemverDigits(left), isPluginSemverDigits(right)
		if leftNumeric && rightNumeric {
			if len(left) < len(right) {
				return -1
			}
			if len(left) > len(right) {
				return 1
			}
			if left < right {
				return -1
			}
			return 1
		}
		if leftNumeric {
			return -1
		}
		if rightNumeric {
			return 1
		}
		if left < right {
			return -1
		}
		return 1
	}
	if len(a.prerelease) < len(b.prerelease) {
		return -1
	}
	if len(a.prerelease) > len(b.prerelease) {
		return 1
	}
	return 0
}

func isPluginSemverDigits(value string) bool {
	if value == "" {
		return false
	}
	for _, char := range value {
		if char < '0' || char > '9' {
			return false
		}
	}
	return true
}

func (s *PluginService) DetailForActor(ctx context.Context, pluginID string, actor authz.Actor) (PluginDetail, error) {
	if !actor.Has(authz.PermissionResourceRead) && !actor.Has(authz.PermissionSystemAdmin) {
		return PluginDetail{}, authz.ErrForbidden
	}
	var result PluginDetail
	err := s.scopedRead(ctx, func(scoped *PluginService) error {
		if actor.Has(authz.PermissionSystemAdmin) || actor.Bootstrap {
			var err error
			result, err = scoped.Detail(ctx, pluginID)
			return err
		}
		visible := make(map[string]struct{})
		rows, err := scoped.store.ListPluginInstances(ctx, pluginID)
		if err != nil {
			return err
		}
		for _, instance := range rows {
			if actor.CanAccessGroup(instance.ResourceGroupID) {
				visible[instance.ID] = struct{}{}
			}
		}
		if len(visible) == 0 {
			return authz.ErrForbidden
		}
		detail, err := scoped.Detail(ctx, pluginID)
		if err != nil {
			return err
		}
		instances := make([]PluginInstanceDetail, 0, len(visible))
		for _, instance := range detail.Instances {
			if _, ok := visible[instance.ID]; ok {
				instances = append(instances, instance)
			}
		}
		statuses := make([]PluginAgentStatus, 0, len(detail.AgentStatuses))
		for _, status := range detail.AgentStatuses {
			if _, ok := visible[status.InstanceID]; ok {
				statuses = append(statuses, status)
			}
		}
		detail.Instances, detail.AgentStatuses = instances, statuses
		result = detail
		return nil
	})
	return result, err
}

func (s *PluginService) OperationsForActor(ctx context.Context, pluginID string, actor authz.Actor) ([]PluginOperationDetail, error) {
	if !actor.Has(authz.PermissionResourceRead) && !actor.Has(authz.PermissionSystemAdmin) {
		return nil, authz.ErrForbidden
	}
	var result []PluginOperationDetail
	err := s.scopedRead(ctx, func(scoped *PluginService) error {
		operations, err := scoped.Operations(ctx, pluginID)
		if err != nil {
			return err
		}
		if actor.Has(authz.PermissionSystemAdmin) || actor.Bootstrap {
			result = operations
			return nil
		}
		result = make([]PluginOperationDetail, 0, len(operations))
		for _, operation := range operations {
			visibleScopes, filteredResults, err := pluginScopedOperationAgentResults(operation.AgentResults, operation.Scopes, actor)
			if err != nil {
				return err
			}
			if len(visibleScopes) == 0 {
				continue
			}
			operation.Scopes = visibleScopes
			operation.InstanceID, operation.ResourceGroupID = "", ""
			operation.ActorID, operation.SessionID, operation.CorrelationID = "", "", ""
			operation.AgentResults = filteredResults
			result = append(result, operation)
		}
		return nil
	})
	if err == nil && len(result) == 0 && !actor.Has(authz.PermissionSystemAdmin) && !actor.Bootstrap {
		return nil, authz.ErrForbidden
	}
	return result, err
}

func pluginScopedOperationAgentResults(raw json.RawMessage, scopes []PluginOperationScopeDetail, actor authz.Actor) ([]PluginOperationScopeDetail, json.RawMessage, error) {
	visibleScopes := make([]PluginOperationScopeDetail, 0, len(scopes))
	allScopes := make(map[string]PluginOperationScopeDetail, len(scopes))
	visibleInstances := make(map[string]struct{}, len(scopes))
	for _, scope := range scopes {
		if scope.InstanceID == "" || scope.ResourceGroupID == "" {
			return nil, nil, ErrPluginReadProjection
		}
		if _, duplicate := allScopes[scope.InstanceID]; duplicate {
			return nil, nil, ErrPluginReadProjection
		}
		allScopes[scope.InstanceID] = scope
		if actor.CanAccessGroup(scope.ResourceGroupID) {
			visibleScopes = append(visibleScopes, scope)
			visibleInstances[scope.InstanceID] = struct{}{}
		}
	}
	var all map[string]json.RawMessage
	if err := json.Unmarshal(raw, &all); err != nil || all == nil {
		if err == nil {
			err = ErrPluginReadProjection
		}
		return nil, nil, errors.Join(ErrPluginReadProjection, err)
	}
	filtered := make(map[string]json.RawMessage)
	for identity, value := range all {
		agentID, instanceID, ok := pluginOperationAgentResultIdentity(identity)
		if !ok {
			return nil, nil, ErrPluginReadProjection
		}
		if _, exists := allScopes[instanceID]; !exists {
			return nil, nil, ErrPluginReadProjection
		}
		if _, visible := visibleInstances[instanceID]; visible {
			filtered[agentID+"/"+instanceID] = value
		}
	}
	encoded, err := json.Marshal(filtered)
	return visibleScopes, encoded, err
}

func pluginOperationAgentResultIdentity(identity string) (string, string, bool) {
	if identity != strings.TrimSpace(identity) || strings.Count(identity, "/") != 1 {
		return "", "", false
	}
	parts := strings.SplitN(identity, "/", 2)
	if parts[0] == "" || parts[1] == "" || strings.ContainsAny(parts[0], "\r\n\x00") || strings.ContainsAny(parts[1], "\r\n\x00") {
		return "", "", false
	}
	return parts[0], parts[1], true
}

const (
	PluginCapabilityStateNotInstalled           = "not_installed"
	PluginCapabilityStateInstalledDisabled      = "installed_disabled"
	PluginCapabilityStateEnabled                = "enabled"
	PluginCapabilityStateDegraded               = "degraded"
	PluginCapabilityStateApplying               = "applying"
	PluginCapabilityStateMarketplaceUnavailable = "marketplace_unavailable"
)

type PluginCapabilityStatusQuery struct {
	PluginIDs      []string
	AgentID        string
	ExtensionPoint string
}

type PluginCapabilityInstallCandidate struct {
	SourceID   string `json:"source_id"`
	SourceKind string `json:"source_kind"`
	PluginID   string `json:"plugin_id"`
	Version    string `json:"version"`
	Digest     string `json:"digest"`
}

type PluginCapabilityPolicyOption struct {
	PolicyID        string   `json:"policy_id"`
	InstanceID      string   `json:"instance_id,omitempty"`
	Kind            string   `json:"kind,omitempty"`
	Label           string   `json:"label"`
	ExtensionPoints []string `json:"extension_points,omitempty"`
	Automatic       bool     `json:"automatic,omitempty"`
	Disabled        bool     `json:"disabled,omitempty"`
	DefaultMode     string   `json:"default_mode,omitempty"`
}

type PluginCapabilityInstanceOption struct {
	ID             string   `json:"id"`
	DesiredEnabled bool     `json:"desired_enabled"`
	CurrentState   string   `json:"current_state,omitempty"`
	PolicyChains   []string `json:"policy_chains,omitempty"`
	Targets        []string `json:"targets,omitempty"`
}

type PluginCapabilityStatus struct {
	PluginID               string                            `json:"plugin_id"`
	DisplayName            string                            `json:"display_name"`
	Description            string                            `json:"description,omitempty"`
	State                  string                            `json:"state"`
	Installed              bool                              `json:"installed"`
	Enabled                bool                              `json:"enabled"`
	ActiveVersion          string                            `json:"active_version,omitempty"`
	CurrentLifecycle       string                            `json:"current_lifecycle,omitempty"`
	DesiredLifecycle       string                            `json:"desired_lifecycle,omitempty"`
	PendingOperationID     string                            `json:"pending_operation_id,omitempty"`
	StatusMessage          string                            `json:"status_message,omitempty"`
	MarketplaceAvailable   bool                              `json:"marketplace_available"`
	MarketplaceInstallable bool                              `json:"marketplace_installable"`
	MarketplaceError       string                            `json:"marketplace_error,omitempty"`
	InstallCandidate       *PluginCapabilityInstallCandidate `json:"install_candidate,omitempty"`
	UIRouteID              string                            `json:"ui_route_id,omitempty"`
	UIHref                 string                            `json:"ui_href,omitempty"`
	DetailRoute            string                            `json:"detail_route"`
	MarketplaceRoute       string                            `json:"marketplace_route"`
	ExtensionPoints        []string                          `json:"extension_points,omitempty"`
	InstanceCount          int                               `json:"instance_count"`
	Instances              []PluginCapabilityInstanceOption  `json:"instances,omitempty"`
	Policies               []PluginCapabilityPolicyOption    `json:"policies,omitempty"`
	Providers              []string                          `json:"providers,omitempty"`
	FallbackConfigured     bool                              `json:"fallback_configured,omitempty"`
}

type PluginCapabilityStatusResponse struct {
	Capabilities         []PluginCapabilityStatus `json:"capabilities"`
	MarketplaceAvailable bool                     `json:"marketplace_available"`
}

type officialCapabilityDescriptor struct {
	PluginID        string
	DisplayName     string
	Description     string
	ExtensionPoints []string
	Providers       []string
}

var officialCapabilityOrder = []string{"waf", "rate-limit", "cloudflare-dns"}

var officialMultiDNSProviders = []string{
	"cloudflare",
	"aliyun",
	"dnspod-cn",
	"dnspod-com",
	"tencent-dns",
	"route53",
	"digitalocean",
	"hetzner",
	"porkbun",
	"webhook",
}

var officialCapabilityDescriptors = map[string]officialCapabilityDescriptor{
	"waf": {
		PluginID:        "waf",
		DisplayName:     "WAF 与 IP 访问控制",
		Description:     "Web 防护检查 HTTP 请求，IP 规则适用于 HTTP、TCP 和 UDP。两项可独立关闭。",
		ExtensionPoints: []string{"http.request", "l4.accept", "ui.route"},
	},
	"rate-limit": {
		PluginID:        "rate-limit",
		DisplayName:     "速率限制",
		Description:     "限制节点 HTTP 请求与新建 L4 连接速率，抵御突发与滥用",
		ExtensionPoints: []string{"http.request", "l4.accept"},
	},
	"cloudflare-dns": {
		PluginID:        "cloudflare-dns",
		DisplayName:     "多 DNS 凭证中心",
		Description:     "统一管理 Cloudflare、阿里云、DNSPod、腾讯云、Route 53、DigitalOcean、Hetzner、Porkbun 与 Webhook 凭证",
		ExtensionPoints: []string{"dns.provider", "ui.route"},
		Providers:       officialMultiDNSProviders,
	},
}

func NormalizeOfficialCapabilityPluginIDs(raw []string) ([]string, error) {
	if len(raw) == 0 {
		return append([]string(nil), officialCapabilityOrder...), nil
	}
	result := make([]string, 0, len(raw))
	seen := make(map[string]struct{}, len(raw))
	for _, entry := range raw {
		for _, part := range strings.Split(entry, ",") {
			id := strings.TrimSpace(part)
			if id == "" {
				continue
			}
			// Older clients may still request the retired capability alongside WAF.
			if id == "ip-policy" {
				id = "waf"
			}
			if _, ok := officialCapabilityDescriptors[id]; !ok {
				return nil, ErrInvalidArgument
			}
			if _, dup := seen[id]; dup {
				continue
			}
			seen[id] = struct{}{}
			result = append(result, id)
		}
	}
	if len(result) == 0 {
		return append([]string(nil), officialCapabilityOrder...), nil
	}
	return result, nil
}

func (s *PluginService) CapabilityStatusesForActor(ctx context.Context, actor authz.Actor, query PluginCapabilityStatusQuery) (PluginCapabilityStatusResponse, error) {
	if !actor.Has(authz.PermissionResourceRead) && !actor.Has(authz.PermissionSystemAdmin) {
		return PluginCapabilityStatusResponse{}, authz.ErrForbidden
	}
	pluginIDs, err := NormalizeOfficialCapabilityPluginIDs(query.PluginIDs)
	if err != nil {
		return PluginCapabilityStatusResponse{}, err
	}
	extensionPoint := strings.TrimSpace(query.ExtensionPoint)
	if extensionPoint != "" && extensionPoint != policyExtensionHTTP && extensionPoint != policyExtensionL4 {
		return PluginCapabilityStatusResponse{}, ErrInvalidArgument
	}
	agentID := strings.TrimSpace(query.AgentID)

	var response PluginCapabilityStatusResponse
	err = s.scopedRead(ctx, func(scoped *PluginService) error {
		isAdmin := actor.Has(authz.PermissionSystemAdmin) || actor.Bootstrap
		installedRows, err := scoped.store.ListInstalledPlugins(ctx)
		if err != nil {
			return err
		}
		installedByID := make(map[string]storage.InstalledPluginRow, len(installedRows))
		for _, row := range installedRows {
			installedByID[strings.TrimSpace(row.PluginID)] = row
		}
		marketState := scoped.loadCachedMarketplaceCatalogs(ctx)
		marketplaceAvailable := marketState.officialCatalogReady

		var agentPolicies []storage.PluginPolicy
		if catalogStore, ok := scoped.store.(rulePolicyCatalogStore); ok {
			if loaded, loadErr := catalogStore.LoadAgentPluginPolicies(ctx, agentID); loadErr == nil {
				agentPolicies = loaded
			}
		}

		items := make([]PluginCapabilityStatus, 0, len(pluginIDs))
		for _, pluginID := range pluginIDs {
			descriptor := officialCapabilityDescriptors[pluginID]
			candidate, hasCandidate := selectCapabilityInstallCandidate(pluginID, marketState)

			item := PluginCapabilityStatus{
				PluginID:             pluginID,
				DisplayName:          resolveCapabilityDisplayName(pluginID, "", candidate.Name, descriptor.DisplayName),
				Description:          firstNonEmptyCapabilityText(candidate.Description, descriptor.Description),
				MarketplaceAvailable: marketplaceAvailable,
				DetailRoute:          "/plugins/" + pluginID,
				MarketplaceRoute:     "/plugins/marketplace/" + pluginID,
				ExtensionPoints:      append([]string(nil), descriptor.ExtensionPoints...),
			}
			if !marketplaceAvailable && marketState.officialLastError != "" {
				item.MarketplaceError = marketState.officialLastError
			}
			if hasCandidate {
				item.MarketplaceInstallable = true
				item.InstallCandidate = &PluginCapabilityInstallCandidate{
					SourceID:   candidate.SourceID,
					SourceKind: candidate.SourceKind,
					PluginID:   pluginID,
					Version:    candidate.Version,
					Digest:     candidate.Digest,
				}
			}

			row, installed := installedByID[pluginID]
			if !installed {
				if hasCandidate {
					item.State = PluginCapabilityStateNotInstalled
				} else {
					item.State = PluginCapabilityStateMarketplaceUnavailable
					item.MarketplaceInstallable = false
				}
				items = append(items, item)
				continue
			}

			item.Installed = true
			item.CurrentLifecycle = strings.TrimSpace(row.CurrentLifecycle)
			item.DesiredLifecycle = strings.TrimSpace(row.DesiredLifecycle)
			item.PendingOperationID = strings.TrimSpace(row.PendingOperationID)

			var manifest plugins.Manifest
			var hasManifest bool
			if packageRow, found, pkgErr := scoped.storedPackage(ctx, row.ActivePackageIdentity, row.ActivePackageDigest); pkgErr == nil && found {
				item.ActiveVersion = strings.TrimSpace(packageRow.Version)
				if json.Unmarshal([]byte(packageRow.ManifestJSON), &manifest) == nil {
					hasManifest = true
					item.DisplayName = resolveCapabilityDisplayName(pluginID, manifest.Name, candidate.Name, descriptor.DisplayName)
					item.Description = firstNonEmptyCapabilityText(manifest.Description, candidate.Description, descriptor.Description)
					if len(manifest.ExtensionPoints) > 0 {
						item.ExtensionPoints = append([]string(nil), manifest.ExtensionPoints...)
					}
					item.UIRouteID = pluginManifestUIRouteID(pluginID, manifest)
				}
			}

			instanceRows, instErr := scoped.store.ListPluginInstances(ctx, pluginID)
			if instErr != nil {
				return instErr
			}
			visibleInstances := make([]PluginCapabilityInstanceOption, 0, len(instanceRows))
			visibleInstanceRows := make([]storage.PluginInstanceRow, 0, len(instanceRows))
			isControlPlaneScoped := hasManifest && (pluginsdk.RuntimeProjectsControlPlaneUIAndAgentPolicy(manifest.Runtime) ||
				strings.EqualFold(strings.TrimSpace(manifest.Runtime.HostScope), pluginsdk.HostScopeControlPlane))
			for _, inst := range instanceRows {
				if !isAdmin && !actor.CanAccessGroup(inst.ResourceGroupID) {
					continue
				}
				targets, _ := pluginExplicitTargetIDs(json.RawMessage(inst.TargetJSON))
				chains, _ := storage.CanonicalPluginPolicyChains(inst.PolicyChainsJSON)
				if agentID != "" && !isControlPlaneScoped && len(targets) > 0 && !containsCapabilityTarget(targets, agentID) {
					continue
				}
				visibleInstanceRows = append(visibleInstanceRows, inst)
				visibleInstances = append(visibleInstances, PluginCapabilityInstanceOption{
					ID:             strings.TrimSpace(inst.ID),
					DesiredEnabled: inst.DesiredEnabled,
					CurrentState:   strings.TrimSpace(inst.CurrentState),
					PolicyChains:   chains,
					Targets:        targets,
				})
			}
			item.InstanceCount = len(visibleInstances)
			item.Instances = visibleInstances

			disabled := strings.EqualFold(item.DesiredLifecycle, "disabled") ||
				(strings.EqualFold(item.CurrentLifecycle, "disabled") && !strings.EqualFold(item.DesiredLifecycle, "enabled"))
			if disabled {
				item.State = PluginCapabilityStateInstalledDisabled
				item.Enabled = false
			} else {
				health := scoped.evaluateInstalledCapabilityHealth(ctx, row, manifest, hasManifest, isControlPlaneScoped, visibleInstanceRows, agentID)
				switch {
				case health.degraded:
					item.State = PluginCapabilityStateDegraded
					item.Enabled = false
					item.StatusMessage = health.message
					if !health.controlPlaneDegraded && item.UIRouteID != "" {
						item.UIHref = pluginhost.UIHref(item.UIRouteID)
					}
				case health.applying:
					item.State = PluginCapabilityStateApplying
					item.Enabled = false
					item.StatusMessage = health.message
				default:
					item.State = PluginCapabilityStateEnabled
					item.Enabled = true
					if item.UIRouteID != "" {
						item.UIHref = pluginhost.UIHref(item.UIRouteID)
					}
				}
			}

			if item.Enabled {
				var allowedInstanceIDs map[string]struct{}
				if !isAdmin {
					allowedInstanceIDs = make(map[string]struct{}, len(visibleInstances))
					for _, inst := range visibleInstances {
						allowedInstanceIDs[inst.ID] = struct{}{}
					}
				}
				item.Policies = filterCapabilityPolicies(pluginID, extensionPoint, agentPolicies, allowedInstanceIDs)
				if len(descriptor.Providers) > 0 {
					item.Providers = append([]string(nil), descriptor.Providers...)
				}
			}

			items = append(items, item)
		}

		response = PluginCapabilityStatusResponse{
			Capabilities:         items,
			MarketplaceAvailable: marketplaceAvailable,
		}
		return nil
	})
	return response, err
}

type installedCapabilityHealth struct {
	degraded             bool
	applying             bool
	controlPlaneDegraded bool
	message              string
}

type pluginControlPlaneRuntimeReader interface {
	GetPluginRuntime(context.Context, string) (storage.PluginRuntimeInstanceRow, bool, error)
}

func isApplyingPluginState(state string) bool {
	switch strings.ToLower(strings.TrimSpace(state)) {
	case "applying", "pending", "upgrading", "rolling_back":
		return true
	default:
		return false
	}
}

func (s *PluginService) evaluateInstalledCapabilityHealth(
	ctx context.Context,
	row storage.InstalledPluginRow,
	manifest plugins.Manifest,
	hasManifest bool,
	isControlPlaneScoped bool,
	visibleInstances []storage.PluginInstanceRow,
	agentID string,
) installedCapabilityHealth {
	var health installedCapabilityHealth
	lifecycle := strings.ToLower(strings.TrimSpace(row.CurrentLifecycle))
	if isAbnormalPluginAgentState(lifecycle) {
		health.degraded = true
		health.controlPlaneDegraded = true
		health.message = "plugin lifecycle is " + lifecycle
	} else if isApplyingPluginState(lifecycle) {
		health.applying = true
		health.message = "plugin lifecycle is " + lifecycle
	}

	rtReader, hasRTReader := s.store.(pluginControlPlaneRuntimeReader)
	for _, inst := range visibleInstances {
		if !inst.DesiredEnabled {
			continue
		}
		instState := strings.ToLower(strings.TrimSpace(inst.CurrentState))
		if isAbnormalPluginAgentState(instState) {
			health.degraded = true
			if isControlPlaneScoped {
				health.controlPlaneDegraded = true
			}
			if health.message == "" {
				health.message = "instance " + strings.TrimSpace(inst.ID) + " is " + instState
			}
		} else if isApplyingPluginState(instState) {
			health.applying = true
			if health.message == "" {
				health.message = "instance " + strings.TrimSpace(inst.ID) + " is " + instState
			}
		}
		if hasRTReader && isControlPlaneScoped {
			if rtRow, found, err := rtReader.GetPluginRuntime(ctx, inst.ID); err == nil && found {
				if rtRow.CircuitOpen || isAbnormalPluginAgentState(rtRow.State) {
					health.degraded = true
					health.controlPlaneDegraded = true
					if lastErr := strings.TrimSpace(rtRow.LastError); lastErr != "" {
						health.message = lastErr
					} else if health.message == "" {
						health.message = "control-plane runtime is " + firstNonEmptyCapabilityText(rtRow.State, "degraded")
					}
				}
			}
		}
	}

	if hasManifest && pluginHasAgentExecutionFace(manifest.Runtime) && len(visibleInstances) > 0 {
		if operations, err := s.store.ListPluginOperations(ctx, row.PluginID); err == nil {
			if agentStatuses, statusErr := s.pluginAgentStatuses(ctx, row, visibleInstances, operations); statusErr == nil {
				for _, status := range agentStatuses {
					if agentID != "" && strings.TrimSpace(status.AgentID) != agentID {
						continue
					}
					if pluginAgentStatusAbnormal(status) {
						health.degraded = true
						if health.message == "" {
							health.message = firstNonEmptyCapabilityText(
								status.RuntimeErrorCode,
								status.LastApplyMessage,
								"agent "+strings.TrimSpace(status.AgentID)+" plugin runtime is degraded",
							)
						}
					} else if isApplyingPluginState(status.RuntimeState) || isApplyingPluginState(status.CurrentState) {
						health.applying = true
					}
				}
			}
		}
	}

	return health
}

func selectCapabilityInstallCandidate(pluginID string, state cachedMarketplaceState) (marketplaceUpdateCandidate, bool) {
	var matched []marketplaceUpdateCandidate
	for _, catalog := range state.catalogs {
		if catalog.source.Kind == marketplace.SourceKindOfficial && catalog.source.ID == marketplace.OfficialSourceID {
			if candidates := catalog.entriesByPlugin[pluginID]; len(candidates) > 0 {
				matched = append(matched, candidates...)
			}
		}
	}
	if len(matched) == 0 {
		return marketplaceUpdateCandidate{}, false
	}
	best := selectBestMarketplaceCandidate(PluginSummary{PluginID: pluginID}, matched)
	if best.SourceKind != marketplace.SourceKindOfficial || best.SourceID != marketplace.OfficialSourceID {
		return marketplaceUpdateCandidate{}, false
	}
	if strings.TrimSpace(best.Version) == "" || strings.TrimSpace(best.Digest) == "" {
		return marketplaceUpdateCandidate{}, false
	}
	return best, true
}

func resolveCapabilityDisplayName(pluginID, manifestName, catalogName, fallback string) string {
	name := firstNonEmptyCapabilityText(manifestName, catalogName, fallback)
	if pluginID == "cloudflare-dns" {
		lower := strings.ToLower(strings.TrimSpace(name))
		if lower == "" || lower == "cloudflare-dns" || lower == "cloudflare dns" {
			return fallback
		}
	}
	return name
}

func firstNonEmptyCapabilityText(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func containsCapabilityTarget(targets []string, agentID string) bool {
	for _, target := range targets {
		if strings.TrimSpace(target) == agentID {
			return true
		}
	}
	return false
}

func filterCapabilityPolicies(pluginID, extensionPoint string, policies []storage.PluginPolicy, allowedInstanceIDs map[string]struct{}) []PluginCapabilityPolicyOption {
	if len(policies) == 0 {
		return nil
	}
	result := make([]PluginCapabilityPolicyOption, 0)
	seen := make(map[string]struct{})
	for _, policy := range policies {
		policyID := strings.TrimSpace(policy.ID)
		if policyID == "" {
			continue
		}
		if _, dup := seen[policyID]; dup {
			continue
		}
		matchedStageIndex := -1
		allSupportExt := true
		for idx, stage := range policy.Stages {
			if strings.TrimSpace(stage.PluginID) == pluginID {
				if allowedInstanceIDs != nil {
					if _, allowed := allowedInstanceIDs[strings.TrimSpace(stage.InstanceID)]; !allowed {
						continue
					}
				}
				if matchedStageIndex < 0 {
					matchedStageIndex = idx
				}
			}
			if extensionPoint != "" && !containsCapabilityTarget(stage.ExtensionPoints, extensionPoint) {
				allSupportExt = false
			}
		}
		if matchedStageIndex < 0 || !allSupportExt {
			continue
		}
		seen[policyID] = struct{}{}
		stage := policy.Stages[matchedStageIndex]
		extPoints := append([]string(nil), stage.ExtensionPoints...)
		sort.Strings(extPoints)
		result = append(result, PluginCapabilityPolicyOption{
			PolicyID:        policyID,
			InstanceID:      strings.TrimSpace(stage.InstanceID),
			Kind:            strings.TrimSpace(stage.Kind),
			Label:           policyID,
			ExtensionPoints: extPoints,
			Automatic:       stage.Automatic,
			Disabled:        stage.Disabled,
			DefaultMode:     capabilityPolicyMode(stage),
		})
	}
	sort.Slice(result, func(i, j int) bool {
		if pluginID == "waf" && result[i].Kind != result[j].Kind {
			return result[i].Kind == "waf"
		}
		return result[i].PolicyID < result[j].PolicyID
	})
	return result
}

// Return only a configured default. A service may have an entry override, so
// this is not an assertion about the outcome of an individual request.
func capabilityPolicyMode(stage storage.PolicyStage) string {
	if stage.PluginID != "waf" || stage.Disabled {
		return ""
	}
	if stage.Kind == "ip" && stage.PolicySettings != nil && stage.PolicySettings.Settings.DefaultMode != nil {
		return string(*stage.PolicySettings.Settings.DefaultMode)
	}
	if stage.Kind != "waf" {
		return ""
	}
	var web struct {
		DefaultMode string `json:"default_mode"`
		Mode        string `json:"mode"`
	}
	if err := json.Unmarshal(stage.Config, &web); err != nil {
		return ""
	}
	if web.DefaultMode == "" {
		web.DefaultMode = web.Mode
	}
	switch web.DefaultMode {
	case "deny", "observe", "off":
		return web.DefaultMode
	}
	return ""
}
