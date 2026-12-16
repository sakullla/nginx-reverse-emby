package storage

import (
	"context"
	"testing"
	"time"
)

func TestAlertChannelCRUDAndDeliveryRetention(t *testing.T) {
	store, err := NewSQLiteStore(t.TempDir(), "local")
	if err != nil {
		t.Fatalf("NewSQLiteStore failed: %v", err)
	}
	defer func() {
		_ = store.Close()
	}()

	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Microsecond)

	ch := AlertChannelRow{
		ID:              "alch_1",
		Name:            "Ops Webhook",
		Type:            "webhook",
		Enabled:         true,
		EventsJSON:      `["node.offline","cert.renewal_failed"]`,
		ConfigJSON:      `{"url":"https://hooks.example.com/alerts"}`,
		SecretRef:       "sec_abc",
		CooldownSeconds: 300,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	if err := store.SaveAlertChannel(ctx, ch); err != nil {
		t.Fatalf("SaveAlertChannel failed: %v", err)
	}

	got, found, err := store.GetAlertChannel(ctx, "alch_1")
	if err != nil || !found {
		t.Fatalf("GetAlertChannel got found=%v err=%v", found, err)
	}
	if got.Name != "Ops Webhook" || got.SecretRef != "sec_abc" || got.CooldownSeconds != 300 {
		t.Fatalf("unexpected channel row: %+v", got)
	}

	// Upsert updates existing row without losing CreatedAt
	ch.Name = "Ops Webhook v2"
	ch.Enabled = false
	ch.UpdatedAt = now.Add(time.Minute)
	if err := store.SaveAlertChannel(ctx, ch); err != nil {
		t.Fatalf("SaveAlertChannel update failed: %v", err)
	}
	channels, err := store.ListAlertChannels(ctx)
	if err != nil {
		t.Fatalf("ListAlertChannels failed: %v", err)
	}
	if len(channels) != 1 || channels[0].Name != "Ops Webhook v2" || channels[0].Enabled {
		t.Fatalf("unexpected channels list: %+v", channels)
	}

	// Record deliveries and verify filtering + dedup lookup + pruning
	for i := 0; i < 5; i++ {
		status := "sent"
		if i == 2 {
			status = "failed"
		}
		if _, err := store.RecordAlertDelivery(ctx, AlertDeliveryRow{
			ChannelID:   "alch_1",
			ChannelName: "Ops Webhook v2",
			ChannelType: "webhook",
			EventType:   "node.offline",
			TargetID:    "agent-1",
			DedupKey:    "node.offline:agent-1",
			Severity:    "critical",
			Title:       "Node offline",
			Summary:     "agent-1 went offline",
			Status:      status,
			Attempts:    1,
			CreatedAt:   now.Add(time.Duration(i) * time.Second),
		}); err != nil {
			t.Fatalf("RecordAlertDelivery[%d] failed: %v", i, err)
		}
	}

	recent, err := store.HasRecentAlertDelivery(ctx, "alch_1", "node.offline:agent-1", now.Add(2*time.Second))
	if err != nil || !recent {
		t.Fatalf("expected recent sent delivery, got recent=%v err=%v", recent, err)
	}
	notRecent, err := store.HasRecentAlertDelivery(ctx, "alch_1", "node.offline:agent-1", now.Add(10*time.Second))
	if err != nil || notRecent {
		t.Fatalf("expected no recent sent delivery after window, got recent=%v err=%v", notRecent, err)
	}
	anyCycle, err := store.HasRecentAlertDelivery(ctx, "alch_1", "node.offline:agent-1", time.Time{})
	if err != nil || !anyCycle {
		t.Fatalf("expected zero-since dedup match, got match=%v err=%v", anyCycle, err)
	}

	failedOnly, err := store.ListAlertDeliveries(ctx, AlertDeliveryQuery{Status: "failed"})
	if err != nil || len(failedOnly) != 1 {
		t.Fatalf("expected 1 failed delivery, got len=%d err=%v", len(failedOnly), err)
	}

	if err := store.PruneAlertDeliveries(ctx, 2, 0); err != nil {
		t.Fatalf("PruneAlertDeliveries failed: %v", err)
	}
	afterPrune, err := store.ListAlertDeliveries(ctx, AlertDeliveryQuery{Limit: 20})
	if err != nil || len(afterPrune) != 2 {
		t.Fatalf("expected 2 deliveries after prune, got len=%d err=%v", len(afterPrune), err)
	}
	if !afterPrune[0].CreatedAt.After(afterPrune[1].CreatedAt) {
		t.Fatalf("expected newest-first ordering: %+v", afterPrune)
	}

	deleted, err := store.DeleteAlertChannel(ctx, "alch_1")
	if err != nil || !deleted {
		t.Fatalf("DeleteAlertChannel got deleted=%v err=%v", deleted, err)
	}
	_, found, err = store.GetAlertChannel(ctx, "alch_1")
	if err != nil || found {
		t.Fatalf("expected deleted channel not found, got found=%v err=%v", found, err)
	}
}

func TestAlertTrafficThresholdAndNodeStateStore(t *testing.T) {
	store, err := NewSQLiteStore(t.TempDir(), "local")
	if err != nil {
		t.Fatalf("NewSQLiteStore failed: %v", err)
	}
	defer func() {
		_ = store.Close()
	}()

	ctx := context.Background()
	if _, found, err := store.GetTrafficWarningThreshold(ctx, "agent-a"); err != nil || found {
		t.Fatalf("expected unset threshold, got found=%v err=%v", found, err)
	}
	if err := store.SaveTrafficWarningThreshold(ctx, "agent-a", 75); err != nil {
		t.Fatalf("SaveTrafficWarningThreshold failed: %v", err)
	}
	pct, found, err := store.GetTrafficWarningThreshold(ctx, "agent-a")
	if err != nil || !found || pct != 75 {
		t.Fatalf("expected threshold 75, got pct=%d found=%v err=%v", pct, found, err)
	}
	if err := store.SaveTrafficWarningThreshold(ctx, "agent-a", 0); err != nil {
		t.Fatalf("SaveTrafficWarningThreshold(0) failed: %v", err)
	}
	pct, found, err = store.GetTrafficWarningThreshold(ctx, "agent-a")
	if err != nil || !found || pct != 0 {
		t.Fatalf("expected threshold 0, got pct=%d found=%v err=%v", pct, found, err)
	}

	if err := store.SaveAlertNodeState(ctx, AlertNodeStateRow{AgentID: "agent-a", Status: "online"}); err != nil {
		t.Fatalf("SaveAlertNodeState failed: %v", err)
	}
	if err := store.SaveAlertNodeState(ctx, AlertNodeStateRow{AgentID: "agent-a", Status: "offline"}); err != nil {
		t.Fatalf("SaveAlertNodeState update failed: %v", err)
	}
	states, err := store.ListAlertNodeStates(ctx)
	if err != nil || len(states) != 1 || states[0].Status != "offline" {
		t.Fatalf("unexpected node states: %+v err=%v", states, err)
	}
}

func TestClearAlertDeliveriesPreservesChannels(t *testing.T) {
	store, err := NewSQLiteStore(t.TempDir(), "local")
	if err != nil {
		t.Fatalf("NewSQLiteStore failed: %v", err)
	}
	defer func() {
		_ = store.Close()
	}()

	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Microsecond)

	for _, id := range []string{"alch_a", "alch_b"} {
		if err := store.SaveAlertChannel(ctx, AlertChannelRow{
			ID:              id,
			Name:            "Channel " + id,
			Type:            "webhook",
			Enabled:         true,
			EventsJSON:      `["node.offline"]`,
			ConfigJSON:      `{"url":"https://hooks.example.com/` + id + `"}`,
			CooldownSeconds: 60,
			CreatedAt:       now,
			UpdatedAt:       now,
		}); err != nil {
			t.Fatalf("SaveAlertChannel(%s) failed: %v", id, err)
		}
	}

	for i := 0; i < 3; i++ {
		chID := "alch_a"
		if i == 2 {
			chID = "alch_b"
		}
		if _, err := store.RecordAlertDelivery(ctx, AlertDeliveryRow{
			ChannelID:   chID,
			ChannelName: "Channel " + chID,
			ChannelType: "webhook",
			EventType:   "node.offline",
			TargetID:    "agent-1",
			DedupKey:    "node.offline:agent-1",
			Severity:    "critical",
			Title:       "Node offline",
			Summary:     "agent-1 went offline",
			Status:      "sent",
			Attempts:    1,
			CreatedAt:   now.Add(time.Duration(i) * time.Second),
		}); err != nil {
			t.Fatalf("RecordAlertDelivery[%d] failed: %v", i, err)
		}
	}

	deleted, err := store.ClearAlertDeliveries(ctx)
	if err != nil {
		t.Fatalf("ClearAlertDeliveries failed: %v", err)
	}
	if deleted != 3 {
		t.Fatalf("ClearAlertDeliveries deleted=%d, want 3", deleted)
	}

	remaining, err := store.ListAlertDeliveries(ctx, AlertDeliveryQuery{Limit: 20})
	if err != nil {
		t.Fatalf("ListAlertDeliveries failed: %v", err)
	}
	if len(remaining) != 0 {
		t.Fatalf("expected 0 deliveries after clear, got %d", len(remaining))
	}

	// Alert channels must remain untouched
	channels, err := store.ListAlertChannels(ctx)
	if err != nil {
		t.Fatalf("ListAlertChannels failed: %v", err)
	}
	if len(channels) != 2 {
		t.Fatalf("expected 2 channels preserved after clear, got %d", len(channels))
	}

	// Clearing an empty table succeeds with deleted=0
	deletedAgain, err := store.ClearAlertDeliveries(ctx)
	if err != nil {
		t.Fatalf("second ClearAlertDeliveries failed: %v", err)
	}
	if deletedAgain != 0 {
		t.Fatalf("second ClearAlertDeliveries deleted=%d, want 0", deletedAgain)
	}
}
