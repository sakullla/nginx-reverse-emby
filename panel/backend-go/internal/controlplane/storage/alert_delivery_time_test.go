//go:build !fast

package storage

import (
	"testing"
	"time"
)

func TestAlertDeliveryEventTimeUpgradeAndRuleSummary(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite upgrade and restart")
	}
	t.Parallel()
	ctx := t.Context()
	root := t.TempDir()
	cfg := StoreConfig{Driver: "sqlite", DataRoot: root, LocalAgentID: "local", SkipBootstrapSchema: true}
	legacy, err := NewStore(cfg)
	if err != nil {
		t.Fatal(err)
	}
	// Recreate the pre-upgrade table with its original indexes and a
	// successful delivery whose occurrence time cannot be reconstructed.
	if err := legacy.db.AutoMigrate(&AlertDeliveryRow{}); err != nil {
		t.Fatal(err)
	}
	for _, column := range []string{"occurred_at", "retry_of_delivery_id", "event_agent_id"} {
		if err := legacy.db.Exec("ALTER TABLE alert_deliveries DROP COLUMN " + column).Error; err != nil {
			t.Fatal(err)
		}
	}
	base := time.Now().UTC().Truncate(time.Microsecond)
	if err := legacy.db.Exec(`INSERT INTO alert_deliveries
		(id, channel_id, rule_id, event_type, status, attempts, created_at)
		VALUES (1, 'ops', 'rule', 'service.backend_unhealthy', 'sent', 1, ?)`, base).Error; err != nil {
		t.Fatal(err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatal(err)
	}
	cfg.SkipBootstrapSchema = false
	store, err := NewStore(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	old, found, err := store.GetAlertDelivery(ctx, 1)
	if err != nil || !found || old.OccurredAt != nil || old.EventAgentID != "" || old.RetryOfDeliveryID != 0 || !old.CreatedAt.Equal(base) {
		t.Fatalf("legacy delivery = %+v, found = %v, err = %v", old, found, err)
	}
	if err := store.SaveAlertRule(ctx, AlertRuleRow{
		ID: "rule", Name: "health", TriggerType: old.EventType, Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	summary, err := store.SummarizeAlertRuleStates(ctx)
	if err != nil || summary["rule"].LastFiredAt != nil {
		t.Fatalf("legacy delivery used as trigger: %+v, err = %v", summary, err)
	}
	occurred := base.Add(-time.Hour).In(time.FixedZone("UTC+8", 8*3600))
	recovered := base.Add(-time.Minute)
	record := func(status, event string, at *time.Time, retry uint64) AlertDeliveryRow {
		t.Helper()
		base = base.Add(time.Second)
		item, err := store.RecordAlertDelivery(ctx, AlertDeliveryRow{
			ChannelID: "ops", RuleID: "rule", EventType: event, Status: status,
			CreatedAt: base, OccurredAt: at, RetryOfDeliveryID: retry, EventAgentID: "former-entry",
		})
		if err != nil {
			t.Fatal(err)
		}
		return item
	}
	first := record("failed", old.EventType, &occurred, 0)
	record("sent", "service.backend_recovered", &recovered, 0)
	record("sent", "alert.test", &recovered, 0)
	record("sent", old.EventType, nil, old.ID)
	retry := record("sent", old.EventType, &occurred, first.ID)
	summary, err = store.SummarizeAlertRuleStates(ctx)
	s := summary["rule"]
	if err != nil || s.LastFiredAt == nil || !s.LastFiredAt.Equal(occurred) || s.FiringCount != 0 {
		t.Fatalf("rule time changed by delivery: %+v, err = %v", s, err)
	}
	// Pruning the parent must not erase the time or turn the retry into an
	// active alert. The delivery page still sorts and filters by created_at.
	if err := store.PruneAlertDeliveries(ctx, 1, 0); err != nil {
		t.Fatal(err)
	}
	page, err := store.QueryAlertDeliveries(ctx, AlertDeliveryQuery{Since: &base})
	if err != nil || len(page.Rows) != 1 {
		t.Fatalf("created_at range = %+v, err = %v", page, err)
	}
	latest, err := store.LatestAlertDeliveriesByChannel(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []AlertDeliveryRow{page.Rows[0], latest["ops"]} {
		if row.ID != retry.ID || row.EventAgentID != "former-entry" || row.RetryOfDeliveryID != first.ID || row.OccurredAt == nil ||
			!row.OccurredAt.Equal(occurred) || !row.CreatedAt.Equal(base) {
			t.Fatalf("retry projection = %+v", row)
		}
	}
	summary, err = store.SummarizeAlertRuleStates(ctx)
	if err != nil || summary["rule"].LastFiredAt != nil {
		t.Fatalf("orphaned retry used as trigger: %+v, err = %v", summary, err)
	}
}
