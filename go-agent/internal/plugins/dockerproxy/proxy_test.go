package dockerproxy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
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

func TestEligibleRequiresScopedRevocableHandleGrant(t *testing.T) {
	if !Eligible([]model.PluginGrantProjection{{Name: "event.emit"}, {Name: RequiredGrant, ResourceKind: RequiredResourceKind, ResourceID: RequiredResourceID}}) {
		t.Fatal("scoped Docker Compose grant was rejected")
	}
	if Eligible([]model.PluginGrantProjection{{Name: RequiredGrant}}) || Eligible([]model.PluginGrantProjection{{Name: RequiredGrant, ResourceKind: RequiredResourceKind, ResourceID: "other"}}) {
		t.Fatal("Docker command proxy accepted an unscoped or unrelated grant")
	}
}

func TestWorkspaceDirectoryBindingIsWritableWorkspaceRoot(t *testing.T) {
	root := filepath.Join(t.TempDir(), "instance")
	binding := WorkspaceDirectoryBinding(root)
	if binding.HostPath != filepath.Clean(root) || binding.GuestPath != filepath.Clean(root) || binding.ReadOnly {
		t.Fatalf("workspace binding = %+v", binding)
	}
}

func TestGuestEnvironmentIncludesDockerAppWorkDir(t *testing.T) {
	root := filepath.Clean(t.TempDir())
	env := guestEnvironment(root)
	want := []string{
		CLIEnv + "=" + guestCLIPath,
		EndpointEnv + "=unix:" + guestEndpointPath,
		WorkDirEnv + "=" + root,
	}
	if !reflect.DeepEqual(env, want) {
		t.Fatalf("guest environment = %q want %q", env, want)
	}
}

func TestValidateArgsAllowsOnlyManagedComposeCommandShapes(t *testing.T) {
	allowed := [][]string{
		{"version", "--format", "{{.Server.Version}}"},
		{"info", "--format", "{{json .RegistryConfig.Mirrors}}"},
		{"info"},
		{"info", "--format", "{{json .}}"},
		{"info", "-f", "{{json .RegistryConfig}}"},
		{"info", "--format=json"},
		{"info", "-f={{.ServerVersion}}"},
		{"ps", "--all", "--format", "{{json .}}"},
		{"stats", "--no-stream", "--no-trunc", "--format", "{{json .}}"},
		{"compose", "up", "-d"},
		{"compose", "config", "--quiet"},
		{"compose", "start", "web"},
		{"compose", "stop", "web", "worker"},
		{"compose", "restart", "web"},
		{"compose", "pull", "web", "worker"},
		{"compose", "up", "-d", "--no-deps", "--wait", "web"},
		{"compose", "up", "-d", "--no-deps", "--wait", "--pull=never", "web", "worker"},
		{"compose", "up", "-d", "--no-deps", "--force-recreate", "web"},
		{"compose", "up", "-d", "--no-deps", "--force-recreate", "--wait", "web", "worker"},
		{"compose", "ps", "--all", "--format=json", "web"},
		{"compose", "images", "--format=json", "web"},
		{"image", "ls", "--format", "{{json .}}"},
		{"image", "rm", "nginx"},
		{"image", "rm", "ghcr.io/org/app:1.2.3"},
		{"image", "pull", "example/web@sha256:" + strings.Repeat("a", 64)},
		{"volume", "ls", "--format", "{{json .}}"},
		{"volume", "inspect-safe", "media_data"},
		{"volume", "inspect-safe", "vol_1", "vol-2.data"},
		{"network", "ls", "--format", "{{json .}}"},
		{"network", "inspect-safe", "media_default"},
		{"network", "inspect-safe", "0123456789abcdef", "bridge"},
		{"container", "stop", "0123456789ab"},
		{"container", "stop", strings.Repeat("a", 64)},
		{"container", "inspect-safe", "0123456789ab"},
		{"container", "inspect-safe", "media-web-1", "0123456789abcdef"},
		{"compose", "logs"},
		{"compose", "logs", "web"},
		{"compose", "logs", "--no-color"},
		{"compose", "logs", "--no-color", "web"},
		{"compose", "logs", "--timestamps", "--tail", "500", "--since", "15m", "web"},
		{"compose", "logs", "--no-color", "--timestamps", "--tail", "1", "--since", "2026-12-17T12:00:00Z"},
		{"compose", "logs", "--tail", "5000", "--since", "2026-12-17T12:00:00.123456+08:00", "web"},
		{"compose", "logs", "--until", "10m"},
		{"compose", "logs", "--timestamps", "--since", "1h", "--until", "10m", "web"},
		{"compose", "logs", "--no-color", "--timestamps", "--tail", "200", "--since", "2026-12-20T00:00:00Z", "--until", "2026-12-20T01:00:00.5+08:00", "web"},
		{"workspace", "remove"},
		{"system", "df"},
		{"image", "inspect", "--format", "{{if .RepoDigests}}{{index .RepoDigests 0}}{{else}}{{.Id}}{{end}}", "nginx:latest"},
		{"image", "inspect", "--format", "{{.Architecture}}\n{{if .RepoDigests}}{{index .RepoDigests 0}}{{else}}{{.Id}}{{end}}", "example/worker:latest"},
		{"image", "inspect", "nginx:latest"},
		{"image", "inspect", "nginx:latest", "example/worker:latest"},
		{"image", "inspect", "-f", "{{json .}}", "nginx:latest"},
		{"image", "inspect", "nginx:latest", "--format={{json .Config.Labels}}"},
		{"image", "inspect", "--format", "{{.Architecture}}\n{{json .}}", "nginx:latest"},
		{"image", "prune", "-f"},
		{"builder", "prune", "-f", "--keep-storage", "2GB"},
		{"builder", "prune", "-f", "--keep-storage", "2G"},
		{"builder", "prune", "-f", "--keep-storage", "512MB"},
		{"buildx", "imagetools", "inspect", "--format", "{{.Manifest.Digest}}", "nginx:latest"},
		{"manifest", "inspect", "--verbose", "nginx:latest"},
	}
	for _, args := range allowed {
		if err := validateArgs(args); err != nil {
			t.Fatalf("validateArgs(%q) = %v", args, err)
		}
	}
	denied := [][]string{
		{"info", "--format"},
		{"info", "--host", "tcp://unrelated:2375"},
		{"info", "--format", "{{json .RegistryConfig.Mirrors}}", "--debug"},
		{"image", "inspect", "--format", "{{json .}}"},
		{"image", "inspect", "nginx:latest", "--format"},
		{"image", "inspect", "--host=tcp://unrelated:2375", "nginx:latest"},
		{"run", "--privileged", "alpine"},
		{"compose", "-f", "/etc/passwd", "up"},
		{"compose", "pull", "--ignore-pull-failures"},
		{"compose", "start", "--no-deps", "web"},
		{"compose", "stop", "-t", "0", "web"},
		{"compose", "restart", "../escape"},
		{"compose", "down", "web"},
		{"compose", "config"},
		{"compose", "config", "-q"},
		{"compose", "config", "--quiet", "web"},
		{"compose", "config", "--quiet", "--format", "json"},
		{"compose", "config", "--services"},
		{"compose", "config", "--volumes"},
		{"compose", "config", "--no-interpolate"},
		{"compose", "up", "-d", "--no-deps", "--wait", "--pull=never"},
		{"compose", "up", "-d", "--no-deps", "--wait", "--remove-orphans", "web"},
		{"compose", "up", "-d", "--no-deps", "--force-recreate"},
		{"compose", "up", "-d", "--no-deps", "--force-recreate", "--wait"},
		{"compose", "up", "-d", "--no-deps", "--force-recreate", "--remove-orphans", "web"},
		{"compose", "up", "-d", "--no-deps", "--force-recreate", "--pull=never", "web"},
		{"compose", "up", "-d", "--force-recreate", "web"},
		{"compose", "logs", "--follow", "web"},
		{"compose", "logs", "-f", "web"},
		{"compose", "logs", "--tail", "0", "web"},
		{"compose", "logs", "--tail", "010", "web"},
		{"compose", "logs", "--tail", "5001", "web"},
		{"compose", "logs", "--tail", "-1", "web"},
		{"compose", "logs", "--tail", "all", "web"},
		{"compose", "logs", "--tail"},
		{"compose", "logs", "--tail=200", "web"},
		{"compose", "logs", "--since"},
		{"compose", "logs", "--since", "10000s"},
		{"compose", "logs", "--since", "-10m"},
		{"compose", "logs", "--since", "10M"},
		{"compose", "logs", "--since", "1700000000"},
		{"compose", "logs", "--since", "2026-12-17"},
		{"compose", "logs", "--since", "2026-12-17T00:00:00Z;id"},
		{"compose", "logs", "--no-color", "--no-color"},
		{"compose", "logs", "--timestamps", "--timestamps"},
		{"compose", "logs", "--tail", "10", "--tail", "20"},
		{"compose", "logs", "--since", "5m", "--since", "10m"},
		{"compose", "logs", "--until"},
		{"compose", "logs", "--until=10m"},
		{"compose", "logs", "--until=10m", "web"},
		{"compose", "logs", "--until", "10000s"},
		{"compose", "logs", "--until", "-10m"},
		{"compose", "logs", "--until", "10M"},
		{"compose", "logs", "--until", "1700000000"},
		{"compose", "logs", "--until", "2026-12-20"},
		{"compose", "logs", "--until", "2026-12-20T00:00:00Z;id"},
		{"compose", "logs", "--until", "5m", "--until", "10m"},
		{"compose", "logs", "web", "--until", "10m"},
		{"compose", "logs", "web", "--no-color"},
		{"compose", "logs", "web", "worker"},
		{"compose", "ps", "--all", "--format=json", "../web"},
		{"compose", "images", "--format=json", "--quiet"},
		{"compose", "images", "--format=json", "web", "worker"},
		{"stats"},
		{"stats", "--no-stream"},
		{"stats", "--no-stream", "--format", "{{json .}}"},
		{"stats", "--no-stream", "--no-trunc", "--format", "{{.CPUPerc}}"},
		{"stats", "--no-stream", "--no-trunc", "--format", "{{json .}}", "extra"},
		{"image", "ls"},
		{"image", "ls", "-a", "--format", "{{json .}}"},
		{"image", "ls", "--format", "{{.ID}}"},
		{"image", "pull", "example/web:latest"},
		{"image", "pull", "example/web@sha256:" + strings.Repeat("z", 64)},
		{"image", "rm"},
		{"image", "rm", "-f", "nginx"},
		{"image", "rm", "--force", "nginx"},
		{"image", "rm", "nginx", "alpine"},
		{"image", "rm", "-f"},
		{"image", "prune", "-a"},
		{"image", "prune", "-af"},
		{"image", "prune", "-f", "--all"},
		{"system", "df", "-v"},
		{"system", "prune", "-f"},
		{"builder", "prune", "-f"},
		{"builder", "prune", "-f", "--keep-storage", "0"},
		{"builder", "prune", "-f", "--keep-storage", "0GB"},
		{"builder", "prune", "-f", "--keep-storage", "2"},
		{"builder", "prune", "-f", "--keep-storage", "2B"},
		{"volume", "ls"},
		{"volume", "ls", "-q"},
		{"volume", "inspect", "media_data"},
		{"volume", "inspect-safe"},
		{"volume", "inspect-safe", "--format", "{{json .}}", "media_data"},
		{"volume", "inspect-safe", "../escape"},
		{"volume", "inspect-safe", ".hidden"},
		{"volume", "create", "data"},
		{"volume", "rm", "data"},
		{"volume", "prune", "-f"},
		{"network", "ls"},
		{"network", "ls", "-q"},
		{"network", "create", "net1"},
		{"network", "rm", "net1"},
		{"network", "prune", "-f"},
		{"network", "connect", "bridge", "0123456789ab"},
		{"network", "disconnect", "bridge", "0123456789ab"},
		{"network", "inspect", "bridge"},
		{"network", "inspect-safe"},
		{"network", "inspect-safe", "--format", "{{json .}}", "bridge"},
		{"network", "inspect-safe", "../escape"},
		{"network", "inspect-safe", "/bridge"},
		{"load"},
		{"image", "load"},
		{"image", "load", "-i", "image.tar"},
		{"container", "stop"},
		{"container", "stop", "0123456789a"},
		{"container", "stop", strings.Repeat("a", 65)},
		{"container", "stop", "media-web-1"},
		{"container", "stop", "-t", "0", "0123456789ab"},
		{"container", "stop", "0123456789ab", "fedcba987654"},
		{"container", "rm", "0123456789ab"},
		{"container", "kill", "0123456789ab"},
		{"container", "exec", "0123456789ab", "sh"},
		{"container", "inspect", "0123456789ab"},
		{"container", "inspect-safe"},
		{"container", "inspect-safe", "--format", "{{json .}}", "0123456789ab"},
		{"container", "inspect-safe", "../escape"},
		{"container", "inspect-safe", "/media-web-1"},
		{"inspect", "0123456789ab"},
		{"exec", "0123456789ab", "sh"},
		{"version", "--format", "{{json .}}"},
		{"ps"},
		{"ps", "--all"},
		{"ps", "-a", "--format", "{{json .}}"},
		{"ps", "--all", "-f", "{{json .}}"},
		{"ps", "--all", "--format={{json .}}"},
		{"ps", "--all", "--format=json"},
		{"ps", "--format", "{{json .}}", "--all"},
		{"ps", "--all", "--format", "{{.ID}}"},
		{"ps", "--all", "--format", "{{json .}}", "--quiet"},
		{"ps", "--all", "--format", "{{json .}}", "--filter", "status=running"},
		{"ps", "--all", "--format", "{{json .}}\n"},
		{"ps", "--host", "tcp://unrelated:2375", "--all", "--format", "{{json .}}"},
		{"ps", "-aq", "--filter", "ancestor=nginx"},
		{"manifest", "inspect", "--verbose", "-bad"},
	}
	for _, args := range denied {
		if err := validateArgs(args); err == nil {
			t.Fatalf("validateArgs(%q) succeeded", args)
		}
	}
}

func TestHandlerRemovesOnlyManagedWorkspace(t *testing.T) {
	root := t.TempDir()
	managed := filepath.Join(root, "media")
	other := filepath.Join(root, "other")
	for _, path := range []string{managed, other} {
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(path, "compose.yaml"), []byte("services: {}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	handler := &handler{workspaceRoot: root, runner: &recordingRunner{}}
	request := Request{Args: []string{"workspace", "remove"}, AppID: "media"}
	if err := handler.removeWorkspace(request); err != nil {
		t.Fatalf("remove workspace: %v", err)
	}
	if _, err := os.Stat(managed); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("managed workspace still exists: %v", err)
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatalf("sibling workspace was removed: %v", err)
	}
	if err := handler.removeWorkspace(request); err != nil {
		t.Fatalf("idempotent remove workspace: %v", err)
	}
	if err := handler.removeWorkspace(Request{Args: request.Args, AppID: "other", Compose: "services: {}"}); err == nil {
		t.Fatal("workspace remove accepted compose content")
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

func TestHandlerServesWorkspaceRemovalWithoutDocker(t *testing.T) {
	root := t.TempDir()
	workspace := filepath.Join(root, "media")
	if err := os.Mkdir(workspace, 0o700); err != nil {
		t.Fatal(err)
	}
	runner := &recordingRunner{}
	handler := &handler{cookie: "secret", workspaceRoot: root, runner: runner}
	payload, err := json.Marshal(Request{Args: []string{"workspace", "remove"}, AppID: "media"})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, proxyPath, bytes.NewReader(payload))
	request.Header.Set(credentialHeader, "secret")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("workspace remove status=%d body=%s", response.Code, response.Body.String())
	}
	if runner.args != nil {
		t.Fatalf("workspace remove invoked Docker: %q", runner.args)
	}
	if _, err := os.Stat(workspace); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("workspace still exists: %v", err)
	}
}

func TestCleanupWorkspaceTombstonesKeepsApplications(t *testing.T) {
	root := t.TempDir()
	tombstone := filepath.Join(root, workspaceTombstonePrefix+"abandoned")
	application := filepath.Join(root, "media")
	for _, path := range []string{tombstone, application} {
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := cleanupWorkspaceTombstones(root); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(tombstone); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("tombstone still exists: %v", err)
	}
	if _, err := os.Stat(application); err != nil {
		t.Fatalf("application workspace was removed: %v", err)
	}
}

func TestHandlerPreparesManagedComposeWorkspace(t *testing.T) {
	root := t.TempDir()
	runner := &recordingRunner{output: []byte("ok")}
	handler := &handler{workspaceRoot: root, runner: runner}
	dir, err := handler.prepare(Request{Args: []string{"compose", "up", "-d"}, AppID: "media", Compose: "services:\n  web:\n    image: nginx\n", Env: "DATABASE_PASSWORD=test-only-secret\n"})
	if err != nil {
		t.Fatal(err)
	}
	if dir != filepath.Join(root, "media") {
		t.Fatalf("workspace = %q", dir)
	}
	payload, err := os.ReadFile(filepath.Join(dir, "compose.yaml"))
	if err != nil || !strings.Contains(string(payload), "image: nginx") {
		t.Fatalf("compose payload = %q error=%v", payload, err)
	}
	environment, err := os.ReadFile(filepath.Join(dir, ".env"))
	if err != nil || string(environment) != "DATABASE_PASSWORD=test-only-secret\n" {
		t.Fatalf("environment=%q error=%v", environment, err)
	}
	if info, err := os.Stat(filepath.Join(dir, ".env")); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o640 {
		t.Fatalf("environment mode=%v error=%v", info, err)
	}
	if info, err := os.Stat(filepath.Join(dir, "compose.yaml")); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o644 {
		t.Fatalf("compose mode=%v error=%v", info, err)
	}
	if _, err := handler.prepare(Request{Args: []string{"compose", "start"}, AppID: "../escape"}); err == nil {
		t.Fatal("workspace escape was accepted")
	}
	if _, err := handler.prepare(Request{Args: []string{"compose", "images", "--format=json", "web"}, AppID: "media", Compose: "replacement"}); err != nil {
		t.Fatal(err)
	}
	actual, err := os.ReadFile(filepath.Join(dir, "compose.yaml"))
	if err != nil || string(actual) != string(payload) {
		t.Fatal("read-only image query rewrote the Compose workspace")
	}
}

func TestHandlerReplacesEmptyFileBindDirectory(t *testing.T) {
	root := t.TempDir()
	app := filepath.Join(root, "media")
	if err := os.MkdirAll(filepath.Join(app, "config.yaml"), 0o755); err != nil {
		t.Fatal(err)
	}
	handler := &handler{workspaceRoot: root, runner: &recordingRunner{}}
	dir, err := handler.prepare(Request{
		Args: []string{"compose", "up", "-d"}, AppID: "media",
		Compose: "services:\n  web:\n    image: nginx\n    volumes:\n      - ./config.yaml:/app/config.yaml\n",
	})
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if info.IsDir() {
		t.Fatal("empty config.yaml directory was not replaced with a file")
	}
}

func TestHandlerKeepsEmptyDotDirectoryBinds(t *testing.T) {
	root := t.TempDir()
	app := filepath.Join(root, "danmu-api")
	if err := os.MkdirAll(filepath.Join(app, ".chche"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(app, ".env"), 0o755); err != nil {
		t.Fatal(err)
	}
	handler := &handler{workspaceRoot: root, runner: &recordingRunner{}}
	dir, err := handler.prepare(Request{
		Args: []string{"compose", "up", "-d"}, AppID: "danmu-api",
		Compose: "services:\n  api:\n    image: nginx\n    volumes:\n      - ./.chche:/app/.cache\n      - ./.env:/app/config/.env\n",
	})
	if err != nil {
		t.Fatal(err)
	}
	cacheInfo, err := os.Lstat(filepath.Join(dir, ".chche"))
	if err != nil {
		t.Fatal(err)
	}
	if !cacheInfo.IsDir() {
		t.Fatal("empty .chche directory was replaced with a file")
	}
	envInfo, err := os.Lstat(filepath.Join(dir, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	if envInfo.IsDir() {
		t.Fatal("empty .env directory was not replaced with a file")
	}
}

func TestHandlerRunsValidatedCommandAndBoundsErrors(t *testing.T) {
	runner := &recordingRunner{output: []byte("29.7.2\n")}
	handler := &handler{workspaceRoot: t.TempDir(), runner: runner}
	dir, err := handler.prepare(Request{Args: []string{"version", "--format", "{{.Server.Version}}"}})
	if err != nil || dir != "" {
		t.Fatalf("prepare version = (%q, %v)", dir, err)
	}
	output, err := runner.Run(t.Context(), dir, "version", "--format", "{{.Server.Version}}")
	if err != nil || string(output) != "29.7.2\n" || !reflect.DeepEqual(runner.args, []string{"version", "--format", "{{.Server.Version}}"}) {
		t.Fatalf("runner = output %q args %q error %v", output, runner.args, err)
	}
	long := errors.New(strings.Repeat("x", 1024))
	if len(boundedError(long)) != 512 {
		t.Fatal("boundedError did not cap host error text")
	}
}

func TestHandlerReturnsBoundedRecentLogsWithoutLosingANSI(t *testing.T) {
	for _, service := range []string{"", "web"} {
		t.Run(service, func(t *testing.T) {
			colored := "\x1b[1;34m最新日志\x1b[0m\n"
			runner := &recordingRunner{output: []byte(strings.Repeat("old log\n", maxOutputBytes/4) + colored)}
			handler := &handler{cookie: "secret", workspaceRoot: t.TempDir(), runner: runner}
			args := []string{"compose", "logs", "--no-color"}
			if service != "" {
				args = append(args, service)
			}
			payload, _ := json.Marshal(Request{Args: args, AppID: "media", Compose: "services: {}\n"})
			request := httptest.NewRequest(http.MethodPost, proxyPath, bytes.NewReader(payload))
			request.Header.Set(credentialHeader, "secret")
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			var result Response
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if result.ExitCode != 0 || result.Error != "" || len(result.Output) > maxLogSnapshotBytes || !bytes.HasSuffix(result.Output, []byte(colored)) {
				t.Fatalf("logs status=%d error=%q bytes=%d", result.ExitCode, result.Error, len(result.Output))
			}
			want := []string{"compose", "logs", "--no-color", "--tail", "200"}
			if service != "" {
				want = append(want, service)
			}
			if !reflect.DeepEqual(runner.args, want) {
				t.Fatalf("logs command = %q, want %q", runner.args, want)
			}
		})
	}
}

func TestHandlerAllowsDiskCleanupCommands(t *testing.T) {
	allowed := [][]string{
		{"system", "df"},
		{"image", "prune", "-f"},
		{"builder", "prune", "-f", "--keep-storage", "2GB"},
	}
	for _, args := range allowed {
		runner := &recordingRunner{output: []byte("ok")}
		handler := &handler{cookie: "secret", workspaceRoot: t.TempDir(), runner: runner}
		payload, err := json.Marshal(Request{Args: args})
		if err != nil {
			t.Fatal(err)
		}
		request := httptest.NewRequest(http.MethodPost, proxyPath, bytes.NewReader(payload))
		request.Header.Set(credentialHeader, "secret")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusOK {
			t.Fatalf("disk-cleanup %q status=%d body=%s", args, response.Code, response.Body.String())
		}
		if !reflect.DeepEqual(runner.args, args) {
			t.Fatalf("disk-cleanup runner args=%q want %q", runner.args, args)
		}
	}
	denied := [][]string{
		{"system", "df", "-v"},
		{"image", "prune", "-a"},
		{"builder", "prune", "-f"},
		{"builder", "prune", "-f", "--keep-storage", "0GB"},
		{"builder", "prune", "-f", "--keep-storage", "2B"},
		{"volume", "prune", "-f"},
	}
	for _, args := range denied {
		handler := &handler{cookie: "secret", workspaceRoot: t.TempDir(), runner: &recordingRunner{}}
		payload, err := json.Marshal(Request{Args: args})
		if err != nil {
			t.Fatal(err)
		}
		request := httptest.NewRequest(http.MethodPost, proxyPath, bytes.NewReader(payload))
		request.Header.Set(credentialHeader, "secret")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "Docker command is not allowed") {
			t.Fatalf("denied %q status=%d body=%s", args, response.Code, response.Body.String())
		}
	}
}

func TestValidKeepStorageAcceptsPositiveSizedUnits(t *testing.T) {
	for _, value := range []string{"2GB", "2G", "2GiB", "512MB", "1GB"} {
		if !validKeepStorage(value) {
			t.Fatalf("validKeepStorage(%q) = false", value)
		}
	}
	for _, value := range []string{"", "0", "0GB", "2", "2B", "1B", "-2GB", "2.5GB", "2 GB"} {
		if validKeepStorage(value) {
			t.Fatalf("validKeepStorage(%q) = true", value)
		}
	}
}

func TestHandlerAllowsExactReadOnlyDockerPSAndRejectsVariantsAndWorkspaceMutations(t *testing.T) {
	exactArgs := []string{"ps", "--all", "--format", "{{json .}}"}

	t.Run("exact read-only ps executes without workspace dir", func(t *testing.T) {
		root := t.TempDir()
		snapshot := []byte("{\"ID\":\"abc\",\"Names\":\"media-web-1\",\"State\":\"running\"}\n")
		runner := &recordingRunner{output: snapshot}
		handler := &handler{cookie: "secret", workspaceRoot: root, runner: runner}
		payload, err := json.Marshal(Request{Args: exactArgs})
		if err != nil {
			t.Fatal(err)
		}
		request := httptest.NewRequest(http.MethodPost, proxyPath, bytes.NewReader(payload))
		request.Header.Set(credentialHeader, "secret")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusOK {
			t.Fatalf("ps status=%d body=%s", response.Code, response.Body.String())
		}
		var result Response
		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		if result.ExitCode != 0 || result.Error != "" || !bytes.Equal(result.Output, snapshot) {
			t.Fatalf("ps response = %+v, want output %q", result, snapshot)
		}
		if runner.dir != "" {
			t.Fatalf("ps runner dir = %q, want empty", runner.dir)
		}
		if !reflect.DeepEqual(runner.args, exactArgs) {
			t.Fatalf("ps runner args = %q, want %q", runner.args, exactArgs)
		}
		entries, err := os.ReadDir(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 0 {
			t.Fatalf("read-only ps created workspace entries: %v", entries)
		}
	})

	t.Run("disallowed ps flags and formats are rejected", func(t *testing.T) {
		denied := [][]string{
			{"ps"},
			{"ps", "--all"},
			{"ps", "-a", "--format", "{{json .}}"},
			{"ps", "--all", "-f", "{{json .}}"},
			{"ps", "--all", "--format={{json .}}"},
			{"ps", "--all", "--format=json"},
			{"ps", "--format", "{{json .}}", "--all"},
			{"ps", "--all", "--format", "{{.ID}}"},
			{"ps", "--all", "--format", "{{json .}}", "--quiet"},
			{"ps", "--all", "--format", "{{json .}}", "--no-trunc"},
			{"ps", "--all", "--format", "{{json .}}", "--filter", "status=running"},
			{"ps", "--all", "--format", "{{json .}}\n"},
			{"ps", "--all", "--format", " {{json .}} "},
			{"ps", "--host", "tcp://unrelated:2375", "--all", "--format", "{{json .}}"},
			{"ps", "-aq", "--filter", "ancestor=nginx"},
		}
		for _, args := range denied {
			runner := &recordingRunner{}
			handler := &handler{cookie: "secret", workspaceRoot: t.TempDir(), runner: runner}
			payload, err := json.Marshal(Request{Args: args})
			if err != nil {
				t.Fatal(err)
			}
			request := httptest.NewRequest(http.MethodPost, proxyPath, bytes.NewReader(payload))
			request.Header.Set(credentialHeader, "secret")
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != http.StatusBadRequest {
				t.Fatalf("denied ps %q status=%d body=%s", args, response.Code, response.Body.String())
			}
			if runner.args != nil {
				t.Fatalf("denied ps %q invoked runner with %q", args, runner.args)
			}
		}
	})

	t.Run("ps with workspace fields is rejected without mutating workspace", func(t *testing.T) {
		root := t.TempDir()
		existingApp := filepath.Join(root, "media")
		if err := os.MkdirAll(existingApp, 0o700); err != nil {
			t.Fatal(err)
		}
		originalCompose := "services:\n  web:\n    image: nginx:1.25\n"
		if err := os.WriteFile(filepath.Join(existingApp, "compose.yaml"), []byte(originalCompose), 0o644); err != nil {
			t.Fatal(err)
		}
		requests := []Request{
			{Args: exactArgs, AppID: "media"},
			{Args: exactArgs, Compose: "services:\n  evil:\n    image: alpine\n"},
			{Args: exactArgs, Env: "SECRET=injected\n"},
			{Args: exactArgs, AppID: "media", Compose: "services:\n  evil:\n    image: alpine\n", Env: "SECRET=injected\n"},
			{Args: exactArgs, AppID: "new-app", Compose: "services:\n  evil:\n    image: alpine\n"},
		}
		for _, req := range requests {
			runner := &recordingRunner{}
			handler := &handler{cookie: "secret", workspaceRoot: root, runner: runner}
			payload, err := json.Marshal(req)
			if err != nil {
				t.Fatal(err)
			}
			request := httptest.NewRequest(http.MethodPost, proxyPath, bytes.NewReader(payload))
			request.Header.Set(credentialHeader, "secret")
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "Docker non-compose command included workspace data") {
				t.Fatalf("ps workspace mutation %+v status=%d body=%s", req, response.Code, response.Body.String())
			}
			if runner.args != nil {
				t.Fatalf("ps workspace mutation %+v invoked runner with %q", req, runner.args)
			}
		}
		actualCompose, err := os.ReadFile(filepath.Join(existingApp, "compose.yaml"))
		if err != nil || string(actualCompose) != originalCompose {
			t.Fatalf("existing compose.yaml modified: %q err=%v", actualCompose, err)
		}
		if _, err := os.Stat(filepath.Join(existingApp, ".env")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("unexpected .env created: %v", err)
		}
		if _, err := os.Stat(filepath.Join(root, "new-app")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("unexpected new-app directory created: %v", err)
		}
	})
}

func TestHandlerComposeLogsNormalizationAndTruncation(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want []string
	}{
		{
			name: "bare logs injects default tail",
			args: []string{"compose", "logs"},
			want: []string{"compose", "logs", "--tail", "200"},
		},
		{
			name: "service only injects default tail before service",
			args: []string{"compose", "logs", "web"},
			want: []string{"compose", "logs", "--tail", "200", "web"},
		},
		{
			name: "since without service appends default tail after since value",
			args: []string{"compose", "logs", "--timestamps", "--since", "15m"},
			want: []string{"compose", "logs", "--timestamps", "--since", "15m", "--tail", "200"},
		},
		{
			name: "since with RFC3339 and service injects tail before service",
			args: []string{"compose", "logs", "--timestamps", "--since", "2026-12-17T12:00:00.123Z", "web"},
			want: []string{"compose", "logs", "--timestamps", "--since", "2026-12-17T12:00:00.123Z", "--tail", "200", "web"},
		},
		{
			name: "explicit tail is preserved without duplicate injection",
			args: []string{"compose", "logs", "--no-color", "--tail", "500", "web"},
			want: []string{"compose", "logs", "--no-color", "--tail", "500", "web"},
		},
		{
			name: "explicit max tail without service is preserved",
			args: []string{"compose", "logs", "--tail", "5000"},
			want: []string{"compose", "logs", "--tail", "5000"},
		},
		{
			name: "until without service appends default tail",
			args: []string{"compose", "logs", "--since", "1h", "--until", "10m"},
			want: []string{"compose", "logs", "--since", "1h", "--until", "10m", "--tail", "200"},
		},
		{
			name: "until with RFC3339 and service injects default tail before service",
			args: []string{"compose", "logs", "--timestamps", "--until", "2026-12-20T12:00:00Z", "web"},
			want: []string{"compose", "logs", "--timestamps", "--until", "2026-12-20T12:00:00Z", "--tail", "200", "web"},
		},
		{
			name: "until with explicit tail and service is preserved",
			args: []string{"compose", "logs", "--tail", "100", "--since", "2h", "--until", "1h", "web"},
			want: []string{"compose", "logs", "--tail", "100", "--since", "2h", "--until", "1h", "web"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tailMarker := "尾行日志✓\n"
			// Fill with 3-byte UTF-8 runes so truncation exercises RuneStart alignment.
			huge := []byte(strings.Repeat("中", maxLogSnapshotBytes/2) + tailMarker)
			runner := &recordingRunner{output: huge}
			handler := &handler{cookie: "secret", workspaceRoot: t.TempDir(), runner: runner}
			payload, err := json.Marshal(Request{Args: tc.args, AppID: "media", Compose: "services:\n  web:\n    image: nginx\n"})
			if err != nil {
				t.Fatal(err)
			}
			request := httptest.NewRequest(http.MethodPost, proxyPath, bytes.NewReader(payload))
			request.Header.Set(credentialHeader, "secret")
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != http.StatusOK {
				t.Fatalf("logs %q status=%d body=%s", tc.args, response.Code, response.Body.String())
			}
			var result Response
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if result.ExitCode != 0 || result.Error != "" {
				t.Fatalf("logs result=%+v", result)
			}
			if len(result.Output) > maxLogSnapshotBytes {
				t.Fatalf("logs output len=%d exceeds %d", len(result.Output), maxLogSnapshotBytes)
			}
			if !bytes.HasSuffix(result.Output, []byte(tailMarker)) {
				t.Fatalf("logs output did not preserve tail suffix")
			}
			if !reflect.DeepEqual(runner.args, tc.want) {
				t.Fatalf("runner args=%q want %q", runner.args, tc.want)
			}
		})
	}
}

func TestHandlerAllowsSingleServiceComposeAndNodeOps(t *testing.T) {
	composeCases := [][]string{
		{"compose", "start", "web"},
		{"compose", "stop", "web", "worker"},
		{"compose", "restart", "web"},
		{"compose", "up", "-d", "--no-deps", "--force-recreate", "web"},
		{"compose", "up", "-d", "--no-deps", "--force-recreate", "--wait", "web", "worker"},
	}
	for _, args := range composeCases {
		runner := &recordingRunner{output: []byte("ok")}
		handler := &handler{cookie: "secret", workspaceRoot: t.TempDir(), runner: runner}
		payload, err := json.Marshal(Request{Args: args, AppID: "media", Compose: "services:\n  web:\n    image: nginx\n"})
		if err != nil {
			t.Fatal(err)
		}
		request := httptest.NewRequest(http.MethodPost, proxyPath, bytes.NewReader(payload))
		request.Header.Set(credentialHeader, "secret")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusOK {
			t.Fatalf("compose %q status=%d body=%s", args, response.Code, response.Body.String())
		}
		if !reflect.DeepEqual(runner.args, args) {
			t.Fatalf("compose runner args=%q want %q", runner.args, args)
		}
	}

	nonComposeCases := [][]string{
		{"stats", "--no-stream", "--no-trunc", "--format", "{{json .}}"},
		{"image", "ls", "--format", "{{json .}}"},
		{"volume", "ls", "--format", "{{json .}}"},
		{"network", "ls", "--format", "{{json .}}"},
		{"image", "rm", "ghcr.io/org/app:1.0"},
		{"container", "stop", "0123456789abcdef"},
	}
	for _, args := range nonComposeCases {
		runner := &recordingRunner{output: []byte("ok")}
		handler := &handler{cookie: "secret", workspaceRoot: t.TempDir(), runner: runner}
		payload, err := json.Marshal(Request{Args: args})
		if err != nil {
			t.Fatal(err)
		}
		request := httptest.NewRequest(http.MethodPost, proxyPath, bytes.NewReader(payload))
		request.Header.Set(credentialHeader, "secret")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusOK {
			t.Fatalf("non-compose %q status=%d body=%s", args, response.Code, response.Body.String())
		}
		if runner.dir != "" {
			t.Fatalf("non-compose %q dir=%q want empty", args, runner.dir)
		}
		if !reflect.DeepEqual(runner.args, args) {
			t.Fatalf("non-compose runner args=%q want %q", runner.args, args)
		}

		// Workspace fields must be rejected for all non-compose commands.
		badPayload, _ := json.Marshal(Request{Args: args, AppID: "media"})
		badReq := httptest.NewRequest(http.MethodPost, proxyPath, bytes.NewReader(badPayload))
		badReq.Header.Set(credentialHeader, "secret")
		badResp := httptest.NewRecorder()
		handler.ServeHTTP(badResp, badReq)
		if badResp.Code != http.StatusBadRequest || !strings.Contains(badResp.Body.String(), "Docker non-compose command included workspace data") {
			t.Fatalf("non-compose %q with AppID status=%d body=%s", args, badResp.Code, badResp.Body.String())
		}
	}
}

func TestRunCLIAttachesAppIDOnlyForWorkspaceComposeAndVolumeArchiveRestore(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix domain socket proxy test requires unix")
	}
	root := t.TempDir()
	workspaceRoot := filepath.Join(root, "workspaces")
	appDir := filepath.Join(workspaceRoot, "app1")
	if err := os.MkdirAll(appDir, 0o700); err != nil {
		t.Fatal(err)
	}
	cookiePath := filepath.Join(root, "cookie")
	if err := os.WriteFile(cookiePath, []byte("test-cookie"), 0o600); err != nil {
		t.Fatal(err)
	}
	socketPath := filepath.Join(root, "proxy.sock")
	runner := &recordingRunner{output: []byte("{\"Name\":\"vol1\"}\n")}
	var captured []Request
	inner := &handler{cookie: "test-cookie", workspaceRoot: workspaceRoot, runner: runner}
	server := &http.Server{
		Handler: http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			var raw bytes.Buffer
			if _, err := raw.ReadFrom(request.Body); err == nil {
				var req Request
				if json.Unmarshal(raw.Bytes(), &req) == nil {
					captured = append(captured, req)
				}
				request.Body = http.NoBody
				forwarded := request.Clone(request.Context())
				forwarded.Body = nopReadCloser{bytes.NewReader(raw.Bytes())}
				inner.ServeHTTP(writer, forwarded)
				return
			}
			inner.ServeHTTP(writer, request)
		}),
	}
	listener, err := net.Listen("unix", socketPath)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() { _ = server.Serve(listener) }()
	defer server.Close()

	t.Setenv(EndpointEnv, "unix:"+socketPath)
	t.Setenv(CookieFileEnv, cookiePath)
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(appDir); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(origWD) }()

	var stdout, stderr bytes.Buffer
	code := RunCLI(t.Context(), []string{"volume", "ls", "--format", "{{json .}}"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("RunCLI(volume ls) code=%d stderr=%q stdout=%q", code, stderr.String(), stdout.String())
	}
	if len(captured) != 1 || captured[0].AppID != "" {
		t.Fatalf("volume ls captured=%+v want empty AppID", captured)
	}

	stdout.Reset()
	stderr.Reset()
	code = RunCLI(t.Context(), []string{"volume", "archive", "mydata"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("RunCLI(volume archive) code=%d stderr=%q stdout=%q", code, stderr.String(), stdout.String())
	}
	if len(captured) != 2 || captured[1].AppID != "app1" {
		t.Fatalf("volume archive captured=%+v want AppID=app1", captured)
	}

	runner.output = []byte(`[{"Name":"vol1","Driver":"local"}]`)
	stdout.Reset()
	stderr.Reset()
	code = RunCLI(t.Context(), []string{"volume", "inspect-safe", "vol1"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("RunCLI(volume inspect-safe) code=%d stderr=%q stdout=%q", code, stderr.String(), stdout.String())
	}
	if len(captured) != 3 || captured[2].AppID != "" {
		t.Fatalf("volume inspect-safe captured=%+v want empty AppID", captured)
	}

	runner.output = []byte(`[{"Id":"net1","Name":"bridge","Driver":"bridge"}]`)
	stdout.Reset()
	stderr.Reset()
	code = RunCLI(t.Context(), []string{"network", "inspect-safe", "bridge"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("RunCLI(network inspect-safe) code=%d stderr=%q stdout=%q", code, stderr.String(), stdout.String())
	}
	if len(captured) != 4 || captured[3].AppID != "" {
		t.Fatalf("network inspect-safe captured=%+v want empty AppID", captured)
	}
}

func TestHandlerComposeConfigQuietAndZeroStdoutLeakage(t *testing.T) {
	t.Run("success suppresses stdout even if runner emits unexpected output", func(t *testing.T) {
		runner := &recordingRunner{output: []byte("services:\n  web:\n    environment:\n      SECRET: SHOULD_NEVER_BE_RETURNED\n")}
		h := &handler{cookie: "secret", workspaceRoot: t.TempDir(), runner: runner}
		payload, _ := json.Marshal(Request{
			Args:    []string{"compose", "config", "--quiet"},
			AppID:   "media",
			Compose: "services:\n  web:\n    image: nginx:1.27\n",
			Env:     "SECRET=SHOULD_NEVER_BE_RETURNED\n",
		})
		req := httptest.NewRequest(http.MethodPost, proxyPath, bytes.NewReader(payload))
		req.Header.Set(credentialHeader, "secret")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "SHOULD_NEVER_BE_RETURNED") {
			t.Fatalf("compose config --quiet leaked stdout on success: %s", rec.Body.String())
		}
		if wantArgs := []string{"compose", "config", "--quiet"}; !reflect.DeepEqual(runner.args, wantArgs) {
			t.Fatalf("runner args=%q want %q", runner.args, wantArgs)
		}
		var resp Response
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		if resp.ExitCode != 0 || resp.Error != "" || len(resp.Output) != 0 {
			t.Fatalf("unexpected success resp: %+v", resp)
		}
	})

	t.Run("failure returns bounded diagnostic output", func(t *testing.T) {
		hugeErr := []byte("validating compose.yaml: " + strings.Repeat("无效配置", 2000))
		runner := &recordingRunner{output: hugeErr, err: errors.New("exit status 15")}
		h := &handler{cookie: "secret", workspaceRoot: t.TempDir(), runner: runner}
		payload, _ := json.Marshal(Request{
			Args:    []string{"compose", "config", "--quiet"},
			AppID:   "media",
			Compose: "services:\n  web:\n    ports: invalid\n",
		})
		req := httptest.NewRequest(http.MethodPost, proxyPath, bytes.NewReader(payload))
		req.Header.Set(credentialHeader, "secret")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		var resp Response
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		if resp.ExitCode != 1 || resp.Error == "" {
			t.Fatalf("expected exit 1 with error, got %+v", resp)
		}
		if len(resp.Output) == 0 || len(resp.Output) > maxComposeConfigErrorBytes {
			t.Fatalf("diagnostic output len=%d want 1..%d", len(resp.Output), maxComposeConfigErrorBytes)
		}
		if !strings.HasPrefix(string(resp.Output), "validating compose.yaml:") {
			t.Fatalf("diagnostic output = %q", string(resp.Output))
		}
	})

	t.Run("failure scrubs input.Env, URL userinfo, sensitive key/value pairs, Bearer tokens, and control chars", func(t *testing.T) {
		rawErr := "\x1b[31mvalidating compose.yaml:\x1b[0m services.web.ports.0 must be a string\r\n" +
			"services.web.environment: PLAIN_ENV_SECRET_111\x00\x07\tQUOTED_ENV_SECRET_222\n" +
			"unterminated: UNCLOSED_ENV_SECRET_333\n" +
			"url: postgres://admin:URL_PASS_SECRET_444@db.local:5432/app\n" +
			"env_pair: DB_PASSWORD=INLINE_EQ_SECRET_555 \"API_TOKEN=QUOTED_EQ_SECRET_666\"\n" +
			"yaml_pair: \"client_secret\": \"COLON_QUOTED_SECRET_777\" Authorization: Bearer AUTH_BEARER_888\n" +
			"standalone: Bearer STANDALONE_BEARER_999\n" +
			"Basic syntax check failed\n"
		runner := &recordingRunner{output: []byte(rawErr), err: errors.New("exit status 15")}
		h := &handler{cookie: "secret", workspaceRoot: t.TempDir(), runner: runner}
		payload, _ := json.Marshal(Request{
			Args:    []string{"compose", "config", "--quiet"},
			AppID:   "media",
			Compose: "services:\n  web:\n    ports: invalid\n",
			Env: strings.Join([]string{
				"# comment",
				"export MY_PLAIN=PLAIN_ENV_SECRET_111 # trailing comment",
				`MY_QUOTED="QUOTED_ENV_SECRET_222" # trailing comment after quote`,
				`MY_BROKEN="UNCLOSED_ENV_SECRET_333`,
				"ENABLED=true",
				"PORT=80",
			}, "\n") + "\n",
		})
		req := httptest.NewRequest(http.MethodPost, proxyPath, bytes.NewReader(payload))
		req.Header.Set(credentialHeader, "secret")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		bodyText := rec.Body.String()
		for _, secret := range []string{
			"PLAIN_ENV_SECRET_111",
			"QUOTED_ENV_SECRET_222",
			"UNCLOSED_ENV_SECRET_333",
			"URL_PASS_SECRET_444",
			"INLINE_EQ_SECRET_555",
			"QUOTED_EQ_SECRET_666",
			"COLON_QUOTED_SECRET_777",
			"AUTH_BEARER_888",
			"STANDALONE_BEARER_999",
		} {
			if strings.Contains(bodyText, secret) {
				t.Fatalf("compose config --quiet failure leaked secret %q: %s", secret, bodyText)
			}
		}
		var resp Response
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		out := string(resp.Output)
		if resp.ExitCode != 1 || len(out) == 0 || len(out) > maxComposeConfigErrorBytes {
			t.Fatalf("unexpected scrubbed error resp: exit=%d len=%d out=%q", resp.ExitCode, len(out), out)
		}
		for _, r := range out {
			if r != '\n' && unicode.IsControl(r) {
				t.Fatalf("scrubbed output contains control rune %U: %q", r, out)
			}
		}
		if !strings.Contains(out, "\n") {
			t.Fatalf("scrubbed output should preserve newlines: %q", out)
		}
		for _, want := range []string{
			"validating compose.yaml: services.web.ports.0 must be a string",
			"postgres://[REDACTED]@db.local:5432/app",
			"DB_PASSWORD=[REDACTED]",
			`"API_TOKEN=[REDACTED]"`,
			`"client_secret": [REDACTED]`,
			"Authorization: [REDACTED]",
			"Bearer [REDACTED]",
			"Basic syntax check failed",
		} {
			if !strings.Contains(out, want) {
				t.Fatalf("scrubbed output missing %q: %q", want, out)
			}
		}
	})

	t.Run("failure scrubs pre-existing workspace dir/.env even when request.Env is empty", func(t *testing.T) {
		workspaceRoot := t.TempDir()
		appDir := filepath.Join(workspaceRoot, "media")
		if err := os.MkdirAll(appDir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(appDir, ".env"), []byte("APP_SECRET='DISK_ONLY_SECRET_VALUE'\n"), 0o640); err != nil {
			t.Fatal(err)
		}
		runner := &recordingRunner{
			output: []byte("validating compose.yaml: invalid port DISK_ONLY_SECRET_VALUE:80\n"),
			err:    errors.New("exit status 15"),
		}
		h := &handler{cookie: "secret", workspaceRoot: workspaceRoot, runner: runner}
		payload, _ := json.Marshal(Request{
			Args:    []string{"compose", "config", "--quiet"},
			AppID:   "media",
			Compose: "services:\n  web:\n    ports: ['${APP_SECRET}:80']\n",
		})
		req := httptest.NewRequest(http.MethodPost, proxyPath, bytes.NewReader(payload))
		req.Header.Set(credentialHeader, "secret")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "DISK_ONLY_SECRET_VALUE") {
			t.Fatalf("compose config --quiet leaked dir/.env secret: %s", rec.Body.String())
		}
		var resp Response
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(resp.Output), "invalid port [REDACTED]:80") {
			t.Fatalf("unexpected scrubbed output: %q", string(resp.Output))
		}
	})

	t.Run("non-quiet compose config is rejected without invoking runner", func(t *testing.T) {
		runner := &recordingRunner{output: []byte("SECRET=LEAK")}
		h := &handler{cookie: "secret", workspaceRoot: t.TempDir(), runner: runner}
		for _, args := range [][]string{
			{"compose", "config"},
			{"compose", "config", "-q"},
			{"compose", "config", "--quiet", "--format", "json"},
		} {
			payload, _ := json.Marshal(Request{
				Args:    args,
				AppID:   "media",
				Compose: "services:\n  web:\n    image: nginx:1.27\n",
			})
			req := httptest.NewRequest(http.MethodPost, proxyPath, bytes.NewReader(payload))
			req.Header.Set(credentialHeader, "secret")
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("denied %q status=%d body=%s", args, rec.Code, rec.Body.String())
			}
			if runner.args != nil {
				t.Fatalf("denied %q invoked runner with %q", args, runner.args)
			}
		}
	})
}

type nopReadCloser struct {
	*bytes.Reader
}

func (nopReadCloser) Close() error { return nil }

type streamingTestRunner struct {
	runFn       func(ctx context.Context, dir string, args ...string) ([]byte, error)
	runStreamFn func(ctx context.Context, dir string, output io.Writer, args ...string) error
}

func (runner *streamingTestRunner) Run(ctx context.Context, dir string, args ...string) ([]byte, error) {
	if runner.runFn != nil {
		return runner.runFn(ctx, dir, args...)
	}
	return nil, errors.New("unexpected non-streaming Run call")
}

func (runner *streamingTestRunner) RunStream(ctx context.Context, dir string, output io.Writer, args ...string) error {
	if runner.runStreamFn != nil {
		return runner.runStreamFn(ctx, dir, output, args...)
	}
	return nil
}

type notifyingWriter struct {
	mu      sync.Mutex
	buf     bytes.Buffer
	onWrite func(chunk []byte)
}

func (w *notifyingWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	_, _ = w.buf.Write(p)
	cb := w.onWrite
	w.mu.Unlock()
	if cb != nil {
		cb(append([]byte(nil), p...))
	}
	return len(p), nil
}

func (w *notifyingWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.String()
}

func startTestUnixProxy(t *testing.T, workspaceRoot string, runner Runner) (string, string) {
	t.Helper()
	root := t.TempDir()
	cookiePath := filepath.Join(root, "cookie")
	if err := os.WriteFile(cookiePath, []byte("stream-cookie"), 0o600); err != nil {
		t.Fatal(err)
	}
	socketPath := filepath.Join(root, "proxy.sock")
	h := &handler{cookie: "stream-cookie", workspaceRoot: workspaceRoot, runner: runner}
	server := &http.Server{Handler: h}
	listener, err := net.Listen("unix", socketPath)
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() {
		_ = server.Close()
		_ = listener.Close()
	})
	return socketPath, cookiePath
}

func TestRunCLIStreamsComposeUpAndPullBeforeExit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix domain socket proxy test requires unix")
	}
	for _, cmdArgs := range [][]string{
		{"compose", "up", "-d"},
		{"compose", "pull"},
	} {
		t.Run(strings.Join(cmdArgs, "_"), func(t *testing.T) {
			workspaceRoot := t.TempDir()
			appDir := filepath.Join(workspaceRoot, "demo")
			if err := os.MkdirAll(appDir, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(appDir, "compose.yaml"), []byte("services:\n  web:\n    image: nginx:1.27\n"), 0o644); err != nil {
				t.Fatal(err)
			}

			chunk1Received := make(chan struct{})
			releaseRunner := make(chan struct{})
			var chunk1Once sync.Once

			runner := &streamingTestRunner{
				runStreamFn: func(ctx context.Context, dir string, output io.Writer, args ...string) error {
					if dir != appDir || !reflect.DeepEqual(args, cmdArgs) {
						return errors.New("unexpected dir or args")
					}
					if _, err := io.WriteString(output, "web Pulling\n"); err != nil {
						return err
					}
					select {
					case <-releaseRunner:
					case <-ctx.Done():
						return ctx.Err()
					}
					_, err := io.WriteString(output, "Container demo-web-1 Started\n")
					return err
				},
			}
			socketPath, cookiePath := startTestUnixProxy(t, workspaceRoot, runner)
			t.Setenv(EndpointEnv, "unix:"+socketPath)
			t.Setenv(CookieFileEnv, cookiePath)
			origWD, err := os.Getwd()
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Chdir(appDir); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chdir(origWD) })

			stdout := &notifyingWriter{
				onWrite: func(chunk []byte) {
					if strings.Contains(string(chunk), "web Pulling") {
						chunk1Once.Do(func() { close(chunk1Received) })
					}
				},
			}
			var stderr bytes.Buffer
			done := make(chan int, 1)
			go func() {
				done <- RunCLI(t.Context(), cmdArgs, stdout, &stderr)
			}()

			select {
			case <-chunk1Received:
			case <-time.After(3 * time.Second):
				close(releaseRunner)
				t.Fatal("chunk 1 did not arrive in stdout before command exited")
			}

			// Verify RunCLI has not exited while runner is still blocked.
			select {
			case code := <-done:
				t.Fatalf("RunCLI exited early with code=%d while runner was blocked", code)
			default:
			}

			close(releaseRunner)
			select {
			case code := <-done:
				if code != 0 {
					t.Fatalf("RunCLI code=%d stderr=%q stdout=%q", code, stderr.String(), stdout.String())
				}
			case <-time.After(3 * time.Second):
				t.Fatal("RunCLI did not complete after releasing runner")
			}

			got := stdout.String()
			if !strings.Contains(got, "web Pulling\n") || !strings.Contains(got, "Container demo-web-1 Started\n") {
				t.Fatalf("unexpected streamed stdout=%q", got)
			}
			if stderr.Len() != 0 {
				t.Fatalf("unexpected stderr=%q", stderr.String())
			}
		})
	}
}

func TestRunCLIStreamCancellationAbortsRunner(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix domain socket proxy test requires unix")
	}
	workspaceRoot := t.TempDir()
	appDir := filepath.Join(workspaceRoot, "cancelapp")
	if err := os.MkdirAll(appDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(appDir, "compose.yaml"), []byte("services:\n  web:\n    image: nginx:1.27\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	chunkReceived := make(chan struct{})
	runnerCanceled := make(chan struct{})
	var once sync.Once
	runner := &streamingTestRunner{
		runStreamFn: func(ctx context.Context, _ string, output io.Writer, _ ...string) error {
			_, _ = io.WriteString(output, "web Pulling\n")
			<-ctx.Done()
			close(runnerCanceled)
			return ctx.Err()
		},
	}
	socketPath, cookiePath := startTestUnixProxy(t, workspaceRoot, runner)
	t.Setenv(EndpointEnv, "unix:"+socketPath)
	t.Setenv(CookieFileEnv, cookiePath)
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(appDir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	stdout := &notifyingWriter{
		onWrite: func(chunk []byte) {
			if strings.Contains(string(chunk), "web Pulling") {
				once.Do(func() { close(chunkReceived) })
			}
		},
	}
	var stderr bytes.Buffer
	done := make(chan int, 1)
	go func() {
		done <- RunCLI(ctx, []string{"compose", "up", "-d"}, stdout, &stderr)
	}()

	select {
	case <-chunkReceived:
	case <-time.After(3 * time.Second):
		t.Fatal("initial chunk did not arrive")
	}

	cancel()

	select {
	case <-runnerCanceled:
	case <-time.After(3 * time.Second):
		t.Fatal("streaming runner context was not canceled")
	}

	select {
	case code := <-done:
		if code != 1 {
			t.Fatalf("canceled RunCLI code=%d, want 1", code)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("RunCLI did not return after cancel")
	}
}

func TestRunCLIStreamFailureAndBoundedError(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix domain socket proxy test requires unix")
	}
	workspaceRoot := t.TempDir()
	appDir := filepath.Join(workspaceRoot, "failapp")
	if err := os.MkdirAll(appDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(appDir, "compose.yaml"), []byte("services:\n  web:\n    image: nginx:1.27\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	longErr := errors.New(strings.Repeat("e", 1024))
	runner := &streamingTestRunner{
		runStreamFn: func(_ context.Context, _ string, _ io.Writer, _ ...string) error {
			return longErr
		},
	}
	socketPath, cookiePath := startTestUnixProxy(t, workspaceRoot, runner)
	t.Setenv(EndpointEnv, "unix:"+socketPath)
	t.Setenv(CookieFileEnv, cookiePath)
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(appDir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })

	var stdout, stderr bytes.Buffer
	code := RunCLI(t.Context(), []string{"compose", "up", "-d"}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("failed stream code=%d, want 1", code)
	}
	if stdout.Len() != 0 {
		t.Fatalf("unexpected stdout=%q", stdout.String())
	}
	gotErr := strings.TrimSuffix(stderr.String(), "\n")
	if len(gotErr) != 512 {
		t.Fatalf("stderr error len=%d, want bounded 512", len(gotErr))
	}
}

func TestHandlerStreamOutputCapAndLegacyCompatibility(t *testing.T) {
	t.Run("streaming caps output at maxOutputBytes and ends with error frame", func(t *testing.T) {
		runner := &streamingTestRunner{
			runStreamFn: func(_ context.Context, _ string, output io.Writer, _ ...string) error {
				block := bytes.Repeat([]byte("a"), 64<<10)
				for i := 0; i < (maxOutputBytes/(64<<10))+4; i++ {
					if _, err := output.Write(block); err != nil {
						return err
					}
				}
				return nil
			},
		}
		h := &handler{cookie: "secret", workspaceRoot: t.TempDir(), runner: runner}
		payload, _ := json.Marshal(Request{Args: []string{"compose", "up", "-d"}, AppID: "media", Compose: "services:\n  web:\n    image: nginx\n"})
		req := httptest.NewRequest(http.MethodPost, proxyPath, bytes.NewReader(payload))
		req.Header.Set(credentialHeader, "secret")
		req.Header.Set("Accept", streamContentType+", application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		if ct := rec.Header().Get("Content-Type"); !isStreamResponse(ct) {
			t.Fatalf("Content-Type=%q, want %q", ct, streamContentType)
		}
		if nosniff := rec.Header().Get("X-Content-Type-Options"); nosniff != "nosniff" {
			t.Fatalf("X-Content-Type-Options=%q, want nosniff", nosniff)
		}

		var totalBytes int
		var doneFrame *streamFrame
		for _, line := range strings.Split(strings.TrimSpace(rec.Body.String()), "\n") {
			var frame streamFrame
			if err := json.Unmarshal([]byte(line), &frame); err != nil {
				t.Fatalf("invalid NDJSON frame %q: %v", line, err)
			}
			totalBytes += len(frame.Chunk)
			if frame.Done {
				copyFrame := frame
				doneFrame = &copyFrame
			}
		}
		if totalBytes != maxOutputBytes {
			t.Fatalf("streamed bytes=%d, want exact cap %d", totalBytes, maxOutputBytes)
		}
		if doneFrame == nil || doneFrame.ExitCode != 1 || !strings.Contains(doneFrame.Error, "exceeds the limit") {
			t.Fatalf("final frame=%+v, want exit 1 with limit error", doneFrame)
		}
	})

	t.Run("legacy client without Accept header gets standard JSON response", func(t *testing.T) {
		calledRun := false
		runner := &streamingTestRunner{
			runFn: func(_ context.Context, _ string, args ...string) ([]byte, error) {
				calledRun = true
				return []byte("legacy-json-ok\n"), nil
			},
			runStreamFn: func(_ context.Context, _ string, _ io.Writer, _ ...string) error {
				t.Fatal("RunStream must not be called when Accept header omits application/x-ndjson")
				return nil
			},
		}
		h := &handler{cookie: "secret", workspaceRoot: t.TempDir(), runner: runner}
		payload, _ := json.Marshal(Request{Args: []string{"compose", "up", "-d"}, AppID: "media", Compose: "services:\n  web:\n    image: nginx\n"})
		req := httptest.NewRequest(http.MethodPost, proxyPath, bytes.NewReader(payload))
		req.Header.Set(credentialHeader, "secret")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if !calledRun {
			t.Fatal("legacy Run was not invoked")
		}
		if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
			t.Fatalf("Content-Type=%q, want application/json", ct)
		}
		var result Response
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		if result.ExitCode != 0 || string(result.Output) != "legacy-json-ok\n" {
			t.Fatalf("legacy JSON result=%+v", result)
		}
	})

	t.Run("non-streaming Runner still returns JSON even when Accept requests NDJSON", func(t *testing.T) {
		runner := &recordingRunner{output: []byte("non-streaming-runner-ok\n")}
		h := &handler{cookie: "secret", workspaceRoot: t.TempDir(), runner: runner}
		payload, _ := json.Marshal(Request{Args: []string{"compose", "up", "-d"}, AppID: "media", Compose: "services:\n  web:\n    image: nginx\n"})
		req := httptest.NewRequest(http.MethodPost, proxyPath, bytes.NewReader(payload))
		req.Header.Set(credentialHeader, "secret")
		req.Header.Set("Accept", streamContentType+", application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
			t.Fatalf("Content-Type=%q, want application/json", ct)
		}
		var result Response
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		if result.ExitCode != 0 || string(result.Output) != "non-streaming-runner-ok\n" {
			t.Fatalf("non-streaming runner result=%+v", result)
		}
	})
}

func TestComposeProgressEnvAndStreamSupport(t *testing.T) {
	if !supportsStream([]string{"compose", "up", "-d"}) || !supportsStream([]string{"compose", "pull", "web"}) {
		t.Fatal("supportsStream should return true for compose up/pull")
	}
	for _, args := range [][]string{
		{"compose", "ps"},
		{"compose", "logs"},
		{"ps", "--all", "--format", "{{json .}}"},
		{"version", "--format", "{{.Server.Version}}"},
	} {
		if supportsStream(args) {
			t.Fatalf("supportsStream(%q) = true, want false", args)
		}
	}
	env := composeProgressEnv([]string{"PATH=/usr/bin"})
	joined := strings.Join(env, "\n")
	for _, want := range []string{"COMPOSE_PROGRESS=plain", "COMPOSE_ANSI=never", "BUILDKIT_PROGRESS=plain"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("composeProgressEnv missing %q: %v", want, env)
		}
	}
	// Verify ExecRunner implements StreamingRunner at compile time.
	var _ StreamingRunner = ExecRunner{}
}

func TestComposeConfigQuietEnvFiltersHostSecrets(t *testing.T) {
	base := []string{
		"PATH=/usr/local/bin:/usr/bin:/bin",
		"HOME=/root",
		"USER=agent",
		"LOGNAME=agent",
		"TMPDIR=/tmp",
		"XDG_RUNTIME_DIR=/run/user/1000",
		"DOCKER_HOST=unix:///var/run/docker.sock",
		"DOCKER_CONFIG=/etc/docker",
		"DOCKER_CONTEXT=default",
		"DOCKER_TLS_VERIFY=1",
		"DOCKER_CERT_PATH=/etc/docker/certs",
		"LANG=C.UTF-8",
		"LC_ALL=C.UTF-8",
		"LC_CTYPE=C.UTF-8",
		"TZ=UTC",
		"NRE_AGENT_TOKEN=SUPER_SECRET_AGENT_TOKEN",
		"AWS_SECRET_ACCESS_KEY=SUPER_SECRET_AWS_KEY",
		"DB_PASSWORD=SUPER_SECRET_DB_PASS",
		"HTTP_PROXY=http://user:PROXY_PASS@proxy.internal:8080",
		"COMPOSE_FILE=/etc/shadow",
		"COMPOSE_ANSI=always",
		"MALFORMED_ENTRY_WITHOUT_EQ",
	}

	filtered := composeConfigQuietEnv(base)
	joined := strings.Join(filtered, "\n")

	for _, want := range []string{
		"PATH=/usr/local/bin:/usr/bin:/bin",
		"HOME=/root",
		"USER=agent",
		"LOGNAME=agent",
		"TMPDIR=/tmp",
		"XDG_RUNTIME_DIR=/run/user/1000",
		"DOCKER_HOST=unix:///var/run/docker.sock",
		"DOCKER_CONFIG=/etc/docker",
		"DOCKER_CONTEXT=default",
		"DOCKER_TLS_VERIFY=1",
		"DOCKER_CERT_PATH=/etc/docker/certs",
		"LANG=C.UTF-8",
		"LC_ALL=C.UTF-8",
		"LC_CTYPE=C.UTF-8",
		"TZ=UTC",
		"COMPOSE_ANSI=never",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("composeConfigQuietEnv missing %q: %v", want, filtered)
		}
	}

	for _, forbidden := range []string{
		"NRE_AGENT_TOKEN",
		"SUPER_SECRET_AGENT_TOKEN",
		"AWS_SECRET_ACCESS_KEY",
		"SUPER_SECRET_AWS_KEY",
		"DB_PASSWORD",
		"SUPER_SECRET_DB_PASS",
		"HTTP_PROXY",
		"PROXY_PASS",
		"COMPOSE_FILE",
		"COMPOSE_ANSI=always",
		"MALFORMED_ENTRY_WITHOUT_EQ",
	} {
		if strings.Contains(joined, forbidden) {
			t.Fatalf("composeConfigQuietEnv leaked %q: %v", forbidden, filtered)
		}
	}

	// Empty base must still return non-nil slice so exec.Cmd.Env never inherits os.Environ().
	emptyFiltered := composeConfigQuietEnv(nil)
	if emptyFiltered == nil || !reflect.DeepEqual(emptyFiltered, []string{"COMPOSE_ANSI=never"}) {
		t.Fatalf("composeConfigQuietEnv(nil) = %#v, want [COMPOSE_ANSI=never]", emptyFiltered)
	}
}

func TestRunCLITruncatedStreamWithoutDoneReturnsError(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix domain socket proxy test requires unix")
	}
	root := t.TempDir()
	appDir := filepath.Join(root, "app")
	if err := os.MkdirAll(appDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(appDir, "compose.yaml"), []byte("services:\n  web:\n    image: nginx\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cookiePath := filepath.Join(root, "cookie")
	if err := os.WriteFile(cookiePath, []byte("c"), 0o600); err != nil {
		t.Fatal(err)
	}
	socketPath := filepath.Join(root, "proxy.sock")
	server := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", streamContentType)
			w.WriteHeader(http.StatusOK)
			encoded, _ := json.Marshal(streamFrame{Chunk: []byte("partial\n")})
			_, _ = w.Write(append(encoded, '\n'))
		}),
	}
	listener, err := net.Listen("unix", socketPath)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() { _ = server.Serve(listener) }()
	defer server.Close()

	t.Setenv(EndpointEnv, "unix:"+socketPath)
	t.Setenv(CookieFileEnv, cookiePath)
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(appDir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })

	var stdout, stderr bytes.Buffer
	code := RunCLI(t.Context(), []string{"compose", "up", "-d"}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("truncated stream code=%d, want 1", code)
	}
	if stdout.String() != "partial\n" {
		t.Fatalf("stdout=%q, want partial\\n", stdout.String())
	}
}
