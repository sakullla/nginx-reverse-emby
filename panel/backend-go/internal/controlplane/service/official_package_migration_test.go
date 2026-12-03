//go:build !fast && !integration

package service

import (
	"bytes"
	"context"
	"crypto/mldsa"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/marketplace"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/plugins"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
	"go.yaml.in/yaml/v4"
)

func TestOfficialPackageMigrationAfterBranchAndSignerRotation(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite-backed migration scenarios run in the full test tier")
	}
	for _, test := range []struct {
		name        string
		installed   bool
		tamperCache bool
	}{
		{name: "cached catalog package"},
		{name: "installed package after catalog replacement", installed: true},
		{name: "reject tampered target cache", tamperCache: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			sourceRoot, targetRoot := t.TempDir(), t.TempDir()
			source := marketplace.OfficialSource()
			lockPath := filepath.Join(sourceRoot, marketplace.OfficialMarketLockFile)
			t.Setenv(marketplace.OfficialMarketLockPathEnv, lockPath)
			oldKey, err := mldsa.GenerateKey(mldsa.MLDSA65())
			if err != nil {
				t.Fatal(err)
			}
			currentKey, err := mldsa.GenerateKey(mldsa.MLDSA65())
			if err != nil {
				t.Fatal(err)
			}
			const oldSigner = "official-migration-old"
			const newSigner = "official-migration-current"
			lock := marketplace.OfficialMarketLock{
				SchemaVersion: 1, Repository: source.URL, RefKind: source.RefKind, RefName: source.RefName,
				SDKABIs: []string{pluginsdk.PolicyABIV1, pluginsdk.RPCABIV1}, SignatureKeyID: plugins.OfficialSignatureKeyID,
			}
			writeLock := func(identity string, key *mldsa.PrivateKey) {
				t.Helper()
				lock.PostQuantumSigner = &marketplace.OfficialMarketSigner{
					KeyID: identity, PublicKey: base64.StdEncoding.EncodeToString(key.Public().(*mldsa.PublicKey).Bytes()),
				}
				data, err := yaml.Marshal(lock)
				if err != nil {
					t.Fatal(err)
				}
				writeOfficialFixture(t, lockPath, data)
			}
			writeLock(oldSigner, oldKey)
			release := makeOfficialAcquisitionRelease(t, oldKey, oldSigner, "1.0.0", strings.Repeat("1", 40), strings.Repeat("2", 40), lock.SDKABIs)
			checkout := officialTestFetcher(func(_ context.Context, _ marketplace.Source, destination string) (string, error) {
				return release.writeCheckout(t, destination)
			})
			defaultTransport := http.DefaultTransport
			t.Cleanup(func() { http.DefaultTransport = defaultTransport })
			http.DefaultTransport = officialTestTransport(func(request *http.Request) (*http.Response, error) {
				if request.URL.String() != release.packageURL {
					return nil, fmt.Errorf("unexpected package URL %s", request.URL)
				}
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(release.blob)), ContentLength: int64(len(release.blob))}, nil
			})
			sourceStore, err := newServiceSQLiteStore(t, sourceRoot)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = sourceStore.Close() })
			sourceCacheRoot := filepath.Join(sourceRoot, "plugins", "packages")
			targetCacheRoot := filepath.Join(targetRoot, "plugins", "packages")
			t.Cleanup(func() { _ = marketplace.DiscardVerifiedCacheRoot(sourceCacheRoot) })
			t.Cleanup(func() { _ = marketplace.DiscardVerifiedCacheRoot(targetCacheRoot) })
			base := plugins.NewValidator(plugins.ValidatorOptions{})
			cache, err := marketplace.NewVerifiedCache(sourceCacheRoot, base, sourceStore)
			if err != nil {
				t.Fatal(err)
			}
			manager, err := marketplace.NewManagerWithOfficialLock(filepath.Join(sourceRoot, "marketplace"), checkout, base, cache, sourceStore, marketplace.NewSourceValidatorFactory(plugins.ValidatorOptions{}), lockPath)
			if err != nil {
				t.Fatal(err)
			}
			market := NewMarketplaceService(sourceStore, manager, base, sourceCacheRoot)
			snapshot, err := market.Refresh(t.Context(), source.ID)
			if err != nil {
				t.Fatal(err)
			}
			entry := snapshot.Entries[0]
			candidate, err := market.ResolvePackage(t.Context(), source.ID, entry.ID, entry.Version, entry.PackageSHA256)
			if err != nil {
				t.Fatal(err)
			}
			if test.installed {
				service := NewPluginServiceWithValidator(sourceStore, base, sourceCacheRoot)
				if _, err := service.Install(t.Context(), PluginInstallRequest{
					Package: candidate, ActorID: "admin", ConfirmedPermissions: []string{"http.inspect"},
				}); err != nil {
					t.Fatal(err)
				}
			}
			lock.RefName = "rotated-official-market"
			writeLock(newSigner, currentKey)
			source.RefName = lock.RefName
			if _, err := sourceStore.ReconcileOfficialMarketplaceSource(t.Context(), source); err != nil {
				t.Fatal(err)
			}
			if test.installed {
				// A successful replacement retires the old catalog, leaving
				// the installation and publication as its historical records.
				release = makeOfficialAcquisitionRelease(t, currentKey, newSigner, "2.0.0", strings.Repeat("3", 40), strings.Repeat("4", 40), lock.SDKABIs)
				if _, err := market.Refresh(t.Context(), source.ID); err != nil {
					t.Fatal(err)
				}
			}
			if _, found, err := sourceStore.CurrentPackageAcquisition(t.Context(), source.ID, entry.PackageSHA256); err != nil || found {
				t.Fatalf("historical catalog acquisition stayed current: found=%t, err=%v", found, err)
			}
			targetStore, err := newServiceSQLiteStore(t, targetRoot)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = targetStore.Close() })
			targetPath, err := marketplace.SignerCachePath(targetCacheRoot, entry.PackageSHA256, candidate.SignatureTrust.Fingerprint)
			if err != nil {
				t.Fatal(err)
			}
			if test.tamperCache {
				if err := (marketplace.HTTPPackageFetcher{}).FetchPackage(t.Context(), entry, targetPath); err != nil {
					t.Fatal(err)
				}
				writeOfficialFixture(t, filepath.Join(targetPath, plugins.OfficialPackageSignatureFile), []byte("{}"))
				if err := storage.CopyDefaultMigrationRows(t.Context(), sourceStore, targetStore); err == nil || !strings.Contains(err.Error(), "cache entry is corrupt") {
					t.Fatalf("migration accepted tampered cached signature or failed unexpectedly: %v", err)
				}
				if err := targetStore.VerifyOfficialPackageVersion(t.Context(), entry.ID, entry.Version, entry.PackageSHA256, oldSigner); err == nil {
					t.Fatal("failed migration committed publication metadata")
				}
				return
			}
			if err := storage.CopyDefaultMigrationRows(t.Context(), sourceStore, targetStore); err != nil {
				t.Fatalf("copy archived official package: %v", err)
			}
			if err := targetStore.Close(); err != nil {
				t.Fatal(err)
			}
			restored, err := storage.NewSQLiteStore(targetRoot, "local")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = restored.Close() })
			if err := restored.VerifyOfficialPackageVersion(t.Context(), entry.ID, entry.Version, entry.PackageSHA256, oldSigner); err != nil {
				t.Fatal(err)
			}
			expected := plugins.PackageExpectation{ID: entry.ID, Version: entry.Version, SHA256: entry.PackageSHA256, SignatureKeyID: oldSigner}
			validated, err := base.VerifyHistoricalOfficialPackageIntegrity(targetPath, expected, candidate.SignatureTrust.PublicKey)
			if err != nil || validated.OfficialPolicyID() != "" {
				t.Fatalf("archived cache verification failed or authorized current execution: %v", err)
			}
			if _, err := marketplace.ValidatorForSignatureTrust(candidate.SignatureTrust); !errors.Is(err, plugins.ErrOfficialPackageNotAuthorized) {
				t.Fatalf("archived cache received live signer authorization: %v", err)
			}
			if test.installed {
				restoredPlugins := NewPluginServiceWithValidator(restored, base, targetCacheRoot)
				detail, err := restoredPlugins.Detail(t.Context(), entry.ID)
				if err != nil || detail.Plugin.ActiveVersion != entry.Version {
					t.Fatalf("restored installation metadata: version=%q, err=%v", detail.Plugin.ActiveVersion, err)
				}
				if _, err := restoredPlugins.Enable(t.Context(), entry.ID, "admin"); !errors.Is(err, plugins.ErrOfficialPackageNotAuthorized) {
					t.Fatalf("archived install remained executable: %v", err)
				}
			}
			if _, err := os.Stat(candidate.CachePath); err != nil {
				t.Fatalf("copy changed source cache: %v", err)
			}
		})
	}
}
