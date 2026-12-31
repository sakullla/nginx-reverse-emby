package storage

import (
	"context"
	"errors"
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

func TestAlertDeliverySearchTimeBoundsPaginationGetAndLatest(t *testing.T) {
	store, err := NewSQLiteStore(t.TempDir(), "local")
	if err != nil {
		t.Fatalf("NewSQLiteStore failed: %v", err)
	}
	defer func() {
		_ = store.Close()
	}()

	ctx := context.Background()
	base := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)

	seed := []AlertDeliveryRow{
		{
			ChannelID:   "alch_1",
			ChannelName: "Feishu Ops",
			ChannelType: "webhook",
			EventType:   "node.offline",
			TargetID:    "edge-tokyo",
			DedupKey:    "node.offline:edge-tokyo",
			Severity:    "critical",
			Title:       "Tokyo edge offline",
			Summary:     "Heartbeat timeout",
			Status:      "sent",
			Attempts:    0, // non-suppressed 0 should default to 1
			CreatedAt:   base,
		},
		{
			ChannelID:    "alch_1",
			ChannelName:  "Feishu Ops",
			ChannelType:  "webhook",
			EventType:    "cert.renewal_failed",
			TargetID:     "cert-42",
			DedupKey:     "cert.renewal_failed:cert-42",
			Severity:     "warning",
			Title:        "Cert renew failed",
			Summary:      "ACME rate limit reached",
			Status:       "failed",
			Attempts:     3,
			ErrorMessage: "HTTP 502 upstream timeout",
			CreatedAt:    base.Add(10 * time.Minute),
		},
		{
			ChannelID:   "alch_2",
			ChannelName: "Slack Sec",
			ChannelType: "webhook",
			EventType:   "node.offline",
			TargetID:    "edge-london",
			DedupKey:    "node.offline:edge-london",
			Severity:    "critical",
			Title:       "London edge muted",
			Summary:     "Maintenance window active",
			Status:      "suppressed",
			Attempts:    0, // suppressed MUST preserve 0
			CreatedAt:   base.Add(20 * time.Minute),
		},
	}

	var savedIDs []uint64
	for i, row := range seed {
		saved, err := store.RecordAlertDelivery(ctx, row)
		if err != nil {
			t.Fatalf("RecordAlertDelivery[%d] failed: %v", i, err)
		}
		savedIDs = append(savedIDs, saved.ID)
	}

	// Verify GetAlertDelivery & attempts semantics
	first, found, err := store.GetAlertDelivery(ctx, savedIDs[0])
	if err != nil || !found || first.Attempts != 1 {
		t.Fatalf("expected sent delivery with attempts=1, got found=%v attempts=%d err=%v", found, first.Attempts, err)
	}
	suppressed, found, err := store.GetAlertDelivery(ctx, savedIDs[2])
	if err != nil || !found || suppressed.Status != "suppressed" || suppressed.Attempts != 0 {
		t.Fatalf("expected suppressed delivery with attempts=0, got found=%v status=%q attempts=%d err=%v", found, suppressed.Status, suppressed.Attempts, err)
	}
	if _, found, err := store.GetAlertDelivery(ctx, 999999); err != nil || found {
		t.Fatalf("expected missing delivery not found, got found=%v err=%v", found, err)
	}

	// Verify keyword search across error_message, target_id, summary
	page, err := store.QueryAlertDeliveries(ctx, AlertDeliveryQuery{Query: "UPSTREAM TIMEOUT"})
	if err != nil || page.Total != 1 || len(page.Rows) != 1 || page.Rows[0].ID != savedIDs[1] {
		t.Fatalf("expected search match on error_message, got total=%d rows=%+v err=%v", page.Total, page.Rows, err)
	}

	// Verify time bounds
	since := base.Add(5 * time.Minute)
	until := base.Add(15 * time.Minute)
	page, err = store.QueryAlertDeliveries(ctx, AlertDeliveryQuery{Since: &since, Until: &until})
	if err != nil || page.Total != 1 || len(page.Rows) != 1 || page.Rows[0].ID != savedIDs[1] {
		t.Fatalf("expected 1 row in time window, got total=%d rows=%+v err=%v", page.Total, page.Rows, err)
	}

	// Verify pagination & total
	p1, err := store.QueryAlertDeliveries(ctx, AlertDeliveryQuery{Limit: 2, Offset: 0})
	if err != nil || p1.Total != 3 || len(p1.Rows) != 2 || p1.Rows[0].ID != savedIDs[2] || p1.Rows[1].ID != savedIDs[1] {
		t.Fatalf("unexpected page 1: total=%d rows=%+v err=%v", p1.Total, p1.Rows, err)
	}
	p2, err := store.QueryAlertDeliveries(ctx, AlertDeliveryQuery{Limit: 2, Offset: 2})
	if err != nil || p2.Total != 3 || len(p2.Rows) != 1 || p2.Rows[0].ID != savedIDs[0] {
		t.Fatalf("unexpected page 2: total=%d rows=%+v err=%v", p2.Total, p2.Rows, err)
	}

	// Verify single-query LatestAlertDeliveriesByChannel
	latest, err := store.LatestAlertDeliveriesByChannel(ctx)
	if err != nil {
		t.Fatalf("LatestAlertDeliveriesByChannel failed: %v", err)
	}
	if len(latest) != 2 {
		t.Fatalf("expected 2 channels in latest map, got %d", len(latest))
	}
	if latest["alch_1"].ID != savedIDs[1] || latest["alch_1"].Status != "failed" {
		t.Fatalf("unexpected latest for alch_1: %+v", latest["alch_1"])
	}
	if latest["alch_2"].ID != savedIDs[2] || latest["alch_2"].Status != "suppressed" {
		t.Fatalf("unexpected latest for alch_2: %+v", latest["alch_2"])
	}
}

func TestAlertMutePersistenceAcrossReopen(t *testing.T) {
	dir := t.TempDir()
	store, err := NewSQLiteStore(dir, "local")
	if err != nil {
		t.Fatalf("NewSQLiteStore failed: %v", err)
	}
	ctx := context.Background()

	if _, found, err := store.GetAlertMute(ctx); err != nil || found {
		t.Fatalf("expected no initial mute, got found=%v err=%v", found, err)
	}

	until := time.Date(2026, 12, 25, 18, 0, 0, 0, time.UTC)
	updatedAt := time.Date(2026, 12, 25, 17, 0, 0, 0, time.UTC)
	if err := store.SaveAlertMute(ctx, AlertMuteRecord{
		MutedUntil: until,
		Reason:     "Node maintenance",
		UpdatedAt:  updatedAt,
	}); err != nil {
		t.Fatalf("SaveAlertMute failed: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("store.Close failed: %v", err)
	}

	reopened, err := NewSQLiteStore(dir, "local")
	if err != nil {
		t.Fatalf("reopen NewSQLiteStore failed: %v", err)
	}
	defer func() {
		_ = reopened.Close()
	}()

	got, found, err := reopened.GetAlertMute(ctx)
	if err != nil || !found {
		t.Fatalf("expected persisted mute after reopen, got found=%v err=%v", found, err)
	}
	if !got.MutedUntil.Equal(until) || got.Reason != "Node maintenance" {
		t.Fatalf("unexpected persisted mute: %+v", got)
	}

	if err := reopened.ClearAlertMute(ctx); err != nil {
		t.Fatalf("ClearAlertMute failed: %v", err)
	}
	if _, found, err := reopened.GetAlertMute(ctx); err != nil || found {
		t.Fatalf("expected cleared mute not found, got found=%v err=%v", found, err)
	}
}

func TestAlertMuteWriteRequiresUnchangedPreview(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite conditional writes")
	}
	s, err := NewSQLiteStore(t.TempDir(), "local")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	ctx := t.Context()
	empty := WithExpectedAlertMute(ctx, "")
	first := AlertMuteRecord{MutedUntil: time.Now().UTC().Add(time.Hour), Reason: "panel"}
	if err := s.SaveAlertMute(empty, first); err != nil {
		t.Fatal(err)
	}
	got, ok, err := s.GetAlertMute(ctx)
	if err != nil || !ok || got.Snapshot == "" {
		t.Fatal("expected snapshot")
	}
	if err := s.SaveAlertMute(empty, first); !errors.Is(err, ErrAlertMuteChanged) {
		t.Fatalf("stale create: %v", err)
	}
	previous := WithExpectedAlertMute(ctx, got.Snapshot)
	next := got
	next.Reason = "telegram"
	if err := s.SaveAlertMute(previous, next); err != nil {
		t.Fatal(err)
	}
	if err := s.ClearAlertMute(previous); !errors.Is(err, ErrAlertMuteChanged) {
		t.Fatalf("stale clear: %v", err)
	}
	if err := s.SaveAlertMute(previous, first); !errors.Is(err, ErrAlertMuteChanged) {
		t.Fatalf("stale update: %v", err)
	}
	got, ok, err = s.GetAlertMute(ctx)
	if err != nil || !ok || got.Reason != "telegram" {
		t.Fatal("new mute overwritten")
	}
	if err := s.ClearAlertMute(WithExpectedAlertMute(ctx, got.Snapshot)); err != nil {
		t.Fatal(err)
	}
}

func TestAlertRuleCRUDCascadeStatesAndDeliveryRuleFilter(t *testing.T) {
	store, err := NewSQLiteStore(t.TempDir(), "local")
	if err != nil {
		t.Fatalf("NewSQLiteStore failed: %v", err)
	}
	defer func() { _ = store.Close() }()

	ctx := context.Background()
	now := time.Date(2026, 12, 29, 8, 0, 0, 0, time.UTC)

	rule := AlertRuleRow{
		ID:              "alrl_cpu_1",
		Name:            "High CPU Warning",
		Description:     "CPU above 85% for 5m",
		Enabled:         true,
		TriggerType:     "node.cpu_high",
		ConditionJSON:   `{"threshold_percent":85,"duration_seconds":300,"hysteresis_percent":5}`,
		ScopeJSON:       `{"mode":"nodes","node_ids":["edge-1"]}`,
		Severity:        "warning",
		ChannelIDsJSON:  `["alch_1"]`,
		CooldownSeconds: 300,
		NotifyRecovery:  true,
		QuietHoursJSON:  `{"enabled":true,"start":"23:00","end":"07:00"}`,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	if err := store.SaveAlertRule(ctx, rule); err != nil {
		t.Fatalf("SaveAlertRule failed: %v", err)
	}

	got, found, err := store.GetAlertRule(ctx, "alrl_cpu_1")
	if err != nil || !found {
		t.Fatalf("GetAlertRule got found=%v err=%v", found, err)
	}
	if got.Name != "High CPU Warning" || got.TriggerType != "node.cpu_high" || !got.NotifyRecovery {
		t.Fatalf("unexpected alert rule row: %+v", got)
	}

	// Upsert updates existing fields while preserving CreatedAt
	rule.Name = "High CPU Critical"
	rule.Severity = "critical"
	rule.UpdatedAt = now.Add(time.Minute)
	if err := store.SaveAlertRule(ctx, rule); err != nil {
		t.Fatalf("SaveAlertRule update failed: %v", err)
	}
	rules, err := store.ListAlertRules(ctx)
	if err != nil || len(rules) != 1 || rules[0].Name != "High CPU Critical" || !rules[0].CreatedAt.Equal(now) {
		t.Fatalf("unexpected rules list: %+v err=%v", rules, err)
	}

	// Persist rule states and verify summary
	breachedAt := now.Add(2 * time.Minute)
	firedAt := now.Add(7 * time.Minute)
	if err := store.SaveAlertRuleState(ctx, AlertRuleStateRow{
		RuleID:          "alrl_cpu_1",
		TargetKey:       "edge-1",
		State:           "firing",
		FirstBreachedAt: &breachedAt,
		FiredAt:         &firedAt,
		LastEvaluatedAt: firedAt,
		LastValue:       92.5,
		LastSummary:     "CPU at 92.5%",
	}); err != nil {
		t.Fatalf("SaveAlertRuleState failed: %v", err)
	}
	if err := store.SaveAlertRuleState(ctx, AlertRuleStateRow{
		RuleID:          "alrl_cpu_1",
		TargetKey:       "edge-2",
		State:           "pending",
		FirstBreachedAt: &breachedAt,
		LastEvaluatedAt: firedAt,
		LastValue:       88.0,
	}); err != nil {
		t.Fatalf("SaveAlertRuleState pending failed: %v", err)
	}

	states, err := store.ListAlertRuleStates(ctx, "alrl_cpu_1")
	if err != nil || len(states) != 2 {
		t.Fatalf("expected 2 rule states, got %d err=%v", len(states), err)
	}
	summaries, err := store.SummarizeAlertRuleStates(ctx)
	if err != nil {
		t.Fatalf("SummarizeAlertRuleStates failed: %v", err)
	}
	if s := summaries["alrl_cpu_1"]; s.FiringCount != 1 || s.LastFiredAt == nil || !s.LastFiredAt.Equal(firedAt) ||
		len(s.FiringTargets) != 1 || s.FiringTargets[0].TargetKey != "edge-1" || s.FiringTargets[0].FiredAt == nil ||
		!s.FiringTargets[0].FiredAt.Equal(firedAt) || !s.FiringTargets[0].LastEvaluatedAt.Equal(firedAt) {
		t.Fatalf("unexpected rule summary: %+v", s)
	}

	// A new event advances the rule summary, independently of the active
	// target's original firing time and the later delivery time.
	occurred := firedAt.Add(time.Second)
	if _, err := store.RecordAlertDelivery(ctx, AlertDeliveryRow{
		ChannelID:   "alch_1",
		ChannelName: "Ops Hook",
		ChannelType: "webhook",
		RuleID:      "alrl_cpu_1",
		RuleName:    "High CPU Critical",
		EventType:   "node.cpu_high",
		TargetID:    "edge-1",
		DedupKey:    "rule:alrl_cpu_1:node.cpu_high:edge-1",
		Severity:    "critical",
		Title:       "CPU 过高",
		Summary:     "edge-1 CPU 92.5%",
		Status:      "sent",
		Attempts:    1,
		OccurredAt:  &occurred,
		CreatedAt:   firedAt.Add(2 * time.Second),
	}); err != nil {
		t.Fatalf("RecordAlertDelivery rule failed: %v", err)
	}
	if _, err := store.RecordAlertDelivery(ctx, AlertDeliveryRow{
		ChannelID:   "alch_1",
		ChannelName: "Ops Hook",
		ChannelType: "webhook",
		EventType:   "node.offline",
		TargetID:    "edge-2",
		DedupKey:    "node.offline:edge-2",
		Severity:    "critical",
		Title:       "Legacy offline",
		Summary:     "legacy channel alert",
		Status:      "sent",
		Attempts:    1,
		CreatedAt:   firedAt,
	}); err != nil {
		t.Fatalf("RecordAlertDelivery legacy failed: %v", err)
	}

	filtered, err := store.QueryAlertDeliveries(ctx, AlertDeliveryQuery{RuleID: "alrl_cpu_1"})
	if err != nil || filtered.Total != 1 || len(filtered.Rows) != 1 || filtered.Rows[0].RuleID != "alrl_cpu_1" || filtered.Rows[0].RuleName != "High CPU Critical" {
		t.Fatalf("unexpected rule_id filtered deliveries: %+v err=%v", filtered, err)
	}
	summaries, err = store.SummarizeAlertRuleStates(ctx)
	if s := summaries["alrl_cpu_1"]; err != nil || len(s.FiringTargets) != 1 || s.FiringTargets[0].FiredAt == nil ||
		!s.FiringTargets[0].FiredAt.Equal(firedAt) || s.LastFiredAt == nil || !s.LastFiredAt.Equal(occurred) {
		t.Fatalf("delivery changed the incident time: %+v err=%v", s, err)
	}
	byRuleName, err := store.QueryAlertDeliveries(ctx, AlertDeliveryQuery{Query: "high cpu critical"})
	if err != nil || byRuleName.Total != 1 || byRuleName.Rows[0].RuleID != "alrl_cpu_1" {
		t.Fatalf("expected search match on rule_name, got %+v err=%v", byRuleName, err)
	}

	// Delete rule must cascade delete its states
	deleted, err := store.DeleteAlertRule(ctx, "alrl_cpu_1")
	if err != nil || !deleted {
		t.Fatalf("DeleteAlertRule got deleted=%v err=%v", deleted, err)
	}
	remainingStates, err := store.ListAlertRuleStates(ctx, "alrl_cpu_1")
	if err != nil || len(remainingStates) != 0 {
		t.Fatalf("expected cascaded deletion of rule states, got %d err=%v", len(remainingStates), err)
	}
}
