package http

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/traffic"
)

type countingFlushResponseWriter struct {
	header  http.Header
	status  int
	buf     bytes.Buffer
	writes  int
	flushes int
}

func (w *countingFlushResponseWriter) Header() http.Header {
	if w.header == nil {
		w.header = make(http.Header)
	}
	return w.header
}

func (w *countingFlushResponseWriter) WriteHeader(code int) {
	w.status = code
}

func (w *countingFlushResponseWriter) Write(p []byte) (int, error) {
	w.writes++
	return w.buf.Write(p)
}

func (w *countingFlushResponseWriter) Flush() {
	w.flushes++
}

func TestCopyResponseBulkStreamingUsesPooledBulkPathAndPreservesFlushes(t *testing.T) {
	traffic.Reset()
	traffic.SetEnabled(true)
	t.Cleanup(traffic.Reset)

	const totalSize = 1 << 20 // 1 MiB
	payload := bytes.Repeat([]byte("M"), totalSize)

	w := &countingFlushResponseWriter{}
	resp := &http.Response{
		StatusCode:    http.StatusOK,
		ContentLength: totalSize,
		Header: http.Header{
			"Content-Type": {"video/mp4"},
		},
		Body: io.NopCloser(responseReaderOnly{bytes.NewReader(payload)}),
	}

	recorder := traffic.NewHTTPRuleRecorder(8801)
	n, err := copyResponse(w, resp, recorder)
	if err != nil {
		t.Fatalf("copyResponse() error = %v", err)
	}
	if n != totalSize {
		t.Fatalf("copied = %d, want %d", n, totalSize)
	}
	if !bytes.Equal(w.buf.Bytes(), payload) {
		t.Fatal("bulk response payload mismatch")
	}
	// With 256 KiB pooled buffer on 1 MiB bulk response, expect ~4 writes (not 32).
	if w.writes > 8 {
		t.Fatalf("bulk response writes = %d, want <= 8 with 256 KiB pooled copy buffer", w.writes)
	}
	if w.flushes == 0 {
		t.Fatal("expected downstream flushes during bulk response")
	}

	stats := traffic.Snapshot()["traffic"].(map[string]any)
	ruleStats := stats["http_rules"].(map[string]map[string]uint64)["8801"]
	if ruleStats["tx_bytes"] != totalSize {
		t.Fatalf("http rule 8801 tx_bytes = %d, want %d", ruleStats["tx_bytes"], totalSize)
	}
}

func TestCopyResponseStandardAndNDJSONFlushSemantics(t *testing.T) {
	traffic.Reset()
	traffic.SetEnabled(true)
	t.Cleanup(traffic.Reset)

	// NDJSON immediate flush
	ndjsonPayload := []byte("{\"event\":1}\n")
	ndjsonW := &countingFlushResponseWriter{}
	ndjsonResp := &http.Response{
		StatusCode:    http.StatusOK,
		ContentLength: int64(len(ndjsonPayload)),
		Header:        http.Header{"Content-Type": {"application/x-ndjson"}},
		Body:          io.NopCloser(responseReaderOnly{bytes.NewReader(ndjsonPayload)}),
	}
	if n, err := copyResponse(ndjsonW, ndjsonResp, nil); err != nil || n != int64(len(ndjsonPayload)) {
		t.Fatalf("ndjson copyResponse = (%d, %v)", n, err)
	}
	if ndjsonW.flushes < 2 {
		t.Fatalf("ndjson flushes = %d, want >= 2 (header + body)", ndjsonW.flushes)
	}

	// Standard JSON response (non-bulk, 64 KiB pooled path)
	jsonPayload := bytes.Repeat([]byte("a"), 128*1024)
	rec := httptest.NewRecorder()
	jsonResp := &http.Response{
		StatusCode:    http.StatusOK,
		ContentLength: int64(len(jsonPayload)),
		Header:        http.Header{"Content-Type": {"application/json"}},
		Body:          io.NopCloser(responseReaderOnly{bytes.NewReader(jsonPayload)}),
	}
	if n, err := copyResponse(rec, jsonResp, nil); err != nil || n != int64(len(jsonPayload)) {
		t.Fatalf("json copyResponse = (%d, %v)", n, err)
	}
	if !bytes.Equal(rec.Body.Bytes(), jsonPayload) {
		t.Fatal("json response payload mismatch")
	}
}
