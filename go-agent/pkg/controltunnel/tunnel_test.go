package controltunnel

import (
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
	"time"
)

const testPath = "/mount/api" + Path

func TestTunnelThroughBufferedHTTPProxy(t *testing.T) {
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
	finish := make(chan struct{})
	defer close(finish)
	go func() {
		endpoint, err := listener.Accept()
		if err != nil {
			serverResult <- err
			return
		}
		defer endpoint.Close()
		_ = endpoint.SetDeadline(time.Now().Add(8 * time.Second))
		conn := tls.Server(endpoint, serverConfig)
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
		// Wait for the receiver so Close cannot remove unread TLS bytes.
		var acknowledgement [1]byte
		_, _ = io.ReadFull(conn, acknowledgement[:])
		<-finish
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
	if _, err := conn.Write([]byte{1}); err != nil {
		t.Fatal(err)
	}
	if err := <-serverResult; err != nil {
		t.Fatal(err)
	}
	if forwarded.Load() < 8 {
		t.Fatalf("expected several separate HTTP exchanges, got %d", forwarded.Load())
	}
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
	_, first := openInProcess(t, l)
	for i := 1; i < maxSessions; i++ {
		openInProcess(t, l)
	}
	r := httptest.NewRequest(http.MethodPost, testPath, nil)
	r.Header.Set(operationHeader, openOperation)
	w := httptest.NewRecorder()
	l.ServeHTTP(w, r)
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("capacity overflow status %d", w.Code)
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

func openInProcess(t *testing.T, l *Listener) (string, net.Conn) {
	t.Helper()
	accepted := make(chan net.Conn, 1)
	go func() {
		conn, _ := l.Accept()
		accepted <- conn
	}()
	r := httptest.NewRequest(http.MethodPost, testPath, nil)
	r.Header.Set(operationHeader, openOperation)
	w := httptest.NewRecorder()
	l.ServeHTTP(w, r)
	if w.Code != http.StatusCreated {
		t.Fatalf("open status %d", w.Code)
	}
	conn := <-accepted
	_ = conn.SetDeadline(time.Now().Add(time.Second))
	return w.Header().Get(sessionHeader), conn
}

func exchangeInProcess(l *Listener, op, id string, seq uint64, data []byte) int {
	r := httptest.NewRequest(http.MethodPost, testPath, bytes.NewReader(data))
	r.Header.Set(operationHeader, op)
	r.Header.Set(sessionHeader, id)
	r.Header.Set(sequenceHeader, strconv.FormatUint(seq, 10))
	w := httptest.NewRecorder()
	l.ServeHTTP(w, r)
	return w.Code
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
