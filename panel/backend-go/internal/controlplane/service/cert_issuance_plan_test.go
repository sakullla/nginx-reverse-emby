package service

import (
	"context"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

type issuancePlanStore struct {
	storage.Store
	row storage.ManagedCertificateRow
}

func (s issuancePlanStore) ListManagedCertificates(context.Context) ([]storage.ManagedCertificateRow, error) {
	return []storage.ManagedCertificateRow{s.row}, nil
}

func TestCertificateIssuanceRejectsReassignedTargetInTransaction(t *testing.T) {
	row := storage.ManagedCertificateRow{ID: 7, Domain: "example.com", Enabled: true, IssuerMode: "local_http01", TargetAgentIDs: `["a"]`, CertificateType: "acme", Revision: 4}
	ctx := WithExpectedCertificate(t.Context(), managedCertificateFromRow(row))
	for _, change := range []func(*storage.ManagedCertificateRow){
		func(r *storage.ManagedCertificateRow) { r.TargetAgentIDs = `["b"]` },
		func(r *storage.ManagedCertificateRow) { r.Revision++ },
		func(r *storage.ManagedCertificateRow) { r.CertificateType = "internal_ca" },
		func(r *storage.ManagedCertificateRow) { r.Enabled = false },
	} {
		updated := row
		change(&updated)
		s := certificateService{store: issuancePlanStore{row: updated}}
		if _, err := s.issueLegacy(ctx, "a", row.ID); err != ErrConflict {
			t.Fatalf("expected conflict before issuance, got %v", err)
		}
	}
}
