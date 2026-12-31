//go:build !fast && !integration

package authz_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	"gorm.io/gorm"
)

func TestConsumeQuotaUsesStrictestPolicyAtomically(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := newSecurityStore(t)
	manager := authz.NewManager(store, authz.Options{})
	if err := manager.EnsureDefaults(ctx); err != nil {
		t.Fatalf("EnsureDefaults() error = %v", err)
	}
	user, err := manager.CreateUser(ctx, "operator", "", "correct-horse-battery", []string{authz.RoleOperator})
	if err != nil {
		t.Fatalf("CreateUser() error = %v", err)
	}
	login, err := manager.Login(ctx, user.Username, "correct-horse-battery")
	if err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	for _, policy := range []storage.QuotaPolicyRow{
		{SubjectKind: "user", SubjectID: user.ID, ResourceGroupID: authz.DefaultResourceGroup, Metric: authz.QuotaRules, Limit: 2, RecoveryCondition: "delete a rule"},
		{SubjectKind: "role", SubjectID: authz.RoleOperator, ResourceGroupID: authz.DefaultResourceGroup, Metric: authz.QuotaRules, Limit: 1, RecoveryCondition: "delete a rule"},
	} {
		if _, err := manager.UpsertQuotaPolicy(ctx, authz.BootstrapActor(), policy); err != nil {
			t.Fatalf("UpsertQuotaPolicy() error = %v", err)
		}
	}
	var wg sync.WaitGroup
	errorsSeen := make(chan error, 2)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := manager.ConsumeQuota(ctx, login.Actor, authz.DefaultResourceGroup, authz.QuotaRules, 1)
			errorsSeen <- err
		}()
	}
	wg.Wait()
	close(errorsSeen)
	successes := 0
	denied := 0
	for err := range errorsSeen {
		switch {
		case err == nil:
			successes++
		case errors.Is(err, storage.ErrQuotaExceeded):
			denied++
		default:
			t.Fatalf("ConsumeQuota() error = %v", err)
		}
	}
	if successes != 1 || denied != 1 {
		t.Fatalf("quota results successes=%d denied=%d, want 1/1", successes, denied)
	}
}

func TestLastAdministratorProtection(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	manager := newAccessManager(t)
	admin, err := manager.CreateUser(ctx, "root", "Root", "correct-horse-battery", []string{authz.RoleAdministrator})
	if err != nil {
		t.Fatal(err)
	}
	operator, err := manager.CreateUser(ctx, "ops", "Ops", "correct-horse-battery", []string{authz.RoleOperator})
	if err != nil {
		t.Fatal(err)
	}
	adminLogin, err := manager.Login(ctx, admin.Username, "correct-horse-battery")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.DisableUser(ctx, admin.ID, true); !errors.Is(err, authz.ErrLastAdministrator) {
		t.Fatalf("DisableUser(last admin) error = %v, want last administrator", err)
	}
	if err := manager.DeleteUser(ctx, admin.ID); !errors.Is(err, authz.ErrLastAdministrator) {
		t.Fatalf("DeleteUser(last admin) error = %v, want last administrator", err)
	}
	if _, err := manager.SetUserRoles(ctx, admin.ID, []string{authz.RoleOperator}); !errors.Is(err, authz.ErrLastAdministrator) {
		t.Fatalf("SetUserRoles(last admin) error = %v, want last administrator", err)
	}
	if _, err := manager.SetUserRoles(ctx, admin.ID, nil); !errors.Is(err, authz.ErrInvalidInput) {
		t.Fatalf("SetUserRoles(empty) error = %v, want invalid input", err)
	}
	current, err := manager.GetUser(ctx, admin.ID)
	if err != nil {
		t.Fatal(err)
	}
	if current.Disabled || !containsString(current.RoleIDs, authz.RoleAdministrator) {
		t.Fatalf("last admin mutated after rejected protection: %+v", current)
	}
	if _, err := manager.AuthenticateSession(ctx, adminLogin.Token); err != nil {
		t.Fatalf("AuthenticateSession() after rejected last-admin disable error = %v", err)
	}

	second, err := manager.CreateUser(ctx, "root-2", "Root 2", "correct-horse-battery", []string{authz.RoleAdministrator})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.DisableUser(ctx, admin.ID, true); err != nil {
		t.Fatalf("DisableUser(second admin remains) error = %v", err)
	}
	if _, err := manager.DisableUser(ctx, second.ID, true); !errors.Is(err, authz.ErrLastAdministrator) {
		t.Fatalf("DisableUser(remaining admin) error = %v, want last administrator", err)
	}
	if err := manager.DeleteUser(ctx, operator.ID); err != nil {
		t.Fatalf("DeleteUser(operator) error = %v", err)
	}
	if _, err := manager.GetUser(ctx, operator.ID); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("GetUser(deleted operator) error = %v, want not found", err)
	}

	starRole, err := manager.CreateRole(ctx, "star-admin", "", []string{authz.PermissionAll})
	if err != nil {
		t.Fatal(err)
	}
	starUser, err := manager.CreateUser(ctx, "star", "Star", "correct-horse-battery", []string{starRole.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.DisableUser(ctx, second.ID, true); err != nil {
		t.Fatalf("DisableUser(builtin admin while * remains) error = %v", err)
	}
	if _, err := manager.SetUserRoles(ctx, starUser.ID, []string{authz.RoleReadonly}); !errors.Is(err, authz.ErrLastAdministrator) {
		t.Fatalf("SetUserRoles(* holder) error = %v, want last administrator", err)
	}
}

func TestChangeAndResetPasswordRevokeSessions(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	manager := newAccessManager(t)
	user, err := manager.CreateUser(ctx, "alice", "Alice", "correct-horse-battery", []string{authz.RoleOperator})
	if err != nil {
		t.Fatal(err)
	}
	first, err := manager.Login(ctx, user.Username, "correct-horse-battery")
	if err != nil {
		t.Fatal(err)
	}
	second, err := manager.Login(ctx, user.Username, "correct-horse-battery")
	if err != nil {
		t.Fatal(err)
	}
	actor := authz.BootstrapActor()
	err = manager.AuditedMutation(ctx, actor, "access.user.password.change", "user", user.ID, "", map[string]any{"password": "correct-horse-battery", "new_password": "new-correct-horse"}, func(tx *authz.Manager) (string, error) {
		return user.ID, tx.ChangePassword(ctx, user.ID, "correct-horse-battery", "new-correct-horse")
	})
	if err != nil {
		t.Fatalf("ChangePassword() error = %v", err)
	}
	assertSessionRevoked(t, manager, first.Token)
	assertSessionRevoked(t, manager, second.Token)
	if _, err := manager.Login(ctx, user.Username, "correct-horse-battery"); !errors.Is(err, authz.ErrInvalidCredentials) {
		t.Fatalf("Login(old password) error = %v, want invalid credentials", err)
	}
	afterChange, err := manager.Login(ctx, user.Username, "new-correct-horse")
	if err != nil {
		t.Fatalf("Login(new password) error = %v", err)
	}

	err = manager.AuditedMutation(ctx, actor, "access.user.password.reset", "user", user.ID, "", map[string]any{"new_password": "reset-correct-horse"}, func(tx *authz.Manager) (string, error) {
		return user.ID, tx.ResetPassword(ctx, user.ID, "reset-correct-horse")
	})
	if err != nil {
		t.Fatalf("ResetPassword() error = %v", err)
	}
	assertSessionRevoked(t, manager, afterChange.Token)
	if _, err := manager.Login(ctx, user.Username, "new-correct-horse"); !errors.Is(err, authz.ErrInvalidCredentials) {
		t.Fatalf("Login(pre-reset password) error = %v, want invalid credentials", err)
	}
	if _, err := manager.Login(ctx, user.Username, "reset-correct-horse"); err != nil {
		t.Fatalf("Login(reset password) error = %v", err)
	}
	assertAuditHasNoSecretMaterial(t, manager)
	reloaded, err := manager.GetUser(ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	assertUserHasNoSecretMaterial(t, reloaded)
}

func TestResourceGroupGrantRevokeMoveAndUnbindFallback(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newSecurityStore(t)
	if err := store.SaveAgent(ctx, storage.AgentRow{ID: "edge-1", Name: "edge-1"}); err != nil {
		t.Fatal(err)
	}
	manager := authz.NewManager(store, authz.Options{})
	if err := manager.EnsureDefaults(ctx); err != nil {
		t.Fatal(err)
	}
	admin := authz.BootstrapActor()
	role, err := manager.CreateRole(ctx, "grant-reader", "", []string{authz.PermissionResourceRead})
	if err != nil {
		t.Fatal(err)
	}
	user, err := manager.CreateUser(ctx, "grant-user", "", "correct-horse-battery", []string{role.ID})
	if err != nil {
		t.Fatal(err)
	}
	source, err := manager.CreateResourceGroup(ctx, "source-group", "")
	if err != nil {
		t.Fatal(err)
	}
	target, err := manager.CreateResourceGroup(ctx, "target-group", "")
	if err != nil {
		t.Fatal(err)
	}
	err = manager.AuditedMutation(ctx, admin, "access.resource_group.grant", "user", user.ID, source.ID, nil, func(tx *authz.Manager) (string, error) {
		return user.ID, tx.GrantResourceGroup(ctx, admin, "user", user.ID, source.ID)
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.GrantResourceGroup(ctx, admin, "user", user.ID, source.ID); err != nil {
		t.Fatalf("duplicate GrantResourceGroup() error = %v", err)
	}
	if err := manager.GrantResourceGroup(ctx, admin, "user", user.ID, target.ID); err != nil {
		t.Fatal(err)
	}
	if err := manager.BindResource(ctx, admin, "agent", "edge-1", source.ID); err != nil {
		t.Fatal(err)
	}
	sourceDetail, err := manager.GetResourceGroup(ctx, admin, source.ID)
	if err != nil {
		t.Fatal(err)
	}
	matchingGrants := 0
	for _, grant := range sourceDetail.Grants {
		if grant.SubjectKind == "user" && grant.SubjectID == user.ID && grant.ResourceGroupID == source.ID {
			matchingGrants++
		}
	}
	if matchingGrants != 1 {
		t.Fatalf("duplicate grant count = %d, want 1: %+v", matchingGrants, sourceDetail.Grants)
	}

	login, err := manager.Login(ctx, user.Username, "correct-horse-battery")
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.AuthorizeResource(ctx, login.Actor, authz.PermissionResourceRead, "agent", "edge-1"); err != nil {
		t.Fatal(err)
	}
	err = manager.AuditedMutation(ctx, admin, "access.resource.move", "agent", "edge-1", target.ID, nil, func(tx *authz.Manager) (string, error) {
		return "edge-1", tx.BindResource(ctx, admin, "agent", "edge-1", target.ID)
	})
	if err != nil {
		t.Fatal(err)
	}
	binding, err := store.GetResourceBinding(ctx, "agent", "edge-1")
	if err != nil {
		t.Fatal(err)
	}
	if binding.ResourceGroupID != target.ID {
		t.Fatalf("moved binding group = %q, want %s", binding.ResourceGroupID, target.ID)
	}
	sourceAfterMove, err := manager.GetResourceGroup(ctx, admin, source.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, member := range sourceAfterMove.Members["agent"] {
		if member.ID == "edge-1" {
			t.Fatalf("moved resource still in source members: %+v", sourceAfterMove.Members)
		}
	}
	targetDetail, err := manager.GetResourceGroup(ctx, admin, target.ID)
	if err != nil {
		t.Fatal(err)
	}
	foundTarget := false
	for _, member := range targetDetail.Members["agent"] {
		if member.ID == "edge-1" {
			foundTarget = true
		}
	}
	if !foundTarget {
		t.Fatalf("moved resource missing from target members: %+v", targetDetail.Members)
	}
	refreshed, err := manager.AuthenticateSession(ctx, login.Token)
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.AuthorizeResource(ctx, refreshed, authz.PermissionResourceRead, "agent", "edge-1"); err != nil {
		t.Fatalf("AuthorizeResource() after move error = %v", err)
	}

	err = manager.AuditedMutation(ctx, admin, "access.resource_group.revoke", "user", user.ID, target.ID, nil, func(tx *authz.Manager) (string, error) {
		return user.ID, tx.RevokeResourceGroupGrant(ctx, admin, "user", user.ID, target.ID)
	})
	if err != nil {
		t.Fatal(err)
	}
	afterRevoke, err := manager.AuthenticateSession(ctx, login.Token)
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.AuthorizeResource(ctx, afterRevoke, authz.PermissionResourceRead, "agent", "edge-1"); !errors.Is(err, authz.ErrForbidden) {
		t.Fatalf("AuthorizeResource() after revoke error = %v, want forbidden", err)
	}

	err = manager.AuditedMutation(ctx, admin, "access.resource.unbind", "agent", "edge-1", "", nil, func(tx *authz.Manager) (string, error) {
		return "edge-1", tx.UnbindResource(ctx, admin, "agent", "edge-1")
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.GetResourceBinding(ctx, "agent", "edge-1"); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("GetResourceBinding() after unbind error = %v, want not found", err)
	}
	unboundCatalog, err := manager.ListResources(ctx, admin, "agent", "edge-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(unboundCatalog) != 1 || unboundCatalog[0].ResourceGroupID != authz.DefaultResourceGroup {
		t.Fatalf("unbound catalog = %+v, want default", unboundCatalog)
	}
	allowed, err := manager.CanAccessResource(ctx, afterRevoke, "agent", "edge-1")
	if err != nil {
		t.Fatal(err)
	}
	if allowed {
		t.Fatal("scoped actor still sees unbound resource without default grant")
	}
	operator, err := manager.CreateUser(ctx, "ops", "", "correct-horse-battery", []string{authz.RoleOperator})
	if err != nil {
		t.Fatal(err)
	}
	opsLogin, err := manager.Login(ctx, operator.Username, "correct-horse-battery")
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.AuthorizeResource(ctx, opsLogin.Actor, authz.PermissionResourceRead, "agent", "edge-1"); err != nil {
		t.Fatalf("default fallback after unbind = %v", err)
	}
}

var securityStoreTemplate struct {
	once sync.Once
	data []byte
	err  error
}

func newSecurityStore(t *testing.T) *storage.GormStore {
	t.Helper()
	if testing.Short() {
		t.Skip("SQLite-backed authorization scenarios run in the full test tier")
	}
	securityStoreTemplate.once.Do(func() {
		root, err := os.MkdirTemp("", "nre-authz-template-")
		if err != nil {
			securityStoreTemplate.err = err
			return
		}
		defer os.RemoveAll(root)
		store, err := storage.NewStore(storage.StoreConfig{Driver: "sqlite", DataRoot: root, LocalAgentID: "local"})
		if err != nil {
			securityStoreTemplate.err = err
			return
		}
		if err := store.Close(); err != nil {
			securityStoreTemplate.err = err
			return
		}
		securityStoreTemplate.data, securityStoreTemplate.err = os.ReadFile(filepath.Join(root, "panel.db"))
	})
	if securityStoreTemplate.err != nil {
		t.Fatal(securityStoreTemplate.err)
	}
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "panel.db"), securityStoreTemplate.data, 0o600); err != nil {
		t.Fatal(err)
	}
	dsn := filepath.Join(root, "panel.db") + "?_pragma=journal_mode(MEMORY)&_pragma=synchronous(OFF)&_pragma=busy_timeout(5000)&_pragma=temp_store(MEMORY)"
	store, err := storage.NewStore(storage.StoreConfig{Driver: "sqlite", DSN: dsn, DataRoot: root, LocalAgentID: "local", SkipBootstrapSchema: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func newAccessManager(t *testing.T) *authz.Manager {
	t.Helper()
	manager := authz.NewManager(newSecurityStore(t), authz.Options{})
	if err := manager.EnsureDefaults(t.Context()); err != nil {
		t.Fatalf("EnsureDefaults() error = %v", err)
	}
	return manager
}

func assertUserHasNoSecretMaterial(t *testing.T, user authz.User) {
	t.Helper()
	encoded, err := json.Marshal(user)
	if err != nil {
		t.Fatal(err)
	}
	lower := strings.ToLower(string(encoded))
	for _, marker := range []string{"password", "password_hash", "correct-horse", "new-correct", "reset-correct"} {
		if strings.Contains(lower, strings.ToLower(marker)) {
			t.Fatalf("user payload contains secret material %q: %s", marker, encoded)
		}
	}
}

func assertSessionRevoked(t *testing.T, manager *authz.Manager, token string) {
	t.Helper()
	if _, err := manager.AuthenticateSession(t.Context(), token); !errors.Is(err, authz.ErrUnauthorized) {
		t.Fatalf("AuthenticateSession() error = %v, want unauthorized", err)
	}
}

func assertAuditHasNoSecretMaterial(t *testing.T, manager *authz.Manager) {
	t.Helper()
	events, err := manager.ListAuditEvents(t.Context(), 100)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(events)
	if err != nil {
		t.Fatal(err)
	}
	lower := strings.ToLower(string(encoded))
	for _, marker := range []string{"correct-horse-battery", "new-correct-horse", "reset-correct-horse"} {
		if strings.Contains(lower, marker) {
			t.Fatalf("audit events contain password material %q: %s", marker, encoded)
		}
	}
	foundRedaction := false
	for _, event := range events {
		if event.Metadata == nil {
			continue
		}
		for key, value := range event.Metadata {
			if strings.Contains(strings.ToLower(key), "password") {
				if value != "[REDACTED]" {
					t.Fatalf("audit metadata %q = %#v, want [REDACTED]", key, value)
				}
				foundRedaction = true
			}
		}
	}
	if !foundRedaction {
		t.Fatal("expected password keys in audit metadata to be redacted")
	}
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
