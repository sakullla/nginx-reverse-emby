package observability

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	DefaultAccessLogRingCapacity    = 2000
	DefaultAccessLogMaxFileBytes    = 4 << 20  // 4 MiB per active file
	DefaultAccessLogMaxTotalBytes   = 16 << 20 // 16 MiB total across active + archives
	DefaultAccessLogMaxArchives     = 3
	DefaultAccessLogRetentionDays   = 3
	DefaultAccessLogRetention       = DefaultAccessLogRetentionDays * 24 * time.Hour
	DefaultAccessLogMinFreeBytes    = 64 << 20 // 64 MiB free disk guard
	DefaultAccessLogQueryLimit      = 200
	MaxAccessLogQueryLimit          = 1000
	maxAccessLogEncodedRecordBytes  = 8 << 10
	minAccessLogFileBytes           = 256 << 10
)

type AccessLogConfig struct {
	Enabled       bool
	Path          string
	RingCapacity  int
	MaxFileBytes  int64
	MaxTotalBytes int64
	MaxArchives   int
	Retention     time.Duration
	MinFreeBytes  uint64
}

func DefaultAccessLogConfig(path string) AccessLogConfig {
	enabled := true
	if raw := strings.TrimSpace(os.Getenv("NRE_ACCESS_LOG_ENABLED")); raw != "" {
		if parsed, err := strconv.ParseBool(raw); err == nil {
			enabled = parsed
		}
	}
	retention := DefaultAccessLogRetention
	if raw := firstNonEmptyEnv("NRE_ACCESS_LOG_RETENTION_DAYS", "NRE_LOG_RETENTION_DAYS"); raw != "" {
		if days, err := strconv.Atoi(raw); err == nil && days > 0 {
			retention = time.Duration(days) * 24 * time.Hour
		}
	}
	maxTotalBytes := int64(DefaultAccessLogMaxTotalBytes)
	if raw := firstNonEmptyEnv("NRE_ACCESS_LOG_MAX_SIZE", "NRE_ACCESS_LOG_MAX_SIZE_MB", "NRE_LOG_MAX_SIZE", "NRE_LOG_MAX_SIZE_MB"); raw != "" {
		if parsed, ok := parseLogSizeBytes(raw); ok && parsed > 0 {
			maxTotalBytes = parsed
		}
	}
	maxFileBytes := int64(DefaultAccessLogMaxFileBytes)
	if quarter := maxTotalBytes / 4; quarter < maxFileBytes {
		maxFileBytes = quarter
	}
	if maxFileBytes < minAccessLogFileBytes {
		maxFileBytes = min(maxTotalBytes, minAccessLogFileBytes)
	}
	minFreeBytes := uint64(DefaultAccessLogMinFreeBytes)
	if raw := firstNonEmptyEnv("NRE_ACCESS_LOG_MIN_FREE_MB", "NRE_LOG_MIN_FREE_MB"); raw != "" {
		if mb, err := strconv.ParseUint(raw, 10, 64); err == nil {
			minFreeBytes = mb << 20
		}
	}
	return AccessLogConfig{
		Enabled:       enabled,
		Path:          path,
		RingCapacity:  DefaultAccessLogRingCapacity,
		MaxFileBytes:  maxFileBytes,
		MaxTotalBytes: maxTotalBytes,
		MaxArchives:   DefaultAccessLogMaxArchives,
		Retention:     retention,
		MinFreeBytes:  minFreeBytes,
	}
}

func firstNonEmptyEnv(keys ...string) string {
	for _, key := range keys {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			return v
		}
	}
	return ""
}

// parseLogSizeBytes accepts either a bare integer (interpreted as MiB) or a
// human-readable byte size with suffix k/kb/kib/m/mb/mib/g/gb/gib/b.
func parseLogSizeBytes(raw string) (int64, bool) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return 0, false
	}
	multiplier := int64(1 << 20) // bare integer = MiB
	switch {
	case strings.HasSuffix(s, "gib"):
		multiplier = 1 << 30
		s = strings.TrimSuffix(s, "gib")
	case strings.HasSuffix(s, "gb"):
		multiplier = 1 << 30
		s = strings.TrimSuffix(s, "gb")
	case strings.HasSuffix(s, "g"):
		multiplier = 1 << 30
		s = strings.TrimSuffix(s, "g")
	case strings.HasSuffix(s, "mib"):
		multiplier = 1 << 20
		s = strings.TrimSuffix(s, "mib")
	case strings.HasSuffix(s, "mb"):
		multiplier = 1 << 20
		s = strings.TrimSuffix(s, "mb")
	case strings.HasSuffix(s, "m"):
		multiplier = 1 << 20
		s = strings.TrimSuffix(s, "m")
	case strings.HasSuffix(s, "kib"):
		multiplier = 1 << 10
		s = strings.TrimSuffix(s, "kib")
	case strings.HasSuffix(s, "kb"):
		multiplier = 1 << 10
		s = strings.TrimSuffix(s, "kb")
	case strings.HasSuffix(s, "k"):
		multiplier = 1 << 10
		s = strings.TrimSuffix(s, "k")
	case strings.HasSuffix(s, "b"):
		multiplier = 1
		s = strings.TrimSuffix(s, "b")
	}
	value, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil || value <= 0 {
		return 0, false
	}
	if value > (1<<62)/multiplier {
		return 0, false
	}
	return value * multiplier, true
}

type AccessLogEntry struct {
	Timestamp  time.Time         `json:"timestamp"`
	Protocol   string            `json:"protocol"`
	ServiceID  int               `json:"service_id,omitempty"`
	AgentID    string            `json:"agent_id,omitempty"`
	ClientIP   string            `json:"client_ip,omitempty"`
	Method     string            `json:"method,omitempty"`
	Host       string            `json:"host,omitempty"`
	Path       string            `json:"path,omitempty"`
	Status     int               `json:"status,omitempty"`
	Outcome    string            `json:"outcome,omitempty"`
	DurationMs int64             `json:"duration_ms"`
	BytesIn    int64             `json:"bytes_in,omitempty"`
	BytesOut   int64             `json:"bytes_out,omitempty"`
	Upstream   string            `json:"upstream,omitempty"`
	UserAgent  string            `json:"user_agent,omitempty"`
	Headers    map[string]string `json:"headers,omitempty"`
	Error      string            `json:"error,omitempty"`
}

// UnmarshalJSON accepts entries written before the service center, whose
// service identifier was named rule_id (the numeric value is unchanged).
func (e *AccessLogEntry) UnmarshalJSON(data []byte) error {
	type wire AccessLogEntry
	var decoded struct {
		wire
		LegacyRuleID int `json:"rule_id,omitempty"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	*e = AccessLogEntry(decoded.wire)
	if e.ServiceID == 0 {
		e.ServiceID = decoded.LegacyRuleID
	}
	return nil
}

type AccessLogQuery struct {
	Protocol    string     `json:"protocol,omitempty"`
	ServiceID   int        `json:"service_id,omitempty"`
	Status      int        `json:"status,omitempty"`
	StatusClass string     `json:"status_class,omitempty"`
	Keyword     string     `json:"q,omitempty"`
	Since       *time.Time `json:"since,omitempty"`
	Until       *time.Time `json:"until,omitempty"`
	Limit       int        `json:"limit,omitempty"`
}

type AccessLogQueryResult struct {
	Entries   []AccessLogEntry `json:"entries"`
	Total     int              `json:"total"`
	Truncated bool             `json:"truncated"`
	Enabled   bool             `json:"enabled"`
}

type AccessLogStore struct {
	mu      sync.Mutex
	cfg     AccessLogConfig
	ring    []AccessLogEntry
	head    int
	count   int
	file    *os.File
	size    int64
	closed  bool
	dropped uint64
}

var defaultAccessLogStore atomic.Pointer[AccessLogStore]

func init() {
	store, _ := NewAccessLogStore(AccessLogConfig{
		Enabled:      DefaultAccessLogConfig("").Enabled,
		RingCapacity: DefaultAccessLogRingCapacity,
	})
	defaultAccessLogStore.Store(store)
}

func DefaultAccessLogStore() *AccessLogStore {
	return defaultAccessLogStore.Load()
}

func SetDefaultAccessLogStore(store *AccessLogStore) *AccessLogStore {
	if store == nil {
		store, _ = NewAccessLogStore(AccessLogConfig{
			Enabled:      DefaultAccessLogConfig("").Enabled,
			RingCapacity: DefaultAccessLogRingCapacity,
		})
	}
	return defaultAccessLogStore.Swap(store)
}

func RecordAccessLog(entry AccessLogEntry) {
	if store := DefaultAccessLogStore(); store != nil {
		store.Record(entry)
	}
}

func RecordAccessLogForRule(ruleOverride *bool, entry AccessLogEntry) {
	if store := DefaultAccessLogStore(); store != nil {
		store.RecordWithOverride(ruleOverride, entry)
	}
}

func NewAccessLogStore(cfg AccessLogConfig) (*AccessLogStore, error) {
	if cfg.RingCapacity <= 0 {
		cfg.RingCapacity = DefaultAccessLogRingCapacity
	}
	if cfg.MaxFileBytes <= 0 {
		cfg.MaxFileBytes = DefaultAccessLogMaxFileBytes
	}
	if cfg.MaxTotalBytes < cfg.MaxFileBytes {
		cfg.MaxTotalBytes = DefaultAccessLogMaxTotalBytes
		if cfg.MaxTotalBytes < cfg.MaxFileBytes {
			cfg.MaxTotalBytes = cfg.MaxFileBytes * 2
		}
	}
	if cfg.MaxArchives <= 0 {
		cfg.MaxArchives = DefaultAccessLogMaxArchives
	}
	if cfg.Retention <= 0 {
		cfg.Retention = DefaultAccessLogRetention
	}
	store := &AccessLogStore{
		cfg:  cfg,
		ring: make([]AccessLogEntry, cfg.RingCapacity),
	}
	if cfg.Enabled && strings.TrimSpace(cfg.Path) != "" {
		absPath, err := filepath.Abs(filepath.Clean(cfg.Path))
		if err != nil {
			return nil, fmt.Errorf("resolve access log path: %w", err)
		}
		store.cfg.Path = absPath
		if err := os.MkdirAll(filepath.Dir(absPath), 0o700); err != nil {
			return nil, fmt.Errorf("create access log directory: %w", err)
		}
		store.cleanupFilesLocked(time.Now().UTC())
		file, size, err := openAccessLogFile(absPath)
		if err != nil {
			return nil, fmt.Errorf("open access log file: %w", err)
		}
		store.file = file
		store.size = size
	}
	return store, nil
}

func openAccessLogFile(path string) (*os.File, int64, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, 0, err
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, 0, err
	}
	return file, info.Size(), nil
}

func (s *AccessLogStore) Enabled() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cfg.Enabled && !s.closed
}

func (s *AccessLogStore) Record(entry AccessLogEntry) {
	s.RecordWithOverride(nil, entry)
}

func (s *AccessLogStore) RecordWithOverride(ruleOverride *bool, entry AccessLogEntry) {
	if s == nil {
		return
	}
	if ruleOverride != nil && !*ruleOverride {
		return
	}
	sanitized := sanitizeAccessLogEntry(entry)

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	effectiveEnabled := s.cfg.Enabled
	if ruleOverride != nil {
		effectiveEnabled = *ruleOverride
	}
	if !effectiveEnabled {
		return
	}

	s.ring[s.head] = sanitized
	s.head = (s.head + 1) % len(s.ring)
	if s.count < len(s.ring) {
		s.count++
	}

	if s.file == nil {
		return
	}
	encoded, err := json.Marshal(sanitized)
	if err != nil {
		s.dropped++
		return
	}
	if len(encoded) > maxAccessLogEncodedRecordBytes {
		sanitized.Error = ""
		sanitized.Headers = nil
		sanitized.UserAgent = ""
		encoded, err = json.Marshal(sanitized)
		if err != nil || len(encoded) > maxAccessLogEncodedRecordBytes {
			s.dropped++
			return
		}
	}
	encoded = append(encoded, '\n')
	if err := s.writeEncodedLocked(encoded, sanitized.Timestamp); err != nil {
		s.dropped++
	}
}

func (s *AccessLogStore) writeEncodedLocked(encoded []byte, now time.Time) error {
	if s.cfg.MinFreeBytes > 0 {
		if free, err := capabilityAuditFreeSpace(filepath.Dir(s.cfg.Path)); err == nil && free < s.cfg.MinFreeBytes {
			return errors.New("insufficient disk space for access log")
		}
	}
	if s.size+int64(len(encoded)) > s.cfg.MaxFileBytes {
		if err := s.rotateLocked(now); err != nil {
			return err
		}
	}
	written, err := s.file.Write(encoded)
	if err != nil {
		return err
	}
	s.size += int64(written)
	return nil
}

func (s *AccessLogStore) rotateLocked(now time.Time) error {
	if s.file != nil {
		_ = s.file.Close()
		s.file = nil
		s.size = 0
	}
	for i := s.cfg.MaxArchives; i >= 1; i-- {
		target := fmt.Sprintf("%s.%d", s.cfg.Path, i)
		if i == s.cfg.MaxArchives {
			_ = os.Remove(target)
		}
		var source string
		if i == 1 {
			source = s.cfg.Path
		} else {
			source = fmt.Sprintf("%s.%d", s.cfg.Path, i-1)
		}
		if _, err := os.Stat(source); err == nil {
			_ = os.Rename(source, target)
		}
	}
	s.cleanupFilesLocked(now)
	file, size, err := openAccessLogFile(s.cfg.Path)
	if err != nil {
		return err
	}
	s.file = file
	s.size = size
	return nil
}

func (s *AccessLogStore) cleanupFilesLocked(now time.Time) {
	if s.cfg.Path == "" {
		return
	}
	type archiveFile struct {
		path    string
		size    int64
		modTime time.Time
		index   int
	}
	var archives []archiveFile
	var totalBytes int64
	if info, err := os.Stat(s.cfg.Path); err == nil {
		totalBytes += info.Size()
	}
	cutoff := now.Add(-s.cfg.Retention)
	for i := 1; i <= s.cfg.MaxArchives+2; i++ {
		p := fmt.Sprintf("%s.%d", s.cfg.Path, i)
		info, err := os.Stat(p)
		if err != nil {
			continue
		}
		if i > s.cfg.MaxArchives || info.ModTime().Before(cutoff) {
			_ = os.Remove(p)
			continue
		}
		totalBytes += info.Size()
		archives = append(archives, archiveFile{path: p, size: info.Size(), modTime: info.ModTime(), index: i})
	}
	sort.Slice(archives, func(i, j int) bool {
		return archives[i].index > archives[j].index
	})
	for _, arc := range archives {
		if totalBytes <= s.cfg.MaxTotalBytes {
			break
		}
		if err := os.Remove(arc.path); err == nil {
			totalBytes -= arc.size
		}
	}
}

func (s *AccessLogStore) Query(q AccessLogQuery) AccessLogQueryResult {
	if s == nil {
		return AccessLogQueryResult{Entries: []AccessLogEntry{}}
	}
	limit := q.Limit
	if limit <= 0 {
		limit = DefaultAccessLogQueryLimit
	}
	if limit > MaxAccessLogQueryLimit {
		limit = MaxAccessLogQueryLimit
	}
	protocol := strings.ToLower(strings.TrimSpace(q.Protocol))
	statusClass := strings.ToLower(strings.TrimSpace(q.StatusClass))
	keyword := strings.ToLower(strings.TrimSpace(q.Keyword))

	s.mu.Lock()
	enabled := s.cfg.Enabled && !s.closed
	snapshot := make([]AccessLogEntry, 0, s.count)
	for i := 0; i < s.count; i++ {
		idx := (s.head - 1 - i + len(s.ring)) % len(s.ring)
		snapshot = append(snapshot, s.ring[idx])
	}
	s.mu.Unlock()

	entries := make([]AccessLogEntry, 0, min(limit, len(snapshot)))
	total := 0
	for _, entry := range snapshot {
		if !matchAccessLogEntry(entry, protocol, q.ServiceID, q.Status, statusClass, keyword, q.Since, q.Until) {
			continue
		}
		total++
		if len(entries) < limit {
			entries = append(entries, entry)
		}
	}
	return AccessLogQueryResult{
		Entries:   entries,
		Total:     total,
		Truncated: total > len(entries),
		Enabled:   enabled,
	}
}

func (s *AccessLogStore) DroppedCount() uint64 {
	if s == nil {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.dropped
}

func (s *AccessLogStore) Close() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	if s.file != nil {
		err := s.file.Close()
		s.file = nil
		return err
	}
	return nil
}

func sanitizeAccessLogEntry(entry AccessLogEntry) AccessLogEntry {
	if entry.Timestamp.IsZero() {
		entry.Timestamp = time.Now().UTC()
	} else {
		entry.Timestamp = entry.Timestamp.UTC()
	}
	entry.Protocol = strings.ToLower(strings.TrimSpace(entry.Protocol))
	if entry.Protocol == "" {
		entry.Protocol = "http"
	}
	entry.Method = strings.ToUpper(strings.TrimSpace(entry.Method))
	entry.Host = clean(RedactText(entry.Host))
	if entry.Path != "" {
		entry.Path = RedactPath(entry.Path, "")
	}
	entry.ClientIP = clean(entry.ClientIP)
	entry.Upstream = clean(RedactText(entry.Upstream))
	entry.UserAgent = clean(RedactText(entry.UserAgent))
	entry.Outcome = strings.ToLower(strings.TrimSpace(entry.Outcome))
	entry.Error = RedactText(strings.TrimSpace(entry.Error))
	if len(entry.Headers) > 0 {
		redacted := make(map[string]string, len(entry.Headers))
		for k, v := range entry.Headers {
			if IsSensitiveHeader(k) {
				redacted[k] = RedactedPlaceholder
			} else {
				redacted[k] = RedactText(v)
			}
		}
		entry.Headers = redacted
	}
	return entry
}

func matchAccessLogEntry(entry AccessLogEntry, protocol string, serviceID, status int, statusClass, keyword string, since, until *time.Time) bool {
	if protocol != "" {
		switch protocol {
		case "http":
			if entry.Protocol != "http" && entry.Protocol != "https" {
				return false
			}
		case "l4":
			if entry.Protocol != "tcp" && entry.Protocol != "udp" && entry.Protocol != "tls_sni" && entry.Protocol != "proxy" {
				return false
			}
		default:
			if entry.Protocol != protocol {
				return false
			}
		}
	}
	if serviceID > 0 && entry.ServiceID != serviceID {
		return false
	}
	if status > 0 && entry.Status != status {
		return false
	}
	if statusClass != "" {
		if HTTPStatusClass(entry.Status) != statusClass {
			return false
		}
	}
	if since != nil && entry.Timestamp.Before(*since) {
		return false
	}
	if until != nil && entry.Timestamp.After(*until) {
		return false
	}
	if keyword != "" {
		matched := strings.Contains(strings.ToLower(entry.Host), keyword) ||
			strings.Contains(strings.ToLower(entry.Path), keyword) ||
			strings.Contains(strings.ToLower(entry.ClientIP), keyword) ||
			strings.Contains(strings.ToLower(entry.Method), keyword) ||
			strings.Contains(strings.ToLower(entry.Upstream), keyword) ||
			strings.Contains(strings.ToLower(entry.Outcome), keyword) ||
			strings.Contains(strings.ToLower(entry.Error), keyword) ||
			strings.Contains(strings.ToLower(entry.UserAgent), keyword) ||
			strings.Contains(strconv.Itoa(entry.ServiceID), keyword) ||
			strings.Contains(strconv.Itoa(entry.Status), keyword)
		if !matched {
			return false
		}
	}
	return true
}
