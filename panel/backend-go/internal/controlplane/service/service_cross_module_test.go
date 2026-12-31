package service

import (
	"errors"
	"testing"
)

// Cross-module references to services (R15) and service center write
// guards, fast tier.

// Nodes are authorized before planning asks any node to probe: a caller
// without access to a node gets the authorization error from preview and
// create, and no probe task is dispatched.
func TestServiceCenterAuthorizesNodesBeforeProbing(t *testing.T) {
	h := newServiceCenterHarness(t)
	for _, tc := range []struct {
		name  string
		input ServiceInput
		deny  string
	}{
		{"entry", webInput("edge-b", "", "http://denied-entry.example.com", "http://10.0.0.8:8096"), "agent|edge-b"},
		{"service node", webInput("edge-a", "edge-b", "http://denied-service.example.com", "http://10.0.0.8:8096"), "agent|edge-b"},
		{"port", portInput("edge-b", "", 2300, "10.0.0.5", 22), "agent|edge-b"},
	} {
		deny := &scAuthorizer{deny: map[string]bool{tc.deny: true}}
		h.probes.calls = nil
		if _, err := h.svc.Preview(deny.ctx(), nil, tc.input); !errors.Is(err, errScDenied) {
			t.Fatalf("%s: preview = %v, want denied", tc.name, err)
		}
		if _, err := h.svc.Create(deny.ctx(), tc.input); !errors.Is(err, errScDenied) {
			t.Fatalf("%s: create = %v, want denied", tc.name, err)
		}
		if len(h.probes.calls) != 0 {
			t.Fatalf("%s: probes dispatched before authorization: %v", tc.name, h.probes.calls)
		}
		if len(h.store.services) != 0 {
			t.Fatalf("%s: denied create was stored", tc.name)
		}
	}
}
