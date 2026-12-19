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

func TestEmbeddedSnapshotProjectsR1HTTPProxyFeatures(t *testing.T) {
	http3On := true
	snapshot := Snapshot{
		Rules: []storage.HTTPRule{{
			ID:                  9,
			FrontendURL:         "https://r1.example.com/",
			RedirectHTTPToHTTPS: true,
			RedirectHTTPStatus:  308,
			HTTP3Enabled:        &http3On,
			BasicAuth: &storage.HTTPBasicAuth{
				Enabled: true,
				Realm:   "Private",
				Users:   []storage.HTTPBasicAuthUser{{Username: "admin", PasswordHash: "$2a$10$hash"}},
			},
			ResponseHeaders: []storage.HTTPResponseHeader{{Name: "X-Custom", Value: "1", Operation: "set"}},
			SecurityHeaders: &storage.HTTPSecurityHeaders{HSTS: true, HSTSMaxAge: 31536000, XFrameOptions: "DENY"},
			CORS:            &storage.HTTPCORSConfig{Enabled: true, AllowOrigins: []string{"https://app.example.com"}},
			UpstreamTLS:     &storage.HTTPUpstreamTLS{InsecureSkipVerify: true, ServerName: "origin.internal"},
			Timeouts:        &storage.HTTPTimeouts{DialMs: 2000, TLSHandshakeMs: 3000, ResponseHeaderMs: 5000},
		}},
	}
	got := toEmbeddedSnapshot(snapshot)
	if len(got.Rules) != 1 {
		t.Fatalf("expected 1 rule, got %d", len(got.Rules))
	}
	r := got.Rules[0]
	if !r.RedirectHTTPToHTTPS || r.RedirectHTTPStatus != 308 {
		t.Fatalf("redirect fields lost: %+v", r)
	}
	if r.HTTP3Enabled == nil || !*r.HTTP3Enabled {
		t.Fatalf("http3_enabled lost: %+v", r.HTTP3Enabled)
	}
	if r.BasicAuth == nil || !r.BasicAuth.Enabled || len(r.BasicAuth.Users) != 1 || r.BasicAuth.Users[0].PasswordHash != "$2a$10$hash" {
		t.Fatalf("basic_auth lost: %+v", r.BasicAuth)
	}
	if len(r.ResponseHeaders) != 1 || r.ResponseHeaders[0].Name != "X-Custom" {
		t.Fatalf("response_headers lost: %+v", r.ResponseHeaders)
	}
	if r.SecurityHeaders == nil || !r.SecurityHeaders.HSTS || r.SecurityHeaders.XFrameOptions != "DENY" {
		t.Fatalf("security_headers lost: %+v", r.SecurityHeaders)
	}
	if r.CORS == nil || !r.CORS.Enabled || len(r.CORS.AllowOrigins) != 1 {
		t.Fatalf("cors lost: %+v", r.CORS)
	}
	if r.UpstreamTLS == nil || !r.UpstreamTLS.InsecureSkipVerify || r.UpstreamTLS.ServerName != "origin.internal" {
		t.Fatalf("upstream_tls lost: %+v", r.UpstreamTLS)
	}
	if r.Timeouts == nil || r.Timeouts.DialMs != 2000 || r.Timeouts.TLSHandshakeMs != 3000 || r.Timeouts.ResponseHeaderMs != 5000 {
		t.Fatalf("timeouts lost: %+v", r.Timeouts)
	}
}

func TestEmbeddedSnapshotProjectsR1L4RangeAndSNIFeatures(t *testing.T) {
	snapshot := Snapshot{
		L4Rules: []storage.L4Rule{
			{
				ID:              21,
				Name:            "range-rule",
				Protocol:        "tcp",
				ListenHost:      "0.0.0.0",
				ListenPort:      10000,
				ListenPortEnd:   10005,
				BackendPortMode: "offset",
				ListenMode:      "tcp",
				Backends:        []storage.L4Backend{{Host: "127.0.0.1", Port: 20000}},
				Tuning: storage.L4Tuning{
					ProxyProtocol: storage.L4ProxyProtocolTuning{
						Decode:       true,
						Send:         true,
						TrustedPeers: []string{"10.0.0.0/8"},
					},
					IPACL: &storage.L4IPACL{
						AllowCIDRs: []string{"203.0.113.0/24"},
						DenyCIDRs:  []string{"203.0.113.99/32"},
					},
					Limits: &storage.L4Limits{
						MaxConnections:     128,
						IdleTimeoutSeconds: 60,
					},
				},
			},
			{
				ID:         22,
				Name:       "sni-rule",
				Protocol:   "tcp",
				ListenHost: "0.0.0.0",
				ListenPort: 443,
				ListenMode: "tls_sni",
				SNIHosts:   []string{"app.example.com", "*.media.example.com"},
				SNIDefault: true,
				Backends:   []storage.L4Backend{{Host: "127.0.0.1", Port: 8443}},
			},
		},
	}
	got := toEmbeddedSnapshot(snapshot)
	if len(got.L4Rules) != 2 {
		t.Fatalf("expected 2 L4 rules, got %d", len(got.L4Rules))
	}
	r0 := got.L4Rules[0]
	if r0.ListenPortEnd != 10005 || r0.BackendPortMode != "offset" {
		t.Fatalf("port range fields lost: %+v", r0)
	}
	if !r0.Tuning.ProxyProtocol.Decode || !r0.Tuning.ProxyProtocol.Send || !reflect.DeepEqual(r0.Tuning.ProxyProtocol.TrustedPeers, []string{"10.0.0.0/8"}) {
		t.Fatalf("proxy protocol fields lost: %+v", r0.Tuning.ProxyProtocol)
	}
	if r0.Tuning.IPACL == nil || !reflect.DeepEqual(r0.Tuning.IPACL.AllowCIDRs, []string{"203.0.113.0/24"}) || !reflect.DeepEqual(r0.Tuning.IPACL.DenyCIDRs, []string{"203.0.113.99/32"}) {
		t.Fatalf("ip_acl fields lost: %+v", r0.Tuning.IPACL)
	}
	if r0.Tuning.Limits == nil || r0.Tuning.Limits.MaxConnections != 128 || r0.Tuning.Limits.IdleTimeoutSeconds != 60 {
		t.Fatalf("limits fields lost: %+v", r0.Tuning.Limits)
	}
	r1 := got.L4Rules[1]
	if r1.ListenMode != "tls_sni" || !r1.SNIDefault || !reflect.DeepEqual(r1.SNIHosts, []string{"app.example.com", "*.media.example.com"}) {
		t.Fatalf("sni fields lost: %+v", r1)
	}
	snapshot.L4Rules[1].SNIHosts[0] = "mutated.example.com"
	if r1.SNIHosts[0] != "app.example.com" {
		t.Fatalf("embedded SNIHosts aliased source snapshot slice")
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

	eventTime := time.Now().UTC().Truncate(time.Second).Add(-time.Hour)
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
