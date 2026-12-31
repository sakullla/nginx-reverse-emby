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
