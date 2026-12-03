package pkicrypto

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
)

type TransportMode string

const (
	TransportCompat TransportMode = "compat"
	TransportStrict TransportMode = "strict"
)

func ParseTransportMode(raw string) (TransportMode, error) {
	switch TransportMode(raw) {
	case "", TransportCompat:
		return TransportCompat, nil
	case TransportStrict:
		return TransportStrict, nil
	default:
		return "", fmt.Errorf("unknown TLS transport mode %q", raw)
	}
}

// ApplyStrictTLS sets the negotiation parameters. Callers still need to verify
// the negotiated connection and the certificate chains they trust.
func ApplyStrictTLS(config *tls.Config) {
	config.MinVersion = tls.VersionTLS13
	config.CurvePreferences = []tls.CurveID{tls.X25519MLKEM768, tls.SecP256r1MLKEM768, tls.SecP384r1MLKEM1024}
	config.SessionTicketsDisabled = true
	config.ClientSessionCache = nil
}

func IsHybridGroup(group tls.CurveID) bool {
	switch group {
	case tls.X25519MLKEM768, tls.SecP256r1MLKEM768, tls.SecP384r1MLKEM1024:
		return true
	default:
		return false
	}
}

func ValidateStrictNegotiation(state tls.ConnectionState) error {
	if state.Version != tls.VersionTLS13 || !IsHybridGroup(state.CurveID) || state.DidResume {
		return fmt.Errorf("strict TLS requires a full TLS 1.3 hybrid handshake (version 0x%x, group %v, resumed %t)", state.Version, state.CurveID, state.DidResume)
	}
	return nil
}

func ValidateStrictConnection(state tls.ConnectionState) error {
	if err := ValidateStrictNegotiation(state); err != nil {
		return err
	}
	for _, chain := range state.VerifiedChains {
		if ValidateMLDSAChain(chain) == nil {
			return nil
		}
	}
	return errors.New("strict TLS requires a verified ML-DSA-65 certificate chain")
}

func ValidateMLDSAChain(chain []*x509.Certificate) error {
	if len(chain) == 0 {
		return errors.New("ML-DSA-65 certificate chain is empty")
	}
	for _, certificate := range chain {
		if certificate == nil || KeyProfile(certificate.PublicKey) != MLDSA65 || certificate.SignatureAlgorithm != x509.MLDSA65 {
			return errors.New("strict TLS requires ML-DSA-65 keys and signatures throughout the verified certificate chain")
		}
	}
	return nil
}
