package service

import (
	"context"
	"strings"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

type configIdentityAllocatorState struct {
	LocalAgentID string
	Agents       []storage.AgentRow
	LocalState   storage.LocalAgentStateRow
	HTTPRules    []storage.HTTPRuleRow
	L4Rules      []storage.L4RuleRow
	// Services seed the shared rule/service ID pool and the per-agent
	// revision floors together with any remaining rule-era rows, so service
	// IDs continue the historical rule ID sequence.
	Services       []storage.Service
	RelayListeners []storage.RelayListenerRow
	EgressProfiles []storage.EgressProfileRow
	Certificates   []storage.ManagedCertificateRow
}

type configIdentityAllocator struct {
	localAgentID         string
	usedRuleIDs          map[int]struct{}
	usedListenerIDs      map[int]struct{}
	usedEgressProfileIDs map[int]struct{}
	usedCertificateIDs   map[int]struct{}
	nextRevisionByAgent  map[string]int
}

type configIdentityAllocatorStore interface {
	ListAgents(context.Context) ([]storage.AgentRow, error)
	ListHTTPRules(context.Context, string) ([]storage.HTTPRuleRow, error)
	ListL4Rules(context.Context, string) ([]storage.L4RuleRow, error)
	LoadLocalAgentState(context.Context) (storage.LocalAgentStateRow, error)
	ListRelayListeners(context.Context, string) ([]storage.RelayListenerRow, error)
	ListManagedCertificates(context.Context) ([]storage.ManagedCertificateRow, error)
}

type egressProfileLister interface {
	ListEgressProfiles(context.Context) ([]storage.EgressProfileRow, error)
}

type serviceLister interface {
	ListServices(context.Context) ([]storage.Service, error)
}

func newConfigIdentityAllocator(state configIdentityAllocatorState) *configIdentityAllocator {
	allocator := &configIdentityAllocator{
		localAgentID:         strings.TrimSpace(state.LocalAgentID),
		usedRuleIDs:          map[int]struct{}{},
		usedListenerIDs:      map[int]struct{}{},
		usedEgressProfileIDs: map[int]struct{}{},
		usedCertificateIDs:   map[int]struct{}{},
		nextRevisionByAgent:  map[string]int{},
	}
	allocator.seedIDs(state)
	allocator.seedRevisionFloors(state)
	return allocator
}

func newConfigIdentityAllocatorFromStore(ctx context.Context, cfg config.Config, store configIdentityAllocatorStore) (*configIdentityAllocator, error) {
	state, err := loadConfigIdentityAllocatorBaseState(ctx, cfg, store)
	if err != nil {
		return nil, err
	}
	return newConfigIdentityAllocator(state), nil
}

func loadConfigIdentityAllocatorBaseState(ctx context.Context, cfg config.Config, store configIdentityAllocatorStore) (configIdentityAllocatorState, error) {
	agentRows, err := store.ListAgents(ctx)
	if err != nil {
		return configIdentityAllocatorState{}, err
	}
	localState, err := store.LoadLocalAgentState(ctx)
	if err != nil {
		return configIdentityAllocatorState{}, err
	}
	agentIDs, err := allKnownAgentIDs(ctx, cfg, store)
	if err != nil {
		return configIdentityAllocatorState{}, err
	}
	// Services are the source of the shared rule/service ID pool. Only
	// stores without a services table (narrow test stores) are seeded from
	// their rule rows.
	var httpRows []storage.HTTPRuleRow
	var l4Rows []storage.L4RuleRow
	if _, hasServices := store.(serviceLister); !hasServices {
		httpRows, err = listAllHTTPRuleRows(ctx, store, agentIDs)
		if err != nil {
			return configIdentityAllocatorState{}, err
		}
		l4Rows, err = listAllL4RuleRows(ctx, store, agentIDs)
		if err != nil {
			return configIdentityAllocatorState{}, err
		}
	}
	relayRows, err := store.ListRelayListeners(ctx, "")
	if err != nil {
		return configIdentityAllocatorState{}, err
	}
	egressRows, err := listEgressProfileRows(ctx, store)
	if err != nil {
		return configIdentityAllocatorState{}, err
	}
	services, err := listServiceRows(ctx, store)
	if err != nil {
		return configIdentityAllocatorState{}, err
	}
	certRows, err := store.ListManagedCertificates(ctx)
	if err != nil {
		return configIdentityAllocatorState{}, err
	}

	return configIdentityAllocatorState{
		LocalAgentID:   cfg.LocalAgentID,
		Agents:         agentRows,
		LocalState:     localState,
		HTTPRules:      httpRows,
		L4Rules:        l4Rows,
		Services:       services,
		RelayListeners: relayRows,
		EgressProfiles: egressRows,
		Certificates:   certRows,
	}, nil
}

func (a *configIdentityAllocator) AllocateRuleID(preferredID int) int {
	return allocatePreferredID(a.usedRuleIDs, preferredID)
}

// AllocateServiceID allocates from the shared rule/service ID pool.
func (a *configIdentityAllocator) AllocateServiceID(preferredID int) int {
	return a.AllocateRuleID(preferredID)
}

func (a *configIdentityAllocator) AllocateListenerID(preferredID int) int {
	return allocatePreferredID(a.usedListenerIDs, preferredID)
}

func (a *configIdentityAllocator) AllocateEgressProfileID(preferredID int) int {
	return allocatePreferredID(a.usedEgressProfileIDs, preferredID)
}

func (a *configIdentityAllocator) AllocateCertificateID(preferredID int) int {
	return allocatePreferredID(a.usedCertificateIDs, preferredID)
}

func (a *configIdentityAllocator) AllocateRevisionForAgent(agentID string, maxExistingRevision int) int {
	agentID = strings.TrimSpace(agentID)
	next := maxExistingRevision + 1
	if floor := a.nextRevisionByAgent[agentID]; floor > next {
		next = floor
	}
	a.nextRevisionByAgent[agentID] = next + 1
	return next
}

func (a *configIdentityAllocator) AllocateRevisionForTargets(agentIDs []string, maxExistingRevision int) int {
	next := maxExistingRevision + 1
	seen := map[string]struct{}{}
	for _, raw := range agentIDs {
		agentID := strings.TrimSpace(raw)
		if agentID == "" {
			continue
		}
		if _, ok := seen[agentID]; ok {
			continue
		}
		seen[agentID] = struct{}{}
		if floor := a.nextRevisionByAgent[agentID]; floor > next {
			next = floor
		}
	}
	for agentID := range seen {
		if a.nextRevisionByAgent[agentID] < next+1 {
			a.nextRevisionByAgent[agentID] = next + 1
		}
	}
	return next
}

func (a *configIdentityAllocator) AllocateRevisionGlobal(maxExistingRevision int) int {
	next := maxExistingRevision + 1
	for _, floor := range a.nextRevisionByAgent {
		if floor > next {
			next = floor
		}
	}
	for agentID := range a.nextRevisionByAgent {
		if a.nextRevisionByAgent[agentID] < next+1 {
			a.nextRevisionByAgent[agentID] = next + 1
		}
	}
	return next
}

func (a *configIdentityAllocator) seedIDs(state configIdentityAllocatorState) {
	for _, row := range state.HTTPRules {
		if row.ID > 0 {
			a.usedRuleIDs[row.ID] = struct{}{}
		}
	}
	for _, row := range state.L4Rules {
		if row.ID > 0 {
			a.usedRuleIDs[row.ID] = struct{}{}
		}
	}
	for _, service := range state.Services {
		for _, id := range storage.ServiceRuntimeEntryIDs(service) {
			a.usedRuleIDs[id] = struct{}{}
		}
	}
	for _, row := range state.RelayListeners {
		if row.ID > 0 {
			a.usedListenerIDs[row.ID] = struct{}{}
		}
	}
	for _, row := range state.EgressProfiles {
		if row.ID > 0 {
			a.usedEgressProfileIDs[row.ID] = struct{}{}
		}
	}
	for _, row := range state.Certificates {
		if row.ID > 0 {
			a.usedCertificateIDs[row.ID] = struct{}{}
		}
	}
}

func (a *configIdentityAllocator) seedRevisionFloors(state configIdentityAllocatorState) {
	httpRows, l4Rows, relayRows := configIdentityRevisionRows(state)
	for _, row := range state.Agents {
		agentID := strings.TrimSpace(row.ID)
		if agentID == "" {
			continue
		}
		floor := maxInt(
			row.DesiredRevision,
			row.CurrentRevision,
			highestAgentRuleRevision(agentID, httpRows, l4Rows),
			highestAgentRelayRevision(agentID, relayRows),
			highestTargetCertificateRevision(agentID, state.Certificates),
		)
		a.nextRevisionByAgent[agentID] = floor + 1
	}
	if a.localAgentID != "" {
		floor := maxInt(
			state.LocalState.DesiredRevision,
			state.LocalState.CurrentRevision,
			highestAgentRuleRevision(a.localAgentID, httpRows, l4Rows),
			highestAgentRelayRevision(a.localAgentID, relayRows),
			highestTargetCertificateRevision(a.localAgentID, state.Certificates),
		)
		a.nextRevisionByAgent[a.localAgentID] = floor + 1
	}
}

func configIdentityRevisionRows(state configIdentityAllocatorState) ([]storage.HTTPRuleRow, []storage.L4RuleRow, []storage.RelayListenerRow) {
	excludedEgressIDs := make(map[int]struct{})
	for _, row := range state.EgressProfiles {
		if row.ID > 0 && !egressProfileTypeNameSupported(row.Type) {
			excludedEgressIDs[row.ID] = struct{}{}
		}
	}

	excludedRelayIDs := make(map[int]struct{})
	relayRows := make([]storage.RelayListenerRow, 0, len(state.RelayListeners))
	for _, row := range state.RelayListeners {
		if relayListenerRowSupported(row) {
			relayRows = append(relayRows, row)
		} else if row.ID > 0 {
			excludedRelayIDs[row.ID] = struct{}{}
		}
	}

	sourceHTTPRows := state.HTTPRules
	sourceL4Rows := state.L4Rules
	if len(state.Services) > 0 {
		sourceHTTPRows = append([]storage.HTTPRuleRow(nil), state.HTTPRules...)
		sourceL4Rows = append([]storage.L4RuleRow(nil), state.L4Rules...)
		for _, service := range state.Services {
			compiled, err := storage.CompileServiceRows(service)
			if err != nil {
				continue
			}
			sourceHTTPRows = append(sourceHTTPRows, compiled.HTTPRules...)
			sourceL4Rows = append(sourceL4Rows, compiled.L4Rules...)
		}
	}

	httpRows := make([]storage.HTTPRuleRow, 0, len(sourceHTTPRows))
	for _, row := range sourceHTTPRows {
		if !configIdentityRuleReferencesExcludedResource(row.RelayLayersJSON, row.EgressProfileID, excludedRelayIDs, excludedEgressIDs) {
			httpRows = append(httpRows, row)
		}
	}

	l4Rows := make([]storage.L4RuleRow, 0, len(sourceL4Rows))
	for _, row := range sourceL4Rows {
		if l4RuleRowSupported(row) && !configIdentityRuleReferencesExcludedResource(row.RelayLayersJSON, row.EgressProfileID, excludedRelayIDs, excludedEgressIDs) {
			l4Rows = append(l4Rows, row)
		}
	}
	return httpRows, l4Rows, relayRows
}

func configIdentityRuleReferencesExcludedResource(relayLayersJSON string, egressProfileID *int, excludedRelayIDs, excludedEgressIDs map[int]struct{}) bool {
	if egressProfileID != nil {
		if _, excluded := excludedEgressIDs[*egressProfileID]; excluded {
			return true
		}
	}
	for _, layer := range parseIntLayers(relayLayersJSON) {
		for _, listenerID := range layer {
			if _, excluded := excludedRelayIDs[listenerID]; excluded {
				return true
			}
		}
	}
	return false
}

func allocatePreferredID(used map[int]struct{}, preferredID int) int {
	if preferredID > 0 {
		if _, exists := used[preferredID]; !exists {
			used[preferredID] = struct{}{}
			return preferredID
		}
	}

	next := 1
	for id := range used {
		if id >= next {
			next = id + 1
		}
	}
	used[next] = struct{}{}
	return next
}

func preferredInt(value *int) int {
	if value == nil {
		return 0
	}
	return *value
}

func listAllHTTPRuleRows(ctx context.Context, store configIdentityAllocatorStore, agentIDs []string) ([]storage.HTTPRuleRow, error) {
	rows := make([]storage.HTTPRuleRow, 0)
	for _, agentID := range agentIDs {
		agentRows, err := store.ListHTTPRules(ctx, agentID)
		if err != nil {
			return nil, err
		}
		rows = append(rows, agentRows...)
	}
	return rows, nil
}

func listAllL4RuleRows(ctx context.Context, store configIdentityAllocatorStore, agentIDs []string) ([]storage.L4RuleRow, error) {
	rows := make([]storage.L4RuleRow, 0)
	for _, agentID := range agentIDs {
		agentRows, err := store.ListL4Rules(ctx, agentID)
		if err != nil {
			return nil, err
		}
		rows = append(rows, agentRows...)
	}
	return rows, nil
}

func listServiceRows(ctx context.Context, store configIdentityAllocatorStore) ([]storage.Service, error) {
	lister, ok := store.(serviceLister)
	if !ok {
		return nil, nil
	}
	return lister.ListServices(ctx)
}

func listEgressProfileRows(ctx context.Context, store configIdentityAllocatorStore) ([]storage.EgressProfileRow, error) {
	egressStore, ok := store.(egressProfileLister)
	if !ok {
		return nil, nil
	}
	return egressStore.ListEgressProfiles(ctx)
}

func highestAgentRuleRevision(agentID string, httpRows []storage.HTTPRuleRow, l4Rows []storage.L4RuleRow) int {
	maxRevision := 0
	for _, row := range httpRows {
		if strings.TrimSpace(row.AgentID) == agentID && row.Revision > maxRevision {
			maxRevision = row.Revision
		}
	}
	for _, row := range l4Rows {
		if strings.TrimSpace(row.AgentID) == agentID && row.Revision > maxRevision {
			maxRevision = row.Revision
		}
	}
	return maxRevision
}

func highestAgentRelayRevision(agentID string, rows []storage.RelayListenerRow) int {
	maxRevision := 0
	for _, row := range rows {
		if strings.TrimSpace(row.AgentID) == agentID && row.Revision > maxRevision {
			maxRevision = row.Revision
		}
	}
	return maxRevision
}

func highestTargetCertificateRevision(agentID string, rows []storage.ManagedCertificateRow) int {
	maxRevision := 0
	for _, row := range rows {
		targets := parseStringArray(row.TargetAgentIDs)
		if containsString(targets, agentID) && row.Revision > maxRevision {
			maxRevision = row.Revision
		}
	}
	return maxRevision
}
