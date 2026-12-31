package service

import (
	"strings"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/marketplace"
	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

// PluginPolicyService is an authorized rule's dependency on a policy
// instance. Applying a default policy does not create a plugin binding.
type PluginPolicyService struct {
	InstanceID string `json:"instance_id"`
	ServiceID  int    `json:"service_id"`
	Name       string `json:"name,omitempty"`
	AgentID    string `json:"agent_id"`
}

func (d PluginDetail) ProjectsAgentPolicy() bool {
	return pluginsdk.RuntimeProjectsAgentPolicy(d.Package.Runtime)
}

// The final set of implicit IP/WAF stages depends on the composed Agent
// catalog and entry overrides. Explicit references are a verified subset.
func (d PluginDetail) HasAutomaticEntryPolicies() bool {
	runtime := d.Package.Runtime
	return len(d.Instances) > 0 && d.Plugin.ActiveSourceKind == marketplace.SourceKindOfficial &&
		pluginsdk.RuntimeProjectsControlPlaneUIAndAgentPolicy(runtime) &&
		(strings.EqualFold(strings.TrimSpace(runtime.PolicyKind), "waf") || d.Plugin.PluginID == "ip-policy")
}

type pluginPolicyMember struct {
	instanceID string
	targets    map[string]bool
}

// Index the two generations separately. Pairing new chain names with old
// targets (or vice versa) would invent dependencies while a rollout is pending.
func (d PluginDetail) policyMembers(localAgentID string) map[string][]pluginPolicyMember {
	byChain := make(map[string][]pluginPolicyMember)
	runtime := d.Package.Runtime
	if !d.ProjectsAgentPolicy() {
		return byChain
	}
	global := pluginsdk.RuntimeProjectsControlPlaneUIAndAgentPolicy(runtime)
	add := func(id string, chains, targets []string) {
		if id == "" {
			return
		}
		member := pluginPolicyMember{instanceID: id}
		if global {
			// Same defaults as storage's Agent policy projection.
			if len(chains) == 0 {
				chains = []string{id}
			}
		} else {
			if len(targets) == 0 {
				targets = []string{localAgentID}
			}
			member.targets = make(map[string]bool, len(targets))
			for _, agent := range targets {
				if agent = strings.TrimSpace(agent); agent != "" {
					member.targets[agent] = true
				}
			}
		}
		for _, chain := range chains {
			if chain = strings.TrimSpace(chain); chain != "" {
				byChain[chain] = append(byChain[chain], member)
			}
		}
	}
	for _, instance := range d.Instances {
		id := strings.TrimSpace(instance.ID)
		if instance.ConfigVersion > 0 {
			add(id, instance.PolicyChains, instance.Targets)
		}
		if instance.PendingOperationID != "" && instance.PendingOperationID == d.Plugin.PendingOperationID &&
			instance.PendingVersion > 0 && instance.DesiredEnabled {
			targets := instance.PendingTargets
			if targets == nil {
				targets = instance.Targets
			}
			add(id, instance.PendingPolicyChains, targets)
		}
	}
	return byChain
}

// PolicyServices covers both entries that a policy change can affect during
// a cutover. Include a service only once for each instance and entry node.
func (u *ServiceUsage) PolicyServices(detail PluginDetail, localAgentID string) ([]PluginPolicyService, error) {
	members := detail.policyMembers(localAgentID)
	refs := []PluginPolicyService{}
	if len(members) == 0 {
		return refs, nil
	}
	seen := make(map[PluginPolicyService]bool)
	for i := range u.snapshot.views {
		row := &u.snapshot.views[i]
		match := func(chain, agent string) error {
			for _, member := range members[strings.TrimSpace(chain)] {
				if member.targets != nil && !member.targets[agent] {
					continue
				}
				ok, err := u.allowed(i)
				if err != nil || !ok {
					return err
				}
				ref := PluginPolicyService{InstanceID: member.instanceID, ServiceID: row.ID, Name: strings.TrimSpace(row.Name), AgentID: agent}
				if !seen[ref] {
					seen[ref] = true
					refs = append(refs, ref)
				}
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
