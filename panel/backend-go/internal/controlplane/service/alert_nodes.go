package service

import (
	"context"
	"maps"
	"regexp"
	"strings"
)

// NodeDisplayName keeps internal routing keys out of operator messages.
func NodeDisplayName(id, name string) string {
	name = strings.TrimSpace(name)
	if name != "" && !strings.EqualFold(name, strings.TrimSpace(id)) {
		return name
	}
	if id == "local" {
		return "本机节点"
	}
	return "未命名节点"
}

func nodeAlert(kind string) bool {
	return strings.HasPrefix(kind, "node.") || strings.HasPrefix(kind, "traffic.")
}

// Resolve at most once per page, and only for deliveries associated with nodes.
func (s *AlertService) alertAgentNames(ctx context.Context) func(string) string {
	var names map[string]string
	return func(id string) string {
		if names == nil {
			names = map[string]string{}
			if s.agents != nil {
				agents, err := s.agents.List(ctx)
				if err == nil {
					for _, agent := range agents {
						names[agent.ID] = NodeDisplayName(agent.ID, agent.Name)
					}
				}
			}
		}
		return names[id]
	}
}

// Only change node fields in known notification templates. A short node ID
// can also be part of a date, quota or unrelated text in the message.
func displayAlertAgent(title, summary, id, name string) (string, string) {
	if id == "" {
		return title, summary
	}
	name = NodeDisplayName(id, name)
	if title == id {
		title = name
	} else if head, ok := strings.CutSuffix(title, ": "+id); ok {
		title = head + "：" + name
	}
	if head, ok := strings.CutPrefix(summary, "节点 "+id+" "); ok {
		summary = "节点 " + name + " " + head
	}
	summary = strings.Replace(summary, " ("+id+") ", " ", 1)
	return title, summary
}

// Only the local HTTP-01 failure template carries the issuing node in
// its summary. The delivery target itself is the certificate.
func certificateAlertAgent(summary string) string {
	if text, ok := strings.CutPrefix(summary, "节点 "); ok {
		if id, _, ok := strings.Cut(text, " 上的公网 HTTP-01 证书 "); ok && strings.TrimSpace(id) == id {
			return id
		}
	}
	return ""
}

// Central ACME failures have no issuing node. Match the producer's template
// explicitly so a historical display name is never treated as an agent ID.
var centralCertificateFailure = regexp.MustCompile(`^证书 \S+ \(#([0-9]+)\) (?:签发|续签)失败：`)

// CertificateIssuer returns the original HTTP-01 agent, or an empty ID when
// no agent is involved. Restricted callers must reject unverifiable history.
func (d AlertDelivery) CertificateIssuer() (string, bool) {
	if d.EventType != AlertEventCertRenewalFailed {
		return "", true
	}
	if d.issuerAgentID != "" {
		return d.issuerAgentID, true
	}
	if id := certificateAlertAgent(d.Summary); id != "" {
		return id, true
	}
	match := centralCertificateFailure.FindStringSubmatch(d.Summary)
	return "", len(match) != 0 && match[1] == d.TargetID
}

func (event *AlertEvent) restoreIssuerSummary() {
	if event.issuerSummary != "" {
		event.Summary = event.issuerSummary
		event.issuerSummary = ""
	}
}

func certificateAlertSummary(summary, id, name string) string {
	if rest, ok := strings.CutPrefix(summary, "节点 "+id+" 上的公网 HTTP-01 证书 "); ok {
		return "签发节点 " + NodeDisplayName(id, name) + " · 公网 HTTP-01 证书 " + rest
	}
	return summary
}

func (s *AlertService) labelAlertEvent(ctx context.Context, event AlertEvent) AlertEvent {
	id := ""
	if nodeAlert(event.EventType) {
		id = event.TargetID
	} else if event.EventType == AlertEventCertRenewalFailed {
		id, _ = event.Details["agent_id"].(string)
		if id == "" {
			id = certificateAlertAgent(event.Summary)
		}
	} else if event.EventType == AlertEventBackendUnhealthy || event.EventType == AlertEventBackendRecovered {
		id, _ = event.Details["agent_id"].(string)
	}
	if id == "" {
		return event
	}
	name, _ := event.Details["agent_name"].(string)
	if name == "" || name == id {
		name = s.alertAgentNames(ctx)(id)
	}
	if name != "" {
		event.Details = maps.Clone(event.Details)
		if event.Details == nil {
			event.Details = map[string]any{}
		}
		event.Details["agent_name"] = name
	}
	if nodeAlert(event.EventType) {
		event.Title, event.Summary = displayAlertAgent(event.Title, event.Summary, id, name)
	} else if event.EventType == AlertEventCertRenewalFailed {
		if certificateAlertAgent(event.Summary) == id {
			event.issuerSummary = event.Summary
		}
		event.Summary = certificateAlertSummary(event.Summary, id, name)
	}
	return event
}
