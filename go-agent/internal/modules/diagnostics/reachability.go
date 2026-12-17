package diagnostics

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/control"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/relay"
)

type literalDialObservation struct {
	statusCode   int
	tcpConnected bool
	err          error
}

type tcpDialObservation struct {
	elapsed time.Duration
	err     error
}

const (
	probeModeHTTP = "http"
	probeModeTCP  = "tcp"

	// probeResultMode is both the payload field selecting the probe and the
	// result field echoing it for tcp probes.
	probeResultMode = "mode"
	// probeResultLatencyMS is the TCP connect duration in milliseconds.
	probeResultLatencyMS = "latency_ms"
)

func (h *DiagnosticHandler) probeBackendReachability(ctx context.Context, payload map[string]any) (map[string]any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	request, err := probeReachabilityPayload(payload)
	if err != nil {
		return nil, err
	}
	if request.mode == probeModeTCP {
		return h.probeTCPReachability(ctx, request)
	}
	if request.hasListener {
		return h.probeRelayHopReachability(ctx, request.target, request.listenerID)
	}
	return h.probeLiteralReachability(ctx, request.target)
}

// probeTCPReachability answers whether a port-service backend accepts a TCP
// connection. A completed connect is the whole evidence; no payload is sent.
func (h *DiagnosticHandler) probeTCPReachability(ctx context.Context, request reachabilityRequest) (map[string]any, error) {
	address, reason := inspectTCPTarget(request.target)
	if reason != "" {
		result := h.reachabilityResult(request.target, request.listenerID, request.hasListener, control.ProbeStatusUntested, 0, reason)
		result[probeResultMode] = probeModeTCP
		return result, nil
	}
	if request.hasListener {
		result, err := h.probeRelayHopReachability(ctx, request.target, request.listenerID)
		if result != nil {
			result[probeResultMode] = probeModeTCP
		}
		return result, err
	}
	observation := h.dialTCP(ctx, address)
	if observation.err != nil && errors.Is(observation.err, context.Canceled) && ctx.Err() != nil {
		return nil, observation.err
	}
	status := control.ProbeStatusConnected
	detail := ""
	if observation.err != nil {
		status = control.ProbeStatusNetworkError
		detail = observation.err.Error()
	}
	result := h.reachabilityResult(request.target, 0, false, status, 0, detail)
	result[probeResultMode] = probeModeTCP
	result[probeResultLatencyMS] = durationMilliseconds(observation.elapsed)
	return result, nil
}

func (h *DiagnosticHandler) probeLiteralReachability(ctx context.Context, target string) (map[string]any, error) {
	parsed, reason := inspectLiteralTarget(target)
	if reason != "" {
		return h.reachabilityResult(target, 0, false, control.ProbeStatusUntested, 0, reason), nil
	}
	observation := h.dialLiteral(ctx, parsed)
	if observation.err != nil && errors.Is(observation.err, context.Canceled) && ctx.Err() != nil {
		return nil, observation.err
	}
	status, code := classifyLiteralDial(observation)
	detail := ""
	if status == control.ProbeStatusNetworkError && observation.err != nil {
		detail = observation.err.Error()
	}
	if status == control.ProbeStatusUntested {
		detail = "dial evidence is incomplete"
	}
	return h.reachabilityResult(target, 0, false, status, code, detail), nil
}

func (h *DiagnosticHandler) probeRelayHopReachability(ctx context.Context, target string, listenerID int) (map[string]any, error) {
	snapshot, err := h.loadSnapshot()
	if err != nil {
		return nil, err
	}
	listener, found := findRelayListener(snapshot.RelayListeners, listenerID)
	if !found {
		return h.reachabilityResult(target, listenerID, true, control.ProbeStatusUntested, 0, "relay listener is not in the applied snapshot"), nil
	}
	if !listener.Enabled {
		return h.reachabilityResult(target, listenerID, true, control.ProbeStatusUntested, 0, "relay listener is disabled"), nil
	}
	if err := relay.ValidateListener(listener); err != nil {
		// Keep the existing trust check. A failed check is not dial evidence and
		// must not be rewritten as connected or bypassed.
		return h.reachabilityResult(target, listenerID, true, control.ProbeStatusUntested, 0, "relay listener failed trust validation"), nil
	}
	host, port := model.RelayListenerDialEndpoint(listener)
	if strings.TrimSpace(host) == "" || port <= 0 {
		return h.reachabilityResult(target, listenerID, true, control.ProbeStatusUntested, 0, "relay listener dial endpoint is incomplete"), nil
	}
	provider := h.relayMaterial()
	if provider == nil {
		return h.reachabilityResult(target, listenerID, true, control.ProbeStatusUntested, 0, "relay trust material is unavailable"), nil
	}
	hop := relay.Hop{
		Address:    net.JoinHostPort(host, strconv.Itoa(port)),
		ServerName: reachabilityServerName(listener, host),
		Listener:   listener,
	}
	timings, probeErr := h.dialHop(ctx, hop, provider)
	if probeErr != nil && errors.Is(probeErr, context.Canceled) && ctx.Err() != nil {
		return nil, probeErr
	}
	status, detail := classifyRelayHopDial(listenerID, timings, probeErr)
	return h.reachabilityResult(target, listenerID, true, status, 0, detail), nil
}

func (h *DiagnosticHandler) reachabilityResult(target string, listenerID int, hasListener bool, status string, httpCode int, detail string) map[string]any {
	result := map[string]any{
		control.ProbeResultAgentID:   "",
		control.ProbeResultTarget:    target,
		control.ProbeResultCheckedAt: h.currentTime().Format(time.RFC3339Nano),
		control.ProbeResultStatus:    status,
	}
	if h != nil {
		result[control.ProbeResultAgentID] = h.nodeID
	}
	if hasListener {
		result[control.ProbeResultRelayListenerID] = listenerID
	}
	if status == control.ProbeStatusHTTPStatus {
		result[control.ProbeResultHTTPStatusCode] = httpCode
	}
	if detail != "" && status != control.ProbeStatusHTTPStatus && status != control.ProbeStatusConnected {
		result[control.ProbeResultError] = detail
	}
	return result
}

func (h *DiagnosticHandler) currentTime() time.Time {
	if h != nil && h.now != nil {
		return h.now().UTC()
	}
	return time.Now().UTC()
}

func (h *DiagnosticHandler) reachabilityTimeout() time.Duration {
	if h != nil && h.probeTimeout > 0 {
		return h.probeTimeout
	}
	if h != nil && h.httpProber != nil && h.httpProber.timeout > 0 {
		return h.httpProber.timeout
	}
	return 5 * time.Second
}

func (h *DiagnosticHandler) dialLiteral(ctx context.Context, target *url.URL) literalDialObservation {
	probe := probeLiteralHTTP
	if h != nil && h.probeLiteral != nil {
		probe = h.probeLiteral
	}
	return probe(ctx, target, h.reachabilityTimeout())
}

func (h *DiagnosticHandler) dialTCP(ctx context.Context, address string) tcpDialObservation {
	probe := probeLiteralTCP
	if h != nil && h.probeTCP != nil {
		probe = h.probeTCP
	}
	return probe(ctx, address, h.reachabilityTimeout())
}

func (h *DiagnosticHandler) dialHop(ctx context.Context, hop relay.Hop, provider relay.TLSMaterialProvider) ([]relay.ProbeTiming, error) {
	probe := probeExistingRelayHop
	if h != nil && h.probeHop != nil {
		probe = h.probeHop
	}
	return probe(ctx, hop, provider)
}

func (h *DiagnosticHandler) relayMaterial() relay.TLSMaterialProvider {
	if h == nil {
		return nil
	}
	if h.httpProber != nil && h.httpProber.relayProvider != nil {
		return h.httpProber.relayProvider
	}
	if h.tcpProber != nil && h.tcpProber.relayProvider != nil {
		return h.tcpProber.relayProvider
	}
	return nil
}

type reachabilityRequest struct {
	target      string
	mode        string
	listenerID  int
	hasListener bool
}

func probeReachabilityPayload(payload map[string]any) (reachabilityRequest, error) {
	if payload == nil {
		return reachabilityRequest{}, errors.New("target_url is required")
	}
	raw, _ := payload["target_url"].(string)
	target := strings.TrimSpace(raw)
	if target == "" {
		return reachabilityRequest{}, errors.New("target_url is required")
	}
	mode, err := probeReachabilityMode(payload)
	if err != nil {
		return reachabilityRequest{}, err
	}
	request := reachabilityRequest{target: target, mode: mode}
	value, ok := payload["relay_listener_id"]
	if !ok || value == nil {
		return request, nil
	}
	listenerID, err := positivePayloadID(value)
	if err != nil {
		return reachabilityRequest{}, fmt.Errorf("invalid relay_listener_id: %w", err)
	}
	request.listenerID = listenerID
	request.hasListener = true
	return request, nil
}

// probeReachabilityMode defaults to http so payloads without mode keep the
// original literal HTTP probe.
func probeReachabilityMode(payload map[string]any) (string, error) {
	value, ok := payload[probeResultMode]
	if !ok || value == nil {
		return probeModeHTTP, nil
	}
	raw, ok := value.(string)
	if !ok {
		return "", fmt.Errorf("invalid mode type %T", value)
	}
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", probeModeHTTP:
		return probeModeHTTP, nil
	case probeModeTCP:
		return probeModeTCP, nil
	default:
		return "", fmt.Errorf("unsupported mode %q", raw)
	}
}

// inspectTCPTarget accepts host:port or tcp://host:port and returns the dial
// address. Anything else is not enough to dial and stays untested.
func inspectTCPTarget(raw string) (string, string) {
	const reason = "target_url is not a literal tcp address"
	address := raw
	if strings.Contains(raw, "://") {
		parsed, err := url.Parse(raw)
		if err != nil || parsed == nil || !strings.EqualFold(parsed.Scheme, probeModeTCP) || parsed.User != nil ||
			(parsed.Path != "" && parsed.Path != "/") || parsed.RawQuery != "" || parsed.Fragment != "" {
			return "", reason
		}
		address = parsed.Host
	}
	host, portText, err := net.SplitHostPort(address)
	if err != nil || strings.TrimSpace(host) == "" {
		return "", reason
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		return "", reason
	}
	return net.JoinHostPort(host, strconv.Itoa(port)), ""
}

func durationMilliseconds(elapsed time.Duration) float64 {
	if elapsed <= 0 {
		return 0
	}
	return float64(elapsed.Microseconds()) / 1000
}

func positivePayloadID(value any) (int, error) {
	switch typed := value.(type) {
	case int:
		return requirePositiveID(typed)
	case int32:
		return requirePositiveID(int(typed))
	case int64:
		if typed <= 0 || typed > math.MaxInt {
			return 0, errors.New("must be a positive integer")
		}
		return int(typed), nil
	case float64:
		if math.Trunc(typed) != typed || typed <= 0 || typed > float64(math.MaxInt) {
			return 0, errors.New("must be a positive integer")
		}
		return int(typed), nil
	case string:
		parsed, err := strconv.Atoi(strings.TrimSpace(typed))
		if err != nil {
			return 0, errors.New("must be a positive integer")
		}
		return requirePositiveID(parsed)
	default:
		return 0, errors.New("must be a positive integer")
	}
}

func requirePositiveID(id int) (int, error) {
	if id <= 0 {
		return 0, errors.New("must be a positive integer")
	}
	return id, nil
}

func inspectLiteralTarget(raw string) (*url.URL, string) {
	parsed, err := url.Parse(raw)
	if err != nil || parsed == nil {
		return nil, "target_url is not a literal http url"
	}
	switch strings.ToLower(parsed.Scheme) {
	case "http", "https":
	default:
		return nil, "target_url is not a literal http url"
	}
	if parsed.Hostname() == "" {
		return nil, "target_url is not a literal http url"
	}
	return parsed, ""
}

// classifyLiteralDial keeps an HTTP status distinct from both network failure
// and a connected dial. TCP without a status code is incomplete evidence.
func classifyLiteralDial(observation literalDialObservation) (string, int) {
	if observation.statusCode > 0 {
		return control.ProbeStatusHTTPStatus, observation.statusCode
	}
	if observation.err != nil {
		return control.ProbeStatusNetworkError, 0
	}
	if observation.tcpConnected {
		return control.ProbeStatusUntested, 0
	}
	return control.ProbeStatusUntested, 0
}

const relayProbeNoDialEvidence = "relay probe did not obtain dial evidence"

func classifyRelayHopDial(listenerID int, timings []relay.ProbeTiming, err error) (string, string) {
	if err != nil {
		if relayProbeLacksDialEvidence(err) {
			return control.ProbeStatusUntested, relayUntestedDetail(err)
		}
		return control.ProbeStatusNetworkError, err.Error()
	}
	for _, timing := range timings {
		if timing.ToListenerID == listenerID && timing.LatencyMS > 0 && strings.TrimSpace(timing.To) == "" {
			return control.ProbeStatusConnected, ""
		}
	}
	return control.ProbeStatusUntested, relayProbeNoDialEvidence
}

// relayUntestedDetail keeps a trust-binding failure distinguishable from a hop
// that produced no dial timing. Both stay untested; only the missing timing
// uses the shared sentence.
func relayUntestedDetail(err error) string {
	if relayTrustBindingFailure(err) {
		if detail := strings.TrimSpace(err.Error()); detail != "" {
			return detail
		}
		return "relay trust binding failed"
	}
	return relayProbeNoDialEvidence
}

func relayTrustBindingFailure(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	for _, marker := range []string{
		"bind relay tunnel security",
		"tls material provider is required",
		"tunnel trust root",
		"tunnel credential",
		"pki_mtls",
	} {
		if strings.Contains(message, marker) {
			return true
		}
	}
	return false
}

func relayProbeLacksDialEvidence(err error) bool {
	if err == nil {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return false
	}
	message := strings.ToLower(err.Error())
	for _, marker := range []string{
		"bind relay tunnel security",
		"tls material provider is required",
		"relay chain is required",
		"relay hop listener",
		"relay hop address is required",
		"unsupported network",
		"unsupported tls_mode",
		"pki_mtls",
	} {
		if strings.Contains(message, marker) {
			return true
		}
	}
	return false
}

func probeLiteralHTTP(ctx context.Context, target *url.URL, timeout time.Duration) literalDialObservation {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	var tcpConnected atomic.Bool
	dialer := &net.Dialer{Timeout: timeout}
	// Dial target_url's host and port directly. Control-plane HTTP_PROXY is for
	// external fetches; a proxy status must not be recorded as this target's HTTP status.
	transport := &http.Transport{
		Proxy: nil,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			conn, err := dialer.DialContext(ctx, network, addr)
			if err == nil {
				tcpConnected.Store(true)
			}
			return conn, err
		},
		ForceAttemptHTTP2:     false,
		DisableKeepAlives:     true,
		TLSHandshakeTimeout:   timeout,
		ResponseHeaderTimeout: timeout,
	}
	client := &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return literalDialObservation{err: err, tcpConnected: tcpConnected.Load()}
	}
	response, err := client.Do(request)
	if response != nil {
		defer response.Body.Close()
		if response.StatusCode > 0 {
			_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
			return literalDialObservation{statusCode: response.StatusCode, tcpConnected: true}
		}
	}
	return literalDialObservation{err: err, tcpConnected: tcpConnected.Load()}
}

// probeLiteralTCP dials the address directly, without any environment proxy,
// and closes the connection as soon as the handshake completes.
func probeLiteralTCP(ctx context.Context, address string, timeout time.Duration) tcpDialObservation {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	dialer := &net.Dialer{Timeout: timeout}
	start := time.Now()
	conn, err := dialer.DialContext(ctx, "tcp", address)
	elapsed := time.Since(start)
	if err != nil {
		return tcpDialObservation{elapsed: elapsed, err: err}
	}
	_ = conn.Close()
	return tcpDialObservation{elapsed: elapsed}
}

// probeExistingRelayHop reuses the relay probe for one existing hop. An empty
// target keeps ProbePath from dialing a backend past that hop.
func probeExistingRelayHop(ctx context.Context, hop relay.Hop, provider relay.TLSMaterialProvider) ([]relay.ProbeTiming, error) {
	network, target, chain := relayHopProbeRequest(hop)
	return diagnosticRelayProbePath(ctx, network, target, chain, provider)
}

func relayHopProbeRequest(hop relay.Hop) (string, string, []relay.Hop) {
	return "tcp", "", []relay.Hop{hop}
}

func reachabilityServerName(listener model.RelayListener, fallback string) string {
	if host := strings.TrimSpace(listener.PublicHost); host != "" {
		return host
	}
	return fallback
}

func findRelayListener(listeners []model.RelayListener, listenerID int) (model.RelayListener, bool) {
	for _, listener := range listeners {
		if listener.ID == listenerID {
			return listener, true
		}
	}
	return model.RelayListener{}, false
}
