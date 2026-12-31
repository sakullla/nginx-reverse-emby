//go:build integration

package http

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
)

func TestIntegrationResumeRequiresTheOriginalEntity(t *testing.T) {
	t.Parallel()
	const payload = "0123456789abcdefghijklmnopqrstuvwxyz"
	const split = len(payload) / 2
	var calls atomic.Int32
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Accept-Ranges", "bytes")
		w.Header().Set("ETag", "\"stable\"")
		if r.Header.Get("Range") == "" {
			// Deliberately end the response before its advertised length.
			w.Header().Set("Content-Length", fmt.Sprint(len(payload)))
			_, _ = w.Write([]byte(payload[:split]))
			return
		}
		if r.Header.Get("Range") != fmt.Sprintf("bytes=%d-", split) || r.Header.Get("If-Range") != "\"stable\"" {
			t.Errorf("invalid resume headers: %v", r.Header)
		}
		if r.URL.Path == "/changed" {
			w.Header().Set("ETag", "\"changed\"")
		}
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", split, len(payload)-1, len(payload)))
		w.Header().Set("Content-Length", fmt.Sprint(len(payload)-split))
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write([]byte(payload[split:]))
	}))
	defer backend.Close()

	entry := resumableTestRouteEntry(t, backend.URL)
	entry.resilience = StreamResilienceOptions{ResumeEnabled: true, ResumeMaxAttempts: 1}
	fetch := func(path string) (string, error) {
		t.Helper()
		recorder := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, backend.URL+path, nil)
		err := entry.serveHTTP(recorder, req)
		if got := calls.Swap(0); got != 2 || recorder.Code != http.StatusOK {
			t.Fatalf("%s: requests=%d, status=%d, error=%v", path, got, recorder.Code, err)
		}
		return recorder.Body.String(), err
	}
	if body, err := fetch("/stable"); err != nil || body != payload {
		t.Fatalf("resume: body=%q, error=%v", body, err)
	}
	if body, err := fetch("/changed"); err == nil || !strings.Contains(err.Error(), "validator") || body != payload[:split] {
		t.Fatalf("changed entity: body=%q, error=%v", body, err)
	}
}

func resumableTestRouteEntry(t *testing.T, backendRawURL string) *routeEntry {
	t.Helper()

	backendURL := mustParseBackendURL(t, backendRawURL)
	rule := model.HTTPRule{
		FrontendURL:   "http://edge.example.test",
		LoadBalancing: model.LoadBalancing{Strategy: "round_robin"},
	}
	const scope = "edge.example.test"
	return &routeEntry{
		rule:           rule,
		backends:       newBackendSelection([]httpBackend{{target: backendURL, backendHost: backendURL.Host}}, rule, scope),
		backendCache:   model.NewCache(model.BackendCacheConfig{}),
		transport:      NewSharedTransport(),
		selectionScope: scope,
	}
}

func mustParseBackendURL(t *testing.T, raw string) *url.URL {
	t.Helper()

	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("failed to parse backend URL %q: %v", raw, err)
	}
	return parsed
}
