package http

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/revision"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
)

const maxIdempotentMutationBodyBytes = 32 << 20

func (d Dependencies) withMutationContext(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, _ := revision.WithMutationContext(r.Context(), revision.MutationContextOptions{
			IdempotencyScope: service.PanelIdempotencyScope,
			IdempotencyKey:   r.Header.Get("Idempotency-Key"),
		})
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (d Dependencies) writeMutationResource(
	w http.ResponseWriter,
	r *http.Request,
	legacyStatus int,
	resourceField string,
	resource any,
	extra map[string]any,
) {
	capture, captured := revision.MutationCaptureFromContext(r.Context())
	result, hasResult := capture.Result()
	if !captured || !hasResult {
		payload := clonePayload(extra)
		payload["ok"] = true
		if resourceField != "" {
			payload[resourceField] = resource
		}
		writeJSON(w, legacyStatus, payload)
		return
	}

	idempotencyKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if result.Replayed {
		field, replayResource, ok, err := decodeMutationReplayResource(result)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, errorPayload("persisted mutation replay resource is invalid"))
			return
		}
		if ok {
			resourceField = field
			resource = replayResource
		}
		replayExtra, ok, err := decodeMutationReplayExtra(result)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, errorPayload("persisted mutation replay response fields are invalid"))
			return
		}
		if ok {
			extra = replayExtra
		}
	}
	payload, statusURL := d.buildAcceptedMutationPayload(r, result, resourceField, resource, extra)

	if idempotencyKey != "" && d.RevisionService != nil {
		cached := cachedMutationPayload(payload, result)
		if encoded, err := json.Marshal(cached); err == nil {
			_ = d.RevisionService.SaveMutationResponse(
				r.Context(), panelMutationIdempotencyScope(r.Context()), idempotencyKey, result.Operation.ID, encoded,
			)
		}
	}
	if result.Replayed {
		w.Header().Set("Idempotency-Replayed", "true")
	}
	w.Header().Set("Location", statusURL)
	writeJSON(w, http.StatusAccepted, payload)
}

func (d Dependencies) buildAcceptedMutationPayload(
	r *http.Request,
	result revision.MutationResult,
	resourceField string,
	resource any,
	extra map[string]any,
) (map[string]any, string) {
	prefix := requestAPIPrefix(r)
	statusURL := prefix + "/operations/" + url.PathEscape(result.Operation.ID)
	agents := make([]map[string]any, 0, len(result.Agents))
	primaryRevision := int64(0)
	for _, agent := range result.Agents {
		applyStatus := result.Operation.Status
		if applyStatus == "" {
			applyStatus = "pending"
		}
		agentStatusURL := prefix + "/agents/" + url.PathEscape(agent.AgentID) + "/revisions/" + strconv.FormatInt(agent.DesiredRevision, 10)
		agents = append(agents, map[string]any{
			"agent_id": agent.AgentID, "desired_revision": agent.DesiredRevision,
			"apply_status": applyStatus, "status_url": agentStatusURL,
			"snapshot_digest": agent.SnapshotDigest, "no_op": agent.NoOp,
		})
		if agent.AgentID == result.Operation.PrimaryAgentID {
			primaryRevision = agent.DesiredRevision
		}
	}
	if primaryRevision == 0 && len(result.Agents) > 0 {
		primaryRevision = result.Agents[0].DesiredRevision
	}
	payload := clonePayload(extra)
	payload["ok"] = true
	payload["operation_id"] = result.Operation.ID
	payload["agent_id"] = result.Operation.PrimaryAgentID
	payload["desired_revision"] = primaryRevision
	payload["apply_status"] = result.Operation.Status
	payload["status_url"] = statusURL
	payload["no_op"] = result.NoOp
	payload["replayed"] = result.Replayed
	payload["agents"] = agents
	if resourceField != "" {
		payload[resourceField] = resource
	}
	if result.Replayed {
		d.restrictReplayedUsage(r.Context(), payload)
	}
	return payload, statusURL
}

// Both the executor's receipt and older HTTP envelopes may contain global
// counts or owner identifiers. Project these decoded JSON resources again
// under the caller's current permissions, including after a scope change.
func (d Dependencies) restrictReplayedUsage(ctx context.Context, payload map[string]any) {
	visible := d.serviceCertificateAccess(ctx)
	visible.projectReplayedService(payload)
	if plan, ok := payload["plan"].(map[string]any); ok {
		visible.projectReplayedService(plan)
	}
	if visible == nil {
		return
	}
	if agent, ok := payload["agent"].(map[string]any); ok {
		// A mutation response, like panelAgent(ctx, agent, nil), does not
		// carry the scoped service inventory.
		delete(agent, "services_count")
		delete(agent, "related_services_count")
	}
	if certificate, ok := payload["certificate"].(map[string]any); ok {
		if reports, found := certificate["agent_reports"].(map[string]any); found {
			certificate["agent_reports"] = mutationCertificateReports(ctx, d, reports)
		} else {
			delete(certificate, "agent_reports")
		}
	}
	if _, ok := payload["service"]; ok {
		// Certificate reissue warnings contain the original ID and issuer error.
		if warnings, ok := payload["warnings"].([]any); ok {
			filtered := make([]any, 0, len(warnings))
			for _, warning := range warnings {
				message, _ := warning.(string)
				var id int
				if _, err := fmt.Sscanf(message, "certificate %d", &id); err == nil && !visible(id) {
					continue
				}
				filtered = append(filtered, warning)
			}
			payload["warnings"] = filtered
		}
	}
	if plan, ok := payload["plan"].(map[string]any); ok {
		if cert, ok := plan["certificate"].(map[string]any); ok {
			if id, err := strconv.Atoi(fmt.Sprint(cert["certificate_id"])); err == nil && id > 0 && !visible(id) {
				delete(plan, "certificate")
			}
		}
		if listener, found := plan["listener"].(map[string]any); found {
			d.restrictReplayedPlanListener(ctx, listener)
		}
	}
	listener, ok := payload["listener"].(map[string]any)
	if !ok {
		return
	}
	delete(listener, "related_services_count")
	if _, managed := listener["managed_by_service_id"]; !managed {
		return
	}
	var resource service.RelayListener
	encoded, err := json.Marshal(listener)
	if err != nil || json.Unmarshal(encoded, &resource) != nil {
		delete(payload, "listener")
		return
	}
	row := d.relayListenerView(ctx).row(resource)
	if row.ManagedByService {
		listener["managed_by_service"] = true
	}
	if row.ManagedByServiceID == nil {
		delete(listener, "managed_by_service_id")
		listener["name"] = row.Name
	}
}

// Both the returned service and the service inside its plan can carry
// persisted cutover errors. Keep unrelated fields of legacy receipts intact.
func (visible serviceCertificateAccess) projectReplayedService(payload map[string]any) {
	resource, ok := payload["service"].(map[string]any)
	if !ok {
		return
	}
	var view service.ServiceView
	raw, err := json.Marshal(resource)
	if err != nil || json.Unmarshal(raw, &view) != nil {
		delete(payload, "service")
		return
	}
	projected := visible.project(view)
	if view.Certificate != projected.Certificate {
		resource["certificate"] = projected.Certificate
	}
	if view.State.Certificate != projected.State.Certificate || view.State.Cutover != projected.State.Cutover {
		resource["state"] = projected.State
	}
	if view.Cutover != projected.Cutover {
		resource["cutover"] = projected.Cutover
	}
	if view.Checks != nil {
		resource["checks"] = projected.Checks
	}
	if view.Remediations != nil {
		resource["remediations"] = projected.Remediations
	}
	if view.StatusReason != projected.StatusReason {
		resource["status_reason"] = projected.StatusReason
	}
}

// Service plans contain the listener ID and its name but no owner field.
// A generated name in a stored response may predate a permission change.
func (d Dependencies) restrictReplayedPlanListener(ctx context.Context, listener map[string]any) {
	name, _ := listener["name"].(string)
	id, generated := strings.CutPrefix(strings.ToLower(strings.TrimSpace(name)), "service-")
	if !generated {
		return
	}
	owner, err := strconv.Atoi(id)
	if err != nil || owner <= 0 {
		return
	}
	if usage := d.serviceUsage(ctx); usage != nil {
		if visible, err := usage.Visible(owner); err == nil && visible {
			return
		}
	}
	listenerID, err := strconv.Atoi(fmt.Sprint(listener["listener_id"]))
	if err != nil || listenerID <= 0 {
		delete(listener, "name")
		return
	}
	row := service.RelayListener{ID: listenerID, Name: name, ManagedByServiceID: &owner}
	listener["name"] = row.NameWithoutOwner()
}

func cachedMutationPayload(payload map[string]any, result revision.MutationResult) map[string]any {
	cached := clonePayload(payload)
	cached["operation"] = result.Operation
	if result.HTTPRequestFingerprint != "" {
		cached["http_request_fingerprint"] = result.HTTPRequestFingerprint
	}
	if result.ReplayResourceField != "" && len(result.ReplayResource) > 0 {
		cached["replay_resource_field"] = result.ReplayResourceField
		cached["replay_resource"] = result.ReplayResource
	}
	if len(result.ReplayExtra) > 0 {
		cached["replay_extra"] = result.ReplayExtra
	}
	return cached
}

func decodeMutationReplayResource(result revision.MutationResult) (string, any, bool, error) {
	field := strings.TrimSpace(result.ReplayResourceField)
	if field == "" || len(result.ReplayResource) == 0 {
		return "", nil, false, nil
	}
	var resource any
	if err := json.Unmarshal(result.ReplayResource, &resource); err != nil {
		return "", nil, false, err
	}
	return field, resource, true, nil
}

func decodeMutationReplayExtra(result revision.MutationResult) (map[string]any, bool, error) {
	if len(result.ReplayExtra) == 0 {
		return nil, false, nil
	}
	var extra map[string]any
	if err := json.Unmarshal(result.ReplayExtra, &extra); err != nil {
		return nil, false, err
	}
	if extra == nil {
		extra = map[string]any{}
	}
	return extra, true, nil
}

func (d Dependencies) replayPanelMutation(w http.ResponseWriter, r *http.Request) bool {
	if !isMutationMethod(r.Method) {
		return false
	}
	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if key == "" {
		return false
	}
	if len(key) > 256 {
		writeJSON(w, http.StatusBadRequest, errorPayload("Idempotency-Key is too long"))
		return true
	}
	fingerprint, err := panelMutationRequestFingerprint(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorPayload(err.Error()))
		return true
	}
	*r = *r.WithContext(revision.WithMutationHTTPRequestFingerprint(r.Context(), fingerprint))
	if d.RevisionService == nil {
		return false
	}
	payload, found, err := d.RevisionService.LoadMutationResponseByKey(
		r.Context(), panelMutationIdempotencyScope(r.Context()), key,
	)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorPayload("failed to load idempotency response"))
		return true
	}
	if !found {
		return false
	}
	storedFingerprint, _ := payload["http_request_fingerprint"].(string)
	if storedFingerprint == "" {
		return false
	}
	if storedFingerprint != fingerprint {
		writeJSON(w, http.StatusConflict, errorPayload("idempotency key was already used with a different request"))
		return true
	}
	if _, complete := payload["status_url"]; !complete {
		encoded, err := json.Marshal(payload)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, errorPayload("persisted idempotency response is invalid"))
			return true
		}
		var result revision.MutationResult
		if err := json.Unmarshal(encoded, &result); err != nil || result.Operation.ID == "" {
			writeJSON(w, http.StatusInternalServerError, errorPayload("persisted idempotency response is invalid"))
			return true
		}
		field, resource, hasResource, err := decodeMutationReplayResource(result)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, errorPayload("persisted mutation replay resource is invalid"))
			return true
		}
		extra, hasExtra, err := decodeMutationReplayExtra(result)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, errorPayload("persisted mutation replay response fields are invalid"))
			return true
		}
		if !hasResource && !hasExtra {
			writeJSON(w, http.StatusInternalServerError, errorPayload("persisted mutation replay response is incomplete"))
			return true
		}
		result.Replayed = true
		response, statusURL := d.buildAcceptedMutationPayload(r, result, field, resource, extra)
		if cached, err := json.Marshal(cachedMutationPayload(response, result)); err == nil {
			_ = d.RevisionService.SaveMutationResponse(
				r.Context(), panelMutationIdempotencyScope(r.Context()), key, result.Operation.ID, cached,
			)
		}
		w.Header().Set("Idempotency-Replayed", "true")
		w.Header().Set("Location", statusURL)
		writeJSON(w, http.StatusAccepted, response)
		return true
	}
	delete(payload, "operation")
	delete(payload, "http_request_fingerprint")
	delete(payload, "replay_resource_field")
	delete(payload, "replay_resource")
	delete(payload, "replay_extra")
	d.restrictReplayedUsage(r.Context(), payload)
	payload["replayed"] = true
	w.Header().Set("Idempotency-Replayed", "true")
	if statusURL, _ := payload["status_url"].(string); statusURL != "" {
		w.Header().Set("Location", statusURL)
	}
	writeJSON(w, http.StatusAccepted, payload)
	return true
}

func panelMutationRequestFingerprint(r *http.Request) (string, error) {
	var body []byte
	if r.Body != nil {
		limited := io.LimitReader(r.Body, maxIdempotentMutationBodyBytes+1)
		var err error
		body, err = io.ReadAll(limited)
		if err != nil {
			return "", fmt.Errorf("failed to read idempotent request body")
		}
		if len(body) > maxIdempotentMutationBodyBytes {
			return "", fmt.Errorf("idempotent request body is too large")
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
	}
	canonicalBody := body
	contentTypeJSON := strings.Contains(strings.ToLower(r.Header.Get("Content-Type")), "json")
	if len(body) > 0 && (contentTypeJSON || json.Valid(body)) {
		if !json.Valid(body) {
			return "", fmt.Errorf("invalid JSON body")
		}
		var value any
		decoder := json.NewDecoder(bytes.NewReader(body))
		decoder.UseNumber()
		if err := decoder.Decode(&value); err != nil {
			return "", fmt.Errorf("invalid JSON body")
		}
		encoded, err := json.Marshal(value)
		if err != nil {
			return "", fmt.Errorf("invalid JSON body")
		}
		canonicalBody = encoded
	}
	path := strings.TrimPrefix(r.URL.Path, requestAPIPrefix(r))
	digest := sha256.New()
	_, _ = digest.Write([]byte(strings.ToUpper(r.Method)))
	_, _ = digest.Write([]byte{0})
	_, _ = digest.Write([]byte(path))
	_, _ = digest.Write([]byte{0})
	_, _ = digest.Write([]byte(r.URL.Query().Encode()))
	// A different precondition is a different request. Leave the old
	// fingerprint unchanged for requests with no service preconditions.
	if strings.HasPrefix(path, "/services") {
		for _, name := range []string{"If-Match", "If-Service-Plan"} {
			if value := strings.TrimSpace(r.Header.Get(name)); value != "" {
				_, _ = digest.Write([]byte("\x00" + name + "=" + value))
			}
		}
	}
	_, _ = digest.Write([]byte{0})
	_, _ = digest.Write(canonicalBody)
	return hex.EncodeToString(digest.Sum(nil)), nil
}

func isMutationMethod(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

func (d Dependencies) writeRevisionAccepted(w http.ResponseWriter, r *http.Request, status service.AgentRevisionStatus, extra map[string]any) {
	prefix := requestAPIPrefix(r)
	statusURL := prefix + "/operations/" + url.PathEscape(status.OperationID)
	payload := clonePayload(extra)
	payload["ok"] = true
	payload["operation_id"] = status.OperationID
	payload["agent_id"] = status.AgentID
	payload["desired_revision"] = status.DesiredRevision
	payload["apply_status"] = status.ApplyStatus
	payload["status_url"] = statusURL
	payload["agents"] = []service.AgentRevisionStatus{status}
	payload["replayed"] = status.Replayed
	d.persistActionResponse(r, status.OperationID, status.HTTPRequestFingerprint, payload)
	if status.Replayed {
		w.Header().Set("Idempotency-Replayed", "true")
	}
	w.Header().Set("Location", statusURL)
	writeJSON(w, http.StatusAccepted, payload)
}

func (d Dependencies) writeOperationAccepted(w http.ResponseWriter, r *http.Request, status service.OperationStatus, extra map[string]any) {
	prefix := requestAPIPrefix(r)
	statusURL := prefix + "/operations/" + url.PathEscape(status.OperationID)
	desiredRevision := int64(0)
	if len(status.Agents) > 0 {
		desiredRevision = status.Agents[0].DesiredRevision
		for _, agent := range status.Agents {
			if agent.AgentID == status.PrimaryAgent {
				desiredRevision = agent.DesiredRevision
				break
			}
		}
	}
	payload := clonePayload(extra)
	payload["ok"] = true
	payload["operation_id"] = status.OperationID
	payload["agent_id"] = status.PrimaryAgent
	payload["desired_revision"] = desiredRevision
	payload["apply_status"] = status.ApplyStatus
	payload["status_url"] = statusURL
	payload["no_op"] = status.NoOp
	payload["agents"] = status.Agents
	payload["replayed"] = status.Replayed
	d.persistActionResponse(r, status.OperationID, status.HTTPRequestFingerprint, payload)
	if status.Replayed {
		w.Header().Set("Idempotency-Replayed", "true")
	}
	w.Header().Set("Location", statusURL)
	writeJSON(w, http.StatusAccepted, payload)
}

func (d Dependencies) persistActionResponse(r *http.Request, operationID, fingerprint string, payload map[string]any) {
	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if key == "" || d.RevisionService == nil {
		return
	}
	cached := clonePayload(payload)
	if fingerprint != "" {
		cached["http_request_fingerprint"] = fingerprint
	}
	encoded, err := json.Marshal(cached)
	if err != nil {
		return
	}
	_ = d.RevisionService.SaveMutationResponse(
		r.Context(), panelMutationIdempotencyScope(r.Context()), key, operationID, encoded,
	)
}

func panelMutationIdempotencyScope(ctx context.Context) string {
	scope, _, _ := revision.MutationIdempotencyFromContext(ctx)
	if scope == "" {
		return service.PanelIdempotencyScope
	}
	return scope
}

func clonePayload(input map[string]any) map[string]any {
	result := make(map[string]any, len(input)+8)
	for key, value := range input {
		result[key] = value
	}
	return result
}

func requestAPIPrefix(r *http.Request) string {
	if strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/api" {
		return "/api"
	}
	return "/panel-api"
}

func (d Dependencies) handleOperationStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	if !d.requireRevisionService(w) {
		return
	}
	status, err := d.RevisionService.GetOperationStatus(r.Context(), r.PathValue("operationID"))
	if err != nil {
		d.writeRevisionError(w, err)
		return
	}
	if err := d.authorizeOperationStatus(r, status, authz.PermissionResourceRead); err != nil {
		writeAccessError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "operation": status})
}

func (d Dependencies) handleOperationDismiss(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	if !d.requireRevisionService(w) {
		return
	}
	current, err := d.RevisionService.GetOperationStatus(r.Context(), r.PathValue("operationID"))
	if err != nil {
		d.writeRevisionError(w, err)
		return
	}
	if err := d.authorizeOperationStatus(r, current, authz.PermissionResourceWrite); err != nil {
		writeAccessError(w, err)
		return
	}
	status, err := d.RevisionService.DismissOperation(r.Context(), r.PathValue("operationID"))
	if err != nil {
		d.writeRevisionError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "operation": status})
}

func (d Dependencies) authorizeOperationStatus(r *http.Request, status service.OperationStatus, permission string) error {
	actor, found := actorFromRequest(r)
	if !found || actor.Bootstrap || d.AccessManager == nil {
		return nil
	}
	agentIDs := make(map[string]struct{}, len(status.Agents)+1)
	if status.PrimaryAgent != "" {
		agentIDs[status.PrimaryAgent] = struct{}{}
	}
	for _, agent := range status.Agents {
		if agent.AgentID != "" {
			agentIDs[agent.AgentID] = struct{}{}
		}
	}
	if len(agentIDs) == 0 {
		return d.AccessManager.Authorize(r.Context(), actor, authz.PermissionSystemAdmin, "operation", status.OperationID, "")
	}
	for agentID := range agentIDs {
		if err := d.AccessManager.AuthorizeResource(r.Context(), actor, permission, "agent", agentID); err != nil {
			return err
		}
	}
	return nil
}

func (d Dependencies) handleAgentRevisionStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	if !d.requireRevisionService(w) {
		return
	}
	revisionNumber, ok := parseRevisionPath(w, r.PathValue("revision"))
	if !ok {
		return
	}
	status, err := d.RevisionService.GetAgentRevisionStatus(r.Context(), r.PathValue("agentID"), revisionNumber)
	if err != nil {
		d.writeRevisionError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "revision": status})
}

func (d Dependencies) handleRevisionRetry(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	if !d.requireRevisionService(w) {
		return
	}
	revisionNumber, ok := parseRevisionPath(w, r.PathValue("revision"))
	if !ok {
		return
	}
	status, err := d.RevisionService.Retry(r.Context(), r.PathValue("agentID"), revisionNumber)
	if err != nil {
		d.writeRevisionError(w, err)
		return
	}
	d.writeRevisionAccepted(w, r, status, nil)
}

func (d Dependencies) handleRevisionRollback(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	if !d.requireRevisionService(w) {
		return
	}
	status, err := d.RevisionService.Rollback(r.Context(), r.PathValue("agentID"))
	if err != nil {
		d.writeRevisionError(w, err)
		return
	}
	d.writeOperationAccepted(w, r, status, nil)
}

func (d Dependencies) handleRevisionEvents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	if !d.requireRevisionService(w) {
		return
	}
	after, err := parseUintQuery(r, "after")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorPayload(err.Error()))
		return
	}
	limit, err := parseIntQuery(r, "limit")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorPayload(err.Error()))
		return
	}
	operationID := strings.TrimSpace(r.URL.Query().Get("operation_id"))
	agentID := strings.TrimSpace(r.URL.Query().Get("agent_id"))
	actor, hasActor := actorFromRequest(r)
	if d.AccessManager != nil && hasActor && !actor.Bootstrap {
		if agentID != "" {
			if err := d.AccessManager.AuthorizeResource(r.Context(), actor, authz.PermissionResourceRead, "agent", agentID); err != nil {
				writeAccessError(w, err)
				return
			}
		}
		if operationID != "" {
			status, err := d.RevisionService.GetOperationStatus(r.Context(), operationID)
			if err != nil {
				d.writeRevisionError(w, err)
				return
			}
			if err := d.authorizeOperationStatus(r, status, authz.PermissionResourceRead); err != nil {
				writeAccessError(w, err)
				return
			}
		}
	}
	var page service.RevisionEventPage
	if d.AccessManager != nil && hasActor && !actor.Bootstrap && !actor.Has(authz.PermissionAll) && operationID == "" && agentID == "" {
		page, err = d.listVisibleRevisionEvents(r, after, limit)
	} else {
		page, err = d.RevisionService.ListEvents(r.Context(), service.RevisionEventQuery{
			AfterID: after, Limit: limit, OperationID: operationID, AgentID: agentID,
		})
	}
	if err != nil {
		d.writeRevisionError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "events": page.Events, "next_cursor": page.NextCursor, "has_more": page.HasMore,
	})
}

func (d Dependencies) listVisibleRevisionEvents(r *http.Request, after uint64, limit int) (service.RevisionEventPage, error) {
	agents, err := d.AgentService.List(r.Context())
	if err != nil {
		return service.RevisionEventPage{}, err
	}
	agents, err = d.filterAgents(r.Context(), agents)
	if err != nil {
		return service.RevisionEventPage{}, err
	}
	effectiveLimit := limit
	if effectiveLimit <= 0 {
		effectiveLimit = 100
	}
	if effectiveLimit > 500 {
		effectiveLimit = 500
	}
	events := make([]service.RevisionEvent, 0, effectiveLimit)
	hasMore := false
	for _, agent := range agents {
		agentPage, err := d.RevisionService.ListEvents(r.Context(), service.RevisionEventQuery{AfterID: after, Limit: effectiveLimit, AgentID: agent.ID})
		if err != nil {
			return service.RevisionEventPage{}, err
		}
		events = append(events, agentPage.Events...)
		hasMore = hasMore || agentPage.HasMore
	}
	sort.Slice(events, func(i, j int) bool { return events[i].ID < events[j].ID })
	if len(events) > effectiveLimit {
		events = events[:effectiveLimit]
		hasMore = true
	}
	nextCursor := after
	if len(events) > 0 {
		nextCursor = events[len(events)-1].ID
	}
	return service.RevisionEventPage{Events: events, NextCursor: nextCursor, HasMore: hasMore}, nil
}

func (d Dependencies) handleRemoteRevisionPull(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	agent, ok := d.authenticateRevisionAgent(w, r)
	if !ok || !d.requireRevisionService(w) {
		return
	}
	result, err := d.RevisionService.PullRemoteRevision(r.Context(), agent.ID)
	if err != nil {
		d.writeRevisionError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "revision": result})
}

func (d Dependencies) handleRemoteRevisionStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	agent, ok := d.authenticateRevisionAgent(w, r)
	if !ok || !d.requireRevisionService(w) {
		return
	}
	revisionNumber, ok := parseRevisionPath(w, r.PathValue("revision"))
	if !ok {
		return
	}
	var input service.RemoteRevisionStart
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, errorPayload("invalid JSON body"))
		return
	}
	if input.Revision != revisionNumber {
		writeJSON(w, http.StatusBadRequest, errorPayload("revision in body must match path"))
		return
	}
	status, err := d.RevisionService.StartRemoteRevision(r.Context(), agent.ID, input)
	if err != nil {
		d.writeRevisionError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "revision": status})
}

func (d Dependencies) handleRemoteRevisionReport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	agent, ok := d.authenticateRevisionAgent(w, r)
	if !ok || !d.requireRevisionService(w) {
		return
	}
	revisionNumber, ok := parseRevisionPath(w, r.PathValue("revision"))
	if !ok {
		return
	}
	var input service.RemoteRevisionReport
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, errorPayload("invalid JSON body"))
		return
	}
	if input.Revision != revisionNumber {
		writeJSON(w, http.StatusBadRequest, errorPayload("revision in body must match path"))
		return
	}
	status, err := d.RevisionService.ReportRemoteRevision(r.Context(), agent.ID, input)
	if err != nil {
		d.writeRevisionError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "revision": status})
}

func (d Dependencies) authenticateRevisionAgent(w http.ResponseWriter, r *http.Request) (service.AgentSummary, bool) {
	return d.authenticateAgentRequest(w, r)
}

func (d Dependencies) requireRevisionService(w http.ResponseWriter) bool {
	if d.RevisionService != nil {
		return true
	}
	writeJSON(w, http.StatusServiceUnavailable, errorPayload("revision service unavailable"))
	return false
}

func (d Dependencies) writeRevisionError(w http.ResponseWriter, err error) {
	status, payload := mapServiceError(err)
	writeJSON(w, status, payload)
}

func parseRevisionPath(w http.ResponseWriter, raw string) (int64, bool) {
	value, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || value < 0 {
		writeJSON(w, http.StatusBadRequest, errorPayload("invalid revision"))
		return 0, false
	}
	return value, true
}

func parseUintQuery(r *http.Request, name string) (uint64, error) {
	raw := strings.TrimSpace(r.URL.Query().Get(name))
	if raw == "" {
		return 0, nil
	}
	value, err := strconv.ParseUint(raw, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid %s cursor", name)
	}
	return value, nil
}

func parseIntQuery(r *http.Request, name string) (int, error) {
	raw := strings.TrimSpace(r.URL.Query().Get(name))
	if raw == "" {
		return 0, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 {
		return 0, fmt.Errorf("invalid %s", name)
	}
	return value, nil
}
