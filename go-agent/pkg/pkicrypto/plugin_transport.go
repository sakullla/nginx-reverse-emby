package pkicrypto

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"

	"google.golang.org/grpc/credentials"
)

// WritePluginAttemptTLS issues a fresh CA and separate host and plugin
// certificates for a supervised TCP attempt. Only the plugin key reaches disk.
func WritePluginAttemptTLS(directory string, mode TransportMode) (*tls.Config, []string, error) {
	mode, err := ParseTransportMode(string(mode))
	if err != nil {
		return nil, nil, err
	}
	newKey := func() (crypto.Signer, error) {
		if mode == TransportStrict {
			return GenerateKey(MLDSA65, rand.Reader)
		}
		return rsa.GenerateKey(rand.Reader, 2048)
	}
	now := time.Now().UTC()
	caKey, err := newKey()
	if err != nil {
		return nil, nil, err
	}
	caTemplate := &x509.Certificate{
		Subject:               pkix.Name{CommonName: "nre-plugin-attempt-ca"},
		NotBefore:             now.Add(-time.Minute),
		NotAfter:              now.Add(time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTemplate, caTemplate, caKey.Public(), caKey)
	if err != nil {
		return nil, nil, err
	}
	ca, err := x509.ParseCertificate(caDER)
	if err != nil {
		return nil, nil, err
	}
	issue := func(name string, usage x509.ExtKeyUsage) ([]byte, crypto.Signer, error) {
		key, err := newKey()
		if err != nil {
			return nil, nil, err
		}
		template := &x509.Certificate{
			Subject:               pkix.Name{CommonName: name},
			NotBefore:             ca.NotBefore,
			NotAfter:              ca.NotAfter,
			KeyUsage:              x509.KeyUsageDigitalSignature,
			ExtKeyUsage:           []x509.ExtKeyUsage{usage},
			BasicConstraintsValid: mode == TransportStrict,
		}
		if mode == TransportCompat {
			template.KeyUsage |= x509.KeyUsageKeyEncipherment
		}
		if usage == x509.ExtKeyUsageServerAuth {
			template.DNSNames = []string{name}
			template.IPAddresses = []net.IP{net.IPv4(127, 0, 0, 1), net.IPv6loopback}
		}
		der, err := x509.CreateCertificate(rand.Reader, template, ca, key.Public(), caKey)
		return der, key, err
	}
	serverDER, serverKey, err := issue("nre-plugin", x509.ExtKeyUsageServerAuth)
	if err != nil {
		return nil, nil, err
	}
	clientDER, clientKey, err := issue("nre-host", x509.ExtKeyUsageClientAuth)
	if err != nil {
		return nil, nil, err
	}
	clientLeaf, err := x509.ParseCertificate(clientDER)
	if err != nil {
		return nil, nil, err
	}
	serverKeyBlock := pem.Block{Type: "PRIVATE KEY"}
	if rsaKey, ok := serverKey.(*rsa.PrivateKey); ok {
		serverKeyBlock = pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(rsaKey)}
	} else {
		serverKeyBlock.Bytes, err = x509.MarshalPKCS8PrivateKey(serverKey)
		if err != nil {
			return nil, nil, err
		}
	}
	files := []struct {
		name string
		env  string
		data pem.Block
	}{
		{"ca.crt", "NRE_PLUGIN_TLS_CA_FILE", pem.Block{Type: "CERTIFICATE", Bytes: caDER}},
		{"server.crt", "NRE_PLUGIN_TLS_CERT_FILE", pem.Block{Type: "CERTIFICATE", Bytes: serverDER}},
		{"server.key", "NRE_PLUGIN_TLS_KEY_FILE", serverKeyBlock},
	}
	environment := make([]string, 0, len(files)+1)
	for _, file := range files {
		path := filepath.Join(directory, file.name)
		if err := os.WriteFile(path, pem.EncodeToMemory(&file.data), 0o600); err != nil {
			return nil, nil, fmt.Errorf("write plugin TLS %s: %w", file.name, err)
		}
		environment = append(environment, file.env+"="+path)
	}
	roots := x509.NewCertPool()
	roots.AddCert(ca)
	config := &tls.Config{
		MinVersion:   tls.VersionTLS13,
		ServerName:   "nre-plugin",
		Certificates: []tls.Certificate{{Certificate: [][]byte{clientDER}, PrivateKey: clientKey, Leaf: clientLeaf}},
		RootCAs:      roots,
	}
	if mode == TransportStrict {
		ApplyStrictTLS(config)
		config.VerifyConnection = verifyStrictPluginServer
		environment = append(environment, "NRE_PLUGIN_TLS_MODE="+string(mode))
	}
	return config, environment, nil
}

func verifyStrictPluginServer(state tls.ConnectionState) error {
	if err := ValidateStrictConnection(state); err != nil {
		return err
	}
	if len(state.PeerCertificates) == 0 {
		return errors.New("strict RPC TLS requires a plugin server certificate")
	}
	leaf := state.PeerCertificates[0]
	if leaf.IsCA || leaf.Subject.CommonName != "nre-plugin" || leaf.KeyUsage&x509.KeyUsageDigitalSignature == 0 ||
		len(leaf.ExtKeyUsage) != 1 || leaf.ExtKeyUsage[0] != x509.ExtKeyUsageServerAuth || len(leaf.UnknownExtKeyUsage) != 0 {
		return errors.New("strict RPC TLS requires a dedicated plugin server identity")
	}
	return nil
}

// StrictPluginClientCredentials requires the plugin to request host proof of
// possession before gRPC can use the connection. The callback records proof
// separately for each handshake, including reconnects.
func StrictPluginClientCredentials(config *tls.Config) credentials.TransportCredentials {
	return &strictPluginTransport{TransportCredentials: credentials.NewTLS(config.Clone()), config: config.Clone()}
}

type strictPluginTransport struct {
	credentials.TransportCredentials
	config *tls.Config
}

func (c *strictPluginTransport) ClientHandshake(ctx context.Context, authority string, raw net.Conn) (net.Conn, credentials.AuthInfo, error) {
	config := c.config.Clone()
	presented := false
	config.GetClientCertificate = func(request *tls.CertificateRequestInfo) (*tls.Certificate, error) {
		if c.config.GetClientCertificate != nil {
			certificate, err := c.config.GetClientCertificate(request)
			presented = err == nil && certificate != nil && len(certificate.Certificate) > 0
			return certificate, err
		}
		for index := range config.Certificates {
			certificate := &config.Certificates[index]
			if err := request.SupportsCertificate(certificate); err == nil {
				presented = true
				return certificate, nil
			}
		}
		return &tls.Certificate{}, nil
	}
	connection, info, err := credentials.NewTLS(config).ClientHandshake(ctx, authority, raw)
	if err == nil && !presented {
		_ = connection.Close()
		return nil, nil, errors.New("strict RPC TLS requires the plugin to request the host certificate")
	}
	return connection, info, err
}

func (c *strictPluginTransport) Clone() credentials.TransportCredentials {
	return StrictPluginClientCredentials(c.config)
}

func (c *strictPluginTransport) OverrideServerName(name string) error {
	c.config.ServerName = name
	return c.TransportCredentials.OverrideServerName(name)
}
