package http

import "testing"

// newWritableTestDataDir allocates a temporary control-plane data directory and
// restores directory/file write permissions before t.TempDir() runs os.RemoveAll.
// This ensures non-root and Windows test runners can clean up read-only sealed
// directories such as plugins/packages created by NewRouter.
func newWritableTestDataDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Cleanup(func() {
		_ = restoreWritableTestTree(dir)
	})
	return dir
}
