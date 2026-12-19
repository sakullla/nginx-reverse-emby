//go:build !fast && !integration

package authz_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

// countingStore records the store calls on the authentication and
// authorization hot path. Transactions run on the wrapped GormStore and are
// not counted.
type countingStore struct {
	*storage.GormStore
	mu        sync.Mutex
	calls     map[string]int
	audits    map[string]int // "action/result" -> rows written
	failAudit bool
}

func newCountingStore(t *testing.T) *countingStore {
	t.Helper()
	return &countingStore{GormStore: newSecurityStore(t), calls: map[string]int{}, audits: map[string]int{}}
}

func (s *countingStore) count(name string) {
	s.mu.Lock()
	s.calls[name]++
	s.mu.Unlock()
}

func (s *countingStore) reset() {
	s.mu.Lock()
	s.calls = map[string]int{}
	s.audits = map[string]int{}
	s.mu.Unlock()
}

func (s *countingStore) get(name string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls[name]
}

func (s *countingStore) auditRows(action, result string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.audits[action+"/"+result]
}

func (s *countingStore) sessionReads() int {
	return s.get("GetSessionByTokenHash") + s.get("GetUser") + s.get("UserPermissions") + s.get("VisibleResourceGroupIDs")
}

func (s *countingStore) GetSessionByTokenHash(ctx context.Context, hash string) (storage.SessionRow, error) {
	s.count("GetSessionByTokenHash")
	return s.GormStore.GetSessionByTokenHash(ctx, hash)
}

func (s *countingStore) GetUser(ctx context.Context, id string) (storage.UserRow, error) {
	s.count("GetUser")
	return s.GormStore.GetUser(ctx, id)
}

func (s *countingStore) UserPermissions(ctx context.Context, id string) ([]string, error) {
	s.count("UserPermissions")
	return s.GormStore.UserPermissions(ctx, id)
}

func (s *countingStore) VisibleResourceGroupIDs(ctx context.Context, id string) ([]string, error) {
	s.count("VisibleResourceGroupIDs")
	return s.GormStore.VisibleResourceGroupIDs(ctx, id)
}

func (s *countingStore) TouchSession(ctx context.Context, id string, at time.Time) error {
	s.count("TouchSession")
	return s.GormStore.TouchSession(ctx, id, at)
}

func (s *countingStore) AppendAuditEvent(ctx context.Context, row storage.AuditEventRow) error {
	s.mu.Lock()
	fail := s.failAudit
	if !fail {
		s.audits[row.Action+"/"+row.Result]++
	}
	s.mu.Unlock()
	if fail {
		return errors.New("audit disk full")
	}
	return s.GormStore.AppendAuditEvent(ctx, row)
}

type testClock struct {
	mu  sync.Mutex
	now time.Time
}

func newTestClock() *testClock {
	return &testClock{now: time.Date(2026, 12, 19, 8, 0, 0, 0, time.UTC)}
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *testClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

type hotPathFixture struct {
	store   *countingStore
	clock   *testClock
	manager *authz.Manager
	user    authz.User
	role    authz.Role
	group   authz.ResourceGroup
	login   authz.LoginResult
}

const hotPathPassword = "correct-horse-battery"

// newHotPathFixture creates a user whose custom role reads resources and
// whose only resource group grant is "media", which holds agent edge-1.
func newHotPathFixture(t *testing.T, options authz.Options) hotPathFixture {
	t.Helper()
	ctx := t.Context()
	store := newCountingStore(t)
	if err := store.SaveAgent(ctx, storage.AgentRow{ID: "edge-1"}); err != nil {
		t.Fatal(err)
	}
	clock := newTestClock()
	options.Now = clock.Now
	manager := authz.NewManager(store, options)
	if err := manager.EnsureDefaults(ctx); err != nil {
		t.Fatal(err)
	}
	role, err := manager.CreateRole(ctx, "hot-reader", "", []string{authz.PermissionResourceRead})
	if err != nil {
		t.Fatal(err)
	}
	user, err := manager.CreateUser(ctx, "hot-user", "", hotPathPassword, []string{role.ID})
	if err != nil {
		t.Fatal(err)
	}
	group, err := manager.CreateResourceGroup(ctx, "media", "")
	if err != nil {
		t.Fatal(err)
	}
	admin := authz.BootstrapActor()
	if err := manager.GrantResourceGroup(ctx, admin, "user", user.ID, group.ID); err != nil {
		t.Fatal(err)
	}
	if err := manager.BindResource(ctx, admin, "agent", "edge-1", group.ID); err != nil {
		t.Fatal(err)
	}
	login, err := manager.Login(ctx, user.Username, hotPathPassword)
	if err != nil {
		t.Fatal(err)
	}
	store.reset()
	return hotPathFixture{store: store, clock: clock, manager: manager, user: user, role: role, group: group, login: login}
}

func hashForTest(token string) string {
	digest := sha256.Sum256([]byte(token))
	return hex.EncodeToString(digest[:])
}

// warm authenticates once so the actor is cached and resets the counters.
func (f hotPathFixture) warm(t *testing.T) authz.Actor {
	t.Helper()
	actor, err := f.manager.AuthenticateSession(t.Context(), f.login.Token)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.manager.AuthenticateSession(t.Context(), f.login.Token); err != nil {
		t.Fatal(err)
	}
	f.store.reset()
	return actor
}

func TestAuthenticateSessionCacheHitSkipsStoreReads(t *testing.T) {
	t.Parallel()
	f := newHotPathFixture(t, authz.Options{})
	ctx := t.Context()

	first, err := f.manager.AuthenticateSession(ctx, f.login.Token)
	if err != nil {
		t.Fatal(err)
	}
	if f.store.get("GetSessionByTokenHash") != 1 || f.store.get("UserPermissions") != 1 || f.store.get("VisibleResourceGroupIDs") != 1 {
		t.Fatalf("first authentication reads = %v, want one load", f.store.calls)
	}
	if f.store.get("TouchSession") != 0 {
		t.Fatalf("authentication right after login touched the session %d times", f.store.get("TouchSession"))
	}
	f.store.reset()

	for i := 0; i < 10; i++ {
		f.clock.Advance(2 * time.Second)
		actor, err := f.manager.AuthenticateSession(ctx, f.login.Token)
		if err != nil {
			t.Fatal(err)
		}
		if actor.ID != first.ID || actor.SessionID != first.SessionID || !actor.Has(authz.PermissionResourceRead) || !actor.CanAccessGroup(f.group.ID) {
			t.Fatalf("cached actor = %+v, want %+v", actor, first)
		}
	}
	if reads := f.store.sessionReads(); reads != 0 {
		t.Fatalf("cache hits read the store %d times: %v", reads, f.store.calls)
	}
	if touches := f.store.get("TouchSession"); touches != 0 {
		t.Fatalf("cache hits within 60s touched the session %d times", touches)
	}

	// The returned actor is a copy: callers cannot corrupt the cache.
	mutated, err := f.manager.AuthenticateSession(ctx, f.login.Token)
	if err != nil {
		t.Fatal(err)
	}
	mutated.Permissions[0] = authz.PermissionAll
	again, err := f.manager.AuthenticateSession(ctx, f.login.Token)
	if err != nil {
		t.Fatal(err)
	}
	if containsString(again.Permissions, authz.PermissionAll) {
		t.Fatalf("cached actor permissions were mutated through a returned copy: %v", again.Permissions)
	}

	// After the 30s TTL the actor is reloaded from the store.
	f.clock.Advance(15 * time.Second) // 35s since the first load
	if _, err := f.manager.AuthenticateSession(ctx, f.login.Token); err != nil {
		t.Fatal(err)
	}
	if f.store.get("GetSessionByTokenHash") != 1 {
		t.Fatalf("authentication after the TTL did not reload the session: %v", f.store.calls)
	}
}

func TestTouchSessionIsCoalescedPerSession(t *testing.T) {
	t.Parallel()
	f := newHotPathFixture(t, authz.Options{})
	ctx := t.Context()
	authenticate := func() {
		t.Helper()
		if _, err := f.manager.AuthenticateSession(ctx, f.login.Token); err != nil {
			t.Fatal(err)
		}
	}
	// Login wrote last_seen at t0.
	authenticate()
	f.clock.Advance(59 * time.Second)
	authenticate()
	if got := f.store.get("TouchSession"); got != 0 {
		t.Fatalf("touches within 60s of login = %d, want 0", got)
	}
	f.clock.Advance(2 * time.Second) // 61s
	authenticate()
	authenticate()
	if got := f.store.get("TouchSession"); got != 1 {
		t.Fatalf("touches after 60s = %d, want 1", got)
	}
	f.clock.Advance(30 * time.Second) // 91s: cache reloads, no touch yet
	authenticate()
	if got := f.store.get("TouchSession"); got != 1 {
		t.Fatalf("touches 30s after the last write = %d, want 1", got)
	}
	f.clock.Advance(31 * time.Second) // 122s
	authenticate()
	if got := f.store.get("TouchSession"); got != 2 {
		t.Fatalf("touches 61s after the last write = %d, want 2", got)
	}

	// A second session of the same user is coalesced independently.
	second, err := f.manager.Login(ctx, f.user.Username, hotPathPassword)
	if err != nil {
		t.Fatal(err)
	}
	f.clock.Advance(61 * time.Second)
	if _, err := f.manager.AuthenticateSession(ctx, second.Token); err != nil {
		t.Fatal(err)
	}
	if got := f.store.get("TouchSession"); got != 3 {
		t.Fatalf("touches after the second session's first window = %d, want 3", got)
	}
	session, err := f.store.GormStore.GetSessionByTokenHash(ctx, hashForTest(second.Token))
	if err != nil {
		t.Fatal(err)
	}
	if !session.LastSeen.Equal(f.clock.Now()) {
		t.Fatalf("last_seen = %v, want %v", session.LastSeen, f.clock.Now())
	}
}

func TestCachedSessionExpiryAndRevocationAreEnforced(t *testing.T) {
	t.Parallel()
	t.Run("expired while cached", func(t *testing.T) {
		t.Parallel()
		f := newHotPathFixture(t, authz.Options{SessionTTL: 10 * time.Second})
		f.warm(t)
		f.clock.Advance(11 * time.Second) // cache entry is 11s old, session expired at 10s
		if _, err := f.manager.AuthenticateSession(t.Context(), f.login.Token); !errors.Is(err, authz.ErrUnauthorized) {
			t.Fatalf("expired cached session error = %v, want unauthorized", err)
		}
		if reads := f.store.sessionReads(); reads != 0 {
			t.Fatalf("expiry was not decided from the cached entry: %v", f.store.calls)
		}
		if _, err := f.manager.AuthenticateSession(t.Context(), f.login.Token); !errors.Is(err, authz.ErrUnauthorized) {
			t.Fatalf("expired session second attempt error = %v, want unauthorized", err)
		}
	})
	t.Run("logout while cached", func(t *testing.T) {
		t.Parallel()
		f := newHotPathFixture(t, authz.Options{})
		actor := f.warm(t)
		if err := f.manager.Logout(t.Context(), actor); err != nil {
			t.Fatal(err)
		}
		assertSessionRevoked(t, f.manager, f.login.Token)
	})
	t.Run("revoked through another manager while cached", func(t *testing.T) {
		t.Parallel()
		f := newHotPathFixture(t, authz.Options{})
		actor := f.warm(t)
		other := authz.NewManager(f.store, authz.Options{})
		if err := other.Logout(t.Context(), actor); err != nil {
			t.Fatal(err)
		}
		assertSessionRevoked(t, f.manager, f.login.Token)
	})
}

func TestActorCacheIsClearedByEveryActorMutation(t *testing.T) {
	t.Parallel()
	admin := authz.BootstrapActor()
	cases := []struct {
		name   string
		mutate func(*testing.T, hotPathFixture, authz.Actor) error
		check  func(*testing.T, hotPathFixture, authz.Actor, error)
	}{
		{name: "logout", mutate: func(t *testing.T, f hotPathFixture, actor authz.Actor) error {
			return f.manager.Logout(t.Context(), actor)
		}, check: wantUnauthorized},
		{name: "create user", mutate: func(t *testing.T, f hotPathFixture, _ authz.Actor) error {
			_, err := f.manager.CreateUser(t.Context(), "other-user", "", hotPathPassword, []string{authz.RoleReadonly})
			return err
		}},
		{name: "update display name", mutate: func(t *testing.T, f hotPathFixture, _ authz.Actor) error {
			_, err := f.manager.SetUserDisplayName(t.Context(), f.user.ID, "Renamed")
			return err
		}},
		{name: "update roles", mutate: func(t *testing.T, f hotPathFixture, _ authz.Actor) error {
			_, err := f.manager.SetUserRoles(t.Context(), f.user.ID, []string{authz.RoleOperator})
			return err
		}, check: func(t *testing.T, _ hotPathFixture, actor authz.Actor, err error) {
			if err != nil || !actor.Has(authz.PermissionResourceWrite) {
				t.Fatalf("actor after role change = %+v err=%v, want resource.write", actor, err)
			}
		}},
		{name: "disable user", mutate: func(t *testing.T, f hotPathFixture, _ authz.Actor) error {
			_, err := f.manager.DisableUser(t.Context(), f.user.ID, true)
			return err
		}, check: wantUnauthorized},
		{name: "delete user", mutate: func(t *testing.T, f hotPathFixture, _ authz.Actor) error {
			return f.manager.DeleteUser(t.Context(), f.user.ID)
		}, check: wantUnauthorized},
		{name: "change password", mutate: func(t *testing.T, f hotPathFixture, _ authz.Actor) error {
			return f.manager.ChangePassword(t.Context(), f.user.ID, hotPathPassword, "new-correct-horse")
		}, check: wantUnauthorized},
		{name: "reset password", mutate: func(t *testing.T, f hotPathFixture, _ authz.Actor) error {
			return f.manager.ResetPassword(t.Context(), f.user.ID, "reset-correct-horse")
		}, check: wantUnauthorized},
		{name: "create role", mutate: func(t *testing.T, f hotPathFixture, _ authz.Actor) error {
			_, err := f.manager.CreateRole(t.Context(), "another-role", "", []string{authz.PermissionResourceRead})
			return err
		}},
		{name: "role permissions", mutate: func(t *testing.T, f hotPathFixture, _ authz.Actor) error {
			_, err := f.manager.SetRolePermissions(t.Context(), f.role.ID, nil)
			return err
		}, check: func(t *testing.T, _ hotPathFixture, actor authz.Actor, err error) {
			if err != nil || actor.Has(authz.PermissionResourceRead) {
				t.Fatalf("actor after permission removal = %+v err=%v, want no resource.read", actor, err)
			}
		}},
		{name: "create resource group", mutate: func(t *testing.T, f hotPathFixture, _ authz.Actor) error {
			_, err := f.manager.CreateResourceGroup(t.Context(), "studio", "")
			return err
		}},
		{name: "update resource group", mutate: func(t *testing.T, f hotPathFixture, _ authz.Actor) error {
			_, err := f.manager.UpdateResourceGroup(t.Context(), admin, f.group.ID, "media-renamed", "")
			return err
		}},
		{name: "delete resource group", mutate: func(t *testing.T, f hotPathFixture, _ authz.Actor) error {
			group, err := f.manager.CreateResourceGroup(t.Context(), "empty", "")
			if err != nil {
				return err
			}
			// Re-warm the cache after the create, then delete.
			if _, err := f.manager.AuthenticateSession(t.Context(), f.login.Token); err != nil {
				return err
			}
			return f.manager.DeleteResourceGroup(t.Context(), admin, group.ID)
		}},
		{name: "grant resource group", mutate: func(t *testing.T, f hotPathFixture, _ authz.Actor) error {
			group, err := f.manager.CreateResourceGroup(t.Context(), "studio", "")
			if err != nil {
				return err
			}
			if _, err := f.manager.AuthenticateSession(t.Context(), f.login.Token); err != nil {
				return err
			}
			return f.manager.GrantResourceGroup(t.Context(), admin, "user", f.user.ID, group.ID)
		}, check: func(t *testing.T, f hotPathFixture, actor authz.Actor, err error) {
			if err != nil || len(actor.VisibleResourceGroups) != 2 {
				t.Fatalf("actor after grant = %+v err=%v, want two groups", actor, err)
			}
		}},
		{name: "revoke resource group grant", mutate: func(t *testing.T, f hotPathFixture, _ authz.Actor) error {
			return f.manager.RevokeResourceGroupGrant(t.Context(), admin, "user", f.user.ID, f.group.ID)
		}, check: func(t *testing.T, f hotPathFixture, actor authz.Actor, err error) {
			if err != nil || actor.CanAccessGroup(f.group.ID) {
				t.Fatalf("actor after revoke = %+v err=%v, want no media group", actor, err)
			}
		}},
		{name: "bind resource", mutate: func(t *testing.T, f hotPathFixture, _ authz.Actor) error {
			return f.manager.BindResource(t.Context(), admin, "agent", "edge-1", authz.DefaultResourceGroup)
		}},
		{name: "unbind resource", mutate: func(t *testing.T, f hotPathFixture, _ authz.Actor) error {
			return f.manager.UnbindResource(t.Context(), admin, "agent", "edge-1")
		}},
		{name: "audited mutation", mutate: func(t *testing.T, f hotPathFixture, _ authz.Actor) error {
			return f.manager.AuditedMutation(t.Context(), admin, "access.user.update", "user", f.user.ID, "", nil, func(tx *authz.Manager) (string, error) {
				_, err := tx.SetUserRoles(t.Context(), f.user.ID, []string{authz.RoleReadonly})
				return f.user.ID, err
			})
		}, check: func(t *testing.T, f hotPathFixture, actor authz.Actor, err error) {
			if err != nil || !actor.CanAccessGroup(f.group.ID) || !actor.CanAccessGroup(authz.DefaultResourceGroup) {
				t.Fatalf("actor after audited role change = %+v err=%v, want default group via readonly", actor, err)
			}
		}},
		{name: "ensure defaults", mutate: func(t *testing.T, f hotPathFixture, _ authz.Actor) error {
			return f.manager.EnsureDefaults(t.Context())
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newHotPathFixture(t, authz.Options{})
			actor := f.warm(t)
			if err := tc.mutate(t, f, actor); err != nil {
				t.Fatalf("mutation: %v", err)
			}
			f.store.reset()
			reloaded, err := f.manager.AuthenticateSession(t.Context(), f.login.Token)
			if f.store.get("GetSessionByTokenHash") != 1 {
				t.Fatalf("authentication after %s served the cached actor: %v", tc.name, f.store.calls)
			}
			if tc.check != nil {
				tc.check(t, f, reloaded, err)
				return
			}
			if err != nil {
				t.Fatalf("authentication after %s: %v", tc.name, err)
			}
		})
	}
}

// The actor cache generation is per store: mutations and explicit
// invalidation through any Manager over the same store evict cached actors,
// while Managers over other stores (parallel tests, other databases) do not.
func TestActorCacheInvalidationIsScopedToTheStore(t *testing.T) {
	t.Parallel()
	f := newHotPathFixture(t, authz.Options{})
	f.warm(t)

	unrelated := authz.NewManager(newSecurityStore(t), authz.Options{})
	if err := unrelated.EnsureDefaults(t.Context()); err != nil {
		t.Fatal(err)
	}
	role, err := unrelated.CreateRole(t.Context(), "unrelated-role", "", []string{authz.PermissionResourceRead})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := unrelated.CreateUser(t.Context(), "unrelated-user", "", hotPathPassword, []string{role.ID}); err != nil {
		t.Fatal(err)
	}
	unrelated.InvalidateActorCache()
	if _, err := f.manager.AuthenticateSession(t.Context(), f.login.Token); err != nil {
		t.Fatal(err)
	}
	if reads := f.store.sessionReads(); reads != 0 {
		t.Fatalf("mutations over another store evicted the cached actor: %v", f.store.calls)
	}

	sibling := authz.NewManager(f.store, authz.Options{})
	sibling.InvalidateActorCache()
	if _, err := f.manager.AuthenticateSession(t.Context(), f.login.Token); err != nil {
		t.Fatal(err)
	}
	if got := f.store.get("GetSessionByTokenHash"); got != 1 {
		t.Fatalf("explicit invalidation through a Manager over the same store kept the cached actor: %v", f.store.calls)
	}

	f.store.reset()
	if _, err := sibling.CreateResourceGroup(t.Context(), "sibling-group", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := f.manager.AuthenticateSession(t.Context(), f.login.Token); err != nil {
		t.Fatal(err)
	}
	if got := f.store.get("GetSessionByTokenHash"); got != 1 {
		t.Fatalf("a mutation through a Manager over the same store kept the cached actor: %v", f.store.calls)
	}
}

func wantUnauthorized(t *testing.T, _ hotPathFixture, _ authz.Actor, err error) {
	t.Helper()
	if !errors.Is(err, authz.ErrUnauthorized) {
		t.Fatalf("authentication error = %v, want unauthorized", err)
	}
}

func TestDeniedAuthorizationChecksAreAlwaysAudited(t *testing.T) {
	t.Parallel()
	f := newHotPathFixture(t, authz.Options{})
	actor := f.warm(t)
	for i := 0; i < 3; i++ {
		if err := f.manager.Authorize(t.Context(), actor, authz.PermissionSystemAdmin, "api", "/panel-api/system", ""); !errors.Is(err, authz.ErrForbidden) {
			t.Fatalf("Authorize() error = %v, want forbidden", err)
		}
		if err := f.manager.AuthorizeResource(t.Context(), actor, authz.PermissionResourceWrite, "agent", "edge-1"); !errors.Is(err, authz.ErrForbidden) {
			t.Fatalf("AuthorizeResource() error = %v, want forbidden", err)
		}
	}
	if got := f.store.auditRows("authorization.check", "denied"); got != 6 {
		t.Fatalf("denied audit rows = %d, want 6", got)
	}
	// A denied audit that cannot be written still fails closed.
	f.store.mu.Lock()
	f.store.failAudit = true
	f.store.mu.Unlock()
	if err := f.manager.Authorize(t.Context(), actor, authz.PermissionSystemAdmin, "api", "/panel-api/system", ""); !errors.Is(err, authz.ErrAuditUnavailable) {
		t.Fatalf("Authorize() with failing audit error = %v, want audit unavailable", err)
	}
}

func TestSuccessfulAuthorizationChecksAreDeduplicatedPerWindow(t *testing.T) {
	t.Parallel()
	f := newHotPathFixture(t, authz.Options{})
	ctx := t.Context()
	actor := f.warm(t)
	authorize := func(permission, targetKind, targetID, group string) {
		t.Helper()
		if err := f.manager.Authorize(ctx, actor, permission, targetKind, targetID, group); err != nil {
			t.Fatalf("Authorize(%s, %s, %s, %s) error = %v", permission, targetKind, targetID, group, err)
		}
	}
	rows := func() int { return f.store.auditRows("authorization.check", "success") }

	authorize(authz.PermissionResourceRead, "api", "/panel-api/agents", "")
	authorize(authz.PermissionResourceRead, "api", "/panel-api/services", "")
	for i := 0; i < 5; i++ {
		if err := f.manager.AuthorizeResource(ctx, actor, authz.PermissionResourceRead, "agent", "edge-1"); err != nil {
			t.Fatal(err)
		}
	}
	if got := rows(); got != 2 {
		t.Fatalf("success rows = %d, want 2 (one per actor/permission/kind/group)", got)
	}
	// A different permission, target kind or group is a different key.
	authorize(authz.PermissionResourceRead, "agent", "edge-x", "")
	authorize(authz.PermissionResourceRead, "api", "/panel-api/agents", f.group.ID)
	if got := rows(); got != 4 {
		t.Fatalf("success rows after new keys = %d, want 4", got)
	}
	// Another actor is a different key.
	other := authz.BootstrapActor()
	if err := f.manager.Authorize(ctx, other, authz.PermissionResourceRead, "api", "/panel-api/agents", ""); err != nil {
		t.Fatal(err)
	}
	if got := rows(); got != 5 {
		t.Fatalf("success rows after another actor = %d, want 5", got)
	}

	f.clock.Advance(59 * time.Second)
	authorize(authz.PermissionResourceRead, "api", "/panel-api/agents", "")
	if got := rows(); got != 5 {
		t.Fatalf("success rows inside the window = %d, want 5", got)
	}
	f.clock.Advance(2 * time.Second)
	authorize(authz.PermissionResourceRead, "api", "/panel-api/agents", "")
	authorize(authz.PermissionResourceRead, "api", "/panel-api/agents", "")
	if got := rows(); got != 6 {
		t.Fatalf("success rows after the window = %d, want 6", got)
	}

	// A failed write is not remembered: the next check writes again.
	f.clock.Advance(61 * time.Second)
	f.store.mu.Lock()
	f.store.failAudit = true
	f.store.mu.Unlock()
	if err := f.manager.Authorize(ctx, actor, authz.PermissionResourceRead, "api", "/panel-api/agents", ""); !errors.Is(err, authz.ErrAuditUnavailable) {
		t.Fatalf("Authorize() with failing audit error = %v, want audit unavailable", err)
	}
	f.store.mu.Lock()
	f.store.failAudit = false
	f.store.mu.Unlock()
	authorize(authz.PermissionResourceRead, "api", "/panel-api/agents", "")
	if got := rows(); got != 7 {
		t.Fatalf("success rows after a failed write = %d, want 7", got)
	}
	// Other audit actions are not deduplicated.
	for i := 0; i < 2; i++ {
		if err := f.manager.Audit(ctx, actor, "quota.consume", "resource_group", f.group.ID, f.group.ID, "success", "", nil); err != nil {
			t.Fatal(err)
		}
	}
	if got := f.store.auditRows("quota.consume", "success"); got != 2 {
		t.Fatalf("quota.consume rows = %d, want 2", got)
	}
}
