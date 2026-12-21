//go:build !windows

package main

import (
	"os"
	"strings"
)

const defaultWindowsServiceName = "nre-agent"

func isWindowsService() bool {
	return false
}

func cleanupStaleOldBinary() {}

func resolveServiceName(explicit string) string {
	serviceName := strings.TrimSpace(explicit)
	if serviceName == "" {
		serviceName = strings.TrimSpace(os.Getenv("NRE_WINDOWS_SERVICE_NAME"))
	}
	if serviceName == "" {
		serviceName = defaultWindowsServiceName
	}
	return serviceName
}

func runWindowsService(cliOptions) error {
	return nil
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
