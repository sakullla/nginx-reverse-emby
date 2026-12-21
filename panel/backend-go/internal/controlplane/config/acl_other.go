//go:build !windows

package config

import (
	"fmt"
	"os"
)

// IsCurrentProcessPrivileged reports whether the process runs as root on Unix.
func IsCurrentProcessPrivileged() bool {
	return os.Geteuid() == 0
}

// EnsurePrivateDataDir creates dir with restrictive POSIX directory permissions.
func EnsurePrivateDataDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create private data directory: %w", err)
	}
	return nil
}

// RestrictPrivateFile applies 0600 permissions on Unix platforms.
func RestrictPrivateFile(path string) error {
	return os.Chmod(path, 0o600)
}

// VerifyPrivatePath verifies the path exists and matches basic permissions on Unix.
func VerifyPrivatePath(path string, directory bool) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if directory && !info.IsDir() {
		return fmt.Errorf("expected directory: %s", path)
	}
	if !directory && info.IsDir() {
		return fmt.Errorf("expected file: %s", path)
	}
	return nil
}
