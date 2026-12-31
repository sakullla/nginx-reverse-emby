package storage

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func TestEnsureGenerationArtifactFileFromPathStreamingAndValidation(t *testing.T) {
	dataRoot := t.TempDir()
	payload := bytes.Repeat([]byte("nre-runtime-binary-chunk-"), 2048)
	sum := sha256.Sum256(payload)
	digest := hex.EncodeToString(sum[:])

	sourcePath := filepath.Join(t.TempDir(), "plugin.bin")
	if err := os.WriteFile(sourcePath, payload, 0o600); err != nil {
		t.Fatal(err)
	}

	verified := make(map[string]struct{})
	rel, err := ensureGenerationArtifactFileFromPath(dataRoot, digest, sourcePath, int64(len(payload)), verified)
	if err != nil {
		t.Fatalf("initial streaming copy failed: %v", err)
	}
	if _, ok := verified[digest]; !ok {
		t.Fatalf("expected digest %q to be recorded as verified", digest)
	}
	destPath, err := generationArtifactFilePath(dataRoot, rel, digest)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(destPath)
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("external artifact bytes mismatch: len=%d err=%v", len(got), err)
	}

	// Second call within same transaction reuses verifiedExternal even if source is removed.
	if err := os.Remove(sourcePath); err != nil {
		t.Fatal(err)
	}
	if rel2, err := ensureGenerationArtifactFileFromPath(dataRoot, digest, sourcePath, int64(len(payload)), verified); err != nil || rel2 != rel {
		t.Fatalf("cached external artifact reuse failed: rel=%q err=%v", rel2, err)
	}

	// A fresh transaction (empty verified map) detects same-size corruption on disk.
	corrupted := append([]byte(nil), payload...)
	corrupted[0] ^= 0xff
	if err := os.WriteFile(destPath, corrupted, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ensureGenerationArtifactFileFromPath(dataRoot, digest, sourcePath, int64(len(payload)), map[string]struct{}{}); err == nil {
		t.Fatal("expected corrupted external artifact to be rejected on fresh transaction")
	}

	// Remove corrupted external file and ensure source digest mismatch is rejected without leaving temp files.
	if err := os.Remove(destPath); err != nil {
		t.Fatal(err)
	}
	badSource := filepath.Join(t.TempDir(), "bad-plugin.bin")
	if err := os.WriteFile(badSource, corrupted, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ensureGenerationArtifactFileFromPath(dataRoot, digest, badSource, int64(len(payload)), map[string]struct{}{}); err == nil {
		t.Fatal("expected mismatched source digest to be rejected")
	}
	if _, err := os.Stat(destPath); !os.IsNotExist(err) {
		t.Fatalf("destPath should not exist after rejected copy: err=%v", err)
	}
}
