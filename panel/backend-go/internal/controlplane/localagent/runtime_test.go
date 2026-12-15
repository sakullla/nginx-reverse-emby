package localagent

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	goagentembedded "github.com/sakullla/nginx-reverse-emby/go-agent/embedded"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	sdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

func TestEmbeddedConfigProjectsLocalCapabilityAuditExactly(t *testing.T) {
	cfg := config.Default()
	cfg.LocalAgentPluginCapabilityAudit.Enabled = true
	cfg.LocalAgentPluginCapabilityAudit.QueueSize = 17
	cfg.LocalAgentPluginCapabilityAudit.BatchSize = 3
	cfg.LocalAgentPluginCapabilityAudit.FlushInterval = 75 * time.Millisecond
	cfg.LocalAgentPluginCapabilityAudit.Retention = 9 * time.Hour
	cfg.LocalAgentPluginCapabilityAudit.MaxBytes = 3 << 20
	cfg.LocalAgentPluginCapabilityAudit.MinFreeBytes = 5 << 20
	cfg.LocalAgentPluginCapabilityAudit.CloseTimeout = 900 * time.Millisecond
	if got := embeddedConfig(cfg).CapabilityAudit; got != cfg.LocalAgentPluginCapabilityAudit {
		t.Fatalf("embedded capability audit = %+v want=%+v", got, cfg.LocalAgentPluginCapabilityAudit)
	}
}

func TestEmbeddedConfigProjectsHTTPTransportOptionsExactly(t *testing.T) {
	cfg := config.Default()
	cfg.LocalAgentHTTPTransport.MaxConnsPerHost = 8
	cfg.LocalAgentHTTPTransport.DisableHTTP2 = true

	got := embeddedConfig(cfg).HTTPTransport
	if got.MaxConnsPerHost != 8 || !got.DisableHTTP2 {
		t.Fatalf("embedded HTTP transport = %+v", got)
	}
}

func TestEmbeddedPolicyRefProjectsCompositionMetadata(t *testing.T) {
	mode := sdk.PolicyModeObserve
	want := &storage.PolicyRef{
		ID:             "effective-policy",
		Overlay:        json.RawMessage(`{"schema":"nre.policy-overlay/v1","stages":[]}`),
		OverlayFormat:  sdk.PolicyOverlayFormatEnvelopeV1,
		LegacyPolicyID: "legacy-owner",
		StageModes: []storage.PolicyModeBinding{{
			Stage:    sdk.PolicyStageIdentity{Kind: sdk.PolicyOverlayStageIP, PolicyID: "ip-policy"},
			Snapshot: sdk.PolicySettingsSnapshot{Version: sdk.PolicySettingsVersion{Revision: 2, InstanceVersion: 3}, Settings: sdk.PolicyModeSettings{Handling: sdk.PolicyModeHandlingRaw, DefaultMode: &mode}},
		}},
	}
	got := toEmbeddedPolicyRef(want)
	encodedWant, _ := json.Marshal(want)
	encodedGot, _ := json.Marshal(got)
	var wantValue, gotValue any
	_ = json.Unmarshal(encodedWant, &wantValue)
	_ = json.Unmarshal(encodedGot, &gotValue)
	if !reflect.DeepEqual(gotValue, wantValue) {
		t.Fatalf("embedded policy ref lost composition metadata: got=%s want=%s", encodedGot, encodedWant)
	}
	want.Overlay[0] = '['
	if got.Overlay[0] != '{' {
		t.Fatal("embedded policy overlay aliases storage snapshot")
	}
}

func TestEmbeddedSnapshotProjectsAccelerationOptions(t *testing.T) {
	snapshot := Snapshot{
		Rules:          []storage.HTTPRule{{}, {RillightAcceleration: true}},
		RelayListeners: []storage.RelayListener{{RelayAcceleration: true}, {}},
	}
	got := toEmbeddedSnapshot(snapshot)
	if got.Rules[0].RillightAcceleration || !got.Rules[1].RillightAcceleration ||
		!got.RelayListeners[0].RelayAcceleration || got.RelayListeners[1].RelayAcceleration {
		t.Fatalf("embedded acceleration flags: rules=%+v listeners=%+v", got.Rules, got.RelayListeners)
	}
}

type failingPolicyEventStore struct {
	SnapshotStore
	err error
}

func (s failingPolicyEventStore) RecordPluginPolicyEvents(context.Context, string, []storage.PluginPolicyEventReport) (int, error) {
	return 0, s.err
}

func TestLocalAgentSyncSourcePersistsAndAcknowledgesPolicyEvents(t *testing.T) {
	store, err := storage.NewSQLiteStore(t.TempDir(), "local")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })

	eventTime := time.Date(2026, 12, 15, 13, 0, 0, 0, time.UTC)
	acked := 0
	embeddedReq := goagentembedded.SyncRequest{
		CurrentRevision: 1,
		PolicyEvents: []goagentembedded.PluginPolicyEventReport{{
			EventID:       "local-evt-1",
			PluginID:      "waf",
			InstanceID:    "waf-local",
			GenerationID:  "gen-local-1",
			EntryID:       "http:1",
			Site:          "local.example.com",
			Path:          "/api/secret?token=xyz",
			SourceAddress: "198.51.100.77",
			Code:          "waf.rule_match",
			Action:        "deny",
			Disposition:   "deny",
			RuleIndex:     4,
			CreatedAt:     eventTime,
		}},
		PolicyEventsAcknowledged: func() error {
			acked++
			return nil
		},
	}

	// Failure to persist policy events must NOT acknowledge them.
	failAdapter := syncSourceAdapter{source: NewSyncSource(failingPolicyEventStore{SnapshotStore: store, err: errors.New("sqlite busy")}, "local")}
	if _, err := failAdapter.Sync(t.Context(), embeddedReq); err == nil {
		t.Fatal("expected sync failure when policy event persistence fails")
	}
	if acked != 0 {
		t.Fatalf("failed local sync acknowledged %d times, want 0", acked)
	}

	// Successful local sync persists into plugin_policy_events and invokes acknowledgement.
	okAdapter := syncSourceAdapter{source: NewSyncSource(store, "local")}
	if _, err := okAdapter.Sync(t.Context(), embeddedReq); err != nil {
		t.Fatalf("okAdapter.Sync() error = %v", err)
	}
	if acked != 1 {
		t.Fatalf("successful local sync acknowledged %d times, want 1", acked)
	}

	page, err := store.ListPluginPolicyEvents(t.Context(), storage.PluginPolicyEventQuery{
		PluginID: "waf",
		AgentID:  "local",
	})
	if err != nil {
		t.Fatalf("ListPluginPolicyEvents() error = %v", err)
	}
	if len(page.Rows) != 1 {
		t.Fatalf("persisted local policy events = %+v", page.Rows)
	}
	row := page.Rows[0]
	if row.EventID != "local-evt-1" || row.AgentID != "local" || row.Path != "/api/secret" || row.Site != "local.example.com" || row.RuleID != "4" || !row.CreatedAt.UTC().Equal(eventTime) {
		t.Fatalf("persisted local policy event mismatch: %+v", row)
	}
}
