package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

type recordingHeartbeatAgentService struct {
	AgentService
	calls int
}

func TestHeartbeatDownloadRelayIsOptionalAndIndependentOfUpdates(t *testing.T) {
	if _, ok := heartbeatSyncPayload(service.HeartbeatReply{}, "")["download_relay"]; ok {
		t.Fatal("direct heartbeats should omit the download route")
	}
	route := &storage.RelayListener{ID: 82, AgentID: "origin", Enabled: true}
	payload := heartbeatSyncPayload(service.HeartbeatReply{DownloadRelay: route}, "")
	if payload["has_update"] != false || payload["download_relay"] != route || len(payload["relay_listeners"].([]storage.RelayListener)) != 0 {
		t.Fatalf("unexpected heartbeat: %#v", payload)
	}
}

func (s *recordingHeartbeatAgentService) Heartbeat(context.Context, service.HeartbeatRequest, string) (service.HeartbeatReply, error) {
	s.calls++
	return service.HeartbeatReply{}, nil
}

func TestHeartbeatRejectsOversizedBodyBeforeAuthentication(t *testing.T) {
	agents := &recordingHeartbeatAgentService{}
	request := httptest.NewRequest(http.MethodPost, "/panel-api/agents/heartbeat", strings.NewReader(
		`{"padding":"`+strings.Repeat("x", int(maxAgentHeartbeatBodyBytes))+`"}`,
	))
	response := httptest.NewRecorder()

	Dependencies{AgentService: agents}.handleHeartbeat(response, request)

	if response.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d body=%s, want %d", response.Code, response.Body.String(), http.StatusRequestEntityTooLarge)
	}
	if agents.calls != 0 {
		t.Fatalf("heartbeat service calls = %d, want 0", agents.calls)
	}
}

func TestHeartbeatRejectsTrailingJSONBeforeServiceMutation(t *testing.T) {
	agents := &recordingHeartbeatAgentService{}
	request := httptest.NewRequest(http.MethodPost, "/panel-api/agents/heartbeat", strings.NewReader(
		`{"agent_id":"edge-a"} {"agent_id":"edge-b"}`,
	))
	response := httptest.NewRecorder()

	Dependencies{AgentService: agents}.handleHeartbeat(response, request)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d body=%s, want %d", response.Code, response.Body.String(), http.StatusBadRequest)
	}
	if agents.calls != 0 {
		t.Fatalf("heartbeat service calls = %d, want 0", agents.calls)
	}
}

func TestHeartbeatRejectsOversizedTrailingDataBeforeServiceMutation(t *testing.T) {
	agents := &recordingHeartbeatAgentService{}
	request := httptest.NewRequest(http.MethodPost, "/panel-api/agents/heartbeat", strings.NewReader(
		`{"agent_id":"edge-a"} "`+strings.Repeat("x", int(maxAgentHeartbeatBodyBytes))+`"`,
	))
	response := httptest.NewRecorder()

	Dependencies{AgentService: agents}.handleHeartbeat(response, request)

	if response.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d body=%s, want %d", response.Code, response.Body.String(), http.StatusRequestEntityTooLarge)
	}
	if agents.calls != 0 {
		t.Fatalf("heartbeat service calls = %d, want 0", agents.calls)
	}
}

func TestHeartbeatSyncPayloadHealthAck(t *testing.T) {
	if _, ok := heartbeatSyncPayload(service.HeartbeatReply{}, "")["health_ack"]; ok {
		t.Fatal("acknowledged health with no receipt")
	}
	if heartbeatSyncPayload(service.HeartbeatReply{HealthAck: true}, "")["health_ack"] != true {
		t.Fatal("lost health receipt")
	}
}

func TestHeartbeatSyncPayloadCarriesV2ServicesOnUpdate(t *testing.T) {
	reply := service.HeartbeatReply{
		HasUpdate: true, DesiredRevision: 9,
		Rules:   []storage.HTTPRule{{ID: 3, AgentID: "edge-a", FrontendURL: "http://media.example.com"}},
		L4Rules: []storage.L4Rule{{ID: 4, AgentID: "edge-a", Protocol: "tcp", ListenHost: "0.0.0.0", ListenPort: 2222}},
	}
	encoded, err := json.Marshal(heartbeatSyncPayload(reply, "https://panel.example.com"))
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatal(err)
	}
	if _, ok := fields["rules"]; ok {
		t.Fatalf("v2 heartbeat carries rules: %s", encoded)
	}
	if _, ok := fields["l4_rules"]; ok {
		t.Fatalf("v2 heartbeat carries l4_rules: %s", encoded)
	}
	var entries []storage.SnapshotServiceEntry
	if string(fields["schema_version"]) != "2" || json.Unmarshal(fields["services"], &entries) != nil || len(entries) != 2 ||
		entries[0].Kind != storage.ServiceEntryKindHTTP || entries[0].ID != 3 || entries[1].Kind != storage.ServiceEntryKindL4 {
		t.Fatalf("heartbeat services = %s", encoded)
	}
	var snapshot storage.Snapshot
	if err := json.Unmarshal(encoded, &snapshot); err != nil || len(snapshot.Rules) != 1 || len(snapshot.L4Rules) != 1 {
		t.Fatalf("heartbeat payload does not decode as a v2 snapshot: %v %+v", err, snapshot)
	}
}

func TestHeartbeatSyncPayloadForGatedAgentCarriesNoConfiguration(t *testing.T) {
	reply := service.HeartbeatReply{
		HasUpdate: false, DesiredRevision: 116, ConfigBlocked: storage.AgentConfigBlockedNeedsUpgrade,
		VersionPackage: "/panel-api/public/agent-assets/nre-agent-linux-amd64", VersionSHA256: strings.Repeat("a", 64),
	}
	payload := heartbeatSyncPayload(reply, "https://panel.example.com")
	for _, key := range []string{"services", "schema_version", "rules", "l4_rules", "certificates"} {
		if _, ok := payload[key]; ok {
			t.Fatalf("gated heartbeat carries %q: %+v", key, payload)
		}
	}
	if payload["config_blocked"] != storage.AgentConfigBlockedNeedsUpgrade || payload["has_update"] != false {
		t.Fatalf("gated heartbeat state = %+v", payload)
	}
	if payload["version_package"] != "https://panel.example.com/panel-api/public/agent-assets/nre-agent-linux-amd64" ||
		payload["version_sha256"] != strings.Repeat("a", 64) {
		t.Fatalf("gated heartbeat dropped the upgrade package: %+v", payload)
	}
}
