package diagnostics

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/control"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
)

func TestScopedDiagnosisRejectsOldTargetAndRedirect(t *testing.T) {
	var forbidden, started atomic.Int32
	outside := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { forbidden.Add(1) }))
	defer outside.Close()
	entry := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started.Add(1)
		http.Redirect(w, r, outside.URL, 302)
	}))
	defer entry.Close()
	rule := model.HTTPRule{ID: 1, Enabled: true, FrontendURL: "https://entry.test", Backends: []model.HTTPBackend{{URL: entry.URL}}}
	handler := newProbeHandler(t, "node", model.Snapshot{Rules: []model.HTTPRule{rule}})
	handler.httpProber = NewHTTPProber(HTTPProberConfig{Attempts: 1})
	msg := control.TaskMessage{TaskType: control.TaskTypeDiagnoseHTTPRule, RawPayload: map[string]any{"service_id": 1, "authorized_targets": []any{outside.URL}}}
	if _, err := handler.HandleTask(t.Context(), msg); !errors.Is(err, errDiagnosticScope) || started.Load() != 0 {
		t.Fatalf("stale target: %v", err)
	}
	msg.RawPayload["authorized_targets"] = []any{entry.URL}
	if _, err := handler.HandleTask(t.Context(), msg); err != nil || started.Load() == 0 || forbidden.Load() != 0 {
		t.Fatalf("redirect: %v, started=%d outside=%d", err, started.Load(), forbidden.Load())
	}
}
