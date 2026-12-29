package http

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func TestBackupParseExportOptionsAlertRules(t *testing.T) {
	t.Parallel()

	onlyRules := parseExportOptions("alert_rules")
	if !onlyRules.AlertRules {
		t.Fatalf("expected AlertRules=true for include=alert_rules, got %+v", onlyRules)
	}
	if onlyRules.Agents || onlyRules.Services || onlyRules.Certificates {
		t.Fatalf("expected unrelated options false, got %+v", onlyRules)
	}

	combined := parseExportOptions("agents, alert_rules , services")
	if !combined.Agents || !combined.AlertRules || !combined.Services {
		t.Fatalf("expected Agents, Services, and AlertRules true, got %+v", combined)
	}
	if combined.RelayListeners || combined.Certificates {
		t.Fatalf("expected unspecified options false, got %+v", combined)
	}

	withoutRules := parseExportOptions("agents,services")
	if withoutRules.AlertRules {
		t.Fatalf("expected AlertRules=false when omitted, got %+v", withoutRules)
	}
}

func readBackupTarEntries(t *testing.T, archive []byte) map[string][]byte {
	t.Helper()
	gzr, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		t.Fatalf("gzip.NewReader failed: %v", err)
	}
	defer func() { _ = gzr.Close() }()

	entries := map[string][]byte{}
	tr := tar.NewReader(gzr)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("tar.Next failed: %v", err)
		}
		data, err := io.ReadAll(tr)
		if err != nil {
			t.Fatalf("reading tar entry %s failed: %v", hdr.Name, err)
		}
		entries[hdr.Name] = data
	}
	return entries
}

func TestBackupExportHTTPSelectiveIncludeAlertRules(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store, err := newHTTPTestSQLiteStore(t, t.TempDir())
	if err != nil {
		t.Fatalf("newHTTPTestSQLiteStore failed: %v", err)
	}
	defer func() { _ = store.Close() }()

	now := time.Now().UTC().Truncate(time.Microsecond)
	if err := store.SaveAgent(ctx, storage.AgentRow{
		ID:         "edge-backup",
		Name:       "Edge Backup",
		AgentURL:   "https://edge-backup.example.com",
		AgentToken: "edge-backup-token",
		Mode:       "pull",
	}); err != nil {
		t.Fatalf("SaveAgent failed: %v", err)
	}
	if err := store.SaveAlertRule(ctx, storage.AlertRuleRow{
		ID:              "alrl_http_export",
		Name:            "HTTP Selective Export Rule",
		Enabled:         true,
		TriggerType:     service.AlertEventNodeCPUHigh,
		ConditionJSON:   `{"threshold_percent":85,"duration_seconds":300,"hysteresis_percent":5}`,
		ScopeJSON:       `{"mode":"all"}`,
		Severity:        "warning",
		ChannelIDsJSON:  `["ch-ops"]`,
		CooldownSeconds: 300,
		NotifyRecovery:  true,
		QuietHoursJSON:  `{"enabled":false}`,
		CreatedAt:       now,
		UpdatedAt:       now,
	}); err != nil {
		t.Fatalf("SaveAlertRule failed: %v", err)
	}

	cfg := config.Default()
	cfg.DataDir = newWritableTestDataDir(t)
	cfg.PanelToken = "panel-backup-token"
	backupSvc := service.NewBackupService(cfg, store)

	handler, err := NewRouter(Dependencies{
		Config:        cfg,
		BackupService: backupSvc,
	})
	if err != nil {
		t.Fatalf("NewRouter failed: %v", err)
	}
	if closer, ok := handler.(interface{ Close() error }); ok {
		defer func() { _ = closer.Close() }()
	}

	doExport := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("X-Panel-Token", cfg.PanelToken)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	// Selective export with ?include=alert_rules includes alert_rules.json
	onlyRulesRec := doExport("/panel-api/system/backup/export?include=alert_rules")
	if onlyRulesRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for ?include=alert_rules, got %d: %s", onlyRulesRec.Code, onlyRulesRec.Body.String())
	}
	onlyRulesEntries := readBackupTarEntries(t, onlyRulesRec.Body.Bytes())
	rawRules, ok := onlyRulesEntries["alert_rules.json"]
	if !ok {
		t.Fatalf("expected alert_rules.json in ?include=alert_rules archive, got entries=%v", onlyRulesEntries)
	}
	var exportedRules []service.BackupAlertRule
	if err := json.Unmarshal(rawRules, &exportedRules); err != nil {
		t.Fatalf("unmarshal alert_rules.json failed: %v", err)
	}
	if len(exportedRules) != 1 || exportedRules[0].ID != "alrl_http_export" {
		t.Fatalf("unexpected exported alert rules: %+v", exportedRules)
	}
	if rawAgents, hasAgents := onlyRulesEntries["agents.json"]; hasAgents {
		var exportedAgents []service.BackupAgent
		if err := json.Unmarshal(rawAgents, &exportedAgents); err == nil && len(exportedAgents) != 0 {
			t.Fatalf("expected 0 agents for ?include=alert_rules, got %+v", exportedAgents)
		}
	}

	// Selective export without alert_rules excludes alert_rules.json
	onlyAgentsRec := doExport("/panel-api/system/backup/export?include=agents")
	if onlyAgentsRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for ?include=agents, got %d: %s", onlyAgentsRec.Code, onlyAgentsRec.Body.String())
	}
	onlyAgentsEntries := readBackupTarEntries(t, onlyAgentsRec.Body.Bytes())
	if rawExcluded, hasExcluded := onlyAgentsEntries["alert_rules.json"]; hasExcluded {
		var rules []service.BackupAlertRule
		if err := json.Unmarshal(rawExcluded, &rules); err != nil || len(rules) != 0 {
			t.Fatalf("expected no alert rules for ?include=agents, got %s", string(rawExcluded))
		}
	}

	// Full export (no include param) continues to include alert_rules.json
	fullRec := doExport("/panel-api/system/backup/export")
	if fullRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for full export, got %d: %s", fullRec.Code, fullRec.Body.String())
	}
	fullEntries := readBackupTarEntries(t, fullRec.Body.Bytes())
	if _, hasFullRules := fullEntries["alert_rules.json"]; !hasFullRules {
		t.Fatalf("expected alert_rules.json in full export archive")
	}
}
