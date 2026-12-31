package localagent

import (
	"encoding/json"
	"testing"

	goagentembedded "github.com/sakullla/nginx-reverse-emby/go-agent/embedded"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func TestEmbeddedSnapshotFromServicesMatchesRemoteV2Projection(t *testing.T) {
	egress := 4
	accessLog := false
	services := []storage.Service{{
		ID: 61, Kind: storage.ServiceKindWeb, Name: "media", EntryAgentID: "local", Enabled: true,
		Entry:    storage.ServiceEntryPoint{FrontendURL: "https://media.example.com", RedirectHTTPToHTTPS: true},
		Backends: []storage.ServiceBackend{{URL: "http://10.0.0.2:8096"}},
		Routing:  storage.ServiceRouting{PathMode: storage.ServicePathCustom, RelayLayers: [][]int{{3}}, RelayObfs: true},
		Options: storage.ServiceOptions{
			PassProxyHeaders: true, UserAgent: "nre", CustomHeaders: []storage.HTTPHeader{{Name: "X-A", Value: "1"}},
			TrustedProxyRanges: []string{"10.0.0.0/8"},
		},
		EgressProfileID: &egress, AccessLogEnabled: &accessLog, Revision: 3,
	}, {
		ID: 62, Kind: storage.ServiceKindPort, Name: "ssh", EntryAgentID: "local", Enabled: true,
		Entry:           storage.ServiceEntryPoint{Protocol: "tcp", ListenHost: "0.0.0.0", ListenPort: 2222, ListenMode: "tcp"},
		Backends:        []storage.ServiceBackend{{Host: "10.0.0.3", Port: 22}},
		Routing:         storage.ServiceRouting{PathMode: storage.ServicePathRelay, RelayLayers: [][]int{{3}}, RelayObfs: true},
		Options:         storage.ServiceOptions{Tuning: &storage.L4Tuning{ProxyProtocol: storage.L4ProxyProtocolTuning{Send: true}}},
		EgressProfileID: &egress, Revision: 4,
	}}
	rows, err := storage.CompileServicesRows(services)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := Snapshot{
		Revision: 5,
		Rules:    storage.SnapshotHTTPRules(rows.HTTPRules),
		L4Rules:  storage.SnapshotL4Rules(rows.L4Rules),
	}
	local := toEmbeddedSnapshot(snapshot)
	if len(local.Rules) != 1 || local.Rules[0].EgressProfileID == nil || *local.Rules[0].EgressProfileID != egress ||
		!local.Rules[0].RelayObfs || local.Rules[0].AgentID != "local" {
		t.Fatalf("embedded HTTP rule lost egress/relay obfs: %+v", local.Rules)
	}

	// A remote agent receives the same snapshot over the v2 wire.
	payload, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	var remote goagentembedded.Snapshot
	if err := json.Unmarshal(payload, &remote); err != nil {
		t.Fatal(err)
	}
	if remote.SchemaVersion != 2 {
		t.Fatalf("remote snapshot schema = %d", remote.SchemaVersion)
	}
	for name, pair := range map[string][2]any{
		"http": {local.Rules, remote.Rules},
		"l4":   {local.L4Rules, remote.L4Rules},
	} {
		left, err := json.Marshal(pair[0])
		if err != nil {
			t.Fatal(err)
		}
		right, err := json.Marshal(pair[1])
		if err != nil {
			t.Fatal(err)
		}
		if string(left) != string(right) {
			t.Fatalf("%s projection differs between local and remote v2:\nlocal  %s\nremote %s", name, left, right)
		}
	}
}
