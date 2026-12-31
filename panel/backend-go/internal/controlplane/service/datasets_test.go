//go:build !fast && !integration

package service

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/datasets"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/pluginhost"
	sdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

func datasetServiceCIDR(name string) []byte {
	data, _ := json.Marshal(datasets.CIDRDocument{Schema: datasets.CIDRSchema, Classifications: []datasets.CIDRClassification{{Name: name, Kind: sdk.DatasetClassificationRegion, DisplayName: "省份", CIDRs: []string{"192.0.2.0/24"}}}})
	return data
}

func datasetServiceDigest(data []byte) string {
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func datasetHostRuntimeClient(t *testing.T, manager *PluginCapabilityManager, candidate *pluginhost.Candidate) *sdk.HostRuntimeClient {
	t.Helper()
	directory, err := os.MkdirTemp("", "ds-host-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(directory) })
	socket := filepath.Join(directory, "dataset.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal("actual private HostRuntime endpoint unavailable", err)
	}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != sdk.PluginHostCallPath || r.Header.Get(sdk.HeaderPluginHostCredential) != "dataset-test-credential" {
			http.Error(w, "denied", http.StatusForbidden)
			return
		}
		var call sdk.HostRuntimeCall
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if decoder.Decode(&call) != nil || call.Validate() != nil {
			http.Error(w, "invalid", http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(manager.DispatchPluginHostResource(r.Context(), *candidate, call))
	})}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	cookie := filepath.Join(directory, "cookie")
	if err := os.WriteFile(cookie, []byte("dataset-test-credential"), 0o600); err != nil {
		t.Fatal(err)
	}
	client, err := sdk.NewHostRuntimeClient("unix:"+socket, cookie)
	if err != nil {
		t.Fatal(err)
	}
	return client
}
