//go:build !integration

package service

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func TestScopedSecretLockWaitExpiresDuringRecovery(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		manager := &PluginCapabilityManager{}
		const key = "scoped-secret/busy"
		unlock := manager.lockOperation(key)
		start := time.Now()
		ctx, cancel := context.WithTimeout(t.Context(), dockerSecretSaveTimeout)
		defer cancel()
		if _, err := manager.lockOperationContext(ctx, key); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("lock wait: %v", err)
		}
		if elapsed := time.Since(start); elapsed >= 30*time.Second || manager.operationLocks[key].refs != 1 {
			t.Fatalf("waiter outlived proxy or changed recovery ownership: %v", elapsed)
		}
		unlock()
		if len(manager.operationLocks) != 0 {
			t.Fatal("expired waiter leaked an operation lock")
		}
	})
}

func TestScopedSecretRevokeSharesDeadlineAcrossReconnectAndAck(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tasks := NewTaskService(TaskServiceConfig{})
		defer tasks.Close()
		manager := &PluginCapabilityManager{}
		manager.SetTaskService(tasks)
		original := registerPluginProbe(t, tasks)
		tasks.UnregisterSession("edge", original)
		recipient := storage.PluginScopedSecretDeliveryRow{AgentID: "edge", PluginID: "docker-app", GenerationID: "generation", FenceID: "fence"}
		start := time.Now()
		ctx, cancel := context.WithTimeout(t.Context(), dockerSecretSaveTimeout)
		defer cancel()
		done := make(chan error, 1)
		go func() { done <- manager.revokeScopedSecretDelivery(ctx, recipient) }()
		time.Sleep(14 * time.Second)
		stream := registerPluginProbe(t, tasks)
		if task := stream.request(t); task.Type != TaskTypePluginGenerationRevoke {
			t.Fatalf("unexpected task: %s", task.Type)
		}
		if err := <-done; !errors.Is(err, errPluginHostUnavailable) || time.Since(start) != dockerSecretSaveTimeout {
			t.Fatalf("missing ACK did not respect shared timeout: %v", err)
		}
		if len(stream.sent) != 0 {
			t.Fatal("unconfirmed task was dispatched twice")
		}
	})
}
