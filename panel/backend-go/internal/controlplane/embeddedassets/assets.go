package embeddedassets

import (
	"bytes"
	"embed"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync/atomic"
)

//go:embed all:frontend all:scripts official-market.lock
var defaultBundle embed.FS

type fsBox struct {
	fsys fs.FS
}

var bundleOverride atomic.Pointer[fsBox]

func activeBundle() fs.FS {
	if box := bundleOverride.Load(); box != nil && box.fsys != nil {
		return box.fsys
	}
	return defaultBundle
}

// WithBundleForTest temporarily swaps the active embedded asset bundle for unit
// tests and returns a restore callback.
func WithBundleForTest(fsys fs.FS) func() {
	prev := bundleOverride.Swap(&fsBox{fsys: fsys})
	return func() {
		bundleOverride.Store(prev)
	}
}

// FrontendFS returns the embedded frontend dist filesystem when index.html has
// been bundled into the binary (e.g. standalone Windows release builds).
func FrontendFS() (fs.FS, bool) {
	sub, err := fs.Sub(activeBundle(), "frontend")
	if err != nil {
		return nil, false
	}
	info, err := fs.Stat(sub, "index.html")
	if err != nil || info.IsDir() || info.Size() == 0 {
		return nil, false
	}
	return sub, true
}

// ReadScript returns an embedded enrollment/helper script such as
// join-agent.sh or join-agent.ps1 when bundled into the binary.
func ReadScript(name string) ([]byte, error) {
	cleaned := strings.TrimSpace(name)
	if cleaned == "" || strings.ContainsAny(cleaned, `/\`) || strings.HasPrefix(cleaned, ".") || cleaned != path.Base(cleaned) {
		return nil, fs.ErrNotExist
	}
	data, err := fs.ReadFile(activeBundle(), path.Join("scripts", cleaned))
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, fs.ErrNotExist
	}
	return data, nil
}

// ReadOfficialMarketLock returns the embedded official-market.lock trust policy.
func ReadOfficialMarketLock() ([]byte, error) {
	data, err := fs.ReadFile(activeBundle(), "official-market.lock")
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, fs.ErrNotExist
	}
	return data, nil
}

// HasDotSegment reports whether a slash-separated relative path contains any
// hidden dot segment (such as .gitkeep).
func HasDotSegment(relativePath string) bool {
	for _, seg := range strings.Split(relativePath, "/") {
		if strings.HasPrefix(seg, ".") {
			return true
		}
	}
	return false
}

// ExecutableDir returns the directory containing the currently running
// executable, or an empty string if unavailable.
func ExecutableDir() string {
	exePath, err := os.Executable()
	if err != nil || strings.TrimSpace(exePath) == "" {
		return ""
	}
	return filepath.Dir(filepath.Clean(exePath))
}
