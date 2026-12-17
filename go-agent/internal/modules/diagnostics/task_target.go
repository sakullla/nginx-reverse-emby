package diagnostics

import (
	"errors"
	"fmt"
	"strings"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/control"
)

// TaskTypeDiagnoseService diagnoses one service. The payload kind selects the
// http or l4 prober; the legacy rule task types imply their kind.
const TaskTypeDiagnoseService = "diagnose_service"

const (
	diagnosticKindHTTP = "http"
	diagnosticKindL4   = "l4"
)

type diagnosticTarget struct {
	kind string
	id   int
}

// diagnosticTaskTarget resolves the service kind and ID of a diagnose task.
// service_id/kind are the current fields; rule_id/rule_kind stay accepted for
// tasks created before the service center migration.
func diagnosticTaskTarget(taskType string, payload map[string]any) (diagnosticTarget, error) {
	taskKind := ""
	switch strings.TrimSpace(taskType) {
	case control.TaskTypeDiagnoseHTTPRule:
		taskKind = diagnosticKindHTTP
	case control.TaskTypeDiagnoseL4TCPRule:
		taskKind = diagnosticKindL4
	case TaskTypeDiagnoseService:
	default:
		return diagnosticTarget{}, fmt.Errorf("unsupported task type %q", taskType)
	}
	kind, err := payloadDiagnosticKind(payload)
	if err != nil {
		return diagnosticTarget{}, err
	}
	switch {
	case kind == "" && taskKind == "":
		return diagnosticTarget{}, errors.New("kind is required")
	case kind == "":
		kind = taskKind
	case taskKind != "" && kind != taskKind:
		return diagnosticTarget{}, fmt.Errorf("kind %q does not match task type %q", kind, taskType)
	}
	id, err := payloadServiceID(payload)
	if err != nil {
		return diagnosticTarget{}, err
	}
	return diagnosticTarget{kind: kind, id: id}, nil
}

func payloadDiagnosticKind(payload map[string]any) (string, error) {
	kind, err := normalizedPayloadKind(payload, "kind")
	if err != nil {
		return "", err
	}
	legacy, err := normalizedPayloadKind(payload, "rule_kind")
	if err != nil {
		return "", err
	}
	if kind != "" && legacy != "" && kind != legacy {
		return "", fmt.Errorf("kind %q conflicts with rule_kind %q", kind, legacy)
	}
	if kind == "" {
		kind = legacy
	}
	return kind, nil
}

func normalizedPayloadKind(payload map[string]any, field string) (string, error) {
	value, ok := payload[field]
	if !ok || value == nil {
		return "", nil
	}
	raw, ok := value.(string)
	if !ok {
		return "", fmt.Errorf("invalid %s type %T", field, value)
	}
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "":
		return "", nil
	case "http":
		return diagnosticKindHTTP, nil
	case "l4", "l4_tcp":
		return diagnosticKindL4, nil
	default:
		return "", fmt.Errorf("unsupported %s %q", field, raw)
	}
}

func payloadServiceID(payload map[string]any) (int, error) {
	serviceID, hasService, err := optionalPayloadID(payload, "service_id")
	if err != nil {
		return 0, err
	}
	ruleID, hasRule, err := optionalPayloadID(payload, "rule_id")
	if err != nil {
		return 0, err
	}
	switch {
	case hasService && hasRule && serviceID != ruleID:
		return 0, fmt.Errorf("service_id %d conflicts with rule_id %d", serviceID, ruleID)
	case hasService:
		return serviceID, nil
	case hasRule:
		return ruleID, nil
	default:
		return 0, errors.New("service_id is required")
	}
}

func optionalPayloadID(payload map[string]any, field string) (int, bool, error) {
	value, ok := payload[field]
	if !ok || value == nil {
		return 0, false, nil
	}
	id, err := positivePayloadID(value)
	if err != nil {
		return 0, false, fmt.Errorf("invalid %s: %w", field, err)
	}
	return id, true, nil
}
