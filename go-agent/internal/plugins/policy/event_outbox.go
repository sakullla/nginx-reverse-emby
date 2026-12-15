package policy

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
)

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

func (o *PolicyEventOutbox) Enqueue(event model.PluginPolicyEventReport) {
	if o == nil {
		return
	}
	event.Path = sanitizePolicyEventPath(event.Path)
	event.Site = sanitizePolicyEventField(event.Site, model.MaxPolicyEventSiteBytes)
	event.SourceAddress = sanitizePolicyEventField(event.SourceAddress, 64)
	event.RuleID = sanitizePolicyEventField(event.RuleID, 128)
	event.Reason = sanitizePolicyEventField(event.Reason, 128)
	event.Digest = sanitizePolicyEventField(event.Digest, 128)
	if event.CreatedAt.IsZero() {
		event.CreatedAt = time.Now().UTC()
	} else {
		event.CreatedAt = event.CreatedAt.UTC()
	}
	if strings.TrimSpace(event.EventID) == "" {
		event.EventID = nextPolicyEventID()
	}

	o.mu.Lock()
	defer o.mu.Unlock()
	o.seq++
	event.Sequence = o.seq
	if len(o.events) >= o.capacity {
		drop := len(o.events) - o.capacity + 1
		copy(o.events, o.events[drop:])
		o.events = o.events[:len(o.events)-drop]
	}
	o.events = append(o.events, event)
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
	if len(value) > model.MaxPolicyEventPathBytes {
		value = value[:model.MaxPolicyEventPathBytes]
	}
	return value
}

func sanitizePolicyEventField(raw string, maxBytes int) string {
	value := stripControlChars(strings.TrimSpace(raw))
	if maxBytes > 0 && len(value) > maxBytes {
		value = value[:maxBytes]
	}
	return value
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
