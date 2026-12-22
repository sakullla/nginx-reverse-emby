//go:build !fast && !integration

package service

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/revision"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func TestServiceHistoryBatchDeleteReplayAfterCleanupAndReuse(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite deletion and restart")
	}
	t.Parallel()
	root := t.TempDir()
	store, err := newServiceSQLiteStore(t, root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	agents := &scAgents{agents: map[string]AgentSummary{"local": {ID: "local", Status: "online", IsLocal: true}}}
	newService := func() *ServiceService {
		return NewServiceService(config.Config{LocalAgentID: "local", EnableLocalAgent: true}, ServiceServiceDeps{Store: store, Agents: agents})
	}
	svc := newService()
	ctx := WithSystemMutationPrincipal(context.Background(), "operator")
	initial, err := svc.Create(ctx, webInput("local", "", "http://old.example", "http://127.0.0.1:9000"))
	if err != nil {
		t.Fatal(err)
	}
	id := initial.Service.ID
	batch := ServiceBatchInput{Action: ServiceBatchDelete, IDs: []int{id}, Versions: map[int]string{id: initial.Service.Version}}
	call := func() ServiceBatchItem {
		t.Helper()
		request, _ := revision.WithMutationContext(ctx, revision.MutationContextOptions{IdempotencyScope: "operator", IdempotencyKey: "delete-once"})
		result, err := svc.Batch(request, batch)
		if err != nil || len(result.Items) != 1 || !result.Items[0].OK || result.Items[0].Operation == nil {
			t.Fatalf("delete result: %+v %v", result, err)
		}
		return result.Items[0]
	}
	original := call()
	if original.Operation.ID == "" || len(original.Operation.Agents) != 1 {
		t.Fatal("missing delete revision")
	}
	node := agents.agents["local"]
	node.LastApplyStatus = "success"
	node.LastApplyRevision = int(original.Operation.Agents[0].DesiredRevision)
	agents.agents["local"] = node
	if err := svc.Reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if _, found, err := store.GetService(ctx, id); err != nil || found {
		t.Fatal("deletion not finalized")
	}
	replay := func() {
		t.Helper()
		item := call()
		if item.ID != id || item.Operation.ID != original.Operation.ID || item.Service != nil || len(item.Operation.Agents) != 0 {
			t.Fatal("delete replay exposed service details or lost operation identity")
		}
	}
	replay()
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := storage.NewStore(storage.StoreConfig{Driver: "sqlite", DSN: serviceSQLiteTestDSN(root), DataRoot: root, LocalAgentID: "local", TrafficStatsEnabled: true})
	if err != nil {
		t.Fatal(err)
	}
	store = reopened
	svc = newService()
	replay()
	replacement := initial.Service.Service
	replacement.Name = "new-private-name"
	replacement.Entry.FrontendURL = "http://replacement.example"
	if err := store.SaveService(ctx, replacement); err != nil {
		t.Fatal(err)
	}
	before, _, err := store.GetService(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	replay()
	after, found, err := store.GetService(ctx, id)
	if err != nil || !found || !reflect.DeepEqual(before, after) {
		t.Fatal("delete replay modified replacement service")
	}
}

func TestServiceHistoryConcurrentEditors(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite concurrent service edits")
	}
	t.Parallel()
	store, err := newServiceSQLiteStore(t, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	svc := NewServiceService(config.Config{LocalAgentID: "local", EnableLocalAgent: true}, ServiceServiceDeps{
		Store: store, Agents: &scAgents{agents: map[string]AgentSummary{"local": {ID: "local", IsLocal: true, Status: "online"}}},
	})
	ctx := WithSystemMutationPrincipal(context.Background(), "operator")
	input := portInput("local", "", 18342, "127.0.0.1", 22)
	created, err := svc.Create(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	id := created.Service.ID
	version := created.Service.Version
	for _, duplicate := range []bool{true, false} {
		var group sync.WaitGroup
		var results [2]ServiceMutationResult
		var errs [2]error
		for i, name := range []string{"first", "second"} {
			group.Add(1)
			go func() {
				defer group.Done()
				edit := WithServiceVersion(ctx, version)
				if duplicate {
					name = "identical"
					edit, _ = revision.WithMutationContext(edit, revision.MutationContextOptions{IdempotencyScope: "client-a", IdempotencyKey: "concurrent"})
				}
				results[i], errs[i] = svc.Patch(edit, id, ServicePatch{Name: &name})
			}()
		}
		group.Wait()
		if duplicate {
			if errs[0] != nil || errs[1] != nil || results[0].Replayed == results[1].Replayed || results[0].ChangeID != results[1].ChangeID {
				t.Fatalf("duplicate edits: %v %+v", errs, results)
			}
			version = results[0].Service.Version
		} else if !(errs[0] == nil && errors.Is(errs[1], ErrServiceVersionConflict) || errs[1] == nil && errors.Is(errs[0], ErrServiceVersionConflict)) {
			t.Fatalf("competing edits: %v", errs)
		}
	}
	history, err := svc.History(ctx, id)
	if err != nil || len(history.Items) != 3 {
		t.Fatalf("unexpected history: %v %+v", err, history)
	}
	name := history.Items[0].Config.Name
	noop, err := svc.Patch(WithServiceVersion(ctx, history.CurrentVersion), id, ServicePatch{Name: &name})
	if err != nil || noop.Operation != nil || noop.Service.Version != history.CurrentVersion {
		t.Fatalf("no-op edit: %v %+v", err, noop)
	}
}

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

func TestServiceHistoryRefusesChangedCredentialsAndStaleBatch(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite service history")
	}
	t.Parallel()
	store, err := newServiceSQLiteStore(t, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	svc := NewServiceService(config.Config{LocalAgentID: "local", EnableLocalAgent: true}, ServiceServiceDeps{Store: store, Agents: &scAgents{agents: map[string]AgentSummary{"local": {ID: "local", IsLocal: true, Status: "online"}}}})
	ctx := WithSystemMutationPrincipal(context.Background(), "admin")
	input := webInput("local", "", "http://auth-history.example", "http://127.0.0.1:8401")
	input.Options.CustomHeaders = []storage.HTTPHeader{{Name: "Authorization", Value: "revoked"}}
	a, err := svc.Create(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	input.Options.CustomHeaders[0].Value = "rotated"
	newer, err := svc.Update(WithServiceVersion(ctx, a.Service.Version), a.Service.ID, input)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Restore(WithServiceVersion(ctx, newer.Service.Version), a.Service.ID, a.Service.Version); !errors.Is(err, ErrConflict) {
		t.Fatalf("revoked credentials: %v", err)
	}
	b, err := svc.Create(ctx, portInput("local", "", 18939, "127.0.0.1", 22))
	if err != nil {
		t.Fatal(err)
	}
	batchCtx, _ := revision.WithMutationContext(ctx, revision.MutationContextOptions{IdempotencyScope: "panel", IdempotencyKey: "batch-disable"})
	batch := ServiceBatchInput{Action: "disable", IDs: []int{a.Service.ID, b.Service.ID}, Versions: map[int]string{a.Service.ID: a.Service.Version, b.Service.ID: b.Service.Version}}
	result, err := svc.Batch(batchCtx, batch)
	if err != nil || len(result.Items) != 2 || result.Items[0].OK || !result.Items[1].OK {
		t.Fatalf("mixed batch: %v %+v", err, result)
	}
	repeated, err := svc.Batch(batchCtx, batch)
	if err != nil || len(repeated.Items) != 2 || repeated.Items[0].OK || !repeated.Items[1].OK || result.Items[1].Operation.ID != repeated.Items[1].Operation.ID {
		t.Fatalf("repeated batch: %v %+v", err, repeated)
	}
	for _, ids := range [][]int{{a.Service.ID}, {b.Service.ID, a.Service.ID}} {
		changed := ServiceBatchInput{IDs: ids, Action: "disable", Versions: map[int]string{a.Service.ID: newer.Service.Version, b.Service.ID: b.Service.Version}}
		if _, err := svc.Batch(batchCtx, changed); !errors.Is(err, ErrConflict) {
			t.Fatalf("changed batch: %v", err)
		}
	}
	if after, _, err := store.GetService(ctx, a.Service.ID); err != nil || !after.Enabled || after.ConfigVersion != newer.Service.Version {
		t.Fatal("changed batch partially executed")
	}
}

func TestServiceHistoryRejectsRecreatedDependencyAndNoopRestore(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite service history")
	}
	t.Parallel()
	db, err := newServiceSQLiteStore(t, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx := WithSystemMutationPrincipal(context.Background(), "operator")
	svc := NewServiceService(config.Config{LocalAgentID: "local", EnableLocalAgent: true}, ServiceServiceDeps{Store: db, Agents: &scAgents{agents: map[string]AgentSummary{"local": {ID: "local", Status: "online", IsLocal: true}}}})
	id := 1
	profile := []storage.EgressProfileRow{{ID: id, Name: "original", Type: "direct", Enabled: true}}
	if err := db.SaveEgressProfiles(ctx, profile); err != nil {
		t.Fatal(err)
	}
	input := webInput("local", "", "http://restore.example", "http://127.0.0.1:9000")
	input.EgressProfileID = &id
	initial, err := svc.Create(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	sid := initial.Service.ID
	checked, err := svc.Patch(WithServiceVersion(ctx, initial.Service.Version), sid, ServicePatch{ClientCheck: &ServiceClientCheckInput{Confirmed: true, Note: "private-note"}})
	if err != nil {
		t.Fatal(err)
	}
	reject := func(version, reason string) {
		t.Helper()
		history, err := svc.History(ctx, sid)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(history)
		if strings.Contains(string(raw), "private-note") {
			t.Fatal("client note leaked")
		}
		item := history.Items[len(history.Items)-1]
		if item.Restorable || item.Reason != reason {
			t.Fatalf("incorrect reason: %+v", item)
		}
		write := WithServiceVersion(ctx, version)
		if _, err := svc.PreviewRestore(write, sid, item.Version); !errors.Is(err, ErrConflict) {
			t.Fatalf("preview: %v", err)
		}
		if _, err := svc.Restore(write, sid, item.Version); !errors.Is(err, ErrConflict) {
			t.Fatalf("restore: %v", err)
		}
		if after, _, err := db.GetService(ctx, sid); err != nil || after.ConfigVersion != version {
			t.Fatal("rejected restore mutated service")
		}
	}
	reject(checked.Service.Version, "no_restorable_changes")
	input.EgressProfileID = nil
	direct, err := svc.Update(WithServiceVersion(ctx, checked.Service.Version), sid, input)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SaveEgressProfiles(ctx, profile); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.PreviewRestore(WithServiceVersion(ctx, direct.Service.Version), sid, initial.Service.Version); err != nil {
		t.Fatal(err)
	}
	if err := db.SaveEgressProfiles(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if err := db.SaveEgressProfiles(ctx, profile); err != nil {
		t.Fatal(err)
	}
	reject(direct.Service.Version, "dependency_changed")
}
