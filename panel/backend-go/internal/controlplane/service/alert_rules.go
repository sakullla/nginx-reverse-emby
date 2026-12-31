package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

const (
	AlertRuleScopeAll      = "all"
	AlertRuleScopeNodes    = "nodes"
	AlertRuleScopeServices = "services"
	AlertRuleScopeTags     = "tags"

	alertRuleDefaultResourceThreshold = 85.0
	alertRuleDefaultHysteresisPercent = 5.0
	alertRuleMaxHysteresisPercent     = 20.0
	alertRuleDefaultCertDays          = 14
	alertRuleMaxCertDays              = 365
	alertRuleDefaultTrafficThreshold  = 80.0
	alertRuleMaxDurationSeconds       = 86400
	alertRuleMaxNameLen               = 120
	alertRuleMaxDescriptionLen        = 512
)

var validAlertRuleTriggerTypes = map[string]struct{}{
	AlertEventBackendUnhealthy:    {},
	AlertEventNodeOffline:         {},
	AlertEventCertExpiring:        {},
	AlertEventCertRenewalFailed:   {},
	AlertEventTrafficQuotaWarning: {},
	AlertEventTrafficQuotaBlocked: {},
	AlertEventPKIAlert:            {},
	AlertEventMCPServiceChanged:   {},
	AlertEventMCPClientRevoked:    {},
	AlertEventMCPClientRotated:    {},
	AlertEventNodeCPUHigh:         {},
	AlertEventNodeMemoryHigh:      {},
	AlertEventNodeDiskHigh:        {},
}

var validAlertRuleSeverities = map[string]struct{}{
	"info":     {},
	"warning":  {},
	"critical": {},
}

// AlertRuleCondition holds strongly typed condition parameters per trigger_type.
type AlertRuleCondition struct {
	ThresholdPercent  *float64 `json:"threshold_percent,omitempty"`
	DurationSeconds   *int     `json:"duration_seconds,omitempty"`
	HysteresisPercent *float64 `json:"hysteresis_percent,omitempty"`
	DaysBeforeExpiry  *int     `json:"days_before_expiry,omitempty"`
}

// AlertRuleScope restricts which entities a rule applies to.
type AlertRuleScope struct {
	Mode       string   `json:"mode"`
	NodeIDs    []string `json:"node_ids,omitempty"`
	ServiceIDs []int    `json:"service_ids,omitempty"`
	Tags       []string `json:"tags,omitempty"`
}

// AlertRuleQuietHours suppresses automatic notifications during a daily window.
type AlertRuleQuietHours struct {
	Enabled  bool   `json:"enabled"`
	Start    string `json:"start,omitempty"`
	End      string `json:"end,omitempty"`
	Timezone string `json:"timezone,omitempty"`
	Days     []int  `json:"days,omitempty"`
}

// AlertRule is the API representation of a configurable alert rule.
type AlertRule struct {
	ID              string              `json:"id"`
	Name            string              `json:"name"`
	Description     string              `json:"description,omitempty"`
	Enabled         bool                `json:"enabled"`
	TriggerType     string              `json:"trigger_type"`
	Condition       AlertRuleCondition  `json:"condition"`
	Scope           AlertRuleScope      `json:"scope"`
	Severity        string              `json:"severity"`
	ChannelIDs      []string            `json:"channel_ids"`
	CooldownSeconds int                 `json:"cooldown_seconds"`
	NotifyRecovery  bool                `json:"notify_recovery"`
	QuietHours      AlertRuleQuietHours `json:"quiet_hours"`
	FiringCount     int                 `json:"firing_count"`
	// Never marshal raw target keys. HTTP checks target visibility separately
	// from the rule's scope before projecting current objects and their links.
	FiringTargets   []storage.AlertRuleFiringTarget `json:"-"`
	FiringUnknown   bool                            `json:"-"`
	LastTriggeredAt string                          `json:"last_triggered_at,omitempty"`
	CreatedAt       string                          `json:"created_at"`
	UpdatedAt       string                          `json:"updated_at"`
}

// AlertRuleInput is the request payload for creating or updating an alert rule.
type AlertRuleInput struct {
	Name            string               `json:"name"`
	Description     string               `json:"description,omitempty"`
	Enabled         *bool                `json:"enabled,omitempty"`
	TriggerType     string               `json:"trigger_type"`
	Condition       *AlertRuleCondition  `json:"condition,omitempty"`
	Scope           *AlertRuleScope      `json:"scope,omitempty"`
	Severity        string               `json:"severity,omitempty"`
	ChannelIDs      []string             `json:"channel_ids"`
	CooldownSeconds *int                 `json:"cooldown_seconds,omitempty"`
	NotifyRecovery  *bool                `json:"notify_recovery,omitempty"`
	QuietHours      *AlertRuleQuietHours `json:"quiet_hours,omitempty"`
}

// AlertRuleTestResult reports the outcome of a synchronous rule dry-run/test.
type AlertRuleTestResult struct {
	RuleID     string          `json:"rule_id"`
	RuleName   string          `json:"rule_name"`
	Deliveries []AlertDelivery `json:"deliveries"`
}

func isResourceRuleTrigger(trigger string) bool {
	switch trigger {
	case AlertEventNodeCPUHigh, AlertEventNodeMemoryHigh, AlertEventNodeDiskHigh:
		return true
	default:
		return false
	}
}

func recoveryEventForTrigger(trigger string) string {
	switch trigger {
	case AlertEventBackendUnhealthy:
		return AlertEventBackendRecovered
	case AlertEventNodeOffline:
		return AlertEventNodeRecovered
	case AlertEventTrafficQuotaBlocked:
		return AlertEventTrafficQuotaRecovered
	case AlertEventNodeCPUHigh:
		return AlertEventNodeCPURecovered
	case AlertEventNodeMemoryHigh:
		return AlertEventNodeMemoryRecovered
	case AlertEventNodeDiskHigh:
		return AlertEventNodeDiskRecovered
	default:
		return ""
	}
}

func triggerForRecoveryEvent(eventType string) string {
	switch eventType {
	case AlertEventBackendRecovered:
		return AlertEventBackendUnhealthy
	case AlertEventNodeRecovered:
		return AlertEventNodeOffline
	case AlertEventTrafficQuotaRecovered:
		return AlertEventTrafficQuotaBlocked
	case AlertEventNodeCPURecovered:
		return AlertEventNodeCPUHigh
	case AlertEventNodeMemoryRecovered:
		return AlertEventNodeMemoryHigh
	case AlertEventNodeDiskRecovered:
		return AlertEventNodeDiskHigh
	default:
		return ""
	}
}

func (r AlertRule) effectiveThresholdPercent() float64 {
	if r.Condition.ThresholdPercent != nil {
		return *r.Condition.ThresholdPercent
	}
	if r.TriggerType == AlertEventTrafficQuotaWarning {
		return alertRuleDefaultTrafficThreshold
	}
	return alertRuleDefaultResourceThreshold
}

func (r AlertRule) effectiveDurationSeconds() int {
	if r.Condition.DurationSeconds != nil {
		return *r.Condition.DurationSeconds
	}
	return 0
}

func (r AlertRule) effectiveHysteresisPercent() float64 {
	if r.Condition.HysteresisPercent != nil {
		return *r.Condition.HysteresisPercent
	}
	return alertRuleDefaultHysteresisPercent
}

func (r AlertRule) effectiveDaysBeforeExpiry() int {
	if r.Condition.DaysBeforeExpiry != nil {
		return *r.Condition.DaysBeforeExpiry
	}
	return alertRuleDefaultCertDays
}

// ListRules returns all configured alert rules enriched with live firing count
// and latest trigger timestamps.
func (s *AlertService) ListRules(ctx context.Context) ([]AlertRule, error) {
	rows, err := s.store.ListAlertRules(ctx)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return []AlertRule{}, nil
	}
	summaries, err := s.store.SummarizeAlertRuleStates(ctx)
	if err != nil {
		return nil, err
	}
	rules := make([]AlertRule, 0, len(rows))
	for _, row := range rows {
		rule := alertRuleFromRow(row)
		rule.applySummary(summaries[row.ID], row.UpdatedAt)
		rules = append(rules, rule)
	}
	return rules, nil
}

// GetRule fetches a single alert rule by ID with its runtime firing summary.
func (s *AlertService) GetRule(ctx context.Context, id string) (AlertRule, error) {
	row, found, err := s.store.GetAlertRule(ctx, id)
	if err != nil {
		return AlertRule{}, err
	}
	if !found {
		return AlertRule{}, ErrAlertRuleNotFound
	}
	rule := alertRuleFromRow(row)
	if summaries, err := s.store.SummarizeAlertRuleStates(ctx); err == nil {
		rule.applySummary(summaries[row.ID], row.UpdatedAt)
	} else {
		// Keep rule management operational without claiming a clear state.
		rule.FiringUnknown = true
	}
	return rule, nil
}

func (r *AlertRule) applySummary(summary storage.AlertRuleStateSummary, updatedAt time.Time) {
	if summary.LastFiredAt != nil && !summary.LastFiredAt.IsZero() {
		r.LastTriggeredAt = summary.LastFiredAt.UTC().Format(time.RFC3339)
	}
	if r.FiringTargetKind() == "" {
		return
	}
	// Editing a rule can change its scope. Existing target rows are
	// reconciled on the next evaluation, not as part of that edit.
	for _, target := range summary.FiringTargets {
		if target.LastEvaluatedAt.Before(updatedAt) {
			r.FiringUnknown = true
			return
		}
	}
	r.FiringCount = summary.FiringCount
	r.FiringTargets = summary.FiringTargets
}

// FiringTargetKind names the monitored resource. Disabled rules and
// event-only routing have no ongoing per-target evaluation.
func (r AlertRule) FiringTargetKind() string {
	if !r.Enabled {
		return ""
	}
	switch {
	case r.TriggerType == AlertEventCertExpiring:
		return "certificate"
	case isResourceRuleTrigger(r.TriggerType), r.TriggerType == AlertEventTrafficQuotaWarning,
		r.TriggerType == AlertEventNodeOffline && r.effectiveDurationSeconds() > 0:
		return "agent"
	default:
		return ""
	}
}

// CreateRule validates and persists a new alert rule.
func (s *AlertService) CreateRule(ctx context.Context, input AlertRuleInput) (AlertRule, error) {
	ruleID := randomAlertRuleID()
	row, err := s.prepareRuleRow(ctx, ruleID, nil, input, true)
	if err != nil {
		return AlertRule{}, err
	}
	if err := s.store.SaveAlertRule(ctx, row); err != nil {
		return AlertRule{}, err
	}
	return alertRuleFromRow(row), nil
}

// UpdateRule validates and updates an existing alert rule.
func (s *AlertService) UpdateRule(ctx context.Context, id string, input AlertRuleInput) (AlertRule, error) {
	existing, found, err := s.store.GetAlertRule(ctx, id)
	if err != nil {
		return AlertRule{}, err
	}
	if !found {
		return AlertRule{}, ErrAlertRuleNotFound
	}
	row, err := s.prepareRuleRow(ctx, existing.ID, &existing, input, true)
	if err != nil {
		return AlertRule{}, err
	}
	if err := s.store.SaveAlertRule(ctx, row); err != nil {
		return AlertRule{}, err
	}
	if !row.Enabled || row.TriggerType != existing.TriggerType {
		_ = s.store.DeleteAlertRuleStatesByRule(ctx, row.ID)
	}
	return s.GetRule(ctx, row.ID)
}

// DeleteRule removes an alert rule and cascades deletion of its runtime states.
func (s *AlertService) DeleteRule(ctx context.Context, id string) error {
	deleted, err := s.store.DeleteAlertRule(ctx, id)
	if err != nil {
		return err
	}
	if !deleted {
		return ErrAlertRuleNotFound
	}
	return nil
}

// TestRule sends an immediate synchronous [测试] preview alert to every enabled
// channel bound to the rule, bypassing quiet hours, global mute, and cooldown.
func (s *AlertService) TestRule(ctx context.Context, id string) (AlertRuleTestResult, error) {
	row, found, err := s.store.GetAlertRule(ctx, id)
	if err != nil {
		return AlertRuleTestResult{}, err
	}
	if !found {
		return AlertRuleTestResult{}, ErrAlertRuleNotFound
	}
	rule := alertRuleFromRow(row)
	if len(rule.ChannelIDs) == 0 {
		return AlertRuleTestResult{}, fmt.Errorf("%w: alert rule has no target channels", ErrInvalidArgument)
	}

	channels := make([]storage.AlertChannelRow, 0, len(rule.ChannelIDs))
	foundAny := false
	for _, chID := range rule.ChannelIDs {
		chRow, ok, err := s.store.GetAlertChannel(ctx, chID)
		if err != nil {
			return AlertRuleTestResult{}, err
		}
		if !ok {
			continue
		}
		foundAny = true
		if !chRow.Enabled {
			continue
		}
		channels = append(channels, chRow)
	}
	if !foundAny {
		return AlertRuleTestResult{}, ErrAlertChannelNotFound
	}
	if len(channels) == 0 {
		return AlertRuleTestResult{}, ErrAlertChannelDisabled
	}

	now := s.now().UTC()
	event := AlertEvent{
		EventType: AlertEventTest,
		Severity:  rule.Severity,
		TargetID:  rule.ID,
		DedupKey:  fmt.Sprintf("%s:rule:%s:%d", AlertEventTest, rule.ID, now.UnixNano()),
		RuleID:    rule.ID,
		RuleName:  rule.Name,
		Title:     fmt.Sprintf("[测试] %s", rule.Name),
		Summary:   fmt.Sprintf("这是一条来自报警规则「%s」（触发类型：%s）的试运行测试通知。", rule.Name, rule.TriggerType),
		Details: map[string]any{
			"rule_id":      rule.ID,
			"rule_name":    rule.Name,
			"trigger_type": rule.TriggerType,
			"test":         true,
		},
		OccurredAt: now,
	}

	deliveries := make([]AlertDelivery, 0, len(channels))
	for _, chRow := range channels {
		delivery, err := s.deliverToChannel(ctx, chRow, event, 0)
		if err != nil {
			return AlertRuleTestResult{}, err
		}
		deliveries = append(deliveries, delivery)
	}
	return AlertRuleTestResult{
		RuleID:     rule.ID,
		RuleName:   rule.Name,
		Deliveries: deliveries,
	}, nil
}

func (s *AlertService) prepareRuleRow(ctx context.Context, ruleID string, existing *storage.AlertRuleRow, input AlertRuleInput, verifyChannels bool) (storage.AlertRuleRow, error) {
	now := s.now().UTC().Truncate(time.Microsecond)
	row, err := normalizeAndValidateAlertRule(ruleID, existing, input, now)
	if err != nil {
		return storage.AlertRuleRow{}, err
	}
	if verifyChannels {
		var channelIDs []string
		_ = json.Unmarshal([]byte(row.ChannelIDsJSON), &channelIDs)
		if len(channelIDs) == 0 {
			return storage.AlertRuleRow{}, fmt.Errorf("%w: at least one channel_id is required", ErrInvalidArgument)
		}
		for _, chID := range channelIDs {
			_, found, err := s.store.GetAlertChannel(ctx, chID)
			if err != nil {
				return storage.AlertRuleRow{}, err
			}
			if !found {
				return storage.AlertRuleRow{}, fmt.Errorf("%w: alert channel %q not found", ErrInvalidArgument, chID)
			}
		}
	}
	return row, nil
}

func normalizeAndValidateAlertRule(ruleID string, existing *storage.AlertRuleRow, input AlertRuleInput, now time.Time) (storage.AlertRuleRow, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return storage.AlertRuleRow{}, fmt.Errorf("%w: alert rule name is required", ErrInvalidArgument)
	}
	if len([]rune(name)) > alertRuleMaxNameLen {
		return storage.AlertRuleRow{}, fmt.Errorf("%w: alert rule name is too long", ErrInvalidArgument)
	}
	description := strings.TrimSpace(input.Description)
	if len([]rune(description)) > alertRuleMaxDescriptionLen {
		return storage.AlertRuleRow{}, fmt.Errorf("%w: alert rule description is too long", ErrInvalidArgument)
	}

	triggerType := strings.TrimSpace(input.TriggerType)
	if triggerType == "" && existing != nil {
		triggerType = existing.TriggerType
	}
	if _, ok := validAlertRuleTriggerTypes[triggerType]; !ok {
		return storage.AlertRuleRow{}, fmt.Errorf("%w: unsupported alert rule trigger_type %q", ErrInvalidArgument, triggerType)
	}

	enabled := true
	if existing != nil {
		enabled = existing.Enabled
	}
	if input.Enabled != nil {
		enabled = *input.Enabled
	}

	severity := strings.ToLower(strings.TrimSpace(input.Severity))
	if severity == "" {
		if existing != nil && strings.TrimSpace(existing.Severity) != "" {
			severity = existing.Severity
		} else {
			severity = "warning"
		}
	}
	if _, ok := validAlertRuleSeverities[severity]; !ok {
		return storage.AlertRuleRow{}, fmt.Errorf("%w: invalid alert rule severity %q", ErrInvalidArgument, severity)
	}

	cooldown := alertDefaultCooldownSeconds
	if existing != nil {
		cooldown = existing.CooldownSeconds
	}
	if input.CooldownSeconds != nil {
		if *input.CooldownSeconds < 0 || *input.CooldownSeconds > alertMaxCooldownSeconds {
			return storage.AlertRuleRow{}, fmt.Errorf("%w: cooldown_seconds must be between 0 and %d", ErrInvalidArgument, alertMaxCooldownSeconds)
		}
		cooldown = *input.CooldownSeconds
	}

	notifyRecovery := true
	if existing != nil {
		notifyRecovery = existing.NotifyRecovery
	}
	if input.NotifyRecovery != nil {
		notifyRecovery = *input.NotifyRecovery
	}

	var condInput AlertRuleCondition
	if input.Condition != nil {
		condInput = *input.Condition
	} else if existing != nil && existing.TriggerType == triggerType {
		_ = json.Unmarshal([]byte(existing.ConditionJSON), &condInput)
	}
	normalizedCond, err := normalizeAlertRuleCondition(triggerType, condInput)
	if err != nil {
		return storage.AlertRuleRow{}, err
	}

	var scopeInput AlertRuleScope
	if input.Scope != nil {
		scopeInput = *input.Scope
	} else if existing != nil {
		_ = json.Unmarshal([]byte(existing.ScopeJSON), &scopeInput)
	}
	normalizedScope, err := normalizeAlertRuleScope(scopeInput)
	if err != nil {
		return storage.AlertRuleRow{}, err
	}

	var quietInput AlertRuleQuietHours
	if input.QuietHours != nil {
		quietInput = *input.QuietHours
	} else if existing != nil {
		_ = json.Unmarshal([]byte(existing.QuietHoursJSON), &quietInput)
	}
	normalizedQuiet, err := normalizeAlertRuleQuietHours(quietInput)
	if err != nil {
		return storage.AlertRuleRow{}, err
	}

	channelIDs := normalizeRuleStringSlice(input.ChannelIDs)

	condJSON, _ := json.Marshal(normalizedCond)
	scopeJSON, _ := json.Marshal(normalizedScope)
	channelIDsJSON, _ := json.Marshal(channelIDs)
	quietJSON, _ := json.Marshal(normalizedQuiet)

	createdAt := now
	if existing != nil && !existing.CreatedAt.IsZero() {
		createdAt = existing.CreatedAt.UTC().Truncate(time.Microsecond)
	}

	return storage.AlertRuleRow{
		ID:              ruleID,
		Name:            name,
		Description:     description,
		Enabled:         enabled,
		TriggerType:     triggerType,
		ConditionJSON:   string(condJSON),
		ScopeJSON:       string(scopeJSON),
		Severity:        severity,
		ChannelIDsJSON:  string(channelIDsJSON),
		CooldownSeconds: cooldown,
		NotifyRecovery:  notifyRecovery,
		QuietHoursJSON:  string(quietJSON),
		CreatedAt:       createdAt,
		UpdatedAt:       now,
	}, nil
}

func normalizeAlertRuleCondition(triggerType string, input AlertRuleCondition) (AlertRuleCondition, error) {
	switch {
	case isResourceRuleTrigger(triggerType):
		threshold := alertRuleDefaultResourceThreshold
		if input.ThresholdPercent != nil {
			threshold = *input.ThresholdPercent
		}
		if math.IsNaN(threshold) || math.IsInf(threshold, 0) || threshold < 1 || threshold > 100 {
			return AlertRuleCondition{}, fmt.Errorf("%w: condition.threshold_percent must be between 1 and 100", ErrInvalidArgument)
		}
		duration := 0
		if input.DurationSeconds != nil {
			duration = *input.DurationSeconds
		}
		if duration < 0 || duration > alertRuleMaxDurationSeconds {
			return AlertRuleCondition{}, fmt.Errorf("%w: condition.duration_seconds must be between 0 and %d", ErrInvalidArgument, alertRuleMaxDurationSeconds)
		}
		hysteresis := alertRuleDefaultHysteresisPercent
		if input.HysteresisPercent != nil {
			hysteresis = *input.HysteresisPercent
		}
		if math.IsNaN(hysteresis) || math.IsInf(hysteresis, 0) || hysteresis < 0 || hysteresis > alertRuleMaxHysteresisPercent {
			return AlertRuleCondition{}, fmt.Errorf("%w: condition.hysteresis_percent must be between 0 and %v", ErrInvalidArgument, alertRuleMaxHysteresisPercent)
		}
		return AlertRuleCondition{
			ThresholdPercent:  &threshold,
			DurationSeconds:   &duration,
			HysteresisPercent: &hysteresis,
		}, nil

	case triggerType == AlertEventNodeOffline:
		duration := 0
		if input.DurationSeconds != nil {
			duration = *input.DurationSeconds
		}
		if duration < 0 || duration > alertRuleMaxDurationSeconds {
			return AlertRuleCondition{}, fmt.Errorf("%w: condition.duration_seconds must be between 0 and %d", ErrInvalidArgument, alertRuleMaxDurationSeconds)
		}
		return AlertRuleCondition{
			DurationSeconds: &duration,
		}, nil

	case triggerType == AlertEventCertExpiring:
		days := alertRuleDefaultCertDays
		if input.DaysBeforeExpiry != nil {
			days = *input.DaysBeforeExpiry
		}
		if days < 1 || days > alertRuleMaxCertDays {
			return AlertRuleCondition{}, fmt.Errorf("%w: condition.days_before_expiry must be between 1 and %d", ErrInvalidArgument, alertRuleMaxCertDays)
		}
		return AlertRuleCondition{
			DaysBeforeExpiry: &days,
		}, nil

	case triggerType == AlertEventTrafficQuotaWarning:
		threshold := alertRuleDefaultTrafficThreshold
		if input.ThresholdPercent != nil {
			threshold = *input.ThresholdPercent
		}
		if math.IsNaN(threshold) || math.IsInf(threshold, 0) || threshold < 1 || threshold > 100 {
			return AlertRuleCondition{}, fmt.Errorf("%w: condition.threshold_percent must be between 1 and 100", ErrInvalidArgument)
		}
		return AlertRuleCondition{
			ThresholdPercent: &threshold,
		}, nil

	default:
		return AlertRuleCondition{}, nil
	}
}

func normalizeAlertRuleScope(input AlertRuleScope) (AlertRuleScope, error) {
	mode := strings.ToLower(strings.TrimSpace(input.Mode))
	if mode == "" {
		mode = AlertRuleScopeAll
	}
	switch mode {
	case AlertRuleScopeAll:
		return AlertRuleScope{Mode: AlertRuleScopeAll}, nil
	case AlertRuleScopeNodes:
		nodeIDs := normalizeRuleStringSlice(input.NodeIDs)
		if len(nodeIDs) == 0 {
			return AlertRuleScope{}, fmt.Errorf("%w: scope.node_ids is required when scope.mode is nodes", ErrInvalidArgument)
		}
		return AlertRuleScope{Mode: AlertRuleScopeNodes, NodeIDs: nodeIDs}, nil
	case AlertRuleScopeServices:
		serviceIDs := normalizeRuleIntSlice(input.ServiceIDs)
		if len(serviceIDs) == 0 {
			return AlertRuleScope{}, fmt.Errorf("%w: scope.service_ids is required when scope.mode is services", ErrInvalidArgument)
		}
		for _, id := range serviceIDs {
			if id <= 0 {
				return AlertRuleScope{}, fmt.Errorf("%w: scope.service_ids must contain positive integers", ErrInvalidArgument)
			}
		}
		return AlertRuleScope{Mode: AlertRuleScopeServices, ServiceIDs: serviceIDs}, nil
	case AlertRuleScopeTags:
		tags := normalizeRuleStringSlice(input.Tags)
		if len(tags) == 0 {
			return AlertRuleScope{}, fmt.Errorf("%w: scope.tags is required when scope.mode is tags", ErrInvalidArgument)
		}
		return AlertRuleScope{Mode: AlertRuleScopeTags, Tags: tags}, nil
	default:
		return AlertRuleScope{}, fmt.Errorf("%w: invalid scope.mode %q", ErrInvalidArgument, mode)
	}
}

func normalizeAlertRuleQuietHours(input AlertRuleQuietHours) (AlertRuleQuietHours, error) {
	start := strings.TrimSpace(input.Start)
	end := strings.TrimSpace(input.End)
	tz := strings.TrimSpace(input.Timezone)
	if tz != "" {
		if _, err := time.LoadLocation(tz); err != nil {
			return AlertRuleQuietHours{}, fmt.Errorf("%w: invalid quiet_hours.timezone %q", ErrInvalidArgument, tz)
		}
	}
	var days []int
	if len(input.Days) > 0 {
		seen := make(map[int]struct{}, len(input.Days))
		days = make([]int, 0, len(input.Days))
		for _, d := range input.Days {
			if d < 0 || d > 6 {
				return AlertRuleQuietHours{}, fmt.Errorf("%w: quiet_hours.days entries must be between 0 and 6", ErrInvalidArgument)
			}
			if _, dup := seen[d]; dup {
				continue
			}
			seen[d] = struct{}{}
			days = append(days, d)
		}
		sort.Ints(days)
	}

	if !input.Enabled {
		if start != "" {
			if _, err := parseQuietClockMinutes(start); err != nil {
				return AlertRuleQuietHours{}, fmt.Errorf("%w: invalid quiet_hours.start %q", ErrInvalidArgument, start)
			}
		}
		if end != "" {
			if _, err := parseQuietClockMinutes(end); err != nil {
				return AlertRuleQuietHours{}, fmt.Errorf("%w: invalid quiet_hours.end %q", ErrInvalidArgument, end)
			}
		}
		return AlertRuleQuietHours{
			Enabled:  false,
			Start:    start,
			End:      end,
			Timezone: tz,
			Days:     days,
		}, nil
	}

	startMin, err := parseQuietClockMinutes(start)
	if err != nil {
		return AlertRuleQuietHours{}, fmt.Errorf("%w: quiet_hours.start must be HH:MM", ErrInvalidArgument)
	}
	endMin, err := parseQuietClockMinutes(end)
	if err != nil {
		return AlertRuleQuietHours{}, fmt.Errorf("%w: quiet_hours.end must be HH:MM", ErrInvalidArgument)
	}
	if startMin == endMin {
		return AlertRuleQuietHours{}, fmt.Errorf("%w: quiet_hours.start and quiet_hours.end must differ", ErrInvalidArgument)
	}
	return AlertRuleQuietHours{
		Enabled:  true,
		Start:    fmt.Sprintf("%02d:%02d", startMin/60, startMin%60),
		End:      fmt.Sprintf("%02d:%02d", endMin/60, endMin%60),
		Timezone: tz,
		Days:     days,
	}, nil
}

func parseQuietClockMinutes(raw string) (int, error) {
	parts := strings.Split(strings.TrimSpace(raw), ":")
	if len(parts) != 2 || len(parts[0]) != 2 || len(parts[1]) != 2 {
		return 0, fmt.Errorf("expected HH:MM")
	}
	hour, err := strconv.Atoi(parts[0])
	if err != nil || hour < 0 || hour > 23 {
		return 0, fmt.Errorf("invalid hour")
	}
	minute, err := strconv.Atoi(parts[1])
	if err != nil || minute < 0 || minute > 59 {
		return 0, fmt.Errorf("invalid minute")
	}
	return hour*60 + minute, nil
}

// isInQuietHours reports whether now falls inside the rule's quiet hours window,
// supporting both same-day windows (e.g. 01:00-06:00) and cross-midnight
// windows (e.g. 23:00-07:00) with proper weekday carryover.
func isInQuietHours(qh AlertRuleQuietHours, now time.Time, defaultLoc *time.Location) bool {
	if !qh.Enabled {
		return false
	}
	startMin, err := parseQuietClockMinutes(qh.Start)
	if err != nil {
		return false
	}
	endMin, err := parseQuietClockMinutes(qh.End)
	if err != nil || startMin == endMin {
		return false
	}
	loc := defaultLoc
	if loc == nil {
		loc = time.UTC
	}
	if tz := strings.TrimSpace(qh.Timezone); tz != "" {
		if loaded, err := time.LoadLocation(tz); err == nil {
			loc = loaded
		}
	}
	localNow := now.In(loc)
	curMin := localNow.Hour()*60 + localNow.Minute()

	dayAllowed := func(wd time.Weekday) bool {
		if len(qh.Days) == 0 {
			return true
		}
		for _, d := range qh.Days {
			if d == int(wd) {
				return true
			}
		}
		return false
	}

	if startMin < endMin {
		return dayAllowed(localNow.Weekday()) && curMin >= startMin && curMin < endMin
	}
	// Cross-midnight window (e.g. 23:00 - 07:00)
	if curMin >= startMin {
		return dayAllowed(localNow.Weekday())
	}
	if curMin < endMin {
		yesterday := (localNow.Weekday() + 6) % 7
		return dayAllowed(yesterday)
	}
	return false
}

func alertRuleFromRow(row storage.AlertRuleRow) AlertRule {
	var cond AlertRuleCondition
	if strings.TrimSpace(row.ConditionJSON) != "" {
		_ = json.Unmarshal([]byte(row.ConditionJSON), &cond)
	}
	var scope AlertRuleScope
	if strings.TrimSpace(row.ScopeJSON) != "" {
		_ = json.Unmarshal([]byte(row.ScopeJSON), &scope)
	}
	if strings.TrimSpace(scope.Mode) == "" {
		scope.Mode = AlertRuleScopeAll
	}
	var channelIDs []string
	if strings.TrimSpace(row.ChannelIDsJSON) != "" {
		_ = json.Unmarshal([]byte(row.ChannelIDsJSON), &channelIDs)
	}
	if channelIDs == nil {
		channelIDs = []string{}
	}
	var quietHours AlertRuleQuietHours
	if strings.TrimSpace(row.QuietHoursJSON) != "" {
		_ = json.Unmarshal([]byte(row.QuietHoursJSON), &quietHours)
	}
	severity := strings.TrimSpace(row.Severity)
	if severity == "" {
		severity = "warning"
	}
	return AlertRule{
		ID:              row.ID,
		Name:            row.Name,
		Description:     row.Description,
		Enabled:         row.Enabled,
		TriggerType:     row.TriggerType,
		Condition:       cond,
		Scope:           scope,
		Severity:        severity,
		ChannelIDs:      channelIDs,
		CooldownSeconds: row.CooldownSeconds,
		NotifyRecovery:  row.NotifyRecovery,
		QuietHours:      quietHours,
		CreatedAt:       row.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:       row.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func normalizeRuleStringSlice(items []string) []string {
	if len(items) == 0 {
		return []string{}
	}
	seen := make(map[string]struct{}, len(items))
	out := make([]string, 0, len(items))
	for _, raw := range items {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		if _, dup := seen[trimmed]; dup {
			continue
		}
		seen[trimmed] = struct{}{}
		out = append(out, trimmed)
	}
	return out
}

func normalizeRuleIntSlice(items []int) []int {
	if len(items) == 0 {
		return []int{}
	}
	seen := make(map[int]struct{}, len(items))
	out := make([]int, 0, len(items))
	for _, id := range items {
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	sort.Ints(out)
	return out
}

func randomAlertRuleID() string {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("alrl_%d", time.Now().UTC().UnixNano())
	}
	return "alrl_" + hex.EncodeToString(buf)
}
