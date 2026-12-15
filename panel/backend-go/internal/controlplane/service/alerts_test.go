package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/secrets"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func newTestAlertStoreAndVault(t *testing.T) (*storage.SQLiteStore, *secrets.Vault) {
	t.Helper()
	store, err := storage.NewSQLiteStore(t.TempDir(), "local")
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

func TestAlertTransportsWebhookTelegramBarkSMTPAndSecretRedactionInErrors(t *testing.T) {
	store, vault := newTestAlertStoreAndVault(t)
	ctx := context.Background()

	var webhookBody []byte
	var webhookSig, webhookAuth, webhookCustom string
	webhookSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		webhookSig = r.Header.Get("X-NRE-Signature")
		webhookAuth = r.Header.Get("Authorization")
		webhookCustom = r.Header.Get("X-Env")
		webhookBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer webhookSrv.Close()

	var tgPath string
	var tgPayload map[string]any
	tgStatus := http.StatusOK
	tgSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tgPath = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&tgPayload)
		w.WriteHeader(tgStatus)
		if tgStatus != http.StatusOK {
			_, _ = w.Write([]byte("bad token 555:TOP_SECRET_TG"))
		}
	}))
	defer tgSrv.Close()

	var barkPayload map[string]any
	barkSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&barkPayload)
		w.WriteHeader(http.StatusOK)
	}))
	defer barkSrv.Close()

	var smtpMu sync.Mutex
	var smtpCaptured struct {
		cfg      smtpChannelConfig
		password string
		subject  string
		body     string
	}
	svc := NewAlertService(store, vault, AlertServiceOptions{
		AllowPrivateTargets: true,
		RetryBaseDelay:      5 * time.Millisecond,
		SMTPSender: func(_ context.Context, cfg smtpChannelConfig, password string, subject string, body string) error {
			smtpMu.Lock()
			defer smtpMu.Unlock()
			smtpCaptured.cfg = cfg
			smtpCaptured.password = password
			smtpCaptured.subject = subject
			smtpCaptured.body = body
			return nil
		},
	})
	defer func() { _ = svc.Close() }()

	// 1. Webhook test
	wh, err := svc.CreateChannel(ctx, AlertChannelInput{
		Name: "Webhook",
		Type: AlertChannelTypeWebhook,
		Config: map[string]any{
			"url":     webhookSrv.URL,
			"headers": map[string]any{"X-Env": "prod"},
		},
		Secrets: map[string]string{
			"secret":       "signing-secret",
			"bearer_token": "bearer-xyz",
		},
	})
	if err != nil {
		t.Fatalf("create webhook failed: %v", err)
	}
	whDel, err := svc.TestChannel(ctx, wh.ID)
	if err != nil || whDel.Status != "sent" {
		t.Fatalf("webhook test delivery failed: del=%+v err=%v", whDel, err)
	}
	mac := hmac.New(sha256.New, []byte("signing-secret"))
	_, _ = mac.Write(webhookBody)
	expectedSig := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if webhookSig != expectedSig || webhookAuth != "Bearer bearer-xyz" || webhookCustom != "prod" {
		t.Fatalf("unexpected webhook headers: sig=%q auth=%q custom=%q", webhookSig, webhookAuth, webhookCustom)
	}

	// 2. Telegram test + error redaction
	tg, err := svc.CreateChannel(ctx, AlertChannelInput{
		Name:    "Telegram",
		Type:    AlertChannelTypeTelegram,
		Config:  map[string]any{"chat_id": "4242", "api_base_url": tgSrv.URL},
		Secrets: map[string]string{"bot_token": "555:TOP_SECRET_TG"},
	})
	if err != nil {
		t.Fatalf("create telegram failed: %v", err)
	}
	tgDel, err := svc.TestChannel(ctx, tg.ID)
	if err != nil || tgDel.Status != "sent" {
		t.Fatalf("telegram test failed: del=%+v err=%v", tgDel, err)
	}
	if !strings.Contains(tgPath, "/sendMessage") || tgPayload["chat_id"] != "4242" {
		t.Fatalf("unexpected telegram call: path=%q payload=%+v", tgPath, tgPayload)
	}

	// Force Telegram failure and verify bot_token is redacted in ErrorMessage
	tgStatus = http.StatusUnauthorized
	tgFail, err := svc.TestChannel(ctx, tg.ID)
	if err != nil || tgFail.Status != "failed" {
		t.Fatalf("expected failed telegram test, got del=%+v err=%v", tgFail, err)
	}
	if strings.Contains(tgFail.ErrorMessage, "TOP_SECRET_TG") {
		t.Fatalf("telegram error message leaked secret: %q", tgFail.ErrorMessage)
	}

	// 3. Bark test
	bark, err := svc.CreateChannel(ctx, AlertChannelInput{
		Name:    "Bark",
		Type:    AlertChannelTypeBark,
		Config:  map[string]any{"server_url": barkSrv.URL, "group": "NRE-Ops", "sound": "alarm"},
		Secrets: map[string]string{"device_key": "bark-device-secret"},
	})
	if err != nil {
		t.Fatalf("create bark failed: %v", err)
	}
	barkDel, err := svc.TestChannel(ctx, bark.ID)
	if err != nil || barkDel.Status != "sent" {
		t.Fatalf("bark test failed: del=%+v err=%v", barkDel, err)
	}
	if barkPayload["device_key"] != "bark-device-secret" || barkPayload["group"] != "NRE-Ops" || barkPayload["sound"] != "alarm" {
		t.Fatalf("unexpected bark payload: %+v", barkPayload)
	}

	// 4. SMTP test
	smtpCh, err := svc.CreateChannel(ctx, AlertChannelInput{
		Name: "SMTP",
		Type: AlertChannelTypeSMTP,
		Config: map[string]any{
			"host":     "smtp.example.com",
			"port":     587,
			"username": "alerts@example.com",
			"from":     "alerts@example.com",
			"to":       []string{"ops@example.com"},
		},
		Secrets: map[string]string{"password": "smtp-secret-password"},
	})
	if err != nil {
		t.Fatalf("create smtp failed: %v", err)
	}
	smtpDel, err := svc.TestChannel(ctx, smtpCh.ID)
	if err != nil || smtpDel.Status != "sent" {
		t.Fatalf("smtp test failed: del=%+v err=%v", smtpDel, err)
	}
	smtpMu.Lock()
	if smtpCaptured.password != "smtp-secret-password" || smtpCaptured.cfg.Host != "smtp.example.com" || len(smtpCaptured.cfg.To) != 1 {
		t.Fatalf("unexpected smtp capture: %+v", smtpCaptured)
	}
	smtpMu.Unlock()
}

func TestAlertAsyncRetriesAndCooldownDeduplication(t *testing.T) {
	store, vault := newTestAlertStoreAndVault(t)
	ctx := context.Background()

	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := hits.Add(1)
		if n <= 2 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	var nowMu sync.Mutex
	currentNow := func() time.Time {
		nowMu.Lock()
		defer nowMu.Unlock()
		return now
	}
	advance := func(d time.Duration) {
		nowMu.Lock()
		now = now.Add(d)
		nowMu.Unlock()
	}

	svc := NewAlertService(store, vault, AlertServiceOptions{
		AllowPrivateTargets: true,
		RetryBaseDelay:      5 * time.Millisecond,
		Now:                 currentNow,
	})
	svc.Start()
	defer func() { _ = svc.Close() }()

	cooldown := 300
	if _, err := svc.CreateChannel(ctx, AlertChannelInput{
		Name:            "Retry Hook",
		Type:            AlertChannelTypeWebhook,
		Events:          []string{AlertEventNodeOffline},
		Config:          map[string]any{"url": srv.URL},
		CooldownSeconds: &cooldown,
	}); err != nil {
		t.Fatalf("CreateChannel failed: %v", err)
	}

	// First emit fails twice and succeeds on attempt 3
	svc.Emit(AlertEvent{
		EventType: AlertEventNodeOffline,
		Severity:  "critical",
		TargetID:  "agent-1",
		DedupKey:  "node.offline:agent-1",
		Title:     "Node offline",
		Summary:   "agent-1 offline",
	})
	if err := svc.WaitIdle(ctx); err != nil {
		t.Fatalf("WaitIdle failed: %v", err)
	}
	if hits.Load() != 3 {
		t.Fatalf("expected 3 HTTP attempts (1 + 2 retries), got %d", hits.Load())
	}

	// Second emit within cooldown is suppressed
	advance(60 * time.Second)
	svc.Emit(AlertEvent{
		EventType: AlertEventNodeOffline,
		Severity:  "critical",
		TargetID:  "agent-1",
		DedupKey:  "node.offline:agent-1",
		Title:     "Node offline",
		Summary:   "agent-1 still offline",
	})
	if err := svc.WaitIdle(ctx); err != nil {
		t.Fatalf("WaitIdle failed: %v", err)
	}
	if hits.Load() != 3 {
		t.Fatalf("expected cooldown suppression, got hits=%d", hits.Load())
	}

	// Third emit after cooldown window delivers again
	advance(301 * time.Second)
	svc.Emit(AlertEvent{
		EventType: AlertEventNodeOffline,
		Severity:  "critical",
		TargetID:  "agent-1",
		DedupKey:  "node.offline:agent-1",
		Title:     "Node offline",
		Summary:   "agent-1 offline again",
	})
	if err := svc.WaitIdle(ctx); err != nil {
		t.Fatalf("WaitIdle failed: %v", err)
	}
	if hits.Load() != 4 {
		t.Fatalf("expected delivery after cooldown, got hits=%d", hits.Load())
	}

	deliveries, err := svc.ListDeliveries(ctx, AlertDeliveryQuery{Limit: 10})
	if err != nil {
		t.Fatalf("ListDeliveries failed: %v", err)
	}
	if len(deliveries) != 2 || deliveries[1].Attempts != 3 || deliveries[0].Attempts != 1 {
		t.Fatalf("unexpected delivery history: %+v", deliveries)
	}
}

type stubAlertAgents struct {
	mu     sync.Mutex
	agents []AgentSummary
}

func (s *stubAlertAgents) List(context.Context) ([]AgentSummary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]AgentSummary(nil), s.agents...), nil
}

type stubAlertCerts struct {
	certs []ManagedCertificate
}

func (s *stubAlertCerts) List(context.Context, string) ([]ManagedCertificate, error) {
	return append([]ManagedCertificate(nil), s.certs...), nil
}

type stubAlertPKI struct {
	mu     sync.Mutex
	alerts []PKIDerivedAlert
}

func (s *stubAlertPKI) Alerts(context.Context) ([]PKIDerivedAlert, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]PKIDerivedAlert(nil), s.alerts...), nil
}

func TestAlertTriggersNodeCertAndPKI(t *testing.T) {
	store, vault := newTestAlertStoreAndVault(t)
	ctx := context.Background()

	var receivedMu sync.Mutex
	var received []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]any
		_ = json.NewDecoder(r.Body).Decode(&payload)
		receivedMu.Lock()
		received = append(received, payload)
		receivedMu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	agents := &stubAlertAgents{
		agents: []AgentSummary{
			{ID: "agent-1", Name: "Edge-1", Status: "online"},
			{ID: "agent-2", Name: "Edge-2", Status: "offline"},
		},
	}
	certs := &stubAlertCerts{
		certs: []ManagedCertificate{
			{ID: 7, Domain: "expiring.example.com", Enabled: true, NotAfter: now.Add(5 * 24 * time.Hour).Format(time.RFC3339)},
			{ID: 8, Domain: "healthy.example.com", Enabled: true, NotAfter: now.Add(60 * 24 * time.Hour).Format(time.RFC3339)},
		},
	}
	pki := &stubAlertPKI{
		alerts: []PKIDerivedAlert{
			{ID: "pki-1", Kind: PKIAlertKindNearExpiry, ObjectType: "pki_identity", ObjectID: "agent-1", Level: PKIAlertWarning, Reason: "expires soon"},
		},
	}

	svc := NewAlertService(store, vault, AlertServiceOptions{
		Agents:              agents,
		Certificates:        certs,
		PKI:                 pki,
		AllowPrivateTargets: true,
		RetryBaseDelay:      5 * time.Millisecond,
		Now:                 func() time.Time { return now },
	})
	svc.Start()
	defer func() { _ = svc.Close() }()

	if _, err := svc.CreateChannel(ctx, AlertChannelInput{
		Name:   "All Events",
		Type:   AlertChannelTypeWebhook,
		Config: map[string]any{"url": srv.URL},
	}); err != nil {
		t.Fatalf("CreateChannel failed: %v", err)
	}

	// Node pass 1: baseline only (cold-start must NOT emit offline alert for agent-2)
	if err := svc.CheckNodes(ctx); err != nil {
		t.Fatalf("CheckNodes pass 1 failed: %v", err)
	}
	_ = svc.WaitIdle(ctx)
	receivedMu.Lock()
	if len(received) != 0 {
		t.Fatalf("expected 0 alerts on cold-start baseline, got %+v", received)
	}
	receivedMu.Unlock()

	// Node pass 2: agent-1 goes offline, agent-2 recovers online
	agents.mu.Lock()
	agents.agents[0].Status = "offline"
	agents.agents[1].Status = "online"
	agents.mu.Unlock()
	if err := svc.CheckNodes(ctx); err != nil {
		t.Fatalf("CheckNodes pass 2 failed: %v", err)
	}
	_ = svc.WaitIdle(ctx)

	// Cert expiry check: only expiring.example.com emits
	if err := svc.CheckExpiringCertificates(ctx); err != nil {
		t.Fatalf("CheckExpiringCertificates failed: %v", err)
	}
	_ = svc.WaitIdle(ctx)

	// PKI pass 1: new warning alert emits
	if err := svc.CheckPKIAlerts(ctx); err != nil {
		t.Fatalf("CheckPKIAlerts pass 1 failed: %v", err)
	}
	// PKI pass 2: same warning alert does NOT re-emit
	if err := svc.CheckPKIAlerts(ctx); err != nil {
		t.Fatalf("CheckPKIAlerts pass 2 failed: %v", err)
	}
	// PKI pass 3: severity escalates to critical -> MUST emit
	pki.mu.Lock()
	pki.alerts[0].Level = PKIAlertCritical
	pki.mu.Unlock()
	if err := svc.CheckPKIAlerts(ctx); err != nil {
		t.Fatalf("CheckPKIAlerts pass 3 failed: %v", err)
	}
	_ = svc.WaitIdle(ctx)

	receivedMu.Lock()
	defer receivedMu.Unlock()
	eventCounts := map[string]int{}
	for _, ev := range received {
		eventCounts[ev["event_type"].(string)]++
	}
	if eventCounts[AlertEventNodeOffline] != 1 ||
		eventCounts[AlertEventNodeRecovered] != 1 ||
		eventCounts[AlertEventCertExpiring] != 1 ||
		eventCounts[AlertEventPKIAlert] != 2 {
		t.Fatalf("unexpected trigger event counts: %+v (payloads=%+v)", eventCounts, received)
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
	store, _ := newTestAlertStoreAndVault(t)
	ctx := context.Background()
	if err := store.SaveAgent(ctx, storage.AgentRow{ID: "agent-q", Name: "Quota Agent"}); err != nil {
		t.Fatalf("SaveAgent failed: %v", err)
	}

	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	trafficSvc := NewTrafficService(TrafficServiceConfig{
		Enabled:  true,
		Now:      func() time.Time { return now },
		Timezone: time.UTC,
	}, store)
	emitter := &recordingAlertEmitter{}
	trafficSvc.SetAlertEmitter(emitter)

	// Default warning threshold is 80%
	pol, err := trafficSvc.GetPolicy(ctx, "agent-q")
	if err != nil {
		t.Fatalf("GetPolicy failed: %v", err)
	}
	if pol.WarningThresholdPercent == nil || *pol.WarningThresholdPercent != 80 {
		t.Fatalf("expected default warning_threshold_percent=80, got %+v", pol.WarningThresholdPercent)
	}

	// Set quota = 1000 bytes, warning = 70%, block_when_exceeded = true
	quota := int64(1000)
	warnPct := 70
	updated, err := trafficSvc.UpdatePolicy(ctx, "agent-q", TrafficPolicy{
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

	// Ingest 750 bytes -> crosses 70% warning threshold once
	stats750 := AgentStats{
		"traffic": map[string]any{
			"total": map[string]any{"rx_bytes": uint64(400), "tx_bytes": uint64(350)},
		},
	}
	if err := trafficSvc.IngestHeartbeat(ctx, "agent-q", stats750); err != nil {
		t.Fatalf("IngestHeartbeat 750 failed: %v", err)
	}
	// Ingest 850 bytes -> same billing cycle, must NOT emit duplicate warning
	stats850 := AgentStats{
		"traffic": map[string]any{
			"total": map[string]any{"rx_bytes": uint64(450), "tx_bytes": uint64(400)},
		},
	}
	if err := trafficSvc.IngestHeartbeat(ctx, "agent-q", stats850); err != nil {
		t.Fatalf("IngestHeartbeat 850 failed: %v", err)
	}

	events := emitter.snapshot()
	if len(events) != 1 || events[0].EventType != AlertEventTrafficQuotaWarning || !events[0].DedupOnce {
		t.Fatalf("expected exactly 1 cycle-deduped quota warning, got %+v", events)
	}

	// Trigger block and recovery via policy recomputation
	smallQuota := int64(500)
	if _, err := trafficSvc.UpdatePolicy(ctx, "agent-q", TrafficPolicy{
		Direction:               "both",
		CycleStartDay:           1,
		MonthlyQuotaBytes:       &smallQuota,
		BlockWhenExceeded:       true,
		WarningThresholdPercent: &warnPct,
	}); err != nil {
		t.Fatalf("UpdatePolicy small quota failed: %v", err)
	}
	largeQuota := int64(5000)
	if _, err := trafficSvc.UpdatePolicy(ctx, "agent-q", TrafficPolicy{
		Direction:               "both",
		CycleStartDay:           1,
		MonthlyQuotaBytes:       &largeQuota,
		BlockWhenExceeded:       true,
		WarningThresholdPercent: &warnPct,
	}); err != nil {
		t.Fatalf("UpdatePolicy large quota failed: %v", err)
	}

	events = emitter.snapshot()
	types := make([]string, 0, len(events))
	for _, ev := range events {
		types = append(types, ev.EventType)
	}
	if len(types) != 3 ||
		types[0] != AlertEventTrafficQuotaWarning ||
		types[1] != AlertEventTrafficQuotaBlocked ||
		types[2] != AlertEventTrafficQuotaRecovered {
		t.Fatalf("unexpected traffic alert sequence: %v", types)
	}
}

func TestCertificateRenewalFailureEmitsAlert(t *testing.T) {
	store, _ := newTestAlertStoreAndVault(t)
	ctx := WithSystemMutationPrincipal(context.Background(), "system:test")

	cfg := config.Default()
	cfg.LocalAgentID = "local"
	certSvc := NewCertificateService(cfg, store)
	emitter := &recordingAlertEmitter{}
	certSvc.SetAlertEmitter(emitter)

	cert := ManagedCertificate{
		ID:              1,
		Domain:          "fail.example.com",
		Enabled:         true,
		Scope:           "domain",
		IssuerMode:      "master_cf_dns",
		TargetAgentIDs:  []string{"local"},
		CertificateType: "acme",
		Status:          "active",
		Revision:        1,
	}
	row := managedCertificateToRow(cert)
	if err := store.SaveManagedCertificates(ctx, []storage.ManagedCertificateRow{row}); err != nil {
		t.Fatalf("SaveManagedCertificates failed: %v", err)
	}

	rows, err := store.ListManagedCertificates(ctx)
	if err != nil {
		t.Fatalf("ListManagedCertificates failed: %v", err)
	}
	loaded := managedCertificateFromRow(rows[0])
	_, err = certSvc.recordManagedCertificateRenewalFailure(ctx, loaded, errors.New("dns-01 timeout"), rows, 0)
	if err != nil {
		t.Fatalf("recordManagedCertificateRenewalFailure failed: %v", err)
	}
	events := emitter.snapshot()
	if len(events) != 1 || events[0].EventType != AlertEventCertRenewalFailed || events[0].TargetID != "1" {
		t.Fatalf("expected 1 cert.renewal_failed alert, got %+v", events)
	}
}
