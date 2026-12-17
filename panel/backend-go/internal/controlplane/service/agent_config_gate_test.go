//go:build !integration

package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/coordinator"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/revision"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func TestNormalizeCapabilitiesKeepsServiceSnapshotCapability(t *testing.T) {
	capabilities := normalizeCapabilities([]string{"http_rules", storage.ServiceSnapshotCapability, "unknown"})
	if !slices.Contains(capabilities, storage.ServiceSnapshotCapability) || slices.Contains(capabilities, "unknown") {
		t.Fatalf("normalizeCapabilities() = %v", capabilities)
	}
	if !slices.Contains(defaultLocalCapabilities, storage.ServiceSnapshotCapability) {
		t.Fatalf("embedded local agent capabilities %v lack %q", defaultLocalCapabilities, storage.ServiceSnapshotCapability)
	}
}

func gatedHeartbeatStore() *heartbeatPKIRevisionStore {
	return &heartbeatPKIRevisionStore{
		row: storage.AgentRow{
			ID: "edge-old", Name: "edge-old", AgentToken: "edge-old-token", Platform: "linux-amd64",
			DesiredVersion: "2.0.0", DesiredRevision: 116, CurrentRevision: 116, LastApplyRevision: 116,
			LastApplyStatus: "success", CapabilitiesJSON: `["http_rules","l4","package_manifest_v1"]`,
		},
		snapshot: storage.Snapshot{
			DesiredVersion: "2.0.0",
			Revision:       120,
			VersionPackage: &storage.VersionPackage{
				URL: "/panel-api/public/agent-assets/nre-agent-linux-amd64", SHA256: strings.Repeat("a", 64), Platform: "linux-amd64",
			},
			Rules:          []storage.HTTPRule{{ID: 5, AgentID: "edge-old", FrontendURL: "http://media.example.com"}},
			L4Rules:        []storage.L4Rule{},
			RelayListeners: []storage.RelayListener{{ID: 3, AgentID: "edge-old", Enabled: true}},
		},
	}
}

func TestHeartbeatWithholdsConfigurationUntilAgentReportsServiceSnapshotCapability(t *testing.T) {
	store := gatedHeartbeatStore()
	svc := NewAgentService(config.Config{}, store)
	request := HeartbeatRequest{
		AgentID: "edge-old", Platform: "linux-amd64", CurrentRevision: 116, LastApplyRevision: 116,
		LastApplyStatus: "success", Capabilities: []string{"http_rules", "l4", "package_manifest_v1"}, HasCapabilities: true,
	}

	reply, err := svc.Heartbeat(t.Context(), request, "edge-old-token")
	if err != nil {
		t.Fatal(err)
	}
	if reply.HasUpdate || reply.ConfigBlocked != storage.AgentConfigBlockedNeedsUpgrade {
		t.Fatalf("gated heartbeat has_update=%v config_blocked=%q", reply.HasUpdate, reply.ConfigBlocked)
	}
	if reply.DesiredRevision != 116 || reply.SnapshotDigest != "" {
		t.Fatalf("gated heartbeat advanced desired revision: %d digest %q", reply.DesiredRevision, reply.SnapshotDigest)
	}
	if store.payload != nil {
		t.Fatalf("gated heartbeat issued a revision artifact: %s", store.payload)
	}
	if reply.Rules != nil || reply.L4Rules != nil || reply.RelayListeners != nil {
		t.Fatalf("gated heartbeat pushed configuration: rules=%v l4=%v listeners=%v", reply.Rules, reply.L4Rules, reply.RelayListeners)
	}
	// Upgrade delivery continues while configuration is withheld.
	if reply.DesiredVersion != "2.0.0" || reply.VersionPackage == "" || reply.VersionPackageMeta == nil ||
		reply.VersionSHA256 != strings.Repeat("a", 64) {
		t.Fatalf("gated heartbeat dropped the upgrade package: version=%q package=%q meta=%+v", reply.DesiredVersion, reply.VersionPackage, reply.VersionPackageMeta)
	}
	if summary := svc.projectAgentSummary(store.row, nil, nil, 0, 0); summary.ConfigBlocked != storage.AgentConfigBlockedNeedsUpgrade {
		t.Fatalf("agent view config_blocked = %q", summary.ConfigBlocked)
	}

	// The upgraded agent reports the capability: the gate opens and the
	// latest revision is issued on that same heartbeat.
	request.Capabilities = append(request.Capabilities, storage.ServiceSnapshotCapability)
	reply, err = svc.Heartbeat(t.Context(), request, "edge-old-token")
	if err != nil {
		t.Fatal(err)
	}
	if !reply.HasUpdate || reply.ConfigBlocked != "" || reply.DesiredRevision != 120 || reply.SnapshotDigest == "" {
		t.Fatalf("ungated heartbeat has_update=%v blocked=%q desired=%d digest=%q", reply.HasUpdate, reply.ConfigBlocked, reply.DesiredRevision, reply.SnapshotDigest)
	}
	if len(reply.Rules) != 1 || reply.Rules[0].ID != 5 {
		t.Fatalf("ungated heartbeat rules = %+v", reply.Rules)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(store.payload, &fields); err != nil {
		t.Fatalf("issued artifact: %v", err)
	}
	if string(fields["schema_version"]) != "2" || len(fields["services"]) == 0 || fields["rules"] != nil {
		t.Fatalf("issued artifact is not a v2 snapshot: %s", store.payload)
	}
	if summary := svc.projectAgentSummary(store.row, nil, nil, 0, 0); summary.ConfigBlocked != "" {
		t.Fatalf("agent view still blocked after upgrade: %q", summary.ConfigBlocked)
	}
}

func TestLocalAgentIsNeverConfigBlocked(t *testing.T) {
	svc := NewAgentService(config.Config{LocalAgentID: "local"}, &heartbeatPKIRevisionStore{})
	if reason := svc.agentConfigBlockedReason(storage.AgentRow{ID: "local"}); reason != "" {
		t.Fatalf("local agent blocked: %q", reason)
	}
	if reason := svc.agentConfigBlockedReason(storage.AgentRow{ID: "embedded", IsLocal: true}); reason != "" {
		t.Fatalf("is_local agent blocked: %q", reason)
	}
}

func TestRevisionExecutorWithholdsRevisionsFromAgentsThatNeedUpgrade(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite-backed revision gating runs in the full test tier")
	}
	store, err := newServiceSQLiteStore(t, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	ctx := t.Context()
	for _, row := range []storage.AgentRow{
		{ID: "edge-old", Name: "edge-old", CapabilitiesJSON: `["http_rules","l4"]`},
		{ID: "edge-new", Name: "edge-new", CapabilitiesJSON: `["http_rules","l4","service_snapshot_v2"]`},
	} {
		if err := store.SaveAgent(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	mutation := 0
	operation := 0
	executor := revision.NewExecutor(
		store,
		revision.WithClock(func() time.Time { return time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC) }),
		revision.WithOperationIDGenerator(func() (string, error) {
			operation++
			return "op-config-gate-" + string(rune('0'+operation)), nil
		}),
		revision.WithSnapshotBuilder(revision.SnapshotBuilderFunc(func(_ context.Context, _ *storage.GormStore, target revision.Target) (storage.Snapshot, error) {
			rules := []storage.HTTPRule{}
			for index := 1; index <= mutation; index++ {
				rules = append(rules, storage.HTTPRule{ID: index, AgentID: target.AgentID, FrontendURL: "http://svc.example.com"})
			}
			return storage.Snapshot{Rules: rules, L4Rules: []storage.L4Rule{}}, nil
		})),
	)
	execute := func(targets ...string) revision.MutationResult {
		t.Helper()
		request := revision.MutationRequest{
			Kind: "service.update", Request: map[string]any{"mutation": mutation + 1},
			ResourceState: func(context.Context, *storage.GormStore, revision.Target) (any, error) { return mutation, nil },
			Mutate: func(context.Context, *storage.GormStore, map[string]int64) error {
				mutation++
				return nil
			},
		}
		for _, target := range targets {
			request.Targets = append(request.Targets, revision.Target{AgentID: target})
		}
		result, err := executor.Execute(ctx, request)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}

	result := execute("edge-new", "edge-old")
	byAgent := map[string]revision.AgentMutationResult{}
	for _, agent := range result.Agents {
		byAgent[agent.AgentID] = agent
	}
	if byAgent["edge-new"].DesiredRevision != 1 || byAgent["edge-new"].ConfigBlocked != "" || byAgent["edge-new"].SnapshotDigest == "" {
		t.Fatalf("capable agent result = %+v", byAgent["edge-new"])
	}
	if old := byAgent["edge-old"]; old.ConfigBlocked != storage.AgentConfigBlockedNeedsUpgrade || old.DesiredRevision != 0 || old.SnapshotDigest != "" {
		t.Fatalf("gated agent result = %+v", old)
	}
	if result.NoOp || result.Operation.Status != storage.OperationStatusPending {
		t.Fatalf("mixed operation = %+v", result.Operation)
	}
	if _, found, err := store.GetCoordinatorRevision(ctx, "edge-new", 1); err != nil || !found {
		t.Fatalf("capable agent revision 1 found=%v err=%v", found, err)
	}
	if _, found, err := store.GetCoordinatorRevision(ctx, "edge-old", 1); err != nil || found {
		t.Fatalf("gated agent revision 1 found=%v err=%v", found, err)
	}
	if pointer, _, err := store.GetAgentRevisionPointer(ctx, "edge-old"); err != nil || pointer.DesiredRevision != 0 {
		t.Fatalf("gated agent desired revision advanced: %+v err=%v", pointer, err)
	}

	// A change that only touches gated agents has nothing to apply: the
	// configuration is persisted and the operation completes immediately.
	result = execute("edge-old")
	if len(result.Agents) != 1 || result.Agents[0].ConfigBlocked != storage.AgentConfigBlockedNeedsUpgrade {
		t.Fatalf("gated-only result = %+v", result.Agents)
	}
	if result.Operation.Status != storage.OperationStatusApplied || result.NoOp {
		t.Fatalf("gated-only operation = %+v no_op=%v", result.Operation, result.NoOp)
	}
	if _, found, err := store.GetCoordinatorRevision(ctx, "edge-old", 1); err != nil || found {
		t.Fatalf("gated-only mutation issued revision found=%v err=%v", found, err)
	}
}

func TestGatedAgentInHotRestartDeadlockPullsExistingRevisionBeforeUpgrade(t *testing.T) {
	store := gatedHeartbeatStore()
	store.row.DesiredRevision = 120
	store.row.LastApplyStatus = "error"
	store.row.LastApplyMessage = "durable generation is not ready for hot restart"
	svc := NewAgentService(config.Config{}, store)

	reply, err := svc.Heartbeat(t.Context(), HeartbeatRequest{
		AgentID: "edge-old", Platform: "linux-amd64", CurrentRevision: 116, LastApplyRevision: 116,
		LastApplyStatus: "error", LastApplyMessage: "durable generation is not ready for hot restart",
		Capabilities: []string{"http_rules", "l4", "package_manifest_v1"}, HasCapabilities: true,
	}, "edge-old-token")
	if err != nil {
		t.Fatal(err)
	}
	if reply.ConfigBlocked != storage.AgentConfigBlockedNeedsUpgrade {
		t.Fatalf("ConfigBlocked = %q, want needs_upgrade", reply.ConfigBlocked)
	}
	// R13: a gated agent never receives live configuration in a heartbeat,
	// not even while it is stuck in the hot-restart deadlock. It clears the
	// deadlock by pulling its already persisted revision (desired 120 >
	// current 116) through the revision pull API.
	if reply.HasUpdate {
		t.Fatalf("HasUpdate = true for a gated agent in the hot-restart deadlock")
	}
	if reply.DesiredRevision != 120 || reply.SnapshotDigest != "" {
		t.Fatalf("DesiredRevision=%d digest=%q, want the persisted revision 120 without a new artifact", reply.DesiredRevision, reply.SnapshotDigest)
	}
	if store.payload != nil {
		t.Fatalf("gated heartbeat issued a revision artifact: %s", store.payload)
	}
	if reply.Rules != nil || reply.L4Rules != nil || reply.RelayListeners != nil {
		t.Fatalf("gated heartbeat pushed configuration: rules=%v l4=%v listeners=%v", reply.Rules, reply.L4Rules, reply.RelayListeners)
	}
	if reply.Certificates != nil || reply.EgressProfiles != nil || reply.CertificatePolicies != nil {
		t.Fatalf("gated heartbeat pushed configuration: certificates=%v egress=%v policies=%v", reply.Certificates, reply.EgressProfiles, reply.CertificatePolicies)
	}
	if reply.VersionPackage != "" || reply.VersionPackageMeta != nil || reply.VersionSHA256 != "" {
		t.Fatalf("VersionPackage = %q, want deferred while the deadlock clears", reply.VersionPackage)
	}

	// Once the existing revision is applied the deadlock is gone: config is
	// still withheld and the upgrade package ships again.
	store.row.CurrentRevision = 120
	store.row.LastApplyRevision = 120
	store.row.LastApplyStatus = "success"
	store.row.LastApplyMessage = ""
	reply, err = svc.Heartbeat(t.Context(), HeartbeatRequest{
		AgentID: "edge-old", Platform: "linux-amd64", CurrentRevision: 120, LastApplyRevision: 120,
		LastApplyStatus: "success", Capabilities: []string{"http_rules", "l4", "package_manifest_v1"}, HasCapabilities: true,
	}, "edge-old-token")
	if err != nil {
		t.Fatal(err)
	}
	if reply.HasUpdate || reply.ConfigBlocked != storage.AgentConfigBlockedNeedsUpgrade {
		t.Fatalf("after recovery HasUpdate=%v ConfigBlocked=%q, want withheld config", reply.HasUpdate, reply.ConfigBlocked)
	}
	if reply.Rules != nil || reply.L4Rules != nil || reply.RelayListeners != nil {
		t.Fatalf("after recovery gated heartbeat pushed configuration: rules=%v l4=%v listeners=%v", reply.Rules, reply.L4Rules, reply.RelayListeners)
	}
	if reply.VersionPackage == "" || reply.VersionPackageMeta == nil || reply.VersionSHA256 != strings.Repeat("a", 64) {
		t.Fatalf("after recovery VersionPackage=%q meta=%+v, want the upgrade package delivered", reply.VersionPackage, reply.VersionPackageMeta)
	}
}

// A gated agent pulls the v1 revision persisted before the upgrade gate
// through the revision pull API: the pull succeeds and serves the immutable
// v1 artifact byte for byte, matching the lease digest.
func TestGatedAgentPullsPersistedV1RevisionByteForByte(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite-backed revision pull runs in the full test tier")
	}
	store, err := newServiceSQLiteStore(t, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	ctx := WithSystemMutationPrincipal(t.Context(), "system:owner")
	const agentID = "edge-v1"
	if err := store.SaveAgent(ctx, storage.AgentRow{
		ID: agentID, Name: agentID, AgentToken: "edge-v1-token", Platform: "linux-amd64",
		CapabilitiesJSON: `["http_rules","l4","package_manifest_v1"]`,
	}); err != nil {
		t.Fatal(err)
	}
	v1 := storage.Snapshot{
		Revision:            7,
		Rules:               []storage.HTTPRule{{ID: 5, AgentID: agentID, FrontendURL: "http://media.example.com", Backends: []storage.HTTPBackend{{URL: "http://127.0.0.1:8096"}}, Revision: 7}},
		L4Rules:             []storage.L4Rule{},
		PluginGenerations:   []storage.PluginGeneration{},
		PluginDependencies:  []storage.PluginDependencyEdge{},
		PluginPolicies:      []storage.PluginPolicy{},
		RelayListeners:      []storage.RelayListener{},
		EgressProfiles:      []storage.EgressProfile{},
		Certificates:        []storage.ManagedCertificateBundle{},
		CertificatePolicies: []storage.ManagedCertificatePolicy{},
		LegacyRuleWire:      true,
	}
	payload, digest, err := revision.CanonicalSnapshotPayload(v1)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(payload), `"rules":[`) || strings.Contains(string(payload), `"services"`) {
		t.Fatalf("fixture is not a v1 artifact: %s", payload)
	}
	if _, err := store.EnsureAgentHeartbeatRevision(ctx, agentID, v1, payload, digest, time.Now().UTC()); err != nil {
		t.Fatalf("EnsureAgentHeartbeatRevision() error = %v", err)
	}
	agents, err := store.ListAgents(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var row storage.AgentRow
	for _, candidate := range agents {
		if candidate.ID == agentID {
			row = candidate
		}
	}
	if reason := storage.AgentConfigBlockedReason(row, false); reason != storage.AgentConfigBlockedNeedsUpgrade {
		t.Fatalf("agent is not gated: %q", reason)
	}

	coord, err := coordinator.New(store, coordinator.Options{})
	if err != nil {
		t.Fatal(err)
	}
	api := NewRevisionAPI(store, coord)
	pull, err := api.PullRemoteRevision(ctx, agentID)
	if err != nil {
		t.Fatalf("PullRemoteRevision() error = %v", err)
	}
	if !pull.HasUpdate || pull.DesiredRevision != 7 || pull.Lease == nil || pull.Snapshot == nil {
		t.Fatalf("PullRemoteRevision() = %+v", pull)
	}
	if !strings.EqualFold(pull.Lease.SnapshotDigest, digest) {
		t.Fatalf("lease digest = %q, want persisted digest %q", pull.Lease.SnapshotDigest, digest)
	}
	served, err := json.Marshal(*pull.Snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if string(served) != string(payload) {
		t.Fatalf("pulled snapshot is not the persisted v1 artifact:\n%s\n%s", payload, served)
	}
	servedDigest := sha256.Sum256(served)
	if hex.EncodeToString(servedDigest[:]) != strings.ToLower(pull.Lease.SnapshotDigest) {
		t.Fatalf("served bytes digest %x != lease digest %s", servedDigest, pull.Lease.SnapshotDigest)
	}
}
