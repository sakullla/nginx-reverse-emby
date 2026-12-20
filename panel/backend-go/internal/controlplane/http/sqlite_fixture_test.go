package http

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

var httpSQLiteFixture struct {
	once sync.Once
	data []byte
	err  error
}

func httpSQLiteTestDSN(root string) string {
	return filepath.Join(root, "panel.db") +
		"?_pragma=journal_mode(MEMORY)&_pragma=synchronous(OFF)&_pragma=busy_timeout(5000)&_pragma=cache_size(-16384)&_pragma=temp_store(MEMORY)"
}

// newHTTPTestSQLiteStore clones a once-bootstrapped SQLite template with fast
// test pragmas so HTTP handler tests do not repeat full GORM schema migration
// and WAL fsyncs on every test.
func newHTTPTestSQLiteStore(t *testing.T, root string) (*storage.GormStore, error) {
	t.Helper()
	httpSQLiteFixture.once.Do(func() {
		templateRoot, err := os.MkdirTemp("", "nre-http-sqlite-template-")
		if err != nil {
			httpSQLiteFixture.err = err
			return
		}
		defer os.RemoveAll(templateRoot)
		store, err := storage.NewStore(storage.StoreConfig{
			Driver:              "sqlite",
			DSN:                 httpSQLiteTestDSN(templateRoot),
			DataRoot:            templateRoot,
			LocalAgentID:        "local",
			TrafficStatsEnabled: true,
		})
		if err != nil {
			httpSQLiteFixture.err = err
			return
		}
		if err := store.Close(); err != nil {
			httpSQLiteFixture.err = err
			return
		}
		httpSQLiteFixture.data, httpSQLiteFixture.err = os.ReadFile(filepath.Join(templateRoot, "panel.db"))
	})
	if httpSQLiteFixture.err != nil {
		return nil, httpSQLiteFixture.err
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(root, "panel.db"), httpSQLiteFixture.data, 0o600); err != nil {
		return nil, err
	}
	return storage.NewStore(storage.StoreConfig{
		Driver:              "sqlite",
		DSN:                 httpSQLiteTestDSN(root),
		DataRoot:            root,
		LocalAgentID:        "local",
		TrafficStatsEnabled: true,
		SkipBootstrapSchema: true,
	})
}
