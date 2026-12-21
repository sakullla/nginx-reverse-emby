package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func allocateFreeTCPPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("allocate free tcp port: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}

func allocateFreeDualPort(t *testing.T) int {
	t.Helper()
	var lastErr error
	for attempt := 0; attempt < 128; attempt++ {
		udpConn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 0})
		if err != nil {
			lastErr = err
			continue
		}
		port := udpConn.LocalAddr().(*net.UDPAddr).Port
		tcpLn, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if err != nil {
			lastErr = err
			_ = udpConn.Close()
			continue
		}
		_ = tcpLn.Close()
		_ = udpConn.Close()
		return port
	}
	t.Fatalf("failed to allocate free dual TCP+UDP port on 127.0.0.1: %v", lastErr)
	return 0
}

func startDualTCPUDPEchoBackend(t *testing.T) int {
	t.Helper()
	var lastErr error
	for attempt := 0; attempt < 128; attempt++ {
		udpConn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 0})
		if err != nil {
			lastErr = err
			continue
		}
		port := udpConn.LocalAddr().(*net.UDPAddr).Port
		tcpLn, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if err != nil {
			lastErr = err
			_ = udpConn.Close()
			continue
		}

		// TCP echo loop
		go func() {
			for {
				conn, err := tcpLn.Accept()
				if err != nil {
					return
				}
				go func(c net.Conn) {
					defer c.Close()
					_ = c.SetDeadline(time.Now().Add(5 * time.Second))
					reader := bufio.NewReader(c)
					line, err := reader.ReadString('\n')
					if err != nil {
						return
					}
					_, _ = c.Write([]byte("echo-tcp:" + line))
				}(conn)
			}
		}()

		// UDP echo loop
		go func() {
			buf := make([]byte, 4096)
			for {
				n, addr, err := udpConn.ReadFromUDP(buf)
				if err != nil {
					return
				}
				_, _ = udpConn.WriteToUDP(append([]byte("echo-udp:"), buf[:n]...), addr)
			}
		}()

		t.Cleanup(func() {
			_ = tcpLn.Close()
			_ = udpConn.Close()
		})
		return port
	}
	t.Fatalf("failed to start dual TCP+UDP echo backend on a shared port: %v", lastErr)
	return 0
}

func doJSONRequest(t *testing.T, client *http.Client, method, url, token string, body any) (int, []byte) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal request body: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatalf("new request %s %s: %v", method, url, err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("X-Panel-Token", token)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("%s %s failed: %v", method, url, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response %s %s: %v", method, url, err)
	}
	return resp.StatusCode, data
}

func waitUntil(t *testing.T, timeout time.Duration, desc string, fn func() (bool, error)) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	var lastErr error
	for time.Now().Before(deadline) {
		ok, err := fn()
		if ok {
			return
		}
		lastErr = err
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("timed out after %s waiting for %s (last err: %v)", timeout, desc, lastErr)
}

var setupCodeRegexp = regexp.MustCompile(`One-time Setup Code:\s*([0-9a-fA-F]+)`)

// TestWindowsNativeControlPlaneE2E verifies the zero-Docker native control plane
// lifecycle end-to-end:
//  1. First-run Setup Mode startup with pure-Go SQLite and private ACLs (NTFS SDDL on Windows)
//  2. One-time Setup Code completion & permanent lock of Setup Mode
//  3. Built-in local Agent online readiness, platform/sandbox reporting & CLI ops
//  4. Non-blocking /panel-api/services/preflight for reachable, refused, and tcp_udp backends
//  5. Publishing a Web Service (HTTP) and verifying live HTTP proxying through local Agent
//  6. Publishing a Port Service (protocol=tcp_udp) and verifying live TCP & UDP forwarding
//     plus /diagnose metadata
//  7. Graceful shutdown releasing sockets and runtime handles
func TestWindowsNativeControlPlaneE2E(t *testing.T) {
	if testing.Short() {
		t.Skip("end-to-end native control plane forwarding test runs in the full test tier")
	}

	// Best-effort cleanup of temp dir (SQLite WAL files may linger briefly on Windows).
	dataDir, err := os.MkdirTemp("", "nre-native-e2e-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dataDir) })

	controlPort := allocateFreeTCPPort(t)
	listenAddr := fmt.Sprintf("127.0.0.1:%d", controlPort)
	baseURL := "http://" + listenAddr

	// Start real HTTP backend and dual TCP+UDP echo backend.
	webBackend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-E2E-Backend", "native-web-ok")
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprintf(w, "hello-from-native-backend:%s", r.URL.Path)
	}))
	defer webBackend.Close()

	dualBackendPort := startDualTCPUDPEchoBackend(t)
	closedPort := allocateFreeTCPPort(t)

	cfg := config.Default()
	cfg.ListenAddr = listenAddr
	cfg.DataDir = dataDir
	cfg.DatabaseDriver = "sqlite"
	cfg.SetupMode = true
	cfg.PanelToken = ""
	cfg.RegisterToken = ""
	cfg.EnableLocalAgent = true
	cfg.LocalAgentID = "local"
	cfg.FrontendDistDir = filepath.Join(dataDir, "nonexistent-dist") // verify zero-Docker startup without external dist
	cfg.HeartbeatInterval = 500 * time.Millisecond
	cfg.TrafficStatsEnabled = true
	cfg.AgentControlListen = ""

	var logBuf lockedBuffer
	logger := log.New(&logBuf, "", log.LstdFlags)

	runCtx, cancelRun := context.WithCancel(context.Background())
	runDone := make(chan error, 1)
	go func() {
		runDone <- runControlPlaneWithContext(runCtx, cfg, logger)
	}()
	var stopOnce sync.Once
	stopControlPlane := func() {
		stopOnce.Do(func() {
			cancelRun()
			select {
			case err := <-runDone:
				if err != nil {
					t.Errorf("control plane shutdown error: %v", err)
				}
			case <-time.After(15 * time.Second):
				t.Errorf("control plane did not shut down within 15s")
			}
		})
	}
	defer stopControlPlane()

	httpClient := &http.Client{Timeout: 5 * time.Second}

	// 1. Wait for Setup Mode listener and extract one-time setup code.
	var setupCode string
	waitUntil(t, 15*time.Second, "control plane setup mode ready", func() (bool, error) {
		resp, err := httpClient.Get(baseURL + "/panel-api/setup/status")
		if err != nil {
			return false, err
		}
		defer resp.Body.Close()
		var status struct {
			OK            bool `json:"ok"`
			SetupRequired bool `json:"setup_required"`
			Completed     bool `json:"completed"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&status); err != nil {
			return false, err
		}
		if !status.OK || !status.SetupRequired || status.Completed {
			return false, fmt.Errorf("unexpected setup status: %+v", status)
		}
		m := setupCodeRegexp.FindStringSubmatch(logBuf.String())
		if len(m) < 2 {
			return false, fmt.Errorf("setup code not yet logged")
		}
		setupCode = m[1]
		return true, nil
	})

	// Unauthenticated API endpoints must be gated by 503 setup_required before setup completes.
	if code, body := doJSONRequest(t, httpClient, http.MethodGet, baseURL+"/panel-api/services", "", nil); code != http.StatusServiceUnavailable {
		t.Fatalf("GET /panel-api/services in setup mode = %d %s, want 503", code, string(body))
	}

	// Wrong setup code must be rejected with 403.
	if code, body := doJSONRequest(t, httpClient, http.MethodPost, baseURL+"/panel-api/setup/complete", "", map[string]any{
		"setup_code": "00000000000000000000000000000000",
	}); code != http.StatusForbidden {
		t.Fatalf("POST /panel-api/setup/complete with bad code = %d %s, want 403", code, string(body))
	}

	// 2. Complete first-run setup.
	code, setupBody := doJSONRequest(t, httpClient, http.MethodPost, baseURL+"/panel-api/setup/complete", "", map[string]any{
		"setup_code": setupCode,
	})
	if code != http.StatusOK {
		t.Fatalf("POST /panel-api/setup/complete = %d %s, want 200", code, string(setupBody))
	}
	var setupResp struct {
		OK            bool   `json:"ok"`
		Completed     bool   `json:"completed"`
		PanelToken    string `json:"panel_token"`
		RegisterToken string `json:"register_token"`
	}
	if err := json.Unmarshal(setupBody, &setupResp); err != nil {
		t.Fatalf("decode setup response: %v", err)
	}
	if !setupResp.OK || !setupResp.Completed || len(setupResp.PanelToken) < 16 || len(setupResp.RegisterToken) < 16 {
		t.Fatalf("unexpected setup response: %+v", setupResp)
	}
	panelToken := setupResp.PanelToken

	// Setup must now be permanently locked (409).
	if code, body := doJSONRequest(t, httpClient, http.MethodPost, baseURL+"/panel-api/setup/complete", "", map[string]any{
		"setup_code": setupCode,
	}); code != http.StatusConflict {
		t.Fatalf("second POST /panel-api/setup/complete = %d %s, want 409", code, string(body))
	}

	// Verify protected permissions (NTFS SDDL DACL on Windows, 0700/0600 on Unix).
	if err := config.VerifyPrivatePath(dataDir, true); err != nil {
		t.Fatalf("VerifyPrivatePath(dataDir) failed: %v", err)
	}
	bootstrapPath := config.BootstrapFilePath(dataDir)
	if err := config.VerifyPrivatePath(bootstrapPath, false); err != nil {
		t.Fatalf("VerifyPrivatePath(bootstrap.json) failed: %v", err)
	}

	// 3. Verify /panel-api/info platform and sandbox capability reporting.
	expectedPlatform := runtime.GOOS + "-" + runtime.GOARCH
	code, infoBody := doJSONRequest(t, httpClient, http.MethodGet, baseURL+"/panel-api/info", panelToken, nil)
	if code != http.StatusOK {
		t.Fatalf("GET /panel-api/info = %d %s", code, string(infoBody))
	}
	var infoResp struct {
		Platform                      string `json:"platform"`
		ProcessPluginSandboxAvailable bool   `json:"process_plugin_sandbox_available"`
		LocalAgentEnabled             bool   `json:"local_agent_enabled"`
	}
	if err := json.Unmarshal(infoBody, &infoResp); err != nil {
		t.Fatalf("decode /panel-api/info: %v", err)
	}
	if infoResp.Platform != expectedPlatform || !infoResp.LocalAgentEnabled {
		t.Fatalf("unexpected /panel-api/info: %+v (want platform=%s)", infoResp, expectedPlatform)
	}
	if runtime.GOOS == "windows" && infoResp.ProcessPluginSandboxAvailable {
		t.Fatalf("Windows must report process_plugin_sandbox_available=false, got true")
	}

	// Wait for embedded local agent to become online and ready for tasks.
	waitUntil(t, 15*time.Second, "local agent online", func() (bool, error) {
		code, body := doJSONRequest(t, httpClient, http.MethodGet, baseURL+"/panel-api/agents/options", panelToken, nil)
		if code != http.StatusOK {
			return false, fmt.Errorf("status %d: %s", code, string(body))
		}
		var opts struct {
			Items []struct {
				ID       string `json:"id"`
				Status   string `json:"status"`
				Platform string `json:"platform"`
			} `json:"items"`
		}
		if err := json.Unmarshal(body, &opts); err != nil {
			return false, err
		}
		for _, a := range opts.Items {
			if a.ID == "local" && a.Status == "online" {
				if a.Platform != expectedPlatform {
					return false, fmt.Errorf("local agent platform = %q, want %q", a.Platform, expectedPlatform)
				}
				return true, nil
			}
		}
		return false, fmt.Errorf("local agent not online yet: %+v", opts.Items)
	})

	// Verify local CLI status subcommand works against live running control plane.
	t.Setenv("NRE_CONTROL_PLANE_ADDR", listenAddr)
	t.Setenv("NRE_CONTROL_PLANE_DATA_DIR", dataDir)
	t.Setenv("NRE_PANEL_TOKEN", "")
	t.Setenv("NRE_REGISTER_TOKEN", "")
	var statusOut bytes.Buffer
	if err := runStatusCommand(&statusOut, cliOptions{serviceName: "nre-panel"}, []string{"--json"}); err != nil {
		t.Fatalf("runStatusCommand failed: %v", err)
	}
	var cliStatus statusReport
	if err := json.Unmarshal(statusOut.Bytes(), &cliStatus); err != nil {
		t.Fatalf("decode cli status: %v", err)
	}
	if !cliStatus.Health.Reachable || cliStatus.SetupMode || !cliStatus.BootstrapFile {
		t.Fatalf("unexpected cli status: %+v", cliStatus)
	}

	// 4. Verify POST /panel-api/services/preflight (reachable HTTP, refused HTTP, tcp_udp port).
	checkTrue := true
	checkFalse := false

	// 4a. Reachable HTTP backend
	code, preflightBody := doJSONRequest(t, httpClient, http.MethodPost, baseURL+"/panel-api/services/preflight", panelToken, map[string]any{
		"kind":           storage.ServiceKindWeb,
		"entry_agent_id": "local",
		"entry":          map[string]any{"frontend_url": "http://127.0.0.1:18080"},
		"backends":       []map[string]any{{"url": webBackend.URL}},
		"check_backend":  checkTrue,
		"check_dns":      checkTrue,
	})
	if code != http.StatusOK {
		t.Fatalf("POST /services/preflight (web ok) = %d %s", code, string(preflightBody))
	}
	var preflightWeb struct {
		OK        bool `json:"ok"`
		Preflight struct {
			EntryAgentPlatform string `json:"entry_agent_platform"`
			FirewallCommand    string `json:"firewall_command"`
			Blocking           bool   `json:"blocking"`
			Backend            *struct {
				Reachable      bool   `json:"reachable"`
				Status         string `json:"status"`
				HTTPStatusCode int    `json:"http_status_code"`
			} `json:"backend"`
			DNS *struct {
				Status string `json:"status"`
			} `json:"dns"`
		} `json:"preflight"`
	}
	if err := json.Unmarshal(preflightBody, &preflightWeb); err != nil {
		t.Fatalf("decode preflight web: %v", err)
	}
	if !preflightWeb.OK || preflightWeb.Preflight.Blocking ||
		preflightWeb.Preflight.EntryAgentPlatform != expectedPlatform ||
		preflightWeb.Preflight.Backend == nil || !preflightWeb.Preflight.Backend.Reachable ||
		preflightWeb.Preflight.Backend.HTTPStatusCode != http.StatusOK ||
		preflightWeb.Preflight.DNS == nil || preflightWeb.Preflight.DNS.Status != "ip_literal" {
		t.Fatalf("unexpected web preflight result: %s", string(preflightBody))
	}
	if runtime.GOOS == "windows" && !strings.Contains(preflightWeb.Preflight.FirewallCommand, "New-NetFirewallRule") {
		t.Fatalf("expected Windows firewall command in preflight, got %q", preflightWeb.Preflight.FirewallCommand)
	}

	// 4b. Refused backend must report connection_refused without blocking
	code, refusedBody := doJSONRequest(t, httpClient, http.MethodPost, baseURL+"/panel-api/services/preflight", panelToken, map[string]any{
		"kind":           storage.ServiceKindWeb,
		"entry_agent_id": "local",
		"entry":          map[string]any{"frontend_url": "http://127.0.0.1:18081"},
		"backends":       []map[string]any{{"url": fmt.Sprintf("http://127.0.0.1:%d", closedPort)}},
		"check_backend":  checkTrue,
		"check_dns":      checkFalse,
	})
	if code != http.StatusOK {
		t.Fatalf("POST /services/preflight (refused) = %d %s", code, string(refusedBody))
	}
	var preflightRefused struct {
		Preflight struct {
			Blocking bool `json:"blocking"`
			Backend  *struct {
				Reachable  bool   `json:"reachable"`
				Status     string `json:"status"`
				ReasonCode string `json:"reason_code"`
			} `json:"backend"`
		} `json:"preflight"`
	}
	if err := json.Unmarshal(refusedBody, &preflightRefused); err != nil {
		t.Fatalf("decode refused preflight: %v", err)
	}
	if preflightRefused.Preflight.Blocking || preflightRefused.Preflight.Backend == nil ||
		preflightRefused.Preflight.Backend.Reachable || preflightRefused.Preflight.Backend.ReasonCode != "connection_refused" {
		t.Fatalf("unexpected refused preflight result: %s", string(refusedBody))
	}

	// 4c. Port tcp_udp preflight against dual backend
	portListenPort := allocateFreeDualPort(t)
	code, portPreflightBody := doJSONRequest(t, httpClient, http.MethodPost, baseURL+"/panel-api/services/preflight", panelToken, map[string]any{
		"kind":           storage.ServiceKindPort,
		"entry_agent_id": "local",
		"entry": map[string]any{
			"protocol":    storage.ServiceProtocolTCPUDP,
			"listen_host": "127.0.0.1",
			"listen_port": portListenPort,
		},
		"backends":      []map[string]any{{"host": "127.0.0.1", "port": dualBackendPort}},
		"check_backend": checkTrue,
	})
	if code != http.StatusOK {
		t.Fatalf("POST /services/preflight (tcp_udp) = %d %s", code, string(portPreflightBody))
	}
	var preflightPort struct {
		Preflight struct {
			FirewallCommand string `json:"firewall_command"`
			Backend         *struct {
				Reachable bool   `json:"reachable"`
				Mode      string `json:"mode"`
				Message   string `json:"message"`
			} `json:"backend"`
		} `json:"preflight"`
	}
	if err := json.Unmarshal(portPreflightBody, &preflightPort); err != nil {
		t.Fatalf("decode tcp_udp preflight: %v", err)
	}
	if preflightPort.Preflight.Backend == nil || !preflightPort.Preflight.Backend.Reachable ||
		preflightPort.Preflight.Backend.Mode != "tcp" || !strings.Contains(preflightPort.Preflight.Backend.Message, "UDP") {
		t.Fatalf("unexpected tcp_udp preflight result: %s", string(portPreflightBody))
	}
	if runtime.GOOS == "windows" && (!strings.Contains(preflightPort.Preflight.FirewallCommand, "-Protocol TCP") || !strings.Contains(preflightPort.Preflight.FirewallCommand, "-Protocol UDP")) {
		t.Fatalf("expected Windows TCP+UDP firewall command, got %q", preflightPort.Preflight.FirewallCommand)
	}

	// 5. Publish a Web Service (HTTP) via local agent and verify real HTTP proxying.
	webListenPort := allocateFreeTCPPort(t)
	webHost := "e2e-web.local"
	code, createWebBody := doJSONRequest(t, httpClient, http.MethodPost, baseURL+"/panel-api/services", panelToken, map[string]any{
		"kind":           storage.ServiceKindWeb,
		"name":           "Native E2E Web",
		"entry_agent_id": "local",
		"enabled":        true,
		"entry": map[string]any{
			"frontend_url": fmt.Sprintf("http://%s:%d", webHost, webListenPort),
		},
		"backends": []map[string]any{
			{"url": webBackend.URL},
		},
	})
	if code != http.StatusCreated && code != http.StatusAccepted {
		t.Fatalf("POST /panel-api/services (web) = %d %s", code, string(createWebBody))
	}

	waitUntil(t, 15*time.Second, "live HTTP proxy forwarding on local agent", func() (bool, error) {
		req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d/ping-e2e", webListenPort), nil)
		if err != nil {
			return false, err
		}
		req.Host = webHost
		resp, err := httpClient.Do(req)
		if err != nil {
			return false, err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != http.StatusOK {
			return false, fmt.Errorf("status %d body=%q", resp.StatusCode, string(body))
		}
		if string(body) != "hello-from-native-backend:/ping-e2e" || resp.Header.Get("X-E2E-Backend") != "native-web-ok" {
			return false, fmt.Errorf("unexpected proxied response: status=%d header=%q body=%q", resp.StatusCode, resp.Header.Get("X-E2E-Backend"), string(body))
		}
		return true, nil
	})

	// 6. Publish a TCP+UDP Port Service via local agent and verify real TCP & UDP forwarding.
	code, createPortBody := doJSONRequest(t, httpClient, http.MethodPost, baseURL+"/panel-api/services", panelToken, map[string]any{
		"kind":           storage.ServiceKindPort,
		"name":           "Native E2E Dual Port",
		"entry_agent_id": "local",
		"enabled":        true,
		"entry": map[string]any{
			"protocol":    storage.ServiceProtocolTCPUDP,
			"listen_host": "127.0.0.1",
			"listen_port": portListenPort,
		},
		"backends": []map[string]any{
			{"host": "127.0.0.1", "port": dualBackendPort},
		},
	})
	if code != http.StatusCreated && code != http.StatusAccepted {
		t.Fatalf("POST /panel-api/services (tcp_udp) = %d %s", code, string(createPortBody))
	}
	var createdPort struct {
		Service struct {
			ID int `json:"id"`
		} `json:"service"`
	}
	if err := json.Unmarshal(createPortBody, &createdPort); err != nil || createdPort.Service.ID <= 0 {
		t.Fatalf("decode created tcp_udp service: err=%v body=%s", err, string(createPortBody))
	}

	// Verify real TCP forwarding
	waitUntil(t, 15*time.Second, "live TCP forwarding on tcp_udp service", func() (bool, error) {
		conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", portListenPort), time.Second)
		if err != nil {
			return false, err
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
		if _, err := conn.Write([]byte("ping-tcp-native\n")); err != nil {
			return false, err
		}
		line, err := bufio.NewReader(conn).ReadString('\n')
		if err != nil {
			return false, err
		}
		if line != "echo-tcp:ping-tcp-native\n" {
			return false, fmt.Errorf("unexpected tcp reply %q", line)
		}
		return true, nil
	})

	// Verify real UDP forwarding
	waitUntil(t, 15*time.Second, "live UDP forwarding on tcp_udp service", func() (bool, error) {
		conn, err := net.DialTimeout("udp", fmt.Sprintf("127.0.0.1:%d", portListenPort), time.Second)
		if err != nil {
			return false, err
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
		if _, err := conn.Write([]byte("ping-udp-native")); err != nil {
			return false, err
		}
		buf := make([]byte, 256)
		n, err := conn.Read(buf)
		if err != nil {
			return false, err
		}
		if string(buf[:n]) != "echo-udp:ping-udp-native" {
			return false, fmt.Errorf("unexpected udp reply %q", string(buf[:n]))
		}
		return true, nil
	})

	// Verify /diagnose on tcp_udp service returns protocol metadata and udp_note
	code, diagBody := doJSONRequest(t, httpClient, http.MethodPost, fmt.Sprintf("%s/panel-api/services/%d/diagnose", baseURL, createdPort.Service.ID), panelToken, nil)
	if code != http.StatusAccepted {
		t.Fatalf("POST /services/%d/diagnose = %d %s, want 202", createdPort.Service.ID, code, string(diagBody))
	}
	var diagResp struct {
		OK       bool   `json:"ok"`
		Protocol string `json:"protocol"`
		UDPNote  string `json:"udp_note"`
	}
	if err := json.Unmarshal(diagBody, &diagResp); err != nil {
		t.Fatalf("decode diagnose response: %v", err)
	}
	if !diagResp.OK || diagResp.Protocol != storage.ServiceProtocolTCPUDP || !strings.Contains(diagResp.UDPNote, "UDP") {
		t.Fatalf("unexpected tcp_udp diagnose response: %s", string(diagBody))
	}

	// Verify GET /panel-api/services reports both services and entry_agent_platform
	code, listBody := doJSONRequest(t, httpClient, http.MethodGet, baseURL+"/panel-api/services", panelToken, nil)
	if code != http.StatusOK {
		t.Fatalf("GET /panel-api/services = %d %s", code, string(listBody))
	}
	var listResp struct {
		Total    int `json:"total"`
		Services []struct {
			ID                 int    `json:"id"`
			Kind               string `json:"kind"`
			EntryAgentPlatform string `json:"entry_agent_platform"`
		} `json:"services"`
	}
	if err := json.Unmarshal(listBody, &listResp); err != nil {
		t.Fatalf("decode services list: %v", err)
	}
	if listResp.Total != 2 || len(listResp.Services) != 2 {
		t.Fatalf("expected 2 services, got %s", string(listBody))
	}
	for _, svc := range listResp.Services {
		if svc.EntryAgentPlatform != expectedPlatform {
			t.Fatalf("service %d entry_agent_platform = %q, want %q", svc.ID, svc.EntryAgentPlatform, expectedPlatform)
		}
	}

	// Verify zero-Docker embedded PowerShell agent join script is served cleanly.
	psResp, err := httpClient.Get(baseURL + "/join-agent.ps1")
	if err != nil {
		t.Fatalf("GET /join-agent.ps1 failed: %v", err)
	}
	psBody, _ := io.ReadAll(psResp.Body)
	psResp.Body.Close()
	if psResp.StatusCode != http.StatusOK || !strings.Contains(string(psBody), "-ConfigureFirewall") {
		t.Fatalf("GET /join-agent.ps1 = %d len=%d (expected 200 with -ConfigureFirewall)", psResp.StatusCode, len(psBody))
	}

	// 7. Verify graceful shutdown cleanly releases listen sockets.
	stopControlPlane()
	waitUntil(t, 5*time.Second, "control plane listen port released after shutdown", func() (bool, error) {
		ln, err := net.Listen("tcp", listenAddr)
		if err != nil {
			return false, err
		}
		_ = ln.Close()
		return true, nil
	})
}
