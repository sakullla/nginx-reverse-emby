package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestParseCLIArgs(t *testing.T) {
	tests := []struct {
		name      string
		args      []string
		wantOpts  cliOptions
		wantPos   []string
		wantError bool
	}{
		{
			name:     "empty args",
			args:     nil,
			wantOpts: cliOptions{},
			wantPos:  []string{},
		},
		{
			name:     "env-file space separated",
			args:     []string{"--env-file", `C:\ProgramData\nre-agent\agent.env`},
			wantOpts: cliOptions{envFile: `C:\ProgramData\nre-agent\agent.env`},
			wantPos:  []string{},
		},
		{
			name:     "env-file equals with subcommand",
			args:     []string{`--env-file=/etc/nre/agent.env`, "check-control"},
			wantOpts: cliOptions{envFile: "/etc/nre/agent.env"},
			wantPos:  []string{"check-control"},
		},
		{
			name:     "subcommand with flag and service-name",
			args:     []string{"--service-name", "nre-custom", "enroll-control", "--reenroll"},
			wantOpts: cliOptions{serviceName: "nre-custom"},
			wantPos:  []string{"enroll-control", "--reenroll"},
		},
		{
			name:      "missing env-file path",
			args:      []string{"--env-file"},
			wantError: true,
		},
		{
			name:      "empty env-file equals",
			args:      []string{"--env-file="},
			wantError: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			opts, pos, err := parseCLIArgs(tc.args)
			if tc.wantError {
				if err == nil {
					t.Fatalf("parseCLIArgs(%v) expected error, got nil", tc.args)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseCLIArgs(%v) error = %v", tc.args, err)
			}
			if opts != tc.wantOpts {
				t.Fatalf("opts = %+v, want %+v", opts, tc.wantOpts)
			}
			if !reflect.DeepEqual(pos, tc.wantPos) {
				t.Fatalf("positional = %v, want %v", pos, tc.wantPos)
			}
		})
	}
}

func TestLoadEnvFileParsingAndPrecedence(t *testing.T) {
	dir := t.TempDir()
	envPath := filepath.Join(dir, "agent.env")
	content := "\uFEFF# Comment line\r\n" +
		"\r\n" +
		"NRE_MASTER_URL=https://panel.example:8443\r\n" +
		"NRE_DATA_DIR=C:\\ProgramData\\nre-agent\r\n" +
		"NRE_DOUBLE_QUOTED=\"C:\\ProgramData\\nre-agent\"\r\n" +
		"NRE_DOUBLE_ESCAPED=\"hello \\\"world\\\"\"\r\n" +
		"NRE_SINGLE_QUOTED='it'\\''s C:\\ProgramData\\nre-agent'\r\n" +
		"export NRE_EXPORTED=yes\r\n" +
		"NRE_EXISTING=from-file\r\n" +
		"NRE_EMPTY=\r\n"
	if err := os.WriteFile(envPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	// Ensure clean env keys and pre-set NRE_EXISTING to verify non-clobbering precedence.
	keys := []string{
		"NRE_MASTER_URL", "NRE_DATA_DIR", "NRE_DOUBLE_QUOTED",
		"NRE_DOUBLE_ESCAPED", "NRE_SINGLE_QUOTED", "NRE_EXPORTED", "NRE_EMPTY",
	}
	for _, k := range keys {
		t.Setenv(k, "")
		if err := os.Unsetenv(k); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("NRE_EXISTING", "from-process")

	if err := loadEnvFile(envPath); err != nil {
		t.Fatalf("loadEnvFile() error = %v", err)
	}

	checks := map[string]string{
		"NRE_MASTER_URL":     "https://panel.example:8443",
		"NRE_DATA_DIR":       `C:\ProgramData\nre-agent`,
		"NRE_DOUBLE_QUOTED":  `C:\ProgramData\nre-agent`,
		"NRE_DOUBLE_ESCAPED": `hello "world"`,
		"NRE_SINGLE_QUOTED":  `it's C:\ProgramData\nre-agent`,
		"NRE_EXPORTED":       "yes",
		"NRE_EXISTING":       "from-process",
		"NRE_EMPTY":          "",
	}
	for k, want := range checks {
		got, ok := os.LookupEnv(k)
		if !ok || got != want {
			t.Fatalf("env %s = (%q, %v), want (%q, true)", k, got, ok, want)
		}
	}
}

func TestParseEnvFileRejectsMalformedLine(t *testing.T) {
	if _, err := parseEnvFileContent("GOOD=1\nINVALID_LINE_NO_EQUALS\n"); err == nil || !strings.Contains(err.Error(), "line 2") {
		t.Fatalf("expected line 2 parse error, got %v", err)
	}
}

func TestRotatingLogWriterAppendsAndRotates(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "logs", "agent.log")
	w, err := openRotatingLogWriter(logPath, 32)
	if err != nil {
		t.Fatalf("openRotatingLogWriter() error = %v", err)
	}
	defer w.Close()

	if _, err := w.Write([]byte("01234567890123456789\n")); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("second-entry-triggers-rotation\n")); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	backup, err := os.ReadFile(logPath + ".1")
	if err != nil || string(backup) != "01234567890123456789\n" {
		t.Fatalf("rotated backup = %q, %v", string(backup), err)
	}
	current, err := os.ReadFile(logPath)
	if err != nil || string(current) != "second-entry-triggers-rotation\n" {
		t.Fatalf("current log = %q, %v", string(current), err)
	}
}

func TestRotatingLogWriterPreservesLogWhenBackupBlocked(t *testing.T) {
	path := filepath.Join(t.TempDir(), "agent.log")
	if err := os.Mkdir(path+".1", 0o700); err != nil {
		t.Fatal(err)
	}
	w, err := openRotatingLogWriter(path, 4)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	for _, entry := range []string{"one\n", "two\n"} {
		if _, err := w.Write([]byte(entry)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Remove(path + ".1"); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("new\n")); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path + ".1"); err != nil || string(data) != "one\ntwo\n" {
		t.Fatalf("backup after retry = %q, %v", data, err)
	}
}

func TestCleanupStaleOldFilesForExecutable(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "nre-agent.exe")
	old1 := exe + ".old"
	old2 := exe + ".old.12345"
	unrelated := filepath.Join(dir, "other.old")
	for _, p := range []string{exe, old1, old2, unrelated} {
		if err := os.WriteFile(p, []byte("bin"), 0o444); err != nil {
			t.Fatal(err)
		}
	}

	cleanupStaleOldFilesForExecutable(exe)

	for _, removed := range []string{old1, old2} {
		if _, err := os.Stat(removed); !os.IsNotExist(err) {
			t.Fatalf("expected %s to be removed, err = %v", removed, err)
		}
	}
	for _, kept := range []string{exe, unrelated} {
		if _, err := os.Stat(kept); err != nil {
			t.Fatalf("expected %s to remain, err = %v", kept, err)
		}
	}
}
