package service

import (
	"context"
	"sync/atomic"
)

// InvalidationBus is the in-process generation counter shared by the cached
// read models (the service and agent snapshots). Every mutation that can
// change what those read models show calls Invalidate after it committed;
// a cached snapshot is reused only while the generation it was built from
// is still current. Over-invalidation is always safe: it only costs one
// rebuild.
type InvalidationBus struct {
	generation atomic.Uint64
}

// NewInvalidationBus returns a bus starting at generation 0.
func NewInvalidationBus() *InvalidationBus {
	return &InvalidationBus{}
}

var defaultInvalidationBus = NewInvalidationBus()

// DefaultInvalidationBus is the process-wide bus used by services that are
// not given their own. Services publish to it without extra wiring: relay
// listener, certificate and egress mutations call
// DefaultInvalidationBus().Invalidate().
func DefaultInvalidationBus() *InvalidationBus {
	return defaultInvalidationBus
}

// Invalidate marks every snapshot built so far as outdated.
func (b *InvalidationBus) Invalidate() {
	if b == nil {
		return
	}
	b.generation.Add(1)
}

// Generation is the current generation; snapshots record it when they start
// building.
func (b *InvalidationBus) Generation() uint64 {
	if b == nil {
		return 0
	}
	return b.generation.Load()
}

// readModelFingerprinter is implemented by stores that can report a cheap
// digest of the data behind the read models (storage.GormStore). A changed
// fingerprint invalidates a snapshot even when the write did not go through
// a service that publishes to the bus (backup import, rule-shaped writers,
// local agent apply reports).
type readModelFingerprinter interface {
	ReadModelFingerprint(context.Context) (string, error)
}

// readModelFingerprint returns the store fingerprint, or "" with ok false
// when the store cannot report one.
func readModelFingerprint(ctx context.Context, store any) (string, bool, error) {
	fingerprinter, ok := store.(readModelFingerprinter)
	if !ok {
		return "", false, nil
	}
	value, err := fingerprinter.ReadModelFingerprint(ctx)
	if err != nil {
		return "", true, err
	}
	return value, true, nil
}
