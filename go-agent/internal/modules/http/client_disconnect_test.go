package http

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"syscall"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
)

func TestIsClientDisconnectErrorDistinguishesDownstreamFromUpstream(t *testing.T) {
	liveReq := httptest.NewRequest(http.MethodGet, "http://example.test/video.mkv", nil)
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	canceledReq := liveReq.WithContext(canceledCtx)

	if !isClientDisconnectError(canceledReq, context.Canceled) {
		t.Fatal("expected canceled request context to be classified as client disconnect")
	}
	if !isClientDisconnectError(liveReq, newStartedResponseError(&resumeTransferError{
		stage: "downstream_write",
		err:   syscall.ECONNRESET,
	})) {
		t.Fatal("expected downstream_write ECONNRESET to be classified as client disconnect")
	}
	if !isClientDisconnectError(liveReq, newStartedResponseError(&downstreamWriteError{err: syscall.EPIPE})) {
		t.Fatal("expected downstreamWriteError EPIPE to be classified as client disconnect")
	}
	if isClientDisconnectError(liveReq, newStartedResponseError(&resumeTransferError{
		stage: "upstream_read",
		err:   syscall.ECONNRESET,
	})) {
		t.Fatal("upstream_read ECONNRESET on live request must not be classified as client disconnect")
	}
	if isClientDisconnectError(liveReq, errors.New("dial tcp: connection refused")) {
		t.Fatal("upstream dial failure must not be classified as client disconnect")
	}
}

type failingWriteResponseWriter struct {
	header http.Header
	err    error
}

func (w *failingWriteResponseWriter) Header() http.Header { return w.header }
func (*failingWriteResponseWriter) WriteHeader(int)       {}
func (w *failingWriteResponseWriter) Write([]byte) (int, error) {
	return 0, w.err
}

func TestServeHTTPQuietlyHandlesClientCancelAndDownstreamReset(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/slow" {
			close(started)
			<-release
			return
		}
		w.Header().Set("ETag", `"v1"`)
		w.Header().Set("Content-Length", "1024")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(bytes.Repeat([]byte("a"), 1024))
	}))
	defer upstream.Close()
	defer close(release)

	rule := model.HTTPRule{
		ID:          1,
		FrontendURL: "http://example.test",
		BackendURL:  upstream.URL,
		Backends:    []model.HTTPBackend{{URL: upstream.URL}},
	}
	srv := NewServer(model.HTTPListener{Rules: []model.HTTPRule{rule}})

	var logBuf bytes.Buffer
	origOut := log.Writer()
	log.SetOutput(&logBuf)
	t.Cleanup(func() { log.SetOutput(origOut) })

	// 1. Downstream client cancels while waiting for upstream headers.
	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest(http.MethodGet, "http://example.test/slow", nil).WithContext(ctx)
	rec := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		defer close(done)
		srv.ServeHTTP(rec, req)
	}()
	<-started
	cancel()
	<-done

	if out := logBuf.String(); strings.Contains(out, "[proxy] bad gateway") || strings.Contains(out, "[proxy] roundtrip error") {
		t.Fatalf("client cancel unexpectedly logged proxy error: %s", out)
	}
	if rec.Code != http.StatusOK && rec.Code != 0 {
		t.Fatalf("client cancel should not write 502 status, got %d", rec.Code)
	}

	// 2. Downstream client resets socket during response body write.
	logBuf.Reset()
	resetReq := httptest.NewRequest(http.MethodGet, "http://example.test/video.mkv", nil)
	resetWriter := &failingWriteResponseWriter{header: make(http.Header), err: syscall.ECONNRESET}
	srv.ServeHTTP(resetWriter, resetReq)

	if out := logBuf.String(); strings.Contains(out, "[proxy] bad gateway") || strings.Contains(out, "[proxy] roundtrip error") {
		t.Fatalf("downstream reset unexpectedly logged proxy error: %s", out)
	}

	// Verify healthy upstream was NOT put into backoff by client disconnect.
	verifyRec := httptest.NewRecorder()
	srv.ServeHTTP(verifyRec, httptest.NewRequest(http.MethodGet, "http://example.test/video.mkv", nil))
	if verifyRec.Code != http.StatusOK {
		t.Fatalf("subsequent request status = %d, want 200", verifyRec.Code)
	}
	body, _ := io.ReadAll(verifyRec.Result().Body)
	if len(body) != 1024 {
		t.Fatalf("subsequent body length = %d, want 1024", len(body))
	}
}
