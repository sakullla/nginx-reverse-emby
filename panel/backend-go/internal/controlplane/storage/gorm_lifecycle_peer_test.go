//go:build !fast

package storage

import (
	"testing"
	"time"
)

func TestSQLitePeerStoreLifecycleDuringReadTransaction(t *testing.T) {
	store := newStorageMigrationTestStore(t, "local")
	tx := store.db.WithContext(t.Context()).Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	done := make(chan error, 1)
	go func() {
		peer, err := NewStore(store.storeConfig)
		if err == nil {
			err = peer.Close()
		}
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(2 * time.Second):
		t.Error("maintenance store waited for an unrelated active transaction")
		defer func() { <-done }()
	}
	if err := tx.Rollback().Error; err != nil {
		t.Fatal(err)
	}
}
