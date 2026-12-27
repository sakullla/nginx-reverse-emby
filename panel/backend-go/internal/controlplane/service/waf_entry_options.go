package service

import (
	"context"
	"errors"
	"net"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/pluginhost"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	sdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

type policyEntryPage struct {
	node   string
	after  sdk.PolicyEntryTarget
	more   bool
	access *authz.ResourceAccess
	labels map[sdk.PolicyEntryTarget]string
}

type entryResourceReader interface {
	ResourceAccess(context.Context, authz.Actor, ...string) (*authz.ResourceAccess, error)
}

func (p *policyEntryPage) visible(ctx context.Context, entry sdk.PolicyEntryTarget) (bool, error) {
	if p.access == nil {
		return true, nil
	}
	kind, id := wafEntryResource(entry)
	return p.access.CanAccess(ctx, kind, id)
}

func wafEntryResource(entry sdk.PolicyEntryTarget) (string, string) {
	switch entry.Kind {
	case sdk.PolicyEntryHTTP:
		return "http_rule", entry.NodeID + ":" + entry.ID
	case sdk.PolicyEntryTCP, sdk.PolicyEntryUDP:
		return "l4_rule", entry.NodeID + ":" + entry.ID
	default:
		return "plugin_instance", entry.ID
	}
}

// Show the public endpoint, without credentials, query values or backends.
func entryOptionLabel(rows storage.ServiceRuntimeRows, kind string, index int) string {
	switch kind {
	case sdk.PolicyEntryHTTP:
		u, err := url.Parse(rows.HTTPRules[index].FrontendURL)
		if err != nil || u.Host == "" {
			return ""
		}
		return "HTTP · " + u.Scheme + "://" + u.Host + u.EscapedPath()
	case sdk.PolicyEntryTCP, sdk.PolicyEntryUDP:
		row := rows.L4Rules[index]
		host := strings.TrimSpace(row.ListenHost)
		if host == "" {
			host = "0.0.0.0"
		}
		port := strconv.Itoa(row.ListenPort)
		if row.ListenPortEnd > row.ListenPort {
			port += "-" + strconv.Itoa(row.ListenPortEnd)
		}
		name := strings.TrimSpace(row.Name)
		if name != "" {
			name += " · "
		}
		return strings.ToUpper(row.Protocol) + " · " + name + net.JoinHostPort(strings.Trim(host, "[]"), port)
	}
	return ""
}

func (p *policyEntryPage) includes(entry sdk.PolicyEntryTarget) bool {
	return entry.NodeID == p.node && (entry.Kind > p.after.Kind || (entry.Kind == p.after.Kind && entry.ID > p.after.ID))
}

type WAFEntryOption struct {
	Entry sdk.PolicyEntryTarget `json:"entry"`
	Label string                `json:"label,omitempty"`
}

type WAFEntryOptions struct {
	Ready   bool             `json:"ready"`
	Entries []WAFEntryOption `json:"entries"`
	Next    string           `json:"next,omitempty"`
}

type uiCallerRuntime interface {
	activeUICaller(instance, generation string) (pluginhost.Candidate, bool)
}

func (m *PluginCapabilityManager) wafEntryCaller(ctx context.Context, actor authz.Actor, instance, generation, node string) (pluginhost.Candidate, error) {
	if actor.ID == "" || m.runtime == nil || m.resourceAuthorizer == nil {
		return pluginhost.Candidate{}, authz.ErrForbidden
	}
	source, ok := m.runtime.(uiCallerRuntime)
	if !ok {
		return pluginhost.Candidate{}, errPluginHostUnavailable
	}
	c, ok := source.activeUICaller(instance, generation)
	if !ok || c.Identity.PluginID != "waf" || c.InstanceID != instance || c.Identity.Generation != generation || !actor.CanAccessGroup(c.ResourceGroupID) || !slices.Contains(c.Grants, sdk.PermissionPolicyControl) {
		return pluginhost.Candidate{}, authz.ErrForbidden
	}
	if !actor.Bootstrap {
		for _, resource := range [][2]string{{"plugin_instance", instance}, {"agent", node}} {
			if err := m.resourceAuthorizer.AuthorizeResource(ctx, actor, authz.PermissionResourceRead, resource[0], resource[1]); err != nil {
				return pluginhost.Candidate{}, err
			}
		}
	}
	return c, nil
}

// AuthorizeWAFEntryRead rechecks the viewer's resource scope at selection time.
// The subsequent policy.control inspect resolves the current incarnation and
// stage, independently of any page or token previously seen by this viewer.
func (m *PluginCapabilityManager) AuthorizeWAFEntryRead(ctx context.Context, actor authz.Actor, instance, generation string, entry sdk.PolicyEntryTarget) error {
	if entry.Token == "" || entry.Validate() != nil {
		return ErrInvalidArgument
	}
	if _, err := m.wafEntryCaller(ctx, actor, instance, generation, entry.NodeID); err != nil {
		return err
	}
	if !actor.Bootstrap {
		kind, id := wafEntryResource(entry)
		if err := m.resourceAuthorizer.AuthorizeResource(ctx, actor, authz.PermissionResourceRead, kind, id); err != nil {
			return err
		}
	}
	if active, ok := m.runtime.ActiveGeneration(instance); !ok || active != generation {
		return storage.ErrPluginConflict
	}
	return nil
}

// WAFEntryOptions is a read-only projection for the active WAF route. The
// SDK's global list has no node filter or cursor, so a large first node can
// consume the entire 64-entry budget. Each page uses the same SDK authority
// and stage resolution as policy.control. Selection and mutation still use
// the original RPC and must validate the current target and incarnation.
func (m *PluginCapabilityManager) WAFEntryOptions(ctx context.Context, actor authz.Actor, instance, generation, node, after string) (WAFEntryOptions, error) {
	var result WAFEntryOptions
	page := policyEntryPage{node: node, labels: make(map[sdk.PolicyEntryTarget]string)}
	if sdk.ValidatePolicyIdentity(node) != nil {
		return result, ErrInvalidArgument
	}
	if after != "" {
		kind, id, ok := strings.Cut(after, "/")
		page.after = sdk.PolicyEntryTarget{NodeID: node, Kind: kind, ID: id}
		if !ok || page.after.Validate() != nil {
			return result, ErrInvalidArgument
		}
	}
	c, err := m.wafEntryCaller(ctx, actor, instance, generation, node)
	if err != nil {
		return result, err
	}
	if !actor.Has(authz.PermissionAll) {
		reader, ok := m.resourceAuthorizer.(entryResourceReader)
		if !ok {
			return result, authz.ErrForbidden
		}
		access, err := reader.ResourceAccess(ctx, actor, "http_rule", "l4_rule", "plugin_instance")
		if err != nil {
			return result, err
		}
		if access == nil {
			return result, authz.ErrForbidden
		}
		page.access = access
	}
	store, ok := m.store.(*storage.GormStore)
	if !ok {
		return result, errPluginHostUnavailable
	}
	request := sdk.PolicyControlRequest{Action: sdk.PolicyControlListEntries, InstanceID: instance, Stage: sdk.PolicyStageIdentity{Kind: "ip", PolicyID: instance}}
	err = store.PluginReadTransaction(ctx, func(tx *storage.GormStore) error {
		authority, _, err := m.policyPageAuthority(ctx, tx, c, request, false, &page)
		if err != nil {
			return err
		}
		result.Entries = make([]WAFEntryOption, len(authority.Entries))
		for i, entry := range authority.Entries {
			result.Entries[i] = WAFEntryOption{Entry: entry, Label: page.labels[entry]}
		}
		if page.more {
			last := authority.Entries[len(authority.Entries)-1]
			result.Next = last.Kind + "/" + last.ID
		}
		return nil
	})
	if errors.Is(err, errPluginHostDenied) {
		return WAFEntryOptions{}, authz.ErrForbidden
	}
	if err != nil {
		return WAFEntryOptions{}, err
	}
	if active, ok := m.runtime.ActiveGeneration(instance); !ok || active != generation {
		return WAFEntryOptions{}, storage.ErrPluginConflict
	}
	result.Ready = true
	return result, nil
}
