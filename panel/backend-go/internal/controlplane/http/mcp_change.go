package http

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	m "github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/mcpserver"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/revision"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service/servicespec"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func mcpError(err error) error {
	switch {
	case errors.Is(err, service.ErrServiceVersionConflict), errors.Is(err, service.ErrServicePlanConflict), errors.Is(err, service.ErrConflict), errors.Is(err, servicespec.ErrConflict):
		return m.ErrConflict
	case errors.Is(err, authz.ErrForbidden), errors.Is(err, service.ErrServiceNotFound), errors.Is(err, m.ErrForbidden):
		return m.ErrForbidden
	case errors.Is(err, service.ErrInvalidArgument), len(servicespec.FieldErrors(err)) > 0:
		return m.ErrInvalid
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return m.ErrUnknown
	default:
		return m.ErrUnavailable
	}
}

func mergeMCPConfig(in *service.ServiceInput, cfg m.ServiceConfig) error {
	if cfg.Kind != "" && in.Kind != "" && cfg.Kind != in.Kind {
		return m.ErrInvalid
	}
	if cfg.Kind != "" {
		in.Kind = cfg.Kind
	}
	if cfg.Name != nil {
		in.Name = *cfg.Name
	}
	if cfg.Tags != nil {
		in.Tags = *cfg.Tags
	}
	if cfg.EntryAgentID != "" {
		in.EntryAgentID = cfg.EntryAgentID
	}
	if cfg.ServiceAgentID != "" {
		in.ServiceAgentID = cfg.ServiceAgentID
	}
	if cfg.CutoverMode != "" {
		in.CutoverMode = cfg.CutoverMode
	}
	if cfg.FrontendURL != "" {
		in.Entry.FrontendURL = cfg.FrontendURL
	}
	if cfg.Protocol != "" {
		in.Entry.Protocol = cfg.Protocol
	}
	if cfg.ListenPort != 0 {
		in.Entry.ListenPort = cfg.ListenPort
		in.Entry.ListenPortEnd = cfg.ListenPortEnd
	}
	if cfg.Strategy != "" {
		in.LoadBalancing.Strategy = cfg.Strategy
	}
	if cfg.PathMode != "" && cfg.PathMode != in.Routing.PathMode {
		in.Routing = storage.ServiceRouting{PathMode: cfg.PathMode}
	}
	if cfg.Backends != nil {
		in.Backends = nil
		for _, t := range cfg.Backends {
			if (in.Kind == "web") != (t.URL != "") {
				return m.ErrInvalid
			}
			in.Backends = append(in.Backends, storage.ServiceBackend{URL: t.URL, Host: t.Host, Port: t.Port})
		}
	}
	return nil
}

func (b *mcpBackend) change(ctx context.Context, a authz.Actor, c m.Client, call m.Call, v service.ServiceView) (m.Result, error) {
	api, ok := b.d.ServiceService.(*service.ServiceService)
	if !ok {
		return m.Result{}, m.ErrUnavailable
	}
	ctx = service.WithoutServiceProbes(ctx)
	ctx = storage.WithMCPCommit(ctx, c, call, func(tx *storage.GormStore, previous, next storage.Service) error {
		scoped := &mcpBackend{d: b.d}
		scoped.d.AccessManager = authz.NewManager(tx, authz.Options{})
		live, err := scoped.actor(ctx, c)
		if err != nil {
			return err
		}
		if !live.Has(authz.PermissionResourceWrite) || !live.Has(authz.PermissionResourceRead) || !live.Has(authz.PermissionSystemAdmin) {
			return m.ErrForbidden
		}
		for _, obj := range []storage.Service{previous, next} {
			if obj.ID == 0 {
				continue
			}
			if !allowedServiceTargets(c, obj) {
				return m.ErrForbidden
			}
			grant := c
			if call.Action == m.Create {
				grant.ServiceIDs = nil
			}
			visible, err := scoped.visible(ctx, live, grant, service.ServiceView{Service: obj})
			if err != nil {
				return err
			}
			if !visible {
				return m.ErrForbidden
			}
		}
		return nil
	})
	ctx = storage.WithQuotaActor(ctx, storage.QuotaActor{UserID: a.ID, Bootstrap: a.Bootstrap, CorrelationID: call.ID})
	ctx, _ = revision.WithMutationContext(ctx, revision.MutationContextOptions{IdempotencyScope: "mcp:" + c.ID, IdempotencyKey: call.ID})
	ctx = service.WithServiceChangeSource(ctx, "mcp", c.ID)
	ctx = service.WithResourceAuthorizer(ctx, func(ctx context.Context, kind, id string) error {
		switch kind {
		case "agent":
			if !c.AllowsAgent(id) {
				return m.ErrForbidden
			}
		case "relay_listener":
			agent, _, _ := strings.Cut(id, ":")
			if !c.AllowsAgent(agent) {
				return m.ErrForbidden
			}
		default:
			return m.ErrForbidden
		}
		_, err := b.group(ctx, a, c, kind, id)
		return err
	})
	id := call.ServiceID
	var existing *int
	if id != 0 {
		existing = &id
		if call.Version != "" || call.Action != m.Preview {
			ctx = service.WithServiceVersion(ctx, call.Version)
		}
	}
	var input service.ServiceInput
	var plan service.ServicePreview
	var err error
	var apply func(context.Context) (service.ServiceMutationResult, error)
	tool := call.Tool
	if tool == "service_preview" {
		tool = call.Operation
	}
	switch tool {
	case "service_create", "service_update", "service_migrate":
		if call.Config == nil {
			return m.Result{}, m.ErrInvalid
		}
		if existing != nil {
			input, err = api.InputForUpdate(ctx, id)
			if err != nil {
				return m.Result{}, mcpError(err)
			}
		} else if call.Config.EntryAgentID == "" {
			return m.Result{}, m.ErrInvalid
		}
		if err := mergeMCPConfig(&input, *call.Config); err != nil {
			return m.Result{}, err
		}
		plan, err = api.Preview(ctx, existing, input)
		apply = func(ctx context.Context) (service.ServiceMutationResult, error) {
			if existing == nil {
				return api.Create(ctx, input)
			}
			return api.Update(ctx, id, input)
		}
	case "service_restore":
		plan, err = api.PreviewRestore(ctx, id, call.HistoryID)
		apply = func(ctx context.Context) (service.ServiceMutationResult, error) {
			return api.Restore(ctx, id, call.HistoryID)
		}
	case "service_enable", "service_disable", "service_delete", "service_retry", "cutover_complete", "cutover_cancel":
		action := strings.Replace(strings.TrimPrefix(tool, "service_"), "_", "/", 1)
		plan, err = api.PreviewAction(ctx, id, action, service.ServicePatch{})
		apply = func(ctx context.Context) (service.ServiceMutationResult, error) {
			switch action {
			case "delete":
				return api.Delete(ctx, id)
			case "retry":
				return api.Retry(ctx, id)
			case "cutover/complete":
				return api.CompleteCutover(ctx, id)
			case "cutover/cancel":
				return api.CancelCutover(ctx, id)
			default:
				enabled := action == "enable"
				return api.Patch(ctx, id, service.ServicePatch{Enabled: &enabled})
			}
		}
	default:
		return m.Result{}, m.ErrInvalid
	}
	if err != nil {
		return m.Result{}, mcpError(err)
	}
	if !plan.Valid || plan.Plan == nil || plan.Impact == nil || plan.PlanToken == "" {
		return m.Result{}, m.ErrInvalid
	}
	candidate := plan.Plan.Service
	if !allowedServiceTargets(c, candidate) {
		return m.Result{}, m.ErrForbidden
	}
	if l := plan.Plan.Listener; l != nil && (l.Action == service.ServiceListenerCreate || !c.AllowsAgent(l.AgentID)) {
		return m.Result{}, m.ErrForbidden
	}
	for _, id := range plan.Impact.AffectedAgents {
		if !c.AllowsAgent(id) {
			return m.Result{}, m.ErrForbidden
		}
		if _, err := b.group(ctx, a, c, "agent", id); err != nil {
			return m.Result{}, err
		}
	}
	if existing != nil {
		ok, err := b.visible(ctx, a, c, service.ServiceView{Service: candidate, Version: v.Version})
		if err != nil || !ok {
			return m.Result{}, m.ErrForbidden
		}
	}
	data := map[string]any{"after": mcpConfig(candidate), "changed_fields": plan.Impact.ChangedFields, "agents": plan.Impact.AffectedAgents, "connection_impact": plan.Impact.ConnectionImpact, "certificate_action": plan.Impact.CertificateAction, "path_mode": plan.Plan.Path.Mode, "unverified": true}
	if existing != nil {
		data["before"] = mcpConfig(v.Service)
		if retiring := plan.Impact.RetiringEntry; retiring != nil {
			data["retiring_entry"] = mcpConfig(*retiring)
		}
	}
	if tool == "service_delete" {
		delete(data, "after")
		data["recoverable"] = false
		data["operation"] = tool
		call.Operation = tool
		sealed := opsPlan{target: map[string]any{"service_id": id, "version": plan.Version}, state: plan.PlanToken}
		now := time.Now().UTC()
		if call.Action == m.Preview {
			expires := now.Add(5 * time.Minute).Truncate(time.Second)
			token, err := sealed.seal(c, call, expires.Unix())
			if err != nil {
				return m.Result{}, err
			}
			data["plan_token"], data["expires_at"] = token, expires
		} else if !call.Confirm || !sealed.valid(c, call, now) {
			return m.Result{}, m.ErrConflict
		}
	} else if call.PlanToken != "" && call.PlanToken != plan.PlanToken {
		return m.Result{}, m.ErrConflict
	}
	var names agentLabels
	if call.Action == m.Preview || c.Allows(m.Read) {
		names = b.agentLabels(ctx)
		data["agent_names"] = names.labels(plan.Impact.AffectedAgents)
		for _, key := range []string{"before", "after", "retiring_entry"} {
			if cfg, ok := data[key].(map[string]any); ok {
				names.labelService(cfg)
			}
		}
	}
	if call.Action == m.Preview {
		if tool == "service_delete" {
			return m.Result{Status: "valid", Version: plan.Version, Data: data,
				Summary:  "Deletion may interrupt connections and permanently removes service history and traffic records. Nodes, certificates and shared listeners are kept. Unused service-owned listeners are removed.",
				NextStep: "Obtain authorization for this deletion. Reuse request_id and version with the returned plan_token and confirm=true within five minutes."}, nil
		}
		data["plan_token"] = plan.PlanToken
		return m.Result{Status: "valid", Summary: "Offline plan. Reachability remains unverified.", Version: plan.Version, Data: data}, nil
	}
	if err := call.Check(ctx); err != nil {
		return m.Result{}, err
	}
	result, err := apply(service.WithServicePlanToken(ctx, plan.PlanToken))
	if err != nil {
		return m.Result{}, mcpError(err)
	}
	out := m.Result{ServiceID: result.Service.ID, OperationID: result.ChangeID, Version: result.Service.Version, Status: "saved", Summary: "Service configuration saved.", NextStep: "Check operation_get for progress. Use services (history) to review recovery options.", Data: data}
	if op := result.Operation; op != nil {
		out.OperationID = op.ID
		out.Status = op.Status
		if out.Status == "" {
			out.Status = "accepted"
		}
		data["no_op"] = op.NoOp
	}
	if out.OperationID == "" {
		out.OperationID = call.ID
	}
	data["nodes"] = result.Service.Nodes
	data["cutover"] = result.Service.Cutover
	if tool == "service_delete" {
		data["status"] = result.Service.Status
		out.Summary = "Service deletion requested. Removal waits for the affected nodes."
		if result.Service.Status == service.ServiceStatusDeleted {
			out.Summary = "Service deletion completed."
		}
		out.NextStep = "Check operation_get for node progress and services (list) for removal."
	}
	if emitter, ok := b.d.AlertService.(service.AlertEmitter); ok {
		emit := func() { emitMCPServiceChangedAlert(emitter, c, call, result, out) }
		if call.AfterFinish != nil {
			call.AfterFinish(emit)
		} else {
			emit()
		}
	}
	return out, nil
}

func emitMCPServiceChangedAlert(emitter service.AlertEmitter, c m.Client, call m.Call, result service.ServiceMutationResult, out m.Result) {
	if emitter == nil {
		return
	}
	clientLabel := strings.TrimSpace(c.Name)
	if clientLabel == "" {
		clientLabel = c.ID
	}
	svcName := strings.TrimSpace(result.Service.Name)
	if svcName == "" {
		svcName = fmt.Sprintf("#%d", result.Service.ID)
	}
	severity := "info"
	if call.Tool == "service_disable" || call.Tool == "service_delete" || call.Tool == "cutover_complete" {
		severity = "warning"
	}
	emitter.Emit(service.AlertEvent{
		EventType: service.AlertEventMCPServiceChanged,
		Severity:  severity,
		TargetID:  strconv.Itoa(result.Service.ID),
		DedupKey:  fmt.Sprintf("%s:%d:%s", service.AlertEventMCPServiceChanged, result.Service.ID, call.Tool),
		Title:     fmt.Sprintf("MCP 服务变更：%s", call.Tool),
		Summary:   fmt.Sprintf("MCP 客户端 %s (%s) 通过 %s 变更了服务 #%d (%s)，操作 %s", clientLabel, c.ID, call.Tool, result.Service.ID, svcName, out.OperationID),
		Details: map[string]any{
			"client_id":    c.ID,
			"client_name":  clientLabel,
			"tool":         call.Tool,
			"action":       call.Action,
			"service_id":   result.Service.ID,
			"service_name": svcName,
			"operation_id": out.OperationID,
			"version":      out.Version,
		},
		OccurredAt: time.Now().UTC(),
	})
}
