package storage

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/pkicrypto"
	"gorm.io/gorm"
)

// PKITransportMigrationState is the once-enabled operation and irreversible
// strict transport floor. Readiness evidence must be acquired again on restart.
type PKITransportMigrationState struct {
	OperationID       string
	EnabledAt         *time.Time
	StrictCommittedAt *time.Time
}

// PKITransportMigrationCommit binds the coordinator's readiness result to the
// exact current operation and trust revision under the supplied lease fence.
type PKITransportMigrationCommit struct {
	OperationID          string
	SecurityRevision     int64
	AuthorityID          string
	AuthorityGeneration  int64
	AuthorityFingerprint string
	CommittedAt          time.Time
}

func validMigrationOperationID(id string) bool {
	return id != "" && len(id) <= 256 && strings.TrimSpace(id) == id
}

func (row PKISettingsRow) transportMigrationState() (PKITransportMigrationState, error) {
	state := PKITransportMigrationState{
		OperationID: row.MigrationOperationID, EnabledAt: row.MigrationEnabledAt,
		StrictCommittedAt: row.MigrationStrictCommittedAt,
	}
	if state.OperationID == "" && state.EnabledAt == nil && state.StrictCommittedAt == nil {
		return state, nil
	}
	if !validMigrationOperationID(state.OperationID) || state.EnabledAt == nil || state.EnabledAt.IsZero() ||
		row.PKIEpoch <= 0 || strings.TrimSpace(row.PKIDomainID) == "" ||
		(state.StrictCommittedAt != nil && (state.StrictCommittedAt.IsZero() || state.StrictCommittedAt.Before(*state.EnabledAt))) {
		return PKITransportMigrationState{}, pkiInvariant("PKI transport migration state is malformed")
	}
	return state, nil
}

// LoadPKITransportMigration reads the canonical migration latch before the
// caller opens control ingress or publishes a migration notice.
func (s *GormStore) LoadPKITransportMigration(ctx context.Context) (PKITransportMigrationState, error) {
	return loadPKITransportMigration(ctx, s.db)
}

func loadPKITransportMigration(ctx context.Context, db *gorm.DB) (PKITransportMigrationState, error) {
	var settings PKISettingsRow
	err := db.WithContext(ctx).First(&settings, PKISettingsSingletonID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return PKITransportMigrationState{}, nil
	}
	if err != nil {
		return PKITransportMigrationState{}, err
	}
	return settings.transportMigrationState()
}

// ListPKITransportMigrationAgents freezes the registered Agent roster for the
// strict readiness recheck and returns it in ID order. The caller may lock
// each Agent's observed revision pointer with GetPKIRelayBarrierRevisionPointer.
func (tx *PKITransaction) ListPKITransportMigrationAgents(ctx context.Context) ([]AgentRow, error) {
	return tx.listPKIAgentsForUpdate(ctx)
}

// EnablePKITransportMigration records the first operator activation. Later
// calls with a valid lease return the same operation and timestamps. Call it
// on the root store so the fence is checked at the transaction boundary.
func (s *GormStore) EnablePKITransportMigration(ctx context.Context, fence PKILeaseFence,
	operationID string, enabledAt time.Time,
) (PKITransportMigrationState, error) {
	if !validMigrationOperationID(operationID) || enabledAt.IsZero() || fence.PKIEpoch <= 0 {
		return PKITransportMigrationState{}, pkiInvariant("PKI transport migration enable fields are invalid")
	}
	var state PKITransportMigrationState
	err := s.withPKITransaction(ctx, nil, &fence, func(tx *PKITransaction) error {
		settings, err := tx.requirePKILeaseFence(ctx, fence)
		if err != nil {
			return err
		}
		state, err = settings.transportMigrationState()
		if err != nil || state.EnabledAt != nil {
			return err
		}
		enabledAt = enabledAt.UTC()
		result := tx.db.WithContext(ctx).Model(&PKISettingsRow{}).
			Where("id = ? AND pki_domain_id = ? AND pki_epoch = ? AND migration_operation_id = '' AND migration_enabled_at IS NULL AND migration_strict_committed_at IS NULL",
				settings.ID, settings.PKIDomainID, settings.PKIEpoch).
			Updates(map[string]any{"migration_operation_id": operationID, "migration_enabled_at": enabledAt, "updated_at": enabledAt})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return pkiInvariant("PKI transport migration enable changed concurrently")
		}
		state = PKITransportMigrationState{OperationID: operationID, EnabledAt: &enabledAt}
		return nil
	})
	if err != nil {
		return PKITransportMigrationState{}, err
	}
	return state, nil
}

// CommitPKITransportMigration persists strict mode after recheck validates the
// current readiness facts. The callback runs with the settings and lease
// locked and must read through the supplied transaction. It is required only
// for the first commit of the operation. Call this method on the root store.
func (s *GormStore) CommitPKITransportMigration(ctx context.Context, fence PKILeaseFence,
	expected PKITransportMigrationCommit, recheck func(*PKITransaction) error,
) (PKITransportMigrationState, error) {
	if !validMigrationOperationID(expected.OperationID) || expected.SecurityRevision < 0 ||
		strings.TrimSpace(expected.AuthorityID) == "" || expected.AuthorityGeneration <= 0 ||
		!validHexBytes(expected.AuthorityFingerprint, 32) || expected.CommittedAt.IsZero() {
		return PKITransportMigrationState{}, pkiInvariant("PKI transport migration commit fields are invalid")
	}
	var opts *sql.TxOptions
	switch s.driver {
	case "postgres":
		// A fresh statement snapshot can see registrations committed before the
		// roster lock, even if settings inspection opened the transaction earlier.
		opts = &sql.TxOptions{Isolation: sql.LevelReadCommitted}
	case "mysql":
		// InnoDB needs gap locks on the roster scan to exclude new registrations.
		opts = &sql.TxOptions{Isolation: sql.LevelRepeatableRead}
	}
	var state PKITransportMigrationState
	err := s.withPKITransaction(ctx, opts, &fence, func(tx *PKITransaction) error {
		settings, err := tx.requirePKILeaseFence(ctx, fence)
		if err != nil {
			return err
		}
		state, err = settings.transportMigrationState()
		if err != nil {
			return err
		}
		if state.OperationID != expected.OperationID || settings.SecurityRevision != expected.SecurityRevision {
			return pkiInvariant("PKI transport migration operation or security revision changed")
		}
		authority, found, err := tx.GetActivePKIAuthorityForUpdate(ctx, settings.PKIDomainID)
		if err != nil {
			return err
		}
		if !found || authority.ID != expected.AuthorityID || authority.Generation != expected.AuthorityGeneration ||
			!strings.EqualFold(authority.FingerprintSHA256, expected.AuthorityFingerprint) {
			return pkiInvariant("PKI transport migration active authority changed")
		}
		certificate, err := validatePKIAuthorityCertificate(authority)
		if err != nil {
			return err
		}
		if pkicrypto.KeyProfile(certificate.PublicKey) != pkicrypto.MLDSA65 {
			return pkiInvariant("strict transport migration requires an active ML-DSA-65 authority")
		}
		if state.StrictCommittedAt != nil {
			return nil
		}
		committedAt := expected.CommittedAt.UTC()
		if committedAt.Before(*state.EnabledAt) || committedAt.Before(certificate.NotBefore) || !committedAt.Before(certificate.NotAfter) {
			return pkiInvariant("PKI transport migration commit time is invalid")
		}
		if recheck == nil {
			return pkiInvariant("PKI transport migration readiness recheck is required")
		}
		if err := recheck(tx); err != nil {
			return err
		}
		result := tx.db.WithContext(ctx).Model(&PKISettingsRow{}).
			Where("id = ? AND pki_domain_id = ? AND pki_epoch = ? AND security_revision = ? AND migration_operation_id = ? AND migration_strict_committed_at IS NULL",
				settings.ID, settings.PKIDomainID, settings.PKIEpoch, expected.SecurityRevision, expected.OperationID).
			Updates(map[string]any{"migration_strict_committed_at": committedAt, "updated_at": committedAt})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return pkiInvariant("PKI transport migration strict commit changed concurrently")
		}
		state.StrictCommittedAt = &committedAt
		return nil
	})
	if err != nil {
		return PKITransportMigrationState{}, err
	}
	return state, nil
}
