package http

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"testing"
)

type responseReaderOnly struct{ io.Reader }

type discardResponseWriter struct{ header http.Header }

func (w *discardResponseWriter) Header() http.Header { return w.header }

func (*discardResponseWriter) WriteHeader(int) {}

func (*discardResponseWriter) Write(p []byte) (int, error) { return len(p), nil }

func BenchmarkCopyResponseNetworkBody(b *testing.B) {
	for _, size := range []int{128, 32768, 1 << 20} {
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			payload := make([]byte, size)
			w := &discardResponseWriter{header: make(http.Header)}
			b.SetBytes(int64(size))
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				resp := &http.Response{StatusCode: 200, ContentLength: int64(size), Header: make(http.Header), Body: io.NopCloser(responseReaderOnly{bytes.NewReader(payload)})}
				if n, err := copyResponse(w, resp, nil); err != nil || n != int64(size) {
					b.Fatalf("copy = %d, %v", n, err)
				}
			}
		})
	}
}
