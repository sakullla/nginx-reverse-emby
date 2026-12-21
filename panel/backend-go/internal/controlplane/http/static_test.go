package http

import (
	"bytes"
	"compress/gzip"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/embeddedassets"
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

func TestStaticHandlerServesJoinAgentPowerShellScript(t *testing.T) {
	deps := Dependencies{
		Config: config.Config{
			PublicURL: "https://panel.example.com/edge",
		},
	}

	for _, path := range []string{
		"/join-agent.ps1",
		"/panel-api/public/join-agent.ps1",
		"/api/public/join-agent.ps1",
	} {
		t.Run("GET "+path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			w := httptest.NewRecorder()
			deps.staticHandler().ServeHTTP(w, req)

			if w.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
			}
			if got := w.Header().Get("Content-Type"); got != "text/plain; charset=utf-8" {
				t.Fatalf("Content-Type = %q, want %q", got, "text/plain; charset=utf-8")
			}
			if got := w.Header().Get("Cache-Control"); got != "no-store" {
				t.Fatalf("Cache-Control = %q, want %q", got, "no-store")
			}
			body := w.Body.String()
			if strings.Contains(body, "__DEFAULT_MASTER_URL__") || strings.Contains(body, "__DEFAULT_ASSET_BASE_URL__") {
				t.Fatalf("script still contains unreplaced default placeholders")
			}
			if !strings.Contains(body, "$DefaultMasterUrl = 'https://panel.example.com/edge'") {
				t.Fatalf("script missing substituted default master URL")
			}
			if !strings.Contains(body, "$DefaultAssetBaseUrl = 'https://panel.example.com/edge/panel-api/public/agent-assets'") {
				t.Fatalf("script missing substituted default asset base URL")
			}
			// Guard critical cross-version PowerShell and PKI enrollment contracts.
			for _, forbidden := range []string{
				"[System.IO.Directory]::GetAccessControl",
				"[System.IO.File]::GetAccessControl",
				"[System.IO.Directory]::SetAccessControl",
				"[System.IO.File]::SetAccessControl",
			} {
				if strings.Contains(body, forbidden) {
					t.Fatalf("script must not rely on .NET Framework-only ACL API %q", forbidden)
				}
			}
			for _, required := range []string{
				"Get-Acl -LiteralPath",
				"$item.SetAccessControl($acl)",
				"[System.IO.FileSystemAclExtensions]::SetAccessControl($item, $acl)",
				"Prepare-LocalTunnelEnrollment",
				"Stage-PkiRegistrationResponse",
				"pki_enrollment_request_id",
				"tunnel_csr_pem",
				"New-ScheduledTaskTrigger -AtLogOn -User $currentUser",
				"Get-DefaultDataDir -PreferSystemScope:$isAdmin",
				"[System.Text.Encoding]::UTF8.GetBytes($payloadJson)",
				"function Install-NativeWindowsService",
				"function Invoke-UpgradeAgent",
				"--env-file",
				"failureflag $ServiceName 1",
				"D:P(A;$inheritance;GA;;;SY)(A;$inheritance;GA;;;BA)",
			} {
				if !strings.Contains(body, required) {
					t.Fatalf("script missing required contract snippet %q", required)
				}
			}
		})
	}

	t.Run("HEAD /join-agent.ps1", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodHead, "/join-agent.ps1", nil)
		w := httptest.NewRecorder()
		deps.staticHandler().ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
		}
		if w.Body.Len() != 0 {
			t.Fatalf("HEAD response body length = %d, want 0", w.Body.Len())
		}
	})

	t.Run("POST /join-agent.ps1 rejected", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/join-agent.ps1", nil)
		w := httptest.NewRecorder()
		deps.staticHandler().ServeHTTP(w, req)

		if w.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", w.Code, http.StatusNotFound)
		}
	})
}

func TestStaticHandlerJoinAgentPowerShellRespectsPanelPublicPathAndEscaping(t *testing.T) {
	deps := Dependencies{
		Config: config.Config{
			PublicURL:       "https://panel.example.com/o'reilly",
			PanelPublicPath: "/panel-secret",
		},
	}

	for _, tc := range []struct {
		path string
		code int
	}{
		{"/join-agent.ps1", http.StatusNotFound},
		{"/panel-secret/join-agent.ps1", http.StatusOK},
		{"/panel-api/public/join-agent.ps1", http.StatusOK},
		{"/api/public/join-agent.ps1", http.StatusOK},
	} {
		t.Run(tc.path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			w := httptest.NewRecorder()
			deps.staticHandler().ServeHTTP(w, req)
			if w.Code != tc.code {
				t.Fatalf("status = %d, want %d", w.Code, tc.code)
			}
			if tc.code == http.StatusOK && !strings.Contains(w.Body.String(), "$DefaultMasterUrl = 'https://panel.example.com/o''reilly'") {
				t.Fatalf("single quote was not escaped for PowerShell single-quoted string")
			}
		})
	}
}

func TestBundledAgentDownloadNegotiatesEncoding(t *testing.T) {
	dir := t.TempDir()
	const name = "nre-agent-windows-arm64.exe"
	path := filepath.Join(dir, name)
	raw := strings.Repeat("MZ agent", 100)
	var packed bytes.Buffer
	w := gzip.NewWriter(&packed)
	if _, err := w.Write([]byte(raw)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".gz", packed.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	d := Dependencies{Config: config.Config{PublicAgentAssetsDir: dir}}
	check := func(method, accept, encoding, body string) {
		t.Helper()
		r := httptest.NewRequest(method, "/panel-api/public/agent-assets/"+name, nil)
		r.Header.Set("Accept-Encoding", accept)
		resp := httptest.NewRecorder()
		d.handlePublicAgentAsset(resp, r)
		if resp.Code != 200 || resp.Header().Get("Content-Length") != strconv.Itoa(len(body)) ||
			resp.Header().Get("Content-Encoding") != encoding || resp.Header().Get("Content-Type") != "application/octet-stream" {
			t.Fatalf("%s %q: %d %v", method, accept, resp.Code, resp.Header())
		}
		if body != "override" && resp.Header().Get("Vary") != "Accept-Encoding" {
			t.Fatal("missing Vary")
		}
		if method == http.MethodHead {
			body = ""
		}
		if resp.Body.String() != body {
			t.Fatalf("%s %q: wrong payload", method, accept)
		}
	}
	for _, method := range []string{"GET", "HEAD"} {
		check(method, "", "", raw)
		check(method, "gzip;q=0, *", "", raw)
		check(method, "br, gzip", "gzip", packed.String())
	}
	if err := os.WriteFile(path, []byte("override"), 0600); err != nil {
		t.Fatal(err)
	}
	check("GET", "gzip", "", "override")
}

func TestStaticHandlerFrontendPriorityDiskOverSiblingOverEmbedded(t *testing.T) {
	mockBundle := fstest.MapFS{
		"frontend/index.html":                &fstest.MapFile{Data: []byte("<html><head></head><body>embedded-index</body></html>")},
		"frontend/assets/app-12345678.js":    &fstest.MapFile{Data: []byte("embedded-js")},
		"frontend/assets/app-12345678.js.gz": &fstest.MapFile{Data: []byte("embedded-js-gz")},
		"frontend/.gitkeep":                  &fstest.MapFile{Data: []byte("hidden")},
	}
	restoreBundle := embeddedassets.WithBundleForTest(mockBundle)
	defer restoreBundle()

	origExeDir := staticExecutableDir
	t.Cleanup(func() { staticExecutableDir = origExeDir })

	emptyExeDir := t.TempDir()
	staticExecutableDir = func() string { return emptyExeDir }

	missingDisk := filepath.Join(t.TempDir(), "does-not-exist")
	deps := Dependencies{Config: config.Config{
		FrontendDistDir: missingDisk,
		PanelPublicPath: "/panel",
	}}

	// 1) Embedded fallback serves index (with panel base injection), SPA routes, and gzipped Vite assets.
	rec := httptest.NewRecorder()
	deps.staticHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/panel/services", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "embedded-index") || !strings.Contains(rec.Body.String(), `window.__NRE_PANEL_BASE__="/panel/";`) {
		t.Fatalf("embedded SPA fallback = %d %q", rec.Code, rec.Body.String())
	}

	assetReq := httptest.NewRequest(http.MethodGet, "/assets/app-12345678.js", nil)
	assetReq.Header.Set("Accept-Encoding", "gzip")
	rec = httptest.NewRecorder()
	deps.staticHandler().ServeHTTP(rec, assetReq)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Encoding") != "gzip" || rec.Header().Get("Cache-Control") != "public, max-age=31536000, immutable" || rec.Body.String() != "embedded-js-gz" {
		t.Fatalf("embedded gzip asset = %d headers=%v body=%q", rec.Code, rec.Header(), rec.Body.String())
	}

	// Hidden dotfiles and private db paths must never be served from embedded FS.
	for _, blocked := range []string{"/panel/.gitkeep", "/panel/db", "/panel/panel.db-wal"} {
		rec = httptest.NewRecorder()
		deps.staticHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, blocked, nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("blocked embedded path %s = %d, want 404", blocked, rec.Code)
		}
	}

	// 2) Executable sibling dist overrides embedded fallback.
	siblingDist := filepath.Join(emptyExeDir, "frontend", "dist")
	if err := os.MkdirAll(siblingDist, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(siblingDist, "index.html"), []byte("<html><head></head><body>sibling-index</body></html>"), 0o600); err != nil {
		t.Fatal(err)
	}
	rec = httptest.NewRecorder()
	deps.staticHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/panel/", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "sibling-index") {
		t.Fatalf("sibling dist = %d %q, want sibling-index", rec.Code, rec.Body.String())
	}

	// 3) Configured FrontendDistDir on disk overrides executable sibling and embedded.
	configuredDist := t.TempDir()
	if err := os.WriteFile(filepath.Join(configuredDist, "index.html"), []byte("<html><head></head><body>disk-index</body></html>"), 0o600); err != nil {
		t.Fatal(err)
	}
	deps.Config.FrontendDistDir = configuredDist
	rec = httptest.NewRecorder()
	deps.staticHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/panel/", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "disk-index") {
		t.Fatalf("configured disk dist = %d %q, want disk-index", rec.Code, rec.Body.String())
	}
}

func TestStaticHandlerJoinScriptsFallbackToEmbeddedAndPreferDiskSibling(t *testing.T) {
	mockBundle := fstest.MapFS{
		"scripts/join-agent.ps1": &fstest.MapFile{Data: []byte("$DefaultMasterUrl = '__DEFAULT_MASTER_URL__'\n# embedded-ps1")},
		"scripts/join-agent.sh":  &fstest.MapFile{Data: []byte("MASTER=\"__DEFAULT_MASTER_URL__\"\n# embedded-sh")},
	}
	restoreBundle := embeddedassets.WithBundleForTest(mockBundle)
	defer restoreBundle()

	origExeDir := staticExecutableDir
	origPackaged := staticPackagedScriptDirs
	origRepo := staticRepoScriptPath
	t.Cleanup(func() {
		staticExecutableDir = origExeDir
		staticPackagedScriptDirs = origPackaged
		staticRepoScriptPath = origRepo
	})

	exeDir := t.TempDir()
	staticExecutableDir = func() string { return exeDir }
	staticPackagedScriptDirs = func() []string { return nil }
	staticRepoScriptPath = func(string) (string, bool) { return "", false }

	deps := Dependencies{Config: config.Config{
		PublicURL:       "https://win-panel.example.com",
		FrontendDistDir: filepath.Join(t.TempDir(), "missing-dist"),
	}}

	// Embedded fallback when no disk scripts exist.
	ps1, err := deps.buildJoinAgentPowerShellScript(httptest.NewRequest(http.MethodGet, "/join-agent.ps1", nil))
	if err != nil || !strings.Contains(ps1, "# embedded-ps1") || !strings.Contains(ps1, "'https://win-panel.example.com'") {
		t.Fatalf("embedded ps1 = %q err=%v", ps1, err)
	}
	sh, err := deps.buildJoinAgentScript(httptest.NewRequest(http.MethodGet, "/join-agent.sh", nil))
	if err != nil || !strings.Contains(sh, "# embedded-sh") || !strings.Contains(sh, `"https://win-panel.example.com"`) {
		t.Fatalf("embedded sh = %q err=%v", sh, err)
	}

	// Executable sibling overrides embedded script.
	siblingScripts := filepath.Join(exeDir, "scripts")
	if err := os.MkdirAll(siblingScripts, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(siblingScripts, "join-agent.ps1"), []byte("$DefaultMasterUrl = '__DEFAULT_MASTER_URL__'\n# sibling-ps1"), 0o600); err != nil {
		t.Fatal(err)
	}
	ps1, err = deps.buildJoinAgentPowerShellScript(httptest.NewRequest(http.MethodGet, "/join-agent.ps1", nil))
	if err != nil || !strings.Contains(ps1, "# sibling-ps1") {
		t.Fatalf("sibling ps1 = %q err=%v", ps1, err)
	}
}
