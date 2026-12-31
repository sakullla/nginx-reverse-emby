package relayplan

import (
	"context"
	"errors"
	"net"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/relay"
)

type pathDialFunc func(context.Context, Request, Path) (net.Conn, relay.DialResult, error)

func (f pathDialFunc) DialPath(ctx context.Context, req Request, path Path) (net.Conn, relay.DialResult, error) {
	return f(ctx, req, path)
}

func BenchmarkRaceSinglePath(b *testing.B) {
	conn, peer := net.Pipe()
	defer conn.Close()
	defer peer.Close()
	r := Racer{Dialer: pathDialFunc(func(context.Context, Request, Path) (net.Conn, relay.DialResult, error) {
		return conn, relay.DialResult{}, nil
	})}
	req := Request{Paths: []Path{{Key: "only"}}}
	b.ReportAllocs()
	for b.Loop() {
		got, err := r.Race(context.Background(), req)
		if err != nil || got.Conn != conn {
			b.Fatal("unexpected race result", err)
		}
	}
}

func TestHealthChecksDoNotChangeTrafficScores(t *testing.T) {
	cache := model.NewCache(model.BackendCacheConfig{})
	req := Request{Network: "tcp", Target: "shared.example:443", Paths: []Path{{Key: "one"}, {Key: "two"}}}
	success := false
	r := Racer{Cache: cache, Concurrency: 1, Dialer: pathDialFunc(func(context.Context, Request, Path) (net.Conn, relay.DialResult, error) {
		if !success {
			return nil, relay.DialResult{}, errors.New("down")
		}
		c, peer := net.Pipe()
		peer.Close()
		return c, relay.DialResult{}, nil
	})}
	key := r.pathObservationKey(req, req.Paths[0])
	cache.ObserveBackendFailure(key)
	before := cache.Summary(key)
	backoff := cache.IsInBackoff(key)
	for _, ok := range []bool{false, true} {
		success = ok
		result, err := r.Race(context.WithoutCancel(WithActiveCheck(context.Background())), req)
		if (err == nil) != ok {
			t.Fatal(err)
		}
		if result.Conn != nil {
			result.Conn.Close()
		}
		after := cache.Summary(key)
		if after.RecentFailed != before.RecentFailed || after.RecentSucceeded != before.RecentSucceeded || cache.IsInBackoff(key) != backoff || cache.Summary(r.pathObservationKey(req, req.Paths[1])).RecentFailed != 0 {
			t.Fatal("probe mutated shared business observations", after)
		}
	}
}
