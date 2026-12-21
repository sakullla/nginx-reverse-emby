package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/plugins"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

func TestValidatePluginTargetsWindowsProcessSandboxGating(t *testing.T) {
	store, err := storage.NewSQLiteStore(t.TempDir(), "local")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	ctx := context.Background()
	if err := store.SetLocalAgentBuild(ctx, "1.0.0", true); err != nil {
		t.Fatal(err)
	}
	for _, row := range []storage.AgentRow{
		{ID: "win-node", Name: "Win Node", Version: "1.0.0", Platform: "windows-amd64", CapabilitiesJSON: `["package_manifest_v1","service_snapshot_v2"]`},
		{ID: "linux-node", Name: "Linux Node", Version: "1.0.0", Platform: "linux-amd64", CapabilitiesJSON: `["package_manifest_v1","plugin_generation_v1","service_snapshot_v2"]`},
		{ID: "legacy-node", Name: "Legacy Node", Version: "1.0.0", Platform: "", CapabilitiesJSON: `["package_manifest_v1"]`},
	} {
		if err := store.SaveAgent(ctx, row); err != nil {
			t.Fatal(err)
		}
	}

	svc := NewPluginService(store, t.TempDir())

	agentRPCManifest := plugins.Manifest{
		ID:            "official.tunnel-rpc",
		Compatibility: plugins.Compatibility{Host: "*", Agent: "*"},
		Runtime: pluginsdk.Runtime{
			Kind:      pluginsdk.RuntimeRPCService,
			ABI:       pluginsdk.RPCABIV1,
			HostScope: pluginsdk.HostScopeAgent,
		},
	}
	controlPlaneRPCManifest := plugins.Manifest{
		ID:            "official.cp-rpc",
		Compatibility: plugins.Compatibility{Host: "*", Agent: "*"},
		Runtime: pluginsdk.Runtime{
			Kind:      pluginsdk.RuntimeRPCService,
			ABI:       pluginsdk.RPCABIV1,
			HostScope: pluginsdk.HostScopeControlPlane,
		},
	}
	wasmPolicyManifest := plugins.Manifest{
		ID:            "official.ip-policy",
		Compatibility: plugins.Compatibility{Host: "*", Agent: "*"},
		Runtime: pluginsdk.Runtime{
			Kind:       pluginsdk.RuntimeWASMPolicy,
			ABI:        pluginsdk.PolicyABIV1,
			HostScope:  pluginsdk.HostScopeAgent,
			PolicyKind: "ip",
		},
	}

	t.Run("linux control plane rejects rpc-service to Windows agent", func(t *testing.T) {
		svc.SetControlPlanePlatform("linux-amd64")
		err := svc.validatePluginTargets(ctx, agentRPCManifest, json.RawMessage(`["win-node"]`))
		if !errors.Is(err, ErrPluginTargetIneligible) || !strings.Contains(err.Error(), "Windows") {
			t.Fatalf("rpc-service targeting Windows agent err = %v, want ErrPluginTargetIneligible mentioning Windows", err)
		}
	})

	t.Run("linux control plane allows rpc-service to Linux and legacy v2 agents", func(t *testing.T) {
		svc.SetControlPlanePlatform("linux-amd64")
		if err := svc.validatePluginTargets(ctx, agentRPCManifest, json.RawMessage(`["linux-node","legacy-node"]`)); err != nil {
			t.Fatalf("rpc-service targeting linux/legacy agent failed: %v", err)
		}
		if err := svc.validatePluginTargets(ctx, controlPlaneRPCManifest, json.RawMessage(`["local"]`)); err != nil {
			t.Fatalf("control-plane rpc-service on linux control plane failed: %v", err)
		}
	})

	t.Run("windows control plane rejects control-plane and local agent rpc-service", func(t *testing.T) {
		svc.SetControlPlanePlatform("windows-amd64")
		if err := svc.validatePluginTargets(ctx, controlPlaneRPCManifest, json.RawMessage(`["local"]`)); !errors.Is(err, ErrPluginTargetIneligible) {
			t.Fatalf("control-plane rpc-service on windows control plane err = %v, want ErrPluginTargetIneligible", err)
		}
		if err := svc.validatePluginTargets(ctx, agentRPCManifest, json.RawMessage(`["local"]`)); !errors.Is(err, ErrPluginTargetIneligible) {
			t.Fatalf("agent rpc-service targeting windows local node err = %v, want ErrPluginTargetIneligible", err)
		}
	})

	t.Run("wasm-policy is allowed on Windows nodes and Windows control plane", func(t *testing.T) {
		svc.SetControlPlanePlatform("windows-amd64")
		if err := svc.validatePluginTargets(ctx, wasmPolicyManifest, json.RawMessage(`["win-node","local"]`)); err != nil {
			t.Fatalf("wasm-policy targeting windows nodes failed: %v", err)
		}
	})
}
