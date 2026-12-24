//go:build linux && !integration

package pluginhost

import (
	"os"
	"runtime"
	"testing"
)

func TestDirectoryValidationBorrowsLauncherDescriptor(t *testing.T) {
	directory, err := os.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	identity, err := backendFileIdentity(directory)
	if err != nil {
		t.Fatal(err)
	}
	fd := int(directory.Fd())
	if err := verifyBackendDirectoryFD(fd, identity); err != nil {
		t.Fatal(err)
	}
	// The launcher still needs this descriptor for the final namespace.
	// A second owning os.File would close it when collected.
	runtime.GC()
	runtime.GC()
	if actual, err := backendFileIdentity(directory); err != nil || actual != identity {
		t.Fatalf("launcher descriptor lost after verification: %v", err)
	}
}
