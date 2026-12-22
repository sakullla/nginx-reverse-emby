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

// The service center on the real NewRouter: deleted rule routes, list
// filters/paging/sort/counts, preview without persistence, the 202 mutation
// envelope and idempotent replay, per-item batch authorization, diagnose
// and cutover endpoints, node authorization before probes, and audit
// action names.
func TestServiceCenterRouterContract(t *testing.T) {
	h := newServiceRouterHarness(t)
	visibleSession := &recordingTaskSession{tasks: h.tasks, agentID: "edge-v"}
	edgeSession := &recordingTaskSession{tasks: h.tasks, agentID: "edge-r"}
	for _, reg := range []service.TaskSessionRegistration{
		{AgentID: "edge-v", SessionID: "sess-edge-v", Session: visibleSession},
		{AgentID: "edge-r", SessionID: "sess-edge-r", Session: edgeSession},
	} {
		if err := h.tasks.RegisterSession(reg); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("rule routes are gone", func(t *testing.T) {
		for _, route := range []struct{ method, path string }{
			{http.MethodGet, "/panel-api/agents/local/rules"},
			{http.MethodPost, "/panel-api/agents/local/rules"},
			{http.MethodGet, "/panel-api/agents/local/rules/1"},
			{http.MethodPost, "/panel-api/agents/local/rules/1/diagnose"},
			{http.MethodGet, "/panel-api/agents/local/l4-rules"},
			{http.MethodGet, "/panel-api/http-rules"},
			{http.MethodGet, "/panel-api/l4-rules"},
			{http.MethodGet, "/panel-api/rules"},
			{http.MethodGet, "/panel-api/access-services"},
		} {
			if code, _ := h.do(route.method, route.path, nil, nil); code != http.StatusNotFound {
				t.Errorf("%s %s = %d, want 404", route.method, route.path, code)
			}
		}
	})

	t.Run("preview does not persist", func(t *testing.T) {
		code, body := h.do(http.MethodPost, "/panel-api/services/preview", webServiceBody("Preview", "edge-v", "http://preview.example.com"), nil)
		if code != http.StatusOK || body["preview"] == nil {
			t.Fatalf("preview = %d %v", code, body)
		}
		if _, body := h.do(http.MethodGet, "/panel-api/services", nil, nil); body["total"] != float64(0) {
			t.Fatalf("preview persisted a service: %v", body)
		}
		if h.auditCount("service.preview") != 0 {
			t.Fatal("preview was audited as a write")
		}
	})

	var mediaID int
	t.Run("create returns the 202 envelope and replays", func(t *testing.T) {
		headers := map[string]string{"Idempotency-Key": "create-media-1"}
		code, body := h.do(http.MethodPost, "/panel-api/services", webServiceBody("Media", "edge-v", "http://media.example.com", "media"), headers)
		if code != http.StatusAccepted {
			t.Fatalf("create = %d %v", code, body)
		}
		for _, field := range []string{"operation_id", "status_url", "desired_revision", "agents", "service"} {
			if _, ok := body[field]; !ok {
				t.Fatalf("envelope lacks %s: %v", field, body)
			}
		}
		if body["replayed"] != false {
			t.Fatalf("first create replayed: %v", body)
		}
		created, _ := body["service"].(map[string]any)
		mediaID = int(created["id"].(float64))
		code, replay := h.do(http.MethodPost, "/panel-api/services", webServiceBody("Media", "edge-v", "http://media.example.com", "media"), headers)
		if code != http.StatusAccepted || replay["replayed"] != true || replay["operation_id"] != body["operation_id"] {
			t.Fatalf("replay = %d %v", code, replay)
		}
		if replayed, _ := replay["service"].(map[string]any); replayed == nil || int(replayed["id"].(float64)) != mediaID {
			t.Fatalf("replay service = %v", replay["service"])
		}
		code, conflict := h.do(http.MethodPost, "/panel-api/services", webServiceBody("Media again", "edge-v", "http://media.example.com"), nil)
		if code != http.StatusConflict || conflict["code"] != "service_conflict" {
			t.Fatalf("duplicate entry = %d %v", code, conflict)
		}
	})

	var hiddenID int
	t.Run("seed more services", func(t *testing.T) {
		if code, body := h.do(http.MethodPost, "/panel-api/services", webServiceBody("Books", "edge-v", "http://books.example.com", "media", "books"), nil); code != http.StatusAccepted {
			t.Fatalf("create books = %d %v", code, body)
		}
		port := map[string]any{
			"kind": "port", "name": "SSH", "entry_agent_id": "edge-v",
			"entry":    map[string]any{"protocol": "tcp", "listen_port": 2222},
			"backends": []map[string]any{{"host": "10.0.0.5", "port": 22}},
			"routing":  map[string]any{"path_mode": "direct"},
		}
		if code, body := h.do(http.MethodPost, "/panel-api/services", port, nil); code != http.StatusAccepted {
			t.Fatalf("create port = %d %v", code, body)
		}
		code, body := h.do(http.MethodPost, "/panel-api/services", webServiceBody("Hidden", "edge-r", "http://hidden.example.com"), nil)
		if code != http.StatusAccepted {
			t.Fatalf("create on edge-r = %d %v", code, body)
		}
		hiddenID = int(body["service"].(map[string]any)["id"].(float64))
	})

	names := func(body map[string]any) []string {
		out := []string{}
		items, _ := body["services"].([]any)
		for _, item := range items {
			out = append(out, item.(map[string]any)["name"].(string))
		}
		return out
	}
	t.Run("list filters, pages, sorts and counts", func(t *testing.T) {
		// Counts follow every filter except kind (R13).
		for _, tc := range []struct {
			query          string
			names          string
			total          float64
			all, web, port float64
		}{
			{"kind=web&sort=name", "Books,Hidden,Media", 3, 4, 3, 1},
			{"kind=port", "SSH", 1, 4, 3, 1},
			{"tag=books", "Books", 1, 1, 1, 0},
			{"q=media.example", "Media", 1, 1, 1, 0},
			{"agent_id=edge-r", "Hidden", 1, 1, 1, 0},
			{"agentId=edge-r", "Hidden", 1, 1, 1, 0},
			{"via_agent_id=edge-v&sort=name", "Books,Media,SSH", 3, 3, 2, 1},
			{"agent_id=edge-v&kind=web&sort=name", "Books,Media", 2, 3, 2, 1},
			{"kind=web&sort=name&page=2&page_size=2", "Media", 3, 4, 3, 1},
			{"kind=web&page=9&page_size=2", "", 3, 4, 3, 1},
			{"q=nothing-matches", "", 0, 0, 0, 0},
		} {
			code, body := h.do(http.MethodGet, "/panel-api/services?"+tc.query, nil, nil)
			if code != http.StatusOK || strings.Join(names(body), ",") != tc.names || body["total"] != tc.total {
				t.Fatalf("%s = %d names %v total %v", tc.query, code, names(body), body["total"])
			}
			counts, _ := body["counts"].(map[string]any)
			if counts["all"] != tc.all || counts["web"] != tc.web || counts["port"] != tc.port {
				t.Fatalf("%s counts = %v, want all=%v web=%v port=%v", tc.query, counts, tc.all, tc.web, tc.port)
			}
			if _, present := body["facets"]; present {
				t.Fatalf("%s returned facets without facets=tags", tc.query)
			}
		}
	})

	t.Run("tag facets follow every filter except tag", func(t *testing.T) {
		code, body := h.do(http.MethodGet, "/panel-api/services?facets=tags&tag=books&agent_id=edge-v", nil, nil)
		if code != http.StatusOK || strings.Join(names(body), ",") != "Books" {
			t.Fatalf("facets list = %d %v", code, body)
		}
		facets, _ := body["facets"].(map[string]any)
		tags, _ := facets["tags"].(map[string]any)
		if len(tags) != 2 || tags["media"] != float64(2) || tags["books"] != float64(1) {
			t.Fatalf("tag facets = %v, want media=2 books=1", facets)
		}
	})

	t.Run("restricted list sees only its nodes with the same count semantics", func(t *testing.T) {
		code, body := h.do(http.MethodGet, "/panel-api/services?kind=port", nil, h.restricted())
		if code != http.StatusOK || strings.Join(names(body), ",") != "SSH" {
			t.Fatalf("restricted list = %d %v", code, body)
		}
		counts, _ := body["counts"].(map[string]any)
		if counts["all"] != float64(3) || counts["web"] != float64(2) || counts["port"] != float64(1) {
			t.Fatalf("restricted counts = %v, want every visible service by kind", counts)
		}
		if code, _ := h.do(http.MethodGet, "/panel-api/services/"+strconv.Itoa(hiddenID), nil, h.restricted()); code != http.StatusNotFound && code != http.StatusForbidden {
			t.Fatalf("restricted get of a hidden service = %d", code)
		}
	})

	t.Run("nodes are authorized before probes", func(t *testing.T) {
		// Auto path with a public backend and distinct nodes probes from
		// the entry node; a hidden node as entry or as service side must be
		// refused before anything is dispatched.
		probeBody := func(entry, serviceAgent string) map[string]any {
			body := webServiceBody("Probe", entry, "http://probe-"+entry+".example.com")
			body["service_agent_id"] = serviceAgent
			body["backends"] = []map[string]any{{"url": "http://203.0.113.10:8096"}}
			body["routing"] = map[string]any{"path_mode": "auto"}
			return body
		}
		dispatched := func() int { return len(edgeSession.sent()) + len(visibleSession.sent()) }
		before := dispatched()
		for _, body := range []map[string]any{probeBody("edge-r", "edge-v"), probeBody("edge-v", "edge-r")} {
			for _, path := range []string{"/panel-api/services/preview", "/panel-api/services"} {
				code, response := h.do(http.MethodPost, path, body, h.restricted())
				if code != http.StatusForbidden {
					t.Fatalf("restricted %s entry %v service %v = %d %v", path, body["entry_agent_id"], body["service_agent_id"], code, response)
				}
			}
		}
		if after := dispatched(); after != before {
			t.Fatalf("tasks dispatched before authorization: edge-r %v edge-v %v", edgeSession.sent(), visibleSession.sent())
		}
		// The same request from an administrator does probe the entry node.
		if code, body := h.do(http.MethodPost, "/panel-api/services/preview", probeBody("edge-r", "edge-v"), nil); code != http.StatusOK {
			t.Fatalf("admin auto preview = %d %v", code, body)
		}
		if dispatched() == before {
			t.Fatal("admin auto preview dispatched no probe; the restricted check proves nothing")
		}
	})

	t.Run("batch authorizes every item", func(t *testing.T) {
		code, body := h.do(http.MethodPost, "/panel-api/services/batch", map[string]any{"action": "disable", "ids": []int{mediaID, hiddenID}}, h.restricted())
		if code != http.StatusForbidden && code != http.StatusNotFound {
			t.Fatalf("restricted batch with a hidden item = %d %v", code, body)
		}
		_, media := h.do(http.MethodGet, "/panel-api/services/"+strconv.Itoa(mediaID), nil, nil)
		if service, _ := media["service"].(map[string]any); service["enabled"] != true {
			t.Fatalf("refused batch changed a visible item: %v", service)
		}
		code, body = h.do(http.MethodPost, "/panel-api/services/batch", map[string]any{"action": "disable", "ids": []int{mediaID}, "versions": map[int]any{mediaID: media["service"].(map[string]any)["version"]}}, h.restricted())
		batch, _ := body["batch"].(map[string]any)
		items, _ := batch["items"].([]any)
		if code != http.StatusOK || len(items) != 1 || items[0].(map[string]any)["ok"] != true {
			t.Fatalf("restricted batch of a visible item = %d %v", code, body)
		}
	})

	t.Run("diagnose dispatches to the entry node", func(t *testing.T) {
		before := len(edgeSession.sent())
		code, body := h.do(http.MethodPost, "/panel-api/services/"+strconv.Itoa(hiddenID)+"/diagnose", nil, nil)
		if code != http.StatusAccepted || body["task_id"] == nil {
			t.Fatalf("diagnose = %d %v", code, body)
		}
		if sent := edgeSession.sent(); len(sent) != before+1 {
			t.Fatalf("diagnose tasks = %v", sent[before:])
		}
		if code, _ := h.do(http.MethodPost, "/panel-api/services/"+strconv.Itoa(hiddenID)+"/diagnose", nil, h.restricted()); code != http.StatusForbidden && code != http.StatusNotFound {
			t.Fatalf("restricted diagnose of a hidden service = %d", code)
		}
	})

	t.Run("cutover endpoints", func(t *testing.T) {
		ctx := context.Background()
		stored, found, err := h.store.GetService(ctx, hiddenID)
		if err != nil || !found {
			t.Fatalf("hidden service found=%v err=%v", found, err)
		}
		if code, body := h.do(http.MethodPost, "/panel-api/services/"+strconv.Itoa(hiddenID)+"/cutover/complete", nil, map[string]string{"If-Match": stored.ConfigVersion}); code != http.StatusConflict {
			t.Fatalf("complete without a cutover = %d %v", code, body)
		}
		previous := stored
		previous.State = storage.ServiceState{}
		moved := stored
		moved.EntryAgentID = "edge-v"
		moved.State.Cutover = &storage.ServiceCutover{Mode: "parallel", Previous: &storage.ServiceCutoverEntry{
			EntryToken: stored.EntryToken, Revision: stored.Revision, Config: previous,
		}}
		if err := h.store.SaveService(ctx, moved); err != nil {
			t.Fatal(err)
		}
		moved, _, err = h.store.GetService(ctx, hiddenID)
		if err != nil {
			t.Fatal(err)
		}
		code, body := h.do(http.MethodPost, "/panel-api/services/"+strconv.Itoa(hiddenID)+"/cutover/cancel", nil, map[string]string{"If-Match": moved.ConfigVersion})
		if code != http.StatusAccepted && code != http.StatusOK {
			t.Fatalf("cancel cutover = %d %v", code, body)
		}
		restored, _, _ := h.store.GetService(ctx, hiddenID)
		if restored.State.Cutover != nil || restored.EntryAgentID != "edge-r" {
			t.Fatalf("cancel did not restore the previous entry: entry %q cutover %+v", restored.EntryAgentID, restored.State.Cutover)
		}
	})

	t.Run("restricted list includes attention count and status=attention filter", func(t *testing.T) {
		ctx := context.Background()
		allAgents, err := h.store.ListAgents(ctx)
		if err != nil {
			t.Fatalf("list agents: %v", err)
		}
		origAgents := map[string]storage.AgentRow{}
		for _, row := range allAgents {
			if row.ID != "edge-v" && row.ID != "edge-r" {
				continue
			}
			origAgents[row.ID] = row
			row.LastApplyRevision = 9999
			row.LastApplyStatus = "failed"
			row.LastApplyMessage = "simulated apply failure"
			if err := h.store.SaveAgent(ctx, row); err != nil {
				t.Fatal(err)
			}
		}
		if len(origAgents) != 2 {
			t.Fatalf("expected edge-v and edge-r in store, got %d", len(origAgents))
		}
		defer func() {
			for _, row := range origAgents {
				_ = h.store.SaveAgent(ctx, row)
			}
		}()

		// Restricted actor has 3 visible services on edge-v (mediaID is disabled by the earlier batch test,
		// so 2 enabled services fail apply; hidden edge-r is excluded).
		code, body := h.do(http.MethodGet, "/panel-api/services", nil, h.restricted())
		if code != http.StatusOK {
			t.Fatalf("restricted list = %d %v", code, body)
		}
		counts, _ := body["counts"].(map[string]any)
		if got, _ := counts["attention"].(float64); got != 2 {
			t.Fatalf("restricted counts.attention = %v, want 2 (counts=%v)", counts["attention"], counts)
		}

		code, body = h.do(http.MethodGet, "/panel-api/services?status=attention", nil, h.restricted())
		if code != http.StatusOK {
			t.Fatalf("restricted list status=attention = %d %v", code, body)
		}
		items, _ := body["services"].([]any)
		if len(items) != 2 {
			t.Fatalf("restricted status=attention services len = %d, want 2 (body=%v)", len(items), body)
		}

		// Admin sees the 2 visible failed services on edge-v plus the hidden failed service on edge-r.
		code, body = h.do(http.MethodGet, "/panel-api/services", nil, nil)
		if code != http.StatusOK {
			t.Fatalf("admin list = %d %v", code, body)
		}
		adminCounts, _ := body["counts"].(map[string]any)
		if got, _ := adminCounts["attention"].(float64); got != 3 {
			t.Fatalf("admin counts.attention = %v, want 3 (counts=%v)", adminCounts["attention"], adminCounts)
		}
	})

	t.Run("audit action names", func(t *testing.T) {
		for _, action := range []string{"service.create", "service.batch", "service.diagnose", "service.cutover"} {
			if h.auditCount(action) == 0 {
				t.Errorf("no %s audit event", action)
			}
		}
		for _, legacy := range []string{"rule.create", "http_rule.create", "service.preview"} {
			if h.auditCount(legacy) != 0 {
				t.Errorf("unexpected %s audit event", legacy)
			}
		}
	})
}
