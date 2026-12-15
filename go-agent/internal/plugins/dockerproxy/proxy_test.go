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
	"reflect"
	"runtime"
	"strings"
	"testing"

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
		{"compose", "up", "-d"},
		{"compose", "pull", "web", "worker"},
		{"compose", "up", "-d", "--no-deps", "--wait", "web"},
		{"compose", "up", "-d", "--no-deps", "--wait", "--pull=never", "web", "worker"},
		{"compose", "ps", "--all", "--format=json", "web"},
		{"compose", "images", "--format=json", "web"},
		{"image", "pull", "example/web@sha256:" + strings.Repeat("a", 64)},
		{"compose", "logs", "--no-color", "web"},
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
		{"compose", "up", "-d", "--no-deps", "--wait", "--pull=never"},
		{"compose", "up", "-d", "--no-deps", "--wait", "--remove-orphans", "web"},
		{"compose", "ps", "--all", "--format=json", "../web"},
		{"compose", "images", "--format=json", "--quiet"},
		{"compose", "images", "--format=json", "web", "worker"},
		{"image", "pull", "example/web:latest"},
		{"image", "pull", "example/web@sha256:" + strings.Repeat("z", 64)},
		{"image", "rm", "nginx"},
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
		{"volume", "prune", "-f"},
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
