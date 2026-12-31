//go:build integration

package core

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
)

func TestIntegrationPackageCoordinatorStagesThrottledHTTPWithoutBlockingHeartbeats(t *testing.T) {
	payload := bytes.Repeat([]byte("verified-package-block"), 4096)
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		flusher, _ := w.(http.Flusher)
		chunkSize := len(payload) / 8
		for offset := 0; offset < len(payload); offset += chunkSize {
			end := min(offset+chunkSize, len(payload))
			if _, err := w.Write(payload[offset:end]); err != nil {
				return
			}
			if flusher != nil {
				flusher.Flush()
			}
			time.Sleep(8 * time.Millisecond)
		}
	}))
	defer server.Close()

	dir := t.TempDir()
	mgr := testUpdateManager(dir, filepath.Join(dir, "current-agent"), nil)
	pkg := model.VersionPackage{
		URL: server.URL, SHA256: sumSHA256(payload), Platform: "linux-amd64",
		Filename: "nre-agent-linux-amd64", Size: int64(len(payload)),
	}
	coordinator := NewPackageStageCoordinator()
	if err := coordinator.Ensure(t.Context(), mgr, pkg); !errors.Is(err, errPackageStagePending) {
		t.Fatalf("Ensure() error = %v, want staging pending", err)
	}

	heartbeats := 0
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		err := coordinator.Ensure(t.Context(), mgr, pkg)
		if err == nil {
			break
		}
		if !errors.Is(err, errPackageStagePending) {
			t.Fatalf("Ensure(staging) error = %v", err)
		}
		heartbeats++
		time.Sleep(5 * time.Millisecond)
	}
	if heartbeats < 3 {
		t.Fatalf("heartbeat opportunities during throttled Stage = %d, want at least 3", heartbeats)
	}
	if requests.Load() != 1 {
		t.Fatalf("throttled package requests = %d, want 1", requests.Load())
	}
	coordinator.mu.Lock()
	attempt := coordinator.attempt
	coordinator.mu.Unlock()
	if attempt == nil || attempt.state != packageStageReady || attempt.stagedPath == "" {
		t.Fatalf("verified Stage attempt = %+v, want ready path", attempt)
	}
}

func TestIntegrationActivateExecFailureRestoresPreviousPointer(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	targetPath := writeTestBinary(t, dir, "nre-agent", []byte("old-agent"))
	sourcePath := writeTestBinary(t, dir, "source-agent", []byte("new-agent"))
	execErr := errors.New("exec failed")
	mgr := testUpdateManager(dir, targetPath, func(context.Context, string, []string, []string) error { return execErr })
	stagedPath, err := mgr.Stage(t.Context(), testVersionPackage(sourcePath, []byte("new-agent")))
	if err != nil {
		t.Fatal(err)
	}

	err = mgr.Activate(t.Context(), stagedPath, "2.0.0")
	if !errors.Is(err, execErr) {
		t.Fatalf("Activate() error = %v", err)
	}
	current, err := mgr.CurrentPackage()
	if err != nil || current.Manifest.SHA256 != sumSHA256([]byte("old-agent")) {
		t.Fatalf("restored current pointer = %+v, %v", current, err)
	}
	previous, err := mgr.PreviousPackage()
	if err != nil || previous.Manifest.SHA256 != sumSHA256([]byte("new-agent")) {
		t.Fatalf("retained failed pointer = %+v, %v", previous, err)
	}
}

func testUpdateManager(root, executablePath string, execFn ExecFunc) *UpdateManager {
	mgr := NewUpdateManager(root, executablePath, nil, nil, execFn, nil)
	mgr.platform = "linux-amd64"
	return mgr
}

func testVersionPackage(sourcePath string, payload []byte) model.VersionPackage {
	return model.VersionPackage{
		URL:      fileURL(sourcePath),
		SHA256:   sumSHA256(payload),
		Platform: "linux-amd64",
		Filename: "nre-agent-linux-amd64",
		Size:     int64(len(payload)),
	}
}

func writeTestBinary(t *testing.T, dir, name string, payload []byte) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, payload, 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func sumSHA256(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func fileURL(path string) string {
	return "file:///" + filepath.ToSlash(path)
}
