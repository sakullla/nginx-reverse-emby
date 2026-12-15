package http

import (
	"bufio"
	"errors"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/observability"
)

type accessLogResponseWriter struct {
	w          http.ResponseWriter
	status     int
	bytesOut   int64
	wroteHead  bool
}

func newAccessLogResponseWriter(w http.ResponseWriter) *accessLogResponseWriter {
	return &accessLogResponseWriter{w: w, status: http.StatusOK}
}

func (rw *accessLogResponseWriter) Header() http.Header {
	return rw.w.Header()
}

func (rw *accessLogResponseWriter) WriteHeader(code int) {
	if !rw.wroteHead {
		rw.status = code
		rw.wroteHead = true
	}
	rw.w.WriteHeader(code)
}

func (rw *accessLogResponseWriter) Write(p []byte) (int, error) {
	if !rw.wroteHead {
		rw.status = http.StatusOK
		rw.wroteHead = true
	}
	n, err := rw.w.Write(p)
	rw.bytesOut += int64(n)
	return n, err
}

func (rw *accessLogResponseWriter) Flush() {
	if f, ok := rw.w.(http.Flusher); ok {
		f.Flush()
	}
}

func (rw *accessLogResponseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	h, ok := rw.w.(http.Hijacker)
	if !ok {
		return nil, nil, errors.New("hijack not supported")
	}
	return h.Hijack()
}

func (rw *accessLogResponseWriter) Unwrap() http.ResponseWriter {
	return rw.w
}

func clientIPFromRequest(req *http.Request) string {
	if req == nil {
		return ""
	}
	remote := strings.TrimSpace(req.RemoteAddr)
	if host, _, err := net.SplitHostPort(remote); err == nil {
		return host
	}
	return remote
}

func httpProtocolForRequest(req *http.Request) string {
	if req != nil && req.TLS != nil {
		return "https"
	}
	return "http"
}

func httpOutcomeForStatus(status int) string {
	switch {
	case status >= 200 && status < 300:
		return "ok"
	case status >= 300 && status < 400:
		return "redirect"
	case status == http.StatusUnauthorized:
		return "unauthorized"
	case status == http.StatusForbidden:
		return "denied"
	case status == http.StatusTooManyRequests:
		return "blocked"
	case status >= 400 && status < 500:
		return "client_error"
	case status >= 500:
		return "error"
	default:
		return "ok"
	}
}

func recordHTTPAccess(req *http.Request, ruleID int, host string, status int, bytesOut int64, duration time.Duration, outcome, errMsg string) {
	if req == nil {
		return
	}
	if ruleID > 0 {
		observability.DefaultBusinessMetrics().ObserveHTTPEnd(ruleID, status, duration)
	}
	if outcome == "" {
		outcome = httpOutcomeForStatus(status)
	}
	path := ""
	if req.URL != nil {
		path = observability.RedactPath(req.URL.Path, req.URL.RawQuery)
	}
	var bytesIn int64
	if req.ContentLength > 0 {
		bytesIn = req.ContentLength
	}
	observability.RecordAccessLog(observability.AccessLogEntry{
		Timestamp:  time.Now().UTC(),
		Protocol:   httpProtocolForRequest(req),
		RuleID:     ruleID,
		ClientIP:   clientIPFromRequest(req),
		Method:     req.Method,
		Host:       host,
		Path:       path,
		Status:     status,
		Outcome:    outcome,
		DurationMs: duration.Milliseconds(),
		BytesIn:    bytesIn,
		BytesOut:   bytesOut,
		UserAgent:  req.UserAgent(),
		Error:      errMsg,
	})
}
