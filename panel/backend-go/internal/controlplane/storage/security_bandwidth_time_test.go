package storage

import (
	"context"
	"errors"
	"testing"
	"time"
)

// seedBandwidthGroup creates an agent and a resource group whose bandwidth
// policy (limit 100 B/s) disables it when exceeded. Contributions name the
// group explicitly, so no resource binding is needed.
func seedBandwidthGroup(t *testing.T, store *GormStore, agentID, groupID string) {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UTC()
	if err := store.SaveAgent(ctx, AgentRow{ID: agentID, Name: agentID, AgentToken: agentID + "-token"}); err != nil {
		t.Fatalf("SaveAgent: %v", err)
	}
	if err := store.CreateResourceGroup(ctx, ResourceGroupRow{ID: groupID, Name: groupID, CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatalf("CreateResourceGroup: %v", err)
	}
	if err := store.UpsertQuotaPolicy(ctx, QuotaPolicyRow{
		ID: "bw-cap-" + groupID, SubjectKind: "resource_group", SubjectID: groupID, ResourceGroupID: groupID,
		Metric: agentBandwidthMetric, Limit: 100, ExceedAction: "disable", CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("UpsertQuotaPolicy: %v", err)
	}
}

func agentBandwidthRow(t *testing.T, store *GormStore, agentID, groupID string) (QuotaUsageRow, bool) {
	t.Helper()
	rows, err := store.ListQuotaUsage(context.Background())
	if err != nil {
		t.Fatalf("ListQuotaUsage: %v", err)
	}
	for _, row := range rows {
		if row.SubjectKind == "agent" && row.SubjectID == agentID && row.ResourceGroupID == groupID && row.Metric == agentBandwidthMetric {
			return row, true
		}
	}
	return QuotaUsageRow{}, false
}

// checkAgentBandwidthFreshness verifies that a contribution observed at
// observed counts while fresh and expires after agentBandwidthFreshness on
// every path: the heartbeat write, the per-group refresh, the periodic
// refresh of all groups and the read-only status, whichever time zone the
// caller's time values carry.
func checkAgentBandwidthFreshness(t *testing.T, store *GormStore, agentID, groupID string, observed time.Time) {
	t.Helper()
	ctx := context.Background()
	quotaCtx := WithQuotaActor(ctx, QuotaActor{UserID: "system:test"})
	decision, err := store.ReconcileAgentBandwidth(quotaCtx, agentID, groupID, 500, observed)
	if !errors.Is(err, ErrQuotaExceeded) || decision.Current != 500 || decision.Allowed {
		t.Fatalf("heartbeat decision = %+v, err = %v; want 500 over the limit", decision, err)
	}
	row, found := agentBandwidthRow(t, store, agentID, groupID)
	if !found || !row.UpdatedAt.Equal(observed) {
		t.Fatalf("contribution row = %+v (found %v), want updated_at %s", row, found, observed)
	}
	// A second heartbeat within the freshness window keeps the contribution.
	decision, err = store.ReconcileAgentBandwidth(quotaCtx, agentID, groupID, 400, observed.Add(30*time.Second))
	if !errors.Is(err, ErrQuotaExceeded) || decision.Current != 400 {
		t.Fatalf("second heartbeat decision = %+v, err = %v; want 400", decision, err)
	}
	fresh := observed.Add(30*time.Second + agentBandwidthFreshness - time.Second)
	for _, at := range []time.Time{fresh.UTC(), fresh.Local()} {
		statuses, err := store.ResourceGroupBandwidthStatuses(ctx, []string{groupID}, at)
		if err != nil {
			t.Fatal(err)
		}
		if status := statuses[groupID]; status.Current != 400 || status.Allowed {
			t.Fatalf("fresh status at %s = %+v, want 400 blocked", at, status)
		}
		refreshed, err := store.RefreshResourceGroupBandwidth(ctx, groupID, at)
		if err != nil {
			t.Fatal(err)
		}
		if refreshed.Current != 400 || refreshed.Allowed {
			t.Fatalf("fresh refresh at %s = %+v, want 400 blocked", at, refreshed)
		}
	}
	stale := observed.Add(30*time.Second + agentBandwidthFreshness + time.Second)
	statuses, err := store.ResourceGroupBandwidthStatuses(ctx, []string{groupID}, stale.Local())
	if err != nil {
		t.Fatal(err)
	}
	if status := statuses[groupID]; status.Current != 0 || !status.Allowed {
		t.Fatalf("stale status = %+v, want 0 allowed", status)
	}
	if _, found := agentBandwidthRow(t, store, agentID, groupID); !found {
		t.Fatal("the read-only status removed the contribution")
	}
	if refreshed, err := store.RefreshAllResourceGroupBandwidth(ctx, stale.UTC()); err != nil || refreshed == 0 {
		t.Fatalf("RefreshAllResourceGroupBandwidth = %d, %v", refreshed, err)
	}
	if row, found := agentBandwidthRow(t, store, agentID, groupID); found {
		t.Fatalf("the periodic refresh kept the stale contribution %+v", row)
	}
	refreshed, err := store.RefreshResourceGroupBandwidth(ctx, groupID, stale.UTC())
	if err != nil || refreshed.Current != 0 || !refreshed.Allowed {
		t.Fatalf("stale refresh = %+v, %v; want 0 allowed", refreshed, err)
	}
}
