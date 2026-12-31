package service

import (
	"context"
	"log"
	"strconv"
	"sync"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

// DefaultServiceReconcileInterval is how often the control plane advances
// cutovers and deletions without anyone opening the panel.
const DefaultServiceReconcileInterval = 20 * time.Second

// ServiceReconciler periodically runs ServiceService.Reconcile with the
// service-center system principal, so automatic replace retirement and
// deletion completion progress on their own.
type ServiceReconciler struct {
	services *ServiceService
	interval time.Duration
	logf     func(string, ...any)

	mu      sync.Mutex
	cancel  context.CancelFunc
	done    chan struct{}
	started bool
}

// NewServiceReconciler returns a stopped reconciler. A non-positive interval
// uses DefaultServiceReconcileInterval; a nil logf logs with the standard
// logger.
func NewServiceReconciler(services *ServiceService, interval time.Duration, logf func(string, ...any)) *ServiceReconciler {
	if interval <= 0 {
		interval = DefaultServiceReconcileInterval
	}
	if logf == nil {
		logf = log.Printf
	}
	return &ServiceReconciler{services: services, interval: interval, logf: logf}
}

// Start launches the loop once. The first pass runs after one interval so
// startup is not slowed down.
func (r *ServiceReconciler) Start() {
	if r == nil || r.services == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.started {
		return
	}
	r.started = true
	ctx, cancel := context.WithCancel(context.Background())
	r.cancel = cancel
	r.done = make(chan struct{})
	go r.run(ctx, r.done)
}

func (r *ServiceReconciler) run(ctx context.Context, done chan struct{}) {
	defer close(done)
	ticker := time.NewTicker(r.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			r.RunOnce(ctx)
		}
	}
}

// RunOnce reconciles every service once with the system principal.
func (r *ServiceReconciler) RunOnce(ctx context.Context) {
	if r == nil || r.services == nil {
		return
	}
	if err := r.services.Reconcile(serviceSystemContext(ctx)); err != nil && ctx.Err() == nil {
		r.logf("[services] reconcile failed: %v", err)
	}
}

// Close stops the loop and waits for a running pass to finish.
func (r *ServiceReconciler) Close() error {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	cancel, done := r.cancel, r.done
	r.cancel, r.done = nil, nil
	r.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
	return nil
}

// ServiceAuthorizationKey returns the resource key that authorizes access to
// service id: its entry's rule-era resource (http_rule or l4_rule
// "agent:id"), whose bindings fall back to the entry agent. found is false
// when the service does not exist.
func (s *ServiceService) ServiceAuthorizationKey(ctx context.Context, id int) (string, string, bool, error) {
	service, found, err := s.store.GetService(ctx, id)
	if err != nil || !found {
		return "", "", false, err
	}
	kind, key := serviceEntryResourceKey(service)
	return kind, key, true, nil
}

func serviceEntryResourceKey(service storage.Service) (string, string) {
	kind := "http_rule"
	if service.Kind == storage.ServiceKindPort {
		kind = "l4_rule"
	}
	return kind, serviceEntryResourceID(service.EntryAgentID, service.ID)
}

func serviceEntryResourceID(agentID string, id int) string {
	return agentID + ":" + strconv.Itoa(id)
}
