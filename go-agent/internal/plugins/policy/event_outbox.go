package policy

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
)

const (
	maxPolicyEventMethodBytes        = 16
	maxPolicyEventTargetBytes        = 32
	maxPolicyEventCategoryBytes      = 32
	maxPolicyEventMatchedSampleBytes = 160
	maxPolicyEventRequestIDBytes     = 64
	maxPolicyEventRuleIDsBytes       = 256
	maxPolicyEventBlockMessageBytes  = 256
)

const policySecretKeyPattern = `(?:[a-z0-9_.-]*(?:password|passwd|passphrase|secret|token|api[_-]?key|private[_-]?key|session[_-]?id|sessid|authorization|cookie|credential)[a-z0-9_.-]*|(?:[a-z0-9_.-]*[_-])?(?:pwd|sid)(?:[_-][a-z0-9_.-]*)?)`

var (
	policyJSONSecretPattern             = regexp.MustCompile(`(?i)("(?:` + policySecretKeyPattern + `)"\s*:\s*)"(?:\\.|[^"\\\r\n])*\\?"?`)
	policyJSONSingleQuotedSecretPattern = regexp.MustCompile(`(?i)("(?:` + policySecretKeyPattern + `)"\s*:\s*)'(?:\\.|[^'\\\r\n])*\\?'?`)
	policySensitiveHeaderPattern        = regexp.MustCompile(`(?i)((?:^|[\r\n\s;])(?:authorization|proxy[_-]authorization|cookie|set[_-]cookie|(?:x[_-])?[a-z0-9_-]*(?:api[_-]?key|auth[_-]?token|access[_-]?token|secret[_-]?key|secret|token|password))[ \t]*:[ \t]*)[^\r\n]+`)
	policyAuthSchemePattern             = regexp.MustCompile(`(?i)\b(bearer|basic)(?:\s+|%20)[A-Za-z0-9._~+/=-]{3,}`)
	policyKVDoubleQuotedSecretPattern   = regexp.MustCompile(`(?i)((?:^|[^a-z0-9_.-])` + policySecretKeyPattern + `\s*=\s*)"(?:\\.|[^"\\\r\n])*\\?"?`)
	policyKVSingleQuotedSecretPattern   = regexp.MustCompile(`(?i)((?:^|[^a-z0-9_.-])` + policySecretKeyPattern + `\s*=\s*)'(?:\\.|[^'\\\r\n])*\\?'?`)
	policyKVSecretPattern               = regexp.MustCompile(`(?i)((?:^|[^a-z0-9_.-])` + policySecretKeyPattern + `\s*=\s*)[^&\s;"',}\]]+`)
	policyJWTPattern                    = regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\b`)
)

type policyEventPayloadDetail struct {
	Site          string `json:"site"`
	RuleID        string `json:"rule_id"`
	RuleIDs       string `json:"rule_ids"`
	Digest        string `json:"digest"`
	Disposition   string `json:"disposition"`
	Reason        string `json:"reason"`
	Method        string `json:"method"`
	Target        string `json:"target"`
	Category      string `json:"category"`
	Score         uint32 `json:"score"`
	MatchedSample string `json:"matched_sample"`
	RequestID     string `json:"request_id"`
	StatusCode    int    `json:"status_code"`
	RetryAfter    int    `json:"retry_after"`
	BlockMessage  string `json:"block_message"`
}

func (d policyEventPayloadDetail) hasAnyField() bool {
	return d.Site != "" ||
		d.RuleID != "" ||
		d.RuleIDs != "" ||
		d.Digest != "" ||
		d.Disposition != "" ||
		d.Reason != "" ||
		d.Method != "" ||
		d.Target != "" ||
		d.Category != "" ||
		d.Score > 0 ||
		d.MatchedSample != "" ||
		d.RequestID != "" ||
		d.StatusCode > 0 ||
		d.RetryAfter > 0 ||
		d.BlockMessage != ""
}

type PolicyEventOutbox struct {
	mu       sync.Mutex
	capacity int
	seq      uint64
	events   []model.PluginPolicyEventReport
}

var (
	defaultPolicyEventOutbox = NewPolicyEventOutbox(model.MaxPendingPolicyEvents)
	policyEventIDCounter     atomic.Uint64
)

func NewPolicyEventOutbox(capacity int) *PolicyEventOutbox {
	if capacity <= 0 {
		capacity = model.MaxPendingPolicyEvents
	}
	return &PolicyEventOutbox{
		capacity: capacity,
		events:   make([]model.PluginPolicyEventReport, 0, min(capacity, 64)),
	}
}

func sanitizePolicyEventReport(event model.PluginPolicyEventReport) model.PluginPolicyEventReport {
	event.Path = sanitizePolicyEventPath(event.Path)
	event.Site = sanitizePolicyEventField(event.Site, model.MaxPolicyEventSiteBytes)
	event.Method = sanitizePolicyEventField(strings.ToUpper(strings.TrimSpace(event.Method)), maxPolicyEventMethodBytes)
	event.SourceAddress = sanitizePolicyEventField(event.SourceAddress, 64)
	event.RuleID = sanitizePolicyEventField(event.RuleID, 128)
	event.RuleIDs = sanitizePolicyEventField(event.RuleIDs, maxPolicyEventRuleIDsBytes)
	event.Reason = sanitizePolicyEventField(event.Reason, 128)
	event.Digest = sanitizePolicyEventField(event.Digest, 128)
	event.Disposition = sanitizePolicyEventField(strings.ToLower(strings.TrimSpace(event.Disposition)), 32)
	event.Target = sanitizePolicyEventField(event.Target, maxPolicyEventTargetBytes)
	event.Category = sanitizePolicyEventField(event.Category, maxPolicyEventCategoryBytes)
	event.MatchedSample = sanitizePolicyEventMatchedSample(event.MatchedSample, maxPolicyEventMatchedSampleBytes)
	event.RequestID = sanitizePolicyEventField(event.RequestID, maxPolicyEventRequestIDBytes)
	if event.CreatedAt.IsZero() {
		event.CreatedAt = time.Now().UTC()
	} else {
		event.CreatedAt = event.CreatedAt.UTC()
	}
	if strings.TrimSpace(event.EventID) == "" {
		event.EventID = nextPolicyEventID()
	}
	return event
}

func (o *PolicyEventOutbox) Enqueue(event model.PluginPolicyEventReport) string {
	if o == nil {
		return ""
	}
	event = sanitizePolicyEventReport(event)

	o.mu.Lock()
	defer o.mu.Unlock()
	o.seq++
	event.Sequence = o.seq
	if len(o.events) >= o.capacity {
		drop := len(o.events) - o.capacity + 1
		keep := len(o.events) - drop
		copy(o.events, o.events[drop:])
		clear(o.events[keep:])
		o.events = o.events[:keep]
	}
	o.events = append(o.events, event)
	return event.EventID
}

func applyPolicyEventDetail(event *model.PluginPolicyEventReport, detail policyEventPayloadDetail) {
	if event == nil {
		return
	}
	site := sanitizePolicyEventField(detail.Site, model.MaxPolicyEventSiteBytes)
	ruleID := sanitizePolicyEventField(detail.RuleID, 128)
	ruleIDs := sanitizePolicyEventField(detail.RuleIDs, maxPolicyEventRuleIDsBytes)
	digest := sanitizePolicyEventField(detail.Digest, 128)
	disposition := sanitizePolicyEventField(strings.ToLower(strings.TrimSpace(detail.Disposition)), 32)
	reason := sanitizePolicyEventField(detail.Reason, 128)
	method := sanitizePolicyEventField(strings.ToUpper(strings.TrimSpace(detail.Method)), maxPolicyEventMethodBytes)
	target := sanitizePolicyEventField(detail.Target, maxPolicyEventTargetBytes)
	category := sanitizePolicyEventField(detail.Category, maxPolicyEventCategoryBytes)
	matchedSample := sanitizePolicyEventMatchedSample(detail.MatchedSample, maxPolicyEventMatchedSampleBytes)
	requestID := sanitizePolicyEventField(detail.RequestID, maxPolicyEventRequestIDBytes)

	if event.Site == "" && site != "" {
		event.Site = site
	}
	if ruleID != "" && (event.RuleID == "" || (event.RuleIndex > 0 && event.RuleID == strconv.FormatUint(uint64(event.RuleIndex), 10))) {
		event.RuleID = ruleID
	}
	if event.RuleIDs == "" && ruleIDs != "" {
		event.RuleIDs = ruleIDs
	}
	if event.Digest == "" && digest != "" {
		event.Digest = digest
	}
	if event.Disposition == "" && disposition != "" {
		event.Disposition = disposition
	}
	if event.Reason == "" && reason != "" {
		event.Reason = reason
	}
	if event.Method == "" && method != "" {
		event.Method = method
	}
	if event.Target == "" && target != "" {
		event.Target = target
	}
	if event.Category == "" && category != "" {
		event.Category = category
	}
	if event.Score == 0 && detail.Score > 0 {
		event.Score = detail.Score
	}
	if event.MatchedSample == "" && matchedSample != "" {
		event.MatchedSample = matchedSample
	}
	if event.RequestID == "" && requestID != "" {
		event.RequestID = requestID
	}
}

func (o *PolicyEventOutbox) Enrich(eventIDs []string, detail policyEventPayloadDetail) {
	if o == nil || len(eventIDs) == 0 || !detail.hasAnyField() {
		return
	}
	targets := make(map[string]struct{}, len(eventIDs))
	for _, id := range eventIDs {
		if id != "" {
			targets[id] = struct{}{}
		}
	}
	if len(targets) == 0 {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	for index := range o.events {
		if _, match := targets[o.events[index].EventID]; !match {
			continue
		}
		applyPolicyEventDetail(&o.events[index], detail)
	}
}

func parsePolicyEventPayload(payload []byte) (policyEventPayloadDetail, bool) {
	trimmed := bytes.TrimSpace(payload)
	if len(trimmed) == 0 || len(trimmed) > 4096 {
		return policyEventPayloadDetail{}, false
	}
	if trimmed[0] == '{' {
		var detail policyEventPayloadDetail
		if err := json.Unmarshal(trimmed, &detail); err != nil {
			return policyEventPayloadDetail{}, false
		}
		if !detail.hasAnyField() {
			return policyEventPayloadDetail{}, false
		}
		return detail, true
	}
	parts := strings.Split(string(trimmed), "|")
	if len(parts) != 5 {
		return policyEventPayloadDetail{}, false
	}
	detail := policyEventPayloadDetail{
		Site:        parts[0],
		RuleID:      parts[1],
		Digest:      parts[2],
		Disposition: parts[3],
		Reason:      parts[4],
	}
	if !detail.hasAnyField() {
		return policyEventPayloadDetail{}, false
	}
	return detail, true
}

func (o *PolicyEventOutbox) Snapshot(limit int) []model.PluginPolicyEventReport {
	if o == nil {
		return nil
	}
	if limit <= 0 || limit > model.MaxPolicyEventsPerHeartbeat {
		limit = model.MaxPolicyEventsPerHeartbeat
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if len(o.events) == 0 {
		return nil
	}
	count := min(limit, len(o.events))
	return model.ClonePluginPolicyEventReports(o.events[:count])
}

func (o *PolicyEventOutbox) Acknowledge(events []model.PluginPolicyEventReport) {
	if o == nil || len(events) == 0 {
		return
	}
	acked := make(map[string]struct{}, len(events))
	for _, event := range events {
		if id := strings.TrimSpace(event.EventID); id != "" {
			acked[id] = struct{}{}
		}
	}
	if len(acked) == 0 {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if len(o.events) == 0 {
		return
	}
	remaining := o.events[:0]
	for _, event := range o.events {
		if _, remove := acked[event.EventID]; remove {
			continue
		}
		remaining = append(remaining, event)
	}
	clear(o.events[len(remaining):])
	o.events = remaining
}

func (o *PolicyEventOutbox) Len() int {
	if o == nil {
		return 0
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	return len(o.events)
}

func (o *PolicyEventOutbox) Reset() {
	if o == nil {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	o.events = o.events[:0]
	o.seq = 0
}

func SnapshotPolicyEvents(limit int) []model.PluginPolicyEventReport {
	return defaultPolicyEventOutbox.Snapshot(limit)
}

func AcknowledgePolicyEvents(events []model.PluginPolicyEventReport) {
	defaultPolicyEventOutbox.Acknowledge(events)
}

func EnqueuePolicyEvent(event model.PluginPolicyEventReport) {
	defaultPolicyEventOutbox.Enqueue(event)
}

func ResetDefaultPolicyEventOutbox() {
	defaultPolicyEventOutbox.Reset()
}

func nextPolicyEventID() string {
	var raw [16]byte
	if _, err := io.ReadFull(rand.Reader, raw[:]); err == nil {
		return hex.EncodeToString(raw[:])
	}
	digest := sha256.Sum256([]byte(fmt.Sprintf("%d:%d:%d", os.Getpid(), time.Now().UnixNano(), policyEventIDCounter.Add(1))))
	return hex.EncodeToString(digest[:16])
}

func sanitizePolicyEventPath(raw string) string {
	value := strings.TrimSpace(raw)
	if value == "" {
		return ""
	}
	if cut := strings.IndexAny(value, "?#"); cut >= 0 {
		value = value[:cut]
	}
	value = stripControlChars(value)
	return truncateUTF8(value, model.MaxPolicyEventPathBytes)
}

func sanitizePolicyEventField(raw string, maxBytes int) string {
	value := stripControlChars(strings.TrimSpace(raw))
	return truncateUTF8(value, maxBytes)
}

// sanitizePolicyEventMatchedSample performs host-side defense-in-depth redaction
// so credentials in headers, cookies, Authorization schemes, JWTs, or query/body
// parameters are never retained in outbox events even if a guest misses them.
func sanitizePolicyEventMatchedSample(raw string, maxBytes int) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	value := strings.ReplaceAll(raw, "\x00", "")
	value = policyJSONSecretPattern.ReplaceAllString(value, `${1}"[REDACTED]"`)
	value = policyJSONSingleQuotedSecretPattern.ReplaceAllString(value, `${1}'[REDACTED]'`)
	value = policySensitiveHeaderPattern.ReplaceAllString(value, `${1}[REDACTED]`)
	value = policyAuthSchemePattern.ReplaceAllString(value, `${1} [REDACTED]`)
	value = policyKVDoubleQuotedSecretPattern.ReplaceAllString(value, `${1}"[REDACTED]"`)
	value = policyKVSingleQuotedSecretPattern.ReplaceAllString(value, `${1}'[REDACTED]'`)
	value = policyKVSecretPattern.ReplaceAllString(value, `${1}[REDACTED]`)
	value = policyJWTPattern.ReplaceAllString(value, `[REDACTED]`)
	value = strings.Map(func(r rune) rune {
		if r == '\r' || r == '\n' || r == '\t' {
			return ' '
		}
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, value)
	value = strings.TrimSpace(value)
	return truncateUTF8(value, maxBytes)
}

func truncateUTF8(value string, maxBytes int) string {
	if maxBytes <= 0 || len(value) <= maxBytes {
		return value
	}
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(value[cut]) {
		cut--
	}
	return value[:cut]
}

func stripControlChars(value string) string {
	if value == "" {
		return ""
	}
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, value)
}
