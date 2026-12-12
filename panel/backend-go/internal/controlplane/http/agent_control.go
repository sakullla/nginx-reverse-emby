package http

import (
	"context"
	"crypto/tls"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/controltunnel"
	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/pkicrypto"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

const agentControlReadinessAge = 5 * time.Minute

type agentControlRoutes struct {
	deps         Dependencies
	tls          *service.AgentControlTLS
	tunneled     bool
	mu           sync.Mutex
	observations map[string]agentControlObservation
}

type agentControlTunnelKey struct{}

func isAgentControlTunnel(ctx context.Context) bool {
	tunneled, _ := ctx.Value(agentControlTunnelKey{}).(bool)
	return tunneled
}

type agentControlRoute struct {
	path    string
	handler http.HandlerFunc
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
	routes := []agentControlRoute{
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
	for _, prefix := range []string{"/api", "/panel-api"} {
		panel.Handle(prefix+"/agents/register", d.legacyAgentControlHandler(d.handleRegisterAgent))
		for _, route := range routes {
			panel.Handle(prefix+route.path, d.legacyAgentControlHandler(route.handler))
		}
	}
	var carrier http.Handler
	var tunnel *agentControlRoutes
	if d.AgentControlTunnelTLS != nil && d.BindAgentControlTunnel != nil {
		tunnel = d.newAgentControlRoutes(d.AgentControlTunnelTLS, true)
		listener := controltunnel.NewListener()
		carrier = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if d.AgentControlMigration == nil || !d.AgentControlMigration.Enabled() {
				http.NotFound(w, r)
				return
			}
			listener.ServeHTTP(w, r)
		})
		// The panel listener usually sits behind the deployment's reverse
		// proxy. Tunneled agent connections inherit the carrier request's
		// peer address, so resolve the client IP the same way legacy panel
		// routes do; otherwise every tunneled agent reports the proxy address.
		panelCarrier := withForwardedPeer(carrier, d.Config.TrustForwardedHeaders)
		for _, prefix := range []string{"/api", "/panel-api"} {
			panel.Handle("POST "+prefix+controltunnel.Path, panelCarrier)
		}
		d.BindAgentControlTunnel(listener, tunnel.handler(routes, nil))
	}
	if d.AgentControlTLS != nil && d.BindAgentControlHandler != nil {
		control := d.newAgentControlRoutes(d.AgentControlTLS, false)
		d.BindAgentControlHandler(control.handler(routes, carrier))
		return control
	}
	return tunnel
}

// withForwardedPeer rewrites RemoteAddr to the trusted forwarded client
// address. The dedicated agent-control TLS listener keeps its socket peer.
func withForwardedPeer(next http.Handler, trustForwardedHeaders bool) http.Handler {
	if !trustForwardedHeaders {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := remoteIPFromRequest(r, true)
		if parsed := net.ParseIP(ip); parsed != nil {
			port := "0"
			if _, socketPort, err := net.SplitHostPort(r.RemoteAddr); err == nil {
				port = socketPort
			}
			r = r.Clone(r.Context())
			r.RemoteAddr = net.JoinHostPort(parsed.String(), port)
		}
		next.ServeHTTP(w, r)
	})
}

func (d Dependencies) newAgentControlRoutes(tls *service.AgentControlTLS, tunneled bool) *agentControlRoutes {
	d.Config.TrustForwardedHeaders = false
	return &agentControlRoutes{deps: d, tls: tls, tunneled: tunneled, observations: make(map[string]agentControlObservation)}
}

func (c *agentControlRoutes) handler(routes []agentControlRoute, carrier http.Handler) http.Handler {
	mux := http.NewServeMux()
	for _, prefix := range []string{"/api", "/panel-api"} {
		if carrier != nil {
			mux.Handle("POST "+prefix+controltunnel.Path, carrier)
		}
		mux.HandleFunc("HEAD "+prefix+"/agent-control/bootstrap", func(w http.ResponseWriter, r *http.Request) {
			if r.TLS == nil || !r.TLS.HandshakeComplete {
				writeJSON(w, http.StatusForbidden, errorPayload("Agent enrollment requires TLS"))
				return
			}
			w.WriteHeader(http.StatusNoContent)
		})
		mux.HandleFunc("POST "+prefix+"/agent-control/bootstrap", c.bootstrap)
		mux.Handle("GET "+prefix+"/agent-control/check", c.authenticate(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		})))
		for _, route := range routes {
			mux.Handle(prefix+route.path, c.authenticate(route.handler))
		}
	}
	if !c.tunneled {
		return mux
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mux.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), agentControlTunnelKey{}, true)))
	})
}

func (d Dependencies) agentControlMode() pkicrypto.TransportMode {
	if d.AgentControlTransportPolicy != nil {
		return d.AgentControlTransportPolicy.Mode()
	}
	mode, _ := pkicrypto.ParseTransportMode(string(d.Config.ControlTransportMode))
	return mode
}

func (d Dependencies) effectiveAgentControlMode(ctx context.Context) (pkicrypto.TransportMode, error) {
	mode := d.agentControlMode()
	if mode == pkicrypto.TransportStrict || d.AgentControlMigration == nil {
		return mode, nil
	}
	allowed, err := d.AgentControlMigration.LegacyAllowed(ctx)
	if err != nil {
		return "", err
	}
	if !allowed {
		return pkicrypto.TransportStrict, nil
	}
	return pkicrypto.TransportCompat, nil
}

func (d Dependencies) legacyAgentControlHandler(handler http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mode, err := d.effectiveAgentControlMode(r.Context())
		if err != nil {
			writeJSON(w, http.StatusServiceUnavailable, errorPayload("Agent control migration state unavailable"))
			return
		}
		if mode == pkicrypto.TransportStrict {
			writeJSON(w, http.StatusForbidden, errorPayload("remote Agent control requires authenticated TLS"))
			return
		}
		if d.AgentControlLegacyContext != nil {
			ctx, cancel := context.WithCancel(r.Context())
			defer cancel()
			path := r.URL.Path
			done := make(chan struct{})
			stop := context.AfterFunc(d.AgentControlLegacyContext, func() {
				defer close(done)
				cancel()
				if strings.HasSuffix(path, "/agents/task-stream") || strings.HasSuffix(path, "/agents/task-session") {
					controller := http.NewResponseController(w)
					_ = controller.SetReadDeadline(time.Now())
					_ = controller.SetWriteDeadline(time.Now())
				}
			})
			defer func() {
				if !stop() {
					<-done
				}
			}()
			r = r.WithContext(ctx)
		}
		handler(w, r)
	})
}

func (c *agentControlRoutes) bootstrap(w http.ResponseWriter, r *http.Request) {
	if r.TLS == nil || !r.TLS.HandshakeComplete {
		writeJSON(w, http.StatusForbidden, errorPayload("Agent enrollment requires TLS"))
		return
	}
	mode, err := c.deps.effectiveAgentControlMode(r.Context())
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, errorPayload("Agent control migration state unavailable"))
		return
	}
	if mode == pkicrypto.TransportStrict {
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
			if err := c.tls.CheckServerHandshake(ctx, handshake, time.Now()); err != nil {
				return storage.AgentControlCertificate{}, err
			}
			return c.tls.Authenticate(ctx, state, agent.ID)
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
		if c.tunneled && c.deps.AgentControlMigration != nil {
			c.deps.AgentControlMigration.ObserveHandshake(service.ControlMigrationHandshake{
				AgentID: agent.ID, CertificateID: certificate.ID,
				Strict: observation.StrictReady, Server: handshake, ValidUntil: validUntil,
			})
		}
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
	authority, profile, err := c.tls.ActiveAuthority(r.Context())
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
			c.tls.CurrentCertificate(r.Context(), agentID, observation.serial, observation.certificateID, now)
		observations[agentID] = observation
	}
	mode := c.deps.agentControlMode()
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
