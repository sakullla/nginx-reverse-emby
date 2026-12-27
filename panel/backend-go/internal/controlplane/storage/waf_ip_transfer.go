package storage

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/marketplace"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/plugins"
	sdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Stored on the destination instance, outside user-editable configuration.
// The old chain names remain valid for saved HTTP, L4 and managed entries.
// While an Agent is applying the candidate, the active catalog still uses
// the old instance. Only the desired catalog reads the prepared config.
type wafIPTransfer struct {
	SourceID         string          `json:"source_id"`
	Incarnation      string          `json:"incarnation"`
	Chains           []string        `json:"chains"`
	OperationID      string          `json:"operation_id"`
	PendingConfig    json.RawMessage `json:"pending_config,omitempty"`
	SourceVersion    uint64          `json:"source_version,omitempty"`
	SettingsRevision uint64          `json:"settings_revision,omitempty"`
}

func (row PluginInstanceRow) ipTransfer() (wafIPTransfer, error) {
	var state wafIPTransfer
	if row.WAFIPTransferJSON == "" {
		return state, nil
	}
	if row.PluginID != "waf" || json.Unmarshal([]byte(row.WAFIPTransferJSON), &state) != nil ||
		state.SourceID == row.ID || ValidatePluginPolicyIdentity(state.SourceID) != nil ||
		state.Incarnation == "" || state.OperationID == "" || len(state.Chains) == 0 {
		return state, fmt.Errorf("%w: invalid WAF IP transfer", ErrPluginConflict)
	}
	for _, id := range state.Chains {
		if ValidatePluginPolicyIdentity(id) != nil {
			return state, ErrPluginConflict
		}
	}
	return state, nil
}

// WAFRuntimeConfig lets the candidate control plane start with the same rules
// as its Agent projection. The old process is stopped only after promotion.
func (row PluginInstanceRow) WAFRuntimeConfig(operationID, config string) (string, string, error) {
	state, err := row.ipTransfer()
	if err != nil || state.SourceID == "" || state.OperationID != operationID {
		return config, "", err
	}
	if len(state.PendingConfig) > 0 {
		return string(state.PendingConfig), "", nil
	}
	return config, state.SourceID, nil
}

func (s *GormStore) ipTransferPackage(ctx context.Context, installed InstalledPluginRow, pending bool) (PluginPackageRow, sdk.Manifest, error) {
	ref := policyPackageBinding(installed, pending)
	var pkg PluginPackageRow
	var manifest sdk.Manifest
	if err := s.db.WithContext(ctx).Where("identity = ? AND digest = ?", ref.identity, ref.digest).First(&pkg).Error; err != nil {
		return pkg, manifest, err
	}
	if ref.sourceKind != marketplace.SourceKindOfficial || ref.sourceID != marketplace.OfficialSourceID ||
		json.Unmarshal([]byte(pkg.ManifestJSON), &manifest) != nil || manifest.ID != installed.PluginID ||
		validatePolicyPackage(installed, ref, pkg, manifest) != nil {
		return pkg, manifest, fmt.Errorf("%w: official policy package required for IP transfer", ErrPluginConflict)
	}
	var verifier officialAgentPackageVerifier
	return pkg, manifest, verifier.verify(ctx, s.db, s.dataRoot, pkg)
}

func (s *GormStore) reconcileWAFIPTransfer(ctx context.Context, mutation PluginMutation) error {
	if mutation.PluginID != "waf" || mutation.Installed == nil || mutation.DeletePlugin {
		return nil
	}
	installed := *mutation.Installed
	tx := s.db.WithContext(ctx)
	var dests []PluginInstanceRow
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("plugin_id = ?", "waf").Find(&dests).Error; err != nil {
		return err
	}
	if len(dests) == 0 {
		return nil
	}
	dest := dests[0]
	state, err := dest.ipTransfer()
	if err != nil {
		return err
	}
	if state.SourceID != "" && len(state.PendingConfig) == 0 {
		// A rollback to a Web-only package cannot silently drop adopted rules.
		if mutation.Operation.Kind == "rollback" || mutation.Operation.Kind == "upgrade" {
			_, manifest, err := s.ipTransferPackage(ctx, installed, true)
			if err != nil {
				return err
			}
			if !IsIntegratedWAF(installed.ActiveSourceKind, manifest) {
				return fmt.Errorf("%w: the candidate cannot preserve migrated IP controls", ErrPluginConflict)
			}
		}
		return nil
	}
	if len(state.PendingConfig) > 0 && (mutation.Operation.Status == "failed" || installed.DesiredLifecycle != "enabled" || mutation.SupersededOperationID == state.OperationID) {
		// No source row, setting or binding has changed during staging.
		return tx.Model(&PluginInstanceRow{}).Where("id = ?", dest.ID).Update("waf_ip_transfer_json", "").Error
	}
	if !installedProjectsDesiredPolicy(installed) || mutation.Operation.Status == "failed" {
		return nil
	}
	var old InstalledPluginRow
	err = tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("plugin_id = ?", "ip-policy").First(&old).Error
	if errors.Is(err, gorm.ErrRecordNotFound) && state.SourceID == "" {
		return nil
	}
	if err != nil {
		return err
	}
	if old.ActiveSourceKind != marketplace.SourceKindOfficial || installed.ActiveSourceKind != marketplace.SourceKindOfficial {
		return nil
	}
	ref := policyPackageBinding(installed, true)
	var candidate PluginPackageRow
	if err := tx.Where("identity = ? AND digest = ?", ref.identity, ref.digest).First(&candidate).Error; err != nil {
		return err
	}
	var target sdk.Manifest
	if err := json.Unmarshal([]byte(candidate.ManifestJSON), &target); err != nil {
		return err
	}
	if !IsIntegratedWAF(ref.sourceKind, target) {
		return nil
	}
	if _, _, err := s.ipTransferPackage(ctx, installed, true); err != nil {
		return err
	}

	var sources []PluginInstanceRow
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("plugin_id = ?", old.PluginID).Find(&sources).Error; err != nil {
		return err
	}
	if len(sources) == 0 && state.SourceID == "" {
		return nil
	}
	if len(sources) != 1 || len(dests) != 1 {
		return fmt.Errorf("%w: IP transfer requires one source and one destination", ErrPluginConflict)
	}
	source := sources[0]
	projected, ok := policyInstanceProjection(installed, dest, true)
	if !ok {
		return fmt.Errorf("%w: WAF destination not ready", ErrPluginConflict)
	}
	if source.IncarnationID == "" || source.ResourceGroupID != projected.ResourceGroupID || source.ConfigVersion == 0 ||
		source.PendingOperationID != "" || source.PendingVersion != 0 || old.PendingOperationID != "" ||
		(old.CurrentLifecycle != "active" && old.CurrentLifecycle != "disabled") ||
		source.DesiredEnabled != (old.CurrentLifecycle == "active") || source.DesiredEnabled != (old.DesiredLifecycle == "enabled") {
		return fmt.Errorf("%w: old IP policy is busy, inconsistent or belongs to another group", ErrPluginConflict)
	}
	_, legacy, err := s.ipTransferPackage(ctx, old, false)
	if err != nil {
		return err
	}
	handling, err := sdk.PolicyModeHandlingForManifest(legacy)
	if err != nil || handling != sdk.PolicyModeHandlingRaw || legacy.Runtime.PolicyKind != "ip" ||
		!sdk.RuntimeProjectsControlPlaneUIAndAgentPolicy(legacy.Runtime) ||
		!slices.Contains(legacy.ExtensionPoints, sdk.ExtensionHTTPRequest) || !slices.Contains(legacy.ExtensionPoints, sdk.ExtensionL4Accept) {
		return fmt.Errorf("%w: old IP policy has an incompatible contract", ErrPluginConflict)
	}
	settings, err := s.GetPluginPolicySettings(ctx, source.ID)
	if err != nil {
		return err
	}
	if _, err := s.PolicySettingsSnapshot(ctx, source, handling, nil); err != nil || settings.DefaultMode == "" {
		return fmt.Errorf("%w: old IP policy has no valid mode", ErrPluginConflict)
	}
	targetSettings, err := s.GetPluginPolicySettings(ctx, dest.ID)
	if err != nil {
		return err
	}
	if targetSettings.Revision != 1 || targetSettings.DefaultMode != string(sdk.PolicyModeObserve) {
		return fmt.Errorf("%w: WAF already has IP settings", ErrPluginConflict)
	}
	for _, model := range []any{&PluginPolicyEntryModeRow{}, &PluginDatasetConsumptionRow{}, &DatasetBindingRow{}} {
		var count int64
		if err := tx.Model(model).Where("instance_id = ?", dest.ID).Count(&count).Error; err != nil {
			return err
		}
		if count != 0 {
			return fmt.Errorf("%w: WAF already has IP overrides or bindings", ErrPluginConflict)
		}
	}
	merged, err := adoptWAFConfig(candidate, projected, source)
	if err != nil {
		return err
	}
	if state.SourceID != "" && (state.SourceID != source.ID || state.Incarnation != source.IncarnationID ||
		state.SourceVersion != source.StateVersion || state.SettingsRevision != settings.Revision ||
		state.OperationID != mutation.Operation.ID || string(state.PendingConfig) != string(merged)) {
		return fmt.Errorf("%w: IP policy changed during WAF activation", ErrPluginConflict)
	}
	chains, err := CanonicalPluginPolicyChains(source.PolicyChainsJSON)
	if err != nil {
		return err
	}
	if len(chains) == 0 {
		chains = []string{source.ID}
	}
	state = wafIPTransfer{SourceID: source.ID, Incarnation: source.IncarnationID, Chains: chains, OperationID: mutation.Operation.ID}
	values := map[string]any{}
	if installed.PendingOperationID != "" {
		if installed.PendingOperationID != mutation.Operation.ID {
			return ErrPluginConflict
		}
		state.PendingConfig = merged
		state.SourceVersion = source.StateVersion
		state.SettingsRevision = settings.Revision
	} else {
		if mutation.Operation.Status != "succeeded" {
			return ErrPluginConflict
		}
		if err := transferIPRecords(tx, source, dest, old, settings, mutation); err != nil {
			return err
		}
		values["config_json"] = string(merged)
	}
	metadata, err := json.Marshal(state)
	if err != nil {
		return err
	}
	values["waf_ip_transfer_json"] = string(metadata)
	result := tx.Model(&PluginInstanceRow{}).Where("id = ? AND state_version = ?", dest.ID, dest.StateVersion).Updates(values)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrPluginConflict
	}
	return nil
}

func adoptWAFConfig(pkg PluginPackageRow, dest, source PluginInstanceRow) (json.RawMessage, error) {
	web, err := decodeWAFConfig(json.RawMessage(dest.ConfigJSON))
	if err != nil {
		return nil, err
	}
	if _, exists := web["ip_policy"]; exists {
		return nil, fmt.Errorf("%w: refusing to overwrite WAF IP policy", ErrPluginConflict)
	}
	if !source.DesiredEnabled {
		web["ip_disabled"] = json.RawMessage("true")
	}
	raw, err := json.Marshal(web)
	if err != nil {
		return nil, err
	}
	schema, err := plugins.DecodeConfigSchema([]byte(pkg.ConfigSchemaJSON))
	if err != nil {
		return nil, err
	}
	ip := source.ConfigJSON
	if strings.TrimSpace(ip) == "{}" {
		ip = defaultWAFIPConfig
	}
	return MergeWAFConfig(raw, json.RawMessage(ip), true, schema)
}

func transferIPRecords(tx *gorm.DB, source, dest PluginInstanceRow, old InstalledPluginRow, settings PluginPolicySettingsRow, mutation PluginMutation) error {
	var records []PluginDatasetConsumptionRow
	if err := tx.Where("instance_id = ?", source.ID).Find(&records).Error; err != nil {
		return err
	}
	for _, row := range records {
		if row.RecordJSON == "" {
			continue
		}
		var record sdk.DatasetBindingRecord
		if json.Unmarshal([]byte(row.RecordJSON), &record) != nil || record.Validate() != nil ||
			record.InstanceID != source.ID || record.SourceID != row.SourceID || record.Revision != row.Revision {
			return fmt.Errorf("%w: invalid IP dataset binding", ErrPluginConflict)
		}
		record.InstanceID = dest.ID
		if err := record.Validate(); err != nil {
			return err
		}
		raw, err := json.Marshal(record)
		if err != nil {
			return err
		}
		if err := tx.Model(&PluginDatasetConsumptionRow{}).Where("instance_id = ? AND source_id = ?", source.ID, row.SourceID).Update("record_json", string(raw)).Error; err != nil {
			return err
		}
	}
	for _, model := range []any{&PluginPolicyEntryModeRow{}, &PluginDatasetConsumptionRow{}, &DatasetBindingRow{}} {
		if err := tx.Model(model).Where("instance_id = ?", source.ID).Update("instance_id", dest.ID).Error; err != nil {
			return err
		}
	}
	if err := tx.Model(&PluginPolicySettingsRow{}).Where("instance_id = ?", dest.ID).Updates(map[string]any{"revision": settings.Revision, "default_mode": settings.DefaultMode}).Error; err != nil {
		return err
	}

	// Retain the old configuration, incarnation, package and audit history.
	// No grant, replay key or process identity crosses into the new plugin.
	now := mutation.Operation.CreatedAt
	if mutation.Operation.CompletedAt != nil {
		now = *mutation.Operation.CompletedAt
	}
	updated := tx.Model(&PluginInstanceRow{}).Where("id = ? AND state_version = ?", source.ID, source.StateVersion).
		Updates(map[string]any{"desired_enabled": false, "current_state": "disabled", "state_version": source.StateVersion + 1, "updated_at": now})
	if updated.Error != nil {
		return updated.Error
	}
	if updated.RowsAffected != 1 {
		return ErrPluginConflict
	}
	if err := tx.Where("plugin_id = ?", old.PluginID).Delete(&PluginGrantRow{}).Error; err != nil {
		return err
	}
	removed := tx.Where("plugin_id = ? AND state_version = ?", old.PluginID, old.StateVersion).Delete(&InstalledPluginRow{})
	if removed.Error != nil {
		return removed.Error
	}
	if removed.RowsAffected != 1 {
		return ErrPluginConflict
	}
	details, _ := json.Marshal(map[string]string{"source": source.ID, "operation_id": mutation.Operation.ID})
	return tx.Create(&AuditEventRow{ID: fmt.Sprintf("%x", sha256.Sum256([]byte("waf-ip/"+mutation.Operation.ID))), ResourceGroupID: dest.ResourceGroupID, ActorID: mutation.Operation.ActorID, Action: "plugin.waf.migrate-ip", TargetKind: "plugin_instance", TargetID: dest.ID, Result: "success", MetadataJSON: string(details), CreatedAt: now}).Error
}

// LegacyIPIdentity is available only on the Host-verified migration projection.
// Existing envelopes can retain this owner. The Agent always sees the WAF ID.
func (stage PolicyStage) LegacyIPIdentity() string {
	if stage.Kind == "ip" && stage.PluginID == "waf" {
		return stage.legacyIPID
	}
	return ""
}

// CheckIPPolicyWrite is called inside the existing mutation transaction after
// locking the instance. An in-flight transfer pins the old policy until the
// candidate is promoted or discarded.
func (s *GormStore) CheckIPPolicyWrite(ctx context.Context, pluginID string) error {
	if pluginID != "ip-policy" && pluginID != "waf" {
		return nil
	}
	var rows []PluginInstanceRow
	if err := s.db.WithContext(ctx).Select("id", "plugin_id", "waf_ip_transfer_json").Where("plugin_id = ? AND waf_ip_transfer_json <> ''", "waf").Find(&rows).Error; err != nil {
		return err
	}
	for _, row := range rows {
		transfer, err := row.ipTransfer()
		if err != nil {
			return err
		}
		if len(transfer.PendingConfig) > 0 || pluginID == "ip-policy" {
			return fmt.Errorf("%w: WAF is taking ownership of IP access controls", ErrPluginConflict)
		}
	}
	return nil
}

func (row PluginInstanceRow) OwnsRetiredIP(source PluginInstanceRow) bool {
	state, err := row.ipTransfer()
	return err == nil && len(state.PendingConfig) == 0 && state.SourceID != "" && state.SourceID == source.ID && state.Incarnation == source.IncarnationID
}
