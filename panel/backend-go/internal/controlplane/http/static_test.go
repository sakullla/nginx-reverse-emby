package http

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
)

func TestStaticHandlerProtectsDatabasePaths(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"index.html", "panel.db-wal"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	deps := Dependencies{Config: config.Config{FrontendDistDir: root}}
	handler := deps.staticHandler()
	request := func(path string) int {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		return recorder.Code
	}
	if request("/agents") != http.StatusOK {
		t.Fatal("SPA deep link should fall back to the app shell")
	}
	if request("/data/panel.db") != http.StatusNotFound {
		t.Fatal("database path reached the app shell")
	}
	if request("/panel.db-wal") != http.StatusNotFound {
		t.Fatal("database journal was served as a static file")
	}
}
