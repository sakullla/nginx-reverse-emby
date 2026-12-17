package http

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/observability"
)

func TestHTTPAccessLogRecordsUpstreamAndRespectsPerRuleDisable(t *testing.T) {
	store, err := observability.NewAccessLogStore(observability.AccessLogConfig{
		Enabled:      true,
		RingCapacity: 32,
	})
	if err != nil {
		t.Fatalf("NewAccessLogStore: %v", err)
	}
	prev := observability.SetDefaultAccessLogStore(store)
	defer observability.SetDefaultAccessLogStore(prev)

	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("hello-upstream"))
	}))
	defer backend.Close()

	disabled := false
	srv := NewServer(model.HTTPListener{
		Rules: []model.HTTPRule{
			{
				ID:          301,
				FrontendURL: "http://logged.example.com",
				Backends:    []model.HTTPBackend{{URL: backend.URL}},
				Enabled:     true,
			},
			{
				ID:               302,
				FrontendURL:      "http://silent.example.com",
				Backends:         []model.HTTPBackend{{URL: backend.URL}},
				AccessLogEnabled: &disabled,
				Enabled:          true,
			},
		},
	})

	req1 := httptest.NewRequest(http.MethodGet, "http://logged.example.com/movie?token=secret999", nil)
	req1.Host = "logged.example.com"
	req1.RemoteAddr = "198.51.100.22:54321"
	rec1 := httptest.NewRecorder()
	srv.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("rule 301 status=%d", rec1.Code)
	}

	req2 := httptest.NewRequest(http.MethodGet, "http://silent.example.com/health", nil)
	req2.Host = "silent.example.com"
	rec2 := httptest.NewRecorder()
	srv.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("rule 302 status=%d", rec2.Code)
	}

	res := store.Query(observability.AccessLogQuery{Limit: 10})
	if res.Total != 1 || res.Entries[0].ServiceID != 301 {
		t.Fatalf("expected only rule 301 in access logs (rule 302 disabled), got %#v", res)
	}
	entry := res.Entries[0]
	if entry.Upstream != backend.URL {
		t.Fatalf("expected upstream %q, got %q", backend.URL, entry.Upstream)
	}
	if entry.BytesOut != int64(len("hello-upstream")) {
		t.Fatalf("expected bytes_out=%d, got %d", len("hello-upstream"), entry.BytesOut)
	}
	if strings.Contains(entry.Path, "secret999") {
		t.Fatalf("expected query secret redacted, got %q", entry.Path)
	}

	// Prometheus metrics MUST still track rule 302 even though access logging is disabled!
	snap := observability.DefaultBusinessMetrics().Snapshot("local")
	found302 := false
	for _, item := range snap.HTTP {
		if item.ServiceID == 302 && item.RequestsByStatus["2xx"] > 0 {
			found302 = true
		}
	}
	if !found302 {
		t.Fatalf("expected rule 302 Prometheus business metrics recorded independently of access_log_enabled=false")
	}
}
