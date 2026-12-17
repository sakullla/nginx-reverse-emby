package storage

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func snapshotWireFixture() Snapshot {
	egress := 4
	accessLog := false
	http3 := true
	return Snapshot{
		DesiredVersion: "2.1.0",
		Revision:       9,
		AgentConfig:    AgentConfig{OutboundProxyURL: "http://proxy.internal:3128"},
		Rules: []HTTPRule{{
			ID: 11, AgentID: "edge-a", FrontendURL: "https://media.example.com",
			Backends:        []HTTPBackend{{URL: "http://10.0.0.2:8096"}},
			LoadBalancing:   LoadBalancing{Strategy: "adaptive"},
			EgressProfileID: &egress, RelayLayers: [][]int{{3}}, RelayObfs: true,
			RedirectHTTPToHTTPS: true, HTTP3Enabled: &http3,
			BasicAuth:        &HTTPBasicAuth{Enabled: true, Realm: "media", Users: []HTTPBasicAuthUser{{Username: "u", PasswordHash: "h"}}},
			AccessLogEnabled: &accessLog, Revision: 7,
		}},
		L4Rules: []L4Rule{{
			ID: 12, AgentID: "edge-a", Name: "ssh", Protocol: "tcp", ListenHost: "0.0.0.0", ListenPort: 2222,
			Backends: []L4Backend{{Host: "10.0.0.3", Port: 22}}, ListenMode: "tcp",
			Tuning: L4Tuning{ProxyProtocol: L4ProxyProtocolTuning{Send: true}}, Revision: 8,
		}, {
			ID: 13, AgentID: "edge-a", Protocol: "tcp", ListenHost: "0.0.0.0", ListenPort: 443,
			ListenMode: "tls_sni", SNIHosts: []string{"a.example.com"}, Backends: []L4Backend{{Host: "10.0.0.4", Port: 443}},
		}},
		RelayListeners:      []RelayListener{{ID: 3, AgentID: "edge-b", Name: "relay", Enabled: true}},
		EgressProfiles:      []EgressProfile{{ID: 4, Name: "out", Type: "direct", Enabled: true}},
		Certificates:        []ManagedCertificateBundle{},
		CertificatePolicies: []ManagedCertificatePolicy{},
		PluginGenerations:   []PluginGeneration{},
		PluginDependencies:  []PluginDependencyEdge{},
		PluginPolicies:      []PluginPolicy{},
	}
}

func TestSnapshotV2WireCarriesServicesInsteadOfRules(t *testing.T) {
	snapshot := snapshotWireFixture()
	payload, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(payload, &fields); err != nil {
		t.Fatal(err)
	}
	if _, ok := fields["rules"]; ok {
		t.Fatalf("v2 snapshot carries rules: %s", payload)
	}
	if _, ok := fields["l4_rules"]; ok {
		t.Fatalf("v2 snapshot carries l4_rules: %s", payload)
	}
	if string(fields["schema_version"]) != "2" {
		t.Fatalf("schema_version = %s", fields["schema_version"])
	}
	var entries []SnapshotServiceEntry
	if err := json.Unmarshal(fields["services"], &entries); err != nil {
		t.Fatal(err)
	}
	if len(entries) != 3 || entries[0].Kind != ServiceEntryKindHTTP || entries[0].ID != 11 || entries[0].HTTP == nil ||
		entries[1].Kind != ServiceEntryKindL4 || entries[1].ID != 12 || entries[1].L4 == nil || !entries[0].Enabled {
		t.Fatalf("services = %+v", entries)
	}
	if entries[0].HTTP.EgressProfileID == nil || *entries[0].HTTP.EgressProfileID != 4 || !entries[0].HTTP.RelayObfs {
		t.Fatalf("http spec lost egress/relay obfs: %+v", entries[0].HTTP)
	}

	var decoded Snapshot
	if err := json.Unmarshal(payload, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.LegacyRuleWire {
		t.Fatal("v2 payload decoded as legacy wire")
	}
	if !reflect.DeepEqual(decoded.Rules, snapshot.Rules) || !reflect.DeepEqual(decoded.L4Rules, snapshot.L4Rules) {
		t.Fatalf("round trip changed rules:\n got %+v %+v\nwant %+v %+v", decoded.Rules, decoded.L4Rules, snapshot.Rules, snapshot.L4Rules)
	}
	again, err := json.Marshal(decoded)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(again, payload) {
		t.Fatalf("v2 payload is not byte-stable:\n%s\n%s", payload, again)
	}
}

func TestSnapshotV2WireEmptyServicesIsFullPayload(t *testing.T) {
	payload, err := json.Marshal(Snapshot{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(payload), `"schema_version":2,"services":[]`) {
		t.Fatalf("empty snapshot wire = %s", payload)
	}
	var decoded Snapshot
	if err := json.Unmarshal(payload, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Rules == nil || decoded.L4Rules == nil || len(decoded.Rules)+len(decoded.L4Rules) != 0 {
		t.Fatalf("empty services decoded to %#v / %#v", decoded.Rules, decoded.L4Rules)
	}
}

func TestSnapshotDecodesV1ArtifactAndReservesItByteForByte(t *testing.T) {
	legacy := snapshotWireFixture()
	legacy.LegacyRuleWire = true
	v1Payload, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(v1Payload), `"rules":[`) || strings.Contains(string(v1Payload), `"services"`) {
		t.Fatalf("legacy wire = %s", v1Payload)
	}
	var decoded Snapshot
	if err := json.Unmarshal(v1Payload, &decoded); err != nil {
		t.Fatal(err)
	}
	if !decoded.LegacyRuleWire || len(decoded.Rules) != 1 || len(decoded.L4Rules) != 2 {
		t.Fatalf("v1 decode = legacy %v rules %d l4 %d", decoded.LegacyRuleWire, len(decoded.Rules), len(decoded.L4Rules))
	}
	reserved, err := json.Marshal(decoded)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(reserved, v1Payload) {
		t.Fatalf("immutable v1 artifact changed on re-serve:\n%s\n%s", v1Payload, reserved)
	}
	// Content comparisons ignore the wire schema.
	decoded.LegacyRuleWire = false
	current := snapshotWireFixture()
	left, _ := json.Marshal(decoded)
	right, _ := json.Marshal(current)
	if !bytes.Equal(left, right) {
		t.Fatalf("v1 and v2 forms of the same content differ:\n%s\n%s", left, right)
	}
}

func TestSnapshotWireRejectsMixedAndUnknownSchemas(t *testing.T) {
	for name, payload := range map[string]string{
		"rules in v2":     `{"schema_version":2,"services":[],"rules":[]}`,
		"l4_rules in v2":  `{"schema_version":2,"services":[],"l4_rules":[]}`,
		"unknown version": `{"schema_version":3,"services":[]}`,
		"services in v0":  `{"schema_version":0,"services":[]}`,
		"unknown kind":    `{"schema_version":2,"services":[{"id":1,"kind":"udp","enabled":true}]}`,
		"spec mismatch":   `{"schema_version":2,"services":[{"id":1,"kind":"http","enabled":true,"l4":{"protocol":"tcp","listen_host":"","listen_port":1}}]}`,
		"duplicate entry": `{"schema_version":2,"services":[{"id":1,"kind":"http","enabled":true,"http":{"frontend_url":"http://a"}},{"id":1,"kind":"http","enabled":true,"http":{"frontend_url":"http://b"}}]}`,
		"non-positive id": `{"schema_version":2,"services":[{"id":0,"kind":"http","enabled":true,"http":{"frontend_url":"http://a"}}]}`,
	} {
		var decoded Snapshot
		if err := json.Unmarshal([]byte(payload), &decoded); err == nil {
			t.Fatalf("%s: decode accepted %s", name, payload)
		}
	}
	// HTTP and L4 entries may share a number on one agent.
	var decoded Snapshot
	shared := `{"schema_version":2,"services":[{"id":1,"kind":"http","enabled":true,"http":{"frontend_url":"http://a"}},{"id":1,"kind":"l4","enabled":true,"l4":{"protocol":"tcp","listen_host":"0.0.0.0","listen_port":9000}}]}`
	if err := json.Unmarshal([]byte(shared), &decoded); err != nil || len(decoded.Rules) != 1 || len(decoded.L4Rules) != 1 {
		t.Fatalf("shared http/l4 id decode = %v rules=%d l4=%d", err, len(decoded.Rules), len(decoded.L4Rules))
	}
}

func TestAgentConfigBlockedReasonRequiresServiceSnapshotCapability(t *testing.T) {
	for name, tc := range map[string]struct {
		row   AgentRow
		local bool
		want  string
	}{
		"remote without capability": {row: AgentRow{ID: "edge", CapabilitiesJSON: `["http_rules","l4"]`}, want: AgentConfigBlockedNeedsUpgrade},
		"remote never reported":     {row: AgentRow{ID: "edge"}, want: AgentConfigBlockedNeedsUpgrade},
		"remote with capability":    {row: AgentRow{ID: "edge", CapabilitiesJSON: `["http_rules","service_snapshot_v2"]`}},
		"local by flag":             {row: AgentRow{ID: "local"}, local: true},
		"local row":                 {row: AgentRow{ID: "local", IsLocal: true}},
	} {
		if got := AgentConfigBlockedReason(tc.row, tc.local); got != tc.want {
			t.Fatalf("%s: AgentConfigBlockedReason = %q, want %q", name, got, tc.want)
		}
	}
}
