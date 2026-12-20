package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	stdruntime "runtime"
	"strings"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/core"
)

const installExecutableEnvKey = "NRE_AGENT_INSTALL_EXECUTABLE"

func (a *App) RestartRequested() bool {
	return a != nil && a.restartRequested.Load()
}

func (a *App) packageReplacementExec() core.ExecFunc {
	if stdruntime.GOOS == "windows" {
		return a.coldRestartReplacement
	}
	return a.hotRestartReplacement
}

func (a *App) coldRestartReplacement(_ context.Context, binary string, argv, env []string) error {
	if a == nil {
		return errors.New("cold restart app is required")
	}
	if a.coldRestart == nil {
		return errors.New("cold restart handler is required")
	}
	a.stopTaskClient()
	if err := a.closeDataPlaneRuntimes(); err != nil {
		log.Printf("[agent] cold restart runtime cleanup ended with error: %v", err)
	}
	if err := a.coldRestart(binary, argv, env); err != nil {
		return fmt.Errorf("cold restart agent process: %w", err)
	}
	return core.ErrRestartRequested
}

func resolveWindowsRestartBinary(binary string, env []string) string {
	const prefix = installExecutableEnvKey + "="
	for i := len(env) - 1; i >= 0; i-- {
		if strings.HasPrefix(env[i], prefix) {
			candidate := strings.TrimSpace(strings.TrimPrefix(env[i], prefix))
			if candidate != "" {
				if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
					return candidate
				}
			}
			break
		}
	}
	return strings.TrimSpace(binary)
}
