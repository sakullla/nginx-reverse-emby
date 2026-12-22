package model

import (
	"encoding/json"
	"testing"
)

func TestHealthPolicyWireAndValidation(t *testing.T) {
	p := HealthCheck{IntervalSeconds: 5, TimeoutSeconds: 2, Failures: 2, Recoveries: 1, Path: "/ready", Isolate: true}
	if err := p.Validate("http", 2); err != nil {
		t.Fatal(err)
	}
	if p.Validate("http", 1) == nil || p.Validate("udp", 2) == nil || p.Validate("tcp", 2) == nil {
		t.Fatal("invalid isolation accepted")
	}
	for _, path := range []string{"http://other/", "//other", "/%2fother", "/x?auth=1", "/x#frag", "/x%0a"} {
		bad := p
		bad.Path = path
		if bad.Validate("http", 2) == nil {
			t.Fatal(path)
		}
	}
	entries := ServiceEntriesFromRules([]HTTPRule{{ID: 2, HealthCheck: &p}}, []L4Rule{{ID: 4}})
	raw, err := json.Marshal(entries)
	if err != nil {
		t.Fatal(err)
	}
	var decoded []ServiceEntry
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	h, l, err := ProjectServiceEntries(decoded)
	if err != nil || h[0].HealthCheck == nil || *h[0].HealthCheck != p || l[0].HealthCheck != nil {
		t.Fatal(string(raw), err)
	}
}
