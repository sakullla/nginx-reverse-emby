//go:build windows

package config

import (
	"os"
	"path/filepath"
)

func defaultDataDirForOS() string {
	return resolveWindowsDataDir(IsCurrentProcessPrivileged(), os.Getenv)
}

func defaultFrontendDistDirForOS(dataDir string) string {
	if dataDir == "" {
		dataDir = defaultDataDirForOS()
	}
	return filepath.Join(dataDir, "frontend", "dist")
}

func defaultPublicAssetsDirForOS(dataDir string) string {
	if dataDir == "" {
		dataDir = defaultDataDirForOS()
	}
	return filepath.Join(dataDir, "agent-assets")
}
