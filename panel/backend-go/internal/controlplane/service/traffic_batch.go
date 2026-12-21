package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

// MaxTrafficSummaryBatch is the largest agent_ids list GET /traffic-summaries
// accepts.
const MaxTrafficSummaryBatch = 100

// DefaultTrafficBandwidthRefreshInterval is how often the periodic job
// refreshes the persisted resource-group bandwidth usage. Agent bandwidth
// contributions expire after two minutes without a heartbeat.
const DefaultTrafficBandwidthRefreshInterval = 30 * time.Second

// errTrafficBatchUnsupported marks stores without the batched reads; the
// callers then use the per-agent computation.
var errTrafficBatchUnsupported = errors.New("traffic store does not support batched reads")

// TrafficSummaryLite is the lightweight per-agent cycle summary of
// GET /traffic-summaries. Its values equal the matching fields of the
// per-agent GET /agents/{id}/traffic-summary.
type TrafficSummaryLite struct {
	UsedBytes      uint64 `json:"used_bytes"`
	QuotaBytes     *int64 `json:"quota_bytes"`
	RemainingBytes *int64 `json:"remaining_bytes"`
	Blocked        bool   `json:"blocked"`
	Direction      string `json:"direction"`
	CycleStart     string `json:"cycle_start"`
	CycleEnd       string `json:"cycle_end"`
}

// TrafficSummaryBatch is the answer of Summaries: one entry per agent that
// could be summarized, and the reason for each agent that could not.
type TrafficSummaryBatch struct {
	Summaries map[string]TrafficSummaryLite `json:"summaries"`
	Failed    map[string]string             `json:"failed"`
}

// ServiceTrafficRef names a service and the entry agent whose cycle its
// traffic is reported in. EntryIDs optionally lists all runtime entry IDs
// belonging to the service (such as the UDP secondary entry ID of a tcp_udp
// service); ServiceID is always included.
type ServiceTrafficRef struct {
	ServiceID    int
	EntryAgentID string
	EntryIDs     []int
}

// ServiceTraffic is the current-cycle traffic of one service on its entry
// agent (the "services" bucket of that agent's traffic summary).
type ServiceTraffic struct {
	UsedBytes  uint64 `json:"used_bytes"`
	CycleStart string `json:"cycle_start"`
	CycleEnd   string `json:"cycle_end"`
}

type trafficPolicyBatchStore interface {
	ListTrafficPoliciesForAgents(context.Context, []string) (map[string]storage.AgentTrafficPolicyRow, error)
}

type trafficBaselineBatchStore interface {
	ListTrafficBaselinesForAgents(context.Context, []storage.TrafficBaselineKey) (map[storage.TrafficBaselineKey]storage.AgentTrafficBaselineRow, error)
}

type trafficQuotaBatchStore interface {
	ListResourceBindingsForResources(context.Context, string, []string) ([]storage.ResourceBindingRow, error)
	ResourceGroupQuotaStatuses(context.Context, []string, string) (map[string]storage.QuotaDecision, error)
	ResourceGroupBandwidthStatuses(context.Context, []string, time.Time) (map[string]storage.QuotaDecision, error)
}

type trafficBandwidthRefreshStore interface {
	RefreshAllResourceGroupBandwidth(context.Context, time.Time) (int, error)
}

// normalizeTrafficAgentIDList trims, drops empty values and duplicates, and
// keeps the first-seen order.
func normalizeTrafficAgentIDList(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out
}

// Summaries returns the lightweight cycle summaries of up to
// MaxTrafficSummaryBatch agents. Policies, baselines, buckets and quota
// states are loaded with a fixed number of batched queries. When the
// batched read fails the agents are summarized one by one so a failing
// agent is reported in Failed instead of failing the whole answer.
func (s *trafficService) Summaries(ctx context.Context, agentIDs []string) (TrafficSummaryBatch, error) {
	if err := s.requireEnabled(); err != nil {
		return TrafficSummaryBatch{}, err
	}
	ids := normalizeTrafficAgentIDList(agentIDs)
	if len(ids) > MaxTrafficSummaryBatch {
		return TrafficSummaryBatch{}, fmt.Errorf("%w: at most %d agent_ids are allowed", ErrInvalidArgument, MaxTrafficSummaryBatch)
	}
	result := TrafficSummaryBatch{Summaries: make(map[string]TrafficSummaryLite, len(ids)), Failed: map[string]string{}}
	summaries, err := s.batchSummaries(ctx, ids)
	if err == nil {
		for _, id := range ids {
			result.Summaries[id] = trafficSummaryLiteOf(summaries[id])
		}
		return result, nil
	}
	var firstErr error
	for _, id := range ids {
		summary, summaryErr := s.overviewSummary(ctx, id, false)
		if summaryErr != nil {
			if firstErr == nil {
				firstErr = summaryErr
			}
			result.Failed[id] = summaryErr.Error()
			continue
		}
		result.Summaries[id] = trafficSummaryLiteOf(summary)
	}
	if len(result.Summaries) == 0 && firstErr != nil {
		return TrafficSummaryBatch{}, firstErr
	}
	return result, nil
}

func trafficSummaryLiteOf(summary TrafficSummary) TrafficSummaryLite {
	return TrafficSummaryLite{
		UsedBytes:      summary.UsedBytes,
		QuotaBytes:     summary.MonthlyQuotaBytes,
		RemainingBytes: summary.RemainingBytes,
		Blocked:        summary.Blocked,
		Direction:      summary.Policy.Direction,
		CycleStart:     summary.CycleStart,
		CycleEnd:       summary.CycleEnd,
	}
}

// batchSummaries computes the summary (without breakdowns) of every agent
// with batched reads: one policy query, the bucket queries of
// batchTotalStats, one baseline query and the batched quota states. The
// result equals summaryWithPolicyNoBreakdowns per agent (both go through
// buildTrafficSummary), except that the policy carries no warning
// threshold decoration.
func (s *trafficService) batchSummaries(ctx context.Context, agentIDs []string) (map[string]TrafficSummary, error) {
	policyStore, okPolicy := s.store.(trafficPolicyBatchStore)
	baselineStore, okBaseline := s.store.(trafficBaselineBatchStore)
	trendStore, okTrend := s.store.(trafficAggregateTrendStore)
	if !okPolicy || !okBaseline || !okTrend {
		return nil, errTrafficBatchUnsupported
	}
	_, hasQuota := s.store.(trafficQuotaStore)
	quotaBatch, hasQuotaBatch := s.store.(trafficQuotaBatchStore)
	if hasQuota && !hasQuotaBatch {
		return nil, errTrafficBatchUnsupported
	}
	ids := normalizeTrafficAgentIDList(agentIDs)
	out := make(map[string]TrafficSummary, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := policyStore.ListTrafficPoliciesForAgents(ctx, ids)
	if err != nil {
		return nil, err
	}
	now := s.now()
	nowLocal := now.In(s.tz)
	type agentWindow struct {
		policy     TrafficPolicy
		start, end time.Time
	}
	windows := make(map[string]agentWindow, len(ids))
	requests := make([]trafficStatsRequest, 0, len(ids))
	keys := make([]storage.TrafficBaselineKey, 0, len(ids))
	for _, id := range ids {
		row, ok := rows[id]
		if !ok {
			return nil, fmt.Errorf("traffic policy of agent %s was not loaded", id)
		}
		policy := trafficPolicyFromRow(row)
		start, end := monthlyCycleWindow(nowLocal, policy.CycleStartDay)
		windows[id] = agentWindow{policy: policy, start: start, end: end}
		requests = append(requests, trafficStatsRequest{agentID: id, direction: policy.Direction, granularity: "month", from: start, to: end})
		keys = append(keys, storage.TrafficBaselineKey{AgentID: id, CycleStart: start.UTC().Format(time.RFC3339)})
	}
	stats, err := s.batchTotalStats(ctx, trendStore, requests)
	if err != nil {
		return nil, err
	}
	baselines, err := baselineStore.ListTrafficBaselinesForAgents(ctx, keys)
	if err != nil {
		return nil, err
	}
	var quotas map[string]*trafficQuotaState
	if hasQuotaBatch {
		quotas, err = s.batchQuotaStates(ctx, quotaBatch, ids, now.UTC())
		if err != nil {
			return nil, err
		}
	}
	for _, id := range ids {
		window := windows[id]
		baseline, found := baselines[storage.TrafficBaselineKey{AgentID: id, CycleStart: window.start.UTC().Format(time.RFC3339)}]
		out[id] = buildTrafficSummary(id, window.policy, window.start, window.end, stats[id], baseline, found, quotas[id])
	}
	return out, nil
}

// batchQuotaStates resolves each agent's resource group (default when
// unbound) and evaluates the traffic and bandwidth quotas of those groups.
func (s *trafficService) batchQuotaStates(ctx context.Context, store trafficQuotaBatchStore, agentIDs []string, now time.Time) (map[string]*trafficQuotaState, error) {
	bindings, err := store.ListResourceBindingsForResources(ctx, "agent", agentIDs)
	if err != nil {
		return nil, err
	}
	groupByAgent := make(map[string]string, len(agentIDs))
	for _, binding := range bindings {
		groupByAgent[binding.ResourceID] = binding.ResourceGroupID
	}
	groups := []string{}
	seen := map[string]struct{}{}
	for _, id := range agentIDs {
		groupID, ok := groupByAgent[id]
		if !ok {
			groupID = "default"
			groupByAgent[id] = groupID
		}
		if _, dup := seen[groupID]; !dup {
			seen[groupID] = struct{}{}
			groups = append(groups, groupID)
		}
	}
	unified, err := store.ResourceGroupQuotaStatuses(ctx, groups, "traffic_bytes")
	if err != nil {
		return nil, err
	}
	bandwidth, err := store.ResourceGroupBandwidthStatuses(ctx, groups, now)
	if err != nil {
		return nil, err
	}
	out := make(map[string]*trafficQuotaState, len(agentIDs))
	for _, id := range agentIDs {
		groupID := groupByAgent[id]
		state := &trafficQuotaState{
			unified:   storage.QuotaDecision{Metric: "traffic_bytes", ResourceGroupID: groupID, Limit: -1, Allowed: true},
			bandwidth: storage.QuotaDecision{Metric: "bandwidth_bytes_per_second", ResourceGroupID: groupID, Limit: -1, Allowed: true},
		}
		if decision, ok := unified[groupID]; ok {
			state.unified = decision
		}
		if decision, ok := bandwidth[groupID]; ok {
			state.bandwidth = decision
		}
		out[id] = state
	}
	return out, nil
}

// trafficPoliciesFor loads the policies of the agents, batched when the
// store supports it.
func (s *trafficService) trafficPoliciesFor(ctx context.Context, agentIDs []string) (map[string]TrafficPolicy, error) {
	ids := normalizeTrafficAgentIDList(agentIDs)
	out := make(map[string]TrafficPolicy, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	if batch, ok := s.store.(trafficPolicyBatchStore); ok {
		rows, err := batch.ListTrafficPoliciesForAgents(ctx, ids)
		if err != nil {
			return nil, err
		}
		for _, id := range ids {
			row, ok := rows[id]
			if !ok {
				return nil, fmt.Errorf("traffic policy of agent %s was not loaded", id)
			}
			out[id] = trafficPolicyFromRow(row)
		}
		return out, nil
	}
	for _, id := range ids {
		row, err := s.store.GetTrafficPolicy(ctx, id)
		if err != nil {
			return nil, err
		}
		out[id] = trafficPolicyFromRow(row)
	}
	return out, nil
}

// trafficStatsRequest asks for the total traffic of one agent in one window,
// as totalStatsForWindow computes it.
type trafficStatsRequest struct {
	agentID     string
	direction   string
	granularity string
	from, to    time.Time
}

type trafficWindowKey struct {
	granularity string
	from, to    int64
}

// inTrafficWindow mirrors the SQL window filter (bucket >= from AND bucket <
// to on second-precision RFC 3339 strings); zero bounds are open.
func inTrafficWindow(bucket, from, to time.Time) bool {
	value := bucket.Unix()
	if !from.IsZero() && value < from.Unix() {
		return false
	}
	if !to.IsZero() && value >= to.Unix() {
		return false
	}
	return true
}

// splitTotalRows splits the agent_total and host_total rows (scope ID "",
// like the per-agent trend query) by agent.
func splitTotalRows(rows []storage.TrafficBucketRow) (host, agent map[string][]storage.TrafficBucketRow) {
	host = map[string][]storage.TrafficBucketRow{}
	agent = map[string][]storage.TrafficBucketRow{}
	for _, row := range rows {
		if row.ScopeID != "" {
			continue
		}
		switch row.ScopeType {
		case "host_total":
			host[row.AgentID] = append(host[row.AgentID], row)
		case "agent_total":
			agent[row.AgentID] = append(agent[row.AgentID], row)
		}
	}
	return host, agent
}

func rowsInTrafficWindow(rows []storage.TrafficBucketRow, from, to time.Time) []storage.TrafficBucketRow {
	out := make([]storage.TrafficBucketRow, 0, len(rows))
	for _, row := range rows {
		if inTrafficWindow(row.BucketStart, from, to) {
			out = append(out, row)
		}
	}
	return out
}

// batchTotalStats is the batched form of totalStatsForWindow: host_total
// totals preferred over agent_total, with the legacy agent_total traffic
// recorded before the first host bucket added at month, day and hour
// resolution. It issues one query per distinct (granularity, window) plus at
// most one day-resolution and one hour-resolution query, whatever the number
// of agents.
func (s *trafficService) batchTotalStats(ctx context.Context, store trafficAggregateTrendStore, requests []trafficStatsRequest) (map[string]cycleTrafficStats, error) {
	type state struct {
		request           trafficStatsRequest
		stats             cycleTrafficStats
		needDay, needHour bool
		dayFrom, dayTo    time.Time
		hourFrom, hourTo  time.Time
	}
	states := make(map[string]*state, len(requests))
	order := make([]string, 0, len(requests))
	groups := map[trafficWindowKey][]string{}
	groupOrder := []trafficWindowKey{}
	for _, request := range requests {
		request.agentID = strings.TrimSpace(request.agentID)
		if request.agentID == "" {
			continue
		}
		if _, dup := states[request.agentID]; dup {
			continue
		}
		request.granularity = normalizeTrafficGranularity(request.granularity)
		states[request.agentID] = &state{request: request}
		order = append(order, request.agentID)
		key := trafficWindowKey{granularity: request.granularity, from: request.from.UnixNano(), to: request.to.UnixNano()}
		if _, ok := groups[key]; !ok {
			groupOrder = append(groupOrder, key)
		}
		groups[key] = append(groups[key], request.agentID)
	}
	addRows := func(stats *cycleTrafficStats, rows []storage.TrafficBucketRow) {
		addTrafficRowsToStats(stats, rows)
	}
	for _, key := range groupOrder {
		ids := groups[key]
		first := states[ids[0]].request
		rows, err := store.ListTrafficTrendByScopeTypes(ctx, storage.TrafficBreakdownQuery{
			AgentIDs:    ids,
			ScopeTypes:  []string{"agent_total", "host_total"},
			Granularity: first.granularity,
			From:        first.from,
			To:          first.to,
		})
		if err != nil {
			return nil, err
		}
		hostRows, agentRows := splitTotalRows(rows)
		for _, id := range ids {
			st := states[id]
			hosts := rowsInTrafficWindow(hostRows[id], st.request.from, st.request.to)
			agents := rowsInTrafficWindow(agentRows[id], st.request.from, st.request.to)
			if len(hosts) == 0 {
				addRows(&st.stats, agents)
				continue
			}
			addRows(&st.stats, hosts)
			firstHost := firstTrafficBucketStart(hosts)
			addRows(&st.stats, rowsInTrafficWindow(agents, st.request.from, firstHost))
			switch st.request.granularity {
			case "month":
				st.needDay = true
				st.dayFrom, st.dayTo = firstHost, minTrafficTime(periodEnd(firstHost, "month", s.tz), st.request.to)
			case "day":
				st.needHour = true
				st.hourFrom, st.hourTo = firstHost, minTrafficTime(periodEnd(firstHost, "day", s.tz), st.request.to)
			}
		}
	}
	// Day resolution: the legacy agent_total days before the first host day.
	if err := s.batchLegacyStage(ctx, store, "day", order, func(id string) (bool, time.Time, time.Time) {
		st := states[id]
		return st.needDay, st.dayFrom, st.dayTo
	}, func(id string, hosts, agents []storage.TrafficBucketRow) {
		st := states[id]
		if len(hosts) == 0 {
			return
		}
		firstHostDay := firstTrafficBucketStart(hosts)
		addRows(&st.stats, rowsInTrafficWindow(agents, st.dayFrom, firstHostDay))
		st.needHour = true
		st.hourFrom, st.hourTo = firstHostDay, minTrafficTime(periodEnd(firstHostDay, "day", s.tz), st.dayTo)
	}); err != nil {
		return nil, err
	}
	// Hour resolution: the legacy agent_total hours before the first host hour.
	if err := s.batchLegacyStage(ctx, store, "hour", order, func(id string) (bool, time.Time, time.Time) {
		st := states[id]
		return st.needHour, st.hourFrom, st.hourTo
	}, func(id string, hosts, agents []storage.TrafficBucketRow) {
		st := states[id]
		if len(hosts) == 0 {
			return
		}
		addRows(&st.stats, rowsInTrafficWindow(agents, st.hourFrom, firstTrafficBucketStart(hosts)))
	}); err != nil {
		return nil, err
	}
	out := make(map[string]cycleTrafficStats, len(states))
	for _, id := range order {
		st := states[id]
		st.stats.accounted = accountedBytes(st.request.direction, st.stats.rx, st.stats.tx)
		out[id] = st.stats
	}
	return out, nil
}

// batchLegacyStage loads, in one query over the union of the windows, the
// totals at one resolution for the agents that need it, and hands each agent
// its host and agent rows inside its own window.
func (s *trafficService) batchLegacyStage(ctx context.Context, store trafficAggregateTrendStore, granularity string, order []string, need func(string) (bool, time.Time, time.Time), apply func(string, []storage.TrafficBucketRow, []storage.TrafficBucketRow)) error {
	ids := []string{}
	var from, to time.Time
	for _, id := range order {
		ok, windowFrom, windowTo := need(id)
		if !ok || !windowFrom.Before(windowTo) {
			continue
		}
		ids = append(ids, id)
		if from.IsZero() || windowFrom.Before(from) {
			from = windowFrom
		}
		if to.IsZero() || windowTo.After(to) {
			to = windowTo
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := store.ListTrafficTrendByScopeTypes(ctx, storage.TrafficBreakdownQuery{
		AgentIDs:    ids,
		ScopeTypes:  []string{"agent_total", "host_total"},
		Granularity: granularity,
		From:        from,
		To:          to,
	})
	if err != nil {
		return err
	}
	hostRows, agentRows := splitTotalRows(rows)
	for _, id := range ids {
		_, windowFrom, windowTo := need(id)
		apply(id, rowsInTrafficWindow(hostRows[id], windowFrom, windowTo), rowsInTrafficWindow(agentRows[id], windowFrom, windowTo))
	}
	return nil
}

// batchTrend merges, per bucket, what Trend returns for each agent with the
// given scope type ("" picks host_total when the agent has host buckets in
// the window, agent_total otherwise) and the default window. It issues one
// query per distinct window.
func (s *trafficService) batchTrend(ctx context.Context, store trafficAggregateTrendStore, agentIDs []string, scopeType string, granularity string) ([]TrafficTrendPoint, error) {
	ids := normalizeTrafficAgentIDList(agentIDs)
	if len(ids) == 0 {
		return []TrafficTrendPoint{}, nil
	}
	policies, err := s.trafficPoliciesFor(ctx, ids)
	if err != nil {
		return nil, err
	}
	granularity = defaultString(granularity, "hour")
	scopeType = normalizeTrafficQueryScopeType(scopeType)
	type window struct{ from, to time.Time }
	groups := map[trafficWindowKey][]string{}
	groupWindows := map[trafficWindowKey]window{}
	groupOrder := []trafficWindowKey{}
	for _, id := range ids {
		var from, to time.Time
		if normalizeTrafficGranularity(granularity) == "month" {
			from, to = s.defaultTrafficTrendWindowForPolicy(granularity, policies[id], time.Time{}, time.Time{})
		} else {
			from, to = s.defaultTrafficTrendWindow(granularity, time.Time{}, time.Time{})
		}
		key := trafficWindowKey{granularity: granularity, from: from.UnixNano(), to: to.UnixNano()}
		if _, ok := groups[key]; !ok {
			groupOrder = append(groupOrder, key)
			groupWindows[key] = window{from: from, to: to}
		}
		groups[key] = append(groups[key], id)
	}
	scopeTypes := []string{scopeType}
	if scopeType == "" {
		scopeTypes = []string{"agent_total", "host_total"}
	}
	merged := map[string]*TrafficTrendPoint{}
	for _, key := range groupOrder {
		w := groupWindows[key]
		rows, err := store.ListTrafficTrendByScopeTypes(ctx, storage.TrafficBreakdownQuery{
			AgentIDs:    groups[key],
			ScopeTypes:  scopeTypes,
			Granularity: granularity,
			From:        w.from,
			To:          w.to,
		})
		if err != nil {
			return nil, err
		}
		chosen := map[string]string{}
		if scopeType == "" {
			for _, id := range groups[key] {
				chosen[id] = "agent_total"
			}
			for _, row := range rows {
				if row.ScopeType == "host_total" && row.ScopeID == "" && inTrafficWindow(row.BucketStart, w.from, w.to) {
					chosen[row.AgentID] = "host_total"
				}
			}
		}
		for _, row := range rows {
			if row.ScopeID != "" || !inTrafficWindow(row.BucketStart, w.from, w.to) {
				continue
			}
			if scopeType == "" {
				if chosen[row.AgentID] != row.ScopeType {
					continue
				}
			} else if row.ScopeType != scopeType {
				continue
			}
			policy, ok := policies[row.AgentID]
			if !ok {
				continue
			}
			bucket := row.BucketStart.UTC().Format(time.RFC3339)
			accounted := accountedBytes(policy.Direction, row.RXBytes, row.TXBytes)
			if existing, ok := merged[bucket]; ok {
				existing.RXBytes += row.RXBytes
				existing.TXBytes += row.TXBytes
				existing.AccountedBytes += accounted
				continue
			}
			merged[bucket] = &TrafficTrendPoint{
				BucketStart:      bucket,
				BucketLocalStart: row.BucketStart.In(s.tz).Format(time.RFC3339),
				RXBytes:          row.RXBytes,
				TXBytes:          row.TXBytes,
				AccountedBytes:   accounted,
			}
		}
	}
	result := make([]TrafficTrendPoint, 0, len(merged))
	for _, point := range merged {
		result = append(result, *point)
	}
	slices.SortFunc(result, func(a, b TrafficTrendPoint) int { return strings.Compare(a.BucketStart, b.BucketStart) })
	return result, nil
}

// addAggregateTopRulesBatched is the batched form of
// addAggregateTopRulesFromBreakdown: one service/relay breakdown query per
// distinct window instead of two per agent.
func (s *trafficService) addAggregateTopRulesBatched(ctx context.Context, store trafficAggregateBreakdownStore, overviewResult TrafficOverviewResult, granularity string, addRule func(string, TrafficSummaryBreakdown)) error {
	type window struct{ from, to time.Time }
	groups := map[trafficWindowKey][]string{}
	groupWindows := map[trafficWindowKey]window{}
	groupOrder := []trafficWindowKey{}
	agentIDs := make([]string, 0, len(overviewResult.Summaries))
	for agentID := range overviewResult.Summaries {
		agentIDs = append(agentIDs, agentID)
	}
	slices.Sort(agentIDs)
	for _, agentID := range agentIDs {
		from, to := s.defaultTrafficTrendWindowForPolicy(granularity, overviewResult.Summaries[agentID].Policy, time.Time{}, time.Time{})
		key := trafficWindowKey{granularity: granularity, from: from.UnixNano(), to: to.UnixNano()}
		if _, ok := groups[key]; !ok {
			groupOrder = append(groupOrder, key)
			groupWindows[key] = window{from: from, to: to}
		}
		groups[key] = append(groups[key], agentID)
	}
	for _, key := range groupOrder {
		w := groupWindows[key]
		rows, err := store.ListTrafficBreakdownByScopeTypes(ctx, storage.TrafficBreakdownQuery{
			AgentIDs:    groups[key],
			ScopeTypes:  []string{storage.ServiceTrafficScopeType, "relay_listener"},
			Granularity: granularity,
			From:        w.from,
			To:          w.to,
		})
		if err != nil {
			return err
		}
		for _, row := range rows {
			summary, ok := overviewResult.Summaries[row.AgentID]
			if !ok {
				continue
			}
			addRule(row.AgentID, TrafficSummaryBreakdown{
				ScopeType:      row.ScopeType,
				ScopeID:        row.ScopeID,
				RXBytes:        row.RXBytes,
				TXBytes:        row.TXBytes,
				AccountedBytes: accountedBytes(summary.Policy.Direction, row.RXBytes, row.TXBytes),
			})
		}
	}
	return nil
}

// ServiceTraffic returns the current-cycle traffic of each service on its
// entry agent, with one policy query and one multi-agent service breakdown
// query per distinct cycle window (normally exactly one).
func (s *trafficService) ServiceTraffic(ctx context.Context, refs []ServiceTrafficRef) (map[int]ServiceTraffic, error) {
	if err := s.requireEnabled(); err != nil {
		return nil, err
	}
	breakdownStore, ok := s.store.(trafficAggregateBreakdownStore)
	if !ok {
		return nil, errTrafficBatchUnsupported
	}
	out := make(map[int]ServiceTraffic, len(refs))
	agentIDs := make([]string, 0, len(refs))
	for _, ref := range refs {
		agentIDs = append(agentIDs, ref.EntryAgentID)
	}
	agentIDs = normalizeTrafficAgentIDList(agentIDs)
	if len(agentIDs) == 0 {
		return out, nil
	}
	policies, err := s.trafficPoliciesFor(ctx, agentIDs)
	if err != nil {
		return nil, err
	}
	nowLocal := s.now().In(s.tz)
	type window struct {
		start, end  time.Time
		granularity string
	}
	windows := make(map[string]window, len(agentIDs))
	groups := map[trafficWindowKey][]string{}
	groupOrder := []trafficWindowKey{}
	for _, id := range agentIDs {
		policy := policies[id]
		start, end := monthlyCycleWindow(nowLocal, policy.CycleStartDay)
		w := window{start: start, end: end, granularity: s.retainedBreakdownGranularity(policy, start)}
		windows[id] = w
		key := trafficWindowKey{granularity: w.granularity, from: start.UnixNano(), to: end.UnixNano()}
		if _, ok := groups[key]; !ok {
			groupOrder = append(groupOrder, key)
		}
		groups[key] = append(groups[key], id)
	}
	type usage struct{ rx, tx uint64 }
	usages := map[string]map[string]usage{}
	for _, key := range groupOrder {
		ids := groups[key]
		w := windows[ids[0]]
		rows, err := breakdownStore.ListTrafficBreakdownByScopeTypes(ctx, storage.TrafficBreakdownQuery{
			AgentIDs:    ids,
			ScopeTypes:  []string{storage.ServiceTrafficScopeType},
			Granularity: w.granularity,
			From:        w.start.UTC(),
			To:          w.end.UTC(),
		})
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			if usages[row.AgentID] == nil {
				usages[row.AgentID] = map[string]usage{}
			}
			current := usages[row.AgentID][row.ScopeID]
			current.rx += row.RXBytes
			current.tx += row.TXBytes
			usages[row.AgentID][row.ScopeID] = current
		}
	}
	for _, ref := range refs {
		agentID := strings.TrimSpace(ref.EntryAgentID)
		w, ok := windows[agentID]
		if !ok {
			continue
		}
		var used usage
		seen := make(map[int]struct{}, 1+len(ref.EntryIDs))
		addEntry := func(id int) {
			if id <= 0 {
				return
			}
			if _, dup := seen[id]; dup {
				return
			}
			seen[id] = struct{}{}
			entryUsage := usages[agentID][strconv.Itoa(id)]
			used.rx += entryUsage.rx
			used.tx += entryUsage.tx
		}
		addEntry(ref.ServiceID)
		for _, id := range ref.EntryIDs {
			addEntry(id)
		}
		out[ref.ServiceID] = ServiceTraffic{
			UsedBytes:  accountedBytes(policies[agentID].Direction, used.rx, used.tx),
			CycleStart: w.start.UTC().Format(time.RFC3339),
			CycleEnd:   w.end.UTC().Format(time.RFC3339),
		}
	}
	return out, nil
}

// RefreshBandwidth refreshes the persisted bandwidth usage of every resource
// group (expiring stale agent contributions). Summary reads do not refresh;
// traffic ingestion and this periodic job do.
func (s *trafficService) RefreshBandwidth(ctx context.Context) error {
	if !s.enabled {
		return nil
	}
	store, ok := s.store.(trafficBandwidthRefreshStore)
	if !ok {
		return nil
	}
	_, err := store.RefreshAllResourceGroupBandwidth(ctx, s.now().UTC())
	return err
}

// TrafficBandwidthRefresher runs RefreshBandwidth periodically.
type TrafficBandwidthRefresher struct {
	refresh  func(context.Context) error
	interval time.Duration
	logf     func(string, ...any)

	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
}

// NewTrafficBandwidthRefresher builds the periodic bandwidth refresh job;
// interval <= 0 uses DefaultTrafficBandwidthRefreshInterval.
func NewTrafficBandwidthRefresher(target interface {
	RefreshBandwidth(context.Context) error
}, interval time.Duration, logf func(string, ...any)) *TrafficBandwidthRefresher {
	if interval <= 0 {
		interval = DefaultTrafficBandwidthRefreshInterval
	}
	refresher := &TrafficBandwidthRefresher{interval: interval, logf: logf}
	if target != nil {
		refresher.refresh = target.RefreshBandwidth
	}
	return refresher
}

// Start launches the loop; it is a no-op when already running.
func (r *TrafficBandwidthRefresher) Start() {
	if r == nil || r.refresh == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	r.cancel = cancel
	r.done = make(chan struct{})
	go func(done chan struct{}) {
		defer close(done)
		ticker := time.NewTicker(r.interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := r.refresh(ctx); err != nil && ctx.Err() == nil && r.logf != nil {
					r.logf("[traffic] bandwidth refresh failed: %v", err)
				}
			}
		}
	}(r.done)
}

// Close stops the loop and waits for it to exit.
func (r *TrafficBandwidthRefresher) Close() error {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	cancel, done := r.cancel, r.done
	r.cancel, r.done = nil, nil
	r.mu.Unlock()
	if cancel == nil {
		return nil
	}
	cancel()
	<-done
	return nil
}
