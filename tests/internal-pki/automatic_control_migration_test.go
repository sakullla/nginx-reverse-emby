//go:build integration

package internalpki

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type automaticMigrationStatus struct {
	Enabled     bool   `json:"enabled"`
	Phase       string `json:"phase"`
	Mode        string `json:"mode"`
	OperationID string `json:"operation_id"`
	Authority   int64  `json:"ca_generation"`
	Blockers    []struct {
		AgentID string `json:"agent_id"`
		Kind    string `json:"kind"`
		Code    string `json:"code"`
	} `json:"blockers"`
}

func TestAgentControlTransportAutomaticHTTPMigration(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Minute)
	defer cancel()
	h := newTestHarness(t, ctx)
	controlData := filepath.Join(h.tempRoot, "automatic-control")
	agentData := filepath.Join(h.tempRoot, "automatic-agent")
	candidateControl := h.controlBin
	legacyControl := os.Getenv(legacyControlBinaryEnv)
	if legacyControl != "" {
		h.controlBin = legacyControl
	}
	control := h.startControl(controlData)
	h.controlBin = candidateControl
	h.waitForPKI(control)
	id, token := h.joinAndReplayRemoteAgent(control, agentData)

	var tunneledExchanges, exposed atomic.Int64
	var target atomic.Pointer[url.URL]
	current, err := url.Parse(control.baseURL)
	if err != nil {
		t.Fatal(err)
	}
	target.Store(current)
	proxy := newBufferedMigrationProxy(t, false, &target, token, &tunneledExchanges, &exposed)
	agentEnv := map[string]string{"NRE_MASTER_URL": proxy.URL + "/panel"}
	legacy := os.Getenv(legacyAgentBinaryEnv)
	if legacy != "" {
		old := h.startRemoteAgentBinary(legacy, control, id, token, agentData, agentEnv)
		h.waitForRemoteHeartbeat(control, id, old)
		old.stop()
	}
	if legacyControl != "" {
		control.process.stop()
		control = h.startControl(controlData)
		h.waitForPKI(control)
		next, err := url.Parse(control.baseURL)
		if err != nil {
			t.Fatal(err)
		}
		target.Store(next)
	}
	status := automaticControlMigration(t, h, control, true)
	if !status.Enabled || status.OperationID == "" {
		t.Fatalf("enable did not save migration operation: %+v", status)
	}
	again := automaticControlMigration(t, h, control, true)
	if again.OperationID != status.OperationID {
		t.Fatal("repeated activation created another migration operation")
	}
	time.Sleep(700 * time.Millisecond)
	waiting := automaticControlMigration(t, h, control, false)
	if waiting.Mode == "strict" || waiting.Authority > 1 || waiting.Phase == "complete" {
		t.Fatalf("migration progressed with its required Agent offline: %+v", waiting)
	}

	lastSeen := h.agentLastSeen(control, id)
	agent := h.startRemoteAgentWithOverrides(control, id, token, agentData, agentEnv)
	h.waitForRemoteHeartbeatAfter(control, id, lastSeen, agent)
	backendURL, stopBackend := startLoopbackHTTPServer(t, "automatic-migration-relay")
	defer stopBackend()
	relayPort := reserveLoopbackPort(t)
	listener, mutation := h.createPKIRelayListenerRequest(control, id, "automatic-remote-listener", relayPort)
	h.waitForMutation(control, mutation, "remote Relay listener for automatic migration")
	frontend := fmt.Sprintf("http://127.0.0.1:%d", reserveLoopbackPort(t))
	h.createRelayedHTTPRule(control, frontend, backendURL, listener)
	h.waitForHTTPBody(control, frontend, "automatic-migration-relay")

	var final automaticMigrationStatus
	if err := eventually(ctx, 210*time.Second, func(context.Context) (bool, error) {
		final = automaticControlMigration(t, h, control, false)
		return final.Mode == "strict" && final.Phase == "complete" && final.Authority == 2, nil
	}); err != nil {
		t.Fatalf("automatic strict mode did not converge: %v status=%+v\nAgent:\n%s\nControl:\n%s",
			err, final, agent.failureLog(), control.process.failureLog())
	}
	if final.OperationID != status.OperationID {
		t.Fatal("rotation replaced the original migration operation")
	}
	assertAgentCertificateAlgorithm(t, agentData, x509.MLDSA65)
	h.waitForHTTPBody(control, frontend, "automatic-migration-relay")
	assertAutomaticMigrationLegacyDenied(t, h, control, id, token)

	agent.stop()
	control.process.stop()
	control = h.startControl(controlData)
	h.waitForPKI(control)
	current, err = url.Parse(control.baseURL)
	if err != nil {
		t.Fatal(err)
	}
	target.Store(current)
	lastSeen = h.agentLastSeen(control, id)
	agent = h.startRemoteAgentWithOverrides(control, id, token, agentData, agentEnv)
	h.waitForRemoteHeartbeatAfter(control, id, lastSeen, agent)
	assertAutomaticMigrationLegacyDenied(t, h, control, id, token)
	h.waitForHTTPBody(control, frontend, "automatic-migration-relay")
	// The same HTTP address also accepts new identities through a separately
	// trusted CA pin. The registration bearer and CSR are carried inside TLS.
	bootstrap := map[string]string{
		"NRE_MASTER_URL":              agentEnv["NRE_MASTER_URL"],
		"NRE_AGENT_CONTROL_CA_SHA256": h.agentControlStatus(control).CAFingerprint,
	}
	enrollmentData := filepath.Join(h.tempRoot, "automatic-first-enrollment")
	enrollmentToken := h.controlEnrollmentToken(control, "")
	wrongPin := map[string]string{
		"NRE_MASTER_URL":              agentEnv["NRE_MASTER_URL"],
		"NRE_AGENT_CONTROL_CA_SHA256": strings.Repeat("0", 64),
	}
	if _, err := h.runControlEnrollment(enrollmentData, "", enrollmentToken, wrongPin); err == nil {
		t.Fatal("untrusted panel could consume an enrollment token")
	}
	newAgent := h.enrollAgentControl(enrollmentData, "", enrollmentToken, bootstrap)
	if newAgent.AgentID == id {
		t.Fatal("first enrollment reused another Agent identity")
	}
	newProcess := h.startRemoteAgentWithOverrides(control, newAgent.AgentID, newAgent.AgentToken, enrollmentData, agentEnv)
	h.waitForRemoteHeartbeat(control, newAgent.AgentID, newProcess)
	waitForCompleteActiveCredential(t, ctx, enrollmentData, nil)
	assertAgentCertificateAlgorithm(t, enrollmentData, x509.MLDSA65)

	agent.stop()
	h.revokePKIIdentity(control, "agent", id, "")
	recoveryData := filepath.Join(h.tempRoot, "automatic-recovered-agent")
	newToken := h.controlEnrollmentToken(control, id)
	recovered := h.enrollAgentControl(recoveryData, id, newToken, bootstrap)
	if recovered.AgentID != id || recovered.AgentToken == token {
		t.Fatal("bound recovery did not preserve the identity and replace its control credential")
	}
	lastSeen = h.agentLastSeen(control, id)
	recoveredProcess := h.startRemoteAgentWithOverrides(control, id, recovered.AgentToken, recoveryData, agentEnv)
	h.waitForRemoteHeartbeatAfter(control, id, lastSeen, recoveredProcess)
	if err := eventually(ctx, processTimeout, func(context.Context) (bool, error) {
		return strings.Contains(recoveredProcess.log.String(), "[agent] control sync ready"), nil
	}); err != nil {
		t.Fatalf("recovered Agent did not report successful control synchronization: %v\n%s", err, recoveredProcess.failureLog())
	}
	waitForCompleteActiveCredential(t, ctx, recoveryData, nil)
	h.waitForHTTPBody(control, frontend, "automatic-migration-relay")
	if tunneledExchanges.Load() < 2 || exposed.Load() != 0 {
		t.Fatalf("proxy observed %d tunnel POSTs and %d exposed credentials", tunneledExchanges.Load(), exposed.Load())
	}
}

func automaticControlMigration(t *testing.T, h *testHarness, control controlInstance, enable bool) automaticMigrationStatus {
	t.Helper()
	path, method := "/panel-api/pki/control-migration", http.MethodGet
	if enable {
		path += "/enable"
		method = http.MethodPost
	}
	reply := h.mustJSON(method, control.baseURL+path, nil, map[string]string{"X-Panel-Token": h.panelToken})
	var envelope struct {
		Migration automaticMigrationStatus `json:"migration"`
	}
	if err := json.Unmarshal(reply.Body, &envelope); err != nil || reply.Status != http.StatusOK {
		t.Fatalf("automatic migration %s returned %d: %v, %s", method, reply.Status, err, reply.Body)
	}
	return envelope.Migration
}

func assertAutomaticMigrationLegacyDenied(t *testing.T, h *testHarness, control controlInstance, id, token string) {
	t.Helper()
	for _, prefix := range []string{"/api", "/panel-api"} {
		message := h.mustJSON(http.MethodPost, control.baseURL+prefix+"/agents/heartbeat", map[string]string{
			"agent_id": id,
		}, map[string]string{"X-Agent-Token": token})
		if message.Status != http.StatusForbidden {
			t.Fatalf("legacy heartbeat over %s returned %d", prefix, message.Status)
		}
	}
}

func newBufferedMigrationProxy(t *testing.T, secure bool, target *atomic.Pointer[url.URL], agentToken string, exchanges, exposed *atomic.Int64) *httptest.Server {
	t.Helper()
	proxy := &httputil.ReverseProxy{Rewrite: func(request *httputil.ProxyRequest) {
		request.SetURL(target.Load())
		request.Out.URL.Path = strings.TrimPrefix(request.Out.URL.Path, "/panel")
		request.Out.URL.RawPath = ""
	}}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/agent-control/tunnel") {
			proxy.ServeHTTP(w, r)
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "only ordinary POST is forwarded", http.StatusMethodNotAllowed)
			return
		}
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 32<<10))
		if err != nil {
			http.Error(w, "invalid carrier body", http.StatusBadRequest)
			return
		}
		exchanges.Add(1)
		if r.Header.Get("X-Agent-Token") != "" || bytes.Contains(raw, []byte(agentToken)) ||
			bytes.Contains(raw, []byte("/agents/heartbeat")) || bytes.Contains(raw, []byte("/agents/task-stream")) ||
			bytes.Contains(raw, []byte("register_token")) {
			exposed.Add(1)
		}
		r.Body = io.NopCloser(bytes.NewReader(raw))
		r.ContentLength = int64(len(raw))
		result := httptest.NewRecorder()
		proxy.ServeHTTP(result, r)
		for key, values := range result.Header() {
			for _, value := range values {
				w.Header().Add(key, value)
			}
		}
		w.WriteHeader(result.Code)
		_, _ = w.Write(result.Body.Bytes())
	})
	server := httptest.NewUnstartedServer(handler)
	if secure {
		server.StartTLS()
	} else {
		server.Start()
	}
	t.Cleanup(func() {
		server.CloseClientConnections()
		server.Close()
	})
	return server
}

func TestAgentControlTransportAutomaticOrigins(t *testing.T) {
	t.Parallel()
	// Direct HTTP automatic migration is already covered end-to-end by
	// TestAgentControlTransportAutomaticHTTPMigration; focus here on the
	// TLS-terminating reverse proxy origin with custom CA trust.
	for _, name := range []string{"https-terminating-proxy"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithTimeout(t.Context(), 4*time.Minute)
			defer cancel()
			h := newTestHarness(t, ctx)
			control := h.startControlWithOverrides(filepath.Join(h.tempRoot, "origin-control"), map[string]string{
				"NRE_ENABLE_LOCAL_AGENT": "false",
			})
			h.waitForPKI(control)
			agentData := filepath.Join(h.tempRoot, "origin-agent")
			id, token := h.joinAndReplayRemoteAgent(control, agentData)
			env := make(map[string]string)
			if name == "https-terminating-proxy" {
				address, err := url.Parse(control.baseURL)
				if err != nil {
					t.Fatal(err)
				}
				var target atomic.Pointer[url.URL]
				target.Store(address)
				var exchanges, exposed atomic.Int64
				proxy := newBufferedMigrationProxy(t, true, &target, token, &exchanges, &exposed)
				caFile := filepath.Join(h.tempRoot, "public-proxy-fixture.pem")
				if err := os.WriteFile(caFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: proxy.Certificate().Raw}), 0600); err != nil {
					t.Fatal(err)
				}
				env["SSL_CERT_FILE"] = caFile
				env["NRE_MASTER_URL"] = proxy.URL + "/panel"
				t.Cleanup(func() {
					if exchanges.Load() < 2 || exposed.Load() != 0 {
						t.Errorf("HTTPS proxy observed %d tunnel POSTs and %d exposed credentials", exchanges.Load(), exposed.Load())
					}
				})
			}
			agent := h.startRemoteAgentWithOverrides(control, id, token, agentData, env)
			h.waitForRemoteHeartbeat(control, id, agent)
			status := automaticControlMigration(t, h, control, true)
			if err := eventually(ctx, 175*time.Second, func(context.Context) (bool, error) {
				status = automaticControlMigration(t, h, control, false)
				return status.Phase == "complete" && status.Mode == "strict", nil
			}); err != nil {
				t.Fatalf("automatic migration on %s: %v, status=%+v\nAgent:\n%s\nControl:\n%s",
					name, err, status, agent.failureLog(), control.process.failureLog())
			}
			assertAutomaticMigrationLegacyDenied(t, h, control, id, token)
			assertAgentCertificateAlgorithm(t, agentData, x509.MLDSA65)
		})
	}
}
