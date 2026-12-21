//go:build windows

package marketplace

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func TestSealAndUnsealCacheTreeWindows(t *testing.T) {
	token := windows.GetCurrentProcessToken()
	ownerSID, err := currentProcessTokenOwnerSID(token)
	if err != nil || ownerSID == nil {
		t.Fatalf("currentProcessTokenOwnerSID() = (%v, %v), want non-nil SID", ownerSID, err)
	}

	root := t.TempDir()
	nestedDir := filepath.Join(root, "pkg")
	if err := os.MkdirAll(nestedDir, 0o755); err != nil {
		t.Fatal(err)
	}
	filePath := filepath.Join(nestedDir, "manifest.json")
	if err := os.WriteFile(filePath, []byte(`{"ok":true}`), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := sealCacheTree(root); err != nil {
		t.Fatalf("sealCacheTree() error = %v", err)
	}
	t.Cleanup(func() {
		_ = unsealCacheTree(root)
	})

	if err := verifyCachePathSealed(root, true); err != nil {
		t.Fatalf("verifyCachePathSealed(root) error = %v", err)
	}
	if err := verifyCachePathSealed(filePath, false); err != nil {
		t.Fatalf("verifyCachePathSealed(file) error = %v", err)
	}
	if err := unsealCacheTree(root); err != nil {
		t.Fatalf("unsealCacheTree() error = %v", err)
	}
}
