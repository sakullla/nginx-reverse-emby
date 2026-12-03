package http

import (
	"context"
	"fmt"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
)

func BenchmarkRouteCandidates(b *testing.B) {
	for _, count := range []int{1, 4} {
		b.Run(fmt.Sprint(count), func(b *testing.B) {
			rule := model.HTTPRule{FrontendURL: "http://edge.test"}
			for i := 0; i < count; i++ {
				rule.Backends = append(rule.Backends, model.HTTPBackend{URL: fmt.Sprintf("http://127.0.0.1:%d/File", 8080+i)})
			}
			entry := NewServer(model.HTTPListener{Rules: []model.HTTPRule{rule}}).routeFor("edge.test", "/")
			b.ReportAllocs()
			for b.Loop() {
				got, err := entry.candidates(context.Background())
				if err != nil || len(got) != count {
					b.Fatalf("candidates returned %d, %v", len(got), err)
				}
			}
		})
	}
}

func TestCandidateOrderWithDuplicateStableIDs(t *testing.T) {
	rule := model.HTTPRule{FrontendURL: "http://edge.test", Backends: []model.HTTPBackend{
		{URL: "http://127.0.0.1/Foo"}, {URL: "http://127.0.0.1/bar"}, {URL: "http://127.0.0.1/foo"},
	}}
	entry := NewServer(model.HTTPListener{Rules: []model.HTTPRule{rule}}).routeFor("edge.test", "/")
	// Stable IDs ignore case, but the backends they name retain case-sensitive paths.
	for _, want := range [][]string{{"/Foo", "/bar", "/foo"}, {"/bar", "/Foo", "/foo"}, {"/Foo", "/foo", "/bar"}} {
		got, err := entry.candidates(context.Background())
		if err != nil || len(got) != len(want) {
			t.Fatalf("candidates returned %d, %v", len(got), err)
		}
		for i := range want {
			if got[i].target.Path != want[i] {
				t.Fatalf("path %d = %q, want %q", i, got[i].target.Path, want[i])
			}
		}
	}
}
