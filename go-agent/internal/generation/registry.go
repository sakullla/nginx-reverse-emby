package generation

import (
	"context"
	"errors"
	"sync"
)

type EntityKey struct {
	Module string
	ID     string
}
type Session interface {
	ForceClose(context.Context, string) error
}

type selectiveProgressiveForceSession interface {
	TryCommitSelectiveForce() bool
}

type SessionHandle struct {
	mu            sync.Mutex
	state         sessionHandleState
	finishPending bool
	terminalForce bool
	forceDone     chan struct{}
	finish        func()
}

func (h *SessionHandle) Finish() {
	if h != nil && h.finishNaturally() {
		h.finish()
	}
}

type sessionHandleState uint8

const (
	sessionHandleActive sessionHandleState = iota
	sessionHandleForcing
	sessionHandleFinished
)

func (h *SessionHandle) finishNaturally() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	switch h.state {
	case sessionHandleActive:
		h.state = sessionHandleFinished
		return true
	case sessionHandleForcing:
		h.finishPending = true
	}
	return false
}

func (h *SessionHandle) claimForce(terminal bool) (owned bool, wait <-chan struct{}, finished bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	switch h.state {
	case sessionHandleActive:
		h.state = sessionHandleForcing
		h.terminalForce = terminal
		h.forceDone = make(chan struct{})
		return true, nil, false
	case sessionHandleForcing:
		if terminal {
			h.terminalForce = true
			return false, h.forceDone, false
		}
	case sessionHandleFinished:
		return false, nil, true
	}
	return false, nil, false
}

func (h *SessionHandle) completeForce(success bool) (removed, terminal bool) {
	h.mu.Lock()
	if h.state != sessionHandleForcing {
		h.mu.Unlock()
		return false, false
	}
	terminal = h.terminalForce
	if success || terminal || h.finishPending {
		h.state = sessionHandleFinished
		removed = true
	} else {
		h.state = sessionHandleActive
	}
	done := h.forceDone
	h.forceDone = nil
	h.terminalForce = false
	h.mu.Unlock()
	if removed {
		h.finish()
	}
	close(done)
	return removed, terminal
}

type sessionRecord struct {
	generation string
	entity     EntityKey
	id         string
	session    Session
	handle     *SessionHandle
}
type SessionRegistry struct {
	mu          sync.Mutex
	generations map[string]map[EntityKey]map[string]*sessionRecord
	onEmpty     func(string)
}

func NewSessionRegistry(onEmpty func(string)) *SessionRegistry {
	return &SessionRegistry{generations: make(map[string]map[EntityKey]map[string]*sessionRecord), onEmpty: onEmpty}
}

func (r *SessionRegistry) Register(generation string, entity EntityKey, id string, session Session) (*SessionHandle, error) {
	if r == nil || generation == "" || entity.Module == "" || entity.ID == "" || id == "" || session == nil {
		return nil, errors.New("invalid session registration")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	entities := r.generations[generation]
	if entities == nil {
		entities = make(map[EntityKey]map[string]*sessionRecord)
		r.generations[generation] = entities
	}
	sessions := entities[entity]
	if sessions == nil {
		sessions = make(map[string]*sessionRecord)
		entities[entity] = sessions
	}
	if _, ok := sessions[id]; ok {
		return nil, errors.New("duplicate session registration")
	}
	h := &SessionHandle{}
	rec := &sessionRecord{generation: generation, entity: entity, id: id, session: session, handle: h}
	h.finish = func() { r.finish(rec) }
	sessions[id] = rec
	return h, nil
}

func (r *SessionRegistry) finish(rec *sessionRecord) {
	if r == nil || rec == nil {
		return
	}
	empty := false
	r.mu.Lock()
	if entities := r.generations[rec.generation]; entities != nil {
		if sessions := entities[rec.entity]; sessions != nil {
			if sessions[rec.id] == rec {
				delete(sessions, rec.id)
			}
			if len(sessions) == 0 {
				delete(entities, rec.entity)
			}
		}
		if len(entities) == 0 {
			delete(r.generations, rec.generation)
			empty = true
		}
	}
	r.mu.Unlock()
	if empty && r.onEmpty != nil {
		r.onEmpty(rec.generation)
	}
}

func (r *SessionRegistry) GenerationCount(generation string) int {
	if r == nil {
		return 0
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, sessions := range r.generations[generation] {
		n += len(sessions)
	}
	return n
}

func (r *SessionRegistry) ForceEntities(ctx context.Context, generation string, entities map[EntityKey]string) (int, error) {
	return r.force(ctx, generation, false, func(record *sessionRecord) (string, bool) {
		reason, ok := entities[record.entity]
		return reason, ok
	})
}
func (r *SessionRegistry) ForceGeneration(ctx context.Context, generation, reason string) (int, error) {
	return r.force(ctx, generation, true, func(*sessionRecord) (string, bool) { return reason, true })
}

func (r *SessionRegistry) ForceGenerationExceptProgressive(ctx context.Context, generation, reason string) (int, error) {
	if r == nil {
		return 0, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	var records []*sessionRecord
	r.mu.Lock()
	for _, sessions := range r.generations[generation] {
		for _, rec := range sessions {
			records = append(records, rec)
		}
	}
	r.mu.Unlock()
	var closeErr error
	forced := 0
	var waits []<-chan struct{}
	for _, rec := range records {
		if session, ok := rec.session.(selectiveProgressiveForceSession); ok && !session.TryCommitSelectiveForce() {
			continue
		}
		owned, wait, finished := rec.handle.claimForce(true)
		if finished {
			r.finish(rec)
			continue
		}
		if !owned {
			if wait != nil {
				waits = append(waits, wait)
				forced++
			}
			continue
		}
		err := rec.session.ForceClose(ctx, reason)
		closeErr = errors.Join(closeErr, err)
		rec.handle.completeForce(err == nil)
		forced++
	}
	for _, wait := range waits {
		select {
		case <-wait:
		case <-ctx.Done():
			return forced, errors.Join(closeErr, ctx.Err())
		}
	}
	return forced, closeErr
}
func (r *SessionRegistry) force(ctx context.Context, generation string, terminal bool, selectReason func(*sessionRecord) (string, bool)) (int, error) {
	if r == nil {
		return 0, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	var records []*sessionRecord
	r.mu.Lock()
	for _, sessions := range r.generations[generation] {
		for _, rec := range sessions {
			// Selection may commit a progressive stream to force-close. Run it
			// exactly once, outside the registry lock, just before claiming it.
			records = append(records, rec)
		}
	}
	r.mu.Unlock()
	var closeErr error
	forced := 0
	var waits []<-chan struct{}
	for _, rec := range records {
		reason, selected := selectReason(rec)
		if !selected {
			continue
		}
		owned, wait, finished := rec.handle.claimForce(terminal)
		if finished && terminal {
			r.finish(rec)
			continue
		}
		if !owned {
			if wait != nil {
				waits = append(waits, wait)
				forced++
			}
			continue
		}
		err := rec.session.ForceClose(ctx, reason)
		closeErr = errors.Join(closeErr, err)
		_, terminallyRemoved := rec.handle.completeForce(err == nil)
		if terminal || terminallyRemoved || err == nil {
			forced++
		}
	}
	for _, wait := range waits {
		select {
		case <-wait:
		case <-ctx.Done():
			return forced, errors.Join(closeErr, ctx.Err())
		}
	}
	return forced, closeErr
}
