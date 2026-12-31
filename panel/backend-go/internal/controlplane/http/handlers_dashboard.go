package http

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

const attentionCertExpiryWindow = 30 * 24 * time.Hour

type attentionAgentGroup struct {
	Count    int      `json:"count"`
	AgentIDs []string `json:"agent_ids"`
	// AffectedServices lists the services running on the group's agents.
	AffectedServices []service.ServiceReference `json:"affected_services"`
}

type attentionCertItem struct {
	ID       int    `json:"id"`
	Domain   string `json:"domain"`
	NotAfter string `json:"not_after"`
	// AffectedServices lists the services whose HTTPS host the certificate
	// covers.
	AffectedServices []service.ServiceReference `json:"affected_services"`
}

// attentionServiceSummary is the service view of the home page: totals by
// kind and status and exact, independently actionable groups.
type attentionServiceSummary struct {
	Total     int                        `json:"total"`
	Web       int                        `json:"web"`
	Port      int                        `json:"port"`
	ByStatus  map[string]int             `json:"by_status"`
	Impaired  []service.ServiceReference `json:"impaired"`
	Blocked   []service.ServiceReference `json:"blocked"`
	Attention []service.ServiceReference `json:"attention"`
}

type attentionCertGroup struct {
	Count int                 `json:"count"`
	Items []attentionCertItem `json:"items"`
}

// Use the destination page's status filter so every counted node is reachable.
func dashboardAgentAttention(agents []service.AgentSummary) (attentionAgentGroup, attentionAgentGroup) {
	offline := attentionAgentGroup{AgentIDs: []string{}, AffectedServices: []service.ServiceReference{}}
	syncFailed := attentionAgentGroup{AgentIDs: []string{}, AffectedServices: []service.ServiceReference{}}
	for _, agent := range agents {
		switch service.AgentListStatus(agent) {
		case service.AgentListStatusOffline:
			offline.AgentIDs = append(offline.AgentIDs, agent.ID)
		case service.AgentListStatusFailed:
			syncFailed.AgentIDs = append(syncFailed.AgentIDs, agent.ID)
		}
	}
	offline.Count = len(offline.AgentIDs)
	syncFailed.Count = len(syncFailed.AgentIDs)
	return offline, syncFailed
}

func (d Dependencies) handleDashboardAttention(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	agents, err := d.AgentService.List(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorPayload("failed to list agents"))
		return
	}
	agents, err = d.filterAgents(r.Context(), agents)
	if err != nil {
		writeAccessError(w, err)
		return
	}
	if d.accessFilteringActive(r.Context()) {
		agentIDs := make([]string, 0, len(agents))
		for _, agent := range agents {
			agentIDs = append(agentIDs, agent.ID)
		}
		r = r.WithContext(service.WithVisibleTrafficAgents(r.Context(), agentIDs))
	}

	offline, syncFailed := dashboardAgentAttention(agents)

	blocked := attentionAgentGroup{AgentIDs: []string{}, AffectedServices: []service.ServiceReference{}}
	if d.Config.TrafficStatsEnabled {
		if fastBlocked, ok := d.TrafficService.(interface {
			BlockedAgentIDs(context.Context) ([]string, error)
		}); ok {
			blockedIDs, err := fastBlocked.BlockedAgentIDs(r.Context())
			if err != nil {
				status, payload := mapServiceError(err)
				writeJSON(w, status, payload)
				return
			}
			blocked.AgentIDs = append(blocked.AgentIDs, blockedIDs...)
		} else {
			agentNames := make(map[string]string, len(agents))
			for _, a := range agents {
				agentNames[a.ID] = a.Name
			}
			overview, err := d.TrafficService.Overview(r.Context(), "", "day", agentNames)
			if err != nil {
				status, payload := mapServiceError(err)
				writeJSON(w, status, payload)
				return
			}
			for _, agent := range overview.Agents {
				if agent.Blocked {
					blocked.AgentIDs = append(blocked.AgentIDs, agent.AgentID)
				}
			}
		}
	}
	blocked.Count = len(blocked.AgentIDs)

	certs, err := d.CertificateService.List(r.Context(), "")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorPayload("failed to list certificates"))
		return
	}
	certs, err = d.filterCertificates(r.Context(), "", certs)
	if err != nil {
		writeAccessError(w, err)
		return
	}
	now := time.Now()
	threshold := now.Add(attentionCertExpiryWindow)
	expiring := attentionCertGroup{Items: []attentionCertItem{}}
	for _, cert := range certs {
		if attentionCertificateExpiresSoon(cert, now, threshold) {
			expiring.Items = append(expiring.Items, attentionCertItem{
				ID:               cert.ID,
				Domain:           cert.Domain,
				NotAfter:         cert.NotAfter,
				AffectedServices: []service.ServiceReference{},
			})
		}
	}
	expiring.Count = len(expiring.Items)

	services, err := d.dashboardServices(r.Context())
	if err != nil {
		writeServiceError(w, err)
		return
	}
	summary := attentionServiceSummary{
		ByStatus: map[string]int{}, Attention: []service.ServiceReference{},
		Impaired: []service.ServiceReference{}, Blocked: []service.ServiceReference{},
	}
	for _, view := range services {
		summary.Total++
		switch view.Kind {
		case storage.ServiceKindWeb:
			summary.Web++
		case storage.ServiceKindPort:
			summary.Port++
		}
		summary.ByStatus[view.Status]++
		if service.ServiceNeedsAttention(view) {
			ref := dashboardServiceReference(view)
			summary.Attention = append(summary.Attention, ref)
			if service.ServiceStatusIsImpaired(view.Status) {
				summary.Impaired = append(summary.Impaired, ref)
			} else if view.Status == service.ServiceStatusBlocked {
				summary.Blocked = append(summary.Blocked, ref)
			}
		}
	}
	offline.AffectedServices = dashboardServicesOnAgents(services, offline.AgentIDs)
	blocked.AffectedServices = dashboardServicesOnAgents(services, blocked.AgentIDs)
	syncFailed.AffectedServices = dashboardServicesOnAgents(services, syncFailed.AgentIDs)
	visibleByID := make(map[int]struct{}, len(services))
	for _, view := range services {
		visibleByID[view.ID] = struct{}{}
	}
	usedBy := make(map[int][]service.ServiceReference, len(certs))
	for _, cert := range certs {
		usedBy[cert.ID] = cert.UsedByServices
	}
	for index := range expiring.Items {
		for _, ref := range usedBy[expiring.Items[index].ID] {
			if _, visible := visibleByID[ref.ID]; visible {
				expiring.Items[index].AffectedServices = append(expiring.Items[index].AffectedServices, ref)
			}
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":             true,
		"offline":        offline,
		"blocked":        blocked,
		"expiring_certs": expiring,
		"sync_failed":    syncFailed,
		"certs_total":    len(certs),
		"services":       summary,
	})
}

// dashboardServices lists the services the caller may see; nil without a
// service center.
func (d Dependencies) dashboardServices(ctx context.Context) ([]service.ServiceView, error) {
	if d.ServiceService == nil {
		return nil, nil
	}
	page, err := d.ServiceService.ListPage(ctx, service.ServiceListQuery{Page: 1})
	if err != nil {
		return nil, err
	}
	if !d.accessFilteringActive(ctx) {
		return page.Items, nil
	}
	serviceVisible, err := d.serviceViewAccess(ctx)
	if err != nil {
		return nil, err
	}
	visible := make([]service.ServiceView, 0, len(page.Items))
	for _, view := range page.Items {
		ok, err := serviceVisible(view)
		if err != nil {
			return nil, err
		}
		if ok {
			visible = append(visible, view)
		}
	}
	return visible, nil
}

func dashboardServiceReference(view service.ServiceView) service.ServiceReference {
	return service.ServiceReference{ID: view.ID, Name: strings.TrimSpace(view.Name), Kind: view.Kind, EntryAgentID: strings.TrimSpace(view.EntryAgentID)}
}

// dashboardServicesOnAgents matches the full via_agent_id scope. Several
// agents or roles in this group may reference the same service.
func dashboardServicesOnAgents(services []service.ServiceView, agentIDs []string) []service.ServiceReference {
	refs := []service.ServiceReference{}
	if len(agentIDs) == 0 {
		return refs
	}
	agents := make(map[string]struct{}, len(agentIDs))
	for _, agentID := range agentIDs {
		agents[agentID] = struct{}{}
	}
	for _, view := range services {
		for _, agentID := range service.ServiceAgentIDs(view) {
			if _, ok := agents[agentID]; ok {
				refs = append(refs, dashboardServiceReference(view))
				break
			}
		}
	}
	return refs
}

func attentionCertificateExpiresSoon(cert service.ManagedCertificate, now, defaultThreshold time.Time) bool {
	if cert.NotAfter == "" {
		return false
	}
	notAfter, err := time.Parse(time.RFC3339, cert.NotAfter)
	if err != nil || !notAfter.After(now) {
		return false
	}
	threshold := defaultThreshold
	// Let's Encrypt's short-lived IP profile produces certificates whose total
	// lifetime is far below the normal 30-day warning window. Match the Agent's
	// renewal policy for these automatically managed certificates so a freshly
	// issued IP certificate is not permanently reported as about to expire.
	if cert.Scope == "ip" && cert.CertificateType == "acme" && cert.IssuerMode == "local_http01" {
		issuedAt, parseErr := time.Parse(time.RFC3339Nano, cert.LastIssueAt)
		if parseErr == nil && issuedAt.Before(notAfter) {
			lifetime := notAfter.Sub(issuedAt)
			if scaled := lifetime / 3; scaled > 0 && scaled < attentionCertExpiryWindow {
				threshold = now.Add(scaled)
			}
		}
	}
	return !notAfter.After(threshold)
}
