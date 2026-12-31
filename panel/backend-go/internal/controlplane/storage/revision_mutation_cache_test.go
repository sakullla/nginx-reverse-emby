//go:build !fast && !integration

package storage

import (
	"crypto/mldsa"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/marketplace"
	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

func TestRevisionMutationCacheDeduplicatesOfficialVerificationAndResetsOnMutation(t *testing.T) {
	store := newStorageMigrationTestStore(t, "local")
	now := time.Now().UTC()
	platform := runtime.GOOS + "-" + runtime.GOARCH
	if err := store.SaveAgent(t.Context(), AgentRow{ID: "edge", Name: "Edge", Platform: platform}); err != nil {
		t.Fatal(err)
	}
	key, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		t.Fatal(err)
	}
	lockPath := filepath.Join(store.dataRoot, marketplace.OfficialMarketLockFile)
	t.Setenv(marketplace.OfficialMarketLockPathEnv, lockPath)
	lock := writeAgentOfficialPolicy(t, lockPath, key)
	seedOfficialAgentPackage(t, store, lock, key, pluginsdk.RuntimeRPCService, now)
	input := AgentSnapshotInput{Platform: platform, DesiredRevision: 1}

	err = store.WithRevisionMutation(t.Context(), func(tx *GormStore) (RevisionMutationDecision, error) {
		tx.BeginRevisionMutationCache()

		// First load performs a fresh private-copy verification and populates tx caches.
		before, err := tx.LoadAgentSnapshot(t.Context(), "edge", input)
		if err != nil {
			t.Fatalf("before snapshot: %v", err)
		}
		if len(before.PluginGenerations) != 1 {
			t.Fatalf("expected 1 plugin generation, got %d", len(before.PluginGenerations))
		}
		if len(tx.txOfficialVerifier.results) != 1 {
			t.Fatalf("expected 1 cached official verification, got %d", len(tx.txOfficialVerifier.results))
		}

		// Point TMPDIR/TMP/TEMP to a regular file so any fresh private snapshot copy would fail.
		// Preserved caches must allow after/intent/artifact stages to succeed without re-copying.
		for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
			t.Setenv(name, lockPath)
		}
		tx.ResetRevisionMutationCaches(true, true)

		after, err := tx.LoadAgentSnapshot(t.Context(), "edge", input)
		if err != nil {
			t.Fatalf("after snapshot should reuse tx official verifier: %v", err)
		}
		if _, err := tx.LoadAgentPluginPolicies(t.Context(), "edge"); err != nil {
			t.Fatalf("LoadAgentPluginPolicies should reuse tx official verifier: %v", err)
		}
		if _, err := tx.LoadAgentIntentSnapshot(t.Context(), "edge", input); err != nil {
			t.Fatalf("intent snapshot should reuse tx official verifier: %v", err)
		}
		if blobs, refs, err := tx.BuildAgentRevisionPolicyArtifacts(t.Context(), "edge", after.Revision, after, now); err != nil || len(blobs) != 1 || len(refs) != 1 {
			t.Fatalf("BuildAgentRevisionPolicyArtifacts should reuse tx official verifier: blobs=%d refs=%d err=%v", len(blobs), len(refs), err)
		}

		// Verify GetAgentByIDForRevision caches the fetched agent row.
		agent, found, err := tx.GetAgentByIDForRevision(t.Context(), "edge")
		if err != nil || !found || agent.ID != "edge" {
			t.Fatalf("GetAgentByIDForRevision = (%+v, %v, %v)", agent, found, err)
		}
		if _, cached := tx.txAgentsByID["edge"]; !cached {
			t.Fatal("expected agent row to be cached in txAgentsByID")
		}

		// Resetting with keepOfficialVerifier=false must clear the official verifier
		// so a plugin-mutating operation re-verifies against disk (which fails while TMPDIR=lockPath).
		tx.ResetRevisionMutationCaches(false, false)
		if len(tx.txOfficialVerifier.results) != 0 || tx.txPKIStateLoaded || len(tx.txAgentsByID) != 0 {
			t.Fatal("ResetRevisionMutationCaches(false, false) did not clear transaction caches")
		}
		if _, _, err := tx.BuildAgentRevisionPolicyArtifacts(t.Context(), "edge", after.Revision, after, now); err == nil {
			t.Fatal("expected cleared official verifier to attempt fresh private snapshot and fail under broken TMPDIR")
		}

		return RevisionMutationDecision{RollbackResources: true}, nil
	})
	if err != nil {
		t.Fatalf("WithRevisionMutation failed: %v", err)
	}
}

func TestNonOfficialRuntimeArtifactTamperedCacheRejectedEvenWhenExternalExists(t *testing.T) {
	store, err := newStorageTestSQLiteStoreForAllTiers(t, t.TempDir(), "local", true)
	if err != nil {
		t.Fatalf("open test store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	payload := []byte("custom-non-official-runtime-binary")
	artifactDigest := generationArtifactTestDigest(payload)
	packageDigest := "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	packageIdentity := "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
	signerFingerprint := "dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd"
	cachePath := filepath.Join(store.dataRoot, "plugins", "packages", "custom", packageDigest)
	artifactRelativePath := "artifacts/linux-amd64/plugin"
	packageArtifactPath := filepath.Join(cachePath, filepath.FromSlash(artifactRelativePath))
	if err := os.MkdirAll(filepath.Dir(packageArtifactPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(packageArtifactPath, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	manifestJSON := `{"runtime":{"kind":"rpc-service","abi":"nre:rpc/v1","host_scope":"agent","entry":"plugin"}}`
	packageRow := PluginPackageRow{
		Identity: packageIdentity, Digest: packageDigest, PluginID: "custom-plugin", Version: "1.0.0",
		SourceID: "custom-source", SourceKind: "custom",
		RuntimeKind: "rpc-service", RuntimeABI: "nre:rpc/v1", HostScope: pluginsdk.HostScopeAgent,
		SignatureKeyID: "custom-key", SignatureFingerprint: signerFingerprint, SignatureVerdict: "verified",
		CachePath: cachePath, ManifestJSON: manifestJSON, ConfigSchemaJSON: `{}`, VerifiedAt: time.Now().UTC(),
	}
	artifactRow := PluginArtifactRow{
		ID: "custom-runtime-artifact", PackageIdentity: packageIdentity, PackageDigest: packageDigest,
		Path: artifactRelativePath, SHA256: artifactDigest, SizeBytes: int64(len(payload)), Mode: "readonly",
		RuntimeKind: "rpc-service", RuntimeABI: "nre:rpc/v1", HostScope: pluginsdk.HostScopeAgent,
	}
	if err := store.db.Create(&packageRow).Error; err != nil {
		t.Fatal(err)
	}
	if err := store.db.Create(&artifactRow).Error; err != nil {
		t.Fatal(err)
	}
	generation := PluginGeneration{
		InstanceID: "inst-1", OperationID: "op-1", Revision: 1,
		PluginID: packageRow.PluginID, PluginVersion: packageRow.Version, PackageDigest: packageDigest,
		Runtime: PluginGenerationRuntime{Kind: packageRow.RuntimeKind, ABI: packageRow.RuntimeABI, HostScope: packageRow.HostScope, Entry: "plugin"},
		Artifact: PluginGenerationArtifact{
			ArtifactID: artifactRow.ID, PackageIdentity: packageIdentity, RelativePath: artifactRelativePath,
			SHA256: artifactDigest, SizeBytes: int64(len(payload)), Mode: "readonly",
			SignatureVerified: true, SignerKeyID: packageRow.SignatureKeyID, SignerFingerprint: signerFingerprint,
		},
		Config: json.RawMessage(`{}`),
		Target: PluginGenerationTarget{Kind: "agent", ID: "edge", ResourceGroupID: "default", Version: 1},
	}
	generation.ID, err = PluginGenerationIdentity(generation)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := Snapshot{Revision: 1, PluginGenerations: []PluginGeneration{generation}}

	// First issuance populates the external content-addressed artifact file.
	if _, _, err := store.BuildAgentRevisionPolicyArtifacts(t.Context(), "edge", 1, snapshot, time.Now().UTC()); err != nil {
		t.Fatalf("first issuance failed: %v", err)
	}

	// Tamper with the non-official package cache binary (same size, flipped byte).
	tampered := append([]byte(nil), payload...)
	tampered[0] ^= 0xff
	if err := os.WriteFile(packageArtifactPath, tampered, 0o600); err != nil {
		t.Fatal(err)
	}

	// Issuance must still reject the tampered non-official source binary even though the external artifact file exists.
	if _, _, err := store.BuildAgentRevisionPolicyArtifacts(t.Context(), "edge", 2, snapshot, time.Now().UTC()); err == nil {
		t.Fatal("expected tampered non-official package cache binary to be rejected")
	}
}
