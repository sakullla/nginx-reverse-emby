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
	alertDeliveryDefaultLimit  = 50
	alertDeliveryMaxLimit      = 200
	alertDeliveryRetentionRows = 2000
	alertDeliveryRetentionAge  = 30 * 24 * time.Hour
	alertDeliveryMaxSummaryLen = 2048
	alertDeliveryMaxErrorLen   = 1024
	alertDeliveryMaxTitleLen   = 255
)

// ListAlertChannels returns all alert notification channels ordered by creation
// time and ID.
func (s *SQLiteStore) ListAlertChannels(ctx context.Context) ([]AlertChannelRow, error) {
	var rows []AlertChannelRow
	if err := s.db.WithContext(ctx).Order("created_at ASC, id ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// GetAlertChannel fetches a single alert channel by ID.
func (s *SQLiteStore) GetAlertChannel(ctx context.Context, id string) (AlertChannelRow, bool, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return AlertChannelRow{}, false, nil
	}
	var row AlertChannelRow
	err := s.db.WithContext(ctx).Where("id = ?", id).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return AlertChannelRow{}, false, nil
	}
	if err != nil {
		return AlertChannelRow{}, false, err
	}
	return row, true, nil
}

// SaveAlertChannel upserts an alert notification channel row.
func (s *SQLiteStore) SaveAlertChannel(ctx context.Context, row AlertChannelRow) error {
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
	if strings.TrimSpace(row.EventsJSON) == "" {
		row.EventsJSON = "[]"
	}
	if strings.TrimSpace(row.ConfigJSON) == "" {
		row.ConfigJSON = "{}"
	}
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		return tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "id"}},
			DoUpdates: clause.Assignments(map[string]any{
				"name":             row.Name,
				"type":             row.Type,
				"enabled":          row.Enabled,
				"events_json":      row.EventsJSON,
				"config_json":      row.ConfigJSON,
				"secret_ref":       row.SecretRef,
				"cooldown_seconds": row.CooldownSeconds,
				"updated_at":       row.UpdatedAt,
			}),
		}).Create(&row).Error
	})
}

// DeleteAlertChannel deletes an alert channel by ID and returns true if a row
// was removed.
func (s *SQLiteStore) DeleteAlertChannel(ctx context.Context, id string) (bool, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return false, nil
	}
	deleted := false
	err := s.writeTransaction(ctx, func(tx *gorm.DB) error {
		res := tx.Where("id = ?", id).Delete(&AlertChannelRow{})
		if res.Error != nil {
			return res.Error
		}
		deleted = res.RowsAffected > 0
		return nil
	})
	return deleted, err
}

// RecordAlertDelivery persists a delivery attempt and prunes stale history
// according to bounded retention limits.
func (s *SQLiteStore) RecordAlertDelivery(ctx context.Context, row AlertDeliveryRow) (AlertDeliveryRow, error) {
	if row.CreatedAt.IsZero() {
		row.CreatedAt = time.Now().UTC().Truncate(time.Microsecond)
	} else {
		row.CreatedAt = row.CreatedAt.UTC().Truncate(time.Microsecond)
	}
	if row.Attempts <= 0 {
		row.Attempts = 1
	}
	row.Title = truncateAlertString(row.Title, alertDeliveryMaxTitleLen)
	row.Summary = truncateAlertString(row.Summary, alertDeliveryMaxSummaryLen)
	row.ErrorMessage = truncateAlertString(row.ErrorMessage, alertDeliveryMaxErrorLen)

	err := s.writeTransaction(ctx, func(tx *gorm.DB) error {
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
		cutoff := row.CreatedAt.Add(-ResolveLogRetentionAge())
		return pruneAlertDeliveriesTx(tx, ResolveLogMaxRows(alertDeliveryRetentionRows), cutoff)
	})
	return row, err
}

// PruneAlertDeliveries enforces bounded row-count and age retention on
// alert_deliveries.
func (s *SQLiteStore) PruneAlertDeliveries(ctx context.Context, maxRows int, maxAge time.Duration) error {
	if maxRows <= 0 {
		maxRows = alertDeliveryRetentionRows
	}
	var cutoff time.Time
	if maxAge > 0 {
		cutoff = time.Now().UTC().Truncate(time.Microsecond).Add(-maxAge)
	}
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		return pruneAlertDeliveriesTx(tx, maxRows, cutoff)
	})
}

func pruneAlertDeliveriesTx(tx *gorm.DB, maxRows int, cutoff time.Time) error {
	if !cutoff.IsZero() {
		if err := tx.Where("created_at < ?", cutoff).Delete(&AlertDeliveryRow{}).Error; err != nil {
			return err
		}
	}
	if maxRows > 0 {
		var stale []uint64
		if err := tx.Model(&AlertDeliveryRow{}).
			Order("created_at DESC, id DESC").
			Offset(maxRows).
			Pluck("id", &stale).Error; err != nil {
			return err
		}
		if len(stale) > 0 {
			if err := tx.Where("id IN ?", stale).Delete(&AlertDeliveryRow{}).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

// ListAlertDeliveries returns recent alert deliveries ordered newest-first.
func (s *SQLiteStore) ListAlertDeliveries(ctx context.Context, query AlertDeliveryQuery) ([]AlertDeliveryRow, error) {
	limit := query.Limit
	if limit <= 0 {
		limit = alertDeliveryDefaultLimit
	}
	if limit > alertDeliveryMaxLimit {
		limit = alertDeliveryMaxLimit
	}
	db := s.db.WithContext(ctx)
	if channelID := strings.TrimSpace(query.ChannelID); channelID != "" {
		db = db.Where("channel_id = ?", channelID)
	}
	if eventType := strings.TrimSpace(query.EventType); eventType != "" {
		db = db.Where("event_type = ?", eventType)
	}
	if status := strings.TrimSpace(query.Status); status != "" {
		db = db.Where("status = ?", status)
	}
	var rows []AlertDeliveryRow
	if err := db.Order("created_at DESC, id DESC").Limit(limit).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// ClearAlertDeliveries deletes all persisted alert delivery history rows and
// returns the number of deleted rows without modifying alert channels.
func (s *SQLiteStore) ClearAlertDeliveries(ctx context.Context) (int64, error) {
	var deleted int64
	err := s.writeTransaction(ctx, func(tx *gorm.DB) error {
		res := tx.Session(&gorm.Session{AllowGlobalUpdate: true}).Delete(&AlertDeliveryRow{})
		if res.Error != nil {
			return res.Error
		}
		deleted = res.RowsAffected
		return nil
	})
	return deleted, err
}

// HasRecentAlertDelivery reports whether a successful delivery for (channelID,
// dedupKey) already exists at or after since. When since is zero, any
// historical successful delivery matches (used for per-billing-cycle dedup).
func (s *SQLiteStore) HasRecentAlertDelivery(ctx context.Context, channelID, dedupKey string, since time.Time) (bool, error) {
	channelID = strings.TrimSpace(channelID)
	dedupKey = strings.TrimSpace(dedupKey)
	if channelID == "" || dedupKey == "" {
		return false, nil
	}
	db := s.db.WithContext(ctx).Model(&AlertDeliveryRow{}).
		Where("channel_id = ? AND dedup_key = ? AND status = ?", channelID, dedupKey, "sent")
	if !since.IsZero() {
		db = db.Where("created_at >= ?", since.UTC())
	}
	var count int64
	if err := db.Limit(1).Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

// GetTrafficWarningThreshold returns the stored warning threshold percent for
// an agent, or found=false when unset.
func (s *SQLiteStore) GetTrafficWarningThreshold(ctx context.Context, agentID string) (int, bool, error) {
	agentID = strings.TrimSpace(agentID)
	if agentID == "" {
		return 0, false, nil
	}
	if !s.hasCachedTable(&AlertTrafficThresholdRow{}, (AlertTrafficThresholdRow{}).TableName()) {
		return 0, false, nil
	}
	var row AlertTrafficThresholdRow
	err := s.db.WithContext(ctx).Where("agent_id = ?", agentID).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	return row.WarningThresholdPercent, true, nil
}

// SaveTrafficWarningThreshold persists an agent's traffic quota warning
// threshold percent (0..100).
func (s *SQLiteStore) SaveTrafficWarningThreshold(ctx context.Context, agentID string, percent int) error {
	agentID = strings.TrimSpace(agentID)
	if agentID == "" {
		return nil
	}
	row := AlertTrafficThresholdRow{
		AgentID:                 agentID,
		WarningThresholdPercent: percent,
		UpdatedAt:               time.Now().UTC().Truncate(time.Microsecond),
	}
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		return tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "agent_id"}},
			DoUpdates: clause.Assignments(map[string]any{
				"warning_threshold_percent": row.WarningThresholdPercent,
				"updated_at":                row.UpdatedAt,
			}),
		}).Create(&row).Error
	})
}

// ListAlertNodeStates returns all persisted node online/offline states.
func (s *SQLiteStore) ListAlertNodeStates(ctx context.Context) ([]AlertNodeStateRow, error) {
	if !s.hasCachedTable(&AlertNodeStateRow{}, (AlertNodeStateRow{}).TableName()) {
		return []AlertNodeStateRow{}, nil
	}
	var rows []AlertNodeStateRow
	if err := s.db.WithContext(ctx).Order("agent_id ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// SaveAlertNodeState persists an agent's observed online/offline state.
func (s *SQLiteStore) SaveAlertNodeState(ctx context.Context, row AlertNodeStateRow) error {
	row.AgentID = strings.TrimSpace(row.AgentID)
	row.Status = strings.TrimSpace(row.Status)
	if row.AgentID == "" || row.Status == "" {
		return nil
	}
	if row.UpdatedAt.IsZero() {
		row.UpdatedAt = time.Now().UTC().Truncate(time.Microsecond)
	} else {
		row.UpdatedAt = row.UpdatedAt.UTC().Truncate(time.Microsecond)
	}
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		return tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "agent_id"}},
			DoUpdates: clause.AssignmentColumns([]string{"status", "updated_at"}),
		}).Create(&row).Error
	})
}

func truncateAlertString(raw string, maxBytes int) string {
	trimmed := strings.TrimSpace(raw)
	if maxBytes > 0 && len(trimmed) > maxBytes {
		return trimmed[:maxBytes]
	}
	return trimmed
}
