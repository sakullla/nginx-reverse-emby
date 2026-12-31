//go:build !integration

package plugins

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDeclarativeUIProjectionRejectsExecutableMarkupAndWriteOnlyMismatch(t *testing.T) {
	schema := map[string]any{"type": "object", "properties": map[string]any{"name": map[string]any{"type": "string"}, "token": map[string]any{"type": "string", "writeOnly": true}}}
	valid := map[string]any{
		"schema_version": 1, "title": "Plugin settings",
		"components": []any{
			map[string]any{"type": "text", "id": "name", "label": "Name", "binding": "/name"},
			map[string]any{"type": "secret", "id": "token", "label": "Token", "binding": "/token"},
		},
		"actions": []any{map[string]any{"type": "submit", "id": "save", "label": "Save"}},
	}
	data, err := json.Marshal(valid)
	if err != nil {
		t.Fatal(err)
	}
	if document, err := ProjectDeclarativeUI(data, schema, nil); err != nil || len(document.Components) != 2 {
		t.Fatalf("valid=%+v err=%v", document, err)
	}
	valid["title"] = "<script>run()</script>"
	bad, err := json.Marshal(valid)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ProjectDeclarativeUI(bad, schema, nil); err == nil {
		t.Fatal("executable markup accepted")
	}

	mismatch := map[string]any{
		"schema_version": 1, "title": "Plugin settings",
		"components": []any{map[string]any{"type": "text", "id": "token", "label": "Token", "binding": "/token"}},
		"actions":    []any{map[string]any{"type": "submit", "id": "save", "label": "Save"}},
	}
	mismatchData, err := json.Marshal(mismatch)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ProjectDeclarativeUI(mismatchData, schema, nil); err == nil || !strings.Contains(err.Error(), "writeOnly") {
		t.Fatalf("writeOnly mismatch error = %v", err)
	}

	unbound := map[string]any{
		"schema_version": 1, "title": "Plugin settings",
		"components": []any{map[string]any{"type": "text", "id": "missing", "label": "Missing", "binding": "/missing"}},
		"actions":    []any{map[string]any{"type": "submit", "id": "save", "label": "Save"}},
	}
	unboundData, err := json.Marshal(unbound)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ProjectDeclarativeUI(unboundData, schema, nil); err == nil {
		t.Fatal("undeclared binding accepted")
	}

	dynamic := map[string]any{
		"schema_version": 1, "title": "Plugin settings",
		"components": []any{map[string]any{"type": "text", "id": "name", "label": "Name", "binding": "/name"}},
		"actions": []any{map[string]any{
			"type": "dynamic", "id": "refresh", "label": "Refresh",
			"capability": "policy.atomic-state", "target_kind": "agent",
		}},
	}
	dynamicData, err := json.Marshal(dynamic)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ProjectDeclarativeUI(dynamicData, schema, nil); err == nil || !strings.Contains(err.Error(), "ui.dynamic-actions") {
		t.Fatalf("missing dynamic-actions error = %v", err)
	}
}

func newSignedWASMPackage(t *testing.T, extraManifest string) string {
	t.Helper()
	root := t.TempDir()
	writeOwnerFile(t, root, PackageManifestFile, validOwnerManifestYAML()+extraManifest)
	writeOwnerFile(t, root, ConfigSchemaFile, `{"type":"object","properties":{"mode":{"type":"string"}},"additionalProperties":false}`)
	writeOwnerBytes(t, root, "artifacts/policy.wasm", ownerWASMArtifact())
	refreshOwnerPackage(t, root)
	return root
}

func validOwnerManifestYAML() string {
	artifact := ownerWASMArtifact()
	digest := sha256.Sum256(artifact)
	return fmt.Sprintf(`schema_version: 1
id: official.waf
version: 1.0.0
name: WAF
compatibility:
  host: ">=1.0.0 <2.0.0"
  agent: ">=1.0.0 <2.0.0"
runtime:
  kind: wasm-policy
  abi: nre:policy/v1
  host_scope: agent
  entry: artifacts/policy.wasm
  policy_kind: waf
artifacts:
  - path: artifacts/policy.wasm
    sha256: %x
    size: %d
    mode: wasm
extension_points: [http.request]
permissions: [http.inspect]
config_schema: config.schema.json
resource_budget:
  timeout_ms: 2
  memory_bytes: 1048576
  concurrency: 8
  input_bytes: 65536
  output_bytes: 4096
failure_policy:
  on_error: fail-open
  on_budget: fail-open
  restart: never
  core_fallback: preserve
signature:
  algorithm: ed25519
  key_id: test-fixture
  file: package.sig
cleanup:
  instances: delete
  config: delete
  owned_data: delete
  grants: delete
  shared_refs: retain
  audit_events: retain
`, digest, len(artifact))
}

func refreshOwnerPackage(t *testing.T, root string) {
	t.Helper()
	digest, err := ComputePackageDigest(root)
	if err != nil {
		t.Fatal(err)
	}
	writeOwnerFile(t, root, PackageDigestFile, digest+"\n")
	writeOwnerFile(t, root, PackageSignatureFile, base64.StdEncoding.EncodeToString(ed25519.Sign(ownerSigningKey(), []byte(digest)))+"\n")
}

func newOwnerValidator() *Validator {
	return NewValidator(ValidatorOptions{TrustedSigners: map[string]ed25519.PublicKey{"test-fixture": ownerSigningKey().Public().(ed25519.PublicKey)}})
}

func ownerSigningKey() ed25519.PrivateKey {
	seed := sha256.Sum256([]byte("nre-validator-test-fixture"))
	return ed25519.NewKeyFromSeed(seed[:])
}

func ownerWASMArtifact() []byte {
	name := filepath.Join("..", "..", "..", "..", "..", "plugin-sdk", "policy", "v1", "testdata", "compatible_guest.wasm.hex")
	encoded, err := os.ReadFile(name)
	if err != nil {
		panic(err)
	}
	artifact, err := hex.DecodeString(strings.TrimSpace(string(encoded)))
	if err != nil {
		panic(err)
	}
	return artifact
}

func writeOwnerFile(t *testing.T, root, name, value string) {
	t.Helper()
	writeOwnerBytes(t, root, name, []byte(value))
}

func writeOwnerBytes(t *testing.T, root, name string, value []byte) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, value, 0o644); err != nil {
		t.Fatal(err)
	}
}
