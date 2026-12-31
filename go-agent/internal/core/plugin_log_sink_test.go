//go:build !integration

package core

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	pluginprocess "github.com/sakullla/nginx-reverse-emby/go-agent/internal/plugins/process"
)

func TestPluginRuntimeLogSinkSaturationBackpressuresUntilExactACK(t *testing.T) {
	store := NewInMemory()
	sink := NewPluginRuntimeLogSink(store)
	for index := 1; index <= model.MaxPendingPluginLogReports; index++ {
		if err := sink.CaptureRuntimeLogEvent(t.Context(), pluginLogSinkTestEvent(index, fmt.Sprintf("event-%d", index))); err != nil {
			t.Fatalf("capture %d: %v", index, err)
		}
	}
	pending, err := store.PendingPluginLogReports()
	if err != nil {
		t.Fatal(err)
	}
	captureDone := make(chan error, 1)
	captureStarted := make(chan struct{})
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	go func() {
		close(captureStarted)
		captureDone <- sink.CaptureRuntimeLogEvent(ctx, pluginLogSinkTestEvent(model.MaxPendingPluginLogReports+1, "must not drop"))
	}()
	<-captureStarted
	select {
	case err := <-captureDone:
		t.Fatalf("saturated capture did not backpressure: %v", err)
	case <-time.After(20 * time.Millisecond):
	}
	if err := store.AcknowledgePluginLogReports(pending[:1]); err != nil {
		t.Fatal(err)
	}
	if err := <-captureDone; err != nil {
		t.Fatal(err)
	}
	pending, err = store.PendingPluginLogReports()
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != model.MaxPendingPluginLogReports || pending[0].Entries[0].Message != "event-2" || pending[len(pending)-1].Entries[0].Message != "must not drop" || pending[len(pending)-1].Sequence != model.MaxPendingPluginLogReports+1 {
		t.Fatalf("saturation changed pending outbox: count=%d first=%+v last=%+v", len(pending), pending[0], pending[len(pending)-1])
	}
}

func pluginLogSinkTestEvent(index int, message string) pluginprocess.RuntimeLogEvent {
	return pluginprocess.RuntimeLogEvent{
		CaptureID: fmt.Sprintf("%064x", index),
		Identity: pluginprocess.RuntimeLogIdentity{
			Revision: 7, ProviderGenerationID: "generation-7", InstanceID: "instance-7", PluginID: "example.rpc", AgentID: "edge-7",
			PackageDigest: strings.Repeat("a", 64), ArtifactDigest: strings.Repeat("b", 64),
		},
		Entry: pluginprocess.RuntimeLogEntry{Level: "info", Message: message},
	}
}
