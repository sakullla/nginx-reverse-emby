package storage

import (
	"context"
	"testing"
	"time"
)

func TestLogRetentionDefaultsAndPruneAllLogs(t *testing.T) {
	t.Setenv("NRE_LOG_RETENTION_DAYS", "")
	t.Setenv("NRE_LOG_MAX_SIZE", "")
	t.Setenv("NRE_LOG_MAX_SIZE_MB", "")

	if got := ResolveLogRetentionAge(); got != 3*24*time.Hour {
		t.Fatalf("default ResolveLogRetentionAge() = %s, want 72h", got)
	}
	if got := ResolveLogMaxRows(20000); got != 20000 {
		t.Fatalf("default ResolveLogMaxRows(20000) = %d, want 20000", got)
	}

	t.Setenv("NRE_LOG_RETENTION_DAYS", "3")
	t.Setenv("NRE_LOG_MAX_SIZE_MB", "4")
	if got := ResolveLogMaxRows(20000); got != 5000 {
		t.Fatalf("4MiB scaled ResolveLogMaxRows(20000) = %d, want 5000", got)
	}

	store, err := NewSQLiteStore(t.TempDir(), "local")
	if err != nil {
		t.Fatalf("NewSQLiteStore: %v", err)
	}
	defer func() { _ = store.Close() }()

	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	oldTime := now.Add(-4 * 24 * time.Hour)
	freshTime := now.Add(-12 * time.Hour)

	if err := store.AppendAuditEvent(ctx, AuditEventRow{ID: "old-audit", Action: "rule.update", Result: "success", CreatedAt: oldTime}); err != nil {
		t.Fatalf("append old audit: %v", err)
	}
	if err := store.AppendAuditEvent(ctx, AuditEventRow{ID: "fresh-audit", Action: "rule.update", Result: "success", CreatedAt: freshTime}); err != nil {
		t.Fatalf("append fresh audit: %v", err)
	}

	if err := store.db.Create(&AlertDeliveryRow{
		ChannelID: "ch-1", EventType: "node.offline", Severity: "warning", Title: "old", Status: "sent", Attempts: 1, CreatedAt: oldTime,
	}).Error; err != nil {
		t.Fatalf("insert old alert delivery: %v", err)
	}
	if err := store.db.Create(&AlertDeliveryRow{
		ChannelID: "ch-1", EventType: "node.offline", Severity: "warning", Title: "fresh", Status: "sent", Attempts: 1, CreatedAt: freshTime,
	}).Error; err != nil {
		t.Fatalf("insert fresh alert delivery: %v", err)
	}

	if err := store.PruneAllLogs(ctx, now); err != nil {
		t.Fatalf("PruneAllLogs: %v", err)
	}

	audits, err := store.ListAuditEvents(ctx, 20)
	if err != nil {
		t.Fatalf("ListAuditEvents: %v", err)
	}
	if len(audits) != 1 || audits[0].ID != "fresh-audit" {
		t.Fatalf("expected only fresh-audit after 3-day prune, got %+v", audits)
	}

	deliveries, err := store.ListAlertDeliveries(ctx, AlertDeliveryQuery{Limit: 20})
	if err != nil {
		t.Fatalf("ListAlertDeliveries: %v", err)
	}
	if len(deliveries) != 1 || deliveries[0].Title != "fresh" {
		t.Fatalf("expected only fresh alert delivery after 3-day prune, got %+v", deliveries)
	}
}
