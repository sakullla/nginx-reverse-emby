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
