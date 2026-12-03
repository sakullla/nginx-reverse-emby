package app

import (
	"context"
	"crypto/tls"
	"errors"
	"log"
	"net"
	"net/http"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
)

type LocalAgentStarter func(context.Context) error

var ErrLocalAgentExitedUnexpectedly = errors.New("embedded local agent exited unexpectedly")

type App struct {
	server              *http.Server
	agentControlServer  *http.Server
	enableLocalAgent    bool
	startLocalAgent     LocalAgentStarter
	startPKIMaintenance LocalAgentStarter
	logger              *log.Logger
	cleanup             func() error
}

func New(cfg config.Config, handler http.Handler, logger *log.Logger, startLocalAgent LocalAgentStarter) *App {
	if logger == nil {
		logger = log.Default()
	}
	return &App{
		enableLocalAgent: cfg.EnableLocalAgent,
		startLocalAgent:  startLocalAgent,
		logger:           logger,
		server: &http.Server{
			Addr:     cfg.ListenAddr,
			Handler:  handler,
			ErrorLog: logger,
		},
	}
}

func (a *App) Run(ctx context.Context) (runErr error) {
	defer func() {
		if a.cleanup != nil {
			runErr = errors.Join(runErr, a.cleanup())
		}
	}()

	if ctx.Err() != nil {
		if a.enableLocalAgent && a.startLocalAgent != nil {
			err := a.startLocalAgent(ctx)
			if err == nil || errors.Is(err, context.Canceled) {
				return nil
			}
			return err
		}
		return nil
	}

	runCtx, cancelRun := context.WithCancel(ctx)
	defer cancelRun()
	serverContext := func(net.Listener) context.Context { return runCtx }
	a.server.BaseContext = serverContext
	var agentControlErrCh <-chan error
	if a.agentControlServer != nil {
		a.agentControlServer.BaseContext = serverContext
		agentControlErrCh = serveHTTP(a.agentControlServer, true)
	}

	pkiMaintenanceErrCh := make(chan error, 1)
	if a.startPKIMaintenance != nil {
		go func() {
			pkiMaintenanceErrCh <- a.startPKIMaintenance(runCtx)
		}()
		defer func() {
			cancelRun()
			select {
			case err := <-pkiMaintenanceErrCh:
				if err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
					a.logger.Printf("[pki] lease maintenance stopped: %v", err)
				}
			case <-time.After(5 * time.Second):
				a.logger.Printf("[pki] lease maintenance did not stop before cleanup")
			}
		}()
	}

	serverErrCh := serveHTTP(a.server, false)

	localEnabled := a.enableLocalAgent && a.startLocalAgent != nil
	localAgentErrCh := make(chan error, 1)
	if localEnabled {
		go func() {
			localAgentErrCh <- a.startLocalAgent(runCtx)
		}()
	}

	select {
	case <-ctx.Done():
		cancelRun()
		serverErr := errors.Join(shutdownServerAndWait(a.server, serverErrCh), shutdownServerAndWait(a.agentControlServer, agentControlErrCh))
		localErr := waitLocalAgent(localAgentErrCh, localEnabled)
		if serverErr != nil {
			return serverErr
		}
		if localErr == nil || errors.Is(localErr, context.Canceled) {
			return nil
		}
		return localErr
	case err := <-serverErrCh:
		cancelRun()
		err = errors.Join(err, shutdownServerAndWait(a.agentControlServer, agentControlErrCh))
		localErr := waitLocalAgent(localAgentErrCh, localEnabled)
		if err != nil {
			return err
		}
		if ctx.Err() == nil {
			if localErr != nil && !errors.Is(localErr, context.Canceled) {
				return localErr
			}
			return errors.New("http server exited unexpectedly")
		}
		if localErr == nil || errors.Is(localErr, context.Canceled) {
			return nil
		}
		return localErr
	case err := <-agentControlErrCh:
		cancelRun()
		panelErr := shutdownServerAndWait(a.server, serverErrCh)
		localErr := waitLocalAgent(localAgentErrCh, localEnabled)
		if errors.Is(localErr, context.Canceled) {
			localErr = nil
		}
		if err == nil && ctx.Err() == nil {
			err = errors.New("Agent control TLS server exited unexpectedly")
		}
		return errors.Join(err, panelErr, localErr)
	case err := <-localAgentErrCh:
		cancelRun()
		serverErr := errors.Join(shutdownServerAndWait(a.server, serverErrCh), shutdownServerAndWait(a.agentControlServer, agentControlErrCh))
		if serverErr != nil {
			return serverErr
		}
		if err == nil {
			return ErrLocalAgentExitedUnexpectedly
		}
		if errors.Is(err, context.Canceled) && ctx.Err() != nil {
			return nil
		}
		return err
	}
}

func (a *App) SetAgentControlServer(addr string, handler http.Handler, config *tls.Config,
	connContext func(context.Context, net.Conn) context.Context, connState func(net.Conn, http.ConnState)) {
	a.agentControlServer = &http.Server{
		Addr: addr, Handler: handler, TLSConfig: config, ErrorLog: a.logger,
		ReadHeaderTimeout: 10 * time.Second,
		ConnContext:       connContext, ConnState: connState,
	}
}

func serveHTTP(server *http.Server, useTLS bool) <-chan error {
	result := make(chan error, 1)
	go func() {
		start := server.ListenAndServe
		if useTLS {
			start = func() error { return server.ListenAndServeTLS("", "") }
		}
		err := start()
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		result <- err
	}()
	return result
}

func (a *App) SetCleanup(cleanup func() error) {
	a.cleanup = cleanup
}

// SetPKIMaintainer attaches PKI lease maintenance to the existing application
// lifetime. A lease failure is fail-closed for signing but never replaces or
// shuts down the control HTTP listener.
func (a *App) SetPKIMaintainer(maintainer LocalAgentStarter) {
	a.startPKIMaintenance = maintainer
}

func waitLocalAgent(localAgentErrCh <-chan error, enabled bool) error {
	if !enabled {
		return nil
	}
	return <-localAgentErrCh
}

func shutdownServerAndWait(server *http.Server, serverErrCh <-chan error) error {
	if server == nil {
		return nil
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return errors.Join(err, server.Close())
	}
	return <-serverErrCh
}
