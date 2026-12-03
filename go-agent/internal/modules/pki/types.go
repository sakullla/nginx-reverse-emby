// Package pki owns tunnel private keys, enrollment replay state, credential
// generations, and the last-known-good signed security snapshot on an agent.
package pki

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
)

var (
	ErrInvalidIdentity            = errors.New("invalid PKI storage identity")
	ErrPendingConflict            = errors.New("pending PKI enrollment conflicts with the requested identity")
	ErrPendingNotFound            = errors.New("pending PKI enrollment not found")
	ErrStagedRegistrationNotFound = errors.New("staged PKI registration response not found")
	ErrRenewalStateNotFound       = errors.New("PKI credential renewal state not found")
	ErrCredentialInvalid          = errors.New("tunnel credential is invalid")
	ErrSecurityInvalid            = errors.New("PKI security snapshot is invalid")
	ErrSecurityDowngrade          = errors.New("PKI security snapshot would downgrade durable state")
	ErrActiveCredential           = errors.New("active tunnel credential is unavailable")
	ErrUnsupportedDelta           = errors.New("PKI security snapshot delta is incomplete")
	ErrActivationCommitted        = errors.New("tunnel credential activation committed and requires reconciliation")
)

// CredentialInvalidReason classifies failures that callers must handle with
// different recovery paths. In particular, revocation requires explicit
// re-enrollment while expiry and signer lifecycle changes may use an
// authenticated renewal.
type CredentialInvalidReason string

const (
	CredentialInvalidRevokedIdentity    CredentialInvalidReason = "revoked_identity"
	CredentialInvalidRevokedSerial      CredentialInvalidReason = "revoked_serial"
	CredentialInvalidExpired            CredentialInvalidReason = "expired"
	CredentialInvalidNotYetValid        CredentialInvalidReason = "not_yet_valid"
	CredentialInvalidSignerLifecycle    CredentialInvalidReason = "signer_lifecycle"
	CredentialInvalidProfile            CredentialInvalidReason = "invalid_profile"
	securityTransitionRegistrationReset                         = "registration_trust_reset"
)

// CredentialInvalidError preserves ErrCredentialInvalid compatibility while
// exposing a stable reason through errors.As.
type CredentialInvalidError struct {
	Reason CredentialInvalidReason
	Detail string
}

func (e *CredentialInvalidError) Error() string {
	if e == nil || e.Detail == "" {
		return ErrCredentialInvalid.Error()
	}
	return fmt.Sprintf("%s: %s", ErrCredentialInvalid, e.Detail)
}

func (e *CredentialInvalidError) Unwrap() error { return ErrCredentialInvalid }

// EnrollmentSpec describes one local key/CSR owner. StorageIdentity is a
// stable, non-secret local directory name (for example "agent" or a listener
// ID); canonical IdentityID remains server-owned and is recorded only after
// enrollment succeeds. An empty DomainID and AgentID produce the deliberately
// empty CSR required for first registration of a new agent.
type EnrollmentSpec struct {
	StorageIdentity string
	DomainID        string
	AgentID         string
	Kind            string
	ListenerID      string
	Purpose         string
	KeyProfile      string
	DNSNames        []string
	IPAddresses     []string
}

// PendingEnrollment contains only replay-safe public request state. The
// private key is kept in the same identity's restricted pending directory and
// is never returned by this API.
type PendingEnrollment struct {
	Version              int                        `json:"version"`
	StorageIdentity      string                     `json:"storage_identity"`
	Request              model.PKIEnrollmentRequest `json:"request"`
	DomainID             string                     `json:"pki_domain_id,omitempty"`
	AgentID              string                     `json:"agent_id,omitempty"`
	KeyProfile           string                     `json:"key_profile,omitempty"`
	RequestFingerprint   string                     `json:"request_fingerprint_sha256"`
	PublicKeyFingerprint string                     `json:"public_key_fingerprint_sha256"`
	CreatedAt            time.Time                  `json:"created_at"`
}

// CredentialExpectation binds a public credential response to its intended
// local identity. It prevents a valid certificate for another agent/listener
// from being activated in this store.
type CredentialExpectation struct {
	DomainID    string   `json:"pki_domain_id"`
	AgentID     string   `json:"agent_id"`
	Kind        string   `json:"kind"`
	ListenerID  string   `json:"listener_id,omitempty"`
	Purpose     string   `json:"purpose"`
	DNSNames    []string `json:"dns_names,omitempty"`
	IPAddresses []string `json:"ip_addresses,omitempty"`
}

// RenewalState is the durable scheduling and recovery record for one storage
// identity. UpdatedAt is always stamped by Store's trusted clock; callers
// cannot override it by supplying an older value.
type RenewalState struct {
	Version                   int       `json:"version"`
	CredentialIdentity        string    `json:"credential_identity"`
	CredentialFingerprint     string    `json:"credential_fingerprint_sha256"`
	DueAt                     time.Time `json:"due_at"`
	FailureCount              int       `json:"failure_count"`
	NextAttemptAt             time.Time `json:"next_attempt_at,omitempty"`
	ReenrollmentRequired      bool      `json:"reenrollment_required"`
	Reason                    string    `json:"reason,omitempty"`
	PendingRejectionRequestID string    `json:"pending_rejection_request_id,omitempty"`
	PendingRejectionCode      string    `json:"pending_rejection_code,omitempty"`
	UpdatedAt                 time.Time `json:"updated_at"`
}

// ActivateRequest is the complete input for one atomic credential cutover.
// RequestID selects the already-durable private key and CSR.
type ActivateRequest struct {
	StorageIdentity string
	RequestID       string
	Credential      model.PKITunnelCredential
	Security        model.PKISecuritySnapshot
	Expectation     CredentialExpectation
}

// StagedRegistration is the sanitized public response written by the join
// helper beside a pending request. The control token is stored only in
// agent.env and is deliberately absent here.
type StagedRegistration struct {
	AgentID          string                    `json:"agent_id"`
	TunnelCredential model.PKITunnelCredential `json:"tunnel_credential"`
	SecuritySnapshot model.PKISecuritySnapshot `json:"security_snapshot"`
}

type CredentialManifest struct {
	Version              int                       `json:"version"`
	Generation           string                    `json:"generation"`
	RequestID            string                    `json:"request_id"`
	RequestFingerprint   string                    `json:"request_fingerprint_sha256"`
	Credential           model.PKITunnelCredential `json:"credential"`
	PKIDomainID          string                    `json:"pki_domain_id"`
	PKIEpoch             int64                     `json:"pki_epoch"`
	SecurityRevision     int64                     `json:"security_revision"`
	SecuritySnapshotHash string                    `json:"security_snapshot_sha256"`
	Expectation          CredentialExpectation     `json:"expectation"`
	ActivatedAt          time.Time                 `json:"activated_at"`
}

type ActivePointer struct {
	Version      int       `json:"version"`
	Generation   string    `json:"generation"`
	ManifestHash string    `json:"manifest_sha256"`
	ActivatedAt  time.Time `json:"activated_at"`
}

// CredentialMetadata is the serialization-safe view of an active generation.
// It deliberately contains no parsed key, signer, callback, or raw secret.
type CredentialMetadata struct {
	Manifest CredentialManifest        `json:"manifest"`
	Security model.PKISecuritySnapshot `json:"security"`
}

// activeCredential never crosses the pki package boundary. Relay consumers
// install it into a tls.Config through Store.InstallTLSCertificate instead of
// receiving key-bearing material directly.
type activeCredential struct {
	tlsCertificate tls.Certificate
	leaf           *x509.Certificate
	metadata       CredentialMetadata
}

// ActivationCommittedError reports an error after the active pointer was
// observed to reference the candidate generation. Callers must reload public
// metadata (and retry acknowledgement reconciliation) rather than assuming
// the previous generation remains active.
type ActivationCommittedError struct {
	Stage string
	Cause error
}

func (e *ActivationCommittedError) Error() string {
	if e == nil {
		return ErrActivationCommitted.Error()
	}
	if e.Cause == nil {
		return fmt.Sprintf("%s: %s", ErrActivationCommitted, e.Stage)
	}
	return fmt.Sprintf("%s at %s: %v", ErrActivationCommitted, e.Stage, e.Cause)
}

func (e *ActivationCommittedError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

func (e *ActivationCommittedError) Is(target error) bool {
	return target == ErrActivationCommitted
}

// SecurityState records the durably active signed snapshot. Hash is computed
// over the exact normalized wire value stored in Snapshot.
type SecurityState struct {
	Version     int                       `json:"version"`
	Hash        string                    `json:"sha256"`
	Snapshot    model.PKISecuritySnapshot `json:"snapshot"`
	ActivatedAt time.Time                 `json:"activated_at"`
	Transition  string                    `json:"transition,omitempty"`
}
