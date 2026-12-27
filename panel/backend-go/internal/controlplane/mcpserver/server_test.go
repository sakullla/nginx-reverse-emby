//go:build !fast

package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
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

func TestMCPIssuerBoundary(t *testing.T) {
	s := testServer(t, ":memory:", new(testBackend))
	issued := issue(t, s, Read)
	for _, action := range []string{"rotate", "revoke", "restrict"} {
		if _, err := s.change(t.Context(), "other-admin", issued.Client.ID, action, issued.Client.Grant); !errors.Is(err, ErrForbidden) {
			t.Fatal("cross-issuer", action, err)
		}
	}
	next := issued.Client.Grant
	next.AgentIDs = nil
	if next.narrows(issued.Client.Grant) {
		t.Fatal("removing node restriction broadens access")
	}
}

func TestMCPTrustedHTTPSOnLoopback(t *testing.T) {
	s := testServer(t, ":memory:", new(testBackend))
	admin(t, s, "PUT", "settings", `{"enabled":true}`, 200)
	issued := issue(t, s, Read)
	const host = "panel.example.com"
	// A real loopback listener supplies http.LocalAddrContextKey to the SDK.
	proxy := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Host = host
		r.Header.Set("X-Forwarded-Proto", "https")
		s.ServeHTTP(w, r)
	})
	check := func(origin, token string, want int) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "http://"+host+"/mcp", nil)
		req.RemoteAddr = "127.0.0.1:9000"
		req.Header.Set("Origin", origin)
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		proxy.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("origin %q: got %d, want %d", origin, w.Code, want)
		}
	}
	check("https://"+host, issued.Token, http.StatusForbidden)
	s.TrustedHTTPS = func(r *http.Request) bool { return r.Header.Get("X-Forwarded-Proto") == "https" }
	check("https://other.example.com", issued.Token, http.StatusForbidden)
	check("http://"+host, issued.Token, http.StatusForbidden)
	check("https://"+host, "invalid", http.StatusUnauthorized)
	session := connect(t, proxy, issued.Token)
	list, err := session.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Tools) == 0 {
		t.Fatal("expected read tools through HTTPS proxy")
	}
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

func TestMCPHiddenAndVisibleToolsShareRateLimit(t *testing.T) {
	s := testServer(t, ":memory:", new(testBackend))
	admin(t, s, "PUT", "settings", `{"enabled":true}`, 200)
	for _, first := range []string{"apply", "service_get", "services"} {
		who, err := s.Issue(t.Context(), "user", Grant{Name: "reader", ServiceIDs: []int{7}, RequestsPerMinute: 1})
		if err != nil {
			t.Fatal(err)
		}
		c := connect(t, s, who.Token)
		result := invoke(t, c, first, map[string]any{"operation": "get", "service_id": 7})
		if first == "services" && result.Status != "healthy" || first != "services" && result.Code != "permission_denied" {
			t.Fatalf("unexpected first %s result: %+v", first, result)
		}
		for _, tool := range []string{"apply", "service_get", "services"} {
			if result := invoke(t, c, tool, map[string]any{"operation": "get", "service_id": 7}); result.Code != "rate_limited" {
				t.Fatalf("%s following %s escaped rate limit: %+v", tool, first, result)
			}
		}
		var count int64
		if err := s.db.Model(&auditRow{}).Where("client_id = ? AND status = ? AND decision = ?", who.Client.ID, "rate_limited", "denied").Count(&count).Error; err != nil || count != 3 {
			t.Fatalf("missing denial audits: %v %d", err, count)
		}
	}
}

func TestMCPAuditUnavailableStopsWrite(t *testing.T) {
	b := new(testBackend)
	s := testServer(t, ":memory:", b)
	admin(t, s, "PUT", "settings", `{"enabled":true}`, 200)
	client := connect(t, s, issue(t, s, Read, Disable).Token)
	if err := s.db.Migrator().DropTable(&auditRow{}); err != nil {
		t.Fatal(err)
	}
	out := invoke(t, client, "apply", map[string]any{"operation": "service_disable", "service_id": 7, "version": "v1", "request_id": "new"})
	var count int64
	if err := s.db.Model(&receiptRow{}).Count(&count).Error; err != nil || count != 0 || b.writes.Load() != 0 || out.Code != "unavailable" {
		t.Fatal("write despite missing audit")
	}
}

func TestMCPConcurrentAndLateFailure(t *testing.T) {
	b := new(testBackend)
	s := testServer(t, ":memory:", b)
	admin(t, s, "PUT", "settings", `{"enabled":true}`, 200)
	writer := issue(t, s, Read, Disable)
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out := s.invoke(t.Context(), identity{writer.Client, digest(writer.Token)}, catalog["service_disable"], []byte(`{"service_id":7,"version":"v1","request_id":"r1"}`))
			if r := out.StructuredContent.(Result); r.Code != "" && r.Code != "result_unknown" {
				t.Errorf("%+v", r)
			}
		}()
	}
	wg.Wait()
	if b.writes.Load() != 1 {
		t.Fatalf("writes=%d", b.writes.Load())
	}
	client := connect(t, s, writer.Token)
	b.before = func(ctx context.Context, call Call) error { return s.db.Migrator().DropTable(&auditRow{}) }
	args := map[string]any{"operation": "service_disable", "service_id": 7, "version": "v2", "request_id": "r2"}
	pending := invoke(t, client, "apply", args)
	if pending.Code != "result_unknown" || b.writes.Load() != 2 {
		t.Fatalf("%+v", pending)
	}
	if err := s.db.AutoMigrate(&auditRow{}); err != nil {
		t.Fatal(err)
	}
	if replay := invoke(t, client, "apply", args); !replay.Replayed || replay.ReceiptID != pending.ReceiptID || b.writes.Load() != 2 {
		t.Fatalf("unsafe retry: %+v", replay)
	}
	if got := invoke(t, client, "operation_get", map[string]any{"request_id": "r2"}); got.Status != "applied" || got.ReceiptID != pending.ReceiptID {
		t.Fatalf("reconciliation failed: %+v", got)
	}
	b.before = func(ctx context.Context, call Call) error {
		_, err := s.change(ctx, "user", writer.Client.ID, "revoke", Grant{})
		return err
	}
	args["request_id"] = "r3"
	if got := invoke(t, client, "apply", args); got.Code != "permission_denied" || b.writes.Load() != 2 {
		t.Fatal(fmt.Sprintf("revocation at commit: %+v", got))
	}
}

func TestMCPSettingsToolsCatalogAndReadOnlyObservabilityTools(t *testing.T) {
	b := new(testBackend)
	s := testServer(t, ":memory:", b)

	rawSettings := admin(t, s, "GET", "settings", "", 200)
	var settings struct {
		Enabled  bool          `json:"enabled"`
		Actions  []string      `json:"actions"`
		Endpoint string        `json:"endpoint"`
		Tools    []ToolSummary `json:"tools"`
	}
	if err := json.Unmarshal([]byte(rawSettings), &settings); err != nil {
		t.Fatalf("decode settings: %v", err)
	}
	if settings.Enabled || settings.Endpoint != "/mcp" || len(settings.Actions) != len(actions) {
		t.Fatalf("unexpected settings compatibility fields: %+v", settings)
	}
	if len(settings.Tools) != 8 {
		t.Fatalf("incomplete settings catalog: %d", len(settings.Tools))
	}
	byName := make(map[string]ToolSummary, len(settings.Tools))
	for i, item := range settings.Tools {
		if i > 0 && settings.Tools[i-1].Name >= item.Name {
			t.Fatalf("settings.tools not sorted: %s >= %s", settings.Tools[i-1].Name, item.Name)
		}
		if item.Description == "" {
			t.Fatalf("tool %s missing description", item.Name)
		}
		byName[item.Name] = item
	}
	for _, name := range []string{"ops_overview", "services", "infrastructure", "notifications", "operation_get", "preview"} {
		item, ok := byName[name]
		if !ok || item.Write || item.Network {
			t.Fatalf("unexpected entry %s", name)
		}
	}
	if diag := byName["diagnose"]; !slices.Contains(diag.Actions, Diagnose) || diag.Write || !diag.Network || len(diag.Operations) != 3 {
		t.Fatal("missing diagnose operations")
	}
	if upd := byName["apply"]; !slices.Contains(upd.Actions, Update) || !slices.Contains(upd.Actions, Delete) || !upd.Write || !upd.Network || len(upd.Operations) != 19 ||
		!slices.Contains(upd.Actions, CertificateCreate) || !slices.Contains(upd.Actions, CertificateUpdate) {
		t.Fatal("missing apply operations")
	}
	admin(t, s, "PUT", "settings", `{"enabled":true}`, 200)
	reader, err := s.Issue(t.Context(), "user", Grant{Name: "obs-reader", Actions: []string{Read}, ResourceScope: ResourceScopeAll, RequestsPerMinute: 5})
	if err != nil {
		t.Fatal(err)
	}
	session := connect(t, s, reader.Token)
	list, err := session.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range list.Tools {
		names = append(names, tool.Name)
	}
	if !slices.Equal(names, []string{"infrastructure", "notifications", "operation_get", "ops_overview", "services"}) {
		t.Fatalf("unexpected read-only tools: %v", names)
	}
	checks := []struct{ tool, op string }{{"notifications", "alerts"}, {"notifications", "channels"}, {"notifications", "bots"}, {"infrastructure", "nodes"}, {"infrastructure", "certificates"}}
	for _, check := range checks {
		res := invoke(t, session, check.tool, map[string]any{"operation": check.op})
		if res.Status != "healthy" || res.Code != "" {
			t.Fatalf("%s failed: %+v", check.op, res)
		}
	}
	// 6th call within 1 minute hits RPM=5 rate limit
	if limited := invoke(t, session, "notifications", map[string]any{"operation": "alerts"}); limited.Code != "rate_limited" {
		t.Fatalf("expected rate_limited on 6th call, got %+v", limited)
	}
	for _, name := range []string{"alerts_list", "alert_channels_list", "telegram_bots_list", "nodes_list", "certificates_list"} {
		var count int64
		if err := s.db.Model(&auditRow{}).Where("client_id = ? AND tool = ?", reader.Client.ID, name).Count(&count).Error; err != nil || count < 1 {
			t.Fatalf("missing audit rows for %s: err=%v count=%d", name, err, count)
		}
	}

	// Client without Read action cannot discover or call observability tools
	creator, err := s.Issue(t.Context(), "user", Grant{
		Name: "create-only", Actions: []string{Create}, ResourceGroups: []string{"home"},
		AgentIDs: []string{"local"}, Domains: []string{"a.example.com"}, Destinations: []string{"127.0.0.1:8096"},
	})
	if err != nil {
		t.Fatal(err)
	}
	creatorSession := connect(t, s, creator.Token)
	creatorList, err := creatorSession.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range creatorList.Tools {
		if tool.Name != "apply" && tool.Name != "operation_get" {
			t.Fatalf("unexpected tool %s", tool.Name)
		}
	}
	for _, check := range checks {
		if res := invoke(t, creatorSession, check.tool, map[string]any{"operation": check.op}); res.Code != "permission_denied" {
			t.Fatalf("%s allowed", check.op)
		}
	}
	if res := invoke(t, creatorSession, "diagnose", map[string]any{"operation": "telegram", "bot_id": "tgbot_1"}); res.Code != "permission_denied" {
		t.Fatalf("create-only client calling telegram_bot_test expected permission_denied, got %+v", res)
	}
}

func TestMCPDiagnoseConcurrencyQuotaCoversTelegramBotTest(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	b := &testBackend{}
	s := testServer(t, ":memory:", &blockingDiagnoseBackend{
		base:    b,
		started: started,
		release: release,
	})
	admin(t, s, "PUT", "settings", `{"enabled":true}`, 200)
	diagClient, err := s.Issue(t.Context(), "user", Grant{
		Name:              "diag-only",
		Actions:           []string{Diagnose},
		ResourceScope:     ResourceScopeAll,
		RequestsPerMinute: 10,
		MaxDiagnostics:    1,
	})
	if err != nil {
		t.Fatal(err)
	}

	firstDone := make(chan Result, 1)
	go func() {
		out := s.invoke(t.Context(), identity{diagClient.Client, digest(diagClient.Token)}, catalog["telegram_bot_test"], []byte(`{"bot_id":"tgbot_1"}`))
		firstDone <- out.StructuredContent.(Result)
	}()

	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("first Telegram probe did not reach the backend")
	}
	// Second concurrent Diagnose call must hit MaxDiagnostics=1 limit.
	second := s.invoke(t.Context(), identity{diagClient.Client, digest(diagClient.Token)}, catalog["telegram_bot_test"], []byte(`{"bot_id":"tgbot_2"}`))
	if r := second.StructuredContent.(Result); r.Code != "rate_limited" {
		close(release)
		t.Fatalf("expected second concurrent telegram_bot_test to be rate_limited, got %+v", r)
	}
	// Concurrent service_diagnose shares the same diagnostic concurrency budget.
	third := s.invoke(t.Context(), identity{diagClient.Client, digest(diagClient.Token)}, catalog["service_diagnose"], []byte(`{"service_id":7}`))
	if r := third.StructuredContent.(Result); r.Code != "rate_limited" {
		close(release)
		t.Fatalf("expected concurrent service_diagnose to be rate_limited, got %+v", r)
	}

	close(release)
	if r := <-firstDone; r.Code != "" || r.Status != "reachable" {
		t.Fatalf("first telegram_bot_test failed: %+v", r)
	}

	// After first probe finishes, quota is released and a new probe succeeds.
	after := s.invoke(t.Context(), identity{diagClient.Client, digest(diagClient.Token)}, catalog["telegram_bot_test"], []byte(`{"bot_id":"tgbot_1"}`))
	if r := after.StructuredContent.(Result); r.Code != "" || r.Status != "reachable" {
		t.Fatalf("post-release telegram_bot_test failed: %+v", r)
	}
}

type blockingDiagnoseBackend struct {
	base    *testBackend
	started chan struct{}
	release chan struct{}
	once    sync.Once
}

func (b *blockingDiagnoseBackend) AllowedActions(ctx context.Context, c Client) ([]string, error) {
	return b.base.AllowedActions(ctx, c)
}

func (b *blockingDiagnoseBackend) Authorize(ctx context.Context, c Client, call Call) error {
	return b.base.Authorize(ctx, c, call)
}

func (b *blockingDiagnoseBackend) Execute(ctx context.Context, c Client, call Call) (Result, error) {
	if call.Tool == "telegram_bot_test" {
		b.once.Do(func() {
			close(b.started)
			<-b.release
		})
		return Result{Status: "reachable", Summary: "ok", Data: map[string]any{"bot_id": call.BotID, "reachable": true}}, nil
	}
	return b.base.Execute(ctx, c, call)
}

func TestMCPAdminExportsAndLifecycleCallbacks(t *testing.T) {
	s := testServer(t, ":memory:", new(testBackend))
	var eventsMu sync.Mutex
	var events []LifecycleEvent
	s.OnLifecycleEvent = func(evt LifecycleEvent) {
		eventsMu.Lock()
		events = append(events, evt)
		eventsMu.Unlock()
	}

	if err := s.SetEnabled(t.Context(), "admin-a", true); err != nil {
		t.Fatal(err)
	}
	cliA, err := s.Issue(t.Context(), "admin-a", Grant{Name: "alpha-ai", Actions: []string{Read}, ServiceIDs: []int{7}})
	if err != nil {
		t.Fatal(err)
	}
	cliB, err := s.Issue(t.Context(), "admin-b", Grant{Name: "beta-ai", Actions: []string{Read}, ServiceIDs: []int{7}})
	if err != nil {
		t.Fatal(err)
	}

	// Scoped snapshot sees only own client; wildcard snapshot sees all clients.
	snapScoped, err := s.AdminSnapshot(t.Context(), "admin-a", false)
	if err != nil || !snapScoped.Enabled || len(snapScoped.Clients) != 1 || snapScoped.Clients[0].ID != cliA.Client.ID {
		t.Fatalf("unexpected scoped snapshot: %+v err=%v", snapScoped, err)
	}
	snapAll, err := s.AdminSnapshot(t.Context(), "admin-a", true)
	if err != nil || !snapAll.Enabled || len(snapAll.Clients) != 2 {
		t.Fatalf("unexpected wildcard snapshot: %+v err=%v", snapAll, err)
	}

	// Invoke a tool as cliB to populate audit rows.
	sessB := connect(t, s, cliB.Token)
	if res := invoke(t, sessB, "services", map[string]any{"operation": "get", "service_id": 7}); res.Status != "healthy" {
		t.Fatalf("cliB service_get failed: %+v", res)
	}

	// Audit query respects actor boundary and enriches ClientName.
	auditsA, err := s.QueryAuditForActor(t.Context(), "admin-a", false, 20)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range auditsA {
		if entry.ClientID == cliB.Client.ID {
			t.Fatalf("scoped audit leaked admin-b client: %+v", entry)
		}
	}
	auditsAll, err := s.QueryAuditForActor(t.Context(), "admin-a", true, 20)
	if err != nil {
		t.Fatal(err)
	}
	foundBTool := false
	for _, entry := range auditsAll {
		if entry.ClientID == cliB.Client.ID && entry.Tool == "service_get" && entry.ClientName == "beta-ai" {
			foundBTool = true
		}
	}
	if !foundBTool {
		t.Fatalf("wildcard audit missing beta-ai service_get entry: %+v", auditsAll)
	}

	// Non-wildcard admin-a cannot revoke admin-b's client, and no lifecycle callback fires.
	if _, err := s.RevokeClientByActor(t.Context(), "admin-a", false, cliB.Client.ID); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden revoking foreign client without wildcard, got %v", err)
	}
	if len(events) != 0 {
		t.Fatalf("lifecycle event unexpectedly fired on denied revoke: %+v", events)
	}

	// Rotate cliA emits rotate lifecycle event (without token).
	if _, err := s.change(t.Context(), "admin-a", cliA.Client.ID, "rotate", Grant{}); err != nil {
		t.Fatal(err)
	}

	// Wildcard admin-a revokes admin-b's client -> emits revoke event & kills cliB token immediately.
	revoked, err := s.RevokeClientByActor(t.Context(), "admin-a", true, cliB.Client.ID)
	if err != nil || revoked.RevokedAt == nil || revoked.ID != cliB.Client.ID {
		t.Fatalf("wildcard revoke failed: %+v err=%v", revoked, err)
	}
	if _, err := sessB.ListTools(t.Context(), nil); err == nil {
		t.Fatal("revoked cliB token remained valid")
	}

	eventsMu.Lock()
	defer eventsMu.Unlock()
	if len(events) != 2 || events[0].Action != "rotate" || events[0].Client.ID != cliA.Client.ID || events[1].Action != "revoke" || events[1].Client.ID != cliB.Client.ID {
		t.Fatalf("unexpected lifecycle events: %+v", events)
	}
}
