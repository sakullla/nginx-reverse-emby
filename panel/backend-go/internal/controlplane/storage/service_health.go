package storage

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"slices"
	"sort"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/servicehealth"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// One bounded record per monitored service. Only samples belonging to the
// currently published entry are kept; no target URLs or messages are stored.
type ServiceHealthRow struct {
	ServiceID   int    `gorm:"primaryKey;autoIncrement:false"`
	AgentID     string `gorm:"not null"`
	Revision    int    `gorm:"not null"`
	Generation  string `gorm:"size:64;not null"`
	TargetsJSON string `gorm:"type:text;not null"`
}

func (ServiceHealthRow) TableName() string { return "service_health" }

const ServiceHealthHistoryLimit = servicehealth.HistoryLimit

type ServiceHealthTarget struct {
	HealthObservation
	Stale       bool                `json:"stale,omitempty"`
	EventID     string              `json:"event_id,omitempty"`
	StartedAt   time.Time           `json:"started_at"`
	RecoveredAt time.Time           `json:"recovered_at"`
	Timeline    []HealthObservation `json:"timeline"`
}

// A transition is emitted only after the corresponding timeline commits.
// The event identifier stays stable until a confirmed recovery.
type ServiceHealthTransition struct {
	Generation string
	AgentID    string
	ServiceHealthTarget
}

func (r ServiceHealthRow) matches(s Service) bool {
	generation, _, err := serviceVersionParts(s.ConfigVersion)
	return err == nil && generation == r.Generation && s.Revision == r.Revision && s.EntryAgentID == r.AgentID
}

func (s *GormStore) ServiceHealthTargets(ctx context.Context, services []Service) (map[int][]ServiceHealthTarget, error) {
	selected := make(map[int]Service)
	for _, svc := range services {
		if svc.Options.HealthCheck != nil && svc.Enabled && !serviceDeleting(svc) {
			selected[svc.ID] = svc
		}
	}
	if len(selected) == 0 {
		return nil, nil
	}
	var rows []ServiceHealthRow
	if err := s.db.WithContext(ctx).Find(&rows).Error; err != nil {
		return nil, err
	}
	targets := make(map[int][]ServiceHealthTarget, len(rows))
	for _, r := range rows {
		svc, ok := selected[r.ServiceID]
		if !ok || !r.matches(svc) {
			continue
		}
		var list []ServiceHealthTarget
		if err := json.Unmarshal([]byte(r.TargetsJSON), &list); err != nil {
			return nil, err
		}
		targets[r.ServiceID] = list
	}
	return targets, nil
}

// Never persist arbitrary strings from a remote report. A missing sample
// cannot change an event to healthy or participate in isolation decisions.
func validObservation(s Service, sample HealthObservation, now time.Time) bool {
	policy := s.Options.HealthCheck
	if policy == nil || sample.Backend < 0 || sample.Backend >= len(s.Backends) || sample.Revision != int64(s.Revision) || sample.Revision <= 0 {
		return false
	}
	protocol := "http"
	if s.Kind == ServiceKindPort {
		protocol = "tcp"
	}
	if sample.Protocol != protocol || sample.LatencyMs < 0 || sample.StatusCode != 0 && (protocol != "http" || sample.StatusCode < 100 || sample.StatusCode > 599) {
		return false
	}
	if sample.State != "unknown" && sample.State != "healthy" && sample.State != "unhealthy" {
		return false
	}
	switch sample.Reason {
	case "", "unexpected_status", "network_error", "timeout":
	default:
		return false
	}
	if sample.CheckedAt.IsZero() || sample.CheckedAt.After(now.Add(time.Second)) {
		return false
	}
	if sample.LastFailure.After(sample.CheckedAt) || sample.LastSuccess.After(sample.CheckedAt) || sample.ChangedAt.After(sample.CheckedAt) {
		return false
	}
	if sample.State == "healthy" && sample.LastSuccess.IsZero() || sample.State == "unhealthy" && sample.LastFailure.IsZero() {
		return false
	}
	return true
}

// A fresh sample can carry older evidence from the same target across a
// heartbeat. A stale batch on its own must never change current health.
func healthReplay(s Service, samples []HealthObservation, now time.Time) []HealthObservation {
	p := s.Options.HealthCheck
	ttl := time.Duration(2*p.IntervalSeconds+p.TimeoutSeconds) * time.Second
	window := time.Duration(ServiceHealthHistoryLimit*p.IntervalSeconds+p.TimeoutSeconds) * time.Second
	sort.SliceStable(samples, func(i, j int) bool { return samples[i].CheckedAt.After(samples[j].CheckedAt) })
	type cursor struct {
		newest, last time.Time
		count        int
	}
	targets := make([]cursor, len(s.Backends))
	kept := samples[:0]
	for _, sample := range samples {
		if !validObservation(s, sample, now) {
			continue
		}
		c := &targets[sample.Backend]
		if c.count == 0 {
			if now.Sub(sample.CheckedAt) > ttl {
				continue
			}
			c.newest = sample.CheckedAt
		}
		if c.count >= ServiceHealthHistoryLimit || c.last.Equal(sample.CheckedAt) || c.newest.Sub(sample.CheckedAt) > window {
			continue
		}
		c.last = sample.CheckedAt
		c.count++
		kept = append(kept, sample)
	}
	slices.Reverse(kept)
	return kept
}

func (target *ServiceHealthTarget) observe(sample HealthObservation) bool {
	changed := false
	if sample.State == "unhealthy" && (target.EventID == "" || !target.RecoveredAt.IsZero()) {
		target.EventID = rand.Text()
		target.StartedAt = sample.ChangedAt
		if target.StartedAt.IsZero() {
			target.StartedAt = sample.CheckedAt
		}
		target.RecoveredAt = time.Time{}
		changed = true
	} else if sample.State == "healthy" && sample.Reason == "" && target.EventID != "" && target.RecoveredAt.IsZero() {
		target.RecoveredAt = sample.ChangedAt
		if target.RecoveredAt.IsZero() || target.RecoveredAt.Before(target.StartedAt) {
			target.RecoveredAt = sample.CheckedAt
		}
		changed = true
	}
	target.HealthObservation = sample
	target.Timeline = append([]HealthObservation{sample}, target.Timeline[:min(len(target.Timeline), ServiceHealthHistoryLimit-1)]...)
	return changed
}

// RecordServiceHealth binds the authenticated reporting node to its current
// entries. Lock the service before its timeline so a concurrent replacement
// or deletion always wins over late reports for the old revision.
func (s *GormStore) RecordServiceHealth(ctx context.Context, agent string, samples []HealthObservation, now time.Time) ([]ServiceHealthTransition, bool, error) {
	changes, updated, _, err := s.RecordServiceHealthBatch(ctx, agent, samples, now)
	return changes, updated, err
}

// RecordServiceHealthBatch returns independent flags for committed changes
// and whether the sender can advance its whole batch. Even if one target
// needs replay, valid transitions from other targets must still be delivered.
func (s *GormStore) RecordServiceHealthBatch(ctx context.Context, agent string, samples []HealthObservation, now time.Time) ([]ServiceHealthTransition, bool, bool, error) {
	byID := map[int][]HealthObservation{}
	ids := []int{}
	for _, sample := range samples {
		if sample.ServiceID <= 0 || sample.CheckedAt.IsZero() {
			continue
		}
		if _, ok := byID[sample.ServiceID]; !ok {
			ids = append(ids, sample.ServiceID)
		}
		byID[sample.ServiceID] = append(byID[sample.ServiceID], sample)
	}
	if len(ids) == 0 {
		return nil, false, false, nil
	}
	sort.Ints(ids)
	var transitions []ServiceHealthTransition
	changed := false
	confirmed, retry := false, false
	err := s.writeTransaction(ctx, func(tx *gorm.DB) error {
		for len(ids) > 0 {
			n := min(len(ids), 400)
			var rows []ServiceRow
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("entry_agent_id = ? AND enabled = ? AND id IN ?", agent, true, ids[:n]).Order("id").Find(&rows).Error; err != nil {
				return err
			}
			ids = ids[n:]
			for _, row := range rows {
				svc, err := DecodeServiceRow(row)
				if err != nil {
					return err
				}
				if svc.Options.HealthCheck == nil || serviceDeleting(svc) {
					continue
				}
				gen, _, err := serviceVersionParts(svc.ConfigVersion)
				if err != nil {
					return err
				}
				var record ServiceHealthRow
				if err := tx.Where("service_id = ?", svc.ID).Limit(1).Find(&record).Error; err != nil {
					return err
				}
				var targets []ServiceHealthTarget
				if record.matches(svc) {
					if err := json.Unmarshal([]byte(record.TargetsJSON), &targets); err != nil {
						return err
					}
				}
				if len(targets) != len(svc.Backends) {
					targets = make([]ServiceHealthTarget, len(svc.Backends))
				}
				// Capture the sender's high-water marks before healthReplay
				// compacts the batch in place. Ignore retired revisions.
				requested := make([]time.Time, len(targets))
				for _, sample := range byID[svc.ID] {
					i := sample.Backend
					if sample.Revision == int64(svc.Revision) && i >= 0 && i < len(targets) && sample.CheckedAt.After(requested[i]) {
						requested[i] = sample.CheckedAt
					}
				}
				dirty := false
				for _, sample := range healthReplay(svc, byID[svc.ID], now) {
					target := &targets[sample.Backend]
					if !sample.CheckedAt.After(target.CheckedAt) {
						continue
					}
					sample.Isolated = svc.Options.HealthCheck.Isolate && sample.State == "unhealthy" && sample.Isolated
					if target.observe(sample) {
						transitions = append(transitions, ServiceHealthTransition{Generation: gen, AgentID: agent, ServiceHealthTarget: *target})
					}
					dirty = true
				}
				for i, stamp := range requested {
					if stamp.IsZero() {
						continue
					}
					if stamp.After(targets[i].CheckedAt) {
						retry = true
					} else {
						confirmed = true
					}
				}
				if !dirty {
					continue
				}
				data, err := json.Marshal(targets)
				if err != nil {
					return err
				}
				record = ServiceHealthRow{ServiceID: svc.ID, AgentID: agent, Revision: svc.Revision, Generation: gen, TargetsJSON: string(data)}
				if err := tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&record).Error; err != nil {
					return err
				}
				changed = true
			}
		}
		return nil
	})
	if err != nil {
		return nil, false, false, err
	}
	return transitions, changed, confirmed && !retry, nil
}
