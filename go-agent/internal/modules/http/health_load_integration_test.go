//go:build integration

package http

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
)

func TestIntegrationServiceHealthLoad(t *testing.T) {
	mode := os.Getenv("NRE_TEST_HEALTH_MODE")
	switch mode {
	case "":
		t.Skip("manual loopback comparison")
	case "off", "monitor", "isolate":
	default:
		t.Fatal("unknown health load mode")
	}
	var probes, active, peak atomic.Int32
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			probes.Add(1)
			n := active.Add(1)
			defer active.Add(-1)
			for old := peak.Load(); n > old && !peak.CompareAndSwap(old, n); old = peak.Load() {
			}
			time.Sleep(10 * time.Millisecond)
		}
		io.WriteString(w, "ready")
	})
	first, second := httptest.NewServer(handler), httptest.NewServer(handler)
	defer first.Close()
	defer second.Close()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	url := "http://" + listener.Addr().String()
	listener.Close()
	rule := model.HTTPRule{ID: 17, Enabled: true, Revision: 1, FrontendURL: url, Backends: []model.HTTPBackend{{URL: first.URL}, {URL: second.URL}}}
	if mode == "monitor" || mode == "isolate" {
		rule.HealthCheck = &model.HealthCheck{Path: "/health", IntervalSeconds: 1, TimeoutSeconds: 1, Failures: 2, Recoveries: 2, Isolate: mode == "isolate"}
	}
	run, err := Start(t.Context(), []model.HTTPRule{rule}, nil, Providers{})
	if err != nil {
		t.Fatal(err)
	}
	defer run.Close()
	client := http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{MaxIdleConnsPerHost: 8}}
	defer client.CloseIdleConnections()
	var failures atomic.Int32
	request := func() {
		resp, err := client.Get(url + "/media")
		if err != nil {
			failures.Add(1)
			return
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil || resp.StatusCode != 200 || string(body) != "ready" {
			failures.Add(1)
		}
	}
	for i := 0; i < 20; i++ {
		request()
	}
	const count = 4000
	latency := make([]int64, count)
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	var wg sync.WaitGroup
	start := time.Now()
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := i; j < count; j += 8 {
				tick := start.Add(time.Duration(j/8) * 6 * time.Millisecond)
				time.Sleep(time.Until(tick))
				begin := time.Now()
				request()
				latency[j] = time.Since(begin).Microseconds()
			}
		}()
	}
	wg.Wait()
	runtime.ReadMemStats(&after)
	slices.Sort(latency)
	fmt.Printf("health-load mode=%s count=%d failures=%d p50_us=%d p95_us=%d p99_us=%d alloc_B_per_req=%d goroutines=%d probes=%d probe_peak=%d elapsed_ms=%d\n", mode, count, failures.Load(), latency[count/2], latency[count*95/100], latency[count*99/100], (after.TotalAlloc-before.TotalAlloc)/count, runtime.NumGoroutine(), probes.Load(), peak.Load(), time.Since(start).Milliseconds())
	if failures.Load() != 0 || peak.Load() > 16 || (mode == "off") != (probes.Load() == 0) {
		t.Fatal("unexpected traffic or probe count")
	}
}
