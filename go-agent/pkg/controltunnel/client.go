package controltunnel

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

type clientConn struct {
	net.Conn
	wire        net.Conn
	client      *http.Client
	endpoint    string
	id          string
	maxFragment int
	ctx         context.Context
	cancel      context.CancelFunc
	once        sync.Once

	writeMu       sync.Mutex
	writeSeq      uint64
	writeClosed   bool
	deadlineMu    sync.Mutex
	writeDeadline time.Time
	writeCancel   context.CancelCauseFunc
	writeTimer    *time.Timer
}

// DialContext opens a raw connection at the full endpoint URL. The endpoint
// must use the already selected panel origin, API prefix and Path. Callers must
// authenticate the inner TLS connection before sending control credentials.
// The context only bounds connection establishment.
func DialContext(ctx context.Context, endpoint string, transport http.RoundTripper) (net.Conn, error) {
	parsed, err := url.Parse(endpoint)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") ||
		parsed.Hostname() == "" || parsed.User != nil || parsed.Opaque != "" ||
		parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" ||
		!strings.HasSuffix(parsed.Path, Path) {
		return nil, errors.New("invalid Agent tunnel endpoint")
	}
	c := &clientConn{
		client: &http.Client{
			Transport: transport,
			Timeout:   exchangeLimit,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		endpoint: parsed.String(),
	}
	reply, err := c.exchange(ctx, openOperation, 0, nil)
	if err != nil {
		return nil, err
	}
	id := reply.Header.Get(sessionHeader)
	negotiated := negotiatedFragmentLimit(reply.Header.Get(maxFragmentHeader))
	status := reply.StatusCode
	_ = reply.Body.Close()
	decoded, err := base64.RawURLEncoding.DecodeString(id)
	if status != http.StatusCreated || err != nil || len(decoded) != sessionBytes {
		return nil, fmt.Errorf("Agent tunnel open returned status %d or invalid routing data", status)
	}
	c.id = id
	c.maxFragment = negotiated
	c.ctx, c.cancel = context.WithCancel(context.Background())
	c.Conn, c.wire = net.Pipe()
	if err := ctx.Err(); err != nil {
		_ = c.Close()
		return nil, err
	}
	go c.receive()
	return c, nil
}

func (c *clientConn) Close() error {
	c.once.Do(func() {
		c.cancel()
		_ = c.Conn.Close()
		_ = c.wire.Close()
		go c.closeRemote()
	})
	return nil
}

func (c *clientConn) closeRemote() {
	ctx, cancel := context.WithTimeout(context.Background(), openTimeout)
	defer cancel()
	if reply, err := c.exchange(ctx, closeOperation, 0, nil); err == nil {
		_ = reply.Body.Close()
	}
}

func (c *clientConn) fragmentLimit() int {
	if c.maxFragment <= 0 {
		return maxFragment
	}
	return c.maxFragment
}

func (c *clientConn) exchange(ctx context.Context, op string, seq uint64, data []byte) (*http.Response, error) {
	var body io.Reader = http.NoBody
	if len(data) != 0 {
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, body)
	if err != nil {
		return nil, err
	}
	// Keep http.NoBody / GetBody intact so Go's HTTP/2 transport can retry
	// streams rejected before processing (for example on server graceful GOAWAY
	// or REFUSED_STREAM). Server-side strict sequence checks still reject any
	// duplicate exchange with 409 Conflict, preventing silent byte replay.
	req.Header.Set(operationHeader, op)
	if c.id != "" {
		req.Header.Set(sessionHeader, c.id)
	}
	if op == openOperation {
		req.Header.Set(maxFragmentHeader, strconv.Itoa(maxNegotiatedFragment))
	}
	if op == readOperation || op == writeOperation {
		req.Header.Set(sequenceHeader, strconv.FormatUint(seq, 10))
	}
	if op == readOperation {
		if limit := c.fragmentLimit(); limit > maxFragment {
			req.Header.Set(maxFragmentHeader, strconv.Itoa(limit))
		}
	}
	if len(data) != 0 {
		req.Header.Set("Content-Type", "application/octet-stream")
	}
	return c.client.Do(req)
}

// Write acknowledges bytes after the peer consumes their HTTP fragment.
func (c *clientConn) Write(p []byte) (int, error) {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if c.writeClosed || c.ctx.Err() != nil {
		return 0, net.ErrClosed
	}
	ctx, cancel := context.WithCancelCause(c.ctx)
	c.deadlineMu.Lock()
	c.writeCancel = cancel
	c.updateWriteTimerLocked()
	c.deadlineMu.Unlock()
	defer func() {
		c.deadlineMu.Lock()
		c.writeCancel = nil
		c.updateWriteTimerLocked()
		c.deadlineMu.Unlock()
		cancel(nil)
	}()
	limit := c.fragmentLimit()
	written := 0
	for len(p) != 0 {
		if err := context.Cause(ctx); err != nil {
			return written, err
		}
		n := min(len(p), limit)
		reply, err := c.exchange(ctx, writeOperation, c.writeSeq, p[:n])
		if err != nil {
			// Once the request is in flight, a timeout or network failure
			// leaves its delivery uncertain. Do not permit another write.
			cause := context.Cause(ctx)
			_ = c.Close()
			if cause != nil {
				return written, cause
			}
			return written, err
		}
		_ = reply.Body.Close()
		if reply.StatusCode == http.StatusGone {
			// The inner peer may have closed after sending its final bytes.
			// Keep receiving until the server's read endpoint reports EOF.
			c.writeClosed = true
			return written, net.ErrClosed
		}
		if reply.StatusCode != http.StatusNoContent {
			_ = c.Close()
			return written, fmt.Errorf("Agent tunnel write returned status %d", reply.StatusCode)
		}
		c.writeSeq++
		written += n
		p = p[n:]
	}
	return written, nil
}

func (c *clientConn) SetDeadline(t time.Time) error {
	if err := c.SetReadDeadline(t); err != nil {
		return err
	}
	return c.SetWriteDeadline(t)
}

func (c *clientConn) SetWriteDeadline(t time.Time) error {
	c.deadlineMu.Lock()
	defer c.deadlineMu.Unlock()
	if c.ctx.Err() != nil {
		return net.ErrClosed
	}
	c.writeDeadline = t
	c.updateWriteTimerLocked()
	return nil
}

func (c *clientConn) updateWriteTimerLocked() {
	if c.writeTimer != nil {
		c.writeTimer.Stop()
		c.writeTimer = nil
	}
	if c.writeDeadline.IsZero() || c.writeCancel == nil {
		return
	}
	remaining := time.Until(c.writeDeadline)
	if remaining <= 0 {
		c.writeCancel(os.ErrDeadlineExceeded)
		return
	}
	var timer *time.Timer
	timer = time.AfterFunc(remaining, func() {
		c.deadlineMu.Lock()
		defer c.deadlineMu.Unlock()
		if c.writeTimer == timer {
			c.writeCancel(os.ErrDeadlineExceeded)
		}
	})
	c.writeTimer = timer
}

func (c *clientConn) receive() {
	defer c.Close()
	for seq := uint64(0); ; seq++ {
		reply, err := c.exchange(c.ctx, readOperation, seq, nil)
		if err != nil {
			return
		}
		switch reply.StatusCode {
		case http.StatusNoContent:
			_ = reply.Body.Close()
			// A proxy can manufacture empty results. Bound polling even
			// when they arrive without waiting for the listener's deadline.
			timer := time.NewTimer(100 * time.Millisecond)
			select {
			case <-timer.C:
			case <-c.ctx.Done():
				timer.Stop()
				return
			}
			continue
		case http.StatusOK:
		default:
			_ = reply.Body.Close()
			return
		}
		limit := c.fragmentLimit()
		chunk, err := io.ReadAll(io.LimitReader(reply.Body, int64(limit)+1))
		_ = reply.Body.Close()
		if err != nil || len(chunk) == 0 || len(chunk) > limit {
			return
		}
		n, err := c.wire.Write(chunk)
		if err != nil || n != len(chunk) {
			return
		}
	}
}
