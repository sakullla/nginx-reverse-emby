//go:build !integration

package rpc

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/plugins/dockerproxy"
	pluginprocess "github.com/sakullla/nginx-reverse-emby/go-agent/internal/plugins/process"
	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/pkicrypto"
	sdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

func TestIntegrationAgentStrictRPCActivation(t *testing.T) {
	if testing.Short() {
		t.Skip("requires real plugin processes and TCP mTLS")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	root := t.TempDir()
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
	packageDigest := strings.Repeat("a", 64)
	requirement, err := pluginprocess.NewSandboxRequirement(pluginprocess.SandboxRequirementProjection{
		PackageDigest: packageDigest,
		ResourceBudget: pluginprocess.ManifestResourceBudget{TimeoutMS: 5000, MemoryBytes: 256 << 20, Concurrency: 1,
			InputBytes: 4096, OutputBytes: 4096, CPUMillis: 1000},
	})
	if err != nil {
		t.Fatal(err)
	}
	reservation, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := reservation.Addr().String()
	_ = reservation.Close()
	runner := &strictRPCFixtureRunner{}
	host, err := NewHost(pluginprocess.Installer{RuntimeRoot: filepath.Join(root, "runtime")},
		pluginprocess.NewSupervisor(runner, hostTestSandbox{}, io.Discard), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = host.Close(context.Background()) })
	policy, err := pkicrypto.NewTransportPolicy(root, pkicrypto.TransportCompat, true)
	if err != nil {
		t.Fatal(err)
	}
	host.SetTransportPolicy(policy)
	candidate := HostCandidate{InstanceID: "fixture", PluginID: "transport-test", PluginVersion: "1.0.0", Generation: "generation",
		PackageDigest: packageDigest, Requirement: requirement, Restart: "never",
		Artifact: pluginprocess.Artifact{CachePath: cache, SHA256: hex.EncodeToString(digest[:]), GOOS: runtime.GOOS, GOARCH: runtime.GOARCH},
		Process:  pluginprocess.InstanceSpec{Args: []string{"-test.run=^TestIntegrationAgentStrictRPCChild$"}, GracePeriod: time.Second},
		Dial:     DialConfig{Network: "tcp", Address: address},
	}
	instance, err := host.Activate(ctx, candidate)
	if err != nil {
		t.Fatal(err)
	}
	original := instance.attempt
	checkReadiness := func(revision int64) StrictRPCReadiness {
		t.Helper()
		reports, err := host.StrictRPCReadiness(ctx, "generation", revision)
		if err != nil || len(reports) != 1 || reports[0].Blocker != "" || reports[0].TLSGroup == "" || reports[0].AuthoritySHA256 == "" {
			t.Fatalf("Agent TCP RPC readiness = %+v, %v", reports, err)
		}
		return reports[0]
	}
	first := checkReadiness(1)
	if first.ActiveAttemptID != original.id || first.ProbeAttemptID == first.ActiveAttemptID || checkReadiness(1).ProbeAttemptID != first.ProbeAttemptID {
		t.Fatalf("strict readiness did not cache the isolated live probe: %+v", first)
	}
	if fresh := checkReadiness(2); fresh.ProbeAttemptID == first.ProbeAttemptID {
		t.Fatal("a changed security revision reused a previous proof")
	}
	isolatedCandidate := instance.candidate
	isolatedCandidate.Process.Environment = []string{"FIXTURE_PRODUCTION_TOKEN=production-fixture-value"}
	isolatedCandidate.Process.GeneratedEnvironment = []string{"NRE_PLUGIN_PRODUCTION_RESOURCE=production-fixture-value"}
	isolatedCandidate.Process.Security.DirectoryBindings = []pluginprocess.DirectoryBinding{{HostPath: root, GuestPath: root}}
	isolatedCandidate.Process.Security.AllowProcessExec = true
	isolatedCandidate.Grants = []model.PluginGrantProjection{{Name: dockerproxy.RequiredGrant, ResourceKind: dockerproxy.RequiredResourceKind, ResourceID: dockerproxy.RequiredResourceID}}
	isolated, err := host.startStrictRPCReplacement(ctx, isolatedCandidate, true)
	if err != nil {
		t.Fatal(err)
	}
	if isolated.proof == nil || runner.probes.Load() < 3 {
		t.Fatal("the isolated staged artifact did not perform a real TLS and ABI handshake")
	}
	if err := host.retireStrictRPCAttempt(instance, isolated); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(host.installer.RuntimeRoot)
	if err != nil || len(entries) != 1 {
		t.Fatalf("probe left a private runtime directory behind: %+v, %v", entries, err)
	}
	var allowCleanup atomic.Bool
	t.Cleanup(func() { allowCleanup.Store(true) })
	cleanup := original.cleanup
	original.cleanup = func() error {
		if !allowCleanup.Load() {
			return errors.New("fixture retirement cleanup is blocked")
		}
		return cleanup()
	}
	if err := policy.PromoteStrict(); err != nil {
		t.Fatal(err)
	}
	if _, err := original.client.Handshake(ctx, sdk.RPCHandshakeRequest{}); err == nil || !strings.Contains(err.Error(), "retired the compatibility RPC connection") {
		t.Fatalf("an already connected compatibility client escaped the live floor: %v", err)
	}
	if _, _, err := Dial(ctx, original.dialConfig); err == nil || !strings.Contains(err.Error(), "retired the compatibility RPC connection") {
		t.Fatalf("compatibility re-dial escaped the live floor: %v", err)
	}
	if err := host.ActivateStrictRPC(ctx); err == nil || !strings.Contains(err.Error(), "still retiring") {
		t.Fatalf("strict activation hid incomplete retirement: %v", err)
	}
	if _, err := host.StrictRPCReadiness(ctx, "generation", 2); err == nil || !strings.Contains(err.Error(), "still retiring") {
		t.Fatalf("strict readiness hid incomplete retirement: %v", err)
	}
	allowCleanup.Store(true)
	if err := host.ActivateStrictRPC(ctx); err != nil {
		t.Fatal(err)
	}
	active, ok := host.Active(candidate.InstanceID)
	if !ok || active != instance || !attemptTerminal(original) {
		t.Fatal("strict activation did not preserve the runtime owner and terminate the compatibility attempt")
	}
	strict := checkReadiness(2)
	if strict.ActiveAttemptID == first.ActiveAttemptID || strict.ActiveAttemptID != strict.ProbeAttemptID {
		t.Fatalf("activation did not authenticate its actual published RPC attempt: %+v", strict)
	}
	instance.mu.Lock()
	current := instance.attempt
	expired := *current.proof
	expired.expires = time.Now().Add(-time.Minute)
	current.proof = &expired
	instance.mu.Unlock()
	delete(host.strictProofs, candidate.InstanceID)
	renewed := checkReadiness(2)
	if renewed.ActiveAttemptID != strict.ActiveAttemptID || renewed.ProbeAttemptID != strict.ActiveAttemptID ||
		renewed.CertificateSHA256 != strict.CertificateSHA256 || !renewed.ObservedAt.After(strict.ObservedAt) {
		t.Fatalf("strict readiness did not renew the actual active TLS attempt: %+v, prior %+v", renewed, strict)
	}
}

type strictRPCFixtureRunner struct{ probes atomic.Int32 }

func (r *strictRPCFixtureRunner) Start(ctx context.Context, spec pluginprocess.InstanceSpec, sandbox pluginprocess.Sandbox, output io.Writer) (pluginprocess.ManagedProcess, func() error, error) {
	if strings.Contains(spec.Executable, ".rpc-probe-") {
		r.probes.Add(1)
		if len(spec.Environment) != 0 || len(spec.Security.DirectoryBindings) != 0 || spec.Security.AllowProcessExec || spec.RuntimeLogIdentity.InstanceID != "" {
			return nil, nil, errors.New("probe inherited production environment, mounts, execution or logs")
		}
		for _, env := range spec.GeneratedEnvironment {
			if strings.Contains(env, "production-fixture-value") || strings.Contains(env, dockerproxy.EndpointEnv) || strings.HasPrefix(env, sdk.EnvPluginHostEndpoint+"=") {
				return nil, nil, errors.New("probe inherited a production resource endpoint")
			}
		}
	}
	return (pluginprocess.ExecRunner{}).Start(ctx, spec, sandbox, output)
}

func TestIntegrationAgentStrictRPCChild(t *testing.T) {
	if os.Getenv(sdk.EnvPluginEndpoint) == "" {
		t.Skip("run by the Agent host integration test")
	}
	if err := sdk.ServeRPCPlugin(context.Background(), strictRPCTestLifecycle{}); err != nil {
		t.Fatal(err)
	}
}

type strictRPCTestLifecycle struct{}

func (strictRPCTestLifecycle) Handshake(_ context.Context, request sdk.RPCHandshakeRequest) (sdk.RPCHandshakeResponse, error) {
	return sdk.RPCHandshakeResponse{ABI: sdk.RPCABIV1, Features: request.RequiredFeatures}, nil
}

func (strictRPCTestLifecycle) Prepare(context.Context, sdk.LifecycleRequest) sdk.LifecycleResponse {
	return sdk.LifecycleResponse{Success: &sdk.LifecycleSuccess{Ready: true}}
}

func (strictRPCTestLifecycle) Activate(context.Context, sdk.LifecycleRequest) sdk.LifecycleResponse {
	return sdk.LifecycleResponse{Success: &sdk.LifecycleSuccess{Ready: true}}
}

func (strictRPCTestLifecycle) Stop(context.Context, sdk.LifecycleRequest) sdk.LifecycleResponse {
	return sdk.LifecycleResponse{Success: &sdk.LifecycleSuccess{Ready: true}}
}
