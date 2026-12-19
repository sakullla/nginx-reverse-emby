//go:build !fast

package http

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	"gorm.io/gorm"
)

// TestScaleBench measures the real router against a large seeded SQLite
// store. It is a measurement harness, not a pass/fail performance gate: it
// only fails when seeding fails or an endpoint does not answer 200.
//
// The default seed takes well over ten minutes, so the test is opt-in: it is
// skipped under -short and also in a normal full-tier run unless
// NRE_SCALE_BENCH=1 or NRE_SCALE_BENCH_OUT is set. Example:
//
//	cd panel/backend-go && NRE_SCALE_BENCH=1 NRE_SCALE_BENCH_OUT=/tmp/scale.json \
//	  go test -count=1 -timeout=3600s -run '^TestScaleBench$' -v ./internal/controlplane/http/
//
// Environment:
//
//	NRE_SCALE_BENCH            set to 1 (or true) to opt in
//	NRE_SCALE_BENCH_AGENTS     agents to seed (default 5000)
//	NRE_SCALE_BENCH_LISTENERS  relay listeners to seed (default 5000)
//	NRE_SCALE_BENCH_SERVICES   services to seed (default 1000)
//	NRE_SCALE_BENCH_RUNS       measured runs per endpoint (default 5, minimum 5)
//	NRE_SCALE_BENCH_OUT        JSON result path (also opts in; logged when unset)
//	NRE_SCALE_BENCH_COMMAND    command line recorded in the JSON (optional)
//	NRE_SCALE_BENCH_REF        source revision recorded in the JSON (optional)
func TestScaleBench(t *testing.T) {
	if testing.Short() {
		t.Skip("scale benchmark runs in the full test tier")
	}
	if !scaleBenchOptedIn() {
		t.Skip("scale benchmark is opt-in: set NRE_SCALE_BENCH=1 or NRE_SCALE_BENCH_OUT")
	}
	seed := scaleBenchSeedSize{
		Agents:    scaleBenchEnvInt(t, "NRE_SCALE_BENCH_AGENTS", 5000, 1),
		Listeners: scaleBenchEnvInt(t, "NRE_SCALE_BENCH_LISTENERS", 5000, 1),
		Services:  scaleBenchEnvInt(t, "NRE_SCALE_BENCH_SERVICES", 1000, 1),
	}
	runs := scaleBenchEnvInt(t, "NRE_SCALE_BENCH_RUNS", 5, 5)

	dataDir := newWritableTestDataDir(t)
	cfg := config.Default()
	cfg.DataDir = dataDir
	cfg.PanelToken = "scale-bench-panel-token-123"
	cfg.RegisterToken = "scale-bench-register-token-123"
	cfg.EnableLocalAgent = true
	cfg.LocalAgentID = "local"
	cfg.LocalAgentName = "local"
	cfg.TrafficStatsEnabled = true

	store, err := storage.NewConfiguredStore(cfg)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	ctx := context.Background()

	seedStarted := time.Now()
	seeded := seedScaleBenchStore(t, ctx, store, seed)
	seedDuration := time.Since(seedStarted)
	t.Logf("seeded %+v in %s", seeded, seedDuration)

	manager := authz.NewManager(store, authz.Options{})
	if err := manager.EnsureDefaults(ctx); err != nil {
		_ = store.Close()
		t.Fatalf("EnsureDefaults: %v", err)
	}
	const adminPassword = "scale-bench-correct-horse-battery"
	if _, err := manager.CreateUser(ctx, "scale-bench-admin", "Scale bench admin", adminPassword, []string{authz.RoleAdministrator}); err != nil {
		_ = store.Close()
		t.Fatalf("CreateUser: %v", err)
	}
	login, err := manager.Login(ctx, "scale-bench-admin", adminPassword)
	if err != nil {
		_ = store.Close()
		t.Fatalf("Login: %v", err)
	}

	counter, err := installScaleBenchSQLCounter(store)
	if err != nil {
		_ = store.Close()
		t.Fatalf("install SQL counter: %v", err)
	}

	// The router owns and closes this store, exactly like the store it opens
	// in production when no services are injected.
	previousOpen := openConfiguredStore
	openConfiguredStore = func(config.Config) (*storage.GormStore, error) { return store, nil }
	t.Cleanup(func() { openConfiguredStore = previousOpen })
	handler, err := NewRouter(Dependencies{
		Config:        cfg,
		AccessManager: manager,
		AuditStore:    store,
		// Plugins and marketplace are injected so that the benchmark does not
		// start the marketplace refresh scheduler (network) in the background.
		PluginService:      service.NewPluginService(store, filepath.Join(dataDir, "plugins", "packages")),
		MarketplaceService: &service.MarketplaceService{},
	})
	if err != nil {
		t.Fatalf("NewRouter: %v", err)
	}
	if closer, ok := handler.(interface{ Close() error }); ok {
		t.Cleanup(func() { _ = closer.Close() })
	}

	targetAgent := scaleBenchAgentID(0)
	endpoints := []string{
		"/panel-api/auth/verify",
		"/panel-api/agents",
		"/panel-api/services?page=1&page_size=20",
		"/panel-api/services",
		"/panel-api/relay-listeners?page=1",
		"/panel-api/agents/" + targetAgent + "/relay-listeners",
		"/panel-api/agents/" + targetAgent + "/traffic-summary",
		"/panel-api/traffic-aggregate?granularity=day",
		"/panel-api/certificates?page=1",
	}

	results := make([]scaleBenchEndpointResult, 0, len(endpoints))
	for _, path := range endpoints {
		result := runScaleBenchEndpoint(t, handler, counter, login.Token, path, runs)
		t.Logf("%-60s p50=%8.1fms p95=%8.1fms sql=%d writes=%d status=%d bytes=%d",
			path, result.P50Ms, result.P95Ms, result.SQLStatements, result.SQLWrites, result.Status, result.ResponseBytes)
		results = append(results, result)
	}

	report := scaleBenchReport{
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Command:     strings.TrimSpace(os.Getenv("NRE_SCALE_BENCH_COMMAND")),
		SourceRef:   strings.TrimSpace(os.Getenv("NRE_SCALE_BENCH_REF")),
		GoVersion:   runtime.Version(),
		GOOS:        runtime.GOOS,
		GOARCH:      runtime.GOARCH,
		NumCPU:      runtime.NumCPU(),
		Database:    "sqlite (router-owned store, temp data dir)",
		Seed:        seeded,
		SeedMs:      float64(seedDuration.Microseconds()) / 1000,
		Runs:        runs,
		Actor:       "administrator session (X-Panel-Session), user scale-bench-admin",
		Notes: []string{
			"Each endpoint gets one warm-up request (first_run) followed by `runs` measured requests on one goroutine.",
			"sql_* fields count GORM callbacks (query/row/raw/create/update/delete) whose context is the request context, taken from the last measured run; background work on detached contexts is reported in sql_statements_all_goroutines.",
			"sql_writes counts create/update/delete callbacks plus raw INSERT/UPDATE/DELETE/REPLACE statements; write_tables lists their tables.",
			"Latency is in-process handler time (httptest), so it excludes network RTT and TLS.",
		},
		Endpoints: results,
	}
	encoded, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		t.Fatalf("encode report: %v", err)
	}
	if out := strings.TrimSpace(os.Getenv("NRE_SCALE_BENCH_OUT")); out != "" {
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			t.Fatalf("create report dir: %v", err)
		}
		if err := os.WriteFile(out, append(encoded, '\n'), 0o644); err != nil {
			t.Fatalf("write report: %v", err)
		}
		t.Logf("wrote %s", out)
	} else {
		t.Logf("scale bench report:\n%s", encoded)
	}
}

type scaleBenchSeedSize struct {
	Agents    int `json:"agents"`
	Listeners int `json:"relay_listeners"`
	Services  int `json:"services"`
}

type scaleBenchSeeded struct {
	Agents          int `json:"agents"`
	OfflineAgents   int `json:"offline_agents"`
	Listeners       int `json:"relay_listeners"`
	Services        int `json:"services"`
	WebServices     int `json:"web_services"`
	PortServices    int `json:"port_services"`
	RelayServices   int `json:"relay_path_services"`
	MultiHop        int `json:"multi_hop_services"`
	Certificates    int `json:"managed_certificates"`
	TrafficDeltas   int `json:"traffic_bucket_increments"`
	TrafficAgents   int `json:"traffic_agents"`
	TrafficServices int `json:"traffic_services"`
}

type scaleBenchFirstRun struct {
	Ms            float64 `json:"ms"`
	SQLStatements int64   `json:"sql_statements"`
	SQLWrites     int64   `json:"sql_writes"`
}

type scaleBenchEndpointResult struct {
	Path                    string             `json:"path"`
	Status                  int                `json:"status"`
	ResponseBytes           int                `json:"response_bytes"`
	Runs                    int                `json:"runs"`
	SamplesMs               []float64          `json:"samples_ms"`
	P50Ms                   float64            `json:"p50_ms"`
	P95Ms                   float64            `json:"p95_ms"`
	MinMs                   float64            `json:"min_ms"`
	MaxMs                   float64            `json:"max_ms"`
	MeanMs                  float64            `json:"mean_ms"`
	SQLStatements           int64              `json:"sql_statements"`
	SQLReads                int64              `json:"sql_reads"`
	SQLWrites               int64              `json:"sql_writes"`
	SQLByKind               map[string]int64   `json:"sql_by_kind"`
	WriteTables             map[string]int64   `json:"write_tables,omitempty"`
	SQLStatementsAllRoutine int64              `json:"sql_statements_all_goroutines"`
	FirstRun                scaleBenchFirstRun `json:"first_run"`
}

type scaleBenchReport struct {
	GeneratedAt string                     `json:"generated_at"`
	Command     string                     `json:"command,omitempty"`
	SourceRef   string                     `json:"source_ref,omitempty"`
	GoVersion   string                     `json:"go_version"`
	GOOS        string                     `json:"goos"`
	GOARCH      string                     `json:"goarch"`
	NumCPU      int                        `json:"num_cpu"`
	Database    string                     `json:"database"`
	Seed        scaleBenchSeeded           `json:"seed"`
	SeedMs      float64                    `json:"seed_ms"`
	Runs        int                        `json:"runs"`
	Actor       string                     `json:"actor"`
	Notes       []string                   `json:"notes"`
	Endpoints   []scaleBenchEndpointResult `json:"endpoints"`
}

// scaleBenchOptedIn reports whether the caller explicitly asked for the scale
// benchmark through NRE_SCALE_BENCH (1/true/yes) or NRE_SCALE_BENCH_OUT.
func scaleBenchOptedIn() bool {
	if strings.TrimSpace(os.Getenv("NRE_SCALE_BENCH_OUT")) != "" {
		return true
	}
	switch strings.ToLower(strings.TrimSpace(os.Getenv("NRE_SCALE_BENCH"))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

func scaleBenchEnvInt(t *testing.T, name string, fallback, minimum int) int {
	t.Helper()
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return fallback
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		t.Fatalf("%s=%q is not an integer", name, raw)
	}
	if value < minimum {
		return minimum
	}
	return value
}

func scaleBenchAgentID(index int) string {
	return fmt.Sprintf("bench-agent-%05d", index)
}

var scaleBenchRegions = []string{"hk", "jp", "us", "sg", "de", "uk", "kr", "tw"}

// seedScaleBenchStore writes a deterministic data set through the storage
// APIs: agents (some offline), relay listeners spread round-robin over the
// agents, web/port services with direct, single-hop and multi-hop relay
// paths, managed certificates for some web hosts and traffic buckets.
func seedScaleBenchStore(t *testing.T, ctx context.Context, store *storage.GormStore, size scaleBenchSeedSize) scaleBenchSeeded {
	t.Helper()
	fail := func(format string, args ...any) {
		t.Helper()
		_ = store.Close()
		t.Fatalf(format, args...)
	}
	seeded := scaleBenchSeeded{}
	now := time.Now().UTC()
	for i := 0; i < size.Agents; i++ {
		lastSeen := now.Add(-time.Duration(i%30) * time.Second)
		if i%10 == 9 {
			lastSeen = now.Add(-6 * time.Hour)
			seeded.OfflineAgents++
		}
		tags := []string{scaleBenchRegions[i%len(scaleBenchRegions)]}
		if i%7 == 0 {
			tags = append(tags, "premium")
		}
		tagsJSON, _ := json.Marshal(tags)
		row := storage.AgentRow{
			ID:               scaleBenchAgentID(i),
			Name:             fmt.Sprintf("edge-%s-%05d", tags[0], i),
			AgentURL:         fmt.Sprintf("https://edge-%05d.bench.example:8443", i),
			AgentToken:       fmt.Sprintf("bench-agent-token-%05d", i),
			Version:          "1.0.0",
			Platform:         "linux-amd64",
			TagsJSON:         string(tagsJSON),
			CapabilitiesJSON: `["http_rules","l4","service_snapshot_v2"]`,
			Mode:             "pull",
			DesiredRevision:  1,
			CurrentRevision:  1,
			LastApplyStatus:  "success",
			LastSeenAt:       lastSeen.Format(time.RFC3339),
			LastSeenIP:       fmt.Sprintf("10.%d.%d.%d", (i>>16)&0xff, (i>>8)&0xff, i&0xff),
		}
		if err := store.SaveAgent(ctx, row); err != nil {
			fail("SaveAgent %d: %v", i, err)
		}
		seeded.Agents++
	}

	listenersByAgent := map[string][]storage.RelayListenerRow{}
	agentOrder := []string{}
	for id := 1; id <= size.Listeners; id++ {
		agentIndex := (id - 1) % size.Agents
		agentID := scaleBenchAgentID(agentIndex)
		if _, ok := listenersByAgent[agentID]; !ok {
			agentOrder = append(agentOrder, agentID)
		}
		slot := len(listenersByAgent[agentID])
		tagsJSON, _ := json.Marshal([]string{scaleBenchRegions[agentIndex%len(scaleBenchRegions)], "relay"})
		listenersByAgent[agentID] = append(listenersByAgent[agentID], storage.RelayListenerRow{
			ID:                      id,
			AgentID:                 agentID,
			Name:                    fmt.Sprintf("relay-%05d", id),
			BindHostsJSON:           `["0.0.0.0"]`,
			ListenHost:              "0.0.0.0",
			ListenPort:              20000 + slot,
			PublicHost:              fmt.Sprintf("relay-%05d.bench.example", id),
			PublicPort:              20000 + slot,
			Enabled:                 id%10 != 0,
			TLSMode:                 "pin_or_ca",
			TransportMode:           "tls_tcp",
			ObfsMode:                "off",
			PinSetJSON:              `[]`,
			TrustedCACertificateIDs: `[]`,
			TagsJSON:                string(tagsJSON),
			Revision:                1,
		})
	}
	for _, agentID := range agentOrder {
		if err := store.SaveRelayListeners(ctx, agentID, listenersByAgent[agentID]); err != nil {
			fail("SaveRelayListeners %s: %v", agentID, err)
		}
		seeded.Listeners += len(listenersByAgent[agentID])
	}

	services := make([]storage.Service, 0, size.Services)
	certificates := []storage.ManagedCertificateRow{}
	for id := 1; id <= size.Services; id++ {
		entryIndex := (id * 7) % size.Agents
		entryAgent := scaleBenchAgentID(entryIndex)
		tags := []string{scaleBenchRegions[id%len(scaleBenchRegions)]}
		if id%5 == 0 {
			tags = append(tags, "media")
		}
		svc := storage.Service{
			ID:           id,
			Name:         fmt.Sprintf("svc-%04d", id),
			EntryAgentID: entryAgent,
			Enabled:      id%17 != 0,
			Tags:         tags,
			Revision:     1,
			Routing:      storage.ServiceRouting{PathMode: storage.ServicePathDirect},
			CreatedAt:    now.Format(time.RFC3339),
			UpdatedAt:    now.Format(time.RFC3339),
		}
		if id%4 == 0 {
			svc.Kind = storage.ServiceKindPort
			svc.Entry = storage.ServiceEntryPoint{Protocol: "tcp", ListenHost: "0.0.0.0", ListenPort: 30000 + id}
			svc.Backends = []storage.ServiceBackend{{Host: fmt.Sprintf("10.20.%d.%d", (id>>8)&0xff, id&0xff), Port: 8000 + id%1000}}
			seeded.PortServices++
		} else {
			host := fmt.Sprintf("svc-%04d.bench.example", id)
			svc.Kind = storage.ServiceKindWeb
			svc.Entry = storage.ServiceEntryPoint{FrontendURL: "https://" + host}
			svc.Backends = []storage.ServiceBackend{{URL: fmt.Sprintf("http://10.30.%d.%d:8096", (id>>8)&0xff, id&0xff)}}
			if id%10 == 1 {
				svc.Backends = append(svc.Backends, storage.ServiceBackend{URL: fmt.Sprintf("http://10.31.%d.%d:8096", (id>>8)&0xff, id&0xff)})
			}
			seeded.WebServices++
			if id%3 == 1 {
				certificates = append(certificates, storage.ManagedCertificateRow{
					ID:              len(certificates) + 1,
					Domain:          host,
					Enabled:         true,
					Scope:           "domain",
					IssuerMode:      "local_http01",
					TargetAgentIDs:  fmt.Sprintf(`[%q]`, entryAgent),
					Status:          "active",
					AgentReports:    `{}`,
					ACMEInfo:        `{}`,
					Usage:           "https",
					CertificateType: "acme",
					TagsJSON:        `[]`,
					Revision:        1,
					NotAfter:        now.Add(time.Duration(10+id%80) * 24 * time.Hour).Format(time.RFC3339),
				})
			}
		}
		if id%3 == 0 && size.Listeners > 0 {
			first := (id*13)%size.Listeners + 1
			svc.Routing = storage.ServiceRouting{PathMode: storage.ServicePathCustom, RelayLayers: [][]int{{first}}}
			if id%9 == 0 && size.Listeners > 1 {
				second := (id*29)%size.Listeners + 1
				if second == first {
					second = first%size.Listeners + 1
				}
				svc.Routing.RelayLayers = append(svc.Routing.RelayLayers, []int{second})
				seeded.MultiHop++
			}
			seeded.RelayServices++
		}
		services = append(services, svc)
	}
	const serviceBatch = 200
	for start := 0; start < len(services); start += serviceBatch {
		end := min(start+serviceBatch, len(services))
		if err := store.SaveServices(ctx, services[start:end]); err != nil {
			fail("SaveServices %d-%d: %v", start, end, err)
		}
	}
	seeded.Services = len(services)
	if len(certificates) > 0 {
		if err := store.SaveManagedCertificates(ctx, certificates); err != nil {
			fail("SaveManagedCertificates: %v", err)
		}
	}
	seeded.Certificates = len(certificates)

	hour := now.Truncate(time.Hour)
	trafficAgents := min(size.Agents, 200)
	for i := 0; i < trafficAgents; i++ {
		for _, scope := range []string{"agent_total", "host_total"} {
			for h := 0; h < 3; h++ {
				if err := store.IncrementTrafficBuckets(ctx, storage.TrafficDelta{
					AgentID: scaleBenchAgentID(i), ScopeType: scope, ScopeID: "",
					BucketStart: hour.Add(-time.Duration(h*9) * time.Hour),
					RXBytes:     uint64(1_000_000 * (i + 1)), TXBytes: uint64(500_000 * (h + 1)),
				}); err != nil {
					fail("IncrementTrafficBuckets agent %d: %v", i, err)
				}
				seeded.TrafficDeltas++
			}
		}
	}
	seeded.TrafficAgents = trafficAgents
	trafficServices := min(len(services), 300)
	for i := 0; i < trafficServices; i++ {
		svc := services[i]
		if err := store.IncrementTrafficBuckets(ctx, storage.TrafficDelta{
			AgentID: svc.EntryAgentID, ScopeType: storage.ServiceTrafficScopeType, ScopeID: strconv.Itoa(svc.ID),
			BucketStart: hour, RXBytes: uint64(2_000_000 * (i + 1)), TXBytes: uint64(300_000 * (i + 1)),
		}); err != nil {
			fail("IncrementTrafficBuckets service %d: %v", svc.ID, err)
		}
		seeded.TrafficDeltas++
	}
	seeded.TrafficServices = trafficServices
	return seeded
}

type scaleBenchScopeKey struct{}

type scaleBenchScope struct {
	mu          sync.Mutex
	total       int64
	reads       int64
	writes      int64
	byKind      map[string]int64
	writeTables map[string]int64
}

func newScaleBenchScope() *scaleBenchScope {
	return &scaleBenchScope{byKind: map[string]int64{}, writeTables: map[string]int64{}}
}

type scaleBenchSQLCounter struct {
	all atomic.Int64
}

// installScaleBenchSQLCounter registers counting callbacks on the store's
// read and write GORM handles. GormStore keeps them unexported, so the test
// reads the fields through reflection; production code is not changed.
func installScaleBenchSQLCounter(store *storage.GormStore) (*scaleBenchSQLCounter, error) {
	counter := &scaleBenchSQLCounter{}
	handles := []*gorm.DB{}
	value := reflect.ValueOf(store).Elem()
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
			if existing == db {
				duplicate = true
			}
		}
		if !duplicate {
			handles = append(handles, db)
		}
	}
	if len(handles) == 0 {
		return nil, fmt.Errorf("no gorm handles found on storage.GormStore")
	}
	for _, db := range handles {
		callbacks := db.Callback()
		if err := callbacks.Query().After("gorm:query").Register("scale_bench:query", counter.hook("query")); err != nil {
			return nil, err
		}
		if err := callbacks.Row().After("gorm:row").Register("scale_bench:row", counter.hook("row")); err != nil {
			return nil, err
		}
		if err := callbacks.Raw().After("gorm:raw").Register("scale_bench:raw", counter.hook("raw")); err != nil {
			return nil, err
		}
		if err := callbacks.Create().After("gorm:create").Register("scale_bench:create", counter.hook("create")); err != nil {
			return nil, err
		}
		if err := callbacks.Update().After("gorm:update").Register("scale_bench:update", counter.hook("update")); err != nil {
			return nil, err
		}
		if err := callbacks.Delete().After("gorm:delete").Register("scale_bench:delete", counter.hook("delete")); err != nil {
			return nil, err
		}
	}
	return counter, nil
}

func (c *scaleBenchSQLCounter) hook(kind string) func(*gorm.DB) {
	return func(tx *gorm.DB) {
		c.all.Add(1)
		if tx == nil || tx.Statement == nil || tx.Statement.Context == nil {
			return
		}
		scope, ok := tx.Statement.Context.Value(scaleBenchScopeKey{}).(*scaleBenchScope)
		if !ok || scope == nil {
			return
		}
		write := kind == "create" || kind == "update" || kind == "delete"
		if kind == "raw" {
			sql := strings.ToUpper(strings.TrimSpace(tx.Statement.SQL.String()))
			for _, prefix := range []string{"INSERT", "UPDATE", "DELETE", "REPLACE"} {
				if strings.HasPrefix(sql, prefix) {
					write = true
				}
			}
		}
		scope.mu.Lock()
		defer scope.mu.Unlock()
		scope.total++
		scope.byKind[kind]++
		if write {
			scope.writes++
			table := tx.Statement.Table
			if table == "" {
				table = "(raw)"
			}
			scope.writeTables[table]++
		} else {
			scope.reads++
		}
	}
}

func runScaleBenchEndpoint(t *testing.T, handler http.Handler, counter *scaleBenchSQLCounter, token, path string, runs int) scaleBenchEndpointResult {
	t.Helper()
	result := scaleBenchEndpointResult{Path: path, Runs: runs}
	do := func() (time.Duration, *scaleBenchScope, int64, *httptest.ResponseRecorder) {
		scope := newScaleBenchScope()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req = req.WithContext(context.WithValue(req.Context(), scaleBenchScopeKey{}, scope))
		req.Header.Set("X-Panel-Session", token)
		rec := httptest.NewRecorder()
		allBefore := counter.all.Load()
		started := time.Now()
		handler.ServeHTTP(rec, req)
		elapsed := time.Since(started)
		return elapsed, scope, counter.all.Load() - allBefore, rec
	}
	elapsed, scope, _, rec := do()
	if rec.Code != http.StatusOK {
		body := rec.Body.String()
		if len(body) > 400 {
			body = body[:400]
		}
		t.Errorf("%s status=%d body=%s", path, rec.Code, body)
	}
	result.FirstRun = scaleBenchFirstRun{Ms: scaleBenchMs(elapsed), SQLStatements: scope.total, SQLWrites: scope.writes}
	samples := make([]float64, 0, runs)
	for i := 0; i < runs; i++ {
		elapsed, scope, all, rec := do()
		samples = append(samples, scaleBenchMs(elapsed))
		result.Status = rec.Code
		result.ResponseBytes = rec.Body.Len()
		if rec.Code != http.StatusOK {
			t.Errorf("%s run %d status=%d", path, i, rec.Code)
		}
		if i == runs-1 {
			result.SQLStatements = scope.total
			result.SQLReads = scope.reads
			result.SQLWrites = scope.writes
			result.SQLByKind = scope.byKind
			if len(scope.writeTables) > 0 {
				result.WriteTables = scope.writeTables
			}
			result.SQLStatementsAllRoutine = all
		}
	}
	result.SamplesMs = append([]float64(nil), samples...)
	sorted := append([]float64(nil), samples...)
	sort.Float64s(sorted)
	result.P50Ms = scaleBenchPercentile(sorted, 50)
	result.P95Ms = scaleBenchPercentile(sorted, 95)
	result.MinMs = sorted[0]
	result.MaxMs = sorted[len(sorted)-1]
	sum := 0.0
	for _, sample := range sorted {
		sum += sample
	}
	result.MeanMs = float64(int64(sum/float64(len(sorted))*1000)) / 1000
	return result
}

func scaleBenchMs(d time.Duration) float64 {
	return float64(d.Microseconds()) / 1000
}

// scaleBenchPercentile uses the nearest-rank method on sorted samples.
func scaleBenchPercentile(sorted []float64, percentile int) float64 {
	if len(sorted) == 0 {
		return 0
	}
	rank := (percentile*len(sorted) + 99) / 100
	if rank < 1 {
		rank = 1
	}
	if rank > len(sorted) {
		rank = len(sorted)
	}
	return sorted[rank-1]
}
