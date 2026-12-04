package control

import (
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/pkicrypto"
)

// AgentTLS verifies the listener identity with either a previously validated
// signed snapshot, or the independent pin supplied for enrollment.
type AgentTLS struct {
	Endpoint   string
	Mode       pkicrypto.TransportMode
	RootPin    string
	Tunneled   bool
	Trust      func() (model.PKISecuritySnapshot, error)
	ClientCert func(*tls.CertificateRequestInfo) (*tls.Certificate, error)
}

func (t AgentTLS) Config() *tls.Config {
	hostname := ""
	if !t.Tunneled {
		// ValidateAgentControl has already validated the dedicated origin.
		endpoint, _ := url.Parse(t.Endpoint)
		hostname = endpoint.Hostname()
	}
	cfg := &tls.Config{
		ServerName: hostname,
		MinVersion: tls.VersionTLS12,
		// The peer is verified below using signed internal trust or the
		// enrollment pin. Public roots must not authorize this listener.
		InsecureSkipVerify:   true,
		GetClientCertificate: t.ClientCert,
		VerifyConnection: func(state tls.ConnectionState) error {
			return t.verify(state, hostname)
		},
	}
	if t.Tunneled {
		cfg.MinVersion = tls.VersionTLS13
	}
	if t.Mode == pkicrypto.TransportStrict {
		pkicrypto.ApplyStrictTLS(cfg)
	}
	return cfg
}

func (t AgentTLS) verify(state tls.ConnectionState, hostname string) error {
	if t.Mode == pkicrypto.TransportStrict {
		if err := pkicrypto.ValidateStrictNegotiation(state); err != nil {
			return err
		}
	}
	if len(state.PeerCertificates) < 2 {
		return errors.New("Agent control TLS did not present an endpoint and CA certificate")
	}
	leaf := state.PeerCertificates[0]
	if len(leaf.URIs) != 1 || len(leaf.ExtKeyUsage) != 1 || leaf.ExtKeyUsage[0] != x509.ExtKeyUsageServerAuth {
		return errors.New("Agent control TLS certificate requires the control-plane server identity")
	}
	identity := leaf.URIs[0]
	domain := identity.Host
	purpose := "/control-plane"
	if t.Tunneled {
		purpose += "/agent-control-tunnel"
	}
	expected := &url.URL{Scheme: "spiffe", Host: domain, Path: purpose}
	if domain == "" || identity.String() != expected.String() {
		return errors.New("Agent control TLS certificate identity is invalid")
	}
	roots := x509.NewCertPool()
	now := time.Now()
	if t.Trust == nil {
		pin, err := hex.DecodeString(t.RootPin)
		if err != nil || len(pin) != sha256.Size {
			return errors.New("Agent control bootstrap CA pin is missing or invalid")
		}
		for _, candidate := range state.PeerCertificates[1:] {
			fingerprint := sha256.Sum256(candidate.Raw)
			if candidate.IsCA && subtle.ConstantTimeCompare(fingerprint[:], pin) == 1 {
				roots.AddCert(candidate)
			}
		}
	} else {
		snapshot, err := t.Trust()
		if err != nil {
			return fmt.Errorf("load trusted Agent control security snapshot: %w", err)
		}
		if snapshot.PKIDomainID != domain {
			return errors.New("Agent control TLS identity belongs to a different PKI domain")
		}
		for _, root := range snapshot.TrustRoots {
			if (root.Status != "active" && root.Status != "prepared" && root.Status != "retiring") || !root.BeforeRetirement(now) {
				continue
			}
			block, _ := pem.Decode([]byte(root.CertificatePEM))
			if block == nil || block.Type != "CERTIFICATE" {
				return errors.New("Agent control trusted CA certificate is malformed")
			}
			certificate, err := x509.ParseCertificate(block.Bytes)
			if err != nil {
				return err
			}
			roots.AddCert(certificate)
		}
	}
	intermediates := x509.NewCertPool()
	for _, certificate := range state.PeerCertificates[1:] {
		intermediates.AddCert(certificate)
	}
	chains, err := leaf.Verify(x509.VerifyOptions{
		DNSName: hostname, Roots: roots, Intermediates: intermediates,
		KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, CurrentTime: now,
	})
	if err != nil {
		return fmt.Errorf("verify Agent control server certificate: %w", err)
	}
	if t.Mode != pkicrypto.TransportStrict {
		return nil
	}
	state.VerifiedChains = chains
	return pkicrypto.ValidateStrictConnection(state)
}

func disallowControlRedirects(req *http.Request, via []*http.Request) error {
	return http.ErrUseLastResponse
}

func NewAgentControlClient(transportConfig HTTPTransportConfig, tlsConfig *tls.Config) *http.Client {
	transport := newHTTPTransport(transportConfig, tlsConfig)
	return &http.Client{Transport: transport, CheckRedirect: disallowControlRedirects}
}
