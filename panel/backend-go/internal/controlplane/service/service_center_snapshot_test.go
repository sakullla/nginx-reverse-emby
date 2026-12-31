package service

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

// fingerprintScStore is the harness store plus a controllable read-model
// fingerprint, which makes the service snapshot cacheable (as with the SQL
// store).
type fingerprintScStore struct {
	*scStore
	mu          sync.Mutex
	fingerprint string
	calls       int
}

func (s *fingerprintScStore) ReadModelFingerprint(context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls++
	return s.fingerprint, nil
}

func (s *fingerprintScStore) setFingerprint(value string) {
	s.mu.Lock()
	s.fingerprint = value
	s.mu.Unlock()
}

// gatedScAgents blocks the first List call until gate is closed, so tests
// can hold a snapshot build open.
type gatedScAgents struct {
	*scAgents
	gate    chan struct{}
	entered chan struct{}
	calls   atomic.Int64
}

func (a *gatedScAgents) List(ctx context.Context) ([]AgentSummary, error) {
	if a.calls.Add(1) == 1 && a.gate != nil {
		close(a.entered)
		<-a.gate
	}
	return a.scAgents.List(ctx)
}

type snapshotHarness struct {
	*scHarness
	fp     *fingerprintScStore
	bus    *InvalidationBus
	clock  time.Time
	agents *gatedScAgents
}

// newSnapshotHarness rebuilds the harness service on a fingerprinting
// store, a private invalidation bus and a controllable snapshot clock.
func newSnapshotHarness(t *testing.T, gated bool) *snapshotHarness {
	t.Helper()
	base := newServiceCenterHarness(t)
	h := &snapshotHarness{scHarness: base, fp: &fingerprintScStore{scStore: base.store, fingerprint: "v1"}, bus: NewInvalidationBus(),
		clock: time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)}
	h.agents = &gatedScAgents{scAgents: base.agents}
	if gated {
		h.agents.gate = make(chan struct{})
		h.agents.entered = make(chan struct{})
	}
	base.svc = NewServiceService(config.Config{LocalAgentID: "local", EnableLocalAgent: true}, ServiceServiceDeps{
		Store: h.fp, Agents: h.agents, Relays: base.relays, Certs: base.certs, Probes: base.probes,
		Committer: base.committer, Certificates: base.planner, Now: func() time.Time { return base.clock },
		Invalidation: h.bus,
	})
	base.svc.snapshotClock = func() time.Time { return h.clock }
	return h
}

func (h *snapshotHarness) page(query ServiceListQuery) ServiceListPage {
	h.t.Helper()
	page, err := h.svc.ListPage(context.Background(), query)
	if err != nil {
		h.t.Fatalf("list page: %v", err)
	}
	return page
}

func pageNames(page ServiceListPage) string {
	names := []string{}
	for _, item := range page.Items {
		names = append(names, item.Name)
	}
	return strings.Join(names, ",")
}

func TestServiceSnapshotCertificateIssuesUseEntryReportAndExpiry(t *testing.T) {
	h := newSnapshotHarness(t, false)
	at := func(offset time.Duration) string { return h.scHarness.clock.Add(offset).Format(time.RFC3339Nano) }
	h.certs.items = []ManagedCertificate{
		{ID: 1, Domain: "expired.example", Enabled: true, Status: "active", NotAfter: at(-time.Second)},
		{ID: 2, Domain: "soon.example", Enabled: true, Status: "active", NotAfter: at(time.Hour)},
		{ID: 3, Domain: "local.example", Enabled: true, Status: "active", IssuerMode: "local_http01", NotAfter: at(time.Hour),
			TargetAgentIDs: []string{"edge-a", "edge-b"}, AgentReports: map[string]ManagedCertificateAgentReport{
				"edge-a": {Status: "error", LastError: "challenge failed", UpdatedAt: at(-time.Minute)},
				"edge-b": {Status: "active", NotAfter: at(2 * time.Hour), UpdatedAt: at(-time.Second)},
			}},
		{ID: 4, Domain: "pending.example", Enabled: true, Status: "active", NotAfter: at(0)},
		{ID: 5, Domain: "reported.example", Enabled: true, Status: "active", NotAfter: at(time.Hour),
			AgentReports: map[string]ManagedCertificateAgentReport{"edge-b": {Status: "active", NotAfter: at(-time.Hour)}}},
	}
	for i, domain := range []string{"expired.example", "soon.example", "local.example", "local.example", "pending.example", "reported.example"} {
		svc := storage.Service{ID: i + 1, Name: fmt.Sprintf("svc-%d", i+1), Enabled: true, Kind: storage.ServiceKindWeb, EntryAgentID: "edge-a",
			Entry: storage.ServiceEntryPoint{FrontendURL: "https://" + domain}}
		if i == 3 || i == 5 {
			svc.EntryAgentID = "edge-b"
		}
		if i == 4 {
			svc.Revision = 9
		}
		h.store.services[svc.ID] = svc
	}
	for status, want := range map[string]string{
		"attention": "svc-1,svc-3,svc-5,svc-6", "impaired": "svc-1,svc-3,svc-6",
		"active": "svc-2,svc-4", "pending": "svc-5",
	} {
		if page := h.page(ServiceListQuery{Status: status}); pageNames(page) != want {
			t.Errorf("%s = %s, want %s", status, pageNames(page), want)
		}
	}
	for _, svc := range h.page(ServiceListQuery{}).Items {
		got, check := svc.Certificate, findCheck(svc, ServiceCheckCertificate, svc.EntryAgentID)
		if got == nil || check == nil {
			t.Fatalf("missing certificate check for %s", svc.Name)
		}
		switch svc.ID {
		case 2, 4:
			if got.State != "ready" || check.Status != ServiceCheckOK || svc.ID == 4 && got.NotAfter != at(2*time.Hour) {
				t.Errorf("valid certificate %s: %+v %+v", svc.Name, got, check)
			}
		case 3:
			if got.State != "error" || check.Status != ServiceCheckFailed || check.Message != "challenge failed" || check.CheckedAt != at(-time.Minute) {
				t.Errorf("entry failure missing: %+v %+v", got, check)
			}
		default:
			if got.State != "error" || check.Status != ServiceCheckFailed || !strings.Contains(check.Message, "expired") || !strings.Contains(check.Message, got.NotAfter) {
				t.Errorf("expiry missing: %+v %+v", got, check)
			}
		}
	}
}

func TestServiceSnapshotRenewalFailedWhileInstalledMaterialStillWorks(t *testing.T) {
	h := newSnapshotHarness(t, false)
	created := h.create(webInput("edge-b", "", "https://same.example", "http://10.0.0.8:8096"))
	h.applyAll()
	now := h.scHarness.clock
	notAfter := now.Add(24 * time.Hour).Format(time.RFC3339)
	cert := ManagedCertificate{ID: 4, Domain: "same.example", Enabled: true, Status: "error", Revision: 3, LastError: "DNS credential rejected",
		Usage: "https", CertificateType: "acme", IssuerMode: "master_cf_dns", TargetAgentIDs: []string{"edge-a"}}
	rows, _, _, changed := applyManagedCertificateHeartbeatReportsWithAlerts([]storage.ManagedCertificateRow{managedCertificateToRow(cert)}, "edge-b",
		[]ManagedCertificateHeartbeatReport{{ID: 4, Domain: cert.Domain, Status: "active", MaterialHash: "previous", NotAfter: notAfter}}, now)
	if !changed {
		t.Fatal("the implicit target's heartbeat should be recorded")
	}
	h.certs.items = managedCertificatesFromRows(rows)
	h.bus.Invalidate()
	view := h.get(created.Service.ID)
	if view.Status != ServiceStatusActive || view.Certificate == nil || view.Certificate.State != "ready" || view.Certificate.NotAfter != notAfter {
		t.Fatalf("valid installed material treated as an outage: %+v %s", view.Certificate, view.Status)
	}
	check := findCheck(view, "certificate_issuance", "edge-b")
	if check == nil || check.Status != ServiceCheckFailed || check.Message != cert.LastError || len(view.Issues) != 1 ||
		view.Issues[0].Kind != "certificate_issuance" || view.Issues[0].CheckIndex == nil || view.Checks[*view.Issues[0].CheckIndex].Message != cert.LastError ||
		h.page(ServiceListQuery{Status: "attention"}).Total != 1 || h.page(ServiceListQuery{Status: "impaired"}).Total != 0 {
		t.Fatalf("renewal failure lost: %+v %+v", view.Checks, view.Issues)
	}
	if _, err := h.svc.Retry(t.Context(), created.Service.ID); err != nil || len(h.certs.issued) != 1 || h.certs.issued[0] != cert.ID {
		t.Fatalf("renewal not rescheduled: %v, %v", h.certs.issued, err)
	}
	h.applyAll()
	h.certs.items[0].Status = "active"
	h.bus.Invalidate()
	view = h.get(created.Service.ID)
	if view.Status != ServiceStatusActive || findCheck(view, "certificate_issuance", "edge-b") != nil ||
		len(view.Issues) != 0 || h.page(ServiceListQuery{Status: "attention"}).Total != 0 {
		t.Fatalf("renewed certificate still flagged: %+v %+v", view.Checks, view.Issues)
	}
}

func TestServiceSnapshotRenewalWithCompetingCertificates(t *testing.T) {
	for _, tc := range []struct {
		name, otherDomain, otherStatus string
		otherRevision                  int
		expired, ambiguous             bool
	}{
		{"pending wildcard", "*.example.com", "pending", 3, false, false},
		{"active wildcard", "*.example.com", "active", 3, false, false},
		{"pending same domain", "media.example.com", "pending", 4, false, false},
		{"expired exact", "*.example.com", "active", 3, true, false},
		{"equal exact priorities", "media.example.com", "active", 4, false, true},
		{"old leaf revision unknown", "media.example.com", "active", 3, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newSnapshotHarness(t, false)
			id := h.create(webInput("edge-a", "", "https://media.example.com", "http://10.0.0.8:8096")).Service.ID
			h.applyAll()
			h.moveEntry(id, "edge-b", storage.ServiceCutoverParallel)
			h.applyAll()
			agent := h.agents.agents["edge-b"]
			agent.CurrentRevision, agent.LastApplyRevision, agent.DesiredRevision = 3, 3, 4
			h.agents.agents["edge-b"] = agent
			ttl := 24 * time.Hour
			if tc.expired {
				ttl = -time.Minute
			}
			until := h.scHarness.clock.Add(ttl).Format(time.RFC3339)
			const reason = "DNS account denied"
			exact := ManagedCertificate{ID: 4, Domain: "media.example.com", Enabled: true, Status: "error", Revision: 4, LastError: reason,
				Usage: "https", IssuerMode: "master_cf_dns", TargetAgentIDs: []string{"edge-b"},
				AgentReports: map[string]ManagedCertificateAgentReport{"edge-b": {Status: "active", NotAfter: until, MaterialHash: "old"}}}
			other := ManagedCertificate{ID: 3, Domain: tc.otherDomain, Enabled: true, Status: tc.otherStatus, Revision: tc.otherRevision,
				Usage: "https", IssuerMode: "master_cf_dns", TargetAgentIDs: []string{"edge-a"}}
			if tc.otherStatus == "active" {
				other.AgentReports = map[string]ManagedCertificateAgentReport{"edge-b": {Status: "active", MaterialHash: "other", NotAfter: h.scHarness.clock.Add(72 * time.Hour).Format(time.RFC3339)}}
			}
			h.certs.items = []ManagedCertificate{other, exact}
			h.bus.Invalidate()
			view := h.get(id)
			got := view.Certificate
			if got == nil || view.Cutover == nil {
				t.Fatal("missing certificate or cutover")
			}
			wantStatus, wantState, wantID, wantImpaired := ServiceStatusActive, "ready", exact.ID, 0
			switch {
			case tc.expired:
				wantStatus, wantState, wantImpaired = ServiceStatusDegraded, "error", 1
			case tc.ambiguous:
				wantStatus, wantState, wantID = ServiceStatusPending, "pending", 0
			}
			ready := wantState == "ready"
			if view.Status != wantStatus || got.State != wantState || got.CertificateID != wantID || !tc.ambiguous && got.NotAfter != until ||
				tc.expired && !strings.Contains(got.LastError, "expired") || view.Cutover.NewEntryReady != ready || view.Cutover.AwaitingCompletion != ready {
				t.Errorf("selected wrong leaf or cutover: %s %+v %+v", view.Status, got, view.Cutover)
			}
			failure := findCheck(view, ServiceCheckCertificateIssuance, "edge-b")
			if failure == nil || failure.CertificateID != exact.ID || failure.Message != reason || h.page(ServiceListQuery{Status: "attention"}).Total != 1 ||
				h.page(ServiceListQuery{Status: "impaired"}).Total != wantImpaired {
				t.Errorf("issuance or counts: %+v %+v", view.Checks, view.Issues)
			}
			index := indexManagedCertificates(h.certs.items)
			// Only the new entry participates in this lookup.
			single := view.Service
			single.State.Cutover = nil
			usage := index.serviceReferences([]storage.Service{single}, map[string]int{"edge-b": 3})
			wantOther := tc.otherDomain == exact.Domain
			if (len(usage[0]) == 1) != wantOther || len(usage[1]) != 1 {
				t.Errorf("impact of installed material: %+v", usage)
			}
			agent.CurrentRevision, agent.LastApplyRevision = 4, 4
			h.agents.agents["edge-b"] = agent
			h.bus.Invalidate()
			view = h.get(id)
			if tc.otherRevision == 4 && tc.ambiguous {
				if view.Certificate.CertificateID != 0 || view.Certificate.State != "pending" || view.Cutover.NewEntryReady {
					t.Errorf("equal applied priorities claimed a winner: %+v %+v", view.Certificate, view.Cutover)
				}
				return
			}
			if view.Certificate.CertificateID != exact.ID || view.Certificate.NotAfter != until || view.Cutover.NewEntryReady == tc.expired {
				t.Errorf("after application: %+v %+v", view.Certificate, view.Cutover)
			}
			h.certs.items[1].Status, h.certs.items[1].LastError = "active", ""
			h.certs.items[1].AgentReports["edge-b"] = ManagedCertificateAgentReport{Status: "active", MaterialHash: "new", NotAfter: h.scHarness.clock.Add(96 * time.Hour).Format(time.RFC3339)}
			h.bus.Invalidate()
			view = h.get(id)
			if view.Status != ServiceStatusActive || !view.Cutover.NewEntryReady || view.Certificate.CertificateID != exact.ID || h.page(ServiceListQuery{Status: "attention"}).Total != 0 {
				t.Errorf("after recovery: %s %+v %+v", view.Status, view.Certificate, view.Checks)
			}
		})
	}
}

func TestServiceSnapshotFailedPlannedCertificate(t *testing.T) {
	for _, fallback := range []bool{true, false} {
		h := newSnapshotHarness(t, false)
		id := h.create(webInput("edge-a", "", "https://media.example.com", "http://10.0.0.8:8096")).Service.ID
		h.applyAll()
		failed := ManagedCertificate{ID: 4, Domain: "media.example.com", Enabled: true, Status: "error", Revision: 2, LastError: "DNS credential rejected",
			Usage: "https", CertificateType: "acme", IssuerMode: "master_cf_dns", TargetAgentIDs: []string{"edge-a"}}
		h.certs.items = []ManagedCertificate{failed}
		if fallback {
			h.certs.items = append(h.certs.items, ManagedCertificate{ID: 3, Domain: "*.example.com", Enabled: true, Status: "active", Revision: 1,
				Usage: "https", CertificateType: "acme", IssuerMode: "master_cf_dns", TargetAgentIDs: []string{"edge-a"}})
		}
		h.bus.Invalidate()
		view := h.get(id)
		kind, impaired := ServiceCheckCertificate, 1
		if fallback {
			kind, impaired = ServiceCheckCertificateIssuance, 0
			if view.Status != ServiceStatusActive || view.Certificate == nil || view.Certificate.State != "ready" || view.Certificate.CertificateID != 3 {
				t.Errorf("fallback no longer serving: %s %+v", view.Status, view.Certificate)
			}
		} else if view.Certificate == nil || view.Certificate.State != "error" || view.Certificate.CertificateID != failed.ID {
			t.Errorf("unapplied failure missing: %+v", view.Certificate)
		}
		check := findCheck(view, kind, "edge-a")
		if check == nil || check.CertificateID != failed.ID || check.Status != ServiceCheckFailed || check.Target != failed.Domain || check.Message != failed.LastError ||
			len(view.Issues) != 1 || view.Issues[0].Kind != kind || view.Issues[0].CheckIndex == nil || view.Checks[*view.Issues[0].CheckIndex].Message != failed.LastError ||
			h.page(ServiceListQuery{Status: "attention"}).Total != 1 || h.page(ServiceListQuery{Status: "impaired"}).Total != impaired {
			t.Errorf("fallback=%v checks=%+v issues=%+v", fallback, view.Checks, view.Issues)
		}
		denied := &scAuthorizer{deny: map[string]bool{"certificate|4": true}}
		if len(view.Remediations) == 0 || view.Remediations[0].Params["certificate_id"] != failed.ID {
			t.Errorf("wrong retry suggestion: %+v", view.Remediations)
		}
		commits := len(h.committer.commits)
		if result, err := h.svc.Retry(denied.ctx(), id); err != errScDenied || len(result.Warnings) != 0 || len(h.committer.commits) != commits || len(h.certs.issued) != 0 {
			t.Errorf("denied retry committed or issued: %v %+v %v", err, result.Warnings, h.certs.issued)
		}
		actor := &scAuthorizer{}
		if _, err := h.svc.Retry(actor.ctx(), id); err != nil || !actor.checked("certificate|4") || len(h.certs.issued) != 1 || h.certs.issued[0] != 4 {
			t.Errorf("fallback=%v retry=%v %v", fallback, h.certs.issued, err)
		}
		h.applyAll()
		h.certs.items[0].Status = "active"
		h.bus.Invalidate()
		if view = h.get(id); view.Status != ServiceStatusActive || view.Certificate == nil || view.Certificate.CertificateID != 4 || len(view.Issues) != 0 || h.page(ServiceListQuery{Status: "attention"}).Total != 0 {
			t.Errorf("recovery: %+v %+v", view.Certificate, view.Issues)
		}
	}
}

func TestServiceSnapshotImpairedIsExactlyFailedAndDegraded(t *testing.T) {
	h := newSnapshotHarness(t, false)
	h.agents.agents["edge-a"] = AgentSummary{ID: "edge-a", Status: "online", LastApplyRevision: 9, LastApplyStatus: "failed", CurrentRevision: 7}
	h.agents.agents["legacy"] = AgentSummary{ID: "legacy", Status: "online"}
	for id := 1; id <= 87; id++ {
		row := storage.Service{ID: id, Name: fmt.Sprintf("service-%02d", id), Kind: storage.ServiceKindWeb, EntryAgentID: "edge-a",
			Enabled: true, Revision: 9, Tags: []string{"red", "red"}, Routing: storage.ServiceRouting{PathMode: storage.ServicePathDirect}}
		switch {
		case id == 87: // hidden failure
			row.Tags = []string{"hidden"}
		case id > 50:
			row.EntryAgentID = "legacy"
			row.Tags = []string{"blocked"}
		case id == 50:
			row.EntryAgentID, row.Revision, row.Kind = "home", 0, storage.ServiceKindPort
			row.State.LastError = "cutover failed"
			row.Tags = []string{"blue"}
		}
		h.store.services[id] = row
	}
	query := ServiceListQuery{
		Status: "impaired", PageSize: 20, Sort: "-name", Facets: []string{"tags"},
		Visible: func(v ServiceView) (bool, error) { return v.ID != 87, nil },
	}
	got := []int{}
	for page := 1; page <= 4; page++ {
		query.Page = page
		result := h.page(query)
		if result.Total != 50 || result.Counts["all"] != 50 || result.Counts["web"] != 49 || result.Counts["port"] != 1 ||
			result.Counts["impaired"] != 50 || result.Counts["attention"] != 50 ||
			!reflect.DeepEqual(result.Facets["tags"], map[string]int{"red": 49, "blue": 1}) {
			t.Fatalf("page %d totals %d, counts %v, tags %v", page, result.Total, result.Counts, result.Facets)
		}
		for _, item := range result.Items {
			if item.ID != 50-len(got) {
				t.Fatalf("page %d unexpected ID %d following %v", page, item.ID, got)
			}
			got = append(got, item.ID)
		}
	}
	if len(got) != 50 {
		t.Fatalf("returned %v", got)
	}
	query.Page, query.PageSize = 1, 0
	query.Tag = "red"
	if result := h.page(query); result.Total != 49 || result.Facets["tags"]["blue"] != 1 {
		t.Fatalf("tag filter total %d facets %v", result.Total, result.Facets)
	}
	query.Tag, query.Kind = "", storage.ServiceKindPort
	if result := h.page(query); result.Total != 1 || result.Counts["web"] != 49 || result.Facets["tags"]["red"] != 0 {
		t.Fatalf("kind filter total %d counts %v facets %v", result.Total, result.Counts, result.Facets)
	}
	query.Kind = ""
	for status, want := range map[string]int{"failed": 49, "degraded": 1, "blocked": 36, "attention": 86, "": 86, "active": 0, "failed,degraded": 0} {
		query.Status = status
		if got := h.page(query).Total; got != want {
			t.Errorf("status=%q got %d want %d", status, got, want)
		}
	}
	if h.svc.snapshotBuilds.Load() != 1 {
		t.Fatal("paging or changing an aggregate filter rebuilt the snapshot")
	}
}

func TestServiceSnapshotReusedUntilInvalidatedFingerprintOrTTL(t *testing.T) {
	h := newSnapshotHarness(t, false)
	input := webInput("edge-a", "", "http://one.example.com", "http://10.0.0.8:8096")
	input.Name = "one"
	created := h.create(input)
	h.applyAll()

	first := h.page(ServiceListQuery{})
	builds := h.svc.snapshotBuilds.Load()
	if first.Total != 1 || pageNames(first) != "one" {
		t.Fatalf("first page = %#v", first)
	}
	// Reads inside the TTL share the snapshot: no rebuild for ListPage,
	// List or Get.
	h.page(ServiceListQuery{Q: "one"})
	if _, err := h.svc.List(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := h.svc.Get(context.Background(), created.Service.ID); err != nil {
		t.Fatal(err)
	}
	if got := h.svc.snapshotBuilds.Load(); got != builds {
		t.Fatalf("reads inside the TTL rebuilt the snapshot: %d -> %d builds", builds, got)
	}

	// A store change that neither publishes nor changes the fingerprint is
	// only seen after the TTL.
	stored := h.store.services[created.Service.ID]
	stored.Name = "renamed-behind-the-back"
	h.store.services[created.Service.ID] = stored
	if names := pageNames(h.page(ServiceListQuery{})); names != "one" {
		t.Fatalf("snapshot not reused inside the TTL: %s", names)
	}
	h.clock = h.clock.Add(DefaultReadSnapshotTTL)
	if names := pageNames(h.page(ServiceListQuery{})); names != "renamed-behind-the-back" {
		t.Fatalf("snapshot not rebuilt after the TTL: %s", names)
	}

	// A changed fingerprint rebuilds immediately.
	stored.Name = "fingerprinted"
	h.store.services[created.Service.ID] = stored
	h.fp.setFingerprint("v2")
	if names := pageNames(h.page(ServiceListQuery{})); names != "fingerprinted" {
		t.Fatalf("fingerprint change not picked up: %s", names)
	}

	// Mutations through the service are visible to the next read at once.
	second := webInput("edge-b", "", "http://two.example.com", "http://10.0.0.9:8096")
	second.Name = "two"
	createdTwo := h.create(second)
	if page := h.page(ServiceListQuery{Sort: "name"}); page.Total != 2 || pageNames(page) != "fingerprinted,two" {
		t.Fatalf("create not visible: %#v", pageNames(page))
	}
	newName := "two-renamed"
	if _, err := h.svc.Patch(context.Background(), createdTwo.Service.ID, ServicePatch{Name: &newName}); err != nil {
		t.Fatal(err)
	}
	if view, err := h.svc.Get(context.Background(), createdTwo.Service.ID); err != nil || view.Name != newName {
		t.Fatalf("patch not visible: %v %v", view.Name, err)
	}
	if _, err := h.svc.Delete(context.Background(), createdTwo.Service.ID); err != nil {
		t.Fatal(err)
	}
	if view, err := h.svc.Get(context.Background(), createdTwo.Service.ID); err != nil || view.Status != ServiceStatusDeleting {
		t.Fatalf("delete not visible: %v %v", view.Status, err)
	}
	// Agent mutations publish to the same bus.
	before := h.svc.snapshotBuilds.Load()
	h.bus.Invalidate()
	h.page(ServiceListQuery{})
	if h.svc.snapshotBuilds.Load() != before+1 {
		t.Fatal("bus invalidation did not rebuild the snapshot")
	}
}

func TestServiceSnapshotGetFindsServicesWrittenOutsideTheBus(t *testing.T) {
	h := newSnapshotHarness(t, false)
	h.page(ServiceListQuery{})
	// A service row written by another writer (rule-shaped API, backup
	// import) without publishing: Get still finds it.
	row := cloneService(h.stored(h.create(webInput("edge-a", "", "http://one.example.com", "http://10.0.0.8:8096")).Service.ID))
	row.ID = 77
	row.Entry.FrontendURL = "http://other.example.com"
	h.page(ServiceListQuery{})
	h.store.services[77] = row
	if view, err := h.svc.Get(context.Background(), 77); err != nil || view.ID != 77 {
		t.Fatalf("get of a row written outside the bus = %v %v", view.ID, err)
	}
	if _, err := h.svc.Get(context.Background(), 78); err == nil {
		t.Fatal("unknown service found")
	}
}

func TestServiceSnapshotSingleflightAndGenerationKeys(t *testing.T) {
	h := newSnapshotHarness(t, true)
	const readers = 8
	var wg sync.WaitGroup
	errs := make(chan error, readers)
	for range readers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := h.svc.ListPage(context.Background(), ServiceListQuery{})
			errs <- err
		}()
	}
	<-h.agents.entered
	// Give the other readers time to join the in-flight build.
	time.Sleep(50 * time.Millisecond)
	// A reader after an invalidation never joins a build that started
	// before it: it builds on its own (and is not blocked by the gate).
	h.bus.Invalidate()
	if _, err := h.svc.ListPage(context.Background(), ServiceListQuery{}); err != nil {
		t.Fatal(err)
	}
	close(h.agents.gate)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if builds := h.svc.snapshotBuilds.Load(); builds != 2 {
		t.Fatalf("snapshot builds = %d, want 2 (one shared by %d concurrent readers, one after the invalidation)", builds, readers)
	}
	if calls := h.agents.calls.Load(); calls != 2 {
		t.Fatalf("agent list loads = %d, want 2", calls)
	}
	// The newer snapshot is kept: the next read is served from cache.
	h.page(ServiceListQuery{})
	if builds := h.svc.snapshotBuilds.Load(); builds != 2 {
		t.Fatalf("snapshot rebuilt after concurrent builds settled: %d", builds)
	}
}

// List and Get never write: a deletion that the nodes applied finishes in
// Reconcile, not on a read.
func TestServiceListIsReadOnly(t *testing.T) {
	h := newSnapshotHarness(t, false)
	created := h.create(portInput("edge-a", "", 2222, "10.0.0.5", 22))
	h.applyAll()
	if _, err := h.svc.Delete(context.Background(), created.Service.ID); err != nil {
		t.Fatal(err)
	}
	h.applyAll()
	saves := h.store.saves
	h.clock = h.clock.Add(time.Hour)
	for range 3 {
		page := h.page(ServiceListQuery{})
		if page.Total != 1 || page.Items[0].Status != ServiceStatusDeleting {
			t.Fatalf("list during deletion = %#v", page)
		}
		if view, err := h.svc.Get(context.Background(), created.Service.ID); err != nil || view.Status != ServiceStatusDeleting {
			t.Fatalf("get during deletion = %v %v", view.Status, err)
		}
	}
	if _, exists := h.store.services[created.Service.ID]; !exists || h.store.saves != saves {
		t.Fatal("a read advanced the deletion")
	}
	if err := h.svc.Reconcile(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, exists := h.store.services[created.Service.ID]; exists {
		t.Fatal("reconcile did not finish the applied deletion")
	}
	if page := h.page(ServiceListQuery{}); page.Total != 0 {
		t.Fatalf("finished deletion still listed: %#v", page)
	}
}

// Reconcile loads fresh facts only when the snapshot has something to
// advance.
func TestServiceReconcileSkipsWhenNothingIsPending(t *testing.T) {
	h := newSnapshotHarness(t, false)
	h.create(webInput("edge-a", "", "http://one.example.com", "http://10.0.0.8:8096"))
	h.applyAll()
	h.page(ServiceListQuery{})
	loads := h.agents.calls.Load()
	if err := h.svc.Reconcile(context.Background()); err != nil {
		t.Fatal(err)
	}
	if h.agents.calls.Load() != loads {
		t.Fatal("reconcile loaded facts with nothing pending")
	}
}

// agent_id matches the entry node only (R13); via_agent_id keeps the old
// "any path node" meaning.
func TestServiceListEntryOnlyAgentFilterAndViaAgent(t *testing.T) {
	h := newServiceCenterHarness(t)
	h.addSharedListener(9, "home", 9443)
	relayed := webInput("edge-a", "", "http://relayed.example.com", "http://198.51.100.20:8096")
	relayed.Name = "relayed"
	relayed.Routing = storage.ServiceRouting{PathMode: storage.ServicePathCustom, RelayLayers: [][]int{{9}}}
	h.create(relayed)
	direct := webInput("home", "", "http://direct.example.com", "http://10.0.0.9:8096")
	direct.Name = "direct"
	h.create(direct)
	h.applyAll()

	page, err := h.svc.ListPage(context.Background(), ServiceListQuery{AgentID: "home"})
	if err != nil {
		t.Fatal(err)
	}
	if pageNames(page) != "direct" || page.Total != 1 {
		t.Fatalf("agent_id=home = %s, want only the service entered on home", pageNames(page))
	}
	for _, item := range page.Items {
		if item.EntryAgentID != "home" {
			t.Fatalf("entry filter returned entry %s", item.EntryAgentID)
		}
	}
	via, err := h.svc.ListPage(context.Background(), ServiceListQuery{ViaAgentID: "home", Sort: "name"})
	if err != nil {
		t.Fatal(err)
	}
	if pageNames(via) != "direct,relayed" {
		t.Fatalf("via_agent_id=home = %s, want the relayed service too", pageNames(via))
	}
	entryA, err := h.svc.ListPage(context.Background(), ServiceListQuery{AgentID: "edge-a"})
	if err != nil || pageNames(entryA) != "relayed" {
		t.Fatalf("agent_id=edge-a = %s %v", pageNames(entryA), err)
	}
	both, err := h.svc.ListPage(context.Background(), ServiceListQuery{AgentID: "edge-a", ViaAgentID: "home"})
	if err != nil || pageNames(both) != "relayed" {
		t.Fatalf("agent_id=edge-a&via_agent_id=home = %s %v", pageNames(both), err)
	}
	byListener, err := h.svc.ListPage(context.Background(), ServiceListQuery{RelayListenerID: 9})
	if err != nil || pageNames(byListener) != "relayed" {
		t.Fatalf("relay_listener_id=9 = %s %v", pageNames(byListener), err)
	}
}

// via_agent_id matches the service side even when no path node lists it, so
// the node detail page keeps services the node only serves.
func TestServiceViaAgentMatchesServiceSideOnly(t *testing.T) {
	view := ServiceView{EntryAgentID: "edge-a", ServiceAgentID: "home"}
	if !serviceUsesAgent(view, "home") {
		t.Fatal("serviceUsesAgent ignores the service side")
	}
	if got := strings.Join(ServiceAgentIDs(view), ","); got != "edge-a,home" {
		t.Fatalf("ServiceAgentIDs = %s, want edge-a,home", got)
	}
	hop := ServiceView{EntryAgentID: "edge-a", Nodes: []ServiceNodeState{{AgentID: "edge-a"}, {AgentID: "relay-1"}}}
	if !serviceUsesAgent(hop, "relay-1") || serviceUsesAgent(hop, "home") {
		t.Fatal("serviceUsesAgent must match relay hops and nothing else")
	}
}

// RelayListenerIDs selects the services using any of the listeners, in one
// page; RelayListenerID alone keeps working and joins the list.
func TestServiceListRelayListenerIDsAnyOf(t *testing.T) {
	h := newServiceCenterHarness(t)
	h.addSharedListener(9, "home", 9443)
	h.addListener(storage.RelayListenerRow{ID: 11, AgentID: "home", Name: "second", ListenPort: 9444, PublicPort: 9444, PublicHost: "203.0.113.9"})
	add := func(name, host string, layers [][]int) {
		input := webInput("edge-a", "", "http://"+host, "http://198.51.100.20:8096")
		input.Name = name
		if layers != nil {
			input.Routing = storage.ServiceRouting{PathMode: storage.ServicePathCustom, RelayLayers: layers}
		}
		h.create(input)
	}
	add("via-9", "a.example.com", [][]int{{9}})
	add("via-11", "b.example.com", [][]int{{11}})
	add("via-both", "c.example.com", [][]int{{9}, {11}})
	add("direct", "d.example.com", nil)
	h.applyAll()

	for _, tc := range []struct {
		query ServiceListQuery
		want  string
	}{
		{ServiceListQuery{RelayListenerIDs: []int{9, 11}, Sort: "name"}, "via-11,via-9,via-both"},
		{ServiceListQuery{RelayListenerIDs: []int{11}, Sort: "name"}, "via-11,via-both"},
		{ServiceListQuery{RelayListenerIDs: []int{404}, Sort: "name"}, ""},
		{ServiceListQuery{RelayListenerID: 9, Sort: "name"}, "via-9,via-both"},
		{ServiceListQuery{RelayListenerID: 9, RelayListenerIDs: []int{11}, Sort: "name"}, "via-11,via-9,via-both"},
	} {
		page, err := h.svc.ListPage(context.Background(), tc.query)
		if err != nil || pageNames(page) != tc.want || page.Total != len(page.Items) {
			t.Fatalf("%+v = %s (total %d) %v, want %s", tc.query, pageNames(page), page.Total, err, tc.want)
		}
	}
}

// Counts follow every filter except kind; tag facets follow every filter
// except tag; Visible hides services before anything is counted.
func TestServiceListCountsFacetsAndVisibility(t *testing.T) {
	h := newServiceCenterHarness(t)
	add := func(input ServiceInput, name string, tags ...string) int {
		input.Name = name
		input.Tags = tags
		return h.create(input).Service.ID
	}
	add(webInput("edge-a", "", "http://media.example.com", "http://10.0.0.1:8096"), "media", "media", "home")
	add(webInput("edge-a", "", "http://books.example.com", "http://10.0.0.2:8096"), "books", "media", "books")
	add(portInput("edge-a", "", 2222, "10.0.0.3", 22), "ssh", "ops")
	hidden := add(webInput("edge-b", "", "http://other.example.com", "http://10.0.0.4:8096"), "other", "media")
	h.applyAll()
	h.fail("edge-b", "bind: address already in use")

	count := func(query ServiceListQuery) ServiceListPage {
		t.Helper()
		page, err := h.svc.ListPage(context.Background(), query)
		if err != nil {
			t.Fatal(err)
		}
		return page
	}
	wantCounts := func(label string, page ServiceListPage, all, web, port, attention int) {
		t.Helper()
		got := page.Counts
		if got["all"] != all || got[storage.ServiceKindWeb] != web || got[storage.ServiceKindPort] != port || got[ServiceStatusAttention] != attention {
			t.Fatalf("%s counts = %v, want all=%d web=%d port=%d attention=%d", label, got, all, web, port, attention)
		}
	}
	wantCounts("unfiltered", count(ServiceListQuery{}), 4, 3, 1, 1)
	wantCounts("kind=port keeps counts", count(ServiceListQuery{Kind: storage.ServiceKindPort}), 4, 3, 1, 1)
	wantCounts("tag=media", count(ServiceListQuery{Tag: "media"}), 3, 3, 0, 1)
	wantCounts("q=books", count(ServiceListQuery{Q: "books"}), 1, 1, 0, 0)
	wantCounts("status=attention", count(ServiceListQuery{Status: ServiceStatusAttention}), 1, 1, 0, 1)
	wantCounts("status=active", count(ServiceListQuery{Status: ServiceStatusActive}), 3, 2, 1, 0)
	wantCounts("agent_id=edge-b", count(ServiceListQuery{AgentID: "edge-b"}), 1, 1, 0, 1)
	wantCounts("no match", count(ServiceListQuery{Q: "zzz"}), 0, 0, 0, 0)

	facets := count(ServiceListQuery{Facets: []string{ServiceFacetTags}, Tag: "books", Kind: storage.ServiceKindWeb})
	tags := facets.Facets[ServiceFacetTags]
	if !reflect.DeepEqual(tags, map[string]int{"media": 3, "home": 1, "books": 1}) || pageNames(facets) != "books" {
		t.Fatalf("tag facets (web, tag excluded) = %v items %s", tags, pageNames(facets))
	}
	if page := count(ServiceListQuery{}); page.Facets != nil {
		t.Fatalf("facets returned without being requested: %v", page.Facets)
	}

	visible := func(view ServiceView) (bool, error) { return view.ID != hidden, nil }
	restricted := count(ServiceListQuery{Visible: visible, Facets: []string{ServiceFacetTags}})
	wantCounts("restricted", restricted, 3, 2, 1, 0)
	if restricted.Total != 3 || restricted.Facets[ServiceFacetTags]["media"] != 2 {
		t.Fatalf("restricted page = total %d facets %v", restricted.Total, restricted.Facets)
	}
	for _, item := range restricted.Items {
		if item.ID == hidden {
			t.Fatal("restricted list returned a hidden service")
		}
	}
	if _, err := h.svc.ListPage(context.Background(), ServiceListQuery{Visible: func(ServiceView) (bool, error) {
		return false, fmt.Errorf("visibility unavailable")
	}}); err == nil {
		t.Fatal("visibility errors are not reported")
	}

	// Paging boundaries.
	paged := count(ServiceListQuery{Sort: "name", PageSize: 2, Page: 2})
	if pageNames(paged) != "other,ssh" || paged.Total != 4 {
		t.Fatalf("page 2 = %s total %d", pageNames(paged), paged.Total)
	}
	if beyond := count(ServiceListQuery{PageSize: 2, Page: 1 << 30}); len(beyond.Items) != 0 || beyond.Total != 4 {
		t.Fatalf("page beyond the end = %#v", beyond)
	}
	if desc := count(ServiceListQuery{Sort: "-name"}); pageNames(desc) != "ssh,other,media,books" {
		t.Fatalf("sort -name = %s", pageNames(desc))
	}
}

// The host index returns what the linear certificate scan returned.
func TestCertificateHostIndexMatchesLinearScan(t *testing.T) {
	rows := []storage.ManagedCertificateRow{
		{ID: 1, Domain: "*.example.com", Enabled: true, Scope: "domain", Revision: 3},
		{ID: 2, Domain: "media.example.com", Enabled: true, Scope: "domain", Revision: 1},
		{ID: 3, Domain: "MEDIA.example.com", Enabled: true, Scope: "domain", Revision: 5, TargetAgentIDs: `["edge-a"]`},
		{ID: 4, Domain: "media.example.com", Enabled: false, Scope: "domain"},
		{ID: 5, Domain: "*.deep.example.com", Enabled: true, Scope: "domain"},
		{ID: 6, Domain: "203.0.113.7", Enabled: true, Scope: "ip"},
		{ID: 7, Domain: "*.example.com", Enabled: true, Scope: "domain", Revision: 9, TargetAgentIDs: `["edge-b"]`},
		{ID: 8, Domain: "[2001:db8::1]", Enabled: true, Scope: "ip"},
		{ID: 9, Domain: "*", Enabled: true, Scope: "domain"},
	}
	index := newCertificateHostIndex(rows)
	hosts := []string{"media.example.com", "Media.Example.com", "books.example.com", "a.b.example.com", "x.deep.example.com",
		"example.com", "203.0.113.7", "2001:db8::1", "[2001:db8::1]", "*.example.com", "unknown.test", ".example.com", ""}
	for _, agentID := range []string{"", "edge-a", "edge-b"} {
		for _, host := range hosts {
			for _, scope := range []string{"domain", "ip"} {
				want, _, wantFound := findBestManagedCertificateForHost(rows, agentID, host, scope)
				got, gotFound := index.best(agentID, host, scope)
				if wantFound != gotFound || want.ID != got.ID {
					t.Fatalf("agent %q host %q scope %s: index = %d/%v, scan = %d/%v", agentID, host, scope, got.ID, gotFound, want.ID, wantFound)
				}
			}
		}
	}
}

// The batch certificate usage must agree with a linear priority scan for
// each entry, including overlapping wildcards and exact matches.
func TestServicesUsingCertificatesMatchesPerCertificateScan(t *testing.T) {
	web := func(id int, url string) storage.Service {
		return storage.Service{ID: id, Name: fmt.Sprintf("s%d", id), Kind: storage.ServiceKindWeb, Enabled: true, EntryAgentID: "edge-a",
			Entry: storage.ServiceEntryPoint{FrontendURL: url}}
	}
	cutover := web(5, "https://new.example.com")
	cutover.State.Cutover = &storage.ServiceCutover{Previous: &storage.ServiceCutoverEntry{Config: web(0, "https://old.example.com")}}
	deleting := web(6, "https://media.example.com")
	deleting.State.Deletion = &storage.ServiceDeletion{Pending: true}
	services := []storage.Service{
		web(1, "https://media.example.com"), web(2, "https://books.example.com:8443/x"), web(3, "http://plain.example.com"),
		web(4, "https://203.0.113.7"), cutover, deleting, web(7, "https://[2001:db8::1]"), web(8, "https://a.b.example.com"),
		{ID: 9, Kind: storage.ServiceKindPort, Entry: storage.ServiceEntryPoint{Protocol: "tcp", ListenPort: 22}},
	}
	certs := []ManagedCertificate{
		{ID: 1, Domain: "*.example.com", Enabled: true, Scope: "domain"},
		{ID: 2, Domain: "media.example.com", Enabled: true, Status: "active"},
		{ID: 3, Domain: "MEDIA.EXAMPLE.COM", Enabled: true, Usage: "mixed"},
		{ID: 4, Domain: "media.example.com", Enabled: true, Usage: "relay_tunnel"},
		{ID: 5, Domain: "203.0.113.7", Enabled: true, Scope: "ip", TargetAgentIDs: []string{"edge-a"}},
		{ID: 6, Domain: "203.0.113.7", Enabled: true, Scope: "domain"},
		{ID: 7, Domain: "old.example.com", Enabled: true, Status: "active"},
		{ID: 8, Domain: "*.example.com", Enabled: false},
		{ID: 9, Domain: "2001:db8::1", Enabled: true, Scope: "ip", TargetAgentIDs: []string{"edge-a"}},
		{ID: 10, Domain: "*.b.example.com", Enabled: true},
	}
	batch := servicesUsingCertificates(services, certs)
	rows := make([]storage.ManagedCertificateRow, 0, len(certs))
	for _, cert := range certs {
		if cert.Usage != "relay_tunnel" {
			rows = append(rows, managedCertificateToRow(cert))
		}
	}
	for index, cert := range certs {
		want := []ServiceReference{}
		for _, svc := range services {
			for _, entry := range serviceRuntimeConfigs(svc) {
				host, ok := serviceHTTPSHost(entry.Entry.FrontendURL)
				if !ok {
					continue
				}
				scope := "domain"
				if isIPAddress(host) {
					scope = "ip"
				}
				if winner, _, ok := findBestManagedCertificateForHost(rows, entry.EntryAgentID, host, scope); ok && winner.ID == cert.ID {
					want = append(want, serviceReferenceOf(svc))
					break
				}
			}
		}
		if !reflect.DeepEqual(batch[index], want) {
			t.Fatalf("cert %d (%s): batch %v, scan %v", cert.ID, cert.Domain, batch[index], want)
		}
	}
}

// cloneService is a deep copy: equal, and nothing shared.
func TestCloneServiceIsDeepAndKeepsEntryTokens(t *testing.T) {
	enabled := true
	profile := 4
	original := storage.Service{
		ID: 3, Kind: storage.ServiceKindWeb, Name: "media", Tags: []string{"a"}, EntryToken: "secret-token",
		Entry:    storage.ServiceEntryPoint{FrontendURL: "https://media.example.com", HTTP3Enabled: &enabled, SNIHosts: []string{"x"}},
		Backends: []storage.ServiceBackend{{URL: "http://10.0.0.1"}},
		Routing:  storage.ServiceRouting{RelayLayers: [][]int{{1, 2}, {3}}},
		Options: storage.ServiceOptions{BasicAuth: &storage.HTTPBasicAuth{Enabled: true, Users: []storage.HTTPBasicAuthUser{{Username: "u", PasswordHash: "h"}}},
			LegacyUnmapped: map[string]json.RawMessage{"k": json.RawMessage(`{"a":1}`)}},
		EgressProfileID: &profile,
		State: storage.ServiceState{Cutover: &storage.ServiceCutover{RequiredRevision: map[string]int{"a": 1},
			Previous: &storage.ServiceCutoverEntry{EntryToken: "prev", Config: storage.Service{EntryToken: "prev-config", Tags: []string{"p"}}}}},
	}
	clone := cloneService(original)
	if !reflect.DeepEqual(clone, original) {
		t.Fatalf("clone differs:\n%#v\n%#v", clone, original)
	}
	clone.Tags[0] = "changed"
	clone.Entry.SNIHosts[0] = "changed"
	*clone.Entry.HTTP3Enabled = false
	clone.Routing.RelayLayers[0][0] = 99
	clone.Options.BasicAuth.Users[0].PasswordHash = "changed"
	clone.Options.LegacyUnmapped["k"][0] = 'X'
	*clone.EgressProfileID = 9
	clone.State.Cutover.RequiredRevision["a"] = 7
	clone.State.Cutover.Previous.Config.Tags[0] = "changed"
	if original.Tags[0] != "a" || original.Entry.SNIHosts[0] != "x" || !*original.Entry.HTTP3Enabled || original.Routing.RelayLayers[0][0] != 1 ||
		original.Options.BasicAuth.Users[0].PasswordHash != "h" || original.Options.LegacyUnmapped["k"][0] != '{' || *original.EgressProfileID != 4 ||
		original.State.Cutover.RequiredRevision["a"] != 1 || original.State.Cutover.Previous.Config.Tags[0] != "p" {
		t.Fatalf("clone shares memory with the original: %#v", original)
	}
}

func TestServiceSearchTextMatchesPerValueSearch(t *testing.T) {
	view := ServiceView{Service: storage.Service{ID: 12, Name: "Media", EntryAgentID: "edge-a", Tags: []string{"Home"},
		Entry:    storage.ServiceEntryPoint{FrontendURL: "https://media.example.com", ListenPort: 8443, SNIHosts: []string{"sni.example.com"}},
		Backends: []storage.ServiceBackend{{URL: "http://10.0.0.8:8096"}, {Host: "backend.lan"}}}}
	for _, q := range []string{"media", "12", "edge-a", "home", "8443", "sni.example", "10.0.0.8", "backend.lan"} {
		if !serviceMatchesQuery(view, q) {
			t.Fatalf("q=%s did not match", q)
		}
	}
	// No match across two values.
	for _, q := range []string{"mediahttps", "edge-a12", "nothing"} {
		if serviceMatchesQuery(view, q) {
			t.Fatalf("q=%s matched", q)
		}
	}
	views := []ServiceView{{Service: storage.Service{ID: 2, Name: "b"}}, {Service: storage.Service{ID: 1, Name: "B"}}, {Service: storage.Service{ID: 3, Name: "a"}}}
	sortServiceViews(views, "name")
	ids := []int{}
	for _, item := range views {
		ids = append(ids, item.ID)
	}
	// Case-insensitive name order; equal names keep their order (stable).
	if !reflect.DeepEqual(ids, []int{3, 2, 1}) {
		t.Fatalf("sort by name = %v", ids)
	}
}
