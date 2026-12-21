package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
)

func TestParseCLIArgsAndLoadEnvFile(t *testing.T) {
	opts, pos, err := parseCLIArgs([]string{"--env-file", `C:\ProgramData\nre-panel\panel.env`, "--service-name=custom-panel", "status", "--json"})
	if err != nil {
		t.Fatalf("parseCLIArgs error = %v", err)
	}
	if opts.envFile != `C:\ProgramData\nre-panel\panel.env` || opts.serviceName != "custom-panel" {
		t.Fatalf("opts = %+v", opts)
	}
	if len(pos) != 2 || pos[0] != "status" || pos[1] != "--json" {
		t.Fatalf("positional = %v", pos)
	}

	if _, _, err := parseCLIArgs([]string{"--env-file"}); err == nil {
		t.Fatal("expected error for missing --env-file value")
	}
	if _, _, err := parseCLIArgs([]string{"--service-name="}); err == nil {
		t.Fatal("expected error for empty --service-name value")
	}

	envPath := filepath.Join(t.TempDir(), "panel.env")
	content := "\uFEFF# comment\nexport NRE_TEST_A='C:\\ProgramData\\nre-panel'\nNRE_TEST_B=\"hello \\\"world\\\"\"\nNRE_TEST_EXISTING=from-file\n"
	if err := os.WriteFile(envPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NRE_TEST_EXISTING", "from-process")
	t.Cleanup(func() {
		_ = os.Unsetenv("NRE_TEST_A")
		_ = os.Unsetenv("NRE_TEST_B")
	})

	if err := loadEnvFile(envPath); err != nil {
		t.Fatalf("loadEnvFile error = %v", err)
	}
	if got := os.Getenv("NRE_TEST_A"); got != `C:\ProgramData\nre-panel` {
		t.Fatalf("NRE_TEST_A = %q", got)
	}
	if got := os.Getenv("NRE_TEST_B"); got != `hello "world"` {
		t.Fatalf("NRE_TEST_B = %q", got)
	}
	if got := os.Getenv("NRE_TEST_EXISTING"); got != "from-process" {
		t.Fatalf("process env should take precedence, got %q", got)
	}
}

func TestRotatingLogWriterRotatesAndCleanupRemovesOldBinaries(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "logs", "control-plane.log")
	w, err := openRotatingLogWriter(logPath, 32)
	if err != nil {
		t.Fatalf("openRotatingLogWriter error = %v", err)
	}
	defer w.Close()

	if _, err := w.Write([]byte("first-line-0123456789\n")); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("second-line-triggers-rotation\n")); err != nil {
		t.Fatal(err)
	}
	_ = w.Close()

	backup, err := os.ReadFile(logPath + ".1")
	if err != nil || !strings.Contains(string(backup), "first-line") {
		t.Fatalf("backup = %q err=%v", string(backup), err)
	}
	current, err := os.ReadFile(logPath)
	if err != nil || !strings.Contains(string(current), "second-line") {
		t.Fatalf("current = %q err=%v", string(current), err)
	}

	exe := filepath.Join(dir, "nre-control-plane.exe")
	for _, p := range []string{exe, exe + ".old", exe + ".old.123"} {
		if err := os.WriteFile(p, []byte("bin"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cleanupStaleOldFilesForExecutable(exe)
	if _, err := os.Stat(exe); err != nil {
		t.Fatalf("active exe was removed: %v", err)
	}
	for _, old := range []string{exe + ".old", exe + ".old.123"} {
		if _, err := os.Stat(old); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("stale file %s still exists", old)
		}
	}
}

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

func TestDiagnoseDetectsOccupiedPortAndClassifyListenErrorHints(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	dataDir := filepath.Join(t.TempDir(), "nre-panel")
	if err := config.EnsurePrivateDataDir(dataDir); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NRE_CONTROL_PLANE_ADDR", ln.Addr().String())
	t.Setenv("NRE_CONTROL_PLANE_DATA_DIR", dataDir)
	t.Setenv("NRE_PANEL_TOKEN", "")
	t.Setenv("NRE_REGISTER_TOKEN", "")

	var out bytes.Buffer
	err = runDiagnoseCommand(&out, cliOptions{}, []string{"--data-dir", dataDir})
	if err == nil {
		t.Fatalf("expected diagnose failure when port is occupied by non-HTTP listener, output:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "listen_endpoint") {
		t.Fatalf("missing listen_endpoint check in output:\n%s", out.String())
	}

	code, hint := classifyListenErrorByMessage("0.0.0.0:80", "listen tcp 0.0.0.0:80: bind: An attempt was made to access a socket in a way forbidden by its access permissions.")
	if code == "" || !strings.Contains(hint, "excludedportrange") {
		t.Fatalf("unexpected access denied classification: code=%q hint=%q", code, hint)
	}
	code, hint = classifyListenErrorByMessage("0.0.0.0:443", "listen tcp 0.0.0.0:443: bind: Only one usage of each socket address is normally permitted.")
	if code == "" || !strings.Contains(hint, "HTTP.sys") {
		t.Fatalf("unexpected port 443 in-use classification: code=%q hint=%q", code, hint)
	}
}

func TestDiagnoseFailsWhenNonNREHTTPServerOccupiesPort(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
	}{
		{name: "404 from IIS/HTTP.sys or other web server", status: http.StatusNotFound, body: "404 page not found"},
		{name: "200 from unrelated service", status: http.StatusOK, body: `{"status":"up"}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			foreignSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer foreignSrv.Close()

			dataDir := filepath.Join(t.TempDir(), "nre-panel")
			if err := config.EnsurePrivateDataDir(dataDir); err != nil {
				t.Fatal(err)
			}
			listenAddr := strings.TrimPrefix(foreignSrv.URL, "http://")
			t.Setenv("NRE_CONTROL_PLANE_ADDR", listenAddr)
			t.Setenv("NRE_CONTROL_PLANE_DATA_DIR", dataDir)
			t.Setenv("NRE_PANEL_TOKEN", "")
			t.Setenv("NRE_REGISTER_TOKEN", "")

			var statusOut bytes.Buffer
			if err := runStatusCommand(&statusOut, cliOptions{}, []string{"--json"}); err != nil {
				t.Fatalf("runStatusCommand error = %v", err)
			}
			var sr statusReport
			if err := json.Unmarshal(statusOut.Bytes(), &sr); err != nil {
				t.Fatalf("decode status json: %v", err)
			}
			if sr.Health.Reachable {
				t.Fatalf("non-NRE server must not be reported healthy: %+v", sr.Health)
			}

			var diagOut bytes.Buffer
			err := runDiagnoseCommand(&diagOut, cliOptions{}, []string{"--data-dir", dataDir, "--json"})
			if err == nil {
				t.Fatalf("expected diagnose to fail when port is occupied by non-NRE HTTP server, got:\n%s", diagOut.String())
			}
			var dr diagnoseReport
			if err := json.Unmarshal(diagOut.Bytes(), &dr); err != nil {
				t.Fatalf("decode diagnose json: %v\n%s", err, diagOut.String())
			}
			var listenCheck *diagnoseCheck
			for i := range dr.Checks {
				if dr.Checks[i].Name == "listen_endpoint" {
					listenCheck = &dr.Checks[i]
					break
				}
			}
			if listenCheck == nil || listenCheck.Status != "fail" {
				t.Fatalf("expected listen_endpoint fail check, got %+v", dr.Checks)
			}
			if !strings.Contains(strings.ToLower(listenCheck.Hint), "already in use") {
				t.Fatalf("expected port-in-use hint, got %q", listenCheck.Hint)
			}
		})
	}
}
