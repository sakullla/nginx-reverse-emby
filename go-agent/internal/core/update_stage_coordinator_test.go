//go:build !integration

package core

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
)

type coordinatorTestUpdater struct {
	mu            sync.Mutex
	started       map[string]chan struct{}
	canceled      map[string]chan struct{}
	release       map[string]chan struct{}
	stageErr      map[string]error
	stageCalls    map[string]int
	activateCalls []coordinatorActivation
	activateErr   error
}

type coordinatorActivation struct {
	stagedPath     string
	desiredVersion string
}

func (u *coordinatorTestUpdater) Preflight(model.VersionPackage) error { return nil }

func newCoordinatorTestUpdater(targets ...string) *coordinatorTestUpdater {
	updater := &coordinatorTestUpdater{
		started:    make(map[string]chan struct{}, len(targets)),
		canceled:   make(map[string]chan struct{}, len(targets)),
		release:    make(map[string]chan struct{}, len(targets)),
		stageErr:   make(map[string]error),
		stageCalls: make(map[string]int),
	}
	for _, target := range targets {
		updater.started[target] = make(chan struct{})
		updater.canceled[target] = make(chan struct{})
		updater.release[target] = make(chan struct{})
	}
	return updater
}

func (u *coordinatorTestUpdater) Stage(ctx context.Context, pkg model.VersionPackage) (string, error) {
	u.mu.Lock()
	u.stageCalls[pkg.URL]++
	started := u.started[pkg.URL]
	release := u.release[pkg.URL]
	err := u.stageErr[pkg.URL]
	u.mu.Unlock()
	close(started)
	if err != nil {
		return "", err
	}
	select {
	case <-ctx.Done():
		close(u.canceled[pkg.URL])
		<-release
		return "", ctx.Err()
	case <-release:
		return "staged/" + pkg.URL, nil
	}
}

func (u *coordinatorTestUpdater) Activate(_ context.Context, stagedPath, desiredVersion string) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.activateCalls = append(u.activateCalls, coordinatorActivation{stagedPath: stagedPath, desiredVersion: desiredVersion})
	return u.activateErr
}

func (u *coordinatorTestUpdater) calls(target string) int {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.stageCalls[target]
}

func (u *coordinatorTestUpdater) activations() []coordinatorActivation {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]coordinatorActivation(nil), u.activateCalls...)
}

func coordinatorTestPackage(rawURL, digestByte string) model.VersionPackage {
	return model.VersionPackage{
		URL: rawURL, SHA256: strings.Repeat(digestByte, 64), Platform: "linux-amd64",
		Filename: "nre-agent-linux-amd64", Size: 1024,
	}
}

func waitForCoordinatorSignal(t *testing.T, signal <-chan struct{}) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(time.Second):
		t.Fatal("coordinator operation did not start")
	}
}
