package service

import (
	"context"
	"errors"
	"strings"
	"time"
)

const (
	pluginCallPrefix      = "rpc-"
	maxSessionPluginCalls = 16
)

var (
	errPluginCallBusy        = errors.New("agent plugin call limit reached")
	errPluginCallInterrupted = errors.New("agent plugin call interrupted")
)

// IsPluginCallRPC distinguishes a synchronous RPC from a durable task.
func IsPluginCallRPC(id string) bool {
	return strings.HasPrefix(id, pluginCallPrefix)
}

// Called under TaskService.mu before removing or replacing a session.
func (state taskSessionState) disconnectCalls() {
	for id, reply := range state.calls {
		delete(state.calls, id)
		close(reply)
	}
}

// Wait only before dispatch, subject to the caller's deadline and
// WaitForSession's recent-session and revocation checks.
func pluginSessionWait(pluginID string) time.Duration {
	if pluginID == "docker-app" {
		return 18 * time.Second
	}
	return 4 * time.Second
}

// CallPlugin multiplexes synchronous RPCs over the existing task stream. Only
// the original session can complete a request. No payload enters task history.
func (s *TaskService) CallPlugin(ctx context.Context, agentID string, payload map[string]any) (map[string]any, error) {
	agentID = strings.TrimSpace(agentID)
	pluginID, _ := payload["plugin_id"].(string)
	if !s.WaitForSession(ctx, agentID, pluginSessionWait(pluginID)) {
		return nil, errPluginHostAgentOffline
	}
	ctx, cancel := context.WithTimeout(ctx, s.taskTTL)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	deadline, _ := ctx.Deadline()
	id := pluginCallPrefix + s.nextTaskID()
	reply := make(chan TaskUpdateInput, 1)
	s.mu.Lock()
	state, ok := s.sessions[agentID]
	if !ok {
		s.mu.Unlock()
		return nil, errPluginHostAgentOffline
	}
	if len(state.calls) >= maxSessionPluginCalls {
		s.mu.Unlock()
		return nil, errPluginCallBusy
	}
	state.calls[id] = reply
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(state.calls, id)
		s.mu.Unlock()
	}()
	envelope := TaskEnvelope{ID: id, Type: TaskTypePluginCall, Payload: payload, CreatedAt: s.now().UTC(), Deadline: deadline}
	// A send/flush failure may follow successful delivery. Never replay an
	// opaque call on a replacement stream, including potentially mutating calls.
	if err := sendTaskWithContext(ctx, state.session, envelope); err != nil {
		if ctx.Err() == nil {
			s.UnregisterSession(agentID, state.session)
			_ = state.session.Close()
		}
		return nil, errors.Join(errPluginCallInterrupted, err)
	}
	select {
	case input, open := <-reply:
		if !open {
			return nil, errPluginCallInterrupted
		}
		if strings.TrimSpace(input.State) != "completed" {
			return nil, errPluginHostUnavailable
		}
		return input.Result, nil
	case <-ctx.Done():
		if stream, ok := state.session.(interface{ CancelPluginCall(string) }); ok {
			stream.CancelPluginCall(id)
		}
		return nil, errors.Join(errPluginCallInterrupted, ctx.Err())
	}
}
