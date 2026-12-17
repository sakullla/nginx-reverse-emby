package http

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
)

type taskStreamAuthAgentService struct{ AgentService }

func (taskStreamAuthAgentService) GetByToken(context.Context, string) (service.AgentSummary, error) {
	return service.AgentSummary{ID: "edge-a"}, nil
}

type blockingTaskSession struct {
	closed  chan struct{}
	release chan struct{}
}

func (*blockingTaskSession) SendTask(service.TaskEnvelope) error { return nil }

func (session *blockingTaskSession) Close() error {
	close(session.closed)
	<-session.release
	return nil
}

type flushSignalWriter struct {
	header  http.Header
	flushed chan struct{}
	once    sync.Once
}

func (writer *flushSignalWriter) Header() http.Header { return writer.header }
func (*flushSignalWriter) Write(payload []byte) (int, error) {
	return len(payload), nil
}
func (*flushSignalWriter) WriteHeader(int) {}
func (writer *flushSignalWriter) Flush() {
	writer.once.Do(func() { close(writer.flushed) })
}

func TestTaskStreamFlushesBeforeReplacingBlockingSession(t *testing.T) {
	tasks := service.NewTaskService(service.TaskServiceConfig{})
	t.Cleanup(func() { _ = tasks.Close() })
	old := &blockingTaskSession{closed: make(chan struct{}), release: make(chan struct{})}
	if err := tasks.RegisterSession(service.TaskSessionRegistration{AgentID: "edge-a", Session: old}); err != nil {
		t.Fatal(err)
	}

	requestReader, requestWriter := io.Pipe()
	defer requestWriter.Close()
	request := httptest.NewRequest(http.MethodPost, "/api/agents/task-stream?session_id=replacement", requestReader)
	request.ProtoMajor = 2
	request.Header.Set("X-Agent-Token", "agent-token")
	response := &flushSignalWriter{header: make(http.Header), flushed: make(chan struct{})}
	done := make(chan struct{})
	go func() {
		Dependencies{AgentService: taskStreamAuthAgentService{}, TaskService: tasks}.handleAgentTaskStream(response, request)
		close(done)
	}()
	if _, err := io.WriteString(requestWriter, "{\"type\":\"hello\"}\n"); err != nil {
		t.Fatal(err)
	}

	select {
	case <-response.flushed:
	case <-time.After(time.Second):
		close(old.release)
		t.Fatal("replacement response was not flushed before the old session close")
	}
	select {
	case <-old.closed:
	case <-time.After(time.Second):
		close(old.release)
		t.Fatal("superseded session close did not start")
	}
	close(old.release)
	if err := requestWriter.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("replacement stream did not stop")
	}
}

func TestTaskSessionCloseAfterHTTP2HandlerReturnDoesNotPanic(t *testing.T) {
	for _, kind := range []string{"ndjson", "sse"} {
		t.Run(kind, func(t *testing.T) {
			var (
				mu            sync.Mutex
				captured      service.TaskSession
				clientGotResp = make(chan struct{})
				handlerDone   = make(chan struct{})
			)
			server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				defer close(handlerDone)
				flusher, ok := w.(http.Flusher)
				if !ok {
					t.Error("expected http.Flusher")
					return
				}
				w.WriteHeader(http.StatusOK)
				flusher.Flush()
				var session service.TaskSession
				if kind == "ndjson" {
					session = newNDJSONTaskSession(w, flusher, func() {}, r.Body)
				} else {
					session = newSSETaskSession(w, flusher, func() {})
				}
				mu.Lock()
				captured = session
				mu.Unlock()
				<-clientGotResp
				if err := session.Close(); err != nil {
					t.Errorf("initial close error = %v", err)
				}
			}))
			server.EnableHTTP2 = true
			server.StartTLS()
			defer server.Close()

			resp, err := server.Client().Post(server.URL, "application/x-ndjson", http.NoBody)
			if err != nil {
				close(clientGotResp)
				t.Fatalf("HTTP/2 request failed: %v", err)
			}
			close(clientGotResp)
			if resp.ProtoMajor != 2 {
				t.Fatalf("expected HTTP/2 response, got HTTP/%d.%d", resp.ProtoMajor, resp.ProtoMinor)
			}
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
			<-handlerDone

			mu.Lock()
			session := captured
			mu.Unlock()
			if session == nil {
				t.Fatal("expected session to be captured")
			}
			if err := session.Close(); err != nil {
				t.Fatalf("second close after HTTP/2 handler return failed: %v", err)
			}
		})
	}
}

type blockingDeadlineWriter struct {
	header        http.Header
	writeStarted  chan struct{}
	releaseWrite  chan struct{}
	mu            sync.Mutex
	deadlineCalls int
}

func (w *blockingDeadlineWriter) Header() http.Header { return w.header }
func (w *blockingDeadlineWriter) WriteHeader(int)     {}
func (w *blockingDeadlineWriter) Flush()              {}
func (w *blockingDeadlineWriter) Write(p []byte) (int, error) {
	close(w.writeStarted)
	<-w.releaseWrite
	return len(p), nil
}
func (w *blockingDeadlineWriter) SetWriteDeadline(time.Time) error {
	w.mu.Lock()
	w.deadlineCalls++
	w.mu.Unlock()
	return nil
}

func TestTaskSessionSecondCloseWaitsForActiveWriteWithoutTouchingWriter(t *testing.T) {
	for _, kind := range []string{"ndjson", "sse"} {
		t.Run(kind, func(t *testing.T) {
			writer := &blockingDeadlineWriter{
				header:       make(http.Header),
				writeStarted: make(chan struct{}),
				releaseWrite: make(chan struct{}),
			}
			var session interface {
				SendTaskContext(context.Context, service.TaskEnvelope) error
				CloseContext(context.Context) error
				Close() error
			}
			if kind == "ndjson" {
				session = newNDJSONTaskSession(writer, writer, func() {}, nil)
			} else {
				session = newSSETaskSession(writer, writer, func() {})
			}

			sendDone := make(chan error, 1)
			go func() {
				sendDone <- session.SendTaskContext(context.Background(), service.TaskEnvelope{
					ID:        "task-1",
					Type:      "ping",
					CreatedAt: time.Now(),
					Deadline:  time.Now().Add(time.Minute),
				})
			}()
			<-writer.writeStarted

			timedOutCtx, cancel := context.WithTimeout(context.Background(), 15*time.Millisecond)
			defer cancel()
			if err := session.CloseContext(timedOutCtx); err != context.DeadlineExceeded {
				t.Fatalf("first CloseContext err = %v, want DeadlineExceeded", err)
			}

			writer.mu.Lock()
			callsAfterFirstClose := writer.deadlineCalls
			writer.mu.Unlock()

			secondCloseDone := make(chan error, 1)
			go func() {
				secondCloseDone <- session.Close()
			}()
			select {
			case err := <-secondCloseDone:
				t.Fatalf("second Close returned before active write finished: %v", err)
			case <-time.After(25 * time.Millisecond):
			}

			writer.mu.Lock()
			callsDuringSecondClose := writer.deadlineCalls
			writer.mu.Unlock()
			if callsDuringSecondClose != callsAfterFirstClose {
				t.Fatalf("second Close touched SetWriteDeadline (%d -> %d)", callsAfterFirstClose, callsDuringSecondClose)
			}

			close(writer.releaseWrite)
			if err := <-secondCloseDone; err != nil {
				t.Fatalf("second Close error = %v", err)
			}
			if err := <-sendDone; err != nil {
				t.Fatalf("send error = %v", err)
			}
		})
	}
}
