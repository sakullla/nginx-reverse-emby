package relayplan

import (
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"time"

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

func TestSinglePathRecordsDialOutcomeOnce(t *testing.T) {
	path := Path{Key: "only"}
	req := Request{Paths: []Path{path}, Target: "example.test:443"}
	cache := model.NewCache(model.BackendCacheConfig{})
	r := Racer{Cache: cache, Dialer: pathDialFunc(func(context.Context, Request, Path) (net.Conn, relay.DialResult, error) {
		return nil, relay.DialResult{}, errors.New("dial failed")
	})}
	result, err := r.Race(context.Background(), req)
	if !errors.Is(err, ErrNoRelayPathSucceeded) || len(result.Attempts) != 1 || result.Attempts[0].Error != "dial failed" {
		t.Fatalf("failure result = %+v, %v", result, err)
	}
	conn, peer := net.Pipe()
	defer conn.Close()
	defer peer.Close()
	r.Dialer = pathDialFunc(func(context.Context, Request, Path) (net.Conn, relay.DialResult, error) {
		return conn, relay.DialResult{SelectedAddress: "127.0.0.1:443"}, nil
	})
	result, err = r.Race(context.Background(), req)
	if err != nil || result.Conn != conn || result.Selected.Key != path.Key || result.DialResult.SelectedAddress != "127.0.0.1:443" || len(result.Attempts) != 1 || !result.Attempts[0].Success {
		t.Fatalf("success result = %+v, %v", result, err)
	}
	observation := cache.Summary(r.pathObservationKey(req, path))
	if observation.RecentSucceeded != 1 || observation.RecentFailed != 1 {
		t.Fatalf("observation = %+v", observation)
	}
}

func TestSinglePathCancellationClosesLateConnection(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	conn, peer := net.Pipe()
	defer conn.Close()
	defer peer.Close()
	r := Racer{Dialer: pathDialFunc(func(context.Context, Request, Path) (net.Conn, relay.DialResult, error) {
		cancel()
		return conn, relay.DialResult{}, nil
	})}
	got, err := r.Race(ctx, Request{Paths: []Path{{Key: "only"}}})
	if !errors.Is(err, context.Canceled) || got.Conn != nil {
		t.Fatalf("canceled result = %+v, %v", got, err)
	}
	_ = peer.SetReadDeadline(time.Now().Add(time.Second))
	if _, err := peer.Read(make([]byte, 1)); err != io.EOF {
		t.Fatalf("canceled connection was not closed: %v", err)
	}
}

func TestAcceleratedPathsCommitOnlyOnce(t *testing.T) {
	paths := []Path{{Key: "first", Hops: []relay.Hop{{Listener: relay.Listener{RelayAcceleration: true}}}}, {Key: "second"}}
	for _, committed := range []bool{true, false} {
		calls := 0
		r := Racer{Concurrency: 2, Dialer: pathDialFunc(func(_ context.Context, req Request, path Path) (net.Conn, relay.DialResult, error) {
			calls++
			if len(req.Options) != 1 || !req.Options[0].SingleOpen {
				t.Fatal("missing single open constraint")
			}
			if path.Key == "first" {
				if committed {
					return nil, relay.DialResult{}, relay.ErrOpenCommitted
				}
				return nil, relay.DialResult{}, errors.New("prepare failed")
			}
			c, other := net.Pipe()
			other.Close()
			return c, relay.DialResult{}, nil
		})}
		res, err := r.Race(t.Context(), Request{Network: "tcp", Paths: paths})
		if committed {
			if calls != 1 || !errors.Is(err, relay.ErrOpenCommitted) {
				t.Fatalf("ambiguous outcome: %d calls, %v", calls, err)
			}
		} else {
			if err != nil || calls != 2 || res.Selected.Key != "second" {
				t.Fatalf("preparation failed: %d calls, %v", calls, err)
			}
			res.Conn.Close()
		}
	}
}

func TestCanceledSingleOpenRetainsCommittedOutcome(t *testing.T) {
	for _, tc := range []struct {
		name                    string
		cancelOuter, returnConn bool
		cause                   error
	}{
		{"inner cancellation", false, false, context.Canceled},
		{"inner deadline", false, false, context.DeadlineExceeded},
		{"outer cancellation", true, false, context.Canceled},
		{"late connected socket", true, true, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			count := 0
			r := Racer{Dialer: pathDialFunc(func(context.Context, Request, Path) (net.Conn, relay.DialResult, error) {
				count++
				if tc.cancelOuter {
					cancel()
				}
				if tc.returnConn {
					conn, peer := net.Pipe()
					t.Cleanup(func() { peer.Close() })
					return conn, relay.DialResult{}, nil
				}
				return nil, relay.DialResult{}, errors.Join(relay.ErrOpenCommitted, tc.cause)
			})}
			paths := []Path{{Key: "a", Hops: []relay.Hop{{Listener: relay.Listener{RelayAcceleration: true}}}}, {Key: "b"}}
			_, err := r.Race(ctx, Request{Network: "tcp", Paths: paths})
			if count != 1 || !errors.Is(err, relay.ErrOpenCommitted) || (tc.cancelOuter && !errors.Is(err, context.Canceled)) {
				t.Fatalf("%d attempts, error %v", count, err)
			}
		})
	}
}
