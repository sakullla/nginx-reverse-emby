package main

import (
	"context"
	"crypto"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	goagentembedded "github.com/sakullla/nginx-reverse-emby/go-agent/embedded"
	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/controltunnel"
	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/pkicrypto"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/app"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	httpapi "github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/http"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/localagent"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/pluginhost"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/secrets"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

var (
	appVersion = "dev"
	buildTime  = "dev"
)

type localAgentRuntime interface {
	Start(context.Context) error
	ConfigureTunnelPKI(localagent.TunnelPKIService) error
	ApplyRevision(context.Context, storage.Snapshot) error
	ApplyRevisionWithDrainTimeout(context.Context, storage.Snapshot, time.Duration) error
	DiagnoseSnapshot(context.Context, storage.Snapshot, service.TaskEnvelope) (map[string]any, error)
}

type contextRuntimeCloser interface {
	Close(context.Context) error
}

func closeRuntimeWithRetry(runtime contextRuntimeCloser) error {
	if runtime == nil {
		return nil
	}
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		lastErr = runtime.Close(ctx)
		cancel()
		if lastErr == nil {
			return nil
		}
	}
	return lastErr
}

func main() {
	if err := runMain(os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}

func runMain(args []string) error {
	opts, positional, err := parseCLIArgs(args)
	if err != nil {
		return err
	}
	if len(positional) == 0 && isWindowsService() {
		cleanupStaleOldBinary()
		return runWindowsService(opts)
	}
	if opts.envFile != "" {
		if err := loadEnvFile(opts.envFile); err != nil {
			return err
		}
	}
	if len(positional) > 0 {
		switch positional[0] {
		case "migrate-storage":
			migrateCommand, err := parseMigrateStorageCommand(positional)
			if err != nil {
				return err
			}
			return runMigrateStorageCommand(context.Background(), *migrateCommand)
		case "status":
			return runStatusCommand(os.Stdout, opts, positional[1:])
		case "logs":
			return runLogsCommand(os.Stdout, opts, positional[1:])
		case "diagnose":
			return runDiagnoseCommand(os.Stdout, opts, positional[1:])
		default:
			return fmt.Errorf("unknown command %q", positional[0])
		}
	}
	cleanupStaleOldBinary()
	return runControlPlaneFromEnv()
}

var runControlPlaneFromEnv = func() error {
	configureRuntimeMemoryTuning()
	goagentembedded.InstallProcessLogCapture()

	if explicitLogFile := strings.TrimSpace(os.Getenv("NRE_LOG_FILE")); explicitLogFile != "" {
		_, closeLog := attachRotatingLogOutput(explicitLogFile)
		defer closeLog()
	}

	cfg, err := config.LoadFromEnv()
	if err != nil {
		return err
	}
	cfg.AppVersion = appVersion
	cfg.BuildTime = buildTime
	cfg.GoVersion = runtime.Version()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	return runControlPlaneWithContext(ctx, cfg, log.Default())
}

func runControlPlaneWithContext(ctx context.Context, cfg config.Config, logger *log.Logger) error {
	if logger == nil {
		logger = log.Default()
	}
	if strings.TrimSpace(cfg.DataDir) != "" {
		if err := config.EnsurePrivateDataDir(cfg.DataDir); err != nil {
			return err
		}
	}
	logPanelTokenWarning(logger, cfg)

	if cfg.SetupMode {
		if err := runControlPlaneInSetupMode(ctx, cfg, logger); err != nil {
			return formatListenErrorHint(cfg.ListenAddr, err)
		}
		if !service.ManagedCertificateDispatcher().WaitWithTimeout(managedCertificateIssuanceShutdownTimeout) {
			logger.Println("[cert] shutdown: timed out waiting for in-flight certificate issuance to finish")
		}
		return nil
	}

	if err := initializeControlPlane(ctx, cfg); err != nil {
		return err
	}
	service.ManagedCertificateDispatcher().SetBaseContext(ctx)
	startTrafficCleanupLoop(ctx, cfg, logger)
	startRevisionRetentionLoop(ctx, cfg, logger)

	var dnsTokenResolver *service.PluginDNSTokenResolver
	application, err := newControlPlaneApp(cfg, logger, func(resolver *service.PluginDNSTokenResolver) {
		dnsTokenResolver = resolver
	})
	if err != nil {
		return err
	}
	startManagedCertificateAutoRenewLoop(ctx, cfg, logger, dnsTokenResolver)
	// Wire the background signer before startup recovery so re-dispatched "issuing" certificates
	// have a real sign function (otherwise Submit is a safe no-op). Each issuance opens a fresh
	// store, decoupled from the HTTP request or renewal-loop store lifecycles.
	service.ManagedCertificateDispatcher().SetSignFunc(service.ManagedCertificateBackgroundSignerWithDNSProvider(cfg, func() (storage.Store, error) {
		return openRuntimeStore(cfg)
	}, nil, dnsTokenResolver))
	startManagedCertificateIssuanceRecovery(ctx, cfg, logger, dnsTokenResolver != nil)
	if err := application.Run(ctx); err != nil {
		return formatListenErrorHint(cfg.ListenAddr, err)
	}
	// Graceful shutdown: application.Run returns once the shutdown context is cancelled,
	// but background issuance goroutines may still be finishing. Give them a bounded window
	// to observe cancellation and persist their outcome instead of leaving them to race
	// process exit; log if any are still outstanding when the window closes.
	if !service.ManagedCertificateDispatcher().WaitWithTimeout(managedCertificateIssuanceShutdownTimeout) {
		logger.Println("[cert] shutdown: timed out waiting for in-flight certificate issuance to finish")
	}
	return nil
}

type migrateStorageCommand struct {
	FromDriver   string
	FromDSN      string
	FromDataRoot string
	ToDriver     string
	ToDSN        string
	ToDataRoot   string
}

func parseMigrateStorageCommand(args []string) (*migrateStorageCommand, error) {
	if len(args) == 0 {
		return nil, nil
	}
	if args[0] != "migrate-storage" {
		return nil, fmt.Errorf("unknown command %q", args[0])
	}

	fs := flag.NewFlagSet("migrate-storage", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	cmd := migrateStorageCommand{}
	fs.StringVar(&cmd.FromDriver, "from-driver", "", "source database driver")
	fs.StringVar(&cmd.FromDSN, "from-dsn", "", "source database DSN")
	fs.StringVar(&cmd.FromDataRoot, "from-data-root", "", "source panel data root for managed certificate material")
	fs.StringVar(&cmd.ToDriver, "to-driver", "", "target database driver")
	fs.StringVar(&cmd.ToDSN, "to-dsn", "", "target database DSN")
	fs.StringVar(&cmd.ToDataRoot, "to-data-root", "", "target panel data root for managed certificate material")
	if err := fs.Parse(args[1:]); err != nil {
		return nil, err
	}
	if strings.TrimSpace(cmd.FromDriver) == "" {
		return nil, fmt.Errorf("missing --from-driver")
	}
	if strings.TrimSpace(cmd.FromDSN) == "" {
		return nil, fmt.Errorf("missing --from-dsn")
	}
	if strings.TrimSpace(cmd.ToDriver) == "" {
		return nil, fmt.Errorf("missing --to-driver")
	}
	if strings.TrimSpace(cmd.ToDSN) == "" {
		return nil, fmt.Errorf("missing --to-dsn")
	}
	cmd.FromDriver = normalizeStorageDriver(cmd.FromDriver)
	cmd.ToDriver = normalizeStorageDriver(cmd.ToDriver)
	cmd.FromDSN = strings.TrimSpace(cmd.FromDSN)
	cmd.ToDSN = strings.TrimSpace(cmd.ToDSN)
	cmd.FromDataRoot = strings.TrimSpace(cmd.FromDataRoot)
	cmd.ToDataRoot = strings.TrimSpace(cmd.ToDataRoot)
	if cmd.FromDriver == cmd.ToDriver && cmd.FromDSN == cmd.ToDSN {
		return nil, fmt.Errorf("source and target storage must be different")
	}
	return &cmd, nil
}

func logPanelTokenWarning(logger *log.Logger, cfg config.Config) {
	if cfg.SetupMode || strings.TrimSpace(cfg.PanelToken) != "" {
		return
	}
	if logger == nil {
		logger = log.Default()
	}
	logger.Println("[security] panel token is empty; panel API authentication is disabled")
}

func runControlPlaneInSetupMode(ctx context.Context, cfg config.Config, logger *log.Logger) error {
	if logger == nil {
		logger = log.Default()
	}
	runCtx, cancelRun := context.WithCancel(ctx)
	defer cancelRun()

	var (
		mu             sync.Mutex
		runtimeCleanup func() error
		runtimeCancel  context.CancelFunc
		runtimeWG      sync.WaitGroup
		extraServers   []*http.Server
	)

	cleanupAll := func() error {
		mu.Lock()
		cancel := runtimeCancel
		cleanup := runtimeCleanup
		servers := append([]*http.Server(nil), extraServers...)
		runtimeCancel = nil
		runtimeCleanup = nil
		extraServers = nil
		mu.Unlock()

		if cancel != nil {
			cancel()
		}
		var err error
		for _, srv := range servers {
			shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 5*time.Second)
			if sErr := srv.Shutdown(shutdownCtx); sErr != nil && !errors.Is(sErr, http.ErrServerClosed) {
				err = errors.Join(err, sErr, srv.Close())
			}
			cancelShutdown()
		}
		done := make(chan struct{})
		go func() {
			runtimeWG.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			logger.Println("[setup] timed out waiting for background runtime goroutines to stop")
		}
		if cleanup != nil {
			err = errors.Join(err, cleanup())
		}
		return err
	}

	setupHandler, err := httpapi.NewRouter(httpapi.Dependencies{
		Config:      cfg,
		SetupLogger: logger,
		SetupOnComplete: func(_ context.Context, completedCfg config.Config) (http.Handler, error) {
			if err := initializeControlPlane(runCtx, completedCfg); err != nil {
				return nil, err
			}

			var dnsTokenResolver *service.PluginDNSTokenResolver
			rt, err := newControlPlaneRuntime(completedCfg, logger, func(resolver *service.PluginDNSTokenResolver) {
				dnsTokenResolver = resolver
			})
			if err != nil {
				return nil, err
			}

			bgCtx, bgCancel := context.WithCancel(runCtx)
			service.ManagedCertificateDispatcher().SetBaseContext(bgCtx)
			startTrafficCleanupLoop(bgCtx, completedCfg, logger)
			startRevisionRetentionLoop(bgCtx, completedCfg, logger)
			startManagedCertificateAutoRenewLoop(bgCtx, completedCfg, logger, dnsTokenResolver)
			service.ManagedCertificateDispatcher().SetSignFunc(service.ManagedCertificateBackgroundSignerWithDNSProvider(completedCfg, func() (storage.Store, error) {
				return openRuntimeStore(completedCfg)
			}, nil, dnsTokenResolver))
			startManagedCertificateIssuanceRecovery(bgCtx, completedCfg, logger, dnsTokenResolver != nil)
			serverContext := func(net.Listener) context.Context { return bgCtx }
			var startedServers []*http.Server

			if rt.agentControlHandler != nil && rt.agentControlTLS != nil {
				srv := &http.Server{
					Addr:              completedCfg.AgentControlListen,
					Handler:           rt.agentControlHandler,
					TLSConfig:         rt.agentControlTLS.Config(),
					ErrorLog:          logger,
					ReadHeaderTimeout: 10 * time.Second,
					ConnContext:       rt.agentControlTLS.ConnContext,
					ConnState:         rt.agentControlTLS.ConnState,
					BaseContext:       serverContext,
				}
				startedServers = append(startedServers, srv)
				runtimeWG.Add(1)
				go func() {
					defer runtimeWG.Done()
					if sErr := srv.ListenAndServeTLS("", ""); sErr != nil && !errors.Is(sErr, http.ErrServerClosed) {
						logger.Printf("[agent-control] TLS server stopped: %v", sErr)
					}
				}()
			}

			if rt.agentTunnel != nil && rt.agentTunnelHandler != nil && rt.agentControlTunnelTLS != nil {
				srv := &http.Server{
					Handler:           rt.agentTunnelHandler,
					TLSConfig:         rt.agentControlTunnelTLS.Config(),
					ErrorLog:          logger,
					ReadHeaderTimeout: 25 * time.Second,
					ConnContext:       rt.agentControlTunnelTLS.ConnContext,
					ConnState:         rt.agentControlTunnelTLS.ConnState,
					BaseContext:       serverContext,
				}
				startedServers = append(startedServers, srv)
				runtimeWG.Add(1)
				go func() {
					defer runtimeWG.Done()
					if sErr := srv.ServeTLS(rt.agentTunnel, "", ""); sErr != nil && !errors.Is(sErr, http.ErrServerClosed) {
						logger.Printf("[agent-tunnel] TLS server stopped: %v", sErr)
					}
				}()
			}

			if rt.pkiMaintainer != nil {
				runtimeWG.Add(1)
				go func() {
					defer runtimeWG.Done()
					if pErr := rt.pkiMaintainer(bgCtx); pErr != nil && !errors.Is(pErr, context.Canceled) && !errors.Is(pErr, context.DeadlineExceeded) {
						logger.Printf("[pki] lease maintenance stopped: %v", pErr)
					}
				}()
			}

			if completedCfg.EnableLocalAgent && rt.runLocalAgent != nil {
				runtimeWG.Add(1)
				go func() {
					defer runtimeWG.Done()
					if lErr := rt.runLocalAgent(bgCtx); lErr != nil && !errors.Is(lErr, context.Canceled) {
						logger.Printf("[local-agent] runtime stopped: %v", lErr)
					}
				}()
			}

			mu.Lock()
			runtimeCancel = bgCancel
			runtimeCleanup = rt.cleanup
			extraServers = startedServers
			mu.Unlock()

			return rt.handler, nil
		},
	})
	if err != nil {
		return err
	}

	server := &http.Server{
		Addr:        cfg.ListenAddr,
		Handler:     setupHandler,
		ErrorLog:    logger,
		BaseContext: func(net.Listener) context.Context { return runCtx },
	}

	serverErrCh := make(chan error, 1)
	go func() {
		err := server.ListenAndServe()
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		serverErrCh <- err
	}()

	var runErr error
	select {
	case <-ctx.Done():
		cancelRun()
		shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 5*time.Second)
		if sErr := server.Shutdown(shutdownCtx); sErr != nil && !errors.Is(sErr, http.ErrServerClosed) {
			runErr = errors.Join(runErr, sErr, server.Close())
		}
		cancelShutdown()
		runErr = errors.Join(runErr, <-serverErrCh)
	case err := <-serverErrCh:
		cancelRun()
		if err != nil {
			runErr = err
		} else if ctx.Err() == nil {
			runErr = errors.New("http server exited unexpectedly")
		}
	}

	return errors.Join(runErr, cleanupAll())
}

var newHandler = func(cfg config.Config) (http.Handler, error) {
	return httpapi.NewRouter(httpapi.Dependencies{Config: cfg})
}

var newHandlerWithDependencies = func(cfg config.Config, deps httpapi.Dependencies) (http.Handler, error) {
	deps.Config = cfg
	return httpapi.NewRouter(deps)
}

var newLocalAgentRuntime = func(cfg config.Config, store localagent.Store) (localAgentRuntime, error) {
	return localagent.NewRuntime(cfg, store)
}

var openStore = storage.NewStore

// initializeControlPlane completes schema and artifact migrations before any
// runtime worker starts. Reopening a pool must not rerun them on the live DB.
func openRuntimeStore(cfg config.Config) (*storage.GormStore, error) {
	return openStore(storage.RuntimeStoreConfig(cfg))
}

var runMigrateStorageCommand = func(ctx context.Context, cmd migrateStorageCommand) error {
	sourceDataRoot := migrationStoreDataRoot(cmd.FromDriver, cmd.FromDSN, cmd.FromDataRoot)
	targetDataRoot := migrationStoreDataRoot(cmd.ToDriver, cmd.ToDSN, cmd.ToDataRoot)
	if targetDataRoot == "" && strings.TrimSpace(cmd.ToDataRoot) == "" {
		targetDataRoot = sourceDataRoot
	}

	source, err := openStore(storage.StoreConfig{
		Driver:              cmd.FromDriver,
		DSN:                 cmd.FromDSN,
		DataRoot:            sourceDataRoot,
		SkipBootstrapSchema: true,
		TrafficStatsEnabled: false,
	})
	if err != nil {
		return fmt.Errorf("open source storage: %w", err)
	}
	defer func() {
		_ = source.Close()
	}()

	target, err := openStore(storage.StoreConfig{
		Driver:              cmd.ToDriver,
		DSN:                 cmd.ToDSN,
		DataRoot:            targetDataRoot,
		TrafficStatsEnabled: true,
	})
	if err != nil {
		return fmt.Errorf("open target storage: %w", err)
	}
	defer func() {
		_ = target.Close()
	}()

	return storage.CopyDefaultMigrationRows(ctx, source, target)
}

func migrationStoreDataRoot(driver, dsn, explicit string) string {
	if strings.TrimSpace(explicit) != "" {
		return strings.TrimSpace(explicit)
	}
	if !strings.EqualFold(strings.TrimSpace(driver), "sqlite") {
		return ""
	}
	path := strings.TrimSpace(dsn)
	if idx := strings.IndexAny(path, "?#"); idx >= 0 {
		path = path[:idx]
	}
	if path == "" || path == ":memory:" || strings.HasPrefix(path, "file:") {
		return ""
	}
	dir := filepath.Dir(path)
	if dir == "." {
		return ""
	}
	return dir
}

func normalizeStorageDriver(driver string) string {
	driver = strings.ToLower(strings.TrimSpace(driver))
	if driver == "" {
		return "sqlite"
	}
	return driver
}

func guardLegacyNonSQLiteState(dataDir string) error {
	dbPath := filepath.Join(dataDir, "panel.db")
	if _, err := os.Stat(dbPath); err == nil {
		return nil
	}

	if v := strings.TrimSpace(os.Getenv("PANEL_STORAGE_BACKEND")); v != "" && !strings.EqualFold(v, "sqlite") {
		return fmt.Errorf("detected legacy storage backend %q in PANEL_STORAGE_BACKEND; migrate data to SQLite before starting the pure-Go control plane", v)
	}

	legacyMarkers := []string{
		filepath.Join(dataDir, "state.json"),
		filepath.Join(dataDir, "agents.json"),
		filepath.Join(dataDir, "prisma", "schema.prisma"),
	}
	for _, p := range legacyMarkers {
		if _, err := os.Stat(p); err == nil {
			return fmt.Errorf("detected legacy state file %q; migrate data to panel.db before starting the pure-Go control plane", p)
		}
	}

	entries, err := os.ReadDir(dataDir)
	if err == nil {
		for _, entry := range entries {
			name := entry.Name()
			if strings.HasSuffix(name, ".db") && !strings.EqualFold(name, "panel.db") {
				return fmt.Errorf("detected legacy database file %q; migrate data to panel.db before starting the pure-Go control plane", name)
			}
		}
	}

	return nil
}

var initializeControlPlane = func(ctx context.Context, cfg config.Config) error {
	if databaseDriverUsesSQLite(cfg.DatabaseDriver) {
		if err := guardLegacyNonSQLiteState(cfg.DataDir); err != nil {
			return err
		}
	}
	store, err := storage.NewConfiguredStore(cfg)
	if err != nil {
		return err
	}
	defer func() {
		_ = store.Close()
	}()
	if err := migrateServiceCenter(ctx, cfg, store); err != nil {
		return err
	}
	// PKI bootstrap is intentionally owned by newControlPlaneApp. A damaged or
	// unavailable internal vault must not prevent the existing token-authenticated
	// control listener from starting; the app installs PKI dependencies only when
	// bootstrap succeeds and otherwise exposes PKI routes as unavailable.
	return nil
}

// exportPreServiceCenterBackup produces the v1 logical panel backup taken
// before the service center migration. It reads the rule-era tables (every
// row, including rows of agents that no longer exist) and emits
// package_version 1, importable by the v1 backup importer. When it is nil the
// migration refuses to convert existing rules (no backup, no migration);
// databases without legacy rows migrate without a backup.
var exportPreServiceCenterBackup = func(ctx context.Context, cfg config.Config, store *storage.GormStore) ([]byte, error) {
	data, _, err := service.ExportLegacyV1Backup(ctx, cfg, store)
	return data, err
}

// serviceReconcileInterval is how often the service center advances
// cutovers and deletions without a panel request.
var serviceReconcileInterval = service.DefaultServiceReconcileInterval

// migrateServiceCenter runs the one-time services migration on the
// bootstrapped store before any runtime worker starts. A failure aborts
// startup with the backup paths in the error.
var migrateServiceCenter = func(ctx context.Context, cfg config.Config, store *storage.GormStore) error {
	opts := storage.ServiceCenterMigrationOptions{BackupDir: serviceCenterBackupDir(cfg)}
	if exporter := exportPreServiceCenterBackup; exporter != nil {
		opts.LogicalBackup = func(ctx context.Context) ([]byte, error) {
			return exporter(ctx, cfg, store)
		}
	}
	result, err := store.MigrateServiceCenter(ctx, opts)
	if err != nil {
		return err
	}
	if result.Migrated {
		report := result.Record.Report
		log.Printf("[migration] service center: converted %d HTTP and %d L4 rules into %d services (%d merged access services, %d unmapped values); backups: %s %s",
			report.HTTPRules, report.L4Rules, report.Services, len(report.Merged), len(report.Unmapped),
			result.Record.Backups.Archive, result.Record.Backups.Database)
	}
	if increment := result.Increment; increment != nil {
		report := increment.Report
		log.Printf("[migration] service center: converted %d HTTP and %d L4 rules found after the migration marker into %d services (%d reassigned IDs, %d unmapped values); backups: %s %s",
			report.HTTPRules, report.L4Rules, report.Services, len(report.Reassigned), len(report.Unmapped),
			increment.Backups.Archive, increment.Backups.Database)
		for _, warning := range report.Warnings {
			log.Printf("[migration] service center: warning: service %d (%s): %s", warning.ServiceID, warning.Source, warning.Reason)
		}
	}
	if len(result.DroppedTables) > 0 {
		log.Printf("[migration] service center: dropped legacy tables %s", strings.Join(result.DroppedTables, ", "))
	}
	return nil
}

func serviceCenterBackupDir(cfg config.Config) string {
	if strings.TrimSpace(cfg.DataDir) == "" {
		return ""
	}
	return filepath.Join(cfg.DataDir, "backups")
}

func databaseDriverUsesSQLite(driver string) bool {
	driver = strings.ToLower(strings.TrimSpace(driver))
	return driver == "" || driver == "sqlite"
}

var runManagedCertificateRenewalPass = func(ctx context.Context, cfg config.Config, resolver *service.PluginDNSTokenResolver) error {
	ctx = service.WithSystemMutationPrincipal(ctx, "system:managed-certificate-renewal")
	store, err := openRuntimeStore(cfg)
	if err != nil {
		return err
	}
	defer func() {
		_ = store.Close()
	}()

	return service.NewCertificateServiceWithDNSProvider(cfg, store, resolver).RunRenewalPass(ctx)
}

var nextManagedCertificateRenewalRetryAt = func(ctx context.Context, cfg config.Config, resolver *service.PluginDNSTokenResolver) (time.Time, error) {
	ctx = service.WithSystemMutationPrincipal(ctx, "system:managed-certificate-renewal")
	store, err := openRuntimeStore(cfg)
	if err != nil {
		return time.Time{}, err
	}
	defer func() {
		_ = store.Close()
	}()
	return service.NewCertificateServiceWithDNSProvider(cfg, store, resolver).NextManagedCertificateRenewalRetryAt(ctx, time.Now().UTC())
}

var managedCertificateAutoRenewInitialDelay = 10 * time.Second
var managedCertificateIssuanceShutdownTimeout = 30 * time.Second
var managedCertificateRetryPollInterval = time.Minute
var trafficCleanupInitialDelay = 30 * time.Second
var revisionRetentionInterval = 24 * time.Hour
var revisionRetentionStartupRetryInterval = 5 * time.Second
var revisionRetentionStartupMaxAttempts = 6
var pluginRuntimeRetentionAge = 24 * time.Hour

func startManagedCertificateAutoRenewLoop(ctx context.Context, cfg config.Config, logger *log.Logger, resolver *service.PluginDNSTokenResolver) {
	if cfg.ManagedCertificateRenewInterval <= 0 {
		return
	}
	if !cfg.ManagedDNSCertificatesEnabled && resolver == nil {
		return
	}
	if logger == nil {
		logger = log.Default()
	}

	go func() {
		initialTimer := time.NewTimer(managedCertificateAutoRenewInitialDelay)
		defer initialTimer.Stop()

		select {
		case <-ctx.Done():
			return
		case <-initialTimer.C:
			if err := runManagedCertificateRenewalPass(ctx, cfg, resolver); err != nil {
				logger.Printf("[cert] initial auto renew cycle failed: %v", err)
			}
		}

		for {
			nextWake := time.Now().Add(cfg.ManagedCertificateRenewInterval)
			// A renewal pass can legitimately skip a certificate because its
			// target state is changing (for example, an issue request is being
			// committed) or because another goroutine briefly owns its issuance
			// lock. Do not turn that transient state into a full renewal interval;
			// polling keeps overdue certificates schedulable even when no failure
			// row was persisted.
			pollInterval := managedCertificateRetryPollInterval
			if pollInterval <= 0 {
				pollInterval = time.Minute
			}
			if pollWake := time.Now().Add(pollInterval); pollWake.Before(nextWake) {
				nextWake = pollWake
			}
			retryAt, retryErr := nextManagedCertificateRenewalRetryAt(ctx, cfg, resolver)
			if retryErr != nil {
				logger.Printf("[cert] schedule next retry lookup failed: %v", retryErr)
			} else if !retryAt.IsZero() {
				if !retryAt.After(time.Now()) {
					nextWake = time.Now().Add(pollInterval)
				} else if retryAt.Before(nextWake) {
					nextWake = retryAt
				}
			}
			wait := time.Until(nextWake)
			if wait <= 0 {
				wait = time.Millisecond
			}
			timer := time.NewTimer(wait)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
				if err := runManagedCertificateRenewalPass(ctx, cfg, resolver); err != nil {
					logger.Printf("[cert] managed certificate auto renew cycle failed: %v", err)
				}
			}
		}
	}()
}

var runManagedCertificateIssuanceRecovery = func(ctx context.Context, cfg config.Config) (int, error) {
	ctx = service.WithSystemMutationPrincipal(ctx, "system:managed-certificate-recovery")
	store, err := openRuntimeStore(cfg)
	if err != nil {
		return 0, err
	}
	defer func() {
		_ = store.Close()
	}()
	return service.ManagedCertificateDispatcher().Recover(ctx, store)
}

func startManagedCertificateIssuanceRecovery(ctx context.Context, cfg config.Config, logger *log.Logger, pluginRenewal bool) {
	if !cfg.ManagedDNSCertificatesEnabled && !pluginRenewal {
		return
	}
	if logger == nil {
		logger = log.Default()
	}
	dispatched, err := runManagedCertificateIssuanceRecovery(ctx, cfg)
	if err != nil {
		logger.Printf("[cert] startup issuance recovery failed: %v", err)
		return
	}
	if dispatched > 0 {
		logger.Printf("[cert] startup issuance recovery re-dispatched %d in-flight certificate(s)", dispatched)
	}
}

var runTrafficCleanupPass = func(ctx context.Context, cfg config.Config) error {
	store, err := openRuntimeStore(cfg)
	if err != nil {
		return err
	}
	defer func() {
		_ = store.Close()
	}()

	trafficCfg, err := service.NewTrafficServiceConfig(cfg.TrafficStatsEnabled, cfg.Timezone)
	if err != nil {
		return err
	}
	_, err = service.NewTrafficService(trafficCfg, store).CleanupAll(ctx)
	return err
}

func startTrafficCleanupLoop(ctx context.Context, cfg config.Config, logger *log.Logger) {
	if !cfg.TrafficStatsEnabled || cfg.TrafficCleanupInterval <= 0 {
		return
	}
	if logger == nil {
		logger = log.Default()
	}

	go func() {
		initialTimer := time.NewTimer(trafficCleanupInitialDelay)
		defer initialTimer.Stop()

		select {
		case <-ctx.Done():
			return
		case <-initialTimer.C:
			if err := runTrafficCleanupPass(ctx, cfg); err != nil {
				logger.Printf("[traffic] initial cleanup cycle failed: %v", err)
			}
		}

		ticker := time.NewTicker(cfg.TrafficCleanupInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := runTrafficCleanupPass(ctx, cfg); err != nil {
					logger.Printf("[traffic] cleanup cycle failed: %v", err)
				}
			}
		}
	}()
}

type revisionRetentionStore interface {
	PruneRevisionHistory(context.Context, storage.RevisionRetentionPolicy) (storage.RevisionPruneResult, error)
	ListPluginRuntimeDirectoryReferences(context.Context) ([]storage.PluginRuntimeDirectoryReference, error)
	Close() error
}

type orphanedPluginOperationRetentionStore interface {
	FailOrphanedPluginOperations(context.Context, time.Time, time.Time) (int64, error)
}

type logRetentionStore interface {
	PruneAllLogs(context.Context, time.Time) error
}

var openRevisionRetentionStore = func(cfg config.Config) (revisionRetentionStore, error) {
	return openRuntimeStore(cfg)
}

var runRevisionRetentionPass = func(ctx context.Context, cfg config.Config) error {
	store, err := openRevisionRetentionStore(cfg)
	if err != nil {
		return fmt.Errorf("open revision retention store: %w", err)
	}
	now := time.Now().UTC()
	_, pruneErr := store.PruneRevisionHistory(ctx, storage.RevisionRetentionPolicy{Now: now})
	var logPruneErr error
	if logStore, ok := store.(logRetentionStore); ok {
		if err := logStore.PruneAllLogs(ctx, now); err != nil {
			logPruneErr = fmt.Errorf("prune control-plane logs: %w", err)
		}
	}
	var orphanedOperationErr error
	if orphanedStore, ok := store.(orphanedPluginOperationRetentionStore); ok {
		_, orphanedOperationErr = orphanedStore.FailOrphanedPluginOperations(ctx, now.Add(-storage.DefaultOrphanedPluginOperationGrace), now)
		if orphanedOperationErr != nil {
			orphanedOperationErr = fmt.Errorf("fail orphaned plugin operations: %w", orphanedOperationErr)
		}
	}
	references, referenceErr := store.ListPluginRuntimeDirectoryReferences(ctx)
	closeErr := store.Close()
	if pruneErr != nil {
		pruneErr = fmt.Errorf("prune revision history: %w", pruneErr)
	}
	if referenceErr != nil {
		referenceErr = fmt.Errorf("list protected plugin runtimes: %w", referenceErr)
	}
	if closeErr != nil {
		closeErr = fmt.Errorf("close revision retention store: %w", closeErr)
	}
	var runtimePruneErr error
	if referenceErr == nil {
		protected := make([]pluginhost.RuntimeDirectoryReference, 0, len(references))
		for _, reference := range references {
			protected = append(protected, pluginhost.RuntimeDirectoryReference{InstanceID: reference.InstanceID, Generation: reference.Generation})
		}
		age := pluginRuntimeRetentionAge
		if age <= 0 {
			age = 24 * time.Hour
		}
		_, runtimePruneErr = pluginhost.PruneRuntimeDirectories(filepath.Join(cfg.DataDir, "plugins", "rpc-runtime"), protected, now.Add(-age))
		if runtimePruneErr != nil {
			runtimePruneErr = fmt.Errorf("prune plugin runtime directories: %w", runtimePruneErr)
		}
	}
	return errors.Join(pruneErr, logPruneErr, orphanedOperationErr, referenceErr, runtimePruneErr, closeErr)
}

func startRevisionRetentionLoop(ctx context.Context, cfg config.Config, logger *log.Logger) <-chan struct{} {
	done := make(chan struct{})
	if logger == nil {
		logger = log.Default()
	}
	interval := revisionRetentionInterval
	if interval <= 0 {
		interval = 24 * time.Hour
	}

	go func() {
		defer close(done)
		select {
		case <-ctx.Done():
			return
		default:
		}
		if err := runRevisionRetentionStartupPass(ctx, cfg); err != nil && ctx.Err() == nil {
			logger.Printf("[revision-retention] startup pass failed: %v", err)
		}

		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := runRevisionRetentionPass(ctx, cfg); err != nil && ctx.Err() == nil {
					logger.Printf("[revision-retention] periodic pass failed: %v", err)
				}
			}
		}
	}()
	return done
}

func runRevisionRetentionStartupPass(ctx context.Context, cfg config.Config) error {
	attempts := revisionRetentionStartupMaxAttempts
	if attempts <= 0 {
		attempts = 6
	}
	retryInterval := revisionRetentionStartupRetryInterval
	if retryInterval <= 0 {
		retryInterval = 5 * time.Second
	}
	var lastErr error
	for attempt := 0; attempt < attempts; attempt++ {
		if err := runRevisionRetentionPass(ctx, cfg); err == nil {
			return nil
		} else {
			lastErr = err
		}
		if attempt == attempts-1 {
			break
		}
		timer := time.NewTimer(retryInterval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	return lastErr
}

type controlPlaneRuntime struct {
	handler               http.Handler
	runLocalAgent         func(context.Context) error
	agentControlHandler   http.Handler
	agentControlTLS       *service.AgentControlTLS
	agentTunnel           *controltunnel.Listener
	agentTunnelHandler    http.Handler
	agentControlTunnelTLS *service.AgentControlTLS
	pkiMaintainer         func(context.Context) error
	cleanup               func() error
}

func newControlPlaneApp(cfg config.Config, logger *log.Logger, bindDNSTokenResolver func(*service.PluginDNSTokenResolver)) (*app.App, error) {
	if logger == nil {
		logger = log.Default()
	}
	rt, err := newControlPlaneRuntime(cfg, logger, bindDNSTokenResolver)
	if err != nil {
		return nil, err
	}
	controlPlaneApp := app.New(cfg, rt.handler, logger, rt.runLocalAgent)
	if rt.agentControlHandler != nil && rt.agentControlTLS != nil {
		controlPlaneApp.SetAgentControlServer(cfg.AgentControlListen, rt.agentControlHandler, rt.agentControlTLS.Config(),
			rt.agentControlTLS.ConnContext, rt.agentControlTLS.ConnState)
	}
	controlPlaneApp.SetAgentControlTunnel(rt.agentTunnel, rt.agentTunnelHandler, rt.agentControlTunnelTLS.Config(),
		rt.agentControlTunnelTLS.ConnContext, rt.agentControlTunnelTLS.ConnState)
	controlPlaneApp.SetPKIMaintainer(rt.pkiMaintainer)
	controlPlaneApp.SetCleanup(rt.cleanup)
	return controlPlaneApp, nil
}

func newControlPlaneRuntime(cfg config.Config, logger *log.Logger, bindDNSTokenResolver func(*service.PluginDNSTokenResolver)) (*controlPlaneRuntime, error) {
	if logger == nil {
		logger = log.Default()
	}
	if err := cfg.ValidateAgentControl(); err != nil {
		return nil, err
	}
	serviceStore, err := openRuntimeStore(cfg)
	if err != nil {
		return nil, err
	}
	migrationState, err := serviceStore.LoadPKITransportMigration(context.Background())
	if err != nil {
		_ = serviceStore.Close()
		return nil, err
	}
	var transportPolicy *pkicrypto.TransportPolicy
	if migrationState.StrictCommittedAt != nil {
		transportPolicy, err = pkicrypto.NewCommittedStrictTransportPolicy(cfg.DataDir)
	} else {
		transportPolicy, err = pkicrypto.NewTransportPolicy(cfg.DataDir, cfg.ControlTransportMode, false)
	}
	if err != nil {
		_ = serviceStore.Close()
		return nil, err
	}
	if migrationState.StrictCommittedAt != nil {
		if markerErr := transportPolicy.PromoteCommittedStrict(); markerErr != nil {
			logger.Printf("[agent-control] strict mode restored from database, local marker will be retried: %v", markerErr)
		}
	}
	cfg.ControlTransportMode = transportPolicy.Mode()
	cfg.ControlTransportPolicy = transportPolicy
	rpcProcessHost, err := pluginhost.New(filepath.Join(cfg.DataDir, "plugins", "rpc-runtime"), nil, pluginhost.GRPCDialer{}, logger.Writer(), cfg.ControlTransportMode)
	if err != nil {
		_ = serviceStore.Close()
		return nil, err
	}
	rpcProcessHost.SetTransportPolicy(transportPolicy)
	rpcRuntimeHost, err := service.NewPluginRuntimeHost(rpcProcessHost, serviceStore)
	if err != nil {
		_ = rpcProcessHost.Close(context.Background())
		_ = serviceStore.Close()
		return nil, err
	}
	dnsTokenResolver := service.NewPluginDNSTokenResolver(rpcProcessHost, cfg.DDNS.Token)
	if bindDNSTokenResolver != nil {
		bindDNSTokenResolver(dnsTokenResolver)
	}

	systemSvc := service.NewSystemService(cfg, serviceStore)
	agentSvc := service.NewAgentService(cfg, serviceStore)
	trafficCfg, err := service.NewTrafficServiceConfig(cfg.TrafficStatsEnabled, cfg.Timezone)
	if err != nil {
		_ = serviceStore.Close()
		return nil, err
	}
	trafficSvc := service.NewTrafficService(trafficCfg, serviceStore)
	agentSvc.SetTrafficService(trafficSvc)
	ddnsSvc := service.NewDDNSService(cfg, serviceStore, nil, nil)
	ddnsSvc.SetTokenResolver(dnsTokenResolver.Resolve, dnsTokenResolver.Ready)
	ddnsSvc.SetRecordProvider(dnsTokenResolver)
	agentSvc.SetDDNSReconciler(ddnsSvc)
	revisionReconciler := service.NewRevisionReconciler(agentSvc.RevisionAPI(), logger)
	dnsProviderReady := func() bool {
		return cfg.ManagedDNSCertificatesEnabled && dnsTokenResolver.Ready()
	}
	httpEntries := service.NewServiceHTTPRuleAPI(cfg, serviceStore)
	httpEntries.SetDNSCredentialResolver(dnsTokenResolver.ResolveCredential)
	httpEntries.SetDNSTokenProviderReady(dnsProviderReady)
	versionSvc := service.NewVersionPolicyService(serviceStore)
	egressSvc := service.NewEgressProfileServiceWithConfig(cfg, serviceStore)
	relaySvc := service.NewRelayListenerService(cfg, serviceStore)
	certSvc := service.NewCertificateServiceWithDNSProvider(cfg, serviceStore, dnsTokenResolver)
	taskSvc := service.NewTaskService(service.TaskServiceConfig{})
	pkiProxy := service.NewDegradedPKIService(service.ErrPKIRuntimeUnavailable)
	pkiSupervisor := newControlPlanePKISupervisor(cfg, serviceStore, taskSvc, relaySvc, pkiProxy, logger)
	startupPKICtx, cancelStartupPKI := context.WithTimeout(context.Background(), controlPlanePKIStartupWait)
	pkiErr := pkiSupervisor.Bootstrap(startupPKICtx)
	cancelStartupPKI()
	if pkiErr != nil {
		logger.Printf("[pki] runtime unavailable (Agent control mode %q): %v", cfg.ControlTransportMode, pkiErr)
	}
	var agentControlTLS *service.AgentControlTLS
	if cfg.AgentControlListen != "" {
		agentControlTLS = service.NewAgentControlTLS(cfg.ControlTransportMode, cfg.AgentControlHostname, serviceStore, pkiSupervisor)
		agentControlTLS.SetTransportPolicy(transportPolicy)
	}
	agentControlTunnelTLS := service.NewAgentControlTunnelTLS(transportPolicy, serviceStore, pkiSupervisor)
	agentSvc.SetPKIController(pkiProxy)
	agentSvc.SetPKIAgentRevoker(pkiProxy.RevokeAgentForDeletion)
	relaySvc.SetPKIListenerRevoker(pkiProxy.RevokeListenerForConfigChange)
	var pkiHTTPService httpapi.PKIService = pkiProxy

	var runtimeStore *storage.GormStore
	var alertSvc *service.AlertService
	var telegramSvc *service.TelegramBotService
	var serviceReconciler *service.ServiceReconciler
	var bandwidthRefresher *service.TrafficBandwidthRefresher
	closeServices := func() error {
		service.SetDefaultCertificateAlertEmitter(nil)
		var telegramErr error
		if telegramSvc != nil {
			telegramErr = telegramSvc.Close()
		}
		var alertErr error
		if alertSvc != nil {
			alertErr = alertSvc.Close()
		}
		revisionReconciler.Close()
		if serviceReconciler != nil {
			_ = serviceReconciler.Close()
		}
		if bandwidthRefresher != nil {
			_ = bandwidthRefresher.Close()
		}
		ddnsSvc.Close()
		pkiErr := pkiSupervisor.Close()
		taskErr := taskSvc.Close()
		var runtimeErr error
		if runtimeStore != nil {
			runtimeErr = runtimeStore.Close()
		}
		rpcErr := closeRuntimeWithRetry(rpcRuntimeHost)
		storeErr := serviceStore.Close()
		return errors.Join(telegramErr, alertErr, pkiErr, taskErr, runtimeErr, rpcErr, storeErr)
	}

	var accessManager *authz.Manager
	var secretVault *secrets.Vault
	if serviceStore.SecurityStoreAvailable() {
		accessManager = authz.NewManager(serviceStore, authz.Options{})
		if err := accessManager.EnsureDefaults(context.Background()); err != nil {
			_ = closeServices()
			return nil, fmt.Errorf("bootstrap access control: %w", err)
		}
		if keyring, keyErr := secrets.KeyringFromConfig(cfg.VaultMasterKey, cfg.PanelToken); keyErr == nil {
			vault, vaultErr := secrets.NewVault(serviceStore, keyring)
			if vaultErr != nil {
				_ = closeServices()
				return nil, fmt.Errorf("initialize secret vault: %w", vaultErr)
			}
			if _, migrateErr := vault.MigrateToCurrentKey(context.Background()); migrateErr != nil {
				_ = closeServices()
				return nil, fmt.Errorf("migrate secret vault key: %w", migrateErr)
			}
			secretVault = vault
		} else if !errors.Is(keyErr, secrets.ErrKeyNotConfigured) {
			_ = closeServices()
			return nil, fmt.Errorf("load secret vault key: %w", keyErr)
		}
	}

	alertSvc = service.NewAlertService(serviceStore, secretVault, service.AlertServiceOptions{
		Timezone:     cfg.Timezone,
		Agents:       agentSvc,
		Certificates: certSvc,
		PKI:          pkiProxy,
		Logger:       logger,
	})
	trafficSvc.SetAlertEmitter(alertSvc)
	agentSvc.SetAlertEmitter(alertSvc)
	certSvc.SetAlertEmitter(alertSvc)
	service.SetDefaultCertificateAlertEmitter(alertSvc)

	var runLocalAgent func(context.Context) error
	migrationOptions := service.ControlMigrationOptions{
		Store: serviceStore, Policy: transportPolicy, Runtime: pkiSupervisor.migrationRuntime, Signer: pkiSupervisor,
		LocalID: cfg.LocalAgentID, LocalEnabled: cfg.EnableLocalAgent, Interval: controlPlaneControlMigrationInterval(), Logger: logger,
		HostReadiness:     rpcProcessHost.StrictRPCReadiness,
		LockHostReadiness: rpcProcessHost.LockStrictRPCReadiness,
		ActivateHost:      rpcProcessHost.ActivateStrictRPC,
		FenceControl: func() {
			agentControlTunnelTLS.FenceCompatibility()
			if agentControlTLS != nil {
				agentControlTLS.FenceCompatibility()
			}
		},
	}
	var bindLocalPluginSecrets func(httpapi.AgentPluginSecretService) error
	if cfg.EnableLocalAgent {
		runtimeStore, err = openRuntimeStore(cfg)
		if err != nil {
			_ = closeServices()
			return nil, err
		}
		runtime, runtimeErr := newLocalAgentRuntime(cfg, runtimeStore)
		if runtimeErr != nil {
			_ = closeServices()
			return nil, runtimeErr
		}
		if runtimeErr := runtime.ConfigureTunnelPKI(pkiProxy); runtimeErr != nil {
			_ = closeServices()
			return nil, runtimeErr
		}
		if runtimeWithSource, ok := runtime.(interface{ SyncSource() *localagent.SyncSource }); ok {
			runtimeWithSource.SyncSource().SetTrafficService(cfg.TrafficStatsEnabled, trafficSvc)
			runtimeWithSource.SyncSource().SetDDNSReconciler(ddnsSvc.ReconcileAfterHeartbeat)
			bindLocalPluginSecrets = localPluginSecretServiceBinding(runtimeWithSource.SyncSource())
		}
		if migrationRuntime, ok := runtime.(interface {
			ControlMigrationReadiness(context.Context, []storage.RelayListener) (service.AgentControlMigrationReport, error)
			ActivateStrictControlMigration(context.Context) error
		}); ok {
			migrationOptions.LocalReport = migrationRuntime.ControlMigrationReadiness
			migrationOptions.ActivateLocal = migrationRuntime.ActivateStrictControlMigration
		}
		revisionWorker, workerErr := localagent.NewRevisionWorker(cfg.LocalAgentID, agentSvc.RevisionAPI(), serviceStore, runtime)
		if workerErr != nil {
			_ = closeServices()
			return nil, workerErr
		}
		localTaskSession := localagent.NewLocalTaskSessionWithDiagnostics(cfg.LocalAgentID, taskSvc, serviceStore, runtime)
		if registerErr := localTaskSession.Register(); registerErr != nil {
			log.Printf("[local-agent] failed to register local task session: %v", registerErr)
		}
		runLocalAgent = func(ctx context.Context) error {
			return localagent.RunRevisionRuntime(ctx, runtime, revisionWorker)
		}
	}

	serviceCenter := service.NewServiceService(cfg, service.ServiceServiceDeps{
		Store:                 serviceStore,
		Agents:                agentSvc,
		Relays:                relaySvc,
		Certs:                 certSvc,
		Tasks:                 taskSvc,
		DNSTokenProviderReady: dnsProviderReady,
		DNSCredential:         dnsTokenResolver.ResolveCredential,
	})
	serviceReconciler = service.NewServiceReconciler(serviceCenter, serviceReconcileInterval, logger.Printf)
	telegramSvc = service.NewTelegramBotService(serviceStore, secretVault, service.TelegramBotServiceOptions{
		Timezone:      cfg.Timezone,
		AccessManager: accessManager,
		AuditStore:    serviceStore,
		Services:      serviceCenter,
		Agents:        agentSvc,
		Certificates:  certSvc,
		Tasks:         taskSvc,
		Alerts:        alertSvc,
		PanelToken:    cfg.PanelToken,
		Logger:        logger,
	})
	alertSvc.SetTelegramBotResolver(telegramSvc)
	controlMigration := service.NewControlMigration(migrationOptions, migrationState)
	var agentControlHandler, agentTunnelHandler http.Handler
	var agentTunnel *controltunnel.Listener
	handler, err := newHandlerWithDependencies(cfg, httpapi.Dependencies{
		SystemService:           systemSvc,
		AgentService:            agentSvc,
		ServiceService:          serviceCenter,
		HTTPEntries:             httpEntries,
		VersionPolicyService:    versionSvc,
		EgressProfileService:    egressSvc,
		AlertService:            alertSvc,
		TelegramBotService:      telegramSvc,
		RelayListenerService:    relaySvc,
		CertificateService:      certSvc,
		AccessManager:           accessManager,
		AuditStore:              serviceStore,
		SecretVault:             secretVault,
		BackupService:           service.NewBackupService(cfg, serviceStore),
		PKIService:              pkiHTTPService,
		AgentControlTLS:         agentControlTLS,
		BindAgentControlHandler: func(handler http.Handler) { agentControlHandler = handler },
		AgentControlTunnelTLS:   agentControlTunnelTLS,
		BindAgentControlTunnel: func(listener *controltunnel.Listener, handler http.Handler) {
			agentTunnel, agentTunnelHandler = listener, handler
			controlMigration.BindCapacity(listener.SetCapacity)
		},
		AgentControlTransportPolicy: transportPolicy,
		AgentControlLegacyContext:   controlMigration.LegacyContext(),
		AgentControlMigration:       controlMigration,
		TaskService:                 taskSvc,
		TrafficService:              trafficSvc,
		PluginRuntimeHost:           rpcRuntimeHost,
		BindPluginSecretService:     bindLocalPluginSecrets,
	})
	if err != nil {
		_ = closeServices()
		return nil, err
	}
	if agentControlTLS != nil && agentControlHandler == nil {
		_ = closeServices()
		return nil, errors.New("dedicated Agent control routes are unavailable")
	}
	closeApp := closeServices
	if cleanup, ok := handler.(interface{ Close() error }); ok {
		nextCloseApp := closeApp
		closeApp = func() error {
			handlerErr := cleanup.Close()
			restErr := nextCloseApp()
			return errors.Join(handlerErr, restErr)
		}
	}
	// Both background services are required in remote-only deployments too:
	// remote heartbeats feed DDNS and coordinator deadlines must advance even
	// when an agent disappears before its next pull.
	ddnsSvc.Start()
	revisionReconciler.Start()
	alertSvc.Start()
	telegramSvc.Start()
	serviceReconciler.Start()
	// Summary reads no longer refresh the resource-group bandwidth usage;
	// heartbeats and this job keep it current (stale contributions expire).
	if cfg.TrafficStatsEnabled {
		bandwidthRefresher = service.NewTrafficBandwidthRefresher(trafficSvc, service.DefaultTrafficBandwidthRefreshInterval, logger.Printf)
		bandwidthRefresher.Start()
	}

	if agentControlHandler != nil {
		logger.Printf("[agent-control] TLS listener %s (%s), mode %s", cfg.AgentControlListen, cfg.AgentControlHostname, cfg.ControlTransportMode)
	}
	if agentTunnel == nil || agentTunnelHandler == nil {
		_ = closeApp()
		return nil, errors.New("Agent control tunnel routes are unavailable")
	}
	pkiMaintainer := func(ctx context.Context) error {
		runCtx, cancel := context.WithCancel(ctx)
		done := make(chan struct{})
		go func() {
			defer close(done)
			controlMigration.Run(runCtx)
		}()
		err := pkiSupervisor.Run(runCtx)
		cancel()
		<-done
		return err
	}
	return &controlPlaneRuntime{
		handler:               handler,
		runLocalAgent:         runLocalAgent,
		agentControlHandler:   agentControlHandler,
		agentControlTLS:       agentControlTLS,
		agentTunnel:           agentTunnel,
		agentTunnelHandler:    agentTunnelHandler,
		agentControlTunnelTLS: agentControlTunnelTLS,
		pkiMaintainer:         pkiMaintainer,
		cleanup: func() error {
			return errors.Join(agentTunnel.Close(), closeApp())
		},
	}, nil
}

func localPluginSecretServiceBinding(source *localagent.SyncSource) func(httpapi.AgentPluginSecretService) error {
	return func(service httpapi.AgentPluginSecretService) error {
		if source == nil || service == nil {
			return errors.New("production plugin secret service is unavailable")
		}
		source.SetPluginSecretSource(service)
		return nil
	}
}

type controlPlanePKIRuntime struct {
	service *service.InternalPKIService
	lease   *service.PKILeaseService
	vault   *service.PKIVault
	signer  service.PKIEnrollmentAuthoritySigner
}

type controlPlanePKIRuntimeFactory func(
	context.Context,
	config.Config,
	*storage.GormStore,
	*service.TaskService,
	service.PKIActivationFinalizer,
	*log.Logger,
	string,
) (controlPlanePKIRuntime, error)

var (
	newControlPlanePKIRuntimeFactory controlPlanePKIRuntimeFactory = newControlPlanePKIRuntime
	controlPlanePKIStartupWait                                     = 5 * time.Second
	controlPlanePKIAttemptTimeout                                  = 10 * time.Second
	controlPlanePKIRetryInterval                                   = time.Second
)

type controlPlanePKIAttemptResult struct {
	runtime controlPlanePKIRuntime
	err     error
}

type controlPlanePKIAttempt struct {
	result <-chan controlPlanePKIAttemptResult
	cancel context.CancelFunc
}

// controlPlanePKISupervisor owns a stable proxy and exactly one bootstrap
// attempt at a time. Lease contention and bounded-startup timeouts therefore
// degrade only tunnel PKI; the existing HTTP listener can start immediately,
// while a follower keeps retrying and promotes in place after takeover.
type controlPlanePKISupervisor struct {
	cfg        config.Config
	store      *storage.GormStore
	tasks      *service.TaskService
	activation service.PKIActivationFinalizer
	proxy      *service.DegradedPKIService
	logger     *log.Logger
	instanceID string

	mu      sync.Mutex
	runtime *controlPlanePKIRuntime
	attempt *controlPlanePKIAttempt
	closed  bool
}

func newControlPlanePKISupervisor(
	cfg config.Config,
	store *storage.GormStore,
	tasks *service.TaskService,
	activation service.PKIActivationFinalizer,
	proxy *service.DegradedPKIService,
	logger *log.Logger,
) *controlPlanePKISupervisor {
	return &controlPlanePKISupervisor{
		cfg: cfg, store: store, tasks: tasks, activation: activation, proxy: proxy,
		logger: logger, instanceID: controlPlanePKIInstanceID(),
	}
}

func (s *controlPlanePKISupervisor) Bootstrap(ctx context.Context) error {
	attempt := s.startAttempt(ctx)
	if attempt == nil {
		return service.ErrPKIRuntimeUnavailable
	}
	select {
	case result := <-attempt.result:
		return s.completeAttempt(attempt, result)
	case <-ctx.Done():
		s.proxy.SetUnavailable(ctx.Err())
		return ctx.Err()
	}
}

func (s *controlPlanePKISupervisor) migrationRuntime() *service.InternalPKIService {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.runtime == nil {
		return nil
	}
	return s.runtime.service
}

func (s *controlPlanePKISupervisor) LoadSigner(ctx context.Context, authority storage.PKIAuthorityRow) (crypto.Signer, error) {
	s.mu.Lock()
	current := s.runtime
	s.mu.Unlock()
	if current == nil || current.signer == nil {
		return nil, service.ErrPKIRuntimeUnavailable
	}
	return current.signer.LoadSigner(ctx, authority)
}

func (s *controlPlanePKISupervisor) Run(ctx context.Context) error {
	for {
		s.mu.Lock()
		current := s.runtime
		closed := s.closed
		s.mu.Unlock()
		if closed {
			return context.Canceled
		}
		if current != nil {
			return maintainControlPlanePKILease(ctx, current.lease, current.service, s.logger)
		}
		attempt := s.startAttempt(ctx)
		if attempt == nil {
			return context.Canceled
		}
		select {
		case result := <-attempt.result:
			if err := s.completeAttempt(attempt, result); err == nil {
				continue
			}
		case <-ctx.Done():
			return ctx.Err()
		}
		timer := time.NewTimer(controlPlanePKIRetryInterval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

func (s *controlPlanePKISupervisor) startAttempt(parent context.Context) *controlPlanePKIAttempt {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	if s.attempt != nil {
		return s.attempt
	}
	attemptCtx, cancel := context.WithTimeout(parent, controlPlanePKIAttemptTimeout)
	results := make(chan controlPlanePKIAttemptResult, 1)
	attempt := &controlPlanePKIAttempt{result: results, cancel: cancel}
	s.attempt = attempt
	go func() {
		runtime, err := newControlPlanePKIRuntimeFactory(
			attemptCtx, s.cfg, s.store, s.tasks, s.activation, s.logger, s.instanceID,
		)
		cancel()
		results <- controlPlanePKIAttemptResult{runtime: runtime, err: err}
	}()
	return attempt
}

func (s *controlPlanePKISupervisor) completeAttempt(attempt *controlPlanePKIAttempt, result controlPlanePKIAttemptResult) error {
	s.mu.Lock()
	if s.attempt != attempt {
		s.mu.Unlock()
		_ = closeControlPlanePKIRuntime(result.runtime)
		return result.err
	}
	s.attempt = nil
	closed := s.closed
	if result.err == nil && !closed {
		runtime := result.runtime
		s.runtime = &runtime
	}
	s.mu.Unlock()
	if result.err != nil {
		s.proxy.SetUnavailable(result.err)
		if s.logger != nil {
			s.logger.Printf("[pki] bootstrap attempt failed; retrying in background: %v", result.err)
		}
		return result.err
	}
	if closed {
		return closeControlPlanePKIRuntime(result.runtime)
	}
	s.proxy.Promote(result.runtime.service)
	if s.logger != nil {
		s.logger.Printf("[pki] tunnel PKI runtime is ready")
	}
	return nil
}

func (s *controlPlanePKISupervisor) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	current := s.runtime
	s.runtime = nil
	attempt := s.attempt
	s.attempt = nil
	s.mu.Unlock()
	var attemptErr error
	if attempt != nil {
		attempt.cancel()
		select {
		case result := <-attempt.result:
			attemptErr = errors.Join(result.err, closeControlPlanePKIRuntime(result.runtime))
		case <-time.After(5 * time.Second):
			attemptErr = errors.New("PKI bootstrap attempt did not stop before cleanup")
		}
	}
	var runtimeErr error
	if current != nil {
		runtimeErr = closeControlPlanePKIRuntime(*current)
	}
	return errors.Join(attemptErr, runtimeErr)
}

func closeControlPlanePKIRuntime(runtime controlPlanePKIRuntime) error {
	var leaseErr error
	if runtime.lease != nil {
		releaseCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		leaseErr = runtime.lease.Relinquish(releaseCtx)
		cancel()
		if errors.Is(leaseErr, service.ErrPKILeaseNotHeld) {
			leaseErr = nil
		}
	}
	if runtime.vault != nil {
		runtime.vault.Close()
	}
	return leaseErr
}

func newControlPlanePKIRuntime(
	ctx context.Context,
	cfg config.Config,
	store *storage.GormStore,
	tasks *service.TaskService,
	activation service.PKIActivationFinalizer,
	logger *log.Logger,
	instanceID string,
) (controlPlanePKIRuntime, error) {
	_ = logger
	pkiClock := controlPlanePKIRuntimeClock
	vault, err := service.OpenPKIVault(service.PKIVaultConfig{DataRoot: cfg.DataDir, MasterKeyFile: cfg.PKIMasterKeyFile})
	if err != nil {
		return controlPlanePKIRuntime{}, err
	}
	var lease *service.PKILeaseService
	fail := func(err error) (controlPlanePKIRuntime, error) {
		if lease != nil {
			releaseCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			_ = lease.Relinquish(releaseCtx)
			cancel()
		}
		vault.Close()
		return controlPlanePKIRuntime{}, err
	}
	leaseRepository, err := service.NewGormPKILeaseRepository(store)
	if err != nil {
		return fail(err)
	}
	leaseOptions := service.PKILeaseServiceOptions{
		// The integration lifecycle clock may jump by hours. Lease fencing stays
		// on real/database time so those jumps cannot manufacture split-brain or
		// invalidate an otherwise live production lease.
		Repository: leaseRepository, InstanceID: instanceID, Clock: time.Now,
	}
	if ttl := controlPlanePKILeaseTTL(); ttl > 0 {
		leaseOptions.TTL = ttl
		if renew := ttl / 3; renew > 0 {
			leaseOptions.RenewInterval = renew
		} else {
			leaseOptions.RenewInterval = ttl / 2
		}
	}
	lease, err = service.NewPKILeaseService(leaseOptions)
	if err != nil {
		return fail(err)
	}
	vaultSigner, err := service.NewPKIVaultAuthoritySigner(vault)
	if err != nil {
		return fail(err)
	}
	leaseSigner, err := service.NewPKILeaseAuthoritySigner(lease, vaultSigner)
	if err != nil {
		return fail(err)
	}
	snapshotSigner, err := service.NewPKIVaultSecuritySnapshotSigner(service.PKIVaultSecuritySnapshotSignerOptions{
		StateSource: store, Signer: leaseSigner,
	})
	if err != nil {
		return fail(err)
	}
	if _, err := service.BootstrapInternalPKI(ctx, service.InternalPKIBootstrapOptions{
		Store: store, Vault: vault, Lease: lease, SnapshotSigner: snapshotSigner, Clock: pkiClock,
	}); err != nil {
		return fail(err)
	}
	tokens, err := service.NewPKITokenService(service.PKITokenServiceOptions{Store: store, LocalAgentID: cfg.LocalAgentID, Clock: pkiClock})
	if err != nil {
		return fail(err)
	}
	enrollment, err := service.NewPKIEnrollmentService(service.PKIEnrollmentServiceOptions{
		Store: store, Lease: lease, AuthoritySigner: leaseSigner, LocalAgentID: cfg.LocalAgentID, Clock: pkiClock,
	})
	if err != nil {
		return fail(err)
	}
	revocationRepository, err := service.NewGormPKIRevocationRepository(service.GormPKIRevocationRepositoryOptions{Store: store, Clock: pkiClock})
	if err != nil {
		return fail(err)
	}
	publisher, err := service.NewPKISecurityTaskPublisher(store, tasks)
	if err != nil {
		return fail(err)
	}
	closer, err := service.NewPKITaskSessionCloser(tasks)
	if err != nil {
		return fail(err)
	}
	revocation, err := service.NewPKIRevocationService(service.PKIRevocationServiceOptions{
		Repository: revocationRepository, Signer: snapshotSigner, Publisher: publisher, Closer: closer, Lease: lease, Clock: pkiClock,
	})
	if err != nil {
		return fail(err)
	}
	backupKeySource, err := service.NewPKIVaultBackupKeySource(vault)
	if err != nil {
		return fail(err)
	}
	restoreTarget, err := service.NewProductionPKIBackupRestoreTarget(service.PKIBackupRestoreTargetOptions{
		Store: store, Vault: vault, DataRoot: cfg.DataDir, MasterKeyFile: cfg.PKIMasterKeyFile,
		Clock: pkiClock, ActivationHooks: controlPlanePKIRestoreHooks(),
	})
	if err != nil {
		return fail(err)
	}
	canonicalPKI, err := store.LoadPKICanonicalState(ctx)
	if err != nil || canonicalPKI.Settings == nil {
		if err == nil {
			err = fmt.Errorf("%w: canonical PKI settings are unavailable", service.ErrPKILifecycleInvalid)
		}
		return fail(err)
	}
	authorityGenerator, err := service.NewPKIVaultAuthorityGenerator(service.PKIVaultAuthorityGeneratorOptions{
		Vault: vault, PKIDomainID: canonicalPKI.Settings.PKIDomainID,
		Clock: pkiClock, Lifetime: time.Duration(canonicalPKI.Settings.CALifetimeSeconds) * time.Second,
	})
	if err != nil {
		return fail(err)
	}
	relayRevisionController, ok := activation.(service.PKIEmergencyRelayRevisionController)
	if !ok {
		return fail(fmt.Errorf("%w: relay revision controller is unavailable", service.ErrPKILifecycleInvalid))
	}
	emergencyRelayGate, err := service.NewPKIEmergencyRevisionRelayGate(relayRevisionController)
	if err != nil {
		return fail(err)
	}
	authorityRuntime, err := service.NewPKIAuthorityRuntime(service.PKIAuthorityRuntimeOptions{
		Store: store, Lease: lease, Generator: authorityGenerator,
		SnapshotSigner: snapshotSigner, SnapshotPublisher: publisher,
		Tasks: tasks, KeyDestroyer: vault, RelayGate: emergencyRelayGate,
		Clock: pkiClock, HeartbeatInterval: controlPlanePKIAuthorityHeartbeatInterval(),
		DispatchRetryInterval: controlPlanePKIAuthorityDispatchRetryInterval(),
	})
	if err != nil {
		return fail(err)
	}
	backupService, err := service.NewPKIBackupService(service.PKIBackupServiceOptions{
		LeaseGate: lease, SnapshotSource: store, AuthorityKeySource: backupKeySource, RestoreTarget: restoreTarget,
		Clock: pkiClock,
	})
	if err != nil {
		return fail(err)
	}
	pkiService, err := service.NewInternalPKIService(service.InternalPKIServiceOptions{
		Store: store, Lease: lease, Tokens: tokens, Enrollment: enrollment,
		Revocation: revocation, SnapshotSigner: snapshotSigner, Tasks: tasks, Backup: backupService,
		Activation: activation, Authority: authorityRuntime, Clock: pkiClock,
	})
	if err != nil {
		return fail(err)
	}
	return controlPlanePKIRuntime{service: pkiService, lease: lease, vault: vault, signer: leaseSigner}, nil
}

func fenceExistingPKIListenerDeletion(
	store *storage.GormStore,
	relay interface {
		SetPKIListenerRevoker(func(context.Context, *storage.GormStore, string, int, string) (func(), error))
	},
	logger *log.Logger,
) {
	state, err := store.LoadPKICanonicalState(context.Background())
	if err == nil && state.Settings == nil {
		return
	}
	if err != nil && logger != nil {
		logger.Printf("[pki] canonical state cannot be inspected while runtime is unavailable; listener deletion is fenced: %v", err)
	}
	relay.SetPKIListenerRevoker(func(context.Context, *storage.GormStore, string, int, string) (func(), error) {
		return nil, fmt.Errorf("%w: internal PKI runtime is unavailable", service.ErrPKIEnrollmentAuthorityUnavailable)
	})
}

func controlPlanePKIInstanceID() string {
	hostname, err := os.Hostname()
	if err != nil || strings.TrimSpace(hostname) == "" {
		hostname = "control-plane"
	}
	return fmt.Sprintf("%s-%d-%d", hostname, os.Getpid(), time.Now().UTC().UnixNano())
}

func maintainControlPlanePKILease(
	ctx context.Context,
	lease *service.PKILeaseService,
	pkiService *service.InternalPKIService,
	logger *log.Logger,
) error {
	reconcileCtx, stopReconcile := context.WithCancel(ctx)
	defer stopReconcile()
	if pkiService != nil {
		go func() {
			ticker := time.NewTicker(5 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-reconcileCtx.Done():
					return
				case <-ticker.C:
					retryCtx, cancel := context.WithTimeout(reconcileCtx, 5*time.Second)
					err := pkiService.ReconcilePendingConvergence(retryCtx)
					cancel()
					if err != nil && !errors.Is(err, service.ErrPKILeaseNotHeld) && logger != nil {
						logger.Printf("[pki] durable convergence retry failed: %v", err)
					}
				}
			}
		}()
	}
	for {
		err := lease.Maintain(ctx)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if logger != nil {
			logger.Printf("[pki] lease unavailable; retrying while control protocol remains online: %v", err)
		}
		timer := time.NewTimer(10 * time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}
