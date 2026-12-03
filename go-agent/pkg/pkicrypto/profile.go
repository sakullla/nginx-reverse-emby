// Package pkicrypto defines the certificate and snapshot profiles shared by the
// control plane and Agent for internal identities.
package pkicrypto

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/mldsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"strings"
)

const (
	P256              = "p256"
	MLDSA65           = "ml-dsa-65"
	SnapshotLegacy    = 0
	SnapshotV2        = 2
	snapshotV2Context = "nre-internal-pki-security-snapshot-v2"
)

func GenerateKey(profile string, random io.Reader) (crypto.Signer, error) {
	switch profile {
	case "", P256:
		return ecdsa.GenerateKey(elliptic.P256(), random)
	case MLDSA65:
		return mldsa.GenerateKey(mldsa.MLDSA65())
	default:
		return nil, fmt.Errorf("unsupported internal PKI key profile %q", profile)
	}
}

func KeyProfile(key crypto.PublicKey) string {
	switch value := key.(type) {
	case *ecdsa.PublicKey:
		if value != nil && value.Curve == elliptic.P256() {
			return P256
		}
	case *mldsa.PublicKey:
		if value != nil && value.Parameters() == mldsa.MLDSA65() {
			return MLDSA65
		}
	}
	return ""
}

func SignatureAlgorithm(key crypto.PublicKey) x509.SignatureAlgorithm {
	switch KeyProfile(key) {
	case P256:
		return x509.ECDSAWithSHA256
	case MLDSA65:
		return x509.MLDSA65
	default:
		return x509.UnknownSignatureAlgorithm
	}
}

func MatchesSignatureAlgorithm(key crypto.PublicKey, algorithm x509.SignatureAlgorithm) bool {
	return algorithm != x509.UnknownSignatureAlgorithm && SignatureAlgorithm(key) == algorithm
}

func ParsePrivateKeyPEM(encoded []byte) (crypto.Signer, error) {
	block, rest := pem.Decode(encoded)
	if block == nil || strings.TrimSpace(string(rest)) != "" {
		return nil, errors.New("invalid private key PEM")
	}
	var private any
	var err error
	switch block.Type {
	case "PRIVATE KEY":
		private, err = x509.ParsePKCS8PrivateKey(block.Bytes)
	case "EC PRIVATE KEY":
		private, err = x509.ParseECPrivateKey(block.Bytes)
	default:
		return nil, errors.New("unsupported private key PEM type")
	}
	if err != nil {
		return nil, err
	}
	switch key := private.(type) {
	case *ecdsa.PrivateKey:
		if KeyProfile(key.Public()) == P256 {
			return key, nil
		}
	case *mldsa.PrivateKey:
		if KeyProfile(key.Public()) == MLDSA65 {
			return key, nil
		}
	}
	return nil, errors.New("private key must use ECDSA P-256 or ML-DSA-65")
}

// SignSnapshot signs canonical snapshot bytes. Version two separates the
// signature from other PKI uses and from earlier snapshot formats.
func SignSnapshot(random io.Reader, signer crypto.Signer, version int, payload []byte) ([]byte, error) {
	input, options, err := snapshotSignatureInput(signer.Public(), version, payload)
	if err != nil {
		return nil, err
	}
	return signer.Sign(random, input, options)
}

func VerifySnapshot(public crypto.PublicKey, version int, payload, signature []byte) error {
	input, options, err := snapshotSignatureInput(public, version, payload)
	if err != nil {
		return err
	}
	switch key := public.(type) {
	case *ecdsa.PublicKey:
		if ecdsa.VerifyASN1(key, input, signature) {
			return nil
		}
	case *mldsa.PublicKey:
		return mldsa.Verify(key, input, signature, options.(*mldsa.Options))
	}
	return errors.New("invalid PKI snapshot signature")
}

func snapshotSignatureInput(public crypto.PublicKey, version int, payload []byte) ([]byte, crypto.SignerOpts, error) {
	profile := KeyProfile(public)
	switch {
	case version == SnapshotLegacy && profile == P256:
		digest := sha256.Sum256(payload)
		return digest[:], crypto.SHA256, nil
	case version == SnapshotV2 && profile == P256:
		hash := sha256.New()
		hash.Write([]byte(snapshotV2Context + "\x00"))
		hash.Write(payload)
		return hash.Sum(nil), crypto.SHA256, nil
	case version == SnapshotV2 && profile == MLDSA65:
		return payload, &mldsa.Options{Context: snapshotV2Context}, nil
	default:
		return nil, nil, fmt.Errorf("unsupported PKI snapshot version %d and signer profile %q", version, profile)
	}
}
