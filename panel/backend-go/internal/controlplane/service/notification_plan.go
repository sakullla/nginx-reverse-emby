package service

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"strings"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

// NotificationSnapshot binds a preview to the exact dispatch inputs, including
// secret rotations that do not change the channel or managed bot identifier.
// Only opaque keyed digests leave the service. Never include them in a DTO.
type NotificationSnapshot struct {
	Channel [32]byte
	Bot     [32]byte
}

type notificationSnapshotKey struct{}

func WithExpectedNotification(ctx context.Context, expected NotificationSnapshot) context.Context {
	return context.WithValue(ctx, notificationSnapshotKey{}, expected)
}

var notificationKey = []byte(rand.Text())

func notificationDigest(parts ...any) [32]byte {
	mac := hmac.New(sha256.New, notificationKey)
	// Callers only pass stored strings, scalars and typed configuration.
	if err := json.NewEncoder(mac).Encode(parts); err != nil {
		return sha256.Sum256([]byte(rand.Text()))
	}
	return [32]byte(mac.Sum(nil))
}

func (s *AlertService) PreviewChannel(ctx context.Context, id string) (AlertChannel, NotificationSnapshot, error) {
	row, found, err := s.store.GetAlertChannel(ctx, id)
	if err != nil {
		return AlertChannel{}, NotificationSnapshot{}, err
	}
	if !found {
		return AlertChannel{}, NotificationSnapshot{}, ErrAlertChannelNotFound
	}
	secrets, err := s.resolveChannelSecrets(ctx, row.SecretRef)
	if err != nil {
		return AlertChannel{}, NotificationSnapshot{}, err
	}
	defer clearStringMap(secrets)
	ch := alertChannelFromRow(row)
	target := NotificationSnapshot{Channel: notificationDigest(row, secrets)}
	if botID := strings.TrimSpace(stringConfigValue(ch.Config, "bot_id")); ch.Type == AlertChannelTypeTelegram && botID != "" {
		resolver := s.getTelegramBotResolver()
		if resolver == nil {
			return AlertChannel{}, NotificationSnapshot{}, ErrTelegramBotNotFound
		}
		bot, err := resolver.ResolveBotForAlert(ctx, botID)
		if err != nil {
			return AlertChannel{}, NotificationSnapshot{}, err
		}
		if !bot.Enabled {
			return AlertChannel{}, NotificationSnapshot{}, ErrConflict
		}
		target.Bot = notificationDigest(bot)
	}
	return ch, target, nil
}

func syncDigest(row storage.TelegramBotRow, secrets map[string]string) [32]byte {
	// Polling advances LastOffset and UpdatedAt without changing the target.
	return notificationDigest(row.ID, row.Name, row.Enabled, row.Mode, row.BotUserID, row.BotUsername, row.APIBaseURL, row.WebhookBaseURL, secrets)
}

func (s *TelegramBotService) PreviewBotSync(ctx context.Context, id string) (TelegramBot, NotificationSnapshot, error) {
	row, found, err := s.store.GetTelegramBot(ctx, id)
	if err != nil {
		return TelegramBot{}, NotificationSnapshot{}, err
	}
	if !found {
		return TelegramBot{}, NotificationSnapshot{}, ErrTelegramBotNotFound
	}
	secrets, err := s.resolveBotSecrets(ctx, row.SecretRef)
	if err != nil {
		return TelegramBot{}, NotificationSnapshot{}, err
	}
	defer clearStringMap(secrets)
	return s.botDTOFromRow(row, 0, 0, 0), NotificationSnapshot{Bot: syncDigest(row, secrets)}, nil
}
