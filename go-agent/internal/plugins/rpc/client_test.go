//go:build !integration

package rpc

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
	"github.com/sakullla/nginx-reverse-emby/plugin-sdk/go/protoschema"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"
)

func TestRPCClientsShareOnlySchema(t *testing.T) {
	first, err := NewClient(&recordingPluginCallConn{}, "first", time.Second)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 16 {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			conn := &recordingPluginCallConn{response: []byte("{}")}
			client, err := NewClient(conn, t.Name(), time.Minute)
			if err != nil {
				t.Fatal(err)
			}
			if client.conn != conn || client.cookie != t.Name() || client.deadline != time.Minute || first.cookie != "first" || first.deadline != time.Second {
				t.Fatal("shared connection state")
			}
			for name, desc := range first.messages {
				if client.messages[name] != desc {
					t.Fatalf("descriptor was relinked for %q", name)
				}
			}
			if _, err := client.Call(t.Context(), "generation", "compose.apply", []byte("{}")); err != nil {
				t.Fatal(err)
			}
			if conn.request == nil || first.conn.(*recordingPluginCallConn).request != nil {
				t.Fatal("request used the wrong client")
			}
		})
	}
}

func BenchmarkNewPluginClient(b *testing.B) {
	conn := &recordingPluginCallConn{}
	b.ReportAllocs()
	for b.Loop() {
		client, err := NewClient(conn, "test-only", time.Second)
		if err != nil || client == nil {
			b.Fatal(err)
		}
	}
}

func TestRPCHandshakeRejectsIdentityAndCapabilityMismatch(t *testing.T) {
	request := pluginsdk.RPCHandshakeRequest{ABI: pluginsdk.RPCABIV1, PluginID: "example", PluginVersion: "1.0.0", PackageDigest: strings.Repeat("a", 64), ArtifactDigest: strings.Repeat("b", 64), GrantedScopes: []string{"relay.read"}, Generation: "g1"}
	if err := ValidateHandshake(request, pluginsdk.RPCHandshakeResponse{ABI: pluginsdk.RPCABIV1, Capabilities: []string{"relay.read"}}); err != nil {
		t.Fatalf("valid handshake: %v", err)
	}
	if err := ValidateHandshake(request, pluginsdk.RPCHandshakeResponse{ABI: "nre:rpc/v2"}); err == nil {
		t.Fatal("ABI mismatch accepted")
	}
	if err := ValidateHandshake(request, pluginsdk.RPCHandshakeResponse{ABI: pluginsdk.RPCABIV1, Capabilities: []string{"docker.write"}}); err == nil {
		t.Fatal("ungranted capability accepted")
	}
}

func TestRPCHandshakeRequiresDurableActionFeatureBeforeActivation(t *testing.T) {
	request := pluginsdk.RPCHandshakeRequest{ABI: pluginsdk.RPCABIV1, PluginID: "plugin", PluginVersion: "1.0.0", PackageDigest: "package", ArtifactDigest: "artifact", Generation: "generation", GrantedScopes: []string{string(pluginsdk.CapabilityUIDynamicActions)}, RequiredFeatures: []string{pluginsdk.RPCFeatureDurableActionsV1}}
	response := pluginsdk.RPCHandshakeResponse{ABI: pluginsdk.RPCABIV1, Capabilities: append([]string(nil), request.GrantedScopes...)}
	if err := ValidateHandshake(request, response); err == nil {
		t.Fatal("expected old v1 action guest to fail feature negotiation")
	}
	response.Features = append([]string(nil), request.RequiredFeatures...)
	if err := ValidateHandshake(request, response); err != nil {
		t.Fatal(err)
	}
}

func TestRPCDialSecurityRejectsUntrustedTLSAndExternalUnixSocket(t *testing.T) {
	tlsConfig := &tls.Config{InsecureSkipVerify: true, ServerName: "plugin", RootCAs: x509.NewCertPool(), Certificates: []tls.Certificate{{Certificate: [][]byte{{1}}}}}
	if _, _, err := Dial(t.Context(), DialConfig{Network: "tcp", Address: "127.0.0.1:1", Cookie: "cookie", TLSConfig: tlsConfig}); err == nil {
		t.Fatal("InsecureSkipVerify RPC transport accepted")
	}
	root := t.TempDir()
	if err := validateUnixEndpoint(root, filepath.Join(filepath.Dir(root), "external.sock")); err == nil {
		t.Fatal("external unix endpoint accepted")
	}
}

func TestRPCLifecycleRejectsFalseReadinessAndUnknownError(t *testing.T) {
	descriptor, err := protoschema.Message(protoreflect.FullName("nre.plugin.rpc.v1.LifecycleResponse"))
	if err != nil {
		t.Fatal(err)
	}
	message := dynamicpb.NewMessage(descriptor)
	successField := descriptor.Fields().ByName("success")
	success := dynamicpb.NewMessage(successField.Message())
	success.Set(success.Descriptor().Fields().ByName("ready"), protoreflect.ValueOfBool(false))
	message.Set(successField, protoreflect.ValueOfMessage(success))
	response, err := decodeLifecycle(message)
	if err != nil {
		t.Fatal(err)
	}
	if err := response.Validate(); err == nil {
		t.Fatal("false readiness accepted")
	}
	message.Clear(successField)
	errorField := descriptor.Fields().ByName("error")
	runtimeError := dynamicpb.NewMessage(errorField.Message())
	runtimeError.Set(runtimeError.Descriptor().Fields().ByName("code"), protoreflect.ValueOfEnum(99))
	message.Set(errorField, protoreflect.ValueOfMessage(runtimeError))
	response, err = decodeLifecycle(message)
	if err != nil {
		t.Fatal(err)
	}
	if err := response.Validate(); err == nil {
		t.Fatal("unknown runtime error code accepted")
	}
}

func TestLifecycleRuntimeErrorIsNotHostSuccess(t *testing.T) {
	failure := &pluginsdk.RuntimeError{Code: pluginsdk.ErrorInvalidArgument, Message: "prepare rejected"}
	response := pluginsdk.LifecycleResponse{Error: failure}
	if err := response.Validate(); err != nil {
		t.Fatalf("valid failure envelope = %v", err)
	}
	if err := validateLifecycleSuccess(response); !errors.Is(err, failure) {
		t.Fatalf("validateLifecycleSuccess() = %v, want runtime failure", err)
	}
	if err := validateLifecycleSuccess(pluginsdk.LifecycleResponse{Success: &pluginsdk.LifecycleSuccess{Ready: true}}); err != nil {
		t.Fatalf("ready lifecycle response = %v", err)
	}
}
