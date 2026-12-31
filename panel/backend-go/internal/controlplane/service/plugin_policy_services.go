package service

import "strings"

// PluginPolicyService is an authorized rule's dependency on a policy
// instance. Applying a default policy does not create a plugin binding.
type PluginPolicyService struct {
	InstanceID string `json:"instance_id"`
	ServiceID  int    `json:"service_id"`
	Name       string `json:"name,omitempty"`
	AgentID    string `json:"agent_id"`
}

// PolicyServices covers both entries that a policy change can affect during
// a cutover. Include a service only once for each instance and entry node.
func (u *ServiceUsage) PolicyServices(instances []PluginInstanceDetail) ([]PluginPolicyService, error) {
	ids := make(map[string]bool, len(instances))
	for _, instance := range instances {
		if id := strings.TrimSpace(instance.ID); id != "" {
			ids[id] = true
		}
	}
	refs := []PluginPolicyService{}
	for i := range u.snapshot.views {
		row := &u.snapshot.views[i]
		match := func(id, agent string) error {
			id = strings.TrimSpace(id)
			if !ids[id] {
				return nil
			}
			ok, err := u.allowed(i)
			if err != nil || !ok {
				return err
			}
			ref := PluginPolicyService{InstanceID: id, ServiceID: row.ID, Name: strings.TrimSpace(row.Name), AgentID: agent}
			if len(refs) == 0 || refs[len(refs)-1] != ref {
				refs = append(refs, ref)
			}
			return nil
		}
		if row.PolicyRef != nil {
			if err := match(row.PolicyRef.ID, row.EntryAgentID); err != nil {
				return nil, err
			}
		}
		if cutover := row.State.Cutover; cutover != nil && cutover.Previous != nil {
			prev := &cutover.Previous.Config
			if prev.PolicyRef != nil {
				if err := match(prev.PolicyRef.ID, prev.EntryAgentID); err != nil {
					return nil, err
				}
			}
		}
	}
	return refs, nil
}
