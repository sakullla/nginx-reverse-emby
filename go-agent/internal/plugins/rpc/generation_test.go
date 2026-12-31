//go:build !integration

package rpc

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/module"
	pluginprocess "github.com/sakullla/nginx-reverse-emby/go-agent/internal/plugins/process"
	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

type generationLifecycleClient struct {
	mu                                sync.Mutex
	handshakes, prepares, activations int
	stops                             int
}

type generationTestSandbox struct{}

type generationLogFenceRetirer struct {
	identities []pluginprocess.RuntimeLogIdentity
	intents    map[string][]pluginprocess.RuntimeLogIdentity
	drained    []string
}

func (r *generationLogFenceRetirer) StagePluginRuntimeLogRetirementIntent(id string, _ int64, identities []pluginprocess.RuntimeLogIdentity) error {
	if r.intents == nil {
		r.intents = make(map[string][]pluginprocess.RuntimeLogIdentity)
	}
	r.intents[id] = append([]pluginprocess.RuntimeLogIdentity(nil), identities...)
	return nil
}

func (r *generationLogFenceRetirer) MarkPluginRuntimeLogRetirementIntentDrained(id string) error {
	if _, ok := r.intents[id]; !ok {
		return fmt.Errorf("drained unknown retirement intent %q", id)
	}
	r.drained = append(r.drained, id)
	return nil
}

func (r *generationLogFenceRetirer) CompletePluginRuntimeLogRetirementIntent(id string) error {
	r.identities = append(r.identities, r.intents[id]...)
	delete(r.intents, id)
	return nil
}

func (r *generationLogFenceRetirer) AbortPluginRuntimeLogRetirementIntent(id string) error {
	delete(r.intents, id)
	return nil
}

func (generationTestSandbox) Available() bool { return true }

func (generationTestSandbox) Provider() string { return "generation-test" }

func (generationTestSandbox) Validate(pluginprocess.Security) error { return nil }

func (generationTestSandbox) Configure(*exec.Cmd, pluginprocess.Security) (func() error, func() error, func(int) error, error) {
	return nil, nil, nil, nil
}

func (c *generationLifecycleClient) Handshake(_ context.Context, request pluginsdk.RPCHandshakeRequest) (pluginsdk.RPCHandshakeResponse, error) {
	c.mu.Lock()
	c.handshakes++
	c.mu.Unlock()
	return pluginsdk.RPCHandshakeResponse{ABI: pluginsdk.RPCABIV1, Capabilities: append([]string(nil), request.GrantedScopes...), Features: append([]string(nil), request.RequiredFeatures...)}, nil
}

func (c *generationLifecycleClient) Prepare(context.Context, pluginsdk.LifecycleRequest) (pluginsdk.LifecycleResponse, error) {
	c.mu.Lock()
	c.prepares++
	c.mu.Unlock()
	return readyLifecycleResponse(), nil
}

func (c *generationLifecycleClient) Activate(context.Context, pluginsdk.LifecycleRequest) (pluginsdk.LifecycleResponse, error) {
	c.mu.Lock()
	c.activations++
	c.mu.Unlock()
	return readyLifecycleResponse(), nil
}

func (c *generationLifecycleClient) Stop(context.Context, pluginsdk.LifecycleRequest) (pluginsdk.LifecycleResponse, error) {
	c.mu.Lock()
	c.stops++
	c.mu.Unlock()
	return readyLifecycleResponse(), nil
}

func readyLifecycleResponse() pluginsdk.LifecycleResponse {
	return pluginsdk.LifecycleResponse{Success: &pluginsdk.LifecycleSuccess{Ready: true}}
}

func (c *generationLifecycleClient) counts() (int, int, int, int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.handshakes, c.prepares, c.activations, c.stops
}

func TestRPCGenerationReplacementAndRemovalRetireOldOnlyAfterDrain(t *testing.T) {
	t.Parallel()
	for _, replacement := range []bool{false, true} {
		name := "removal"
		if replacement {
			name = "replacement"
		}
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			oldGeneration := rpcPluginGenerationForTest(t, root, 15, "operation-15")
			client := &generationLifecycleClient{}
			host, err := NewHost(pluginprocess.Installer{RuntimeRoot: filepath.Join(root, "runtime")}, pluginprocess.NewSupervisor(hostRunner{}, generationTestSandbox{}, io.Discard), func(context.Context, DialConfig) (LifecycleClient, io.Closer, error) {
				return client, hostCloser{}, nil
			})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = host.Close(context.Background()) })
			retirer := &generationLogFenceRetirer{}
			moduleUnderTest := NewGenerationModule(host)
			moduleUnderTest.SetRuntimeLogFenceRetirer(retirer)
			oldSnapshot := model.Snapshot{Revision: 15, PluginGenerations: []model.PluginGeneration{oldGeneration}}
			old := preparePublishRPCGeneration(t, moduleUnderTest, model.Snapshot{}, oldSnapshot)
			nextSnapshot := model.Snapshot{Revision: 16, PluginGenerations: []model.PluginGeneration{}}
			if replacement {
				newGeneration := rpcPluginGenerationForTest(t, root, 16, "operation-16")
				nextSnapshot.PluginGenerations = []model.PluginGeneration{newGeneration}
			}
			next := preparePublishRPCGeneration(t, moduleUnderTest, oldSnapshot, nextSnapshot)
			expected := 1
			if replacement {
				expected++
			}
			if handshakes, prepares, activations, stops := client.counts(); handshakes != expected || prepares != expected || activations != expected || stops != 0 {
				t.Fatalf("before drain: handshakes=%d prepares=%d activations=%d stops=%d", handshakes, prepares, activations, stops)
			}
			if len(retirer.identities) != 0 {
				t.Fatalf("old fence retired before drain: %+v", retirer.identities)
			}
			if err := old.Destroy(t.Context()); err != nil {
				t.Fatal(err)
			}
			if _, _, _, stops := client.counts(); stops != 1 {
				t.Fatalf("stopped %d generations on old generation drain, want 1", stops)
			}
			if len(retirer.drained) != 1 || len(retirer.identities) != 0 {
				t.Fatalf("post-drain state = drained:%v completed:%+v", retirer.drained, retirer.identities)
			}
			if err := retirer.CompletePluginRuntimeLogRetirementIntent(retirer.drained[0]); err != nil {
				t.Fatal(err)
			}
			if len(retirer.identities) != 1 || retirer.identities[0] != runtimeLogIdentityFromGeneration(oldGeneration) {
				t.Fatalf("post-cutover retirement = %+v", retirer.identities)
			}
			if err := next.Destroy(t.Context()); err != nil {
				t.Fatal(err)
			}
			if len(retirer.identities) != 1 {
				t.Fatalf("active/new fence was retired: %+v", retirer.identities)
			}
		})
	}
}

func rpcPluginGenerationForTest(t *testing.T, root string, revision int64, operationID string) model.PluginGeneration {
	t.Helper()
	payload := []byte("rpc generation executable")
	cachePath := filepath.Join(root, "cache-"+operationID)
	if err := os.WriteFile(cachePath, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(payload)
	return model.PluginGeneration{
		ID: "generation-" + operationID, InstanceID: "instance", OperationID: operationID, Revision: revision,
		PluginID: "example.rpc", PluginVersion: "1.0.0", PackageDigest: strings.Repeat("a", 64),
		Runtime: model.PluginRuntimeDescriptor{Kind: model.PluginRuntimeRPCService, ABI: model.PluginRPCABIV1, HostScope: "agent", Entry: "artifacts/plugin"},
		Artifact: model.PluginArtifactDescriptor{ArtifactID: "artifact-" + operationID, PackageIdentity: "example.rpc@1.0.0", RelativePath: "artifacts/plugin",
			SHA256: hex.EncodeToString(digest[:]), SizeBytes: int64(len(payload)), Mode: "executable", GOOS: runtime.GOOS, GOARCH: runtime.GOARCH,
			SignatureVerified: true, SignerKeyID: "release-key", SignerFingerprint: strings.Repeat("b", 64), LocalPath: cachePath},
		ExtensionPoints: []string{"http.request"}, ConfigVersion: 1, Config: json.RawMessage(`{}`),
		Grants:         []model.PluginGrantProjection{{Name: "agent.read"}},
		ResourceBudget: model.PluginResourceBudget{TimeoutMS: 1000, MemoryBytes: 1 << 20, Concurrency: 2, InputBytes: 4096, OutputBytes: 4096, CPUMillis: 100, Restarts: 1},
		Target:         model.PluginTargetBinding{Kind: "agent", ID: "edge", ResourceGroupID: "default", Version: 1},
		FailurePolicy:  model.PluginFailurePolicy{OnError: "degraded", OnBudget: "fail-closed", Restart: "on-failure", CoreFallback: "preserve"},
	}
}

func preparePublishRPCGeneration(t *testing.T, moduleUnderTest *GenerationModule, previous, next model.Snapshot) *generationTransaction {
	t.Helper()
	prepared, err := moduleUnderTest.Prepare(t.Context(), module.ApplyRequest{Previous: previous, Next: next})
	if err != nil {
		t.Fatal(err)
	}
	transaction := prepared.(*generationTransaction)
	if err := transaction.Ready(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := transaction.PrepareGenerationPublication(t.Context()); err != nil {
		t.Fatal(err)
	}
	transaction.FinalizeGenerationPublication()
	return transaction
}
