package storage

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestPluginPolicyEventStoreRecordListFilterPaginateAndPrune(t *testing.T) {
	t.Parallel()
	store, err := NewSQLiteStore(t.TempDir(), "local")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })

	base := time.Now().UTC().Truncate(time.Second).Add(-2 * time.Hour)
	reports := []PluginPolicyEventReport{
		{
			EventID:       "evt-1",
			PluginID:      "waf",
			InstanceID:    "waf-1",
			GenerationID:  "gen-1",
			EntryID:       "http:1",
			Site:          "app.example.com",
			Path:          "/api/login?token=secret",
			SourceAddress: "198.51.100.10",
			Code:          "waf.rule_match",
			Action:        "deny",
			Disposition:   "deny",
			Reason:        "sqli",
			RuleIndex:     3,
			CreatedAt:     base,
		},
		{
			EventID:       "evt-2",
			PluginID:      "waf",
			InstanceID:    "waf-1",
			GenerationID:  "gen-1",
			EntryID:       "http:1",
			Site:          "app.example.com",
			Path:          "/api/search",
			SourceAddress: "198.51.100.11",
			Code:          "waf.rule_match",
			Action:        "observe",
			Disposition:   "observe",
			Reason:        "xss",
			RuleID:        "r-xss-2",
			CreatedAt:     base.Add(time.Minute),
		},
		{
			EventID:       "evt-3",
			PluginID:      "ip-policy",
			InstanceID:    "ip-1",
			GenerationID:  "gen-1",
			EntryID:       "http:1",
			Site:          "app.example.com",
			Path:          "/admin",
			SourceAddress: "203.0.113.5",
			Code:          "ip.rule_match",
			Action:        "allow",
			Disposition:   "allow",
			RuleIndex:     1,
			CreatedAt:     base.Add(2 * time.Minute),
		},
		// Invalid report (missing action) should be skipped without failing batch.
		{
			EventID:  "evt-bad",
			PluginID: "waf",
			Code:     "waf.rule_match",
		},
	}

	inserted, err := store.RecordPluginPolicyEvents(t.Context(), "edge-a", reports)
	if err != nil {
		t.Fatalf("RecordPluginPolicyEvents() error = %v", err)
	}
	if inserted != 3 {
		t.Fatalf("inserted = %d, want 3", inserted)
	}

	// Idempotent replay of the same agent + event_id inserts 0 new rows.
	replayed, err := store.RecordPluginPolicyEvents(t.Context(), "edge-a", reports[:2])
	if err != nil {
		t.Fatalf("replay RecordPluginPolicyEvents() error = %v", err)
	}
	if replayed != 0 {
		t.Fatalf("replayed = %d, want 0", replayed)
	}

	// Query with pagination limit=1 newest-first.
	page1, err := store.ListPluginPolicyEvents(t.Context(), PluginPolicyEventQuery{
		PluginID: "waf",
		AgentID:  "edge-a",
		Limit:    1,
	})
	if err != nil {
		t.Fatalf("ListPluginPolicyEvents(page1) error = %v", err)
	}
	if len(page1.Rows) != 1 || page1.Rows[0].EventID != "evt-2" || page1.Rows[0].Path != "/api/search" || page1.NextCursor == "" {
		t.Fatalf("page1 = %+v", page1)
	}

	page2, err := store.ListPluginPolicyEvents(t.Context(), PluginPolicyEventQuery{
		PluginID: "waf",
		AgentID:  "edge-a",
		Limit:    1,
		Cursor:   page1.NextCursor,
	})
	if err != nil {
		t.Fatalf("ListPluginPolicyEvents(page2) error = %v", err)
	}
	if len(page2.Rows) != 1 || page2.Rows[0].EventID != "evt-1" || page2.Rows[0].Path != "/api/login" || page2.Rows[0].RuleID != "3" || page2.NextCursor != "" {
		t.Fatalf("page2 = %+v", page2)
	}

	// Filter by path, disposition, and time window.
	since := base.Add(30 * time.Second)
	until := base.Add(90 * time.Second)
	filtered, err := store.ListPluginPolicyEvents(t.Context(), PluginPolicyEventQuery{
		PluginID:    "waf",
		AgentID:     "edge-a",
		Path:        "/api/search",
		Disposition: "observe",
		Since:       &since,
		Until:       &until,
	})
	if err != nil {
		t.Fatalf("ListPluginPolicyEvents(filtered) error = %v", err)
	}
	if len(filtered.Rows) != 1 || filtered.Rows[0].EventID != "evt-2" {
		t.Fatalf("filtered = %+v", filtered)
	}

	// Verify ip-policy preserves "allow" action/disposition.
	ipPage, err := store.ListPluginPolicyEvents(t.Context(), PluginPolicyEventQuery{
		PluginID: "ip-policy",
		AgentID:  "edge-a",
	})
	if err != nil || len(ipPage.Rows) != 1 || ipPage.Rows[0].Action != "allow" || ipPage.Rows[0].Disposition != "allow" {
		t.Fatalf("ipPage = %+v err=%v", ipPage, err)
	}

	// Verify bounded per-plugin pruning.
	extra := make([]PluginPolicyEventReport, 0, 5)
	for i := 0; i < 5; i++ {
		extra = append(extra, PluginPolicyEventReport{
			EventID:   fmt.Sprintf("evt-extra-%d", i),
			PluginID:  "waf",
			Code:      "waf.rule_match",
			Action:    "deny",
			Path:      fmt.Sprintf("/extra/%d", i),
			CreatedAt: base.Add(time.Duration(10+i) * time.Minute),
		})
	}
	if _, err := store.RecordPluginPolicyEvents(t.Context(), "edge-a", extra); err != nil {
		t.Fatal(err)
	}
	if err := store.PrunePluginPolicyEvents(t.Context(), 3, 0); err != nil {
		t.Fatalf("PrunePluginPolicyEvents() error = %v", err)
	}
	afterPrune, err := store.ListPluginPolicyEvents(t.Context(), PluginPolicyEventQuery{
		PluginID: "waf",
		AgentID:  "edge-a",
		Limit:    20,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(afterPrune.Rows) != 3 || afterPrune.Rows[0].EventID != "evt-extra-4" || afterPrune.Rows[2].EventID != "evt-extra-2" {
		t.Fatalf("afterPrune = %+v", afterPrune.Rows)
	}

	if _, err := store.ListPluginPolicyEvents(t.Context(), PluginPolicyEventQuery{PluginID: "waf", Cursor: "invalid-cursor"}); !errors.Is(err, ErrInvalidPluginPolicyEventCursor) {
		t.Fatalf("invalid cursor error = %v, want ErrInvalidPluginPolicyEventCursor", err)
	}
	if _, err := store.ListPluginPolicyEvents(t.Context(), PluginPolicyEventQuery{}); !errors.Is(err, ErrInvalidPluginPolicyEventQuery) {
		t.Fatalf("empty plugin_id error = %v, want ErrInvalidPluginPolicyEventQuery", err)
	}
}
