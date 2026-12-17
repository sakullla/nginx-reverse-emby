package http

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
)

const maxTaskStreamLineBytes = 4 * 1024 * 1024

func (d Dependencies) handleAgentRuleDiagnose(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}

	agentID := r.PathValue("agentID")
	ruleID, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || ruleID <= 0 {
		writeJSON(w, http.StatusBadRequest, errorPayload("invalid rule id"))
		return
	}

	rule, err := d.RuleService.Get(r.Context(), agentID, ruleID)
	if err != nil {
		status, body := mapServiceError(err)
		writeJSON(w, status, body)
		return
	}

	task, err := d.TaskService.CreateAndDispatch(service.TaskCreateRequest{
		AgentID: agentID,
		Type:    service.TaskTypeDiagnoseHTTPRule,
		Payload: map[string]any{
			"rule_id":   ruleID,
			"rule_kind": "http",
		},
		TTL: diagnosticHTTPTaskTTL(rule),
	})
	if err != nil {
		status, body := mapServiceError(err)
		writeJSON(w, status, body)
		return
	}

	writeJSON(w, http.StatusAccepted, map[string]any{
		"ok":      true,
		"task_id": task.ID,
		"task":    task,
	})
}

func (d Dependencies) handleAgentL4RuleDiagnose(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}

	agentID := r.PathValue("agentID")
	ruleID, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || ruleID <= 0 {
		writeJSON(w, http.StatusBadRequest, errorPayload("invalid rule id"))
		return
	}

	rule, err := d.L4RuleService.Get(r.Context(), agentID, ruleID)
	if err != nil {
		status, body := mapServiceError(err)
		writeJSON(w, status, body)
		return
	}
	if !strings.EqualFold(strings.TrimSpace(rule.Protocol), "tcp") {
		writeJSON(w, http.StatusBadRequest, errorPayload("only tcp l4 rules support diagnostics"))
		return
	}

	task, err := d.TaskService.CreateAndDispatch(service.TaskCreateRequest{
		AgentID: agentID,
		Type:    service.TaskTypeDiagnoseL4TCPRule,
		Payload: map[string]any{
			"rule_id":   ruleID,
			"rule_kind": "l4_tcp",
		},
		TTL: diagnosticL4TaskTTL(rule),
	})
	if err != nil {
		status, body := mapServiceError(err)
		writeJSON(w, status, body)
		return
	}

	writeJSON(w, http.StatusAccepted, map[string]any{
		"ok":      true,
		"task_id": task.ID,
		"task":    task,
	})
}

func diagnosticTaskTTL(taskType string, backendCount int) time.Duration {
	if backendCount <= 0 {
		backendCount = 1
	}
	candidateCount := backendCount * 2
	var perAttempt time.Duration
	switch taskType {
	case service.TaskTypeDiagnoseL4TCPRule:
		perAttempt = 3 * time.Second
	default:
		perAttempt = 5 * time.Second
	}
	return time.Duration(5*candidateCount)*perAttempt + 15*time.Second
}

func diagnosticHTTPTaskTTL(rule service.HTTPRule) time.Duration {
	backendCount := diagnosticHTTPBackendCount(rule)
	pathCount := diagnosticRelayPathCount(rule.RelayLayers)
	return diagnosticTaskTTL(service.TaskTypeDiagnoseHTTPRule, backendCount*pathCount)
}

func diagnosticL4TaskTTL(rule service.L4Rule) time.Duration {
	backendCount := diagnosticL4BackendCount(rule)
	pathCount := diagnosticRelayPathCount(rule.RelayLayers)
	return diagnosticTaskTTL(service.TaskTypeDiagnoseL4TCPRule, backendCount*pathCount)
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

func diagnosticHTTPBackendCount(rule service.HTTPRule) int {
	if len(rule.Backends) > 0 {
		return len(rule.Backends)
	}
	return 1
}

func diagnosticL4BackendCount(rule service.L4Rule) int {
	if len(rule.Backends) > 0 {
		return len(rule.Backends)
	}
	return 1
}

func (d Dependencies) handleAgentTask(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}

	task, err := d.TaskService.Get(r.Context(), r.PathValue("agentID"), r.PathValue("taskID"))
	if err != nil {
		status, body := mapServiceError(err)
		writeJSON(w, status, body)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":   true,
		"task": task,
	})
}

func (d Dependencies) handleAgentTaskUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}

	agent, ok := d.authenticateAgentRequest(w, r)
	if !ok {
		return
	}

	var payload struct {
		State  string         `json:"state"`
		Result map[string]any `json:"result"`
		Error  string         `json:"error"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeJSON(w, http.StatusBadRequest, errorPayload("invalid JSON body"))
		return
	}

	err := d.TaskService.ApplyUpdate(r.Context(), service.TaskUpdateInput{
		AgentID: agent.ID,
		TaskID:  r.PathValue("taskID"),
		State:   strings.TrimSpace(payload.State),
		Result:  payload.Result,
		Error:   strings.TrimSpace(payload.Error),
	})
	if err != nil {
		status, body := mapServiceError(err)
		writeJSON(w, status, body)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (d Dependencies) handleAgentTaskSession(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	agent, ok := d.authenticateAgentRequest(w, r)
	if !ok {
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSON(w, http.StatusInternalServerError, errorPayload("streaming unsupported"))
		return
	}

	r, authorize, stopWatching := watchAgentControlTaskStream(w, r)
	defer stopWatching()
	sessionCtx, cancelSession := context.WithCancel(r.Context())
	defer cancelSession()
	session := newSSETaskSession(w, flusher, cancelSession)
	session.authorize = authorize
	sessionID := strings.TrimSpace(r.URL.Query().Get("session_id"))
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	if err := d.TaskService.RegisterSession(service.TaskSessionRegistration{
		AgentID:    agent.ID,
		SessionID:  sessionID,
		Session:    session,
		RemoteAddr: remoteIPFromRequest(r, d.Config.TrustForwardedHeaders),
	}); err != nil {
		log.Printf("[tasks] register SSE session failed agent=%q session=%q: %v", agent.ID, sessionID, err)
		status, body := mapServiceError(err)
		writeJSON(w, status, body)
		return
	}
	log.Printf("[tasks] registered SSE session agent=%q session=%q", agent.ID, sessionID)
	defer func() {
		d.TaskService.UnregisterSession(agent.ID, session)
		_ = session.Close()
		log.Printf("[tasks] unregistered SSE session agent=%q session=%q", agent.ID, sessionID)
	}()

	if err := session.SendCommentContext(sessionCtx, fmt.Sprintf("task-session-open %s", time.Now().UTC().Format(time.RFC3339))); err != nil {
		return
	}

	<-sessionCtx.Done()
}

func (d Dependencies) handleAgentTaskStream(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodHead {
		if _, ok := d.authenticateAgentRequest(w, r); !ok {
			return
		}
		w.Header().Set("Content-Type", "application/x-ndjson")
		w.WriteHeader(http.StatusOK)
		return
	}
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	agent, ok := d.authenticateAgentRequest(w, r)
	if !ok {
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSON(w, http.StatusInternalServerError, errorPayload("streaming unsupported"))
		return
	}
	// HTTP/2 is full duplex by definition. ResponseController's opt-in is for
	// HTTP/1 and may be unsupported by an otherwise valid HTTP/2 writer.
	if r.ProtoMajor < 2 {
		if err := http.NewResponseController(w).EnableFullDuplex(); err != nil {
			writeJSON(w, http.StatusNotImplemented, errorPayload("streaming unsupported"))
			return
		}
	}

	r, authorize, stopWatching := watchAgentControlTaskStream(w, r)
	defer stopWatching()
	sessionCtx, cancelSession := context.WithCancel(r.Context())
	defer cancelSession()
	r = r.WithContext(sessionCtx)
	session := newNDJSONTaskSession(w, flusher, cancelSession, r.Body)
	session.authorize = authorize
	sessionID := strings.TrimSpace(r.URL.Query().Get("session_id"))
	scanner := newTaskStreamScanner(r.Body)
	if !scanner.Scan() {
		if err := scanner.Err(); err != nil {
			log.Printf("[tasks] read stream hello failed agent=%q session=%q: %v", agent.ID, sessionID, err)
		}
		writeJSON(w, http.StatusBadRequest, errorPayload("task stream hello is required"))
		return
	}
	var hello taskStreamMessage
	if err := json.Unmarshal([]byte(strings.TrimSpace(scanner.Text())), &hello); err != nil || hello.Type != "hello" {
		writeJSON(w, http.StatusBadRequest, errorPayload("invalid task stream hello"))
		return
	}
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	// Publish the session only after the response stream is established. A
	// replacement may spend time closing its predecessor; exposing its writer
	// before this flush lets concurrent task dispatch race a half-initialized
	// HTTP response and poison every reconnect that follows.
	w.WriteHeader(http.StatusOK)
	flusher.Flush()
	if err := d.TaskService.RegisterSession(service.TaskSessionRegistration{
		AgentID:    agent.ID,
		SessionID:  sessionID,
		Session:    session,
		RemoteAddr: remoteIPFromRequest(r, d.Config.TrustForwardedHeaders),
	}); err != nil {
		log.Printf("[tasks] register stream failed agent=%q session=%q: %v", agent.ID, sessionID, err)
		_ = session.Close()
		return
	}
	if isAgentControlTunnel(r.Context()) && d.AgentControlMigration != nil {
		stop := d.AgentControlMigration.ObserveTaskStream(agent.ID, sessionCtx)
		defer stop()
	}
	log.Printf("[tasks] registered stream session agent=%q session=%q", agent.ID, sessionID)
	defer func() {
		d.TaskService.UnregisterSession(agent.ID, session)
		log.Printf("[tasks] unregistering stream session agent=%q session=%q", agent.ID, sessionID)
		_ = session.Close()
		log.Printf("[tasks] unregistered stream session agent=%q session=%q", agent.ID, sessionID)
	}()

	if err := d.readTaskStreamUpdatesFromScanner(r, scanner, agent.ID, session); sessionCtx.Err() == nil {
		if err == nil {
			log.Printf("[tasks] stream request body reached EOF for agent %q", agent.ID)
		} else {
			log.Printf("[tasks] stream ended for agent %q: %v", agent.ID, err)
		}
	}
}

func (d Dependencies) readTaskStreamUpdates(r *http.Request, agentID string, session *ndjsonTaskSession) error {
	return d.readTaskStreamUpdatesFromScanner(r, newTaskStreamScanner(r.Body), agentID, session)
}

func newTaskStreamScanner(body io.Reader) *bufio.Scanner {
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 0, 64*1024), maxTaskStreamLineBytes)
	return scanner
}

func (d Dependencies) readTaskStreamUpdatesFromScanner(r *http.Request, scanner *bufio.Scanner, agentID string, session *ndjsonTaskSession) error {
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if session != nil && session.authorize != nil {
			if err := session.authorize(); err != nil {
				return err
			}
		}
		var message taskStreamMessage
		if err := json.Unmarshal([]byte(line), &message); err != nil {
			return err
		}
		if message.Type == "ping" {
			if session == nil {
				return errors.New("task stream session is unavailable")
			}
			if err := session.SendPingContext(r.Context(), time.Now().UTC()); err != nil {
				return err
			}
			continue
		}
		if message.Type != "update" || message.Update == nil {
			continue
		}
		if err := d.TaskService.ApplyUpdate(r.Context(), service.TaskUpdateInput{
			AgentID: agentID,
			TaskID:  strings.TrimSpace(message.Update.TaskID),
			State:   strings.TrimSpace(message.Update.State),
			Result:  message.Update.Result,
			Error:   strings.TrimSpace(message.Update.Error),
		}); err != nil {
			return err
		}
	}
	return scanner.Err()
}

type taskStreamMessage struct {
	Type   string            `json:"type"`
	Update *taskStreamUpdate `json:"update"`
}

type taskStreamUpdate struct {
	TaskID string         `json:"task_id"`
	State  string         `json:"state"`
	Result map[string]any `json:"result"`
	Error  string         `json:"error"`
}

func (d Dependencies) authenticateAgentRequest(w http.ResponseWriter, r *http.Request) (service.AgentSummary, bool) {
	agentToken := strings.TrimSpace(r.Header.Get("X-Agent-Token"))
	if agentToken == "" {
		writeJSON(w, http.StatusUnauthorized, errorPayload("Unauthorized: missing agent token"))
		return service.AgentSummary{}, false
	}

	agent, err := d.AgentService.GetByToken(r.Context(), agentToken)
	if err != nil {
		status, body := mapServiceError(err)
		writeJSON(w, status, body)
		return service.AgentSummary{}, false
	}
	return agent, true
}

type sseTaskSession struct {
	writer       http.ResponseWriter
	flusher      http.Flusher
	stateMu      sync.Mutex
	writeMu      sync.Mutex
	activeWrites sync.WaitGroup
	cancel       context.CancelFunc
	authorize    func() error
	closed       bool
	closeDone    chan struct{}
}

const taskSessionWriteTimeout = 15 * time.Second

func newSSETaskSession(writer http.ResponseWriter, flusher http.Flusher, cancel context.CancelFunc) *sseTaskSession {
	return &sseTaskSession{
		writer:  writer,
		flusher: flusher,
		cancel:  cancel,
	}
}

func (s *sseTaskSession) SendTask(task service.TaskEnvelope) error {
	return s.SendTaskContext(context.Background(), task)
}

func (s *sseTaskSession) SendTaskContext(ctx context.Context, task service.TaskEnvelope) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.authorize != nil {
		if err := s.authorize(); err != nil {
			return err
		}
	}
	payload, err := json.Marshal(map[string]any{
		"task_id":    task.ID,
		"task_type":  task.Type,
		"payload":    task.Payload,
		"deadline":   task.Deadline.UTC().Format(time.RFC3339),
		"created_at": task.CreatedAt.UTC().Format(time.RFC3339),
	})
	if err != nil {
		return err
	}

	return s.writeFrameContext(ctx, fmt.Sprintf("event: task\ndata: %s\n\n", payload))
}

func (s *sseTaskSession) SendCommentContext(ctx context.Context, comment string) error {
	return s.writeFrameContext(ctx, fmt.Sprintf(": %s\n\n", comment))
}

func (s *sseTaskSession) writeFrameContext(ctx context.Context, frame string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	controller := http.NewResponseController(s.writer)
	deadline := time.Now().Add(taskSessionWriteTimeout)
	if contextDeadline, ok := ctx.Deadline(); ok && contextDeadline.Before(deadline) {
		deadline = contextDeadline
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	s.stateMu.Lock()
	if s.closed {
		s.stateMu.Unlock()
		return fmt.Errorf("%w: session closed", service.ErrInvalidArgument)
	}
	// Admission and the initial deadline are one state transition relative to
	// CloseContext. Once closed, no later sender can restore a future deadline.
	_ = controller.SetWriteDeadline(deadline)
	s.activeWrites.Add(1)
	s.stateMu.Unlock()
	defer s.activeWrites.Done()
	defer s.clearWriteDeadline(controller)
	if _, err := io.WriteString(s.writer, frame); err != nil {
		return err
	}
	s.flusher.Flush()
	return nil
}

func (s *sseTaskSession) Close() error {
	return s.CloseContext(context.Background())
}

func (s *sseTaskSession) CloseContext(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	s.stateMu.Lock()
	firstClose := !s.closed
	var cancel context.CancelFunc
	if firstClose {
		s.closed = true
		s.closeDone = make(chan struct{})
		cancel = s.cancel
		if s.writer != nil {
			_ = http.NewResponseController(s.writer).SetWriteDeadline(time.Now())
		}
	}
	done := s.closeDone
	s.stateMu.Unlock()
	if firstClose {
		if cancel != nil {
			cancel()
		}
		go func() {
			s.activeWrites.Wait()
			close(done)
		}()
	}
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *sseTaskSession) clearWriteDeadline(controller *http.ResponseController) {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	if !s.closed {
		_ = controller.SetWriteDeadline(time.Time{})
	}
}

type ndjsonTaskSession struct {
	writer       http.ResponseWriter
	flusher      http.Flusher
	stateMu      sync.Mutex
	writeMu      sync.Mutex
	activeWrites sync.WaitGroup
	cancel       context.CancelFunc
	authorize    func() error
	body         io.Closer
	closed       bool
	closeDone    chan struct{}
	closeErr     error
}

func newNDJSONTaskSession(writer http.ResponseWriter, flusher http.Flusher, cancel context.CancelFunc, body io.Closer) *ndjsonTaskSession {
	return &ndjsonTaskSession{
		writer:  writer,
		flusher: flusher,
		cancel:  cancel,
		body:    body,
	}
}

func (s *ndjsonTaskSession) SendTask(task service.TaskEnvelope) error {
	return s.SendTaskContext(context.Background(), task)
}

func (s *ndjsonTaskSession) SendTaskContext(ctx context.Context, task service.TaskEnvelope) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.authorize != nil {
		if err := s.authorize(); err != nil {
			return err
		}
	}
	payload, err := json.Marshal(map[string]any{
		"type": "task",
		"task": map[string]any{
			"task_id":   task.ID,
			"task_type": task.Type,
			"deadline":  task.Deadline.UTC().Format(time.RFC3339),
			"payload":   task.Payload,
		},
	})
	if err != nil {
		return err
	}
	return s.sendPayloadContext(ctx, payload)
}

func (s *ndjsonTaskSession) SendPingContext(ctx context.Context, sentAt time.Time) error {
	payload, err := json.Marshal(map[string]any{
		"type": "ping",
		"ping": map[string]any{"sent_at": sentAt.UTC().Format(time.RFC3339Nano)},
	})
	if err != nil {
		return err
	}
	return s.sendPayloadContext(ctx, payload)
}

func (s *ndjsonTaskSession) sendPayloadContext(ctx context.Context, payload []byte) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	controller := http.NewResponseController(s.writer)
	deadline := time.Now().Add(taskSessionWriteTimeout)
	if contextDeadline, ok := ctx.Deadline(); ok && contextDeadline.Before(deadline) {
		deadline = contextDeadline
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	s.stateMu.Lock()
	if s.closed {
		s.stateMu.Unlock()
		return fmt.Errorf("%w: session closed", service.ErrInvalidArgument)
	}
	_ = controller.SetWriteDeadline(deadline)
	s.activeWrites.Add(1)
	s.stateMu.Unlock()
	defer s.activeWrites.Done()
	defer s.clearWriteDeadline(controller)
	if _, err := s.writer.Write(append(payload, '\n')); err != nil {
		return err
	}
	s.flusher.Flush()
	return nil
}

func (s *ndjsonTaskSession) Close() error {
	return s.CloseContext(context.Background())
}

func (s *ndjsonTaskSession) CloseContext(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	s.stateMu.Lock()
	firstClose := !s.closed
	var cancel context.CancelFunc
	var body io.Closer
	if firstClose {
		s.closed = true
		s.closeDone = make(chan struct{})
		cancel = s.cancel
		body = s.body
		if s.writer != nil {
			_ = http.NewResponseController(s.writer).SetWriteDeadline(time.Now())
		}
	}
	done := s.closeDone
	s.stateMu.Unlock()
	if firstClose {
		if cancel != nil {
			cancel()
		}
		go func() {
			var bodyErr error
			if body != nil {
				bodyErr = body.Close()
			}
			s.activeWrites.Wait()
			s.closeErr = bodyErr
			close(done)
		}()
	}
	select {
	case <-done:
		return s.closeErr
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *ndjsonTaskSession) clearWriteDeadline(controller *http.ResponseController) {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	if !s.closed {
		_ = controller.SetWriteDeadline(time.Time{})
	}
}
