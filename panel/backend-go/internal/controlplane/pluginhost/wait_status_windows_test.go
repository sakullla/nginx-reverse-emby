package pluginhost

import (
	"context"
	"errors"
	"os"
	"syscall"
	"testing"
	"time"
)

// Simulate a child exiting while Go still holds the handle and Wait has
// not yet reported the exit to the supervisor.
type exitingWindowsChild struct {
	exited           chan struct{}
	killErr, waitErr error
}

func (p *exitingWindowsChild) PID() int               { return 42 }
func (p *exitingWindowsChild) Signal(os.Signal) error { return nil }
func (p *exitingWindowsChild) Wait() error            { <-p.exited; return p.waitErr }
func (p *exitingWindowsChild) Kill() error            { close(p.exited); return p.killErr }

func TestWindowsStopWaitsForExitBeforeClassifyingKillError(t *testing.T) {
	denied := os.NewSyscallError("TerminateProcess", syscall.ERROR_ACCESS_DENIED)
	other := os.NewSyscallError("DuplicateHandle", syscall.ERROR_ACCESS_DENIED)
	waitErr := errors.New("failed to confirm process exit")
	cleanupErr := errors.New("private resources still in use")
	for _, tc := range []struct {
		name                      string
		kill, wait, cleanup, want error
	}{
		{"already exited", denied, nil, nil, nil},
		{"already joined", os.ErrProcessDone, nil, nil, nil},
		{"other syscall", other, nil, nil, other},
		{"wait failure", denied, waitErr, nil, waitErr},
		{"cleanup failure", denied, nil, cleanupErr, cleanupErr},
	} {
		t.Run(tc.name, func(t *testing.T) {
			child := &exitingWindowsChild{exited: make(chan struct{}), killErr: tc.kill, waitErr: tc.wait}
			instance := &Instance{process: child, PID: child.PID(), State: "healthy", grace: time.Second,
				done: make(chan struct{}), securityCleanup: func() error { return tc.cleanup }}
			go instance.monitor()
			// Skip the grace timer but still require the supervisor to join.
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			err := instance.Stop(ctx)
			if !errors.Is(err, tc.want) || (tc.wait != nil && !errors.Is(err, tc.kill)) {
				t.Fatalf("Stop returned %v, want %v", err, tc.want)
			}
			if instance.Terminated() != (tc.cleanup == nil) {
				t.Fatalf("wrong cleanup status after Stop: %v", err)
			}
		})
	}
}
