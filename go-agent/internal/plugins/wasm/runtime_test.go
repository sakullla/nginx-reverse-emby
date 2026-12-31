//go:build !integration

package wasm

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"testing"

	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
	"github.com/sakullla/nginx-reverse-emby/plugin-sdk/go/compatfixture"
)

var testWASMHeader = []byte{0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00}

func TestWASMRejectsForbiddenCapabilitiesAndMemory(t *testing.T) {
	fixture := compatfixture.PolicyV1GuestWASM()
	withStart := append(append([]byte(nil), fixture...), 8, 1, 0)
	if err := pluginsdk.ValidatePolicyV1WASM(withStart, 16*int64(pluginsdk.WASMPageSizeBytes)); err == nil {
		t.Fatal("accepted a WebAssembly start section")
	}
	importedMemory := append(append([]byte(nil), testWASMHeader...), 2, 8, 1, 1, 'x', 1, 'm', 2, 0, 1)
	if err := pluginsdk.ValidatePolicyV1WASM(importedMemory, 16*int64(pluginsdk.WASMPageSizeBytes)); err == nil {
		t.Fatal("accepted an imported memory")
	}

	forbiddenImport := bytes.ReplaceAll(fixture, []byte(pluginsdk.PolicyHostModule), []byte("wasi_snapshot"))
	if bytes.Equal(forbiddenImport, fixture) {
		t.Fatal("canonical fixture host module was not found")
	}
	digest := sha256.Sum256(forbiddenImport)
	artifact, err := AcceptVerifiedArtifact(forbiddenImport, hex.EncodeToString(digest[:]), true)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	runtime, err := NewRuntime(ctx, RuntimeOptions{MaxMemoryPages: 16})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = runtime.Close(context.Background()) })
	if _, err := runtime.CompileGeneration(ctx, artifact, GenerationConfig{
		ID: "wasi-generation", InitRequest: compatfixture.CanonicalPolicyV1InitRequest(),
		Budget: Budget{MaxMemoryPages: 16},
	}); !IsCode(err, ErrorIncompatibleABI) {
		t.Fatalf("forbidden import error=%v, want incompatible ABI", err)
	}
	if _, err := runtime.CompileGeneration(ctx, verifiedFixture(t), GenerationConfig{
		ID: "memory-generation", InitRequest: compatfixture.CanonicalPolicyV1InitRequest(),
		Budget: Budget{MaxMemoryPages: 8},
	}); !IsCode(err, ErrorIncompatibleABI) {
		t.Fatalf("memory maximum error=%v, want incompatible ABI", err)
	}
}

func verifiedFixture(t *testing.T) VerifiedArtifact {
	t.Helper()
	return verifiedArtifactFromBytes(t, compatfixture.PolicyV1GuestWASM())
}

func verifiedArtifactFromBytes(t *testing.T, wasmBytes []byte) VerifiedArtifact {
	t.Helper()
	digest := sha256.Sum256(wasmBytes)
	artifact, err := AcceptVerifiedArtifact(wasmBytes, hex.EncodeToString(digest[:]), true)
	if err != nil {
		t.Fatal(err)
	}
	return artifact
}
