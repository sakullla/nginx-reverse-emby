package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/app"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/hotrestart"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/observability"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/plugins/dockerproxy"
)

func main() {
	if filepath.Base(os.Args[0]) == "docker" && os.Getenv(dockerproxy.EndpointEnv) != "" {
		os.Exit(dockerproxy.RunCLI(context.Background(), os.Args[1:], os.Stdout, os.Stderr))
	}
	observability.InstallProcessLogCapture(observability.DefaultProcessLogBuffer())
	if len(os.Args) > 1 && os.Args[1] == "enroll-control" {
		replacePending := len(os.Args) == 3 && os.Args[2] == "--reenroll"
		if len(os.Args) != 2 && !replacePending {
			log.Fatal("usage: nre-agent enroll-control [--reenroll]")
		}
		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
		defer stop()
		if err := app.EnrollAgentControl(ctx, os.Stdin, os.Stdout, replacePending); err != nil {
			log.Fatal(err)
		}
		return
	}
	cfg, err := model.LoadFromEnv()
	if err != nil {
		log.Fatal(err)
	}
	if len(os.Args) == 2 && os.Args[1] == "check-control" {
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
