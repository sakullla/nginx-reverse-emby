//go:build !fast && !integration

package storage

import (
	"crypto/mldsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/marketplace"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/plugins"
	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
	"go.yaml.in/yaml/v4"
)

func TestOfficialAgentRevisionRevalidatesPolicyAndPreservesIssuedArtifacts(t *testing.T) {
	for _, runtimeKind := range []string{pluginsdk.RuntimeWASMPolicy, pluginsdk.RuntimeRPCService} {
		t.Run(runtimeKind, func(t *testing.T) {
			store := newStorageMigrationTestStore(t, "local")
			now := time.Now().UTC()
			platform := runtime.GOOS + "-" + runtime.GOARCH
			if err := store.SaveAgent(t.Context(), AgentRow{ID: "edge", Name: "Edge", Platform: platform}); err != nil {
				t.Fatal(err)
			}
			key, err := mldsa.GenerateKey(mldsa.MLDSA65())
			if err != nil {
				t.Fatal(err)
			}
			lockPath := filepath.Join(store.dataRoot, marketplace.OfficialMarketLockFile)
			t.Setenv(marketplace.OfficialMarketLockPathEnv, lockPath)
			lock := writeAgentOfficialPolicy(t, lockPath, key)
			artifact := seedOfficialAgentPackage(t, store, lock, key, runtimeKind, now)
			input := AgentSnapshotInput{Platform: platform, DesiredRevision: 9}
			snapshot, err := store.LoadAgentIntentSnapshot(t.Context(), "edge", input)
			if err != nil {
				t.Fatal(err)
			}
			if runtimeKind == pluginsdk.RuntimeWASMPolicy && (len(snapshot.PluginPolicies) != 1 || len(snapshot.PluginPolicies[0].Stages) != 1) {
				t.Fatalf("authorized policy did not project: %+v", snapshot.PluginPolicies)
			}
			if runtimeKind == pluginsdk.RuntimeRPCService && len(snapshot.PluginGenerations) != 1 {
				t.Fatalf("authorized RPC generation did not project: %+v", snapshot.PluginGenerations)
			}
			payload := officialAgentFixtureJSON(t, snapshot)
			digest := fmt.Sprintf("%x", sha256.Sum256(payload))
			issued, err := store.EnsureAgentHeartbeatRevision(t.Context(), "edge", snapshot, payload, digest, now)
			if err != nil {
				t.Fatalf("publish authorized revision: %v", err)
			}
			warm, err := store.LoadAgentHeartbeatSnapshot(t.Context(), "edge", nil)
			if err != nil || len(warm.Snapshot.PluginPolicies)+len(warm.Snapshot.PluginGenerations) != 1 {
				t.Fatalf("warm heartbeat: %v", err)
			}
			t.Run("unchanged heartbeats need no temporary copy", func(t *testing.T) {
				// The lock is a regular file, so a new private snapshot cannot
				// be created under it. This also tests the publication boundary.
				for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
					t.Setenv(name, lockPath)
				}
				errs := make(chan error, 4)
				for range cap(errs) {
					go func() {
						reply, err := store.LoadAgentHeartbeatSnapshot(t.Context(), "edge", nil)
						if err == nil && len(reply.Snapshot.PluginPolicies)+len(reply.Snapshot.PluginGenerations) != 1 {
							err = errors.New("unchanged projection disappeared")
						}
						errs <- err
					}()
				}
				for range cap(errs) {
					if err := <-errs; err != nil {
						t.Errorf("repeated heartbeat: %v", err)
					}
				}
				if _, _, err := store.BuildAgentRevisionPolicyArtifacts(t.Context(), "edge", snapshot.Revision, snapshot, now); err == nil {
					t.Fatal("publication reused heartbeat evidence")
				}
			})
			replacement, err := mldsa.GenerateKey(mldsa.MLDSA65())
			if err != nil {
				t.Fatal(err)
			}
			// Reusing the signer ID still changes its authorization.
			writeAgentOfficialPolicy(t, lockPath, replacement)
			newProjection, err := store.LoadAgentIntentSnapshot(t.Context(), "edge", input)
			if err != nil || len(newProjection.PluginPolicies) != 0 || len(newProjection.PluginGenerations) != 0 {
				t.Fatalf("retired package remained in Agent projection: policies=%d, generations=%d, err=%v", len(newProjection.PluginPolicies), len(newProjection.PluginGenerations), err)
			}
			heartbeat, err := store.LoadAgentHeartbeatSnapshot(t.Context(), "edge", nil)
			if err != nil || heartbeat.Snapshot.Revision != issued.Revision || len(heartbeat.Snapshot.PluginPolicies)+len(heartbeat.Snapshot.PluginGenerations) != 0 {
				t.Fatalf("heartbeat retained a retired projection or lost the durable pointer: revision=%d, err=%v", heartbeat.Snapshot.Revision, err)
			}
			stale := snapshot
			stale.Revision++
			if _, _, err := store.BuildAgentRevisionPolicyArtifacts(t.Context(), "edge", stale.Revision, stale, now); !errors.Is(err, plugins.ErrOfficialPackageNotAuthorized) {
				t.Fatalf("stale projection published under new policy: %v", err)
			}
			newPayload := officialAgentFixtureJSON(t, stale)
			newDigest := fmt.Sprintf("%x", sha256.Sum256(newPayload))
			if _, err := store.EnsureAgentHeartbeatRevision(t.Context(), "edge", stale, newPayload, newDigest, now); !errors.Is(err, plugins.ErrOfficialPackageNotAuthorized) {
				t.Fatalf("new heartbeat revision bypassed publication policy: %v", err)
			}
			retry, err := store.EnsureAgentHeartbeatRevision(t.Context(), "edge", snapshot, payload, digest, now)
			if err != nil || retry.SnapshotDigest != issued.SnapshotDigest {
				t.Fatalf("immutable retry changed: digest=%q, err=%v", retry.SnapshotDigest, err)
			}
			role := revisionPolicyArtifactRole(artifact.ID)
			if runtimeKind == pluginsdk.RuntimeRPCService {
				role = revisionRuntimeArtifactRole(artifact.ID)
			}
			if err := store.db.Where("agent_id = ? AND revision = ? AND role = ?", "edge", issued.Revision, role).Delete(&AgentRevisionArtifactRow{}).Error; err != nil {
				t.Fatal(err)
			}
			if _, err := store.EnsureAgentHeartbeatRevision(t.Context(), "edge", snapshot, payload, digest, now); err != nil {
				t.Fatalf("repair of an already issued artifact changed its trust policy: %v", err)
			}
			resolved, found, err := store.ResolveAgentRevisionPolicyArtifact(t.Context(), "edge", issued.Revision, issued.SnapshotDigest, artifact.ID)
			if err != nil || !found || fmt.Sprintf("%x", sha256.Sum256(resolved.Payload)) != artifact.SHA256 {
				t.Fatalf("issued artifact changed: found=%v, err=%v", found, err)
			}
		})
	}
}

func TestHeartbeatRechecksStoredOfficialProjection(t *testing.T) {
	store, lockPath, _ := setupOfficialAgentEntryFixture(t)
	key, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		t.Fatal(err)
	}
	lock := writeAgentOfficialPolicy(t, lockPath, key)
	artifact := seedOfficialAgentPackage(t, store, lock, key, pluginsdk.RuntimeRPCService, time.Now().UTC())
	var pkg PluginPackageRow
	if err := store.db.First(&pkg).Error; err != nil {
		t.Fatal(err)
	}
	check := func(wantSuccess bool) {
		t.Helper()
		reply, err := store.LoadAgentHeartbeatSnapshot(t.Context(), "edge", nil)
		if (err == nil) != wantSuccess || wantSuccess && len(reply.Snapshot.PluginGenerations) != 1 {
			t.Fatalf("heartbeat success=%t: generations=%d, err=%v", wantSuccess, len(reply.Snapshot.PluginGenerations), err)
		}
	}
	check(true)
	for _, change := range []struct {
		row                       any
		column, original, changed string
	}{
		{&pkg, "manifest_json", pkg.ManifestJSON, strings.Replace(pkg.ManifestJSON, "Official Agent fixture", "Changed Agent fixture", 1)},
		{&pkg, "runtime_abi", pkg.RuntimeABI, "stale"},
		{&artifact, "sha256", artifact.SHA256, strings.Repeat("b", 64)},
	} {
		if err := store.db.Model(change.row).Update(change.column, change.changed).Error; err != nil {
			t.Fatal(err)
		}
		check(false)
		if err := store.db.Model(change.row).Update(change.column, change.original).Error; err != nil {
			t.Fatal(err)
		}
		check(true)
	}
	if err := store.db.Where("plugin_id = ?", pkg.PluginID).Delete(&OfficialPackageVersionRow{}).Error; err != nil {
		t.Fatal(err)
	}
	check(false)
}

func TestOfficialAgentRevisionWithholdsEntriesWithUnauthorizedPolicyChains(t *testing.T) {
	store, lockPath, platform := setupOfficialAgentEntryFixture(t)
	ctx, now := t.Context(), time.Now().UTC()
	oldKey, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		t.Fatal(err)
	}
	oldLock := writeAgentOfficialPolicy(t, lockPath, oldKey)
	retired, retiredAssets := officialAgentFixtureManifest(t, pluginsdk.RuntimeWASMPolicy)
	retired.ID, retired.Runtime.PolicyKind = "official.retired-rate", "rate"
	retired.ExtensionPoints = []string{pluginsdk.ExtensionHTTPRequest, pluginsdk.ExtensionL4Accept}
	retiredArtifact := seedOfficialAgentFixture(t, store, oldLock, oldKey, retired, retiredAssets, PluginInstanceRow{
		ID: "retired-rate", PolicyChainsJSON: `["retired-chain","partial-chain"]`,
	}, now)
	if err := store.SeedHTTPRuleServices(ctx, "edge", []HTTPRuleRow{
		{ID: 1, Enabled: true, FrontendURL: "http://revoked.example/admin", BackendURL: "http://127.0.0.1:8080", PolicyRefJSON: `{"id":"retired-chain"}`},
		{ID: 2, Enabled: true, FrontendURL: "http://partial.example/", BackendURL: "http://127.0.0.1:8080", PolicyRefJSON: `{"id":"partial-chain"}`},
		{ID: 3, Enabled: true, FrontendURL: "http://unchanged.example/", BackendURL: "http://127.0.0.1:8080"},
		{ID: 4, Enabled: true, FrontendURL: "http://REVOKED.example:80/", BackendURL: "http://127.0.0.1:8080"},
		{ID: 5, Enabled: true, FrontendURL: "http://revoked.example/administrator", BackendURL: "http://127.0.0.1:8080"},
		{ID: 6, Enabled: true, FrontendURL: "http://revoked.example/admin/old/../health", BackendURL: "http://127.0.0.1:8080"},
		{ID: 7, Enabled: true, FrontendURL: "http://revoked.example:8081/", BackendURL: "http://127.0.0.1:8080"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.SeedL4RuleServices(ctx, "edge", []L4RuleRow{
		{ID: 11, Enabled: true, Protocol: "tcp", ListenHost: "127.0.0.1", ListenPort: 4241, BackendsJSON: `[{"host":"127.0.0.1","port":8080}]`, PolicyRefJSON: `{"id":"retired-chain"}`},
		{ID: 12, Enabled: true, Protocol: "udp", ListenHost: "127.0.0.1", ListenPort: 4242, BackendsJSON: `[{"host":"127.0.0.1","port":8080}]`, PolicyRefJSON: `{"id":"partial-chain"}`},
		{ID: 13, Enabled: true, Protocol: "tcp", ListenHost: "127.0.0.1", ListenPort: 4243, BackendsJSON: `[{"host":"127.0.0.1","port":8080}]`},
	}); err != nil {
		t.Fatal(err)
	}
	input := AgentSnapshotInput{Platform: platform, DesiredRevision: 9}
	before, err := store.LoadAgentIntentSnapshot(ctx, "edge", input)
	if err != nil || len(before.Rules) != 7 || len(before.L4Rules) != 3 || len(before.PluginPolicies) != 2 {
		t.Fatalf("authorized snapshot did not contain the configured entries and chains: HTTP=%d L4=%d policies=%d: %v", len(before.Rules), len(before.L4Rules), len(before.PluginPolicies), err)
	}
	beforePayload := officialAgentFixtureJSON(t, before)
	beforeDigest := fmt.Sprintf("%x", sha256.Sum256(beforePayload))
	issued, err := store.EnsureAgentHeartbeatRevision(ctx, "edge", before, beforePayload, beforeDigest, now)
	if err != nil {
		t.Fatal(err)
	}

	replacement, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		t.Fatal(err)
	}
	newLock := writeAgentOfficialPolicy(t, lockPath, replacement)
	remaining, remainingAssets := officialAgentFixtureManifest(t, pluginsdk.RuntimeWASMPolicy)
	remaining.ID, remaining.Runtime.PolicyKind = "official.remaining-ip", "ip"
	remaining.ExtensionPoints = retired.ExtensionPoints
	seedOfficialAgentFixture(t, store, newLock, replacement, remaining, remainingAssets, PluginInstanceRow{
		ID: "remaining-ip", PolicyChainsJSON: `["partial-chain","unrelated-chain"]`,
	}, now)
	managed, managedAssets := officialAgentFixtureManifest(t, pluginsdk.RuntimeRPCService)
	managed.ID = "official.managed-network"
	managed.Permissions = append(managed.Permissions, plugins.Permission{Name: pluginsdk.PermissionManagedNetworkListen})
	artifact := seedOfficialAgentFixture(t, store, newLock, replacement, managed, managedAssets, PluginInstanceRow{
		ID: "managed-protected", PolicyChainsJSON: `["partial-chain"]`,
	}, now)
	if err := store.db.Create(&PluginGrantRow{
		ID: "managed-network", PluginID: managed.ID, PackageDigest: artifact.PackageDigest, PackageIdentity: artifact.PackageIdentity,
		Permission: pluginsdk.PermissionManagedNetworkListen, ResourceSelector: "tcp://127.0.0.1:4341",
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := store.db.Create(&PluginInstanceRow{
		ID: "managed-unrelated", IncarnationID: "inc-managed-unrelated", PluginID: managed.ID, ResourceGroupID: "default", ConfigVersion: 1, ConfigJSON: "{}",
		TargetJSON: `["edge"]`, PolicyChainsJSON: `["unrelated-chain"]`, DesiredEnabled: true, UpdatedAt: now,
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := store.db.Model(&InstalledPluginRow{}).Where("plugin_id = ?", managed.ID).Update("pending_operation_id", "managed-pending").Error; err != nil {
		t.Fatal(err)
	}
	if err := store.db.Create(&PluginInstanceRow{
		ID: "managed-pending", IncarnationID: "inc-managed-pending", PluginID: managed.ID, ResourceGroupID: "default", ConfigVersion: 1, ConfigJSON: "{}",
		TargetJSON: `["edge"]`, PolicyChainsJSON: `["unrelated-chain"]`, DesiredEnabled: true, UpdatedAt: now,
		PendingOperationID: "managed-pending", PendingConfigJSON: "{}", PendingVersion: 2, PendingPolicyChainsJSON: `["retired-chain"]`,
	}).Error; err != nil {
		t.Fatal(err)
	}
	input.DesiredRevision++
	after, err := store.LoadAgentIntentSnapshot(ctx, "edge", input)
	if err != nil {
		t.Fatalf("withdrawn chain blocked an unrelated Agent update: %v", err)
	}
	var httpRuleIDs []int
	for _, rule := range after.Rules {
		httpRuleIDs = append(httpRuleIDs, rule.ID)
	}
	if !slices.Equal(httpRuleIDs, []int{3, 5, 6, 7}) || len(after.L4Rules) != 1 || after.L4Rules[0].ID != 13 {
		t.Fatalf("revoked chain or fallback survived, or a disjoint rule disappeared: HTTP=%+v L4=%+v", after.Rules, after.L4Rules)
	}
	if len(after.PluginPolicies) != 1 || after.PluginPolicies[0].ID != "unrelated-chain" || len(after.PluginPolicies[0].Stages) != 1 || after.PluginPolicies[0].Stages[0].InstanceID != "remaining-ip" {
		t.Fatalf("an incomplete chain was published, or the authorized policy disappeared: %+v", after.PluginPolicies)
	}
	if len(after.PluginGenerations) != 1 || after.PluginGenerations[0].InstanceID != "managed-unrelated" ||
		after.PluginGenerations[0].ManagedNetworkPolicies["tcp"] == nil || after.PluginGenerations[0].ManagedNetworkPolicies["udp"] == nil {
		t.Fatalf("affected managed generation survived or unrelated managed generation disappeared: %+v", after.PluginGenerations)
	}
	storedHTTP, found, err := store.GetHTTPRule(ctx, "edge", 1)
	if err != nil || !found || !storedHTTP.Enabled || storedHTTP.FrontendURL != "http://revoked.example/admin" || storedHTTP.PolicyRefJSON != `{"id":"retired-chain"}` {
		t.Fatalf("desired HTTP binding did not survive projection: %+v, err=%v", storedHTTP, err)
	}
	storedFallback, found, err := store.GetHTTPRule(ctx, "edge", 4)
	if err != nil || !found || !storedFallback.Enabled {
		t.Fatalf("fallback was removed from desired storage: %+v, err=%v", storedFallback, err)
	}
	storedL4, found, err := store.GetL4Rule(ctx, "edge", 12)
	if err != nil || !found || !storedL4.Enabled || storedL4.PolicyRefJSON != `{"id":"partial-chain"}` {
		t.Fatalf("desired L4 binding did not survive projection: %+v, err=%v", storedL4, err)
	}
	storedRPC, found, err := store.GetPluginInstance(ctx, "managed-protected")
	if err != nil || !found || !storedRPC.DesiredEnabled || storedRPC.PolicyChainsJSON != `["partial-chain"]` {
		t.Fatalf("desired managed binding did not survive projection: %+v, err=%v", storedRPC, err)
	}
	afterPayload := officialAgentFixtureJSON(t, after)
	afterDigest := fmt.Sprintf("%x", sha256.Sum256(afterPayload))
	retry, err := store.EnsureAgentHeartbeatRevision(ctx, "edge", before, beforePayload, beforeDigest, now)
	if err != nil || retry.SnapshotDigest != issued.SnapshotDigest {
		t.Fatalf("replaying the issued snapshot changed its immutable payload: %+v, err=%v", retry, err)
	}
	if _, err := store.EnsureAgentHeartbeatRevision(ctx, "edge", after, afterPayload, afterDigest, now); err != nil {
		t.Fatalf("publish unaffected entries under the current policy: %v", err)
	}
	immutable, found, err := store.ResolveAgentRevisionPolicyArtifact(ctx, "edge", issued.Revision, issued.SnapshotDigest, retiredArtifact.ID)
	if err != nil || !found || fmt.Sprintf("%x", sha256.Sum256(immutable.Payload)) != retiredArtifact.SHA256 {
		t.Fatalf("issuing a new revision changed the old revision's artifact: found=%t, err=%v", found, err)
	}
}

func TestOfficialAgentRevisionWithholdsEntriesThatLoseDefaultPolicy(t *testing.T) {
	for _, kind := range []string{"ip", "waf"} {
		t.Run(kind, func(t *testing.T) {
			store, lockPath, platform := setupOfficialAgentEntryFixture(t)
			ctx, now := t.Context(), time.Now().UTC()
			oldKey, err := mldsa.GenerateKey(mldsa.MLDSA65())
			if err != nil {
				t.Fatal(err)
			}
			oldLock := writeAgentOfficialPolicy(t, lockPath, oldKey)
			policy, policyAssets := officialAgentFixtureManifest(t, pluginsdk.RuntimeWASMPolicy)
			defaultPolicy, payloads := officialAgentFixtureManifest(t, pluginsdk.RuntimeRPCService)
			defaultPolicy.ID = "official.default-waf"
			defaultPolicy.Runtime.HostScope, defaultPolicy.Runtime.PolicyKind = pluginsdk.HostScopeControlPlane, kind
			defaultPolicy.Runtime.Policy = &pluginsdk.RuntimePolicy{
				Kind: pluginsdk.RuntimeWASMPolicy, ABI: pluginsdk.PolicyABIV1, HostScope: pluginsdk.HostScopeAgent,
				Entry: policy.Runtime.Entry, ResourceBudget: policy.ResourceBudget, FailurePolicy: policy.FailurePolicy,
			}
			defaultPolicy.ExtensionPoints = []string{pluginsdk.ExtensionUIRoute, pluginsdk.ExtensionHTTPRequest}
			defaultPolicy.Permissions = policy.Permissions
			if kind == "ip" {
				defaultPolicy.ID = "ip-policy"
				defaultPolicy.ExtensionPoints = append(defaultPolicy.ExtensionPoints, pluginsdk.ExtensionL4Accept)
				defaultPolicy.Metadata = map[string]string{pluginsdk.PolicyModeHandlingMetadataKey: string(pluginsdk.PolicyModeHandlingRaw)}
			}
			defaultPolicy.UIRouteID = defaultPolicy.ID
			defaultPolicy.Artifacts = append(defaultPolicy.Artifacts, policy.Artifacts...)
			maps.Copy(payloads, policyAssets)
			seedOfficialAgentFixture(t, store, oldLock, oldKey, defaultPolicy, payloads, PluginInstanceRow{ID: "default-" + kind}, now)
			if kind == "ip" {
				if err := store.PutPluginPolicySettings(ctx, PluginPolicySettingsRow{InstanceID: "default-ip", Revision: 1, DefaultMode: string(pluginsdk.PolicyModeEnforce)}); err != nil {
					t.Fatal(err)
				}
			}

			httpRule := HTTPRuleRow{ID: 1, Enabled: true, FrontendURL: "http://default.example/", BackendURL: "http://127.0.0.1:8080"}
			if err := store.SeedHTTPRuleServices(ctx, "edge", []HTTPRuleRow{httpRule}); err != nil {
				t.Fatal(err)
			}
			if err := store.SeedL4RuleServices(ctx, "edge", []L4RuleRow{
				{ID: 11, Enabled: true, Protocol: "tcp", ListenHost: "127.0.0.1", ListenPort: 4241, BackendsJSON: `[{"host":"127.0.0.1","port":8080}]`},
			}); err != nil {
				t.Fatal(err)
			}
			input := AgentSnapshotInput{Platform: platform, DesiredRevision: 9}
			before, err := store.LoadAgentIntentSnapshot(ctx, "edge", input)
			if err != nil || len(before.Rules) != 1 || before.Rules[0].PolicyRef == nil || len(before.L4Rules) != 1 || (before.L4Rules[0].PolicyRef != nil) != (kind == "ip") {
				t.Fatalf("authorized default %s was not applied to the expected entries: HTTP=%+v L4=%+v, err=%v", kind, before.Rules, before.L4Rules, err)
			}
			replacement, err := mldsa.GenerateKey(mldsa.MLDSA65())
			if err != nil {
				t.Fatal(err)
			}
			newLock := writeAgentOfficialPolicy(t, lockPath, replacement)
			if kind == "waf" {
				policy.ID = "official.override-waf"
				seedOfficialAgentFixture(t, store, newLock, replacement, policy, policyAssets, PluginInstanceRow{
					ID: "override-waf", PolicyChainsJSON: `["override-waf"]`,
				}, now)
				override := HTTPRuleRow{ID: 2, Enabled: true, FrontendURL: "http://override.example/", BackendURL: "http://127.0.0.1:8080", PolicyRefJSON: `{"id":"override-waf"}`}
				if err := store.SeedHTTPRuleServices(ctx, "edge", []HTTPRuleRow{httpRule, override}); err != nil {
					t.Fatal(err)
				}
			}
			after, err := store.LoadAgentIntentSnapshot(ctx, "edge", input)
			if err != nil {
				t.Fatal(err)
			}
			if kind == "ip" && (len(after.Rules) != 0 || len(after.L4Rules) != 0 || len(after.PluginPolicies) != 0) {
				t.Fatalf("entries that relied on the revoked default IP were still projected: HTTP=%+v L4=%+v policies=%+v", after.Rules, after.L4Rules, after.PluginPolicies)
			}
			if kind == "waf" && (len(after.Rules) != 1 || after.Rules[0].ID != 2 || after.Rules[0].PolicyRef == nil || after.Rules[0].PolicyRef.ID != "override-waf" || len(after.L4Rules) != 1) {
				t.Fatalf("revoked default WAF did not close only affected HTTP entries: HTTP=%+v L4=%+v", after.Rules, after.L4Rules)
			}
		})
	}
}

func setupOfficialAgentEntryFixture(t *testing.T) (*GormStore, string, string) {
	t.Helper()
	store := newStorageMigrationTestStore(t, "local")
	platform := runtime.GOOS + "-" + runtime.GOARCH
	if err := store.SaveAgent(t.Context(), AgentRow{ID: "edge", Name: "Edge", Platform: platform}); err != nil {
		t.Fatal(err)
	}
	lockPath := filepath.Join(store.dataRoot, marketplace.OfficialMarketLockFile)
	t.Setenv(marketplace.OfficialMarketLockPathEnv, lockPath)
	return store, lockPath, platform
}

func writeAgentOfficialPolicy(t *testing.T, path string, key *mldsa.PrivateKey) marketplace.OfficialMarketLock {
	t.Helper()
	source := marketplace.OfficialSource()
	lock := marketplace.OfficialMarketLock{
		SchemaVersion: 1, Repository: source.URL, RefKind: source.RefKind, RefName: source.RefName,
		SDKABIs: []string{pluginsdk.PolicyABIV1, pluginsdk.RPCABIV1}, SignatureKeyID: plugins.OfficialSignatureKeyID,
		PostQuantumSigner: &marketplace.OfficialMarketSigner{
			KeyID: "official-agent-revision-fixture", PublicKey: base64.StdEncoding.EncodeToString(key.Public().(*mldsa.PublicKey).Bytes()),
		},
	}
	data, err := yaml.Marshal(lock)
	if err != nil {
		t.Fatal(err)
	}
	writeAgentOfficialFixture(t, path, data)
	return lock
}

func seedOfficialAgentPackage(t *testing.T, store *GormStore, lock marketplace.OfficialMarketLock, key *mldsa.PrivateKey, runtimeKind string, now time.Time) PluginArtifactRow {
	t.Helper()
	manifest, payloads := officialAgentFixtureManifest(t, runtimeKind)
	return seedOfficialAgentFixture(t, store, lock, key, manifest, payloads, PluginInstanceRow{
		ID: "agent-fixture", PolicyChainsJSON: `["agent-fixture"]`,
	}, now)
}

func officialAgentFixtureManifest(t *testing.T, runtimeKind string) (plugins.Manifest, map[string][]byte) {
	t.Helper()
	wasm := runtimeKind == pluginsdk.RuntimeWASMPolicy
	artifact, payload := officialAgentFixtureArtifact(t, wasm)
	manifest := plugins.Manifest{
		SchemaVersion: 1, ID: "official.agent-fixture", Version: "1.0.0", Name: "Official Agent fixture",
		Compatibility: plugins.Compatibility{Host: "*", Agent: "*"},
		Runtime:       plugins.Runtime{Kind: runtimeKind, ABI: pluginsdk.PolicyABIV1, HostScope: "agent", Entry: artifact.Path, PolicyKind: "waf"},
		Artifacts:     []plugins.Artifact{artifact}, ExtensionPoints: []string{"http.request"},
		Permissions: []plugins.Permission{{Name: "http.inspect"}}, ConfigSchema: plugins.ConfigSchemaFile,
		ResourceBudget: plugins.ResourceBudget{TimeoutMS: 2, MemoryBytes: 1048576, Concurrency: 8, InputBytes: 65536, OutputBytes: 4096},
		FailurePolicy:  plugins.FailurePolicy{OnError: "fail-open", OnBudget: "fail-open", Restart: "never", CoreFallback: "preserve"},
		Cleanup:        pluginsdk.CleanupPolicy{Instances: "delete", Config: "delete", OwnedData: "delete", Grants: "delete", SharedRefs: "retain", AuditEvents: "retain"},
	}
	if !wasm {
		manifest.Runtime.ABI, manifest.Runtime.PolicyKind = pluginsdk.RPCABIV1, ""
		manifest.Runtime.Entry = "plugin"
		manifest.ExtensionPoints = []string{"dns.provider"}
		manifest.Permissions = []plugins.Permission{{Name: "dns.manage"}}
		manifest.ResourceBudget.TimeoutMS, manifest.ResourceBudget.CPUMillis = 2000, 100
		manifest.FailurePolicy.OnError, manifest.FailurePolicy.OnBudget = "fail-closed", "fail-closed"
	}
	return manifest, map[string][]byte{artifact.Path: payload}
}

func seedOfficialAgentFixture(t *testing.T, store *GormStore, lock marketplace.OfficialMarketLock, key *mldsa.PrivateKey, manifest plugins.Manifest, payloads map[string][]byte, instance PluginInstanceRow, now time.Time) PluginArtifactRow {
	t.Helper()
	manifest.Signature = plugins.Signature{Algorithm: pluginsdk.OfficialSignatureAlgorithmV2, KeyID: lock.PostQuantumSigner.KeyID, File: plugins.OfficialPackageSignatureFile}
	manifestData, err := yaml.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{
		plugins.PackageManifestFile: manifestData, plugins.ConfigSchemaFile: []byte(`{"type":"object"}`),
		"NOTICE": []byte("Isolated Agent fixture"), "sbom.spdx.json": []byte("{}"),
	}
	maps.Copy(files, payloads)
	modes := map[string]string{}
	for _, artifact := range manifest.Artifacts {
		if artifact.Mode == "executable" {
			modes[artifact.Path] = "0755"
		}
	}
	payloadDigest, records := officialAgentFixtureRecords(files, modes)
	files[plugins.OfficialPackageFilesFile] = officialAgentFixtureJSON(t, map[string]any{
		"schema_version": 1, "payload_sha256": hex.EncodeToString(payloadDigest[:]), "files": records,
	})
	message, options, err := pluginsdk.OfficialSignatureV2Input(lock.PostQuantumSigner.KeyID, pluginsdk.OfficialSignaturePurposePackage, payloadDigest)
	if err != nil {
		t.Fatal(err)
	}
	signature, err := key.Sign(nil, message, options)
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := pluginsdk.NewOfficialSignatureV2(lock.PostQuantumSigner.KeyID, pluginsdk.OfficialSignaturePurposePackage, payloadDigest, signature)
	if err != nil {
		t.Fatal(err)
	}
	files[plugins.OfficialPackageSignatureFile] = officialAgentFixtureJSON(t, envelope)
	packageDigest, _ := officialAgentFixtureRecords(files, modes)
	digest := hex.EncodeToString(packageDigest[:])
	staging := t.TempDir()
	for name, data := range files {
		writeAgentOfficialFixture(t, filepath.Join(staging, filepath.FromSlash(name)), data)
	}
	base := plugins.NewValidator(plugins.ValidatorOptions{})
	validator, err := lock.Validator(base)
	if err != nil {
		t.Fatal(err)
	}
	trust, err := lock.SignatureTrust(lock.PostQuantumSigner.KeyID)
	if err != nil {
		t.Fatal(err)
	}
	verified, err := validator.ValidatePackage(staging, plugins.PackageExpectation{ID: manifest.ID, Version: manifest.Version, SHA256: digest, SignatureKeyID: trust.KeyID})
	if err != nil {
		t.Fatal(err)
	}
	cacheRoot := filepath.Join(store.dataRoot, "plugins", "packages")
	cachePath, err := marketplace.ImportVerifiedPackage(cacheRoot, verified, validator, trust)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = marketplace.DiscardVerifiedCacheRoot(cacheRoot) })
	source := marketplace.OfficialSource()
	catalog := officialStoreSnapshot(store.dataRoot, source, "snapshot_"+strings.ReplaceAll(manifest.ID, ".", "-"), "a", trust, trust, manifest.Version, "b")
	catalog.Entries[0].ID, catalog.Entries[0].PackageSHA256 = manifest.ID, digest
	if err := store.PromoteSnapshot(t.Context(), source, catalog); err != nil {
		t.Fatal(err)
	}
	pkg := PluginPackageRow{
		Digest: digest, PluginID: manifest.ID, Version: manifest.Version, CachePath: cachePath,
		SourceID: source.ID, SourceKind: source.Kind, SignaturePublicKey: trust.PublicKey, SignatureFingerprint: trust.Fingerprint,
		ManifestJSON: string(officialAgentFixtureJSON(t, verified.Manifest)), ConfigSchemaJSON: string(officialAgentFixtureJSON(t, verified.ConfigSchema)), VerifiedAt: now,
	}
	pkg, artifacts, err := ProjectPluginPackage(pkg, verified.Manifest)
	if err != nil {
		t.Fatal(err)
	}
	installed := InstalledPluginRow{
		PluginID: manifest.ID, ActivePackageDigest: pkg.Digest, ActivePackageIdentity: pkg.Identity,
		RuntimeKind: pkg.RuntimeKind, RuntimeABI: pkg.RuntimeABI, HostScope: pkg.HostScope,
		ActiveSourceID: source.ID, ActiveSourceKind: source.Kind,
		ActiveSignatureKeyID: trust.KeyID, ActiveSignaturePublicKey: trust.PublicKey, ActiveSignatureFingerprint: trust.Fingerprint,
		DesiredLifecycle: "enabled", CurrentLifecycle: "active", LastOperationID: "fixture-install",
		CleanupPolicyJSON: string(officialAgentFixtureJSON(t, verified.Manifest.Cleanup)), InstalledAt: now, UpdatedAt: now,
	}
	instance.PluginID, instance.ResourceGroupID, instance.ConfigVersion = manifest.ID, "default", 1
	instance.IncarnationID = "inc-" + instance.ID
	instance.ConfigJSON, instance.TargetJSON, instance.DesiredEnabled, instance.UpdatedAt = "{}", `["edge"]`, true, now
	if pluginsdk.RuntimeProjectsControlPlaneUIAndAgentPolicy(manifest.Runtime) {
		instance.TargetJSON = `[]`
	}
	for _, row := range []any{&pkg, &artifacts, &installed, &instance} {
		if err := store.db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	return artifacts[0]
}

func officialAgentFixtureArtifact(t *testing.T, wasm bool) (plugins.Artifact, []byte) {
	t.Helper()
	artifact := plugins.Artifact{Path: "artifacts/policy.wasm", Mode: "wasm"}
	var payload []byte
	var err error
	if wasm {
		path := filepath.Join("..", "..", "..", "..", "..", "plugin-sdk", "policy", "v1", "testdata", "compatible_guest.wasm.hex")
		encoded, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		payload, err = hex.DecodeString(strings.TrimSpace(string(encoded)))
		if err != nil {
			t.Fatal(err)
		}
	} else {
		native := []string{"/bin/true", "/usr/bin/true"}
		name := "plugin"
		if runtime.GOOS == "windows" {
			native = []string{filepath.Join(os.Getenv("SystemRoot"), "System32", "where.exe")}
			name += ".exe"
		}
		for _, path := range native {
			payload, err = os.ReadFile(path)
			if err == nil {
				break
			}
		}
		if err != nil {
			self, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			payload, err = os.ReadFile(self)
			if err != nil {
				t.Fatal(err)
			}
		}
		artifact.Path, artifact.Mode = "artifacts/"+runtime.GOOS+"-"+runtime.GOARCH+"/"+name, "executable"
		artifact.GOOS, artifact.GOARCH = runtime.GOOS, runtime.GOARCH
	}
	artifact.SHA256, artifact.Size = fmt.Sprintf("%x", sha256.Sum256(payload)), int64(len(payload))
	return artifact, payload
}

func officialAgentFixtureRecords(files map[string][]byte, modes map[string]string) ([32]byte, []any) {
	hasher := sha256.New()
	records := make([]any, 0, len(files))
	for _, name := range slices.Sorted(maps.Keys(files)) {
		data := files[name]
		mode := modes[name]
		if mode == "" {
			mode = "0644"
		}
		digest := fmt.Sprintf("%x", sha256.Sum256(data))
		fmt.Fprintf(hasher, "%s\x00%s\x00%d\x00%s\n", name, mode, len(data), digest)
		records = append(records, map[string]any{"path": name, "mode": mode, "size": len(data), "sha256": digest})
	}
	return [32]byte(hasher.Sum(nil)), records
}

func officialAgentFixtureJSON(t *testing.T, value any) []byte {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func writeAgentOfficialFixture(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}
