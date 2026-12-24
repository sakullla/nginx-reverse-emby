//go:build linux && !integration

package process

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
	identity, err := linuxFileIdentity(directory)
	if err != nil {
		t.Fatal(err)
	}
	fd := int(directory.Fd())
	if err := verifyLinuxDirectoryFD(fd, identity); err != nil {
		t.Fatal(err)
	}
	// The launcher still needs this descriptor for the final namespace.
	// A second owning os.File would close it when collected.
	runtime.GC()
	runtime.GC()
	if actual, err := linuxFileIdentity(directory); err != nil || actual != identity {
		t.Fatalf("launcher descriptor lost after verification: %v", err)
	}
}
