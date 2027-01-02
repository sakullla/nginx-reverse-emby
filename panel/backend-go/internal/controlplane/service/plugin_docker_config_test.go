package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/pluginhost"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	sdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

type dockerConfigStore struct {
	PluginCapabilityManagerStore
	row    storage.PluginInstanceRow
	writes int
}

func (s *dockerConfigStore) GetPluginInstance(context.Context, string) (storage.PluginInstanceRow, bool, error) {
	return s.row, true, nil
}

func (s *dockerConfigStore) PutPluginInstanceConfigJSON(context.Context, string, json.RawMessage) error {
	s.writes++
	return nil
}

func TestDockerConfigRequiresAgentPublication(t *testing.T) {
	store := &dockerConfigStore{row: storage.PluginInstanceRow{
		ID: "docker-app-default", PluginID: "docker-app", TargetJSON: `["node-b","node-a"]`, DesiredEnabled: true,
		IncarnationID: "inc", ResourceGroupID: "group", ConfigVersion: 7,
	}}
	manager := &PluginCapabilityManager{store: store}
	candidate := pluginhost.Candidate{InstanceID: store.row.ID, Identity: pluginhost.Identity{PluginID: store.row.PluginID},
		IncarnationID: "inc", ResourceGroupID: "group"}
	input := sdk.InstanceConfigRequest{Config: json.RawMessage(`{"apps":[],"backup":{"s3_repositories":[]}}`)}
	payload, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	call := sdk.HostRuntimeCall{Operation: sdk.HostRuntimeInstanceConfig, OperationID: "save", Payload: payload}
	out, err := manager.pluginHostInstanceConfig(t.Context(), candidate, call)
	if err == nil || out.Stored || store.writes != 0 {
		t.Fatalf("save without revision publisher reported stored=%t, direct writes=%d, err=%v", out.Stored, store.writes, err)
	}
	store.row.TargetJSON = "[]"
	out, err = manager.pluginHostInstanceConfig(t.Context(), candidate, call)
	if err != nil || !out.Stored || store.writes != 1 {
		t.Fatalf("targetless save: stored=%t, writes=%d, err=%v", out.Stored, store.writes, err)
	}
}
