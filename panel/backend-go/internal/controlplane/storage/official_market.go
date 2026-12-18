package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/marketplace"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/plugins"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrOfficialPackageImmutable = errors.New("official package differs from its immutable publication")

func officialSnapshotEvidence(row MarketSnapshotRow) (*marketplace.OfficialSnapshotEvidence, error) {
	if row.OfficialEvidenceJSON == "" {
		return nil, nil
	}
	if row.SourceID != marketplace.OfficialSourceID {
		return nil, errors.New("non-official catalog contains official verification evidence")
	}
	var evidence marketplace.OfficialSnapshotEvidence
	if err := json.Unmarshal([]byte(row.OfficialEvidenceJSON), &evidence); err != nil {
		return nil, err
	}
	return &evidence, validateOfficialSnapshotEvidence(&evidence)
}

func validateOfficialSnapshotEvidence(evidence *marketplace.OfficialSnapshotEvidence) error {
	if !marketplace.IsDigest(evidence.PolicyID) || !marketplace.IsDigest(evidence.ProvenanceSHA256) ||
		!marketplace.IsDigest(evidence.SignerFingerprint) ||
		plugins.ValidateSignerKeyID(evidence.SignerKeyID) != nil {
		return errors.New("official catalog provenance evidence is invalid")
	}
	for key, trust := range evidence.PackageSigners {
		if key != trust.KeyID || trust.SourceKind != marketplace.SourceKindOfficial || marketplace.ValidateSignatureTrust(trust) != nil {
			return errors.New("official catalog package signer evidence is invalid")
		}
	}
	return nil
}

func snapshotPackageSigner(snapshot *marketplace.OfficialSnapshotEvidence, defaultTrust marketplace.SignatureTrust, keyID string) (marketplace.SignatureTrust, error) {
	if snapshot != nil {
		trust, ok := snapshot.PackageSigners[keyID]
		if !ok || defaultTrust.SourceKind != marketplace.SourceKindOfficial {
			return marketplace.SignatureTrust{}, errors.New("official package signer is absent from its snapshot evidence")
		}
		return trust, nil
	}
	if keyID != defaultTrust.KeyID {
		return marketplace.SignatureTrust{}, errors.New("marketplace entry signer differs from its source-bound signer")
	}
	return defaultTrust, nil
}

func loadRetainedOfficialAcquisitions(tx *gorm.DB, acquisitions []PluginPackageAcquisitionRow, current map[string]MarketSnapshotRow) (map[string]MarketSnapshotRow, error) {
	ids := make(map[string]struct{})
	for _, acquisition := range acquisitions {
		if acquisition.SourceID == marketplace.OfficialSourceID && acquisition.Status == "catalog" && acquisition.SnapshotID != "" {
			if _, current := current[acquisition.SnapshotID]; !current {
				ids[acquisition.SnapshotID] = struct{}{}
			}
		}
	}
	result := make(map[string]MarketSnapshotRow, len(ids))
	if len(ids) == 0 {
		return result, nil
	}
	list := make([]string, 0, len(ids))
	for id := range ids {
		list = append(list, id)
	}
	var snapshots []MarketSnapshotRow
	if err := tx.Where("id IN ? AND source_id = ?", list, marketplace.OfficialSourceID).Find(&snapshots).Error; err != nil {
		return nil, err
	}
	for _, snapshot := range snapshots {
		result[snapshot.ID] = snapshot
	}
	return result, nil
}

func validateOfficialAcquisitionSnapshot(tx *gorm.DB, acquisition PluginPackageAcquisitionRow, snapshot MarketSnapshotRow, defaultTrust marketplace.SignatureTrust) error {
	if snapshot.ID == "" || snapshot.ID != acquisition.SnapshotID || snapshot.SourceID != acquisition.SourceID {
		return fmt.Errorf("official acquisition %s retained snapshot is unavailable", acquisition.Digest)
	}
	evidence, err := officialSnapshotEvidence(snapshot)
	if err != nil {
		return err
	}
	if evidence == nil {
		return validatePluginAcquisitionTrust(acquisition, defaultTrust)
	}
	var entries []plugins.MarketEntry
	if err := json.Unmarshal([]byte(snapshot.EntriesJSON), &entries); err != nil {
		return err
	}
	for _, entry := range entries {
		if !strings.EqualFold(entry.PackageSHA256, acquisition.Digest) {
			continue
		}
		trust, err := snapshotPackageSigner(evidence, defaultTrust, entry.SignatureKeyID)
		if err != nil {
			return err
		}
		if err := validatePluginAcquisitionTrust(acquisition, trust); err != nil {
			return err
		}
		if (acquisition.SourceRevision != 0 && acquisition.SourceRevision != snapshot.SourceRevision) ||
			(acquisition.RefKind != "" && acquisition.RefKind != snapshot.RefKind) ||
			(acquisition.RefName != "" && acquisition.RefName != snapshot.RefName) ||
			(acquisition.ResolvedOID != "" && !strings.EqualFold(acquisition.ResolvedOID, snapshot.Commit)) {
			return fmt.Errorf("official acquisition %s repository evidence differs from its retained snapshot", acquisition.Digest)
		}
		publication, err := loadOfficialPackageVersion(tx, entry.ID, entry.Version, entry.PackageSHA256, entry.SignatureKeyID)
		if err != nil {
			return err
		}
		if publication.BlobDigest != entry.BlobSHA256 {
			return fmt.Errorf("official acquisition blob: %w", ErrOfficialPackageImmutable)
		}
		if acquisition.SourceKind == trust.SourceKind && acquisition.SignatureKeyID == trust.KeyID &&
			acquisition.SignaturePublicKey == trust.PublicKey && acquisition.SignatureFingerprint == trust.Fingerprint &&
			acquisition.SourceRevision == snapshot.SourceRevision && acquisition.RefKind == snapshot.RefKind &&
			acquisition.RefName == snapshot.RefName && acquisition.ResolvedOID == snapshot.Commit {
			return nil
		}
		return tx.Model(&PluginPackageAcquisitionRow{}).Where("source_id = ? AND digest = ? AND snapshot_id = ?", acquisition.SourceID, acquisition.Digest, snapshot.ID).Updates(map[string]any{
			"source_kind": trust.SourceKind, "signature_key_id": trust.KeyID, "signature_public_key": trust.PublicKey, "signature_fingerprint": trust.Fingerprint,
			"source_revision": snapshot.SourceRevision, "ref_kind": snapshot.RefKind, "ref_name": snapshot.RefName, "resolved_oid": snapshot.Commit,
		}).Error
	}
	return fmt.Errorf("official acquisition %s is absent from its retained snapshot", acquisition.Digest)
}

func advanceOfficialPackageHistory(tx *gorm.DB, source MarketplaceSourceRow, snapshot marketplace.Snapshot) error {
	evidence := snapshot.Official
	if evidence == nil || evidence.SignerKeyID == plugins.OfficialSignatureKeyID {
		activated, err := officialMarketActivated(tx, source.ID)
		if err != nil {
			return err
		}
		if activated {
			return errors.New("official marketplace cannot return to an Ed25519 source after a post-quantum release")
		}
	} else if err := recordOfficialMarketActivation(tx, source.ID); err != nil {
		return err
	}
	if evidence == nil {
		// Old database fixtures have no signed provenance. They must never
		// populate the immutable publication history.
		return nil
	}
	for _, entry := range snapshot.Entries {
		row := OfficialPackageVersionRow{
			PluginID: entry.ID, Version: entry.Version, PackageDigest: entry.PackageSHA256,
			BlobDigest: entry.BlobSHA256, SignerKeyID: entry.SignatureKeyID,
		}
		if err := retainOfficialPackageVersion(tx, row); err != nil {
			return err
		}
	}
	return nil
}

func officialMarketActivated(db *gorm.DB, sourceID string) (bool, error) {
	var count int64
	err := db.Model(&OfficialMarketActivationRow{}).Where("source_id = ?", sourceID).Count(&count).Error
	return count != 0, err
}

func recordOfficialMarketActivation(db *gorm.DB, sourceID string) error {
	return db.Clauses(clause.OnConflict{DoNothing: true}).Create(&OfficialMarketActivationRow{SourceID: sourceID}).Error
}

func retainOfficialPackageVersion(tx *gorm.DB, row OfficialPackageVersionRow) error {
	if row.PluginID == "" || row.Version == "" || !marketplace.IsDigest(row.PackageDigest) ||
		!marketplace.IsDigest(row.BlobDigest) || plugins.ValidateSignerKeyID(row.SignerKeyID) != nil {
		return errors.New("official package publication identity is invalid")
	}
	result := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 0 {
		return nil
	}
	var existing OfficialPackageVersionRow
	if err := tx.Where("plugin_id = ? AND version = ?", row.PluginID, row.Version).First(&existing).Error; err != nil {
		return err
	}
	if existing != row {
		return fmt.Errorf("%w: %s %s", ErrOfficialPackageImmutable, row.PluginID, row.Version)
	}
	return nil
}

func (s *GormStore) VerifyOfficialPackageVersion(ctx context.Context, id, version, digest, keyID string) error {
	return verifyOfficialPackageVersion(s.db.WithContext(ctx), id, version, digest, keyID)
}

func verifyOfficialPackageVersion(db *gorm.DB, id, version, digest, keyID string) error {
	_, err := loadOfficialPackageVersion(db, id, version, digest, keyID)
	return err
}

func loadOfficialPackageVersion(db *gorm.DB, id, version, digest, keyID string) (OfficialPackageVersionRow, error) {
	var row OfficialPackageVersionRow
	err := db.Where("plugin_id = ? AND version = ?", id, version).First(&row).Error
	if err != nil {
		return OfficialPackageVersionRow{}, fmt.Errorf("official package publication record: %w", err)
	}
	if row.PackageDigest != digest || row.SignerKeyID != keyID {
		return OfficialPackageVersionRow{}, fmt.Errorf("%w: %s %s", ErrOfficialPackageImmutable, id, version)
	}
	return row, nil
}
