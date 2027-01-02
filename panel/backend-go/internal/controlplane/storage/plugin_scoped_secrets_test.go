//go:build !fast && !integration

package storage

import "testing"

func TestScopedSecretSuccessorAfterAgentDrain(t *testing.T) {
	store, err := newStorageTestSQLiteStore(t, t.TempDir(), "local", false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	ctx := t.Context()
	status := PluginAgentRuntimeStatusRow{
		PluginID: "plugin", InstanceID: "instance", AgentID: "agent", OperationID: "install",
		GenerationID: "provider", Revision: 7, TargetVersion: 3, ConfigVersion: 3,
		PackageDigest: "package", ArtifactDigest: "artifact", AuthoritySlot: "active", State: "active",
	}
	for _, row := range []any{
		&InstalledPluginRow{PluginID: "plugin", ActivePackageDigest: "package", DesiredLifecycle: "enabled"},
		&PluginInstanceRow{PluginID: "plugin", ID: "instance", TargetJSON: `["agent"]`, ConfigVersion: 3, DesiredEnabled: true},
		&status,
		&PluginScopedSecretOperationRow{ID: "fence", Action: "revoke", State: "completed"},
		&PluginScopedSecretDeliveryRow{ID: "delivery", PluginID: "plugin", InstanceID: "instance", AgentID: "agent",
			GenerationID: "runtime", ProviderGenerationID: "provider", Revision: 7, FenceID: "fence", Acknowledged: true},
	} {
		if err := store.db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	check := func(filter string, want bool) {
		t.Helper()
		ids, err := store.ScopedSecretSuccessorInstances(ctx, filter)
		if err != nil || len(ids) > 1 || (len(ids) == 1) != want || (len(ids) == 1 && ids[0] != "instance") {
			t.Fatalf("successor instances(%q) = %v, %v, want recovery %v", filter, ids, err, want)
		}
	}
	check("instance", true)
	// The agent can report the drain before the deferred successor check.
	_, _, err = store.RecordPluginAgentRuntimeReport(ctx, PluginGenerationReport{
		OperationID: status.OperationID, AgentID: status.AgentID, InstanceID: status.InstanceID,
		PluginID: status.PluginID, GenerationID: status.GenerationID, Revision: status.Revision,
		PackageDigest: status.PackageDigest, ArtifactDigest: status.ArtifactDigest, Sequence: 1, State: "drained",
	})
	if err != nil {
		t.Fatal(err)
	}
	check("instance", true)
	check("", true)
	if err := store.db.Model(&PluginInstanceRow{}).Where("id = ?", "instance").Update("config_version", 4).Error; err != nil {
		t.Fatal(err)
	}
	check("", false)
}
