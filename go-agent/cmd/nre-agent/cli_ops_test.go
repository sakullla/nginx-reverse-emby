package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/core"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
)

func clearAgentEnvForTest(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"NRE_MASTER_URL",
		"NRE_AGENT_CONTROL_URL",
		"NRE_AGENT_CONTROL_CA_SHA256",
		"NRE_CONTROL_TRANSPORT_MODE",
		"NRE_AGENT_TOKEN",
		"NRE_AGENT_ID",
		"NRE_AGENT_NAME",
		"NRE_AGENT_VERSION",
		"NRE_DATA_DIR",
		"NRE_LOG_FILE",
	} {
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRunningAgentVersionPrefersTheExecutable(t *testing.T) {
	sha := strings.Repeat("ab", 32)
	for _, label := range []string{"1", "1.5.36"} {
		if got := runningAgentVersion("dev", label, sha); got != "build-abababababab" {
			t.Fatalf("container: %q", got)
		}
		if got := runningAgentVersion("v2.0", label, sha); got != "v2.0" {
			t.Fatalf("release: %q", got)
		}
		if got := runningAgentVersion("", label, sha); got != label {
			t.Fatalf("local: %q", got)
		}
	}
}

func TestRunStatusCommandJSONAndAutoEnvFile(t *testing.T) {
	clearAgentEnvForTest(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"ok":true,"role":"master"}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	dataDir := t.TempDir()
	envContent := "NRE_MASTER_URL=" + srv.URL + "\n" +
		"NRE_AGENT_TOKEN=super-secret-token-value\n" +
		"NRE_AGENT_ID=win-edge-1\n" +
		"NRE_AGENT_NAME=Win Edge 1\n" +
		"NRE_AGENT_VERSION=2.4.0\n"
	if err := os.WriteFile(filepath.Join(dataDir, "agent.env"), []byte(envContent), 0o600); err != nil {
		t.Fatal(err)
	}

	store, err := core.NewFilesystem(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SaveAppliedSnapshot(core.Snapshot{
		Revision: 12,
		Rules:    []model.HTTPRule{{ID: 1}},
		L4Rules:  []model.L4Rule{{ID: 2}, {ID: 3}},
	}); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	if err := runStatusCommand(&buf, cliOptions{}, []string{"--data-dir", dataDir, "--json"}); err != nil {
		t.Fatalf("runStatusCommand(--json) error = %v", err)
	}
	if strings.Contains(buf.String(), "super-secret-token-value") {
		t.Fatal("status output leaked NRE_AGENT_TOKEN")
	}

	var report agentStatusReport
	if err := json.Unmarshal(buf.Bytes(), &report); err != nil {
		t.Fatalf("decode status json: %v\noutput:\n%s", err, buf.String())
	}
	if report.AgentID != "win-edge-1" || report.AgentName != "Win Edge 1" || report.Version != "2.4.0" {
		t.Fatalf("unexpected identity in status report: %+v", report)
	}
	if report.ConfigError != "" {
		t.Fatalf("unexpected config error: %s", report.ConfigError)
	}
	if !report.Snapshot.Present || report.Snapshot.AppliedRevision != 12 || report.Snapshot.HTTPRules != 1 || report.Snapshot.L4Rules != 2 {
		t.Fatalf("unexpected snapshot summary: %+v", report.Snapshot)
	}
	if !report.Control.Checked || !report.Control.Reachable || report.Control.StatusCode != http.StatusOK {
		t.Fatalf("unexpected control probe: %+v", report.Control)
	}
	wantSandbox := runtime.GOOS == "linux"
	if report.ProcessPluginSandboxAvailable != wantSandbox {
		t.Fatalf("ProcessPluginSandboxAvailable = %v, want %v", report.ProcessPluginSandboxAvailable, wantSandbox)
	}

	// Verify human-readable text mode as well.
	var textBuf bytes.Buffer
	if err := runStatusCommand(&textBuf, cliOptions{}, []string{"--data-dir", dataDir, "--skip-network"}); err != nil {
		t.Fatalf("runStatusCommand(text) error = %v", err)
	}
	if !strings.Contains(textBuf.String(), "NRE Go Agent Status") || !strings.Contains(textBuf.String(), "win-edge-1") {
		t.Fatalf("unexpected text status output:\n%s", textBuf.String())
	}
}

func TestRunLogsCommandTailsAndHandlesMissingFile(t *testing.T) {
	clearAgentEnvForTest(t)

	dataDir := t.TempDir()
	var missingBuf bytes.Buffer
	if err := runLogsCommand(&missingBuf, cliOptions{}, []string{"--data-dir", dataDir}); err != nil {
		t.Fatalf("runLogsCommand(missing) error = %v", err)
	}
	if !strings.Contains(missingBuf.String(), "Log file not found") {
		t.Fatalf("expected missing log hint, got:\n%s", missingBuf.String())
	}

	logPath := filepath.Join(dataDir, "logs", "agent.log")
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(logPath, []byte("line-1\nline-2\nline-3\nline-4\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	if err := runLogsCommand(&buf, cliOptions{}, []string{"--data-dir", dataDir, "--lines", "2"}); err != nil {
		t.Fatalf("runLogsCommand(tail) error = %v", err)
	}
	out := buf.String()
	if strings.Contains(out, "line-2") || !strings.Contains(out, "line-3") || !strings.Contains(out, "line-4") {
		t.Fatalf("unexpected tailed output:\n%s", out)
	}
}

func TestRunDiagnoseCommandPassAndFail(t *testing.T) {
	clearAgentEnvForTest(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	dataDir := t.TempDir()
	envContent := "NRE_MASTER_URL=" + srv.URL + "\nNRE_AGENT_TOKEN=tok-123\nNRE_AGENT_ID=diag-node\n"
	if err := os.WriteFile(filepath.Join(dataDir, "agent.env"), []byte(envContent), 0o600); err != nil {
		t.Fatal(err)
	}

	var passBuf bytes.Buffer
	if err := runDiagnoseCommand(&passBuf, cliOptions{}, []string{"--data-dir", dataDir, "--json"}); err != nil {
		t.Fatalf("runDiagnoseCommand(pass) error = %v\noutput:\n%s", err, passBuf.String())
	}
	var passReport agentDiagnoseReport
	if err := json.Unmarshal(passBuf.Bytes(), &passReport); err != nil {
		t.Fatalf("decode diagnose json: %v", err)
	}
	if !passReport.Passed {
		t.Fatalf("expected Passed=true, got %+v", passReport)
	}

	// Missing config should produce fail exit error and report config failure.
	emptyDir := t.TempDir()
	var failBuf bytes.Buffer
	err := runDiagnoseCommand(&failBuf, cliOptions{}, []string{"--data-dir", emptyDir, "--skip-network", "--json"})
	if err == nil {
		t.Fatalf("expected diagnose error for missing config, got nil\noutput:\n%s", failBuf.String())
	}
	var failReport agentDiagnoseReport
	if decErr := json.Unmarshal(failBuf.Bytes(), &failReport); decErr != nil {
		t.Fatalf("decode failed diagnose json: %v", decErr)
	}
	if failReport.Passed {
		t.Fatalf("expected Passed=false, got %+v", failReport)
	}
	foundConfigFail := false
	for _, check := range failReport.Checks {
		if check.Name == "config" && check.Status == "fail" {
			foundConfigFail = true
		}
	}
	if !foundConfigFail {
		t.Fatalf("expected config fail check in %+v", failReport.Checks)
	}
}

func TestAutoEnvFileRespectsNRELogFileInStatusAndLogs(t *testing.T) {
	clearAgentEnvForTest(t)

	dataDir := t.TempDir()
	customLogPath := filepath.Join(t.TempDir(), "custom-agent.log")
	if err := os.WriteFile(customLogPath, []byte("alpha\nbeta\ngamma\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	envContent := "NRE_MASTER_URL=http://127.0.0.1:8080\n" +
		"NRE_AGENT_TOKEN=tok-env-log\n" +
		"NRE_LOG_FILE=" + customLogPath + "\n"
	if err := os.WriteFile(filepath.Join(dataDir, "agent.env"), []byte(envContent), 0o600); err != nil {
		t.Fatal(err)
	}

	var statusBuf bytes.Buffer
	if err := runStatusCommand(&statusBuf, cliOptions{}, []string{"--data-dir", dataDir, "--skip-network", "--json"}); err != nil {
		t.Fatalf("runStatusCommand error = %v", err)
	}
	var report agentStatusReport
	if err := json.Unmarshal(statusBuf.Bytes(), &report); err != nil {
		t.Fatalf("decode status json: %v", err)
	}
	if report.LogPath != customLogPath {
		t.Fatalf("status LogPath = %q, want %q", report.LogPath, customLogPath)
	}
	// Ensure temporary env loading does not leak NRE_LOG_FILE into the current process.
	if got := os.Getenv("NRE_LOG_FILE"); got != "" {
		t.Fatalf("NRE_LOG_FILE leaked into process env: %q", got)
	}

	var logsBuf bytes.Buffer
	if err := runLogsCommand(&logsBuf, cliOptions{}, []string{"--data-dir", dataDir, "--lines", "2"}); err != nil {
		t.Fatalf("runLogsCommand error = %v", err)
	}
	out := logsBuf.String()
	if !strings.Contains(out, customLogPath) || strings.Contains(out, "alpha") || !strings.Contains(out, "beta") || !strings.Contains(out, "gamma") {
		t.Fatalf("unexpected logs output from auto-discovered NRE_LOG_FILE:\n%s", out)
	}
}

func TestResolveControlHostPortHandlesPortlessIPv6(t *testing.T) {
	cases := []struct {
		target  string
		want    string
		wantErr bool
	}{
		{target: "https://[2001:db8::1]", want: "[2001:db8::1]:443"},
		{target: "http://[::1]", want: "[::1]:80"},
		{target: "https://[::1]:8443/panel", want: "[::1]:8443"},
		{target: "https://panel.example.com", want: "panel.example.com:443"},
		{target: "http://127.0.0.1:8080", want: "127.0.0.1:8080"},
		{target: "not-a-url", wantErr: true},
	}

	for _, tc := range cases {
		_, got, err := resolveControlHostPort(tc.target)
		if tc.wantErr {
			if err == nil {
				t.Errorf("resolveControlHostPort(%q) error = nil, want error", tc.target)
			}
			continue
		}
		if err != nil {
			t.Errorf("resolveControlHostPort(%q) unexpected error: %v", tc.target, err)
			continue
		}
		if got != tc.want {
			t.Errorf("resolveControlHostPort(%q) = %q, want %q", tc.target, got, tc.want)
		}
	}
}
