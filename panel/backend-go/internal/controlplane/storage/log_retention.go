package storage

import (
	"context"
	"os"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
)

const (
	DefaultLogRetentionDays = 3
	DefaultLogRetentionAge  = DefaultLogRetentionDays * 24 * time.Hour
	DefaultLogMaxSizeMB     = 16
	minScaledLogRows        = 200
)

// ResolveLogRetentionAge returns the configured control-plane log retention
// window from NRE_LOG_RETENTION_DAYS, defaulting to 3 days for low-disk hosts.
func ResolveLogRetentionAge() time.Duration {
	if raw := strings.TrimSpace(os.Getenv("NRE_LOG_RETENTION_DAYS")); raw != "" {
		if days, err := strconv.Atoi(raw); err == nil && days > 0 {
			return time.Duration(days) * 24 * time.Hour
		}
	}
	return DefaultLogRetentionAge
}

// ResolveLogMaxSizeBytes returns the configured total log size budget from
// NRE_LOG_MAX_SIZE or NRE_LOG_MAX_SIZE_MB (default 16 MiB).
func ResolveLogMaxSizeBytes() int64 {
	for _, key := range []string{"NRE_LOG_MAX_SIZE", "NRE_LOG_MAX_SIZE_MB"} {
		if raw := strings.TrimSpace(os.Getenv(key)); raw != "" {
			if parsed, ok := parseStorageLogSizeBytes(raw); ok && parsed > 0 {
				return parsed
			}
		}
	}
	return DefaultLogMaxSizeMB << 20
}

// ResolveLogMaxRows scales a baseline row limit (calibrated for 16 MiB) using
// NRE_LOG_MAX_SIZE / NRE_LOG_MAX_SIZE_MB so low-disk hosts automatically cap
// SQLite log/event table footprint.
func ResolveLogMaxRows(defaultAt16MB int) int {
	if defaultAt16MB <= 0 {
		return 0
	}
	budgetBytes := ResolveLogMaxSizeBytes()
	baselineBytes := int64(DefaultLogMaxSizeMB << 20)
	if budgetBytes == baselineBytes {
		return defaultAt16MB
	}
	scaled := int((int64(defaultAt16MB) * budgetBytes) / baselineBytes)
	if scaled < minScaledLogRows {
		if defaultAt16MB < minScaledLogRows {
			return defaultAt16MB
		}
		return minScaledLogRows
	}
	return scaled
}

func parseStorageLogSizeBytes(raw string) (int64, bool) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return 0, false
	}
	multiplier := int64(1 << 20)
	switch {
	case strings.HasSuffix(s, "gib"):
		multiplier = 1 << 30
		s = strings.TrimSuffix(s, "gib")
	case strings.HasSuffix(s, "gb"):
		multiplier = 1 << 30
		s = strings.TrimSuffix(s, "gb")
	case strings.HasSuffix(s, "g"):
		multiplier = 1 << 30
		s = strings.TrimSuffix(s, "g")
	case strings.HasSuffix(s, "mib"):
		multiplier = 1 << 20
		s = strings.TrimSuffix(s, "mib")
	case strings.HasSuffix(s, "mb"):
		multiplier = 1 << 20
		s = strings.TrimSuffix(s, "mb")
	case strings.HasSuffix(s, "m"):
		multiplier = 1 << 20
		s = strings.TrimSuffix(s, "m")
	case strings.HasSuffix(s, "kib"):
		multiplier = 1 << 10
		s = strings.TrimSuffix(s, "kib")
	case strings.HasSuffix(s, "kb"):
		multiplier = 1 << 10
		s = strings.TrimSuffix(s, "kb")
	case strings.HasSuffix(s, "k"):
		multiplier = 1 << 10
		s = strings.TrimSuffix(s, "k")
	case strings.HasSuffix(s, "b"):
		multiplier = 1
		s = strings.TrimSuffix(s, "b")
	}
	value, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil || value <= 0 {
		return 0, false
	}
	if value > (1<<62)/multiplier {
		return 0, false
	}
	return value * multiplier, true
}

// PruneAllLogs enforces the configured retention window (default 3 days) and
// size-scaled row limits across audit_events, alert_deliveries,
// plugin_policy_events, and plugin_runtime_logs, then checkpoints SQLite WAL
// to reclaim disk space on low-disk hosts.
func (s *GormStore) PruneAllLogs(ctx context.Context, now time.Time) error {
	if s == nil || s.db == nil {
		return nil
	}
	if now.IsZero() {
		now = time.Now().UTC()
	} else {
		now = now.UTC()
	}
	maxAge := ResolveLogRetentionAge()
	cutoff := now.Add(-maxAge)

	_, auditErr := s.PruneAuditEvents(ctx, ResolveLogMaxRows(defaultAuditRetentionMaxRows), maxAge)
	alertErr := s.PruneAlertDeliveries(ctx, ResolveLogMaxRows(alertDeliveryRetentionRows), maxAge)
	policyErr := s.PrunePluginPolicyEvents(ctx, ResolveLogMaxRows(pluginPolicyEventRetentionPerPlugin), maxAge)
	pluginLogErr := s.prunePluginRuntimeLogsByAge(ctx, ResolveLogMaxRows(pluginRuntimeLogRetention), cutoff)

	if s.driver == "sqlite" {
		_ = s.db.WithContext(ctx).Exec("PRAGMA wal_checkpoint(TRUNCATE)").Error
	}
	for _, err := range []error{auditErr, alertErr, policyErr, pluginLogErr} {
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *GormStore) prunePluginRuntimeLogsByAge(ctx context.Context, maxPerInstance int, cutoff time.Time) error {
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		if !cutoff.IsZero() {
			if err := tx.Where("created_at < ?", cutoff).Delete(&PluginRuntimeLogRow{}).Error; err != nil {
				return err
			}
		}
		if maxPerInstance <= 0 {
			return nil
		}
		var instanceIDs []string
		if err := tx.Model(&PluginRuntimeLogRow{}).Distinct("instance_id").Pluck("instance_id", &instanceIDs).Error; err != nil {
			return err
		}
		for _, instanceID := range instanceIDs {
			var stale []uint64
			if err := tx.Model(&PluginRuntimeLogRow{}).
				Where("instance_id = ?", instanceID).
				Order("id DESC").
				Offset(maxPerInstance).
				Pluck("id", &stale).Error; err != nil {
				return err
			}
			if len(stale) > 0 {
				if err := tx.Where("id IN ?", stale).Delete(&PluginRuntimeLogRow{}).Error; err != nil {
					return err
				}
			}
		}
		return nil
	})
}
