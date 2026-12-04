//go:build !windows

package pkicrypto

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

func lockTransportFile(file *os.File) (func(), error) {
	fd := int(file.Fd())
	for {
		err := unix.Flock(fd, unix.LOCK_EX)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			return nil, err
		}
		return func() { _ = unix.Flock(fd, unix.LOCK_UN) }, nil
	}
}

func commitTransportFile(source, target string, replace bool) error {
	if replace {
		return os.Rename(source, target)
	}
	// A link publishes the synced file at a new name without replacing
	// policy another process has already published.
	return os.Link(source, target)
}

func syncTransportDirectory(path string) error {
	dir, err := os.Open(path)
	if err != nil {
		return err
	}
	return errors.Join(dir.Sync(), dir.Close())
}
