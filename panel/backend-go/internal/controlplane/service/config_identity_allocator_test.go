package service

import (
	"context"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

type allocatorServiceStore struct {
	agents   []storage.AgentRow
	http     map[string][]storage.HTTPRuleRow
	l4       map[string][]storage.L4RuleRow
	services []storage.Service
}

func (s allocatorServiceStore) ListAgents(context.Context) ([]storage.AgentRow, error) {
	return s.agents, nil
}

func (s allocatorServiceStore) ListHTTPRules(_ context.Context, agentID string) ([]storage.HTTPRuleRow, error) {
	return s.http[agentID], nil
}

func (s allocatorServiceStore) ListL4Rules(_ context.Context, agentID string) ([]storage.L4RuleRow, error) {
	return s.l4[agentID], nil
}

func (s allocatorServiceStore) LoadLocalAgentState(context.Context) (storage.LocalAgentStateRow, error) {
	return storage.LocalAgentStateRow{}, nil
}

func (s allocatorServiceStore) ListRelayListeners(context.Context, string) ([]storage.RelayListenerRow, error) {
	return nil, nil
}

func (s allocatorServiceStore) ListManagedCertificates(context.Context) ([]storage.ManagedCertificateRow, error) {
	return nil, nil
}

func (s allocatorServiceStore) ListServices(context.Context) ([]storage.Service, error) {
	return s.services, nil
}

func allocatorTestServices() []storage.Service {
	return []storage.Service{
		{
			ID: 40, Kind: storage.ServiceKindWeb, EntryAgentID: "edge-a", Enabled: true, Revision: 31,
			Entry:    storage.ServiceEntryPoint{FrontendURL: "https://a.example.com"},
			Backends: []storage.ServiceBackend{{URL: "http://10.0.0.1"}},
			State: storage.ServiceState{Cutover: &storage.ServiceCutover{Mode: storage.ServiceCutoverReplace, Previous: &storage.ServiceCutoverEntry{
				EntryID: 41, Revision: 44,
				Config: storage.Service{Kind: storage.ServiceKindWeb, EntryAgentID: "edge-b", Entry: storage.ServiceEntryPoint{FrontendURL: "https://a.example.com"}},
			}}},
		},
		{
			ID: 7, Kind: storage.ServiceKindPort, EntryAgentID: "edge-b", Enabled: true, Revision: 12,
			Entry:    storage.ServiceEntryPoint{Protocol: "tcp", ListenPort: 2222},
			Backends: []storage.ServiceBackend{{Host: "10.0.0.2", Port: 22}},
		},
	}
}

func TestConfigIdentityAllocatorSeedsServicePool(t *testing.T) {
	allocator := newConfigIdentityAllocator(configIdentityAllocatorState{
		Agents:    []storage.AgentRow{{ID: "edge-a"}, {ID: "edge-b"}},
		HTTPRules: []storage.HTTPRuleRow{{ID: 3, AgentID: "edge-a", Revision: 2}},
		Services:  allocatorTestServices(),
	})
	// Preferred IDs held by services, their previous cutover entries or legacy
	// rules are not handed out again.
	for _, preferred := range []int{40, 41, 7, 3} {
		if got := allocator.AllocateServiceID(preferred); got == preferred {
			t.Fatalf("preferred id %d was reused", preferred)
		}
	}
	if got := allocator.AllocateRuleID(8); got != 8 {
		t.Fatalf("free preferred id = %d, want 8", got)
	}
	// Revision floors include the compiled service entries of each agent.
	if got := allocator.AllocateRevisionForAgent("edge-a", 0); got != 32 {
		t.Fatalf("edge-a revision = %d, want 32", got)
	}
	if got := allocator.AllocateRevisionForAgent("edge-b", 0); got != 45 {
		t.Fatalf("edge-b revision = %d, want 45", got)
	}
}

func TestConfigIdentityAllocatorContinuesRuleSequence(t *testing.T) {
	allocator := newConfigIdentityAllocator(configIdentityAllocatorState{
		HTTPRules: []storage.HTTPRuleRow{{ID: 5, AgentID: "edge-a"}},
		L4Rules:   []storage.L4RuleRow{{ID: 9, AgentID: "edge-b"}},
		Services:  allocatorTestServices(),
	})
	if got := allocator.AllocateServiceID(0); got != 42 {
		t.Fatalf("next service id = %d, want 42", got)
	}
	if got := allocator.AllocateRuleID(0); got != 43 {
		t.Fatalf("rules and services share one pool: got %d, want 43", got)
	}
}

func TestConfigIdentityAllocatorLoadsServicesFromStore(t *testing.T) {
	store := allocatorServiceStore{
		agents:   []storage.AgentRow{{ID: "edge-a"}, {ID: "edge-b"}},
		http:     map[string][]storage.HTTPRuleRow{"edge-a": {{ID: 50, AgentID: "edge-a"}}},
		services: allocatorTestServices(),
	}
	allocator, err := newConfigIdentityAllocatorFromStore(context.Background(), config.Config{}, store)
	if err != nil {
		t.Fatal(err)
	}
	// Rule-era rows are runtime projections of services; the allocator reads
	// only services once the store lists them.
	if got := allocator.AllocateServiceID(0); got != 42 {
		t.Fatalf("next id = %d, want 42 (rule tables must not be read)", got)
	}
	if got := allocator.AllocateServiceID(41); got == 41 {
		t.Fatalf("previous cutover entry id must stay reserved")
	}
	if got := allocator.AllocateRevisionForAgent("edge-b", 0); got != 45 {
		t.Fatalf("edge-b revision = %d, want 45", got)
	}
}
