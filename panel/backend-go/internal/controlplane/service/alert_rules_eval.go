package service

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

type alertTrafficPolicyReader interface {
	GetTrafficPolicy(context.Context, string) (storage.AgentTrafficPolicyRow, error)
}

type ruleScopeContext struct {
	svc             *AlertService
	agentsLoaded    bool
	agentsByID      map[string]AgentSummary
	servicesLoaded  bool
	services        []storage.Service
	servicesByID    map[int]storage.Service
	servicesByAgent map[string][]storage.Service
	certsLoaded     bool
	certsByID       map[string]ManagedCertificate
}

func (c *ruleScopeContext) ensureAgents(ctx context.Context) {
	if c.agentsLoaded {
		return
	}
	c.agentsLoaded = true
	c.agentsByID = map[string]AgentSummary{}
	if c.svc.agents == nil {
		return
	}
	agents, err := c.svc.agents.List(ctx)
	if err != nil {
		return
	}
	for _, agent := range agents {
		c.agentsByID[agent.ID] = agent
	}
}

func (c *ruleScopeContext) ensureServices(ctx context.Context) {
	if c.servicesLoaded {
		return
	}
	c.servicesLoaded = true
	c.servicesByID = map[int]storage.Service{}
	c.servicesByAgent = map[string][]storage.Service{}
	services, ok, err := listServicesIfSupported(ctx, c.svc.store)
	if err != nil || !ok {
		return
	}
	c.services = services
	for _, svc := range services {
		c.servicesByID[svc.ID] = svc
		if id := strings.TrimSpace(svc.EntryAgentID); id != "" {
			c.servicesByAgent[id] = append(c.servicesByAgent[id], svc)
		}
		if id := strings.TrimSpace(svc.ServiceAgentID); id != "" && id != strings.TrimSpace(svc.EntryAgentID) {
			c.servicesByAgent[id] = append(c.servicesByAgent[id], svc)
		}
	}
}

func (c *ruleScopeContext) ensureCertificates(ctx context.Context) {
	if c.certsLoaded {
		return
	}
	c.certsLoaded = true
	c.certsByID = map[string]ManagedCertificate{}
	if c.svc.certificates != nil {
		if certs, err := c.svc.certificates.List(ctx, ""); err == nil {
			for _, cert := range certs {
				c.certsByID[strconv.Itoa(cert.ID)] = cert
			}
			return
		}
	}
	if lister, ok := c.svc.store.(alertCertificateRowLister); ok {
		if rows, err := lister.ListManagedCertificates(ctx); err == nil {
			c.ensureServices(ctx)
			certs := managedCertificatesFromRows(rows)
			for i, usage := range servicesUsingCertificates(c.services, certs) {
				cert := certs[i]
				cert.UsedByServices = usage
				c.certsByID[strconv.Itoa(cert.ID)] = cert
			}
		}
	}
}

func (c *ruleScopeContext) matchesNode(ctx context.Context, scope AlertRuleScope, nodeID string, tags []string) bool {
	nodeID = strings.TrimSpace(nodeID)
	switch scope.Mode {
	case "", AlertRuleScopeAll:
		return true
	case AlertRuleScopeNodes:
		return nodeID != "" && stringSliceContains(scope.NodeIDs, nodeID)
	case AlertRuleScopeTags:
		if len(tags) == 0 && nodeID != "" {
			c.ensureAgents(ctx)
			if agent, ok := c.agentsByID[nodeID]; ok {
				tags = agent.Tags
			}
		}
		return tagsOverlap(scope.Tags, tags)
	case AlertRuleScopeServices:
		if nodeID == "" {
			return false
		}
		c.ensureServices(ctx)
		for _, svc := range c.servicesByAgent[nodeID] {
			if intSliceContains(scope.ServiceIDs, svc.ID) {
				return true
			}
		}
		return false
	default:
		return false
	}
}

func (c *ruleScopeContext) matchesService(ctx context.Context, scope AlertRuleScope, serviceID int, agentID string) bool {
	switch scope.Mode {
	case "", AlertRuleScopeAll:
		return true
	case AlertRuleScopeServices:
		return serviceID > 0 && intSliceContains(scope.ServiceIDs, serviceID)
	case AlertRuleScopeNodes:
		if agentID != "" && stringSliceContains(scope.NodeIDs, agentID) {
			return true
		}
		if serviceID > 0 {
			c.ensureServices(ctx)
			if svc, ok := c.servicesByID[serviceID]; ok {
				if stringSliceContains(scope.NodeIDs, strings.TrimSpace(svc.EntryAgentID)) ||
					stringSliceContains(scope.NodeIDs, strings.TrimSpace(svc.ServiceAgentID)) {
					return true
				}
			}
		}
		return false
	case AlertRuleScopeTags:
		if serviceID > 0 {
			c.ensureServices(ctx)
			if svc, ok := c.servicesByID[serviceID]; ok {
				if tagsOverlap(scope.Tags, svc.Tags) {
					return true
				}
			}
		}
		return false
	default:
		return false
	}
}

func (c *ruleScopeContext) matchesCertificate(ctx context.Context, scope AlertRuleScope, cert ManagedCertificate) bool {
	switch scope.Mode {
	case "", AlertRuleScopeAll:
		return true
	case AlertRuleScopeNodes:
		for _, id := range cert.TargetAgentIDs {
			if stringSliceContains(scope.NodeIDs, strings.TrimSpace(id)) {
				return true
			}
		}
		return false
	case AlertRuleScopeTags:
		return tagsOverlap(scope.Tags, cert.Tags)
	case AlertRuleScopeServices:
		refs := cert.UsedByServices
		if refs == nil {
			c.ensureCertificates(ctx)
			refs = c.certsByID[strconv.Itoa(cert.ID)].UsedByServices
		}
		for _, ref := range refs {
			if intSliceContains(scope.ServiceIDs, ref.ID) {
				return true
			}
		}
		return false
	default:
		return false
	}
}

func (c *ruleScopeContext) matchesEvent(ctx context.Context, scope AlertRuleScope, event AlertEvent) bool {
	if scope.Mode == "" || scope.Mode == AlertRuleScopeAll {
		return true
	}
	target := strings.TrimSpace(event.TargetID)
	switch {
	case event.EventType == AlertEventBackendUnhealthy ||
		event.EventType == AlertEventBackendRecovered ||
		event.EventType == AlertEventMCPServiceChanged:
		svcID, _ := strconv.Atoi(target)
		if svcID <= 0 && event.Details != nil {
			svcID = intConfigValue(event.Details, "service_id", 0)
		}
		agentID := ""
		if event.Details != nil {
			agentID = strings.TrimSpace(stringConfigValue(event.Details, "agent_id"))
		}
		return c.matchesService(ctx, scope, svcID, agentID)

	case strings.HasPrefix(event.EventType, "node.") || strings.HasPrefix(event.EventType, "traffic."):
		return c.matchesNode(ctx, scope, target, nil)

	case strings.HasPrefix(event.EventType, "cert."):
		c.ensureCertificates(ctx)
		cert, ok := c.certsByID[target]
		if !ok {
			if event.Details != nil {
				if agentID := strings.TrimSpace(stringConfigValue(event.Details, "agent_id")); agentID != "" && scope.Mode == AlertRuleScopeNodes {
					return stringSliceContains(scope.NodeIDs, agentID)
				}
			}
			return false
		}
		return c.matchesCertificate(ctx, scope, cert)

	default:
		// pki.alert, mcp.client_revoked, mcp.client_rotated
		if scope.Mode == AlertRuleScopeNodes {
			if target != "" && stringSliceContains(scope.NodeIDs, target) {
				return true
			}
			if event.Details != nil {
				if agentID := strings.TrimSpace(stringConfigValue(event.Details, "agent_id")); agentID != "" {
					return stringSliceContains(scope.NodeIDs, agentID)
				}
			}
		}
		if scope.Mode == AlertRuleScopeTags && target != "" {
			return c.matchesNode(ctx, scope, target, nil)
		}
		return false
	}
}

func tagsOverlap(want, have []string) bool {
	if len(want) == 0 || len(have) == 0 {
		return false
	}
	set := make(map[string]struct{}, len(want))
	for _, t := range want {
		if norm := strings.ToLower(strings.TrimSpace(t)); norm != "" {
			set[norm] = struct{}{}
		}
	}
	for _, t := range have {
		if _, ok := set[strings.ToLower(strings.TrimSpace(t))]; ok {
			return true
		}
	}
	return false
}

func intSliceContains(items []int, target int) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}

func (s *AlertService) loadEnabledRules(ctx context.Context) ([]AlertRule, error) {
	rows, err := s.store.ListAlertRules(ctx)
	if err != nil {
		return nil, err
	}
	rules := make([]AlertRule, 0, len(rows))
	for _, row := range rows {
		if !row.Enabled {
			continue
		}
		rules = append(rules, alertRuleFromRow(row))
	}
	return rules, nil
}

// dispatchEventWithRules evaluates configurable alert rules first and then
// falls back to legacy channel subscriptions for any (channel, event, target)
// not already handled or owned by an enabled rule.
func (s *AlertService) dispatchEventWithRules(ctx context.Context, event AlertEvent) {
	if ctx.Err() != nil {
		return
	}
	event = s.labelAlertEvent(ctx, event)
	rows, err := s.store.ListAlertChannels(ctx)
	if err != nil {
		if ctx.Err() == nil {
			s.logger.Printf("[alerts] failed to list channels for %s: %v", event.EventType, err)
		}
		return
	}
	channelsByID := make(map[string]storage.AlertChannelRow, len(rows))
	for _, row := range rows {
		channelsByID[row.ID] = row
	}
	muteState, muteErr := s.GetMute(ctx)
	isMuted := muteErr == nil && muteState.Active

	rules, ruleErr := s.loadEnabledRules(ctx)
	if ruleErr != nil && ctx.Err() == nil {
		s.logger.Printf("[alerts] failed to list alert rules for %s: %v", event.EventType, ruleErr)
	}

	// Track channels handled or owned by enabled rules for this (event, target)
	// to guarantee zero double-delivery between rules and legacy channels, or
	// between overlapping rules targeting the same channel.
	handledChannels := make(map[string]struct{}, len(rows))
	dispatchedChannels := make(map[string]struct{}, len(rows))
	evalCtx := &ruleScopeContext{svc: s}
	baseTrigger := triggerForRecoveryEvent(event.EventType)

	for _, rule := range rules {
		if ctx.Err() != nil {
			return
		}
		// Patrol-owned threshold/grace rules take ownership of their bound
		// channels for matching targets so legacy 0s/30d/80% defaults never
		// fire prematurely or duplicate rule-evaluated alerts.
		if isPatrolOwnedOverrideRule(rule, event.EventType, baseTrigger) {
			if evalCtx.matchesEvent(ctx, rule.Scope, event) {
				for _, chID := range rule.ChannelIDs {
					handledChannels[chID] = struct{}{}
				}
			}
			continue
		}

		isRecovery := false
		if rule.TriggerType == event.EventType {
			isRecovery = false
		} else if baseTrigger != "" && rule.TriggerType == baseTrigger {
			isRecovery = true
		} else {
			continue
		}

		if !evalCtx.matchesEvent(ctx, rule.Scope, event) {
			continue
		}

		for _, chID := range rule.ChannelIDs {
			handledChannels[chID] = struct{}{}
		}
		if isRecovery && !rule.NotifyRecovery {
			continue
		}

		ruleEvent := event
		ruleEvent.RuleID = rule.ID
		ruleEvent.RuleName = rule.Name
		if isRecovery {
			ruleEvent.Severity = "info"
		} else {
			ruleEvent.Severity = rule.Severity
		}

		cooldown := time.Duration(rule.CooldownSeconds) * time.Second
		if rule.CooldownSeconds > 0 {
			if gen := healthEventGeneration(event); gen != "" {
				ruleEvent.DedupKey = fmt.Sprintf("rule:%s:%s:%s:%s", rule.ID, ruleEvent.EventType, gen, strings.TrimSpace(ruleEvent.TargetID))
			} else {
				ruleEvent.DedupKey = fmt.Sprintf("rule:%s:%s:%s", rule.ID, ruleEvent.EventType, strings.TrimSpace(ruleEvent.TargetID))
			}
			ruleEvent.DedupOnce = false
		} else {
			ruleEvent.DedupKey = fmt.Sprintf("rule:%s:%s", rule.ID, strings.TrimSpace(event.DedupKey))
		}
		if event.CooldownOverride > cooldown {
			cooldown = event.CooldownOverride
		}

		s.deliverRuleEventToChannels(ctx, rule, channelsByID, isMuted, muteState, ruleEvent, cooldown, dispatchedChannels)
	}

	// Legacy channel subscription fallback for channels not handled by any
	// enabled rule for this (event, target).
	for _, row := range rows {
		if ctx.Err() != nil {
			return
		}
		if !row.Enabled {
			continue
		}
		if _, taken := handledChannels[row.ID]; taken {
			continue
		}
		if !channelSubscribesEvent(row, event.EventType) {
			continue
		}
		if isMuted {
			suppressedEvent := event
			suppressedEvent.restoreIssuerSummary()
			if muteState.Reason != "" {
				if strings.TrimSpace(suppressedEvent.Summary) != "" {
					suppressedEvent.Summary = suppressedEvent.Summary + "\n静默备注: " + muteState.Reason
				} else {
					suppressedEvent.Summary = "静默备注: " + muteState.Reason
				}
			}
			s.recordDelivery(ctx, row, suppressedEvent, "suppressed", 0, "")
			continue
		}
		acquired, memoKey := s.tryAcquireCooldownSlot(ctx, row, event)
		if !acquired {
			continue
		}
		delivery, err := s.deliverToChannel(ctx, row, event, alertMaxRetries)
		if err != nil {
			s.releaseCooldownSlot(memoKey, false)
			continue
		}
		// Every health transition has a distinct event ID. Keep only the
		// in-flight lock and rely on bounded delivery history for retries.
		s.releaseCooldownSlot(memoKey, delivery.Status == "sent" && !isHealthAlert(event))
	}
}

func healthEventGeneration(event AlertEvent) string {
	if !isHealthAlert(event) {
		return ""
	}
	rest, ok := strings.CutPrefix(strings.TrimSpace(event.DedupKey), event.EventType+":")
	if !ok {
		return ""
	}
	gen, _, ok := strings.Cut(rest, ":")
	if !ok {
		return ""
	}
	return strings.TrimSpace(gen)
}

func isPatrolOwnedOverrideRule(rule AlertRule, eventType, baseTrigger string) bool {
	switch rule.TriggerType {
	case AlertEventNodeOffline:
		return rule.effectiveDurationSeconds() > 0 &&
			(eventType == AlertEventNodeOffline || baseTrigger == AlertEventNodeOffline)
	case AlertEventCertExpiring:
		return eventType == AlertEventCertExpiring
	case AlertEventTrafficQuotaWarning:
		return eventType == AlertEventTrafficQuotaWarning
	default:
		return false
	}
}

func (s *AlertService) deliverRuleEventToChannels(
	ctx context.Context,
	rule AlertRule,
	channelsByID map[string]storage.AlertChannelRow,
	isMuted bool,
	muteState AlertMuteState,
	event AlertEvent,
	cooldown time.Duration,
	dispatchedChannels map[string]struct{},
) {
	now := s.now().UTC()
	inQuiet := isInQuietHours(rule.QuietHours, now, s.displayClock.zone)

	for _, chID := range rule.ChannelIDs {
		if ctx.Err() != nil {
			return
		}
		if dispatchedChannels != nil {
			if _, already := dispatchedChannels[chID]; already {
				continue
			}
		}
		row, ok := channelsByID[chID]
		if !ok || !row.Enabled {
			continue
		}
		if isMuted {
			if dispatchedChannels != nil {
				dispatchedChannels[chID] = struct{}{}
			}
			suppressedEvent := event
			suppressedEvent.restoreIssuerSummary()
			if muteState.Reason != "" {
				if strings.TrimSpace(suppressedEvent.Summary) != "" {
					suppressedEvent.Summary = suppressedEvent.Summary + "\n静默备注: " + muteState.Reason
				} else {
					suppressedEvent.Summary = "静默备注: " + muteState.Reason
				}
			}
			s.recordDelivery(ctx, row, suppressedEvent, "suppressed", 0, "")
			continue
		}
		if inQuiet {
			suppressedEvent := event
			suppressedEvent.restoreIssuerSummary()
			note := fmt.Sprintf("静默时段抑制 (%s-%s)", rule.QuietHours.Start, rule.QuietHours.End)
			if strings.TrimSpace(suppressedEvent.Summary) != "" {
				suppressedEvent.Summary = suppressedEvent.Summary + "\n" + note
			} else {
				suppressedEvent.Summary = note
			}
			s.recordDelivery(ctx, row, suppressedEvent, "suppressed", 0, "")
			continue
		}
		acquired, memoKey := s.tryAcquireCooldownSlotWithDuration(ctx, row.ID, event, cooldown)
		if !acquired {
			continue
		}
		if dispatchedChannels != nil {
			dispatchedChannels[chID] = struct{}{}
		}
		delivery, err := s.deliverToChannel(ctx, row, event, alertMaxRetries)
		if err != nil {
			s.releaseCooldownSlot(memoKey, false)
			continue
		}
		s.releaseCooldownSlot(memoKey, delivery.Status == "sent" && !(isHealthAlert(event) && cooldown <= 0))
	}
}

// CheckAlertRules evaluates periodic alert rules:
// 1. Node resource thresholds (node.cpu_high, node.memory_high, node.disk_high) with duration and hysteresis
// 2. Grace-duration node offline rules (node.offline with duration_seconds > 0)
// 3. Custom-window certificate expiry rules (cert.expiring)
// 4. Custom-threshold traffic quota warning rules (traffic.quota_warning)
func (s *AlertService) CheckAlertRules(ctx context.Context) error {
	if s == nil || s.store == nil {
		return nil
	}
	s.ruleCheckMu.Lock()
	defer s.ruleCheckMu.Unlock()

	rules, err := s.loadEnabledRules(ctx)
	if err != nil {
		return err
	}
	if len(rules) == 0 {
		return nil
	}

	var resourceRules, offlineRules, certRules, trafficRules []AlertRule
	for _, rule := range rules {
		switch {
		case isResourceRuleTrigger(rule.TriggerType):
			resourceRules = append(resourceRules, rule)
		case rule.TriggerType == AlertEventNodeOffline && rule.effectiveDurationSeconds() > 0:
			offlineRules = append(offlineRules, rule)
		case rule.TriggerType == AlertEventCertExpiring:
			certRules = append(certRules, rule)
		case rule.TriggerType == AlertEventTrafficQuotaWarning:
			trafficRules = append(trafficRules, rule)
		}
	}
	if len(resourceRules) == 0 && len(offlineRules) == 0 && len(certRules) == 0 && len(trafficRules) == 0 {
		return nil
	}

	channelRows, err := s.store.ListAlertChannels(ctx)
	if err != nil {
		return err
	}
	channelsByID := make(map[string]storage.AlertChannelRow, len(channelRows))
	for _, row := range channelRows {
		channelsByID[row.ID] = row
	}
	muteState, muteErr := s.GetMute(ctx)
	isMuted := muteErr == nil && muteState.Active
	evalCtx := &ruleScopeContext{svc: s}
	now := s.now().UTC()

	var snapshot AgentMonitorSnapshot
	snapshotLoaded := false
	if (len(resourceRules) > 0 || len(trafficRules) > 0) && s.monitor != nil {
		snap, snapErr := s.monitor.MonitorSnapshot(ctx)
		if snapErr != nil {
			return snapErr
		}
		snapshot = snap
		snapshotLoaded = true
	}

	if len(resourceRules) > 0 && snapshotLoaded {
		for _, rule := range resourceRules {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			s.evaluateResourceRule(ctx, rule, snapshot, evalCtx, channelsByID, isMuted, muteState, now)
		}
	}

	if len(offlineRules) > 0 {
		var agents []AgentSummary
		if s.agents != nil {
			listed, listErr := s.agents.List(ctx)
			if listErr != nil {
				return listErr
			}
			agents = listed
		} else if snapshotLoaded {
			for _, a := range snapshot.Agents {
				agents = append(agents, AgentSummary{
					ID:         a.ID,
					Name:       a.Name,
					Status:     a.Status,
					LastSeenAt: a.LastSeenAt,
					Tags:       a.Tags,
				})
			}
		}
		if len(agents) > 0 {
			for _, rule := range offlineRules {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				s.evaluateGraceOfflineRule(ctx, rule, agents, evalCtx, channelsByID, isMuted, muteState, now)
			}
		}
	}

	if len(certRules) > 0 && s.certificates != nil {
		certs, certErr := s.certificates.List(ctx, "")
		if certErr != nil {
			return certErr
		}
		for _, rule := range certRules {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			s.evaluateCertExpiryRule(ctx, rule, certs, evalCtx, channelsByID, isMuted, muteState, now)
		}
	}

	if len(trafficRules) > 0 && snapshotLoaded {
		for _, rule := range trafficRules {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			s.evaluateTrafficQuotaRule(ctx, rule, snapshot, evalCtx, channelsByID, isMuted, muteState, now)
		}
	}

	return nil
}

func (s *AlertService) evaluateResourceRule(
	ctx context.Context,
	rule AlertRule,
	snapshot AgentMonitorSnapshot,
	evalCtx *ruleScopeContext,
	channelsByID map[string]storage.AlertChannelRow,
	isMuted bool,
	muteState AlertMuteState,
	now time.Time,
) {
	statesList, err := s.store.ListAlertRuleStates(ctx, rule.ID)
	if err != nil {
		return
	}
	states := make(map[string]storage.AlertRuleStateRow, len(statesList))
	for _, st := range statesList {
		states[st.TargetKey] = st
	}

	threshold := rule.effectiveThresholdPercent()
	duration := time.Duration(rule.effectiveDurationSeconds()) * time.Second
	hysteresis := rule.effectiveHysteresisPercent()
	recoverThreshold := math.Max(0, threshold-hysteresis)
	cooldown := time.Duration(rule.CooldownSeconds) * time.Second

	seenTargets := make(map[string]struct{}, len(snapshot.Agents))
	for _, agent := range snapshot.Agents {
		if !evalCtx.matchesNode(ctx, rule.Scope, agent.ID, agent.Tags) {
			continue
		}
		seenTargets[agent.ID] = struct{}{}
		if strings.ToLower(strings.TrimSpace(agent.Status)) != "online" {
			if prev, ok := states[agent.ID]; ok && prev.State == "pending" {
				_ = s.store.SaveAlertRuleState(ctx, storage.AlertRuleStateRow{
					RuleID:          rule.ID,
					TargetKey:       agent.ID,
					State:           "ok",
					FirstBreachedAt: nil,
					FiredAt:         prev.FiredAt,
					ResolvedAt:      prev.ResolvedAt,
					LastEvaluatedAt: now,
				})
			}
			continue
		}
		valPtr, label := extractResourceMetric(rule.TriggerType, agent.Metrics)
		if valPtr == nil {
			if prev, ok := states[agent.ID]; ok && prev.State == "pending" {
				_ = s.store.SaveAlertRuleState(ctx, storage.AlertRuleStateRow{
					RuleID:          rule.ID,
					TargetKey:       agent.ID,
					State:           "ok",
					FirstBreachedAt: nil,
					FiredAt:         prev.FiredAt,
					ResolvedAt:      prev.ResolvedAt,
					LastEvaluatedAt: now,
				})
			}
			continue
		}
		val := *valPtr
		prev, existed := states[agent.ID]
		prevState := "ok"
		if existed && prev.State != "" {
			prevState = prev.State
		}

		name := NodeDisplayName(agent.ID, agent.Name)
		if val >= threshold {
			switch prevState {
			case "ok":
				if duration <= 0 {
					firedAt := now
					summary := fmt.Sprintf("节点 %s %s使用率达到 %.1f%%（阈值 %.1f%%）。", name, label, val, threshold)
					_ = s.store.SaveAlertRuleState(ctx, storage.AlertRuleStateRow{
						RuleID:          rule.ID,
						TargetKey:       agent.ID,
						State:           "firing",
						FirstBreachedAt: &firedAt,
						FiredAt:         &firedAt,
						ResolvedAt:      prev.ResolvedAt,
						LastEvaluatedAt: now,
						LastValue:       val,
						LastSummary:     summary,
					})
					event := buildResourceAlertEvent(rule, agent, label, val, threshold, false, now)
					s.deliverRuleEventToChannels(ctx, rule, channelsByID, isMuted, muteState, event, cooldown, nil)
				} else {
					breachedAt := now
					_ = s.store.SaveAlertRuleState(ctx, storage.AlertRuleStateRow{
						RuleID:          rule.ID,
						TargetKey:       agent.ID,
						State:           "pending",
						FirstBreachedAt: &breachedAt,
						FiredAt:         prev.FiredAt,
						ResolvedAt:      prev.ResolvedAt,
						LastEvaluatedAt: now,
						LastValue:       val,
					})
				}
			case "pending":
				breachedAt := now
				if prev.FirstBreachedAt != nil && !prev.FirstBreachedAt.IsZero() {
					breachedAt = prev.FirstBreachedAt.UTC()
				}
				if now.Sub(breachedAt) >= duration {
					firedAt := now
					summary := fmt.Sprintf("节点 %s %s使用率持续达到 %.1f%%（阈值 %.1f%%，持续 %ds）。", name, label, val, threshold, rule.effectiveDurationSeconds())
					_ = s.store.SaveAlertRuleState(ctx, storage.AlertRuleStateRow{
						RuleID:          rule.ID,
						TargetKey:       agent.ID,
						State:           "firing",
						FirstBreachedAt: &breachedAt,
						FiredAt:         &firedAt,
						ResolvedAt:      prev.ResolvedAt,
						LastEvaluatedAt: now,
						LastValue:       val,
						LastSummary:     summary,
					})
					event := buildResourceAlertEvent(rule, agent, label, val, threshold, false, now)
					s.deliverRuleEventToChannels(ctx, rule, channelsByID, isMuted, muteState, event, cooldown, nil)
				} else {
					_ = s.store.SaveAlertRuleState(ctx, storage.AlertRuleStateRow{
						RuleID:          rule.ID,
						TargetKey:       agent.ID,
						State:           "pending",
						FirstBreachedAt: &breachedAt,
						FiredAt:         prev.FiredAt,
						ResolvedAt:      prev.ResolvedAt,
						LastEvaluatedAt: now,
						LastValue:       val,
					})
				}
			case "firing":
				prev.LastEvaluatedAt = now
				prev.LastValue = val
				_ = s.store.SaveAlertRuleState(ctx, prev)
			}
			continue
		}

		// Metric is below threshold
		switch prevState {
		case "pending":
			_ = s.store.SaveAlertRuleState(ctx, storage.AlertRuleStateRow{
				RuleID:          rule.ID,
				TargetKey:       agent.ID,
				State:           "ok",
				FirstBreachedAt: nil,
				FiredAt:         prev.FiredAt,
				ResolvedAt:      prev.ResolvedAt,
				LastEvaluatedAt: now,
				LastValue:       val,
			})
		case "firing":
			if val <= recoverThreshold {
				resolvedAt := now
				summary := fmt.Sprintf("节点 %s %s使用率已回落至 %.1f%%（恢复线 %.1f%%）。", name, label, val, recoverThreshold)
				_ = s.store.SaveAlertRuleState(ctx, storage.AlertRuleStateRow{
					RuleID:          rule.ID,
					TargetKey:       agent.ID,
					State:           "ok",
					FirstBreachedAt: nil,
					FiredAt:         prev.FiredAt,
					ResolvedAt:      &resolvedAt,
					LastEvaluatedAt: now,
					LastValue:       val,
					LastSummary:     summary,
				})
				if rule.NotifyRecovery {
					event := buildResourceAlertEvent(rule, agent, label, val, threshold, true, now)
					s.deliverRuleEventToChannels(ctx, rule, channelsByID, isMuted, muteState, event, cooldown, nil)
				}
			} else {
				// Within hysteresis deadband: stay firing to prevent oscillation
				prev.LastEvaluatedAt = now
				prev.LastValue = val
				_ = s.store.SaveAlertRuleState(ctx, prev)
			}
		}
	}

	for key := range states {
		if _, ok := seenTargets[key]; !ok {
			_ = s.store.DeleteAlertRuleState(ctx, rule.ID, key)
		}
	}
}

func extractResourceMetric(triggerType string, metrics AgentMonitorMetrics) (*float64, string) {
	switch triggerType {
	case AlertEventNodeCPUHigh:
		return metrics.CPUUsagePercent, "CPU"
	case AlertEventNodeMemoryHigh:
		return metrics.MemoryUsagePercent, "内存"
	case AlertEventNodeDiskHigh:
		return metrics.DiskUsagePercent, "磁盘"
	default:
		return nil, ""
	}
}

func buildResourceAlertEvent(rule AlertRule, agent AgentMonitorAgent, label string, val, threshold float64, recovered bool, now time.Time) AlertEvent {
	name := NodeDisplayName(agent.ID, agent.Name)
	eventType := rule.TriggerType
	severity := rule.Severity
	title := fmt.Sprintf("节点 %s 使用率过高: %s", label, name)
	summary := fmt.Sprintf("节点 %s %s使用率当前 %.1f%%，已超过阈值 %.1f%%。", name, label, val, threshold)
	if dur := rule.effectiveDurationSeconds(); dur > 0 {
		summary = fmt.Sprintf("节点 %s %s使用率当前 %.1f%%，持续超过阈值 %.1f%% 达 %d 秒。", name, label, val, threshold, dur)
	}
	if recovered {
		eventType = recoveryEventForTrigger(rule.TriggerType)
		severity = "info"
		title = fmt.Sprintf("节点 %s 使用率恢复正常: %s", label, name)
		summary = fmt.Sprintf("节点 %s %s使用率已回落至 %.1f%%（阈值 %.1f%%）。", name, label, val, threshold)
	}
	return AlertEvent{
		EventType: eventType,
		Severity:  severity,
		TargetID:  agent.ID,
		DedupKey:  fmt.Sprintf("rule:%s:%s:%s", rule.ID, eventType, agent.ID),
		RuleID:    rule.ID,
		RuleName:  rule.Name,
		Title:     title,
		Summary:   summary,
		Details: map[string]any{
			"agent_id":          agent.ID,
			"agent_name":        name,
			"metric":            label,
			"value_percent":     val,
			"threshold_percent": threshold,
			"rule_id":           rule.ID,
			"rule_name":         rule.Name,
		},
		OccurredAt: now,
	}
}

func (s *AlertService) evaluateGraceOfflineRule(
	ctx context.Context,
	rule AlertRule,
	agents []AgentSummary,
	evalCtx *ruleScopeContext,
	channelsByID map[string]storage.AlertChannelRow,
	isMuted bool,
	muteState AlertMuteState,
	now time.Time,
) {
	statesList, err := s.store.ListAlertRuleStates(ctx, rule.ID)
	if err != nil {
		return
	}
	states := make(map[string]storage.AlertRuleStateRow, len(statesList))
	for _, st := range statesList {
		states[st.TargetKey] = st
	}

	duration := time.Duration(rule.effectiveDurationSeconds()) * time.Second
	cooldown := time.Duration(rule.CooldownSeconds) * time.Second
	seenTargets := make(map[string]struct{}, len(agents))

	for _, agent := range agents {
		if !evalCtx.matchesNode(ctx, rule.Scope, agent.ID, agent.Tags) {
			continue
		}
		seenTargets[agent.ID] = struct{}{}
		offline := strings.ToLower(strings.TrimSpace(agent.Status)) != "online"
		prev, existed := states[agent.ID]
		prevState := "ok"
		if existed && prev.State != "" {
			prevState = prev.State
		}
		name := NodeDisplayName(agent.ID, agent.Name)

		if offline {
			switch prevState {
			case "ok":
				breachedAt := now
				_ = s.store.SaveAlertRuleState(ctx, storage.AlertRuleStateRow{
					RuleID:          rule.ID,
					TargetKey:       agent.ID,
					State:           "pending",
					FirstBreachedAt: &breachedAt,
					FiredAt:         prev.FiredAt,
					ResolvedAt:      prev.ResolvedAt,
					LastEvaluatedAt: now,
				})
			case "pending":
				breachedAt := now
				if prev.FirstBreachedAt != nil && !prev.FirstBreachedAt.IsZero() {
					breachedAt = prev.FirstBreachedAt.UTC()
				}
				if now.Sub(breachedAt) >= duration {
					firedAt := now
					summary := fmt.Sprintf("节点 %s 持续离线已超过 %d 秒。", name, rule.effectiveDurationSeconds())
					_ = s.store.SaveAlertRuleState(ctx, storage.AlertRuleStateRow{
						RuleID:          rule.ID,
						TargetKey:       agent.ID,
						State:           "firing",
						FirstBreachedAt: &breachedAt,
						FiredAt:         &firedAt,
						ResolvedAt:      prev.ResolvedAt,
						LastEvaluatedAt: now,
						LastSummary:     summary,
					})
					event := AlertEvent{
						EventType: AlertEventNodeOffline,
						Severity:  rule.Severity,
						TargetID:  agent.ID,
						DedupKey:  fmt.Sprintf("rule:%s:%s:%s", rule.ID, AlertEventNodeOffline, agent.ID),
						RuleID:    rule.ID,
						RuleName:  rule.Name,
						Title:     fmt.Sprintf("节点离线: %s", name),
						Summary:   summary,
						Details: map[string]any{
							"agent_id":         agent.ID,
							"agent_name":       name,
							"last_seen_at":     agent.LastSeenAt,
							"duration_seconds": rule.effectiveDurationSeconds(),
							"rule_id":          rule.ID,
							"rule_name":        rule.Name,
						},
						OccurredAt: now,
					}
					s.deliverRuleEventToChannels(ctx, rule, channelsByID, isMuted, muteState, event, cooldown, nil)
				} else {
					_ = s.store.SaveAlertRuleState(ctx, storage.AlertRuleStateRow{
						RuleID:          rule.ID,
						TargetKey:       agent.ID,
						State:           "pending",
						FirstBreachedAt: &breachedAt,
						FiredAt:         prev.FiredAt,
						ResolvedAt:      prev.ResolvedAt,
						LastEvaluatedAt: now,
					})
				}
			case "firing":
				prev.LastEvaluatedAt = now
				_ = s.store.SaveAlertRuleState(ctx, prev)
			}
			continue
		}

		// Agent is online
		switch prevState {
		case "pending":
			_ = s.store.SaveAlertRuleState(ctx, storage.AlertRuleStateRow{
				RuleID:          rule.ID,
				TargetKey:       agent.ID,
				State:           "ok",
				FirstBreachedAt: nil,
				FiredAt:         prev.FiredAt,
				ResolvedAt:      prev.ResolvedAt,
				LastEvaluatedAt: now,
			})
		case "firing":
			resolvedAt := now
			_ = s.store.SaveAlertRuleState(ctx, storage.AlertRuleStateRow{
				RuleID:          rule.ID,
				TargetKey:       agent.ID,
				State:           "ok",
				FirstBreachedAt: nil,
				FiredAt:         prev.FiredAt,
				ResolvedAt:      &resolvedAt,
				LastEvaluatedAt: now,
				LastSummary:     fmt.Sprintf("节点 %s 已恢复在线。", name),
			})
			if rule.NotifyRecovery {
				event := AlertEvent{
					EventType: AlertEventNodeRecovered,
					Severity:  "info",
					TargetID:  agent.ID,
					DedupKey:  fmt.Sprintf("rule:%s:%s:%s", rule.ID, AlertEventNodeRecovered, agent.ID),
					RuleID:    rule.ID,
					RuleName:  rule.Name,
					Title:     fmt.Sprintf("节点恢复在线: %s", name),
					Summary:   fmt.Sprintf("节点 %s 已恢复在线。", name),
					Details: map[string]any{
						"agent_id":     agent.ID,
						"agent_name":   name,
						"last_seen_at": agent.LastSeenAt,
						"rule_id":      rule.ID,
						"rule_name":    rule.Name,
					},
					OccurredAt: now,
				}
				s.deliverRuleEventToChannels(ctx, rule, channelsByID, isMuted, muteState, event, cooldown, nil)
			}
		}
	}

	for key := range states {
		if _, ok := seenTargets[key]; !ok {
			_ = s.store.DeleteAlertRuleState(ctx, rule.ID, key)
		}
	}
}

func (s *AlertService) evaluateCertExpiryRule(
	ctx context.Context,
	rule AlertRule,
	certs []ManagedCertificate,
	evalCtx *ruleScopeContext,
	channelsByID map[string]storage.AlertChannelRow,
	isMuted bool,
	muteState AlertMuteState,
	now time.Time,
) {
	statesList, err := s.store.ListAlertRuleStates(ctx, rule.ID)
	if err != nil {
		return
	}
	states := make(map[string]storage.AlertRuleStateRow, len(statesList))
	for _, st := range statesList {
		states[st.TargetKey] = st
	}

	days := rule.effectiveDaysBeforeExpiry()
	threshold := now.Add(time.Duration(days) * 24 * time.Hour)
	cooldown := time.Duration(rule.CooldownSeconds) * time.Second
	if alertCertExpiryCooldown > cooldown {
		cooldown = alertCertExpiryCooldown
	}

	seenTargets := make(map[string]struct{}, len(certs))
	for _, cert := range certs {
		if !cert.Enabled {
			continue
		}
		if !evalCtx.matchesCertificate(ctx, rule.Scope, cert) {
			continue
		}
		targetKey := strconv.Itoa(cert.ID)
		seenTargets[targetKey] = struct{}{}
		prev := states[targetKey]

		if CertificateExpiresSoon(cert, now, threshold) {
			notAfter, parseErr := time.Parse(time.RFC3339, cert.NotAfter)
			daysLeft := 0
			if parseErr == nil {
				daysLeft = int(notAfter.Sub(now).Hours() / 24)
				if daysLeft < 0 {
					daysLeft = 0
				}
			}
			firedAt := now
			if prev.FiredAt != nil && !prev.FiredAt.IsZero() && prev.State == "firing" {
				firedAt = prev.FiredAt.UTC()
			}
			summary := fmt.Sprintf("证书 %s (#%d) 将于 %s 过期（剩余约 %d 天，规则预警 %d 天）。", cert.Domain, cert.ID, cert.NotAfter, daysLeft, days)
			_ = s.store.SaveAlertRuleState(ctx, storage.AlertRuleStateRow{
				RuleID:          rule.ID,
				TargetKey:       targetKey,
				State:           "firing",
				FirstBreachedAt: &firedAt,
				FiredAt:         &firedAt,
				ResolvedAt:      prev.ResolvedAt,
				LastEvaluatedAt: now,
				LastValue:       float64(daysLeft),
				LastSummary:     summary,
			})
			event := AlertEvent{
				EventType: AlertEventCertExpiring,
				Severity:  rule.Severity,
				TargetID:  targetKey,
				DedupKey:  fmt.Sprintf("rule:%s:%s:%d:%s", rule.ID, AlertEventCertExpiring, cert.ID, cert.NotAfter),
				RuleID:    rule.ID,
				RuleName:  rule.Name,
				Title:     fmt.Sprintf("证书即将过期: %s", cert.Domain),
				Summary:   summary,
				Details: map[string]any{
					"cert_id":            cert.ID,
					"domain":             cert.Domain,
					"not_after":          cert.NotAfter,
					"days_left":          daysLeft,
					"days_before_expiry": days,
					"rule_id":            rule.ID,
					"rule_name":          rule.Name,
				},
				OccurredAt: now,
			}
			inQuiet := isInQuietHours(rule.QuietHours, now, s.displayClock.zone)
			if !(prev.State == "firing" && (isMuted || inQuiet)) {
				s.deliverRuleEventToChannels(ctx, rule, channelsByID, isMuted, muteState, event, cooldown, nil)
			}
		} else if prev.State == "firing" {
			resolvedAt := now
			_ = s.store.SaveAlertRuleState(ctx, storage.AlertRuleStateRow{
				RuleID:          rule.ID,
				TargetKey:       targetKey,
				State:           "ok",
				FirstBreachedAt: nil,
				FiredAt:         prev.FiredAt,
				ResolvedAt:      &resolvedAt,
				LastEvaluatedAt: now,
			})
		}
	}

	for key := range states {
		if _, ok := seenTargets[key]; !ok {
			_ = s.store.DeleteAlertRuleState(ctx, rule.ID, key)
		}
	}
}

func (s *AlertService) evaluateTrafficQuotaRule(
	ctx context.Context,
	rule AlertRule,
	snapshot AgentMonitorSnapshot,
	evalCtx *ruleScopeContext,
	channelsByID map[string]storage.AlertChannelRow,
	isMuted bool,
	muteState AlertMuteState,
	now time.Time,
) {
	statesList, err := s.store.ListAlertRuleStates(ctx, rule.ID)
	if err != nil {
		return
	}
	states := make(map[string]storage.AlertRuleStateRow, len(statesList))
	for _, st := range statesList {
		states[st.TargetKey] = st
	}

	threshold := rule.effectiveThresholdPercent()
	seenTargets := make(map[string]struct{}, len(snapshot.Agents))

	for _, agent := range snapshot.Agents {
		if !evalCtx.matchesNode(ctx, rule.Scope, agent.ID, agent.Tags) {
			continue
		}
		seenTargets[agent.ID] = struct{}{}
		prev := states[agent.ID]
		if agent.Traffic == nil || agent.Traffic.MonthlyQuotaBytes == nil || *agent.Traffic.MonthlyQuotaBytes <= 0 {
			if prev.State == "firing" {
				resolvedAt := now
				_ = s.store.SaveAlertRuleState(ctx, storage.AlertRuleStateRow{
					RuleID:          rule.ID,
					TargetKey:       agent.ID,
					State:           "ok",
					FirstBreachedAt: nil,
					FiredAt:         prev.FiredAt,
					ResolvedAt:      &resolvedAt,
					LastEvaluatedAt: now,
				})
			}
			continue
		}

		quotaBytes := *agent.Traffic.MonthlyQuotaBytes
		pct := float64(agent.Traffic.UsedBytes) * 100.0 / float64(quotaBytes)
		if pct >= threshold {
			cycleKey := s.trafficRuleCycleKey(ctx, agent.ID, now)
			name := NodeDisplayName(agent.ID, agent.Name)
			firedAt := now
			if prev.FiredAt != nil && !prev.FiredAt.IsZero() && prev.State == "firing" {
				firedAt = prev.FiredAt.UTC()
			}
			summary := fmt.Sprintf("节点 %s 当前计费周期流量已达 %.1f%%（规则预警阈值 %.1f%%）。", name, pct, threshold)
			_ = s.store.SaveAlertRuleState(ctx, storage.AlertRuleStateRow{
				RuleID:          rule.ID,
				TargetKey:       agent.ID,
				State:           "firing",
				FirstBreachedAt: &firedAt,
				FiredAt:         &firedAt,
				ResolvedAt:      prev.ResolvedAt,
				LastEvaluatedAt: now,
				LastValue:       pct,
				LastSummary:     summary,
			})
			event := AlertEvent{
				EventType: AlertEventTrafficQuotaWarning,
				Severity:  rule.Severity,
				TargetID:  agent.ID,
				DedupKey:  fmt.Sprintf("rule:%s:%s:%s:%s", rule.ID, AlertEventTrafficQuotaWarning, agent.ID, cycleKey),
				DedupOnce: true,
				RuleID:    rule.ID,
				RuleName:  rule.Name,
				Title:     fmt.Sprintf("节点流量配额预警: %s", name),
				Summary:   summary,
				Details: map[string]any{
					"agent_id":                  agent.ID,
					"agent_name":                name,
					"cycle_start":               cycleKey,
					"used_bytes":                agent.Traffic.UsedBytes,
					"monthly_quota_bytes":       quotaBytes,
					"quota_percent":             pct,
					"warning_threshold_percent": threshold,
					"rule_id":                   rule.ID,
					"rule_name":                 rule.Name,
				},
				OccurredAt: now,
			}
			inQuiet := isInQuietHours(rule.QuietHours, now, s.displayClock.zone)
			if !(prev.State == "firing" && (isMuted || inQuiet)) {
				s.deliverRuleEventToChannels(ctx, rule, channelsByID, isMuted, muteState, event, 0, nil)
			}
		} else if prev.State == "firing" {
			resolvedAt := now
			_ = s.store.SaveAlertRuleState(ctx, storage.AlertRuleStateRow{
				RuleID:          rule.ID,
				TargetKey:       agent.ID,
				State:           "ok",
				FirstBreachedAt: nil,
				FiredAt:         prev.FiredAt,
				ResolvedAt:      &resolvedAt,
				LastEvaluatedAt: now,
				LastValue:       pct,
			})
		}
	}

	for key := range states {
		if _, ok := seenTargets[key]; !ok {
			_ = s.store.DeleteAlertRuleState(ctx, rule.ID, key)
		}
	}
}

func (s *AlertService) trafficRuleCycleKey(ctx context.Context, agentID string, now time.Time) string {
	loc := s.displayClock.zone
	if loc == nil {
		loc = time.UTC
	}
	localNow := now.In(loc)
	cycleDay := 1
	if reader, ok := s.store.(alertTrafficPolicyReader); ok {
		if policy, err := reader.GetTrafficPolicy(ctx, agentID); err == nil && policy.CycleStartDay >= 1 && policy.CycleStartDay <= 28 {
			cycleDay = policy.CycleStartDay
		}
	}
	year, month, day := localNow.Date()
	if day < cycleDay {
		firstOfMonth := time.Date(year, month, 1, 0, 0, 0, 0, loc).AddDate(0, -1, 0)
		year, month, _ = firstOfMonth.Date()
	}
	return fmt.Sprintf("%04d-%02d-%02d", year, int(month), cycleDay)
}
