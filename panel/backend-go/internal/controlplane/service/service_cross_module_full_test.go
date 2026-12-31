package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

// Cross-module references to services on the real store (full tier).

func newCrossModuleStore(t *testing.T) (*storage.GormStore, context.Context) {
	t.Helper()
	if testing.Short() {
		t.Skip("SQLite-backed cross-module scenarios run in the full test tier")
	}
	t.Parallel()
	store, err := newServiceSQLiteStore(t, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	ctx := WithSystemMutationPrincipal(context.Background(), "system:test")
	if err := store.EnsureServicesSchema(ctx); err != nil {
		t.Fatal(err)
	}
	return store, ctx
}

func saveTestServices(t *testing.T, ctx context.Context, store *storage.GormStore, services ...storage.Service) {
	t.Helper()
	for _, service := range services {
		if service.UpdatedAt == "" {
			service.UpdatedAt = "2026-12-17T00:00:00Z"
		}
		if err := store.SaveService(ctx, service); err != nil {
			t.Fatal(err)
		}
	}
}

func testWebService(id int, name, agentID, frontendURL string) storage.Service {
	return storage.Service{
		ID: id, Name: name, Kind: storage.ServiceKindWeb, EntryAgentID: agentID, Enabled: true,
		Entry:    storage.ServiceEntryPoint{FrontendURL: frontendURL},
		Backends: []storage.ServiceBackend{{URL: "http://127.0.0.1:8096"}},
		Routing:  storage.ServiceRouting{PathMode: storage.ServicePathDirect},
	}
}

// Traffic reported per runtime entry is filed under the service scope, can
// be queried by service, continues the migrated history, and goes with the
// service when it is deleted.
func TestTrafficIngestQueryAndCascadeUseServiceScope(t *testing.T) {
	store, ctx := newCrossModuleStore(t)
	saveTestServices(t, ctx, store, testWebService(7, "Media", "local", "http://media.example.com"))
	now := time.Date(2026, 12, 17, 10, 30, 0, 0, time.UTC)
	traffic := NewTrafficService(TrafficServiceConfig{Enabled: true, Now: func() time.Time { return now }}, store)
	// History migrated from the rule era (service scope, same ID).
	if err := store.IncrementTrafficBuckets(ctx, storage.TrafficDelta{
		AgentID: "local", ScopeType: storage.ServiceTrafficScopeType, ScopeID: "7",
		BucketStart: now.Add(-time.Hour), RXBytes: 1000, TXBytes: 0,
	}); err != nil {
		t.Fatal(err)
	}
	stats := AgentStats{"traffic": map[string]any{
		"http_rules": map[string]any{
			"7":  map[string]any{"rx_bytes": float64(300), "tx_bytes": float64(0)},
			"99": map[string]any{"rx_bytes": float64(5000), "tx_bytes": float64(0)}, // not a service entry
		},
	}}
	if err := traffic.IngestHeartbeat(ctx, "local", stats); err != nil {
		t.Fatal(err)
	}
	summary, err := traffic.Summary(ctx, "local")
	if err != nil {
		t.Fatal(err)
	}
	if len(summary.Services) != 1 || summary.Services[0].ScopeType != storage.ServiceTrafficScopeType ||
		summary.Services[0].ScopeID != "7" || summary.Services[0].RXBytes != 1300 {
		t.Fatalf("service traffic breakdown = %+v", summary.Services)
	}
	// Legacy scope names in a query resolve to the service scope.
	points, err := traffic.Trend(ctx, TrafficTrendQuery{AgentID: "local", ScopeType: "http_rule", ScopeID: "7", Granularity: "hour",
		From: now.Add(-3 * time.Hour).Format(time.RFC3339), To: now.Add(time.Hour).Format(time.RFC3339)})
	if err != nil {
		t.Fatal(err)
	}
	total := uint64(0)
	for _, point := range points {
		if point.ScopeType != storage.ServiceTrafficScopeType {
			t.Fatalf("trend point scope %q", point.ScopeType)
		}
		total += point.RXBytes
	}
	if total != 1300 {
		t.Fatalf("service trend rx = %d, want 1300", total)
	}
	if _, found, err := store.GetTrafficCursor(ctx, "local", "http_rule", "7"); err != nil || found {
		t.Fatalf("rule-era cursor written found=%v err=%v", found, err)
	}

	if err := store.DeleteService(ctx, 7); err != nil {
		t.Fatal(err)
	}
	summary, err = traffic.Summary(ctx, "local")
	if err != nil {
		t.Fatal(err)
	}
	if len(summary.Services) != 0 {
		t.Fatalf("deleted service kept traffic: %+v", summary.Services)
	}
	if _, found, err := store.GetTrafficCursor(ctx, "local", storage.ServiceTrafficScopeType, "7"); err != nil || found {
		t.Fatalf("deleted service kept its raw cursor found=%v err=%v", found, err)
	}
}

// A relay listener used by services cannot be disabled or deleted; the
// refusal names the services.
func TestRelayListenerRefusalListsServices(t *testing.T) {
	store, ctx := newCrossModuleStore(t)
	listener := storage.RelayListenerRow{ID: 9, AgentID: "local", Name: "shared", ListenHost: "0.0.0.0", ListenPort: 9443,
		PublicHost: "203.0.113.9", PublicPort: 9443, Enabled: true, TLSMode: "pin_or_ca", TransportMode: "tls_tcp", BindHostsJSON: `["0.0.0.0"]`}
	if err := store.SaveRelayListeners(ctx, "local", []storage.RelayListenerRow{listener}); err != nil {
		t.Fatal(err)
	}
	web := testWebService(7, "Media", "local", "http://media.example.com")
	web.Routing = storage.ServiceRouting{PathMode: storage.ServicePathCustom, RelayLayers: [][]int{{9}}}
	saveTestServices(t, ctx, store, web)

	relays := NewRelayListenerService(config.Config{LocalAgentID: "local", EnableLocalAgent: true}, store)
	_, err := relays.Delete(ctx, "local", 9)
	var refErr *ServiceReferenceError
	if !errors.As(err, &refErr) || !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("delete of a used listener = %v", err)
	}
	if len(refErr.Services) != 1 || refErr.Services[0].ID != 7 || refErr.Services[0].Name != "Media" || !strings.Contains(err.Error(), "Media (#7)") {
		t.Fatalf("refusal services = %+v (%v)", refErr.Services, err)
	}
	if rows, _ := store.ListRelayListeners(ctx, "local"); len(rows) != 1 {
		t.Fatalf("refused delete removed the listener: %+v", rows)
	}
}

// The certificate list shows which services use each certificate.
func TestCertificateListShowsServiceUsage(t *testing.T) {
	store, ctx := newCrossModuleStore(t)
	saveTestServices(t, ctx, store,
		testWebService(7, "Media", "local", "https://media.example.com"),
		testWebService(8, "Plain", "local", "http://plain.example.com"),
	)
	if err := store.SaveManagedCertificates(ctx, []storage.ManagedCertificateRow{{
		ID: 3, Domain: "media.example.com", Enabled: true, Scope: "domain", IssuerMode: "local_http01",
		TargetAgentIDs: `["local"]`, Status: "active", Usage: "https", CertificateType: "acme",
	}}); err != nil {
		t.Fatal(err)
	}
	certs := NewCertificateService(config.Config{LocalAgentID: "local", EnableLocalAgent: true}, store)
	page, _, err := certs.ListPage(ctx, ListQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if len(page) != 1 || len(page[0].UsedByServices) != 1 || page[0].UsedByServices[0].ID != 7 || page[0].UsedByServices[0].Name != "Media" {
		t.Fatalf("certificate usage = %+v", page)
	}
}

// Alert deliveries name the services their node or certificate affects.
func TestAlertDeliveriesNameAffectedServices(t *testing.T) {
	store, ctx := newCrossModuleStore(t)
	saveTestServices(t, ctx, store,
		testWebService(7, "Media", "edge-a", "https://media.example.com"),
		testWebService(8, "Other", "edge-b", "http://other.example.com"),
	)
	if err := store.SaveManagedCertificates(ctx, []storage.ManagedCertificateRow{{
		ID: 3, Domain: "media.example.com", Enabled: true, Scope: "domain", IssuerMode: "local_http01",
		TargetAgentIDs: `["edge-a"]`, Status: "active", Usage: "https", CertificateType: "acme",
	}}); err != nil {
		t.Fatal(err)
	}
	for _, row := range []storage.AlertDeliveryRow{
		{ChannelID: "c1", EventType: AlertEventNodeOffline, TargetID: "edge-a", Status: "sent", CreatedAt: time.Now().UTC()},
		{ChannelID: "c1", EventType: AlertEventCertExpiring, TargetID: "3", Status: "sent", CreatedAt: time.Now().UTC().Add(time.Second)},
	} {
		if _, err := store.RecordAlertDelivery(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	alerts := NewAlertService(store, nil, AlertServiceOptions{})
	t.Cleanup(func() { _ = alerts.Close() })
	deliveries, err := alerts.ListDeliveries(ctx, AlertDeliveryQuery{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	byEvent := map[string][]ServiceReference{}
	for _, delivery := range deliveries {
		byEvent[delivery.EventType] = delivery.AffectedServices
	}
	for _, event := range []string{AlertEventNodeOffline, AlertEventCertExpiring} {
		if refs := byEvent[event]; len(refs) != 1 || refs[0].ID != 7 {
			t.Fatalf("%s affected services = %+v", event, refs)
		}
	}
}

// cascadeStore deletes a service on the Nth fact load after arm, standing in
// for a concurrent cascade (plugin uninstall, node deletion) that runs
// between planning and the commit of a service write.
type cascadeStore struct {
	*storage.GormStore
	armed    bool
	loads    int
	deleteAt int
	id       int
	deleted  bool
}

func (s *cascadeStore) ListEgressProfiles(ctx context.Context) ([]storage.EgressProfileRow, error) {
	if s.armed {
		s.loads++
		if s.loads == s.deleteAt && !s.deleted {
			if err := s.GormStore.DeleteService(ctx, s.id); err != nil {
				return nil, err
			}
			s.deleted = true
		}
	}
	return s.GormStore.ListEgressProfiles(ctx)
}

// A replace (PUT) planned from a row that a concurrent cascade deleted is
// refused in the commit transaction: the deleted service is not written
// back and no quota is consumed for it.
func TestServiceCenterUpdateDoesNotResurrectConcurrentlyDeletedService(t *testing.T) {
	store, ctx := newCrossModuleStore(t)
	agents := &scAgents{agents: map[string]AgentSummary{"local": {ID: "local", Name: "local", IsLocal: true, Status: "online"}}}
	svc := NewServiceService(config.Config{LocalAgentID: "local", EnableLocalAgent: true}, ServiceServiceDeps{Store: store, Agents: agents})
	input := webInput("local", "", "http://cascade.example.com", "http://127.0.0.1:8096")
	input.Routing = storage.ServiceRouting{PathMode: storage.ServicePathDirect}
	created, err := svc.Create(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	quotaBefore, err := store.ListQuotaUsage(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// On the fast path (single loadFacts), ListServices reads the stored row
	// first; the cascade deletes it during ListEgressProfiles before the commit
	// transaction runs.
	cascade := &cascadeStore{GormStore: store, armed: true, deleteAt: 1, id: created.Service.ID}
	svc.store = cascade
	stored, _, _ := store.GetService(ctx, created.Service.ID)
	update := serviceInputFromService(stored)
	update.Backends = []storage.ServiceBackend{{URL: "http://127.0.0.1:8097"}}
	_, err = svc.Update(ctx, created.Service.ID, update)
	if !cascade.deleted {
		t.Fatalf("the cascade did not run (fact loads %d)", cascade.loads)
	}
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("update of a concurrently deleted service = %v, want conflict", err)
	}
	if _, found, err := store.GetService(ctx, created.Service.ID); err != nil || found {
		t.Fatalf("deleted service was written back found=%v err=%v", found, err)
	}
	quotaAfter, err := store.ListQuotaUsage(ctx)
	if err != nil {
		t.Fatal(err)
	}
	sum := func(rows []storage.QuotaUsageRow) int64 {
		total := int64(0)
		for _, row := range rows {
			if row.Metric == "rule_count" {
				total += row.Current
			}
		}
		return total
	}
	if sum(quotaAfter) > sum(quotaBefore) {
		t.Fatalf("quota consumed for the deleted service: before %+v after %+v", quotaBefore, quotaAfter)
	}
}

// The commit guard compares the stored row inside the revision
// transaction: a concurrent change between plan and commit is a conflict.
func TestServiceCenterCommitRejectsStaleExpectedRow(t *testing.T) {
	store, ctx := newCrossModuleStore(t)
	agents := &scAgents{agents: map[string]AgentSummary{"local": {ID: "local", Name: "local", IsLocal: true, Status: "online"}}}
	svc := NewServiceService(config.Config{LocalAgentID: "local", EnableLocalAgent: true}, ServiceServiceDeps{Store: store, Agents: agents})
	input := webInput("local", "", "http://stale.example.com", "http://127.0.0.1:8096")
	input.Routing = storage.ServiceRouting{PathMode: storage.ServicePathDirect}
	created, err := svc.Create(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	stale, _, _ := store.GetService(ctx, created.Service.ID)
	current := cloneService(stale)
	current.UpdatedAt = "2099-01-01T00:00:00Z"
	if err := store.SaveService(ctx, current); err != nil {
		t.Fatal(err)
	}
	next := cloneService(stale)
	next.Backends = []storage.ServiceBackend{{URL: "http://127.0.0.1:8097"}}
	_, err = svc.commitService(ctx, &stale, next, serviceCommit{
		Kind: "service.update", Request: map[string]any{"id": stale.ID}, Targets: []string{"local"},
		Prepare: func(revisions map[string]int64) []storage.Service {
			stamped := cloneService(next)
			stampServiceRevision(&stamped, revisions)
			return []storage.Service{stamped}
		},
	})
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("commit from a stale row = %v, want conflict", err)
	}
	if got, _, _ := store.GetService(ctx, created.Service.ID); got.Backends[0].URL != "http://127.0.0.1:8096" {
		t.Fatalf("stale commit was written: %+v", got.Backends)
	}

	// A deleted row is never resurrected by a commit.
	if err := store.DeleteService(ctx, created.Service.ID); err != nil {
		t.Fatal(err)
	}
	_, err = svc.commitService(ctx, &current, next, serviceCommit{
		Kind: "service.update", Request: map[string]any{"id": stale.ID, "n": 2}, Targets: []string{"local"},
		Prepare: func(revisions map[string]int64) []storage.Service {
			stamped := cloneService(next)
			stampServiceRevision(&stamped, revisions)
			return []storage.Service{stamped}
		},
	})
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("commit for a deleted row = %v, want conflict", err)
	}
	if _, found, _ := store.GetService(ctx, created.Service.ID); found {
		t.Fatal("deleted service was resurrected by a commit")
	}
}

// The rule-shaped plugin API cannot update a service in an entry cutover:
// it would silently drop the previous entry.
func TestRuleAPIUpdateDuringCutoverIsRefused(t *testing.T) {
	store, ctx := newCrossModuleStore(t)
	rules := NewServiceHTTPRuleAPI(config.Config{LocalAgentID: "local", EnableLocalAgent: true}, store)
	frontend := "http://cutover-rule.example.com"
	backends := []HTTPRuleBackend{{URL: "http://127.0.0.1:8096"}}
	created, err := rules.Create(ctx, "local", HTTPRuleInput{FrontendURL: &frontend, Backends: &backends})
	if err != nil {
		t.Fatal(err)
	}
	service, found, err := store.GetService(ctx, created.ID)
	if err != nil || !found {
		t.Fatalf("created service found=%v err=%v", found, err)
	}
	previous := cloneService(service)
	previous.EntryAgentID = "edge-old"
	service.State.Cutover = &storage.ServiceCutover{Mode: "parallel", Previous: &storage.ServiceCutoverEntry{Config: previous}}
	if err := store.SaveService(ctx, service); err != nil {
		t.Fatal(err)
	}
	changed := "http://127.0.0.1:8097"
	nextBackends := []HTTPRuleBackend{{URL: changed}}
	if _, err := rules.Update(ctx, "local", created.ID, HTTPRuleInput{FrontendURL: &frontend, Backends: &nextBackends}); !errors.Is(err, ErrConflict) {
		t.Fatalf("rule update during cutover = %v, want conflict", err)
	}
	stored, _, _ := store.GetService(ctx, created.ID)
	if stored.State.Cutover == nil || stored.Backends[0].URL == changed {
		t.Fatalf("cutover service changed by the rule API: %+v", stored)
	}
}

// A published HTTP entry joins the plugin lifecycle revision. The nested
// writer must lock the prepared policy catalog without starting a second
// transaction, and the entry must roll back with the outer operation.
func TestPluginPublishRuleJoinsPolicyCatalogTransaction(t *testing.T) {
	store, ctx := newCrossModuleStore(t)
	if err := store.EnsureAgentPluginPolicyCatalog(ctx, "local"); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{LocalAgentID: "local", EnableLocalAgent: true}
	var entryID int
	err := store.WithRevisionMutation(ctx, func(tx *storage.GormStore) (storage.RevisionMutationDecision, error) {
		svc := &PluginService{cfg: cfg, store: tx, revisionMutation: true, revisionNumbers: map[string]int64{"local": 17}, now: time.Now}
		rules, err := svc.pluginPublishRuleService()
		if err != nil {
			return storage.RevisionMutationDecision{}, err
		}
		frontend := "http://plugin-entry.example.com"
		backends := []HTTPRuleBackend{{URL: "http://127.0.0.1:8096"}}
		created, err := rules.Create(ctx, "local", HTTPRuleInput{FrontendURL: &frontend, Backends: &backends})
		if err != nil {
			return storage.RevisionMutationDecision{}, err
		}
		entryID = created.ID
		frontend = "http://updated-entry.example.com"
		updated, err := rules.Update(ctx, "local", entryID, HTTPRuleInput{FrontendURL: &frontend})
		if err != nil {
			return storage.RevisionMutationDecision{}, err
		}
		if updated.FrontendURL != frontend || updated.Revision != 17 {
			t.Errorf("nested update did not join the plugin revision: %+v", updated)
		}
		return storage.RevisionMutationDecision{RollbackResources: true}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, found, err := store.GetService(ctx, entryID); err != nil || found || entryID == 0 {
		t.Fatalf("rolled back entry %d found=%v err=%v", entryID, found, err)
	}
}
