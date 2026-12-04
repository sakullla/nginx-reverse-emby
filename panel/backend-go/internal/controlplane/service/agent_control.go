package service

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/pkicrypto"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

type agentControlStore interface {
	ListAgentControlAuthorities(context.Context) ([]storage.PKIAuthorityRow, error)
	LoadAgentControlCertificate(context.Context, string) (storage.AgentControlCertificate, error)
}

type remoteAgentIdentityKey struct{}

// WithRemoteAgentIdentity pins subsequent control token lookups in this
// request to the agent whose TLS credential was already authenticated.
func WithRemoteAgentIdentity(ctx context.Context, agentID string) context.Context {
	return context.WithValue(ctx, remoteAgentIdentityKey{}, agentID)
}

const agentControlTunnelIdentityPath = "/control-plane/agent-control-tunnel"

type AgentControlTLS struct {
	mode     pkicrypto.TransportMode
	policy   *pkicrypto.TransportPolicy
	tunneled bool
	hostname string
	store    agentControlStore
	signer   PKIEnrollmentAuthoritySigner

	mu                sync.Mutex
	serverAuthorityID string
	serverCertificate *tls.Certificate
	connections       sync.Map
}

type agentControlHandshakeKey struct{}

// AgentControlHandshake records the local identity selected at negotiation.
// crypto/tls exposes the peer chain in ConnectionState but not the local one.
type AgentControlHandshake struct {
	At              time.Time
	AuthorityID     string
	AuthoritySHA256 string
	ValidUntil      time.Time
	StrictChain     bool
	Strict          bool
}

type agentControlTLSConnection struct {
	proof atomic.Pointer[AgentControlHandshake]
}

// FenceCompatibility closes connections whose recorded handshake no longer
// meets the committed policy, so multiplexed clients can negotiate again.
func (s *AgentControlTLS) FenceCompatibility() {
	s.connections.Range(func(key, value any) bool {
		current := value.(*agentControlTLSConnection)
		if proof := current.proof.Load(); proof != nil && !proof.Strict {
			_ = key.(net.Conn).Close()
		}
		return true
	})
}

func (s *AgentControlTLS) ConnContext(ctx context.Context, conn net.Conn) context.Context {
	if tlsConn, ok := conn.(*tls.Conn); ok {
		handshake := new(agentControlTLSConnection)
		s.connections.Store(tlsConn.NetConn(), handshake)
		return context.WithValue(ctx, agentControlHandshakeKey{}, handshake)
	}
	return ctx
}

func (s *AgentControlTLS) ConnState(conn net.Conn, state http.ConnState) {
	if state == http.StateClosed || state == http.StateHijacked {
		if tlsConn, ok := conn.(*tls.Conn); ok {
			s.connections.Delete(tlsConn.NetConn())
		}
	}
}

func AgentControlHandshakeFromContext(ctx context.Context) AgentControlHandshake {
	if connection, ok := ctx.Value(agentControlHandshakeKey{}).(*agentControlTLSConnection); ok {
		if proof := connection.proof.Load(); proof != nil {
			return *proof
		}
	}
	return AgentControlHandshake{}
}

func ValidateAgentControlBootstrapCSR(encoded string, mode pkicrypto.TransportMode) error {
	csr, err := parsePKIEnrollmentCSR(encoded)
	if err != nil {
		return err
	}
	if mode == pkicrypto.TransportStrict && csr.keyProfile != pkicrypto.MLDSA65 {
		return fmt.Errorf("%w: strict Agent enrollment requires an ML-DSA-65 CSR", ErrPKIEnrollmentCSR)
	}
	return nil
}

func NewAgentControlTLS(mode pkicrypto.TransportMode, hostname string, store agentControlStore, signer PKIEnrollmentAuthoritySigner) *AgentControlTLS {
	return &AgentControlTLS{mode: mode, hostname: hostname, store: store, signer: signer}
}

// NewAgentControlTunnelTLS uses the internal PKI domain identity. The outer
// panel address can be shared by HTTP, HTTPS and TLS-terminating proxies.
func NewAgentControlTunnelTLS(policy *pkicrypto.TransportPolicy, store agentControlStore, signer PKIEnrollmentAuthoritySigner) *AgentControlTLS {
	return &AgentControlTLS{policy: policy, tunneled: true, store: store, signer: signer}
}

// SetTransportPolicy supplies the live floor before the listener starts.
func (s *AgentControlTLS) SetTransportPolicy(policy *pkicrypto.TransportPolicy) {
	s.policy = policy
}

func (s *AgentControlTLS) transportMode() pkicrypto.TransportMode {
	if s.policy != nil {
		return s.policy.Mode()
	}
	return s.mode
}

func (s *AgentControlTLS) strictRequired(ctx context.Context) (bool, error) {
	if s.transportMode() == pkicrypto.TransportStrict {
		return true, nil
	}
	store, ok := s.store.(interface {
		LoadPKITransportMigration(context.Context) (storage.PKITransportMigrationState, error)
	})
	if !ok {
		return false, nil
	}
	state, err := store.LoadPKITransportMigration(ctx)
	return state.StrictCommittedAt != nil, err
}

func (s *AgentControlTLS) Config() *tls.Config {
	base := &tls.Config{
		MinVersion:             tls.VersionTLS12,
		ClientAuth:             tls.VerifyClientCertIfGiven,
		SessionTicketsDisabled: true,
		NextProtos:             []string{"h2", "http/1.1"},
	}
	if s.tunneled {
		base.MinVersion = tls.VersionTLS13
	}
	base.GetConfigForClient = func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
		authorities, active, err := s.authorities(hello.Context())
		if err != nil {
			return nil, err
		}
		certificate, err := s.serverLeaf(hello.Context(), active)
		if err != nil {
			return nil, err
		}
		now := time.Now()
		roots := x509.NewCertPool()
		for _, authority := range authorities {
			if !agentControlAuthorityUsable(authority.Status, authority.RetireDeadline, now) {
				continue
			}
			root, err := parsePKIAuthorityCertificate(authority.CertificatePEM)
			if err != nil {
				return nil, err
			}
			roots.AddCert(root)
		}
		config := base.Clone()
		config.GetConfigForClient = nil
		config.Certificates = []tls.Certificate{*certificate}
		config.ClientCAs = roots
		requireStrict, err := s.strictRequired(hello.Context())
		if err != nil {
			return nil, err
		}
		if requireStrict {
			pkicrypto.ApplyStrictTLS(config)
		}
		value, tracked := s.connections.Load(hello.Conn)
		config.VerifyConnection = func(state tls.ConnectionState) error {
			strictChain := pkicrypto.KeyProfile(certificate.Leaf.PublicKey) == pkicrypto.MLDSA65
			verification := pkicrypto.ValidateStrictNegotiation(state)
			if len(state.PeerCertificates) > 0 {
				verification = pkicrypto.ValidateStrictConnection(state)
			}
			strict := strictChain && verification == nil
			if tracked {
				connection := value.(*agentControlTLSConnection)
				connection.proof.Store(&AgentControlHandshake{
					At: time.Now().UTC(), AuthorityID: active.ID, AuthoritySHA256: active.FingerprintSHA256,
					ValidUntil: certificate.Leaf.NotAfter, StrictChain: strictChain, Strict: strict,
				})
			}
			if (requireStrict || s.transportMode() == pkicrypto.TransportStrict) && !strict {
				if verification != nil {
					return verification
				}
				return errors.New("strict Agent control requires the current post-quantum server chain")
			}
			return nil
		}
		return config, nil
	}
	return base
}

func (s *AgentControlTLS) CheckServerHandshake(ctx context.Context, handshake AgentControlHandshake, now time.Time) error {
	if handshake.At.IsZero() || !now.Before(handshake.ValidUntil) {
		return fmt.Errorf("%w: Agent control server certificate expired or unrecorded", ErrAgentUnauthorized)
	}
	strict, err := s.strictRequired(ctx)
	if err != nil {
		return err
	}
	if strict && !handshake.Strict {
		return fmt.Errorf("%w: Agent control handshake does not meet strict requirements", ErrAgentUnauthorized)
	}
	authorities, err := s.store.ListAgentControlAuthorities(ctx)
	if err != nil {
		return err
	}
	for _, authority := range authorities {
		if authority.ID == handshake.AuthorityID && authority.FingerprintSHA256 == handshake.AuthoritySHA256 &&
			!now.Before(authority.NotBefore) && now.Before(authority.NotAfter) &&
			agentControlAuthorityUsable(authority.Status, authority.RetireDeadline, now) {
			return nil
		}
	}
	return fmt.Errorf("%w: Agent control server authority is no longer trusted", ErrAgentUnauthorized)
}

func (s *AgentControlTLS) CurrentCertificate(ctx context.Context, agentID, serial, certificateID string, now time.Time) bool {
	row, err := s.store.LoadAgentControlCertificate(ctx, serial)
	return err == nil && row.AgentID == agentID && row.ID == certificateID && row.CurrentCertificate == row.ID &&
		row.Status == storage.PKICertificateStatusActive && !now.Before(row.NotBefore) && now.Before(row.NotAfter) &&
		agentControlAuthorityUsable(row.AuthorityStatus, row.AuthorityDeadline, now)
}

func (s *AgentControlTLS) ActiveAuthority(ctx context.Context) (storage.PKIAuthorityRow, string, error) {
	_, active, err := s.authorities(ctx)
	if err != nil {
		return active, "", err
	}
	root, err := parsePKIAuthorityCertificate(active.CertificatePEM)
	if err != nil {
		return active, "", err
	}
	return active, pkicrypto.KeyProfile(root.PublicKey), nil
}

func (s *AgentControlTLS) authorities(ctx context.Context) ([]storage.PKIAuthorityRow, storage.PKIAuthorityRow, error) {
	rows, err := s.store.ListAgentControlAuthorities(ctx)
	if err != nil {
		return nil, storage.PKIAuthorityRow{}, fmt.Errorf("load Agent control trust: %w", err)
	}
	for _, row := range rows {
		if row.Status == "active" {
			return rows, row, nil
		}
	}
	return nil, storage.PKIAuthorityRow{}, errors.New("Agent control has no active PKI authority")
}

func (s *AgentControlTLS) serverLeaf(ctx context.Context, authority storage.PKIAuthorityRow) (*tls.Certificate, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	if s.serverCertificate != nil && s.serverAuthorityID == authority.ID && s.serverCertificate.Leaf.NotAfter.After(now.Add(time.Minute)) {
		return s.serverCertificate, nil
	}
	root, err := parsePKIAuthorityCertificate(authority.CertificatePEM)
	if err != nil {
		return nil, err
	}
	profile := pkicrypto.KeyProfile(root.PublicKey)
	if s.transportMode() == pkicrypto.TransportStrict && profile != pkicrypto.MLDSA65 {
		return nil, fmt.Errorf("strict Agent control requires an ML-DSA-65 active authority (generation %d)", authority.Generation)
	}
	signer, err := s.signer.LoadSigner(ctx, authority)
	if err != nil {
		return nil, fmt.Errorf("issue Agent control server certificate: %w", err)
	}
	key, err := pkicrypto.GenerateKey(profile, rand.Reader)
	if err != nil {
		return nil, err
	}
	identityPath := "/control-plane"
	if s.tunneled {
		identityPath = agentControlTunnelIdentityPath
	}
	binding := pkiIdentityBinding{
		DomainID: authority.PKIDomainID,
		Purpose:  storage.PKICertificatePurposeServer,
		URI:      &url.URL{Scheme: "spiffe", Host: authority.PKIDomainID, Path: identityPath},
	}
	if !s.tunneled {
		if ip := net.ParseIP(s.hostname); ip != nil {
			binding.IPAddresses = []net.IP{ip}
		} else {
			binding.DNSNames = []string{s.hostname}
		}
	}
	issued, err := issuePKIIdentityCertificate(rand.Reader, now, 24*time.Hour, authority, false, signer,
		parsedPKIEnrollmentCSR{request: &x509.CertificateRequest{PublicKey: key.Public()}}, binding)
	if err != nil {
		return nil, fmt.Errorf("issue Agent control server certificate: %w", err)
	}
	leaf, err := parsePKIAuthorityCertificate(issued.CertificatePEM)
	if err != nil {
		return nil, err
	}
	s.serverAuthorityID = authority.ID
	s.serverCertificate = &tls.Certificate{Certificate: [][]byte{leaf.Raw, root.Raw}, PrivateKey: key, Leaf: leaf}
	return s.serverCertificate, nil
}

func (s *AgentControlTLS) Authenticate(ctx context.Context, state tls.ConnectionState, agentID string) (storage.AgentControlCertificate, error) {
	if s.transportMode() == pkicrypto.TransportStrict {
		if err := pkicrypto.ValidateStrictConnection(state); err != nil {
			return storage.AgentControlCertificate{}, err
		}
	}
	if len(state.VerifiedChains) == 0 || len(state.PeerCertificates) == 0 {
		return storage.AgentControlCertificate{}, errors.New("verified Agent certificate required")
	}
	leaf := state.PeerCertificates[0]
	row, err := s.store.LoadAgentControlCertificate(ctx, strings.ToLower(leaf.SerialNumber.Text(16)))
	if err != nil {
		return storage.AgentControlCertificate{}, err
	}
	now := time.Now()
	if row.AgentID != agentID {
		return storage.AgentControlCertificate{}, fmt.Errorf("%w: certificate owner differs from token owner", ErrAgentUnauthorized)
	}
	if now.Before(leaf.NotBefore) || !now.Before(leaf.NotAfter) || now.Before(row.NotBefore) || !now.Before(row.NotAfter) ||
		!agentControlAuthorityUsable(row.AuthorityStatus, row.AuthorityDeadline, now) {
		return storage.AgentControlCertificate{}, fmt.Errorf("%w: certificate validity or authority lifecycle", ErrAgentUnauthorized)
	}
	if row.Status != storage.PKICertificateStatusActive || row.ID != row.CurrentCertificate {
		// An interrupted enrollment response must remain replayable using the
		// preceding credential until the replacement is durably acknowledged.
		var acknowledgement storage.PKISecurityAcknowledgement
		if row.Acknowledgement != "" {
			if err := json.Unmarshal([]byte(row.Acknowledgement), &acknowledgement); err != nil {
				return storage.AgentControlCertificate{}, err
			}
		}
		if row.Status != storage.PKICertificateStatusSuperseded || row.SupersededByID == nil ||
			*row.SupersededByID != row.CurrentCertificate || acknowledgement.CertificateID == row.CurrentCertificate {
			return storage.AgentControlCertificate{}, fmt.Errorf("%w: certificate is superseded or inactive", ErrAgentUnauthorized)
		}
	}
	binding, err := newPKIIdentityBinding(row.PKIDomainID, storage.PKIIdentityKindAgent, row.AgentID, "", storage.PKICertificatePurposeClient, nil, nil)
	if err != nil || len(leaf.URIs) != 1 || leaf.URIs[0].String() != binding.URI.String() ||
		len(leaf.ExtKeyUsage) != 1 || leaf.ExtKeyUsage[0] != x509.ExtKeyUsageClientAuth {
		return storage.AgentControlCertificate{}, fmt.Errorf("%w: certificate URI or client purpose", ErrAgentUnauthorized)
	}
	canonical, err := parsePKIAuthorityCertificate(row.CertificatePEM)
	if err != nil || !bytes.Equal(canonical.Raw, leaf.Raw) {
		return storage.AgentControlCertificate{}, fmt.Errorf("%w: certificate does not match canonical enrollment", ErrAgentUnauthorized)
	}
	for _, chain := range state.VerifiedChains {
		if len(chain) < 2 {
			continue
		}
		authority := chain[len(chain)-1]
		if now.Before(authority.NotBefore) || !now.Before(authority.NotAfter) {
			continue
		}
		fingerprint := sha256.Sum256(authority.Raw)
		if strings.EqualFold(hex.EncodeToString(fingerprint[:]), row.AuthoritySHA256) &&
			(s.mode != pkicrypto.TransportStrict || pkicrypto.ValidateMLDSAChain(chain) == nil) {
			return row, nil
		}
	}
	return storage.AgentControlCertificate{}, fmt.Errorf("%w: verified chain does not match the enrolled authority", ErrAgentUnauthorized)
}

func agentControlAuthorityUsable(status string, deadline *time.Time, now time.Time) bool {
	return status == "active" || status == "prepared" || status == "retiring" && deadline != nil && now.Before(*deadline)
}
