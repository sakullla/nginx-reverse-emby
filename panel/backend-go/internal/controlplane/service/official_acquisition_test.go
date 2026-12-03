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
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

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
	blob, packageDigest, wasm := officialAcquisitionBlob(t, key, signer)
	sourceOID := strings.Repeat("1", 40)
	checkoutOID := strings.Repeat("2", 40)
	blobDigest := fmt.Sprintf("%x", sha256.Sum256(blob))
	packageURL := fmt.Sprintf("https://github.com/sakullla/sakullla-plugins/releases/download/official-%s/official.waf-1.0.0-%s.nrepkg", sourceOID, blobDigest)
	transport := map[string]any{
		"id": "official.waf", "version": "1.0.0", "package_sha256": packageDigest,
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
		"schema_version": 2, "commit": sourceOID, "sdk_abi": strings.Join(lock.SDKABIs, ","), "packages": []any{entry},
	})
	if err != nil {
		t.Fatal(err)
	}
	provenance := officialFixtureJSON(t, map[string]any{
		"schema_version": 2, "repository_commit": sourceOID, "market_sha256": fmt.Sprintf("%x", sha256.Sum256(market)),
		"sdk_repository_commit": strings.Repeat("3", 40), "sdk_descriptor_sha256": strings.Repeat("4", 64),
		"sdk_abis": lock.SDKABIs, "signer_identity": signer, "packages": []any{transport},
	})
	provenanceSignature := officialFixtureSignature(t, key, signer, pluginsdk.OfficialSignaturePurposeProvenance, sha256.Sum256(provenance))
	checkout := officialTestFetcher(func(_ context.Context, _ marketplace.Source, dest string) (string, error) {
		if err := os.Mkdir(dest, 0o755); err != nil {
			return "", err
		}
		writeOfficialFixture(t, filepath.Join(dest, plugins.MarketManifestFile), market)
		writeOfficialFixture(t, filepath.Join(dest, plugins.OfficialMarketProvenanceFile), provenance)
		writeOfficialFixture(t, filepath.Join(dest, plugins.OfficialMarketSignatureFile), provenanceSignature)
		return checkoutOID, nil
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
	responseBlob := bytes.Clone(blob)
	defaultTransport := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = defaultTransport })
	http.DefaultTransport = officialTestTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() != packageURL {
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
	provenanceSignature[0] ^= 1
	if _, err := marketService.Refresh(t.Context(), source.ID); err == nil {
		t.Fatal("invalid provenance signature promoted")
	}
	provenanceSignature[0] ^= 1
	preserved, found, err := store.CurrentSnapshot(t.Context(), source.ID)
	if err != nil || !found || preserved.ID != snapshot.ID {
		t.Fatalf("failed refresh replaced the successful snapshot: snapshot=%q, found=%t, err=%v", preserved.ID, found, err)
	}
	source.CurrentSnapshot, source.CurrentResolvedOID = snapshot.ID, snapshot.Commit
	selected := snapshot.Entries[0]
	resolve := func(catalog *MarketplaceService) (PluginPackageCandidate, error) {
		return catalog.ResolvePackage(t.Context(), source.ID, selected.ID, selected.Version, packageDigest)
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
	wantPath, err := marketplace.SignerCachePath(cacheRoot, packageDigest, trust.Fingerprint)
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

func officialAcquisitionBlob(t *testing.T, key *mldsa.PrivateKey, signer string) (blob []byte, digest string, wasm []byte) {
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
version: 1.0.0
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
`, sha256.Sum256(wasm), len(wasm), signer)
	files := map[string][]byte{
		plugins.PackageManifestFile: []byte(manifest), plugins.ConfigSchemaFile: []byte(`{"type":"object"}`),
		"artifacts/policy.wasm": wasm, "NOTICE": []byte("Isolated test fixture"), "sbom.spdx.json": []byte("{}"),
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
