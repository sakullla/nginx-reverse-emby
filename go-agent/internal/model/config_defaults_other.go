//go:build !windows

package model

func defaultAgentIDForOS() string {
	return defaultAgentID
}

func defaultAgentNameForOS() string {
	return defaultAgentName
}

func defaultDataDirForOS() string {
	return defaultDataDir
}
