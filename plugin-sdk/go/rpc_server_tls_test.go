package pluginsdk

import (
	"context"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRPCPluginTCPRejectsInvalidSetup(t *testing.T) {
	installRPCTLSFixture(t)
	t.Setenv(EnvPluginEndpoint, "tcp:0.0.0.0:0")
	if err := ServeRPCPlugin(context.Background(), rpcLifecycleFixture{}); err == nil || !strings.Contains(err.Error(), "must be loopback") {
		t.Fatalf("non-loopback TCP setup: %v", err)
	}
	t.Setenv(EnvPluginEndpoint, "tcp:127.0.0.1:0")
	certFile := os.Getenv(EnvPluginTLSCertFile)
	t.Setenv(EnvPluginTLSCertFile, "")
	if err := ServeRPCPlugin(context.Background(), rpcLifecycleFixture{}); err == nil || !strings.Contains(err.Error(), "absolute paths") {
		t.Fatalf("missing TLS setup: %v", err)
	}
	t.Setenv(EnvPluginTLSCertFile, certFile)
	wrongKey, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(wrongKey)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(os.Getenv(EnvPluginTLSKeyFile), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ServeRPCPlugin(context.Background(), rpcLifecycleFixture{}); err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("inconsistent TLS setup: %v", err)
	}
}

func TestIntegrationRPCPluginTCPRejectsWrongHostIdentity(t *testing.T) {
	if testing.Short() {
		t.Skip("requires a loopback TLS listener")
	}
	root, issue := installRPCTLSFixture(t)
	reservation, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := reservation.Addr().String()
	_ = reservation.Close()
	t.Setenv(EnvPluginEndpoint, "tcp:"+address)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	done := make(chan error, 1)
	go func() { done <- ServeRPCPlugin(ctx, rpcLifecycleFixture{}) }()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	for {
		probe, err := (&net.Dialer{}).DialContext(ctx, "tcp", address)
		if err == nil {
			_ = probe.Close()
			break
		}
		if ctx.Err() != nil {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	for _, name := range []string{"nre-host", "other-host"} {
		certificate := issue(name, x509.ExtKeyUsageClientAuth)
		config := &tls.Config{RootCAs: root, ServerName: "nre-plugin", Certificates: []tls.Certificate{certificate}, NextProtos: []string{"h2"}}
		conn, err := (&tls.Dialer{Config: config}).DialContext(ctx, "tcp", address)
		if err == nil {
			// TLS 1.3 can return from the client handshake before the server
			// has finished checking the client's certificate.
			_ = conn.SetReadDeadline(time.Now().Add(time.Second))
			var settings [9]byte
			_, err = conn.Read(settings[:])
			_ = conn.Close()
		}
		if name == "nre-host" && err != nil {
			t.Fatalf("valid host identity: %v", err)
		}
		if name != "nre-host" && (err == nil || !strings.Contains(err.Error(), "bad certificate")) {
			t.Fatalf("incorrect host identity signed by the same CA: %v", err)
		}
	}
}

func installRPCTLSFixture(t *testing.T) (*x509.CertPool, func(string, x509.ExtKeyUsage) tls.Certificate) {
	t.Helper()
	newKey := func() *mldsa.PrivateKey {
		key, err := mldsa.GenerateKey(mldsa.MLDSA65())
		if err != nil {
			t.Fatal(err)
		}
		return key
	}
	newCert := func(subject string) *x509.Certificate {
		return &x509.Certificate{
			Subject: pkix.Name{CommonName: subject}, NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour),
			KeyUsage: x509.KeyUsageDigitalSignature, BasicConstraintsValid: true,
		}
	}
	caKey := newKey()
	ca := newCert("plugin test CA")
	ca.IsCA = true
	ca.KeyUsage |= x509.KeyUsageCertSign
	caDER, err := x509.CreateCertificate(rand.Reader, ca, ca, caKey.Public(), caKey)
	if err != nil {
		t.Fatal(err)
	}
	ca, err = x509.ParseCertificate(caDER)
	if err != nil {
		t.Fatal(err)
	}
	issue := func(name string, usage x509.ExtKeyUsage) tls.Certificate {
		key := newKey()
		leaf := newCert(name)
		leaf.ExtKeyUsage = []x509.ExtKeyUsage{usage}
		if usage == x509.ExtKeyUsageServerAuth {
			leaf.DNSNames = []string{name}
		}
		der, err := x509.CreateCertificate(rand.Reader, leaf, ca, key.Public(), caKey)
		if err != nil {
			t.Fatal(err)
		}
		return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
	}
	server := issue("nre-plugin", x509.ExtKeyUsageServerAuth)
	serverKey, err := x509.MarshalPKCS8PrivateKey(server.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	write := func(env, name string, data []byte) {
		t.Helper()
		path := filepath.Join(root, name)
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv(env, path)
	}
	write(EnvPluginCookieFile, "cookie", []byte("test-cookie"))
	write(EnvPluginTLSCAFile, "ca.crt", pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER}))
	write(EnvPluginTLSCertFile, "server.crt", pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate[0]}))
	write(EnvPluginTLSKeyFile, "server.key", pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: serverKey}))
	t.Setenv(EnvPluginTLSMode, "strict")
	roots := x509.NewCertPool()
	roots.AddCert(ca)
	return roots, issue
}
