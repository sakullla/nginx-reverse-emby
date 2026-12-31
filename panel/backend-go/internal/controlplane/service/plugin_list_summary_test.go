package service

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/marketplace"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/plugins"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

type listSummarySeedSpec struct {
	PluginID        string
	Name            string
	Description     string
	Version         string
	Digest          string
	SourceID        string
	SourceKind      string
	HostScope       string
	HasHTTPBackend  bool
	ExtensionPoints []string
	UIRouteID       string
	Lifecycle       string
}

func seedInstalledPluginForSummaryTest(t *testing.T, store *storage.GormStore, spec listSummarySeedSpec) (storage.InstalledPluginRow, string) {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Second)
	if spec.Digest == "" {
		spec.Digest = strings.Repeat("a", 64)
	}
	if spec.SourceID == "" {
		spec.SourceID = "custom-a"
	}
	if spec.SourceKind == "" {
		spec.SourceKind = marketplace.SourceKindCustom
	}
	if spec.HostScope == "" {
		spec.HostScope = pluginsdk.HostScopeAgent
	}
	if spec.Lifecycle == "" {
		spec.Lifecycle = "enabled"
	}
	extPoints := append([]string(nil), spec.ExtensionPoints...)
	var providers []pluginsdk.HTTPBackendProviderDescriptor
	if spec.HasHTTPBackend {
		providers = []pluginsdk.HTTPBackendProviderDescriptor{{
			ID:          "web",
			DisplayName: "Web",
		}}
		if !hasPluginExtension(extPoints, pluginsdk.ExtensionHTTPBackendProvider) {
			extPoints = append(extPoints, pluginsdk.ExtensionHTTPBackendProvider)
		}
	}
	artifactDigest := strings.Repeat("b", 64)
	manifest := plugins.Manifest{
		SchemaVersion: pluginsdk.PluginManifestSchemaVersion,
		ID:            spec.PluginID,
		Version:       spec.Version,
		Name:          spec.Name,
		Description:   spec.Description,
		Compatibility: pluginsdk.Compatibility{
			Host:  ">=0.0.0",
			Agent: ">=0.0.0",
		},
		Runtime: pluginsdk.Runtime{
			Kind:      pluginsdk.RuntimeRPCService,
			ABI:       "rpc-service/v1",
			HostScope: spec.HostScope,
			Entry:     "artifacts/plugin",
		},
		Artifacts: []pluginsdk.Artifact{{
			Path:   "artifacts/plugin",
			SHA256: artifactDigest,
			Size:   128,
			Mode:   "exec",
			GOOS:   "linux",
			GOARCH: "amd64",
		}},
		ExtensionPoints:      extPoints,
		HTTPBackendProviders: providers,
		ConfigSchema:         "config.schema.json",
		UIRouteID:            spec.UIRouteID,
		ResourceBudget:       pluginsdk.ResourceBudget{TimeoutMS: 5000, MemoryBytes: 64 << 20, Concurrency: 4},
		FailurePolicy:        pluginsdk.FailurePolicy{OnError: "fail-closed"},
		Signature:            pluginsdk.Signature{KeyID: "signer-1", Algorithm: "ed25519", File: "package.sig"},
		Cleanup:              pluginsdk.CleanupPolicy{Instances: "delete"},
	}
	manifestJSON, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	cleanupJSON, err := json.Marshal(manifest.Cleanup)
	if err != nil {
		t.Fatal(err)
	}
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pubB64 := base64.StdEncoding.EncodeToString(pub)
	fingerprint, err := marketplace.SourceSignerFingerprint(pubB64)
	if err != nil {
		t.Fatal(err)
	}
	pkgRow := storage.PluginPackageRow{
		Digest:               spec.Digest,
		PluginID:             spec.PluginID,
		Version:              spec.Version,
		SourceID:             spec.SourceID,
		SourceKind:           spec.SourceKind,
		SignatureKeyID:       "signer-1",
		SignaturePublicKey:   pubB64,
		SignatureFingerprint: fingerprint,
		CachePath:            filepath.Join(t.TempDir(), spec.PluginID),
		ManifestJSON:         string(manifestJSON),
		ConfigSchemaJSON:     `{"type":"object","additionalProperties":false}`,
		VerifiedAt:           now,
	}
	pkgRow.Identity = storage.PluginPackageIdentity(spec.Digest, spec.SourceID, fingerprint)
	pkgRow, artifacts, err := storage.ProjectPluginPackage(pkgRow, manifest)
	if err != nil {
		t.Fatal(err)
	}
	opID := "op-install-" + spec.PluginID
	operation := storage.PluginOperationRow{
		ID:                         opID,
		PluginID:                   spec.PluginID,
		Kind:                       "install",
		Status:                     "succeeded",
		TargetPackageDigest:        spec.Digest,
		TargetPackageIdentity:      pkgRow.Identity,
		TargetSignatureKeyID:       "signer-1",
		TargetSignaturePublicKey:   pubB64,
		TargetSignatureFingerprint: fingerprint,
		ActorID:                    "admin",
		AgentResultsJSON:           `{}`,
		SourceID:                   spec.SourceID,
		SourceKind:                 spec.SourceKind,
		CreatedAt:                  now,
		CompletedAt:                &now,
	}
	if err := storage.BindPluginOperationPackage(&operation, pkgRow); err != nil {
		t.Fatal(err)
	}
	installed := storage.InstalledPluginRow{
		PluginID:                   spec.PluginID,
		ActivePackageDigest:        spec.Digest,
		ActivePackageIdentity:      pkgRow.Identity,
		RuntimeKind:                manifest.Runtime.Kind,
		RuntimeABI:                 manifest.Runtime.ABI,
		HostScope:                  manifest.Runtime.HostScope,
		ActiveSourceID:             spec.SourceID,
		ActiveSourceKind:           spec.SourceKind,
		ActiveSignatureKeyID:       "signer-1",
		ActiveSignaturePublicKey:   pubB64,
		ActiveSignatureFingerprint: fingerprint,
		DesiredLifecycle:           spec.Lifecycle,
		CurrentLifecycle:           spec.Lifecycle,
		CleanupPolicyJSON:          string(cleanupJSON),
		LastOperationID:            opID,
		StateVersion:               1,
		InstalledAt:                now,
		UpdatedAt:                  now,
	}
	if err := store.InstallPlugin(t.Context(), storage.PluginInstallTransaction{
		Package:   pkgRow,
		Artifacts: artifacts,
		Installed: installed,
		Operation: operation,
		Audit: storage.AuditEventRow{
			ID:           "audit-install-" + spec.PluginID,
			ActorID:      "admin",
			Action:       "plugin.install",
			TargetKind:   "plugin",
			TargetID:     spec.PluginID,
			Result:       "success",
			MetadataJSON: `{}`,
			CreatedAt:    now,
		},
	}); err != nil {
		t.Fatalf("InstallPlugin(%s) error = %v", spec.PluginID, err)
	}
	return installed, artifactDigest
}

func seedPluginInstanceForSummaryTest(t *testing.T, store *storage.GormStore, installed *storage.InstalledPluginRow, instance storage.PluginInstanceRow) {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Second)
	if instance.ConfigJSON == "" {
		instance.ConfigJSON = `{}`
	}
	if instance.StatusSummaryJSON == "" {
		instance.StatusSummaryJSON = `{}`
	}
	if instance.PolicyChainsJSON == "" {
		instance.PolicyChainsJSON = `[]`
	}
	if instance.BindingsJSON == "" {
		instance.BindingsJSON = `[]`
	}
	if instance.SecretHandlesJSON == "" {
		instance.SecretHandlesJSON = `[]`
	}
	if instance.UpdatedAt.IsZero() {
		instance.UpdatedAt = now
	}
	opID := "op-cfg-" + instance.ID
	expectedVersion := installed.StateVersion
	nextInstalled := *installed
	nextInstalled.StateVersion++
	nextInstalled.LastOperationID = opID
	nextInstalled.UpdatedAt = now
	if err := store.ApplyPluginMutation(t.Context(), storage.PluginMutation{
		PluginID:             installed.PluginID,
		ExpectedActive:       installed.ActivePackageDigest,
		ExpectedStateVersion: expectedVersion,
		Installed:            &nextInstalled,
		ReplaceInstance:      &instance,
		Operation: storage.PluginOperationRow{
			ID:               opID,
			PluginID:         installed.PluginID,
			InstanceID:       instance.ID,
			ResourceGroupID:  instance.ResourceGroupID,
			Kind:             "configure",
			Status:           "succeeded",
			ActorID:          "admin",
			AgentResultsJSON: `{}`,
			CreatedAt:        now,
			CompletedAt:      &now,
		},
		CompleteOperation: false,
		Audit: storage.AuditEventRow{
			ID:           "audit-cfg-" + instance.ID,
			ActorID:      "admin",
			Action:       "plugin.configure",
			TargetKind:   "plugin",
			TargetID:     installed.PluginID,
			Result:       "success",
			MetadataJSON: `{}`,
			CreatedAt:    now,
		},
	}); err != nil {
		t.Fatalf("ApplyPluginMutation(%s) error = %v", instance.ID, err)
	}
	*installed = nextInstalled
}

func seedCustomMarketplaceSourceWithSnapshot(t *testing.T, root string, store *storage.GormStore, id, kind string, entries []plugins.MarketEntry, direct *plugins.DirectPluginSnapshot) marketplace.Source {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Second)
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pubB64 := base64.StdEncoding.EncodeToString(pub)
	fp, err := marketplace.SourceSignerFingerprint(pubB64)
	if err != nil {
		t.Fatal(err)
	}
	purpose := marketplace.SourcePurposeMarket
	if direct != nil {
		purpose = marketplace.SourcePurposePlugin
	}
	source := marketplace.Source{
		ID:                id,
		Kind:              kind,
		Purpose:           purpose,
		Name:              "Source " + id,
		URL:               "https://example.test/" + id + ".git",
		RefKind:           marketplace.GitRefKindBranch,
		RefName:           "main",
		SignerKeyID:       "key-" + id,
		SignerSecretRef:   "secret-" + id,
		SignerPublicKey:   pubB64,
		SignerFingerprint: fp,
		RiskLabel:         marketplace.UntrustedRiskLabel,
		ConfigRevision:    1,
		UpdatedAt:         now,
	}
	if err := store.SaveMarketplaceSource(t.Context(), source); err != nil {
		t.Fatalf("SaveMarketplaceSource(%s) error = %v", id, err)
	}
	if entries == nil && direct == nil {
		return source
	}
	commit := strings.Repeat("1", 40)
	snap := marketplace.Snapshot{
		ID:             "snap-" + id,
		SourceID:       id,
		Commit:         commit,
		SourceRevision: source.ConfigRevision,
		RefKind:        source.RefKind,
		RefName:        source.RefName,
		Path:           filepath.Join(root, "marketplace", "snapshots", id, "snap-"+id),
		ValidatedAt:    now,
		Entries:        entries,
		DirectPlugin:   direct,
	}
	if err := store.PromoteSnapshot(t.Context(), source, snap); err != nil {
		t.Fatalf("PromoteSnapshot(%s) error = %v", id, err)
	}
	updated, ok, err := store.GetMarketplaceSource(t.Context(), id)
	if err != nil || !ok {
		t.Fatalf("GetMarketplaceSource(%s) ok=%v err=%v", id, ok, err)
	}
	return updated
}

func TestPluginListForActorSummaryProjectionAndRBAC(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	store, err := newServiceSQLiteStore(t, root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	// Write-path PluginSummary / PluginDetail omit nil projection fields.
	emptySummary := pluginSummary(storage.InstalledPluginRow{
		PluginID:            "demo",
		ActivePackageDigest: strings.Repeat("a", 64),
		DesiredLifecycle:    "enabled",
		CurrentLifecycle:    "enabled",
	})
	if raw, err := json.Marshal(emptySummary); err != nil || strings.Contains(string(raw), `"summary"`) {
		t.Fatalf("write-path PluginSummary must omit nil summary: %s (%v)", raw, err)
	}
	if raw, err := json.Marshal(PluginDetail{Plugin: emptySummary}); err != nil || strings.Contains(string(raw), `"available_update"`) {
		t.Fatalf("PluginDetail must omit nil available_update: %s (%v)", raw, err)
	}

	if err := store.SaveAgent(t.Context(), storage.AgentRow{ID: "edge-a", Name: "Edge A"}); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveAgent(t.Context(), storage.AgentRow{ID: "edge-b", Name: "Edge B"}); err != nil {
		t.Fatal(err)
	}

	httpInstalled, httpArtifactDigest := seedInstalledPluginForSummaryTest(t, store, listSummarySeedSpec{
		PluginID:        "app-http",
		Name:            "HTTP 应用",
		Description:     "提供 HTTP 后端服务",
		Version:         "1.0.0",
		Digest:          strings.Repeat("1", 64),
		SourceID:        "custom-a",
		SourceKind:      marketplace.SourceKindCustom,
		HostScope:       pluginsdk.HostScopeAgent,
		HasHTTPBackend:  true,
		ExtensionPoints: []string{pluginsdk.ExtensionUIRoute},
		UIRouteID:       "app-http-ui",
	})
	// Seed inst-a as "degraded" (matching multi-node partial failure behavior in
	// plugins.go where a single failed agent marks the shared instance degraded)
	// with edge-a reporting "active" and edge-b reporting "failed".
	seedPluginInstanceForSummaryTest(t, store, &httpInstalled, storage.PluginInstanceRow{
		ID:              "inst-a",
		PluginID:        "app-http",
		ResourceGroupID: "group-a",
		TargetJSON:      `["edge-a","edge-b"]`,
		DesiredEnabled:  true,
		CurrentState:    "degraded",
	})
	seedPluginInstanceForSummaryTest(t, store, &httpInstalled, storage.PluginInstanceRow{
		ID:              "inst-b",
		PluginID:        "app-http",
		ResourceGroupID: "group-b",
		TargetJSON:      `["edge-missing"]`,
		DesiredEnabled:  true,
		CurrentState:    "active",
	})
	// Stage and report runtime statuses for inst-a under the plugin's last operation.
	genA := strings.Repeat("c", 64)
	genB := strings.Repeat("d", 64)
	if err := store.StagePluginAgentRuntimeStatuses(t.Context(), []storage.PluginAgentRuntimeStatusRow{
		{
			OperationID:    httpInstalled.LastOperationID,
			AgentID:        "edge-a",
			InstanceID:     "inst-a",
			PluginID:       "app-http",
			Revision:       1,
			GenerationID:   genA,
			PackageDigest:  httpInstalled.ActivePackageDigest,
			ArtifactDigest: httpArtifactDigest,
			State:          "applying",
		},
		{
			OperationID:    httpInstalled.LastOperationID,
			AgentID:        "edge-b",
			InstanceID:     "inst-a",
			PluginID:       "app-http",
			Revision:       1,
			GenerationID:   genB,
			PackageDigest:  httpInstalled.ActivePackageDigest,
			ArtifactDigest: httpArtifactDigest,
			State:          "applying",
		},
	}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.RecordPluginAgentRuntimeReport(t.Context(), storage.PluginGenerationReport{
		OperationID:    httpInstalled.LastOperationID,
		AgentID:        "edge-a",
		InstanceID:     "inst-a",
		PluginID:       "app-http",
		Revision:       1,
		GenerationID:   genA,
		PackageDigest:  httpInstalled.ActivePackageDigest,
		ArtifactDigest: httpArtifactDigest,
		State:          "active",
		Sequence:       1,
	}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.RecordPluginAgentRuntimeReport(t.Context(), storage.PluginGenerationReport{
		OperationID:    httpInstalled.LastOperationID,
		AgentID:        "edge-b",
		InstanceID:     "inst-a",
		PluginID:       "app-http",
		Revision:       1,
		GenerationID:   genB,
		PackageDigest:  httpInstalled.ActivePackageDigest,
		ArtifactDigest: httpArtifactDigest,
		State:          "failed",
		Sequence:       1,
	}); err != nil {
		t.Fatal(err)
	}

	cpInstalled, _ := seedInstalledPluginForSummaryTest(t, store, listSummarySeedSpec{
		PluginID:        "cp-only",
		Name:            "控制面插件",
		Description:     "仅运行在控制面",
		Version:         "2.0.0",
		Digest:          strings.Repeat("2", 64),
		SourceID:        "custom-cp",
		SourceKind:      marketplace.SourceKindCustom,
		HostScope:       pluginsdk.HostScopeControlPlane,
		ExtensionPoints: []string{pluginsdk.ExtensionUIRoute},
	})
	seedPluginInstanceForSummaryTest(t, store, &cpInstalled, storage.PluginInstanceRow{
		ID:              "inst-cp",
		PluginID:        "cp-only",
		ResourceGroupID: "group-b",
		TargetJSON:      `["local"]`,
		DesiredEnabled:  true,
		CurrentState:    "active",
	})

	seedInstalledPluginForSummaryTest(t, store, listSummarySeedSpec{
		PluginID:    "undeployed-app",
		Name:        "未部署插件",
		Description: "尚无实例",
		Version:     "0.5.0",
		Digest:      strings.Repeat("3", 64),
		HostScope:   pluginsdk.HostScopeAgent,
	})

	svc := NewPluginService(store, filepath.Join(root, "plugins", "packages"))

	// Unauthorized actor must be rejected.
	if _, err := svc.ListForActor(t.Context(), authz.Actor{ID: "nobody"}); !errors.Is(err, authz.ErrForbidden) {
		t.Fatalf("unauthorized ListForActor err = %v, want ErrForbidden", err)
	}

	// Admin actor sees all plugins and full aggregated counts.
	admin := authz.Actor{ID: "admin", Permissions: []string{authz.PermissionSystemAdmin}}
	adminList, err := svc.ListForActor(t.Context(), admin)
	if err != nil {
		t.Fatalf("admin ListForActor() error = %v", err)
	}
	if len(adminList) != 3 {
		t.Fatalf("admin ListForActor len = %d, want 3", len(adminList))
	}
	byID := make(map[string]PluginSummary, len(adminList))
	for _, item := range adminList {
		byID[item.PluginID] = item
	}
	appHTTP := byID["app-http"]
	if appHTTP.Summary == nil {
		t.Fatalf("app-http summary is nil")
	}
	if appHTTP.Summary.Name != "HTTP 应用" || appHTTP.Summary.Description != "提供 HTTP 后端服务" || !appHTTP.Summary.HasHTTPBackend || appHTTP.Summary.UIRouteID != "app-http-ui" {
		t.Fatalf("app-http manifest summary = %+v", appHTTP.Summary)
	}
	if appHTTP.Summary.InstanceCount != 2 || appHTTP.Summary.TargetAgentCount != 3 || appHTTP.Summary.AbnormalAgentCount != 2 {
		t.Fatalf("app-http counts = %+v, want instances=2 targets=3 abnormal=2", appHTTP.Summary)
	}
	if appHTTP.Summary.ReadyAgentCount == nil || *appHTTP.Summary.ReadyAgentCount != 0 {
		t.Fatalf("runtime active with revision 1 still awaiting node sync: %+v", appHTTP.Summary)
	}

	cpOnly := byID["cp-only"]
	if cpOnly.Summary == nil {
		t.Fatalf("cp-only summary is nil")
	}
	if cpOnly.Summary.HasHTTPBackend || cpOnly.Summary.UIRouteID != "cp-only" || cpOnly.Summary.InstanceCount != 1 || cpOnly.Summary.TargetAgentCount != 0 || cpOnly.Summary.AbnormalAgentCount != 0 || cpOnly.Summary.ReadyAgentCount != nil {
		t.Fatalf("cp-only summary = %+v", cpOnly.Summary)
	}

	undeployed := byID["undeployed-app"]
	if undeployed.Summary == nil || undeployed.Summary.InstanceCount != 0 || undeployed.Summary.TargetAgentCount != 0 || undeployed.Summary.AbnormalAgentCount != 0 {
		t.Fatalf("undeployed summary = %+v", undeployed.Summary)
	}

	// Non-admin actor scoped to group-a sees only app-http and only inst-a's counts.
	viewer := authz.Actor{
		ID:                    "viewer-a",
		Permissions:           []string{authz.PermissionResourceRead},
		VisibleResourceGroups: []string{"group-a"},
	}
	viewerList, err := svc.ListForActor(t.Context(), viewer)
	if err != nil {
		t.Fatalf("viewer ListForActor() error = %v", err)
	}
	if len(viewerList) != 1 || viewerList[0].PluginID != "app-http" {
		t.Fatalf("viewer plugins = %#v, want only app-http", viewerList)
	}
	if viewerList[0].Summary == nil {
		t.Fatalf("viewer app-http summary is nil")
	}
	if viewerList[0].Summary.InstanceCount != 1 || viewerList[0].Summary.TargetAgentCount != 2 || viewerList[0].Summary.AbnormalAgentCount != 1 {
		t.Fatalf("viewer app-http summary = %+v, want instances=1 targets=2 abnormal=1", viewerList[0].Summary)
	}
	if viewerList[0].Summary.ReadyAgentCount == nil || *viewerList[0].Summary.ReadyAgentCount != 0 {
		t.Fatalf("scoped node waiting for revision 1 must not count as ready: %+v", viewerList[0].Summary)
	}

	// Keep the stored active runtime report and catch up the revision.
	// Only the heartbeat changes while the agent remains in the inventory.
	now := time.Now().UTC().Truncate(time.Second)
	svc.now = func() time.Time { return now }
	svc.cfg.HeartbeatInterval = 10 * time.Second
	agent, found, err := store.GetAgent(t.Context(), "edge-a")
	if err != nil || !found {
		t.Fatalf("read stored agent: %v, found %v", err, found)
	}
	agent.CurrentRevision, agent.DesiredRevision, agent.LastApplyRevision, agent.LastApplyStatus = 1, 1, 1, "success"
	agents := NewAgentService(svc.cfg, store)
	agents.now = svc.now
	for _, tc := range []struct {
		lastSeen        string
		connection      string
		ready, abnormal int
	}{
		{now.Add(-30 * time.Second).Format(time.RFC3339), "online", 1, 1},
		{now.Add(-30*time.Second - time.Nanosecond).Format(time.RFC3339Nano), "offline", 0, 2},
		{now.Add(-time.Hour).Format(time.RFC3339), "offline", 0, 2},
		{"", "unknown", 0, 1}, {"invalid", "unknown", 0, 1}, {now.Add(time.Hour).Format(time.RFC3339), "unknown", 0, 1},
	} {
		agent.LastSeenAt = tc.lastSeen
		if err := store.SaveAgent(t.Context(), agent); err != nil {
			t.Fatal(err)
		}
		list, err := svc.ListProjectionsForActor(t.Context(), viewer)
		if err != nil || len(list) != 1 || len(list[0].AgentStatuses) != 2 {
			t.Fatalf("scoped plugin projection: %v, rows %d", err, len(list))
		}
		status := list[0].AgentStatuses[0]
		if status.AgentID != agent.ID || !status.Available || status.RuntimeState != "active" || status.CurrentRevision != 1 || status.ConnectionStatus != tc.connection {
			t.Fatalf("expected stored active status and %s connection: %+v", tc.connection, status)
		}
		summary := list[0].Plugin.Summary
		option := AgentOptionOf(agents.agentSummaryFromInputs(agent, storage.AgentSummaryInputs{}))
		if summary.ReadyAgentCount == nil || *summary.ReadyAgentCount != tc.ready || summary.AbnormalAgentCount != tc.abnormal || option.Online != (tc.ready == 1) {
			t.Errorf("heartbeat %q: summary %+v, picker online=%t, want ready=%d abnormal=%d", tc.lastSeen, summary, option.Online, tc.ready, tc.abnormal)
		}
	}
}

func TestPluginAvailableUpdateFromCachedSnapshotsAndFaultTolerance(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	store, err := newServiceSQLiteStore(t, root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	cacheRoot := filepath.Join(root, "plugins", "packages")
	t.Cleanup(func() { _ = marketplace.DiscardVerifiedCacheRoot(cacheRoot) })

	// Seed real signed package for app-market and app-stale-only so DetailForActor verifies integrity end-to-end.
	seedVerifiedPluginForSummaryTest := func(pluginID, sourceID string) {
		t.Helper()
		_, key, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		pubB64 := base64.StdEncoding.EncodeToString(key.Public().(ed25519.PublicKey))
		fp, err := marketplace.SourceSignerFingerprint(pubB64)
		if err != nil {
			t.Fatal(err)
		}
		validator := plugins.NewValidator(plugins.ValidatorOptions{
			HostVersion:         "0.0.0-dev",
			TrustedSigners:      map[string]ed25519.PublicKey{"test-fixture": key.Public().(ed25519.PublicKey)},
			TrustedSignerPolicy: plugins.TrustedSignerPolicyExact,
		})
		pkgDir := t.TempDir()
		binName := "plugin"
		if runtime.GOOS == "windows" {
			binName += ".exe"
		}
		artifactPath := "artifacts/" + runtime.GOOS + "-" + runtime.GOARCH + "/" + binName
		artifactBytes, err := readTestELFArtifact(t)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(pkgDir, filepath.Dir(artifactPath)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(pkgDir, artifactPath), artifactBytes, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(pkgDir, plugins.ConfigSchemaFile), []byte(`{"type":"object","additionalProperties":false}`), 0o644); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(artifactBytes)
		manifestYAML := fmt.Sprintf(`schema_version: 1
id: %s
version: 1.0.0
name: %s
compatibility:
  host: "*"
  agent: "*"
runtime:
  kind: rpc-service
  abi: nre:rpc/v1
  host_scope: agent
  entry: plugin
artifacts:
  - path: %s
    sha256: %s
    size: %d
    mode: executable
    goos: %s
    goarch: %s
extension_points: [http.backend-provider]
http_backend_providers:
  - {id: default, display_name: Default}
permissions: [http.outbound]
config_schema: config.schema.json
resource_budget:
  timeout_ms: 2000
  memory_bytes: 1048576
  concurrency: 8
  input_bytes: 65536
  output_bytes: 4096
  cpu_millis: 100
  restarts: 1
failure_policy:
  on_error: fail-open
  on_budget: fail-open
  restart: on-failure
  core_fallback: preserve
signature:
  algorithm: ed25519
  key_id: test-fixture
  file: package.sig
cleanup:
  instances: delete
  config: delete
  owned_data: delete
  grants: delete
  shared_refs: retain
  audit_events: retain
`, pluginID, pluginID, artifactPath, hex.EncodeToString(sum[:]), len(artifactBytes), runtime.GOOS, runtime.GOARCH)
		if err := os.WriteFile(filepath.Join(pkgDir, plugins.PackageManifestFile), []byte(manifestYAML), 0o644); err != nil {
			t.Fatal(err)
		}
		digest, err := plugins.ComputePackageDigest(pkgDir)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(pkgDir, plugins.PackageDigestFile), []byte(digest+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(pkgDir, plugins.PackageSignatureFile), []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(key, []byte(digest)))+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		validated, err := validator.ValidatePackage(pkgDir, plugins.PackageExpectation{ID: pluginID, Version: "1.0.0", SignatureKeyID: "test-fixture"})
		if err != nil {
			t.Fatalf("ValidatePackage(%s) error = %v", pluginID, err)
		}
		trust := marketplace.SignatureTrust{
			SourceID: sourceID, SourceKind: marketplace.SourceKindCustom,
			KeyID: "test-fixture", PublicKey: pubB64, Fingerprint: fp,
		}
		cachePath, err := marketplace.ImportVerifiedPackage(cacheRoot, validated, validator, trust)
		if err != nil {
			t.Fatalf("ImportVerifiedPackage(%s) error = %v", pluginID, err)
		}
		now := time.Now().UTC().Truncate(time.Second)
		manifestJSON, _ := json.Marshal(validated.Manifest)
		schemaJSON, _ := json.Marshal(validated.ConfigSchema)
		cleanupJSON, _ := json.Marshal(validated.Manifest.Cleanup)
		row := storage.PluginPackageRow{
			Digest: validated.Digest, PluginID: pluginID, Version: "1.0.0",
			SourceID: trust.SourceID, SourceKind: trust.SourceKind, SignatureKeyID: trust.KeyID,
			SignaturePublicKey: trust.PublicKey, SignatureFingerprint: trust.Fingerprint,
			CachePath: cachePath, ManifestJSON: string(manifestJSON), ConfigSchemaJSON: string(schemaJSON), VerifiedAt: now,
		}
		row.Identity = storage.PluginPackageIdentity(validated.Digest, trust.SourceID, trust.Fingerprint)
		pkgRow, artifacts, err := storage.ProjectPluginPackage(row, validated.Manifest)
		if err != nil {
			t.Fatal(err)
		}
		op := storage.PluginOperationRow{
			ID: "op-install-" + pluginID, PluginID: pluginID, Kind: "install", Status: "succeeded",
			TargetPackageDigest: validated.Digest, TargetPackageIdentity: pkgRow.Identity,
			TargetSignatureKeyID: trust.KeyID, TargetSignaturePublicKey: trust.PublicKey, TargetSignatureFingerprint: trust.Fingerprint,
			ActorID: "admin", AgentResultsJSON: `{}`, SourceID: trust.SourceID, SourceKind: trust.SourceKind, CreatedAt: now, CompletedAt: &now,
		}
		if err := storage.BindPluginOperationPackage(&op, pkgRow); err != nil {
			t.Fatal(err)
		}
		installed := storage.InstalledPluginRow{
			PluginID: pluginID, ActivePackageDigest: validated.Digest, ActivePackageIdentity: pkgRow.Identity,
			RuntimeKind: validated.Manifest.Runtime.Kind, RuntimeABI: validated.Manifest.Runtime.ABI, HostScope: validated.Manifest.Runtime.HostScope,
			ActiveSourceID: trust.SourceID, ActiveSourceKind: trust.SourceKind,
			ActiveSignatureKeyID: trust.KeyID, ActiveSignaturePublicKey: trust.PublicKey, ActiveSignatureFingerprint: trust.Fingerprint,
			DesiredLifecycle: "enabled", CurrentLifecycle: "enabled", CleanupPolicyJSON: string(cleanupJSON),
			LastOperationID: op.ID, StateVersion: 1, InstalledAt: now, UpdatedAt: now,
		}
		if err := store.InstallPlugin(t.Context(), storage.PluginInstallTransaction{
			Package: pkgRow, Artifacts: artifacts, Installed: installed, Operation: op,
			Audit: storage.AuditEventRow{
				ID: "audit-install-" + pluginID, ActorID: "admin", Action: "plugin.install",
				TargetKind: "plugin", TargetID: pluginID, Result: "success", MetadataJSON: `{}`, CreatedAt: now,
			},
		}); err != nil {
			t.Fatalf("InstallPlugin(%s) error = %v", pluginID, err)
		}
	}

	seedVerifiedPluginForSummaryTest("app-market", "custom-a")
	seedInstalledPluginForSummaryTest(t, store, listSummarySeedSpec{
		PluginID:   "app-direct",
		Name:       "直连仓库插件",
		Version:    "1.0.0",
		Digest:     strings.Repeat("2", 64),
		SourceID:   "direct-src",
		SourceKind: marketplace.SourceKindCustom,
	})
	seedVerifiedPluginForSummaryTest("app-stale-only", "stale-src")

	// 1. Healthy market source with newer version (1.2.0) and an older entry (1.1.0).
	upgradeDigest := strings.Repeat("9", 64)
	seedCustomMarketplaceSourceWithSnapshot(t, root, store, "custom-a", marketplace.SourceKindCustom, []plugins.MarketEntry{
		{ID: "app-market", Version: "1.1.0", PackageSHA256: strings.Repeat("8", 64), SignatureKeyID: "key-custom-a", Provenance: "custom"},
		{ID: "app-market", Version: "1.2.0", PackageSHA256: upgradeDigest, SignatureKeyID: "key-custom-a", Provenance: "custom"},
	}, nil)

	// 2. Direct plugin source with newer version (1.3.0).
	directDigest := strings.Repeat("d", 64)
	seedCustomMarketplaceSourceWithSnapshot(t, root, store, "direct-src", marketplace.SourceKindCustom, nil, &plugins.DirectPluginSnapshot{
		ID: "app-direct", Version: "1.3.0", PackageSHA256: directDigest, SignatureKeyID: "key-direct-src", Provenance: "custom",
	})

	// 3. Source with no snapshot yet -> must be silently skipped.
	seedCustomMarketplaceSourceWithSnapshot(t, root, store, "empty-src", marketplace.SourceKindCustom, nil, nil)

	// 4. Stale source: promote snapshot at rev 1 then bump source config revision to 2 so CurrentMarketplaceCatalog returns ErrMarketplaceCatalogStale.
	staleSource := seedCustomMarketplaceSourceWithSnapshot(t, root, store, "stale-src", marketplace.SourceKindCustom, []plugins.MarketEntry{
		{ID: "app-stale-only", Version: "9.9.9", PackageSHA256: strings.Repeat("e", 64), SignatureKeyID: "key-stale-src", Provenance: "custom"},
	}, nil)
	staleSource.RefName = "release"
	staleSource.ConfigRevision = 2
	if _, err := store.UpdateMarketplaceSource(t.Context(), staleSource, 1); err != nil {
		t.Fatalf("UpdateMarketplaceSource(stale-src) error = %v", err)
	}

	// 5. Deleting source with higher version -> must be silently skipped.
	seedCustomMarketplaceSourceWithSnapshot(t, root, store, "deleting-src", marketplace.SourceKindCustom, []plugins.MarketEntry{
		{ID: "app-stale-only", Version: "8.0.0", PackageSHA256: strings.Repeat("f", 64), SignatureKeyID: "key-deleting-src", Provenance: "custom"},
	}, nil)
	if _, err := store.DeleteMarketplaceSource(t.Context(), "deleting-src"); err != nil {
		t.Fatalf("DeleteMarketplaceSource(deleting-src) error = %v", err)
	}

	// 6. Another healthy custom source containing app-stale-only -> must NOT override stale active source!
	seedCustomMarketplaceSourceWithSnapshot(t, root, store, "custom-other", marketplace.SourceKindCustom, []plugins.MarketEntry{
		{ID: "app-stale-only", Version: "7.0.0", PackageSHA256: strings.Repeat("7", 64), SignatureKeyID: "key-custom-other", Provenance: "custom"},
	}, nil)

	sourcesBefore, err := store.ListMarketplaceSources(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	svc := NewPluginService(store, cacheRoot)
	admin := authz.Actor{ID: "admin", Permissions: []string{authz.PermissionSystemAdmin}}

	list, err := svc.ListForActor(t.Context(), admin)
	if err != nil {
		t.Fatalf("ListForActor() with stale/empty/deleting sources error = %v", err)
	}
	byID := make(map[string]PluginSummary, len(list))
	for _, item := range list {
		byID[item.PluginID] = item
	}

	marketUpdate := byID["app-market"].Summary.AvailableUpdate
	if marketUpdate == nil || marketUpdate.Version != "1.2.0" || marketUpdate.SourceID != "custom-a" || marketUpdate.SourceKind != marketplace.SourceKindCustom || marketUpdate.Digest != upgradeDigest {
		t.Fatalf("app-market available_update = %+v", marketUpdate)
	}
	directUpdate := byID["app-direct"].Summary.AvailableUpdate
	if directUpdate == nil || directUpdate.Version != "1.3.0" || directUpdate.SourceID != "direct-src" || directUpdate.Digest != directDigest {
		t.Fatalf("app-direct available_update = %+v", directUpdate)
	}
	if byID["app-stale-only"].Summary.AvailableUpdate != nil {
		t.Fatalf("app-stale-only should ignore stale/deleting sources, got %+v", byID["app-stale-only"].Summary.AvailableUpdate)
	}

	// DetailForActor must also include AvailableUpdate and keep Plugin.Summary nil.
	detail, err := svc.DetailForActor(t.Context(), "app-market", admin)
	if err != nil {
		t.Fatalf("DetailForActor(app-market) error = %v", err)
	}
	if detail.Plugin.Summary != nil {
		t.Fatalf("detail.Plugin.Summary must be nil, got %+v", detail.Plugin.Summary)
	}
	if detail.AvailableUpdate == nil || detail.AvailableUpdate.Version != "1.2.0" || detail.AvailableUpdate.SourceID != "custom-a" || detail.AvailableUpdate.Digest != upgradeDigest {
		t.Fatalf("detail.AvailableUpdate = %+v", detail.AvailableUpdate)
	}

	staleDetail, err := svc.DetailForActor(t.Context(), "app-stale-only", admin)
	if err != nil {
		t.Fatalf("DetailForActor(app-stale-only) error = %v", err)
	}
	if staleDetail.AvailableUpdate != nil {
		t.Fatalf("staleDetail.AvailableUpdate = %+v, want nil", staleDetail.AvailableUpdate)
	}

	// Verify pure read-only guarantee: no new sources (such as official) were written.
	sourcesAfter, err := store.ListMarketplaceSources(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(sourcesAfter) != len(sourcesBefore) {
		t.Fatalf("source count changed from %d to %d during read-only projection", len(sourcesBefore), len(sourcesAfter))
	}
}

func TestPluginCandidateIsUpgradeVersionSemantics(t *testing.T) {
	t.Parallel()
	digestA := strings.Repeat("a", 64)
	digestB := strings.Repeat("b", 64)

	cases := []struct {
		name      string
		summary   PluginSummary
		candidate marketplaceUpdateCandidate
		want      bool
	}{
		{
			name:      "semver strictly higher",
			summary:   PluginSummary{PluginID: "p", ActiveVersion: "1.0.0", ActivePackageDigest: digestA, ActiveSourceID: "official"},
			candidate: marketplaceUpdateCandidate{Version: "1.2.0", SourceID: "official", SourceKind: marketplace.SourceKindOfficial, Digest: digestB},
			want:      true,
		},
		{
			name:      "semver multi-digit minor higher",
			summary:   PluginSummary{PluginID: "p", ActiveVersion: "1.9.0", ActivePackageDigest: digestA, ActiveSourceID: "official"},
			candidate: marketplaceUpdateCandidate{Version: "1.10.0", SourceID: "official", SourceKind: marketplace.SourceKindOfficial, Digest: digestB},
			want:      true,
		},
		{
			name:      "prerelease to stable is upgrade",
			summary:   PluginSummary{PluginID: "p", ActiveVersion: "1.0.0-rc.1", ActivePackageDigest: digestA, ActiveSourceID: "official"},
			candidate: marketplaceUpdateCandidate{Version: "1.0.0", SourceID: "official", SourceKind: marketplace.SourceKindOfficial, Digest: digestB},
			want:      true,
		},
		{
			name:      "lower market version is not downgrade",
			summary:   PluginSummary{PluginID: "p", ActiveVersion: "2.0.0", ActivePackageDigest: digestA, ActiveSourceID: "official"},
			candidate: marketplaceUpdateCandidate{Version: "1.9.9", SourceID: "official", SourceKind: marketplace.SourceKindOfficial, Digest: digestB},
			want:      false,
		},
		{
			name:      "equal version and digest is not upgrade",
			summary:   PluginSummary{PluginID: "p", ActiveVersion: "1.0.0", ActivePackageDigest: digestA, ActiveSourceID: "official"},
			candidate: marketplaceUpdateCandidate{Version: "1.0.0", SourceID: "official", SourceKind: marketplace.SourceKindOfficial, Digest: digestA},
			want:      false,
		},
		{
			name:      "equal version different digest same source is upgrade",
			summary:   PluginSummary{PluginID: "p", ActiveVersion: "1.0.0", ActivePackageDigest: digestA, ActiveSourceID: "custom-a"},
			candidate: marketplaceUpdateCandidate{Version: "1.0.0", SourceID: "custom-a", SourceKind: marketplace.SourceKindCustom, Digest: digestB},
			want:      true,
		},
		{
			name:      "equal version different digest different source is not upgrade",
			summary:   PluginSummary{PluginID: "p", ActiveVersion: "1.0.0", ActivePackageDigest: digestA, ActiveSourceID: "official"},
			candidate: marketplaceUpdateCandidate{Version: "1.0.0", SourceID: "custom-a", SourceKind: marketplace.SourceKindCustom, Digest: digestB},
			want:      false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := pluginCandidateIsUpgrade(tc.summary, tc.candidate); got != tc.want {
				t.Fatalf("pluginCandidateIsUpgrade() = %v, want %v", got, tc.want)
			}
		})
	}

	// Source matching priority: active source match stops fallback even if another custom source has a higher version.
	stateActiveOfficial := cachedMarketplaceState{
		knownSourceIDs: map[string]struct{}{"custom-b": {}, "official": {}},
		hasOfficial:    true,
		catalogs: []cachedMarketplaceCatalog{
			{
				source: marketplace.Source{ID: "custom-b", Kind: marketplace.SourceKindCustom},
				entriesByPlugin: map[string][]marketplaceUpdateCandidate{
					"p": {{Version: "3.0.0", SourceID: "custom-b", SourceKind: marketplace.SourceKindCustom, Digest: digestB}},
				},
			},
			{
				source: marketplace.Source{ID: "official", Kind: marketplace.SourceKindOfficial},
				entriesByPlugin: map[string][]marketplaceUpdateCandidate{
					"p": {{Version: "1.0.0", SourceID: "official", SourceKind: marketplace.SourceKindOfficial, Digest: digestA}},
				},
			},
		},
	}
	if update := resolvePluginAvailableUpdateFromCatalogs(PluginSummary{
		PluginID: "p", ActiveVersion: "1.0.0", ActivePackageDigest: digestA, ActiveSourceID: "official", ActiveSourceKind: marketplace.SourceKindOfficial,
	}, stateActiveOfficial); update != nil {
		t.Fatalf("expected active source match to suppress cross-source update, got %+v", update)
	}

	// Official source exists in DB but currently has no fresh snapshot -> must NOT fall back to untrusted custom source.
	stateStaleOfficial := cachedMarketplaceState{
		knownSourceIDs: map[string]struct{}{"custom-b": {}, "official": {}},
		hasOfficial:    true,
		catalogs: []cachedMarketplaceCatalog{
			{
				source: marketplace.Source{ID: "custom-b", Kind: marketplace.SourceKindCustom},
				entriesByPlugin: map[string][]marketplaceUpdateCandidate{
					"p": {{Version: "3.0.0", SourceID: "custom-b", SourceKind: marketplace.SourceKindCustom, Digest: digestB}},
				},
			},
		},
	}
	if update := resolvePluginAvailableUpdateFromCatalogs(PluginSummary{
		PluginID: "p", ActiveVersion: "1.0.0", ActivePackageDigest: digestA, ActiveSourceID: "official", ActiveSourceKind: marketplace.SourceKindOfficial,
	}, stateStaleOfficial); update != nil {
		t.Fatalf("expected stale/empty official source to suppress untrusted custom fallback, got %+v", update)
	}

	// When ActiveSourceID is empty, prefer official source over custom source even if custom sorts alphabetically first.
	stateOfficialNewer := cachedMarketplaceState{
		knownSourceIDs: map[string]struct{}{"custom-b": {}, "official": {}},
		hasOfficial:    true,
		catalogs: []cachedMarketplaceCatalog{
			{
				source: marketplace.Source{ID: "custom-b", Kind: marketplace.SourceKindCustom},
				entriesByPlugin: map[string][]marketplaceUpdateCandidate{
					"p": {{Version: "3.0.0", SourceID: "custom-b", SourceKind: marketplace.SourceKindCustom, Digest: digestB}},
				},
			},
			{
				source: marketplace.Source{ID: "official", Kind: marketplace.SourceKindOfficial},
				entriesByPlugin: map[string][]marketplaceUpdateCandidate{
					"p": {{Version: "1.5.0", SourceID: "official", SourceKind: marketplace.SourceKindOfficial, Digest: digestB}},
				},
			},
		},
	}
	update := resolvePluginAvailableUpdateFromCatalogs(PluginSummary{
		PluginID: "p", ActiveVersion: "1.0.0", ActivePackageDigest: digestA,
	}, stateOfficialNewer)
	if update == nil || update.SourceID != "official" || update.Version != "1.5.0" {
		t.Fatalf("expected official source priority, got %+v", update)
	}

	// Fallback across multiple custom catalogs must evaluate candidates across all remaining catalogs rather than stopping at alphabetical first.
	stateMultiCustom := cachedMarketplaceState{
		knownSourceIDs: map[string]struct{}{"custom-a": {}, "custom-b": {}},
		catalogs: []cachedMarketplaceCatalog{
			{
				source: marketplace.Source{ID: "custom-a", Kind: marketplace.SourceKindCustom},
				entriesByPlugin: map[string][]marketplaceUpdateCandidate{
					"p": {{Version: "1.0.0", SourceID: "custom-a", SourceKind: marketplace.SourceKindCustom, Digest: digestA}},
				},
			},
			{
				source: marketplace.Source{ID: "custom-b", Kind: marketplace.SourceKindCustom},
				entriesByPlugin: map[string][]marketplaceUpdateCandidate{
					"p": {{Version: "2.0.0", SourceID: "custom-b", SourceKind: marketplace.SourceKindCustom, Digest: digestB}},
				},
			},
		},
	}
	multiUpdate := resolvePluginAvailableUpdateFromCatalogs(PluginSummary{
		PluginID: "p", ActiveVersion: "1.0.0", ActivePackageDigest: digestA,
	}, stateMultiCustom)
	if multiUpdate == nil || multiUpdate.SourceID != "custom-b" || multiUpdate.Version != "2.0.0" {
		t.Fatalf("expected multi-custom fallback to select highest version across catalogs, got %+v", multiUpdate)
	}
}

func TestPluginListCountsVisibleTargetFailuresOnce(t *testing.T) {
	t.Parallel()
	statuses := []PluginAgentStatus{
		{InstanceID: "video", AgentID: "edge-a", Available: true, RuntimeState: "activation_failed"},
		{InstanceID: "other", AgentID: "edge-a", Available: true, RuntimeState: "failed"},
		{InstanceID: "video", AgentID: "edge-b", Available: true, RuntimeState: "prepare_failed"},
		{InstanceID: "video", AgentID: "edge-c", Available: true, RuntimeState: "activation_failed"},
		{InstanceID: "video", AgentID: "edge-d", Available: true, RuntimeState: "active", OperationStatus: "failed"},
		{InstanceID: "video", AgentID: "edge-e", Available: true, TargetScope: "pending", RuntimeState: "active"},
		{InstanceID: "video", AgentID: "edge-e", Available: true, TargetScope: "active", RuntimeState: "failed"},
		{InstanceID: "video", AgentID: "edge-f", Available: true, TargetScope: "active", RuntimeState: "failed"},
		{InstanceID: "video", AgentID: "edge-f", Available: true, TargetScope: "pending", RuntimeState: "active"},
		{InstanceID: "video", AgentID: "edge-g", Available: true, RuntimeState: "active"},
		{InstanceID: "other", AgentID: "edge-g", Available: false},
		{InstanceID: "video", AgentID: "edge-h", Available: true, CurrentState: "active", LastApplyStatus: "failed"},
	}
	// A shared operation failure does not override edge-d's individual runtime.
	// Only a, b, c, g and h have failures in the current node view.
	targets, abnormal, ready := summarizePluginAgentCounts(statuses)
	if targets != 8 || abnormal != 5 || ready != 3 {
		t.Fatalf("visible target counts = (%d, %d, %d), want (8, 5, 3)", targets, abnormal, ready)
	}
}

func TestPluginAgentStatusAbnormalPrefersRuntimeStateOverSharedInstanceState(t *testing.T) {
	t.Parallel()
	// Degraded shared instance with one healthy agent (runtime_state=active) and one failed agent (runtime_state=failed).
	targets, abnormal, _ := summarizePluginAgentCounts([]PluginAgentStatus{
		{InstanceID: "inst-1", AgentID: "edge-a", Available: true, CurrentState: "degraded", RuntimeState: "active"},
		{InstanceID: "inst-1", AgentID: "edge-b", Available: true, CurrentState: "degraded", RuntimeState: "failed"},
	})
	if targets != 2 || abnormal != 1 {
		t.Fatalf("degraded multi-agent counts = (targets=%d, abnormal=%d), want (2, 1)", targets, abnormal)
	}

	// Fallback to CurrentState when RuntimeState is empty.
	targets, abnormal, _ = summarizePluginAgentCounts([]PluginAgentStatus{
		{InstanceID: "inst-2", AgentID: "edge-a", Available: true, CurrentState: "degraded", RuntimeState: ""},
		{InstanceID: "inst-2", AgentID: "edge-b", Available: true, CurrentState: "active", RuntimeState: ""},
	})
	if targets != 2 || abnormal != 1 {
		t.Fatalf("empty runtime_state fallback counts = (targets=%d, abnormal=%d), want (2, 1)", targets, abnormal)
	}

	// Unavailable agent is always abnormal regardless of RuntimeState/CurrentState.
	targets, abnormal, _ = summarizePluginAgentCounts([]PluginAgentStatus{
		{InstanceID: "inst-3", AgentID: "edge-offline", Available: false, CurrentState: "active", RuntimeState: "active"},
	})
	if targets != 1 || abnormal != 1 {
		t.Fatalf("unavailable agent counts = (targets=%d, abnormal=%d), want (1, 1)", targets, abnormal)
	}
}

func TestPluginListReadyRequiresEveryVisibleInstance(t *testing.T) {
	t.Parallel()
	statuses := []PluginAgentStatus{
		{InstanceID: "a", AgentID: "ready", Available: true, RuntimeState: " Ready ", CurrentState: "failed", CurrentRevision: 3, TargetRevision: 3},
		{InstanceID: "b", AgentID: "ready", Available: true, CurrentState: "APPLIED", CurrentRevision: 3, DesiredRevision: 3},
		{InstanceID: "a", AgentID: "active", Available: true, CurrentState: "active"},
		{InstanceID: "a", AgentID: "outdated", Available: true, RuntimeState: "active", CurrentRevision: 1, TargetRevision: 2},
		{InstanceID: "a", AgentID: "behind", Available: true, RuntimeState: "applied", DesiredRevision: 2, CurrentRevision: 1, TargetRevision: 1},
		{InstanceID: "a", AgentID: "pending", Available: true, RuntimeState: "ready"},
		{InstanceID: "a", AgentID: "pending", Available: true, TargetScope: "pending", RuntimeState: "applying"},
		{InstanceID: "a", AgentID: "partial", Available: true, RuntimeState: "active"},
		{InstanceID: "b", AgentID: "partial", Available: true, RuntimeState: "starting"},
		{InstanceID: "a", AgentID: "unreported", Available: true},
		{InstanceID: "a", AgentID: "offline", Available: false, RuntimeState: "ready"},
		{InstanceID: "a", AgentID: "failed", Available: true, CurrentState: "active", LastApplyStatus: "error"},
		{InstanceID: "a", AgentID: " ", Available: true, RuntimeState: "ready"},
	}
	targets, abnormal, ready := summarizePluginAgentCounts(statuses)
	if targets != 9 || abnormal != 2 || ready != 2 {
		t.Fatalf("targets=%d abnormal=%d ready=%d, want 9,2,2", targets, abnormal, ready)
	}
	_, _, ready = summarizePluginAgentCounts(statuses[3:7])
	wire, err := json.Marshal(PluginListSummary{ReadyAgentCount: &ready})
	if err != nil || !strings.Contains(string(wire), `"ready_agent_count":0`) {
		t.Fatalf("confirmed zero ready agents must be explicit: %s %v", wire, err)
	}
	wire, err = json.Marshal(PluginListSummary{})
	if err != nil || strings.Contains(string(wire), "ready_agent_count") {
		t.Fatalf("unknown ready count must be omitted: %s %v", wire, err)
	}
}

var testELFArtifactCache struct {
	once sync.Once
	data []byte
	err  error
}

func readTestELFArtifact(t *testing.T) ([]byte, error) {
	t.Helper()
	testELFArtifactCache.once.Do(func() {
		candidates := []string{"/bin/true", "/usr/bin/true"}
		if runtime.GOOS == "windows" {
			candidates = []string{filepath.Join(os.Getenv("SystemRoot"), "System32", "where.exe")}
		}
		for _, candidate := range candidates {
			if data, err := os.ReadFile(candidate); err == nil && len(data) > 0 {
				testELFArtifactCache.data = data
				return
			}
		}
		exe, err := os.Executable()
		if err != nil {
			testELFArtifactCache.err = err
			return
		}
		testELFArtifactCache.data, testELFArtifactCache.err = os.ReadFile(exe)
	})
	return testELFArtifactCache.data, testELFArtifactCache.err
}
