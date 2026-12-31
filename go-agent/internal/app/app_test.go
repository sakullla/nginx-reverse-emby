//go:build !integration

package app

import (
	"context"
	"os"
	"sync/atomic"
	"testing"
)

type slowPackageSyncClient struct {
	snapshot Snapshot
	calls    atomic.Int32
}

func (c *slowPackageSyncClient) Sync(context.Context, SyncRequest) (Snapshot, error) {
	c.calls.Add(1)
	return c.snapshot, nil
}

type recordingHotRestartProcess struct {
	order        *[]string
	activateErr  error
	authorityErr error
	abortErr     error
}

func (p *recordingHotRestartProcess) Activate(context.Context) error {
	*p.order = append(*p.order, "activate")
	return p.activateErr
}

func (p *recordingHotRestartProcess) TransferAuthority(context.Context) error {
	*p.order = append(*p.order, "authority")
	return p.authorityErr
}

func (p *recordingHotRestartProcess) Wait() error {
	*p.order = append(*p.order, "wait")
	return nil
}

func (p *recordingHotRestartProcess) Signal(os.Signal) error {
	*p.order = append(*p.order, "signal")
	return nil
}

func (p *recordingHotRestartProcess) Abort() error {
	*p.order = append(*p.order, "abort")
	return p.abortErr
}

func mustHotRestartSnapshotDigest(t *testing.T, snapshot Snapshot) string {
	t.Helper()
	digest, err := hotRestartSnapshotDigest(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	return digest
}
