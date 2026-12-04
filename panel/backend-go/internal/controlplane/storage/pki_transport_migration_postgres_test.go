//go:build integration

package storage

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/pkicrypto"
	"gorm.io/gorm"
)

func TestIntegrationPostgresPKITransportMigrationSeesRegistrationBeforeRosterLock(t *testing.T) {
	dsn := postgresIntegrationSchemaDSN(t)
	if parsed, err := url.Parse(dsn); err == nil && (parsed.Scheme == "postgres" || parsed.Scheme == "postgresql") {
		params := parsed.Query()
		params.Set("default_transaction_isolation", "repeatable read")
		parsed.RawQuery = strings.ReplaceAll(params.Encode(), "+", "%20")
		dsn = parsed.String()
	} else {
		dsn += " default_transaction_isolation='repeatable read'"
	}
	store := openPKITransportMigrationStore(t, StoreConfig{Driver: "postgres", DSN: dsn, DataRoot: t.TempDir()})
	fence, authority, now := seedPKITransportMigrationStore(t, store, pkicrypto.MLDSA65)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	enabled, err := store.EnablePKITransportMigration(ctx, fence, "migration", now)
	if err != nil {
		t.Fatal(err)
	}
	fenced := make(chan struct{})
	registered := make(chan struct{})
	var paused atomic.Bool
	if err := store.db.Callback().Query().After("gorm:query").Register("test:register_after_fence", func(query *gorm.DB) {
		if query.Statement.Table != (PKIInstanceLeaseRow{}).TableName() || !paused.CompareAndSwap(false, true) {
			return
		}
		close(fenced)
		select {
		case <-registered:
		case <-ctx.Done():
		}
	}); err != nil {
		t.Fatal(err)
	}
	changed := errors.New("unverified registration detected")
	result := make(chan error, 1)
	go func() {
		_, err := store.CommitPKITransportMigration(ctx, fence, migrationCommit(enabled, authority, now), func(tx *PKITransaction) error {
			agents, err := tx.ListPKITransportMigrationAgents(ctx)
			if err != nil {
				return err
			}
			for _, agent := range agents {
				if agent.ID == "registered-during-commit" {
					return changed
				}
			}
			return nil
		})
		result <- err
	}()
	select {
	case <-fenced:
	case err := <-result:
		t.Fatalf("strict commit returned before acquiring lease: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	err = store.SaveAgent(ctx, AgentRow{ID: "registered-during-commit"})
	close(registered)
	if err != nil {
		t.Fatalf("register after lease read: %v", err)
	}
	if err := <-result; !errors.Is(err, changed) {
		t.Fatalf("strict commit did not observe registration under a repeatable-read server default: %v", err)
	}
	if state, err := store.LoadPKITransportMigration(ctx); err != nil || state.StrictCommittedAt != nil {
		t.Fatalf("strict floor was committed with an unverified agent: %+v, %v", state, err)
	}
}
