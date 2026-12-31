package http

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

type firingStore struct {
	service.AlertStore
	summaryReads int
	err          error
}

func (*firingStore) ListAlertRules(context.Context) ([]storage.AlertRuleRow, error) {
	const scope = `{"mode":"nodes","node_ids":["edge","gateway"]}`
	return []storage.AlertRuleRow{
		{ID: "11", TriggerType: service.AlertEventNodeCPUHigh, Enabled: true, ScopeJSON: scope},
		{ID: "12", TriggerType: service.AlertEventCertExpiring, Enabled: true, ScopeJSON: scope},
		{ID: "13", TriggerType: service.AlertEventBackendUnhealthy, Enabled: true, ScopeJSON: scope},
		{ID: "14", TriggerType: service.AlertEventNodeCPUHigh, ScopeJSON: scope},
		{ID: "15", TriggerType: service.AlertEventNodeOffline, Enabled: true, ScopeJSON: scope, ConditionJSON: `{"duration_seconds":60}`},
		{ID: "16", TriggerType: service.AlertEventNodeOffline, Enabled: true, ScopeJSON: scope},
		{ID: "17", TriggerType: service.AlertEventTrafficQuotaWarning, Enabled: true, ScopeJSON: scope},
		{ID: "18", Name: "secret", TriggerType: service.AlertEventNodeCPUHigh, Enabled: true, ScopeJSON: `{"mode":"nodes","node_ids":["remote"]}`},
		{ID: "19", TriggerType: service.AlertEventNodeCPUHigh, Enabled: true, ScopeJSON: scope, UpdatedAt: time.Date(2026, 12, 31, 7, 0, 0, 0, time.UTC)},
	}, nil
}

func (s *firingStore) GetAlertRule(ctx context.Context, id string) (storage.AlertRuleRow, bool, error) {
	rules, _ := s.ListAlertRules(ctx)
	for _, rule := range rules {
		if rule.ID == id {
			return rule, true, nil
		}
	}
	return storage.AlertRuleRow{}, false, nil
}

func (s *firingStore) SummarizeAlertRuleStates(context.Context) (map[string]storage.AlertRuleStateSummary, error) {
	s.summaryReads++
	fired := time.Date(2026, 12, 31, 14, 32, 0, 0, time.FixedZone("UTC+8", 8*3600))
	evaluated := fired.Add(2 * time.Minute)
	delivery := fired.Add(5 * time.Minute)
	node := storage.AlertRuleStateSummary{FiringCount: 2, LastFiredAt: &delivery, FiringTargets: []storage.AlertRuleFiringTarget{
		{TargetKey: "gateway", FiredAt: &fired, LastEvaluatedAt: evaluated},
		{TargetKey: "remote", FiredAt: &delivery, LastEvaluatedAt: delivery},
	}}
	cert := storage.AlertRuleStateSummary{FiringCount: 2, FiringTargets: []storage.AlertRuleFiringTarget{
		{TargetKey: "8"}, {TargetKey: "9"},
	}}
	return map[string]storage.AlertRuleStateSummary{
		"11": node, "12": cert, "13": node, "14": node, "15": node, "16": node,
		"17": {LastFiredAt: &delivery}, "19": node,
	}, s.err
}

func TestScopedLastTriggeredAtDoesNotReuseHiddenHistoryOrDeliveryTime(t *testing.T) {
	d, _ := usageDependencies()
	ctx := context.WithValue(t.Context(), actorContextKey{}, authz.Actor{ID: "caller", VisibleResourceGroups: []string{"visible"}})
	fired := time.Date(2026, 12, 31, 14, 32, 0, 0, time.FixedZone("UTC+8", 8*3600))
	later := fired.Add(7 * time.Minute).UTC().Format(time.RFC3339)
	rules := []service.AlertRule{
		{ID: "resolved", Enabled: true, TriggerType: service.AlertEventCertExpiring, LastTriggeredAt: later},
		{ID: "active", Enabled: true, TriggerType: service.AlertEventCertExpiring, LastTriggeredAt: later, FiringCount: 1,
			FiringTargets: []storage.AlertRuleFiringTarget{{TargetKey: "8", FiredAt: &fired}}},
		{ID: "untimed", Enabled: true, TriggerType: service.AlertEventCertExpiring, LastTriggeredAt: later, FiringCount: 1,
			FiringTargets: []storage.AlertRuleFiringTarget{{TargetKey: "8"}}},
		{ID: "disabled", TriggerType: service.AlertEventCertExpiring, LastTriggeredAt: later},
	}
	rows := d.panelAlertRules(ctx, rules)
	for i, want := range []string{"", fired.UTC().Format(time.RFC3339), "", ""} {
		if rows[i].LastTriggeredAt != want {
			t.Errorf("%s last_triggered_at=%q, want %q", rows[i].ID, rows[i].LastTriggeredAt, want)
		}
	}
	if rows[0].FiringCount == nil || *rows[0].FiringCount != 0 || len(rows[1].FiringTargets) != 1 {
		t.Fatalf("visible target or resolved state was lost: %+v", rows)
	}
	if admin := d.panelAlertRules(t.Context(), rules); admin[0].LastTriggeredAt != later {
		t.Fatalf("unrestricted history lost: %+v", admin)
	}
}

func TestFiringTargetsRespectScopeAndUseObservationTimes(t *testing.T) {
	d, inventory := usageDependencies()
	store := &firingStore{}
	alerts := service.NewAlertService(store, nil, service.AlertServiceOptions{})
	defer alerts.Close()
	d.AlertService = alerts
	var response struct {
		Rules []panelAlertRule
		Rule  panelAlertRule
	}
	scopedUsageGet(t, "alerts/rules", d.handleAlertRules, &response)
	if len(response.Rules) != 8 || store.summaryReads != 1 || inventory.reads != 1 {
		t.Fatalf("visible rules %d, state reads %d, service inventories %d", len(response.Rules), store.summaryReads, inventory.reads)
	}
	for _, rule := range response.Rules {
		switch rule.ID {
		case "11", "15":
			if rule.FiringCount == nil || *rule.FiringCount != 1 || len(rule.FiringTargets) != 1 || rule.LastTriggeredAt != "" {
				t.Fatalf("wrong filtered summary %+v", rule)
			}
			target := rule.FiringTargets[0]
			if target.TargetID != "gateway" || target.AgentName != "same" || target.FiredAt.Format(time.RFC3339) != "2026-12-31T06:32:00Z" ||
				target.LastEvaluatedAt.Format(time.RFC3339) != "2026-12-31T06:34:00Z" || len(target.AffectedServices) != 2 ||
				target.AffectedServices[0].ID != 1 || target.AffectedServices[1].ID != 4 {
				t.Fatalf("wrong target %+v", target)
			}
		case "12":
			if len(rule.FiringTargets) != 1 || *rule.FiringCount != 1 {
				t.Fatalf("certificate with invisible assignment was counted: %+v", rule)
			}
			target := rule.FiringTargets[0]
			if target.TargetID != "8" || target.CertificateDomain != "public.example" || !target.FiredAt.IsZero() ||
				len(target.AffectedServices) != 1 || target.AffectedServices[0].ID != 1 {
				t.Fatalf("wrong certificate target %+v", target)
			}
		case "19":
			if rule.FiringCount != nil || len(rule.FiringTargets) != 0 || rule.LastTriggeredAt != "" {
				t.Fatalf("old evaluation survived a rule change: %+v", rule)
			}
		default:
			if rule.FiringCount == nil || *rule.FiringCount != 0 || len(rule.FiringTargets) > 0 {
				t.Fatalf("historical delivery, disabled or event-only rule invented a firing target: %+v", rule)
			}
		}
	}
	scopedUsageGet(t, "alerts/rules/11", d.handleAlertRule, &response)
	if len(response.Rule.FiringTargets) != 1 || *response.Rule.FiringCount != 1 {
		t.Fatalf("single rule and list disagree: %+v", response.Rule)
	}
	raw, err := alerts.GetRule(t.Context(), "11")
	wire, marshalErr := json.Marshal(raw)
	if err != nil || marshalErr != nil || strings.Contains(string(wire), "remote") || raw.FiringCount != 2 {
		t.Fatalf("unprojected rule exposed raw target keys: %s (%v %v)", wire, err, marshalErr)
	}
	inventory.err = errors.New("service inventory unavailable")
	body := scopedUsageGet(t, "alerts/rules/11", d.handleAlertRule, &response)
	if strings.Contains(body, "affected_services") || !strings.Contains(body, "gateway") {
		t.Fatal("missing references became zero or hid the visible target", body)
	}
	d.AgentService = nil
	body = scopedUsageGet(t, "alerts/rules/11", d.handleAlertRule, &response)
	if strings.Contains(body, "firing_count") || strings.Contains(body, "firing_targets") {
		t.Fatal("unverifiable scope fell back to the global count", body)
	}
	store.err = errors.New("state unavailable")
	body = scopedUsageGet(t, "alerts/rules/11", d.handleAlertRule, &response)
	if strings.Contains(body, "firing_count") {
		t.Fatal("state read failed but claimed a zero count", body)
	}
}
