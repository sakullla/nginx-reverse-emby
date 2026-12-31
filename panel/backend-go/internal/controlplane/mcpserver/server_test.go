//go:build !fast

package mcpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type testBackend struct {
	disabled atomic.Bool
	writes   atomic.Int32
	before   func(context.Context, Call) error
}

func (b *testBackend) AllowedActions(context.Context, Client) ([]string, error) {
	if b.disabled.Load() {
		return nil, ErrForbidden
	}
	return actions, nil
}

func (b *testBackend) Authorize(_ context.Context, c Client, call Call) error {
	if call.ServiceID > 0 && !c.AllowsService(call.ServiceID, "home") {
		return ErrForbidden
	}
	return nil
}

func (b *testBackend) Execute(ctx context.Context, c Client, call Call) (Result, error) {
	if catalog[call.Tool].write {
		if b.before != nil {
			if err := b.before(ctx, call); err != nil {
				return Result{}, err
			}
		}
		if err := call.Check(ctx); err != nil {
			return Result{}, err
		}
		b.writes.Add(1)
		return Result{Status: "accepted", OperationID: "op1", Version: "v2", Summary: "updated"}, nil
	}
	if call.Tool == "operation_get" {
		return Result{Status: "applied", OperationID: "op1"}, nil
	}
	return Result{Summary: "ready", Status: "healthy", Data: map[string]any{"name": "media", "token": "marked"}}, nil
}

func testServer(t *testing.T, path string, b Backend) *Server {
	t.Helper()
	if testing.Short() {
		t.Skip("SQLite lifecycle")
	}
	db, err := gorm.Open(sqlite.Open(path), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	s, err := New(db, b)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func admin(t *testing.T, s *Server, method, path, input string, status int) string {
	t.Helper()
	r := httptest.NewRequest(method, "/panel-api/mcp/"+path, strings.NewReader(input))
	w := httptest.NewRecorder()
	s.ServeAdmin(w, r, "user")
	if w.Code != status {
		t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body.String())
	}
	return w.Body.String()
}

func issue(t *testing.T, s *Server, actions ...string) Issued {
	t.Helper()
	body, _ := json.Marshal(Grant{Name: "automation", Actions: actions, ServiceIDs: []int{7}, AgentIDs: []string{"local"}})
	var issued Issued
	err := json.Unmarshal([]byte(admin(t, s, "POST", "clients", string(body), 200)), &issued)
	if err != nil || issued.Token == "" || issued.Client.ID == "" {
		t.Fatal("missing client")
	}
	return issued
}

type authTransport struct{ token string }

func (a authTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	req := r.Clone(r.Context())
	req.Header.Set("Authorization", "Bearer "+a.token)
	return http.DefaultTransport.RoundTrip(req)
}

func connect(t *testing.T, s http.Handler, secret string) *mcp.ClientSession {
	t.Helper()
	ts := httptest.NewServer(s)
	t.Cleanup(ts.Close)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	t.Cleanup(cancel)
	c := mcp.NewClient(&mcp.Implementation{Name: "integration", Version: "1"}, nil)
	session, err := c.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: ts.URL + "/mcp", HTTPClient: &http.Client{Transport: authTransport{secret}}, DisableStandaloneSSE: true, MaxRetries: -1}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func invoke(t *testing.T, c *mcp.ClientSession, tool string, params map[string]any) Result {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	result, err := c.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: params})
	if err != nil {
		t.Fatalf("%s: %v", tool, err)
	}
	data, err := json.Marshal(result.StructuredContent)
	if err != nil || strings.Contains(string(data), "marked") {
		t.Fatal("unsafe response")
	}
	var reply Result
	if json.Unmarshal(data, &reply) != nil || reply.Status == "" || result.IsError != (reply.Code != "") {
		t.Fatalf("bad envelope %s", data)
	}
	return reply
}

func TestMCPAuthenticationAndLiveRevocation(t *testing.T) {
	b := new(testBackend)
	s := testServer(t, ":memory:", b)
	post := func(token, origin, query, remote string) int {
		req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1/mcp"+query, nil)
		req.RemoteAddr = remote
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("X-Forwarded-Proto", "https")
		req.Header.Set("Cookie", "nre_panel_token=admin")
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		return w.Code
	}
	local := "127.0.0.1:9000"
	if post("panel", "", "", local) != 404 {
		t.Fatal("new server should be disabled")
	}
	admin(t, s, "PUT", "settings", `{"enabled":true}`, 200)
	issued := issue(t, s)
	if post("panel", "", "", local) != 401 || post(issued.Token, "https://evil.invalid", "", local) != 403 ||
		post(issued.Token, "", "?token=x", local) != 403 || post(issued.Token, "", "", "192.0.2.1:9000") != 403 {
		t.Fatal("transport boundary")
	}
	client := connect(t, s, issued.Token)
	list, err := client.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range list.Tools {
		names = append(names, tool.Name)
	}
	if !slices.Contains(names, "services") || slices.Contains(names, "service_get") || slices.Contains(names, "apply") {
		t.Fatal(names)
	}
	if invoke(t, client, "services", map[string]any{"operation": "get", "service_id": 7}).Status != "healthy" {
		t.Fatal("read failed")
	}
	if invoke(t, client, "services", map[string]any{"operation": "get", "service_id": 8}).Code != "permission_denied" {
		t.Fatal("out-of-scope service")
	}
	if invoke(t, client, "apply", map[string]any{"operation": "service_update"}).Code != "permission_denied" {
		t.Fatal("hidden tool")
	}
	if invoke(t, client, "services", map[string]any{"operation": "get", "service_id": 7, "url": "marked"}).Code != "invalid_arguments" {
		t.Fatal("extra arguments")
	}
	if b.writes.Load() != 0 {
		t.Fatal("read wrote")
	}
	path := "clients/" + issued.Client.ID
	admin(t, s, "PATCH", path, `{"name":"x","service_ids":[7],"actions":["update"]}`, 403)
	var rotated Issued
	if err := json.Unmarshal([]byte(admin(t, s, "POST", path+"/rotate", "", 200)), &rotated); err != nil {
		t.Fatal(err)
	}
	if _, err := client.ListTools(t.Context(), nil); err == nil {
		t.Fatal("stale token")
	}
	fresh := connect(t, s, rotated.Token)
	admin(t, s, "POST", path+"/revoke", "", 200)
	if _, err := fresh.ListTools(t.Context(), nil); err == nil {
		t.Fatal("revoke ignored")
	}
	admin(t, s, "PUT", "settings", `{"enabled":false}`, 200)
	if post(rotated.Token, "", "", local) != 404 {
		t.Fatal("disable ignored")
	}
	audits := admin(t, s, "GET", "audit?client_id="+issued.Client.ID, "", 200)
	clients := admin(t, s, "GET", "clients", "", 200)
	if !strings.Contains(audits, "permission_denied") || strings.Contains(audits+clients, "marked") ||
		strings.Contains(audits+clients, issued.Token) || strings.Contains(audits+clients, rotated.Token) {
		t.Fatal("missing denial or leaked secret")
	}
	admin(t, s, "PUT", "settings", `{"enabled":true}`, 200)
	if post(rotated.Token, "", "", local) != 401 {
		t.Fatal("revocation resurrected")
	}
	newClient := issue(t, s, Read)
	b.disabled.Store(true)
	if post(newClient.Token, "", "", local) != 401 {
		t.Fatal("disabled issuer")
	}
	b.disabled.Store(false)
	if post(newClient.Token, "", "", local) != 401 {
		t.Fatal("issuer revived")
	}
}

func TestMCPWriteReplayAfterRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mcp.db")
	b := new(testBackend)
	s := testServer(t, path, b)
	admin(t, s, "PUT", "settings", `{"enabled":true}`, 200)
	writer := issue(t, s, Read, Disable, Enable)
	client := connect(t, s, writer.Token)
	args := map[string]any{"operation": "service_disable", "service_id": 7, "version": "v1", "request_id": "req1"}
	first := invoke(t, client, "apply", args)
	if first.ReceiptID == "" || first.OperationID != "op1" || first.Version != "v2" {
		t.Fatalf("first: %+v", first)
	}
	next := testServer(t, path, b)
	again := connect(t, next, writer.Token)
	replay := invoke(t, again, "apply", args)
	if replay.ReceiptID != first.ReceiptID || !replay.Replayed || b.writes.Load() != 1 {
		t.Fatalf("replay %+v", replay)
	}
	args["operation"] = "service_enable"
	if invoke(t, again, "apply", args).Code != "conflict" {
		t.Fatal("cross-tool replay")
	}
	if result := invoke(t, again, "operation_get", map[string]any{"request_id": "req1"}); result.Status != "applied" || result.ReceiptID != first.ReceiptID || result.Version != first.Version {
		t.Fatal("query did not reconcile")
	}
	args["operation"] = "service_disable"
	after := invoke(t, again, "apply", args)
	if !after.Replayed || after.Status != first.Status || after.Version != first.Version || after.OperationID != first.OperationID || after.ReceiptID != first.ReceiptID || b.writes.Load() != 1 {
		t.Fatalf("progress changed the original receipt: %+v", after)
	}
	var events []auditRow
	if err := next.db.Where("tool = ? AND source_receipt_id = ?", "operation_get", first.ReceiptID).Find(&events).Error; err != nil || len(events) != 2 {
		t.Fatalf("missing linked query audit: %v %+v", err, events)
	}
	for _, event := range events {
		if event.ReceiptID == first.ReceiptID || event.ReceiptID != events[0].ReceiptID || event.OperationID != first.OperationID {
			t.Fatalf("unpaired query audit: %+v", events)
		}
	}
	other := connect(t, next, issue(t, next, Read).Token)
	if invoke(t, other, "operation_get", map[string]any{"operation_id": "op1"}).Code != "permission_denied" {
		t.Fatal("foreign receipt")
	}
	audits := admin(t, next, "GET", "audit?service_id=7&operation_id=op1", "", 200)
	// This backend reports progress without committing a service transaction.
	// The client-supplied version must never appear as a verified precondition.
	if strings.Contains(audits, `"before":`) {
		t.Fatal("audit disclosed an unverified service version")
	}
	for _, marker := range []string{"applied", "replayed", `"after":"v2"`} {
		if !strings.Contains(audits, marker) {
			t.Fatalf("audit missing %s", marker)
		}
	}
}
