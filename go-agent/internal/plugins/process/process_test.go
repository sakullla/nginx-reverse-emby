//go:build integration

package process

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

type fakeSandbox struct {
	available   bool
	validateErr error
}

func (s fakeSandbox) Available() bool { return s.available }

func (fakeSandbox) Provider() string { return "fake" }

func (s fakeSandbox) Validate(Security) error { return s.validateErr }

func (fakeSandbox) Configure(*exec.Cmd, Security) (func() error, func() error, func(int) error, error) {
	return func() error { return nil }, func() error { return nil }, func(int) error { return nil }, nil
}

func (fakeSandbox) Attach(int, Security) (func() error, error) {
	return func() error { return nil }, nil
}

func TestIntegrationProcessLogsRedactAcrossWriteBoundariesAndDropOversizedLines(t *testing.T) {
	var output bytes.Buffer
	w := newRedactingWriter(&output, []string{"split-secret"})
	for _, chunk := range []string{"value=split-", "secret\nauthor", "ization: bearer nope\n", strings.Repeat("x", maxPluginLogLine+1), "\npartial token=bad"} {
		if _, err := io.WriteString(w, chunk); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	got := output.String()
	for _, leaked := range []string{"split-secret", "bearer nope", "token=bad", strings.Repeat("x", 128)} {
		if strings.Contains(got, leaked) {
			t.Fatalf("sensitive or oversized log leaked: %q", leaked)
		}
	}
	if !strings.Contains(got, "oversized") {
		t.Fatalf("oversized line was not fail-closed: %q", got)
	}
}

func TestIntegrationProcessEnvironmentDoesNotInheritHostSecrets(t *testing.T) {
	t.Setenv("NRE_PARENT_SECRET", "must-not-leak")
	environment, err := buildProcessEnvironment([]string{"PLUGIN_MODE=test"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(environment, "\n")
	if strings.Contains(joined, "NRE_PARENT_SECRET") || strings.Contains(joined, "must-not-leak") {
		t.Fatalf("host secret inherited by plugin process: %q", joined)
	}
	if !strings.Contains(joined, "PLUGIN_MODE=test") {
		t.Fatalf("explicit non-sensitive environment missing: %q", joined)
	}
}

type immediateProcess struct{ done chan error }

func (p *immediateProcess) PID() int { return 42 }

func (p *immediateProcess) Wait() error { return <-p.done }

func (p *immediateProcess) Signal(os.Signal) error { return nil }

func (p *immediateProcess) Kill() error { return nil }

type crashRunner struct{}

func (crashRunner) Start(context.Context, InstanceSpec, Sandbox, io.Writer) (ManagedProcess, func() error, error) {
	p := &immediateProcess{done: make(chan error, 1)}
	p.done <- io.EOF
	return p, func() error { return nil }, nil
}

func TestIntegrationProcessCrashLoopOpensCircuit(t *testing.T) {
	s := NewSupervisor(crashRunner{}, fakeSandbox{available: true}, io.Discard)
	h, err := s.Start(t.Context(), InstanceSpec{ID: "crash", Executable: "unused", RestartLimit: 1, RestartWindow: time.Second, InitialBackoff: time.Millisecond, MaximumBackoff: time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if h.Status().CircuitOpen {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("circuit did not open: %+v", h.Status())
}
