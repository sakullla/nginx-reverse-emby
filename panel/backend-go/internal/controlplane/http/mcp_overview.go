package http

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	m "github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/mcpserver"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
)

// Never return a revision's raw errors, generation details or unrelated
// resource references. A missing revision is different from a successful one.
func (b *mcpBackend) nodeDetails(ctx context.Context, agent service.AgentSummary, row map[string]any) m.Result {
	result := m.Result{Status: service.AgentListStatus(agent), Summary: "Node state and latest desired revision.", Data: row}
	if agent.DesiredRevision <= 0 {
		return result
	}
	if b.d.RevisionService != nil {
		v, err := b.d.RevisionService.GetAgentRevisionStatus(ctx, agent.ID, int64(agent.DesiredRevision))
		if err == nil {
			row["progress"] = map[string]any{"status": v.ApplyStatus, "applied_revision": v.AppliedRevision, "last_known_good_revision": v.LastKnownGoodRevision, "attempt_count": v.AttemptCount, "retry_cycle": v.RetryCycle, "error_code": v.ErrorCode, "next_attempt_at": v.NextAttemptAt, "updated_at": v.UpdatedAt}
			return result
		}
	}
	row["unverified"] = true
	result.NextStep = "Revision history is unavailable. Check the node before retrying."
	return result
}

func muteResult(s service.AlertMuteState) m.Result {
	status := "active"
	summary := "Automatic notifications are enabled."
	if s.Active {
		status = "muted"
		summary = "Automatic notifications are temporarily muted globally."
	}
	return m.Result{Status: status, Summary: summary, Data: map[string]any{"muted": s.Active, "muted_until": s.MutedUntil, "remaining_seconds": s.RemainingSeconds, "updated_at": s.UpdatedAt}}
}

func certificateAttention(status, expiry string, retries int, now time.Time) string {
	days, ok := certificateDaysRemaining(expiry, now)
	switch {
	case ok && days < 0:
		return "expired"
	case status == "failed" || status == "error" || retries > 0:
		return "failed"
	case ok && days < 30:
		return "expiring"
	case !ok:
		return "unknown"
	default:
		return ""
	}
}

// AgentReports can contain historical targets and private issuance details.
// Inspect only current assignments and project a small set of safe fields.
func certificateNodes(cert service.ManagedCertificate, now time.Time, names agentLabels) []map[string]any {
	var nodes []map[string]any
	for _, id := range cert.TargetAgentIDs {
		r, found := cert.AgentReports[id]
		node := map[string]any{"agent_id": id, "agent_name": names[id], "status": "unknown", "unverified": !found}
		if found {
			node["status"], node["not_after"], node["last_issue_at"], node["retry_count"] = r.Status, r.NotAfter, r.LastIssueAt, r.RetryCount
			if days, ok := certificateDaysRemaining(r.NotAfter, now); ok {
				node["days_remaining"] = days
			}
			if r.NextRetryAtUnix > 0 {
				node["next_retry_at"] = time.Unix(r.NextRetryAtUnix, 0).UTC()
			}
		}
		nodes = append(nodes, node)
	}
	return nodes
}

// Derive attention items from the same scoped inputs as the individual read
// tools. A partial inventory must not be interpreted as a healthy installation.
func (b *mcpBackend) opsOverview(ctx context.Context, a authz.Actor, c m.Client, call m.Call) (m.Result, error) {
	services, byID, err := b.visibleServices(ctx, a, c)
	if err != nil {
		return m.Result{}, err
	}
	agents, _, err := b.visibleAgents(ctx, a, c, services)
	if err != nil {
		return m.Result{}, err
	}
	certs, _, err := b.visibleCertificates(ctx, a, c, byID)
	if err != nil {
		return m.Result{}, err
	}
	counts := map[string]int{"services": len(services), "nodes": len(agents), "certificates": len(certs)}
	issues := make([]map[string]any, 0)
	missing := []string{}
	if b.d.ServiceService == nil {
		missing = append(missing, "services")
	}
	if b.d.AgentService == nil {
		missing = append(missing, "nodes")
	}
	if b.d.CertificateService == nil {
		missing = append(missing, "certificates")
	}
	add := func(kind, key string, id any, status, tool, op string) {
		issues = append(issues, map[string]any{"kind": kind, key: id, "status": status, "next_tool": tool, "next_operation": op})
	}
	for _, v := range services {
		if service.ServiceNeedsAttention(v) {
			add("service", "service_id", v.ID, v.Status, "services", "get")
		} else if v.Status == service.ServiceStatusDisabled {
			counts["disabled"]++
		}
	}
	for _, v := range agents {
		state := service.AgentListStatus(v)
		if state == service.AgentListStatusPending {
			state = "sync_pending"
		}
		if state != service.AgentListStatusOnline {
			add("node", "agent_id", v.ID, state, "infrastructure", "node")
		}
	}
	now := time.Now().UTC()
	for _, v := range certs {
		if !v.Enabled {
			continue
		}
		if v.IssuerMode == "local_http01" && len(v.TargetAgentIDs) > 1 {
			for _, id := range v.TargetAgentIDs {
				r := v.AgentReports[id]
				if state := certificateAttention(r.Status, r.NotAfter, r.RetryCount, now); state != "" {
					issues = append(issues, map[string]any{"kind": "certificate", "certificate_id": v.ID, "agent_id": id, "status": state, "next_tool": "infrastructure", "next_operation": "certificate"})
				}
			}
			continue
		}
		if state := certificateAttention(v.Status, v.NotAfter, v.RetryCount, now); state != "" {
			add("certificate", "certificate_id", v.ID, state, "infrastructure", "certificate")
		}
	}
	data := map[string]any{"counts": counts}
	if c.ResourceScope == m.ResourceScopeAll {
		if b.d.AlertService == nil {
			missing = append(missing, "alerts")
		} else {
			channels, err := b.d.AlertService.ListChannels(ctx)
			if err != nil {
				missing = append(missing, "channels")
			} else {
				counts["channels"] = len(channels)
				for _, ch := range channels {
					if ch.Enabled && alertChannelDeliveryHealth(ch.LastDelivery) == "degraded" {
						add("channel", "channel_id", ch.ID, "failed", "notifications", "channels")
					}
				}
			}
			state, err := b.d.AlertService.GetMute(ctx)
			if err != nil {
				missing = append(missing, "mute")
			} else {
				data["muted"] = state.Active
				if state.Active {
					data["muted_until"] = state.MutedUntil
				}
			}
		}
		if b.d.TelegramBotService == nil {
			missing = append(missing, "bots")
		} else {
			bots, _, err := b.d.TelegramBotService.ListBots(ctx)
			if err != nil {
				missing = append(missing, "bots")
			} else {
				counts["bots"] = len(bots)
				for _, bot := range bots {
					if bot.Enabled && bot.Runtime.State != "running" && bot.Runtime.State != "webhook_ready" {
						add("telegram", "bot_id", bot.ID, bot.Runtime.State, "notifications", "bots")
					}
				}
			}
		}
	}
	// Prefer failed or unavailable resources over routine expiry and syncing.
	priority := func(item map[string]any) int {
		switch item["status"] {
		case "expiring", "sync_pending":
			return 1
		}
		return 0
	}
	slices.SortStableFunc(issues, func(a, b map[string]any) int { return priority(a) - priority(b) })
	total := len(issues)
	start := min(total, (call.Page-1)*call.PageSize)
	end := min(total, start+call.PageSize)
	names := labelsOf(agents)
	for _, row := range issues[start:end] {
		if id, ok := row["agent_id"].(string); ok {
			row["agent_name"] = names[id]
		}
	}
	data["items"] = issues[start:end]
	data["page"], data["page_size"], data["total"], data["has_more"] = call.Page, call.PageSize, total, end < total
	data["missing"] = missing
	status := "ok"
	next := "Monitor for new issues."
	if total > 0 {
		status = "attention"
		next = "Inspect each target via next_tool. After remediation check the target again."
	}
	if len(missing) > 0 {
		status = "incomplete"
		next = "Some sources are unavailable. Check missing sources before drawing conclusions."
	}
	return m.Result{Status: status, Summary: fmt.Sprintf("%d visible services, %d nodes, %d public certificates. %d items need review.", len(services), len(agents), len(certs), total), NextStep: next, Data: data}, nil
}
