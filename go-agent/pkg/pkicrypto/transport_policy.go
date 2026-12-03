package pkicrypto

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
)

// EnforceTransportFloor records the first strict startup in the local data
// root. A subsequent startup with a missing or weaker setting fails closed.
func EnforceTransportFloor(dataRoot string, mode TransportMode) error {
	path := filepath.Join(dataRoot, ".strict-control-transport")
	info, err := os.Lstat(path)
	if err == nil {
		if !info.Mode().IsRegular() || mode != TransportStrict {
			return errors.New("persisted control transport policy requires strict mode")
		}
		return nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("read control transport policy: %w", err)
	}
	if mode != TransportStrict {
		return nil
	}
	if err := os.MkdirAll(dataRoot, 0700); err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(err, fs.ErrExist) {
		return EnforceTransportFloor(dataRoot, mode)
	}
	if err != nil {
		return fmt.Errorf("persist control transport policy: %w", err)
	}
	if err := errors.Join(file.Sync(), file.Close()); err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		return nil
	}
	directory, err := os.Open(dataRoot)
	if err != nil {
		return err
	}
	return errors.Join(directory.Sync(), directory.Close())
}
