package http

import (
	"bufio"
	"errors"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/observability"
)

type accessLogResponseWriter struct {
	w         http.ResponseWriter
	status    int
	bytesOut  int64
	wroteHead bool
	mu        sync.Mutex
	upstream  string
}

func newAccessLogResponseWriter(w http.ResponseWriter) *accessLogResponseWriter {
	return &accessLogResponseWriter{w: w, status: http.StatusOK}
}

func (rw *accessLogResponseWriter) SetUpstream(upstream string) {
	if rw == nil {
		return
	}
	rw.mu.Lock()
	rw.upstream = strings.TrimSpace(upstream)
	rw.mu.Unlock()
}

func (rw *accessLogResponseWriter) Upstream() string {
	if rw == nil {
		return ""
	}
	rw.mu.Lock()
	defer rw.mu.Unlock()
	return rw.upstream
}

func setResponseUpstream(w http.ResponseWriter, upstream string) {
	upstream = strings.TrimSpace(upstream)
	if w == nil || upstream == "" {
		return
	}
	for current := w; current != nil; {
		if setter, ok := current.(interface{ SetUpstream(string) }); ok {
			setter.SetUpstream(upstream)
			return
		}
		unwrapper, ok := current.(interface{ Unwrap() http.ResponseWriter })
		if !ok {
			return
		}
		current = unwrapper.Unwrap()
	}
}

func formatCandidateUpstream(candidate httpCandidate, rule model.HTTPRule) string {
	base := ""
	if candidate.provider != nil {
		if key := strings.TrimSpace(candidate.providerKey); key != "" {
			base = "plugin:" + key
		} else {
			base = "plugin:" + candidate.provider.InstanceID() + "/" + candidate.provider.ProviderID()
		}
	} else if candidate.target != nil {
		u := *candidate.target
		u.User = nil
		u.RawQuery = ""
		u.Fragment = ""
		if u.Scheme != "" && u.Host != "" {
			base = u.Scheme + "://" + u.Host
		} else {
			base = u.String()
		}
	}
	if base == "" {
		return ""
	}
	if ruleUsesRelay(rule) {
		return "relay->" + base
	}
	return base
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

func recordHTTPAccess(req *http.Request, rule model.HTTPRule, host string, status int, bytesOut int64, duration time.Duration, upstream, outcome, errMsg string) {
	if req == nil {
		return
	}
	if rule.ID > 0 {
		observability.DefaultBusinessMetrics().ObserveHTTPEnd(rule.ID, status, duration)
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
	observability.RecordAccessLogForRule(rule.AccessLogEnabled, observability.AccessLogEntry{
		Timestamp:  time.Now().UTC(),
		Protocol:   httpProtocolForRequest(req),
		ServiceID:  rule.ID,
		ClientIP:   clientIPFromRequest(req),
		Method:     req.Method,
		Host:       host,
		Path:       path,
		Status:     status,
		Outcome:    outcome,
		DurationMs: duration.Milliseconds(),
		BytesIn:    bytesIn,
		BytesOut:   bytesOut,
		Upstream:   upstream,
		UserAgent:  req.UserAgent(),
		Error:      errMsg,
	})
}
