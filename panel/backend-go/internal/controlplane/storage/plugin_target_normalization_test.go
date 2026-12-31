//go:build !fast

package storage

import "time"

func pluginTargetNormalizationInstance(id, pluginID string, now time.Time) PluginInstanceRow {
	return PluginInstanceRow{ID: id, PluginID: pluginID, ResourceGroupID: "default", TargetJSON: `["edge-a"]`, PolicyChainsJSON: `[]`, SecretHandlesJSON: `[]`, BindingsJSON: `[]`, ConfigJSON: `{}`, ConfigVersion: 1, PendingConfigJSON: "", PendingTargetJSON: "", PendingPolicyChainsJSON: `[]`, PendingBindingsJSON: `[]`, PendingSecretHandlesJSON: `[]`, RollbackConfigJSON: "", RollbackPolicyChainsJSON: `[]`, RollbackBindingsJSON: `[]`, RollbackSecretHandlesJSON: `[]`, DesiredEnabled: true, CurrentState: "active", StatusSummaryJSON: `{}`, StateVersion: 2, UpdatedAt: now}
}

func pluginTargetNormalizationOperation(id, pluginID, instanceID, status string, now time.Time) PluginOperationRow {
	return PluginOperationRow{ID: id, PluginID: pluginID, InstanceID: instanceID, ResourceGroupID: "default", Kind: "configure", Status: status, AgentResultsJSON: `{}`, ActorID: "admin", CreatedAt: now}
}
