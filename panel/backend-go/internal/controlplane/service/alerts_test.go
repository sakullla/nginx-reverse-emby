package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/secrets"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func newTestAlertStoreAndVault(t *testing.T) (*storage.SQLiteStore, *secrets.Vault) {
	t.Helper()
	store, err := newServiceSQLiteStore(t, t.TempDir())
	if err != nil {
		t.Fatalf("NewSQLiteStore failed: %v", err)
	}
	t.Cleanup(func() {
		_ = store.Close()
	})
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i + 1)
	}
	vault, err := secrets.NewVault(store, secrets.Keyring{
		CurrentKeyID: "test-key",
		Keys:         map[string][]byte{"test-key": key},
	})
	if err != nil {
		t.Fatalf("NewVault failed: %v", err)
	}
	return store, vault
}

func TestAlertChannelVaultEncryptionAndRedaction(t *testing.T) {
	store, vault := newTestAlertStoreAndVault(t)
	svc := NewAlertService(store, vault, AlertServiceOptions{AllowPrivateTargets: true})
	defer func() { _ = svc.Close() }()

	ctx := context.Background()
	created, err := svc.CreateChannel(ctx, AlertChannelInput{
		Name:   "Ops Telegram",
		Type:   AlertChannelTypeTelegram,
		Events: []string{AlertEventNodeOffline, AlertEventCertRenewalFailed},
		Config: map[string]any{
			"chat_id": "-100123456",
		},
		Secrets: map[string]string{
			"bot_token": "123456:SUPER_SECRET_BOT_TOKEN",
		},
	})
	if err != nil {
		t.Fatalf("CreateChannel failed: %v", err)
	}
	if !created.HasSecret || len(created.SecretFields) != 1 || created.SecretFields[0] != "bot_token" {
		t.Fatalf("unexpected secret metadata: has_secret=%v fields=%v", created.HasSecret, created.SecretFields)
	}
	encodedResp, _ := json.Marshal(created)
	if strings.Contains(string(encodedResp), "SUPER_SECRET_BOT_TOKEN") {
		t.Fatalf("API projection leaked plaintext secret: %s", string(encodedResp))
	}

	// Verify DB row stores no plaintext secret in config_json
	rawRow, found, err := store.GetAlertChannel(ctx, created.ID)
	if err != nil || !found {
		t.Fatalf("GetAlertChannel failed: found=%v err=%v", found, err)
	}
	if rawRow.SecretRef == "" {
		t.Fatalf("expected SecretRef to be populated")
	}
	if strings.Contains(rawRow.ConfigJSON, "SUPER_SECRET_BOT_TOKEN") {
		t.Fatalf("DB config_json leaked plaintext secret: %s", rawRow.ConfigJSON)
	}

	// Updating non-secret fields preserves existing Vault secret
	disabled := false
	updated, err := svc.UpdateChannel(ctx, created.ID, AlertChannelInput{
		Name:    "Ops Telegram Renamed",
		Type:    AlertChannelTypeTelegram,
		Enabled: &disabled,
		Events:  []string{AlertEventNodeOffline},
		Config: map[string]any{
			"chat_id": "-100999999",
		},
	})
	if err != nil {
		t.Fatalf("UpdateChannel failed: %v", err)
	}
	if updated.Enabled || !updated.HasSecret || updated.Name != "Ops Telegram Renamed" {
		t.Fatalf("unexpected updated channel: %+v", updated)
	}
	resolved, err := svc.resolveChannelSecrets(ctx, rawRow.SecretRef)
	if err != nil || resolved["bot_token"] != "123456:SUPER_SECRET_BOT_TOKEN" {
		t.Fatalf("expected preserved Vault secret, got %+v err=%v", resolved, err)
	}

	// Rotating secret updates Vault version
	if _, err := svc.UpdateChannel(ctx, created.ID, AlertChannelInput{
		Name:   "Ops Telegram Renamed",
		Type:   AlertChannelTypeTelegram,
		Config: map[string]any{"chat_id": "-100999999"},
		Secrets: map[string]string{
			"bot_token": "999999:ROTATED_TOKEN",
		},
	}); err != nil {
		t.Fatalf("UpdateChannel rotate failed: %v", err)
	}
	resolved, err = svc.resolveChannelSecrets(ctx, rawRow.SecretRef)
	if err != nil || resolved["bot_token"] != "999999:ROTATED_TOKEN" {
		t.Fatalf("expected rotated Vault secret, got %+v err=%v", resolved, err)
	}

	// Vault unavailable blocks saving secrets
	noVaultSvc := NewAlertService(store, nil, AlertServiceOptions{AllowPrivateTargets: true})
	_, err = noVaultSvc.CreateChannel(ctx, AlertChannelInput{
		Name:    "NoVault Bark",
		Type:    AlertChannelTypeBark,
		Config:  map[string]any{"server_url": "https://api.day.app"},
		Secrets: map[string]string{"device_key": "secret-key"},
	})
	if !errors.Is(err, ErrAlertVaultUnavailable) {
		t.Fatalf("expected ErrAlertVaultUnavailable, got %v", err)
	}
}

func TestAlertSSRFGuard(t *testing.T) {
	store, vault := newTestAlertStoreAndVault(t)
	svc := NewAlertService(store, vault, AlertServiceOptions{AllowPrivateTargets: false})
	defer func() { _ = svc.Close() }()

	blockedURLs := []string{
		"http://127.0.0.1:8080/hook",
		"http://localhost/hook",
		"http://169.254.169.254/latest/meta-data/",
		"http://10.0.0.1/hook",
		"http://172.16.0.5/hook",
		"http://192.168.1.10/hook",
		"http://100.64.0.1/hook",
		"http://[::1]/hook",
		"http://[fc00::1]/hook",
		"https://internal.local/hook",
		"https://service.internal/hook",
		"ftp://hooks.example.com/hook",
	}
	ctx := context.Background()
	for _, rawURL := range blockedURLs {
		_, err := svc.CreateChannel(ctx, AlertChannelInput{
			Name:   "SSRF Test",
			Type:   AlertChannelTypeWebhook,
			Config: map[string]any{"url": rawURL},
		})
		if !errors.Is(err, ErrInvalidArgument) {
			t.Errorf("expected SSRF rejection for %q, got %v", rawURL, err)
		}
	}

	// Bark server_url is also SSRF-guarded
	_, err := svc.CreateChannel(ctx, AlertChannelInput{
		Name:    "SSRF Bark",
		Type:    AlertChannelTypeBark,
		Config:  map[string]any{"server_url": "http://127.0.0.1:8080"},
		Secrets: map[string]string{"device_key": "abc"},
	})
	if !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("expected Bark SSRF rejection, got %v", err)
	}

	// Public HTTPS URL is accepted
	ch, err := svc.CreateChannel(ctx, AlertChannelInput{
		Name:   "Public Hook",
		Type:   AlertChannelTypeWebhook,
		Config: map[string]any{"url": "https://hooks.example.com/nre"},
	})
	if err != nil {
		t.Fatalf("expected public webhook URL to succeed, got %v", err)
	}
	if ch.ID == "" {
		t.Fatalf("expected channel ID")
	}

	// Redirect to loopback is rejected by CheckRedirect
	req, _ := http.NewRequest(http.MethodPost, "http://127.0.0.1/secret", nil)
	if err := svc.httpClient.CheckRedirect(req, []*http.Request{{}}); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("expected redirect to loopback to be rejected, got %v", err)
	}
}

type recordingAlertEmitter struct {
	mu     sync.Mutex
	events []AlertEvent
}

func (r *recordingAlertEmitter) Emit(ev AlertEvent) {
	r.mu.Lock()
	r.events = append(r.events, ev)
	r.mu.Unlock()
}

func (r *recordingAlertEmitter) snapshot() []AlertEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]AlertEvent(nil), r.events...)
}

func TestTrafficQuotaWarningThresholdAndBlockRecoveryAlerts(t *testing.T) {
	store, vault := newTestAlertStoreAndVault(t)
	ctx := context.Background()
	if err := store.SaveAgent(ctx, storage.AgentRow{ID: "local", Name: "Local Node"}); err != nil {
		t.Fatalf("SaveAgent failed: %v", err)
	}

	var receivedMu sync.Mutex
	var received []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]any
		_ = json.NewDecoder(r.Body).Decode(&payload)
		receivedMu.Lock()
		if et, ok := payload["event_type"].(string); ok {
			received = append(received, et)
		}
		receivedMu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	var nowMu sync.Mutex
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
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

	alertSvc := NewAlertService(store, vault, AlertServiceOptions{
		AllowPrivateTargets: true,
		RetryBaseDelay:      5 * time.Millisecond,
		Now:                 getNow,
	})
	alertSvc.Start()
	defer func() { _ = alertSvc.Close() }()

	trafficSvc := NewTrafficService(TrafficServiceConfig{
		Enabled:  true,
		Now:      getNow,
		Timezone: time.UTC,
	}, store)
	trafficSvc.SetAlertEmitter(alertSvc)

	// Default warning threshold is 80%
	pol, err := trafficSvc.GetPolicy(ctx, "local")
	if err != nil {
		t.Fatalf("GetPolicy failed: %v", err)
	}
	if pol.WarningThresholdPercent == nil || *pol.WarningThresholdPercent != 80 {
		t.Fatalf("expected default warning_threshold_percent=80, got %+v", pol.WarningThresholdPercent)
	}

	// Set quota = 1000 bytes, warning = 70%, block_when_exceeded = true
	quota := int64(1000)
	warnPct := 70
	updated, err := trafficSvc.UpdatePolicy(ctx, "local", TrafficPolicy{
		Direction:               "both",
		CycleStartDay:           1,
		MonthlyQuotaBytes:       &quota,
		BlockWhenExceeded:       true,
		WarningThresholdPercent: &warnPct,
	})
	if err != nil {
		t.Fatalf("UpdatePolicy failed: %v", err)
	}
	if updated.WarningThresholdPercent == nil || *updated.WarningThresholdPercent != 70 {
		t.Fatalf("expected warning_threshold_percent=70, got %+v", updated.WarningThresholdPercent)
	}

	// Local-agent heartbeat 1 crosses 70% BEFORE any alert channel is configured.
	// It must NOT permanently suppress future delivery once a channel is added.
	stats750 := AgentStats{
		"traffic": map[string]any{
			"total": map[string]any{"rx_bytes": uint64(400), "tx_bytes": uint64(350)},
		},
	}
	if err := trafficSvc.IngestHeartbeat(ctx, "local", stats750); err != nil {
		t.Fatalf("IngestHeartbeat 750 failed: %v", err)
	}
	if blocked, _, err := trafficSvc.BlockState(ctx, "local"); err != nil || blocked {
		t.Fatalf("expected unblocked at 750/1000, got blocked=%v err=%v", blocked, err)
	}
	_ = alertSvc.WaitIdle(ctx)

	// Now create an enabled webhook channel.
	if _, err := alertSvc.CreateChannel(ctx, AlertChannelInput{
		Name:   "Traffic Alerts",
		Type:   AlertChannelTypeWebhook,
		Config: map[string]any{"url": srv.URL},
	}); err != nil {
		t.Fatalf("CreateChannel failed: %v", err)
	}

	// Heartbeat 2 (850 bytes) should deliver traffic.quota_warning once.
	stats850 := AgentStats{
		"traffic": map[string]any{
			"total": map[string]any{"rx_bytes": uint64(450), "tx_bytes": uint64(400)},
		},
	}
	if err := trafficSvc.IngestHeartbeat(ctx, "local", stats850); err != nil {
		t.Fatalf("IngestHeartbeat 850 failed: %v", err)
	}
	_ = alertSvc.WaitIdle(ctx)

	// Heartbeat 3 (900 bytes) in same cycle must be deduplicated by AlertService DedupOnce.
	stats900 := AgentStats{
		"traffic": map[string]any{
			"total": map[string]any{"rx_bytes": uint64(500), "tx_bytes": uint64(400)},
		},
	}
	if err := trafficSvc.IngestHeartbeat(ctx, "local", stats900); err != nil {
		t.Fatalf("IngestHeartbeat 900 failed: %v", err)
	}
	_ = alertSvc.WaitIdle(ctx)

	// Local-agent heartbeat 4 exceeds quota (1200 bytes) -> triggers traffic.quota_blocked
	// directly via local-agent sync path (IngestHeartbeat + BlockState), without UpdatePolicy.
	stats1200 := AgentStats{
		"traffic": map[string]any{
			"total": map[string]any{"rx_bytes": uint64(700), "tx_bytes": uint64(500)},
		},
	}
	if err := trafficSvc.IngestHeartbeat(ctx, "local", stats1200); err != nil {
		t.Fatalf("IngestHeartbeat 1200 failed: %v", err)
	}
	if blocked, _, err := trafficSvc.BlockState(ctx, "local"); err != nil || !blocked {
		t.Fatalf("expected blocked at 1200/1000, got blocked=%v err=%v", blocked, err)
	}
	_ = alertSvc.WaitIdle(ctx)

	// Advance clock to next billing cycle -> local-agent BlockState detects recovery and emits traffic.quota_recovered.
	setNow(time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC))
	if blocked, _, err := trafficSvc.BlockState(ctx, "local"); err != nil || blocked {
		t.Fatalf("expected unblocked in new billing cycle, got blocked=%v err=%v", blocked, err)
	}
	_ = alertSvc.WaitIdle(ctx)

	receivedMu.Lock()
	got := append([]string(nil), received...)
	receivedMu.Unlock()
	if len(got) != 3 ||
		got[0] != AlertEventTrafficQuotaWarning ||
		got[1] != AlertEventTrafficQuotaBlocked ||
		got[2] != AlertEventTrafficQuotaRecovered {
		t.Fatalf("unexpected local-agent traffic alert sequence: %v", got)
	}
}
