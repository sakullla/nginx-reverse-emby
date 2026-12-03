package http

import (
	"context"
	"net/http"
	"time"
)

const agentControlStreamCheckInterval = time.Second

type agentControlTaskTrustKey struct{}

type agentControlTaskTrust struct {
	deadline time.Time
	verify   func(context.Context) error
}

func withAgentControlTaskTrust(ctx context.Context, deadline time.Time, verify func(context.Context) error) context.Context {
	return context.WithValue(ctx, agentControlTaskTrustKey{}, agentControlTaskTrust{deadline, verify})
}

// The watcher ends idle streams as trust changes. The returned operation
// check also fences dispatch and updates between background checks.
func watchAgentControlTaskStream(w http.ResponseWriter, r *http.Request) (*http.Request, func() error, func()) {
	trust, ok := r.Context().Value(agentControlTaskTrustKey{}).(agentControlTaskTrust)
	if !ok {
		return r, nil, func() {}
	}
	ctx, cancel := context.WithDeadline(r.Context(), trust.deadline)
	invalid := make(chan struct{}, 1)
	stop := make(chan struct{})
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		ticker := time.NewTicker(agentControlStreamCheckInterval)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ctx.Done():
			case <-invalid:
			case <-ticker.C:
				if trust.verify(ctx) == nil {
					continue
				}
			}
			cancel()
			// Cancelling a derived context does not interrupt net/http's
			// blocked read of an open NDJSON request body.
			_ = http.NewResponseController(w).SetReadDeadline(time.Now())
			return
		}
	}()
	check := func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := trust.verify(ctx); err != nil {
			select {
			case invalid <- struct{}{}:
			default:
			}
			return err
		}
		return nil
	}
	return r.WithContext(ctx), check, func() {
		close(stop)
		cancel()
		<-stopped
	}
}
