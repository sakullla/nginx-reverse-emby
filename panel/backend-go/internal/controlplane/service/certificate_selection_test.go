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
