package http

import (
	"context"
	"strconv"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
)

type panelAlertRule struct {
	service.AlertRule
	FiringCount   *int                `json:"firing_count,omitempty"`
	FiringTargets []alertFiringTarget `json:"firing_targets,omitempty"`
}

type alertFiringTarget struct {
	TargetID          string                     `json:"target_id"`
	FiredAt           time.Time                  `json:"fired_at,omitzero"`
	LastEvaluatedAt   time.Time                  `json:"last_evaluated_at,omitzero"`
	AgentName         string                     `json:"agent_name,omitempty"`
	CertificateDomain string                     `json:"certificate_domain,omitempty"`
	AffectedServices  []service.ServiceReference `json:"affected_services,omitzero"`
}

// A visible rule need not have visible targets: service scopes can involve
// other nodes, and a certificate may be assigned to more than one group.
// Match against live, filtered inventories, once per resource type. A missing
// inventory is different from a successful lookup with no visible matches.
func (d Dependencies) panelAlertRules(ctx context.Context, rules []service.AlertRule) []panelAlertRule {
	wantedAgents := map[string]bool{}
	wantCertificates := false
	for _, rule := range rules {
		if !rule.Enabled || rule.FiringUnknown || len(rule.FiringTargets) == 0 {
			continue
		}
		switch rule.FiringTargetKind() {
		case "certificate":
			wantCertificates = true
		case "agent":
			for _, target := range rule.FiringTargets {
				wantedAgents[target.TargetKey] = true
			}
		}
	}
	inventories := map[string]map[string]alertFiringTarget{"agent": d.firingAgents(ctx, wantedAgents)}
	if wantCertificates {
		inventories["certificate"] = d.firingCertificates(ctx)
	}
	actor, _ := ctx.Value(actorContextKey{}).(authz.Actor)
	restricted := d.accessFilteringActive(ctx) && !actor.Has(authz.PermissionAll)
	rows := make([]panelAlertRule, len(rules))
	for i, rule := range rules {
		row := &rows[i]
		row.AlertRule = rule
		if restricted {
			// The global historical maximum may belong to a resolved,
			// hidden target or to a later delivery. It has no target key.
			row.LastTriggeredAt = ""
		}
		if rule.FiringUnknown {
			continue
		}
		count := rule.FiringCount
		row.FiringCount = &count
		if !rule.Enabled || count == 0 {
			continue
		}
		inventory := inventories[rule.FiringTargetKind()]
		if inventory == nil || len(rule.FiringTargets) != count {
			// Preserve a trusted aggregate for unscoped callers only.
			if restricted {
				row.FiringCount = nil
			}
			continue
		}
		var latest time.Time
		for _, target := range rule.FiringTargets {
			item, ok := inventory[target.TargetKey]
			if !ok {
				continue
			}
			if target.FiredAt != nil {
				item.FiredAt = target.FiredAt.UTC()
				if item.FiredAt.After(latest) {
					latest = item.FiredAt
				}
			}
			item.LastEvaluatedAt = target.LastEvaluatedAt.UTC()
			row.FiringTargets = append(row.FiringTargets, item)
		}
		if restricted && len(row.FiringTargets) != count {
			count = len(row.FiringTargets)
		} else if restricted && !latest.IsZero() {
			row.LastTriggeredAt = latest.Format(time.RFC3339)
		}
	}
	return rows
}

func (d Dependencies) firingAgents(ctx context.Context, wanted map[string]bool) map[string]alertFiringTarget {
	if len(wanted) == 0 || d.AgentService == nil {
		return nil
	}
	agents, err := d.AgentService.List(ctx)
	if err != nil {
		return nil
	}
	agents, err = d.filterAgents(ctx, agents)
	if err != nil {
		return nil
	}
	usage := d.serviceUsage(ctx)
	targets := make(map[string]alertFiringTarget, len(wanted))
	for _, agent := range agents {
		if agent.ID == "" || !wanted[agent.ID] {
			continue
		}
		target := alertFiringTarget{TargetID: agent.ID, AgentName: agent.Name}
		if usage != nil {
			target.AffectedServices, _ = usage.AgentReferences(agent.ID)
		}
		targets[agent.ID] = target
	}
	return targets
}

func (d Dependencies) firingCertificates(ctx context.Context) map[string]alertFiringTarget {
	if d.CertificateService == nil {
		return nil
	}
	certs, err := d.CertificateService.List(ctx, "")
	if err != nil {
		return nil
	}
	certs, err = d.filterCertificates(ctx, "", certs)
	if err != nil {
		return nil
	}
	targets := make(map[string]alertFiringTarget, len(certs))
	for _, cert := range certs {
		id := strconv.Itoa(cert.ID)
		targets[id] = alertFiringTarget{TargetID: id, CertificateDomain: cert.Domain, AffectedServices: cert.UsedByServices}
	}
	return targets
}
