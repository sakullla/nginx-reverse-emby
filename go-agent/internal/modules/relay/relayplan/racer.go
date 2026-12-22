package relayplan

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/relay"
)

var ErrNoRelayPathSucceeded = errors.New("no relay path succeeded")

type Path struct {
	IDs  []int
	Hops []relay.Hop
	Key  string
}

type Request struct {
	Network string
	Target  string
	Paths   []Path
	Options []relay.DialOptions
}

type Result struct {
	Conn       net.Conn
	Selected   Path
	DialResult relay.DialResult
	Attempts   []Attempt
}

type Attempt struct {
	Path     Path
	Success  bool
	Latency  time.Duration
	Error    string
	Canceled bool
}

type Dialer interface {
	DialPath(ctx context.Context, req Request, path Path) (net.Conn, relay.DialResult, error)
}

type Racer struct {
	Dialer      Dialer
	Cache       *model.Cache
	Concurrency int
	MaxPaths    int
}

type raceAttemptResult struct {
	err        error
	attempt    Attempt
	conn       net.Conn
	dialResult relay.DialResult
}

type activeCheckKey struct{}

// WithActiveCheck keeps scheduled checks separate from traffic scoring.
// The value survives net/http's detached dial context.
func WithActiveCheck(ctx context.Context) context.Context {
	return context.WithValue(ctx, activeCheckKey{}, true)
}

func (r Racer) Race(ctx context.Context, req Request) (Result, error) {
	if ctx.Value(activeCheckKey{}) == true {
		r.Cache = nil
	}
	if r.Dialer == nil {
		return Result{}, fmt.Errorf("relay path dialer is required")
	}
	paths := r.orderPaths(req)
	if len(paths) == 0 {
		return Result{}, fmt.Errorf("relay paths are required")
	}
	if r.MaxPaths > 0 && len(paths) > r.MaxPaths {
		return Result{}, fmt.Errorf("relay paths exceed maximum %d", r.MaxPaths)
	}
	paths = r.filterBackedOffPaths(req, paths)
	if strings.EqualFold(req.Network, "tcp") {
		for _, path := range req.Paths {
			if relay.ChainUsesAcceleration(path.Hops) {
				// Candidate ordering/backoff is side-effect-free. Only the
				// selected path is allowed to commit an upstream open.
				opt := relay.DialOptions{}
				if len(req.Options) > 0 {
					opt = req.Options[0]
				}
				opt.SingleOpen = true
				req.Options = []relay.DialOptions{opt}
				var attempts []Attempt
				var last error
				for _, candidate := range paths {
					result, err := r.dialOnlyPath(ctx, req, candidate)
					attempts = append(attempts, result.Attempts...)
					result.Attempts = attempts
					if err == nil || ctx.Err() != nil || errors.Is(err, relay.ErrOpenCommitted) {
						return result, err
					}
					last = err
				}
				return Result{Attempts: attempts}, last
			}
		}
	}
	if len(paths) == 1 {
		return r.dialOnlyPath(ctx, req, paths[0])
	}
	concurrency := r.Concurrency
	if concurrency <= 0 || concurrency > len(paths) {
		concurrency = len(paths)
	}

	raceCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	results := make(chan raceAttemptResult, len(paths))
	var wg sync.WaitGroup
	nextPath := 0
	running := 0
	attempts := make([]Attempt, 0, len(paths))
	failures := make([]string, 0, len(paths))

	start := func(path Path) {
		running++
		wg.Add(1)
		go func() {
			defer wg.Done()
			results <- r.dialPath(raceCtx, req, path)
		}()
	}

	for running < concurrency && nextPath < len(paths) {
		start(paths[nextPath])
		nextPath++
	}

	for running > 0 {
		select {
		case <-ctx.Done():
			cancel()
			wg.Wait()
			close(results)
			r.drainRaceResults(req, results)
			return Result{}, ctx.Err()
		case result := <-results:
			running--
			attempts = append(attempts, result.attempt)
			r.observeAttempt(req, result.attempt)
			if result.attempt.Success {
				cancel()
				go func() {
					wg.Wait()
					close(results)
					r.drainRaceResults(req, results)
				}()
				return Result{Conn: result.conn, Selected: result.attempt.Path, DialResult: result.dialResult, Attempts: attempts}, nil
			}
			if result.attempt.Error != "" && !result.attempt.Canceled {
				failures = append(failures, result.attempt.Error)
			}
			if nextPath < len(paths) {
				start(paths[nextPath])
				nextPath++
			}
		}
	}

	if len(failures) == 0 {
		return Result{Attempts: attempts}, ErrNoRelayPathSucceeded
	}
	return Result{Attempts: attempts}, fmt.Errorf("%w: %s", ErrNoRelayPathSucceeded, strings.Join(failures, "; "))
}

func (r Racer) dialPath(ctx context.Context, req Request, path Path) raceAttemptResult {
	start := time.Now()
	conn, dialResult, err := r.Dialer.DialPath(ctx, req, path)
	attempt := Attempt{Path: path, Latency: time.Since(start)}
	switch {
	case err != nil:
		if conn != nil {
			_ = conn.Close()
			conn = nil
		}
		attempt.Error = err.Error()
		attempt.Canceled = errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) && ctx.Err() != nil
	case conn == nil:
		attempt.Error = "relay path dialer returned nil connection"
	default:
		attempt.Success = true
	}
	return raceAttemptResult{attempt: attempt, conn: conn, dialResult: dialResult, err: err}
}

func (r Racer) dialOnlyPath(ctx context.Context, req Request, path Path) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	dialCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	result := r.dialPath(dialCtx, req, path)
	r.observeAttempt(req, result.attempt)
	attempts := []Attempt{result.attempt}
	if callerErr := ctx.Err(); callerErr != nil {
		err := callerErr
		if result.conn != nil {
			_ = result.conn.Close()
			if len(req.Options) > 0 && req.Options[0].SingleOpen {
				err = errors.Join(err, relay.ErrOpenCommitted)
			}
		}
		if errors.Is(result.err, relay.ErrOpenCommitted) {
			err = errors.Join(err, result.err)
		}
		return Result{Attempts: attempts}, err
	}
	if errors.Is(result.err, relay.ErrOpenCommitted) {
		return Result{Attempts: attempts}, fmt.Errorf("%w: %w", ErrNoRelayPathSucceeded, result.err)
	}
	if result.attempt.Success {
		return Result{Conn: result.conn, Selected: path, DialResult: result.dialResult, Attempts: attempts}, nil
	}
	if result.attempt.Canceled || result.attempt.Error == "" {
		return Result{Attempts: attempts}, ErrNoRelayPathSucceeded
	}
	if result.err != nil {
		return Result{Attempts: attempts}, fmt.Errorf("%w: %w", ErrNoRelayPathSucceeded, result.err)
	}
	return Result{Attempts: attempts}, fmt.Errorf("%w: %s", ErrNoRelayPathSucceeded, result.attempt.Error)
}

func (r Racer) drainRaceResults(req Request, results <-chan raceAttemptResult) {
	for result := range results {
		if result.conn != nil {
			_ = result.conn.Close()
		}
		r.observeAttempt(req, result.attempt)
	}
}

func (r Racer) observeAttempt(req Request, attempt Attempt) {
	if r.Cache == nil || attempt.Canceled {
		return
	}
	observationKey := r.pathObservationKey(req, attempt.Path)
	if attempt.Success {
		r.Cache.ObserveBackendSuccess(observationKey, attempt.Latency, attempt.Latency, 0)
		return
	}
	if attempt.Error != "" {
		r.Cache.ObserveBackendFailure(observationKey)
	}
}

func (r Racer) orderPaths(req Request) []Path {
	paths := req.Paths
	if r.Cache == nil || len(paths) <= 1 {
		return paths
	}
	candidates := make([]model.Candidate, 0, len(paths))
	pathsByKey := make(map[string]Path, len(paths))
	for _, path := range paths {
		key := path.Key
		if strings.TrimSpace(key) == "" {
			key = PathKey("relay_path", path.IDs, req.Target)
		}
		pathsByKey[key] = path
		candidates = append(candidates, model.Candidate{Address: key})
	}
	scope := RelayPathScope(req.Target)
	ordered := r.Cache.Order(scope, model.StrategyAdaptive, candidates)
	out := make([]Path, 0, len(ordered))
	for _, candidate := range ordered {
		path, ok := pathsByKey[candidate.Address]
		if !ok {
			continue
		}
		out = append(out, path)
	}
	if len(out) != len(paths) {
		return paths
	}
	return out
}

func (r Racer) filterBackedOffPaths(req Request, paths []Path) []Path {
	if r.Cache == nil || len(paths) <= 1 {
		return paths
	}
	available := make([]Path, 0, len(paths))
	for _, path := range paths {
		if !r.Cache.IsInBackoff(r.pathObservationKey(req, path)) {
			available = append(available, path)
		}
	}
	if len(available) == 0 {
		return paths
	}
	return available
}

func (r Racer) pathObservationKey(req Request, path Path) string {
	key := path.Key
	if strings.TrimSpace(key) == "" {
		key = PathKey("relay_path", path.IDs, req.Target)
	}
	return model.BackendObservationKey(RelayPathScope(req.Target), key)
}

func RelayPathScope(target string) string {
	return "relay_path|" + strings.TrimSpace(target)
}
