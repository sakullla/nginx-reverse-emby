//go:build windows

package neterr

import (
	"errors"
	"syscall"
)

func classifyPlatformListenError(network, address string, err error) *ListenError {
	var errno syscall.Errno
	if errors.As(err, &errno) {
		if classified := ClassifyWindowsErrno(network, address, uint32(errno), err); classified != nil {
			return classified
		}
	}
	return ClassifyWindowsMessage(network, address, err)
}
