package model

import (
	stdruntime "runtime"
	"testing"
)

func TestResolveWindowsDataDir(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want string
	}{
		{
			name: "prefers ProgramData",
			env: map[string]string{
				"ProgramData":  `C:\ProgramData`,
				"LOCALAPPDATA": `C:\Users\alice\AppData\Local`,
			},
			want: `C:\ProgramData\nre-agent`,
		},
		{
			name: "strips trailing backslash from ProgramData",
			env: map[string]string{
				"ProgramData": `D:\ProgramData\`,
			},
			want: `D:\ProgramData\nre-agent`,
		},
		{
			name: "falls back to LOCALAPPDATA when ProgramData unset",
			env: map[string]string{
				"LOCALAPPDATA": `C:\Users\alice\AppData\Local`,
			},
			want: `C:\Users\alice\AppData\Local\nre-agent`,
		},
		{
			name: "falls back to C:\\ProgramData when both unset",
			env:  map[string]string{},
			want: `C:\ProgramData\nre-agent`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := resolveWindowsDataDir(func(key string) string { return tc.env[key] })
			if got != tc.want {
				t.Fatalf("resolveWindowsDataDir() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestDefaultPlatformIdentityAndDataDir(t *testing.T) {
	cfg := Default()
	if stdruntime.GOOS == "windows" {
		if cfg.AgentID != "windows-agent" || cfg.AgentName != "windows-agent" {
			t.Fatalf("Windows default identity = (%q, %q), want (windows-agent, windows-agent)", cfg.AgentID, cfg.AgentName)
		}
		if cfg.DataDir == "" || cfg.DataDir == "/var/lib/nre-agent" {
			t.Fatalf("Windows default DataDir = %q, want Windows path", cfg.DataDir)
		}
		return
	}
	if cfg.AgentID != "linux-agent" || cfg.AgentName != "linux-agent" || cfg.DataDir != "/var/lib/nre-agent" {
		t.Fatalf("Unix defaults = (%q, %q, %q)", cfg.AgentID, cfg.AgentName, cfg.DataDir)
	}
}
