package dockerproxy

import (
	"bufio"
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	pluginprocess "github.com/sakullla/nginx-reverse-emby/go-agent/internal/plugins/process"
	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

const (
	RequiredGrant              = "service.revocable-resource-handle"
	RequiredResourceKind       = "docker-compose"
	RequiredResourceID         = "managed"
	EndpointEnv                = "NRE_PLUGIN_DOCKER_PROXY_ENDPOINT"
	CLIEnv                     = "NRE_PLUGIN_DOCKER_CLI"
	CookieFileEnv              = "NRE_PLUGIN_COOKIE_FILE"
	WorkDirEnv                 = "NRE_PLUGIN_APP_WORKDIR"
	guestCLIPath               = "/run/nre-plugin/docker"
	guestEndpointPath          = "/run/nre-plugin/docker-proxy.sock"
	proxyPath                  = "/v1/exec"
	credentialHeader           = "X-NRE-Docker-Proxy-Credential"
	maxPayloadBytes            = 3 << 20
	maxOutputBytes             = 1 << 20
	maxStreamChunkBytes        = 32 << 10
	maxStreamBodyBytes         = 4 << 20
	maxLogSnapshotBytes        = 256 << 10
	maxComposeConfigErrorBytes = 4 << 10
	streamContentType          = "application/x-ndjson"
	defaultComposeLogTail      = "200"
	minComposeLogTail          = 1
	maxComposeLogTail          = 5000
	maxComposeLogSinceLen      = 64
	workspaceTombstonePrefix   = "-workspace-gc-"
)

// Request and Response alias the SDK wire contract: the SDK projection is the
// single authority for the plugin-facing proxy protocol.
type Request = pluginsdk.DockerProxyRequest
type Response = pluginsdk.DockerProxyResponse

type Runner interface {
	Run(context.Context, string, ...string) ([]byte, error)
}

type StreamingRunner interface {
	RunStream(ctx context.Context, dir string, output io.Writer, args ...string) error
}

type streamFrame struct {
	Chunk    []byte `json:"chunk,omitempty"`
	Done     bool   `json:"done,omitempty"`
	ExitCode int    `json:"exit_code,omitempty"`
	Error    string `json:"error,omitempty"`
}

type ExecRunner struct{}

func (ExecRunner) Run(ctx context.Context, dir string, args ...string) ([]byte, error) {
	command := exec.CommandContext(ctx, "/usr/bin/docker", args...)
	command.Dir = dir
	if supportsStream(args) {
		command.Env = composeProgressEnv(os.Environ())
	} else if composeConfigQuietRequest(args) {
		command.Env = composeConfigQuietEnv(os.Environ())
	}
	return command.CombinedOutput()
}

func (ExecRunner) RunStream(ctx context.Context, dir string, output io.Writer, args ...string) error {
	command := exec.CommandContext(ctx, "/usr/bin/docker", args...)
	command.Dir = dir
	if supportsStream(args) {
		command.Env = composeProgressEnv(os.Environ())
	} else if composeConfigQuietRequest(args) {
		command.Env = composeConfigQuietEnv(os.Environ())
	}
	syncWriter := &lockedWriter{dst: output}
	command.Stdout = syncWriter
	command.Stderr = syncWriter
	return command.Run()
}

type lockedWriter struct {
	mu  sync.Mutex
	dst io.Writer
}

func (writer *lockedWriter) Write(payload []byte) (int, error) {
	writer.mu.Lock()
	defer writer.mu.Unlock()
	return writer.dst.Write(payload)
}

func supportsStream(args []string) bool {
	return len(args) >= 2 && args[0] == "compose" && (args[1] == "up" || args[1] == "pull")
}

func composeProgressEnv(base []string) []string {
	env := append([]string(nil), base...)
	return append(env,
		"COMPOSE_PROGRESS=plain",
		"COMPOSE_ANSI=never",
		"BUILDKIT_PROGRESS=plain",
	)
}

var composeConfigQuietAllowedEnv = map[string]struct{}{
	"PATH":              {},
	"HOME":              {},
	"USER":              {},
	"LOGNAME":           {},
	"TMPDIR":            {},
	"XDG_RUNTIME_DIR":   {},
	"DOCKER_HOST":       {},
	"DOCKER_CONFIG":     {},
	"DOCKER_CONTEXT":    {},
	"DOCKER_TLS_VERIFY": {},
	"DOCKER_CERT_PATH":  {},
	"LANG":              {},
	"LC_ALL":            {},
	"LC_CTYPE":          {},
	"TZ":                {},
}

// composeConfigQuietEnv builds a minimal allowlisted environment for
// `docker compose config --quiet` so host go-agent credentials in os.Environ()
// cannot be interpolated into Compose drafts or echoed in validation errors.
func composeConfigQuietEnv(base []string) []string {
	env := make([]string, 0, len(composeConfigQuietAllowedEnv)+1)
	for _, entry := range base {
		key, _, hasEq := strings.Cut(entry, "=")
		if !hasEq {
			continue
		}
		if _, allowed := composeConfigQuietAllowedEnv[key]; allowed {
			env = append(env, entry)
		}
	}
	return append(env, "COMPOSE_ANSI=never")
}

func acceptsStream(header string) bool {
	for _, part := range strings.Split(header, ",") {
		mediaType, _, _ := strings.Cut(part, ";")
		if strings.EqualFold(strings.TrimSpace(mediaType), streamContentType) {
			return true
		}
	}
	return false
}

type streamChunkWriter struct {
	mu        sync.Mutex
	writer    http.ResponseWriter
	flusher   http.Flusher
	limit     int
	written   int
	truncated bool
	writeErr  error
}

func newStreamChunkWriter(writer http.ResponseWriter, flusher http.Flusher, limit int) *streamChunkWriter {
	return &streamChunkWriter{
		writer:  writer,
		flusher: flusher,
		limit:   limit,
	}
}

func (writer *streamChunkWriter) Write(payload []byte) (int, error) {
	if len(payload) == 0 {
		return 0, nil
	}
	writer.mu.Lock()
	defer writer.mu.Unlock()
	if writer.writeErr != nil {
		return 0, writer.writeErr
	}
	remaining := writer.limit - writer.written
	if remaining <= 0 {
		writer.truncated = true
		return len(payload), nil
	}
	chunk := payload
	if len(chunk) > remaining {
		chunk = chunk[:remaining]
		writer.truncated = true
	}
	for len(chunk) > 0 {
		size := len(chunk)
		if size > maxStreamChunkBytes {
			size = maxStreamChunkBytes
		}
		if err := writer.writeFrameLocked(streamFrame{Chunk: chunk[:size]}); err != nil {
			writer.writeErr = err
			return 0, err
		}
		writer.written += size
		chunk = chunk[size:]
	}
	return len(payload), nil
}

func (writer *streamChunkWriter) wasTruncated() bool {
	writer.mu.Lock()
	defer writer.mu.Unlock()
	return writer.truncated
}

func (writer *streamChunkWriter) writeFinal(frame streamFrame) error {
	writer.mu.Lock()
	defer writer.mu.Unlock()
	if writer.writeErr != nil {
		return writer.writeErr
	}
	if err := writer.writeFrameLocked(frame); err != nil {
		writer.writeErr = err
		return err
	}
	return nil
}

func (writer *streamChunkWriter) writeFrameLocked(frame streamFrame) error {
	encoded, err := json.Marshal(frame)
	if err != nil {
		return err
	}
	encoded = append(encoded, '\n')
	if _, err := writer.writer.Write(encoded); err != nil {
		return err
	}
	if writer.flusher != nil {
		writer.flusher.Flush()
	}
	return nil
}

type Config struct {
	EndpointDirectory string
	EndpointRoot      string
	Cookie            string
	SandboxUID        int
	WorkspaceRoot     string
	HelperExecutable  string
	Runner            Runner
}

func Eligible(grants []model.PluginGrantProjection) bool {
	for _, grant := range grants {
		if strings.TrimSpace(grant.Name) == RequiredGrant && strings.TrimSpace(grant.ResourceKind) == RequiredResourceKind && strings.TrimSpace(grant.ResourceID) == RequiredResourceID {
			return true
		}
	}
	return false
}

func WorkspaceDirectoryBinding(workspaceRoot string) pluginprocess.DirectoryBinding {
	path := filepath.Clean(strings.TrimSpace(workspaceRoot))
	return pluginprocess.DirectoryBinding{HostPath: path, GuestPath: path, ReadOnly: false}
}

func guestEnvironment(workspaceRoot string) []string {
	return []string{CLIEnv + "=" + guestCLIPath, EndpointEnv + "=unix:" + guestEndpointPath, WorkDirEnv + "=" + workspaceRoot}
}

func Start(config Config) ([]string, func() error, error) {
	if runtime.GOOS != "linux" {
		return nil, nil, errors.New("Docker plugin command proxy is available only on Linux")
	}
	endpointDirectory := filepath.Clean(strings.TrimSpace(config.EndpointDirectory))
	endpointRoot := filepath.Clean(strings.TrimSpace(config.EndpointRoot))
	workspaceRoot := filepath.Clean(strings.TrimSpace(config.WorkspaceRoot))
	if !filepath.IsAbs(endpointDirectory) || !filepath.IsAbs(endpointRoot) || !filepath.IsAbs(workspaceRoot) || endpointDirectory == string(filepath.Separator) || workspaceRoot == string(filepath.Separator) || strings.TrimSpace(config.Cookie) == "" {
		return nil, nil, errors.New("Docker plugin command proxy configuration is invalid")
	}
	if err := os.MkdirAll(workspaceRoot, 0o700); err != nil {
		return nil, nil, err
	}
	workspaceInfo, err := os.Lstat(workspaceRoot)
	if err != nil || !workspaceInfo.IsDir() || workspaceInfo.Mode()&os.ModeSymlink != 0 {
		return nil, nil, errors.New("Docker plugin workspace root must be a real directory")
	}
	if err := cleanupWorkspaceTombstones(workspaceRoot); err != nil {
		return nil, nil, err
	}
	if config.SandboxUID != 0 {
		if err := os.Chown(workspaceRoot, config.SandboxUID, config.SandboxUID); err != nil {
			return nil, nil, err
		}
	}
	helper := strings.TrimSpace(config.HelperExecutable)
	if helper == "" {
		var err error
		helper, err = os.Executable()
		if err != nil {
			return nil, nil, err
		}
	}
	helperTarget := filepath.Join(endpointDirectory, "docker")
	if err := copyExecutable(helper, helperTarget); err != nil {
		return nil, nil, err
	}

	listener, err := net.Listen("unix", filepath.Join(endpointRoot, "docker-proxy.sock"))
	if err != nil {
		_ = os.Remove(helperTarget)
		return nil, nil, err
	}
	socketPath := filepath.Join(endpointDirectory, "docker-proxy.sock")
	if err := os.Chmod(socketPath, 0o600); err != nil {
		_ = listener.Close()
		_ = os.Remove(helperTarget)
		return nil, nil, err
	}
	if config.SandboxUID != 0 {
		if err := os.Chown(socketPath, config.SandboxUID, config.SandboxUID); err != nil {
			_ = listener.Close()
			_ = os.Remove(helperTarget)
			return nil, nil, err
		}
	}
	runner := config.Runner
	if runner == nil {
		runner = ExecRunner{}
	}
	handler := &handler{cookie: config.Cookie, workspaceRoot: workspaceRoot, sandboxUID: config.SandboxUID, runner: runner}
	serverCtx, cancelServer := context.WithCancel(context.Background())
	server := &http.Server{ReadHeaderTimeout: 2 * time.Second, Handler: handler, BaseContext: func(net.Listener) context.Context { return serverCtx }}
	go func() { _ = server.Serve(listener) }()
	var once sync.Once
	var closeErr error
	closeProxy := func() error {
		once.Do(func() {
			cancelServer()
			serverErr := server.Close()
			listenerErr := listener.Close()
			helperErr := os.Remove(helperTarget)
			socketErr := os.Remove(socketPath)
			if errors.Is(serverErr, http.ErrServerClosed) || errors.Is(serverErr, net.ErrClosed) {
				serverErr = nil
			}
			if errors.Is(listenerErr, net.ErrClosed) {
				listenerErr = nil
			}
			if errors.Is(helperErr, os.ErrNotExist) {
				helperErr = nil
			}
			if errors.Is(socketErr, os.ErrNotExist) {
				socketErr = nil
			}
			closeErr = errors.Join(serverErr, listenerErr, helperErr, socketErr)
		})
		return closeErr
	}
	return guestEnvironment(workspaceRoot), closeProxy, nil
}

type handler struct {
	cookie        string
	workspaceRoot string
	sandboxUID    int
	runner        Runner
}

func (handler *handler) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("Content-Type", "application/json")
	if request.Method != http.MethodPost || request.URL.Path != proxyPath {
		writeResponse(writer, http.StatusNotFound, Response{Error: "Docker command proxy route was not found"})
		return
	}
	if subtle.ConstantTimeCompare([]byte(request.Header.Get(credentialHeader)), []byte(handler.cookie)) != 1 {
		writeResponse(writer, http.StatusForbidden, Response{Error: "Docker command proxy credential was rejected"})
		return
	}
	payload, err := io.ReadAll(io.LimitReader(request.Body, maxPayloadBytes+1))
	if err != nil || len(payload) > maxPayloadBytes {
		writeResponse(writer, http.StatusRequestEntityTooLarge, Response{Error: "Docker command proxy request exceeds the limit"})
		return
	}
	var input Request
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil || ensureJSONEOF(decoder) != nil {
		writeResponse(writer, http.StatusBadRequest, Response{Error: "Docker command proxy request is invalid"})
		return
	}
	if workspaceRemoveRequest(input.Args) {
		if err := handler.removeWorkspace(input); err != nil {
			writeResponse(writer, http.StatusBadRequest, Response{Error: err.Error()})
			return
		}
		writeResponse(writer, http.StatusOK, Response{})
		return
	}
	if volumeRequest(input.Args) {
		response, err := handler.volumeOp(request.Context(), input)
		if err != nil {
			writeResponse(writer, http.StatusBadRequest, Response{Error: err.Error()})
			return
		}
		writeResponse(writer, http.StatusOK, response)
		return
	}
	if containerInspectSafeRequest(input.Args) {
		response, err := handler.inspectSafeOp(request.Context(), input)
		if err != nil {
			writeResponse(writer, http.StatusBadRequest, Response{Error: err.Error()})
			return
		}
		writeResponse(writer, http.StatusOK, response)
		return
	}
	if volumeInspectSafeRequest(input.Args) {
		response, err := handler.volumeInspectSafeOp(request.Context(), input)
		if err != nil {
			writeResponse(writer, http.StatusBadRequest, Response{Error: err.Error()})
			return
		}
		writeResponse(writer, http.StatusOK, response)
		return
	}
	if networkInspectSafeRequest(input.Args) {
		response, err := handler.networkInspectSafeOp(request.Context(), input)
		if err != nil {
			writeResponse(writer, http.StatusBadRequest, Response{Error: err.Error()})
			return
		}
		writeResponse(writer, http.StatusOK, response)
		return
	}
	dir, err := handler.prepare(input)
	if err != nil {
		writeResponse(writer, http.StatusBadRequest, Response{Error: err.Error()})
		return
	}
	args := input.Args
	logs := len(args) >= 2 && args[0] == "compose" && args[1] == "logs"
	if logs {
		// The UI polls snapshots. Never read a container's entire log history.
		args = normalizeComposeLogsArgs(args)
	}
	if streamRunner, ok := handler.runner.(StreamingRunner); ok && supportsStream(args) && acceptsStream(request.Header.Get("Accept")) {
		writer.Header().Set("Content-Type", streamContentType)
		writer.Header().Set("X-Content-Type-Options", "nosniff")
		writer.WriteHeader(http.StatusOK)
		flusher, _ := writer.(http.Flusher)
		if flusher != nil {
			flusher.Flush()
		}
		chunkWriter := newStreamChunkWriter(writer, flusher, maxOutputBytes)
		runErr := streamRunner.RunStream(request.Context(), dir, chunkWriter, args...)
		if chunkWriter.wasTruncated() && runErr == nil {
			runErr = errors.New("Docker command output exceeds the limit")
		}
		finalFrame := streamFrame{Done: true}
		if runErr != nil {
			finalFrame.ExitCode = 1
			finalFrame.Error = boundedError(runErr)
		}
		_ = chunkWriter.writeFinal(finalFrame)
		return
	}
	output, runErr := handler.runner.Run(request.Context(), dir, args...)
	if composeConfigQuietRequest(args) {
		// Never return rendered compose YAML or interpolated .env output on success,
		// and always scrub and bound diagnostic output on validation failure.
		if runErr == nil {
			output = nil
		} else {
			output = []byte(scrubComposeConfigError(string(output), collectComposeEnvValues(input.Env, dir)))
		}
	}
	if logs && len(output) > maxLogSnapshotBytes {
		output = output[len(output)-maxLogSnapshotBytes:]
		for len(output) > 0 && !utf8.RuneStart(output[0]) {
			output = output[1:]
		}
	}
	if len(output) > maxOutputBytes {
		output = output[:maxOutputBytes]
		if runErr == nil {
			runErr = errors.New("Docker command output exceeds the limit")
		}
	}
	result := Response{Output: output}
	if runErr != nil {
		result.ExitCode = 1
		result.Error = boundedError(runErr)
	}
	writeResponse(writer, http.StatusOK, result)
}

func (handler *handler) removeWorkspace(input Request) error {
	if err := validateArgs(input.Args); err != nil {
		return err
	}
	if !workspaceRemoveRequest(input.Args) || input.Compose != "" || input.Env != "" || !validIdentity(input.AppID) {
		return errors.New("Docker workspace removal request is invalid")
	}
	root, err := filepath.Abs(handler.workspaceRoot)
	if err != nil || root == string(filepath.Separator) {
		return errors.New("Docker workspace root is invalid")
	}
	rootInfo, err := os.Lstat(root)
	if err != nil || !rootInfo.IsDir() || rootInfo.Mode()&os.ModeSymlink != 0 {
		return errors.New("Docker workspace root is not a managed directory")
	}
	target := filepath.Join(root, input.AppID)
	if filepath.Dir(target) != root {
		return errors.New("Docker compose workspace escapes the managed root")
	}
	targetInfo, err := os.Lstat(target)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil || !targetInfo.IsDir() || targetInfo.Mode()&os.ModeSymlink != 0 {
		return errors.New("Docker compose workspace is not a managed directory")
	}
	tombstone, err := os.MkdirTemp(root, workspaceTombstonePrefix)
	if err != nil {
		return errors.New("Docker compose workspace cleanup could not be prepared")
	}
	if err := os.Remove(tombstone); err != nil {
		return errors.New("Docker compose workspace cleanup could not be prepared")
	}
	if err := os.Rename(target, tombstone); err != nil {
		return errors.New("Docker compose workspace cleanup could not take ownership")
	}
	if err := os.RemoveAll(tombstone); err != nil {
		restoreErr := os.Rename(tombstone, target)
		return errors.Join(errors.New("Docker compose workspace cleanup failed"), restoreErr)
	}
	return nil
}

func workspaceRemoveRequest(args []string) bool {
	return len(args) == 2 && args[0] == "workspace" && args[1] == "remove"
}

func volumeRequest(args []string) bool {
	return len(args) == 3 && args[0] == "volume" && (args[1] == "archive" || args[1] == "restore" || args[1] == "bind-archive")
}

// volumeOp runs one host-mediated volume tar operation. Every helper-container
// argument is constructed here; plugin input only selects archive/restore and
// a validated volume name. Archives stage inside the calling app's workspace,
// so no path outside a managed workspace is read or written.
func (handler *handler) volumeOp(ctx context.Context, input Request) (Response, error) {
	if err := validateArgs(input.Args); err != nil {
		return Response{}, err
	}
	name := input.Args[2]
	if !validIdentity(name) {
		return Response{}, errors.New("Docker volume name is invalid")
	}
	if !validIdentity(input.AppID) || input.Compose != "" || input.Env != "" {
		return Response{}, errors.New("Docker volume request is invalid")
	}
	workspace := filepath.Join(handler.workspaceRoot, input.AppID)
	if filepath.Dir(workspace) != handler.workspaceRoot {
		return Response{}, errors.New("Docker compose workspace escapes the managed root")
	}
	if input.Args[1] == "bind-archive" {
		return handler.archiveBind(ctx, input.AppID, workspace, name)
	}
	staging := filepath.Join(workspace, filepath.FromSlash(pluginsdk.DockerVolumeStagingDir))
	if err := os.MkdirAll(staging, 0o700); err != nil {
		return Response{}, errors.New("Docker volume staging could not be prepared")
	}
	if err := chownIfSandbox(staging, handler.sandboxUID); err != nil {
		return Response{}, err
	}
	archiveFile := filepath.Join(staging, name+".tar")
	mount := "type=volume,source=" + name + ",target=/volume"
	switch input.Args[1] {
	case "archive":
		if _, err := handler.runner.Run(ctx, "", "volume", "inspect", name); err != nil {
			return Response{}, fmt.Errorf("Docker volume %q was not found", name)
		}
		args := []string{"run", "--rm", "--mount", mount, "-v", staging + ":/archive", pluginsdk.DockerVolumeHelperImage, "tar", "cf", "/archive/" + name + ".tar", "-C", "/volume", "."}
		output, runErr := handler.runner.Run(ctx, "", args...)
		if len(output) > maxOutputBytes {
			output = output[:maxOutputBytes]
		}
		if runErr != nil {
			return Response{Output: output, ExitCode: 1, Error: boundedError(runErr)}, nil
		}
		if err := chownIfSandbox(archiveFile, handler.sandboxUID); err != nil {
			return Response{}, err
		}
		return Response{Output: output, ArchivePath: path.Join(input.AppID, pluginsdk.DockerVolumeStagingDir, name+".tar")}, nil
	case "restore":
		if _, err := os.Stat(archiveFile); err != nil {
			return Response{}, fmt.Errorf("Docker volume archive for %q is missing", name)
		}
		if _, err := handler.runner.Run(ctx, "", "volume", "create", name); err != nil {
			return Response{}, errors.New("Docker volume could not be created")
		}
		args := []string{"run", "--rm", "--mount", mount, "-v", staging + ":/archive:ro", pluginsdk.DockerVolumeHelperImage, "tar", "xf", "/archive/" + name + ".tar", "-C", "/volume"}
		output, runErr := handler.runner.Run(ctx, "", args...)
		if len(output) > maxOutputBytes {
			output = output[:maxOutputBytes]
		}
		if runErr != nil {
			return Response{Output: output, ExitCode: 1, Error: boundedError(runErr)}, nil
		}
		return Response{Output: output}, nil
	}
	return Response{}, errors.New("Docker volume operation is not allowed")
}

func cleanupWorkspaceTombstones(root string) error {
	entries, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), workspaceTombstonePrefix) {
			continue
		}
		path := filepath.Join(root, entry.Name())
		if filepath.Dir(path) != root {
			return errors.New("Docker workspace tombstone escapes the managed root")
		}
		if err := os.RemoveAll(path); err != nil {
			return errors.New("Docker workspace tombstone cleanup failed")
		}
	}
	return nil
}

func (handler *handler) prepare(input Request) (string, error) {
	if err := validateArgs(input.Args); err != nil {
		return "", err
	}
	if input.Args[0] != "compose" {
		if input.AppID != "" || input.Compose != "" || input.Env != "" {
			return "", errors.New("Docker non-compose command included workspace data")
		}
		return "", nil
	}
	if !validIdentity(input.AppID) {
		return "", errors.New("Docker compose app identity is invalid")
	}
	dir := filepath.Join(handler.workspaceRoot, input.AppID)
	if filepath.Dir(dir) != handler.workspaceRoot {
		return "", errors.New("Docker compose workspace escapes the managed root")
	}
	if composeImageQuery(input.Args) {
		if _, err := os.Stat(filepath.Join(dir, "compose.yaml")); err != nil {
			return "", errors.New("Docker compose workspace is not initialized")
		}
		return dir, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	if err := chownIfSandbox(dir, handler.sandboxUID); err != nil {
		return "", err
	}
	if input.Compose != "" {
		if len(input.Compose) > 1<<20 {
			return "", errors.New("Docker compose document exceeds the limit")
		}
		if err := writeComposeFile(dir, input.Compose, handler.sandboxUID); err != nil {
			return "", err
		}
	}
	if input.Env != "" {
		if len(input.Env) > 1<<20 || strings.ContainsRune(input.Env, '\x00') {
			return "", errors.New("Docker compose environment exceeds the limit")
		}
		if err := writeEnvironmentFile(dir, input.Env, handler.sandboxUID); err != nil {
			return "", err
		}
	}
	if err := repairEmptyFileBindDirectories(dir, handler.sandboxUID); err != nil {
		return "", err
	}
	if _, err := os.Stat(filepath.Join(dir, "compose.yaml")); err != nil {
		return "", errors.New("Docker compose workspace is not initialized")
	}
	return dir, nil
}

func validateArgs(args []string) error {
	maxArgs := 8
	if len(args) > 0 && args[0] == "compose" {
		maxArgs = 134
	} else if inspectSafeRequest(args) {
		maxArgs = maxInspectTargets + 2
	}
	if len(args) == 0 || len(args) > maxArgs {
		return errors.New("Docker command arguments are invalid")
	}
	for index, arg := range args {
		format := (args[0] == "info" || len(args) > 1 && args[0] == "image" && args[1] == "inspect") && ((index > 0 && (args[index-1] == "--format" || args[index-1] == "-f")) || strings.HasPrefix(arg, "--format=") || strings.HasPrefix(arg, "-f="))
		if len(arg) > 1024 || strings.ContainsAny(arg, "\x00\r") || strings.Contains(arg, "\n") && !format {
			return errors.New("Docker command argument is invalid")
		}
	}
	switch args[0] {
	case "version":
		if len(args) == 3 && args[1] == "--format" && args[2] == "{{.Server.Version}}" {
			return nil
		}
	case "info":
		if len(args) == 1 || len(args) == 3 && (args[1] == "--format" || args[1] == "-f") || len(args) == 2 && (strings.HasPrefix(args[1], "--format=") || strings.HasPrefix(args[1], "-f=")) {
			return nil
		}
	case "ps":
		// Read-only container snapshot used by docker-app batch runtime status probing.
		if len(args) == 4 && args[1] == "--all" && args[2] == "--format" && args[3] == "{{json .}}" {
			return nil
		}
	case "stats":
		// Read-only non-streaming container resource snapshot.
		if len(args) == 5 && args[1] == "--no-stream" && args[2] == "--no-trunc" && args[3] == "--format" && args[4] == "{{json .}}" {
			return nil
		}
	case "compose":
		if len(args) == 2 {
			switch args[1] {
			case "start", "stop", "restart", "down", "pull", "ps", "logs":
				return nil
			}
		}
		if len(args) == 3 && (args[1] == "up" && args[2] == "-d" || args[1] == "rm" && args[2] == "-f" || composeConfigQuietRequest(args)) {
			return nil
		}
		if len(args) >= 2 && args[1] == "logs" {
			if _, ok := parseComposeLogsArgs(args); ok {
				return nil
			}
		}
		if len(args) > 2 && (args[1] == "start" || args[1] == "stop" || args[1] == "restart" || args[1] == "pull") && validComposeServices(args[2:]) {
			return nil
		}
		if composeImageQuery(args) && validIdentity(args[len(args)-1]) {
			return nil
		}
		if len(args) > 5 && args[1] == "up" && args[2] == "-d" && args[3] == "--no-deps" {
			switch args[4] {
			case "--wait":
				services := args[5:]
				if services[0] == "--pull=never" {
					services = services[1:]
				}
				if validComposeServices(services) {
					return nil
				}
			case "--force-recreate":
				services := args[5:]
				if services[0] == "--wait" {
					services = services[1:]
				}
				if validComposeServices(services) {
					return nil
				}
			}
		}
	case "workspace":
		if workspaceRemoveRequest(args) {
			return nil
		}
	case "volume":
		if volumeRequest(args) && validIdentity(args[2]) {
			return nil
		}
		if volumeInspectSafeRequest(args) && validInspectTargets(args[2:]) {
			return nil
		}
		if len(args) == 4 && args[1] == "ls" && args[2] == "--format" && args[3] == "{{json .}}" {
			return nil
		}
	case "network":
		if networkInspectSafeRequest(args) && validInspectTargets(args[2:]) {
			return nil
		}
		if len(args) == 4 && args[1] == "ls" && args[2] == "--format" && args[3] == "{{json .}}" {
			return nil
		}
	case "container":
		if len(args) == 3 && args[1] == "stop" && validContainerID(args[2]) {
			return nil
		}
		if containerInspectSafeRequest(args) && validContainerTargets(args[2:]) {
			return nil
		}
	case "system":
		// Read-only disk usage preview used by docker-app cleanup.
		if len(args) == 2 && args[1] == "df" {
			return nil
		}
	case "image":
		if len(args) == 4 && args[1] == "ls" && args[2] == "--format" && args[3] == "{{json .}}" {
			return nil
		}
		if len(args) == 3 && args[1] == "rm" && validImage(args[2]) {
			return nil
		}
		if len(args) == 3 && args[1] == "pull" && validImage(args[2]) {
			name, digest, found := strings.Cut(args[2], "@sha256:")
			if found && name != "" && !strings.Contains(name, "@") && len(digest) == 64 {
				if _, err := hex.DecodeString(digest); err == nil {
					return nil
				}
			}
		}
		if len(args) >= 3 && args[1] == "inspect" {
			images := 0
			for index := 2; index < len(args); index++ {
				arg := args[index]
				if arg == "--format" || arg == "-f" {
					index++
					if index >= len(args) {
						return errors.New("Docker image inspect format is missing")
					}
					continue
				}
				if strings.HasPrefix(arg, "--format=") || strings.HasPrefix(arg, "-f=") {
					continue
				}
				if !validImage(arg) {
					return errors.New("Docker image inspect reference is invalid")
				}
				images++
			}
			if images > 0 {
				return nil
			}
		}
		// Dangling images only; -a/--all and filters stay denied.
		if len(args) == 3 && args[1] == "prune" && args[2] == "-f" {
			return nil
		}
	case "builder":
		if len(args) == 5 && args[1] == "prune" && args[2] == "-f" && args[3] == "--keep-storage" && validKeepStorage(args[4]) {
			return nil
		}
	case "buildx":
		if len(args) == 6 && args[1] == "imagetools" && args[2] == "inspect" && args[3] == "--format" && args[4] == "{{.Manifest.Digest}}" && validImage(args[5]) {
			return nil
		}
	case "manifest":
		if len(args) == 4 && args[1] == "inspect" && args[2] == "--verbose" && validImage(args[3]) {
			return nil
		}
	}
	return errors.New("Docker command is not allowed")
}

func composeConfigQuietRequest(args []string) bool {
	return len(args) == 3 && args[0] == "compose" && args[1] == "config" && args[2] == "--quiet"
}

func scrubComposeConfigError(raw string, envValues []string) string {
	if raw == "" {
		return ""
	}
	if len(raw) > maxOutputBytes {
		raw = truncateUTF8Bytes(raw, maxOutputBytes)
	}
	cleaned := stripControlCharsPreserveNewlines(raw)
	for _, secret := range envValues {
		if secret == "" || secret == inspectRedactedValue {
			continue
		}
		cleaned = strings.ReplaceAll(cleaned, secret, inspectRedactedValue)
	}
	cleaned = scrubURLUserinfo(cleaned)
	cleaned = scrubSensitiveKeyValues(cleaned)
	if len(cleaned) > maxComposeConfigErrorBytes {
		cleaned = truncateUTF8Bytes(cleaned, maxComposeConfigErrorBytes)
	}
	return cleaned
}

func collectComposeEnvValues(inputEnv, dir string) []string {
	seen := make(map[string]struct{})
	add := func(content string) {
		for _, val := range extractDotEnvValues(content) {
			seen[val] = struct{}{}
		}
	}
	if inputEnv != "" {
		add(inputEnv)
	}
	if dir != "" {
		envPath := filepath.Join(dir, ".env")
		if info, statErr := os.Lstat(envPath); statErr == nil && info.Mode().IsRegular() {
			if f, err := os.Open(envPath); err == nil {
				raw, readErr := io.ReadAll(io.LimitReader(f, 1<<20))
				_ = f.Close()
				if readErr == nil && len(raw) > 0 {
					add(string(raw))
				}
			}
		}
	}
	if len(seen) == 0 {
		return nil
	}
	values := make([]string, 0, len(seen))
	for val := range seen {
		values = append(values, val)
	}
	sort.Slice(values, func(i, j int) bool {
		if len(values[i]) != len(values[j]) {
			return len(values[i]) > len(values[j])
		}
		return values[i] < values[j]
	})
	return values
}

func extractDotEnvValues(content string) []string {
	var out []string
	addCandidate := func(key, raw string) {
		cleaned := strings.TrimSpace(stripControlCharsPreserveNewlines(raw))
		if isTrivialComposeEnvValue(key, cleaned) {
			return
		}
		out = append(out, cleaned)
	}
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if strings.HasPrefix(trimmed, "export ") || strings.HasPrefix(trimmed, "export\t") {
			trimmed = strings.TrimSpace(trimmed[len("export"):])
		}
		key, rawVal, hasEq := strings.Cut(trimmed, "=")
		if !hasEq {
			continue
		}
		key = strings.TrimSpace(key)
		val := strings.TrimSpace(rawVal)
		if val == "" {
			continue
		}
		if val[0] == '"' || val[0] == '\'' {
			if closing := findClosingDotEnvQuote(val); closing > 0 {
				inner := val[1:closing]
				addCandidate(key, inner)
				if val[0] == '"' {
					if unescaped, err := strconv.Unquote(val[:closing+1]); err == nil && unescaped != inner {
						addCandidate(key, unescaped)
					}
				}
			} else {
				addCandidate(key, val)
				addCandidate(key, val[1:])
			}
		} else {
			addCandidate(key, val)
			if idx := indexDotEnvInlineComment(val); idx > 0 {
				addCandidate(key, val[:idx])
			}
		}
	}
	return out
}

func findClosingDotEnvQuote(val string) int {
	if len(val) < 2 {
		return -1
	}
	quote := val[0]
	for i := 1; i < len(val); i++ {
		if quote == '"' && val[i] == '\\' && i+1 < len(val) {
			i++
			continue
		}
		if val[i] == quote {
			return i
		}
	}
	return -1
}

func indexDotEnvInlineComment(val string) int {
	for i := 1; i < len(val); i++ {
		if val[i] == '#' && (val[i-1] == ' ' || val[i-1] == '\t') {
			return i
		}
	}
	return -1
}

func isTrivialComposeEnvValue(key, val string) bool {
	if len(val) < 4 || val == inspectRedactedValue {
		return true
	}
	if isSensitiveInspectKey(key) {
		return false
	}
	switch strings.ToLower(val) {
	case "true", "false", "null", "none", "local", "bridge", "host",
		"always", "unless-stopped", "on-failure", "http", "https",
		"latest", "default", "info", "warn", "debug", "error",
		"localhost", "0.0.0.0", "127.0.0.1":
		return true
	default:
		return false
	}
}

func stripControlCharsPreserveNewlines(value string) string {
	if value == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(value))
	for i := 0; i < len(value); {
		if value[i] == '\x1b' && i+1 < len(value) && value[i+1] == '[' {
			j := i + 2
			for j < len(value) && value[j] >= 0x30 && value[j] <= 0x3f {
				j++
			}
			for j < len(value) && value[j] >= 0x20 && value[j] <= 0x2f {
				j++
			}
			if j < len(value) && value[j] >= 0x40 && value[j] <= 0x7e {
				i = j + 1
				continue
			}
		}
		r, size := utf8.DecodeRuneInString(value[i:])
		i += size
		switch r {
		case '\r':
			if i < len(value) && value[i] == '\n' {
				i++
			}
			b.WriteByte('\n')
		case '\n':
			b.WriteByte('\n')
		case '\t':
			b.WriteByte(' ')
		default:
			if unicode.IsControl(r) {
				continue
			}
			b.WriteRune(r)
		}
	}
	return b.String()
}

func scrubSensitiveKeyValues(text string) string {
	if text == "" {
		return ""
	}
	lines := strings.Split(text, "\n")
	for idx, line := range lines {
		lines[idx] = scrubSensitiveKeyValuesLine(line)
	}
	return strings.Join(lines, "\n")
}

func scrubSensitiveKeyValuesLine(line string) string {
	var b strings.Builder
	b.Grow(len(line))
	for i := 0; i < len(line); {
		// Redact standalone "Bearer <token>" values.
		if (i == 0 || !isKeyIdentChar(line[i-1])) && matchWordFold(line, i, "Bearer") {
			valStart := skipSpaces(line, i+len("Bearer"))
			if valStart > i+len("Bearer") && valStart < len(line) {
				valEnd := scanSecretValue(line, valStart)
				if valEnd > valStart {
					b.WriteString(line[i:valStart])
					b.WriteString(inspectRedactedValue)
					i = valEnd
					continue
				}
			}
		}

		// Parse quoted or unquoted key followed by '=' or ':' (excluding '://').
		keyText, keyEnd, ok := scanKeyToken(line, i)
		if ok {
			sepIdx := skipSpaces(line, keyEnd)
			if sepIdx < len(line) && (line[sepIdx] == '=' || (line[sepIdx] == ':' && !strings.HasPrefix(line[sepIdx:], "://"))) {
				if isSensitiveInspectKey(keyText) {
					valStart := skipSpaces(line, sepIdx+1)
					if valStart < len(line) {
						valEnd := scanSecretValue(line, valStart)
						if valEnd > valStart {
							b.WriteString(line[i:valStart])
							b.WriteString(inspectRedactedValue)
							i = valEnd
							continue
						}
					}
				}
			}
		}

		b.WriteByte(line[i])
		i++
	}
	return b.String()
}

func scanKeyToken(line string, start int) (string, int, bool) {
	if start >= len(line) {
		return "", start, false
	}
	if line[start] == '"' || line[start] == '\'' {
		quote := line[start]
		j := start + 1
		for j < len(line) && isKeyIdentChar(line[j]) {
			j++
		}
		if j > start+1 && j < len(line) && line[j] == quote {
			return line[start+1 : j], j + 1, true
		}
		return "", start, false
	}
	if start > 0 && isKeyIdentChar(line[start-1]) {
		return "", start, false
	}
	j := start
	for j < len(line) && isKeyIdentChar(line[j]) {
		j++
	}
	if j == start {
		return "", start, false
	}
	return line[start:j], j, true
}

func scanSecretValue(line string, start int) int {
	if start >= len(line) {
		return start
	}
	if line[start] == '"' || line[start] == '\'' {
		quote := line[start]
		j := start + 1
		for j < len(line) {
			if line[j] == '\\' && quote == '"' && j+1 < len(line) {
				j += 2
				continue
			}
			if line[j] == quote {
				return j + 1
			}
			j++
		}
		return len(line)
	}
	for _, scheme := range []string{"Bearer", "Basic", "Token"} {
		if matchWordFold(line, start, scheme) {
			tokStart := skipSpaces(line, start+len(scheme))
			if tokStart > start+len(scheme) && tokStart < len(line) {
				tokEnd := scanUnquotedSecretToken(line, tokStart)
				if tokEnd > tokStart {
					return tokEnd
				}
			}
		}
	}
	return scanUnquotedSecretToken(line, start)
}

func scanUnquotedSecretToken(line string, start int) int {
	j := start
	for j < len(line) {
		switch line[j] {
		case ' ', ',', ';', ')', ']', '}', '"', '\'':
			return j
		}
		j++
	}
	return j
}

func skipSpaces(line string, start int) int {
	j := start
	for j < len(line) && line[j] == ' ' {
		j++
	}
	return j
}

func isKeyIdentChar(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_' || b == '.' || b == '-'
}

func matchWordFold(s string, start int, word string) bool {
	end := start + len(word)
	if end > len(s) || !strings.EqualFold(s[start:end], word) {
		return false
	}
	if end < len(s) && isKeyIdentChar(s[end]) {
		return false
	}
	return true
}

func composeImageQuery(args []string) bool {
	return len(args) == 4 && args[1] == "images" && args[2] == "--format=json" ||
		len(args) == 5 && args[1] == "ps" && args[2] == "--all" && args[3] == "--format=json"
}

type composeLogsSpec struct {
	hasNoColor    bool
	hasTimestamps bool
	hasTail       bool
	hasSince      bool
	hasUntil      bool
	hasService    bool
}

func parseComposeLogsArgs(args []string) (composeLogsSpec, bool) {
	if len(args) < 2 || args[0] != "compose" || args[1] != "logs" {
		return composeLogsSpec{}, false
	}
	var spec composeLogsSpec
	for i := 2; i < len(args); i++ {
		switch args[i] {
		case "--no-color":
			if spec.hasNoColor {
				return composeLogsSpec{}, false
			}
			spec.hasNoColor = true
		case "--timestamps":
			if spec.hasTimestamps {
				return composeLogsSpec{}, false
			}
			spec.hasTimestamps = true
		case "--tail":
			if spec.hasTail || i+1 >= len(args) {
				return composeLogsSpec{}, false
			}
			i++
			if !validLogTail(args[i]) {
				return composeLogsSpec{}, false
			}
			spec.hasTail = true
		case "--since":
			if spec.hasSince || i+1 >= len(args) {
				return composeLogsSpec{}, false
			}
			i++
			if !validLogSince(args[i]) {
				return composeLogsSpec{}, false
			}
			spec.hasSince = true
		case "--until":
			if spec.hasUntil || i+1 >= len(args) {
				return composeLogsSpec{}, false
			}
			i++
			if !validLogSince(args[i]) {
				return composeLogsSpec{}, false
			}
			spec.hasUntil = true
		default:
			if i != len(args)-1 || !validIdentity(args[i]) {
				return composeLogsSpec{}, false
			}
			spec.hasService = true
		}
	}
	return spec, true
}

func normalizeComposeLogsArgs(args []string) []string {
	spec, ok := parseComposeLogsArgs(args)
	if !ok || spec.hasTail {
		return args
	}
	out := make([]string, 0, len(args)+2)
	if spec.hasService {
		out = append(out, args[:len(args)-1]...)
		out = append(out, "--tail", defaultComposeLogTail, args[len(args)-1])
		return out
	}
	out = append(out, args...)
	out = append(out, "--tail", defaultComposeLogTail)
	return out
}

func validLogTail(value string) bool {
	if value == "" || len(value) > 4 || value[0] == '0' {
		return false
	}
	for i := 0; i < len(value); i++ {
		if value[i] < '0' || value[i] > '9' {
			return false
		}
	}
	n, err := strconv.Atoi(value)
	return err == nil && n >= minComposeLogTail && n <= maxComposeLogTail
}

func validLogSince(value string) bool {
	if value == "" || len(value) > maxComposeLogSinceLen || value != strings.TrimSpace(value) {
		return false
	}
	if validLogDuration(value) {
		return true
	}
	if strings.ContainsAny(value, "\x00\r\n\t ") {
		return false
	}
	_, err := time.Parse(time.RFC3339Nano, value)
	return err == nil
}

func validLogDuration(value string) bool {
	if len(value) < 2 || len(value) > 5 {
		return false
	}
	unit := value[len(value)-1]
	if unit != 's' && unit != 'm' && unit != 'h' && unit != 'd' {
		return false
	}
	for i := 0; i < len(value)-1; i++ {
		if value[i] < '0' || value[i] > '9' {
			return false
		}
	}
	return true
}

func validComposeServices(services []string) bool {
	if len(services) == 0 || len(services) > 128 {
		return false
	}
	for _, service := range services {
		if !validIdentity(service) {
			return false
		}
	}
	return true
}

func validIdentity(value string) bool {
	if value == "" || len(value) > 128 || value != strings.TrimSpace(value) || value[0] == '-' {
		return false
	}
	for _, char := range value {
		if char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= '0' && char <= '9' || strings.ContainsRune("._-", char) {
			continue
		}
		return false
	}
	return true
}

func validImage(value string) bool {
	if value == "" || len(value) > 512 || value != strings.TrimSpace(value) || value[0] == '-' || strings.ContainsAny(value, "\x00\r\n\t ") {
		return false
	}
	return true
}

// validKeepStorage accepts a positive Docker size with a k/m/g/t unit.
// The keep amount is a plugin policy (currently 2GB); the proxy only
// requires a bounded size so builder prune cannot omit keep-storage or
// pass 0/bytes-only values that wipe the cache.
func validKeepStorage(value string) bool {
	if value == "" || len(value) > 16 || value != strings.TrimSpace(value) {
		return false
	}
	split := 0
	for split < len(value) && value[split] >= '0' && value[split] <= '9' {
		split++
	}
	if split == 0 || split == len(value) {
		return false
	}
	amount, err := strconv.ParseUint(value[:split], 10, 64)
	if err != nil || amount == 0 {
		return false
	}
	switch strings.ToLower(value[split:]) {
	case "k", "kb", "ki", "kib", "m", "mb", "mi", "mib", "g", "gb", "gi", "gib", "t", "tb", "ti", "tib":
		return true
	default:
		return false
	}
}

func writeComposeFile(dir, compose string, uid int) error {
	return writeWorkspaceDocument(dir, ".compose-*.yaml", "compose.yaml", compose, 0o644, uid)
}

func writeEnvironmentFile(dir, value string, uid int) error {
	return writeWorkspaceDocument(dir, ".env-*", ".env", value, 0o640, uid)
}

func writeWorkspaceDocument(dir, pattern, name, contents string, mode os.FileMode, uid int) error {
	temporary, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer func() { _ = os.Remove(temporaryPath) }()
	if err := temporary.Chmod(mode); err != nil {
		_ = temporary.Close()
		return err
	}
	if _, err := io.WriteString(temporary, contents); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	target := filepath.Join(dir, name)
	if err := os.Rename(temporaryPath, target); err != nil {
		return err
	}
	return chownIfSandbox(target, uid)
}

func chownIfSandbox(path string, uid int) error {
	if uid <= 0 {
		return nil
	}
	if err := os.Chown(path, uid, uid); err != nil {
		return errors.New("Docker compose workspace ownership could not be assigned")
	}
	return nil
}

// fileBindName reports names that should materialize as files, not directories.
// filepath.Ext(".env") and filepath.Ext(".cache") both return the whole name, so
// a non-empty Ext() check would convert cache directories into files.
func fileBindName(base string) bool {
	if base == "" {
		return false
	}
	lower := strings.ToLower(base)
	if lower == ".env" || strings.HasPrefix(lower, ".env.") {
		return true
	}
	ext := filepath.Ext(base)
	return ext != "" && ext != base
}

func repairEmptyFileBindDirectories(dir string, uid int) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if !fileBindName(entry.Name()) {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		children, readErr := os.ReadDir(path)
		if readErr != nil {
			return readErr
		}
		if len(children) > 0 {
			continue
		}
		if err := os.Remove(path); err != nil {
			return errors.New("Docker file bind could not replace an empty directory")
		}
		file, createErr := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o644)
		if createErr != nil {
			return createErr
		}
		if err := file.Close(); err != nil {
			return err
		}
		if err := chownIfSandbox(path, uid); err != nil {
			return err
		}
	}
	return nil
}

func copyExecutable(source, target string) error {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	output, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o555)
	if err != nil {
		return err
	}
	if _, err := io.Copy(output, input); err != nil {
		_ = output.Close()
		_ = os.Remove(target)
		return err
	}
	if err := output.Sync(); err != nil {
		_ = output.Close()
		_ = os.Remove(target)
		return err
	}
	return output.Close()
}

func RunCLI(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	endpoint := strings.TrimSpace(os.Getenv(EndpointEnv))
	cookieFile := strings.TrimSpace(os.Getenv(CookieFileEnv))
	if !strings.HasPrefix(endpoint, "unix:") || cookieFile == "" {
		_, _ = io.WriteString(stderr, "docker proxy is unavailable\n")
		return 1
	}
	request := Request{Args: append([]string(nil), args...)}
	if len(args) > 0 && (args[0] == "compose" || args[0] == "workspace" || volumeRequest(args)) {
		cwd, err := os.Getwd()
		if err != nil {
			_, _ = fmt.Fprintln(stderr, err)
			return 1
		}
		request.AppID = filepath.Base(cwd)
		if args[0] == "compose" && !composeImageQuery(args) {
			for _, name := range []string{"compose.yaml", "docker-compose.yml", "docker-compose.yaml"} {
				payload, readErr := os.ReadFile(filepath.Join(cwd, name))
				if readErr == nil {
					request.Compose = string(payload)
					break
				}
				if !errors.Is(readErr, os.ErrNotExist) {
					_, _ = fmt.Fprintln(stderr, readErr)
					return 1
				}
			}
			if environment, readErr := os.ReadFile(filepath.Join(cwd, ".env")); readErr == nil {
				request.Env = string(environment)
			} else if !errors.Is(readErr, os.ErrNotExist) {
				_, _ = fmt.Fprintln(stderr, readErr)
				return 1
			}
		}
	}
	payload, err := json.Marshal(request)
	if err != nil || len(payload) > maxPayloadBytes {
		_, _ = io.WriteString(stderr, "docker proxy request is invalid\n")
		return 1
	}
	cookie, err := os.ReadFile(cookieFile)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	transport := &http.Transport{DialContext: func(dialCtx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(dialCtx, "unix", strings.TrimPrefix(endpoint, "unix:"))
	}}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport}
	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://docker-proxy"+proxyPath, bytes.NewReader(payload))
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	httpRequest.Header.Set("Content-Type", "application/json")
	if supportsStream(args) {
		httpRequest.Header.Set("Accept", streamContentType+", application/json")
	}
	httpRequest.Header.Set(credentialHeader, string(cookie))
	response, err := client.Do(httpRequest)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	defer response.Body.Close()
	if isStreamResponse(response.Header.Get("Content-Type")) {
		return consumeStreamResponse(response, stdout, stderr)
	}
	var result Response
	decoder := json.NewDecoder(io.LimitReader(response.Body, maxPayloadBytes))
	if err := decoder.Decode(&result); err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	if len(result.Output) > 0 {
		_, _ = stdout.Write(result.Output)
	}
	if result.Error != "" && len(result.Output) == 0 {
		_, _ = io.WriteString(stderr, result.Error+"\n")
	}
	if response.StatusCode != http.StatusOK || result.ExitCode != 0 || result.Error != "" {
		return 1
	}
	return 0
}

func isStreamResponse(contentType string) bool {
	mediaType, _, _ := strings.Cut(contentType, ";")
	return strings.EqualFold(strings.TrimSpace(mediaType), streamContentType)
}

func consumeStreamResponse(response *http.Response, stdout, stderr io.Writer) int {
	reader := bufio.NewReaderSize(io.LimitReader(response.Body, maxStreamBodyBytes), 64<<10)
	wroteOutput := false
	sawDone := false
	finalExitCode := 0
	finalError := ""
	for {
		line, err := readStreamLine(reader, maxPayloadBytes)
		if len(bytes.TrimSpace(line)) > 0 {
			var frame streamFrame
			if unmarshalErr := json.Unmarshal(line, &frame); unmarshalErr != nil {
				_, _ = fmt.Fprintln(stderr, unmarshalErr)
				return 1
			}
			if len(frame.Chunk) > 0 {
				wroteOutput = true
				_, _ = stdout.Write(frame.Chunk)
			}
			if frame.Done {
				sawDone = true
				finalExitCode = frame.ExitCode
				finalError = frame.Error
				break
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			_, _ = fmt.Fprintln(stderr, err)
			return 1
		}
	}
	if !sawDone {
		if !wroteOutput {
			_, _ = io.WriteString(stderr, "docker proxy stream ended unexpectedly\n")
		}
		return 1
	}
	if finalError != "" && !wroteOutput {
		_, _ = io.WriteString(stderr, finalError+"\n")
	}
	if response.StatusCode != http.StatusOK || finalExitCode != 0 || finalError != "" {
		return 1
	}
	return 0
}

func readStreamLine(reader *bufio.Reader, limit int) ([]byte, error) {
	var line []byte
	for {
		fragment, err := reader.ReadSlice('\n')
		if len(line)+len(fragment) > limit {
			return nil, errors.New("docker proxy stream frame exceeds the limit")
		}
		line = append(line, fragment...)
		if err == nil {
			return line, nil
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if errors.Is(err, io.EOF) && len(line) > 0 {
			return line, io.EOF
		}
		return nil, err
	}
}

func writeResponse(writer http.ResponseWriter, status int, response Response) {
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(response)
}

func ensureJSONEOF(decoder *json.Decoder) error {
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return errors.New("trailing JSON data")
	}
	return nil
}

func boundedError(err error) string {
	if err == nil {
		return ""
	}
	text := err.Error()
	if len(text) > 512 {
		text = text[:512]
	}
	return text
}
