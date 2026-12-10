//go:build integration

package http

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
)

func testMediaID() string {
	var data [32]byte
	_, _ = rand.Read(data[:])
	binary.BigEndian.PutUint64(data[:8], uint64(time.Now().Unix()))
	return base64.RawURLEncoding.EncodeToString(data[:])
}

type mediaReply struct {
	status  int
	headers http.Header
	body    []byte
	err     error
}

func mediaRequest(client *http.Client, url, op, id, key, auth string, extra http.Header) mediaReply {
	return mediaMethod(client, http.MethodGet, url, op, id, key, auth, extra)
}
func mediaMethod(client *http.Client, method, url, op, id, key, auth string, extra http.Header) mediaReply {
	req, err := http.NewRequest(method, url, nil)
	if err != nil {
		return mediaReply{err: err}
	}
	req.Header.Set(mediaHeader, op)
	req.Header.Set(mediaHeader+"-Session", id)
	req.Header.Set("Authorization", auth)
	req.Header.Set("Accept-Encoding", "identity")
	if key != "" {
		req.Header.Set(mediaHeader+"-Key", key)
	}
	for k, vs := range extra {
		for _, v := range vs {
			req.Header.Add(k, v)
		}
	}
	resp, err := client.Do(req)
	if err != nil {
		return mediaReply{err: err}
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	return mediaReply{resp.StatusCode, resp.Header, body, err}
}

func mediaInterval(offset, length, ack int) http.Header {
	return http.Header{mediaHeader + "-Offset": {strconv.Itoa(offset)}, mediaHeader + "-Length": {strconv.Itoa(length)}, mediaHeader + "-Ack": {strconv.Itoa(ack)}}
}
func testMediaServer(origin string, enabled bool) *Server {
	return NewServer(model.HTTPListener{Rules: []model.HTTPRule{{ID: 53, Enabled: true, FrontendURL: "https://127.0.0.1", Backends: []model.HTTPBackend{{URL: origin}}, RillightAcceleration: enabled}}})
}

func BenchmarkMediaReadInterval(b *testing.B) {
	const length = 256 << 10
	entry := &routeEntry{media: &mediaRoute{idle: time.Minute}}
	id := testMediaID()
	req := httptest.NewRequest(http.MethodGet, "https://media.example/movie", nil)
	_, cancel := context.WithCancel(req.Context())
	defer cancel()
	now := time.Now()
	session, code := entry.media.reserve(id, "bench-key", mediaBinding(req), cancel, now.Truncate(time.Second), now)
	if code != 0 || !session.publish(length) {
		b.Fatalf("reserve and publish returned %d", code)
	}
	defer session.stop()
	if _, err := session.Write(make([]byte, length)); err != nil {
		b.Fatal(err)
	}
	session.finish(nil)
	headers := mediaInterval(0, length, 0)
	headers.Set(mediaHeader, "read/1")
	headers.Set(mediaHeader+"-Session", id)
	headers.Set(mediaHeader+"-Key", "bench-key")
	w := &discardResponseWriter{header: make(http.Header)}
	b.SetBytes(length)
	b.ReportAllocs()
	for b.Loop() {
		if err := entry.serveMedia(w, req, headers); err != nil {
			b.Fatal(err)
		}
		if w.header.Get(mediaHeader) != "data/1" {
			b.Fatal("media replay did not serve the interval")
		}
	}
}

type throttledMediaWriter struct {
	http.ResponseWriter
	once    sync.Once
	first   chan struct{}
	release <-chan struct{}
}

func (w *throttledMediaWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func (w *throttledMediaWriter) Write(data []byte) (int, error) {
	n, err := w.ResponseWriter.Write(data)
	w.once.Do(func() {
		_ = http.NewResponseController(w.ResponseWriter).Flush()
		close(w.first)
		<-w.release
		panic(http.ErrAbortHandler)
	})
	return n, err
}

func TestIntegrationMediaTwoConnectionsOneSource(t *testing.T) {
	content := make([]byte, 3<<20)
	for i := range content {
		content[i] = byte(i % 251)
	}
	var origins atomic.Int32
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origins.Add(1)
		for k := range r.Header {
			if isMediaHeader(k) {
				t.Errorf("origin saw control header %q", k)
			}
		}
		w.Header().Set("Content-Type", "video/mp4")
		w.Header().Set("Content-Length", strconv.Itoa(len(content)))
		w.Header().Set("ETag", `"stable"`)
		_, _ = w.Write(content)
	}))
	defer origin.Close()
	entry := testMediaServer(origin.URL, true)
	first, release := make(chan struct{}), make(chan struct{})
	var armFault, paused atomic.Bool
	var peerMu sync.Mutex
	peers := map[string]bool{}
	front := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(mediaHeader) == "read/1" && armFault.Load() {
			peerMu.Lock()
			peers[r.RemoteAddr] = true
			peerMu.Unlock()
			if paused.CompareAndSwap(false, true) {
				w = &throttledMediaWriter{ResponseWriter: w, first: first, release: release}
			}
		}
		entry.ServeHTTP(w, r)
	}))
	defer front.Close()
	releaseFirst := sync.OnceFunc(func() { close(release) })
	defer releaseFirst()
	url := front.URL + "/movie?sig=one"
	clients := []*http.Client{front.Client(), {Transport: front.Client().Transport.(*http.Transport).Clone(), Timeout: 8 * time.Second}}
	defer clients[1].CloseIdleConnections()
	id := testMediaID()
	open := mediaRequest(clients[0], url, "open/1", id, "", "media-user", nil)
	if open.err != nil || open.status != 200 || open.headers.Get(mediaHeader) != "session/1" || !bytes.Equal(open.body, content[:len(open.body)]) || len(open.body) == 0 {
		t.Fatalf("open status=%d prefix=%d err=%v", open.status, len(open.body), open.err)
	}
	key := open.headers.Get(mediaHeader + "-Key")
	defer mediaRequest(clients[0], url, "close/1", id, key, "media-user", nil)
	if key == "" || open.headers.Get(mediaHeader+"-Length") != strconv.Itoa(len(content)) {
		t.Fatal("missing media negotiation data")
	}
	for _, bad := range []mediaReply{
		mediaRequest(clients[0], url, "open/1", id, "", "media-user", nil),
		mediaRequest(clients[0], url, "read/1", id, key, "different", mediaInterval(0, 8, 0)),
		mediaRequest(clients[0], url+"x", "read/1", id, key, "media-user", mediaInterval(0, 8, 0)),
		mediaRequest(clients[0], url, "read/1", id, "wrong", "media-user", mediaInterval(0, 8, 0)),
	} {
		if bad.status != 404 && bad.status != 409 {
			t.Fatalf("invalid control accepted: %d", bad.status)
		}
	}
	armFault.Store(true)
	start := len(open.body)
	split := start + 1<<20
	a := make(chan mediaReply, 1)
	go func() {
		a <- mediaRequest(clients[0], url, "read/1", id, key, "media-user", mediaInterval(start, split-start, start))
	}()
	select {
	case <-first:
	case <-time.After(3 * time.Second):
		t.Fatal("first lane did not deliver payload")
	}
	b := mediaRequest(clients[1], url, "read/1", id, key, "media-user", mediaInterval(split, len(content)-split, start))
	if b.err != nil || b.status != 200 || !bytes.Equal(b.body, content[split:]) {
		t.Fatalf("second lane status=%d bytes=%d err=%v", b.status, len(b.body), b.err)
	}
	releaseFirst()
	part := <-a
	if part.err == nil || len(part.body) >= split-start || !bytes.Equal(part.body, content[start:start+len(part.body)]) {
		t.Fatalf("faulted lane bytes=%d err=%v", len(part.body), part.err)
	}
	replay := mediaRequest(clients[1], url, "read/1", id, key, "media-user", mediaInterval(start, split-start, start))
	if replay.err != nil || !bytes.Equal(replay.body, content[start:split]) {
		t.Fatalf("replaying failed interval: %d %v", replay.status, replay.err)
	}
	peerMu.Lock()
	n := len(peers)
	peerMu.Unlock()
	if n < 2 || origins.Load() != 1 {
		t.Fatalf("physical connections=%d origin requests=%d", n, origins.Load())
	}
}

func TestIntegrationMediaSeekAndIdleRetireSource(t *testing.T) {
	const size = 16 << 20
	var active, calls, refused atomic.Int32
	stopped := make(chan struct{}, 4)
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		n := active.Add(1)
		defer func() { active.Add(-1); stopped <- struct{}{} }()
		if n != 1 {
			refused.Add(1)
			w.WriteHeader(403)
			return
		}
		offset := 0
		if r.Header.Get("Range") != "" {
			offset = 4194304
		}
		w.Header().Set("Content-Type", "video/mp4")
		w.Header().Set("Content-Length", strconv.Itoa(size-offset))
		if offset > 0 {
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", offset, size-1, size))
			w.WriteHeader(206)
		}
		payload := bytes.Repeat([]byte{byte(offset / (1 << 20))}, 64<<10)
		if _, err := w.Write(payload); err != nil {
			return
		}
		_ = http.NewResponseController(w).Flush()
		<-r.Context().Done()
	}))
	defer origin.Close()
	s := testMediaServer(origin.URL, true)
	route := s.routeFor("127.0.0.1", "/movie")
	route.media.idle = 750 * time.Millisecond
	front := httptest.NewTLSServer(s)
	defer front.Close()
	client := front.Client()
	url := front.URL + "/movie"
	id := testMediaID()
	open := mediaRequest(client, url, "open/1", id, "", "user", nil)
	if open.headers.Get(mediaHeader) != "session/1" {
		t.Fatalf("open %d %v", open.status, open.err)
	}
	if mediaRequest(client, url, "close/1", id, open.headers.Get(mediaHeader+"-Key"), "user", nil).status != 204 {
		t.Fatal("close failed")
	}
	next := testMediaID()
	seek := mediaRequest(client, url, "open/1", next, "", "user", http.Header{"Range": {"bytes=4194304-"}})
	if seek.status != 206 || seek.headers.Get(mediaHeader+"-Range") != "bytes 4194304-16777215/16777216" || len(seek.body) == 0 || seek.body[0] != 4 {
		t.Fatalf("seek status=%d err=%v", seek.status, seek.err)
	}
	for i := 0; i < 2; i++ {
		select {
		case <-stopped:
		case <-time.After(3 * time.Second):
			t.Fatal("orphaned source after losing all lanes")
		}
	}
	if active.Load() != 0 || refused.Load() != 0 || calls.Load() != 2 {
		t.Fatalf("active=%d refused=%d total=%d", active.Load(), refused.Load(), calls.Load())
	}
	if retry := mediaRequest(client, url, "open/1", next, "", "user", nil); retry.status != 409 || calls.Load() != 2 {
		t.Fatal("ambiguous open reached origin twice")
	}
}

func TestIntegrationMediaFallbackStripsControlHeaders(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		t.Run(strconv.FormatBool(enabled), func(t *testing.T) {
			var calls atomic.Int32
			origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				for k := range r.Header {
					if isMediaHeader(k) {
						t.Errorf("leaked control %q", k)
					}
				}
				w.Header().Set(mediaHeader, "session/1")
				w.Header().Set(mediaHeader+"-Key", "forged")
				w.Header().Set("Content-Range", "bytes 2-5/9")
				w.WriteHeader(206)
				_, _ = io.WriteString(w, "2345")
			}))
			defer origin.Close()
			front := httptest.NewTLSServer(testMediaServer(origin.URL, enabled))
			defer front.Close()
			got := mediaRequest(front.Client(), front.URL+"/movie", "open/1", testMediaID(), "", "user", http.Header{"Range": {"bytes=2-5"}})
			if got.status != 206 || string(got.body) != "2345" || got.headers.Get(mediaHeader) != "" || got.headers.Get(mediaHeader+"-Key") != "" || got.headers.Get("Content-Range") != "bytes 2-5/9" || calls.Load() != 1 {
				t.Fatalf("fallback status=%d header=%v body=%q calls=%d", got.status, got.headers, got.body, calls.Load())
			}
		})
	}
}

func TestIntegrationMediaTruncationAndEarlyCancel(t *testing.T) {
	var calls atomic.Int32
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "video/mp4")
		w.Header().Set("Content-Length", "1048576")
		_, _ = w.Write(make([]byte, 65536))
	}))
	defer origin.Close()
	s := testMediaServer(origin.URL, true)
	front := httptest.NewTLSServer(s)
	defer front.Close()
	url, id := front.URL+"/movie", testMediaID()
	client := front.Client()
	if got := mediaRequest(client, url, "close/1", id, "", "user", nil); got.status != 404 {
		t.Fatalf("early cancel %d", got.status)
	}
	if got := mediaRequest(client, url, "open/1", id, "", "user", nil); got.status != 409 || calls.Load() != 0 {
		t.Fatal("late open after early cancel reached the source")
	}
	id = testMediaID()
	open := mediaRequest(client, url, "open/1", id, "", "user", nil)
	k := open.headers.Get(mediaHeader + "-Key")
	if k == "" {
		t.Fatal("session was not negotiated")
	}
	if got := mediaRequest(client, url, "read/1", id, k, "user", mediaInterval(65536, 4096, 0)); got.status != 502 || calls.Load() != 1 {
		t.Fatalf("truncated suffix returned %d, origin calls=%d", got.status, calls.Load())
	}
	if got := mediaRequest(client, url, "read/1", id, k, "user", mediaInterval(0, mediaMaxRead+1, 0)); got.status != 416 {
		t.Fatal("oversized lane was accepted")
	}
	s.setMediaState(false, true)
	if got := mediaRequest(client, url, "read/1", id, k, "user", mediaInterval(0, 8, 0)); got.status != 404 && got.status != 410 {
		t.Fatalf("retired rule accepted read %d", got.status)
	}
	if got := mediaRequest(client, url, "open/1", testMediaID(), "", "user", nil); got.status != 503 || calls.Load() != 1 {
		t.Fatal("retired rule reopened origin")
	}
}

func TestIntegrationMediaUnknownUpstreamCommitIsNotRetried(t *testing.T) {
	var calls atomic.Int32
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		_ = conn.Close()
	}))
	defer origin.Close()
	rule := model.HTTPRule{ID: 1, Enabled: true, FrontendURL: "https://127.0.0.1", Backends: []model.HTTPBackend{{URL: origin.URL + "/a"}, {URL: origin.URL + "/b"}}, RillightAcceleration: true}
	s, err := newServerWithResilience(model.HTTPListener{Rules: []model.HTTPRule{rule}}, nil, Providers{}, model.NewCache(model.BackendCacheConfig{}), NewSharedTransport(), StreamResilienceOptions{SameBackendRetryAttempts: 3})
	if err != nil {
		t.Fatal(err)
	}
	front := httptest.NewTLSServer(s)
	defer front.Close()
	if got := mediaRequest(front.Client(), front.URL+"/movie", "open/1", testMediaID(), "", "user", nil); got.status != 502 || calls.Load() != 1 {
		t.Fatalf("ambiguous source commit status=%d origin calls=%d", got.status, calls.Load())
	}
}

func TestIntegrationMediaWindowWrapAndSerialOriginResume(t *testing.T) {
	const cut = mediaWindow + 98765
	content := make([]byte, mediaWindow*2+7123)
	for i := range content {
		content[i] = byte((i/197 + i) % 251)
	}
	var active, calls atomic.Int32
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := active.Add(1)
		defer active.Add(-1)
		if n != 1 {
			w.WriteHeader(403)
			return
		}
		calls.Add(1)
		w.Header().Set("ETag", `"same"`)
		w.Header().Set("Content-Type", "video/mp4")
		if r.Header.Get("Range") == "" {
			w.Header().Set("Content-Length", strconv.Itoa(len(content)))
			_, _ = w.Write(content[:cut])
			return
		}
		if r.Header.Get("If-Range") != `"same"` || r.Header.Get("Range") != fmt.Sprintf("bytes=%d-", cut) {
			t.Errorf("invalid resume %q", r.Header.Get("Range"))
			w.WriteHeader(416)
			return
		}
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", cut, len(content)-1, len(content)))
		w.Header().Set("Content-Length", strconv.Itoa(len(content)-cut))
		w.WriteHeader(206)
		_, _ = w.Write(content[cut:])
	}))
	defer origin.Close()
	s := testMediaServer(origin.URL, true)
	s.routeFor("127.0.0.1", "/movie").resilience = StreamResilienceOptions{ResumeEnabled: true, ResumeMaxAttempts: 1}
	front := httptest.NewTLSServer(s)
	defer front.Close()
	url, id := front.URL+"/movie", testMediaID()
	client := front.Client()
	open := mediaRequest(client, url, "open/1", id, "", "user", nil)
	key := open.headers.Get(mediaHeader + "-Key")
	defer mediaRequest(client, url, "close/1", id, key, "user", nil)
	if key == "" || !bytes.Equal(open.body, content[:len(open.body)]) {
		t.Fatal("missing or altered prefix")
	}
	for offset := len(open.body); offset < len(content); {
		n := min(mediaMaxRead-19, len(content)-offset)
		read := mediaRequest(client, url, "read/1", id, key, "user", mediaInterval(offset, n, offset))
		if read.err != nil || read.status != 200 || !bytes.Equal(read.body, content[offset:offset+n]) {
			t.Fatalf("read at %d length %d got %d bytes, status=%d err=%v", offset, n, len(read.body), read.status, read.err)
		}
		offset += n
	}
	if calls.Load() != 2 {
		t.Fatalf("origin calls=%d", calls.Load())
	}
}

func TestIntegrationMediaRetirementRequiresOriginalRouteAndKey(t *testing.T) {
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "video/mp4")
		w.Header().Set("Content-Length", "1048576")
		_, _ = w.Write(make([]byte, 65536))
		_ = http.NewResponseController(w).Flush()
		<-r.Context().Done()
	}))
	defer origin.Close()
	a, b := testMediaServer(origin.URL, true), testMediaServer(origin.URL, true)
	var current atomic.Pointer[Server]
	current.Store(a)
	// The same public authority and credentials can route to either instance.
	front := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { current.Load().ServeHTTP(w, r) }))
	defer front.Close()
	url, id := front.URL+"/movie", testMediaID()
	client := front.Client()
	open := mediaRequest(client, url, "open/1", id, "", "user", nil)
	key := open.headers.Get(mediaHeader + "-Key")
	if key == "" {
		t.Fatal("missing session key")
	}
	defer mediaRequest(client, url, "close/1", id, key, "user", nil)
	closeAt := func(s *Server, secret, auth string, expected int) {
		t.Helper()
		current.Store(s)
		if got := mediaRequest(client, url, "close/1", id, secret, auth, nil); got.status != expected {
			t.Fatalf("close on expected route=%t expected key=%t got %d want %d", s == a, secret == key, got.status, expected)
		}
	}
	closeAt(b, key, "user", 404)
	closeAt(a, key, "other", 404)
	closeAt(a, "wrong", "user", 404)
	read := mediaRequest(client, url, "read/1", id, key, "user", mediaInterval(0, 16, 0))
	if read.status != 200 || len(read.body) != 16 {
		t.Fatal("wrong entry retired a live origin")
	}
	closeAt(a, key, "user", 204)
	closeAt(a, key, "user", 204)
	closeAt(a, "wrong", "user", 404)
	closeAt(a, "", "user", 404)
	closeAt(a, key, "other", 404)
	closeAt(b, key, "user", 404)
}

func TestMediaEarlyCloseCannotExhaustOtherRoutes(t *testing.T) {
	a, b := &mediaRoute{idle: mediaIdleTimeout}, &mediaRoute{idle: mediaIdleTimeout}
	var binding [32]byte
	now := time.Now()
	mediaRegistry.Lock()
	before := len(mediaRegistry.recent)
	mediaRegistry.Unlock()
	for i := 0; i < mediaMaxIDs+1; i++ {
		if _, code := a.closingSession(testMediaID(), "", binding, now, true); code != 404 {
			t.Fatalf("unknown close confirmed: %d", code)
		}
	}
	mediaRegistry.Lock()
	after := len(mediaRegistry.recent)
	mediaRegistry.Unlock()
	if after != before || len(a.early) != mediaMaxEarlyClosesPerRoute {
		t.Fatalf("unknown closes changed quotas: recent %d -> %d, early=%d", before, after, len(a.early))
	}
	overflowID := testMediaID()
	if _, code := a.closingSession(overflowID, "", binding, now, true); code != 404 {
		t.Fatal("overflow early close confirmed")
	}
	if _, code := a.reserve(overflowID, "secret", binding, func() {}, now, time.Now()); code != 409 {
		t.Fatal("unrecordable late open reached origin admission")
	}
	// A nonce created later than the overflow fence cannot be a late canceled open.
	next := now.Add(time.Second)
	newer, code := a.reserve(testMediaID(), "secret", binding, func() {}, next, next)
	if code != 0 {
		t.Fatalf("later nonce blocked: %d", code)
	}
	newer.stop()
	newer.finish(nil)
	// Use an actually fenced nonce and identical credentials on another rule.
	var id string
	for early := range a.early {
		id = early.id
		break
	}
	if _, code := a.reserve(id, "secret", binding, func() {}, now, time.Now()); code != 409 {
		t.Fatal("early close allowed late open on the same route")
	}
	session, code := b.reserve(id, "other-secret", binding, func() {}, now, time.Now())
	if code != 0 {
		t.Fatalf("independent rule unable to open: %d", code)
	}
	session.stop()
	session.finish(nil)
}

func TestIntegrationMediaHeadCloseBeforeOpenAcknowledgement(t *testing.T) {
	opened := make(chan struct{})
	exited := make(chan struct{})
	var calls atomic.Int32
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			close(opened)
			defer close(exited)
		}
		<-r.Context().Done()
	}))
	defer origin.Close()
	a, b := testMediaServer(origin.URL, true), testMediaServer(origin.URL, true)
	var current atomic.Pointer[Server]
	current.Store(a)
	front := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { current.Load().ServeHTTP(w, r) }))
	defer front.Close()
	url, id := front.URL+"/video", testMediaID()
	client := front.Client()
	done := make(chan mediaReply, 1)
	go func() { done <- mediaRequest(client, url, "open/1", id, "", "user", nil) }()
	select {
	case <-opened:
	case <-time.After(3 * time.Second):
		t.Fatal("origin did not see open")
	}
	headClose := func(server *Server, nonce, key string, code int) {
		t.Helper()
		current.Store(server)
		got := mediaMethod(client, http.MethodHead, url, "close/1", nonce, key, "user", nil)
		if got.err != nil || got.status != code || len(got.body) != 0 {
			t.Fatalf("HEAD close status=%d bytes=%d err=%v", got.status, len(got.body), got.err)
		}
		if code == 204 {
			if got.headers.Get(mediaHeader) != "closed/1" || got.headers.Get(mediaHeader+"-Session") != nonce {
				t.Fatal("unbound retirement receipt")
			}
		} else if got.headers.Get(mediaHeader) != "" || got.headers.Get(mediaHeader+"-Session") != "" {
			t.Fatal("unsuccessful close exposed retirement receipt")
		}
	}
	headClose(b, id, "", 404)
	headClose(a, id, "wrong", 404)
	headClose(a, id, "", 204)
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("opener not retired")
	}
	select {
	case <-exited:
	case <-time.After(3 * time.Second):
		t.Fatal("source not released")
	}
	headClose(a, id, "", 204)
	headClose(a, id, "wrong", 404)
	headClose(b, id, "", 404)
	headClose(a, testMediaID(), "", 404)
	if calls.Load() != 1 {
		t.Fatalf("HEAD control opened %d additional origins", calls.Load()-1)
	}
}

func TestIntegrationMediaExtendedPrefixDoesNotWaitForFullPrefix(t *testing.T) {
	t.Run("completed", func(t *testing.T) { verifyExtendedPrefix(t, false) })
	t.Run("interrupted", func(t *testing.T) { verifyExtendedPrefix(t, true) })
}

func verifyExtendedPrefix(t *testing.T, interrupt bool) {
	t.Helper()
	const begin = 1024
	const prefixLength = 256 << 10
	data := make([]byte, 512<<10)
	for i := range data {
		data[i] = byte(i % 251)
	}
	release := make(chan struct{})
	releaseTail := sync.OnceFunc(func() { close(release) })
	var calls atomic.Int32
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", begin, len(data)-1, len(data)))
		w.Header().Set("Content-Length", strconv.Itoa(len(data)-begin))
		w.Header().Set("Content-Type", "video/mp4")
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write(data[begin : begin+4096])
		w.(http.Flusher).Flush()
		select {
		case <-release:
			_, _ = w.Write(data[begin+4096:])
		case <-r.Context().Done():
		}
	}))
	defer origin.Close()
	entry := httptest.NewTLSServer(testMediaServer(origin.URL, true))
	defer entry.Close()
	defer releaseTail()
	client := entry.Client()
	client.Timeout = 5 * time.Second
	id := testMediaID()
	req, err := http.NewRequest(http.MethodGet, entry.URL+"/movie", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set(mediaHeader, "open/1")
	req.Header.Set(mediaHeader+"-Session", id)
	req.Header.Set(mediaHeader+"-Prefix-Max", "1048576")
	req.Header.Set("Range", "bytes=1024-")
	req.Header.Set("Accept-Encoding", "identity")
	req.Header.Set("Authorization", "user")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	key := resp.Header.Get(mediaHeader + "-Key")
	defer mediaRequest(client, entry.URL+"/movie", "close/1", id, key, "user", nil)
	if key == "" || resp.ContentLength != prefixLength || resp.StatusCode != http.StatusPartialContent || resp.Header.Get("Content-Range") != fmt.Sprintf("bytes %d-%d/%d", begin, begin+prefixLength-1, len(data)) {
		t.Fatalf("invalid negotiated prefix status=%d length=%d range=%q", resp.StatusCode, resp.ContentLength, resp.Header.Get("Content-Range"))
	}
	first := make([]byte, 4096)
	if _, err := io.ReadFull(resp.Body, first); err != nil || !bytes.Equal(first, data[begin:begin+4096]) {
		t.Fatalf("first segment: %v", err)
	}
	if interrupt {
		if err := resp.Body.Close(); err != nil {
			t.Fatal(err)
		}
		releaseTail()
		lane := mediaRequest(client, entry.URL+"/movie", "read/1", id, key, "user", mediaInterval(len(first), prefixLength-len(first), len(first)))
		if lane.status != 200 || !bytes.Equal(lane.body, data[begin+len(first):begin+prefixLength]) || calls.Load() != 1 {
			t.Fatalf("interrupted prefix recovery: status=%d bytes=%d origins=%d", lane.status, len(lane.body), calls.Load())
		}
		return
	}
	releaseTail()
	rest, err := io.ReadAll(resp.Body)
	if err != nil || !bytes.Equal(rest, data[begin+4096:begin+prefixLength]) {
		t.Fatalf("tail length=%d error=%v", len(rest), err)
	}
	lane := mediaRequest(client, entry.URL+"/movie", "read/1", id, key, "user", mediaInterval(prefixLength, 2048, prefixLength))
	if lane.status != 200 || !bytes.Equal(lane.body, data[begin+prefixLength:begin+prefixLength+2048]) || calls.Load() != 1 {
		t.Fatalf("join status=%d origin reads=%d", lane.status, calls.Load())
	}
}

func TestIntegrationMediaLargeWindowAndMaxRead(t *testing.T) {
	const size = mediaWindow + (2 << 20)
	content := make([]byte, size)
	for i := range content {
		content[i] = byte((i/257 + i) % 251)
	}
	var calls atomic.Int32
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "video/mp4")
		w.Header().Set("Content-Length", strconv.Itoa(len(content)))
		_, _ = w.Write(content)
	}))
	defer origin.Close()
	front := httptest.NewTLSServer(testMediaServer(origin.URL, true))
	defer front.Close()
	url, id := front.URL+"/movie", testMediaID()
	clients := make([]*http.Client, 4)
	clients[0] = front.Client()
	for i := 1; i < len(clients); i++ {
		clients[i] = &http.Client{Transport: front.Client().Transport.(*http.Transport).Clone(), Timeout: 10 * time.Second}
		defer clients[i].CloseIdleConnections()
	}
	open := mediaRequest(clients[0], url, "open/1", id, "", "user", nil)
	if open.err != nil || open.status != 200 || open.headers.Get(mediaHeader) != "session/1" {
		t.Fatalf("open status=%d err=%v", open.status, open.err)
	}
	key := open.headers.Get(mediaHeader + "-Key")
	defer mediaRequest(clients[0], url, "close/1", id, key, "user", nil)
	if got := open.headers.Get(mediaHeader + "-Window"); got != strconv.Itoa(mediaWindow) {
		t.Fatalf("window=%q want %d", got, mediaWindow)
	}
	if got := open.headers.Get(mediaHeader + "-Max-Read"); got != strconv.Itoa(mediaMaxRead) {
		t.Fatalf("max-read=%q want %d", got, mediaMaxRead)
	}
	// Issue four concurrent 4 MiB lanes spanning the 16 MiB window from ack=len(open.body).
	ack := len(open.body)
	results := make([]mediaReply, 4)
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(lane int) {
			defer wg.Done()
			off := ack + lane*mediaMaxRead
			results[lane] = mediaRequest(clients[lane], url, "read/1", id, key, "user", mediaInterval(off, mediaMaxRead, ack))
		}(i)
	}
	wg.Wait()
	for i, got := range results {
		off := ack + i*mediaMaxRead
		if got.err != nil || got.status != 200 || !bytes.Equal(got.body, content[off:off+mediaMaxRead]) {
			t.Fatalf("lane %d status=%d bytes=%d err=%v", i, got.status, len(got.body), got.err)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("origin calls=%d want 1", calls.Load())
	}
}

func TestMediaWindowBudgetScalesUnderConcurrency(t *testing.T) {
	route := &mediaRoute{idle: mediaIdleTimeout}
	var binding [32]byte
	now := time.Now()
	mediaRegistry.Lock()
	initialBytes := mediaRegistry.windowBytes
	mediaRegistry.Unlock()

	const fullSlots = mediaMaxWindowBytes / mediaWindow
	sessions := make([]*mediaSession, 0, fullSlots+1)
	defer func() {
		for _, s := range sessions {
			s.stop()
			s.finish(nil)
		}
	}()
	for i := 0; i < fullSlots; i++ {
		s, code := route.reserve(testMediaID(), fmt.Sprintf("k-%d", i), binding, func() {}, now, now)
		if code != 0 || !s.publish(mediaWindow*2) {
			t.Fatalf("session %d reserve/publish failed: %d", i, code)
		}
		sessions = append(sessions, s)
		if s.windowLimit() != mediaWindow || len(s.window) != mediaWindow {
			t.Fatalf("session %d windowLimit=%d len=%d want %d", i, s.windowLimit(), len(s.window), mediaWindow)
		}
	}
	overflow, code := route.reserve(testMediaID(), "k-overflow", binding, func() {}, now, now)
	if code != 0 || !overflow.publish(mediaWindow*2) {
		t.Fatalf("overflow reserve/publish failed: %d", code)
	}
	sessions = append(sessions, overflow)
	if overflow.windowLimit() != mediaMinWindow || len(overflow.window) != mediaMinWindow {
		t.Fatalf("overflow windowLimit=%d len=%d want %d", overflow.windowLimit(), len(overflow.window), mediaMinWindow)
	}
	for _, s := range sessions {
		s.stop()
		s.finish(nil)
	}
	sessions = nil
	mediaRegistry.Lock()
	finalBytes := mediaRegistry.windowBytes
	mediaRegistry.Unlock()
	if finalBytes != initialBytes {
		t.Fatalf("windowBytes leaked: got %d want %d", finalBytes, initialBytes)
	}
}
