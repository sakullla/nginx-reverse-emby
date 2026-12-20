package http

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestResponseCompressionCompressesLargeJSONAndSkipsSmallOrStreaming(t *testing.T) {
	t.Parallel()
	largeJSON := `{"items":[` + strings.Repeat(`{"id":1,"name":"service-alpha","status":"active"},`, 40) + `{"id":2}]}`
	mux := http.NewServeMux()
	mux.HandleFunc("/panel-api/services", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(largeJSON))
	})
	mux.HandleFunc("/panel-api/small", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	mux.HandleFunc("/panel-api/agents/monitor-stream", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte(strings.Repeat("data: ok\n\n", 100)))
	})
	handler := withResponseCompression(mux)

	t.Run("compresses large JSON when gzip accepted", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/panel-api/services", nil)
		req.Header.Set("Accept-Encoding", "gzip, br")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		if got := rec.Header().Get("Content-Encoding"); got != "gzip" {
			t.Fatalf("Content-Encoding = %q, want gzip", got)
		}
		if !strings.Contains(rec.Header().Get("Vary"), "Accept-Encoding") {
			t.Fatalf("Vary = %q, want Accept-Encoding", rec.Header().Get("Vary"))
		}
		if rec.Body.Len() >= len(largeJSON) {
			t.Fatalf("compressed len %d >= raw len %d", rec.Body.Len(), len(largeJSON))
		}
		gr, err := gzip.NewReader(rec.Body)
		if err != nil {
			t.Fatalf("gzip.NewReader: %v", err)
		}
		defer gr.Close()
		plain, err := io.ReadAll(gr)
		if err != nil {
			t.Fatalf("read gzip body: %v", err)
		}
		if string(plain) != largeJSON {
			t.Fatalf("decompressed mismatch: got %d bytes, want %d", len(plain), len(largeJSON))
		}
	})

	t.Run("skips tiny JSON responses below threshold", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/panel-api/small", nil)
		req.Header.Set("Accept-Encoding", "gzip")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if got := rec.Header().Get("Content-Encoding"); got != "" {
			t.Fatalf("Content-Encoding = %q, want empty", got)
		}
		if rec.Body.String() != `{"ok":true}` {
			t.Fatalf("body = %q", rec.Body.String())
		}
	})

	t.Run("skips SSE streams", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/panel-api/agents/monitor-stream", nil)
		req.Header.Set("Accept-Encoding", "gzip")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if got := rec.Header().Get("Content-Encoding"); got != "" {
			t.Fatalf("Content-Encoding = %q, want empty for SSE", got)
		}
	})
}
