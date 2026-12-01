//go:build integration

package main

import (
	"context"
	"crypto/tls"
	"path/filepath"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/pki"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/relay"
)

func TestFixturePKIValidatesSnapshotAndScopesKeys(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "identities")
	if err := issueFixtureStore(dir); err != nil {
		t.Fatal(err)
	}
	store, err := pki.NewStore(filepath.Join(dir, "relay-b"))
	if err != nil {
		t.Fatal(err)
	}
	p := fixtureCredentials{store}
	config := new(tls.Config)
	meta, err := p.InstallTunnelCertificate(context.Background(), "listener-1", config)
	if err != nil || meta.IdentityID != "relay-b-listener-1" || meta.CAGeneration != 1 || meta.ListenerID != "1" {
		t.Fatalf("active listener: %+v, %v", meta, err)
	}
	if _, err = p.LoadTunnelCredential(context.Background(), "listener-2"); err == nil {
		t.Fatal("loaded another node's private identity")
	}
	security, err := p.LoadTunnelSecurity(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	security.Snapshot.SecurityRevision++
	if _, err := store.ApplySecuritySnapshot(security.Snapshot); err == nil {
		t.Fatal("accepted tampered security snapshot")
	}
	if _, err = p.LoadTunnelCredential(context.Background(), relay.AgentTunnelCredentialIdentity); err != nil {
		t.Fatal(err)
	}
}
