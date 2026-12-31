package http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service/servicespec"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

// ServiceCenterAPI is the service center (/services) used by the panel.
type ServiceCenterAPI interface {
	ListPage(context.Context, service.ServiceListQuery) (service.ServiceListPage, error)
	Get(context.Context, int) (service.ServiceView, error)
	Preview(context.Context, *int, service.ServiceInput) (service.ServicePreview, error)
	Preflight(context.Context, service.ServicePreflightInput) (service.ServicePreflightResult, error)
	Create(context.Context, service.ServiceInput) (service.ServiceMutationResult, error)
	Update(context.Context, int, service.ServiceInput) (service.ServiceMutationResult, error)
	Patch(context.Context, int, service.ServicePatch) (service.ServiceMutationResult, error)
	Delete(context.Context, int) (service.ServiceMutationResult, error)
	Retry(context.Context, int) (service.ServiceMutationResult, error)
	CompleteCutover(context.Context, int) (service.ServiceMutationResult, error)
	CancelCutover(context.Context, int) (service.ServiceMutationResult, error)
	Batch(context.Context, service.ServiceBatchInput) (service.ServiceBatchResult, error)
}

// serviceAuthorizationResolver maps a service to the resource key that
// authorizes it (its entry's http_rule / l4_rule key).
type serviceAuthorizationResolver interface {
	ServiceAuthorizationKey(context.Context, int) (string, string, bool, error)
}

// HTTPEntryReader is the read-only rule-shaped view of web service entries
// used by plugin projections (published entries).
type HTTPEntryReader interface {
	List(context.Context, string) ([]service.HTTPRule, error)
	Get(context.Context, string, int) (service.HTTPRule, error)
}

const maxServiceRequestBytes = 1 << 20

func (d Dependencies) serviceCenterUnavailable(w http.ResponseWriter) bool {
	if d.ServiceService == nil {
		writeJSON(w, http.StatusServiceUnavailable, errorPayloadCode("service_center_unavailable", "service center is unavailable"))
		return true
	}
	return false
}

func (d Dependencies) handleServices(w http.ResponseWriter, r *http.Request) {
	if d.serviceCenterUnavailable(w) {
		return
	}
	switch r.Method {
	case http.MethodGet:
		d.listServices(w, r)
	case http.MethodPost:
		var input service.ServiceInput
		if !readServiceJSON(w, r, &input) {
			return
		}
		result, err := d.ServiceService.Create(serviceChangeContext(r, false), input)
		if err != nil {
			err = d.auditQuotaDenial(r, err, "agent", strings.TrimSpace(input.EntryAgentID))
			writeServiceError(w, err)
			return
		}
		d.writeServiceMutation(w, r, http.StatusCreated, result)
	default:
		w.Header().Set("Allow", "GET, POST")
		writeJSON(w, http.StatusMethodNotAllowed, errorPayload("method not allowed"))
	}
}

// listServices serves GET /services. agent_id (or the legacy agentId)
// selects the entry node only; via_agent_id selects services whose path
// uses the node anywhere. Counts follow every filter except kind and
// facets=tags returns tag counts over every filter except tag. Restricted
// actors only see (and count) the services whose entry they may access.
func (d Dependencies) listServices(w http.ResponseWriter, r *http.Request) {
	values := r.URL.Query()
	agentID := strings.TrimSpace(values.Get("agent_id"))
	if agentID == "" {
		agentID = strings.TrimSpace(values.Get("agentId"))
	}
	query := service.ServiceListQuery{
		Kind:       strings.TrimSpace(values.Get("kind")),
		AgentID:    agentID,
		ViaAgentID: strings.TrimSpace(values.Get("via_agent_id")),
		Status:     strings.TrimSpace(values.Get("status")),
		Tag:        strings.TrimSpace(values.Get("tag")),
		Q:          strings.TrimSpace(values.Get("q")),
		Sort:       strings.TrimSpace(values.Get("sort")),
		Facets:     parseCSVQuery(values.Get("facets")),
	}
	if id := parseOptionalIntQuery(values.Get("egress_profile_id")); id != nil {
		query.EgressProfileID = *id
	}
	// relay_listener_id takes one id or a comma list (any of the listeners).
	query.RelayListenerIDs = parseIntCSVQuery(values.Get("relay_listener_id"))
	for _, field := range []struct {
		name   string
		target *int
	}{{"page", &query.Page}, {"page_size", &query.PageSize}} {
		raw := strings.TrimSpace(values.Get(field.name))
		if raw == "" {
			continue
		}
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 0 {
			writeJSON(w, http.StatusBadRequest, errorPayload("invalid "+field.name))
			return
		}
		*field.target = parsed
	}
	if query.PageSize > service.MaxListPageSize {
		query.PageSize = service.MaxListPageSize
	}
	if d.accessFilteringActive(r.Context()) {
		visible, err := d.serviceViewAccess(r.Context())
		if err != nil {
			writeServiceError(w, err)
			return
		}
		query.Visible = visible
	}
	if trafficDesc, isTrafficSort := parseTrafficSort(query.Sort); isTrafficSort {
		if d.Config.TrafficStatsEnabled {
			if _, ok := d.TrafficService.(serviceTrafficSource); ok {
				allQuery := query
				allQuery.Sort = ""
				allQuery.Page = 1
				allQuery.PageSize = 0
				allPage, err := d.ServiceService.ListPage(r.Context(), allQuery)
				if err != nil {
					writeServiceError(w, err)
					return
				}
				items := append([]service.ServiceView(nil), allPage.Items...)
				traffic := d.servicePageTraffic(r.Context(), items)
				if traffic != nil {
					sortServiceViewsByTraffic(items, traffic, trafficDesc)
				}
				paged := sliceServiceListPage(allPage, items, query.Page, query.PageSize)
				d.writeServiceListPage(r.Context(), w, paged, traffic)
				return
			}
		}
		query.Sort = ""
	}
	page, err := d.ServiceService.ListPage(r.Context(), query)
	if err != nil {
		// Visibility checks fail with access-control errors (401/403).
		writeServiceError(w, err)
		return
	}
	d.writeServiceListPage(r.Context(), w, page, d.servicePageTraffic(r.Context(), page.Items))
}

func parseTrafficSort(raw string) (desc bool, ok bool) {
	switch strings.TrimSpace(raw) {
	case "traffic":
		return false, true
	case "-traffic":
		return true, true
	default:
		return false, false
	}
}

func sortServiceViewsByTraffic(items []service.ServiceView, traffic map[int]service.ServiceTraffic, desc bool) {
	sort.SliceStable(items, func(i, j int) bool {
		leftUsage := traffic[items[i].ID].UsedBytes
		rightUsage := traffic[items[j].ID].UsedBytes
		if leftUsage != rightUsage {
			if desc {
				return leftUsage > rightUsage
			}
			return leftUsage < rightUsage
		}
		return items[i].ID < items[j].ID
	})
}

func sliceServiceListPage(base service.ServiceListPage, items []service.ServiceView, requestedPage, requestedPageSize int) service.ServiceListPage {
	page, pageSize := requestedPage, requestedPageSize
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = len(items)
		if pageSize == 0 {
			pageSize = 1
		}
	}
	start, end := len(items), len(items)
	if len(items) > 0 {
		if pageIndex := page - 1; pageIndex <= (len(items)-1)/pageSize {
			start = pageIndex * pageSize
			end = start + pageSize
			if end > len(items) {
				end = len(items)
			}
		}
	}
	pageItems := make([]service.ServiceView, 0, end-start)
	pageItems = append(pageItems, items[start:end]...)
	return service.ServiceListPage{
		Items:    pageItems,
		Total:    len(items),
		Page:     page,
		PageSize: pageSize,
		Counts:   base.Counts,
		Facets:   base.Facets,
	}
}

// serviceTrafficSource computes the current-cycle traffic of services on
// their entry agents with batched reads (trafficService.ServiceTraffic).
type serviceTrafficSource interface {
	ServiceTraffic(context.Context, []service.ServiceTrafficRef) (map[int]service.ServiceTraffic, error)
}

// servicePageTraffic returns the cycle traffic of the returned page only,
// or nil when traffic statistics are disabled or unavailable (the list is
// still served; the items then carry no traffic field).
func (d Dependencies) servicePageTraffic(ctx context.Context, items []service.ServiceView) map[int]service.ServiceTraffic {
	if !d.Config.TrafficStatsEnabled || len(items) == 0 {
		return nil
	}
	source, ok := d.TrafficService.(serviceTrafficSource)
	if !ok {
		return nil
	}
	refs := make([]service.ServiceTrafficRef, 0, len(items))
	for _, item := range items {
		refs = append(refs, service.ServiceTrafficRef{
			ServiceID:    item.ID,
			EntryAgentID: item.EntryAgentID,
			EntryIDs:     storage.ServiceRuntimeEntryIDs(item.Service),
		})
	}
	traffic, err := source.ServiceTraffic(ctx, refs)
	if err != nil {
		return nil
	}
	return traffic
}

// serviceListItem is one /services item: the presented service plus its
// cycle traffic. The view itself is shared with the cached snapshot and is
// never modified; the traffic lives beside it.
type serviceListItem struct {
	service.ServiceView
	Traffic *service.ServiceTraffic `json:"traffic,omitempty"`
}

func (d Dependencies) writeServiceListPage(ctx context.Context, w http.ResponseWriter, page service.ServiceListPage, traffic map[int]service.ServiceTraffic) {
	if visible := d.serviceCertificateAccess(ctx); visible != nil && len(page.Items) > 0 {
		items := make([]service.ServiceView, len(page.Items))
		for i, view := range page.Items {
			items[i] = visible.project(view)
		}
		page.Items = items
	}
	var items any = page.Items
	if page.Items == nil {
		items = []service.ServiceView{}
	} else if traffic != nil {
		withTraffic := make([]serviceListItem, 0, len(page.Items))
		for _, view := range page.Items {
			item := serviceListItem{ServiceView: view}
			if usage, ok := traffic[view.ID]; ok {
				item.Traffic = &usage
			}
			withTraffic = append(withTraffic, item)
		}
		items = withTraffic
	}
	payload := map[string]any{
		"ok":        true,
		"services":  items,
		"total":     page.Total,
		"page":      page.Page,
		"page_size": page.PageSize,
		"counts":    page.Counts,
	}
	if page.Facets != nil {
		payload["facets"] = page.Facets
	}
	writeJSON(w, http.StatusOK, payload)
}

func (d Dependencies) serviceVisible(ctx context.Context, view service.ServiceView) (bool, error) {
	return d.serviceReferenceVisible(ctx, service.ServiceReference{ID: view.ID, Kind: view.Kind, EntryAgentID: view.EntryAgentID})
}

func (d Dependencies) handleServicePreview(w http.ResponseWriter, r *http.Request) {
	if d.serviceCenterUnavailable(w) {
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		writeJSON(w, http.StatusMethodNotAllowed, errorPayload("method not allowed"))
		return
	}
	var id *int
	if raw := strings.TrimSpace(r.URL.Query().Get("id")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed <= 0 {
			writeJSON(w, http.StatusBadRequest, errorPayload("invalid service id"))
			return
		}
		if !d.authorizeServiceID(w, r, parsed) {
			return
		}
		id = &parsed
	}
	var preview service.ServicePreview
	var err error
	if action := strings.TrimSpace(r.URL.Query().Get("action")); action != "" {
		api, ok := d.ServiceService.(interface {
			PreviewAction(context.Context, int, string, service.ServicePatch) (service.ServicePreview, error)
		})
		if !ok || id == nil {
			writeJSON(w, http.StatusBadRequest, errorPayload("action preview requires a service id"))
			return
		}
		var patch service.ServicePatch
		if !readServiceJSON(w, r, &patch) {
			return
		}
		preview, err = api.PreviewAction(serviceChangeContext(r, true), *id, action, patch)
	} else {
		var input service.ServiceInput
		if !readServiceJSON(w, r, &input) {
			return
		}
		preview, err = d.ServiceService.Preview(serviceChangeContext(r, false), id, input)
	}
	if err != nil {
		writeServiceError(w, err)
		return
	}
	preview.Plan = d.serviceCertificateAccess(r.Context()).plan(preview.Plan)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "preview": preview})
}

func (d Dependencies) handleServicePreflight(w http.ResponseWriter, r *http.Request) {
	if d.serviceCenterUnavailable(w) {
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		writeJSON(w, http.StatusMethodNotAllowed, errorPayload("method not allowed"))
		return
	}
	var input service.ServicePreflightInput
	if !readServiceJSON(w, r, &input) {
		return
	}
	result, err := d.ServiceService.Preflight(r.Context(), input)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "preflight": result})
}

func (d Dependencies) handleService(w http.ResponseWriter, r *http.Request) {
	if d.serviceCenterUnavailable(w) {
		return
	}
	id, ok := servicePathID(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		view, err := d.ServiceService.Get(r.Context(), id)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		visible, err := d.serviceVisible(r.Context(), view)
		if err != nil {
			writeAccessError(w, err)
			return
		}
		if !visible {
			writeServiceError(w, service.ErrServiceNotFound)
			return
		}
		if view.Version != "" {
			w.Header().Set("ETag", strconv.Quote(view.Version))
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "service": d.serviceCertificateAccess(r.Context()).project(view)})
	case http.MethodPut:
		var input service.ServiceInput
		if !readServiceJSON(w, r, &input) {
			return
		}
		result, err := d.ServiceService.Update(serviceChangeContext(r, true), id, input)
		if err != nil {
			err = d.auditQuotaDenial(r, err, "agent", strings.TrimSpace(input.EntryAgentID))
			writeServiceError(w, err)
			return
		}
		d.writeServiceMutation(w, r, http.StatusOK, result)
	case http.MethodPatch:
		var patch service.ServicePatch
		if !readServiceJSON(w, r, &patch) {
			return
		}
		result, err := d.ServiceService.Patch(serviceChangeContext(r, true), id, patch)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		d.writeServiceMutation(w, r, http.StatusOK, result)
	case http.MethodDelete:
		result, err := d.ServiceService.Delete(serviceChangeContext(r, true), id)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		d.writeServiceMutation(w, r, http.StatusOK, result)
	default:
		w.Header().Set("Allow", "GET, PUT, PATCH, DELETE")
		writeJSON(w, http.StatusMethodNotAllowed, errorPayload("method not allowed"))
	}
}

func (d Dependencies) handleServiceRetry(w http.ResponseWriter, r *http.Request) {
	d.handleServiceAction(w, r, d.serviceRetry)
}

func (d Dependencies) handleServiceCutoverComplete(w http.ResponseWriter, r *http.Request) {
	d.handleServiceAction(w, r, d.serviceCompleteCutover)
}

func (d Dependencies) handleServiceCutoverCancel(w http.ResponseWriter, r *http.Request) {
	d.handleServiceAction(w, r, d.serviceCancelCutover)
}

func (d Dependencies) serviceRetry(ctx context.Context, id int) (service.ServiceMutationResult, error) {
	return d.ServiceService.Retry(ctx, id)
}

func (d Dependencies) serviceCompleteCutover(ctx context.Context, id int) (service.ServiceMutationResult, error) {
	return d.ServiceService.CompleteCutover(ctx, id)
}

func (d Dependencies) serviceCancelCutover(ctx context.Context, id int) (service.ServiceMutationResult, error) {
	return d.ServiceService.CancelCutover(ctx, id)
}

func (d Dependencies) handleServiceAction(w http.ResponseWriter, r *http.Request, run func(context.Context, int) (service.ServiceMutationResult, error)) {
	if d.serviceCenterUnavailable(w) {
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		writeJSON(w, http.StatusMethodNotAllowed, errorPayload("method not allowed"))
		return
	}
	id, ok := servicePathID(w, r)
	if !ok {
		return
	}
	result, err := run(serviceChangeContext(r, true), id)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	d.writeServiceMutation(w, r, http.StatusOK, result)
}

func (d Dependencies) handleServiceBatch(w http.ResponseWriter, r *http.Request) {
	if d.serviceCenterUnavailable(w) {
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		writeJSON(w, http.StatusMethodNotAllowed, errorPayload("method not allowed"))
		return
	}
	var input service.ServiceBatchInput
	if !readServiceJSON(w, r, &input) {
		return
	}
	// Every item must be accessible to the caller; the batch is refused as
	// a whole otherwise.
	for _, id := range input.IDs {
		if !d.authorizeServiceID(w, r, id) {
			return
		}
	}
	if input.Versions == nil {
		input.Versions = map[int]string{}
	}
	result, err := d.ServiceService.Batch(serviceChangeContext(r, false), input)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	if visible := d.serviceCertificateAccess(r.Context()); visible != nil {
		for i, item := range result.Items {
			if item.Service != nil {
				view := visible.project(*item.Service)
				result.Items[i].Service = &view
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "batch": result})
}

// handleServiceDiagnose dispatches a diagnose task to the entry node of the
// service. Web services and TCP port services are supported; the task
// payload carries service_id/kind (and rule_id for agents that predate the
// service center).
func (d Dependencies) handleServiceDiagnose(w http.ResponseWriter, r *http.Request) {
	if d.serviceCenterUnavailable(w) {
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		writeJSON(w, http.StatusMethodNotAllowed, errorPayload("method not allowed"))
		return
	}
	if d.TaskService == nil {
		writeJSON(w, http.StatusServiceUnavailable, errorPayload("task service is unavailable"))
		return
	}
	id, ok := servicePathID(w, r)
	if !ok {
		return
	}
	view, err := d.ServiceService.Get(r.Context(), id)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	request, err := service.ServiceDiagnoseTask(view)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	task, err := d.TaskService.CreateAndDispatch(request)
	if err != nil {
		status, body := mapServiceError(err)
		writeJSON(w, status, body)
		return
	}
	remediations := service.BuildServiceRemediations(d.serviceCertificateAccess(r.Context()).project(view))
	payload := map[string]any{
		"ok":           true,
		"task_id":      task.ID,
		"task":         task,
		"remediations": remediations,
	}
	if view.ListenError != nil {
		payload["listen_error"] = view.ListenError
	}
	if view.Kind == storage.ServiceKindPort {
		payload["protocol"] = view.Entry.Protocol
		if strings.EqualFold(strings.TrimSpace(view.Entry.Protocol), storage.ServiceProtocolTCPUDP) {
			payload["udp_note"] = "TCP side is actively probed; UDP is connectionless so only configuration sync and listener state are checked."
		}
	}
	writeJSON(w, http.StatusAccepted, payload)
}

// writeServiceMutation writes a service write result. Writes that produced
// a revision return the 202 revision envelope (with Location and replay);
// metadata-only writes return 200 (or 201 for create).
func (d Dependencies) writeServiceMutation(w http.ResponseWriter, r *http.Request, status int, result service.ServiceMutationResult) {
	visible := d.serviceCertificateAccess(r.Context())
	result.Service = visible.project(result.Service)
	result.Plan = visible.plan(result.Plan)
	extra := map[string]any{}
	if result.ChangeID != "" {
		extra["change_id"] = result.ChangeID
	}
	if result.Replayed {
		extra["replayed"] = true
		w.Header().Set("Idempotency-Replayed", "true")
	}
	if result.Service.Version != "" {
		w.Header().Set("ETag", strconv.Quote(result.Service.Version))
	}
	if result.Operation != nil {
		extra["service_operation"] = result.Operation
	}
	if result.Plan != nil {
		extra["plan"] = result.Plan
	}
	if len(result.Warnings) > 0 {
		extra["warnings"] = result.Warnings
	}
	d.writeMutationResource(w, r, status, "service", result.Service, extra)
}

func servicePathID(w http.ResponseWriter, r *http.Request) (int, bool) {
	id, err := strconv.Atoi(strings.TrimSpace(r.PathValue("id")))
	if err != nil || id <= 0 {
		writeJSON(w, http.StatusBadRequest, errorPayload("invalid service id"))
		return 0, false
	}
	return id, true
}

// authorizeServiceID checks resource write access to one service for
// restricted actors (batch items and preview targets are not in the path).
func (d Dependencies) authorizeServiceID(w http.ResponseWriter, r *http.Request, id int) bool {
	if !d.accessFilteringActive(r.Context()) {
		return true
	}
	actor, _ := actorFromRequest(r)
	kind, resourceID := "service", strconv.Itoa(id)
	if resolver, ok := d.ServiceService.(serviceAuthorizationResolver); ok {
		resolvedKind, resolvedID, found, err := resolver.ServiceAuthorizationKey(r.Context(), id)
		if err != nil {
			writeAccessError(w, err)
			return false
		}
		if found {
			kind, resourceID = resolvedKind, resolvedID
		}
	}
	if err := d.AccessManager.AuthorizeResource(r.Context(), actor, requestPermission(r), kind, resourceID); err != nil {
		writeAccessError(w, err)
		return false
	}
	return true
}

// resolveServiceResource maps the "service" request resource to the entry
// resource that carries its access bindings.
func (d Dependencies) resolveServiceResource(ctx context.Context, kind, id string) (string, string) {
	if kind != "service" || d.ServiceService == nil {
		return kind, id
	}
	resolver, ok := d.ServiceService.(serviceAuthorizationResolver)
	if !ok {
		return kind, id
	}
	numericID, err := strconv.Atoi(id)
	if err != nil || numericID <= 0 {
		return kind, id
	}
	resolvedKind, resolvedID, found, err := resolver.ServiceAuthorizationKey(ctx, numericID)
	if err != nil || !found {
		return kind, id
	}
	return resolvedKind, resolvedID
}

func readServiceJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxServiceRequestBytes))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorPayload("invalid JSON body"))
		return false
	}
	if len(bytes.TrimSpace(body)) == 0 {
		writeJSON(w, http.StatusBadRequest, errorPayload("invalid JSON body"))
		return false
	}
	if err := json.Unmarshal(body, target); err != nil {
		writeJSON(w, http.StatusBadRequest, errorPayload("invalid JSON body"))
		return false
	}
	return true
}

// writeServiceError reports field errors with their locations (400, or 409
// for entry conflicts) and maps the remaining errors like other resources.
func writeServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, service.ErrServiceVersionRequired):
		writeJSON(w, http.StatusPreconditionRequired, errorPayloadCode("service_version_required", err.Error()))
		return
	case errors.Is(err, service.ErrServiceVersionConflict):
		writeJSON(w, http.StatusConflict, errorPayloadCode("service_version_conflict", err.Error()))
		return
	case errors.Is(err, service.ErrServicePlanConflict):
		writeJSON(w, http.StatusConflict, errorPayloadCode("service_plan_conflict", err.Error()))
		return
	case errors.Is(err, service.ErrServiceHistoryUnavailable):
		writeJSON(w, http.StatusServiceUnavailable, errorPayloadCode("service_history_unavailable", err.Error()))
		return
	}
	if fields := servicespec.FieldErrors(err); len(fields) > 0 {
		status := http.StatusBadRequest
		code := "validation_failed"
		if errors.Is(err, servicespec.ErrConflict) {
			status = http.StatusConflict
			code = "service_conflict"
		}
		payload := errorPayloadCode(code, err.Error())
		payload["fields"] = fields
		writeJSON(w, status, payload)
		return
	}
	if errors.Is(err, servicespec.ErrConflict) {
		writeJSON(w, http.StatusConflict, errorPayloadCode("service_conflict", err.Error()))
		return
	}
	// Referenced-resource authorization (nodes, listeners, egress profiles)
	// fails with the access-control errors: 401/403, never 500.
	if errors.Is(err, authz.ErrForbidden) || errors.Is(err, authz.ErrUnauthorized) || errors.Is(err, authz.ErrAuditUnavailable) {
		writeAccessError(w, err)
		return
	}
	status, payload := mapServiceError(err)
	writeJSON(w, status, payload)
}

func (d Dependencies) handleHTTPBackendProviders(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	providers, ok := d.PluginService.(HTTPBackendProviderAPI)
	actor, hasActor := actorFromRequest(r)
	if !ok || !hasActor {
		writeJSON(w, http.StatusServiceUnavailable, errorPayload("HTTP backend provider catalog unavailable"))
		return
	}
	result, err := providers.ListHTTPBackendProvidersForActor(r.Context(), r.PathValue("agentID"), actor)
	if err != nil {
		status, payload := mapServiceError(err)
		writeJSON(w, status, payload)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "providers": result})
}

func (d Dependencies) handleHTTPBackendProvider(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	providers, ok := d.PluginService.(HTTPBackendProviderAPI)
	actor, hasActor := actorFromRequest(r)
	if !ok || !hasActor {
		writeJSON(w, http.StatusServiceUnavailable, errorPayload("HTTP backend provider catalog unavailable"))
		return
	}
	result, err := providers.HTTPBackendProviderForActor(r.Context(), r.PathValue("agentID"), r.PathValue("instanceID"), r.PathValue("providerID"), actor)
	if err != nil {
		status, payload := mapServiceError(err)
		writeJSON(w, status, payload)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "provider": result})
}
