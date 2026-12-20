//go:build windows

package app

import (
	"fmt"
	"log"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
)

func execColdReplacement(binary string, argv, env []string) error {
	if isSvc, err := svc.IsWindowsService(); err == nil && isSvc {
		log.Printf("[agent] update promoted under Windows Service; exiting for SCM recovery restart")
		return nil
	}

	launchBinary := resolveWindowsRestartBinary(binary, env)
	var childArgs []string
	if len(argv) > 1 {
		childArgs = append([]string(nil), argv[1:]...)
	}

	startDetached := func(flags uint32) error {
		cmd := exec.Command(launchBinary, childArgs...)
		cmd.Env = append([]string(nil), env...)
		cmd.SysProcAttr = &syscall.SysProcAttr{
			CreationFlags: flags,
		}
		if err := cmd.Start(); err != nil {
			return err
		}
		if cmd.Process != nil {
			_ = cmd.Process.Release()
		}
		return nil
	}

	baseFlags := uint32(windows.CREATE_NEW_PROCESS_GROUP | windows.DETACHED_PROCESS)
	if err := startDetached(baseFlags | windows.CREATE_BREAKAWAY_FROM_JOB); err != nil {
		if retryErr := startDetached(baseFlags); retryErr != nil {
			return fmt.Errorf("launch detached replacement %q: %w", launchBinary, retryErr)
		}
	}
	return nil
}
