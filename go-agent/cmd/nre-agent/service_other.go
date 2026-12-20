//go:build !windows

package main

func isWindowsService() bool {
	return false
}

func cleanupStaleOldBinary() {}

func runWindowsService(cliOptions) error {
	return nil
}
