//go:build integration

package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	m "github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/mcpserver"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/testutil"
)

type mcpAuthorization string

func (a mcpAuthorization) RoundTrip(r *http.Request) (*http.Response, error) {
	req := r.Clone(r.Context())
	req.Header.Set("Authorization", "Bearer "+string(a))
	return http.DefaultTransport.RoundTrip(req)
}

func TestIntegrationMCPEmbeddedAgent(t *testing.T) {
	cfg := config.Default()
	cfg.DataDir = testutil.WritableDataDir(t)
	t.Setenv("PANEL_BOOTSTRAP_TOKEN_ENABLED", "true")
	cfg.ListenAddr = "127.0.0.1:0"
	cfg.DatabaseDriver = "sqlite"
	cfg.EnableLocalAgent = true
	cfg.PanelToken = rand.Text()
	cfg.RegisterToken = rand.Text()
	cfg.HeartbeatInterval = time.Second
	// Upgrade a pre-service-center installation with an offline v2 node.
	seed, err := storage.NewConfiguredStore(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := seed.SaveAgent(t.Context(), storage.AgentRow{
		ID: "offline", Name: "offline", AgentToken: rand.Text(), CapabilitiesJSON: `["http_rules","l4","service_snapshot_v2"]`, DesiredRevision: 2,
	}); err != nil {
		seed.Close()
		t.Fatal(err)
	}
	err = seed.InsertLegacyRuleRows(t.Context(), []storage.HTTPRuleRow{{
		ID: 3, AgentID: "offline", FrontendURL: "http://private.example.com", BackendsJSON: `[{"url":"http://127.0.0.1:8096"}]`, Enabled: true, Revision: 2,
	}}, nil)
	if closeErr := seed.Close(); closeErr != nil || err != nil {
		t.Fatalf("seed: %v %v", err, closeErr)
	}
	if err := initializeControlPlane(t.Context(), cfg); err != nil {
		t.Fatal(err)
	}
	start := func() (*httptest.Server, func()) {
		rt, err := newControlPlaneRuntime(cfg, log.New(io.Discard, "", 0), nil)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		stopped := make(chan error, 1)
		go func() { stopped <- rt.runLocalAgent(ctx) }()
		server := httptest.NewServer(rt.handler)
		return server, func() {
			server.Close()
			cancel()
			select {
			case <-stopped:
			case <-time.After(10 * time.Second):
				t.Error("local agent shutdown timeout")
			}
			if err := rt.cleanup(); err != nil {
				t.Error(err)
			}
		}
	}
	server, stop := start()
	defer func() { stop() }()
	admin := func(method, path string, input any, version ...string) map[string]any {
		t.Helper()
		data, _ := json.Marshal(input)
		req, _ := http.NewRequestWithContext(t.Context(), method, server.URL+"/panel-api/"+path, bytes.NewReader(data))
		req.Header.Set("X-Panel-Token", cfg.PanelToken)
		req.Header.Set("Content-Type", "application/json")
		if len(version) > 0 {
			req.Header.Set("If-Match", version[0])
		}
		resp, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var result map[string]any
		if json.NewDecoder(resp.Body).Decode(&result) != nil || resp.StatusCode >= 300 {
			t.Fatalf("admin %s: %d %v", path, resp.StatusCode, result["error"])
		}
		return result
	}
	admin("PUT", "mcp/settings", map[string]bool{"enabled": true})
	var down atomic.Bool
	down.Store(true)
	origin := func(body string) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if body == "second" && r.URL.Path == "/ready" && down.Load() {
				w.WriteHeader(503)
				return
			}
			io.WriteString(w, body)
		}))
	}
	first, second := origin("first"), origin("second")
	defer first.Close()
	defer second.Close()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	frontend := fmt.Sprintf("http://localhost:%d", port)
	grant := m.Grant{Name: "integration", ResourceScope: m.ResourceScopeAll}
	for _, action := range admin("GET", "mcp/settings", nil)["actions"].([]any) {
		grant.Actions = append(grant.Actions, action.(string))
	}
	issued := admin("POST", "mcp/clients", grant)
	token := issued["token"].(string)
	connect := func(token string) *mcp.ClientSession {
		client := mcp.NewClient(&mcp.Implementation{Name: "integration", Version: "1"}, nil)
		session, err := client.Connect(t.Context(), &mcp.StreamableClientTransport{Endpoint: server.URL + "/mcp", HTTPClient: &http.Client{Transport: mcpAuthorization(token), Timeout: 10 * time.Second}, DisableStandaloneSSE: true, MaxRetries: -1}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return session
	}
	session := connect(token)
	defer func() { _ = session.Close() }()
	call := func(name string, args map[string]any) m.Result {
		t.Helper()
		result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(result.StructuredContent)
		var out m.Result
		if json.Unmarshal(raw, &out) != nil || result.IsError {
			t.Fatalf("%s: %s", name, raw)
		}
		return out
	}
	probe := func(want string, id int) {
		t.Helper()
		client := http.Client{Timeout: time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
		var last string
		for until := time.Now().Add(13 * time.Second); time.Now().Before(until); {
			resp, err := client.Get(frontend)
			if err == nil {
				body, _ := io.ReadAll(resp.Body)
				resp.Body.Close()
				last = string(body)
				if last == want {
					return
				}
			} else {
				last = err.Error()
			}
			time.Sleep(100 * time.Millisecond)
		}
		state := call("services", map[string]any{"operation": "get", "service_id": id})
		t.Fatalf("wanted %s, got %s, state %v", want, last, state)
	}
	args := map[string]any{"operation": "service_create", "request_id": "first", "config": map[string]any{"kind": "web", "name": "first", "entry_agent_id": cfg.LocalAgentID, "frontend_url": frontend, "backends": []m.Target{{URL: first.URL}}, "path_mode": "direct"}}
	created := call("apply", args)
	probe("first", created.ServiceID)
	_ = session.Close()
	stop()
	stop = func() {}
	server, stop = start()
	session = connect(token)
	replay := call("apply", args)
	if !replay.Replayed || replay.ServiceID != created.ServiceID {
		t.Fatal("different service after restart")
	}
	edited := call("apply", map[string]any{"operation": "service_update", "service_id": created.ServiceID, "version": created.Version, "request_id": "edit", "config": map[string]any{"backends": []m.Target{{URL: second.URL}}}})
	probe("second", created.ServiceID)
	stale, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "apply", Arguments: map[string]any{
		"operation":  "service_update",
		"service_id": created.ServiceID, "version": created.Version, "request_id": "stale", "config": map[string]any{"name": "lost edit"},
	}})
	if err != nil || !stale.IsError {
		t.Fatalf("stale write should fail: %v", err)
	}
	restored := call("apply", map[string]any{"operation": "service_restore", "service_id": created.ServiceID, "version": edited.Version, "history_id": created.Version, "request_id": "recover"})
	probe("first", created.ServiceID)
	path := fmt.Sprintf("services/%d", created.ServiceID)
	admin("PUT", path, map[string]any{"load_balancing": map[string]string{"strategy": "round_robin"}, "kind": "web", "name": "health", "entry_agent_id": cfg.LocalAgentID, "entry": map[string]any{"frontend_url": frontend}, "backends": []m.Target{{URL: first.URL}, {URL: second.URL}}, "routing": map[string]any{"path_mode": "direct"}, "options": map[string]any{"health_check": map[string]any{"interval_seconds": 1, "timeout_seconds": 1, "failures": 1, "recoveries": 1, "path": "/ready", "isolate": true}}}, restored.Version)
	waitHealth := func(state string) {
		t.Helper()
		var last any
		for end := time.Now().Add(15 * time.Second); time.Now().Before(end); {
			v := call("services", map[string]any{"operation": "get", "service_id": created.ServiceID})
			health, _ := v.Data["health"].(map[string]any)
			last = []any{health, v.Data["nodes"], v.Data["version"]}
			if health["state"] == state {
				targets := health["targets"].([]any)
				target := targets[1].(map[string]any)
				if (target["isolated"] == true) != (state == "degraded") {
					t.Fatal("wrong isolation state", target)
				}
				return
			}
			time.Sleep(500 * time.Millisecond)
		}
		t.Fatal("health timeout", last)
	}
	waitHealth("degraded")
	client := http.Client{Timeout: 2 * time.Second}
	defer client.CloseIdleConnections()
	for i := 0; i < 8; i++ {
		resp, err := client.Get(frontend)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil || string(body) != "first" {
			t.Fatalf("isolated route returned %q, %v", body, err)
		}
	}
	down.Store(false)
	waitHealth("healthy")
	probe("second", created.ServiceID)

	// The upgraded service on the offline node is outside the viewer's grant.
	services := admin("GET", "services", nil)
	otherID := 0
	for _, item := range services["services"].([]any) {
		row := item.(map[string]any)
		if row["entry_agent_id"] == "offline" {
			otherID = int(row["id"].(float64))
			if row["nodes"].([]any)[0].(map[string]any)["online"] != false {
				t.Fatal("offline agent reported online")
			}
		}
	}
	if otherID == 0 {
		t.Fatal("missing migrated service")
	}
	viewer := admin("POST", "mcp/clients", m.Grant{Name: "viewer", ResourceScope: m.ResourceScopeSelected, Actions: []string{m.Read}, ServiceIDs: []int{created.ServiceID}})
	read := connect(viewer["token"].(string))
	defer read.Close()
	tools, err := read.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var serviceOps []string
	for _, tool := range tools.Tools {
		switch tool.Name {
		case "apply", "preview", "diagnose":
			t.Fatalf("reader exposed %s", tool.Name)
		case "services":
			var schema struct {
				Properties map[string]struct{ Enum []string }
			}
			raw, err := json.Marshal(tool.InputSchema)
			if err != nil || json.Unmarshal(raw, &schema) != nil {
				t.Fatal("invalid services input schema")
			}
			serviceOps = schema.Properties["operation"].Enum
		}
	}
	if !slices.Contains(serviceOps, "get") || slices.Contains(serviceOps, "logs") {
		t.Fatalf("reader service operations: %v", serviceOps)
	}
	res, err := read.CallTool(t.Context(), &mcp.CallToolParams{Name: "services", Arguments: map[string]any{"operation": "get", "service_id": otherID}})
	if err != nil || !res.IsError {
		t.Fatalf("unscoped read: %v", err)
	}
	admin("POST", "mcp/clients/"+viewer["client"].(map[string]any)["id"].(string)+"/revoke", nil)
	if _, err = read.ListTools(t.Context(), nil); err == nil {
		t.Fatal("revocation did not invalidate live session")
	}
	audit := admin("GET", "mcp/audit?operation_id="+restored.ReceiptID, nil)
	if audit["total"].(float64) < 1 {
		t.Fatal("missing recovery audit")
	}
	entry := audit["items"].([]any)[0].(map[string]any)
	if entry["tool"] != "service_restore" || entry["before"] != edited.Version || entry["after"] != restored.Version {
		t.Fatal("recovery audit does not match written versions")
	}
	current := call("services", map[string]any{"operation": "get", "service_id": created.ServiceID})
	remove := map[string]any{"operation": "service_delete", "service_id": created.ServiceID, "version": current.Version, "request_id": "remove"}
	plan := call("preview", remove)
	remove["plan_token"], remove["confirm"] = plan.Data["plan_token"], true
	removed := call("apply", remove)
	client.CloseIdleConnections()
	for end := time.Now().Add(10 * time.Second); ; {
		conn, err := net.DialTimeout("tcp4", fmt.Sprintf("127.0.0.1:%d", port), time.Second)
		if err != nil {
			break
		}
		conn.Close()
		if time.Now().After(end) {
			t.Fatal("deleted service still accepting connections")
		}
		time.Sleep(200 * time.Millisecond)
	}
	if receipt := call("operation_get", map[string]any{"request_id": "remove"}); receipt.OperationID != removed.OperationID || removed.OperationID == "" {
		t.Fatal("missing deletion receipt")
	}
	if repeated := call("apply", remove); !repeated.Replayed || repeated.ReceiptID != removed.ReceiptID {
		t.Fatal("deletion retry did not replay the original result")
	}
}
