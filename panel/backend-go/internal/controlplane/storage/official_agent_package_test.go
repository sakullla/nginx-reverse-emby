//go:build !fast && !integration

package storage

import (
	"crypto/mldsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/marketplace"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/plugins"
	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
	"go.yaml.in/yaml/v4"
)

func TestOfficialAgentRevisionRevalidatesPolicyAndPreservesIssuedArtifacts(t *testing.T) {
	for _, runtimeKind := range []string{pluginsdk.RuntimeWASMPolicy, pluginsdk.RuntimeRPCService} {
		t.Run(runtimeKind, func(t *testing.T) {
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
			artifact := seedOfficialAgentPackage(t, store, lock, key, runtimeKind, now)
			input := AgentSnapshotInput{Platform: platform, DesiredRevision: 9}
			snapshot, err := store.LoadAgentIntentSnapshot(t.Context(), "edge", input)
			if err != nil {
				t.Fatal(err)
			}
			if runtimeKind == pluginsdk.RuntimeWASMPolicy && (len(snapshot.PluginPolicies) != 1 || len(snapshot.PluginPolicies[0].Stages) != 1) {
				t.Fatalf("authorized policy did not project: %+v", snapshot.PluginPolicies)
			}
			if runtimeKind == pluginsdk.RuntimeRPCService && len(snapshot.PluginGenerations) != 1 {
				t.Fatalf("authorized RPC generation did not project: %+v", snapshot.PluginGenerations)
			}
			payload := officialAgentFixtureJSON(t, snapshot)
			digest := fmt.Sprintf("%x", sha256.Sum256(payload))
			issued, err := store.EnsureAgentHeartbeatRevision(t.Context(), "edge", snapshot, payload, digest, now)
			if err != nil {
				t.Fatalf("publish authorized revision: %v", err)
			}
			replacement, err := mldsa.GenerateKey(mldsa.MLDSA65())
			if err != nil {
				t.Fatal(err)
			}
			// Reusing the signer ID still changes its authorization.
			writeAgentOfficialPolicy(t, lockPath, replacement)
			newProjection, err := store.LoadAgentIntentSnapshot(t.Context(), "edge", input)
			if err != nil || len(newProjection.PluginPolicies) != 0 || len(newProjection.PluginGenerations) != 0 {
				t.Fatalf("retired package remained in Agent projection: policies=%d, generations=%d, err=%v", len(newProjection.PluginPolicies), len(newProjection.PluginGenerations), err)
			}
			heartbeat, err := store.LoadAgentHeartbeatSnapshot(t.Context(), "edge", nil)
			if err != nil || heartbeat.Snapshot.Revision != issued.Revision {
				t.Fatalf("heartbeat lost the durable revision pointer: revision=%d, err=%v", heartbeat.Snapshot.Revision, err)
			}
			stale := snapshot
			stale.Revision++
			if _, _, err := store.BuildAgentRevisionPolicyArtifacts(t.Context(), "edge", stale.Revision, stale, now); !errors.Is(err, plugins.ErrOfficialPackageNotAuthorized) {
				t.Fatalf("stale projection published under new policy: %v", err)
			}
			newPayload := officialAgentFixtureJSON(t, stale)
			newDigest := fmt.Sprintf("%x", sha256.Sum256(newPayload))
			if _, err := store.EnsureAgentHeartbeatRevision(t.Context(), "edge", stale, newPayload, newDigest, now); !errors.Is(err, plugins.ErrOfficialPackageNotAuthorized) {
				t.Fatalf("new heartbeat revision bypassed publication policy: %v", err)
			}
			retry, err := store.EnsureAgentHeartbeatRevision(t.Context(), "edge", snapshot, payload, digest, now)
			if err != nil || retry.SnapshotDigest != issued.SnapshotDigest {
				t.Fatalf("immutable retry changed: digest=%q, err=%v", retry.SnapshotDigest, err)
			}
			role := revisionPolicyArtifactRole(artifact.ID)
			if runtimeKind == pluginsdk.RuntimeRPCService {
				role = revisionRuntimeArtifactRole(artifact.ID)
			}
			if err := store.db.Where("agent_id = ? AND revision = ? AND role = ?", "edge", issued.Revision, role).Delete(&AgentRevisionArtifactRow{}).Error; err != nil {
				t.Fatal(err)
			}
			if _, err := store.EnsureAgentHeartbeatRevision(t.Context(), "edge", snapshot, payload, digest, now); err != nil {
				t.Fatalf("repair of an already issued artifact changed its trust policy: %v", err)
			}
			resolved, found, err := store.ResolveAgentRevisionPolicyArtifact(t.Context(), "edge", issued.Revision, issued.SnapshotDigest, artifact.ID)
			if err != nil || !found || fmt.Sprintf("%x", sha256.Sum256(resolved.Payload)) != artifact.SHA256 {
				t.Fatalf("issued artifact changed: found=%v, err=%v", found, err)
			}
		})
	}
}

func writeAgentOfficialPolicy(t *testing.T, path string, key *mldsa.PrivateKey) marketplace.OfficialMarketLock {
	t.Helper()
	source := marketplace.OfficialSource()
	lock := marketplace.OfficialMarketLock{
		SchemaVersion: 1, Repository: source.URL, RefKind: source.RefKind, RefName: source.RefName,
		SDKABIs: []string{pluginsdk.PolicyABIV1, pluginsdk.RPCABIV1}, SignatureKeyID: plugins.OfficialSignatureKeyID,
		PostQuantumSigner: &marketplace.OfficialMarketSigner{
			KeyID: "official-agent-revision-fixture", PublicKey: base64.StdEncoding.EncodeToString(key.Public().(*mldsa.PublicKey).Bytes()),
		},
	}
	data, err := yaml.Marshal(lock)
	if err != nil {
		t.Fatal(err)
	}
	writeAgentOfficialFixture(t, path, data)
	return lock
}

func seedOfficialAgentPackage(t *testing.T, store *GormStore, lock marketplace.OfficialMarketLock, key *mldsa.PrivateKey, runtimeKind string, now time.Time) PluginArtifactRow {
	t.Helper()
	const pluginID = "official.agent-fixture"
	const version = "1.0.0"
	wasm := runtimeKind == pluginsdk.RuntimeWASMPolicy
	artifact, payload := officialAgentFixtureArtifact(t, wasm)
	manifest := plugins.Manifest{
		SchemaVersion: 1, ID: pluginID, Version: version, Name: "Official Agent fixture",
		Compatibility: plugins.Compatibility{Host: "*", Agent: "*"},
		Runtime:       plugins.Runtime{Kind: runtimeKind, ABI: pluginsdk.PolicyABIV1, HostScope: "agent", Entry: artifact.Path, PolicyKind: "waf"},
		Artifacts:     []plugins.Artifact{artifact}, ExtensionPoints: []string{"http.request"},
		Permissions: []plugins.Permission{{Name: "http.inspect"}}, ConfigSchema: plugins.ConfigSchemaFile,
		ResourceBudget: plugins.ResourceBudget{TimeoutMS: 2, MemoryBytes: 1048576, Concurrency: 8, InputBytes: 65536, OutputBytes: 4096},
		FailurePolicy:  plugins.FailurePolicy{OnError: "fail-open", OnBudget: "fail-open", Restart: "never", CoreFallback: "preserve"},
		Signature:      plugins.Signature{Algorithm: pluginsdk.OfficialSignatureAlgorithmV2, KeyID: lock.PostQuantumSigner.KeyID, File: plugins.OfficialPackageSignatureFile},
		Cleanup:        pluginsdk.CleanupPolicy{Instances: "delete", Config: "delete", OwnedData: "delete", Grants: "delete", SharedRefs: "retain", AuditEvents: "retain"},
	}
	if !wasm {
		manifest.Runtime.ABI, manifest.Runtime.PolicyKind = pluginsdk.RPCABIV1, ""
		manifest.Runtime.Entry = "plugin"
		manifest.ExtensionPoints = []string{"dns.provider"}
		manifest.Permissions = []plugins.Permission{{Name: "dns.manage"}}
		manifest.ResourceBudget.TimeoutMS, manifest.ResourceBudget.CPUMillis = 2000, 100
		manifest.FailurePolicy.OnError, manifest.FailurePolicy.OnBudget = "fail-closed", "fail-closed"
	}
	manifestData, err := yaml.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{
		plugins.PackageManifestFile: manifestData, plugins.ConfigSchemaFile: []byte(`{"type":"object"}`),
		artifact.Path: payload, "NOTICE": []byte("Isolated Agent fixture"), "sbom.spdx.json": []byte("{}"),
	}
	modes := map[string]string{}
	if !wasm {
		modes[artifact.Path] = "0755"
	}
	payloadDigest, records := officialAgentFixtureRecords(files, modes)
	files[plugins.OfficialPackageFilesFile] = officialAgentFixtureJSON(t, map[string]any{
		"schema_version": 1, "payload_sha256": hex.EncodeToString(payloadDigest[:]), "files": records,
	})
	message, options, err := pluginsdk.OfficialSignatureV2Input(lock.PostQuantumSigner.KeyID, pluginsdk.OfficialSignaturePurposePackage, payloadDigest)
	if err != nil {
		t.Fatal(err)
	}
	signature, err := key.Sign(nil, message, options)
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := pluginsdk.NewOfficialSignatureV2(lock.PostQuantumSigner.KeyID, pluginsdk.OfficialSignaturePurposePackage, payloadDigest, signature)
	if err != nil {
		t.Fatal(err)
	}
	files[plugins.OfficialPackageSignatureFile] = officialAgentFixtureJSON(t, envelope)
	packageDigest, _ := officialAgentFixtureRecords(files, modes)
	digest := hex.EncodeToString(packageDigest[:])
	staging := t.TempDir()
	for name, data := range files {
		writeAgentOfficialFixture(t, filepath.Join(staging, filepath.FromSlash(name)), data)
	}
	base := plugins.NewValidator(plugins.ValidatorOptions{})
	validator, err := lock.Validator(base)
	if err != nil {
		t.Fatal(err)
	}
	trust, err := lock.SignatureTrust(lock.PostQuantumSigner.KeyID)
	if err != nil {
		t.Fatal(err)
	}
	verified, err := validator.ValidatePackage(staging, plugins.PackageExpectation{ID: pluginID, Version: version, SHA256: digest, SignatureKeyID: trust.KeyID})
	if err != nil {
		t.Fatal(err)
	}
	cacheRoot := filepath.Join(store.dataRoot, "plugins", "packages")
	cachePath, err := marketplace.ImportVerifiedPackage(cacheRoot, verified, validator, trust)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = marketplace.DiscardVerifiedCacheRoot(cacheRoot) })
	source := marketplace.OfficialSource()
	catalog := officialStoreSnapshot(store.dataRoot, source, "snapshot_agent_fixture", "a", trust, trust, version, "b")
	catalog.Entries[0].ID, catalog.Entries[0].PackageSHA256 = pluginID, digest
	if err := store.PromoteSnapshot(t.Context(), source, catalog); err != nil {
		t.Fatal(err)
	}
	pkg := PluginPackageRow{
		Digest: digest, PluginID: pluginID, Version: version, CachePath: cachePath,
		SourceID: source.ID, SourceKind: source.Kind, SignaturePublicKey: trust.PublicKey, SignatureFingerprint: trust.Fingerprint,
		ManifestJSON: string(officialAgentFixtureJSON(t, verified.Manifest)), ConfigSchemaJSON: string(officialAgentFixtureJSON(t, verified.ConfigSchema)), VerifiedAt: now,
	}
	pkg, artifacts, err := ProjectPluginPackage(pkg, verified.Manifest)
	if err != nil {
		t.Fatal(err)
	}
	installed := InstalledPluginRow{
		PluginID: pluginID, ActivePackageDigest: pkg.Digest, ActivePackageIdentity: pkg.Identity,
		RuntimeKind: pkg.RuntimeKind, RuntimeABI: pkg.RuntimeABI, HostScope: pkg.HostScope,
		ActiveSourceID: source.ID, ActiveSourceKind: source.Kind,
		ActiveSignatureKeyID: trust.KeyID, ActiveSignaturePublicKey: trust.PublicKey, ActiveSignatureFingerprint: trust.Fingerprint,
		DesiredLifecycle: "enabled", CurrentLifecycle: "active", LastOperationID: "fixture-install",
		CleanupPolicyJSON: string(officialAgentFixtureJSON(t, verified.Manifest.Cleanup)), InstalledAt: now, UpdatedAt: now,
	}
	instance := PluginInstanceRow{
		ID: "agent-fixture", PluginID: pluginID, ResourceGroupID: "default", ConfigVersion: 1,
		ConfigJSON: "{}", TargetJSON: `["edge"]`, PolicyChainsJSON: `["agent-fixture"]`,
		DesiredEnabled: true, UpdatedAt: now,
	}
	for _, row := range []any{&pkg, &artifacts[0], &installed, &instance} {
		if err := store.db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	return artifacts[0]
}

func officialAgentFixtureArtifact(t *testing.T, wasm bool) (plugins.Artifact, []byte) {
	t.Helper()
	artifact := plugins.Artifact{Path: "artifacts/policy.wasm", Mode: "wasm"}
	var payload []byte
	var err error
	if wasm {
		path := filepath.Join("..", "..", "..", "..", "..", "plugin-sdk", "policy", "v1", "testdata", "compatible_guest.wasm.hex")
		encoded, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		payload, err = hex.DecodeString(strings.TrimSpace(string(encoded)))
		if err != nil {
			t.Fatal(err)
		}
	} else {
		native := []string{"/bin/true", "/usr/bin/true"}
		name := "plugin"
		if runtime.GOOS == "windows" {
			native = []string{filepath.Join(os.Getenv("SystemRoot"), "System32", "where.exe")}
			name += ".exe"
		}
		for _, path := range native {
			payload, err = os.ReadFile(path)
			if err == nil {
				break
			}
		}
		if err != nil {
			self, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			payload, err = os.ReadFile(self)
			if err != nil {
				t.Fatal(err)
			}
		}
		artifact.Path, artifact.Mode = "artifacts/"+runtime.GOOS+"-"+runtime.GOARCH+"/"+name, "executable"
		artifact.GOOS, artifact.GOARCH = runtime.GOOS, runtime.GOARCH
	}
	artifact.SHA256, artifact.Size = fmt.Sprintf("%x", sha256.Sum256(payload)), int64(len(payload))
	return artifact, payload
}

func officialAgentFixtureRecords(files map[string][]byte, modes map[string]string) ([32]byte, []any) {
	hasher := sha256.New()
	records := make([]any, 0, len(files))
	for _, name := range slices.Sorted(maps.Keys(files)) {
		data := files[name]
		mode := modes[name]
		if mode == "" {
			mode = "0644"
		}
		digest := fmt.Sprintf("%x", sha256.Sum256(data))
		fmt.Fprintf(hasher, "%s\x00%s\x00%d\x00%s\n", name, mode, len(data), digest)
		records = append(records, map[string]any{"path": name, "mode": mode, "size": len(data), "sha256": digest})
	}
	return [32]byte(hasher.Sum(nil)), records
}

func officialAgentFixtureJSON(t *testing.T, value any) []byte {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func writeAgentOfficialFixture(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}
