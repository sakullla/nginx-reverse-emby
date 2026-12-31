package http

import (
	"bytes"
	"context"
	"io"
	stdhttp "net/http"
	"net/http/httptest"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/plugins/policy"
)

type httpPolicyEvaluatorFunc func(context.Context, *model.PolicyRef, policy.Input) policy.Decision

func (f httpPolicyEvaluatorFunc) Evaluate(ctx context.Context, ref *model.PolicyRef, input policy.Input) policy.Decision {
	return f(ctx, ref, input)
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
