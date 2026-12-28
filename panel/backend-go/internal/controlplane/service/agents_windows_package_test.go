//go:build !integration

package service

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func TestSupportsBundledAgentPackageWindowsPlatforms(t *testing.T) {
	t.Parallel()

	cases := []struct {
		platform string
		want     bool
	}{
		{platform: "linux-amd64", want: true},
		{platform: "linux-arm64", want: true},
		{platform: "windows-amd64", want: true},
		{platform: "windows-arm64", want: true},
		{platform: "  WINDOWS-AMD64 ", want: true},
		{platform: "Windows-Arm64", want: true},
		{platform: "darwin-amd64", want: false},
		{platform: "darwin-arm64", want: false},
		{platform: "windows-386", want: false},
		{platform: "", want: false},
	}

	for _, tc := range cases {
		if got := supportsBundledAgentPackage(tc.platform); got != tc.want {
			t.Errorf("supportsBundledAgentPackage(%q) = %v, want %v", tc.platform, got, tc.want)
		}
	}
}

func TestBundledAgentPackageInfoDiscoversWindowsExecutables(t *testing.T) {
	t.Parallel()

	assetsDir := t.TempDir()
	for _, tc := range []struct {
		platform string
		input    string
		payload  []byte
	}{
		{platform: "windows-amd64", input: "windows-amd64", payload: []byte("MZ-windows-amd64-binary")},
		{platform: "windows-arm64", input: "WINDOWS-ARM64", payload: []byte("MZ-windows-arm64-binary-payload")},
	} {
		filename := "nre-agent-" + tc.platform + ".exe"
		binPath := filepath.Join(assetsDir, filename)
		if err := os.WriteFile(binPath, tc.payload, 0o644); err != nil {
			t.Fatalf("write %s: %v", filename, err)
		}
		sum := sha256.Sum256(tc.payload)
		wantSHA := hex.EncodeToString(sum[:])

		manifestBytes, err := json.Marshal(map[string]any{
			"schema_version": 1,
			"filename":       filename,
			"platform":       tc.platform,
			"sha256":         wantSHA,
			"size":           len(tc.payload),
		})
		if err != nil {
			t.Fatalf("marshal manifest: %v", err)
		}
		if err := os.WriteFile(binPath+".manifest.json", manifestBytes, 0o644); err != nil {
			t.Fatalf("write manifest: %v", err)
		}

		var mu sync.Mutex
		cache := make(map[string]bundledPackageCacheEntry)

		pkg := bundledAgentPackageInfoCached(assetsDir, tc.input, &mu, cache)
		if pkg == nil {
			t.Fatalf("bundledAgentPackageInfoCached(%q) = nil, want package", tc.input)
		}
		if pkg.Platform != tc.platform {
			t.Errorf("Platform = %q, want %q", pkg.Platform, tc.platform)
		}
		if pkg.Filename != filename {
			t.Errorf("Filename = %q, want %q", pkg.Filename, filename)
		}
		wantURL := "/panel-api/public/agent-assets/" + filename
		if pkg.URL != wantURL {
			t.Errorf("URL = %q, want %q", pkg.URL, wantURL)
		}
		if pkg.SHA256 != wantSHA {
			t.Errorf("SHA256 = %q, want %q", pkg.SHA256, wantSHA)
		}
		if pkg.Size != int64(len(tc.payload)) {
			t.Errorf("Size = %d, want %d", pkg.Size, len(tc.payload))
		}

		// Verify cache reuse returns an identical copy.
		cached := bundledAgentPackageInfoCached(assetsDir, tc.platform, &mu, cache)
		if cached == nil || *cached != *pkg {
			t.Fatalf("cached package = %+v, want %+v", cached, pkg)
		}
	}

	// A Windows platform without the .exe suffix file must not match a Unix-named file.
	if err := os.WriteFile(filepath.Join(assetsDir, "nre-agent-windows-amd64"), []byte("wrong-name"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(assetsDir, "nre-agent-windows-amd64.exe")); err != nil {
		t.Fatal(err)
	}
	if pkg := bundledAgentPackageInfoCached(assetsDir, "windows-amd64", nil, nil); pkg != nil {
		t.Fatalf("expected nil when .exe is missing, got %+v", pkg)
	}
}

func TestWindowsAgentResolveDesiredPackageAndSyncStatus(t *testing.T) {
	t.Parallel()

	assetsDir := t.TempDir()
	payload := []byte("MZ-bundled-win-agent-v2")
	binPath := filepath.Join(assetsDir, "nre-agent-windows-amd64.exe")
	if err := os.WriteFile(binPath, payload, 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(payload)
	bundledSHA := hex.EncodeToString(sum[:])

	svc := &agentService{
		cfg:          config.Config{PublicAgentAssetsDir: assetsDir},
		bundledCache: make(map[string]bundledPackageCacheEntry),
	}

	// Falls back to bundled .exe when no explicit VersionPolicy package is set.
	resolved := svc.resolveDesiredPackage(nil, "windows-amd64", "")
	if resolved == nil || resolved.Filename != "nre-agent-windows-amd64.exe" || resolved.SHA256 != bundledSHA {
		t.Fatalf("resolveDesiredPackage(nil, windows-amd64) = %+v", resolved)
	}

	// Explicit VersionPolicy package takes precedence when SHA256 is set.
	explicitSHA := strings.Repeat("c", 64)
	explicit := &storage.VersionPackage{
		Platform: "windows-amd64",
		URL:      "https://github.com/example/repo/releases/download/v2.0.0/nre-agent-windows-amd64.exe",
		Filename: "nre-agent-windows-amd64.exe",
		SHA256:   explicitSHA,
		Size:     4096,
	}
	gotExplicit := svc.resolveDesiredPackage(explicit, "windows-amd64", "2.0.0")
	if gotExplicit == nil || gotExplicit.SHA256 != explicitSHA || gotExplicit.URL != explicit.URL {
		t.Fatalf("resolveDesiredPackage(explicit, windows-amd64) = %+v", gotExplicit)
	}

	// Unsupported platform returns nil even when explicit package is passed.
	if gotUnsupported := svc.resolveDesiredPackage(explicit, "darwin-amd64", "2.0.0"); gotUnsupported != nil {
		t.Fatalf("resolveDesiredPackage(explicit, darwin-amd64) = %+v, want nil", gotUnsupported)
	}

	// Summary projection derives package_sync_status for Windows agents.
	pendingRow := storage.AgentRow{
		ID:                     "win-edge-1",
		Name:                   "win-edge-1",
		Platform:               "windows-amd64",
		RuntimePackagePlatform: "windows",
		RuntimePackageArch:     "amd64",
		RuntimePackageVersion:  "1.0.0",
		RuntimePackageSHA256:   strings.Repeat("1", 64),
	}
	pendingSummary := svc.projectAgentSummary(pendingRow, nil, nil, 0, 0)
	if pendingSummary.DesiredPackageSHA256 != bundledSHA || pendingSummary.PackageSyncStatus != "pending" {
		t.Fatalf("pending summary = desired:%q status:%q, want %q/pending",
			pendingSummary.DesiredPackageSHA256, pendingSummary.PackageSyncStatus, bundledSHA)
	}

	alignedRow := pendingRow
	alignedRow.RuntimePackageSHA256 = bundledSHA
	alignedSummary := svc.projectAgentSummary(alignedRow, nil, nil, 0, 0)
	if alignedSummary.DesiredPackageSHA256 != bundledSHA || alignedSummary.PackageSyncStatus != "aligned" {
		t.Fatalf("aligned summary = desired:%q status:%q, want %q/aligned",
			alignedSummary.DesiredPackageSHA256, alignedSummary.PackageSyncStatus, bundledSHA)
	}
}

func TestBundledCompressedAgentUsesExecutableDigest(t *testing.T) {
	dir := t.TempDir()
	const filename = "nre-agent-windows-amd64.exe"
	path := filepath.Join(dir, filename+".gz")
	data := []byte("MZ-test-agent")
	sum := sha256.Sum256(data)
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	if _, err := w.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	cache := make(map[string]bundledPackageCacheEntry)
	var mu sync.Mutex
	lookup := func() *storage.VersionPackage {
		return bundledAgentPackageInfoCached(dir, "windows-amd64", &mu, cache)
	}
	for range 2 {
		pkg := lookup()
		if pkg == nil || pkg.Size != int64(len(data)) || pkg.SHA256 != hex.EncodeToString(sum[:]) ||
			pkg.Filename != filename || pkg.URL != "/panel-api/public/agent-assets/"+filename {
			t.Fatalf("unexpected package: %+v", pkg)
		}
	}
	if err := os.WriteFile(path, buf.Bytes()[:buf.Len()-1], 0600); err != nil {
		t.Fatal(err)
	}
	if lookup() != nil {
		t.Fatal("truncated gzip was offered for upgrade")
	}
}
