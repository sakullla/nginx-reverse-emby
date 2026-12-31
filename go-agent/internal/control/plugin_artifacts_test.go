//go:build !integration

package control

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
)

func pluginArtifactSnapshot(artifactID, digest string, size int64) model.Snapshot {
	return model.Snapshot{Revision: 1, Rules: []model.HTTPRule{{ID: 1, Enabled: true, PolicyRef: &model.PolicyRef{ID: "shared"}}}, PluginGenerations: []model.PluginGeneration{}, PluginDependencies: []model.PluginDependencyEdge{}, PluginPolicies: []model.PluginPolicy{{ID: "shared", Stages: []model.PolicyStage{{
		InstanceID: "instance-1", PackageDigest: strings.Repeat("a", 64), ArtifactDigest: digest,
		ArtifactSource: model.PolicyArtifactSource{
			ArtifactID: artifactID, PackageIdentity: strings.Repeat("b", 64), PackageDigest: strings.Repeat("a", 64),
			RelativePath: "artifacts/policy.wasm", SHA256: digest, SizeBytes: size,
		},
	}}}}}
}

func TestPullRevisionRefreshesExpiredLeaseFromCacheAfterBackgroundStaging(t *testing.T) {
	payload := []byte("slow-plugin-artifact-expired-lease")
	digest := fmt.Sprintf("%x", sha256.Sum256(payload))
	snapshot := pluginArtifactSnapshot("artifact-expired", digest, int64(len(payload)))
	snapshot.L4Rules = []model.L4Rule{}
	snapshot.RelayListeners = []model.RelayListener{}
	snapshot.EgressProfiles = []model.EgressProfile{}
	snapshot.Certificates = []model.ManagedCertificateBundle{}
	snapshot.CertificatePolicies = []model.ManagedCertificatePolicy{}
	snapshot.DesiredVersion = "1.7.9"
	rawSnapshot, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	snapshotDigest := fmt.Sprintf("%x", sha256.Sum256(rawSnapshot))

	started := make(chan struct{})
	release := make(chan struct{})
	var pullRequests atomic.Int32
	var artifactRequests atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/agent-revisions/pull":
			call := pullRequests.Add(1)
			leaseTTL := 2 * time.Second // First lease has < pluginArtifactLeaseMargin left.
			leaseID := "lease-first"
			if call > 1 {
				leaseTTL = time.Minute
				leaseID = "lease-fresh"
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"revision": map[string]any{
					"has_update":       true,
					"desired_revision": snapshot.Revision,
					"lease": model.RevisionLease{
						AgentID:             "edge-1",
						Revision:            snapshot.Revision,
						Attempt:             int(call),
						LeaseID:             leaseID,
						SnapshotDigest:      snapshotDigest,
						DesiredVersion:      snapshot.DesiredVersion,
						ApplyTimeoutSeconds: 60,
						DrainTimeoutSeconds: 600,
						DeadlineAt:          time.Now().UTC().Add(leaseTTL),
					},
					"snapshot": json.RawMessage(rawSnapshot),
				},
			})
		case "/api/agent-plugin-artifacts/artifact-expired":
			if artifactRequests.Add(1) == 1 {
				close(started)
				<-release
			}
			w.Header().Set("Content-Type", "application/wasm")
			w.Header().Set("Content-Length", fmt.Sprint(len(payload)))
			_, _ = w.Write(payload)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	client := NewSyncClient(SyncClientConfig{
		MasterURL:          server.URL,
		AgentToken:         "agent-secret",
		AgentID:            "edge-1",
		PluginCacheDir:     t.TempDir(),
		ArtifactInlineWait: 20 * time.Millisecond,
	}, server.Client())
	t.Cleanup(client.CancelArtifactStage)

	if _, err := client.PullRevision(t.Context()); !errors.Is(err, ErrPluginArtifactStaging) {
		t.Fatalf("first PullRevision() error = %v, want ErrPluginArtifactStaging", err)
	}
	<-started
	close(release)

	var ready model.RevisionPull
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		pull, pullErr := client.PullRevision(t.Context())
		if errors.Is(pullErr, ErrPluginArtifactStaging) {
			time.Sleep(10 * time.Millisecond)
			continue
		}
		if pullErr != nil {
			t.Fatalf("refreshed PullRevision() error = %v", pullErr)
		}
		ready = pull
		break
	}
	if ready.Lease == nil || ready.Lease.LeaseID != "lease-fresh" {
		t.Fatalf("expected fresh lease after near-expired background stage, got %+v", ready.Lease)
	}
	if got := pullRequests.Load(); got != 2 {
		t.Fatalf("pull requests = %d, want 2 (initial + refreshed lease)", got)
	}
	if got := artifactRequests.Load(); got != 1 {
		t.Fatalf("artifact requests = %d, want 1 (reused immutable cache on refreshed lease)", got)
	}
}
