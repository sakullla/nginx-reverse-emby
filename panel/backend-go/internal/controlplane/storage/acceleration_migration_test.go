//go:build !fast && !integration

package storage

import "testing"

func TestExistingAccelerationSettingsDefaultOffOnUpgrade(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite schema migration runs in the full tier")
	}
	store := newStorageMigrationTestStore(t, "local")
	ctx := t.Context()
	if err := store.InsertLegacyRuleRows(ctx, []HTTPRuleRow{{ID: 17, AgentID: "local", Enabled: true}}, nil); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveRelayListeners(ctx, "local", []RelayListenerRow{{ID: 18, Enabled: true}}); err != nil {
		t.Fatal(err)
	}
	// Represent a populated database from before either switch existed.
	for _, sql := range []string{
		"ALTER TABLE rules DROP COLUMN rillight_acceleration",
		"ALTER TABLE relay_listeners DROP COLUMN relay_acceleration",
	} {
		if err := store.db.Exec(sql).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := BootstrapSchema(ctx, store.db, SchemaOptionsForDriver("sqlite", true)); err != nil {
		t.Fatal(err)
	}
	// The pre-service-center rules table keeps its column upgrade so the
	// migration can read it.
	rules, _, err := store.ListLegacyRuleRows(ctx)
	if err != nil || len(rules) != 1 || rules[0].ID != 17 || rules[0].RillightAcceleration {
		t.Fatalf("upgraded HTTP rules %v, error %v", rules, err)
	}
	listeners, err := store.ListRelayListeners(ctx, "local")
	if err != nil || len(listeners) != 1 || listeners[0].ID != 18 || listeners[0].RelayAcceleration {
		t.Fatalf("upgraded relay listeners %v, error %v", listeners, err)
	}
}
