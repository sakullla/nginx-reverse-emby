package localagent

import (
	"encoding/json"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	"strings"
	"testing"
)

func TestServiceHealthSnapshotEntryContract(t *testing.T) {
	p := &storage.HealthCheck{IntervalSeconds: 10, TimeoutSeconds: 2, Failures: 2, Recoveries: 2, Isolate: true}
	services := []storage.Service{
		{ID: 2, EntryAgentID: "local", Enabled: true, Revision: 31, Kind: "port", Entry: storage.ServiceEntryPoint{ListenPort: 4567, Protocol: "tcp_udp"}, Backends: []storage.ServiceBackend{{Host: "a", Port: 8000}, {Host: "b", Port: 8000}}, Options: storage.ServiceOptions{HealthCheck: p}, State: storage.ServiceState{SecondaryEntryID: 3}},
		{ID: 5, EntryAgentID: "local", Enabled: true, Revision: 32, Kind: "web", Entry: storage.ServiceEntryPoint{FrontendURL: "http://site.test"}, Backends: []storage.ServiceBackend{{URL: "http://a"}, {URL: "http://b"}}, Options: storage.ServiceOptions{HealthCheck: p}},
	}
	rows, err := storage.CompileServicesRows(services)
	if err != nil {
		t.Fatal(err)
	}
	snap := storage.Snapshot{Rules: storage.SnapshotHTTPRules(rows.HTTPRules), L4Rules: storage.SnapshotL4Rules(rows.L4Rules)}
	if !snap.RequiresHealthChecks() {
		t.Fatal("snapshot gate absent")
	}
	data, err := json.Marshal(snap)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(data), "\"health_check\"") != 2 {
		t.Fatalf("unexpected wire format %s", data)
	}
	var roundtrip storage.Snapshot
	if err := json.Unmarshal(data, &roundtrip); err != nil {
		t.Fatal(err)
	}
	for _, snapshot := range []storage.Snapshot{snap, roundtrip} {
		converted := toEmbeddedSnapshot(snapshot)
		if len(converted.Rules) != 1 || len(converted.L4Rules) != 2 || converted.Rules[0].Revision != 32 || converted.L4Rules[0].Revision != 31 || converted.L4Rules[1].HealthCheck != nil || converted.L4Rules[1].Protocol != "udp" || converted.L4Rules[0].HealthCheck == nil || converted.Rules[0].HealthCheck == nil || *converted.L4Rules[0].HealthCheck != *p || *converted.Rules[0].HealthCheck != *p {
			t.Fatal("local or roundtrip policy lost, or UDP gated")
		}
	}
	for i := range services {
		services[i].Options.HealthCheck = nil
	}
	rows, err = storage.CompileServicesRows(services)
	if err != nil {
		t.Fatal(err)
	}
	snap = storage.Snapshot{Rules: storage.SnapshotHTTPRules(rows.HTTPRules), L4Rules: storage.SnapshotL4Rules(rows.L4Rules)}
	data, _ = json.Marshal(snap)
	if snap.RequiresHealthChecks() || strings.Contains(string(data), "health_check") {
		t.Fatal("changed legacy wire")
	}
}
