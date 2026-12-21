package service

import (
	"context"
	"runtime"
	"strings"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

type SystemInfo struct {
	Role                          string
	Platform                      string
	ProcessPluginSandboxAvailable bool
	LocalApplyRuntime             string
	DefaultAgentID                string
	LocalAgentEnabled             bool
	ProxyHeadersGloballyDisabled  bool
	AppVersion                    string
	BuildTime                     string
	GoVersion                     string
	ProjectURL                    string
	DataDir                       string
	StartedAt                     time.Time
	OnlineAgents                  int
	TotalAgents                   int
	TrafficStatsEnabled           bool
	Timezone                      string
	ServiceCenterMigration        *storage.ServiceCenterMigrationRecord
}

func processPluginSandboxAvailableForPlatform(goos, goarch string) bool {
	if !strings.EqualFold(strings.TrimSpace(goos), "linux") {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(goarch)) {
	case "amd64", "arm64":
		return true
	default:
		return false
	}
}

type systemStore interface {
	ListAgents(ctx context.Context) ([]storage.AgentRow, error)
}

type serviceCenterMigrationRecordStore interface {
	LoadServiceCenterMigrationRecord(ctx context.Context) (storage.ServiceCenterMigrationRecord, bool, error)
}

type systemService struct {
	cfg       config.Config
	store     systemStore
	startedAt time.Time
}

func NewSystemService(cfg config.Config, store ...systemStore) systemService {
	svc := systemService{
		cfg:       cfg,
		startedAt: time.Now(),
	}
	if len(store) > 0 {
		svc.store = store[0]
	}
	return svc
}

func (s systemService) Info(ctx context.Context) SystemInfo {
	defaultAgentID := ""
	if s.cfg.EnableLocalAgent {
		defaultAgentID = s.cfg.LocalAgentID
	}

	info := SystemInfo{
		Role:                          "master",
		Platform:                      runtime.GOOS + "-" + runtime.GOARCH,
		ProcessPluginSandboxAvailable: processPluginSandboxAvailableForPlatform(runtime.GOOS, runtime.GOARCH),
		LocalApplyRuntime:             "go-agent",
		DefaultAgentID:                defaultAgentID,
		LocalAgentEnabled:             s.cfg.EnableLocalAgent,
		ProxyHeadersGloballyDisabled:  false,
		AppVersion:                    s.cfg.AppVersion,
		BuildTime:                     s.cfg.BuildTime,
		GoVersion:                     s.cfg.GoVersion,
		ProjectURL:                    s.cfg.ProjectURL,
		DataDir:                       s.cfg.DataDir,
		StartedAt:                     s.startedAt,
		TrafficStatsEnabled:           s.cfg.TrafficStatsEnabled,
		Timezone:                      s.cfg.Timezone,
	}

	if s.store != nil {
		agents, err := s.store.ListAgents(ctx)
		if err == nil {
			info.TotalAgents = len(agents)
			onlineThreshold := time.Now().Add(-s.cfg.HeartbeatInterval * 2)
			for _, a := range agents {
				if a.LastSeenAt != "" {
					lastSeen, err := time.Parse(time.RFC3339, a.LastSeenAt)
					if err == nil && lastSeen.After(onlineThreshold) {
						info.OnlineAgents++
					}
				}
			}
		}
		if migrationStore, ok := s.store.(serviceCenterMigrationRecordStore); ok {
			record, marked, err := migrationStore.LoadServiceCenterMigrationRecord(ctx)
			if err == nil && marked {
				recordCopy := record
				info.ServiceCenterMigration = &recordCopy
			}
		}
	}

	return info
}
