package storage

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestQueryAuditEventsFilteringPaginationAndPruning(t *testing.T) {
	store, err := NewSQLiteStore(t.TempDir(), "local")
	if err != nil {
		t.Fatalf("NewSQLiteStore: %v", err)
	}
	defer store.Close()

	ctx := context.Background()
	base := time.Now().UTC().Add(-2 * time.Hour).Truncate(time.Second)

	rows := []AuditEventRow{
		{ID: "audit_1", ActorID: "admin", Action: "http_rule.create", TargetKind: "http_rule", TargetID: "local:1", Result: "succeeded", MetadataJSON: `{"host":"a.example.com"}`, CreatedAt: base.Add(1 * time.Minute)},
		{ID: "audit_2", ActorID: "admin", Action: "http_rule.update", TargetKind: "http_rule", TargetID: "local:1", Result: "succeeded", MetadataJSON: `{"host":"a.example.com"}`, CreatedAt: base.Add(2 * time.Minute)},
		{ID: "audit_3", ActorID: "admin", Action: "l4_rule.delete", TargetKind: "l4_rule", TargetID: "edge-1:9", Result: "failed", ErrorClass: "conflict", MetadataJSON: `{"reason":"port_busy"}`, CreatedAt: base.Add(3 * time.Minute)},
		{ID: "audit_4", ActorID: "bootstrap", Action: "alert_channel.create", TargetKind: "alert_channel", TargetID: "ch_1", Result: "succeeded", MetadataJSON: `{"type":"webhook"}`, CreatedAt: base.Add(4 * time.Minute)},
		{ID: "audit_5", ActorID: "bootstrap", Action: "certificate.issue", TargetKind: "certificate", TargetID: "12", Result: "denied", ErrorClass: "unauthorized", MetadataJSON: `{"domain":"tls.example.com"}`, CreatedAt: base.Add(5 * time.Minute)},
	}
	for _, r := range rows {
		if err := store.AppendAuditEvent(ctx, r); err != nil {
			t.Fatalf("AppendAuditEvent(%s): %v", r.ID, err)
		}
	}

	// Cursor pagination (page size 2 across 5 items).
	p1, err := store.QueryAuditEvents(ctx, AuditEventFilter{Limit: 2})
	if err != nil {
		t.Fatalf("page 1: %v", err)
	}
	if p1.Total != 5 || len(p1.Events) != 2 || !p1.HasMore || p1.NextCursor == "" {
		t.Fatalf("unexpected page 1: total=%d len=%d hasMore=%v cursor=%q", p1.Total, len(p1.Events), p1.HasMore, p1.NextCursor)
	}
	if p1.Events[0].ID != "audit_5" || p1.Events[1].ID != "audit_4" {
		t.Fatalf("unexpected page 1 order: %v, %v", p1.Events[0].ID, p1.Events[1].ID)
	}

	p2, err := store.QueryAuditEvents(ctx, AuditEventFilter{Limit: 2, Cursor: p1.NextCursor})
	if err != nil {
		t.Fatalf("page 2: %v", err)
	}
	if len(p2.Events) != 2 || !p2.HasMore || p2.Events[0].ID != "audit_3" || p2.Events[1].ID != "audit_2" {
		t.Fatalf("unexpected page 2: %#v", p2)
	}

	p3, err := store.QueryAuditEvents(ctx, AuditEventFilter{Limit: 2, Cursor: p2.NextCursor})
	if err != nil {
		t.Fatalf("page 3: %v", err)
	}
	if len(p3.Events) != 1 || p3.HasMore || p3.Events[0].ID != "audit_1" {
		t.Fatalf("unexpected page 3: %#v", p3)
	}

	// Filter by target_kind, result, prefix action, keyword, and time window.
	byKind, err := store.QueryAuditEvents(ctx, AuditEventFilter{TargetKind: "http_rule", Action: "http_rule.*"})
	if err != nil || byKind.Total != 2 {
		t.Fatalf("expected 2 http_rule events, got total=%d err=%v", byKind.Total, err)
	}

	byQuery, err := store.QueryAuditEvents(ctx, AuditEventFilter{Query: "port_busy", Result: "failed"})
	if err != nil || byQuery.Total != 1 || byQuery.Events[0].ID != "audit_3" {
		t.Fatalf("expected audit_3 for query=port_busy, got %#v err=%v", byQuery, err)
	}

	since := base.Add(3 * time.Minute)
	until := base.Add(4 * time.Minute)
	byWindow, err := store.QueryAuditEvents(ctx, AuditEventFilter{Since: &since, Until: &until})
	if err != nil || byWindow.Total != 2 {
		t.Fatalf("expected 2 events in time window, got total=%d err=%v", byWindow.Total, err)
	}

	// Prune by maxRows.
	for i := 6; i <= 10; i++ {
		if err := store.AppendAuditEvent(ctx, AuditEventRow{
			ID: fmt.Sprintf("audit_%d", i), ActorID: "admin", Action: "agent.update", TargetKind: "agent", TargetID: "local", Result: "succeeded", MetadataJSON: "{}", CreatedAt: base.Add(time.Duration(i) * time.Minute),
		}); err != nil {
			t.Fatalf("AppendAuditEvent(%d): %v", i, err)
		}
	}
	pruned, err := store.PruneAuditEvents(ctx, 4, 0)
	if err != nil {
		t.Fatalf("PruneAuditEvents: %v", err)
	}
	if pruned != 6 {
		t.Fatalf("expected 6 pruned rows, got %d", pruned)
	}
	remaining, err := store.QueryAuditEvents(ctx, AuditEventFilter{Limit: 20})
	if err != nil || remaining.Total != 4 {
		t.Fatalf("expected 4 remaining rows, got total=%d err=%v", remaining.Total, err)
	}
}

func TestAuditPruningBatchedAndIndexed(t *testing.T) {
	store, err := NewSQLiteStore(t.TempDir(), "local")
	if err != nil {
		t.Fatalf("NewSQLiteStore: %v", err)
	}
	defer store.Close()

	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)

	// plugin.ui.token-resolve noise must be discarded.
	if err := store.AppendAuditEvent(ctx, AuditEventRow{
		ID: "noise-ui-token", Action: "plugin.ui.token-resolve", Result: "success", MetadataJSON: "{}", CreatedAt: now,
	}); err != nil {
		t.Fatalf("AppendAuditEvent noise: %v", err)
	}
	if page, err := store.QueryAuditEvents(ctx, AuditEventFilter{Limit: 10}); err != nil || page.Total != 0 {
		t.Fatalf("expected plugin.ui.token-resolve to be discarded, got total=%d err=%v", page.Total, err)
	}

	// Seed 1150 rows (> 2 batches of 500) and prune down to 100.
	batch := make([]AuditEventRow, 0, 1150)
	for i := range 1150 {
		batch = append(batch, AuditEventRow{
			ID:           fmt.Sprintf("bulk_%04d", i),
			ActorID:      "admin",
			Action:       "secret.use",
			TargetKind:   "secret",
			TargetID:     "sec_1",
			Result:       "success",
			MetadataJSON: "{}",
			CreatedAt:    now.Add(time.Duration(i) * time.Second),
		})
	}
	if err := store.db.CreateInBatches(&batch, 200).Error; err != nil {
		t.Fatalf("seed bulk audits: %v", err)
	}

	pruned, err := store.PruneAuditEvents(ctx, 100, 0)
	if err != nil {
		t.Fatalf("PruneAuditEvents: %v", err)
	}
	if pruned != 1050 {
		t.Fatalf("pruned = %d, want 1050", pruned)
	}
	page, err := store.QueryAuditEvents(ctx, AuditEventFilter{Action: "secret.use", Limit: 5})
	if err != nil || page.Total != 100 || len(page.Events) != 5 || page.Events[0].ID != "bulk_1149" {
		t.Fatalf("unexpected page after prune: total=%d len=%d first=%+v err=%v", page.Total, len(page.Events), page.Events, err)
	}

	// Page-based pagination.
	page2, err := store.QueryAuditEvents(ctx, AuditEventFilter{Action: "secret.use", Limit: 5, Page: 2})
	if err != nil || page2.Page != 2 || page2.TotalPages != 20 || len(page2.Events) != 5 || page2.Events[0].ID != "bulk_1144" {
		t.Fatalf("unexpected page 2: %+v err=%v", page2, err)
	}

	// Clear all audit events in batches.
	cleared, err := store.ClearAuditEvents(ctx)
	if err != nil || cleared != 100 {
		t.Fatalf("ClearAuditEvents = %d, %v; want 100, nil", cleared, err)
	}
	afterClear, err := store.QueryAuditEvents(ctx, AuditEventFilter{Limit: 10})
	if err != nil || afterClear.Total != 0 || len(afterClear.Events) != 0 {
		t.Fatalf("after ClearAuditEvents: total=%d len=%d err=%v", afterClear.Total, len(afterClear.Events), err)
	}
}
