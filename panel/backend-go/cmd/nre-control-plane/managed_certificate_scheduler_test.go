package main

import (
	"context"
	"errors"
	"io"
	"log"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func TestManagedCertificatePollingSkipsSchemaBootstrap(t *testing.T) {
	original := openStore
	t.Cleanup(func() { openStore = original })
	cfg := config.Config{DataDir: t.TempDir(), LocalAgentID: "local"}
	stop := errors.New("stop before opening the database")
	openStore = func(options storage.StoreConfig) (*storage.GormStore, error) {
		if !options.SkipBootstrapSchema || options.DataRoot != cfg.DataDir {
			t.Fatalf("incorrect renewal store options: %+v", options)
		}
		return nil, stop
	}
	if err := runManagedCertificateRenewalPass(t.Context(), cfg, nil); !errors.Is(err, stop) {
		t.Fatalf("renewal pass did not use runtime store: %v", err)
	}
	if _, err := nextManagedCertificateRenewalRetryAt(t.Context(), cfg, nil); !errors.Is(err, stop) {
		t.Fatalf("retry lookup did not use runtime store: %v", err)
	}
}

func TestManagedCertificateAutoRenewLoopWakesForPersistedRetry(t *testing.T) {
	originalPass := runManagedCertificateRenewalPass
	originalRetryAt := nextManagedCertificateRenewalRetryAt
	originalInitialDelay := managedCertificateAutoRenewInitialDelay
	originalPollInterval := managedCertificateRetryPollInterval
	t.Cleanup(func() {
		runManagedCertificateRenewalPass = originalPass
		nextManagedCertificateRenewalRetryAt = originalRetryAt
		managedCertificateAutoRenewInitialDelay = originalInitialDelay
		managedCertificateRetryPollInterval = originalPollInterval
	})

	managedCertificateAutoRenewInitialDelay = 0
	managedCertificateRetryPollInterval = time.Hour
	firstRun := make(chan time.Time, 1)
	secondRun := make(chan time.Time, 1)
	runCount := 0
	stopCtx, stop := context.WithCancel(context.Background())
	defer stop()
	runManagedCertificateRenewalPass = func(context.Context, config.Config, *service.PluginDNSTokenResolver) error {
		runCount++
		if runCount == 1 {
			firstRun <- time.Now()
		} else {
			secondRun <- time.Now()
			stop()
		}
		return nil
	}
	nextManagedCertificateRenewalRetryAt = func(context.Context, config.Config, *service.PluginDNSTokenResolver) (time.Time, error) {
		return time.Now().Add(25 * time.Millisecond), nil
	}

	startManagedCertificateAutoRenewLoop(stopCtx, config.Config{
		ManagedDNSCertificatesEnabled:   true,
		ManagedCertificateRenewInterval: time.Hour,
	}, log.New(io.Discard, "", 0), nil)

	select {
	case first := <-firstRun:
		select {
		case second := <-secondRun:
			if second.Sub(first) >= time.Hour {
				t.Fatalf("second renewal run started after %s, want persisted retry before interval", second.Sub(first))
			}
		case <-time.After(2 * time.Second):
			t.Fatal("renewal loop did not wake for persisted retry")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("renewal loop did not run initial pass")
	}
}

func TestManagedCertificateAutoRenewLoopRunsForPluginWithoutCloudflareEnv(t *testing.T) {
	originalPass := runManagedCertificateRenewalPass
	originalRetryAt := nextManagedCertificateRenewalRetryAt
	originalInitialDelay := managedCertificateAutoRenewInitialDelay
	t.Cleanup(func() {
		runManagedCertificateRenewalPass = originalPass
		nextManagedCertificateRenewalRetryAt = originalRetryAt
		managedCertificateAutoRenewInitialDelay = originalInitialDelay
	})
	managedCertificateAutoRenewInitialDelay = 0
	ran := make(chan struct{}, 1)
	stopCtx, stop := context.WithCancel(context.Background())
	defer stop()
	runManagedCertificateRenewalPass = func(context.Context, config.Config, *service.PluginDNSTokenResolver) error {
		ran <- struct{}{}
		stop()
		return nil
	}
	nextManagedCertificateRenewalRetryAt = func(context.Context, config.Config, *service.PluginDNSTokenResolver) (time.Time, error) {
		return time.Time{}, nil
	}
	startManagedCertificateAutoRenewLoop(stopCtx, config.Config{
		ManagedCertificateRenewInterval: time.Hour,
	}, log.New(io.Discard, "", 0), service.NewPluginDNSTokenResolver(nil, ""))
	select {
	case <-ran:
	case <-time.After(2 * time.Second):
		t.Fatal("renewal loop did not start without ACME_DNS_PROVIDER=cf")
	}
}

func TestManagedCertificateAutoRenewLoopPollsWhenNoRetryWasPersisted(t *testing.T) {
	originalPass := runManagedCertificateRenewalPass
	originalRetryAt := nextManagedCertificateRenewalRetryAt
	originalInitialDelay := managedCertificateAutoRenewInitialDelay
	originalPollInterval := managedCertificateRetryPollInterval
	t.Cleanup(func() {
		runManagedCertificateRenewalPass = originalPass
		nextManagedCertificateRenewalRetryAt = originalRetryAt
		managedCertificateAutoRenewInitialDelay = originalInitialDelay
		managedCertificateRetryPollInterval = originalPollInterval
	})

	managedCertificateAutoRenewInitialDelay = 0
	managedCertificateRetryPollInterval = 10 * time.Millisecond
	firstRun := make(chan time.Time, 1)
	secondRun := make(chan time.Time, 1)
	runCount := 0
	stopCtx, stop := context.WithCancel(context.Background())
	defer stop()
	runManagedCertificateRenewalPass = func(context.Context, config.Config, *service.PluginDNSTokenResolver) error {
		runCount++
		if runCount == 1 {
			firstRun <- time.Now()
		} else {
			secondRun <- time.Now()
			stop()
		}
		return nil
	}
	nextManagedCertificateRenewalRetryAt = func(context.Context, config.Config, *service.PluginDNSTokenResolver) (time.Time, error) {
		return time.Time{}, nil
	}

	startManagedCertificateAutoRenewLoop(stopCtx, config.Config{
		ManagedDNSCertificatesEnabled:   true,
		ManagedCertificateRenewInterval: time.Hour,
	}, log.New(io.Discard, "", 0), nil)

	select {
	case first := <-firstRun:
		select {
		case second := <-secondRun:
			if second.Sub(first) >= time.Second {
				t.Fatalf("second renewal run started after %s, want polling before daily interval", second.Sub(first))
			}
		case <-time.After(time.Second):
			t.Fatal("renewal loop did not poll without persisted retry")
		}
	case <-time.After(time.Second):
		t.Fatal("renewal loop did not run initial pass")
	}
}
