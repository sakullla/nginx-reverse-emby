//go:build !integration

package control

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
)

func TestHealthHeartbeatBatchesRespectBodyLimitAndStorageAck(t *testing.T) {
	const targets = 2304
	now := time.Now().UTC()
	report := &model.AgentBusinessMetricsReport{AgentID: "edge"}
	for backend := range targets {
		for n := range 16 {
			at := now.Add(time.Duration(n-15) * time.Second)
			s := model.HealthObservation{ServiceID: 1, Revision: 4, Backend: backend, Protocol: "tcp", CheckedAt: at, LastSuccess: at, State: "healthy"}
			if n == 2 {
				s.State, s.Reason, s.LastFailure, s.ChangedAt = "unhealthy", "timeout", at, at
			}
			report.Health = append(report.Health, s)
		}
	}
	first := map[int]int{}
	received := map[int]int{}
	attempt := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ContentLength > 8<<20 {
			t.Errorf("heartbeat exceeds server limit: %d bytes", r.ContentLength)
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			return
		}
		var body struct {
			Report   model.AgentBusinessMetricsReport `json:"business_metrics"`
			Revision int                              `json:"current_revision"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Revision != 4 {
			t.Errorf("lost normal heartbeat: %v", err)
		}
		batch := map[int]int{}
		for _, s := range body.Report.Health {
			batch[s.Backend]++
			if batch[s.Backend] == 3 && s.State != "unhealthy" {
				t.Errorf("transition lost for backend %d", s.Backend)
			}
		}
		for id, count := range batch {
			if count != 16 {
				t.Errorf("split target %d, got %d samples", id, count)
			}
			if attempt == 0 {
				first[id] = count
			} else {
				if attempt == 1 && first[id] != count {
					t.Errorf("skipped unacknowledged target %d", id)
				}
				received[id] += count
			}
		}
		if attempt == 0 && len(batch) == 0 {
			t.Error("empty initial batch")
		}
		if attempt == 1 && len(batch) != len(first) {
			t.Error("incomplete retry")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"sync": map[string]any{"health_ack": attempt > 0}})
		attempt++
	}))
	client := NewSyncClient(SyncClientConfig{MasterURL: server.URL, AgentID: "edge"}, server.Client())
	for range 5 {
		if _, err := client.Sync(t.Context(), SyncRequest{CurrentRevision: 4, BusinessMetrics: report, LastApplyMessage: strings.Repeat("x", 1<<20)}); err != nil {
			server.Close()
			t.Fatal(err)
		}
	}
	server.Close()
	if len(received) != targets || len(report.Health) != targets*16 {
		t.Fatalf("received %d targets, original samples %d", len(received), len(report.Health))
	}
	for id, count := range received {
		if count != 16 {
			t.Fatalf("repeated acknowledged target %d (%d)", id, count)
		}
	}
}

func TestPullRevisionVerifiesAndProjectsV2ServiceSnapshot(t *testing.T) {
	snapshotJSON := []byte(`{"desired_version":"1.2.3","desired_revision":7,"agent_config":{},"relay_listeners":[],"egress_profiles":[],"certificates":[],"certificate_policies":[],"plugin_generations":[],"plugin_dependencies":[],"plugin_policies":[],"schema_version":2,"services":[{"id":5,"kind":"http","agent_id":"edge-1","enabled":true,"http":{"frontend_url":"http://media.example.com","backends":[{"url":"http://10.0.0.2"}]}},{"id":6,"kind":"l4","agent_id":"edge-1","enabled":true,"l4":{"protocol":"tcp","listen_host":"0.0.0.0","listen_port":2222,"backends":[{"host":"10.0.0.3","port":22}]}}]}`)
	digest := fmt.Sprintf("%x", sha256.Sum256(snapshotJSON))
	deadline := time.Now().Add(time.Minute).UTC().Truncate(time.Second)
	serve := func(leaseDigest string) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"revision":{"has_update":true,"desired_revision":7,"lease":{"agent_id":"edge-1","revision":7,"retry_cycle":0,"attempt":1,"lease_id":"lease-7","snapshot_digest":"%s","desired_version":"1.2.3","apply_timeout_seconds":30,"drain_timeout_seconds":15,"deadline_at":"%s"},"snapshot":%s}}`, leaseDigest, deadline.Format(time.RFC3339), snapshotJSON)
		}))
	}

	server := serve(digest)
	defer server.Close()
	client := NewSyncClient(SyncClientConfig{MasterURL: server.URL, AgentToken: "agent-secret", AgentID: "edge-1"}, server.Client())
	pull, err := client.PullRevision(t.Context())
	if err != nil {
		t.Fatalf("PullRevision(v2) error = %v", err)
	}
	if pull.Snapshot == nil || pull.VerifiedSnapshotDigest != digest || pull.Snapshot.SchemaVersion != model.SnapshotSchemaVersionServices {
		t.Fatalf("PullRevision(v2) = %+v", pull)
	}
	if len(pull.Snapshot.Rules) != 1 || pull.Snapshot.Rules[0].ID != 5 || len(pull.Snapshot.L4Rules) != 1 || pull.Snapshot.L4Rules[0].ListenPort != 2222 {
		t.Fatalf("v2 projection rules=%+v l4=%+v", pull.Snapshot.Rules, pull.Snapshot.L4Rules)
	}

	// The digest covers the v2 wire bytes exactly.
	tampered := serve(strings.Repeat("0", 64))
	defer tampered.Close()
	client = NewSyncClient(SyncClientConfig{MasterURL: tampered.URL, AgentToken: "agent-secret", AgentID: "edge-1"}, tampered.Client())
	if _, err := client.PullRevision(t.Context()); err == nil || !strings.Contains(err.Error(), "digest") {
		t.Fatalf("PullRevision(digest mismatch) error = %v", err)
	}
}
