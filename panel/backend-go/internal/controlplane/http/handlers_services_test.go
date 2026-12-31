package http

import (
	"context"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
)

type stubAgentServiceForOptions struct {
	AgentService
	agents []service.AgentSummary
}

func (s stubAgentServiceForOptions) List(context.Context) ([]service.AgentSummary, error) {
	return s.agents, nil
}
