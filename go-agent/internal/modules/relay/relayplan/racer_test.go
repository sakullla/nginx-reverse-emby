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
