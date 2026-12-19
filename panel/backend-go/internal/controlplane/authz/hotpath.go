package authz

import (
	"container/list"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// actorCacheTTL bounds how long an authenticated actor is served from
	// memory before the session, user, permissions and resource groups are
	// reloaded from the store.
	actorCacheTTL = 30 * time.Second
	// actorCacheCapacity bounds the LRU of authenticated actors.
	actorCacheCapacity = 1024
	// sessionTouchInterval is the minimum interval between last_seen writes
	// for one session.
	sessionTouchInterval = 60 * time.Second
	// authorizationAuditWindow is the window in which a successful
	// authorization.check for the same actor, permission, target kind and
	// resource group is written at most once.
	authorizationAuditWindow = 60 * time.Second
	// hotPathSweepThreshold triggers a sweep of expired coalescing entries.
	hotPathSweepThreshold = 4096
)

// actorCacheGeneration is shared by every Manager in the process, so a
// mutation through one Manager invalidates actors cached by another Manager
// over the same store.
var actorCacheGeneration atomic.Uint64

// InvalidateActorCache drops every cached authenticated actor in the process.
// Callers that change users, sessions, roles, grants or resource groups
// without going through Manager must call it.
func InvalidateActorCache() {
	actorCacheGeneration.Add(1)
}

type cachedActor struct {
	digest     string
	actor      Actor
	expiresAt  time.Time
	cachedAt   time.Time
	generation uint64
}

type authorizationAuditKey struct {
	actorID         string
	permission      string
	targetKind      string
	resourceGroupID string
}

// hotPathState is shared by a Manager and its transaction-scoped copies.
type hotPathState struct {
	mu       sync.Mutex
	actors   map[string]*list.Element
	order    *list.List
	capacity int

	touchMu sync.Mutex
	touches map[string]time.Time

	auditMu sync.Mutex
	audits  map[authorizationAuditKey]time.Time
}

func newHotPathState() *hotPathState {
	return &hotPathState{
		actors:   map[string]*list.Element{},
		order:    list.New(),
		capacity: actorCacheCapacity,
		touches:  map[string]time.Time{},
		audits:   map[authorizationAuditKey]time.Time{},
	}
}

// lookupActor returns the cached entry when it is from the current
// generation and younger than actorCacheTTL.
func (s *hotPathState) lookupActor(digest string, now time.Time) (cachedActor, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	element, ok := s.actors[digest]
	if !ok {
		return cachedActor{}, false
	}
	entry := element.Value.(*cachedActor)
	age := now.Sub(entry.cachedAt)
	if entry.generation != actorCacheGeneration.Load() || age < 0 || age >= actorCacheTTL {
		s.removeLocked(element)
		return cachedActor{}, false
	}
	s.order.MoveToFront(element)
	return *entry, true
}

// storeActor caches an actor loaded while generation was current. Loads that
// raced with an invalidation are not cached.
func (s *hotPathState) storeActor(entry cachedActor) {
	if entry.generation != actorCacheGeneration.Load() {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if entry.generation != actorCacheGeneration.Load() {
		return
	}
	if element, ok := s.actors[entry.digest]; ok {
		s.removeLocked(element)
	}
	stored := entry
	s.actors[entry.digest] = s.order.PushFront(&stored)
	for s.order.Len() > s.capacity {
		s.removeLocked(s.order.Back())
	}
}

func (s *hotPathState) dropActor(digest string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if element, ok := s.actors[digest]; ok {
		s.removeLocked(element)
	}
}

func (s *hotPathState) clearActors() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.actors = map[string]*list.Element{}
	s.order.Init()
}

func (s *hotPathState) removeLocked(element *list.Element) {
	if element == nil {
		return
	}
	entry := element.Value.(*cachedActor)
	delete(s.actors, entry.digest)
	s.order.Remove(element)
}

// reserveTouch reports whether last_seen must be written for sessionID and
// records the write time. A failed write must call releaseTouch.
func (s *hotPathState) reserveTouch(sessionID string, now time.Time) (time.Time, bool, bool) {
	s.touchMu.Lock()
	defer s.touchMu.Unlock()
	previous, had := s.touches[sessionID]
	if had {
		age := now.Sub(previous)
		if age >= 0 && age < sessionTouchInterval {
			return previous, true, false
		}
	}
	if len(s.touches) >= hotPathSweepThreshold {
		for id, at := range s.touches {
			if age := now.Sub(at); age < 0 || age >= sessionTouchInterval {
				delete(s.touches, id)
			}
		}
	}
	s.touches[sessionID] = now
	return previous, had, true
}

func (s *hotPathState) releaseTouch(sessionID string, previous time.Time, had bool) {
	s.touchMu.Lock()
	defer s.touchMu.Unlock()
	if had {
		s.touches[sessionID] = previous
		return
	}
	delete(s.touches, sessionID)
}

func (s *hotPathState) recordTouch(sessionID string, at time.Time) {
	s.touchMu.Lock()
	defer s.touchMu.Unlock()
	s.touches[sessionID] = at
}

// reserveAuthorizationAudit reports whether a successful authorization.check
// must be written for key and records the write time. A failed write must
// call releaseAuthorizationAudit.
func (s *hotPathState) reserveAuthorizationAudit(key authorizationAuditKey, now time.Time) bool {
	s.auditMu.Lock()
	defer s.auditMu.Unlock()
	if previous, ok := s.audits[key]; ok {
		age := now.Sub(previous)
		if age >= 0 && age < authorizationAuditWindow {
			return false
		}
	}
	if len(s.audits) >= hotPathSweepThreshold {
		for existing, at := range s.audits {
			if age := now.Sub(at); age < 0 || age >= authorizationAuditWindow {
				delete(s.audits, existing)
			}
		}
	}
	s.audits[key] = now
	return true
}

func (s *hotPathState) releaseAuthorizationAudit(key authorizationAuditKey) {
	s.auditMu.Lock()
	defer s.auditMu.Unlock()
	delete(s.audits, key)
}

// invalidateActors clears every cached authenticated actor. It is called by
// every Manager mutation that can change an actor's identity, session or
// rights, after the mutation's transaction has completed.
func (m *Manager) invalidateActors() {
	InvalidateActorCache()
	if m != nil && m.hot != nil {
		m.hot.clearActors()
	}
}

func cloneCachedActor(actor Actor) Actor {
	clone := actor
	clone.Permissions = append([]string(nil), actor.Permissions...)
	clone.VisibleResourceGroups = append([]string(nil), actor.VisibleResourceGroups...)
	return clone
}
