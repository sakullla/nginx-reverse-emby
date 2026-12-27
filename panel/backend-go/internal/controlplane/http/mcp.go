package http

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	m "github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/mcpserver"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

type mcpBackend struct {
	d           Dependencies
	mu          sync.Mutex
	running     map[string][]service.TaskRecord
	opsInFlight sync.Map
}

func (d *Dependencies) mountMCP(mux *http.ServeMux) {
	store, ok := d.AuditStore.(*storage.GormStore)
	if !ok || d.AccessManager == nil || d.ServiceService == nil {
		return
	}
	server, err := store.NewMCPServer(&mcpBackend{d: *d, running: make(map[string][]service.TaskRecord)})
	if err != nil {
		// Failure of optional MCP storage must not take down the control plane.
		mux.HandleFunc("/mcp", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) })
		return
	}
	server.TrustedHTTPS = func(r *http.Request) bool {
		return d.Config.TrustForwardedHeaders && strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
	}
	if emitter, ok := d.AlertService.(service.AlertEmitter); ok {
		server.OnLifecycleEvent = func(evt m.LifecycleEvent) {
			emitMCPLifecycleAlert(emitter, evt)
		}
	}
	if target, ok := d.TelegramBotService.(interface {
		SetMCPController(service.TelegramMCPController)
	}); ok {
		target.SetMCPController(newTelegramMCPAdapter(server))
	}
	d.mcp = server
	mux.Handle("/mcp", server)
}

func emitMCPLifecycleAlert(emitter service.AlertEmitter, evt m.LifecycleEvent) {
	if emitter == nil {
		return
	}
	clientLabel := strings.TrimSpace(evt.Client.Name)
	if clientLabel == "" {
		clientLabel = evt.Client.ID
	}
	actorLabel := strings.TrimSpace(evt.ActorID)
	if actorLabel == "" {
		actorLabel = "system"
	}
	occurredAt := evt.OccurredAt
	if occurredAt.IsZero() {
		occurredAt = time.Now().UTC()
	}
	var eventType, severity, title, summary string
	switch evt.Action {
	case "revoke":
		eventType = service.AlertEventMCPClientRevoked
		severity = "warning"
		title = "MCP 客户端已撤销"
		summary = fmt.Sprintf("MCP 客户端 %s (%s) 已被管理员 %s 撤销，原有访问授权已立即失效。", clientLabel, evt.Client.ID, actorLabel)
	case "rotate":
		eventType = service.AlertEventMCPClientRotated
		severity = "info"
		title = "MCP 客户端访问密钥已轮换"
		summary = fmt.Sprintf("MCP 客户端 %s (%s) 的访问密钥已被管理员 %s 轮换，旧授权已失效。", clientLabel, evt.Client.ID, actorLabel)
	default:
		return
	}
	emitter.Emit(service.AlertEvent{
		EventType: eventType,
		Severity:  severity,
		TargetID:  evt.Client.ID,
		DedupKey:  eventType + ":" + evt.Client.ID,
		Title:     title,
		Summary:   summary,
		Details: map[string]any{
			"client_id":   evt.Client.ID,
			"client_name": clientLabel,
			"actor_id":    actorLabel,
			"action":      evt.Action,
		},
		OccurredAt: occurredAt,
	})
}

func (d Dependencies) handleMCPAdmin(w http.ResponseWriter, r *http.Request) {
	actor, ok := actorFromRequest(r)
	if !ok || !actor.Has(authz.PermissionSystemAdmin) {
		writeAccessError(w, authz.ErrForbidden)
		return
	}
	if strings.HasSuffix(r.URL.Path, "/settings") && r.Method != http.MethodGet && !actor.Has(authz.PermissionAll) {
		writeAccessError(w, authz.ErrForbidden)
		return
	}
	if d.mcp == nil {
		writeJSON(w, 503, errorPayload("MCP unavailable"))
		return
	}
	d.mcp.ServeAdmin(w, r, actor.ID)
}

func (b *mcpBackend) actor(ctx context.Context, c m.Client) (authz.Actor, error) {
	if c.IssuerID == authz.BootstrapActor().ID {
		if b.d.Config.PanelToken == "" || strings.EqualFold(strings.TrimSpace(os.Getenv("PANEL_BOOTSTRAP_TOKEN_ENABLED")), "false") {
			return authz.Actor{}, m.ErrForbidden
		}
		return authz.BootstrapActor(), nil
	}
	a, err := b.d.AccessManager.ResolveIssuer(ctx, c.IssuerID)
	if errors.Is(err, authz.ErrForbidden) {
		return authz.Actor{}, m.ErrForbidden
	}
	if err != nil {
		return authz.Actor{}, m.ErrUnavailable
	}
	return a, nil
}

func (b *mcpBackend) AllowedActions(ctx context.Context, c m.Client) ([]string, error) {
	a, err := b.actor(ctx, c)
	if err != nil {
		return nil, err
	}
	if !a.Has(authz.PermissionSystemAdmin) || !a.Has(authz.PermissionResourceRead) {
		return nil, nil
	}
	allowed := []string{m.Read, m.Logs, m.Preview}
	if a.Has(authz.PermissionResourceWrite) {
		allowed = append(allowed, m.Diagnose, m.Create, m.Update, m.Enable, m.Disable, m.Retry, m.Cutover, m.Restore, m.Delete)
	}
	if a.Has(authz.PermissionAll) {
		allowed = append(allowed, m.NodeRetry, m.CertificateCreate, m.CertificateUpdate, m.CertificateRenew, m.AlertSend, m.AlertMute, m.TelegramSync)
	}
	return allowed, nil
}

func (b *mcpBackend) group(ctx context.Context, a authz.Actor, c m.Client, kind, id string) (string, error) {
	g, err := b.d.AccessManager.ResourceGroup(ctx, kind, id)
	if err != nil {
		return "", m.ErrUnavailable
	}
	if !a.CanAccessGroup(g) || len(c.ResourceGroups) > 0 && !c.AllowsGroup(g) {
		return "", m.ErrForbidden
	}
	return g, nil
}

// Pin explicit selections to the creation generation. Group grants remain dynamic.
func (b *mcpBackend) BindGrant(ctx context.Context, issuer string, g m.Grant) (map[int]string, error) {
	c := m.Client{IssuerID: issuer, Grant: g}
	a, err := b.actor(ctx, c)
	if err != nil {
		return nil, err
	}
	allowed, err := b.AllowedActions(ctx, c)
	if err != nil {
		return nil, err
	}
	for _, action := range g.Actions {
		if !slices.Contains(allowed, action) {
			return nil, m.ErrForbidden
		}
	}
	for _, group := range g.ResourceGroups {
		if !a.CanAccessGroup(group) {
			return nil, m.ErrForbidden
		}
	}
	if g.ResourceScope == m.ResourceScopeSelected && len(g.AgentIDs) > 0 {
		if b.d.AgentService == nil {
			return nil, m.ErrUnavailable
		}
		list, err := b.d.AgentService.List(ctx)
		if err != nil {
			return nil, m.ErrUnavailable
		}
		available := make(map[string]bool, len(list))
		for _, agent := range list {
			available[agent.ID] = true
		}
		for _, id := range g.AgentIDs {
			if !available[id] {
				return nil, m.ErrForbidden
			}
		}
	}
	for _, agent := range g.AgentIDs {
		if _, err := b.group(ctx, a, c, "agent", agent); err != nil {
			return nil, err
		}
	}
	c.Generations = map[int]string{}
	for _, id := range g.ServiceIDs {
		v, err := b.d.ServiceService.Get(ctx, id)
		if err != nil {
			return nil, m.ErrForbidden
		}
		gen, _, ok := strings.Cut(v.Version, ".")
		if !ok || gen == "" {
			return nil, m.ErrForbidden
		}
		c.Generations[id] = gen
		ok, err = b.visible(ctx, a, c, v)
		if err != nil || !ok {
			return nil, m.ErrForbidden
		}
	}
	return c.Generations, nil
}

func (b *mcpBackend) visible(ctx context.Context, a authz.Actor, c m.Client, v service.ServiceView) (bool, error) {
	if len(c.ServiceIDs) > 0 {
		version := v.Version
		if version == "" {
			version = v.ConfigVersion
		}
		gen, _, ok := strings.Cut(version, ".")
		if !ok || gen == "" || gen != c.Generations[v.ID] {
			return false, nil
		}
	}
	kind := "http_rule"
	if v.Kind == storage.ServiceKindPort {
		kind = "l4_rule"
	}
	g, err := b.group(ctx, a, c, kind, v.EntryAgentID+":"+strconv.Itoa(v.ID))
	if err != nil && !errors.Is(err, m.ErrForbidden) {
		return false, err
	}
	if err != nil || !c.AllowsService(v.ID, g) {
		return false, nil
	}
	for _, id := range []string{v.EntryAgentID, v.ServiceAgentID} {
		if id == "" {
			continue
		}
		if len(c.AgentIDs) > 0 && !c.AllowsAgent(id) {
			return false, nil
		}
		if _, err := b.group(ctx, a, c, "agent", id); err != nil {
			return false, hideDenied(err)
		}
	}
	for _, node := range v.Nodes {
		if len(c.AgentIDs) > 0 && !c.AllowsAgent(node.AgentID) {
			return false, nil
		}
		if _, err := b.group(ctx, a, c, "agent", node.AgentID); err != nil {
			return false, hideDenied(err)
		}
	}
	return true, nil
}

func hideDenied(err error) error {
	if errors.Is(err, m.ErrForbidden) {
		return nil
	}
	return err
}

func (b *mcpBackend) view(ctx context.Context, a authz.Actor, c m.Client, id int, receiptAction string) (service.ServiceView, error) {
	if receiptAction == m.Delete && !c.Allows(m.Delete) {
		return service.ServiceView{}, m.ErrForbidden
	}
	v, err := b.d.ServiceService.Get(ctx, id)
	if errors.Is(err, service.ErrServiceNotFound) {
		// Only the client's deletion receipt survives removal. If the ID was
		// reused, the normal visibility and generation checks still apply.
		if receiptAction == m.Delete {
			return service.ServiceView{}, nil
		}
		return service.ServiceView{}, m.ErrForbidden
	}
	if err != nil {
		return service.ServiceView{}, m.ErrUnavailable
	}
	ok, err := b.visible(ctx, a, c, v)
	if err != nil {
		return service.ServiceView{}, err
	}
	if !ok {
		return service.ServiceView{}, m.ErrForbidden
	}
	return v, nil
}

func (b *mcpBackend) Authorize(ctx context.Context, c m.Client, call m.Call) error {
	a, err := b.actor(ctx, c)
	if err != nil {
		return err
	}
	if !c.Allows(call.Action) || !a.Has(authz.PermissionSystemAdmin) {
		return m.ErrForbidden
	}
	if call.Tool == "ops_preview" || m.IsOperationsAction(call.Action) || m.IsOperationsAction(call.ReceiptAction) {
		if !a.Has(authz.PermissionAll) || c.ResourceScope != m.ResourceScopeAll || !c.Allows(m.Read) || !c.Allows(m.Preview) ||
			(call.ReceiptAction != "" && !c.Allows(call.ReceiptAction)) {
			return m.ErrForbidden
		}
	}
	if call.ReceiptAction == m.Create && c.ResourceScope == "" {
		c.ServiceIDs = nil
	}
	if call.ServiceID > 0 {
		v, err := b.view(ctx, a, c, call.ServiceID, call.ReceiptAction)
		if err != nil {
			return err
		}
		if call.Tool != "operation_get" && call.Action != m.Read && call.Action != m.Logs && call.Action != m.Preview {
			if !allowedServiceTargets(c, v.Service) {
				return m.ErrForbidden
			}
			for _, node := range v.Nodes {
				if !c.AllowsAgent(node.AgentID) {
					return m.ErrForbidden
				}
			}
		}
	}
	if cfg := call.Config; cfg != nil {
		for _, id := range []string{cfg.EntryAgentID, cfg.ServiceAgentID} {
			if id == "" {
				continue
			}
			if _, err := b.group(ctx, a, c, "agent", id); err != nil {
				return err
			}
		}
	}
	return nil
}

func allowedServiceTargets(c m.Client, s storage.Service) bool {
	if !c.AllowsAgent(s.EntryAgentID) || s.ServiceAgentID != "" && !c.AllowsAgent(s.ServiceAgentID) {
		return false
	}
	if s.Kind == storage.ServiceKindWeb {
		if !c.AllowsFrontend(s.Entry.FrontendURL) {
			return false
		}
	} else if !c.AllowsPorts(s.Entry.ListenPort, s.Entry.ListenPortEnd) {
		return false
	}
	if len(s.Backends) == 0 || strings.EqualFold(s.Entry.ListenMode, "proxy") || s.Entry.ProxyEntryAuth != nil || s.EgressProfileID != nil {
		return false
	}
	for _, t := range s.Backends {
		if t.PluginProvider != nil || !c.AllowsTarget(m.Target{URL: t.URL, Host: t.Host, Port: t.Port}) {
			return false
		}
		if s.Entry.BackendPortMode == "offset" {
			for i := 1; i <= s.Entry.ListenPortEnd-s.Entry.ListenPort; i++ {
				if !c.AllowsDestination(t.Host, t.Port+i) {
					return false
				}
			}
		}
	}
	if move := s.State.Cutover; move != nil && move.Previous != nil {
		return allowedServiceTargets(c, move.Previous.Config)
	}
	return true
}
