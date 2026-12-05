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
	for _, test := range []struct {
		path string
		code int
	}{
		{"/agents", http.StatusOK},
		{"/db", http.StatusNotFound},
		{"/db/", http.StatusNotFound},
		{"/data/panel.db", http.StatusNotFound},
		{"/panel.db-wal", http.StatusNotFound},
	} {
		t.Run(test.path, func(t *testing.T) {
			response := httptest.NewRecorder()
			deps.staticHandler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, test.path, nil))
			if response.Code != test.code {
				t.Fatalf("response status = %d, want %d", response.Code, test.code)
			}
		})
	}
}
