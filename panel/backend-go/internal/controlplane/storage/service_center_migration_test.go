package storage

import (
	"testing"

	"gorm.io/gorm"
)

// Test seams shared with the external SQLite lifecycle scenarios in
// service_center_migration_integration_test.go.

// SetServiceCenterMigrationFailpointForTest installs a migration failpoint for
// the duration of the test. Tests using it must not run in parallel.
func SetServiceCenterMigrationFailpointForTest(t testing.TB, fn func(stage string) error) {
	t.Helper()
	previous := serviceCenterMigrationFailpoint
	serviceCenterMigrationFailpoint = fn
	t.Cleanup(func() { serviceCenterMigrationFailpoint = previous })
}

// RawDBForTest exposes the store connection for fixture setup and assertions.
func RawDBForTest(store *GormStore) *gorm.DB { return store.db }
