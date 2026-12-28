//go:build windows

package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/app"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/observability"
)

const (
	defaultWindowsServiceName            = "nre-agent"
	windowsServiceRestartExitCode uint32 = 100
	windowsServiceStopTimeout            = 25 * time.Second
)

func isWindowsService() bool {
	ok, err := svc.IsWindowsService()
	return err == nil && ok
}

func cleanupStaleOldBinary() {
	exePath, err := os.Executable()
	if err != nil {
		return
	}
	cleanupStaleOldFilesForExecutable(exePath)
}

func resolveServiceName(explicit string) string {
	serviceName := strings.TrimSpace(explicit)
	if serviceName == "" {
		serviceName = strings.TrimSpace(os.Getenv("NRE_WINDOWS_SERVICE_NAME"))
	}
	if serviceName == "" {
		serviceName = defaultWindowsServiceName
	}
	return serviceName
}

func runWindowsService(opts cliOptions) error {
	serviceName := resolveServiceName(opts.serviceName)
	return svc.Run(serviceName, &windowsServiceHandler{
		serviceName: serviceName,
		opts:        opts,
	})
}

type windowsServiceHandler struct {
	serviceName string
	opts        cliOptions
}

func (h *windowsServiceHandler) Execute(_ []string, r <-chan svc.ChangeRequest, changes chan<- svc.Status) (bool, uint32) {
	changes <- svc.Status{State: svc.StartPending}

	var envErr error
	if h.opts.envFile != "" {
		envErr = loadEnvFile(h.opts.envFile)
	}

	logWriter := openWindowsServiceLog()
	if logWriter != nil {
		defer logWriter.Close()
		observability.InstallProcessLogCaptureTo(observability.DefaultProcessLogBuffer(), logWriter)
	} else {
		observability.InstallProcessLogCapture(observability.DefaultProcessLogBuffer())
	}

	if envErr != nil {
		log.Printf("[agent] Windows Service %q failed to load env file: %v", h.serviceName, envErr)
		return false, 1
	}

	cfg, err := loadAgentRuntimeConfig()
	if err != nil {
		log.Printf("[agent] Windows Service %q configuration error: %v", h.serviceName, err)
		return false, 1
	}

	startPprofServer()

	runtimeApp, err := app.New(cfg)
	if err != nil {
		log.Printf("[agent] Windows Service %q initialization error: %v", h.serviceName, err)
		return false, 1
	}

	runCtx, cancel := context.WithCancel(context.Background())
	defer cancel()

	runDone := make(chan error, 1)
	go func() {
		runDone <- runtimeApp.Run(runCtx)
	}()

	changes <- svc.Status{
		State:   svc.Running,
		Accepts: svc.AcceptStop | svc.AcceptShutdown,
	}
	log.Printf("[agent] Windows Service %q started (data_dir=%s)", h.serviceName, cfg.DataDir)

	for {
		select {
		case req := <-r:
			switch req.Cmd {
			case svc.Interrogate:
				changes <- req.CurrentStatus
			case svc.Stop, svc.Shutdown:
				log.Printf("[agent] Windows Service %q stopping", h.serviceName)
				changes <- svc.Status{
					State:    svc.StopPending,
					WaitHint: uint32(windowsServiceStopTimeout.Milliseconds()),
				}
				cancel()
				select {
				case runErr := <-runDone:
					if runErr != nil {
						log.Printf("[agent] Windows Service %q stopped with error: %v", h.serviceName, runErr)
					}
				case <-time.After(windowsServiceStopTimeout):
					log.Printf("[agent] Windows Service %q shutdown timed out after %s", h.serviceName, windowsServiceStopTimeout)
				}
				return false, 0
			}
		case runErr := <-runDone:
			changes <- svc.Status{State: svc.StopPending}
			if runErr != nil {
				log.Printf("[agent] Windows Service %q exited with error: %v", h.serviceName, runErr)
				return false, 1
			}
			if runtimeApp.RestartRequested() {
				// Return a non-zero service-specific exit code so SCM with
				// `sc.exe failureflag <svc> 1` immediately executes the
				// configured recovery restart into the promoted binary.
				log.Printf("[agent] Windows Service %q exiting for planned self-update restart (code=%d)", h.serviceName, windowsServiceRestartExitCode)
				return true, windowsServiceRestartExitCode
			}
			return false, 0
		}
	}
}

func openWindowsServiceLog() *rotatingLogWriter {
	dataDir := strings.TrimSpace(os.Getenv("NRE_DATA_DIR"))
	if dataDir == "" {
		dataDir = model.Default().DataDir
	}
	logPath := defaultAgentLogPath(dataDir)
	writer, err := openRotatingLogWriter(logPath, defaultServiceLogMaxBytes)
	if err != nil {
		return nil
	}
	return writer
}

type localServiceStatus struct {
	Supported  bool   `json:"supported"`
	Name       string `json:"name"`
	Installed  bool   `json:"installed"`
	State      string `json:"state"`
	StartType  string `json:"start_type,omitempty"`
	BinaryPath string `json:"binary_path,omitempty"`
	Note       string `json:"note,omitempty"`
}

func queryLocalServiceStatus(serviceName string) localServiceStatus {
	name := resolveServiceName(serviceName)
	status := localServiceStatus{
		Supported: true,
		Name:      name,
		State:     "unknown",
	}
	m, err := mgr.Connect()
	if err != nil {
		status.State = "unavailable"
		status.Note = fmt.Sprintf("unable to query Windows Service Control Manager (run as Administrator for full service status): %v", err)
		return status
	}
	defer m.Disconnect()

	s, err := m.OpenService(name)
	if err != nil {
		status.Installed = false
		status.State = "not_installed"
		return status
	}
	defer s.Close()

	status.Installed = true
	if st, err := s.Query(); err == nil {
		status.State = windowsServiceStateName(st.State)
	}
	if cfg, err := s.Config(); err == nil {
		status.BinaryPath = cfg.BinaryPathName
		switch cfg.StartType {
		case mgr.StartAutomatic:
			status.StartType = "automatic"
		case mgr.StartManual:
			status.StartType = "manual"
		case mgr.StartDisabled:
			status.StartType = "disabled"
		}
	}
	return status
}

func windowsServiceStateName(state svc.State) string {
	switch state {
	case svc.Stopped:
		return "stopped"
	case svc.StartPending:
		return "start_pending"
	case svc.StopPending:
		return "stop_pending"
	case svc.Running:
		return "running"
	case svc.ContinuePending:
		return "continue_pending"
	case svc.PausePending:
		return "pause_pending"
	case svc.Paused:
		return "paused"
	default:
		return fmt.Sprintf("state(%d)", state)
	}
}
