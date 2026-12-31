package service

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func agentListFixture() []AgentSummary {
	return []AgentSummary{
		{ID: "local", Name: "Local", Mode: "local", Status: "online", IsLocal: true, ServicesCount: AgentServicesCount{Web: 1}},
		{ID: "a1", Name: "alpha", Mode: "pull", Status: "online", Tags: []string{"hk", "edge"}, AgentURL: "https://alpha.example.com:8443",
			LastSeenAt: "2026-12-19T10:00:00Z", ServicesCount: AgentServicesCount{Web: 3, Port: 1}},
		{ID: "b2", Name: "Bravo", Mode: "pull", Status: "offline", Tags: []string{"us"}, LastSeenIP: "198.51.100.7",
			LastSeenAt: "2026-12-18T10:00:00Z", ServicesCount: AgentServicesCount{Port: 2}},
		{ID: "c3", Name: "charlie", Mode: "master", Status: "online", Tags: []string{"hk"}, DdnsDomain: "c3.ddns.example.net",
			DesiredRevision: 5, CurrentRevision: 4, LastSeenAt: "2026-12-19T09:00:00Z"},
		{ID: "d4", Name: "delta", Mode: "pull", Status: "online", Tags: []string{"edge"}, LastApplyStatus: "failed",
			LastApplyMessage: "bind failed", DesiredRevision: 3, CurrentRevision: 3, LastSeenAt: "2026-12-19T09:30:00Z", ConfigBlocked: "needs_upgrade"},
	}
}

func agentIDs(agents []AgentSummary) string {
	ids := make([]string, 0, len(agents))
	for _, agent := range agents {
		ids = append(ids, agent.ID)
	}
	return strings.Join(ids, ",")
}

func TestAcknowledgementFailureDoesNotUndoAppliedService(t *testing.T) {
	const message = "revision request /api/agent-revisions/731/report failed: 404 Not Found: revision coordinator record not found"
	a := AgentSummary{ID: "edge", Status: "online", DesiredRevision: 731, CurrentRevision: 731,
		LastApplyRevision: 731, LastApplyStatus: "error", LastApplyMessage: message, Capabilities: []string{serviceSnapshotV2Capability}}
	facts := &serviceFacts{agents: map[string]AgentSummary{"edge": a}}
	if got := serviceNode(facts, a.ID, 731); got.State != ServiceNodeApplied || AgentListStatus(a) != AgentListStatusOnline {
		t.Fatalf("already active config was reported failed: %+v", got)
	}
	if got := serviceNode(facts, a.ID, 732); got.State != ServiceNodePending {
		t.Fatalf("unapplied service: %+v", got)
	}
	a.LastApplyMessage = message + "\napply failed: address already in use"
	facts.agents[a.ID] = a
	if got := serviceNode(facts, a.ID, 731); got.State != ServiceNodeFailed || AgentListStatus(a) != AgentListStatusFailed {
		t.Fatalf("lost real apply failure: %+v", got)
	}
	a.CurrentRevision = 730
	a.LastApplyMessage = message
	facts.agents[a.ID] = a
	if got := serviceNode(facts, a.ID, 731); got.State != ServiceNodeFailed || AgentListStatus(a) != AgentListStatusFailed {
		t.Fatalf("unconfirmed revision was treated as active: %+v", got)
	}
}

func TestAgentListStatusFollowsPanelSemantics(t *testing.T) {
	for _, tc := range []struct {
		agent AgentSummary
		want  string
	}{
		{AgentSummary{Status: "offline", LastApplyStatus: "failed"}, AgentListStatusOffline},
		{AgentSummary{Status: "online"}, AgentListStatusOnline},
		{AgentSummary{Status: "online", DesiredRevision: 2, CurrentRevision: 1}, AgentListStatusPending},
		{AgentSummary{Status: "online", DesiredRevision: 2, CurrentRevision: 1, LastApplyRevision: 2, LastApplyStatus: "failed"}, AgentListStatusFailed},
		{AgentSummary{Status: "online", DesiredRevision: 2, CurrentRevision: 2, LastApplyStatus: "error"}, AgentListStatusFailed},
		{AgentSummary{Status: "online", DesiredRevision: 2, CurrentRevision: 2, LastApplyRevision: 2, LastApplyStatus: "failed",
			LastApplyMessage: "POST /api/agent-revisions/2/report failed"}, AgentListStatusOnline},
	} {
		if got := AgentListStatus(tc.agent); got != tc.want {
			t.Fatalf("status of %#v = %s, want %s", tc.agent, got, tc.want)
		}
	}
}

func TestAgentListOfflineDurationBoundaries(t *testing.T) {
	now := time.Date(2026, 12, 31, 8, 0, 0, 0, time.UTC)
	offline := AgentSummary{ID: "exact", Status: "offline", LastSeenAt: "2026-12-30T16:00:00+08:00",
		DesiredRevision: 2, CurrentRevision: 1, LastApplyRevision: 1, LastApplyStatus: "success"}
	agents := []AgentSummary{offline}
	for id, last := range map[string]string{
		"future": now.Add(time.Second).Format(time.RFC3339), "invalid": "yesterday",
		"unknown": "", "zero": "0001-01-01T00:00:00Z", "recent": now.Add(-24*time.Hour + time.Nanosecond).Format(time.RFC3339Nano),
	} {
		a := offline
		a.ID, a.LastSeenAt = id, last
		agents = append(agents, a)
	}
	connected := offline
	connected.ID, connected.Status = "connected", "online"
	agents = append(agents, connected)
	for _, tc := range []struct {
		query AgentListQuery
		want  string
	}{
		{AgentListQuery{OfflineFor: 24 * time.Hour}, "exact"},
		{AgentListQuery{OfflineFor: 24*time.Hour + time.Second}, ""},
		{AgentListQuery{OfflineFor: time.Second, Connection: "online"}, ""},
		{AgentListQuery{OfflineFor: 24 * time.Hour, Status: "offline", Sync: "pending"}, "exact"},
		{AgentListQuery{Connection: "online", Sync: "pending"}, "connected"},
		{AgentListQuery{Connection: "online", Status: "online"}, ""},
		{AgentListQuery{Sync: "synced"}, ""},
	} {
		got := filterAgentListAt(agents, tc.query, now)
		if ids := agentIDs(got.Agents); ids != tc.want {
			t.Errorf("query %+v got %q, want %q", tc.query, ids, tc.want)
		}
	}
}

func TestFilterAgentListFiltersSortsPagesAndCounts(t *testing.T) {
	agents := agentListFixture()
	for _, tc := range []struct {
		name  string
		query AgentListQuery
		ids   string
		total int
	}{
		{"no filters keeps the list order", AgentListQuery{}, "local,a1,b2,c3,d4", 5},
		{"q matches name case-insensitively", AgentListQuery{Q: "ALPHA"}, "a1", 1},
		{"q matches the agent URL host", AgentListQuery{Q: "alpha.example"}, "a1", 1},
		{"q matches ddns domain", AgentListQuery{Q: "ddns.example"}, "c3", 1},
		{"q matches the reported address", AgentListQuery{Q: "198.51"}, "b2", 1},
		{"q matches tags and ids", AgentListQuery{Q: "edge"}, "a1,d4", 2},
		{"#id= is exact", AgentListQuery{Q: "#id=a1"}, "a1", 1},
		{"status online", AgentListQuery{Status: "online"}, "local,a1", 2},
		{"status offline", AgentListQuery{Status: "offline"}, "b2", 1},
		{"status pending", AgentListQuery{Status: "pending"}, "c3", 1},
		{"status failed", AgentListQuery{Status: "failed"}, "d4", 1},
		{"status upgrade", AgentListQuery{Status: "upgrade"}, "d4", 1},
		{"mode", AgentListQuery{Mode: "pull"}, "a1,b2,d4", 3},
		{"tag is exact", AgentListQuery{Tag: "hk"}, "a1,c3", 2},
		{"combined filters", AgentListQuery{Tag: "edge", Status: "online"}, "a1", 1},
		{"ids", AgentListQuery{IDs: []string{"d4", "b2", "missing"}}, "b2,d4", 2},
		{"empty result", AgentListQuery{Q: "nothing"}, "", 0},
		{"sort name", AgentListQuery{Sort: "name"}, "a1,b2,c3,d4,local", 5},
		{"sort -name", AgentListQuery{Sort: "-name"}, "local,d4,c3,b2,a1", 5},
		{"sort services_count desc, ties by name", AgentListQuery{Sort: "-services_count"}, "a1,b2,local,c3,d4", 5},
		{"sort port services", AgentListQuery{Sort: "-port_services_count"}, "b2,a1,c3,d4,local", 5},
		{"sort last seen desc (local is live)", AgentListQuery{Sort: "-last_seen_at"}, "local,a1,d4,c3,b2", 5},
		{"page 2", AgentListQuery{Sort: "name", Page: 2, PageSize: 2}, "c3,d4", 5},
		{"page beyond the end", AgentListQuery{Page: 9, PageSize: 2}, "", 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			page := FilterAgentList(agents, tc.query)
			if agentIDs(page.Agents) != tc.ids || page.Total != tc.total {
				t.Fatalf("ids %s total %d, want %s total %d", agentIDs(page.Agents), page.Total, tc.ids, tc.total)
			}
		})
	}
	// Counts follow every filter except status.
	page := FilterAgentList(agents, AgentListQuery{Status: "offline", Tag: "hk"})
	want := map[string]int{"all": 2, "online": 1, "offline": 0, "failed": 0, "pending": 1, "upgrade": 0}
	for key, value := range want {
		if page.Counts[key] != value {
			t.Fatalf("counts = %v, want %v", page.Counts, want)
		}
	}
	if page.Total != 0 || len(page.Agents) != 0 {
		t.Fatalf("offline hk agents = %s", agentIDs(page.Agents))
	}
	unfiltered := FilterAgentList(agents, AgentListQuery{})
	if unfiltered.Counts["all"] != 5 || unfiltered.Counts["online"] != 2 || unfiltered.Counts["upgrade"] != 1 {
		t.Fatalf("unfiltered counts = %v", unfiltered.Counts)
	}
}

func TestAgentOptionProjection(t *testing.T) {
	agents := agentListFixture()
	for _, tc := range []struct {
		agent AgentSummary
		host  string
	}{{agents[1], "alpha.example.com"}, {agents[2], "198.51.100.7"}, {agents[3], "c3.ddns.example.net"}, {agents[0], ""}} {
		option := AgentOptionOf(tc.agent)
		if option.ID != tc.agent.ID || option.Name != tc.agent.Name || option.Host != tc.host || option.Tags == nil || option.Mode != tc.agent.Mode {
			t.Fatalf("option of %s = %#v", tc.agent.ID, option)
		}
	}
	if option := AgentOptionOf(agents[2]); option.Online || option.Status != AgentListStatusOffline || option.LastSeen != agents[2].LastSeenAt {
		t.Fatalf("offline option = %#v", option)
	}
}

// countingAgentStore counts the service-compiling reads of the SQL store.
type countingAgentStore struct {
	*storage.SQLiteStore
	summaryInputs atomic.Int64
	httpRules     atomic.Int64
	l4Rules       atomic.Int64
	listAgents    atomic.Int64
}

func (s *countingAgentStore) LoadAgentSummaryInputs(ctx context.Context, agentID string) (storage.AgentSummaryInputs, error) {
	s.summaryInputs.Add(1)
	return s.SQLiteStore.LoadAgentSummaryInputs(ctx, agentID)
}

func (s *countingAgentStore) ListHTTPRules(ctx context.Context, agentID string) ([]storage.HTTPRuleRow, error) {
	s.httpRules.Add(1)
	return s.SQLiteStore.ListHTTPRules(ctx, agentID)
}

func (s *countingAgentStore) ListL4Rules(ctx context.Context, agentID string) ([]storage.L4RuleRow, error) {
	s.l4Rules.Add(1)
	return s.SQLiteStore.ListL4Rules(ctx, agentID)
}

func (s *countingAgentStore) ListAgents(ctx context.Context) ([]storage.AgentRow, error) {
	s.listAgents.Add(1)
	return s.SQLiteStore.ListAgents(ctx)
}

func TestControlTokenLookupUsesVerifiedIdentityWithoutCompilingServices(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite control identity lifecycle")
	}
	sqlite, err := newServiceSQLiteStore(t, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlite.Close() })
	store := &countingAgentStore{SQLiteStore: sqlite}
	svc := NewAgentService(config.Config{LocalAgentID: "local"}, store)
	ctx := t.Context()
	remote := storage.AgentRow{ID: "edge-1", AgentToken: "Fixture-a", LastReportedStatsJSON: `{"bytes":1234}`}
	for _, row := range []storage.AgentRow{
		remote,
		{ID: "edge-2", AgentToken: "Fixture-b"},
		{ID: "local", AgentToken: "fixture-id"},
		{ID: "legacy-local", AgentToken: "fixture-mode", Mode: " Local "},
		{ID: "embedded", AgentToken: "fixture-flag", IsLocal: true},
	} {
		if err := sqlite.SaveAgent(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	first, err := svc.AuthenticateRemoteAgentToken(ctx, remote.AgentToken)
	if err != nil || first.ID != remote.ID {
		t.Fatalf("initial authentication: id=%q err=%v", first.ID, err)
	}
	pinned := WithRemoteAgentIdentity(ctx, first.ID)
	row, err := svc.findAgentByToken(pinned, remote.AgentToken)
	if err != nil || row.ID != remote.ID || row.LastReportedStatsJSON != remote.LastReportedStatsJSON {
		t.Fatalf("heartbeat lookup: id=%q err=%v", row.ID, err)
	}
	for _, tc := range []struct{ id, token string }{
		{"edge-1", "Fixture-b"}, {"edge-1", "fixture-a"}, {"edge-1", ""},
		{"missing", remote.AgentToken}, {"local", "fixture-id"}, {"legacy-local", "fixture-mode"}, {"embedded", "fixture-flag"},
	} {
		bound := WithRemoteAgentIdentity(ctx, tc.id)
		if _, err := svc.AuthenticateRemoteAgentToken(bound, tc.token); !errors.Is(err, ErrAgentUnauthorized) {
			t.Errorf("identity check for %q: %v", tc.id, err)
		}
		if _, err := svc.findAgentByToken(bound, tc.token); !errors.Is(err, ErrAgentNotFound) {
			t.Errorf("heartbeat check for %q: %v", tc.id, err)
		}
	}
	revoked := remote
	revoked.AgentToken = ""
	if err := sqlite.SaveAgent(ctx, revoked); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AuthenticateRemoteAgentToken(ctx, remote.AgentToken); !errors.Is(err, ErrAgentUnauthorized) {
		t.Fatalf("revoked token accepted: %v", err)
	}
	if _, err := svc.findAgentByToken(pinned, remote.AgentToken); !errors.Is(err, ErrAgentNotFound) {
		t.Fatalf("pooled connection kept a revoked token: %v", err)
	}
	if store.listAgents.Load() != 0 || store.summaryInputs.Load() != 0 {
		t.Fatal("identity lookup loaded all nodes or compiled service counts")
	}
}

// Agent list on the SQL store: one services compile per build (the local
// agent included), a cached snapshot between builds, and invalidation by
// agent mutations and by heartbeats that change what the list shows.
func TestAgentListSnapshotOnSQLite(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite agent list scenario runs in the full test tier")
	}
	t.Parallel()
	sqlite, err := newServiceSQLiteStore(t, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlite.Close() })
	ctx := context.Background()
	now := time.Now().UTC()
	for _, row := range []storage.AgentRow{
		{ID: "edge-1", Name: "edge-1", AgentToken: "edge-1-token", LastSeenAt: now.Format(time.RFC3339), CapabilitiesJSON: `["service_snapshot_v2"]`},
		{ID: "edge-2", Name: "edge-2", AgentToken: "edge-2-token", LastSeenAt: now.Format(time.RFC3339), CapabilitiesJSON: `["service_snapshot_v2"]`},
	} {
		if err := sqlite.SaveAgent(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	if err := sqlite.SaveServices(ctx, []storage.Service{
		{ID: 1, Kind: storage.ServiceKindWeb, Name: "one", EntryAgentID: "edge-1", Enabled: true,
			Entry: storage.ServiceEntryPoint{FrontendURL: "http://one.example.com"}, Backends: []storage.ServiceBackend{{URL: "http://10.0.0.1:80"}}},
		{ID: 2, Kind: storage.ServiceKindWeb, Name: "local", EntryAgentID: "local", Enabled: true,
			Entry: storage.ServiceEntryPoint{FrontendURL: "http://local.example.com"}, Backends: []storage.ServiceBackend{{URL: "http://10.0.0.2:80"}}},
	}); err != nil {
		t.Fatal(err)
	}
	store := &countingAgentStore{SQLiteStore: sqlite}
	svc := NewAgentService(config.Config{LocalAgentID: "local", EnableLocalAgent: true, LocalAgentName: "local"}, store)
	svc.bus = NewInvalidationBus()
	clock := now
	svc.snapshotClock = func() time.Time { return clock }

	agents, err := svc.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(agents) != 3 || agents[0].ID != "local" || agents[0].ServicesCount.Web != 1 {
		t.Fatalf("agents = %#v", agents)
	}
	for _, agent := range agents {
		if agent.ID == "edge-1" && agent.ServicesCount.Web != 1 {
			t.Fatalf("edge-1 counts = %#v", agent.ServicesCount)
		}
	}
	if store.summaryInputs.Load() != 1 || store.httpRules.Load() != 0 || store.l4Rules.Load() != 0 {
		t.Fatalf("service compiles per list: summary inputs %d, http %d, l4 %d; want one shared compile",
			store.summaryInputs.Load(), store.httpRules.Load(), store.l4Rules.Load())
	}
	// Cached inside the TTL.
	if _, err := svc.List(ctx); err != nil {
		t.Fatal(err)
	}
	if svc.snapshotBuilds.Load() != 1 || store.listAgents.Load() != 1 {
		t.Fatalf("second list rebuilt: builds %d, agent loads %d", svc.snapshotBuilds.Load(), store.listAgents.Load())
	}
	// Returned slices are the caller's own.
	agents[1].Name = "mutated"
	if again, _ := svc.List(ctx); again[1].Name == "mutated" {
		t.Fatal("callers share the cached slice")
	}

	// An agent mutation is visible at once.
	name := "renamed"
	if _, err := svc.Update(ctx, "edge-2", UpdateAgentRequest{Name: &name}); err != nil {
		t.Fatal(err)
	}
	found := false
	agents, _ = svc.List(ctx)
	for _, agent := range agents {
		found = found || agent.Name == "renamed"
	}
	if !found {
		t.Fatalf("update not visible: %#v", agents)
	}

	// A liveness-only heartbeat keeps the snapshot; an apply report
	// invalidates it.
	builds := svc.snapshotBuilds.Load()
	if _, err := svc.Heartbeat(ctx, HeartbeatRequest{Capabilities: []string{"service_snapshot_v2"}, HasCapabilities: true}, "edge-1-token"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.List(ctx); err != nil {
		t.Fatal(err)
	}
	if svc.snapshotBuilds.Load() != builds {
		t.Fatalf("liveness heartbeat rebuilt the agent snapshot (%d -> %d)", builds, svc.snapshotBuilds.Load())
	}
	if _, err := svc.Heartbeat(ctx, HeartbeatRequest{Capabilities: []string{"service_snapshot_v2"}, HasCapabilities: true,
		LastApplyStatus: "failed", LastApplyMessage: "bind failed"}, "edge-1-token"); err != nil {
		t.Fatal(err)
	}
	agents, _ = svc.List(ctx)
	for _, agent := range agents {
		if agent.ID == "edge-1" && agent.LastApplyStatus != "failed" {
			t.Fatalf("apply report not visible: %#v", agent)
		}
	}
	// TTL expiry rebuilds.
	builds = svc.snapshotBuilds.Load()
	clock = clock.Add(DefaultReadSnapshotTTL)
	if _, err := svc.List(ctx); err != nil {
		t.Fatal(err)
	}
	if svc.snapshotBuilds.Load() != builds+1 {
		t.Fatal("snapshot not rebuilt after the TTL")
	}
	// Single-row lookups instead of full agent loads.
	loads := store.listAgents.Load()
	if _, err := svc.Get(ctx, "edge-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Get(ctx, "missing"); err == nil {
		t.Fatal("missing agent found")
	}
	if store.listAgents.Load() != loads {
		t.Fatal("Get loaded the whole agents table")
	}
}
