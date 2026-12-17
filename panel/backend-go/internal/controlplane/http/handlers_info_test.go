package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

type stubInfoSystemService struct {
	info service.SystemInfo
}

func (s stubInfoSystemService) Info(context.Context) service.SystemInfo {
	return s.info
}

type stubInfoAgentService struct {
	AgentService
	agents []service.AgentSummary
}

func (s stubInfoAgentService) List(context.Context) ([]service.AgentSummary, error) {
	return s.agents, nil
}

func TestHandleInfoServiceCenterMigrationVisibility(t *testing.T) {
	t.Parallel()

	record := &storage.ServiceCenterMigrationRecord{
		Version:    storage.ServiceCenterMigrationRecordVersion,
		MigratedAt: "2026-12-17T06:30:00Z",
		Backups: storage.ServiceCenterMigrationBackups{
			Archive:  "/data/backups/pre-service-center-20261217.tar.gz",
			Database: "/data/backups/pre-service-center-20261217.db",
		},
		TrafficScopesRewritten: 42,
		TrafficScopesMerged:    3,
		Report: storage.ServiceMigrationReport{
			Version:        1,
			HTTPRules:      3,
			L4Rules:        2,
			AccessServices: 1,
			Services:       4,
			WebServices:    2,
			PortServices:   2,
		},
	}

	baseInfo := service.SystemInfo{
		Role:                   "master",
		LocalApplyRuntime:      "go-agent",
		DefaultAgentID:         "local",
		LocalAgentEnabled:      true,
		DataDir:                "/srv/nre/data",
		StartedAt:              time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC),
		TrafficStatsEnabled:    true,
		Timezone:               "Asia/Shanghai",
		ServiceCenterMigration: record,
	}

	callInfo := func(t *testing.T, info service.SystemInfo, actor *authz.Actor) map[string]any {
		t.Helper()
		deps := Dependencies{
			Config:        config.Config{LocalAgentID: "local"},
			SystemService: stubInfoSystemService{info: info},
			AgentService: stubInfoAgentService{agents: []service.AgentSummary{
				{ID: "local", Name: "local", Status: "online"},
			}},
		}
		req := httptest.NewRequest(http.MethodGet, "/panel-api/info", nil)
		if actor != nil {
			req = req.WithContext(context.WithValue(req.Context(), actorContextKey{}, *actor))
		}
		rec := httptest.NewRecorder()
		deps.handleInfo(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("unmarshal response: %v", err)
		}
		return body
	}

	t.Run("system admin receives service_center_migration when record exists", func(t *testing.T) {
		t.Parallel()
		admin := authz.Actor{ID: "admin", Permissions: []string{authz.PermissionSystemAdmin}}
		body := callInfo(t, baseInfo, &admin)

		if body["data_dir"] != "/srv/nre/data" {
			t.Fatalf("data_dir = %#v, want /srv/nre/data", body["data_dir"])
		}
		rawMig, ok := body["service_center_migration"]
		if !ok {
			t.Fatalf("service_center_migration missing from admin response: %v", body)
		}
		encoded, err := json.Marshal(rawMig)
		if err != nil {
			t.Fatalf("re-marshal service_center_migration: %v", err)
		}
		var decoded storage.ServiceCenterMigrationRecord
		if err := json.Unmarshal(encoded, &decoded); err != nil {
			t.Fatalf("decode service_center_migration: %v", err)
		}
		if decoded.MigratedAt != record.MigratedAt ||
			decoded.Backups.Archive != record.Backups.Archive ||
			decoded.TrafficScopesRewritten != 42 ||
			decoded.Report.Services != 4 {
			t.Fatalf("decoded migration = %+v, want %+v", decoded, *record)
		}
	})

	t.Run("system admin omits service_center_migration when no record exists", func(t *testing.T) {
		t.Parallel()
		noRecordInfo := baseInfo
		noRecordInfo.ServiceCenterMigration = nil
		admin := authz.Actor{ID: "admin", Permissions: []string{authz.PermissionSystemAdmin}}
		body := callInfo(t, noRecordInfo, &admin)

		if body["data_dir"] != "/srv/nre/data" {
			t.Fatalf("data_dir = %#v, want /srv/nre/data", body["data_dir"])
		}
		if _, exists := body["service_center_migration"]; exists {
			t.Fatalf("service_center_migration should be omitted when nil, got %#v", body["service_center_migration"])
		}
	})

	t.Run("non-admin actor omits service_center_migration and data_dir", func(t *testing.T) {
		t.Parallel()
		viewer := authz.Actor{ID: "viewer", Permissions: []string{authz.PermissionResourceRead}}
		body := callInfo(t, baseInfo, &viewer)

		if _, exists := body["service_center_migration"]; exists {
			t.Fatalf("non-admin received service_center_migration: %#v", body["service_center_migration"])
		}
		if _, exists := body["data_dir"]; exists {
			t.Fatalf("non-admin received data_dir: %#v", body["data_dir"])
		}
	})

	t.Run("request without actor omits service_center_migration", func(t *testing.T) {
		t.Parallel()
		body := callInfo(t, baseInfo, nil)

		if _, exists := body["service_center_migration"]; exists {
			t.Fatalf("anonymous request received service_center_migration: %#v", body["service_center_migration"])
		}
	})
}
