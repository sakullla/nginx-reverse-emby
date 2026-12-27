package observability

import (
	"bytes"
	"io"
	"log/slog"
	"strings"
	"testing"
)

func TestPolicyModeOutcomesAreCountedWithoutLoggingEveryCheck(t *testing.T) {
	var log, metrics bytes.Buffer
	r := NewRecorder(slog.New(slog.NewTextHandler(&log, nil)))
	for range 64 {
		r.Observe(t.Context(), Event{Name: PolicyEvaluation, Outcome: "checked"})
	}
	if log.Len() != 0 {
		t.Fatalf("successful checks produced %d bytes of info logs", log.Len())
	}
	r.Observe(t.Context(), Event{Name: PolicyEvaluation, Outcome: "would-deny"})
	r.Observe(t.Context(), Event{Name: PolicyDegraded, Outcome: "check-failed"})
	r.Observe(t.Context(), Event{Name: PolicyEvaluation, Outcome: "unbounded-input"})
	if err := r.WritePrometheus(&metrics); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		PolicyEvaluation + `_total{outcome="checked"} 64`,
		PolicyEvaluation + `_total{outcome="would-deny"} 1`,
		PolicyDegraded + `_total{outcome="check-failed"} 1`,
		PolicyEvaluation + `_total{outcome="unknown"} 1`,
	} {
		if !strings.Contains(metrics.String(), want) {
			t.Fatalf("missing %q in %s", want, metrics.String())
		}
	}
	if !strings.Contains(log.String(), "outcome=would-deny") || !strings.Contains(log.String(), "outcome=check-failed") || strings.Contains(log.String(), "unbounded-input") {
		t.Fatalf("unexpected log: %s", log.String())
	}
}

func BenchmarkPolicyCheckCounters(b *testing.B) {
	r := NewRecorder(slog.New(slog.NewTextHandler(io.Discard, nil)))
	event := Event{Name: PolicyEvaluation, Outcome: "checked", PolicyStage: "ip", PluginID: "waf", InstanceID: "waf-default"}
	b.ReportAllocs()
	for b.Loop() {
		r.Observe(b.Context(), event)
	}
}
