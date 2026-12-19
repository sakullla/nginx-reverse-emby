//go:build integration

package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// TestIntegrationMySQLBootstrapAndStoreSmoke runs the full schema bootstrap on
// MySQL twice (a fresh install and a restart) and a basic store smoke test.
//
//	NRE_TEST_MYSQL_DSN=user:pass@tcp(host:3306)/db?parseTime=true&charset=utf8mb4
//
// The test works in a throwaway database created with the server-default
// collation (utf8mb4_0900_ai_ci on MySQL 8.4), as an operator would create it,
// and is skipped when the DSN is unset.
func TestIntegrationMySQLBootstrapAndStoreSmoke(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("NRE_TEST_MYSQL_DSN"))
	if dsn == "" {
		t.Skip("set NRE_TEST_MYSQL_DSN to run the MySQL bootstrap and store checks")
	}
	config := StoreConfig{Driver: "mysql", DSN: mysqlIntegrationDatabaseDSN(t, dsn, ""), DataRoot: t.TempDir(), LocalAgentID: "local", TrafficStatsEnabled: true}
	first, err := NewStore(config)
	if err != nil {
		t.Fatalf("first bootstrap: %v", err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	store, err := NewStore(config)
	if err != nil {
		t.Fatalf("second bootstrap: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()

	t.Run("database uses the server default collation", func(t *testing.T) {
		var collation struct{ Database, Server string }
		if err := store.db.WithContext(ctx).Raw("SELECT @@collation_database AS `database`, @@collation_server AS `server`").Scan(&collation).Error; err != nil {
			t.Fatal(err)
		}
		if collation.Database != collation.Server || strings.Contains(collation.Database, "bin") {
			t.Fatalf("database collation %q, server default %q: the check needs the non-binary server default", collation.Database, collation.Server)
		}
		t.Logf("database collation %s", collation.Database)
	})

	t.Run("tables use the binary collation", func(t *testing.T) {
		var other []string
		if err := store.db.WithContext(ctx).Raw("SELECT CONCAT(table_name, '.', column_name, ' ', collation_name) FROM information_schema.columns WHERE table_schema = DATABASE() AND collation_name IS NOT NULL AND collation_name <> ? ORDER BY 1", mysqlBinaryCollation).Scan(&other).Error; err != nil {
			t.Fatal(err)
		}
		if len(other) != 0 {
			t.Fatalf("columns without %s:\n%s", mysqlBinaryCollation, strings.Join(other, "\n"))
		}
	})

	t.Run("column types", func(t *testing.T) {
		for _, want := range []struct{ table, column, columnType, defaultValue, extra string }{
			{"services", "entry", "longtext", `_utf8mb4\'{}\'`, "DEFAULT_GENERATED"},
			{"services", "backends", "longtext", `_utf8mb4\'[]\'`, "DEFAULT_GENERATED"},
			{"services", "options", "longtext", `_utf8mb4\'{}\'`, "DEFAULT_GENERATED"},
			{"services", "state", "longtext", `_utf8mb4\'{}\'`, "DEFAULT_GENERATED"},
			{"services", "service_agent_id", "varchar(191)", "", ""},
			{"agents", "ddns_config", "longtext", `_utf8mb4\'\'`, "DEFAULT_GENERATED"},
			{"agent_revision_attempts", "lease_id", "varchar(191)", "<null>", ""},
			{"idempotency_records", "key", "varchar(256)", "<null>", ""},
			{"local_agent_state", "id", "bigint", "<null>", ""},
			{"plugin_policy_entry_mode_rows", "overlay_json", "text", `_utf8mb4\'\'`, "DEFAULT_GENERATED"},
			{"pki_enrollment_replays", "expires_at", "datetime(3)", "CURRENT_TIMESTAMP(3)", "DEFAULT_GENERATED"},
		} {
			var got struct {
				ColumnType    string
				ColumnDefault string
				Extra         string
			}
			if err := store.db.WithContext(ctx).Raw(
				"SELECT column_type AS column_type, COALESCE(column_default, '<null>') AS column_default, extra AS extra FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = ? AND column_name = ?",
				want.table, want.column,
			).Scan(&got).Error; err != nil {
				t.Fatal(err)
			}
			if got.ColumnType != want.columnType || got.ColumnDefault != want.defaultValue || got.Extra != want.extra {
				t.Errorf("%s.%s = %q default %q extra %q, want %q default %q extra %q", want.table, want.column, got.ColumnType, got.ColumnDefault, got.Extra, want.columnType, want.defaultValue, want.extra)
			}
		}
	})

	t.Run("bootstrap converts tables from a non-binary collation", func(t *testing.T) {
		// A database created before the binary collation, with the server
		// default, has case- and space-insensitive keys.
		for _, table := range []string{"resource_binding_rows", "services", "agents", "idempotency_records"} {
			if err := store.db.WithContext(ctx).Exec("ALTER TABLE " + table + " CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci").Error; err != nil {
				t.Fatal(err)
			}
		}
		if err := BootstrapSchema(ctx, store.db, SchemaOptionsForDriver("mysql", true)); err != nil {
			t.Fatalf("bootstrap over a non-binary table: %v", err)
		}
		for _, column := range []struct{ table, name string }{
			{"resource_binding_rows", "resource_kind"}, {"resource_binding_rows", "resource_id"},
			{"services", "entry"}, {"agents", "id"}, {"idempotency_records", "key"},
		} {
			var got struct{ CollationName, ColumnType, ColumnDefault string }
			if err := store.db.WithContext(ctx).Raw("SELECT collation_name AS collation_name, column_type AS column_type, COALESCE(column_default, '<null>') AS column_default FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = ? AND column_name = ?", column.table, column.name).Scan(&got).Error; err != nil {
				t.Fatal(err)
			}
			if got.CollationName != mysqlBinaryCollation {
				t.Fatalf("%s.%s collation = %q after bootstrap, want %s", column.table, column.name, got.CollationName, mysqlBinaryCollation)
			}
			t.Logf("%s.%s %s default %s", column.table, column.name, got.ColumnType, got.ColumnDefault)
		}
	})

	t.Run("restart bootstrap issues no DDL", func(t *testing.T) {
		recorder := &mysqlStatementRecorder{}
		db, err := gorm.Open(newMySQLDialector(config.DSN), &gorm.Config{Logger: recorder})
		if err != nil {
			t.Fatal(err)
		}
		sqlDB, err := db.DB()
		if err != nil {
			t.Fatal(err)
		}
		defer sqlDB.Close()
		options := SchemaOptionsForDriver("mysql", true)
		if err := BootstrapSchema(ctx, db, options); err != nil {
			t.Fatalf("third bootstrap: %v", err)
		}
		if ddl := recorder.ddl(); len(ddl) != 0 {
			t.Fatalf("a bootstrap of the current schema changed it:\n%s", strings.Join(ddl, "\n"))
		}
	})

	t.Run("bootstrap widens stock gorm varchar columns", func(t *testing.T) {
		// Before the MySQL adapter, gorm created defaulted strings such as the
		// service JSON columns as varchar(191) with a literal default.
		if err := store.db.WithContext(ctx).Exec("ALTER TABLE services MODIFY COLUMN entry varchar(191) NOT NULL DEFAULT '{}'").Error; err != nil {
			t.Fatal(err)
		}
		if err := BootstrapSchema(ctx, store.db, SchemaOptionsForDriver("mysql", true)); err != nil {
			t.Fatalf("bootstrap over a varchar column: %v", err)
		}
		var columnType string
		if err := store.db.WithContext(ctx).Raw("SELECT column_type FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = 'services' AND column_name = 'entry'").Scan(&columnType).Error; err != nil {
			t.Fatal(err)
		}
		if columnType != "longtext" {
			t.Fatalf("services.entry = %q after bootstrap, want longtext", columnType)
		}
	})

	longText := func(prefix string, size int) string {
		return prefix + strings.Repeat("x", size)
	}

	t.Run("agent", func(t *testing.T) {
		ddns := fmt.Sprintf(`{"enabled":true,"provider":"cloudflare","zone":"example.com","records":[%s]}`, strings.TrimSuffix(strings.Repeat(`{"name":"edge.example.com","type":"A","ttl":120},`, 12), ","))
		row := AgentRow{
			ID: "edge-mysql", Name: "Edge MySQL", AgentToken: "edge-mysql-token", AgentURL: "https://edge.example.com:8443",
			TagsJSON: `["edge","mysql"]`, CapabilitiesJSON: `["http","l4","relay"]`, DdnsConfigJSON: ddns,
			LastApplyMessage: longText("apply ", 400), DesiredRevision: 4,
		}
		if len(ddns) <= 191 {
			t.Fatalf("fixture ddns config is only %d bytes", len(ddns))
		}
		if err := store.SaveAgent(ctx, row); err != nil {
			t.Fatal(err)
		}
		got, found, err := store.GetAgent(ctx, "edge-mysql")
		if err != nil || !found {
			t.Fatalf("GetAgent found=%v err=%v", found, err)
		}
		if got.DdnsConfigJSON != ddns || got.LastApplyMessage != row.LastApplyMessage || got.Name != row.Name || got.DesiredRevision != 4 {
			t.Fatalf("agent round trip = %+v", got)
		}
	})

	t.Run("service", func(t *testing.T) {
		backends := make([]ServiceBackend, 0, 12)
		for index := 0; index < 12; index++ {
			backends = append(backends, ServiceBackend{URL: fmt.Sprintf("http://10.0.%d.%d:8096/emby/library/stream", index, index+10)})
		}
		headers := make([]HTTPHeader, 0, 8)
		for index := 0; index < 8; index++ {
			headers = append(headers, HTTPHeader{Name: fmt.Sprintf("X-Forwarded-Custom-%d", index), Value: longText("value-", 40)})
		}
		accessLog := true
		service := Service{
			ID: 4101, Kind: ServiceKindWeb, Name: "Media over MySQL", EntryAgentID: "edge-mysql", ServiceAgentID: "local", Enabled: true,
			Tags:     []string{"media", "mysql", longText("tag-", 200)},
			Entry:    ServiceEntryPoint{FrontendURL: "https://media.example.com/" + longText("path", 220), RedirectHTTPToHTTPS: true, RedirectHTTPStatus: 308},
			Backends: backends,
			Routing:  ServiceRouting{PathMode: ServicePathDirect},
			Options: ServiceOptions{
				CustomHeaders: headers, PassProxyHeaders: true, UserAgent: longText("agent-", 200),
				TrustedProxyRanges: []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "fd00::/8"},
				LegacyUnmapped:     map[string]json.RawMessage{"note": json.RawMessage(`"` + longText("legacy-", 300) + `"`)},
			},
			AccessLogEnabled: &accessLog,
			EntryToken:       "token-4101",
			Revision:         2,
			State: ServiceState{
				PathSummary: "edge-mysql → local",
				LastError:   longText("probe failed: ", 400),
				Probes:      []ServiceProbe{{AgentID: "edge-mysql", Target: backends[0].URL, Mode: "http", Status: "reachable", Error: longText("e", 250)}},
			},
			CreatedAt: "2026-12-19T00:00:00Z", UpdatedAt: "2026-12-19T00:00:01Z",
		}
		row, err := EncodeServiceRow(service)
		if err != nil {
			t.Fatal(err)
		}
		for name, value := range map[string]string{"tags": row.TagsJSON, "entry": row.EntryJSON, "backends": row.BackendsJSON, "options": row.OptionsJSON, "state": row.StateJSON} {
			if len(value) <= 191 {
				t.Fatalf("fixture %s JSON is only %d bytes", name, len(value))
			}
		}
		if err := store.SaveService(ctx, service); err != nil {
			t.Fatal(err)
		}
		got, found, err := store.GetService(ctx, service.ID)
		if err != nil || !found {
			t.Fatalf("GetService found=%v err=%v", found, err)
		}
		if !reflect.DeepEqual(got, service) {
			t.Fatalf("service round trip\n got %+v\nwant %+v", got, service)
		}
		forAgent, err := store.ListServicesForAgent(ctx, "edge-mysql")
		if err != nil || len(forAgent) != 1 || forAgent[0].ID != service.ID {
			t.Fatalf("ListServicesForAgent = %+v err=%v", forAgent, err)
		}
	})

	t.Run("relay listener", func(t *testing.T) {
		pins := `["` + strings.Repeat("sha256/AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=", 6) + `"]`
		if err := store.SaveRelayListeners(ctx, "edge-mysql", []RelayListenerRow{{
			ID: 4201, AgentID: "edge-mysql", Name: "relay-mysql", BindHostsJSON: `["0.0.0.0","::"]`, ListenPort: 7443,
			PublicHost: "relay.example.com", PublicPort: 7443, Enabled: true, TLSMode: "pin_only", PinSetJSON: pins, Revision: 1,
		}}); err != nil {
			t.Fatal(err)
		}
		rows, err := store.ListRelayListeners(ctx, "edge-mysql")
		if err != nil || len(rows) != 1 {
			t.Fatalf("ListRelayListeners = %+v err=%v", rows, err)
		}
		if rows[0].ID != 4201 || rows[0].PinSetJSON != pins || rows[0].PublicHost != "relay.example.com" || rows[0].TransportMode != "tls_tcp" {
			t.Fatalf("relay listener round trip = %+v", rows[0])
		}
	})

	t.Run("certificate", func(t *testing.T) {
		reports := fmt.Sprintf(`{"edge-mysql":{"status":"active","message":%q}}`, longText("deployed ", 300))
		if err := store.SaveManagedCertificates(ctx, []ManagedCertificateRow{{
			ID: 4301, Domain: "media.example.com", Enabled: true, Scope: "domain", IssuerMode: "local_http01",
			TargetAgentIDs: `["edge-mysql","local"]`, Status: "active", AgentReports: reports, LastError: longText("renewal ", 300), Revision: 3,
		}}); err != nil {
			t.Fatal(err)
		}
		rows, err := store.ListManagedCertificates(ctx)
		if err != nil || len(rows) != 1 {
			t.Fatalf("ListManagedCertificates = %+v err=%v", rows, err)
		}
		if rows[0].ID != 4301 || rows[0].AgentReports != reports || rows[0].Usage != "https" || rows[0].TargetAgentIDs != `["edge-mysql","local"]` {
			t.Fatalf("certificate round trip = %+v", rows[0])
		}
	})

	t.Run("certificate generation keeps a 253-character domain", func(t *testing.T) {
		label := strings.Repeat("a", 63)
		domain := label + "." + label + "." + label + "." + strings.Repeat("b", 61) // 253 characters
		if len(domain) != 253 {
			t.Fatalf("test domain length = %d", len(domain))
		}
		row := ManagedCertificateGenerationRow{ID: "gen-mysql-long-domain", Domain: domain, State: "pending", MaterialHash: "hash"}
		if err := store.db.WithContext(ctx).Create(&row).Error; err != nil {
			t.Fatalf("create generation with a 253-character domain: %v", err)
		}
		var loaded ManagedCertificateGenerationRow
		if err := store.db.WithContext(ctx).Where("domain = ?", domain).First(&loaded).Error; err != nil || loaded.ID != row.ID {
			t.Fatalf("load generation by long domain = %+v err=%v", loaded, err)
		}
	})

	t.Run("resource binding keys compare exactly", func(t *testing.T) {
		now := time.Now().UTC()
		for index, resourceID := range []string{"Edge-A", "edge-a", "edge-a "} {
			binding := ResourceBindingRow{ID: fmt.Sprintf("res-mysql-%d", index), ResourceKind: "agent", ResourceID: resourceID, ResourceGroupID: "default", UpdatedAt: now}
			if err := store.db.WithContext(ctx).Create(&binding).Error; err != nil {
				t.Fatalf("binding %q: %v", resourceID, err)
			}
		}
		for _, lookup := range []struct{ kind, id, wantID string }{
			{"agent", "edge-a", "res-mysql-1"},
			{"agent", "Edge-A", "res-mysql-0"},
			{"agent", "edge-a ", "res-mysql-2"},
			{"Agent", "edge-a", ""},
			{"agent", "EDGE-A", ""},
		} {
			var rows []ResourceBindingRow
			if err := store.db.WithContext(ctx).Where("resource_kind = ? AND resource_id = ?", lookup.kind, lookup.id).Find(&rows).Error; err != nil {
				t.Fatal(err)
			}
			if lookup.wantID == "" && len(rows) != 0 || lookup.wantID != "" && (len(rows) != 1 || rows[0].ID != lookup.wantID) {
				t.Fatalf("binding lookup (%q, %q) = %+v, want %q", lookup.kind, lookup.id, rows, lookup.wantID)
			}
		}
	})

	t.Run("policy event path filter", func(t *testing.T) {
		now := time.Now().UTC()
		for index, path := range []string{"/api/100%_done!", "/api/100x_done!", "/api/100%xdone!"} {
			event := PluginPolicyEventRow{EventID: fmt.Sprintf("mysql-%d", index), PluginID: "waf", AgentID: "edge-mysql", Path: path, CreatedAt: now.Add(time.Duration(index) * time.Second)}
			if err := store.db.WithContext(ctx).Create(&event).Error; err != nil {
				t.Fatal(err)
			}
		}
		page, err := store.ListPluginPolicyEvents(ctx, PluginPolicyEventQuery{PluginID: "waf", Path: "100%_done!"})
		if err != nil {
			t.Fatalf("ListPluginPolicyEvents: %v", err)
		}
		if len(page.Rows) != 1 || page.Rows[0].Path != "/api/100%_done!" {
			t.Fatalf("path filter rows = %+v", page.Rows)
		}
	})

	t.Run("zero time values", func(t *testing.T) {
		// The official marketplace source is seeded with unset lease times.
		row := MarketplaceSourceRow{ID: "mysql-zero", Kind: "custom", Name: "Zero", NameKey: "zero", URL: "https://example.com/zero.git", RefName: "main", UpdatedAt: time.Now().UTC()}
		if err := store.db.WithContext(ctx).Create(&row).Error; err != nil {
			t.Fatalf("store zero time values: %v", err)
		}
		var got MarketplaceSourceRow
		if err := store.db.WithContext(ctx).Where("id = ?", row.ID).First(&got).Error; err != nil {
			t.Fatal(err)
		}
		if !got.RefreshLeaseExpiresAt.IsZero() || !got.LastCompletedAt.IsZero() {
			t.Fatalf("zero times read back as %v and %v", got.RefreshLeaseExpiresAt, got.LastCompletedAt)
		}
		var expired int64
		if err := store.db.WithContext(ctx).Model(&MarketplaceSourceRow{}).Where("id = ? AND refresh_lease_expires_at < ?", row.ID, time.Now().UTC()).Count(&expired).Error; err != nil || expired != 1 {
			t.Fatalf("zero lease expiry compares as expired: count=%d err=%v", expired, err)
		}
	})

	t.Run("offset without limit", func(t *testing.T) {
		base := time.Now().UTC().Add(-time.Hour)
		for index := 0; index < 3; index++ {
			delivery := AlertDeliveryRow{ChannelID: "mysql", EventType: "test", Status: "sent", CreatedAt: base.Add(time.Duration(index) * time.Minute)}
			if err := store.db.WithContext(ctx).Create(&delivery).Error; err != nil {
				t.Fatal(err)
			}
		}
		if err := store.PruneAlertDeliveries(ctx, 1, 0); err != nil {
			t.Fatalf("PruneAlertDeliveries: %v", err)
		}
		var remaining int64
		if err := store.db.WithContext(ctx).Model(&AlertDeliveryRow{}).Count(&remaining).Error; err != nil || remaining != 1 {
			t.Fatalf("alert deliveries after pruning to one row = %d err=%v", remaining, err)
		}
	})

	t.Run("reserved key columns", func(t *testing.T) {
		if _, err := store.LoadLocalAgentState(ctx); err != nil {
			t.Fatalf("LoadLocalAgentState: %v", err)
		}
		if _, found, err := store.LockIdempotencyRecord(ctx, "panel", "missing"); err != nil || found {
			t.Fatalf("LockIdempotencyRecord found=%v err=%v", found, err)
		}
		// The panel accepts Idempotency-Key headers of up to 256 bytes.
		longKey := strings.Repeat("k", 256)
		record := IdempotencyRecordRow{Scope: "panel", Key: longKey, RequestFingerprint: "fingerprint", OperationID: "op-mysql", ResponseJSON: "{}", CreatedAt: time.Now().UTC(), ExpiresAt: time.Now().UTC().Add(time.Hour)}
		if err := store.db.WithContext(ctx).Create(&record).Error; err != nil {
			t.Fatalf("store a 256-byte idempotency key: %v", err)
		}
		if got, found, err := store.LockIdempotencyRecord(ctx, "panel", longKey); err != nil || !found || got.OperationID != "op-mysql" {
			t.Fatalf("LockIdempotencyRecord(long) = %+v found=%v err=%v", got, found, err)
		}
		if _, found, err := store.GetPluginRuntimeState(ctx, "instance", "state"); err != nil || found {
			t.Fatalf("GetPluginRuntimeState found=%v err=%v", found, err)
		}
	})
}

// mysqlStatementRecorder is a gorm logger that keeps every executed statement.
type mysqlStatementRecorder struct {
	mu         sync.Mutex
	statements []string
}

func (r *mysqlStatementRecorder) LogMode(logger.LogLevel) logger.Interface { return r }
func (r *mysqlStatementRecorder) Info(context.Context, string, ...any)     {}
func (r *mysqlStatementRecorder) Warn(context.Context, string, ...any)     {}
func (r *mysqlStatementRecorder) Error(context.Context, string, ...any)    {}
func (r *mysqlStatementRecorder) Trace(_ context.Context, _ time.Time, fc func() (string, int64), _ error) {
	statement, _ := fc()
	r.mu.Lock()
	defer r.mu.Unlock()
	r.statements = append(r.statements, statement)
}

func (r *mysqlStatementRecorder) ddl() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var ddl []string
	for _, statement := range r.statements {
		verb := strings.ToUpper(strings.SplitN(strings.TrimSpace(statement), " ", 2)[0])
		switch verb {
		case "ALTER", "CREATE", "DROP", "RENAME":
			ddl = append(ddl, statement)
		}
	}
	return ddl
}
