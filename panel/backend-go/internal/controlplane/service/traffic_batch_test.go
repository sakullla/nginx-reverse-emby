package service

import (
	"context"
	"errors"
	"reflect"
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
