package http

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/pluginhost"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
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

func newPluginUIRouter(t *testing.T) http.Handler {
	t.Helper()
	cfg := config.Default()
	cfg.PanelToken = "panel-secret"
	d := Dependencies{Config: cfg}
	mux := http.NewServeMux()
	mux.Handle("/panel-api/plugin-ui-routes", d.requirePanelToken(http.HandlerFunc(d.handlePluginUIRoutes)))
	mux.Handle("/panel-api/plugin-resource-groups", d.requirePanelToken(http.HandlerFunc(d.handlePluginResourceGroups)))
	mux.Handle("/panel-api/plugins/", d.requirePanelToken(http.HandlerFunc(d.handlePluginUI)))
	mux.Handle("/panel-api/plugins/{id}/{action}", d.requirePanelToken(http.HandlerFunc(d.handlePluginAction)))
	return mux
}

func TestPluginUIMountRejectsMissingPanelTokenWithoutEchoingSecret(t *testing.T) {
	pluginhost.Register(pluginDeclaration(), http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("plugin must not run without a panel token")
	}))
	t.Cleanup(func() { pluginhost.Unregister("sample-plugin") })

	router := newPluginUIRouter(t)
	req := httptest.NewRequest(http.MethodPost, "/panel-api/plugins/sample-plugin/api/items", strings.NewReader(`{"value":"secret-must-not-echo"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d body=%s, want 401", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "Unauthorized") {
		t.Fatalf("unauthorized body = %s", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "secret-must-not-echo") {
		t.Fatalf("unauthorized response echoed request secret: %s", rec.Body.String())
	}
}

func TestPluginUIMountUnavailableWithoutPlugin(t *testing.T) {
	pluginhost.Unregister("sample-plugin")
	router := newPluginUIRouter(t)

	req := httptest.NewRequest(http.MethodGet, "/panel-api/plugins/sample-plugin/api/items", nil)
	req.Header.Set("X-Panel-Token", "panel-secret")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d body=%s, want 503", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "sample-plugin plugin is unavailable") {
		t.Fatalf("unavailable body = %s", rec.Body.String())
	}
}

func TestPluginUIMountForwardsAuthorizedRequestToPlugin(t *testing.T) {
	var gotPath, gotActor, gotGroup, gotClientActor string
	pluginhost.Register(pluginDeclaration(), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-NRE-Listener-Grant") != "" || r.Header.Get("X-NRE-Listener-ID") != "" || r.Header.Get("X-NRE-Listener-Certificate-Domain") != "" {
			t.Fatal("client listener authority reached guest")
		}
		gotPath = r.URL.Path
		gotActor = r.Header.Get(nreActorHeader)
		gotGroup = r.Header.Get(nreResourceGroupHeader)
		gotClientActor = r.Header.Get("X-Client-Actor")
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"items":[{"id":"example","configured":true}]}`)
	}))
	t.Cleanup(func() { pluginhost.Unregister("sample-plugin") })

	router := newPluginUIRouter(t)
	req := httptest.NewRequest(http.MethodGet, "/panel-api/plugins/sample-plugin/api/items", nil)
	req.Header.Set("X-Panel-Token", "panel-secret")
	req.Header.Set("X-NRE-Listener-Grant", "forged")
	req.Header.Set("X-NRE-Listener-ID", "wrong")
	req.Header.Set("X-NRE-Listener-Certificate-Domain", "forged.example")
	req.Header.Set(nreActorHeader, "attacker/spoof")
	req.Header.Set(nreResourceGroupHeader, "attacker/group")
	req.Header.Set("X-Client-Actor", "kept")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s, want 200", rec.Code, rec.Body.String())
	}
	if gotPath != "/api/items" {
		t.Fatalf("forwarded path = %q, want /api/items", gotPath)
	}
	if gotActor != panelSessionActor {
		t.Fatalf("actor = %q, want session %q", gotActor, panelSessionActor)
	}
	if gotGroup != "resource-group/sample-plugin" {
		t.Fatalf("group = %q, want declared ref", gotGroup)
	}
	if gotClientActor != "kept" {
		t.Fatalf("unrelated header dropped: %q", gotClientActor)
	}

	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode plugin payload: %v", err)
	}
	if _, hasToken := payload["token"]; hasToken {
		t.Fatalf("list payload included token: %s", rec.Body.String())
	}
}

func TestPluginUIMountForwardsSingleSegmentStaticAssetPastActionRouter(t *testing.T) {
	pluginhost.Register(pluginDeclaration(), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/style.css" {
			t.Fatalf("forwarded path = %q, want /style.css", r.URL.Path)
		}
		w.Header().Set("Content-Type", "text/css")
		_, _ = io.WriteString(w, ".plugin { display: block; }")
	}))
	t.Cleanup(func() { pluginhost.Unregister("sample-plugin") })

	router := newPluginUIRouter(t)
	req := httptest.NewRequest(http.MethodGet, "/panel-api/plugins/sample-plugin/style.css", nil)
	req.Header.Set("X-Panel-Token", "panel-secret")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Content-Type"), "text/css") {
		t.Fatalf("static asset status=%d type=%q body=%s", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}
}

type stubPluginUICatalog struct {
	stubPluginAPI
	routes []pluginhost.UIRoute
	assets map[string][]byte
}

func (stub stubPluginUICatalog) DeclaredUIRoutes(context.Context) ([]pluginhost.UIRoute, error) {
	return stub.routes, nil
}

func (stub stubPluginUICatalog) OpenUIAsset(_ context.Context, routeID, suffix string) (string, []byte, error) {
	name, err := service.PluginUIAssetName(suffix)
	if err != nil {
		return "", nil, err
	}
	if routeID != "docker-app" {
		return "", nil, service.ErrPluginNotInstalled
	}
	data, ok := stub.assets[name]
	if !ok {
		return "", nil, service.ErrPluginUIAssetNotFound
	}
	return name, data, nil
}

type stubPluginAPI struct{}

func (stubPluginAPI) List(context.Context) ([]service.PluginSummary, error) {
	return nil, nil
}
func (stubPluginAPI) Detail(context.Context, string) (service.PluginDetail, error) {
	return service.PluginDetail{}, nil
}
func (stubPluginAPI) PackageDetail(context.Context, service.PluginPackageCandidate, string) (service.PluginPackageDetail, error) {
	return service.PluginPackageDetail{}, nil
}
func (stubPluginAPI) InstallMutation(context.Context, service.PluginInstallRequest) (service.PluginSummary, error) {
	return service.PluginSummary{}, nil
}
func (stubPluginAPI) EnableMutation(context.Context, string, string) (service.PluginSummary, error) {
	return service.PluginSummary{}, nil
}
func (stubPluginAPI) DisableMutation(context.Context, string, string) (service.PluginSummary, error) {
	return service.PluginSummary{}, nil
}
func (stubPluginAPI) ConfigureMutation(context.Context, service.PluginConfigureRequest) (service.PluginInstanceDetail, error) {
	return service.PluginInstanceDetail{}, nil
}
func (stubPluginAPI) DeleteInstanceMutation(context.Context, service.PluginDeleteInstanceRequest) error {
	return nil
}
func (stubPluginAPI) UpgradeMutation(context.Context, service.PluginUpgradeRequest) (service.PluginSummary, error) {
	return service.PluginSummary{}, nil
}
func (stubPluginAPI) RollbackMutation(context.Context, service.PluginRollbackRequest) (service.PluginSummary, error) {
	return service.PluginSummary{}, nil
}
func (stubPluginAPI) Uninstall(context.Context, service.PluginUninstallRequest) error {
	return nil
}
func (stubPluginAPI) Operations(context.Context, string) ([]service.PluginOperationDetail, error) {
	return nil, nil
}

func TestPluginUIRoutesIncludeDeclaredAgentPluginCatalog(t *testing.T) {
	pluginhost.Unregister("docker-app")
	cfg := config.Default()
	cfg.PanelToken = "panel-secret"
	d := Dependencies{
		Config: cfg,
		PluginService: stubPluginUICatalog{
			routes: []pluginhost.UIRoute{{ID: "docker-app", Label: "Docker 应用", Group: "基础设施", Href: "/panel-api/plugins/docker-app/"}},
		},
	}
	mux := http.NewServeMux()
	mux.Handle("/panel-api/plugin-ui-routes", d.requirePanelToken(http.HandlerFunc(d.handlePluginUIRoutes)))
	req := httptest.NewRequest(http.MethodGet, "/panel-api/plugin-ui-routes", nil)
	req.Header.Set("X-Panel-Token", "panel-secret")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "/panel-api/plugins/docker-app/") {
		t.Fatalf("declared routes = %s", rec.Body.String())
	}
}

func TestPluginUIServesDeclaredPackageAssetsWithoutLiveMount(t *testing.T) {
	pluginhost.Unregister("docker-app")
	cfg := config.Default()
	cfg.PanelToken = "panel-secret"
	d := Dependencies{
		Config: cfg,
		PluginService: stubPluginUICatalog{
			assets: map[string][]byte{"ui/index.html": []byte("<!doctype html><title>Docker 应用</title>")},
		},
	}
	mux := http.NewServeMux()
	mux.Handle("/panel-api/plugins/", d.requirePanelToken(http.HandlerFunc(d.handlePluginUI)))
	req := httptest.NewRequest(http.MethodGet, "/panel-api/plugins/docker-app/", nil)
	req.Header.Set("X-Panel-Token", "panel-secret")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Docker 应用") {
		t.Fatalf("declared asset status=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Content-Security-Policy") == "" {
		t.Fatal("declared UI asset missing CSP")
	}
}

func TestPluginCatalogFollowsRegistration(t *testing.T) {
	pluginhost.Unregister("sample-plugin")
	router := newPluginUIRouter(t)

	emptyRoutes := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/panel-api/plugin-ui-routes", nil)
	req.Header.Set("X-Panel-Token", "panel-secret")
	router.ServeHTTP(emptyRoutes, req)
	if emptyRoutes.Code != http.StatusOK || strings.Contains(emptyRoutes.Body.String(), "sample-plugin") {
		t.Fatalf("undeclared routes = %s", emptyRoutes.Body.String())
	}

	pluginhost.Register(pluginDeclaration(), http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(func() { pluginhost.Unregister("sample-plugin") })

	listed := httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/panel-api/plugin-ui-routes", nil)
	req.Header.Set("X-Panel-Token", "panel-secret")
	router.ServeHTTP(listed, req)
	if listed.Code != http.StatusOK || !strings.Contains(listed.Body.String(), "/panel-api/plugins/sample-plugin/") {
		t.Fatalf("routes = %s", listed.Body.String())
	}

	groups := httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/panel-api/plugin-resource-groups", nil)
	req.Header.Set("X-Panel-Token", "panel-secret")
	router.ServeHTTP(groups, req)
	if groups.Code != http.StatusOK || !strings.Contains(groups.Body.String(), "resource-group/sample-plugin") {
		t.Fatalf("groups = %s", groups.Body.String())
	}
}

func TestPluginUIPageWithoutTokenRedirectsToLogin(t *testing.T) {
	pluginhost.Register(pluginDeclaration(), http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("plugin must not run without a panel token")
	}))
	t.Cleanup(func() { pluginhost.Unregister("sample-plugin") })

	router := newPluginUIRouter(t)
	req := httptest.NewRequest(http.MethodGet, "/panel-api/plugins/sample-plugin/", nil)
	req.Header.Set("Accept", "text/html")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusFound {
		t.Fatalf("status = %d body=%s, want 302", rec.Code, rec.Body.String())
	}
	location := rec.Header().Get("Location")
	if !strings.Contains(location, "/login?return=") || !strings.Contains(location, "plugins") {
		t.Fatalf("location = %q", location)
	}
}

func TestPluginUIMountAcceptsPanelTokenCookie(t *testing.T) {
	pluginhost.Register(pluginDeclaration(), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("plugin-page"))
	}))
	t.Cleanup(func() { pluginhost.Unregister("sample-plugin") })

	router := newPluginUIRouter(t)
	req := httptest.NewRequest(http.MethodGet, "/panel-api/plugins/sample-plugin/", nil)
	req.AddCookie(&http.Cookie{Name: panelTokenCookie, Value: "panel-secret"})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "plugin-page") {
		t.Fatalf("cookie auth status=%d body=%s", rec.Code, rec.Body.String())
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

type migratedIPCatalog struct{ stubPluginUICatalog }

func (migratedIPCatalog) IntegratedWAFUI(context.Context) (bool, error) { return true, nil }

func TestMigratedIPUIBookmarksKeepOnlyTheSelectedNode(t *testing.T) {
	d := Dependencies{PluginService: migratedIPCatalog{stubPluginUICatalog{routes: []pluginhost.UIRoute{
		{ID: "waf", PluginID: "waf", Href: pluginhost.UIHref("waf")},
		{ID: "ip-policy", PluginID: "ip-policy", Href: pluginhost.UIHref("ip-policy")},
	}}}}
	rec := httptest.NewRecorder()
	d.handlePluginUIRoutes(rec, httptest.NewRequest(http.MethodGet, "/panel-api/plugin-ui-routes", nil))
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "ip-policy") || !strings.Contains(rec.Body.String(), "waf") {
		t.Fatal("menu", rec.Body.String())
	}
	for _, path := range []string{"/panel-api/plugins/ip-policy", "/panel-api/plugins/ip-policy/", "/api/plugins/ip-policy/index.html"} {
		r := httptest.NewRequest(http.MethodGet, path+"?agent_id=node-a&token=discard&view=other", nil)
		rec = httptest.NewRecorder()
		d.handlePluginUI(rec, r)
		if rec.Code != http.StatusTemporaryRedirect || rec.Header().Get("Location") != pluginhost.UIHref("waf")+"?agent_id=node-a&view=ip" {
			t.Fatal(rec.Code, rec.Header())
		}
	}
	rec = httptest.NewRecorder()
	d.handlePluginUI(rec, httptest.NewRequest(http.MethodPost, "/panel-api/plugins/ip-policy/api/config", nil))
	if rec.Code != http.StatusGone || rec.Header().Get("Location") != "" {
		t.Fatal("redirected a write", rec.Code)
	}
}

type testWAFEntryAPI struct {
	t     *testing.T
	err   error
	calls int
}

func (a *testWAFEntryAPI) WAFEntryOptions(ctx context.Context, actor authz.Actor, instance, generation, node, after string) (service.WAFEntryOptions, error) {
	a.calls++
	if actor.ID != "viewer" || actor.Bootstrap || instance != "active-instance" || generation != "current" || node != "edge" || after != "tcp-rule/17" {
		a.t.Fatalf("unexpected options authority or query: %v %q %q %q %q", actor, instance, generation, node, after)
	}
	return service.WAFEntryOptions{Ready: true, Entries: []service.WAFEntryOption{{Label: "authorized endpoint"}}}, a.err
}

func TestWAFEntryProjectionUsesRequestActorAndLiveRouteOnly(t *testing.T) {
	for _, tc := range []struct {
		name      string
		anonymous bool
		err       error
		status    int
	}{
		{"anonymous", true, nil, http.StatusUnauthorized},
		{"expired", false, authz.ErrUnauthorized, http.StatusUnauthorized},
		{"restricted", false, authz.ErrForbidden, http.StatusForbidden},
		{"bad cursor", false, service.ErrInvalidArgument, http.StatusBadRequest},
		{"stale instance", false, storage.ErrPluginConflict, http.StatusConflict},
		{"authorized", false, nil, http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			api := &testWAFEntryAPI{t: t, err: tc.err}
			r := httptest.NewRequest(http.MethodGet, "/panel-api/plugins/waf/api/ip/state?section=entries&projection=targets&node_id=edge&after=tcp-rule%2F17&instance=other&generation=expired", nil)
			r.Header.Set(nreActorHeader, "forged")
			r.Header.Set(nreCanWriteHeader, "true")
			if !tc.anonymous {
				r = r.WithContext(context.WithValue(r.Context(), actorContextKey{}, authz.Actor{ID: "viewer"}))
			}
			w := httptest.NewRecorder()
			if prepareWAFEntryRead(w, r, "active-instance", "current", api) {
				t.Fatal("an options request should not reach the unscoped RPC")
			}
			if w.Code != tc.status || w.Header().Get("Cache-Control") != "no-store" || !json.Valid(w.Body.Bytes()) || (api.calls == 0) != tc.anonymous || api.calls > 1 {
				t.Fatalf("status %d, headers %v, calls %d, body %q", w.Code, w.Header(), api.calls, w.Body.String())
			}
			if strings.Contains(w.Body.String(), "authorized endpoint") != (tc.status == http.StatusOK) {
				t.Fatalf("unexpected response data %q", w.Body.String())
			}
		})
	}
}

func (a *testWAFEntryAPI) AuthorizeWAFEntryRead(ctx context.Context, actor authz.Actor, instance, generation string, entry pluginsdk.PolicyEntryTarget) error {
	a.calls++
	want := pluginsdk.PolicyEntryTarget{NodeID: "edge", Kind: "tcp-rule", ID: "17", Token: "entry-token-000000000017"}
	if actor.ID != "viewer" || actor.Bootstrap || instance != "active-instance" || generation != "current" || entry != want {
		a.t.Fatalf("unexpected detail authority or query: %v %q %q %+v", actor, instance, generation, entry)
	}
	return a.err
}

func TestWAFEntryDetailRechecksScopeAndOmitsUnfilteredOverlays(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		for _, denied := range []bool{false, true} {
			api := &testWAFEntryAPI{t: t}
			if denied {
				api.err = authz.ErrForbidden
			}
			r := httptest.NewRequest(method, "/panel-api/plugins/waf/api/ip/state?section=entry&node_id=edge&entry_kind=tcp-rule&entry_id=17&entry_token=entry-token-000000000017", nil)
			r = r.WithContext(context.WithValue(r.Context(), actorContextKey{}, authz.Actor{ID: "viewer"}))
			w := httptest.NewRecorder()
			if prepareWAFEntryRead(w, r, "active-instance", "current", api) == denied || api.calls != 1 ||
				w.Header().Get("Cache-Control") != "no-store" || denied && w.Code != http.StatusForbidden {
				t.Fatalf("%s denied=%v calls=%d status=%d", method, denied, api.calls, w.Code)
			}
		}
	}
	for _, section := range []string{"", "events", "datasets"} {
		api := &testWAFEntryAPI{t: t}
		r := httptest.NewRequest(http.MethodGet, "/panel-api/plugins/waf/api/ip/state?section="+section+"&node_id=edge&entry_token=old&include_entries=true", nil)
		r = r.WithContext(context.WithValue(r.Context(), actorContextKey{}, authz.Actor{ID: "viewer"}))
		if !prepareWAFEntryRead(httptest.NewRecorder(), r, "active-instance", "current", api) ||
			r.URL.Query().Get("include_entries") != "false" || r.URL.Query().Has("entry_token") || r.URL.Query().Get("node_id") != "edge" {
			t.Fatalf("unscoped aggregate: %s", r.URL.RawQuery)
		}
	}
}
