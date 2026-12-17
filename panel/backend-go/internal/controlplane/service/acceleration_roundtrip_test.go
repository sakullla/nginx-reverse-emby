//go:build !fast && !integration

package service

import (
	"context"
	"encoding/json"
	"testing"

	goagent "github.com/sakullla/nginx-reverse-emby/go-agent/embedded"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func TestAccelerationOptionsSurviveConfigurationRoundTrip(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite-backed configuration round trip runs in the full tier")
	}
	store, err := newServiceSQLiteStore(t, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	ctx := context.Background()
	rules := &ruleService{cfg: config.Config{LocalAgentID: "local"}, store: store}
	rule := HTTPRule{AgentID: "local", FrontendURL: "https://media.example", Backends: []HTTPRuleBackend{{URL: "http://origin.example"}}}
	listener := RelayListener{AgentID: "local", Name: "edge", ListenPort: 7443}
	on, off := true, false
	for _, step := range []struct {
		name                string
		http, relay         *bool
		wantHTTP, wantRelay bool
	}{
		{"legacy", nil, nil, false, false},
		{"http_only", &on, nil, true, false},
		{"both", nil, &on, true, true},
		{"relay_only", &off, nil, false, true},
		{"neither", nil, &off, false, false},
	} {
		t.Run(step.name, func(t *testing.T) {
			rule, err = rules.normalizeHTTPRuleInput(ctx, HTTPRuleInput{RillightAcceleration: step.http}, rule, 11)
			if err != nil {
				t.Fatal(err)
			}
			listener, err = normalizeRelayListenerInput(RelayListenerInput{RelayAcceleration: step.relay}, listener, 12, relayNormalizeOptions{AllowMissingCertificate: true})
			if err != nil {
				t.Fatal(err)
			}
			if err := store.SeedHTTPRuleServices(ctx, "local", []storage.HTTPRuleRow{httpRuleToRow(rule)}); err != nil {
				t.Fatal(err)
			}
			if err := store.SaveRelayListeners(ctx, "local", []storage.RelayListenerRow{relayListenerToRow(listener)}); err != nil {
				t.Fatal(err)
			}
			rows, err := store.ListHTTPRules(ctx, "local")
			if err != nil || len(rows) != 1 {
				t.Fatalf("rule rows %v, error %v", rows, err)
			}
			listeners, err := store.ListRelayListeners(ctx, "local")
			if err != nil || len(listeners) != 1 {
				t.Fatalf("listener rows %v, error %v", listeners, err)
			}
			rule, listener = httpRuleFromRow(rows[0]), relayListenerFromRow(listeners[0])
			if rule.RillightAcceleration != step.wantHTTP || listener.RelayAcceleration != step.wantRelay {
				t.Fatalf("persisted options HTTP=%t relay=%t", rule.RillightAcceleration, listener.RelayAcceleration)
			}
			httpBackup := httpRuleInputFromBackup(backupHTTPRuleFromRule(rule), nil, nil)
			relayBackup := relayListenerInputFromBackup(backupRelayListenerFromRow(listeners[0]), nil)
			if httpBackup.RillightAcceleration == nil || *httpBackup.RillightAcceleration != step.wantHTTP ||
				relayBackup.RelayAcceleration == nil || *relayBackup.RelayAcceleration != step.wantRelay {
				t.Fatal("backup restore lost acceleration options")
			}
			snapshot, err := store.LoadLocalSnapshot(ctx, "local")
			if err != nil {
				t.Fatal(err)
			}
			payload, err := json.Marshal(snapshot)
			if err != nil {
				t.Fatal(err)
			}
			var agent goagent.Snapshot
			if err := json.Unmarshal(payload, &agent); err != nil {
				t.Fatal(err)
			}
			if len(agent.Rules) != 1 || agent.Rules[0].RillightAcceleration != step.wantHTTP ||
				len(agent.RelayListeners) != 1 || agent.RelayListeners[0].RelayAcceleration != step.wantRelay {
				t.Fatalf("agent snapshot rules=%+v listeners=%+v", agent.Rules, agent.RelayListeners)
			}
		})
	}
}
