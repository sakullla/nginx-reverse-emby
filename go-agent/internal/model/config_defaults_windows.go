//go:build windows

package model

import "os"

func defaultAgentIDForOS() string {
	return "windows-agent"
}

func defaultAgentNameForOS() string {
	return "windows-agent"
}

func defaultDataDirForOS() string {
	return resolveWindowsDataDir(os.Getenv)
}
