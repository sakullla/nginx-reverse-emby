//go:build !fast

package storage

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/pkicrypto"
)

func TestPKITransportMigrationProtectedRestoreRetainsStrictState(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite protected transport migration restore runs in the full test tier")
	}
	t.Parallel()
	store, fence, authority, now := newPKITransportMigrationStore(t, pkicrypto.MLDSA65)
	ctx := t.Context()
	enabled, err := store.EnablePKITransportMigration(ctx, fence, "operation", now)
	if err != nil {
		t.Fatal(err)
	}
	pendingImage := stagePKITransportMigrationBackup(t, store)
	commit := migrationCommit(enabled, authority, now.Add(time.Second))
	if _, err := store.CommitPKITransportMigration(ctx, fence, commit, func(*PKITransaction) error { return nil }); err != nil {
		t.Fatal(err)
	}
	committedImage := stagePKITransportMigrationBackup(t, store)
	err = store.ActivatePKISQLiteRestoreBundle(ctx, PKISQLiteRestoreBundle{
		StagedDatabasePath: pendingImage, ExpectedLease: fence,
	})
	if !errors.Is(err, ErrPKIInvariant) || !strings.Contains(err.Error(), "committed strict PKI transport floor") {
		t.Fatalf("restore image predating strict commit: %v", err)
	}
	assertStrict := func() {
		t.Helper()
		state, err := store.LoadPKITransportMigration(ctx)
		if err != nil || state.OperationID != enabled.OperationID || state.StrictCommittedAt == nil || !state.StrictCommittedAt.Equal(commit.CommittedAt) {
			t.Fatalf("restore changed strict state: %+v, %v", state, err)
		}
	}
	assertStrict()
	if err := store.ActivatePKISQLiteRestoreBundle(ctx, PKISQLiteRestoreBundle{
		StagedDatabasePath: committedImage, ExpectedLease: fence,
	}); err != nil {
		t.Fatalf("restore image with original strict state: %v", err)
	}
	assertStrict()
}

func newPKITransportMigrationStore(t *testing.T, profile string) (*GormStore, PKILeaseFence, PKIAuthorityRow, time.Time) {
	t.Helper()
	store := newStorageMigrationTestStore(t, "local")
	fence, authority, now := seedPKITransportMigrationStore(t, store, profile)
	return store, fence, authority, now
}

func seedPKITransportMigrationStore(t *testing.T, store *GormStore, profile string) (PKILeaseFence, PKIAuthorityRow, time.Time) {
	t.Helper()
	ctx := t.Context()
	now := time.Now().UTC().Truncate(time.Second)
	authority := migrationAuthority(t, profile, 1, now)
	if err := store.WithPKITransaction(ctx, func(tx *PKITransaction) error {
		if err := tx.CreatePKISettings(ctx, PKISettingsRow{
			PKIDomainID: authority.PKIDomainID, PKIEpoch: 1, CALifetimeSeconds: 86400,
			EndpointLifetimeSeconds: 3600, AuditRetentionDays: 1, CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			return err
		}
		return tx.CreatePKIAuthority(ctx, authority)
	}); err != nil {
		t.Fatal(err)
	}
	grant, acquired, err := store.TryAcquirePKIInstanceLease(ctx, "instance", "term", now, now.Add(5*time.Minute))
	if err != nil || !acquired {
		t.Fatalf("acquire migration lease: %+v, %v", grant, err)
	}
	return PKILeaseFence{
		PKIDomainID: grant.PKIDomainID, PKIEpoch: grant.PKIEpoch, InstanceID: grant.InstanceID,
		LeaseTerm: grant.LeaseTerm, LeaseDeadline: grant.LeaseDeadline,
	}, authority, now
}

func openPKITransportMigrationStore(t *testing.T, cfg StoreConfig) *GormStore {
	t.Helper()
	store, err := NewStore(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func migrationAuthority(t *testing.T, profile string, generation int64, now time.Time) PKIAuthorityRow {
	t.Helper()
	key, err := pkicrypto.GenerateKey(profile, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cert := &x509.Certificate{
		SerialNumber: new(big.Int).SetBit(big.NewInt(generation), 127, 1),
		NotBefore:    now.Add(-time.Hour), NotAfter: now.Add(time.Hour),
		BasicConstraintsValid: true, IsCA: true, KeyUsage: x509.KeyUsageCertSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, cert, cert, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}
	fingerprint := sha256.Sum256(der)
	ref := "key-ref-" + profile
	return PKIAuthorityRow{
		ID: "authority-" + profile, PKIDomainID: "pki-migration-domain", Generation: generation, Status: "active",
		CertificatePEM: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})), EncryptedKeyRef: &ref,
		FingerprintSHA256: hex.EncodeToString(fingerprint[:]), NotBefore: cert.NotBefore, NotAfter: cert.NotAfter,
		CreatedAt: now, UpdatedAt: now,
	}
}

func migrationCommit(state PKITransportMigrationState, authority PKIAuthorityRow, now time.Time) PKITransportMigrationCommit {
	return PKITransportMigrationCommit{
		OperationID: state.OperationID, AuthorityID: authority.ID, AuthorityGeneration: authority.Generation,
		AuthorityFingerprint: authority.FingerprintSHA256, CommittedAt: now,
	}
}

func stagePKITransportMigrationBackup(t *testing.T, store *GormStore) string {
	t.Helper()
	image, err := store.CaptureConsistentPKISQLite(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "backup.db")
	if err := os.WriteFile(path, image, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}
