package main

import (
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
)

const defaultServiceLogMaxBytes int64 = 10 << 20 // 10 MiB

type rotatingLogWriter struct {
	mu       sync.Mutex
	path     string
	maxBytes int64
	file     *os.File
	size     int64
}

func openRotatingLogWriter(path string, maxBytes int64) (*rotatingLogWriter, error) {
	if maxBytes <= 0 {
		maxBytes = defaultServiceLogMaxBytes
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("create log directory: %w", err)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, fmt.Errorf("open log file %q: %w", path, err)
	}
	var size int64
	if info, statErr := f.Stat(); statErr == nil {
		size = info.Size()
	}
	return &rotatingLogWriter{
		path:     path,
		maxBytes: maxBytes,
		file:     f,
		size:     size,
	}, nil
}

func (w *rotatingLogWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		return 0, os.ErrClosed
	}
	if w.maxBytes > 0 && w.size > 0 && w.size+int64(len(p)) > w.maxBytes {
		if err := w.rotateLocked(); err != nil {
			return 0, err
		}
	}
	n, err := w.file.Write(p)
	w.size += int64(n)
	return n, err
}

func (w *rotatingLogWriter) rotateLocked() error {
	if w.file != nil {
		_ = w.file.Sync()
		_ = w.file.Close()
		w.file = nil
	}
	// A Windows log viewer may hold the backup open. Keep appending to the
	// current log if replacement fails, then retry on the next write.
	if err := os.Rename(w.path, w.path+".1"); err == nil {
		w.size = 0
	}
	f, err := os.OpenFile(w.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	w.file = f
	return nil
}

func (w *rotatingLogWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		return nil
	}
	err := w.file.Close()
	w.file = nil
	return err
}

type bestEffortWriter struct {
	w io.Writer
}

func (b bestEffortWriter) Write(p []byte) (int, error) {
	if b.w != nil {
		_, _ = b.w.Write(p)
	}
	return len(p), nil
}

func defaultControlPlaneLogPath(dataDir string) string {
	if explicit := strings.TrimSpace(os.Getenv("NRE_LOG_FILE")); explicit != "" {
		return filepath.Clean(explicit)
	}
	dataDir = strings.TrimSpace(dataDir)
	if dataDir == "" {
		dataDir = strings.TrimSpace(os.Getenv("NRE_CONTROL_PLANE_DATA_DIR"))
	}
	if dataDir == "" {
		dataDir = strings.TrimSpace(os.Getenv("PANEL_DATA_ROOT"))
	}
	if dataDir == "" {
		dataDir = config.Default().DataDir
	}
	return filepath.Join(dataDir, "logs", "control-plane.log")
}

func attachRotatingLogOutput(logPath string) (*rotatingLogWriter, func()) {
	writer, err := openRotatingLogWriter(logPath, defaultServiceLogMaxBytes)
	if err != nil {
		return nil, func() {}
	}
	prev := log.Writer()
	// Place the rotating file writer first so a disconnected stderr in Windows
	// Service mode can never prevent log entries from reaching disk.
	log.SetOutput(io.MultiWriter(writer, bestEffortWriter{w: prev}))
	return writer, func() {
		log.SetOutput(prev)
		_ = writer.Close()
	}
}

func cleanupStaleOldFilesForExecutable(exePath string) {
	exePath = strings.TrimSpace(exePath)
	if exePath == "" {
		return
	}
	candidates := []string{exePath + ".old"}
	if matches, err := filepath.Glob(exePath + ".old.*"); err == nil {
		candidates = append(candidates, matches...)
	}
	for _, candidate := range candidates {
		info, err := os.Lstat(candidate)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		_ = os.Chmod(candidate, 0o600)
		_ = os.Remove(candidate)
	}
}
