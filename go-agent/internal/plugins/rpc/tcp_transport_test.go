package rpc

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/pkicrypto"
	sdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
)

func TestIntegrationPluginTCPTransport(t *testing.T) {
	if testing.Short() {
		t.Skip("requires a loopback TLS listener")
	}
	for _, mode := range []pkicrypto.TransportMode{pkicrypto.TransportCompat, pkicrypto.TransportStrict} {
		t.Run(string(mode), func(t *testing.T) {
			reservation, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			address := reservation.Addr().String()
			_ = reservation.Close()
			attempt, err := provisionAttemptSecurityForIdentityWithOps(t.TempDir(), DialConfig{Network: "tcp", Address: address}, "", attemptSecurityOps{transportMode: mode})
			if attempt.cleanup != nil {
				t.Cleanup(func() { _ = attempt.cleanup() })
			}
			if err != nil {
				t.Fatal(err)
			}
			t.Setenv(sdk.EnvPluginTLSMode, "")
			for _, entry := range attempt.environment {
				key, value, _ := strings.Cut(entry, "=")
				t.Setenv(key, value)
			}

			serverState := make(chan tls.ConnectionState, 1)
			lifecycle := tcpTransportLifecycle{state: serverState}
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			done := make(chan error, 1)
			go func() { done <- sdk.ServeRPCPlugin(ctx, lifecycle) }()
			defer func() {
				cancel()
				if err := <-done; err != nil {
					t.Error(err)
				}
			}()
			for {
				conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", address)
				if err == nil {
					_ = conn.Close()
					break
				}
				if ctx.Err() != nil {
					t.Fatalf("plugin RPC listener never opened: %v", err)
				}
				time.Sleep(10 * time.Millisecond)
			}

			attempt.dial.TLSConfig = attempt.dial.TLSConfig.Clone()
			verify := attempt.dial.TLSConfig.VerifyConnection
			clientState := make(chan tls.ConnectionState, 1)
			attempt.dial.TLSConfig.VerifyConnection = func(state tls.ConnectionState) error {
				if verify != nil {
					if err := verify(state); err != nil {
						return err
					}
				}
				select {
				case clientState <- state:
				default:
				}
				return nil
			}
			algorithm := x509.SHA256WithRSA
			if mode == pkicrypto.TransportCompat {
				attempt.dial.TLSConfig.CurvePreferences = []tls.CurveID{tls.X25519}
			} else {
				algorithm = x509.MLDSA65
			}
			dialHandshake := func(config DialConfig) error {
				client, closeClient, err := Dial(ctx, config)
				if err != nil {
					return err
				}
				defer closeClient()
				_, err = client.Handshake(ctx, sdk.RPCHandshakeRequest{
					ABI: sdk.RPCABIV1, PluginID: "transport-test", PluginVersion: "1.0.0",
					PackageDigest: "test-package", ArtifactDigest: "test-artifact", Generation: "test-generation",
				})
				return err
			}
			if err := dialHandshake(attempt.dial); err != nil {
				t.Fatalf("authenticated RPC: %v", err)
			}
			for name, states := range map[string]<-chan tls.ConnectionState{"nre-host": serverState, "nre-plugin": clientState} {
				var state tls.ConnectionState
				select {
				case state = <-states:
				case <-ctx.Done():
					t.Fatalf("RPC peer %s: missing TLS connection evidence", name)
				}
				if state.Version != tls.VersionTLS13 || state.DidResume || pkicrypto.IsHybridGroup(state.CurveID) != (mode == pkicrypto.TransportStrict) ||
					len(state.VerifiedChains) != 1 || len(state.VerifiedChains[0]) != 2 || state.PeerCertificates[0].SignatureAlgorithm != algorithm ||
					state.PeerCertificates[0].Subject.CommonName != name || state.VerifiedChains[0][1].SignatureAlgorithm != algorithm {
					t.Fatalf("RPC peer %s: version=%x group=%v chains=%d signature=%v", name, state.Version, state.CurveID, len(state.VerifiedChains), state.PeerCertificates[0].SignatureAlgorithm)
				}
				t.Logf("RPC peer %s: TLS version %x, group %s, signature %s", name, state.Version, state.CurveID, algorithm)
			}
			wrongName := attempt.dial
			wrongName.TLSConfig = wrongName.TLSConfig.Clone()
			wrongName.TLSConfig.ServerName = "unrelated-plugin"
			if err := dialHandshake(wrongName); err == nil {
				t.Fatal("RPC client accepted a mismatched plugin SAN")
			}
			otherClient, _, err := pkicrypto.WritePluginAttemptTLS(t.TempDir(), mode)
			if err != nil {
				t.Fatal(err)
			}
			wrongAttempt := attempt.dial
			wrongAttempt.TLSConfig = wrongAttempt.TLSConfig.Clone()
			wrongAttempt.TLSConfig.GetClientCertificate = func(*tls.CertificateRequestInfo) (*tls.Certificate, error) {
				return &otherClient.Certificates[0], nil
			}
			if err := dialHandshake(wrongAttempt); err == nil {
				t.Fatal("RPC plugin accepted credentials from another attempt")
			}
			if mode == pkicrypto.TransportStrict {
				classical := attempt.dial
				classical.TLSConfig = classical.TLSConfig.Clone()
				classical.TLSConfig.CurvePreferences = []tls.CurveID{tls.X25519}
				if err := dialHandshake(classical); err == nil {
					t.Fatal("RPC plugin accepted a classical group in strict mode")
				}
				server, err := tls.LoadX509KeyPair(os.Getenv(sdk.EnvPluginTLSCertFile), os.Getenv(sdk.EnvPluginTLSKeyFile))
				if err != nil {
					t.Fatal(err)
				}
				withoutHostAuth := &tls.Config{Certificates: []tls.Certificate{server}, NextProtos: []string{"h2"}}
				pkicrypto.ApplyStrictTLS(withoutHostAuth)
				listener, err := tls.Listen("tcp", "127.0.0.1:0", withoutHostAuth)
				if err != nil {
					t.Fatal(err)
				}
				defer listener.Close()
				go func() {
					conn, err := listener.Accept()
					if err == nil {
						defer conn.Close()
						_ = conn.(*tls.Conn).HandshakeContext(ctx)
					}
				}()
				noProof := attempt.dial
				noProof.Address = listener.Addr().String()
				if err := dialHandshake(noProof); err == nil || !strings.Contains(err.Error(), "requires the plugin to request the host certificate") {
					t.Fatalf("strict RPC accepted TLS without a client credential request: %v", err)
				}
			}
		})
	}
}

type tcpTransportLifecycle struct {
	state chan<- tls.ConnectionState
}

func (l tcpTransportLifecycle) Handshake(ctx context.Context, _ sdk.RPCHandshakeRequest) (sdk.RPCHandshakeResponse, error) {
	if info, ok := peer.FromContext(ctx); ok {
		if transport, ok := info.AuthInfo.(credentials.TLSInfo); ok {
			select {
			case l.state <- transport.State:
			default:
			}
		}
	}
	return sdk.RPCHandshakeResponse{ABI: sdk.RPCABIV1}, nil
}

func (tcpTransportLifecycle) Prepare(context.Context, sdk.LifecycleRequest) sdk.LifecycleResponse {
	return sdk.LifecycleResponse{}
}

func (tcpTransportLifecycle) Activate(context.Context, sdk.LifecycleRequest) sdk.LifecycleResponse {
	return sdk.LifecycleResponse{}
}

func (tcpTransportLifecycle) Stop(context.Context, sdk.LifecycleRequest) sdk.LifecycleResponse {
	return sdk.LifecycleResponse{}
}
