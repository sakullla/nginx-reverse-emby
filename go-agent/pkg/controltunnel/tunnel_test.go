package controltunnel

import (
	"bufio"
	"bytes"
	"context"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

const testPath = "/mount/api" + Path

func TestTunnelThroughBufferedHTTPProxy(t *testing.T) {
	if testing.Short() {
		t.Skip("exercises TLS through a real HTTP proxy")
	}
	listener := NewListener()
	mux := http.NewServeMux()
	mux.Handle("POST "+testPath, listener)
	backend := httptest.NewServer(mux)
	defer backend.Close()
	defer listener.Close()
	payload := bytes.Repeat([]byte("private agent request"), maxFragment/4)
	response := bytes.Repeat([]byte("private control response"), maxFragment/4)
	var forwarded atomic.Int64
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != testPath || r.URL.RawQuery != "" ||
			r.Header.Get("Upgrade") != "" || r.Header.Get("Authorization") != "" ||
			r.Header.Get("X-Agent-Token") != "" {
			t.Errorf("invalid outer tunnel request: %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		if bytes.Contains(body, payload[:24]) {
			t.Error("request plaintext reached HTTP proxy")
		}
		req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, backend.URL+testPath, bytes.NewReader(body))
		if err != nil {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		req.Header = r.Header.Clone()
		if len(body) == 0 {
			req.Body = io.NopCloser(bytes.NewReader(nil))
			req.ContentLength = -1
			req.TransferEncoding = []string{"chunked"}
		}
		upstream, err := backend.Client().Do(req)
		if err != nil {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		defer upstream.Body.Close()
		reply, err := io.ReadAll(upstream.Body)
		if err != nil {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		if bytes.Contains(reply, response[:24]) {
			t.Error("response plaintext reached HTTP proxy")
		}
		for _, name := range []string{sessionHeader, "Content-Type"} {
			if value := upstream.Header.Get(name); value != "" {
				w.Header().Set(name, value)
			}
		}
		forwarded.Add(1)
		w.WriteHeader(upstream.StatusCode)
		_, _ = w.Write(reply)
	}))
	defer proxy.Close()

	serverConfig, clientConfig := strictTLS(t)
	serverResult := make(chan error, 1)
	go func() {
		endpoint, err := listener.Accept()
		if err != nil {
			serverResult <- err
			return
		}
		defer endpoint.Close()
		_ = endpoint.SetDeadline(time.Now().Add(8 * time.Second))
		conn := tls.Server(endpoint, serverConfig)
		defer conn.Close()
		got := make([]byte, len(payload))
		if _, err := io.ReadFull(conn, got); err != nil {
			serverResult <- err
			return
		}
		if !bytes.Equal(got, payload) || !strictNegotiated(conn.ConnectionState()) {
			serverResult <- errors.New("payload or strict client authentication mismatch")
			return
		}
		if _, err := conn.Write(response); err != nil {
			serverResult <- err
			return
		}
		serverResult <- nil
	}()

	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	raw, err := DialContext(ctx, proxy.URL+testPath, proxy.Client().Transport)
	cancel() // A completed Dial must survive cancellation of its setup context.
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	_ = raw.SetDeadline(time.Now().Add(8 * time.Second))
	conn := tls.Client(raw, clientConfig)
	if _, err := conn.Write(payload); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, len(response))
	if _, err := io.ReadFull(conn, got); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, response) || !strictNegotiated(conn.ConnectionState()) {
		t.Fatal("payload or strict server authentication mismatch")
	}
	var tail [1]byte
	if _, err := conn.Read(tail[:]); !errors.Is(err, io.EOF) {
		t.Fatalf("read after close: %v", err)
	}
	if err := <-serverResult; err != nil {
		t.Fatal(err)
	}
	if forwarded.Load() < 8 {
		t.Fatalf("expected several separate HTTP exchanges, got %d", forwarded.Load())
	}
}

func TestCloseDeliversAcceptedFinalFragment(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := NewListener()
		defer l.Close()
		id, conn := openInProcess(t, l)
		l.mu.Lock()
		s := l.sessions[id]
		wire := &finalFragmentConn{Conn: s.wire, release: make(chan struct{})}
		s.wire = wire
		l.mu.Unlock()

		response := serveExchange(l, readOperation, id, 0, nil, &tunnelRecorder{ResponseRecorder: httptest.NewRecorder()})
		if n, err := conn.Write([]byte("final")); err != nil || n != len("final") {
			t.Fatalf("inner write: %d, %v", n, err)
		}
		write := serveExchange(l, writeOperation, id, 0, []byte("concurrent"), &tunnelRecorder{ResponseRecorder: httptest.NewRecorder()})
		synctest.Wait()
		if err := conn.Close(); err != nil {
			t.Fatal(err)
		}
		if w := <-write; w.Code != http.StatusGone {
			t.Fatalf("interrupted write: status %d", w.Code)
		}
		close(wire.release)
		if w := <-response; w.Code != http.StatusOK || w.Body.String() != "final" {
			t.Fatalf("final fragment: status %d, body %q", w.Code, w.Body.String())
		}
		if code := exchangeInProcess(l, readOperation, id, 1, nil); code != http.StatusGone {
			t.Fatalf("read after final fragment: status %d", code)
		}
		l.mu.Lock()
		defer l.mu.Unlock()
		if len(l.sessions) != 0 {
			t.Fatal("session remained after EOF")
		}
	})
}

func TestRejectedClientWriteDoesNotDiscardFinalRead(t *testing.T) {
	written := make(chan struct{})
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Header.Get(operationHeader) {
		case openOperation:
			w.Header().Set(sessionHeader, base64.RawURLEncoding.EncodeToString(make([]byte, sessionBytes)))
			w.WriteHeader(http.StatusCreated)
		case writeOperation:
			_, _ = io.Copy(io.Discard, r.Body)
			w.WriteHeader(http.StatusGone)
			close(written)
		case readOperation:
			if r.Header.Get(sequenceHeader) != "0" {
				w.WriteHeader(http.StatusGone)
				return
			}
			select {
			case <-written:
				_, _ = io.WriteString(w, "final")
			case <-r.Context().Done():
			}
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer backend.Close()
	conn, err := DialContext(t.Context(), backend.URL+testPath, backend.Client().Transport)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(time.Second))
	for range 2 {
		if n, err := conn.Write([]byte("rejected")); n != 0 || !errors.Is(err, net.ErrClosed) {
			t.Fatalf("write after peer close: %d, %v", n, err)
		}
	}
	var tail [len("final")]byte
	if _, err := io.ReadFull(conn, tail[:]); err != nil || string(tail[:]) != "final" {
		t.Fatalf("final read: %q, %v", tail, err)
	}
}

type finalFragmentConn struct {
	net.Conn
	release chan struct{}
}

func (c *finalFragmentConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	if n > 0 {
		<-c.release
	}
	return n, err
}

func TestExchangeHoldsSequenceUntilResponseFlush(t *testing.T) {
	for _, flushErr := range []error{nil, os.ErrDeadlineExceeded} {
		name := "delivered"
		if flushErr != nil {
			name = "timed out"
		}
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				l := NewListener()
				defer l.Close()
				id, conn := openInProcess(t, l)
				defer conn.Close()
				flushing := make(chan struct{})
				release := make(chan struct{})
				writer := &tunnelRecorder{ResponseRecorder: httptest.NewRecorder()}
				writer.flush = func() error {
					close(flushing)
					<-release
					if flushErr != nil {
						<-time.After(time.Until(writer.writeDeadline))
					}
					return flushErr
				}
				first := serveExchange(l, readOperation, id, 0, nil, writer)
				if _, err := conn.Write([]byte("first")); err != nil {
					t.Fatal(err)
				}
				<-flushing
				if writer.readDeadline.IsZero() || writer.readDeadline != writer.writeDeadline {
					t.Fatal("request and response did not share a deadline")
				}
				second := serveExchange(l, readOperation, id, 1, nil, &tunnelRecorder{ResponseRecorder: httptest.NewRecorder()})
				nextWrite := make(chan error, 1)
				go func() {
					_, err := conn.Write([]byte("second"))
					nextWrite <- err
				}()
				synctest.Wait()
				select {
				case err := <-nextWrite:
					t.Fatalf("successor read before the first response flushed: %v", err)
				default:
				}
				close(release)
				<-first
				w := <-second
				if flushErr == nil {
					if w.Code != http.StatusOK || w.Body.String() != "second" {
						t.Fatalf("successor: status %d, body %q", w.Code, w.Body.String())
					}
					if err := <-nextWrite; err != nil {
						t.Fatal(err)
					}
				} else if w.Code != http.StatusGone {
					t.Fatalf("successor after failed flush: status %d", w.Code)
				}
			})
		})
	}
}

func cancellableExchange(t *testing.T, op, id string) (*http.Request, context.CancelFunc) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	var body io.Reader
	if op == writeOperation {
		body = bytes.NewReader([]byte("data"))
	}
	r := httptest.NewRequestWithContext(ctx, http.MethodPost, testPath, body)
	r.Header.Set(operationHeader, op)
	r.Header.Set(sessionHeader, id)
	r.Header.Set(sequenceHeader, "0")
	return r, cancel
}

func TestClosingHTTPConnectionAfterFlushPreservesTunnel(t *testing.T) {
	for _, op := range []string{readOperation, writeOperation} {
		t.Run(op, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				l := NewListener()
				defer l.Close()
				id, conn := openInProcess(t, l)
				defer conn.Close()
				r, cancel := cancellableExchange(t, op, id)
				defer cancel()
				w := &tunnelRecorder{ResponseRecorder: httptest.NewRecorder()}
				w.flush = func() error {
					// The client received the full response and closed this HTTP
					// connection before Flush returned to the handler.
					cancel()
					synctest.Wait()
					return nil
				}
				var nextRead uint64
				if op == readOperation {
					nextRead = 1
					go func() { _, _ = conn.Write([]byte("data")) }()
				} else {
					go func() { _, _ = io.ReadFull(conn, make([]byte, 4)) }()
				}
				l.ServeHTTP(w, r)
				if op == readOperation && (w.Code != http.StatusOK || w.Body.String() != "data") ||
					op == writeOperation && w.Code != http.StatusNoContent {
					t.Fatalf("first exchange: status %d, body %q", w.Code, w.Body.String())
				}
				next := serveExchange(l, readOperation, id, nextRead, nil, &tunnelRecorder{ResponseRecorder: httptest.NewRecorder()})
				if _, err := conn.Write([]byte("next")); err != nil {
					t.Fatalf("successful HTTP exchange closed the tunnel: %v", err)
				}
				if reply := <-next; reply.Code != http.StatusOK || reply.Body.String() != "next" {
					t.Fatalf("next exchange: status %d, body %q", reply.Code, reply.Body.String())
				}
			})
		})
	}
}

func TestCancelBlockedExchangeReleasesTunnel(t *testing.T) {
	for _, op := range []string{readOperation, writeOperation} {
		t.Run(op, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				l := NewListener()
				defer l.Close()
				id, conn := openInProcess(t, l)
				defer conn.Close()
				r, cancel := cancellableExchange(t, op, id)
				defer cancel()
				done := make(chan struct{})
				go func() {
					defer close(done)
					l.ServeHTTP(&tunnelRecorder{ResponseRecorder: httptest.NewRecorder()}, r)
				}()
				synctest.Wait()
				cancel()
				synctest.Wait()
				select {
				case <-done:
				default:
					t.Fatal("blocked exchange ignored cancellation")
				}
				if code := exchangeInProcess(l, readOperation, id, 1, nil); code != http.StatusGone {
					t.Fatalf("canceled exchange left a session: %d", code)
				}
			})
		})
	}
}

func TestRejectedChunkedBodyClosesWithinReadDeadline(t *testing.T) {
	if testing.Short() {
		t.Skip("exercises real HTTP connection cleanup")
	}
	l := NewListener()
	defer l.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		l.ServeHTTP(shortReadDeadlineWriter{w}, r)
	}))
	defer server.Close()
	conn, err := net.Dial("tcp", server.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	request := "POST " + testPath + " HTTP/1.1\r\nHost: localhost\r\n" + operationHeader + ": open\r\nTransfer-Encoding: chunked\r\n\r\n1\r\nx\r\n"
	if _, err := io.WriteString(conn, request); err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(conn)
	response, err := http.ReadResponse(reader, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusBadRequest || !response.Close {
		t.Fatalf("response: status %d, close %t", response.StatusCode, response.Close)
	}
	if _, err := reader.ReadByte(); !errors.Is(err, io.EOF) {
		t.Fatalf("read deadline did not close rejected request: %v", err)
	}
}

type shortReadDeadlineWriter struct{ http.ResponseWriter }

func (w shortReadDeadlineWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w shortReadDeadlineWriter) SetReadDeadline(deadline time.Time) error {
	if !deadline.IsZero() {
		deadline = time.Now().Add(100 * time.Millisecond)
	}
	return http.NewResponseController(w.ResponseWriter).SetReadDeadline(deadline)
}

func TestReplayTerminatesSession(t *testing.T) {
	l := NewListener()
	defer l.Close()
	id, conn := openInProcess(t, l)
	defer conn.Close()
	payload := make(chan []byte, 1)
	go func() {
		b := make([]byte, 4)
		_, _ = io.ReadFull(conn, b)
		payload <- b
	}()
	if code := exchangeInProcess(l, writeOperation, id, 0, []byte("data")); code != http.StatusNoContent {
		t.Fatalf("first exchange status %d", code)
	}
	if got := <-payload; string(got) != "data" {
		t.Fatalf("payload %q", got)
	}
	if code := exchangeInProcess(l, writeOperation, id, 0, []byte("data")); code != http.StatusConflict {
		t.Fatalf("replay status %d", code)
	}
	if code := exchangeInProcess(l, writeOperation, id, 1, []byte("next")); code != http.StatusGone {
		t.Fatalf("session still live after replay, status %d", code)
	}
}

func TestPartialWriteInvalidatesSession(t *testing.T) {
	l := NewListener()
	defer l.Close()
	id, conn := openInProcess(t, l)
	received := make(chan byte, 1)
	go func() {
		var one [1]byte
		_, _ = conn.Read(one[:])
		_ = conn.Close()
		received <- one[0]
	}()
	if code := exchangeInProcess(l, writeOperation, id, 0, []byte("part")); code != http.StatusGone {
		t.Fatalf("partial exchange status %d", code)
	}
	if got := <-received; got != 'p' {
		t.Fatalf("first byte %q", got)
	}
	if code := exchangeInProcess(l, writeOperation, id, 0, []byte("part")); code != http.StatusGone {
		t.Fatalf("partial write replay status %d", code)
	}
}

func TestOversizedFragmentAndIdleRelease(t *testing.T) {
	l := NewListener()
	defer l.Close()
	id, conn := openInProcess(t, l)
	defer conn.Close()
	if code := exchangeInProcess(l, writeOperation, id, 0, make([]byte, maxFragment+1)); code != http.StatusBadRequest {
		t.Fatalf("oversized fragment status %d", code)
	}
	if code := exchangeInProcess(l, readOperation, id, 0, nil); code != http.StatusGone {
		t.Fatalf("oversized fragment left session live: %d", code)
	}
	id, idle := openInProcess(t, l)
	defer idle.Close()
	l.mu.Lock()
	s := l.sessions[id]
	s.idleAt = time.Now().Add(-time.Second)
	l.mu.Unlock()
	l.expire(s)
	if code := exchangeInProcess(l, readOperation, id, 0, nil); code != http.StatusGone {
		t.Fatalf("expired session status %d", code)
	}
}

func TestDialDoesNotFollowRedirect(t *testing.T) {
	var followed atomic.Bool
	destination := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		followed.Store(true)
	}))
	defer destination.Close()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, destination.URL+testPath, http.StatusTemporaryRedirect)
	}))
	defer origin.Close()
	if _, err := DialContext(t.Context(), origin.URL+testPath, nil); err == nil || followed.Load() {
		t.Fatalf("redirect was accepted or followed: %v", err)
	}
}

func TestClientRejectsOversizedResponse(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Header.Get(operationHeader) {
		case openOperation:
			w.Header().Set(sessionHeader, base64.RawURLEncoding.EncodeToString(make([]byte, sessionBytes)))
			w.WriteHeader(http.StatusCreated)
		case readOperation:
			_, _ = w.Write(make([]byte, maxFragment+1))
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer backend.Close()
	conn, err := DialContext(t.Context(), backend.URL+testPath, backend.Client().Transport)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(time.Second))
	buf := make([]byte, 1)
	if n, err := conn.Read(buf); n != 0 || !(errors.Is(err, io.EOF) || errors.Is(err, io.ErrClosedPipe)) {
		t.Fatalf("oversized response gave n=%d, err=%v", n, err)
	}
}

func TestListenerCapacityAndClose(t *testing.T) {
	l := NewListener()
	defer l.Close()
	l.SetCapacity(defaultCapacity + 1)
	_, first := openInProcess(t, l)
	for i := 1; i <= defaultCapacity; i++ {
		openInProcess(t, l)
	}
	r := httptest.NewRequest(http.MethodPost, testPath, nil)
	r.Header.Set(operationHeader, openOperation)
	w := &tunnelRecorder{ResponseRecorder: httptest.NewRecorder()}
	l.ServeHTTP(w, r)
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("capacity overflow status %d", w.Code)
	}
	l.SetCapacity(defaultCapacity + 2)
	openInProcess(t, l)
	l.SetCapacity(1)
	l.mu.Lock()
	remaining := len(l.sessions)
	l.mu.Unlock()
	if remaining != defaultCapacity+2 {
		t.Fatalf("shrinking capacity disconnected sessions: %d remain", remaining)
	}
	_ = l.Close()
	if _, err := l.Accept(); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("accept after listener close: %v", err)
	}
	var data [1]byte
	if _, err := first.Read(data[:]); err == nil {
		t.Fatal("accepted session survived listener close")
	}
}

func TestWriteWaitsForAcknowledgementAndHonorsDeadline(t *testing.T) {
	received := make(chan struct{})
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Header.Get(operationHeader) {
		case openOperation:
			w.Header().Set(sessionHeader, base64.RawURLEncoding.EncodeToString(make([]byte, sessionBytes)))
			w.WriteHeader(http.StatusCreated)
		case writeOperation:
			_, _ = io.ReadAll(r.Body)
			close(received)
			<-r.Context().Done()
		case readOperation:
			<-r.Context().Done()
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer backend.Close()
	conn, err := DialContext(t.Context(), backend.URL+testPath, backend.Client().Transport)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	result := make(chan error, 1)
	go func() {
		n, err := conn.Write([]byte("ciphertext"))
		if n != 0 {
			t.Errorf("unacknowledged bytes written: %d", n)
		}
		result <- err
	}()
	select {
	case <-received:
	case <-time.After(time.Second):
		t.Fatal("write did not reach the endpoint")
	}
	if err := conn.SetWriteDeadline(time.Now().Add(20 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	if err := <-result; !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("write error %v", err)
	}
	if _, err := conn.Write([]byte("replay")); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("uncertain write left tunnel usable: %v", err)
	}
}

func TestExchangePreservesRetryBodyContractForHTTP2GoAway(t *testing.T) {
	var seen []*http.Request
	c := &clientConn{
		endpoint: "https://panel.example.test/api" + Path,
		id:       "session-token",
		client: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				seen = append(seen, req)
				return &http.Response{
					StatusCode: http.StatusNoContent,
					Body:       http.NoBody,
					Header:     make(http.Header),
				}, nil
			}),
		},
	}
	if resp, err := c.exchange(t.Context(), readOperation, 0, nil); err != nil {
		t.Fatalf("read exchange error = %v", err)
	} else {
		_ = resp.Body.Close()
	}
	if resp, err := c.exchange(t.Context(), writeOperation, 0, []byte("hello")); err != nil {
		t.Fatalf("write exchange error = %v", err)
	} else {
		_ = resp.Body.Close()
	}
	if len(seen) != 2 {
		t.Fatalf("seen %d requests, want 2", len(seen))
	}
	if seen[0].Body != http.NoBody || seen[0].ContentLength != 0 {
		t.Fatalf("empty-body read request = (%T, len=%d), want http.NoBody len=0", seen[0].Body, seen[0].ContentLength)
	}
	if seen[1].GetBody == nil {
		t.Fatal("write request cleared GetBody, preventing HTTP/2 GOAWAY retries")
	}
	replayed, err := seen[1].GetBody()
	if err != nil {
		t.Fatalf("write GetBody() error = %v", err)
	}
	defer replayed.Close()
	payload, err := io.ReadAll(replayed)
	if err != nil || string(payload) != "hello" {
		t.Fatalf("write GetBody() payload = %q err=%v, want hello", string(payload), err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func openInProcess(t *testing.T, l *Listener) (string, net.Conn) {
	t.Helper()
	accepted := make(chan net.Conn, 1)
	go func() {
		conn, _ := l.Accept()
		accepted <- conn
	}()
	r := httptest.NewRequest(http.MethodPost, testPath, nil)
	r.Header.Set(operationHeader, openOperation)
	w := &tunnelRecorder{ResponseRecorder: httptest.NewRecorder()}
	l.ServeHTTP(w, r)
	if w.Code != http.StatusCreated {
		t.Fatalf("open status %d", w.Code)
	}
	conn := <-accepted
	_ = conn.SetDeadline(time.Now().Add(time.Second))
	return w.Header().Get(sessionHeader), conn
}

func exchangeInProcess(l *Listener, op, id string, seq uint64, data []byte) int {
	return (<-serveExchange(l, op, id, seq, data, &tunnelRecorder{ResponseRecorder: httptest.NewRecorder()})).Code
}

func serveExchange(l *Listener, op, id string, seq uint64, data []byte, w *tunnelRecorder) <-chan *tunnelRecorder {
	r := httptest.NewRequest(http.MethodPost, testPath, bytes.NewReader(data))
	r.Header.Set(operationHeader, op)
	r.Header.Set(sessionHeader, id)
	r.Header.Set(sequenceHeader, strconv.FormatUint(seq, 10))
	done := make(chan *tunnelRecorder, 1)
	go func() {
		l.ServeHTTP(w, r)
		done <- w
	}()
	return done
}

type tunnelRecorder struct {
	*httptest.ResponseRecorder
	readDeadline, writeDeadline time.Time
	flush                       func() error
}

func (w *tunnelRecorder) SetReadDeadline(deadline time.Time) error {
	w.readDeadline = deadline
	return nil
}

func (w *tunnelRecorder) SetWriteDeadline(deadline time.Time) error {
	w.writeDeadline = deadline
	return nil
}

func (w *tunnelRecorder) FlushError() error {
	w.Flush()
	if w.flush != nil {
		return w.flush()
	}
	return nil
}

func strictNegotiated(state tls.ConnectionState) bool {
	return state.Version == tls.VersionTLS13 && state.CurveID == tls.X25519MLKEM768 &&
		len(state.VerifiedChains) > 0 && state.VerifiedChains[0][0].SignatureAlgorithm == x509.MLDSA65
}

func strictTLS(t *testing.T) (*tls.Config, *tls.Config) {
	t.Helper()
	rootKey, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	root := &x509.Certificate{
		SerialNumber: big.NewInt(1), IsCA: true, BasicConstraintsValid: true,
		KeyUsage:  x509.KeyUsageCertSign,
		NotBefore: now.Add(-time.Minute), NotAfter: now.Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, root, root, rootKey.Public(), rootKey)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(cert)
	newLeaf := func(serial int64, name string, use x509.ExtKeyUsage) tls.Certificate {
		key, err := mldsa.GenerateKey(mldsa.MLDSA65())
		if err != nil {
			t.Fatal(err)
		}
		template := &x509.Certificate{
			SerialNumber: big.NewInt(serial), DNSNames: []string{name},
			ExtKeyUsage: []x509.ExtKeyUsage{use}, KeyUsage: x509.KeyUsageDigitalSignature,
			NotBefore: root.NotBefore, NotAfter: root.NotAfter,
		}
		encoded, err := x509.CreateCertificate(rand.Reader, template, cert, key.Public(), rootKey)
		if err != nil {
			t.Fatal(err)
		}
		return tls.Certificate{Certificate: [][]byte{encoded, der}, PrivateKey: key}
	}
	const name = "agent-control.nre.invalid"
	return &tls.Config{
		MinVersion: tls.VersionTLS13, CurvePreferences: []tls.CurveID{tls.X25519MLKEM768},
		ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: roots,
		Certificates: []tls.Certificate{newLeaf(2, name, x509.ExtKeyUsageServerAuth)},
	}, &tls.Config{
		MinVersion: tls.VersionTLS13, CurvePreferences: []tls.CurveID{tls.X25519MLKEM768},
		RootCAs: roots, ServerName: name,
		Certificates: []tls.Certificate{newLeaf(3, "agent", x509.ExtKeyUsageClientAuth)},
	}
}

func TestNegotiatedFragmentCoalescesBulkReads(t *testing.T) {
	l := NewListener()
	defer l.Close()
	var readExchanges atomic.Int64
	var maxResponseBytes atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(operationHeader) == readOperation {
			readExchanges.Add(1)
			rec := &countingResponseWriter{ResponseWriter: w}
			l.ServeHTTP(rec, r)
			for {
				prev := maxResponseBytes.Load()
				if rec.bytes <= prev || maxResponseBytes.CompareAndSwap(prev, rec.bytes) {
					break
				}
			}
			return
		}
		l.ServeHTTP(w, r)
	}))
	defer server.Close()

	const totalBytes = 1 << 20 // 1 MiB across 64 x 16 KiB records
	const recordSize = 16 << 10
	want := bytes.Repeat([]byte("0123456789abcdef"), totalBytes/16)

	serverErr := make(chan error, 1)
	go func() {
		endpoint, err := l.Accept()
		if err != nil {
			serverErr <- err
			return
		}
		defer endpoint.Close()
		for off := 0; off < len(want); off += recordSize {
			if _, err := endpoint.Write(want[off : off+recordSize]); err != nil {
				serverErr <- err
				return
			}
		}
		serverErr <- nil
	}()

	conn, err := DialContext(t.Context(), server.URL+testPath, server.Client().Transport)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))

	got := make([]byte, totalBytes)
	if _, err := io.ReadFull(conn, got); err != nil {
		t.Fatalf("read bulk payload: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("bulk payload corrupted")
	}
	if err := <-serverErr; err != nil {
		t.Fatalf("server write: %v", err)
	}
	if maxResponseBytes.Load() <= maxFragment {
		t.Fatalf("max read fragment = %d, want > legacy %d", maxResponseBytes.Load(), maxFragment)
	}
	// 1 MiB with 512 KiB negotiated fragments should need far fewer than 64 round-trips.
	if reads := readExchanges.Load(); reads > 16 {
		t.Fatalf("read exchanges = %d, want coalesced <= 16", reads)
	}
}

func TestLegacyClientRespectsDefaultFragmentCeiling(t *testing.T) {
	l := NewListener()
	defer l.Close()
	id, conn := openInProcess(t, l)
	defer conn.Close()

	done := make(chan error, 1)
	go func() {
		chunk := bytes.Repeat([]byte("a"), 16<<10)
		for range 4 {
			if _, err := conn.Write(chunk); err != nil {
				done <- err
				return
			}
		}
		done <- nil
	}()

	rec := &tunnelRecorder{ResponseRecorder: httptest.NewRecorder()}
	res := <-serveExchange(l, readOperation, id, 0, nil, rec)
	if res.Code != http.StatusOK {
		t.Fatalf("legacy read status = %d, want 200", res.Code)
	}
	if res.Body.Len() > maxFragment {
		t.Fatalf("legacy read length = %d, exceeds %d", res.Body.Len(), maxFragment)
	}
	if res.Body.Len() != maxFragment {
		t.Fatalf("legacy read did not coalesce two 16 KiB records: got %d, want %d", res.Body.Len(), maxFragment)
	}
	// Drain the remaining 32 KiB so the writer goroutine finishes cleanly.
	rec2 := &tunnelRecorder{ResponseRecorder: httptest.NewRecorder()}
	res2 := <-serveExchange(l, readOperation, id, 1, nil, rec2)
	if res2.Code != http.StatusOK || res2.Body.Len() != maxFragment {
		t.Fatalf("second legacy read: status=%d len=%d", res2.Code, res2.Body.Len())
	}
	if err := <-done; err != nil {
		t.Fatalf("writer error: %v", err)
	}
}

type countingResponseWriter struct {
	http.ResponseWriter
	bytes int64
}

func (w *countingResponseWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *countingResponseWriter) Write(p []byte) (int, error) {
	n, err := w.ResponseWriter.Write(p)
	w.bytes += int64(n)
	return n, err
}
