//go:build windows

package main

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows/svc"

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

func runWindowsService(opts cliOptions) error {
	serviceName := strings.TrimSpace(opts.serviceName)
	if serviceName == "" {
		serviceName = strings.TrimSpace(os.Getenv("NRE_WINDOWS_SERVICE_NAME"))
	}
	if serviceName == "" {
		serviceName = defaultWindowsServiceName
	}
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

	cfg, err := model.LoadFromEnv()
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
	logPath := filepath.Join(dataDir, "logs", "agent.log")
	writer, err := openRotatingLogWriter(logPath, defaultServiceLogMaxBytes)
	if err != nil {
		return nil
	}
	return writer
}
