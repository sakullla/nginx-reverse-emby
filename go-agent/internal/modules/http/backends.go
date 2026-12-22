package http

import (
	"context"
	"errors"
	"fmt"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	moduleegress "github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/egress"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/relay"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	pluginrpc "github.com/sakullla/nginx-reverse-emby/go-agent/internal/plugins/rpc"
	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

func (e *routeEntry) transportForRequest(req *http.Request) *http.Transport {
	class := model.ClassifyHTTPRequest(req)
	if ruleUsesRelay(e.rule) {
		if class == model.TrafficClassBulk && e.relayBulkTransport != nil {
			return e.relayBulkTransport
		}
		if class == model.TrafficClassInteractive && e.relayInteractiveTransport != nil {
			return e.relayInteractiveTransport
		}
		return e.transport
	}
	if class == model.TrafficClassBulk && e.directBulkTransport != nil {
		return e.directBulkTransport
	}
	if class == model.TrafficClassInteractive && e.directInteractiveTransport != nil {
		return e.directInteractiveTransport
	}
	return e.transport
}

func (e *routeEntry) sameBackendRetryMaxAttempts(req *http.Request) int {
	if req == nil || !isRetrySafeMethod(req.Method) {
		return 1
	}
	attempts := e.resilience.SameBackendRetryAttempts + 1
	if attempts < 1 {
		return 1
	}
	return attempts
}

func (e *routeEntry) observeSuccessfulBackend(candidate httpCandidate, req *http.Request, address string, headerLatency time.Duration, totalDuration time.Duration, bytesTransferred int64) {
	if e == nil || e.backendCache == nil {
		return
	}
	if totalDuration <= 0 {
		totalDuration = headerLatency
	}
	transferDuration := totalDuration - headerLatency
	if transferDuration < 0 {
		transferDuration = 0
	}
	if candidate.backendObservationKey != "" {
		e.backendCache.ObserveBackendSuccess(candidate.backendObservationKey, headerLatency, transferDuration, bytesTransferred)
	}
	if ruleUsesRelay(e.rule) {
		if selectedAddress, selectedPath := selectedRelaySelectionFromContext(requestContext(req)); selectedAddress != "" {
			if len(selectedPath) == 0 {
				selectedPath = candidate.relayChain
			}
			selectedKey := model.RelayBackoffKey(selectedPath, selectedAddress)
			e.backendCache.ObserveTransferSuccess(selectedKey, headerLatency, transferDuration, bytesTransferred)
		}
	}
	if bytesTransferred > 0 {
		e.backendCache.ObserveTransferSuccess(address, headerLatency, transferDuration, bytesTransferred)
		return
	}
	e.backendCache.ObserveSuccess(address, headerLatency)
}

func (e *routeEntry) markCandidateFailure(candidate httpCandidate, req *http.Request, address string) {
	if e == nil || e.backendCache == nil {
		return
	}
	if ruleUsesRelay(e.rule) {
		if selectedAddress, selectedPath := selectedRelaySelectionFromContext(requestContext(req)); selectedAddress != "" {
			if len(selectedPath) == 0 {
				selectedPath = candidate.relayChain
			}
			e.backendCache.MarkFailure(model.RelayBackoffKey(selectedPath, selectedAddress))
			e.closeRelayIdleConnections()
			return
		}
		if len(e.rule.RelayLayers) > 0 {
			return
		}
	}
	e.backendCache.MarkFailure(address)
}

func (e *routeEntry) closeRelayIdleConnections() {
	if e == nil || !ruleUsesRelay(e.rule) {
		return
	}
	for _, transport := range []*http.Transport{e.transport, e.relayInteractiveTransport, e.relayBulkTransport} {
		if transport != nil {
			transport.CloseIdleConnections()
		}
	}
}

func isRetrySafeMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
		return true
	default:
		return false
	}
}

type httpCandidate struct {
	target                *url.URL
	dialAddress           string
	backendHost           string
	backendObservationKey string
	relayChain            []int
	provider              HTTPBackendProvider
	providerKey           string
	probeBackoff          bool
}

// A selection plan is immutable after the route generation is published.
// The candidate's URL is cloned when constructing each outbound request.
type backendSelection struct {
	order []model.Candidate
	byID  map[string][]configuredHTTPBackend
}

type configuredHTTPBackend struct {
	index           int
	candidate       httpCandidate
	endpoint        model.Endpoint
	relayBackoffKey string
}

func newBackendSelection(targets []httpBackend, rule model.HTTPRule, scope string) backendSelection {
	plan := backendSelection{
		order: make([]model.Candidate, 0, len(targets)),
		byID:  make(map[string][]configuredHTTPBackend, len(targets)),
	}
	for index, target := range targets {
		id := target.providerKey
		backend := configuredHTTPBackend{index: index, candidate: httpCandidate{
			target: target.target, backendHost: target.backendHost,
			provider: target.provider, providerKey: target.providerKey,
			backendObservationKey: target.providerKey,
		}}
		if target.provider == nil {
			id = model.StableBackendID(target.target.String())
			backend.candidate.backendObservationKey = model.BackendObservationKey(scope, id)
			if ruleUsesRelay(rule) {
				// The final hop resolves the configured hostname.
				backend.candidate.dialAddress = httpBackendDialAddress(target.target)
				backend.relayBackoffKey = model.RelayBackoffKeyForLayers(nil, rule.RelayLayers, backend.candidate.dialAddress)
			} else {
				backend.endpoint = model.Endpoint{Host: target.target.Hostname(), Port: portWithDefault(target.target)}
			}
		}
		plan.order = append(plan.order, model.Candidate{Address: id})
		plan.byID[id] = append(plan.byID[id], backend)
	}
	return plan
}

func (e *routeEntry) candidates(ctx context.Context) ([]httpCandidate, error) {
	if e.backendCache == nil {
		return nil, fmt.Errorf("backend cache is required")
	}

	order := e.backends.order
	if len(order) > 1 {
		order = e.backendCache.Order(e.selectionScope, e.rule.LoadBalancing.Strategy, order)
	}
	out := make([]httpCandidate, 0, len(order))
	var probe httpCandidate
	add := func(candidate httpCandidate, backoffKey string) {
		if e.backendCache.IsInBackoff(backoffKey) {
			if probe.target == nil {
				probe = candidate
			}
			return
		}
		out = append(out, candidate)
	}
	// Colliding stable IDs (e.g. case-sensitive URL paths) retain their
	// configured relative order, even when round-robin rotates the IDs.
	used := map[string]int{}
	for _, id := range order {
		group := e.backends.byID[id.Address]
		backend := &group[0]
		if len(group) > 1 {
			backend = &group[used[id.Address]]
			used[id.Address]++
		}
		if e.health != nil && e.health.Isolated(e.rule.ID, backend.index) {
			continue
		}
		switch {
		case backend.candidate.provider != nil:
			out = append(out, backend.candidate)
		case backend.relayBackoffKey != "":
			add(backend.candidate, backend.relayBackoffKey)
		default:
			resolved, err := e.backendCache.Resolve(ctx, backend.endpoint)
			if err != nil {
				if ctx != nil && ctx.Err() != nil && errors.Is(err, ctx.Err()) {
					return nil, ctx.Err()
				}
				continue
			}
			if len(resolved) > 1 {
				resolved = e.backendCache.PreferResolvedCandidates(resolved)
			}
			for _, endpoint := range resolved {
				candidate := backend.candidate
				candidate.dialAddress = endpoint.Address
				add(candidate, endpoint.Address)
			}
		}
	}
	if len(out) == 0 && probe.target != nil {
		// Probe the best-ranked backed-off candidate if no healthy one remains.
		probe.probeBackoff = true
		out = append(out, probe)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no healthy backend candidates for %s", e.rule.FrontendURL)
	}
	return out, nil
}

// HTTP/2 flow-control windows bound one stream's rate to window/RTT. Go's
// default 4 MiB stream window caps a long-haul or relayed HTTPS backend at
// about 24 MiB/s with a 160 ms round trip, well below the path capacity.
// Larger windows only buffer data the downstream client has not yet read.
const (
	backendHTTP2StreamWindow     = 16 << 20
	backendHTTP2ConnectionWindow = 64 << 20
)

func tuneBackendHTTP2(transport *http.Transport) {
	if transport.HTTP2 == nil {
		transport.HTTP2 = &http.HTTP2Config{}
	}
	if transport.HTTP2.MaxReceiveBufferPerStream < backendHTTP2StreamWindow {
		transport.HTTP2.MaxReceiveBufferPerStream = backendHTTP2StreamWindow
	}
	if transport.HTTP2.MaxReceiveBufferPerConnection < backendHTTP2ConnectionWindow {
		transport.HTTP2.MaxReceiveBufferPerConnection = backendHTTP2ConnectionWindow
	}
}

func cloneDefaultTransport() *http.Transport {
	transport := &http.Transport{}
	if base, ok := http.DefaultTransport.(*http.Transport); ok {
		transport = base.Clone()
	}
	tuneBackendHTTP2(transport)
	return transport
}

func cloneTransport(base *http.Transport) *http.Transport {
	if base != nil {
		transport := base.Clone()
		tuneBackendHTTP2(transport)
		return transport
	}
	return cloneDefaultTransport()
}

func NewSharedTransport() *http.Transport {
	transport := cloneDefaultTransport()
	transport.MaxIdleConns = 256
	transport.MaxIdleConnsPerHost = 128
	transport.MaxConnsPerHost = 64
	transport.ReadBufferSize = 32 * 1024
	transport.WriteBufferSize = 32 * 1024
	transport.IdleConnTimeout = 90 * time.Second
	transport.ResponseHeaderTimeout = 30 * time.Second
	transport.ForceAttemptHTTP2 = true
	dialer := &net.Dialer{
		Timeout:   30 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		return dialer.DialContext(ctx, network, dialAddressFromContext(ctx, addr))
	}
	return transport
}

func newEgressTransports(rule model.HTTPRule, dialer moduleegress.Dialer, base *http.Transport) (*http.Transport, *http.Transport, *http.Transport, error) {
	transport, err := newEgressTransport(rule, dialer, base)
	if err != nil {
		return nil, nil, nil, err
	}
	interactive, bulk := NewClassedDirectTransports(base)
	configureEgressTransport(interactive, rule, dialer)
	configureEgressTransport(bulk, rule, dialer)
	return transport, interactive, bulk, nil
}

func newEgressTransport(rule model.HTTPRule, dialer moduleegress.Dialer, base *http.Transport) (*http.Transport, error) {
	transport := cloneTransport(base)
	configureEgressTransport(transport, rule, dialer)
	return transport, nil
}

func configureEgressTransport(transport *http.Transport, rule model.HTTPRule, dialer moduleegress.Dialer) {
	configureEgressTransportWithFinalHop(transport, rule, dialer, nil)
}

func configureEgressTransportWithFinalHop(transport *http.Transport, rule model.HTTPRule, dialer moduleegress.Dialer, finalHopDialer relay.FinalHopDialer) {
	if transport == nil {
		return
	}
	transport.DialTLS = nil
	transport.DialTLSContext = nil
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		target := dialAddressFromContext(ctx, address)
		if finalHopDialer != nil && rule.EgressProfileID != nil && *rule.EgressProfileID > 0 {
			return finalHopDialer.DialTCP(ctx, target, rule.EgressProfileID)
		}
		return dialer.DialTCP(ctx, target, rule.EgressProfileID)
	}
}

func validateHTTPRuleEgressProfile(rule model.HTTPRule, dialer moduleegress.Dialer) error {
	_, err := httpRuleEgressProfile(rule, dialer)
	return err
}

func httpRuleEgressProfile(rule model.HTTPRule, dialer moduleegress.Dialer) (model.EgressProfile, error) {
	if rule.EgressProfileID == nil || *rule.EgressProfileID <= 0 {
		return model.EgressProfile{Type: "direct", Enabled: true}, nil
	}
	profile, _, err := dialer.Resolver.Resolve(rule.EgressProfileID, "tcp")
	if err != nil {
		return model.EgressProfile{}, err
	}
	return profile, nil
}

type httpBackendProviderResolutionError struct{ reason string }

func (err *httpBackendProviderResolutionError) Error() string {
	return "HTTP backend provider " + err.reason
}

func parseHTTPBackends(rule model.HTTPRule, providers HTTPBackendProviderResolver, expectedGeneration string) ([]httpBackend, error) {
	rawBackends := rule.Backends
	backendsOut := make([]httpBackend, 0, len(rawBackends))
	for _, entry := range rawBackends {
		if entry.Kind == pluginsdk.HTTPBackendKindPluginProvider {
			if entry.PluginProvider == nil || providers == nil {
				return nil, &httpBackendProviderResolutionError{reason: "generation is unavailable"}
			}
			handle, found := providers.Resolve(entry.PluginProvider.InstanceID, entry.PluginProvider.ProviderID)
			if !found || handle == nil {
				return nil, &httpBackendProviderResolutionError{reason: "handle is unavailable"}
			}
			if handle.InstanceID() != entry.PluginProvider.InstanceID || handle.ProviderID() != entry.PluginProvider.ProviderID {
				return nil, &httpBackendProviderResolutionError{reason: "handle identity mismatch"}
			}
			if expectedGeneration == "" || handle.Generation() != expectedGeneration {
				return nil, &httpBackendProviderResolutionError{reason: "handle generation mismatch"}
			}
			key := pluginrpc.ProviderObservationKey(entry.PluginProvider.InstanceID, entry.PluginProvider.ProviderID)
			backendsOut = append(backendsOut, httpBackend{target: pluginrpc.ProviderSyntheticURL(entry.PluginProvider.InstanceID, entry.PluginProvider.ProviderID),
				backendHost: "", provider: handle, providerKey: key})
			continue
		}
		rawURL := strings.TrimSpace(entry.URL)
		if rawURL == "" {
			continue
		}
		target, err := url.Parse(rawURL)
		if err != nil {
			return nil, err
		}
		backendsOut = append(backendsOut, httpBackend{
			target:      target,
			backendHost: normalizeURLAuthority(target),
		})
	}
	return backendsOut, nil
}

func isBackendRetryable(req *http.Request, err error) bool {
	if err == nil {
		return false
	}
	if req != nil && req.Context().Err() != nil {
		return false
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.ErrClosedPipe) {
		return true
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) {
		return true
	}
	var timeoutErr interface{ Timeout() bool }
	if errors.As(err, &timeoutErr) && timeoutErr.Timeout() {
		return true
	}
	return false
}

func backendRetryError(req *http.Request, err error) error {
	if req != nil {
		if ctxErr := req.Context().Err(); ctxErr != nil {
			return ctxErr
		}
	}
	return err
}

type startedResponseError struct {
	err error
}

func (e *startedResponseError) Error() string {
	if e == nil || e.err == nil {
		return ""
	}
	return e.err.Error()
}

func (e *startedResponseError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.err
}

func newStartedResponseError(err error) error {
	if err == nil {
		return nil
	}
	var startedErr *startedResponseError
	if errors.As(err, &startedErr) {
		return err
	}
	return &startedResponseError{err: err}
}

func portWithDefault(target *url.URL) int {
	return model.PortWithDefault(target)
}

func addressWithDefaultPort(target *url.URL) string {
	return model.AddressWithDefaultPort(target)
}

func httpBackendDialAddress(target *url.URL) string {
	return model.AddressWithDefaultPort(target)
}

func defaultPort(scheme string) int {
	return model.DefaultPort(scheme)
}

func defaultPortString(scheme string) string {
	return model.DefaultPortString(scheme)
}
