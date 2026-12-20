package http

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"strings"
	"sync"
)

const gzipMinBytes = 512

var gzipWriterPool = sync.Pool{
	New: func() any {
		w, _ := gzip.NewWriterLevel(io.Discard, gzip.BestSpeed)
		return w
	},
}

func withResponseCompression(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !shouldTryCompressRequest(r) {
			next.ServeHTTP(w, r)
			return
		}
		gw := &gzipResponseWriter{
			ResponseWriter: w,
			status:         http.StatusOK,
		}
		defer gw.finish()
		next.ServeHTTP(gw, r)
	})
}

func shouldTryCompressRequest(r *http.Request) bool {
	if r == nil || r.Method == http.MethodHead {
		return false
	}
	if r.Header.Get("Upgrade") != "" {
		return false
	}
	if !acceptsStaticGzip(r.Header.Values("Accept-Encoding")) {
		return false
	}
	path := r.URL.Path
	if strings.HasPrefix(path, "/assets/") ||
		strings.HasPrefix(path, "/agent-api/") ||
		strings.Contains(path, "/monitor-stream") ||
		strings.Contains(path, "/backup/export") ||
		strings.Contains(path, "/backups/export") ||
		strings.Contains(path, "/public/agent-assets/") {
		return false
	}
	return true
}

func isCompressibleContentType(contentType string) bool {
	mediaType, _, _ := strings.Cut(contentType, ";")
	mediaType = strings.ToLower(strings.TrimSpace(mediaType))
	switch mediaType {
	case "application/json",
		"application/javascript",
		"text/javascript",
		"text/html",
		"text/plain",
		"text/css",
		"image/svg+xml",
		"application/xml":
		return true
	default:
		return strings.HasSuffix(mediaType, "+json") || strings.HasSuffix(mediaType, "+xml")
	}
}

type gzipResponseWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
	decided     bool
	compress    bool
	buf         bytes.Buffer
	gz          *gzip.Writer
}

func (g *gzipResponseWriter) Unwrap() http.ResponseWriter {
	return g.ResponseWriter
}

func (g *gzipResponseWriter) WriteHeader(code int) {
	if g.wroteHeader {
		return
	}
	g.status = code
	g.wroteHeader = true
	if !g.canCompressStatusAndHeaders() {
		g.commit(false)
	}
}

func (g *gzipResponseWriter) canCompressStatusAndHeaders() bool {
	if g.status < 200 || g.status == http.StatusNoContent || g.status == http.StatusNotModified {
		return false
	}
	header := g.Header()
	if header.Get("Content-Encoding") != "" {
		return false
	}
	ct := header.Get("Content-Type")
	if ct != "" && !isCompressibleContentType(ct) {
		return false
	}
	return true
}

func (g *gzipResponseWriter) Write(p []byte) (int, error) {
	if !g.wroteHeader {
		g.wroteHeader = true
		if g.Header().Get("Content-Type") == "" && len(p) > 0 {
			g.Header().Set("Content-Type", http.DetectContentType(p))
		}
		if !g.canCompressStatusAndHeaders() {
			g.commit(false)
		}
	}
	if !g.decided {
		if g.buf.Len()+len(p) < gzipMinBytes {
			return g.buf.Write(p)
		}
		g.commit(g.canCompressStatusAndHeaders())
	}
	if g.compress {
		return g.gz.Write(p)
	}
	return g.ResponseWriter.Write(p)
}

func (g *gzipResponseWriter) Flush() {
	if !g.decided {
		// Streaming callers expect immediate delivery rather than buffering.
		g.commit(false)
	}
	if g.compress && g.gz != nil {
		_ = g.gz.Flush()
	}
	if flusher, ok := g.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (g *gzipResponseWriter) commit(enableGzip bool) {
	if g.decided {
		return
	}
	g.decided = true
	g.compress = enableGzip
	if enableGzip {
		header := g.Header()
		header.Del("Content-Length")
		header.Set("Content-Encoding", "gzip")
		addVaryAcceptEncoding(header)
		g.ResponseWriter.WriteHeader(g.status)
		gz := gzipWriterPool.Get().(*gzip.Writer)
		gz.Reset(g.ResponseWriter)
		g.gz = gz
		if g.buf.Len() > 0 {
			_, _ = g.gz.Write(g.buf.Bytes())
			g.buf.Reset()
		}
		return
	}
	g.ResponseWriter.WriteHeader(g.status)
	if g.buf.Len() > 0 {
		_, _ = g.ResponseWriter.Write(g.buf.Bytes())
		g.buf.Reset()
	}
}

func (g *gzipResponseWriter) finish() {
	if !g.wroteHeader && g.buf.Len() == 0 {
		return
	}
	if !g.decided {
		// Response ended smaller than gzipMinBytes: send raw without gzip overhead.
		g.commit(false)
		return
	}
	if g.compress && g.gz != nil {
		_ = g.gz.Close()
		g.gz.Reset(io.Discard)
		gzipWriterPool.Put(g.gz)
		g.gz = nil
	}
}

func addVaryAcceptEncoding(header http.Header) {
	for _, existing := range header.Values("Vary") {
		for _, token := range strings.Split(existing, ",") {
			if strings.EqualFold(strings.TrimSpace(token), "Accept-Encoding") {
				return
			}
		}
	}
	header.Add("Vary", "Accept-Encoding")
}
