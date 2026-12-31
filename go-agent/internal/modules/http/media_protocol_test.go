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
