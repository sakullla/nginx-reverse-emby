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
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/core"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
)

type controlProbeResult struct {
	Target     string `json:"target,omitempty"`
	Checked    bool   `json:"checked"`
	Reachable  bool   `json:"reachable"`
	StatusCode int    `json:"status_code,omitempty"`
	Error      string `json:"error,omitempty"`
}

type snapshotSummary struct {
	Present         bool  `json:"present"`
	AppliedRevision int64 `json:"applied_revision,omitempty"`
	DesiredRevision int64 `json:"desired_revision,omitempty"`
	HTTPRules       int   `json:"http_rules,omitempty"`
	L4Rules         int   `json:"l4_rules,omitempty"`
	RelayListeners  int   `json:"relay_listeners,omitempty"`
}

type agentStatusReport struct {
	Platform                      string             `json:"platform"`
	AgentID                       string             `json:"agent_id"`
	AgentName                     string             `json:"agent_name"`
	Version                       string             `json:"version"`
	MasterURL                     string             `json:"master_url,omitempty"`
	AgentControlURL               string             `json:"agent_control_url,omitempty"`
	DataDir                       string             `json:"data_dir"`
	LogPath                       string             `json:"log_path"`
	EnvFile                       string             `json:"env_file,omitempty"`
	ConfigError                   string             `json:"config_error,omitempty"`
	ProcessPluginSandboxAvailable bool               `json:"process_plugin_sandbox_available"`
	Service                       localServiceStatus `json:"service"`
	Snapshot                      snapshotSummary    `json:"snapshot"`
	Control                       controlProbeResult `json:"control"`
}

type diagnoseCheck struct {
	Name   string `json:"name"`
	Status string `json:"status"` // pass | warn | fail
	Detail string `json:"detail"`
	Hint   string `json:"hint,omitempty"`
}

type agentDiagnoseReport struct {
	Platform string          `json:"platform"`
	AgentID  string          `json:"agent_id,omitempty"`
	Version  string          `json:"version"`
	Passed   bool            `json:"passed"`
	Checks   []diagnoseCheck `json:"checks"`
}

func defaultAgentLogPath(dataDir string) string {
	if explicit := strings.TrimSpace(os.Getenv("NRE_LOG_FILE")); explicit != "" {
		return explicit
	}
	if strings.TrimSpace(dataDir) == "" {
		dataDir = model.Default().DataDir
	}
	return filepath.Join(dataDir, "logs", "agent.log")
}

func runStatusCommand(out io.Writer, opts cliOptions, args []string) error {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var dataDirOverride string
	var asJSON bool
	var skipNetwork bool
	fs.StringVar(&dataDirOverride, "data-dir", "", "override agent data directory")
	fs.BoolVar(&asJSON, "json", false, "output JSON")
	fs.BoolVar(&skipNetwork, "skip-network", false, "skip control plane network reachability probe")
	if err := fs.Parse(args); err != nil {
		return err
	}

	cfg, envFileUsed, logPath, cfgErr := loadEffectiveAgentConfig(opts, dataDirOverride)
	snap := readSnapshotSummary(cfg.DataDir)

	var controlProbe controlProbeResult
	target := effectiveControlTarget(cfg)
	if !skipNetwork && target != "" {
		controlProbe = probeControlEndpoint(target, 2*time.Second)
	} else if target != "" {
		controlProbe = controlProbeResult{Target: target, Checked: false}
	}

	report := agentStatusReport{
		Platform:                      runtime.GOOS + "-" + runtime.GOARCH,
		AgentID:                       cfg.AgentID,
		AgentName:                     cfg.AgentName,
		Version:                       cfg.CurrentVersion,
		MasterURL:                     cfg.MasterURL,
		AgentControlURL:               cfg.AgentControlURL,
		DataDir:                       cfg.DataDir,
		LogPath:                       logPath,
		EnvFile:                       envFileUsed,
		ProcessPluginSandboxAvailable: runtime.GOOS == "linux",
		Service:                       queryLocalServiceStatus(opts.serviceName),
		Snapshot:                      snap,
		Control:                       controlProbe,
	}
	if cfgErr != nil {
		report.ConfigError = cfgErr.Error()
	}

	if asJSON {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		return enc.Encode(report)
	}

	fmt.Fprintf(out, "NRE Go Agent Status (%s)\n", report.Platform)
	fmt.Fprintf(out, "  Agent:         %s (%s)\n", report.AgentName, report.AgentID)
	fmt.Fprintf(out, "  Version:       %s\n", report.Version)
	if report.MasterURL != "" {
		fmt.Fprintf(out, "  Master URL:    %s\n", report.MasterURL)
	}
	if report.AgentControlURL != "" {
		fmt.Fprintf(out, "  Control URL:   %s\n", report.AgentControlURL)
	}
	fmt.Fprintf(out, "  Data Dir:      %s\n", report.DataDir)
	fmt.Fprintf(out, "  Log File:      %s\n", report.LogPath)
	if report.EnvFile != "" {
		fmt.Fprintf(out, "  Env File:      %s\n", report.EnvFile)
	}
	if report.ConfigError != "" {
		fmt.Fprintf(out, "  Config:        ERROR (%s)\n", report.ConfigError)
	}
	if report.Snapshot.Present {
		fmt.Fprintf(out, "  Snapshot:      applied_rev=%d desired_rev=%d (http=%d l4=%d relay=%d)\n",
			report.Snapshot.AppliedRevision, report.Snapshot.DesiredRevision,
			report.Snapshot.HTTPRules, report.Snapshot.L4Rules, report.Snapshot.RelayListeners)
	} else {
		fmt.Fprintf(out, "  Snapshot:      not yet synced\n")
	}
	if report.ProcessPluginSandboxAvailable {
		fmt.Fprintf(out, "  Plugin Sandbox: available (Linux)\n")
	} else {
		fmt.Fprintf(out, "  Plugin Sandbox: unavailable on %s (wasm-policy supported; rpc-service requires Linux)\n", runtime.GOOS)
	}
	if report.Service.Supported {
		fmt.Fprintf(out, "  Windows Svc:   %s (%s)\n", report.Service.Name, report.Service.State)
		if report.Service.Note != "" {
			fmt.Fprintf(out, "  Service Note:  %s\n", report.Service.Note)
		}
	}
	if report.Control.Checked {
		if report.Control.Reachable {
			if report.Control.StatusCode > 0 {
				fmt.Fprintf(out, "  Control Link:  OK (%s -> HTTP %d)\n", report.Control.Target, report.Control.StatusCode)
			} else {
				fmt.Fprintf(out, "  Control Link:  OK (%s reachable)\n", report.Control.Target)
			}
		} else {
			fmt.Fprintf(out, "  Control Link:  UNREACHABLE (%s: %s)\n", report.Control.Target, report.Control.Error)
		}
	}
	return nil
}

func runLogsCommand(out io.Writer, opts cliOptions, args []string) error {
	fs := flag.NewFlagSet("logs", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var dataDirOverride string
	var fileOverride string
	var lines int
	fs.StringVar(&dataDirOverride, "data-dir", "", "override agent data directory")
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
		_, _, resolvedLogPath, _ := loadEffectiveAgentConfig(opts, dataDirOverride)
		logPath = resolvedLogPath
	}

	tailed, err := tailFileLines(logPath, lines)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			fmt.Fprintf(out, "Log file not found at %s\n", logPath)
			fmt.Fprintln(out, "Hint: Foreground runs log to stderr unless NRE_LOG_FILE is set; Windows Service runs log to logs\\agent.log.")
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
	var skipNetwork bool
	fs.StringVar(&dataDirOverride, "data-dir", "", "override agent data directory")
	fs.BoolVar(&asJSON, "json", false, "output JSON")
	fs.BoolVar(&skipNetwork, "skip-network", false, "skip control plane network reachability probe")
	if err := fs.Parse(args); err != nil {
		return err
	}

	checks := make([]diagnoseCheck, 0, 6)
	failed := false
	addCheck := func(name, status, detail, hint string) {
		if status == "fail" {
			failed = true
		}
		checks = append(checks, diagnoseCheck{Name: name, Status: status, Detail: detail, Hint: hint})
	}

	// 1. Config check
	cfg, envFileUsed, _, cfgErr := loadEffectiveAgentConfig(opts, dataDirOverride)
	if cfgErr != nil {
		hint := "Pass --env-file <path\\to\\agent.env> or set NRE_MASTER_URL and NRE_AGENT_TOKEN."
		if envFileUsed != "" {
			hint = fmt.Sprintf("Check %s for missing NRE_MASTER_URL or NRE_AGENT_TOKEN.", envFileUsed)
		}
		addCheck("config", "fail", cfgErr.Error(), hint)
	} else {
		detail := fmt.Sprintf("agent_id=%s data_dir=%s target=%s", cfg.AgentID, cfg.DataDir, effectiveControlTarget(cfg))
		if envFileUsed != "" {
			detail += fmt.Sprintf(" env_file=%s", envFileUsed)
		}
		addCheck("config", "pass", detail, "")
	}

	// 2. Data directory check
	if strings.TrimSpace(cfg.DataDir) == "" {
		addCheck("data_dir", "fail", "data directory is empty", "Set NRE_DATA_DIR or pass --data-dir.")
	} else if info, err := os.Stat(cfg.DataDir); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			addCheck("data_dir", "warn", fmt.Sprintf("directory does not exist yet: %s", cfg.DataDir), "It will be created on first agent startup or join-agent installation.")
		} else {
			addCheck("data_dir", "fail", err.Error(), "Verify directory permissions and path.")
		}
	} else if !info.IsDir() {
		addCheck("data_dir", "fail", fmt.Sprintf("not a directory: %s", cfg.DataDir), "")
	} else {
		addCheck("data_dir", "pass", fmt.Sprintf("directory ready: %s", cfg.DataDir), "")
	}

	// 3. Durable snapshot store check
	snap := readSnapshotSummary(cfg.DataDir)
	if snap.Present {
		addCheck("snapshot_store", "pass", fmt.Sprintf("applied_rev=%d desired_rev=%d (http=%d l4=%d relay=%d)", snap.AppliedRevision, snap.DesiredRevision, snap.HTTPRules, snap.L4Rules, snap.RelayListeners), "")
	} else {
		addCheck("snapshot_store", "warn", "no applied or desired snapshot stored yet", "This is normal before the first successful sync with the control plane.")
	}

	// 4. Control endpoint connectivity check
	target := effectiveControlTarget(cfg)
	if skipNetwork {
		addCheck("control_endpoint", "pass", "network reachability probe skipped (--skip-network)", "")
	} else if target == "" {
		addCheck("control_endpoint", "fail", "no control plane URL configured", "Configure NRE_MASTER_URL or NRE_AGENT_CONTROL_URL.")
	} else {
		probe := probeControlEndpoint(target, 2*time.Second)
		if probe.Reachable {
			detail := fmt.Sprintf("reachable: %s", probe.Target)
			if probe.StatusCode > 0 {
				detail = fmt.Sprintf("reachable: %s (HTTP %d)", probe.Target, probe.StatusCode)
			}
			addCheck("control_endpoint", "pass", detail, "")
		} else {
			addCheck("control_endpoint", "fail", fmt.Sprintf("unreachable %s: %s", probe.Target, probe.Error), "Verify the control plane is running, the URL is correct, and firewall rules allow outbound access.")
		}
	}

	// 5. Platform capability boundary check
	if runtime.GOOS == "windows" {
		addCheck("platform_capabilities", "pass", "Windows native HTTP/L4/Relay/mTLS and wasm-policy plugins supported; rpc-service process plugin sandbox is Linux-only", "")
	} else {
		addCheck("platform_capabilities", "pass", fmt.Sprintf("platform %s-%s capabilities ready", runtime.GOOS, runtime.GOARCH), "")
	}

	// 6. Windows Service status check (Windows only)
	svcStatus := queryLocalServiceStatus(opts.serviceName)
	if svcStatus.Supported {
		switch svcStatus.State {
		case "running":
			addCheck("windows_service", "pass", fmt.Sprintf("service %q is running", svcStatus.Name), "")
		case "not_installed":
			addCheck("windows_service", "warn", fmt.Sprintf("service %q is not installed (foreground or scheduled-task mode)", svcStatus.Name), "Run join-agent.ps1 -InstallService -ConfigureFirewall in an Administrator PowerShell for boot-time background service mode.")
		case "unavailable":
			addCheck("windows_service", "warn", svcStatus.Note, "")
		default:
			addCheck("windows_service", "warn", fmt.Sprintf("service %q state=%s", svcStatus.Name, svcStatus.State), "")
		}
	}

	report := agentDiagnoseReport{
		Platform: runtime.GOOS + "-" + runtime.GOARCH,
		AgentID:  cfg.AgentID,
		Version:  cfg.CurrentVersion,
		Passed:   !failed,
		Checks:   checks,
	}

	if asJSON {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		_ = enc.Encode(report)
	} else {
		fmt.Fprintf(out, "NRE Go Agent Diagnostics (%s, version %s)\n", report.Platform, report.Version)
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

func loadEffectiveAgentConfig(opts cliOptions, dataDirOverride string) (model.Config, string, string, error) {
	restoreEnv := make([]func(), 0, 8)
	defer func() {
		for i := len(restoreEnv) - 1; i >= 0; i-- {
			restoreEnv[i]()
		}
	}()

	setTempEnv := func(key, val string) {
		prev, had := os.LookupEnv(key)
		_ = os.Setenv(key, val)
		restoreEnv = append(restoreEnv, func() {
			if had {
				_ = os.Setenv(key, prev)
			} else {
				_ = os.Unsetenv(key)
			}
		})
	}

	dataDir := strings.TrimSpace(dataDirOverride)
	if dataDir != "" {
		setTempEnv("NRE_DATA_DIR", dataDir)
	}

	envFileUsed := strings.TrimSpace(opts.envFile)
	if envFileUsed == "" {
		candidateDir := dataDir
		if candidateDir == "" {
			candidateDir = strings.TrimSpace(os.Getenv("NRE_DATA_DIR"))
		}
		if candidateDir == "" {
			candidateDir = model.Default().DataDir
		}
		candidateEnv := filepath.Join(candidateDir, "agent.env")
		if info, err := os.Stat(candidateEnv); err == nil && !info.IsDir() {
			raw, readErr := os.ReadFile(candidateEnv)
			if readErr == nil {
				if entries, parseErr := parseEnvFileContent(string(raw)); parseErr == nil {
					envFileUsed = candidateEnv
					for _, entry := range entries {
						if _, exists := os.LookupEnv(entry.key); exists {
							continue
						}
						setTempEnv(entry.key, entry.value)
					}
				}
			}
		}
	}

	cfg, err := loadAgentRuntimeConfig()
	if err != nil {
		fallback := model.Default()
		if dataDir != "" {
			fallback.DataDir = dataDir
		} else if envDir := strings.TrimSpace(os.Getenv("NRE_DATA_DIR")); envDir != "" {
			fallback.DataDir = envDir
		}
		if v := strings.TrimSpace(os.Getenv("NRE_AGENT_ID")); v != "" {
			fallback.AgentID = v
		}
		if v := strings.TrimSpace(os.Getenv("NRE_AGENT_NAME")); v != "" {
			fallback.AgentName = v
		}
		if v := strings.TrimSpace(os.Getenv("NRE_AGENT_VERSION")); v != "" {
			fallback.CurrentVersion = v
		}
		if v := strings.TrimSpace(os.Getenv("NRE_MASTER_URL")); v != "" {
			fallback.MasterURL = strings.TrimRight(v, "/")
		}
		if v := strings.TrimSpace(os.Getenv("NRE_AGENT_CONTROL_URL")); v != "" {
			fallback.AgentControlURL = strings.TrimRight(v, "/")
		}
		return fallback, envFileUsed, defaultAgentLogPath(fallback.DataDir), err
	}
	return cfg, envFileUsed, defaultAgentLogPath(cfg.DataDir), nil
}

func effectiveControlTarget(cfg model.Config) string {
	if strings.TrimSpace(cfg.AgentControlURL) != "" {
		return strings.TrimSpace(cfg.AgentControlURL)
	}
	return strings.TrimSpace(cfg.MasterURL)
}

func readSnapshotSummary(dataDir string) snapshotSummary {
	if strings.TrimSpace(dataDir) == "" {
		return snapshotSummary{}
	}
	info, err := os.Stat(dataDir)
	if err != nil || !info.IsDir() {
		return snapshotSummary{}
	}
	store, err := core.NewFilesystem(dataDir)
	if err != nil {
		return snapshotSummary{}
	}
	applied, errA := store.LoadAppliedSnapshot()
	desired, errD := store.LoadDesiredSnapshot()
	if (errA != nil || (applied.Revision == 0 && len(applied.Rules) == 0 && len(applied.L4Rules) == 0 && len(applied.RelayListeners) == 0)) &&
		(errD != nil || (desired.Revision == 0 && len(desired.Rules) == 0 && len(desired.L4Rules) == 0 && len(desired.RelayListeners) == 0)) {
		return snapshotSummary{}
	}
	active := applied
	if active.Revision == 0 && desired.Revision > 0 {
		active = desired
	}
	return snapshotSummary{
		Present:         true,
		AppliedRevision: applied.Revision,
		DesiredRevision: desired.Revision,
		HTTPRules:       len(active.Rules),
		L4Rules:         len(active.L4Rules),
		RelayListeners:  len(active.RelayListeners),
	}
}

func resolveControlHostPort(rawTarget string) (*url.URL, string, error) {
	parsed, err := url.Parse(rawTarget)
	if err != nil || parsed.Host == "" || parsed.Hostname() == "" {
		return nil, "", fmt.Errorf("invalid control URL %q", rawTarget)
	}
	port := parsed.Port()
	if port == "" {
		if strings.EqualFold(parsed.Scheme, "https") {
			port = "443"
		} else {
			port = "80"
		}
	}
	return parsed, net.JoinHostPort(parsed.Hostname(), port), nil
}

func probeControlEndpoint(rawTarget string, timeout time.Duration) controlProbeResult {
	res := controlProbeResult{
		Target:  rawTarget,
		Checked: true,
	}
	parsed, hostPort, err := resolveControlHostPort(rawTarget)
	if err != nil {
		res.Error = err.Error()
		return res
	}

	// Verify TCP reachability first so self-signed / mTLS HTTPS endpoints report
	// accurate network reachability without failing on client-cert requirements.
	conn, dialErr := net.DialTimeout("tcp", hostPort, timeout)
	if dialErr != nil {
		res.Error = dialErr.Error()
		return res
	}
	_ = conn.Close()

	if strings.EqualFold(parsed.Scheme, "http") {
		healthURL := strings.TrimRight(rawTarget, "/") + "/healthz"
		client := &http.Client{Timeout: timeout}
		resp, err := client.Get(healthURL)
		if err == nil {
			defer resp.Body.Close()
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
			res.StatusCode = resp.StatusCode
		}
	}
	res.Reachable = true
	return res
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
