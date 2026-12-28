//go:build !integration

package service

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func TestAgentVersionLockRoundTrip(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite version lock lifecycle")
	}
	root := t.TempDir()
	store, err := newServiceSQLiteStore(t, root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if store != nil {
			_ = store.Close()
		}
	})
	cfg := config.Config{LocalAgentID: "local", PublicAgentAssetsDir: root}
	path := filepath.Join(root, "nre-agent-linux-amd64")
	if err := os.WriteFile(path, []byte("panel version A"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx := WithSystemMutationPrincipal(t.Context(), "system:test-agent-version-lock")
	const agentID = "version-fixture"
	const token = "fixture"
	sha := strings.Repeat("ca", 32)
	row := storage.AgentRow{ID: agentID, Name: agentID, AgentToken: token, Version: "1", RuntimePackageVersion: "1", RuntimePackageSHA256: sha, Platform: "linux-amd64", CapabilitiesJSON: `["service_snapshot_v2","package_manifest_v1"]`, LastApplyStatus: "success"}
	if err := store.SaveAgent(ctx, row); err != nil {
		t.Fatal(err)
	}
	svc := NewAgentService(cfg, store)
	change := func(from, to string) (AgentSummary, error) {
		return svc.Update(ctx, agentID, UpdateAgentRequest{DesiredVersion: &to, ExpectedDesiredVersion: &from})
	}
	locked := "sha256:" + sha
	for _, value := range []string{"sha256:", "sha256:" + strings.Repeat("z", 64), "sha256:" + strings.Repeat("b", 64)} {
		if _, err := change("", value); !errors.Is(err, ErrInvalidArgument) {
			t.Fatalf("invalid lock %q accepted: %v", value, err)
		}
	}
	saved, err := change("", locked)
	if err != nil {
		t.Fatal(err)
	}
	if !saved.VersionLockSupported || saved.DesiredVersion != locked || saved.PackageSyncStatus != "aligned" || saved.DesiredPackageSHA256 != sha {
		t.Fatalf("lock not saved: %q %q", saved.DesiredVersion, saved.PackageSyncStatus)
	}
	if _, err := change("", ""); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("stale editor cleared a newer lock: %v", err)
	}
	late := row
	late.TagsJSON = `["west"]`
	late.LastSeenAt = "2026-12-27T01:02:03Z"
	if err := store.SaveRemoteAgentHeartbeat(ctx, row, late); err != nil {
		t.Fatal(err)
	}
	if got, found, err := store.GetAgent(ctx, agentID); err != nil || !found || got.DesiredVersion != locked || got.DesiredRevision != saved.DesiredRevision || got.TagsJSON != late.TagsJSON {
		t.Fatalf("delayed metadata heartbeat overwrote the lock: %v", err)
	}
	stale := row
	stale.AgentToken = "revoked-fixture"
	if err := store.SaveRemoteAgentHeartbeat(ctx, stale, stale); !errors.Is(err, storage.ErrAgentControlTokenChanged) {
		t.Fatalf("stale token: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = storage.NewStore(storage.StoreConfig{Driver: "sqlite", DSN: serviceSQLiteTestDSN(root), DataRoot: root, LocalAgentID: "local", TrafficStatsEnabled: true, SkipBootstrapSchema: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("panel upgrade version B"), 0600); err != nil {
		t.Fatal(err)
	}
	svc = NewAgentService(cfg, store)
	heartbeat := func() HeartbeatReply {
		reply, err := svc.Heartbeat(ctx, HeartbeatRequest{AgentID: agentID, Platform: row.Platform, LastApplyStatus: "success", RuntimePackage: RuntimePackageInfo{SHA256: sha}}, token)
		if err != nil {
			t.Fatal(err)
		}
		return reply
	}
	if reply := heartbeat(); reply.VersionPackageMeta != nil || reply.VersionPackage != "" || reply.DesiredVersion != locked || reply.SnapshotDigest == "" {
		t.Fatalf("lock or configuration lost on restart: desired=%q url=%q config=%q", reply.DesiredVersion, reply.VersionPackage, reply.SnapshotDigest)
	}
	name := "Renamed"
	renamed, err := svc.Update(ctx, agentID, UpdateAgentRequest{Name: &name})
	if err != nil || renamed.DesiredVersion != locked {
		t.Fatalf("metadata edit changed lock: %v", err)
	}
	released, err := change(locked, "")
	if err != nil {
		t.Fatal(err)
	}
	if released.DesiredVersion != "" || released.PackageSyncStatus != "pending" || released.DesiredPackageSHA256 == sha {
		t.Fatal("did not resume following the panel")
	}
	if reply := heartbeat(); reply.VersionPackageMeta == nil || reply.VersionSHA256 != released.DesiredPackageSHA256 || reply.DesiredVersion != "" {
		t.Fatal("unlock did not deliver the panel binary")
	}
}

func TestAgentVersionEditPreservesConcurrentChanges(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite concurrent node edits")
	}
	store, err := newServiceSQLiteStore(t, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	ctx := t.Context()
	original := storage.AgentRow{ID: "edge", AgentToken: "fixture", Name: "Old", RuntimePackageSHA256: strings.Repeat("a", 64)}
	if err := store.SaveAgent(ctx, original); err != nil {
		t.Fatal(err)
	}
	changed := original
	changed.RuntimePackageSHA256 = strings.Repeat("b", 64)
	changed.LastReportedStatsJSON = `{"packets":42}`
	if err := store.SaveRemoteAgentHeartbeat(ctx, original, changed); err != nil {
		t.Fatal(err)
	}
	lock := original
	lock.DesiredVersion = "sha256:" + original.RuntimePackageSHA256
	lock.DesiredRevision = 3
	if err := saveAgentSettings(ctx, store, original, &lock); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("locked a replaced package: %v", err)
	}
	lock.DesiredVersion = "sha256:" + changed.RuntimePackageSHA256
	if err := saveAgentSettings(ctx, store, changed, &lock); err != nil {
		t.Fatal(err)
	}
	stale := original
	stale.Name = "New"
	if err := saveAgentSettings(ctx, store, original, &stale); err != nil {
		t.Fatal(err)
	}
	if stale.Name != "New" || stale.DesiredRevision != 3 || stale.DesiredVersion != lock.DesiredVersion ||
		stale.RuntimePackageSHA256 != changed.RuntimePackageSHA256 || stale.LastReportedStatsJSON != changed.LastReportedStatsJSON {
		t.Fatal("stale rename clobbered a lock or heartbeat")
	}
	conflict := changed
	conflict.DesiredVersion = "v2"
	if err := saveAgentSettings(ctx, store, changed, &conflict); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("stale policy overwrote a concurrent lock: %v", err)
	}
}

func TestAgentVersionLockNeverFallsBackToBundledPackage(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "nre-agent-linux-amd64"), []byte("new panel binary"), 0600); err != nil {
		t.Fatal(err)
	}
	running := strings.Repeat("a", 64)
	for _, tc := range []struct {
		name, desired, status, wantSHA string
		pkg                            *storage.VersionPackage
	}{
		{"missing named version", "v2", "unavailable", "", nil},
		{"invalid target", "v2", "unavailable", "", &storage.VersionPackage{Platform: "linux-amd64", URL: "/file"}},
		{"short digest", "v2", "unavailable", "", &storage.VersionPackage{Platform: "linux-amd64", URL: "/file", SHA256: "1234"}},
		{"non-hex digest", "v2", "unavailable", "", &storage.VersionPackage{Platform: "linux-amd64", URL: "/file", SHA256: strings.Repeat("x", 64)}},
		{"wrong platform", "v2", "unavailable", "", &storage.VersionPackage{Platform: "linux-arm64", URL: "/file", SHA256: running}},
		{"locked running digest", "sha256:" + running, "aligned", running, nil},
		{"manual replacement", "sha256:" + strings.Repeat("b", 64), "unavailable", strings.Repeat("b", 64), nil},
		{"policy cannot replace lock", "sha256:" + running, "aligned", running, &storage.VersionPackage{Platform: "linux-amd64", URL: "/file", SHA256: strings.Repeat("c", 64)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := gatedHeartbeatStore()
			store.row.DesiredVersion = tc.desired
			store.row.RuntimePackageSHA256 = running
			store.snapshot.DesiredVersion = tc.desired
			store.snapshot.VersionPackage = tc.pkg
			svc := NewAgentService(config.Config{PublicAgentAssetsDir: dir}, store)
			summary := svc.projectAgentSummary(store.row, tc.pkg, nil, 0, 0)
			if summary.PackageSyncStatus != tc.status || summary.DesiredPackageSHA256 != tc.wantSHA {
				t.Errorf("summary status %q, target %q", summary.PackageSyncStatus, summary.DesiredPackageSHA256)
			}
			changes, cancel := svc.SubscribeMonitorUpdates(t.Context())
			defer cancel()
			reply, err := svc.Heartbeat(t.Context(), HeartbeatRequest{AgentID: store.row.ID, Platform: store.row.Platform, CurrentRevision: 116, RuntimePackage: RuntimePackageInfo{SHA256: running}}, store.row.AgentToken)
			if err != nil {
				t.Fatal(err)
			}
			if reply.DesiredVersion != tc.desired || reply.VersionPackage != "" || reply.VersionSHA256 != "" || reply.VersionPackageMeta != nil {
				t.Errorf("unexpected target %q, package %q", reply.DesiredVersion, reply.VersionPackage)
			}
			select {
			case event := <-changes:
				if event.Agent.PackageSyncStatus != tc.status || event.Agent.DesiredPackageSHA256 != tc.wantSHA {
					t.Errorf("monitor status %q, target %q", event.Agent.PackageSyncStatus, event.Agent.DesiredPackageSHA256)
				}
			default:
				t.Fatal("no monitor event")
			}
		})
	}
}

func TestStagingHeartbeatCannotReplaceRunningVersion(t *testing.T) {
	old := storage.AgentRow{Version: "1.2.3", RuntimePackageVersion: "1.2.3", RuntimePackageSHA256: strings.Repeat("a", 64)}
	for _, sha := range []string{"", old.RuntimePackageSHA256, strings.Repeat("b", 64)} {
		row := old
		row.Version = "staged"
		applyHeartbeatRuntimePackage(&row, old, HeartbeatRequest{RuntimePackage: RuntimePackageInfo{Version: "staged", Staging: true, SHA256: sha}})
		if row.Version != old.Version || row.RuntimePackageVersion != old.RuntimePackageVersion || row.RuntimePackageSHA256 != old.RuntimePackageSHA256 {
			t.Fatal("staged package replaced the running identity")
		}
	}
	empty := storage.AgentRow{}
	applyHeartbeatRuntimePackage(&empty, storage.AgentRow{}, HeartbeatRequest{RuntimePackage: RuntimePackageInfo{Version: "staged", Staging: true, SHA256: old.RuntimePackageSHA256}})
	if empty.RuntimePackageSHA256 != "" || empty.RuntimePackageVersion != "" {
		t.Fatal("staged package became the first running identity")
	}
}
