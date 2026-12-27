package service

import (
	"context"
	"reflect"
	"sync/atomic"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

// pkiCountingStore counts the canonical PKI state loads of the relay reads.
type pkiCountingStore struct {
	*storage.GormStore
	pkiLoads  *atomic.Int64
	agentList *atomic.Int64
}

func (s pkiCountingStore) LoadPKICanonicalState(ctx context.Context) (storage.PKICanonicalState, error) {
	s.pkiLoads.Add(1)
	return s.GormStore.LoadPKICanonicalState(ctx)
}

func (s pkiCountingStore) ListAgents(ctx context.Context) ([]storage.AgentRow, error) {
	s.agentList.Add(1)
	return s.GormStore.ListAgents(ctx)
}

type relayListFixture struct {
	svc       *relayService
	pkiLoads  *atomic.Int64
	agentList *atomic.Int64
}

// newRelayListFixture seeds two nodes with five listeners:
//
//	1 alpha  edge-a  relay-1.example:7001  enabled   [hk]
//	2 bravo  edge-a  relay-2.example:7002  disabled  [jp]       (service 41)
//	3 charlie edge-b relay-3.example:7003  enabled   [hk, gold] (service 42)
//	4 delta  edge-b  (no public host):7004 enabled   []
//	5 echo   edge-b  relay-5.example:7005  enabled   [jp]
func newRelayListFixture(t *testing.T) relayListFixture {
	t.Helper()
	store, err := newServiceSQLiteStore(t, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	ctx := context.Background()
	for _, agent := range []storage.AgentRow{
		{ID: "edge-a", Name: "Tokyo edge", AgentToken: "edge-a-token"},
		{ID: "edge-b", Name: "Berlin edge", AgentToken: "edge-b-token"},
	} {
		if err := store.SaveAgent(ctx, agent); err != nil {
			t.Fatal(err)
		}
	}
	managed41, managed42 := 41, 42
	row := func(id int, agentID, name, publicHost string, enabled bool, tags string, managed *int) storage.RelayListenerRow {
		return storage.RelayListenerRow{
			ID: id, AgentID: agentID, Name: name, BindHostsJSON: `["0.0.0.0"]`, ListenHost: "0.0.0.0", ListenPort: 7000 + id,
			PublicHost: publicHost, PublicPort: 7000 + id, Enabled: enabled, TLSMode: "pin_or_ca", TransportMode: "tls_tcp",
			ObfsMode: "off", PinSetJSON: `[]`, TrustedCACertificateIDs: `[]`, TagsJSON: tags, ManagedByServiceID: managed, Revision: 1,
		}
	}
	if err := store.SaveRelayListeners(ctx, "edge-a", []storage.RelayListenerRow{
		row(1, "edge-a", "alpha", "relay-1.example", true, `["hk"]`, nil),
		row(2, "edge-a", "bravo", "relay-2.example", false, `["jp"]`, &managed41),
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveRelayListeners(ctx, "edge-b", []storage.RelayListenerRow{
		row(3, "edge-b", "charlie", "relay-3.example", true, `["hk","gold"]`, &managed42),
		row(4, "edge-b", "delta", "", true, `[]`, nil),
		row(5, "edge-b", "echo", "relay-5.example", true, `["jp"]`, nil),
	}); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{EnableLocalAgent: true, LocalAgentID: "local", LocalAgentName: "local"}
	counting := pkiCountingStore{GormStore: store, pkiLoads: &atomic.Int64{}, agentList: &atomic.Int64{}}
	return relayListFixture{svc: NewRelayListenerService(cfg, counting), pkiLoads: counting.pkiLoads, agentList: counting.agentList}
}

func relayIDs(listeners []RelayListener) []int {
	ids := make([]int, 0, len(listeners))
	for _, listener := range listeners {
		ids = append(ids, listener.ID)
	}
	return ids
}

func intsPtr(value int) *int { return &value }

// GET /relay-listeners filters (including ownership, exclude_ids and the
// "#id=N" search) apply before sort, total and paging.
func TestRelayListPageFiltersSortAndTotals(t *testing.T) {
	f := newRelayListFixture(t)
	ctx := context.Background()
	enabled := true
	for _, tc := range []struct {
		name  string
		query ListQuery
		ids   []int
		total int
	}{
		{"default order", ListQuery{}, []int{1, 2, 3, 4, 5}, 5},
		{"sort by name desc", ListQuery{Sort: "-name"}, []int{5, 4, 3, 2, 1}, 5},
		{"sort by agent name then id", ListQuery{Sort: "agent_name"}, []int{3, 4, 5, 1, 2}, 5},
		{"sort by port desc", ListQuery{Sort: "-port"}, []int{5, 4, 3, 2, 1}, 5},
		{"unknown sort keeps order", ListQuery{Sort: "nope"}, []int{1, 2, 3, 4, 5}, 5},
		{"ownership manual", ListQuery{Ownership: "manual"}, []int{1, 4, 5}, 3},
		{"ownership service_managed", ListQuery{Ownership: "service_managed"}, []int{2, 3}, 2},
		{"ownership managed alias", ListQuery{Ownership: "managed"}, []int{2, 3}, 2},
		{"exclude ids", ListQuery{ExcludeIDs: []int{1, 3}}, []int{2, 4, 5}, 3},
		{"exact id", ListQuery{Q: "#id=4"}, []int{4}, 1},
		{"malformed exact id matches nothing", ListQuery{Q: "#id=x"}, []int{}, 0},
		{"search by node name", ListQuery{Q: "berlin"}, []int{3, 4, 5}, 3},
		{"combined filters", ListQuery{AgentID: "edge-b", Enabled: &enabled, Tags: []string{"jp", "gold"}, Ownership: "manual"}, []int{5}, 1},
		{"page 2 of size 2 sorted desc", ListQuery{Sort: "-id", Page: 2, PageSize: 2}, []int{3, 2}, 5},
		{"page out of range", ListQuery{Page: 9, PageSize: 2}, []int{}, 5},
		{"empty result", ListQuery{Q: "nothing-matches"}, []int{}, 0},
	} {
		page, meta, err := f.svc.ListPage(ctx, tc.query)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got := relayIDs(page); !reflect.DeepEqual(got, tc.ids) || meta.Total != tc.total {
			t.Fatalf("%s: ids %v total %d, want %v total %d", tc.name, got, meta.Total, tc.ids, tc.total)
		}
	}
	if _, _, err := f.svc.ListPage(ctx, ListQuery{AgentID: "missing"}); err == nil {
		t.Fatal("unknown agent_id must fail")
	}
}

// One list read loads the PKI canonical state once, whatever the number of
// listeners, and one agent list (for the node names).
func TestRelayListLoadsPKIStateOncePerRead(t *testing.T) {
	f := newRelayListFixture(t)
	ctx := context.Background()
	for name, read := range map[string]func() error{
		"ListPage": func() error { _, _, err := f.svc.ListPage(ctx, ListQuery{}); return err },
		"List":     func() error { _, err := f.svc.List(ctx, "edge-b"); return err },
		"Options":  func() error { _, err := f.svc.Options(ctx, RelayListenerOptionsQuery{}); return err },
	} {
		f.pkiLoads.Store(0)
		f.agentList.Store(0)
		if err := read(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := f.pkiLoads.Load(); got > 1 {
			t.Fatalf("%s loaded the PKI state %d times", name, got)
		}
		if got := f.agentList.Load(); got > 1 {
			t.Fatalf("%s listed all agents %d times", name, got)
		}
	}
	// A per-node read checks the node with a single-row lookup.
	f.agentList.Store(0)
	if _, err := f.svc.List(ctx, "edge-b"); err != nil {
		t.Fatal(err)
	}
	if got := f.agentList.Load(); got != 0 {
		t.Fatalf("per-node list loaded every agent %d times", got)
	}
	if _, err := f.svc.List(ctx, "missing"); err == nil {
		t.Fatal("unknown node must fail")
	}
}

func optionIDs(items []RelayListenerOption) []int {
	ids := make([]int, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.ID)
	}
	return ids
}

// GET /relay-listeners/options: search over id, name, host, port, node name
// and tags; agent, enabled, tag, exclude and ids filters; sort; paging;
// ids_only; visibility.
func TestRelayListenerOptions(t *testing.T) {
	f := newRelayListFixture(t)
	ctx := context.Background()
	disabled := false
	for _, tc := range []struct {
		name  string
		query RelayListenerOptionsQuery
		ids   []int
		total int
	}{
		{"all, sorted by id", RelayListenerOptionsQuery{}, []int{1, 2, 3, 4, 5}, 5},
		{"search by id", RelayListenerOptionsQuery{Q: "3"}, []int{3}, 1},
		{"search by #id", RelayListenerOptionsQuery{Q: "#5"}, []int{5}, 1},
		{"exact id", RelayListenerOptionsQuery{Q: "#id=2"}, []int{2}, 1},
		{"search by name", RelayListenerOptionsQuery{Q: "CHAR"}, []int{3}, 1},
		{"search by host", RelayListenerOptionsQuery{Q: "relay-5.example"}, []int{5}, 1},
		{"search by host:port", RelayListenerOptionsQuery{Q: "relay-1.example:7001"}, []int{1}, 1},
		{"search by port", RelayListenerOptionsQuery{Q: "7004"}, []int{4}, 1},
		{"search by node name", RelayListenerOptionsQuery{Q: "tokyo"}, []int{1, 2}, 2},
		{"search by tag", RelayListenerOptionsQuery{Q: "gold"}, []int{3}, 1},
		{"agent filter", RelayListenerOptionsQuery{AgentID: "edge-a"}, []int{1, 2}, 2},
		{"download excludes self, managed and wildcard before paging", RelayListenerOptionsQuery{DownloadForAgent: "edge-a", PageSize: 1}, []int{5}, 1},
		{"download honors visibility", RelayListenerOptionsQuery{DownloadForAgent: "edge-b", Visible: func(listener RelayListener) (bool, error) { return listener.ID != 1, nil }}, []int{}, 0},
		{"enabled filter", RelayListenerOptionsQuery{Enabled: &disabled}, []int{2}, 1},
		{"tag filter, any of", RelayListenerOptionsQuery{Tags: []string{"jp", "gold"}}, []int{2, 3, 5}, 3},
		{"tag filter is exact", RelayListenerOptionsQuery{Tags: []string{"g"}}, []int{}, 0},
		{"tag with search", RelayListenerOptionsQuery{Tags: []string{"hk"}, Q: "berlin"}, []int{3}, 1},
		{"exclude ids", RelayListenerOptionsQuery{ExcludeIDs: []int{2, 5}}, []int{1, 3, 4}, 3},
		{"resolve ids", RelayListenerOptionsQuery{IDs: []int{5, 99, 1}}, []int{1, 5}, 2},
		{"sort by name desc", RelayListenerOptionsQuery{Sort: "-name"}, []int{5, 4, 3, 2, 1}, 5},
		{"paging", RelayListenerOptionsQuery{Page: 2, PageSize: 2}, []int{3, 4}, 5},
		{"page past the end", RelayListenerOptionsQuery{Page: 4, PageSize: 2}, []int{}, 5},
		{"visibility", RelayListenerOptionsQuery{Visible: func(listener RelayListener) (bool, error) { return listener.AgentID == "edge-b", nil }}, []int{3, 4, 5}, 3},
	} {
		page, err := f.svc.Options(ctx, tc.query)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got := optionIDs(page.Items); !reflect.DeepEqual(got, tc.ids) || page.Total != tc.total {
			t.Fatalf("%s: ids %v total %d, want %v total %d", tc.name, got, page.Total, tc.ids, tc.total)
		}
	}

	page, err := f.svc.Options(ctx, RelayListenerOptionsQuery{Q: "delta"})
	if err != nil || len(page.Items) != 1 {
		t.Fatalf("delta option = %+v %v", page, err)
	}
	if got, want := page.Items[0], (RelayListenerOption{ID: 4, Name: "delta", AgentID: "edge-b", AgentName: "Berlin edge", Host: "0.0.0.0", Port: 7004, Enabled: true, Status: "active", Tags: []string{}}); !reflect.DeepEqual(got, want) {
		t.Fatalf("option row = %+v, want %+v", got, want)
	}
	page, _ = f.svc.Options(ctx, RelayListenerOptionsQuery{IDs: []int{2}})
	if page.Items[0].Status != "disabled" || page.Items[0].Host != "relay-2.example" || page.Items[0].AgentName != "Tokyo edge" {
		t.Fatalf("disabled option = %+v", page.Items[0])
	}

	page, err = f.svc.Options(ctx, RelayListenerOptionsQuery{PageSize: 1000})
	if err != nil || page.PageSize != MaxRelayListenerOptionsPageSize || page.Page != 1 {
		t.Fatalf("page size cap = %+v %v", page, err)
	}
	page, err = f.svc.Options(ctx, RelayListenerOptionsQuery{Tags: []string{"hk", "jp"}, ExcludeIDs: []int{1}, IDsOnly: true})
	if err != nil || !reflect.DeepEqual(page.IDs, []int{2, 3, 5}) || page.Total != 3 || page.Truncated || page.Items != nil {
		t.Fatalf("ids_only = %+v %v", page, err)
	}
}

// Relay listener writes publish to the read-model invalidation bus.
func TestRelayListenerMutationsInvalidateReadModels(t *testing.T) {
	f := newRelayListFixture(t)
	before := DefaultInvalidationBus().Generation()
	_, _ = f.svc.Delete(context.Background(), "edge-a", 1)
	if DefaultInvalidationBus().Generation() == before {
		t.Fatal("relay listener delete did not invalidate the read models")
	}
}
