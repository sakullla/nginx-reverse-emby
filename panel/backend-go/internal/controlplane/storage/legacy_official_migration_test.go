//go:build !fast && !integration

package storage

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/marketplace"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/plugins"
)

func TestMigrationOmitsUnreferencedLegacyOfficialCacheOutsideFrozenHistory(t *testing.T) {
	for _, test := range []struct {
		name      string
		issued    bool
		installed bool
	}{
		{name: "cached catalog after ref change"},
		{name: "issued snapshot requires bytes", issued: true},
		{name: "installed archived package", installed: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			if test.installed && os.Getenv("NRE_TEST_LEGACY_OFFICIAL_PACKAGE_ROOT") == "" {
				t.Skip("provide the released Docker App 0.1.65 package directory to verify installed legacy archive migration")
			}
			const id, version = "docker-app", "0.1.65"
			const digest = "142b04b02b52f7dcbeb302227d12c43c468d1d0fd63786c60bc97edc3106e56d"
			source, target := newStorageMigrationTestStore(t, "local"), newStorageMigrationTestStore(t, "local")
			sourceRef := marketplace.OfficialSource()
			trust, err := sourceRef.SignatureTrust()
			if err != nil {
				t.Fatal(err)
			}
			snapshot := legacyOfficialMigrationSnapshot(source.dataRoot, sourceRef, id, version, digest)
			if err := os.MkdirAll(snapshot.Path, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := source.PromoteSnapshot(t.Context(), sourceRef, snapshot); err != nil {
				t.Fatal(err)
			}
			if _, found, err := source.CurrentPackageAcquisition(t.Context(), sourceRef.ID, digest); err != nil || !found {
				t.Fatalf("legacy acquisition before ref change: found=%t, error=%v", found, err)
			}
			sourcePath, err := marketplace.SignerCachePath(filepath.Join(source.dataRoot, "plugins", "packages"), digest, trust.Fingerprint)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(sourcePath, 0o755); err != nil {
				t.Fatal(err)
			}
			expected := plugins.PackageExpectation{ID: id, Version: version, SHA256: digest, SignatureKeyID: trust.KeyID}
			if fixture := os.Getenv("NRE_TEST_LEGACY_OFFICIAL_PACKAGE_ROOT"); fixture != "" {
				if err := copyPluginPackageDirectory(fixture, sourcePath); err != nil {
					t.Fatal(err)
				}
				verified, err := plugins.NewValidator(plugins.ValidatorOptions{}).VerifyHistoricalOfficialPackageIntegrity(sourcePath, expected, trust.PublicKey)
				if err != nil {
					t.Fatalf("verify original historical archive: %v", err)
				}
				if test.installed {
					installLegacyOfficialMigrationFixture(t, source, verified, trust, sourcePath)
				}
			} else {
				// Policy rejects this legacy identity before looking at the
				// signature. The public release can also exercise the same
				// path without adding a large binary fixture to the repo.
				manifest := "schema_version: 1\nid: " + id + "\nversion: " + version + "\nsignature: {algorithm: ed25519, key_id: " + trust.KeyID + ", file: signature.json}\n"
				if err := os.WriteFile(filepath.Join(sourcePath, plugins.PackageManifestFile), []byte(manifest), 0o644); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(sourcePath, plugins.OfficialPackageSignatureFile), []byte("{}"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			validator, err := marketplace.ValidatorForSignatureTrust(trust)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := validator.ValidatePackageIntegrity(sourcePath, expected); !errors.Is(err, plugins.ErrOfficialPackageNotAuthorized) {
				t.Fatalf("legacy cache was not excluded by the frozen ledger: %v", err)
			}
			sourceRef.RefName = "different-official-branch"
			if _, err := source.ReconcileOfficialMarketplaceSource(t.Context(), sourceRef); err != nil {
				t.Fatal(err)
			}
			if test.issued {
				seedIssuedLegacyMigrationReference(t, source, digest)
			}
			err = CopyDefaultMigrationRows(t.Context(), source, target)
			if test.issued {
				if !errors.Is(err, plugins.ErrOfficialPackageNotAuthorized) {
					t.Fatalf("migration did not protect an issued snapshot's cache reference: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			targetPath, err := marketplace.SignerCachePath(filepath.Join(target.dataRoot, "plugins", "packages"), digest, trust.Fingerprint)
			if err != nil {
				t.Fatal(err)
			}
			if test.installed {
				t.Cleanup(func() {
					_ = marketplace.DiscardVerifiedCacheRoot(filepath.Join(target.dataRoot, "plugins", "packages"))
				})
				installed, found, err := target.GetInstalledPlugin(t.Context(), id)
				if err != nil || !found || installed.ActivePackageDigest != digest {
					t.Fatalf("migration lost the installed historical package: found=%t, err=%v", found, err)
				}
				if _, err := validator.VerifyHistoricalOfficialPackageIntegrity(targetPath, expected, trust.PublicKey); err != nil {
					t.Fatalf("migrated installed cache cannot be verified historically: %v", err)
				}
			} else if _, err := os.Stat(targetPath); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("migration copied an unused legacy cache: %v", err)
			}
			if _, err := os.Stat(sourcePath); err != nil {
				t.Fatalf("migration altered the source cache: %v", err)
			}
			var retained PluginPackageAcquisitionRow
			if err := target.db.Where("source_id = ? AND digest = ?", sourceRef.ID, digest).First(&retained).Error; err != nil || retained.SnapshotID != snapshot.ID {
				t.Fatalf("migration lost old catalog metadata: snapshot=%q, err=%v", retained.SnapshotID, err)
			}
			if _, found, err := target.CurrentPackageAcquisition(t.Context(), sourceRef.ID, digest); err != nil || found {
				t.Fatalf("migration activated a historical acquisition: found=%t, err=%v", found, err)
			}
		})
	}
}

func legacyOfficialMigrationSnapshot(root string, source marketplace.Source, id, version, digest string) marketplace.Snapshot {
	const snapshotID = "snapshot_legacy_archive"
	return marketplace.Snapshot{
		ID: snapshotID, SourceID: source.ID, Commit: strings.Repeat("a", 40), ValidatedAt: time.Now().UTC(),
		Path: filepath.Join(root, "marketplace", "snapshots", source.ID, snapshotID),
		Entries: []plugins.MarketEntry{{
			ID: id, Version: version, PackageSHA256: digest, SignatureKeyID: plugins.OfficialSignatureKeyID,
			Official: true, Provenance: "sakullla-plugins",
			Runtime:   plugins.RuntimeIndex{Kind: "rpc-service", ABI: "nre:rpc/v1", HostScope: "control-plane"},
			Artifacts: []plugins.ArtifactIndex{{SHA256: strings.Repeat("b", 64), Size: 1, GOOS: "linux", GOARCH: "amd64"}},
		}},
	}
}

func seedIssuedLegacyMigrationReference(t *testing.T, store *GormStore, digest string) {
	t.Helper()
	now := time.Now().UTC()
	payload, err := json.Marshal(Snapshot{Revision: 1, PluginGenerations: []PluginGeneration{{PackageDigest: digest}}})
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(payload)
	snapshotDigest := hex.EncodeToString(sum[:])
	blob := GenerationArtifactRow{ID: "snapshot-" + snapshotDigest, Kind: "agent_snapshot", SHA256: snapshotDigest, Payload: payload, SizeBytes: int64(len(payload)), CreatedAt: now}
	revision := AgentRevisionRow{
		AgentID: "edge", Revision: 1, OperationID: "old-issue", State: AgentRevisionStatePending,
		SnapshotArtifactID: blob.ID, SnapshotDigest: snapshotDigest, CreatedAt: now, UpdatedAt: now,
	}
	for _, row := range []any{&blob, &revision} {
		if err := store.db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
}

func installLegacyOfficialMigrationFixture(t *testing.T, store *GormStore, verified plugins.ValidatedPackage, trust marketplace.SignatureTrust, cachePath string) {
	t.Helper()
	now := time.Now().UTC()
	manifest, err := json.Marshal(verified.Manifest)
	if err != nil {
		t.Fatal(err)
	}
	schema, err := json.Marshal(verified.ConfigSchema)
	if err != nil {
		t.Fatal(err)
	}
	pkg, artifacts, err := ProjectPluginPackage(PluginPackageRow{
		Digest: verified.Digest, PluginID: verified.Manifest.ID, Version: verified.Manifest.Version,
		SourceID: trust.SourceID, SourceKind: trust.SourceKind, SignaturePublicKey: trust.PublicKey, SignatureFingerprint: trust.Fingerprint,
		ManifestJSON: string(manifest), ConfigSchemaJSON: string(schema), CachePath: cachePath, VerifiedAt: now,
	}, verified.Manifest)
	if err != nil {
		t.Fatal(err)
	}
	installed := InstalledPluginRow{
		PluginID: pkg.PluginID, ActivePackageIdentity: pkg.Identity, ActivePackageDigest: pkg.Digest,
		ActiveSourceID: trust.SourceID, ActiveSourceKind: trust.SourceKind, ActiveSignatureKeyID: trust.KeyID,
		ActiveSignaturePublicKey: trust.PublicKey, ActiveSignatureFingerprint: trust.Fingerprint,
		RuntimeKind: pkg.RuntimeKind, RuntimeABI: pkg.RuntimeABI, HostScope: pkg.HostScope,
		DesiredLifecycle: "disabled", CurrentLifecycle: "disabled", CleanupPolicyJSON: `{}`, InstalledAt: now, UpdatedAt: now,
	}
	for _, row := range []any{&pkg, &artifacts, &installed} {
		if err := store.db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
}
