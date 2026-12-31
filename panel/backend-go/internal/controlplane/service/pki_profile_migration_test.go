//go:build !integration

package service

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/pkicrypto"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func pkiProfileAuthorities(t *testing.T, now time.Time) (*PKIVaultAuthoritySigner, storage.PKIAuthorityRow, storage.PKIAuthorityRow) {
	t.Helper()
	root := t.TempDir()
	vault, err := OpenPKIVault(PKIVaultConfig{DataRoot: root})
	if err != nil {
		t.Fatal(err)
	}
	generator, err := NewPKIVaultAuthorityGenerator(PKIVaultAuthorityGeneratorOptions{
		Vault: vault, PKIDomainID: "pki-profile-test", Clock: func() time.Time { return now },
	})
	if err != nil {
		t.Fatal(err)
	}
	generate := func(generation int64, profile string) storage.PKIAuthorityRow {
		t.Helper()
		material, err := generatePKIAuthorityWithProfile(context.Background(), generator, generation, "profile test", profile)
		if err != nil {
			t.Fatal(err)
		}
		return storage.PKIAuthorityRow{
			ID: pkiRuntimeAuthorityID("pki-profile-test", generation), PKIDomainID: "pki-profile-test", Generation: generation,
			CertificatePEM: material.CertificatePEM, EncryptedKeyRef: &material.KeyReference,
			FingerprintSHA256: material.CertificateFingerprint, NotBefore: material.NotBefore, NotAfter: material.NotAfter,
		}
	}
	legacy := generate(1, pkicrypto.P256)
	modern := generate(2, pkicrypto.MLDSA65)
	vault.Close()
	reopened, err := OpenPKIVault(PKIVaultConfig{DataRoot: root})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(reopened.Close)
	signer, err := NewPKIVaultAuthoritySigner(reopened)
	if err != nil {
		t.Fatal(err)
	}
	return signer, legacy, modern
}

func pkiProfileSnapshotRow(t *testing.T, snapshot storage.PKISecuritySnapshot) *storage.PKISecuritySnapshotRow {
	t.Helper()
	encoded, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	return &storage.PKISecuritySnapshotRow{
		PKIDomainID: snapshot.PKIDomainID, PKIEpoch: snapshot.PKIEpoch,
		SecurityRevision: snapshot.SecurityRevision, SnapshotJSON: string(encoded),
	}
}
