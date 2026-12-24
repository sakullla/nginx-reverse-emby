package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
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
	for _, ev := range received {
		if et := ev["event_type"].(string); et == AlertEventNodeOffline || et == AlertEventNodeRecovered {
			t.Fatalf("expected 0 node alerts on cold-start baseline, got %+v", received)
		}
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

func TestLocalHTTP01CertificateFailureAlerts(t *testing.T) {
	now := time.Date(2026, 12, 15, 14, 0, 0, 0, time.UTC)
	baseRow := managedCertificateToRow(ManagedCertificate{
		ID:              21,
		Domain:          "http01.example.com",
		Enabled:         true,
		Scope:           "domain",
		IssuerMode:      "local_http01",
		TargetAgentIDs:  []string{"edge-1"},
		CertificateType: "acme",
		Status:          "pending",
		Revision:        2,
	})

	// 1. Explicit agent certificate report transitions pending -> error
	nextRows, _, alerts, changed := applyManagedCertificateHeartbeatReportsWithAlerts(
		[]storage.ManagedCertificateRow{baseRow},
		"edge-1",
		[]ManagedCertificateHeartbeatReport{
			{
				ID:         21,
				Domain:     "http01.example.com",
				Status:     "error",
				LastError:  "http-01 challenge failed: connection refused",
				RetryCount: 1,
				UpdatedAt:  now.Format(time.RFC3339),
			},
		},
		now,
	)
	if !changed || len(alerts) != 1 || alerts[0].EventType != AlertEventCertRenewalFailed || alerts[0].TargetID != "21" {
		t.Fatalf("expected 1 local_http01 report failure alert, got changed=%v alerts=%+v", changed, alerts)
	}

	// 2. Identical error report does NOT emit a duplicate alert
	_, _, dupAlerts, _ := applyManagedCertificateHeartbeatReportsWithAlerts(
		nextRows,
		"edge-1",
		[]ManagedCertificateHeartbeatReport{
			{
				ID:         21,
				Domain:     "http01.example.com",
				Status:     "error",
				LastError:  "http-01 challenge failed: connection refused",
				RetryCount: 1,
				UpdatedAt:  now.Format(time.RFC3339),
			},
		},
		now,
	)
	if len(dupAlerts) != 0 {
		t.Fatalf("expected 0 alerts for unchanged error report, got %+v", dupAlerts)
	}

	// 3. Incremented RetryCount or changed LastError emits again
	_, _, retryAlerts, _ := applyManagedCertificateHeartbeatReportsWithAlerts(
		nextRows,
		"edge-1",
		[]ManagedCertificateHeartbeatReport{
			{
				ID:         21,
				Domain:     "http01.example.com",
				Status:     "error",
				LastError:  "http-01 challenge failed: timeout",
				RetryCount: 2,
				UpdatedAt:  now.Add(time.Minute).Format(time.RFC3339),
			},
		},
		now.Add(time.Minute),
	)
	if len(retryAlerts) != 1 || retryAlerts[0].EventType != AlertEventCertRenewalFailed {
		t.Fatalf("expected 1 alert on updated local_http01 error/retry, got %+v", retryAlerts)
	}

	// 4. Legacy agent applyStatus == "error" reconciliation emits cert.renewal_failed
	rules := []storage.HTTPRuleRow{
		{ID: 1, AgentID: "edge-1", FrontendURL: "https://http01.example.com", Enabled: true},
	}
	_, legacyAlerts, legacyChanged := reconcileLocalHTTP01CertificatesForAgentWithAlerts(
		[]storage.ManagedCertificateRow{baseRow},
		"edge-1",
		[]string{"cert_install", "local_acme"},
		rules,
		2,
		"error",
		"acme http-01 port 80 unreachable",
		map[int]struct{}{},
		now,
	)
	if !legacyChanged || len(legacyAlerts) != 1 || legacyAlerts[0].EventType != AlertEventCertRenewalFailed {
		t.Fatalf("expected 1 legacy local_http01 reconcile failure alert, got changed=%v alerts=%+v", legacyChanged, legacyAlerts)
	}
}

func TestAlertServiceCloseDoesNotStallOnHangingTarget(t *testing.T) {
	store, vault := newTestAlertStoreAndVault(t)
	ctx := context.Background()

	releaseServer := make(chan struct{})
	started := make(chan struct{}, 10)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case started <- struct{}{}:
		default:
		}
		select {
		case <-r.Context().Done():
		case <-releaseServer:
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer func() {
		close(releaseServer)
		srv.Close()
	}()

	svc := NewAlertService(store, vault, AlertServiceOptions{
		AllowPrivateTargets: true,
		RequestTimeout:      10 * time.Second,
		RetryBaseDelay:      time.Second,
	})
	svc.Start()

	cooldown := 0
	if _, err := svc.CreateChannel(ctx, AlertChannelInput{
		Name:            "Hanging Hook",
		Type:            AlertChannelTypeWebhook,
		Config:          map[string]any{"url": srv.URL},
		CooldownSeconds: &cooldown,
	}); err != nil {
		t.Fatalf("CreateChannel failed: %v", err)
	}

	for i := 0; i < 6; i++ {
		svc.Emit(AlertEvent{
			EventType: AlertEventNodeOffline,
			TargetID:  "agent-hang",
			Title:     "Hang test",
		})
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for worker to hit hanging server")
	}

	closeStart := time.Now()
	if err := svc.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
	if elapsed := time.Since(closeStart); elapsed > time.Second {
		t.Fatalf("Close() stalled for %v against hanging endpoint", elapsed)
	}
}

func TestAlertUpdateChannelRejectsTypeChange(t *testing.T) {
	store, vault := newTestAlertStoreAndVault(t)
	svc := NewAlertService(store, vault, AlertServiceOptions{AllowPrivateTargets: true})
	defer func() { _ = svc.Close() }()

	ctx := context.Background()
	ch, err := svc.CreateChannel(ctx, AlertChannelInput{
		Name:    "TG Channel",
		Type:    AlertChannelTypeTelegram,
		Config:  map[string]any{"chat_id": "-1001"},
		Secrets: map[string]string{"bot_token": "123:ABC"},
	})
	if err != nil {
		t.Fatalf("CreateChannel failed: %v", err)
	}

	_, err = svc.UpdateChannel(ctx, ch.ID, AlertChannelInput{
		Name:   "TG Converted",
		Type:   AlertChannelTypeWebhook,
		Config: map[string]any{"url": "https://hooks.example.com/alerts"},
	})
	if !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("expected ErrInvalidArgument when changing channel type, got %v", err)
	}
}

func TestAlertSMTPDisplayNameEnvelopeAndConcurrentDedup(t *testing.T) {
	store, vault := newTestAlertStoreAndVault(t)
	ctx := context.Background()

	// 1. SMTP display-name From extracts bare address for EnvelopeFrom
	parsed, err := parseSMTPChannelConfig(map[string]any{
		"host": "smtp.example.com",
		"port": 587,
		"from": "NRE Alerts <alerts@example.com>",
		"to":   []string{"Ops <ops@example.com>"},
	})
	if err != nil {
		t.Fatalf("parseSMTPChannelConfig failed: %v", err)
	}
	if parsed.EnvelopeFrom != "alerts@example.com" || parsed.From != "NRE Alerts <alerts@example.com>" {
		t.Fatalf("unexpected SMTP from parsing: from=%q envelope=%q", parsed.From, parsed.EnvelopeFrom)
	}

	// 2. Concurrent identical events across 2 workers produce only 1 delivery
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		time.Sleep(60 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	svc := NewAlertService(store, vault, AlertServiceOptions{
		AllowPrivateTargets: true,
		RetryBaseDelay:      5 * time.Millisecond,
	})
	svc.Start()
	defer func() { _ = svc.Close() }()

	cooldown := 300
	if _, err := svc.CreateChannel(ctx, AlertChannelInput{
		Name:            "Concurrent Hook",
		Type:            AlertChannelTypeWebhook,
		Config:          map[string]any{"url": srv.URL},
		CooldownSeconds: &cooldown,
	}); err != nil {
		t.Fatalf("CreateChannel failed: %v", err)
	}

	ev := AlertEvent{
		EventType: AlertEventNodeOffline,
		TargetID:  "agent-race",
		DedupKey:  "node.offline:agent-race",
		Title:     "Race test",
	}
	svc.Emit(ev)
	svc.Emit(ev)
	if err := svc.WaitIdle(ctx); err != nil {
		t.Fatalf("WaitIdle failed: %v", err)
	}
	if hits.Load() != 1 {
		t.Fatalf("expected exactly 1 delivery for concurrent duplicate events, got %d", hits.Load())
	}
}

func TestRemoteAgentStickyBlockDoesNotFlapAcrossBillingCycleRollover(t *testing.T) {
	store, _ := newTestAlertStoreAndVault(t)
	ctx := context.Background()
	if err := store.SaveAgent(ctx, storage.AgentRow{ID: "remote-sticky", Name: "Remote Sticky"}); err != nil {
		t.Fatalf("SaveAgent failed: %v", err)
	}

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

	trafficSvc := NewTrafficService(TrafficServiceConfig{
		Enabled:  true,
		Now:      getNow,
		Timezone: time.UTC,
	}, store)
	emitter := &recordingAlertEmitter{}
	trafficSvc.SetAlertEmitter(emitter)

	quota := int64(1000)
	warnPct := 0
	if _, err := trafficSvc.UpdatePolicy(ctx, "remote-sticky", TrafficPolicy{
		Direction:               "both",
		CycleStartDay:           1,
		MonthlyQuotaBytes:       &quota,
		BlockWhenExceeded:       true,
		WarningThresholdPercent: &warnPct,
	}); err != nil {
		t.Fatalf("UpdatePolicy failed: %v", err)
	}

	// Cycle 1: remote heartbeat exceeds quota, persists sticky AgentTrafficState.
	stats1200 := AgentStats{
		"traffic": map[string]any{
			"total": map[string]any{"rx_bytes": uint64(700), "tx_bytes": uint64(500)},
		},
	}
	if err := trafficSvc.IngestHeartbeat(ctx, "remote-sticky", stats1200); err != nil {
		t.Fatalf("IngestHeartbeat 1200 failed: %v", err)
	}
	blocked, reason, err := trafficSvc.BlockState(ctx, "remote-sticky")
	if err != nil || !blocked {
		t.Fatalf("expected blocked in cycle 1, got blocked=%v reason=%q err=%v", blocked, reason, err)
	}
	if err := store.SaveAgentTrafficState(ctx, "remote-sticky", blocked, reason); err != nil {
		t.Fatalf("SaveAgentTrafficState failed: %v", err)
	}

	events := emitter.snapshot()
	if len(events) != 1 || events[0].EventType != AlertEventTrafficQuotaBlocked {
		t.Fatalf("expected exactly 1 initial quota_blocked alert, got %+v", events)
	}

	// Roll over to next billing cycle while sticky AgentTrafficState remains true.
	// Remote heartbeat (IngestHeartbeat + BlockState) must NOT flap recovered -> blocked.
	setNow(time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC))
	stats1300 := AgentStats{
		"traffic": map[string]any{
			"total": map[string]any{"rx_bytes": uint64(750), "tx_bytes": uint64(550)},
		},
	}
	if err := trafficSvc.IngestHeartbeat(ctx, "remote-sticky", stats1300); err != nil {
		t.Fatalf("IngestHeartbeat 1300 in new cycle failed: %v", err)
	}
	blocked, _, err = trafficSvc.BlockState(ctx, "remote-sticky")
	if err != nil || !blocked {
		t.Fatalf("expected sticky blocked state to remain true across rollover, got blocked=%v err=%v", blocked, err)
	}

	events = emitter.snapshot()
	if len(events) != 1 {
		t.Fatalf("expected zero flapping alerts across billing-cycle rollover, got %+v", events)
	}

	// Recomputing via UpdatePolicy clears the sticky block and emits quota_recovered once.
	if _, err := trafficSvc.UpdatePolicy(ctx, "remote-sticky", TrafficPolicy{
		Direction:               "both",
		CycleStartDay:           1,
		MonthlyQuotaBytes:       &quota,
		BlockWhenExceeded:       true,
		WarningThresholdPercent: &warnPct,
	}); err != nil {
		t.Fatalf("UpdatePolicy clear sticky block failed: %v", err)
	}
	events = emitter.snapshot()
	if len(events) != 2 || events[1].EventType != AlertEventTrafficQuotaRecovered {
		t.Fatalf("expected 1 quota_recovered after clearing sticky block, got %+v", events)
	}
}

func TestAlertServiceClearDeliveries(t *testing.T) {
	store, vault := newTestAlertStoreAndVault(t)
	ctx := context.Background()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	svc := NewAlertService(store, vault, AlertServiceOptions{AllowPrivateTargets: true})
	defer func() { _ = svc.Close() }()

	ch, err := svc.CreateChannel(ctx, AlertChannelInput{
		Name:   "Clear Test Hook",
		Type:   AlertChannelTypeWebhook,
		Config: map[string]any{"url": srv.URL},
	})
	if err != nil {
		t.Fatalf("CreateChannel failed: %v", err)
	}

	for i := 0; i < 2; i++ {
		if _, err := svc.TestChannel(ctx, ch.ID); err != nil {
			t.Fatalf("TestChannel[%d] failed: %v", i, err)
		}
	}

	before, err := svc.ListDeliveries(ctx, AlertDeliveryQuery{Limit: 10})
	if err != nil || len(before) != 2 {
		t.Fatalf("expected 2 deliveries before clear, got len=%d err=%v", len(before), err)
	}

	deleted, err := svc.ClearDeliveries(ctx)
	if err != nil {
		t.Fatalf("ClearDeliveries failed: %v", err)
	}
	if deleted != 2 {
		t.Fatalf("ClearDeliveries deleted=%d, want 2", deleted)
	}

	after, err := svc.ListDeliveries(ctx, AlertDeliveryQuery{Limit: 10})
	if err != nil || len(after) != 0 {
		t.Fatalf("expected 0 deliveries after clear, got len=%d err=%v", len(after), err)
	}

	// Channel remains intact
	gotCh, err := svc.GetChannel(ctx, ch.ID)
	if err != nil || gotCh.ID != ch.ID {
		t.Fatalf("expected channel %s preserved after clear, got %+v err=%v", ch.ID, gotCh, err)
	}

	// Subsequent clear on empty table returns 0
	deletedAgain, err := svc.ClearDeliveries(ctx)
	if err != nil || deletedAgain != 0 {
		t.Fatalf("expected deleted=0 on empty clear, got deleted=%d err=%v", deletedAgain, err)
	}

	// Uninitialized service returns error
	var nilSvc *AlertService
	if _, err := nilSvc.ClearDeliveries(ctx); err == nil {
		t.Fatalf("expected error from nil AlertService.ClearDeliveries")
	}
}

func TestAlertWebhookPresetsSigningHeadersAndErrorRedaction(t *testing.T) {
	store, vault := newTestAlertStoreAndVault(t)
	ctx := context.Background()

	fixedNow := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

	type capturedReq struct {
		URL         string
		Query       map[string][]string
		Headers     http.Header
		ContentType string
		Body        []byte
	}
	var mu sync.Mutex
	var last capturedReq
	failWithEcho := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		last = capturedReq{
			URL:         r.URL.String(),
			Query:       r.URL.Query(),
			Headers:     r.Header.Clone(),
			ContentType: r.Header.Get("Content-Type"),
			Body:        body,
		}
		shouldFail := failWithEcho
		mu.Unlock()
		if shouldFail {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("dingtalk error for " + r.URL.RawQuery))
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	svc := NewAlertService(store, vault, AlertServiceOptions{
		AllowPrivateTargets: true,
		Now:                 func() time.Time { return fixedNow },
	})
	defer func() { _ = svc.Close() }()

	// Invalid preset is rejected
	if _, err := svc.CreateChannel(ctx, AlertChannelInput{
		Name:   "Bad Preset",
		Type:   AlertChannelTypeWebhook,
		Config: map[string]any{"url": srv.URL, "preset": "invalid_bot"},
	}); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("expected ErrInvalidArgument for invalid preset, got %v", err)
	}

	// SSRF guard applies to presets as well
	strictSvc := NewAlertService(store, vault, AlertServiceOptions{AllowPrivateTargets: false})
	defer func() { _ = strictSvc.Close() }()
	if _, err := strictSvc.CreateChannel(ctx, AlertChannelInput{
		Name:   "SSRF Feishu",
		Type:   AlertChannelTypeWebhook,
		Config: map[string]any{"url": "http://127.0.0.1:8080/hook", "preset": WebhookPresetFeishu},
	}); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("expected SSRF rejection for feishu preset, got %v", err)
	}

	// 1. Feishu preset with signing secret
	feishuSecret := "feishu-sign-secret"
	feishuCh, err := svc.CreateChannel(ctx, AlertChannelInput{
		Name:    "Feishu Bot",
		Type:    AlertChannelTypeWebhook,
		Config:  map[string]any{"url": srv.URL, "preset": WebhookPresetFeishu, "headers": map[string]any{"X-Trace": "fs-1"}},
		Secrets: map[string]string{"secret": feishuSecret},
	})
	if err != nil {
		t.Fatalf("create feishu channel failed: %v", err)
	}
	if del, err := svc.TestChannel(ctx, feishuCh.ID); err != nil || del.Status != "sent" {
		t.Fatalf("feishu test failed: del=%+v err=%v", del, err)
	}
	mu.Lock()
	fsReq := last
	mu.Unlock()
	if fsReq.Headers.Get("X-Trace") != "fs-1" {
		t.Fatalf("expected custom header on feishu request, got %q", fsReq.Headers.Get("X-Trace"))
	}
	var fsBody map[string]any
	if err := json.Unmarshal(fsReq.Body, &fsBody); err != nil {
		t.Fatalf("unmarshal feishu body failed: %v", err)
	}
	if fsBody["msg_type"] != "interactive" {
		t.Fatalf("expected feishu interactive msg_type, got %v", fsBody["msg_type"])
	}
	expectedTS := strconv.FormatInt(fixedNow.Unix(), 10)
	fsMac := hmac.New(sha256.New, []byte(expectedTS+"\n"+feishuSecret))
	expectedFeishuSign := base64.StdEncoding.EncodeToString(fsMac.Sum(nil))
	if fsBody["timestamp"] != expectedTS || fsBody["sign"] != expectedFeishuSign {
		t.Fatalf("unexpected feishu signature: ts=%v sign=%v want_sign=%v", fsBody["timestamp"], fsBody["sign"], expectedFeishuSign)
	}

	// 2. DingTalk preset with signing secret + error redaction
	dtSecret := "SEC_DINGTALK_SECRET"
	dtCh, err := svc.CreateChannel(ctx, AlertChannelInput{
		Name:    "DingTalk Bot",
		Type:    AlertChannelTypeWebhook,
		Config:  map[string]any{"url": srv.URL + "/robot/send?access_token=abc", "preset": WebhookPresetDingTalk},
		Secrets: map[string]string{"secret": dtSecret},
	})
	if err != nil {
		t.Fatalf("create dingtalk channel failed: %v", err)
	}
	if del, err := svc.TestChannel(ctx, dtCh.ID); err != nil || del.Status != "sent" {
		t.Fatalf("dingtalk test failed: del=%+v err=%v", del, err)
	}
	mu.Lock()
	dtReq := last
	mu.Unlock()
	expectedDTTS := strconv.FormatInt(fixedNow.UnixMilli(), 10)
	dtMac := hmac.New(sha256.New, []byte(dtSecret))
	_, _ = dtMac.Write([]byte(expectedDTTS + "\n" + dtSecret))
	expectedDTSign := base64.StdEncoding.EncodeToString(dtMac.Sum(nil))
	if got := dtReq.Query["timestamp"]; len(got) != 1 || got[0] != expectedDTTS {
		t.Fatalf("unexpected dingtalk timestamp query: %v", got)
	}
	if got := dtReq.Query["sign"]; len(got) != 1 || got[0] != expectedDTSign {
		t.Fatalf("unexpected dingtalk sign query: %v want %v", got, expectedDTSign)
	}
	var dtBody map[string]any
	if err := json.Unmarshal(dtReq.Body, &dtBody); err != nil || dtBody["msgtype"] != "markdown" {
		t.Fatalf("unexpected dingtalk body: %s", string(dtReq.Body))
	}

	// Force DingTalk failure echoing RawQuery and verify sign is redacted
	mu.Lock()
	failWithEcho = true
	mu.Unlock()
	dtFail, err := svc.TestChannel(ctx, dtCh.ID)
	mu.Lock()
	failWithEcho = false
	mu.Unlock()
	if err != nil || dtFail.Status != "failed" {
		t.Fatalf("expected failed dingtalk test, got del=%+v err=%v", dtFail, err)
	}
	if strings.Contains(dtFail.ErrorMessage, expectedDTSign) || strings.Contains(dtFail.ErrorMessage, dtSecret) {
		t.Fatalf("dingtalk error leaked sign or secret: %q", dtFail.ErrorMessage)
	}

	// 3. WeCom, Discord, Slack, ntfy presets
	for _, tc := range []struct {
		preset string
		verify func(t *testing.T, req capturedReq)
	}{
		{
			preset: WebhookPresetWeCom,
			verify: func(t *testing.T, req capturedReq) {
				var body map[string]any
				if err := json.Unmarshal(req.Body, &body); err != nil || body["msgtype"] != "markdown" {
					t.Fatalf("unexpected wecom body: %s", string(req.Body))
				}
			},
		},
		{
			preset: WebhookPresetDiscord,
			verify: func(t *testing.T, req capturedReq) {
				var body struct {
					Embeds []map[string]any `json:"embeds"`
				}
				if err := json.Unmarshal(req.Body, &body); err != nil || len(body.Embeds) != 1 {
					t.Fatalf("unexpected discord body: %s", string(req.Body))
				}
			},
		},
		{
			preset: WebhookPresetSlack,
			verify: func(t *testing.T, req capturedReq) {
				var body struct {
					Text   string           `json:"text"`
					Blocks []map[string]any `json:"blocks"`
				}
				if err := json.Unmarshal(req.Body, &body); err != nil || body.Text == "" || len(body.Blocks) < 2 {
					t.Fatalf("unexpected slack body: %s", string(req.Body))
				}
			},
		},
		{
			preset: WebhookPresetNtfy,
			verify: func(t *testing.T, req capturedReq) {
				if !strings.HasPrefix(req.ContentType, "text/plain") {
					t.Fatalf("expected text/plain content-type for ntfy, got %q", req.ContentType)
				}
				if req.Headers.Get("Title") == "" || req.Headers.Get("Priority") != "default" || req.Headers.Get("Tags") == "" {
					t.Fatalf("unexpected ntfy headers: %+v", req.Headers)
				}
				if req.Headers.Get("Authorization") != "Bearer ntfy-token" {
					t.Fatalf("expected Bearer auth for ntfy, got %q", req.Headers.Get("Authorization"))
				}
			},
		},
	} {
		ch, err := svc.CreateChannel(ctx, AlertChannelInput{
			Name:    "Preset " + tc.preset,
			Type:    AlertChannelTypeWebhook,
			Config:  map[string]any{"url": srv.URL, "preset": tc.preset},
			Secrets: map[string]string{"bearer_token": "ntfy-token"},
		})
		if err != nil {
			t.Fatalf("create %s failed: %v", tc.preset, err)
		}
		if del, err := svc.TestChannel(ctx, ch.ID); err != nil || del.Status != "sent" {
			t.Fatalf("test %s failed: del=%+v err=%v", tc.preset, del, err)
		}
		mu.Lock()
		got := last
		mu.Unlock()
		tc.verify(t, got)
	}
}

func TestAlertClearSecretsAndDraftTest(t *testing.T) {
	store, vault := newTestAlertStoreAndVault(t)
	ctx := context.Background()

	var mu sync.Mutex
	var gotSig, gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		gotSig = r.Header.Get("X-NRE-Signature")
		gotAuth = r.Header.Get("Authorization")
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	svc := NewAlertService(store, vault, AlertServiceOptions{AllowPrivateTargets: true})
	defer func() { _ = svc.Close() }()

	// 1. Pre-save draft test for new channel does not persist channel or delivery
	draftDel, err := svc.TestChannelDraft(ctx, AlertChannelTestInput{
		AlertChannelInput: AlertChannelInput{
			Name:    "Unsaved Draft",
			Type:    AlertChannelTypeWebhook,
			Config:  map[string]any{"url": srv.URL},
			Secrets: map[string]string{"secret": "draft-secret", "bearer_token": "draft-bearer"},
		},
	})
	if err != nil || draftDel.Status != "sent" {
		t.Fatalf("new draft test failed: del=%+v err=%v", draftDel, err)
	}
	mu.Lock()
	if gotSig == "" || gotAuth != "Bearer draft-bearer" {
		t.Fatalf("expected draft headers sent, got sig=%q auth=%q", gotSig, gotAuth)
	}
	mu.Unlock()
	if chs, err := svc.ListChannels(ctx); err != nil || len(chs) != 0 {
		t.Fatalf("draft test must not create channels, got len=%d err=%v", len(chs), err)
	}
	if dels, err := svc.ListDeliveries(ctx, AlertDeliveryQuery{Limit: 10}); err != nil || len(dels) != 0 {
		t.Fatalf("draft test must not record delivery rows, got len=%d err=%v", len(dels), err)
	}

	// SSRF protection applies to draft test
	strictSvc := NewAlertService(store, vault, AlertServiceOptions{AllowPrivateTargets: false})
	defer func() { _ = strictSvc.Close() }()
	if _, err := strictSvc.TestChannelDraft(ctx, AlertChannelTestInput{
		AlertChannelInput: AlertChannelInput{
			Name:   "SSRF Draft",
			Type:   AlertChannelTypeWebhook,
			Config: map[string]any{"url": "http://127.0.0.1:9999/hook"},
		},
	}); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("expected SSRF rejection on draft test, got %v", err)
	}

	// 2. Edit-mode draft test merges existing Vault secrets and honors clear_secrets without mutating DB/Vault
	ch, err := svc.CreateChannel(ctx, AlertChannelInput{
		Name:    "Saved Hook",
		Type:    AlertChannelTypeWebhook,
		Config:  map[string]any{"url": srv.URL},
		Secrets: map[string]string{"secret": "saved-secret", "bearer_token": "saved-bearer"},
	})
	if err != nil {
		t.Fatalf("CreateChannel failed: %v", err)
	}

	mu.Lock()
	gotSig, gotAuth = "", ""
	mu.Unlock()
	editDraftDel, err := svc.TestChannelDraft(ctx, AlertChannelTestInput{
		ChannelID: ch.ID,
		AlertChannelInput: AlertChannelInput{
			Name:         "Saved Hook Edited",
			Type:         AlertChannelTypeWebhook,
			Config:       map[string]any{"url": srv.URL},
			ClearSecrets: []string{"secret"},
		},
	})
	if err != nil || editDraftDel.Status != "sent" {
		t.Fatalf("edit draft test failed: del=%+v err=%v", editDraftDel, err)
	}
	mu.Lock()
	if gotSig != "" || gotAuth != "Bearer saved-bearer" {
		t.Fatalf("expected cleared secret and preserved bearer in draft test, got sig=%q auth=%q", gotSig, gotAuth)
	}
	mu.Unlock()

	// Verify persisted channel & Vault secrets were NOT mutated by draft test
	persisted, err := svc.GetChannel(ctx, ch.ID)
	if err != nil || len(persisted.SecretFields) != 2 {
		t.Fatalf("persisted channel secret_fields mutated by draft test: %+v err=%v", persisted, err)
	}

	// 3. Real UpdateChannel with clear_secrets clears individual optional secret, then clears all
	updated1, err := svc.UpdateChannel(ctx, ch.ID, AlertChannelInput{
		Name:         "Saved Hook",
		Type:         AlertChannelTypeWebhook,
		Config:       map[string]any{"url": srv.URL},
		ClearSecrets: []string{"secret"},
	})
	if err != nil {
		t.Fatalf("UpdateChannel clear secret failed: %v", err)
	}
	if !updated1.HasSecret || len(updated1.SecretFields) != 1 || updated1.SecretFields[0] != "bearer_token" {
		t.Fatalf("expected only bearer_token remaining, got has_secret=%v fields=%v", updated1.HasSecret, updated1.SecretFields)
	}

	rowBeforeClearAll, found, err := store.GetAlertChannel(ctx, ch.ID)
	if err != nil || !found || strings.TrimSpace(rowBeforeClearAll.SecretRef) == "" {
		t.Fatalf("expected SecretRef before clearing all secrets, got row=%+v found=%v err=%v", rowBeforeClearAll, found, err)
	}
	oldSecretRef := rowBeforeClearAll.SecretRef

	updated2, err := svc.UpdateChannel(ctx, ch.ID, AlertChannelInput{
		Name:         "Saved Hook",
		Type:         AlertChannelTypeWebhook,
		Config:       map[string]any{"url": srv.URL},
		ClearSecrets: []string{"bearer_token"},
	})
	if err != nil {
		t.Fatalf("UpdateChannel clear bearer_token failed: %v", err)
	}
	if updated2.HasSecret || len(updated2.SecretFields) != 0 {
		t.Fatalf("expected all secrets cleared, got has_secret=%v fields=%v", updated2.HasSecret, updated2.SecretFields)
	}

	// Old Vault entry's active version must be rotated to "{}" so cleared secret is no longer active.
	oldPlaintext, err := vault.Resolve(ctx, alertVaultOperationContext(oldSecretRef), oldSecretRef)
	if err != nil {
		t.Fatalf("resolve rotated old vault secret failed: %v", err)
	}
	if string(oldPlaintext) != "{}" {
		t.Fatalf("expected old vault secret rotated to empty JSON object, got %q", string(oldPlaintext))
	}

	// Delivery after clearing all secrets must not send signature or auth header.
	mu.Lock()
	gotSig, gotAuth = "", ""
	mu.Unlock()
	if del, err := svc.TestChannel(ctx, ch.ID); err != nil || del.Status != "sent" {
		t.Fatalf("TestChannel after clear-all failed: del=%+v err=%v", del, err)
	}
	mu.Lock()
	if gotSig != "" || gotAuth != "" {
		t.Fatalf("expected no secret headers after clear-all, got sig=%q auth=%q", gotSig, gotAuth)
	}
	mu.Unlock()

	// Re-adding secrets after clear-all must succeed (no secrets.name UNIQUE collision) and be sent on delivery.
	updated3, err := svc.UpdateChannel(ctx, ch.ID, AlertChannelInput{
		Name:    "Saved Hook",
		Type:    AlertChannelTypeWebhook,
		Config:  map[string]any{"url": srv.URL},
		Secrets: map[string]string{"secret": "readded-secret", "bearer_token": "readded-bearer"},
	})
	if err != nil {
		t.Fatalf("UpdateChannel re-add secrets after clear-all failed: %v", err)
	}
	if !updated3.HasSecret || len(updated3.SecretFields) != 2 {
		t.Fatalf("expected re-added secrets present, got has_secret=%v fields=%v", updated3.HasSecret, updated3.SecretFields)
	}
	mu.Lock()
	gotSig, gotAuth = "", ""
	mu.Unlock()
	if del, err := svc.TestChannel(ctx, ch.ID); err != nil || del.Status != "sent" {
		t.Fatalf("TestChannel after re-adding secrets failed: del=%+v err=%v", del, err)
	}
	mu.Lock()
	if gotSig == "" || gotAuth != "Bearer readded-bearer" {
		t.Fatalf("expected re-added secret headers on delivery, got sig=%q auth=%q", gotSig, gotAuth)
	}
	mu.Unlock()

	// Second clear-all -> re-add cycle must also succeed cleanly.
	if _, err := svc.UpdateChannel(ctx, ch.ID, AlertChannelInput{
		Name:         "Saved Hook",
		Type:         AlertChannelTypeWebhook,
		Config:       map[string]any{"url": srv.URL},
		ClearSecrets: []string{"secret", "bearer_token"},
	}); err != nil {
		t.Fatalf("second clear-all failed: %v", err)
	}
	updated4, err := svc.UpdateChannel(ctx, ch.ID, AlertChannelInput{
		Name:    "Saved Hook",
		Type:    AlertChannelTypeWebhook,
		Config:  map[string]any{"url": srv.URL},
		Secrets: map[string]string{"bearer_token": "cycle2-bearer"},
	})
	if err != nil || !updated4.HasSecret || len(updated4.SecretFields) != 1 || updated4.SecretFields[0] != "bearer_token" {
		t.Fatalf("second re-add failed: ch=%+v err=%v", updated4, err)
	}

	// Clearing a required secret (telegram bot_token) must fail BEFORE mutating Vault.
	tg, err := svc.CreateChannel(ctx, AlertChannelInput{
		Name:    "Ops Telegram",
		Type:    AlertChannelTypeTelegram,
		Config:  map[string]any{"chat_id": "12345"},
		Secrets: map[string]string{"bot_token": "tg-token-secret"},
	})
	if err != nil {
		t.Fatalf("CreateChannel telegram failed: %v", err)
	}
	tgRowBefore, found, err := store.GetAlertChannel(ctx, tg.ID)
	if err != nil || !found || tgRowBefore.SecretRef == "" {
		t.Fatalf("load telegram row failed: found=%v err=%v", found, err)
	}
	if _, err := svc.UpdateChannel(ctx, tg.ID, AlertChannelInput{
		Name:         "Ops Telegram",
		Type:         AlertChannelTypeTelegram,
		Config:       map[string]any{"chat_id": "12345"},
		ClearSecrets: []string{"bot_token"},
	}); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("expected clearing required telegram bot_token rejected with ErrInvalidArgument, got %v", err)
	}
	tgSecretsAfter, err := svc.resolveChannelSecrets(ctx, tgRowBefore.SecretRef)
	if err != nil || tgSecretsAfter["bot_token"] != "tg-token-secret" {
		t.Fatalf("telegram vault secret must remain intact after rejected clear, got %+v err=%v", tgSecretsAfter, err)
	}
}

func TestAlertChannelLastDeliveryHealthSummary(t *testing.T) {
	store, vault := newTestAlertStoreAndVault(t)
	ctx := context.Background()

	statusCode := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(statusCode)
	}))
	defer srv.Close()

	svc := NewAlertService(store, vault, AlertServiceOptions{AllowPrivateTargets: true})
	defer func() { _ = svc.Close() }()

	ch1, err := svc.CreateChannel(ctx, AlertChannelInput{
		Name:   "Hook 1",
		Type:   AlertChannelTypeWebhook,
		Config: map[string]any{"url": srv.URL},
	})
	if err != nil {
		t.Fatalf("create ch1 failed: %v", err)
	}
	ch2, err := svc.CreateChannel(ctx, AlertChannelInput{
		Name:   "Hook 2",
		Type:   AlertChannelTypeWebhook,
		Config: map[string]any{"url": srv.URL},
	})
	if err != nil {
		t.Fatalf("create ch2 failed: %v", err)
	}

	if _, err := svc.TestChannel(ctx, ch1.ID); err != nil {
		t.Fatalf("first test failed: %v", err)
	}
	statusCode = http.StatusBadGateway
	if _, err := svc.TestChannel(ctx, ch1.ID); err != nil {
		t.Fatalf("second test failed: %v", err)
	}

	list, err := svc.ListChannels(ctx)
	if err != nil || len(list) != 2 {
		t.Fatalf("ListChannels failed: len=%d err=%v", len(list), err)
	}
	byID := map[string]AlertChannel{}
	for _, ch := range list {
		byID[ch.ID] = ch
	}
	if byID[ch1.ID].LastDelivery == nil || byID[ch1.ID].LastDelivery.Status != "failed" {
		t.Fatalf("expected ch1 latest delivery failed, got %+v", byID[ch1.ID].LastDelivery)
	}
	if byID[ch2.ID].LastDelivery != nil {
		t.Fatalf("expected ch2 no last_delivery, got %+v", byID[ch2.ID].LastDelivery)
	}

	got1, err := svc.GetChannel(ctx, ch1.ID)
	if err != nil || got1.LastDelivery == nil || got1.LastDelivery.Status != "failed" {
		t.Fatalf("GetChannel missing last_delivery: %+v err=%v", got1, err)
	}
}

func TestAlertGlobalMutePersistenceSuppressionAndManualBypass(t *testing.T) {
	store, vault := newTestAlertStoreAndVault(t)
	ctx := context.Background()

	var hits atomic.Int32
	shouldFail := atomic.Bool{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if shouldFail.Load() {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	var nowMu sync.Mutex
	clock := func() time.Time {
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
		Now:                 clock,
	})
	svc.Start()
	defer func() { _ = svc.Close() }()

	cooldown := 600
	ch, err := svc.CreateChannel(ctx, AlertChannelInput{
		Name:            "Ops Hook",
		Type:            AlertChannelTypeWebhook,
		Events:          []string{AlertEventNodeOffline},
		Config:          map[string]any{"url": srv.URL},
		CooldownSeconds: &cooldown,
	})
	if err != nil {
		t.Fatalf("CreateChannel failed: %v", err)
	}

	// Create one failed delivery before mute to verify RetryDelivery bypasses mute
	shouldFail.Store(true)
	failedDel, err := svc.TestChannel(ctx, ch.ID)
	shouldFail.Store(false)
	if err != nil || failedDel.Status != "failed" {
		t.Fatalf("expected failed test delivery, got %+v err=%v", failedDel, err)
	}
	hitsBeforeMute := hits.Load()

	// Past timestamp and >30d duration rejected
	if _, err := svc.SetMute(ctx, AlertMuteInput{MutedUntil: now.Add(-time.Minute).Format(time.RFC3339)}); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("expected past mute rejected, got %v", err)
	}
	if _, err := svc.SetMute(ctx, AlertMuteInput{DurationSeconds: 31 * 24 * 3600}); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("expected >30d mute rejected, got %v", err)
	}
	if _, err := svc.SetMute(ctx, AlertMuteInput{DurationSeconds: math.MaxInt}); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("expected MaxInt mute duration rejected, got %v", err)
	}
	if int64(math.MaxInt) > 18446744074 {
		// 18446744074 * time.Second wraps int64 nanoseconds into a small positive duration if multiplied before bounds checking.
		overflowPos := int(int64(18446744074))
		if _, err := svc.SetMute(ctx, AlertMuteInput{DurationSeconds: overflowPos}); !errors.Is(err, ErrInvalidArgument) {
			t.Fatalf("expected int64-overflowing mute duration rejected, got %v", err)
		}
	}

	// Activate 1h mute with reason
	muteState, err := svc.SetMute(ctx, AlertMuteInput{DurationSeconds: 3600, Reason: "节点升级维护"})
	if err != nil || !muteState.Active || muteState.Reason != "节点升级维护" || muteState.RemainingSeconds != 3600 {
		t.Fatalf("unexpected mute state: %+v err=%v", muteState, err)
	}

	// Simulate service restart against same store
	restarted := NewAlertService(store, vault, AlertServiceOptions{
		AllowPrivateTargets: true,
		RetryBaseDelay:      5 * time.Millisecond,
		Now:                 clock,
	})
	restarted.Start()
	defer func() { _ = restarted.Close() }()

	loadedMute, err := restarted.GetMute(ctx)
	if err != nil || !loadedMute.Active || loadedMute.Reason != "节点升级维护" {
		t.Fatalf("expected mute persisted across service restart, got %+v err=%v", loadedMute, err)
	}

	// Async event during mute: does not send externally, records status=suppressed & attempts=0
	restarted.Emit(AlertEvent{
		EventType: AlertEventNodeOffline,
		Severity:  "critical",
		TargetID:  "edge-1",
		DedupKey:  "node.offline:edge-1",
		Title:     "Edge offline",
		Summary:   "edge-1 disconnected",
	})
	if err := restarted.WaitIdle(ctx); err != nil {
		t.Fatalf("WaitIdle failed: %v", err)
	}
	if hits.Load() != hitsBeforeMute {
		t.Fatalf("expected 0 outbound hits while muted, got %d vs %d", hits.Load(), hitsBeforeMute)
	}
	suppressedPage, err := restarted.QueryDeliveries(ctx, AlertDeliveryQuery{Status: "suppressed"})
	if err != nil || len(suppressedPage.Deliveries) != 1 || suppressedPage.Deliveries[0].Attempts != 0 || suppressedPage.Deliveries[0].ErrorMessage != "" {
		t.Fatalf("expected 1 suppressed delivery with attempts=0, got %+v err=%v", suppressedPage, err)
	}

	// Manual TestChannel, TestChannelDraft, and RetryDelivery are NOT blocked by mute
	if testDel, err := restarted.TestChannel(ctx, ch.ID); err != nil || testDel.Status != "sent" {
		t.Fatalf("TestChannel should bypass mute, got %+v err=%v", testDel, err)
	}
	if draftDel, err := restarted.TestChannelDraft(ctx, AlertChannelTestInput{
		ChannelID: ch.ID,
		AlertChannelInput: AlertChannelInput{
			Name:   ch.Name,
			Type:   AlertChannelTypeWebhook,
			Config: map[string]any{"url": srv.URL},
		},
	}); err != nil || draftDel.Status != "sent" {
		t.Fatalf("TestChannelDraft should bypass mute, got %+v err=%v", draftDel, err)
	}
	if retryDel, err := restarted.RetryDelivery(ctx, failedDel.ID); err != nil || retryDel.Status != "sent" {
		t.Fatalf("RetryDelivery should bypass mute, got %+v err=%v", retryDel, err)
	}
	if hits.Load() != hitsBeforeMute+3 {
		t.Fatalf("expected 3 manual outbound hits during mute, got %d", hits.Load()-hitsBeforeMute)
	}

	// Clear mute (and advance slightly within cooldown window): same dedupKey MUST deliver immediately
	cleared, err := restarted.ClearMute(ctx)
	if err != nil || cleared.Active {
		t.Fatalf("ClearMute failed: %+v err=%v", cleared, err)
	}
	advance(10 * time.Second)
	restarted.Emit(AlertEvent{
		EventType: AlertEventNodeOffline,
		Severity:  "critical",
		TargetID:  "edge-1",
		DedupKey:  "node.offline:edge-1",
		Title:     "Edge offline",
		Summary:   "edge-1 still disconnected",
	})
	if err := restarted.WaitIdle(ctx); err != nil {
		t.Fatalf("WaitIdle after unmute failed: %v", err)
	}
	if hits.Load() != hitsBeforeMute+4 {
		t.Fatalf("expected event after unmute to deliver without cooldown pollution, got delta=%d", hits.Load()-hitsBeforeMute)
	}
}

func TestAlertDeliveryPaginationSearchAndRetryErrors(t *testing.T) {
	store, vault := newTestAlertStoreAndVault(t)
	ctx := context.Background()

	shouldFail := atomic.Bool{}
	shouldFail.Store(true)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if shouldFail.Load() {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	svc := NewAlertService(store, vault, AlertServiceOptions{AllowPrivateTargets: true})
	defer func() { _ = svc.Close() }()

	ch, err := svc.CreateChannel(ctx, AlertChannelInput{
		Name:   "Retry Hook",
		Type:   AlertChannelTypeWebhook,
		Config: map[string]any{"url": srv.URL},
	})
	if err != nil {
		t.Fatalf("CreateChannel failed: %v", err)
	}
	del, err := svc.TestChannel(ctx, ch.ID)
	if err != nil || del.Status != "failed" {
		t.Fatalf("expected failed delivery, got %+v err=%v", del, err)
	}

	// Missing delivery returns ErrAlertDeliveryNotFound
	if _, err := svc.RetryDelivery(ctx, 999999); !errors.Is(err, ErrAlertDeliveryNotFound) {
		t.Fatalf("expected ErrAlertDeliveryNotFound, got %v", err)
	}

	// Disabled channel returns ErrAlertChannelDisabled
	disabled := false
	if _, err := svc.UpdateChannel(ctx, ch.ID, AlertChannelInput{
		Name:    ch.Name,
		Type:    AlertChannelTypeWebhook,
		Enabled: &disabled,
		Config:  map[string]any{"url": srv.URL},
	}); err != nil {
		t.Fatalf("disable channel failed: %v", err)
	}
	if _, err := svc.RetryDelivery(ctx, del.ID); !errors.Is(err, ErrAlertChannelDisabled) {
		t.Fatalf("expected ErrAlertChannelDisabled, got %v", err)
	}

	// Re-enable and recover endpoint -> retry succeeds
	enabled := true
	if _, err := svc.UpdateChannel(ctx, ch.ID, AlertChannelInput{
		Name:    ch.Name,
		Type:    AlertChannelTypeWebhook,
		Enabled: &enabled,
		Config:  map[string]any{"url": srv.URL},
	}); err != nil {
		t.Fatalf("enable channel failed: %v", err)
	}
	shouldFail.Store(false)
	retried, err := svc.RetryDelivery(ctx, del.ID)
	if err != nil || retried.Status != "sent" || retried.ID == del.ID {
		t.Fatalf("expected new sent delivery on retry, got %+v err=%v", retried, err)
	}

	// Deleted channel returns ErrAlertChannelNotFound
	if err := svc.DeleteChannel(ctx, ch.ID); err != nil {
		t.Fatalf("DeleteChannel failed: %v", err)
	}
	if _, err := svc.RetryDelivery(ctx, del.ID); !errors.Is(err, ErrAlertChannelNotFound) {
		t.Fatalf("expected ErrAlertChannelNotFound after deleting channel, got %v", err)
	}
}

func TestAlertDeliveryServiceIDFilterAndPagination(t *testing.T) {
	store, vault := newTestAlertStoreAndVault(t)
	ctx := context.Background()

	// Save two services on different agents
	if err := store.SaveService(ctx, storage.Service{
		ID:           101,
		Name:         "Media Web",
		EntryAgentID: "agent-a",
		Enabled:      true,
		Kind:         storage.ServiceKindWeb,
		Backends:     []storage.ServiceBackend{{URL: "http://10.0.0.1:8096"}},
	}); err != nil {
		t.Fatalf("SaveService 101 failed: %v", err)
	}
	if err := store.SaveService(ctx, storage.Service{
		ID:           202,
		Name:         "API Gateway",
		EntryAgentID: "agent-b",
		Enabled:      true,
		Kind:         storage.ServiceKindWeb,
		Backends:     []storage.ServiceBackend{{URL: "http://10.0.0.2:8080"}},
	}); err != nil {
		t.Fatalf("SaveService 202 failed: %v", err)
	}

	base := time.Date(2026, 12, 22, 8, 0, 0, 0, time.UTC)
	for i := 0; i < 5; i++ {
		target := "agent-a"
		if i%2 == 1 {
			target = "agent-b"
		}
		if _, err := store.RecordAlertDelivery(ctx, storage.AlertDeliveryRow{
			ChannelID:   "alch_1",
			ChannelName: "Ops",
			ChannelType: "webhook",
			EventType:   AlertEventNodeOffline,
			TargetID:    target,
			DedupKey:    AlertEventNodeOffline + ":" + target,
			Severity:    "critical",
			Title:       "Node offline " + target,
			Summary:     "offline " + strconv.Itoa(i),
			Status:      "sent",
			Attempts:    1,
			CreatedAt:   base.Add(time.Duration(i) * time.Minute),
		}); err != nil {
			t.Fatalf("RecordAlertDelivery[%d] failed: %v", i, err)
		}
	}

	svc := NewAlertService(store, vault, AlertServiceOptions{AllowPrivateTargets: true})
	defer func() { _ = svc.Close() }()

	// Service 101 is on agent-a (matches deliveries 0, 2, 4 -> total 3)
	p1, err := svc.QueryDeliveries(ctx, AlertDeliveryQuery{ServiceID: 101, Page: 1, PageSize: 2})
	if err != nil || p1.Total != 3 || len(p1.Deliveries) != 2 || !p1.HasMore {
		t.Fatalf("unexpected service_id=101 page 1: %+v err=%v", p1, err)
	}
	p2, err := svc.QueryDeliveries(ctx, AlertDeliveryQuery{ServiceID: 101, Page: 2, PageSize: 2})
	if err != nil || p2.Total != 3 || len(p2.Deliveries) != 1 || p2.HasMore {
		t.Fatalf("unexpected service_id=101 page 2: %+v err=%v", p2, err)
	}

	// Service 202 is on agent-b (matches deliveries 1, 3 -> total 2)
	pB, err := svc.QueryDeliveries(ctx, AlertDeliveryQuery{ServiceID: 202, Page: 1, PageSize: 5})
	if err != nil || pB.Total != 2 || len(pB.Deliveries) != 2 || pB.HasMore {
		t.Fatalf("unexpected service_id=202 page: %+v err=%v", pB, err)
	}
}

func TestAlertTelegramManagedBotTopicHTMLFallbackInlineButtonsAndMCPEvents(t *testing.T) {
	store, vault, mgr := newTelegramTestEnv(t)
	ctx := context.Background()
	admin := authz.BootstrapActor()

	var (
		mu            sync.Mutex
		requests      []map[string]any
		failParseOnce atomic.Bool
	)
	tgSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		method := parts[len(parts)-1]
		var payload map[string]any
		_ = json.NewDecoder(r.Body).Decode(&payload)
		if method == "getMe" {
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": map[string]any{"id": 1001, "username": "managed_alert_bot", "first_name": "Managed"}})
			return
		}
		if method == "sendMessage" {
			mu.Lock()
			requests = append(requests, payload)
			mu.Unlock()
			if failParseOnce.CompareAndSwap(true, false) && payload["parse_mode"] == "HTML" {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"ok":false,"error_code":400,"description":"Bad Request: can't parse entities: Unsupported start tag"}`))
				return
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": map[string]any{"message_id": 1}})
	}))
	defer tgSrv.Close()

	alertSvc := NewAlertService(store, vault, AlertServiceOptions{
		AllowPrivateTargets: true,
		RetryBaseDelay:      5 * time.Millisecond,
	})
	defer func() { _ = alertSvc.Close() }()

	tgSvc := NewTelegramBotService(store, vault, TelegramBotServiceOptions{
		AccessManager:       mgr,
		AuditStore:          store,
		Alerts:              alertSvc,
		AllowPrivateTargets: true,
	})
	defer func() { _ = tgSvc.Close() }()
	alertSvc.SetTelegramBotResolver(tgSvc)

	// Create managed bot (webhook mode so no background polling hits tgSrv).
	bot, err := tgSvc.CreateBot(ctx, admin, TelegramBotInput{
		Name:           "Shared Alert Bot",
		Mode:           TelegramModeWebhook,
		APIBaseURL:     tgSrv.URL,
		WebhookBaseURL: "https://panel.example.com",
		Secrets:        map[string]string{"bot_token": "888:MANAGED_ALERT_SECRET"},
	})
	if err != nil {
		t.Fatalf("CreateBot failed: %v", err)
	}

	// Whitelist chat -100777 as operator so inline_actions attaches buttons.
	if _, err := tgSvc.CreateBinding(ctx, admin, bot.ID, TelegramBotBindingInput{
		ChatID:         "-100777",
		AllowedUserIDs: []string{"101"},
		ChatType:       TelegramChatTypeSupergroup,
		Role:           TelegramRoleOperator,
	}); err != nil {
		t.Fatalf("CreateBinding failed: %v", err)
	}

	// Invalid message_thread_id rejected.
	if _, err := alertSvc.CreateChannel(ctx, AlertChannelInput{
		Name:   "Bad Thread",
		Type:   AlertChannelTypeTelegram,
		Config: map[string]any{"bot_id": bot.ID, "chat_id": "-100777", "message_thread_id": -5},
	}); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("expected negative message_thread_id rejected, got %v", err)
	}

	// inline_actions without bot_id rejected.
	if _, err := alertSvc.CreateChannel(ctx, AlertChannelInput{
		Name:    "Bad Inline",
		Type:    AlertChannelTypeTelegram,
		Config:  map[string]any{"chat_id": "-100777", "inline_actions": true},
		Secrets: map[string]string{"bot_token": "999:LEGACY"},
	}); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("expected inline_actions without bot_id rejected, got %v", err)
	}

	// Create managed-bot channel with NO secrets.bot_token, Forum topic, HTML, silent, inline buttons, and mcp.* events!
	ch, err := alertSvc.CreateChannel(ctx, AlertChannelInput{
		Name: "Managed Ops Topic",
		Type: AlertChannelTypeTelegram,
		Events: []string{
			AlertEventBackendUnhealthy,
			AlertEventMCPServiceChanged,
			AlertEventMCPClientRevoked,
			AlertEventMCPClientRotated,
		},
		Config: map[string]any{
			"bot_id":                   bot.ID,
			"chat_id":                  "-100777",
			"message_thread_id":        42,
			"parse_mode":               "html",
			"disable_notification":     true,
			"disable_web_page_preview": true,
			"inline_actions":           true,
		},
	})
	if err != nil {
		t.Fatalf("CreateChannel managed telegram failed: %v", err)
	}

	// 1. Test draft without secrets.bot_token works when bot_id is set.
	draftDel, err := alertSvc.TestChannelDraft(ctx, AlertChannelTestInput{
		AlertChannelInput: AlertChannelInput{
			Name: "Draft Managed",
			Type: AlertChannelTypeTelegram,
			Config: map[string]any{
				"bot_id":            bot.ID,
				"chat_id":           "-100777",
				"message_thread_id": 42,
				"parse_mode":        "html",
				"inline_actions":    true,
			},
		},
	})
	if err != nil || draftDel.Status != "sent" {
		t.Fatalf("TestChannelDraft managed bot failed: del=%+v err=%v", draftDel, err)
	}

	// 2. Emit mcp.service_changed event with HTML special chars; verify HTML escaping, topic ID, silent, inline keyboard!
	mu.Lock()
	requests = nil
	mu.Unlock()
	alertSvc.Emit(AlertEvent{
		EventType: AlertEventMCPServiceChanged,
		Severity:  "warning",
		TargetID:  "7",
		Title:     "MCP 修改服务 <script>&alert</script>",
		Summary:   "客户端 Claude 修改了服务 #7",
		Details: map[string]any{
			"service_id":  7,
			"client_id":   "mcp_1",
			"client_name": "Claude",
			"tool":        "service_update",
		},
	})
	if err := alertSvc.WaitIdle(ctx); err != nil {
		t.Fatalf("WaitIdle failed: %v", err)
	}
	mu.Lock()
	if len(requests) != 1 {
		mu.Unlock()
		t.Fatalf("expected 1 telegram sendMessage for mcp.service_changed, got %d", len(requests))
	}
	req := requests[0]
	mu.Unlock()
	if req["parse_mode"] != "HTML" || req["disable_notification"] != true || req["disable_web_page_preview"] != true {
		t.Fatalf("unexpected telegram options: %+v", req)
	}
	if int(req["message_thread_id"].(float64)) != 42 {
		t.Fatalf("expected message_thread_id=42, got %v", req["message_thread_id"])
	}
	text, _ := req["text"].(string)
	if strings.Contains(text, "<script>") || !strings.Contains(text, "&lt;script&gt;") {
		t.Fatalf("expected HTML escaped title, got %q", text)
	}
	if req["reply_markup"] == nil {
		t.Fatalf("expected inline keyboard attached for whitelisted chat, got nil")
	}

	// 3. HTML 400 parse entities triggers single-shot plain-text fallback (exactly 2 HTTP requests, no storm).
	mu.Lock()
	requests = nil
	mu.Unlock()
	failParseOnce.Store(true)
	del, err := alertSvc.TestChannel(ctx, ch.ID)
	if err != nil || del.Status != "sent" {
		t.Fatalf("expected HTML fallback to succeed, got del=%+v err=%v", del, err)
	}
	mu.Lock()
	reqCount := len(requests)
	firstPM := requests[0]["parse_mode"]
	secondPM := requests[1]["parse_mode"]
	mu.Unlock()
	if reqCount != 2 || firstPM != "HTML" || secondPM != nil {
		t.Fatalf("expected single-shot plain fallback (2 requests, HTML then plain), got count=%d first=%v second=%v", reqCount, firstPM, secondPM)
	}

	// 4. Deleting managed bot referenced by alert channel returns TelegramBotInUseError (409) with affected channels.
	err = tgSvc.DeleteBot(ctx, admin, bot.ID, false)
	var inUse *TelegramBotInUseError
	if !errors.As(err, &inUse) || len(inUse.Channels) != 1 || inUse.Channels[0].ID != ch.ID {
		t.Fatalf("expected TelegramBotInUseError listing ch.ID=%s, got %v", ch.ID, err)
	}

	// 5. Disabled managed bot produces clear redacted error on delivery.
	disabled := false
	if _, err := tgSvc.ToggleBot(ctx, admin, bot.ID, &disabled); err != nil {
		t.Fatalf("ToggleBot disable failed: %v", err)
	}
	disabledDel, err := alertSvc.TestChannel(ctx, ch.ID)
	if err != nil || disabledDel.Status != "failed" || !strings.Contains(disabledDel.ErrorMessage, "停用") {
		t.Fatalf("expected clear disabled-bot error, got del=%+v err=%v", disabledDel, err)
	}
	if strings.Contains(disabledDel.ErrorMessage, "MANAGED_ALERT_SECRET") {
		t.Fatalf("error leaked managed bot token: %q", disabledDel.ErrorMessage)
	}

	// 6. Force delete detaches & disables referencing channel and removes bot.
	if err := tgSvc.DeleteBot(ctx, admin, bot.ID, true); err != nil {
		t.Fatalf("force DeleteBot failed: %v", err)
	}
	afterCh, err := alertSvc.GetChannel(ctx, ch.ID)
	if err != nil || afterCh.Enabled || stringConfigValue(afterCh.Config, "bot_id") != "" {
		t.Fatalf("expected referencing channel disabled and detached after force delete, got %+v err=%v", afterCh, err)
	}
}

type failingRoundTripper struct {
	err error
}

func (f failingRoundTripper) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, f.err
}

func TestAlertServiceTelegramProxyAndEscapedTokenRedaction(t *testing.T) {
	t.Parallel()
	store, vault := newTestAlertStoreAndVault(t)
	ctx := context.Background()
	admin := authz.BootstrapActor()

	// Simulate a Go net/http url.Error where proxy_url lost its trailing slash / default port
	// AND the endpoint path contains URL-escaped bot token (%3A).
	rawErr := errors.New(`Post "https://api.telegram.org/bot555123%3AAA_SuperSecretBotToken_77/sendMessage": proxyconnect tcp: dial tcp 127.0.0.1:80: connect: connection refused via http://proxyuser:UltraSecretProxyPass99@127.0.0.1`)
	alertSvc := NewAlertService(store, vault, AlertServiceOptions{
		AllowPrivateTargets: true,
		HTTPClient:          &http.Client{Transport: failingRoundTripper{err: rawErr}},
	})
	defer func() { _ = alertSvc.Close() }()

	tgSvc := NewTelegramBotService(store, vault, TelegramBotServiceOptions{
		Alerts:              alertSvc,
		AllowPrivateTargets: true,
	})
	defer func() { _ = tgSvc.Close() }()
	alertSvc.SetTelegramBotResolver(tgSvc)

	bot, err := tgSvc.CreateBot(ctx, admin, TelegramBotInput{
		Name:       "ProxiedBot",
		Mode:       TelegramModePolling,
		APIBaseURL: "https://api.telegram.org",
		Secrets: map[string]string{
			"bot_token": "555123:AA_SuperSecretBotToken_77",
			"proxy_url": "http://proxyuser:UltraSecretProxyPass99@127.0.0.1:80/",
		},
	})
	if err != nil {
		t.Fatalf("CreateBot failed: %v", err)
	}

	ch, err := alertSvc.CreateChannel(ctx, AlertChannelInput{
		Name:   "Proxied TG Alert",
		Type:   AlertChannelTypeTelegram,
		Config: map[string]any{"bot_id": bot.ID, "chat_id": "12345"},
	})
	if err != nil {
		t.Fatalf("CreateChannel failed: %v", err)
	}

	del, err := alertSvc.TestChannel(ctx, ch.ID)
	if err != nil {
		t.Fatalf("TestChannel returned unexpected error: %v", err)
	}
	if del.Status != "failed" {
		t.Fatalf("expected failed delivery, got %+v", del)
	}
	if strings.Contains(del.ErrorMessage, "UltraSecretProxyPass99") {
		t.Fatalf("AlertDelivery.ErrorMessage leaked proxy password: %q", del.ErrorMessage)
	}
	if strings.Contains(del.ErrorMessage, "AA_SuperSecretBotToken_77") {
		t.Fatalf("AlertDelivery.ErrorMessage leaked URL-escaped bot token: %q", del.ErrorMessage)
	}
	if !strings.Contains(del.ErrorMessage, "[REDACTED]") {
		t.Fatalf("expected [REDACTED] markers in error message, got: %q", del.ErrorMessage)
	}
}
