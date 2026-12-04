package app

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/control"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	modulepki "github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/pki"
	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/pkicrypto"
)

const maxAgentEnrollmentJSON = 1 << 20

// EnrollAgentControl uses the local pending-key journal and returns the public
// registration response to the installer, which persists the token separately.
func EnrollAgentControl(ctx context.Context, input io.Reader, output io.Writer, replacePending bool) error {
	cfg := model.Default()
	cfg.MasterURL = strings.TrimSpace(os.Getenv("NRE_MASTER_URL"))
	if err := cfg.LoadAgentControlEnv(); err != nil {
		return err
	}
	if dataDir := strings.TrimSpace(os.Getenv("NRE_DATA_DIR")); dataDir != "" {
		cfg.DataDir = dataDir
	}
	if cfg.AgentControlCASHA256 == "" {
		return errors.New("NRE_AGENT_CONTROL_CA_SHA256 is required for independently trusted Agent enrollment")
	}
	_, adopted, err := pkicrypto.RestoreAgentControlMigration(cfg.DataDir)
	if err != nil {
		return err
	}
	policy, err := pkicrypto.NewTransportPolicy(cfg.DataDir, cfg.ControlTransportMode, adopted)
	if err != nil {
		return err
	}
	var payload map[string]json.RawMessage
	if err := json.NewDecoder(io.LimitReader(input, maxAgentEnrollmentJSON)).Decode(&payload); err != nil || payload == nil {
		return errors.New("invalid Agent enrollment input")
	}
	var registerToken, agentID string
	if err := json.Unmarshal(payload["register_token"], &registerToken); err != nil || strings.TrimSpace(registerToken) == "" {
		return errors.New("a one-time Agent enrollment token is required")
	}
	if raw, exists := payload["agent_id"]; exists {
		if err := json.Unmarshal(raw, &agentID); err != nil {
			return errors.New("invalid Agent enrollment identity")
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	transportTLS := control.AgentTLS{Endpoint: cfg.AgentControlURL, RootPin: cfg.AgentControlCASHA256, Mode: policy.Mode()}
	var tunnel *control.AgentPOSTTunnel
	var client *http.Client
	const bootstrapPath = "/api/agent-control/bootstrap"
	endpoint := cfg.AgentControlURL + bootstrapPath
	if cfg.AgentControlURL == "" {
		tunnel, err = control.NewAgentPOSTTunnel(cfg.MasterURL, cfg.HTTPTransport, nil)
		if err != nil {
			return err
		}
		defer tunnel.CloseIdleConnections()
		transportTLS.Tunneled = true
		client = tunnel.Client(transportTLS.Config)
		endpoint = tunnel.RequestURL(bootstrapPath)
	} else {
		client = control.NewAgentControlClient(cfg.HTTPTransport, transportTLS.Config())
	}
	defer client.CloseIdleConnections()
	discovery, err := http.NewRequestWithContext(ctx, http.MethodHead, endpoint, nil)
	if err != nil {
		return err
	}
	peer, err := client.Do(discovery)
	if err != nil {
		return fmt.Errorf("confirm pinned Agent control endpoint: %w", err)
	}
	_ = peer.Body.Close()
	if peer.StatusCode != http.StatusNoContent || peer.TLS == nil || len(peer.TLS.PeerCertificates) < 2 {
		return errors.New("the verified Agent control endpoint does not support enrollment")
	}
	server := peer.TLS.PeerCertificates[0]
	domain := server.URIs[0].Host
	profile := pkicrypto.KeyProfile(server.PublicKey)
	if profile == "" {
		return errors.New("the Agent control endpoint has an unsupported PKI profile")
	}

	store, err := modulepki.NewStore(cfg.DataDir)
	if err != nil {
		return err
	}
	spec := modulepki.EnrollmentSpec{
		StorageIdentity: remoteAgentPKIStorageIdentity,
		Kind:            model.PKIIdentityKindAgent, Purpose: model.PKICertificatePurposeClient, KeyProfile: profile,
	}
	if agentID = strings.TrimSpace(agentID); agentID != "" {
		spec.AgentID, spec.DomainID = agentID, domain
	}
	existing, err := store.LoadPending(spec.StorageIdentity)
	switch {
	case err == nil:
		if existing.AgentID == "" && !replacePending {
			// A crash after writing agent.env can expose the assigned ID before
			// the anonymous response sidecar is published. Replay its same CSR.
			spec.AgentID, spec.DomainID = "", ""
		}
		if replacePending && (existing.AgentID != spec.AgentID || existing.DomainID != spec.DomainID || existing.KeyProfile != profile) {
			if err := store.RejectPendingEnrollment(existing.StorageIdentity, existing.Request.RequestID, "bootstrap_reenrollment"); err != nil {
				return err
			}
		}
	case !errors.Is(err, modulepki.ErrPendingNotFound):
		return err
	}
	pending, err := store.PrepareEnrollment(ctx, spec)
	if err != nil {
		return err
	}
	payload["agent_id"], _ = json.Marshal(pending.AgentID)
	payload["pki_enrollment_request_id"], _ = json.Marshal(pending.Request.RequestID)
	payload["tunnel_csr_pem"], _ = json.Marshal(pending.Request.CSRPEM)
	delete(payload, "pki_security_ack")
	if replacePending {
		// The enrollment transaction preserves a still-valid token or issues a
		// replacement when revocation cleared it.
		delete(payload, "agent_token")
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("register Agent control credential: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("Agent enrollment failed: %s", response.Status)
	}
	encoded, err := io.ReadAll(io.LimitReader(response.Body, maxAgentEnrollmentJSON+1))
	if err != nil || len(encoded) > maxAgentEnrollmentJSON {
		return errors.New("Agent enrollment response exceeds the allowed size or could not be read")
	}
	var reply struct {
		PKI       model.PKIRegistrationReply        `json:"pki"`
		Migration *pkicrypto.SignedControlMigration `json:"control_migration,omitempty"`
	}
	if err := json.Unmarshal(encoded, &reply); err != nil {
		return errors.New("invalid Agent enrollment response")
	}
	security := reply.PKI.SecuritySnapshot
	if reply.PKI.AgentID == "" || reply.PKI.AgentToken == "" || security.PKIDomainID != domain ||
		(pending.AgentID != "" && pending.AgentID != reply.PKI.AgentID) {
		return errors.New("Agent enrollment response identity does not match the verified endpoint")
	}
	pinnedSigner := false
	for _, root := range security.TrustRoots {
		pinnedSigner = pinnedSigner || root.Generation == security.SignerGeneration && strings.EqualFold(root.FingerprintSHA256, cfg.AgentControlCASHA256)
	}
	if !pinnedSigner {
		return errors.New("Agent enrollment snapshot was not signed by the pinned CA")
	}
	var material tls.Config
	if err := store.InstallPendingRegistrationClientCertificate(modulepki.ActivateRequest{
		StorageIdentity: pending.StorageIdentity, RequestID: pending.Request.RequestID,
		Credential: reply.PKI.TunnelCredential, Security: security,
		Expectation: modulepki.CredentialExpectation{
			DomainID: domain, AgentID: reply.PKI.AgentID, Kind: model.PKIIdentityKindAgent, Purpose: model.PKICertificatePurposeClient,
		},
	}, &material); err != nil {
		return err
	}
	transportTLS.ClientCert = material.GetClientCertificate
	if tunnel == nil {
		if err := probeAgentControl(ctx, transportTLS, cfg.HTTPTransport, reply.PKI.AgentToken); err != nil {
			return fmt.Errorf("verify newly enrolled Agent control credential: %w", err)
		}
	} else {
		if reply.Migration == nil {
			return errors.New("tunneled enrollment did not return a signed Agent control offer")
		}
		offer, err := verifyAgentControlMigration(*reply.Migration, security, reply.PKI.AgentID)
		if err != nil || offer.Notice().Phase != pkicrypto.ControlMigrationOffer {
			return errors.Join(err, errors.New("tunneled enrollment offer could not be verified"))
		}
		probe := tunnel.Client(transportTLS.Config)
		defer probe.CloseIdleConnections()
		if err := checkAgentControl(ctx, probe, tunnel.RequestURL(agentControlCheckPath), reply.PKI.AgentToken); err != nil {
			return fmt.Errorf("verify newly enrolled Agent control credential: %w", err)
		}
		if err := pkicrypto.PersistAgentControlMigration(cfg.DataDir, tunnel.BaseURL(), offer); err != nil {
			return fmt.Errorf("persist newly enrolled Agent control tunnel: %w", err)
		}
	}
	_, err = output.Write(encoded)
	return err
}
