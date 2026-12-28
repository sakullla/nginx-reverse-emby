//go:build windows

package pluginhost

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

// Windows returns ERROR_ACCESS_DENIED when TerminateProcess is called
// on an open handle to a process that has already terminated.
func platformKillAfterExit(err error) bool {
	call, ok := err.(*os.SyscallError)
	return ok && call.Syscall == "TerminateProcess" && call.Err == syscall.ERROR_ACCESS_DENIED
}

func platformExpectedTerminationWaitError(err error, _ bool, killAccepted bool) bool {
	if !killAccepted {
		return false
	}
	var exitErr *exec.ExitError
	return errors.As(err, &exitErr) && exitErr.ProcessState != nil && exitErr.ProcessState.ExitCode() == 1
}
