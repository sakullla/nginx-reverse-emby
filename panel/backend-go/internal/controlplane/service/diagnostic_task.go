package service

import (
	"errors"
	"strings"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

// ServiceDiagnoseTask builds the same scoped diagnostic request and time
// budget for the panel, Telegram and MCP. The agent probes candidates serially.
func ServiceDiagnoseTask(view ServiceView) (TaskCreateRequest, error) {
	if !view.Enabled {
		return TaskCreateRequest{}, errors.Join(ErrInvalidArgument, errors.New("service is disabled"))
	}
	if view.Status == ServiceStatusDeleting {
		return TaskCreateRequest{}, errors.Join(ErrInvalidArgument, errors.New("service is being deleted"))
	}
	backendCount := len(view.Backends)
	if backendCount == 0 {
		backendCount = 1
	}
	pathCount := diagnosticRelayPathCount(view.Routing.RelayLayers)
	switch view.Kind {
	case storage.ServiceKindWeb:
		return TaskCreateRequest{
			AgentID: view.EntryAgentID,
			Type:    TaskTypeDiagnoseHTTPRule,
			Payload: map[string]any{"service_id": view.ID, "kind": "http", "rule_id": view.ID, "rule_kind": "http"},
			TTL:     diagnosticTaskTTL(TaskTypeDiagnoseHTTPRule, backendCount*pathCount),
		}, nil
	case storage.ServiceKindPort:
		protocol := strings.ToLower(strings.TrimSpace(view.Entry.Protocol))
		if protocol != storage.ServiceProtocolTCP && protocol != storage.ServiceProtocolTCPUDP {
			return TaskCreateRequest{}, errors.Join(ErrInvalidArgument, errors.New("only tcp and tcp_udp port services support active diagnostics"))
		}
		return TaskCreateRequest{
			AgentID: view.EntryAgentID,
			Type:    TaskTypeDiagnoseL4TCPRule,
			Payload: map[string]any{"service_id": view.ID, "kind": "l4", "rule_id": view.ID, "rule_kind": "l4_tcp"},
			TTL:     diagnosticTaskTTL(TaskTypeDiagnoseL4TCPRule, backendCount*pathCount),
		}, nil
	default:
		return TaskCreateRequest{}, errors.Join(ErrInvalidArgument, errors.New("unknown service kind"))
	}
}

func diagnosticTaskTTL(taskType string, backendCount int) time.Duration {
	if backendCount <= 0 {
		backendCount = 1
	}
	candidateCount := backendCount * 2
	var perAttempt time.Duration
	switch taskType {
	case TaskTypeDiagnoseL4TCPRule:
		perAttempt = 3 * time.Second
	default:
		perAttempt = 5 * time.Second
	}
	return time.Duration(5*candidateCount)*perAttempt + 15*time.Second
}

func diagnosticRelayPathCount(layers [][]int) int {
	if len(layers) == 0 {
		return 1
	}
	count := 1
	for _, layer := range layers {
		if len(layer) == 0 {
			continue
		}
		count *= len(layer)
		if count >= 32 {
			return 32
		}
	}
	if count <= 0 {
		return 1
	}
	return count
}
