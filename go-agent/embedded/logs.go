package embedded

import (
	"context"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/control"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/observability"
)

type AccessLogEntry = observability.AccessLogEntry
type AccessLogQuery = observability.AccessLogQuery
type AccessLogQueryResult = observability.AccessLogQueryResult
type ProcessLogEntry = observability.ProcessLogEntry
type ProcessLogQuery = observability.ProcessLogQuery
type ProcessLogQueryResult = observability.ProcessLogQueryResult

const (
	TaskTypeQueryAccessLogs = control.TaskTypeQueryAccessLogs
	TaskTypeQueryAgentLogs  = control.TaskTypeQueryAgentLogs
)

// InstallProcessLogCapture installs the process-wide slog/stderr tee ring buffer
// so embedded local agents also expose runtime logs over query_agent_logs.
func InstallProcessLogCapture() {
	observability.InstallProcessLogCapture(observability.DefaultProcessLogBuffer())
}

// QueryAccessLogs executes a read-only query against the process default access log store.
func QueryAccessLogs(query AccessLogQuery) AccessLogQueryResult {
	return observability.DefaultAccessLogStore().Query(query)
}

// QueryProcessLogs executes a read-only query against the process runtime log ring buffer.
func QueryProcessLogs(query ProcessLogQuery) ProcessLogQueryResult {
	return observability.DefaultProcessLogBuffer().Query(query)
}

// RecordProcessLog appends a runtime log entry into the embedded process log ring buffer.
func RecordProcessLog(level, source, message string) {
	observability.DefaultProcessLogBuffer().Record(level, source, message)
}

// RecordAccessLog appends a redacted access log entry into the default access log store.
func RecordAccessLog(entry AccessLogEntry) {
	observability.RecordAccessLog(entry)
}

// HandleLogTask executes query_access_logs or query_agent_logs against the
// embedded runtime's access log store and process log buffer.
func (r *Runtime) HandleLogTask(ctx context.Context, taskType string, payload map[string]any) (map[string]any, error) {
	if r != nil && r.app != nil {
		if handler, ok := r.app.(interface {
			HandleLogTask(context.Context, string, map[string]any) (map[string]any, error)
		}); ok {
			return handler.HandleLogTask(ctx, taskType, payload)
		}
	}
	return control.HandleLogQueryTask(control.TaskMessage{
		TaskType:   taskType,
		RawPayload: payload,
	}, observability.DefaultAccessLogStore(), observability.DefaultProcessLogBuffer())
}
