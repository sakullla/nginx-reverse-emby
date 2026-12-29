package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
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
func intPtr(v int) *int             { return &v }

func TestAlertRuleValidationAndCRUD(t *testing.T) {
	store, vault := newTestAlertRuleStoreAndVault(t)
	ctx := context.Background()

	svc := NewAlertService(store, vault, AlertServiceOptions{AllowPrivateTargets: true})
	defer func() { _ = svc.Close() }()

	ch, err := svc.CreateChannel(ctx, AlertChannelInput{
		Name:   "Ops Hook",
		Type:   AlertChannelTypeWebhook,
		Config: map[string]any{"url": "http://127.0.0.1:18080/hook"},
	})
	if err != nil {
		t.Fatalf("CreateChannel failed: %v", err)
	}

	invalidCases := []struct {
		name  string
		input AlertRuleInput
	}{
		{
			name:  "missing name",
			input: AlertRuleInput{TriggerType: AlertEventNodeCPUHigh, ChannelIDs: []string{ch.ID}},
		},
		{
			name:  "unsupported trigger",
			input: AlertRuleInput{Name: "bad", TriggerType: "bogus.trigger", ChannelIDs: []string{ch.ID}},
		},
		{
			name:  "missing channels",
			input: AlertRuleInput{Name: "no ch", TriggerType: AlertEventNodeCPUHigh, ChannelIDs: []string{}},
		},
		{
			name:  "nonexistent channel",
			input: AlertRuleInput{Name: "missing ch", TriggerType: AlertEventNodeCPUHigh, ChannelIDs: []string{"alch_missing"}},
		},
		{
			name: "threshold out of range",
			input: AlertRuleInput{
				Name:        "bad threshold",
				TriggerType: AlertEventNodeCPUHigh,
				Condition:   &AlertRuleCondition{ThresholdPercent: float64Ptr(0)},
				ChannelIDs:  []string{ch.ID},
			},
		},
		{
			name: "hysteresis out of range",
			input: AlertRuleInput{
				Name:        "bad hysteresis",
				TriggerType: AlertEventNodeMemoryHigh,
				Condition:   &AlertRuleCondition{ThresholdPercent: float64Ptr(85), HysteresisPercent: float64Ptr(25)},
				ChannelIDs:  []string{ch.ID},
			},
		},
		{
			name: "negative duration",
			input: AlertRuleInput{
				Name:        "bad duration",
				TriggerType: AlertEventNodeOffline,
				Condition:   &AlertRuleCondition{DurationSeconds: intPtr(-5)},
				ChannelIDs:  []string{ch.ID},
			},
		},
		{
			name: "invalid cert days",
			input: AlertRuleInput{
				Name:        "bad cert days",
				TriggerType: AlertEventCertExpiring,
				Condition:   &AlertRuleCondition{DaysBeforeExpiry: intPtr(400)},
				ChannelIDs:  []string{ch.ID},
			},
		},
		{
			name: "empty nodes scope",
			input: AlertRuleInput{
				Name:        "empty nodes",
				TriggerType: AlertEventNodeCPUHigh,
				Scope:       &AlertRuleScope{Mode: AlertRuleScopeNodes},
				ChannelIDs:  []string{ch.ID},
			},
		},
		{
			name: "invalid quiet hours clock",
			input: AlertRuleInput{
				Name:        "bad quiet",
				TriggerType: AlertEventNodeCPUHigh,
				QuietHours:  &AlertRuleQuietHours{Enabled: true, Start: "25:00", End: "07:00"},
				ChannelIDs:  []string{ch.ID},
			},
		},
		{
			name: "equal quiet hours start end",
			input: AlertRuleInput{
				Name:        "same quiet",
				TriggerType: AlertEventNodeCPUHigh,
				QuietHours:  &AlertRuleQuietHours{Enabled: true, Start: "23:00", End: "23:00"},
				ChannelIDs:  []string{ch.ID},
			},
		},
		{
			name: "invalid timezone",
			input: AlertRuleInput{
				Name:        "bad tz",
				TriggerType: AlertEventNodeCPUHigh,
				QuietHours:  &AlertRuleQuietHours{Enabled: true, Start: "23:00", End: "07:00", Timezone: "Mars/Olympus"},
				ChannelIDs:  []string{ch.ID},
			},
		},
	}

	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := svc.CreateRule(ctx, tc.input); !errors.Is(err, ErrInvalidArgument) {
				t.Fatalf("expected ErrInvalidArgument for %s, got %v", tc.name, err)
			}
		})
	}

	created, err := svc.CreateRule(ctx, AlertRuleInput{
		Name:            "CPU > 85% for 2m",
		Description:     "High CPU on edge nodes",
		TriggerType:     AlertEventNodeCPUHigh,
		Condition:       &AlertRuleCondition{ThresholdPercent: float64Ptr(85), DurationSeconds: intPtr(120)},
		Scope:           &AlertRuleScope{Mode: AlertRuleScopeNodes, NodeIDs: []string{"edge-1"}},
		Severity:        "critical",
		ChannelIDs:      []string{ch.ID},
		CooldownSeconds: intPtr(180),
		NotifyRecovery:  boolPtr(true),
		QuietHours:      &AlertRuleQuietHours{Enabled: true, Start: "23:00", End: "07:00", Timezone: "UTC", Days: []int{0, 6}},
	})
	if err != nil {
		t.Fatalf("CreateRule failed: %v", err)
	}
	if created.ID == "" || created.Condition.HysteresisPercent == nil || *created.Condition.HysteresisPercent != 5 {
		t.Fatalf("expected default 5%% hysteresis and generated ID, got %+v", created)
	}

	got, err := svc.GetRule(ctx, created.ID)
	if err != nil || got.Name != "CPU > 85% for 2m" {
		t.Fatalf("GetRule failed: got=%+v err=%v", got, err)
	}

	updated, err := svc.UpdateRule(ctx, created.ID, AlertRuleInput{
		Name:        "CPU > 90% for 2m",
		Enabled:     boolPtr(false),
		TriggerType: AlertEventNodeCPUHigh,
		Condition:   &AlertRuleCondition{ThresholdPercent: float64Ptr(90), DurationSeconds: intPtr(120)},
		Scope:       &AlertRuleScope{Mode: AlertRuleScopeNodes, NodeIDs: []string{"edge-1"}},
		Severity:    "warning",
		ChannelIDs:  []string{ch.ID},
	})
	if err != nil || updated.Enabled || updated.Name != "CPU > 90% for 2m" {
		t.Fatalf("UpdateRule failed: got=%+v err=%v", updated, err)
	}

	list, err := svc.ListRules(ctx)
	if err != nil || len(list) != 1 {
		t.Fatalf("ListRules expected 1 rule, got %+v err=%v", list, err)
	}

	if err := svc.DeleteRule(ctx, created.ID); err != nil {
		t.Fatalf("DeleteRule failed: %v", err)
	}
	if _, err := svc.GetRule(ctx, created.ID); !errors.Is(err, ErrAlertRuleNotFound) {
		t.Fatalf("expected ErrAlertRuleNotFound after delete, got %v", err)
	}
}

func TestAlertRuleResourceThresholdsDurationHysteresisAndRestartPersistence(t *testing.T) {
	store, vault := newTestAlertRuleStoreAndVault(t)
	ctx := context.Background()

	var received []map[string]any
	var recMu sync.Mutex
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		recMu.Lock()
		received = append(received, body)
		recMu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer hook.Close()

	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	nowMu := sync.Mutex{}
	getNow := func() time.Time {
		nowMu.Lock()
		defer nowMu.Unlock()
		return now
	}
	advance := func(d time.Duration) {
		nowMu.Lock()
		now = now.Add(d)
		nowMu.Unlock()
	}

	monitor := &fakeAlertMonitor{}
	svc := NewAlertService(store, vault, AlertServiceOptions{
		Monitor:             monitor,
		AllowPrivateTargets: true,
		Now:                 getNow,
		RetryBaseDelay:      time.Millisecond,
	})
	defer func() { _ = svc.Close() }()

	ch, err := svc.CreateChannel(ctx, AlertChannelInput{
		Name:   "Resource Hook",
		Type:   AlertChannelTypeWebhook,
		Config: map[string]any{"url": hook.URL},
	})
	if err != nil {
		t.Fatalf("CreateChannel failed: %v", err)
	}

	cpuRule, err := svc.CreateRule(ctx, AlertRuleInput{
		Name:            "High CPU",
		TriggerType:     AlertEventNodeCPUHigh,
		Condition:       &AlertRuleCondition{ThresholdPercent: float64Ptr(85), DurationSeconds: intPtr(120), HysteresisPercent: float64Ptr(5)},
		Scope:           &AlertRuleScope{Mode: AlertRuleScopeTags, Tags: []string{"prod"}},
		Severity:        "critical",
		ChannelIDs:      []string{ch.ID},
		CooldownSeconds: intPtr(60),
		NotifyRecovery:  boolPtr(true),
	})
	if err != nil {
		t.Fatalf("CreateRule cpu failed: %v", err)
	}

	// Memory and disk immediate rules to verify all 3 metrics
	_, err = svc.CreateRule(ctx, AlertRuleInput{
		Name:           "High Memory",
		TriggerType:    AlertEventNodeMemoryHigh,
		Condition:      &AlertRuleCondition{ThresholdPercent: float64Ptr(90), DurationSeconds: intPtr(0)},
		Scope:          &AlertRuleScope{Mode: AlertRuleScopeAll},
		Severity:       "warning",
		ChannelIDs:     []string{ch.ID},
		NotifyRecovery: boolPtr(false),
	})
	if err != nil {
		t.Fatalf("CreateRule mem failed: %v", err)
	}
	_, err = svc.CreateRule(ctx, AlertRuleInput{
		Name:           "High Disk",
		TriggerType:    AlertEventNodeDiskHigh,
		Condition:      &AlertRuleCondition{ThresholdPercent: float64Ptr(80), DurationSeconds: intPtr(0)},
		Scope:          &AlertRuleScope{Mode: AlertRuleScopeNodes, NodeIDs: []string{"edge-1"}},
		Severity:       "critical",
		ChannelIDs:     []string{ch.ID},
		NotifyRecovery: boolPtr(true),
	})
	if err != nil {
		t.Fatalf("CreateRule disk failed: %v", err)
	}

	// 1. Transient CPU spike (90% then drops to 50% before 120s) -> NO alert
	monitor.Set(AgentMonitorSnapshot{
		Agents: []AgentMonitorAgent{
			{ID: "edge-1", Name: "Tokyo Edge", Status: "online", Tags: []string{"prod"}, Metrics: AgentMonitorMetrics{CPUUsagePercent: float64Ptr(90), MemoryUsagePercent: float64Ptr(40), DiskUsagePercent: float64Ptr(50)}},
			{ID: "edge-staging", Name: "Staging", Status: "online", Tags: []string{"staging"}, Metrics: AgentMonitorMetrics{CPUUsagePercent: float64Ptr(99)}},
			{ID: "edge-offline", Name: "Offline Node", Status: "offline", Tags: []string{"prod"}, Metrics: AgentMonitorMetrics{CPUUsagePercent: float64Ptr(99)}},
			{ID: "edge-nil", Name: "Nil Metrics", Status: "online", Tags: []string{"prod"}, Metrics: AgentMonitorMetrics{}},
		},
	})
	if err := svc.CheckAlertRules(ctx); err != nil {
		t.Fatalf("CheckAlertRules spike-1 failed: %v", err)
	}
	advance(60 * time.Second)
	monitor.Set(AgentMonitorSnapshot{
		Agents: []AgentMonitorAgent{
			{ID: "edge-1", Name: "Tokyo Edge", Status: "online", Tags: []string{"prod"}, Metrics: AgentMonitorMetrics{CPUUsagePercent: float64Ptr(50), MemoryUsagePercent: float64Ptr(40), DiskUsagePercent: float64Ptr(50)}},
		},
	})
	if err := svc.CheckAlertRules(ctx); err != nil {
		t.Fatalf("CheckAlertRules spike-drop failed: %v", err)
	}
	deliveries, _ := svc.ListDeliveries(ctx, AlertDeliveryQuery{RuleID: cpuRule.ID})
	if len(deliveries) != 0 {
		t.Fatalf("transient spike should not fire, got %+v", deliveries)
	}

	// 2. Sustained CPU breach >= 120s -> fires once
	monitor.Set(AgentMonitorSnapshot{
		Agents: []AgentMonitorAgent{
			{ID: "edge-1", Name: "Tokyo Edge", Status: "online", Tags: []string{"prod"}, Metrics: AgentMonitorMetrics{CPUUsagePercent: float64Ptr(88), MemoryUsagePercent: float64Ptr(92), DiskUsagePercent: float64Ptr(85)}},
		},
	})
	if err := svc.CheckAlertRules(ctx); err != nil {
		t.Fatalf("CheckAlertRules breach-start failed: %v", err)
	}
	advance(120 * time.Second)
	if err := svc.CheckAlertRules(ctx); err != nil {
		t.Fatalf("CheckAlertRules breach-fire failed: %v", err)
	}

	cpuDeliveries, _ := svc.ListDeliveries(ctx, AlertDeliveryQuery{RuleID: cpuRule.ID})
	if len(cpuDeliveries) != 1 || cpuDeliveries[0].EventType != AlertEventNodeCPUHigh || cpuDeliveries[0].Severity != "critical" {
		t.Fatalf("expected 1 critical cpu_high delivery, got %+v", cpuDeliveries)
	}
	// Verify runtime firing_count = 1
	gotRule, err := svc.GetRule(ctx, cpuRule.ID)
	if err != nil || gotRule.FiringCount != 1 || gotRule.LastTriggeredAt == "" {
		t.Fatalf("expected firing_count=1 and last_triggered_at, got %+v err=%v", gotRule, err)
	}

	// 3. Restart control plane while firing -> must NOT re-fire!
	restarted := NewAlertService(store, vault, AlertServiceOptions{
		Monitor:             monitor,
		AllowPrivateTargets: true,
		Now:                 getNow,
		RetryBaseDelay:      time.Millisecond,
	})
	defer func() { _ = restarted.Close() }()
	advance(300 * time.Second)
	if err := restarted.CheckAlertRules(ctx); err != nil {
		t.Fatalf("restarted CheckAlertRules failed: %v", err)
	}
	cpuDeliveries, _ = restarted.ListDeliveries(ctx, AlertDeliveryQuery{RuleID: cpuRule.ID})
	if len(cpuDeliveries) != 1 {
		t.Fatalf("expected no duplicate fire across restart, got %d deliveries", len(cpuDeliveries))
	}

	// 4. Hysteresis deadband: CPU drops to 82% (> 85 - 5 = 80%) -> stays firing, NO recovery
	monitor.Set(AgentMonitorSnapshot{
		Agents: []AgentMonitorAgent{
			{ID: "edge-1", Name: "Tokyo Edge", Status: "online", Tags: []string{"prod"}, Metrics: AgentMonitorMetrics{CPUUsagePercent: float64Ptr(82), MemoryUsagePercent: float64Ptr(50), DiskUsagePercent: float64Ptr(70)}},
		},
	})
	advance(30 * time.Second)
	if err := restarted.CheckAlertRules(ctx); err != nil {
		t.Fatalf("CheckAlertRules hysteresis failed: %v", err)
	}
	cpuDeliveries, _ = restarted.ListDeliveries(ctx, AlertDeliveryQuery{RuleID: cpuRule.ID})
	if len(cpuDeliveries) != 1 {
		t.Fatalf("expected hysteresis deadband to suppress premature recovery, got %+v", cpuDeliveries)
	}

	// 5. CPU drops to 79% (<= 80%) -> transitions to ok and sends node.cpu_recovered
	monitor.Set(AgentMonitorSnapshot{
		Agents: []AgentMonitorAgent{
			{ID: "edge-1", Name: "Tokyo Edge", Status: "online", Tags: []string{"prod"}, Metrics: AgentMonitorMetrics{CPUUsagePercent: float64Ptr(79), MemoryUsagePercent: float64Ptr(50), DiskUsagePercent: float64Ptr(70)}},
		},
	})
	advance(30 * time.Second)
	if err := restarted.CheckAlertRules(ctx); err != nil {
		t.Fatalf("CheckAlertRules recover failed: %v", err)
	}
	cpuDeliveries, _ = restarted.ListDeliveries(ctx, AlertDeliveryQuery{RuleID: cpuRule.ID})
	if len(cpuDeliveries) != 2 || cpuDeliveries[0].EventType != AlertEventNodeCPURecovered || cpuDeliveries[0].Severity != "info" {
		t.Fatalf("expected cpu_recovered delivery, got %+v", cpuDeliveries)
	}
	gotRule, _ = restarted.GetRule(ctx, cpuRule.ID)
	if gotRule.FiringCount != 0 {
		t.Fatalf("expected firing_count=0 after recovery, got %d", gotRule.FiringCount)
	}

	// Verify memory rule (notify_recovery=false) fired once and did NOT send recovery
	memDeliveries, _ := restarted.ListDeliveries(ctx, AlertDeliveryQuery{EventType: AlertEventNodeMemoryHigh})
	memRecDeliveries, _ := restarted.ListDeliveries(ctx, AlertDeliveryQuery{EventType: AlertEventNodeMemoryRecovered})
	if len(memDeliveries) != 1 || len(memRecDeliveries) != 0 {
		t.Fatalf("expected 1 mem_high and 0 mem_recovered, got high=%d rec=%d", len(memDeliveries), len(memRecDeliveries))
	}
	// Verify disk rule fired and recovered
	diskDeliveries, _ := restarted.ListDeliveries(ctx, AlertDeliveryQuery{EventType: AlertEventNodeDiskHigh})
	diskRecDeliveries, _ := restarted.ListDeliveries(ctx, AlertDeliveryQuery{EventType: AlertEventNodeDiskRecovered})
	if len(diskDeliveries) != 1 || len(diskRecDeliveries) != 1 {
		t.Fatalf("expected 1 disk_high and 1 disk_recovered, got high=%d rec=%d", len(diskDeliveries), len(diskRecDeliveries))
	}
}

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

func TestAlertRuleScopeFilteringForServicesNodesAndTags(t *testing.T) {
	store, vault := newTestAlertRuleStoreAndVault(t)
	ctx := context.Background()

	// Seed two services with different IDs, agents, and tags
	if err := store.SaveServices(ctx, []storage.Service{
		{ID: 101, Kind: storage.ServiceKindWeb, Name: "Prod Web", EntryAgentID: "edge-a", ServiceAgentID: "edge-a", Tags: []string{"prod", "web"}, Enabled: true},
		{ID: 102, Kind: storage.ServiceKindWeb, Name: "Dev Web", EntryAgentID: "edge-b", ServiceAgentID: "edge-b", Tags: []string{"dev"}, Enabled: true},
	}); err != nil {
		t.Fatalf("SaveServices failed: %v", err)
	}

	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer hook.Close()

	svc := NewAlertService(store, vault, AlertServiceOptions{
		AllowPrivateTargets: true,
		RetryBaseDelay:      time.Millisecond,
	})
	defer func() { _ = svc.Close() }()

	chSvc, err := svc.CreateChannel(ctx, AlertChannelInput{
		Name:   "Service Scope Hook",
		Type:   AlertChannelTypeWebhook,
		Events: []string{AlertEventPKIAlert}, // does not subscribe to backend_unhealthy via legacy
		Config: map[string]any{"url": hook.URL},
	})
	if err != nil {
		t.Fatalf("CreateChannel failed: %v", err)
	}
	chTag, err := svc.CreateChannel(ctx, AlertChannelInput{
		Name:   "Tag Scope Hook",
		Type:   AlertChannelTypeWebhook,
		Events: []string{AlertEventPKIAlert},
		Config: map[string]any{"url": hook.URL},
	})
	if err != nil {
		t.Fatalf("CreateChannel tag failed: %v", err)
	}

	svcRule, err := svc.CreateRule(ctx, AlertRuleInput{
		Name:            "Service 101 Only",
		TriggerType:     AlertEventBackendUnhealthy,
		Scope:           &AlertRuleScope{Mode: AlertRuleScopeServices, ServiceIDs: []int{101}},
		Severity:        "critical",
		ChannelIDs:      []string{chSvc.ID},
		CooldownSeconds: intPtr(0),
	})
	if err != nil {
		t.Fatalf("CreateRule svcRule failed: %v", err)
	}
	tagRule, err := svc.CreateRule(ctx, AlertRuleInput{
		Name:            "Prod Tag Services",
		TriggerType:     AlertEventBackendUnhealthy,
		Scope:           &AlertRuleScope{Mode: AlertRuleScopeTags, Tags: []string{"prod"}},
		Severity:        "warning",
		ChannelIDs:      []string{chTag.ID},
		CooldownSeconds: intPtr(0),
	})
	if err != nil {
		t.Fatalf("CreateRule tagRule failed: %v", err)
	}

	// Emit for service 102 (dev, edge-b) -> neither rule matches
	svc.Emit(AlertEvent{
		EventType: AlertEventBackendUnhealthy,
		Severity:  "critical",
		TargetID:  "102",
		DedupKey:  "service.backend_unhealthy:1:evt-102",
		Title:     "Dev backend down",
		Details:   map[string]any{"service_id": 102, "agent_id": "edge-b"},
	})
	// Emit for service 101 (prod, edge-a) -> both rules match
	svc.Emit(AlertEvent{
		EventType: AlertEventBackendUnhealthy,
		Severity:  "critical",
		TargetID:  "101",
		DedupKey:  "service.backend_unhealthy:1:evt-101",
		Title:     "Prod backend down",
		Details:   map[string]any{"service_id": 101, "agent_id": "edge-a"},
	})
	_ = svc.WaitIdle(ctx)

	svcDels, _ := svc.ListDeliveries(ctx, AlertDeliveryQuery{RuleID: svcRule.ID})
	if len(svcDels) != 1 || svcDels[0].TargetID != "101" {
		t.Fatalf("expected 1 delivery for service 101 on svcRule, got %+v", svcDels)
	}
	tagDels, _ := svc.ListDeliveries(ctx, AlertDeliveryQuery{RuleID: tagRule.ID})
	if len(tagDels) != 1 || tagDels[0].TargetID != "101" {
		t.Fatalf("expected 1 delivery for service 101 on tagRule, got %+v", tagDels)
	}
}

func TestAlertRuleOverlapQuietHoursAndCooldownDoNotBlockActiveRule(t *testing.T) {
	store, vault := newTestAlertRuleStoreAndVault(t)
	ctx := context.Background()

	var hits atomic.Int64
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer hook.Close()

	now := time.Date(2026, 12, 26, 23, 30, 0, 0, time.UTC)
	nowMu := sync.Mutex{}
	getNow := func() time.Time {
		nowMu.Lock()
		defer nowMu.Unlock()
		return now
	}
	setNow := func(next time.Time) {
		nowMu.Lock()
		now = next
		nowMu.Unlock()
	}

	svc := NewAlertService(store, vault, AlertServiceOptions{
		AllowPrivateTargets: true,
		Now:                 getNow,
		RetryBaseDelay:      time.Millisecond,
	})
	defer func() { _ = svc.Close() }()

	ch, err := svc.CreateChannel(ctx, AlertChannelInput{
		Name:            "Shared Hook",
		Type:            AlertChannelTypeWebhook,
		Events:          []string{AlertEventCertRenewalFailed},
		Config:          map[string]any{"url": hook.URL},
		CooldownSeconds: intPtr(0),
	})
	if err != nil {
		t.Fatalf("CreateChannel failed: %v", err)
	}

	// Rule A is created FIRST and has quiet hours 23:00-07:00 + 600s cooldown
	ruleA, err := svc.CreateRule(ctx, AlertRuleInput{
		Name:            "Rule A Quiet+Cooldown",
		TriggerType:     AlertEventCertRenewalFailed,
		Scope:           &AlertRuleScope{Mode: AlertRuleScopeAll},
		Severity:        "warning",
		ChannelIDs:      []string{ch.ID},
		CooldownSeconds: intPtr(600),
		QuietHours:      &AlertRuleQuietHours{Enabled: true, Start: "23:00", End: "07:00", Timezone: "UTC"},
	})
	if err != nil {
		t.Fatalf("CreateRule A failed: %v", err)
	}
	setNow(getNow().Add(time.Second))

	// Rule B is created SECOND and is active 24/7 with 0s cooldown
	ruleB, err := svc.CreateRule(ctx, AlertRuleInput{
		Name:            "Rule B Always Active",
		TriggerType:     AlertEventCertRenewalFailed,
		Scope:           &AlertRuleScope{Mode: AlertRuleScopeAll},
		Severity:        "critical",
		ChannelIDs:      []string{ch.ID},
		CooldownSeconds: intPtr(0),
	})
	if err != nil {
		t.Fatalf("CreateRule B failed: %v", err)
	}

	// 1. During Rule A's quiet hours (23:30 UTC), Rule B MUST STILL deliver!
	svc.Emit(AlertEvent{
		EventType: AlertEventCertRenewalFailed,
		TargetID:  "cert-overlap-1",
		Title:     "Overlap quiet test",
	})
	_ = svc.WaitIdle(ctx)
	if hits.Load() != 1 {
		t.Fatalf("expected active Rule B to deliver while Rule A is in quiet hours, got hits=%d", hits.Load())
	}
	bDels, _ := svc.ListDeliveries(ctx, AlertDeliveryQuery{RuleID: ruleB.ID, Status: "sent"})
	if len(bDels) != 1 {
		t.Fatalf("expected 1 sent delivery from Rule B, got %+v", bDels)
	}

	// 2. Outside Rule A's quiet hours (10:00 UTC): both active -> Rule A sends ONCE, Rule B deduplicated (zero double-delivery)
	setNow(time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC))
	before := hits.Load()
	svc.Emit(AlertEvent{
		EventType: AlertEventCertRenewalFailed,
		TargetID:  "cert-overlap-2",
		Title:     "Overlap both active",
	})
	_ = svc.WaitIdle(ctx)
	if hits.Load()-before != 1 {
		t.Fatalf("expected exactly 1 delivery when both rules active, got +%d", hits.Load()-before)
	}
	aDels, _ := svc.ListDeliveries(ctx, AlertDeliveryQuery{RuleID: ruleA.ID, Status: "sent"})
	if len(aDels) != 1 {
		t.Fatalf("expected Rule A to send first, got %+v", aDels)
	}

	// 3. 30s later for same target: Rule A is in 600s cooldown -> Rule B (0s cooldown) MUST NOT be blocked by Rule A's cooldown!
	setNow(getNow().Add(30 * time.Second))
	before = hits.Load()
	svc.Emit(AlertEvent{
		EventType: AlertEventCertRenewalFailed,
		TargetID:  "cert-overlap-2",
		Title:     "Overlap cooldown test",
	})
	_ = svc.WaitIdle(ctx)
	if hits.Load()-before != 1 {
		t.Fatalf("expected active Rule B to deliver while Rule A is in cooldown, got +%d", hits.Load()-before)
	}
}

func TestAlertRuleHealthEventsPreserveAffectedServices(t *testing.T) {
	store, vault := newTestAlertRuleStoreAndVault(t)
	ctx := context.Background()

	if err := store.SaveServices(ctx, []storage.Service{
		{
			ID:             101,
			Kind:           storage.ServiceKindWeb,
			Name:           "Prod Media",
			EntryAgentID:   "edge-a",
			ServiceAgentID: "edge-a",
			Enabled:        true,
		},
	}); err != nil {
		t.Fatalf("SaveServices failed: %v", err)
	}
	savedServices, err := store.ListServices(ctx)
	if err != nil || len(savedServices) != 1 {
		t.Fatalf("ListServices failed: %+v err=%v", savedServices, err)
	}
	gen, _, _ := strings.Cut(savedServices[0].ConfigVersion, ".")
	if gen == "" {
		t.Fatalf("expected non-empty service generation, got ConfigVersion=%q", savedServices[0].ConfigVersion)
	}

	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer hook.Close()

	svc := NewAlertService(store, vault, AlertServiceOptions{
		AllowPrivateTargets: true,
		RetryBaseDelay:      time.Millisecond,
	})
	defer func() { _ = svc.Close() }()

	ch1, err := svc.CreateChannel(ctx, AlertChannelInput{
		Name:   "Cooldown Hook",
		Type:   AlertChannelTypeWebhook,
		Events: []string{AlertEventPKIAlert},
		Config: map[string]any{"url": hook.URL},
	})
	if err != nil {
		t.Fatalf("CreateChannel 1 failed: %v", err)
	}
	ch2, err := svc.CreateChannel(ctx, AlertChannelInput{
		Name:   "Zero Cooldown Hook",
		Type:   AlertChannelTypeWebhook,
		Events: []string{AlertEventPKIAlert},
		Config: map[string]any{"url": hook.URL},
	})
	if err != nil {
		t.Fatalf("CreateChannel 2 failed: %v", err)
	}

	ruleWithCooldown, err := svc.CreateRule(ctx, AlertRuleInput{
		Name:            "Backend Down Cooldown",
		TriggerType:     AlertEventBackendUnhealthy,
		Scope:           &AlertRuleScope{Mode: AlertRuleScopeServices, ServiceIDs: []int{101}},
		Severity:        "critical",
		ChannelIDs:      []string{ch1.ID},
		CooldownSeconds: intPtr(300),
		NotifyRecovery:  boolPtr(true),
	})
	if err != nil {
		t.Fatalf("CreateRule cooldown failed: %v", err)
	}
	ruleNoCooldown, err := svc.CreateRule(ctx, AlertRuleInput{
		Name:            "Backend Down Immediate",
		TriggerType:     AlertEventBackendUnhealthy,
		Scope:           &AlertRuleScope{Mode: AlertRuleScopeServices, ServiceIDs: []int{101}},
		Severity:        "critical",
		ChannelIDs:      []string{ch2.ID},
		CooldownSeconds: intPtr(0),
		NotifyRecovery:  boolPtr(true),
	})
	if err != nil {
		t.Fatalf("CreateRule no-cooldown failed: %v", err)
	}

	svc.Emit(AlertEvent{
		EventType: AlertEventBackendUnhealthy,
		Severity:  "critical",
		TargetID:  "101",
		DedupKey:  "service.backend_unhealthy:" + gen + ":evt-1",
		DedupOnce: true,
		Title:     "服务后端异常",
		Details:   map[string]any{"service_id": 101, "agent_id": "edge-a"},
	})
	svc.Emit(AlertEvent{
		EventType: AlertEventBackendRecovered,
		Severity:  "info",
		TargetID:  "101",
		DedupKey:  "service.backend_recovered:" + gen + ":evt-2",
		DedupOnce: true,
		Title:     "服务后端恢复",
		Details:   map[string]any{"service_id": 101, "agent_id": "edge-a"},
	})
	// Mismatched generation must NOT bind to service 101
	svc.Emit(AlertEvent{
		EventType: AlertEventBackendUnhealthy,
		Severity:  "critical",
		TargetID:  "101",
		DedupKey:  "service.backend_unhealthy:stale-gen-99:evt-stale",
		DedupOnce: true,
		Title:     "旧代次异常",
		Details:   map[string]any{"service_id": 101, "agent_id": "edge-a"},
	})
	_ = svc.WaitIdle(ctx)

	page, err := svc.QueryDeliveries(ctx, AlertDeliveryQuery{ServiceID: 101})
	if err != nil {
		t.Fatalf("QueryDeliveries(service_id=101) failed: %v", err)
	}
	// Expect 4 deliveries: unhealthy+recovered on ruleWithCooldown (gen42) + unhealthy+recovered on ruleNoCooldown (gen42).
	// The gen99 event must NOT attach AffectedServices for service 101.
	if page.Total != 4 || len(page.Deliveries) != 4 {
		t.Fatalf("expected 4 deliveries with AffectedServices for service 101, got total=%d deliveries=%+v", page.Total, page.Deliveries)
	}
	seenRules := map[string]int{}
	for _, d := range page.Deliveries {
		if len(d.AffectedServices) != 1 || d.AffectedServices[0].ID != 101 {
			t.Fatalf("missing AffectedServices on delivery %+v", d)
		}
		seenRules[d.RuleID]++
	}
	if seenRules[ruleWithCooldown.ID] != 2 || seenRules[ruleNoCooldown.ID] != 2 {
		t.Fatalf("expected 2 deliveries per rule (unhealthy+recovered), got %+v", seenRules)
	}
}

func TestAlertRuleResourcePendingResetsOnOfflineOrNilMetric(t *testing.T) {
	store, vault := newTestAlertRuleStoreAndVault(t)
	ctx := context.Background()

	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer hook.Close()

	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	getNow := func() time.Time { return now }

	monitor := &fakeAlertMonitor{}
	svc := NewAlertService(store, vault, AlertServiceOptions{
		Monitor:             monitor,
		AllowPrivateTargets: true,
		Now:                 getNow,
		RetryBaseDelay:      time.Millisecond,
	})
	defer func() { _ = svc.Close() }()

	ch, err := svc.CreateChannel(ctx, AlertChannelInput{
		Name:   "Pending Reset Hook",
		Type:   AlertChannelTypeWebhook,
		Config: map[string]any{"url": hook.URL},
	})
	if err != nil {
		t.Fatalf("CreateChannel failed: %v", err)
	}
	rule, err := svc.CreateRule(ctx, AlertRuleInput{
		Name:        "CPU > 85% for 2m",
		TriggerType: AlertEventNodeCPUHigh,
		Condition:   &AlertRuleCondition{ThresholdPercent: float64Ptr(85), DurationSeconds: intPtr(120)},
		Scope:       &AlertRuleScope{Mode: AlertRuleScopeAll},
		Severity:    "warning",
		ChannelIDs:  []string{ch.ID},
	})
	if err != nil {
		t.Fatalf("CreateRule failed: %v", err)
	}

	// t=0: breach starts -> pending
	monitor.Set(AgentMonitorSnapshot{
		Agents: []AgentMonitorAgent{{ID: "edge-1", Name: "Edge 1", Status: "online", Metrics: AgentMonitorMetrics{CPUUsagePercent: float64Ptr(92)}}},
	})
	_ = svc.CheckAlertRules(ctx)

	// t=60s: node goes offline -> pending MUST reset to ok
	now = now.Add(60 * time.Second)
	monitor.Set(AgentMonitorSnapshot{
		Agents: []AgentMonitorAgent{{ID: "edge-1", Name: "Edge 1", Status: "offline", Metrics: AgentMonitorMetrics{CPUUsagePercent: float64Ptr(92)}}},
	})
	_ = svc.CheckAlertRules(ctx)
	states, _ := store.ListAlertRuleStates(ctx, rule.ID)
	if len(states) != 1 || states[0].State != "ok" || states[0].FirstBreachedAt != nil {
		t.Fatalf("expected pending state reset to ok when offline, got %+v", states)
	}

	// t=130s: back online at 92% -> fresh pending (must NOT fire immediately using old t=0!)
	now = now.Add(70 * time.Second)
	monitor.Set(AgentMonitorSnapshot{
		Agents: []AgentMonitorAgent{{ID: "edge-1", Name: "Edge 1", Status: "online", Metrics: AgentMonitorMetrics{CPUUsagePercent: float64Ptr(92)}}},
	})
	_ = svc.CheckAlertRules(ctx)
	dels, _ := svc.ListDeliveries(ctx, AlertDeliveryQuery{RuleID: rule.ID})
	if len(dels) != 0 {
		t.Fatalf("expected 0 deliveries immediately after returning from offline, got %+v", dels)
	}

	// t=160s: metric becomes nil -> pending MUST reset to ok
	now = now.Add(30 * time.Second)
	monitor.Set(AgentMonitorSnapshot{
		Agents: []AgentMonitorAgent{{ID: "edge-1", Name: "Edge 1", Status: "online", Metrics: AgentMonitorMetrics{}}},
	})
	_ = svc.CheckAlertRules(ctx)
	states, _ = store.ListAlertRuleStates(ctx, rule.ID)
	if len(states) != 1 || states[0].State != "ok" || states[0].FirstBreachedAt != nil {
		t.Fatalf("expected pending state reset to ok when metric nil, got %+v", states)
	}

	// t=300s: metric 92% -> fresh pending, does NOT fire; t=420s -> sustained 120s -> fires!
	now = now.Add(140 * time.Second)
	monitor.Set(AgentMonitorSnapshot{
		Agents: []AgentMonitorAgent{{ID: "edge-1", Name: "Edge 1", Status: "online", Metrics: AgentMonitorMetrics{CPUUsagePercent: float64Ptr(92)}}},
	})
	_ = svc.CheckAlertRules(ctx)
	dels, _ = svc.ListDeliveries(ctx, AlertDeliveryQuery{RuleID: rule.ID})
	if len(dels) != 0 {
		t.Fatalf("expected 0 deliveries at start of new breach after nil metric, got %+v", dels)
	}
	now = now.Add(120 * time.Second)
	_ = svc.CheckAlertRules(ctx)
	dels, _ = svc.ListDeliveries(ctx, AlertDeliveryQuery{RuleID: rule.ID})
	if len(dels) != 1 {
		t.Fatalf("expected 1 delivery after sustained 120s breach, got %+v", dels)
	}
}
