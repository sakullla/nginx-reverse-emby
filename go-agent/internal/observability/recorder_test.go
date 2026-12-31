package observability

import (
	"io"
	"log/slog"
	"testing"
)

func BenchmarkPolicyCheckCounters(b *testing.B) {
	r := NewRecorder(slog.New(slog.NewTextHandler(io.Discard, nil)))
	event := Event{Name: PolicyEvaluation, Outcome: "checked", PolicyStage: "ip", PluginID: "waf", InstanceID: "waf-default"}
	b.ReportAllocs()
	for b.Loop() {
		r.Observe(b.Context(), event)
	}
}
