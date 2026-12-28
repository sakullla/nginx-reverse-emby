package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/app"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/hotrestart"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/observability"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/plugins/dockerproxy"
)

// Set by the release workflow or the container builder. Local development
// binaries without a build label keep the configured registration version.
var agentVersion string

func loadAgentRuntimeConfig() (model.Config, error) {
	cfg, err := model.LoadFromEnv()
	if err == nil {
		cfg.CurrentVersion = runningAgentVersion(agentVersion, cfg.CurrentVersion, cfg.RuntimePackageSHA256)
	}
	return cfg, err
}

func runningAgentVersion(build, configured, digest string) string {
	switch version := strings.TrimSpace(build); version {
	case "":
		return configured
	case "dev":
		if len(digest) == 64 {
			return "build-" + digest[:12]
		}
		return version
	default:
		return version
	}
}

func main() {
	if strings.EqualFold(strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe"), "docker") && os.Getenv(dockerproxy.EndpointEnv) != "" {
		os.Exit(dockerproxy.RunCLI(context.Background(), os.Args[1:], os.Stdout, os.Stderr))
	}
	cleanupStaleOldBinary()

	opts, positionalArgs, parseErr := parseCLIArgs(os.Args[1:])
	if parseErr == nil && len(positionalArgs) == 0 && isWindowsService() {
		if err := runWindowsService(opts); err != nil {
			os.Exit(1)
		}
		return
	}

	observability.InstallProcessLogCapture(observability.DefaultProcessLogBuffer())
	if parseErr != nil {
		log.Fatal(parseErr)
	}
	if opts.envFile != "" {
		if err := loadEnvFile(opts.envFile); err != nil {
			log.Fatal(err)
		}
	}

	if len(positionalArgs) > 0 {
		switch positionalArgs[0] {
		case "status":
			if err := runStatusCommand(os.Stdout, opts, positionalArgs[1:]); err != nil {
				log.Fatal(err)
			}
			return
		case "logs":
			if err := runLogsCommand(os.Stdout, opts, positionalArgs[1:]); err != nil {
				log.Fatal(err)
			}
			return
		case "diagnose":
			if err := runDiagnoseCommand(os.Stdout, opts, positionalArgs[1:]); err != nil {
				log.Fatal(err)
			}
			return
		case "enroll-control":
			replacePending := len(positionalArgs) == 2 && positionalArgs[1] == "--reenroll"
			if len(positionalArgs) != 1 && !replacePending {
				log.Fatal("usage: nre-agent enroll-control [--reenroll]")
			}
			ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()
			if err := app.EnrollAgentControl(ctx, os.Stdin, os.Stdout, replacePending); err != nil {
				log.Fatal(err)
			}
			return
		}
	}
	cfg, err := loadAgentRuntimeConfig()
	if err != nil {
		log.Fatal(err)
	}
	if len(positionalArgs) == 1 && positionalArgs[0] == "check-control" {
		if err := app.CheckAgentControl(context.Background(), cfg); err != nil {
			log.Fatal(err)
		}
		return
	}

	child, isChild, err := hotrestart.OpenChildSessionFromEnvironment()
	if err != nil {
		log.Fatal(err)
	}
	if !isChild {
		startPprofServer()
	}

	runtimeApp, err := app.New(cfg)
	if err != nil {
		log.Fatal(err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if isChild {
		defer child.Close()
		if err := runtimeApp.RunHotRestartChild(ctx, child); err != nil {
			log.Fatal(err)
		}
		return
	}

	if err := runtimeApp.Run(ctx); err != nil {
		log.Fatal(err)
	}
}
