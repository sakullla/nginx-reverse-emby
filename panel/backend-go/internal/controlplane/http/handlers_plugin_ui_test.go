package http

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/pluginhost"
)

func pluginDeclaration() pluginhost.Declaration {
	return pluginhost.Declaration{
		PluginID:        "sample-plugin",
		ExtensionPoints: []string{"ui.route", "resource.group"},
		UIRouteID:       "sample-plugin",
		ResourceGroupID: "sample-plugin",
		Metadata: map[string]string{
			"ui.nav.group":               "基础设施",
			"ui.nav.label":               "示例页面",
			"resource.group.ref":         "resource-group/sample-plugin",
			"resource.group.label":       "示例资源",
			"resource.group.description": "插件声明的示例资源组",
		},
	}
}

func TestPluginUIMountProjectsRealCanWriteAndStripsForgedHeader(t *testing.T) {
	ctx := t.Context()
	store, err := newHTTPTestSQLiteStore(t, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	access := authz.NewManager(store, authz.Options{})
	if err := access.EnsureDefaults(ctx); err != nil {
		t.Fatal(err)
	}
	readRole, err := access.CreateRole(ctx, "plugin-viewer", "", []string{authz.PermissionResourceRead})
	if err != nil {
		t.Fatal(err)
	}
	readUser, err := access.CreateUser(ctx, "viewer", "", "viewer-pass-1234", []string{readRole.ID})
	if err != nil {
		t.Fatal(err)
	}
	readLogin, err := access.Login(ctx, readUser.Username, "viewer-pass-1234")
	if err != nil {
		t.Fatal(err)
	}
	readSession := readLogin.Token
	adminRole, err := access.CreateRole(ctx, "plugin-admin", "", []string{authz.PermissionResourceRead, authz.PermissionSystemAdmin})
	if err != nil {
		t.Fatal(err)
	}
	adminUser, err := access.CreateUser(ctx, "operator", "", "operator-pass-1234", []string{adminRole.ID})
	if err != nil {
		t.Fatal(err)
	}
	adminLogin, err := access.Login(ctx, adminUser.Username, "operator-pass-1234")
	if err != nil {
		t.Fatal(err)
	}
	adminSession := adminLogin.Token

	var gotActor, gotCanWrite string
	pluginhost.Register(pluginDeclaration(), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotActor = r.Header.Get(nreActorHeader)
		gotCanWrite = r.Header.Get(nreCanWriteHeader)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(func() { pluginhost.Unregister("sample-plugin") })

	cfg := config.Default()
	cfg.PanelToken = "panel-secret"
	d := Dependencies{Config: cfg, AccessManager: access}
	mux := http.NewServeMux()
	mux.Handle("/panel-api/plugins/", d.requirePanelToken(http.HandlerFunc(d.handlePluginUI)))

	// 1. Read-only RBAC user forging X-NRE-Can-Write: true -> stripped to false
	req := httptest.NewRequest(http.MethodGet, "/panel-api/plugins/sample-plugin/api/items", nil)
	req.Header.Set("X-Panel-Session", readSession)
	req.Header.Set(nreCanWriteHeader, "true")
	req.Header.Set(nreActorHeader, "panel/admin")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("viewer GET status=%d body=%s", rec.Code, rec.Body.String())
	}
	if gotCanWrite != "false" {
		t.Fatalf("viewer X-NRE-Can-Write = %q, want false", gotCanWrite)
	}
	if gotActor != "panel/viewer" {
		t.Fatalf("viewer X-NRE-Actor = %q, want panel/viewer", gotActor)
	}

	// 2. System admin RBAC user -> X-NRE-Can-Write: true
	req = httptest.NewRequest(http.MethodGet, "/panel-api/plugins/sample-plugin/api/items", nil)
	req.Header.Set("X-Panel-Session", adminSession)
	req.Header.Set(nreCanWriteHeader, "false")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin GET status=%d body=%s", rec.Code, rec.Body.String())
	}
	if gotCanWrite != "true" {
		t.Fatalf("admin X-NRE-Can-Write = %q, want true", gotCanWrite)
	}
	if gotActor != "panel/operator" {
		t.Fatalf("admin X-NRE-Actor = %q, want panel/operator", gotActor)
	}

	// 3. Bootstrap panel token -> X-NRE-Can-Write: true, panel/admin
	req = httptest.NewRequest(http.MethodGet, "/panel-api/plugins/sample-plugin/api/items", nil)
	req.Header.Set("X-Panel-Token", "panel-secret")
	req.Header.Set(nreCanWriteHeader, "false")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("bootstrap GET status=%d body=%s", rec.Code, rec.Body.String())
	}
	if gotCanWrite != "true" || gotActor != panelSessionActor {
		t.Fatalf("bootstrap headers = actor:%q canWrite:%q", gotActor, gotCanWrite)
	}
}
