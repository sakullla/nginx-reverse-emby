package embedded

import (
	"context"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/control"
	pluginpolicy "github.com/sakullla/nginx-reverse-emby/go-agent/internal/plugins/policy"
)

const (
	TaskTypePolicyStateList   = control.TaskTypePolicyStateList
	TaskTypePolicyStateDelete = control.TaskTypePolicyStateDelete
)

// HandlePolicyStateTask executes policy.state.list or policy.state.delete
// against the process active policy generation's bounded atomic state.
func HandlePolicyStateTask(ctx context.Context, taskType string, payload map[string]any) (map[string]any, error) {
	return control.HandlePolicyStateTask(ctx, pluginpolicy.DefaultPolicyStateManager(), control.TaskMessage{
		TaskType:   taskType,
		RawPayload: payload,
	})
}

// HandlePolicyStateTask executes policy.state.list or policy.state.delete
// against the embedded runtime (falling back to the process active policy
// generation state when the runtime does not override the handler).
func (r *Runtime) HandlePolicyStateTask(ctx context.Context, taskType string, payload map[string]any) (map[string]any, error) {
	if r != nil && r.app != nil {
		if handler, ok := r.app.(interface {
			HandlePolicyStateTask(context.Context, string, map[string]any) (map[string]any, error)
		}); ok {
			return handler.HandlePolicyStateTask(ctx, taskType, payload)
		}
	}
	return HandlePolicyStateTask(ctx, taskType, payload)
}
