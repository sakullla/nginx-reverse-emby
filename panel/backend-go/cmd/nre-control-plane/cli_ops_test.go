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

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
)

func TestStatusLogsAndDiagnoseSubcommands(t *testing.T) {
	healthSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"ok":true,"role":"master"}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer healthSrv.Close()

	dataDir := filepath.Join(t.TempDir(), "nre-panel")
	if err := config.EnsurePrivateDataDir(dataDir); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(dataDir, "logs", "control-plane.log")
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(logPath, []byte("line-1\nline-2\nline-3\nline-4\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	listenAddr := strings.TrimPrefix(healthSrv.URL, "http://")
	t.Setenv("NRE_CONTROL_PLANE_ADDR", listenAddr)
	t.Setenv("NRE_CONTROL_PLANE_DATA_DIR", dataDir)
	t.Setenv("NRE_PANEL_TOKEN", "")
	t.Setenv("NRE_REGISTER_TOKEN", "")
	t.Setenv("NRE_LOG_FILE", "")

	var statusOut bytes.Buffer
	if err := runStatusCommand(&statusOut, cliOptions{serviceName: "nre-panel"}, []string{"--json"}); err != nil {
		t.Fatalf("runStatusCommand(--json) error = %v", err)
	}
	var report statusReport
	if err := json.Unmarshal(statusOut.Bytes(), &report); err != nil {
		t.Fatalf("decode status json: %v\n%s", err, statusOut.String())
	}
	if !report.Health.Reachable || report.Health.StatusCode != http.StatusOK || !report.SetupMode {
		t.Fatalf("unexpected status report: %+v", report)
	}

	var logsOut bytes.Buffer
	if err := runLogsCommand(&logsOut, cliOptions{}, []string{"--data-dir", dataDir, "--lines", "2"}); err != nil {
		t.Fatalf("runLogsCommand error = %v", err)
	}
	if !strings.Contains(logsOut.String(), "line-3") || !strings.Contains(logsOut.String(), "line-4") || strings.Contains(logsOut.String(), "line-1") {
		t.Fatalf("unexpected logs output: %q", logsOut.String())
	}

	var diagOut bytes.Buffer
	if err := runDiagnoseCommand(&diagOut, cliOptions{}, []string{"--data-dir", dataDir, "--json"}); err != nil {
		t.Fatalf("runDiagnoseCommand error = %v\n%s", err, diagOut.String())
	}
	var diag diagnoseReport
	if err := json.Unmarshal(diagOut.Bytes(), &diag); err != nil {
		t.Fatalf("decode diagnose json: %v", err)
	}
	if !diag.Passed {
		t.Fatalf("expected diagnose Passed=true, got %+v", diag)
	}
}
