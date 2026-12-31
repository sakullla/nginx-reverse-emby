//go:build !integration

package service

import (
	"fmt"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func TestCertificateUsageIncludesAppliedHostWinnerAndPlannedDependency(t *testing.T) {
	if testing.Short() {
		t.Skip("real certificate material and agent snapshot")
	}
	ctx := t.Context()
	certs, store := newCertsListFixture(t)
	now := time.Now().UTC()
	const domain = "a.example" // Service 11 is enabled on edge-a.
	var rows []storage.ManagedCertificateRow
	for i, agent := range []string{"edge-a", "edge-b"} {
		rows = append(rows, storage.ManagedCertificateRow{
			ID: 1 + 3*i, Domain: domain, Scope: "domain", Usage: "https", IssuerMode: "master_cf_dns",
			TargetAgentIDs: fmt.Sprintf("[%q]", agent), Enabled: true, CertificateType: "acme", Revision: 3 + i, Status: "active",
		})
	}
	if err := store.SaveManagedCertificates(ctx, rows); err != nil {
		t.Fatal(err)
	}
	leaf, key, err := generateTestMasterCertificate(domain, now, 11)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SaveManagedCertificateMaterial(ctx, domain, storage.ManagedCertificateBundle{Domain: domain, CertPEM: string(leaf), KeyPEM: string(key)}); err != nil {
		t.Fatal(err)
	}
	snapshot, err := store.LoadAgentSnapshot(ctx, "edge-a", storage.AgentSnapshotInput{})
	if err != nil || len(snapshot.Certificates) != 2 || len(snapshot.CertificatePolicies) != 2 {
		t.Fatalf("agent snapshot has %d bundles, %d policies, %v", len(snapshot.Certificates), len(snapshot.CertificatePolicies), err)
	}
	for i, row := range rows {
		bundle, policy := snapshot.Certificates[i], snapshot.CertificatePolicies[i]
		if bundle.ID != row.ID || policy.ID != row.ID || bundle.Revision != int64(row.Revision) || policy.Revision != bundle.Revision || bundle.CertPEM != string(leaf) || bundle.KeyPEM != string(key) {
			t.Fatalf("snapshot lost policy or material for certificate %d", row.ID)
		}
	}
	agent, _, err := store.GetAgent(ctx, "edge-a")
	if err != nil {
		t.Fatal(err)
	}
	agent.CurrentRevision, agent.LastApplyRevision, agent.LastApplyStatus = int(snapshot.Revision), int(snapshot.Revision), "success"
	agent.LastSeenAt = now.Format(time.RFC3339)
	agent.CapabilitiesJSON = `["service_snapshot_v2","cert_install"]`
	if err := store.SaveAgent(ctx, agent); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{LocalAgentID: "local", EnableLocalAgent: true}
	center := NewServiceService(cfg, ServiceServiceDeps{Store: store, Agents: NewAgentService(cfg, store), Certs: certs})
	view, err := center.Get(ctx, 11)
	if err != nil || view.Certificate == nil || view.Certificate.CertificateID != 4 || view.Certificate.State != "ready" {
		t.Errorf("applied host choice = %+v, %v", view.Certificate, err)
	}
	planned, err := (ruleCertificatePlanner{store: store}).PlanCertificate(ctx, "edge-a", "https://"+domain)
	if err != nil || planned.CertificateID != 1 {
		t.Errorf("planned choice = %+v, %v", planned, err)
	}
	used := true
	page, meta, err := certs.ListPage(ctx, ListQuery{Referenced: &used, PageSize: 1, Q: "#id=4"})
	if err != nil || len(page) != 1 || page[0].ID != 4 || meta.Total != 1 || len(page[0].UsedByServices) != 1 || page[0].UsedByServices[0].ID != 11 {
		t.Errorf("applied certificate absent from usage: page=%+v meta=%+v err=%v", page, meta, err)
	}
	q := ListQuery{Referenced: &used, CertificateReferenceVisible: func(kind, agent string, id int) (bool, error) { return id != 11, nil }}
	if hidden, err := certs.ListFiltered(ctx, q); err != nil || len(hidden) != 0 {
		t.Errorf("hidden service leaked into usage: %+v %v", hidden, err)
	}
	c := &ruleScopeContext{svc: &AlertService{store: store}}
	for _, row := range rows {
		if !c.matchesCertificate(ctx, AlertRuleScope{Mode: AlertRuleScopeServices, ServiceIDs: []int{11}}, managedCertificateFromRow(row)) {
			t.Errorf("certificate %d omitted from alert impact", row.ID)
		}
	}
}

func TestCertificateHeartbeatIdentityDuringCutover(t *testing.T) {
	if testing.Short() {
		t.Skip("real certificate update, SQLite heartbeat and service snapshot")
	}
	for _, tc := range []struct {
		name, installedDomain, nextDomain string
		installedID                       int
		expired                           bool
	}{
		{"renamed certificate", "*.example.com", "old.example.net", 3, true},
		{"distinct IDs sharing a domain", "media.example.com", "media.example.com", 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := WithSystemMutationPrincipal(t.Context(), "system:test")
			certs, store := newCertsListFixture(t)
			agents := NewAgentService(certs.cfg, store)
			now := time.Now().UTC()
			host := "media.example.com"
			entry := storage.Service{ID: 11, Name: "media", Kind: storage.ServiceKindWeb, Enabled: true, EntryAgentID: "edge-a", Revision: 3,
				Entry: storage.ServiceEntryPoint{FrontendURL: "https://" + host}, Routing: storage.ServiceRouting{PathMode: storage.ServicePathDirect},
				Backends: []storage.ServiceBackend{{URL: "http://127.0.0.1:8096"}}}
			previous := entry
			previous.EntryAgentID, previous.Entry.FrontendURL = "edge-b", "http://old.example.org"
			entry.State.Cutover = &storage.ServiceCutover{Mode: storage.ServiceCutoverParallel, Phase: storage.ServiceCutoverPhaseWaiting,
				Previous: &storage.ServiceCutoverEntry{Config: previous, Revision: 3}, RequiredRevision: map[string]int{"edge-a": 3}}
			if err := store.SaveServices(ctx, []storage.Service{entry}); err != nil {
				t.Fatal(err)
			}
			until, wantState := now.Add(24*time.Hour).Format(time.RFC3339), "ready"
			if tc.expired {
				until, wantState = now.Add(-time.Hour).Format(time.RFC3339), "error"
			}
			installed := ManagedCertificate{ID: tc.installedID, Domain: tc.installedDomain, Enabled: true, Scope: "domain", Usage: "https",
				TargetAgentIDs: []string{"edge-a"}, IssuerMode: "master_cf_dns", CertificateType: "acme", Status: "active", Revision: 3}
			next := installed
			next.ID, next.Domain, next.Revision = 4, tc.nextDomain, 4
			request := HeartbeatRequest{AgentID: "edge-a", CurrentRevision: 3, LastApplyRevision: 3, LastApplyStatus: "success",
				Capabilities: []string{"service_snapshot_v2", "cert_install", managedCertificateReportsCapability},
				ManagedCertificateReports: []ManagedCertificateHeartbeatReport{
					{ID: installed.ID, Domain: installed.Domain, Status: "active", NotAfter: until, MaterialHash: "installed"},
				}}
			if next.Domain != host {
				next.Revision = 3
				next.NotAfter = now.Add(72 * time.Hour).Format(time.RFC3339)
				request.ManagedCertificateReports = append(request.ManagedCertificateReports,
					ManagedCertificateHeartbeatReport{ID: next.ID, Domain: next.Domain, Status: "active", NotAfter: next.NotAfter, MaterialHash: "old"})
			}
			if err := store.SaveManagedCertificates(ctx, []storage.ManagedCertificateRow{managedCertificateToRow(installed), managedCertificateToRow(next)}); err != nil {
				t.Fatal(err)
			}
			heartbeat := func() {
				t.Helper()
				if _, err := agents.Heartbeat(ctx, request, "edge-a-token"); err != nil {
					t.Fatal(err)
				}
			}
			heartbeat()
			if next.Domain != host {
				certs.renewalIssuer = &masterCFDNSManagedCertificateIssuer{}
				updated, err := certs.Update(ctx, "", next.ID, ManagedCertificateInput{Domain: &host})
				if err != nil || updated.Status != "issuing" || updated.Revision <= 3 {
					t.Fatalf("rename did not schedule a new revision: %+v %v", updated, err)
				}
				if len(updated.AgentReports) != 0 || updated.NotAfter != "" {
					t.Errorf("rename retained old installation: %+v", updated)
				}
				heartbeat() // Delayed report for the old domain.
			}
			rows, err := store.ListManagedCertificates(ctx)
			if err != nil || len(rows) != 2 || len(managedCertificateFromRow(rows[1]).AgentReports) != 0 {
				t.Errorf("misattributed heartbeat: %+v %v", rows, err)
			}
			center := NewServiceService(certs.cfg, ServiceServiceDeps{Store: store, Agents: agents, Certs: certs})
			view, err := center.Get(ctx, entry.ID)
			if err != nil || view.Certificate == nil || view.Certificate.CertificateID != installed.ID || view.Certificate.NotAfter != until ||
				view.Certificate.State != wantState || view.Cutover == nil || view.Cutover.NewEntryReady == tc.expired {
				t.Errorf("incorrect installation or cutover: %+v %+v %v", view.Certificate, view.Cutover, err)
			}
			used := true
			page, meta, err := certs.ListPage(ctx, ListQuery{Q: fmt.Sprintf("#id=%d", installed.ID), Referenced: &used})
			if err != nil || meta.Total != 1 || len(page) != 1 || len(page[0].UsedByServices) != 1 || page[0].UsedByServices[0].ID != entry.ID {
				t.Errorf("installed certificate missing from references: %+v %v", page, err)
			}
			deliveries := []AlertDelivery{{EventType: AlertEventCertExpiring, TargetID: fmt.Sprint(installed.ID)}}
			(&AlertService{store: store}).attachAffectedServices(ctx, deliveries)
			if refs := deliveries[0].AffectedServices; len(refs) != 1 || refs[0].ID != entry.ID {
				t.Errorf("missing alert impact: %+v", refs)
			}
		})
	}
}

func TestCertificateSelectionBeforeReportIdentityWasStored(t *testing.T) {
	const host = "media.example.com"
	entry := storage.Service{ID: 11, Enabled: true, Kind: storage.ServiceKindWeb, EntryAgentID: "edge-a", Entry: storage.ServiceEntryPoint{FrontendURL: "https://" + host}}
	now := time.Unix(12345, 0)
	for _, tc := range []struct {
		name, installedDomain, status, reportedDomain string
		fresh                                         bool
		wantID                                        int
	}{
		{"old domain during issuance", "*.example.com", "issuing", "", false, 3},
		{"old domain after failure", "*.example.com", "error", "old.example.net", false, 3},
		{"same domain renewal", "*.example.com", "issuing", host, false, 4},
		{"fresh exact heartbeat", "*.example.com", "issuing", "", true, 4},
		{"old repeated report", host, "active", "", false, 3},
		{"independent identical reports", host, "active", "", true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			report := ManagedCertificateAgentReport{Status: "active", MaterialHash: "installed", UpdatedAt: now.UTC().Format(time.RFC3339),
				ACMEInfo: ManagedCertificateACMEInfo{MainDomain: tc.reportedDomain}}
			next := ManagedCertificate{ID: 4, Domain: host, Enabled: true, IssuerMode: "master_cf_dns", Status: tc.status, Revision: 4,
				AgentReports: map[string]ManagedCertificateAgentReport{"edge-a": report}}
			installed := ManagedCertificate{ID: 3, Domain: tc.installedDomain, Enabled: true, IssuerMode: "master_cf_dns", Status: "active", Revision: 3,
				AgentReports: map[string]ManagedCertificateAgentReport{"edge-a": {Status: "active", MaterialHash: "installed", UpdatedAt: report.UpdatedAt}}}
			rows := []storage.ManagedCertificateRow{managedCertificateToRow(installed), managedCertificateToRow(next)}
			if tc.fresh {
				rows, _, _, _ = applyManagedCertificateHeartbeatReportsWithAlerts(rows, "edge-a", []ManagedCertificateHeartbeatReport{
					{ID: 3, Domain: installed.Domain, Status: "active", MaterialHash: "installed"},
					{ID: 4, Domain: next.Domain, Status: "active", MaterialHash: "installed"},
				}, now)
			}
			index := newCertificateHostIndex(rows)
			choice := index.selectEntry(entry, host, 3)
			gotID := 0
			if choice.selected >= 0 {
				gotID = index.certs[choice.selected].ID
			}
			refs := index.serviceReferences([]storage.Service{entry}, map[string]int{"edge-a": 3})
			if gotID != tc.wantID || choice.ambiguous != (tc.wantID == 0) || (len(refs[0]) == 1) != (tc.wantID != 4) {
				t.Errorf("selected %d (want %d), choice %+v, references %+v", gotID, tc.wantID, choice, refs)
			}
			// Applying another configuration revision cannot make a leaf for
			// the old domain serve the renamed host.
			if tc.installedDomain != host && tc.wantID == installed.ID {
				if after := index.selectEntry(entry, host, 5); after.selected != 0 {
					t.Errorf("later revision revived old domain: %+v", after)
				}
			}
		})
	}
}

func TestCertificateUsageTracksEmbeddedRuntimeRevision(t *testing.T) {
	if testing.Short() {
		t.Skip("real certificate material and local runtime state")
	}
	ctx := t.Context()
	certs, store := newCertsListFixture(t)
	const host = "media.example.com"
	svc := storage.Service{ID: 11, Name: "media", Kind: storage.ServiceKindWeb, Enabled: true, EntryAgentID: "local", Revision: 3,
		Entry: storage.ServiceEntryPoint{FrontendURL: "https://" + host}, Routing: storage.ServiceRouting{PathMode: storage.ServicePathDirect},
		Backends: []storage.ServiceBackend{{URL: "http://127.0.0.1:8096"}}}
	if err := store.SaveServices(ctx, []storage.Service{svc}); err != nil {
		t.Fatal(err)
	}
	var rows []storage.ManagedCertificateRow
	for i, domain := range []string{"*.example.com", host} {
		rows = append(rows, storage.ManagedCertificateRow{ID: 3 + i, Domain: domain, Enabled: true, Scope: "domain", IssuerMode: "master_cf_dns",
			TargetAgentIDs: `["local"]`, Usage: "https", CertificateType: "acme", Revision: 3 + i, Status: "active"})
	}
	if err := store.SaveManagedCertificates(ctx, rows); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{LocalAgentID: "local", EnableLocalAgent: true}
	for _, row := range rows {
		if row.ID == 4 {
			// An unsatisfied DNS policy is not sent to the agent. It must
			// still be actionable while the wildcard serves the HTTPS entry.
			rows[1].Status, rows[1].LastError = "error", "DNS credential rejected"
			if err := store.SaveManagedCertificates(ctx, rows); err != nil {
				t.Fatal(err)
			}
			if err := store.SaveLocalRuntimeState(ctx, "local", storage.RuntimeState{CurrentRevision: 3, LastApplyStatus: "success"}); err != nil {
				t.Fatal(err)
			}
			snapshot, err := store.LoadAgentSnapshot(ctx, "local", storage.AgentSnapshotInput{})
			if err != nil || len(snapshot.Certificates) != 1 || snapshot.Certificates[0].ID != 3 {
				t.Fatalf("unexpected distributed material count=%d err=%v", len(snapshot.Certificates), err)
			}
			center := NewServiceService(cfg, ServiceServiceDeps{Store: store, Agents: NewAgentService(cfg, store), Certs: certs})
			view, err := center.Get(ctx, svc.ID)
			check := findCheck(view, ServiceCheckCertificateIssuance, "local")
			if err != nil || view.Certificate == nil || view.Certificate.CertificateID != 3 || view.Certificate.State != "ready" ||
				check == nil || check.CertificateID != 4 || check.Message != rows[1].LastError || !ServiceNeedsAttention(view) || ServiceStatusIsImpaired(view.Status) {
				t.Fatalf("missing DNS failure or wrong installed certificate: %+v %+v %v", view.Certificate, view.Checks, err)
			}
			rows[1].Status, rows[1].LastError = "active", ""
			if err := store.SaveManagedCertificates(ctx, rows); err != nil {
				t.Fatal(err)
			}
		}
		leaf, key, err := generateTestMasterCertificate(row.Domain, time.Now().UTC(), 11)
		if err != nil {
			t.Fatal(err)
		}
		if err := store.SaveManagedCertificateMaterial(ctx, row.Domain, storage.ManagedCertificateBundle{Domain: row.Domain, CertPEM: string(leaf), KeyPEM: string(key)}); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ settings, current int }{{-1, 3}, {0, 3}, {4, 3}, {3, 4}, {4, 0}} {
		if tc.settings >= 0 {
			if err := store.SaveAgent(ctx, storage.AgentRow{ID: "local", Name: "embedded", CurrentRevision: tc.settings}); err != nil {
				t.Fatal(err)
			}
		}
		if err := store.SaveLocalRuntimeState(ctx, "local", storage.RuntimeState{CurrentRevision: int64(tc.current), LastApplyStatus: "success"}); err != nil {
			t.Fatal(err)
		}
		center := NewServiceService(cfg, ServiceServiceDeps{Store: store, Agents: NewAgentService(cfg, store), Certs: certs})
		view, err := center.Get(ctx, svc.ID)
		if err != nil || view.Certificate == nil || tc.current > 0 && view.Certificate.CertificateID != tc.current {
			t.Errorf("settings=%d runtime=%d, detail=%+v %v", tc.settings, tc.current, view.Certificate, err)
		}
		c := &ruleScopeContext{svc: &AlertService{store: store}}
		deliveries := []AlertDelivery{{EventType: AlertEventCertExpiring, TargetID: "3"}, {EventType: AlertEventCertExpiring, TargetID: "4"}}
		c.svc.attachAffectedServices(ctx, deliveries)
		for i, row := range rows {
			used := true
			page, meta, err := certs.ListPage(ctx, ListQuery{Q: fmt.Sprintf("#id=%d", row.ID), Referenced: &used})
			want := row.ID == 4 || tc.current != 4
			got := len(page) == 1 && len(page[0].UsedByServices) == 1 && page[0].UsedByServices[0].ID == svc.ID
			matched := c.matchesCertificate(ctx, AlertRuleScope{Mode: AlertRuleScopeServices, ServiceIDs: []int{svc.ID}}, managedCertificateFromRow(row))
			refs := deliveries[i].AffectedServices
			if err != nil || got != want || (meta.Total == 1) != want || matched != want || (len(refs) == 1 && refs[0].ID == svc.ID) != want {
				t.Errorf("settings=%d runtime=%d certificate=%d want=%v list=%v total=%d scope=%v deliveries=%v err=%v", tc.settings, tc.current, row.ID, want, got, meta.Total, matched, refs, err)
			}
		}
	}
}

func TestCertificateUsageRequiresDistributionForMixedAndIP(t *testing.T) {
	for _, tc := range []struct{ domain, usage, scope string }{
		{"same.example", "mixed", "domain"}, {"192.0.2.4", "https", "ip"},
	} {
		h := newServiceCenterHarness(t)
		web := storage.Service{ID: 11, Enabled: true, Kind: storage.ServiceKindWeb, EntryAgentID: "edge-a", Entry: storage.ServiceEntryPoint{FrontendURL: "https://" + tc.domain}}
		cert := ManagedCertificate{ID: 4, Enabled: true, Domain: tc.domain, Usage: tc.usage, Scope: tc.scope, Status: "active",
			TargetAgentIDs: []string{"edge-b"}, AgentReports: map[string]ManagedCertificateAgentReport{"edge-a": {Status: "active", MaterialHash: "historical"}}}
		for _, targeted := range []bool{false, true} {
			if targeted {
				cert.TargetAgentIDs = append(cert.TargetAgentIDs, "edge-a")
			}
			facts := &serviceFacts{certsLoaded: true, certificates: []storage.ManagedCertificateRow{managedCertificateToRow(cert)}}
			state := h.svc.serviceCertificateState(web, facts)
			refs := servicesUsingCertificates([]storage.Service{web}, []ManagedCertificate{cert})
			if state == nil || (state.State == "ready") != targeted || (len(refs[0]) == 1) != targeted {
				t.Errorf("%s targeted=%v: %+v refs %+v", tc.domain, targeted, state, refs)
			}
		}
	}
}

func TestCertificateUsageKeepsUnresolvedAndTiedChoices(t *testing.T) {
	web := storage.Service{ID: 11, Enabled: true, Kind: storage.ServiceKindWeb, EntryAgentID: "edge-a", Entry: storage.ServiceEntryPoint{FrontendURL: "https://same.example"}}
	for _, tc := range []struct {
		current, next, want int
	}{{3, 4, 1}, {4, 4, 4}, {4, 3, 0}} {
		certs := []ManagedCertificate{
			{ID: 1, Enabled: true, Domain: "same.example", Status: "active", Revision: 3, TargetAgentIDs: []string{"edge-a"}},
			{ID: 4, Enabled: true, Domain: "same.example", Status: "active", Revision: tc.next, TargetAgentIDs: []string{"edge-b"}},
		}
		index := indexManagedCertificates(certs)
		choice := index.selectEntry(web, "same.example", tc.current)
		got := 0
		if choice.selected >= 0 {
			got = certs[choice.selected].ID
		}
		usage := index.serviceReferences([]storage.Service{web}, map[string]int{"edge-a": tc.current})
		if got != tc.want || len(usage[0]) != 1 || len(usage[1]) != 1 {
			t.Errorf("current=%d next=%d got %d, want %d, usage=%+v", tc.current, tc.next, got, tc.want, usage)
		}
	}
}

func TestCertificateUsageIncludesMixedDistributedThroughRelay(t *testing.T) {
	certs, store := newCertsListFixture(t)
	ctx := t.Context()
	id := 7
	row := storage.ManagedCertificateRow{ID: id, Domain: "a.example", Scope: "domain", Usage: "mixed", Enabled: true, TargetAgentIDs: `["edge-b"]`, Status: "active"}
	if err := store.SaveManagedCertificates(ctx, []storage.ManagedCertificateRow{row}); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveRelayListeners(ctx, "edge-a", []storage.RelayListenerRow{{ID: 9, AgentID: "edge-a", Enabled: true, Name: "shared", CertificateID: &id, TransportMode: "tls_tcp", ListenPort: 9443}}); err != nil {
		t.Fatal(err)
	}
	items, err := certs.List(ctx, "")
	if err != nil || len(items) != 1 || len(items[0].UsedByServices) != 1 || items[0].UsedByServices[0].ID != 11 {
		t.Fatalf("mixed usage: %+v %v", items, err)
	}
	c := &ruleScopeContext{svc: &AlertService{store: store}}
	if !c.matchesCertificate(ctx, AlertRuleScope{Mode: AlertRuleScopeServices, ServiceIDs: []int{11}}, managedCertificateFromRow(row)) {
		t.Error("mixed certificate alert omitted the HTTPS service")
	}
	deliveries := []AlertDelivery{{EventType: AlertEventCertExpiring, TargetID: "7"}}
	c.svc.attachAffectedServices(ctx, deliveries)
	if refs := deliveries[0].AffectedServices; len(refs) != 1 || refs[0].ID != 11 {
		t.Errorf("mixed delivery references: %+v", refs)
	}
}
