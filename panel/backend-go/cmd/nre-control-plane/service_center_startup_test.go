package main

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

// A database with rule-era data goes through the real startup path: the
// pre-migration backup and the migration run in initializeControlPlane, the
// agent snapshot is compiled from services, and the production runtime
// serves the migrated services on /api/services.
func TestStartupMigratesLegacyDatabaseAndServesServices(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite-backed startup path runs in the full test tier")
	}
	ctx := context.Background()
	cfg := config.Default()
	// The runtime keeps SQLite handles until every background owner exits;
	// Windows cannot unlink open files, so cleanup is best effort here.
	dataDir, err := os.MkdirTemp("", "nre-startup-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dataDir) })
	cfg.DataDir = dataDir
	cfg.DatabaseDriver = "sqlite"
	cfg.EnableLocalAgent = false
	cfg.PanelToken = "startup-panel-token"
	cfg.ListenAddr = "127.0.0.1:0"
	cfg.FrontendDistDir = filepath.Join(cfg.DataDir, "dist")

	seed, err := storage.NewConfiguredStore(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := seed.SaveAgent(ctx, storage.AgentRow{
		ID: "edge-1", Name: "edge-1", AgentToken: "edge-1-token",
		CapabilitiesJSON: `["http_rules","l4","service_snapshot_v2"]`, DesiredRevision: 2,
	}); err != nil {
		t.Fatal(err)
	}
	if err := seed.InsertLegacyRuleRows(ctx, []storage.HTTPRuleRow{{
		ID: 3, AgentID: "edge-1", FrontendURL: "http://media.example.com",
		BackendsJSON: `[{"url":"http://10.0.0.3:8096"}]`, Enabled: true, Revision: 2,
	}}, []storage.L4RuleRow{{
		ID: 4, AgentID: "edge-1", Name: "ssh", Protocol: "tcp", ListenPort: 2222,
		BackendsJSON: `[{"host":"10.0.0.4","port":22}]`, ListenMode: "tcp", Enabled: true, Revision: 1,
	}}); err != nil {
		t.Fatal(err)
	}
	_ = seed.Close()

	if err := initializeControlPlane(ctx, cfg); err != nil {
		t.Fatalf("startup migration: %v", err)
	}
	backups, err := os.ReadDir(filepath.Join(cfg.DataDir, "backups"))
	if err != nil || len(backups) != 2 {
		t.Fatalf("pre-migration backups = %v err=%v", backups, err)
	}

	store, err := storage.NewConfiguredStore(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	legacyHTTP, legacyL4, err := store.ListLegacyRuleRows(ctx)
	if err != nil || len(legacyHTTP) != 0 || len(legacyL4) != 0 {
		t.Fatalf("legacy tables must be gone: %d %d err=%v", len(legacyHTTP), len(legacyL4), err)
	}
	snapshot, err := store.LoadAgentSnapshot(ctx, "edge-1", storage.AgentSnapshotInput{})
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Rules) != 1 || snapshot.Rules[0].ID != 3 || len(snapshot.L4Rules) != 1 || snapshot.L4Rules[0].ID != 4 {
		t.Fatalf("snapshot entries = %+v / %+v, want the migrated services", snapshot.Rules, snapshot.L4Rules)
	}
	_ = store.Close()

	rt, err := newControlPlaneRuntime(cfg, log.New(io.Discard, "", 0), nil)
	if err != nil {
		t.Fatalf("start control plane runtime: %v", err)
	}
	defer func() { _ = rt.cleanup() }()

	request := httptest.NewRequest(http.MethodGet, "/api/services?sort=id", nil)
	request.Header.Set("X-Panel-Token", cfg.PanelToken)
	recorder := httptest.NewRecorder()
	rt.handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("GET /api/services = %d %s", recorder.Code, recorder.Body.String())
	}
	var listed struct {
		Services []struct {
			ID   int    `json:"id"`
			Kind string `json:"kind"`
		} `json:"services"`
		Total int `json:"total"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if listed.Total != 2 || len(listed.Services) != 2 || listed.Services[0].ID != 3 || listed.Services[0].Kind != storage.ServiceKindWeb || listed.Services[1].ID != 4 || listed.Services[1].Kind != storage.ServiceKindPort {
		t.Fatalf("listed services = %s", recorder.Body.String())
	}

	for _, legacyPath := range []string{"/api/agents/edge-1/rules", "/api/l4-rules", "/api/http-rules", "/api/rules"} {
		request := httptest.NewRequest(http.MethodGet, legacyPath, nil)
		request.Header.Set("X-Panel-Token", cfg.PanelToken)
		recorder := httptest.NewRecorder()
		rt.handler.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusNotFound {
			t.Fatalf("GET %s = %d, want 404", legacyPath, recorder.Code)
		}
	}
}
