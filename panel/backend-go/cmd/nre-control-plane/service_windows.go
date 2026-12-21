//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"runtime"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"

	goagentembedded "github.com/sakullla/nginx-reverse-emby/go-agent/embedded"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
)

const (
	defaultWindowsServiceName = "nre-panel"
	windowsServiceStopTimeout = 25 * time.Second
	wsaEAcces                 = syscall.Errno(10013)
	wsaEAddrInUse             = syscall.Errno(10048)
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
	if s := strings.TrimSpace(explicit); s != "" {
		return s
	}
	if s := strings.TrimSpace(os.Getenv("NRE_WINDOWS_SERVICE_NAME")); s != "" {
		return s
	}
	return defaultWindowsServiceName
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

	configureRuntimeMemoryTuning()
	goagentembedded.InstallProcessLogCapture()

	logPath := defaultControlPlaneLogPath("")
	_, closeLog := attachRotatingLogOutput(logPath)
	defer closeLog()

	if envErr != nil {
		log.Printf("[control-plane] Windows Service %q failed to load env file: %v", h.serviceName, envErr)
		return false, 1
	}

	cfg, err := config.LoadFromEnv()
	if err != nil {
		log.Printf("[control-plane] Windows Service %q configuration error: %v", h.serviceName, err)
		return false, 1
	}
	cfg.AppVersion = appVersion
	cfg.BuildTime = buildTime
	cfg.GoVersion = runtime.Version()

	runCtx, cancel := context.WithCancel(context.Background())
	defer cancel()

	runDone := make(chan error, 1)
	go func() {
		runDone <- runControlPlaneWithContext(runCtx, cfg, log.Default())
	}()

	changes <- svc.Status{
		State:   svc.Running,
		Accepts: svc.AcceptStop | svc.AcceptShutdown,
	}
	log.Printf("[control-plane] Windows Service %q started (listen=%s data_dir=%s setup_mode=%v)", h.serviceName, cfg.ListenAddr, cfg.DataDir, cfg.SetupMode)

	for {
		select {
		case req := <-r:
			switch req.Cmd {
			case svc.Interrogate:
				changes <- req.CurrentStatus
			case svc.Stop, svc.Shutdown:
				log.Printf("[control-plane] Windows Service %q stopping", h.serviceName)
				changes <- svc.Status{
					State:    svc.StopPending,
					WaitHint: uint32(windowsServiceStopTimeout.Milliseconds()),
				}
				cancel()
				select {
				case runErr := <-runDone:
					if runErr != nil {
						log.Printf("[control-plane] Windows Service %q stopped with error: %v", h.serviceName, runErr)
					}
				case <-time.After(windowsServiceStopTimeout):
					log.Printf("[control-plane] Windows Service %q shutdown timed out after %s", h.serviceName, windowsServiceStopTimeout)
				}
				return false, 0
			}
		case runErr := <-runDone:
			changes <- svc.Status{State: svc.StopPending}
			if runErr != nil {
				log.Printf("[control-plane] Windows Service %q exited with error: %v", h.serviceName, runErr)
				return false, 1
			}
			return false, 0
		}
	}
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

func classifyListenError(addr string, err error) (code string, hint string) {
	if err == nil {
		return "", ""
	}
	var errno syscall.Errno
	if errors.As(err, &errno) {
		return classifyWindowsErrno(addr, errno)
	}
	return classifyListenErrorByMessage(addr, err.Error())
}

func classifyWindowsErrno(addr string, errno syscall.Errno) (string, string) {
	port := extractPortString(addr)
	switch errno {
	case wsaEAcces:
		if port == "80" || port == "443" {
			return "windows_port_access_denied", fmt.Sprintf(
				"Windows refused binding %s (WSAEACCES). Port %s may require Administrator privileges or fall in a Hyper-V/WinNAT excluded port range. Run as Administrator, choose another port via NRE_CONTROL_PLANE_ADDR (e.g. 0.0.0.0:8080), or inspect reserved ranges with: netsh interface ipv4 show excludedportrange protocol=tcp",
				addr, port,
			)
		}
		return "windows_port_excluded_or_denied", fmt.Sprintf(
			"Windows refused binding %s (WSAEACCES). The port is likely reserved by Hyper-V/WinNAT or blocked by permissions. Inspect reserved ranges with: netsh interface ipv4 show excludedportrange protocol=tcp — or switch NRE_CONTROL_PLANE_ADDR to another port.",
			addr,
		)
	case wsaEAddrInUse:
		if port == "80" || port == "443" {
			return "windows_http_sys_or_port_in_use", fmt.Sprintf(
				"Address %s is already in use (WSAEADDRINUSE). On Windows, ports 80/443 are often reserved by HTTP.sys (PID 4 / IIS / World Wide Web Publishing Service). Check with: netstat -ano | findstr :%s — or switch NRE_CONTROL_PLANE_ADDR to another port (e.g. 0.0.0.0:8080).",
				addr, port,
			)
		}
		return "windows_port_in_use", fmt.Sprintf(
			"Address %s is already in use (WSAEADDRINUSE). Find the process with: netstat -ano | findstr :%s — or change NRE_CONTROL_PLANE_ADDR.",
			addr, port,
		)
	default:
		return "", ""
	}
}
