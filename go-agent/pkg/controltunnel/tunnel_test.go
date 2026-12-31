package controltunnel

import (
	"bytes"
	"context"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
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
