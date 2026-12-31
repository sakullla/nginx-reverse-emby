package core

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
)

func TestWindowsUpdateManagerStageActivateAndRetention(t *testing.T) {
	dir := t.TempDir()
	oldBytes := []byte("old-windows-exe")
	newBytes := []byte("new-windows-exe-v2")
	obsoleteBytes := []byte("obsolete-windows-exe")

	installedExe := filepath.Join(dir, "nre-agent.exe")
	if err := os.WriteFile(installedExe, oldBytes, 0o755); err != nil {
		t.Fatal(err)
	}
	newSource := filepath.Join(dir, "nre-agent-windows-amd64.exe")
	if err := os.WriteFile(newSource, newBytes, 0o755); err != nil {
		t.Fatal(err)
	}
	obsoleteSource := filepath.Join(dir, "obsolete-windows-amd64.exe")
	if err := os.WriteFile(obsoleteSource, obsoleteBytes, 0o755); err != nil {
		t.Fatal(err)
	}

	var execBinary string
	var execEnv []string
	mgr := NewUpdateManager(dir, installedExe, []string{installedExe, "--env-file", "agent.env"}, nil, func(_ context.Context, binary string, argv, env []string) error {
		execBinary = binary
		execEnv = append([]string(nil), env...)
		return ErrRestartRequested
	}, nil)
	mgr.platform = "windows-amd64"
	mgr.runningPackageDigests = func() ([]string, error) { return nil, nil }

	sha := func(b []byte) string {
		sum := sha256.Sum256(b)
		return hex.EncodeToString(sum[:])
	}
	makePkg := func(path string, b []byte) model.VersionPackage {
		return model.VersionPackage{
			URL:      "file:///" + filepath.ToSlash(path),
			SHA256:   sha(b),
			Platform: "windows-amd64",
			Filename: "nre-agent-windows-amd64.exe",
			Size:     int64(len(b)),
		}
	}

	obsoletePkg := makePkg(obsoleteSource, obsoleteBytes)
	obsoleteStaged, err := mgr.Stage(t.Context(), obsoletePkg)
	if err != nil {
		t.Fatalf("Stage(obsolete) error = %v", err)
	}
	if filepath.Base(obsoleteStaged) != "nre-agent.exe" {
		t.Fatalf("staged binary name = %q, want nre-agent.exe", filepath.Base(obsoleteStaged))
	}
	// Age obsolete package past grace period to verify retention GC.
	oldTime := time.Now().Add(-2 * updatePackageGracePeriod)
	if err := os.Chtimes(filepath.Dir(obsoleteStaged), oldTime, oldTime); err != nil {
		t.Fatal(err)
	}

	newPkg := makePkg(newSource, newBytes)
	if err := mgr.Preflight(newPkg); err != nil {
		t.Fatalf("Preflight(windows-amd64) error = %v", err)
	}
	stagedPath, err := mgr.Stage(t.Context(), newPkg)
	if err != nil {
		t.Fatalf("Stage(new) error = %v", err)
	}
	if filepath.Base(stagedPath) != "nre-agent.exe" {
		t.Fatalf("staged binary name = %q, want nre-agent.exe", filepath.Base(stagedPath))
	}
	if err := mgr.Activate(t.Context(), stagedPath, "2.0.0"); !errors.Is(err, ErrRestartRequested) {
		t.Fatalf("Activate() error = %v, want ErrRestartRequested", err)
	}
	if filepath.Base(execBinary) != "nre-agent.exe" {
		t.Fatalf("exec binary = %q, want nre-agent.exe", execBinary)
	}
	if got := environmentValue(execEnv, installExecutableEnv); got != installedExe {
		t.Fatalf("%s = %q, want %q", installExecutableEnv, got, installedExe)
	}
	if got := environmentValue(execEnv, "NRE_AGENT_VERSION"); got != "2.0.0" {
		t.Fatalf("NRE_AGENT_VERSION = %q, want 2.0.0", got)
	}
	promoted, err := os.ReadFile(installedExe)
	if err != nil || string(promoted) != string(newBytes) {
		t.Fatalf("promoted exe = %q, %v; want %q", string(promoted), err, string(newBytes))
	}

	// Clear staged marker and verify retention removes obsolete windows package.
	mgr.stagedPackageSHA = ""
	if err := mgr.CleanupPackages(t.Context()); err != nil {
		t.Fatalf("CleanupPackages() error = %v", err)
	}
	if _, err := os.Stat(filepath.Dir(obsoleteStaged)); !os.IsNotExist(err) {
		t.Fatalf("obsolete windows package still exists: %v", err)
	}
}
