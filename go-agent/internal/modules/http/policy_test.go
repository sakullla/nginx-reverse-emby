package http

import (
	"bytes"
	"context"
	"encoding/json"

	"io"
	stdhttp "net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/generation"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/module"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/plugins/policy"
)

type httpPolicyEvaluatorFunc func(context.Context, *model.PolicyRef, policy.Input) policy.Decision

func (f httpPolicyEvaluatorFunc) Evaluate(ctx context.Context, ref *model.PolicyRef, input policy.Input) policy.Decision {
	return f(ctx, ref, input)
}

type httpPolicyProviderResolver map[module.ProviderRef]any

func (r httpPolicyProviderResolver) Resolve(ref module.ProviderRef) (any, bool) {
	value, ok := r[ref]
	return value, ok
}

type policyOrderingRegistrar struct {
	registered atomic.Bool
}

func (r *policyOrderingRegistrar) RegisterSession(string, generation.EntityKey, string, generation.Session) (*generation.SessionHandle, error) {
	r.registered.Store(true)
	return nil, nil
}

func TestWAFPolicyStreamingBodyWindowPreservesBodyAndTrustedSource(t *testing.T) {
	payload := bytes.Repeat([]byte("streaming-body-"), 16*1024)
	var captured policy.Input
	evaluator := httpPolicyEvaluatorFunc(func(_ context.Context, _ *model.PolicyRef, input policy.Input) policy.Decision {
		captured = input
		return policy.Decision{Action: policy.ActionAllow}
	})
	server := &Server{policyEvaluator: evaluator}
	req := httptest.NewRequest(stdhttp.MethodPost, "http://media.example.test/upload?token=ignored", bytes.NewReader(payload))
	req.RemoteAddr = "192.0.2.40:43210"
	req.Header.Set("X-Forwarded-For", "203.0.113.99")
	req.Header.Set("User-Agent", "policy-waf-agent")
	req.Header.Set("X-Large", string(bytes.Repeat([]byte("x"), httpPolicyHeaderValueBytes)))

	decision, allowed := server.allowPolicyRequest(req, model.HTTPRule{PolicyRef: &model.PolicyRef{ID: "waf-policy"}})
	if !allowed || decision.Action != policy.ActionAllow {
		t.Fatalf("policy decision = %+v, allowed=%v", decision, allowed)
	}
	metadata := captured.Metadata()
	if got := metadata.Source().String(); got != "192.0.2.40:43210" {
		t.Fatalf("trusted source = %q, want physical RemoteAddr", got)
	}
	fields := captured.Fields()
	if got := string(fields["request.header.user-agent"]); got != "policy-waf-agent" {
		t.Fatalf("WAF user-agent field = %q", got)
	}
	if got := string(fields["request.header.x-forwarded-for"]); got != "203.0.113.99" {
		t.Fatalf("WAF X-Forwarded-For field = %q", got)
	}
	if got := len(fields["request.header.x-large"]); got != httpPolicyHeaderValueBytes {
		t.Fatalf("bounded WAF header length = %d, want %d", got, httpPolicyHeaderValueBytes)
	}
	if got := captured.Body().Prefix(); !bytes.Equal(got, payload[:httpPolicyBodyWindowBytes]) {
		t.Fatalf("declared-large policy body prefix length = %d, want exact %d-byte prefix", len(got), httpPolicyBodyWindowBytes)
	}
	if captured.Body().Complete() || captured.Body().SkipReason() != policy.BodyLimitExceeded {
		t.Fatalf("body window = complete %v skip %q", captured.Body().Complete(), captured.Body().SkipReason())
	}
	rebuilt, err := io.ReadAll(req.Body)
	if err != nil {
		t.Fatalf("read rebuilt request body: %v", err)
	}
	if !bytes.Equal(rebuilt, payload) {
		t.Fatalf("rebuilt body length = %d, want %d exact bytes", len(rebuilt), len(payload))
	}
}

func TestIPPolicyTrustedSourceWalksXFFOnlyThroughTrustedPeers(t *testing.T) {
	var captured policy.Input
	evaluator := httpPolicyEvaluatorFunc(func(_ context.Context, _ *model.PolicyRef, input policy.Input) policy.Decision {
		captured = input
		return policy.Decision{Action: policy.ActionAllow}
	})
	server := &Server{policyEvaluator: evaluator}
	rule := model.HTTPRule{
		PolicyRef:          &model.PolicyRef{ID: "ip-policy"},
		TrustedProxyRanges: []string{"192.0.2.0/24", "10.0.0.0/8"},
	}

	req := httptest.NewRequest(stdhttp.MethodGet, "http://media.example.test/", nil)
	req.RemoteAddr = "192.0.2.40:43210"
	req.Header.Set("X-Forwarded-For", "203.0.113.99, 198.51.100.22")
	decision, allowed := server.allowPolicyRequest(req, rule)
	if !allowed || decision.Action != policy.ActionAllow {
		t.Fatalf("policy decision = %+v, allowed=%v", decision, allowed)
	}
	if got := captured.Metadata().Source().String(); got != "198.51.100.22:0" {
		t.Fatalf("forged left XFF source = %q, want first untrusted hop", got)
	}
	if captured.Metadata().Kind() != policy.SourceTrustedProxy {
		t.Fatalf("trusted source kind = %q", captured.Metadata().Kind())
	}

	req = httptest.NewRequest(stdhttp.MethodGet, "http://media.example.test/", nil)
	req.RemoteAddr = "10.0.0.8:43210"
	req.Header.Set("X-Forwarded-For", "198.51.100.44, 192.0.2.12")
	if _, allowed := server.allowPolicyRequest(req, rule); !allowed {
		t.Fatal("trusted multi-hop XFF request was denied")
	}
	if got := captured.Metadata().Source().String(); got != "198.51.100.44:0" {
		t.Fatalf("trusted multi-hop source = %q", got)
	}
}

func TestIPPolicyUntrustedOrMalformedXFFCannotForgeSource(t *testing.T) {
	var calls int
	var captured policy.Input
	evaluator := httpPolicyEvaluatorFunc(func(_ context.Context, _ *model.PolicyRef, input policy.Input) policy.Decision {
		calls++
		captured = input
		return policy.Decision{Action: policy.ActionAllow}
	})
	server := &Server{policyEvaluator: evaluator}
	rule := model.HTTPRule{PolicyRef: &model.PolicyRef{ID: "ip-policy"}, TrustedProxyRanges: []string{"10.0.0.0/8"}}

	untrusted := httptest.NewRequest(stdhttp.MethodGet, "http://media.example.test/", nil)
	untrusted.RemoteAddr = "192.0.2.40:43210"
	untrusted.Header.Set("X-Forwarded-For", "203.0.113.99")
	if _, allowed := server.allowPolicyRequest(untrusted, rule); !allowed {
		t.Fatal("untrusted peer request was denied instead of using its physical source")
	}
	if got := captured.Metadata().Source().String(); got != "192.0.2.40:43210" || captured.Metadata().Kind() != policy.SourceDirect {
		t.Fatalf("untrusted XFF metadata = %q/%q", got, captured.Metadata().Kind())
	}

	malformed := httptest.NewRequest(stdhttp.MethodGet, "http://media.example.test/", nil)
	malformed.RemoteAddr = "10.0.0.4:43210"
	malformed.Header.Set("X-Forwarded-For", "not-an-ip")
	decision, allowed := server.allowPolicyRequest(malformed, rule)
	if allowed || decision.Reason != "invalid-source" || calls != 1 {
		t.Fatalf("malformed trusted XFF decision/calls = %+v/%d", decision, calls)
	}
}

func TestHTTPPolicyObserveActionIsAllowed(t *testing.T) {
	evaluator := httpPolicyEvaluatorFunc(func(_ context.Context, _ *model.PolicyRef, _ policy.Input) policy.Decision {
		return policy.Decision{Action: policy.ActionObserve, Observed: true}
	})
	server := &Server{policyEvaluator: evaluator}
	req := httptest.NewRequest(stdhttp.MethodGet, "http://media.example.test/", nil)
	decision, allowed := server.allowPolicyRequest(req, model.HTTPRule{PolicyRef: &model.PolicyRef{
		ID: "waf-policy", Overlay: json.RawMessage(`{"mode":"observe"}`),
	}})
	if !allowed || decision.Action != policy.ActionObserve {
		t.Fatalf("observe decision = %+v, allowed=%v", decision, allowed)
	}
}

func TestHTTPPolicyInvalidOverlayDenyIsFailClosed(t *testing.T) {
	evaluator := httpPolicyEvaluatorFunc(func(_ context.Context, _ *model.PolicyRef, _ policy.Input) policy.Decision {
		return policy.Decision{Action: policy.ActionDeny, StatusCode: stdhttp.StatusServiceUnavailable, Reason: "invalid-overlay", Degraded: true}
	})
	server := &Server{policyEvaluator: evaluator}
	req := httptest.NewRequest(stdhttp.MethodGet, "http://media.example.test/", nil)
	decision, allowed := server.allowPolicyRequest(req, model.HTTPRule{PolicyRef: &model.PolicyRef{
		ID: "waf-policy", Overlay: json.RawMessage(`{"mode":"block"}`),
	}})
	if allowed || decision.Action != policy.ActionDeny || decision.Reason != "invalid-overlay" {
		t.Fatalf("invalid overlay decision = %+v, allowed=%v", decision, allowed)
	}
}

func TestGenerationPolicyRunsAfterHTTPSessionRegistrationBeforeUpstream(t *testing.T) {
	registrar := &policyOrderingRegistrar{}
	evaluator := httpPolicyEvaluatorFunc(func(_ context.Context, _ *model.PolicyRef, input policy.Input) policy.Decision {
		if !registrar.registered.Load() {
			t.Fatal("policy evaluated before HTTP session registration")
		}
		if input.RequestID() == "" {
			t.Fatal("generation request id is empty")
		}
		return policy.Decision{Action: policy.ActionDeny, StatusCode: stdhttp.StatusForbidden, Reason: "test-deny"}
	})
	rule := model.HTTPRule{
		ID: 1, FrontendURL: "http://media.example.test", Backends: []model.HTTPBackend{{URL: "http://127.0.0.1:1"}},
		PolicyRef: &model.PolicyRef{ID: "ip-policy"}, Enabled: true,
	}
	server, err := newServer(model.HTTPListener{Rules: []model.HTTPRule{rule}}, nil, Providers{PolicyEvaluator: evaluator}, model.NewCache(model.BackendCacheConfig{}), NewSharedTransport())
	if err != nil {
		t.Fatalf("newServer() error = %v", err)
	}
	handler := &generationHTTPHandler{
		server:  server,
		tracker: newHTTPSessionTracker("generation-policy", registrar, true),
	}
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(stdhttp.MethodGet, "http://media.example.test/library", nil)
	handler.serveActive(recorder, req)
	if recorder.Code != stdhttp.StatusForbidden {
		t.Fatalf("status = %d, want policy deny before upstream", recorder.Code)
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }
func (failingReader) Close() error             { return nil }

func TestPrepareHTTPPolicyBodyWindowChunkedAndOversizedPreservesExactBytes(t *testing.T) {
	t.Run("chunked-small-fits-window", func(t *testing.T) {
		payload := []byte(`{"query":"SELECT * FROM users UNION SELECT 1,2,3"}`)
		req := httptest.NewRequest(stdhttp.MethodPost, "http://media.example.test/api", io.NopCloser(bytes.NewReader(payload)))
		req.ContentLength = -1
		window, err := prepareHTTPPolicyBodyWindow(req, httpPolicyBodyWindowBytes)
		if err != nil {
			t.Fatalf("prepareHTTPPolicyBodyWindow() error = %v", err)
		}
		if !window.Complete() || window.SkipReason() != policy.BodyNotSkipped || !bytes.Equal(window.Prefix(), payload) {
			t.Fatalf("window = complete:%v skip:%q len:%d", window.Complete(), window.SkipReason(), len(window.Prefix()))
		}
		rebuilt, err := io.ReadAll(req.Body)
		if err != nil || !bytes.Equal(rebuilt, payload) {
			t.Fatalf("rebuilt body mismatch: err=%v len=%d want=%d", err, len(rebuilt), len(payload))
		}
	})

	t.Run("chunked-large-reads-64k-prefix-and-restores-exact-stream", func(t *testing.T) {
		attack := []byte("prefix-attack-union-select-")
		payload := append(append([]byte(nil), attack...), bytes.Repeat([]byte("0123456789abcdef"), 10*1024)...)
		req := httptest.NewRequest(stdhttp.MethodPost, "http://media.example.test/upload", io.NopCloser(bytes.NewReader(payload)))
		req.ContentLength = -1
		window, err := prepareHTTPPolicyBodyWindow(req, httpPolicyBodyWindowBytes)
		if err != nil {
			t.Fatalf("prepareHTTPPolicyBodyWindow() error = %v", err)
		}
		if window.Complete() || window.SkipReason() != policy.BodyStreaming {
			t.Fatalf("window = complete:%v skip:%q, want incomplete/streaming", window.Complete(), window.SkipReason())
		}
		if !bytes.Equal(window.Prefix(), payload[:httpPolicyBodyWindowBytes]) {
			t.Fatalf("prefix mismatch: got %d bytes", len(window.Prefix()))
		}
		if !bytes.Contains(window.Prefix(), attack) {
			t.Fatal("prefix attack payload was not captured in 64KiB window")
		}
		rebuilt, err := io.ReadAll(req.Body)
		if err != nil || !bytes.Equal(rebuilt, payload) {
			t.Fatalf("rebuilt chunked body mismatch: err=%v len=%d want=%d", err, len(rebuilt), len(payload))
		}
	})

	t.Run("oversized-content-length-reads-64k-prefix-and-restores-exact-stream", func(t *testing.T) {
		payload := bytes.Repeat([]byte("abcdefghij"), 15*1024) // 150 KiB
		req := httptest.NewRequest(stdhttp.MethodPost, "http://media.example.test/upload", bytes.NewReader(payload))
		window, err := prepareHTTPPolicyBodyWindow(req, httpPolicyBodyWindowBytes)
		if err != nil {
			t.Fatalf("prepareHTTPPolicyBodyWindow() error = %v", err)
		}
		if window.Complete() || window.SkipReason() != policy.BodyLimitExceeded {
			t.Fatalf("window = complete:%v skip:%q, want incomplete/limit-exceeded", window.Complete(), window.SkipReason())
		}
		if !bytes.Equal(window.Prefix(), payload[:httpPolicyBodyWindowBytes]) {
			t.Fatalf("prefix mismatch: got %d bytes", len(window.Prefix()))
		}
		rebuilt, err := io.ReadAll(req.Body)
		if err != nil || !bytes.Equal(rebuilt, payload) {
			t.Fatalf("rebuilt oversized body mismatch: err=%v len=%d want=%d", err, len(rebuilt), len(payload))
		}
	})

	t.Run("io-error-fails-closed", func(t *testing.T) {
		req := httptest.NewRequest(stdhttp.MethodPost, "http://media.example.test/upload", failingReader{})
		req.ContentLength = -1
		if _, err := prepareHTTPPolicyBodyWindow(req, httpPolicyBodyWindowBytes); err == nil {
			t.Fatal("expected read error to fail closed")
		}
	})
}

func TestHTTPPolicyChunkedAndLargeBodyUpstreamIntegrityAndPrefixDetection(t *testing.T) {
	var upstreamBodies [][]byte
	upstream := httptest.NewServer(stdhttp.HandlerFunc(func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			w.WriteHeader(stdhttp.StatusInternalServerError)
			return
		}
		upstreamBodies = append(upstreamBodies, body)
		w.Header().Set("X-Upstream", "preserved")
		w.WriteHeader(stdhttp.StatusOK)
		_, _ = w.Write([]byte("upstream-ok"))
	}))
	defer upstream.Close()

	evaluator := httpPolicyEvaluatorFunc(func(_ context.Context, _ *model.PolicyRef, input policy.Input) policy.Decision {
		prefix := input.Body().Prefix()
		if bytes.Contains(prefix, []byte("UNION SELECT")) {
			return policy.Decision{
				Action:          policy.ActionDeny,
				StatusCode:      stdhttp.StatusForbidden,
				EventID:         "evt-sqli-1",
				ResponseMessage: "SQL injection blocked",
			}
		}
		if bytes.Contains(prefix, []byte("OBSERVE_ME")) {
			return policy.Decision{Action: policy.ActionObserve, Observed: true}
		}
		return policy.Decision{Action: policy.ActionAllow}
	})

	rule := model.HTTPRule{
		ID:          11,
		FrontendURL: "http://waf.example.test",
		Backends:    []model.HTTPBackend{{URL: upstream.URL}},
		PolicyRef:   &model.PolicyRef{ID: "waf-policy"},
		Enabled:     true,
	}
	server, err := newServer(model.HTTPListener{Rules: []model.HTTPRule{rule}}, nil, Providers{PolicyEvaluator: evaluator}, model.NewCache(model.BackendCacheConfig{}), NewSharedTransport())
	if err != nil {
		t.Fatalf("newServer() error = %v", err)
	}

	// 1. Clean >64KiB chunked body reaches upstream byte-for-byte identical.
	cleanLarge := bytes.Repeat([]byte("clean-chunk-data-"), 6*1024) // ~102 KiB
	req1 := httptest.NewRequest(stdhttp.MethodPost, "http://waf.example.test/upload", io.NopCloser(bytes.NewReader(cleanLarge)))
	req1.ContentLength = -1
	rec1 := httptest.NewRecorder()
	server.ServeHTTP(rec1, req1)
	if rec1.Code != stdhttp.StatusOK || len(upstreamBodies) != 1 || !bytes.Equal(upstreamBodies[0], cleanLarge) {
		t.Fatalf("clean chunked upload failed: code=%d bodies=%d match=%v", rec1.Code, len(upstreamBodies), len(upstreamBodies) > 0 && bytes.Equal(upstreamBodies[0], cleanLarge))
	}

	// 2. Attack in prefix of >64KiB chunked body is detected and blocked before upstream.
	maliciousLarge := append([]byte("payload=1 UNION SELECT password FROM users&pad="), bytes.Repeat([]byte("Z"), 80*1024)...)
	req2 := httptest.NewRequest(stdhttp.MethodPost, "http://waf.example.test/upload", io.NopCloser(bytes.NewReader(maliciousLarge)))
	req2.ContentLength = -1
	req2.Header.Set("Accept", "application/json")
	rec2 := httptest.NewRecorder()
	server.ServeHTTP(rec2, req2)
	if rec2.Code != stdhttp.StatusForbidden || len(upstreamBodies) != 1 {
		t.Fatalf("malicious chunked upload not blocked: code=%d upstreamCalls=%d", rec2.Code, len(upstreamBodies))
	}
	if rec2.Header().Get("X-WAF-Event-ID") != "evt-sqli-1" {
		t.Fatalf("missing X-WAF-Event-ID header: %q", rec2.Header().Get("X-WAF-Event-ID"))
	}

	// 3. Observe mode passes through without touching upstream response or body.
	observeBody := []byte("OBSERVE_ME_PAYLOAD")
	req3 := httptest.NewRequest(stdhttp.MethodPost, "http://waf.example.test/upload", bytes.NewReader(observeBody))
	rec3 := httptest.NewRecorder()
	server.ServeHTTP(rec3, req3)
	if rec3.Code != stdhttp.StatusOK || rec3.Header().Get("X-Upstream") != "preserved" || rec3.Header().Get("X-WAF-Event-ID") != "" || rec3.Body.String() != "upstream-ok" {
		t.Fatalf("observe response was altered: code=%d headers=%v body=%q", rec3.Code, rec3.Header(), rec3.Body.String())
	}
}

func TestWriteHTTPPolicyDecisionAdaptiveHTMLJSONAndRateLimitHeaders(t *testing.T) {
	t.Run("browser-accept-html-403-escaped", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(stdhttp.MethodGet, "http://media.example.test/admin", nil)
		req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
		writeHTTPPolicyDecision(rec, req, policy.Decision{
			Action:          policy.ActionDeny,
			StatusCode:      stdhttp.StatusForbidden,
			EventID:         `evt-<script>alert(1)</script>`,
			ResponseMessage: `Blocked <b>now</b>`,
		})
		if rec.Code != stdhttp.StatusForbidden {
			t.Fatalf("status = %d, want 403", rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
			t.Fatalf("Content-Type = %q, want text/html", ct)
		}
		if rec.Header().Get("X-Content-Type-Options") != "nosniff" || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("security headers missing: %v", rec.Header())
		}
		if rec.Header().Get("X-WAF-Event-ID") != `evt-<script>alert(1)</script>` {
			t.Fatalf("X-WAF-Event-ID = %q", rec.Header().Get("X-WAF-Event-ID"))
		}
		body := rec.Body.String()
		if strings.Contains(body, "<script>alert(1)</script>") || strings.Contains(body, "<b>now</b>") {
			t.Fatalf("unescaped dynamic HTML in block page: %s", body)
		}
		if !strings.Contains(body, "prefers-color-scheme:dark") || !strings.Contains(body, "请求已被安全策略拦截") || !strings.Contains(body, "Request Blocked") {
			t.Fatalf("HTML page missing theme or bilingual content: %s", body)
		}
	})

	t.Run("api-accept-json-429-retry-after", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(stdhttp.MethodGet, "http://media.example.test/api", nil)
		req.Header.Set("Accept", "application/json, text/html;q=0.5")
		writeHTTPPolicyDecision(rec, req, policy.Decision{
			Action:          policy.ActionDeny,
			StatusCode:      stdhttp.StatusTooManyRequests,
			EventID:         "evt-rate-42",
			RetryAfterSec:   60,
			ResponseMessage: "Rate limit exceeded",
		})
		if rec.Code != stdhttp.StatusTooManyRequests {
			t.Fatalf("status = %d, want 429", rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
			t.Fatalf("Content-Type = %q, want application/json", ct)
		}
		if rec.Header().Get("Retry-After") != "60" || rec.Header().Get("X-WAF-Event-ID") != "evt-rate-42" {
			t.Fatalf("headers = %v", rec.Header())
		}
		var payload map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("invalid json response: %v body=%q", err, rec.Body.String())
		}
		if payload["error"] != "request_blocked" || payload["status"] != float64(429) || payload["event_id"] != "evt-rate-42" || payload["retry_after"] != float64(60) || payload["message"] != "Rate limit exceeded" {
			t.Fatalf("unexpected json payload: %+v", payload)
		}
	})

	t.Run("html-higher-q-than-json-returns-html-429", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(stdhttp.MethodGet, "http://media.example.test/api", nil)
		req.Header.Set("Accept", "application/json;q=0.7, text/html;q=0.9")
		writeHTTPPolicyDecision(rec, req, policy.Decision{
			Action:        policy.ActionDeny,
			StatusCode:    stdhttp.StatusTooManyRequests,
			EventID:       "evt-ban-99",
			RetryAfterSec: 120,
		})
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
			t.Fatalf("Content-Type = %q, want text/html", ct)
		}
		if rec.Header().Get("Retry-After") != "120" || !strings.Contains(rec.Body.String(), "120") {
			t.Fatalf("429 HTML missing Retry-After hint: header=%q body=%s", rec.Header().Get("Retry-After"), rec.Body.String())
		}
	})

	t.Run("wildcard-accept-returns-json", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(stdhttp.MethodGet, "http://media.example.test/api", nil)
		req.Header.Set("Accept", "*/*")
		writeHTTPPolicyDecision(rec, req, policy.Decision{Action: policy.ActionDeny, StatusCode: stdhttp.StatusForbidden})
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
			t.Fatalf("Content-Type = %q, want application/json", ct)
		}
	})
}
