package pluginsdk

import (
	"slices"
	"strings"
	"testing"
)

func TestNegotiateRPCHandshakeRequiresMatchingIdentityGrantsAndFeatures(t *testing.T) {
	declaration := RPCPluginDeclaration{
		PluginID: "example-plugin", PluginVersion: "1.2.3",
		RequiredCapabilities: []string{"secret.use"},
	}
	request := RPCHandshakeRequest{
		ABI: RPCABIV1, PluginID: "example-plugin", PluginVersion: "1.2.3",
		PackageDigest: "package", ArtifactDigest: "artifact", Generation: "generation",
	}
	if _, err := NegotiateRPCHandshake(declaration, request); err == nil || !strings.Contains(err.Error(), "not granted") {
		t.Fatalf("missing grant error = %v", err)
	}
	request.GrantedScopes = []string{"secret.use", "dns.manage"}
	request.RequiredFeatures = []string{RPCFeatureDurableActionsV1}
	if _, err := NegotiateRPCHandshake(declaration, request); err == nil || !strings.Contains(err.Error(), "not acknowledged") {
		t.Fatalf("unsupported feature error = %v", err)
	}
	declaration.SupportedFeatures = []string{RPCFeatureDurableActionsV1}
	response, err := NegotiateRPCHandshake(declaration, request)
	if err != nil || response.ABI != RPCABIV1 ||
		!slices.Equal(response.Capabilities, declaration.RequiredCapabilities) ||
		!slices.Equal(response.Features, request.RequiredFeatures) {
		t.Fatalf("negotiated response = %+v, error = %v", response, err)
	}
	request.PluginID = "another-plugin"
	if _, err := NegotiateRPCHandshake(declaration, request); err == nil {
		t.Fatal("grants were accepted for the wrong plugin")
	}
}
