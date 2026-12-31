package service

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/secrets"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

type fakeAlertMonitor struct {
	mu       sync.Mutex
	snapshot AgentMonitorSnapshot
}

func (f *fakeAlertMonitor) Set(snap AgentMonitorSnapshot) {
	f.mu.Lock()
	f.snapshot = snap
	f.mu.Unlock()
}

func (f *fakeAlertMonitor) MonitorSnapshot(context.Context) (AgentMonitorSnapshot, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.snapshot, nil
}

type fakeAlertAgents struct {
	mu     sync.Mutex
	agents []AgentSummary
}

func (f *fakeAlertAgents) Set(agents []AgentSummary) {
	f.mu.Lock()
	f.agents = append([]AgentSummary(nil), agents...)
	f.mu.Unlock()
}

func (f *fakeAlertAgents) List(context.Context) ([]AgentSummary, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]AgentSummary(nil), f.agents...), nil
}

type fakeAlertCerts struct {
	mu    sync.Mutex
	certs []ManagedCertificate
}

func (f *fakeAlertCerts) Set(certs []ManagedCertificate) {
	f.mu.Lock()
	f.certs = append([]ManagedCertificate(nil), certs...)
	f.mu.Unlock()
}

func (f *fakeAlertCerts) List(context.Context, string) ([]ManagedCertificate, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]ManagedCertificate(nil), f.certs...), nil
}

func newTestAlertRuleStoreAndVault(t *testing.T) (*storage.SQLiteStore, *secrets.Vault) {
	t.Helper()
	store, err := storage.NewSQLiteStore(t.TempDir(), "local")
	if err != nil {
		t.Fatalf("NewSQLiteStore failed: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	vault, err := secrets.NewVault(store, secrets.Keyring{
		CurrentKeyID: "k1",
		Keys:         map[string][]byte{"k1": bytes.Repeat([]byte{0x24}, 32)},
	})
	if err != nil {
		t.Fatalf("NewVault failed: %v", err)
	}
	return store, vault
}

func float64Ptr(v float64) *float64 { return &v }

func intPtr(v int) *int { return &v }

func TestAlertRuleGraceOfflineCustomCertAndCustomTrafficQuota(t *testing.T) {
	store, vault := newTestAlertRuleStoreAndVault(t)
	ctx := context.Background()

	var hookHits atomic.Int64
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hookHits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer hook.Close()

	now := time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC)
	getNow := func() time.Time { return now }

	agents := &fakeAlertAgents{}
	certs := &fakeAlertCerts{}
	monitor := &fakeAlertMonitor{}
	svc := NewAlertService(store, vault, AlertServiceOptions{
		Agents:              agents,
		Monitor:             monitor,
		Certificates:        certs,
		AllowPrivateTargets: true,
		Now:                 getNow,
		RetryBaseDelay:      time.Millisecond,
	})
	defer func() { _ = svc.Close() }()

	ch, err := svc.CreateChannel(ctx, AlertChannelInput{
		Name:   "Unified Hook",
		Type:   AlertChannelTypeWebhook,
		Events: []string{}, // legacy wildcard subscription
		Config: map[string]any{"url": hook.URL},
	})
	if err != nil {
		t.Fatalf("CreateChannel failed: %v", err)
	}

	offlineRule, err := svc.CreateRule(ctx, AlertRuleInput{
		Name:           "Offline > 2m",
		TriggerType:    AlertEventNodeOffline,
		Condition:      &AlertRuleCondition{DurationSeconds: intPtr(120)},
		Scope:          &AlertRuleScope{Mode: AlertRuleScopeNodes, NodeIDs: []string{"edge-1"}},
		Severity:       "critical",
		ChannelIDs:     []string{ch.ID},
		NotifyRecovery: boolPtr(true),
	})
	if err != nil {
		t.Fatalf("CreateRule offline failed: %v", err)
	}

	certRule, err := svc.CreateRule(ctx, AlertRuleInput{
		Name:        "Cert <= 7d",
		TriggerType: AlertEventCertExpiring,
		Condition:   &AlertRuleCondition{DaysBeforeExpiry: intPtr(7)},
		Scope:       &AlertRuleScope{Mode: AlertRuleScopeAll},
		Severity:    "warning",
		ChannelIDs:  []string{ch.ID},
	})
	if err != nil {
		t.Fatalf("CreateRule cert failed: %v", err)
	}

	trafficRule, err := svc.CreateRule(ctx, AlertRuleInput{
		Name:        "Traffic >= 90%",
		TriggerType: AlertEventTrafficQuotaWarning,
		Condition:   &AlertRuleCondition{ThresholdPercent: float64Ptr(90)},
		Scope:       &AlertRuleScope{Mode: AlertRuleScopeAll},
		Severity:    "warning",
		ChannelIDs:  []string{ch.ID},
	})
	if err != nil {
		t.Fatalf("CreateRule traffic failed: %v", err)
	}

	// --- Node offline grace duration ---
	agents.Set([]AgentSummary{{ID: "edge-1", Name: "Edge One", Status: "online"}})
	if err := svc.CheckNodes(ctx); err != nil {
		t.Fatalf("initial CheckNodes failed: %v", err)
	}
	// Node goes offline: CheckNodes emits immediate node.offline, but grace rule owns channel -> suppressed!
	agents.Set([]AgentSummary{{ID: "edge-1", Name: "Edge One", Status: "offline"}})
	if err := svc.CheckNodes(ctx); err != nil {
		t.Fatalf("CheckNodes offline failed: %v", err)
	}
	_ = svc.WaitIdle(ctx)
	if err := svc.CheckAlertRules(ctx); err != nil {
		t.Fatalf("CheckAlertRules t=0 failed: %v", err)
	}
	deliveries, _ := svc.ListDeliveries(ctx, AlertDeliveryQuery{EventType: AlertEventNodeOffline})
	if len(deliveries) != 0 {
		t.Fatalf("expected 0 offline deliveries before grace duration, got %+v", deliveries)
	}
	// After 120s still offline -> fires via grace rule
	now = now.Add(120 * time.Second)
	if err := svc.CheckAlertRules(ctx); err != nil {
		t.Fatalf("CheckAlertRules t=120s failed: %v", err)
	}
	deliveries, _ = svc.ListDeliveries(ctx, AlertDeliveryQuery{RuleID: offlineRule.ID})
	if len(deliveries) != 1 || deliveries[0].EventType != AlertEventNodeOffline {
		t.Fatalf("expected 1 offline delivery after grace duration, got %+v", deliveries)
	}
	// Back online -> fires recovery
	agents.Set([]AgentSummary{{ID: "edge-1", Name: "Edge One", Status: "online"}})
	now = now.Add(30 * time.Second)
	if err := svc.CheckAlertRules(ctx); err != nil {
		t.Fatalf("CheckAlertRules recover failed: %v", err)
	}
	deliveries, _ = svc.ListDeliveries(ctx, AlertDeliveryQuery{RuleID: offlineRule.ID})
	if len(deliveries) != 2 || deliveries[0].EventType != AlertEventNodeRecovered {
		t.Fatalf("expected node.recovered after grace offline, got %+v", deliveries)
	}

	// --- Custom certificate expiry days (7d) ---
	certs.Set([]ManagedCertificate{
		{ID: 10, Domain: "far.example.com", Enabled: true, NotAfter: now.Add(20 * 24 * time.Hour).Format(time.RFC3339)},
		{ID: 11, Domain: "soon.example.com", Enabled: true, NotAfter: now.Add(5 * 24 * time.Hour).Format(time.RFC3339)},
	})
	// Legacy CheckExpiringCertificates (30d) emits for both, but certRule owns channel -> no legacy 30d send!
	if err := svc.CheckExpiringCertificates(ctx); err != nil {
		t.Fatalf("CheckExpiringCertificates failed: %v", err)
	}
	_ = svc.WaitIdle(ctx)
	if err := svc.CheckAlertRules(ctx); err != nil {
		t.Fatalf("CheckAlertRules certs failed: %v", err)
	}
	certDeliveries, _ := svc.ListDeliveries(ctx, AlertDeliveryQuery{EventType: AlertEventCertExpiring})
	if len(certDeliveries) != 1 || certDeliveries[0].TargetID != "11" || certDeliveries[0].RuleID != certRule.ID {
		t.Fatalf("expected only cert #11 (5d <= 7d) via certRule, got %+v", certDeliveries)
	}

	// --- Custom traffic quota threshold (90%) ---
	quota := int64(1000)
	monitor.Set(AgentMonitorSnapshot{
		Agents: []AgentMonitorAgent{
			{ID: "edge-1", Name: "Edge One", Status: "online", Traffic: &AgentMonitorTraffic{UsedBytes: 820, MonthlyQuotaBytes: &quota}},
		},
	})
	// Legacy TrafficService emits at 82%, but trafficRule (90%) owns channel -> suppressed!
	svc.Emit(AlertEvent{
		EventType: AlertEventTrafficQuotaWarning,
		Severity:  "warning",
		TargetID:  "edge-1",
		Title:     "Legacy 80%",
		Summary:   "82%",
	})
	_ = svc.WaitIdle(ctx)
	if err := svc.CheckAlertRules(ctx); err != nil {
		t.Fatalf("CheckAlertRules traffic 82%% failed: %v", err)
	}
	trafficDeliveries, _ := svc.ListDeliveries(ctx, AlertDeliveryQuery{EventType: AlertEventTrafficQuotaWarning})
	if len(trafficDeliveries) != 0 {
		t.Fatalf("expected 0 traffic deliveries at 82%% (< 90%%), got %+v", trafficDeliveries)
	}
	// Reaches 92% -> fires once via trafficRule
	monitor.Set(AgentMonitorSnapshot{
		Agents: []AgentMonitorAgent{
			{ID: "edge-1", Name: "Edge One", Status: "online", Traffic: &AgentMonitorTraffic{UsedBytes: 920, MonthlyQuotaBytes: &quota}},
		},
	})
	if err := svc.CheckAlertRules(ctx); err != nil {
		t.Fatalf("CheckAlertRules traffic 92%% failed: %v", err)
	}
	// Second tick in same cycle -> deduped
	if err := svc.CheckAlertRules(ctx); err != nil {
		t.Fatalf("CheckAlertRules traffic 92%% repeat failed: %v", err)
	}
	trafficDeliveries, _ = svc.ListDeliveries(ctx, AlertDeliveryQuery{RuleID: trafficRule.ID})
	if len(trafficDeliveries) != 1 || trafficDeliveries[0].TargetID != "edge-1" {
		t.Fatalf("expected 1 traffic delivery at 92%%, got %+v", trafficDeliveries)
	}
}

func TestAlertRuleQuietHoursGlobalMuteTestRuleAndZeroDoubleDelivery(t *testing.T) {
	store, vault := newTestAlertRuleStoreAndVault(t)
	ctx := context.Background()

	var ch1Hits, ch2Hits atomic.Int64
	hook1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ch1Hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer hook1.Close()
	hook2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ch2Hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer hook2.Close()

	// Friday 2026-12-25 23:30 UTC
	now := time.Date(2026, 12, 25, 23, 30, 0, 0, time.UTC)
	nowMu := sync.Mutex{}
	getNow := func() time.Time {
		nowMu.Lock()
		defer nowMu.Unlock()
		return now
	}
	setNow := func(t time.Time) {
		nowMu.Lock()
		now = t
		nowMu.Unlock()
	}

	svc := NewAlertService(store, vault, AlertServiceOptions{
		AllowPrivateTargets: true,
		Now:                 getNow,
		RetryBaseDelay:      time.Millisecond,
	})
	defer func() { _ = svc.Close() }()

	// Channel 1: legacy channel NOT bound to any rule
	chLegacy, err := svc.CreateChannel(ctx, AlertChannelInput{
		Name:            "Legacy Only",
		Type:            AlertChannelTypeWebhook,
		Events:          []string{AlertEventCertRenewalFailed},
		Config:          map[string]any{"url": hook1.URL},
		CooldownSeconds: intPtr(0),
	})
	if err != nil {
		t.Fatalf("CreateChannel legacy failed: %v", err)
	}

	// Channel 2: legacy channel ALSO subscribed to cert.renewal_failed AND bound to two overlapping rules
	chManaged, err := svc.CreateChannel(ctx, AlertChannelInput{
		Name:            "Rule Managed",
		Type:            AlertChannelTypeWebhook,
		Events:          []string{AlertEventCertRenewalFailed},
		Config:          map[string]any{"url": hook2.URL},
		CooldownSeconds: intPtr(0),
	})
	if err != nil {
		t.Fatalf("CreateChannel managed failed: %v", err)
	}

	// Rule 1: cross-midnight quiet hours Friday 23:00-07:00 UTC (days=[5])
	rule1, err := svc.CreateRule(ctx, AlertRuleInput{
		Name:            "Cert Renew Critical",
		TriggerType:     AlertEventCertRenewalFailed,
		Scope:           &AlertRuleScope{Mode: AlertRuleScopeAll},
		Severity:        "critical",
		ChannelIDs:      []string{chManaged.ID},
		CooldownSeconds: intPtr(300),
		QuietHours: &AlertRuleQuietHours{
			Enabled:  true,
			Start:    "23:00",
			End:      "07:00",
			Timezone: "UTC",
			Days:     []int{int(time.Friday)},
		},
	})
	if err != nil {
		t.Fatalf("CreateRule rule1 failed: %v", err)
	}

	// Advance clock by 1s so rule1.CreatedAt < rule2.CreatedAt deterministically
	setNow(getNow().Add(time.Second))

	// Rule 2: overlaps rule1 on chManaged without quiet hours (testing cross-midnight on rule1 first by disabling rule2)
	rule2, err := svc.CreateRule(ctx, AlertRuleInput{
		Name:            "Cert Renew Duplicate Guard",
		Enabled:         boolPtr(false),
		TriggerType:     AlertEventCertRenewalFailed,
		Scope:           &AlertRuleScope{Mode: AlertRuleScopeAll},
		Severity:        "warning",
		ChannelIDs:      []string{chManaged.ID},
		CooldownSeconds: intPtr(0),
	})
	if err != nil {
		t.Fatalf("CreateRule rule2 failed: %v", err)
	}

	// 1. Friday 23:30 UTC -> inside cross-midnight quiet hours for rule1:
	//    chManaged is suppressed (AND legacy fallback on chManaged must NOT bypass quiet hours!)
	//    chLegacy (no rule) still receives legacy alert!
	svc.Emit(AlertEvent{
		EventType: AlertEventCertRenewalFailed,
		Severity:  "warning",
		TargetID:  "cert-1",
		Title:     "Cert renew failed",
		Summary:   "ACME error",
	})
	_ = svc.WaitIdle(ctx)
	if ch1Hits.Load() != 1 || ch2Hits.Load() != 0 {
		t.Fatalf("expected legacy=1, managed=0 during quiet hours; got legacy=%d managed=%d", ch1Hits.Load(), ch2Hits.Load())
	}

	// 2. Saturday 02:00 UTC -> STILL inside Friday's cross-midnight 23:00-07:00 window!
	setNow(time.Date(2026, 12, 26, 2, 0, 0, 0, time.UTC))
	if !isInQuietHours(rule1.QuietHours, getNow(), time.UTC) {
		t.Fatalf("expected Saturday 02:00 UTC to be inside Friday 23:00-07:00 quiet window")
	}

	// 3. TestRule MUST bypass quiet hours AND global mute!
	if _, err := svc.SetMute(ctx, AlertMuteInput{DurationSeconds: 10 * 3600, Reason: "Maintenance"}); err != nil {
		t.Fatalf("SetMute failed: %v", err)
	}
	testRes, err := svc.TestRule(ctx, rule1.ID)
	if err != nil || len(testRes.Deliveries) != 1 || testRes.Deliveries[0].Status != "sent" {
		t.Fatalf("TestRule should bypass mute and quiet hours, got res=%+v err=%v", testRes, err)
	}
	if ch2Hits.Load() != 1 {
		t.Fatalf("expected ch2Hits=1 after TestRule, got %d", ch2Hits.Load())
	}

	// 4. Saturday 08:00 UTC (outside quiet hours), still globally muted -> auto alert suppressed
	setNow(time.Date(2026, 12, 26, 8, 0, 0, 0, time.UTC))
	svc.Emit(AlertEvent{
		EventType: AlertEventCertRenewalFailed,
		Severity:  "warning",
		TargetID:  "cert-2",
		Title:     "Muted failure",
		Summary:   "ACME error",
	})
	_ = svc.WaitIdle(ctx)
	if ch2Hits.Load() != 1 {
		t.Fatalf("expected global mute to block automatic rule delivery, got ch2Hits=%d", ch2Hits.Load())
	}

	// 5. Clear global mute, enable overlapping rule2 -> chManaged receives EXACTLY ONE delivery (no double-send from rule2 or legacy fallback!)
	if _, err := svc.ClearMute(ctx); err != nil {
		t.Fatalf("ClearMute failed: %v", err)
	}
	if _, err := svc.UpdateRule(ctx, rule2.ID, AlertRuleInput{
		Name:            rule2.Name,
		Enabled:         boolPtr(true),
		TriggerType:     rule2.TriggerType,
		Scope:           &rule2.Scope,
		Severity:        rule2.Severity,
		ChannelIDs:      rule2.ChannelIDs,
		CooldownSeconds: intPtr(0),
	}); err != nil {
		t.Fatalf("enable rule2 failed: %v", err)
	}
	beforeCh1, beforeCh2 := ch1Hits.Load(), ch2Hits.Load()
	svc.Emit(AlertEvent{
		EventType: AlertEventCertRenewalFailed,
		Severity:  "warning",
		TargetID:  "cert-3",
		Title:     "Live failure",
		Summary:   "ACME error",
	})
	_ = svc.WaitIdle(ctx)
	if ch1Hits.Load()-beforeCh1 != 1 {
		t.Fatalf("expected legacy channel to receive 1 alert, got %d", ch1Hits.Load()-beforeCh1)
	}
	if ch2Hits.Load()-beforeCh2 != 1 {
		t.Fatalf("expected managed channel to receive exactly 1 alert (zero double-delivery), got %d", ch2Hits.Load()-beforeCh2)
	}

	// 6. Repeat within rule1's 300s cooldown (disable rule2 so cooldown on rule1 is isolated) -> suppressed by cooldown
	_, _ = svc.UpdateRule(ctx, rule2.ID, AlertRuleInput{
		Name:            rule2.Name,
		Enabled:         boolPtr(false),
		TriggerType:     rule2.TriggerType,
		Scope:           &rule2.Scope,
		Severity:        rule2.Severity,
		ChannelIDs:      rule2.ChannelIDs,
		CooldownSeconds: intPtr(0),
	})
	beforeCh2 = ch2Hits.Load()
	setNow(getNow().Add(60 * time.Second))
	svc.Emit(AlertEvent{
		EventType: AlertEventCertRenewalFailed,
		Severity:  "warning",
		TargetID:  "cert-3",
		Title:     "Repeat within cooldown",
		Summary:   "ACME error",
	})
	_ = svc.WaitIdle(ctx)
	if ch2Hits.Load() != beforeCh2 {
		t.Fatalf("expected repeat within 300s cooldown to be deduplicated, got +%d", ch2Hits.Load()-beforeCh2)
	}
	// After 300s cooldown -> sends again
	setNow(getNow().Add(301 * time.Second))
	svc.Emit(AlertEvent{
		EventType: AlertEventCertRenewalFailed,
		Severity:  "warning",
		TargetID:  "cert-3",
		Title:     "Repeat after cooldown",
		Summary:   "ACME error",
	})
	_ = svc.WaitIdle(ctx)
	if ch2Hits.Load()-beforeCh2 != 1 {
		t.Fatalf("expected delivery after cooldown expired, got +%d", ch2Hits.Load()-beforeCh2)
	}

	// Keep compiler happy if unused
	_ = chLegacy
}
