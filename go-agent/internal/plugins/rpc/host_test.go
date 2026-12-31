//go:build !integration

package rpc

import (
	"context"
	"io"
	"os"
	"os/exec"
	"sync"

	pluginprocess "github.com/sakullla/nginx-reverse-emby/go-agent/internal/plugins/process"
)

type hostProcess struct {
	done    chan error
	once    sync.Once
	pid     int
	stopped chan struct{}
}

type hostTestSandbox struct{}

func (hostTestSandbox) Available() bool { return true }

func (hostTestSandbox) Provider() string { return "test-kernel-boundary" }

func (hostTestSandbox) Validate(pluginprocess.Security) error { return nil }

func (hostTestSandbox) Configure(*exec.Cmd, pluginprocess.Security) (func() error, func() error, func(int) error, error) {
	return func() error { return nil }, func() error { return nil }, func(int) error { return nil }, nil
}

func (p *hostProcess) PID() int {
	if p.pid == 0 {
		return 9
	}
	return p.pid
}

func (p *hostProcess) Wait() error { return <-p.done }

func (p *hostProcess) Signal(os.Signal) error {
	p.once.Do(func() {
		if p.stopped != nil {
			close(p.stopped)
		}
		p.done <- nil
	})
	return nil
}

func (p *hostProcess) Kill() error {
	p.once.Do(func() {
		if p.stopped != nil {
			close(p.stopped)
		}
		p.done <- nil
	})
	return nil
}

type hostRunner struct{}

func (hostRunner) Start(context.Context, pluginprocess.InstanceSpec, pluginprocess.Sandbox, io.Writer) (pluginprocess.ManagedProcess, func() error, error) {
	return &hostProcess{done: make(chan error, 1)}, func() error { return nil }, nil
}

type hostCloser struct{}

func (hostCloser) Close() error { return nil }
