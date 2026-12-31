//go:build !integration

package service

import (
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func testHTTPWAFRuleRow(id int, agentID, policyRefJSON string) storage.HTTPRuleRow {
	return storage.HTTPRuleRow{
		ID: id, AgentID: agentID, FrontendURL: "http://app.example",
		BackendsJSON: `[{"url":"http://127.0.0.1:8080"}]`, LoadBalancingJSON: `{"strategy":"adaptive"}`,
		Enabled: true, TagsJSON: "[]", RelayChainJSON: "[]", RelayLayersJSON: "[]",
		CustomHeadersJSON: "[]", TrustedProxyRangesJSON: "[]", PolicyRefJSON: policyRefJSON, Revision: 1,
	}
}

func mustInstalledPlugin(t *testing.T, store *storage.GormStore, pluginID string) storage.InstalledPluginRow {
	t.Helper()
	installed, found, err := store.GetInstalledPlugin(t.Context(), pluginID)
	if err != nil || !found {
		t.Fatalf("GetInstalledPlugin(%s) found=%v err=%v", pluginID, found, err)
	}
	return installed
}
