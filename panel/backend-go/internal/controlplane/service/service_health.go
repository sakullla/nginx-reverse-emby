package service

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"time"

	agentembedded "github.com/sakullla/nginx-reverse-emby/go-agent/embedded"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

// Health is measured independently of application progress. An unknown
// backend is neither a confirmed failure nor evidence that traffic is healthy.
type ServiceHealth struct {
	AgentID   string                        `json:"agent_id"`
	State     string                        `json:"state"`
	Healthy   int                           `json:"healthy"`
	Unhealthy int                           `json:"unhealthy"`
	Unknown   int                           `json:"unknown"`
	Targets   []storage.ServiceHealthTarget `json:"targets"`
}

// A monitor can still report healthy while accumulating failures towards
// its configured threshold. Keep the policy state, but surface an unexpected
// server error from the latest check. An expected 5xx has no such reason.
func unexpectedServerError(target storage.ServiceHealthTarget) bool {
	return !target.Stale && !target.CheckedAt.IsZero() && target.Protocol == "http" &&
		target.Reason == "unexpected_status" && target.StatusCode >= 500 && target.StatusCode <= 599
}

func (h *ServiceHealth) needsAttention() bool {
	if h == nil {
		return false
	}
	if h.Unhealthy > 0 {
		return true
	}
	for _, target := range h.Targets {
		if unexpectedServerError(target) {
			return true
		}
	}
	return false
}

func serviceHealthSupported(svc storage.Service, facts *serviceFacts) bool {
	if svc.Options.HealthCheck == nil {
		return true
	}
	agent, found := facts.agent(svc.EntryAgentID)
	return found && (agent.IsLocal || serviceAgentBlockReason(agent) == "" && storage.CapabilityListIncludes(agent.Capabilities, storage.HealthCheckCapability))
}

func (s *ServiceService) serviceHealth(svc storage.Service, facts *serviceFacts) *ServiceHealth {
	policy := svc.Options.HealthCheck
	if policy == nil {
		return nil
	}
	h := &ServiceHealth{AgentID: svc.EntryAgentID, State: "unknown", Targets: make([]storage.ServiceHealthTarget, len(svc.Backends))}
	agent, found := facts.agent(svc.EntryAgentID)
	ttl := time.Duration(2*policy.IntervalSeconds+policy.TimeoutSeconds) * time.Second
	if !agent.IsLocal {
		ttl = max(ttl, 2*s.cfg.HeartbeatInterval)
	}
	reason := ""
	switch {
	case !svc.Enabled || serviceIsDeleting(svc):
		reason = "disabled"
	case !found || serviceAgentOffline(agent):
		reason = "offline"
	case !serviceHealthSupported(svc, facts):
		reason = "unsupported"
	case !serviceRevisionApplied(agent, svc.Revision):
		reason = "pending"
	}
	protocol := "http"
	if svc.Kind == storage.ServiceKindPort {
		protocol = "tcp"
	}
	saved := facts.health[svc.ID]
	now := s.observationTime(facts)
	for i := range h.Targets {
		t := storage.ServiceHealthTarget{HealthObservation: storage.HealthObservation{ServiceID: svc.ID, Revision: int64(svc.Revision), Backend: i, State: "unknown", Protocol: protocol}, Timeline: []storage.HealthObservation{}}
		if i < len(saved) && saved[i].ServiceID == svc.ID && saved[i].Revision == int64(svc.Revision) && saved[i].Backend == i && saved[i].Protocol == protocol {
			t = saved[i]
		}
		switch {
		case reason != "":
			t.State, t.Reason, t.Isolated, t.Stale = "unknown", reason, false, !t.CheckedAt.IsZero()
		case t.CheckedAt.IsZero():
			t.State, t.Reason, t.Isolated = "unknown", "pending", false
		case t.Stale || t.CheckedAt.After(now.Add(time.Second)) || now.Sub(t.CheckedAt) > ttl:
			t.State, t.Reason, t.Isolated, t.Stale = "unknown", "stale", false, true
		}
		h.Targets[i] = t
		switch t.State {
		case "healthy":
			h.Healthy++
		case "unhealthy":
			h.Unhealthy++
		default:
			h.Unknown++
		}
	}
	switch {
	case h.Unhealthy > 0 && h.Unhealthy == len(h.Targets):
		h.State = "unavailable"
	case h.Unhealthy > 0:
		h.State = "degraded"
	case h.Healthy > 0 && h.Unknown == 0:
		h.State = "healthy"
	}
	return h
}

type serviceHealthStore interface {
	RecordServiceHealth(context.Context, string, []storage.HealthObservation, time.Time) ([]storage.ServiceHealthTransition, bool, error)
}

type serviceHealthBatchStore interface {
	RecordServiceHealthBatch(context.Context, string, []storage.HealthObservation, time.Time) ([]storage.ServiceHealthTransition, bool, bool, error)
}

// Both embedded and remote entries report through the same persistence and
// notification path. Delivery failures never change an observation or affect
// the success of an Agent heartbeat.
func ingestServiceHealth(ctx context.Context, store any, emitter AlertEmitter, agentID string, observations []storage.HealthObservation, now time.Time) bool {
	if len(observations) == 0 {
		return false
	}
	var changes []storage.ServiceHealthTransition
	var updated, acknowledged bool
	var err error
	switch db := store.(type) {
	case serviceHealthBatchStore:
		changes, updated, acknowledged, err = db.RecordServiceHealthBatch(ctx, agentID, observations, now)
	case serviceHealthStore:
		// Older stores cannot distinguish partial writes from a full receipt.
		changes, updated, err = db.RecordServiceHealth(ctx, agentID, observations, now)
	default:
		return false
	}
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("[services] health observations unavailable for agent %q", agentID)
		}
		return false
	}
	if updated {
		DefaultInvalidationBus().Invalidate()
	}
	if emitter != nil {
		for _, change := range changes {
			emitter.Emit(serviceHealthAlert(change))
		}
	}
	return acknowledged
}

func (s *AlertService) checkLocalHealth(ctx context.Context) {
	store, ok := s.store.(*storage.GormStore)
	if !ok {
		return
	}
	id := store.LocalAgentID()
	ingestServiceHealth(ctx, store, s, id, agentembedded.SnapshotHealth(id), s.now().UTC())
}

func serviceHealthAlert(change storage.ServiceHealthTransition) AlertEvent {
	kind, status, severity, at := AlertEventBackendUnhealthy, "异常", "critical", change.StartedAt
	if !change.RecoveredAt.IsZero() {
		kind, status, severity, at = AlertEventBackendRecovered, "恢复", "info", change.RecoveredAt
	}
	id := strconv.Itoa(change.ServiceID)
	link := "/services/" + id + "?tab=diagnostics"
	return AlertEvent{
		EventType: kind, Severity: severity, TargetID: id, DedupKey: kind + ":" + change.Generation + ":" + change.EventID, DedupOnce: true,
		Title: "服务后端" + status, OccurredAt: at,
		Summary: fmt.Sprintf("服务 #%d 的第 %d 个后端%s，故障开始于 %s，详情 %s", change.ServiceID, change.Backend+1, status, change.StartedAt.UTC().Format(time.RFC3339), link),
		Details: map[string]any{"event_id": change.EventID, "service_id": change.ServiceID, "agent_id": change.AgentID, "revision": change.Revision, "backend": change.Backend, "started_at": change.StartedAt, "checked_at": change.CheckedAt, "state": change.State, "detail_path": link},
	}
}
