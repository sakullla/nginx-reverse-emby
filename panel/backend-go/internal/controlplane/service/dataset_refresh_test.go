//go:build !fast && !integration

package service

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/marketplace"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/plugins"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	sdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func rollingDatasetFixture(t *testing.T) *DatasetService {
	t.Helper()
	root := t.TempDir()
	store, err := newServiceSQLiteStore(t, root)
	if err != nil {
		t.Fatal(err)
	}
	service := NewDatasetService(config.Config{LocalAgentID: "local", EnableLocalAgent: true}, store)
	t.Cleanup(func() { _ = service.Close(); _ = store.Close() })
	// Seed an existing enabled policy through the same durable owner tables as
	// package installation. Refresh itself uses the production snapshot builder,
	// revision executor and artifact ledger, with no injected snapshot/index.
	db, err := gorm.Open(sqlite.Open(filepath.Join(root, "panel.db")), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	defer sqlDB.Close()
	wasm := []byte("fixture policy artifact; this test executes the dataset index")
	wasmSum := sha256.Sum256(wasm)
	wasmDigest := hex.EncodeToString(wasmSum[:])
	digest := strings.Repeat("a", 64)
	identity := strings.Repeat("b", 64)
	fingerprint := strings.Repeat("c", 64)
	cacheRoot := filepath.Join(root, "plugins", "packages")
	cachePath, err := marketplace.SignerCachePath(cacheRoot, digest, fingerprint)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(cachePath, "artifacts"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cachePath, "artifacts", "policy.wasm"), wasm, 0o600); err != nil {
		t.Fatal(err)
	}
	manifest := plugins.Manifest{SchemaVersion: 1, ID: "rolling-policy", Version: "1.0.0", Name: "Rolling policy", Runtime: plugins.Runtime{Kind: sdk.RuntimeWASMPolicy, ABI: sdk.PolicyABIV1, HostScope: sdk.HostScopeAgent, Entry: "artifacts/policy.wasm", PolicyKind: "ip"}, Artifacts: []plugins.Artifact{{Path: "artifacts/policy.wasm", SHA256: wasmDigest, Size: int64(len(wasm)), Mode: "wasm"}}, ExtensionPoints: []string{"http.request"}, Permissions: []plugins.Permission{{Name: string(sdk.CapabilityDatasetQuery)}}, ResourceBudget: plugins.ResourceBudget{TimeoutMS: 2, MemoryBytes: 1 << 20, Concurrency: 8, InputBytes: 65536, OutputBytes: 4096}, FailurePolicy: plugins.FailurePolicy{OnError: "fail-closed", OnBudget: "fail-closed", Restart: "never", CoreFallback: "preserve"}, Signature: plugins.Signature{Algorithm: "ed25519", KeyID: "fixture"}}
	manifestJSON, _ := json.Marshal(manifest)
	packageRow, artifacts, err := storage.ProjectPluginPackage(storage.PluginPackageRow{Identity: identity, Digest: digest, PluginID: manifest.ID, Version: manifest.Version, SignatureKeyID: "fixture", SignaturePublicKey: "pub", SignatureFingerprint: fingerprint, SignatureVerdict: "verified", SourceID: "fixture", SourceKind: "custom", CachePath: cachePath, ManifestJSON: string(manifestJSON), ConfigSchemaJSON: `{}`, VerifiedAt: time.Now().UTC()}, manifest)
	if err != nil {
		t.Fatal(err)
	}
	packageRow.CachePath = cachePath
	if err := db.Create(&packageRow).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&artifacts).Error; err != nil {
		t.Fatal(err)
	}
	installed := storage.InstalledPluginRow{PluginID: manifest.ID, ActivePackageDigest: digest, ActivePackageIdentity: identity, RuntimeKind: packageRow.RuntimeKind, RuntimeABI: packageRow.RuntimeABI, HostScope: packageRow.HostScope, ActiveSourceID: "fixture", ActiveSourceKind: "custom", ActiveSignatureKeyID: "fixture", ActiveSignaturePublicKey: "pub", ActiveSignatureFingerprint: fingerprint, DesiredLifecycle: "enabled", CurrentLifecycle: "active", CleanupPolicyJSON: `{}`, StateVersion: 1, InstalledAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	if err := db.Create(&installed).Error; err != nil {
		t.Fatal(err)
	}
	instance := storage.PluginInstanceRow{ID: "rolling-instance", PluginID: manifest.ID, ResourceGroupID: "default", TargetJSON: `["local"]`, PolicyChainsJSON: `["rolling-instance"]`, SecretHandlesJSON: `[]`, BindingsJSON: `[]`, ConfigJSON: `{}`, ConfigVersion: 1, DesiredEnabled: true, CurrentState: "active", StatusSummaryJSON: `{}`, StateVersion: 1, UpdatedAt: time.Now().UTC()}
	if err := db.Create(&instance).Error; err != nil {
		t.Fatal(err)
	}
	return service
}
