package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/control"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	modulepki "github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/pki"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/observability"
	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/pkicrypto"
)

type remoteAgentTaskHandler struct {
	diagnostics control.TaskHandler
	pki         *remotePKIHeartbeatHandler

	reconcileMu sync.RWMutex
	reconcile   func(context.Context) error

	channelMu sync.RWMutex
	channels  control.ChannelManager

	transferMu sync.RWMutex
	transfers  control.NodeTransferManager

	accessLogsMu sync.RWMutex
	accessLogs   *observability.AccessLogStore
}

func newRemoteAgentTaskHandler(diagnostics control.TaskHandler, pki *remotePKIHeartbeatHandler) *remoteAgentTaskHandler {
	return &remoteAgentTaskHandler{diagnostics: diagnostics, pki: pki}
}

func (h *remoteAgentTaskHandler) setNodeTransferManager(manager control.NodeTransferManager) {
	if h == nil {
		return
	}
	h.transferMu.Lock()
	h.transfers = manager
	h.transferMu.Unlock()
}

func (h *remoteAgentTaskHandler) setAccessLogStore(store *observability.AccessLogStore) {
	if h == nil {
		return
	}
	h.accessLogsMu.Lock()
	h.accessLogs = store
	h.accessLogsMu.Unlock()
}

func (h *remoteAgentTaskHandler) accessLogStore() *observability.AccessLogStore {
	if h == nil {
		return nil
	}
	h.accessLogsMu.RLock()
	defer h.accessLogsMu.RUnlock()
	return h.accessLogs
}

func (h *remoteAgentTaskHandler) setTunnelSecurityReconciler(reconcile func(context.Context) error) {
	if h == nil {
		return
	}
	h.reconcileMu.Lock()
	h.reconcile = reconcile
	h.reconcileMu.Unlock()
}

func (h *remoteAgentTaskHandler) HandleTask(ctx context.Context, task control.TaskMessage) (map[string]any, error) {
	if h == nil {
		return nil, errors.New("agent task handler is unavailable")
	}
	switch strings.TrimSpace(task.TaskType) {
	case control.TaskTypePKISecurityUpdate:
		return h.handlePKISecurityUpdate(ctx, task.RawPayload)
	case control.TaskTypePKIForceRotation:
		return h.handlePKIForceRotation(ctx, task.RawPayload)
	case control.TaskTypeChannelEnsure, control.TaskTypeChannelTeardown, control.TaskTypeChannelStatus, control.TaskTypeChannelProbe:
		return h.handleChannelTask(ctx, task)
	case control.TaskTypeNodeTransferServe, control.TaskTypeNodeTransferReceive, control.TaskTypeNodeTransferStatus, control.TaskTypeNodeTransferClose:
		return h.handleNodeTransferTask(ctx, task)
	case control.TaskTypeQueryAccessLogs, control.TaskTypeQueryAgentLogs:
		return control.HandleLogQueryTask(task, h.accessLogStore(), observability.DefaultProcessLogBuffer())
	default:
		if h.diagnostics == nil {
			return nil, fmt.Errorf("unsupported task type %q", task.TaskType)
		}
		return h.diagnostics.HandleTask(ctx, task)
	}
}

func (h *remoteAgentTaskHandler) handlePKISecurityUpdate(ctx context.Context, payload map[string]any) (map[string]any, error) {
	if h.pki == nil {
		return nil, errors.New("remote PKI task handler is unavailable")
	}
	snapshot, err := taskPKISecuritySnapshot(payload)
	if err != nil {
		return nil, err
	}
	if err := h.pki.ApplyHeartbeat(ctx, control.PKIHeartbeatReply{
		Security: &snapshot,
		Status:   &model.PKIControlStatus{Status: "ready"},
	}); err != nil {
		return nil, fmt.Errorf("apply PKI security task: %w", err)
	}
	h.reconcileMu.RLock()
	reconcile := h.reconcile
	h.reconcileMu.RUnlock()
	if reconcile != nil {
		if err := reconcile(ctx); err != nil {
			return nil, fmt.Errorf("fence relay runtime after PKI security task: %w", err)
		}
	}
	return map[string]any{
		"pki_domain_id":     snapshot.PKIDomainID,
		"pki_epoch":         snapshot.PKIEpoch,
		"security_revision": snapshot.SecurityRevision,
	}, nil
}

func (h *remoteAgentTaskHandler) handlePKIForceRotation(ctx context.Context, payload map[string]any) (map[string]any, error) {
	if h.pki == nil {
		return nil, errors.New("remote PKI task handler is unavailable")
	}
	identityID, _ := payload["identity_id"].(string)
	identityID = strings.TrimSpace(identityID)
	if identityID == "" {
		return nil, errors.New("identity_id is required")
	}
	identityKind, _ := payload["identity_kind"].(string)
	listenerID, _ := payload["listener_id"].(string)
	var targetGeneration int64
	if raw, found := payload["ca_generation"]; found {
		encoded, err := json.Marshal(raw)
		if err != nil || json.Unmarshal(encoded, &targetGeneration) != nil || targetGeneration <= 0 {
			return nil, errors.New("ca_generation must be a positive integer")
		}
	}
	pending, err := h.pki.forceRotation(ctx, identityID, identityKind, listenerID, targetGeneration)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"identity_id": identityID,
		"request_id":  pending.Request.RequestID,
	}, nil
}

func (h *remotePKIHeartbeatHandler) forceRotation(ctx context.Context, identityID, identityKind, listenerID string, targetGeneration int64) (modulepki.PendingEnrollment, error) {
	identityKind = strings.TrimSpace(identityKind)
	listenerID = strings.TrimSpace(listenerID)
	switch identityKind {
	case model.PKIIdentityKindAgent:
		return h.forceAgentRotation(ctx, identityID, targetGeneration)
	case model.PKIIdentityKindListener:
		return h.forceListenerRotation(ctx, identityID, listenerID, targetGeneration)
	case "":
		if _, err := h.store.LoadActiveCredential(remoteAgentPKIStorageIdentity); err == nil {
			return h.forceAgentRotation(ctx, identityID, targetGeneration)
		}
		for _, listener := range h.relayListeners() {
			if strings.TrimSpace(listener.PKIIdentityID) == strings.TrimSpace(identityID) {
				return h.forceListenerRotation(ctx, identityID, fmt.Sprint(listener.ID), targetGeneration)
			}
		}
		return modulepki.PendingEnrollment{}, fmt.Errorf("forced PKI rotation identity %q is not projected by this agent", identityID)
	default:
		return modulepki.PendingEnrollment{}, fmt.Errorf("unsupported PKI identity kind %q", identityKind)
	}
}

func taskPKISecuritySnapshot(payload map[string]any) (model.PKISecuritySnapshot, error) {
	key := "pki_security"
	if _, present := payload["pki_security_v2"]; present {
		key = "pki_security_v2"
	}
	raw, ok := payload[key]
	if !ok || raw == nil {
		return model.PKISecuritySnapshot{}, fmt.Errorf("%s is required", key)
	}
	snapshot, ok := raw.(model.PKISecuritySnapshot)
	if !ok {
		encoded, err := json.Marshal(raw)
		if err != nil {
			return model.PKISecuritySnapshot{}, fmt.Errorf("encode %s task payload: %w", key, err)
		}
		decoder := json.NewDecoder(bytes.NewReader(encoded))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&snapshot); err != nil {
			return model.PKISecuritySnapshot{}, fmt.Errorf("decode %s task payload: %w", key, err)
		}
	}
	if key == "pki_security_v2" && snapshot.FormatVersion != pkicrypto.SnapshotV2 {
		return model.PKISecuritySnapshot{}, errors.New("version-two PKI task has an invalid snapshot format")
	}
	return snapshot, nil
}

func (h *remotePKIHeartbeatHandler) forceAgentRotation(ctx context.Context, identityID string, targetGeneration int64) (modulepki.PendingEnrollment, error) {
	if h == nil || h.store == nil {
		return modulepki.PendingEnrollment{}, errors.New("remote PKI store is unavailable")
	}
	if err := ctx.Err(); err != nil {
		return modulepki.PendingEnrollment{}, err
	}
	active, err := h.store.LoadActiveCredential(remoteAgentPKIStorageIdentity)
	if err != nil {
		return modulepki.PendingEnrollment{}, fmt.Errorf("load active PKI credential for forced rotation: %w", err)
	}
	credentialIdentity := strings.TrimSpace(active.Manifest.Credential.IdentityID)
	if credentialIdentity == "" || credentialIdentity != strings.TrimSpace(identityID) {
		return modulepki.PendingEnrollment{}, fmt.Errorf("forced PKI rotation identity %q does not own the active agent credential", identityID)
	}
	security, err := h.store.LoadSecuritySnapshot()
	if err != nil {
		return modulepki.PendingEnrollment{}, fmt.Errorf("load PKI security state for forced rotation: %w", err)
	}
	if err := validateRemoteAgentCredentialOwner(active, security, h.agentID); err != nil {
		return modulepki.PendingEnrollment{}, err
	}
	pending, err := h.store.PendingEnrollments()
	if err != nil {
		return modulepki.PendingEnrollment{}, fmt.Errorf("enumerate PKI enrollments for forced rotation: %w", err)
	}
	pending, err = h.reconcilePendingRejection(pending)
	if err != nil {
		return modulepki.PendingEnrollment{}, err
	}
	state := renewalStateForCredential(active, h.agentID)
	state.DueAt = h.currentTime()
	if _, err := h.store.SaveRenewalState(remoteAgentPKIStorageIdentity, state); err != nil {
		return modulepki.PendingEnrollment{}, fmt.Errorf("schedule forced PKI rotation: %w", err)
	}
	pending, err = h.ensureAgentRenewalPending(ctx, pending, targetGeneration)
	if err != nil {
		return modulepki.PendingEnrollment{}, err
	}
	enrollment, err := findRemoteAgentEnrollment(pending)
	if err != nil {
		return modulepki.PendingEnrollment{}, err
	}
	if enrollment == nil {
		return modulepki.PendingEnrollment{}, errors.New("forced PKI rotation did not create a replayable enrollment")
	}
	return clonePendingEnrollment(*enrollment), nil
}

func (h *remotePKIHeartbeatHandler) forceListenerRotation(ctx context.Context, identityID, listenerID string, targetGeneration int64) (modulepki.PendingEnrollment, error) {
	if h == nil || h.store == nil {
		return modulepki.PendingEnrollment{}, errors.New("remote PKI store is unavailable")
	}
	if err := ctx.Err(); err != nil {
		return modulepki.PendingEnrollment{}, err
	}
	listenerID = strings.TrimSpace(listenerID)
	var listener *model.RelayListener
	for _, candidate := range h.relayListeners() {
		if fmt.Sprint(candidate.ID) == listenerID && strings.TrimSpace(candidate.PKIIdentityID) == strings.TrimSpace(identityID) {
			copy := candidate
			listener = &copy
			break
		}
	}
	if listener == nil {
		return modulepki.PendingEnrollment{}, fmt.Errorf("forced PKI rotation identity %q does not own projected listener %q", identityID, listenerID)
	}
	storageIdentity := remoteListenerPKIStorageIdentity(listener.ID)
	active, err := h.store.LoadActiveCredential(storageIdentity)
	if err != nil {
		return modulepki.PendingEnrollment{}, fmt.Errorf("load active listener PKI credential for forced rotation: %w", err)
	}
	security, err := h.store.LoadSecuritySnapshot()
	if err != nil {
		return modulepki.PendingEnrollment{}, fmt.Errorf("load PKI security state for forced listener rotation: %w", err)
	}
	spec, err := remoteListenerEnrollmentSpec(*listener, security.Snapshot.PKIDomainID, h.agentID)
	if err != nil {
		return modulepki.PendingEnrollment{}, err
	}
	if err := validateRemoteListenerCredentialOwner(active, security, spec, identityID); err != nil {
		return modulepki.PendingEnrollment{}, err
	}
	pending, err := h.store.PendingEnrollments()
	if err != nil {
		return modulepki.PendingEnrollment{}, fmt.Errorf("enumerate PKI enrollments for forced listener rotation: %w", err)
	}
	state := renewalStateForCredential(active, h.agentID+"\x00"+listenerID)
	state.DueAt = h.currentTime()
	if _, err := h.store.SaveRenewalState(storageIdentity, state); err != nil {
		return modulepki.PendingEnrollment{}, fmt.Errorf("schedule forced listener PKI rotation: %w", err)
	}
	pending, err = h.ensureRelayListenerRenewalsPending(ctx, pending, storageIdentity, targetGeneration)
	if err != nil {
		return modulepki.PendingEnrollment{}, err
	}
	enrollment, err := findEnrollmentForStorageIdentity(pending, storageIdentity)
	if err != nil {
		return modulepki.PendingEnrollment{}, err
	}
	if enrollment == nil {
		return modulepki.PendingEnrollment{}, errors.New("forced listener PKI rotation did not create a replayable enrollment")
	}
	return clonePendingEnrollment(*enrollment), nil
}

func (a *App) reconcileTunnelSecurityAfterTask(ctx context.Context) error {
	if a == nil {
		return nil
	}
	relayModule := a.bindRelayTunnelCredentialProvider()
	if relayModule == nil {
		return nil
	}
	if err := relayModule.ReconcileTunnelSecurity(ctx); err != nil {
		// An invalidated local credential is an expected result of applying a
		// revocation. Re-fence explicitly so task success means the runtime is
		// closed even though no usable credential remains.
		if fenceErr := relayModule.FenceTunnelListeners(ctx, nil, err.Error()); fenceErr != nil {
			return errors.Join(err, fenceErr)
		}
	}
	return nil
}
