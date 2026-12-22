package service

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

type ServiceHistoryNode struct {
	AgentID  string `json:"agent_id"`
	Revision int64  `json:"revision"`
	State    string `json:"state"`
}

type ServiceHistoryItem struct {
	Version       string               `json:"version"`
	Action        string               `json:"action"`
	Source        string               `json:"source"`
	Actor         string               `json:"actor"`
	CreatedAt     time.Time            `json:"created_at"`
	OperationID   string               `json:"operation_id,omitempty"`
	Status        string               `json:"status"`
	Nodes         []ServiceHistoryNode `json:"nodes"`
	ChangedFields []string             `json:"changed_fields"`
	Config        storage.Service      `json:"config"`
	Restorable    bool                 `json:"restorable"`
	Reason        string               `json:"reason,omitempty"`
}

type ServiceHistory struct {
	CurrentVersion  string               `json:"current_version"`
	EarliestVersion string               `json:"earliest_version"`
	Retention       string               `json:"retention"`
	Items           []ServiceHistoryItem `json:"items"`
}

const (
	ServiceUnpublishedVersion = "unpublished"
	restoreWarning            = "Restoring configuration cannot recall notifications, issued certificates or disconnected sessions. Shared resources are retained."
)

var ErrServiceHistoryUnavailable = storage.ErrServiceHistoryUnavailable

func serviceRestoreBlock(current storage.Service, currentDigest string, row storage.ServiceHistoryRow, target storage.Service, facts *serviceFacts) string {
	switch {
	case row.Version == current.ConfigVersion:
		return "current_version"
	case current.State.Cutover != nil:
		return "cutover_in_progress"
	case serviceIsDeleting(current):
		return "deletion_in_progress"
	case currentDigest == "" || row.ProtectedDigest != currentDigest:
		return "protected_fields_changed"
	case row.Action == "service.delete":
		return "deletion"
	}
	dependencies, valid := storage.ServiceDependencyDigest(target, facts.listenerRows, facts.egressProfiles)
	if !valid || dependencies != row.DependencyDigest {
		return "dependency_changed"
	}
	if !serviceRestorableChange(current, target) {
		return "no_restorable_changes"
	}
	return ""
}

func serviceRestorableChange(current, target storage.Service) bool {
	business := func(s storage.Service) storage.Service {
		config, _ := storage.ServiceHistoryConfig(s)
		if config.Routing.ManagedListenerID > 0 || config.Routing.PathMode == storage.ServicePathAuto {
			config.Routing.ManagedListenerID = 0
			config.Routing.RelayLayers = nil
		}
		return config
	}
	return len(storage.ServiceHistoryFields(business(current), business(target))) != 0
}

func (s *ServiceService) historyDependencies(ctx context.Context) (*serviceFacts, error) {
	listeners, err := s.store.ListRelayListeners(ctx, "")
	if err != nil {
		return nil, err
	}
	profiles, err := s.store.ListEgressProfiles(ctx)
	if err != nil {
		return nil, err
	}
	return &serviceFacts{listenerRows: listeners, egressProfiles: profiles}, nil
}

func (s *ServiceService) History(ctx context.Context, id int) (ServiceHistory, error) {
	db, ok := s.store.(*storage.GormStore)
	if !ok {
		return ServiceHistory{}, ErrServiceHistoryUnavailable
	}
	current, found, err := db.GetService(ctx, id)
	if err != nil {
		return ServiceHistory{}, err
	}
	if !found {
		return ServiceHistory{}, ErrServiceNotFound
	}
	rows, err := db.ServiceHistory(ctx, current)
	if err != nil {
		return ServiceHistory{}, err
	}
	if len(rows) == 0 || rows[0].Version != current.ConfigVersion {
		return ServiceHistory{}, ErrServiceHistoryUnavailable
	}
	ids := []string{}
	for _, row := range rows {
		if strings.HasPrefix(row.OperationID, "op-") {
			ids = append(ids, row.OperationID)
		}
	}
	ops, nodes, err := db.ServiceChangeProgress(ctx, ids)
	if err != nil {
		return ServiceHistory{}, err
	}
	statuses := map[string]string{}
	revisions := map[string][]ServiceHistoryNode{}
	for _, op := range ops {
		statuses[op.ID] = op.Status
	}
	for _, rev := range nodes {
		revisions[rev.OperationID] = append(revisions[rev.OperationID], ServiceHistoryNode{AgentID: rev.AgentID, Revision: rev.Revision, State: rev.State})
	}
	history := ServiceHistory{CurrentVersion: current.ConfigVersion, EarliestVersion: rows[len(rows)-1].Version, Retention: "until_service_deleted", Items: make([]ServiceHistoryItem, 0, len(rows))}
	_, digest := storage.ServiceHistoryConfig(current)
	facts, err := s.historyDependencies(ctx)
	if err != nil {
		return ServiceHistory{}, err
	}
	for _, row := range rows {
		item := ServiceHistoryItem{Version: row.Version, Action: row.Action, Source: row.Source, Actor: row.Actor, CreatedAt: row.CreatedAt, OperationID: row.OperationID, Status: "saved", Nodes: []ServiceHistoryNode{}}
		if status := statuses[row.OperationID]; status != "" {
			item.Status = status
		}
		if evidence := revisions[row.OperationID]; len(evidence) > 0 {
			item.Nodes = evidence
		}
		if err := json.Unmarshal([]byte(row.ConfigJSON), &item.Config); err != nil {
			return ServiceHistory{}, ErrServiceHistoryUnavailable
		}
		if err := json.Unmarshal([]byte(row.ChangedFieldsJSON), &item.ChangedFields); err != nil {
			return ServiceHistory{}, ErrServiceHistoryUnavailable
		}
		item.Config, _ = storage.ServiceHistoryConfig(item.Config)
		item.Reason = serviceRestoreBlock(current, digest, row, item.Config, facts)
		item.Restorable = item.Reason == ""
		history.Items = append(history.Items, item)
	}
	return history, nil
}

// restoreInput reconstructs only business inputs. The normal planner handles
// current permissions, resource conflicts, quota, listener and certificate
// dependencies. In particular an old entry token or revision is never copied.
func (s *ServiceService) restoreInput(ctx context.Context, id int, version string) (ServiceInput, error) {
	db, ok := s.store.(*storage.GormStore)
	if !ok {
		return ServiceInput{}, ErrServiceHistoryUnavailable
	}
	if _, required := ctx.Value(serviceVersionKey{}).(string); !required {
		return ServiceInput{}, ErrServiceVersionRequired
	}
	current, found, err := db.GetService(ctx, id)
	if err != nil {
		return ServiceInput{}, err
	}
	if !found {
		return ServiceInput{}, ErrServiceNotFound
	}
	if err := checkServiceVersion(ctx, current); err != nil {
		return ServiceInput{}, err
	}
	if current.State.Cutover != nil || serviceIsDeleting(current) {
		return ServiceInput{}, newConflictError("complete or cancel the entry cutover or wait for deletion before restoring")
	}
	if version == ServiceUnpublishedVersion {
		if !current.Enabled {
			return ServiceInput{}, newConflictError("service is already unpublished (no_restorable_changes)")
		}
		current.Enabled = false
		return serviceInputFromService(current), nil
	}
	row, found, err := db.ServiceHistoryVersion(ctx, current, version)
	if err != nil {
		return ServiceInput{}, err
	}
	if !found {
		return ServiceInput{}, ErrServiceNotFound
	}
	safe, digest := storage.ServiceHistoryConfig(current)
	var target storage.Service
	if err := json.Unmarshal([]byte(row.ConfigJSON), &target); err != nil || target.ID != current.ID || target.Kind != current.Kind {
		return ServiceInput{}, ErrServiceHistoryUnavailable
	}
	target, _ = storage.ServiceHistoryConfig(target)
	facts, err := s.historyDependencies(ctx)
	if err != nil {
		return ServiceInput{}, err
	}
	if reason := serviceRestoreBlock(current, digest, row, target, facts); reason != "" {
		return ServiceInput{}, newConflictError("cannot restore this version (%s); review the current configuration, referenced resources and credentials", reason)
	}
	// Protected inputs may only come from the live version and may not be
	// redirected to a different backend carrying old credentials.
	if current.Entry.FrontendURL != safe.Entry.FrontendURL {
		if target.Entry.FrontendURL != safe.Entry.FrontendURL {
			return ServiceInput{}, newConflictError("frontend credentials require review")
		}
		target.Entry.FrontendURL = current.Entry.FrontendURL
	}
	for i, backend := range current.Backends {
		if backend.URL != safe.Backends[i].URL {
			if i >= len(target.Backends) || target.Backends[i].URL != safe.Backends[i].URL {
				return ServiceInput{}, newConflictError("backend credentials require review")
			}
			target.Backends[i].URL = backend.URL
		}
	}
	if current.PolicyRef != nil && (len(current.PolicyRef.Overlay) > 0 || len(current.PolicyRef.StageModes) > 0) {
		if target.PolicyRef == nil || target.PolicyRef.ID != current.PolicyRef.ID {
			return ServiceInput{}, newConflictError("policy reference requires review")
		}
		target.PolicyRef = current.PolicyRef
	}
	target.Entry.ProxyEntryAuth = current.Entry.ProxyEntryAuth
	target.Options.BasicAuth = current.Options.BasicAuth
	target.Options.CustomHeaders = current.Options.CustomHeaders
	target.Options.ResponseHeaders = current.Options.ResponseHeaders
	target.Options.UserAgent = current.Options.UserAgent
	target.Options.LegacyUnmapped = current.Options.LegacyUnmapped
	if target.Routing.ManagedListenerID > 0 {
		// A service-owned relay may have been collected or its numeric ID reused.
		// Re-plan it from the original request, never claim the old ID.
		target.Routing.RelayLayers = nil
		target.Routing.ManagedListenerID = 0
	}
	return serviceInputFromService(target), nil
}

func (s *ServiceService) PreviewRestore(ctx context.Context, id int, version string) (ServicePreview, error) {
	input, err := s.restoreInput(ctx, id, version)
	if err != nil {
		return ServicePreview{}, err
	}
	preview, err := s.Preview(ctx, &id, input)
	if err != nil {
		return ServicePreview{}, err
	}
	if preview.Plan != nil {
		preview.Plan.Warnings = append(preview.Plan.Warnings, restoreWarning)
	}
	return preview, nil
}

func (s *ServiceService) Restore(ctx context.Context, id int, version string) (ServiceMutationResult, error) {
	unlock := s.lockService(id)
	defer unlock()
	ctx = context.WithValue(ctx, serviceRestoreKey{}, version)
	ctx, replay, err := s.startServiceChange(ctx, "service.update", id, version)
	if err != nil {
		return ServiceMutationResult{}, err
	}
	if replay != nil {
		return *replay, nil
	}
	input, err := s.restoreInput(ctx, id, version)
	if err != nil {
		return ServiceMutationResult{}, err
	}
	result, err := s.updateLocked(ctx, id, input)
	if err != nil {
		return ServiceMutationResult{}, err
	}
	result.Warnings = append(result.Warnings, restoreWarning)
	return result, nil
}
