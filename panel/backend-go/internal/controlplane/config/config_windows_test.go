package config

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestResolveWindowsDataDirPrivilegedAndStandardUser(t *testing.T) {
	cases := []struct {
		name       string
		privileged bool
		env        map[string]string
		want       string
	}{
		{
			name:       "admin uses ProgramData",
			privileged: true,
			env: map[string]string{
				"ProgramData":  `C:\ProgramData`,
				"LOCALAPPDATA": `C:\Users\alice\AppData\Local`,
			},
			want: `C:\ProgramData\nre-panel`,
		},
		{
			name:       "standard user uses LOCALAPPDATA",
			privileged: false,
			env: map[string]string{
				"ProgramData":  `C:\ProgramData`,
				"LOCALAPPDATA": `C:\Users\alice\AppData\Local`,
			},
			want: `C:\Users\alice\AppData\Local\nre-panel`,
		},
		{
			name:       "standard user falls back to ProgramData when LOCALAPPDATA empty",
			privileged: false,
			env: map[string]string{
				"PROGRAMDATA": `D:\ProgramData\`,
			},
			want: `D:\ProgramData\nre-panel`,
		},
		{
			name:       "fallback when env empty",
			privileged: true,
			env:        map[string]string{},
			want:       `C:\ProgramData\nre-panel`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := resolveWindowsDataDir(tc.privileged, func(key string) string { return tc.env[key] })
			if got != tc.want {
				t.Fatalf("resolveWindowsDataDir(%v) = %q, want %q", tc.privileged, got, tc.want)
			}
		})
	}
}

func TestWindowsPrivateACLPolicySDDLAndVerification(t *testing.T) {
	adminPolicy := windowsPrivateACLPolicy{
		Privileged:        true,
		CurrentUserSID:    "S-1-5-21-1000",
		SystemSID:         "S-1-5-18",
		AdministratorsSID: "S-1-5-32-544",
	}
	if got := adminPolicy.sddl(true); got != "D:P(A;OICI;GA;;;SY)(A;OICI;GA;;;BA)" {
		t.Fatalf("privileged dir SDDL = %q", got)
	}
	if got := adminPolicy.sddl(false); got != "D:P(A;;GA;;;SY)(A;;GA;;;BA)" {
		t.Fatalf("privileged file SDDL = %q", got)
	}
	if err := adminPolicy.verifyPrincipals([]string{"S-1-5-18", "S-1-5-32-544"}, "p"); err != nil {
		t.Fatalf("verifyPrincipals privileged err = %v", err)
	}
	if err := adminPolicy.verifyPrincipals([]string{"S-1-5-18", "S-1-5-32-544", "S-1-1-0"}, "p"); err == nil {
		t.Fatal("expected Everyone SID to be rejected")
	}

	userPolicy := windowsPrivateACLPolicy{
		Privileged:        false,
		CurrentUserSID:    "S-1-5-21-1001",
		SystemSID:         "S-1-5-18",
		AdministratorsSID: "S-1-5-32-544",
	}
	if got := userPolicy.sddl(true); got != "D:P(A;OICI;GA;;;S-1-5-21-1001)(A;OICI;GA;;;SY)(A;OICI;GA;;;BA)" {
		t.Fatalf("user dir SDDL = %q", got)
	}
	if got := userPolicy.sddl(false); got != "D:P(A;;GA;;;S-1-5-21-1001)(A;;GA;;;SY)(A;;GA;;;BA)" {
		t.Fatalf("user file SDDL = %q", got)
	}
	if err := userPolicy.verifyPrincipals([]string{"S-1-5-21-1001", "S-1-5-18", "S-1-5-32-544"}, "p"); err != nil {
		t.Fatalf("verifyPrincipals user err = %v", err)
	}
	if err := userPolicy.verifyPrincipals([]string{"S-1-5-18", "S-1-5-32-544"}, "p"); err == nil {
		t.Fatal("expected missing current user SID to fail")
	}
}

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
