//go:build !fast && !integration

package storage

import (
	"context"
	"errors"
	"testing"
)

func TestServiceHistoryTransactionalVersionAndRecreation(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite service history")
	}
	t.Parallel()
	ctx := context.Background()
	db := newServicesTestStore(t)
	base := Service{ID: 300, Name: "A", EntryAgentID: "local", Kind: ServiceKindWeb, Entry: ServiceEntryPoint{FrontendURL: "https://example.com"}, Backends: []ServiceBackend{{URL: "http://127.0.0.1:5000"}}, UpdatedAt: "2026-01-01T00:00:00Z"}
	row, err := EncodeServiceRow(base)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.db.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := backfillServiceHistory(db.db); err != nil {
			t.Fatal(err)
		}
	}
	initial, found, err := db.GetService(ctx, base.ID)
	if err != nil || !found || initial.ConfigVersion == "" {
		t.Fatalf("backfill: %v", err)
	}
	history, err := db.ServiceHistory(ctx, initial)
	if err != nil || len(history) != 1 || history[0].Action != "service.baseline" {
		t.Fatalf("baseline: %+v %v", history, err)
	}
	edited := initial
	edited.Name = "B"
	if err := db.SaveServiceIfCurrent(ctx, edited, initial); err != nil {
		t.Fatal(err)
	}
	if err := db.SaveServiceIfCurrent(ctx, initial, initial); !errors.Is(err, ErrServiceChanged) {
		t.Fatalf("same timestamp stale edit: %v", err)
	}
	if err := db.DeleteService(ctx, base.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.SaveService(ctx, initial); err != nil {
		t.Fatal(err)
	}
	current, _, _ := db.GetService(ctx, base.ID)
	if current.ConfigVersion == initial.ConfigVersion || ServiceVersionMatches(current, initial) {
		t.Fatal("recreated service reused its version")
	}
	if _, ok, err := db.ServiceHistoryVersion(ctx, current, initial.ConfigVersion); err != nil || ok {
		t.Fatalf("old service history visible: %v", err)
	}
	if err := db.db.Exec("CREATE TRIGGER reject_change BEFORE INSERT ON service_history BEGIN SELECT RAISE(ABORT, 'test failure'); END;").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.SaveServiceIfCurrent(ctx, edited, current); err == nil {
		t.Fatal("write succeeded without durable history")
	}
	after, _, _ := db.GetService(ctx, base.ID)
	if after.Name != current.Name || after.ConfigVersion != current.ConfigVersion {
		t.Fatal("failed history write modified service")
	}
	if err := db.db.Exec("DROP TRIGGER reject_change").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.db.Where("version = ?", current.ConfigVersion).Delete(&ServiceHistoryRow{}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.SaveServiceChanges(ctx, []Service{edited}, ServiceChange{Action: "service.metadata", Source: "mcp"}); !errors.Is(err, ErrServiceHistoryUnavailable) {
		t.Fatalf("missing recovery data did not block mutation: %v", err)
	}
	after, _, _ = db.GetService(ctx, base.ID)
	if after.Name != current.Name || after.ConfigVersion != current.ConfigVersion {
		t.Fatal("mutation without recovery data changed service")
	}
}

func TestServiceHistoryRelayIdentitySurvivesRewriteOnly(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite service history")
	}
	t.Parallel()
	db := newServicesTestStore(t)
	ctx := context.Background()
	listener := RelayListenerRow{ID: 7, AgentID: "relay", Enabled: true, Name: "relay", ListenPort: 9443}
	service := Service{ID: 42, Kind: ServiceKindWeb, EntryAgentID: "entry", Routing: ServiceRouting{PathMode: ServicePathCustom, RelayLayers: [][]int{{7}}}}
	save := func(rows ...RelayListenerRow) {
		t.Helper()
		if err := db.SaveRelayListeners(ctx, "relay", rows); err != nil {
			t.Fatal(err)
		}
	}
	save(listener)
	if err := db.SaveService(ctx, service); err != nil {
		t.Fatal(err)
	}
	current, _, err := db.GetService(ctx, 42)
	if err != nil {
		t.Fatal(err)
	}
	history, err := db.ServiceHistory(ctx, current)
	if err != nil || len(history) != 1 || history[0].DependencyDigest == "" {
		t.Fatalf("relay identity: %v %+v", err, history)
	}
	assertSame := func(want bool) {
		t.Helper()
		rows, err := db.ListRelayListeners(ctx, "relay")
		if err != nil {
			t.Fatal(err)
		}
		digest, ok := ServiceDependencyDigest(current, rows, nil)
		if (ok && digest == history[0].DependencyDigest) != want {
			t.Fatalf("relay identity match, want %v", want)
		}
	}
	save(listener)
	assertSame(true)
	save()
	assertSame(false)
	save(listener)
	assertSame(false)
}
