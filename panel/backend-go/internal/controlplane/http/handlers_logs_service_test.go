package http

import (
	"net/http/httptest"
	"testing"
)

// Access logs filter by service_id; rule_id stays accepted as a deprecated
// alias, and both are sent so agents that predate services still filter.
func TestAccessLogQueryFiltersByServiceID(t *testing.T) {
	for _, tc := range []struct {
		query   string
		want    any
		wantErr bool
	}{
		{"service_id=7", 7, false},
		{"rule_id=7", 7, false},
		{"service_id=7&rule_id=7", 7, false},
		{"service_id=7&rule_id=8", nil, true},
		{"service_id=abc", nil, true},
		{"", nil, false},
	} {
		payload, err := buildAccessLogTaskPayload(httptest.NewRequest("GET", "/panel-api/agents/local/access-logs?"+tc.query, nil))
		if tc.wantErr {
			if err == nil {
				t.Fatalf("%q: expected an error, payload %v", tc.query, payload)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%q: %v", tc.query, err)
		}
		if payload["service_id"] != tc.want || payload["rule_id"] != tc.want {
			t.Fatalf("%q: payload service_id=%v rule_id=%v, want %v", tc.query, payload["service_id"], payload["rule_id"], tc.want)
		}
	}

	entries := []any{
		map[string]any{"rule_id": float64(7), "host": "old-agent"},
		map[string]any{"service_id": float64(9), "rule_id": float64(9)},
	}
	normalizeAccessLogEntries(entries)
	if entries[0].(map[string]any)["service_id"] != float64(7) || entries[1].(map[string]any)["service_id"] != float64(9) {
		t.Fatalf("normalized entries = %v", entries)
	}
}
