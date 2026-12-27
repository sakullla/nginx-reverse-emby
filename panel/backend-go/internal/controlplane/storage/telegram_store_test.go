package storage

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestTelegramStoreBotBindingAndPairingLifecycle(t *testing.T) {
	store, err := NewSQLiteStore(t.TempDir(), "local")
	if err != nil {
		t.Fatalf("NewSQLiteStore failed: %v", err)
	}
	defer func() { _ = store.Close() }()

	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Microsecond)

	bot := TelegramBotRow{
		ID:                         "tgbot_1",
		Name:                       "Primary Ops Bot",
		Enabled:                    true,
		Mode:                       "polling",
		APIBaseURL:                 "https://api.telegram.org",
		ProxySummary:               "socks5://proxy.example.com:1080",
		SecretRef:                  "sec_tg_1",
		ConfiguredSecretFieldsJSON: `["bot_token","proxy_url"]`,
		BotUserID:                  10001,
		BotUsername:                "nre_ops_bot",
		BotDisplayName:             "NRE Ops",
		IssuerID:                   "bootstrap",
		LastOffset:                 10,
		CreatedAt:                  now,
		UpdatedAt:                  now,
	}
	if err := store.SaveTelegramBot(ctx, bot); err != nil {
		t.Fatalf("SaveTelegramBot failed: %v", err)
	}

	got, found, err := store.GetTelegramBot(ctx, "tgbot_1")
	if err != nil || !found {
		t.Fatalf("GetTelegramBot failed: found=%v err=%v", found, err)
	}
	if got.Name != "Primary Ops Bot" || got.BotUsername != "nre_ops_bot" || got.LastOffset != 10 {
		t.Fatalf("unexpected bot row: %+v", got)
	}

	// Offset only advances monotonically
	if err := store.UpdateTelegramBotOffset(ctx, "tgbot_1", 5); err != nil {
		t.Fatalf("UpdateTelegramBotOffset lower failed: %v", err)
	}
	got, _, _ = store.GetTelegramBot(ctx, "tgbot_1")
	if got.LastOffset != 10 {
		t.Fatalf("expected offset 10 preserved, got %d", got.LastOffset)
	}
	if err := store.UpdateTelegramBotOffset(ctx, "tgbot_1", 42); err != nil {
		t.Fatalf("UpdateTelegramBotOffset higher failed: %v", err)
	}
	got, _, _ = store.GetTelegramBot(ctx, "tgbot_1")
	if got.LastOffset != 42 {
		t.Fatalf("expected offset 42, got %d", got.LastOffset)
	}

	// Identity update
	if err := store.UpdateTelegramBotIdentity(ctx, "tgbot_1", 20002, "nre_ops_v2", "NRE Ops v2"); err != nil {
		t.Fatalf("UpdateTelegramBotIdentity failed: %v", err)
	}
	got, _, _ = store.GetTelegramBot(ctx, "tgbot_1")
	if got.BotUserID != 20002 || got.BotUsername != "nre_ops_v2" || got.BotDisplayName != "NRE Ops v2" {
		t.Fatalf("unexpected identity after update: %+v", got)
	}

	// Bindings CRUD + lookup by chat + enabled counts
	b1 := TelegramBotBindingRow{
		ID:                 "tgb_1",
		BotID:              "tgbot_1",
		ChatID:             "123456",
		ChatType:           "private",
		ChatTitle:          "Admin DM",
		AllowedUserIDsJSON: `[]`,
		Role:               "operator",
		ResourceGroupsJSON: `["default"]`,
		IssuerID:           "bootstrap",
		Enabled:            true,
		CreatedAt:          now,
		UpdatedAt:          now,
	}
	b2 := TelegramBotBindingRow{
		ID:                 "tgb_2",
		BotID:              "tgbot_1",
		ChatID:             "-100999",
		ChatType:           "supergroup",
		ChatTitle:          "Ops Room",
		AllowedUserIDsJSON: `["777","888"]`,
		Role:               "readonly",
		ResourceGroupsJSON: `[]`,
		IssuerID:           "bootstrap",
		Enabled:            false,
		CreatedAt:          now.Add(time.Second),
		UpdatedAt:          now.Add(time.Second),
	}
	if err := store.SaveTelegramBotBinding(ctx, b1, nil); err != nil {
		t.Fatalf("SaveTelegramBotBinding b1 failed: %v", err)
	}
	if err := store.SaveTelegramBotBinding(ctx, b2, nil); err != nil {
		t.Fatalf("SaveTelegramBotBinding b2 failed: %v", err)
	}
	byChat, found, err := store.GetTelegramBotBindingByChat(ctx, "tgbot_1", "123456")
	if err != nil || !found || byChat.ID != "tgb_1" || byChat.Role != "operator" {
		t.Fatalf("GetTelegramBotBindingByChat unexpected: found=%v row=%+v err=%v", found, byChat, err)
	}
	counts, err := store.CountTelegramBotBindingsByBot(ctx)
	if err != nil {
		t.Fatalf("CountTelegramBotBindingsByBot failed: %v", err)
	}
	if counts["tgbot_1"] != 1 {
		t.Fatalf("expected 1 enabled binding, got %d", counts["tgbot_1"])
	}

	// Pairing codes: create, atomic claim, duplicate/wrong-bot/expired rejections
	activeCode := TelegramPairingCodeRow{
		Code:      "ABCD2345",
		BotID:     "tgbot_1",
		IssuerID:  "bootstrap",
		Status:    "pending",
		ExpiresAt: now.Add(10 * time.Minute),
		CreatedAt: now,
	}
	expiredCode := TelegramPairingCodeRow{
		Code:      "EXPD9999",
		BotID:     "tgbot_1",
		IssuerID:  "bootstrap",
		Status:    "pending",
		ExpiresAt: now.Add(-time.Minute),
		CreatedAt: now.Add(-11 * time.Minute),
	}
	if err := store.CreateTelegramPairingCode(ctx, activeCode); err != nil {
		t.Fatalf("CreateTelegramPairingCode active failed: %v", err)
	}
	if err := store.CreateTelegramPairingCode(ctx, expiredCode); err != nil {
		t.Fatalf("CreateTelegramPairingCode expired failed: %v", err)
	}

	activeCount, err := store.CountActiveTelegramPairingCodes(ctx, "tgbot_1", now)
	if err != nil || activeCount != 1 {
		t.Fatalf("expected 1 active pairing code, got %d err=%v", activeCount, err)
	}

	// Claim on wrong bot fails
	if _, ok, err := store.ClaimTelegramPairingCode(ctx, "ABCD2345", "tgbot_other", TelegramPairingClaim{ChatID: "999"}, now); err != nil || ok {
		t.Fatalf("expected wrong-bot claim rejected, got ok=%v err=%v", ok, err)
	}
	// Claim on expired code fails
	if _, ok, err := store.ClaimTelegramPairingCode(ctx, "EXPD9999", "tgbot_1", TelegramPairingClaim{ChatID: "999"}, now); err != nil || ok {
		t.Fatalf("expected expired claim rejected, got ok=%v err=%v", ok, err)
	}
	// Valid claim succeeds once
	claimed, ok, err := store.ClaimTelegramPairingCode(ctx, "abcd2345", "tgbot_1", TelegramPairingClaim{
		ChatID:    "555123",
		ChatType:  "private",
		ChatTitle: "Alice",
		UserID:    "555123",
		Username:  "alice",
	}, now)
	if err != nil || !ok || claimed.Status != "claimed" || claimed.ClaimedChatID != "555123" || claimed.ClaimedAt == nil {
		t.Fatalf("expected valid claim, got ok=%v row=%+v err=%v", ok, claimed, err)
	}
	// Duplicate claim fails
	if _, ok, err := store.ClaimTelegramPairingCode(ctx, "ABCD2345", "tgbot_1", TelegramPairingClaim{ChatID: "777"}, now); err != nil || ok {
		t.Fatalf("expected duplicate claim rejected, got ok=%v err=%v", ok, err)
	}

	claimedCounts, err := store.CountClaimedTelegramPairingCodesByBot(ctx, now)
	if err != nil || claimedCounts["tgbot_1"] != 1 {
		t.Fatalf("expected 1 claimed pairing code, got %+v err=%v", claimedCounts, err)
	}

	// A stale or misdirected approval does not consume the pending claim.
	if ok, err := store.ApproveTelegramPairing(ctx, activeCode.Code, b1, nil, now); err != nil || ok {
		t.Fatalf("approval for different chat: ok=%v err=%v", ok, err)
	}
	approved := b1
	approved.ID = "tgb_3"
	approved.ChatID = claimed.ClaimedChatID
	if ok, err := store.ApproveTelegramPairing(ctx, activeCode.Code, approved, nil, activeCode.ExpiresAt); err != nil || ok {
		t.Fatalf("expired approval: ok=%v err=%v", ok, err)
	}
	// An approval racing with a revoke must roll back consumption of the code.
	if ok, err := store.ApproveTelegramPairing(ctx, activeCode.Code, approved, &approved, now); ok || !errors.Is(err, ErrTelegramBindingChanged) {
		t.Fatalf("stale authorization restored: ok=%v err=%v", ok, err)
	}
	if ok, err := store.ApproveTelegramPairing(ctx, activeCode.Code, approved, nil, now); err != nil || !ok {
		t.Fatalf("approval failed: ok=%v err=%v", ok, err)
	}
	if got, found, err := store.GetTelegramBotBindingByChat(ctx, approved.BotID, approved.ChatID); err != nil || !found || got.ID != approved.ID {
		t.Fatalf("missing approved binding: got=%+v found=%v err=%v", got, found, err)
	}
	if ok, err := store.UpdateTelegramPairingCodeStatus(ctx, "ABCD2345", "claimed", "rejected"); err != nil || ok {
		t.Fatalf("expected second transition rejected, got ok=%v err=%v", ok, err)
	}

	// Expire overdue codes
	expiredCount, err := store.ExpireTelegramPairingCodes(ctx, now)
	if err != nil || expiredCount != 1 {
		t.Fatalf("expected 1 expired code, got %d err=%v", expiredCount, err)
	}

	// Cascading delete removes bot, bindings, and pairing codes
	deleted, err := store.DeleteTelegramBot(ctx, "tgbot_1")
	if err != nil || !deleted {
		t.Fatalf("DeleteTelegramBot failed: deleted=%v err=%v", deleted, err)
	}
	if bots, err := store.ListTelegramBots(ctx); err != nil || len(bots) != 0 {
		t.Fatalf("expected 0 bots after delete, got %d err=%v", len(bots), err)
	}
	if bindings, err := store.ListTelegramBotBindings(ctx, "tgbot_1"); err != nil || len(bindings) != 0 {
		t.Fatalf("expected 0 bindings after delete, got %d err=%v", len(bindings), err)
	}
	if codes, err := store.ListTelegramPairingCodes(ctx, "tgbot_1"); err != nil || len(codes) != 0 {
		t.Fatalf("expected 0 pairing codes after delete, got %d err=%v", len(codes), err)
	}
}
