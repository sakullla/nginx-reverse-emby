package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
)

func TestHealthIdleHTTPIsolationRecoveryAndNoRedirect(t *testing.T) {
	var code atomic.Int32
	code.Store(503)
	var leaked atomic.Bool
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirected" || r.URL.RawQuery != "" {
			leaked.Store(true)
		}
		if r.URL.Path != "/ready" {
			w.WriteHeader(500)
			return
		}
		w.Header().Set("Location", "/redirected")
		w.WriteHeader(int(code.Load()))
	}))
	defer origin.Close()
	rule := model.HTTPRule{ID: 451, Enabled: true, Revision: 10, FrontendURL: "http://demo.test", HealthCheck: &model.HealthCheck{Path: "/ready", ExpectedStatus: 200, IntervalSeconds: 1, TimeoutSeconds: 1, Failures: 1, Recoveries: 1, Isolate: true}, Backends: []model.HTTPBackend{{URL: origin.URL + "/a"}, {URL: origin.URL + "/b"}}}
	s, err := newServer(model.HTTPListener{Rules: []model.HTTPRule{rule}}, nil, Providers{}, model.NewCache(model.BackendCacheConfig{}), NewSharedTransport())
	if err != nil {
		t.Fatal(err)
	}
	r := &Runtime{}
	if err := r.registerHealth(s); err != nil {
		t.Fatal(err)
	}
	r.health.Start(nil)
	defer r.health.Stop()
	var e *routeEntry
	for _, routes := range s.routes {
		e = routes[0]
	}
	if e == nil {
		t.Fatal("missing route")
	}
	wait := func(isolated bool) {
		t.Helper()
		for until := time.Now().Add(4 * time.Second); time.Now().Before(until); {
			if r.health.Isolated(rule.ID, 0) == isolated && r.health.Isolated(rule.ID, 1) == isolated {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("isolation did not reach %v", isolated)
	}
	wait(true)
	if _, err := e.candidates(context.Background()); err == nil {
		t.Fatal("all isolated targets were offered as fallback")
	}
	code.Store(200)
	wait(false)
	if cs, err := e.candidates(context.Background()); err != nil || len(cs) == 0 {
		t.Fatal(err)
	}
	code.Store(302)
	wait(true)
	if leaked.Load() {
		t.Fatal("health check followed a redirect")
	}
}
