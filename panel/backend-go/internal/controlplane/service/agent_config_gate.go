package service

import (
	"strings"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

// Agent configuration gate (snapshot protocol v2).
//
// Remote agents that do not report storage.ServiceSnapshotCapability cannot
// decode service snapshots. Their configuration delivery is withheld: no new
// desired revision is issued for them, heartbeats report has_update=false and
// the agent keeps running its last applied configuration. Version policy and
// upgrade package delivery continue unchanged, so the agent can upgrade; the
// first heartbeat that reports the capability opens the gate and issues the
// latest revision. The embedded local agent ships with the control plane and
// is never gated.

// agentConfigBlockedReason returns storage.AgentConfigBlockedNeedsUpgrade for a
// gated remote agent and "" otherwise.
func (s *agentService) agentConfigBlockedReason(row storage.AgentRow) string {
	local := row.IsLocal || (strings.TrimSpace(row.ID) != "" && row.ID == s.cfg.LocalAgentID)
	return storage.AgentConfigBlockedReason(row, local)
}

// withheldHeartbeatSnapshot keeps a gated agent on its current desired
// revision. The live snapshot is still returned so the version package overlay
// is delivered, but its configuration identity never advances.
func withheldHeartbeatSnapshot(snapshot storage.Snapshot, metadata storage.AgentSnapshotMetadata) storage.Snapshot {
	snapshot = heartbeatRevisionSnapshot(snapshot)
	snapshot.Revision = int64(metadata.DesiredRevision)
	return snapshot
}
