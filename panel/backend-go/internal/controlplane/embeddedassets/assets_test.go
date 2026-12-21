package embeddedassets

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"testing/fstest"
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

func TestWithBundleForTestFrontendAndScripts(t *testing.T) {
	mock := fstest.MapFS{
		"frontend/index.html":            &fstest.MapFile{Data: []byte("<html><head></head><body>ok</body></html>")},
		"frontend/assets/app-12345678.js": &fstest.MapFile{Data: []byte("console.log('ok')")},
		"scripts/join-agent.ps1":         &fstest.MapFile{Data: []byte("$DefaultMasterUrl = '__DEFAULT_MASTER_URL__'")},
		"scripts/.gitkeep":               &fstest.MapFile{Data: []byte("")},
		"official-market.lock":           &fstest.MapFile{Data: []byte("schema_version: 1\n")},
	}
	restore := WithBundleForTest(mock)
	defer restore()

	fsys, ok := FrontendFS()
	if !ok || fsys == nil {
		t.Fatal("FrontendFS() returned false for populated mock bundle")
	}
	if _, err := fs.Stat(fsys, "index.html"); err != nil {
		t.Fatalf("index.html stat error = %v", err)
	}
	data, err := ReadScript("join-agent.ps1")
	if err != nil || len(data) == 0 {
		t.Fatalf("ReadScript(join-agent.ps1) = %q, err=%v", string(data), err)
	}
	for _, rejected := range []string{"", ".gitkeep", "../official-market.lock", "sub/join-agent.ps1", `sub\join-agent.ps1`} {
		if _, err := ReadScript(rejected); err == nil {
			t.Fatalf("ReadScript(%q) unexpectedly succeeded", rejected)
		}
	}
	if !HasDotSegment(".gitkeep") || !HasDotSegment("a/.hidden/file") || HasDotSegment("assets/app.js") {
		t.Fatal("HasDotSegment returned unexpected result")
	}
}

func TestFrontendFSReturnsFalseWhenOnlyPlaceholderExists(t *testing.T) {
	mock := fstest.MapFS{
		"frontend/.gitkeep": &fstest.MapFile{Data: []byte("")},
	}
	restore := WithBundleForTest(mock)
	defer restore()

	if fsys, ok := FrontendFS(); ok || fsys != nil {
		t.Fatalf("FrontendFS() = (%v, %v), want (nil, false)", fsys, ok)
	}
}
