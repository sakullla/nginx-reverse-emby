package http

import (
	"context"
	"crypto/tls"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/pkicrypto"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

const agentControlReadinessAge = 5 * time.Minute

type agentControlRoutes struct {
	deps         Dependencies
	mu           sync.Mutex
	observations map[string]agentControlObservation
}

type agentControlObservation struct {
	Version     uint16    `json:"tls_version,omitempty"`
	Group       string    `json:"group,omitempty"`
	Signature   string    `json:"client_signature,omitempty"`
	Generation  int64     `json:"client_generation,omitempty"`
	LastSeen    time.Time `json:"last_seen,omitempty"`
	StrictReady bool      `json:"strict_ready"`
	HandshakeAt time.Time `json:"handshake_at,omitempty"`

	certificateID string
	serial        string
	handshake     service.AgentControlHandshake
	validUntil    time.Time
}

func (d Dependencies) registerAgentControlRoutes(panel *http.ServeMux) *agentControlRoutes {
	routes := []struct {
		path    string
		handler http.HandlerFunc
	}{
		{"/agents/heartbeat", d.handleHeartbeat},
		{"/agent-revisions/pull", d.handleRemoteRevisionPull},
		{"/agent-revisions/{revision}/start", d.handleRemoteRevisionStart},
		{"/agent-revisions/{revision}/report", d.handleRemoteRevisionReport},
		{"/agent-plugin-artifacts/{artifactID}", d.handleAgentPluginArtifact},
		{"/agent-dataset-artifacts/{artifactID}", d.handleAgentDatasetArtifact},
		{"/agent-plugin-secrets/redeem", d.handleAgentPluginSecretRedemption},
		{"/agents/task-session", d.handleAgentTaskSession},
		{"/agents/task-stream", d.handleAgentTaskStream},
		{"/agent-tasks/{taskID}/updates", d.handleAgentTaskUpdate},
	}
	strict := d.Config.ControlTransportMode == pkicrypto.TransportStrict
	control := &agentControlRoutes{deps: d, observations: make(map[string]agentControlObservation)}
	control.deps.Config.TrustForwardedHeaders = false
	tlsMux := http.NewServeMux()
	for _, prefix := range []string{"/api", "/panel-api"} {
		panel.Handle(prefix+"/agents/register", legacyAgentControlHandler(strict, d.handleRegisterAgent))
		for _, route := range routes {
			panel.Handle(prefix+route.path, legacyAgentControlHandler(strict, route.handler))
		}
		if d.AgentControlTLS == nil {
			continue
		}
		tlsMux.HandleFunc("HEAD "+prefix+"/agent-control/bootstrap", func(w http.ResponseWriter, r *http.Request) {
			if r.TLS == nil || !r.TLS.HandshakeComplete {
				writeJSON(w, http.StatusForbidden, errorPayload("Agent enrollment requires TLS"))
				return
			}
			w.WriteHeader(http.StatusNoContent)
		})
		tlsMux.HandleFunc("POST "+prefix+"/agent-control/bootstrap", control.bootstrap)
		tlsMux.Handle("GET "+prefix+"/agent-control/check", control.authenticate(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		})))
		for _, route := range routes {
			tlsMux.Handle(prefix+route.path, control.authenticate(route.handler))
		}
	}
	if d.AgentControlTLS == nil || d.BindAgentControlHandler == nil {
		return nil
	}
	d.BindAgentControlHandler(tlsMux)
	return control
}

func legacyAgentControlHandler(strict bool, handler http.HandlerFunc) http.Handler {
	if !strict {
		return handler
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusForbidden, errorPayload("remote Agent control requires the dedicated TLS endpoint"))
	})
}

func (c *agentControlRoutes) bootstrap(w http.ResponseWriter, r *http.Request) {
	if r.TLS == nil || !r.TLS.HandshakeComplete {
		writeJSON(w, http.StatusForbidden, errorPayload("Agent enrollment requires TLS"))
		return
	}
	if c.deps.Config.ControlTransportMode == pkicrypto.TransportStrict {
		if err := pkicrypto.ValidateStrictNegotiation(*r.TLS); err != nil {
			writeJSON(w, http.StatusForbidden, errorPayload("Agent enrollment requires a strict TLS handshake"))
			return
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	c.deps.registerAgent(w, r, true)
}

func (c *agentControlRoutes) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS == nil || !r.TLS.HandshakeComplete || len(r.TLS.VerifiedChains) == 0 {
			writeJSON(w, http.StatusUnauthorized, errorPayload("a verified Agent client certificate is required"))
			return
		}
		agent, ok := c.deps.authenticateAgentRequest(w, r)
		if !ok {
			return
		}
		if agent.IsLocal || agent.ID == c.deps.Config.LocalAgentID {
			writeJSON(w, http.StatusForbidden, errorPayload("embedded Agent identity is not a remote credential"))
			return
		}
		state := *r.TLS
		handshake := service.AgentControlHandshakeFromContext(r.Context())
		verify := func(ctx context.Context) (storage.AgentControlCertificate, error) {
			if err := c.deps.AgentControlTLS.CheckServerHandshake(ctx, handshake, time.Now()); err != nil {
				return storage.AgentControlCertificate{}, err
			}
			return c.deps.AgentControlTLS.Authenticate(ctx, state, agent.ID)
		}
		certificate, err := verify(r.Context())
		if err != nil {
			log.Printf("[agent-control] rejected Agent %q at %s, TLS group %s: %v", agent.ID, c.deps.Config.AgentControlHostname, r.TLS.CurveID, err)
			writeJSON(w, http.StatusForbidden, errorPayload("Agent client certificate is not authorized for this token"))
			return
		}
		validUntil := agentControlCertificateDeadline(state, handshake, certificate)
		observation := agentControlObservation{
			Version: state.Version, Group: state.CurveID.String(), Signature: state.PeerCertificates[0].SignatureAlgorithm.String(),
			Generation: certificate.CAGeneration, LastSeen: time.Now().UTC(),
			HandshakeAt: handshake.At, StrictReady: handshake.StrictChain && pkicrypto.ValidateStrictConnection(state) == nil,
			certificateID: certificate.ID, serial: certificate.SerialHex, handshake: handshake, validUntil: validUntil,
		}
		c.mu.Lock()
		// A pooled connection using older trust cannot erase a more recent
		// handshake performed by an explicit readiness check.
		if !c.observations[agent.ID].HandshakeAt.After(observation.HandshakeAt) {
			c.observations[agent.ID] = observation
		}
		c.mu.Unlock()
		ctx := service.WithRemoteAgentIdentity(r.Context(), agent.ID)
		ctx = withAgentControlTaskTrust(ctx, validUntil, func(ctx context.Context) error {
			_, err := verify(ctx)
			return err
		})
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func agentControlCertificateDeadline(state tls.ConnectionState, handshake service.AgentControlHandshake, certificate storage.AgentControlCertificate) time.Time {
	deadline := handshake.ValidUntil
	for _, chain := range state.VerifiedChains {
		for _, peer := range chain {
			if peer.NotAfter.Before(deadline) {
				deadline = peer.NotAfter
			}
		}
	}
	if certificate.AuthorityDeadline != nil && certificate.AuthorityDeadline.Before(deadline) {
		deadline = *certificate.AuthorityDeadline
	}
	return deadline
}

func (c *agentControlRoutes) status(w http.ResponseWriter, r *http.Request) {
	agents, err := c.deps.AgentService.List(r.Context())
	if err != nil {
		status, payload := mapServiceError(err)
		writeJSON(w, status, payload)
		return
	}
	authority, profile, err := c.deps.AgentControlTLS.ActiveAuthority(r.Context())
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, errorPayload("Agent control PKI authority is unavailable"))
		return
	}
	observations := make(map[string]agentControlObservation)
	c.mu.Lock()
	for _, agent := range agents {
		if !agent.IsLocal && agent.ID != c.deps.Config.LocalAgentID {
			observations[agent.ID] = c.observations[agent.ID]
		}
	}
	c.mu.Unlock()
	now := time.Now()
	for agentID, observation := range observations {
		observation.StrictReady = observation.strictReadyFor(authority, profile, now) &&
			c.deps.AgentControlTLS.CurrentCertificate(r.Context(), agentID, observation.serial, observation.certificateID, now)
		observations[agentID] = observation
	}
	mode, _ := pkicrypto.ParseTransportMode(string(c.deps.Config.ControlTransportMode))
	writeJSON(w, http.StatusOK, map[string]any{
		"mode": mode, "hostname": c.deps.Config.AgentControlHostname, "ca_generation": authority.Generation,
		"ca_sha256": authority.FingerprintSHA256, "ca_profile": profile, "agents": observations,
	})
}

func (o agentControlObservation) strictReadyFor(authority storage.PKIAuthorityRow, profile string, now time.Time) bool {
	return o.StrictReady && !o.HandshakeAt.After(now) && profile == pkicrypto.MLDSA65 && o.handshake.AuthorityID == authority.ID &&
		strings.EqualFold(o.handshake.AuthoritySHA256, authority.FingerprintSHA256) && !now.Before(authority.NotBefore) &&
		now.Before(authority.NotAfter) && now.Before(o.validUntil) && now.Sub(o.HandshakeAt) < agentControlReadinessAge
}
