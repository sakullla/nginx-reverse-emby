//go:build !fast

package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

// authWriteCountingStore counts the session and audit writes and the session
// reads made on the authentication path.
type authWriteCountingStore struct {
	*storage.GormStore
	mu           sync.Mutex
	touches      int
	sessionReads int
	audits       map[string]int // "action/result"
}

func (s *authWriteCountingStore) TouchSession(ctx context.Context, id string, at time.Time) error {
	s.mu.Lock()
	s.touches++
	s.mu.Unlock()
	return s.GormStore.TouchSession(ctx, id, at)
}

func (s *authWriteCountingStore) GetSessionByTokenHash(ctx context.Context, hash string) (storage.SessionRow, error) {
	s.mu.Lock()
	s.sessionReads++
	s.mu.Unlock()
	return s.GormStore.GetSessionByTokenHash(ctx, hash)
}

func (s *authWriteCountingStore) AppendAuditEvent(ctx context.Context, row storage.AuditEventRow) error {
	s.mu.Lock()
	s.audits[row.Action+"/"+row.Result]++
	s.mu.Unlock()
	return s.GormStore.AppendAuditEvent(ctx, row)
}

func (s *authWriteCountingStore) reset() {
	s.mu.Lock()
	s.touches, s.sessionReads, s.audits = 0, 0, map[string]int{}
	s.mu.Unlock()
}

func (s *authWriteCountingStore) snapshot() (touches, sessionReads int, audits map[string]int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	copied := make(map[string]int, len(s.audits))
	for key, value := range s.audits {
		copied[key] = value
	}
	return s.touches, s.sessionReads, copied
}

type authCacheHarness struct {
	store   *authWriteCountingStore
	handler http.Handler
	token   string
}

// newAuthCacheHarness serves the panel authentication middleware for a user
// whose role reads resources and whose only resource group ("media") holds
// agent edge-1; agent edge-hidden is in a group the user cannot see.
func newAuthCacheHarness(t *testing.T) authCacheHarness {
	t.Helper()
	if testing.Short() {
		t.Skip("SQLite-backed authentication scenarios run in the full test tier")
	}
	ctx := t.Context()
	base, err := storage.NewSQLiteStore(newWritableTestDataDir(t), "local")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = base.Close() })
	store := &authWriteCountingStore{GormStore: base, audits: map[string]int{}}
	for _, id := range []string{"edge-1", "edge-hidden"} {
		if err := store.SaveAgent(ctx, storage.AgentRow{ID: id, Name: id, AgentToken: id + "-token"}); err != nil {
			t.Fatal(err)
		}
	}
	manager := authz.NewManager(store, authz.Options{})
	if err := manager.EnsureDefaults(ctx); err != nil {
		t.Fatal(err)
	}
	role, err := manager.CreateRole(ctx, "cache-reader", "", []string{authz.PermissionResourceRead})
	if err != nil {
		t.Fatal(err)
	}
	user, err := manager.CreateUser(ctx, "cache-user", "", "correct-horse-battery", []string{role.ID})
	if err != nil {
		t.Fatal(err)
	}
	media, err := manager.CreateResourceGroup(ctx, "media", "")
	if err != nil {
		t.Fatal(err)
	}
	hidden, err := manager.CreateResourceGroup(ctx, "hidden", "")
	if err != nil {
		t.Fatal(err)
	}
	admin := authz.BootstrapActor()
	if err := manager.GrantResourceGroup(ctx, admin, "user", user.ID, media.ID); err != nil {
		t.Fatal(err)
	}
	if err := manager.BindResource(ctx, admin, "agent", "edge-1", media.ID); err != nil {
		t.Fatal(err)
	}
	if err := manager.BindResource(ctx, admin, "agent", "edge-hidden", hidden.ID); err != nil {
		t.Fatal(err)
	}
	login, err := manager.Login(ctx, user.Username, "correct-horse-battery")
	if err != nil {
		t.Fatal(err)
	}

	deps := Dependencies{Config: config.Config{LocalAgentID: "local"}, AccessManager: manager}
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})
	mux := http.NewServeMux()
	mux.Handle("/panel-api/auth/verify", http.HandlerFunc(deps.handleVerify))
	mux.Handle("/panel-api/", deps.requirePanelToken(ok))
	store.reset()
	return authCacheHarness{store: store, handler: mux, token: login.Token}
}

func (h authCacheHarness) get(t *testing.T, path string) int {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("Authorization", "Bearer "+h.token)
	rec := httptest.NewRecorder()
	h.handler.ServeHTTP(rec, req)
	return rec.Code
}

// Repeated authenticated GETs within 60s perform no session or audit writes
// after the first request; denied checks are still audited every time.
func TestRepeatedAuthenticatedGetsDoNotWrite(t *testing.T) {
	t.Parallel()
	h := newAuthCacheHarness(t)
	paths := []string{
		"/panel-api/auth/verify",
		"/panel-api/agents",
		"/panel-api/services?page=1&page_size=20",
		"/panel-api/services",
		"/panel-api/agents/edge-1",
		"/panel-api/agents/edge-1/relay-listeners",
		"/panel-api/agents/edge-1/traffic-summary",
		"/panel-api/agents/options?q=edge",
		"/panel-api/relay-listeners/options",
	}
	for _, path := range paths {
		if code := h.get(t, path); code != http.StatusOK {
			t.Fatalf("first GET %s = %d, want 200", path, code)
		}
	}
	_, firstReads, firstAudits := h.store.snapshot()
	if firstReads != 1 {
		t.Fatalf("first round session reads = %d, want 1 (later requests served from the cache)", firstReads)
	}
	if firstAudits["authorization.check/success"] == 0 {
		t.Fatalf("first round wrote no authorization audit: %v", firstAudits)
	}
	h.store.reset()

	for round := 0; round < 5; round++ {
		for _, path := range paths {
			if code := h.get(t, path); code != http.StatusOK {
				t.Fatalf("round %d GET %s = %d, want 200", round, path, code)
			}
		}
	}
	touches, reads, audits := h.store.snapshot()
	if touches != 0 {
		t.Fatalf("repeated GETs touched the session %d times", touches)
	}
	if reads != 0 {
		t.Fatalf("repeated GETs read the session %d times", reads)
	}
	if len(audits) != 0 {
		t.Fatalf("repeated GETs wrote audit rows: %v", audits)
	}

	for i := 0; i < 3; i++ {
		if code := h.get(t, "/panel-api/agents/edge-hidden"); code != http.StatusForbidden {
			t.Fatalf("GET hidden agent = %d, want 403", code)
		}
	}
	_, _, audits = h.store.snapshot()
	if audits["authorization.check/denied"] != 3 {
		t.Fatalf("denied audit rows = %d, want 3: %v", audits["authorization.check/denied"], audits)
	}
}

// Picker options are list endpoints: a restricted actor without the default
// resource group can read them like /agents and /relay-listeners.
func TestRequestResourceTreatsOptionsAsListEndpoints(t *testing.T) {
	t.Parallel()
	deps := Dependencies{Config: config.Config{LocalAgentID: "local"}}
	cases := []struct {
		path, kind, id string
		ok             bool
	}{
		{path: "/panel-api/agents/options"},
		{path: "/api/agents/options"},
		{path: "/panel-api/relay-listeners/options"},
		{path: "/panel-api/agents", ok: false},
		{path: "/panel-api/agents/edge-1/relay-listeners/options", kind: "agent", id: "edge-1", ok: true},
		{path: "/panel-api/agents/edge-1", kind: "agent", id: "edge-1", ok: true},
		{path: "/panel-api/relay-listeners/7", kind: "relay_listener", id: "7", ok: true},
		{path: "/panel-api/agents/edge-1/relay-listeners/7", kind: "relay_listener", id: "edge-1:7", ok: true},
		// Only the exact options paths are list endpoints: sub-paths of a
		// resource whose ID is "options" keep the resource-group check.
		{path: "/panel-api/agents/options/apply", kind: "agent", id: "options", ok: true},
		{path: "/panel-api/agents/options/traffic-policy", kind: "agent", id: "options", ok: true},
		{path: "/panel-api/relay-listeners/options/extra", kind: "relay_listener", id: "options", ok: true},
		{path: "/panel-api/agents/edge-1/relay-listeners/options/extra", kind: "relay_listener", id: "edge-1:options", ok: true},
	}
	for _, tc := range cases {
		kind, id, ok := deps.requestResource(http.MethodGet, tc.path)
		if kind != tc.kind || id != tc.id || ok != tc.ok {
			t.Errorf("requestResource(GET %s) = (%q, %q, %v), want (%q, %q, %v)", tc.path, kind, id, ok, tc.kind, tc.id, tc.ok)
		}
	}

	h := newAuthCacheHarness(t)
	for _, path := range []string{"/panel-api/agents/options", "/panel-api/relay-listeners/options", "/panel-api/agents/edge-1/relay-listeners/options"} {
		if code := h.get(t, path); code != http.StatusOK {
			t.Fatalf("restricted GET %s = %d, want 200", path, code)
		}
	}
	if code := h.get(t, "/panel-api/agents/edge-hidden/relay-listeners/options"); code != http.StatusForbidden {
		t.Fatalf("restricted GET hidden node options = %d, want 403", code)
	}
}
