package app

import (
	"context"
	"log"
	"path/filepath"
	"strings"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/control"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/observability"
)

func (a *App) initAccessLogStore(dataDir string) {
	if a == nil {
		return
	}
	path := ""
	if trimmed := strings.TrimSpace(dataDir); trimmed != "" {
		path = filepath.Join(trimmed, "logs", "access.jsonl")
	}
	cfg := observability.DefaultAccessLogConfig(path)
	store, err := observability.NewAccessLogStore(cfg)
	if err != nil {
		log.Printf("[agent] failed to open access log file %q, falling back to memory ring buffer: %v", path, err)
		cfg.Path = ""
		store, _ = observability.NewAccessLogStore(cfg)
	}
	if store != nil {
		a.accessLogs = store
		observability.SetDefaultAccessLogStore(store)
	}
}

// HandleLogTask executes read-only access log or process runtime log queries
// against the agent's local stores. It backs both remote task streams and the
// embedded runtime's in-process task bridge.
func (a *App) HandleLogTask(_ context.Context, taskType string, payload map[string]any) (map[string]any, error) {
	var accessLogs *observability.AccessLogStore
	if a != nil {
		accessLogs = a.accessLogs
	}
	return control.HandleLogQueryTask(control.TaskMessage{
		TaskType:   taskType,
		RawPayload: payload,
	}, accessLogs, observability.DefaultProcessLogBuffer())
}
