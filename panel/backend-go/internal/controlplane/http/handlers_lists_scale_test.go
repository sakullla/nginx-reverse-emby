package http

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unsafe"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	"gorm.io/gorm"
)

// listScaleRouter is the real router on a seeded SQLite store with an
// administrator session, a session restricted to the first node, and a
// per-request SQL statement counter.
type listScaleRouter struct {
	t          *testing.T
	handler    http.Handler
	store      *storage.GormStore
	admin      string
	restricted string
	agents     int
}

type listScaleCountKey struct{}

type listScaleCount struct {
	mu         sync.Mutex
	statements int
}

func listScaleAgentID(index int) string { return fmt.Sprintf("node-%03d", index) }

// newListScaleRouter seeds agents nodes, one relay listener per node (every
// third one service-managed), agents/2 web services (every other one through
// a relay hop), agents/2 certificates and host/service traffic per node.
func newListScaleRouter(t *testing.T, agents int, trafficEnabled bool) *listScaleRouter {
	t.Helper()
	dataDir := newWritableTestDataDir(t)
	cfg := config.Default()
	cfg.DataDir = dataDir
	cfg.PanelToken = "list-scale-panel-token-123"
	cfg.RegisterToken = "list-scale-register-token-123"
	cfg.EnableLocalAgent = true
	cfg.LocalAgentID = "local"
	cfg.LocalAgentName = "local"
	cfg.TrafficStatsEnabled = trafficEnabled
	store, err := storage.NewConfiguredStore(cfg)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	// NewRouter borrows the injected audit store. Close it after the handler.
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Errorf("close list fixture database: %v", err)
		}
	})
	ctx := context.Background()
	now := time.Now().UTC()
	for i := 0; i < agents; i++ {
		if err := store.SaveAgent(ctx, storage.AgentRow{
			ID: listScaleAgentID(i), Name: fmt.Sprintf("Edge %03d", i), AgentToken: fmt.Sprintf("list-scale-token-%03d", i),
			TagsJSON: `["edge"]`, CapabilitiesJSON: `["http_rules","l4","service_snapshot_v2"]`, Mode: "pull",
			LastSeenAt: now.Format(time.RFC3339),
		}); err != nil {
			t.Fatalf("SaveAgent: %v", err)
		}
		tags := `["hk"]`
		if i%2 == 1 {
			tags = `["jp"]`
		}
		var managed *int
		if i%3 == 2 {
			owner := 1000 + i
			managed = &owner
		}
		if err := store.SaveRelayListeners(ctx, listScaleAgentID(i), []storage.RelayListenerRow{{
			ID: i + 1, AgentID: listScaleAgentID(i), Name: fmt.Sprintf("relay-%03d", i), BindHostsJSON: `["0.0.0.0"]`,
			ListenHost: "0.0.0.0", ListenPort: 20000 + i, PublicHost: fmt.Sprintf("relay-%03d.example", i), PublicPort: 20000 + i,
			Enabled: i%5 != 4, TLSMode: "pin_or_ca", TransportMode: "tls_tcp", ObfsMode: "off", PinSetJSON: `[]`,
			TrustedCACertificateIDs: `[]`, TagsJSON: tags, ManagedByServiceID: managed, Revision: 1,
		}}); err != nil {
			t.Fatalf("SaveRelayListeners: %v", err)
		}
	}
	services := []storage.Service{}
	certs := []storage.ManagedCertificateRow{}
	for i := 0; i < agents/2; i++ {
		host := fmt.Sprintf("svc-%03d.example", i)
		svc := storage.Service{
			ID: i + 1, Name: host, Kind: storage.ServiceKindWeb, EntryAgentID: listScaleAgentID(i), Enabled: true, Revision: 1,
			Entry:    storage.ServiceEntryPoint{FrontendURL: "https://" + host},
			Backends: []storage.ServiceBackend{{URL: "http://10.0.0.1:8096"}},
			Routing:  storage.ServiceRouting{PathMode: storage.ServicePathDirect},
			Tags:     []string{}, CreatedAt: now.Format(time.RFC3339), UpdatedAt: now.Format(time.RFC3339),
		}
		if i%2 == 1 {
			svc.Routing = storage.ServiceRouting{PathMode: storage.ServicePathCustom, RelayLayers: [][]int{{agents - i}}}
		}
		services = append(services, svc)
		certs = append(certs, storage.ManagedCertificateRow{
			ID: i + 1, Domain: host, Enabled: true, Scope: "domain", IssuerMode: "local_http01",
			TargetAgentIDs: fmt.Sprintf(`[%q]`, listScaleAgentID(i)), Status: "active", AgentReports: `{}`, ACMEInfo: `{}`,
			Usage: "https", CertificateType: "acme", TagsJSON: `[]`, Revision: 1,
			NotAfter: now.Add(time.Duration(5+i*7) * 24 * time.Hour).Format(time.RFC3339),
		})
	}
	if err := store.SaveServices(ctx, services); err != nil {
		t.Fatalf("SaveServices: %v", err)
	}
	if err := store.SaveManagedCertificates(ctx, certs); err != nil {
		t.Fatalf("SaveManagedCertificates: %v", err)
	}
	hour := now.Truncate(time.Hour)
	for i := 0; i < agents && trafficEnabled; i++ {
		for _, delta := range []storage.TrafficDelta{
			{AgentID: listScaleAgentID(i), ScopeType: "host_total", BucketStart: hour, RXBytes: uint64(1000 * (i + 1)), TXBytes: 100},
			{AgentID: listScaleAgentID(i), ScopeType: "agent_total", BucketStart: hour, RXBytes: 5, TXBytes: 5},
			{AgentID: listScaleAgentID(i), ScopeType: storage.ServiceTrafficScopeType, ScopeID: strconv.Itoa(i + 1), BucketStart: hour, RXBytes: uint64(10 * (i + 1)), TXBytes: 1},
		} {
			if err := store.IncrementTrafficBuckets(ctx, delta); err != nil {
				t.Fatalf("IncrementTrafficBuckets: %v", err)
			}
		}
	}

	manager := authz.NewManager(store, authz.Options{})
	if err := manager.EnsureDefaults(ctx); err != nil {
		t.Fatalf("EnsureDefaults: %v", err)
	}
	if _, err := manager.CreateUser(ctx, "list-scale-admin", "", "list-scale-correct-horse", []string{authz.RoleAdministrator}); err != nil {
		t.Fatalf("CreateUser admin: %v", err)
	}
	adminLogin, err := manager.Login(ctx, "list-scale-admin", "list-scale-correct-horse")
	if err != nil {
		t.Fatalf("Login admin: %v", err)
	}
	visible, err := manager.CreateResourceGroup(ctx, "list-scale-visible", "")
	if err != nil {
		t.Fatalf("CreateResourceGroup: %v", err)
	}
	hidden, err := manager.CreateResourceGroup(ctx, "list-scale-hidden", "")
	if err != nil {
		t.Fatalf("CreateResourceGroup: %v", err)
	}
	role, err := manager.CreateRole(ctx, "list-scale-reader", "", []string{authz.PermissionResourceRead})
	if err != nil {
		t.Fatalf("CreateRole: %v", err)
	}
	user, err := manager.CreateUser(ctx, "list-scale-scoped", "", "list-scale-correct-horse", []string{role.ID})
	if err != nil {
		t.Fatalf("CreateUser scoped: %v", err)
	}
	bootstrap := authz.BootstrapActor()
	if err := manager.GrantResourceGroup(ctx, bootstrap, "user", user.ID, visible.ID); err != nil {
		t.Fatalf("GrantResourceGroup: %v", err)
	}
	for i := 0; i < agents; i++ {
		group := hidden.ID
		if i == 0 {
			group = visible.ID
		}
		if err := manager.BindResource(ctx, bootstrap, "agent", listScaleAgentID(i), group); err != nil {
			t.Fatalf("BindResource: %v", err)
		}
	}
	scopedLogin, err := manager.Login(ctx, "list-scale-scoped", "list-scale-correct-horse")
	if err != nil {
		t.Fatalf("Login scoped: %v", err)
	}
	if err := installListScaleSQLCounter(store); err != nil {
		t.Fatalf("SQL counter: %v", err)
	}

	handler, err := NewRouter(Dependencies{
		Config:             cfg,
		AccessManager:      manager,
		AuditStore:         store,
		PluginService:      service.NewPluginService(store, filepath.Join(dataDir, "plugins", "packages")),
		MarketplaceService: &service.MarketplaceService{},
	})
	if err != nil {
		t.Fatalf("NewRouter: %v", err)
	}
	if closer, ok := handler.(interface{ Close() error }); ok {
		t.Cleanup(func() { _ = closer.Close() })
	}
	return &listScaleRouter{t: t, handler: handler, store: store, admin: adminLogin.Token, restricted: scopedLogin.Token, agents: agents}
}

// installListScaleSQLCounter counts every GORM statement whose context
// carries a listScaleCount. GormStore keeps its handles unexported, so they
// are read through reflection; production code is unchanged.
func installListScaleSQLCounter(store *storage.GormStore) error {
	value := reflect.ValueOf(store).Elem()
	handles := []*gorm.DB{}
	for _, name := range []string{"db", "writeDB"} {
		field := value.FieldByName(name)
		if !field.IsValid() {
			continue
		}
		db, ok := reflect.NewAt(field.Type(), unsafe.Pointer(field.UnsafeAddr())).Elem().Interface().(*gorm.DB)
		if !ok || db == nil {
			continue
		}
		duplicate := false
		for _, existing := range handles {
			duplicate = duplicate || existing == db
		}
		if !duplicate {
			handles = append(handles, db)
		}
	}
	if len(handles) == 0 {
		return fmt.Errorf("no gorm handles on storage.GormStore")
	}
	hook := func(tx *gorm.DB) {
		if tx == nil || tx.Statement == nil || tx.Statement.Context == nil {
			return
		}
		if count, ok := tx.Statement.Context.Value(listScaleCountKey{}).(*listScaleCount); ok {
			count.mu.Lock()
			count.statements++
			count.mu.Unlock()
		}
	}
	for _, db := range handles {
		callbacks := db.Callback()
		for _, register := range []func() error{
			func() error { return callbacks.Query().After("gorm:query").Register("list_scale:query", hook) },
			func() error { return callbacks.Row().After("gorm:row").Register("list_scale:row", hook) },
			func() error { return callbacks.Raw().After("gorm:raw").Register("list_scale:raw", hook) },
			func() error { return callbacks.Create().After("gorm:create").Register("list_scale:create", hook) },
			func() error { return callbacks.Update().After("gorm:update").Register("list_scale:update", hook) },
			func() error { return callbacks.Delete().After("gorm:delete").Register("list_scale:delete", hook) },
		} {
			if err := register(); err != nil {
				return err
			}
		}
	}
	return nil
}

// get performs one GET with the session and returns the status, the decoded
// body and the number of SQL statements the request issued.
func (r *listScaleRouter) get(path, session string) (int, map[string]any, int) {
	r.t.Helper()
	count := &listScaleCount{}
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req = req.WithContext(context.WithValue(req.Context(), listScaleCountKey{}, count))
	req.Header.Set("X-Panel-Session", session)
	rec := httptest.NewRecorder()
	r.handler.ServeHTTP(rec, req)
	body := map[string]any{}
	if rec.Body.Len() > 0 {
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
	}
	count.mu.Lock()
	defer count.mu.Unlock()
	return rec.Code, body, count.statements
}

// steadyStatements is the smallest statement count of three requests after
// a warm-up (session and snapshot caches filled).
func (r *listScaleRouter) steadyStatements(path, session string) int {
	r.t.Helper()
	if code, body, _ := r.get(path, session); code != http.StatusOK {
		r.t.Fatalf("%s = %d %v", path, code, body)
	}
	best := -1
	for run := 0; run < 3; run++ {
		code, body, statements := r.get(path, session)
		if code != http.StatusOK {
			r.t.Fatalf("%s = %d %v", path, code, body)
		}
		if best < 0 || statements < best {
			best = statements
		}
	}
	return best
}

func (r *listScaleRouter) agentIDs(count int) string {
	ids := make([]string, 0, count)
	for i := 0; i < count; i++ {
		ids = append(ids, listScaleAgentID(i))
	}
	return strings.Join(ids, ",")
}

// The list, options and batch endpoints issue a fixed number of SQL
// statements: the count at 48 nodes/listeners equals the count at 12.
func TestListAndOptionsSQLStatementsDoNotGrowWithScale(t *testing.T) {
	if testing.Short() {
		t.Skip("router scenarios on SQLite run in the full test tier")
	}
	small := newListScaleRouter(t, 12, true)
	large := newListScaleRouter(t, 48, true)
	paths := []func(*listScaleRouter) string{
		func(*listScaleRouter) string {
			return "/panel-api/relay-listeners?page=1&page_size=20&sort=-name&ownership=manual&exclude_ids=1"
		},
		func(*listScaleRouter) string { return "/panel-api/relay-listeners/options?q=relay&tag=hk&page_size=50" },
		func(*listScaleRouter) string { return "/panel-api/relay-listeners/options?ids_only=1" },
		func(*listScaleRouter) string {
			return "/panel-api/certificates?page=1&page_size=20&sort=not_after&expiring_within_days=30"
		},
		func(r *listScaleRouter) string {
			return "/panel-api/traffic-summaries?agent_ids=" + r.agentIDs(r.agents)
		},
		func(*listScaleRouter) string { return "/panel-api/services?page=1&page_size=20" },
		func(*listScaleRouter) string { return "/panel-api/traffic-aggregate?granularity=day" },
		func(*listScaleRouter) string { return "/panel-api/traffic-overview?granularity=day" },
		func(*listScaleRouter) string { return "/panel-api/dashboard/attention" },
	}
	for _, path := range paths {
		smallCount := small.steadyStatements(path(small), small.admin)
		largeCount := large.steadyStatements(path(large), large.admin)
		t.Logf("%-90s statements: 12 nodes=%d 48 nodes=%d", path(small), smallCount, largeCount)
		if largeCount > smallCount {
			t.Errorf("%s: %d statements at 48 nodes vs %d at 12 nodes", path(large), largeCount, smallCount)
		}
	}

	// Applying a limited user's scope must remain bounded as the fleet grows.
	const services = "/panel-api/services?page=1&page_size=20"
	baseline := small.steadyStatements(services, small.restricted)
	if got := large.steadyStatements(services, large.restricted); got > baseline {
		t.Errorf("restricted service list: %d statements at 48 nodes vs %d at 12 nodes", got, baseline)
	}
}
