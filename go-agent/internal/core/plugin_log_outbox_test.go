//go:build !integration

package core

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
)

func TestFilesystemPluginLogOutboxCheckpointCommitUncertaintyRestartsExactly(t *testing.T) {
	directory := t.TempDir()
	store, err := NewFilesystem(directory)
	if err != nil {
		t.Fatal(err)
	}
	batchID := pluginLogTestBatchID(1)
	assigned, err := store.EnqueuePluginLogReports(batchID, []model.PluginRuntimeLogReport{pluginLogTestDraft("pending")})
	if err != nil {
		t.Fatal(err)
	}
	store.mu.Lock()
	state, err := store.loadPluginLogOutboxLocked()
	if err != nil {
		store.mu.Unlock()
		t.Fatal(err)
	}
	state.records = maxPluginLogOutboxJournalRecords + 1
	store.syncDirectory = func(string) error { return errors.New("injected checkpoint directory sync failure") }
	err = store.maybeCompactPluginLogOutboxLocked(&state)
	store.mu.Unlock()
	if !isFilesystemCommitUncertain(err) {
		t.Fatalf("checkpoint error = %v", err)
	}
	restarted, err := NewFilesystem(directory)
	if err != nil {
		t.Fatal(err)
	}
	pending, err := restarted.PendingPluginLogReports()
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 1 || pending[0].Sequence != assigned[0].Sequence {
		t.Fatalf("checkpoint restart pending = %+v", pending)
	}
	retried, err := restarted.EnqueuePluginLogReports(batchID, []model.PluginRuntimeLogReport{pluginLogTestDraft("pending")})
	if err != nil || len(retried) != 1 || retried[0].Sequence != 1 {
		t.Fatalf("checkpoint retry = %+v, %v", retried, err)
	}
}

func pluginLogTestDraft(message string) model.PluginRuntimeLogReport {
	return model.PluginRuntimeLogReport{
		Revision: 7, GenerationID: "generation-7", InstanceID: "instance-7", PluginID: "example.rpc", AgentID: "edge-7",
		PackageDigest: strings.Repeat("a", 64), ArtifactDigest: strings.Repeat("b", 64),
		Entries: []model.PluginRuntimeLogEntry{{Level: "info", Message: message}},
	}
}

func pluginLogTestBatchID(value int) string { return fmt.Sprintf("%064x", value) }
