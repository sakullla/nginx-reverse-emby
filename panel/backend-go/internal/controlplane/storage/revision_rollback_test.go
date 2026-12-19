//go:build !fast

package storage

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
	"time"

	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

func TestCopyLastKnownGoodCoordinatorRevisionStampsPluginGenerationsAndCopiesArtifactRefs(t *testing.T) {
	store, err := newStorageTestSQLiteStoreForAllTiers(t, t.TempDir(), "local", true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })

	now := time.Now().UTC().Truncate(time.Second)
	agentID := "edge-a"
	sourceRevision := int64(9)

	sha256Hex := func(data []byte) string {
		sum := sha256.Sum256(data)
		return hex.EncodeToString(sum[:])
	}

	policyBytes := []byte("immutable-policy-wasm-v1")
	policyDigest := sha256Hex(policyBytes)
	policyArtifactID := "policy-art-1"
	policyBlob := GenerationArtifactRow{
		ID:        revisionPolicyArtifactBlobID(policyDigest),
		Kind:      revisionPolicyArtifactKind,
		SHA256:    policyDigest,
		Payload:   policyBytes,
		SizeBytes: int64(len(policyBytes)),
		CreatedAt: now,
	}

	runtimeBytes := []byte("immutable-rpc-plugin-bin-v1")
	runtimeDigest := sha256Hex(runtimeBytes)
	runtimeArtifactID := "runtime-art-1"
	runtimeBlob := GenerationArtifactRow{
		ID:        revisionRuntimeArtifactBlobID(runtimeDigest),
		Kind:      revisionRuntimeArtifactKind,
		SHA256:    runtimeDigest,
		Payload:   runtimeBytes,
		SizeBytes: int64(len(runtimeBytes)),
		CreatedAt: now,
	}

	datasetBytes := []byte(`{"entries":["1.2.3.4/32"]}`)
	datasetDigest := sha256Hex(datasetBytes)
	datasetArtifactID := "dataset-" + datasetDigest
	datasetBlob := GenerationArtifactRow{
		ID:        datasetArtifactID,
		Kind:      DatasetArtifactKind,
		SHA256:    datasetDigest,
		Payload:   datasetBytes,
		SizeBytes: int64(len(datasetBytes)),
		CreatedAt: now,
	}

	depPlanBytes := []byte(`{"edges":[]}`)
	depPlanDigest := sha256Hex(depPlanBytes)
	depPlanBlob := GenerationArtifactRow{
		ID:        "dep-plan-" + depPlanDigest,
		Kind:      GenerationArtifactKindDependencyPlan,
		SHA256:    depPlanDigest,
		Payload:   depPlanBytes,
		SizeBytes: int64(len(depPlanBytes)),
		CreatedAt: now,
	}

	packageDigest := strings.Repeat("a", 64)
	packageIdentity := strings.Repeat("b", 64)
	signerFingerprint := strings.Repeat("c", 64)

	sourceGen := PluginGeneration{
		InstanceID:       "webdav-default",
		OperationID:      "pluginop-source",
		Revision:         sourceRevision,
		PluginID:         "webdav",
		PluginVersion:    "0.1.15",
		PackageDigest:    packageDigest,
		Runtime:          PluginGenerationRuntime{Kind: "rpc-service", ABI: "nre:rpc/v1", HostScope: "agent", Entry: "bin/webdav"},
		Artifact:         PluginGenerationArtifact{ArtifactID: runtimeArtifactID, PackageIdentity: packageIdentity, RelativePath: "bin/webdav", SHA256: runtimeDigest, SizeBytes: int64(len(runtimeBytes)), Mode: "executable", GOOS: "linux", GOARCH: "amd64", SignatureVerified: true, SignerKeyID: "official-key", SignerFingerprint: signerFingerprint},
		ExtensionPoints:  []string{pluginsdk.ExtensionHTTPBackendProvider},
		RequiredFeatures: []string{pluginsdk.RPCFeatureHTTPBackendProviderV1},
		HTTPBackendProviders: []pluginsdk.HTTPBackendProviderDescriptor{
			{ID: "default", DisplayName: "WebDAV"},
		},
		ConfigVersion:  4,
		Config:         json.RawMessage(`{"root_path":"/srv/dav"}`),
		Grants:         []PluginGenerationGrant{},
		SecretHandles:  []PluginGenerationSecretHandle{},
		ResourceBudget: PluginGenerationResourceBudget{TimeoutMS: 5000, MemoryBytes: 16 << 20, Concurrency: 4},
		Target:         PluginGenerationTarget{Kind: "agent", ID: agentID, ResourceGroupID: "default", Version: 4},
		FailurePolicy:  PluginGenerationFailurePolicy{OnError: "fail-closed", OnBudget: "fail-closed", Restart: "on-failure", CoreFallback: "preserve"},
	}
	sourceGen.ID, err = PluginGenerationIdentity(sourceGen)
	if err != nil {
		t.Fatalf("PluginGenerationIdentity() error = %v", err)
	}

	sourceSnapshot := Snapshot{
		Revision:          sourceRevision,
		DesiredVersion:    "1.7.10",
		PluginGenerations: []PluginGeneration{sourceGen},
		PluginPolicies: []PluginPolicy{{
			ID: "waf-default",
			Stages: []PolicyStage{{
				PackageDigest:     packageDigest,
				ArtifactDigest:    policyDigest,
				SignerFingerprint: signerFingerprint,
				ArtifactSource: PolicyArtifactSource{
					ArtifactID:      policyArtifactID,
					PackageIdentity: packageIdentity,
					PackageDigest:   packageDigest,
					RelativePath:    "wasm/waf.wasm",
					SHA256:          policyDigest,
					SizeBytes:       int64(len(policyBytes)),
				},
			}},
		}},
		Datasets: []DatasetSnapshot{{
			Version: pluginsdk.DatasetVersion{
				SourceID: "geoip",
				Format:   pluginsdk.DatasetFormatCIDR,
				Digest:   "sha256:" + datasetDigest,
			},
			Artifact: DatasetArtifact{
				ID:        datasetArtifactID,
				Kind:      DatasetArtifactKind,
				SHA256:    datasetDigest,
				SizeBytes: int64(len(datasetBytes)),
			},
		}},
	}
	sourcePayload, err := json.Marshal(sourceSnapshot)
	if err != nil {
		t.Fatal(err)
	}
	sourceDigest := sha256Hex(sourcePayload)
	sourceSnapBlob := GenerationArtifactRow{
		ID:        "snapshot-" + sourceDigest,
		Kind:      "agent_snapshot",
		SHA256:    sourceDigest,
		Payload:   sourcePayload,
		SizeBytes: int64(len(sourcePayload)),
		CreatedAt: now,
	}

	for _, blob := range []GenerationArtifactRow{sourceSnapBlob, policyBlob, runtimeBlob, datasetBlob, depPlanBlob} {
		if err := store.db.Create(&blob).Error; err != nil {
			t.Fatalf("create blob %s: %v", blob.ID, err)
		}
	}
	if err := store.db.Create(&OperationRow{
		ID: "op-lkg-9", Kind: "agent_rules.update", Status: OperationStatusApplied,
		PrimaryAgentID: agentID, CreatedAt: now, UpdatedAt: now,
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := store.db.Create(&AgentRevisionRow{
		AgentID: agentID, Revision: sourceRevision, OperationID: "op-lkg-9",
		State: AgentRevisionStateApplied, SnapshotArtifactID: sourceSnapBlob.ID, SnapshotDigest: sourceDigest,
		DesiredVersion: "1.7.10", ApplyTimeoutSeconds: 60, DrainTimeoutSeconds: 600,
		CreatedAt: now, UpdatedAt: now, AppliedAt: &now,
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := store.db.Create(&AgentRevisionRow{
		AgentID: agentID, Revision: sourceRevision + 1, OperationID: "op-lkg-9",
		State: AgentRevisionStateFailed, SnapshotArtifactID: sourceSnapBlob.ID, SnapshotDigest: sourceDigest,
		DesiredVersion: "1.7.10", ApplyTimeoutSeconds: 60, DrainTimeoutSeconds: 600,
		CreatedAt: now, UpdatedAt: now,
	}).Error; err != nil {
		t.Fatal(err)
	}
	for _, ref := range []AgentRevisionArtifactRow{
		{AgentID: agentID, Revision: sourceRevision, ArtifactID: sourceSnapBlob.ID, Role: revisionSnapshotArtifactRole, CreatedAt: now},
		{AgentID: agentID, Revision: sourceRevision, ArtifactID: policyBlob.ID, Role: revisionPolicyArtifactRole(policyArtifactID), CreatedAt: now},
		{AgentID: agentID, Revision: sourceRevision, ArtifactID: runtimeBlob.ID, Role: revisionRuntimeArtifactRole(runtimeArtifactID), CreatedAt: now},
		{AgentID: agentID, Revision: sourceRevision, ArtifactID: datasetBlob.ID, Role: revisionDatasetArtifactRolePrefix + datasetArtifactID, CreatedAt: now},
		{AgentID: agentID, Revision: sourceRevision, ArtifactID: depPlanBlob.ID, Role: RevisionArtifactRoleDependencyPlan, CreatedAt: now},
	} {
		if err := store.db.Create(&ref).Error; err != nil {
			t.Fatalf("create source ref %s: %v", ref.Role, err)
		}
	}
	if err := store.db.Create(&AgentRevisionPointerRow{
		AgentID: agentID, DesiredRevision: sourceRevision + 1, AppliedRevision: sourceRevision, LastKnownGoodRevision: sourceRevision, UpdatedAt: now,
	}).Error; err != nil {
		t.Fatal(err)
	}

	result, err := store.CopyLastKnownGoodCoordinatorRevision(t.Context(), CoordinatorRollbackRequest{
		AgentID:     agentID,
		OperationID: "op-rollback-11",
		Now:         now.Add(time.Minute),
	})
	if err != nil {
		t.Fatalf("CopyLastKnownGoodCoordinatorRevision() error = %v", err)
	}
	wantRevision := sourceRevision + 2
	if result.Revision.Revision != wantRevision {
		t.Fatalf("rollback revision = %d, want %d", result.Revision.Revision, wantRevision)
	}

	var rolledBackArtifact GenerationArtifactRow
	if err := store.db.Where("id = ?", result.Revision.SnapshotArtifactID).First(&rolledBackArtifact).Error; err != nil {
		t.Fatalf("load rolled-back snapshot artifact: %v", err)
	}
	var rolledBack Snapshot
	if err := json.Unmarshal(rolledBackArtifact.Payload, &rolledBack); err != nil {
		t.Fatalf("decode rolled-back snapshot: %v", err)
	}
	if rolledBack.Revision != wantRevision {
		t.Fatalf("rolled-back snapshot revision = %d, want %d", rolledBack.Revision, wantRevision)
	}
	if len(rolledBack.PluginGenerations) != 1 {
		t.Fatalf("rolled-back plugin generations = %d, want 1", len(rolledBack.PluginGenerations))
	}
	if rolledBack.PluginGenerations[0].Revision != wantRevision {
		t.Fatalf("rolled-back plugin generation revision = %d, want %d", rolledBack.PluginGenerations[0].Revision, wantRevision)
	}
	if rolledBack.PluginGenerations[0].ID != sourceGen.ID {
		t.Fatalf("rolled-back plugin generation ID = %q, want %q", rolledBack.PluginGenerations[0].ID, sourceGen.ID)
	}

	resolvedPolicy, found, err := store.ResolveAgentRevisionPolicyArtifact(t.Context(), agentID, wantRevision, result.Revision.SnapshotDigest, policyArtifactID)
	if err != nil || !found || string(resolvedPolicy.Payload) != string(policyBytes) {
		t.Fatalf("ResolveAgentRevisionPolicyArtifact(policy) = found:%t payload:%q err:%v", found, resolvedPolicy.Payload, err)
	}
	resolvedRuntime, found, err := store.ResolveAgentRevisionPolicyArtifact(t.Context(), agentID, wantRevision, result.Revision.SnapshotDigest, runtimeArtifactID)
	if err != nil || !found || string(resolvedRuntime.Payload) != string(runtimeBytes) {
		t.Fatalf("ResolveAgentRevisionPolicyArtifact(runtime) = found:%t payload:%q err:%v", found, resolvedRuntime.Payload, err)
	}
	resolvedDataset, err := store.ResolveAgentRevisionDatasetArtifact(t.Context(), agentID, wantRevision, result.Revision.SnapshotDigest, datasetArtifactID)
	if err != nil || string(resolvedDataset.Payload) != string(datasetBytes) {
		t.Fatalf("ResolveAgentRevisionDatasetArtifact() = payload:%q err:%v", resolvedDataset.Payload, err)
	}

	var depPlanCount int64
	if err := store.db.Model(&AgentRevisionArtifactRow{}).
		Where("agent_id = ? AND revision = ? AND role = ?", agentID, wantRevision, RevisionArtifactRoleDependencyPlan).
		Count(&depPlanCount).Error; err != nil {
		t.Fatal(err)
	}
	if depPlanCount != 0 {
		t.Fatalf("rollback copied %d dependency_plan refs, want 0", depPlanCount)
	}
}
