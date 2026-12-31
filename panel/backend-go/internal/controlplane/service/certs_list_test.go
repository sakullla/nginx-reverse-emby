package service

import (
	"context"
	"fmt"
	"reflect"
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

func certIDs(certs []ManagedCertificate) []int {
	ids := make([]int, 0, len(certs))
	for _, cert := range certs {
		ids = append(ids, cert.ID)
	}
	return ids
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

func TestCertificateUsageMatchesTargetAgentDuringCutover(t *testing.T) {
	web := func(id int, agent string) storage.Service {
		return storage.Service{ID: id, Kind: storage.ServiceKindWeb, EntryAgentID: agent, Entry: storage.ServiceEntryPoint{FrontendURL: "https://same.example"}}
	}
	moving := web(1, "edge-a")
	moving.State.Cutover = &storage.ServiceCutover{Previous: &storage.ServiceCutoverEntry{Config: web(1, "edge-b")}}
	services := []storage.Service{moving, web(2, "edge-b"), web(3, "edge-c")}
	certs := []ManagedCertificate{
		{ID: 1, Enabled: true, Domain: "same.example", TargetAgentIDs: []string{"edge-a"}, Revision: 3},
		{ID: 2, Enabled: true, Domain: "same.example", TargetAgentIDs: []string{"edge-b"}, Revision: 2},
		{ID: 3, Enabled: true, Domain: "same.example", TargetAgentIDs: []string{"edge-a", "edge-b"}, Revision: 1},
		{ID: 4, Enabled: true, Domain: "same.example", TargetAgentIDs: []string{"edge-d"}, Revision: 4},
		{ID: 5, Enabled: true, Domain: "*.example", TargetAgentIDs: []string{"edge-c"}, Revision: 5},
	}
	// A local target wins within exact matches. Without a local match, use
	// the highest revision of that host before trying a wildcard.
	for i, refs := range servicesUsingCertificates(services, certs) {
		ids := []int{}
		for _, ref := range refs {
			ids = append(ids, ref.ID)
		}
		want := [][]int{{1}, {1, 2}, {}, {3}, {}}[i]
		if refs == nil || !reflect.DeepEqual(ids, want) {
			t.Errorf("certificate %d usage %+v, want IDs %v", certs[i].ID, refs, want)
		}
	}
	if refs := servicesUsingCertificate(services, certs[4]); len(refs) != 3 {
		t.Fatalf("sole wildcard must cover all matching entries including other nodes, got %+v", refs)
	}
}

func TestCertificateUsageIsIndependentOfListFiltersAndPage(t *testing.T) {
	svc, store := newCertsListFixture(t)
	ctx := t.Context()
	rows, err := store.ListManagedCertificates(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// #3 still works until the new exact certificate is installed.
	exact := storage.ManagedCertificateRow{ID: 6, Domain: "media.wild.example", Enabled: true, Usage: "https", Scope: "domain", TargetAgentIDs: `["edge-a"]`}
	if err := store.SaveManagedCertificates(ctx, append(rows, exact)); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int{3, 6} {
		page, _, err := svc.ListPage(ctx, ListQuery{Q: fmt.Sprintf("#id=%d", id)})
		if err != nil || len(page) != 1 || len(page[0].UsedByServices) != 1 || page[0].UsedByServices[0].ID != 12 {
			t.Fatalf("pending exact and active wildcard must both retain impact, certificate %d: %+v, %v", id, page, err)
		}
	}
	// With the exact certificate installed, it takes precedence on edge-b
	// even though it is explicitly assigned to edge-a.
	exact.AgentReports = `{"edge-b":{"status":"active","material_hash":"installed"}}`
	if err := store.SaveManagedCertificates(ctx, append(rows, exact)); err != nil {
		t.Fatal(err)
	}
	for _, q := range []ListQuery{{Q: "#id=3"}, {AgentID: "edge-b"}, {Page: 3, PageSize: 1}} {
		page, _, err := svc.ListPage(ctx, q)
		if err != nil || len(page) == 0 || page[0].ID != 3 || page[0].UsedByServices == nil || len(page[0].UsedByServices) != 0 {
			t.Fatalf("shadowed wildcard was selected after filtering: %+v, %v", page, err)
		}
	}
	referenced := true
	q := ListQuery{Referenced: &referenced, Q: "#id=6"}
	got, err := svc.ListFiltered(ctx, q)
	if err != nil || len(got) != 1 || len(got[0].UsedByServices) != 1 || got[0].UsedByServices[0].ID != 12 {
		t.Fatalf("cross-node exact usage = %+v, %v", got, err)
	}
	q.CertificateReferenceVisible = func(kind, agent string, id int) (bool, error) { return id != 12, nil }
	if got, err = svc.ListFiltered(ctx, q); err != nil || len(got) != 0 {
		t.Fatalf("hidden service counted as a reference: %+v, %v", got, err)
	}
	c := &ruleScopeContext{svc: &AlertService{store: store}}
	scope := AlertRuleScope{Mode: AlertRuleScopeServices, ServiceIDs: []int{12}}
	for _, tc := range []struct {
		cert ManagedCertificate
		want bool
	}{{managedCertificateFromRow(rows[2]), false}, {managedCertificateFromRow(exact), true}} {
		if c.matchesCertificate(ctx, scope, tc.cert) != tc.want {
			t.Errorf("certificate %d service alert scope disagrees with usage", tc.cert.ID)
		}
	}
}

// Paged /certificates: sort, expiring_within_days, exclude_ids and the
// "#id=N" search apply before total and paging.
func TestCertificateListPageSortAndExpiringFilter(t *testing.T) {
	svc, _ := newCertsListFixture(t)
	ctx := context.Background()
	for _, tc := range []struct {
		name  string
		query ListQuery
		ids   []int
		total int
	}{
		{"default order", ListQuery{}, []int{1, 2, 3, 4, 5}, 5},
		{"sort by not_after", ListQuery{Sort: "not_after"}, []int{5, 2, 1, 3, 4}, 5},
		{"sort by not_after desc", ListQuery{Sort: "-not_after"}, []int{4, 3, 1, 2, 5}, 5},
		{"sort by domain", ListQuery{Sort: "domain"}, []int{3, 1, 2, 4, 5}, 5},
		{"sort by last issue desc", ListQuery{Sort: "-last_issue_at"}, []int{4, 3, 1, 2, 5}, 5},
		// 30 days: expired, or at most 30 whole days left (the panel's rule).
		{"expiring within 30 days", ListQuery{ExpiringWithinDays: intsPtr(30)}, []int{1, 2, 3}, 3},
		{"expiring within 7 days", ListQuery{ExpiringWithinDays: intsPtr(7)}, []int{2}, 1},
		{"expiring within 0 days", ListQuery{ExpiringWithinDays: intsPtr(0)}, []int{2}, 1},
		{"expiring paged", ListQuery{ExpiringWithinDays: intsPtr(30), Sort: "-not_after", Page: 2, PageSize: 2}, []int{2}, 3},
		{"expiring on one node", ListQuery{ExpiringWithinDays: intsPtr(30), AgentID: "edge-b"}, []int{3}, 1},
		{"exact id", ListQuery{Q: "#id=4"}, []int{4}, 1},
		{"exact id with other filters", ListQuery{Q: "#id=4", ExpiringWithinDays: intsPtr(30)}, []int{}, 0},
		{"exclude ids", ListQuery{ExcludeIDs: []int{2, 4}}, []int{1, 3, 5}, 3},
		{"tags and expiring", ListQuery{Tags: []string{"media"}, ExpiringWithinDays: intsPtr(15)}, []int{1}, 1},
	} {
		page, meta, err := svc.ListPage(ctx, tc.query)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got := certIDs(page); !reflect.DeepEqual(got, tc.ids) || meta.Total != tc.total {
			t.Fatalf("%s: ids %v total %d, want %v total %d", tc.name, got, meta.Total, tc.ids, tc.total)
		}
	}
	all, err := svc.ListFiltered(ctx, ListQuery{ExpiringWithinDays: intsPtr(30), PageSize: 1})
	if err != nil || !reflect.DeepEqual(certIDs(all), []int{1, 2, 3}) {
		t.Fatalf("ListFiltered ignores paging: %v %v", certIDs(all), err)
	}
}

// Service usage comes from one host index and equals the per-certificate
// match.
func TestCertificateServiceUsageUsesOneIndex(t *testing.T) {
	svc, store := newCertsListFixture(t)
	ctx := context.Background()
	certs, err := svc.List(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	services, err := store.ListServices(ctx)
	if err != nil {
		t.Fatal(err)
	}
	usage := map[int][]int{}
	for _, cert := range certs {
		want := servicesUsingCertificate(services, cert)
		if !reflect.DeepEqual(cert.UsedByServices, want) {
			t.Fatalf("certificate %d usage = %+v, per-certificate match %+v", cert.ID, cert.UsedByServices, want)
		}
		for _, ref := range cert.UsedByServices {
			usage[cert.ID] = append(usage[cert.ID], ref.ID)
		}
	}
	if !reflect.DeepEqual(usage, map[int][]int{1: {11}, 3: {12}, 4: {13}}) {
		t.Fatalf("usage = %v", usage)
	}
	page, _, err := svc.ListPage(ctx, ListQuery{Q: "#id=3"})
	if err != nil || len(page) != 1 || len(page[0].UsedByServices) != 1 || page[0].UsedByServices[0].ID != 12 {
		t.Fatalf("paged usage = %+v %v", page, err)
	}
}

func TestCertificateListPopulatesAgentIDAndAgentName(t *testing.T) {
	svc, store := newCertsListFixture(t)
	ctx := context.Background()

	// Add a multi-target cert and an unnamed agent cert to verify primary
	// agent resolution and ID fallback.
	if err := store.SaveAgent(ctx, storage.AgentRow{ID: "edge-unnamed", Name: "", AgentToken: "edge-unnamed-token"}); err != nil {
		t.Fatal(err)
	}
	existing, err := store.ListManagedCertificates(ctx)
	if err != nil {
		t.Fatal(err)
	}
	existing = append(existing,
		storage.ManagedCertificateRow{
			ID: 6, Domain: "multi.example", Enabled: true, Scope: "domain", IssuerMode: "master_cf_dns",
			TargetAgentIDs: `["edge-a","edge-b"]`, Status: "active", AgentReports: `{}`, ACMEInfo: `{}`,
			Usage: "https", CertificateType: "acme", TagsJSON: `[]`, Revision: 1,
		},
		storage.ManagedCertificateRow{
			ID: 7, Domain: "unnamed.example", Enabled: true, Scope: "domain", IssuerMode: "local_http01",
			TargetAgentIDs: `["edge-unnamed"]`, Status: "active", AgentReports: `{}`, ACMEInfo: `{}`,
			Usage: "https", CertificateType: "acme", TagsJSON: `[]`, Revision: 1,
		},
	)
	if err := store.SaveManagedCertificates(ctx, existing); err != nil {
		t.Fatal(err)
	}

	all, err := svc.List(ctx, "")
	if err != nil {
		t.Fatalf("List(\"\") error = %v", err)
	}
	byID := make(map[int]ManagedCertificate, len(all))
	for _, cert := range all {
		byID[cert.ID] = cert
	}
	for _, want := range []struct {
		id        int
		agentID   string
		agentName string
	}{
		{1, "edge-a", "Alpha node"},
		{2, "edge-a", "Alpha node"},
		{3, "edge-b", "Bravo node"},
		{4, "edge-b", "Bravo node"},
		{5, "edge-b", "Bravo node"},
		{6, "edge-a", "Alpha node"},
		{7, "edge-unnamed", "edge-unnamed"},
	} {
		got, ok := byID[want.id]
		if !ok {
			t.Fatalf("missing cert %d in List(\"\")", want.id)
		}
		if got.AgentID != want.agentID || got.AgentName != want.agentName {
			t.Fatalf("cert %d: got (%q, %q), want (%q, %q)", want.id, got.AgentID, got.AgentName, want.agentID, want.agentName)
		}
	}

	edgeB, err := svc.List(ctx, "edge-b")
	if err != nil {
		t.Fatalf("List(\"edge-b\") error = %v", err)
	}
	if len(edgeB) != 4 {
		t.Fatalf("List(\"edge-b\") len = %d, want 4", len(edgeB))
	}
	for _, cert := range edgeB {
		if cert.AgentID != "edge-b" || cert.AgentName != "Bravo node" {
			t.Fatalf("List(\"edge-b\") cert %d: got (%q, %q), want (\"edge-b\", \"Bravo node\")", cert.ID, cert.AgentID, cert.AgentName)
		}
	}
}

func TestManagedCertificateSnapshotsIgnoreListProjections(t *testing.T) {
	base := ManagedCertificate{
		ID:             7,
		Domain:         "app.example.com",
		Enabled:        true,
		Scope:          "domain",
		IssuerMode:     "local_http01",
		TargetAgentIDs: []string{"edge-a"},
		Status:         "active",
		Revision:       3,
	}
	projected := base
	projected.AgentID = "edge-a"
	projected.AgentName = "Alpha node"
	projected.UsedByServices = []ServiceReference{{ID: 12, Name: "Emby"}}

	if !reflect.DeepEqual(projected.IssuanceSnapshot(), base.IssuanceSnapshot()) {
		t.Fatalf("IssuanceSnapshot differed for list projections: got %+v, want %+v", projected.IssuanceSnapshot(), base.IssuanceSnapshot())
	}
	if !managedCertificateGenerationFor(projected).Matches(base) {
		t.Fatalf("managedCertificateGenerationFor did not ignore list projections")
	}
}
