package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/pluginhost"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/secrets"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
	"gorm.io/gorm"
)

const pluginHostSecretPurpose = "plugin.host.runtime"

const pluginHostNodeAddressesOperation = "node.addresses"

const (
	pluginHostOperationScope = "plugin.host.runtime"
	pluginHostOperationTTL   = 30 * 24 * time.Hour
)

type pluginHostResourceStore interface {
	GetPluginRuntimeState(context.Context, string, string) ([]byte, bool, error)
	PutPluginRuntimeState(context.Context, storage.PluginRuntimeStateRow) error
	AppendAuditEvent(context.Context, storage.AuditEventRow) error
	ListAuditEvents(context.Context, int) ([]storage.AuditEventRow, error)
}

type pluginHostInstanceConfigStore interface {
	GetPluginInstance(context.Context, string) (storage.PluginInstanceRow, bool, error)
	PutPluginInstanceConfigJSON(context.Context, string, json.RawMessage) error
}

func (manager *PluginCapabilityManager) DispatchPluginHostResource(ctx context.Context, candidate pluginhost.Candidate, call pluginsdk.HostRuntimeCall) pluginsdk.HostRuntimeResponse {
	if manager == nil || ctx == nil || candidate.InstanceID == "" || candidate.Identity.PluginID == "" || candidate.Identity.Generation == "" {
		return pluginHostRuntimeFailure(pluginsdk.ErrorUnavailable, "host resource owner is unavailable", true)
	}
	// Secret delivery must never enter the durable response cache. Its payload
	// is encoded exclusively by the SDK's authenticated secret wire codec.
	if call.Operation == pluginsdk.HostRuntimeScopedSecret {
		return manager.dispatchPluginScopedSecret(ctx, candidate, call)
	}
	if call.Operation == pluginsdk.HostRuntimeDatasetBinding || call.Operation == pluginsdk.HostRuntimePolicyControl {
		return manager.dispatchPolicyConsumption(ctx, candidate, call)
	}
	if call.Operation == "operation.inspect" {
		if !pluginCandidateHasGrant(candidate, "storage.read") {
			return pluginHostRuntimeFailure(pluginsdk.ErrorPermissionDenied, "host resource permission was not granted", false)
		}
		return manager.pluginHostOperationInspect(ctx, candidate, call.Payload)
	}
	if call.Operation == pluginsdk.HostRuntimePluginCall {
		if call.OperationID != "" {
			return manager.dispatchDurablePluginHostResource(ctx, candidate, call)
		}
		return manager.dispatchPluginHostResource(ctx, candidate, call)
	}
	permission := pluginHostOperationPermission(call.Operation)
	if permission == "" || !pluginCandidateHasGrant(candidate, permission) {
		return pluginHostRuntimeFailure(pluginsdk.ErrorPermissionDenied, "host resource permission was not granted", false)
	}
	if call.Operation == "state.get" && call.OperationID != "" {
		var input pluginHostStatePayload
		if json.Unmarshal(call.Payload, &input) == nil && (strings.HasPrefix(input.Key, listenerCertificateReadyPrefix) || strings.HasPrefix(input.Key, listenerSecretVersionPrefix)) {
			return manager.dispatchPluginHostResource(ctx, candidate, call)
		}
	}
	if call.Operation == "state.put" && call.OperationID != "" {
		var input pluginHostStatePayload
		if json.Unmarshal(call.Payload, &input) == nil && input.ListenerGrant != "" {
			return pluginHostRuntimeFailure(pluginsdk.ErrorInvalidArgument, "listener grants are request-scoped", false)
		}
	}
	if pluginHostChannelReverseIsLookup(call) || pluginHostPolicyStateManageIsLookup(call) {
		return manager.dispatchPluginHostResource(ctx, candidate, call)
	}
	if pluginHostCallRequiresOperation(call) && call.OperationID == "" {
		return pluginHostRuntimeFailure(pluginsdk.ErrorInvalidArgument, "host resource operation id is required", false)
	}
	if call.OperationID != "" {
		return manager.dispatchDurablePluginHostResource(ctx, candidate, call)
	}
	return manager.dispatchPluginHostResource(ctx, candidate, call)
}

func (manager *PluginCapabilityManager) dispatchPluginHostResource(ctx context.Context, candidate pluginhost.Candidate, call pluginsdk.HostRuntimeCall) pluginsdk.HostRuntimeResponse {
	var payload any
	var err error
	switch call.Operation {
	case "secret.describe":
		payload, err = manager.pluginHostSecretDescribe(ctx, candidate, call.Payload)
	case "secret.put":
		payload, err = manager.pluginHostSecretPut(ctx, candidate, call.Payload)
	case "secret.reveal":
		payload, err = manager.pluginHostSecretReveal(ctx, candidate, call.Payload)
	case "state.get":
		payload, err = manager.pluginHostStateGet(ctx, candidate, call.Payload)
	case "state.put":
		payload, err = manager.pluginHostStatePut(ctx, candidate, call.Payload)
	case "http.secret-request":
		payload, err = manager.pluginHostSecretRequest(ctx, candidate, call.Payload)
	case "event.emit":
		payload, err = manager.pluginHostEvent(ctx, candidate, call.Payload)
	case pluginHostNodeAddressesOperation:
		payload, err = manager.pluginHostNodeAddresses(ctx, candidate, call.Payload)
	case pluginsdk.HostRuntimePluginCall:
		payload, err = manager.pluginHostPluginCall(ctx, candidate, call.Payload)
	case pluginsdk.HostRuntimeHTTPRule:
		payload, err = manager.pluginHostHTTPRule(ctx, candidate, call.Payload)
	case pluginsdk.HostRuntimeHTTPBackendOffer:
		payload, err = manager.pluginHostHTTPBackendOffer(ctx, candidate, call.Payload)
	case pluginsdk.HostRuntimeL4Rule:
		payload, err = manager.pluginHostL4Rule(ctx, candidate, call.Payload)
	case pluginsdk.HostRuntimeChannelReverse:
		payload, err = manager.pluginHostChannelReverse(ctx, candidate, call.Payload)
	case pluginsdk.HostRuntimeNodeTransfer:
		payload, err = manager.pluginHostNodeTransfer(ctx, candidate, call.Payload)
	case pluginsdk.HostRuntimeInstanceConfig:
		payload, err = manager.pluginHostInstanceConfig(ctx, candidate, call)
	case pluginsdk.HostRuntimeEventList:
		payload, err = manager.pluginHostEventList(ctx, candidate, call.Payload)
	case pluginsdk.HostRuntimePolicyStateManage:
		payload, err = manager.pluginHostPolicyStateManage(ctx, candidate, call.Payload)
	case pluginsdk.HostRuntimePublicCertificate:
		payload, err = manager.pluginHostPublicCertificates(ctx, candidate, call.Payload)
	case pluginsdk.HostRuntimePublicCertificateTLS:
		return pluginHostRuntimeFailure(pluginsdk.ErrorInvalidArgument, "host resource operation is unsupported", false)
	case pluginsdk.HostRuntimeDatasetControl, pluginsdk.HostRuntimeDatasetCatalog, pluginsdk.HostRuntimeDatasetStatus:
		payload, err = manager.pluginHostDataset(ctx, candidate, call)
	case pluginsdk.HostRuntimeDatasetSourceRegister:
		payload, err = manager.pluginHostDatasetSourceRegister(ctx, candidate, call)
	default:
		return pluginHostRuntimeFailure(pluginsdk.ErrorInvalidArgument, "host resource operation is unsupported", false)
	}
	if err != nil {
		code, message, retryable := pluginsdk.ErrorUnavailable, "host resource operation failed", true
		if errors.Is(err, errPluginCallBusy) {
			code, message, retryable = pluginsdk.ErrorResourceExhausted, "target agent is busy", true
		} else if errors.Is(err, errPluginCallInterrupted) {
			code, message, retryable = pluginsdk.ErrorUnavailable, "agent call interrupted; outcome unknown", false
		} else if errors.Is(err, errPluginHostL4ACLUnsupported) {
			code, message, retryable = pluginsdk.ErrorInvalidArgument, "target agent does not support l4.rule.acl.v1; upgrade target agent", false
		} else if errors.Is(err, errPluginHostChannelMultiBackendUnsupported) {
			code, message, retryable = pluginsdk.ErrorInvalidArgument, "exit agent does not support channel.reverse.v2 multi-backend failover; upgrade exit agent", false
		} else if errors.Is(err, errPluginHostInvalid) {
			code, retryable = pluginsdk.ErrorInvalidArgument, false
		} else if errors.Is(err, errPluginHostDenied) {
			code, retryable = pluginsdk.ErrorPermissionDenied, false
		} else if errors.Is(err, errPluginHostAgentOffline) {
			code, message, retryable = pluginsdk.ErrorUnavailable, "target agent is offline", true
		}
		return pluginHostRuntimeFailure(code, message, retryable)
	}
	encoded, err := json.Marshal(payload)
	if err != nil || len(encoded) > pluginsdk.PluginHostPayloadMaxBytes {
		return pluginHostRuntimeFailure(pluginsdk.ErrorInternal, "host resource response is invalid", false)
	}
	return pluginsdk.HostRuntimeResponse{Payload: encoded}
}

var (
	errPluginHostInvalid                        = errors.New("plugin host resource request is invalid")
	errPluginHostDenied                         = errors.New("plugin host resource request is denied")
	errPluginHostUnavailable                    = errors.New("plugin host resource request is unavailable")
	errPluginHostAgentOffline                   = fmt.Errorf("%w: target agent is offline", errPluginHostUnavailable)
	errPluginHostL4ACLUnsupported               = fmt.Errorf("%w: target agent does not support l4.rule.acl.v1", errPluginHostInvalid)
	errPluginHostChannelMultiBackendUnsupported = fmt.Errorf("%w: exit agent does not support channel.reverse.v2", errPluginHostInvalid)
)

func pluginHostOperationPermission(operation string) string {
	switch operation {
	case "secret.describe", "secret.put", "secret.reveal":
		return "secret.use"
	case "state.get":
		return "storage.read"
	case "state.put":
		return "storage.write"
	case "http.secret-request":
		return pluginsdk.PermissionHTTPOutbound
	case "event.emit":
		return "event.emit"
	case pluginHostNodeAddressesOperation:
		return "agent.read"
	case "operation.inspect":
		return "storage.read"
	case pluginsdk.HostRuntimeHTTPRule, pluginsdk.HostRuntimeHTTPBackendOffer:
		return pluginsdk.PermissionHTTPRule
	case pluginsdk.HostRuntimeL4Rule:
		return pluginsdk.PermissionL4Rule
	case pluginsdk.HostRuntimeChannelReverse:
		return pluginsdk.PermissionChannelReverse
	case pluginsdk.HostRuntimeNodeTransfer:
		return pluginsdk.PermissionChannelNodeTransfer
	case pluginsdk.HostRuntimeInstanceConfig:
		return pluginsdk.PermissionStorageWrite
	case pluginsdk.HostRuntimeEventList:
		return "event.emit"
	case pluginsdk.HostRuntimePolicyStateManage:
		return pluginsdk.PermissionStorageWrite
	case pluginsdk.HostRuntimePublicCertificate:
		return pluginsdk.PermissionPublicCertificateRead
	case pluginsdk.HostRuntimePublicCertificateTLS:
		return pluginsdk.PermissionPublicCertificateTerminate
	case pluginsdk.HostRuntimeDatasetControl, pluginsdk.HostRuntimeDatasetCatalog, pluginsdk.HostRuntimeDatasetStatus:
		return string(pluginsdk.CapabilityDatasetManage)
	case pluginsdk.HostRuntimeDatasetSourceRegister:
		return string(pluginsdk.CapabilityDatasetSourceRegister)
	default:
		return ""
	}
}

type pluginHostNodeAddressesRequest struct {
	AgentID string `json:"agent_id"`
}

type pluginHostNodeAddressStore interface {
	ListAgents(context.Context) ([]storage.AgentRow, error)
}

func (manager *PluginCapabilityManager) pluginHostNodeAddresses(ctx context.Context, candidate pluginhost.Candidate, raw json.RawMessage) (map[string]any, error) {
	var input pluginHostNodeAddressesRequest
	if decodePluginHostPayload(raw, &input) != nil || pluginsdk.ValidatePolicyIdentity(input.AgentID) != nil {
		return nil, errPluginHostInvalid
	}
	binding, found, err := manager.store.PluginCapabilityTargetBinding(ctx, "agent", input.AgentID)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, errPluginHostInvalid
	}
	if binding.ResourceGroupID != candidate.ResourceGroupID {
		return nil, errPluginHostDenied
	}
	store, ok := manager.store.(pluginHostNodeAddressStore)
	if !ok {
		return nil, errPluginHostUnavailable
	}
	agents, err := store.ListAgents(ctx)
	if err != nil {
		return nil, err
	}
	for _, agent := range agents {
		if agent.ID != input.AgentID {
			continue
		}
		ipv4, ipv6 := strings.TrimSpace(agent.LastSeenIPv4), strings.TrimSpace(agent.LastSeenIPv6)
		observed := strings.Trim(strings.TrimSpace(agent.LastSeenIP), "[]")
		if ip := net.ParseIP(observed); ip != nil {
			if ip.To4() != nil && ipv4 == "" {
				ipv4 = ip.String()
			} else if ip.To4() == nil && ipv6 == "" {
				ipv6 = ip.String()
			}
		}
		var ddns struct {
			Domain string `json:"domain"`
		}
		_ = json.Unmarshal([]byte(agent.DdnsConfigJSON), &ddns)
		return map[string]any{
			"ddns_domain":    strings.TrimSpace(ddns.Domain),
			"last_seen_ipv4": ipv4,
			"last_seen_ipv6": ipv6,
		}, nil
	}
	return nil, errPluginHostInvalid
}

type publicCertificateProjectionLister interface {
	ListPublicCertificateProjections(context.Context, string) ([]storage.PublicCertificateProjection, error)
}

func (manager *PluginCapabilityManager) pluginHostPublicCertificates(ctx context.Context, candidate pluginhost.Candidate, raw json.RawMessage) (pluginsdk.PublicCertificateListResponse, error) {
	var input pluginsdk.PublicCertificateListRequest
	if decodePluginHostPayload(raw, &input) != nil || input.Validate() != nil {
		return pluginsdk.PublicCertificateListResponse{}, errPluginHostInvalid
	}
	binding, found, err := manager.store.PluginCapabilityTargetBinding(ctx, "agent", input.AgentID)
	if err != nil {
		return pluginsdk.PublicCertificateListResponse{}, errPluginHostUnavailable
	}
	if !found {
		return pluginsdk.PublicCertificateListResponse{}, errPluginHostInvalid
	}
	if binding.ResourceGroupID != candidate.ResourceGroupID {
		return pluginsdk.PublicCertificateListResponse{}, errPluginHostDenied
	}
	lister, ok := manager.store.(publicCertificateProjectionLister)
	if !ok {
		return pluginsdk.PublicCertificateListResponse{}, errPluginHostUnavailable
	}
	rows, err := lister.ListPublicCertificateProjections(ctx, input.AgentID)
	if err != nil {
		return pluginsdk.PublicCertificateListResponse{}, errPluginHostUnavailable
	}
	certificates := make([]pluginsdk.PublicCertificateProjection, 0, len(rows))
	for _, row := range rows {
		projection := pluginsdk.PublicCertificateProjection{ID: row.ID, Domain: row.Domain, Enabled: row.Enabled, MaterialAvailable: row.MaterialAvailable}
		if projection.Validate() != nil {
			return pluginsdk.PublicCertificateListResponse{}, errPluginHostUnavailable
		}
		certificates = append(certificates, projection)
	}
	return pluginsdk.PublicCertificateListResponse{Certificates: certificates}, nil
}

func pluginCandidateHasGrant(candidate pluginhost.Candidate, permission string) bool {
	for _, granted := range candidate.Grants {
		if granted == permission {
			return true
		}
	}
	return false
}

func pluginHostCallRequiresOperation(call pluginsdk.HostRuntimeCall) bool {
	if call.Operation == pluginsdk.HostRuntimeDatasetControl || call.Operation == pluginsdk.HostRuntimeDatasetSourceRegister {
		return true
	}
	if call.Operation == "secret.put" || call.Operation == pluginsdk.HostRuntimeL4Rule || call.Operation == pluginsdk.HostRuntimeInstanceConfig {
		return true
	}
	if call.Operation == pluginsdk.HostRuntimeEventList || call.Operation == pluginsdk.HostRuntimePolicyStateManage || call.Operation == pluginsdk.HostRuntimePublicCertificate || call.Operation == pluginsdk.HostRuntimePublicCertificateTLS {
		return false
	}
	if call.Operation == pluginsdk.HostRuntimeHTTPRule {
		var input pluginsdk.HTTPRuleRequest
		if decodePluginHostPayload(call.Payload, &input) != nil {
			return true
		}
		return input.Action != pluginsdk.HTTPRuleActionList
	}
	// channel.reverse status lookup is read-only: it must not require an
	// operation id or enter the durable mutation outcome cache.
	if call.Operation == pluginsdk.HostRuntimeChannelReverse {
		return !pluginHostChannelReverseIsLookup(call)
	}
	// node.transfer status is read-only the same way; send is durable and
	// idempotent through the operation outcome cache.
	if call.Operation == pluginsdk.HostRuntimeNodeTransfer {
		return !pluginHostNodeTransferIsLookup(call)
	}
	if call.Operation != "http.secret-request" {
		return false
	}
	var input pluginHostHTTPRequest
	if decodePluginHostPayload(call.Payload, &input) != nil {
		return false
	}
	return strings.ToUpper(strings.TrimSpace(input.Method)) != http.MethodGet
}

func pluginHostChannelReverseIsLookup(call pluginsdk.HostRuntimeCall) bool {
	if call.Operation != pluginsdk.HostRuntimeChannelReverse {
		return false
	}
	var input pluginsdk.ChannelReverseRequest
	if decodePluginHostPayload(call.Payload, &input) != nil {
		return false
	}
	return input.Action == pluginsdk.ChannelReverseActionStatus || input.Action == pluginsdk.ChannelReverseActionProbe
}

func pluginHostPolicyStateManageIsLookup(call pluginsdk.HostRuntimeCall) bool {
	if call.Operation != pluginsdk.HostRuntimePolicyStateManage {
		return false
	}
	var input pluginsdk.PolicyStateManageRequest
	if decodePluginHostPayload(call.Payload, &input) != nil {
		return false
	}
	return input.Action == pluginsdk.PolicyStateManageActionList
}

func pluginHostNodeTransferIsLookup(call pluginsdk.HostRuntimeCall) bool {
	if call.Operation != pluginsdk.HostRuntimeNodeTransfer {
		return false
	}
	var input pluginsdk.NodeTransferRequest
	if decodePluginHostPayload(call.Payload, &input) != nil {
		return false
	}
	return input.Action == pluginsdk.NodeTransferActionStatus
}

type pluginHostDurableOutcome struct {
	Status   string                        `json:"status"`
	Response pluginsdk.HostRuntimeResponse `json:"response"`
}

type pluginHostOperationInspectPayload struct {
	OperationID string `json:"operation_id"`
}

func (manager *PluginCapabilityManager) dispatchDurablePluginHostResource(ctx context.Context, candidate pluginhost.Candidate, call pluginsdk.HostRuntimeCall) pluginsdk.HostRuntimeResponse {
	key := pluginHostOperationKey(candidate, call.OperationID)
	unlock := manager.lockOperation(key)
	defer unlock()
	fingerprint := pluginHostCallFingerprint(candidate, call)
	now := time.Now().UTC()
	claimToken := capabilityAuditID()
	record, claimed, err := manager.store.ClaimPluginCapabilityOperation(ctx, pluginHostOperationScope, key, fingerprint, call.OperationID, claimToken, now, now.Add(pluginHostOperationTTL))
	if err != nil {
		if errors.Is(err, storage.ErrPluginCapabilityOperationConflict) {
			return pluginHostRuntimeFailure(pluginsdk.ErrorInvalidArgument, "host resource operation id was reused", false)
		}
		return pluginHostRuntimeFailure(pluginsdk.ErrorUnavailable, "host resource operation could not be claimed", true)
	}
	if !claimed {
		return pluginHostStoredOutcome(record)
	}
	if storage.PluginCapabilityOperationRecovered(record) {
		return pluginHostRuntimeFailure(pluginsdk.ErrorUnavailable, "host resource operation outcome is unknown", false)
	}
	response := manager.dispatchPluginHostResource(ctx, candidate, call)
	if response.Error != nil && response.Error.Retryable {
		renewCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_ = manager.store.RenewPluginCapabilityOperation(renewCtx, pluginHostOperationScope, key, call.OperationID, claimToken, time.Now().UTC())
		return response
	}
	status := "committed"
	if response.Error != nil {
		status = "failed"
	}
	encoded, err := json.Marshal(pluginHostDurableOutcome{Status: status, Response: response})
	if err != nil {
		return pluginHostRuntimeFailure(pluginsdk.ErrorInternal, "host resource operation outcome is invalid", false)
	}
	commitCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := manager.store.CompletePluginCapabilityOperation(commitCtx, pluginHostOperationScope, key, call.OperationID, claimToken, string(encoded)); err != nil {
		return pluginHostRuntimeFailure(pluginsdk.ErrorUnavailable, "host resource operation outcome could not be stored", true)
	}
	return response
}

func (manager *PluginCapabilityManager) pluginHostOperationInspect(ctx context.Context, candidate pluginhost.Candidate, raw json.RawMessage) pluginsdk.HostRuntimeResponse {
	var input pluginHostOperationInspectPayload
	if decodePluginHostPayload(raw, &input) != nil || pluginsdk.ValidatePolicyIdentity(input.OperationID) != nil {
		return pluginHostRuntimeFailure(pluginsdk.ErrorInvalidArgument, "host resource operation identity is invalid", false)
	}
	record, found, err := manager.store.GetIdempotencyRecord(ctx, pluginHostOperationScope, pluginHostOperationKey(candidate, input.OperationID))
	if err != nil {
		return pluginHostRuntimeFailure(pluginsdk.ErrorUnavailable, "host resource operation could not be inspected", true)
	}
	if !found || !record.ExpiresAt.After(time.Now().UTC()) {
		return pluginHostOperationInspection("absent", pluginsdk.HostRuntimeResponse{})
	}
	var outcome pluginHostDurableOutcome
	if json.Unmarshal([]byte(record.ResponseJSON), &outcome) != nil || (outcome.Status != "committed" && outcome.Status != "failed") {
		return pluginHostOperationInspection("unknown", pluginsdk.HostRuntimeResponse{})
	}
	return pluginHostOperationInspection(outcome.Status, outcome.Response)
}

func pluginHostOperationInspection(state string, response pluginsdk.HostRuntimeResponse) pluginsdk.HostRuntimeResponse {
	payload, err := json.Marshal(struct {
		State    string                        `json:"state"`
		Response pluginsdk.HostRuntimeResponse `json:"response,omitempty"`
	}{State: state, Response: response})
	if err != nil {
		return pluginHostRuntimeFailure(pluginsdk.ErrorInternal, "host resource operation inspection is invalid", false)
	}
	return pluginsdk.HostRuntimeResponse{Payload: payload}
}

func pluginHostStoredOutcome(record storage.IdempotencyRecordRow) pluginsdk.HostRuntimeResponse {
	var outcome pluginHostDurableOutcome
	if json.Unmarshal([]byte(record.ResponseJSON), &outcome) != nil || (outcome.Status != "committed" && outcome.Status != "failed") {
		return pluginHostRuntimeFailure(pluginsdk.ErrorUnavailable, "host resource operation is pending", true)
	}
	return outcome.Response
}

func pluginHostOperationKey(candidate pluginhost.Candidate, operationID string) string {
	identity := candidate.Identity.PluginID + "\x00" + candidate.InstanceID
	if candidate.IncarnationID != "" && !strings.HasPrefix(candidate.IncarnationID, "legacy-") {
		identity += "\x00" + candidate.IncarnationID
	}
	digest := sha256.Sum256([]byte(identity + "\x00" + operationID))
	return hex.EncodeToString(digest[:])
}

func pluginHostCallFingerprint(candidate pluginhost.Candidate, call pluginsdk.HostRuntimeCall) string {
	digest := sha256.New()
	_, _ = digest.Write([]byte(candidate.Identity.PluginID))
	_, _ = digest.Write([]byte{0})
	_, _ = digest.Write([]byte(candidate.InstanceID))
	_, _ = digest.Write([]byte{0})
	_, _ = digest.Write([]byte(call.Operation))
	_, _ = digest.Write([]byte{0})
	_, _ = digest.Write(call.Payload)
	return hex.EncodeToString(digest.Sum(nil))
}

func pluginHostRuntimeFailure(code pluginsdk.ErrorCode, message string, retryable bool) pluginsdk.HostRuntimeResponse {
	return pluginsdk.HostRuntimeResponse{Error: &pluginsdk.RuntimeError{Code: code, Message: message, Retryable: retryable}}
}

type pluginHostSecretPayload struct {
	Ref             string `json:"ref"`
	ExpectedVersion string `json:"expected_version,omitempty"`
	Material        string `json:"material,omitempty"`
}

type pluginHostSecretResult struct {
	Found   bool   `json:"found"`
	Ref     string `json:"ref,omitempty"`
	Version string `json:"version,omitempty"`
}

func (manager *PluginCapabilityManager) pluginHostSecretDescribe(ctx context.Context, candidate pluginhost.Candidate, raw json.RawMessage) (pluginHostSecretResult, error) {
	var input pluginHostSecretPayload
	if decodePluginHostPayload(raw, &input) != nil || !validPluginHostRef(input.Ref) || manager.secretVault == nil {
		return pluginHostSecretResult{}, errPluginHostInvalid
	}
	metadata, found, err := manager.pluginHostSecretMetadata(ctx, candidate, input.Ref)
	if err != nil || !found {
		return pluginHostSecretResult{Found: false}, err
	}
	return pluginHostSecretResult{Found: true, Ref: input.Ref, Version: fmt.Sprintf("v%d", metadata.ActiveVersion)}, nil
}

func (manager *PluginCapabilityManager) pluginHostSecretPut(ctx context.Context, candidate pluginhost.Candidate, raw json.RawMessage) (pluginHostSecretResult, error) {
	var input pluginHostSecretPayload
	if decodePluginHostPayload(raw, &input) != nil || !validPluginHostRef(input.Ref) || input.Material == "" || len(input.Material) > 8192 || manager.secretVault == nil {
		return pluginHostSecretResult{}, errPluginHostInvalid
	}
	unlock := manager.lockOperation("plugin-host-secret:" + pluginHostSecretName(candidate, input.Ref))
	defer unlock()
	metadata, found, err := manager.pluginHostSecretMetadata(ctx, candidate, input.Ref)
	if err != nil {
		return pluginHostSecretResult{}, err
	}
	op := secrets.OperationContext{ActorID: "plugin/" + candidate.Identity.PluginID, CorrelationID: candidate.Identity.Generation, ResourceGroupID: candidate.ResourceGroupID}
	if !found {
		if input.ExpectedVersion != "" {
			return pluginHostSecretResult{}, errPluginHostDenied
		}
		metadata, err = manager.secretVault.Create(ctx, op, pluginHostSecretName(candidate, input.Ref), pluginHostSecretPurpose, input.Material)
	} else {
		if input.ExpectedVersion != fmt.Sprintf("v%d", metadata.ActiveVersion) {
			return pluginHostSecretResult{}, errPluginHostDenied
		}
		metadata, err = manager.secretVault.Rotate(ctx, op, metadata.ID, input.Material)
	}
	if err != nil {
		return pluginHostSecretResult{}, err
	}
	return pluginHostSecretResult{Found: true, Ref: input.Ref, Version: fmt.Sprintf("v%d", metadata.ActiveVersion)}, nil
}

func (manager *PluginCapabilityManager) pluginHostSecretReveal(ctx context.Context, candidate pluginhost.Candidate, raw json.RawMessage) (map[string]any, error) {
	var input pluginHostSecretPayload
	if decodePluginHostPayload(raw, &input) != nil || !validPluginHostRef(input.Ref) || manager.secretVault == nil {
		return nil, errPluginHostInvalid
	}
	metadata, found, err := manager.pluginHostSecretMetadata(ctx, candidate, input.Ref)
	if err != nil || !found {
		return nil, errors.Join(err, errPluginHostDenied)
	}
	material, err := manager.secretVault.Resolve(ctx, secrets.OperationContext{ActorID: "plugin/" + candidate.Identity.PluginID, CorrelationID: candidate.Identity.Generation, ResourceGroupID: candidate.ResourceGroupID}, metadata.ID)
	if err != nil {
		return nil, err
	}
	defer clear(material)
	// The response is marshaled by dispatchPluginHostResource after this helper
	// returns. Keep the Vault-owned plaintext eligible for immediate clearing,
	// but hand the response encoder an independent copy so the deferred clear
	// does not turn a valid secret into an equal-length all-zero payload.
	return map[string]any{"material": append([]byte(nil), material...)}, nil
}

func (manager *PluginCapabilityManager) pluginHostSecretMetadata(ctx context.Context, candidate pluginhost.Candidate, ref string) (secrets.Metadata, bool, error) {
	items, err := manager.secretVault.List(ctx, []string{candidate.ResourceGroupID})
	if err != nil {
		return secrets.Metadata{}, false, err
	}
	name := pluginHostSecretName(candidate, ref)
	for _, item := range items {
		if item.Name == name && item.Purpose == pluginHostSecretPurpose && item.ResourceGroupID == candidate.ResourceGroupID {
			return item, true, nil
		}
	}
	return secrets.Metadata{}, false, nil
}

func pluginHostSecretName(candidate pluginhost.Candidate, ref string) string {
	digest := sha256.Sum256([]byte(candidate.Identity.PluginID + "\x00" + candidate.InstanceID + "\x00" + ref))
	return "plugin-runtime-" + hex.EncodeToString(digest[:16])
}

type pluginHostStatePayload struct {
	ListenerGrant string          `json:"listener_grant,omitempty"`
	Key           string          `json:"key"`
	Value         json.RawMessage `json:"value,omitempty"`
}

func (manager *PluginCapabilityManager) pluginHostStateGet(ctx context.Context, candidate pluginhost.Candidate, raw json.RawMessage) (map[string]any, error) {
	var input pluginHostStatePayload
	store, ok := manager.store.(pluginHostResourceStore)
	if !ok || decodePluginHostPayload(raw, &input) != nil || !validPluginHostRef(input.Key) {
		return nil, errPluginHostInvalid
	}
	if id, ok := strings.CutPrefix(input.Key, listenerSecretVersionPrefix); ok {
		return manager.listenerScopedSecretVersion(ctx, candidate, id)
	}
	if id, ok := strings.CutPrefix(input.Key, listenerCertificateReadyPrefix); ok {
		if candidate.Identity.PluginID != storage.ListenerCertificatePlugin || !validPluginHostRef(id) {
			return nil, errPluginHostDenied
		}
		certs, ok := manager.store.(listenerCertificateStore)
		if !ok {
			return nil, errPluginHostUnavailable
		}
		ready, found, err := certs.ListenerCertificateReady(ctx, candidate.InstanceID, id)
		if err != nil {
			return nil, errPluginHostUnavailable
		}
		return map[string]any{"found": found, "value": ready}, nil
	}
	value, found, err := store.GetPluginRuntimeState(ctx, candidate.InstanceID, input.Key)
	if err != nil {
		return nil, err
	}
	if !found {
		return map[string]any{"found": false}, nil
	}
	return map[string]any{"found": true, "value": json.RawMessage(value)}, nil
}

func (manager *PluginCapabilityManager) pluginHostStatePut(ctx context.Context, candidate pluginhost.Candidate, raw json.RawMessage) (map[string]any, error) {
	var input pluginHostStatePayload
	store, ok := manager.store.(pluginHostResourceStore)
	if !ok || decodePluginHostPayload(raw, &input) != nil || !validPluginHostRef(input.Key) || len(input.Value) == 0 || len(input.Value) > pluginsdk.PluginHostPayloadMaxBytes || !json.Valid(input.Value) {
		return nil, errPluginHostInvalid
	}
	row := storage.PluginRuntimeStateRow{InstanceID: candidate.InstanceID, Key: input.Key, PluginID: candidate.Identity.PluginID, ResourceGroupID: candidate.ResourceGroupID, Value: input.Value}
	if strings.HasPrefix(input.Key, listenerCertificateReadyPrefix) || strings.HasPrefix(input.Key, listenerSecretVersionPrefix) {
		return nil, errPluginHostDenied
	}
	var err error
	if input.ListenerGrant != "" {
		err = manager.storeGrantedListeners(ctx, candidate, row, input.ListenerGrant)
	} else {
		err = store.PutPluginRuntimeState(ctx, row)
	}
	return map[string]any{"stored": err == nil}, err
}

type pluginHostHTTPRequest struct {
	SecretRef string            `json:"secret_ref"`
	Method    string            `json:"method"`
	URL       string            `json:"url"`
	Headers   map[string]string `json:"headers,omitempty"`
	Body      []byte            `json:"body,omitempty"`
}

func (manager *PluginCapabilityManager) pluginHostSecretRequest(ctx context.Context, candidate pluginhost.Candidate, raw json.RawMessage) (map[string]any, error) {
	var input pluginHostHTTPRequest
	if decodePluginHostPayload(raw, &input) != nil || !validPluginHostRef(input.SecretRef) || len(input.Body) > pluginsdk.PluginHostPayloadMaxBytes || manager.secretVault == nil || !pluginCandidateHasGrant(candidate, "secret.use") {
		return nil, errPluginHostInvalid
	}
	parsed, err := url.Parse(input.URL)
	if err != nil || parsed.Scheme != "https" || parsed.Hostname() == "" || parsed.User != nil || parsed.Fragment != "" || (parsed.Port() != "" && parsed.Port() != "443") || !pluginCandidateAllowsOutboundHost(candidate, parsed.Hostname()) {
		return nil, errPluginHostInvalid
	}
	method := strings.ToUpper(strings.TrimSpace(input.Method))
	switch method {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
	default:
		return nil, errPluginHostInvalid
	}
	metadata, found, err := manager.pluginHostSecretMetadata(ctx, candidate, input.SecretRef)
	if err != nil || !found {
		return nil, errors.Join(err, errPluginHostDenied)
	}
	material, err := manager.secretVault.Resolve(ctx, secrets.OperationContext{ActorID: "plugin/" + candidate.Identity.PluginID, CorrelationID: candidate.Identity.Generation, ResourceGroupID: candidate.ResourceGroupID}, metadata.ID)
	if err != nil {
		return nil, err
	}
	defer clear(material)
	request, err := http.NewRequestWithContext(ctx, method, parsed.String(), bytes.NewReader(input.Body))
	if err != nil {
		return nil, errPluginHostInvalid
	}
	for name, value := range input.Headers {
		switch http.CanonicalHeaderKey(name) {
		case "Accept", "Content-Type":
			if strings.ContainsAny(value, "\r\n\x00") || len(value) > 256 {
				return nil, errPluginHostInvalid
			}
			request.Header.Set(name, value)
		default:
			return nil, errPluginHostInvalid
		}
	}
	request.Header.Set("Authorization", "Bearer "+string(material))
	client := &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, pluginsdk.PluginHostPayloadMaxBytes+1))
	if err != nil || len(body) > pluginsdk.PluginHostPayloadMaxBytes {
		return nil, errors.Join(err, errPluginHostInvalid)
	}
	return map[string]any{
		"status":         response.StatusCode,
		"body":           body,
		"content_type":   response.Header.Get("Content-Type"),
		"request_method": method,
		"headers": map[string]string{
			"Retry-After": response.Header.Get("Retry-After"),
		},
	}, nil
}

func pluginCandidateAllowsOutboundHost(candidate pluginhost.Candidate, hostname string) bool {
	hostname = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(hostname), "."))
	if hostname == "" || !pluginCandidateHasGrant(candidate, pluginsdk.PermissionHTTPOutbound) {
		return false
	}
	for _, selector := range candidate.GrantSelectors[pluginsdk.PermissionHTTPOutbound] {
		allowed := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(selector), "."))
		if allowed == hostname {
			return true
		}
	}
	return false
}

type pluginHostEventPayload struct {
	Action     string          `json:"action"`
	Result     string          `json:"result"`
	TargetKind string          `json:"target_kind,omitempty"`
	TargetID   string          `json:"target_id,omitempty"`
	Metadata   json.RawMessage `json:"metadata,omitempty"`
}

func (manager *PluginCapabilityManager) pluginHostEvent(ctx context.Context, candidate pluginhost.Candidate, raw json.RawMessage) (map[string]any, error) {
	var input pluginHostEventPayload
	store, ok := manager.store.(pluginHostResourceStore)
	if !ok || decodePluginHostPayload(raw, &input) != nil || !validPluginHostRef(input.Action) || (input.Result != "success" && input.Result != "failure" && input.Result != "pending") || len(input.Metadata) > 4096 || (len(input.Metadata) > 0 && !json.Valid(input.Metadata)) {
		return nil, errPluginHostInvalid
	}
	metadata := input.Metadata
	if len(metadata) == 0 {
		metadata = json.RawMessage(`{}`)
	}
	err := store.AppendAuditEvent(ctx, storage.AuditEventRow{ID: capabilityAuditID(), ActorID: "plugin/" + candidate.Identity.PluginID, Action: input.Action, TargetKind: input.TargetKind, TargetID: input.TargetID, ResourceGroupID: candidate.ResourceGroupID, CorrelationID: candidate.Identity.Generation, Result: input.Result, MetadataJSON: string(metadata), CreatedAt: time.Now().UTC()})
	return map[string]any{"emitted": err == nil}, err
}

func (manager *PluginCapabilityManager) pluginHostInstanceConfig(ctx context.Context, candidate pluginhost.Candidate, call pluginsdk.HostRuntimeCall) (pluginsdk.InstanceConfigResponse, error) {
	var input pluginsdk.InstanceConfigRequest
	if decodePluginHostPayload(call.Payload, &input) != nil || input.Validate() != nil {
		return pluginsdk.InstanceConfigResponse{}, errPluginHostInvalid
	}
	store, ok := manager.store.(pluginHostInstanceConfigStore)
	if !ok {
		return pluginsdk.InstanceConfigResponse{}, errPluginHostUnavailable
	}
	instance, found, err := store.GetPluginInstance(ctx, candidate.InstanceID)
	if err != nil {
		return pluginsdk.InstanceConfigResponse{}, err
	}
	if !found || strings.TrimSpace(instance.ID) == "" {
		return pluginsdk.InstanceConfigResponse{}, errPluginHostUnavailable
	}
	if instance.PluginID != candidate.Identity.PluginID {
		return pluginsdk.InstanceConfigResponse{}, errPluginHostDenied
	}
	if instance.PluginID == "docker-app" && instance.DesiredEnabled {
		targets, targetErr := pluginExplicitTargetIDs(json.RawMessage(instance.TargetJSON))
		if targetErr != nil {
			return pluginsdk.InstanceConfigResponse{}, errPluginHostInvalid
		}
		if len(targets) > 0 {
			err = manager.publishDockerConfig(ctx, candidate, instance, targets, input.Config)
		} else {
			err = store.PutPluginInstanceConfigJSON(ctx, instance.ID, input.Config)
		}
	} else if instance.PluginID == "waf" && manager.plugins != nil {
		err = manager.publishWAFConfig(ctx, candidate, call.OperationID, input)
	} else {
		err = store.PutPluginInstanceConfigJSON(ctx, instance.ID, input.Config)
	}
	if err != nil {
		if errors.Is(err, storage.ErrPluginNotInstalled) {
			return pluginsdk.InstanceConfigResponse{}, errPluginHostUnavailable
		}
		if errors.Is(err, storage.ErrPluginConflict) {
			return pluginsdk.InstanceConfigResponse{}, errPluginHostInvalid
		}
		return pluginsdk.InstanceConfigResponse{}, err
	}
	return pluginsdk.InstanceConfigResponse{Stored: true}, nil
}

// A direct config version bump invalidates the active agents' secret grants.
// Stage the new version and its agent revisions in the same configure transaction.
func (manager *PluginCapabilityManager) publishDockerConfig(ctx context.Context, candidate pluginhost.Candidate, instance storage.PluginInstanceRow, targets []string, config json.RawMessage) error {
	s := manager.plugins
	if s == nil || s.mutationExecutor == nil {
		return errPluginHostUnavailable
	}
	if instance.IncarnationID == "" || candidate.IncarnationID != instance.IncarnationID || candidate.ResourceGroupID != instance.ResourceGroupID {
		return errPluginHostDenied
	}
	if instance.PendingOperationID != "" {
		return storage.ErrPluginConflict
	}
	request := PluginConfigureRequest{
		PluginID: instance.PluginID, InstanceID: instance.ID, ResourceGroupID: instance.ResourceGroupID,
		Targets: targets, Config: config, ActorID: "plugin/" + instance.PluginID,
	}
	if err := s.validatePluginConfigureTargetAuthority(ctx, request); err != nil {
		return err
	}
	ctx = WithSystemMutationPrincipal(ctx, request.ActorID)
	return s.executeRevisionLifecycleMutation(ctx, request.PluginID, "plugin.configure", request, &request, func(tx *PluginService, ctx context.Context) error {
		// The plugin may only update its own existing deployment. Never restore
		// stale targets or overwrite a concurrent configuration or upgrade.
		current, found, err := tx.store.GetPluginInstance(ctx, instance.ID)
		if err != nil {
			return err
		}
		if !found || !current.DesiredEnabled || current.IncarnationID != instance.IncarnationID ||
			current.StateVersion != instance.StateVersion || current.PendingOperationID != "" ||
			current.TargetJSON != instance.TargetJSON || current.ResourceGroupID != instance.ResourceGroupID {
			return storage.ErrPluginConflict
		}
		installed, found, err := tx.store.GetInstalledPlugin(ctx, instance.PluginID)
		if err != nil {
			return err
		}
		if !found || installed.ActivePackageDigest != candidate.Identity.PackageDigest || installed.DesiredLifecycle != "enabled" {
			return errPluginHostDenied
		}
		_, err = tx.configureWithProspectiveDetail(ctx, request, nil)
		return err
	})
}

func (manager *PluginCapabilityManager) pluginHostEventList(ctx context.Context, candidate pluginhost.Candidate, raw json.RawMessage) (pluginsdk.EventListResponse, error) {
	var input pluginsdk.EventListRequest
	if decodePluginHostPayload(raw, &input) != nil || input.Validate() != nil {
		return pluginsdk.EventListResponse{}, errPluginHostInvalid
	}
	var since, until *time.Time
	if input.Since != "" {
		parsed, err := time.Parse(time.RFC3339Nano, input.Since)
		if err != nil {
			return pluginsdk.EventListResponse{}, errPluginHostInvalid
		}
		utc := parsed.UTC()
		since = &utc
	}
	if input.Until != "" {
		parsed, err := time.Parse(time.RFC3339Nano, input.Until)
		if err != nil {
			return pluginsdk.EventListResponse{}, errPluginHostInvalid
		}
		utc := parsed.UTC()
		until = &utc
	}
	if policyEventStore, ok := manager.store.(interface {
		ListPluginPolicyEvents(context.Context, storage.PluginPolicyEventQuery) (storage.PluginPolicyEventPage, error)
	}); ok {
		page, err := policyEventStore.ListPluginPolicyEvents(ctx, storage.PluginPolicyEventQuery{
			PluginID:    candidate.Identity.PluginID,
			AgentID:     input.AgentID,
			Code:        input.Code,
			Path:        input.Path,
			Disposition: input.Disposition,
			Since:       since,
			Until:       until,
			Limit:       input.Limit,
			Cursor:      input.Cursor,
		})
		if err != nil {
			if errors.Is(err, storage.ErrInvalidPluginPolicyEventCursor) || errors.Is(err, storage.ErrInvalidPluginPolicyEventQuery) {
				return pluginsdk.EventListResponse{}, errPluginHostInvalid
			}
			return pluginsdk.EventListResponse{}, err
		}
		if len(page.Rows) > 0 || input.Cursor != "" {
			events := make([]pluginsdk.PolicyEvent, 0, len(page.Rows))
			for _, row := range page.Rows {
				events = append(events, projectPluginPolicyEventRow(row))
			}
			return pluginsdk.EventListResponse{Events: events, NextCursor: page.NextCursor}, nil
		}
	}
	store, ok := manager.store.(pluginHostResourceStore)
	if !ok {
		return pluginsdk.EventListResponse{}, errPluginHostUnavailable
	}
	limit := input.Limit
	if limit <= 0 || limit > 100 {
		limit = 100
	}
	rows, err := store.ListAuditEvents(ctx, 100)
	if err != nil {
		return pluginsdk.EventListResponse{}, err
	}
	actor := "plugin/" + candidate.Identity.PluginID
	events := make([]pluginsdk.PolicyEvent, 0)
	for _, row := range rows {
		if row.ActorID != actor {
			continue
		}
		if since != nil && row.CreatedAt.UTC().Before(*since) {
			continue
		}
		if until != nil && row.CreatedAt.UTC().After(*until) {
			continue
		}
		event, ok := projectPluginHostPolicyEvent(row, input)
		if !ok {
			continue
		}
		events = append(events, event)
		if len(events) >= limit {
			break
		}
	}
	return pluginsdk.EventListResponse{Events: events}, nil
}

func projectPluginPolicyEventRow(row storage.PluginPolicyEventRow) pluginsdk.PolicyEvent {
	action := pluginHostPolicyEventAction(row.Action)
	disposition := pluginHostPolicyEventAction(firstNonEmpty(row.Disposition, action))
	var diagnostic *pluginsdk.PolicyDiagnosticContext
	if row.InstanceID != "" || row.EntryID != "" || row.SourceAddress != "" || row.GenerationID != "" {
		mode := "enforce"
		if disposition == "observe" {
			mode = "observe"
		}
		diagnostic = &pluginsdk.PolicyDiagnosticContext{
			InstanceID:    row.InstanceID,
			EntryID:       row.EntryID,
			NodeID:        row.AgentID,
			Generation:    row.GenerationID,
			SourceAddress: row.SourceAddress,
			RuleID:        row.RuleID,
			Mode:          mode,
		}
	}
	createdAt := ""
	if !row.CreatedAt.IsZero() {
		createdAt = row.CreatedAt.UTC().Format(time.RFC3339)
	}
	return pluginsdk.PolicyEvent{
		Context:       diagnostic,
		EventID:       row.EventID,
		SourceAddress: row.SourceAddress,
		Site:          row.Site,
		RuleID:        row.RuleID,
		RuleIDs:       row.RuleIDs,
		Digest:        row.Digest,
		Disposition:   disposition,
		Reason:        row.Reason,
		Code:          row.Code,
		Action:        firstNonEmpty(action, disposition),
		CreatedAt:     createdAt,
		Path:          row.Path,
		Method:        row.Method,
		Target:        row.Target,
		Category:      row.Category,
		Score:         row.Score,
		MatchedSample: storage.SanitizePolicyEventMatchedSample(row.MatchedSample),
		RequestID:     row.RequestID,
		AgentID:       row.AgentID,
	}
}

func projectPluginHostPolicyEvent(row storage.AuditEventRow, request pluginsdk.EventListRequest) (pluginsdk.PolicyEvent, bool) {
	metadata := map[string]any{}
	if strings.TrimSpace(row.MetadataJSON) != "" {
		_ = json.Unmarshal([]byte(row.MetadataJSON), &metadata)
	}
	metaString := func(keys ...string) string {
		for _, key := range keys {
			value, ok := metadata[key]
			if !ok {
				continue
			}
			text, ok := value.(string)
			if !ok {
				continue
			}
			text = strings.TrimSpace(text)
			if text != "" {
				return text
			}
		}
		return ""
	}
	code := firstNonEmpty(row.Action, metaString("code"))
	if request.Code != "" && row.Action != request.Code && metaString("code") != request.Code {
		return pluginsdk.PolicyEvent{}, false
	}
	agentID := firstNonEmpty(row.TargetID, metaString("agent_id"))
	if request.AgentID != "" && agentID != "" && agentID != request.AgentID {
		return pluginsdk.PolicyEvent{}, false
	}
	path := metaString("path")
	if request.Path != "" && !strings.Contains(path, request.Path) {
		return pluginsdk.PolicyEvent{}, false
	}
	action := pluginHostPolicyEventAction(firstNonEmpty(metaString("action"), metaString("disposition"), row.Result))
	disposition := pluginHostPolicyEventAction(firstNonEmpty(metaString("disposition"), action))
	if request.Disposition != "" && disposition != request.Disposition && action != request.Disposition {
		return pluginsdk.PolicyEvent{}, false
	}
	createdAt := ""
	if !row.CreatedAt.IsZero() {
		createdAt = row.CreatedAt.UTC().Format(time.RFC3339)
	}
	var score uint32
	if rawScore, ok := metadata["score"]; ok {
		switch typed := rawScore.(type) {
		case float64:
			if typed > 0 && typed <= float64(^uint32(0)) {
				score = uint32(typed)
			}
		case int:
			if typed > 0 {
				score = uint32(typed)
			}
		}
	}
	return pluginsdk.PolicyEvent{
		EventID:       metaString("event_id", "eventId"),
		SourceAddress: metaString("source_address", "sourceAddress"),
		Site:          metaString("site"),
		RuleID:        metaString("rule_id", "ruleId"),
		RuleIDs:       metaString("rule_ids", "ruleIds"),
		Digest:        metaString("digest"),
		Disposition:   disposition,
		Reason:        metaString("reason"),
		Code:          code,
		Action:        firstNonEmpty(action, disposition),
		CreatedAt:     createdAt,
		Path:          path,
		Method:        strings.ToUpper(metaString("method")),
		Target:        metaString("target"),
		Category:      metaString("category"),
		Score:         score,
		MatchedSample: storage.SanitizePolicyEventMatchedSample(metaString("matched_sample", "matchedSample")),
		RequestID:     metaString("request_id", "requestId"),
		AgentID:       agentID,
	}, true
}

func pluginHostPolicyEventAction(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "observe", "deny", "allow", "direct", "upstream":
		return strings.ToLower(strings.TrimSpace(value))
	default:
		return ""
	}
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

type pluginHostTaskDispatcher interface {
	CallPlugin(context.Context, string, map[string]any) (map[string]any, error)
	HasSession(string) bool
	CreateAndDispatchContext(context.Context, TaskCreateRequest) (TaskRecord, error)
	WaitForTask(context.Context, string) (TaskRecord, error)
}

type pluginHostHTTPRuleService interface {
	Create(context.Context, string, HTTPRuleInput) (HTTPRule, error)
	Get(context.Context, string, int) (HTTPRule, error)
	Update(context.Context, string, int, HTTPRuleInput) (HTTPRule, error)
	Delete(context.Context, string, int) (HTTPRule, error)
	List(context.Context, string) ([]HTTPRule, error)
}

// pluginHostChannelSessions dispatches agent-scoped tasks. The reverse
// channel data plane is driven by agent tasks rather than a panel service.
type pluginHostChannelSessions interface {
	DispatchAgentTask(context.Context, string, string, map[string]any) (map[string]any, error)
}

type pluginHostL4RuleService interface {
	Create(context.Context, string, L4RuleInput) (L4Rule, error)
	Get(context.Context, string, int) (L4Rule, error)
	Update(context.Context, string, int, L4RuleInput) (L4Rule, error)
	Delete(context.Context, string, int) (L4Rule, error)
	List(context.Context, string) ([]L4Rule, error)
}

type pluginHostRuntimeState struct {
	mu             sync.Mutex
	tasks          pluginHostTaskDispatcher
	rules          pluginHostHTTPRuleService
	l4rules        pluginHostL4RuleService
	channels       pluginHostChannelSessions
	channelProject pluginHostChannelListenerProjector
	lookup         func(context.Context, string, string) (pluginCallTarget, error)
}

var pluginHostRuntimeStates sync.Map

func pluginHostState(manager *PluginCapabilityManager) *pluginHostRuntimeState {
	if manager == nil {
		return &pluginHostRuntimeState{}
	}
	actual, _ := pluginHostRuntimeStates.LoadOrStore(manager, &pluginHostRuntimeState{})
	return actual.(*pluginHostRuntimeState)
}

func (manager *PluginCapabilityManager) SetTaskService(tasks pluginHostTaskDispatcher) {
	state := pluginHostState(manager)
	state.mu.Lock()
	state.tasks = tasks
	state.mu.Unlock()
}

func (manager *PluginCapabilityManager) SetRuleService(rules pluginHostHTTPRuleService) {
	state := pluginHostState(manager)
	state.mu.Lock()
	state.rules = rules
	state.mu.Unlock()
}

func (manager *PluginCapabilityManager) SetL4RuleService(rules pluginHostL4RuleService) {
	state := pluginHostState(manager)
	state.mu.Lock()
	state.l4rules = rules
	state.mu.Unlock()
}

func (manager *PluginCapabilityManager) SetChannelTaskDispatcher(sessions pluginHostChannelSessions) {
	state := pluginHostState(manager)
	state.mu.Lock()
	state.channels = sessions
	state.mu.Unlock()
}

func (manager *PluginCapabilityManager) SetChannelListenerProjector(projector pluginHostChannelListenerProjector) {
	state := pluginHostState(manager)
	state.mu.Lock()
	state.channelProject = projector
	state.mu.Unlock()
}

func (manager *PluginCapabilityManager) HostRuntimeServicesBound() (tasksBound, rulesBound bool) {
	if manager == nil {
		return false, false
	}
	state := pluginHostState(manager)
	return state.taskDispatcher() != nil, state.ruleService() != nil
}

func (manager *PluginCapabilityManager) setPluginCallLookup(lookup func(context.Context, string, string) (pluginCallTarget, error)) {
	state := pluginHostState(manager)
	state.mu.Lock()
	state.lookup = lookup
	state.mu.Unlock()
}

func (state *pluginHostRuntimeState) taskDispatcher() pluginHostTaskDispatcher {
	if state == nil {
		return nil
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	return state.tasks
}

func (state *pluginHostRuntimeState) ruleService() pluginHostHTTPRuleService {
	if state == nil {
		return nil
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	return state.rules
}

func (state *pluginHostRuntimeState) l4RuleService() pluginHostL4RuleService {
	if state == nil {
		return nil
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	return state.l4rules
}

func (state *pluginHostRuntimeState) channelTaskDispatcher() pluginHostChannelSessions {
	if state == nil {
		return nil
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	return state.channels
}

func (state *pluginHostRuntimeState) channelListenerProjector() pluginHostChannelListenerProjector {
	if state == nil {
		return nil
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	return state.channelProject
}

func (state *pluginHostRuntimeState) pluginCallLookup() func(context.Context, string, string) (pluginCallTarget, error) {
	if state == nil {
		return nil
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	return state.lookup
}

type pluginCallLookupStore interface {
	GetInstalledPlugin(context.Context, string) (storage.InstalledPluginRow, bool, error)
	ListPluginInstances(context.Context, string) ([]storage.PluginInstanceRow, error)
	GetPluginAgentRuntimeStatusFence(context.Context, string, string, string) (storage.PluginAgentRuntimeStatusRow, bool, error)
}

type pluginCallTarget struct {
	InstanceID string
	Generation string
	PluginID   string
}

func (manager *PluginCapabilityManager) pluginHostPluginCall(ctx context.Context, candidate pluginhost.Candidate, raw json.RawMessage) (json.RawMessage, error) {
	var input pluginsdk.PluginCallRequest
	if decodePluginHostPayload(raw, &input) != nil || input.Validate() != nil {
		return nil, errPluginHostInvalid
	}
	target, err := manager.resolvePluginCallTarget(ctx, candidate.Identity.PluginID, input.AgentID)
	if err != nil {
		return nil, err
	}
	if target.PluginID != candidate.Identity.PluginID {
		return nil, errPluginHostDenied
	}
	tasks := pluginHostState(manager).taskDispatcher()
	if tasks == nil {
		return nil, errPluginHostUnavailable
	}
	payload := map[string]any{
		"plugin_id":   candidate.Identity.PluginID,
		"instance_id": target.InstanceID,
		"generation":  target.Generation,
		"name":        input.Name,
	}
	if len(input.Payload) > 0 {
		payload["payload"] = input.Payload
	}
	result, err := tasks.CallPlugin(ctx, input.AgentID, payload)
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, errPluginHostUnavailable
	}
	encoded, err := json.Marshal(result["payload"])
	if err != nil || (len(encoded) > 0 && !json.Valid(encoded)) || len(encoded) > pluginsdk.PluginHostPayloadMaxBytes {
		return nil, errPluginHostUnavailable
	}
	if encoded == nil {
		encoded = []byte("null")
	}
	return json.RawMessage(encoded), nil
}

type pluginHostInstanceLookupStore interface {
	GetPluginInstance(context.Context, string) (storage.PluginInstanceRow, bool, error)
}

func (manager *PluginCapabilityManager) verifyPolicyStateCallerOwnership(ctx context.Context, candidate pluginhost.Candidate, agentID string) (string, error) {
	instanceID := strings.TrimSpace(candidate.InstanceID)
	if instanceID == "" || pluginsdk.ValidatePolicyIdentity(instanceID) != nil {
		return "", errPluginHostDenied
	}
	store, ok := manager.store.(pluginHostInstanceLookupStore)
	if !ok {
		return "", errPluginHostUnavailable
	}
	instance, found, err := store.GetPluginInstance(ctx, instanceID)
	if err != nil {
		return "", err
	}
	if !found || strings.TrimSpace(instance.ID) == "" {
		return "", errPluginHostUnavailable
	}
	if instance.PluginID != candidate.Identity.PluginID {
		return "", errPluginHostDenied
	}
	if strings.TrimSpace(instance.ResourceGroupID) != "" && strings.TrimSpace(candidate.ResourceGroupID) != "" && instance.ResourceGroupID != candidate.ResourceGroupID {
		return "", errPluginHostDenied
	}
	if manager.store != nil {
		binding, bound, err := manager.store.PluginCapabilityTargetBinding(ctx, "agent", agentID)
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return "", err
		}
		if err == nil && bound && strings.TrimSpace(binding.ResourceGroupID) != "" && strings.TrimSpace(candidate.ResourceGroupID) != "" && binding.ResourceGroupID != candidate.ResourceGroupID {
			return "", errPluginHostDenied
		}
	}
	return instance.ID, nil
}

func (manager *PluginCapabilityManager) pluginHostPolicyStateManage(ctx context.Context, candidate pluginhost.Candidate, raw json.RawMessage) (pluginsdk.PolicyStateManageResponse, error) {
	var input pluginsdk.PolicyStateManageRequest
	if decodePluginHostPayload(raw, &input) != nil || input.Validate() != nil {
		return pluginsdk.PolicyStateManageResponse{}, errPluginHostInvalid
	}
	instanceID, err := manager.verifyPolicyStateCallerOwnership(ctx, candidate, input.AgentID)
	if err != nil {
		return pluginsdk.PolicyStateManageResponse{}, err
	}
	tasks := pluginHostState(manager).taskDispatcher()
	if tasks == nil {
		return pluginsdk.PolicyStateManageResponse{}, errPluginHostUnavailable
	}
	sessionWaiter, hasSessionWaiter := tasks.(interface {
		WaitForSession(context.Context, string, time.Duration) bool
	})
	if !tasks.HasSession(input.AgentID) {
		if !hasSessionWaiter || !sessionWaiter.WaitForSession(ctx, input.AgentID, 2*time.Second) {
			return pluginsdk.PolicyStateManageResponse{}, errPluginHostAgentOffline
		}
	}

	var taskType string
	var payload map[string]any
	switch input.Action {
	case pluginsdk.PolicyStateManageActionList:
		if !strings.HasPrefix(input.Prefix, pluginsdk.PolicyStateManageAllowedKeyPrefix) {
			return pluginsdk.PolicyStateManageResponse{}, errPluginHostInvalid
		}
		limit := input.Limit
		if limit <= 0 {
			limit = pluginsdk.PolicyStateManageMaxListLimit
		}
		if limit > pluginsdk.PolicyStateManageMaxListLimit {
			return pluginsdk.PolicyStateManageResponse{}, errPluginHostInvalid
		}
		taskType = TaskTypePolicyStateList
		payload = map[string]any{
			"instance_id": instanceID,
			"prefix":      input.Prefix,
			"limit":       limit,
		}
	case pluginsdk.PolicyStateManageActionDelete:
		if !strings.HasPrefix(input.Key, pluginsdk.PolicyStateManageAllowedKeyPrefix) || len(input.Key) == len(pluginsdk.PolicyStateManageAllowedKeyPrefix) {
			return pluginsdk.PolicyStateManageResponse{}, errPluginHostInvalid
		}
		taskType = TaskTypePolicyStateDelete
		payload = map[string]any{
			"instance_id": instanceID,
			"key":         input.Key,
		}
	default:
		return pluginsdk.PolicyStateManageResponse{}, errPluginHostInvalid
	}

	record, err := tasks.CreateAndDispatchContext(ctx, TaskCreateRequest{
		AgentID: input.AgentID,
		Type:    taskType,
		Payload: payload,
	})
	if err != nil && errors.Is(err, errTaskSessionUnavailable) && hasSessionWaiter && sessionWaiter.WaitForSession(ctx, input.AgentID, 2*time.Second) {
		record, err = tasks.CreateAndDispatchContext(ctx, TaskCreateRequest{
			AgentID: input.AgentID,
			Type:    taskType,
			Payload: payload,
		})
	}
	if err != nil {
		if errors.Is(err, errTaskSessionUnavailable) {
			return pluginsdk.PolicyStateManageResponse{}, errPluginHostAgentOffline
		}
		return pluginsdk.PolicyStateManageResponse{}, err
	}
	record, err = tasks.WaitForTask(ctx, record.ID)
	if err != nil {
		reason := "task_failed"
		switch {
		case errors.Is(err, context.DeadlineExceeded):
			reason = "deadline_exceeded"
		case errors.Is(err, context.Canceled):
			reason = "canceled"
		case errors.Is(err, ErrTaskNotFound):
			reason = "task_not_found"
		}
		detail := strings.TrimSpace(record.Error)
		if len(detail) > 200 {
			detail = detail[:200]
		}
		log.Printf("[policy.state.manage] task failed plugin=%q instance=%q agent=%q type=%q task=%q reason=%q detail=%q", candidate.Identity.PluginID, instanceID, input.AgentID, taskType, record.ID, reason, detail)
		return pluginsdk.PolicyStateManageResponse{}, errors.Join(err, errPluginHostUnavailable)
	}
	if record.Result == nil {
		return pluginsdk.PolicyStateManageResponse{}, errPluginHostUnavailable
	}
	return decodePolicyStateManageResult(record.Result, input.Action, input.Prefix)
}

func decodePolicyStateManageResult(raw map[string]any, action, prefix string) (pluginsdk.PolicyStateManageResponse, error) {
	encoded, err := json.Marshal(raw)
	if err != nil || len(encoded) > pluginsdk.PluginHostPayloadMaxBytes {
		return pluginsdk.PolicyStateManageResponse{}, errPluginHostUnavailable
	}
	var response pluginsdk.PolicyStateManageResponse
	if err := json.Unmarshal(encoded, &response); err != nil {
		return pluginsdk.PolicyStateManageResponse{}, errPluginHostUnavailable
	}
	switch action {
	case pluginsdk.PolicyStateManageActionList:
		response.Deleted = false
		if err := response.Validate(); err != nil {
			return pluginsdk.PolicyStateManageResponse{}, errPluginHostUnavailable
		}
		for _, entry := range response.Entries {
			if !strings.HasPrefix(entry.Key, prefix) {
				return pluginsdk.PolicyStateManageResponse{}, errPluginHostUnavailable
			}
		}
	case pluginsdk.PolicyStateManageActionDelete:
		response.Entries = nil
		response.Truncated = false
		if err := response.Validate(); err != nil {
			return pluginsdk.PolicyStateManageResponse{}, errPluginHostUnavailable
		}
	default:
		return pluginsdk.PolicyStateManageResponse{}, errPluginHostInvalid
	}
	return response, nil
}

func (manager *PluginCapabilityManager) resolvePluginCallTarget(ctx context.Context, pluginID, agentID string) (pluginCallTarget, error) {
	store, ok := manager.store.(pluginCallLookupStore)
	var installed storage.InstalledPluginRow
	var found bool
	if ok {
		var err error
		installed, found, err = store.GetInstalledPlugin(ctx, pluginID)
		if err != nil {
			return pluginCallTarget{}, err
		}
		if found && strings.TrimSpace(installed.HostScope) != "" && strings.TrimSpace(installed.HostScope) != "control-plane" {
			return pluginCallTarget{}, errPluginHostDenied
		}
	}
	if lookup := pluginHostState(manager).pluginCallLookup(); lookup != nil {
		return lookup(ctx, pluginID, agentID)
	}
	if !found {
		return pluginCallTarget{}, errPluginHostUnavailable
	}
	instances, err := store.ListPluginInstances(ctx, pluginID)
	if err != nil {
		return pluginCallTarget{}, err
	}
	runtimeFace, err := manager.pluginCallRuntime(ctx, installed)
	if err != nil {
		return pluginCallTarget{}, err
	}
	localAgentID := pluginCallLocalAgentID(manager.store)
	for _, instance := range instances {
		if !instance.DesiredEnabled {
			continue
		}
		if !pluginHostInstanceTargetsAgent(runtimeFace, instance.TargetJSON, agentID, localAgentID) {
			continue
		}
		candidateOpIDs := make([]string, 0, 3)
		for _, opID := range []string{
			strings.TrimSpace(instance.PendingOperationID),
			strings.TrimSpace(installed.PendingOperationID),
			strings.TrimSpace(installed.LastOperationID),
		} {
			if opID == "" {
				continue
			}
			duplicate := false
			for _, existing := range candidateOpIDs {
				if existing == opID {
					duplicate = true
					break
				}
			}
			if !duplicate {
				candidateOpIDs = append(candidateOpIDs, opID)
			}
		}
		for _, operationID := range candidateOpIDs {
			status, ok, err := store.GetPluginAgentRuntimeStatusFence(ctx, operationID, agentID, instance.ID)
			if err != nil {
				return pluginCallTarget{}, err
			}
			if !ok || status.PluginID != pluginID || (status.State != "active" && status.State != "prepared") {
				continue
			}
			generation := strings.TrimSpace(status.GenerationID)
			if generation == "" {
				generation = candidatePluginCallGeneration(instance)
			}
			return pluginCallTarget{InstanceID: instance.ID, Generation: generation, PluginID: pluginID}, nil
		}
	}
	return pluginCallTarget{}, errPluginHostUnavailable
}

func candidatePluginCallGeneration(instance storage.PluginInstanceRow) string {
	if strings.TrimSpace(instance.PendingOperationID) != "" {
		return instance.PendingOperationID
	}
	return instance.ID
}

func (manager *PluginCapabilityManager) pluginHostHTTPRule(ctx context.Context, candidate pluginhost.Candidate, raw json.RawMessage) (map[string]any, error) {
	var input pluginsdk.HTTPRuleRequest
	if decodePluginHostPayload(raw, &input) != nil || input.Validate() != nil {
		return nil, errPluginHostInvalid
	}
	rules := pluginHostState(manager).ruleService()
	if rules == nil {
		return nil, errPluginHostUnavailable
	}
	switch input.Action {
	case pluginsdk.HTTPRuleActionCreate:
		ctx = WithSystemMutationPrincipal(ctx, "plugin/"+candidate.Identity.PluginID)
		return manager.pluginHostHTTPRuleCreate(ctx, rules, input)
	case pluginsdk.HTTPRuleActionCutover:
		ctx = WithSystemMutationPrincipal(ctx, "plugin/"+candidate.Identity.PluginID)
		return manager.pluginHostHTTPRuleCutover(ctx, rules, input, candidate)
	case pluginsdk.HTTPRuleActionDelete:
		ctx = WithSystemMutationPrincipal(ctx, "plugin/"+candidate.Identity.PluginID)
		return manager.pluginHostHTTPRuleDelete(ctx, rules, input)
	case pluginsdk.HTTPRuleActionList:
		return manager.pluginHostHTTPRuleList(ctx, rules, input, candidate)
	default:
		return nil, errPluginHostInvalid
	}
}

func (manager *PluginCapabilityManager) pluginHostHTTPRuleList(ctx context.Context, rules pluginHostHTTPRuleService, input pluginsdk.HTTPRuleRequest, candidate pluginhost.Candidate) (map[string]any, error) {
	listed, err := rules.List(ctx, input.AgentID)
	if err != nil {
		if errors.Is(err, ErrAgentNotFound) {
			return nil, errPluginHostInvalid
		}
		return nil, err
	}
	bindings, err := manager.webRuleBindings(ctx, candidate, input.AgentID)
	if err != nil {
		return nil, err
	}
	items := make([]pluginsdk.HTTPRuleListItem, 0, len(listed))
	for _, rule := range listed {
		ref := rule.PolicyRef
		if bindings != nil && ref != nil {
			if _, ok := bindings[ref.ID]; !ok {
				// A policy reference to IP or a different chain is not
				// an editable Web override for this instance.
				ref = nil
			}
		}
		items = append(items, pluginsdk.HTTPRuleListItem{
			RuleRef:     strconv.Itoa(rule.ID),
			FrontendURL: rule.FrontendURL,
			Backend:     pluginHostHTTPRuleBackend(rule),
			Enabled:     rule.Enabled,
			PolicyRef:   pluginHostPolicyRef(ref),
		})
	}
	return map[string]any{"rules": items}, nil
}

func (manager *PluginCapabilityManager) pluginHostHTTPBackendOffer(ctx context.Context, candidate pluginhost.Candidate, raw json.RawMessage) (map[string]any, error) {
	var input pluginsdk.HTTPBackendOfferReplaceRequest
	store, ok := manager.store.(pluginHostResourceStore)
	if !ok || decodePluginHostPayload(raw, &input) != nil || input.Validate() != nil {
		return nil, errPluginHostInvalid
	}
	if input.Offers == nil {
		input.Offers = []pluginsdk.HTTPBackendOffer{}
	}
	encoded, err := json.Marshal(pluginsdk.HTTPBackendOfferReplaceRequest{Offers: input.Offers})
	if err != nil || len(encoded) > pluginsdk.PluginHostPayloadMaxBytes {
		return nil, errPluginHostInvalid
	}
	err = store.PutPluginRuntimeState(ctx, storage.PluginRuntimeStateRow{
		InstanceID:      candidate.InstanceID,
		Key:             pluginsdk.HTTPBackendOfferCatalogKey,
		PluginID:        candidate.Identity.PluginID,
		ResourceGroupID: candidate.ResourceGroupID,
		Value:           encoded,
	})
	return map[string]any{"stored": err == nil, "count": len(input.Offers)}, err
}

func (manager *PluginCapabilityManager) pluginHostHTTPRuleCreate(ctx context.Context, rules pluginHostHTTPRuleService, input pluginsdk.HTTPRuleRequest) (map[string]any, error) {
	frontend, err := pluginHostRuleFrontendURL(input.Domain)
	if err != nil {
		return nil, errPluginHostInvalid
	}
	backend, err := pluginHostRuleBackendURL(input.Port)
	if err != nil {
		return nil, errPluginHostInvalid
	}
	enabled := true
	rule, err := rules.Create(ctx, input.AgentID, HTTPRuleInput{
		FrontendURL: &frontend,
		Backends:    &[]HTTPRuleBackend{{URL: backend}},
		Enabled:     &enabled,
	})
	if err != nil {
		if errors.Is(err, ErrAgentNotFound) || errors.Is(err, ErrInvalidArgument) {
			return nil, errPluginHostInvalid
		}
		return nil, err
	}
	return pluginHostHTTPRuleResult(rule), nil
}

func (manager *PluginCapabilityManager) pluginHostHTTPRuleCutover(ctx context.Context, rules pluginHostHTTPRuleService, input pluginsdk.HTTPRuleRequest, candidate pluginhost.Candidate) (map[string]any, error) {
	if strings.TrimSpace(input.RuleRef) == "" {
		return nil, errPluginHostInvalid
	}
	rule, err := manager.resolvePluginHostHTTPRule(ctx, rules, input)
	if err != nil {
		return nil, err
	}
	update := HTTPRuleInput{}
	if input.Port > 0 {
		backend, err := pluginHostRuleBackendURL(input.Port)
		if err != nil {
			return nil, errPluginHostInvalid
		}
		update.Backends = &[]HTTPRuleBackend{{URL: backend}}
	}
	if strings.TrimSpace(input.Domain) != "" {
		frontend, err := pluginHostRuleFrontendURL(input.Domain)
		if err != nil {
			return nil, errPluginHostInvalid
		}
		update.FrontendURL = &frontend
	}
	if len(input.Overlay) > 0 {
		bindings, err := manager.webRuleBindings(ctx, candidate, input.AgentID)
		if err != nil {
			return nil, err
		}
		switch {
		case bindings != nil:
			if rule.PolicyRef == nil {
				return nil, errPluginHostInvalid
			}
			web, ok := bindings[rule.PolicyRef.ID]
			if !ok {
				return nil, errPluginHostDenied
			}
			// An explicit JSON null resets the Web override. An omitted
			// overlay on a domain or backend change must leave it alone.
			update.PolicyRef = &storage.PolicyRef{ID: rule.PolicyRef.ID}
			if pluginHostOverlayPresent(input.Overlay) {
				if _, _, err := web.WebEntryOverlay(input.Overlay); err != nil {
					return nil, errPluginHostInvalid
				}
				update.PolicyRef.Overlay = append(json.RawMessage(nil), input.Overlay...)
			}
		case pluginHostOverlayPresent(input.Overlay):
			if rule.PolicyRef == nil || strings.TrimSpace(rule.PolicyRef.ID) == "" || validateWAFPolicyOverlay(input.Overlay) != nil {
				return nil, errPluginHostInvalid
			}
			update.PolicyRef = &storage.PolicyRef{ID: rule.PolicyRef.ID, Overlay: append(json.RawMessage(nil), input.Overlay...)}
		}
	}
	if update.Backends == nil && update.FrontendURL == nil && update.PolicyRef == nil {
		return pluginHostHTTPRuleResult(rule), nil
	}
	updated, err := rules.Update(ctx, rule.AgentID, rule.ID, update)
	if err != nil {
		if errors.Is(err, ErrRuleNotFound) || errors.Is(err, ErrInvalidArgument) {
			return nil, errPluginHostInvalid
		}
		return nil, err
	}
	return pluginHostHTTPRuleResult(updated), nil
}

func (manager *PluginCapabilityManager) pluginHostHTTPRuleDelete(ctx context.Context, rules pluginHostHTTPRuleService, input pluginsdk.HTTPRuleRequest) (map[string]any, error) {
	if strings.TrimSpace(input.RuleRef) == "" {
		return nil, errPluginHostInvalid
	}
	rule, err := manager.resolvePluginHostHTTPRule(ctx, rules, input)
	if err != nil {
		return nil, err
	}
	deleted, err := rules.Delete(ctx, rule.AgentID, rule.ID)
	if err != nil {
		if errors.Is(err, ErrRuleNotFound) || errors.Is(err, ErrAgentNotFound) || errors.Is(err, ErrInvalidArgument) {
			return nil, errPluginHostInvalid
		}
		return nil, err
	}
	return pluginHostHTTPRuleResult(deleted), nil
}

func (manager *PluginCapabilityManager) resolvePluginHostHTTPRule(ctx context.Context, rules pluginHostHTTPRuleService, input pluginsdk.HTTPRuleRequest) (HTTPRule, error) {
	agentID := strings.TrimSpace(input.AgentID)
	if id, err := parsePluginHostRuleRef(input.RuleRef); err == nil {
		if agentID == "" {
			return HTTPRule{}, errPluginHostInvalid
		}
		rule, err := rules.Get(ctx, agentID, id)
		if err != nil {
			if errors.Is(err, ErrRuleNotFound) {
				return HTTPRule{}, errPluginHostInvalid
			}
			return HTTPRule{}, err
		}
		return rule, nil
	}
	if agentID == "" {
		return HTTPRule{}, errPluginHostInvalid
	}
	listed, err := rules.List(ctx, agentID)
	if err != nil {
		return HTTPRule{}, err
	}
	want := strings.TrimSpace(input.RuleRef)
	for _, rule := range listed {
		if rule.FrontendURL == want {
			return rule, nil
		}
		if _, host, ok := parseRuleFrontendTarget(rule.FrontendURL); ok && host == want {
			return rule, nil
		}
	}
	return HTTPRule{}, errPluginHostInvalid
}

func (manager *PluginCapabilityManager) pluginCallRuntime(ctx context.Context, installed storage.InstalledPluginRow) (pluginsdk.Runtime, error) {
	if manager == nil || manager.store == nil {
		return pluginsdk.Runtime{}, errPluginHostUnavailable
	}
	identity := strings.TrimSpace(installed.ActivePackageIdentity)
	if identity == "" {
		return pluginsdk.Runtime{}, errPluginHostUnavailable
	}
	packageRow, found, err := manager.store.GetPluginPackageByIdentity(ctx, identity)
	if err != nil {
		return pluginsdk.Runtime{}, err
	}
	if !found {
		return pluginsdk.Runtime{}, errPluginHostUnavailable
	}
	var manifest pluginsdk.Manifest
	if err := json.Unmarshal([]byte(packageRow.ManifestJSON), &manifest); err != nil {
		return pluginsdk.Runtime{}, errPluginHostUnavailable
	}
	return manifest.Runtime, nil
}

func pluginCallLocalAgentID(store any) string {
	type localAgentIDStore interface {
		LocalAgentID() string
	}
	if local, ok := store.(localAgentIDStore); ok {
		return local.LocalAgentID()
	}
	return ""
}

func pluginHostInstanceTargetsAgent(runtime pluginsdk.Runtime, raw, agentID, localAgentID string) bool {
	targets, err := pluginExplicitTargetIDs(json.RawMessage(raw))
	if err != nil {
		return false
	}
	return pluginsdk.InstanceTargetsRemoteAgent(runtime, targets, agentID, localAgentID)
}

func pluginHostHTTPRuleResult(rule HTTPRule) map[string]any {
	result := map[string]any{
		"rule_ref":     strconv.Itoa(rule.ID),
		"agent_id":     rule.AgentID,
		"frontend_url": rule.FrontendURL,
		"backend_url":  pluginHostHTTPRuleBackend(rule),
	}
	if ref := pluginHostPolicyRef(rule.PolicyRef); ref != nil {
		result["policy_ref"] = ref
	}
	return result
}

func pluginHostPolicyRef(ref *storage.PolicyRef) *pluginsdk.PolicyRef {
	if ref == nil || strings.TrimSpace(ref.ID) == "" {
		return nil
	}
	projected := &pluginsdk.PolicyRef{ID: ref.ID}
	if len(ref.Overlay) > 0 {
		projected.Overlay = append(json.RawMessage(nil), ref.Overlay...)
	}
	return projected
}

func pluginHostOverlayPresent(overlay json.RawMessage) bool {
	overlay = bytes.TrimSpace(overlay)
	return len(overlay) > 0 && string(overlay) != "null"
}

func pluginHostHTTPRuleBackend(rule HTTPRule) string {
	if len(rule.Backends) == 0 {
		return ""
	}
	return strings.TrimSpace(rule.Backends[0].URL)
}

const (
	pluginHostL4RuleTagPrefix         = "plugin:"
	pluginHostL4RuleInstanceTagPrefix = "plugin-instance:"
)

func (manager *PluginCapabilityManager) pluginHostL4Rule(ctx context.Context, candidate pluginhost.Candidate, raw json.RawMessage) (map[string]any, error) {
	var input pluginsdk.L4RuleRequest
	if decodePluginHostPayload(raw, &input) != nil || input.Validate() != nil {
		return nil, errPluginHostInvalid
	}
	rules := pluginHostState(manager).l4RuleService()
	if rules == nil {
		return nil, errPluginHostUnavailable
	}
	ctx = WithSystemMutationPrincipal(ctx, "plugin/"+candidate.Identity.PluginID)
	switch input.Action {
	case pluginsdk.L4RuleActionCreate:
		return manager.pluginHostL4RuleCreate(ctx, candidate, rules, input)
	case pluginsdk.L4RuleActionUpdate:
		return manager.pluginHostL4RuleUpdate(ctx, candidate, rules, input)
	case pluginsdk.L4RuleActionEnable, pluginsdk.L4RuleActionDisable:
		return manager.pluginHostL4RuleSetEnabled(ctx, candidate, rules, input, input.Action == pluginsdk.L4RuleActionEnable)
	case pluginsdk.L4RuleActionDelete:
		return manager.pluginHostL4RuleDelete(ctx, candidate, rules, input)
	default:
		return nil, errPluginHostInvalid
	}
}

func (manager *PluginCapabilityManager) pluginHostL4RuleCreate(ctx context.Context, candidate pluginhost.Candidate, rules pluginHostL4RuleService, input pluginsdk.L4RuleRequest) (map[string]any, error) {
	agentID := strings.TrimSpace(input.AgentID)
	if agentID == "" {
		return nil, errPluginHostInvalid
	}
	ruleInput := pluginHostL4RuleInput(input, nil)
	tags := pluginHostL4RuleTags(input.Tags, candidate)
	ruleInput.Tags = &tags
	rule, err := rules.Create(ctx, agentID, ruleInput)
	if err != nil {
		if errors.Is(err, ErrL4ACLUnsupported) {
			return nil, errPluginHostL4ACLUnsupported
		}
		if errors.Is(err, ErrAgentNotFound) || errors.Is(err, ErrInvalidArgument) || errors.Is(err, ErrL4Unsupported) {
			return nil, errPluginHostInvalid
		}
		return nil, err
	}
	return pluginHostL4RuleResult(rule), nil
}

func (manager *PluginCapabilityManager) pluginHostL4RuleUpdate(ctx context.Context, candidate pluginhost.Candidate, rules pluginHostL4RuleService, input pluginsdk.L4RuleRequest) (map[string]any, error) {
	rule, err := manager.resolvePluginHostL4Rule(ctx, candidate, rules, input)
	if err != nil {
		return nil, err
	}
	ruleInput := pluginHostL4RuleInput(input, &rule)
	if input.Tags != nil {
		tags := pluginHostL4RuleTags(input.Tags, candidate)
		ruleInput.Tags = &tags
	}
	updated, err := rules.Update(ctx, rule.AgentID, rule.ID, ruleInput)
	if err != nil {
		if errors.Is(err, ErrL4ACLUnsupported) {
			return nil, errPluginHostL4ACLUnsupported
		}
		if errors.Is(err, ErrRuleNotFound) || errors.Is(err, ErrInvalidArgument) || errors.Is(err, ErrL4Unsupported) {
			return nil, errPluginHostInvalid
		}
		return nil, err
	}
	return pluginHostL4RuleResult(updated), nil
}

func (manager *PluginCapabilityManager) pluginHostL4RuleSetEnabled(ctx context.Context, candidate pluginhost.Candidate, rules pluginHostL4RuleService, input pluginsdk.L4RuleRequest, enabled bool) (map[string]any, error) {
	rule, err := manager.resolvePluginHostL4Rule(ctx, candidate, rules, input)
	if err != nil {
		return nil, err
	}
	updated, err := rules.Update(ctx, rule.AgentID, rule.ID, L4RuleInput{Enabled: &enabled})
	if err != nil {
		if errors.Is(err, ErrRuleNotFound) || errors.Is(err, ErrInvalidArgument) {
			return nil, errPluginHostInvalid
		}
		return nil, err
	}
	return pluginHostL4RuleResult(updated), nil
}

func (manager *PluginCapabilityManager) pluginHostL4RuleDelete(ctx context.Context, candidate pluginhost.Candidate, rules pluginHostL4RuleService, input pluginsdk.L4RuleRequest) (map[string]any, error) {
	rule, err := manager.resolvePluginHostL4Rule(ctx, candidate, rules, input)
	if err != nil {
		return nil, err
	}
	deleted, err := rules.Delete(ctx, rule.AgentID, rule.ID)
	if err != nil {
		if errors.Is(err, ErrRuleNotFound) || errors.Is(err, ErrInvalidArgument) {
			return nil, errPluginHostInvalid
		}
		return nil, err
	}
	return pluginHostL4RuleResult(deleted), nil
}

func (manager *PluginCapabilityManager) resolvePluginHostL4Rule(ctx context.Context, candidate pluginhost.Candidate, rules pluginHostL4RuleService, input pluginsdk.L4RuleRequest) (L4Rule, error) {
	id, err := parsePluginHostRuleRef(input.RuleRef)
	if err != nil {
		return L4Rule{}, errPluginHostInvalid
	}
	agentID := strings.TrimSpace(input.AgentID)
	if agentID == "" {
		return L4Rule{}, errPluginHostInvalid
	}
	rule, err := rules.Get(ctx, agentID, id)
	if err != nil {
		if errors.Is(err, ErrRuleNotFound) || errors.Is(err, ErrAgentNotFound) || errors.Is(err, ErrInvalidArgument) || errors.Is(err, ErrL4Unsupported) {
			return L4Rule{}, errPluginHostInvalid
		}
		return L4Rule{}, err
	}
	if !pluginHostL4RuleOwnedBy(rule, candidate.Identity.PluginID) {
		return L4Rule{}, errPluginHostDenied
	}
	return rule, nil
}

func pluginHostL4RuleInput(input pluginsdk.L4RuleRequest, existing *L4Rule) L4RuleInput {
	ruleInput := L4RuleInput{Enabled: input.Enabled, EgressProfileID: input.EgressProfileID}
	if name := strings.TrimSpace(input.Name); name != "" {
		ruleInput.Name = &name
	}
	if protocol := strings.ToLower(strings.TrimSpace(input.Protocol)); protocol != "" {
		ruleInput.Protocol = &protocol
	}
	if host := strings.TrimSpace(input.ListenHost); host != "" {
		ruleInput.ListenHost = &host
	}
	if input.ListenPort > 0 {
		port := input.ListenPort
		ruleInput.ListenPort = &port
	}
	if input.Backends != nil {
		backends := make([]L4Backend, 0, len(input.Backends))
		for _, backend := range input.Backends {
			backends = append(backends, L4Backend{Host: strings.TrimSpace(backend.Host), Port: backend.Port})
		}
		ruleInput.Backends = &backends
	}
	if input.LoadBalancing != nil {
		ruleInput.LoadBalancing = &L4LoadBalancing{Strategy: input.LoadBalancing.Strategy}
	}
	if input.Tuning != nil || input.IPACL != nil || input.Limits != nil {
		var tuning L4Tuning
		if existing != nil {
			tuning = cloneServiceL4Tuning(existing.Tuning)
		}
		if input.Tuning != nil {
			tuning.ProxyProtocol = L4ProxyProtocolTuning{
				Decode:       input.Tuning.ProxyProtocol.Decode,
				Send:         input.Tuning.ProxyProtocol.Send,
				TrustedPeers: append([]string(nil), input.Tuning.ProxyProtocol.TrustedPeers...),
			}
		}
		if input.IPACL != nil {
			tuning.IPACL = &L4IPACL{
				AllowCIDRs: append([]string(nil), input.IPACL.AllowCIDRs...),
				DenyCIDRs:  append([]string(nil), input.IPACL.DenyCIDRs...),
			}
		}
		if input.Limits != nil {
			tuning.Limits = &L4Limits{
				MaxConnections:     input.Limits.MaxConnections,
				IdleTimeoutSeconds: input.Limits.IdleTimeoutSeconds,
			}
		}
		ruleInput.Tuning = &tuning
	}
	if input.RelayLayers != nil {
		layers := cloneIntLayers(input.RelayLayers)
		ruleInput.RelayLayers = &layers
	}
	if input.RelayObfs {
		obfs := true
		ruleInput.RelayObfs = &obfs
	}
	if mode := strings.TrimSpace(input.ListenMode); mode != "" {
		ruleInput.ListenMode = &mode
	}
	if input.SNIHosts != nil {
		hosts := append([]string{}, (*input.SNIHosts)...)
		ruleInput.SNIHosts = &hosts
	}
	if input.SNIDefault != nil {
		sniDefault := *input.SNIDefault
		ruleInput.SNIDefault = &sniDefault
	}
	hasActiveSNI := (input.SNIHosts != nil && len(*input.SNIHosts) > 0) || (input.SNIDefault != nil && *input.SNIDefault)
	if hasActiveSNI && ruleInput.ListenMode == nil {
		mode := "tls_sni"
		ruleInput.ListenMode = &mode
	}
	if input.AccessLogEnabled != nil {
		ruleInput.AccessLogEnabled = OptionalBool{Set: true, Value: copyOptionalBoolValue(input.AccessLogEnabled)}
	}
	return ruleInput
}

func pluginHostL4RuleTags(requested []string, candidate pluginhost.Candidate) []string {
	tags := make([]string, 0, len(requested)+3)
	for _, tag := range requested {
		if tag == "plugin" || strings.HasPrefix(tag, pluginHostL4RuleTagPrefix) || strings.HasPrefix(tag, pluginHostL4RuleInstanceTagPrefix) {
			continue
		}
		tags = append(tags, tag)
	}
	tags = append(tags, pluginPublishRuleTags(candidate.Identity.PluginID)...)
	if instanceID := strings.TrimSpace(candidate.InstanceID); instanceID != "" {
		tags = append(tags, pluginHostL4RuleInstanceTagPrefix+instanceID)
	}
	return tags
}

func pluginHostL4RuleOwnedBy(rule L4Rule, pluginID string) bool {
	want := pluginHostL4RuleTagPrefix + strings.TrimSpace(pluginID)
	for _, tag := range rule.Tags {
		if tag == want {
			return true
		}
	}
	return false
}

func pluginHostL4RuleResult(rule L4Rule) map[string]any {
	return map[string]any{
		"rule_ref": strconv.Itoa(rule.ID),
		"agent_id": rule.AgentID,
		"enabled":  rule.Enabled,
	}
}

func decodePluginHostPayload(raw json.RawMessage, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return errPluginHostInvalid
	}
	return nil
}

func validPluginHostRef(value string) bool {
	value = strings.TrimSpace(value)
	return value != "" && len(value) <= 190 && !strings.ContainsAny(value, "\r\n\x00")
}
