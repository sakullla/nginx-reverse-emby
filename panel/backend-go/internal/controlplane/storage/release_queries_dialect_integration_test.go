//go:build integration

package storage

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// The queries below were added for the performance rework and were first
// exercised on SQLite only. These tests run them on PostgreSQL and MySQL
// when a server is provided:
//
//	NRE_TEST_POSTGRES_DSN=postgres://user:pass@host:5432/db?sslmode=disable
//	NRE_TEST_MYSQL_DSN=user:pass@tcp(host:3306)/db?parseTime=true
//
// Each test works in a throwaway schema (PostgreSQL) or database (MySQL) and
// is skipped when its DSN is unset.

func TestIntegrationPostgresReleaseQueries(t *testing.T) {
	if strings.TrimSpace(os.Getenv("NRE_TEST_POSTGRES_DSN")) == "" {
		t.Skip("set NRE_TEST_POSTGRES_DSN to run the PostgreSQL release query checks")
	}
	config := StoreConfig{Driver: "postgres", DSN: postgresIntegrationSchemaDSN(t), DataRoot: t.TempDir(), LocalAgentID: "local", TrafficStatsEnabled: true}
	store, err := NewStore(config)
	if err != nil {
		t.Fatalf("open postgres store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	exerciseReleaseQueries(t, store, func(t *testing.T) {
		// A second full bootstrap (a control-plane restart) must accept the
		// existing index.
		reopened, err := NewStore(config)
		if err != nil {
			t.Fatalf("reopen postgres store: %v", err)
		}
		if err := reopened.Close(); err != nil {
			t.Fatal(err)
		}
	})
}

func TestIntegrationMySQLReleaseQueries(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("NRE_TEST_MYSQL_DSN"))
	if dsn == "" {
		t.Skip("set NRE_TEST_MYSQL_DSN to run the MySQL release query checks")
	}
	config := StoreConfig{Driver: "mysql", DSN: mysqlIntegrationDatabaseDSN(t, dsn, "utf8mb4_bin"), DataRoot: t.TempDir(), LocalAgentID: "local", TrafficStatsEnabled: true}
	store, err := NewStore(config)
	if err != nil {
		t.Fatalf("open mysql store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	exerciseReleaseQueries(t, store, func(t *testing.T) {
		// A second full bootstrap (a control-plane restart) must accept the
		// existing index.
		reopened, err := NewStore(config)
		if err != nil {
			t.Fatalf("reopen mysql store: %v", err)
		}
		if err := reopened.Close(); err != nil {
			t.Fatal(err)
		}
	})
}

// mysqlIntegrationDatabaseDSN creates a throwaway database on the server of
// dsn and returns dsn pointed at it (with parseTime enabled, which the store
// needs to scan DATETIME columns). An empty collation keeps the server
// default. The database is dropped on cleanup.
func mysqlIntegrationDatabaseDSN(t *testing.T, dsn, collation string) string {
	t.Helper()
	slash := strings.LastIndex(dsn, "/")
	if slash < 0 {
		t.Fatalf("NRE_TEST_MYSQL_DSN %q has no /dbname part", dsn)
	}
	prefix, rest := dsn[:slash], dsn[slash+1:]
	params := ""
	if question := strings.Index(rest, "?"); question >= 0 {
		params = rest[question+1:]
	}
	if !strings.Contains(params, "parseTime=") {
		params = strings.TrimPrefix(params+"&parseTime=true", "&")
	}
	admin, err := gorm.Open(mysql.Open(prefix+"/?"+params), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := admin.DB()
	if err != nil {
		t.Fatal(err)
	}
	database := fmt.Sprintf("nre_storage_%d", time.Now().UnixNano())
	create := "CREATE DATABASE `" + database + "`"
	if collation != "" {
		create += " CHARACTER SET utf8mb4 COLLATE " + collation
	}
	if err := admin.Exec(create).Error; err != nil {
		_ = sqlDB.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = admin.Exec("DROP DATABASE IF EXISTS `" + database + "`").Error
		_ = sqlDB.Close()
	})
	return prefix + "/" + database + "?" + params
}

func exerciseReleaseQueries(t *testing.T, store *GormStore, rebootstrap func(*testing.T)) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()

	t.Run("service agent index is idempotent", func(t *testing.T) {
		if !store.db.Migrator().HasIndex(&ServiceRow{}, serviceAgentIndexName) {
			t.Fatalf("%s is missing after bootstrap", serviceAgentIndexName)
		}
		rebootstrap(t)
		if err := ensureServiceAgentIndex(store.db.WithContext(ctx)); err != nil {
			t.Fatalf("ensureServiceAgentIndex again: %v", err)
		}
	})

	t.Run("GetAgent", func(t *testing.T) {
		if err := store.SaveAgent(ctx, AgentRow{ID: "edge-int", Name: "Edge", AgentToken: "edge-int-token", DesiredRevision: 3}); err != nil {
			t.Fatal(err)
		}
		agent, found, err := store.GetAgent(ctx, " edge-int ")
		if err != nil || !found || agent.ID != "edge-int" || agent.Name != "Edge" || agent.DesiredRevision != 3 {
			t.Fatalf("GetAgent = %+v found=%v err=%v", agent, found, err)
		}
		if _, found, err := store.GetAgent(ctx, "missing"); err != nil || found {
			t.Fatalf("GetAgent(missing) found=%v err=%v", found, err)
		}
		if _, found, err := store.GetAgent(ctx, " "); err != nil || found {
			t.Fatalf("GetAgent(blank) found=%v err=%v", found, err)
		}
	})

	t.Run("ReadModelFingerprint", func(t *testing.T) {
		first, err := store.ReadModelFingerprint(ctx)
		if err != nil || first == "" {
			t.Fatalf("ReadModelFingerprint on an empty services table = %q, %v", first, err)
		}
		again, err := store.ReadModelFingerprint(ctx)
		if err != nil || again != first {
			t.Fatalf("unchanged fingerprint = %q, %v; want %q", again, err, first)
		}
		// The row is written directly: SaveService also maintains plugin
		// policy tables, which the MySQL check does not create.
		row, err := EncodeServiceRow(Service{
			ID: 41, Kind: ServiceKindWeb, Name: "dialect", EntryAgentID: "edge-int", ServiceAgentID: "edge-svc", Enabled: true,
			Entry:      ServiceEntryPoint{FrontendURL: "http://dialect.example.com"},
			Backends:   []ServiceBackend{{URL: "http://10.0.0.41"}},
			Routing:    ServiceRouting{PathMode: ServicePathDirect},
			EntryToken: "dialect-entry-token",
			UpdatedAt:  "2026-12-19T00:00:00Z",
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := store.db.WithContext(ctx).Create(&row).Error; err != nil {
			t.Fatal(err)
		}
		withService, err := store.ReadModelFingerprint(ctx)
		if err != nil || withService == first {
			t.Fatalf("fingerprint after a service save = %q, %v; want a change from %q", withService, err, first)
		}
		if err := store.SaveAgent(ctx, AgentRow{ID: "edge-int", Name: "Edge", AgentToken: "edge-int-token", DesiredRevision: 4}); err != nil {
			t.Fatal(err)
		}
		withRevision, err := store.ReadModelFingerprint(ctx)
		if err != nil || withRevision == withService {
			t.Fatalf("fingerprint after an agent revision = %q, %v; want a change from %q", withRevision, err, withService)
		}
		var byServiceNode []int
		if err := store.db.WithContext(ctx).Model(&ServiceRow{}).Where("service_agent_id = ?", "edge-svc").Pluck("id", &byServiceNode).Error; err != nil || len(byServiceNode) != 1 || byServiceNode[0] != 41 {
			t.Fatalf("services by service node = %v, %v", byServiceNode, err)
		}
		service, found, err := store.GetService(ctx, 41)
		if err != nil || !found || service.ServiceAgentID != "edge-svc" {
			t.Fatalf("GetService = %+v found=%v err=%v", service, found, err)
		}
	})

	t.Run("resource group bandwidth", func(t *testing.T) {
		seedBandwidthGroup(t, store, "edge-bw", "bw-int")
		checkAgentBandwidthFreshness(t, store, "edge-bw", "bw-int", time.Now().UTC().Truncate(time.Second))
		statuses, err := store.ResourceGroupBandwidthStatuses(ctx, []string{"bw-int", "bw-int", "", "missing-group"}, time.Now().UTC())
		if err != nil || len(statuses) != 2 || !statuses["missing-group"].Allowed || statuses["missing-group"].Limit != -1 {
			t.Fatalf("ResourceGroupBandwidthStatuses = %+v, %v", statuses, err)
		}
	})

	t.Run("resource group quota statuses and bindings", func(t *testing.T) {
		quotas, err := store.ResourceGroupQuotaStatuses(ctx, []string{"bw-int", "missing-group"}, agentBandwidthMetric)
		if err != nil || len(quotas) != 2 {
			t.Fatalf("ResourceGroupQuotaStatuses = %+v, %v", quotas, err)
		}
		single, err := store.ResourceGroupQuotaStatus(ctx, "bw-int", agentBandwidthMetric)
		if err != nil {
			t.Fatal(err)
		}
		if got := quotas["bw-int"]; got.Current != single.Current || got.Limit != single.Limit || got.Allowed != single.Allowed {
			t.Fatalf("batched quota %+v differs from single %+v", got, single)
		}
		// Written directly: BindResource also reconciles plugin instances.
		if err := store.db.WithContext(ctx).Create(&ResourceBindingRow{ID: "bind-edge-bw", ResourceKind: "agent", ResourceID: "edge-bw", ResourceGroupID: "bw-int", UpdatedAt: time.Now().UTC()}).Error; err != nil {
			t.Fatal(err)
		}
		bindings, err := store.ListResourceBindingsForResources(ctx, "agent", []string{"edge-bw", "missing", "edge-bw"})
		if err != nil || len(bindings) != 1 || bindings[0].ResourceGroupID != "bw-int" {
			t.Fatalf("ListResourceBindingsForResources = %+v, %v", bindings, err)
		}
	})

	t.Run("traffic policies and baselines", func(t *testing.T) {
		quota := int64(1 << 30)
		if err := store.SaveTrafficPolicy(ctx, AgentTrafficPolicyRow{AgentID: "edge-int", Direction: "rx", CycleStartDay: 5, MonthlyQuotaBytes: &quota, HourlyRetentionDays: 30, DailyRetentionMonths: 3}); err != nil {
			t.Fatal(err)
		}
		policies, err := store.ListTrafficPoliciesForAgents(ctx, []string{"edge-int", "edge-bw"})
		if err != nil || len(policies) != 2 {
			t.Fatalf("ListTrafficPoliciesForAgents = %+v, %v", policies, err)
		}
		if got := policies["edge-int"]; got.Direction != "rx" || got.CycleStartDay != 5 || got.MonthlyQuotaBytes == nil || *got.MonthlyQuotaBytes != quota {
			t.Fatalf("stored policy = %+v", got)
		}
		if want := defaultTrafficPolicy("edge-bw"); policies["edge-bw"].Direction != want.Direction || policies["edge-bw"].CycleStartDay != want.CycleStartDay {
			t.Fatalf("default policy = %+v, want %+v", policies["edge-bw"], want)
		}
		if err := store.SaveTrafficBaseline(ctx, AgentTrafficBaselineRow{AgentID: "edge-int", CycleStart: "2026-12-05T00:00:00Z", RawRXBytes: 10, RawTXBytes: 20, RawAccountedBytes: 10, AdjustUsedBytes: -3}); err != nil {
			t.Fatal(err)
		}
		hit := TrafficBaselineKey{AgentID: "edge-int", CycleStart: "2026-12-05T00:00:00Z"}
		miss := TrafficBaselineKey{AgentID: "edge-bw", CycleStart: "2026-12-05T00:00:00Z"}
		baselines, err := store.ListTrafficBaselinesForAgents(ctx, []TrafficBaselineKey{hit, miss})
		if err != nil || len(baselines) != 1 || baselines[hit].RawTXBytes != 20 || baselines[hit].AdjustUsedBytes != -3 {
			t.Fatalf("ListTrafficBaselinesForAgents = %+v, %v", baselines, err)
		}
	})
}
