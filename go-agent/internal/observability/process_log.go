package observability

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	DefaultProcessLogCapacity   = 2000
	DefaultProcessLogQueryLimit = 200
	MaxProcessLogQueryLimit     = 1000
	maxProcessLogMessageBytes   = 2048
)

type ProcessLogEntry struct {
	Timestamp time.Time `json:"timestamp"`
	Level     string    `json:"level"`
	Source    string    `json:"source,omitempty"`
	Message   string    `json:"message"`
}

type ProcessLogQuery struct {
	Level   string     `json:"level,omitempty"`
	Keyword string     `json:"q,omitempty"`
	Since   *time.Time `json:"since,omitempty"`
	Until   *time.Time `json:"until,omitempty"`
	Limit   int        `json:"limit,omitempty"`
}

type ProcessLogQueryResult struct {
	Entries   []ProcessLogEntry `json:"entries"`
	Total     int               `json:"total"`
	Truncated bool              `json:"truncated"`
}

type ProcessLogBuffer struct {
	mu    sync.Mutex
	ring  []ProcessLogEntry
	head  int
	count int
}

var (
	defaultProcessLogBuffer     = NewProcessLogBuffer(DefaultProcessLogCapacity)
	installProcessLogCaptureMu  sync.Mutex
	processLogCaptureInstalled  bool
)

func DefaultProcessLogBuffer() *ProcessLogBuffer {
	return defaultProcessLogBuffer
}

func NewProcessLogBuffer(capacity int) *ProcessLogBuffer {
	if capacity <= 0 {
		capacity = DefaultProcessLogCapacity
	}
	return &ProcessLogBuffer{
		ring: make([]ProcessLogEntry, capacity),
	}
}

func (b *ProcessLogBuffer) Record(level, source, message string) {
	b.RecordAt(time.Now().UTC(), level, source, message)
}

func (b *ProcessLogBuffer) RecordAt(ts time.Time, level, source, message string) {
	if b == nil {
		return
	}
	message = strings.TrimSpace(RedactText(message))
	if message == "" {
		return
	}
	if len(message) > maxProcessLogMessageBytes {
		message = message[:maxProcessLogMessageBytes]
	}
	if ts.IsZero() {
		ts = time.Now().UTC()
	} else {
		ts = ts.UTC()
	}
	entry := ProcessLogEntry{
		Timestamp: ts,
		Level:     normalizeProcessLogLevel(level, message),
		Source:    strings.TrimSpace(source),
		Message:   message,
	}
	b.mu.Lock()
	b.ring[b.head] = entry
	b.head = (b.head + 1) % len(b.ring)
	if b.count < len(b.ring) {
		b.count++
	}
	b.mu.Unlock()
}

func (b *ProcessLogBuffer) Query(q ProcessLogQuery) ProcessLogQueryResult {
	if b == nil {
		return ProcessLogQueryResult{Entries: []ProcessLogEntry{}}
	}
	limit := q.Limit
	if limit <= 0 {
		limit = DefaultProcessLogQueryLimit
	}
	if limit > MaxProcessLogQueryLimit {
		limit = MaxProcessLogQueryLimit
	}
	level := strings.ToLower(strings.TrimSpace(q.Level))
	keyword := strings.ToLower(strings.TrimSpace(q.Keyword))

	b.mu.Lock()
	snapshot := make([]ProcessLogEntry, 0, b.count)
	for i := 0; i < b.count; i++ {
		idx := (b.head - 1 - i + len(b.ring)) % len(b.ring)
		snapshot = append(snapshot, b.ring[idx])
	}
	b.mu.Unlock()

	entries := make([]ProcessLogEntry, 0, min(limit, len(snapshot)))
	total := 0
	for _, entry := range snapshot {
		if level != "" && entry.Level != level {
			continue
		}
		if q.Since != nil && entry.Timestamp.Before(*q.Since) {
			continue
		}
		if q.Until != nil && entry.Timestamp.After(*q.Until) {
			continue
		}
		if keyword != "" {
			if !strings.Contains(strings.ToLower(entry.Message), keyword) &&
				!strings.Contains(strings.ToLower(entry.Source), keyword) &&
				!strings.Contains(strings.ToLower(entry.Level), keyword) {
				continue
			}
		}
		total++
		if len(entries) < limit {
			entries = append(entries, entry)
		}
	}
	return ProcessLogQueryResult{
		Entries:   entries,
		Total:     total,
		Truncated: total > len(entries),
	}
}

// LineWriter returns an io.Writer that splits incoming bytes by newline and
// records each non-empty line into the ring buffer.
func (b *ProcessLogBuffer) LineWriter(source string) io.Writer {
	return &processLogLineWriter{buffer: b, source: source}
}

type processLogLineWriter struct {
	mu     sync.Mutex
	buffer *ProcessLogBuffer
	source string
	carry  bytes.Buffer
}

func (w *processLogLineWriter) Write(p []byte) (int, error) {
	if w == nil || w.buffer == nil {
		return len(p), nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	_, _ = w.carry.Write(p)
	for {
		data := w.carry.Bytes()
		idx := bytes.IndexByte(data, '\n')
		if idx < 0 {
			if w.carry.Len() > maxProcessLogMessageBytes {
				line := string(w.carry.Next(maxProcessLogMessageBytes))
				w.buffer.Record("", w.source, line)
			}
			break
		}
		line := string(w.carry.Next(idx + 1))
		w.buffer.Record("", w.source, line)
	}
	return len(p), nil
}

// WrapSlogHandler wraps an slog.Handler so every emitted record is also captured
// into the ProcessLogBuffer while preserving delivery to the wrapped handler.
func (b *ProcessLogBuffer) WrapSlogHandler(base slog.Handler) slog.Handler {
	if b == nil {
		return base
	}
	if base == nil {
		base = slog.NewTextHandler(os.Stderr, nil)
	}
	return &teeSlogHandler{base: base, buffer: b}
}

type teeSlogHandler struct {
	base   slog.Handler
	buffer *ProcessLogBuffer
	attrs  []slog.Attr
	groups []string
}

func (h *teeSlogHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.base.Enabled(ctx, level)
}

func (h *teeSlogHandler) Handle(ctx context.Context, rec slog.Record) error {
	var parts []string
	if msg := strings.TrimSpace(rec.Message); msg != "" {
		parts = append(parts, msg)
	}
	prefix := strings.Join(h.groups, ".")
	appendAttr := func(attr slog.Attr) {
		key := attr.Key
		if prefix != "" && key != "" {
			key = prefix + "." + key
		}
		if key == "" {
			return
		}
		val := attr.Value.Resolve().String()
		if IsSensitiveParam(key) {
			val = RedactedPlaceholder
		}
		parts = append(parts, fmt.Sprintf("%s=%s", key, val))
	}
	for _, attr := range h.attrs {
		appendAttr(attr)
	}
	rec.Attrs(func(attr slog.Attr) bool {
		appendAttr(attr)
		return true
	})
	h.buffer.RecordAt(rec.Time, slogLevelName(rec.Level), "slog", strings.Join(parts, " "))
	return h.base.Handle(ctx, rec)
}

func (h *teeSlogHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	nextAttrs := make([]slog.Attr, 0, len(h.attrs)+len(attrs))
	nextAttrs = append(nextAttrs, h.attrs...)
	nextAttrs = append(nextAttrs, attrs...)
	return &teeSlogHandler{
		base:   h.base.WithAttrs(attrs),
		buffer: h.buffer,
		attrs:  nextAttrs,
		groups: append([]string(nil), h.groups...),
	}
}

func (h *teeSlogHandler) WithGroup(name string) slog.Handler {
	nextGroups := append([]string(nil), h.groups...)
	if strings.TrimSpace(name) != "" {
		nextGroups = append(nextGroups, name)
	}
	return &teeSlogHandler{
		base:   h.base.WithGroup(name),
		buffer: h.buffer,
		attrs:  append([]slog.Attr(nil), h.attrs...),
		groups: nextGroups,
	}
}

// InstallProcessLogCapture hooks standard log and slog.Default() into the given
// ring buffer while still forwarding all output to stderr. Safe to call multiple times.
func InstallProcessLogCapture(buf *ProcessLogBuffer) {
	InstallProcessLogCaptureTo(buf, os.Stderr)
}

// InstallProcessLogCaptureTo hooks standard log and slog.Default() into the given
// ring buffer while forwarding output to sink (defaults to os.Stderr when nil).
// Safe to call multiple times.
func InstallProcessLogCaptureTo(buf *ProcessLogBuffer, sink io.Writer) {
	if buf == nil {
		buf = DefaultProcessLogBuffer()
	}
	if sink == nil {
		sink = os.Stderr
	}
	installProcessLogCaptureMu.Lock()
	defer installProcessLogCaptureMu.Unlock()
	if processLogCaptureInstalled {
		return
	}
	processLogCaptureInstalled = true
	log.SetOutput(io.MultiWriter(sink, buf.LineWriter("stderr")))
	// Wrap a fresh slog handler directly rather than slog.Default().Handler()
	// (whose defaultHandler delegates to log.Default()), avoiding double-capture and
	// ensuring every slog attribute passes through teeSlogHandler redaction once.
	wrapped := slog.New(buf.WrapSlogHandler(slog.NewTextHandler(sink, nil)))
	slog.SetDefault(wrapped)
	defaultRecorder.SetLogger(wrapped)
}

func slogLevelName(level slog.Level) string {
	switch {
	case level >= slog.LevelError:
		return "error"
	case level >= slog.LevelWarn:
		return "warn"
	case level >= slog.LevelInfo:
		return "info"
	default:
		return "debug"
	}
}

func normalizeProcessLogLevel(level, message string) string {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "debug":
		return "debug"
	case "info":
		return "info"
	case "warn", "warning":
		return "warn"
	case "error", "err", "fatal":
		return "error"
	}
	lower := strings.ToLower(message)
	switch {
	case strings.Contains(lower, "level=error") || strings.Contains(lower, "[error]") || strings.Contains(lower, " error:") || strings.Contains(lower, "failed"):
		return "error"
	case strings.Contains(lower, "level=warn") || strings.Contains(lower, "[warn]") || strings.Contains(lower, "warn:"):
		return "warn"
	case strings.Contains(lower, "level=debug") || strings.Contains(lower, "[debug]"):
		return "debug"
	default:
		return "info"
	}
}
