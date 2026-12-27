package http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/pluginhost"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

const pluginUIPageCSP = "default-src 'self'; script-src 'self'; style-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

const (
	nreActorHeader         = pluginsdk.HeaderPluginActor
	nreCanWriteHeader      = pluginsdk.HeaderPluginCanWrite
	nreResourceGroupHeader = pluginsdk.HeaderPluginResourceGroup
	panelSessionActor      = "panel/admin"
)

func (d Dependencies) integratedWAFUI(r *http.Request) bool {
	catalog, ok := d.PluginService.(interface {
		IntegratedWAFUI(context.Context) (bool, error)
	})
	if !ok {
		return false
	}
	merged, err := catalog.IntegratedWAFUI(r.Context())
	return err == nil && merged
}

func (d Dependencies) handlePluginUIRoutes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		writeJSON(w, http.StatusMethodNotAllowed, errorPayload("method not allowed"))
		return
	}
	routes := pluginhost.ListUIRoutes()
	if catalog, ok := d.PluginService.(PluginUICatalogAPI); ok {
		declared, err := catalog.DeclaredUIRoutes(r.Context())
		if err != nil {
			writePluginError(w, err)
			return
		}
		routes = service.MergePluginUIRoutes(routes, declared)
	}
	isLegacy := func(route pluginhost.UIRoute) bool { return route.ID == "ip-policy" && route.PluginID == "ip-policy" }
	if slices.ContainsFunc(routes, isLegacy) && d.integratedWAFUI(r) {
		routes = slices.DeleteFunc(slices.Clone(routes), isLegacy)
	}
	writeJSON(w, http.StatusOK, map[string]any{"routes": routes})
}

func (d Dependencies) handlePluginResourceGroups(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		writeJSON(w, http.StatusMethodNotAllowed, errorPayload("method not allowed"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"groups": pluginhost.ListResourceGroups()})
}

func (d Dependencies) handlePluginUI(w http.ResponseWriter, r *http.Request) {
	routeID, suffix := pluginhost.SplitPluginUIPath(r.URL.Path)
	if routeID == "" {
		writeJSON(w, http.StatusNotFound, errorPayload("plugin UI was not found"))
		return
	}
	if routeID == "ip-policy" && d.integratedWAFUI(r) {
		if (r.Method == http.MethodGet || r.Method == http.MethodHead) && (suffix == "" || suffix == "/" || suffix == "/index.html") {
			query := url.Values{"view": {"ip"}}
			for _, key := range []string{"agent_id", "node_id"} {
				if id := r.URL.Query().Get(key); id != "" && len(id) <= 128 {
					query.Set(key, id)
				}
			}
			http.Redirect(w, r, pluginhost.UIHref("waf")+"?"+query.Encode(), http.StatusTemporaryRedirect)
			return
		}
		// Never replay old management requests against another plugin.
		writeJSON(w, http.StatusGone, errorPayload("IP access control moved to WAF"))
		return
	}
	if suffix == "" {
		http.Redirect(w, r, r.URL.Path+"/", http.StatusTemporaryRedirect)
		return
	}
	handler, group, owner, instance, generation, ok := pluginhost.LookupRuntimeUI(routeID)
	if !ok {
		if d.serveDeclaredPluginUIAsset(w, r, routeID, suffix) {
			return
		}
		writeJSON(w, http.StatusServiceUnavailable, errorPayload(routeID+" plugin is unavailable"))
		return
	}

	forward := r.Clone(r.Context())
	forward.URL.Path = suffix
	if r.URL.RawPath != "" {
		_, rawSuffix := pluginhost.SplitPluginUIPath(r.URL.RawPath)
		if rawSuffix != "" {
			forward.URL.RawPath = rawSuffix
		}
	}
	for _, key := range []string{"X-NRE-Listener-Grant", "X-NRE-Listener-ID", "X-NRE-Listener-Certificate-Domain", "X-NRE-Agent", nreResourceGroupHeader, nreActorHeader, nreCanWriteHeader} {
		forward.Header.Del(key)
	}
	projectedActor, canWrite := d.pluginUIIdentityHeaders(r)
	forward.Header.Set(nreActorHeader, projectedActor)
	forward.Header.Set(nreCanWriteHeader, strconv.FormatBool(canWrite))
	if agentID := strings.TrimSpace(r.URL.Query().Get("agent_id")); agentID != "" {
		forward.Header.Set("X-NRE-Agent", agentID)
	}
	if group.Ref != "" {
		forward.Header.Set(nreResourceGroupHeader, group.Ref)
	}
	if routeID == "waf" && owner == routeID && instance != "" && generation != "" &&
		(r.Method == http.MethodGet || r.Method == http.MethodHead) && suffix == "/api/ip/state" {
		if api, ok := d.PluginCapabilityService.(wafEntryOptionsAPI); ok &&
			!prepareWAFEntryRead(w, forward, instance, generation, api) {
			return
		}
	}
	if routeID == storage.ListenerCertificatePlugin && owner == routeID && instance != "" && generation != "" {
		if api, ok := d.PluginCapabilityService.(pluginListenerCertificateAPI); ok {
			done, release := d.preparePluginListenerCertificate(w, forward, suffix, instance, generation, api)
			if release != nil {
				defer release()
			}
			if done {
				return
			}
		}
	}
	handler.ServeHTTP(w, forward)
}

type wafEntryOptionsAPI interface {
	AuthorizeWAFEntryRead(context.Context, authz.Actor, string, string, pluginsdk.PolicyEntryTarget) error
	WAFEntryOptions(context.Context, authz.Actor, string, string, string, string) (service.WAFEntryOptions, error)
}

// The target list and selected detail must use the same resource scope. The
// generic policy RPC has no panel actor, so scope its inputs before forwarding.
func prepareWAFEntryRead(w http.ResponseWriter, r *http.Request, instance, generation string, api wafEntryOptionsAPI) bool {
	w.Header().Set("Cache-Control", "no-store")
	actor, ok := actorFromRequest(r)
	if !ok {
		writeAccessError(w, authz.ErrUnauthorized)
		return false
	}
	query := r.URL.Query()
	restricted := !actor.Has(authz.PermissionAll)
	var err error
	switch query.Get("section") {
	case "entries":
		if !restricted && query.Get("projection") != "targets" {
			return true
		}
		var options service.WAFEntryOptions
		options, err = api.WAFEntryOptions(r.Context(), actor, instance, generation, query.Get("node_id"), query.Get("after"))
		if err == nil {
			writeJSON(w, http.StatusOK, options)
			return false
		}
	case "entry":
		entry := pluginsdk.PolicyEntryTarget{
			NodeID: query.Get("node_id"), Kind: query.Get("entry_kind"),
			ID: query.Get("entry_id"), Token: query.Get("entry_token"),
		}
		err = api.AuthorizeWAFEntryRead(r.Context(), actor, instance, generation, entry)
	default:
		if restricted {
			// The legacy aggregate may otherwise include every entry and its
			// raw overlay. Scoped selectors load these through the paths above.
			query.Set("include_entries", "false")
			query.Del("entry_token")
			r.URL.RawQuery = query.Encode()
		}
	}
	if err == nil {
		return true
	}
	if errors.Is(err, authz.ErrForbidden) || errors.Is(err, authz.ErrUnauthorized) {
		writeAccessError(w, err)
	} else {
		writePluginError(w, err)
	}
	return false
}

func (d Dependencies) pluginUIIdentityHeaders(r *http.Request) (string, bool) {
	actor, authenticated := actorFromRequest(r)
	if !authenticated {
		return panelSessionActor, false
	}
	if actor.Bootstrap {
		return panelSessionActor, true
	}
	projected := panelSessionActor
	identity := strings.TrimSpace(actor.Username)
	if identity == "" {
		identity = strings.TrimSpace(actor.ID)
	}
	identity = strings.NewReplacer("\r", "", "\n", "", "\x00", "").Replace(identity)
	if identity != "" {
		projected = "panel/" + identity
	}
	canWrite := actor.Has(authz.PermissionSystemAdmin)
	return projected, canWrite
}

func isPluginUIPage(path string) bool {
	routeID, suffix := pluginhost.SplitPluginUIPath(path)
	if routeID == "" {
		return false
	}
	return !strings.Contains(suffix, "/api/")
}

func (d Dependencies) serveDeclaredPluginUIAsset(w http.ResponseWriter, r *http.Request, routeID, suffix string) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	catalog, ok := d.PluginService.(PluginUICatalogAPI)
	if !ok {
		return false
	}
	name, data, err := catalog.OpenUIAsset(r.Context(), routeID, suffix)
	if err != nil {
		if errors.Is(err, service.ErrPluginUIAssetNotFound) || errors.Is(err, service.ErrPluginNotInstalled) {
			return false
		}
		writePluginError(w, err)
		return true
	}
	w.Header().Set("Content-Type", service.PluginUIAssetContentType(name))
	w.Header().Set("Content-Security-Policy", pluginUIPageCSP)
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(data)
	}
	return true
}

type pluginListenerCertificateAPI interface {
	ListenerCertificateCatalog(context.Context, authz.Actor, string, string, string) ([]storage.PublicCertificateProjection, error)
	BeginListenerCertificateGrant(context.Context, authz.Actor, string, string, string, string, int) (string, storage.ListenerCertificateRef, func(), error)
}

func (d Dependencies) preparePluginListenerCertificate(w http.ResponseWriter, r *http.Request, suffix, instance, generation string, api pluginListenerCertificateAPI) (bool, func()) {
	queryAgent := strings.TrimSpace(r.URL.Query().Get("agent_id"))
	actor, authenticated := actorFromRequest(r)
	if suffix == "/api/public-certificates" && r.Method == http.MethodGet && queryAgent != "" && r.URL.Query().Get("listener_binding") == "1" {
		if !authenticated {
			writeAccessError(w, authz.ErrUnauthorized)
			return true, nil
		}
		rows, err := api.ListenerCertificateCatalog(r.Context(), actor, instance, generation, queryAgent)
		if err != nil {
			writePluginError(w, err)
			return true, nil
		}
		writeJSON(w, http.StatusOK, map[string]any{"ready": true, "certificates": rows})
		return true, nil
	}
	if r.Method != http.MethodPost {
		return false, nil
	}
	deleteID := ""
	if suffix != "/api/listens" {
		path, ok := strings.CutPrefix(suffix, "/api/listens/")
		id, okDelete := strings.CutSuffix(path, "/delete")
		if !ok || !okDelete || id == "" || strings.Contains(id, "/") {
			return false, nil
		}
		deleteID = id
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		writeJSON(w, http.StatusRequestEntityTooLarge, errorPayload("listener request is too large"))
		return true, nil
	}
	r.Body = io.NopCloser(bytes.NewReader(data))
	var input struct {
		AgentID       string `json:"agent_id"`
		Protocol      string `json:"protocol"`
		CertificateID int    `json:"certificate_id"`
	}
	if len(data) > 0 && json.Unmarshal(data, &input) != nil {
		writeJSON(w, http.StatusBadRequest, errorPayload("invalid listener request"))
		return true, nil
	}
	if deleteID == "" && (!strings.EqualFold(strings.TrimSpace(input.Protocol), "anytls") || input.CertificateID <= 0) {
		return false, nil
	}
	if !authenticated {
		writeAccessError(w, authz.ErrUnauthorized)
		return true, nil
	}
	agent := strings.TrimSpace(input.AgentID)
	if agent == "" {
		agent = queryAgent
	}
	if queryAgent != "" && queryAgent != agent {
		writeAccessError(w, authz.ErrForbidden)
		return true, nil
	}
	token, ref, release, err := api.BeginListenerCertificateGrant(r.Context(), actor, instance, generation, agent, deleteID, input.CertificateID)
	if err != nil {
		writePluginError(w, err)
		return true, release
	}
	if token != "" {
		r.Header.Set("X-NRE-Listener-Grant", token)
		r.Header.Set("X-NRE-Listener-ID", ref.ID)
		r.Header.Set("X-NRE-Listener-Certificate-Domain", ref.Domain)
	}
	return false, release
}
