package pluginsdk

import (
	"crypto/mldsa"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const (
	EnvPluginTLSCAFile   = "NRE_PLUGIN_TLS_CA_FILE"
	EnvPluginTLSCertFile = "NRE_PLUGIN_TLS_CERT_FILE"
	EnvPluginTLSKeyFile  = "NRE_PLUGIN_TLS_KEY_FILE"
	EnvPluginTLSMode     = "NRE_PLUGIN_TLS_MODE"
)

func rpcServerTLSConfig() (*tls.Config, error) {
	mode := os.Getenv(EnvPluginTLSMode)
	if mode != "" && mode != "compat" && mode != "strict" {
		return nil, fmt.Errorf("invalid RPC plugin TLS transport mode %q", mode)
	}
	caFile, certFile, keyFile := os.Getenv(EnvPluginTLSCAFile), os.Getenv(EnvPluginTLSCertFile), os.Getenv(EnvPluginTLSKeyFile)
	if !filepath.IsAbs(caFile) || !filepath.IsAbs(certFile) || !filepath.IsAbs(keyFile) {
		return nil, errors.New("RPC plugin tcp requires absolute paths for TLS credentials")
	}
	caPEM, err := os.ReadFile(caFile)
	if err != nil {
		return nil, err
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(caPEM) {
		return nil, errors.New("RPC plugin TLS CA file has no certificates")
	}
	certificate, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return nil, err
	}
	chains, err := verifyRPCServerCertificate(certificate, roots)
	if err != nil {
		return nil, err
	}
	config := &tls.Config{
		MinVersion:             tls.VersionTLS13,
		Certificates:           []tls.Certificate{certificate},
		ClientAuth:             tls.RequireAndVerifyClientCert,
		ClientCAs:              roots,
		SessionTicketsDisabled: true,
	}
	if mode == "strict" {
		if !hasRPCMLDSAChain(chains, "nre-plugin", x509.ExtKeyUsageServerAuth) {
			return nil, errors.New("strict RPC TLS requires a verified ML-DSA-65 plugin certificate chain")
		}
		config.CurvePreferences = []tls.CurveID{tls.X25519MLKEM768, tls.SecP256r1MLKEM768, tls.SecP384r1MLKEM1024}
		config.VerifyConnection = verifyStrictRPCHost
	}
	return config, nil
}

func verifyRPCServerCertificate(certificate tls.Certificate, roots *x509.CertPool) ([][]*x509.Certificate, error) {
	leaf, err := x509.ParseCertificate(certificate.Certificate[0])
	if err != nil {
		return nil, err
	}
	intermediates := x509.NewCertPool()
	for _, der := range certificate.Certificate[1:] {
		parsed, err := x509.ParseCertificate(der)
		if err != nil {
			return nil, err
		}
		intermediates.AddCert(parsed)
	}
	chains, err := leaf.Verify(x509.VerifyOptions{
		DNSName: "nre-plugin", Roots: roots, Intermediates: intermediates,
		KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	})
	if err != nil {
		return nil, fmt.Errorf("verify local RPC plugin certificate: %w", err)
	}
	return chains, nil
}

func verifyStrictRPCHost(state tls.ConnectionState) error {
	switch state.CurveID {
	case tls.X25519MLKEM768, tls.SecP256r1MLKEM768, tls.SecP384r1MLKEM1024:
	default:
		return fmt.Errorf("strict RPC TLS requires a hybrid ML-KEM group, negotiated %v", state.CurveID)
	}
	if state.Version != tls.VersionTLS13 || state.DidResume {
		return errors.New("strict RPC TLS requires a full TLS 1.3 handshake")
	}
	if !hasRPCMLDSAChain(state.VerifiedChains, "nre-host", x509.ExtKeyUsageClientAuth) {
		return errors.New("strict RPC TLS requires a verified ML-DSA-65 host certificate chain")
	}
	return nil
}

func hasRPCMLDSAChain(chains [][]*x509.Certificate, name string, usage x509.ExtKeyUsage) bool {
	for _, chain := range chains {
		if len(chain) < 2 {
			continue
		}
		leaf := chain[0]
		if leaf.IsCA || leaf.Subject.CommonName != name || leaf.KeyUsage&x509.KeyUsageDigitalSignature == 0 ||
			len(leaf.ExtKeyUsage) != 1 || leaf.ExtKeyUsage[0] != usage || len(leaf.UnknownExtKeyUsage) != 0 {
			continue
		}
		valid := true
		for _, certificate := range chain {
			public, ok := certificate.PublicKey.(*mldsa.PublicKey)
			if !ok || public.Parameters() != mldsa.MLDSA65() || certificate.SignatureAlgorithm != x509.MLDSA65 {
				valid = false
				break
			}
		}
		if valid {
			return true
		}
	}
	return false
}
