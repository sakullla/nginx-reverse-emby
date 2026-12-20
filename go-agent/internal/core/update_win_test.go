package core

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
)

func TestSupportsPackageManifestAndCapabilities(t *testing.T) {
	tests := []struct {
		goos           string
		goarch         string
		wantManifest   bool
		wantHotUpgrade bool
		wantCapsFalse  []string
		wantCapsTrue   []string
	}{
		{
			goos: "linux", goarch: "amd64",
			wantManifest: true, wantHotUpgrade: true,
			wantCapsFalse: []string{PackageManifestCapability},
			wantCapsTrue:  []string{PackageManifestCapability, GenerationCapabilityV1, HotUpgradeCapabilityV1},
		},
		{
			goos: "linux", goarch: "arm64",
			wantManifest: true, wantHotUpgrade: true,
			wantCapsFalse: []string{PackageManifestCapability},
			wantCapsTrue:  []string{PackageManifestCapability, GenerationCapabilityV1, HotUpgradeCapabilityV1},
		},
		{
			goos: "windows", goarch: "amd64",
			wantManifest: true, wantHotUpgrade: false,
			wantCapsFalse: []string{PackageManifestCapability},
			wantCapsTrue:  []string{PackageManifestCapability},
		},
		{
			goos: "windows", goarch: "arm64",
			wantManifest: true, wantHotUpgrade: false,
			wantCapsFalse: []string{PackageManifestCapability},
			wantCapsTrue:  []string{PackageManifestCapability},
		},
		{
			goos: "windows", goarch: "386",
			wantManifest: false, wantHotUpgrade: false,
			wantCapsFalse: nil, wantCapsTrue: nil,
		},
		{
			goos: "darwin", goarch: "arm64",
			wantManifest: false, wantHotUpgrade: false,
			wantCapsFalse: nil, wantCapsTrue: nil,
		},
	}

	for _, tc := range tests {
		t.Run(tc.goos+"-"+tc.goarch, func(t *testing.T) {
			if got := SupportsPackageManifest(tc.goos, tc.goarch); got != tc.wantManifest {
				t.Fatalf("SupportsPackageManifest(%q, %q) = %v, want %v", tc.goos, tc.goarch, got, tc.wantManifest)
			}
			if got := SupportsHotUpgrade(tc.goos, tc.goarch); got != tc.wantHotUpgrade {
				t.Fatalf("SupportsHotUpgrade(%q, %q) = %v, want %v", tc.goos, tc.goarch, got, tc.wantHotUpgrade)
			}
			if got := HotUpgradeCapabilityNames(tc.goos, tc.goarch, false); !reflect.DeepEqual(got, tc.wantCapsFalse) {
				t.Fatalf("HotUpgradeCapabilityNames(%q, %q, false) = %v, want %v", tc.goos, tc.goarch, got, tc.wantCapsFalse)
			}
			if got := HotUpgradeCapabilityNames(tc.goos, tc.goarch, true); !reflect.DeepEqual(got, tc.wantCapsTrue) {
				t.Fatalf("HotUpgradeCapabilityNames(%q, %q, true) = %v, want %v", tc.goos, tc.goarch, got, tc.wantCapsTrue)
			}
		})
	}
}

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

func TestSwapExecutableWithBackupHandlesLiveOldAndRollback(t *testing.T) {
	t.Run("swaps running binary and keeps locked .old for startup cleanup", func(t *testing.T) {
		dir := t.TempDir()
		target := filepath.Join(dir, "nre-agent.exe")
		staged := filepath.Join(dir, ".nre-agent-install-1")
		if err := os.WriteFile(target, []byte("v1"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(staged, []byte("v2"), 0o755); err != nil {
			t.Fatal(err)
		}

		// Simulate Windows keeping target+".old" locked while running.
		err := swapExecutableWithBackup(
			staged, target,
			os.Rename,
			func(path string) error {
				if path == target+".old" {
					return errors.New("sharing violation: file in use")
				}
				return os.Remove(path)
			},
			os.Lstat,
			func() int64 { return 12345 },
		)
		if err != nil {
			t.Fatalf("swapExecutableWithBackup() error = %v", err)
		}
		if got, err := os.ReadFile(target); err != nil || string(got) != "v2" {
			t.Fatalf("target = %q, %v; want v2", string(got), err)
		}
		if got, err := os.ReadFile(target + ".old"); err != nil || string(got) != "v1" {
			t.Fatalf("backup = %q, %v; want v1", string(got), err)
		}
	})

	t.Run("falls back to unique .old suffix when existing .old is locked", func(t *testing.T) {
		dir := t.TempDir()
		target := filepath.Join(dir, "nre-agent.exe")
		oldBackup := target + ".old"
		staged := filepath.Join(dir, ".nre-agent-install-2")
		if err := os.WriteFile(oldBackup, []byte("v0-locked"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte("v1"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(staged, []byte("v2"), 0o755); err != nil {
			t.Fatal(err)
		}

		err := swapExecutableWithBackup(
			staged, target,
			os.Rename,
			func(path string) error {
				if path == oldBackup {
					return errors.New("locked by current process")
				}
				return os.Remove(path)
			},
			os.Lstat,
			func() int64 { return 999 },
		)
		if err != nil {
			t.Fatalf("swapExecutableWithBackup() error = %v", err)
		}
		if got, err := os.ReadFile(target); err != nil || string(got) != "v2" {
			t.Fatalf("target = %q, %v; want v2", string(got), err)
		}
		if got, err := os.ReadFile(oldBackup); err != nil || string(got) != "v0-locked" {
			t.Fatalf("existing locked backup altered: %q, %v", string(got), err)
		}
		if _, err := os.Stat(target + ".old.999"); !os.IsNotExist(err) {
			t.Fatalf("unheld unique backup should be cleaned up, stat err = %v", err)
		}
	})

	t.Run("rolls back .old to target if staged rename fails", func(t *testing.T) {
		dir := t.TempDir()
		target := filepath.Join(dir, "nre-agent.exe")
		staged := filepath.Join(dir, ".nre-agent-install-3")
		if err := os.WriteFile(target, []byte("v1"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(staged, []byte("v2"), 0o755); err != nil {
			t.Fatal(err)
		}

		renameErr := errors.New("av lock during rename")
		err := swapExecutableWithBackup(
			staged, target,
			func(oldPath, newPath string) error {
				if oldPath == staged && newPath == target {
					return renameErr
				}
				return os.Rename(oldPath, newPath)
			},
			os.Remove,
			os.Lstat,
			func() int64 { return 1 },
		)
		if !errors.Is(err, renameErr) {
			t.Fatalf("swapExecutableWithBackup() error = %v, want %v", err, renameErr)
		}
		if got, err := os.ReadFile(target); err != nil || string(got) != "v1" {
			t.Fatalf("rolled-back target = %q, %v; want v1", string(got), err)
		}
		if _, err := os.Stat(target + ".old"); !os.IsNotExist(err) {
			t.Fatalf("rollback left .old behind: %v", err)
		}
	})
}
