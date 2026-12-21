package storage

import (
	"encoding/json"
	"reflect"
	"testing"
)

func compileTestJSON(t *testing.T, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func compileTestRows() ([]HTTPRuleRow, []L4RuleRow) {
	httpRows := []HTTPRuleRow{{
		ID: 3, AgentID: "edge-a", EntryToken: "tok-3", FrontendURL: "https://a.example.com",
		BackendsJSON: `[{"url":" http://10.0.0.1 "},{"kind":"url","url":"http://10.0.0.2"}]`, LoadBalancingJSON: `{}`,
		Enabled: true, TagsJSON: `["x"]`, ProxyRedirect: true, RelayChainJSON: `[]`, RelayLayersJSON: `[[5,6],[7]]`, RelayObfs: true,
		PassProxyHeaders: true, CustomHeadersJSON: `[{"name":" X-A ","value":"1"},{"name":"","value":"2"}]`,
		TrustedProxyRangesJSON: `["10.0.0.0/8"]`, PolicyRefJSON: `{"id":"waf","overlay":{ "a" : 1 }}`,
		RedirectHTTPToHTTPS: true, RedirectHTTPStatus: 301, HTTP3Enabled: func() *bool { v := true; return &v }(),
		BasicAuthJSON:       `{"enabled":true,"realm":"R","users":[{"username":"u","password_hash":"$2a$04$abc"}]}`,
		ResponseHeadersJSON: `[]`, SecurityHeadersJSON: `{"hsts":true}`, TimeoutsJSON: `{"dial_ms":10}`, Revision: 9,
	}}
	l4Rows := []L4RuleRow{{
		ID: 4, AgentID: "edge-a", EntryToken: "tok-4", Name: "range", Protocol: "tcp", ListenHost: "0.0.0.0",
		ListenPort: 100, ListenPortEnd: 110, BackendPortMode: "offset", BackendsJSON: `[{"host":" db ","port":1000},{"host":"","port":0}]`,
		LoadBalancingJSON: `{"strategy":"random"}`, TuningJSON: `{"proxy_protocol":{"send":true}}`, RelayChainJSON: `[]`,
		RelayLayersJSON: `[]`, ListenMode: "tcp", SNIHostsJSON: `[]`, ProxyEntryAuthJSON: `{}`, Enabled: false, TagsJSON: `[]`, Revision: 2,
	}}
	return httpRows, l4Rows
}

func TestServiceCompileReproducesLegacyRuntimeRows(t *testing.T) {
	httpRows, l4Rows := compileTestRows()
	conversion := ConvertLegacyServices(LegacyServiceInput{HTTPRules: httpRows, L4Rules: l4Rows})
	compiled, err := CompileServicesRows(conversion.Services)
	if err != nil {
		t.Fatal(err)
	}
	for _, intent := range []bool{false, true} {
		if got, want := compileTestJSON(t, snapshotHTTPRules(compiled.HTTPRules, intent)), compileTestJSON(t, snapshotHTTPRules(httpRows, intent)); got != want {
			t.Fatalf("http intent=%v\n got %s\nwant %s", intent, got, want)
		}
		enabled := append([]L4RuleRow(nil), l4Rows...)
		enabled[0].Enabled = true
		compiledEnabled := append([]L4RuleRow(nil), compiled.L4Rules...)
		compiledEnabled[0].Enabled = true
		if got, want := compileTestJSON(t, snapshotL4Rules(compiledEnabled, intent)), compileTestJSON(t, snapshotL4Rules(enabled, intent)); got != want {
			t.Fatalf("l4 intent=%v\n got %s\nwant %s", intent, got, want)
		}
	}
	if len(filterSyncL4RuleRows(compiled.L4Rules)) != len(filterSyncL4RuleRows(l4Rows)) {
		t.Fatalf("sync validity changed")
	}
	if compiled.HTTPRules[0].EntryToken != "tok-3" || compiled.L4Rules[0].EntryToken != "tok-4" || compiled.L4Rules[0].Enabled {
		t.Fatalf("identity changed: %+v %+v", compiled.HTTPRules[0], compiled.L4Rules[0])
	}
	if got := parseIntLayers(compiled.HTTPRules[0].RelayLayersJSON); !reflect.DeepEqual(got, [][]int{{5, 6}, {7}}) {
		t.Fatalf("relay layers = %v", got)
	}
}

func TestServiceCompileCutoverDeletionAndSlots(t *testing.T) {
	service := Service{
		ID: 10, Kind: ServiceKindWeb, EntryAgentID: "edge-b", Enabled: true, EntryToken: "new", Revision: 4,
		Entry:    ServiceEntryPoint{FrontendURL: "https://m.example.com"},
		Backends: []ServiceBackend{{URL: "http://10.0.0.1"}},
		Routing:  ServiceRouting{PathMode: ServicePathRelay, ManagedListenerID: 30},
		State: ServiceState{Cutover: &ServiceCutover{Mode: ServiceCutoverReplace, Previous: &ServiceCutoverEntry{
			EntryID: 8, EntryToken: "old", Revision: 2,
			Config: Service{EntryAgentID: "edge-a", Enabled: true, Entry: ServiceEntryPoint{FrontendURL: "https://m.example.com"}, Backends: []ServiceBackend{{URL: "http://10.0.0.1"}}},
		}}},
	}
	rows, err := CompileServiceRows(service)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows.HTTPRules) != 2 {
		t.Fatalf("rows = %+v", rows.HTTPRules)
	}
	primary, previous := rows.HTTPRules[0], rows.HTTPRules[1]
	if primary.ID != 10 || primary.AgentID != "edge-b" || primary.EntryToken != "new" || primary.RelayLayersJSON != `[[30]]` || primary.Revision != 4 {
		t.Fatalf("primary = %+v", primary)
	}
	if previous.ID != 8 || previous.AgentID != "edge-a" || previous.EntryToken != "old" || previous.RelayLayersJSON != `[]` || previous.Revision != 2 {
		t.Fatalf("previous = %+v", previous)
	}
	if got := ServiceEntryAgentIDs(service); !reflect.DeepEqual(got, []string{"edge-b", "edge-a"}) {
		t.Fatalf("entry agents = %v", got)
	}
	if got := ServiceRuntimeEntryIDs(service); !reflect.DeepEqual(got, []int{10, 8}) {
		t.Fatalf("runtime ids = %v", got)
	}
	if got := rows.ForAgent("edge-a").HTTPRules; len(got) != 1 || got[0].ID != 8 {
		t.Fatalf("edge-a rows = %+v", got)
	}

	service.State.Deletion = &ServiceDeletion{Pending: true}
	if rows, err := CompileServiceRows(service); err != nil || len(rows.HTTPRules) != 0 || len(ServiceEntryAgentIDs(service)) != 0 {
		t.Fatalf("deleting service rows = %+v err=%v", rows, err)
	}

	if _, err := CompileServiceRows(Service{ID: 1, Kind: "dns", EntryAgentID: "a"}); err == nil {
		t.Fatalf("unknown kind must fail")
	}
	if _, err := CompileServiceRows(Service{ID: 1, Kind: ServiceKindWeb}); err == nil {
		t.Fatalf("missing entry agent must fail")
	}
	clash := Service{ID: 5, Kind: ServiceKindPort, EntryAgentID: "a", Entry: ServiceEntryPoint{Protocol: "tcp", ListenPort: 1}}
	other := Service{ID: 6, Kind: ServiceKindPort, EntryAgentID: "a", State: ServiceState{Cutover: &ServiceCutover{Previous: &ServiceCutoverEntry{EntryID: 5, Config: Service{EntryAgentID: "a"}}}}}
	if _, err := CompileServicesRows([]Service{clash, other}); err == nil {
		t.Fatalf("slot collision must fail")
	}
}

func TestServiceCompileTCPUDPDualSlotsAndCutover(t *testing.T) {
	service := Service{
		ID:           10,
		Kind:         ServiceKindPort,
		Name:         "game-dual",
		EntryAgentID: "edge-b",
		Enabled:      true,
		EntryToken:   "tok-dual",
		Revision:     5,
		Entry: ServiceEntryPoint{
			Protocol:        ServiceProtocolTCPUDP,
			ListenHost:      "0.0.0.0",
			ListenPort:      7000,
			ListenPortEnd:   7005,
			ListenMode:      "tcp",
			BackendPortMode: "offset",
		},
		Backends: []ServiceBackend{{Host: "10.0.0.9", Port: 7000}},
		Routing:  ServiceRouting{PathMode: ServicePathCustom, RelayLayers: [][]int{{12}}, RelayObfs: true},
		Options: ServiceOptions{
			Tuning: &L4Tuning{
				ProxyProtocol: L4ProxyProtocolTuning{Decode: true, Send: true},
				Limits:        &L4Limits{MaxConnections: 500, IdleTimeoutSeconds: 60},
			},
		},
		State: ServiceState{SecondaryEntryID: 11},
	}

	rows, err := CompileServiceRows(service)
	if err != nil {
		t.Fatalf("CompileServiceRows(tcp_udp) error = %v", err)
	}
	if len(rows.HTTPRules) != 0 || len(rows.L4Rules) != 2 {
		t.Fatalf("compiled rows = http:%d l4:%d, want 0 and 2", len(rows.HTTPRules), len(rows.L4Rules))
	}
	tcpRow, udpRow := rows.L4Rules[0], rows.L4Rules[1]
	if tcpRow.ID != 10 || tcpRow.Protocol != "tcp" || !tcpRow.RelayObfs || tcpRow.ListenPort != 7000 || tcpRow.ListenPortEnd != 7005 {
		t.Fatalf("tcp row = %+v", tcpRow)
	}
	if udpRow.ID != 11 || udpRow.Protocol != "udp" || udpRow.RelayObfs || udpRow.ListenPort != 7000 || udpRow.ListenPortEnd != 7005 {
		t.Fatalf("udp row = %+v", udpRow)
	}
	var tcpTuning, udpTuning L4Tuning
	if err := json.Unmarshal([]byte(tcpRow.TuningJSON), &tcpTuning); err != nil {
		t.Fatalf("unmarshal tcp tuning: %v", err)
	}
	if err := json.Unmarshal([]byte(udpRow.TuningJSON), &udpTuning); err != nil {
		t.Fatalf("unmarshal udp tuning: %v", err)
	}
	if !tcpTuning.ProxyProtocol.Decode || !tcpTuning.ProxyProtocol.Send {
		t.Fatalf("tcp row lost proxy_protocol tuning: %+v", tcpTuning)
	}
	if udpTuning.ProxyProtocol.Decode || udpTuning.ProxyProtocol.Send {
		t.Fatalf("udp row must strip proxy_protocol tuning: %+v", udpTuning)
	}
	if udpTuning.Limits == nil || udpTuning.Limits.MaxConnections != 500 {
		t.Fatalf("udp row lost limits tuning: %+v", udpTuning)
	}
	if got := ServiceRuntimeEntryIDs(service); !reflect.DeepEqual(got, []int{10, 11}) {
		t.Fatalf("ServiceRuntimeEntryIDs = %v, want [10 11]", got)
	}

	// Missing secondary entry ID must fail compilation.
	missingSecondary := service
	missingSecondary.State.SecondaryEntryID = 0
	if _, err := CompileServiceRows(missingSecondary); err == nil {
		t.Fatalf("tcp_udp without secondary_entry_id must fail")
	}

	// Cross-node cutover emits both old and new dual slots cleanly.
	oldCfg := service
	oldCfg.EntryAgentID = "edge-a"
	oldCfg.State = ServiceState{}
	service.State.Cutover = &ServiceCutover{
		Mode: ServiceCutoverParallel,
		Previous: &ServiceCutoverEntry{
			EntryID:          8,
			SecondaryEntryID: 9,
			EntryToken:       "tok-old",
			Revision:         2,
			Config:           oldCfg,
		},
	}
	cutoverRows, err := CompileServiceRows(service)
	if err != nil {
		t.Fatalf("CompileServiceRows(cutover tcp_udp) error = %v", err)
	}
	if len(cutoverRows.L4Rules) != 4 {
		t.Fatalf("cutover L4Rules len = %d, want 4", len(cutoverRows.L4Rules))
	}
	if got := ServiceRuntimeEntryIDs(service); !reflect.DeepEqual(got, []int{10, 11, 8, 9}) {
		t.Fatalf("cutover ServiceRuntimeEntryIDs = %v, want [10 11 8 9]", got)
	}
}
