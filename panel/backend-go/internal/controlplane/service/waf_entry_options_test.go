//go:build !fast && !integration

package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/pluginhost"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	sdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

type entryOptionsRuntime struct {
	PluginCapabilityRuntime
	caller pluginhost.Candidate
	active string
}

func (r *entryOptionsRuntime) activeUICaller(id, generation string) (pluginhost.Candidate, bool) {
	return r.caller, r.caller.InstanceID == id && r.caller.Identity.Generation == generation
}
func (r *entryOptionsRuntime) ActiveGeneration(id string) (string, bool) {
	return r.active, r.caller.InstanceID == id
}

type entryOptionsAuthorizer struct {
	*authz.Manager
	denied string
}

func (a entryOptionsAuthorizer) AuthorizeResource(ctx context.Context, actor authz.Actor, permission, kind, id string) error {
	if kind == "http_rule" || kind == "l4_rule" {
		return a.Manager.AuthorizeResource(ctx, actor, permission, kind, id)
	}
	if permission != authz.PermissionResourceRead || actor.ID != "viewer" || id == a.denied || (kind != "agent" && kind != "plugin_instance") {
		return authz.ErrForbidden
	}
	return nil
}

func TestWAFEntryOptionsPaginateWithinAuthorizedNode(t *testing.T) {
	m, c := newPolicyConsumptionFixtureFor(t, "waf", "waf-default")
	ctx := t.Context()
	store := m.datasets.store
	if err := store.PromotePluginRuntime(ctx, c.InstanceID, c.Identity.Generation, 111, "fixture"); err != nil {
		t.Fatal(err)
	}
	runtime := &entryOptionsRuntime{caller: c, active: c.Identity.Generation}
	m.runtime = runtime
	authorizer := authz.NewManager(store, authz.Options{})
	m.resourceAuthorizer = entryOptionsAuthorizer{Manager: authorizer}
	viewer := authz.Actor{ID: "viewer", VisibleResourceGroups: []string{c.ResourceGroupID}, Permissions: []string{authz.PermissionResourceRead}}
	if err := store.SaveAgent(ctx, storage.AgentRow{ID: "a-first", Name: "first", CapabilitiesJSON: `["service_snapshot_v2"]`}); err != nil {
		t.Fatal(err)
	}
	for nodeIndex, node := range []string{"local", "a-first"} {
		rows := make([]storage.HTTPRuleRow, sdk.PolicyControlListMaxEntries+3)
		for i := range rows {
			rows[i] = testHTTPWAFRuleRow(i+1+nodeIndex*100, node, "")
			rows[i].FrontendURL = fmt.Sprintf("https://%s-%d.example", node, i)
		}
		if err := store.SeedHTTPRuleServices(ctx, node, rows); err != nil {
			t.Fatal(err)
		}
	}
	list := func(actor authz.Actor, node, cursor string) (WAFEntryOptions, error) {
		return m.WAFEntryOptions(ctx, actor, c.InstanceID, c.Identity.Generation, node, cursor)
	}
	first, err := list(viewer, "local", "")
	if err != nil || !first.Ready || len(first.Entries) != sdk.PolicyControlListMaxEntries || first.Next == "" {
		t.Fatalf("first n=%d next=%s err=%v", len(first.Entries), first.Next, err)
	}
	second, err := list(viewer, "local", first.Next)
	if err != nil || !second.Ready || len(second.Entries) != 3 || second.Next != "" {
		t.Fatalf("second %+v err=%v", second, err)
	}
	seen := map[int]bool{}
	for _, page := range []WAFEntryOptions{first, second} {
		data, _ := json.Marshal(page)
		t.Logf("page targets=%d bytes=%d", len(page.Entries), len(data))
		for _, item := range page.Entries {
			entry := item.Entry
			id, err := strconv.Atoi(entry.ID)
			if err != nil || id < 1 || id > 67 || seen[id] || entry.NodeID != "local" || !strings.HasPrefix(item.Label, "HTTP · https://local-") || entry.Token == "" || entry.Validate() != nil {
				t.Fatalf("unexpected entry %+v", entry)
			}
			seen[id] = true
		}
	}
	last := second.Entries[2].Entry
	detail := func() error {
		return m.AuthorizeWAFEntryRead(ctx, viewer, c.InstanceID, c.Identity.Generation, last)
	}
	if err := detail(); err != nil {
		t.Fatalf("last-page detail: %v", err)
	}
	_, err = m.managePolicyControl(ctx, c, sdk.HostRuntimeCall{}, sdk.PolicyControlRequest{Action: sdk.PolicyControlInspect, Stage: sdk.PolicyStageIdentity{Kind: "ip", PolicyID: c.InstanceID}, Entry: &last})
	if err != nil {
		t.Fatalf("unable to inspect entry on last page: %v", err)
	}
	if err := store.PutPluginInstanceConfigJSON(ctx, c.InstanceID, json.RawMessage(`{"ip_disabled":true}`)); err != nil {
		t.Fatal(err)
	}
	if page, err := list(viewer, "local", first.Next); err != nil || len(page.Entries) != 3 {
		t.Fatalf("inactive rules should remain accessible: %+v %v", page, err)
	}
	if err := store.BindResource(ctx, storage.ResourceBindingRow{ID: "hide-entry", ResourceKind: "http_rule", ResourceID: "local:" + last.ID, ResourceGroupID: "hidden"}); err != nil {
		t.Fatal(err)
	}
	if err := detail(); !errors.Is(err, authz.ErrForbidden) {
		t.Fatalf("entry access was revoked after selection: %v", err)
	}
	page, err := list(viewer, "local", first.Next)
	if err != nil || len(page.Entries) != 2 {
		t.Fatalf("restricted list: %+v %v", page, err)
	}
	for _, item := range page.Entries {
		if item.Entry == last {
			t.Fatal("out-of-group entry leaked")
		}
	}
	if _, err := list(viewer, "local", "bogus/123"); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("invalid cursor: %v", err)
	}
	for _, tc := range []struct {
		node, denied string
		actor        authz.Actor
	}{
		{"missing", "", viewer}, {"local", "local", viewer}, {"local", c.InstanceID, viewer}, {"local", "", authz.Actor{ID: "viewer", VisibleResourceGroups: []string{"other"}}},
	} {
		m.resourceAuthorizer = entryOptionsAuthorizer{Manager: authorizer, denied: tc.denied}
		if page, err := list(tc.actor, tc.node, ""); !errors.Is(err, authz.ErrForbidden) || len(page.Entries) != 0 {
			t.Fatalf("denied %+v got %+v %v", tc, page, err)
		}
	}
	m.resourceAuthorizer = entryOptionsAuthorizer{Manager: authorizer}
	runtime.caller.Grants = nil
	if _, err := list(viewer, "local", ""); !errors.Is(err, authz.ErrForbidden) {
		t.Fatalf("missing live grant: %v", err)
	}
	runtime.caller = c
	runtime.active = "other"
	if page, err := list(viewer, "local", ""); !errors.Is(err, storage.ErrPluginConflict) || len(page.Entries) != 0 {
		t.Fatalf("stale generation: %v", err)
	}
}

func TestWAFEntryOptionsNamePublicEndpointsOnly(t *testing.T) {
	rows := storage.ServiceRuntimeRows{
		HTTPRules: []storage.HTTPRuleRow{{FrontendURL: "https://user:pass@example.test/music?token=sensitive#test"}},
		L4Rules:   []storage.L4RuleRow{{Name: "Media", Protocol: "tcp", ListenHost: "2001:db8::1", ListenPort: 8000, ListenPortEnd: 8003}},
	}
	if name := entryOptionLabel(rows, sdk.PolicyEntryHTTP, 0); name != "HTTP · https://example.test/music" {
		t.Fatalf("HTTP name = %q", name)
	}
	if name := entryOptionLabel(rows, sdk.PolicyEntryTCP, 0); name != "TCP · Media · [2001:db8::1]:8000-8003" {
		t.Fatalf("port name = %q", name)
	}
}
