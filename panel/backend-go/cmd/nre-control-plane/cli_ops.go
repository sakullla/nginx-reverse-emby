package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/embeddedassets"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/marketplace"
)

type healthProbeResult struct {
	URL        string `json:"url"`
	Reachable  bool   `json:"reachable"`
	StatusCode int    `json:"status_code,omitempty"`
	Error      string `json:"error,omitempty"`
}

type statusReport struct {
	Platform      string             `json:"platform"`
	Version       string             `json:"version"`
	BuildTime     string             `json:"build_time"`
	ListenAddr    string             `json:"listen_addr"`
	LocalURL      string             `json:"local_url"`
	DataDir       string             `json:"data_dir"`
	LogPath       string             `json:"log_path"`
	EnvFile       string             `json:"env_file,omitempty"`
	SetupMode     bool               `json:"setup_mode"`
	BootstrapFile bool               `json:"bootstrap_file_present"`
	Database      string             `json:"database_driver"`
	ConfigError   string             `json:"config_error,omitempty"`
	Service       localServiceStatus `json:"service"`
	Health        healthProbeResult  `json:"health"`
}

type diagnoseCheck struct {
	Name   string `json:"name"`
	Status string `json:"status"` // pass | warn | fail
	Detail string `json:"detail"`
	Hint   string `json:"hint,omitempty"`
}

type diagnoseReport struct {
	Platform string          `json:"platform"`
	Version  string          `json:"version"`
	Passed   bool            `json:"passed"`
	Checks   []diagnoseCheck `json:"checks"`
}

func runStatusCommand(out io.Writer, opts cliOptions, args []string) error {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var dataDirOverride string
	var asJSON bool
	fs.StringVar(&dataDirOverride, "data-dir", "", "override control plane data directory")
	fs.BoolVar(&asJSON, "json", false, "output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}

	cfg, cfgErr := loadEffectiveConfig(dataDirOverride)
	logPath := defaultControlPlaneLogPath(cfg.DataDir)
	bootstrapExists := false
	if bp := config.BootstrapFilePath(cfg.DataDir); bp != "" {
		if _, err := os.Stat(bp); err == nil {
			bootstrapExists = true
		}
	}

	health := probeLocalHealth(cfg.ListenAddr, 2*time.Second)
	report := statusReport{
		Platform:      runtime.GOOS + "-" + runtime.GOARCH,
		Version:       appVersion,
		BuildTime:     buildTime,
		ListenAddr:    cfg.ListenAddr,
		LocalURL:      localWebURL(cfg.ListenAddr),
		DataDir:       cfg.DataDir,
		LogPath:       logPath,
		EnvFile:       opts.envFile,
		SetupMode:     cfg.SetupMode,
		BootstrapFile: bootstrapExists,
		Database:      cfg.DatabaseDriver,
		Service:       queryLocalServiceStatus(opts.serviceName),
		Health:        health,
	}
	if cfgErr != nil {
		report.ConfigError = cfgErr.Error()
	}

	if asJSON {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		return enc.Encode(report)
	}

	fmt.Fprintf(out, "NRE Control Plane Status (%s)\n", report.Platform)
	fmt.Fprintf(out, "  Version:       %s (%s)\n", report.Version, report.BuildTime)
	fmt.Fprintf(out, "  Listen Addr:   %s\n", report.ListenAddr)
	fmt.Fprintf(out, "  Local Web UI:  %s\n", report.LocalURL)
	fmt.Fprintf(out, "  Data Dir:      %s\n", report.DataDir)
	fmt.Fprintf(out, "  Log File:      %s\n", report.LogPath)
	if report.EnvFile != "" {
		fmt.Fprintf(out, "  Env File:      %s\n", report.EnvFile)
	}
	if report.ConfigError != "" {
		fmt.Fprintf(out, "  Config:        ERROR (%s)\n", report.ConfigError)
	} else if report.SetupMode {
		fmt.Fprintf(out, "  Auth Mode:     Setup Mode (first-run initialization pending)\n")
	} else if report.BootstrapFile {
		fmt.Fprintf(out, "  Auth Mode:     Initialized (bootstrap.json)\n")
	} else {
		fmt.Fprintf(out, "  Auth Mode:     Configured via environment tokens\n")
	}
	if report.Service.Supported {
		fmt.Fprintf(out, "  Windows Svc:   %s (%s)\n", report.Service.Name, report.Service.State)
		if report.Service.Note != "" {
			fmt.Fprintf(out, "  Service Note:  %s\n", report.Service.Note)
		}
	}
	if report.Health.Reachable {
		fmt.Fprintf(out, "  Health Check:  OK (%s -> HTTP %d)\n", report.Health.URL, report.Health.StatusCode)
	} else {
		fmt.Fprintf(out, "  Health Check:  UNREACHABLE (%s: %s)\n", report.Health.URL, report.Health.Error)
	}
	return nil
}

func runLogsCommand(out io.Writer, _ cliOptions, args []string) error {
	fs := flag.NewFlagSet("logs", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var dataDirOverride string
	var fileOverride string
	var lines int
	fs.StringVar(&dataDirOverride, "data-dir", "", "override control plane data directory")
	fs.StringVar(&fileOverride, "file", "", "override log file path")
	fs.IntVar(&lines, "lines", 100, "number of trailing lines to show")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if lines <= 0 {
		lines = 100
	}

	logPath := strings.TrimSpace(fileOverride)
	if logPath == "" {
		cfg, _ := loadEffectiveConfig(dataDirOverride)
		logPath = defaultControlPlaneLogPath(cfg.DataDir)
	}

	tailed, err := tailFileLines(logPath, lines)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			fmt.Fprintf(out, "Log file not found at %s\n", logPath)
			fmt.Fprintln(out, "Hint: Foreground runs log to stderr unless NRE_LOG_FILE is set; Windows Service runs log to logs\\control-plane.log.")
			return nil
		}
		return fmt.Errorf("read log file %s: %w", logPath, err)
	}

	fmt.Fprintf(out, "==> %s (last %d lines) <==\n", logPath, len(tailed))
	for _, line := range tailed {
		fmt.Fprintln(out, line)
	}
	return nil
}

func runDiagnoseCommand(out io.Writer, opts cliOptions, args []string) error {
	fs := flag.NewFlagSet("diagnose", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var dataDirOverride string
	var asJSON bool
	fs.StringVar(&dataDirOverride, "data-dir", "", "override control plane data directory")
	fs.BoolVar(&asJSON, "json", false, "output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}

	checks := make([]diagnoseCheck, 0, 8)
	failed := false
	addCheck := func(name, status, detail, hint string) {
		if status == "fail" {
			failed = true
		}
		checks = append(checks, diagnoseCheck{Name: name, Status: status, Detail: detail, Hint: hint})
	}

	// 1. Config check
	cfg, cfgErr := loadEffectiveConfig(dataDirOverride)
	if cfgErr != nil {
		addCheck("config", "fail", cfgErr.Error(), "Check environment variables or --env-file syntax.")
	} else {
		mode := "configured"
		if cfg.SetupMode {
			mode = "setup_mode"
		}
		addCheck("config", "pass", fmt.Sprintf("listen=%s driver=%s mode=%s data_dir=%s", cfg.ListenAddr, cfg.DatabaseDriver, mode, cfg.DataDir), "")
	}

	// 2. Data directory & ACL check
	if cfg.DataDir == "" {
		addCheck("data_dir", "fail", "data directory is empty", "Set NRE_CONTROL_PLANE_DATA_DIR.")
	} else if info, err := os.Stat(cfg.DataDir); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			addCheck("data_dir", "warn", fmt.Sprintf("directory does not exist yet: %s", cfg.DataDir), "It will be created with restricted permissions on first start.")
		} else {
			addCheck("data_dir", "fail", err.Error(), "")
		}
	} else if !info.IsDir() {
		addCheck("data_dir", "fail", fmt.Sprintf("not a directory: %s", cfg.DataDir), "")
	} else if aclErr := config.VerifyPrivatePath(cfg.DataDir, true); aclErr != nil {
		addCheck("data_dir_acl", "warn", aclErr.Error(), "Re-run deploy-panel.ps1 -Repair or let the control plane re-apply protected ACLs.")
	} else {
		addCheck("data_dir_acl", "pass", fmt.Sprintf("directory present with protected permissions: %s", cfg.DataDir), "")
	}

	// 3. Bootstrap file ACL check if present
	if bp := config.BootstrapFilePath(cfg.DataDir); bp != "" {
		if _, err := os.Stat(bp); err == nil {
			if aclErr := config.VerifyPrivatePath(bp, false); aclErr != nil {
				addCheck("bootstrap_acl", "warn", aclErr.Error(), "Restrict NTFS/POSIX permissions on bootstrap.json.")
			} else {
				addCheck("bootstrap_acl", "pass", fmt.Sprintf("bootstrap.json protected: %s", bp), "")
			}
		}
	}

	// 4. Frontend asset resolution check
	frontendSource := resolveDiagnoseFrontendSource(cfg.FrontendDistDir)
	if frontendSource == "" {
		addCheck("frontend_assets", "warn", "no frontend dist directory or embedded frontend bundle detected", "Build frontend assets or run a standalone release binary with embedded assets.")
	} else {
		addCheck("frontend_assets", "pass", frontendSource, "")
	}

	// 5. Official marketplace lock check
	if lockPath, err := marketplace.ResolveOfficialMarketLockPath(os.Getenv(marketplace.OfficialMarketLockPathEnv)); err != nil {
		addCheck("official_market_lock", "fail", err.Error(), "Ensure official-market.lock is embedded or configured via PANEL_OFFICIAL_MARKET_LOCK_FILE.")
	} else if _, err := marketplace.ReadOfficialMarketLock(lockPath); err != nil {
		addCheck("official_market_lock", "fail", fmt.Sprintf("%s: %v", lockPath, err), "")
	} else {
		addCheck("official_market_lock", "pass", fmt.Sprintf("verified (%s)", lockPath), "")
	}

	// 6. Listen port / running health check
	health := probeLocalHealth(cfg.ListenAddr, 1500*time.Millisecond)
	if health.Reachable {
		addCheck("listen_endpoint", "pass", fmt.Sprintf("control plane is already running and healthy at %s (HTTP %d)", health.URL, health.StatusCode), "")
	} else {
		ln, listenErr := net.Listen("tcp", cfg.ListenAddr)
		if listenErr == nil {
			_ = ln.Close()
			addCheck("listen_endpoint", "pass", fmt.Sprintf("port %s is available for binding", cfg.ListenAddr), "")
		} else {
			_, hint := classifyListenError(cfg.ListenAddr, listenErr)
			addCheck("listen_endpoint", "fail", fmt.Sprintf("cannot bind %s: %v", cfg.ListenAddr, listenErr), hint)
		}
	}

	// 7. Windows Service check (on Windows)
	svcStatus := queryLocalServiceStatus(opts.serviceName)
	if svcStatus.Supported {
		switch svcStatus.State {
		case "running":
			addCheck("windows_service", "pass", fmt.Sprintf("service %q is running", svcStatus.Name), "")
		case "not_installed":
			addCheck("windows_service", "warn", fmt.Sprintf("service %q is not installed (foreground or scheduled-task mode)", svcStatus.Name), "Run deploy-panel.ps1 -InstallService as Administrator to register a native Windows Service.")
		case "unavailable":
			addCheck("windows_service", "warn", svcStatus.Note, "")
		default:
			addCheck("windows_service", "warn", fmt.Sprintf("service %q state=%s", svcStatus.Name, svcStatus.State), "")
		}
	}

	report := diagnoseReport{
		Platform: runtime.GOOS + "-" + runtime.GOARCH,
		Version:  appVersion,
		Passed:   !failed,
		Checks:   checks,
	}

	if asJSON {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		_ = enc.Encode(report)
	} else {
		fmt.Fprintf(out, "NRE Control Plane Diagnostics (%s, version %s)\n", report.Platform, report.Version)
		for _, c := range report.Checks {
			fmt.Fprintf(out, "  [%s] %-22s %s\n", strings.ToUpper(c.Status), c.Name, c.Detail)
			if c.Hint != "" {
				fmt.Fprintf(out, "         Hint: %s\n", c.Hint)
			}
		}
	}

	if failed {
		return errors.New("one or more diagnostic checks failed")
	}
	return nil
}

func loadEffectiveConfig(dataDirOverride string) (config.Config, error) {
	if strings.TrimSpace(dataDirOverride) != "" {
		prev, had := os.LookupEnv("NRE_CONTROL_PLANE_DATA_DIR")
		_ = os.Setenv("NRE_CONTROL_PLANE_DATA_DIR", strings.TrimSpace(dataDirOverride))
		defer func() {
			if had {
				_ = os.Setenv("NRE_CONTROL_PLANE_DATA_DIR", prev)
			} else {
				_ = os.Unsetenv("NRE_CONTROL_PLANE_DATA_DIR")
			}
		}()
	}
	cfg, err := config.LoadFromEnv()
	if err != nil {
		fallback := config.Default()
		if strings.TrimSpace(dataDirOverride) != "" {
			fallback.DataDir = strings.TrimSpace(dataDirOverride)
		} else if envDir := strings.TrimSpace(os.Getenv("NRE_CONTROL_PLANE_DATA_DIR")); envDir != "" {
			fallback.DataDir = envDir
		}
		if addr := strings.TrimSpace(os.Getenv("NRE_CONTROL_PLANE_ADDR")); addr != "" {
			fallback.ListenAddr = addr
		}
		return fallback, err
	}
	return cfg, nil
}

func resolveDiagnoseFrontendSource(configured string) string {
	if raw := strings.TrimSpace(configured); raw != "" {
		cleaned := filepath.Clean(raw)
		if info, err := os.Stat(filepath.Join(cleaned, "index.html")); err == nil && !info.IsDir() {
			return "disk:" + cleaned
		}
	}
	if exeDir := strings.TrimSpace(embeddedassets.ExecutableDir()); exeDir != "" {
		for _, rel := range []string{filepath.Join("frontend", "dist"), "dist"} {
			candidate := filepath.Clean(filepath.Join(exeDir, rel))
			if info, err := os.Stat(filepath.Join(candidate, "index.html")); err == nil && !info.IsDir() {
				return "sibling:" + candidate
			}
		}
	}
	if _, ok := embeddedassets.FrontendFS(); ok {
		return "embedded:frontend"
	}
	return ""
}

func localWebURL(listenAddr string) string {
	host, port, err := net.SplitHostPort(strings.TrimSpace(listenAddr))
	if err != nil {
		return "http://127.0.0.1:8080"
	}
	switch strings.TrimSpace(host) {
	case "", "0.0.0.0", "::", "[::]":
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port)
}

func probeLocalHealth(listenAddr string, timeout time.Duration) healthProbeResult {
	url := localWebURL(listenAddr) + "/healthz"
	client := &http.Client{Timeout: timeout}
	resp, err := client.Get(url)
	if err != nil {
		return healthProbeResult{URL: url, Reachable: false, Error: err.Error()}
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode != http.StatusOK {
		return healthProbeResult{
			URL:        url,
			Reachable:  false,
			StatusCode: resp.StatusCode,
			Error:      fmt.Sprintf("HTTP %d from %s (not a healthy NRE Control Plane)", resp.StatusCode, url),
		}
	}
	var payload struct {
		OK   bool   `json:"ok"`
		Role string `json:"role"`
	}
	if err := json.Unmarshal(body, &payload); err != nil || !payload.OK || !strings.EqualFold(strings.TrimSpace(payload.Role), "master") {
		return healthProbeResult{
			URL:        url,
			Reachable:  false,
			StatusCode: resp.StatusCode,
			Error:      fmt.Sprintf("HTTP 200 from %s did not return valid NRE master health payload", url),
		}
	}
	return healthProbeResult{
		URL:        url,
		Reachable:  true,
		StatusCode: resp.StatusCode,
	}
}

func tailFileLines(path string, maxLines int) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	ring := make([]string, 0, maxLines)
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		if len(ring) < maxLines {
			ring = append(ring, scanner.Text())
		} else {
			copy(ring, ring[1:])
			ring[maxLines-1] = scanner.Text()
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return ring, nil
}

func extractPortString(addr string) string {
	_, port, err := net.SplitHostPort(strings.TrimSpace(addr))
	if err != nil {
		return ""
	}
	if _, err := strconv.Atoi(port); err != nil {
		return ""
	}
	return port
}

func classifyListenErrorByMessage(addr, msg string) (string, string) {
	lower := strings.ToLower(msg)
	port := extractPortString(addr)
	switch {
	case strings.Contains(lower, "access permissions") || strings.Contains(lower, "permission denied"):
		if port == "80" || port == "443" {
			return "port_permission_denied", fmt.Sprintf(
				"Permission denied binding %s. Run with elevated privileges, check excluded port ranges (netsh interface ipv4 show excludedportrange protocol=tcp on Windows), or set NRE_CONTROL_PLANE_ADDR to an unprivileged port such as 0.0.0.0:8080.",
				addr,
			)
		}
		return "port_access_denied", fmt.Sprintf(
			"Access denied binding %s. On Windows this may indicate a Hyper-V/WinNAT excluded port range (check: netsh interface ipv4 show excludedportrange protocol=tcp) or insufficient privileges.",
			addr,
		)
	case strings.Contains(lower, "only one usage of each socket address") || strings.Contains(lower, "address already in use"):
		if port == "80" || port == "443" {
			return "port_in_use_privileged", fmt.Sprintf(
				"Port %s (%s) is already in use. On Windows, check HTTP.sys / IIS / PID 4 with: netstat -ano | findstr :%s — or switch NRE_CONTROL_PLANE_ADDR to another port.",
				port, addr, port,
			)
		}
		return "port_in_use", fmt.Sprintf("Address %s is already in use by another process. Stop the conflicting process or change NRE_CONTROL_PLANE_ADDR.", addr)
	default:
		return "", ""
	}
}

func formatListenErrorHint(addr string, err error) error {
	if err == nil {
		return nil
	}
	code, hint := classifyListenError(addr, err)
	if hint == "" {
		return err
	}
	return fmt.Errorf("%w [%s: %s]", err, code, hint)
}
