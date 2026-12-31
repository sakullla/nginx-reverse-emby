package storage

import (
	"context"
	"encoding/json"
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
	if row.OccurredAt != nil {
		occurred := row.OccurredAt.UTC().Truncate(time.Microsecond)
		if occurred.IsZero() {
			row.OccurredAt = nil
		} else {
			row.OccurredAt = &occurred
		}
	}
	if row.Attempts < 0 || (row.Attempts == 0 && row.Status != "suppressed") {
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

func applyAlertDeliveryFilters(db *gorm.DB, query AlertDeliveryQuery) *gorm.DB {
	if channelID := strings.TrimSpace(query.ChannelID); channelID != "" {
		db = db.Where("channel_id = ?", channelID)
	}
	if ruleID := strings.TrimSpace(query.RuleID); ruleID != "" {
		db = db.Where("rule_id = ?", ruleID)
	}
	if eventType := strings.TrimSpace(query.EventType); eventType != "" {
		db = db.Where("event_type = ?", eventType)
	}
	if status := strings.TrimSpace(query.Status); status != "" {
		db = db.Where("status = ?", status)
	}
	if query.Since != nil && !query.Since.IsZero() {
		db = db.Where("created_at >= ?", query.Since.UTC())
	}
	if query.Until != nil && !query.Until.IsZero() {
		db = db.Where("created_at <= ?", query.Until.UTC())
	}
	if q := strings.ToLower(strings.TrimSpace(query.Query)); q != "" {
		like := "%" + q + "%"
		db = db.Where(
			"LOWER(title) LIKE ? OR LOWER(summary) LIKE ? OR LOWER(target_id) LIKE ? OR LOWER(error_message) LIKE ? OR LOWER(channel_name) LIKE ? OR LOWER(event_type) LIKE ? OR LOWER(rule_name) LIKE ?",
			like, like, like, like, like, like, like,
		)
	}
	return db
}

// GetAlertDelivery fetches a single alert delivery by ID.
func (s *SQLiteStore) GetAlertDelivery(ctx context.Context, id uint64) (AlertDeliveryRow, bool, error) {
	if id == 0 {
		return AlertDeliveryRow{}, false, nil
	}
	var row AlertDeliveryRow
	err := s.db.WithContext(ctx).Where("id = ?", id).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return AlertDeliveryRow{}, false, nil
	}
	if err != nil {
		return AlertDeliveryRow{}, false, err
	}
	return row, true, nil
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
	offset := query.Offset
	if offset < 0 {
		offset = 0
	}
	db := applyAlertDeliveryFilters(s.db.WithContext(ctx), query)
	var rows []AlertDeliveryRow
	if err := db.Order("created_at DESC, id DESC").Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// QueryAlertDeliveries returns matching alert deliveries ordered newest-first
// along with the total matching row count.
func (s *SQLiteStore) QueryAlertDeliveries(ctx context.Context, query AlertDeliveryQuery) (AlertDeliveryPage, error) {
	base := applyAlertDeliveryFilters(s.db.WithContext(ctx).Model(&AlertDeliveryRow{}), query)
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return AlertDeliveryPage{}, err
	}
	if total == 0 {
		return AlertDeliveryPage{Rows: []AlertDeliveryRow{}, Total: 0}, nil
	}
	db := applyAlertDeliveryFilters(s.db.WithContext(ctx), query).Order("created_at DESC, id DESC")
	if !query.Unbounded {
		limit := query.Limit
		if limit <= 0 {
			limit = alertDeliveryDefaultLimit
		}
		if limit > alertDeliveryMaxLimit {
			limit = alertDeliveryMaxLimit
		}
		offset := query.Offset
		if offset < 0 {
			offset = 0
		}
		db = db.Limit(limit).Offset(offset)
	}
	var rows []AlertDeliveryRow
	if err := db.Find(&rows).Error; err != nil {
		return AlertDeliveryPage{}, err
	}
	return AlertDeliveryPage{Rows: rows, Total: total}, nil
}

// LatestAlertDeliveriesByChannel returns the newest delivery row per channel
// using a single query without N+1 round trips.
func (s *SQLiteStore) LatestAlertDeliveriesByChannel(ctx context.Context) (map[string]AlertDeliveryRow, error) {
	var rows []AlertDeliveryRow
	err := s.db.WithContext(ctx).
		Raw(`SELECT d.*
FROM alert_deliveries d
WHERE NOT EXISTS (
	SELECT 1 FROM alert_deliveries d2
	WHERE d2.channel_id = d.channel_id
	  AND (d2.created_at > d.created_at OR (d2.created_at = d.created_at AND d2.id > d.id))
)`).
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	result := make(map[string]AlertDeliveryRow, len(rows))
	for _, row := range rows {
		if row.ChannelID == "" {
			continue
		}
		result[row.ChannelID] = row
	}
	return result, nil
}

// GetAlertMute reads the persisted global temporary alert mute state from the
// shared meta key-value table.
func (s *SQLiteStore) GetAlertMute(ctx context.Context) (AlertMuteRecord, bool, error) {
	if !s.hasCachedTable(&MetaRow{}, (MetaRow{}).TableName()) {
		return AlertMuteRecord{}, false, nil
	}
	var row MetaRow
	err := s.db.WithContext(ctx).Where("meta.key = ?", AlertGlobalMuteMetaKey).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return AlertMuteRecord{}, false, nil
	}
	if err != nil {
		return AlertMuteRecord{}, false, err
	}
	raw := strings.TrimSpace(row.Value)
	if raw == "" {
		return AlertMuteRecord{}, false, nil
	}
	var record AlertMuteRecord
	if err := json.Unmarshal([]byte(raw), &record); err != nil {
		return AlertMuteRecord{}, false, err
	}
	if record.MutedUntil.IsZero() {
		return AlertMuteRecord{}, false, nil
	}
	record.MutedUntil = record.MutedUntil.UTC()
	record.Snapshot = row.Value
	if !record.UpdatedAt.IsZero() {
		record.UpdatedAt = record.UpdatedAt.UTC()
	}
	return record, true, nil
}

type expectedMuteKey struct{}

var ErrAlertMuteChanged = errors.New("alert mute changed since preview")

// WithExpectedAlertMute makes the next mute write conditional on the exact
// record read for a preview. An empty snapshot means no record existed.
func WithExpectedAlertMute(ctx context.Context, snapshot string) context.Context {
	return context.WithValue(ctx, expectedMuteKey{}, snapshot)
}

func checkMuteWrite(result *gorm.DB) error {
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrAlertMuteChanged
	}
	return nil
}

// SaveAlertMute persists the global temporary alert mute state in the meta table.
func (s *SQLiteStore) SaveAlertMute(ctx context.Context, record AlertMuteRecord) error {
	record.MutedUntil = record.MutedUntil.UTC().Truncate(time.Microsecond)
	if record.UpdatedAt.IsZero() {
		record.UpdatedAt = time.Now().UTC().Truncate(time.Microsecond)
	} else {
		record.UpdatedAt = record.UpdatedAt.UTC().Truncate(time.Microsecond)
	}
	record.Reason = strings.TrimSpace(record.Reason)
	encoded, err := json.Marshal(record)
	if err != nil {
		return err
	}
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		if expected, conditional := ctx.Value(expectedMuteKey{}).(string); conditional {
			if expected == "" {
				return checkMuteWrite(tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&MetaRow{Key: AlertGlobalMuteMetaKey, Value: string(encoded)}))
			}
			return checkMuteWrite(tx.Model(&MetaRow{}).Where("meta.key = ? AND meta.value = ?", AlertGlobalMuteMetaKey, expected).Update("value", string(encoded)))
		}
		return tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "key"}},
			UpdateAll: true,
		}).Create(&MetaRow{
			Key:   AlertGlobalMuteMetaKey,
			Value: string(encoded),
		}).Error
	})
}

// ClearAlertMute removes the persisted global temporary alert mute entry.
func (s *SQLiteStore) ClearAlertMute(ctx context.Context) error {
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		if expected, conditional := ctx.Value(expectedMuteKey{}).(string); conditional {
			return checkMuteWrite(tx.Where("meta.key = ? AND meta.value = ?", AlertGlobalMuteMetaKey, expected).Delete(&MetaRow{}))
		}
		return tx.Where("meta.key = ?", AlertGlobalMuteMetaKey).Delete(&MetaRow{}).Error
	})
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

// ListAlertRules returns all alert rules ordered by creation time and ID.
func (s *SQLiteStore) ListAlertRules(ctx context.Context) ([]AlertRuleRow, error) {
	if !s.hasCachedTable(&AlertRuleRow{}, (AlertRuleRow{}).TableName()) {
		return []AlertRuleRow{}, nil
	}
	var rows []AlertRuleRow
	if err := s.db.WithContext(ctx).Order("created_at ASC, id ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// GetAlertRule fetches a single alert rule by ID.
func (s *SQLiteStore) GetAlertRule(ctx context.Context, id string) (AlertRuleRow, bool, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return AlertRuleRow{}, false, nil
	}
	if !s.hasCachedTable(&AlertRuleRow{}, (AlertRuleRow{}).TableName()) {
		return AlertRuleRow{}, false, nil
	}
	var row AlertRuleRow
	err := s.db.WithContext(ctx).Where("id = ?", id).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return AlertRuleRow{}, false, nil
	}
	if err != nil {
		return AlertRuleRow{}, false, err
	}
	return row, true, nil
}

// SaveAlertRule upserts an alert rule row.
func (s *SQLiteStore) SaveAlertRule(ctx context.Context, row AlertRuleRow) error {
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
	if strings.TrimSpace(row.ConditionJSON) == "" {
		row.ConditionJSON = "{}"
	}
	if strings.TrimSpace(row.ScopeJSON) == "" {
		row.ScopeJSON = "{}"
	}
	if strings.TrimSpace(row.ChannelIDsJSON) == "" {
		row.ChannelIDsJSON = "[]"
	}
	if strings.TrimSpace(row.QuietHoursJSON) == "" {
		row.QuietHoursJSON = "{}"
	}
	if strings.TrimSpace(row.Severity) == "" {
		row.Severity = "warning"
	}
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		return tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "id"}},
			DoUpdates: clause.Assignments(map[string]any{
				"name":             row.Name,
				"description":      row.Description,
				"enabled":          row.Enabled,
				"trigger_type":     row.TriggerType,
				"condition_json":   row.ConditionJSON,
				"scope_json":       row.ScopeJSON,
				"severity":         row.Severity,
				"channel_ids_json": row.ChannelIDsJSON,
				"cooldown_seconds": row.CooldownSeconds,
				"notify_recovery":  row.NotifyRecovery,
				"quiet_hours_json": row.QuietHoursJSON,
				"updated_at":       row.UpdatedAt,
			}),
		}).Create(&row).Error
	})
}

// DeleteAlertRule removes an alert rule and cascades deletion of its runtime
// evaluation states.
func (s *SQLiteStore) DeleteAlertRule(ctx context.Context, id string) (bool, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return false, nil
	}
	deleted := false
	err := s.writeTransaction(ctx, func(tx *gorm.DB) error {
		if err := tx.Where("rule_id = ?", id).Delete(&AlertRuleStateRow{}).Error; err != nil {
			return err
		}
		res := tx.Where("id = ?", id).Delete(&AlertRuleRow{})
		if res.Error != nil {
			return res.Error
		}
		deleted = res.RowsAffected > 0
		return nil
	})
	return deleted, err
}

// ReplaceAlertRules replaces all persisted alert rules inside one transaction
// and prunes rule states whose rules no longer exist.
func (s *SQLiteStore) ReplaceAlertRules(ctx context.Context, rows []AlertRuleRow) error {
	now := time.Now().UTC().Truncate(time.Microsecond)
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		if err := tx.Session(&gorm.Session{AllowGlobalUpdate: true}).Delete(&AlertRuleRow{}).Error; err != nil {
			return err
		}
		keptIDs := make([]string, 0, len(rows))
		for _, row := range rows {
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
			if strings.TrimSpace(row.ConditionJSON) == "" {
				row.ConditionJSON = "{}"
			}
			if strings.TrimSpace(row.ScopeJSON) == "" {
				row.ScopeJSON = "{}"
			}
			if strings.TrimSpace(row.ChannelIDsJSON) == "" {
				row.ChannelIDsJSON = "[]"
			}
			if strings.TrimSpace(row.QuietHoursJSON) == "" {
				row.QuietHoursJSON = "{}"
			}
			if strings.TrimSpace(row.Severity) == "" {
				row.Severity = "warning"
			}
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
			keptIDs = append(keptIDs, row.ID)
		}
		if len(keptIDs) == 0 {
			return tx.Session(&gorm.Session{AllowGlobalUpdate: true}).Delete(&AlertRuleStateRow{}).Error
		}
		return tx.Where("rule_id NOT IN ?", keptIDs).Delete(&AlertRuleStateRow{}).Error
	})
}

// ListAlertRuleStates returns persisted evaluation states for a specific rule
// (or all rules when ruleID is empty).
func (s *SQLiteStore) ListAlertRuleStates(ctx context.Context, ruleID string) ([]AlertRuleStateRow, error) {
	if !s.hasCachedTable(&AlertRuleStateRow{}, (AlertRuleStateRow{}).TableName()) {
		return []AlertRuleStateRow{}, nil
	}
	db := s.db.WithContext(ctx)
	if trimmed := strings.TrimSpace(ruleID); trimmed != "" {
		db = db.Where("rule_id = ?", trimmed)
	}
	var rows []AlertRuleStateRow
	if err := db.Order("rule_id ASC, target_key ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// SaveAlertRuleState upserts a single (rule_id, target_key) evaluation state.
func (s *SQLiteStore) SaveAlertRuleState(ctx context.Context, row AlertRuleStateRow) error {
	row.RuleID = strings.TrimSpace(row.RuleID)
	row.TargetKey = strings.TrimSpace(row.TargetKey)
	row.State = strings.TrimSpace(row.State)
	if row.RuleID == "" || row.TargetKey == "" || row.State == "" {
		return nil
	}
	if row.LastEvaluatedAt.IsZero() {
		row.LastEvaluatedAt = time.Now().UTC().Truncate(time.Microsecond)
	} else {
		row.LastEvaluatedAt = row.LastEvaluatedAt.UTC().Truncate(time.Microsecond)
	}
	if row.FirstBreachedAt != nil {
		t := row.FirstBreachedAt.UTC().Truncate(time.Microsecond)
		row.FirstBreachedAt = &t
	}
	if row.FiredAt != nil {
		t := row.FiredAt.UTC().Truncate(time.Microsecond)
		row.FiredAt = &t
	}
	if row.ResolvedAt != nil {
		t := row.ResolvedAt.UTC().Truncate(time.Microsecond)
		row.ResolvedAt = &t
	}
	row.LastSummary = truncateAlertString(row.LastSummary, alertDeliveryMaxSummaryLen)
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		return tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "rule_id"}, {Name: "target_key"}},
			DoUpdates: clause.Assignments(map[string]any{
				"state":             row.State,
				"first_breached_at": row.FirstBreachedAt,
				"fired_at":          row.FiredAt,
				"resolved_at":       row.ResolvedAt,
				"last_evaluated_at": row.LastEvaluatedAt,
				"last_value":        row.LastValue,
				"last_summary":      row.LastSummary,
			}),
		}).Create(&row).Error
	})
}

// DeleteAlertRuleState removes a single (rule_id, target_key) state entry.
func (s *SQLiteStore) DeleteAlertRuleState(ctx context.Context, ruleID, targetKey string) error {
	ruleID = strings.TrimSpace(ruleID)
	targetKey = strings.TrimSpace(targetKey)
	if ruleID == "" || targetKey == "" {
		return nil
	}
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		return tx.Where("rule_id = ? AND target_key = ?", ruleID, targetKey).Delete(&AlertRuleStateRow{}).Error
	})
}

// DeleteAlertRuleStatesByRule removes all evaluation states for a rule.
func (s *SQLiteStore) DeleteAlertRuleStatesByRule(ctx context.Context, ruleID string) error {
	ruleID = strings.TrimSpace(ruleID)
	if ruleID == "" {
		return nil
	}
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		return tx.Where("rule_id = ?", ruleID).Delete(&AlertRuleStateRow{}).Error
	})
}

// SummarizeAlertRuleStates aggregates current firing target counts and latest
// trigger timestamps across alert_rule_states and alert_deliveries per rule.
func (s *SQLiteStore) SummarizeAlertRuleStates(ctx context.Context) (map[string]AlertRuleStateSummary, error) {
	result := map[string]AlertRuleStateSummary{}
	if s.hasCachedTable(&AlertRuleStateRow{}, (AlertRuleStateRow{}).TableName()) {
		var rows []AlertRuleStateRow
		if err := s.db.WithContext(ctx).Select("rule_id", "target_key", "state", "fired_at", "last_evaluated_at").
			Order("rule_id, target_key").Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, row := range rows {
			summary := result[row.RuleID]
			if row.State == "firing" {
				summary.FiringCount++
				summary.FiringTargets = append(summary.FiringTargets, AlertRuleFiringTarget{
					TargetKey: row.TargetKey, FiredAt: row.FiredAt, LastEvaluatedAt: row.LastEvaluatedAt,
				})
			}
			if row.FiredAt != nil && !row.FiredAt.IsZero() {
				fired := row.FiredAt.UTC()
				if summary.LastFiredAt == nil || fired.After(*summary.LastFiredAt) {
					summary.LastFiredAt = &fired
				}
			}
			result[row.RuleID] = summary
		}
	}
	// Event-only rules have no firing state. A failed or silenced dispatch
	// still records a trigger. Recovery, test and manual retry timestamps
	// cannot advance it, nor can the delivery time on a pre-upgrade row.
	if s.hasCachedTable(&AlertDeliveryRow{}, (AlertDeliveryRow{}).TableName()) &&
		s.hasCachedTable(&AlertRuleRow{}, (AlertRuleRow{}).TableName()) {
		var deliveryRows []AlertDeliveryRow
		if err := s.db.WithContext(ctx).
			Raw(`SELECT d.rule_id, d.occurred_at
FROM alert_rules r
JOIN alert_deliveries d ON d.id = (
	SELECT candidate.id FROM alert_deliveries candidate
	WHERE candidate.rule_id = r.id
	  AND candidate.event_type = r.trigger_type
	  AND candidate.retry_of_delivery_id = 0
	  AND candidate.occurred_at IS NOT NULL
	ORDER BY candidate.occurred_at DESC, candidate.id DESC LIMIT 1
)`).
			Scan(&deliveryRows).Error; err != nil {
			return nil, err
		}
		for _, row := range deliveryRows {
			if row.RuleID == "" || row.OccurredAt == nil || row.OccurredAt.IsZero() {
				continue
			}
			summary := result[row.RuleID]
			occurred := row.OccurredAt.UTC()
			if summary.LastFiredAt == nil || occurred.After(*summary.LastFiredAt) {
				summary.LastFiredAt = &occurred
			}
			result[row.RuleID] = summary
		}
	}
	return result, nil
}
