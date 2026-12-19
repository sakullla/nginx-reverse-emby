package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const trafficTimeFormat = time.RFC3339

var trafficCursorLocks sync.Map

type TrafficDelta struct {
	AgentID     string
	ScopeType   string
	ScopeID     string
	BucketStart time.Time
	RXBytes     uint64
	TXBytes     uint64
}

type TrafficTrendQuery struct {
	AgentID     string
	ScopeType   string
	ScopeID     string
	Granularity string
	From        time.Time
	To          time.Time
}

type TrafficBreakdownQuery struct {
	AgentIDs    []string
	ScopeTypes  []string
	Granularity string
	From        time.Time
	To          time.Time
}

type TrafficBucketRow struct {
	AgentID     string
	ScopeType   string
	ScopeID     string
	BucketStart time.Time
	RXBytes     uint64
	TXBytes     uint64
}

type TrafficCleanupCutoff struct {
	HourlyBefore  time.Time
	DailyBefore   time.Time
	MonthlyBefore time.Time
	EventBefore   time.Time
}

type TrafficCursorDeltaResult struct {
	Previous      AgentTrafficRawCursorRow
	FoundPrevious bool
	DeltaRXBytes  uint64
	DeltaTXBytes  uint64
	CounterReset  bool
}

type TrafficCursorIngestRow struct {
	Cursor AgentTrafficRawCursorRow
	Event  *AgentTrafficEventRow
}

func (s *GormStore) GetTrafficPolicy(ctx context.Context, agentID string) (AgentTrafficPolicyRow, error) {
	agentID = s.resolveAgentID(agentID)

	var row AgentTrafficPolicyRow
	err := s.db.WithContext(ctx).
		Where("agent_id = ?", agentID).
		Limit(1).
		Find(&row).Error
	if err != nil {
		return AgentTrafficPolicyRow{}, err
	}
	if row.AgentID == "" {
		return defaultTrafficPolicy(agentID), nil
	}
	normalizeTrafficPolicyRow(&row)
	return row, nil
}

func (s *GormStore) SaveTrafficPolicy(ctx context.Context, row AgentTrafficPolicyRow) error {
	row.AgentID = s.resolveAgentID(row.AgentID)
	normalizeTrafficPolicyRow(&row)
	return saveTrafficPolicyTx(s.db.WithContext(ctx), row)
}

func saveTrafficPolicyTx(tx *gorm.DB, row AgentTrafficPolicyRow) error {
	if row.CreatedAt == "" {
		row.CreatedAt = nowTrafficTimestamp()
	}
	row.UpdatedAt = nowTrafficTimestamp()
	return tx.
		Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "agent_id"}},
			DoUpdates: clause.AssignmentColumns([]string{
				"direction",
				"cycle_start_day",
				"monthly_quota_bytes",
				"block_when_exceeded",
				"hourly_retention_days",
				"daily_retention_months",
				"monthly_retention_months",
				"updated_at",
			}),
		}).
		Create(&row).Error
}

func (s *GormStore) SaveTrafficPolicyAndRebuildMonthlySummaries(ctx context.Context, row AgentTrafficPolicyRow, rebuild bool, from, to time.Time, previousCycleStartDay int) error {
	row.AgentID = s.resolveAgentID(row.AgentID)
	normalizeTrafficPolicyRow(&row)
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		if err := saveTrafficPolicyTx(tx, row); err != nil {
			return err
		}
		if !rebuild {
			return nil
		}
		return rebuildTrafficMonthlySummariesTx(tx, row.AgentID, from, to, previousCycleStartDay)
	})
}

func (s *GormStore) ListTrafficPolicies(ctx context.Context) ([]AgentTrafficPolicyRow, error) {
	if !s.hasCachedTable(&AgentTrafficPolicyRow{}, (AgentTrafficPolicyRow{}).TableName()) {
		return []AgentTrafficPolicyRow{}, nil
	}
	var rows []AgentTrafficPolicyRow
	if err := s.db.WithContext(ctx).Order("agent_id").Find(&rows).Error; err != nil {
		return nil, err
	}
	for i := range rows {
		normalizeTrafficPolicyRow(&rows[i])
	}
	return rows, nil
}

func (s *GormStore) ReplaceTrafficPolicies(ctx context.Context, rows []AgentTrafficPolicyRow) error {
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		if err := tx.Where("1 = 1").Delete(&AgentTrafficPolicyRow{}).Error; err != nil {
			return err
		}
		for _, row := range rows {
			row.AgentID = s.resolveAgentID(row.AgentID)
			normalizeTrafficPolicyRow(&row)
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *GormStore) GetTrafficBaseline(ctx context.Context, agentID, cycleStart string) (AgentTrafficBaselineRow, bool, error) {
	agentID = s.resolveAgentID(agentID)

	var row AgentTrafficBaselineRow
	err := s.db.WithContext(ctx).
		Where("agent_id = ? AND cycle_start = ?", agentID, cycleStart).
		Limit(1).
		Find(&row).Error
	if err != nil {
		return AgentTrafficBaselineRow{}, false, err
	}
	if row.AgentID == "" {
		return AgentTrafficBaselineRow{}, false, nil
	}
	return row, true, nil
}

func (s *GormStore) SaveTrafficBaseline(ctx context.Context, row AgentTrafficBaselineRow) error {
	row.AgentID = s.resolveAgentID(row.AgentID)
	if row.CreatedAt == "" {
		row.CreatedAt = nowTrafficTimestamp()
	}
	row.UpdatedAt = nowTrafficTimestamp()
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		return tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{
				{Name: "agent_id"},
				{Name: "cycle_start"},
			},
			DoUpdates: clause.AssignmentColumns([]string{
				"raw_rx_bytes",
				"raw_tx_bytes",
				"raw_accounted_bytes",
				"adjust_used_bytes",
				"updated_at",
			}),
		}).Create(&row).Error
	})
}

func (s *GormStore) ListTrafficBaselines(ctx context.Context) ([]AgentTrafficBaselineRow, error) {
	if !s.hasCachedTable(&AgentTrafficBaselineRow{}, (AgentTrafficBaselineRow{}).TableName()) {
		return []AgentTrafficBaselineRow{}, nil
	}
	var rows []AgentTrafficBaselineRow
	if err := s.db.WithContext(ctx).Order("agent_id, cycle_start").Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func (s *GormStore) ListTrafficAgentIDs(ctx context.Context) ([]string, error) {
	agentIDs := map[string]struct{}{}
	collect := func(rows []string) {
		for _, row := range rows {
			if agentID := strings.TrimSpace(row); agentID != "" {
				agentIDs[agentID] = struct{}{}
			}
		}
	}
	if s.hasCachedTable(&AgentRow{}, (AgentRow{}).TableName()) {
		var rows []string
		if err := s.db.WithContext(ctx).Model(&AgentRow{}).Pluck("id", &rows).Error; err != nil {
			return nil, err
		}
		collect(rows)
	}
	if s.hasCachedTable(&AgentTrafficAgentRow{}, (AgentTrafficAgentRow{}).TableName()) {
		var rows []string
		if err := s.db.WithContext(ctx).Model(&AgentTrafficAgentRow{}).Pluck("agent_id", &rows).Error; err != nil {
			return nil, err
		}
		collect(rows)
	}
	out := make([]string, 0, len(agentIDs))
	for agentID := range agentIDs {
		out = append(out, agentID)
	}
	slices.Sort(out)
	return out, nil
}

func (s *GormStore) ReplaceTrafficBaselines(ctx context.Context, rows []AgentTrafficBaselineRow) error {
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		if err := tx.Where("1 = 1").Delete(&AgentTrafficBaselineRow{}).Error; err != nil {
			return err
		}
		for _, row := range rows {
			row.AgentID = s.resolveAgentID(row.AgentID)
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *GormStore) GetTrafficCursor(ctx context.Context, agentID, scopeType, scopeID string) (AgentTrafficRawCursorRow, bool, error) {
	agentID = s.resolveAgentID(agentID)
	scopeType, err := normalizeTrafficScopeType(scopeType)
	if err != nil {
		return AgentTrafficRawCursorRow{}, false, err
	}

	var row AgentTrafficRawCursorRow
	err = s.db.WithContext(ctx).
		Where("agent_id = ? AND scope_type = ? AND scope_id = ?", agentID, scopeType, scopeID).
		First(&row).Error
	if err == nil {
		return row, true, nil
	}
	if err == gorm.ErrRecordNotFound {
		return AgentTrafficRawCursorRow{}, false, nil
	}
	return AgentTrafficRawCursorRow{}, false, err
}

func (s *GormStore) SaveTrafficCursor(ctx context.Context, row AgentTrafficRawCursorRow) error {
	var err error
	row.AgentID = s.resolveAgentID(row.AgentID)
	row.ScopeType, err = normalizeTrafficScopeType(row.ScopeType)
	if err != nil {
		return err
	}
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		if err := ensureTrafficAgentTx(tx, row.AgentID, ""); err != nil {
			return err
		}
		return tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error
	})
}

func (s *GormStore) IngestTrafficCursorDelta(ctx context.Context, cursor AgentTrafficRawCursorRow, bucketStart time.Time) (TrafficCursorDeltaResult, error) {
	return s.IngestTrafficCursorDeltaWithEvent(ctx, cursor, bucketStart, nil)
}

func (s *GormStore) IngestTrafficCursorDeltaWithEvent(ctx context.Context, cursor AgentTrafficRawCursorRow, bucketStart time.Time, event *AgentTrafficEventRow) (TrafficCursorDeltaResult, error) {
	results, err := s.IngestTrafficCursorDeltasWithEvents(ctx, []TrafficCursorIngestRow{{Cursor: cursor, Event: event}}, bucketStart)
	if len(results) == 0 {
		return TrafficCursorDeltaResult{}, err
	}
	return results[0], err
}

func (s *GormStore) IngestTrafficCursorDeltasWithEvents(ctx context.Context, rows []TrafficCursorIngestRow, bucketStart time.Time) ([]TrafficCursorDeltaResult, error) {
	results := make([]TrafficCursorDeltaResult, len(rows))
	if len(rows) == 0 {
		return results, nil
	}
	normalized := make([]TrafficCursorIngestRow, len(rows))
	lockKeys := make([]string, 0, len(rows))
	seenLocks := map[string]struct{}{}
	for i, row := range rows {
		var err error
		row.Cursor.AgentID = s.resolveAgentID(row.Cursor.AgentID)
		row.Cursor.ScopeType, err = normalizeTrafficScopeType(row.Cursor.ScopeType)
		if err != nil {
			return nil, err
		}
		if row.Cursor.ObservedAt == "" {
			row.Cursor.ObservedAt = formatTrafficTime(bucketStart.UTC())
		}
		normalized[i] = row
		lockKey := trafficCursorLockKey(row.Cursor.AgentID, row.Cursor.ScopeType, row.Cursor.ScopeID)
		if _, ok := seenLocks[lockKey]; !ok {
			seenLocks[lockKey] = struct{}{}
			lockKeys = append(lockKeys, lockKey)
		}
	}
	slices.Sort(lockKeys)
	locks := make([]*sync.Mutex, 0, len(lockKeys))
	for _, key := range lockKeys {
		locks = append(locks, trafficCursorMutexForKey(key))
	}
	for _, lock := range locks {
		lock.Lock()
	}
	defer func() {
		for i := len(locks) - 1; i >= 0; i-- {
			locks[i].Unlock()
		}
	}()

	err := s.writeTransaction(ctx, func(tx *gorm.DB) error {
		policyCache := map[string]AgentTrafficPolicyRow{}
		for i, row := range normalized {
			result, err := ingestTrafficCursorDeltaTx(tx, row.Cursor, bucketStart, row.Event, policyCache)
			if err != nil {
				return err
			}
			results[i] = result
		}
		return nil
	})
	return results, err
}

func ingestTrafficCursorDeltaTx(tx *gorm.DB, cursor AgentTrafficRawCursorRow, bucketStart time.Time, event *AgentTrafficEventRow, policyCache map[string]AgentTrafficPolicyRow) (TrafficCursorDeltaResult, error) {
	var err error
	cursor.ScopeType, err = normalizeTrafficScopeType(cursor.ScopeType)
	if err != nil {
		return TrafficCursorDeltaResult{}, err
	}
	if cursor.ObservedAt == "" {
		cursor.ObservedAt = formatTrafficTime(bucketStart.UTC())
	}
	if err := ensureTrafficAgentTx(tx, cursor.AgentID, cursor.ObservedAt); err != nil {
		return TrafficCursorDeltaResult{}, err
	}

	var result TrafficCursorDeltaResult
	var previous AgentTrafficRawCursorRow
	previousLoaded := false
	if isHostTrafficScope(cursor.ScopeType) {
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("agent_id = ? AND scope_type = ? AND scope_id = ?", cursor.AgentID, cursor.ScopeType, cursor.ScopeID).
			First(&previous).Error
		if err == gorm.ErrRecordNotFound {
			return result, tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&cursor).Error
		}
		if err != nil {
			return result, err
		}
		previousLoaded = true
	}
	if !previousLoaded {
		err = tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("agent_id = ? AND scope_type = ? AND scope_id = ?", cursor.AgentID, cursor.ScopeType, cursor.ScopeID).
			First(&previous).Error
	}
	switch {
	case previousLoaded || err == nil:
		result = trafficCursorDeltaFromPrevious(cursor, previous)
	case err == gorm.ErrRecordNotFound:
		result.DeltaRXBytes = cursor.RXBytes
		result.DeltaTXBytes = cursor.TXBytes
	default:
		return result, err
	}
	if !result.FoundPrevious {
		seed := cursor
		seed.RXBytes = 0
		seed.TXBytes = 0
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&seed).Error; err != nil {
			return result, err
		}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("agent_id = ? AND scope_type = ? AND scope_id = ?", cursor.AgentID, cursor.ScopeType, cursor.ScopeID).
			First(&previous).Error; err != nil {
			return result, err
		}
		result = trafficCursorDeltaFromPrevious(cursor, previous)
	}
	if !result.FoundPrevious {
		return result, fmt.Errorf("traffic cursor seed was not found after conflict")
	}
	if result.DeltaRXBytes > 0 || result.DeltaTXBytes > 0 {
		if err := incrementTrafficBucketsTx(tx, TrafficDelta{
			AgentID:     cursor.AgentID,
			ScopeType:   cursor.ScopeType,
			ScopeID:     cursor.ScopeID,
			BucketStart: bucketStart,
			RXBytes:     result.DeltaRXBytes,
			TXBytes:     result.DeltaTXBytes,
		}, policyCache); err != nil {
			return result, err
		}
	}
	if !result.CounterReset && result.DeltaRXBytes == 0 && result.DeltaTXBytes == 0 && previous.BootID == cursor.BootID {
		return result, nil
	}
	if err := tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&cursor).Error; err != nil {
		return result, err
	}
	if event == nil || !result.CounterReset || isNoisyHostCounterRollback(cursor, result.Previous) {
		return result, nil
	}
	if event.EventType == "" {
		return result, fmt.Errorf("traffic event_type is required")
	}
	event.AgentID = cursor.AgentID
	if event.Payload == "" {
		payload, _ := json.Marshal(map[string]any{
			"scope_type":       cursor.ScopeType,
			"scope_id":         cursor.ScopeID,
			"previous_rx":      result.Previous.RXBytes,
			"previous_tx":      result.Previous.TXBytes,
			"current_rx":       cursor.RXBytes,
			"current_tx":       cursor.TXBytes,
			"previous_boot_id": result.Previous.BootID,
			"current_boot_id":  cursor.BootID,
		})
		event.Payload = string(payload)
	}
	if event.CreatedAt == "" {
		event.CreatedAt = nowTrafficTimestamp()
	}
	return result, tx.Create(event).Error
}

func isNoisyHostCounterRollback(cursor, previous AgentTrafficRawCursorRow) bool {
	return isHostTrafficScope(cursor.ScopeType) &&
		strings.TrimSpace(cursor.BootID) != "" &&
		previous.BootID == cursor.BootID &&
		(cursor.RXBytes < previous.RXBytes || cursor.TXBytes < previous.TXBytes)
}

func trafficCursorDeltaFromPrevious(cursor, previous AgentTrafficRawCursorRow) TrafficCursorDeltaResult {
	result := TrafficCursorDeltaResult{
		Previous:      previous,
		FoundPrevious: true,
	}
	bootChanged := isHostTrafficScope(cursor.ScopeType) && strings.TrimSpace(previous.BootID) != "" && strings.TrimSpace(cursor.BootID) != "" && previous.BootID != cursor.BootID
	if bootChanged {
		result.DeltaRXBytes = cursor.RXBytes
		result.CounterReset = true
	} else if cursor.RXBytes >= previous.RXBytes {
		result.DeltaRXBytes = cursor.RXBytes - previous.RXBytes
	} else {
		result.DeltaRXBytes = cursor.RXBytes
		result.CounterReset = true
	}
	if bootChanged {
		result.DeltaTXBytes = cursor.TXBytes
		result.CounterReset = true
	} else if cursor.TXBytes >= previous.TXBytes {
		result.DeltaTXBytes = cursor.TXBytes - previous.TXBytes
	} else {
		result.DeltaTXBytes = cursor.TXBytes
		result.CounterReset = true
	}
	return result
}

func isHostTrafficScope(scopeType string) bool {
	return scopeType == "host_total" || scopeType == "host_interface"
}

func trafficCursorMutex(agentID, scopeType, scopeID string) *sync.Mutex {
	return trafficCursorMutexForKey(trafficCursorLockKey(agentID, scopeType, scopeID))
}

func trafficCursorLockKey(agentID, scopeType, scopeID string) string {
	return agentID + "\x00" + scopeType + "\x00" + scopeID
}

func trafficCursorMutexForKey(key string) *sync.Mutex {
	value, _ := trafficCursorLocks.LoadOrStore(key, &sync.Mutex{})
	return value.(*sync.Mutex)
}

func (s *GormStore) IncrementTrafficBuckets(ctx context.Context, delta TrafficDelta) error {
	var err error
	delta.AgentID = s.resolveAgentID(delta.AgentID)
	delta.ScopeType, err = normalizeTrafficScopeType(delta.ScopeType)
	if err != nil {
		return err
	}
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		return incrementTrafficBucketsTx(tx, delta, nil)
	})
}

func incrementTrafficBucketsTx(tx *gorm.DB, delta TrafficDelta, policyCache map[string]AgentTrafficPolicyRow) error {
	bucketStart := delta.BucketStart
	now := nowTrafficTimestamp()
	if err := ensureTrafficAgentTx(tx, delta.AgentID, now); err != nil {
		return err
	}

	if err := incrementTrafficHourlyBucket(tx, AgentTrafficHourlyBucketRow{
		AgentID:     delta.AgentID,
		ScopeType:   delta.ScopeType,
		ScopeID:     delta.ScopeID,
		BucketStart: formatTrafficTime(localHourStart(bucketStart)),
		RXBytes:     delta.RXBytes,
		TXBytes:     delta.TXBytes,
		UpdatedAt:   now,
		CreatedAt:   now,
	}); err != nil {
		return err
	}

	dayStart := time.Date(bucketStart.Year(), bucketStart.Month(), bucketStart.Day(), 0, 0, 0, 0, bucketStart.Location())
	if err := incrementTrafficDailySummary(tx, AgentTrafficDailySummaryRow{
		AgentID:     delta.AgentID,
		ScopeType:   delta.ScopeType,
		ScopeID:     delta.ScopeID,
		PeriodStart: formatTrafficTime(dayStart),
		RXBytes:     delta.RXBytes,
		TXBytes:     delta.TXBytes,
		UpdatedAt:   now,
		CreatedAt:   now,
	}); err != nil {
		return err
	}

	monthStart, err := trafficCycleMonthStart(tx, delta.AgentID, bucketStart, policyCache)
	if err != nil {
		return err
	}
	return incrementTrafficMonthlySummary(tx, AgentTrafficMonthlySummaryRow{
		AgentID:     delta.AgentID,
		ScopeType:   delta.ScopeType,
		ScopeID:     delta.ScopeID,
		PeriodStart: formatTrafficTime(monthStart),
		RXBytes:     delta.RXBytes,
		TXBytes:     delta.TXBytes,
		UpdatedAt:   now,
		CreatedAt:   now,
	})
}

func trafficCycleMonthStart(tx *gorm.DB, agentID string, bucketStart time.Time, policyCache map[string]AgentTrafficPolicyRow) (time.Time, error) {
	policy, err := trafficPolicyForTx(tx, agentID, policyCache)
	if err != nil {
		return time.Time{}, err
	}
	return cycleMonthStart(bucketStart, policy.CycleStartDay), nil
}

func trafficPolicyForTx(tx *gorm.DB, agentID string, policyCache map[string]AgentTrafficPolicyRow) (AgentTrafficPolicyRow, error) {
	if policyCache != nil {
		if row, ok := policyCache[agentID]; ok {
			return row, nil
		}
	}
	var row AgentTrafficPolicyRow
	if err := tx.Where("agent_id = ?", agentID).Limit(1).Find(&row).Error; err != nil {
		return AgentTrafficPolicyRow{}, err
	}
	if row.AgentID == "" {
		row = defaultTrafficPolicy(agentID)
	} else {
		normalizeTrafficPolicyRow(&row)
	}
	if policyCache != nil {
		policyCache[agentID] = row
	}
	return row, nil
}

func (s *GormStore) ListTrafficTrend(ctx context.Context, query TrafficTrendQuery) ([]TrafficBucketRow, error) {
	var err error
	query.AgentID = s.resolveAgentID(query.AgentID)
	query.ScopeType, err = normalizeTrafficScopeType(query.ScopeType)
	if err != nil {
		return nil, err
	}

	switch normalizeTrafficGranularity(query.Granularity) {
	case "hour":
		var rows []AgentTrafficHourlyBucketRow
		err := applyTrafficTrendQuery(s.db.WithContext(ctx).Model(&AgentTrafficHourlyBucketRow{}), query, "bucket_start").
			Order("bucket_start").
			Find(&rows).Error
		if err != nil {
			return nil, err
		}
		return hourlyTrafficBucketRows(rows)
	case "day":
		var rows []AgentTrafficDailySummaryRow
		err := applyTrafficTrendQuery(s.db.WithContext(ctx).Model(&AgentTrafficDailySummaryRow{}), query, "period_start").
			Order("period_start").
			Find(&rows).Error
		if err != nil {
			return nil, err
		}
		return dailyTrafficBucketRows(rows)
	case "month":
		var rows []AgentTrafficMonthlySummaryRow
		err := applyTrafficTrendQuery(s.db.WithContext(ctx).Model(&AgentTrafficMonthlySummaryRow{}), query, "period_start").
			Order("period_start").
			Find(&rows).Error
		if err != nil {
			return nil, err
		}
		return monthlyTrafficBucketRows(rows)
	default:
		return nil, fmt.Errorf("unsupported traffic granularity %q", query.Granularity)
	}
}

func (s *GormStore) EarliestTrafficDailySummaryStart(ctx context.Context, agentID string) (time.Time, bool, error) {
	agentID = s.resolveAgentID(agentID)
	var row AgentTrafficDailySummaryRow
	err := s.db.WithContext(ctx).
		Model(&AgentTrafficDailySummaryRow{}).
		Where("agent_id = ?", agentID).
		Order("period_start").
		Limit(1).
		Find(&row).Error
	if err != nil {
		return time.Time{}, false, err
	}
	if row.AgentID == "" {
		return time.Time{}, false, nil
	}
	start, err := parseTrafficTime(row.PeriodStart)
	if err != nil {
		return time.Time{}, false, err
	}
	return start, true, nil
}

func (s *GormStore) ListTrafficBreakdown(ctx context.Context, query TrafficTrendQuery) ([]TrafficBucketRow, error) {
	var err error
	query.AgentID = s.resolveAgentID(query.AgentID)
	query.ScopeType, err = normalizeTrafficScopeType(query.ScopeType)
	if err != nil {
		return nil, err
	}

	switch normalizeTrafficGranularity(query.Granularity) {
	case "hour":
		var rows []trafficBreakdownRow
		err := applyTrafficBreakdownQuery(s.db.WithContext(ctx).Model(&AgentTrafficHourlyBucketRow{}), query, "bucket_start").
			Group("agent_id, scope_type, scope_id").
			Order("scope_id").
			Scan(&rows).Error
		if err != nil {
			return nil, err
		}
		return trafficBreakdownRows(rows)
	case "day":
		var rows []trafficBreakdownRow
		err := applyTrafficBreakdownQuery(s.db.WithContext(ctx).Model(&AgentTrafficDailySummaryRow{}), query, "period_start").
			Group("agent_id, scope_type, scope_id").
			Order("scope_id").
			Scan(&rows).Error
		if err != nil {
			return nil, err
		}
		return trafficBreakdownRows(rows)
	case "month":
		var rows []trafficBreakdownRow
		err := applyTrafficBreakdownQuery(s.db.WithContext(ctx).Model(&AgentTrafficMonthlySummaryRow{}), query, "period_start").
			Group("agent_id, scope_type, scope_id").
			Order("scope_id").
			Scan(&rows).Error
		if err != nil {
			return nil, err
		}
		return trafficBreakdownRows(rows)
	default:
		return nil, fmt.Errorf("unsupported traffic granularity %q", query.Granularity)
	}
}

func (s *GormStore) ListTrafficBreakdownByScopeTypes(ctx context.Context, query TrafficBreakdownQuery) ([]TrafficBucketRow, error) {
	agentIDs := normalizeTrafficAgentIDs(s, query.AgentIDs)
	scopeTypes, err := normalizeTrafficScopeTypes(query.ScopeTypes)
	if err != nil {
		return nil, err
	}
	if len(agentIDs) == 0 || len(scopeTypes) == 0 {
		return []TrafficBucketRow{}, nil
	}

	switch normalizeTrafficGranularity(query.Granularity) {
	case "hour":
		var rows []trafficBreakdownRow
		err := applyTrafficAggregateBreakdownQuery(s.db.WithContext(ctx).Model(&AgentTrafficHourlyBucketRow{}), agentIDs, scopeTypes, query.From, query.To, "bucket_start").
			Group("agent_id, scope_type, scope_id").
			Order("agent_id, scope_type, scope_id").
			Scan(&rows).Error
		if err != nil {
			return nil, err
		}
		return trafficBreakdownRows(rows)
	case "day":
		var rows []trafficBreakdownRow
		err := applyTrafficAggregateBreakdownQuery(s.db.WithContext(ctx).Model(&AgentTrafficDailySummaryRow{}), agentIDs, scopeTypes, query.From, query.To, "period_start").
			Group("agent_id, scope_type, scope_id").
			Order("agent_id, scope_type, scope_id").
			Scan(&rows).Error
		if err != nil {
			return nil, err
		}
		return trafficBreakdownRows(rows)
	case "month":
		var rows []trafficBreakdownRow
		err := applyTrafficAggregateBreakdownQuery(s.db.WithContext(ctx).Model(&AgentTrafficMonthlySummaryRow{}), agentIDs, scopeTypes, query.From, query.To, "period_start").
			Group("agent_id, scope_type, scope_id").
			Order("agent_id, scope_type, scope_id").
			Scan(&rows).Error
		if err != nil {
			return nil, err
		}
		return trafficBreakdownRows(rows)
	default:
		return nil, fmt.Errorf("unsupported traffic granularity %q", query.Granularity)
	}
}

func (s *GormStore) ListTrafficTrendByScopeTypes(ctx context.Context, query TrafficBreakdownQuery) ([]TrafficBucketRow, error) {
	agentIDs := normalizeTrafficAgentIDs(s, query.AgentIDs)
	scopeTypes, err := normalizeTrafficScopeTypes(query.ScopeTypes)
	if err != nil {
		return nil, err
	}
	if len(agentIDs) == 0 || len(scopeTypes) == 0 {
		return []TrafficBucketRow{}, nil
	}

	switch normalizeTrafficGranularity(query.Granularity) {
	case "hour":
		var rows []AgentTrafficHourlyBucketRow
		err := applyTrafficTrendByScopeTypesQuery(s.db.WithContext(ctx).Model(&AgentTrafficHourlyBucketRow{}), agentIDs, scopeTypes, query.From, query.To, "bucket_start").
			Order("agent_id, scope_type, scope_id, bucket_start").
			Find(&rows).Error
		if err != nil {
			return nil, err
		}
		return hourlyTrafficBucketRows(rows)
	case "day":
		var rows []AgentTrafficDailySummaryRow
		err := applyTrafficTrendByScopeTypesQuery(s.db.WithContext(ctx).Model(&AgentTrafficDailySummaryRow{}), agentIDs, scopeTypes, query.From, query.To, "period_start").
			Order("agent_id, scope_type, scope_id, period_start").
			Find(&rows).Error
		if err != nil {
			return nil, err
		}
		return dailyTrafficBucketRows(rows)
	case "month":
		var rows []AgentTrafficMonthlySummaryRow
		err := applyTrafficTrendByScopeTypesQuery(s.db.WithContext(ctx).Model(&AgentTrafficMonthlySummaryRow{}), agentIDs, scopeTypes, query.From, query.To, "period_start").
			Order("agent_id, scope_type, scope_id, period_start").
			Find(&rows).Error
		if err != nil {
			return nil, err
		}
		return monthlyTrafficBucketRows(rows)
	default:
		return nil, fmt.Errorf("unsupported traffic granularity %q", query.Granularity)
	}
}

func (s *GormStore) SaveTrafficEvent(ctx context.Context, row AgentTrafficEventRow) error {
	row.AgentID = s.resolveAgentID(row.AgentID)
	if strings.TrimSpace(row.EventType) == "" {
		return fmt.Errorf("traffic event_type is required")
	}
	if row.CreatedAt == "" {
		row.CreatedAt = nowTrafficTimestamp()
	}
	return s.db.WithContext(ctx).Create(&row).Error
}

func (s *GormStore) DeleteTrafficBefore(ctx context.Context, agentID string, cutoff TrafficCleanupCutoff) (int64, error) {
	agentID = s.resolveAgentID(agentID)
	var deleted int64
	err := s.writeTransaction(ctx, func(tx *gorm.DB) error {
		if !cutoff.HourlyBefore.IsZero() {
			result := tx.Where("agent_id = ? AND bucket_start < ?", agentID, formatTrafficTime(cutoff.HourlyBefore.UTC())).
				Delete(&AgentTrafficHourlyBucketRow{})
			if result.Error != nil {
				return result.Error
			}
			deleted += result.RowsAffected
		}
		if !cutoff.DailyBefore.IsZero() {
			result := tx.Where("agent_id = ? AND period_start < ?", agentID, formatTrafficTime(cutoff.DailyBefore.UTC())).
				Delete(&AgentTrafficDailySummaryRow{})
			if result.Error != nil {
				return result.Error
			}
			deleted += result.RowsAffected
		}
		if !cutoff.MonthlyBefore.IsZero() {
			result := tx.Where("agent_id = ? AND period_start < ?", agentID, formatTrafficTime(cutoff.MonthlyBefore.UTC())).
				Delete(&AgentTrafficMonthlySummaryRow{})
			if result.Error != nil {
				return result.Error
			}
			deleted += result.RowsAffected
		}
		if !cutoff.EventBefore.IsZero() {
			result := tx.Where("agent_id = ? AND created_at < ?", agentID, formatTrafficTime(cutoff.EventBefore.UTC())).
				Delete(&AgentTrafficEventRow{})
			if result.Error != nil {
				return result.Error
			}
			deleted += result.RowsAffected
		}
		return nil
	})
	return deleted, err
}

func (s *GormStore) DeleteTrafficByScope(ctx context.Context, agentID, scopeType, scopeID string) (int64, error) {
	agentID = s.resolveAgentID(agentID)
	scopeType, err := normalizeTrafficScopeType(scopeType)
	if err != nil {
		return 0, err
	}
	scopeID = strings.TrimSpace(scopeID)

	var deleted int64
	err = s.writeTransaction(ctx, func(tx *gorm.DB) error {
		count, err := deleteTrafficRows(tx, trafficScopedDataModels(), "agent_id = ? AND scope_type = ? AND scope_id = ?", agentID, scopeType, scopeID)
		if err != nil {
			return err
		}
		deleted = count
		return nil
	})
	return deleted, err
}

func (s *GormStore) DeleteTrafficByAgent(ctx context.Context, agentID string) (int64, error) {
	agentID = s.resolveAgentID(agentID)
	var deleted int64
	err := s.writeTransaction(ctx, func(tx *gorm.DB) error {
		count, err := s.deleteTrafficByAgentTx(tx, agentID)
		if err != nil {
			return err
		}
		deleted = count
		return nil
	})
	return deleted, err
}

func (s *GormStore) DeleteTrafficBucketsByAgent(ctx context.Context, agentID string) (int64, error) {
	agentID = s.resolveAgentID(agentID)
	var deleted int64
	err := s.writeTransaction(ctx, func(tx *gorm.DB) error {
		count, err := deleteTrafficRows(tx, trafficScopedDataModels(), "agent_id = ?", agentID)
		if err != nil {
			return err
		}
		deleted = count
		return nil
	})
	return deleted, err
}

func (s *GormStore) DeleteTrafficBucketsByAgentInWindow(ctx context.Context, agentID string, from, to time.Time) (int64, error) {
	agentID = s.resolveAgentID(agentID)
	var deleted int64
	err := s.writeTransaction(ctx, func(tx *gorm.DB) error {
		count, err := deleteTrafficBucketRowsInWindow(tx, agentID, from, to)
		if err != nil {
			return err
		}
		deleted = count
		return nil
	})
	return deleted, err
}

func (s *GormStore) RebuildTrafficMonthlySummaries(ctx context.Context, agentID string, from, to time.Time) error {
	agentID = s.resolveAgentID(agentID)
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		return rebuildTrafficMonthlySummariesTx(tx, agentID, from, to, 0)
	})
}

func rebuildTrafficMonthlySummariesTx(tx *gorm.DB, agentID string, from, to time.Time, previousCycleStartDay int) error {
	policy, err := trafficPolicyForTx(tx, agentID, nil)
	if err != nil {
		return err
	}
	loc := from.Location()
	if loc == nil {
		loc = time.UTC
	}
	monthlyFrom := cycleMonthStart(from.In(loc), policy.CycleStartDay)
	monthlyTo := cycleMonthEnd(to.In(loc), policy.CycleStartDay)
	if monthlyTo.Equal(monthlyFrom) {
		monthlyTo = monthlyTo.AddDate(0, 1, 0)
	}
	return rebuildMonthlyTrafficBuckets(tx, agentID, monthlyFrom, monthlyTo, previousCycleStartDay)
}

func (s *GormStore) deleteTrafficByAgentTx(tx *gorm.DB, agentID string) (int64, error) {
	return deleteTrafficRows(tx, trafficAgentDataModels(), "agent_id = ?", agentID)
}

func trafficScopedDataModels() []any {
	return []any{
		&AgentTrafficHourlyBucketRow{},
		&AgentTrafficDailySummaryRow{},
		&AgentTrafficMonthlySummaryRow{},
	}
}

func trafficAgentDataModels() []any {
	return []any{
		&AgentTrafficAgentRow{},
		&AgentTrafficPolicyRow{},
		&AgentTrafficBaselineRow{},
		&AgentTrafficRawCursorRow{},
		&AgentTrafficHourlyBucketRow{},
		&AgentTrafficDailySummaryRow{},
		&AgentTrafficMonthlySummaryRow{},
		&AgentTrafficEventRow{},
	}
}

func ensureTrafficAgentTx(tx *gorm.DB, agentID, observedAt string) error {
	agentID = strings.TrimSpace(agentID)
	if agentID == "" {
		return nil
	}
	now := strings.TrimSpace(observedAt)
	if now == "" {
		now = nowTrafficTimestamp()
	}
	return tx.
		Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "agent_id"}},
			DoUpdates: clause.Assignments(map[string]any{
				"updated_at": now,
			}),
		}).
		Create(&AgentTrafficAgentRow{
			AgentID:   agentID,
			UpdatedAt: now,
			CreatedAt: now,
		}).Error
}

func deleteTrafficRows(tx *gorm.DB, models []any, query string, args ...any) (int64, error) {
	var deleted int64
	for _, model := range models {
		if !tx.Migrator().HasTable(model) {
			continue
		}
		result := tx.Where(query, args...).Delete(model)
		if result.Error != nil {
			return 0, result.Error
		}
		deleted += result.RowsAffected
	}
	return deleted, nil
}

func deleteTrafficBucketRowsInWindow(tx *gorm.DB, agentID string, from, to time.Time) (int64, error) {
	var deleted int64
	policy, err := trafficPolicyForTx(tx, agentID, nil)
	if err != nil {
		return 0, err
	}
	monthlyFrom := cycleMonthStart(from, policy.CycleStartDay)
	monthlyTo := cycleMonthEnd(to, policy.CycleStartDay)
	for _, target := range []struct {
		model      any
		timeColumn string
		from       time.Time
		to         time.Time
	}{
		{model: &AgentTrafficHourlyBucketRow{}, timeColumn: "bucket_start", from: from, to: to},
		{model: &AgentTrafficDailySummaryRow{}, timeColumn: "period_start", from: from, to: to},
		{model: &AgentTrafficMonthlySummaryRow{}, timeColumn: "period_start", from: monthlyFrom, to: monthlyTo},
	} {
		if !tx.Migrator().HasTable(target.model) {
			continue
		}
		result := tx.Where(
			"agent_id = ? AND "+target.timeColumn+" >= ? AND "+target.timeColumn+" < ?",
			agentID,
			formatTrafficTime(target.from),
			formatTrafficTime(target.to),
		).Delete(target.model)
		if result.Error != nil {
			return 0, result.Error
		}
		deleted += result.RowsAffected
	}
	if err := rebuildMonthlyTrafficBuckets(tx, agentID, monthlyFrom, monthlyTo, 0); err != nil {
		return 0, err
	}
	return deleted, nil
}

func cycleMonthStart(value time.Time, cycleStartDay int) time.Time {
	day := normalizeCycleStartDay(cycleStartDay)
	local := value
	candidate := time.Date(local.Year(), local.Month(), day, 0, 0, 0, 0, local.Location())
	if local.Before(candidate) {
		return candidate.AddDate(0, -1, 0)
	}
	return candidate
}

func cycleMonthEnd(value time.Time, cycleStartDay int) time.Time {
	start := cycleMonthStart(value, cycleStartDay)
	if value.Equal(start) {
		return start
	}
	return start.AddDate(0, 1, 0)
}

func normalizeCycleStartDay(day int) int {
	if day < 1 || day > 28 {
		return 1
	}
	return day
}

func rebuildMonthlyTrafficBuckets(tx *gorm.DB, agentID string, from, to time.Time, previousCycleStartDay int) error {
	if !tx.Migrator().HasTable(&AgentTrafficDailySummaryRow{}) || !tx.Migrator().HasTable(&AgentTrafficMonthlySummaryRow{}) {
		return nil
	}
	policy, err := trafficPolicyForTx(tx, agentID, nil)
	if err != nil {
		return err
	}
	var dailyRows []AgentTrafficDailySummaryRow
	if err := tx.Model(&AgentTrafficDailySummaryRow{}).
		Where("agent_id = ? AND period_start >= ? AND period_start < ?", agentID, formatTrafficTime(from), formatTrafficTime(to)).
		Order("agent_id, scope_type, scope_id, period_start").
		Find(&dailyRows).Error; err != nil {
		return err
	}
	type key struct {
		agentID     string
		scopeType   string
		scopeID     string
		periodStart string
	}
	type sourceRow struct {
		row         AgentTrafficDailySummaryRow
		periodStart time.Time
	}
	monthlyRows := map[key]AgentTrafficMonthlySummaryRow{}
	sourceRows := make([]sourceRow, 0, len(dailyRows))
	now := nowTrafficTimestamp()
	for _, daily := range dailyRows {
		periodStart, err := parseTrafficTime(daily.PeriodStart)
		if err != nil {
			return err
		}
		sourceRows = append(sourceRows, sourceRow{row: daily, periodStart: periodStart})
		monthStart := cycleMonthStart(periodStart.In(from.Location()), policy.CycleStartDay)
		k := key{
			agentID:     daily.AgentID,
			scopeType:   daily.ScopeType,
			scopeID:     daily.ScopeID,
			periodStart: formatTrafficTime(monthStart),
		}
		row := monthlyRows[k]
		row.AgentID = daily.AgentID
		row.ScopeType = daily.ScopeType
		row.ScopeID = daily.ScopeID
		row.PeriodStart = k.periodStart
		row.RXBytes += daily.RXBytes
		row.TXBytes += daily.TXBytes
		monthlyRows[k] = row
	}
	residualRows := map[key]AgentTrafficMonthlySummaryRow{}
	for _, source := range sourceRows {
		var existing []AgentTrafficMonthlySummaryRow
		query := tx.Model(&AgentTrafficMonthlySummaryRow{}).
			Where("agent_id = ? AND scope_type = ? AND scope_id = ?", source.row.AgentID, source.row.ScopeType, source.row.ScopeID)
		if previousCycleStartDay > 0 {
			previousMonthStart := cycleMonthStart(source.periodStart.In(from.Location()), previousCycleStartDay)
			query = query.Where("period_start = ?", formatTrafficTime(previousMonthStart))
		} else {
			query = query.Where(
				"period_start > ? AND period_start <= ?",
				formatTrafficTime(source.periodStart.AddDate(0, -1, 0)),
				formatTrafficTime(source.periodStart),
			)
		}
		if err := query.Find(&existing).Error; err != nil {
			return err
		}
		for _, monthly := range existing {
			k := key{
				agentID:     monthly.AgentID,
				scopeType:   monthly.ScopeType,
				scopeID:     monthly.ScopeID,
				periodStart: monthly.PeriodStart,
			}
			row, ok := residualRows[k]
			if !ok {
				row = monthly
			}
			row.RXBytes = subtractUint64Floor(row.RXBytes, source.row.RXBytes)
			row.TXBytes = subtractUint64Floor(row.TXBytes, source.row.TXBytes)
			residualRows[k] = row
		}
	}
	for k, row := range residualRows {
		if rebuilt, ok := monthlyRows[k]; ok {
			rebuilt.RXBytes += row.RXBytes
			rebuilt.TXBytes += row.TXBytes
			monthlyRows[k] = rebuilt
			continue
		}
		result := tx.Where(
			"agent_id = ? AND scope_type = ? AND scope_id = ? AND period_start = ?",
			k.agentID,
			k.scopeType,
			k.scopeID,
			k.periodStart,
		).Delete(&AgentTrafficMonthlySummaryRow{})
		if result.Error != nil {
			return result.Error
		}
		if row.RXBytes == 0 && row.TXBytes == 0 {
			continue
		}
		row.UpdatedAt = now
		if row.CreatedAt == "" {
			row.CreatedAt = now
		}
		if err := incrementTrafficMonthlySummary(tx, row); err != nil {
			return err
		}
	}
	for k, rebuilt := range monthlyRows {
		if previousCycleStartDay > 0 {
			var existing AgentTrafficMonthlySummaryRow
			if err := tx.Model(&AgentTrafficMonthlySummaryRow{}).
				Where("agent_id = ? AND scope_type = ? AND scope_id = ? AND period_start = ?", k.agentID, k.scopeType, k.scopeID, k.periodStart).
				Limit(1).
				Find(&existing).Error; err != nil {
				return err
			}
			if existing.AgentID != "" {
				rebuilt.RXBytes += retainedMonthlyResidualBytes(existing.RXBytes, rebuilt.RXBytes)
				rebuilt.TXBytes += retainedMonthlyResidualBytes(existing.TXBytes, rebuilt.TXBytes)
				monthlyRows[k] = rebuilt
			}
		}
		result := tx.Where(
			"agent_id = ? AND scope_type = ? AND scope_id = ? AND period_start = ?",
			k.agentID,
			k.scopeType,
			k.scopeID,
			k.periodStart,
		).Delete(&AgentTrafficMonthlySummaryRow{})
		if result.Error != nil {
			return result.Error
		}
	}
	for _, row := range monthlyRows {
		if err := incrementTrafficMonthlySummary(tx, AgentTrafficMonthlySummaryRow{
			AgentID:     row.AgentID,
			ScopeType:   row.ScopeType,
			ScopeID:     row.ScopeID,
			PeriodStart: row.PeriodStart,
			RXBytes:     row.RXBytes,
			TXBytes:     row.TXBytes,
			UpdatedAt:   now,
			CreatedAt:   now,
		}); err != nil {
			return err
		}
	}
	return nil
}

func subtractUint64Floor(value, delta uint64) uint64 {
	if delta >= value {
		return 0
	}
	return value - delta
}

func retainedMonthlyResidualBytes(existing, rebuilt uint64) uint64 {
	if existing == rebuilt {
		return 0
	}
	if existing < rebuilt {
		return existing
	}
	return existing - rebuilt
}

func incrementTrafficHourlyBucket(tx *gorm.DB, row AgentTrafficHourlyBucketRow) error {
	return tx.Clauses(clause.OnConflict{
		Columns: []clause.Column{
			{Name: "agent_id"},
			{Name: "scope_type"},
			{Name: "scope_id"},
			{Name: "bucket_start"},
		},
		DoUpdates: clause.Assignments(map[string]any{
			"rx_bytes":   gorm.Expr("rx_bytes + ?", row.RXBytes),
			"tx_bytes":   gorm.Expr("tx_bytes + ?", row.TXBytes),
			"updated_at": row.UpdatedAt,
		}),
	}).Create(&row).Error
}

func incrementTrafficDailySummary(tx *gorm.DB, row AgentTrafficDailySummaryRow) error {
	return tx.Clauses(clause.OnConflict{
		Columns: []clause.Column{
			{Name: "agent_id"},
			{Name: "scope_type"},
			{Name: "scope_id"},
			{Name: "period_start"},
		},
		DoUpdates: clause.Assignments(map[string]any{
			"rx_bytes":   gorm.Expr("rx_bytes + ?", row.RXBytes),
			"tx_bytes":   gorm.Expr("tx_bytes + ?", row.TXBytes),
			"updated_at": row.UpdatedAt,
		}),
	}).Create(&row).Error
}

func incrementTrafficMonthlySummary(tx *gorm.DB, row AgentTrafficMonthlySummaryRow) error {
	return tx.Clauses(clause.OnConflict{
		Columns: []clause.Column{
			{Name: "agent_id"},
			{Name: "scope_type"},
			{Name: "scope_id"},
			{Name: "period_start"},
		},
		DoUpdates: clause.Assignments(map[string]any{
			"rx_bytes":   gorm.Expr("rx_bytes + ?", row.RXBytes),
			"tx_bytes":   gorm.Expr("tx_bytes + ?", row.TXBytes),
			"updated_at": row.UpdatedAt,
		}),
	}).Create(&row).Error
}

func applyTrafficTrendQuery(tx *gorm.DB, query TrafficTrendQuery, timeColumn string) *gorm.DB {
	tx = tx.Where("agent_id = ?", query.AgentID)
	if query.ScopeType != "" {
		tx = tx.Where("scope_type = ?", query.ScopeType)
		tx = tx.Where("scope_id = ?", query.ScopeID)
	}
	if !query.From.IsZero() {
		tx = tx.Where(timeColumn+" >= ?", formatTrafficTime(query.From.UTC()))
	}
	if !query.To.IsZero() {
		tx = tx.Where(timeColumn+" < ?", formatTrafficTime(query.To.UTC()))
	}
	return tx
}

func applyTrafficBreakdownQuery(tx *gorm.DB, query TrafficTrendQuery, timeColumn string) *gorm.DB {
	tx = tx.
		Select("agent_id, scope_type, scope_id, SUM(rx_bytes) AS rx_bytes, SUM(tx_bytes) AS tx_bytes").
		Where("agent_id = ? AND scope_type = ?", query.AgentID, query.ScopeType)
	if !query.From.IsZero() {
		tx = tx.Where(timeColumn+" >= ?", formatTrafficTime(query.From.UTC()))
	}
	if !query.To.IsZero() {
		tx = tx.Where(timeColumn+" < ?", formatTrafficTime(query.To.UTC()))
	}
	return tx
}

func applyTrafficAggregateBreakdownQuery(tx *gorm.DB, agentIDs, scopeTypes []string, from, to time.Time, timeColumn string) *gorm.DB {
	tx = tx.
		Select("agent_id, scope_type, scope_id, SUM(rx_bytes) AS rx_bytes, SUM(tx_bytes) AS tx_bytes").
		Where("agent_id IN ? AND scope_type IN ?", agentIDs, scopeTypes)
	if !from.IsZero() {
		tx = tx.Where(timeColumn+" >= ?", formatTrafficTime(from.UTC()))
	}
	if !to.IsZero() {
		tx = tx.Where(timeColumn+" < ?", formatTrafficTime(to.UTC()))
	}
	return tx
}

func applyTrafficTrendByScopeTypesQuery(tx *gorm.DB, agentIDs, scopeTypes []string, from, to time.Time, timeColumn string) *gorm.DB {
	tx = tx.Where("agent_id IN ? AND scope_type IN ?", agentIDs, scopeTypes)
	if !from.IsZero() {
		tx = tx.Where(timeColumn+" >= ?", formatTrafficTime(from.UTC()))
	}
	if !to.IsZero() {
		tx = tx.Where(timeColumn+" < ?", formatTrafficTime(to.UTC()))
	}
	return tx
}

func normalizeTrafficAgentIDs(s *GormStore, values []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		agentID := s.resolveAgentID(value)
		if _, ok := seen[agentID]; ok {
			continue
		}
		seen[agentID] = struct{}{}
		out = append(out, agentID)
	}
	slices.Sort(out)
	return out
}

func normalizeTrafficScopeTypes(values []string) ([]string, error) {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		scopeType, err := normalizeTrafficScopeType(value)
		if err != nil {
			return nil, err
		}
		if _, ok := seen[scopeType]; ok {
			continue
		}
		seen[scopeType] = struct{}{}
		out = append(out, scopeType)
	}
	slices.Sort(out)
	return out, nil
}

type trafficBreakdownRow struct {
	AgentID   string
	ScopeType string
	ScopeID   string
	RXBytes   uint64
	TXBytes   uint64
}

func trafficBreakdownRows(rows []trafficBreakdownRow) ([]TrafficBucketRow, error) {
	out := make([]TrafficBucketRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, TrafficBucketRow{
			AgentID:   row.AgentID,
			ScopeType: row.ScopeType,
			ScopeID:   row.ScopeID,
			RXBytes:   row.RXBytes,
			TXBytes:   row.TXBytes,
		})
	}
	return out, nil
}

func defaultTrafficPolicy(agentID string) AgentTrafficPolicyRow {
	defaultMonthly := 36
	return AgentTrafficPolicyRow{
		AgentID:                agentID,
		Direction:              "both",
		CycleStartDay:          1,
		HourlyRetentionDays:    30,
		DailyRetentionMonths:   3,
		MonthlyRetentionMonths: &defaultMonthly,
	}
}

func normalizeTrafficPolicyRow(row *AgentTrafficPolicyRow) {
	if strings.TrimSpace(row.Direction) == "" {
		row.Direction = "both"
	}
	if row.CycleStartDay == 0 {
		row.CycleStartDay = 1
	}
	if row.HourlyRetentionDays == 0 {
		row.HourlyRetentionDays = 30
	}
	if row.DailyRetentionMonths == 0 {
		row.DailyRetentionMonths = 3
	}
	if row.MonthlyRetentionMonths != nil && *row.MonthlyRetentionMonths == 0 {
		defaultMonthly := 36
		row.MonthlyRetentionMonths = &defaultMonthly
	}
}

func normalizeTrafficScopeType(scopeType string) (string, error) {
	scopeType = strings.TrimSpace(scopeType)
	if scopeType == "" {
		return "", fmt.Errorf("traffic scope_type is required")
	}
	return scopeType, nil
}

func normalizeTrafficGranularity(granularity string) string {
	switch strings.ToLower(strings.TrimSpace(granularity)) {
	case "", "hour", "hourly":
		return "hour"
	case "day", "daily":
		return "day"
	case "month", "monthly":
		return "month"
	default:
		return strings.ToLower(strings.TrimSpace(granularity))
	}
}

func hourlyTrafficBucketRows(rows []AgentTrafficHourlyBucketRow) ([]TrafficBucketRow, error) {
	out := make([]TrafficBucketRow, 0, len(rows))
	for _, row := range rows {
		bucketStart, err := parseTrafficTime(row.BucketStart)
		if err != nil {
			return nil, err
		}
		out = append(out, TrafficBucketRow{
			AgentID:     row.AgentID,
			ScopeType:   row.ScopeType,
			ScopeID:     row.ScopeID,
			BucketStart: bucketStart,
			RXBytes:     row.RXBytes,
			TXBytes:     row.TXBytes,
		})
	}
	return out, nil
}

func dailyTrafficBucketRows(rows []AgentTrafficDailySummaryRow) ([]TrafficBucketRow, error) {
	out := make([]TrafficBucketRow, 0, len(rows))
	for _, row := range rows {
		bucketStart, err := parseTrafficTime(row.PeriodStart)
		if err != nil {
			return nil, err
		}
		out = append(out, TrafficBucketRow{
			AgentID:     row.AgentID,
			ScopeType:   row.ScopeType,
			ScopeID:     row.ScopeID,
			BucketStart: bucketStart,
			RXBytes:     row.RXBytes,
			TXBytes:     row.TXBytes,
		})
	}
	return out, nil
}

func monthlyTrafficBucketRows(rows []AgentTrafficMonthlySummaryRow) ([]TrafficBucketRow, error) {
	out := make([]TrafficBucketRow, 0, len(rows))
	for _, row := range rows {
		bucketStart, err := parseTrafficTime(row.PeriodStart)
		if err != nil {
			return nil, err
		}
		out = append(out, TrafficBucketRow{
			AgentID:     row.AgentID,
			ScopeType:   row.ScopeType,
			ScopeID:     row.ScopeID,
			BucketStart: bucketStart,
			RXBytes:     row.RXBytes,
			TXBytes:     row.TXBytes,
		})
	}
	return out, nil
}

func formatTrafficTime(value time.Time) string {
	return value.UTC().Format(trafficTimeFormat)
}

func localHourStart(value time.Time) time.Time {
	return LocalHourStart(value)
}

func LocalHourStart(value time.Time) time.Time {
	return value.Add(-time.Duration(value.Minute())*time.Minute -
		time.Duration(value.Second())*time.Second -
		time.Duration(value.Nanosecond())*time.Nanosecond)
}

func parseTrafficTime(value string) (time.Time, error) {
	return time.Parse(trafficTimeFormat, value)
}

func nowTrafficTimestamp() string {
	return formatTrafficTime(time.Now())
}

// ListTrafficPoliciesForAgents returns the traffic policy of every given
// agent in one query, keyed by the resolved agent ID. Agents without a
// stored policy get the default policy, exactly like GetTrafficPolicy.
func (s *GormStore) ListTrafficPoliciesForAgents(ctx context.Context, agentIDs []string) (map[string]AgentTrafficPolicyRow, error) {
	ids := normalizeTrafficAgentIDs(s, agentIDs)
	out := make(map[string]AgentTrafficPolicyRow, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var rows []AgentTrafficPolicyRow
	if err := s.db.WithContext(ctx).Where("agent_id IN ?", ids).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		normalizeTrafficPolicyRow(&row)
		out[row.AgentID] = row
	}
	for _, id := range ids {
		if _, ok := out[id]; !ok {
			out[id] = defaultTrafficPolicy(id)
		}
	}
	return out, nil
}

// TrafficBaselineKey identifies one cycle baseline of one agent.
type TrafficBaselineKey struct {
	AgentID    string
	CycleStart string
}

// ListTrafficBaselinesForAgents reads the baselines of the given (agent,
// cycle start) pairs in one query. Pairs without a baseline are absent.
func (s *GormStore) ListTrafficBaselinesForAgents(ctx context.Context, keys []TrafficBaselineKey) (map[TrafficBaselineKey]AgentTrafficBaselineRow, error) {
	out := make(map[TrafficBaselineKey]AgentTrafficBaselineRow, len(keys))
	if len(keys) == 0 {
		return out, nil
	}
	wanted := make(map[TrafficBaselineKey]struct{}, len(keys))
	agentIDs := make([]string, 0, len(keys))
	cycleStarts := make([]string, 0, len(keys))
	for _, key := range keys {
		key.AgentID = s.resolveAgentID(key.AgentID)
		wanted[key] = struct{}{}
		agentIDs = append(agentIDs, key.AgentID)
		cycleStarts = append(cycleStarts, key.CycleStart)
	}
	agentIDs = normalizeTrafficAgentIDs(s, agentIDs)
	cycleStarts = uniqueNonEmptyStrings(cycleStarts)
	if len(cycleStarts) == 0 {
		return out, nil
	}
	var rows []AgentTrafficBaselineRow
	if err := s.db.WithContext(ctx).Where("agent_id IN ? AND cycle_start IN ?", agentIDs, cycleStarts).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		key := TrafficBaselineKey{AgentID: row.AgentID, CycleStart: row.CycleStart}
		if _, ok := wanted[key]; ok {
			out[key] = row
		}
	}
	return out, nil
}
