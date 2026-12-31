package embeddedassets

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestEmbeddedOfficialMarketLockMatchesRepositoryRoot(t *testing.T) {
	embeddedData, err := ReadOfficialMarketLock()
	if err != nil {
		t.Fatalf("ReadOfficialMarketLock() error = %v", err)
	}
	if len(bytes.TrimSpace(embeddedData)) == 0 {
		t.Fatal("embedded official-market.lock is empty")
	}

	_, filePath, _, ok := runtime.Caller(0)
	if !ok {
		t.Skip("runtime.Caller unavailable")
	}
	repoRoot := filepath.Clean(filepath.Join(filepath.Dir(filePath), "..", "..", "..", "..", ".."))
	repoLock, err := os.ReadFile(filepath.Join(repoRoot, "official-market.lock"))
	if err != nil {
		t.Fatalf("read repo official-market.lock: %v", err)
	}
	norm := func(b []byte) []byte {
		return bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))
	}
	if !bytes.Equal(norm(embeddedData), norm(repoLock)) {
		t.Fatal("embedded official-market.lock drifted from repository root official-market.lock")
	}
}
