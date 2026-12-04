package pluginhost

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/pkicrypto"
	sdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

func TestIntegrationControlPlaneStrictRPCActivation(t *testing.T) {
	if testing.Short() {
		t.Skip("requires real plugin processes and TCP mTLS")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	// Windows AF_UNIX limits the full path length of the private host socket.
	root, err := os.MkdirTemp("", "n-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	binary, err := os.ReadFile(executable)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(binary)
	cache := filepath.Join(root, "fixture.bin")
	if err := os.WriteFile(cache, binary, 0600); err != nil {
		t.Fatal(err)
	}
	reservation, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := reservation.Addr().String()
	_ = reservation.Close()
	launcher := &strictRPCFixtureLauncher{}
	host, err := New(filepath.Join(root, "r"), launcher, GRPCDialer{}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	host.authorize = func(Candidate) error { return nil }
	host.SetHostResourceDispatcher(strictRPCFixtureDispatcher{})
	t.Cleanup(func() { _ = host.Close(context.Background()) })
	policy, err := pkicrypto.NewTransportPolicy(root, pkicrypto.TransportCompat, true)
	if err != nil {
		t.Fatal(err)
	}
	host.SetTransportPolicy(policy)
	var redeemed atomic.Int32
	candidate := Candidate{InstanceID: "p", Identity: Identity{PluginID: "transport-test", Version: "1.0.0",
		PackageDigest: strings.Repeat("a", 64), Generation: "g"}, Restart: "never",
		Artifact: Artifact{CachePath: cache, SHA256: hex.EncodeToString(digest[:]), GOOS: runtime.GOOS, GOARCH: runtime.GOARCH},
		Args:     []string{"-test.run=^TestIntegrationControlPlaneStrictRPCChild$"}, GracePeriod: time.Second,
		Endpoint:    Endpoint{Network: "tcp", Address: address},
		Environment: []string{"FIXTURE_PRODUCTION_TOKEN=fixture-production-secret"},
		ResolveConfigAndSecrets: func(context.Context, string) ([]byte, []string, error) {
			redeemed.Add(1)
			return []byte(`{}`), []string{"fixture-production-secret"}, nil
		},
	}
	old, err := host.Activate(ctx, candidate)
	if err != nil {
		t.Fatal(err)
	}
	checkReadiness := func() []StrictRPCReadiness {
		t.Helper()
		reports, err := host.StrictRPCReadiness(ctx, "runtime-generation", 1)
		if err != nil || len(reports) != 1 || reports[0].Blocker != "" || reports[0].TLSGroup == "" || !host.ValidateStrictRPCReadiness(reports) {
			t.Fatalf("control-plane TCP RPC readiness = %+v, %v", reports, err)
		}
		return reports
	}
	first := checkReadiness()
	if first[0].ProbeAttemptID == first[0].ActiveAttemptID || checkReadiness()[0].ProbeAttemptID != first[0].ProbeAttemptID {
		t.Fatalf("strict readiness did not cache the isolated live probe: %+v", first)
	}
	if redeemed.Load() != 1 || launcher.probes.Load() != 1 {
		t.Fatalf("probe did not isolate production inputs and resources: %d redemptions, %d probes", redeemed.Load(), launcher.probes.Load())
	}
	entries, err := os.ReadDir(host.runtimeRoot)
	if err != nil || len(entries) != 1 {
		t.Fatalf("probe left a private runtime directory behind: %+v, %v", entries, err)
	}
	var allowCleanup atomic.Bool
	t.Cleanup(func() { allowCleanup.Store(true) })
	cleanup := old.securityCleanup
	old.securityCleanup = func() error {
		if !allowCleanup.Load() {
			return errors.New("fixture retirement cleanup is blocked")
		}
		return cleanup()
	}
	if err := policy.PromoteStrict(); err != nil {
		t.Fatal(err)
	}
	if _, err := old.client.Handshake(ctx, sdk.RPCHandshakeRequest{}); err == nil || !strings.Contains(err.Error(), "retired the compatibility RPC connection") {
		t.Fatalf("an already connected compatibility client escaped the live floor: %v", err)
	}
	if _, _, err := (GRPCDialer{}).Dial(ctx, old.candidate.Endpoint, 0); err == nil || !strings.Contains(err.Error(), "retired the compatibility RPC connection") {
		t.Fatalf("compatibility re-dial escaped the live floor: %v", err)
	}
	if err := host.ActivateStrictRPC(ctx); err == nil || !strings.Contains(err.Error(), "still retiring") {
		t.Fatalf("strict activation hid incomplete retirement: %v", err)
	}
	if _, err := host.StrictRPCReadiness(ctx, "runtime-generation", 1); err == nil || !strings.Contains(err.Error(), "still retiring") {
		t.Fatalf("strict readiness hid incomplete retirement: %v", err)
	}
	allowCleanup.Store(true)
	if err := host.ActivateStrictRPC(ctx); err != nil {
		t.Fatal(err)
	}
	if host.ValidateStrictRPCReadiness(first) {
		t.Fatal("old attempt remained eligible to commit after replacement")
	}
	proof := checkReadiness()[0]
	if proof.ActiveAttemptID == old.attemptID || proof.ActiveAttemptID != proof.ProbeAttemptID {
		t.Fatalf("activation did not authenticate its actual published RPC attempt: %+v", proof)
	}
	select {
	case <-old.done:
	case <-ctx.Done():
		t.Fatal("old control-plane plugin process did not retire")
	}
	active, exists := host.Active(candidate.InstanceID)
	if !exists || active == old {
		t.Fatal("strict attempt is not active")
	}
	active.mu.Lock()
	expired := *active.tlsProof
	expired.expires = time.Now().Add(-time.Minute)
	active.tlsProof = &expired
	active.mu.Unlock()
	delete(host.strictProofs, candidate.InstanceID)
	renewed := checkReadiness()[0]
	if renewed.ActiveAttemptID != proof.ActiveAttemptID || renewed.ProbeAttemptID != proof.ActiveAttemptID ||
		renewed.CertificateSHA256 != proof.CertificateSHA256 || !renewed.ObservedAt.After(proof.ObservedAt) {
		t.Fatalf("strict readiness did not renew the actual active TLS attempt: %+v, prior %+v", renewed, proof)
	}
}

type strictRPCFixtureLauncher struct{ probes atomic.Int32 }

func (l *strictRPCFixtureLauncher) Start(ctx context.Context, executable string, args, environment []string, output io.Writer, candidate Candidate) (Process, error) {
	if strings.HasPrefix(filepath.Base(filepath.Dir(executable)), ".probe-") {
		l.probes.Add(1)
		if len(environment) != 0 || len(candidate.Config) != 0 || len(candidate.LogSecrets) != 0 || candidate.ResolveConfigAndSecrets != nil {
			return nil, errors.New("strict probe received production configuration or secrets")
		}
		transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", candidate.hostEndpoint.Address)
		}}
		defer transport.CloseIdleConnections()
		request, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://probe"+sdk.PluginHostCallPath, strings.NewReader(`{"operation":"plugin.call"}`))
		if err != nil {
			return nil, err
		}
		request.Header.Set(sdk.HeaderPluginHostCredential, candidate.hostEndpoint.Cookie)
		response, err := (&http.Client{Transport: transport}).Do(request)
		if err != nil {
			return nil, err
		}
		response.Body.Close()
		if response.StatusCode != http.StatusServiceUnavailable {
			return nil, fmt.Errorf("probe was allowed to dispatch production resources: HTTP %d", response.StatusCode)
		}
	}
	process := exec.CommandContext(ctx, executable, args...)
	process.Env = append(append(os.Environ(), environment...), candidate.attemptEnvironment...)
	process.Stdout, process.Stderr = output, output
	if err := process.Start(); err != nil {
		return nil, err
	}
	return strictRPCFixtureProcess{process}, nil
}

type strictRPCFixtureDispatcher struct{}

func (strictRPCFixtureDispatcher) DispatchPluginHostResource(context.Context, Candidate, sdk.HostRuntimeCall) sdk.HostRuntimeResponse {
	return sdk.HostRuntimeResponse{Payload: json.RawMessage(`{}`)}
}

type strictRPCFixtureProcess struct{ *exec.Cmd }

func (p strictRPCFixtureProcess) PID() int                 { return p.Process.Pid }
func (p strictRPCFixtureProcess) Signal(s os.Signal) error { return p.Process.Signal(s) }
func (p strictRPCFixtureProcess) Kill() error              { return p.Process.Kill() }

func TestIntegrationControlPlaneStrictRPCChild(t *testing.T) {
	if os.Getenv(sdk.EnvPluginEndpoint) == "" {
		t.Skip("run by the control-plane host integration test")
	}
	if err := sdk.ServeRPCPlugin(context.Background(), strictRPCFixtureLifecycle{}); err != nil {
		t.Fatal(err)
	}
}

type strictRPCFixtureLifecycle struct{}

func (strictRPCFixtureLifecycle) Handshake(_ context.Context, request sdk.RPCHandshakeRequest) (sdk.RPCHandshakeResponse, error) {
	return sdk.RPCHandshakeResponse{ABI: sdk.RPCABIV1, Features: request.RequiredFeatures}, nil
}

func (strictRPCFixtureLifecycle) Prepare(context.Context, sdk.LifecycleRequest) sdk.LifecycleResponse {
	return sdk.LifecycleResponse{Success: &sdk.LifecycleSuccess{Ready: true}}
}

func (strictRPCFixtureLifecycle) Activate(context.Context, sdk.LifecycleRequest) sdk.LifecycleResponse {
	return sdk.LifecycleResponse{Success: &sdk.LifecycleSuccess{Ready: true}}
}

func (strictRPCFixtureLifecycle) Stop(context.Context, sdk.LifecycleRequest) sdk.LifecycleResponse {
	return sdk.LifecycleResponse{Success: &sdk.LifecycleSuccess{Ready: true}}
}
