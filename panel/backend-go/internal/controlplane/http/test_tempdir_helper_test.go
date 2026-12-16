package http

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// newWritableTestDataDir allocates a temporary control-plane data directory and
// restores directory write bits before t.TempDir() runs os.RemoveAll. This
// ensures non-root test runners can clean up read-only sealed directories such
// as plugins/packages created by NewRouter.
func newWritableTestDataDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Cleanup(func() {
		_ = filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if entry.IsDir() {
				_ = os.Chmod(path, 0o700)
			}
			return nil
		})
	})
	return dir
}
