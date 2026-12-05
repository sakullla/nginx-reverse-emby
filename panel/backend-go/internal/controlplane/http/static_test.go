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

func TestStaticHandlerNegotiatesVersionedAssets(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "assets")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"app-ab_CD123.js", "app-ab_CD123.js.gz", "base-abcdefgh.css", "public.js"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	d := Dependencies{Config: config.Config{FrontendDistDir: root}}
	for _, tc := range []struct {
		name, accept, encoding, cache string
	}{
		{"app-ab_CD123.js", "br, gzip", "gzip", "public, max-age=31536000, immutable"},
		{"app-ab_CD123.js", "*;q=1, gzip;q=0", "", "public, max-age=31536000, immutable"},
		{"app-ab_CD123.js", "", "", "public, max-age=31536000, immutable"},
		{"base-abcdefgh.css", "gzip", "", "public, max-age=31536000, immutable"},
		{"public.js", "gzip", "", "public, max-age=300"},
	} {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			req := httptest.NewRequest(method, "/assets/"+tc.name, nil)
			req.Header.Set("Accept-Encoding", tc.accept)
			w := httptest.NewRecorder()
			d.staticHandler().ServeHTTP(w, req)
			if w.Code != http.StatusOK || w.Header().Get("Content-Encoding") != tc.encoding || w.Header().Get("Cache-Control") != tc.cache || w.Header().Get("Content-Type") != staticContentType(tc.name) {
				t.Fatalf("%s %s accept=%q: status=%d headers=%v", method, tc.name, tc.accept, w.Code, w.Header())
			}
			want := tc.name
			if tc.encoding == "gzip" {
				want += ".gz"
			}
			if tc.name != "public.js" && w.Header().Get("Vary") != "Accept-Encoding" {
				t.Fatalf("missing Vary for %s", tc.name)
			}
			if method == http.MethodHead {
				want = ""
			}
			if w.Body.String() != want {
				t.Fatalf("%s %s: body = %q, want %q", method, tc.name, w.Body.String(), want)
			}
		}
	}
}
