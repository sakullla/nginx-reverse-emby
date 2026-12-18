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

	base := time.Now().UTC().Truncate(time.Second).Add(-30 * time.Minute)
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

	base := time.Now().UTC().Truncate(time.Second).Add(-30 * time.Minute)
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
			name:      "non-sensitive attack phrase preserved",
			input:     "simple sql injection ' OR 1=1--",
			forbidden: []string{"[REDACTED]"},
			wantSub:   []string{"simple sql injection ' OR 1=1--"},
		},
		{
			name:      "dot-separated sid, pwd, api.key, private.key, session.id keys",
			input:     `connect.sid=s%3AsecretSession123&auth.pwd=dotPass99&api.key=dotApi1&private.key=dotPriv2&session.id=dotSess3&q=ok`,
			forbidden: []string{"secretSession123", "dotPass99", "dotApi1", "dotPriv2", "dotSess3"},
			wantSub:   []string{"connect.sid=[REDACTED]", "auth.pwd=[REDACTED]", "api.key=[REDACTED]", "private.key=[REDACTED]", "session.id=[REDACTED]", "q=ok"},
		},
		{
			name:      "extended sensitive headers via secret key pattern",
			input:     "X-Session-Id: sess-999\nX-Token-Value: tok-888\nX-Private-Key: pk-777\nX-Credential: cred-666",
			forbidden: []string{"sess-999", "tok-888", "pk-777", "cred-666"},
			wantSub:   []string{"X-Session-Id: [REDACTED]", "X-Token-Value: [REDACTED]", "X-Private-Key: [REDACTED]", "X-Credential: [REDACTED]"},
		},
		{
			name:      "URL-encoded, plus-joined, space-separated, and colon-containing auth scheme KV tokens",
			input:     "authorization=Basic%20dXNlc%2FpYXNz123&q=select\ntoken=Bearer%20tok:super_secret_part&q=1\ntoken=Bearer+mySecretToken123&q=1\nauthorization=Bearer my_secret_token_123&q=select\nauthorization=Basic dXNlcjpwYXNz&q=select",
			forbidden: []string{"dXNlc", "pYXNz123", "super_secret_part", "mySecretToken123", "my_secret_token_123", "dXNlcjpwYXNz"},
			wantSub:   []string{"authorization=[REDACTED]&q=select", "token=[REDACTED]&q=1"},
		},
		{
			name:      "standalone URL-encoded and plus-joined auth schemes",
			input:     "Basic%20dXNlc%2FpYXNz123&q=1 Bearer+mySecretToken123&q=2 Bearer%20tok:super_secret_part&q=3",
			forbidden: []string{"dXNlc", "pYXNz123", "mySecretToken123", "super_secret_part"},
			wantSub:   []string{"Basic [REDACTED]&q=1", "Bearer [REDACTED]&q=2", "Bearer [REDACTED]&q=3"},
		},
		{
			name:      "truncated 2-segment JWT and short-signature JWT",
			input:     "t1=eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM t2=eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.a1",
			forbidden: []string{"eyJhbGci", "eyJzdWI", ".a1"},
			wantSub:   []string{"t1=[REDACTED]", "t2=[REDACTED]"},
		},
		{
			name:      "truncated JSON string secret without closing quote",
			input:     `{"user":"admin","password":"superSecretValueTrunc`,
			forbidden: []string{"superSecretValueTrunc"},
			wantSub:   []string{`"password":"[REDACTED]"`},
		},
		{
			name:      "truncated JSON secret ending with backslash",
			input:     `{"access_token":"tokTruncSecret\`,
			forbidden: []string{"tokTruncSecret"},
			wantSub:   []string{`"access_token":"[REDACTED]"`},
		},
		{
			name:      "escaped-quote JSON secret preserves attack suffix",
			input:     `{"user_password":"my\"inner\"secret","q":"' OR 1=1--"}`,
			forbidden: []string{"inner", "secret"},
			wantSub:   []string{`"user_password":"[REDACTED]"`, `' OR 1=1--`},
		},
		{
			name:      "truncated single-quoted JSON and KV secrets",
			input:     `{"api-key":'skTruncatedSingle` + "\n" + `x_auth_token="doubleQuotedTrunc` + "\n" + `client_secret='singleQuotedTrunc`,
			forbidden: []string{"skTruncatedSingle", "doubleQuotedTrunc", "singleQuotedTrunc"},
			wantSub:   []string{`"api-key":'[REDACTED]'`, `x_auth_token="[REDACTED]"`, `client_secret='[REDACTED]'`},
		},
		{
			name:      "escaped-quote KV secret",
			input:     `user_password="my\"escaped\"secret" q=1`,
			forbidden: []string{"escaped", "secret"},
			wantSub:   []string{`user_password="[REDACTED]"`, `q=1`},
		},
		{
			name:      "compound and hyphenated secret keys in KV",
			input:     `user_password=pw1&x_auth_token=tok2&api-key=ak3&access_token=at4&private-key=pk5&user_pwd=p6&user-sid=s7&q=ok`,
			forbidden: []string{"pw1", "tok2", "ak3", "at4", "pk5", "p6", "s7"},
			wantSub:   []string{"user_password=[REDACTED]", "x_auth_token=[REDACTED]", "api-key=[REDACTED]", "access_token=[REDACTED]", "private-key=[REDACTED]", "user_pwd=[REDACTED]", "user-sid=[REDACTED]", "q=ok"},
		},
		{
			name:      "JSON authorization, proxy-authorization, cookie, set-cookie, sid, session_id",
			input:     `{"authorization":"Bearer jwt1","proxy-authorization":"Basic dXNlcjpwYXNz","cookie":"a=1","set-cookie":"b=2","sid":"sid123","session_id":"sess456"}`,
			forbidden: []string{"jwt1", "dXNlcjpwYXNz", "a=1", "b=2", "sid123", "sess456"},
			wantSub:   []string{`"authorization":"[REDACTED]"`, `"proxy-authorization":"[REDACTED]"`, `"cookie":"[REDACTED]"`, `"set-cookie":"[REDACTED]"`, `"sid":"[REDACTED]"`, `"session_id":"[REDACTED]"`},
		},
		{
			name:      "KV authorization, proxy-authorization, cookie, set-cookie, sid, session_id",
			input:     `authorization=authVal&proxy-authorization=proxyVal&cookie=cookVal&set-cookie=setCookVal&sid=sidVal&session_id=sessVal`,
			forbidden: []string{"authVal", "proxyVal", "cookVal", "setCookVal", "sidVal", "sessVal"},
			wantSub:   []string{"authorization=[REDACTED]", "proxy-authorization=[REDACTED]", "cookie=[REDACTED]", "set-cookie=[REDACTED]", "sid=[REDACTED]", "session_id=[REDACTED]"},
		},
		{
			name:      "standalone complete and truncated JWT",
			input:     `token_hint eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.sigSecretValue1234`,
			forbidden: []string{"eyJhbGci", "sigSecretValue1234"},
			wantSub:   []string{"[REDACTED]"},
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
