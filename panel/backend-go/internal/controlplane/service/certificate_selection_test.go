//go:build !integration

package service

import (
	"fmt"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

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
