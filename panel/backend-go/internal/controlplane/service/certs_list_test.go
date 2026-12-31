package service

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

// newCertsListFixture seeds five certificates on two nodes (not_after
// relative to now) and three web services using some of their hosts:
//
//	1 a.example        edge-a  expires in 10 days      [media]
//	2 b.example        edge-a  expired 2 days ago      []
//	3 *.wild.example   edge-b  expires in 30.5 days    [media]
//	4 d.example        edge-b  expires in 31.5 days    []
//	5 e.example        edge-b  no not_after            []
func newCertsListFixture(t *testing.T) (*certificateService, *storage.GormStore) {
	t.Helper()
	store, err := newServiceSQLiteStore(t, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	ctx := context.Background()
	for _, agent := range []storage.AgentRow{
		{ID: "edge-a", Name: "Alpha node", AgentToken: "edge-a-token"},
		{ID: "edge-b", Name: "Bravo node", AgentToken: "edge-b-token"},
	} {
		if err := store.SaveAgent(ctx, agent); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now().UTC()
	at := func(offset time.Duration) string { return now.Add(offset).Format(time.RFC3339) }
	cert := func(id int, domain, agentID, notAfter, tags, lastIssue string) storage.ManagedCertificateRow {
		return storage.ManagedCertificateRow{
			ID: id, Domain: domain, Enabled: true, Scope: "domain", IssuerMode: "local_http01",
			TargetAgentIDs: fmt.Sprintf(`[%q]`, agentID), Status: "active", AgentReports: `{}`, ACMEInfo: `{}`,
			Usage: "https", CertificateType: "acme", TagsJSON: tags, Revision: 1, NotAfter: notAfter, LastIssueAt: lastIssue,
		}
	}
	day := 24 * time.Hour
	if err := store.SaveManagedCertificates(ctx, []storage.ManagedCertificateRow{
		cert(1, "a.example", "edge-a", at(10*day), `["media"]`, at(-80*day)),
		cert(2, "b.example", "edge-a", at(-2*day), `[]`, at(-92*day)),
		cert(3, "*.wild.example", "edge-b", at(30*day+12*time.Hour), `["media"]`, at(-60*day)),
		cert(4, "d.example", "edge-b", at(31*day+12*time.Hour), `[]`, at(-59*day)),
		cert(5, "e.example", "edge-b", "", `[]`, ""),
	}); err != nil {
		t.Fatal(err)
	}
	web := func(id int, host, agentID string) storage.Service {
		return storage.Service{
			ID: id, Name: host, Kind: storage.ServiceKindWeb, EntryAgentID: agentID, Enabled: true, Revision: 1,
			Entry:    storage.ServiceEntryPoint{FrontendURL: "https://" + host},
			Backends: []storage.ServiceBackend{{URL: "http://127.0.0.1:8096"}},
			Routing:  storage.ServiceRouting{PathMode: storage.ServicePathDirect},
			Tags:     []string{}, CreatedAt: now.Format(time.RFC3339), UpdatedAt: now.Format(time.RFC3339),
		}
	}
	if err := store.SaveServices(ctx, []storage.Service{
		web(11, "a.example", "edge-a"), web(12, "media.wild.example", "edge-b"), web(13, "d.example", "edge-b"),
	}); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{EnableLocalAgent: true, LocalAgentID: "local", LocalAgentName: "local"}
	return NewCertificateService(cfg, store), store
}

func TestServiceCenterRetriesLocalCertificateOnlyOnEntryAgent(t *testing.T) {
	issuer, store := newCertsListFixture(t)
	ctx := WithSystemMutationPrincipal(t.Context(), "system:test")
	if err := store.SaveAgent(ctx, storage.AgentRow{ID: "edge-a", Name: "Alpha node", AgentToken: "edge-a-token",
		CapabilitiesJSON: `["cert_install","local_acme","service_snapshot_v2"]`}); err != nil {
		t.Fatal(err)
	}
	cert := ManagedCertificate{ID: 1, Domain: "a.example", Scope: "domain", Usage: "https", CertificateType: "acme",
		Enabled: true, Status: "active", IssuerMode: "local_http01", TargetAgentIDs: []string{"edge-a", "edge-b"},
		AgentReports: map[string]ManagedCertificateAgentReport{"edge-a": {Status: "error", LastError: "failed"}, "edge-b": {Status: "active", MaterialHash: "untouched"}}}
	if err := store.SaveManagedCertificates(ctx, []storage.ManagedCertificateRow{managedCertificateToRow(cert)}); err != nil {
		t.Fatal(err)
	}
	h := newServiceCenterHarness(t)
	h.svc.certs = issuer
	created := h.create(webInput("edge-a", "", "https://a.example", "http://127.0.0.1:8096"))
	h.applyAll()
	retried, err := h.svc.Retry(ctx, created.Service.ID)
	if err != nil || retried.Service.Certificate == nil || retried.Service.Certificate.State != "pending" {
		t.Fatalf("retry did not schedule local issuance: %v %+v %+v", err, retried.Warnings, retried.Service.Certificate)
	}
	rows, err := store.ListManagedCertificates(ctx)
	if err != nil || len(rows) != 1 {
		t.Fatalf("stored certificates: %d %v", len(rows), err)
	}
	reports := managedCertificateFromRow(rows[0]).AgentReports
	if reports["edge-a"].Status != "pending" || reports["edge-b"] != cert.AgentReports["edge-b"] {
		t.Fatalf("wrong agent retried: %+v", reports)
	}
}
