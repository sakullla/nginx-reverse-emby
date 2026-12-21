//go:build !windows

package neterr

import (
	"errors"
	"fmt"
	"syscall"
)

func classifyPlatformListenError(network, address string, err error) *ListenError {
	port := extractPort(address)
	if port == 0 {
		port = extractPortFromMessage(err.Error())
	}
	switch {
	case errors.Is(err, syscall.EADDRINUSE):
		cmd := "ss -tulpn"
		if port > 0 {
			cmd = fmt.Sprintf("ss -tulpn | grep :%d", port)
		}
		hint := "The listen port is already in use by another process."
		if port > 0 {
			hint = fmt.Sprintf("Port %d is already in use by another process.", port)
		}
		return &ListenError{
			Code:    CodePortInUse,
			Network: network,
			Address: address,
			Port:    port,
			Hint:    hint,
			Command: cmd,
			Err:     err,
		}
	case errors.Is(err, syscall.EACCES):
		hint := "Permission denied while binding the listen port."
		if port > 0 && port < 1024 {
			hint = fmt.Sprintf("Permission denied binding privileged port %d (requires root or CAP_NET_BIND_SERVICE).", port)
		}
		return &ListenError{
			Code:    CodePermissionDenied,
			Network: network,
			Address: address,
			Port:    port,
			Hint:    hint,
			Err:     err,
		}
	default:
		return nil
	}
}
