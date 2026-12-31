//go:build !fast && !integration

package service

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/revision"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func TestServiceHistoryRestoreAcrossRestart(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite restart")
	}
	t.Parallel()
	root := t.TempDir()
	store, err := newServiceSQLiteStore(t, root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	ctx := WithSystemMutationPrincipal(context.Background(), "operator-A")
	newSvc := func() *ServiceService {
		return NewServiceService(config.Config{LocalAgentID: "local", EnableLocalAgent: true}, ServiceServiceDeps{Store: store, Agents: &scAgents{agents: map[string]AgentSummary{"local": {ID: "local", Name: "local", Status: "online", IsLocal: true}}}, Now: func() time.Time { return time.Unix(2000000, 0) }})
	}
	svc := newSvc()
	a := webInput("local", "", "http://history-a.example", "http://127.0.0.1:8201")
	a.Options.CustomHeaders = []storage.HTTPHeader{{Name: "Authorization", Value: "test-secret-example"}}
	first, err := svc.Create(WithServiceChangeSource(ctx, "panel", "user-1"), a)
	if err != nil {
		t.Fatal(err)
	}
	id, version := first.Service.ID, first.Service.Version
	if version == "" {
		t.Fatal("missing initial version")
	}
	name := "renamed"
	editCtx, _ := revision.WithMutationContext(WithServiceVersion(WithServiceChangeSource(ctx, "mcp", "client-a"), version), revision.MutationContextOptions{IdempotencyScope: "client-a", IdempotencyKey: "rename-a"})
	renamed, err := svc.Patch(editCtx, id, ServicePatch{Name: &name})
	if err != nil || renamed.Service.Version == version || renamed.Operation != nil || renamed.ChangeID == "" {
		t.Fatalf("metadata: %v (%q %q)", err, renamed.Service.Version, renamed.ChangeID)
	}
	if _, err := svc.Update(WithServiceVersion(ctx, version), id, a); !errors.Is(err, ErrServiceVersionConflict) {
		t.Fatalf("stale edit: %v", err)
	}
	if _, err := svc.Patch(editCtx, id, ServicePatch{Tags: &[]string{"other"}}); !errors.Is(err, ErrConflict) {
		t.Fatalf("different input: %v", err)
	}
	a.Name = name
	a.Backends[0].URL = "http://127.0.0.1:8202"
	changed, err := svc.Update(WithServiceVersion(ctx, renamed.Service.Version), id, a)
	if err != nil {
		t.Fatal(err)
	}
	b, err := svc.Create(ctx, webInput("local", "", "http://history-b.example", "http://127.0.0.1:8300"))
	if err != nil {
		t.Fatal(err)
	}
	bBefore, _, _ := store.GetService(ctx, b.Service.ID)
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := storage.NewStore(storage.StoreConfig{Driver: "sqlite", DSN: serviceSQLiteTestDSN(root), DataRoot: root, LocalAgentID: "local", TrafficStatsEnabled: true})
	if err != nil {
		t.Fatal(err)
	}
	store = reopened
	svc = newSvc()
	replay, err := svc.Patch(editCtx, id, ServicePatch{Name: &name})
	if err != nil || !replay.Replayed || replay.ChangeID != renamed.ChangeID || replay.Service.Version != renamed.Service.Version {
		t.Fatalf("metadata replay after restart: %v %+v", err, replay)
	}
	history, err := svc.History(ctx, id)
	if err != nil || len(history.Items) != 3 || history.Items[1].Source != "mcp" || history.Items[1].Actor != "client-a" || history.Items[2].Version != version || history.Items[0].OperationID != changed.Operation.ID || len(history.Items[0].Nodes) != 1 {
		t.Fatalf("history after restart: %+v %v", history, err)
	}
	restoreCtx := WithServiceVersion(ctx, changed.Service.Version)
	preview, err := svc.PreviewRestore(restoreCtx, id, version)
	if err != nil || !preview.Valid || preview.PlanToken == "" || !preview.Impact.ConnectionImpact {
		t.Fatalf("preview restore: %v %+v", err, preview)
	}
	exposed, _ := json.Marshal([]any{history, preview})
	if strings.Contains(string(exposed), "test-secret-example") {
		t.Fatal("history leaked an authorization header")
	}
	if _, err := svc.Restore(WithServicePlanToken(restoreCtx, "stale-plan"), id, version); !errors.Is(err, ErrServicePlanConflict) {
		t.Fatalf("stale plan: %v", err)
	}
	restored, err := svc.Restore(WithServicePlanToken(restoreCtx, preview.PlanToken), id, version)
	if err != nil || restored.Service.Version == version || restored.Service.Backends[0].URL != "http://127.0.0.1:8201" {
		t.Fatalf("restore: %v version=%q", err, restored.Service.Version)
	}
	stored, _, _ := store.GetService(ctx, id)
	if len(stored.Options.CustomHeaders) != 1 || stored.Options.CustomHeaders[0].Value != "test-secret-example" {
		t.Fatal("restore dropped live credentials")
	}
	bAfter, _, _ := store.GetService(ctx, b.Service.ID)
	if !reflect.DeepEqual(bBefore, bAfter) {
		t.Fatal("restore changed an unrelated service")
	}
	history, err = svc.History(ctx, id)
	if err != nil || len(history.Items) != 4 || history.Items[0].Action != "service.restore" {
		t.Fatalf("restored history: %v %+v", err, history)
	}
	if _, err := svc.Restore(WithServiceVersion(ctx, stored.ConfigVersion), id, b.Service.Version); !errors.Is(err, ErrServiceNotFound) {
		t.Fatalf("cross-service restore: %v", err)
	}
	withdrawn, err := svc.Restore(WithServiceVersion(ctx, stored.ConfigVersion), id, ServiceUnpublishedVersion)
	if err != nil || withdrawn.Service.Enabled {
		t.Fatalf("unpublish: %v", err)
	}
}
