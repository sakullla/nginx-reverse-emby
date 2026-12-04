//go:build !windows

package pkicrypto

import (
	"errors"
	"os"
)

func commitTransportFile(source, target string) error {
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
