package service

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

type visibleTrafficAgentsContextKey struct{}

func WithVisibleTrafficAgents(ctx context.Context, agentIDs []string) context.Context {
	visible := make(map[string]struct{}, len(agentIDs))
	for _, agentID := range agentIDs {
		if agentID != "" {
			visible[agentID] = struct{}{}
		}
	}
	return context.WithValue(ctx, visibleTrafficAgentsContextKey{}, visible)
}

func visibleTrafficAgentIDs(ctx context.Context) (map[string]struct{}, bool) {
	visible, ok := ctx.Value(visibleTrafficAgentsContextKey{}).(map[string]struct{})
	return visible, ok
}

type visibleTrafficServicesContextKey struct{}

// WithVisibleTrafficServices restricts the per-service traffic breakdowns
// (summary services, aggregate top rules) to the given service IDs; without
// it every service is reported.
func WithVisibleTrafficServices(ctx context.Context, serviceIDs []int) context.Context {
	visible := make(map[string]struct{}, len(serviceIDs))
	for _, id := range serviceIDs {
		visible[strconv.Itoa(id)] = struct{}{}
	}
	return context.WithValue(ctx, visibleTrafficServicesContextKey{}, visible)
}

// trafficServiceScopeVisible reports whether a service-scope breakdown row
// may be reported; other scope types are not restricted here.
func trafficServiceScopeVisible(ctx context.Context, scopeType, scopeID string) bool {
	if scopeType != storage.ServiceTrafficScopeType {
		return true
	}
	visible, ok := ctx.Value(visibleTrafficServicesContextKey{}).(map[string]struct{})
	if !ok {
		return true
	}
	_, found := visible[strings.TrimSpace(scopeID)]
	return found
}

// filterVisibleTrafficServiceRows drops the service rows the caller may not
// see.
func filterVisibleTrafficServiceRows(ctx context.Context, rows []TrafficSummaryBreakdown) []TrafficSummaryBreakdown {
	if _, ok := ctx.Value(visibleTrafficServicesContextKey{}).(map[string]struct{}); !ok {
		return rows
	}
	kept := make([]TrafficSummaryBreakdown, 0, len(rows))
	for _, row := range rows {
		if trafficServiceScopeVisible(ctx, row.ScopeType, row.ScopeID) {
			kept = append(kept, row)
		}
	}
	return kept
}

const ErrCodeTrafficStatsDisabled = "TRAFFIC_STATS_DISABLED"

var ErrTrafficStatsDisabled = errors.New("traffic stats disabled")

type TrafficServiceError struct {
	Code string
	Err  error
}

func (e TrafficServiceError) Error() string {
	if e.Err == nil {
		return e.Code
	}
	return fmt.Sprintf("%s: %v", e.Code, e.Err)
}

func (e TrafficServiceError) Unwrap() error {
	return e.Err
}

type TrafficPolicy struct {
	AgentID                 string `json:"agent_id"`
	Direction               string `json:"direction"`
	CycleStartDay           int    `json:"cycle_start_day"`
	MonthlyQuotaBytes       *int64 `json:"monthly_quota_bytes"`
	BlockWhenExceeded       bool   `json:"block_when_exceeded"`
	WarningThresholdPercent *int   `json:"warning_threshold_percent,omitempty"`
	HourlyRetentionDays     int    `json:"hourly_retention_days"`
	DailyRetentionMonths    int    `json:"daily_retention_months"`
	MonthlyRetentionMonths  *int   `json:"monthly_retention_months"`
}

type TrafficSummary struct {
	AgentID           string                    `json:"agent_id"`
	Policy            TrafficPolicy             `json:"policy"`
	CycleStart        string                    `json:"cycle_start"`
	CycleEnd          string                    `json:"cycle_end"`
	RXBytes           uint64                    `json:"rx_bytes"`
	TXBytes           uint64                    `json:"tx_bytes"`
	AccountedBytes    uint64                    `json:"accounted_bytes"`
	UsedBytes         uint64                    `json:"used_bytes"`
	MonthlyQuotaBytes *int64                    `json:"monthly_quota_bytes"`
	QuotaPercent      float64                   `json:"quota_percent"`
	RemainingBytes    *int64                    `json:"remaining_bytes"`
	OverQuota         bool                      `json:"over_quota"`
	Blocked           bool                      `json:"blocked"`
	BlockReason       string                    `json:"block_reason,omitempty"`
	Aggregates        []TrafficSummaryBreakdown `json:"aggregates"`
	// Services is the per-service breakdown (scope_type "service", scope_id
	// the service ID); it replaces the rule-era http_rules/l4_rules buckets.
	Services       []TrafficSummaryBreakdown `json:"services"`
	RelayListeners []TrafficSummaryBreakdown `json:"relay_listeners"`
	HostTotal      TrafficSummaryBreakdown   `json:"host_total"`
	HostInterfaces []TrafficSummaryBreakdown `json:"host_interfaces"`
}

type TrafficSummaryBreakdown struct {
	ScopeType      string `json:"scope_type"`
	ScopeID        string `json:"scope_id"`
	RXBytes        uint64 `json:"rx_bytes"`
	TXBytes        uint64 `json:"tx_bytes"`
	AccountedBytes uint64 `json:"accounted_bytes"`
}

type TrafficTrendQuery struct {
	AgentID     string `json:"agent_id"`
	ScopeType   string `json:"scope_type"`
	ScopeID     string `json:"scope_id"`
	Granularity string `json:"granularity"`
	From        string `json:"from,omitempty"`
	To          string `json:"to,omitempty"`
}

type TrafficTrendPoint struct {
	AgentID          string `json:"agent_id"`
	ScopeType        string `json:"scope_type"`
	ScopeID          string `json:"scope_id"`
	BucketStart      string `json:"bucket_start"`
	BucketLocalStart string `json:"bucket_local_start"`
	RXBytes          uint64 `json:"rx_bytes"`
	TXBytes          uint64 `json:"tx_bytes"`
	AccountedBytes   uint64 `json:"accounted_bytes"`
}

type TrafficCalibrationRequest struct {
	UsedBytes uint64 `json:"used_bytes"`
}

type TrafficCleanupResult struct {
	AgentID       string `json:"agent_id"`
	DeletedRows   int64  `json:"deleted_rows"`
	HourlyBefore  string `json:"hourly_before,omitempty"`
	DailyBefore   string `json:"daily_before,omitempty"`
	MonthlyBefore string `json:"monthly_before,omitempty"`
}

type TrafficCleanupAllResult struct {
	DeletedRows int64                  `json:"deleted_rows"`
	Results     []TrafficCleanupResult `json:"results"`
}

type TrafficOverviewAgent struct {
	AgentID        string `json:"agent_id"`
	Name           string `json:"name"`
	UsedBytes      uint64 `json:"used_bytes"`
	QuotaBytes     *int64 `json:"quota_bytes"`
	RemainingBytes *int64 `json:"remaining_bytes"`
	Blocked        bool   `json:"blocked"`
	Direction      string `json:"direction"`
	CycleStart     string `json:"cycle_start"`
	CycleEnd       string `json:"cycle_end"`
}

type TrafficOverviewResult struct {
	Agents    []TrafficOverviewAgent    `json:"agents"`
	Trend     []TrafficTrendPoint       `json:"trend"`
	HostTrend []TrafficTrendPoint       `json:"host_trend"`
	Summaries map[string]TrafficSummary `json:"-"`
}

type TrafficAggregateRule struct {
	Key            string `json:"key"`
	AgentID        string `json:"agent_id"`
	ScopeType      string `json:"scope_type"`
	ScopeID        string `json:"scope_id"`
	Label          string `json:"label"`
	AccountedBytes uint64 `json:"accounted_bytes"`
	RXBytes        uint64 `json:"rx_bytes"`
	TXBytes        uint64 `json:"tx_bytes"`
}

type TrafficAggregateNode struct {
	AgentID    string `json:"agent_id"`
	Name       string `json:"name"`
	UsedBytes  uint64 `json:"used_bytes"`
	QuotaBytes *int64 `json:"quota_bytes"`
}

type TrafficCategoryTrend struct {
	Category string              `json:"category"`
	Points   []TrafficTrendPoint `json:"points"`
}

type TrafficAggregateResult struct {
	Agents        []TrafficOverviewAgent `json:"agents"`
	Trend         []TrafficTrendPoint    `json:"trend"`
	CategoryTrend []TrafficCategoryTrend `json:"category_trend"`
	TopRules      []TrafficAggregateRule `json:"top_rules"`
	TopNodes      []TrafficAggregateNode `json:"top_nodes"`
}
