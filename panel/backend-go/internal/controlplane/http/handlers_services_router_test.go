package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

// recordingTaskSession completes every task it receives and records it.
type recordingTaskSession struct {
	tasks   *service.TaskService
	agentID string
	mu      sync.Mutex
	types   []string
}

func (s *recordingTaskSession) SendTask(env service.TaskEnvelope) error {
	s.mu.Lock()
	s.types = append(s.types, env.Type)
	s.mu.Unlock()
	go func() {
		_ = s.tasks.ApplyUpdate(context.Background(), service.TaskUpdateInput{
			AgentID: s.agentID, TaskID: env.ID, State: "completed",
			Result: map[string]any{"status": "connected", "reachable": true},
		})
	}()
	return nil
}

func (s *recordingTaskSession) Close() error { return nil }

func (s *recordingTaskSession) sent() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.types...)
}

type serviceRouterHarness struct {
	t       *testing.T
	handler http.Handler
	store   *storage.SQLiteStore
	tasks   *service.TaskService
	session string
}

func (h serviceRouterHarness) do(method, path string, body any, headers map[string]string) (int, map[string]any) {
	h.t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			h.t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	if req.Header.Get("X-Panel-Session") == "" {
		req.Header.Set("X-Panel-Token", "panel-admin-secret-token-123")
	}
	rec := httptest.NewRecorder()
	h.handler.ServeHTTP(rec, req)
	decoded := map[string]any{}
	if rec.Body.Len() > 0 {
		_ = json.Unmarshal(rec.Body.Bytes(), &decoded)
	}
	return rec.Code, decoded
}

func (h serviceRouterHarness) restricted() map[string]string {
	return map[string]string{"X-Panel-Session": h.session}
}

func (h serviceRouterHarness) auditCount(action string) int {
	h.t.Helper()
	page, err := h.store.QueryAuditEvents(context.Background(), storage.AuditEventFilter{Action: action, Limit: 500})
	if err != nil {
		h.t.Fatal(err)
	}
	return int(page.Total)
}

func webServiceBody(name, agentID, frontend string, tags ...string) map[string]any {
	if tags == nil {
		tags = []string{}
	}
	return map[string]any{
		"kind": "web", "name": name, "entry_agent_id": agentID,
		"entry":    map[string]any{"frontend_url": frontend},
		"backends": []map[string]any{{"url": "http://127.0.0.1:8096"}},
		"routing":  map[string]any{"path_mode": "direct"},
		"tags":     tags,
	}
}

// newServiceRouterHarness builds the real router (router-owned service
// center) with a remote node "edge-r" in a resource group the restricted
// user cannot use, while "edge-v" is in the user's group.
func newServiceRouterHarness(t *testing.T) serviceRouterHarness {
	t.Helper()
	if testing.Short() {
		t.Skip("router scenarios on SQLite run in the full test tier")
	}
	handler, store, tasks := newT7TestRouter(t, "", nil)
	ctx := context.Background()
	for _, id := range []string{"edge-v", "edge-r"} {
		if err := store.SaveAgent(ctx, storage.AgentRow{
			ID: id, Name: id, AgentToken: id + "-token", LastSeenAt: time.Now().UTC().Format(time.RFC3339),
			CapabilitiesJSON: `["http_rules","l4","service_snapshot_v2"]`,
		}); err != nil {
			t.Fatal(err)
		}
	}
	manager := authz.NewManager(store, authz.Options{})
	visible, err := manager.CreateResourceGroup(ctx, "visible-group", "")
	if err != nil {
		t.Fatal(err)
	}
	hidden, err := manager.CreateResourceGroup(ctx, "hidden-group", "")
	if err != nil {
		t.Fatal(err)
	}
	role, err := manager.CreateRole(ctx, "service-writer", "", []string{authz.PermissionResourceRead, authz.PermissionResourceWrite})
	if err != nil {
		t.Fatal(err)
	}
	user, err := manager.CreateUser(ctx, "scoped-services", "", "correct-horse-battery", []string{role.ID})
	if err != nil {
		t.Fatal(err)
	}
	admin := authz.BootstrapActor()
	if err := manager.GrantResourceGroup(ctx, admin, "user", user.ID, visible.ID); err != nil {
		t.Fatal(err)
	}
	if err := manager.BindResource(ctx, admin, "agent", "edge-v", visible.ID); err != nil {
		t.Fatalf("bind edge-v: %v", err)
	}
	if err := manager.BindResource(ctx, admin, "agent", "edge-r", hidden.ID); err != nil {
		t.Fatalf("bind edge-r: %v", err)
	}
	login, err := manager.Login(ctx, user.Username, "correct-horse-battery")
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	return serviceRouterHarness{t: t, handler: handler, store: store, tasks: tasks, session: login.Token}
}

func TestServicePreviewPublishAndReplay(t *testing.T) {
	h := newServiceRouterHarness(t)
	input := webServiceBody("Media", "edge-v", "http://media.example.com")
	if code, body := h.do(http.MethodPost, "/panel-api/services/preview", input, nil); code != http.StatusOK || body["preview"] == nil {
		t.Fatalf("preview = %d %v", code, body)
	}
	if _, body := h.do(http.MethodGet, "/panel-api/services", nil, nil); body["total"] != float64(0) || h.auditCount("service.preview") != 0 {
		t.Fatalf("preview persisted a service or generated a mutation audit: %v", body)
	}
	headers := map[string]string{"Idempotency-Key": "create-media-1"}
	code, created := h.do(http.MethodPost, "/panel-api/services", input, headers)
	if code != http.StatusAccepted || created["replayed"] != false || created["operation_id"] == nil || created["status_url"] == nil || created["desired_revision"] == nil {
		t.Fatalf("publish = %d %v", code, created)
	}
	code, replay := h.do(http.MethodPost, "/panel-api/services", input, headers)
	if code != http.StatusAccepted || replay["replayed"] != true || replay["operation_id"] != created["operation_id"] ||
		replay["service"].(map[string]any)["id"] != created["service"].(map[string]any)["id"] {
		t.Fatalf("replay = %d %v", code, replay)
	}
	if code, body := h.do(http.MethodPost, "/panel-api/services", input, nil); code != http.StatusConflict || body["code"] != "service_conflict" {
		t.Fatalf("unkeyed duplicate = %d %v", code, body)
	}
	if _, body := h.do(http.MethodGet, "/panel-api/services", nil, nil); body["total"] != float64(1) || h.auditCount("service.create") == 0 {
		t.Fatalf("expected one published service with a creation audit: %v", body)
	}
}

func (h serviceRouterHarness) publishWeb(name, node string) int {
	h.t.Helper()
	input := webServiceBody(name, node, "http://"+strings.ToLower(name)+".example.com")
	code, body := h.do(http.MethodPost, "/panel-api/services", input, nil)
	if code != http.StatusAccepted {
		h.t.Fatalf("publish %s: %d %v", name, code, body)
	}
	return int(body["service"].(map[string]any)["id"].(float64))
}

func TestRestrictedServiceBatchAndAttentionCounts(t *testing.T) {
	h := newServiceRouterHarness(t)
	visible := h.publishWeb("Media", "edge-v")
	remaining := h.publishWeb("Books", "edge-v")
	hidden := h.publishWeb("Hidden", "edge-r")
	path := "/panel-api/services/" + strconv.Itoa(visible)
	batch := map[string]any{"action": "disable", "ids": []int{visible, hidden}}
	code, body := h.do(http.MethodPost, "/panel-api/services/batch", batch, h.restricted())
	if code != http.StatusForbidden && code != http.StatusNotFound {
		t.Fatalf("mixed-scope batch = %d %v", code, body)
	}
	_, detail := h.do(http.MethodGet, path, nil, h.restricted())
	media := detail["service"].(map[string]any)
	if media["enabled"] != true {
		t.Fatalf("refused batch disabled the visible service: %v", media)
	}
	batch["ids"] = []int{visible}
	batch["versions"] = map[int]any{visible: media["version"]}
	code, body = h.do(http.MethodPost, "/panel-api/services/batch", batch, h.restricted())
	if code != http.StatusOK || h.auditCount("service.batch") == 0 {
		t.Fatalf("visible batch = %d %v", code, body)
	}
	if _, detail = h.do(http.MethodGet, path, nil, h.restricted()); detail["service"].(map[string]any)["enabled"] != false {
		t.Fatal("authorized batch did not disable the selected service")
	}

	// Only enabled services on nodes visible to this user should be counted.
	agents, err := h.store.ListAgents(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range agents {
		if row.ID != "edge-v" && row.ID != "edge-r" {
			continue
		}
		row.LastApplyRevision = 9999
		row.LastApplyStatus = "failed"
		row.LastApplyMessage = "simulated apply failure"
		if err := h.store.SaveAgent(t.Context(), row); err != nil {
			t.Fatal(err)
		}
	}
	code, body = h.do(http.MethodGet, "/panel-api/services?status=attention&page_size=1", nil, h.restricted())
	items, _ := body["services"].([]any)
	if code != http.StatusOK || body["total"] != float64(1) || len(items) != 1 || items[0].(map[string]any)["id"] != float64(remaining) ||
		body["counts"].(map[string]any)["attention"] != float64(1) {
		t.Fatalf("restricted attention list = %d %v", code, body)
	}
	if _, admin := h.do(http.MethodGet, "/panel-api/services", nil, nil); admin["counts"].(map[string]any)["attention"] != float64(2) {
		t.Fatalf("administrator counts = %v", admin["counts"])
	}
}

func TestServiceProbeAndDiagnosisCheckNodeAccessBeforeDispatch(t *testing.T) {
	h := newServiceRouterHarness(t)
	entry := &recordingTaskSession{tasks: h.tasks, agentID: "edge-r"}
	target := &recordingTaskSession{tasks: h.tasks, agentID: "edge-v"}
	for _, session := range []*recordingTaskSession{entry, target} {
		if err := h.tasks.RegisterSession(service.TaskSessionRegistration{AgentID: session.agentID, SessionID: "sess-" + session.agentID, Session: session}); err != nil {
			t.Fatal(err)
		}
	}
	id := h.publishWeb("Hidden", "edge-r")
	diagnose := "/panel-api/services/" + strconv.Itoa(id) + "/diagnose"
	input := webServiceBody("Probe", "edge-r", "http://probe.example.com")
	input["service_agent_id"] = "edge-v"
	input["backends"] = []map[string]any{{"url": "http://203.0.113.10:8096"}}
	input["routing"] = map[string]any{"path_mode": "auto"}
	if code, body := h.do(http.MethodPost, "/panel-api/services/preview", input, h.restricted()); code != http.StatusForbidden {
		t.Fatalf("restricted preview = %d %v", code, body)
	}
	if code, _ := h.do(http.MethodPost, diagnose, nil, h.restricted()); code != http.StatusForbidden && code != http.StatusNotFound {
		t.Fatalf("restricted diagnosis = %d", code)
	}
	if len(entry.sent())+len(target.sent()) != 0 {
		t.Fatal("restricted requests sent tasks to a node")
	}
	if code, body := h.do(http.MethodPost, "/panel-api/services/preview", input, nil); code != http.StatusOK || len(entry.sent()) == 0 {
		t.Fatalf("admin preview = %d %v, tasks = %v", code, body, entry.sent())
	}
	before := len(entry.sent())
	if code, body := h.do(http.MethodPost, diagnose, nil, nil); code != http.StatusAccepted || body["task_id"] == nil || len(entry.sent()) != before+1 || h.auditCount("service.diagnose") == 0 {
		t.Fatalf("admin diagnosis = %d %v, tasks = %v", code, body, entry.sent())
	}
}
