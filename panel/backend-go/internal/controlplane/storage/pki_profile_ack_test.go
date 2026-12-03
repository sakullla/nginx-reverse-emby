//go:build !fast && !integration

package storage

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/pkicrypto"
)

func TestPKISecurityAcknowledgementKeepsNewerProfileAndRevision(t *testing.T) {
	t.Parallel()
	store, err := newStorageTestSQLiteStore(t, t.TempDir(), "local", true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.SaveAgent(t.Context(), AgentRow{ID: "edge", Name: "edge"}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	snapshot := PKISecurityAcknowledgement{
		PKIDomainID: "domain", PKIEpoch: 3, SecurityRevision: 11, Full: true,
		CertificateID: "credential", TrustGenerations: []int64{1},
	}
	save := func(ack PKISecurityAcknowledgement) {
		t.Helper()
		encoded, err := json.Marshal(ack)
		if err != nil {
			t.Fatal(err)
		}
		now = now.Add(time.Second)
		if err := store.WithPKITransaction(t.Context(), func(tx *PKITransaction) error {
			return tx.SavePKISecurityAcknowledgement(t.Context(), "edge", string(encoded), now)
		}); err != nil {
			t.Fatal(err)
		}
	}
	save(snapshot)
	updated := snapshot
	updated.FormatVersion = pkicrypto.SnapshotV2
	updated.TrustGenerations = []int64{1, 2}
	save(updated)
	snapshot.SecurityRevision++
	save(snapshot)

	stale := updated
	stale.SecurityRevision--
	save(stale)
	var row AgentRow
	if err := store.db.Where("id = ?", "edge").First(&row).Error; err != nil {
		t.Fatal(err)
	}
	var persisted PKISecurityAcknowledgement
	if err := json.Unmarshal([]byte(row.PKISecurityAckJSON), &persisted); err != nil {
		t.Fatal(err)
	}
	if persisted.FormatVersion != pkicrypto.SnapshotV2 || persisted.SecurityRevision != 11 ||
		len(persisted.TrustGenerations) != 2 {
		t.Fatalf("persisted acknowledgement regressed: %+v", persisted)
	}
}
