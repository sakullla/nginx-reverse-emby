package service

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

// A planned dependency and the certificate chosen by an applied node can
// differ. Keep both in the impact set, along with unresolved alternatives.
type entryCertificateSelection struct {
	planned  int
	selected int
	possible []int
}

// The embedded agent's optional settings row does not track runtime
// progress. Read the same applied revision used by localSummaryFromRows,
// once per inventory. An unavailable runtime leaves its revision unknown.
func certificateAgentRevisions(ctx context.Context, store any, localID string, rows []storage.AgentRow) map[string]int {
	revisions := make(map[string]int, len(rows))
	for _, row := range rows {
		revisions[row.ID] = row.CurrentRevision
	}
	if localID != "" {
		delete(revisions, localID)
		if local, ok := store.(interface {
			LoadLocalAgentState(context.Context) (storage.LocalAgentStateRow, error)
		}); ok {
			if state, err := local.LoadLocalAgentState(ctx); err == nil {
				revisions[localID] = state.CurrentRevision
			}
		}
	}
	return revisions
}

// Both alert paths can operate without the certificate service. Reconstruct
// the same candidate set from the batch inventories available to the store.
func alertServiceCertificates(ctx context.Context, store alertCertificateRowLister, services []storage.Service) []ManagedCertificate {
	rows, err := store.ListManagedCertificates(ctx)
	if err != nil {
		return nil
	}
	index := newCertificateHostIndex(rows)
	var agents []storage.AgentRow
	if inventory, ok := store.(certificateReferenceStore); ok {
		agents, _ = inventory.ListAgents(ctx)
		if index.needsRelayTargets {
			if listeners, err := inventory.ListRelayListeners(ctx, ""); err == nil {
				index.addRelayTargets(services, listeners)
			}
		}
	}
	var localID string
	if local, ok := store.(interface{ LocalAgentID() string }); ok {
		localID = local.LocalAgentID()
	}
	for i, refs := range index.serviceReferences(services, certificateAgentRevisions(ctx, store, localID, agents)) {
		index.certs[i].UsedByServices = refs
	}
	return index.certs
}

// A relay listener can bring a certificate into the same snapshot as an
// HTTPS entry even if the certificate is not explicitly assigned there.
func (index *certificateHostIndex) addRelayTargets(services []storage.Service, listeners []storage.RelayListenerRow) {
	if !index.needsRelayTargets || len(listeners) == 0 {
		return
	}
	byListener := map[int][]int{}
	index.relayTargets = map[string]map[int]bool{}
	add := func(agent string, ids []int) {
		if len(ids) == 0 {
			return
		}
		if index.relayTargets[agent] == nil {
			index.relayTargets[agent] = map[int]bool{}
		}
		for _, id := range ids {
			index.relayTargets[agent][id] = true
		}
	}
	for _, row := range listeners {
		if !relayListenerRowSupported(row) {
			continue
		}
		ids := parseIntArray(row.TrustedCACertificateIDs)
		if row.CertificateID != nil {
			ids = append(ids, *row.CertificateID)
		}
		byListener[row.ID] = ids
		add(row.AgentID, ids)
	}
	for _, svc := range services {
		for _, entry := range serviceRuntimeConfigs(svc) {
			if entry.Enabled {
				for _, id := range serviceListenerIDs(entry) {
					add(entry.EntryAgentID, byListener[id])
				}
			}
		}
	}
}

// This follows go-agent's lookupServerCertificateByHost. Explicit
// assignment matters to planning and distribution, not host preference.
// Equal runtime ranks have no stable winner (the agent iterates a map).
func compareRuntimeCertificates(a, b ManagedCertificate, host string) int {
	exactA, exactB := isExactManagedCertificateMatch(a.Domain, host), isExactManagedCertificateMatch(b.Domain, host)
	if exactA != exactB {
		if exactA {
			return -1
		}
		return 1
	}
	if c := cmp.Compare(len(normalizeCertificateHost(b.Domain)), len(normalizeCertificateHost(a.Domain))); c != 0 {
		return c
	}
	return cmp.Compare(b.Revision, a.Revision)
}

func (index *certificateHostIndex) selectEntry(entry storage.Service, host string, currentRevision int) entryCertificateSelection {
	scope := "domain"
	if serviceHostIsIP(host) {
		scope = "ip"
	}
	agentID := strings.TrimSpace(entry.EntryAgentID)
	matches := index.matchingPositions(host, scope)
	candidates := matches[:0]
	for _, pos := range matches {
		cert := index.certs[pos]
		// The snapshot's implicit host audience only covers enabled HTTPS
		// domain entries. Mixed and IP policies need an independent target.
		byHost := scope != "ip" && strings.EqualFold(defaultString(cert.Usage, "https"), "https")
		if byHost || containsString(cert.TargetAgentIDs, agentID) || index.relayTargets[agentID][cert.ID] {
			candidates = append(candidates, pos)
		}
	}
	choice := entryCertificateSelection{planned: index.bestPosition(agentID, candidates), selected: -1}
	if !entry.Enabled {
		return choice
	}
	slices.SortStableFunc(candidates, func(i, j int) int {
		return compareRuntimeCertificates(index.certs[i], index.certs[j], host)
	})

	// A policy may be waiting for DNS material or for the node to apply
	// the new revision. Do not lose the older working fallback in this case.
	for first := 0; first < len(candidates); {
		last := first + 1
		for last < len(candidates) && compareRuntimeCertificates(index.certs[candidates[first]], index.certs[candidates[last]], host) == 0 {
			last++
		}
		group := candidates[first:last]
		choice.possible = candidates[:last]
		available := false
		for _, pos := range group {
			cert := index.certs[pos]
			report, reported := cert.AgentReports[agentID]
			// Without a known revision, control-plane material alone cannot
			// establish that this policy has displaced a working fallback.
			if cert.Revision > currentRevision && (currentRevision > 0 || !reported || report.Status != "active") {
				// The same policy ID can still serve an earlier leaf while
				// a new issuance or its publication has not succeeded.
				if reported && len(candidates) == 1 && report.Status == "active" {
					choice.selected = pos
				}
				continue
			}
			if first == 0 && len(group) == 1 {
				choice.selected = pos // preserve a single pending or failed check
			}
			observed := overlayManagedCertificateForAgent(cert, agentID)
			if observed.Status == "active" || cert.IssuerMode == "master_cf_dns" && index.material[normalizeCertificateHost(cert.Domain)] {
				available = true
			}
		}
		if available {
			choice.selected = -1
			if len(group) == 1 {
				choice.selected = group[0]
			}
			break
		}
		first = last
	}
	return choice
}
