package storage

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrQuotaExceeded                = errors.New("quota exceeded")
	ErrQuotaActorRequired           = errors.New("quota actor required")
	ErrCertificateTargetsCrossGroup = errors.New("certificate targets span resource groups")
	ErrCertificateGroupMismatch     = errors.New("certificate resource group does not match target agents")
	ErrUsernameTaken                = errors.New("unique username constraint")
	ErrLastFullAdministrator        = errors.New("last full administrator protected")
	ErrBuiltinResourceGroup         = errors.New("builtin resource group protected")
	ErrResourceGroupNameTaken       = errors.New("unique resource group name constraint")
	ErrResourceGroupHasDependencies = errors.New("resource group still has dependencies")
)

// ResourceGroupHasDependenciesError lists the grant and binding rows that still
// pin a custom group. Callers must revoke or unbind these before delete.
type ResourceGroupHasDependenciesError struct {
	ResourceGroupID string
	Grants          []ResourceGroupGrantRow
	Bindings        []ResourceBindingRow
}

func (e *ResourceGroupHasDependenciesError) Error() string {
	return ErrResourceGroupHasDependencies.Error()
}

func (e *ResourceGroupHasDependenciesError) Unwrap() error {
	return ErrResourceGroupHasDependencies
}

func (e *ResourceGroupHasDependenciesError) Details() map[string]any {
	if e == nil {
		return map[string]any{"grants": []map[string]string{}, "bindings": []map[string]string{}}
	}
	grants := make([]map[string]string, 0, len(e.Grants))
	for _, grant := range e.Grants {
		grants = append(grants, map[string]string{
			"subject_kind": grant.SubjectKind,
			"subject_id":   grant.SubjectID,
		})
	}
	bindings := make([]map[string]string, 0, len(e.Bindings))
	for _, binding := range e.Bindings {
		bindings = append(bindings, map[string]string{
			"resource_kind": binding.ResourceKind,
			"resource_id":   binding.ResourceID,
		})
	}
	return map[string]any{"grants": grants, "bindings": bindings}
}

type ResourceGroupCounts struct {
	GrantCount    int64 `json:"grant_count"`
	ResourceCount int64 `json:"resource_count"`
}

// ResourceCatalogItem is one existing resource of a ResourceExists kind, with
// the group resolved by the binding unique key and default fallback.
type ResourceCatalogItem struct {
	Kind            string `json:"kind"`
	ID              string `json:"id"`
	Name            string `json:"name"`
	Context         string `json:"context,omitempty"`
	ResourceGroupID string `json:"resource_group_id"`
}

const defaultResourceGroupID = "default"

const (
	agentBandwidthMetric    = "bandwidth_bytes_per_second"
	agentBandwidthFreshness = 2 * time.Minute
)

func (s *GormStore) SecurityStoreAvailable() bool {
	return s != nil && s.db != nil && s.databaseLifecycle != nil
}

// SecurityTransaction lets the authz and vault layers couple their durable
// audit event to the protected mutation. A transaction-scoped store reuses the
// existing transaction so security helpers can be composed inside revision
// mutations without opening nested transactions.
func (s *GormStore) SecurityTransaction(ctx context.Context, fn func(*GormStore) error) error {
	if s == nil || fn == nil {
		return gorm.ErrInvalidDB
	}
	if s.transactionScoped {
		return fn(s)
	}
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		return fn(s.transactionView(tx))
	})
}

type QuotaDecision struct {
	Metric            string     `json:"metric"`
	ResourceGroupID   string     `json:"resource_group_id"`
	Current           int64      `json:"current"`
	Limit             int64      `json:"limit"`
	Allowed           bool       `json:"allowed"`
	ExceedAction      string     `json:"exceed_action"`
	RecoveryCondition string     `json:"recovery_condition"`
	ResetAt           *time.Time `json:"reset_at,omitempty"`
}

type QuotaExceededError struct {
	Decision QuotaDecision
}

func (e *QuotaExceededError) Error() string { return ErrQuotaExceeded.Error() }

func (e *QuotaExceededError) Unwrap() error { return ErrQuotaExceeded }

type QuotaActor struct {
	UserID        string
	SessionID     string
	CorrelationID string
	Bootstrap     bool
}

type quotaActorContextKey struct{}

func WithQuotaActor(ctx context.Context, actor QuotaActor) context.Context {
	return context.WithValue(ctx, quotaActorContextKey{}, actor)
}

func QuotaActorFromContext(ctx context.Context) (QuotaActor, bool) {
	actor, ok := ctx.Value(quotaActorContextKey{}).(QuotaActor)
	return actor, ok && strings.TrimSpace(actor.UserID) != ""
}

func (s *GormStore) CreateUser(ctx context.Context, row UserRow) error {
	return s.writeTransaction(ctx, func(tx *gorm.DB) error { return createUserTx(tx, row) })
}

func (s *GormStore) CreateUserWithRoleBindings(ctx context.Context, row UserRow, bindings []RoleBindingRow) error {
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		if err := createUserTx(tx, row); err != nil {
			return err
		}
		for _, binding := range bindings {
			if binding.UserID != row.ID {
				return fmt.Errorf("role binding user %q does not match created user %q", binding.UserID, row.ID)
			}
			if err := tx.Create(&binding).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func createUserTx(tx *gorm.DB, row UserRow) error {
	row.Username = strings.ToLower(strings.TrimSpace(row.Username))
	if row.Username == "" {
		return fmt.Errorf("username is required")
	}
	var existing UserRow
	err := tx.Where("username = ?", row.Username).First(&existing).Error
	if err == nil {
		return ErrUsernameTaken
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	if err := tx.Create(&row).Error; err != nil {
		if isDuplicateKeyError(err) {
			return ErrUsernameTaken
		}
		return err
	}
	return nil
}

func (s *GormStore) SaveUser(ctx context.Context, row UserRow) error {
	row.UpdatedAt = time.Now().UTC()
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		// Username is immutable after create; password changes keep using this
		// helper only when the caller also revokes that user's sessions.
		result := tx.Model(&UserRow{}).Where("id = ?", row.ID).Updates(map[string]any{
			"display_name": row.DisplayName, "password_hash": row.PasswordHash,
			"disabled": row.Disabled, "auth_revision": row.AuthRevision, "updated_at": row.UpdatedAt,
		})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return nil
	})
}

func (s *GormStore) DeleteUser(ctx context.Context, userID string) error {
	if strings.TrimSpace(userID) == "" {
		return fmt.Errorf("user id is required")
	}
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ?", userID).Delete(&RoleBindingRow{}).Error; err != nil {
			return err
		}
		if err := tx.Where("subject_kind = ? AND subject_id = ?", "user", userID).Delete(&ResourceGroupGrantRow{}).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", userID).Delete(&SessionRow{}).Error; err != nil {
			return err
		}
		result := tx.Where("id = ?", userID).Delete(&UserRow{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return nil
	})
}

func (s *GormStore) GetUser(ctx context.Context, id string) (UserRow, error) {
	var row UserRow
	err := s.db.WithContext(ctx).Where("id = ?", id).First(&row).Error
	return row, err
}

func (s *GormStore) GetUserByUsername(ctx context.Context, username string) (UserRow, error) {
	var row UserRow
	err := s.db.WithContext(ctx).Where("username = ?", strings.ToLower(strings.TrimSpace(username))).First(&row).Error
	return row, err
}

func (s *GormStore) ListUsers(ctx context.Context) ([]UserRow, error) {
	return s.ListUsersFiltered(ctx, "")
}

func (s *GormStore) ListUsersFiltered(ctx context.Context, q string) ([]UserRow, error) {
	query := s.db.WithContext(ctx).Model(&UserRow{})
	q = strings.ToLower(strings.TrimSpace(q))
	if q != "" {
		like := "%" + q + "%"
		query = query.Where("LOWER(username) LIKE ? OR LOWER(COALESCE(display_name, '')) LIKE ?", like, like)
	}
	var rows []UserRow
	err := query.Order("username ASC").Find(&rows).Error
	return rows, err
}

func (s *GormStore) CreateSession(ctx context.Context, row SessionRow) error {
	return s.writeTransaction(ctx, func(tx *gorm.DB) error { return tx.Create(&row).Error })
}

func (s *GormStore) GetSessionByTokenHash(ctx context.Context, tokenHash string) (SessionRow, error) {
	var row SessionRow
	err := s.db.WithContext(ctx).Where("token_hash = ?", tokenHash).First(&row).Error
	return row, err
}

func (s *GormStore) TouchSession(ctx context.Context, id string, at time.Time) error {
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		return tx.Model(&SessionRow{}).Where("id = ? AND revoked_at IS NULL", id).Update("last_seen", at).Error
	})
}

func (s *GormStore) RevokeSession(ctx context.Context, id string, at time.Time) error {
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		return tx.Model(&SessionRow{}).Where("id = ? AND revoked_at IS NULL", id).Update("revoked_at", at).Error
	})
}

func (s *GormStore) RevokeUserSessions(ctx context.Context, userID string, at time.Time) error {
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		return tx.Model(&SessionRow{}).Where("user_id = ? AND revoked_at IS NULL", userID).Update("revoked_at", at).Error
	})
}

func (s *GormStore) UpdateUserPasswordAndRevokeSessions(ctx context.Context, userID, passwordHash string, at time.Time) error {
	if strings.TrimSpace(userID) == "" || passwordHash == "" {
		return fmt.Errorf("password hash is required")
	}
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		result := tx.Model(&UserRow{}).Where("id = ?", userID).Updates(map[string]any{
			"password_hash": passwordHash,
			"auth_revision": gorm.Expr("auth_revision + 1"),
			"updated_at":    at,
		})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return tx.Model(&SessionRow{}).Where("user_id = ? AND revoked_at IS NULL", userID).Update("revoked_at", at).Error
	})
}

func (s *GormStore) ListUserSessions(ctx context.Context, userID string) ([]SessionRow, error) {
	var rows []SessionRow
	err := s.db.WithContext(ctx).Where("user_id = ?", userID).Order("created_at ASC").Find(&rows).Error
	return rows, err
}

func (s *GormStore) EnabledFullAdministratorIDs(ctx context.Context) ([]string, error) {
	var ids []string
	err := s.db.WithContext(ctx).Raw(`
		SELECT DISTINCT u.id
		FROM user_rows u
		WHERE u.disabled = ?
		  AND (
			EXISTS (SELECT 1 FROM role_binding_rows rb WHERE rb.user_id = u.id AND rb.role_id = ?)
			OR EXISTS (
				SELECT 1 FROM role_binding_rows rb
				JOIN role_permission_rows rp ON rp.role_id = rb.role_id
				WHERE rb.user_id = u.id AND rp.permission_id = ?
			)
		  )
		ORDER BY u.id
	`, false, "administrator", "*").Scan(&ids).Error
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, nil
	}
	return ids, nil
}

func (s *GormStore) RequireEnabledFullAdministrator(ctx context.Context) error {
	ids, err := s.EnabledFullAdministratorIDs(ctx)
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		return ErrLastFullAdministrator
	}
	return nil
}

func (s *GormStore) UpsertPermission(ctx context.Context, row PermissionRow) error {
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		return tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "id"}}, DoUpdates: clause.AssignmentColumns([]string{"description"})}).Create(&row).Error
	})
}

func (s *GormStore) ListPermissions(ctx context.Context) ([]PermissionRow, error) {
	var rows []PermissionRow
	err := s.db.WithContext(ctx).Order("id ASC").Find(&rows).Error
	return rows, err
}

func (s *GormStore) CreateRole(ctx context.Context, row RoleRow, permissionIDs []string) error {
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
		return replaceRolePermissionsTx(tx, row.ID, permissionIDs)
	})
}

func (s *GormStore) UpsertBuiltinRole(ctx context.Context, row RoleRow, permissionIDs []string) error {
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "id"}}, DoUpdates: clause.AssignmentColumns([]string{"name", "description", "builtin", "updated_at"})}).Create(&row).Error; err != nil {
			return err
		}
		return replaceRolePermissionsTx(tx, row.ID, permissionIDs)
	})
}

func replaceRolePermissionsTx(tx *gorm.DB, roleID string, permissionIDs []string) error {
	if err := tx.Where("role_id = ?", roleID).Delete(&RolePermissionRow{}).Error; err != nil {
		return err
	}
	for _, permissionID := range permissionIDs {
		if err := tx.Create(&RolePermissionRow{RoleID: roleID, PermissionID: permissionID}).Error; err != nil {
			return err
		}
	}
	return nil
}

func (s *GormStore) ReplaceRolePermissions(ctx context.Context, roleID string, permissionIDs []string) error {
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		var role RoleRow
		if err := tx.Where("id = ?", roleID).First(&role).Error; err != nil {
			return err
		}
		if err := replaceRolePermissionsTx(tx, roleID, permissionIDs); err != nil {
			return err
		}
		return tx.Model(&RoleRow{}).Where("id = ?", roleID).Updates(map[string]any{"revision": gorm.Expr("revision + 1"), "updated_at": time.Now().UTC()}).Error
	})
}

func (s *GormStore) ListRoles(ctx context.Context) ([]RoleRow, error) {
	var rows []RoleRow
	err := s.db.WithContext(ctx).Order("name ASC").Find(&rows).Error
	return rows, err
}

func (s *GormStore) GetRole(ctx context.Context, id string) (RoleRow, []string, error) {
	var row RoleRow
	if err := s.db.WithContext(ctx).Where("id = ?", id).First(&row).Error; err != nil {
		return RoleRow{}, nil, err
	}
	var permissions []string
	err := s.db.WithContext(ctx).Model(&RolePermissionRow{}).Where("role_id = ?", id).Order("permission_id ASC").Pluck("permission_id", &permissions).Error
	return row, permissions, err
}

func (s *GormStore) BindRole(ctx context.Context, row RoleBindingRow) error {
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		return tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "user_id"}, {Name: "role_id"}}, DoNothing: true}).Create(&row).Error
	})
}

func (s *GormStore) UnbindRole(ctx context.Context, userID, roleID string) error {
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		return tx.Where("user_id = ? AND role_id = ?", userID, roleID).Delete(&RoleBindingRow{}).Error
	})
}

func (s *GormStore) UserRoleIDs(ctx context.Context, userID string) ([]string, error) {
	var roleIDs []string
	err := s.db.WithContext(ctx).Model(&RoleBindingRow{}).Where("user_id = ?", userID).Order("role_id ASC").Pluck("role_id", &roleIDs).Error
	return roleIDs, err
}

func (s *GormStore) UserPermissions(ctx context.Context, userID string) ([]string, error) {
	var permissions []string
	err := s.db.WithContext(ctx).Table("role_permission_rows rp").
		Select("DISTINCT rp.permission_id").
		Joins("JOIN role_binding_rows rb ON rb.role_id = rp.role_id").
		Where("rb.user_id = ?", userID).Order("rp.permission_id ASC").Pluck("rp.permission_id", &permissions).Error
	return permissions, err
}

func (s *GormStore) CreateResourceGroup(ctx context.Context, row ResourceGroupRow) error {
	return s.writeTransaction(ctx, func(tx *gorm.DB) error { return tx.Create(&row).Error })
}

func (s *GormStore) UpsertBuiltinResourceGroup(ctx context.Context, row ResourceGroupRow) error {
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		return tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "id"}}, DoUpdates: clause.AssignmentColumns([]string{"name", "description", "builtin", "updated_at"})}).Create(&row).Error
	})
}

func (s *GormStore) ListResourceGroups(ctx context.Context) ([]ResourceGroupRow, error) {
	return s.ListResourceGroupsFiltered(ctx, "")
}

func (s *GormStore) ListResourceGroupsFiltered(ctx context.Context, q string) ([]ResourceGroupRow, error) {
	query := s.db.WithContext(ctx).Model(&ResourceGroupRow{})
	q = strings.ToLower(strings.TrimSpace(q))
	if q != "" {
		query = query.Where("LOWER(name) LIKE ?", "%"+q+"%")
	}
	var rows []ResourceGroupRow
	err := query.Order("name ASC").Find(&rows).Error
	return rows, err
}

func (s *GormStore) GetResourceGroup(ctx context.Context, id string) (ResourceGroupRow, error) {
	var row ResourceGroupRow
	err := s.db.WithContext(ctx).Where("id = ?", id).First(&row).Error
	return row, err
}

func (s *GormStore) UpdateResourceGroup(ctx context.Context, id, name, description string) (ResourceGroupRow, error) {
	var updated ResourceGroupRow
	err := s.writeTransaction(ctx, func(tx *gorm.DB) error {
		var row ResourceGroupRow
		if err := tx.Where("id = ?", id).First(&row).Error; err != nil {
			return err
		}
		name = strings.TrimSpace(name)
		description = strings.TrimSpace(description)
		if row.Builtin {
			if name != "" && name != row.Name {
				return ErrBuiltinResourceGroup
			}
			name = row.Name
		} else if name == "" {
			return fmt.Errorf("resource group name is required")
		}
		if name != row.Name {
			var clash ResourceGroupRow
			clashErr := tx.Where("name = ? AND id <> ?", name, id).First(&clash).Error
			if clashErr == nil {
				return ErrResourceGroupNameTaken
			}
			if !errors.Is(clashErr, gorm.ErrRecordNotFound) {
				return clashErr
			}
		}
		now := time.Now().UTC()
		result := tx.Model(&ResourceGroupRow{}).Where("id = ?", id).Updates(map[string]any{
			"name": name, "description": description, "updated_at": now,
		})
		if result.Error != nil {
			if isDuplicateKeyError(result.Error) {
				return ErrResourceGroupNameTaken
			}
			return result.Error
		}
		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		row.Name = name
		row.Description = description
		row.UpdatedAt = now
		updated = row
		return nil
	})
	return updated, err
}

func (s *GormStore) DeleteResourceGroup(ctx context.Context, id string) error {
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		var row ResourceGroupRow
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).First(&row).Error; err != nil {
			return err
		}
		if row.Builtin || row.ID == defaultResourceGroupID {
			return ErrBuiltinResourceGroup
		}
		var grants []ResourceGroupGrantRow
		if err := tx.Where("resource_group_id = ?", id).Order("subject_kind ASC, subject_id ASC").Find(&grants).Error; err != nil {
			return err
		}
		var bindings []ResourceBindingRow
		if err := tx.Where("resource_group_id = ?", id).Order("resource_kind ASC, resource_id ASC").Find(&bindings).Error; err != nil {
			return err
		}
		if len(grants) > 0 || len(bindings) > 0 {
			return &ResourceGroupHasDependenciesError{ResourceGroupID: id, Grants: grants, Bindings: bindings}
		}
		result := tx.Where("id = ? AND builtin = ?", id, false).Delete(&ResourceGroupRow{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrBuiltinResourceGroup
		}
		return nil
	})
}

func (s *GormStore) ListResourceGroupGrantsForGroup(ctx context.Context, groupID string) ([]ResourceGroupGrantRow, error) {
	var rows []ResourceGroupGrantRow
	err := s.db.WithContext(ctx).Where("resource_group_id = ?", groupID).Order("subject_kind ASC, subject_id ASC").Find(&rows).Error
	return rows, err
}

func (s *GormStore) ResourceGroupCounts(ctx context.Context) (map[string]ResourceGroupCounts, error) {
	groups, err := s.ListResourceGroups(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]ResourceGroupCounts, len(groups))
	for _, group := range groups {
		out[group.ID] = ResourceGroupCounts{}
	}
	var grantRows []struct {
		ResourceGroupID string
		Count           int64
	}
	if err := s.db.WithContext(ctx).Model(&ResourceGroupGrantRow{}).
		Select("resource_group_id, COUNT(*) AS count").
		Group("resource_group_id").
		Scan(&grantRows).Error; err != nil {
		return nil, err
	}
	for _, row := range grantRows {
		counts := out[row.ResourceGroupID]
		counts.GrantCount = row.Count
		out[row.ResourceGroupID] = counts
	}
	items, err := s.ListResourceCatalog(ctx, "", "")
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		counts := out[item.ResourceGroupID]
		counts.ResourceCount++
		out[item.ResourceGroupID] = counts
	}
	return out, nil
}

func (s *GormStore) GrantResourceGroup(ctx context.Context, row ResourceGroupGrantRow) error {
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		return tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "subject_kind"}, {Name: "subject_id"}, {Name: "resource_group_id"}}, DoNothing: true}).Create(&row).Error
	})
}

func (s *GormStore) ListResourceGroupGrants(ctx context.Context) ([]ResourceGroupGrantRow, error) {
	var rows []ResourceGroupGrantRow
	err := s.db.WithContext(ctx).Order("resource_group_id ASC, subject_kind ASC, subject_id ASC").Find(&rows).Error
	return rows, err
}

func (s *GormStore) RevokeResourceGroupGrant(ctx context.Context, subjectKind, subjectID, resourceGroupID string) error {
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		result := tx.Where("subject_kind = ? AND subject_id = ? AND resource_group_id = ?", subjectKind, subjectID, resourceGroupID).Delete(&ResourceGroupGrantRow{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return nil
	})
}

func (s *GormStore) VisibleResourceGroupIDs(ctx context.Context, userID string) ([]string, error) {
	roleIDs, err := s.UserRoleIDs(ctx, userID)
	if err != nil {
		return nil, err
	}
	query := s.db.WithContext(ctx).Model(&ResourceGroupGrantRow{}).Where("subject_kind = ? AND subject_id = ?", "user", userID)
	if len(roleIDs) > 0 {
		query = query.Or("subject_kind = ? AND subject_id IN ?", "role", roleIDs)
	}
	var ids []string
	err = query.Distinct("resource_group_id").Order("resource_group_id ASC").Pluck("resource_group_id", &ids).Error
	return ids, err
}

func (s *GormStore) BindResource(ctx context.Context, row ResourceBindingRow) error {
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		if row.ResourceKind == "certificate" {
			certificateID, err := strconv.Atoi(strings.TrimSpace(row.ResourceID))
			if err != nil || certificateID <= 0 {
				return gorm.ErrRecordNotFound
			}
			var certificate ManagedCertificateRow
			if err := tx.Where("id = ?", certificateID).First(&certificate).Error; err != nil {
				return err
			}
			groupID, err := managedCertificateResourceGroupTx(tx, certificate, "", "")
			if err != nil {
				return err
			}
			if groupID == crossGroupCertificateGroupID && row.ResourceGroupID != groupID {
				return fmt.Errorf("%w: certificate %d", ErrCertificateTargetsCrossGroup, certificate.ID)
			}
			if row.ResourceGroupID != groupID {
				return fmt.Errorf("%w: certificate %d requires %s", ErrCertificateGroupMismatch, certificate.ID, groupID)
			}
		}
		var current ResourceBindingRow
		currentErr := gorm.ErrRecordNotFound
		if row.ResourceKind == "agent" {
			// Agent bindings are locked as one deterministic ordered class before
			// plugin instances. Configure follows the same binding->instance order.
			var agentBindings []ResourceBindingRow
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("resource_kind = ?", "agent").Order("resource_id").Find(&agentBindings).Error; err != nil {
				return err
			}
			for _, binding := range agentBindings {
				if binding.ResourceID == row.ResourceID {
					current, currentErr = binding, nil
					break
				}
			}
		} else {
			currentErr = tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("resource_kind = ? AND resource_id = ?", row.ResourceKind, row.ResourceID).First(&current).Error
		}
		if currentErr != nil && !errors.Is(currentErr, gorm.ErrRecordNotFound) {
			return currentErr
		}
		currentGroupID := "default"
		if currentErr == nil {
			currentGroupID = current.ResourceGroupID
		}
		movingGroups := currentGroupID != row.ResourceGroupID
		affected := map[string]ResourceBindingRow{row.ResourceKind + "\x00" + row.ResourceID: row}
		if row.ResourceKind == "agent" {
			var children []ResourceBindingRow
			if err := tx.Where("parent_resource_kind = ? AND parent_resource_id = ?", "agent", row.ResourceID).Find(&children).Error; err != nil {
				return err
			}
			for _, child := range children {
				child.ResourceGroupID = row.ResourceGroupID
				child.UpdatedAt = row.UpdatedAt
				affected[child.ResourceKind+"\x00"+child.ResourceID] = child
			}
			if movingGroups {
				if err := rejectAgentPluginConsumerGroupMoveTx(tx, row, s.LocalAgentID()); err != nil {
					return err
				}
				if err := rejectPluginConsumerOwnershipMutationTx(tx, affected); err != nil {
					return err
				}
				if err := addAgentCertificateBindingsTx(tx, row, affected); err != nil {
					return err
				}
				if err := rejectListenerOwnershipChange(tx, affected); err != nil {
					return err
				}
				if err := addAgentPluginBindingsTx(tx, row, affected, s.LocalAgentID()); err != nil {
					return err
				}
			}
		} else if movingGroups {
			if err := rejectListenerOwnershipChange(tx, affected); err != nil {
				return err
			}
			if err := rejectPluginConsumerOwnershipMutationTx(tx, affected); err != nil {
				return err
			}
		}
		if movingGroups {
			var policies []QuotaPolicyRow
			if err := tx.Where("resource_group_id = ?", row.ResourceGroupID).Order("subject_kind ASC, subject_id ASC, metric ASC, id ASC").Find(&policies).Error; err != nil {
				return err
			}
			if err := lockTargetQuotaScopesTx(tx, policies, row.ResourceGroupID, row.UpdatedAt); err != nil {
				return err
			}
			var allocations []QuotaAllocationRow
			if err := tx.Find(&allocations).Error; err != nil {
				return err
			}
			movingByScope := make(map[string]int64)
			targetByScope := make(map[string]int64)
			for _, allocation := range allocations {
				_, moving := affected[allocation.ResourceKind+"\x00"+allocation.ResourceID]
				scope := quotaScope{SubjectKind: allocation.SubjectKind, SubjectID: allocation.SubjectID, ResourceGroupID: allocation.ResourceGroupID}
				if allocation.ResourceGroupID == row.ResourceGroupID && !moving {
					targetByScope[scope.key(allocation.Metric)] += allocation.Amount
				}
				if moving && allocation.ResourceGroupID != "" {
					scope.ResourceGroupID = row.ResourceGroupID
					if scope.SubjectKind == "resource_group" {
						scope.SubjectID = row.ResourceGroupID
					}
					movingByScope[scope.key(allocation.Metric)] += allocation.Amount
				}
			}
			for _, policy := range policies {
				scope := quotaScope{SubjectKind: policy.SubjectKind, SubjectID: policy.SubjectID, ResourceGroupID: row.ResourceGroupID}
				key := scope.key(policy.Metric)
				next := targetByScope[key] + movingByScope[key]
				if next > policy.Limit {
					return &QuotaExceededError{Decision: QuotaDecision{Metric: policy.Metric, ResourceGroupID: row.ResourceGroupID, Current: next, Limit: policy.Limit, Allowed: false, ExceedAction: policy.ExceedAction, RecoveryCondition: policy.RecoveryCondition}}
				}
			}
		}
		if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "resource_kind"}, {Name: "resource_id"}}, DoUpdates: clause.AssignmentColumns([]string{"resource_group_id", "parent_resource_kind", "parent_resource_id", "updated_at"})}).Create(&row).Error; err != nil {
			return err
		}
		for key, binding := range affected {
			if key == row.ResourceKind+"\x00"+row.ResourceID {
				continue
			}
			if err := tx.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "resource_kind"}, {Name: "resource_id"}},
				DoUpdates: clause.AssignmentColumns([]string{"resource_group_id", "parent_resource_kind", "parent_resource_id", "updated_at"}),
			}).Create(&binding).Error; err != nil {
				return err
			}
		}
		if movingGroups {
			for key := range affected {
				parts := strings.SplitN(key, "\x00", 2)
				var allocations []QuotaAllocationRow
				if err := tx.Where("resource_kind = ? AND resource_id = ? AND resource_group_id <> ''", parts[0], parts[1]).Find(&allocations).Error; err != nil {
					return err
				}
				for _, allocation := range allocations {
					next := allocation
					next.ResourceGroupID = row.ResourceGroupID
					if next.SubjectKind == "resource_group" {
						next.SubjectID = row.ResourceGroupID
					}
					nextScope := quotaScope{SubjectKind: next.SubjectKind, SubjectID: next.SubjectID, ResourceGroupID: next.ResourceGroupID}
					next.ID = quotaAllocationID(next.ResourceKind, next.ResourceID, next.Metric, nextScope)
					if err := tx.Delete(&QuotaAllocationRow{}, "id = ?", allocation.ID).Error; err != nil {
						return err
					}
					if err := tx.Clauses(clause.OnConflict{
						Columns:   []clause.Column{{Name: "resource_kind"}, {Name: "resource_id"}, {Name: "metric"}, {Name: "subject_kind"}, {Name: "subject_id"}, {Name: "resource_group_id"}},
						DoUpdates: clause.AssignmentColumns([]string{"amount"}),
					}).Create(&next).Error; err != nil {
						return err
					}
				}
			}
			if err := recomputeCountQuotaUsageTx(tx, row.UpdatedAt); err != nil {
				return err
			}
		}
		return nil
	})
}

func addAgentPluginBindingsTx(tx *gorm.DB, agentBinding ResourceBindingRow, affected map[string]ResourceBindingRow, defaultTargetID string) error {
	var instances []PluginInstanceRow
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Order("id").Find(&instances).Error; err != nil {
		return err
	}
	for index := range instances {
		targets, err := pluginInstanceTargets(instances[index].TargetJSON, defaultTargetID)
		if err != nil {
			return fmt.Errorf("plugin instance %s targets: %w", instances[index].ID, err)
		}
		includesMoving := false
		groupID := ""
		for _, target := range targets {
			if target == agentBinding.ResourceID {
				includesMoving = true
				if groupID == "" {
					groupID = agentBinding.ResourceGroupID
				} else if groupID != agentBinding.ResourceGroupID {
					return fmt.Errorf("plugin instance %s targets would cross resource groups", instances[index].ID)
				}
				continue
			}
			var targetBinding ResourceBindingRow
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("resource_kind = ? AND resource_id = ?", "agent", target).First(&targetBinding).Error; err != nil {
				return err
			}
			if groupID == "" {
				groupID = targetBinding.ResourceGroupID
			} else if groupID != targetBinding.ResourceGroupID {
				return fmt.Errorf("plugin instance %s targets would cross resource groups", instances[index].ID)
			}
		}
		includesPending := false
		if instances[index].PendingOperationID != "" && (strings.TrimSpace(instances[index].PendingTargetJSON) != "" || strings.TrimSpace(instances[index].PendingResourceGroupID) != "") {
			pendingTargets, err := pluginInstanceTargets(instances[index].PendingTargetJSON, defaultTargetID)
			if err != nil {
				return fmt.Errorf("plugin instance %s pending targets: %w", instances[index].ID, err)
			}
			pendingGroup := ""
			for _, target := range pendingTargets {
				targetGroup := ""
				if target == agentBinding.ResourceID {
					includesPending = true
					targetGroup = agentBinding.ResourceGroupID
				} else {
					var targetBinding ResourceBindingRow
					if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("resource_kind = ? AND resource_id = ?", "agent", target).First(&targetBinding).Error; err != nil {
						return err
					}
					targetGroup = targetBinding.ResourceGroupID
				}
				if pendingGroup == "" {
					pendingGroup = targetGroup
				} else if pendingGroup != targetGroup {
					return fmt.Errorf("plugin instance %s pending targets would cross resource groups", instances[index].ID)
				}
			}
			if includesPending && pendingGroup != instances[index].PendingResourceGroupID {
				return fmt.Errorf("plugin instance %s has a pending cross-group target", instances[index].ID)
			}
		}
		if !includesMoving {
			continue
		}
		instances[index].ResourceGroupID = groupID
		instances[index].UpdatedAt = agentBinding.UpdatedAt
		if err := tx.Model(&PluginInstanceRow{}).Where("id = ?", instances[index].ID).Updates(map[string]any{"resource_group_id": groupID, "state_version": gorm.Expr("state_version + 1"), "updated_at": agentBinding.UpdatedAt}).Error; err != nil {
			return err
		}
		binding := ResourceBindingRow{ID: securityID("res"), ResourceKind: "plugin_instance", ResourceID: instances[index].ID, ResourceGroupID: groupID, UpdatedAt: agentBinding.UpdatedAt}
		if len(targets) == 1 {
			binding.ParentResourceKind, binding.ParentResourceID = "agent", targets[0]
		}
		var current ResourceBindingRow
		if err := tx.Where("resource_kind = ? AND resource_id = ?", "plugin_instance", instances[index].ID).First(&current).Error; err == nil {
			binding.ID = current.ID
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		affected["plugin_instance\x00"+instances[index].ID] = binding
	}
	return nil
}

func lockTargetQuotaScopesTx(tx *gorm.DB, policies []QuotaPolicyRow, resourceGroupID string, now time.Time) error {
	type lockTarget struct {
		scope  quotaScope
		metric string
	}
	targets := make(map[string]lockTarget, len(policies))
	keys := make([]string, 0, len(policies))
	for _, policy := range policies {
		scope := quotaScope{SubjectKind: policy.SubjectKind, SubjectID: policy.SubjectID, ResourceGroupID: resourceGroupID}
		key := scope.key(policy.Metric)
		if _, found := targets[key]; found {
			continue
		}
		targets[key] = lockTarget{scope: scope, metric: policy.Metric}
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		target := targets[key]
		if _, err := ensureQuotaUsageTx(tx, target.scope, target.metric, now); err != nil {
			return err
		}
	}
	return nil
}

func addAgentCertificateBindingsTx(tx *gorm.DB, agentBinding ResourceBindingRow, affected map[string]ResourceBindingRow) error {
	var certificates []ManagedCertificateRow
	if err := tx.Find(&certificates).Error; err != nil {
		return err
	}
	for _, certificate := range certificates {
		var targetAgentIDs []string
		if err := json.Unmarshal([]byte(defaultJSON(certificate.TargetAgentIDs, "[]")), &targetAgentIDs); err != nil {
			return fmt.Errorf("certificate %d targets: %w", certificate.ID, err)
		}
		includesMovingAgent := false
		for _, targetAgentID := range targetAgentIDs {
			if strings.TrimSpace(targetAgentID) == agentBinding.ResourceID {
				includesMovingAgent = true
				break
			}
		}
		if !includesMovingAgent {
			continue
		}
		groupID, err := managedCertificateResourceGroupTx(tx, certificate, agentBinding.ResourceID, agentBinding.ResourceGroupID)
		if err != nil {
			return err
		}
		if groupID == crossGroupCertificateGroupID {
			return fmt.Errorf("%w: certificate %d", ErrCertificateTargetsCrossGroup, certificate.ID)
		}
		resourceID := strconv.Itoa(certificate.ID)
		binding := ResourceBindingRow{
			ID: securityID("res"), ResourceKind: "certificate", ResourceID: resourceID,
			ResourceGroupID: groupID, UpdatedAt: agentBinding.UpdatedAt,
		}
		var current ResourceBindingRow
		if err := tx.Where("resource_kind = ? AND resource_id = ?", "certificate", resourceID).First(&current).Error; err == nil {
			binding.ID = current.ID
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		affected["certificate\x00"+resourceID] = binding
	}
	return nil
}

func managedCertificateResourceGroupTx(tx *gorm.DB, certificate ManagedCertificateRow, overrideAgentID, overrideGroupID string) (string, error) {
	var targetAgentIDs []string
	if err := json.Unmarshal([]byte(defaultJSON(certificate.TargetAgentIDs, "[]")), &targetAgentIDs); err != nil {
		return "", fmt.Errorf("certificate %d targets: %w", certificate.ID, err)
	}
	groupID := "default"
	for index, targetAgentID := range targetAgentIDs {
		targetAgentID = strings.TrimSpace(targetAgentID)
		targetGroupID := "default"
		if targetAgentID == strings.TrimSpace(overrideAgentID) && targetAgentID != "" {
			targetGroupID = overrideGroupID
		} else {
			var targetBinding ResourceBindingRow
			err := tx.Where("resource_kind = ? AND resource_id = ?", "agent", targetAgentID).First(&targetBinding).Error
			if err == nil {
				targetGroupID = targetBinding.ResourceGroupID
			} else if !errors.Is(err, gorm.ErrRecordNotFound) {
				return "", err
			}
		}
		if index == 0 {
			groupID = targetGroupID
			continue
		}
		if groupID != targetGroupID {
			return crossGroupCertificateGroupID, nil
		}
	}
	return groupID, nil
}

func recomputeCountQuotaUsageTx(tx *gorm.DB, now time.Time) error {
	metrics := []string{"rule_count", "application_count", "public_port_count"}
	if err := tx.Model(&QuotaUsageRow{}).Where("metric IN ?", metrics).Updates(map[string]any{"current": 0, "reset_at": nil, "updated_at": now}).Error; err != nil {
		return err
	}
	type total struct {
		SubjectKind, SubjectID, ResourceGroupID, Metric string
		Current                                         int64
	}
	var totals []total
	if err := tx.Model(&QuotaAllocationRow{}).Select("subject_kind, subject_id, resource_group_id, metric, SUM(amount) AS current").Where("metric IN ?", metrics).Group("subject_kind, subject_id, resource_group_id, metric").Scan(&totals).Error; err != nil {
		return err
	}
	for _, item := range totals {
		scope := quotaScope{SubjectKind: item.SubjectKind, SubjectID: item.SubjectID, ResourceGroupID: item.ResourceGroupID}
		usage := QuotaUsageRow{ID: quotaUsageID(scope, item.Metric), SubjectKind: item.SubjectKind, SubjectID: item.SubjectID, ResourceGroupID: item.ResourceGroupID, Metric: item.Metric, Current: item.Current, UpdatedAt: now}
		if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "subject_kind"}, {Name: "subject_id"}, {Name: "resource_group_id"}, {Name: "metric"}}, DoUpdates: clause.AssignmentColumns([]string{"current", "reset_at", "updated_at"})}).Create(&usage).Error; err != nil {
			return err
		}
	}
	return nil
}

func (s *GormStore) GetResourceBinding(ctx context.Context, kind, id string) (ResourceBindingRow, error) {
	var row ResourceBindingRow
	err := s.db.WithContext(ctx).Where("resource_kind = ? AND resource_id = ?", kind, id).First(&row).Error
	return row, err
}

func (s *GormStore) ListResourceBindings(ctx context.Context) ([]ResourceBindingRow, error) {
	var rows []ResourceBindingRow
	err := s.db.WithContext(ctx).Order("resource_kind ASC, resource_id ASC").Find(&rows).Error
	return rows, err
}

func (s *GormStore) ListResourceBindingsForGroup(ctx context.Context, groupID string) ([]ResourceBindingRow, error) {
	var rows []ResourceBindingRow
	err := s.db.WithContext(ctx).Where("resource_group_id = ?", groupID).Order("resource_kind ASC, resource_id ASC").Find(&rows).Error
	return rows, err
}

// UnbindResource deletes the explicit binding row so access falls back to
// default. It must not insert a default-group binding.
func (s *GormStore) UnbindResource(ctx context.Context, kind, id string) error {
	kind, id = strings.TrimSpace(kind), strings.TrimSpace(id)
	if kind == "" || id == "" {
		return fmt.Errorf("resource kind and id are required")
	}
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		if kind == "agent" || kind == "certificate" {
			target := ResourceBindingRow{ResourceKind: kind, ResourceID: id, ResourceGroupID: defaultResourceGroupID}
			if err := rejectListenerOwnershipChange(tx, map[string]ResourceBindingRow{kind + "\x00" + id: target}); err != nil {
				return err
			}
		}
		result := tx.Where("resource_kind = ? AND resource_id = ?", kind, id).Delete(&ResourceBindingRow{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return nil
	})
}

func (s *GormStore) ResolveResourceGroupID(ctx context.Context, kind, id string) (string, error) {
	kind, id = strings.TrimSpace(kind), strings.TrimSpace(id)
	binding, err := s.GetResourceBinding(ctx, kind, id)
	if err == nil {
		if strings.TrimSpace(binding.ResourceGroupID) == "" {
			return defaultResourceGroupID, nil
		}
		return binding.ResourceGroupID, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return "", err
	}
	switch kind {
	case "http_rule", "l4_rule", "relay_listener":
		agentID, _, ok := splitBoundResourceID(id)
		if ok {
			parent, parentErr := s.GetResourceBinding(ctx, "agent", agentID)
			if parentErr == nil {
				if strings.TrimSpace(parent.ResourceGroupID) == "" {
					return defaultResourceGroupID, nil
				}
				return parent.ResourceGroupID, nil
			}
			if !errors.Is(parentErr, gorm.ErrRecordNotFound) {
				return "", parentErr
			}
		}
	}
	return defaultResourceGroupID, nil
}

func (s *GormStore) ListResourceCatalog(ctx context.Context, kind, q string) ([]ResourceCatalogItem, error) {
	kind = strings.TrimSpace(kind)
	if kind != "" && !catalogResourceKindKnown(kind) {
		return []ResourceCatalogItem{}, nil
	}
	bindings, err := s.listResourceBindingGroups(ctx)
	if err != nil {
		return nil, err
	}
	q = strings.ToLower(strings.TrimSpace(q))
	items := make([]ResourceCatalogItem, 0)
	kinds := catalogResourceKinds
	if kind != "" {
		kinds = []string{kind}
	}
	for _, itemKind := range kinds {
		kindItems, err := s.listCatalogKind(ctx, itemKind, bindings)
		if err != nil {
			return nil, err
		}
		items = append(items, kindItems...)
	}
	if q != "" {
		filtered := items[:0]
		for _, item := range items {
			if catalogItemMatches(item, q) {
				filtered = append(filtered, item)
			}
		}
		items = filtered
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Kind != items[j].Kind {
			return items[i].Kind < items[j].Kind
		}
		if items[i].Name != items[j].Name {
			return items[i].Name < items[j].Name
		}
		return items[i].ID < items[j].ID
	})
	return items, nil
}

func (s *GormStore) ListResourceGroupMembers(ctx context.Context, groupID string) ([]ResourceCatalogItem, error) {
	groupID = strings.TrimSpace(groupID)
	items, err := s.ListResourceCatalog(ctx, "", "")
	if err != nil {
		return nil, err
	}
	members := make([]ResourceCatalogItem, 0)
	for _, item := range items {
		if item.ResourceGroupID == groupID {
			members = append(members, item)
		}
	}
	return members, nil
}

var catalogResourceKinds = []string{"agent", "http_rule", "l4_rule", "relay_listener", "certificate", "egress_profile"}

func catalogResourceKindKnown(kind string) bool {
	for _, known := range catalogResourceKinds {
		if known == kind {
			return true
		}
	}
	return false
}

func (s *GormStore) listResourceBindingGroups(ctx context.Context) (map[string]string, error) {
	var rows []ResourceBindingRow
	if err := s.db.WithContext(ctx).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make(map[string]string, len(rows))
	for _, row := range rows {
		groupID := strings.TrimSpace(row.ResourceGroupID)
		if groupID == "" {
			groupID = defaultResourceGroupID
		}
		out[row.ResourceKind+"\x00"+row.ResourceID] = groupID
	}
	return out, nil
}

func resolveCatalogGroup(bindings map[string]string, kind, id, agentID string) string {
	if groupID, ok := bindings[kind+"\x00"+id]; ok {
		return groupID
	}
	if agentID != "" {
		if groupID, ok := bindings["agent\x00"+agentID]; ok {
			return groupID
		}
	}
	return defaultResourceGroupID
}

func catalogItemMatches(item ResourceCatalogItem, q string) bool {
	return strings.Contains(strings.ToLower(item.ID), q) ||
		strings.Contains(strings.ToLower(item.Name), q) ||
		strings.Contains(strings.ToLower(item.Context), q)
}

func (s *GormStore) listCatalogKind(ctx context.Context, kind string, bindings map[string]string) ([]ResourceCatalogItem, error) {
	db := s.db.WithContext(ctx)
	switch kind {
	case "agent":
		var rows []AgentRow
		if err := db.Order("id ASC").Find(&rows).Error; err != nil {
			return nil, err
		}
		items := make([]ResourceCatalogItem, 0, len(rows))
		for _, row := range rows {
			name := strings.TrimSpace(row.Name)
			if name == "" {
				name = row.ID
			}
			items = append(items, ResourceCatalogItem{
				Kind: "agent", ID: row.ID, Name: name,
				ResourceGroupID: resolveCatalogGroup(bindings, "agent", row.ID, ""),
			})
		}
		return items, nil
	case "http_rule":
		rows, _, err := runtimeRuleRowsForBootstrap(db)
		if err != nil {
			return nil, err
		}
		sort.SliceStable(rows, func(i, j int) bool { return runtimeRowLess(rows[i].AgentID, rows[i].ID, rows[j].AgentID, rows[j].ID) })
		items := make([]ResourceCatalogItem, 0, len(rows))
		names := catalogServiceNames(db)
		for _, row := range rows {
			id := row.AgentID + ":" + strconv.Itoa(row.ID)
			name := names[row.ID]
			if name == "" {
				name = strings.TrimSpace(row.FrontendURL)
			}
			if name == "" {
				name = id
			}
			items = append(items, ResourceCatalogItem{
				Kind: "http_rule", ID: id, Name: name, Context: row.AgentID,
				ResourceGroupID: resolveCatalogGroup(bindings, "http_rule", id, row.AgentID),
			})
		}
		return items, nil
	case "l4_rule":
		_, rows, err := runtimeRuleRowsForBootstrap(db)
		if err != nil {
			return nil, err
		}
		sort.SliceStable(rows, func(i, j int) bool { return runtimeRowLess(rows[i].AgentID, rows[i].ID, rows[j].AgentID, rows[j].ID) })
		items := make([]ResourceCatalogItem, 0, len(rows))
		names := catalogServiceNames(db)
		for _, row := range rows {
			id := row.AgentID + ":" + strconv.Itoa(row.ID)
			name := names[row.ID]
			if name == "" {
				name = strings.TrimSpace(row.Name)
			}
			if name == "" {
				name = strings.TrimSpace(row.ListenHost)
				if row.ListenPort > 0 {
					if name != "" {
						name += ":"
					}
					name += strconv.Itoa(row.ListenPort)
				}
			}
			if name == "" {
				name = id
			}
			items = append(items, ResourceCatalogItem{
				Kind: "l4_rule", ID: id, Name: name, Context: row.AgentID,
				ResourceGroupID: resolveCatalogGroup(bindings, "l4_rule", id, row.AgentID),
			})
		}
		return items, nil
	case "relay_listener":
		var rows []RelayListenerRow
		if err := db.Order("agent_id ASC, id ASC").Find(&rows).Error; err != nil {
			return nil, err
		}
		items := make([]ResourceCatalogItem, 0, len(rows))
		for _, row := range rows {
			id := row.AgentID + ":" + strconv.Itoa(row.ID)
			name := strings.TrimSpace(row.Name)
			if name == "" {
				name = id
			}
			items = append(items, ResourceCatalogItem{
				Kind: "relay_listener", ID: id, Name: name, Context: row.AgentID,
				ResourceGroupID: resolveCatalogGroup(bindings, "relay_listener", id, row.AgentID),
			})
		}
		return items, nil
	case "certificate":
		var rows []ManagedCertificateRow
		if err := db.Order("id ASC").Find(&rows).Error; err != nil {
			return nil, err
		}
		items := make([]ResourceCatalogItem, 0, len(rows))
		for _, row := range rows {
			id := strconv.Itoa(row.ID)
			name := strings.TrimSpace(row.Domain)
			if name == "" {
				name = id
			}
			items = append(items, ResourceCatalogItem{
				Kind: "certificate", ID: id, Name: name,
				ResourceGroupID: resolveCatalogGroup(bindings, "certificate", id, ""),
			})
		}
		return items, nil
	case "egress_profile":
		var rows []EgressProfileRow
		if err := db.Order("id ASC").Find(&rows).Error; err != nil {
			return nil, err
		}
		items := make([]ResourceCatalogItem, 0, len(rows))
		for _, row := range rows {
			id := strconv.Itoa(row.ID)
			name := strings.TrimSpace(row.Name)
			if name == "" {
				name = id
			}
			items = append(items, ResourceCatalogItem{
				Kind: "egress_profile", ID: id, Name: name, Context: row.Type,
				ResourceGroupID: resolveCatalogGroup(bindings, "egress_profile", id, ""),
			})
		}
		return items, nil
	default:
		return nil, nil
	}
}

// catalogServiceNames maps a runtime entry ID to its service name. HTTP and
// L4 catalog entries are service entries on an agent (the resource keys keep
// their rule-era kinds http_rule / l4_rule with "<agent>:<service id>").
func catalogServiceNames(db *gorm.DB) map[int]string {
	names := map[int]string{}
	if !db.Migrator().HasTable(&ServiceRow{}) {
		return names
	}
	services, err := loadAllServices(db)
	if err != nil {
		return names
	}
	for _, service := range services {
		name := strings.TrimSpace(service.Name)
		if name == "" {
			continue
		}
		for _, id := range ServiceRuntimeEntryIDs(service) {
			names[id] = name
		}
	}
	return names
}

func (s *GormStore) ResourceExists(ctx context.Context, kind, id string) (bool, error) {
	db := s.db.WithContext(ctx)
	var count int64
	switch strings.TrimSpace(kind) {
	case "agent":
		err := db.Model(&AgentRow{}).Where("id = ?", strings.TrimSpace(id)).Count(&count).Error
		return count > 0, err
	case "http_rule", "l4_rule":
		agentID, numericID, ok := splitBoundResourceID(id)
		if !ok {
			return false, nil
		}
		return runtimeRuleEntryExists(db, kind == "http_rule", agentID, numericID)
	case "relay_listener":
		agentID, numericID, ok := splitBoundResourceID(id)
		if !ok {
			return false, nil
		}
		err := db.Model(&RelayListenerRow{}).Where("agent_id = ? AND id = ?", agentID, numericID).Count(&count).Error
		return count > 0, err
	case "service":
		numericID, err := strconv.Atoi(strings.TrimSpace(id))
		if err != nil || numericID <= 0 {
			return false, nil
		}
		err = db.Model(&ServiceRow{}).Where("id = ?", numericID).Count(&count).Error
		return count > 0, err
	case "certificate", "egress_profile":
		numericID, err := strconv.Atoi(strings.TrimSpace(id))
		if err != nil || numericID <= 0 {
			return false, nil
		}
		var model any = &ManagedCertificateRow{}
		if kind == "egress_profile" {
			model = &EgressProfileRow{}
		}
		err = db.Model(model).Where("id = ?", numericID).Count(&count).Error
		return count > 0, err
	default:
		return false, nil
	}
}

func splitBoundResourceID(id string) (string, int, bool) {
	index := strings.LastIndex(strings.TrimSpace(id), ":")
	if index <= 0 || index == len(id)-1 {
		return "", 0, false
	}
	numericID, err := strconv.Atoi(id[index+1:])
	if err != nil || numericID <= 0 {
		return "", 0, false
	}
	return id[:index], numericID, true
}

func (s *GormStore) UpsertQuotaPolicy(ctx context.Context, row QuotaPolicyRow) error {
	if isCountQuotaMetric(row.Metric) {
		row.ResetAt = nil
	}
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		var current QuotaPolicyRow
		err := tx.Where("id = ?", row.ID).First(&current).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if err == nil && (current.SubjectKind != row.SubjectKind || current.SubjectID != row.SubjectID || current.ResourceGroupID != row.ResourceGroupID || current.Metric != row.Metric) {
			if err := tx.Where("policy_id = ?", row.ID).Delete(&QuotaPolicyUsageRow{}).Error; err != nil {
				return err
			}
		}
		return tx.Save(&row).Error
	})
}

func (s *GormStore) GetQuotaPolicy(ctx context.Context, id string) (QuotaPolicyRow, error) {
	var row QuotaPolicyRow
	err := s.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).First(&row).Error
	return row, err
}

func (s *GormStore) ListQuotaPolicies(ctx context.Context) ([]QuotaPolicyRow, error) {
	var rows []QuotaPolicyRow
	err := s.db.WithContext(ctx).Order("metric ASC, id ASC").Find(&rows).Error
	return rows, err
}

func (s *GormStore) ListQuotaUsage(ctx context.Context) ([]QuotaUsageRow, error) {
	var rows []QuotaUsageRow
	err := s.db.WithContext(ctx).Order("metric ASC, subject_kind ASC, subject_id ASC, resource_group_id ASC").Find(&rows).Error
	return rows, err
}

func (s *GormStore) ListQuotaPolicyUsage(ctx context.Context) ([]QuotaPolicyUsageRow, error) {
	var rows []QuotaPolicyUsageRow
	err := s.db.WithContext(ctx).Order("policy_id ASC, resource_group_id ASC").Find(&rows).Error
	return rows, err
}

func (s *GormStore) ResourceGroupQuotaStatus(ctx context.Context, resourceGroupID, metric string) (QuotaDecision, error) {
	decision := QuotaDecision{Metric: metric, ResourceGroupID: resourceGroupID, Limit: -1, Allowed: true}
	scope := quotaScope{SubjectKind: "resource_group", SubjectID: resourceGroupID, ResourceGroupID: resourceGroupID}
	var usage QuotaUsageRow
	err := s.db.WithContext(ctx).Where("id = ?", quotaUsageID(scope, metric)).First(&usage).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return QuotaDecision{}, err
	}
	var policies []QuotaPolicyRow
	if err := s.db.WithContext(ctx).Where("subject_kind = ? AND subject_id = ? AND resource_group_id = ? AND metric = ?", "resource_group", resourceGroupID, resourceGroupID, metric).Order("id ASC").Find(&policies).Error; err != nil {
		return QuotaDecision{}, err
	}
	bestRemaining := int64(^uint64(0) >> 1)
	bestAction, bestPolicyID := "", ""
	for _, policy := range policies {
		current := usage.Current
		if !isCountQuotaMetric(metric) {
			var policyUsage QuotaPolicyUsageRow
			policyUsageErr := s.db.WithContext(ctx).Where("id = ?", quotaPolicyUsageID(policy.ID, resourceGroupID)).First(&policyUsage).Error
			if policyUsageErr != nil && !errors.Is(policyUsageErr, gorm.ErrRecordNotFound) {
				return QuotaDecision{}, policyUsageErr
			}
			current = policyUsage.Current
			if policy.ResetAt != nil && !time.Now().UTC().Before(*policy.ResetAt) {
				current = 0
			}
		}
		remaining := policy.Limit - current
		if quotaPolicyPreferred(remaining, policy, bestRemaining, bestAction, bestPolicyID) {
			bestRemaining, bestAction, bestPolicyID = remaining, policy.ExceedAction, policy.ID
			decision.Current = current
			decision.Limit, decision.ExceedAction, decision.RecoveryCondition, decision.ResetAt = policy.Limit, policy.ExceedAction, policy.RecoveryCondition, policy.ResetAt
		}
	}
	if len(policies) == 0 {
		decision.Current = usage.Current
	}
	decision.Allowed = decision.Limit < 0 || decision.Current <= decision.Limit
	return decision, nil
}

type quotaScope struct {
	SubjectKind     string
	SubjectID       string
	ResourceGroupID string
}

func (scope quotaScope) key(metric string) string {
	return scope.SubjectKind + "\x00" + scope.SubjectID + "\x00" + scope.ResourceGroupID + "\x00" + metric
}

func quotaUsageID(scope quotaScope, metric string) string {
	digest := sha256.Sum256([]byte(scope.key(metric)))
	return hex.EncodeToString(digest[:])
}

func quotaAllocationID(resourceKind, resourceID, metric string, scope quotaScope) string {
	key := resourceKind + "\x00" + resourceID + "\x00" + metric + "\x00" + scope.key(metric)
	digest := sha256.Sum256([]byte(key))
	return hex.EncodeToString(digest[:])
}

func (s *GormStore) quotaScopesTx(tx *gorm.DB, userID, resourceGroupID string) ([]quotaScope, error) {
	var roleIDs []string
	if userID != "" {
		if err := tx.Model(&RoleBindingRow{}).Where("user_id = ?", userID).Order("role_id ASC").Pluck("role_id", &roleIDs).Error; err != nil {
			return nil, err
		}
	}
	scopes := make([]quotaScope, 0, len(roleIDs)*2+3)
	if userID != "" {
		scopes = append(scopes, quotaScope{SubjectKind: "user", SubjectID: userID, ResourceGroupID: resourceGroupID})
		if resourceGroupID != "" {
			scopes = append(scopes, quotaScope{SubjectKind: "user", SubjectID: userID})
		}
	}
	for _, roleID := range roleIDs {
		scopes = append(scopes, quotaScope{SubjectKind: "role", SubjectID: roleID, ResourceGroupID: resourceGroupID})
		if resourceGroupID != "" {
			scopes = append(scopes, quotaScope{SubjectKind: "role", SubjectID: roleID})
		}
	}
	if resourceGroupID != "" {
		scopes = append(scopes, quotaScope{SubjectKind: "resource_group", SubjectID: resourceGroupID, ResourceGroupID: resourceGroupID})
	}
	sort.Slice(scopes, func(i, j int) bool {
		return scopes[i].key("") < scopes[j].key("")
	})
	return scopes, nil
}

func ensureQuotaUsageTx(tx *gorm.DB, scope quotaScope, metric string, now time.Time) (*QuotaUsageRow, error) {
	usage := QuotaUsageRow{
		ID: quotaUsageID(scope, metric), SubjectKind: scope.SubjectKind, SubjectID: scope.SubjectID,
		ResourceGroupID: scope.ResourceGroupID, Metric: metric, UpdatedAt: now,
	}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&usage).Error; err != nil {
		return nil, err
	}
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", usage.ID).First(&usage).Error; err != nil {
		return nil, err
	}
	return &usage, nil
}

func isCountQuotaMetric(metric string) bool {
	switch metric {
	case "rule_count", "application_count", "public_port_count":
		return true
	default:
		return false
	}
}

func quotaPolicyUsageID(policyID, resourceGroupID string) string {
	digest := sha256.Sum256([]byte(policyID + "\x00" + resourceGroupID))
	return hex.EncodeToString(digest[:])
}

func ensureQuotaPolicyUsageTx(tx *gorm.DB, policy QuotaPolicyRow, resourceGroupID string, now time.Time) (*QuotaPolicyUsageRow, error) {
	usage := QuotaPolicyUsageRow{
		ID: quotaPolicyUsageID(policy.ID, resourceGroupID), PolicyID: policy.ID,
		ResourceGroupID: resourceGroupID, ResetAt: policy.ResetAt, UpdatedAt: now,
	}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&usage).Error; err != nil {
		return nil, err
	}
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", usage.ID).First(&usage).Error; err != nil {
		return nil, err
	}
	return &usage, nil
}

func countAllocationCurrentTx(tx *gorm.DB, scope quotaScope, metric string) (int64, error) {
	var current int64
	err := tx.Model(&QuotaAllocationRow{}).
		Where("subject_kind = ? AND subject_id = ? AND resource_group_id = ? AND metric = ?", scope.SubjectKind, scope.SubjectID, scope.ResourceGroupID, metric).
		Select("COALESCE(SUM(amount), 0)").Scan(&current).Error
	return current, err
}

func quotaActionPriority(action string) int {
	switch action {
	case "disable":
		return 3
	case "reject":
		return 2
	case "limit":
		return 1
	default:
		return 0
	}
}

func quotaPolicyPreferred(remaining int64, policy QuotaPolicyRow, bestRemaining int64, bestAction, bestPolicyID string) bool {
	if remaining != bestRemaining {
		return remaining < bestRemaining
	}
	if quotaActionPriority(policy.ExceedAction) != quotaActionPriority(bestAction) {
		return quotaActionPriority(policy.ExceedAction) > quotaActionPriority(bestAction)
	}
	return bestPolicyID == "" || policy.ID < bestPolicyID
}

func (s *GormStore) consumeQuotaScopesTx(tx *gorm.DB, scopes []quotaScope, metric string, delta int64, now time.Time, allocationBacked, persistExceeded bool) (QuotaDecision, error) {
	scopes = append([]quotaScope(nil), scopes...)
	sort.Slice(scopes, func(i, j int) bool {
		return scopes[i].key(metric) < scopes[j].key(metric)
	})
	decision := QuotaDecision{Metric: metric, Limit: -1, Allowed: true}
	if len(scopes) == 0 {
		return decision, nil
	}
	decision.ResourceGroupID = scopes[0].ResourceGroupID

	var policies []QuotaPolicyRow
	if err := tx.Where("metric = ? AND (resource_group_id = '' OR resource_group_id = ?)", metric, decision.ResourceGroupID).Order("id ASC").Find(&policies).Error; err != nil {
		return QuotaDecision{}, err
	}
	policiesByScope := make(map[string][]QuotaPolicyRow)
	validScopes := make(map[string]struct{}, len(scopes))
	for _, scope := range scopes {
		validScopes[scope.SubjectKind+"\x00"+scope.SubjectID] = struct{}{}
	}
	for i := range policies {
		policy := policies[i]
		if _, ok := validScopes[policy.SubjectKind+"\x00"+policy.SubjectID]; !ok {
			continue
		}
		key := quotaScope{SubjectKind: policy.SubjectKind, SubjectID: policy.SubjectID, ResourceGroupID: policy.ResourceGroupID}.key(metric)
		policiesByScope[key] = append(policiesByScope[key], policy)
	}

	usages := make(map[string]*QuotaUsageRow, len(scopes))
	policyUsages := make([]*QuotaPolicyUsageRow, 0)
	bestRemaining := int64(^uint64(0) >> 1)
	bestAction := ""
	bestPolicyID := ""
	for _, scope := range scopes {
		usage, err := ensureQuotaUsageTx(tx, scope, metric, now)
		if err != nil {
			return QuotaDecision{}, err
		}
		key := scope.key(metric)
		scopePolicies := policiesByScope[key]
		if isCountQuotaMetric(metric) {
			current := usage.Current
			if allocationBacked {
				current, err = countAllocationCurrentTx(tx, scope, metric)
				if err != nil {
					return QuotaDecision{}, err
				}
			}
			usage.Current = current
			usage.ResetAt = nil
			for i := range scopePolicies {
				policy := &scopePolicies[i]
				if policy.ResetAt != nil && !now.Before(*policy.ResetAt) {
					policy.ResetAt = nil
					if err := tx.Model(&QuotaPolicyRow{}).Where("id = ?", policy.ID).Updates(map[string]any{"reset_at": nil, "updated_at": now}).Error; err != nil {
						return QuotaDecision{}, err
					}
				}
			}
			next := current + delta
			if next < 0 {
				next = 0
			}
			for _, policy := range scopePolicies {
				remaining := policy.Limit - next
				if quotaPolicyPreferred(remaining, policy, bestRemaining, bestAction, bestPolicyID) {
					bestRemaining = remaining
					bestAction = policy.ExceedAction
					bestPolicyID = policy.ID
					decision = QuotaDecision{Metric: metric, ResourceGroupID: decision.ResourceGroupID, Current: next, Limit: policy.Limit, Allowed: delta <= 0 || next <= policy.Limit, ExceedAction: policy.ExceedAction, RecoveryCondition: policy.RecoveryCondition, ResetAt: policy.ResetAt}
				}
			}
			usage.Current = next
			usage.UpdatedAt = now
			usages[key] = usage
			continue
		}

		if len(scopePolicies) == 0 {
			next := usage.Current + delta
			if next < 0 {
				next = 0
			}
			usage.Current = next
			usage.UpdatedAt = now
			usages[key] = usage
			continue
		}

		maxCurrent := int64(0)
		for i := range scopePolicies {
			policy := &scopePolicies[i]
			policyUsage, err := ensureQuotaPolicyUsageTx(tx, *policy, scope.ResourceGroupID, now)
			if err != nil {
				return QuotaDecision{}, err
			}
			if policy.ResetAt != nil && !now.Before(*policy.ResetAt) {
				policyUsage.Current = 0
				policy.ResetAt = nil
				if err := tx.Model(&QuotaPolicyRow{}).Where("id = ?", policy.ID).Updates(map[string]any{"reset_at": nil, "updated_at": now}).Error; err != nil {
					return QuotaDecision{}, err
				}
			}
			policyUsage.ResetAt = policy.ResetAt
			next := policyUsage.Current + delta
			if next < 0 {
				next = 0
			}
			remaining := policy.Limit - next
			if quotaPolicyPreferred(remaining, *policy, bestRemaining, bestAction, bestPolicyID) {
				bestRemaining = remaining
				bestAction = policy.ExceedAction
				bestPolicyID = policy.ID
				decision = QuotaDecision{Metric: metric, ResourceGroupID: decision.ResourceGroupID, Current: next, Limit: policy.Limit, Allowed: delta <= 0 || next <= policy.Limit, ExceedAction: policy.ExceedAction, RecoveryCondition: policy.RecoveryCondition, ResetAt: policy.ResetAt}
			}
			policyUsage.Current = next
			policyUsage.UpdatedAt = now
			policyUsages = append(policyUsages, policyUsage)
			if next > maxCurrent {
				maxCurrent = next
			}
		}
		usage.Current = maxCurrent
		usage.UpdatedAt = now
		usages[key] = usage
	}
	exceeded := delta > 0 && !decision.Allowed
	if exceeded && !persistExceeded {
		return decision, &QuotaExceededError{Decision: decision}
	}
	for _, usage := range usages {
		if err := tx.Save(usage).Error; err != nil {
			return QuotaDecision{}, err
		}
	}
	for _, usage := range policyUsages {
		if err := tx.Save(usage).Error; err != nil {
			return QuotaDecision{}, err
		}
	}
	if decision.Limit < 0 {
		decision.Current = usages[scopes[0].key(metric)].Current
	}
	if !exceeded {
		decision.Allowed = true
	}
	return decision, nil
}

// ConsumeQuota serializes policy evaluation and usage mutation. Usage is
// maintained once per subject scope even when multiple policies overlap.
func (s *GormStore) ConsumeQuota(ctx context.Context, userID, resourceGroupID, metric string, delta int64, now time.Time) (QuotaDecision, error) {
	if _, ok := QuotaActorFromContext(ctx); !ok {
		return QuotaDecision{}, ErrQuotaActorRequired
	}
	var decision QuotaDecision
	err := s.writeTransaction(ctx, func(tx *gorm.DB) error {
		scopes, err := s.quotaScopesTx(tx, userID, resourceGroupID)
		if err != nil {
			return err
		}
		decision, err = s.consumeQuotaScopesTx(tx, scopes, metric, delta, now, false, false)
		return err
	})
	return decision, err
}

// ObserveQuota records an already-observed cumulative delta even when it
// exceeds a policy. Telemetry cannot be rejected retroactively, so the usage
// commits first and the caller receives the denied decision afterwards.
func (s *GormStore) ObserveQuota(ctx context.Context, userID, resourceGroupID, metric string, delta int64, now time.Time) (QuotaDecision, error) {
	if _, ok := QuotaActorFromContext(ctx); !ok {
		return QuotaDecision{}, ErrQuotaActorRequired
	}
	var decision QuotaDecision
	err := s.writeTransaction(ctx, func(tx *gorm.DB) error {
		scopes, err := s.quotaScopesTx(tx, userID, resourceGroupID)
		if err != nil {
			return err
		}
		decision, err = s.consumeQuotaScopesTx(tx, scopes, metric, delta, now, false, true)
		return err
	})
	if err == nil && !decision.Allowed {
		err = &QuotaExceededError{Decision: decision}
	}
	return decision, err
}

// ReconcileResourceGroupQuota projects a sampled gauge (for example current
// bandwidth) into the same strict-policy engine used by cumulative quotas.
func (s *GormStore) ReconcileResourceGroupQuota(ctx context.Context, resourceGroupID, metric string, current int64, now time.Time) (QuotaDecision, error) {
	if _, ok := QuotaActorFromContext(ctx); !ok {
		return QuotaDecision{}, ErrQuotaActorRequired
	}
	if current < 0 {
		current = 0
	}
	var decision QuotaDecision
	err := s.writeTransaction(ctx, func(tx *gorm.DB) error {
		var err error
		decision, err = reconcileResourceGroupQuotaTx(tx, resourceGroupID, metric, current, now)
		return err
	})
	if err == nil && !decision.Allowed {
		err = &QuotaExceededError{Decision: decision}
	}
	return decision, err
}

// ReconcileAgentBandwidth persists one agent's gauge contribution and applies
// resource-group policies to the sum of all member contributions atomically.
func (s *GormStore) ReconcileAgentBandwidth(ctx context.Context, agentID, resourceGroupID string, current int64, now time.Time) (QuotaDecision, error) {
	if _, ok := QuotaActorFromContext(ctx); !ok {
		return QuotaDecision{}, ErrQuotaActorRequired
	}
	if current < 0 {
		current = 0
	}
	var decision QuotaDecision
	err := s.writeTransaction(ctx, func(tx *gorm.DB) error {
		var err error
		decision, err = reconcileAgentBandwidthTx(tx, agentID, resourceGroupID, current, now)
		return err
	})
	if err == nil && !decision.Allowed {
		err = &QuotaExceededError{Decision: decision}
	}
	return decision, err
}

func (s *GormStore) RefreshResourceGroupBandwidth(ctx context.Context, resourceGroupID string, now time.Time) (QuotaDecision, error) {
	var decision QuotaDecision
	err := s.writeTransaction(ctx, func(tx *gorm.DB) error {
		if err := lockBandwidthGroupsTx(tx, []string{resourceGroupID}, now); err != nil {
			return err
		}
		totals, err := sweepAgentBandwidthTx(tx, []string{resourceGroupID}, now)
		if err != nil {
			return err
		}
		decision, err = reconcileResourceGroupQuotaTx(tx, resourceGroupID, agentBandwidthMetric, totals[resourceGroupID], now)
		return err
	})
	return decision, err
}

func reconcileAgentBandwidthTx(tx *gorm.DB, agentID, resourceGroupID string, current int64, now time.Time) (QuotaDecision, error) {
	coordinationScope := quotaScope{SubjectKind: "agent", SubjectID: agentID, ResourceGroupID: ""}
	if _, err := ensureQuotaUsageTx(tx, coordinationScope, agentBandwidthMetric, now); err != nil {
		return QuotaDecision{}, err
	}
	var agent AgentRow
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", agentID).First(&agent).Error; err != nil {
		return QuotaDecision{}, err
	}
	var previous []QuotaUsageRow
	if err := tx.Where("subject_kind = ? AND subject_id = ? AND metric = ? AND resource_group_id <> ''", "agent", agentID, agentBandwidthMetric).Find(&previous).Error; err != nil {
		return QuotaDecision{}, err
	}
	groupSet := map[string]struct{}{resourceGroupID: {}}
	for _, usage := range previous {
		groupSet[usage.ResourceGroupID] = struct{}{}
	}
	groups := make([]string, 0, len(groupSet))
	for groupID := range groupSet {
		groups = append(groups, groupID)
	}
	sort.Strings(groups)
	if err := lockBandwidthGroupsTx(tx, groups, now); err != nil {
		return QuotaDecision{}, err
	}
	if err := tx.Where("subject_kind = ? AND subject_id = ? AND metric = ? AND resource_group_id <> ? AND resource_group_id <> ''", "agent", agentID, agentBandwidthMetric, resourceGroupID).Delete(&QuotaUsageRow{}).Error; err != nil {
		return QuotaDecision{}, err
	}
	scope := quotaScope{SubjectKind: "agent", SubjectID: agentID, ResourceGroupID: resourceGroupID}
	usage, err := ensureQuotaUsageTx(tx, scope, agentBandwidthMetric, now)
	if err != nil {
		return QuotaDecision{}, err
	}
	// The contribution is stamped explicitly (Save would replace updated_at
	// with GORM's local-time auto-update stamp), always in UTC.
	if err := tx.Model(&QuotaUsageRow{}).Where("id = ?", usage.ID).Updates(map[string]any{
		"current": current, "reset_at": nil, "updated_at": agentBandwidthStamp(now),
	}).Error; err != nil {
		return QuotaDecision{}, err
	}
	// One sweep after the agent's own contribution is stamped: it drops stale
	// contributions of every affected group and returns the fresh totals.
	totals, err := sweepAgentBandwidthTx(tx, groups, now)
	if err != nil {
		return QuotaDecision{}, err
	}
	var decision QuotaDecision
	for _, groupID := range groups {
		groupDecision, err := reconcileResourceGroupQuotaTx(tx, groupID, agentBandwidthMetric, totals[groupID], now)
		if err != nil {
			return QuotaDecision{}, err
		}
		if groupID == resourceGroupID {
			decision = groupDecision
		}
	}
	return decision, nil
}

func removeAgentBandwidthTx(tx *gorm.DB, agentID string, now time.Time) error {
	coordinationScope := quotaScope{SubjectKind: "agent", SubjectID: agentID, ResourceGroupID: ""}
	if _, err := ensureQuotaUsageTx(tx, coordinationScope, agentBandwidthMetric, now); err != nil {
		return err
	}
	var previous []QuotaUsageRow
	if err := tx.Where("subject_kind = ? AND subject_id = ? AND metric = ? AND resource_group_id <> ''", "agent", agentID, agentBandwidthMetric).Find(&previous).Error; err != nil {
		return err
	}
	groups := make([]string, 0, len(previous))
	seen := make(map[string]struct{}, len(previous))
	for _, usage := range previous {
		if _, found := seen[usage.ResourceGroupID]; found {
			continue
		}
		seen[usage.ResourceGroupID] = struct{}{}
		groups = append(groups, usage.ResourceGroupID)
	}
	sort.Strings(groups)
	if err := lockBandwidthGroupsTx(tx, groups, now); err != nil {
		return err
	}
	if err := tx.Where("subject_kind = ? AND subject_id = ? AND metric = ?", "agent", agentID, agentBandwidthMetric).Delete(&QuotaUsageRow{}).Error; err != nil {
		return err
	}
	totals, err := sweepAgentBandwidthTx(tx, groups, now)
	if err != nil {
		return err
	}
	for _, groupID := range groups {
		if _, err := reconcileResourceGroupQuotaTx(tx, groupID, agentBandwidthMetric, totals[groupID], now); err != nil {
			return err
		}
	}
	return nil
}

func lockBandwidthGroupsTx(tx *gorm.DB, groups []string, now time.Time) error {
	groups = append([]string(nil), groups...)
	sort.Strings(groups)
	for _, groupID := range groups {
		scope := quotaScope{SubjectKind: "resource_group", SubjectID: groupID, ResourceGroupID: groupID}
		if _, err := ensureQuotaUsageTx(tx, scope, agentBandwidthMetric, now); err != nil {
			return err
		}
	}
	return nil
}

// agentBandwidthStamp is the updated_at value written for an agent bandwidth
// contribution observed at now. Contributions are always stamped in UTC so
// the stored representation does not depend on the host time zone.
func agentBandwidthStamp(now time.Time) time.Time {
	return now.UTC()
}

// agentBandwidthFresh reports whether a contribution stamped at updatedAt
// still counts at now. The comparison is done on time.Time instants in Go,
// never on the stored values in SQL: SQLite keeps timestamps as strings with
// their zone offset (rows written before contributions were stamped in UTC
// carry GORM's local-time auto-update stamp), and comparing such strings
// is only correct when every value uses the same offset.
func agentBandwidthFresh(updatedAt, now time.Time) bool {
	return !updatedAt.Before(now.Add(-agentBandwidthFreshness))
}

// agentBandwidthContributionsTx loads the agent contributions of the given
// resource groups.
func agentBandwidthContributionsTx(tx *gorm.DB, groups []string) ([]QuotaUsageRow, error) {
	var rows []QuotaUsageRow
	if len(groups) == 0 {
		return rows, nil
	}
	err := tx.Select("id", "subject_id", "resource_group_id", "current", "updated_at").
		Where("subject_kind = ? AND metric = ? AND resource_group_id IN ?", "agent", agentBandwidthMetric, groups).
		Order("id ASC").Find(&rows).Error
	return rows, err
}

// agentBandwidthCertainlyStaleSlack must exceed how far a stored stamp's wall
// clock can run behind its instant, i.e. the most negative UTC offset (-12h).
// SQLite compares the stored strings lexically, so a legacy local-time stamp
// from a UTC-12 host sorts up to 12h below its instant; with a 15h slack a
// row whose stored value sorts below now-freshness-slack is stale on every
// dialect. Stamps whose wall clock runs ahead (positive offsets) only sort
// later and are left to the exact Go-side check.
const agentBandwidthCertainlyStaleSlack = 15 * time.Hour

// sweepAgentBandwidthTx deletes the stale agent contributions of the given
// groups and returns the fresh total per group. Rows that are stale on every
// dialect are deleted in SQL without being loaded; the remaining rows are
// loaded once and judged by agentBandwidthFresh, so legacy local-time stamps
// and host time zones are handled exactly as in ResourceGroupBandwidthStatuses.
func sweepAgentBandwidthTx(tx *gorm.DB, groups []string, now time.Time) (map[string]int64, error) {
	totals := make(map[string]int64, len(groups))
	if len(groups) == 0 {
		return totals, nil
	}
	cutoff := agentBandwidthStamp(now.Add(-agentBandwidthFreshness - agentBandwidthCertainlyStaleSlack))
	if err := tx.Where("subject_kind = ? AND metric = ? AND resource_group_id IN ? AND updated_at < ?", "agent", agentBandwidthMetric, groups, cutoff).
		Delete(&QuotaUsageRow{}).Error; err != nil {
		return nil, err
	}
	rows, err := agentBandwidthContributionsTx(tx, groups)
	if err != nil {
		return nil, err
	}
	stale := make([]string, 0)
	for _, row := range rows {
		if !agentBandwidthFresh(row.UpdatedAt, now) {
			stale = append(stale, row.ID)
			continue
		}
		totals[row.ResourceGroupID] += row.Current
	}
	if len(stale) > 0 {
		if err := tx.Where("id IN ?", stale).Delete(&QuotaUsageRow{}).Error; err != nil {
			return nil, err
		}
	}
	return totals, nil
}

func reconcileResourceGroupQuotaTx(tx *gorm.DB, resourceGroupID, metric string, current int64, now time.Time) (QuotaDecision, error) {
	scope := quotaScope{SubjectKind: "resource_group", SubjectID: resourceGroupID, ResourceGroupID: resourceGroupID}
	var policies []QuotaPolicyRow
	if err := tx.Where("subject_kind = ? AND subject_id = ? AND resource_group_id = ? AND metric = ?", scope.SubjectKind, scope.SubjectID, scope.ResourceGroupID, metric).Order("id ASC").Find(&policies).Error; err != nil {
		return QuotaDecision{}, err
	}
	usage, err := ensureQuotaUsageTx(tx, scope, metric, now)
	if err != nil {
		return QuotaDecision{}, err
	}
	usage.Current, usage.ResetAt, usage.UpdatedAt = current, nil, now
	if err := tx.Save(usage).Error; err != nil {
		return QuotaDecision{}, err
	}
	decision := QuotaDecision{Metric: metric, ResourceGroupID: resourceGroupID, Current: current, Limit: -1, Allowed: true}
	bestRemaining := int64(^uint64(0) >> 1)
	bestAction, bestPolicyID := "", ""
	for _, policy := range policies {
		if policy.ResetAt != nil && !now.Before(*policy.ResetAt) {
			policy.ResetAt = nil
			if err := tx.Model(&QuotaPolicyRow{}).Where("id = ?", policy.ID).Updates(map[string]any{"reset_at": nil, "updated_at": now}).Error; err != nil {
				return QuotaDecision{}, err
			}
		}
		policyUsage, err := ensureQuotaPolicyUsageTx(tx, policy, resourceGroupID, now)
		if err != nil {
			return QuotaDecision{}, err
		}
		policyUsage.Current, policyUsage.ResetAt, policyUsage.UpdatedAt = current, policy.ResetAt, now
		if err := tx.Save(policyUsage).Error; err != nil {
			return QuotaDecision{}, err
		}
		remaining := policy.Limit - current
		if quotaPolicyPreferred(remaining, policy, bestRemaining, bestAction, bestPolicyID) {
			bestRemaining, bestAction, bestPolicyID = remaining, policy.ExceedAction, policy.ID
			decision.Limit, decision.ExceedAction, decision.RecoveryCondition, decision.ResetAt = policy.Limit, policy.ExceedAction, policy.RecoveryCondition, policy.ResetAt
		}
	}
	decision.Allowed = decision.Limit < 0 || current <= decision.Limit
	return decision, nil
}

// ConsumeQuotaForResource is the transaction-aware bridge used by governed
// resource mutations. The resource inherits its owning object's group (an
// HTTP/L4 rule inherits its agent group) and the caller's revision transaction
// also owns the quota counter and success audit event.
func (s *GormStore) ConsumeQuotaForResource(ctx context.Context, resourceKind, resourceID, ownerKind, ownerID, metric string, delta int64) (QuotaDecision, error) {
	actor, ok := QuotaActorFromContext(ctx)
	if !ok {
		return QuotaDecision{}, ErrQuotaActorRequired
	}
	var decision QuotaDecision
	err := s.SecurityTransaction(ctx, func(tx *GormStore) error {
		now := time.Now().UTC()
		groupID := "default"
		var ownerBinding ResourceBindingRow
		bindingErr := tx.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("resource_kind = ? AND resource_id = ?", ownerKind, ownerID).First(&ownerBinding).Error
		if bindingErr == nil {
			groupID = ownerBinding.ResourceGroupID
		} else if !errors.Is(bindingErr, gorm.ErrRecordNotFound) {
			return bindingErr
		}
		if delta > 0 {
			var resourceBinding ResourceBindingRow
			resourceBindingErr := tx.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("resource_kind = ? AND resource_id = ?", resourceKind, resourceID).First(&resourceBinding).Error
			switch {
			case resourceBindingErr == nil:
				groupID = resourceBinding.ResourceGroupID
			case errors.Is(resourceBindingErr, gorm.ErrRecordNotFound):
				binding := ResourceBindingRow{
					ID: securityID("res"), ResourceKind: resourceKind, ResourceID: resourceID, ResourceGroupID: groupID,
					ParentResourceKind: ownerKind, ParentResourceID: ownerID, UpdatedAt: now,
				}
				if err := tx.db.WithContext(ctx).Create(&binding).Error; err != nil {
					return err
				}
			default:
				return resourceBindingErr
			}
		}
		var allocations []QuotaAllocationRow
		if err := tx.db.WithContext(ctx).Where("resource_kind = ? AND resource_id = ? AND metric = ?", resourceKind, resourceID, metric).Find(&allocations).Error; err != nil {
			return err
		}
		if delta > 0 && len(allocations) > 0 {
			return nil
		}
		var scopes []quotaScope
		if delta <= 0 {
			for _, allocation := range allocations {
				scopes = append(scopes, quotaScope{SubjectKind: allocation.SubjectKind, SubjectID: allocation.SubjectID, ResourceGroupID: allocation.ResourceGroupID})
			}
		} else {
			if actor.Bootstrap {
				scopes = []quotaScope{{SubjectKind: "resource_group", SubjectID: groupID, ResourceGroupID: groupID}}
			} else {
				var err error
				scopes, err = tx.quotaScopesTx(tx.db.WithContext(ctx), actor.UserID, groupID)
				if err != nil {
					return err
				}
			}
		}
		if len(scopes) == 0 {
			decision = QuotaDecision{Metric: metric, ResourceGroupID: groupID, Limit: -1, Allowed: true}
		} else {
			var consumeErr error
			decision, consumeErr = tx.consumeQuotaScopesTx(tx.db.WithContext(ctx), scopes, metric, delta, now, true, false)
			if consumeErr != nil {
				return consumeErr
			}
		}
		if delta > 0 {
			rows := make([]QuotaAllocationRow, 0, len(scopes))
			for _, scope := range scopes {
				rows = append(rows, QuotaAllocationRow{
					ID: quotaAllocationID(resourceKind, resourceID, metric, scope), ResourceKind: resourceKind, ResourceID: resourceID, Metric: metric,
					SubjectKind: scope.SubjectKind, SubjectID: scope.SubjectID, ResourceGroupID: scope.ResourceGroupID,
					Amount: delta, CreatedAt: now,
				})
			}
			if len(rows) > 0 {
				if err := tx.db.WithContext(ctx).Create(&rows).Error; err != nil {
					return err
				}
			}
		} else if len(allocations) > 0 {
			if err := tx.db.WithContext(ctx).Where("resource_kind = ? AND resource_id = ? AND metric = ?", resourceKind, resourceID, metric).Delete(&QuotaAllocationRow{}).Error; err != nil {
				return err
			}
		}
		if delta <= 0 {
			if err := detachPluginConsumerBindingsTx(tx.db.WithContext(ctx), resourceKind, resourceID, now); err != nil {
				return err
			}
			if err := tx.db.WithContext(ctx).Where("resource_kind = ? AND resource_id = ?", resourceKind, resourceID).Delete(&ResourceBindingRow{}).Error; err != nil {
				return err
			}
		}
		metadata, _ := json.Marshal(map[string]any{"metric": metric, "delta": delta, "current": decision.Current, "limit": decision.Limit, "recovery_condition": decision.RecoveryCondition})
		return tx.AppendAuditEvent(ctx, AuditEventRow{
			ID: securityID("audit"), ActorID: actor.UserID, SessionID: actor.SessionID, Action: "quota.consume",
			TargetKind: resourceKind, TargetID: resourceID, ResourceGroupID: groupID, CorrelationID: actor.CorrelationID,
			Result: "success", MetadataJSON: string(metadata), CreatedAt: time.Now().UTC(),
		})
	})
	return decision, err
}

func securityID(prefix string) string {
	value := make([]byte, 16)
	if _, err := rand.Read(value); err != nil {
		panic(err)
	}
	return prefix + "_" + hex.EncodeToString(value)
}

const (
	defaultAuditRetentionMaxRows = 20000
	defaultAuditRetentionMaxAge  = 90 * 24 * time.Hour
	auditPruneEveryNWrites       = 256
	auditPruneBatchSize          = 500
)

var auditAppendCounter atomic.Uint64

type AuditEventFilter struct {
	Action     string
	TargetKind string
	TargetID   string
	ActorID    string
	Result     string
	Query      string
	Since      *time.Time
	Until      *time.Time
	Limit      int
	Page       int
	Cursor     string
}

type AuditEventPage struct {
	Events     []AuditEventRow
	NextCursor string
	HasMore    bool
	Total      int64
	Page       int
	Limit      int
	TotalPages int
}

func (s *GormStore) AppendAuditEvent(ctx context.Context, row AuditEventRow) error {
	if discardAuditAction(row.Action) {
		return nil
	}
	if row.ID == "" {
		row.ID = securityID("audit")
	}
	row.Action = strings.ToLower(strings.TrimSpace(row.Action))
	row.TargetKind = strings.ToLower(strings.TrimSpace(row.TargetKind))
	row.Result = strings.ToLower(strings.TrimSpace(row.Result))
	if row.CreatedAt.IsZero() {
		row.CreatedAt = time.Now().UTC()
	} else {
		row.CreatedAt = row.CreatedAt.UTC()
	}
	if strings.TrimSpace(row.MetadataJSON) == "" {
		row.MetadataJSON = "{}"
	}
	if err := s.writeTransaction(ctx, func(tx *gorm.DB) error { return tx.Create(&row).Error }); err != nil {
		return err
	}
	if auditAppendCounter.Add(1)%auditPruneEveryNWrites == 0 {
		s.scheduleBackgroundAuditPrune()
	}
	return nil
}

func (s *GormStore) scheduleBackgroundAuditPrune() {
	target := s
	if target == nil {
		return
	}
	if target.transactionScoped {
		target = target.rootStore
	}
	if target == nil || target.transactionScoped || target.db == nil {
		return
	}
	if !target.auditPruneRunning.CompareAndSwap(false, true) {
		return
	}
	target.auditPruneMu.Lock()
	if target.auditPruneClosed {
		target.auditPruneMu.Unlock()
		target.auditPruneRunning.Store(false)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	target.auditPruneCancel = cancel
	target.auditPruneWG.Add(1)
	target.auditPruneMu.Unlock()

	go func() {
		defer target.auditPruneWG.Done()
		defer cancel()
		defer target.auditPruneRunning.Store(false)
		_, _ = target.PruneAuditEvents(ctx, ResolveLogMaxRows(defaultAuditRetentionMaxRows), ResolveLogRetentionAge())
	}()
}

func discardAuditAction(action string) bool {
	switch strings.ToLower(strings.TrimSpace(action)) {
	case "auth.bootstrap", "plugin.audit.token-resolve", "plugin.event.token-resolve", "plugin.ui.token-resolve":
		return true
	default:
		return false
	}
}

func (s *GormStore) ListAuditEvents(ctx context.Context, limit int) ([]AuditEventRow, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	var rows []AuditEventRow
	err := s.db.WithContext(ctx).Order("created_at DESC, id DESC").Limit(limit).Find(&rows).Error
	return rows, err
}

type auditEventCursor struct {
	CreatedAt time.Time `json:"created_at"`
	ID        string    `json:"id"`
}

func encodeAuditEventCursor(row AuditEventRow) string {
	encoded, err := json.Marshal(auditEventCursor{
		CreatedAt: row.CreatedAt.UTC(),
		ID:        row.ID,
	})
	if err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(encoded)
}

func decodeAuditEventCursor(raw string) (auditEventCursor, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return auditEventCursor{}, nil
	}
	data, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return auditEventCursor{}, fmt.Errorf("invalid audit cursor")
	}
	var cursor auditEventCursor
	if err := json.Unmarshal(data, &cursor); err != nil || cursor.ID == "" || cursor.CreatedAt.IsZero() {
		return auditEventCursor{}, fmt.Errorf("invalid audit cursor")
	}
	return cursor, nil
}

func (s *GormStore) QueryAuditEvents(ctx context.Context, filter AuditEventFilter) (AuditEventPage, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 500 {
		limit = 500
	}

	base := s.db.WithContext(ctx).Model(&AuditEventRow{})
	if action := strings.TrimSpace(filter.Action); action != "" {
		if strings.HasSuffix(action, "*") {
			prefix := strings.ToLower(strings.TrimSuffix(action, "*"))
			if prefix != "" {
				base = base.Where("action >= ? AND action < ?", prefix, prefix+"\uffff")
			}
		} else {
			base = base.Where("action = ?", strings.ToLower(action))
		}
	}
	if targetKind := strings.TrimSpace(filter.TargetKind); targetKind != "" {
		base = base.Where("target_kind = ?", strings.ToLower(targetKind))
	}
	if targetID := strings.TrimSpace(filter.TargetID); targetID != "" {
		base = base.Where("target_id = ?", targetID)
	}
	if actorID := strings.TrimSpace(filter.ActorID); actorID != "" {
		base = base.Where("actor_id = ?", actorID)
	}
	if result := strings.TrimSpace(filter.Result); result != "" {
		base = base.Where("result = ?", strings.ToLower(result))
	}
	if filter.Since != nil && !filter.Since.IsZero() {
		base = base.Where("created_at >= ?", filter.Since.UTC())
	}
	if filter.Until != nil && !filter.Until.IsZero() {
		base = base.Where("created_at <= ?", filter.Until.UTC())
	}
	if q := strings.ToLower(strings.TrimSpace(filter.Query)); q != "" {
		like := "%" + q + "%"
		base = base.Where(
			"LOWER(action) LIKE ? OR LOWER(target_kind) LIKE ? OR LOWER(target_id) LIKE ? OR LOWER(actor_id) LIKE ? OR LOWER(error_class) LIKE ? OR LOWER(metadata_json) LIKE ?",
			like, like, like, like, like, like,
		)
	}

	var total int64
	if err := base.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return AuditEventPage{}, err
	}

	query := base.Session(&gorm.Session{})
	pageNum := 1
	if strings.TrimSpace(filter.Cursor) != "" {
		cursor, err := decodeAuditEventCursor(filter.Cursor)
		if err != nil {
			return AuditEventPage{}, err
		}
		query = query.Where(
			"(created_at, id) < (?, ?)",
			cursor.CreatedAt.UTC(), cursor.ID,
		)
	} else if filter.Page > 1 {
		pageNum = filter.Page
		query = query.Offset((pageNum - 1) * limit)
	}

	var rows []AuditEventRow
	if err := query.Order("created_at DESC, id DESC").Limit(limit + 1).Find(&rows).Error; err != nil {
		return AuditEventPage{}, err
	}

	hasMore := false
	nextCursor := ""
	if len(rows) > limit {
		hasMore = true
		rows = rows[:limit]
		nextCursor = encodeAuditEventCursor(rows[len(rows)-1])
	}
	totalPages := 0
	if total > 0 {
		totalPages = int((total + int64(limit) - 1) / int64(limit))
	}
	return AuditEventPage{
		Events:     rows,
		NextCursor: nextCursor,
		HasMore:    hasMore,
		Total:      total,
		Page:       pageNum,
		Limit:      limit,
		TotalPages: totalPages,
	}, nil
}

func (s *GormStore) ClearAuditEvents(ctx context.Context) (int64, error) {
	return s.pruneAuditEventsInBatches(ctx, func(q *gorm.DB) *gorm.DB {
		return q
	})
}

func (s *GormStore) PruneAuditEvents(ctx context.Context, maxRows int, maxAge time.Duration) (int64, error) {
	if maxRows <= 0 && maxAge <= 0 {
		return 0, nil
	}
	var deleted int64
	if maxAge > 0 {
		cutoff := time.Now().UTC().Add(-maxAge)
		n, err := s.pruneAuditEventsInBatches(ctx, func(q *gorm.DB) *gorm.DB {
			return q.Where("created_at < ?", cutoff)
		})
		deleted += n
		if err != nil {
			return deleted, err
		}
	}
	if maxRows > 0 {
		type auditBoundary struct {
			ID        string
			CreatedAt time.Time
		}
		var boundaries []auditBoundary
		if err := s.db.WithContext(ctx).Model(&AuditEventRow{}).
			Select("id", "created_at").
			Order("created_at DESC, id DESC").
			Offset(maxRows).
			Limit(1).
			Find(&boundaries).Error; err != nil {
			return deleted, err
		}
		if len(boundaries) == 0 {
			return deleted, nil
		}
		boundary := boundaries[0]
		n, err := s.pruneAuditEventsInBatches(ctx, func(q *gorm.DB) *gorm.DB {
			return q.Where("(created_at, id) <= (?, ?)", boundary.CreatedAt.UTC(), boundary.ID)
		})
		deleted += n
		if err != nil {
			return deleted, err
		}
	}
	return deleted, nil
}

func (s *GormStore) pruneAuditEventsInBatches(ctx context.Context, applyFilter func(*gorm.DB) *gorm.DB) (int64, error) {
	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		var ids []string
		var batchDeleted int64
		err := s.writeTransaction(ctx, func(tx *gorm.DB) error {
			query := applyFilter(tx.Model(&AuditEventRow{}).Select("id"))
			if err := query.Order("created_at ASC, id ASC").Limit(auditPruneBatchSize).Pluck("id", &ids).Error; err != nil || len(ids) == 0 {
				return err
			}
			res := tx.Where("id IN ?", ids).Delete(&AuditEventRow{})
			batchDeleted = res.RowsAffected
			return res.Error
		})
		total += batchDeleted
		if err != nil {
			return total, err
		}
		if len(ids) < auditPruneBatchSize {
			return total, nil
		}
	}
}

func (s *GormStore) CreateSecret(ctx context.Context, secret SecretRow, version SecretVersionRow) error {
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		if err := tx.Create(&secret).Error; err != nil {
			return err
		}
		return tx.Create(&version).Error
	})
}

func (s *GormStore) RotateSecret(ctx context.Context, secret SecretRow, version SecretVersionRow) error {
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		var current SecretRow
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", secret.ID).First(&current).Error; err != nil {
			return err
		}
		if current.RetiredAt != nil {
			return errors.New("secret is retired")
		}
		if version.Version != current.ActiveVersion+1 {
			return fmt.Errorf("secret version conflict")
		}
		if err := tx.Create(&version).Error; err != nil {
			return err
		}
		return tx.Model(&SecretRow{}).Where("id = ? AND active_version = ?", secret.ID, current.ActiveVersion).Updates(map[string]any{
			"active_version": version.Version, "fingerprint": secret.Fingerprint, "rotated_at": secret.RotatedAt,
		}).Error
	})
}

func (s *GormStore) GetSecret(ctx context.Context, id string) (SecretRow, error) {
	var row SecretRow
	db := s.db.WithContext(ctx)
	if s.transactionScoped {
		db = db.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	err := db.Where("id = ?", id).First(&row).Error
	return row, err
}

func (s *GormStore) ListSecrets(ctx context.Context, resourceGroupIDs []string) ([]SecretRow, error) {
	query := s.db.WithContext(ctx).Where("retired_at IS NULL").Order("name ASC")
	if resourceGroupIDs != nil {
		if len(resourceGroupIDs) == 0 {
			return []SecretRow{}, nil
		}
		query = query.Where("resource_group_id IN ?", resourceGroupIDs)
	}
	var rows []SecretRow
	err := query.Find(&rows).Error
	return rows, err
}

func (s *GormStore) GetSecretVersion(ctx context.Context, id string, version uint64) (SecretVersionRow, error) {
	var row SecretVersionRow
	db := s.db.WithContext(ctx)
	if s.transactionScoped {
		db = db.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	err := db.Where("secret_id = ? AND version = ? AND destroyed_at IS NULL", id, version).First(&row).Error
	return row, err
}

func (s *GormStore) ReencryptSecretVersion(ctx context.Context, version SecretVersionRow, previousKeyID string) error {
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		result := tx.Model(&SecretVersionRow{}).
			Where("secret_id = ? AND version = ? AND key_id = ? AND destroyed_at IS NULL", version.SecretID, version.Version, previousKeyID).
			Updates(map[string]any{"key_id": version.KeyID, "nonce": version.Nonce, "ciphertext": version.Ciphertext})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return errors.New("secret master-key migration conflict")
		}
		return nil
	})
}

func (s *GormStore) MarkSecretUsed(ctx context.Context, id string, at time.Time) error {
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		return tx.Model(&SecretRow{}).Where("id = ? AND retired_at IS NULL", id).Update("last_used_at", at).Error
	})
}

// ListResourceBindingsForResources reads the bindings of the given resources
// of one kind in one query. Resources without a binding are absent.
func (s *GormStore) ListResourceBindingsForResources(ctx context.Context, kind string, ids []string) ([]ResourceBindingRow, error) {
	ids = uniqueNonEmptyStrings(ids)
	if len(ids) == 0 {
		return []ResourceBindingRow{}, nil
	}
	var rows []ResourceBindingRow
	err := s.db.WithContext(ctx).Where("resource_kind = ? AND resource_id IN ?", kind, ids).Order("resource_id ASC").Find(&rows).Error
	return rows, err
}

// ResourceGroupQuotaStatuses is the batch form of ResourceGroupQuotaStatus:
// it evaluates the metric for every group with a fixed number of reads and
// returns one decision per requested group.
func (s *GormStore) ResourceGroupQuotaStatuses(ctx context.Context, resourceGroupIDs []string, metric string) (map[string]QuotaDecision, error) {
	groups := uniqueNonEmptyStrings(resourceGroupIDs)
	out := make(map[string]QuotaDecision, len(groups))
	if len(groups) == 0 {
		return out, nil
	}
	usageIDs := make([]string, 0, len(groups))
	usageIDByGroup := make(map[string]string, len(groups))
	for _, groupID := range groups {
		id := quotaUsageID(quotaScope{SubjectKind: "resource_group", SubjectID: groupID, ResourceGroupID: groupID}, metric)
		usageIDs = append(usageIDs, id)
		usageIDByGroup[groupID] = id
	}
	var usages []QuotaUsageRow
	if err := s.db.WithContext(ctx).Where("id IN ?", usageIDs).Find(&usages).Error; err != nil {
		return nil, err
	}
	usageByID := make(map[string]QuotaUsageRow, len(usages))
	for _, usage := range usages {
		usageByID[usage.ID] = usage
	}
	policiesByGroup, err := s.resourceGroupPolicies(ctx, groups, metric)
	if err != nil {
		return nil, err
	}
	policyUsageByID := map[string]QuotaPolicyUsageRow{}
	if !isCountQuotaMetric(metric) {
		policyUsageIDs := []string{}
		for groupID, policies := range policiesByGroup {
			for _, policy := range policies {
				policyUsageIDs = append(policyUsageIDs, quotaPolicyUsageID(policy.ID, groupID))
			}
		}
		if len(policyUsageIDs) > 0 {
			var policyUsages []QuotaPolicyUsageRow
			if err := s.db.WithContext(ctx).Where("id IN ?", policyUsageIDs).Find(&policyUsages).Error; err != nil {
				return nil, err
			}
			for _, usage := range policyUsages {
				policyUsageByID[usage.ID] = usage
			}
		}
	}
	now := time.Now().UTC()
	for _, groupID := range groups {
		usage := usageByID[usageIDByGroup[groupID]]
		decision := QuotaDecision{Metric: metric, ResourceGroupID: groupID, Limit: -1, Allowed: true}
		policies := policiesByGroup[groupID]
		bestRemaining := int64(^uint64(0) >> 1)
		bestAction, bestPolicyID := "", ""
		for _, policy := range policies {
			current := usage.Current
			if !isCountQuotaMetric(metric) {
				current = policyUsageByID[quotaPolicyUsageID(policy.ID, groupID)].Current
				if policy.ResetAt != nil && !now.Before(*policy.ResetAt) {
					current = 0
				}
			}
			remaining := policy.Limit - current
			if quotaPolicyPreferred(remaining, policy, bestRemaining, bestAction, bestPolicyID) {
				bestRemaining, bestAction, bestPolicyID = remaining, policy.ExceedAction, policy.ID
				decision.Current = current
				decision.Limit, decision.ExceedAction, decision.RecoveryCondition, decision.ResetAt = policy.Limit, policy.ExceedAction, policy.RecoveryCondition, policy.ResetAt
			}
		}
		if len(policies) == 0 {
			decision.Current = usage.Current
		}
		decision.Allowed = decision.Limit < 0 || decision.Current <= decision.Limit
		out[groupID] = decision
	}
	return out, nil
}

// ResourceGroupBandwidthStatuses evaluates the bandwidth policies of each
// group against the sum of its fresh agent contributions without writing.
// The decision equals what RefreshResourceGroupBandwidth would return at
// now; the persisted usage rows are refreshed by traffic ingestion and the
// periodic RefreshAllResourceGroupBandwidth job instead of by readers.
func (s *GormStore) ResourceGroupBandwidthStatuses(ctx context.Context, resourceGroupIDs []string, now time.Time) (map[string]QuotaDecision, error) {
	groups := uniqueNonEmptyStrings(resourceGroupIDs)
	out := make(map[string]QuotaDecision, len(groups))
	if len(groups) == 0 {
		return out, nil
	}
	// Freshness is decided by agentBandwidthFresh, the same Go-side instant
	// comparison the writing paths use, so reads and writes agree on every
	// dialect and host time zone.
	contributions, err := agentBandwidthContributionsTx(s.db.WithContext(ctx), groups)
	if err != nil {
		return nil, err
	}
	totalByGroup := make(map[string]int64, len(groups))
	for _, contribution := range contributions {
		if !agentBandwidthFresh(contribution.UpdatedAt, now) {
			continue
		}
		totalByGroup[contribution.ResourceGroupID] += contribution.Current
	}
	policiesByGroup, err := s.resourceGroupPolicies(ctx, groups, agentBandwidthMetric)
	if err != nil {
		return nil, err
	}
	for _, groupID := range groups {
		current := totalByGroup[groupID]
		decision := QuotaDecision{Metric: agentBandwidthMetric, ResourceGroupID: groupID, Current: current, Limit: -1, Allowed: true}
		bestRemaining := int64(^uint64(0) >> 1)
		bestAction, bestPolicyID := "", ""
		for _, policy := range policiesByGroup[groupID] {
			if policy.ResetAt != nil && !now.Before(*policy.ResetAt) {
				policy.ResetAt = nil
			}
			remaining := policy.Limit - current
			if quotaPolicyPreferred(remaining, policy, bestRemaining, bestAction, bestPolicyID) {
				bestRemaining, bestAction, bestPolicyID = remaining, policy.ExceedAction, policy.ID
				decision.Limit, decision.ExceedAction, decision.RecoveryCondition, decision.ResetAt = policy.Limit, policy.ExceedAction, policy.RecoveryCondition, policy.ResetAt
			}
		}
		decision.Allowed = decision.Limit < 0 || current <= decision.Limit
		out[groupID] = decision
	}
	return out, nil
}

// RefreshAllResourceGroupBandwidth runs RefreshResourceGroupBandwidth for
// every group that has bandwidth usage or a bandwidth policy, so stale agent
// contributions expire and the persisted group usage follows them even when
// no heartbeat arrives. It returns the number of refreshed groups.
func (s *GormStore) RefreshAllResourceGroupBandwidth(ctx context.Context, now time.Time) (int, error) {
	var usageGroups []string
	if err := s.db.WithContext(ctx).Model(&QuotaUsageRow{}).
		Where("metric = ? AND resource_group_id <> ''", agentBandwidthMetric).
		Distinct().Pluck("resource_group_id", &usageGroups).Error; err != nil {
		return 0, err
	}
	var policyGroups []string
	if err := s.db.WithContext(ctx).Model(&QuotaPolicyRow{}).
		Where("subject_kind = ? AND metric = ?", "resource_group", agentBandwidthMetric).
		Distinct().Pluck("subject_id", &policyGroups).Error; err != nil {
		return 0, err
	}
	groups := uniqueNonEmptyStrings(usageGroups, policyGroups)
	sort.Strings(groups)
	refreshed := 0
	var refreshErr error
	for _, groupID := range groups {
		if err := ctx.Err(); err != nil {
			return refreshed, err
		}
		if _, err := s.RefreshResourceGroupBandwidth(ctx, groupID, now); err != nil {
			refreshErr = errors.Join(refreshErr, fmt.Errorf("refresh bandwidth of resource group %s: %w", groupID, err))
			continue
		}
		refreshed++
	}
	return refreshed, refreshErr
}

// resourceGroupPolicies loads the policies of the given groups for one
// metric (subject = the group itself), ordered by policy ID per group.
func (s *GormStore) resourceGroupPolicies(ctx context.Context, groups []string, metric string) (map[string][]QuotaPolicyRow, error) {
	var policies []QuotaPolicyRow
	if err := s.db.WithContext(ctx).
		Where("subject_kind = ? AND subject_id IN ? AND metric = ?", "resource_group", groups, metric).
		Order("id ASC").Find(&policies).Error; err != nil {
		return nil, err
	}
	byGroup := make(map[string][]QuotaPolicyRow, len(groups))
	for _, policy := range policies {
		if policy.ResourceGroupID != policy.SubjectID {
			continue
		}
		byGroup[policy.SubjectID] = append(byGroup[policy.SubjectID], policy)
	}
	return byGroup, nil
}
