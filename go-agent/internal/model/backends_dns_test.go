//go:build !integration

package model

import (
	"context"
	"net"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type lookupFunc func(context.Context, string) ([]net.IPAddr, error)

func (f lookupFunc) LookupIPAddr(ctx context.Context, host string) ([]net.IPAddr, error) {
	return f(ctx, host)
}

// Done is evaluated when a follower enters the wait select, so tests need no
// scheduler sleeps to ensure concurrent requests have joined the same lookup.
type waitingContext struct {
	context.Context
	joined chan struct{}
	once   sync.Once
}

func (c *waitingContext) Done() <-chan struct{} {
	c.once.Do(func() { close(c.joined) })
	return c.Context.Done()
}

func waitSignal(t *testing.T, ch <-chan struct{}) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for lookup")
	}
}

func TestDNSCoalescesConcurrentMissesAndIsolatesResults(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	cache := NewCache(BackendCacheConfig{Resolver: lookupFunc(func(ctx context.Context, host string) ([]net.IPAddr, error) {
		if calls.Add(1) == 1 {
			close(started)
		}
		select {
		case <-release:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		return []net.IPAddr{{IP: net.ParseIP("10.0.0.1")}, {IP: net.ParseIP("10.0.0.1")}, {IP: net.ParseIP("::1")}, {}}, nil
	})})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	type result struct {
		candidates []Candidate
		err        error
	}
	results := make(chan result, 17)
	resolve := func(ctx context.Context) {
		cs, err := cache.Resolve(ctx, Endpoint{Host: "BACKEND.test", Port: 8096})
		results <- result{cs, err}
	}
	go resolve(ctx)
	waitSignal(t, started)
	for i := 0; i < 16; i++ {
		follower := &waitingContext{Context: ctx, joined: make(chan struct{})}
		go resolve(follower)
		waitSignal(t, follower.joined)
	}
	close(release)
	for i := 0; i < 17; i++ {
		r := <-results
		if r.err != nil {
			t.Fatal(r.err)
		}
		if got := addresses(r.candidates); !reflect.DeepEqual(got, []string{"10.0.0.1:8096", "[::1]:8096"}) {
			t.Fatal(got)
		}
		r.candidates[0].Address = "mutated"
	}
	if calls.Load() != 1 {
		t.Fatalf("resolver calls = %d", calls.Load())
	}
	cs, err := cache.Resolve(ctx, Endpoint{Host: "backend.test", Port: 8096})
	if err != nil || cs[0].Address != "10.0.0.1:8096" {
		t.Fatalf("cache result: %v, %v", cs, err)
	}
}
