//go:build !fast && !integration

package storage

import (
	"crypto/mldsa"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/marketplace"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/plugins"
)

func TestOfficialPackageHistoryRejectsReusedVersionAfterPromotionAndReopen(t *testing.T) {
	root := t.TempDir()
	store, err := newStorageTestSQLiteStore(t, root, "local", true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	source := marketplace.OfficialSource()
	modern, legacy := officialStoreSignerFixture(t, source)
	first := officialStoreSnapshot(root, source, "snapshot_initial", "a", modern, modern, "1.0.0", "b")
	second := officialStoreSnapshot(root, source, "snapshot_next", "c", modern, modern, "1.0.1", "d")
	for _, snapshot := range []marketplace.Snapshot{first, second} {
		if err := store.PromoteSnapshot(t.Context(), source, snapshot); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := openExistingStorageTestSQLiteStore(root, "local", true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reopened.Close() })
	entry := second.Entries[0]
	acquisition, found, err := reopened.CurrentPackageAcquisition(t.Context(), source.ID, entry.PackageSHA256)
	if err != nil || !found || acquisition.Trust != modern || acquisition.SnapshotID != second.ID {
		t.Fatalf("acquisition after reopen: snapshot=%q, signer=%q, found=%v, err=%v", acquisition.SnapshotID, acquisition.Trust.KeyID, found, err)
	}
	initial := first.Entries[0]
	if err := reopened.VerifyOfficialPackageVersion(t.Context(), initial.ID, initial.Version, initial.PackageSHA256, modern.KeyID); err != nil {
		t.Fatal(err)
	}
	conflict := officialStoreSnapshot(root, source, "snapshot_conflict", "e", modern, modern, initial.Version, "f")
	if err := reopened.PromoteSnapshot(t.Context(), source, conflict); err == nil || !errors.Is(err, ErrOfficialPackageImmutable) || !strings.Contains(err.Error(), "differs from its immutable publication") {
		t.Fatalf("reused version accepted: %v", err)
	}
	current, found, err := reopened.CurrentSnapshot(t.Context(), source.ID)
	if err != nil || !found || current.ID != second.ID {
		t.Fatalf("failed publication changed last successful snapshot: ID=%s, found=%v, err=%v", current.ID, found, err)
	}
	if err := reopened.VerifyOfficialPackageVersion(t.Context(), initial.ID, initial.Version, initial.PackageSHA256, legacy.KeyID); err == nil || !errors.Is(err, ErrOfficialPackageImmutable) {
		t.Fatalf("immutable publication accepted a different signer: %v", err)
	}
}

func TestOfficialProvenanceActivationSurvivesRefChangeAndMigration(t *testing.T) {
	store := newStorageMigrationTestStore(t, "local")
	source := marketplace.OfficialSource()
	modern, legacy := officialStoreSignerFixture(t, source)
	// A modern source may advertise only old packages. Activation follows
	// provenance and must survive clearing the current snapshot pointer.
	snapshot := officialStoreSnapshot(store.dataRoot, source, "snapshot_modern", "a", modern, legacy, "1.0.0", "b")
	if err := os.MkdirAll(snapshot.Path, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := store.PromoteSnapshot(t.Context(), source, snapshot); err != nil {
		t.Fatal(err)
	}
	updated, err := store.ReconcileOfficialMarketplaceSource(t.Context(), marketplace.Source{
		ID: source.ID, Kind: source.Kind, Purpose: source.Purpose, Name: source.Name, URL: source.URL,
		RefKind: source.RefKind, RefName: "alternate-official-market", ConfigRevision: source.ConfigRevision,
	})
	if err != nil || updated.CurrentSnapshot != "" {
		t.Fatalf("change official ref: current=%s, err=%v", updated.CurrentSnapshot, err)
	}
	target := newStorageMigrationTestStore(t, "local")
	if err := CopyDefaultMigrationRows(t.Context(), store, target); err != nil {
		t.Fatal(err)
	}
	for _, destination := range []*GormStore{store, target} {
		candidate := officialStoreSnapshot(destination.dataRoot, updated, "snapshot_legacy", "c", legacy, legacy, "1.0.0", "b")
		if err := destination.PromoteSnapshot(t.Context(), updated, candidate); err == nil || !strings.Contains(err.Error(), "cannot return to an Ed25519 source") {
			t.Fatalf("legacy provenance accepted after activation: %v", err)
		}
	}
}

func TestOfficialModernAcquisitionSurvivesRefReconciliationAndBootstrap(t *testing.T) {
	root := t.TempDir()
	store, err := newStorageTestSQLiteStore(t, root, "local", true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	source := marketplace.OfficialSource()
	modern, _ := officialStoreSignerFixture(t, source)
	snapshot := officialStoreSnapshot(root, source, "snapshot_previous_ref", "a", modern, modern, "1.0.0", "b")
	if err := store.PromoteSnapshot(t.Context(), source, snapshot); err != nil {
		t.Fatal(err)
	}
	source.RefName = "alternate-official-market"
	source, err = store.ReconcileOfficialMarketplaceSource(t.Context(), source)
	if err != nil || source.CurrentSnapshot != "" {
		t.Fatalf("reconcile: current=%q, err=%v", source.CurrentSnapshot, err)
	}
	digest := snapshot.Entries[0].PackageSHA256
	if err := store.db.Model(&PluginPackageAcquisitionRow{}).Where("source_id = ? AND digest = ?", source.ID, digest).
		Updates(map[string]any{"signature_public_key": "", "signature_fingerprint": ""}).Error; err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := NewStore(StoreConfig{Driver: "sqlite", DataRoot: root, LocalAgentID: "local", TrafficStatsEnabled: true})
	if err != nil {
		t.Fatalf("bootstrap with a retained ML-DSA acquisition: %v", err)
	}
	t.Cleanup(func() { _ = reopened.Close() })
	if _, found, err := reopened.CurrentPackageAcquisition(t.Context(), source.ID, digest); err != nil || found {
		t.Fatalf("old acquisition became current: found=%t, err=%v", found, err)
	}
	var restored PluginPackageAcquisitionRow
	if err := reopened.db.Where("source_id = ? AND digest = ?", source.ID, digest).First(&restored).Error; err != nil {
		t.Fatal(err)
	}
	if restored.SnapshotID != snapshot.ID || restored.RefName != snapshot.RefName ||
		restored.SignatureKeyID != modern.KeyID || restored.SignaturePublicKey != modern.PublicKey || restored.SignatureFingerprint != modern.Fingerprint {
		t.Fatalf("retained acquisition evidence was not restored: ref=%q, signer=%q", restored.RefName, restored.SignatureKeyID)
	}
	if err := reopened.db.Model(&restored).Update("signature_fingerprint", strings.Repeat("9", 64)).Error; err != nil {
		t.Fatal(err)
	}
	if err := reopened.Close(); err != nil {
		t.Fatal(err)
	}
	conflicted, err := NewStore(StoreConfig{Driver: "sqlite", DataRoot: root, LocalAgentID: "local", TrafficStatsEnabled: true})
	if err == nil {
		_ = conflicted.Close()
		t.Fatal("bootstrap silently accepted conflicting retained signature evidence")
	}
	if !strings.Contains(err.Error(), "signature fingerprint differs") {
		t.Fatalf("bootstrap failed for an unexpected reason: %v", err)
	}
}

func officialStoreSignerFixture(t *testing.T, source marketplace.Source) (modern, legacy marketplace.SignatureTrust) {
	t.Helper()
	key, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		t.Fatal(err)
	}
	lock := marketplace.OfficialMarketLock{
		SchemaVersion: 1, Repository: source.URL, RefKind: source.RefKind, RefName: source.RefName,
		SDKABIs: []string{"nre:policy/v1", "nre:rpc/v1"}, SignatureKeyID: plugins.OfficialSignatureKeyID,
		PostQuantumSigner: &marketplace.OfficialMarketSigner{
			KeyID: "test-official-history", PublicKey: base64.StdEncoding.EncodeToString(key.Public().(*mldsa.PublicKey).Bytes()),
		},
	}
	modern, err = lock.SignatureTrust(lock.PostQuantumSigner.KeyID)
	if err != nil {
		t.Fatal(err)
	}
	legacy, err = lock.SignatureTrust(lock.SignatureKeyID)
	if err != nil {
		t.Fatal(err)
	}
	return modern, legacy
}

func officialStoreSnapshot(root string, source marketplace.Source, id, commit string, provenance, packageTrust marketplace.SignatureTrust, version, digest string) marketplace.Snapshot {
	return marketplace.Snapshot{
		ID: id, SourceID: source.ID, Commit: strings.Repeat(commit, 40), ValidatedAt: time.Now().UTC(),
		SourceRevision: source.ConfigRevision, RefName: source.RefName, RefKind: source.RefKind,
		Path: filepath.Join(root, "marketplace", "snapshots", source.ID, id),
		Official: &marketplace.OfficialSnapshotEvidence{
			PolicyID: strings.Repeat("1", 64), ProvenanceSHA256: strings.Repeat("2", 64),
			SignerKeyID: provenance.KeyID, SignerFingerprint: provenance.Fingerprint,
			PackageSigners: map[string]marketplace.SignatureTrust{packageTrust.KeyID: packageTrust},
		},
		Entries: []plugins.MarketEntry{{
			ID: "official.fixture", Version: version, PackageSHA256: strings.Repeat(digest, 64),
			BlobSHA256: strings.Repeat(digest, 64), SignatureKeyID: packageTrust.KeyID, Official: true,
			Runtime:    plugins.RuntimeIndex{Kind: "wasm-policy", ABI: "nre:policy/v1", HostScope: "agent", PolicyKind: "waf"},
			Artifacts:  []plugins.ArtifactIndex{{SHA256: strings.Repeat("3", 64), Size: 100}},
			Provenance: "official-test-fixture",
		}},
	}
}
