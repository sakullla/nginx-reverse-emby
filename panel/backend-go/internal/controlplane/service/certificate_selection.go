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
	planned   int
	selected  int
	ambiguous bool
	possible  []int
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
func compareRuntimeCertificateHosts(a, b ManagedCertificate, host string) int {
	exactA, exactB := isExactManagedCertificateMatch(a.Domain, host), isExactManagedCertificateMatch(b.Domain, host)
	if exactA != exactB {
		if exactA {
			return -1
		}
		return 1
	}
	return cmp.Compare(len(normalizeCertificateHost(b.Domain)), len(normalizeCertificateHost(a.Domain)))
}

// Older control planes could copy one heartbeat to every policy for its
// domain. An unbound copy cannot prove that a newer policy was installed.
type legacyCertificateInstallation struct {
	domain string
	report ManagedCertificateAgentReport
}

func legacyInstallation(cert ManagedCertificate, agentID string) legacyCertificateInstallation {
	report := cert.AgentReports[agentID]
	report.identity = certificateReportIdentity{}
	if report.MaterialHash != "" {
		// The applied policy can receive another heartbeat after upgrade.
		report.UpdatedAt = ""
	}
	return legacyCertificateInstallation{normalizeCertificateReportHost(cert.Domain), report}
}

func (index *certificateHostIndex) appliedInstallations(candidates []int, agentID string, revision int) map[legacyCertificateInstallation]bool {
	applied := map[legacyCertificateInstallation]bool{}
	for _, pos := range candidates {
		cert := index.certs[pos]
		if cert.Revision <= revision && cert.AgentReports[agentID].Status == "active" {
			applied[legacyInstallation(cert, agentID)] = true
		}
	}
	return applied
}

func (installed legacyCertificateInstallation) matchesPolicy(cert ManagedCertificate, material bool) bool {
	if cert.IssuerMode != "master_cf_dns" {
		return true
	}
	// A rename used to retain the old ACME and agent metadata while the
	// store detached the old generation. Do not let it hide a wildcard.
	reported := normalizeCertificateReportHost(installed.report.ACMEInfo.MainDomain)
	issued := normalizeCertificateReportHost(cert.ACMEInfo.MainDomain)
	if reported != "" && reported != installed.domain || issued != "" && issued != installed.domain {
		return false
	}
	return cert.Status != "issuing" || material || reported != "" || issued != ""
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
		a, b := index.certs[i], index.certs[j]
		if rank := compareRuntimeCertificateHosts(a, b, host); rank != 0 {
			return rank
		}
		return cmp.Compare(b.Revision, a.Revision)
	})

	// The agent ranks installed leaves, not pending policy revisions. An
	// active report proves an older leaf is installed, but does not include
	// its revision. It still beats a wildcard when its domain is exact.
	winner := -1
	var applied map[legacyCertificateInstallation]bool
	for i, pos := range candidates {
		cert := index.certs[pos]
		if winner >= 0 {
			best := index.certs[winner]
			if compareRuntimeCertificateHosts(best, cert, host) != 0 ||
				best.Revision <= currentRevision && best.Revision > cert.Revision {
				break
			}
		}
		choice.possible = candidates[:i+1]
		material := cert.IssuerMode == "master_cf_dns" && index.material[normalizeCertificateHost(cert.Domain)]
		report := cert.AgentReports[agentID]
		if cert.Revision > currentRevision && report.Status != "active" {
			continue
		}
		if report.Status == "active" && report.identity.ID == 0 {
			installed := legacyInstallation(cert, agentID)
			if !installed.matchesPolicy(cert, material) {
				continue
			}
			if cert.Revision > currentRevision {
				if applied == nil {
					applied = index.appliedInstallations(candidates, agentID, currentRevision)
				}
				if applied[installed] {
					continue
				}
			}
		}
		observed := overlayManagedCertificateForAgent(cert, agentID)
		if observed.Status != "active" && !material {
			// Only a unique top policy can supply a pending/failed
			// observation when none of the candidates has usable material.
			if i == 0 {
				choice.selected = pos
			} else if winner < 0 && choice.selected >= 0 {
				first := index.certs[choice.selected]
				if first.Revision == cert.Revision && compareRuntimeCertificateHosts(first, cert, host) == 0 {
					choice.selected = -1
				}
			}
			continue
		}
		if winner < 0 {
			winner = pos
			choice.selected = pos
		} else {
			// Equal ranks and unknown installed revisions cannot identify
			// a particular ID. Keep all plausible candidates in the impact set.
			choice.selected = -1
			choice.ambiguous = true
		}
	}
	return choice
}
