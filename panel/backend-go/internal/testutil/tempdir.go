// Package testutil provides isolated fixtures for control-plane tests.
package testutil

import "testing"

// WritableDataDir restores write permissions on sealed plugin directories
// before testing removes its temporary tree.
func WritableDataDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Cleanup(func() {
		if err := restoreWritableTestTree(dir); err != nil {
			t.Errorf("restore temporary data directory: %v", err)
		}
	})
	return dir
}
