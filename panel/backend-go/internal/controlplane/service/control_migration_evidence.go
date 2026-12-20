package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/pkicrypto"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/pluginhost"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

type migrationParticipant struct {
	id      string
	local   bool
	desired int64
	applied int64
}

type migrationRelayEdge struct {
	listenerID int
	transport  string
}

type migrationManifest struct {
	agents       []migrationParticipant
	probeTargets map[string][]storage.RelayListener
	edges        map[string]map[migrationRelayEdge]storage.RelayListener
	plugins      map[string]map[string]migrationRPCInstance
	missing      []ControlMigrationBlocker
}

type migrationRelayProof struct {
	Generation            string    `json:"generation"`
	PeerGeneration        string    `json:"peer_generation"`
	ConnectionID          string    `json:"connection_id"`
	ListenerID            int       `json:"listener_id"`
	ListenerRevision      int64     `json:"listener_revision"`
	Transport             string    `json:"transport"`
	PKIDomainID           string    `json:"pki_domain_id"`
	PKIEpoch              int64     `json:"pki_epoch"`
	SecurityRevision      int64     `json:"security_revision"`
	LocalAgentID          string    `json:"local_agent_id"`
	LocalCertificateID    string    `json:"local_certificate_id"`
	LocalCAGeneration     int64     `json:"local_ca_generation"`
	PeerAgentID           string    `json:"peer_agent_id"`
	PeerCertificateSerial string    `json:"peer_certificate_serial"`
	PeerCAGeneration      int64     `json:"peer_ca_generation"`
	TLSVersion            uint16    `json:"tls_version"`
	TLSGroup              string    `json:"tls_group"`
	ObservedAt            time.Time `json:"observed_at"`
	ExpiresAt             time.Time `json:"expires_at"`
	Blocker               string    `json:"blocker"`
}

type migrationChannelProof struct {
	SessionID          string               `json:"session_id"`
	ActiveConnectionID string               `json:"active_connection_id"`
	Role               string               `json:"role"`
	PeerAgentID        string               `json:"peer_agent_id"`
	Proof              *migrationRelayProof `json:"proof"`
	Blocker            string               `json:"blocker"`
}

type ControlMigrationRPCProof = pluginhost.StrictRPCReadiness

type migrationRPCInstance struct {
	runtimeGeneration string
	packageDigest     string
}

type migrationNodeTopology struct {
	revision  int64
	listeners []storage.RelayListener
	paths     [][][]int
	rpc       map[string]migrationRPCInstance
}

func (m migrationManifest) containsAgent(id string) bool {
	_, found := slices.BinarySearchFunc(m.agents, id, func(agent migrationParticipant, id string) int { return strings.Compare(agent.id, id) })
	return found
}

func (m *ControlMigration) loadNodeMigrationTopology(ctx context.Context, node migrationParticipant) (migrationNodeTopology, bool, error) {
	empty := migrationNodeTopology{revision: node.applied}
	if node.applied == 0 {
		return empty, true, nil
	}
	if cached, found := m.topologies[node.id]; found && cached.revision == node.applied {
		return cached, true, nil
	}
	artifact, found, err := m.options.Store.LoadCoordinatorRuntimeSnapshot(ctx, node.id, node.applied)
	if err != nil || !found {
		return empty, found, err
	}
	topology := empty
	topology.listeners = artifact.Snapshot.RelayListeners
	for _, rule := range artifact.Snapshot.Rules {
		if path := migrationRelayPath(rule.RelayLayers, rule.RelayChain); len(path) > 0 {
			topology.paths = append(topology.paths, path)
		}
	}
	for _, rule := range artifact.Snapshot.L4Rules {
		if path := migrationRelayPath(rule.RelayLayers, rule.RelayChain); len(path) > 0 {
			topology.paths = append(topology.paths, path)
		}
	}
	topology.rpc = projectedMigrationRPC(artifact)
	m.topologies[node.id] = topology
	return topology, true, nil
}

func projectedMigrationRPC(artifact storage.CoordinatorRuntimeSnapshot) map[string]migrationRPCInstance {
	var instances map[string]migrationRPCInstance
	for _, plugin := range artifact.Snapshot.PluginGenerations {
		if plugin.Runtime.Kind != "rpc-service" {
			continue
		}
		if instances == nil {
			instances = make(map[string]migrationRPCInstance)
		}
		// The RPC host starts each instance under the applied runtime generation.
		// The plugin's projection ID identifies its provider for this snapshot.
		instances[plugin.InstanceID] = migrationRPCInstance{artifact.Revision.RuntimeGenerationID, plugin.PackageDigest}
	}
	return instances
}

func migrationRelayPath(layers [][]int, chain []int) [][]int {
	if len(layers) == 0 {
		for _, id := range chain {
			layers = append(layers, []int{id})
		}
	}
	return layers
}

func (m *ControlMigration) migrationParticipants(ctx context.Context, agents []storage.AgentRow, revisionPointer func(context.Context, string) (storage.AgentRevisionPointerRow, bool, error)) ([]migrationParticipant, error) {
	participants := make([]migrationParticipant, 0, len(agents)+1)
	if m.options.LocalEnabled {
		agents = slices.Clone(agents)
		agents = append(agents, storage.AgentRow{ID: m.options.LocalID, IsLocal: true})
	}
	for _, row := range agents {
		local := row.IsLocal || row.ID == m.options.LocalID
		if local && (!m.options.LocalEnabled || row.ID != m.options.LocalID) {
			continue
		}
		if row.ID == "" {
			continue
		}
		pointer, found, err := revisionPointer(ctx, row.ID)
		if err != nil {
			return nil, err
		}
		desired, applied := int64(row.DesiredRevision), int64(row.CurrentRevision)
		if found {
			desired, applied = max(desired, pointer.DesiredRevision), max(applied, pointer.AppliedRevision)
		}
		participants = append(participants, migrationParticipant{row.ID, local, desired, applied})
	}
	slices.SortFunc(participants, func(a, b migrationParticipant) int { return strings.Compare(a.id, b.id) })
	return slices.CompactFunc(participants, func(a, b migrationParticipant) bool { return a.id == b.id }), nil
}

func (m *ControlMigration) loadMigrationManifest(ctx context.Context, agents []storage.AgentRow, pki storage.PKICanonicalState) (migrationManifest, error) {
	participants, err := m.migrationParticipants(ctx, agents, m.options.Store.GetAgentRevisionPointer)
	if err != nil {
		return migrationManifest{}, err
	}
	manifest := migrationManifest{
		agents: participants, probeTargets: make(map[string][]storage.RelayListener),
		edges: make(map[string]map[migrationRelayEdge]storage.RelayListener), plugins: make(map[string]map[string]migrationRPCInstance),
	}

	targets := make(map[int]storage.RelayListener)
	topologies := make(map[string]migrationNodeTopology, len(participants))
	for _, participant := range participants {
		topology, found, err := m.loadNodeMigrationTopology(ctx, participant)
		if err != nil {
			return migrationManifest{}, err
		}
		if !found {
			manifest.missing = append(manifest.missing, ControlMigrationBlocker{
				AgentID: participant.id, Kind: "agent", Code: "applied_revision_unknown",
			})
			continue
		}
		topologies[participant.id] = topology
		manifest.plugins[participant.id] = topology.rpc
		for _, listener := range topology.listeners {
			if old, present := targets[listener.ID]; !present || old.Revision < listener.Revision {
				targets[listener.ID] = listener
			}
		}
	}
	for id := range m.topologies {
		if !manifest.containsAgent(id) {
			delete(m.topologies, id)
		}
	}
	for _, identity := range pki.Identities {
		if identity.Kind != storage.PKIIdentityKindListener || identity.State != storage.PKIIdentityStateActive || identity.CurrentCertificateID == nil {
			continue
		}
		id, err := strconv.Atoi(identity.ListenerID)
		listener, found := targets[id]
		if err != nil || !found || listener.AgentID != identity.AgentID {
			continue
		}
		listener.PKIIdentityID, listener.PKIIdentityState = identity.ID, identity.State
		listener.PKICertificateID = *identity.CurrentCertificateID
		targets[id] = listener
	}
	for _, participant := range participants {
		for _, path := range topologies[participant.id].paths {
			manifest.addRelayEdges(participant.id, path, targets)
		}
	}
	for agentID, edges := range manifest.edges {
		seen := make(map[int]bool, len(edges))
		for _, target := range edges {
			if !seen[target.ID] {
				manifest.probeTargets[agentID] = append(manifest.probeTargets[agentID], target)
				seen[target.ID] = true
			}
		}
		slices.SortFunc(manifest.probeTargets[agentID], func(a, b storage.RelayListener) int { return a.ID - b.ID })
	}
	return manifest, nil
}

func (manifest *migrationManifest) addRelayEdges(owner string, layers [][]int, targets map[int]storage.RelayListener) {
	sources := []string{owner}
	for _, layer := range layers {
		next := make([]string, 0, len(layer))
		for _, id := range layer {
			listener, found := targets[id]
			if !found || !listener.Enabled {
				manifest.missing = append(manifest.missing, ControlMigrationBlocker{
					AgentID: owner, Kind: "relay", Resource: strconv.Itoa(id), Code: "relay_listener_unavailable",
				})
				continue
			}
			next = append(next, listener.AgentID)
			if listener.TLSMode != "pki_mtls" {
				manifest.missing = append(manifest.missing, ControlMigrationBlocker{
					AgentID: listener.AgentID, Kind: "relay", Resource: strconv.Itoa(id), Code: "relay_pki_activation_pending",
				})
				continue
			}
			for _, source := range sources {
				edges := manifest.edges[source]
				if edges == nil {
					edges = make(map[migrationRelayEdge]storage.RelayListener)
					manifest.edges[source] = edges
				}
				if listener.TransportMode == "quic" {
					edges[migrationRelayEdge{id, "quic"}] = listener
					if !listener.AllowTransportFallback {
						continue
					}
				}
				edges[migrationRelayEdge{id, "tls_tcp"}] = listener
			}
		}
		sources = next
	}
}

func (m *ControlMigration) collectLocal(ctx context.Context, manifest migrationManifest) (AgentControlMigrationReport, error) {
	if !m.options.LocalEnabled {
		return AgentControlMigrationReport{}, nil
	}
	if m.options.LocalReport == nil {
		return AgentControlMigrationReport{}, ErrPKIRuntimeUnavailable
	}
	return m.options.LocalReport(ctx, manifest.probeTargets[m.options.LocalID])
}

type migrationCertificates struct {
	certificates map[string]storage.PKICertificateRow
	activeOwners map[string]storage.PKIIdentityRow
	serials      map[string]string
}

func indexMigrationCertificates(pki storage.PKICanonicalState) migrationCertificates {
	index := migrationCertificates{
		certificates: make(map[string]storage.PKICertificateRow, len(pki.Certificates)),
		activeOwners: make(map[string]storage.PKIIdentityRow, len(pki.Identities)),
		serials:      make(map[string]string, len(pki.Certificates)),
	}
	for _, cert := range pki.Certificates {
		if cert.Status == storage.PKICertificateStatusActive {
			index.certificates[cert.ID] = cert
			index.serials[cert.SerialHex] = cert.ID
		}
	}
	for _, identity := range pki.Identities {
		if identity.State == storage.PKIIdentityStateActive && identity.CurrentCertificateID != nil {
			index.activeOwners[*identity.CurrentCertificateID] = identity
		}
	}
	return index
}

func (c migrationCertificates) current(id, owner, kind, authority string, now time.Time) bool {
	cert, ok := c.certificates[id]
	identity := c.activeOwners[id]
	return ok && identity.AgentID == owner && identity.Kind == kind && cert.AuthorityID == authority &&
		!now.Before(cert.NotBefore) && now.Before(cert.NotAfter)
}

func (m *ControlMigration) agentBlockers(manifest migrationManifest, pki storage.PKICanonicalState, active storage.PKIAuthorityRow, state storage.PKITransportMigrationState, local AgentControlMigrationReport, localErr error, now time.Time, strictRoot bool) []ControlMigrationBlocker {
	certificates := indexMigrationCertificates(pki)
	var blockers []ControlMigrationBlocker
	channels := make(map[string][]migrationChannelEndpoint)
	generations := make(map[string]string, len(manifest.agents))
	for _, participant := range manifest.agents {
		generations[participant.id] = m.reports[participant.id].report.Generation
	}
	if m.options.LocalEnabled {
		generations[m.options.LocalID] = local.Generation
	}
	for _, participant := range manifest.agents {
		id := participant.id
		observation := m.reports[id]
		report := observation.report
		handshake := m.handshakes[id]
		if participant.local {
			report = local
			if localErr != nil {
				blockers = append(blockers, ControlMigrationBlocker{AgentID: id, Kind: "agent", Code: "embedded_readiness_unavailable"})
				continue
			}
		} else {
			code := ""
			switch {
			case observation.receivedAt.Before(now.Add(-controlMigrationFreshness)):
				code = "agent_offline"
			case report.Version != pkicrypto.ControlMigrationVersion || report.Carrier != pkicrypto.ControlMigrationCarrierPOST:
				code = "agent_update_required"
			case !observation.inner || !report.Adopted || report.OperationID != controlMigrationOperationID(state.OperationID, pki.Settings.PKIEpoch):
				code = "tunnel_pending"
				if report.Blocker != "" {
					code = "tunnel_unavailable"
				}
			case m.taskStreams[id] == nil || m.taskStreams[id].Err() != nil:
				code = "task_stream_pending"
			case handshake.CertificateID != report.CertificateID ||
				!validControlMigrationTime(handshake.Server.At, handshake.ValidUntil, now) ||
				(strictRoot && (!handshake.Strict || handshake.Server.AuthorityID != active.ID ||
					!certificates.current(handshake.CertificateID, id, storage.PKIIdentityKindAgent, active.ID, now))):
				code = "control_handshake_pending"
			}
			if code != "" {
				blockers = append(blockers, ControlMigrationBlocker{AgentID: id, Kind: "agent", Code: code, LastProof: handshake.Server.At})
				continue
			}
		}
		if !strictRoot {
			continue
		}
		if participant.desired != participant.applied ||
			(!participant.local && observation.revision != participant.applied) {
			blockers = append(blockers, ControlMigrationBlocker{AgentID: id, Kind: "agent", Code: "revision_pending"})
			continue
		}
		if report.Generation == "" || report.PKIDomainID != pki.Settings.PKIDomainID || report.PKIEpoch != pki.Settings.PKIEpoch || report.SecurityRevision != pki.Settings.SecurityRevision ||
			report.CAGeneration != active.Generation || !certificates.current(report.CertificateID, id, storage.PKIIdentityKindAgent, active.ID, now) {
			blockers = append(blockers, ControlMigrationBlocker{AgentID: id, Kind: "agent", Code: "current_certificate_pending"})
			continue
		}
		if state.StrictCommittedAt != nil && (report.Mode != pkicrypto.TransportStrict || report.Blocker != "") {
			blockers = append(blockers, ControlMigrationBlocker{AgentID: id, Kind: "agent", Code: "strict_mode_pending", LastProof: handshake.Server.At})
			continue
		}
		blockers = append(blockers, migrationLinkBlockersWithHistory(manifest, id, report, certificates, active, now, channels, generations, m.channelProofs)...)
	}
	if strictRoot {
		if pki.Settings.UpgradeState != storage.PKIUpgradeStateTunnelMTLSOnly {
			blockers = append(blockers, ControlMigrationBlocker{Kind: "relay", Code: "relay_pki_activation_pending"})
		}
		blockers = append(blockers, manifest.missing...)
		for sessionID, endpoints := range channels {
			if len(endpoints) != 2 || endpoints[0].agent == endpoints[1].agent ||
				endpoints[0].role == endpoints[1].role || endpoints[0].peer != endpoints[1].agent ||
				endpoints[1].peer != endpoints[0].agent || endpoints[0].active != endpoints[1].active ||
				!channelConnectionsOverlap(endpoints[0].connections, endpoints[1].connections) {
				blockers = append(blockers, ControlMigrationBlocker{Kind: "channel", Resource: sessionID, Code: "channel_peer_pending"})
			}
		}
	}
	for source := range manifest.edges {
		if !slices.ContainsFunc(manifest.agents, func(agent migrationParticipant) bool { return agent.id == source }) {
			blockers = append(blockers, ControlMigrationBlocker{AgentID: source, Kind: "relay", Code: "relay_owner_unavailable"})
		}
	}
	slices.SortFunc(blockers, func(a, b ControlMigrationBlocker) int {
		return strings.Compare(a.AgentID+"\x00"+a.Kind+"\x00"+a.Resource, b.AgentID+"\x00"+b.Kind+"\x00"+b.Resource)
	})
	return blockers
}

type migrationChannelProofKey struct {
	agentID   string
	sessionID string
}

type migrationChannelEndpoint struct {
	agent, peer, role, active string
	connections               []string
}

func channelConnectionsOverlap(left, right []string) bool {
	for _, a := range left {
		if a == "" {
			continue
		}
		if slices.Contains(right, a) {
			return true
		}
	}
	return false
}

func migrationLinkBlockers(manifest migrationManifest, id string, report AgentControlMigrationReport, certificates migrationCertificates, active storage.PKIAuthorityRow, now time.Time, channels map[string][]migrationChannelEndpoint, generations map[string]string) []ControlMigrationBlocker {
	return migrationLinkBlockersWithHistory(manifest, id, report, certificates, active, now, channels, generations, nil)
}

func migrationLinkBlockersWithHistory(manifest migrationManifest, id string, report AgentControlMigrationReport, certificates migrationCertificates, active storage.PKIAuthorityRow, now time.Time, channels map[string][]migrationChannelEndpoint, generations map[string]string, history map[migrationChannelProofKey][]migrationChannelProof) []ControlMigrationBlocker {
	var blockers []ControlMigrationBlocker
	relays, relayOK := decodeMigrationProofs[migrationRelayProof](report.Relay)
	proofs := make(map[migrationRelayEdge]migrationRelayProof, len(relays))
	for _, proof := range relays {
		proofs[migrationRelayEdge{proof.ListenerID, proof.Transport}] = proof
	}
	if !relayOK {
		blockers = append(blockers, ControlMigrationBlocker{AgentID: id, Kind: "relay", Code: "relay_roster_pending"})
	}
	for edge, listener := range manifest.edges[id] {
		proof := proofs[edge]
		if proof.ListenerRevision != listener.Revision || proof.PeerAgentID != listener.AgentID ||
			proof.PeerGeneration == "" || proof.PeerGeneration != generations[listener.AgentID] ||
			certificates.serials[proof.PeerCertificateSerial] != listener.PKICertificateID ||
			!certificates.current(listener.PKICertificateID, listener.AgentID, storage.PKIIdentityKindListener, active.ID, now) ||
			!validMigrationRelay(proof, id, report, active, now) {
			blockers = append(blockers, ControlMigrationBlocker{AgentID: id, Kind: "relay",
				Resource: fmt.Sprintf("%d/%s", listener.ID, edge.transport), Code: "relay_handshake_pending", LastProof: proof.ObservedAt})
		}
	}
	channelReports, channelOK := decodeMigrationProofs[migrationChannelProof](report.Channel)
	if !channelOK {
		blockers = append(blockers, ControlMigrationBlocker{AgentID: id, Kind: "channel", Code: "channel_roster_pending"})
	}
	seenSessions := make(map[string]bool, len(channelReports))
	for _, channel := range channelReports {
		if channel.SessionID != "" {
			seenSessions[channel.SessionID] = true
		}
		proof := channel.Proof
		if channel.SessionID == "" || channel.ActiveConnectionID == "" || (channel.Role != "entry" && channel.Role != "exit") || channel.Blocker != "" || proof == nil ||
			channel.PeerAgentID != proof.PeerAgentID || !validMigrationRelay(*proof, id, report, active, now) ||
			!certificates.current(certificates.serials[proof.PeerCertificateSerial], proof.PeerAgentID, storage.PKIIdentityKindAgent, active.ID, now) {
			if history != nil && channel.SessionID != "" {
				delete(history, migrationChannelProofKey{agentID: id, sessionID: channel.SessionID})
			}
			blockers = append(blockers, ControlMigrationBlocker{AgentID: id, Kind: "channel", Resource: channel.SessionID, Code: "channel_handshake_pending"})
			continue
		}
		connections := []string{proof.ConnectionID}
		if history != nil {
			key := migrationChannelProofKey{agentID: id, sessionID: channel.SessionID}
			retained := make([]migrationChannelProof, 0, 2)
			retained = append(retained, channel)
			for _, previous := range history[key] {
				if previous.Proof == nil || previous.Proof.ConnectionID == proof.ConnectionID ||
					previous.ActiveConnectionID != channel.ActiveConnectionID ||
					previous.Role != channel.Role || previous.PeerAgentID != channel.PeerAgentID ||
					!validMigrationRelay(*previous.Proof, id, report, active, now) ||
					!certificates.current(certificates.serials[previous.Proof.PeerCertificateSerial], previous.Proof.PeerAgentID, storage.PKIIdentityKindAgent, active.ID, now) {
					continue
				}
				retained = append(retained, previous)
				connections = append(connections, previous.Proof.ConnectionID)
				break
			}
			history[key] = retained
		}
		channels[channel.SessionID] = append(channels[channel.SessionID], migrationChannelEndpoint{id, proof.PeerAgentID, channel.Role, channel.ActiveConnectionID, connections})
	}
	if history != nil && channelOK {
		for key := range history {
			if key.agentID == id && !seenSessions[key.sessionID] {
				delete(history, key)
			}
		}
	}
	rpcs, rpcOK := decodeMigrationProofs[ControlMigrationRPCProof](report.RPC)
	if !rpcOK {
		blockers = append(blockers, ControlMigrationBlocker{AgentID: id, Kind: "plugin_rpc", Code: "rpc_roster_pending"})
	}
	seen := make(map[string]bool, len(rpcs))
	for _, rpc := range rpcs {
		expected, found := manifest.plugins[id][rpc.InstanceID]
		duplicate := seen[rpc.InstanceID]
		seen[rpc.InstanceID] = true
		if duplicate || (found && (expected.runtimeGeneration != report.Generation || expected.runtimeGeneration != rpc.Generation || expected.packageDigest != rpc.PackageDigest)) ||
			!validMigrationRPC(rpc, report.Generation, report.SecurityRevision, now) ||
			(report.Mode == pkicrypto.TransportStrict && rpc.Transport == "tcp" && rpc.ProbeAttemptID != rpc.ActiveAttemptID) {
			blockers = append(blockers, ControlMigrationBlocker{AgentID: id, Kind: "plugin_rpc",
				Resource: rpc.InstanceID, Code: "rpc_handshake_pending", LastProof: rpc.ObservedAt})
		}
	}
	for instanceID := range manifest.plugins[id] {
		if !seen[instanceID] {
			blockers = append(blockers, ControlMigrationBlocker{AgentID: id, Kind: "plugin_rpc", Resource: instanceID, Code: "rpc_attempt_pending"})
		}
	}
	return blockers
}

func validMigrationRelay(proof migrationRelayProof, id string, report AgentControlMigrationReport, active storage.PKIAuthorityRow, now time.Time) bool {
	return proof.Blocker == "" && proof.Generation == report.Generation && proof.ConnectionID != "" &&
		proof.PKIDomainID == active.PKIDomainID && proof.PKIEpoch == report.PKIEpoch && proof.SecurityRevision == report.SecurityRevision &&
		proof.LocalAgentID == id && proof.LocalCertificateID == report.CertificateID && proof.LocalCAGeneration == active.Generation &&
		proof.PeerCAGeneration == active.Generation && strictControlMigrationTLS(proof.TLSVersion, proof.TLSGroup) &&
		validControlMigrationTime(proof.ObservedAt, proof.ExpiresAt, now)
}

func validMigrationRPC(proof ControlMigrationRPCProof, generation string, revision int64, now time.Time) bool {
	if proof.InstanceID == "" || proof.Generation == "" || proof.ActiveAttemptID == "" || proof.PackageDigest == "" ||
		proof.Blocker != "" || proof.RuntimeGeneration != generation || proof.SecurityRevision != revision ||
		!validControlMigrationTime(proof.ObservedAt, proof.ExpiresAt, now) {
		return false
	}
	return proof.Transport == "unix" || (proof.Transport == "tcp" && proof.ProbeAttemptID != "" &&
		proof.CertificateSHA256 != "" && proof.AuthoritySHA256 != "" && strictControlMigrationTLS(proof.TLSVersion, proof.TLSGroup))
}

func decodeMigrationProofs[T any](payload json.RawMessage) ([]T, bool) {
	var proofs []T
	if len(payload) == 0 || json.Unmarshal(payload, &proofs) != nil || proofs == nil {
		return nil, false
	}
	return proofs, true
}

func readyMigrationAgents(manifest migrationManifest, blockers []ControlMigrationBlocker) int {
	blocked := make(map[string]bool)
	for _, blocker := range blockers {
		if blocker.AgentID != "" {
			blocked[blocker.AgentID] = true
		}
	}
	ready := 0
	for _, agent := range manifest.agents {
		if !blocked[agent.id] {
			ready++
		}
	}
	return ready
}

func (m *ControlMigration) recheckMigrationManifest(ctx context.Context, tx *storage.PKITransaction, manifest migrationManifest,
	state storage.PKITransportMigrationState, authority storage.PKIAuthorityRow, local AgentControlMigrationReport, localErr error,
	hostProofs []ControlMigrationRPCProof,
) error {
	agents, err := tx.ListPKITransportMigrationAgents(ctx)
	if err != nil {
		return err
	}
	current, err := m.migrationParticipants(ctx, agents, tx.GetPKIRelayBarrierRevisionPointer)
	if err != nil {
		return err
	}
	if !slices.Equal(manifest.agents, current) {
		return errors.New("managed Agent roster or applied revision changed before strict commit")
	}
	pki, err := tx.LoadPKICanonicalState(ctx)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	if len(m.agentBlockers(manifest, pki, authority, state, local, localErr, now, true)) != 0 {
		return errors.New("Agent handshake evidence expired or changed before strict commit")
	}
	for _, proof := range hostProofs {
		if !validMigrationRPC(proof, proof.RuntimeGeneration, pki.Settings.SecurityRevision, now) {
			return errors.New("control-plane RPC handshake evidence expired before strict commit")
		}
	}
	return nil
}
