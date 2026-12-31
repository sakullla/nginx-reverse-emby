package http

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

type serviceHistoryAPI interface {
	History(context.Context, int) (service.ServiceHistory, error)
	PreviewRestore(context.Context, int, string) (service.ServicePreview, error)
	Restore(context.Context, int, string) (service.ServiceMutationResult, error)
}

// serviceChangeContext binds a request to the version the caller read. It is
// used by all individual changes, including retry and cutover operations.
func serviceChangeContext(r *http.Request, requireVersion bool) context.Context {
	actor, _ := actorFromRequest(r)
	ctx := service.WithServiceChangeSource(r.Context(), "panel", actor.ID)
	ctx = service.WithServicePlanToken(ctx, r.Header.Get("If-Service-Plan"))
	version := strings.TrimSpace(r.Header.Get("If-Match"))
	if len(version) >= 2 && version[0] == '"' && version[len(version)-1] == '"' {
		version = version[1 : len(version)-1]
	}
	if requireVersion || version != "" {
		ctx = service.WithServiceVersion(ctx, version)
	}
	return ctx
}

func (d Dependencies) handleServiceHistory(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		writeJSON(w, http.StatusMethodNotAllowed, errorPayload("method not allowed"))
		return
	}
	api, ok := d.ServiceService.(serviceHistoryAPI)
	if !ok {
		writeServiceError(w, service.ErrServiceHistoryUnavailable)
		return
	}
	id, ok := servicePathID(w, r)
	if !ok {
		return
	}
	if !d.authorizeServiceID(w, r, id) {
		return
	}
	history, err := api.History(r.Context(), id)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	actor, _ := actorFromRequest(r)
	canRestore := actor.Bootstrap || actor.Has(authz.PermissionSystemAdmin)
	// A current entry binding does not grant access to the previous node or
	// its topology. Keep earlier configurations out of restricted responses.
	if !canRestore {
		for i := range history.Items {
			item := &history.Items[i]
			item.Actor = ""
			item.Restorable = false
			item.Reason = "permission_denied"
			item.Config = storage.Service{}
			item.Nodes = nil
			item.OperationID = ""
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("ETag", strconv.Quote(history.CurrentVersion))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "history": history, "can_restore": canRestore})
}

func (d Dependencies) handleServiceRestore(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		writeJSON(w, http.StatusMethodNotAllowed, errorPayload("method not allowed"))
		return
	}
	api, ok := d.ServiceService.(serviceHistoryAPI)
	if !ok {
		writeServiceError(w, service.ErrServiceHistoryUnavailable)
		return
	}
	id, ok := servicePathID(w, r)
	if !ok {
		return
	}
	actor, found := actorFromRequest(r)
	if !found || !actor.Bootstrap && !actor.Has(authz.PermissionSystemAdmin) {
		writeAccessError(w, authz.ErrForbidden)
		return
	}
	if !d.authorizeServiceID(w, r, id) {
		return
	}
	var request struct {
		Version string `json:"version"`
		Preview bool   `json:"preview"`
	}
	if !readServiceJSON(w, r, &request) {
		return
	}
	version := strings.TrimSpace(request.Version)
	if version == "" {
		writeJSON(w, http.StatusBadRequest, errorPayload("restore version is required"))
		return
	}
	ctx := serviceChangeContext(r, true)
	if request.Preview {
		preview, err := api.PreviewRestore(ctx, id, version)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		preview.Plan = d.serviceCertificateAccess(ctx).plan(preview.Plan)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "preview": preview})
		return
	}
	result, err := api.Restore(ctx, id, version)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	d.writeServiceMutation(w, r, http.StatusOK, result)
}
