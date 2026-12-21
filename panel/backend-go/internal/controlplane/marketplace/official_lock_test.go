package marketplace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/embeddedassets"
)

func TestResolveOfficialMarketLockPathPriorityAndEmbeddedFallback(t *testing.T) {
	origExeDir := officialLockExecutableDir
	origPackaged := officialLockPackagedPath
	origWD := officialLockWorkingDir
	t.Cleanup(func() {
		officialLockExecutableDir = origExeDir
		officialLockPackagedPath = origPackaged
		officialLockWorkingDir = origWD
	})

	lockBytes, err := embeddedassets.ReadOfficialMarketLock()
	if err != nil {
		t.Fatalf("ReadOfficialMarketLock() error = %v", err)
	}

	isolatedDir := t.TempDir()
	exeDir := t.TempDir()
	packagedPath := filepath.Join(t.TempDir(), OfficialMarketLockFile)

	// Put a decoy lock in working dir without panel/backend-go/go.mod marker; it must NEVER be used.
	if err := os.WriteFile(filepath.Join(isolatedDir, OfficialMarketLockFile), lockBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	officialLockWorkingDir = func() (string, error) { return isolatedDir, nil }
	officialLockExecutableDir = func() string { return exeDir }
	officialLockPackagedPath = packagedPath

	// 1) No packaged, no exe sibling, no repo marker -> falls back to embedded sentinel.
	resolved, err := ResolveOfficialMarketLockPath("")
	if err != nil {
		t.Fatalf("ResolveOfficialMarketLockPath(\"\") error = %v", err)
	}
	if resolved != EmbeddedOfficialMarketLockPath {
		t.Fatalf("resolved = %q, want %q", resolved, EmbeddedOfficialMarketLockPath)
	}

	// Re-resolving the embedded sentinel (as Manager.officialLock does) succeeds and reads a valid lock.
	reResolved, err := ResolveOfficialMarketLockPath(resolved)
	if err != nil || reResolved != EmbeddedOfficialMarketLockPath {
		t.Fatalf("re-resolve embedded sentinel = %q, err=%v", reResolved, err)
	}
	lock, err := ReadOfficialMarketLock(reResolved)
	if err != nil {
		t.Fatalf("ReadOfficialMarketLock(embedded) error = %v", err)
	}
	if lock.SchemaVersion != 1 || lock.Repository != OfficialSourceURL {
		t.Fatalf("unexpected embedded lock: %+v", lock)
	}

	// 2) Executable sibling lock takes precedence over embedded fallback.
	siblingLock := filepath.Join(exeDir, OfficialMarketLockFile)
	if err := os.WriteFile(siblingLock, lockBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	resolved, err = ResolveOfficialMarketLockPath("")
	if err != nil {
		t.Fatalf("ResolveOfficialMarketLockPath with sibling error = %v", err)
	}
	if resolved != filepath.Clean(siblingLock) {
		t.Fatalf("resolved = %q, want sibling %q", resolved, siblingLock)
	}

	// 3) Packaged container lock takes precedence over executable sibling.
	if err := os.WriteFile(packagedPath, lockBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	resolved, err = ResolveOfficialMarketLockPath("")
	if err != nil {
		t.Fatalf("ResolveOfficialMarketLockPath with packaged error = %v", err)
	}
	if resolved != filepath.Clean(packagedPath) {
		t.Fatalf("resolved = %q, want packaged %q", resolved, packagedPath)
	}

	// 4) Explicit configured absolute path takes precedence over everything.
	explicitPath := filepath.Join(t.TempDir(), "custom.lock")
	if err := os.WriteFile(explicitPath, lockBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	resolved, err = ResolveOfficialMarketLockPath(explicitPath)
	if err != nil || resolved != filepath.Clean(explicitPath) {
		t.Fatalf("explicit resolved = %q err=%v", resolved, err)
	}

	// 5) Explicit relative or missing paths MUST fail closed (no silent fallback to embedded).
	if _, err := ResolveOfficialMarketLockPath("relative/official-market.lock"); err == nil || !strings.Contains(err.Error(), "must be absolute") {
		t.Fatalf("relative path err = %v, want absolute error", err)
	}
	if _, err := ResolveOfficialMarketLockPath(filepath.Join(t.TempDir(), "missing.lock")); err == nil {
		t.Fatal("missing explicit path unexpectedly succeeded")
	}

	// 6) When embedded lock is also absent, resolution returns an error.
	restoreEmpty := embeddedassets.WithBundleForTest(fstest.MapFS{})
	defer restoreEmpty()
	officialLockPackagedPath = filepath.Join(t.TempDir(), "none.lock")
	officialLockExecutableDir = func() string { return t.TempDir() }
	if _, err := ResolveOfficialMarketLockPath(""); err == nil {
		t.Fatal("expected error when no disk or embedded lock exists")
	}
}
