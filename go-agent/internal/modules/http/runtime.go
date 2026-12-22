package http

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/ingress"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/neterr"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/observability"
)

type Runtime struct {
	health            observability.HealthGroup
	mu                sync.Mutex
	bindings          []string
	servers           []*http.Server
	http3Servers      []*http3ServerHandle
	listeners         []net.Listener
	ingressLeases     []*httpIngressLease
	tracker           *httpSessionTracker
	ingress           *httpIngressManager
	handlers          map[string]*generationHTTPHandler
	stagedActivations []*httpIngressActivation
	stageOnce         sync.Once
	stageErr          error
	published         atomic.Bool
	closeOnce         sync.Once
	drainOnce         sync.Once
	closeErr          error
	drainTimeout      time.Duration
}

const defaultHTTPGenerationDrainTimeout = 10 * time.Minute

type runtimeListenerSpec struct {
	address        string
	bindingKey     string
	scheme         string
	hostnames      []string
	listener       model.HTTPListener
	redirectRoutes []synthesizedRedirectRoute
}

func ValidateRules(ctx context.Context, rules []model.HTTPRule, relayListeners []model.RelayListener, providers Providers) error {
	_, err := buildRuntimeListenerSpecs(ctx, rules, relayListeners, providers)
	return err
}

func BindingKeys(ctx context.Context, rules []model.HTTPRule, relayListeners []model.RelayListener, providers Providers) ([]string, error) {
	specs, err := buildRuntimeListenerSpecs(ctx, rules, relayListeners, providers)
	if err != nil {
		return nil, err
	}

	keys := make([]string, 0, len(specs))
	for _, spec := range specs {
		keys = append(keys, spec.bindingKey)
	}
	return keys, nil
}

func Start(ctx context.Context, rules []model.HTTPRule, relayListeners []model.RelayListener, providers Providers) (*Runtime, error) {
	return StartWithResources(ctx, rules, relayListeners, providers, nil, nil, false)
}

func StartWithResources(
	ctx context.Context,
	rules []model.HTTPRule,
	relayListeners []model.RelayListener,
	providers Providers,
	backendCache *model.Cache,
	sharedTransport *http.Transport,
	http3Enabled bool,
) (*Runtime, error) {
	return StartWithResourcesAndOptions(ctx, rules, relayListeners, providers, backendCache, sharedTransport, http3Enabled, StreamResilienceOptions{})
}

func StartWithResourcesAndOptions(
	ctx context.Context,
	rules []model.HTTPRule,
	relayListeners []model.RelayListener,
	providers Providers,
	backendCache *model.Cache,
	sharedTransport *http.Transport,
	http3Enabled bool,
	resilience StreamResilienceOptions,
) (*Runtime, error) {
	specs, err := buildRuntimeListenerSpecs(ctx, rules, relayListeners, providers)
	if err != nil {
		return nil, err
	}
	if backendCache == nil {
		backendCache = model.NewCache(model.BackendCacheConfig{})
	}
	if sharedTransport == nil {
		sharedTransport = NewSharedTransport()
	}
	servers := make([]*Server, 0, len(specs))
	for _, spec := range specs {
		server, err := newServerWithOptions(spec.listener, relayListeners, providers, backendCache, sharedTransport, resilience, serverBuildOptions{
			redirectRoutes: spec.redirectRoutes,
			globalHTTP3:    http3Enabled,
		})
		if err != nil {
			return nil, err
		}
		servers = append(servers, server)
	}

	runtime := &Runtime{
		bindings: make([]string, 0, len(specs)),
	}
	for _, srv := range servers {
		if err := runtime.registerHealth(srv); err != nil {
			return nil, err
		}
	}
	for idx, spec := range specs {
		baseListener, err := listenRuntimeSpecTCP(ctx, spec, providers)
		if err != nil {
			_ = runtime.Close()
			return nil, err
		}
		listener := net.Listener(baseListener)
		if spec.scheme == "https" {
			tlsListener, err := newTLSListener(ctx, baseListener, spec, providers.TLS)
			if err != nil {
				_ = baseListener.Close()
				_ = runtime.Close()
				return nil, err
			}
			listener = tlsListener
		}

		server := &http.Server{
			Handler: servers[idx],
			BaseContext: func(_ net.Listener) context.Context {
				if ctx != nil {
					return ctx
				}
				return context.Background()
			},
		}

		runtime.listeners = append(runtime.listeners, listener)
		runtime.servers = append(runtime.servers, server)
		runtime.bindings = append(runtime.bindings, spec.bindingKey)

		go func(srv *http.Server, ln net.Listener) {
			if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Printf("[proxy] server serve error on %s: %v", spec.bindingKey, err)
				return
			}
		}(server, listener)

		if specHTTP3Active(spec, http3Enabled) {
			handle, err := startHTTP3Server(ctx, servers[idx], spec, providers.TLS)
			if err != nil {
				servers[idx].disableAltSvc()
				log.Printf("[proxy] http3 startup failed on %s: %v", spec.bindingKey, neterr.WrapListenError("udp", spec.address, err))
				continue
			}
			runtime.http3Servers = append(runtime.http3Servers, handle)
		}
	}

	runtime.health.Start(nil)
	return runtime, nil
}

func (r *Runtime) Close() error {
	if r == nil {
		return nil
	}
	r.closeOnce.Do(func() {
		r.health.Stop()
		if r.ingress != nil {
			_ = r.ingress.currentRuntime()
			if !r.published.Load() {
				r.mu.Lock()
				activations := r.stagedActivations
				r.stagedActivations = nil
				r.mu.Unlock()
				for index := len(activations) - 1; index >= 0; index-- {
					activations[index].rollback()
				}
			}
			r.ingress.legacyActive.CompareAndSwap(r, nil)
		}
		r.mu.Lock()
		servers := r.servers
		http3Servers := r.http3Servers
		listeners := r.listeners
		leases := r.ingressLeases
		tracker := r.tracker
		r.servers = nil
		r.http3Servers = nil
		r.listeners = nil
		r.ingressLeases = nil
		r.mu.Unlock()

		retireHTTPMedia(servers)
		drainContext, cancelDrain := context.WithTimeout(context.Background(), r.generationDrainTimeout())
		_ = waitHTTPPendingDispatches(drainContext, leases)
		for _, server := range servers {
			if err := server.Shutdown(drainContext); err != nil && !errors.Is(err, http.ErrServerClosed) {
				r.closeErr = errors.Join(r.closeErr, fmt.Errorf("graceful HTTP shutdown: %w", err))
			}
		}
		cancelDrain()
		if tracker != nil {
			tracker.forceAll()
		}
		for _, server := range http3Servers {
			if err := server.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
				r.closeErr = errors.Join(r.closeErr, err)
			}
		}
		for _, server := range servers {
			if err := server.Close(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				r.closeErr = errors.Join(r.closeErr, err)
			}
		}
		for _, listener := range listeners {
			if err := listener.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
				r.closeErr = errors.Join(r.closeErr, err)
			}
		}
		for _, lease := range leases {
			r.closeErr = errors.Join(r.closeErr, lease.release())
		}
	})
	return r.closeErr
}

func (r *Runtime) generationDrainTimeout() time.Duration {
	if r != nil && r.drainTimeout > 0 {
		return r.drainTimeout
	}
	return defaultHTTPGenerationDrainTimeout
}

func waitHTTPPendingDispatches(ctx context.Context, leases []*httpIngressLease) bool {
	hadPending := false
	for _, lease := range leases {
		if lease == nil || lease.stream == nil {
			continue
		}
		waited := make(chan bool, 1)
		go func(endpoint *ingress.StreamEndpoint) {
			waited <- endpoint.WaitPendingDispatch()
		}(lease.stream)
		select {
		case pending := <-waited:
			hadPending = hadPending || pending
		case <-ctx.Done():
			return true
		}
	}
	return hadPending
}

func (r *Runtime) BindingKeys() []string {
	r.mu.Lock()
	defer r.mu.Unlock()

	return slices.Clone(r.bindings)
}

func (r *Runtime) SetTrafficBlockState(state TrafficBlockState) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, server := range r.servers {
		switch handler := server.Handler.(type) {
		case *Server:
			handler.SetTrafficBlockState(state)
		case *generationHTTPHandler:
			proxyServer := handler.server
			if proxyServer == nil {
				continue
			}
			proxyServer.SetTrafficBlockState(state)
		}
	}
}

func buildRuntimeListenerSpecs(ctx context.Context, rules []model.HTTPRule, relayListeners []model.RelayListener, providers Providers) ([]runtimeListenerSpec, error) {
	groups := make(map[string][]model.HTTPRule)
	redirectGroups := make(map[string][]synthesizedRedirectRoute)
	addresses := make(map[string]string)
	schemes := make(map[string]string)
	addressSchemes := make(map[string]string)
	hosts := make(map[string]map[string]struct{})
	order := make([]string, 0)

	redirectPort := strings.TrimSpace(defaultHTTPRedirectPort)
	if redirectPort == "" {
		redirectPort = "80"
	}
	redirectKey := "http:" + redirectPort
	redirectAddress := "0.0.0.0:" + redirectPort
	explicitRedirectPortBindings := make(map[string]string)
	synthesizedRedirects := make([]synthesizedRedirectRoute, 0)

	for _, rule := range rules {
		spec, err := runtimeRuleSpec(rule)
		if err != nil {
			return nil, err
		}
		if err := validateRelayChain(rule, relayListeners, providers.Relay); err != nil {
			return nil, err
		}
		if scheme, exists := addressSchemes[spec.address]; exists && scheme != spec.scheme {
			return nil, fmt.Errorf("http listener %s cannot serve HTTP and HTTPS in the same generation", spec.address)
		}
		addressSchemes[spec.address] = spec.scheme
		if _, ok := groups[spec.key]; !ok {
			order = append(order, spec.key)
			addresses[spec.key] = spec.address
			schemes[spec.key] = spec.scheme
			hosts[spec.key] = make(map[string]struct{})
		}
		groups[spec.key] = append(groups[spec.key], rule)

		host := HostFromRule(rule)
		cleanPath := FrontendPathFromRule(rule)
		if spec.key == redirectKey {
			explicitRedirectPortBindings[host+"\x00"+cleanPath] = rule.FrontendURL
		}
		if rule.RedirectHTTPToHTTPS {
			if spec.scheme != "https" {
				return nil, fmt.Errorf("http rule %q: redirect_http_to_https is only supported for https frontend_url", rule.FrontendURL)
			}
			if rule.RedirectHTTPStatus != 0 && rule.RedirectHTTPStatus != http.StatusMovedPermanently && rule.RedirectHTTPStatus != http.StatusPermanentRedirect {
				return nil, fmt.Errorf("http rule %q: redirect_http_status must be 301 or 308", rule.FrontendURL)
			}
			_, targetPort := ruleFrontendSchemeAndPort(rule)
			if targetPort == redirectPort {
				return nil, fmt.Errorf("http rule %q: redirect_http_to_https cannot share port %s with an https listener", rule.FrontendURL, redirectPort)
			}
			synthesizedRedirects = append(synthesizedRedirects, synthesizedRedirectRoute{
				ruleID:            rule.ID,
				sourceFrontendURL: rule.FrontendURL,
				host:              host,
				frontendPath:      cleanPath,
				targetPort:        targetPort,
				statusCode:        redirectStatusCode(rule.RedirectHTTPStatus),
			})
		}

		if spec.scheme == "https" {
			if providers.TLS == nil {
				return nil, fmt.Errorf("http rule %q: https frontend is not supported without certificate bindings", rule.FrontendURL)
			}
			if host == "" {
				return nil, fmt.Errorf("http rule %q: frontend_url must include a host", rule.FrontendURL)
			}
			if _, err := providers.TLS.ServerCertificateForHost(ctx, host); err != nil {
				return nil, fmt.Errorf("http rule %q: %w", rule.FrontendURL, err)
			}
			hosts[spec.key][host] = struct{}{}
		}
	}

	if len(synthesizedRedirects) > 0 {
		if scheme, exists := addressSchemes[redirectAddress]; exists && scheme != "http" {
			return nil, fmt.Errorf("http listener %s cannot serve HTTP and HTTPS in the same generation", redirectAddress)
		}
		addressSchemes[redirectAddress] = "http"
		seenRedirectBindings := make(map[string]string, len(synthesizedRedirects))
		for _, route := range synthesizedRedirects {
			bindingID := route.host + "\x00" + route.frontendPath
			if existing, conflict := explicitRedirectPortBindings[bindingID]; conflict {
				return nil, fmt.Errorf("http rule %q: redirect_http_to_https conflicts with explicit http binding %q on port %s", route.sourceFrontendURL, existing, redirectPort)
			}
			if existing, duplicate := seenRedirectBindings[bindingID]; duplicate {
				return nil, fmt.Errorf("http rule %q: redirect_http_to_https conflicts with redirect from %q on port %s", route.sourceFrontendURL, existing, redirectPort)
			}
			seenRedirectBindings[bindingID] = route.sourceFrontendURL
			if _, ok := addresses[redirectKey]; !ok {
				order = append(order, redirectKey)
				addresses[redirectKey] = redirectAddress
				schemes[redirectKey] = "http"
				hosts[redirectKey] = make(map[string]struct{})
			}
			redirectGroups[redirectKey] = append(redirectGroups[redirectKey], route)
		}
	}

	specs := make([]runtimeListenerSpec, 0, len(order))
	for _, key := range order {
		hostnames := make([]string, 0, len(hosts[key]))
		for host := range hosts[key] {
			hostnames = append(hostnames, host)
		}
		specs = append(specs, runtimeListenerSpec{
			address:        addresses[key],
			bindingKey:     key,
			scheme:         schemes[key],
			hostnames:      hostnames,
			redirectRoutes: redirectGroups[key],
			listener: model.HTTPListener{
				Rules: groups[key],
			},
		})
	}
	return specs, nil
}

func listenRuntimeSpecTCP(_ context.Context, spec runtimeListenerSpec, _ Providers) (net.Listener, error) {
	ln, err := net.Listen("tcp", spec.address)
	if err != nil {
		return nil, neterr.WrapListenError("tcp", spec.address, err)
	}
	return ln, nil
}

func validateRelayChain(rule model.HTTPRule, relayListeners []model.RelayListener, provider RelayMaterialProvider) error {
	if !ruleUsesRelay(rule) {
		return nil
	}
	if provider == nil {
		return fmt.Errorf("http rule %q: relay_layers requires relay tls material provider", rule.FrontendURL)
	}
	_, err := resolveRelayHops(rule, relayListeners)
	return err
}

type runtimeRuleBinding struct {
	key     string
	address string
	scheme  string
}

func runtimeRuleSpec(rule model.HTTPRule) (runtimeRuleBinding, error) {
	if rule.FrontendURL == "" {
		return runtimeRuleBinding{}, fmt.Errorf("http rule %q: frontend_url is required", rule.FrontendURL)
	}

	frontend, err := url.Parse(rule.FrontendURL)
	if err != nil || frontend.Scheme == "" || frontend.Host == "" {
		return runtimeRuleBinding{}, fmt.Errorf("http rule %q: frontend_url must be a valid http URL", rule.FrontendURL)
	}
	if normalizeHost(frontend.Host) == "" {
		return runtimeRuleBinding{}, fmt.Errorf("http rule %q: frontend_url must include a host", rule.FrontendURL)
	}
	if len(rule.Backends) == 0 {
		return runtimeRuleBinding{}, fmt.Errorf("http rule %q: backends[].url is required", rule.FrontendURL)
	}
	validBackends := 0
	for _, entry := range rule.Backends {
		if entry.Kind == pluginsdk.HTTPBackendKindPluginProvider {
			if err := entry.Validate(); err != nil {
				return runtimeRuleBinding{}, fmt.Errorf("http rule %q: %w", rule.FrontendURL, err)
			}
			validBackends++
			continue
		}
		rawURL := strings.TrimSpace(entry.URL)
		if rawURL == "" {
			continue
		}
		backend, err := url.Parse(rawURL)
		if err != nil || backend.Scheme == "" || backend.Host == "" {
			return runtimeRuleBinding{}, fmt.Errorf("http rule %q: backends[].url must be a valid http URL", rule.FrontendURL)
		}
		switch backend.Scheme {
		case "http", "https":
		default:
			return runtimeRuleBinding{}, fmt.Errorf("http rule %q: backends[].url must use http or https", rule.FrontendURL)
		}
		validBackends++
	}
	if validBackends == 0 {
		return runtimeRuleBinding{}, fmt.Errorf("http rule %q: backends[].url is required", rule.FrontendURL)
	}

	switch frontend.Scheme {
	case "http":
	case "https":
	default:
		return runtimeRuleBinding{}, fmt.Errorf("http rule %q: unsupported frontend scheme %q", rule.FrontendURL, frontend.Scheme)
	}

	port := frontend.Port()
	if port == "" {
		port = strconv.Itoa(defaultPort(frontend.Scheme))
	}
	return runtimeRuleBinding{
		key:     frontend.Scheme + ":" + port,
		address: "0.0.0.0:" + port,
		scheme:  frontend.Scheme,
	}, nil
}

func newInboundTLSConfig(ctx context.Context, spec runtimeListenerSpec, provider TLSMaterialProvider) (*tls.Config, error) {
	if provider == nil {
		return nil, fmt.Errorf("tls material provider is required")
	}
	allowedHosts := make(map[string]struct{}, len(spec.hostnames))
	for _, host := range spec.hostnames {
		allowedHosts[normalizeHost(host)] = struct{}{}
	}
	config := &tls.Config{
		MinVersion: tls.VersionTLS12,
		GetCertificate: func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
			host := normalizeHost(hello.ServerName)
			if host == "" && len(spec.hostnames) == 1 {
				host = normalizeHost(spec.hostnames[0])
			}
			if host == "" {
				return nil, fmt.Errorf("no tls server name available for listener %s", spec.bindingKey)
			}
			if _, ok := allowedHosts[host]; !ok {
				return nil, fmt.Errorf("no certificate binding for host %q", host)
			}
			return provider.ServerCertificateForHost(ctx, host)
		},
	}
	return config, nil
}

func newTLSListener(ctx context.Context, listener net.Listener, spec runtimeListenerSpec, provider TLSMaterialProvider) (net.Listener, error) {
	config, err := newInboundTLSConfig(ctx, spec, provider)
	if err != nil {
		return nil, err
	}
	config.NextProtos = []string{"h2", "http/1.1"}
	return tls.NewListener(listener, config), nil
}

func retireHTTPMedia(servers []*http.Server) {
	for _, server := range servers {
		switch handler := server.Handler.(type) {
		case *Server:
			handler.setMediaState(false, true)
		case *generationHTTPHandler:
			if handler.server != nil {
				handler.server.setMediaState(false, true)
			}
		}
	}
}
