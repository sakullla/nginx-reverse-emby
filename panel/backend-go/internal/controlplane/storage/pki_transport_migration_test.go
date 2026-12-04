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
	"gorm.io/gorm"
)

func TestPKITransportMigrationFencesCommitAndRetainsStrictState(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite transport migration lifecycle runs in the full test tier")
	}
	t.Parallel()
	store, fence, authority, now := newPKITransportMigrationStore(t, pkicrypto.MLDSA65)
	ctx := t.Context()
	enabled, err := store.EnablePKITransportMigration(ctx, fence, "first-operation", now)
	if err != nil || enabled.OperationID != "first-operation" || enabled.EnabledAt == nil || !enabled.EnabledAt.Equal(now) || enabled.StrictCommittedAt != nil {
		t.Fatalf("enable: %+v, %v", enabled, err)
	}
	for _, changeFence := range []func(*PKILeaseFence){
		func(fence *PKILeaseFence) { fence.PKIEpoch++ },
		func(fence *PKILeaseFence) { fence.LeaseTerm = "stale-term" },
		func(fence *PKILeaseFence) { fence.LeaseDeadline = fence.LeaseDeadline.Add(time.Second) },
	} {
		stale := fence
		changeFence(&stale)
		if _, err := store.EnablePKITransportMigration(ctx, stale, "retry", now); !errors.Is(err, ErrPKILeaseFence) {
			t.Fatalf("enable under stale grant %+v: %v", stale, err)
		}
		if _, err := store.CommitPKITransportMigration(ctx, stale, migrationCommit(enabled, authority, now), nil); !errors.Is(err, ErrPKILeaseFence) {
			t.Fatalf("commit under stale grant %+v: %v", stale, err)
		}
	}
	commit := migrationCommit(enabled, authority, now.Add(time.Second))
	for _, changeCommit := range []func(*PKITransportMigrationCommit){
		func(commit *PKITransportMigrationCommit) { commit.OperationID = "other-operation" },
		func(commit *PKITransportMigrationCommit) { commit.SecurityRevision++ },
		func(commit *PKITransportMigrationCommit) { commit.AuthorityGeneration++ },
		func(commit *PKITransportMigrationCommit) { commit.AuthorityID = "old-authority" },
		func(commit *PKITransportMigrationCommit) { commit.AuthorityFingerprint = strings.Repeat("a", 64) },
		func(commit *PKITransportMigrationCommit) { commit.CommittedAt = now.Add(-time.Second) },
	} {
		stale := commit
		changeCommit(&stale)
		if _, err := store.CommitPKITransportMigration(ctx, fence, stale, func(*PKITransaction) error {
			t.Error("readiness recheck ran for a stale commit")
			return nil
		}); !errors.Is(err, ErrPKIInvariant) {
			t.Fatalf("stale commit %+v: %v", stale, err)
		}
	}
	if _, err := store.CommitPKITransportMigration(ctx, fence, commit, nil); !errors.Is(err, ErrPKIInvariant) {
		t.Fatalf("commit without readiness recheck: %v", err)
	}
	notReady := errors.New("participant changed")
	if _, err := store.CommitPKITransportMigration(ctx, fence, commit, func(*PKITransaction) error { return notReady }); !errors.Is(err, notReady) {
		t.Fatalf("commit after readiness divergence: %v", err)
	}
	pending, err := store.LoadPKITransportMigration(ctx)
	if err != nil || pending.StrictCommittedAt != nil {
		t.Fatalf("state after rejected commits: %+v, %v", pending, err)
	}
	for _, id := range []string{"edge-b", "edge-a"} {
		if err := store.SaveAgent(ctx, AgentRow{ID: id}); err != nil {
			t.Fatal(err)
		}
	}
	committed, err := store.CommitPKITransportMigration(ctx, fence, commit, func(tx *PKITransaction) error {
		agents, err := tx.ListPKITransportMigrationAgents(ctx)
		if err != nil {
			return err
		}
		if len(agents) != 2 || agents[0].ID != "edge-a" || agents[1].ID != "edge-b" {
			t.Errorf("locked roster = %+v", agents)
		}
		return nil
	})
	if err != nil || committed.StrictCommittedAt == nil || !committed.StrictCommittedAt.Equal(commit.CommittedAt) {
		t.Fatalf("first strict commit: %+v, %v", committed, err)
	}
	if err := store.WithPKITransaction(ctx, func(tx *PKITransaction) error {
		return tx.CreatePKIAuthority(ctx, migrationAuthority(t, pkicrypto.P256, 2, now))
	}); !errors.Is(err, ErrPKIInvariant) {
		t.Fatalf("active classical authority after strict commit: %v", err)
	}

	config := store.storeConfig
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store = openPKITransportMigrationStore(t, config)
	assertCommitted := func(actual PKITransportMigrationState, err error) {
		t.Helper()
		if err != nil || actual.OperationID != enabled.OperationID || actual.EnabledAt == nil || !actual.EnabledAt.Equal(now) ||
			actual.StrictCommittedAt == nil || !actual.StrictCommittedAt.Equal(commit.CommittedAt) {
			t.Fatalf("expected original strict state, got %+v, %v", actual, err)
		}
	}
	assertCommitted(store.LoadPKITransportMigration(ctx))
	assertCommitted(store.EnablePKITransportMigration(ctx, fence, "another-operation", now.Add(time.Minute)))
	commit.CommittedAt = now.Add(time.Minute)
	retried, err := store.CommitPKITransportMigration(ctx, fence, commit, nil)
	commit.CommittedAt = now.Add(time.Second)
	assertCommitted(retried, err)
}

func TestPKITransportMigrationConcurrentEnableUsesOneOperation(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite transport migration contention runs in the full test tier")
	}
	t.Parallel()
	first, fence, authority, now := newPKITransportMigrationStore(t, pkicrypto.P256)
	ctx := t.Context()
	config := first.storeConfig
	config.SkipBootstrapSchema = true
	second := openPKITransportMigrationStore(t, config)
	type result struct {
		state PKITransportMigrationState
		err   error
	}
	start := make(chan struct{})
	results := make(chan result, 2)
	go func() {
		<-start
		state, err := first.EnablePKITransportMigration(ctx, fence, "operation-a", now)
		results <- result{state, err}
	}()
	go func() {
		<-start
		state, err := second.EnablePKITransportMigration(ctx, fence, "operation-b", now.Add(time.Second))
		results <- result{state, err}
	}()
	close(start)
	a, b := <-results, <-results
	if a.err != nil || b.err != nil || a.state.OperationID == "" || a.state.OperationID != b.state.OperationID ||
		a.state.EnabledAt == nil || b.state.EnabledAt == nil || !a.state.EnabledAt.Equal(*b.state.EnabledAt) {
		t.Fatalf("contending enables did not agree: %+v and %+v", a, b)
	}
	if _, err := first.CommitPKITransportMigration(ctx, fence, migrationCommit(a.state, authority, now.Add(time.Minute)), func(*PKITransaction) error {
		t.Error("readiness recheck ran with an active classical authority")
		return nil
	}); !errors.Is(err, ErrPKIInvariant) {
		t.Fatalf("strict commit with classical active authority: %v", err)
	}
}

func TestPKITransportMigrationRejectsMalformedCanonicalState(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite transport migration validation runs in the full test tier")
	}
	t.Parallel()
	store, fence, _, now := newPKITransportMigrationStore(t, pkicrypto.P256)
	ctx := t.Context()
	if err := store.db.WithContext(ctx).Model(&PKISettingsRow{}).
		Where("id = ?", PKISettingsSingletonID).Update("migration_strict_committed_at", now).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := store.LoadPKITransportMigration(ctx); !errors.Is(err, ErrPKIInvariant) {
		t.Fatalf("load malformed migration state: %v", err)
	}
	if _, err := store.LoadPKICanonicalState(ctx); !errors.Is(err, ErrPKIInvariant) {
		t.Fatalf("load malformed canonical state: %v", err)
	}
	if _, err := store.EnablePKITransportMigration(ctx, fence, "operation", now); !errors.Is(err, ErrPKIInvariant) {
		t.Fatalf("enable over malformed migration state: %v", err)
	}
}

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

func TestPKITransportMigrationCanEnableAfterLegacyRestore(t *testing.T) {
	if testing.Short() {
		t.Skip("legacy SQLite restore runs in the full test tier")
	}
	t.Parallel()
	store, fence, _, now := newPKITransportMigrationStore(t, pkicrypto.P256)
	ctx := t.Context()
	stagePath := stagePKITransportMigrationBackup(t, store)
	stage := openPKITransportMigrationStore(t, StoreConfig{
		DSN: stagePath, DataRoot: filepath.Dir(stagePath), SkipBootstrapSchema: true,
	})
	for _, column := range []string{"migration_operation_id", "migration_enabled_at", "migration_strict_committed_at"} {
		if err := stage.db.WithContext(ctx).Exec("ALTER TABLE pki_settings DROP COLUMN " + column).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := stage.Close(); err != nil {
		t.Fatal(err)
	}
	if err := store.ActivatePKISQLiteRestoreBundle(ctx, PKISQLiteRestoreBundle{
		StagedDatabasePath: stagePath, ExpectedLease: fence,
	}); err != nil {
		t.Fatalf("legacy restore: %v", err)
	}
	if _, err := store.EnablePKITransportMigration(ctx, fence, "operation", now); err != nil {
		t.Fatalf("enable after legacy restore: %v", err)
	}
}

func TestPKITransportMigrationRejectsFractionallyExpiredSQLiteFence(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite lease precision runs in the full test tier")
	}
	t.Parallel()
	store, fence, _, now := newPKITransportMigrationStore(t, pkicrypto.P256)
	ctx := t.Context()
	wallClock := time.Now()
	if wallClock.Sub(wallClock.Truncate(time.Second)) > 500*time.Millisecond {
		time.Sleep(time.Until(wallClock.Truncate(time.Second).Add(time.Second + time.Millisecond)))
	}
	// SQLite's CURRENT_TIMESTAMP would compare the fractional timestamp with
	// the start of this second, even though the lease is already expired.
	setTransportMigrationLeaseDeadline(t, store, &fence, time.Now().UTC().Truncate(time.Second).Add(time.Nanosecond))
	if _, err := store.EnablePKITransportMigration(ctx, fence, "operation", now); !errors.Is(err, ErrPKILeaseFence) {
		t.Fatalf("enable with subsecond-expired SQLite fence: %v", err)
	}
	if err := requirePKISQLiteRestoreLeaseFence(ctx, store.databaseLifecycle.pool, fence); !errors.Is(err, ErrPKILeaseFence) {
		t.Fatalf("restore with subsecond-expired SQLite fence: %v", err)
	}
}

func TestPKITransportMigrationRechecksFenceAfterCanonicalValidation(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite transaction boundary runs in the full test tier")
	}
	t.Parallel()
	store, fence, authority, now := newPKITransportMigrationStore(t, pkicrypto.MLDSA65)
	ctx := t.Context()
	enabled, err := store.EnablePKITransportMigration(ctx, fence, "operation", now)
	if err != nil {
		t.Fatal(err)
	}
	invalidated := false
	if err := store.writeDB.Callback().Query().After("gorm:query").Register("test:invalidate_fence_during_validation", func(query *gorm.DB) {
		if invalidated || query.Statement.Table != (PKIEventRow{}).TableName() {
			return
		}
		invalidated = true
		// This is a deterministic stand-in for grant expiry while canonical
		// validation holds the transaction open after the strict update.
		_, err := query.Statement.ConnPool.ExecContext(ctx,
			"UPDATE pki_instance_lease SET lease_deadline = ? WHERE id = ?", now.Add(-time.Second), PKILeaseSingletonID)
		if err != nil {
			_ = query.AddError(err)
		}
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CommitPKITransportMigration(ctx, fence, migrationCommit(enabled, authority, now), func(*PKITransaction) error {
		return nil
	}); !errors.Is(err, ErrPKILeaseFence) || !invalidated {
		t.Fatalf("commit after the fence changed during canonical validation: %v, invalidated %t", err, invalidated)
	}
	if state, err := store.LoadPKITransportMigration(ctx); err != nil || state.StrictCommittedAt != nil {
		t.Fatalf("strict commit escaped rollback: %+v, %v", state, err)
	}
}

func TestPKITransportMigrationRejectsSavepoint(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite transaction boundary runs in the full test tier")
	}
	t.Parallel()
	store, fence, authority, now := newPKITransportMigrationStore(t, pkicrypto.MLDSA65)
	ctx := t.Context()
	enabled, err := store.EnablePKITransportMigration(ctx, fence, "operation", now)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.writeTransaction(ctx, func(tx *gorm.DB) error {
		scoped := store.transactionView(tx)
		if _, err := scoped.EnablePKITransportMigration(ctx, fence, "operation", now); !errors.Is(err, ErrPKIInvariant) {
			t.Errorf("enable in a savepoint: %v", err)
		}
		_, err := scoped.CommitPKITransportMigration(ctx, fence, migrationCommit(enabled, authority, now), func(*PKITransaction) error {
			t.Error("strict readiness ran inside a savepoint")
			return nil
		})
		if !errors.Is(err, ErrPKIInvariant) {
			t.Errorf("strict commit in a savepoint: %v", err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestPKITransportMigrationRestoreRollsBackIfFenceExpiresBeforeCommit(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite protected restore runs in the full test tier")
	}
	t.Parallel()
	store, fence, _, now := newPKITransportMigrationStore(t, pkicrypto.P256)
	ctx := t.Context()
	stagePath := stagePKITransportMigrationBackup(t, store)
	setTransportMigrationLeaseDeadline(t, store, &fence, time.Now().UTC().Add(2*time.Second))
	reachedSwap := false
	rolledBack := false
	err := store.ActivatePKISQLiteRestoreBundle(ctx, PKISQLiteRestoreBundle{
		StagedDatabasePath: stagePath, ExpectedLease: fence,
		Hooks: PKISQLiteRestoreHooks{
			AfterSwap: func() error {
				reachedSwap = true
				time.Sleep(time.Until(fence.LeaseDeadline))
				return nil
			},
			AfterRollback: func() error {
				rolledBack = true
				return nil
			},
		},
	})
	if !errors.Is(err, ErrPKILeaseFence) || !reachedSwap || !rolledBack {
		t.Fatalf("restore result = %v, reached swap %t, rolled back %t (start %v)", err, reachedSwap, rolledBack, now)
	}
}

func setTransportMigrationLeaseDeadline(t *testing.T, store *GormStore, fence *PKILeaseFence, deadline time.Time) {
	t.Helper()
	if err := store.db.WithContext(t.Context()).Model(&PKIInstanceLeaseRow{}).
		Where("id = ?", PKILeaseSingletonID).UpdateColumn("lease_deadline", deadline).Error; err != nil {
		t.Fatal(err)
	}
	fence.LeaseDeadline = deadline
}

func newPKITransportMigrationStore(t *testing.T, profile string) (*GormStore, PKILeaseFence, PKIAuthorityRow, time.Time) {
	t.Helper()
	root := t.TempDir()
	store := openPKITransportMigrationStore(t, StoreConfig{DSN: filepath.Join(root, "panel.db"), DataRoot: root})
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
