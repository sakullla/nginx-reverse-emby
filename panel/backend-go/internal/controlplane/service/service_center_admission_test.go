package service

import (
	"context"
	"errors"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service/servicespec"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

var errScDenied = errors.New("forbidden by test authorizer")

// scAuthorizer records every referenced-resource check and denies the
// listed "kind|id" pairs.
type scAuthorizer struct {
	deny  map[string]bool
	calls []string
}

func (a *scAuthorizer) ctx() context.Context {
	return WithResourceAuthorizer(context.Background(), func(_ context.Context, kind, id string) error {
		key := kind + "|" + id
		a.calls = append(a.calls, key)
		if a.deny[key] {
			return errScDenied
		}
		return nil
	})
}

func (a *scAuthorizer) checked(key string) bool {
	for _, call := range a.calls {
		if call == key {
			return true
		}
	}
	return false
}

func (h *scHarness) addSharedListener(id int, agentID string, port int) {
	h.addListener(storage.RelayListenerRow{ID: id, AgentID: agentID, Name: "shared", ListenPort: port, PublicPort: port, PublicHost: "203.0.113.9"})
}

func TestServiceCenterAuthorizesReferencedResources(t *testing.T) {
	h := newServiceCenterHarness(t)
	h.addSharedListener(9, "home", 9443)
	h.store.profiles = []storage.EgressProfileRow{{ID: 3, Name: "socks", Type: "direct", Enabled: true}}

	// Explicit relay layers and the egress profile are checked.
	explicit := webInput("edge-a", "", "http://media.example.com", "http://198.51.100.20:8096")
	explicit.Routing = storage.ServiceRouting{PathMode: storage.ServicePathCustom, RelayLayers: [][]int{{9}}}
	profile := 3
	explicit.EgressProfileID = &profile
	allow := &scAuthorizer{}
	created, err := h.svc.Create(allow.ctx(), explicit)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"agent|edge-a", "relay_listener|home:9", "egress_profile|3"} {
		if !allow.checked(key) {
			t.Fatalf("%s was not authorized; checks %v", key, allow.calls)
		}
	}

	for name, key := range map[string]string{"listener": "relay_listener|home:9", "egress": "egress_profile|3", "agent": "agent|edge-b"} {
		deny := &scAuthorizer{deny: map[string]bool{key: true}}
		input := explicit
		input.EntryAgentID = "edge-b"
		input.Entry.FrontendURL = "http://" + name + ".example.com"
		before := len(h.store.services)
		if _, err := h.svc.Create(deny.ctx(), input); !errors.Is(err, errScDenied) {
			t.Fatalf("%s: create with a denied %s = %v", name, key, err)
		}
		if len(h.store.services) != before {
			t.Fatalf("%s: denied create was stored", name)
		}
	}
	// Preview runs the same gates.
	deny := &scAuthorizer{deny: map[string]bool{"relay_listener|home:9": true}}
	if _, err := h.svc.Preview(deny.ctx(), &created.Service.ID, serviceInputFromService(h.stored(created.Service.ID))); !errors.Is(err, errScDenied) {
		t.Fatalf("preview with a denied listener = %v", err)
	}
}

func TestServiceCenterCommitRechecksConflictsOnFreshFacts(t *testing.T) {
	h := newServiceCenterHarness(t)
	facts, err := h.svc.loadFacts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	plan, err := h.svc.plan(context.Background(), facts, planRequest{input: portInput("edge-a", "", 2222, "10.0.0.5", 22), id: 50})
	if err != nil {
		t.Fatal(err)
	}
	// Another write claimed the port after planning.
	h.create(portInput("edge-a", "", 2222, "10.0.0.6", 22))
	if _, err := h.svc.persistPlan(context.Background(), facts, plan, "service.create", nil, nil); !errors.Is(err, servicespec.ErrConflict) {
		t.Fatalf("stale plan commit = %v", err)
	}
	if _, stored := h.store.services[50]; stored {
		t.Fatal("conflicting service was stored")
	}
}
