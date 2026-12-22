//go:build !windows

package testutil

import (
	"io/fs"
	"os"
	"path/filepath"
)

func restoreWritableTestTree(root string) error {
	return filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if entry.IsDir() {
			_ = os.Chmod(path, 0o700)
		}
		return nil
	})
}
