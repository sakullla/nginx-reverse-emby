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
