package config

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestWriteBootstrapConfigEnforcesPrivateACL(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "nre-panel")
	err := WriteBootstrapConfig(dataDir, BootstrapConfig{
		PanelToken:    "panel-token-secure-1234",
		RegisterToken: "register-token-secure-5678",
	})
	if err != nil {
		t.Fatalf("WriteBootstrapConfig() error = %v", err)
	}
	if err := VerifyPrivatePath(dataDir, true); err != nil {
		t.Fatalf("VerifyPrivatePath(dataDir) error = %v", err)
	}
	bootstrapPath := BootstrapFilePath(dataDir)
	if err := VerifyPrivatePath(bootstrapPath, false); err != nil {
		t.Fatalf("VerifyPrivatePath(bootstrap.json) error = %v", err)
	}
	loaded, exists, err := LoadBootstrapConfig(dataDir)
	if err != nil || !exists || loaded.PanelToken != "panel-token-secure-1234" || loaded.RegisterToken != "register-token-secure-5678" {
		t.Fatalf("LoadBootstrapConfig() = (%+v, %v, %v)", loaded, exists, err)
	}

	if runtime.GOOS == "windows" {
		def := Default()
		if strings.HasPrefix(def.DataDir, "/opt/") {
			t.Fatalf("Windows Default().DataDir must not use Linux /opt path: %q", def.DataDir)
		}
		if !strings.HasSuffix(strings.ToLower(def.DataDir), `\nre-panel`) {
			t.Fatalf("Windows Default().DataDir = %q, want suffix \\nre-panel", def.DataDir)
		}
	}
}
