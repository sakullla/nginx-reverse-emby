package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/marketplace"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/plugins"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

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
		return fmt.Errorf("official package %s %s differs from its immutable publication", row.PluginID, row.Version)
	}
	return nil
}

func (s *GormStore) VerifyOfficialPackageVersion(ctx context.Context, id, version, digest, keyID string) error {
	var row OfficialPackageVersionRow
	err := s.db.WithContext(ctx).Where("plugin_id = ? AND version = ?", id, version).First(&row).Error
	if err != nil {
		return fmt.Errorf("official package publication record: %w", err)
	}
	if row.PackageDigest != digest || row.SignerKeyID != keyID {
		return errors.New("installed official package differs from its immutable publication")
	}
	return nil
}
