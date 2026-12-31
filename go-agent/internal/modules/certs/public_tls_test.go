package certs

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
)

func closePublicTLSPair(a, b net.Conn) {
	// net.Pipe is unbuffered and tls.Conn.Close sets a 5s write deadline to send
	// close_notify; drain the peer concurrently so Close completes immediately.
	if a != nil {
		go func() { _, _ = io.Copy(io.Discard, a) }()
	}
	if b != nil {
		go func() { _, _ = io.Copy(io.Discard, b) }()
	}
	done := make(chan struct{})
	go func() {
		if b != nil {
			_ = b.Close()
		}
		close(done)
	}()
	if a != nil {
		_ = a.Close()
	}
	<-done
}

func TestPreparedPublicCertificateDoesNotFallBack(t *testing.T) {
	t.Parallel()
	manager := mustNewManager(t, t.TempDir())
	t.Cleanup(func() { _ = manager.Close() })
	active := mustCreateTLSMaterial(t, certificateSpec{commonName: "active.example"})
	preparedMaterial := mustCreateTLSMaterial(t, certificateSpec{commonName: "prepared.example"})
	if err := manager.Apply(context.Background(), []model.ManagedCertificateBundle{uploadedBundle(1, "active.example", active)}, []model.ManagedCertificatePolicy{
		uploadedPolicy(1, "active.example", "uploaded", "https", true),
	}); err != nil {
		t.Fatal(err)
	}
	state, err := manager.prepareActiveState(context.Background(), []model.ManagedCertificateBundle{uploadedBundle(4, "prepared.example", preparedMaterial)}, []model.ManagedCertificatePolicy{
		uploadedPolicy(4, "prepared.example", "uploaded", "https", true),
	})
	if err != nil {
		t.Fatal(err)
	}
	prepared := preparedTLSMaterial{manager: manager, state: state}
	app, client := handshakePublicCertificate(t, func(raw net.Conn) (net.Conn, error) {
		return prepared.HandshakeServer(context.Background(), 4, raw)
	}, "active.example")
	defer closePublicTLSPair(app, client)
	peer := client.ConnectionState().PeerCertificates
	if len(peer) != 1 || !peer[0].Equal(preparedMaterial.Leaf) || peer[0].Equal(active.Leaf) {
		t.Fatal("prepared handshake fell back to another certificate")
	}
	serverRaw, clientRaw := net.Pipe()
	defer serverRaw.Close()
	defer clientRaw.Close()
	_, err = prepared.HandshakeServer(context.Background(), 1, serverRaw)
	if !errors.Is(err, ErrPublicCertificateUnavailable) {
		t.Fatalf("prepared missing id = %v", err)
	}
}

func uploadedPolicy(id int, domain, certType, usage string, enabled bool) model.ManagedCertificatePolicy {
	return model.ManagedCertificatePolicy{ID: id, Domain: domain, Enabled: enabled, Usage: usage, CertificateType: certType, Scope: "domain"}
}

func uploadedBundle(id int, domain string, material tlsMaterial) model.ManagedCertificateBundle {
	return model.ManagedCertificateBundle{ID: id, Domain: domain, CertPEM: string(material.CertPEM), KeyPEM: string(material.KeyPEM)}
}

func handshakePublicCertificate(t *testing.T, serve func(net.Conn) (net.Conn, error), serverName string) (net.Conn, *tls.Conn) {
	t.Helper()
	serverRaw, clientRaw := net.Pipe()
	errCh := make(chan error, 1)
	appCh := make(chan net.Conn, 1)
	go func() {
		app, err := serve(serverRaw)
		if err != nil {
			errCh <- err
			return
		}
		appCh <- app
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	client := tls.Client(clientRaw, &tls.Config{MinVersion: tls.VersionTLS12, InsecureSkipVerify: true, ServerName: serverName})
	if err := client.HandshakeContext(ctx); err != nil {
		_ = serverRaw.Close()
		_ = clientRaw.Close()
		t.Fatalf("client handshake: %v", err)
	}
	select {
	case err := <-errCh:
		_ = client.Close()
		t.Fatalf("server handshake: %v", err)
	case app := <-appCh:
		return app, client
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	return nil, nil
}
