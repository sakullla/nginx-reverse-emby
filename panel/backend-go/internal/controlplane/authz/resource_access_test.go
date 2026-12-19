package authz_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	"gorm.io/gorm"
)

// bindingStore serves resource bindings from memory and counts the reads.
// Only the binding reads are implemented; anything else panics.
type bindingStore struct {
	authz.Store
	rows       []storage.ResourceBindingRow
	singleRead int
	batchReads int
	batchKinds [][]string
}

func (s *bindingStore) GetResourceBinding(_ context.Context, kind, id string) (storage.ResourceBindingRow, error) {
	s.singleRead++
	for _, row := range s.rows {
		if row.ResourceKind == kind && row.ResourceID == id {
			return row, nil
		}
	}
	return storage.ResourceBindingRow{}, gorm.ErrRecordNotFound
}

// batchBindingStore adds the batch read of storage.GormStore.
type batchBindingStore struct {
	*bindingStore
}

func (s batchBindingStore) ListResourceBindingsForKinds(_ context.Context, kinds []string) ([]storage.ResourceBindingRow, error) {
	s.batchReads++
	s.batchKinds = append(s.batchKinds, append([]string(nil), kinds...))
	out := []storage.ResourceBindingRow{}
	for _, row := range s.rows {
		for _, kind := range kinds {
			if row.ResourceKind == kind {
				out = append(out, row)
			}
		}
	}
	return out, nil
}

func resourceAccessFixtureRows() []storage.ResourceBindingRow {
	bind := func(kind, id, group string) storage.ResourceBindingRow {
		return storage.ResourceBindingRow{ID: kind + "/" + id, ResourceKind: kind, ResourceID: id, ResourceGroupID: group}
	}
	return []storage.ResourceBindingRow{
		bind("agent", "seen", "team"),
		bind("agent", "hidden", "other"),
		bind("agent", "default-bound", authz.DefaultResourceGroup),
		// Explicit rule bindings win over their agent.
		bind("http_rule", "hidden:1", "team"),
		bind("http_rule", "seen:2", "other"),
		bind("l4_rule", "hidden:3", "team"),
		bind("relay_listener", "seen:4", "other"),
		bind("certificate", "7", "team"),
		bind("certificate", "8", "other"),
		bind("egress_profile", "3", "other"),
	}
}

// resourceAccessProbes covers explicit bindings, the agent fallback of
// rules and listeners (including malformed and space-padded ids) and the
// default-group fallback of every kind.
func resourceAccessProbes() [][2]string {
	probes := [][2]string{}
	for _, agent := range []string{"seen", "hidden", "default-bound", "unbound", " seen ", ""} {
		probes = append(probes, [2]string{"agent", agent})
		for index, kind := range []string{"http_rule", "l4_rule", "relay_listener"} {
			probes = append(probes, [2]string{kind, fmt.Sprintf("%s:%d", agent, index+1)})
		}
	}
	for _, id := range []string{"hidden:1", "seen:2", "hidden:3", "seen:4", "seen", "no-colon", ":5"} {
		for _, kind := range []string{"http_rule", "l4_rule", "relay_listener"} {
			probes = append(probes, [2]string{kind, id})
		}
	}
	for _, id := range []string{"7", "8", "9"} {
		probes = append(probes, [2]string{"certificate", id})
	}
	probes = append(probes, [2]string{"egress_profile", "3"}, [2]string{"egress_profile", "4"})
	return probes
}

func resourceAccessActors() map[string]authz.Actor {
	return map[string]authz.Actor{
		"team":             {ID: "u1", Permissions: []string{authz.PermissionResourceRead}, VisibleResourceGroups: []string{"team"}},
		"team and default": {ID: "u2", Permissions: []string{authz.PermissionResourceRead}, VisibleResourceGroups: []string{"team", authz.DefaultResourceGroup}},
		"no group":         {ID: "u3", Permissions: []string{authz.PermissionResourceRead}},
		"administrator":    {ID: "u4", Permissions: []string{authz.PermissionAll}},
		"bootstrap":        {ID: "bootstrap", Bootstrap: true},
	}
}

// The batched checks answer exactly as CanAccessResource, with one binding
// read per list instead of one or two per resource.
func TestResourceAccessMatchesCanAccessResource(t *testing.T) {
	ctx := context.Background()
	kinds := []string{"agent", "http_rule", "l4_rule", "relay_listener", "certificate", "egress_profile"}
	for name, actor := range resourceAccessActors() {
		t.Run(name, func(t *testing.T) {
			reference := &bindingStore{rows: resourceAccessFixtureRows()}
			referenceManager := authz.NewManager(reference, authz.Options{})
			batched := batchBindingStore{&bindingStore{rows: resourceAccessFixtureRows()}}
			batchedManager := authz.NewManager(batched, authz.Options{})
			access, err := batchedManager.ResourceAccess(ctx, actor, kinds...)
			if err != nil {
				t.Fatalf("ResourceAccess: %v", err)
			}
			for _, probe := range resourceAccessProbes() {
				want, err := referenceManager.CanAccessResource(ctx, actor, probe[0], probe[1])
				if err != nil {
					t.Fatalf("CanAccessResource(%q, %q): %v", probe[0], probe[1], err)
				}
				got, err := access.CanAccess(ctx, probe[0], probe[1])
				if err != nil {
					t.Fatalf("CanAccess(%q, %q): %v", probe[0], probe[1], err)
				}
				if got != want {
					t.Errorf("%s %q: batched %v, CanAccessResource %v", probe[0], probe[1], got, want)
				}
			}
			if batched.singleRead != 0 {
				t.Errorf("batched checks issued %d single binding reads", batched.singleRead)
			}
			wantBatch := 1
			if actor.Has(authz.PermissionAll) {
				wantBatch = 0
			}
			if batched.batchReads != wantBatch {
				t.Errorf("batch reads = %d, want %d", batched.batchReads, wantBatch)
			}
		})
	}
}

// Rules and listeners load their agents' bindings in the same read; kinds
// outside the prepared set are still answered (per resource).
func TestResourceAccessLoadsAgentBindingsAndFallsBackForOtherKinds(t *testing.T) {
	ctx := context.Background()
	store := batchBindingStore{&bindingStore{rows: resourceAccessFixtureRows()}}
	manager := authz.NewManager(store, authz.Options{})
	actor := resourceAccessActors()["team"]
	access, err := manager.ResourceAccess(ctx, actor, "relay_listener")
	if err != nil {
		t.Fatalf("ResourceAccess: %v", err)
	}
	if len(store.batchKinds) != 1 || fmt.Sprint(store.batchKinds[0]) != "[relay_listener agent]" {
		t.Fatalf("batch kinds = %v", store.batchKinds)
	}
	for id, want := range map[string]bool{"seen:9": true, "hidden:9": false, "seen:4": false, "unbound:1": false} {
		if got, err := access.CanAccess(ctx, "relay_listener", id); err != nil || got != want {
			t.Errorf("relay_listener %q = %v, %v; want %v", id, got, err, want)
		}
	}
	if store.singleRead != 0 {
		t.Fatalf("single reads = %d", store.singleRead)
	}
	if got, err := access.CanAccess(ctx, "certificate", "7"); err != nil || !got {
		t.Fatalf("certificate outside the prepared kinds = %v, %v", got, err)
	}
	if store.singleRead != 1 {
		t.Fatalf("single reads after an unprepared kind = %d", store.singleRead)
	}

	// Without the batch read every check is a CanAccessResource.
	plain := &bindingStore{rows: resourceAccessFixtureRows()}
	plainAccess, err := authz.NewManager(plain, authz.Options{}).ResourceAccess(ctx, actor, "agent")
	if err != nil {
		t.Fatalf("ResourceAccess without batch read: %v", err)
	}
	if got, err := plainAccess.CanAccess(ctx, "agent", "seen"); err != nil || !got || plain.singleRead != 1 {
		t.Fatalf("plain store check = %v, %v, reads %d", got, err, plain.singleRead)
	}
}
