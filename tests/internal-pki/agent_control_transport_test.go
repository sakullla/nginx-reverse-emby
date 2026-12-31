//go:build integration

package internalpki

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type agentControlStatus struct {
	CAFingerprint string `json:"ca_sha256"`
	CAGeneration  int64  `json:"ca_generation"`
	Agents        map[string]struct {
		StrictReady bool `json:"strict_ready"`
	} `json:"agents"`
}

func TestAgentControlTransportCompatibilityAndStrictCutover(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 6*time.Minute)
	defer cancel()
	h := newTestHarness(t, ctx)
	controlData := filepath.Join(h.tempRoot, "transport-control")
	agentData := filepath.Join(h.tempRoot, "transport-agent")
	listen := fmt.Sprintf("127.0.0.1:%d", reserveLoopbackPort(t))
	endpoint := "https://" + listen
	controlEnv := map[string]string{
		"NRE_AGENT_CONTROL_LISTEN": listen, "NRE_AGENT_CONTROL_HOSTNAME": "127.0.0.1",
		"NRE_TRUST_FORWARDED_HEADERS": "true", "NRE_CONTROL_TRANSPORT_MODE": "compat",
	}
	master := h.startControlWithOverrides(controlData, controlEnv)
	t.Cleanup(func() {
		if t.Failed() {
			t.Log(master.process.failureLog())
		}
	})
	h.waitForPKI(master)
	status := h.agentControlStatus(master)
	agentEnv := map[string]string{
		"NRE_AGENT_CONTROL_URL": endpoint, "NRE_AGENT_CONTROL_CA_SHA256": status.CAFingerprint,
		"NRE_CONTROL_TRANSPORT_MODE": "compat",
	}
	token := h.controlEnrollmentToken(master, "")
	wrongPinEnv := map[string]string{
		"NRE_AGENT_CONTROL_URL": endpoint, "NRE_AGENT_CONTROL_CA_SHA256": strings.Repeat("0", 64),
	}
	if _, err := h.runControlEnrollment(agentData, "", token, wrongPinEnv); err == nil || !strings.Contains(err.Error(), "confirm pinned Agent control endpoint") {
		t.Fatalf("untrusted bootstrap did not fail at server verification: %v", err)
	}
	joined := h.enrollAgentControl(agentData, "", token, agentEnv)
	if replay := h.enrollAgentControl(agentData, "", token, agentEnv); replay.AgentID != joined.AgentID || replay.AgentToken != joined.AgentToken || !bytes.Equal(replay.TunnelCredential, joined.TunnelCredential) {
		t.Fatal("dedicated bootstrap replay changed the certificate or the control identity")
	}
	if legacyAgent := os.Getenv(legacyAgentBinaryEnv); legacyAgent != "" {
		legacy := h.startRemoteAgentBinary(legacyAgent, master, joined.AgentID, joined.AgentToken, agentData, nil)
		h.waitForRemoteHeartbeat(master, joined.AgentID, legacy)
		legacy.stop()
		t.Log("baseline Agent reached the compatibility control plane over the legacy route")
	}
	agent := h.startRemoteAgentWithOverrides(master, joined.AgentID, joined.AgentToken, agentData, agentEnv)
	h.waitForRemoteHeartbeat(master, joined.AgentID, agent)
	first := waitForCompleteActiveCredential(t, ctx, agentData, nil)
	oldCert := loadActiveAgentCertificate(t, agentData)
	oldTrust := controlTrustRoots(t, joined.SecuritySnapshot)
	classic := newControlTransportClient(oldTrust, &oldCert, []tls.CurveID{tls.X25519})
	state := checkControlTransport(t, ctx, classic, endpoint+"/api/agent-control/check", joined.AgentToken, http.StatusNoContent)
	if state.CurveID != tls.X25519 || state.PeerCertificates[0].SignatureAlgorithm != x509.ECDSAWithSHA256 {
		t.Fatalf("compatibility negotiated unexpected group %v and server signature %v", state.CurveID, state.PeerCertificates[0].SignatureAlgorithm)
	}
	t.Logf("compat TLS version %#x, group %v, server signature %v", state.Version, state.CurveID, state.PeerCertificates[0].SignatureAlgorithm)
	classic.CloseIdleConnections()

	rotation := h.invokeConfirmedPKIActionWithFields(master, "ca_rotate", "", "/panel-api/pki/authorities/rotate", map[string]string{"key_profile": "ml-dsa-65"})
	h.waitForPKIOperation(master, rotation.ID, func(op pkiOperationObservation) bool { return op.Phase == "overlap" && op.State == "running" })
	upgraded := waitForCompleteActiveCredential(t, ctx, agentData, &first)
	assertAgentCertificateAlgorithm(t, agentData, x509.MLDSA65)
	waitForPersistedPKISnapshot(t, ctx, agentData, func(snapshot modernSecuritySnapshotWire) bool { return snapshot.SignerGeneration == 2 })
	// check-control opens the same store and recovers temporary files. Stop the
	// heartbeat writer before handing it the persisted identity for a fresh handshake.
	agent.stop()
	check := exec.CommandContext(ctx, h.agentBin, "check-control")
	checkEnv := map[string]string{
		"NRE_AGENT_ID": joined.AgentID, "NRE_AGENT_TOKEN": joined.AgentToken, "NRE_DATA_DIR": agentData,
	}
	for key, value := range agentEnv {
		checkEnv[key] = value
	}
	check.Env = mergedEnvironment(checkEnv)
	if output, err := check.CombinedOutput(); err != nil {
		t.Fatalf("refresh Agent readiness with a full handshake: %v\n%s", err, sanitizeLog(string(output), joined.AgentToken))
	}
	if err := eventually(ctx, processTimeout, func(context.Context) (bool, error) {
		return h.agentControlStatus(master).Agents[joined.AgentID].StrictReady, nil
	}); err != nil {
		t.Fatalf("dedicated Agent did not confirm transport readiness: %v\n%s", err, agent.failureLog())
	}
	master.process.stop()

	agentEnv["NRE_AGENT_CONTROL_CA_SHA256"] = statusForActiveControlRoot(t, agentData, 2)
	agentEnv["NRE_CONTROL_TRANSPORT_MODE"] = "strict"
	controlEnv["NRE_CONTROL_TRANSPORT_MODE"] = "strict"
	master = h.startControlWithOverrides(controlData, controlEnv)
	h.waitForPKI(master)
	if h.agentControlStatus(master).Agents[joined.AgentID].StrictReady {
		t.Fatal("strict restart reported readiness before the Agent completed a new handshake")
	}
	before := h.agentLastSeen(master, joined.AgentID)
	agent = h.startRemoteAgentWithOverrides(master, joined.AgentID, joined.AgentToken, agentData, agentEnv)
	h.waitForRemoteHeartbeatAfter(master, joined.AgentID, before, agent)
	if !h.agentControlStatus(master).Agents[joined.AgentID].StrictReady {
		t.Fatal("current strict certificate and fresh handshake were not ready")
	}
	active := waitForCompleteActiveCredential(t, ctx, agentData, nil)
	if active.CertificateID != upgraded.CertificateID {
		t.Fatal("enabling strict mode unexpectedly changed the persisted client identity")
	}
	activeClientCert := loadActiveAgentCertificate(t, agentData)
	strictTrust := controlTrustRoots(t, persistedControlSnapshot(t, agentData))
	strict := newControlTransportClient(strictTrust, &activeClientCert, []tls.CurveID{tls.X25519MLKEM768})
	state = checkControlTransport(t, ctx, strict, endpoint+"/panel-api/agents/task-stream", joined.AgentToken, http.StatusOK)
	if state.Version != tls.VersionTLS13 || state.CurveID != tls.X25519MLKEM768 || state.DidResume ||
		state.PeerCertificates[0].SignatureAlgorithm != x509.MLDSA65 || len(state.VerifiedChains) == 0 {
		t.Fatalf("strict handshake state has version %#x, group %v, resumed %v, signature %v",
			state.Version, state.CurveID, state.DidResume, state.PeerCertificates[0].SignatureAlgorithm)
	}
	t.Logf("strict TLS version %#x, group %v, server signature %v, client signature %v, resumed %v",
		state.Version, state.CurveID, state.PeerCertificates[0].SignatureAlgorithm, activeClientCert.Leaf.SignatureAlgorithm, state.DidResume)
	strict.CloseIdleConnections()
	if next := checkControlTransport(t, ctx, strict, endpoint+"/api/agent-control/check", joined.AgentToken, http.StatusNoContent); next.DidResume {
		t.Fatal("strict Agent control unexpectedly resumed a connection")
	}
	checkControlTransport(t, ctx, newControlTransportClient(strictTrust, nil, nil), endpoint+"/api/agents/task-stream", joined.AgentToken, http.StatusUnauthorized)
	checkControlTransport(t, ctx, strict, endpoint+"/api/agent-control/check", "unrelated-token", http.StatusUnauthorized)
	classicCertificateClient := newControlTransportClient(strictTrust, nil, nil)
	classicCertificateClient.Transport.(*http.Transport).TLSClientConfig.GetClientCertificate = func(*tls.CertificateRequestInfo) (*tls.Certificate, error) {
		return &oldCert, nil
	}
	checkControlTransport(t, ctx, classicCertificateClient, endpoint+"/api/agent-control/check", joined.AgentToken, 0)
	checkControlTransport(t, ctx, newControlTransportClient(strictTrust, &activeClientCert, []tls.CurveID{tls.X25519}), endpoint+"/api/agent-control/check", joined.AgentToken, 0)
	for _, prefix := range []string{"/api", "/panel-api"} {
		for _, path := range []string{
			"/agents/register", "/agents/heartbeat", "/agents/task-session", "/agents/task-stream",
			"/agent-tasks/task/updates", "/agent-revisions/pull", "/agent-revisions/1/start", "/agent-revisions/1/report",
			"/agent-plugin-artifacts/artifact", "/agent-dataset-artifacts/artifact", "/agent-plugin-secrets/redeem",
		} {
			reply := h.mustJSON(http.MethodPost, master.baseURL+prefix+path, map[string]any{}, map[string]string{
				"X-Agent-Token": joined.AgentToken, "X-Forwarded-Proto": "https", "X-Forwarded-Client-Cert": "verified",
				"Connection": "Upgrade", "Upgrade": "websocket",
			})
			if reply.Status != http.StatusForbidden {
				t.Fatalf("legacy route %s%s returned %d, want 403", prefix, path, reply.Status)
			}
		}
	}
	other := h.enrollAgentControl(filepath.Join(h.tempRoot, "another-agent"), "", h.controlEnrollmentToken(master, ""), agentEnv)
	checkControlTransport(t, ctx, strict, endpoint+"/api/agent-control/check", other.AgentToken, http.StatusForbidden)

	agent.stop()
	identity := h.activeAgentPKIIdentity(master, joined.AgentID)
	revoke := h.invokeConfirmedPKIAction(master, "revoke", identity.ID, "/panel-api/pki/identities/"+url.PathEscape(identity.ID)+"/revoke")
	h.waitForPKIOperation(master, revoke.ID, func(op pkiOperationObservation) bool { return op.State == "succeeded" })
	if h.agentControlStatus(master).Agents[joined.AgentID].StrictReady {
		t.Fatal("strict readiness remained true after certificate revocation")
	}
	recovered := h.enrollAgentControl(agentData, joined.AgentID, h.controlEnrollmentToken(master, joined.AgentID), agentEnv)
	if recovered.AgentID != joined.AgentID || recovered.AgentToken == joined.AgentToken {
		t.Fatal("bound recovery did not retain the Agent ID and replace the revoked token")
	}
	checkControlTransport(t, ctx, strict, endpoint+"/api/agent-control/check", recovered.AgentToken, http.StatusForbidden)
	before = h.agentLastSeen(master, joined.AgentID)
	agent = h.startRemoteAgentWithOverrides(master, joined.AgentID, recovered.AgentToken, agentData, agentEnv)
	h.waitForRemoteHeartbeatAfter(master, joined.AgentID, before, agent)

	agent.stop()
	master.process.stop()
	controlEnv["NRE_CONTROL_TRANSPORT_MODE"] = "compat"
	downgrade := h.startControlWithOverrides(controlData, controlEnv)
	assertStrictRestartRejected(t, downgrade.process)
	agentEnv["NRE_CONTROL_TRANSPORT_MODE"] = "compat"
	assertStrictRestartRejected(t, h.startRemoteAgentWithOverrides(master, joined.AgentID, recovered.AgentToken, agentData, agentEnv))
}

func (h *testHarness) agentControlStatus(master controlInstance) agentControlStatus {
	h.t.Helper()
	reply := h.mustJSON(http.MethodGet, master.baseURL+"/panel-api/pki/agent-control", nil, map[string]string{"X-Panel-Token": h.panelToken})
	var status agentControlStatus
	if err := json.Unmarshal(reply.Body, &status); err != nil || reply.Status != http.StatusOK || status.CAFingerprint == "" {
		h.t.Fatalf("Agent control status returned %d: %v", reply.Status, err)
	}
	return status
}

type agentControlEnrollment struct {
	AgentID          string          `json:"agent_id"`
	AgentToken       string          `json:"agent_token"`
	TunnelCredential json.RawMessage `json:"tunnel_credential"`
	SecuritySnapshot json.RawMessage `json:"security_snapshot"`
}

func (h *testHarness) controlEnrollmentToken(master controlInstance, agentID string) string {
	h.t.Helper()
	scope := map[string]string{"scope": "new_agent"}
	if agentID != "" {
		scope["scope"], scope["bound_agent_id"] = "bound_reenrollment", agentID
	}
	reply := h.mustJSON(http.MethodPost, master.baseURL+"/panel-api/pki/enrollment-tokens", scope, map[string]string{"X-Panel-Token": h.panelToken})
	var result struct {
		EnrollmentToken struct {
			Token string `json:"token"`
		} `json:"enrollment_token"`
	}
	if err := json.Unmarshal(reply.Body, &result); err != nil || reply.Status != http.StatusCreated || result.EnrollmentToken.Token == "" {
		h.t.Fatalf("create enrollment token returned %d: %v", reply.Status, err)
	}
	return result.EnrollmentToken.Token
}

func (h *testHarness) runControlEnrollment(dataDir, agentID, token string, env map[string]string) ([]byte, error) {
	command := []string{"enroll-control"}
	if agentID != "" {
		command = append(command, "--reenroll")
	}
	cmd := exec.CommandContext(h.ctx, h.agentBin, command...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	payload, err := json.Marshal(map[string]string{"agent_id": agentID, "register_token": token, "name": "remote-e2e"})
	if err != nil {
		return nil, err
	}
	cmd.Stdin = bytes.NewReader(payload)
	overrides := map[string]string{"NRE_DATA_DIR": dataDir}
	for key, value := range env {
		overrides[key] = value
	}
	cmd.Env = mergedEnvironment(overrides)
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("enrollment process: %w: %s", err, sanitizeLog(stderr.String(), token))
	}
	return output, nil
}

func (h *testHarness) enrollAgentControl(dataDir, agentID, token string, env map[string]string) agentControlEnrollment {
	h.t.Helper()
	output, err := h.runControlEnrollment(dataDir, agentID, token, env)
	if err != nil {
		h.t.Fatal(err)
	}
	var response struct {
		PKI agentControlEnrollment `json:"pki"`
	}
	if err := json.Unmarshal(output, &response); err != nil || response.PKI.AgentID == "" || response.PKI.AgentToken == "" {
		h.t.Fatalf("parse dedicated enrollment: %v", err)
	}
	stageRegistrationResponse(h.t, dataDir, response.PKI.AgentID, response.PKI.TunnelCredential, response.PKI.SecuritySnapshot)
	return response.PKI
}

func persistedControlSnapshot(t *testing.T, dataDir string) []byte {
	t.Helper()
	root := filepath.Join(dataDir, "pki", "security")
	pointerRaw, err := os.ReadFile(filepath.Join(root, "active.json"))
	if err != nil {
		t.Fatal(err)
	}
	var pointer securityPointerObservation
	if err := json.Unmarshal(pointerRaw, &pointer); err != nil || pointer.File == "" || filepath.Base(pointer.File) != pointer.File {
		t.Fatalf("parse installed security pointer: %v", err)
	}
	encoded, err := os.ReadFile(filepath.Join(root, "snapshots", pointer.File))
	if err != nil {
		t.Fatal(err)
	}
	var state struct {
		Snapshot json.RawMessage `json:"snapshot"`
	}
	if err := json.Unmarshal(encoded, &state); err != nil || len(state.Snapshot) == 0 {
		t.Fatalf("parse persisted security snapshot: %v", err)
	}
	return state.Snapshot
}

func statusForActiveControlRoot(t *testing.T, dataDir string, generation int64) string {
	t.Helper()
	var snapshot modernSecuritySnapshotWire
	if err := json.Unmarshal(persistedControlSnapshot(t, dataDir), &snapshot); err != nil {
		t.Fatal(err)
	}
	for _, root := range snapshot.TrustRoots {
		if root.Generation == generation && root.Status == "active" {
			return root.FingerprintSHA256
		}
	}
	t.Fatalf("no active authority for generation %d", generation)
	return ""
}

func controlTrustRoots(t *testing.T, snapshotJSON []byte) *x509.CertPool {
	t.Helper()
	var snapshot modernSecuritySnapshotWire
	if err := json.Unmarshal(snapshotJSON, &snapshot); err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	for _, root := range snapshot.TrustRoots {
		if !roots.AppendCertsFromPEM([]byte(root.CertificatePEM)) {
			t.Fatalf("load root certificate for generation %d", root.Generation)
		}
	}
	return roots
}

func newControlTransportClient(roots *x509.CertPool, certificate *tls.Certificate, groups []tls.CurveID) *http.Client {
	config := &tls.Config{
		RootCAs: roots, CurvePreferences: groups, MinVersion: tls.VersionTLS12,
		ClientSessionCache: tls.NewLRUClientSessionCache(4),
	}
	if certificate != nil {
		config.Certificates = []tls.Certificate{*certificate}
	}
	return &http.Client{Transport: &http.Transport{TLSClientConfig: config, ForceAttemptHTTP2: true}, Timeout: 10 * time.Second}
}

func checkControlTransport(t *testing.T, ctx context.Context, client *http.Client, endpoint, token string, status int) *tls.ConnectionState {
	t.Helper()
	method := http.MethodGet
	if strings.HasSuffix(endpoint, "/task-stream") {
		method = http.MethodHead
	}
	request, err := http.NewRequestWithContext(ctx, method, endpoint, nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("X-Agent-Token", token)
	response, err := client.Do(request)
	if response != nil {
		defer response.Body.Close()
	}
	if status == 0 && err != nil {
		return nil
	}
	if err != nil {
		t.Fatalf("Agent control TLS request failed: %v", err)
	}
	if response.StatusCode != status || response.TLS == nil {
		t.Fatalf("TLS response status = %d, expected %d", response.StatusCode, status)
	}
	return response.TLS
}

func assertStrictRestartRejected(t *testing.T, process *childProcess) {
	t.Helper()
	select {
	case err := <-process.done:
		process.once.Do(func() {})
		if err == nil || !strings.Contains(process.failureLog(), "persisted control transport policy requires strict mode") {
			t.Fatalf("restart did not fail closed: %v\n%s", err, process.failureLog())
		}
	case <-time.After(processTimeout):
		t.Fatal("process accepted a weakened mode after strict startup")
	}
}
