package revision

import (
	"strings"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/dependency"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

type DependencyAction = dependency.Action

const (
	DependencyActionApply  = dependency.ActionApply
	DependencyActionDelete = dependency.ActionDelete
)

func validateDependencyAction(action DependencyAction) error {
	switch action {
	case "", DependencyActionApply, DependencyActionDelete:
		return nil
	default:
		return wrapError(ErrorCodeInvalidRequest, "unsupported dependency action %q", action)
	}
}

// withoutConfigBlockedTargets removes agents whose configuration is withheld
// (needs_upgrade) from a dependency plan. They receive no revision in this
// operation, so no node may wait for them: their resources are validated while
// building the plan, and the last configuration they applied stays in effect.
func withoutConfigBlockedTargets(plan dependency.Plan, targets []Target) (dependency.Plan, error) {
	blocked := make(map[string]struct{})
	for _, target := range targets {
		if target.configBlocked != "" {
			blocked[target.AgentID] = struct{}{}
		}
	}
	if len(blocked) == 0 {
		return plan, nil
	}
	nodes := make([]dependency.Node, 0, len(plan.Nodes))
	for _, node := range plan.Nodes {
		if _, skip := blocked[node.AgentID]; !skip {
			nodes = append(nodes, node)
		}
	}
	edges := make([]dependency.Edge, 0, len(plan.Edges))
	for _, edge := range plan.Edges {
		_, fromBlocked := blocked[edge.FromAgentID]
		_, toBlocked := blocked[edge.ToAgentID]
		if !fromBlocked && !toBlocked {
			edges = append(edges, edge)
		}
	}
	return dependency.NewPlan(plan.OperationID, plan.Action, nodes, edges)
}

func appendDependencyPlan(
	ledger *storage.RevisionLedgerWrite,
	operationID string,
	action DependencyAction,
	targets []Target,
	allocated map[string]int64,
	before map[string]storage.Snapshot,
	after map[string]storage.Snapshot,
	now time.Time,
) error {
	if action == "" || len(ledger.Revisions) == 0 {
		return nil
	}

	revisions := make([]dependency.SnapshotRevision, 0, len(targets))
	for _, target := range targets {
		revisionNumber := allocated[target.AgentID]
		snapshot := after[target.AgentID]
		if action == DependencyActionDelete {
			snapshot = before[target.AgentID]
		} else {
			stampSnapshotRevision(&snapshot, revisionNumber)
		}
		// Dependency plans are immutable revision artifacts too. PKI security is
		// heartbeat runtime state and must be removed for both apply and delete,
		// including the delete before-image path.
		snapshot.PKISecurity = nil
		revisions = append(revisions, dependency.SnapshotRevision{
			AgentID: target.AgentID, Revision: revisionNumber, Snapshot: snapshot,
		})
	}

	opposite := before
	if action == DependencyActionDelete {
		opposite = after
	}
	plan, err := dependency.BuildMutationPlan(operationID, action, revisions, opposite)
	if err != nil {
		return NewError(ErrorCodeUnprocessable, "dependency plan is invalid", err)
	}
	plan, err = withoutConfigBlockedTargets(plan, targets)
	if err != nil {
		return NewError(ErrorCodeUnprocessable, "dependency plan is invalid", err)
	}
	payload, err := plan.Marshal()
	if err != nil {
		return NewError(ErrorCodeUnprocessable, "dependency plan is invalid", err)
	}
	digest := plan.Digest()
	if strings.TrimSpace(digest) == "" {
		return NewError(ErrorCodeInternal, "dependency plan digest could not be computed", nil)
	}
	artifactID := "dependency-plan-" + digest
	ledger.Artifacts = append(ledger.Artifacts, storage.GenerationArtifactRow{
		ID: artifactID, Kind: storage.GenerationArtifactKindDependencyPlan,
		SHA256: digest, Payload: payload, SizeBytes: int64(len(payload)), CreatedAt: now,
	})
	for _, revision := range ledger.Revisions {
		ledger.ArtifactRefs = append(ledger.ArtifactRefs, storage.AgentRevisionArtifactRow{
			AgentID: revision.AgentID, Revision: revision.Revision,
			ArtifactID: artifactID, Role: storage.RevisionArtifactRoleDependencyPlan,
			CreatedAt: now,
		})
	}
	return nil
}
