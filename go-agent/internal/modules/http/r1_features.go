package http

import (
	"context"
	"crypto/subtle"
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
)

// defaultHTTPRedirectPort is the port used to synthesize HTTP-to-HTTPS redirect
// routes. It is a package variable solely so package-internal tests can bind an
// ephemeral port without requiring root/port-80 exclusivity.
var defaultHTTPRedirectPort = "80"

type synthesizedRedirectRoute struct {
	ruleID            int
	sourceFrontendURL string
	host              string
	frontendPath      string
	targetPort        string
	statusCode        int
}

func redirectStatusCode(status int) int {
	if status == http.StatusPermanentRedirect {
		return http.StatusPermanentRedirect
	}
	return http.StatusMovedPermanently
}

func redirectTargetURL(req *http.Request, route synthesizedRedirectRoute) string {
	host := route.host
	if req != nil {
		if reqHost := normalizeHost(req.Host); reqHost != "" {
			host = reqHost
		}
	}
	targetHost := host
	if route.targetPort != "" && route.targetPort != "443" {
		targetHost = net.JoinHostPort(host, route.targetPort)
	} else if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		targetHost = "[" + host + "]"
	}
	escapedPath := "/"
	rawQuery := ""
	if req != nil && req.URL != nil {
		if p := req.URL.EscapedPath(); p != "" {
			escapedPath = p
		}
		rawQuery = req.URL.RawQuery
	}
	target := "https://" + targetHost + escapedPath
	if rawQuery != "" {
		target += "?" + rawQuery
	}
	return target
}

func serveSynthesizedRedirect(w http.ResponseWriter, req *http.Request, route synthesizedRedirectRoute) {
	w.Header().Set("Location", redirectTargetURL(req, route))
	w.WriteHeader(redirectStatusCode(route.statusCode))
}

func ruleFrontendSchemeAndPort(rule model.HTTPRule) (string, string) {
	parsed, err := url.Parse(strings.TrimSpace(rule.FrontendURL))
	if err != nil || parsed == nil {
		return "", ""
	}
	scheme := strings.ToLower(strings.TrimSpace(parsed.Scheme))
	port := parsed.Port()
	if port == "" && (scheme == "http" || scheme == "https") {
		port = strconv.Itoa(defaultPort(scheme))
	}
	return scheme, port
}

func ruleHTTP3Active(rule model.HTTPRule, globalHTTP3 bool) bool {
	scheme, _ := ruleFrontendSchemeAndPort(rule)
	if scheme != "https" {
		return false
	}
	if rule.HTTP3Enabled != nil {
		return *rule.HTTP3Enabled
	}
	return globalHTTP3
}

func specHTTP3Active(spec runtimeListenerSpec, globalHTTP3 bool) bool {
	if spec.scheme != "https" {
		return false
	}
	for _, rule := range spec.listener.Rules {
		if ruleHTTP3Active(rule, globalHTTP3) {
			return true
		}
	}
	return false
}

func altSvcHeaderForRule(rule model.HTTPRule, active bool) string {
	if !active {
		return ""
	}
	scheme, port := ruleFrontendSchemeAndPort(rule)
	if scheme != "https" || port == "" {
		return ""
	}
	return fmt.Sprintf(`h3=":%s"; ma=86400`, port)
}

var (
	dummyBcryptOnce sync.Once
	dummyBcryptVal  []byte
)

func dummyBcryptHash() []byte {
	dummyBcryptOnce.Do(func() {
		h, err := bcrypt.GenerateFromPassword([]byte("nre-dummy-basic-auth-sentinel"), bcrypt.DefaultCost)
		if err == nil {
			dummyBcryptVal = h
		}
	})
	return dummyBcryptVal
}

func checkBasicAuth(auth *model.HTTPBasicAuth, req *http.Request) bool {
	if auth == nil || !auth.Enabled {
		return true
	}
	if req == nil || len(auth.Users) == 0 {
		return false
	}
	username, password, ok := req.BasicAuth()
	if !ok {
		return false
	}
	matchedHash := ""
	matched := false
	for _, user := range auth.Users {
		if subtle.ConstantTimeCompare([]byte(user.Username), []byte(username)) == 1 {
			matchedHash = user.PasswordHash
			matched = true
		}
	}
	if !matched || matchedHash == "" {
		if dummy := dummyBcryptHash(); len(dummy) > 0 {
			_ = bcrypt.CompareHashAndPassword(dummy, []byte(password))
		}
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(matchedHash), []byte(password)) == nil
}

func writeBasicAuthChallenge(w http.ResponseWriter, auth *model.HTTPBasicAuth) {
	realm := "Restricted"
	if auth != nil {
		cleaned := strings.TrimSpace(strings.NewReplacer("\r", "", "\n", "").Replace(auth.Realm))
		if cleaned != "" {
			realm = cleaned
		}
	}
	w.Header().Set("WWW-Authenticate", fmt.Sprintf(`Basic realm=%q, charset="UTF-8"`, realm))
	http.Error(w, "Unauthorized", http.StatusUnauthorized)
}

func isCORSPreflight(rule model.HTTPRule, req *http.Request) bool {
	if rule.CORS == nil || !rule.CORS.Enabled || req == nil {
		return false
	}
	if req.Method != http.MethodOptions {
		return false
	}
	return strings.TrimSpace(req.Header.Get("Origin")) != "" &&
		strings.TrimSpace(req.Header.Get("Access-Control-Request-Method")) != ""
}

func matchCORSOrigin(cors *model.HTTPCORSConfig, origin string) (string, bool, bool) {
	if cors == nil || !cors.Enabled {
		return "", false, false
	}
	origin = strings.TrimSpace(origin)
	for _, candidate := range cors.AllowOrigins {
		allowed := strings.TrimSpace(candidate)
		if allowed == "" {
			continue
		}
		if allowed == "*" && !cors.AllowCredentials {
			return "*", false, true
		}
		if origin != "" && strings.EqualFold(allowed, origin) {
			return origin, true, true
		}
	}
	return "", false, false
}

func appendVaryHeader(header http.Header, values ...string) {
	existing := make(map[string]struct{})
	for _, raw := range header.Values("Vary") {
		for _, part := range strings.Split(raw, ",") {
			token := http.CanonicalHeaderKey(strings.TrimSpace(part))
			if token != "" {
				existing[token] = struct{}{}
			}
		}
	}
	for _, value := range values {
		token := http.CanonicalHeaderKey(strings.TrimSpace(value))
		if token == "" {
			continue
		}
		if _, ok := existing[token]; ok {
			continue
		}
		header.Add("Vary", token)
		existing[token] = struct{}{}
	}
}

func handleCORSPreflight(w http.ResponseWriter, req *http.Request, rule model.HTTPRule, altSvc string) {
	dst := w.Header()
	applyAltSvcHeader(dst, altSvc)
	applySecurityHeaders(dst, req, rule)

	cors := rule.CORS
	origin := req.Header.Get("Origin")
	appendVaryHeader(dst, "Origin", "Access-Control-Request-Method", "Access-Control-Request-Headers")
	if allowedOrigin, _, ok := matchCORSOrigin(cors, origin); ok {
		dst.Set("Access-Control-Allow-Origin", allowedOrigin)
		methods := cors.AllowMethods
		if len(methods) == 0 {
			methods = []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"}
		}
		dst.Set("Access-Control-Allow-Methods", strings.Join(methods, ", "))
		if len(cors.AllowHeaders) > 0 {
			dst.Set("Access-Control-Allow-Headers", strings.Join(cors.AllowHeaders, ", "))
		} else if reqHeaders := strings.TrimSpace(req.Header.Get("Access-Control-Request-Headers")); reqHeaders != "" {
			dst.Set("Access-Control-Allow-Headers", reqHeaders)
		}
		if cors.AllowCredentials {
			dst.Set("Access-Control-Allow-Credentials", "true")
		}
		if cors.MaxAge > 0 {
			dst.Set("Access-Control-Max-Age", strconv.Itoa(cors.MaxAge))
		}
	}
	applyCustomResponseHeaders(dst, rule.ResponseHeaders)
	w.WriteHeader(http.StatusNoContent)
}

func applyRuleResponseHeaders(dst http.Header, req *http.Request, rule model.HTTPRule, altSvc string) {
	applyAltSvcHeader(dst, altSvc)
	applySecurityHeaders(dst, req, rule)
	applyCORSResponseHeaders(dst, req, rule.CORS)
	applyCustomResponseHeaders(dst, rule.ResponseHeaders)
}

func applyAltSvcHeader(dst http.Header, altSvc string) {
	if altSvc != "" && dst.Get("Alt-Svc") == "" {
		dst.Set("Alt-Svc", altSvc)
	}
}

func applySecurityHeaders(dst http.Header, req *http.Request, rule model.HTTPRule) {
	sec := rule.SecurityHeaders
	if sec == nil {
		return
	}
	if sec.HSTS {
		scheme, _ := ruleFrontendSchemeAndPort(rule)
		if scheme == "https" || (req != nil && req.TLS != nil) {
			maxAge := sec.HSTSMaxAge
			if maxAge <= 0 {
				maxAge = 31536000
			}
			val := "max-age=" + strconv.Itoa(maxAge)
			if sec.HSTSIncludeSubDomains {
				val += "; includeSubDomains"
			}
			if sec.HSTSPreload {
				val += "; preload"
			}
			dst.Set("Strict-Transport-Security", val)
		}
	}
	if v := strings.TrimSpace(sec.XFrameOptions); v != "" {
		dst.Set("X-Frame-Options", v)
	}
	if v := strings.TrimSpace(sec.ReferrerPolicy); v != "" {
		dst.Set("Referrer-Policy", v)
	}
}

func applyCORSResponseHeaders(dst http.Header, req *http.Request, cors *model.HTTPCORSConfig) {
	if cors == nil || !cors.Enabled || req == nil {
		return
	}
	origin := req.Header.Get("Origin")
	allowedOrigin, varyOrigin, ok := matchCORSOrigin(cors, origin)
	if !ok {
		return
	}
	dst.Set("Access-Control-Allow-Origin", allowedOrigin)
	if varyOrigin {
		appendVaryHeader(dst, "Origin")
	}
	if cors.AllowCredentials {
		dst.Set("Access-Control-Allow-Credentials", "true")
	}
	if len(cors.ExposeHeaders) > 0 {
		dst.Set("Access-Control-Expose-Headers", strings.Join(cors.ExposeHeaders, ", "))
	}
}

func applyCustomResponseHeaders(dst http.Header, headers []model.HTTPResponseHeader) {
	for _, h := range headers {
		name := strings.TrimSpace(h.Name)
		if name == "" {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(h.Operation)) {
		case "delete", "del", "remove":
			dst.Del(name)
		case "add":
			dst.Add(name, h.Value)
		default:
			dst.Set(name, h.Value)
		}
	}
}

// Per-rule upstream TLS / SNI / timeout transport pooling.

type ruleTransportPoolKey struct {
	base               *http.Transport
	insecureSkipVerify bool
	serverName         string
	dialMs             int
	tlsHandshakeMs     int
	responseHeaderMs   int
}

type derivedDirectTransportBundle struct {
	main        *http.Transport
	interactive *http.Transport
	bulk        *http.Transport
}

const maxPooledRuleTransports = 256

var (
	ruleTransportPoolMu sync.Mutex
	ruleTransportPool   = make(map[ruleTransportPoolKey]derivedDirectTransportBundle)
)

func ruleHasCustomTransportConfig(rule model.HTTPRule) bool {
	if rule.UpstreamTLS != nil {
		if rule.UpstreamTLS.InsecureSkipVerify || strings.TrimSpace(rule.UpstreamTLS.ServerName) != "" {
			return true
		}
	}
	if rule.Timeouts != nil {
		if rule.Timeouts.DialMs > 0 || rule.Timeouts.TLSHandshakeMs > 0 || rule.Timeouts.ResponseHeaderMs > 0 {
			return true
		}
	}
	return false
}

func ruleTransportKeyFor(base *http.Transport, rule model.HTTPRule) ruleTransportPoolKey {
	key := ruleTransportPoolKey{base: base}
	if rule.UpstreamTLS != nil {
		key.insecureSkipVerify = rule.UpstreamTLS.InsecureSkipVerify
		key.serverName = strings.TrimSpace(rule.UpstreamTLS.ServerName)
	}
	if rule.Timeouts != nil {
		key.dialMs = rule.Timeouts.DialMs
		key.tlsHandshakeMs = rule.Timeouts.TLSHandshakeMs
		key.responseHeaderMs = rule.Timeouts.ResponseHeaderMs
	}
	return key
}

func applyRuleTransportConfig(transport *http.Transport, rule model.HTTPRule, applyDirectDialer bool) {
	if transport == nil {
		return
	}
	if rule.UpstreamTLS != nil && (rule.UpstreamTLS.InsecureSkipVerify || strings.TrimSpace(rule.UpstreamTLS.ServerName) != "") {
		var tlsCfg *tls.Config
		if transport.TLSClientConfig != nil {
			tlsCfg = transport.TLSClientConfig.Clone()
		} else {
			tlsCfg = &tls.Config{}
		}
		if rule.UpstreamTLS.InsecureSkipVerify {
			tlsCfg.InsecureSkipVerify = true
		}
		if sn := strings.TrimSpace(rule.UpstreamTLS.ServerName); sn != "" {
			tlsCfg.ServerName = sn
		}
		transport.TLSClientConfig = tlsCfg
	}
	if rule.Timeouts != nil {
		if rule.Timeouts.TLSHandshakeMs > 0 {
			transport.TLSHandshakeTimeout = time.Duration(rule.Timeouts.TLSHandshakeMs) * time.Millisecond
		}
		if rule.Timeouts.ResponseHeaderMs > 0 {
			transport.ResponseHeaderTimeout = time.Duration(rule.Timeouts.ResponseHeaderMs) * time.Millisecond
		}
		if applyDirectDialer && rule.Timeouts.DialMs > 0 {
			dialer := &net.Dialer{
				Timeout:   time.Duration(rule.Timeouts.DialMs) * time.Millisecond,
				KeepAlive: 30 * time.Second,
			}
			transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
				return dialer.DialContext(ctx, network, dialAddressFromContext(ctx, addr))
			}
		}
	}
}

func wrapDialContextWithTimeout(transport *http.Transport, dialMs int) {
	if transport == nil || dialMs <= 0 || transport.DialContext == nil {
		return
	}
	timeout := time.Duration(dialMs) * time.Millisecond
	orig := transport.DialContext
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		dialCtx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		return orig(dialCtx, network, address)
	}
}

func pooledDirectTransportsForRule(
	base *http.Transport,
	defaultInteractive *http.Transport,
	defaultBulk *http.Transport,
	rule model.HTTPRule,
) (*http.Transport, *http.Transport, *http.Transport) {
	if !ruleHasCustomTransportConfig(rule) {
		return base, defaultInteractive, defaultBulk
	}
	key := ruleTransportKeyFor(base, rule)

	ruleTransportPoolMu.Lock()
	if bundle, ok := ruleTransportPool[key]; ok {
		ruleTransportPoolMu.Unlock()
		return bundle.main, bundle.interactive, bundle.bulk
	}
	ruleTransportPoolMu.Unlock()

	derived := cloneTransport(base)
	applyRuleTransportConfig(derived, rule, true)
	interactive, bulk := NewClassedDirectTransports(derived)
	bundle := derivedDirectTransportBundle{
		main:        derived,
		interactive: interactive,
		bulk:        bulk,
	}

	ruleTransportPoolMu.Lock()
	if existing, ok := ruleTransportPool[key]; ok {
		ruleTransportPoolMu.Unlock()
		return existing.main, existing.interactive, existing.bulk
	}
	if len(ruleTransportPool) >= maxPooledRuleTransports {
		ruleTransportPool = make(map[ruleTransportPoolKey]derivedDirectTransportBundle)
	}
	ruleTransportPool[key] = bundle
	ruleTransportPoolMu.Unlock()
	return bundle.main, bundle.interactive, bundle.bulk
}

func deriveRuleBaseTransport(base *http.Transport, rule model.HTTPRule) *http.Transport {
	if !ruleHasCustomTransportConfig(rule) {
		return base
	}
	derived := cloneTransport(base)
	applyRuleTransportConfig(derived, rule, false)
	return derived
}
