//go:build !fast

package storage

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	sdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
	"gorm.io/gorm"
)

// The same configuration is reused by every site. Count queries as well as
// allocations so regressions remain visible even on a fast local SQLite DB.
func BenchmarkComposeSitePolicies(b *testing.B) {
	const sites = 128
	ctx := b.Context()
	store, err := NewSQLiteStore(b.TempDir(), "local")
	if err != nil {
		b.Fatal(err)
	}
	defer store.Close()
	rows := make([]HTTPRuleRow, sites)
	for i := range rows {
		rows[i] = HTTPRuleRow{AgentID: "local", ID: i + 1, Enabled: true, FrontendURL: fmt.Sprintf("https://site-%d.example", i)}
	}
	if err := store.SeedHTTPRuleServices(ctx, "local", rows); err != nil {
		b.Fatal(err)
	}
	rows, err = store.ListHTTPRules(ctx, "local")
	if err != nil || len(rows) != sites {
		b.Fatal(len(rows), err)
	}
	mode := sdk.PolicyModeObserve
	ip := PolicyStage{Kind: "ip", PolicyID: "waf", InstanceID: "waf", Automatic: true, Config: json.RawMessage(`{"rules":[]}`), PolicySettings: &sdk.PolicySettingsSnapshot{Version: sdk.PolicySettingsVersion{Revision: 1, InstanceVersion: 1}, Settings: sdk.PolicyModeSettings{Handling: sdk.PolicyModeHandlingRaw, DefaultMode: &mode}}}
	web := PolicyStage{Kind: "waf", PolicyID: "waf", InstanceID: "waf", Automatic: true, Config: json.RawMessage(`{"rules":"` + strings.Repeat("x", 32<<10) + `"}`)}
	catalog := &agentPluginPolicyCatalog{revision: 1, automatic: []PolicyStage{ip, web}, policies: []PluginPolicy{{ID: "ip", Stages: []PolicyStage{ip}}, {ID: "waf", Stages: []PolicyStage{web}}}}
	for _, row := range rows {
		if row.ID%2 != 0 {
			continue
		}
		if err := store.PutPluginPolicyEntryMode(ctx, PluginPolicyEntryModeRow{InstanceID: "waf", NodeID: "local", Kind: sdk.PolicyEntryHTTP, EntryID: fmt.Sprint(row.ID), EntryToken: row.EntryToken, Mode: string(sdk.PolicyModeEnforce)}, false); err != nil {
			b.Fatal(err)
		}
	}
	var queries int64
	if err := store.db.Callback().Query().Before("gorm:query").Register("bench:query-count", func(*gorm.DB) { queries++ }); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		snapshot := Snapshot{Rules: make([]HTTPRule, sites)}
		for i, row := range rows {
			snapshot.Rules[i].ID = row.ID
		}
		if err := store.composeSnapshotEntryPolicies(ctx, "local", catalog, &snapshot, rows, nil); err != nil {
			b.Fatal(err)
		}
		if len(snapshot.Rules) != sites || len(snapshot.PluginPolicies) != 3 {
			b.Fatal("unexpected snapshot")
		}
		for _, entry := range snapshot.Rules {
			if entry.PolicyRef == nil || len(entry.PolicyRef.StageModes) != 1 {
				b.Fatal("missing IP stage")
			}
			mode := entry.PolicyRef.StageModes[0].Snapshot.Settings.EntryMode
			if (mode != nil) != (entry.ID%2 == 0) || (mode != nil && *mode != sdk.PolicyModeEnforce) {
				b.Fatal("wrong entry override", entry.ID)
			}
		}
	}
	if queries > int64(b.N) {
		b.Fatalf("per-entry database lookup: %d queries for %d snapshots", queries, b.N)
	}
	b.ReportMetric(float64(queries)/float64(b.N), "queries/op")
}

// A WAF upgrade changes the policy for every Agent. The services for the
// whole fleet should only need to be decoded and compiled once per check.
func BenchmarkPluginPolicyTransition(b *testing.B) {
	ctx := b.Context()
	store, err := NewSQLiteStore(b.TempDir(), "local")
	if err != nil {
		b.Fatal(err)
	}
	defer store.Close()
	before, after := make(map[string]string), make(map[string]string)
	for a := range 8 {
		id := fmt.Sprintf("edge-%d", a)
		before[id] = "[]"
		after[id] = `[{"id":"web"}]`
		rows := make([]HTTPRuleRow, 16)
		for i := range rows {
			number := a*len(rows) + i + 1
			rows[i] = HTTPRuleRow{ID: number, Enabled: true, FrontendURL: fmt.Sprintf("https://site-%d.example", number)}
		}
		if err := store.SeedHTTPRuleServices(ctx, id, rows); err != nil {
			b.Fatal(err)
		}
	}
	reads := 0
	if err := store.db.Callback().Query().Before("gorm:query").Register("bench:service-reads", func(query *gorm.DB) {
		if query.Statement.Table == (ServiceRow{}).TableName() {
			reads++
		}
	}); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if err := store.validatePluginPolicyReferenceTransition(ctx, before, after); err != nil {
			b.Fatal(err)
		}
	}
	if reads != b.N {
		b.Fatalf("expected a single service inventory read per check, got %d reads for %d checks", reads, b.N)
	}
	b.ReportMetric(float64(reads)/float64(b.N), "service-reads/op")
}
