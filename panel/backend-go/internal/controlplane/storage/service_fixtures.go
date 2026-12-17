package storage

import (
	"context"
	"fmt"
	"strings"
)

// SeedHTTPRuleServices stores rule-era HTTP entries of one agent as web
// services: every web service entered on agentID is replaced by one service
// per row (same ID, entry token and revision), converted with the migration
// converter. It exists for test fixtures and tooling that describe runtime
// entries in the rule-era shape; the control plane writes services through
// the service center.
func (s *GormStore) SeedHTTPRuleServices(ctx context.Context, agentID string, rows []HTTPRuleRow) error {
	if agentID == "" {
		agentID = s.localAgentID
	}
	normalized := make([]HTTPRuleRow, 0, len(rows))
	for _, row := range rows {
		row.AgentID = agentID
		normalizeHTTPRuleRow(&row)
		normalized = append(normalized, row)
	}
	return s.seedRuleServices(ctx, agentID, ServiceKindWeb, normalized, nil)
}

// SeedL4RuleServices is SeedHTTPRuleServices for L4 entries (port services).
func (s *GormStore) SeedL4RuleServices(ctx context.Context, agentID string, rows []L4RuleRow) error {
	if agentID == "" {
		agentID = s.localAgentID
	}
	normalized := make([]L4RuleRow, 0, len(rows))
	for _, row := range rows {
		row.AgentID = agentID
		normalizeL4RuleRow(&row)
		normalized = append(normalized, row)
	}
	return s.seedRuleServices(ctx, agentID, ServiceKindPort, nil, normalized)
}

func (s *GormStore) seedRuleServices(ctx context.Context, agentID, kind string, httpRows []HTTPRuleRow, l4Rows []L4RuleRow) error {
	listeners, err := s.ListRelayListeners(ctx, "")
	if err != nil {
		return err
	}
	conversion := ConvertLegacyServices(LegacyServiceInput{HTTPRules: httpRows, L4Rules: l4Rows, RelayListeners: listeners})
	keep := make(map[int]struct{}, len(conversion.Services))
	for index := range conversion.Services {
		conversion.Services[index].State.Legacy = nil
		keep[conversion.Services[index].ID] = struct{}{}
	}
	existing, err := s.ListServices(ctx)
	if err != nil {
		return err
	}
	for _, service := range existing {
		if service.Kind != kind || strings.TrimSpace(service.EntryAgentID) != agentID {
			// Services share one ID space; a rule-era fixture must not
			// silently replace a service of another kind or entry agent.
			if _, collides := keep[service.ID]; collides {
				return fmt.Errorf("service id %d is already used by a %s service on agent %q", service.ID, service.Kind, service.EntryAgentID)
			}
			continue
		}
		if _, kept := keep[service.ID]; kept {
			continue
		}
		if err := s.DeleteService(ctx, service.ID); err != nil {
			return err
		}
	}
	return s.SaveServices(ctx, conversion.Services)
}
