package storage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/marketplace"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/plugins"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// CopyDefaultMigrationRows copies durable control-plane state while leaving
// high-volume traffic history tables behind.
func CopyDefaultMigrationRows(ctx context.Context, source, target *GormStore) error {
	if source == nil || target == nil {
		return fmt.Errorf("source and target stores are required")
	}
	if err := prepareServiceCenterLegacyCopyTarget(ctx, source, target); err != nil {
		return err
	}
	journal := newPluginMigrationFilesystemJournal(filepath.Join(target.dataRoot, "plugins", "packages"))
	err := target.writeTransaction(ctx, func(tx *gorm.DB) error {
		return copyDefaultMigrationRows(ctx, source, target.transactionView(tx), journal)
	})
	if err != nil {
		return errors.Join(err, journal.rollback())
	}
	return nil
}

func copyDefaultMigrationRows(ctx context.Context, source, target *GormStore, journal *pluginMigrationFilesystemJournal) error {
	if err := validatePluginVariantReferences(ctx, source.db); err != nil {
		return err
	}
	sourceActivated := false
	if source.db.Migrator().HasTable(&OfficialMarketActivationRow{}) {
		var err error
		sourceActivated, err = officialMarketActivated(source.db.WithContext(ctx), marketplace.OfficialSourceID)
		if err != nil {
			return err
		}
	}
	if sourceActivated {
		if err := recordOfficialMarketActivation(target.db.WithContext(ctx), marketplace.OfficialSourceID); err != nil {
			return err
		}
	} else {
		targetActivated, err := officialMarketActivated(target.db.WithContext(ctx), marketplace.OfficialSourceID)
		if err != nil {
			return err
		}
		if targetActivated {
			return errors.New("database migration cannot replace an activated official market with legacy provenance")
		}
	}
	if source.db.Migrator().HasTable(&OfficialPackageVersionRow{}) {
		var publications []OfficialPackageVersionRow
		if err := source.db.WithContext(ctx).Find(&publications).Error; err != nil {
			return err
		}
		for _, publication := range publications {
			if err := retainOfficialPackageVersion(target.db.WithContext(ctx), publication); err != nil {
				return err
			}
		}
	}

	tables := []any{
		&AgentRow{},
		&LocalAgentStateRow{},
		&VersionPolicyRow{},
		&MetaRow{},
		&UserRow{},
		&SessionRow{},
		&RoleRow{},
		&PermissionRow{},
		&RolePermissionRow{},
		&RoleBindingRow{},
		&ResourceGroupRow{},
		&ResourceGroupGrantRow{},
		&ResourceBindingRow{},
		&QuotaPolicyRow{},
		&QuotaUsageRow{},
		&QuotaPolicyUsageRow{},
		&QuotaAllocationRow{},
		&AuditEventRow{},
		&SecretRow{},
		&SecretVersionRow{},
		&PluginScopedSecretOperationRow{},
		&PluginScopedSecretDeliveryRow{},
		&PluginPolicySettingsRow{}, &PluginPolicyEntryModeRow{}, &PluginDatasetConsumptionRow{}, &PluginConsumptionOperationRow{},
		&MarketplaceSourceRow{},
		&MarketSnapshotRow{},
		&MarketEntryRow{},
		&MarketplaceRefreshOperationRow{},
		&PluginPackageAcquisitionRow{},
		&PluginPackageStagingRow{},
		&PluginCacheGCIntentRow{},
		&PluginDigestFenceRow{},
		&MarketplaceSourceDeletionRow{},
		&MarketplaceDirectoryCleanupRow{},
		&PluginArtifactRow{},
		&InstalledPluginRow{},
		&PluginInstanceRow{},
		&PluginPolicyAgentRevisionRow{},
		&PluginGrantRow{},
		&PluginOperationRow{},
		&PluginOperationScopeRow{},
		&PluginOperationSecretRow{},
		&PluginAgentRuntimeStatusRow{},
		&PluginRuntimeLogRow{},
		&PluginControlPlaneLogOutboxRow{},
		&PluginRuntimeLogReportRow{},
	}
	for _, table := range tables {
		if _, ok := table.(*MarketSnapshotRow); ok {
			if err := copyMarketSnapshotRows(ctx, source, target); err != nil {
				return err
			}
			continue
		}
		if _, ok := table.(*MarketplaceSourceDeletionRow); ok {
			if err := copyMarketplaceSourceDeletionRows(ctx, source, target); err != nil {
				return err
			}
			continue
		}
		if _, ok := table.(*MarketplaceDirectoryCleanupRow); ok {
			if err := copyMarketplaceDirectoryCleanupRows(ctx, source, target); err != nil {
				return err
			}
			continue
		}
		if _, ok := table.(*PluginCacheGCIntentRow); ok {
			if err := copyPluginCacheGCIntentRows(ctx, source, target, journal); err != nil {
				return err
			}
			continue
		}
		if _, ok := table.(*PluginDigestFenceRow); ok {
			if err := copyPluginDigestFenceRows(ctx, source, target); err != nil {
				return err
			}
			continue
		}
		if _, ok := table.(*InstalledPluginRow); ok {
			if err := copyPluginPackageRows(ctx, source, target, journal); err != nil {
				return err
			}
		}
		if _, ok := table.(*PluginArtifactRow); ok {
			// Package rows and their artifact projections are copied together so
			// the target never observes a package without its runtime matrix.
			continue
		}
		if err := copyRows(ctx, source, target, table); err != nil {
			return err
		}
	}
	if err := copySharedMigrationRows(ctx, source, target); err != nil {
		return err
	}
	if err := copyPKIMigrationRows(ctx, source, target); err != nil {
		return err
	}
	if err := copyTrafficPolicies(ctx, source, target); err != nil {
		return err
	}
	if err := copyTrafficBaselines(ctx, source, target); err != nil {
		return err
	}

	if err := reconcilePluginVariantReferences(ctx, target.db); err != nil {
		return err
	}
	if err := backfillPluginAgentRuntimeAuthority(ctx, target.db); err != nil {
		return err
	}
	if err := normalizeLegacyControlPlanePluginTargets(ctx, target.db, target.LocalAgentID()); err != nil {
		return err
	}
	if err := backfillPluginOwnershipAndAcquisitions(ctx, target.db, target.LocalAgentID()); err != nil {
		return err
	}
	return copyManagedCertificateMaterials(ctx, source, target)
}

type pluginMigrationFilesystemJournal struct {
	root    string
	created []string
}

func newPluginMigrationFilesystemJournal(root string) *pluginMigrationFilesystemJournal {
	absolute, _ := filepath.Abs(root)
	return &pluginMigrationFilesystemJournal{root: filepath.Clean(absolute)}
}

func (journal *pluginMigrationFilesystemJournal) recordCreated(path string) {
	if journal == nil {
		return
	}
	journal.created = append(journal.created, filepath.Clean(path))
}

func (journal *pluginMigrationFilesystemJournal) rollback() error {
	if journal == nil {
		return nil
	}
	seen := make(map[string]struct{}, len(journal.created))
	var rollbackErr error
	for index := len(journal.created) - 1; index >= 0; index-- {
		path := journal.created[index]
		if _, exists := seen[path]; exists {
			continue
		}
		seen[path] = struct{}{}
		rollbackErr = errors.Join(rollbackErr, removePluginMigrationFilesystemObject(journal.root, path))
	}
	return rollbackErr
}

func removePluginMigrationFilesystemObject(root, path string) error {
	root, _ = filepath.Abs(root)
	path, _ = filepath.Abs(path)
	relative, err := filepath.Rel(root, path)
	if err != nil || relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return errors.New("plugin migration rollback path is outside cache root")
	}
	relative = filepath.Clean(relative)
	if relative == ".gc" || strings.HasPrefix(relative, ".gc"+string(filepath.Separator)) {
		digest, digestErr := plugins.ComputePackageDigest(path)
		if digestErr != nil {
			return digestErr
		}
		return marketplace.QuarantineAndDeleteVerifiedPackage(root, digest, filepath.ToSlash(relative))
	}
	parts := strings.Split(filepath.ToSlash(relative), "/")
	if len(parts) == 1 && marketplace.IsDigest(parts[0]) {
		quarantine := filepath.ToSlash(filepath.Join(".gc", parts[0]+"-migration-rollback"))
		return marketplace.QuarantineAndDeleteVerifiedPackage(root, parts[0], quarantine)
	}
	if len(parts) != 2 || !marketplace.IsDigest(parts[0]) || !marketplace.IsDigest(parts[1]) {
		return errors.New("plugin migration rollback path is not a supported cache object")
	}
	claim := marketplace.PackageGCClaim{
		SourceID:          "migration-rollback",
		Digest:            parts[1],
		SignerFingerprint: parts[0],
		Token:             "migration-rollback",
		QuarantineID:      "migration-rollback-" + parts[1][:16],
	}
	return marketplace.QuarantineAndDeleteVerifiedPackageVariant(root, claim)
}

func reconcilePluginVariantReferences(ctx context.Context, db *gorm.DB) error {
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var packages []PluginPackageRow
		if err := tx.Order("identity").Find(&packages).Error; err != nil {
			return err
		}
		byIdentity := make(map[string]PluginPackageRow, len(packages))
		byDigest := make(map[string][]PluginPackageRow, len(packages))
		for _, row := range packages {
			identity := strings.ToLower(strings.TrimSpace(row.Identity))
			digest := strings.ToLower(strings.TrimSpace(row.Digest))
			byIdentity[identity] = row
			byDigest[digest] = append(byDigest[digest], row)
		}
		resolve := func(identity, digest, sourceID string, allowDetached bool) (string, error) {
			identity = strings.ToLower(strings.TrimSpace(identity))
			digest = strings.ToLower(strings.TrimSpace(digest))
			sourceID = strings.TrimSpace(sourceID)
			if digest == "" {
				if identity != "" {
					return "", errors.New("plugin package variant reference has an identity without a digest")
				}
				return "", nil
			}
			if row, ok := byIdentity[identity]; ok {
				if !strings.EqualFold(row.Digest, digest) {
					return "", fmt.Errorf("plugin package %s variant identity has a different digest", digest)
				}
				if sourceID != "" && strings.TrimSpace(row.SourceID) != sourceID {
					return "", fmt.Errorf("plugin package %s variant identity belongs to source %q, not %q", digest, row.SourceID, sourceID)
				}
				return row.Identity, nil
			}
			candidates := byDigest[digest]
			if identity != "" && identity != digest {
				if len(candidates) == 0 && allowDetached {
					return identity, nil
				}
				return "", fmt.Errorf("plugin package %s variant identity has no matching package candidate", digest)
			}
			if len(candidates) == 0 {
				return "", fmt.Errorf("plugin package %s variant reference has no package candidate", digest)
			}
			if sourceID != "" {
				filtered := make([]PluginPackageRow, 0, len(candidates))
				for _, candidate := range candidates {
					if candidate.SourceID == sourceID {
						filtered = append(filtered, candidate)
					}
				}
				candidates = filtered
			}
			if len(candidates) != 1 {
				return "", fmt.Errorf("plugin package %s variant reference is ambiguous for source %q", digest, sourceID)
			}
			return candidates[0].Identity, nil
		}

		var artifacts []PluginArtifactRow
		if err := tx.Find(&artifacts).Error; err != nil {
			return err
		}
		for _, row := range artifacts {
			resolved, err := resolve(row.PackageIdentity, row.PackageDigest, "", false)
			if err != nil {
				return err
			}
			artifactID := pluginStorageDigest(resolved, strings.TrimSpace(row.Path))
			if err := tx.Model(&PluginArtifactRow{}).Where("id = ?", row.ID).Updates(map[string]any{"id": artifactID, "package_identity": resolved}).Error; err != nil {
				return err
			}
		}

		var installed []InstalledPluginRow
		if err := tx.Find(&installed).Error; err != nil {
			return err
		}
		installedByPlugin := make(map[string]InstalledPluginRow, len(installed))
		for index := range installed {
			row := &installed[index]
			var err error
			if row.ActivePackageIdentity, err = resolve(row.ActivePackageIdentity, row.ActivePackageDigest, row.ActiveSourceID, false); err != nil {
				return err
			}
			if row.StagedPackageIdentity, err = resolve(row.StagedPackageIdentity, row.StagedPackageDigest, row.StagedSourceID, false); err != nil {
				return err
			}
			if row.RollbackPackageIdentity, err = resolve(row.RollbackPackageIdentity, row.RollbackPackageDigest, row.RollbackSourceID, false); err != nil {
				return err
			}
			pendingSourceID := row.ActiveSourceID
			if row.PendingTargetDigest != "" && strings.EqualFold(row.PendingTargetDigest, row.StagedPackageDigest) {
				pendingSourceID = row.StagedSourceID
			}
			if row.PendingTargetIdentity, err = resolve(row.PendingTargetIdentity, row.PendingTargetDigest, pendingSourceID, false); err != nil {
				return err
			}
			if err := tx.Model(&InstalledPluginRow{}).Where("plugin_id = ?", row.PluginID).Updates(map[string]any{
				"active_package_identity": row.ActivePackageIdentity, "staged_package_identity": row.StagedPackageIdentity,
				"rollback_package_identity": row.RollbackPackageIdentity, "pending_target_identity": row.PendingTargetIdentity,
			}).Error; err != nil {
				return err
			}
			installedByPlugin[row.PluginID] = *row
		}

		var grants []PluginGrantRow
		if err := tx.Find(&grants).Error; err != nil {
			return err
		}
		for _, row := range grants {
			identity := row.PackageIdentity
			if current, ok := installedByPlugin[row.PluginID]; ok && strings.EqualFold(current.ActivePackageDigest, row.PackageDigest) {
				identity = current.ActivePackageIdentity
			}
			resolved, err := resolve(identity, row.PackageDigest, "", false)
			if err != nil {
				return err
			}
			if err := tx.Model(&PluginGrantRow{}).Where("id = ?", row.ID).Update("package_identity", resolved).Error; err != nil {
				return err
			}
		}

		var operations []PluginOperationRow
		if err := tx.Find(&operations).Error; err != nil {
			return err
		}
		for _, row := range operations {
			candidate, err := resolvePluginOperationMigrationCandidate(row, byIdentity, byDigest)
			if err != nil {
				return err
			}
			if candidate != nil {
				if err := BindPluginOperationPackage(&row, *candidate); err != nil {
					return fmt.Errorf("plugin operation %s package provenance: %w", row.ID, err)
				}
			}
			if err := tx.Model(&PluginOperationRow{}).Where("id = ?", row.ID).Updates(map[string]any{
				"target_package_identity": row.TargetPackageIdentity, "source_id": row.SourceID,
				"source_kind": row.SourceKind, "source_risk_label": row.SourceRiskLabel,
				"target_signature_key_id": row.TargetSignatureKeyID, "target_signature_public_key": row.TargetSignaturePublicKey,
				"target_signature_fingerprint": row.TargetSignatureFingerprint,
			}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func validatePluginVariantReferences(ctx context.Context, db *gorm.DB) error {
	var packages []PluginPackageRow
	if err := db.WithContext(ctx).Find(&packages).Error; err != nil {
		return err
	}
	byIdentity := make(map[string]PluginPackageRow, len(packages))
	byDigest := make(map[string][]PluginPackageRow, len(packages))
	for _, row := range packages {
		identity := strings.ToLower(strings.TrimSpace(row.Identity))
		digest := strings.ToLower(strings.TrimSpace(row.Digest))
		if identity != "" {
			byIdentity[identity] = row
		}
		if digest != "" {
			byDigest[digest] = append(byDigest[digest], row)
		}
	}
	validate := func(kind, identity, digest, sourceID string, allowDetached bool) error {
		identity = strings.ToLower(strings.TrimSpace(identity))
		digest = strings.ToLower(strings.TrimSpace(digest))
		sourceID = strings.TrimSpace(sourceID)
		if identity == "" && digest == "" {
			return nil
		}
		if digest == "" {
			return fmt.Errorf("%s plugin package reference has an identity without a digest", kind)
		}
		if row, ok := byIdentity[identity]; identity != "" && ok {
			if !strings.EqualFold(row.Digest, digest) {
				return fmt.Errorf("%s plugin package %s identity has a different digest", kind, digest)
			}
			if sourceID != "" && strings.TrimSpace(row.SourceID) != sourceID {
				return fmt.Errorf("%s plugin package %s identity belongs to source %q, not %q", kind, digest, row.SourceID, sourceID)
			}
			return nil
		}
		candidates := byDigest[digest]
		if identity != "" && identity != digest {
			if len(candidates) == 0 && allowDetached {
				return nil
			}
			return fmt.Errorf("%s plugin package %s identity has no matching package candidate", kind, digest)
		}
		if sourceID != "" {
			filtered := make([]PluginPackageRow, 0, len(candidates))
			for _, candidate := range candidates {
				if candidate.SourceID == sourceID {
					filtered = append(filtered, candidate)
				}
			}
			candidates = filtered
		}
		if len(candidates) == 0 {
			return fmt.Errorf("%s plugin package %s reference has no package candidate", kind, digest)
		}
		return nil
	}

	var installed []InstalledPluginRow
	if err := db.WithContext(ctx).Find(&installed).Error; err != nil {
		return err
	}
	for _, row := range installed {
		for _, reference := range []struct {
			kind, identity, digest, sourceID string
		}{
			{"active", row.ActivePackageIdentity, row.ActivePackageDigest, row.ActiveSourceID},
			{"staged", row.StagedPackageIdentity, row.StagedPackageDigest, row.StagedSourceID},
			{"rollback", row.RollbackPackageIdentity, row.RollbackPackageDigest, row.RollbackSourceID},
			{"pending", row.PendingTargetIdentity, row.PendingTargetDigest, pendingPluginMigrationSourceID(row)},
		} {
			if err := validate(reference.kind, reference.identity, reference.digest, reference.sourceID, false); err != nil {
				return err
			}
		}
	}

	var grants []PluginGrantRow
	if err := db.WithContext(ctx).Find(&grants).Error; err != nil {
		return err
	}
	for _, row := range grants {
		if err := validate("grant", row.PackageIdentity, row.PackageDigest, "", false); err != nil {
			return err
		}
	}

	var operations []PluginOperationRow
	if err := db.WithContext(ctx).Find(&operations).Error; err != nil {
		return err
	}
	for _, row := range operations {
		candidate, err := resolvePluginOperationMigrationCandidate(row, byIdentity, byDigest)
		if err != nil {
			return err
		}
		if candidate != nil {
			if err := BindPluginOperationPackage(&row, *candidate); err != nil {
				return fmt.Errorf("plugin operation %s package provenance: %w", row.ID, err)
			}
		}
	}
	return nil
}

func resolvePluginOperationMigrationCandidate(operation PluginOperationRow, byIdentity map[string]PluginPackageRow, byDigest map[string][]PluginPackageRow) (*PluginPackageRow, error) {
	digest := strings.ToLower(strings.TrimSpace(operation.TargetPackageDigest))
	identity := strings.ToLower(strings.TrimSpace(operation.TargetPackageIdentity))
	if digest == "" {
		if err := validatePluginOperationPackageProvenance(operation, nil); err != nil {
			return nil, fmt.Errorf("plugin operation %s package provenance: %w", operation.ID, err)
		}
		return nil, nil
	}
	if candidate, ok := byIdentity[identity]; ok {
		if !pluginOperationMigrationCandidateMatches(operation, candidate) {
			return nil, fmt.Errorf("plugin operation %s package provenance differs from candidate %s", operation.ID, candidate.Identity)
		}
		return &candidate, nil
	}
	if identity != "" && identity != digest {
		if err := validatePluginOperationPackageProvenance(operation, nil); err != nil {
			return nil, fmt.Errorf("plugin operation %s detached package provenance: %w", operation.ID, err)
		}
		return nil, nil
	}
	candidates := make([]PluginPackageRow, 0, len(byDigest[digest]))
	for _, candidate := range byDigest[digest] {
		if pluginOperationMigrationCandidateMatches(operation, candidate) {
			candidates = append(candidates, candidate)
		}
	}
	if len(candidates) != 1 {
		return nil, fmt.Errorf("plugin operation %s package %s provenance resolves to %d candidates", operation.ID, digest, len(candidates))
	}
	return &candidates[0], nil
}

func pluginOperationMigrationCandidateMatches(operation PluginOperationRow, candidate PluginPackageRow) bool {
	if !strings.EqualFold(operation.TargetPackageDigest, candidate.Digest) {
		return false
	}
	checks := [][2]string{
		{operation.SourceID, candidate.SourceID},
		{operation.SourceKind, candidate.SourceKind},
		{operation.SourceRiskLabel, candidate.SourceRiskLabel},
		{operation.TargetSignatureKeyID, candidate.SignatureKeyID},
		{operation.TargetSignaturePublicKey, candidate.SignaturePublicKey},
	}
	for _, check := range checks {
		if strings.TrimSpace(check[0]) != "" && strings.TrimSpace(check[0]) != strings.TrimSpace(check[1]) {
			return false
		}
	}
	if strings.TrimSpace(operation.TargetSignatureFingerprint) != "" && !strings.EqualFold(operation.TargetSignatureFingerprint, candidate.SignatureFingerprint) {
		return false
	}
	return true
}

func pendingPluginMigrationSourceID(row InstalledPluginRow) string {
	sourceID := row.ActiveSourceID
	if row.PendingTargetDigest != "" && strings.EqualFold(row.PendingTargetDigest, row.StagedPackageDigest) {
		sourceID = row.StagedSourceID
	}
	return sourceID
}

func copyPluginCacheGCIntentRows(ctx context.Context, source, target *GormStore, journal *pluginMigrationFilesystemJournal) error {
	var rows []PluginCacheGCIntentRow
	if err := source.db.WithContext(ctx).Find(&rows).Error; err != nil {
		return err
	}
	sourceRoot := filepath.Join(source.dataRoot, "plugins", "packages")
	targetRoot := filepath.Join(target.dataRoot, "plugins", "packages")
	for index := range rows {
		if rows[index].ObjectsPrepared {
			claim, objects, err := preparedPackageGCClaim(rows[index])
			if err != nil {
				return err
			}
			referenced, err := pluginVariantReferencedForMigration(ctx, source, claim.SourceID, claim.Digest, claim.SignerFingerprint)
			if err != nil {
				return err
			}
			if !referenced && claim.SourceID != marketplace.OfficialSourceID {
				for _, object := range objects {
					if err := copyPreparedPackageGCObject(sourceRoot, targetRoot, claim, object, journal); err != nil {
						return err
					}
				}
			}
			// The object list is authoritative once prepared. Do not retain a
			// legacy scalar pointer that may describe only one of several layouts.
			rows[index].QuarantinePath = ""
		} else if rows[index].QuarantinePath != "" {
			relative, sourcePath, err := relativePluginCachePath(sourceRoot, rows[index].QuarantinePath)
			if err != nil {
				return err
			}
			referenced, err := pluginVariantReferencedForMigration(ctx, source, rows[index].SourceID, rows[index].Digest, rows[index].SignerFingerprint)
			if err != nil {
				return err
			}
			if referenced || rows[index].SourceID == marketplace.OfficialSourceID {
				// The quarantine copy is the only verified source for a claimed
				// digest. Restore it to the target live namespace below and leave
				// the pending intent ready to re-evaluate durable references. An
				// unreferenced official object can be left behind with the source.
				rows[index].QuarantinePath = ""
			} else if rows[index].SignerFingerprint != "" {
				if err := migrateScalarPackageGCQuarantine(ctx, source, targetRoot, sourcePath, relative, &rows[index], journal); err != nil {
					return err
				}
			} else {
				targetPath := filepath.Join(targetRoot, relative)
				if _, err := os.Stat(sourcePath); err == nil {
					created, copyErr := copyGCQuarantineDirectory(sourcePath, targetPath, rows[index].Digest)
					if created {
						journal.recordCreated(targetPath)
					}
					if copyErr != nil {
						return copyErr
					}
				} else if !errors.Is(err, os.ErrNotExist) {
					return err
				}
				rows[index].QuarantinePath = filepath.ToSlash(relative)
			}
		}
		rows[index].Status = "pending"
		if !rows[index].ObjectsPrepared && rows[index].SignerFingerprint != "" && rows[index].QuarantinePath != "" {
			claim := marketplace.PackageGCClaim{SourceID: rows[index].SourceID, Digest: rows[index].Digest, SignerFingerprint: rows[index].SignerFingerprint, Token: rows[index].ClaimToken, QuarantineID: rows[index].QuarantineID, QuarantinePath: rows[index].QuarantinePath}
			if _, err := marketplace.PackageGCQuarantinePath(claim); err != nil {
				return err
			}
		}
		// A cross-store migration has no worker that can retain the source
		// generation. Preserve stable object/quarantine identities, but require
		// the target to mint fresh renewable fencing authority.
		rows[index].ClaimToken = ""
		rows[index].ClaimExpiresAt = time.Time{}
	}
	if len(rows) == 0 {
		return nil
	}
	conflict, err := migrationUpsertClause(ctx, target, &PluginCacheGCIntentRow{})
	if err != nil {
		return err
	}
	return target.db.WithContext(ctx).Clauses(conflict).Create(&rows).Error
}

func migrateScalarPackageGCQuarantine(ctx context.Context, source *GormStore, targetRoot, sourcePath, relative string, row *PluginCacheGCIntentRow, journal *pluginMigrationFilesystemJournal) error {
	if row == nil {
		return errors.New("plugin GC intent is required")
	}
	trust := marketplace.SignatureTrust{SourceID: strings.TrimSpace(row.SourceID), SourceKind: strings.TrimSpace(row.SignerSourceKind), KeyID: strings.TrimSpace(row.SignerKeyID), PublicKey: strings.TrimSpace(row.SignerPublicKey), Fingerprint: strings.ToLower(strings.TrimSpace(row.SignerFingerprint))}
	if err := marketplace.ValidateSignatureTrust(trust); err != nil {
		var candidate PluginPackageRow
		if findErr := source.db.WithContext(ctx).Where("source_id = ? AND digest = ? AND signature_fingerprint = ?", row.SourceID, strings.ToLower(strings.TrimSpace(row.Digest)), strings.ToLower(strings.TrimSpace(row.SignerFingerprint))).First(&candidate).Error; findErr != nil {
			return fmt.Errorf("legacy scalar package GC trust is unavailable: %w", findErr)
		}
		trust = marketplace.SignatureTrust{SourceID: candidate.SourceID, SourceKind: candidate.SourceKind, KeyID: candidate.SignatureKeyID, PublicKey: candidate.SignaturePublicKey, Fingerprint: candidate.SignatureFingerprint}
		if err := marketplace.ValidateSignatureTrust(trust); err != nil {
			return fmt.Errorf("legacy scalar package GC trust is invalid: %w", err)
		}
		row.SignerSourceKind, row.SignerKeyID, row.SignerPublicKey = trust.SourceKind, trust.KeyID, trust.PublicKey
	}
	claim := marketplace.PackageGCClaim{SourceID: trust.SourceID, Digest: strings.ToLower(strings.TrimSpace(row.Digest)), SignerFingerprint: trust.Fingerprint, QuarantineID: strings.TrimSpace(row.QuarantineID), QuarantinePath: filepath.ToSlash(relative), Trust: trust}
	if _, err := marketplace.PackageGCQuarantinePath(claim); err != nil {
		return fmt.Errorf("legacy scalar package GC quarantine path is invalid: %w", err)
	}
	if _, err := marketplace.NewPackageGCObject(claim, marketplace.PackageGCLayoutSigner); err != nil {
		claim.QuarantineID = scalarPackageGCQuarantineID(claim.Digest, relative)
	}
	claim.QuarantinePath = ""
	object, err := marketplace.NewPackageGCObject(claim, marketplace.PackageGCLayoutSigner)
	if err != nil {
		return fmt.Errorf("legacy scalar package GC quarantine identity is invalid: %w", err)
	}
	exists, err := migrationPackagePathExists(sourcePath)
	if err != nil {
		return err
	}
	if exists {
		targetPath := filepath.Join(targetRoot, filepath.FromSlash(object.QuarantinePath))
		if err := copyExactPackageGCObject(sourcePath, targetPath, claim, journal); err != nil {
			return err
		}
	}
	encoded, err := json.Marshal([]marketplace.PackageGCObject{object})
	if err != nil {
		return err
	}
	row.QuarantineID = claim.QuarantineID
	row.QuarantinePath = ""
	row.ObjectsPrepared = true
	row.CacheObjectsJSON = string(encoded)
	return nil
}

func scalarPackageGCQuarantineID(digest, relative string) string {
	base := filepath.Base(filepath.Clean(filepath.FromSlash(relative)))
	base = strings.TrimPrefix(base, strings.ToLower(strings.TrimSpace(digest))+"-")
	base = strings.TrimSuffix(base, "-"+marketplace.PackageGCLayoutSigner)
	base = strings.TrimSuffix(base, "-"+marketplace.PackageGCLayoutLegacy)
	return base
}

func preparedPackageGCClaim(row PluginCacheGCIntentRow) (marketplace.PackageGCClaim, []marketplace.PackageGCObject, error) {
	claim := marketplace.PackageGCClaim{
		SourceID:          strings.TrimSpace(row.SourceID),
		Digest:            strings.ToLower(strings.TrimSpace(row.Digest)),
		SignerFingerprint: strings.ToLower(strings.TrimSpace(row.SignerFingerprint)),
		Token:             strings.TrimSpace(row.ClaimToken),
		QuarantineID:      strings.TrimSpace(row.QuarantineID),
		Trust: marketplace.SignatureTrust{
			SourceID:    strings.TrimSpace(row.SourceID),
			SourceKind:  strings.TrimSpace(row.SignerSourceKind),
			KeyID:       strings.TrimSpace(row.SignerKeyID),
			PublicKey:   strings.TrimSpace(row.SignerPublicKey),
			Fingerprint: strings.ToLower(strings.TrimSpace(row.SignerFingerprint)),
		},
		ObjectsPrepared: true,
	}
	if err := marketplace.ValidateSignatureTrust(claim.Trust); err != nil {
		return marketplace.PackageGCClaim{}, nil, fmt.Errorf("prepared package GC trust is invalid: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader([]byte(row.CacheObjectsJSON)))
	decoder.DisallowUnknownFields()
	var objects []marketplace.PackageGCObject
	if err := decoder.Decode(&objects); err != nil {
		return marketplace.PackageGCClaim{}, nil, fmt.Errorf("decode prepared package GC objects: %w", err)
	}
	if objects == nil {
		return marketplace.PackageGCClaim{}, nil, errors.New("prepared package GC objects must be a JSON array")
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return marketplace.PackageGCClaim{}, nil, errors.New("prepared package GC objects contain trailing data")
	}
	seenLayouts := make(map[string]struct{}, len(objects))
	for _, object := range objects {
		if _, exists := seenLayouts[object.Layout]; exists {
			return marketplace.PackageGCClaim{}, nil, fmt.Errorf("prepared package GC layout %q is duplicated", object.Layout)
		}
		if err := marketplace.ValidatePackageGCObject(claim, object); err != nil {
			return marketplace.PackageGCClaim{}, nil, fmt.Errorf("validate prepared package GC object: %w", err)
		}
		seenLayouts[object.Layout] = struct{}{}
	}
	claim.Objects = objects
	return claim, objects, nil
}

func copyPreparedPackageGCObject(sourceRoot, targetRoot string, claim marketplace.PackageGCClaim, object marketplace.PackageGCObject, journal *pluginMigrationFilesystemJournal) error {
	_, sourceLive, err := relativePluginCachePath(sourceRoot, object.Path)
	if err != nil {
		return err
	}
	_, sourceQuarantine, err := relativePluginCachePath(sourceRoot, object.QuarantinePath)
	if err != nil {
		return err
	}
	liveExists, err := migrationPackagePathExists(sourceLive)
	if err != nil {
		return err
	}
	quarantineExists, err := migrationPackagePathExists(sourceQuarantine)
	if err != nil {
		return err
	}
	if liveExists && quarantineExists {
		return fmt.Errorf("prepared package GC %s object exists both live and quarantined", object.Layout)
	}
	if !liveExists && !quarantineExists {
		return nil // Physical deletion completed before durable metadata completion.
	}
	sourcePath, relative := sourceLive, object.Path
	if quarantineExists {
		sourcePath, relative = sourceQuarantine, object.QuarantinePath
	}
	targetPath := filepath.Join(targetRoot, filepath.FromSlash(relative))
	return copyExactPackageGCObject(sourcePath, targetPath, claim, journal)
}

func migrationPackagePathExists(path string) (bool, error) {
	if strings.TrimSpace(path) == "" {
		return false, nil
	}
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return false, errors.New("prepared package GC object is not a regular directory")
	}
	return true, nil
}

func copyExactPackageGCObject(sourcePath, targetPath string, claim marketplace.PackageGCClaim, journal *pluginMigrationFilesystemJournal) error {
	if err := validateExactPackageGCObject(sourcePath, claim); err != nil {
		return err
	}
	created, err := copyGCQuarantineDirectory(sourcePath, targetPath, claim.Digest)
	if created {
		journal.recordCreated(targetPath)
	}
	if err != nil {
		return err
	}
	if err := validateExactPackageGCObject(targetPath, claim); err != nil {
		return fmt.Errorf("migrated package GC object trust verification failed: %w", err)
	}
	return nil
}

func validateExactPackageGCObject(path string, claim marketplace.PackageGCClaim) error {
	validator, err := marketplace.ValidatorForSignatureTrust(claim.Trust)
	if err != nil {
		return err
	}
	expectation := plugins.PackageExpectation{SHA256: claim.Digest, SignatureKeyID: claim.Trust.KeyID}
	if _, err := validator.ValidatePackageIntegrity(path, expectation); err != nil {
		return fmt.Errorf("prepared package GC object trust verification failed: %w", err)
	}
	return nil
}

func locatePreparedPackageGCObject(sourceRoot string, objects []marketplace.PackageGCObject, verify func(string) error) (string, error) {
	selected := ""
	for _, object := range objects {
		_, livePath, err := relativePluginCachePath(sourceRoot, object.Path)
		if err != nil {
			return "", err
		}
		_, quarantinePath, err := relativePluginCachePath(sourceRoot, object.QuarantinePath)
		if err != nil {
			return "", err
		}
		liveExists, err := migrationPackagePathExists(livePath)
		if err != nil {
			return "", err
		}
		quarantineExists, err := migrationPackagePathExists(quarantinePath)
		if err != nil {
			return "", err
		}
		if liveExists && quarantineExists {
			return "", fmt.Errorf("prepared package GC %s object exists both live and quarantined", object.Layout)
		}
		candidate := ""
		if liveExists {
			candidate = livePath
		} else if quarantineExists {
			candidate = quarantinePath
		}
		if candidate != "" {
			if err := verify(candidate); err != nil {
				return "", err
			}
			if selected == "" {
				selected = candidate
			}
		}
	}
	return selected, nil
}

func copyPluginDigestFenceRows(ctx context.Context, source, target *GormStore) error {
	var rows []PluginDigestFenceRow
	if err := source.db.WithContext(ctx).Find(&rows).Error; err != nil {
		return err
	}
	for index := range rows {
		rows[index].ClaimToken = ""
		rows[index].ClaimExpiresAt = time.Time{}
		rows[index].UpdatedAt = time.Now().UTC()
	}
	if len(rows) == 0 {
		return nil
	}
	conflict, err := migrationUpsertClause(ctx, target, &PluginDigestFenceRow{})
	if err != nil {
		return err
	}
	return target.db.WithContext(ctx).Clauses(conflict).Create(&rows).Error
}

func pluginVariantReferencedForMigration(ctx context.Context, source *GormStore, sourceID, digest, signerFingerprint string) (bool, error) {
	sourceID = strings.TrimSpace(sourceID)
	signerFingerprint = strings.ToLower(strings.TrimSpace(signerFingerprint))
	digest = strings.ToLower(strings.TrimSpace(digest))
	var identities []string
	if err := source.db.WithContext(ctx).Model(&PluginPackageRow{}).
		Where("source_id = ? AND digest = ? AND signature_fingerprint = ?", sourceID, digest, signerFingerprint).
		Pluck("identity", &identities).Error; err != nil {
		return false, err
	}
	return pluginVariantReferenced(ctx, source.db, sourceID, digest, signerFingerprint, identities)
}

func relativePluginCachePath(root, candidate string) (string, string, error) {
	if !filepath.IsAbs(candidate) {
		candidate = filepath.Join(root, filepath.FromSlash(candidate))
	}
	root, _ = filepath.Abs(root)
	candidate, _ = filepath.Abs(candidate)
	relative, err := filepath.Rel(root, candidate)
	if err != nil || relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", "", errors.New("plugin quarantine path is outside cache root")
	}
	return relative, candidate, nil
}

func copyMarketplaceDirectoryCleanupRows(ctx context.Context, source, target *GormStore) error {
	var rows []MarketplaceDirectoryCleanupRow
	if err := source.db.WithContext(ctx).Find(&rows).Error; err != nil {
		return err
	}
	sourceRoot := filepath.Join(source.dataRoot, "marketplace")
	targetRoot := filepath.Join(target.dataRoot, "marketplace")
	for index := range rows {
		row := &rows[index]
		relative, sourcePath, err := relativeMarketplaceSnapshotPath(sourceRoot, row.Path)
		if err != nil {
			return err
		}
		targetPath := filepath.Join(targetRoot, relative)
		row.Path = filepath.ToSlash(relative)
		row.PathDigest = pluginStorageDigest(row.Path)
		row.ClaimToken = ""
		row.ClaimExpiresAt = time.Time{}
		if _, err := os.Stat(sourcePath); err == nil {
			if _, targetErr := os.Stat(targetPath); errors.Is(targetErr, os.ErrNotExist) {
				if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
					return err
				}
				staging, err := os.MkdirTemp(filepath.Dir(targetPath), ".cleanup-migrate-")
				if err != nil {
					return err
				}
				if err := copyPluginPackageDirectory(sourcePath, staging); err != nil {
					_ = os.RemoveAll(staging)
					return err
				}
				if err := os.Rename(staging, targetPath); err != nil {
					_ = os.RemoveAll(staging)
					return err
				}
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if len(rows) == 0 {
		return nil
	}
	conflict, err := migrationUpsertClause(ctx, target, &MarketplaceDirectoryCleanupRow{})
	if err != nil {
		return err
	}
	return target.db.WithContext(ctx).Clauses(conflict).Create(&rows).Error
}

func copyMarketplaceSourceDeletionRows(ctx context.Context, source, target *GormStore) error {
	var rows []MarketplaceSourceDeletionRow
	if err := source.db.WithContext(ctx).Find(&rows).Error; err != nil {
		return err
	}
	sourceRoot := filepath.Join(source.dataRoot, "marketplace", "snapshots")
	targetRoot := filepath.Join(target.dataRoot, "marketplace", "snapshots")
	for index := range rows {
		var paths []string
		if err := json.Unmarshal([]byte(rows[index].SnapshotPathsJSON), &paths); err != nil {
			return fmt.Errorf("marketplace source deletion %s paths: %w", rows[index].SourceID, err)
		}
		for pathIndex, candidate := range paths {
			relative, sourcePath, err := relativeMarketplaceSnapshotPath(sourceRoot, candidate)
			if err != nil {
				return fmt.Errorf("marketplace source deletion %s: %w", rows[index].SourceID, err)
			}
			targetPath := filepath.Join(targetRoot, relative)
			if info, statErr := os.Stat(sourcePath); statErr == nil && info.IsDir() {
				if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
					return err
				}
				if _, targetErr := os.Stat(targetPath); errors.Is(targetErr, os.ErrNotExist) {
					staging, err := os.MkdirTemp(filepath.Dir(targetPath), ".deletion-migrate-")
					if err != nil {
						return err
					}
					if err := copyPluginPackageDirectory(sourcePath, staging); err != nil {
						_ = os.RemoveAll(staging)
						return err
					}
					if err := os.Rename(staging, targetPath); err != nil {
						_ = os.RemoveAll(staging)
						return err
					}
				}
			}
			paths[pathIndex] = filepath.ToSlash(relative)
		}
		encoded, err := json.Marshal(paths)
		if err != nil {
			return err
		}
		rows[index].SnapshotPathsJSON = string(encoded)
	}
	if len(rows) == 0 {
		return nil
	}
	conflict, err := migrationUpsertClause(ctx, target, &MarketplaceSourceDeletionRow{})
	if err != nil {
		return err
	}
	return target.db.WithContext(ctx).Clauses(conflict).Create(&rows).Error
}

func relativeMarketplaceSnapshotPath(root, candidate string) (string, string, error) {
	root = filepath.Clean(root)
	resolved := filepath.Clean(filepath.FromSlash(candidate))
	if !filepath.IsAbs(resolved) {
		resolved = filepath.Join(root, resolved)
	}
	relative, err := filepath.Rel(root, resolved)
	if err != nil || relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", "", errors.New("snapshot deletion path is outside the managed root")
	}
	return relative, resolved, nil
}

func copyMarketSnapshotRows(ctx context.Context, source, target *GormStore) error {
	var rows []MarketSnapshotRow
	if err := source.db.WithContext(ctx).Find(&rows).Error; err != nil {
		return err
	}
	sourceRoot := filepath.Join(source.dataRoot, "marketplace", "snapshots")
	targetRoot := filepath.Join(target.dataRoot, "marketplace", "snapshots")
	for index := range rows {
		relative, err := filepath.Rel(sourceRoot, filepath.Clean(rows[index].Path))
		if err != nil || relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return fmt.Errorf("market snapshot %s path is outside the source snapshot root", rows[index].ID)
		}
		targetPath := filepath.Join(targetRoot, relative)
		if _, err := os.Stat(targetPath); errors.Is(err, os.ErrNotExist) {
			if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
				return err
			}
			staging, err := os.MkdirTemp(filepath.Dir(targetPath), ".snapshot-migrate-")
			if err != nil {
				return err
			}
			if err := copyPluginPackageDirectory(rows[index].Path, staging); err != nil {
				_ = os.RemoveAll(staging)
				return err
			}
			if err := os.Rename(staging, targetPath); err != nil {
				_ = os.RemoveAll(staging)
				return err
			}
		}
		rows[index].Path = targetPath
	}
	if len(rows) == 0 {
		return nil
	}
	conflict, err := migrationUpsertClause(ctx, target, &MarketSnapshotRow{})
	if err != nil {
		return err
	}
	return target.db.WithContext(ctx).Clauses(conflict).Create(&rows).Error
}

func copyGCQuarantineDirectory(sourcePath, targetPath, digest string) (bool, error) {
	computed, err := plugins.ComputePackageDigest(sourcePath)
	if err != nil || !strings.EqualFold(computed, digest) {
		return false, fmt.Errorf("plugin package %s quarantine digest verification failed", digest)
	}
	if computed, err := plugins.ComputePackageDigest(targetPath); err == nil && strings.EqualFold(computed, digest) {
		return false, marketplace.SealVerifiedPackage(targetPath)
	}
	if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
		return false, err
	}
	staging, err := os.MkdirTemp(filepath.Dir(targetPath), ".migrate-gc-")
	if err != nil {
		return false, err
	}
	if err := copyPluginPackageDirectory(sourcePath, staging); err != nil {
		_ = os.RemoveAll(staging)
		return false, err
	}
	if computed, err := plugins.ComputePackageDigest(staging); err != nil || !strings.EqualFold(computed, digest) {
		_ = os.RemoveAll(staging)
		return false, fmt.Errorf("plugin package %s copied quarantine digest verification failed", digest)
	}
	if err := marketplace.SealVerifiedPackage(staging); err != nil {
		_ = os.RemoveAll(staging)
		return false, err
	}
	if err := os.Rename(staging, targetPath); err != nil {
		if computed, verifyErr := plugins.ComputePackageDigest(targetPath); verifyErr != nil || !strings.EqualFold(computed, digest) {
			_ = marketplace.DiscardSealedVerifiedPackage(staging)
			return false, err
		}
		_ = marketplace.DiscardSealedVerifiedPackage(staging)
		return false, marketplace.SealVerifiedPackage(targetPath)
	}
	return true, marketplace.SealVerifiedPackage(targetPath)
}

func copyPluginPackageRows(ctx context.Context, source, target *GormStore, journal *pluginMigrationFilesystemJournal) error {
	if !source.db.Migrator().HasTable(&PluginPackageRow{}) || !target.db.Migrator().HasTable(&PluginPackageRow{}) {
		return nil
	}
	var rows []PluginPackageRow
	if err := source.db.WithContext(ctx).Find(&rows).Error; err != nil {
		return err
	}
	sourceRoot := filepath.Join(source.dataRoot, "plugins", "packages")
	targetRoot := filepath.Join(target.dataRoot, "plugins", "packages")
	if err := os.MkdirAll(targetRoot, 0o755); err != nil {
		return err
	}
	type packageVariant struct {
		sourceID          string
		digest            string
		signerFingerprint string
	}
	type variantSource struct {
		path  string
		trust marketplace.SignatureTrust
	}
	variantKey := func(sourceID, digest, signerFingerprint string) packageVariant {
		return packageVariant{
			sourceID:          strings.TrimSpace(sourceID),
			digest:            strings.ToLower(strings.TrimSpace(digest)),
			signerFingerprint: strings.ToLower(strings.TrimSpace(signerFingerprint)),
		}
	}
	variants := map[packageVariant]variantSource{}
	archived := map[packageVariant]plugins.PackageExpectation{}
	registerArchived := func(key packageVariant, expectation plugins.PackageExpectation) error {
		if expectation.ID == "" {
			return nil
		}
		if previous, ok := archived[key]; ok && (previous.ID != expectation.ID || previous.Version != expectation.Version || previous.SignatureKeyID != expectation.SignatureKeyID) {
			return fmt.Errorf("official package %s has conflicting historical identities", key.digest)
		}
		archived[key] = expectation
		return nil
	}
	registerVariant := func(key packageVariant, path string, trust marketplace.SignatureTrust) error {
		if !marketplace.IsDigest(key.digest) {
			return errors.New("plugin package migration contains an invalid digest")
		}
		if trust.SourceID != key.sourceID || !strings.EqualFold(trust.Fingerprint, key.signerFingerprint) {
			return fmt.Errorf("plugin package %s migration trust does not match its variant identity", key.digest)
		}
		if existing, ok := variants[key]; ok {
			if existing.trust != trust {
				return fmt.Errorf("plugin package %s variant has conflicting signature trust", key.digest)
			}
			if existing.path != "" {
				return nil
			}
		}
		variants[key] = variantSource{path: path, trust: trust}
		return nil
	}
	locateVariant := func(key packageVariant) (string, error) {
		if key.signerFingerprint != "" {
			signerPath, err := marketplace.SignerCachePath(sourceRoot, key.digest, key.signerFingerprint)
			if err != nil {
				return "", err
			}
			if _, err := os.Stat(signerPath); err == nil {
				return signerPath, nil
			} else if !errors.Is(err, os.ErrNotExist) {
				return "", err
			}
		}
		return filepath.Join(sourceRoot, key.digest), nil
	}
	for index := range rows {
		digest := strings.ToLower(strings.TrimSpace(rows[index].Digest))
		if err := marketplace.ValidateCachePathLocation(sourceRoot, rows[index].CachePath, digest, rows[index].SignatureFingerprint); err != nil {
			return fmt.Errorf("plugin package %s is not managed-root digest addressed: %w", rows[index].PluginID, err)
		}
		relative, err := filepath.Rel(filepath.Clean(source.dataRoot), filepath.Clean(rows[index].CachePath))
		if err != nil || relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return fmt.Errorf("plugin package %s cache path is outside the source data root", rows[index].PluginID)
		}
		key := variantKey(rows[index].SourceID, digest, rows[index].SignatureFingerprint)
		trust := marketplace.SignatureTrust{SourceID: rows[index].SourceID, SourceKind: rows[index].SourceKind, KeyID: rows[index].SignatureKeyID, PublicKey: rows[index].SignaturePublicKey, Fingerprint: rows[index].SignatureFingerprint}
		if err := registerVariant(key, rows[index].CachePath, trust); err != nil {
			return err
		}
		if trust.SourceID == marketplace.OfficialSourceID || trust.SourceKind == marketplace.SourceKindOfficial {
			expectation, err := migrationInstalledOfficialPackage(source.db.WithContext(ctx), rows[index], trust)
			if err != nil {
				return err
			}
			if err := registerArchived(key, expectation); err != nil {
				return err
			}
		}
	}
	var acquisitions []PluginPackageAcquisitionRow
	if err := source.db.WithContext(ctx).Find(&acquisitions).Error; err != nil {
		return err
	}
	lazyOfficial := make(map[packageVariant]bool)
	outsideFrozen := make(map[packageVariant]bool)
	for _, acquisition := range acquisitions {
		digest := strings.ToLower(strings.TrimSpace(acquisition.Digest))
		if !marketplace.IsDigest(digest) {
			return errors.New("marketplace acquisition contains an invalid digest")
		}
		trust := marketplace.SignatureTrust{SourceID: acquisition.SourceID, SourceKind: acquisition.SourceKind, KeyID: acquisition.SignatureKeyID, PublicKey: acquisition.SignaturePublicKey, Fingerprint: acquisition.SignatureFingerprint}
		key := variantKey(acquisition.SourceID, digest, acquisition.SignatureFingerprint)
		if _, exists := variants[key]; !exists {
			path, err := locateVariant(key)
			if err != nil {
				return err
			}
			if err := registerVariant(key, path, trust); err != nil {
				return err
			}
			// Official catalogs are metadata-only until on-demand acquisition.
			lazyOfficial[key] = acquisition.SourceKind == marketplace.SourceKindOfficial && acquisition.Status == "catalog"
		} else if err := registerVariant(key, "", trust); err != nil {
			return err
		}
		if trust.SourceID == marketplace.OfficialSourceID && acquisition.Status == "catalog" {
			expectation, excludedLegacy, err := migrationAcquiredOfficialPackage(source.db.WithContext(ctx), acquisition, trust)
			if err != nil {
				return err
			}
			if excludedLegacy {
				outsideFrozen[key] = true
			}
			if err := registerArchived(key, expectation); err != nil {
				return err
			}
		}
	}
	var stagingRows []PluginPackageStagingRow
	if err := source.db.WithContext(ctx).Find(&stagingRows).Error; err != nil {
		return err
	}
	var intents []PluginCacheGCIntentRow
	if err := source.db.WithContext(ctx).Find(&intents).Error; err != nil {
		return err
	}
	for _, stagingRow := range stagingRows {
		digest := strings.ToLower(strings.TrimSpace(stagingRow.Digest))
		if !marketplace.IsDigest(digest) {
			return errors.New("marketplace staging contains an invalid digest")
		}
		stagingSource, ok, sourceErr := source.GetMarketplaceSource(ctx, stagingRow.SourceID)
		if sourceErr != nil {
			return sourceErr
		}
		if !ok {
			return errors.New("marketplace staging source is unavailable during migration")
		}
		trust, trustErr := stagingSource.SignatureTrust()
		if trustErr != nil {
			return trustErr
		}
		key := variantKey(stagingRow.SourceID, digest, stagingRow.SignerFingerprint)
		delete(lazyOfficial, key)
		if _, exists := variants[key]; !exists {
			path, err := locateVariant(key)
			if err != nil {
				return err
			}
			if err := registerVariant(key, path, trust); err != nil {
				return err
			}
		} else if err := registerVariant(key, "", trust); err != nil {
			return err
		}
	}
	discardedLegacy := make(map[packageVariant]bool)
	for key := range outsideFrozen {
		if !lazyOfficial[key] {
			continue
		}
		// The old catalog can preserve the lookup history without obliging
		// migration to copy a download that the frozen policy cannot use.
		// Check both databases because migration merges into the destination.
		inUse, err := migrationLegacyCacheHasExecutionReference(ctx, source, key.digest, key.signerFingerprint)
		if err != nil {
			return err
		}
		if inUse {
			continue
		}
		inUse, err = migrationLegacyCacheHasExecutionReference(ctx, target, key.digest, key.signerFingerprint)
		if err != nil {
			return err
		}
		if !inUse {
			discardedLegacy[key] = true
			delete(variants, key)
		}
	}
	type physicalCacheIdentity struct {
		digest, signerFingerprint string
	}
	physicalKey := func(digest, signerFingerprint string) physicalCacheIdentity {
		return physicalCacheIdentity{digest: strings.ToLower(strings.TrimSpace(digest)), signerFingerprint: strings.ToLower(strings.TrimSpace(signerFingerprint))}
	}
	recoveryPaths := make(map[physicalCacheIdentity]string)
	physicalHasIntent := make(map[physicalCacheIdentity]bool)
	for key, variant := range variants {
		exists, err := migrationPackagePathExists(variant.path)
		if err != nil {
			return err
		}
		if exists {
			recoveryPaths[physicalKey(key.digest, key.signerFingerprint)] = variant.path
		}
	}
	for _, intent := range intents {
		identity := physicalKey(intent.Digest, intent.SignerFingerprint)
		physicalHasIntent[identity] = true
		key := variantKey(intent.SourceID, intent.Digest, intent.SignerFingerprint)
		if discardedLegacy[key] {
			continue
		}
		if intent.SourceID == marketplace.OfficialSourceID {
			referenced, err := pluginVariantReferencedForMigration(ctx, source, intent.SourceID, intent.Digest, intent.SignerFingerprint)
			if err != nil {
				return err
			}
			if !referenced {
				continue
			}
		}
		path := ""
		if intent.ObjectsPrepared {
			claim, objects, err := preparedPackageGCClaim(intent)
			if err != nil {
				return err
			}
			verify := func(path string) error { return validateExactPackageGCObject(path, claim) }
			if expectation, ok := archived[key]; ok {
				if claim.Trust != variants[key].trust {
					return errors.New("official package GC trust differs from its historical package evidence")
				}
				base := plugins.NewValidator(plugins.ValidatorOptions{})
				verify = func(path string) error {
					_, err := base.VerifyHistoricalOfficialPackageIntegrity(path, expectation, claim.Trust.PublicKey)
					return err
				}
			}
			path, err = locatePreparedPackageGCObject(sourceRoot, objects, verify)
			if err != nil {
				return err
			}
		} else if intent.QuarantinePath != "" {
			_, quarantinePath, err := relativePluginCachePath(sourceRoot, intent.QuarantinePath)
			if err != nil {
				return err
			}
			exists, err := migrationPackagePathExists(quarantinePath)
			if err != nil {
				return err
			}
			if exists {
				path = quarantinePath
			}
		}
		if path != "" && recoveryPaths[identity] == "" {
			recoveryPaths[identity] = path
		}
	}
	for _, intent := range intents {
		digest := strings.ToLower(strings.TrimSpace(intent.Digest))
		key := variantKey(intent.SourceID, digest, intent.SignerFingerprint)
		if discardedLegacy[key] {
			continue
		}
		referenced, err := pluginVariantReferencedForMigration(ctx, source, intent.SourceID, digest, intent.SignerFingerprint)
		if err != nil {
			return err
		}
		if !referenced {
			delete(variants, key)
			continue
		}
		variant, exists := variants[key]
		if !exists {
			return fmt.Errorf("referenced plugin package %s GC intent has no signature trust", digest)
		}
		path := recoveryPaths[physicalKey(digest, intent.SignerFingerprint)]
		if path == "" {
			if lazyOfficial[key] {
				delete(variants, key)
				continue
			}
			return fmt.Errorf("referenced plugin package %s has no recoverable physical cache identity", digest)
		}
		variant.path = path
		variants[key] = variant
	}
	for key, variant := range variants {
		identity := physicalKey(key.digest, key.signerFingerprint)
		if !physicalHasIntent[identity] {
			continue
		}
		exists, err := migrationPackagePathExists(variant.path)
		if err != nil {
			return err
		}
		if exists {
			continue
		}
		referenced, err := pluginVariantReferencedForMigration(ctx, source, key.sourceID, key.digest, key.signerFingerprint)
		if err != nil {
			return err
		}
		if !referenced {
			delete(variants, key)
			continue
		}
		path := recoveryPaths[identity]
		if path == "" {
			if lazyOfficial[key] {
				delete(variants, key)
				continue
			}
			return fmt.Errorf("referenced plugin package %s has no recoverable physical cache identity", key.digest)
		}
		variant.path = path
		variants[key] = variant
	}
	type migratedVariant struct {
		storedPath string
		validated  plugins.ValidatedPackage
	}
	migratedVariants := make(map[packageVariant]migratedVariant, len(variants))
	variantKeys := make([]packageVariant, 0, len(variants))
	for key := range variants {
		variantKeys = append(variantKeys, key)
	}
	sort.Slice(variantKeys, func(i, j int) bool {
		if variantKeys[i].digest != variantKeys[j].digest {
			return variantKeys[i].digest < variantKeys[j].digest
		}
		if variantKeys[i].signerFingerprint != variantKeys[j].signerFingerprint {
			return variantKeys[i].signerFingerprint < variantKeys[j].signerFingerprint
		}
		return variantKeys[i].sourceID < variantKeys[j].sourceID
	})
	for _, key := range variantKeys {
		variant := variants[key]
		if lazyOfficial[key] {
			exists, err := migrationPackagePathExists(variant.path)
			if err != nil {
				return err
			}
			if !exists {
				continue
			}
		}
		expectation, historical := archived[key]
		if key.sourceID == marketplace.OfficialSourceID && !historical {
			referenced, err := pluginVariantReferencedForMigration(ctx, source, key.sourceID, key.digest, key.signerFingerprint)
			if err != nil {
				return err
			}
			if !referenced {
				continue
			}
		}
		storedPath, validated, err := importVerifiedPackageDirectory(variant.path, targetRoot, key.digest, variant.trust, expectation, journal)
		if err != nil {
			return err
		}
		migratedVariants[key] = migratedVariant{storedPath: storedPath, validated: validated}
	}
	var migratedArtifacts []PluginArtifactRow
	migratedRows := make([]PluginPackageRow, 0, len(rows))
	retiredIdentities := make([]string, 0)
	for index := range rows {
		key := variantKey(rows[index].SourceID, rows[index].Digest, rows[index].SignatureFingerprint)
		migrated, exists := migratedVariants[key]
		if !exists {
			identity := strings.TrimSpace(rows[index].Identity)
			if identity == "" {
				identity = PluginPackageIdentity(rows[index].Digest, rows[index].SourceID, rows[index].SignatureFingerprint)
			}
			retiredIdentities = append(retiredIdentities, identity)
			continue
		}
		manifestJSON, err := json.Marshal(migrated.validated.Manifest)
		if err != nil {
			return err
		}
		schemaJSON, err := json.Marshal(migrated.validated.ConfigSchema)
		if err != nil {
			return err
		}
		rows[index].Identity = PluginPackageIdentity(rows[index].Digest, rows[index].SourceID, rows[index].SignatureFingerprint)
		rows[index].CachePath, rows[index].ManifestJSON, rows[index].ConfigSchemaJSON = migrated.storedPath, string(manifestJSON), string(schemaJSON)
		projected, artifacts, err := ProjectPluginPackage(rows[index], migrated.validated.Manifest)
		if err != nil {
			return err
		}
		rows[index] = projected
		migratedRows = append(migratedRows, projected)
		migratedArtifacts = append(migratedArtifacts, artifacts...)
	}
	rows = migratedRows
	return target.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if len(retiredIdentities) > 0 {
			if err := tx.Where("package_identity IN ?", retiredIdentities).Delete(&PluginArtifactRow{}).Error; err != nil {
				return err
			}
			if err := tx.Where("identity IN ?", retiredIdentities).Delete(&PluginPackageRow{}).Error; err != nil {
				return err
			}
		}
		if len(rows) > 0 {
			conflict, err := migrationUpsertClause(ctx, target, &PluginPackageRow{})
			if err != nil {
				return err
			}
			if err := tx.Clauses(conflict).Create(&rows).Error; err != nil {
				return err
			}
		}
		if len(migratedArtifacts) == 0 {
			return nil
		}
		conflict, err := migrationUpsertClause(ctx, target, &PluginArtifactRow{})
		if err != nil {
			return err
		}
		return tx.Clauses(conflict).Create(&migratedArtifacts).Error
	})
}

func migrationInstalledOfficialPackage(db *gorm.DB, pkg PluginPackageRow, trust marketplace.SignatureTrust) (plugins.PackageExpectation, error) {
	if err := marketplace.ValidateSignatureTrust(trust); err != nil {
		return plugins.PackageExpectation{}, err
	}
	var installed InstalledPluginRow
	err := db.Where("plugin_id = ?", pkg.PluginID).First(&installed).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return plugins.PackageExpectation{}, nil
	}
	if err != nil {
		return plugins.PackageExpectation{}, err
	}
	found := false
	for _, binding := range []struct {
		identity, digest, source, kind, key, publicKey, fingerprint string
	}{
		{installed.ActivePackageIdentity, installed.ActivePackageDigest, installed.ActiveSourceID, installed.ActiveSourceKind, installed.ActiveSignatureKeyID, installed.ActiveSignaturePublicKey, installed.ActiveSignatureFingerprint},
		{installed.StagedPackageIdentity, installed.StagedPackageDigest, installed.StagedSourceID, installed.StagedSourceKind, installed.StagedSignatureKeyID, installed.StagedSignaturePublicKey, installed.StagedSignatureFingerprint},
		{installed.RollbackPackageIdentity, installed.RollbackPackageDigest, installed.RollbackSourceID, installed.RollbackSourceKind, installed.RollbackSignatureKeyID, installed.RollbackSignaturePublicKey, installed.RollbackSignatureFingerprint},
	} {
		if binding.identity == "" || binding.identity != pkg.Identity {
			continue
		}
		if binding.digest != pkg.Digest || binding.source != trust.SourceID || binding.kind != trust.SourceKind ||
			binding.key != trust.KeyID || binding.publicKey != trust.PublicKey || binding.fingerprint != trust.Fingerprint {
			return plugins.PackageExpectation{}, errors.New("official package differs from its immutable installation signer or digest")
		}
		found = true
	}
	if !found {
		return plugins.PackageExpectation{}, nil
	}
	if pkg.SignatureVerdict != "verified" || pkg.Identity != PluginPackageIdentity(pkg.Digest, trust.SourceID, trust.Fingerprint) {
		return plugins.PackageExpectation{}, errors.New("official package has no verified installation identity")
	}
	if trust.KeyID != plugins.OfficialSignatureKeyID {
		if err := verifyOfficialPackageVersion(db, pkg.PluginID, pkg.Version, pkg.Digest, trust.KeyID); err != nil {
			return plugins.PackageExpectation{}, err
		}
	}
	return plugins.PackageExpectation{ID: pkg.PluginID, Version: pkg.Version, SHA256: pkg.Digest, SignatureKeyID: trust.KeyID}, nil
}

func migrationAcquiredOfficialPackage(db *gorm.DB, acquisition PluginPackageAcquisitionRow, trust marketplace.SignatureTrust) (plugins.PackageExpectation, bool, error) {
	var snapshot MarketSnapshotRow
	if err := db.Where("id = ? AND source_id = ?", acquisition.SnapshotID, acquisition.SourceID).First(&snapshot).Error; err != nil {
		return plugins.PackageExpectation{}, false, fmt.Errorf("official acquisition %s has no retained snapshot: %w", acquisition.Digest, err)
	}
	evidence, err := officialSnapshotEvidence(snapshot)
	if err != nil {
		return plugins.PackageExpectation{}, false, err
	}
	if evidence == nil && trust.KeyID == plugins.OfficialSignatureKeyID {
		excluded, err := migrationLegacyCatalogOutsideFrozen(snapshot, acquisition, trust)
		return plugins.PackageExpectation{}, excluded, err
	}
	if evidence == nil || evidence.PackageSigners[trust.KeyID] != trust || acquisition.SourceRevision != snapshot.SourceRevision ||
		acquisition.RefKind != snapshot.RefKind || acquisition.RefName != snapshot.RefName || acquisition.ResolvedOID != snapshot.Commit {
		return plugins.PackageExpectation{}, false, fmt.Errorf("official acquisition %s differs from its retained snapshot evidence", acquisition.Digest)
	}
	var entries []plugins.MarketEntry
	if err := json.Unmarshal([]byte(snapshot.EntriesJSON), &entries); err != nil {
		return plugins.PackageExpectation{}, false, err
	}
	for _, entry := range entries {
		if entry.PackageSHA256 != acquisition.Digest {
			continue
		}
		if !entry.Official || entry.SignatureKeyID != trust.KeyID {
			return plugins.PackageExpectation{}, false, fmt.Errorf("official acquisition %s differs from its retained snapshot entry", acquisition.Digest)
		}
		publication, err := loadOfficialPackageVersion(db, entry.ID, entry.Version, entry.PackageSHA256, entry.SignatureKeyID)
		if err != nil {
			return plugins.PackageExpectation{}, false, err
		}
		if publication.BlobDigest != entry.BlobSHA256 {
			return plugins.PackageExpectation{}, false, errors.New("official acquisition blob differs from its immutable publication")
		}
		return plugins.PackageExpectation{ID: entry.ID, Version: entry.Version, SHA256: entry.PackageSHA256, SignatureKeyID: entry.SignatureKeyID}, false, nil
	}
	return plugins.PackageExpectation{}, false, fmt.Errorf("official acquisition %s is absent from its retained snapshot", acquisition.Digest)
}

func migrationLegacyCatalogOutsideFrozen(snapshot MarketSnapshotRow, acquisition PluginPackageAcquisitionRow, trust marketplace.SignatureTrust) (bool, error) {
	if err := marketplace.ValidateSignatureTrust(trust); err != nil {
		return false, err
	}
	var entries []plugins.MarketEntry
	if err := json.Unmarshal([]byte(snapshot.EntriesJSON), &entries); err != nil {
		return false, err
	}
	for _, entry := range entries {
		if entry.PackageSHA256 != acquisition.Digest || entry.SignatureKeyID != trust.KeyID || !entry.Official {
			continue
		}
		validator, err := plugins.NewValidator(plugins.ValidatorOptions{}).WithOfficialMarketTrust("", "")
		if err != nil {
			return false, err
		}
		err = validator.AuthorizeOfficialPackage(entry.ID, entry.Version, entry.PackageSHA256, trust.KeyID)
		return errors.Is(err, plugins.ErrOfficialPackageNotAuthorized), nil
	}
	return false, nil
}

func migrationLegacyCacheHasExecutionReference(ctx context.Context, store *GormStore, digest, signerFingerprint string) (bool, error) {
	db := store.db.WithContext(ctx)
	for _, reference := range []struct {
		model any
		where string
		args  []any
	}{
		{&InstalledPluginRow{}, "active_package_digest = ? OR staged_package_digest = ? OR rollback_package_digest = ? OR pending_target_digest = ?", []any{digest, digest, digest, digest}},
		{&PluginOperationRow{}, "target_package_digest = ? AND completed_at IS NULL AND status NOT IN ?", []any{digest, []string{"succeeded", "failed"}}},
		{&PluginPackageStagingRow{}, "digest = ?", []any{digest}},
		{&PluginGrantRow{}, "package_digest = ?", []any{digest}},
		{&PluginRuntimeInstanceRow{}, "active_package_digest = ? OR candidate_package_digest = ?", []any{digest, digest}},
		{&PluginAgentRuntimeStatusRow{}, "package_digest = ?", []any{digest}},
	} {
		if !db.Migrator().HasTable(reference.model) {
			continue
		}
		var found struct{ Present int }
		query := db.Model(reference.model).Select("1 AS present").Where(reference.where, reference.args...).Limit(1).Find(&found)
		if query.Error != nil || query.RowsAffected != 0 {
			return query.RowsAffected != 0, query.Error
		}
	}
	if !db.Migrator().HasTable(&AgentRevisionRow{}) {
		return false, nil
	}
	var artifactIDs []string
	if err := db.Model(&AgentRevisionRow{}).Where("snapshot_artifact_id <> ?", "").Distinct().Pluck("snapshot_artifact_id", &artifactIDs).Error; err != nil {
		return false, err
	}
	identity := PluginPackageIdentity(digest, marketplace.OfficialSourceID, signerFingerprint)
	matches := func(packageDigest, packageIdentity string) bool {
		return strings.EqualFold(packageDigest, digest) || strings.EqualFold(packageIdentity, identity) || strings.EqualFold(packageIdentity, digest)
	}
	for _, id := range artifactIDs {
		var artifact GenerationArtifactRow
		if err := db.Where("id = ?", id).First(&artifact).Error; err != nil {
			return false, fmt.Errorf("check issued revision package references: %w", err)
		}
		artifact, err := store.materializeGenerationArtifact(artifact)
		if err != nil {
			return false, err
		}
		var snapshot Snapshot
		if err := json.Unmarshal(artifact.Payload, &snapshot); err != nil {
			return false, fmt.Errorf("decode issued snapshot %s: %w", id, err)
		}
		for _, policy := range snapshot.PluginPolicies {
			for _, stage := range policy.Stages {
				if matches(stage.PackageDigest, stage.ArtifactSource.PackageIdentity) || strings.EqualFold(stage.ArtifactSource.PackageDigest, digest) {
					return true, nil
				}
			}
		}
		for _, generation := range snapshot.PluginGenerations {
			if matches(generation.PackageDigest, generation.Artifact.PackageIdentity) {
				return true, nil
			}
		}
	}
	return false, nil
}

func importVerifiedPackageDirectory(sourcePath, targetRoot, digest string, trust marketplace.SignatureTrust, archived plugins.PackageExpectation, journal *pluginMigrationFilesystemJournal) (string, plugins.ValidatedPackage, error) {
	targetPath, err := marketplace.SignerCachePath(targetRoot, digest, trust.Fingerprint)
	if err != nil {
		return "", plugins.ValidatedPackage{}, err
	}
	targetExisted := false
	if info, statErr := os.Lstat(targetPath); statErr == nil {
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return "", plugins.ValidatedPackage{}, errors.New("target plugin package is not a real directory")
		}
		targetExisted = true
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return "", plugins.ValidatedPackage{}, statErr
	}
	var storedPath string
	var validated plugins.ValidatedPackage
	if archived.ID != "" {
		if archived.SHA256 != digest {
			return "", plugins.ValidatedPackage{}, errors.New("historical package digest differs from the cache variant")
		}
		storedPath, validated, err = marketplace.ImportHistoricalOfficialPackage(targetRoot, sourcePath, archived, trust)
	} else {
		validator, bindErr := marketplace.ValidatorForSignatureTrust(trust)
		if bindErr != nil {
			return "", plugins.ValidatedPackage{}, fmt.Errorf("plugin package %s source signer verification failed: %w", digest, bindErr)
		}
		expectation := plugins.PackageExpectation{SHA256: digest, SignatureKeyID: trust.KeyID}
		validated, err = validator.ValidatePackageIntegrity(sourcePath, expectation)
		if err == nil {
			storedPath, err = marketplace.ImportVerifiedPackage(targetRoot, validated, validator, trust)
		}
	}
	if err != nil {
		return "", plugins.ValidatedPackage{}, fmt.Errorf("plugin package %s migration digest/signature verification failed: %w", digest, err)
	}
	if !targetExisted {
		journal.recordCreated(storedPath)
	}
	validated.Root = storedPath
	return storedPath, validated, nil
}

func copyPluginPackageDirectory(sourceRoot, targetRoot string) error {
	return filepath.WalkDir(sourceRoot, func(sourcePath string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 || (!info.IsDir() && !info.Mode().IsRegular()) {
			return errors.New("plugin package contains a non-regular file")
		}
		relative, err := filepath.Rel(sourceRoot, sourcePath)
		if err != nil {
			return err
		}
		targetPath := filepath.Join(targetRoot, relative)
		if info.IsDir() {
			return os.MkdirAll(targetPath, 0o755)
		}
		input, err := os.Open(sourcePath)
		if err != nil {
			return err
		}
		output, err := os.OpenFile(targetPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			_ = input.Close()
			return err
		}
		_, copyErr := io.Copy(output, input)
		outputCloseErr := output.Close()
		inputCloseErr := input.Close()
		return errors.Join(copyErr, outputCloseErr, inputCloseErr)
	})
}

func copyRows(ctx context.Context, source, target *GormStore, model any) error {
	if !source.db.Migrator().HasTable(model) {
		return nil
	}
	if !target.db.Migrator().HasTable(model) {
		return nil
	}

	rows := newSliceForModel(model)
	if err := source.db.WithContext(ctx).Model(model).Find(rows).Error; err != nil {
		return err
	}
	if pluginInstances, ok := rows.(*[]PluginInstanceRow); ok {
		for index := range *pluginInstances {
			if err := normalizePluginInstancePolicyChains(&(*pluginInstances)[index]); err != nil {
				return fmt.Errorf("validate migrated plugin instance: %w", err)
			}
		}
	}
	if isEmptyMigrationSlice(rows) {
		return nil
	}
	conflict, err := migrationUpsertClause(ctx, target, model)
	if err != nil {
		return err
	}
	return target.db.WithContext(ctx).
		Clauses(conflict).
		Create(rows).Error
}

func migrationUpsertClause(ctx context.Context, target *GormStore, model any) (clause.OnConflict, error) {
	columns, err := target.db.WithContext(ctx).Migrator().ColumnTypes(model)
	if err != nil {
		return clause.OnConflict{}, err
	}
	primaryKeys := make([]clause.Column, 0)
	for _, column := range columns {
		primary, ok := column.PrimaryKey()
		if ok && primary {
			primaryKeys = append(primaryKeys, clause.Column{Name: column.Name()})
		}
	}
	return clause.OnConflict{Columns: primaryKeys, UpdateAll: true}, nil
}

func newSliceForModel(model any) any {
	switch model.(type) {
	case *AgentRow:
		return &[]AgentRow{}
	case *HTTPRuleRow:
		return &[]HTTPRuleRow{}
	case *L4RuleRow:
		return &[]L4RuleRow{}
	case *RelayListenerRow:
		return &[]RelayListenerRow{}
	case *ManagedCertificateRow:
		return &[]ManagedCertificateRow{}
	case *LocalAgentStateRow:
		return &[]LocalAgentStateRow{}
	case *VersionPolicyRow:
		return &[]VersionPolicyRow{}
	case *MetaRow:
		return &[]MetaRow{}
	case *PKISettingsRow:
		return &[]PKISettingsRow{}
	case *PKIAuthorityRow:
		return &[]PKIAuthorityRow{}
	case *PKIIdentityRow:
		return &[]PKIIdentityRow{}
	case *PKICertificateRow:
		return &[]PKICertificateRow{}
	case *PKIEnrollmentTokenRow:
		return &[]PKIEnrollmentTokenRow{}
	case *PKIEnrollmentReplayRow:
		return &[]PKIEnrollmentReplayRow{}
	case *PKIConfirmationNonceRow:
		return &[]PKIConfirmationNonceRow{}
	case *PKISecuritySnapshotRow:
		return &[]PKISecuritySnapshotRow{}
	case *PKILifecycleJobRow:
		return &[]PKILifecycleJobRow{}
	case *PKIEventRow:
		return &[]PKIEventRow{}
	case *UserRow:
		return &[]UserRow{}
	case *SessionRow:
		return &[]SessionRow{}
	case *RoleRow:
		return &[]RoleRow{}
	case *PermissionRow:
		return &[]PermissionRow{}
	case *RolePermissionRow:
		return &[]RolePermissionRow{}
	case *RoleBindingRow:
		return &[]RoleBindingRow{}
	case *ResourceGroupRow:
		return &[]ResourceGroupRow{}
	case *ResourceGroupGrantRow:
		return &[]ResourceGroupGrantRow{}
	case *ResourceBindingRow:
		return &[]ResourceBindingRow{}
	case *QuotaPolicyRow:
		return &[]QuotaPolicyRow{}
	case *QuotaUsageRow:
		return &[]QuotaUsageRow{}
	case *QuotaPolicyUsageRow:
		return &[]QuotaPolicyUsageRow{}
	case *QuotaAllocationRow:
		return &[]QuotaAllocationRow{}
	case *AuditEventRow:
		return &[]AuditEventRow{}
	case *SecretRow:
		return &[]SecretRow{}
	case *SecretVersionRow:
		return &[]SecretVersionRow{}
	case *PluginScopedSecretOperationRow:
		return &[]PluginScopedSecretOperationRow{}
	case *PluginScopedSecretDeliveryRow:
		return &[]PluginScopedSecretDeliveryRow{}
	case *PluginPolicySettingsRow:
		return &[]PluginPolicySettingsRow{}
	case *PluginPolicyEntryModeRow:
		return &[]PluginPolicyEntryModeRow{}
	case *PluginDatasetConsumptionRow:
		return &[]PluginDatasetConsumptionRow{}
	case *PluginConsumptionOperationRow:
		return &[]PluginConsumptionOperationRow{}
	case *MarketplaceSourceRow:
		return &[]MarketplaceSourceRow{}
	case *MarketSnapshotRow:
		return &[]MarketSnapshotRow{}
	case *MarketEntryRow:
		return &[]MarketEntryRow{}
	case *MarketplaceRefreshOperationRow:
		return &[]MarketplaceRefreshOperationRow{}
	case *PluginPackageAcquisitionRow:
		return &[]PluginPackageAcquisitionRow{}
	case *PluginPackageStagingRow:
		return &[]PluginPackageStagingRow{}
	case *PluginCacheGCIntentRow:
		return &[]PluginCacheGCIntentRow{}
	case *PluginDigestFenceRow:
		return &[]PluginDigestFenceRow{}
	case *MarketplaceSourceDeletionRow:
		return &[]MarketplaceSourceDeletionRow{}
	case *MarketplaceDirectoryCleanupRow:
		return &[]MarketplaceDirectoryCleanupRow{}
	case *PluginPackageRow:
		return &[]PluginPackageRow{}
	case *InstalledPluginRow:
		return &[]InstalledPluginRow{}
	case *PluginInstanceRow:
		return &[]PluginInstanceRow{}
	case *PluginPolicyAgentRevisionRow:
		return &[]PluginPolicyAgentRevisionRow{}
	case *PluginGrantRow:
		return &[]PluginGrantRow{}
	case *PluginOperationRow:
		return &[]PluginOperationRow{}
	case *PluginOperationScopeRow:
		return &[]PluginOperationScopeRow{}
	case *PluginOperationSecretRow:
		return &[]PluginOperationSecretRow{}
	case *PluginAgentRuntimeStatusRow:
		return &[]PluginAgentRuntimeStatusRow{}
	case *PluginRuntimeLogRow:
		return &[]PluginRuntimeLogRow{}
	case *PluginControlPlaneLogOutboxRow:
		return &[]PluginControlPlaneLogOutboxRow{}
	case *PluginRuntimeLogReportRow:
		return &[]PluginRuntimeLogReportRow{}
	default:
		panic(fmt.Sprintf("unsupported migration model %T", model))
	}
}

func isEmptyMigrationSlice(rows any) bool {
	switch typed := rows.(type) {
	case *[]AgentRow:
		return len(*typed) == 0
	case *[]HTTPRuleRow:
		return len(*typed) == 0
	case *[]L4RuleRow:
		return len(*typed) == 0
	case *[]RelayListenerRow:
		return len(*typed) == 0
	case *[]ManagedCertificateRow:
		return len(*typed) == 0
	case *[]LocalAgentStateRow:
		return len(*typed) == 0
	case *[]VersionPolicyRow:
		return len(*typed) == 0
	case *[]MetaRow:
		return len(*typed) == 0
	case *[]PKISettingsRow:
		return len(*typed) == 0
	case *[]PKIAuthorityRow:
		return len(*typed) == 0
	case *[]PKIIdentityRow:
		return len(*typed) == 0
	case *[]PKICertificateRow:
		return len(*typed) == 0
	case *[]PKIEnrollmentTokenRow:
		return len(*typed) == 0
	case *[]PKIEnrollmentReplayRow:
		return len(*typed) == 0
	case *[]PKIConfirmationNonceRow:
		return len(*typed) == 0
	case *[]PKISecuritySnapshotRow:
		return len(*typed) == 0
	case *[]PKILifecycleJobRow:
		return len(*typed) == 0
	case *[]PKIEventRow:
		return len(*typed) == 0
	case *[]UserRow:
		return len(*typed) == 0
	case *[]SessionRow:
		return len(*typed) == 0
	case *[]RoleRow:
		return len(*typed) == 0
	case *[]PermissionRow:
		return len(*typed) == 0
	case *[]RolePermissionRow:
		return len(*typed) == 0
	case *[]RoleBindingRow:
		return len(*typed) == 0
	case *[]ResourceGroupRow:
		return len(*typed) == 0
	case *[]ResourceGroupGrantRow:
		return len(*typed) == 0
	case *[]ResourceBindingRow:
		return len(*typed) == 0
	case *[]QuotaPolicyRow:
		return len(*typed) == 0
	case *[]QuotaUsageRow:
		return len(*typed) == 0
	case *[]QuotaPolicyUsageRow:
		return len(*typed) == 0
	case *[]QuotaAllocationRow:
		return len(*typed) == 0
	case *[]AuditEventRow:
		return len(*typed) == 0
	case *[]SecretRow:
		return len(*typed) == 0
	case *[]SecretVersionRow:
		return len(*typed) == 0
	case *[]PluginScopedSecretOperationRow:
		return len(*typed) == 0
	case *[]PluginScopedSecretDeliveryRow:
		return len(*typed) == 0
	case *[]PluginPolicySettingsRow:
		return len(*typed) == 0
	case *[]PluginPolicyEntryModeRow:
		return len(*typed) == 0
	case *[]PluginDatasetConsumptionRow:
		return len(*typed) == 0
	case *[]PluginConsumptionOperationRow:
		return len(*typed) == 0
	case *[]MarketplaceSourceRow:
		return len(*typed) == 0
	case *[]MarketSnapshotRow:
		return len(*typed) == 0
	case *[]MarketEntryRow:
		return len(*typed) == 0
	case *[]MarketplaceRefreshOperationRow:
		return len(*typed) == 0
	case *[]PluginPackageAcquisitionRow:
		return len(*typed) == 0
	case *[]PluginPackageStagingRow:
		return len(*typed) == 0
	case *[]PluginCacheGCIntentRow:
		return len(*typed) == 0
	case *[]PluginDigestFenceRow:
		return len(*typed) == 0
	case *[]MarketplaceSourceDeletionRow:
		return len(*typed) == 0
	case *[]MarketplaceDirectoryCleanupRow:
		return len(*typed) == 0
	case *[]PluginPackageRow:
		return len(*typed) == 0
	case *[]InstalledPluginRow:
		return len(*typed) == 0
	case *[]PluginInstanceRow:
		return len(*typed) == 0
	case *[]PluginPolicyAgentRevisionRow:
		return len(*typed) == 0
	case *[]PluginGrantRow:
		return len(*typed) == 0
	case *[]PluginOperationRow:
		return len(*typed) == 0
	case *[]PluginOperationScopeRow:
		return len(*typed) == 0
	case *[]PluginOperationSecretRow:
		return len(*typed) == 0
	case *[]PluginAgentRuntimeStatusRow:
		return len(*typed) == 0
	case *[]PluginRuntimeLogRow:
		return len(*typed) == 0
	case *[]PluginControlPlaneLogOutboxRow:
		return len(*typed) == 0
	case *[]PluginRuntimeLogReportRow:
		return len(*typed) == 0
	default:
		panic(fmt.Sprintf("unsupported migration rows %T", rows))
	}
}

// copyPKIMigrationRows copies one validated canonical graph, not a collection
// of independently committed tables. The process-local lease is intentionally
// omitted and running jobs are returned to pending without their old owner so
// the target control-plane instance must acquire a fresh lease before work can
// resume.
func copyPKIMigrationRows(ctx context.Context, source, target *GormStore) error {
	if !source.db.Migrator().HasTable(&PKISettingsRow{}) || !target.db.Migrator().HasTable(&PKISettingsRow{}) {
		return nil
	}
	state, err := source.LoadPKICanonicalState(ctx)
	if err != nil {
		return fmt.Errorf("load source canonical PKI state: %w", err)
	}
	if state.Settings == nil {
		return nil
	}
	if _, err := ValidateCanonicalPKISecuritySnapshot(state); err != nil {
		return fmt.Errorf("validate source canonical PKI security snapshot: %w", err)
	}
	identities := append([]PKIIdentityRow(nil), state.Identities...)
	for index := range identities {
		ownerKey, err := pkiIdentityOwnerKey(
			identities[index].PKIDomainID,
			identities[index].Kind,
			identities[index].AgentID,
			identities[index].ListenerID,
		)
		if err != nil {
			return fmt.Errorf("derive migrated PKI identity owner slot: %w", err)
		}
		identities[index].ActiveOwnerKey = nil
		if identities[index].State != PKIIdentityStateRevoked {
			identities[index].ActiveOwnerKey = &ownerKey
		}
	}
	jobs := append([]PKILifecycleJobRow(nil), state.LifecycleJobs...)
	for index := range jobs {
		jobs[index].LeaseOwner = ""
		jobs[index].LeaseDeadline = nil
		if jobs[index].State == PKILifecycleJobStateRunning {
			jobs[index].State = PKILifecycleJobStatePending
			jobs[index].NextAttemptAt = nil
		}
	}
	return target.writeTransaction(ctx, func(tx *gorm.DB) error {
		var targetSettings int64
		if err := tx.Model(&PKISettingsRow{}).Count(&targetSettings).Error; err != nil {
			return err
		}
		if targetSettings != 0 {
			return errors.New("target canonical PKI state is already initialised")
		}
		// The target write transaction serializes competing migrations. Files
		// become durable before canonical rows can reference them; a database
		// rollback therefore leaves only retry-safe identical files.
		if err := copyPKIVaultForMigration(state, source, target); err != nil {
			return err
		}
		rows := []any{
			state.Settings,
			&state.Authorities,
			&identities,
			&state.Certificates,
			&state.EnrollmentTokens,
			&state.EnrollmentReplays,
			&state.ConfirmationNonces,
			state.SecuritySnapshot,
			&jobs,
			&state.Events,
		}
		for _, row := range rows {
			if row == nil || isEmptyPKIMigrationValue(row) {
				continue
			}
			if err := tx.WithContext(ctx).Create(row).Error; err != nil {
				return err
			}
		}
		return validatePKICanonicalRelationships(ctx, tx, target.LocalAgentID())
	})
}

func isEmptyPKIMigrationValue(value any) bool {
	switch typed := value.(type) {
	case *[]PKIAuthorityRow:
		return len(*typed) == 0
	case *[]PKIIdentityRow:
		return len(*typed) == 0
	case *[]PKICertificateRow:
		return len(*typed) == 0
	case *[]PKIEnrollmentTokenRow:
		return len(*typed) == 0
	case *[]PKIEnrollmentReplayRow:
		return len(*typed) == 0
	case *[]PKIConfirmationNonceRow:
		return len(*typed) == 0
	case *[]PKILifecycleJobRow:
		return len(*typed) == 0
	case *[]PKIEventRow:
		return len(*typed) == 0
	default:
		return false
	}
}

func copyPKIVaultForMigration(state PKICanonicalState, source, target *GormStore) error {
	if filepath.Clean(source.dataRoot) == filepath.Clean(target.dataRoot) {
		return nil
	}
	sourcePKIRoot := filepath.Join(source.dataRoot, "pki")
	targetPKIRoot := filepath.Join(target.dataRoot, "pki")
	targetVault := filepath.Join(targetPKIRoot, "vault")
	for _, directory := range []string{target.dataRoot, targetPKIRoot, targetVault} {
		if err := ensurePKIMigrationDirectory(directory); err != nil {
			return fmt.Errorf("secure target PKI directory %s: %w", directory, err)
		}
	}
	masterKey := filepath.Join(sourcePKIRoot, "master.key")
	if info, err := os.Lstat(masterKey); err == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			return errors.New("source PKI master key is not a regular file")
		}
		if err := copyPKIFileForMigration(masterKey, filepath.Join(targetPKIRoot, "master.key")); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for _, authority := range state.Authorities {
		if authority.EncryptedKeyRef == nil {
			continue
		}
		reference := strings.TrimSpace(*authority.EncryptedKeyRef)
		if reference == "" || filepath.Base(reference) != reference {
			return errors.New("canonical PKI authority has an invalid vault reference")
		}
		if err := copyPKIFileForMigration(
			filepath.Join(sourcePKIRoot, "vault", reference),
			filepath.Join(targetVault, reference),
		); err != nil {
			return fmt.Errorf("copy PKI vault record %s: %w", reference, err)
		}
	}
	return nil
}

func copyPKIFileForMigration(sourcePath, targetPath string) error {
	info, err := os.Lstat(sourcePath)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return errors.New("source PKI vault record is not a regular file")
	}
	sourceValue, err := os.ReadFile(sourcePath)
	if err != nil {
		return err
	}
	defer clear(sourceValue)
	if targetInfo, err := os.Lstat(targetPath); err == nil {
		if targetInfo.Mode()&os.ModeSymlink != 0 || !targetInfo.Mode().IsRegular() {
			return errors.New("target PKI vault record is not a regular file")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if existing, err := os.ReadFile(targetPath); err == nil {
		if !bytes.Equal(existing, sourceValue) {
			// A killed pre-staging implementation may have left a strict prefix.
			// It is safe to repair only that identifiable truncated orphan while
			// the caller holds an empty-target migration transaction.
			if len(existing) >= len(sourceValue) || !bytes.HasPrefix(sourceValue, existing) {
				return errors.New("target PKI vault record already exists with different contents")
			}
			if err := os.Remove(targetPath); err != nil {
				return fmt.Errorf("remove truncated target PKI vault record: %w", err)
			}
		} else {
			return cleanupPKIMigrationStaging(filepath.Dir(targetPath), filepath.Base(targetPath))
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	directory := filepath.Dir(targetPath)
	base := filepath.Base(targetPath)
	if err := cleanupPKIMigrationStaging(directory, base); err != nil {
		return err
	}
	staging, err := os.CreateTemp(directory, "."+base+".nre-migrate-")
	if err != nil {
		return err
	}
	stagingPath := staging.Name()
	published := false
	defer func() {
		if !published {
			_ = os.Remove(stagingPath)
		}
	}()
	if err := staging.Chmod(0o600); err != nil {
		_ = staging.Close()
		return err
	}
	_, writeErr := staging.Write(sourceValue)
	syncErr := staging.Sync()
	closeErr := staging.Close()
	if err := errors.Join(writeErr, syncErr, closeErr); err != nil {
		return err
	}
	if err := os.Link(stagingPath, targetPath); err != nil {
		if existing, readErr := os.ReadFile(targetPath); readErr == nil && bytes.Equal(existing, sourceValue) {
			_ = os.Remove(stagingPath)
			return nil
		}
		return fmt.Errorf("atomically publish target PKI vault record: %w", err)
	}
	if err := syncPKIMigrationDirectory(directory); err != nil {
		return err
	}
	if err := os.Remove(stagingPath); err != nil {
		return err
	}
	published = true
	return syncPKIMigrationDirectory(directory)
}

func ensurePKIMigrationDirectory(path string) error {
	if err := rejectPKIMigrationSymlinkComponents(path); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		if err := os.Mkdir(path, 0o700); err != nil {
			return err
		}
		info, err = os.Lstat(path)
	}
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return errors.New("path is not a real directory")
	}
	return os.Chmod(path, 0o700)
}

func rejectPKIMigrationSymlinkComponents(path string) error {
	current, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	for {
		info, statErr := os.Lstat(current)
		if statErr == nil {
			if info.Mode()&os.ModeSymlink != 0 {
				return fmt.Errorf("target PKI path component %s is a symbolic link", current)
			}
		} else if !errors.Is(statErr, os.ErrNotExist) {
			return statErr
		}
		parent := filepath.Dir(current)
		if parent == current {
			return nil
		}
		current = parent
	}
}

func cleanupPKIMigrationStaging(directory, base string) error {
	entries, err := os.ReadDir(directory)
	if err != nil {
		return err
	}
	prefix := "." + base + ".nre-migrate-"
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), prefix) {
			if err := os.Remove(filepath.Join(directory, entry.Name())); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
	}
	return nil
}

func syncPKIMigrationDirectory(path string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	directory, err := os.Open(path)
	if err != nil {
		return err
	}
	defer directory.Close()
	return directory.Sync()
}

func copySharedMigrationRows(ctx context.Context, source, target *GormStore) error {
	relayRows := make([]RelayListenerRow, 0)
	if source.db.Migrator().HasTable(&RelayListenerRow{}) {
		if err := source.db.WithContext(ctx).Order("id").Find(&relayRows).Error; err != nil {
			return err
		}
	}
	supportedRelayRows, excludedRelayIDs := partitionSnapshotRelayRows(relayRows)

	egressRows := make([]EgressProfileRow, 0)
	if source.db.Migrator().HasTable(&EgressProfileRow{}) {
		if err := source.db.WithContext(ctx).Order("id").Find(&egressRows).Error; err != nil {
			return err
		}
	}
	supportedEgressRows, excludedEgressIDs := partitionSnapshotEgressRows(egressRows)

	httpRows := make([]HTTPRuleRow, 0)
	if source.db.Migrator().HasTable(&HTTPRuleRow{}) {
		if err := source.db.WithContext(ctx).Order("agent_id, id").Find(&httpRows).Error; err != nil {
			return err
		}
	}
	httpRows = filterHTTPRuleRowsForSnapshot(httpRows, excludedRelayIDs, excludedEgressIDs)

	l4Rows := make([]L4RuleRow, 0)
	if source.db.Migrator().HasTable(&L4RuleRow{}) {
		if err := source.db.WithContext(ctx).Order("agent_id, id").Find(&l4Rows).Error; err != nil {
			return err
		}
	}
	l4Rows = filterL4RuleRowsForMigration(l4Rows, excludedRelayIDs, excludedEgressIDs)

	for _, item := range []struct {
		model any
		rows  any
	}{
		{model: &RelayListenerRow{}, rows: &supportedRelayRows},
		{model: &HTTPRuleRow{}, rows: &httpRows},
		{model: &L4RuleRow{}, rows: &l4Rows},
	} {
		if isEmptyMigrationSlice(item.rows) {
			continue
		}
		if !target.db.Migrator().HasTable(item.model) {
			if _, relay := item.model.(*RelayListenerRow); relay {
				continue
			}
			// Rule-era rows of an unmigrated source must reach the target's
			// service center migration; never drop them silently.
			return fmt.Errorf("migrate rule-era rows: target has no %T table", item.model)
		}
		conflict, err := migrationUpsertClause(ctx, target, item.model)
		if err != nil {
			return err
		}
		if err := target.db.WithContext(ctx).Clauses(conflict).Create(item.rows).Error; err != nil {
			return err
		}
	}

	if err := copyServiceMigrationRows(ctx, source, target, excludedRelayIDs, excludedEgressIDs); err != nil {
		return err
	}

	if !target.db.Migrator().HasTable(&EgressProfileRow{}) || len(supportedEgressRows) == 0 {
		return nil
	}
	payload := make([]map[string]any, 0, len(supportedEgressRows))
	for _, row := range supportedEgressRows {
		payload = append(payload, egressProfileRowPayload(row))
	}
	conflict, err := migrationUpsertClause(ctx, target, &EgressProfileRow{})
	if err != nil {
		return err
	}
	return target.db.WithContext(ctx).
		Model(&EgressProfileRow{}).
		Clauses(conflict).
		Create(&payload).Error
}

// copyServiceMigrationRows copies the services table (the business source of
// truth after the service center migration) and, for a source that has not
// been migrated yet, its access services so the target's startup migration
// can still fold them into services. Relay listener ownership
// (managed_by_service_id) travels with the relay listener rows. Services
// whose runtime entries reference unsupported relay listeners or egress
// profiles are skipped exactly like rule rows.
func copyServiceMigrationRows(ctx context.Context, source, target *GormStore, excludedRelayIDs, excludedEgressIDs map[int]struct{}) error {
	if source.db.Migrator().HasTable(&ServiceRow{}) && target.db.Migrator().HasTable(&ServiceRow{}) {
		var rows []ServiceRow
		if err := source.db.WithContext(ctx).Order("id").Find(&rows).Error; err != nil {
			return err
		}
		kept := make([]ServiceRow, 0, len(rows))
		for _, row := range rows {
			service, err := DecodeServiceRow(row)
			if err != nil {
				return fmt.Errorf("migrate services: %w", err)
			}
			if serviceReferencesExcludedResource(service, excludedRelayIDs, excludedEgressIDs) {
				continue
			}
			kept = append(kept, row)
		}
		if len(kept) > 0 {
			conflict, err := migrationUpsertClause(ctx, target, &ServiceRow{})
			if err != nil {
				return err
			}
			if err := target.db.WithContext(ctx).Clauses(conflict).CreateInBatches(&kept, 100).Error; err != nil {
				return err
			}
			if source.db.Migrator().HasTable(&ServiceHistoryRow{}) && target.db.Migrator().HasTable(&ServiceHistoryRow{}) {
				ids := make([]int, 0, len(kept))
				for _, row := range kept {
					ids = append(ids, row.ID)
				}
				for start := 0; start < len(ids); start += 100 {
					var history []ServiceHistoryRow
					if err := source.db.WithContext(ctx).Where("service_id IN ?", ids[start:min(len(ids), start+100)]).FindInBatches(&history, 100, func(_ *gorm.DB, _ int) error {
						return target.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&history).Error
					}).Error; err != nil {
						return err
					}
				}
			}
		}
	}
	if source.db.Migrator().HasTable(&AccessServiceRow{}) {
		var rows []AccessServiceRow
		if err := source.db.WithContext(ctx).Order("created_at, id").Find(&rows).Error; err != nil {
			return err
		}
		if len(rows) > 0 && !target.db.Migrator().HasTable(&AccessServiceRow{}) {
			return errors.New("migrate access services: target has no access_services table")
		}
		if len(rows) > 0 {
			conflict, err := migrationUpsertClause(ctx, target, &AccessServiceRow{})
			if err != nil {
				return err
			}
			if err := target.db.WithContext(ctx).Clauses(conflict).Create(&rows).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

// prepareServiceCenterLegacyCopyTarget makes sure the rule-era rows of an
// unmigrated source have a table to land in on the target, even when the
// target schema no longer creates the legacy tables. The target's startup
// service center migration then converts them: the first conversion, or a
// guarded increment (backup, self-check, report) when the target already
// carries the marker. The DDL runs before the copy transaction.
func prepareServiceCenterLegacyCopyTarget(ctx context.Context, source, target *GormStore) error {
	for _, model := range []any{&HTTPRuleRow{}, &L4RuleRow{}, &AccessServiceRow{}} {
		if !source.db.Migrator().HasTable(model) || target.db.Migrator().HasTable(model) {
			continue
		}
		var count int64
		if err := source.db.WithContext(ctx).Model(model).Count(&count).Error; err != nil {
			return err
		}
		if count == 0 {
			continue
		}
		if err := target.db.WithContext(ctx).AutoMigrate(model); err != nil {
			return fmt.Errorf("prepare %T table for unmigrated source rows: %w", model, err)
		}
	}
	return nil
}

func serviceReferencesExcludedResource(service Service, excludedRelayIDs, excludedEgressIDs map[int]struct{}) bool {
	compiled, err := CompileServiceRows(service)
	if err != nil {
		// Keep services the compiler cannot project; they are not deployable
		// either way and must not be lost by a storage move.
		return false
	}
	for _, row := range compiled.HTTPRules {
		if snapshotRuleReferencesExcludedResource(row.RelayLayersJSON, row.EgressProfileID, excludedRelayIDs, excludedEgressIDs) {
			return true
		}
	}
	for _, row := range compiled.L4Rules {
		if snapshotRuleReferencesExcludedResource(row.RelayLayersJSON, row.EgressProfileID, excludedRelayIDs, excludedEgressIDs) {
			return true
		}
	}
	return false
}

func filterL4RuleRowsForMigration(rows []L4RuleRow, excludedRelayIDs, excludedEgressIDs map[int]struct{}) []L4RuleRow {
	filtered := make([]L4RuleRow, 0, len(rows))
	for _, row := range rows {
		switch strings.ToLower(strings.TrimSpace(row.ListenMode)) {
		case "", "tcp", "proxy":
		default:
			continue
		}
		if snapshotRuleReferencesExcludedResource(row.RelayLayersJSON, row.EgressProfileID, excludedRelayIDs, excludedEgressIDs) {
			continue
		}
		filtered = append(filtered, row)
	}
	return filtered
}

func copyTrafficPolicies(ctx context.Context, source, target *GormStore) error {
	if !source.db.Migrator().HasTable(&AgentTrafficPolicyRow{}) || !target.db.Migrator().HasTable(&AgentTrafficPolicyRow{}) {
		return nil
	}
	rows, err := source.ListTrafficPolicies(ctx)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if err := target.SaveTrafficPolicy(ctx, row); err != nil {
			return err
		}
	}
	return nil
}

func copyTrafficBaselines(ctx context.Context, source, target *GormStore) error {
	if !source.db.Migrator().HasTable(&AgentTrafficBaselineRow{}) || !target.db.Migrator().HasTable(&AgentTrafficBaselineRow{}) {
		return nil
	}
	rows, err := source.ListTrafficBaselines(ctx)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if err := target.SaveTrafficBaseline(ctx, row); err != nil {
			return err
		}
	}
	return nil
}

type managedCertificateMigrationGeneration struct {
	row      ManagedCertificateGenerationRow
	manifest managedCertificateGenerationManifest
	bundle   ManagedCertificateBundle
}

func copyManagedCertificateMaterials(ctx context.Context, source, target *GormStore) error {
	certs, err := source.ListManagedCertificates(ctx)
	if err != nil {
		return err
	}
	certificateDomains := make(map[string]struct{}, len(certs))
	for _, cert := range certs {
		certificateDomains[strings.TrimSpace(cert.Domain)] = struct{}{}
	}
	rowsByDomain := make(map[string][]ManagedCertificateGenerationRow)
	if source.db.Migrator().HasTable(&ManagedCertificateGenerationRow{}) && target.db.Migrator().HasTable(&ManagedCertificateGenerationRow{}) {
		var rows []ManagedCertificateGenerationRow
		if err := source.db.WithContext(ctx).Order("domain, created_at, id").Find(&rows).Error; err != nil {
			return err
		}
		for _, row := range rows {
			if _, ok := certificateDomains[row.Domain]; !ok {
				continue
			}
			rowsByDomain[row.Domain] = append(rowsByDomain[row.Domain], row)
		}
	}
	for _, cert := range certs {
		domain := strings.TrimSpace(cert.Domain)
		unlock := target.lockManagedCertificateDomain(domain)
		err := copyManagedCertificateMaterialDomainLocked(ctx, source, target, cert, rowsByDomain[domain])
		unlock()
		if err != nil {
			return err
		}
	}
	return nil
}

func copyManagedCertificateMaterialDomainLocked(ctx context.Context, source, target *GormStore, cert ManagedCertificateRow, rows []ManagedCertificateGenerationRow) error {
	domain := strings.TrimSpace(cert.Domain)
	if err := target.migrateManagedCertificateLegacyDirectoryLocked(domain); err != nil {
		return err
	}
	graph, graphErr := loadManagedCertificateMigrationGraph(source, cert, rows)
	if graphErr == nil && len(graph) != 0 {
		generationRows := make([]ManagedCertificateGenerationRow, 0, len(graph))
		installedIDs := make([]string, 0, len(graph))
		cleanup := func() error {
			return cleanupManagedCertificateMigrationDirectories(target, domain, installedIDs)
		}
		for _, generation := range graph {
			installed, err := target.installManagedCertificateGeneration(generation.manifest, generation.bundle)
			if err != nil {
				return errors.Join(fmt.Errorf("install managed certificate generation %s: %w", generation.row.ID, err), cleanup())
			}
			if installed {
				installedIDs = append(installedIDs, generation.row.ID)
			}
			generationRows = append(generationRows, generation.row)
		}
		restore, err := commitManagedCertificateMigrationState(ctx, target, cert, generationRows)
		if err != nil {
			return errors.Join(err, cleanup())
		}
		return reconcileManagedCertificateMigrationCommitLocked(ctx, target, domain, restore, cleanup)
	}
	material, ok, err := source.readManagedCertificateMaterialSecure(domain)
	if err != nil {
		return err
	}
	if !ok {
		if graphErr != nil {
			return fmt.Errorf("managed certificate generation graph for %s is invalid and no legacy material is available: %w", domain, graphErr)
		}
		restore, err := commitManagedCertificateMigrationState(ctx, target, cert, nil)
		if err != nil {
			return err
		}
		return reconcileManagedCertificateMigrationCommitLocked(ctx, target, domain, restore, func() error { return nil })
	}
	bundle := ManagedCertificateBundle{Domain: domain, CertPEM: material.CertPEM, KeyPEM: material.KeyPEM}
	legacyGeneration, installed, err := installManagedCertificateMigrationLegacyGeneration(ctx, target, domain, bundle)
	if err != nil {
		return err
	}
	installedIDs := make([]string, 0, 1)
	if installed {
		installedIDs = append(installedIDs, legacyGeneration.ID)
	}
	cleanup := func() error {
		return cleanupManagedCertificateMigrationDirectories(target, domain, installedIDs)
	}
	cert.ActiveGenerationID = legacyGeneration.ID
	cert.PendingGenerationID = ""
	restore, err := commitManagedCertificateMigrationState(ctx, target, cert, []ManagedCertificateGenerationRow{legacyGeneration})
	if err != nil {
		return errors.Join(err, cleanup())
	}
	return reconcileManagedCertificateMigrationCommitLocked(ctx, target, domain, restore, cleanup)
}

func installManagedCertificateMigrationLegacyGeneration(ctx context.Context, target *GormStore, domain string, bundle ManagedCertificateBundle) (ManagedCertificateGenerationRow, bool, error) {
	bundle.Domain = domain
	materialHash := managedCertificateGenerationMaterialHash(bundle)
	generationID := managedCertificateLegacyGenerationID(domain, materialHash)
	var existingRow ManagedCertificateGenerationRow
	existingRowErr := target.db.WithContext(ctx).Where("id = ?", generationID).First(&existingRow).Error
	if existingRowErr != nil && !errors.Is(existingRowErr, gorm.ErrRecordNotFound) {
		return ManagedCertificateGenerationRow{}, false, existingRowErr
	}
	if existingRowErr == nil && (existingRow.Domain != domain || existingRow.MaterialHash != materialHash) {
		return ManagedCertificateGenerationRow{}, false, ErrManagedCertificateGenerationHashMismatch
	}

	installed := false
	manifest, existingBundle, readErr := target.readManagedCertificateGeneration(domain, generationID)
	if readErr == nil {
		if existingBundle.CertPEM != bundle.CertPEM || existingBundle.KeyPEM != bundle.KeyPEM || manifest.MaterialHash != materialHash {
			return ManagedCertificateGenerationRow{}, false, ErrManagedCertificateGenerationHashMismatch
		}
	} else {
		if _, err := os.Lstat(target.managedCertificateGenerationDirectory(domain, generationID)); err == nil {
			return ManagedCertificateGenerationRow{}, false, fmt.Errorf("legacy managed certificate generation destination is invalid: %w", readErr)
		} else if !errors.Is(err, os.ErrNotExist) {
			return ManagedCertificateGenerationRow{}, false, err
		}
		createdAt := time.Now().UTC().Format(time.RFC3339Nano)
		if existingRowErr == nil && strings.TrimSpace(existingRow.CreatedAt) != "" {
			createdAt = existingRow.CreatedAt
		}
		manifest = managedCertificateGenerationManifest{
			Version:      managedCertificateGenerationManifestVersion,
			ID:           generationID,
			Domain:       domain,
			MaterialHash: materialHash,
			CertSHA256:   managedCertificateGenerationValueHash(bundle.CertPEM),
			KeySHA256:    managedCertificateGenerationValueHash(bundle.KeyPEM),
			CreatedAt:    createdAt,
		}
		newlyInstalled, installErr := target.installManagedCertificateGeneration(manifest, bundle)
		if installErr != nil {
			return ManagedCertificateGenerationRow{}, false, installErr
		}
		installed = newlyInstalled
	}
	promotedAt := manifest.CreatedAt
	if existingRowErr == nil && strings.TrimSpace(existingRow.PromotedAt) != "" {
		promotedAt = existingRow.PromotedAt
	}
	row := ManagedCertificateGenerationRow{
		ID:           generationID,
		Domain:       domain,
		State:        ManagedCertificateGenerationStateActive,
		MaterialHash: materialHash,
		CreatedAt:    manifest.CreatedAt,
		PromotedAt:   promotedAt,
	}
	return row, installed, nil
}

func commitManagedCertificateMigrationState(ctx context.Context, target *GormStore, row ManagedCertificateRow, generationRows []ManagedCertificateGenerationRow) (func() error, error) {
	normalizeManagedCertificateRow(&row)
	var previous ManagedCertificateRow
	previousFound := false
	var previousDomainRows []ManagedCertificateGenerationRow
	err := target.writeTransaction(ctx, func(tx *gorm.DB) error {
		if err := tx.Where("id = ?", row.ID).First(&previous).Error; err == nil {
			previousFound = true
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if err := tx.Where("domain = ?", row.Domain).Order("created_at, id").Find(&previousDomainRows).Error; err != nil {
			return err
		}
		incomingIDs := make(map[string]struct{}, len(generationRows))
		for _, generation := range generationRows {
			incomingIDs[generation.ID] = struct{}{}
			var existing ManagedCertificateGenerationRow
			if err := tx.Where("id = ?", generation.ID).First(&existing).Error; err == nil {
				if existing.Domain != generation.Domain || existing.MaterialHash != generation.MaterialHash {
					return ErrManagedCertificateGenerationHashMismatch
				}
			} else if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
		}
		for _, existing := range previousDomainRows {
			if _, incoming := incomingIDs[existing.ID]; incoming {
				continue
			}
			nextState := existing.State
			if strings.TrimSpace(row.ActiveGenerationID) == "" {
				switch existing.State {
				case ManagedCertificateGenerationStateActive,
					ManagedCertificateGenerationStatePending,
					ManagedCertificateGenerationStateSuperseded:
					nextState = managedCertificateGenerationStateInvalid
				}
			} else {
				switch existing.State {
				case ManagedCertificateGenerationStateActive:
					nextState = ManagedCertificateGenerationStateSuperseded
				case ManagedCertificateGenerationStatePending:
					nextState = managedCertificateGenerationStateInvalid
				}
			}
			if nextState != existing.State {
				if err := tx.Model(&ManagedCertificateGenerationRow{}).
					Where("id = ? AND domain = ?", existing.ID, row.Domain).
					Update("state", nextState).Error; err != nil {
					return err
				}
			}
		}
		for _, generation := range generationRows {
			if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "id"}}, UpdateAll: true}).Create(&generation).Error; err != nil {
				return err
			}
		}
		return tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "id"}}, UpdateAll: true}).Create(&row).Error
	})
	if err != nil {
		return nil, err
	}
	restore := func() error {
		return target.writeTransaction(ctx, func(tx *gorm.DB) error {
			if err := tx.Where("domain = ?", row.Domain).Delete(&ManagedCertificateGenerationRow{}).Error; err != nil {
				return err
			}
			if len(previousDomainRows) != 0 {
				if err := tx.Create(&previousDomainRows).Error; err != nil {
					return err
				}
			}
			if previousFound {
				return tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "id"}}, UpdateAll: true}).Create(&previous).Error
			}
			return tx.Delete(&ManagedCertificateRow{}, "id = ?", row.ID).Error
		})
	}
	return restore, nil
}

func reconcileManagedCertificateMigrationCommitLocked(ctx context.Context, target *GormStore, domain string, restore, cleanup func() error) error {
	if err := target.reconcileManagedCertificateGenerationsLocked(ctx, domain); err != nil {
		restoreErr := restore()
		var cleanupErr error
		if restoreErr == nil {
			cleanupErr = cleanup()
		}
		repairErr := target.reconcileManagedCertificateGenerationsLocked(ctx, domain)
		return errors.Join(err, restoreErr, cleanupErr, repairErr)
	}
	return nil
}

func cleanupManagedCertificateMigrationDirectories(target *GormStore, domain string, generationIDs []string) error {
	var cleanupErr error
	for i := len(generationIDs) - 1; i >= 0; i-- {
		cleanupErr = errors.Join(cleanupErr, target.removeManagedCertificateGenerationDirectory(domain, generationIDs[i]))
	}
	cleanupErr = errors.Join(cleanupErr, target.cleanManagedCertificateGenerationStagingDirectories(domain))
	return cleanupErr
}

func loadManagedCertificateMigrationGraph(source *GormStore, certificate ManagedCertificateRow, rows []ManagedCertificateGenerationRow) ([]managedCertificateMigrationGeneration, error) {
	if len(rows) == 0 {
		if strings.TrimSpace(certificate.ActiveGenerationID) != "" || strings.TrimSpace(certificate.PendingGenerationID) != "" {
			return nil, errors.New("managed certificate generation pointers have no generation rows")
		}
		return nil, nil
	}
	domain := strings.TrimSpace(certificate.Domain)
	graph := make([]managedCertificateMigrationGeneration, 0, len(rows))
	rowsByID := make(map[string]ManagedCertificateGenerationRow, len(rows))
	for _, row := range rows {
		manifest, bundle, err := source.readManagedCertificateGeneration(domain, row.ID)
		if err != nil {
			return nil, fmt.Errorf("read managed certificate generation %s: %w", row.ID, err)
		}
		if row.Domain != domain || manifest.MaterialHash != row.MaterialHash || manifest.CreatedAt != row.CreatedAt {
			return nil, fmt.Errorf("managed certificate generation %s metadata mismatch", row.ID)
		}
		switch row.State {
		case ManagedCertificateGenerationStateActive,
			ManagedCertificateGenerationStatePending,
			ManagedCertificateGenerationStateSuperseded,
			managedCertificateGenerationStateInvalid:
		default:
			return nil, fmt.Errorf("managed certificate generation %s has unsupported state %q", row.ID, row.State)
		}
		rowsByID[row.ID] = row
		graph = append(graph, managedCertificateMigrationGeneration{row: row, manifest: manifest, bundle: bundle})
	}
	activeID := strings.TrimSpace(certificate.ActiveGenerationID)
	pendingID := strings.TrimSpace(certificate.PendingGenerationID)
	if activeID != "" {
		row, ok := rowsByID[activeID]
		if !ok || row.State != ManagedCertificateGenerationStateActive {
			return nil, errors.New("managed certificate active generation pointer is incomplete")
		}
	}
	if pendingID != "" {
		row, ok := rowsByID[pendingID]
		if !ok || row.State != ManagedCertificateGenerationStatePending {
			return nil, errors.New("managed certificate pending generation pointer is incomplete")
		}
	}
	for _, row := range rows {
		if row.State == ManagedCertificateGenerationStateActive && row.ID != activeID {
			return nil, errors.New("managed certificate generation graph has an unpointed active row")
		}
		if row.State == ManagedCertificateGenerationStatePending && row.ID != pendingID {
			return nil, errors.New("managed certificate generation graph has an unpointed pending row")
		}
	}
	return graph, nil
}
