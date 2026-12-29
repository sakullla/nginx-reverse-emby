package service

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path"
	"runtime/debug"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/revision"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service/legacy"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service/servicespec"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

const (
	backupManifestFile         = "manifest.json"
	backupAgentsFile           = "agents.json"
	backupServicesFile         = "services.json"
	backupHTTPRulesFile        = "http_rules.json"
	backupL4RulesFile          = "l4_rules.json"
	backupEgressProfilesFile   = "egress_profiles.json"
	backupRelayListenersFile   = "relay_listeners.json"
	backupCertificatesFile     = "certificates.json"
	backupVersionPoliciesFile  = "version_policies.json"
	backupTrafficPoliciesFile  = "traffic_policies.json"
	backupTrafficBaselinesFile = "traffic_baselines.json"
	backupAlertRulesFile       = "alert_rules.json"
	backupMaterialPrefix       = "certificate_material"
)

const backupSystemRelayCAReplacementConflictReason = "existing relay certificates depend on current system relay ca"

type backupService struct {
	cfg           config.Config
	store         backupStore
	mutationStore revision.Store
	now           func() time.Time
}

type modifiedAgentRevisions map[string]int

type backupStore interface {
	storage.Store
	DeleteAgent(context.Context, string) error
	ListServices(context.Context) ([]storage.Service, error)
	SaveServices(context.Context, []storage.Service) error
	DeleteService(context.Context, int) error
	SetRelayListenerManagedBy(context.Context, int, int) error
	ListTrafficPolicies(context.Context) ([]storage.AgentTrafficPolicyRow, error)
	ListTrafficBaselines(context.Context) ([]storage.AgentTrafficBaselineRow, error)
	SaveTrafficPolicy(context.Context, storage.AgentTrafficPolicyRow) error
	SaveTrafficBaseline(context.Context, storage.AgentTrafficBaselineRow) error
	ReplaceTrafficPolicies(context.Context, []storage.AgentTrafficPolicyRow) error
	ReplaceTrafficBaselines(context.Context, []storage.AgentTrafficBaselineRow) error
}

type backupAlertRuleStore interface {
	ListAlertRules(context.Context) ([]storage.AlertRuleRow, error)
	SaveAlertRule(context.Context, storage.AlertRuleRow) error
	ReplaceAlertRules(context.Context, []storage.AlertRuleRow) error
}

type BackupExportOptions struct {
	Agents   bool `json:"agents"`
	Services bool `json:"services"`
	// HTTPRules and L4Rules are the rule-era include flags; either one selects
	// services so old clients keep exporting their proxy configuration.
	HTTPRules        bool `json:"http_rules"`
	L4Rules          bool `json:"l4_rules"`
	EgressProfiles   bool `json:"egress_profiles"`
	RelayListeners   bool `json:"relay_listeners"`
	Certificates     bool `json:"certificates"`
	VersionPolicies  bool `json:"version_policies"`
	TrafficPolicies  bool `json:"traffic_policies"`
	TrafficBaselines bool `json:"traffic_baselines"`
	AlertRules       bool `json:"alert_rules"`
}

func AllExportOptions() BackupExportOptions {
	return BackupExportOptions{
		Agents:           true,
		Services:         true,
		HTTPRules:        true,
		L4Rules:          true,
		EgressProfiles:   true,
		RelayListeners:   true,
		Certificates:     true,
		VersionPolicies:  true,
		TrafficPolicies:  true,
		TrafficBaselines: true,
		AlertRules:       true,
	}
}

func NewBackupService(cfg config.Config, store backupStore) *backupService {
	service := &backupService{
		cfg:   cfg,
		store: store,
		now:   time.Now,
	}
	if mutationStore, ok := store.(revision.Store); ok {
		service.mutationStore = mutationStore
	}
	return service
}

func (s *backupService) Export(ctx context.Context) ([]byte, string, error) {
	bundle, err := s.exportBundle(ctx)
	if err != nil {
		return nil, "", err
	}
	archive, err := encodeBackupBundle(bundle)
	if err != nil {
		return nil, "", err
	}
	filename := fmt.Sprintf("nre-backup-%s.tar.gz", bundle.Manifest.ExportedAt.UTC().Format("20060102T150405Z"))
	return archive, filename, nil
}

func (s *backupService) ExportSelective(ctx context.Context, opts BackupExportOptions) ([]byte, string, error) {
	bundle, err := s.exportBundle(ctx)
	if err != nil {
		return nil, "", err
	}
	if !opts.Agents {
		bundle.Agents = nil
	}
	if !opts.Services && !opts.HTTPRules && !opts.L4Rules {
		bundle.Services = nil
		// Without their services, managed listeners are ordinary listeners.
		for index := range bundle.RelayListeners {
			bundle.RelayListeners[index].ManagedByServiceID = nil
		}
	}
	if !opts.EgressProfiles {
		bundle.EgressProfiles = nil
	}
	if !opts.RelayListeners {
		bundle.RelayListeners = nil
		for i := range bundle.Agents {
			bundle.Agents[i].DownloadRelayListenerID = 0
		}
	}
	if !opts.Certificates {
		bundle.Certificates = nil
		bundle.Materials = nil
	}
	if !opts.VersionPolicies {
		bundle.VersionPolicies = nil
	}
	if !opts.TrafficPolicies {
		bundle.TrafficPolicies = nil
	}
	if !opts.TrafficBaselines {
		bundle.TrafficBaselines = nil
	}
	if !opts.AlertRules {
		bundle.AlertRules = nil
	}
	bundle.Manifest.Counts = backupBundleCounts(bundle)
	bundle.Manifest.IncludesCertificates = len(bundle.Materials) > 0
	archive, err := encodeBackupBundle(bundle)
	if err != nil {
		return nil, "", err
	}
	filename := fmt.Sprintf("nre-backup-%s.tar.gz", bundle.Manifest.ExportedAt.UTC().Format("20060102T150405Z"))
	return archive, filename, nil
}

func (s *backupService) ResourceCounts(ctx context.Context) (BackupCounts, error) {
	bundle, err := s.exportBundle(ctx)
	if err != nil {
		return BackupCounts{}, err
	}
	return bundle.Manifest.Counts, nil
}

func (s *backupService) Preview(ctx context.Context, archive []byte) (BackupImportResult, error) {
	bundle, err := decodeBackupBundle(archive)
	if err != nil {
		return BackupImportResult{}, err
	}
	if err := validateBackupBundleVersion(bundle); err != nil {
		return BackupImportResult{}, err
	}
	bundle = normalizeLegacyBackupEgressProfiles(bundle)
	result := newBackupImportResult(bundle.Manifest)
	existingAgents, err := s.store.ListAgents(ctx)
	if err != nil {
		return BackupImportResult{}, err
	}
	existingByName := make(map[string]storage.AgentRow, len(existingAgents))
	existingByID := make(map[string]storage.AgentRow, len(existingAgents))
	for _, row := range existingAgents {
		existingByName[row.Name] = row
		existingByID[row.ID] = row
	}
	for _, item := range bundle.Agents {
		key := strings.TrimSpace(item.Name)
		if key == "" {
			key = strings.TrimSpace(item.ID)
		}
		if strings.TrimSpace(item.ID) == "" || strings.TrimSpace(item.Name) == "" || strings.TrimSpace(item.AgentToken) == "" {
			result.addSkippedInvalid("agent", key, "agent id, name, and agent_token are required")
			continue
		}
		if strings.EqualFold(strings.TrimSpace(item.Mode), "local") && s.cfg.EnableLocalAgent {
			result.addSkippedConflict("agent", item.Name, "local agent remapped to target")
			continue
		}
		if _, ok := existingByName[item.Name]; ok {
			result.addSkippedConflict("agent", item.Name, "agent name already exists")
			continue
		}
		if _, ok := existingByID[item.ID]; ok {
			result.addSkippedConflict("agent", item.Name, "agent id already exists")
			continue
		}
		result.addImported("agent", item.Name)
	}
	agentIDMap := previewAgentIDMap(bundle.Manifest, bundle.Agents, existingByName, existingByID, s.cfg)
	existingCertRows, err := s.store.ListManagedCertificates(ctx)
	if err != nil {
		return BackupImportResult{}, err
	}
	previewAgentRowsByID := previewAgentRows(bundle.Agents, agentIDMap, existingByName, existingByID, s.cfg)
	existingCertsByDomain := map[string]ManagedCertificate{}
	for _, row := range existingCertRows {
		cert := managedCertificateFromRow(row)
		existingCertsByDomain[strings.TrimSpace(cert.Domain)] = cert
	}
	materialByDomain := make(map[string]BackupCertificateFile, len(bundle.Materials))
	for _, material := range bundle.Materials {
		materialByDomain[strings.TrimSpace(material.Domain)] = material
	}
	skippedCertificateIDs := map[int]struct{}{}
	relayCASkippedInvalid := map[int]string{}
	relayCASkippedMissingMaterial := map[int]string{}
	blockedCertificateIDs := map[int]struct{}{}
	for _, item := range bundle.Certificates {
		key := strings.TrimSpace(item.Domain)
		existingCert, exists := existingCertsByDomain[key]
		if !exists || !isSystemRelayCACertificate(existingCert) || !isSystemRelayCACertificate(item) {
			continue
		}
		if _, ok := remapAgentIDs(item.TargetAgentIDs, agentIDMap); !ok {
			relayCASkippedInvalid[item.ID] = "certificate references unknown agent"
			skippedCertificateIDs[item.ID] = struct{}{}
			continue
		}
		material, hasMaterial := materialByDomain[key]
		if !hasMaterial || strings.TrimSpace(material.CertPEM) == "" || strings.TrimSpace(material.KeyPEM) == "" {
			relayCASkippedMissingMaterial[item.ID] = "certificate material missing from backup"
			skippedCertificateIDs[item.ID] = struct{}{}
			continue
		}
		blocked, err := s.systemRelayCAReplacementBlocked(ctx, existingCertRows, existingCert, material)
		if err != nil {
			return BackupImportResult{}, err
		}
		if blocked {
			blockedCertificateIDs[item.ID] = struct{}{}
			skippedCertificateIDs[item.ID] = struct{}{}
		}
	}
	certIDMap := previewCertificateIDMap(bundle.Certificates, bundle.Agents, existingCertRows, agentIDMap, existingByName, existingByID, s.cfg, skippedCertificateIDs)
	for _, item := range bundle.Certificates {
		key := strings.TrimSpace(item.Domain)
		if existingCert, exists := existingCertsByDomain[key]; exists {
			if isSystemRelayCACertificate(existingCert) && isSystemRelayCACertificate(item) {
				if reason, skipped := relayCASkippedInvalid[item.ID]; skipped {
					result.addSkippedInvalid("certificate", key, reason)
					continue
				}
				if reason, skipped := relayCASkippedMissingMaterial[item.ID]; skipped {
					result.addSkippedMissingMaterial("certificate", key, reason)
					continue
				}
				if _, blocked := blockedCertificateIDs[item.ID]; blocked {
					result.addSkippedConflict("certificate", key, backupSystemRelayCAReplacementConflictReason)
					continue
				}
				result.addImported("certificate", key)
				continue
			}
			result.addSkippedConflict("certificate", key, "certificate domain already exists")
			continue
		}
		result.addImported("certificate", key)
	}
	existingEgressRows, err := s.store.ListEgressProfiles(ctx)
	if err != nil {
		return BackupImportResult{}, err
	}
	egressProfileIDMap, previewEgressRows := previewEgressProfiles(bundle.EgressProfiles, existingEgressRows, newConfigIdentityAllocator(configIdentityAllocatorState{
		EgressProfiles: existingEgressRows,
	}), &result)
	existingRelayRows, err := s.store.ListRelayListeners(ctx, "")
	if err != nil {
		return BackupImportResult{}, err
	}
	existingRelayRows = backupSupportedRelayRows(existingRelayRows)
	listenerAllocator := newConfigIdentityAllocator(configIdentityAllocatorState{
		LocalAgentID:   s.cfg.LocalAgentID,
		RelayListeners: existingRelayRows,
	})
	listenerIDMap := previewListenerIDMap(bundle.RelayListeners, existingRelayRows, agentIDMap, certIDMap, listenerAllocator, s.cfg)
	previewRelayListeners := previewRelayListenersByID(existingRelayRows, bundle.RelayListeners, listenerIDMap, agentIDMap, s.cfg)
	previewRuleSvc := &ruleService{cfg: s.cfg, store: previewHTTPRuleNormalizationStore{
		ruleStore:                s.store,
		agents:                   previewAgentRowsByID,
		egressProfiles:           previewEgressRows,
		relayListenersByListener: previewRelayListeners,
	}}
	existingRelayKeys := map[string]struct{}{}
	previewRelayRowsByAgent := map[string][]storage.RelayListenerRow{}
	for _, row := range existingRelayRows {
		existingRelayKeys[relayConflictKey(row.AgentID, row.Name)] = struct{}{}
		previewRelayRowsByAgent[row.AgentID] = append(previewRelayRowsByAgent[row.AgentID], row)
	}
	previewRelayKeys := map[string]struct{}{}
	for _, item := range bundle.RelayListeners {
		resolvedAgentID, ok := resolveAgentID(item.AgentID, agentIDMap, s.cfg)
		key := relayConflictKey(item.AgentID, item.Name)
		if !ok {
			result.addSkippedInvalid("relay_listener", key, "relay listener references unknown agent")
			continue
		}
		if !backupRelayListenerSupported(item) {
			result.addSkippedInvalid("relay_listener", key, "relay listener transport mode is not supported")
			continue
		}
		conflictKey := relayConflictKey(resolvedAgentID, item.Name)
		if _, exists := existingRelayKeys[conflictKey]; exists {
			result.addSkippedConflict("relay_listener", conflictKey, "relay listener already exists")
			continue
		}
		if _, exists := previewRelayKeys[conflictKey]; exists {
			result.addSkippedConflict("relay_listener", conflictKey, "relay listener already exists")
			continue
		}
		input := relayListenerInputFromBackup(item, certIDMap)
		if item.CertificateID != nil && input.CertificateID == nil {
			result.addSkippedInvalid("relay_listener", conflictKey, "referenced certificate was not imported")
			continue
		}
		if len(item.TrustedCACertificateIDs) > 0 && len(pointerIntSlice(input.TrustedCACertificateIDs)) != len(item.TrustedCACertificateIDs) {
			result.addSkippedInvalid("relay_listener", conflictKey, "referenced trusted CA certificate was not imported")
			continue
		}
		normalized, err := normalizeRelayListenerInput(input, RelayListener{}, item.ID, relayNormalizeOptions{})
		if err != nil {
			result.addSkippedInvalid("relay_listener", conflictKey, err.Error())
			continue
		}
		normalized.AgentID = resolvedAgentID
		if err := ensureUniqueRelayListen(relayListenersFromRows(previewRelayRowsByAgent[resolvedAgentID]), normalized, 0); err != nil {
			result.addSkippedConflict("relay_listener", conflictKey, err.Error())
			continue
		}
		result.addImported("relay_listener", conflictKey)
		previewRelayKeys[conflictKey] = struct{}{}
		previewRelayRowsByAgent[resolvedAgentID] = append(previewRelayRowsByAgent[resolvedAgentID], relayListenerToRow(normalized))
	}
	knownAgentIDs, err := allKnownAgentIDs(ctx, s.cfg, s.store)
	if err != nil {
		return BackupImportResult{}, err
	}
	knownAgentIDs = appendKnownAgentIDs(knownAgentIDs, agentIDMap)
	existingServices, err := s.store.ListServices(ctx)
	if err != nil {
		return BackupImportResult{}, err
	}
	serviceAllocator, err := newConfigIdentityAllocatorFromStore(ctx, s.cfg, s.store)
	if err != nil {
		return BackupImportResult{}, err
	}
	existingRelayIDs := make(map[int]struct{}, len(existingRelayRows))
	for _, row := range existingRelayRows {
		existingRelayIDs[row.ID] = struct{}{}
	}
	previewImportedListeners := map[int]struct{}{}
	for _, mappedID := range listenerIDMap {
		if _, existing := existingRelayIDs[mappedID]; !existing && mappedID > 0 {
			previewImportedListeners[mappedID] = struct{}{}
		}
	}
	previewListenerRows := make([]storage.RelayListenerRow, 0, len(previewRelayListeners))
	for _, row := range previewRelayListeners {
		previewListenerRows = append(previewListenerRows, row)
	}
	slices.SortFunc(previewListenerRows, func(a, b storage.RelayListenerRow) int { return a.ID - b.ID })
	servicePlan, err := s.planBackupServices(ctx, bundle, backupServicePlanInput{
		agentIDMap:         agentIDMap,
		listenerIDMap:      listenerIDMap,
		importedListeners:  previewImportedListeners,
		egressProfileIDMap: egressProfileIDMap,
		knownAgentIDs:      knownAgentIDs,
		relayListeners:     previewListenerRows,
		egressProfiles:     previewEgressRows,
		existingServices:   existingServices,
		ruleSvc:            previewRuleSvc,
		allocator:          serviceAllocator,
	}, &result)
	if err != nil {
		return BackupImportResult{}, err
	}
	existingPolicyRows, err := s.store.ListVersionPolicies(ctx)
	if err != nil {
		return BackupImportResult{}, err
	}
	existingPolicyIDs := map[string]struct{}{}
	for _, row := range existingPolicyRows {
		existingPolicyIDs[strings.TrimSpace(row.ID)] = struct{}{}
	}
	for _, item := range bundle.VersionPolicies {
		key := strings.TrimSpace(item.ID)
		if _, exists := existingPolicyIDs[key]; exists {
			result.addSkippedConflict("version_policy", key, "version policy already exists")
			continue
		}
		result.addImported("version_policy", key)
	}
	for _, item := range bundle.TrafficPolicies {
		key := strings.TrimSpace(item.AgentID)
		if _, ok := resolveAgentID(item.AgentID, agentIDMap, s.cfg); !ok {
			result.addSkippedInvalid("traffic_policy", key, "traffic policy references unknown agent")
			continue
		}
		result.addImported("traffic_policy", key)
	}
	for _, item := range bundle.TrafficBaselines {
		key := trafficBaselineKey(item.AgentID, item.CycleStart)
		if _, ok := resolveAgentID(item.AgentID, agentIDMap, s.cfg); !ok {
			result.addSkippedInvalid("traffic_baseline", key, "traffic baseline references unknown agent")
			continue
		}
		result.addImported("traffic_baseline", key)
	}
	if err := s.previewAlertRules(ctx, bundle.AlertRules, agentIDMap, servicePlan.serviceIDMap, bundle.Services, existingServices, &result); err != nil {
		return BackupImportResult{}, err
	}
	return result, nil
}

func previewCertificateIDMap(certs []BackupCertificate, agents []BackupAgent, existing []storage.ManagedCertificateRow, agentIDMap map[string]string, existingAgentsByName map[string]storage.AgentRow, existingAgentsByID map[string]storage.AgentRow, cfg config.Config, skippedCertificateIDs map[int]struct{}) map[int]int {
	certIDMap := map[int]int{}
	existingByDomain := make(map[string]ManagedCertificate, len(existing))
	for _, row := range existing {
		cert := managedCertificateFromRow(row)
		existingByDomain[cert.Domain] = cert
		certIDMap[cert.ID] = cert.ID
	}
	previewAgentCaps := previewAgentCapabilities(agents, agentIDMap, existingAgentsByName, existingAgentsByID, cfg)

	for _, item := range certs {
		if _, skipped := skippedCertificateIDs[item.ID]; skipped {
			delete(certIDMap, item.ID)
			continue
		}
		if existingCert, ok := existingByDomain[item.Domain]; ok {
			certIDMap[item.ID] = existingCert.ID
			continue
		}
		if !previewCertificateTargetsResolvable(item.TargetAgentIDs, agentIDMap, previewAgentCaps, cfg) {
			continue
		}
		if item.ID > 0 {
			certIDMap[item.ID] = item.ID
		}
	}
	return certIDMap
}

func previewCertificateTargetsResolvable(targetAgentIDs []string, agentIDMap map[string]string, capabilitiesByAgentID map[string][]string, cfg config.Config) bool {
	targetIDs, ok := remapAgentIDs(targetAgentIDs, agentIDMap)
	if !ok {
		return false
	}
	for _, targetID := range targetIDs {
		if cfg.EnableLocalAgent && strings.TrimSpace(targetID) == strings.TrimSpace(cfg.LocalAgentID) {
			if !agentHasCapability(defaultLocalCapabilities, "cert_install") {
				return false
			}
			continue
		}
		capabilities, ok := capabilitiesByAgentID[targetID]
		if !ok || !agentHasCapability(capabilities, "cert_install") {
			return false
		}
	}
	return true
}

type previewHTTPRuleNormalizationStore struct {
	ruleStore
	agents                   map[string]storage.AgentRow
	egressProfiles           []storage.EgressProfileRow
	relayListenersByListener map[int]storage.RelayListenerRow
}

func (s previewHTTPRuleNormalizationStore) ListAgents(context.Context) ([]storage.AgentRow, error) {
	rows := make([]storage.AgentRow, 0, len(s.agents))
	for _, row := range s.agents {
		rows = append(rows, row)
	}
	return rows, nil
}

func (s previewHTTPRuleNormalizationStore) ListEgressProfiles(context.Context) ([]storage.EgressProfileRow, error) {
	return append([]storage.EgressProfileRow(nil), s.egressProfiles...), nil
}

func (s previewHTTPRuleNormalizationStore) ListRelayListeners(_ context.Context, agentID string) ([]storage.RelayListenerRow, error) {
	rows := []storage.RelayListenerRow{}
	for _, row := range s.relayListenersByListener {
		if strings.TrimSpace(agentID) != "" && row.AgentID != agentID {
			continue
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func (s previewHTTPRuleNormalizationStore) LoadAgentPluginGenerations(ctx context.Context, agentID, platform string) ([]storage.PluginGeneration, error) {
	providerStore, ok := s.ruleStore.(httpBackendProviderAdmissionStore)
	if !ok {
		return nil, fmt.Errorf("HTTP backend provider admission is unavailable")
	}
	return providerStore.LoadAgentPluginGenerations(ctx, agentID, platform)
}

func (s previewHTTPRuleNormalizationStore) GetPluginInstance(ctx context.Context, instanceID string) (storage.PluginInstanceRow, bool, error) {
	providerStore, ok := s.ruleStore.(httpBackendProviderAdmissionStore)
	if !ok {
		return storage.PluginInstanceRow{}, false, fmt.Errorf("HTTP backend provider admission is unavailable")
	}
	return providerStore.GetPluginInstance(ctx, instanceID)
}

func (s previewHTTPRuleNormalizationStore) GetPluginAgentRuntimeStatusFence(ctx context.Context, operationID, agentID, instanceID string) (storage.PluginAgentRuntimeStatusRow, bool, error) {
	providerStore, ok := s.ruleStore.(httpBackendProviderAdmissionStore)
	if !ok {
		return storage.PluginAgentRuntimeStatusRow{}, false, fmt.Errorf("HTTP backend provider admission is unavailable")
	}
	return providerStore.GetPluginAgentRuntimeStatusFence(ctx, operationID, agentID, instanceID)
}

func previewAgentRows(agents []BackupAgent, agentIDMap map[string]string, existingAgentsByName map[string]storage.AgentRow, existingAgentsByID map[string]storage.AgentRow, cfg config.Config) map[string]storage.AgentRow {
	rows := make(map[string]storage.AgentRow, len(existingAgentsByID)+len(agents)+1)
	for id, row := range existingAgentsByID {
		rows[id] = row
	}
	for _, item := range agents {
		if strings.TrimSpace(item.ID) == "" {
			continue
		}
		resolvedID := strings.TrimSpace(agentIDMap[item.ID])
		if resolvedID == "" {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(item.Mode), "local") && cfg.EnableLocalAgent {
			continue
		}
		if existingRow, ok := existingAgentsByName[item.Name]; ok {
			rows[resolvedID] = existingRow
			continue
		}
		if existingRow, ok := existingAgentsByID[item.ID]; ok {
			rows[resolvedID] = existingRow
			continue
		}
		rows[resolvedID] = storage.AgentRow{
			ID:               resolvedID,
			Name:             strings.TrimSpace(item.Name),
			Platform:         strings.TrimSpace(item.Platform),
			CapabilitiesJSON: marshalJSON(normalizeCapabilities(item.Capabilities), "[]"),
		}
	}
	if cfg.EnableLocalAgent && strings.TrimSpace(cfg.LocalAgentID) != "" {
		if _, exists := rows[cfg.LocalAgentID]; !exists {
			rows[cfg.LocalAgentID] = storage.AgentRow{
				ID:               cfg.LocalAgentID,
				Name:             cfg.LocalAgentID,
				CapabilitiesJSON: marshalJSON(defaultLocalCapabilities, "[]"),
			}
		}
	}
	return rows
}

func previewAgentCapabilities(agents []BackupAgent, agentIDMap map[string]string, existingAgentsByName map[string]storage.AgentRow, existingAgentsByID map[string]storage.AgentRow, cfg config.Config) map[string][]string {
	capabilitiesByAgentID := make(map[string][]string, len(existingAgentsByID)+len(agents)+1)
	for id, row := range existingAgentsByID {
		capabilitiesByAgentID[id] = normalizeCapabilities(parseStringArray(row.CapabilitiesJSON))
	}
	if cfg.EnableLocalAgent && strings.TrimSpace(cfg.LocalAgentID) != "" {
		capabilitiesByAgentID[cfg.LocalAgentID] = append([]string(nil), defaultLocalCapabilities...)
	}
	for _, item := range agents {
		if strings.TrimSpace(item.ID) == "" {
			continue
		}
		resolvedID := strings.TrimSpace(agentIDMap[item.ID])
		if resolvedID == "" {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(item.Mode), "local") && cfg.EnableLocalAgent {
			capabilitiesByAgentID[resolvedID] = append([]string(nil), defaultLocalCapabilities...)
			continue
		}
		if existingRow, ok := existingAgentsByName[item.Name]; ok {
			capabilitiesByAgentID[resolvedID] = normalizeCapabilities(parseStringArray(existingRow.CapabilitiesJSON))
			continue
		}
		if existingRow, ok := existingAgentsByID[item.ID]; ok {
			capabilitiesByAgentID[resolvedID] = normalizeCapabilities(parseStringArray(existingRow.CapabilitiesJSON))
			continue
		}
		capabilitiesByAgentID[resolvedID] = normalizeCapabilities(item.Capabilities)
	}
	return capabilitiesByAgentID
}

func previewListenerIDMap(listeners []BackupRelayListener, existing []storage.RelayListenerRow, agentIDMap map[string]string, certIDMap map[int]int, allocator *configIdentityAllocator, cfg config.Config) map[int]int {
	listenerIDMap := map[int]int{}
	mappedIncoming := map[int]struct{}{}
	defer unmapBackupListenersNotImported(listenerIDMap, listeners, mappedIncoming)
	conflictIndex := map[string]int{}
	grouped := map[string][]storage.RelayListenerRow{}
	for _, row := range existing {
		listener := relayListenerFromRow(row)
		conflictIndex[relayConflictKey(listener.AgentID, listener.Name)] = listener.ID
		grouped[row.AgentID] = append(grouped[row.AgentID], row)
		if listener.ID > 0 {
			listenerIDMap[listener.ID] = listener.ID
		}
	}

	for _, item := range listeners {
		resolvedAgentID, ok := resolveAgentID(item.AgentID, agentIDMap, cfg)
		if !ok {
			continue
		}
		if !backupRelayListenerSupported(item) {
			continue
		}
		conflictKey := relayConflictKey(resolvedAgentID, item.Name)
		if mappedID, ok := conflictIndex[conflictKey]; ok {
			if item.ID > 0 {
				listenerIDMap[item.ID] = mappedID
				mappedIncoming[item.ID] = struct{}{}
			}
			continue
		}
		input := relayListenerInputFromBackup(item, certIDMap)
		if item.CertificateID != nil && input.CertificateID == nil {
			continue
		}
		if len(item.TrustedCACertificateIDs) > 0 && len(pointerIntSlice(input.TrustedCACertificateIDs)) != len(item.TrustedCACertificateIDs) {
			continue
		}
		assignedID := item.ID
		if allocator != nil {
			assignedID = allocator.AllocateListenerID(item.ID)
		}
		normalized, err := normalizeRelayListenerInput(input, RelayListener{}, assignedID, relayNormalizeOptions{})
		if err != nil {
			continue
		}
		normalized.AgentID = resolvedAgentID
		if err := ensureUniqueRelayListen(relayListenersFromRows(grouped[resolvedAgentID]), normalized, 0); err != nil {
			continue
		}
		listenerIDMap[item.ID] = assignedID
		mappedIncoming[item.ID] = struct{}{}
		conflictIndex[conflictKey] = assignedID
		grouped[resolvedAgentID] = append(grouped[resolvedAgentID], relayListenerToRow(normalized))
	}
	return listenerIDMap
}

func relayListenersFromRows(rows []storage.RelayListenerRow) []RelayListener {
	listeners := make([]RelayListener, 0, len(rows))
	for _, row := range rows {
		listeners = append(listeners, relayListenerFromRow(row))
	}
	return listeners
}

func previewRelayListenersByID(existing []storage.RelayListenerRow, incoming []BackupRelayListener, listenerIDMap map[int]int, agentIDMap map[string]string, cfg config.Config) map[int]storage.RelayListenerRow {
	listenersByID := map[int]storage.RelayListenerRow{}
	existingConflictIDs := map[string]int{}
	for _, row := range existing {
		if row.ID > 0 {
			listenersByID[row.ID] = row
			existingConflictIDs[relayConflictKey(row.AgentID, row.Name)] = row.ID
		}
	}
	for _, item := range incoming {
		mappedID, ok := listenerIDMap[item.ID]
		if !ok || mappedID <= 0 {
			continue
		}
		resolvedAgentID, ok := resolveAgentID(item.AgentID, agentIDMap, cfg)
		if !ok {
			continue
		}
		conflictKey := relayConflictKey(resolvedAgentID, item.Name)
		if existingID, exists := existingConflictIDs[conflictKey]; exists && existingID == mappedID {
			continue
		}
		if _, exists := listenersByID[mappedID]; exists {
			continue
		}
		row := relayListenerToRow(RelayListener{
			ID:            mappedID,
			AgentID:       resolvedAgentID,
			Name:          item.Name,
			Enabled:       item.Enabled,
			TransportMode: defaultString(item.TransportMode, "tls_tcp"),
		})
		listenersByID[mappedID] = row
	}
	return listenersByID
}

func appendKnownAgentIDs(known []string, agentIDMap map[string]string) []string {
	seen := make(map[string]struct{}, len(known)+len(agentIDMap))
	out := make([]string, 0, len(known)+len(agentIDMap))
	for _, agentID := range known {
		agentID = strings.TrimSpace(agentID)
		if agentID == "" {
			continue
		}
		if _, ok := seen[agentID]; ok {
			continue
		}
		seen[agentID] = struct{}{}
		out = append(out, agentID)
	}
	for _, agentID := range agentIDMap {
		agentID = strings.TrimSpace(agentID)
		if agentID == "" {
			continue
		}
		if _, ok := seen[agentID]; ok {
			continue
		}
		seen[agentID] = struct{}{}
		out = append(out, agentID)
	}
	return out
}

func previewAgentIDMap(manifest BackupManifest, agents []BackupAgent, existingByName map[string]storage.AgentRow, existingByID map[string]storage.AgentRow, cfg config.Config) map[string]string {
	agentIDMap := map[string]string{}
	for id := range existingByID {
		agentIDMap[id] = id
	}
	if cfg.EnableLocalAgent && strings.TrimSpace(cfg.LocalAgentID) != "" {
		agentIDMap[cfg.LocalAgentID] = cfg.LocalAgentID
	}
	for _, item := range agents {
		if strings.TrimSpace(item.ID) == "" || strings.TrimSpace(item.Name) == "" || strings.TrimSpace(item.AgentToken) == "" {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(item.Mode), "local") && cfg.EnableLocalAgent {
			agentIDMap[item.ID] = cfg.LocalAgentID
			continue
		}
		if existingRow, ok := existingByName[item.Name]; ok {
			agentIDMap[item.ID] = existingRow.ID
			continue
		}
		if existingRow, ok := existingByID[item.ID]; ok {
			agentIDMap[item.ID] = existingRow.ID
			continue
		}
		if trimmed := strings.TrimSpace(item.ID); trimmed != "" {
			agentIDMap[item.ID] = trimmed
		}
	}
	if srcID := strings.TrimSpace(manifest.SourceLocalAgentID); srcID != "" && cfg.EnableLocalAgent {
		agentIDMap[srcID] = cfg.LocalAgentID
	}
	return agentIDMap
}

func (s *backupService) Import(ctx context.Context, archive []byte) (BackupImportResult, error) {
	bundle, err := decodeBackupBundle(archive)
	if err != nil {
		return BackupImportResult{}, err
	}
	if err := validateBackupBundleVersion(bundle); err != nil {
		return BackupImportResult{}, err
	}
	bundle = normalizeLegacyBackupEgressProfiles(bundle)
	snapshot, err := s.captureState(ctx)
	if err != nil {
		return BackupImportResult{}, err
	}
	if s.mutationStore == nil {
		result, err := s.importBundle(ctx, bundle)
		if err != nil {
			if rollbackErr := s.restoreState(ctx, snapshot); rollbackErr != nil {
				return BackupImportResult{}, fmt.Errorf("%v (rollback failed: %v)", err, rollbackErr)
			}
			return BackupImportResult{}, err
		}
		return result, nil
	}

	result, err := s.importBundleWithRevisions(ctx, archive, bundle, snapshot)
	if err != nil {
		if rollbackErr := s.restoreBackupCertificateMaterials(ctx, snapshot, bundle); rollbackErr != nil {
			return BackupImportResult{}, fmt.Errorf("%v (material rollback failed: %v)", err, rollbackErr)
		}
		return BackupImportResult{}, err
	}
	return result, nil
}

var errBackupImportPlanRollback = errors.New("backup import plan rollback")

type backupNestedRevisionStore struct {
	tx       *storage.GormStore
	decision storage.RevisionMutationDecision
}

func (s *backupNestedRevisionStore) WithRevisionMutation(_ context.Context, mutate storage.RevisionMutationFunc) error {
	decision, err := mutate(s.tx)
	if err != nil {
		return err
	}
	s.decision = decision
	return nil
}

func (s *backupNestedRevisionStore) GetIdempotencyRecord(ctx context.Context, scope, key string) (storage.IdempotencyRecordRow, bool, error) {
	return s.tx.GetIdempotencyRecord(ctx, scope, key)
}

func (s *backupService) importBundleWithRevisions(ctx context.Context, archive []byte, bundle BackupBundle, snapshot backupStateSnapshot) (BackupImportResult, error) {
	var plannedAgents modifiedAgentRevisions
	err := s.mutationStore.WithRevisionMutation(ctx, func(tx *storage.GormStore) (storage.RevisionMutationDecision, error) {
		planner := NewBackupService(s.cfg, tx)
		planner.now = s.now
		_, modifiedAgents, err := planner.importBundleTracked(ctx, bundle, false)
		if err != nil {
			return storage.RevisionMutationDecision{}, err
		}
		if err := planner.expandBackupDependencyTargets(ctx, modifiedAgents); err != nil {
			return storage.RevisionMutationDecision{}, err
		}
		plannedAgents = cloneModifiedAgentRevisions(modifiedAgents)
		return storage.RevisionMutationDecision{}, errBackupImportPlanRollback
	})
	if materialErr := s.restoreBackupCertificateMaterials(ctx, snapshot, bundle); materialErr != nil {
		return BackupImportResult{}, materialErr
	}
	if err != nil && !errors.Is(err, errBackupImportPlanRollback) {
		return BackupImportResult{}, err
	}

	archiveDigest := sha256.Sum256(archive)
	var result BackupImportResult
	err = s.mutationStore.WithRevisionMutation(ctx, func(tx *storage.GormStore) (storage.RevisionMutationDecision, error) {
		transactionService := NewBackupService(s.cfg, tx)
		transactionService.now = s.now
		imported, modifiedAgents, err := transactionService.importBundleTracked(ctx, bundle, false)
		if err != nil {
			return storage.RevisionMutationDecision{}, err
		}
		if err := transactionService.expandBackupDependencyTargets(ctx, modifiedAgents); err != nil {
			return storage.RevisionMutationDecision{}, err
		}
		if !modifiedAgentRevisionSetsEqual(plannedAgents, modifiedAgents) {
			return storage.RevisionMutationDecision{}, fmt.Errorf("backup accepted agent set changed during import planning")
		}
		result = imported
		if len(modifiedAgents) == 0 {
			return storage.RevisionMutationDecision{}, nil
		}

		targets := backupRevisionTargets(s.cfg, modifiedAgents)
		nestedStore := &backupNestedRevisionStore{tx: tx}
		executor := newRevisionExecutor(
			s.cfg,
			nestedStore,
			revision.WithSnapshotBuilder(revision.SnapshotBuilderFunc(buildAgentSettingsSnapshot)),
		)
		mutationApplied := false
		_, err = executor.Execute(ctx, revision.MutationRequest{
			Kind:             "backup.import",
			DependencyAction: revision.DependencyActionApply,
			Request: map[string]any{
				"archive_sha256": fmt.Sprintf("%x", archiveDigest[:]),
				"agents":         sortedModifiedAgentIDs(modifiedAgents),
			},
			Targets: targets,
			ResourceState: func(context.Context, *storage.GormStore, revision.Target) (any, error) {
				return mutationApplied, nil
			},
			ReplayExtra: func() map[string]any {
				return map[string]any{
					"manifest": result.Manifest,
					"summary":  result.Summary,
					"report":   result.Report,
				}
			},
			Mutate: func(mutateCtx context.Context, mutationStore *storage.GormStore, revisions map[string]int64) error {
				mutationApplied = true
				rows, err := mutationStore.ListAgents(mutateCtx)
				if err != nil {
					return err
				}
				updatedAgents := make(map[string]struct{}, len(rows))
				for _, row := range rows {
					revisionNumber, ok := revisions[row.ID]
					if !ok {
						continue
					}
					row.DesiredRevision = int(revisionNumber)
					if err := mutationStore.SaveAgent(mutateCtx, row); err != nil {
						return err
					}
					updatedAgents[row.ID] = struct{}{}
				}
				if s.cfg.EnableLocalAgent {
					localRevision, hasLocalRevision := revisions[s.cfg.LocalAgentID]
					_, localUpdated := updatedAgents[s.cfg.LocalAgentID]
					if hasLocalRevision && !localUpdated {
						state, err := mutationStore.LoadLocalAgentState(mutateCtx)
						if err != nil {
							return err
						}
						localRow := localAgentSettingsRow(s.cfg, state)
						localRow.DesiredRevision = int(localRevision)
						if err := mutationStore.SaveAgent(mutateCtx, localRow); err != nil {
							return err
						}
					}
				}
				return nil
			},
		})
		if err != nil {
			return storage.RevisionMutationDecision{}, err
		}
		return nestedStore.decision, nil
	})
	if err != nil {
		return BackupImportResult{}, err
	}
	return result, nil
}

func backupRevisionTargets(cfg config.Config, modifiedAgents modifiedAgentRevisions) []revision.Target {
	agentIDs := sortedModifiedAgentIDs(modifiedAgents)
	targets := make([]revision.Target, 0, len(agentIDs))
	for _, agentID := range agentIDs {
		target := revisionTimeoutTarget(cfg, agentID)
		if cfg.EnableLocalAgent && agentID == cfg.LocalAgentID {
			target.Local = true
			target.Capabilities = append([]string(nil), defaultLocalCapabilities...)
		}
		targets = append(targets, target)
	}
	return targets
}

func sortedModifiedAgentIDs(modifiedAgents modifiedAgentRevisions) []string {
	agentIDs := make([]string, 0, len(modifiedAgents))
	for agentID := range modifiedAgents {
		agentIDs = append(agentIDs, agentID)
	}
	slices.Sort(agentIDs)
	return agentIDs
}

func cloneModifiedAgentRevisions(input modifiedAgentRevisions) modifiedAgentRevisions {
	result := make(modifiedAgentRevisions, len(input))
	for agentID, revisionNumber := range input {
		result[agentID] = revisionNumber
	}
	return result
}

func modifiedAgentRevisionSetsEqual(left, right modifiedAgentRevisions) bool {
	if len(left) != len(right) {
		return false
	}
	for agentID := range left {
		if _, ok := right[agentID]; !ok {
			return false
		}
	}
	return true
}

func (s *backupService) expandBackupDependencyTargets(ctx context.Context, modifiedAgents modifiedAgentRevisions) error {
	for {
		added := false
		for _, agentID := range sortedModifiedAgentIDs(modifiedAgents) {
			var snapshot storage.Snapshot
			var err error
			if s.cfg.EnableLocalAgent && agentID == s.cfg.LocalAgentID {
				localStore, ok := s.store.(interface {
					LoadLocalSnapshot(context.Context, string) (storage.Snapshot, error)
				})
				if !ok {
					return fmt.Errorf("backup local snapshot store is unavailable")
				}
				snapshot, err = localStore.LoadLocalSnapshot(ctx, agentID)
			} else {
				row, findErr := backupAgentRowByID(ctx, s.store, agentID)
				if findErr != nil {
					return findErr
				}
				snapshot, err = s.store.LoadAgentSnapshot(ctx, agentID, storage.AgentSnapshotInput{
					DesiredVersion: row.DesiredVersion, DesiredRevision: row.DesiredRevision,
					CurrentRevision: row.CurrentRevision, Platform: row.Platform,
				})
			}
			if err != nil {
				return err
			}
			for _, listener := range snapshot.RelayListeners {
				owner := strings.TrimSpace(listener.AgentID)
				if owner == "" {
					continue
				}
				if _, exists := modifiedAgents[owner]; exists {
					continue
				}
				modifiedAgents[owner] = 1
				added = true
			}
		}
		if !added {
			return nil
		}
	}
}

func backupAgentRowByID(ctx context.Context, store backupStore, agentID string) (storage.AgentRow, error) {
	rows, err := store.ListAgents(ctx)
	if err != nil {
		return storage.AgentRow{}, err
	}
	for _, row := range rows {
		if row.ID == agentID {
			return row, nil
		}
	}
	return storage.AgentRow{}, fmt.Errorf("backup dependency agent %q was not found", agentID)
}

func (s *backupService) restoreBackupCertificateMaterials(ctx context.Context, snapshot backupStateSnapshot, bundle BackupBundle) error {
	materialRows := make([]storage.ManagedCertificateRow, 0, len(bundle.Materials))
	seen := map[string]struct{}{}
	for _, material := range bundle.Materials {
		domain := strings.TrimSpace(material.Domain)
		if domain == "" {
			continue
		}
		if _, ok := seen[domain]; ok {
			continue
		}
		seen[domain] = struct{}{}
		materialRows = append(materialRows, storage.ManagedCertificateRow{Domain: domain})
	}
	if err := s.store.CleanupManagedCertificateMaterial(ctx, materialRows, nil); err != nil {
		return err
	}
	for domain, material := range snapshot.certificateMaterials {
		if err := s.store.SaveManagedCertificateMaterial(ctx, domain, material); err != nil {
			return err
		}
	}
	return nil
}

// exportBundle builds the v2 package: services.json plus every non-rule
// resource. It never reads the rule-era tables.
func (s *backupService) exportBundle(ctx context.Context) (BackupBundle, error) {
	bundle, excludedRelayIDs, excludedEgressIDs, err := s.exportSharedResources(ctx)
	if err != nil {
		return BackupBundle{}, err
	}
	services, err := s.store.ListServices(ctx)
	if err != nil {
		return BackupBundle{}, err
	}
	bundle.Services = []BackupService{}
	exportedServiceIDs := map[int]struct{}{}
	for _, service := range services {
		if service.State.Deletion != nil && service.State.Deletion.Pending {
			continue
		}
		if backupRuleReferencesExcludedResource(storage.ServiceRelayLayers(service), service.EgressProfileID, excludedRelayIDs, excludedEgressIDs) {
			continue
		}
		service.EntryToken = ""
		if cutover := service.State.Cutover; cutover != nil && cutover.Previous != nil {
			// Entry tokens identify runtime entries of this control plane;
			// they are never exported.
			scrubbed := *cutover
			previous := *cutover.Previous
			previous.EntryToken = ""
			previous.Config.EntryToken = ""
			scrubbed.Previous = &previous
			service.State.Cutover = &scrubbed
		}
		bundle.Services = append(bundle.Services, service)
		exportedServiceIDs[service.ID] = struct{}{}
	}
	for index := range bundle.RelayListeners {
		owner := bundle.RelayListeners[index].ManagedByServiceID
		if owner == nil {
			continue
		}
		if _, exported := exportedServiceIDs[*owner]; !exported {
			bundle.RelayListeners[index].ManagedByServiceID = nil
		}
	}
	bundle.Manifest = s.backupManifest(BackupPackageVersion, bundle)
	return bundle, nil
}

// ExportLegacyV1Backup writes a rule-era (package_version 1) backup from the
// rules/l4_rules tables, in exactly the format v1 Import/Preview accept. The
// one-time service center migration uses it for its pre-migration logical
// backup, while the rule-era tables still exist; it needs neither the services
// table nor a revision mutation.
func ExportLegacyV1Backup(ctx context.Context, cfg config.Config, store *storage.GormStore) ([]byte, string, error) {
	return NewBackupService(cfg, store).ExportLegacyV1(ctx)
}

// ExportLegacyV1 is ExportLegacyV1Backup on an existing backup service.
func (s *backupService) ExportLegacyV1(ctx context.Context) ([]byte, string, error) {
	bundle, err := s.exportLegacyV1Bundle(ctx)
	if err != nil {
		return nil, "", err
	}
	archive, err := encodeBackupBundle(bundle)
	if err != nil {
		return nil, "", err
	}
	filename := fmt.Sprintf("nre-backup-v1-%s.tar.gz", bundle.Manifest.ExportedAt.UTC().Format("20060102T150405Z"))
	return archive, filename, nil
}

// legacyRuleRowReader reads the rule-era tables before the service center
// migration removes them.
type legacyRuleRowReader interface {
	ListLegacyRuleRows(context.Context) ([]storage.HTTPRuleRow, []storage.L4RuleRow, error)
}

func (s *backupService) exportLegacyV1Bundle(ctx context.Context) (BackupBundle, error) {
	bundle, excludedRelayIDs, excludedEgressIDs, err := s.exportSharedResources(ctx)
	if err != nil {
		return BackupBundle{}, err
	}
	legacy, ok := s.store.(legacyRuleRowReader)
	if !ok {
		return BackupBundle{}, fmt.Errorf("%w: rule-era tables are not readable by this store", ErrInvalidArgument)
	}
	// Every rule-era row is exported, including rows of agents that were
	// deleted earlier: the archive is the only pre-migration copy on
	// databases without a VACUUM INTO snapshot.
	ruleRows, l4Rows, err := legacy.ListLegacyRuleRows(ctx)
	if err != nil {
		return BackupBundle{}, err
	}
	// Rows of known agents come first in the agent order the rule-era export
	// used; rows of unknown (deleted) agents follow, ordered by agent and id.
	knownAgentIDs, err := allKnownAgentIDs(ctx, s.cfg, s.store)
	if err != nil {
		return BackupBundle{}, err
	}
	agentOrder := make(map[string]int, len(knownAgentIDs))
	for index, agentID := range knownAgentIDs {
		agentOrder[agentID] = index
	}
	rank := func(agentID string) int {
		if index, ok := agentOrder[agentID]; ok {
			return index
		}
		return len(agentOrder)
	}
	sort.SliceStable(ruleRows, func(i, j int) bool { return rank(ruleRows[i].AgentID) < rank(ruleRows[j].AgentID) })
	sort.SliceStable(l4Rows, func(i, j int) bool { return rank(l4Rows[i].AgentID) < rank(l4Rows[j].AgentID) })
	bundle.HTTPRules = []BackupHTTPRule{}
	bundle.L4Rules = []BackupL4Rule{}
	for _, row := range ruleRows {
		rule := httpRuleFromRow(row)
		if backupRuleReferencesExcludedResource(rule.RelayLayers, rule.EgressProfileID, excludedRelayIDs, excludedEgressIDs) {
			continue
		}
		bundle.HTTPRules = append(bundle.HTTPRules, backupHTTPRuleFromRule(rule))
	}
	for _, row := range l4Rows {
		rule := l4RuleFromRow(row)
		if !backupL4ListenModeSupported(rule.ListenMode) || backupRuleReferencesExcludedResource(rule.RelayLayers, rule.EgressProfileID, excludedRelayIDs, excludedEgressIDs) {
			continue
		}
		bundle.L4Rules = append(bundle.L4Rules, backupL4RuleFromRule(rule))
	}
	// v1 listeners never carry service ownership.
	for index := range bundle.RelayListeners {
		bundle.RelayListeners[index].ManagedByServiceID = nil
	}
	bundle.Manifest = s.backupManifest(BackupPackageVersionV1, bundle)
	return bundle, nil
}

func (s *backupService) backupManifest(version int, bundle BackupBundle) BackupManifest {
	return BackupManifest{
		PackageVersion:       version,
		SourceArchitecture:   BackupSourceArchitectureGo,
		SourceAppVersion:     backupAppVersion(),
		SourceLocalAgentID:   s.cfg.LocalAgentID,
		ExportedAt:           s.now().UTC(),
		IncludesCertificates: len(bundle.Materials) > 0,
		Counts:               backupBundleCounts(bundle),
	}
}

func backupBundleCounts(bundle BackupBundle) BackupCounts {
	return BackupCounts{
		Agents:           len(bundle.Agents),
		Services:         len(bundle.Services),
		HTTPRules:        len(bundle.HTTPRules),
		L4Rules:          len(bundle.L4Rules),
		EgressProfiles:   len(bundle.EgressProfiles),
		RelayListeners:   len(bundle.RelayListeners),
		Certificates:     len(bundle.Certificates),
		VersionPolicies:  len(bundle.VersionPolicies),
		TrafficPolicies:  len(bundle.TrafficPolicies),
		TrafficBaselines: len(bundle.TrafficBaselines),
		AlertRules:       len(bundle.AlertRules),
	}
}

// exportSharedResources exports everything except services and rules, and
// returns the IDs of relay listeners and egress profiles that are not
// exported (unsupported types) so referencing services/rules can be skipped.
func (s *backupService) exportSharedResources(ctx context.Context) (BackupBundle, map[int]struct{}, map[int]struct{}, error) {
	agentRows, err := s.store.ListAgents(ctx)
	if err != nil {
		return BackupBundle{}, nil, nil, err
	}
	egressRows, err := s.store.ListEgressProfiles(ctx)
	if err != nil {
		return BackupBundle{}, nil, nil, err
	}
	listenerRows, err := s.store.ListRelayListeners(ctx, "")
	if err != nil {
		return BackupBundle{}, nil, nil, err
	}
	excludedEgressIDs := make(map[int]struct{})
	for _, row := range egressRows {
		if !egressProfileTypeNameSupported(row.Type) {
			excludedEgressIDs[row.ID] = struct{}{}
		}
	}
	excludedRelayIDs := make(map[int]struct{})
	for _, row := range listenerRows {
		if !relayListenerRowSupported(row) {
			excludedRelayIDs[row.ID] = struct{}{}
		}
	}

	bundle := BackupBundle{
		Agents:           make([]BackupAgent, 0, len(agentRows)),
		EgressProfiles:   []BackupEgressProfile{},
		RelayListeners:   []BackupRelayListener{},
		Certificates:     []BackupCertificate{},
		VersionPolicies:  []BackupVersionPolicy{},
		TrafficPolicies:  []BackupTrafficPolicy{},
		TrafficBaselines: []BackupTrafficBaseline{},
		AlertRules:       []BackupAlertRule{},
		Materials:        []BackupCertificateFile{},
	}

	for _, row := range agentRows {
		bundle.Agents = append(bundle.Agents, backupAgentFromRow(row))
	}

	for _, row := range egressRows {
		if !egressProfileTypeNameSupported(row.Type) {
			continue
		}
		profile, err := backupEgressProfileFromRow(row)
		if err != nil {
			return BackupBundle{}, nil, nil, err
		}
		bundle.EgressProfiles = append(bundle.EgressProfiles, profile)
	}

	for _, row := range listenerRows {
		if !relayListenerRowSupported(row) {
			continue
		}
		bundle.RelayListeners = append(bundle.RelayListeners, backupRelayListenerFromRow(row))
	}

	certRows, err := s.store.ListManagedCertificates(ctx)
	if err != nil {
		return BackupBundle{}, nil, nil, err
	}
	for _, row := range certRows {
		cert := managedCertificateFromRow(row)
		bundle.Certificates = append(bundle.Certificates, cert)
		material, ok, loadErr := s.store.LoadManagedCertificateMaterial(ctx, cert.Domain)
		if loadErr != nil {
			return BackupBundle{}, nil, nil, loadErr
		}
		if ok && strings.TrimSpace(material.CertPEM) != "" && strings.TrimSpace(material.KeyPEM) != "" {
			bundle.Materials = append(bundle.Materials, BackupCertificateFile{
				Domain:  cert.Domain,
				CertPEM: material.CertPEM,
				KeyPEM:  material.KeyPEM,
			})
		}
	}

	policyRows, err := s.store.ListVersionPolicies(ctx)
	if err != nil {
		return BackupBundle{}, nil, nil, err
	}
	for _, row := range policyRows {
		bundle.VersionPolicies = append(bundle.VersionPolicies, versionPolicyFromRow(row))
	}

	trafficPolicies, err := s.store.ListTrafficPolicies(ctx)
	if err != nil {
		return BackupBundle{}, nil, nil, err
	}
	for _, row := range trafficPolicies {
		bundle.TrafficPolicies = append(bundle.TrafficPolicies, backupTrafficPolicyFromRow(row))
	}

	trafficBaselines, err := s.store.ListTrafficBaselines(ctx)
	if err != nil {
		return BackupBundle{}, nil, nil, err
	}
	for _, row := range trafficBaselines {
		bundle.TrafficBaselines = append(bundle.TrafficBaselines, backupTrafficBaselineFromRow(row))
	}
	if ruleStore, ok := s.store.(backupAlertRuleStore); ok {
		alertRuleRows, err := ruleStore.ListAlertRules(ctx)
		if err != nil {
			return BackupBundle{}, nil, nil, err
		}
		for _, row := range alertRuleRows {
			bundle.AlertRules = append(bundle.AlertRules, backupAlertRuleFromRow(row))
		}
	}
	return bundle, excludedRelayIDs, excludedEgressIDs, nil
}

func (s *backupService) importBundle(ctx context.Context, bundle BackupBundle) (BackupImportResult, error) {
	result, _, err := s.importBundleTracked(ctx, bundle, true)
	return result, err
}

func (s *backupService) importBundleTracked(ctx context.Context, bundle BackupBundle, bumpLegacyDesired bool) (BackupImportResult, modifiedAgentRevisions, error) {
	bundle = normalizeLegacyBackupEgressProfiles(bundle)
	result := newBackupImportResult(bundle.Manifest)
	modifiedAgents := modifiedAgentRevisions{}

	agentRows, err := s.store.ListAgents(ctx)
	if err != nil {
		return BackupImportResult{}, nil, err
	}
	downloadRelays := make(map[string]int)
	agentIDMap, err := s.importAgents(ctx, agentRows, bundle.Agents, &result, modifiedAgents, downloadRelays)
	if err != nil {
		return BackupImportResult{}, nil, err
	}

	if srcID := strings.TrimSpace(bundle.Manifest.SourceLocalAgentID); srcID != "" && s.cfg.EnableLocalAgent {
		if _, mapped := agentIDMap[srcID]; !mapped {
			agentIDMap[srcID] = s.cfg.LocalAgentID
		}
	}

	allocator, err := newConfigIdentityAllocatorFromStore(ctx, s.cfg, s.store)
	if err != nil {
		return BackupImportResult{}, nil, err
	}

	certRows, err := s.store.ListManagedCertificates(ctx)
	if err != nil {
		return BackupImportResult{}, nil, err
	}
	certIDMap, err := s.importCertificates(ctx, certRows, bundle.Certificates, bundle.Materials, agentIDMap, &result, modifiedAgents, allocator)
	if err != nil {
		return BackupImportResult{}, nil, err
	}

	egressProfileIDMap, err := s.importEgressProfiles(ctx, bundle.EgressProfiles, &result, allocator)
	if err != nil {
		return BackupImportResult{}, nil, err
	}

	listenerRows, err := s.store.ListRelayListeners(ctx, "")
	if err != nil {
		return BackupImportResult{}, nil, err
	}
	listenerIDMap, importedListeners, err := s.importRelayListeners(ctx, listenerRows, bundle.RelayListeners, agentIDMap, certIDMap, &result, modifiedAgents, allocator)
	if err != nil {
		return BackupImportResult{}, nil, err
	}

	policyRows, err := s.store.ListVersionPolicies(ctx)
	if err != nil {
		return BackupImportResult{}, nil, err
	}
	if err := s.importVersionPolicies(ctx, policyRows, bundle.VersionPolicies, &result); err != nil {
		return BackupImportResult{}, nil, err
	}

	if err := s.importTrafficPolicies(ctx, bundle.TrafficPolicies, agentIDMap, &result); err != nil {
		return BackupImportResult{}, nil, err
	}
	if err := s.importTrafficBaselines(ctx, bundle.TrafficBaselines, agentIDMap, &result); err != nil {
		return BackupImportResult{}, nil, err
	}

	existingServicesBeforeImport, err := s.store.ListServices(ctx)
	if err != nil {
		return BackupImportResult{}, nil, err
	}
	serviceIDMap, err := s.importServices(ctx, bundle, agentIDMap, listenerIDMap, importedListeners, egressProfileIDMap, &result, modifiedAgents, allocator)
	if err != nil {
		return BackupImportResult{}, nil, err
	}
	if err := s.importAlertRules(ctx, bundle.AlertRules, agentIDMap, serviceIDMap, bundle.Services, existingServicesBeforeImport, &result); err != nil {
		return BackupImportResult{}, nil, err
	}
	if err := s.restoreDownloadRelays(ctx, downloadRelays, listenerIDMap, importedListeners); err != nil {
		return BackupImportResult{}, nil, err
	}
	if bumpLegacyDesired {
		if err := s.bumpModifiedAgents(ctx, modifiedAgents); err != nil {
			return BackupImportResult{}, nil, err
		}
	}

	return result, modifiedAgents, nil
}

func (s *backupService) bumpModifiedAgents(ctx context.Context, modifiedAgents modifiedAgentRevisions) error {
	rows, err := s.store.ListAgents(ctx)
	if err != nil {
		return err
	}
	rowsByID := make(map[string]storage.AgentRow, len(rows))
	for _, row := range rows {
		rowsByID[row.ID] = row
	}

	for agentID, importedRevision := range modifiedAgents {
		if s.cfg.EnableLocalAgent && agentID == s.cfg.LocalAgentID {
			continue
		}
		row, ok := rowsByID[agentID]
		if !ok {
			continue
		}
		nextDesired := row.CurrentRevision + 1
		if importedRevision > nextDesired {
			nextDesired = importedRevision
		}
		if row.DesiredRevision < nextDesired {
			row.DesiredRevision = nextDesired
			if err := s.store.SaveAgent(ctx, row); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *backupService) importAgents(ctx context.Context, existing []storage.AgentRow, incoming []BackupAgent, result *BackupImportResult, modifiedAgents modifiedAgentRevisions, downloadRelays map[string]int) (map[string]string, error) {
	agentIDMap := map[string]string{}
	existingByID := make(map[string]storage.AgentRow, len(existing))
	existingByName := make(map[string]storage.AgentRow, len(existing))
	for _, row := range existing {
		existingByID[row.ID] = row
		existingByName[row.Name] = row
		agentIDMap[row.ID] = row.ID
	}
	if s.cfg.EnableLocalAgent {
		agentIDMap[s.cfg.LocalAgentID] = s.cfg.LocalAgentID
		if strings.TrimSpace(s.cfg.LocalAgentName) != "" {
			existingByName[s.cfg.LocalAgentName] = storage.AgentRow{ID: s.cfg.LocalAgentID, Name: s.cfg.LocalAgentName}
		}
	}

	for _, item := range incoming {
		key := strings.TrimSpace(item.Name)
		if key == "" {
			key = strings.TrimSpace(item.ID)
		}
		if strings.TrimSpace(item.ID) == "" || strings.TrimSpace(item.Name) == "" || strings.TrimSpace(item.AgentToken) == "" {
			result.addSkippedInvalid("agent", key, "agent id, name, and agent_token are required")
			continue
		}
		if strings.EqualFold(strings.TrimSpace(item.Mode), "local") && s.cfg.EnableLocalAgent {
			if item.ID != s.cfg.LocalAgentID {
				agentIDMap[item.ID] = s.cfg.LocalAgentID
			}
			result.addSkippedConflict("agent", item.Name, "local agent remapped to target")
			continue
		}
		if existingRow, ok := existingByName[item.Name]; ok {
			agentIDMap[item.ID] = existingRow.ID
			result.addSkippedConflict("agent", item.Name, "agent name already exists")
			continue
		}
		if existingRow, ok := existingByID[item.ID]; ok {
			agentIDMap[item.ID] = existingRow.ID
			result.addSkippedConflict("agent", item.Name, "agent id already exists")
			continue
		}
		row := storage.AgentRow{
			ID:                     strings.TrimSpace(item.ID),
			Name:                   strings.TrimSpace(item.Name),
			AgentURL:               strings.TrimSpace(item.AgentURL),
			AgentToken:             strings.TrimSpace(item.AgentToken),
			Version:                strings.TrimSpace(item.Version),
			Platform:               strings.TrimSpace(item.Platform),
			RuntimePackageVersion:  strings.TrimSpace(item.RuntimePackageVersion),
			RuntimePackagePlatform: strings.TrimSpace(item.RuntimePackagePlatform),
			RuntimePackageArch:     strings.TrimSpace(item.RuntimePackageArch),
			RuntimePackageSHA256:   strings.TrimSpace(item.RuntimePackageSHA256),
			DesiredVersion:         strings.TrimSpace(item.DesiredVersion),
			DesiredRevision:        item.DesiredRevision,
			OutboundProxyURL:       strings.TrimSpace(item.OutboundProxyURL),
			TrafficStatsInterval:   strings.TrimSpace(item.TrafficStatsInterval),
			TagsJSON:               marshalJSON(normalizeTags(item.Tags), "[]"),
			CapabilitiesJSON:       marshalJSON(normalizeCapabilities(item.Capabilities), "[]"),
			Mode:                   strings.TrimSpace(item.Mode),
			DdnsConfigJSON:         marshalDDNSConfigJSON(item.DdnsConfig),
		}
		if err := s.store.SaveAgent(ctx, row); err != nil {
			return nil, err
		}
		existingByID[row.ID] = row
		existingByName[row.Name] = row
		if item.DownloadRelayListenerID > 0 {
			downloadRelays[row.ID] = item.DownloadRelayListenerID
		}
		agentIDMap[item.ID] = row.ID
		result.addImported("agent", row.Name)
		modifiedRevision := row.DesiredRevision
		if modifiedRevision < 1 {
			modifiedRevision = 1
		}
		modifiedAgents[row.ID] = modifiedRevision
	}
	return agentIDMap, nil
}

func (s *backupService) importCertificates(ctx context.Context, existing []storage.ManagedCertificateRow, incoming []BackupCertificate, materials []BackupCertificateFile, agentIDMap map[string]string, result *BackupImportResult, modifiedAgents modifiedAgentRevisions, allocator *configIdentityAllocator) (map[int]int, error) {
	certSvc := newCertificateServiceWithRenewal(s.cfg, s.store, nil)
	certIDMap := map[int]int{}
	existingByDomain := make(map[string]ManagedCertificate, len(existing))
	maxRevision := 0
	for _, row := range existing {
		cert := managedCertificateFromRow(row)
		existingByDomain[cert.Domain] = cert
		if row.Revision > maxRevision {
			maxRevision = row.Revision
		}
		certIDMap[cert.ID] = cert.ID
	}

	materialByDomain := make(map[string]BackupCertificateFile, len(materials))
	for _, material := range materials {
		materialByDomain[strings.TrimSpace(material.Domain)] = material
	}

	nextRows := append([]storage.ManagedCertificateRow(nil), existing...)
	pendingMaterials := []BackupCertificateFile{}
	for _, item := range incoming {
		key := strings.TrimSpace(item.Domain)
		if key == "" {
			key = fmt.Sprintf("#%d", item.ID)
		}
		if existingCert, ok := existingByDomain[item.Domain]; ok {
			if isSystemRelayCACertificate(existingCert) && isSystemRelayCACertificate(item) {
				targetIDs, ok := remapAgentIDs(item.TargetAgentIDs, agentIDMap)
				if !ok {
					delete(certIDMap, item.ID)
					result.addSkippedInvalid("certificate", key, "certificate references unknown agent")
					continue
				}
				material, hasMaterial := materialByDomain[item.Domain]
				if !hasMaterial || strings.TrimSpace(material.CertPEM) == "" || strings.TrimSpace(material.KeyPEM) == "" {
					delete(certIDMap, item.ID)
					result.addSkippedMissingMaterial("certificate", key, "certificate material missing from backup")
					continue
				}
				blocked, err := s.systemRelayCAReplacementBlocked(ctx, existing, existingCert, material)
				if err != nil {
					return nil, err
				}
				if blocked {
					delete(certIDMap, item.ID)
					result.addSkippedConflict("certificate", key, backupSystemRelayCAReplacementConflictReason)
					continue
				}
				input := ManagedCertificateInput{
					Domain:          backupStringPtr(item.Domain),
					Enabled:         backupBoolPtr(item.Enabled),
					Scope:           backupStringPtr(item.Scope),
					IssuerMode:      backupStringPtr(item.IssuerMode),
					TargetAgentIDs:  &targetIDs,
					Status:          backupStringPtr(item.Status),
					LastIssueAt:     backupStringPtr(item.LastIssueAt),
					LastError:       backupStringPtr(item.LastError),
					MaterialHash:    backupStringPtr(item.MaterialHash),
					AgentReports:    &item.AgentReports,
					ACMEInfo:        &item.ACMEInfo,
					Tags:            &item.Tags,
					Usage:           backupStringPtr(item.Usage),
					CertificateType: backupStringPtr(item.CertificateType),
					SelfSigned:      backupBoolPtr(item.SelfSigned),
				}
				normalized, err := normalizeManagedCertificateInput(input, existingCert, existingCert.ID, s.cfg.LocalAgentID, true)
				if err != nil {
					delete(certIDMap, item.ID)
					result.addSkippedInvalid("certificate", key, err.Error())
					continue
				}
				normalized = canonicalizeSystemRelayCACertificate(normalized)
				normalized.ID = existingCert.ID
				normalized.TargetAgentIDs = targetIDs
				normalized.Revision = allocator.AllocateRevisionForTargets(targetIDs, maxRevision)
				if normalized.Revision > maxRevision {
					maxRevision = normalized.Revision
				}
				for _, targetID := range targetIDs {
					recordModifiedAgentRevision(modifiedAgents, targetID, normalized.Revision)
				}
				normalized.MaterialHash = hashManagedCertificateMaterial(strings.TrimSpace(material.CertPEM), strings.TrimSpace(material.KeyPEM))
				replaced := false
				for index, row := range nextRows {
					if row.ID == existingCert.ID {
						nextRows[index] = managedCertificateToRow(normalized)
						replaced = true
						break
					}
				}
				if !replaced {
					nextRows = append(nextRows, managedCertificateToRow(normalized))
				}
				existingByDomain[normalized.Domain] = normalized
				certIDMap[item.ID] = existingCert.ID
				pendingMaterials = append(pendingMaterials, BackupCertificateFile{
					Domain:  normalized.Domain,
					CertPEM: material.CertPEM,
					KeyPEM:  material.KeyPEM,
				})
				result.addImported("certificate", key)
				continue
			}
			certIDMap[item.ID] = existingCert.ID
			result.addSkippedConflict("certificate", key, "certificate domain already exists")
			continue
		}

		targetIDs, ok := remapAgentIDs(item.TargetAgentIDs, agentIDMap)
		if !ok {
			result.addSkippedInvalid("certificate", key, "certificate references unknown agent")
			continue
		}

		input := ManagedCertificateInput{
			Domain:          backupStringPtr(item.Domain),
			Enabled:         backupBoolPtr(item.Enabled),
			Scope:           backupStringPtr(item.Scope),
			IssuerMode:      backupStringPtr(item.IssuerMode),
			TargetAgentIDs:  &targetIDs,
			Status:          backupStringPtr(item.Status),
			LastIssueAt:     backupStringPtr(item.LastIssueAt),
			LastError:       backupStringPtr(item.LastError),
			MaterialHash:    backupStringPtr(item.MaterialHash),
			AgentReports:    &item.AgentReports,
			ACMEInfo:        &item.ACMEInfo,
			Tags:            &item.Tags,
			Usage:           backupStringPtr(item.Usage),
			CertificateType: backupStringPtr(item.CertificateType),
			SelfSigned:      backupBoolPtr(item.SelfSigned),
		}
		normalized, err := normalizeManagedCertificateInput(input, ManagedCertificate{}, 0, s.cfg.LocalAgentID, true)
		if err != nil {
			result.addSkippedInvalid("certificate", key, err.Error())
			continue
		}
		normalized.TargetAgentIDs = targetIDs
		if err := assertManagedCertificateMutationAllowed(nil, normalized); err != nil {
			result.addSkippedInvalid("certificate", key, err.Error())
			continue
		}
		if err := assertManagedCertificateTargetingAllowed(s.cfg, normalized); err != nil {
			result.addSkippedInvalid("certificate", key, err.Error())
			continue
		}
		if err := certSvc.assertCertificateDistributionTargetsAllowed(ctx, normalized); err != nil {
			result.addSkippedInvalid("certificate", key, err.Error())
			continue
		}

		material, hasMaterial := materialByDomain[item.Domain]
		if certificateRequiresMaterial(normalized) && (!hasMaterial || strings.TrimSpace(material.CertPEM) == "" || strings.TrimSpace(material.KeyPEM) == "") {
			result.addSkippedMissingMaterial("certificate", key, "certificate material missing from backup")
			continue
		}

		assignedID := allocator.AllocateCertificateID(item.ID)
		certIDMap[item.ID] = assignedID
		normalized.ID = assignedID
		normalized.Revision = allocator.AllocateRevisionForTargets(targetIDs, maxRevision)
		if normalized.Revision > maxRevision {
			maxRevision = normalized.Revision
		}
		for _, targetID := range targetIDs {
			recordModifiedAgentRevision(modifiedAgents, targetID, normalized.Revision)
		}
		if hasMaterial {
			normalized.MaterialHash = hashManagedCertificateMaterial(strings.TrimSpace(material.CertPEM), strings.TrimSpace(material.KeyPEM))
			pendingMaterials = append(pendingMaterials, BackupCertificateFile{
				Domain:  normalized.Domain,
				CertPEM: material.CertPEM,
				KeyPEM:  material.KeyPEM,
			})
		}
		nextRows = append(nextRows, managedCertificateToRow(normalized))
		existingByDomain[normalized.Domain] = normalized
		result.addImported("certificate", key)
	}

	if !managedCertificateRowsEqual(existing, nextRows) {
		if err := s.store.SaveManagedCertificates(ctx, nextRows); err != nil {
			return nil, err
		}
	}
	for _, material := range pendingMaterials {
		if err := s.store.SaveManagedCertificateMaterial(ctx, material.Domain, storage.ManagedCertificateBundle{
			Domain:  material.Domain,
			CertPEM: material.CertPEM,
			KeyPEM:  material.KeyPEM,
		}); err != nil {
			return nil, err
		}
	}
	return certIDMap, nil
}

func (s *backupService) systemRelayCAReplacementBlocked(ctx context.Context, existing []storage.ManagedCertificateRow, existingCert ManagedCertificate, incomingMaterial BackupCertificateFile) (bool, error) {
	currentMaterial, ok, err := s.store.LoadManagedCertificateMaterial(ctx, existingCert.Domain)
	if err != nil {
		return false, err
	}
	if !ok || strings.TrimSpace(currentMaterial.CertPEM) == "" || strings.TrimSpace(currentMaterial.KeyPEM) == "" {
		return false, nil
	}
	if strings.TrimSpace(currentMaterial.CertPEM) == strings.TrimSpace(incomingMaterial.CertPEM) && strings.TrimSpace(currentMaterial.KeyPEM) == strings.TrimSpace(incomingMaterial.KeyPEM) {
		return false, nil
	}

	for _, row := range existing {
		cert := managedCertificateFromRow(row)
		if cert.ID == existingCert.ID {
			continue
		}
		material, ok, err := s.store.LoadManagedCertificateMaterial(ctx, cert.Domain)
		if err != nil {
			return false, err
		}
		if !ok || strings.TrimSpace(material.CertPEM) == "" {
			continue
		}
		if certificateChainUsesRelayCA(material, currentMaterial) {
			return true, nil
		}
	}
	return false, nil
}

// importRelayListeners imports relay listeners and returns the backup → target
// listener ID map (conflicts map to the existing listener) and the set of
// target listener IDs created by this import.
func (s *backupService) importRelayListeners(ctx context.Context, existing []storage.RelayListenerRow, incoming []BackupRelayListener, agentIDMap map[string]string, certIDMap map[int]int, result *BackupImportResult, modifiedAgents modifiedAgentRevisions, allocator *configIdentityAllocator) (map[int]int, map[int]struct{}, error) {
	listenerIDMap := map[int]int{}
	importedListeners := map[int]struct{}{}
	mappedIncoming := map[int]struct{}{}
	maxRevisionByAgent := map[string]int{}
	grouped := map[string][]storage.RelayListenerRow{}
	preservedUnsupported := map[string][]storage.RelayListenerRow{}
	conflictIndex := map[string]RelayListener{}

	for _, row := range existing {
		if !relayListenerRowSupported(row) {
			preservedUnsupported[row.AgentID] = append(preservedUnsupported[row.AgentID], row)
			continue
		}
		grouped[row.AgentID] = append(grouped[row.AgentID], row)
		listener := relayListenerFromRow(row)
		conflictIndex[relayConflictKey(listener.AgentID, listener.Name)] = listener
		listenerIDMap[listener.ID] = listener.ID
		if row.Revision > maxRevisionByAgent[row.AgentID] {
			maxRevisionByAgent[row.AgentID] = row.Revision
		}
	}

	for _, item := range incoming {
		resolvedAgentID, ok := resolveAgentID(item.AgentID, agentIDMap, s.cfg)
		key := relayConflictKey(item.AgentID, item.Name)
		if !ok {
			result.addSkippedInvalid("relay_listener", key, "relay listener references unknown agent")
			continue
		}
		if !backupRelayListenerSupported(item) {
			result.addSkippedInvalid("relay_listener", key, "relay listener transport mode is not supported")
			continue
		}
		conflictKey := relayConflictKey(resolvedAgentID, item.Name)
		if existingListener, ok := conflictIndex[conflictKey]; ok {
			listenerIDMap[item.ID] = existingListener.ID
			mappedIncoming[item.ID] = struct{}{}
			result.addSkippedConflict("relay_listener", conflictKey, "relay listener already exists")
			continue
		}
		input := relayListenerInputFromBackup(item, certIDMap)
		if item.CertificateID != nil && input.CertificateID == nil {
			result.addSkippedInvalid("relay_listener", conflictKey, "referenced certificate was not imported")
			continue
		}
		if len(item.TrustedCACertificateIDs) > 0 && len(pointerIntSlice(input.TrustedCACertificateIDs)) != len(item.TrustedCACertificateIDs) {
			result.addSkippedInvalid("relay_listener", conflictKey, "referenced trusted CA certificate was not imported")
			continue
		}

		assignedID := allocator.AllocateListenerID(item.ID)
		normalized, err := normalizeRelayListenerInput(input, RelayListener{}, assignedID, relayNormalizeOptions{})
		if err != nil {
			result.addSkippedInvalid("relay_listener", conflictKey, err.Error())
			continue
		}
		normalized.AgentID = resolvedAgentID

		if err := ensureUniqueRelayListen(relayListenersFromRows(grouped[resolvedAgentID]), normalized, 0); err != nil {
			result.addSkippedConflict("relay_listener", conflictKey, err.Error())
			continue
		}
		listenerIDMap[item.ID] = assignedID
		mappedIncoming[item.ID] = struct{}{}
		importedListeners[assignedID] = struct{}{}
		normalized.ID = assignedID
		normalized.Revision = allocator.AllocateRevisionForAgent(resolvedAgentID, maxRevisionByAgent[resolvedAgentID])
		if normalized.Revision > maxRevisionByAgent[resolvedAgentID] {
			maxRevisionByAgent[resolvedAgentID] = normalized.Revision
		}
		conflictIndex[conflictKey] = normalized
		grouped[resolvedAgentID] = append(grouped[resolvedAgentID], relayListenerToRow(normalized))
		recordModifiedAgentRevision(modifiedAgents, resolvedAgentID, normalized.Revision)
		result.addImported("relay_listener", conflictKey)
	}
	unmapBackupListenersNotImported(listenerIDMap, incoming, mappedIncoming)

	for agentID, rows := range grouped {
		rows = append(rows, preservedUnsupported[agentID]...)
		existingRows, err := s.store.ListRelayListeners(ctx, agentID)
		if err != nil {
			return nil, nil, err
		}
		if relayListenerRowsEqual(existingRows, rows) {
			continue
		}
		if err := s.store.SaveRelayListeners(ctx, agentID, rows); err != nil {
			return nil, nil, err
		}
	}
	return listenerIDMap, importedListeners, nil
}

func (s *backupService) importVersionPolicies(ctx context.Context, existing []storage.VersionPolicyRow, incoming []BackupVersionPolicy, result *BackupImportResult) error {
	existingByID := make(map[string]VersionPolicy, len(existing))
	for _, row := range existing {
		policy := versionPolicyFromRow(row)
		existingByID[policy.ID] = policy
	}
	next := append([]storage.VersionPolicyRow(nil), existing...)
	for _, item := range incoming {
		key := strings.TrimSpace(item.ID)
		if key == "" {
			result.addSkippedInvalid("version_policy", "unknown", "version policy id is required")
			continue
		}
		if _, ok := existingByID[item.ID]; ok {
			result.addSkippedConflict("version_policy", key, "version policy already exists")
			continue
		}
		normalized, err := normalizeVersionPolicyInput(VersionPolicyInput{
			ID:             backupStringPtr(item.ID),
			Channel:        backupStringPtr(item.Channel),
			DesiredVersion: backupStringPtr(item.DesiredVersion),
			Packages:       &item.Packages,
			Tags:           &item.Tags,
		}, VersionPolicy{}, item.ID)
		if err != nil {
			result.addSkippedInvalid("version_policy", key, err.Error())
			continue
		}
		next = append(next, versionPolicyToRow(normalized))
		existingByID[normalized.ID] = normalized
		result.addImported("version_policy", key)
	}
	if len(next) != len(existing) {
		if err := s.store.SaveVersionPolicies(ctx, next); err != nil {
			return err
		}
	}
	return nil
}

func (s *backupService) importTrafficPolicies(ctx context.Context, incoming []BackupTrafficPolicy, agentIDMap map[string]string, result *BackupImportResult) error {
	for _, item := range incoming {
		key := strings.TrimSpace(item.AgentID)
		resolvedAgentID, ok := resolveAgentID(item.AgentID, agentIDMap, s.cfg)
		if !ok {
			result.addSkippedInvalid("traffic_policy", key, "traffic policy references unknown agent")
			continue
		}
		row := trafficPolicyRowFromBackup(item)
		row.AgentID = resolvedAgentID
		if err := s.store.SaveTrafficPolicy(ctx, row); err != nil {
			return err
		}
		result.addImported("traffic_policy", key)
	}
	return nil
}

func (s *backupService) importTrafficBaselines(ctx context.Context, incoming []BackupTrafficBaseline, agentIDMap map[string]string, result *BackupImportResult) error {
	for _, item := range incoming {
		key := trafficBaselineKey(item.AgentID, item.CycleStart)
		resolvedAgentID, ok := resolveAgentID(item.AgentID, agentIDMap, s.cfg)
		if !ok {
			result.addSkippedInvalid("traffic_baseline", key, "traffic baseline references unknown agent")
			continue
		}
		row := trafficBaselineRowFromBackup(item)
		row.AgentID = resolvedAgentID
		if err := s.store.SaveTrafficBaseline(ctx, row); err != nil {
			return err
		}
		result.addImported("traffic_baseline", key)
	}
	return nil
}

func (s *backupService) importEgressProfiles(ctx context.Context, incoming []BackupEgressProfile, result *BackupImportResult, allocator *configIdentityAllocator) (map[int]int, error) {
	existingRows, err := s.store.ListEgressProfiles(ctx)
	if err != nil {
		return nil, err
	}
	profileIDMap := map[int]int{}
	rows := append([]storage.EgressProfileRow(nil), existingRows...)
	maxRevision := maxEgressProfileRevision(rows)

	for _, item := range incoming {
		key := egressProfileBackupKey(item)
		if !egressProfileTypeNameSupported(item.Type) {
			result.addSkippedInvalid("egress_profile", key, "egress profile type is not supported")
			continue
		}
		assignedID := allocator.AllocateEgressProfileID(item.ID)
		profile, err := normalizeEgressProfileInput(egressProfileInputFromBackup(item), EgressProfile{}, assignedID)
		if err != nil {
			result.addSkippedInvalid("egress_profile", key, err.Error())
			continue
		}
		profile.ID = assignedID
		profile.Revision = maxRevision + 1
		maxRevision = profile.Revision
		rows = append(rows, egressProfileToRow(profile))
		profileIDMap[item.ID] = assignedID
		result.addImported("egress_profile", key)
	}

	if !egressProfileRowsEqual(existingRows, rows) {
		if err := s.store.SaveEgressProfiles(ctx, rows); err != nil {
			return nil, err
		}
	}
	return profileIDMap, nil
}

func previewEgressProfiles(incoming []BackupEgressProfile, existingRows []storage.EgressProfileRow, allocator *configIdentityAllocator, result *BackupImportResult) (map[int]int, []storage.EgressProfileRow) {
	profileIDMap := map[int]int{}
	rows := append([]storage.EgressProfileRow(nil), existingRows...)
	maxRevision := maxEgressProfileRevision(rows)
	for _, item := range incoming {
		key := egressProfileBackupKey(item)
		if !egressProfileTypeNameSupported(item.Type) {
			result.addSkippedInvalid("egress_profile", key, "egress profile type is not supported")
			continue
		}
		assignedID := allocator.AllocateEgressProfileID(item.ID)
		profile, err := normalizeEgressProfileInput(egressProfileInputFromBackup(item), EgressProfile{}, assignedID)
		if err != nil {
			result.addSkippedInvalid("egress_profile", key, err.Error())
			continue
		}
		profile.ID = assignedID
		profile.Revision = maxRevision + 1
		maxRevision = profile.Revision
		rows = append(rows, egressProfileToRow(profile))
		profileIDMap[item.ID] = assignedID
		result.addImported("egress_profile", key)
	}
	return profileIDMap, rows
}

func egressProfileBackupKey(profile BackupEgressProfile) string {
	if strings.TrimSpace(profile.Name) != "" {
		return strings.TrimSpace(profile.Name)
	}
	return fmt.Sprintf("#%d", profile.ID)
}

func remapBackupEgressProfileID(id *int, profileIDMap map[int]int) (*int, bool) {
	if id == nil || *id <= 0 {
		return nil, true
	}
	mapped, ok := profileIDMap[*id]
	if !ok || mapped <= 0 {
		return nil, false
	}
	return backupIntPtr(mapped), true
}

func egressProfileRowsEqual(a []storage.EgressProfileRow, b []storage.EgressProfileRow) bool {
	return equalSortedRows(a, b, func(x storage.EgressProfileRow, y storage.EgressProfileRow) int {
		if x.ID < y.ID {
			return -1
		}
		if x.ID > y.ID {
			return 1
		}
		return 0
	})
}

func recordModifiedAgentRevision(modifiedAgents modifiedAgentRevisions, agentID string, revision int) {
	if revision <= 0 {
		return
	}
	if modifiedAgents[agentID] < revision {
		modifiedAgents[agentID] = revision
	}
}

func (s *backupService) listAllHTTPRules(ctx context.Context, agentIDs []string) ([]storage.HTTPRuleRow, error) {
	rows := []storage.HTTPRuleRow{}
	for _, agentID := range agentIDs {
		agentRows, err := s.store.ListHTTPRules(ctx, agentID)
		if err != nil {
			return nil, err
		}
		rows = append(rows, agentRows...)
	}
	return rows, nil
}

func (s *backupService) listAllL4Rules(ctx context.Context, agentIDs []string) ([]storage.L4RuleRow, error) {
	rows := []storage.L4RuleRow{}
	for _, agentID := range agentIDs {
		agentRows, err := s.store.ListL4Rules(ctx, agentID)
		if err != nil {
			return nil, err
		}
		rows = append(rows, agentRows...)
	}
	return rows, nil
}

func backupAgentFromRow(row storage.AgentRow) BackupAgent {
	return BackupAgent{
		ID:                     row.ID,
		Name:                   row.Name,
		AgentURL:               row.AgentURL,
		AgentToken:             row.AgentToken,
		Version:                row.Version,
		Platform:               row.Platform,
		RuntimePackageVersion:  row.RuntimePackageVersion,
		RuntimePackagePlatform: row.RuntimePackagePlatform,
		RuntimePackageArch:     row.RuntimePackageArch,
		RuntimePackageSHA256:   row.RuntimePackageSHA256,
		DesiredVersion:         row.DesiredVersion,
		DesiredRevision:        row.DesiredRevision,
		OutboundProxyURL:       row.OutboundProxyURL,
		TrafficStatsInterval:   row.TrafficStatsInterval,
		Tags:                   parseStringArray(row.TagsJSON),
		Capabilities:           normalizeCapabilities(parseStringArray(row.CapabilitiesJSON)),
		Mode:                   row.Mode,
		DdnsConfig:             parseBackupDDNSConfig(row.DdnsConfigJSON),

		DownloadRelayListenerID: row.DownloadRelayListenerID,
	}
}

// parseBackupDDNSConfig decodes a persisted ddns_config JSON column into the
// typed config for backup export. The config never contains Cloudflare
// credentials (R7); only the domain and per-family extraction strategy are
// backed up. Empty, malformed, or all-disabled values yield nil so the field is
// omitted (omitempty on a pointer) for unconfigured agents.
func parseBackupDDNSConfig(raw string) *storage.DDNSConfig {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var cfg storage.DDNSConfig
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return nil
	}
	if strings.TrimSpace(cfg.Domain) == "" && !cfg.IPv4.Enabled && !cfg.IPv6.Enabled {
		return nil
	}
	return &cfg
}

// marshalDDNSConfigJSON serializes the DDNS config back into the ddns_config
// column on import. A nil or empty config (no domain and nothing enabled)
// serializes to "" so unconfigured agents stay unconfigured.
func marshalDDNSConfigJSON(cfg *storage.DDNSConfig) string {
	if cfg == nil {
		return ""
	}
	if strings.TrimSpace(cfg.Domain) == "" && !cfg.IPv4.Enabled && !cfg.IPv6.Enabled {
		return ""
	}
	out, err := json.Marshal(cfg)
	if err != nil {
		return ""
	}
	return string(out)
}

func backupTrafficPolicyFromRow(row storage.AgentTrafficPolicyRow) BackupTrafficPolicy {
	return BackupTrafficPolicy{
		AgentID:                row.AgentID,
		Direction:              row.Direction,
		CycleStartDay:          row.CycleStartDay,
		MonthlyQuotaBytes:      row.MonthlyQuotaBytes,
		BlockWhenExceeded:      row.BlockWhenExceeded,
		HourlyRetentionDays:    row.HourlyRetentionDays,
		DailyRetentionMonths:   row.DailyRetentionMonths,
		MonthlyRetentionMonths: row.MonthlyRetentionMonths,
		UpdatedAt:              row.UpdatedAt,
		CreatedAt:              row.CreatedAt,
	}
}

func trafficPolicyRowFromBackup(item BackupTrafficPolicy) storage.AgentTrafficPolicyRow {
	return storage.AgentTrafficPolicyRow{
		AgentID:                item.AgentID,
		Direction:              item.Direction,
		CycleStartDay:          item.CycleStartDay,
		MonthlyQuotaBytes:      item.MonthlyQuotaBytes,
		BlockWhenExceeded:      item.BlockWhenExceeded,
		HourlyRetentionDays:    item.HourlyRetentionDays,
		DailyRetentionMonths:   item.DailyRetentionMonths,
		MonthlyRetentionMonths: item.MonthlyRetentionMonths,
		UpdatedAt:              item.UpdatedAt,
		CreatedAt:              item.CreatedAt,
	}
}

func backupTrafficBaselineFromRow(row storage.AgentTrafficBaselineRow) BackupTrafficBaseline {
	return BackupTrafficBaseline{
		AgentID:           row.AgentID,
		CycleStart:        row.CycleStart,
		RawRXBytes:        row.RawRXBytes,
		RawTXBytes:        row.RawTXBytes,
		RawAccountedBytes: row.RawAccountedBytes,
		AdjustUsedBytes:   row.AdjustUsedBytes,
		UpdatedAt:         row.UpdatedAt,
		CreatedAt:         row.CreatedAt,
	}
}

func trafficBaselineRowFromBackup(item BackupTrafficBaseline) storage.AgentTrafficBaselineRow {
	return storage.AgentTrafficBaselineRow{
		AgentID:           item.AgentID,
		CycleStart:        item.CycleStart,
		RawRXBytes:        item.RawRXBytes,
		RawTXBytes:        item.RawTXBytes,
		RawAccountedBytes: item.RawAccountedBytes,
		AdjustUsedBytes:   item.AdjustUsedBytes,
		UpdatedAt:         item.UpdatedAt,
		CreatedAt:         item.CreatedAt,
	}
}

func encodeBackupBundle(bundle BackupBundle) ([]byte, error) {
	var buffer bytes.Buffer
	gz := gzip.NewWriter(&buffer)
	tw := tar.NewWriter(gz)
	if err := writeBackupJSONFile(tw, backupManifestFile, bundle.Manifest); err != nil {
		return nil, err
	}
	if err := writeBackupJSONFile(tw, backupAgentsFile, bundle.Agents); err != nil {
		return nil, err
	}
	if bundle.Manifest.PackageVersion == BackupPackageVersionV1 {
		if err := writeBackupJSONFile(tw, backupHTTPRulesFile, nonNilBackupSlice(bundle.HTTPRules)); err != nil {
			return nil, err
		}
		if err := writeBackupJSONFile(tw, backupL4RulesFile, nonNilBackupSlice(bundle.L4Rules)); err != nil {
			return nil, err
		}
	} else {
		if err := writeBackupJSONFile(tw, backupServicesFile, nonNilBackupSlice(bundle.Services)); err != nil {
			return nil, err
		}
	}
	if err := writeBackupJSONFile(tw, backupEgressProfilesFile, bundle.EgressProfiles); err != nil {
		return nil, err
	}
	if err := writeBackupJSONFile(tw, backupRelayListenersFile, bundle.RelayListeners); err != nil {
		return nil, err
	}
	if err := writeBackupJSONFile(tw, backupCertificatesFile, bundle.Certificates); err != nil {
		return nil, err
	}
	if err := writeBackupJSONFile(tw, backupVersionPoliciesFile, bundle.VersionPolicies); err != nil {
		return nil, err
	}
	if err := writeBackupJSONFile(tw, backupTrafficPoliciesFile, bundle.TrafficPolicies); err != nil {
		return nil, err
	}
	if err := writeBackupJSONFile(tw, backupTrafficBaselinesFile, bundle.TrafficBaselines); err != nil {
		return nil, err
	}
	if len(bundle.AlertRules) > 0 {
		if err := writeBackupJSONFile(tw, backupAlertRulesFile, bundle.AlertRules); err != nil {
			return nil, err
		}
	}
	for _, material := range bundle.Materials {
		if strings.TrimSpace(material.CertPEM) != "" {
			if err := writeBackupFile(tw, backupMaterialPath(material.Domain, "cert.pem"), []byte(material.CertPEM)); err != nil {
				return nil, err
			}
		}
		if strings.TrimSpace(material.KeyPEM) != "" {
			if err := writeBackupFile(tw, backupMaterialPath(material.Domain, "key.pem"), []byte(material.KeyPEM)); err != nil {
				return nil, err
			}
		}
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	if err := gz.Close(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

func decodeBackupBundle(archive []byte) (BackupBundle, error) {
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return BackupBundle{}, fmt.Errorf("%w: invalid backup archive", ErrInvalidArgument)
	}
	defer gz.Close()

	tr := tar.NewReader(gz)
	var bundle BackupBundle
	materialMap := map[string]BackupCertificateFile{}
	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return BackupBundle{}, fmt.Errorf("%w: invalid tar stream", ErrInvalidArgument)
		}
		name := path.Clean(strings.TrimPrefix(header.Name, "./"))
		content, err := io.ReadAll(tr)
		if err != nil {
			return BackupBundle{}, err
		}
		switch name {
		case backupManifestFile:
			if err := json.Unmarshal(content, &bundle.Manifest); err != nil {
				return BackupBundle{}, fmt.Errorf("%w: invalid manifest.json", ErrInvalidArgument)
			}
		case backupAgentsFile:
			if err := json.Unmarshal(content, &bundle.Agents); err != nil {
				return BackupBundle{}, fmt.Errorf("%w: invalid agents.json", ErrInvalidArgument)
			}
		case backupServicesFile:
			if err := json.Unmarshal(content, &bundle.Services); err != nil {
				return BackupBundle{}, fmt.Errorf("%w: invalid services.json", ErrInvalidArgument)
			}
		case backupHTTPRulesFile:
			if err := json.Unmarshal(content, &bundle.HTTPRules); err != nil {
				return BackupBundle{}, fmt.Errorf("%w: invalid http_rules.json", ErrInvalidArgument)
			}
		case backupL4RulesFile:
			if err := json.Unmarshal(content, &bundle.L4Rules); err != nil {
				return BackupBundle{}, fmt.Errorf("%w: invalid l4_rules.json", ErrInvalidArgument)
			}
		case backupEgressProfilesFile:
			if err := json.Unmarshal(content, &bundle.EgressProfiles); err != nil {
				return BackupBundle{}, fmt.Errorf("%w: invalid egress_profiles.json", ErrInvalidArgument)
			}
		case backupRelayListenersFile:
			if err := json.Unmarshal(content, &bundle.RelayListeners); err != nil {
				return BackupBundle{}, fmt.Errorf("%w: invalid relay_listeners.json", ErrInvalidArgument)
			}
		case backupCertificatesFile:
			if err := json.Unmarshal(content, &bundle.Certificates); err != nil {
				return BackupBundle{}, fmt.Errorf("%w: invalid certificates.json", ErrInvalidArgument)
			}
		case backupVersionPoliciesFile:
			if err := json.Unmarshal(content, &bundle.VersionPolicies); err != nil {
				return BackupBundle{}, fmt.Errorf("%w: invalid version_policies.json", ErrInvalidArgument)
			}
		case backupTrafficPoliciesFile:
			if err := json.Unmarshal(content, &bundle.TrafficPolicies); err != nil {
				return BackupBundle{}, fmt.Errorf("%w: invalid traffic_policies.json", ErrInvalidArgument)
			}
		case backupTrafficBaselinesFile:
			if err := json.Unmarshal(content, &bundle.TrafficBaselines); err != nil {
				return BackupBundle{}, fmt.Errorf("%w: invalid traffic_baselines.json", ErrInvalidArgument)
			}
		case backupAlertRulesFile:
			if err := json.Unmarshal(content, &bundle.AlertRules); err != nil {
				return BackupBundle{}, fmt.Errorf("%w: invalid alert_rules.json", ErrInvalidArgument)
			}
		default:
			if !strings.HasPrefix(name, backupMaterialPrefix+"/") {
				continue
			}
			domain, fileName, ok := parseBackupMaterialPath(name)
			if !ok {
				continue
			}
			item := materialMap[domain]
			item.Domain = domain
			switch fileName {
			case "cert.pem":
				item.CertPEM = string(content)
			case "key.pem":
				item.KeyPEM = string(content)
			}
			materialMap[domain] = item
		}
	}
	if bundle.Manifest.PackageVersion == 0 {
		return BackupBundle{}, fmt.Errorf("%w: manifest.json is required", ErrInvalidArgument)
	}
	domains := make([]string, 0, len(materialMap))
	for domain := range materialMap {
		domains = append(domains, domain)
	}
	slices.Sort(domains)
	for _, domain := range domains {
		bundle.Materials = append(bundle.Materials, materialMap[domain])
	}
	return bundle, nil
}

func writeBackupJSONFile(tw *tar.Writer, name string, payload any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return writeBackupFile(tw, name, data)
}

func writeBackupFile(tw *tar.Writer, name string, content []byte) error {
	header := &tar.Header{
		Name:    name,
		Mode:    0o644,
		Size:    int64(len(content)),
		ModTime: time.Now().UTC(),
	}
	if err := tw.WriteHeader(header); err != nil {
		return err
	}
	_, err := tw.Write(content)
	return err
}

func backupMaterialPath(domain string, fileName string) string {
	return path.Join(backupMaterialPrefix, pathEscapeDomain(domain), fileName)
}

func parseBackupMaterialPath(name string) (string, string, bool) {
	parts := strings.Split(path.Clean(name), "/")
	if len(parts) != 3 || parts[0] != backupMaterialPrefix {
		return "", "", false
	}
	domain := pathUnescapeDomain(parts[1])
	if domain == "" {
		return "", "", false
	}
	return domain, parts[2], true
}

func pathEscapeDomain(domain string) string {
	return url.QueryEscape(strings.TrimSpace(domain))
}

func pathUnescapeDomain(value string) string {
	decoded, err := url.QueryUnescape(strings.TrimSpace(value))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(decoded)
}

func relayConflictKey(agentID string, name string) string {
	return strings.TrimSpace(agentID) + "|" + strings.TrimSpace(name)
}

func httpRuleConflictKey(agentID string, frontendURL string) string {
	return strings.TrimSpace(agentID) + "|" + strings.TrimSpace(frontendURL)
}

func l4ConflictKey(agentID string, protocol string, listenHost string, listenPort int, listenStack string) string {
	return strings.TrimSpace(agentID) + "|" + strings.ToLower(strings.TrimSpace(protocol)) + "|" + strings.TrimSpace(listenHost) + "|" + fmt.Sprintf("%d", listenPort) + "|" + strings.TrimSpace(listenStack)
}

func l4RuleConflictKey(rule L4Rule) string {
	base := l4ConflictKey(rule.AgentID, rule.Protocol, effectiveL4ListenHost(rule), rule.ListenPort, effectiveL4ListenStack(rule))
	if rule.ListenPortEnd > rule.ListenPort {
		base += fmt.Sprintf("-%d", rule.ListenPortEnd)
	}
	if strings.EqualFold(strings.TrimSpace(rule.ListenMode), "tls_sni") {
		sniParts := append([]string(nil), rule.SNIHosts...)
		slices.Sort(sniParts)
		if rule.SNIDefault {
			sniParts = append(sniParts, "*")
		}
		base += "|tls_sni|" + strings.Join(sniParts, ",")
	}
	return base
}

func l4BackupConflictKey(agentID string, protocol string, listenHost string, listenPort int) string {
	return l4ConflictKey(agentID, protocol, strings.TrimSpace(listenHost), listenPort, "host")
}

func backupL4ListenModeSupported(mode string) bool {
	switch strings.ToLower(strings.TrimSpace(defaultString(mode, "tcp"))) {
	case "tcp", "proxy", "tls_sni":
		return true
	default:
		return false
	}
}

func backupRuleReferencesExcludedResource(relayLayers [][]int, egressProfileID *int, excludedRelayIDs map[int]struct{}, excludedEgressIDs map[int]struct{}) bool {
	for _, layer := range relayLayers {
		for _, listenerID := range layer {
			if _, excluded := excludedRelayIDs[listenerID]; excluded {
				return true
			}
		}
	}
	if egressProfileID != nil {
		_, excluded := excludedEgressIDs[*egressProfileID]
		return excluded
	}
	return false
}

func trafficBaselineKey(agentID string, cycleStart string) string {
	return strings.TrimSpace(agentID) + "|" + strings.TrimSpace(cycleStart)
}

func resolveAgentID(agentID string, agentIDMap map[string]string, cfg config.Config) (string, bool) {
	trimmed := strings.TrimSpace(agentID)
	if trimmed == "" {
		if cfg.EnableLocalAgent && strings.TrimSpace(cfg.LocalAgentID) != "" {
			return cfg.LocalAgentID, true
		}
		return "", false
	}
	if mapped, ok := agentIDMap[trimmed]; ok && strings.TrimSpace(mapped) != "" {
		return mapped, true
	}
	if cfg.EnableLocalAgent && trimmed == cfg.LocalAgentID {
		return trimmed, true
	}
	return "", false
}

func remapAgentIDs(values []string, agentIDMap map[string]string) ([]string, bool) {
	mapped := make([]string, 0, len(values))
	for _, value := range values {
		resolved, ok := agentIDMap[strings.TrimSpace(value)]
		if !ok || strings.TrimSpace(resolved) == "" {
			return nil, false
		}
		mapped = append(mapped, resolved)
	}
	return normalizeTags(mapped), true
}

func certificateRequiresMaterial(cert ManagedCertificate) bool {
	if cert.CertificateType == "uploaded" || cert.CertificateType == "internal_ca" {
		return true
	}
	if strings.TrimSpace(cert.LastIssueAt) != "" || strings.TrimSpace(cert.MaterialHash) != "" {
		return true
	}
	return cert.Status == "active"
}

func backupHTTPRuleFromRule(rule HTTPRule) BackupHTTPRule {
	return BackupHTTPRule{
		ID:                   rule.ID,
		AgentID:              rule.AgentID,
		FrontendURL:          rule.FrontendURL,
		BackendURL:           rule.BackendURL,
		Backends:             append([]HTTPRuleBackend(nil), rule.Backends...),
		LoadBalancing:        rule.LoadBalancing,
		Enabled:              rule.Enabled,
		Tags:                 append([]string(nil), rule.Tags...),
		ProxyRedirect:        rule.ProxyRedirect,
		RillightAcceleration: rule.RillightAcceleration,
		RelayChain:           append([]int(nil), rule.RelayChain...),
		RelayLayers:          cloneIntLayers(rule.RelayLayers),
		RelayObfs:            rule.RelayObfs,
		PassProxyHeaders:     rule.PassProxyHeaders,
		UserAgent:            rule.UserAgent,
		CustomHeaders:        append([]HTTPCustomHeader(nil), rule.CustomHeaders...),
		EgressProfileID:      copyOptionalInt(rule.EgressProfileID),
		TrustedProxyRanges:   append([]string(nil), rule.TrustedProxyRanges...),
		PolicyRef:            cloneRulePolicyRef(rule.PolicyRef),
		RedirectHTTPToHTTPS:  rule.RedirectHTTPToHTTPS,
		RedirectHTTPStatus:   rule.RedirectHTTPStatus,
		HTTP3Enabled:         copyOptionalBoolValue(rule.HTTP3Enabled),
		BasicAuth:            storageHTTPBasicAuthFromRule(rule.BasicAuth),
		ResponseHeaders:      cloneHTTPResponseHeaders(rule.ResponseHeaders),
		SecurityHeaders:      cloneHTTPSecurityHeaders(rule.SecurityHeaders),
		CORS:                 cloneHTTPCORSConfig(rule.CORS),
		UpstreamTLS:          cloneHTTPUpstreamTLS(rule.UpstreamTLS),
		Timeouts:             cloneHTTPTimeouts(rule.Timeouts),
		AccessLogEnabled:     copyOptionalBoolValue(rule.AccessLogEnabled),
		Revision:             rule.Revision,
	}
}

func backupL4RuleFromRule(rule L4Rule) BackupL4Rule {
	tuning := cloneServiceL4Tuning(rule.Tuning)
	return BackupL4Rule{
		ID:               rule.ID,
		AgentID:          rule.AgentID,
		Name:             rule.Name,
		Protocol:         rule.Protocol,
		ListenHost:       rule.ListenHost,
		ListenPort:       rule.ListenPort,
		ListenPortEnd:    rule.ListenPortEnd,
		BackendPortMode:  rule.BackendPortMode,
		UpstreamHost:     rule.UpstreamHost,
		UpstreamPort:     rule.UpstreamPort,
		Backends:         append([]L4Backend(nil), rule.Backends...),
		LoadBalancing:    rule.LoadBalancing,
		Tuning:           tuning,
		RelayChain:       append([]int(nil), rule.RelayChain...),
		RelayLayers:      cloneIntLayers(rule.RelayLayers),
		RelayObfs:        rule.RelayObfs,
		ListenMode:       rule.ListenMode,
		SNIHosts:         append([]string(nil), rule.SNIHosts...),
		SNIDefault:       rule.SNIDefault,
		EgressProfileID:  copyOptionalInt(rule.EgressProfileID),
		ProxyEntryAuth:   rule.ProxyEntryAuth,
		PolicyRef:        cloneRulePolicyRef(rule.PolicyRef),
		AccessLogEnabled: copyOptionalBoolValue(rule.AccessLogEnabled),
		Enabled:          rule.Enabled,
		Tags:             append([]string(nil), rule.Tags...),
		Revision:         rule.Revision,
	}
}

func backupEgressProfileFromRow(row storage.EgressProfileRow) (BackupEgressProfile, error) {
	profile, err := egressProfileFromRow(row)
	if err != nil {
		return BackupEgressProfile{}, err
	}
	return BackupEgressProfile{
		ID:          profile.ID,
		Name:        profile.Name,
		Type:        profile.Type,
		ProxyURL:    profile.ProxyURL,
		Enabled:     profile.Enabled,
		Description: profile.Description,
		Revision:    profile.Revision,
	}, nil
}

func egressProfileInputFromBackup(profile BackupEgressProfile) EgressProfileInput {
	return EgressProfileInput{
		ID:          backupIntPtr(profile.ID),
		Name:        backupStringPtr(profile.Name),
		Type:        backupStringPtr(profile.Type),
		ProxyURL:    backupStringPtr(profile.ProxyURL),
		Enabled:     backupBoolPtr(profile.Enabled),
		Description: backupStringPtr(profile.Description),
	}
}

func normalizeLegacyBackupEgressProfiles(bundle BackupBundle) BackupBundle {
	nextID := maxBackupEgressProfileID(bundle.EgressProfiles) + 1
	for i := range bundle.L4Rules {
		rule := &bundle.L4Rules[i]
		if rule.EgressProfileID != nil && *rule.EgressProfileID > 0 {
			continue
		}
		profile, ok := legacyBackupL4EgressProfile(*rule, nextID)
		if !ok {
			continue
		}
		bundle.EgressProfiles = append(bundle.EgressProfiles, profile)
		rule.EgressProfileID = backupIntPtr(profile.ID)
		nextID++
	}
	if len(bundle.EgressProfiles) > 0 {
		bundle.Manifest.Counts.EgressProfiles = len(bundle.EgressProfiles)
	}
	return bundle
}

func maxBackupEgressProfileID(profiles []BackupEgressProfile) int {
	maxID := 0
	for _, profile := range profiles {
		if profile.ID > maxID {
			maxID = profile.ID
		}
	}
	return maxID
}

func legacyBackupL4EgressProfile(rule BackupL4Rule, id int) (BackupEgressProfile, bool) {
	mode := strings.ToLower(strings.TrimSpace(rule.ProxyEgressMode))
	switch mode {
	case "proxy":
		proxyURL := strings.TrimSpace(rule.ProxyEgressURL)
		if proxyURL == "" {
			return BackupEgressProfile{}, false
		}
		profileType := legacyBackupProxyEgressProfileType(proxyURL)
		if profileType == "" {
			return BackupEgressProfile{}, false
		}
		return BackupEgressProfile{
			ID:          id,
			Name:        legacyBackupEgressProfileName(rule),
			Type:        profileType,
			ProxyURL:    proxyURL,
			Enabled:     true,
			Description: fmt.Sprintf("Migrated from legacy L4 rule %d", rule.ID),
			Revision:    legacyBackupEgressProfileRevision(rule),
		}, true
	default:
		return BackupEgressProfile{}, false
	}
}

func legacyBackupProxyEgressProfileType(raw string) string {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	switch strings.ToLower(strings.TrimSpace(parsed.Scheme)) {
	case "http":
		return "http"
	case "socks", "socks5", "socks5h":
		return "socks"
	default:
		return ""
	}
}

func legacyBackupEgressProfileName(rule BackupL4Rule) string {
	name := strings.TrimSpace(rule.Name)
	if name == "" {
		name = fmt.Sprintf("L4 rule %d", rule.ID)
	}
	if strings.HasSuffix(strings.ToLower(name), " egress") {
		return name
	}
	return name + " egress"
}

func legacyBackupEgressProfileRevision(rule BackupL4Rule) int {
	if rule.Revision > 0 {
		return rule.Revision
	}
	return 1
}

func httpRuleInputFromBackup(rule BackupHTTPRule, listenerIDMap map[int]int, egressProfileID *int) HTTPRuleInput {
	backends := backupHTTPBackends(rule.Backends, rule.BackendURL)
	relayLayers := backupRelayLayers(rule.RelayChain, rule.RelayLayers, listenerIDMap)
	return HTTPRuleInput{
		FrontendURL:          backupStringPtr(rule.FrontendURL),
		Backends:             &backends,
		LoadBalancing:        &rule.LoadBalancing,
		Enabled:              backupBoolPtr(rule.Enabled),
		Tags:                 &rule.Tags,
		ProxyRedirect:        backupBoolPtr(rule.ProxyRedirect),
		RillightAcceleration: backupBoolPtr(rule.RillightAcceleration),
		RelayLayers:          relayLayers,
		RelayObfs:            backupBoolPtr(rule.RelayObfs),
		PassProxyHeaders:     backupBoolPtr(rule.PassProxyHeaders),
		UserAgent:            backupStringPtr(rule.UserAgent),
		CustomHeaders:        &rule.CustomHeaders,
		EgressProfileID:      copyOptionalInt(egressProfileID),
		TrustedProxyRanges:   &rule.TrustedProxyRanges,
		PolicyRef:            cloneRulePolicyRef(rule.PolicyRef),
		RedirectHTTPToHTTPS:  backupBoolPtr(rule.RedirectHTTPToHTTPS),
		RedirectHTTPStatus:   backupIntPtr(rule.RedirectHTTPStatus),
		HTTP3Enabled:         OptionalBool{Set: true, Value: copyOptionalBoolValue(rule.HTTP3Enabled)},
		ResponseHeaders:      &rule.ResponseHeaders,
		SecurityHeaders:      cloneHTTPSecurityHeaders(rule.SecurityHeaders),
		CORS:                 cloneHTTPCORSConfig(rule.CORS),
		UpstreamTLS:          cloneHTTPUpstreamTLS(rule.UpstreamTLS),
		Timeouts:             cloneHTTPTimeouts(rule.Timeouts),
		AccessLogEnabled:     OptionalBool{Set: true, Value: copyOptionalBoolValue(rule.AccessLogEnabled)},
	}
}

func l4RuleInputFromBackup(rule BackupL4Rule, listenerIDMap map[int]int, egressProfileID *int) L4RuleInput {
	backends := backupL4Backends(rule.Backends, rule.UpstreamHost, rule.UpstreamPort)
	relayLayers := backupRelayLayers(rule.RelayChain, rule.RelayLayers, listenerIDMap)
	tuning := cloneServiceL4Tuning(rule.Tuning)
	sniHosts := append([]string(nil), rule.SNIHosts...)
	return L4RuleInput{
		Name:            backupStringPtr(rule.Name),
		Protocol:        backupStringPtr(rule.Protocol),
		ListenHost:      backupStringPtr(rule.ListenHost),
		ListenPort:      backupIntPtr(rule.ListenPort),
		ListenPortEnd:   backupIntPtr(rule.ListenPortEnd),
		BackendPortMode: backupStringPtr(rule.BackendPortMode),
		Backends:        &backends,
		LoadBalancing:   &rule.LoadBalancing,
		Tuning:          &tuning,
		RelayLayers:     relayLayers,
		RelayObfs:       backupBoolPtr(rule.RelayObfs),
		ListenMode:      backupStringPtr(rule.ListenMode),
		SNIHosts:        &sniHosts,
		SNIDefault:      backupBoolPtr(rule.SNIDefault),
		EgressProfileID: copyOptionalInt(egressProfileID),
		ProxyEntryAuth: &L4ProxyEntryAuth{
			Enabled:  rule.ProxyEntryAuth.Enabled,
			Username: rule.ProxyEntryAuth.Username,
			Password: rule.ProxyEntryAuth.Password,
		},
		PolicyRef:        cloneRulePolicyRef(rule.PolicyRef),
		AccessLogEnabled: OptionalBool{Set: true, Value: copyOptionalBoolValue(rule.AccessLogEnabled)},
		Enabled:          backupBoolPtr(rule.Enabled),
		Tags:             &rule.Tags,
	}
}

func backupHTTPBackends(backends []HTTPRuleBackend, backendURL string) []HTTPRuleBackend {
	canonical := append([]HTTPRuleBackend(nil), backends...)
	if len(canonical) == 0 && strings.TrimSpace(backendURL) != "" {
		canonical = []HTTPRuleBackend{{URL: backendURL}}
	}
	return canonical
}

func backupL4Backends(backends []L4Backend, upstreamHost string, upstreamPort int) []L4Backend {
	canonical := append([]L4Backend(nil), backends...)
	if len(canonical) == 0 && strings.TrimSpace(upstreamHost) != "" && upstreamPort > 0 {
		canonical = []L4Backend{{Host: upstreamHost, Port: upstreamPort}}
	}
	return canonical
}

func backupRelayLayers(relayChain []int, relayLayers [][]int, listenerIDMap map[int]int) *[][]int {
	if len(relayLayers) == 0 && len(relayChain) > 0 {
		return remapRelayChainAsLayers(relayChain, listenerIDMap)
	}
	return remapIntLayers(relayLayers, listenerIDMap)
}

func remapRelayChainAsLayers(values []int, mapping map[int]int) *[][]int {
	if values == nil {
		return nil
	}
	mapped := make([][]int, 0, len(values))
	for _, value := range values {
		next, ok := mapping[value]
		if !ok || next <= 0 {
			empty := [][]int{}
			return &empty
		}
		mapped = append(mapped, []int{next})
	}
	return &mapped
}

func backupRelayListenerSupported(listener BackupRelayListener) bool {
	return relayListenerRowSupported(storage.RelayListenerRow{TransportMode: listener.TransportMode})
}

func backupSupportedRelayRows(rows []storage.RelayListenerRow) []storage.RelayListenerRow {
	supported := make([]storage.RelayListenerRow, 0, len(rows))
	for _, row := range rows {
		if relayListenerRowSupported(row) {
			supported = append(supported, row)
		}
	}
	return supported
}

func backupRelayListenerFromRow(row storage.RelayListenerRow) BackupRelayListener {
	listener := relayListenerFromRow(row)
	return BackupRelayListener{
		ID:                      listener.ID,
		AgentID:                 listener.AgentID,
		AgentName:               listener.AgentName,
		Name:                    listener.Name,
		ListenHost:              listener.ListenHost,
		BindHosts:               append([]string(nil), listener.BindHosts...),
		ListenPort:              listener.ListenPort,
		PublicHost:              listener.PublicHost,
		PublicPort:              listener.PublicPort,
		Enabled:                 listener.Enabled,
		CertificateID:           copyOptionalInt(listener.CertificateID),
		TLSMode:                 listener.TLSMode,
		TransportMode:           listener.TransportMode,
		AllowTransportFallback:  listener.AllowTransportFallback,
		RelayAcceleration:       listener.RelayAcceleration,
		ObfsMode:                listener.ObfsMode,
		PinSet:                  append([]RelayPin(nil), listener.PinSet...),
		TrustedCACertificateIDs: append([]int(nil), listener.TrustedCACertificateIDs...),
		AllowSelfSigned:         listener.AllowSelfSigned,
		Tags:                    append([]string(nil), listener.Tags...),
		Revision:                listener.Revision,
		ManagedByServiceID:      copyOptionalInt(row.ManagedByServiceID),
	}
}

func relayListenerInputFromBackup(listener BackupRelayListener, certIDMap map[int]int) RelayListenerInput {
	var certificateID *int
	if listener.CertificateID != nil {
		if mapped, ok := certIDMap[*listener.CertificateID]; ok && mapped > 0 {
			certificateID = backupIntPtr(mapped)
		}
	}
	trustedIDs := remapIntSlice(listener.TrustedCACertificateIDs, certIDMap)
	return RelayListenerInput{
		Name:                       backupStringPtr(listener.Name),
		ListenHost:                 backupStringPtr(listener.ListenHost),
		BindHosts:                  &listener.BindHosts,
		ListenPort:                 backupIntPtr(listener.ListenPort),
		PublicHost:                 backupStringPtr(listener.PublicHost),
		PublicPort:                 backupIntPtr(listener.PublicPort),
		Enabled:                    backupBoolPtr(listener.Enabled),
		CertificateID:              certificateID,
		TLSMode:                    backupStringPtr(listener.TLSMode),
		TransportMode:              backupStringPtr(listener.TransportMode),
		AllowTransportFallback:     backupBoolPtr(listener.AllowTransportFallback),
		RelayAcceleration:          backupBoolPtr(listener.RelayAcceleration),
		ObfsMode:                   backupStringPtr(listener.ObfsMode),
		PinSet:                     &listener.PinSet,
		TrustedCACertificateIDs:    trustedIDs,
		AllowSelfSigned:            backupBoolPtr(listener.AllowSelfSigned),
		Tags:                       &listener.Tags,
		HasCertificateID:           true,
		HasTLSMode:                 true,
		HasTrustedCACertificateIDs: trustedIDs != nil,
		HasAllowSelfSigned:         true,
		HasPinSet:                  true,
	}
}

func remapIntSlice(values []int, mapping map[int]int) *[]int {
	if values == nil {
		return nil
	}
	mapped := make([]int, 0, len(values))
	for _, value := range values {
		next, ok := mapping[value]
		if !ok || next <= 0 {
			return &[]int{}
		}
		mapped = append(mapped, next)
	}
	return &mapped
}

func remapIntLayers(values [][]int, mapping map[int]int) *[][]int {
	if values == nil {
		return nil
	}
	mapped := make([][]int, 0, len(values))
	for _, layer := range values {
		mappedLayer := make([]int, 0, len(layer))
		for _, value := range layer {
			next, ok := mapping[value]
			if !ok || next <= 0 {
				empty := [][]int{}
				return &empty
			}
			mappedLayer = append(mappedLayer, next)
		}
		mapped = append(mapped, mappedLayer)
	}
	return &mapped
}

func remappedIntLayersComplete(original [][]int, mapped *[][]int) bool {
	if len(original) == 0 {
		return true
	}
	if mapped == nil || len(*mapped) != len(original) {
		return false
	}
	for i := range original {
		if len((*mapped)[i]) != len(original[i]) {
			return false
		}
	}
	return true
}

func remappedBackupRelayLayersComplete(relayChain []int, relayLayers [][]int, mapped *[][]int) bool {
	if len(relayLayers) == 0 && len(relayChain) > 0 {
		if mapped == nil || len(*mapped) != len(relayChain) {
			return false
		}
		for _, layer := range *mapped {
			if len(layer) != 1 {
				return false
			}
		}
		return true
	}
	return remappedIntLayersComplete(relayLayers, mapped)
}

func pointerRelayLayers(values *[][]int) [][]int {
	if values == nil {
		return nil
	}
	return *values
}

func pointerIntSlice(values *[]int) []int {
	if values == nil {
		return nil
	}
	return *values
}

func httpRuleRowsEqual(a []storage.HTTPRuleRow, b []storage.HTTPRuleRow) bool {
	return equalSortedRows(a, b, func(x storage.HTTPRuleRow, y storage.HTTPRuleRow) int {
		return compareAgentScopedRows(x.AgentID, x.ID, y.AgentID, y.ID)
	})
}

func l4RuleRowsEqual(a []storage.L4RuleRow, b []storage.L4RuleRow) bool {
	return equalSortedRows(a, b, func(x storage.L4RuleRow, y storage.L4RuleRow) int {
		return compareAgentScopedRows(x.AgentID, x.ID, y.AgentID, y.ID)
	})
}

func relayListenerRowsEqual(a []storage.RelayListenerRow, b []storage.RelayListenerRow) bool {
	return equalSortedRows(a, b, func(x storage.RelayListenerRow, y storage.RelayListenerRow) int {
		return compareAgentScopedRows(x.AgentID, x.ID, y.AgentID, y.ID)
	})
}

func equalSortedRows[T comparable](a []T, b []T, compare func(T, T) int) bool {
	left := append([]T(nil), a...)
	right := append([]T(nil), b...)
	slices.SortFunc(left, compare)
	slices.SortFunc(right, compare)
	return slices.Equal(left, right)
}

func compareAgentScopedRows(agentIDA string, idA int, agentIDB string, idB int) int {
	if agentIDA != agentIDB {
		return strings.Compare(agentIDA, agentIDB)
	}
	if idA < idB {
		return -1
	}
	if idA > idB {
		return 1
	}
	return 0
}

func backupAppVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok || info == nil {
		return ""
	}
	version := strings.TrimSpace(info.Main.Version)
	if version == "" || version == "(devel)" {
		return ""
	}
	return version
}

func backupStringPtr(value string) *string {
	return &value
}

func backupBoolPtr(value bool) *bool {
	return &value
}

func backupIntPtr(value int) *int {
	return &value
}

type backupStateSnapshot struct {
	agents               []storage.AgentRow
	services             []storage.Service
	egressProfiles       []storage.EgressProfileRow
	relayByAgentID       map[string][]storage.RelayListenerRow
	certificates         []storage.ManagedCertificateRow
	versionPolicies      []storage.VersionPolicyRow
	trafficPolicies      []storage.AgentTrafficPolicyRow
	trafficBaselines     []storage.AgentTrafficBaselineRow
	alertRules           []storage.AlertRuleRow
	certificateMaterials map[string]storage.ManagedCertificateBundle
}

func (s *backupService) captureState(ctx context.Context) (backupStateSnapshot, error) {
	agents, err := s.store.ListAgents(ctx)
	if err != nil {
		return backupStateSnapshot{}, err
	}
	services, err := s.store.ListServices(ctx)
	if err != nil {
		return backupStateSnapshot{}, err
	}

	egressProfiles, err := s.store.ListEgressProfiles(ctx)
	if err != nil {
		return backupStateSnapshot{}, err
	}

	relayRows, err := s.store.ListRelayListeners(ctx, "")
	if err != nil {
		return backupStateSnapshot{}, err
	}
	relayByAgentID := map[string][]storage.RelayListenerRow{}
	for _, row := range relayRows {
		relayByAgentID[row.AgentID] = append(relayByAgentID[row.AgentID], row)
	}

	certs, err := s.store.ListManagedCertificates(ctx)
	if err != nil {
		return backupStateSnapshot{}, err
	}
	certificateMaterials := map[string]storage.ManagedCertificateBundle{}
	for _, row := range certs {
		material, ok, err := s.store.LoadManagedCertificateMaterial(ctx, row.Domain)
		if err != nil {
			return backupStateSnapshot{}, err
		}
		if ok {
			certificateMaterials[row.Domain] = material
		}
	}

	policies, err := s.store.ListVersionPolicies(ctx)
	if err != nil {
		return backupStateSnapshot{}, err
	}
	trafficPolicies, err := s.store.ListTrafficPolicies(ctx)
	if err != nil {
		return backupStateSnapshot{}, err
	}
	trafficBaselines, err := s.store.ListTrafficBaselines(ctx)
	if err != nil {
		return backupStateSnapshot{}, err
	}
	var alertRules []storage.AlertRuleRow
	if ruleStore, ok := s.store.(backupAlertRuleStore); ok {
		alertRules, err = ruleStore.ListAlertRules(ctx)
		if err != nil {
			return backupStateSnapshot{}, err
		}
	}

	return backupStateSnapshot{
		agents:               append([]storage.AgentRow(nil), agents...),
		services:             append([]storage.Service(nil), services...),
		egressProfiles:       append([]storage.EgressProfileRow(nil), egressProfiles...),
		relayByAgentID:       relayByAgentID,
		certificates:         append([]storage.ManagedCertificateRow(nil), certs...),
		versionPolicies:      append([]storage.VersionPolicyRow(nil), policies...),
		trafficPolicies:      append([]storage.AgentTrafficPolicyRow(nil), trafficPolicies...),
		trafficBaselines:     append([]storage.AgentTrafficBaselineRow(nil), trafficBaselines...),
		alertRules:           append([]storage.AlertRuleRow(nil), alertRules...),
		certificateMaterials: certificateMaterials,
	}, nil
}

func (s *backupService) restoreState(ctx context.Context, snapshot backupStateSnapshot) error {
	currentAgents, err := s.store.ListAgents(ctx)
	if err != nil {
		return err
	}
	currentKnownAgentIDs, err := allKnownAgentIDs(ctx, s.cfg, s.store)
	if err != nil {
		return err
	}
	agentIDs := map[string]struct{}{}
	for _, agentID := range currentKnownAgentIDs {
		agentIDs[agentID] = struct{}{}
	}
	for agentID := range snapshot.relayByAgentID {
		agentIDs[agentID] = struct{}{}
	}
	currentServices, err := s.store.ListServices(ctx)
	if err != nil {
		return err
	}
	keptServiceIDs := make(map[int]struct{}, len(snapshot.services))
	for _, service := range snapshot.services {
		keptServiceIDs[service.ID] = struct{}{}
	}
	for _, service := range currentServices {
		if _, kept := keptServiceIDs[service.ID]; kept {
			continue
		}
		if err := s.store.DeleteService(ctx, service.ID); err != nil {
			return err
		}
	}
	if err := s.store.SaveServices(ctx, snapshot.services); err != nil {
		return err
	}
	for agentID := range agentIDs {
		if err := s.store.SaveRelayListeners(ctx, agentID, snapshot.relayByAgentID[agentID]); err != nil {
			return err
		}
	}

	if err := s.store.SaveEgressProfiles(ctx, snapshot.egressProfiles); err != nil {
		return err
	}

	currentCerts, err := s.store.ListManagedCertificates(ctx)
	if err != nil {
		return err
	}
	if err := s.store.SaveManagedCertificates(ctx, snapshot.certificates); err != nil {
		return err
	}
	for domain, material := range snapshot.certificateMaterials {
		if err := s.store.SaveManagedCertificateMaterial(ctx, domain, material); err != nil {
			return err
		}
	}
	if err := s.store.CleanupManagedCertificateMaterial(ctx, currentCerts, snapshot.certificates); err != nil {
		return err
	}

	if err := s.store.SaveVersionPolicies(ctx, snapshot.versionPolicies); err != nil {
		return err
	}
	if err := s.store.ReplaceTrafficPolicies(ctx, snapshot.trafficPolicies); err != nil {
		return err
	}
	if err := s.store.ReplaceTrafficBaselines(ctx, snapshot.trafficBaselines); err != nil {
		return err
	}
	if ruleStore, ok := s.store.(backupAlertRuleStore); ok {
		if err := ruleStore.ReplaceAlertRules(ctx, snapshot.alertRules); err != nil {
			return err
		}
	}

	originalAgents := map[string]storage.AgentRow{}
	for _, row := range snapshot.agents {
		originalAgents[row.ID] = row
	}
	for _, row := range currentAgents {
		if _, ok := originalAgents[row.ID]; !ok {
			if err := s.store.DeleteAgent(ctx, row.ID); err != nil {
				return err
			}
		}
	}
	for _, row := range snapshot.agents {
		if err := s.store.SaveAgent(ctx, row); err != nil {
			return err
		}
	}
	return nil
}

// validateBackupBundleVersion accepts v1 (rule-era) and v2 (services)
// packages and rejects unknown versions and packages whose content does not
// match their version, before anything is written.
func validateBackupBundleVersion(bundle BackupBundle) error {
	switch bundle.Manifest.PackageVersion {
	case BackupPackageVersionV1:
		if len(bundle.Services) > 0 {
			return fmt.Errorf("%w: backup package version 1 must not contain %s", ErrInvalidArgument, backupServicesFile)
		}
	case BackupPackageVersion:
		if len(bundle.HTTPRules) > 0 || len(bundle.L4Rules) > 0 {
			return fmt.Errorf("%w: backup package version 2 must not contain %s or %s", ErrInvalidArgument, backupHTTPRulesFile, backupL4RulesFile)
		}
	default:
		return fmt.Errorf("%w: unsupported backup package version %d", ErrInvalidArgument, bundle.Manifest.PackageVersion)
	}
	return nil
}

func nonNilBackupSlice[T any](values []T) []T {
	if values == nil {
		return []T{}
	}
	return values
}

// backupServicePlanInput is the target state services are planned against.
// Preview passes the projected state of the import; Import passes the state
// inside the import transaction.
type backupServicePlanInput struct {
	agentIDMap map[string]string
	// listenerIDMap maps backup listener IDs to target IDs; conflicting
	// listeners map to the existing listener.
	listenerIDMap map[int]int
	// importedListeners holds the target listener IDs created by this import;
	// only those can become service-managed.
	importedListeners  map[int]struct{}
	egressProfileIDMap map[int]int
	knownAgentIDs      []string
	relayListeners     []storage.RelayListenerRow
	egressProfiles     []storage.EgressProfileRow
	existingServices   []storage.Service
	// ruleSvc validates rule-era input (v1) and plugin provider backends.
	ruleSvc   *ruleService
	allocator *configIdentityAllocator
}

type backupServicePlan struct {
	services []storage.Service
	// listenerOwnership maps target listener IDs to the owning service ID.
	listenerOwnership map[int]int
	// serviceIDMap maps backup service IDs to target service IDs.
	serviceIDMap map[int]int
}

type backupServiceCandidate struct {
	service    storage.Service
	sourceKind string
	key        string
	// backupID is the service ID (v2) or rule ID (v1) in the backup.
	backupID      int
	converted     *BackupConvertedItem
	unconvertible []BackupUnconvertibleItem
}

// planBackupServices validates the services (v2) or converts and validates the
// rules (v1) of a backup against the target state, records the report, and
// returns the accepted services with their target IDs and revisions. It never
// writes.
func (s *backupService) planBackupServices(ctx context.Context, bundle BackupBundle, in backupServicePlanInput, result *BackupImportResult) (backupServicePlan, error) {
	var candidates []backupServiceCandidate
	var err error
	switch bundle.Manifest.PackageVersion {
	case BackupPackageVersionV1:
		result.addNote(BackupImportNoteV1NoAccessServices,
			"v1 backup packages carry no access service grouping, so merged services and service-managed relay listeners cannot be restored; rules are converted without that grouping")
		candidates, err = s.planLegacyRuleServices(ctx, bundle, in, result)
	default:
		candidates, err = s.planBackupV2Services(ctx, bundle, in, result)
	}
	if err != nil {
		return backupServicePlan{}, err
	}

	// A UDP proxy entry needs its TCP partner, so check UDP port services
	// after every TCP service.
	sort.SliceStable(candidates, func(i, j int) bool {
		return !backupServiceIsUDP(candidates[i].service) && backupServiceIsUDP(candidates[j].service)
	})
	maxRevisionByAgent := map[string]int{}
	existingRows := compileBackupServiceRows(in.existingServices)
	for _, row := range existingRows.HTTPRules {
		maxRevisionByAgent[row.AgentID] = max(maxRevisionByAgent[row.AgentID], row.Revision)
	}
	for _, row := range existingRows.L4Rules {
		maxRevisionByAgent[row.AgentID] = max(maxRevisionByAgent[row.AgentID], row.Revision)
	}

	plan := backupServicePlan{
		listenerOwnership: map[int]int{},
		serviceIDMap:      map[int]int{},
	}
	others := append([]storage.Service(nil), in.existingServices...)
	serviceIDMap := plan.serviceIDMap
	for _, candidate := range candidates {
		service := candidate.service
		if err := servicespec.CheckConflicts(service, others, in.relayListeners); err != nil {
			result.addSkippedConflict(candidate.sourceKind, candidate.key, err.Error())
			continue
		}
		agentID := service.EntryAgentID
		service.Revision = in.allocator.AllocateRevisionForAgent(agentID, maxRevisionByAgent[agentID])
		maxRevisionByAgent[agentID] = max(maxRevisionByAgent[agentID], service.Revision)
		others = append(others, service)
		plan.services = append(plan.services, service)
		if candidate.sourceKind == "service" && candidate.backupID > 0 {
			serviceIDMap[candidate.backupID] = service.ID
		}
		result.addImported("service", candidate.key)
		if candidate.converted != nil {
			item := *candidate.converted
			item.ServiceID = service.ID
			item.ServiceKind = service.Kind
			item.Name = service.Name
			item.EntryAgentID = service.EntryAgentID
			item.PathMode = service.Routing.PathMode
			result.addConverted(item)
		}
		for _, item := range candidate.unconvertible {
			item.ServiceID = service.ID
			result.addUnconvertible(item)
		}
	}

	// Service ownership of listeners created by this import: the service's
	// managed listener wins; listeners naming an owner that was not imported
	// stay ordinary listeners.
	for _, listener := range bundle.RelayListeners {
		if listener.ManagedByServiceID == nil {
			continue
		}
		targetListenerID, ok := in.listenerIDMap[listener.ID]
		if !ok {
			continue
		}
		if _, imported := in.importedListeners[targetListenerID]; !imported {
			continue
		}
		if owner, ok := serviceIDMap[*listener.ManagedByServiceID]; ok {
			plan.listenerOwnership[targetListenerID] = owner
		}
	}
	for index := range plan.services {
		if listenerID := plan.services[index].Routing.ManagedListenerID; listenerID > 0 {
			plan.listenerOwnership[listenerID] = plan.services[index].ID
		}
	}
	for listenerID, owner := range plan.listenerOwnership {
		for index := range plan.services {
			if plan.services[index].ID == owner && plan.services[index].Routing.ManagedListenerID == 0 {
				plan.services[index].Routing.ManagedListenerID = listenerID
			}
		}
	}
	return plan, nil
}

// planLegacyRuleServices validates v1 rules exactly as rule-era imports did
// (agent remap, frontend/listen conflict skip, egress and relay remap, rule
// normalization, ID remap) and converts the accepted rules with the same
// legacy.ConvertToServices used by the startup migration.
func (s *backupService) planLegacyRuleServices(ctx context.Context, bundle BackupBundle, in backupServicePlanInput, result *BackupImportResult) ([]backupServiceCandidate, error) {
	existingRows := compileBackupServiceRows(in.existingServices)
	listenersByID := make(map[int]storage.RelayListenerRow, len(in.relayListeners))
	for _, row := range in.relayListeners {
		listenersByID[row.ID] = row
	}
	type ruleSource struct {
		kind    string
		key     string
		agentID string
		id      int
	}
	sources := map[string]ruleSource{}
	sourceKey := func(kind, agentID string, id int) string {
		return kind + "\x00" + strings.TrimSpace(agentID) + "\x00" + fmt.Sprint(id)
	}
	// A rule that fails validation cannot become a service: it is skipped as
	// invalid and listed as unconvertible.
	rejectRule := func(kind, key, reason string) {
		result.addSkippedInvalid(kind, key, reason)
		result.addUnconvertible(BackupUnconvertibleItem{SourceKind: kind, SourceKey: key, Reason: reason})
	}

	httpKeys := map[string]struct{}{}
	for _, row := range existingRows.HTTPRules {
		httpKeys[httpRuleConflictKey(row.AgentID, row.FrontendURL)] = struct{}{}
	}
	httpRows := []storage.HTTPRuleRow{}
	for _, item := range bundle.HTTPRules {
		key := strings.TrimSpace(item.FrontendURL)
		resolvedAgentID, ok := resolveAgentID(item.AgentID, in.agentIDMap, s.cfg)
		if !ok {
			rejectRule("http_rule", key, "http rule references unknown agent")
			continue
		}
		conflictKey := httpRuleConflictKey(resolvedAgentID, item.FrontendURL)
		if _, exists := httpKeys[conflictKey]; exists {
			result.addSkippedConflict("http_rule", key, "frontend_url already exists")
			continue
		}
		egressProfileID, egressOK := remapBackupEgressProfileID(item.EgressProfileID, in.egressProfileIDMap)
		if !egressOK {
			rejectRule("http_rule", key, "egress profile was not imported")
			continue
		}
		importedBasicAuth, err := normalizeBackupHTTPBasicAuth(item.BasicAuth)
		if err != nil {
			rejectRule("http_rule", key, err.Error())
			continue
		}
		input := httpRuleInputFromBackup(item, in.listenerIDMap, egressProfileID)
		if !remappedBackupRelayLayersComplete(item.RelayChain, item.RelayLayers, input.RelayLayers) {
			rejectRule("http_rule", key, "relay listener reference not available")
			continue
		}
		if err := validateRelayChainReferencesFromRows(in.knownAgentIDs, listenersByID, flattenRelayLayers(pointerRelayLayers(input.RelayLayers)), relayChainValidationOptions{RuleAgentID: resolvedAgentID}); err != nil {
			rejectRule("http_rule", key, err.Error())
			continue
		}
		fallback := HTTPRule{AgentID: resolvedAgentID, BasicAuth: importedBasicAuth}
		if hostRef := backupHostPolicyRef(item.PolicyRef); hostRef != nil {
			input.PolicyRef = nil
			fallback.PolicyRef = hostRef
		}
		normalized, err := in.ruleSvc.normalizeHTTPRuleInput(ctx, input, fallback, 0)
		if err != nil {
			rejectRule("http_rule", key, err.Error())
			continue
		}
		normalized.AgentID = resolvedAgentID
		if err := in.ruleSvc.validateHTTPBackendProviders(ctx, resolvedAgentID, normalized.Backends); err != nil {
			rejectRule("http_rule", key, err.Error())
			continue
		}
		normalized.ID = in.allocator.AllocateRuleID(item.ID)
		httpRows = append(httpRows, httpRuleToRow(normalized))
		httpKeys[conflictKey] = struct{}{}
		sources[sourceKey("http_rule", resolvedAgentID, normalized.ID)] = ruleSource{kind: "http_rule", key: key, agentID: item.AgentID, id: item.ID}
	}

	l4ByAgent := map[string][]storage.L4RuleRow{}
	for _, row := range existingRows.L4Rules {
		l4ByAgent[row.AgentID] = append(l4ByAgent[row.AgentID], row)
	}
	l4Rows := []storage.L4RuleRow{}
	for _, item := range bundle.L4Rules {
		resolvedAgentID, ok := resolveAgentID(item.AgentID, in.agentIDMap, s.cfg)
		key := l4BackupConflictKey(item.AgentID, item.Protocol, item.ListenHost, item.ListenPort)
		if !ok {
			rejectRule("l4_rule", key, "l4 rule references unknown agent")
			continue
		}
		key = l4BackupConflictKey(resolvedAgentID, item.Protocol, item.ListenHost, item.ListenPort)
		if !backupL4ListenModeSupported(item.ListenMode) {
			rejectRule("l4_rule", key, "listen mode is not supported")
			continue
		}
		egressProfileID, egressOK := remapBackupEgressProfileID(item.EgressProfileID, in.egressProfileIDMap)
		if !egressOK {
			rejectRule("l4_rule", key, "egress profile was not imported")
			continue
		}
		input := l4RuleInputFromBackup(item, in.listenerIDMap, egressProfileID)
		if !remappedBackupRelayLayersComplete(item.RelayChain, item.RelayLayers, input.RelayLayers) {
			rejectRule("l4_rule", key, "relay listener reference not available")
			continue
		}
		l4Fallback := L4Rule{AgentID: resolvedAgentID}
		if hostRef := backupHostPolicyRef(item.PolicyRef); hostRef != nil {
			input.PolicyRef = nil
			l4Fallback.PolicyRef = hostRef
		}
		normalized, err := normalizeL4RuleInput(input, l4Fallback, 0)
		if err != nil {
			rejectRule("l4_rule", key, err.Error())
			continue
		}
		normalized.AgentID = resolvedAgentID
		if strings.TrimSpace(item.Name) == "" {
			// Keep the persisted (empty) name like the startup migration does
			// instead of the default name rule creation would assign.
			normalized.Name = ""
		}
		if err := validateL4EgressProfileReferenceForStore(ctx, s.cfg, in.ruleSvc.store, normalized); err != nil {
			rejectRule("l4_rule", key, err.Error())
			continue
		}
		key = l4RuleConflictKey(normalized)
		if err := ensureUniqueL4Listen(l4RulesFromRows(l4ByAgent[resolvedAgentID]), normalized, -1); err != nil {
			result.addSkippedConflict("l4_rule", key, err.Error())
			continue
		}
		if err := validateRelayChainReferencesFromRows(in.knownAgentIDs, listenersByID, flattenRelayLayers(normalized.RelayLayers), relayChainValidationOptions{RuleAgentID: resolvedAgentID}); err != nil {
			rejectRule("l4_rule", key, err.Error())
			continue
		}
		normalized.ID = in.allocator.AllocateRuleID(item.ID)
		row := l4RuleToRow(normalized)
		l4Rows = append(l4Rows, row)
		l4ByAgent[resolvedAgentID] = append(l4ByAgent[resolvedAgentID], row)
		sources[sourceKey("l4_rule", resolvedAgentID, normalized.ID)] = ruleSource{kind: "l4_rule", key: key, agentID: item.AgentID, id: item.ID}
	}

	services, _, report := legacy.ConvertToServices(httpRows, l4Rows, nil, in.relayListeners)
	itemsByService := make(map[int]storage.ServiceMigrationItem, len(report.Converted))
	for _, item := range report.Converted {
		itemsByService[item.ServiceID] = item
	}
	issuesByService := map[int][]BackupUnconvertibleItem{}
	collect := func(issues []storage.ServiceMigrationIssue, preserved bool) {
		for _, issue := range issues {
			issuesByService[issue.ServiceID] = append(issuesByService[issue.ServiceID], BackupUnconvertibleItem{
				Field:     issue.Field,
				Value:     issue.Value,
				Reason:    issue.Reason,
				Preserved: preserved,
			})
		}
	}
	collect(report.Unmapped, true)
	collect(report.Warnings, false)

	candidates := make([]backupServiceCandidate, 0, len(services))
	for _, service := range services {
		item := itemsByService[service.ID]
		source, ok := sources[sourceKey(item.SourceKind, item.SourceAgentID, item.SourceID)]
		if !ok {
			return nil, fmt.Errorf("backup conversion lost the source of service %d", service.ID)
		}
		candidate := backupServiceCandidate{
			service:    service,
			sourceKind: source.kind,
			key:        source.key,
			backupID:   source.id,
			converted: &BackupConvertedItem{
				SourceKind:    source.kind,
				SourceKey:     source.key,
				SourceAgentID: source.agentID,
				SourceID:      source.id,
			},
		}
		for _, issue := range issuesByService[service.ID] {
			issue.SourceKind = source.kind
			issue.SourceKey = source.key
			candidate.unconvertible = append(candidate.unconvertible, issue)
		}
		candidates = append(candidates, candidate)
	}
	return candidates, nil
}

// planBackupV2Services remaps and validates exported services: agents,
// listeners and egress profiles follow the import maps, every field passes
// servicespec normalization and reference checks, and the service keeps its
// backup ID when it is free in the shared rule/service ID pool.
func (s *backupService) planBackupV2Services(ctx context.Context, bundle BackupBundle, in backupServicePlanInput, result *BackupImportResult) ([]backupServiceCandidate, error) {
	catalog := servicespec.Catalog{
		AgentIDs:       in.knownAgentIDs,
		RelayListeners: in.relayListeners,
		EgressProfiles: in.egressProfiles,
	}
	candidates := make([]backupServiceCandidate, 0, len(bundle.Services))
	for _, item := range bundle.Services {
		key := backupServiceKey(item)
		if item.State.Deletion != nil && item.State.Deletion.Pending {
			result.addSkippedInvalid("service", key, "service was being deleted when the backup was taken")
			continue
		}
		service := item
		entryAgentID, ok := resolveAgentID(item.EntryAgentID, in.agentIDMap, s.cfg)
		if !ok {
			result.addSkippedInvalid("service", key, "service references unknown entry agent")
			continue
		}
		service.EntryAgentID = entryAgentID
		if strings.TrimSpace(item.ServiceAgentID) != "" {
			serviceAgentID, ok := resolveAgentID(item.ServiceAgentID, in.agentIDMap, s.cfg)
			if !ok {
				result.addSkippedInvalid("service", key, "service references unknown service agent")
				continue
			}
			service.ServiceAgentID = serviceAgentID
		}
		egressProfileID, egressOK := remapBackupEgressProfileID(item.EgressProfileID, in.egressProfileIDMap)
		if !egressOK {
			result.addSkippedInvalid("service", key, "egress profile was not imported")
			continue
		}
		service.EgressProfileID = egressProfileID
		layers := remapIntLayers(item.Routing.RelayLayers, in.listenerIDMap)
		if !remappedIntLayersComplete(item.Routing.RelayLayers, layers) {
			result.addSkippedInvalid("service", key, "relay listener reference not available")
			continue
		}
		service.Routing.RelayLayers = pointerRelayLayers(layers)
		service.Routing.ManagedListenerID = 0
		if managedID := item.Routing.ManagedListenerID; managedID > 0 {
			if targetID, mapped := in.listenerIDMap[managedID]; mapped {
				if _, imported := in.importedListeners[targetID]; imported {
					service.Routing.ManagedListenerID = targetID
				}
			}
		}
		service.EntryToken = ""
		service.ID = 0
		var notes []BackupUnconvertibleItem
		service.State, notes = backupRestorableServiceState(item.State)

		var previous *storage.Service
		if hostRef := backupHostPolicyRef(item.PolicyRef); hostRef != nil {
			previous = &storage.Service{PolicyRef: hostRef}
		}
		normalized, err := servicespec.Normalize(service, previous)
		if err != nil {
			result.addSkippedInvalid("service", key, err.Error())
			continue
		}
		if strings.TrimSpace(item.Name) == "" {
			// Migrated port services may have no name; restore them as-is.
			normalized.Name = ""
		}
		if err := servicespec.ValidateReferences(normalized, catalog); err != nil {
			result.addSkippedInvalid("service", key, err.Error())
			continue
		}
		if normalized.Kind == storage.ServiceKindWeb {
			if err := in.ruleSvc.validateHTTPBackendProviders(ctx, normalized.EntryAgentID, backupServiceHTTPBackends(normalized.Backends)); err != nil {
				result.addSkippedInvalid("service", key, err.Error())
				continue
			}
		}
		normalized.ID = in.allocator.AllocateServiceID(item.ID)
		if normalized.Kind == storage.ServiceKindPort && strings.EqualFold(strings.TrimSpace(normalized.Entry.Protocol), storage.ServiceProtocolTCPUDP) {
			normalized.State.SecondaryEntryID = in.allocator.AllocateServiceID(item.State.SecondaryEntryID)
		}
		if normalized.Kind == storage.ServiceKindPort && normalized.EgressProfileID != nil {
			rows, err := storage.CompileServiceRows(normalized)
			if err != nil {
				result.addSkippedInvalid("service", key, err.Error())
				continue
			}
			invalid := ""
			for _, row := range rows.L4Rules {
				if err := validateL4EgressProfileReferenceForStore(ctx, s.cfg, in.ruleSvc.store, l4RuleFromRow(row)); err != nil {
					invalid = err.Error()
					break
				}
			}
			if invalid != "" {
				result.addSkippedInvalid("service", key, invalid)
				continue
			}
		}
		for index := range notes {
			notes[index].SourceKind = "service"
			notes[index].SourceKey = key
		}
		candidates = append(candidates, backupServiceCandidate{
			service:       normalized,
			sourceKind:    "service",
			key:           key,
			backupID:      item.ID,
			unconvertible: notes,
		})
	}
	return candidates, nil
}

// backupRestorableServiceState keeps the user-owned parts of the state (path
// summary, client confirmation, migration origin). Observed state is
// recomputed after import; an in-flight cutover or pending deletion is not
// restored and is reported.
func backupRestorableServiceState(state storage.ServiceState) (storage.ServiceState, []BackupUnconvertibleItem) {
	restored := storage.ServiceState{
		PathSummary: state.PathSummary,
		ClientCheck: state.ClientCheck,
		Legacy:      state.Legacy,
	}
	var notes []BackupUnconvertibleItem
	if state.Cutover != nil {
		value, _ := json.Marshal(state.Cutover)
		notes = append(notes, BackupUnconvertibleItem{
			Field:  "state.cutover",
			Value:  value,
			Reason: "the entry cutover in progress was not restored; the service is imported with its target entry only",
		})
	}
	return restored, notes
}

func backupServiceKey(service storage.Service) string {
	if service.Kind == storage.ServiceKindWeb {
		if url := strings.TrimSpace(service.Entry.FrontendURL); url != "" {
			return url
		}
	}
	if service.Kind == storage.ServiceKindPort && service.Entry.ListenPort > 0 {
		protocol := strings.ToLower(strings.TrimSpace(defaultString(service.Entry.Protocol, "tcp")))
		host := strings.TrimSpace(defaultString(service.Entry.ListenHost, "0.0.0.0"))
		key := fmt.Sprintf("%s://%s:%d", protocol, host, service.Entry.ListenPort)
		if service.Entry.ListenPortEnd > service.Entry.ListenPort {
			key += fmt.Sprintf("-%d", service.Entry.ListenPortEnd)
		}
		return key
	}
	if name := strings.TrimSpace(service.Name); name != "" {
		return name
	}
	return fmt.Sprintf("#%d", service.ID)
}

func backupServiceIsUDP(service storage.Service) bool {
	return service.Kind == storage.ServiceKindPort && strings.EqualFold(strings.TrimSpace(service.Entry.Protocol), "udp")
}

func backupServiceHTTPBackends(backends []storage.ServiceBackend) []HTTPRuleBackend {
	out := make([]HTTPRuleBackend, 0, len(backends))
	for _, backend := range backends {
		out = append(out, HTTPRuleBackend{Kind: backend.Kind, URL: backend.URL, PluginProvider: backend.PluginProvider})
	}
	return out
}

// compileBackupServiceRows compiles the runtime entries of stored services
// for conflict checks; a service that no longer compiles is skipped.
func compileBackupServiceRows(services []storage.Service) storage.ServiceRuntimeRows {
	var rows storage.ServiceRuntimeRows
	for _, service := range services {
		compiled, err := storage.CompileServiceRows(service)
		if err != nil {
			continue
		}
		rows.HTTPRules = append(rows.HTTPRules, compiled.HTTPRules...)
		rows.L4Rules = append(rows.L4Rules, compiled.L4Rules...)
	}
	return rows
}

// importServices writes the services planned from the backup, marks the
// listeners they own and records the agents whose configuration changed.
func (s *backupService) importServices(ctx context.Context, bundle BackupBundle, agentIDMap map[string]string, listenerIDMap map[int]int, importedListeners map[int]struct{}, egressProfileIDMap map[int]int, result *BackupImportResult, modifiedAgents modifiedAgentRevisions, allocator *configIdentityAllocator) (map[int]int, error) {
	existingServices, err := s.store.ListServices(ctx)
	if err != nil {
		return nil, err
	}
	knownAgentIDs, err := allKnownAgentIDs(ctx, s.cfg, s.store)
	if err != nil {
		return nil, err
	}
	listeners, err := s.store.ListRelayListeners(ctx, "")
	if err != nil {
		return nil, err
	}
	egressProfiles, err := s.store.ListEgressProfiles(ctx)
	if err != nil {
		return nil, err
	}
	plan, err := s.planBackupServices(ctx, bundle, backupServicePlanInput{
		agentIDMap:         agentIDMap,
		listenerIDMap:      listenerIDMap,
		importedListeners:  importedListeners,
		egressProfileIDMap: egressProfileIDMap,
		knownAgentIDs:      knownAgentIDs,
		relayListeners:     listeners,
		egressProfiles:     egressProfiles,
		existingServices:   existingServices,
		ruleSvc:            &ruleService{cfg: s.cfg, store: s.store},
		allocator:          allocator,
	}, result)
	if err != nil {
		return nil, err
	}
	if len(plan.services) == 0 {
		return plan.serviceIDMap, nil
	}
	now := s.now().UTC().Format(time.RFC3339)
	for index := range plan.services {
		if plan.services[index].CreatedAt == "" {
			plan.services[index].CreatedAt = now
		}
		plan.services[index].UpdatedAt = now
	}
	if err := s.store.SaveServices(ctx, plan.services); err != nil {
		return nil, err
	}
	listenerIDs := make([]int, 0, len(plan.listenerOwnership))
	for listenerID := range plan.listenerOwnership {
		listenerIDs = append(listenerIDs, listenerID)
	}
	slices.Sort(listenerIDs)
	for _, listenerID := range listenerIDs {
		if err := s.store.SetRelayListenerManagedBy(ctx, listenerID, plan.listenerOwnership[listenerID]); err != nil {
			return nil, err
		}
	}
	for _, service := range plan.services {
		for _, agentID := range storage.ServiceEntryAgentIDs(service) {
			recordModifiedAgentRevision(modifiedAgents, agentID, service.Revision)
			executorAgentIDs, executorRevision, err := egressProfileScheduleTargets(ctx, s.store, agentID, storage.ServiceRelayLayers(service), service.EgressProfileID, service.Revision)
			if err != nil {
				return nil, err
			}
			for _, executorAgentID := range executorAgentIDs {
				recordModifiedAgentRevision(modifiedAgents, executorAgentID, executorRevision)
			}
		}
	}
	return plan.serviceIDMap, nil
}

// backupHostPolicyRef returns a copy of ref when it carries Host-owned policy
// metadata (overlay format, legacy policy ID, stage modes) and is otherwise
// valid. User input may not set that metadata, but a Host-written backup
// restores it unchanged, exactly like the startup migration keeps it.
func backupHostPolicyRef(ref *storage.PolicyRef) *storage.PolicyRef {
	if ref == nil || (ref.OverlayFormat == "" && ref.LegacyPolicyID == "" && len(ref.StageModes) == 0) {
		return nil
	}
	if pluginsdk.ValidatePolicyIdentity(ref.ID) != nil {
		return nil
	}
	if len(ref.Overlay) != 0 && (len(ref.Overlay) > servicespec.MaxPolicyOverlayBytes || !json.Valid(ref.Overlay)) {
		return nil
	}
	return storage.ClonePolicyRef(ref)
}

// unmapBackupListenersNotImported drops the identity mapping of target
// listeners whose ID collides with a backup listener that was not imported,
// so references to that backup listener are not bound to an unrelated target
// listener. Listener IDs absent from the backup keep mapping to the target's
// own listeners (selective exports without listeners).
func unmapBackupListenersNotImported(listenerIDMap map[int]int, incoming []BackupRelayListener, mapped map[int]struct{}) {
	for _, item := range incoming {
		if _, ok := mapped[item.ID]; !ok {
			delete(listenerIDMap, item.ID)
		}
	}
}

func backupAlertRuleFromRow(row storage.AlertRuleRow) BackupAlertRule {
	rule := alertRuleFromRow(row)
	return BackupAlertRule{
		ID:              rule.ID,
		Name:            rule.Name,
		Description:     rule.Description,
		Enabled:         rule.Enabled,
		TriggerType:     rule.TriggerType,
		Condition:       rule.Condition,
		Scope:           rule.Scope,
		Severity:        rule.Severity,
		ChannelIDs:      rule.ChannelIDs,
		CooldownSeconds: rule.CooldownSeconds,
		NotifyRecovery:  rule.NotifyRecovery,
		QuietHours:      rule.QuietHours,
	}
}

func addBackupAlertRuleImported(r *BackupImportResult, key string) {
	r.Report.Imported = append(r.Report.Imported, BackupImportItem{Kind: "alert_rule", Key: key})
	r.Summary.Imported.AlertRules++
}

func addBackupAlertRuleSkippedConflict(r *BackupImportResult, key, reason string) {
	r.Report.SkippedConflict = append(r.Report.SkippedConflict, BackupImportItem{Kind: "alert_rule", Key: key, Reason: reason})
	r.Summary.SkippedConflict.AlertRules++
}

func addBackupAlertRuleSkippedInvalid(r *BackupImportResult, key, reason string) {
	r.Report.SkippedInvalid = append(r.Report.SkippedInvalid, BackupImportItem{Kind: "alert_rule", Key: key, Reason: reason})
	r.Summary.SkippedInvalid.AlertRules++
}

func backupServiceIDSet(services []storage.Service) map[int]struct{} {
	out := make(map[int]struct{}, len(services))
	for _, svc := range services {
		if svc.ID > 0 {
			out[svc.ID] = struct{}{}
		}
	}
	return out
}

func resolveBackupAlertRuleServiceID(
	svcID int,
	serviceIDMap map[int]int,
	backupServiceIDs map[int]struct{},
	existingServiceIDs map[int]struct{},
) (int, bool) {
	if mapped, ok := serviceIDMap[svcID]; ok && mapped > 0 {
		return mapped, true
	}
	if _, inBackup := backupServiceIDs[svcID]; inBackup {
		return 0, false
	}
	if _, exists := existingServiceIDs[svcID]; exists {
		return svcID, true
	}
	return 0, false
}

func (s *backupService) prepareBackupAlertRuleRow(
	item BackupAlertRule,
	agentIDMap map[string]string,
	serviceIDMap map[int]int,
	backupServiceIDs map[int]struct{},
	existingServiceIDs map[int]struct{},
	now time.Time,
) (storage.AlertRuleRow, string, error) {
	key := strings.TrimSpace(item.Name)
	if key == "" {
		key = strings.TrimSpace(item.ID)
	}
	scope := item.Scope
	switch strings.ToLower(strings.TrimSpace(scope.Mode)) {
	case AlertRuleScopeNodes:
		remapped := make([]string, 0, len(scope.NodeIDs))
		for _, nodeID := range scope.NodeIDs {
			mapped, ok := resolveAgentID(nodeID, agentIDMap, s.cfg)
			if !ok {
				return storage.AlertRuleRow{}, key, fmt.Errorf("alert rule references unknown agent %q", nodeID)
			}
			remapped = append(remapped, mapped)
		}
		scope.NodeIDs = remapped
	case AlertRuleScopeServices:
		remapped := make([]int, 0, len(scope.ServiceIDs))
		for _, svcID := range scope.ServiceIDs {
			mapped, ok := resolveBackupAlertRuleServiceID(svcID, serviceIDMap, backupServiceIDs, existingServiceIDs)
			if !ok {
				return storage.AlertRuleRow{}, key, fmt.Errorf("alert rule references unknown service %d", svcID)
			}
			remapped = append(remapped, mapped)
		}
		scope.ServiceIDs = remapped
	}
	ruleID := strings.TrimSpace(item.ID)
	if ruleID == "" {
		ruleID = randomAlertRuleID()
	}
	enabled := item.Enabled
	cooldown := item.CooldownSeconds
	notifyRecovery := item.NotifyRecovery
	cond := item.Condition
	quiet := item.QuietHours
	row, err := normalizeAndValidateAlertRule(ruleID, nil, AlertRuleInput{
		Name:            item.Name,
		Description:     item.Description,
		Enabled:         &enabled,
		TriggerType:     item.TriggerType,
		Condition:       &cond,
		Scope:           &scope,
		Severity:        item.Severity,
		ChannelIDs:      item.ChannelIDs,
		CooldownSeconds: &cooldown,
		NotifyRecovery:  &notifyRecovery,
		QuietHours:      &quiet,
	}, now)
	if err != nil {
		return storage.AlertRuleRow{}, key, err
	}
	return row, key, nil
}

func (s *backupService) previewAlertRules(
	ctx context.Context,
	incoming []BackupAlertRule,
	agentIDMap map[string]string,
	serviceIDMap map[int]int,
	backupServices []BackupService,
	existingServices []storage.Service,
	result *BackupImportResult,
) error {
	if len(incoming) == 0 {
		return nil
	}
	existingByID := map[string]struct{}{}
	existingByName := map[string]struct{}{}
	if ruleStore, ok := s.store.(backupAlertRuleStore); ok {
		rows, err := ruleStore.ListAlertRules(ctx)
		if err != nil {
			return err
		}
		for _, row := range rows {
			existingByID[row.ID] = struct{}{}
			existingByName[strings.ToLower(strings.TrimSpace(row.Name))] = struct{}{}
		}
	}
	backupServiceIDs := backupServiceIDSet(backupServices)
	existingServiceIDs := backupServiceIDSet(existingServices)
	now := s.now().UTC()
	for _, item := range incoming {
		row, key, err := s.prepareBackupAlertRuleRow(item, agentIDMap, serviceIDMap, backupServiceIDs, existingServiceIDs, now)
		if err != nil {
			addBackupAlertRuleSkippedInvalid(result, key, err.Error())
			continue
		}
		nameKey := strings.ToLower(strings.TrimSpace(row.Name))
		if _, dupID := existingByID[row.ID]; dupID {
			addBackupAlertRuleSkippedConflict(result, key, "alert rule id already exists")
			continue
		}
		if _, dupName := existingByName[nameKey]; dupName {
			addBackupAlertRuleSkippedConflict(result, key, "alert rule name already exists")
			continue
		}
		existingByID[row.ID] = struct{}{}
		existingByName[nameKey] = struct{}{}
		addBackupAlertRuleImported(result, key)
	}
	return nil
}

func (s *backupService) importAlertRules(
	ctx context.Context,
	incoming []BackupAlertRule,
	agentIDMap map[string]string,
	serviceIDMap map[int]int,
	backupServices []BackupService,
	existingServices []storage.Service,
	result *BackupImportResult,
) error {
	if len(incoming) == 0 {
		return nil
	}
	ruleStore, ok := s.store.(backupAlertRuleStore)
	if !ok {
		return nil
	}
	rows, err := ruleStore.ListAlertRules(ctx)
	if err != nil {
		return err
	}
	existingByID := make(map[string]struct{}, len(rows))
	existingByName := make(map[string]struct{}, len(rows))
	for _, row := range rows {
		existingByID[row.ID] = struct{}{}
		existingByName[strings.ToLower(strings.TrimSpace(row.Name))] = struct{}{}
	}
	backupServiceIDs := backupServiceIDSet(backupServices)
	existingServiceIDs := backupServiceIDSet(existingServices)
	now := s.now().UTC()
	for _, item := range incoming {
		row, key, err := s.prepareBackupAlertRuleRow(item, agentIDMap, serviceIDMap, backupServiceIDs, existingServiceIDs, now)
		if err != nil {
			addBackupAlertRuleSkippedInvalid(result, key, err.Error())
			continue
		}
		nameKey := strings.ToLower(strings.TrimSpace(row.Name))
		if _, dupID := existingByID[row.ID]; dupID {
			addBackupAlertRuleSkippedConflict(result, key, "alert rule id already exists")
			continue
		}
		if _, dupName := existingByName[nameKey]; dupName {
			addBackupAlertRuleSkippedConflict(result, key, "alert rule name already exists")
			continue
		}
		if err := ruleStore.SaveAlertRule(ctx, row); err != nil {
			return err
		}
		existingByID[row.ID] = struct{}{}
		existingByName[nameKey] = struct{}{}
		addBackupAlertRuleImported(result, key)
	}
	return nil
}
