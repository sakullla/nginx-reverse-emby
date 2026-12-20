//go:build !integration

package revision

import (
	"strings"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func TestSnapshotForTargetPackageEligibilityWindows(t *testing.T) {
	t.Parallel()

	pkg := &storage.VersionPackage{
		Platform: "windows-amd64",
		URL:      "/panel-api/public/agent-assets/nre-agent-windows-amd64.exe",
		Filename: "nre-agent-windows-amd64.exe",
		SHA256:   strings.Repeat("a", 64),
		Size:     2048,
	}

	cases := []struct {
		name     string
		target   Target
		wantKept bool
	}{
		{
			name:     "windows-amd64 with package_manifest_v1",
			target:   Target{AgentID: "win-1", Platform: "windows-amd64", Capabilities: []string{"http_rules", "package_manifest_v1"}},
			wantKept: true,
		},
		{
			name:     "windows-arm64 with package_manifest_v1 case-insensitive",
			target:   Target{AgentID: "win-2", Platform: "WINDOWS-ARM64", Capabilities: []string{"PACKAGE_MANIFEST_V1"}},
			wantKept: true,
		},
		{
			name:     "windows-amd64 without package_manifest_v1",
			target:   Target{AgentID: "win-legacy", Platform: "windows-amd64", Capabilities: []string{"http_rules", "l4"}},
			wantKept: false,
		},
		{
			name:     "windows-386 unsupported even with package_manifest_v1",
			target:   Target{AgentID: "win-386", Platform: "windows-386", Capabilities: []string{"package_manifest_v1"}},
			wantKept: false,
		},
		{
			name:     "darwin-amd64 unsupported even with package_manifest_v1",
			target:   Target{AgentID: "mac-1", Platform: "darwin-amd64", Capabilities: []string{"package_manifest_v1"}},
			wantKept: false,
		},
		{
			name:     "linux-amd64 with package_manifest_v1",
			target:   Target{AgentID: "lin-1", Platform: "linux-amd64", Capabilities: []string{"package_manifest_v1"}},
			wantKept: true,
		},
		{
			name:     "linux-arm64 with package_manifest_v1",
			target:   Target{AgentID: "lin-2", Platform: "linux-arm64", Capabilities: []string{"package_manifest_v1"}},
			wantKept: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			input := storage.Snapshot{
				Revision:       42,
				VersionPackage: pkg,
			}
			got := snapshotForTargetPackageEligibility(input, tc.target)
			if tc.wantKept {
				if got.VersionPackage == nil || got.VersionPackage.SHA256 != pkg.SHA256 {
					t.Fatalf("VersionPackage = %+v, want preserved %+v", got.VersionPackage, pkg)
				}
			} else if got.VersionPackage != nil {
				t.Fatalf("VersionPackage = %+v, want nil", got.VersionPackage)
			}
		})
	}
}
