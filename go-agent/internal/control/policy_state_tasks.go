package control

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/plugins/hostapi"
	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

const maxPolicyStateTaskPayloadBytes = 8192

// PolicyStateManager exposes bounded, instance-scoped inspection and removal of
// live atomic-state entries (restricted to the waf:ban: prefix).
type PolicyStateManager interface {
	ListPolicyState(instanceID, prefix string, limit int) ([]hostapi.AtomicStateEntry, bool, error)
	DeletePolicyState(instanceID, key string) (bool, error)
}

// PolicyStateTaskRequest is the control-plane -> Agent task wire shape for
// policy.state.list and policy.state.delete. It aligns with
// pluginsdk.PolicyStateManageRequest plus the instance_id namespace scope.
type PolicyStateTaskRequest struct {
	InstanceID string `json:"instance_id"`
	Action     string `json:"action,omitempty"`
	AgentID    string `json:"agent_id,omitempty"`
	Prefix     string `json:"prefix,omitempty"`
	Key        string `json:"key,omitempty"`
	Limit      int    `json:"limit,omitempty"`
}

func HandlePolicyStateTask(ctx context.Context, manager PolicyStateManager, task TaskMessage) (map[string]any, error) {
	if manager == nil {
		return nil, errors.New("policy state manager is unavailable")
	}
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	req, err := decodePolicyStateTaskRequest(task.RawPayload)
	if err != nil {
		return nil, err
	}
	if err := pluginsdk.ValidatePolicyIdentity(req.InstanceID); err != nil {
		return nil, fmt.Errorf("policy.state instance_id: %w", err)
	}
	if req.AgentID != "" {
		if err := pluginsdk.ValidatePolicyIdentity(req.AgentID); err != nil {
			return nil, fmt.Errorf("policy.state agent_id: %w", err)
		}
	}

	switch strings.TrimSpace(task.TaskType) {
	case TaskTypePolicyStateList:
		if req.Action != "" && req.Action != pluginsdk.PolicyStateManageActionList {
			return nil, fmt.Errorf("policy.state.list action %q is unsupported", req.Action)
		}
		if req.Key != "" {
			return nil, errors.New("policy.state.list does not accept key")
		}
		if err := validatePolicyStateTaskKey(req.Prefix, true); err != nil {
			return nil, fmt.Errorf("policy.state.list prefix: %w", err)
		}
		if req.Limit < 0 || req.Limit > pluginsdk.PolicyStateManageMaxListLimit {
			return nil, fmt.Errorf("policy.state.list limit must be within 0..%d", pluginsdk.PolicyStateManageMaxListLimit)
		}
		limit := req.Limit
		if limit == 0 {
			limit = pluginsdk.PolicyStateManageMaxListLimit
		}
		rawEntries, truncated, err := manager.ListPolicyState(req.InstanceID, req.Prefix, limit)
		if err != nil {
			return nil, err
		}
		entries := make([]pluginsdk.PolicyStateEntry, 0, len(rawEntries))
		for _, entry := range rawEntries {
			projected := pluginsdk.PolicyStateEntry{
				Key:   entry.Key,
				Value: append([]byte(nil), entry.Value...),
				TTLMs: entry.TTLMs,
			}
			if err := projected.Validate(); err != nil {
				return nil, err
			}
			entries = append(entries, projected)
		}
		wire := pluginsdk.PolicyStateManageResponse{
			Entries:   entries,
			Truncated: truncated,
		}
		if err := wire.Validate(); err != nil {
			return nil, err
		}
		return map[string]any{
			"entries":   entries,
			"truncated": truncated,
		}, nil

	case TaskTypePolicyStateDelete:
		if req.Action != "" && req.Action != pluginsdk.PolicyStateManageActionDelete {
			return nil, fmt.Errorf("policy.state.delete action %q is unsupported", req.Action)
		}
		if req.Prefix != "" || req.Limit != 0 {
			return nil, errors.New("policy.state.delete does not accept prefix or limit")
		}
		if err := validatePolicyStateTaskKey(req.Key, false); err != nil {
			return nil, fmt.Errorf("policy.state.delete key: %w", err)
		}
		deleted, err := manager.DeletePolicyState(req.InstanceID, req.Key)
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"deleted": deleted,
		}, nil

	default:
		return nil, fmt.Errorf("unsupported policy state task type %q", task.TaskType)
	}
}

func decodePolicyStateTaskRequest(raw map[string]any) (PolicyStateTaskRequest, error) {
	if raw == nil {
		return PolicyStateTaskRequest{}, errors.New("policy state task payload is required")
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return PolicyStateTaskRequest{}, err
	}
	if len(encoded) > maxPolicyStateTaskPayloadBytes {
		return PolicyStateTaskRequest{}, errors.New("policy state task payload exceeds the canonical bound")
	}
	var req PolicyStateTaskRequest
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		return PolicyStateTaskRequest{}, fmt.Errorf("decode policy state task payload: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return PolicyStateTaskRequest{}, errors.New("policy state task payload contains trailing data")
	}
	return req, nil
}

func validatePolicyStateTaskKey(value string, allowBarePrefix bool) error {
	if value == "" || value != strings.TrimSpace(value) || len(value) > pluginsdk.PolicyStateManageMaxKeyBytes || strings.ContainsAny(value, " \t\r\n\x00") {
		return errors.New("key is invalid")
	}
	if !strings.HasPrefix(value, pluginsdk.PolicyStateManageAllowedKeyPrefix) {
		return fmt.Errorf("key must start with %q", pluginsdk.PolicyStateManageAllowedKeyPrefix)
	}
	if !allowBarePrefix && len(value) == len(pluginsdk.PolicyStateManageAllowedKeyPrefix) {
		return errors.New("key must include a suffix after the allowed prefix")
	}
	return nil
}
