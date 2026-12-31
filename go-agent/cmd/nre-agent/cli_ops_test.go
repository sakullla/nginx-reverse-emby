package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
