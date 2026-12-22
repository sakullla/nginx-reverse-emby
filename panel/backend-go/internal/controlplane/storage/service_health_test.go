//go:build !fast && !integration

package storage

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestServiceHealthReplayRequiresFreshTargetAndBoundsHistory(t *testing.T) {
	svc := Service{ID: 41, Enabled: true, Revision: 3, Kind: ServiceKindWeb, Backends: make([]ServiceBackend, 2), Options: ServiceOptions{HealthCheck: &HealthCheck{IntervalSeconds: 1, TimeoutSeconds: 1}}}
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	sample := func(backend, age int) HealthObservation {
		at := now.Add(-time.Duration(age) * time.Second)
		return HealthObservation{ServiceID: 41, Revision: 3, Backend: backend, Protocol: "http", State: "healthy", LastSuccess: at, CheckedAt: at}
	}
	batch := []HealthObservation{sample(0, 0), sample(1, 5), sample(0, 50), sample(0, 5), sample(0, 0)}
	invalid := sample(1, 0)
	invalid.Revision = 2
	got := healthReplay(svc, append(batch, invalid), now)
	if len(got) != 2 || got[0] != sample(0, 5) || got[1] != sample(0, 0) {
		t.Fatalf("stale target or invalid history admitted: %+v", got)
	}
	batch = nil
	for age := range 32 {
		batch = append(batch, sample(0, age), sample(1, age))
	}
	got = healthReplay(svc, batch, now)
	if len(got) != 2*ServiceHealthHistoryLimit || !got[0].CheckedAt.Equal(sample(0, ServiceHealthHistoryLimit-1).CheckedAt) {
		t.Fatalf("unexpected replay window %+v", got)
	}
}

func TestServiceHealthTimelineRestartAndReplacement(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite lifecycle")
	}
	root := t.TempDir()
	db, err := NewSQLiteStore(root, "local")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	ctx := t.Context()
	svc := Service{ID: 41, EntryAgentID: "entry", Kind: ServiceKindWeb, Enabled: true, Revision: 3, Backends: []ServiceBackend{{URL: "http://localhost:9000"}}, Options: ServiceOptions{HealthCheck: &HealthCheck{IntervalSeconds: 1, TimeoutSeconds: 1, Failures: 2, Recoveries: 2}}}
	if err := db.SaveService(ctx, svc); err != nil {
		t.Fatal(err)
	}
	svc, _, err = db.GetService(ctx, svc.ID)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	sample := HealthObservation{ServiceID: 41, Protocol: "http", Revision: 3, State: "unhealthy", Reason: "unexpected_status", StatusCode: 503, CheckedAt: at, LastFailure: at, ChangedAt: at, Isolated: true}
	save := func(node string, v HealthObservation, updated bool) []ServiceHealthTransition {
		t.Helper()
		changes, actual, err := db.RecordServiceHealth(ctx, node, []HealthObservation{v}, at)
		if err != nil || updated != actual {
			t.Fatal(node, v, actual, err)
		}
		return changes
	}
	save("foreign", sample, false)
	invalid := sample
	invalid.Reason = "private token=anything"
	save("entry", invalid, false)
	invalid = sample
	invalid.Backend = 1
	save("entry", invalid, false)
	invalid = sample
	invalid.CheckedAt = at.Add(time.Minute)
	save("entry", invalid, false)
	events := save("entry", sample, true)
	if len(events) != 1 || events[0].EventID == "" || events[0].Isolated {
		t.Fatalf("failure %+v", events)
	}
	eventID := events[0].EventID
	save("entry", sample, false)
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = NewSQLiteStore(root, "local")
	if err != nil {
		t.Fatal(err)
	}
	for range 20 {
		at = at.Add(time.Second)
		sample.CheckedAt, sample.LastFailure = at, at
		if changes := save("entry", sample, true); len(changes) > 0 {
			t.Fatal("duplicate after restart")
		}
	}
	sample.CheckedAt = at.Add(-time.Second)
	save("entry", sample, false)
	at = at.Add(time.Second)
	sample.CheckedAt, sample.LastSuccess, sample.ChangedAt = at, at, at
	sample.State, sample.Reason, sample.StatusCode = "healthy", "", 200
	restored := save("entry", sample, true)
	if len(restored) != 1 || restored[0].EventID != eventID || !restored[0].RecoveredAt.Equal(at) {
		t.Fatalf("recovery %+v", restored)
	}
	history, err := db.ServiceHealthTargets(ctx, []Service{svc})
	if err != nil || len(history[41]) != 1 {
		t.Fatal(err, history)
	}
	target := history[41][0]
	if len(target.Timeline) != ServiceHealthHistoryLimit || target.Timeline[0].StatusCode != 200 || target.Timeline[1].StatusCode != 503 {
		t.Fatal(target)
	}
	raw, _ := json.Marshal(history)
	if strings.Contains(string(raw), "private") || strings.Contains(string(raw), "localhost") {
		t.Fatal("stored sensitive observations")
	}
	svc.Revision++
	svc.Backends[0].URL = "http://localhost:9001"
	if err := db.SaveService(ctx, svc); err != nil {
		t.Fatal(err)
	}
	save("entry", sample, false)
	assertEmpty := func() {
		var count int64
		if err := db.db.Model(&ServiceHealthRow{}).Count(&count).Error; err != nil || count != 0 {
			t.Fatal(err, count)
		}
	}
	assertEmpty()
	sample.Revision++
	save("entry", sample, true)
	if err := db.DeleteService(ctx, svc.ID); err != nil {
		t.Fatal(err)
	}
	assertEmpty()
}
