package model

import (
	"encoding/json"
	"strings"
	"testing"

	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

func TestPluginSnapshotAdmitsPublishedSDKRequiredFeatures(t *testing.T) {
	generation := PluginGeneration{
		ID: "provider-generation", InstanceID: "instance", OperationID: "operation", Revision: 7, PluginID: "plugin", PluginVersion: "1.0.0", PackageDigest: strings.Repeat("a", 64),
		Runtime:         PluginRuntimeDescriptor{Kind: PluginRuntimeRPCService, ABI: PluginRPCABIV1, HostScope: "agent", Entry: "artifacts/plugin"},
		Artifact:        PluginArtifactDescriptor{ArtifactID: "artifact", PackageIdentity: "plugin@1.0.0", RelativePath: "artifacts/plugin", SHA256: strings.Repeat("b", 64), SizeBytes: 1, Mode: "executable", GOOS: "linux", GOARCH: "amd64", SignatureVerified: true, SignerKeyID: "key", SignerFingerprint: strings.Repeat("c", 64)},
		ExtensionPoints: []string{"l4.accept"}, ConfigVersion: 1, Config: json.RawMessage(`{}`),
		ResourceBudget: PluginResourceBudget{TimeoutMS: 1000, MemoryBytes: 1 << 20, Concurrency: 2, InputBytes: 4096, OutputBytes: 4096, CPUMillis: 100},
		Target:         PluginTargetBinding{Kind: "agent", ID: "edge", ResourceGroupID: "default", Version: 1}, FailurePolicy: PluginFailurePolicy{OnError: "degraded", OnBudget: "fail-closed", Restart: "never", CoreFallback: "preserve"},
	}
	scopes := []string{string(pluginsdk.CapabilityDatasetQuery), string(pluginsdk.CapabilityDatasetResolve), pluginsdk.PermissionManagedNetworkListen, pluginsdk.PermissionManagedNetworkDial, pluginsdk.PermissionScopedSecretRead, pluginsdk.PermissionScopedSecretWrite}
	for _, scope := range scopes {
		generation.Grants = append(generation.Grants, PluginGrantProjection{Name: scope})
	}
	generation.Grants = append(generation.Grants, PluginGrantProjection{Name: pluginsdk.PermissionManagedNetworkListen, ResourceKind: "network-endpoint", ResourceID: "tcp://[::1]:8443"})
	generation.RequiredFeatures = pluginsdk.RequiredRPCFeaturesForExtensions(scopes, generation.ExtensionPoints)
	snapshot := Snapshot{Revision: 7, PluginGenerations: []PluginGeneration{generation}}
	if err := ValidatePluginGenerations(snapshot, false); err != nil {
		t.Fatalf("actual SDK-projected snapshot rejected: %v", err)
	}
	for _, features := range [][]string{{"rpc.unknown.v1"}, {" rpc.scoped-secrets.v1"}, {pluginsdk.RPCFeatureScopedSecretsV1, pluginsdk.RPCFeatureScopedSecretsV1}} {
		snapshot.PluginGenerations[0].RequiredFeatures = features
		if err := ValidatePluginGenerations(snapshot, false); err == nil {
			t.Fatalf("invalid features accepted: %q", features)
		}
	}
	snapshot.PluginGenerations[0].RequiredFeatures = nil
	if err := ValidatePluginGenerations(snapshot, false); err != nil {
		t.Fatalf("additive compatibility rejected legacy feature set: %v", err)
	}
}
