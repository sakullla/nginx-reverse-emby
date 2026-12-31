package observability

import (
	"context"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
)

func TestHealthConsecutiveTransitionsAndExpiry(t *testing.T) {
	for _, isolate := range []bool{false, true} {
		g := &HealthGroup{}
		g.Add("local", 5, 9, "http", 1, model.HealthCheck{IntervalSeconds: 5, TimeoutSeconds: 1, ExpectedStatus: 401, Failures: 2, Recoveries: 2, Isolate: isolate}, nil)
		item := g.targets[healthKey{5, 1}]
		now := time.Now()
		for i, status := range []int{401, 503, 401, 503, 503, 401, 401} {
			item.observe(now, time.Millisecond, status, nil)
			failed := i == 4 || i == 5
			if (item.sample.State == "unhealthy") != failed || g.Isolated(5, 1) != (isolate && failed) || g.Isolated(6, 1) || g.Isolated(5, 0) {
				t.Fatalf("sample %d: %+v", i, item.sample)
			}
		}
		item.observe(now, time.Second, 0, context.DeadlineExceeded)
		item.observe(now.Add(time.Minute), time.Second, 0, context.DeadlineExceeded)
		if item.sample.State != "unknown" || item.sample.Reason != "timeout" || item.sample.Isolated {
			t.Fatal(item.sample)
		}
	}
}
