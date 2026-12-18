//go:build linux

package service

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/pluginhost"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

type batchTestProcess struct {
	pid  int
	done chan struct{}
	once sync.Once
}

func (p *batchTestProcess) PID() int               { return p.pid }
func (p *batchTestProcess) Wait() error            { <-p.done; return nil }
func (p *batchTestProcess) Signal(os.Signal) error { p.once.Do(func() { close(p.done) }); return nil }
func (p *batchTestProcess) Kill() error            { p.once.Do(func() { close(p.done) }); return nil }

type batchTestLauncher struct {
	starts atomic.Int32
}

func (l *batchTestLauncher) Start(_ context.Context, _ string, _ []string, _ []string, _ io.Writer, _ pluginhost.Candidate) (pluginhost.Process, error) {
	n := l.starts.Add(1)
	return &batchTestProcess{pid: 20000 + int(n), done: make(chan struct{})}, nil
}

type batchTestRPCClient struct{}

func (*batchTestRPCClient) Handshake(_ context.Context, req pluginsdk.RPCHandshakeRequest) (pluginsdk.RPCHandshakeResponse, error) {
	return pluginsdk.RPCHandshakeResponse{
		ABI:          pluginsdk.RPCABIV1,
		Features:     req.RequiredFeatures,
		Capabilities: req.GrantedScopes,
	}, nil
}

func (*batchTestRPCClient) Prepare(_ context.Context, _ pluginsdk.LifecycleRequest) (pluginsdk.LifecycleResponse, error) {
	return pluginsdk.LifecycleResponse{Success: &pluginsdk.LifecycleSuccess{Ready: true}}, nil
}

func (*batchTestRPCClient) Activate(_ context.Context, _ pluginsdk.LifecycleRequest) (pluginsdk.LifecycleResponse, error) {
	return pluginsdk.LifecycleResponse{Success: &pluginsdk.LifecycleSuccess{Ready: true}}, nil
}

func (*batchTestRPCClient) Stop(_ context.Context, _ pluginsdk.LifecycleRequest) (pluginsdk.LifecycleResponse, error) {
	return pluginsdk.LifecycleResponse{Success: &pluginsdk.LifecycleSuccess{Ready: true}}, nil
}

type batchTestDialer struct {
	delay time.Duration
}

func (d *batchTestDialer) Dial(ctx context.Context, _ pluginhost.Endpoint, _ time.Duration) (pluginhost.RPCClient, io.Closer, error) {
	if d.delay > 0 {
		select {
		case <-time.After(d.delay):
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		}
	}
	return &batchTestRPCClient{}, io.NopCloser(strings.NewReader("")), nil
}

func TestPluginRuntimeHostActivateBatchConcurrentSameGeneration(t *testing.T) {
	root := t.TempDir()
	store, err := storage.NewSQLiteStore(filepath.Join(root, "panel.db"), "local")
	if err != nil {
		t.Fatalf("NewSQLiteStore: %v", err)
	}
	defer store.Close()

	candidate := newBatchTestCandidate(t, root, "policy-default", "gen-644", 644)
	launcher := &batchTestLauncher{}
	dialer := &batchTestDialer{delay: 40 * time.Millisecond}
	processHost, err := pluginhost.New(filepath.Join(root, "runtime"), launcher, dialer, nil)
	if err != nil {
		t.Fatalf("pluginhost.New: %v", err)
	}
	runtimeHost, err := NewPluginRuntimeHost(processHost, store)
	if err != nil {
		t.Fatalf("NewPluginRuntimeHost: %v", err)
	}
	defer runtimeHost.Close(context.Background())

	const callers = 4
	start := make(chan struct{})
	results := make([]*pluginhost.Instance, callers)
	errs := make([]error, callers)
	var wg sync.WaitGroup
	for index := 0; index < callers; index++ {
		index := index
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			instances, activateErr := runtimeHost.ActivateBatch(t.Context(), []pluginhost.Candidate{candidate})
			errs[index] = activateErr
			if len(instances) == 1 {
				results[index] = instances[0]
			}
		}()
	}
	close(start)
	wg.Wait()

	for index := 0; index < callers; index++ {
		if errs[index] != nil {
			t.Fatalf("caller %d ActivateBatch failed: %v", index, errs[index])
		}
		if results[index] == nil || results[index] != results[0] {
			t.Fatalf("caller %d got unexpected instance %v, want %v", index, results[index], results[0])
		}
	}
	if starts := launcher.starts.Load(); starts != 1 {
		t.Fatalf("launcher starts = %d, want 1", starts)
	}
	row, found, err := store.GetPluginRuntime(t.Context(), candidate.InstanceID)
	if err != nil || !found {
		t.Fatalf("GetPluginRuntime: found=%v err=%v", found, err)
	}
	if row.ActiveGeneration != candidate.Identity.Generation || row.CandidateGeneration != "" || row.State != "healthy" || row.CandidateLastError != "" {
		t.Fatalf("unexpected durable runtime row: %+v", row)
	}
}
