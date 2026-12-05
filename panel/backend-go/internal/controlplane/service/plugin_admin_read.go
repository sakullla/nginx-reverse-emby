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
	Version    string
	SourceID   string
	SourceKind string
	Digest     string
}

type cachedMarketplaceCatalog struct {
	source          marketplace.Source
	entriesByPlugin map[string][]marketplaceUpdateCandidate
}

type cachedMarketplaceState struct {
	knownSourceIDs map[string]struct{}
	hasOfficial    bool
	catalogs       []cachedMarketplaceCatalog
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
			if pluginHasAgentExecutionFace(manifest.Runtime) && len(visibleInstances) > 0 {
				operations, err := scoped.store.ListPluginOperations(ctx, row.PluginID)
				if err != nil {
					return err
				}
				agentStatuses, err = scoped.pluginAgentStatuses(ctx, row, visibleInstances, operations)
				if err != nil {
					return err
				}
				listSummary.TargetAgentCount, listSummary.AbnormalAgentCount = summarizePluginAgentCounts(agentStatuses)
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

func summarizePluginAgentCounts(statuses []PluginAgentStatus) (int, int) {
	targetAgents := make(map[string]struct{}, len(statuses))
	abnormalAgents := make(map[string]struct{})
	for _, status := range statuses {
		agentID := strings.TrimSpace(status.AgentID)
		if agentID == "" {
			continue
		}
		targetAgents[agentID] = struct{}{}
		if pluginAgentStatusAbnormal(status) {
			abnormalAgents[agentID] = struct{}{}
		}
	}
	return len(targetAgents), len(abnormalAgents)
}

func pluginAgentStatusAbnormal(status PluginAgentStatus) bool {
	if !status.Available {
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
		if source.Kind == marketplace.SourceKindOfficial || source.ID == marketplace.OfficialSourceID {
			state.hasOfficial = true
		}
		if strings.TrimSpace(source.CurrentSnapshot) == "" {
			continue
		}
		currentSource, snapshot, found, err := marketStore.CurrentMarketplaceCatalog(ctx, source.ID)
		if err != nil || !found || currentSource.Deleting {
			continue
		}
		entriesByPlugin := make(map[string][]marketplaceUpdateCandidate)
		for _, entry := range snapshot.Entries {
			pluginID := strings.TrimSpace(entry.ID)
			if pluginID == "" {
				continue
			}
			entriesByPlugin[pluginID] = append(entriesByPlugin[pluginID], marketplaceUpdateCandidate{
				Version:    strings.TrimSpace(entry.Version),
				SourceID:   currentSource.ID,
				SourceKind: currentSource.Kind,
				Digest:     strings.ToLower(strings.TrimSpace(entry.PackageSHA256)),
			})
		}
		if snapshot.DirectPlugin != nil {
			pluginID := strings.TrimSpace(snapshot.DirectPlugin.ID)
			if pluginID != "" {
				entriesByPlugin[pluginID] = append(entriesByPlugin[pluginID], marketplaceUpdateCandidate{
					Version:    strings.TrimSpace(snapshot.DirectPlugin.Version),
					SourceID:   currentSource.ID,
					SourceKind: currentSource.Kind,
					Digest:     strings.ToLower(strings.TrimSpace(snapshot.DirectPlugin.PackageSHA256)),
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
