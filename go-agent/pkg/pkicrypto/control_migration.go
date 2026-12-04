package pkicrypto

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/mldsa"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"
)

const (
	ControlMigrationVersion        = 1
	ControlMigrationCarrierPOST    = "post-v1"
	ControlMigrationNoticeLifetime = 5 * time.Minute
	controlMigrationClockSkew      = 30 * time.Second
	controlMigrationPurpose        = "nre-agent-control-migration-v1"
)

type ControlMigrationPhase string

const (
	ControlMigrationOffer  ControlMigrationPhase = "offer"
	ControlMigrationStrict ControlMigrationPhase = "strict"
)

// ControlMigrationNotice authorizes one Agent to use a carrier or adopt the
// committed strict policy. The outer origin comes from the Agent's existing
// configuration, never from an unauthenticated discovery response.
type ControlMigrationNotice struct {
	Version          int                   `json:"version"`
	DomainID         string                `json:"pki_domain_id"`
	Epoch            int64                 `json:"pki_epoch"`
	SecurityRevision int64                 `json:"security_revision"`
	SignerGeneration int64                 `json:"signer_generation"`
	AgentID          string                `json:"agent_id"`
	OperationID      string                `json:"operation_id"`
	Carrier          string                `json:"carrier"`
	Phase            ControlMigrationPhase `json:"phase"`
	IssuedAt         time.Time             `json:"issued_at"`
	ExpiresAt        time.Time             `json:"expires_at"`
}

type SignedControlMigration struct {
	ControlMigrationNotice
	Signature []byte `json:"signature"`
}

// ControlMigrationTrust comes from the recipient's current verified security
// snapshot. The caller supplies its selected active authority, including the
// generation and public key. Unverified response fields are not trust inputs.
type ControlMigrationTrust struct {
	DomainID         string
	Epoch            int64
	SecurityRevision int64
	SignerGeneration int64
	AgentID          string
	Signer           crypto.PublicKey
}

type VerifiedControlMigration struct {
	notice ControlMigrationNotice
}

func (v VerifiedControlMigration) Notice() ControlMigrationNotice { return v.notice }

func SignControlMigration(random io.Reader, signer crypto.Signer, notice ControlMigrationNotice) (SignedControlMigration, error) {
	if signer == nil {
		return SignedControlMigration{}, errors.New("control migration signer is unavailable")
	}
	notice, payload, err := canonicalControlMigration(notice)
	if err != nil {
		return SignedControlMigration{}, err
	}
	input, options, err := controlMigrationSignatureInput(signer.Public(), notice.Phase, payload)
	if err != nil {
		return SignedControlMigration{}, err
	}
	signature, err := signer.Sign(random, input, options)
	if err != nil {
		return SignedControlMigration{}, err
	}
	return SignedControlMigration{ControlMigrationNotice: notice, Signature: signature}, nil
}

func VerifyControlMigration(signed SignedControlMigration, trust ControlMigrationTrust, now time.Time) (VerifiedControlMigration, error) {
	notice, payload, err := canonicalControlMigration(signed.ControlMigrationNotice)
	if err != nil {
		return VerifiedControlMigration{}, err
	}
	if notice.DomainID != trust.DomainID || notice.Epoch != trust.Epoch ||
		notice.SecurityRevision != trust.SecurityRevision || notice.SignerGeneration != trust.SignerGeneration ||
		notice.AgentID != trust.AgentID {
		return VerifiedControlMigration{}, errors.New("control migration notice does not match the current Agent and PKI trust")
	}
	if now.IsZero() || now.Before(notice.IssuedAt.Add(-controlMigrationClockSkew)) || !now.Before(notice.ExpiresAt) {
		return VerifiedControlMigration{}, errors.New("control migration notice is outside its validity period")
	}
	input, options, err := controlMigrationSignatureInput(trust.Signer, notice.Phase, payload)
	if err != nil {
		return VerifiedControlMigration{}, err
	}
	switch key := trust.Signer.(type) {
	case *ecdsa.PublicKey:
		if !ecdsa.VerifyASN1(key, input, signed.Signature) {
			return VerifiedControlMigration{}, errors.New("invalid control migration signature")
		}
	case *mldsa.PublicKey:
		if err := mldsa.Verify(key, input, signed.Signature, options.(*mldsa.Options)); err != nil {
			return VerifiedControlMigration{}, err
		}
	}
	return VerifiedControlMigration{notice: notice}, nil
}

func canonicalControlMigration(notice ControlMigrationNotice) (ControlMigrationNotice, []byte, error) {
	if notice.Version != ControlMigrationVersion || notice.Carrier != ControlMigrationCarrierPOST ||
		(notice.Phase != ControlMigrationOffer && notice.Phase != ControlMigrationStrict) {
		return notice, nil, errors.New("unsupported control migration version, carrier, or phase")
	}
	if !validControlMigrationID(notice.DomainID) || !validControlMigrationID(notice.AgentID) ||
		!validControlMigrationID(notice.OperationID) || notice.Epoch <= 0 || notice.SecurityRevision < 0 ||
		notice.SignerGeneration <= 0 {
		return notice, nil, errors.New("incomplete control migration identity")
	}
	if notice.IssuedAt.IsZero() || !notice.IssuedAt.Before(notice.ExpiresAt) ||
		notice.ExpiresAt.Sub(notice.IssuedAt) > ControlMigrationNoticeLifetime {
		return notice, nil, errors.New("invalid control migration validity period")
	}
	notice.IssuedAt = notice.IssuedAt.UTC()
	notice.ExpiresAt = notice.ExpiresAt.UTC()
	payload, err := json.Marshal(notice)
	return notice, payload, err
}

func validControlMigrationID(value string) bool {
	return len(value) > 0 && len(value) <= 256 && strings.TrimSpace(value) == value
}

func controlMigrationSignatureInput(public crypto.PublicKey, phase ControlMigrationPhase, payload []byte) ([]byte, crypto.SignerOpts, error) {
	switch KeyProfile(public) {
	case P256:
		if phase == ControlMigrationOffer {
			return snapshotPurposeDigest(controlMigrationPurpose, payload), crypto.SHA256, nil
		}
	case MLDSA65:
		return payload, &mldsa.Options{Context: controlMigrationPurpose}, nil
	}
	return nil, nil, errors.New("control migration requires a supported signer and strict activation requires ML-DSA-65")
}
