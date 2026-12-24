package traffic

import (
	"strconv"
	"sync"
	"sync/atomic"
)

const recorderFlushThreshold uint64 = 1024 * 1024

type counters struct {
	rx atomic.Uint64
	tx atomic.Uint64
}

type counterSnapshot struct {
	rx uint64
	tx uint64
}

type counterState struct {
	http           counterSnapshot
	l4             counterSnapshot
	relay          counterSnapshot
	httpRules      map[int]counterSnapshot
	l4Rules        map[int]counterSnapshot
	relayListeners map[int]counterSnapshot
}

type Recorder struct {
	onTransfer func()
	counter    *counters
	scoped     *counters
	rx         atomic.Uint64
	tx         atomic.Uint64
	generation atomic.Uint64
}

type keyedCounters struct {
	mu   sync.RWMutex
	byID map[int]*counters
}

var (
	httpCounters          counters
	l4Counters            counters
	relayCounters         counters
	httpRuleCounters      keyedCounters
	l4RuleCounters        keyedCounters
	relayListenerCounters keyedCounters
	recorderRegistry      = recorderSet{recorders: map[*Recorder]struct{}{}}
	collectionMu          sync.RWMutex
	enabled               atomic.Bool
	resetGeneration       atomic.Uint64
)

func init() {
	enabled.Store(true)
}

func SetEnabled(value bool) {
	collectionMu.Lock()
	defer collectionMu.Unlock()
	if !value {
		// Close collection before clearing counters so concurrent global and
		// recorder writers cannot repopulate the disabled window after Reset.
		enabled.Store(false)
		resetLocked()
		return
	}
	enabled.Store(true)
}

func Enabled() bool {
	return enabled.Load()
}

func AddHTTP(rxBytes, txBytes int64) {
	collectionMu.RLock()
	defer collectionMu.RUnlock()
	add(&httpCounters, rxBytes, txBytes)
}

func AddL4(rxBytes, txBytes int64) {
	collectionMu.RLock()
	defer collectionMu.RUnlock()
	add(&l4Counters, rxBytes, txBytes)
}

func AddRelay(rxBytes, txBytes int64) {
	collectionMu.RLock()
	defer collectionMu.RUnlock()
	add(&relayCounters, rxBytes, txBytes)
}

func NewHTTPRecorder() *Recorder {
	return newRecorder(&httpCounters, nil)
}

func NewL4Recorder() *Recorder {
	return newRecorder(&l4Counters, nil)
}

func NewRelayRecorder() *Recorder {
	return newRecorder(&relayCounters, nil)
}

func NewHTTPRuleRecorder(ruleID int) *Recorder {
	return newRecorder(&httpCounters, httpRuleCounters.counterFor(ruleID))
}

func NewL4RuleRecorder(ruleID int) *Recorder {
	return newRecorder(&l4Counters, l4RuleCounters.counterFor(ruleID))
}

func NewRelayListenerRecorder(listenerID int) *Recorder {
	return newRecorder(&relayCounters, relayListenerCounters.counterFor(listenerID))
}

func newRecorder(counter *counters, scoped *counters) *Recorder {
	recorder := &Recorder{counter: counter, scoped: scoped}
	recorder.generation.Store(resetGeneration.Load())
	return recorder
}

// OnTransfer connects a session's idle clock before the recorder is published
// to either copy loop. It is independent of optional traffic accounting.
func (r *Recorder) OnTransfer(fn func()) {
	r.onTransfer = fn
}

func (r *Recorder) Add(rxBytes, txBytes int64) {
	if r != nil && r.onTransfer != nil && (rxBytes > 0 || txBytes > 0) {
		r.onTransfer()
	}
	collectionMu.RLock()
	defer collectionMu.RUnlock()
	if r == nil || r.counter == nil || !Enabled() {
		return
	}
	r.discardPendingAfterReset()
	var added uint64
	if rxBytes > 0 {
		added += uint64(rxBytes)
		r.rx.Add(uint64(rxBytes))
	}
	if txBytes > 0 {
		added += uint64(txBytes)
		r.tx.Add(uint64(txBytes))
	}
	if added > 0 && r.rx.Load()+r.tx.Load() >= recorderFlushThreshold {
		r.flushLocked()
		return
	}
	if added > 0 {
		recorderRegistry.add(r)
	}
}

func (r *Recorder) Flush() {
	collectionMu.RLock()
	defer collectionMu.RUnlock()
	r.flushLocked()
}

func (r *Recorder) flushLocked() {
	if r == nil || r.counter == nil || !Enabled() {
		return
	}
	r.discardPendingAfterReset()
	recorderRegistry.delete(r)
	rx := r.rx.Swap(0)
	tx := r.tx.Swap(0)
	addUint64(r.counter, rx, tx)
	if r.scoped != nil {
		addUint64(r.scoped, rx, tx)
	}
}

func (r *Recorder) Close() {
	if r == nil || r.counter == nil {
		return
	}
	r.Flush()
}

func (r *Recorder) FlushIfPendingBelow(maxBytes uint64) {
	collectionMu.RLock()
	defer collectionMu.RUnlock()
	if r == nil || r.counter == nil || !Enabled() {
		return
	}
	r.discardPendingAfterReset()
	if r.rx.Load()+r.tx.Load() <= maxBytes {
		r.flushLocked()
	}
}

func (r *Recorder) discardPendingAfterReset() {
	current := resetGeneration.Load()
	if r.generation.Load() == current {
		return
	}
	r.rx.Store(0)
	r.tx.Store(0)
	r.generation.Store(current)
}

func Snapshot() map[string]any {
	collectionMu.RLock()
	defer collectionMu.RUnlock()
	if !Enabled() {
		return nil
	}
	return snapshot()
}

func SnapshotNonZero() map[string]any {
	collectionMu.RLock()
	defer collectionMu.RUnlock()
	if !Enabled() {
		return nil
	}
	recorderRegistry.flushDirty()
	stats := snapshot()
	trafficStats := stats["traffic"].(map[string]any)
	total := trafficStats["total"].(map[string]uint64)
	if total["rx_bytes"] == 0 && total["tx_bytes"] == 0 {
		return nil
	}
	return stats
}

func Reset() {
	collectionMu.Lock()
	defer collectionMu.Unlock()
	resetLocked()
}

func resetLocked() {
	resetGeneration.Add(1)
	recorderRegistry.clear()
	httpCounters.rx.Store(0)
	httpCounters.tx.Store(0)
	l4Counters.rx.Store(0)
	l4Counters.tx.Store(0)
	relayCounters.rx.Store(0)
	relayCounters.tx.Store(0)
	httpRuleCounters.reset()
	l4RuleCounters.reset()
	relayListenerCounters.reset()
}

func snapshotCounterState() counterState {
	collectionMu.RLock()
	defer collectionMu.RUnlock()
	if Enabled() {
		recorderRegistry.flushDirty()
	}
	return counterState{
		http:           snapshotCounterStateValue(&httpCounters),
		l4:             snapshotCounterStateValue(&l4Counters),
		relay:          snapshotCounterStateValue(&relayCounters),
		httpRules:      snapshotKeyedCounterState(&httpRuleCounters),
		l4Rules:        snapshotKeyedCounterState(&l4RuleCounters),
		relayListeners: snapshotKeyedCounterState(&relayListenerCounters),
	}
}

func restoreCounterState(state counterState) {
	collectionMu.Lock()
	defer collectionMu.Unlock()
	recorderRegistry.clear()
	restoreCounterStateValue(&httpCounters, state.http)
	restoreCounterStateValue(&l4Counters, state.l4)
	restoreCounterStateValue(&relayCounters, state.relay)
	restoreKeyedCounterState(&httpRuleCounters, state.httpRules)
	restoreKeyedCounterState(&l4RuleCounters, state.l4Rules)
	restoreKeyedCounterState(&relayListenerCounters, state.relayListeners)
}

type recorderSet struct {
	mu        sync.RWMutex
	recorders map[*Recorder]struct{}
}

func (s *recorderSet) add(recorder *Recorder) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.recorders[recorder] = struct{}{}
}

func (s *recorderSet) delete(recorder *Recorder) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.recorders, recorder)
}

func (s *recorderSet) flushDirty() {
	s.mu.RLock()
	recorders := make([]*Recorder, 0, len(s.recorders))
	for recorder := range s.recorders {
		recorders = append(recorders, recorder)
	}
	s.mu.RUnlock()
	for _, recorder := range recorders {
		recorder.flushLocked()
	}
}

func (s *recorderSet) clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.recorders = map[*Recorder]struct{}{}
}

func (k *keyedCounters) counterFor(id int) *counters {
	if id <= 0 {
		return nil
	}
	k.mu.RLock()
	counter := k.byID[id]
	k.mu.RUnlock()
	if counter != nil {
		return counter
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.byID == nil {
		k.byID = make(map[int]*counters)
	}
	if counter = k.byID[id]; counter == nil {
		counter = &counters{}
		k.byID[id] = counter
	}
	return counter
}

func (k *keyedCounters) reset() {
	k.mu.Lock()
	defer k.mu.Unlock()
	for _, counter := range k.byID {
		counter.rx.Store(0)
		counter.tx.Store(0)
	}
}

func snapshotCounterStateValue(counter *counters) counterSnapshot {
	return counterSnapshot{rx: counter.rx.Load(), tx: counter.tx.Load()}
}

func restoreCounterStateValue(counter *counters, state counterSnapshot) {
	counter.rx.Store(state.rx)
	counter.tx.Store(state.tx)
}

func snapshotKeyedCounterState(k *keyedCounters) map[int]counterSnapshot {
	out := map[int]counterSnapshot{}
	k.mu.RLock()
	defer k.mu.RUnlock()
	for id, counter := range k.byID {
		state := snapshotCounterStateValue(counter)
		if state.rx == 0 && state.tx == 0 {
			continue
		}
		out[id] = state
	}
	return out
}

func restoreKeyedCounterState(k *keyedCounters, state map[int]counterSnapshot) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.byID == nil {
		k.byID = make(map[int]*counters, len(state))
	}
	remaining := make(map[int]counterSnapshot, len(state))
	for id, snapshot := range state {
		remaining[id] = snapshot
	}
	for id, counter := range k.byID {
		snapshot, ok := remaining[id]
		if !ok {
			restoreCounterStateValue(counter, counterSnapshot{})
			continue
		}
		restoreCounterStateValue(counter, snapshot)
		delete(remaining, id)
	}
	for id, snapshot := range remaining {
		counter := &counters{}
		restoreCounterStateValue(counter, snapshot)
		k.byID[id] = counter
	}
}

func add(counter *counters, rxBytes, txBytes int64) {
	if !Enabled() {
		return
	}
	var rx uint64
	var tx uint64
	if rxBytes > 0 {
		rx = uint64(rxBytes)
	}
	if txBytes > 0 {
		tx = uint64(txBytes)
	}
	addUint64(counter, rx, tx)
}

func addUint64(counter *counters, rxBytes, txBytes uint64) {
	if rxBytes > 0 {
		counter.rx.Add(rxBytes)
	}
	if txBytes > 0 {
		counter.tx.Add(txBytes)
	}
}

func snapshotCounters(counter *counters) map[string]uint64 {
	return map[string]uint64{
		"rx_bytes": counter.rx.Load(),
		"tx_bytes": counter.tx.Load(),
	}
}

func snapshotKeyedCounters(k *keyedCounters) map[string]map[string]uint64 {
	out := map[string]map[string]uint64{}
	k.mu.RLock()
	defer k.mu.RUnlock()
	for id, counter := range k.byID {
		bucket := snapshotCounters(counter)
		if bucket["rx_bytes"] == 0 && bucket["tx_bytes"] == 0 {
			continue
		}
		out[strconv.Itoa(id)] = bucket
	}
	return out
}

func snapshot() map[string]any {
	http := snapshotCounters(&httpCounters)
	l4 := snapshotCounters(&l4Counters)
	relay := snapshotCounters(&relayCounters)
	total := businessTotalCounters(http, l4, relay)
	return map[string]any{
		"traffic": map[string]any{
			"total":           total,
			"http":            http,
			"l4":              l4,
			"relay":           relay,
			"http_rules":      snapshotKeyedCounters(&httpRuleCounters),
			"l4_rules":        snapshotKeyedCounters(&l4RuleCounters),
			"relay_listeners": snapshotKeyedCounters(&relayListenerCounters),
		},
	}
}

func businessTotalCounters(http, l4, relay map[string]uint64) map[string]uint64 {
	rx := http["rx_bytes"] + l4["rx_bytes"]
	tx := http["tx_bytes"] + l4["tx_bytes"]
	if rx == 0 && tx == 0 {
		rx = relay["rx_bytes"]
		tx = relay["tx_bytes"]
	}
	return map[string]uint64{
		"rx_bytes": rx,
		"tx_bytes": tx,
	}
}
