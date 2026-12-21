//go:build !windows

package main

import (
	"errors"
	"strings"
)

const defaultWindowsServiceName = "nre-panel"

func isWindowsService() bool {
	return false
}

func cleanupStaleOldBinary() {}

func resolveServiceName(explicit string) string {
	if s := strings.TrimSpace(explicit); s != "" {
		return s
	}
	return defaultWindowsServiceName
}

func runWindowsService(cliOptions) error {
	return errors.New("windows service mode is only supported on Windows")
}

type localServiceStatus struct {
	Supported  bool   `json:"supported"`
	Name       string `json:"name"`
	Installed  bool   `json:"installed"`
	State      string `json:"state"`
	StartType  string `json:"start_type,omitempty"`
	BinaryPath string `json:"binary_path,omitempty"`
	Note       string `json:"note,omitempty"`
}

func queryLocalServiceStatus(serviceName string) localServiceStatus {
	return localServiceStatus{
		Supported: false,
		Name:      resolveServiceName(serviceName),
		State:     "not_applicable",
		Note:      "Windows Service status is only available on Windows",
	}
}

func classifyListenError(addr string, err error) (code string, hint string) {
	if err == nil {
		return "", ""
	}
	return classifyListenErrorByMessage(addr, err.Error())
}
