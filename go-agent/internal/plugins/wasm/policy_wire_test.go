//go:build !integration

package wasm

import (
	"testing"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/plugins/policy"
)

func BenchmarkEvaluateRoundTrip(b *testing.B) {
	for _, tc := range []struct {
		name string
		size int
	}{{"IP", 0}, {"Web", 8192}} {
		b.Run(tc.name, func(b *testing.B) {
			normalized := make([]byte, tc.size)
			reply := []byte{0x0a, 0x02, 0x08, 0x01}
			b.ReportAllocs()
			for b.Loop() {
				request, err := marshalEvaluateRequest(policy.ExtensionHTTP, "probe", nil, normalized)
				if err != nil || len(request) == 0 {
					b.Fatal(err)
				}
				result, err := decodeEvaluateResponse(reply)
				if err != nil || result.Action != policy.ActionAllow {
					b.Fatal(err)
				}
			}
		})
	}
}
