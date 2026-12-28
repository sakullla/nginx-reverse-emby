package http

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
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

func (s *stubServiceCenterForHandlers) ListPage(_ context.Context, query service.ServiceListQuery) (service.ServiceListPage, error) {
	items := make([]service.ServiceView, 0, len(s.views))
	for _, view := range s.views {
		if query.Visible != nil {
			ok, err := query.Visible(view)
			if err != nil {
				return service.ServiceListPage{}, err
			}
			if !ok {
				continue
			}
		}
		items = append(items, view)
	}
	return service.ServiceListPage{Items: items, Total: len(items), Page: 1, PageSize: len(items)}, nil
}

func (s *stubServiceCenterForHandlers) Create(_ context.Context, _ service.ServiceInput) (service.ServiceMutationResult, error) {
	return service.ServiceMutationResult{
		Service: service.ServiceView{Service: storage.Service{ID: 1, Kind: storage.ServiceKindWeb, Name: "created"}},
	}, nil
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

type recordingAuditStore struct {
	events []storage.AuditEventRow
}

func (r *recordingAuditStore) AppendAuditEvent(_ context.Context, row storage.AuditEventRow) error {
	r.events = append(r.events, row)
	return nil
}

func (r *recordingAuditStore) QueryAuditEvents(_ context.Context, _ storage.AuditEventFilter) (storage.AuditEventPage, error) {
	return storage.AuditEventPage{Events: r.events, Total: int64(len(r.events))}, nil
}

func TestPreflightAuditExemption(t *testing.T) {
	if action, kind, id, ok := classifyServiceAuditRoute("create", []string{"services", "preflight"}); ok || action != "" || kind != "" || id != "" {
		t.Fatalf("classifyServiceAuditRoute(preflight) = (%q,%q,%q,%v), want exempted", action, kind, id, ok)
	}

	auditStore := &recordingAuditStore{}
	center := &stubServiceCenterForHandlers{
		preflightResult: service.ServicePreflightResult{EntryAgentID: "local"},
	}
	deps := Dependencies{
		ServiceService: center,
		AuditStore:     auditStore,
	}

	preflightHandler := deps.withCRUDMutationAudit(http.HandlerFunc(deps.handleServicePreflight))
	req := httptest.NewRequest(http.MethodPost, "/panel-api/services/preflight", strings.NewReader(`{"kind":"web","entry_agent_id":"local","entry":{"frontend_url":"https://app.example.com"}}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	preflightHandler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("preflight status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if len(auditStore.events) != 0 {
		t.Fatalf("expected 0 audit events for read-only preflight, got %+v", auditStore.events)
	}

	// Positive control: POST /panel-api/services still records service.create.
	createHandler := deps.withCRUDMutationAudit(http.HandlerFunc(deps.handleServices))
	createReq := httptest.NewRequest(http.MethodPost, "/panel-api/services", strings.NewReader(`{"kind":"web","entry_agent_id":"local","entry":{"frontend_url":"https://app.example.com"}}`))
	createReq.Header.Set("Content-Type", "application/json")
	createRec := httptest.NewRecorder()
	createHandler.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", createRec.Code, createRec.Body.String())
	}
	if len(auditStore.events) != 1 || auditStore.events[0].Action != "service.create" {
		t.Fatalf("expected 1 service.create audit event, got %+v", auditStore.events)
	}
}

type stubServiceTrafficForHandlers struct {
	TrafficService
	lastRefs []service.ServiceTrafficRef
	results  map[int]service.ServiceTraffic
}

func (s *stubServiceTrafficForHandlers) ServiceTraffic(_ context.Context, refs []service.ServiceTrafficRef) (map[int]service.ServiceTraffic, error) {
	s.lastRefs = append([]service.ServiceTrafficRef(nil), refs...)
	return s.results, nil
}

func TestServicePageTrafficIncludesTCPUDPSecondaryEntryID(t *testing.T) {
	dualView := service.ServiceView{
		Service: storage.Service{
			ID:           10,
			Kind:         storage.ServiceKindPort,
			Name:         "Dual Game",
			EntryAgentID: "edge-a",
			Enabled:      true,
			Entry:        storage.ServiceEntryPoint{Protocol: storage.ServiceProtocolTCPUDP, ListenPort: 7777},
			State:        storage.ServiceState{SecondaryEntryID: 11},
		},
	}
	trafficStub := &stubServiceTrafficForHandlers{
		results: map[int]service.ServiceTraffic{
			10: {UsedBytes: 550, CycleStart: "2026-12-01T00:00:00Z", CycleEnd: "2027-01-01T00:00:00Z"},
		},
	}
	deps := Dependencies{
		Config:         config.Config{TrafficStatsEnabled: true},
		ServiceService: &stubServiceCenterForHandlers{views: map[int]service.ServiceView{10: dualView}},
		TrafficService: trafficStub,
	}

	req := httptest.NewRequest(http.MethodGet, "/panel-api/services", nil)
	rec := httptest.NewRecorder()
	deps.handleServices(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if len(trafficStub.lastRefs) != 1 {
		t.Fatalf("lastRefs = %+v, want 1", trafficStub.lastRefs)
	}
	ref := trafficStub.lastRefs[0]
	if ref.ServiceID != 10 || len(ref.EntryIDs) != 2 || ref.EntryIDs[0] != 10 || ref.EntryIDs[1] != 11 {
		t.Fatalf("ServiceTrafficRef = %+v, want ServiceID=10 EntryIDs=[10 11]", ref)
	}
	var payload struct {
		OK       bool `json:"ok"`
		Services []struct {
			ID      int                     `json:"id"`
			Traffic *service.ServiceTraffic `json:"traffic"`
		} `json:"services"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if !payload.OK || len(payload.Services) != 1 || payload.Services[0].Traffic == nil || payload.Services[0].Traffic.UsedBytes != 550 {
		t.Fatalf("response payload = %+v", payload)
	}
}

type stubAccessLogTaskService struct {
	TaskService
	dispatched []service.TaskCreateRequest
	responder  func(service.TaskCreateRequest) service.TaskRecord
	records    map[string]service.TaskRecord
}

func (s *stubAccessLogTaskService) CreateAndDispatchContext(_ context.Context, req service.TaskCreateRequest) (service.TaskRecord, error) {
	s.dispatched = append(s.dispatched, req)
	rec := s.responder(req)
	if rec.ID == "" {
		rec.ID = fmt.Sprintf("task-%d", len(s.dispatched))
	}
	if s.records == nil {
		s.records = map[string]service.TaskRecord{}
	}
	s.records[rec.ID] = rec
	return rec, nil
}

func (s *stubAccessLogTaskService) WaitForTask(_ context.Context, taskID string) (service.TaskRecord, error) {
	return s.records[taskID], nil
}

func TestTCPUDPVisibilityAndAccessLogExpansionNormalization(t *testing.T) {
	ctx := context.Background()
	store, err := storage.NewSQLiteStore(t.TempDir(), filepath.Join(t.TempDir(), "local-state.json"))
	if err != nil {
		t.Fatalf("NewSQLiteStore() error = %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	manager := authz.NewManager(store, authz.Options{})
	if err := manager.EnsureDefaults(ctx); err != nil {
		t.Fatal(err)
	}
	admin := authz.BootstrapActor()
	visibleGroup, err := manager.CreateResourceGroup(ctx, "visible-grp", "")
	if err != nil {
		t.Fatal(err)
	}
	hiddenGroup, err := manager.CreateResourceGroup(ctx, "hidden-grp", "")
	if err != nil {
		t.Fatal(err)
	}
	role, err := manager.CreateRole(ctx, "scoped-viewer", "", []string{authz.PermissionResourceRead})
	if err != nil {
		t.Fatal(err)
	}
	user, err := manager.CreateUser(ctx, "scoped-viewer-user", "", "correct-horse-battery", []string{role.ID})
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.GrantResourceGroup(ctx, admin, "user", user.ID, visibleGroup.ID); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveAgent(ctx, storage.AgentRow{ID: "edge-a", Name: "Edge A", AgentToken: "tok-a"}); err != nil {
		t.Fatal(err)
	}
	if err := manager.BindResource(ctx, admin, "agent", "edge-a", visibleGroup.ID); err != nil {
		t.Fatal(err)
	}
	if err := store.BindResource(ctx, storage.ResourceBindingRow{
		ID: "bind-vis-10", ResourceKind: "l4_rule", ResourceID: "edge-a:10", ResourceGroupID: visibleGroup.ID, UpdatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.BindResource(ctx, storage.ResourceBindingRow{
		ID: "bind-hid-20", ResourceKind: "l4_rule", ResourceID: "edge-a:20", ResourceGroupID: hiddenGroup.ID, UpdatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	login, err := manager.Login(ctx, user.Username, "correct-horse-battery")
	if err != nil {
		t.Fatal(err)
	}
	scopedActor, err := manager.AuthenticateSession(ctx, login.Token)
	if err != nil {
		t.Fatal(err)
	}

	visibleDual := service.ServiceView{
		Service: storage.Service{
			ID:           10,
			Kind:         storage.ServiceKindPort,
			Name:         "Visible Dual",
			EntryAgentID: "edge-a",
			Enabled:      true,
			Entry:        storage.ServiceEntryPoint{Protocol: storage.ServiceProtocolTCPUDP, ListenPort: 7777},
			State:        storage.ServiceState{SecondaryEntryID: 11},
		},
	}
	hiddenDual := service.ServiceView{
		Service: storage.Service{
			ID:           20,
			Kind:         storage.ServiceKindPort,
			Name:         "Hidden Dual",
			EntryAgentID: "edge-a",
			Enabled:      true,
			Entry:        storage.ServiceEntryPoint{Protocol: storage.ServiceProtocolTCPUDP, ListenPort: 8888},
			State:        storage.ServiceState{SecondaryEntryID: 21},
		},
	}

	taskStub := &stubAccessLogTaskService{}
	deps := Dependencies{
		AccessManager:  manager,
		ServiceService: &stubServiceCenterForHandlers{views: map[int]service.ServiceView{10: visibleDual, 20: hiddenDual}},
		TaskService:    taskStub,
	}

	scopedCtx := context.WithValue(ctx, actorContextKey{}, scopedActor)

	t.Run("visibleServiceIDSet includes SecondaryEntryID for visible tcp_udp service only", func(t *testing.T) {
		visible, restricted, err := deps.visibleServiceIDSet(scopedCtx)
		if err != nil {
			t.Fatalf("visibleServiceIDSet() error = %v", err)
		}
		if !restricted {
			t.Fatalf("expected restricted=true")
		}
		if _, ok := visible[10]; !ok {
			t.Fatalf("missing primary id 10 in visible=%v", visible)
		}
		if _, ok := visible[11]; !ok {
			t.Fatalf("missing secondary id 11 in visible=%v", visible)
		}
		if _, ok := visible[20]; ok {
			t.Fatalf("hidden primary id 20 should not be visible: %v", visible)
		}
		if _, ok := visible[21]; ok {
			t.Fatalf("hidden secondary id 21 should not be visible: %v", visible)
		}
	})

	t.Run("filtered query expands tcp_udp service_id to primary+secondary and normalizes UDP entries to owning service.ID", func(t *testing.T) {
		taskStub.dispatched = nil
		taskStub.responder = func(req service.TaskCreateRequest) service.TaskRecord {
			switch req.Payload["service_id"] {
			case 10:
				return service.TaskRecord{
					State: "completed",
					Result: map[string]any{
						"enabled": true,
						"total":   float64(1),
						"entries": []any{
							map[string]any{"timestamp": "2026-12-21T10:00:01Z", "protocol": "tcp", "rule_id": float64(10)},
						},
					},
				}
			case 11:
				return service.TaskRecord{
					State: "completed",
					Result: map[string]any{
						"enabled": true,
						"total":   float64(1),
						"entries": []any{
							map[string]any{"timestamp": "2026-12-21T10:00:02Z", "protocol": "udp", "service_id": float64(11), "rule_id": float64(11)},
						},
					},
				}
			default:
				t.Fatalf("unexpected service_id query payload: %+v", req.Payload)
				return service.TaskRecord{}
			}
		}

		req := httptest.NewRequest(http.MethodGet, "/panel-api/agents/edge-a/access-logs?service_id=10", nil).WithContext(scopedCtx)
		req.SetPathValue("agentID", "edge-a")
		rec := httptest.NewRecorder()
		deps.handleAgentAccessLogs(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
		if len(taskStub.dispatched) != 2 {
			t.Fatalf("expected 2 dispatched tasks for tcp_udp query, got %d (%+v)", len(taskStub.dispatched), taskStub.dispatched)
		}
		var payload struct {
			OK      bool             `json:"ok"`
			Total   int              `json:"total"`
			Entries []map[string]any `json:"entries"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		if !payload.OK || payload.Total != 2 || len(payload.Entries) != 2 {
			t.Fatalf("payload = %+v", payload)
		}
		// Newest-first merge: UDP entry (10:00:02Z) first, normalized to service_id=10.
		if payload.Entries[0]["protocol"] != "udp" || payload.Entries[0]["service_id"] != float64(10) {
			t.Fatalf("entries[0] = %+v, want udp normalized to service_id=10", payload.Entries[0])
		}
		if payload.Entries[1]["protocol"] != "tcp" || payload.Entries[1]["service_id"] != float64(10) {
			t.Fatalf("entries[1] = %+v, want tcp service_id=10", payload.Entries[1])
		}
	})

	t.Run("unfiltered query normalizes SecondaryEntryID and filters hidden tcp_udp entries", func(t *testing.T) {
		taskStub.dispatched = nil
		taskStub.responder = func(req service.TaskCreateRequest) service.TaskRecord {
			return service.TaskRecord{
				State: "completed",
				Result: map[string]any{
					"enabled": true,
					"total":   float64(4),
					"entries": []any{
						map[string]any{"timestamp": "2026-12-21T10:00:04Z", "protocol": "udp", "rule_id": float64(11)},
						map[string]any{"timestamp": "2026-12-21T10:00:03Z", "protocol": "tcp", "rule_id": float64(10)},
						map[string]any{"timestamp": "2026-12-21T10:00:02Z", "protocol": "udp", "service_id": float64(21)},
						map[string]any{"timestamp": "2026-12-21T10:00:01Z", "protocol": "tcp", "service_id": float64(20)},
					},
				},
			}
		}

		req := httptest.NewRequest(http.MethodGet, "/panel-api/agents/edge-a/access-logs", nil).WithContext(scopedCtx)
		req.SetPathValue("agentID", "edge-a")
		rec := httptest.NewRecorder()
		deps.handleAgentAccessLogs(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
		if len(taskStub.dispatched) != 1 {
			t.Fatalf("expected 1 task for unfiltered query, got %d", len(taskStub.dispatched))
		}
		var payload struct {
			OK      bool             `json:"ok"`
			Total   int              `json:"total"`
			Entries []map[string]any `json:"entries"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		if !payload.OK || payload.Total != 2 || len(payload.Entries) != 2 {
			t.Fatalf("payload = %+v, want 2 visible entries", payload)
		}
		for i, entry := range payload.Entries {
			if entry["service_id"] != float64(10) {
				t.Fatalf("entries[%d] = %+v, want service_id=10", i, entry)
			}
		}
	})

	t.Run("restricted caller cannot query hidden SecondaryEntryID", func(t *testing.T) {
		taskStub.dispatched = nil
		req := httptest.NewRequest(http.MethodGet, "/panel-api/agents/edge-a/access-logs?service_id=21", nil).WithContext(scopedCtx)
		req.SetPathValue("agentID", "edge-a")
		rec := httptest.NewRecorder()
		deps.handleAgentAccessLogs(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403 (body=%s)", rec.Code, rec.Body.String())
		}
		if len(taskStub.dispatched) != 0 {
			t.Fatalf("expected 0 dispatched tasks for forbidden query, got %d", len(taskStub.dispatched))
		}
	})
}

func TestHandleCertificatesPopulatesAgentNameWithVisibilityBoundary(t *testing.T) {
	ctx := context.Background()
	store, err := storage.NewSQLiteStore(t.TempDir(), filepath.Join(t.TempDir(), "local-state.json"))
	if err != nil {
		t.Fatalf("NewSQLiteStore() error = %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	manager := authz.NewManager(store, authz.Options{})
	if err := manager.EnsureDefaults(ctx); err != nil {
		t.Fatal(err)
	}
	admin := authz.BootstrapActor()
	visibleGroup, err := manager.CreateResourceGroup(ctx, "cert-visible", "")
	if err != nil {
		t.Fatal(err)
	}
	hiddenGroup, err := manager.CreateResourceGroup(ctx, "cert-hidden", "")
	if err != nil {
		t.Fatal(err)
	}
	role, err := manager.CreateRole(ctx, "cert-scoped-viewer", "", []string{authz.PermissionResourceRead})
	if err != nil {
		t.Fatal(err)
	}
	user, err := manager.CreateUser(ctx, "cert-scoped-user", "", "correct-horse-battery", []string{role.ID})
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.GrantResourceGroup(ctx, admin, "user", user.ID, visibleGroup.ID); err != nil {
		t.Fatal(err)
	}
	for _, agent := range []storage.AgentRow{
		{ID: "edge-a", Name: "Alpha Node", AgentToken: "tok-a"},
		{ID: "edge-b", Name: "Secret Node", AgentToken: "tok-b"},
	} {
		if err := store.SaveAgent(ctx, agent); err != nil {
			t.Fatal(err)
		}
	}
	if err := manager.BindResource(ctx, admin, "agent", "edge-a", visibleGroup.ID); err != nil {
		t.Fatal(err)
	}
	if err := manager.BindResource(ctx, admin, "agent", "edge-b", hiddenGroup.ID); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveManagedCertificates(ctx, []storage.ManagedCertificateRow{
		{ID: 1, Domain: "visible.example.com", Enabled: true, Scope: "domain", IssuerMode: "local_http01", TargetAgentIDs: `["edge-a"]`, Status: "active", AgentReports: `{}`, ACMEInfo: `{}`, Usage: "https", CertificateType: "acme", TagsJSON: `[]`, Revision: 1},
		{ID: 2, Domain: "hidden.example.com", Enabled: true, Scope: "domain", IssuerMode: "local_http01", TargetAgentIDs: `["edge-b"]`, Status: "active", AgentReports: `{}`, ACMEInfo: `{}`, Usage: "https", CertificateType: "acme", TagsJSON: `[]`, Revision: 1},
	}); err != nil {
		t.Fatal(err)
	}
	if err := manager.BindResource(ctx, admin, "certificate", "1", visibleGroup.ID); err != nil {
		t.Fatal(err)
	}
	if err := manager.BindResource(ctx, admin, "certificate", "2", hiddenGroup.ID); err != nil {
		t.Fatal(err)
	}
	login, err := manager.Login(ctx, user.Username, "correct-horse-battery")
	if err != nil {
		t.Fatal(err)
	}
	scopedActor, err := manager.AuthenticateSession(ctx, login.Token)
	if err != nil {
		t.Fatal(err)
	}
	scopedCtx := context.WithValue(ctx, actorContextKey{}, scopedActor)

	cfg := config.Config{EnableLocalAgent: true, LocalAgentID: "local", LocalAgentName: "Local Node"}
	deps := Dependencies{
		Config:             cfg,
		AccessManager:      manager,
		CertificateService: service.NewCertificateService(cfg, store),
	}

	t.Run("non-paged global list populates agent_name and hides unauthorized node certificates", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/panel-api/certificates", nil).WithContext(scopedCtx)
		rec := httptest.NewRecorder()
		deps.handleGlobalCertificates(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "Secret Node") {
			t.Fatalf("response leaked unauthorized agent_name: %s", rec.Body.String())
		}
		var payload struct {
			OK           bool                         `json:"ok"`
			Certificates []service.ManagedCertificate `json:"certificates"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		if !payload.OK || len(payload.Certificates) != 1 {
			t.Fatalf("certificates = %+v, want only cert #1", payload.Certificates)
		}
		cert := payload.Certificates[0]
		if cert.ID != 1 || cert.AgentID != "edge-a" || cert.AgentName != "Alpha Node" {
			t.Fatalf("cert = %+v, want ID=1 AgentID=edge-a AgentName=Alpha Node", cert)
		}
	})

	t.Run("non-paged agent list populates agent_name", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/panel-api/agents/edge-a/certificates", nil).WithContext(scopedCtx)
		req.SetPathValue("agentID", "edge-a")
		rec := httptest.NewRecorder()
		deps.handleCertificates(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
		var payload struct {
			OK           bool                         `json:"ok"`
			Certificates []service.ManagedCertificate `json:"certificates"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		if !payload.OK || len(payload.Certificates) != 1 {
			t.Fatalf("certificates = %+v, want only cert #1", payload.Certificates)
		}
		cert := payload.Certificates[0]
		if cert.ID != 1 || cert.AgentID != "edge-a" || cert.AgentName != "Alpha Node" {
			t.Fatalf("cert = %+v, want ID=1 AgentID=edge-a AgentName=Alpha Node", cert)
		}
	})

	t.Run("non-paged unauthorized agent list hides certificates and agent_name", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/panel-api/agents/edge-b/certificates", nil).WithContext(scopedCtx)
		req.SetPathValue("agentID", "edge-b")
		rec := httptest.NewRecorder()
		deps.handleCertificates(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "Secret Node") {
			t.Fatalf("response leaked unauthorized agent_name: %s", rec.Body.String())
		}
		var payload struct {
			OK           bool                         `json:"ok"`
			Certificates []service.ManagedCertificate `json:"certificates"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		if !payload.OK || len(payload.Certificates) != 0 {
			t.Fatalf("certificates = %+v, want empty", payload.Certificates)
		}
	})
}
