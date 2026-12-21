package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service/servicespec"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

type stubServiceCenterForHandlers struct {
	ServiceCenterAPI
	preflightResult service.ServicePreflightResult
	preflightErr    error
	lastPreflight   *service.ServicePreflightInput
	views           map[int]service.ServiceView
}

func (s *stubServiceCenterForHandlers) Preflight(_ context.Context, input service.ServicePreflightInput) (service.ServicePreflightResult, error) {
	copied := input
	s.lastPreflight = &copied
	if s.preflightErr != nil {
		return service.ServicePreflightResult{}, s.preflightErr
	}
	return s.preflightResult, nil
}

func (s *stubServiceCenterForHandlers) Get(_ context.Context, id int) (service.ServiceView, error) {
	if view, ok := s.views[id]; ok {
		return view, nil
	}
	return service.ServiceView{}, service.ErrServiceNotFound
}

type stubAgentServiceForOptions struct {
	AgentService
	agents []service.AgentSummary
}

func (s stubAgentServiceForOptions) List(context.Context) ([]service.AgentSummary, error) {
	return s.agents, nil
}

type noopTaskSession struct {
	sent []service.TaskEnvelope
}

func (s *noopTaskSession) SendTask(env service.TaskEnvelope) error {
	s.sent = append(s.sent, env)
	return nil
}

func (s *noopTaskSession) Close() error { return nil }

func TestHandleServicePreflight(t *testing.T) {
	center := &stubServiceCenterForHandlers{
		preflightResult: service.ServicePreflightResult{
			EntryAgentID:       "edge-win",
			EntryAgentPlatform: "windows-amd64",
			FirewallCommand:    `New-NetFirewallRule -DisplayName "NRE-Service-0-TCP-443" -Direction Inbound -Protocol TCP -LocalPort 443 -Action Allow`,
			Backend: &service.ServicePreflightBackendResult{
				Checked:   true,
				AgentID:   "edge-win",
				Mode:      "http",
				Target:    "http://127.0.0.1:8096",
				Reachable: true,
				Status:    "reachable",
				LatencyMs: 12,
			},
			DNS: &service.ServicePreflightDNSResult{
				Checked:     true,
				Domain:      "app.example.com",
				Status:      "matched",
				ResolvedIPs: []string{"203.0.113.10"},
				ExpectedIPs: []string{"203.0.113.10"},
			},
			Blocking: false,
		},
	}
	deps := Dependencies{ServiceService: center}

	t.Run("POST preflight succeeds", func(t *testing.T) {
		body := `{"kind":"web","entry_agent_id":"edge-win","entry":{"frontend_url":"https://app.example.com"},"backends":[{"url":"http://127.0.0.1:8096"}]}`
		req := httptest.NewRequest(http.MethodPost, "/panel-api/services/preflight", strings.NewReader(body))
		rec := httptest.NewRecorder()
		deps.handleServicePreflight(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
		var payload map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		if ok, _ := payload["ok"].(bool); !ok {
			t.Fatalf("payload = %v", payload)
		}
		preflight, _ := payload["preflight"].(map[string]any)
		if preflight["entry_agent_platform"] != "windows-amd64" || preflight["blocking"] != false {
			t.Fatalf("preflight = %v", preflight)
		}
		if center.lastPreflight == nil || center.lastPreflight.EntryAgentID != "edge-win" {
			t.Fatalf("lastPreflight = %+v", center.lastPreflight)
		}
	})

	t.Run("GET preflight returns 405", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/panel-api/services/preflight", nil)
		rec := httptest.NewRecorder()
		deps.handleServicePreflight(rec, req)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status = %d, want 405", rec.Code)
		}
	})

	t.Run("validation error returns 400 with fields", func(t *testing.T) {
		center.preflightErr = &servicespec.ValidationError{Fields: []servicespec.FieldError{{Field: "entry_agent_id", Message: "entry agent is required"}}}
		t.Cleanup(func() { center.preflightErr = nil })
		req := httptest.NewRequest(http.MethodPost, "/panel-api/services/preflight", bytes.NewBufferString(`{"kind":"web"}`))
		rec := httptest.NewRecorder()
		deps.handleServicePreflight(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400 (body=%s)", rec.Code, rec.Body.String())
		}
	})
}

func TestHandleServiceDiagnoseTCPUDPAndRemediations(t *testing.T) {
	tasks := service.NewTaskService(service.TaskServiceConfig{})
	session := &noopTaskSession{}
	if err := tasks.RegisterSession(service.TaskSessionRegistration{AgentID: "edge-win", SessionID: "s1", Session: session}); err != nil {
		t.Fatal(err)
	}

	center := &stubServiceCenterForHandlers{
		views: map[int]service.ServiceView{
			10: {
				Service: storage.Service{
					ID:           10,
					Kind:         storage.ServiceKindPort,
					Name:         "Game Dual",
					EntryAgentID: "edge-win",
					Enabled:      true,
					Entry:        storage.ServiceEntryPoint{Protocol: storage.ServiceProtocolTCPUDP, ListenHost: "0.0.0.0", ListenPort: 25565},
					Backends:     []storage.ServiceBackend{{Host: "10.0.0.5", Port: 25565}},
				},
				Status:             service.ServiceStatusFailed,
				EntryAgentPlatform: "windows-amd64",
				ListenError:        service.ClassifyServiceListenError("edge-win", "windows-amd64", "WSAEACCES", 25565),
				Nodes: []service.ServiceNodeState{
					{AgentID: "edge-win", State: service.ServiceNodeFailed, Platform: "windows-amd64", Message: "WSAEACCES"},
				},
			},
			11: {
				Service: storage.Service{
					ID:           11,
					Kind:         storage.ServiceKindPort,
					Name:         "UDP Only",
					EntryAgentID: "edge-win",
					Enabled:      true,
					Entry:        storage.ServiceEntryPoint{Protocol: storage.ServiceProtocolUDP, ListenHost: "0.0.0.0", ListenPort: 51820},
					Backends:     []storage.ServiceBackend{{Host: "10.0.0.5", Port: 51820}},
				},
				Status: service.ServiceStatusActive,
			},
		},
	}

	deps := Dependencies{ServiceService: center, TaskService: tasks}

	t.Run("tcp_udp diagnose dispatches L4 TCP task and returns remediations", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/panel-api/services/10/diagnose", nil)
		req.SetPathValue("id", "10")
		rec := httptest.NewRecorder()
		deps.handleServiceDiagnose(rec, req)
		if rec.Code != http.StatusAccepted {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
		var payload map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		if payload["protocol"] != storage.ServiceProtocolTCPUDP {
			t.Fatalf("protocol = %v, want tcp_udp", payload["protocol"])
		}
		if note, _ := payload["udp_note"].(string); !strings.Contains(note, "UDP") {
			t.Fatalf("udp_note = %q, want UDP explanation", note)
		}
		if rems, _ := payload["remediations"].([]any); len(rems) == 0 {
			t.Fatalf("expected structured remediations, got %v", payload["remediations"])
		}
		if len(session.sent) != 1 || session.sent[0].Type != service.TaskTypeDiagnoseL4TCPRule {
			t.Fatalf("dispatched tasks = %+v", session.sent)
		}
	})

	t.Run("pure udp diagnose is rejected", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/panel-api/services/11/diagnose", nil)
		req.SetPathValue("id", "11")
		rec := httptest.NewRecorder()
		deps.handleServiceDiagnose(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400 (body=%s)", rec.Code, rec.Body.String())
		}
	})
}

func TestHandleInfoAndAgentOptionsIncludePlatformFields(t *testing.T) {
	deps := Dependencies{
		Config:        config.Config{LocalAgentID: "local", EnableLocalAgent: true},
		SystemService: service.NewSystemService(config.Config{LocalAgentID: "local", EnableLocalAgent: true}),
		AgentService: stubAgentServiceForOptions{
			agents: []service.AgentSummary{
				{ID: "local", Name: "Local", Platform: runtime.GOOS + "-" + runtime.GOARCH, Status: "online", Mode: "local", IsLocal: true},
				{ID: "win-1", Name: "Win Node", Platform: "windows-amd64", Status: "online", Mode: "pull"},
			},
		},
	}

	t.Run("GET /panel-api/info returns platform and process_plugin_sandbox_available", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/panel-api/info", nil)
		rec := httptest.NewRecorder()
		deps.handleInfo(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
		var payload map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		if payload["platform"] != runtime.GOOS+"-"+runtime.GOARCH {
			t.Fatalf("platform = %v, want %s-%s", payload["platform"], runtime.GOOS, runtime.GOARCH)
		}
		if _, exists := payload["process_plugin_sandbox_available"]; !exists {
			t.Fatalf("missing process_plugin_sandbox_available in /panel-api/info: %v", payload)
		}
	})

	t.Run("GET /panel-api/agents/options returns platform", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/panel-api/agents/options", nil)
		rec := httptest.NewRecorder()
		deps.handleAgentOptions(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
		var payload struct {
			OK    bool                  `json:"ok"`
			Items []service.AgentOption `json:"items"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		if !payload.OK || len(payload.Items) != 2 {
			t.Fatalf("items = %+v", payload.Items)
		}
		foundWin := false
		for _, item := range payload.Items {
			if item.ID == "win-1" && item.Platform == "windows-amd64" {
				foundWin = true
			}
		}
		if !foundWin {
			t.Fatalf("win-1 missing platform in options: %+v", payload.Items)
		}
	})
}
