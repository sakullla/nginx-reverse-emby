package authz

import (
	"context"
	"errors"
	"gorm.io/gorm"
)

// ResolveIssuer loads the issuer independently of any panel session or cache.
func (m *Manager) ResolveIssuer(ctx context.Context, id string) (Actor, error) {
	u, err := m.GetUser(ctx, id)
	if errors.Is(err, gorm.ErrRecordNotFound) || u.Disabled {
		return Actor{}, ErrForbidden
	}
	if err != nil {
		return Actor{}, err
	}
	return m.reloadActor(ctx, Actor{ID: u.ID, Username: u.Username})
}

// ResourceGroup uses the same rule-to-agent fallback as panel authorization.
func (m *Manager) ResourceGroup(ctx context.Context, kind, id string) (string, error) {
	row, err := m.resourceBinding(ctx, kind, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return DefaultResourceGroup, nil
	}
	return row.ResourceGroupID, err
}
