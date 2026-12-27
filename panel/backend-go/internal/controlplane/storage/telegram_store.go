package storage

import (
	"context"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	telegramPairingRetentionAge = 7 * 24 * time.Hour
)

// ListTelegramBots returns all managed Telegram Bots ordered by creation time and ID.
func (s *GormStore) ListTelegramBots(ctx context.Context) ([]TelegramBotRow, error) {
	if !s.hasCachedTable(&TelegramBotRow{}, (TelegramBotRow{}).TableName()) {
		return []TelegramBotRow{}, nil
	}
	var rows []TelegramBotRow
	if err := s.db.WithContext(ctx).Order("created_at ASC, id ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []TelegramBotRow{}
	}
	return rows, nil
}

// GetTelegramBot fetches a single managed Telegram Bot by ID.
func (s *GormStore) GetTelegramBot(ctx context.Context, id string) (TelegramBotRow, bool, error) {
	id = strings.TrimSpace(id)
	if id == "" || !s.hasCachedTable(&TelegramBotRow{}, (TelegramBotRow{}).TableName()) {
		return TelegramBotRow{}, false, nil
	}
	var row TelegramBotRow
	err := s.db.WithContext(ctx).Where("id = ?", id).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return TelegramBotRow{}, false, nil
	}
	if err != nil {
		return TelegramBotRow{}, false, err
	}
	return row, true, nil
}

// SaveTelegramBot upserts a managed Telegram Bot row.
func (s *GormStore) SaveTelegramBot(ctx context.Context, row TelegramBotRow) error {
	now := time.Now().UTC().Truncate(time.Microsecond)
	if row.CreatedAt.IsZero() {
		row.CreatedAt = now
	} else {
		row.CreatedAt = row.CreatedAt.UTC().Truncate(time.Microsecond)
	}
	if row.UpdatedAt.IsZero() {
		row.UpdatedAt = now
	} else {
		row.UpdatedAt = row.UpdatedAt.UTC().Truncate(time.Microsecond)
	}
	if strings.TrimSpace(row.Mode) == "" {
		row.Mode = "polling"
	}
	if strings.TrimSpace(row.APIBaseURL) == "" {
		row.APIBaseURL = "https://api.telegram.org"
	}
	if strings.TrimSpace(row.ConfiguredSecretFieldsJSON) == "" {
		row.ConfiguredSecretFieldsJSON = "[]"
	}
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		return tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "id"}},
			DoUpdates: clause.Assignments(map[string]any{
				"name":                          row.Name,
				"enabled":                       row.Enabled,
				"mode":                          row.Mode,
				"api_base_url":                  row.APIBaseURL,
				"webhook_base_url":              row.WebhookBaseURL,
				"proxy_summary":                 row.ProxySummary,
				"unauthorized_reply":            row.UnauthorizedReply,
				"secret_ref":                    row.SecretRef,
				"configured_secret_fields_json": row.ConfiguredSecretFieldsJSON,
				"bot_user_id":                   row.BotUserID,
				"bot_username":                  row.BotUsername,
				"bot_display_name":              row.BotDisplayName,
				"issuer_id":                     row.IssuerID,
				"last_offset":                   row.LastOffset,
				"updated_at":                    row.UpdatedAt,
			}),
		}).Create(&row).Error
	})
}

// UpdateTelegramBotOffset advances the polling update cursor for a bot without
// overwriting concurrent metadata edits.
func (s *GormStore) UpdateTelegramBotOffset(ctx context.Context, id string, offset int64) error {
	id = strings.TrimSpace(id)
	if id == "" || offset <= 0 {
		return nil
	}
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		return tx.Model(&TelegramBotRow{}).
			Where("id = ? AND last_offset < ?", id, offset).
			Update("last_offset", offset).Error
	})
}

// UpdateTelegramBotIdentity updates the verified getMe identity fields of a bot.
func (s *GormStore) UpdateTelegramBotIdentity(ctx context.Context, id string, userID int64, username, displayName string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		return tx.Model(&TelegramBotRow{}).
			Where("id = ?", id).
			Updates(map[string]any{
				"bot_user_id":      userID,
				"bot_username":     strings.TrimSpace(username),
				"bot_display_name": strings.TrimSpace(displayName),
				"updated_at":       now,
			}).Error
	})
}

// DeleteTelegramBot removes a bot together with its bindings and pairing codes.
func (s *GormStore) DeleteTelegramBot(ctx context.Context, id string) (bool, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return false, nil
	}
	deleted := false
	err := s.writeTransaction(ctx, func(tx *gorm.DB) error {
		if err := tx.Where("bot_id = ?", id).Delete(&TelegramPairingCodeRow{}).Error; err != nil {
			return err
		}
		if err := tx.Where("bot_id = ?", id).Delete(&TelegramBotBindingRow{}).Error; err != nil {
			return err
		}
		res := tx.Where("id = ?", id).Delete(&TelegramBotRow{})
		if res.Error != nil {
			return res.Error
		}
		deleted = res.RowsAffected > 0
		return nil
	})
	return deleted, err
}

// ListTelegramBotBindings returns whitelist bindings for a bot (or all bots if
// botID is empty) ordered by creation time and ID.
func (s *GormStore) ListTelegramBotBindings(ctx context.Context, botID string) ([]TelegramBotBindingRow, error) {
	if !s.hasCachedTable(&TelegramBotBindingRow{}, (TelegramBotBindingRow{}).TableName()) {
		return []TelegramBotBindingRow{}, nil
	}
	db := s.db.WithContext(ctx)
	if botID = strings.TrimSpace(botID); botID != "" {
		db = db.Where("bot_id = ?", botID)
	}
	var rows []TelegramBotBindingRow
	if err := db.Order("created_at ASC, id ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []TelegramBotBindingRow{}
	}
	return rows, nil
}

// GetTelegramBotBinding fetches a binding by primary key ID.
func (s *GormStore) GetTelegramBotBinding(ctx context.Context, id string) (TelegramBotBindingRow, bool, error) {
	id = strings.TrimSpace(id)
	if id == "" || !s.hasCachedTable(&TelegramBotBindingRow{}, (TelegramBotBindingRow{}).TableName()) {
		return TelegramBotBindingRow{}, false, nil
	}
	var row TelegramBotBindingRow
	err := s.db.WithContext(ctx).Where("id = ?", id).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return TelegramBotBindingRow{}, false, nil
	}
	if err != nil {
		return TelegramBotBindingRow{}, false, err
	}
	return row, true, nil
}

// GetTelegramBotBindingByChat fetches a binding by (bot_id, chat_id).
func (s *GormStore) GetTelegramBotBindingByChat(ctx context.Context, botID, chatID string) (TelegramBotBindingRow, bool, error) {
	botID = strings.TrimSpace(botID)
	chatID = strings.TrimSpace(chatID)
	if botID == "" || chatID == "" || !s.hasCachedTable(&TelegramBotBindingRow{}, (TelegramBotBindingRow{}).TableName()) {
		return TelegramBotBindingRow{}, false, nil
	}
	var row TelegramBotBindingRow
	err := s.db.WithContext(ctx).Where("bot_id = ? AND chat_id = ?", botID, chatID).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return TelegramBotBindingRow{}, false, nil
	}
	if err != nil {
		return TelegramBotBindingRow{}, false, err
	}
	return row, true, nil
}

var ErrTelegramBindingChanged = errors.New("telegram chat authorization changed")

// SaveTelegramBotBinding creates a new authorization or changes the one
// inspected by the caller. A concurrent revoke must never recreate a grant.
func (s *GormStore) SaveTelegramBotBinding(ctx context.Context, row TelegramBotBindingRow, previous *TelegramBotBindingRow) error {
	now := time.Now().UTC().Truncate(time.Microsecond)
	if row.CreatedAt.IsZero() {
		row.CreatedAt = now
	} else {
		row.CreatedAt = row.CreatedAt.UTC().Truncate(time.Microsecond)
	}
	if row.UpdatedAt.IsZero() {
		row.UpdatedAt = now
	} else {
		row.UpdatedAt = row.UpdatedAt.UTC().Truncate(time.Microsecond)
	}
	if strings.TrimSpace(row.ChatType) == "" {
		row.ChatType = "private"
	}
	if strings.TrimSpace(row.Role) == "" {
		row.Role = "readonly"
	}
	if strings.TrimSpace(row.AllowedUserIDsJSON) == "" {
		row.AllowedUserIDsJSON = "[]"
	}
	if strings.TrimSpace(row.ResourceGroupsJSON) == "" {
		row.ResourceGroupsJSON = "[]"
	}
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		return saveTelegramBotBinding(tx, row, previous)
	})
}

func saveTelegramBotBinding(tx *gorm.DB, row TelegramBotBindingRow, previous *TelegramBotBindingRow) error {
	var result *gorm.DB
	if previous == nil {
		result = tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row)
	} else {
		if previous.ID != row.ID || previous.BotID != row.BotID || previous.ChatID != row.ChatID {
			return ErrTelegramBindingChanged
		}
		result = tx.Model(&TelegramBotBindingRow{}).
			Where("id = ? AND bot_id = ? AND chat_id = ? AND updated_at = ?", row.ID, row.BotID, row.ChatID, previous.UpdatedAt).
			Where("resource_groups_json = ? AND allowed_user_ids_json = ? AND role = ? AND issuer_id = ? AND enabled = ?", previous.ResourceGroupsJSON, previous.AllowedUserIDsJSON, previous.Role, previous.IssuerID, previous.Enabled).
			Select("chat_type", "chat_title", "allowed_user_ids_json", "role", "resource_groups_json", "issuer_id", "enabled", "updated_at").UpdateColumns(&row)
	}
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrTelegramBindingChanged
	}
	return nil
}

// ApproveTelegramPairing consumes the claim and grants access atomically.
func (s *GormStore) ApproveTelegramPairing(ctx context.Context, code string, row TelegramBotBindingRow, previous *TelegramBotBindingRow, now time.Time) (bool, error) {
	approved := false
	err := s.writeTransaction(ctx, func(tx *gorm.DB) error {
		res := tx.Model(&TelegramPairingCodeRow{}).
			Where("code = ? AND bot_id = ? AND claimed_chat_id = ? AND status = ? AND expires_at > ?", code, row.BotID, row.ChatID, "claimed", now).
			Update("status", "approved")
		if res.Error != nil || res.RowsAffected == 0 {
			return res.Error
		}
		if err := saveTelegramBotBinding(tx, row, previous); err != nil {
			return err
		}
		approved = true
		return nil
	})
	return approved && err == nil, err
}

// DeleteTelegramBotBinding deletes a binding by ID.
func (s *GormStore) DeleteTelegramBotBinding(ctx context.Context, id string) (bool, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return false, nil
	}
	deleted := false
	err := s.writeTransaction(ctx, func(tx *gorm.DB) error {
		res := tx.Where("id = ?", id).Delete(&TelegramBotBindingRow{})
		if res.Error != nil {
			return res.Error
		}
		deleted = res.RowsAffected > 0
		return nil
	})
	return deleted, err
}

// CountTelegramBotBindingsByBot returns the enabled binding count per bot ID.
func (s *GormStore) CountTelegramBotBindingsByBot(ctx context.Context) (map[string]int, error) {
	out := map[string]int{}
	if !s.hasCachedTable(&TelegramBotBindingRow{}, (TelegramBotBindingRow{}).TableName()) {
		return out, nil
	}
	var rows []struct {
		BotID string `gorm:"column:bot_id"`
		Count int    `gorm:"column:cnt"`
	}
	if err := s.db.WithContext(ctx).
		Model(&TelegramBotBindingRow{}).
		Select("bot_id, COUNT(*) AS cnt").
		Where("enabled = ?", true).
		Group("bot_id").
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		if r.BotID != "" {
			out[r.BotID] = r.Count
		}
	}
	return out, nil
}

// CreateTelegramPairingCode persists a new short-lived pairing code.
func (s *GormStore) CreateTelegramPairingCode(ctx context.Context, row TelegramPairingCodeRow) error {
	now := time.Now().UTC().Truncate(time.Microsecond)
	if row.CreatedAt.IsZero() {
		row.CreatedAt = now
	} else {
		row.CreatedAt = row.CreatedAt.UTC().Truncate(time.Microsecond)
	}
	row.ExpiresAt = row.ExpiresAt.UTC().Truncate(time.Microsecond)
	if strings.TrimSpace(row.Status) == "" {
		row.Status = "pending"
	}
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		return tx.Create(&row).Error
	})
}

// GetTelegramPairingCode fetches a pairing code by its primary key code.
func (s *GormStore) GetTelegramPairingCode(ctx context.Context, code string) (TelegramPairingCodeRow, bool, error) {
	code = strings.ToUpper(strings.TrimSpace(code))
	if code == "" || !s.hasCachedTable(&TelegramPairingCodeRow{}, (TelegramPairingCodeRow{}).TableName()) {
		return TelegramPairingCodeRow{}, false, nil
	}
	var row TelegramPairingCodeRow
	err := s.db.WithContext(ctx).Where("code = ?", code).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return TelegramPairingCodeRow{}, false, nil
	}
	if err != nil {
		return TelegramPairingCodeRow{}, false, err
	}
	return row, true, nil
}

// ListTelegramPairingCodes lists pairing codes for a bot (or all bots if empty)
// ordered newest first.
func (s *GormStore) ListTelegramPairingCodes(ctx context.Context, botID string) ([]TelegramPairingCodeRow, error) {
	if !s.hasCachedTable(&TelegramPairingCodeRow{}, (TelegramPairingCodeRow{}).TableName()) {
		return []TelegramPairingCodeRow{}, nil
	}
	db := s.db.WithContext(ctx)
	if botID = strings.TrimSpace(botID); botID != "" {
		db = db.Where("bot_id = ?", botID)
	}
	var rows []TelegramPairingCodeRow
	if err := db.Order("created_at DESC, code ASC").Limit(50).Find(&rows).Error; err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []TelegramPairingCodeRow{}
	}
	return rows, nil
}

// CountActiveTelegramPairingCodes counts unexpired pending or claimed pairing
// codes for a bot.
func (s *GormStore) CountActiveTelegramPairingCodes(ctx context.Context, botID string, now time.Time) (int64, error) {
	botID = strings.TrimSpace(botID)
	if botID == "" || !s.hasCachedTable(&TelegramPairingCodeRow{}, (TelegramPairingCodeRow{}).TableName()) {
		return 0, nil
	}
	var count int64
	err := s.db.WithContext(ctx).
		Model(&TelegramPairingCodeRow{}).
		Where("bot_id = ? AND status IN ? AND expires_at > ?", botID, []string{"pending", "claimed"}, now.UTC()).
		Count(&count).Error
	return count, err
}

// CountClaimedTelegramPairingCodesByBot counts unexpired claimed pairing codes
// awaiting panel approval per bot.
func (s *GormStore) CountClaimedTelegramPairingCodesByBot(ctx context.Context, now time.Time) (map[string]int, error) {
	out := map[string]int{}
	if !s.hasCachedTable(&TelegramPairingCodeRow{}, (TelegramPairingCodeRow{}).TableName()) {
		return out, nil
	}
	var rows []struct {
		BotID string `gorm:"column:bot_id"`
		Count int    `gorm:"column:cnt"`
	}
	if err := s.db.WithContext(ctx).
		Model(&TelegramPairingCodeRow{}).
		Select("bot_id, COUNT(*) AS cnt").
		Where("status = ? AND expires_at > ?", "claimed", now.UTC()).
		Group("bot_id").
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		if r.BotID != "" {
			out[r.BotID] = r.Count
		}
	}
	return out, nil
}

// ClaimTelegramPairingCode atomically transitions a pending, unexpired pairing
// code for botID into claimed state and returns the updated row.
func (s *GormStore) ClaimTelegramPairingCode(ctx context.Context, code, botID string, claim TelegramPairingClaim, now time.Time) (TelegramPairingCodeRow, bool, error) {
	code = strings.ToUpper(strings.TrimSpace(code))
	botID = strings.TrimSpace(botID)
	if code == "" || botID == "" {
		return TelegramPairingCodeRow{}, false, nil
	}
	nowUTC := now.UTC().Truncate(time.Microsecond)
	var updated TelegramPairingCodeRow
	claimed := false
	err := s.writeTransaction(ctx, func(tx *gorm.DB) error {
		res := tx.Model(&TelegramPairingCodeRow{}).
			Where("code = ? AND bot_id = ? AND status = ? AND expires_at > ?", code, botID, "pending", nowUTC).
			Updates(map[string]any{
				"status":             "claimed",
				"claimed_chat_id":    strings.TrimSpace(claim.ChatID),
				"claimed_chat_type":  strings.TrimSpace(claim.ChatType),
				"claimed_chat_title": strings.TrimSpace(claim.ChatTitle),
				"claimed_user_id":    strings.TrimSpace(claim.UserID),
				"claimed_username":   strings.TrimSpace(claim.Username),
				"claimed_at":         nowUTC,
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return nil
		}
		claimed = true
		return tx.Where("code = ?", code).First(&updated).Error
	})
	return updated, claimed, err
}

// UpdateTelegramPairingCodeStatus atomically transitions a pairing code from
// expectedStatus (when non-empty) to newStatus.
func (s *GormStore) UpdateTelegramPairingCodeStatus(ctx context.Context, code, expectedStatus, newStatus string) (bool, error) {
	code = strings.ToUpper(strings.TrimSpace(code))
	if code == "" || strings.TrimSpace(newStatus) == "" {
		return false, nil
	}
	updated := false
	err := s.writeTransaction(ctx, func(tx *gorm.DB) error {
		q := tx.Model(&TelegramPairingCodeRow{}).Where("code = ?", code)
		if strings.TrimSpace(expectedStatus) != "" {
			q = q.Where("status = ?", strings.TrimSpace(expectedStatus))
		}
		res := q.Update("status", strings.TrimSpace(newStatus))
		if res.Error != nil {
			return res.Error
		}
		updated = res.RowsAffected > 0
		return nil
	})
	return updated, err
}

// ExpireTelegramPairingCodes marks overdue pending/claimed codes as expired and
// prunes terminal records older than telegramPairingRetentionAge.
func (s *GormStore) ExpireTelegramPairingCodes(ctx context.Context, now time.Time) (int64, error) {
	if !s.hasCachedTable(&TelegramPairingCodeRow{}, (TelegramPairingCodeRow{}).TableName()) {
		return 0, nil
	}
	nowUTC := now.UTC().Truncate(time.Microsecond)
	pruneBefore := nowUTC.Add(-telegramPairingRetentionAge)
	var affected int64
	err := s.writeTransaction(ctx, func(tx *gorm.DB) error {
		res := tx.Model(&TelegramPairingCodeRow{}).
			Where("status IN ? AND expires_at <= ?", []string{"pending", "claimed"}, nowUTC).
			Update("status", "expired")
		if res.Error != nil {
			return res.Error
		}
		affected = res.RowsAffected
		return tx.Where("status IN ? AND created_at < ?", []string{"approved", "rejected", "expired"}, pruneBefore).
			Delete(&TelegramPairingCodeRow{}).Error
	})
	return affected, err
}
