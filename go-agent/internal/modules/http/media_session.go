package http

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"io"
	"sync"
	"time"
)

const (
	mediaWindow                 = 64 << 20
	mediaMinWindow              = 4 << 20
	mediaMaxWindowBytes         = 256 << 20
	mediaMaxRead                = 16 << 20
	mediaPrefix                 = 32 << 10
	mediaTransferSize           = 256 << 10
	mediaMaxSessions            = 32
	mediaMaxLanes               = 4
	mediaMaxIDs                 = 4096
	mediaMaxEarlyClosesPerRoute = 64
	mediaOpenLifetime           = 2 * time.Minute
	mediaIdleTimeout            = 45 * time.Second
)

// Registry identity and byte budgets are process-wide, including retiring generations.
var mediaRegistry = struct {
	sync.Mutex
	live        map[string]*mediaSession
	recent      map[string]mediaTombstone
	windowBytes int64
}{live: make(map[string]*mediaSession), recent: make(map[string]mediaTombstone)}

type mediaTombstone struct {
	route   *mediaRoute
	keyHash [32]byte
	binding [32]byte
	expires time.Time
}

type mediaEarlyClose struct {
	id      string
	binding [32]byte
}

type mediaRoute struct {
	earlyThrough     time.Time                     // highest creation timestamp of an unrecordable early close
	early            map[mediaEarlyClose]time.Time // protected by mediaRegistry
	retired, blocked bool                          // protected by mediaRegistry
	idle             time.Duration
}

type mediaSession struct {
	route   *mediaRoute
	id, key string
	binding [32]byte
	cancel  context.CancelFunc
	done    chan struct{}

	mu                    sync.Mutex
	changed               *sync.Cond
	timer                 *time.Timer
	expires               time.Time
	window                []byte
	windowCap             int
	windowAlloc           int64
	length, ack, produced int64
	lanes                 int
	closed, sourceDone    bool
	sourceErr             error
}

func (r *mediaRoute) reserve(id, key string, binding [32]byte, cancel context.CancelFunc, created, now time.Time) (*mediaSession, int) {
	mediaRegistry.Lock()
	defer mediaRegistry.Unlock()
	if r.retired || r.blocked || len(mediaRegistry.live) >= mediaMaxSessions {
		return nil, 503
	}
	if created.Before(now.Add(-mediaOpenLifetime)) || created.After(now.Add(mediaOpenLifetime)) {
		return nil, 400
	}
	pruneRetiredMediaIDs(now)
	if until := r.early[mediaEarlyClose{id, binding}]; until.After(now) || !created.After(r.earlyThrough) {
		return nil, 409
	}
	if _, exists := mediaRegistry.live[id]; exists {
		return nil, 409
	}
	if _, exists := mediaRegistry.recent[id]; exists {
		return nil, 409
	}
	if len(mediaRegistry.live)+len(mediaRegistry.recent) >= mediaMaxIDs {
		return nil, 503
	}
	s := &mediaSession{route: r, id: id, key: key, binding: binding, cancel: cancel, done: make(chan struct{})}
	s.changed = sync.NewCond(&s.mu)
	s.expires = now.Add(r.idle)
	s.mu.Lock()
	s.timer = time.AfterFunc(r.idle, s.expire)
	s.mu.Unlock()
	mediaRegistry.live[id] = s
	return s, 0
}

func (s *mediaSession) expire() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	if remaining := time.Until(s.expires); remaining > 0 {
		s.timer.Reset(remaining)
		s.mu.Unlock()
		return
	}
	s.closeLocked()
	s.mu.Unlock()
}

func (s *mediaSession) stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closeLocked()
}

func (s *mediaSession) closeLocked() {
	if s.closed {
		return
	}
	s.closed = true
	s.cancel()
	s.window = nil
	if s.windowAlloc > 0 {
		mediaRegistry.Lock()
		mediaRegistry.windowBytes -= s.windowAlloc
		mediaRegistry.Unlock()
		s.windowAlloc = 0
	}
	s.timer.Stop()
	s.changed.Broadcast()
	if s.sourceDone {
		s.retireLocked()
	}
}

// Keep the ID reserved through upstream Body.Close/producer exit, then fence
// its replay until its timestamp is too old to open another source.
func (s *mediaSession) retireLocked() {
	mediaRegistry.Lock()
	delete(mediaRegistry.live, s.id)
	mediaRegistry.recent[s.id] = mediaTombstone{route: s.route, binding: s.binding, keyHash: sha256.Sum256([]byte(s.key)), expires: time.Now().Add(2*mediaOpenLifetime + time.Second)}
	mediaRegistry.Unlock()
}

func (s *mediaSession) finish(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sourceDone = true
	s.sourceErr = err
	if s.window != nil && s.produced != s.length && err == nil {
		s.sourceErr = io.ErrUnexpectedEOF
	}
	s.changed.Broadcast()
	if s.closed {
		s.retireLocked()
	}
	close(s.done)
}

func (r *mediaRoute) setState(blocked, retire bool) {
	if r == nil {
		return
	}
	mediaRegistry.Lock()
	r.blocked = blocked
	if retire {
		r.retired = true
	}
	if !r.blocked && !r.retired {
		mediaRegistry.Unlock()
		return
	}
	var sessions []*mediaSession
	for _, s := range mediaRegistry.live {
		if s.route == r {
			sessions = append(sessions, s)
		}
	}
	mediaRegistry.Unlock()
	for _, s := range sessions {
		s.stop()
	}
}

func (r *mediaRoute) lookup(id, key string, binding [32]byte) *mediaSession {
	mediaRegistry.Lock()
	defer mediaRegistry.Unlock()
	s := mediaRegistry.live[id]
	if s == nil || s.route != r || s.binding != binding || subtle.ConstantTimeCompare([]byte(s.key), []byte(key)) != 1 {
		return nil
	}
	return s
}

func (s *mediaSession) publish(length int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return false
	}
	windowCap := int64(mediaWindow)
	mediaRegistry.Lock()
	remaining := int64(mediaMaxWindowBytes) - mediaRegistry.windowBytes
	if remaining < windowCap {
		windowCap = max(remaining, int64(mediaMinWindow))
	}
	alloc := min(length, windowCap)
	mediaRegistry.windowBytes += alloc
	mediaRegistry.Unlock()

	s.length = length
	s.windowCap = int(windowCap)
	s.windowAlloc = alloc
	s.window = make([]byte, alloc)
	return true
}

func (s *mediaSession) windowLimit() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.windowCap > 0 {
		return s.windowCap
	}
	return mediaWindow
}

func (s *mediaSession) Write(data []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if int64(len(data)) > s.length-s.produced {
		return 0, errors.New("media response exceeds declared length")
	}
	n := 0
	for n < len(data) {
		for !s.closed && s.produced-s.ack == int64(len(s.window)) {
			s.changed.Wait()
		}
		if s.closed {
			return n, context.Canceled
		}
		free := int64(len(s.window)) - (s.produced - s.ack)
		pos := s.produced % int64(len(s.window))
		written := copy(s.window[pos:], data[n:n+int(min(int64(len(data)-n), free))])
		n += written
		s.produced += int64(written)
		s.changed.Broadcast()
	}
	return n, nil
}

func (s *mediaSession) startLane(offset, length, ack int64) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.window == nil {
		return 410
	}
	if ack < 0 || ack > offset || ack > s.produced || offset < s.ack || length <= 0 || length > mediaMaxRead || offset > s.length-length {
		return 416
	}
	if s.lanes >= mediaMaxLanes {
		return 429
	}
	newAck := max(ack, s.ack)
	if offset-newAck+length > int64(len(s.window)) {
		return 416
	}
	s.ack = newAck
	s.lanes++
	s.expires = time.Now().Add(s.route.idle)
	s.changed.Broadcast()
	return 0
}

func (s *mediaSession) endLane() {
	s.mu.Lock()
	s.lanes--
	s.mu.Unlock()
}

// readAt waits only for the next available bytes. A slow producer must not
// delay the first data on a lane until a full request-sized block is buffered.
func (s *mediaSession) readAt(ctx context.Context, p []byte, offset int64) (int, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for !s.closed && offset >= s.produced && !s.sourceDone && ctx.Err() == nil {
		s.changed.Wait()
	}
	if err := ctx.Err(); err != nil {
		return 0, false, err
	}
	if s.closed || offset < s.ack {
		return 0, false, io.ErrClosedPipe
	}
	if offset >= s.produced {
		if s.sourceErr != nil {
			return 0, false, s.sourceErr
		}
		return 0, false, io.EOF
	}
	avail := min(int64(len(p)), s.produced-offset)
	pos := offset % int64(len(s.window))
	n := copy(p[:avail], s.window[pos:])
	if int64(n) < avail {
		n += copy(p[n:avail], s.window)
	}
	more := offset+int64(n) < s.produced
	s.expires = time.Now().Add(s.route.idle)
	return n, more, nil
}

func (s *mediaSession) wake() {
	s.mu.Lock()
	s.changed.Broadcast()
	s.mu.Unlock()
}

// An opener may be canceled before its response (and server key) reaches the
// client. Only cancellation accepts the client nonce plus the original binding.
func (r *mediaRoute) closingSession(id, key string, binding [32]byte, created time.Time, closeHead bool) (*mediaSession, int) {
	mediaRegistry.Lock()
	defer mediaRegistry.Unlock()
	if s := mediaRegistry.live[id]; s != nil {
		if s.route != r || s.binding != binding || (key != "" && subtle.ConstantTimeCompare([]byte(key), []byte(s.key)) != 1) {
			return nil, 404
		}
		return s, 204
	}
	now := time.Now()
	if tomb, ok := mediaRegistry.recent[id]; ok {
		hash := sha256.Sum256([]byte(key))
		verified := key != "" && subtle.ConstantTimeCompare(hash[:], tomb.keyHash[:]) == 1
		if tomb.route == r && tomb.binding == binding && tomb.expires.After(now) && (verified || closeHead && key == "") {
			return nil, 204
		}
		return nil, 404
	}
	// A different instance could still own this read. An unknown ID never
	// establishes retirement. For an unkeyed close that beat its open, fence
	// the late operation locally, independently of live/verified ID capacity.
	if key == "" && !r.retired && !created.Before(now.Add(-mediaOpenLifetime)) && !created.After(now.Add(mediaOpenLifetime)) {
		if r.early == nil {
			r.early = make(map[mediaEarlyClose]time.Time)
		}
		if len(r.early) >= mediaMaxEarlyClosesPerRoute {
			for entry, until := range r.early {
				if !until.After(now) {
					delete(r.early, entry)
				}
			}
		}
		if len(r.early) < mediaMaxEarlyClosesPerRoute {
			r.early[mediaEarlyClose{id, binding}] = created.Add(mediaOpenLifetime + time.Second)
		} else if _, alreadyFenced := r.early[mediaEarlyClose{id, binding}]; !alreadyFenced && created.After(r.earlyThrough) {
			// Frozen nonce creation times let one scalar fence late opens even
			// after the individual table fills. Newer nonces remain admissible.
			r.earlyThrough = created
		}
	}
	return nil, 404
}

// Caller holds mediaRegistry.
func pruneRetiredMediaIDs(now time.Time) {
	for id, tomb := range mediaRegistry.recent {
		if !tomb.expires.After(now) {
			delete(mediaRegistry.recent, id)
		}
	}
}
