package dockerproxy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"unicode"
)

type recordingRunner struct {
	dir    string
	args   []string
	output []byte
	err    error
}

func (runner *recordingRunner) Run(_ context.Context, dir string, args ...string) ([]byte, error) {
	runner.dir = dir
	runner.args = append([]string(nil), args...)
	return runner.output, runner.err
}

func TestValidateArgsAllowsOnlyManagedComposeCommandShapes(t *testing.T) {
	allowed := [][]string{
		{"info", "--format", "{{json .RegistryConfig.Mirrors}}"},
		{"stats", "--no-stream", "--no-trunc", "--format", "{{json .}}"},
		{"compose", "up", "-d", "--no-deps", "--wait", "--pull=never", "web", "worker"},
		{"compose", "config", "--quiet"},
		{"compose", "logs", "--timestamps", "--tail", "5000", "--since", "15m", "web"},
		{"image", "pull", "example/web@sha256:" + strings.Repeat("a", 64)},
		{"volume", "inspect-safe", "media_data"},
		{"network", "inspect-safe", "media_default"},
		{"container", "inspect-safe", "media-web-1"},
		{"workspace", "remove"},
		{"builder", "prune", "-f", "--keep-storage", "2GB"},
	}
	for _, args := range allowed {
		if err := validateArgs(args); err != nil {
			t.Fatalf("validateArgs(%q) = %v", args, err)
		}
	}
	denied := [][]string{
		{"info", "--host", "tcp://unrelated:2375"},
		{"run", "--privileged", "alpine"},
		{"compose", "-f", "/etc/passwd", "up"},
		{"compose", "restart", "../escape"},
		{"compose", "up", "-d", "--no-deps", "--wait", "--remove-orphans", "web"},
		{"compose", "config", "--quiet", "--format", "json"},
		{"compose", "logs", "--follow", "web"},
		{"compose", "logs", "--tail", "5001", "web"},
		{"compose", "logs", "--since", "2026-12-17T00:00:00Z;id"},
		{"image", "pull", "example/web:latest"},
		{"image", "rm", "--force", "nginx"},
		{"volume", "inspect", "media_data"},
		{"network", "inspect-safe", "../escape"},
		{"container", "stop", "0123456789a"},
		{"system", "prune", "-f"},
		{"builder", "prune", "-f", "--keep-storage", "0GB"},
	}
	for _, args := range denied {
		if err := validateArgs(args); err == nil {
			t.Fatalf("validateArgs(%q) succeeded", args)
		}
	}
}

func TestHandlerRejectsSymlinkWorkspaceRemoval(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation is not reliably available on Windows")
	}
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "media")); err != nil {
		t.Fatal(err)
	}
	handler := &handler{workspaceRoot: root, runner: &recordingRunner{}}
	if err := handler.removeWorkspace(Request{Args: []string{"workspace", "remove"}, AppID: "media"}); err == nil {
		t.Fatal("workspace remove followed a symlink")
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatalf("outside directory changed: %v", err)
	}
}

func TestComposeValidationOnlyReturnsBoundedRedactedDiagnostics(t *testing.T) {
	runner := &recordingRunner{}
	h := &handler{cookie: "secret", workspaceRoot: t.TempDir(), runner: runner}
	validate := func(input Request, status int) Response {
		t.Helper()
		data, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, proxyPath, bytes.NewReader(data))
		req.Header.Set(credentialHeader, h.cookie)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("status = %d, want %d", rec.Code, status)
		}
		if strings.Contains(rec.Body.String(), "LEAK_") {
			t.Fatal("credential leaked in compose response")
		}
		var result Response
		if status == http.StatusOK {
			if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
		}
		return result
	}
	input := Request{Args: []string{"compose", "config"}, AppID: "media", Compose: "services:\n  web:\n    ports: invalid\n", Env: "DB_PASS=LEAK_ENV\n"}
	validate(input, http.StatusBadRequest)
	if runner.args != nil {
		t.Fatal("invoked non-quiet config")
	}
	input.Args = append(input.Args, "--quiet")
	runner.output = []byte("\x1b[31minvalid port\x1b[0m LEAK_ENV\npostgres://admin:LEAK_URL@db.local:5432/app\nAuthorization: Bearer LEAK_TOKEN\n" + strings.Repeat("无效配置", 2000))
	runner.err = errors.New("exit status 15")
	failed := validate(input, http.StatusOK)
	out := string(failed.Output)
	if failed.ExitCode != 1 || failed.Error == "" || len(out) > maxComposeConfigErrorBytes || strings.Contains(out, "LEAK_") {
		t.Fatalf("expected bounded redacted diagnostic: exit=%d bytes=%d", failed.ExitCode, len(out))
	}
	for _, want := range []string{"invalid port", "postgres://[REDACTED]@db.local:5432/app", "Authorization: [REDACTED]"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing diagnostic %q", want)
		}
	}
	for _, r := range out {
		if r != '\n' && unicode.IsControl(r) {
			t.Fatalf("control character %U in output", r)
		}
	}
	input.Compose = "services:\n  web:\n    image: nginx:1.27\n"
	runner.err = nil
	runner.output = []byte("SECRET=LEAK_STDOUT")
	if result := validate(input, http.StatusOK); result.ExitCode != 0 || result.Error != "" || len(result.Output) != 0 {
		t.Fatal("compose config --quiet returned output on success")
	}
}
