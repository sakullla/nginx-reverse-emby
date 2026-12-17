package storage

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestPluginPolicyEventStoreRecordListFilterPaginateAndPrune(t *testing.T) {
	t.Parallel()
	store, err := NewSQLiteStore(t.TempDir(), "local")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })

	base := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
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

func TestPluginPolicyEventStoreExtendedFieldsSanitizeAndRedact(t *testing.T) {
	t.Parallel()
	store, err := NewSQLiteStore(t.TempDir(), "local")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })

	base := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	longUTF8Sample := strings.Repeat("攻击", 60) + " ' OR 1=1--"
	reports := []PluginPolicyEventReport{
		{
			EventID:       "evt-rich-1",
			PluginID:      "waf",
			InstanceID:    "waf-1",
			GenerationID:  "gen-2",
			EntryID:       "http:9",
			Site:          "app.example.com",
			Path:          "/api/v1/login?password=should-be-stripped",
			Method:        "post",
			Target:        "headers\r\n",
			Category:      "sqli",
			Score:         15,
			MatchedSample: "Authorization: Bearer eyJhbGciOiJIUzI1NiJ9.secret\r\nCookie: sid=topsecret; theme=dark\r\nuser=admin&password=MySecret99&token=tok_abc123&q=' OR 1=1--",
			RequestID:     "req-1234567890",
			SourceAddress: "198.51.100.77",
			Code:          "waf.rule_match",
			Action:        "deny",
			Disposition:   "deny",
			Reason:        "anomaly_threshold",
			RuleID:        "sqli-001",
			RuleIDs:       "sqli-001,sqli-004",
			CreatedAt:     base,
		},
		{
			EventID:       "evt-rich-2",
			PluginID:      "waf",
			InstanceID:    "waf-1",
			Path:          "/api/v1/profile",
			Method:        "GET",
			Target:        "body",
			Category:      "xss",
			Score:         8,
			MatchedSample: `{"password":"p@ss\"word","api_key":"sk_live_999","x_auth_token":"abc","payload":"<script>alert(1)</script>"}`,
			RequestID:     "req-2",
			Code:          "waf.rule_match",
			Action:        "observe",
			CreatedAt:     base.Add(time.Second),
		},
		{
			EventID:       "evt-utf8",
			PluginID:      "waf",
			InstanceID:    "waf-1",
			Path:          "/api/v1/search",
			Method:        "GET",
			Target:        "query",
			Category:      "sqli",
			Score:         5,
			MatchedSample: longUTF8Sample,
			Code:          "waf.rule_match",
			Action:        "deny",
			CreatedAt:     base.Add(2 * time.Second),
		},
		// Legacy agent report omitting all new diagnostic fields.
		{
			EventID:   "evt-legacy",
			PluginID:  "waf",
			Path:      "/legacy",
			Code:      "waf.rule_match",
			Action:    "observe",
			CreatedAt: base.Add(3 * time.Second),
		},
	}

	inserted, err := store.RecordPluginPolicyEvents(t.Context(), "edge-a", reports)
	if err != nil {
		t.Fatalf("RecordPluginPolicyEvents() error = %v", err)
	}
	if inserted != len(reports) {
		t.Fatalf("inserted = %d, want %d", inserted, len(reports))
	}

	page, err := store.ListPluginPolicyEvents(t.Context(), PluginPolicyEventQuery{
		PluginID: "waf",
		AgentID:  "edge-a",
		Limit:    10,
	})
	if err != nil {
		t.Fatalf("ListPluginPolicyEvents() error = %v", err)
	}
	if len(page.Rows) != 4 {
		t.Fatalf("rows = %d, want 4", len(page.Rows))
	}
	byID := make(map[string]PluginPolicyEventRow, len(page.Rows))
	for _, row := range page.Rows {
		byID[row.EventID] = row
	}

	r1 := byID["evt-rich-1"]
	if r1.Method != "POST" || r1.Target != "headers" || r1.Category != "sqli" || r1.Score != 15 || r1.RequestID != "req-1234567890" || r1.RuleIDs != "sqli-001,sqli-004" || r1.Path != "/api/v1/login" {
		t.Fatalf("evt-rich-1 fields = %+v", r1)
	}
	for _, forbidden := range []string{"eyJhbGci", "secret", "topsecret", "MySecret99", "tok_abc123", "\r", "\n"} {
		if strings.Contains(r1.MatchedSample, forbidden) {
			t.Fatalf("evt-rich-1 matched_sample leaked %q: %q", forbidden, r1.MatchedSample)
		}
	}
	if !strings.Contains(r1.MatchedSample, "[REDACTED]") {
		t.Fatalf("evt-rich-1 matched_sample missing redaction marker: %q", r1.MatchedSample)
	}

	r2 := byID["evt-rich-2"]
	for _, forbidden := range []string{`p@ss`, "sk_live_999", `"abc"`} {
		if strings.Contains(r2.MatchedSample, forbidden) {
			t.Fatalf("evt-rich-2 matched_sample leaked %q: %q", forbidden, r2.MatchedSample)
		}
	}
	if !strings.Contains(r2.MatchedSample, "<script>alert(1)</script>") {
		t.Fatalf("evt-rich-2 matched_sample dropped attack snippet: %q", r2.MatchedSample)
	}

	rUTF8 := byID["evt-utf8"]
	if len(rUTF8.MatchedSample) > pluginPolicyEventMatchedSampleMaxBytes || !utf8.ValidString(rUTF8.MatchedSample) {
		t.Fatalf("evt-utf8 invalid truncation len=%d valid=%v", len(rUTF8.MatchedSample), utf8.ValidString(rUTF8.MatchedSample))
	}

	rLegacy := byID["evt-legacy"]
	if rLegacy.Method != "" || rLegacy.Target != "" || rLegacy.Category != "" || rLegacy.Score != 0 || rLegacy.MatchedSample != "" || rLegacy.RequestID != "" || rLegacy.RuleIDs != "" {
		t.Fatalf("legacy event unexpectedly populated new fields: %+v", rLegacy)
	}
}

func TestSanitizePolicyEventMatchedSampleEdgeCases(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name      string
		input     string
		forbidden []string
		wantSub   []string
	}{
		{
			name:      "proxy authorization and set-cookie",
			input:     "Proxy-Authorization: Basic dXNlcjpwYXNz\nSet-Cookie: session=abc123; HttpOnly",
			forbidden: []string{"dXNlcjpwYXNz", "abc123"},
			wantSub:   []string{"Proxy-Authorization: [REDACTED]", "Set-Cookie: [REDACTED]"},
		},
		{
			name:      "api key and auth token headers",
			input:     "X-API-Key: sk-123456\nX-Auth-Token: tok-987654",
			forbidden: []string{"sk-123456", "tok-987654"},
			wantSub:   []string{"X-API-Key: [REDACTED]", "X-Auth-Token: [REDACTED]"},
		},
		{
			name:      "truncated bearer header and nul-obfuscated password",
			input:     "...ization: Bearer rawSecretToken pass\x00word=HiddenPass",
			forbidden: []string{"rawSecretToken", "HiddenPass"},
			wantSub:   []string{"Bearer [REDACTED]", "password=[REDACTED]"},
		},
		{
			name:      "non-sensitive basic phrase preserved",
			input:     "basic sql injection ' OR 1=1--",
			forbidden: []string{"[REDACTED]"},
			wantSub:   []string{"basic sql injection ' OR 1=1--"},
		},
	}
	for _, tc := range cases {
		got := SanitizePolicyEventMatchedSample(tc.input)
		for _, bad := range tc.forbidden {
			if strings.Contains(got, bad) {
				t.Errorf("%s: got %q contains forbidden %q", tc.name, got, bad)
			}
		}
		for _, want := range tc.wantSub {
			if !strings.Contains(got, want) {
				t.Errorf("%s: got %q missing %q", tc.name, got, want)
			}
		}
		if again := SanitizePolicyEventMatchedSample(got); again != got {
			t.Errorf("%s: redaction not idempotent: first=%q second=%q", tc.name, got, again)
		}
	}
}
