package pluginhost

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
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
	root, err := os.MkdirTemp("", "nre-")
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
	host, err := New(filepath.Join(root, "r"), strictRPCFixtureLauncher{}, GRPCDialer{}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	host.authorize = func(Candidate) error { return nil }
	t.Cleanup(func() { _ = host.Close(context.Background()) })
	policy, err := pkicrypto.NewTransportPolicy(root, pkicrypto.TransportCompat, true)
	if err != nil {
		t.Fatal(err)
	}
	host.SetTransportPolicy(policy)
	candidate := Candidate{InstanceID: "p", Identity: Identity{PluginID: "transport-test", Version: "1.0.0",
		PackageDigest: strings.Repeat("a", 64), Generation: "g"}, Restart: "never",
		Artifact: Artifact{CachePath: cache, SHA256: hex.EncodeToString(digest[:]), GOOS: runtime.GOOS, GOARCH: runtime.GOARCH},
		Args:     []string{"-test.run=^TestIntegrationControlPlaneStrictRPCChild$"}, GracePeriod: time.Second,
		Endpoint: Endpoint{Network: "tcp", Address: address},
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
	if err := policy.PromoteStrict(); err != nil {
		t.Fatal(err)
	}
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
}

type strictRPCFixtureLauncher struct{}

func (strictRPCFixtureLauncher) Start(ctx context.Context, executable string, args, environment []string, output io.Writer, candidate Candidate) (Process, error) {
	process := exec.CommandContext(ctx, executable, args...)
	process.Env = append(append(os.Environ(), environment...), candidate.attemptEnvironment...)
	process.Stdout, process.Stderr = output, output
	if err := process.Start(); err != nil {
		return nil, err
	}
	return strictRPCFixtureProcess{process}, nil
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
