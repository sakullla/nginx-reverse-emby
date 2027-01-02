//go:build !fast && !integration

package service

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/pluginhost"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/secrets"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

func scopedSecretFixture(t *testing.T, roots ...string) (*PluginCapabilityManager, *storage.GormStore, pluginhost.Candidate, pluginsdk.ScopedSecretRequest) {
	t.Helper()
	root := t.TempDir()
	if len(roots) != 0 {
		root = roots[0]
	}
	store, err := newServiceSQLiteStore(t, root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	vault, err := secrets.NewVault(store, secrets.Keyring{CurrentKeyID: "test", Keys: map[string][]byte{"test": []byte("0123456789abcdef0123456789abcdef")}})
	if err != nil {
		t.Fatal(err)
	}
	candidate := pluginhost.Candidate{InstanceID: "instance-a", ResourceGroupID: "default", Identity: pluginhost.Identity{PluginID: "plugin-a", Generation: "generation-a"},
		Grants:         []string{pluginsdk.PermissionScopedSecretRead, pluginsdk.PermissionScopedSecretWrite},
		GrantSelectors: map[string][]string{pluginsdk.PermissionScopedSecretRead: {"secret-scope:outbound-auth"}, pluginsdk.PermissionScopedSecretWrite: {"outbound-auth"}}}
	material, err := pluginsdk.NewManagedSecretMaterial([]byte("sensitive-test-material"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(material.Close)
	request := pluginsdk.ScopedSecretRequest{Action: pluginsdk.ScopedSecretCreate,
		Binding:   pluginsdk.ManagedBinding{InstanceID: candidate.InstanceID, Generation: candidate.Identity.Generation, EntryID: candidate.InstanceID},
		Reference: pluginsdk.ScopedSecretReference{InstanceID: candidate.InstanceID, ID: "upstream-a", Scope: "outbound-auth"}, Material: material}
	return &PluginCapabilityManager{store: store, secretVault: vault}, store, candidate, request
}

type scopedSecretTaskSession struct {
	agentID string
	tasks   *TaskService
	check   func(TaskEnvelope)
	badACK  bool
}

func (session *scopedSecretTaskSession) Close() error { return nil }

func (session *scopedSecretTaskSession) SendTask(envelope TaskEnvelope) error {
	session.check(envelope)
	fence := envelope.Payload["fence_id"]
	if session.badACK {
		fence = "wrong-fence"
	}
	return session.tasks.ApplyUpdate(context.Background(), TaskUpdateInput{AgentID: session.agentID, TaskID: envelope.ID, State: "completed",
		Result: map[string]any{"generation_id": envelope.Payload["generation_id"], "fence_id": fence, "revoked": true}})
}

func TestScopedSecretRevocationSchedulesSuccessorAfterRetirement(t *testing.T) {
	manager, store, candidate, request := scopedSecretFixture(t)
	created, failure := callScopedSecret(t, manager, candidate, request)
	if failure != nil {
		t.Fatal(failure)
	}
	read := request
	read.Action, read.Reference, read.Material = pluginsdk.ScopedSecretRead, created.Reference, nil
	if err := store.SecurityTransaction(t.Context(), func(tx *storage.GormStore) error {
		vault, _ := manager.secretVault.WithStore(tx)
		response, err := executePluginScopedSecret(t.Context(), tx, vault, candidate, read, scopedSecretRecipient{AgentID: "agent-a", ProviderGenerationID: strings.Repeat("a", 64), Revision: 7})
		response.Material.Close()
		return err
	}); err != nil {
		t.Fatal(err)
	}
	tasks := NewTaskService(TaskServiceConfig{TaskTTL: time.Second})
	t.Cleanup(func() { _ = tasks.Close() })
	manager.SetTaskService(tasks)
	session := &scopedSecretTaskSession{tasks: tasks, agentID: "agent-a", check: func(TaskEnvelope) {}}
	if err := tasks.RegisterSession(TaskSessionRegistration{AgentID: "agent-a", SessionID: "session-a", Session: session}); err != nil {
		t.Fatal(err)
	}
	scheduled := make(chan string, 1)
	manager.successorDelay = 20 * time.Millisecond
	manager.successorOverride = func(_ context.Context, instanceID string) error {
		scheduled <- instanceID
		return nil
	}
	request.Action, request.Reference, request.Material = pluginsdk.ScopedSecretRevoke, created.Reference, nil
	revoked, failure := callScopedSecret(t, manager, candidate, request)
	if failure != nil || !revoked.Revoked {
		t.Fatalf("revocation did not finish: %v", failure)
	}
	select {
	case instanceID := <-scheduled:
		if instanceID != candidate.InstanceID {
			t.Fatalf("successor instance = %s", instanceID)
		}
	case <-time.After(time.Second):
		t.Fatal("retired secret did not schedule a successor generation")
	}
}

func TestScopedSecretRotationProgressAcrossAgents(t *testing.T) {
	manager, store, candidate, request := scopedSecretFixture(t)
	candidate.Identity.PluginID = "docker-app"
	created, failure := callScopedSecret(t, manager, candidate, request)
	if failure != nil {
		t.Fatal(failure)
	}
	name := pluginScopedSecretName(candidate, created.Reference)
	tasks := NewTaskService(TaskServiceConfig{TaskTTL: 5 * time.Second})
	t.Cleanup(func() { _ = tasks.Close() })
	manager.SetTaskService(tasks)

	// No first delivery can finish until all five agents have work.
	agents := []string{"agent-a", "agent-b", "agent-c", "agent-d", "agent-e"}
	ready := make(chan struct{})
	var started atomic.Int32
	var sends atomic.Int32
	var badACK atomic.Bool
	badACK.Store(true)
	for _, id := range agents {
		for generation := range 3 {
			key := fmt.Sprintf("%s-%d", id, generation)
			if err := store.RecordScopedSecretDelivery(t.Context(), storage.PluginScopedSecretDeliveryRow{
				ID: key, AgentID: id, SecretName: name, Version: created.Reference.Version,
				InstanceID: candidate.InstanceID, PluginID: candidate.Identity.PluginID,
				GenerationID: key, ProviderGenerationID: strings.Repeat("a", 64), Revision: int64(generation + 1),
			}); err != nil {
				t.Fatal(err)
			}
		}
		var first sync.Once
		session := &scopedSecretTaskSession{tasks: tasks, agentID: id}
		session.check = func(envelope TaskEnvelope) {
			sends.Add(1)
			first.Do(func() {
				if started.Add(1) == int32(len(agents)) {
					close(ready)
				}
				select {
				case <-ready:
				case <-time.After(2 * time.Second):
					t.Error("revocation on one agent blocked the others")
				}
			})
			session.badACK = badACK.Load() && envelope.Payload["generation_id"] == "agent-a-2"
		}
		if err := tasks.RegisterSession(TaskSessionRegistration{AgentID: id, SessionID: id, Session: session}); err != nil {
			t.Fatal(err)
		}
	}
	rotate := request
	rotate.Action, rotate.Reference = pluginsdk.ScopedSecretRotate, created.Reference
	material, err := pluginsdk.NewManagedSecretMaterial([]byte("new-test-value"))
	if err != nil {
		t.Fatal(err)
	}
	defer material.Close()
	rotate.Material = material
	if _, failure := callScopedSecret(t, manager, candidate, rotate); failure == nil || !failure.Retryable {
		t.Fatalf("bad acknowledgement must leave rotation pending: %v", failure)
	}
	pending, err := store.PendingScopedSecretDeliveries(t.Context(), name, created.Reference.Version)
	if err != nil || len(pending) != 1 || pending[0].ID != "agent-a-2" || sends.Load() != 15 {
		t.Fatalf("pending deliveries = %d, sends = %d, err = %v", len(pending), sends.Load(), err)
	}
	read := rotate
	read.Action, read.Material = pluginsdk.ScopedSecretRead, nil
	if _, failure := callScopedSecret(t, manager, candidate, read); failure == nil {
		t.Fatal("old credential readable while rotation pending")
	}
	badACK.Store(false)
	rotated, failure := callScopedSecret(t, manager, candidate, rotate)
	if failure != nil || rotated.Reference.Version == created.Reference.Version || sends.Load() != 16 {
		t.Fatalf("retry should revoke only one remaining delivery: sends = %d, failure = %v", sends.Load(), failure)
	}
	replayed, failure := callScopedSecret(t, manager, candidate, rotate)
	if failure != nil || replayed.Reference != rotated.Reference || sends.Load() != 16 {
		t.Fatal("replay repeated a completed rotation")
	}
}

func callScopedSecret(t *testing.T, manager *PluginCapabilityManager, candidate pluginhost.Candidate, request pluginsdk.ScopedSecretRequest) (pluginsdk.ScopedSecretResponse, *pluginsdk.RuntimeError) {
	t.Helper()
	return callScopedSecretContext(t, t.Context(), manager, candidate, request)
}

func callScopedSecretContext(t *testing.T, ctx context.Context, manager *PluginCapabilityManager, candidate pluginhost.Candidate, request pluginsdk.ScopedSecretRequest) (pluginsdk.ScopedSecretResponse, *pluginsdk.RuntimeError) {
	t.Helper()
	wire, err := pluginsdk.EncodeScopedSecretRequest(request)
	if err != nil {
		t.Fatal(err)
	}
	defer clear(wire)
	response := manager.DispatchPluginHostResource(ctx, candidate, pluginsdk.HostRuntimeCall{Operation: pluginsdk.HostRuntimeScopedSecret, Payload: wire})
	defer clear(response.Payload)
	if response.Error != nil {
		return pluginsdk.ScopedSecretResponse{}, response.Error
	}
	decoded, err := pluginsdk.DecodeScopedSecretResponse(request, response.Payload)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(decoded.Material.Close)
	return decoded, nil
}
