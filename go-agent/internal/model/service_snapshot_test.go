package model

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

const v2SnapshotFixture = `{"desired_version":"2.1.0","desired_revision":9,"agent_config":{},` +
	`"relay_listeners":[],"egress_profiles":[],"certificates":[],"certificate_policies":[],` +
	`"plugin_generations":[],"plugin_dependencies":[],"plugin_policies":[],"schema_version":2,"services":[` +
	`{"id":11,"kind":"http","agent_id":"edge-a","revision":7,"enabled":true,"http":{"frontend_url":"https://media.example.com",` +
	`"backends":[{"url":"http://10.0.0.2:8096"}],"egress_profile_id":4,"relay_layers":[[3]],"relay_obfs":true,"access_log_enabled":false}},` +
	`{"id":12,"kind":"l4","agent_id":"edge-a","revision":8,"enabled":true,"tags":["ops"],"l4":{"name":"ssh","protocol":"tcp",` +
	`"listen_host":"0.0.0.0","listen_port":2222,"backends":[{"host":"10.0.0.3","port":22}],"tuning":{"proxy_protocol":{"send":true}}}},` +
	`{"id":13,"kind":"l4","enabled":false,"l4":{"protocol":"udp","listen_host":"0.0.0.0","listen_port":53}}]}`

func TestSnapshotDecodesV2ServicesIntoRuntimeRules(t *testing.T) {
	var snapshot Snapshot
	if err := json.Unmarshal([]byte(v2SnapshotFixture), &snapshot); err != nil {
		t.Fatal(err)
	}
	if snapshot.SchemaVersion != SnapshotSchemaVersionServices || snapshot.Revision != 9 {
		t.Fatalf("schema=%d revision=%d", snapshot.SchemaVersion, snapshot.Revision)
	}
	if len(snapshot.Rules) != 1 || len(snapshot.L4Rules) != 2 {
		t.Fatalf("projection rules=%d l4=%d", len(snapshot.Rules), len(snapshot.L4Rules))
	}
	http := snapshot.Rules[0]
	if http.ID != 11 || http.AgentID != "edge-a" || http.Revision != 7 || !http.Enabled ||
		http.FrontendURL != "https://media.example.com" || len(http.Backends) != 1 ||
		http.EgressProfileID == nil || *http.EgressProfileID != 4 || !http.RelayObfs ||
		len(http.RelayLayers) != 1 || http.RelayLayers[0][0] != 3 ||
		http.AccessLogEnabled == nil || *http.AccessLogEnabled {
		t.Fatalf("http projection = %+v", http)
	}
	l4 := snapshot.L4Rules[0]
	if l4.ID != 12 || l4.Name != "ssh" || l4.ListenPort != 2222 || !l4.Enabled || len(l4.Tags) != 1 ||
		!l4.Tuning.ProxyProtocol.Send || len(l4.Backends) != 1 || l4.Backends[0].Port != 22 {
		t.Fatalf("l4 projection = %+v", l4)
	}
	if disabled := snapshot.L4Rules[1]; disabled.ID != 13 || disabled.Enabled {
		t.Fatalf("disabled entry projection = %+v", disabled)
	}
	if !snapshot.HasFullRevisionPayload() {
		t.Fatal("complete v2 snapshot is not a full revision payload")
	}
}

func TestSnapshotV2RoundTripsThroughLocalPersistence(t *testing.T) {
	var snapshot Snapshot
	if err := json.Unmarshal([]byte(v2SnapshotFixture), &snapshot); err != nil {
		t.Fatal(err)
	}
	persisted, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(persisted), `"rules"`) || strings.Contains(string(persisted), `"l4_rules"`) ||
		!strings.Contains(string(persisted), `"schema_version":2`) {
		t.Fatalf("persisted v2 snapshot wire = %s", persisted)
	}
	var reloaded Snapshot
	if err := json.Unmarshal(persisted, &reloaded); err != nil {
		t.Fatal(err)
	}
	again, err := json.Marshal(reloaded)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(persisted, again) || !reloaded.HasFullRevisionPayload() {
		t.Fatalf("v2 snapshot is not stable across persistence:\n%s\n%s", persisted, again)
	}
}

func TestHasFullRevisionPayloadRequiresServicesInV2(t *testing.T) {
	missing := strings.Replace(v2SnapshotFixture, `"schema_version":2,"services":[`, `"schema_version":2,"ignored":[`, 1)
	var snapshot Snapshot
	if err := json.Unmarshal([]byte(missing), &snapshot); err != nil {
		t.Fatal(err)
	}
	if snapshot.HasFullRevisionPayload() {
		t.Fatal("v2 snapshot without services is reported as a full payload")
	}
	empty := `{"desired_revision":1,"agent_config":{},"relay_listeners":[],"egress_profiles":[],"certificates":[],` +
		`"certificate_policies":[],"plugin_generations":[],"plugin_dependencies":[],"plugin_policies":[],"schema_version":2,"services":[]}`
	if err := json.Unmarshal([]byte(empty), &snapshot); err != nil {
		t.Fatal(err)
	}
	if !snapshot.HasFullRevisionPayload() || snapshot.Rules == nil || snapshot.L4Rules == nil {
		t.Fatalf("empty services is not a full payload: rules=%#v l4=%#v", snapshot.Rules, snapshot.L4Rules)
	}
	// Rule-era payloads from control planes that predate services still decode.
	legacy := `{"desired_revision":1,"agent_config":{},"rules":[],"l4_rules":[],"relay_listeners":[],"egress_profiles":[],` +
		`"certificates":[],"certificate_policies":[],"plugin_generations":[],"plugin_dependencies":[],"plugin_policies":[]}`
	var legacySnapshot Snapshot
	if err := json.Unmarshal([]byte(legacy), &legacySnapshot); err != nil {
		t.Fatal(err)
	}
	if legacySnapshot.SchemaVersion != 0 || !legacySnapshot.HasFullRevisionPayload() {
		t.Fatalf("legacy snapshot schema=%d full=%v", legacySnapshot.SchemaVersion, legacySnapshot.HasFullRevisionPayload())
	}
}

func TestSnapshotRejectsMixedOrUnknownSchemas(t *testing.T) {
	for name, payload := range map[string]string{
		"rules in v2":     `{"schema_version":2,"services":[],"rules":[]}`,
		"l4_rules in v2":  `{"schema_version":2,"services":[],"l4_rules":[]}`,
		"future schema":   `{"schema_version":3,"services":[]}`,
		"unknown kind":    `{"schema_version":2,"services":[{"id":1,"kind":"quic","enabled":true}]}`,
		"missing spec":    `{"schema_version":2,"services":[{"id":1,"kind":"http","enabled":true}]}`,
		"both specs":      `{"schema_version":2,"services":[{"id":1,"kind":"l4","enabled":true,"http":{"frontend_url":"x"},"l4":{"protocol":"tcp","listen_host":"","listen_port":1}}]}`,
		"duplicate entry": `{"schema_version":2,"services":[{"id":1,"kind":"http","enabled":true,"http":{"frontend_url":"a"}},{"id":1,"kind":"http","enabled":true,"http":{"frontend_url":"b"}}]}`,
	} {
		var snapshot Snapshot
		if err := json.Unmarshal([]byte(payload), &snapshot); err == nil {
			t.Fatalf("%s: decode accepted %s", name, payload)
		}
	}
}

func TestPartialV2HeartbeatKeepsPreviousRulesWhenMerged(t *testing.T) {
	var partial Snapshot
	if err := json.Unmarshal([]byte(`{"desired_revision":9,"relay_listeners":null}`), &partial); err != nil {
		t.Fatal(err)
	}
	if partial.Rules != nil || partial.L4Rules != nil {
		t.Fatalf("no-update heartbeat produced rules: %#v %#v", partial.Rules, partial.L4Rules)
	}
}
