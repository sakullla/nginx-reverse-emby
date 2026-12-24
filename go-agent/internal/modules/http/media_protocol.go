package http

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/traffic"
)

const mediaHeader = "X-Nre-Media"

var (
	mediaCopyBuffers     = sync.Pool{New: func() any { return new([mediaPrefix]byte) }}
	mediaTransferBuffers = sync.Pool{New: func() any { return new([mediaTransferSize]byte) }}
)

func isMediaHeader(name string) bool {
	return len(name) >= len(mediaHeader) &&
		(len(name) == len(mediaHeader) || name[len(mediaHeader)] == '-') &&
		strings.EqualFold(name[:len(mediaHeader)], mediaHeader)
}

func stripMediaHeaders(h http.Header) {
	for k := range h {
		if isMediaHeader(k) {
			delete(h, k)
		}
	}
}

// Hold negotiation controls outside the original request, including the
// headers projected to policy plugins and forwarded to the origin.
func takeMediaHeaders(req *http.Request) (http.Header, *http.Request) {
	for k := range req.Header {
		if isMediaHeader(k) {
			clean := req.WithContext(req.Context())
			clean.Header = req.Header.Clone()
			stripMediaHeaders(clean.Header)
			return req.Header, clean
		}
	}
	return nil, req
}

func mediaBinding(req *http.Request) [32]byte {
	h := sha256.New()
	io.WriteString(h, req.Host+"\n"+req.URL.RequestURI()+"\n")
	headers := req.Header.Clone()
	for _, k := range []string{"Range", "If-Range", "Accept-Encoding", "Connection", "Content-Length"} {
		headers.Del(k)
	}
	_ = headers.Write(h)
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out
}

func mediaCreated(id string) (time.Time, bool) {
	if len(id) != base64.RawURLEncoding.EncodedLen(32) {
		return time.Time{}, false
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(id)
	if err != nil || len(raw) != 32 {
		return time.Time{}, false
	}
	return time.Unix(int64(binary.BigEndian.Uint64(raw[:8])), 0), true
}

type mediaOpen struct {
	session   *mediaSession
	adopted   bool
	prefixMax int64
	clientCtx context.Context
	detach    func() bool
}

func (e *routeEntry) serveMedia(w http.ResponseWriter, req *http.Request, headers http.Header) error {
	op := headers.Get(mediaHeader)
	if headers == nil || (op == "open/1" && (req.TLS == nil || e.media == nil)) {
		return e.serveHTTP(w, req)
	}
	w.Header().Set("Cache-Control", "no-store, private")
	closeHead := op == "close/1" && req.Method == http.MethodHead
	if (req.Method != http.MethodGet && !closeHead) || req.TLS == nil || e.media == nil {
		http.NotFound(w, req)
		return nil
	}
	id := headers.Get(mediaHeader + "-Session")
	created, ok := mediaCreated(id)
	if !ok || req.ContentLength != 0 || len(req.TransferEncoding) > 0 || upgradeType(req.Header) != "" {
		http.Error(w, "invalid media control", 400)
		return nil
	}
	binding := mediaBinding(req)
	if op == "open/1" {
		var secret [32]byte
		if _, err := rand.Read(secret[:]); err != nil {
			return err
		}
		ctx, cancel := context.WithCancel(context.WithoutCancel(req.Context()))
		session, code := e.media.reserve(id, base64.RawURLEncoding.EncodeToString(secret[:]), binding, cancel, created, time.Now())
		if code != 0 {
			cancel()
			http.Error(w, "media open unavailable", code)
			return nil
		}
		stopBridge := context.AfterFunc(req.Context(), session.stop)
		open := &mediaOpen{session: session, detach: stopBridge, clientCtx: req.Context()}
		// Older clients expect a single immediately available, at-most-32 KiB prefix.
		if n, err := strconv.ParseUint(headers.Get(mediaHeader+"-Prefix-Max"), 10, 32); err == nil && n > 0 {
			open.prefixMax = int64(min(n, 256<<10))
		}
		defer func() {
			stopBridge()
			if !open.adopted {
				session.stop()
				session.finish(nil)
			}
		}()
		return e.proxyRequest(w, req.Clone(ctx), open)
	}
	key := headers.Get(mediaHeader + "-Key")
	if op == "close/1" {
		s, code := e.media.closingSession(id, key, binding, created, closeHead)
		if s != nil {
			s.stop()
			select {
			case <-s.done:
			case <-req.Context().Done():
				return req.Context().Err()
			}
		}
		if code == http.StatusNoContent {
			w.Header().Set(mediaHeader, "closed/1")
			w.Header().Set(mediaHeader+"-Session", id)
		}
		w.WriteHeader(code)
		return nil
	}
	if op != "read/1" {
		http.Error(w, "unknown media control", 400)
		return nil
	}
	s := e.media.lookup(id, key, binding)
	if s == nil {
		http.NotFound(w, req)
		return nil
	}
	offset, e1 := strconv.ParseInt(headers.Get(mediaHeader+"-Offset"), 10, 64)
	length, e2 := strconv.ParseInt(headers.Get(mediaHeader+"-Length"), 10, 64)
	ack, e3 := strconv.ParseInt(headers.Get(mediaHeader+"-Ack"), 10, 64)
	if e1 != nil || e2 != nil || e3 != nil {
		http.Error(w, "invalid media interval", 400)
		return nil
	}
	if code := s.startLane(offset, length, ack); code != 0 {
		http.Error(w, "media interval unavailable", code)
		return nil
	}
	defer s.endLane()
	stopWake := context.AfterFunc(req.Context(), s.wake)
	defer stopWake()
	// Wait for the first source bytes before committing a successful response.
	scratch := mediaTransferBuffers.Get().(*[mediaTransferSize]byte)
	defer mediaTransferBuffers.Put(scratch)
	buf := scratch[:min(length, mediaTransferSize)]
	n, more, err := s.readAt(req.Context(), buf, offset)
	if err != nil {
		http.Error(w, "media source unavailable", 502)
		return nil
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.FormatInt(length, 10))
	w.Header().Set(mediaHeader, "data/1")
	w.Header().Set(mediaHeader+"-Offset", strconv.FormatInt(offset, 10))
	w.WriteHeader(http.StatusOK)
	return e.writeMediaInterval(w, req.Context(), s, buf, n, more, offset, length)
}

// Writes available bytes immediately, retaining only a per-request copy buffer.
func (e *routeEntry) writeMediaInterval(w http.ResponseWriter, ctx context.Context, s *mediaSession, buf []byte, n int, more bool, offset, length int64) error {
	stopWake := context.AfterFunc(ctx, s.wake)
	defer stopWake()
	controller := http.NewResponseController(w)
	defer controller.SetWriteDeadline(time.Time{})
	recorder := traffic.NewHTTPRuleRecorder(e.rule.ID)
	if session := httpRequestSessionFromContext(ctx); session != nil {
		recorder.OnTransfer(session.RecordTransfer)
	}
	defer recorder.Close()
	deadlineRefresh := s.route.idle / 4
	var lastDeadline time.Time
	var err error
	for {
		now := time.Now()
		if lastDeadline.IsZero() || now.Sub(lastDeadline) >= deadlineRefresh {
			_ = controller.SetWriteDeadline(now.Add(s.route.idle))
			lastDeadline = now
		}
		written, writeErr := w.Write(buf[:n])
		recorder.Add(0, int64(written))
		if writeErr != nil || written != n {
			return nil
		}
		offset += int64(n)
		length -= int64(n)
		if length == 0 {
			return nil
		}
		if !more {
			if flushErr := flushBufferedResponse(w); flushErr != nil {
				return nil
			}
		}
		n, more, err = s.readAt(ctx, buf[:min(int64(len(buf)), length)], offset)
		if err != nil {
			return newStartedResponseError(err)
		}
	}
}

func mediaRepresentation(req *http.Request, resp *http.Response) bool {
	if resp.Body == nil || resp.ContentLength <= mediaPrefix || resp.Uncompressed || isMultipartByteranges(resp.Header) {
		return false
	}
	if encoding := resp.Header.Get("Content-Encoding"); encoding != "" && !strings.EqualFold(encoding, "identity") {
		return false
	}
	if resp.StatusCode == http.StatusPartialContent {
		start, end, total, ok := parseContentRange(resp.Header.Get("Content-Range"))
		return ok && hasSingleByteRangeRequest(req.Header.Get("Range")) && start >= 0 && end >= start && total > end && end-start+1 == resp.ContentLength
	}
	return resp.StatusCode == http.StatusOK && resp.Header.Get("Content-Range") == "" &&
		(req.Header.Get("Range") == "" || isInitialFullBodyRangeRequest(req.Header.Get("Range"))) &&
		(isBulkHTTPResponse(resp) || acceptsByteRanges(resp.Header))
}

type mediaSink struct {
	*mediaSession
	header http.Header
}

func (m *mediaSink) Header() http.Header { return m.header }
func (m *mediaSink) WriteHeader(int)     {}
func (m *mediaSink) Flush()              {}

// Transfer responsibility for the single origin response to the bounded
// producer. Losing an individual HTTP request cannot cancel a published lane.
func (e *routeEntry) publishMedia(w http.ResponseWriter, open *mediaOpen, req *http.Request, resp *http.Response, candidate httpCandidate, addr string, start time.Time, headerLatency time.Duration) error {
	s := open.session
	if !s.publish(resp.ContentLength) {
		_ = resp.Body.Close()
		return context.Canceled
	}
	open.adopted = true
	go func() {
		sink := &mediaSink{mediaSession: s, header: make(http.Header)}
		// Rule accounting is performed on actual client writes, including
		// replayed bytes. The internal copy only fills the retention window.
		var internal traffic.Recorder
		var written int64
		var err error
		if state, ok := e.shouldResumeResponse(req, resp); ok && state.validator.ifRange != "" {
			written, err = e.copyResumableBody(sink, req, resp, state, &internal, true)
		} else {
			copyBuf := mediaTransferBuffers.Get().(*[mediaTransferSize]byte)
			written, err = io.CopyBuffer(sink, resp.Body, copyBuf[:])
			mediaTransferBuffers.Put(copyBuf)
			_ = resp.Body.Close()
		}
		if err == nil && written == resp.ContentLength {
			e.observeSuccessfulBackend(candidate, req, addr, headerLatency, time.Since(start), written)
		}
		s.finish(err)
	}()
	firstRead := int64(mediaPrefix)
	if open.prefixMax > 0 {
		firstRead = min(firstRead, open.prefixMax)
	}
	scratch := mediaCopyBuffers.Get().(*[mediaPrefix]byte)
	defer mediaCopyBuffers.Put(scratch)
	prefix := scratch[:firstRead]
	n, more, err := s.readAt(req.Context(), prefix, 0)
	if err != nil {
		s.stop()
		return err
	}
	// Once the key can be seen by the client, losing this connection must
	// not invalidate reads or a prefix replay on another connection.
	if !open.detach() {
		s.stop()
		return context.Canceled
	}
	windowLimit := s.windowLimit()
	copyProxyResponseHeaders(w.Header(), resp.Header, resp.StatusCode)
	e.applyResponseHeaders(w.Header(), req)
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set(mediaHeader, "session/1")
	w.Header().Set(mediaHeader+"-Session", s.id)
	w.Header().Set(mediaHeader+"-Key", s.key)
	w.Header().Set(mediaHeader+"-Length", strconv.FormatInt(resp.ContentLength, 10))
	w.Header().Set(mediaHeader+"-Window", strconv.Itoa(windowLimit))
	w.Header().Set(mediaHeader+"-Max-Read", strconv.Itoa(min(mediaMaxRead, windowLimit)))
	length := int64(n)
	if open.prefixMax > 0 {
		length = min(open.prefixMax, resp.ContentLength)
	}
	if resp.StatusCode == http.StatusPartialContent {
		fullRange := resp.Header.Get("Content-Range")
		begin, _, total, _ := parseContentRange(fullRange)
		w.Header().Set(mediaHeader+"-Range", fullRange)
		w.Header().Set("Content-Range", "bytes "+strconv.FormatInt(begin, 10)+"-"+strconv.FormatInt(begin+length-1, 10)+"/"+strconv.FormatInt(total, 10))
	}
	w.Header().Set("Content-Length", strconv.FormatInt(length, 10))
	w.WriteHeader(resp.StatusCode)
	return e.writeMediaInterval(w, open.clientCtx, s, prefix, n, more, 0, length)
}

// A reused HTTP/1 connection permits an automatic GET replay when the first
// response bytes are lost. An exclusive origin read must resolve uncertainty
// by ending the session. Other requests keep their usual connection pool.
func (e *routeEntry) roundTripRead(req *http.Request, exclusive bool) (*http.Response, error) {
	t := e.transportForRequest(req)
	if !exclusive {
		return t.RoundTrip(req)
	}
	fresh := t.Clone()
	fresh.DisableKeepAlives = true
	defer fresh.CloseIdleConnections()
	return fresh.RoundTrip(req)
}
