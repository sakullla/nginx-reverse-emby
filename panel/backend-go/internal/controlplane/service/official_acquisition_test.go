//go:build !fast && !integration

package service

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/mldsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/marketplace"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/plugins"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
	"go.yaml.in/yaml/v4"
)

func TestOfficialAcquisitionVerifiesSignedSnapshotAndBlob(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite-backed marketplace scenarios run in the full test tier")
	}
	root := t.TempDir()
	source := marketplace.OfficialSource()
	key, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		t.Fatal(err)
	}
	const signer = "test-official-acquisition"
	lock := marketplace.OfficialMarketLock{
		SchemaVersion: 1, Repository: source.URL, RefKind: source.RefKind, RefName: source.RefName,
		SDKABIs: []string{pluginsdk.PolicyABIV1, pluginsdk.RPCABIV1}, SignatureKeyID: plugins.OfficialSignatureKeyID,
		PostQuantumSigner: &marketplace.OfficialMarketSigner{
			KeyID: signer, PublicKey: base64.StdEncoding.EncodeToString(key.Public().(*mldsa.PublicKey).Bytes()),
		},
	}
	lockData, err := yaml.Marshal(lock)
	if err != nil {
		t.Fatal(err)
	}
	lockPath := filepath.Join(root, marketplace.OfficialMarketLockFile)
	writeOfficialFixture(t, lockPath, lockData)
	t.Setenv(marketplace.OfficialMarketLockPathEnv, lockPath)
	release := makeOfficialAcquisitionRelease(t, key, signer, "1.0.0", strings.Repeat("1", 40), strings.Repeat("2", 40), lock.SDKABIs)
	checkout := officialTestFetcher(func(_ context.Context, _ marketplace.Source, dest string) (string, error) {
		return release.writeCheckout(t, dest)
	})
	base := plugins.NewValidator(plugins.ValidatorOptions{})
	store, err := newServiceSQLiteStore(t, root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	cacheRoot := filepath.Join(root, "plugins", "packages")
	cache, err := marketplace.NewVerifiedCache(cacheRoot, base, store)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = marketplace.DiscardVerifiedCacheRoot(cacheRoot) })
	manager, err := marketplace.NewManagerWithOfficialLock(filepath.Join(root, "marketplace"), checkout, base, cache, store, marketplace.NewSourceValidatorFactory(plugins.ValidatorOptions{}), lockPath)
	if err != nil {
		t.Fatal(err)
	}
	requests := 0
	responseBlob := bytes.Clone(release.blob)
	defaultTransport := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = defaultTransport })
	http.DefaultTransport = officialTestTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() != release.packageURL {
			return nil, fmt.Errorf("unexpected package URL %s", req.URL)
		}
		requests++
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(responseBlob)), ContentLength: int64(len(responseBlob))}, nil
	})
	marketService := NewMarketplaceService(store, manager, base, cacheRoot)
	snapshot, err := marketService.Refresh(t.Context(), source.ID)
	if err != nil {
		t.Fatal(err)
	}
	if requests != 0 || snapshot.Official == nil || snapshot.Official.SignerKeyID != signer || len(snapshot.Entries) != 1 {
		t.Fatalf("refresh did not publish a metadata-only signed catalog: %+v, requests=%d", snapshot.Official, requests)
	}
	release.provenanceSignature[0] ^= 1
	if _, err := marketService.Refresh(t.Context(), source.ID); err == nil {
		t.Fatal("invalid provenance signature promoted")
	}
	release.provenanceSignature[0] ^= 1
	preserved, found, err := store.CurrentSnapshot(t.Context(), source.ID)
	if err != nil || !found || preserved.ID != snapshot.ID {
		t.Fatalf("failed refresh replaced the successful snapshot: snapshot=%q, found=%t, err=%v", preserved.ID, found, err)
	}
	source.CurrentSnapshot, source.CurrentResolvedOID = snapshot.ID, snapshot.Commit
	selected := snapshot.Entries[0]
	resolve := func(catalog *MarketplaceService) (PluginPackageCandidate, error) {
		return catalog.ResolvePackage(t.Context(), source.ID, selected.ID, selected.Version, release.packageDigest)
	}
	responseBlob[0] ^= 1
	if _, err := resolve(marketService); err == nil || !strings.Contains(err.Error(), "signed size or SHA-256") {
		t.Fatalf("modified blob accepted: %v", err)
	}
	responseBlob[0] ^= 1
	candidate, err := resolve(marketService)
	if err != nil {
		t.Fatal(err)
	}
	validator, trust, err := manager.VerifyOfficialEntry(source, snapshot, selected)
	if err != nil {
		t.Fatal(err)
	}
	wantPath, err := marketplace.SignerCachePath(cacheRoot, release.packageDigest, trust.Fingerprint)
	if err != nil || candidate.CachePath != wantPath {
		t.Fatalf("cache path = %q, want %q, %v", candidate.CachePath, wantPath, err)
	}
	replacement, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		t.Fatal(err)
	}
	raw := replacement.Public().(*mldsa.PublicKey).Bytes()
	otherTrust := trust
	otherTrust.PublicKey, otherTrust.Fingerprint = base64.StdEncoding.EncodeToString(raw), fmt.Sprintf("%x", sha256.Sum256(raw))
	if _, err := cache.StoreWithTrust(candidate.Package, validator, otherTrust); err == nil {
		t.Fatal("valid package cached under an untrusted key with the same signer identity")
	}
	selected.BlobSize++
	if _, err := manager.AcquirePackage(t.Context(), source, selected); err == nil {
		t.Fatal("catalog accepted a transport projection that differed from the signed index")
	}
	selected = snapshot.Entries[0]
	pluginService := NewPluginServiceWithValidator(store, base, cacheRoot)
	installed, err := pluginService.Install(t.Context(), PluginInstallRequest{Package: candidate, ActorID: "admin", ConfirmedPermissions: []string{"http.inspect"}})
	if err != nil || installed.ActiveSignaturePublicKey != trust.PublicKey || installed.ActiveSignatureKeyID != signer {
		t.Fatalf("official install identity: signer=%q, err=%v", installed.ActiveSignatureKeyID, err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := storage.NewStore(storage.StoreConfig{Driver: "sqlite", DataRoot: root, LocalAgentID: "local", TrafficStatsEnabled: true, SkipBootstrapSchema: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reopened.Close() })
	reopenedCache, err := marketplace.NewVerifiedCache(cacheRoot, base, reopened)
	if err != nil {
		t.Fatal(err)
	}
	reopenedManager, err := marketplace.NewManagerWithOfficialLock(filepath.Join(root, "marketplace"), checkout, base, reopenedCache, reopened, marketplace.NewSourceValidatorFactory(plugins.ValidatorOptions{}), lockPath)
	if err != nil {
		t.Fatal(err)
	}
	marketService = NewMarketplaceService(reopened, reopenedManager, base, cacheRoot)
	cached, err := resolve(marketService)
	if err != nil || cached.SignatureTrust != trust || cached.CachePath != candidate.CachePath || requests != 2 {
		t.Fatalf("restart failed to reverify cached package: requests=%d, err=%v", requests, err)
	}
	writeOfficialFixture(t, lockPath, []byte("schema_version: invalid\n"))
	if _, err := resolve(marketService); err == nil {
		t.Fatal("cached package retained authority under an invalid configured policy")
	}
	writeOfficialFixture(t, lockPath, lockData)
	if err := os.Remove(filepath.Join(snapshot.Path, plugins.OfficialMarketSignatureFile)); err != nil {
		t.Fatal(err)
	}
	if _, err := resolve(marketService); err == nil || requests != 2 {
		t.Fatalf("tampered catalog reached cached package or network: requests=%d, err=%v", requests, err)
	}
	reopenedPlugins := NewPluginServiceWithValidator(reopened, base, cacheRoot)
	if _, err := reopenedPlugins.Enable(t.Context(), selected.ID, "admin"); err != nil {
		t.Fatalf("installed package could not verify independently of the retired catalog: %v", err)
	}
}

func TestOfficialSignerRotationPreservesInstalledPackageMaintenance(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite-backed plugin maintenance runs in the full test tier")
	}
	const (
		pluginID = "official.waf"
		signer   = "test-official-rotation"
	)
	ctx := WithSystemMutationPrincipal(t.Context(), "admin")
	root := t.TempDir()
	source := marketplace.OfficialSource()
	lock := marketplace.OfficialMarketLock{
		SchemaVersion: 1, Repository: source.URL, RefKind: source.RefKind, RefName: source.RefName,
		SDKABIs: []string{pluginsdk.PolicyABIV1, pluginsdk.RPCABIV1}, SignatureKeyID: plugins.OfficialSignatureKeyID,
	}
	lockPath := filepath.Join(root, marketplace.OfficialMarketLockFile)
	t.Setenv(marketplace.OfficialMarketLockPathEnv, lockPath)
	keyA, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		t.Fatal(err)
	}
	keyB, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		t.Fatal(err)
	}
	setSigner := func(key *mldsa.PrivateKey) {
		t.Helper()
		lock.PostQuantumSigner = &marketplace.OfficialMarketSigner{KeyID: signer, PublicKey: base64.StdEncoding.EncodeToString(key.Public().(*mldsa.PublicKey).Bytes())}
		data, err := yaml.Marshal(lock)
		if err != nil {
			t.Fatal(err)
		}
		writeOfficialFixture(t, lockPath, data)
	}
	setSigner(keyA)
	releaseA := makeOfficialAcquisitionRelease(t, keyA, signer, "1.0.0", strings.Repeat("1", 40), strings.Repeat("2", 40), lock.SDKABIs)
	releaseB := makeOfficialAcquisitionRelease(t, keyB, signer, "2.0.0", strings.Repeat("5", 40), strings.Repeat("6", 40), lock.SDKABIs)
	currentRelease := releaseA
	checkout := officialTestFetcher(func(_ context.Context, _ marketplace.Source, dest string) (string, error) {
		return currentRelease.writeCheckout(t, dest)
	})
	defaultTransport := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = defaultTransport })
	http.DefaultTransport = officialTestTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() != currentRelease.packageURL {
			return nil, fmt.Errorf("unexpected package URL %s", req.URL)
		}
		blob := currentRelease.blob
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(blob)), ContentLength: int64(len(blob))}, nil
	})
	base := plugins.NewValidator(plugins.ValidatorOptions{})
	store, err := newServiceSQLiteStore(t, root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	cacheRoot := filepath.Join(root, "plugins", "packages")
	cache, err := marketplace.NewVerifiedCache(cacheRoot, base, store)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = marketplace.DiscardVerifiedCacheRoot(cacheRoot) })
	manager, err := marketplace.NewManagerWithOfficialLock(filepath.Join(root, "marketplace"), checkout, base, cache, store, marketplace.NewSourceValidatorFactory(plugins.ValidatorOptions{}), lockPath)
	if err != nil {
		t.Fatal(err)
	}
	catalog := NewMarketplaceService(store, manager, base, cacheRoot)
	service := NewPluginServiceWithValidator(store, base, cacheRoot)
	now := time.Now().UTC()
	if err := store.UpsertBuiltinResourceGroup(ctx, storage.ResourceGroupRow{ID: "default", Name: "default", Builtin: true, CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	acquire := func(version string) PluginPackageCandidate {
		t.Helper()
		if _, err := catalog.Refresh(ctx, source.ID); err != nil {
			t.Fatal(err)
		}
		candidate, err := catalog.ResolvePackage(ctx, source.ID, pluginID, version, currentRelease.packageDigest)
		if err != nil {
			t.Fatal(err)
		}
		return candidate
	}
	old := acquire("1.0.0")
	installOld := PluginInstallRequest{Package: old, ActorID: "admin", ConfirmedPermissions: []string{"http.inspect"}}
	installed, err := service.Install(ctx, installOld)
	if err != nil {
		t.Fatal(err)
	}
	setSigner(keyB)
	if err := service.revalidateInstalledPackageVariant(ctx, installed.ActivePackageIdentity, installed.ActivePackageDigest); !errors.Is(err, plugins.ErrOfficialPackageNotAuthorized) {
		t.Fatalf("old package remained eligible for runtime verification: %v", err)
	}
	if _, err := service.Enable(ctx, pluginID, "admin"); !errors.Is(err, plugins.ErrOfficialPackageNotAuthorized) {
		t.Fatalf("old package remained eligible for Enable: %v", err)
	}
	configure := PluginConfigureRequest{PluginID: pluginID, InstanceID: "rotation-instance", ResourceGroupID: "default", Targets: []string{"local"}, Config: json.RawMessage(`{"old":"preserved"}`), ActorID: "admin"}
	if _, err := service.Configure(ctx, configure); !errors.Is(err, plugins.ErrOfficialPackageNotAuthorized) {
		t.Fatalf("old package remained eligible for Configure: %v", err)
	}
	if detail, err := service.Detail(ctx, pluginID); err != nil || detail.Plugin.ActiveVersion != "1.0.0" {
		t.Fatalf("read-only details for installed old package: version=%q, err=%v", detail.Plugin.ActiveVersion, err)
	}
	packageRow, found, err := store.GetPluginPackageByIdentity(ctx, installed.ActivePackageIdentity)
	if err != nil || !found {
		t.Fatalf("old package row: found=%t, err=%v", found, err)
	}
	metadata, err := service.loadInstalledPackageMaintenanceMetadata(ctx, installed, packageRow)
	if err != nil || metadata.OfficialPolicyID() != "" {
		t.Fatalf("historical metadata acquired current policy authorization: %v", err)
	}
	incorrectSigner := packageRow
	incorrectSigner.SignaturePublicKey = lock.PostQuantumSigner.PublicKey
	if _, err := service.loadInstalledPackageMaintenanceMetadata(ctx, installed, incorrectSigner); err == nil || !strings.Contains(err.Error(), "differs from installed state") {
		t.Fatalf("historical metadata ignored mismatched installed signer: %v", err)
	}
	modifiedProjection := packageRow
	modifiedProjection.ConfigSchemaJSON = `{"type":"object","additionalProperties":false}`
	if _, err := service.loadInstalledPackageMaintenanceMetadata(ctx, installed, modifiedProjection); err == nil || !strings.Contains(err.Error(), "config schema differs") {
		t.Fatalf("historical metadata accepted a schema outside the signed projection: %v", err)
	}
	uninstall := PluginUninstallRequest{PluginID: pluginID, ActorID: "admin"}
	tampered := NewPluginServiceWithValidator(tamperedCleanupStore{store}, base, cacheRoot)
	if err := tampered.Uninstall(ctx, uninstall); err == nil || !strings.Contains(err.Error(), "cleanup policy differs") {
		t.Fatalf("uninstall used corrupted cleanup projection: %v", err)
	}
	if err := service.Uninstall(ctx, uninstall); err != nil {
		t.Fatalf("uninstall failed after withdrawing the installed signer's key: %v", err)
	}
	if _, found, err := store.GetInstalledPlugin(ctx, pluginID); err != nil || found {
		t.Fatalf("old installation survived uninstall: found=%t, err=%v", found, err)
	}
	setSigner(keyA)
	if _, err := service.Install(ctx, installOld); err != nil {
		t.Fatal(err)
	}
	instance, err := service.Configure(ctx, configure)
	if err != nil {
		t.Fatal(err)
	}
	installed, found, err = store.GetInstalledPlugin(ctx, pluginID)
	if err != nil || !found {
		t.Fatalf("installed plugin for configure completion: found=%t, err=%v", found, err)
	}
	if _, err := service.CompleteConfigure(ctx, PluginApplyResult{
		PluginID: pluginID, InstanceID: instance.ID, OperationID: instance.PendingOperationID, TargetRevision: installed.PendingRevision,
		TargetDigest: installed.PendingTargetDigest, ConfigVersion: instance.PendingVersion, ActorID: "admin", Applied: true,
	}); err != nil {
		t.Fatal(err)
	}
	setSigner(keyB)
	if _, err := service.Upgrade(ctx, PluginUpgradeRequest{PluginID: pluginID, Package: old, ActorID: "admin"}); !errors.Is(err, plugins.ErrOfficialPackageNotAuthorized) {
		t.Fatalf("old candidate remained eligible for Upgrade: %v", err)
	}
	currentRelease = releaseB
	upgrade := PluginUpgradeRequest{PluginID: pluginID, Package: acquire("2.0.0"), ActorID: "admin"}
	staged, err := service.UpgradeMutation(ctx, upgrade)
	if err != nil || staged.PendingTargetDigest != releaseB.packageDigest {
		t.Fatalf("upgrade from historical signer did not stage the current package: digest=%q, err=%v", staged.PendingTargetDigest, err)
	}
	if _, err := service.CompleteUpgrade(ctx, PluginApplyResult{
		PluginID: pluginID, OperationID: staged.PendingOperationID, TargetRevision: staged.PendingRevision,
		TargetDigest: staged.PendingTargetDigest, ActorID: "admin", Applied: true,
	}); err != nil {
		t.Fatal(err)
	}
	instance, found, err = store.GetPluginInstance(ctx, instance.ID)
	if err != nil || !found || instance.ConfigJSON != `{"new":"preserved"}` {
		t.Fatalf("current candidate's migration did not preserve configuration: config=%q, found=%t, err=%v", instance.ConfigJSON, found, err)
	}
	summary, err := service.UpgradeMutation(ctx, upgrade)
	if err != nil || summary.ActivePackageDigest != releaseB.packageDigest || summary.RollbackPackageDigest != "" {
		t.Fatalf("upgrade summary exposed retired rollback or hid the promoted package: %+v, err=%v", summary, err)
	}
	if _, err := service.Rollback(ctx, PluginRollbackRequest{PluginID: pluginID, ActorID: "admin"}); !errors.Is(err, plugins.ErrOfficialPackageNotAuthorized) {
		t.Fatalf("rollback restored an old signer: %v", err)
	}
}

type tamperedCleanupStore struct {
	*storage.GormStore
}

func (s tamperedCleanupStore) GetInstalledPlugin(ctx context.Context, id string) (storage.InstalledPluginRow, bool, error) {
	row, found, err := s.GormStore.GetInstalledPlugin(ctx, id)
	row.CleanupPolicyJSON = `{"instances":"retain"}`
	return row, found, err
}

type officialAcquisitionRelease struct {
	checkoutOID         string
	packageURL          string
	packageDigest       string
	blob                []byte
	market              []byte
	provenance          []byte
	provenanceSignature []byte
}

func makeOfficialAcquisitionRelease(t *testing.T, key *mldsa.PrivateKey, signer, version, sourceOID, checkoutOID string, sdkABIs []string) officialAcquisitionRelease {
	t.Helper()
	blob, packageDigest, wasm := officialAcquisitionBlob(t, key, signer, version)
	blobDigest := fmt.Sprintf("%x", sha256.Sum256(blob))
	packageURL := fmt.Sprintf("https://github.com/sakullla/sakullla-plugins/releases/download/official-%s/official.waf-%s-%s.nrepkg", sourceOID, version, blobDigest)
	transport := map[string]any{
		"id": "official.waf", "version": version, "package_sha256": packageDigest,
		"package_url": packageURL, "blob_sha256": blobDigest, "blob_size": len(blob), "blob_format": "tar+gzip-v1",
	}
	entry := maps.Clone(transport)
	entry["description"] = "Isolated Wasm policy fixture"
	entry["capabilities"] = []string{"http.request"}
	entry["compatibility"] = map[string]string{"host": "*", "agent": "*"}
	entry["runtime"], entry["abi"], entry["host_scope"], entry["policy_kind"] = "wasm-policy", pluginsdk.PolicyABIV1, "agent", "waf"
	entry["artifacts"] = []plugins.ArtifactIndex{{SHA256: fmt.Sprintf("%x", sha256.Sum256(wasm)), Size: int64(len(wasm))}}
	entry["signer_identity"] = signer
	market, err := yaml.Marshal(map[string]any{
		"schema_version": 2, "commit": sourceOID, "sdk_abi": strings.Join(sdkABIs, ","), "packages": []any{entry},
	})
	if err != nil {
		t.Fatal(err)
	}
	provenance := officialFixtureJSON(t, map[string]any{
		"schema_version": 2, "repository_commit": sourceOID, "market_sha256": fmt.Sprintf("%x", sha256.Sum256(market)),
		"sdk_repository_commit": strings.Repeat("3", 40), "sdk_descriptor_sha256": strings.Repeat("4", 64),
		"sdk_abis": sdkABIs, "signer_identity": signer, "packages": []any{transport},
	})
	return officialAcquisitionRelease{
		checkoutOID: checkoutOID, packageURL: packageURL, packageDigest: packageDigest, blob: blob, market: market, provenance: provenance,
		provenanceSignature: officialFixtureSignature(t, key, signer, pluginsdk.OfficialSignaturePurposeProvenance, sha256.Sum256(provenance)),
	}
}

func (release officialAcquisitionRelease) writeCheckout(t *testing.T, dest string) (string, error) {
	t.Helper()
	if err := os.Mkdir(dest, 0o755); err != nil {
		return "", err
	}
	writeOfficialFixture(t, filepath.Join(dest, plugins.MarketManifestFile), release.market)
	writeOfficialFixture(t, filepath.Join(dest, plugins.OfficialMarketProvenanceFile), release.provenance)
	writeOfficialFixture(t, filepath.Join(dest, plugins.OfficialMarketSignatureFile), release.provenanceSignature)
	return release.checkoutOID, nil
}

func officialAcquisitionBlob(t *testing.T, key *mldsa.PrivateKey, signer, version string) (blob []byte, digest string, wasm []byte) {
	t.Helper()
	encoded, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "plugin-sdk", "policy", "v1", "testdata", "compatible_guest.wasm.hex"))
	if err != nil {
		t.Fatal(err)
	}
	wasm, err = hex.DecodeString(strings.TrimSpace(string(encoded)))
	if err != nil {
		t.Fatal(err)
	}
	manifest := fmt.Sprintf(`schema_version: 1
id: official.waf
version: %s
name: WAF
compatibility: {host: "*", agent: "*"}
runtime: {kind: wasm-policy, abi: "nre:policy/v1", host_scope: agent, entry: artifacts/policy.wasm, policy_kind: waf}
artifacts:
  - {path: artifacts/policy.wasm, sha256: "%x", size: %d, mode: wasm}
extension_points: [http.request]
permissions: [http.inspect]
config_schema: config.schema.json
resource_budget: {timeout_ms: 2, memory_bytes: 1048576, concurrency: 8, input_bytes: 65536, output_bytes: 4096}
failure_policy: {on_error: fail-open, on_budget: fail-open, restart: never, core_fallback: preserve}
signature: {algorithm: ml-dsa-65, key_id: %s, file: signature.json}
cleanup: {instances: delete, config: delete, owned_data: delete, grants: delete, shared_refs: retain, audit_events: retain}
`, version, sha256.Sum256(wasm), len(wasm), signer)
	files := map[string][]byte{
		plugins.PackageManifestFile: []byte(manifest), plugins.ConfigSchemaFile: []byte(`{"type":"object"}`),
		"artifacts/policy.wasm": wasm, "NOTICE": []byte("Isolated test fixture"), "sbom.spdx.json": []byte("{}"),
	}
	if version == "2.0.0" {
		files[plugins.PackageManifestFile] = []byte(manifest + "migrations:\n  - {from: 1.0.0, to: 2.0.0, file: migrations/config.json}\n")
		files[plugins.ConfigSchemaFile] = []byte(`{"type":"object","required":["new"],"properties":{"new":{"type":"string"}},"additionalProperties":false}`)
		files["migrations/config.json"] = []byte(`{"operations":[{"op":"rename","from":"/old","path":"/new"}]}`)
	}
	records := make([]any, 0, len(files))
	hash := sha256.New()
	writeRecord := func(name string) {
		data := files[name]
		fileDigest := fmt.Sprintf("%x", sha256.Sum256(data))
		fmt.Fprintf(hash, "%s\x00%s\x00%d\x00%s\n", name, "0644", len(data), fileDigest)
		records = append(records, map[string]any{"path": name, "mode": "0644", "size": len(data), "sha256": fileDigest})
	}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		writeRecord(name)
	}
	payload := [32]byte(hash.Sum(nil))
	files[plugins.OfficialPackageFilesFile] = officialFixtureJSON(t, map[string]any{"schema_version": 1, "payload_sha256": hex.EncodeToString(payload[:]), "files": records})
	files[plugins.OfficialPackageSignatureFile] = officialFixtureSignature(t, key, signer, pluginsdk.OfficialSignaturePurposePackage, payload)
	hash.Reset()
	var buffer bytes.Buffer
	compressed := gzip.NewWriter(&buffer)
	archive := tar.NewWriter(compressed)
	for _, name := range slices.Sorted(maps.Keys(files)) {
		writeRecord(name)
		data := files[name]
		if err := archive.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(data)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := archive.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	if err := compressed.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes(), hex.EncodeToString(hash.Sum(nil)), wasm
}

func officialFixtureSignature(t *testing.T, key *mldsa.PrivateKey, signer, purpose string, digest [32]byte) []byte {
	t.Helper()
	message, options, err := pluginsdk.OfficialSignatureV2Input(signer, purpose, digest)
	if err != nil {
		t.Fatal(err)
	}
	signature, err := key.Sign(nil, message, options)
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := pluginsdk.NewOfficialSignatureV2(signer, purpose, digest, signature)
	if err != nil {
		t.Fatal(err)
	}
	return officialFixtureJSON(t, envelope)
}

func officialFixtureJSON(t *testing.T, value any) []byte {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func writeOfficialFixture(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

type officialTestFetcher func(context.Context, marketplace.Source, string) (string, error)

func (fetch officialTestFetcher) Fetch(ctx context.Context, source marketplace.Source, dest string) (string, error) {
	return fetch(ctx, source, dest)
}

type officialTestTransport func(*http.Request) (*http.Response, error)

func (transport officialTestTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return transport(req)
}
