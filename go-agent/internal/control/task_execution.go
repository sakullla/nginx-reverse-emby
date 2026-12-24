package control

import (
	"context"
	"strings"
	"sync"
)

const (
	maxConcurrentTaskExecutions = 4
	maxConcurrentPluginCalls    = 8
	taskQueueDepth              = 16
)

// Each stream has bounded FIFO queues. A slow diagnostic, transfer or plugin
// must leave capacity for the other classes and for credential revocation.
// The reader remains free to process ping and cancellation frames.
type taskExecutionGroup struct {
	ctx                           context.Context
	cancel                        context.CancelFunc
	handle                        func(context.Context, TaskMessage, taskUpdateFunc) error
	update                        taskUpdateFunc
	background, calls, management chan queuedTask
	wg                            sync.WaitGroup
	mu                            sync.Mutex
	pending                       map[string]context.CancelFunc
	firstErr                      error
}

type queuedTask struct {
	ctx  context.Context
	task TaskMessage
}

func newTaskExecutionGroup(ctx context.Context, cancel context.CancelFunc, handle func(context.Context, TaskMessage, taskUpdateFunc) error, update taskUpdateFunc) *taskExecutionGroup {
	g := &taskExecutionGroup{ctx: ctx, cancel: cancel, handle: handle, update: update, pending: make(map[string]context.CancelFunc)}
	g.background = g.workers(maxConcurrentTaskExecutions)
	g.calls = g.workers(maxConcurrentPluginCalls)
	g.management = g.workers(1)
	return g
}

func (g *taskExecutionGroup) workers(count int) chan queuedTask {
	queue := make(chan queuedTask, taskQueueDepth)
	for range count {
		g.wg.Go(func() {
			for job := range queue {
				if job.ctx.Err() == nil {
					if err := g.handle(job.ctx, job.task, g.update); err != nil && job.ctx.Err() == nil {
						g.mu.Lock()
						if g.firstErr == nil {
							g.firstErr = err
							g.cancel()
						}
						g.mu.Unlock()
					}
				}
				if queue == g.calls {
					g.finishCall(job.task.TaskID)
				}
			}
		})
	}
	return queue
}

// submit and Wait are owned by the stream reader.
func (g *taskExecutionGroup) submit(task TaskMessage) error {
	queue := g.background
	job := queuedTask{ctx: g.ctx, task: task}
	switch strings.TrimSpace(task.TaskType) {
	case TaskTypePluginCall:
		queue = g.calls
		g.mu.Lock()
		if _, ok := g.pending[task.TaskID]; ok {
			g.mu.Unlock()
			return nil
		}
		job.ctx, g.pending[task.TaskID] = context.WithCancel(g.ctx)
		g.mu.Unlock()
	case TaskTypePluginGenerationRevoke, TaskTypePKISecurityUpdate, TaskTypePKIForceRotation:
		queue = g.management
	}
	select {
	case queue <- job:
		return nil
	default:
		if queue == g.calls {
			g.finishCall(task.TaskID)
		}
		return g.update(g.ctx, task.TaskID, map[string]any{"state": "failed", "error": "agent task queue full"})
	}
}

func (g *taskExecutionGroup) cancelCall(id string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if cancel := g.pending[id]; cancel != nil {
		cancel()
	}
}

func (g *taskExecutionGroup) finishCall(id string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.pending[id]()
	delete(g.pending, id)
}

func (g *taskExecutionGroup) Wait() error {
	// A lost stream abandons synchronous callers. Previously accepted
	// background work retains its original lifetime and HTTP update fallback.
	g.mu.Lock()
	for _, cancel := range g.pending {
		cancel()
	}
	g.mu.Unlock()
	close(g.background)
	close(g.calls)
	close(g.management)
	g.wg.Wait()
	return g.firstErr
}
