package service

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

type fakeSystemAgentsOnlyStore struct {
	agents []storage.AgentRow
}

func (f fakeSystemAgentsOnlyStore) ListAgents(context.Context) ([]storage.AgentRow, error) {
	return f.agents, nil
}

type fakeSystemMigrationStore struct {
	agents []storage.AgentRow
	record storage.ServiceCenterMigrationRecord
	marked bool
	err    error
}

func (f fakeSystemMigrationStore) ListAgents(context.Context) ([]storage.AgentRow, error) {
	return f.agents, nil
}

func (f fakeSystemMigrationStore) LoadServiceCenterMigrationRecord(context.Context) (storage.ServiceCenterMigrationRecord, bool, error) {
	return f.record, f.marked, f.err
}

func TestSystemServiceInfoExposesServiceCenterMigrationRecord(t *testing.T) {
	t.Parallel()

	want := storage.ServiceCenterMigrationRecord{
		Version:    storage.ServiceCenterMigrationRecordVersion,
		MigratedAt: "2026-12-17T06:30:00Z",
		Backups: storage.ServiceCenterMigrationBackups{
			Archive:  "/data/backups/pre-service-center-20261217.tar.gz",
			Database: "/data/backups/pre-service-center-20261217.db",
		},
		TrafficScopesRewritten: 12,
		TrafficScopesMerged:    2,
		Report: storage.ServiceMigrationReport{
			Version:      1,
			HTTPRules:    2,
			L4Rules:      1,
			Services:     3,
			WebServices:  2,
			PortServices: 1,
		},
	}

	cfg := config.Config{
		EnableLocalAgent:  true,
		LocalAgentID:      "local",
		HeartbeatInterval: 30 * time.Second,
	}

	t.Run("marked record returned", func(t *testing.T) {
		t.Parallel()
		svc := NewSystemService(cfg, fakeSystemMigrationStore{
			agents: []storage.AgentRow{{ID: "local", LastSeenAt: time.Now().UTC().Format(time.RFC3339)}},
			record: want,
			marked: true,
		})
		info := svc.Info(context.Background())
		if info.TotalAgents != 1 || info.OnlineAgents != 1 {
			t.Fatalf("agents = %d/%d, want 1/1", info.OnlineAgents, info.TotalAgents)
		}
		if info.ServiceCenterMigration == nil {
			t.Fatal("ServiceCenterMigration = nil, want record")
		}
		if !reflect.DeepEqual(*info.ServiceCenterMigration, want) {
			t.Fatalf("ServiceCenterMigration = %+v, want %+v", *info.ServiceCenterMigration, want)
		}
	})

	t.Run("unmarked record omitted", func(t *testing.T) {
		t.Parallel()
		svc := NewSystemService(cfg, fakeSystemMigrationStore{
			record: want,
			marked: false,
		})
		info := svc.Info(context.Background())
		if info.ServiceCenterMigration != nil {
			t.Fatalf("ServiceCenterMigration = %+v, want nil", info.ServiceCenterMigration)
		}
	})

	t.Run("load error omitted without failing Info", func(t *testing.T) {
		t.Parallel()
		svc := NewSystemService(cfg, fakeSystemMigrationStore{
			record: want,
			marked: true,
			err:    errors.New("meta decode failed"),
		})
		info := svc.Info(context.Background())
		if info.ServiceCenterMigration != nil {
			t.Fatalf("ServiceCenterMigration = %+v, want nil on error", info.ServiceCenterMigration)
		}
		if info.DefaultAgentID != "local" {
			t.Fatalf("DefaultAgentID = %q, want local", info.DefaultAgentID)
		}
	})

	t.Run("store without migration reader or nil store leaves nil", func(t *testing.T) {
		t.Parallel()
		if got := NewSystemService(cfg, fakeSystemAgentsOnlyStore{}).Info(context.Background()).ServiceCenterMigration; got != nil {
			t.Fatalf("agents-only store returned %+v, want nil", got)
		}
		if got := NewSystemService(cfg).Info(context.Background()).ServiceCenterMigration; got != nil {
			t.Fatalf("nil store returned %+v, want nil", got)
		}
	})

	t.Run("real SQLiteStore satisfies migration record interface", func(t *testing.T) {
		t.Parallel()
		store, err := storage.NewSQLiteStore(t.TempDir(), "local")
		if err != nil {
			t.Fatalf("NewSQLiteStore: %v", err)
		}
		defer store.Close()

		ctx := context.Background()
		svc := NewSystemService(cfg, store)
		if got := svc.Info(ctx).ServiceCenterMigration; got != nil {
			t.Fatalf("before migration: ServiceCenterMigration = %+v, want nil", got)
		}

		res, err := store.MigrateServiceCenter(ctx, storage.ServiceCenterMigrationOptions{
			Now: func() time.Time { return time.Date(2026, 12, 17, 6, 30, 0, 0, time.UTC) },
		})
		if err != nil {
			t.Fatalf("MigrateServiceCenter: %v", err)
		}

		got := svc.Info(ctx).ServiceCenterMigration
		if got == nil {
			t.Fatal("after migration: ServiceCenterMigration = nil, want record")
		}
		if got.MigratedAt != res.Record.MigratedAt || got.Version != res.Record.Version {
			t.Fatalf("ServiceCenterMigration = %+v, want %+v", *got, res.Record)
		}
	})
}
