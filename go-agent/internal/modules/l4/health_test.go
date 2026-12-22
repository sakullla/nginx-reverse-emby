package l4

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
)

func TestHealthTCPSelectionScopedByService(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	port := l.Addr().(*net.TCPAddr).Port
	s := &Server{ctx: context.Background(), cache: model.NewCache(model.BackendCacheConfig{}), tcpDialer: (&net.Dialer{}).DialContext}
	rule := model.L4Rule{ID: 52, Revision: 11, Enabled: true, Protocol: "tcp", Backends: []model.L4Backend{{Host: "127.0.0.1", Port: port}, {Host: "127.0.0.1", Port: 0}}, HealthCheck: &model.HealthCheck{IntervalSeconds: 1, TimeoutSeconds: 1, Failures: 1, Recoveries: 1, Isolate: true}}
	if err := s.registerHealth([]model.L4Rule{rule}); err != nil {
		t.Fatal(err)
	}
	(&l4GenerationTransaction{server: s}).FinalizeGenerationPublication()
	defer s.health.Stop()
	for until := time.Now().Add(3 * time.Second); time.Now().Before(until) && !s.health.Isolated(rule.ID, 1); {
		time.Sleep(10 * time.Millisecond)
	}
	if !s.health.Isolated(rule.ID, 1) || s.health.Isolated(rule.ID+1, 1) {
		t.Fatal("unexpected isolation")
	}
	candidates, err := eligibleCandidates(s.ctx, s.cache, rule, &s.health)
	if err != nil || len(candidates) != 1 || candidates[0].address != l.Addr().String() {
		t.Fatalf("%+v %v", candidates, err)
	}
	rule.Protocol = "udp"
	if err := s.registerHealth([]model.L4Rule{rule}); err == nil {
		t.Fatal("unsupported UDP health check")
	}
}
