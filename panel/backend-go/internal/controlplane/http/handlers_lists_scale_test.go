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
	ctx := context.Background()
	now := time.Now().UTC()
	fail := func(format string, args ...any) {
		t.Helper()
		_ = store.Close()
		t.Fatalf(format, args...)
	}
	for i := 0; i < agents; i++ {
		if err := store.SaveAgent(ctx, storage.AgentRow{
			ID: listScaleAgentID(i), Name: fmt.Sprintf("Edge %03d", i), AgentToken: fmt.Sprintf("list-scale-token-%03d", i),
			TagsJSON: `["edge"]`, CapabilitiesJSON: `["http_rules","l4","service_snapshot_v2"]`, Mode: "pull",
			LastSeenAt: now.Format(time.RFC3339),
		}); err != nil {
			fail("SaveAgent: %v", err)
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
			fail("SaveRelayListeners: %v", err)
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
		fail("SaveServices: %v", err)
	}
	if err := store.SaveManagedCertificates(ctx, certs); err != nil {
		fail("SaveManagedCertificates: %v", err)
	}
	hour := now.Truncate(time.Hour)
	for i := 0; i < agents && trafficEnabled; i++ {
		for _, delta := range []storage.TrafficDelta{
			{AgentID: listScaleAgentID(i), ScopeType: "host_total", BucketStart: hour, RXBytes: uint64(1000 * (i + 1)), TXBytes: 100},
			{AgentID: listScaleAgentID(i), ScopeType: "agent_total", BucketStart: hour, RXBytes: 5, TXBytes: 5},
			{AgentID: listScaleAgentID(i), ScopeType: storage.ServiceTrafficScopeType, ScopeID: strconv.Itoa(i + 1), BucketStart: hour, RXBytes: uint64(10 * (i + 1)), TXBytes: 1},
		} {
			if err := store.IncrementTrafficBuckets(ctx, delta); err != nil {
				fail("IncrementTrafficBuckets: %v", err)
			}
		}
	}

	manager := authz.NewManager(store, authz.Options{})
	if err := manager.EnsureDefaults(ctx); err != nil {
		fail("EnsureDefaults: %v", err)
	}
	if _, err := manager.CreateUser(ctx, "list-scale-admin", "", "list-scale-correct-horse", []string{authz.RoleAdministrator}); err != nil {
		fail("CreateUser admin: %v", err)
	}
	adminLogin, err := manager.Login(ctx, "list-scale-admin", "list-scale-correct-horse")
	if err != nil {
		fail("Login admin: %v", err)
	}
	visible, err := manager.CreateResourceGroup(ctx, "list-scale-visible", "")
	if err != nil {
		fail("CreateResourceGroup: %v", err)
	}
	hidden, err := manager.CreateResourceGroup(ctx, "list-scale-hidden", "")
	if err != nil {
		fail("CreateResourceGroup: %v", err)
	}
	role, err := manager.CreateRole(ctx, "list-scale-reader", "", []string{authz.PermissionResourceRead})
	if err != nil {
		fail("CreateRole: %v", err)
	}
	user, err := manager.CreateUser(ctx, "list-scale-scoped", "", "list-scale-correct-horse", []string{role.ID})
	if err != nil {
		fail("CreateUser scoped: %v", err)
	}
	bootstrap := authz.BootstrapActor()
	if err := manager.GrantResourceGroup(ctx, bootstrap, "user", user.ID, visible.ID); err != nil {
		fail("GrantResourceGroup: %v", err)
	}
	for i := 0; i < agents; i++ {
		group := hidden.ID
		if i == 0 {
			group = visible.ID
		}
		if err := manager.BindResource(ctx, bootstrap, "agent", listScaleAgentID(i), group); err != nil {
			fail("BindResource: %v", err)
		}
	}
	scopedLogin, err := manager.Login(ctx, "list-scale-scoped", "list-scale-correct-horse")
	if err != nil {
		fail("Login scoped: %v", err)
	}
	if err := installListScaleSQLCounter(store); err != nil {
		fail("SQL counter: %v", err)
	}

	previousOpen := openConfiguredStore
	openConfiguredStore = func(config.Config) (*storage.GormStore, error) { return store, nil }
	t.Cleanup(func() { openConfiguredStore = previousOpen })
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
func (r *listScaleRouter) steadyStatements(path string) int {
	r.t.Helper()
	if code, body, _ := r.get(path, r.admin); code != http.StatusOK {
		r.t.Fatalf("%s = %d %v", path, code, body)
	}
	best := -1
	for run := 0; run < 3; run++ {
		code, body, statements := r.get(path, r.admin)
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

func listScaleIntIDs(body map[string]any, key string) []int {
	out := []int{}
	items, _ := body[key].([]any)
	for _, raw := range items {
		switch item := raw.(type) {
		case map[string]any:
			out = append(out, int(item["id"].(float64)))
		case float64:
			out = append(out, int(item))
		}
	}
	return out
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
		smallCount := small.steadyStatements(path(small))
		largeCount := large.steadyStatements(path(large))
		t.Logf("%-90s statements: 12 nodes=%d 48 nodes=%d", path(small), smallCount, largeCount)
		if largeCount > smallCount {
			t.Errorf("%s: %d statements at 48 nodes vs %d at 12 nodes", path(large), largeCount, smallCount)
		}
	}
}

// The new list parameters, the relay listener options endpoint, the batch
// traffic summaries and per-service traffic, including visibility.
func TestListContractsForRelayCertificatesAndTraffic(t *testing.T) {
	if testing.Short() {
		t.Skip("router scenarios on SQLite run in the full test tier")
	}
	r := newListScaleRouter(t, 12, true)

	t.Run("relay listener list params", func(t *testing.T) {
		code, body, _ := r.get("/panel-api/relay-listeners?page=1&page_size=3&ownership=service_managed&sort=-id", r.admin)
		// Managed listeners are those of nodes 2, 5, 8, 11 (ids 3, 6, 9, 12).
		if code != http.StatusOK || !reflect.DeepEqual(listScaleIntIDs(body, "listeners"), []int{12, 9, 6}) || body["total"] != float64(4) {
			t.Fatalf("managed = %d %v", code, body)
		}
		_, body, _ = r.get("/panel-api/relay-listeners?ownership=manual&exclude_ids=1,2&page_size=100", r.admin)
		if body["total"] != float64(6) {
			t.Fatalf("manual minus excluded = %v", body)
		}
		_, body, _ = r.get("/panel-api/relay-listeners?q=%23id%3D7", r.admin)
		if !reflect.DeepEqual(listScaleIntIDs(body, "listeners"), []int{7}) || body["total"] != float64(1) {
			t.Fatalf("#id search = %v", body)
		}
		_, body, _ = r.get("/panel-api/relay-listeners?sort=name&order=desc&page_size=2", r.admin)
		if !reflect.DeepEqual(listScaleIntIDs(body, "listeners"), []int{12, 11}) {
			t.Fatalf("order=desc = %v", body)
		}
	})

	t.Run("relay listener options", func(t *testing.T) {
		code, body, _ := r.get("/panel-api/relay-listeners/options?q=relay-00&page_size=4", r.admin)
		if code != http.StatusOK || !reflect.DeepEqual(listScaleIntIDs(body, "items"), []int{1, 2, 3, 4}) || body["total"] != float64(10) || body["page_size"] != float64(4) {
			t.Fatalf("options = %d %v", code, body)
		}
		items, _ := body["items"].([]any)
		first := items[0].(map[string]any)
		for field, want := range map[string]any{"id": float64(1), "name": "relay-000", "agent_id": "node-000", "agent_name": "Edge 000", "host": "relay-000.example", "port": float64(20000), "enabled": true, "status": "active"} {
			if first[field] != want {
				t.Fatalf("option %s = %v, want %v (%v)", field, first[field], want, first)
			}
		}
		if tags, _ := first["tags"].([]any); len(tags) != 1 || tags[0] != "hk" {
			t.Fatalf("option tags = %v", first["tags"])
		}
		_, body, _ = r.get("/panel-api/relay-listeners/options?tag=jp&enabled=true&page_size=100", r.admin)
		// jp: odd nodes; disabled: nodes 4 and 9 -> ids 2,4,6,8,12.
		if !reflect.DeepEqual(listScaleIntIDs(body, "items"), []int{2, 4, 6, 8, 12}) {
			t.Fatalf("tag+enabled = %v", body)
		}
		_, body, _ = r.get("/panel-api/relay-listeners/options?tag=jp,hk&agent_id=node-003&exclude_ids=1", r.admin)
		if !reflect.DeepEqual(listScaleIntIDs(body, "items"), []int{4}) {
			t.Fatalf("tag list + agent = %v", body)
		}
		_, body, _ = r.get("/panel-api/relay-listeners/options?ids=5,3,99", r.admin)
		if !reflect.DeepEqual(listScaleIntIDs(body, "items"), []int{3, 5}) {
			t.Fatalf("ids = %v", body)
		}
		_, body, _ = r.get("/panel-api/relay-listeners/options?ids_only=1&tag=hk", r.admin)
		if !reflect.DeepEqual(listScaleIntIDs(body, "ids"), []int{1, 3, 5, 7, 9, 11}) || body["total"] != float64(6) || body["truncated"] != false || body["items"] != nil {
			t.Fatalf("ids_only = %v", body)
		}
		_, body, _ = r.get("/panel-api/relay-listeners/options?page_size=999", r.admin)
		if body["page_size"] != float64(service.MaxRelayListenerOptionsPageSize) {
			t.Fatalf("page_size cap = %v", body["page_size"])
		}
		if code, _, _ := r.get("/panel-api/relay-listeners/options?page=x", r.admin); code != http.StatusBadRequest {
			t.Fatalf("invalid page = %d", code)
		}
		// Visibility: the scoped session only sees node-000's listener.
		for _, path := range []string{"/panel-api/relay-listeners/options", "/panel-api/relay-listeners/options?ids_only=1", "/panel-api/relay-listeners?page=1"} {
			key := "items"
			if strings.Contains(path, "ids_only") {
				key = "ids"
			} else if !strings.Contains(path, "options") {
				key = "listeners"
			}
			code, body, _ := r.get(path, r.restricted)
			if code != http.StatusOK || !reflect.DeepEqual(listScaleIntIDs(body, key), []int{1}) || body["total"] != float64(1) {
				t.Fatalf("restricted %s = %d %v", path, code, body)
			}
		}
	})

	t.Run("certificate list params", func(t *testing.T) {
		// not_after = now + 5 + 7*i days: within 30 days for i = 0..3.
		code, body, _ := r.get("/panel-api/certificates?page=1&expiring_within_days=30&sort=-not_after", r.admin)
		if code != http.StatusOK || !reflect.DeepEqual(listScaleIntIDs(body, "certificates"), []int{4, 3, 2, 1}) || body["total"] != float64(4) {
			t.Fatalf("expiring = %d %v", code, body)
		}
		_, body, _ = r.get("/panel-api/certificates?expiring_within_days=30&page_size=3&page=2", r.admin)
		if !reflect.DeepEqual(listScaleIntIDs(body, "certificates"), []int{4}) || body["total"] != float64(4) {
			t.Fatalf("expiring page 2 = %v", body)
		}
		_, body, _ = r.get("/panel-api/certificates?q=%23id%3D5", r.admin)
		if !reflect.DeepEqual(listScaleIntIDs(body, "certificates"), []int{5}) {
			t.Fatalf("#id search = %v", body)
		}
		_, body, _ = r.get("/panel-api/certificates?sort=domain&order=desc", r.admin)
		if ids := listScaleIntIDs(body, "certificates"); len(ids) == 0 || ids[0] != 6 {
			t.Fatalf("sort only switches to paged mode = %v", body)
		}
	})

	t.Run("traffic summaries match the per-agent summary", func(t *testing.T) {
		ids := r.agentIDs(5) + ",node-000,unknown-node"
		code, body, _ := r.get("/panel-api/traffic-summaries?agent_ids="+ids, r.admin)
		summaries, _ := body["summaries"].(map[string]any)
		if code != http.StatusOK || len(summaries) != 6 {
			t.Fatalf("summaries = %d %v", code, body)
		}
		if failed, _ := body["failed"].(map[string]any); len(failed) != 0 {
			t.Fatalf("failed = %v", failed)
		}
		for i := 0; i < 5; i++ {
			id := listScaleAgentID(i)
			_, single, _ := r.get("/panel-api/agents/"+id+"/traffic-summary", r.admin)
			summary := single["summary"].(map[string]any)
			policy := summary["policy"].(map[string]any)
			entry := summaries[id].(map[string]any)
			want := map[string]any{
				"used_bytes": summary["used_bytes"], "quota_bytes": summary["monthly_quota_bytes"], "remaining_bytes": summary["remaining_bytes"],
				"blocked": summary["blocked"], "direction": policy["direction"], "cycle_start": summary["cycle_start"], "cycle_end": summary["cycle_end"],
			}
			if !reflect.DeepEqual(entry, want) {
				t.Fatalf("%s batch = %v, per-agent = %v", id, entry, want)
			}
		}
		if used := summaries["node-003"].(map[string]any)["used_bytes"]; used != float64(4100) {
			t.Fatalf("node-003 used = %v", used)
		}
		tooMany := []string{}
		for i := 0; i <= service.MaxTrafficSummaryBatch; i++ {
			tooMany = append(tooMany, "n"+strconv.Itoa(i))
		}
		if code, _, _ := r.get("/panel-api/traffic-summaries?agent_ids="+strings.Join(tooMany, ","), r.admin); code != http.StatusBadRequest {
			t.Fatalf("101 ids = %d", code)
		}
		code, body, _ = r.get("/panel-api/traffic-summaries", r.admin)
		if summaries, _ := body["summaries"].(map[string]any); code != http.StatusOK || len(summaries) != 0 {
			t.Fatalf("no ids = %d %v", code, body)
		}
		// Hidden agents are absent for the scoped session, as the per-agent
		// summary refuses them.
		code, body, _ = r.get("/panel-api/traffic-summaries?agent_ids=node-000,node-001,node-002", r.restricted)
		summaries, _ = body["summaries"].(map[string]any)
		if code != http.StatusOK || len(summaries) != 1 || summaries["node-000"] == nil {
			t.Fatalf("restricted summaries = %d %v", code, body)
		}
		if code, _, _ := r.get("/panel-api/agents/node-001/traffic-summary", r.restricted); code != http.StatusForbidden {
			t.Fatalf("restricted per-agent summary of a hidden node = %d", code)
		}
	})

	t.Run("services carry their page traffic", func(t *testing.T) {
		code, body, _ := r.get("/panel-api/services?page=1&page_size=3&sort=id", r.admin)
		items, _ := body["services"].([]any)
		if code != http.StatusOK || len(items) != 3 {
			t.Fatalf("services = %d %v", code, body)
		}
		_, single, _ := r.get("/panel-api/agents/node-002/traffic-summary", r.admin)
		summary := single["summary"].(map[string]any)
		var bucket float64 = -1
		for _, raw := range summary["services"].([]any) {
			if entry := raw.(map[string]any); entry["scope_id"] == "3" {
				bucket = entry["accounted_bytes"].(float64)
			}
		}
		for _, raw := range items {
			item := raw.(map[string]any)
			traffic, _ := item["traffic"].(map[string]any)
			if traffic == nil || traffic["cycle_start"] != summary["cycle_start"] || traffic["cycle_end"] != summary["cycle_end"] {
				t.Fatalf("service %v traffic = %v", item["id"], item["traffic"])
			}
			if item["id"] == float64(3) && traffic["used_bytes"] != bucket {
				t.Fatalf("service 3 traffic %v, summary bucket %v", traffic["used_bytes"], bucket)
			}
			// The view itself is unchanged.
			if item["name"] == nil || item["status"] == nil || item["entry_agent_id"] == nil {
				t.Fatalf("service item lost fields: %v", item)
			}
		}
		if bucket != 31 {
			t.Fatalf("service 3 bucket = %v", bucket)
		}
	})
}

// With traffic statistics disabled the services carry no traffic field and
// the batch endpoint answers like the other traffic endpoints.
func TestServicesOmitTrafficWhenStatsDisabled(t *testing.T) {
	if testing.Short() {
		t.Skip("router scenarios on SQLite run in the full test tier")
	}
	r := newListScaleRouter(t, 4, false)
	code, body, _ := r.get("/panel-api/services?page=1", r.admin)
	items, _ := body["services"].([]any)
	if code != http.StatusOK || len(items) == 0 {
		t.Fatalf("services = %d %v", code, body)
	}
	for _, raw := range items {
		if _, present := raw.(map[string]any)["traffic"]; present {
			t.Fatalf("traffic present with stats disabled: %v", raw)
		}
	}
	if code, _, _ := r.get("/panel-api/traffic-summaries?agent_ids=node-000", r.admin); code != http.StatusNotFound {
		t.Fatalf("traffic-summaries with stats disabled = %d", code)
	}
}
