package app

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/core"
)

func TestColdRestartReplacementStopsTaskClientBeforeLaunch(t *testing.T) {
	var order []string
	taskDone := make(chan struct{})
	close(taskDone)

	a := &App{}
	a.taskRunCancel = func() { order = append(order, "task-stop") }
	a.taskRunDone = taskDone
	a.coldRestart = func(binary string, argv, env []string) error {
		order = append(order, "cold-restart:"+binary)
		return nil
	}

	err := a.coldRestartReplacement(t.Context(), "/staged/nre-agent.exe", []string{"/staged/nre-agent.exe", "--env-file", "agent.env"}, []string{"NRE_AGENT_VERSION=2.0.0"})
	if !errors.Is(err, core.ErrRestartRequested) {
		t.Fatalf("coldRestartReplacement() error = %v, want ErrRestartRequested", err)
	}
	if want := []string{"task-stop", "cold-restart:/staged/nre-agent.exe"}; !reflect.DeepEqual(order, want) {
		t.Fatalf("order = %v, want %v", order, want)
	}
}

func TestColdRestartReplacementPropagatesLaunchError(t *testing.T) {
	launchErr := errors.New("CreateProcess failed")
	a := &App{
		coldRestart: func(string, []string, []string) error {
			return launchErr
		},
	}
	err := a.coldRestartReplacement(t.Context(), "/staged/nre-agent.exe", nil, nil)
	if !errors.Is(err, launchErr) {
		t.Fatalf("coldRestartReplacement() error = %v, want %v", err, launchErr)
	}
}

func TestResolveWindowsRestartBinary(t *testing.T) {
	dir := t.TempDir()
	installed := filepath.Join(dir, "nre-agent.exe")
	if err := os.WriteFile(installed, []byte("exe"), 0o755); err != nil {
		t.Fatal(err)
	}
	staged := filepath.Join(dir, "updates", "packages", "abc", "nre-agent.exe")

	got := resolveWindowsRestartBinary(staged, []string{
		"FOO=bar",
		installExecutableEnvKey + "=" + installed,
	})
	if got != installed {
		t.Fatalf("resolveWindowsRestartBinary() = %q, want %q", got, installed)
	}

	fallback := resolveWindowsRestartBinary(staged, []string{
		installExecutableEnvKey + "=" + filepath.Join(dir, "missing.exe"),
	})
	if fallback != staged {
		t.Fatalf("resolveWindowsRestartBinary(missing) = %q, want %q", fallback, staged)
	}
}

func TestAppCapabilitiesWindowsAdvertisesPackageManifestWithoutHotUpgrade(t *testing.T) {
	for _, arch := range []string{"amd64", "arm64"} {
		t.Run("windows-"+arch, func(t *testing.T) {
			caps := core.CapabilityNames(appCapabilitySource{
				platform:        "windows",
				arch:            arch,
				hotUpgradeReady: true,
			})
			if !slices.Contains(caps, core.PackageManifestCapability) {
				t.Fatalf("windows-%s missing %s in %v", arch, core.PackageManifestCapability, caps)
			}
			if slices.Contains(caps, core.HotUpgradeCapabilityV1) {
				t.Fatalf("windows-%s unexpectedly advertised %s in %v", arch, core.HotUpgradeCapabilityV1, caps)
			}
		})
	}
}
