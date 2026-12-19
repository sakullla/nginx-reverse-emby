package storage

import (
	"context"
	"strings"
)

// ListResourceBindingsForKinds reads every binding of the given resource
// kinds in one query (resource kind, resource id and resource group only).
// List authorization loads it once per request and checks each item in
// memory instead of looking up one binding per item.
func (s *GormStore) ListResourceBindingsForKinds(ctx context.Context, kinds []string) ([]ResourceBindingRow, error) {
	wanted := make([]string, 0, len(kinds))
	seen := make(map[string]struct{}, len(kinds))
	for _, kind := range kinds {
		kind = strings.TrimSpace(kind)
		if kind == "" {
			continue
		}
		if _, dup := seen[kind]; dup {
			continue
		}
		seen[kind] = struct{}{}
		wanted = append(wanted, kind)
	}
	if len(wanted) == 0 {
		return []ResourceBindingRow{}, nil
	}
	var rows []ResourceBindingRow
	err := s.db.WithContext(ctx).
		Select("resource_kind", "resource_id", "resource_group_id").
		Where("resource_kind IN ?", wanted).
		Find(&rows).Error
	return rows, err
}
