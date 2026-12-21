package service

import (
	"context"
	"runtime"
	"slices"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func TestDefaultLocalCapabilitiesForOSWindowsOmitsPluginGeneration(t *testing.T) {
	winCaps := defaultLocalCapabilitiesForOS("windows")
	if slices.Contains(winCaps, storage.PluginGenerationCapability) {
		t.Fatalf("windows local capabilities must not advertise %q: %v", storage.PluginGenerationCapability, winCaps)
	}
	if !slices.Contains(winCaps, storage.ServiceSnapshotCapability) {
		t.Fatalf("windows local capabilities must keep %q: %v", storage.ServiceSnapshotCapability, winCaps)
	}

	linuxCaps := defaultLocalCapabilitiesForOS("linux")
	if !slices.Contains(linuxCaps, storage.PluginGenerationCapability) {
		t.Fatalf("linux local capabilities must advertise %q: %v", storage.PluginGenerationCapability, linuxCaps)
	}
}

func TestLocalAgentPlatformPopulatedAndAgentOptionIncludesPlatform(t *testing.T) {
	cfg := config.Config{
		LocalAgentID:     "local",
		LocalAgentName:   "Local Node",
		EnableLocalAgent: true,
		AppVersion:       "1.2.3",
	}
	row := localAgentSettingsRow(cfg, storage.LocalAgentStateRow{Version: "1.2.3"})
	wantPlatform := runtime.GOOS + "-" + runtime.GOARCH
	if row.Platform != wantPlatform {
		t.Fatalf("localAgentSettingsRow().Platform = %q, want %q", row.Platform, wantPlatform)
	}

	store, err := storage.NewSQLiteStore(t.TempDir(), "local")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	svc := NewAgentService(cfg, store)
	summary, err := svc.localSummaryFromRows(context.Background(), nil, 1, 2)
	if err != nil {
		t.Fatalf("localSummaryFromRows() error = %v", err)
	}
	if summary.Platform != wantPlatform {
		t.Fatalf("local summary Platform = %q, want %q", summary.Platform, wantPlatform)
	}

	opt := AgentOptionOf(AgentSummary{
		ID:       "win-edge",
		Name:     "Win Edge",
		Platform: "windows-amd64",
		Status:   "online",
		Mode:     "pull",
	})
	if opt.Platform != "windows-amd64" {
		t.Fatalf("AgentOptionOf().Platform = %q, want windows-amd64", opt.Platform)
	}
}

func TestSystemInfoPlatformAndProcessPluginSandboxAvailability(t *testing.T) {
	if !processPluginSandboxAvailableForPlatform("linux", "amd64") {
		t.Fatal("linux/amd64 must report process plugin sandbox available")
	}
	if !processPluginSandboxAvailableForPlatform("linux", "arm64") {
		t.Fatal("linux/arm64 must report process plugin sandbox available")
	}
	if processPluginSandboxAvailableForPlatform("windows", "amd64") {
		t.Fatal("windows/amd64 must report process plugin sandbox unavailable")
	}
	if processPluginSandboxAvailableForPlatform("darwin", "arm64") {
		t.Fatal("darwin/arm64 must report process plugin sandbox unavailable")
	}

	sys := NewSystemService(config.Config{LocalAgentID: "local", EnableLocalAgent: true})
	info := sys.Info(context.Background())
	if info.Platform != runtime.GOOS+"-"+runtime.GOARCH {
		t.Fatalf("SystemInfo.Platform = %q, want %q", info.Platform, runtime.GOOS+"-"+runtime.GOARCH)
	}
	wantSandbox := processPluginSandboxAvailableForPlatform(runtime.GOOS, runtime.GOARCH)
	if info.ProcessPluginSandboxAvailable != wantSandbox {
		t.Fatalf("SystemInfo.ProcessPluginSandboxAvailable = %v, want %v", info.ProcessPluginSandboxAvailable, wantSandbox)
	}
}
