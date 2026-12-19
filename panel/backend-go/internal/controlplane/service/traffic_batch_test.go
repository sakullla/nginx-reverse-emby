package service

import (
	"context"
	"errors"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

var trafficBatchTestNow = time.Date(2026, time.December, 15, 12, 0, 0, 0, time.UTC)

type trafficBatchFixture struct {
	store *storage.GormStore
	svc   *trafficService
	clock *time.Time
}

func newTrafficBatchFixture(t *testing.T) trafficBatchFixture {
	t.Helper()
	store, err := newServiceSQLiteStore(t, t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	clock := trafficBatchTestNow
	svc := NewTrafficService(TrafficServiceConfig{Enabled: true, Now: func() time.Time { return clock }, Timezone: time.UTC}, store)
	return trafficBatchFixture{store: store, svc: svc, clock: &clock}
}

func (f trafficBatchFixture) bucket(t *testing.T, agentID, scopeType, scopeID string, at time.Time, rx, tx uint64) {
	t.Helper()
	if err := f.store.IncrementTrafficBuckets(context.Background(), storage.TrafficDelta{
		AgentID: agentID, ScopeType: scopeType, ScopeID: scopeID, BucketStart: at, RXBytes: rx, TXBytes: tx,
	}); err != nil {
		t.Fatalf("IncrementTrafficBuckets %s %s: %v", agentID, scopeType, err)
	}
}

func dec(day, hour int) time.Time {
	return time.Date(2026, time.December, day, hour, 0, 0, 0, time.UTC)
}

// seedTrafficBatchScenario covers every branch of the cycle total: host
// totals with legacy agent_total traffic before the first host day and hour
// (edge-a), agent_total only (edge-b, also over a disabling group traffic
// quota), a baseline with an adjustment and a blocking monthly quota
// (edge-c), a different cycle start day and direction (edge-d) and an agent
// without data (edge-e). edge-a is in a group whose bandwidth policy
// disables it.
func seedTrafficBatchScenario(t *testing.T, f trafficBatchFixture) {
	t.Helper()
	ctx := context.Background()
	for _, id := range []string{"edge-a", "edge-b", "edge-c", "edge-d", "edge-e"} {
		if err := f.store.SaveAgent(ctx, storage.AgentRow{ID: id, Name: "Node " + id, AgentToken: id + "-token"}); err != nil {
			t.Fatal(err)
		}
	}
	quota := int64(1000)
	if err := f.store.SaveTrafficPolicy(ctx, storage.AgentTrafficPolicyRow{AgentID: "edge-c", Direction: "rx", CycleStartDay: 1, MonthlyQuotaBytes: &quota, BlockWhenExceeded: true}); err != nil {
		t.Fatal(err)
	}
	if err := f.store.SaveTrafficPolicy(ctx, storage.AgentTrafficPolicyRow{AgentID: "edge-d", Direction: "max", CycleStartDay: 10}); err != nil {
		t.Fatal(err)
	}
	// edge-a: legacy agent totals, then host totals from Dec 5 14:00.
	f.bucket(t, "edge-a", "agent_total", "", dec(2, 3), 100, 10)
	f.bucket(t, "edge-a", "agent_total", "", dec(5, 10), 200, 20)
	f.bucket(t, "edge-a", "agent_total", "", dec(5, 15), 999, 999)
	f.bucket(t, "edge-a", "host_total", "", dec(5, 14), 1000, 100)
	f.bucket(t, "edge-a", "host_total", "", dec(10, 8), 2000, 200)
	f.bucket(t, "edge-a", storage.ServiceTrafficScopeType, "7", dec(10, 8), 300, 30)
	f.bucket(t, "edge-a", storage.ServiceTrafficScopeType, "8", dec(11, 8), 5, 5)
	// edge-a also carries last cycle's traffic that must not count.
	f.bucket(t, "edge-a", "host_total", "", time.Date(2026, time.November, 20, 1, 0, 0, 0, time.UTC), 50000, 50000)
	// edge-b: agent totals only.
	f.bucket(t, "edge-b", "agent_total", "", dec(3, 1), 400, 40)
	f.bucket(t, "edge-b", "agent_total", "", dec(14, 1), 100, 10)
	// edge-c: host totals over its quota, with a baseline.
	f.bucket(t, "edge-c", "host_total", "", dec(1, 0), 1500, 700)
	f.bucket(t, "edge-c", "host_total", "", dec(12, 6), 300, 300)
	if err := f.store.SaveTrafficBaseline(ctx, storage.AgentTrafficBaselineRow{AgentID: "edge-c", CycleStart: dec(1, 0).Format(time.RFC3339), RawRXBytes: 900, AdjustUsedBytes: 50}); err != nil {
		t.Fatal(err)
	}
	// edge-d: cycle starts on the 10th; Dec 9 belongs to the previous cycle.
	f.bucket(t, "edge-d", "host_total", "", dec(9, 5), 7000, 7000)
	f.bucket(t, "edge-d", "host_total", "", dec(11, 5), 100, 900)
	f.bucket(t, "edge-d", "host_total", "", dec(12, 5), 800, 50)
	f.bucket(t, "edge-d", storage.ServiceTrafficScopeType, "9", dec(12, 5), 40, 60)
	f.bucket(t, "edge-d", storage.ServiceTrafficScopeType, "9", dec(9, 5), 1000, 1000)

	// Resource groups: edge-b in a group over its traffic quota (disable),
	// edge-a in a group whose bandwidth policy disables it.
	now := trafficBatchTestNow
	for _, group := range []string{"traffic-grp", "bw-grp"} {
		if err := f.store.CreateResourceGroup(ctx, storage.ResourceGroupRow{ID: group, Name: group, CreatedAt: now, UpdatedAt: now}); err != nil {
			t.Fatal(err)
		}
	}
	for agentID, group := range map[string]string{"edge-b": "traffic-grp", "edge-a": "bw-grp"} {
		if err := f.store.BindResource(ctx, storage.ResourceBindingRow{ID: "bind-" + agentID, ResourceKind: "agent", ResourceID: agentID, ResourceGroupID: group, UpdatedAt: now}); err != nil {
			t.Fatal(err)
		}
	}
	for _, policy := range []storage.QuotaPolicyRow{
		{ID: "traffic-cap", SubjectKind: "resource_group", SubjectID: "traffic-grp", ResourceGroupID: "traffic-grp", Metric: "traffic_bytes", Limit: 300, ExceedAction: "disable", RecoveryCondition: "group traffic cap", CreatedAt: now, UpdatedAt: now},
		{ID: "bw-cap", SubjectKind: "resource_group", SubjectID: "bw-grp", ResourceGroupID: "bw-grp", Metric: "bandwidth_bytes_per_second", Limit: 100, ExceedAction: "disable", CreatedAt: now, UpdatedAt: now},
	} {
		if err := f.store.UpsertQuotaPolicy(ctx, policy); err != nil {
			t.Fatal(err)
		}
	}
	quotaCtx := storage.WithQuotaActor(ctx, storage.QuotaActor{UserID: "system:test"})
	if _, err := f.store.ObserveQuota(quotaCtx, "", "traffic-grp", "traffic_bytes", 600, now); err != nil && !errors.Is(err, storage.ErrQuotaExceeded) {
		t.Fatal(err)
	}
	if _, err := f.store.ReconcileAgentBandwidth(quotaCtx, "edge-a", "bw-grp", 500, now.Add(-30*time.Second)); err != nil && !errors.Is(err, storage.ErrQuotaExceeded) {
		t.Fatal(err)
	}
}

var trafficBatchAgents = []string{"edge-a", "edge-b", "edge-c", "edge-d", "edge-e"}

func liteOfSummary(summary TrafficSummary) TrafficSummaryLite {
	return TrafficSummaryLite{
		UsedBytes: summary.UsedBytes, QuotaBytes: summary.MonthlyQuotaBytes, RemainingBytes: summary.RemainingBytes,
		Blocked: summary.Blocked, Direction: summary.Policy.Direction, CycleStart: summary.CycleStart, CycleEnd: summary.CycleEnd,
	}
}

// The batched summaries equal the per-agent summary of every agent, and the
// per-agent summary itself still applies quotas, bandwidth policies,
// baselines and the legacy totals.
func TestTrafficSummariesMatchPerAgentSummary(t *testing.T) {
	f := newTrafficBatchFixture(t)
	seedTrafficBatchScenario(t, f)
	ctx := context.Background()

	batch, err := f.svc.Summaries(ctx, append([]string{" edge-a ", "edge-a", ""}, trafficBatchAgents...))
	if err != nil {
		t.Fatalf("Summaries: %v", err)
	}
	if len(batch.Failed) != 0 || len(batch.Summaries) != len(trafficBatchAgents) {
		t.Fatalf("batch = %+v", batch)
	}
	for _, id := range trafficBatchAgents {
		single, err := f.svc.Summary(ctx, id)
		if err != nil {
			t.Fatalf("Summary %s: %v", id, err)
		}
		if got, want := batch.Summaries[id], liteOfSummary(single); !reflect.DeepEqual(got, want) {
			t.Fatalf("%s batch = %+v, per-agent = %+v", id, got, want)
		}
	}

	a := batch.Summaries["edge-a"]
	if a.UsedBytes != 3630 || !a.Blocked || a.CycleStart != "2026-12-01T00:00:00Z" || a.CycleEnd != "2027-01-01T00:00:00Z" {
		t.Fatalf("edge-a (legacy totals + bandwidth block) = %+v", a)
	}
	if b := batch.Summaries["edge-b"]; b.UsedBytes != 550 || !b.Blocked || b.QuotaBytes == nil || *b.QuotaBytes != 300 {
		t.Fatalf("edge-b (agent totals + group quota) = %+v", b)
	}
	// rx 1800 - baseline 900 + adjustment 50.
	if c := batch.Summaries["edge-c"]; c.UsedBytes != 950 || c.Blocked || c.Direction != "rx" || c.RemainingBytes == nil || *c.RemainingBytes != 50 {
		t.Fatalf("edge-c (baseline + quota) = %+v", c)
	}
	// max(rx 900, tx 950) over Dec 10 onwards.
	if d := batch.Summaries["edge-d"]; d.UsedBytes != 950 || d.Direction != "max" || d.CycleStart != "2026-12-10T00:00:00Z" {
		t.Fatalf("edge-d (cycle day 10, max) = %+v", d)
	}
	if e := batch.Summaries["edge-e"]; e.UsedBytes != 0 || e.Blocked || e.Direction != "both" {
		t.Fatalf("edge-e (no data) = %+v", e)
	}

	if _, err := f.svc.Summaries(ctx, make([]string, 0)); err != nil {
		t.Fatalf("empty batch: %v", err)
	}
	tooMany := make([]string, MaxTrafficSummaryBatch+1)
	for index := range tooMany {
		tooMany[index] = "agent-" + strconv.Itoa(index)
	}
	if _, err := f.svc.Summaries(ctx, tooMany); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("101 ids = %v, want ErrInvalidArgument", err)
	}
}

// failingPolicyTrafficStore exposes only the per-agent traffic store (no
// batched reads) and fails the policy read of one agent.
type failingPolicyTrafficStore struct {
	trafficStore
	failAgent string
}

func (s failingPolicyTrafficStore) GetTrafficPolicy(ctx context.Context, agentID string) (storage.AgentTrafficPolicyRow, error) {
	if agentID == s.failAgent {
		return storage.AgentTrafficPolicyRow{}, errors.New("policy read failed")
	}
	return s.trafficStore.GetTrafficPolicy(ctx, agentID)
}

// A failing agent is reported in Failed while the others are answered; a
// batch where every agent fails is an error.
func TestTrafficSummariesReportPartialFailures(t *testing.T) {
	f := newTrafficBatchFixture(t)
	seedTrafficBatchScenario(t, f)
	ctx := context.Background()
	svc := NewTrafficService(TrafficServiceConfig{Enabled: true, Now: func() time.Time { return trafficBatchTestNow }, Timezone: time.UTC},
		failingPolicyTrafficStore{trafficStore: f.store, failAgent: "edge-b"})

	batch, err := svc.Summaries(ctx, []string{"edge-a", "edge-b", "edge-d"})
	if err != nil {
		t.Fatalf("Summaries: %v", err)
	}
	if batch.Failed["edge-b"] == "" || len(batch.Failed) != 1 {
		t.Fatalf("failed = %v", batch.Failed)
	}
	if _, ok := batch.Summaries["edge-b"]; ok || len(batch.Summaries) != 2 {
		t.Fatalf("summaries = %v", batch.Summaries)
	}
	// Without quota stores the values are the plain cycle totals.
	if batch.Summaries["edge-a"].UsedBytes != 3630 || batch.Summaries["edge-d"].UsedBytes != 950 {
		t.Fatalf("partial summaries = %+v", batch.Summaries)
	}
	if _, err := svc.Summaries(ctx, []string{"edge-b"}); err == nil {
		t.Fatal("a batch where every agent fails must fail")
	}
}

// Service traffic on the services list equals the "services" bucket of the
// entry agent's summary.
func TestServiceTrafficMatchesSummaryServiceBucket(t *testing.T) {
	f := newTrafficBatchFixture(t)
	seedTrafficBatchScenario(t, f)
	ctx := context.Background()
	traffic, err := f.svc.ServiceTraffic(ctx, []ServiceTrafficRef{
		{ServiceID: 7, EntryAgentID: "edge-a"}, {ServiceID: 8, EntryAgentID: "edge-a"},
		{ServiceID: 9, EntryAgentID: "edge-d"}, {ServiceID: 10, EntryAgentID: "edge-e"},
	})
	if err != nil {
		t.Fatalf("ServiceTraffic: %v", err)
	}
	for _, ref := range []struct {
		id    int
		agent string
	}{{7, "edge-a"}, {8, "edge-a"}, {9, "edge-d"}, {10, "edge-e"}} {
		summary, err := f.svc.Summary(ctx, ref.agent)
		if err != nil {
			t.Fatal(err)
		}
		var want uint64
		for _, bucket := range summary.Services {
			if bucket.ScopeID == strconv.Itoa(ref.id) {
				want = bucket.AccountedBytes
			}
		}
		got := traffic[ref.id]
		if got.UsedBytes != want || got.CycleStart != summary.CycleStart || got.CycleEnd != summary.CycleEnd {
			t.Fatalf("service %d traffic = %+v, summary bucket = %d (%s..%s)", ref.id, got, want, summary.CycleStart, summary.CycleEnd)
		}
	}
	if traffic[7].UsedBytes != 330 || traffic[9].UsedBytes != 60 || traffic[10].UsedBytes != 0 {
		t.Fatalf("service traffic = %+v", traffic)
	}
	disabled := NewTrafficService(TrafficServiceConfig{Enabled: false}, f.store)
	if _, err := disabled.ServiceTraffic(ctx, []ServiceTrafficRef{{ServiceID: 7, EntryAgentID: "edge-a"}}); err == nil {
		t.Fatal("ServiceTraffic with traffic stats disabled must fail")
	}
}

// Reading a summary never writes the bandwidth usage. The block follows the
// fresh agent contributions at read time, and the periodic refresh (or the
// next heartbeat) persists the expiry.
func TestTrafficSummaryReadsDoNotRefreshBandwidth(t *testing.T) {
	f := newTrafficBatchFixture(t)
	seedTrafficBatchScenario(t, f)
	ctx := context.Background()
	usageBefore, err := f.store.ListQuotaUsage(ctx)
	if err != nil {
		t.Fatal(err)
	}
	summary, err := f.svc.Summary(ctx, "edge-a")
	if err != nil {
		t.Fatal(err)
	}
	if !summary.Blocked {
		t.Fatalf("edge-a over its bandwidth policy is not blocked: %+v", summary)
	}
	if _, err := f.svc.Summaries(ctx, []string{"edge-a"}); err != nil {
		t.Fatal(err)
	}
	// The contribution goes stale: the read sees it expired without writing.
	// GORM stamps updated_at with the wall clock, so staleness is measured
	// from it (the traffic windows do not matter for the bandwidth block).
	*f.clock = time.Now().UTC().Add(5 * time.Minute)
	summary, err = f.svc.Summary(ctx, "edge-a")
	if err != nil {
		t.Fatal(err)
	}
	batch, err := f.svc.Summaries(ctx, []string{"edge-a"})
	if err != nil {
		t.Fatal(err)
	}
	if summary.Blocked || batch.Summaries["edge-a"].Blocked {
		t.Fatalf("stale bandwidth still blocks: summary %+v batch %+v", summary, batch.Summaries["edge-a"])
	}
	usageAfter, err := f.store.ListQuotaUsage(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(usageBefore, usageAfter) {
		t.Fatalf("summary reads wrote quota usage:\nbefore %+v\nafter  %+v", usageBefore, usageAfter)
	}
	staleAgentRow := func(rows []storage.QuotaUsageRow) bool {
		for _, row := range rows {
			if row.SubjectKind == "agent" && row.SubjectID == "edge-a" && row.ResourceGroupID == "bw-grp" && row.Metric == "bandwidth_bytes_per_second" {
				return true
			}
		}
		return false
	}
	if !staleAgentRow(usageAfter) {
		t.Fatal("fixture lost the agent bandwidth contribution before the refresh")
	}
	// The periodic job expires the stale contribution and resets the group.
	refresher := NewTrafficBandwidthRefresher(f.svc, time.Millisecond, t.Logf)
	refresher.Start()
	deadline := time.Now().Add(5 * time.Second)
	for {
		rows, err := f.store.ListQuotaUsage(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if !staleAgentRow(rows) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the bandwidth refresh job did not expire the stale contribution")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := refresher.Close(); err != nil {
		t.Fatal(err)
	}
	statuses, err := f.store.ResourceGroupBandwidthStatuses(ctx, []string{"bw-grp"}, *f.clock)
	if err != nil {
		t.Fatal(err)
	}
	refreshed, err := f.store.RefreshResourceGroupBandwidth(ctx, "bw-grp", f.clock.Local())
	if err != nil {
		t.Fatal(err)
	}
	if statuses["bw-grp"].Allowed != refreshed.Allowed || statuses["bw-grp"].Current != refreshed.Current || statuses["bw-grp"].Limit != refreshed.Limit {
		t.Fatalf("read-only status %+v differs from refresh %+v", statuses["bw-grp"], refreshed)
	}
	// A fresh heartbeat contribution blocks again.
	*f.clock = time.Now().UTC()
	quotaCtx := storage.WithQuotaActor(ctx, storage.QuotaActor{UserID: "system:test"})
	if _, err := f.store.ReconcileAgentBandwidth(quotaCtx, "edge-a", "bw-grp", 900, *f.clock); err != nil && !errors.Is(err, storage.ErrQuotaExceeded) {
		t.Fatal(err)
	}
	if summary, err := f.svc.Summary(ctx, "edge-a"); err != nil || !summary.Blocked {
		t.Fatalf("fresh bandwidth = %+v %v", summary, err)
	}
}

// legacyTrafficStoreView is the per-agent store surface: no batched policy,
// baseline, quota or trend reads.
type legacyTrafficStoreView interface {
	trafficStore
	trafficAgentIDStore
	trafficQuotaStore
	trafficBreakdownStore
	trafficAggregateBreakdownStore
	trafficBandwidthStatusStore
}

type legacyTrafficStore struct {
	legacyTrafficStoreView
}

// Overview and aggregate answers built from the batched reads equal the
// answers of the per-agent computation.
func TestTrafficOverviewAndAggregateBatchedMatchPerAgent(t *testing.T) {
	f := newTrafficBatchFixture(t)
	seedTrafficBatchScenario(t, f)
	ctx := context.Background()
	legacy := NewTrafficService(TrafficServiceConfig{Enabled: true, Now: func() time.Time { return trafficBatchTestNow }, Timezone: time.UTC},
		legacyTrafficStore{legacyTrafficStoreView: f.store})
	names := map[string]string{"edge-a": "A", "edge-b": "B"}
	for _, granularity := range []string{"hour", "day", "month"} {
		for _, filter := range []string{"", "edge-a"} {
			got, err := f.svc.Overview(ctx, filter, granularity, names)
			if err != nil {
				t.Fatal(err)
			}
			want, err := legacy.Overview(ctx, filter, granularity, names)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got.Agents, want.Agents) || !reflect.DeepEqual(got.Trend, want.Trend) || !reflect.DeepEqual(got.HostTrend, want.HostTrend) {
				t.Fatalf("overview %s/%q:\n batched %+v\n legacy  %+v", granularity, filter, got, want)
			}
			gotAggregate, err := f.svc.Aggregate(ctx, filter, granularity, names)
			if err != nil {
				t.Fatal(err)
			}
			wantAggregate, err := legacy.Aggregate(ctx, filter, granularity, names)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(gotAggregate.Agents, wantAggregate.Agents) || !reflect.DeepEqual(gotAggregate.Trend, wantAggregate.Trend) ||
				!reflect.DeepEqual(gotAggregate.TopNodes, wantAggregate.TopNodes) || !reflect.DeepEqual(gotAggregate.TopRules, wantAggregate.TopRules) {
				t.Fatalf("aggregate %s/%q:\n batched %+v\n legacy  %+v", granularity, filter, gotAggregate, wantAggregate)
			}
		}
	}
	overview, err := f.svc.Overview(ctx, "", "day", names)
	if err != nil {
		t.Fatal(err)
	}
	if len(overview.Agents) != len(trafficBatchAgents) {
		t.Fatalf("overview agents = %+v", overview.Agents)
	}
	blocked, err := f.svc.BlockedAgentIDs(ctx)
	if err != nil {
		t.Fatal(err)
	}
	legacyBlocked, err := legacy.BlockedAgentIDs(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(blocked, legacyBlocked) || len(blocked) != 2 {
		t.Fatalf("blocked = %v, legacy %v", blocked, legacyBlocked)
	}
}
