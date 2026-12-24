package control

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	pluginpolicy "github.com/sakullla/nginx-reverse-emby/go-agent/internal/plugins/policy"
)

const (
	maxTaskMessageLineBytes       = 4 * 1024 * 1024
	maxConcurrentTaskExecutions   = 4
	taskStreamMessageWriteTimeout = 15 * time.Second
	// Keep the application-level stream active before common 60-second proxy
	// and NAT idle cutoffs. Sending the first ping at the cutoff races teardown
	// and creates a recurring window where plugin.call has no Agent session.
	defaultTaskStreamPingInterval   = 30 * time.Second
	defaultTaskStreamPingAckTimeout = 20 * time.Second
)

type TaskClientConfig struct {
	MasterURL                 string
	AgentToken                string
	AgentID                   string
	AgentName                 string
	Version                   string
	Capabilities              []string
	ReconnectWait             time.Duration
	TaskStreamPingInterval    time.Duration
	TaskStreamLivenessTimeout time.Duration
	HTTPTransport             HTTPTransportConfig
	AgentTLS                  *tls.Config
	AgentTransport            *AgentControlTransport
	HTTPClient                *http.Client
	Handler                   TaskHandler
	PluginCaller              PluginCaller
	PolicyStateManager        PolicyStateManager
}

type TaskHandler interface {
	HandleTask(context.Context, TaskMessage) (map[string]any, error)
}

type TaskHandlerFunc func(context.Context, TaskMessage) (map[string]any, error)

func (f TaskHandlerFunc) HandleTask(ctx context.Context, task TaskMessage) (map[string]any, error) {
	return f(ctx, task)
}

type streamStatusError struct {
	statusCode int
	status     string
	probe      bool
}

func (e streamStatusError) Error() string {
	return fmt.Sprintf("task stream failed: %s", e.status)
}

type TaskClient struct {
	cfg             TaskClientConfig
	transport       *http.Transport
	sessionSeq      uint64
	streamSupported atomic.Bool
	sessionMu       sync.Mutex
	cancelSession   context.CancelFunc
}

func NewTaskClient(cfg TaskClientConfig) *TaskClient {
	if cfg.ReconnectWait <= 0 {
		cfg.ReconnectWait = time.Second
	}
	if cfg.TaskStreamPingInterval <= 0 {
		cfg.TaskStreamPingInterval = defaultTaskStreamPingInterval
	}
	if cfg.TaskStreamLivenessTimeout <= cfg.TaskStreamPingInterval {
		cfg.TaskStreamLivenessTimeout = cfg.TaskStreamPingInterval + defaultTaskStreamPingAckTimeout
	}
	cfg.MasterURL = strings.TrimRight(cfg.MasterURL, "/")
	cfg.MasterURL = normalizeMasterBaseURL(cfg.MasterURL)
	if cfg.HTTPClient != nil {
		return &TaskClient{cfg: cfg}
	}
	if cfg.AgentTransport != nil {
		cfg.HTTPClient = &http.Client{Transport: cfg.AgentTransport, CheckRedirect: cfg.AgentTransport.checkRedirect}
		return &TaskClient{cfg: cfg}
	}
	// Retain a separate TLS template for future transport rotations.
	cfg.AgentTLS = cfg.AgentTLS.Clone()
	transport := newHTTPTransport(cfg.HTTPTransport, cfg.AgentTLS)
	cfg.HTTPClient = &http.Client{Transport: transport}
	if cfg.AgentTLS != nil {
		cfg.HTTPClient.CheckRedirect = disallowControlRedirects
	}
	return &TaskClient{cfg: cfg, transport: transport}
}

func (c *TaskClient) Reconnect() {
	c.sessionMu.Lock()
	defer c.sessionMu.Unlock()
	if c.cancelSession != nil {
		c.cancelSession()
	}
}

func (c *TaskClient) SetPluginCaller(caller PluginCaller) {
	if c == nil {
		return
	}
	c.cfg.PluginCaller = caller
}

func (c *TaskClient) PluginCaller() PluginCaller {
	if c == nil {
		return nil
	}
	return c.cfg.PluginCaller
}

func (c *TaskClient) SetPolicyStateManager(manager PolicyStateManager) {
	if c == nil {
		return
	}
	c.cfg.PolicyStateManager = manager
}

func (c *TaskClient) PolicyStateManager() PolicyStateManager {
	if c == nil {
		return nil
	}
	return c.cfg.PolicyStateManager
}

func (c *TaskClient) resolvedPolicyStateManager() PolicyStateManager {
	if c != nil && c.cfg.PolicyStateManager != nil {
		return c.cfg.PolicyStateManager
	}
	return pluginpolicy.DefaultPolicyStateManager()
}

func (c *TaskClient) Run(ctx context.Context) error {
	return c.run(ctx, log.Printf)
}

// Only the session reader advances link state. A successful HTTP probe does
// not establish that the server can push a task over the new connection.
func (c *TaskClient) run(ctx context.Context, report func(string, ...any)) error {
	state := "starting"
	ready := func(protocol string) {
		if state == "ready" || ctx.Err() != nil {
			return
		}
		event := "ready"
		if state == "disconnected" {
			event = "recovered"
		}
		state = "ready"
		report("[agent] task stream %s protocol=%s", event, protocol)
	}
	disconnected := func(protocol string, err error) {
		if state == "disconnected" || ctx.Err() != nil {
			return
		}
		state = "disconnected"
		report("[agent] task stream disconnected protocol=%s reason=%s", protocol, taskStreamReason(err))
	}
	for {
		if ctx.Err() != nil {
			return nil
		}
		attemptCtx, cancel := context.WithCancel(ctx)
		c.sessionMu.Lock()
		c.cancelSession = cancel
		c.sessionMu.Unlock()
		err := c.runStreamSession(attemptCtx, ready)
		fallback := err != nil && attemptCtx.Err() == nil && isStreamUnavailable(err)
		if !fallback || state == "ready" {
			disconnected("ndjson", err)
		}
		if ctx.Err() == nil {
			// A completed stream is no proof that its underlying HTTP/2
			// connection is reusable. In particular, a half-open connection can
			// keep accepting new stream headers while every server push fails.
			// Rotate the transport before opening the next task session; merely
			// closing idle connections is racy while HTTP/2 retires the stream.
			c.rotateTransport()
		}
		if fallback && attemptCtx.Err() == nil {
			err = c.runSSESession(attemptCtx, ready)
			disconnected("sse", err)
			if ctx.Err() == nil && (c.cfg.AgentTLS != nil || c.cfg.AgentTransport != nil) {
				c.rotateTransport()
			}
		}
		cancel()
		c.sessionMu.Lock()
		c.cancelSession = nil
		c.sessionMu.Unlock()
		if ctx.Err() == nil {
			timer := time.NewTimer(c.cfg.ReconnectWait)
			select {
			case <-ctx.Done():
				timer.Stop()
				return nil
			case <-timer.C:
			}
			continue
		}
	}
}

var errTaskStreamLiveness = errors.New("task stream liveness timeout")

// Do not log remote status text, task contents or request URLs.
func taskStreamReason(err error) string {
	var status streamStatusError
	var timeout interface{ Timeout() bool }
	switch {
	case err == nil, errors.Is(err, io.EOF):
		return "eof"
	case errors.Is(err, errTaskStreamLiveness):
		return "heartbeat_timeout"
	case errors.Is(err, io.ErrClosedPipe):
		return "closed_pipe"
	case errors.As(err, &status):
		return fmt.Sprintf("http_%d", status.statusCode)
	case errors.As(err, &timeout) && timeout.Timeout():
		return "timeout"
	case errors.Is(err, context.Canceled):
		return "canceled"
	default:
		return "session_error"
	}
}

func (c *TaskClient) runStreamSession(ctx context.Context, ready func(string)) error {
	sessionID := c.nextSessionID()
	if !c.streamSupported.Load() {
		if err := c.probeStreamSession(ctx, sessionID); err != nil {
			return err
		}
	}

	sessionCtx, cancelSession := context.WithCancel(ctx)
	defer cancelSession()
	pr, pw := io.Pipe()
	defer pw.Close()
	stopRequestBodyClose := context.AfterFunc(sessionCtx, func() {
		_ = pw.CloseWithError(sessionCtx.Err())
	})
	defer stopRequestBodyClose()
	var writeMu sync.Mutex
	writeMessage := func(ctx context.Context, msg Message) error {
		data, err := encodeMessage(msg)
		if err != nil {
			return err
		}
		writeCtx, cancelWrite := context.WithTimeout(ctx, taskStreamMessageWriteTimeout)
		defer cancelWrite()
		writeMu.Lock()
		defer writeMu.Unlock()
		if err := writeTaskStreamPayload(writeCtx, pw, append(data, '\n')); err != nil {
			return err
		}
		return nil
	}

	req, err := http.NewRequestWithContext(sessionCtx, http.MethodPost, c.streamURL(sessionID), pr)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-ndjson")
	req.Header.Set("X-Agent-Token", c.cfg.AgentToken)

	helloWritten := make(chan error, 1)
	go func() {
		if sessionCtx.Err() != nil {
			helloWritten <- nil
			return
		}
		helloWritten <- writeMessage(sessionCtx, c.helloMessage(sessionID))
	}()

	resp, err := c.cfg.HTTPClient.Do(req)
	if err != nil {
		_ = pw.CloseWithError(err)
		c.discardConnections()
		return err
	}
	defer resp.Body.Close()
	stopResponseBodyClose := context.AfterFunc(sessionCtx, func() {
		_ = resp.Body.Close()
	})
	defer stopResponseBodyClose()

	if resp.StatusCode != http.StatusOK {
		_ = pw.Close()
		c.discardConnections()
		statusErr := streamStatusError{
			statusCode: resp.StatusCode,
			status:     resp.Status,
		}
		if isStreamUnavailable(statusErr) {
			c.streamSupported.Store(false)
		}
		return statusErr
	}

	contentType := resp.Header.Get("Content-Type")
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil || !strings.EqualFold(mediaType, "application/x-ndjson") {
		_ = pw.Close()
		c.discardConnections()
		return fmt.Errorf("task stream returned content type %q", contentType)
	}
	c.streamSupported.Store(true)

	if err := <-helloWritten; err != nil {
		return err
	}
	lastReceived := atomic.Int64{}
	lastReceived.Store(time.Now().UnixNano())
	healthErrs := make(chan error, 1)
	go c.monitorTaskStream(sessionCtx, cancelSession, writeMessage, &lastReceived, healthErrs)

	update := func(ctx context.Context, taskID string, payload map[string]any) error {
		msg := Message{
			Type: "update",
			Update: &UpdateMessage{
				TaskID: taskID,
			},
		}
		if state, ok := payload["state"].(string); ok {
			msg.Update.State = state
		}
		if errText, ok := payload["error"].(string); ok {
			msg.Update.Error = errText
		}
		if result, ok := payload["result"].(map[string]any); ok {
			msg.Update.Result = result
		}
		if ctx.Err() != nil {
			return nil
		}
		if err := writeMessage(ctx, msg); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return c.postUpdate(ctx, taskID, payload)
		}
		return nil
	}

	executions := newTaskExecutionGroup(ctx, cancelSession)
	scanner := newTaskMessageScanner(resp.Body)
	for scanner.Scan() {
		if sessionCtx.Err() != nil {
			break
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var msg Message
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			return err
		}
		if msg.Type == "ping" && msg.Ping != nil {
			if _, err := time.Parse(time.RFC3339Nano, msg.Ping.SentAt); err == nil {
				lastReceived.Store(time.Now().UnixNano())
				ready("ndjson")
			}
			continue
		}
		if msg.Type != "task" || msg.Task == nil || !validTask(*msg.Task) {
			continue
		}
		lastReceived.Store(time.Now().UnixNano())
		ready("ndjson")
		task := *msg.Task
		executions.Start(func(taskCtx context.Context) error {
			return c.handleTaskMessage(taskCtx, task, update)
		})
	}
	scanErr := scanner.Err()
	cancelSession()
	taskErr := executions.Wait()
	var healthErr error
	select {
	case healthErr = <-healthErrs:
	default:
	}
	if ctx.Err() != nil {
		return nil
	}
	if taskErr != nil {
		return taskErr
	}
	if healthErr != nil {
		return healthErr
	}
	if scanErr != nil {
		return scanErr
	}
	return nil
}

func (c *TaskClient) monitorTaskStream(
	ctx context.Context,
	cancel context.CancelFunc,
	writeMessage func(context.Context, Message) error,
	lastReceived *atomic.Int64,
	errs chan<- error,
) {
	pingTicker := time.NewTicker(c.cfg.TaskStreamPingInterval)
	defer pingTicker.Stop()
	checkInterval := c.cfg.TaskStreamPingInterval
	if third := c.cfg.TaskStreamLivenessTimeout / 3; third > 0 && third < checkInterval {
		checkInterval = third
	}
	livenessTicker := time.NewTicker(checkInterval)
	defer livenessTicker.Stop()
	report := func(err error) {
		select {
		case errs <- err:
		default:
		}
		cancel()
	}
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-pingTicker.C:
			err := writeMessage(ctx, Message{Type: "ping", Ping: &PingMessage{SentAt: now.UTC().Format(time.RFC3339Nano)}})
			if err != nil {
				report(fmt.Errorf("task stream ping failed: %w", err))
				return
			}
		case now := <-livenessTicker.C:
			last := time.Unix(0, lastReceived.Load())
			if now.Sub(last) >= c.cfg.TaskStreamLivenessTimeout {
				report(errTaskStreamLiveness)
				return
			}
		}
	}
}

func (c *TaskClient) probeStreamSession(ctx context.Context, sessionID string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, c.streamURL(sessionID), nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-Agent-Token", c.cfg.AgentToken)

	resp, err := c.cfg.HTTPClient.Do(req)
	if err != nil {
		c.discardConnections()
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		c.discardConnections()
		return streamStatusError{
			statusCode: resp.StatusCode,
			status:     resp.Status,
			probe:      true,
		}
	}

	contentType := resp.Header.Get("Content-Type")
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil || !strings.EqualFold(mediaType, "application/x-ndjson") {
		c.discardConnections()
		return fmt.Errorf("task stream probe returned content type %q", contentType)
	}
	return nil
}

func (c *TaskClient) runSSESession(ctx context.Context, ready func(string)) error {
	sessionID := c.nextSessionID()
	sessionCtx, cancelSession := context.WithCancel(ctx)
	defer cancelSession()
	req, err := http.NewRequestWithContext(sessionCtx, http.MethodGet, c.sessionURL(sessionID), nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-Agent-Token", c.cfg.AgentToken)

	resp, err := c.cfg.HTTPClient.Do(req)
	if err != nil {
		c.discardConnections()
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		c.discardConnections()
		return streamStatusError{statusCode: resp.StatusCode, status: resp.Status}
	}

	executions := newTaskExecutionGroup(ctx, cancelSession)
	scanner := newTaskMessageScanner(resp.Body)
	eventName := ""
	dataLines := make([]string, 0, 1)
	for scanner.Scan() {
		if sessionCtx.Err() != nil {
			break
		}
		line := scanner.Text()
		if line == "" {
			if eventName == "task" && len(dataLines) > 0 {
				var task TaskMessage
				if err := json.Unmarshal([]byte(strings.Join(dataLines, "\n")), &task); err != nil {
					cancelSession()
					return errors.Join(err, executions.Wait())
				}
				if validTask(task) {
					ready("sse")
					executions.Start(func(taskCtx context.Context) error {
						return c.handleTaskMessage(taskCtx, task, c.postUpdate)
					})
				}
			}
			eventName = ""
			dataLines = dataLines[:0]
			continue
		}
		if strings.HasPrefix(line, ":") {
			if stamp, ok := strings.CutPrefix(line, ": task-session-open "); ok {
				if _, err := time.Parse(time.RFC3339Nano, stamp); err == nil {
					ready("sse")
				}
			}
			continue
		}
		if strings.HasPrefix(line, "event:") {
			eventName = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
			continue
		}
		if strings.HasPrefix(line, "data:") {
			dataLines = append(dataLines, strings.TrimSpace(strings.TrimPrefix(line, "data:")))
		}
	}
	scanErr := scanner.Err()
	cancelSession()
	taskErr := executions.Wait()
	if ctx.Err() != nil {
		return nil
	}
	if taskErr != nil {
		return taskErr
	}
	if scanErr != nil {
		return scanErr
	}
	return nil
}

type taskExecutionGroup struct {
	ctx    context.Context
	cancel context.CancelFunc
	slots  chan struct{}

	wg       sync.WaitGroup
	errMu    sync.Mutex
	firstErr error
}

func newTaskExecutionGroup(ctx context.Context, cancel context.CancelFunc) *taskExecutionGroup {
	return &taskExecutionGroup{
		ctx:    ctx,
		cancel: cancel,
		slots:  make(chan struct{}, maxConcurrentTaskExecutions),
	}
}

func (g *taskExecutionGroup) Start(run func(context.Context) error) {
	if g == nil || run == nil {
		return
	}
	g.wg.Add(1)
	go func() {
		defer g.wg.Done()
		select {
		case g.slots <- struct{}{}:
			defer func() { <-g.slots }()
		case <-g.ctx.Done():
			return
		}
		if err := run(g.ctx); err != nil && g.ctx.Err() == nil {
			g.errMu.Lock()
			if g.firstErr == nil {
				g.firstErr = err
				g.cancel()
			}
			g.errMu.Unlock()
		}
	}()
}

func (g *taskExecutionGroup) Wait() error {
	if g == nil {
		return nil
	}
	g.wg.Wait()
	g.errMu.Lock()
	defer g.errMu.Unlock()
	return g.firstErr
}

func writeTaskStreamPayload(ctx context.Context, writer *io.PipeWriter, payload []byte) error {
	written := make(chan error, 1)
	go func() {
		_, err := writer.Write(payload)
		written <- err
	}()
	select {
	case err := <-written:
		return err
	case <-ctx.Done():
		_ = writer.CloseWithError(ctx.Err())
		<-written
		return ctx.Err()
	}
}

func (c *TaskClient) sessionURL(sessionID string) string {
	return c.taskEndpointURL("/api/agents/task-session", sessionID)
}

func (c *TaskClient) streamURL(sessionID string) string {
	return c.taskEndpointURL("/api/agents/task-stream", sessionID)
}

func (c *TaskClient) taskEndpointURL(path string, sessionID string) string {
	values := url.Values{}
	values.Set("agent_id", c.cfg.AgentID)
	values.Set("session_id", sessionID)
	return c.cfg.MasterURL + path + "?" + values.Encode()
}

func (c *TaskClient) nextSessionID() string {
	seq := atomic.AddUint64(&c.sessionSeq, 1)
	return fmt.Sprintf("%s-%d-%d", c.cfg.AgentID, time.Now().UTC().UnixNano(), seq)
}

func (c *TaskClient) helloMessage(sessionID string) Message {
	return Message{
		Type: "hello",
		Hello: &HelloMessage{
			AgentID:      c.cfg.AgentID,
			SessionID:    sessionID,
			Version:      c.cfg.Version,
			Capabilities: append([]string(nil), c.cfg.Capabilities...),
		},
	}
}

func encodeMessage(msg Message) ([]byte, error) {
	return json.Marshal(msg)
}

func newTaskMessageScanner(r io.Reader) *bufio.Scanner {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), maxTaskMessageLineBytes)
	return scanner
}

func validTask(task TaskMessage) bool {
	return strings.TrimSpace(task.TaskID) != "" && strings.TrimSpace(task.TaskType) != ""
}

type taskUpdateFunc func(context.Context, string, map[string]any) error

func (c *TaskClient) handleTaskMessage(ctx context.Context, task TaskMessage, update taskUpdateFunc) error {
	taskType := strings.TrimSpace(task.TaskType)
	if strings.TrimSpace(task.TaskID) == "" || taskType == "" {
		return nil
	}

	// Synchronous plugin.call RPCs transition directly from dispatched to
	// completed/failed; skipping the extra blocking "running" write halves
	// upload pipe traffic and avoids aborting RPCs on momentary packet-loss stalls.
	if taskType != TaskTypePluginCall {
		if err := update(ctx, task.TaskID, map[string]any{"state": "running"}); err != nil {
			return err
		}
	}

	taskCtx, cancel := contextWithTaskDeadline(ctx, task.Deadline)
	defer cancel()

	var (
		result map[string]any
		err    error
	)
	if taskType == TaskTypePluginGenerationRevoke {
		revoker, _ := c.cfg.PluginCaller.(PluginGenerationRevoker)
		result, err = HandlePluginGenerationRevokeTask(taskCtx, revoker, task)
	} else if taskType == TaskTypePluginCall {
		result, err = HandlePluginCallTask(taskCtx, c.cfg.PluginCaller, task)
	} else if taskType == TaskTypePolicyStateList || taskType == TaskTypePolicyStateDelete {
		result, err = HandlePolicyStateTask(taskCtx, c.resolvedPolicyStateManager(), task)
	} else if c.cfg.Handler == nil {
		return update(ctx, task.TaskID, map[string]any{
			"state": "failed",
			"error": "no task handler configured",
		})
	} else {
		result, err = c.cfg.Handler.HandleTask(taskCtx, task)
	}
	if err != nil {
		return update(ctx, task.TaskID, map[string]any{
			"state": "failed",
			"error": err.Error(),
		})
	}
	if taskType == TaskTypeProbeBackendReachability {
		result = withProbeExecutingNode(c.cfg.AgentID, result)
	}
	return update(ctx, task.TaskID, map[string]any{
		"state":  "completed",
		"result": result,
	})
}

// withProbeExecutingNode records the agent that executed a reachability probe.
// It does not change status: an untested dial must not become connected here.
func withProbeExecutingNode(agentID string, result map[string]any) map[string]any {
	agentID = strings.TrimSpace(agentID)
	if result == nil || agentID == "" {
		return result
	}
	if current, _ := result[ProbeResultAgentID].(string); strings.TrimSpace(current) != "" {
		return result
	}
	stamped := make(map[string]any, len(result)+1)
	for key, value := range result {
		stamped[key] = value
	}
	stamped[ProbeResultAgentID] = agentID
	return stamped
}

func contextWithTaskDeadline(parent context.Context, rawDeadline string) (context.Context, context.CancelFunc) {
	deadline, err := time.Parse(time.RFC3339, strings.TrimSpace(rawDeadline))
	if err != nil || deadline.IsZero() {
		return context.WithCancel(parent)
	}
	return context.WithDeadline(parent, deadline)
}

func (c *TaskClient) postUpdate(ctx context.Context, taskID string, payload map[string]any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.updateURL(taskID), bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Agent-Token", c.cfg.AgentToken)

	resp, err := c.cfg.HTTPClient.Do(req)
	if err != nil {
		c.discardConnections()
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		c.discardConnections()
		return fmt.Errorf("task update failed: %s", resp.Status)
	}
	return nil
}

func (c *TaskClient) discardConnections() {
	if c.transport != nil {
		c.transport.CloseIdleConnections()
		return
	}
	if c.cfg.HTTPClient != nil {
		if transport, ok := c.cfg.HTTPClient.Transport.(interface{ CloseIdleConnections() }); ok {
			transport.CloseIdleConnections()
		}
	}
}

func (c *TaskClient) rotateTransport() {
	if c == nil || c.cfg.HTTPClient == nil {
		return
	}
	if c.cfg.AgentTransport != nil {
		c.cfg.AgentTransport.RotateConnections()
		return
	}
	currentClient := c.cfg.HTTPClient
	currentTransport, ok := currentClient.Transport.(*http.Transport)
	if !ok || currentTransport == nil {
		c.discardConnections()
		return
	}

	var nextTransport *http.Transport
	if c.transport != nil {
		nextTransport = newHTTPTransport(c.cfg.HTTPTransport, c.cfg.AgentTLS)
		c.transport = nextTransport
	} else {
		nextTransport = currentTransport.Clone()
	}
	nextClient := *currentClient
	nextClient.Transport = nextTransport
	c.cfg.HTTPClient = &nextClient
	currentTransport.CloseIdleConnections()
}

func (c *TaskClient) updateURL(taskID string) string {
	return fmt.Sprintf("%s/api/agent-tasks/%s/updates", c.cfg.MasterURL, taskID)
}

func isStreamUnavailable(err error) bool {
	var streamErr streamStatusError
	if !errors.As(err, &streamErr) {
		return false
	}

	switch streamErr.statusCode {
	case http.StatusNotFound, http.StatusMethodNotAllowed, http.StatusNotImplemented:
		return true
	case http.StatusUnauthorized:
		return streamErr.probe
	default:
		return false
	}
}
