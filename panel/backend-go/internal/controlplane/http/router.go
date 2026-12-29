package http

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/go-git/go-git/v5/plumbing/transport"
	githttp "github.com/go-git/go-git/v5/plumbing/transport/http"
	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/controltunnel"
	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/pkicrypto"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/coordinator"
	marketplacepkg "github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/marketplace"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/mcpserver"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/pluginhost"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/plugins"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/revision"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/secrets"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

type SystemService interface {
	Info(context.Context) service.SystemInfo
}

type AgentService interface {
	List(context.Context) ([]service.AgentSummary, error)
	Get(context.Context, string) (service.AgentSummary, error)
	GetByToken(context.Context, string) (service.AgentSummary, error)
	Register(context.Context, service.RegisterRequest, string) (service.AgentSummary, error)
	Update(context.Context, string, service.UpdateAgentRequest) (service.AgentSummary, error)
	Delete(context.Context, string) (service.AgentSummary, error)
	Stats(context.Context, string) (service.AgentStats, error)
	Apply(context.Context, string) (service.ApplyAgentResult, error)
	Heartbeat(context.Context, service.HeartbeatRequest, string) (service.HeartbeatReply, error)
	MonitorSnapshot(context.Context) (service.AgentMonitorSnapshot, error)
	SubscribeMonitorUpdates(context.Context) (<-chan service.AgentMonitorUpdate, func())
}

type TrafficService interface {
	GetPolicy(context.Context, string) (service.TrafficPolicy, error)
	UpdatePolicy(context.Context, string, service.TrafficPolicy) (service.TrafficPolicy, error)
	Summary(context.Context, string) (service.TrafficSummary, error)
	Trend(context.Context, service.TrafficTrendQuery) ([]service.TrafficTrendPoint, error)
	Calibrate(context.Context, string, service.TrafficCalibrationRequest) (service.TrafficSummary, error)
	Cleanup(context.Context, string) (service.TrafficCleanupResult, error)
	Overview(ctx context.Context, agentFilter string, granularity string, agentNames map[string]string) (service.TrafficOverviewResult, error)
	Aggregate(ctx context.Context, agentFilter string, granularity string, agentNames map[string]string) (service.TrafficAggregateResult, error)
}

type TaskService interface {
	CreateAndDispatch(service.TaskCreateRequest) (service.TaskRecord, error)
	Get(context.Context, string, string) (service.TaskRecord, error)
	RegisterSession(service.TaskSessionRegistration) error
	UnregisterSession(string, service.TaskSession)
	ApplyUpdate(context.Context, service.TaskUpdateInput) error
}

type VersionPolicyService interface {
	List(context.Context) ([]service.VersionPolicy, error)
	Create(context.Context, service.VersionPolicyInput) (service.VersionPolicy, error)
	Update(context.Context, string, service.VersionPolicyInput) (service.VersionPolicy, error)
	Delete(context.Context, string) (service.VersionPolicy, error)
}

type EgressProfileService interface {
	List(context.Context) ([]service.EgressProfile, error)
	Get(context.Context, int) (service.EgressProfile, error)
	Create(context.Context, service.EgressProfileInput) (service.EgressProfile, error)
	Update(context.Context, int, service.EgressProfileInput) (service.EgressProfile, error)
	Delete(context.Context, int) (service.EgressProfile, error)
}

type AlertService interface {
	ListChannels(context.Context) ([]service.AlertChannel, error)
	GetChannel(context.Context, string) (service.AlertChannel, error)
	CreateChannel(context.Context, service.AlertChannelInput) (service.AlertChannel, error)
	UpdateChannel(context.Context, string, service.AlertChannelInput) (service.AlertChannel, error)
	DeleteChannel(context.Context, string) error
	TestChannel(context.Context, string) (service.AlertDelivery, error)
	TestChannelDraft(context.Context, service.AlertChannelTestInput) (service.AlertDelivery, error)
	ListRules(context.Context) ([]service.AlertRule, error)
	GetRule(context.Context, string) (service.AlertRule, error)
	CreateRule(context.Context, service.AlertRuleInput) (service.AlertRule, error)
	UpdateRule(context.Context, string, service.AlertRuleInput) (service.AlertRule, error)
	DeleteRule(context.Context, string) error
	TestRule(context.Context, string) (service.AlertRuleTestResult, error)
	ListDeliveries(context.Context, service.AlertDeliveryQuery) ([]service.AlertDelivery, error)
	QueryDeliveries(context.Context, service.AlertDeliveryQuery) (service.AlertDeliveryPage, error)
	GetDelivery(context.Context, uint64) (service.AlertDelivery, error)
	RetryDelivery(context.Context, uint64) (service.AlertDelivery, error)
	ClearDeliveries(context.Context) (int64, error)
	GetMute(context.Context) (service.AlertMuteState, error)
	SetMute(context.Context, service.AlertMuteInput) (service.AlertMuteState, error)
	ClearMute(context.Context) (service.AlertMuteState, error)
}

type RelayListenerService interface {
	List(context.Context, string) ([]service.RelayListener, error)
	ListPage(context.Context, service.ListQuery) ([]service.RelayListener, service.PageMeta, error)
	// ListFiltered returns every filtered, sorted listener without paging.
	ListFiltered(context.Context, service.ListQuery) ([]service.RelayListener, error)
	Create(context.Context, string, service.RelayListenerInput) (service.RelayListener, error)
	Update(context.Context, string, int, service.RelayListenerInput) (service.RelayListener, error)
	Delete(context.Context, string, int) (service.RelayListener, error)
}

type CertificateService interface {
	List(context.Context, string) ([]service.ManagedCertificate, error)
	ListPage(context.Context, service.ListQuery) ([]service.ManagedCertificate, service.PageMeta, error)
	// ListFiltered returns every filtered, sorted certificate without paging.
	ListFiltered(context.Context, service.ListQuery) ([]service.ManagedCertificate, error)
	Create(context.Context, string, service.ManagedCertificateInput) (service.ManagedCertificate, error)
	Update(context.Context, string, int, service.ManagedCertificateInput) (service.ManagedCertificate, error)
	Delete(context.Context, string, int) (service.ManagedCertificate, error)
	Issue(context.Context, string, int) (service.ManagedCertificate, error)
}

type BackupService interface {
	Export(context.Context) ([]byte, string, error)
	ExportSelective(context.Context, service.BackupExportOptions) ([]byte, string, error)
	Import(context.Context, []byte) (service.BackupImportResult, error)
	ResourceCounts(context.Context) (service.BackupCounts, error)
	Preview(context.Context, []byte) (service.BackupImportResult, error)
}

type PKIService interface {
	service.PKIAPIService
}

type RevisionService interface {
	GetOperationStatus(context.Context, string) (service.OperationStatus, error)
	DismissOperation(context.Context, string) (service.OperationStatus, error)
	GetAgentRevisionStatus(context.Context, string, int64) (service.AgentRevisionStatus, error)
	Retry(context.Context, string, int64) (service.AgentRevisionStatus, error)
	Rollback(context.Context, string) (service.OperationStatus, error)
	ListEvents(context.Context, service.RevisionEventQuery) (service.RevisionEventPage, error)
	PullRemoteRevision(context.Context, string) (service.RemoteRevisionPull, error)
	StartRemoteRevision(context.Context, string, service.RemoteRevisionStart) (service.AgentRevisionStatus, error)
	ReportRemoteRevision(context.Context, string, service.RemoteRevisionReport) (service.AgentRevisionStatus, error)
	SaveMutationResponse(context.Context, string, string, string, []byte) error
	LoadMutationResponse(context.Context, string, string, string) (map[string]any, bool, error)
	LoadMutationResponseByKey(context.Context, string, string) (map[string]any, bool, error)
}

type MarketplaceAPI interface {
	ListSources(context.Context) ([]marketplacepkg.Source, error)
	Source(context.Context, string) (marketplacepkg.Source, error)
	CurrentCatalog(context.Context, string) (service.MarketplaceCatalog, error)
	AddCustomSource(context.Context, string, string, string, string, string, time.Duration, marketplacepkg.SourceSigner) (marketplacepkg.Source, error)
	AddGitRepositorySource(context.Context, string, string, string, string, string, string, string, time.Duration, marketplacepkg.SourceSigner) (marketplacepkg.Source, error)
	UpdateGitRepositorySource(context.Context, marketplacepkg.Source, uint64) (marketplacepkg.Source, error)
	DeleteSource(context.Context, string) error
	Refresh(context.Context, string) (marketplacepkg.Snapshot, error)
	ResolvePackage(context.Context, string, string, string, string) (service.PluginPackageCandidate, error)
	AuditSourceFailure(context.Context, string, string, string) error
}

type PluginAPI interface {
	List(context.Context) ([]service.PluginSummary, error)
	Detail(context.Context, string) (service.PluginDetail, error)
	PackageDetail(context.Context, service.PluginPackageCandidate, string) (service.PluginPackageDetail, error)
	InstallMutation(context.Context, service.PluginInstallRequest) (service.PluginSummary, error)
	EnableMutation(context.Context, string, string) (service.PluginSummary, error)
	DisableMutation(context.Context, string, string) (service.PluginSummary, error)
	ConfigureMutation(context.Context, service.PluginConfigureRequest) (service.PluginInstanceDetail, error)
	DeleteInstanceMutation(context.Context, service.PluginDeleteInstanceRequest) error
	UpgradeMutation(context.Context, service.PluginUpgradeRequest) (service.PluginSummary, error)
	RollbackMutation(context.Context, service.PluginRollbackRequest) (service.PluginSummary, error)
	Uninstall(context.Context, service.PluginUninstallRequest) error
	Operations(context.Context, string) ([]service.PluginOperationDetail, error)
}

type PluginPublishAPI interface {
	PublishMutation(context.Context, service.PluginConfigureRequest, string, int) (service.PluginInstanceDetail, service.HTTPRule, error)
	UnpublishMutation(context.Context, service.PluginUnpublishRequest) (service.PluginInstanceDetail, service.HTTPRule, error)
}

type PluginUICatalogAPI interface {
	DeclaredUIRoutes(context.Context) ([]pluginhost.UIRoute, error)
	OpenUIAsset(context.Context, string, string) (string, []byte, error)
}

type AgentPluginArtifactService interface {
	ResolveAgentPluginArtifact(context.Context, string, int64, string, string, storage.ArtifactPrefix) (service.AgentPluginArtifact, error)
}

type AgentPluginSecretService interface {
	RedeemAgentPluginSecrets(context.Context, string, service.PluginSecretRedemptionRequest) (service.PluginSecretRedemptionResponse, error)
}

type PluginCapabilityAPI interface {
	InvokeDynamicAction(context.Context, service.PluginDynamicActionRequest) (service.PluginDynamicActionResult, error)
}

type HTTPBackendProviderAPI interface {
	ListHTTPBackendProvidersForActor(context.Context, string, authz.Actor) ([]service.HTTPBackendProvider, error)
	HTTPBackendProviderForActor(context.Context, string, string, string, authz.Actor) (service.HTTPBackendProvider, error)
}

type AuditEventStore interface {
	AppendAuditEvent(context.Context, storage.AuditEventRow) error
	QueryAuditEvents(context.Context, storage.AuditEventFilter) (storage.AuditEventPage, error)
}

type Dependencies struct {
	Config        config.Config
	SystemService SystemService
	AgentService  AgentService
	// ServiceService is the service center behind /services.
	ServiceService ServiceCenterAPI
	// HTTPEntries is the rule-shaped read view of web service entries used
	// by plugin projections; it defaults to the services-backed API.
	HTTPEntries                  HTTPEntryReader
	VersionPolicyService         VersionPolicyService
	EgressProfileService         EgressProfileService
	AlertService                 AlertService
	TelegramBotService           TelegramBotAPI
	RelayListenerService         RelayListenerService
	CertificateService           CertificateService
	TaskService                  TaskService
	BackupService                BackupService
	PKIService                   PKIService
	AgentControlTLS              *service.AgentControlTLS
	BindAgentControlHandler      func(http.Handler)
	AgentControlTunnelTLS        *service.AgentControlTLS
	BindAgentControlTunnel       func(*controltunnel.Listener, http.Handler)
	AgentControlTransportPolicy  *pkicrypto.TransportPolicy
	AgentControlLegacyContext    context.Context
	AgentControlMigration        *service.ControlMigration
	TrafficService               TrafficService
	RevisionService              RevisionService
	MarketplaceService           MarketplaceAPI
	PluginService                PluginAPI
	PluginArtifactService        AgentPluginArtifactService
	DatasetService               *service.DatasetService
	PluginSecretService          AgentPluginSecretService
	BindPluginSecretService      func(AgentPluginSecretService) error
	PluginCapabilityService      PluginCapabilityAPI
	PluginRuntimeHost            *service.PluginRuntimeHost
	mcp                          *mcpserver.Server
	AccessManager                *authz.Manager
	AuditStore                   AuditEventStore
	SecretVault                  *secrets.Vault
	MonitorStreamRefreshInterval time.Duration
	MonitorStreamMaxAge          time.Duration
	SetupCode                    string
	SetupLogger                  *log.Logger
	SetupNow                     func() time.Time
	SetupMaxAttempts             int
	SetupAttemptWindow           time.Duration
	SetupOnComplete              func(context.Context, config.Config) (http.Handler, error)
	cleanup                      func() error
}

var openConfiguredStore = storage.NewConfiguredStore

type legacyRuleListService interface {
	ListHTTPRules(context.Context, string) ([]service.HTTPRule, error)
}

// agentHTTPEntryAdapter serves the read-only HTTP entry view from an agent
// service that lists runtime HTTP entries.
type agentHTTPEntryAdapter struct {
	agent legacyRuleListService
}

type unavailableBackupService struct{}

type unavailableTrafficService struct{}

type unavailableEgressProfileService struct{}

type unavailableAlertService struct{}

func (unavailableAlertService) ListChannels(context.Context) ([]service.AlertChannel, error) {
	return nil, fmt.Errorf("alert service unavailable")
}

func (unavailableAlertService) GetChannel(context.Context, string) (service.AlertChannel, error) {
	return service.AlertChannel{}, fmt.Errorf("alert service unavailable")
}

func (unavailableAlertService) CreateChannel(context.Context, service.AlertChannelInput) (service.AlertChannel, error) {
	return service.AlertChannel{}, fmt.Errorf("alert service unavailable")
}

func (unavailableAlertService) UpdateChannel(context.Context, string, service.AlertChannelInput) (service.AlertChannel, error) {
	return service.AlertChannel{}, fmt.Errorf("alert service unavailable")
}

func (unavailableAlertService) DeleteChannel(context.Context, string) error {
	return fmt.Errorf("alert service unavailable")
}

func (unavailableAlertService) TestChannel(context.Context, string) (service.AlertDelivery, error) {
	return service.AlertDelivery{}, fmt.Errorf("alert service unavailable")
}

func (unavailableAlertService) TestChannelDraft(context.Context, service.AlertChannelTestInput) (service.AlertDelivery, error) {
	return service.AlertDelivery{}, fmt.Errorf("alert service unavailable")
}

func (unavailableAlertService) ListRules(context.Context) ([]service.AlertRule, error) {
	return nil, fmt.Errorf("alert service unavailable")
}

func (unavailableAlertService) GetRule(context.Context, string) (service.AlertRule, error) {
	return service.AlertRule{}, fmt.Errorf("alert service unavailable")
}

func (unavailableAlertService) CreateRule(context.Context, service.AlertRuleInput) (service.AlertRule, error) {
	return service.AlertRule{}, fmt.Errorf("alert service unavailable")
}

func (unavailableAlertService) UpdateRule(context.Context, string, service.AlertRuleInput) (service.AlertRule, error) {
	return service.AlertRule{}, fmt.Errorf("alert service unavailable")
}

func (unavailableAlertService) DeleteRule(context.Context, string) error {
	return fmt.Errorf("alert service unavailable")
}

func (unavailableAlertService) TestRule(context.Context, string) (service.AlertRuleTestResult, error) {
	return service.AlertRuleTestResult{}, fmt.Errorf("alert service unavailable")
}

func (unavailableAlertService) ListDeliveries(context.Context, service.AlertDeliveryQuery) ([]service.AlertDelivery, error) {
	return nil, fmt.Errorf("alert service unavailable")
}

func (unavailableAlertService) QueryDeliveries(context.Context, service.AlertDeliveryQuery) (service.AlertDeliveryPage, error) {
	return service.AlertDeliveryPage{}, fmt.Errorf("alert service unavailable")
}

func (unavailableAlertService) GetDelivery(context.Context, uint64) (service.AlertDelivery, error) {
	return service.AlertDelivery{}, fmt.Errorf("alert service unavailable")
}

func (unavailableAlertService) RetryDelivery(context.Context, uint64) (service.AlertDelivery, error) {
	return service.AlertDelivery{}, fmt.Errorf("alert service unavailable")
}

func (unavailableAlertService) ClearDeliveries(context.Context) (int64, error) {
	return 0, fmt.Errorf("alert service unavailable")
}

func (unavailableAlertService) GetMute(context.Context) (service.AlertMuteState, error) {
	return service.AlertMuteState{}, fmt.Errorf("alert service unavailable")
}

func (unavailableAlertService) SetMute(context.Context, service.AlertMuteInput) (service.AlertMuteState, error) {
	return service.AlertMuteState{}, fmt.Errorf("alert service unavailable")
}

func (unavailableAlertService) ClearMute(context.Context) (service.AlertMuteState, error) {
	return service.AlertMuteState{}, fmt.Errorf("alert service unavailable")
}

func (unavailableBackupService) Export(context.Context) ([]byte, string, error) {
	return nil, "", fmt.Errorf("backup service unavailable")
}

func (unavailableBackupService) ExportSelective(context.Context, service.BackupExportOptions) ([]byte, string, error) {
	return nil, "", fmt.Errorf("backup service unavailable")
}

func (unavailableBackupService) Import(context.Context, []byte) (service.BackupImportResult, error) {
	return service.BackupImportResult{}, fmt.Errorf("backup service unavailable")
}

func (unavailableBackupService) ResourceCounts(context.Context) (service.BackupCounts, error) {
	return service.BackupCounts{}, fmt.Errorf("backup service unavailable")
}

func (unavailableBackupService) Preview(context.Context, []byte) (service.BackupImportResult, error) {
	return service.BackupImportResult{}, fmt.Errorf("backup service unavailable")
}

func (unavailableTrafficService) GetPolicy(context.Context, string) (service.TrafficPolicy, error) {
	return service.TrafficPolicy{}, trafficStatsDisabledError()
}

func (unavailableTrafficService) UpdatePolicy(context.Context, string, service.TrafficPolicy) (service.TrafficPolicy, error) {
	return service.TrafficPolicy{}, trafficStatsDisabledError()
}

func (unavailableTrafficService) Summary(context.Context, string) (service.TrafficSummary, error) {
	return service.TrafficSummary{}, trafficStatsDisabledError()
}

func (unavailableTrafficService) Trend(context.Context, service.TrafficTrendQuery) ([]service.TrafficTrendPoint, error) {
	return nil, trafficStatsDisabledError()
}

func (unavailableTrafficService) Calibrate(context.Context, string, service.TrafficCalibrationRequest) (service.TrafficSummary, error) {
	return service.TrafficSummary{}, trafficStatsDisabledError()
}

func (unavailableTrafficService) Cleanup(context.Context, string) (service.TrafficCleanupResult, error) {
	return service.TrafficCleanupResult{}, trafficStatsDisabledError()
}

func (unavailableTrafficService) Overview(context.Context, string, string, map[string]string) (service.TrafficOverviewResult, error) {
	return service.TrafficOverviewResult{}, trafficStatsDisabledError()
}

func (unavailableTrafficService) Aggregate(context.Context, string, string, map[string]string) (service.TrafficAggregateResult, error) {
	return service.TrafficAggregateResult{}, trafficStatsDisabledError()
}

func trafficStatsDisabledError() error {
	return service.TrafficServiceError{Code: service.ErrCodeTrafficStatsDisabled, Err: service.ErrTrafficStatsDisabled}
}

func (unavailableEgressProfileService) List(context.Context) ([]service.EgressProfile, error) {
	return nil, fmt.Errorf("egress profile service unavailable")
}

func (unavailableEgressProfileService) Get(context.Context, int) (service.EgressProfile, error) {
	return service.EgressProfile{}, fmt.Errorf("egress profile service unavailable")
}

func (unavailableEgressProfileService) Create(context.Context, service.EgressProfileInput) (service.EgressProfile, error) {
	return service.EgressProfile{}, fmt.Errorf("egress profile service unavailable")
}

func (unavailableEgressProfileService) Update(context.Context, int, service.EgressProfileInput) (service.EgressProfile, error) {
	return service.EgressProfile{}, fmt.Errorf("egress profile service unavailable")
}

func (unavailableEgressProfileService) Delete(context.Context, int) (service.EgressProfile, error) {
	return service.EgressProfile{}, fmt.Errorf("egress profile service unavailable")
}

func (a agentHTTPEntryAdapter) List(ctx context.Context, agentID string) ([]service.HTTPRule, error) {
	return a.agent.ListHTTPRules(ctx, agentID)
}

func (a agentHTTPEntryAdapter) Get(ctx context.Context, agentID string, id int) (service.HTTPRule, error) {
	rules, err := a.agent.ListHTTPRules(ctx, agentID)
	if err != nil {
		return service.HTTPRule{}, err
	}
	for _, rule := range rules {
		if rule.ID == id {
			return rule, nil
		}
	}
	return service.HTTPRule{}, service.ErrRuleNotFound
}

func NewRouter(deps Dependencies) (http.Handler, error) {
	if deps.Config.SetupMode {
		return newSetupModeHandler(deps)
	}
	resolved, err := deps.withDefaults()
	if err != nil {
		return nil, err
	}
	if resolved.BindPluginSecretService != nil {
		if err := resolved.BindPluginSecretService(resolved.PluginSecretService); err != nil {
			if resolved.cleanup != nil {
				_ = resolved.cleanup()
			}
			return nil, fmt.Errorf("bind embedded plugin secret service: %w", err)
		}
	}

	if resolved.TelegramBotService != nil && resolved.AlertService != nil {
		if resolver, ok := resolved.TelegramBotService.(service.TelegramBotResolver); ok {
			if alertTarget, ok := resolved.AlertService.(interface {
				SetTelegramBotResolver(service.TelegramBotResolver)
			}); ok {
				alertTarget.SetTelegramBotResolver(resolver)
			}
		}
		if tgAlerts, ok := resolved.AlertService.(service.TelegramAlertAPI); ok {
			if tgTarget, ok := resolved.TelegramBotService.(interface {
				SetAlertAPI(service.TelegramAlertAPI)
			}); ok {
				tgTarget.SetAlertAPI(tgAlerts)
			}
		}
	}

	mux := http.NewServeMux()
	resolved.mountMCP(mux)
	mux.Handle("/healthz", http.HandlerFunc(resolved.handleHealth))
	agentControl := resolved.registerAgentControlRoutes(mux)
	for _, prefix := range []string{"/panel-api", "/api"} {
		mux.Handle(prefix+"/mcp/", resolved.requirePanelToken(http.HandlerFunc(resolved.handleMCPAdmin)))
		mux.Handle(prefix+"/health", http.HandlerFunc(resolved.handleHealth))
		mux.Handle(prefix+"/setup/status", http.HandlerFunc(handleSetupCompletedStatus))
		mux.Handle(prefix+"/setup/complete", http.HandlerFunc(handleSetupAlreadyCompleted))
		mux.Handle(prefix+"/auth/login", http.HandlerFunc(resolved.handleLogin))
		mux.Handle(prefix+"/auth/verify", http.HandlerFunc(resolved.handleVerify))
		mux.Handle(prefix+"/auth/me", resolved.requirePanelToken(http.HandlerFunc(resolved.handleMe)))
		mux.Handle(prefix+"/auth/logout", resolved.requirePanelToken(http.HandlerFunc(resolved.handleLogout)))
		mux.Handle(prefix+"/access/users", resolved.requirePanelToken(http.HandlerFunc(resolved.handleAccessUsers)))
		mux.Handle(prefix+"/access/users/{id}", resolved.requirePanelToken(http.HandlerFunc(resolved.handleAccessUser)))
		mux.Handle(prefix+"/access/users/{id}/password", resolved.requirePanelToken(http.HandlerFunc(resolved.handleAccessUserPassword)))
		mux.Handle(prefix+"/access/me/password", resolved.requirePanelToken(http.HandlerFunc(resolved.handleAccessMePassword)))
		mux.Handle(prefix+"/access/permissions", resolved.requirePanelToken(http.HandlerFunc(resolved.handleAccessPermissions)))
		mux.Handle(prefix+"/access/roles", resolved.requirePanelToken(http.HandlerFunc(resolved.handleAccessRoles)))
		mux.Handle(prefix+"/access/roles/{id}", resolved.requirePanelToken(http.HandlerFunc(resolved.handleAccessRole)))
		mux.Handle(prefix+"/access/resource-groups", resolved.requirePanelToken(http.HandlerFunc(resolved.handleResourceGroups)))
		mux.Handle(prefix+"/access/resource-groups/{id}", resolved.requirePanelToken(http.HandlerFunc(resolved.handleResourceGroup)))
		mux.Handle(prefix+"/access/resources", resolved.requirePanelToken(http.HandlerFunc(resolved.handleResources)))
		mux.Handle(prefix+"/access/resource-group-grants", resolved.requirePanelToken(http.HandlerFunc(resolved.handleResourceGroupGrants)))
		mux.Handle(prefix+"/access/resource-bindings", resolved.requirePanelToken(http.HandlerFunc(resolved.handleResourceBindings)))
		mux.Handle(prefix+"/access/quota-policies", resolved.requirePanelToken(http.HandlerFunc(resolved.handleQuotaPolicies)))
		mux.Handle(prefix+"/access/audit-events", resolved.requirePanelToken(http.HandlerFunc(resolved.handleAuditEvents)))
		mux.Handle(prefix+"/audit-logs", resolved.requirePanelToken(http.HandlerFunc(resolved.handleAuditEvents)))
		mux.Handle(prefix+"/access/secrets", resolved.requirePanelToken(http.HandlerFunc(resolved.handleSecrets)))
		mux.Handle(prefix+"/access/secrets/{id}", resolved.requirePanelToken(http.HandlerFunc(resolved.handleSecret)))
		mux.Handle(prefix+"/access/secrets/{id}/rotate", resolved.requirePanelToken(http.HandlerFunc(resolved.handleSecretRotate)))
		mux.Handle(prefix+"/info", resolved.requirePanelToken(http.HandlerFunc(resolved.handleInfo)))
		mux.Handle(prefix+"/public/join-agent.sh", http.HandlerFunc(resolved.handleJoinAgentScript))
		mux.Handle(prefix+"/public/agent-assets/", http.HandlerFunc(resolved.handlePublicAgentAsset))
		mux.Handle(prefix+"/datasets", resolved.requirePanelToken(http.HandlerFunc(resolved.handleDatasets)))
		mux.Handle(prefix+"/datasets/control", resolved.requirePanelToken(http.HandlerFunc(resolved.handleDatasetControl)))
		mux.Handle(prefix+"/datasets/{sourceID}", resolved.requirePanelToken(http.HandlerFunc(resolved.handleDatasetSource)))
		mux.Handle(prefix+"/datasets/{sourceID}/catalog", resolved.requirePanelToken(http.HandlerFunc(resolved.handleDatasetCatalog)))
		mux.Handle(prefix+"/datasets/{sourceID}/status", resolved.requirePanelToken(http.HandlerFunc(resolved.handleDatasetStatus)))
		mux.Handle(prefix+"/datasets/{sourceID}/bindings", resolved.requirePanelToken(http.HandlerFunc(resolved.handleDatasetBinding)))
		mux.Handle(prefix+"/datasets/{sourceID}/uploads", resolved.requirePanelToken(http.HandlerFunc(resolved.handleDatasetUpload)))
		if agentControl != nil {
			mux.Handle("GET "+prefix+"/pki/agent-control", resolved.requirePanelToken(http.HandlerFunc(agentControl.status)))
		}
		if resolved.BackupService != nil {
			mux.Handle(prefix+"/system/backup/export", resolved.requirePanelToken(http.HandlerFunc(resolved.handleBackupExport)))
			mux.Handle(prefix+"/system/backup/import", resolved.requirePanelToken(http.HandlerFunc(resolved.handleBackupImport)))
			mux.Handle(prefix+"/system/backup/import/preview", resolved.requirePanelToken(http.HandlerFunc(resolved.handleBackupImportPreview)))
			mux.Handle(prefix+"/system/backup/counts", resolved.requirePanelToken(http.HandlerFunc(resolved.handleBackupResourceCounts)))
		}
		if resolved.AgentControlMigration != nil {
			mux.Handle("GET "+prefix+"/pki/control-migration", resolved.requirePanelToken(http.HandlerFunc(resolved.handleControlMigrationStatus)))
			mux.Handle("POST "+prefix+"/pki/control-migration/enable", resolved.requirePanelToken(http.HandlerFunc(resolved.handleEnableControlMigration)))
		}
		mux.Handle(prefix+"/pki/overview", resolved.requirePanelToken(http.HandlerFunc(resolved.handlePKIOverview)))
		mux.Handle(prefix+"/pki/authorities", resolved.requirePanelToken(http.HandlerFunc(resolved.handlePKIAuthorities)))
		mux.Handle(prefix+"/pki/identities", resolved.requirePanelToken(http.HandlerFunc(resolved.handlePKIIdentities)))
		mux.Handle(prefix+"/pki/certificates", resolved.requirePanelToken(http.HandlerFunc(resolved.handlePKICertificates)))
		mux.Handle(prefix+"/pki/events", resolved.requirePanelToken(http.HandlerFunc(resolved.handlePKIEvents)))
		mux.Handle(prefix+"/pki/alerts", resolved.requirePanelToken(http.HandlerFunc(resolved.handlePKIAlerts)))
		mux.Handle(prefix+"/pki/enrollment-tokens", resolved.requirePanelToken(http.HandlerFunc(resolved.handlePKIEnrollmentTokens)))
		mux.Handle(prefix+"/pki/confirmations", resolved.requirePanelToken(http.HandlerFunc(resolved.handlePKIConfirmations)))
		mux.Handle(prefix+"/pki/identities/{identityID}/revoke", resolved.requirePanelToken(http.HandlerFunc(resolved.handlePKIRevoke)))
		mux.Handle(prefix+"/pki/identities/{identityID}/force-rotate", resolved.requirePanelToken(http.HandlerFunc(resolved.handlePKIForceRotate)))
		mux.Handle(prefix+"/pki/authorities/rotate", resolved.requirePanelToken(http.HandlerFunc(resolved.handlePKIRotateCA)))
		mux.Handle(prefix+"/pki/authorities/emergency-rotate", resolved.requirePanelToken(http.HandlerFunc(resolved.handlePKIEmergencyRotateCA)))
		mux.Handle(prefix+"/pki/backups/export", resolved.requirePanelToken(http.HandlerFunc(resolved.handlePKIProtectedExport)))
		mux.Handle(prefix+"/pki/backups/import", resolved.requirePanelToken(http.HandlerFunc(resolved.handlePKIProtectedImport)))
		mux.Handle(prefix+"/pki/activation", resolved.requirePanelToken(http.HandlerFunc(resolved.handlePKIActivation)))
		mux.Handle(prefix+"/pki/operations/{operationID}", resolved.requirePanelToken(http.HandlerFunc(resolved.handlePKIOperation)))
		mux.Handle(prefix+"/agents", resolved.requirePanelToken(http.HandlerFunc(resolved.handleAgents)))
		mux.Handle(prefix+"/agents/options", resolved.requirePanelToken(http.HandlerFunc(resolved.handleAgentOptions)))
		mux.Handle(prefix+"/agents/monitor-stream", resolved.requirePanelToken(http.HandlerFunc(resolved.handleAgentMonitorStream)))
		mux.Handle(prefix+"/metrics", resolved.requireMetricsOrPanelToken(http.HandlerFunc(resolved.handleObservabilityMetrics)))
		mux.Handle(prefix+"/agents/{agentID}", resolved.requirePanelToken(http.HandlerFunc(resolved.handleAgent)))
		mux.Handle(prefix+"/agents/{agentID}/stats", resolved.requirePanelToken(http.HandlerFunc(resolved.handleAgentStats)))
		mux.Handle(prefix+"/agents/{agentID}/access-logs", resolved.requirePanelToken(http.HandlerFunc(resolved.handleAgentAccessLogs)))
		mux.Handle(prefix+"/agents/{agentID}/logs", resolved.requirePanelToken(http.HandlerFunc(resolved.handleAgentRuntimeLogs)))
		mux.Handle(prefix+"/agents/{agentID}/apply", resolved.requirePanelToken(http.HandlerFunc(resolved.handleApplyAgent)))
		mux.Handle(prefix+"/agents/{agentID}/revisions/rollback", resolved.requirePanelToken(http.HandlerFunc(resolved.handleRevisionRollback)))
		mux.Handle(prefix+"/agents/{agentID}/revisions/{revision}", resolved.requirePanelToken(http.HandlerFunc(resolved.handleAgentRevisionStatus)))
		mux.Handle(prefix+"/agents/{agentID}/revisions/{revision}/retry", resolved.requirePanelToken(http.HandlerFunc(resolved.handleRevisionRetry)))
		mux.Handle(prefix+"/operations/{operationID}", resolved.requirePanelToken(http.HandlerFunc(resolved.handleOperationStatus)))
		mux.Handle(prefix+"/operations/{operationID}/dismiss", resolved.requirePanelToken(http.HandlerFunc(resolved.handleOperationDismiss)))
		mux.Handle(prefix+"/revision-events", resolved.requirePanelToken(http.HandlerFunc(resolved.handleRevisionEvents)))
		mux.Handle(prefix+"/agents/{agentID}/traffic-policy", resolved.requirePanelToken(http.HandlerFunc(resolved.handleAgentTrafficPolicy)))
		mux.Handle(prefix+"/agents/{agentID}/traffic-summary", resolved.requirePanelToken(http.HandlerFunc(resolved.handleAgentTrafficSummary)))
		mux.Handle(prefix+"/agents/{agentID}/traffic-trend", resolved.requirePanelToken(http.HandlerFunc(resolved.handleAgentTrafficTrend)))
		mux.Handle(prefix+"/agents/{agentID}/traffic-calibration", resolved.requirePanelToken(http.HandlerFunc(resolved.handleAgentTrafficCalibration)))
		mux.Handle(prefix+"/agents/{agentID}/traffic-cleanup", resolved.requirePanelToken(http.HandlerFunc(resolved.handleAgentTrafficCleanup)))
		mux.Handle(prefix+"/dashboard/attention", resolved.requirePanelToken(http.HandlerFunc(resolved.handleDashboardAttention)))
		mux.Handle(prefix+"/traffic-overview", resolved.requirePanelToken(http.HandlerFunc(resolved.handleTrafficOverview)))
		mux.Handle(prefix+"/traffic-aggregate", resolved.requirePanelToken(http.HandlerFunc(resolved.handleTrafficAggregate)))
		mux.Handle(prefix+"/traffic-summaries", resolved.requirePanelToken(http.HandlerFunc(resolved.handleTrafficSummaries)))
		mux.Handle(prefix+"/egress-profiles", resolved.requirePanelToken(http.HandlerFunc(resolved.handleEgressProfiles)))
		mux.Handle(prefix+"/egress-profiles/{id}", resolved.requirePanelToken(http.HandlerFunc(resolved.handleEgressProfile)))
		mux.Handle(prefix+"/alerts/channels", resolved.requirePanelToken(http.HandlerFunc(resolved.handleAlertChannels)))
		mux.Handle(prefix+"/alerts/channels/test", resolved.requirePanelToken(http.HandlerFunc(resolved.handleAlertChannelDraftTest)))
		mux.Handle(prefix+"/alerts/channels/{id}", resolved.requirePanelToken(http.HandlerFunc(resolved.handleAlertChannel)))
		mux.Handle(prefix+"/alerts/channels/{id}/test", resolved.requirePanelToken(http.HandlerFunc(resolved.handleAlertChannelTest)))
		mux.Handle(prefix+"/alerts/rules", resolved.requirePanelToken(http.HandlerFunc(resolved.handleAlertRules)))
		mux.Handle(prefix+"/alerts/rules/{id}", resolved.requirePanelToken(http.HandlerFunc(resolved.handleAlertRule)))
		mux.Handle(prefix+"/alerts/rules/{id}/test", resolved.requirePanelToken(http.HandlerFunc(resolved.handleAlertRuleTest)))
		mux.Handle(prefix+"/alerts/deliveries", resolved.requirePanelToken(http.HandlerFunc(resolved.handleAlertDeliveries)))
		mux.Handle(prefix+"/alerts/deliveries/{id}/retry", resolved.requirePanelToken(http.HandlerFunc(resolved.handleAlertDeliveryRetry)))
		mux.Handle(prefix+"/alerts/mute", resolved.requirePanelToken(http.HandlerFunc(resolved.handleAlertMute)))
		mux.Handle(prefix+"/telegram/bots", resolved.requirePanelToken(http.HandlerFunc(resolved.handleTelegramBots)))
		mux.Handle(prefix+"/telegram/bots/verify", resolved.requirePanelToken(http.HandlerFunc(resolved.handleTelegramBotVerify)))
		mux.Handle(prefix+"/telegram/bots/{id}", resolved.requirePanelToken(http.HandlerFunc(resolved.handleTelegramBot)))
		mux.Handle(prefix+"/telegram/bots/{id}/test", resolved.requirePanelToken(http.HandlerFunc(resolved.handleTelegramBotTest)))
		mux.Handle(prefix+"/telegram/bots/{id}/sync-commands", resolved.requirePanelToken(http.HandlerFunc(resolved.handleTelegramBotSyncCommands)))
		mux.Handle(prefix+"/telegram/bots/{id}/toggle", resolved.requirePanelToken(http.HandlerFunc(resolved.handleTelegramBotToggle)))
		mux.Handle(prefix+"/telegram/bots/{id}/bindings", resolved.requirePanelToken(http.HandlerFunc(resolved.handleTelegramBindings)))
		mux.Handle(prefix+"/telegram/bots/{id}/bindings/{bindingID}", resolved.requirePanelToken(http.HandlerFunc(resolved.handleTelegramBinding)))
		mux.Handle(prefix+"/telegram/bots/{id}/pairing-codes", resolved.requirePanelToken(http.HandlerFunc(resolved.handleTelegramPairingCodes)))
		mux.Handle(prefix+"/telegram/bots/{id}/pairing-codes/{code}/approve", resolved.requirePanelToken(http.HandlerFunc(resolved.handleTelegramPairingApprove)))
		mux.Handle(prefix+"/telegram/bots/{id}/pairing-codes/{code}/reject", resolved.requirePanelToken(http.HandlerFunc(resolved.handleTelegramPairingReject)))
		mux.Handle(prefix+"/telegram/audit", resolved.requirePanelToken(http.HandlerFunc(resolved.handleTelegramAudit)))
		mux.Handle(prefix+"/telegram/webhook/{id}", http.HandlerFunc(resolved.handleTelegramWebhook))
		mux.Handle(prefix+"/agents/{agentID}/http-backend-providers", resolved.requirePanelToken(http.HandlerFunc(resolved.handleHTTPBackendProviders)))
		mux.Handle(prefix+"/agents/{agentID}/http-backend-providers/{instanceID}/{providerID}", resolved.requirePanelToken(http.HandlerFunc(resolved.handleHTTPBackendProvider)))
		mux.Handle(prefix+"/agents/{agentID}/tasks/{taskID}", resolved.requirePanelToken(http.HandlerFunc(resolved.handleAgentTask)))
		mux.Handle(prefix+"/agents/{agentID}/relay-listeners", resolved.requirePanelToken(http.HandlerFunc(resolved.handleRelayListeners)))
		mux.Handle(prefix+"/agents/{agentID}/relay-listeners/{id}", resolved.requirePanelToken(http.HandlerFunc(resolved.handleRelayListener)))
		mux.Handle(prefix+"/agents/{agentID}/certificates", resolved.requirePanelToken(http.HandlerFunc(resolved.handleCertificates)))
		mux.Handle(prefix+"/agents/{agentID}/certificates/{id}", resolved.requirePanelToken(http.HandlerFunc(resolved.handleCertificate)))
		mux.Handle(prefix+"/agents/{agentID}/certificates/{id}/issue", resolved.requirePanelToken(http.HandlerFunc(resolved.handleIssueCertificate)))
		mux.Handle(prefix+"/services", resolved.requirePanelToken(http.HandlerFunc(resolved.handleServices)))
		mux.Handle(prefix+"/services/preview", resolved.requirePanelToken(http.HandlerFunc(resolved.handleServicePreview)))
		mux.Handle(prefix+"/services/preflight", resolved.requirePanelToken(http.HandlerFunc(resolved.handleServicePreflight)))
		mux.Handle(prefix+"/services/batch", resolved.requirePanelToken(http.HandlerFunc(resolved.handleServiceBatch)))
		mux.Handle(prefix+"/services/{id}", resolved.requirePanelToken(http.HandlerFunc(resolved.handleService)))
		mux.Handle(prefix+"/services/{id}/history", resolved.requirePanelToken(http.HandlerFunc(resolved.handleServiceHistory)))
		mux.Handle(prefix+"/services/{id}/restore", resolved.requirePanelToken(http.HandlerFunc(resolved.handleServiceRestore)))
		mux.Handle(prefix+"/services/{id}/retry", resolved.requirePanelToken(http.HandlerFunc(resolved.handleServiceRetry)))
		mux.Handle(prefix+"/services/{id}/diagnose", resolved.requirePanelToken(http.HandlerFunc(resolved.handleServiceDiagnose)))
		mux.Handle(prefix+"/services/{id}/cutover/complete", resolved.requirePanelToken(http.HandlerFunc(resolved.handleServiceCutoverComplete)))
		mux.Handle(prefix+"/services/{id}/cutover/cancel", resolved.requirePanelToken(http.HandlerFunc(resolved.handleServiceCutoverCancel)))
		mux.Handle(prefix+"/relay-listeners", resolved.requirePanelToken(http.HandlerFunc(resolved.handleRelayListenersList)))
		mux.Handle(prefix+"/relay-listeners/options", resolved.requirePanelToken(http.HandlerFunc(resolved.handleRelayListenerOptions)))
		mux.Handle(prefix+"/certificates", resolved.requirePanelToken(http.HandlerFunc(resolved.handleGlobalCertificates)))
		mux.Handle(prefix+"/certificates/{id}", resolved.requirePanelToken(http.HandlerFunc(resolved.handleGlobalCertificate)))
		mux.Handle(prefix+"/certificates/{id}/issue", resolved.requirePanelToken(http.HandlerFunc(resolved.handleIssueCertificate)))
		mux.Handle(prefix+"/stats", resolved.requirePanelToken(http.HandlerFunc(resolved.handleLocalStats)))
		mux.Handle(prefix+"/apply", resolved.requirePanelToken(http.HandlerFunc(resolved.handleLocalApply)))
		mux.Handle(prefix+"/version-policies", resolved.requirePanelToken(http.HandlerFunc(resolved.handleVersionPolicies)))
		mux.Handle(prefix+"/version-policies/{id}", resolved.requirePanelToken(http.HandlerFunc(resolved.handleVersionPolicy)))
		mux.Handle(prefix+"/plugin-ui-routes", resolved.requirePanelToken(http.HandlerFunc(resolved.handlePluginUIRoutes)))
		mux.Handle(prefix+"/plugin-resource-groups", resolved.requirePanelToken(http.HandlerFunc(resolved.handlePluginResourceGroups)))
		mux.Handle(prefix+"/plugins/", resolved.requirePanelToken(http.HandlerFunc(resolved.handlePluginUI)))
		if resolved.MarketplaceService != nil {
			mux.Handle(prefix+"/marketplace/sources", resolved.requirePanelToken(http.HandlerFunc(resolved.handleMarketplaceSources)))
			mux.Handle(prefix+"/marketplace/sources/{id}", resolved.requirePanelToken(http.HandlerFunc(resolved.handleMarketplaceSource)))
			mux.Handle(prefix+"/marketplace/sources/{id}/entries", resolved.requirePanelToken(http.HandlerFunc(resolved.handleMarketplaceEntries)))
			mux.Handle(prefix+"/marketplace/sources/{id}/refresh", resolved.requirePanelToken(http.HandlerFunc(resolved.handleMarketplaceRefresh)))
		}
		if resolved.PluginService != nil && resolved.MarketplaceService != nil {
			mux.Handle(prefix+"/plugins", resolved.requirePanelToken(http.HandlerFunc(resolved.handlePlugins)))
			mux.Handle(prefix+"/plugins/capabilities/status", resolved.requirePanelToken(http.HandlerFunc(resolved.handlePluginCapabilitiesStatus)))
			mux.Handle(prefix+"/plugins/package-detail", resolved.requirePanelToken(http.HandlerFunc(resolved.handlePluginPackageDetail)))
			mux.Handle(prefix+"/plugins/install", resolved.requirePanelToken(http.HandlerFunc(resolved.handlePluginInstall)))
			mux.Handle(prefix+"/plugins/{id}", resolved.requirePanelToken(http.HandlerFunc(resolved.handlePlugin)))
			mux.Handle(prefix+"/plugins/{id}/operations", resolved.requirePanelToken(http.HandlerFunc(resolved.handlePluginOperations)))
			mux.Handle(prefix+"/plugins/{id}/instances/{instance}", resolved.requirePanelToken(http.HandlerFunc(resolved.handlePluginInstance)))
			mux.Handle(prefix+"/plugins/{id}/instances/{instance}/logs", resolved.requirePanelToken(http.HandlerFunc(resolved.handlePluginLogs)))
			if resolved.PluginCapabilityService != nil {
				mux.Handle(prefix+"/plugins/{id}/instances/{instance}/actions/{action}", resolved.requirePanelToken(http.HandlerFunc(resolved.handlePluginDynamicAction)))
			}
			mux.Handle(prefix+"/plugins/{id}/publish", resolved.requirePanelToken(http.HandlerFunc(resolved.handlePluginPublish)))
			mux.Handle(prefix+"/plugins/{id}/unpublish", resolved.requirePanelToken(http.HandlerFunc(resolved.handlePluginUnpublish)))
			mux.Handle(prefix+"/plugins/{id}/{action}", resolved.requirePanelToken(http.HandlerFunc(resolved.handlePluginAction)))
		}
	}
	mux.Handle("/", resolved.staticHandler())
	handler := withResponseCompression(resolved.withMutationContext(mux))

	if resolved.cleanup != nil {
		return closeableHandler{Handler: handler, close: resolved.cleanup}, nil
	}
	return handler, nil
}

type closeableHandler struct {
	http.Handler
	close func() error
}

func (h closeableHandler) Close() error {
	if h.close == nil {
		return nil
	}
	return h.close()
}

// joinCleanup composes two cleanup functions so both run on Close, joining
// their errors via errors.Join. Either argument may be nil.
func joinCleanup(prev, next func() error) func() error {
	switch {
	case prev == nil:
		return next
	case next == nil:
		return prev
	default:
		return func() error {
			return errors.Join(prev(), next())
		}
	}
}

// joinDependentCleanup runs next only after prev confirms that its dependent
// background work has quiesced. A failed prev can be retried without closing
// resources that the still-running work may access.
func joinDependentCleanup(prev, next func() error) func() error {
	if prev == nil {
		return next
	}
	if next == nil {
		return prev
	}
	return func() error {
		if err := prev(); err != nil {
			return err
		}
		return next()
	}
}

func (d Dependencies) withDefaults() (Dependencies, error) {
	if (d.PluginService == nil) != (d.MarketplaceService == nil) {
		return Dependencies{}, errors.New("plugin and marketplace services must be provided together")
	}
	if d.HTTPEntries == nil {
		if legacy, ok := any(d.AgentService).(legacyRuleListService); ok {
			d.HTTPEntries = agentHTTPEntryAdapter{agent: legacy}
		}
	}
	if d.RevisionService == nil {
		if provider, ok := d.AgentService.(interface{ RevisionAPI() *service.RevisionAPI }); ok {
			d.RevisionService = provider.RevisionAPI()
		}
	}

	if d.TaskService == nil && d.hasCoreServices() {
		// withDefaults owns this TaskService, so its background prune goroutine
		// must be stopped on cleanup alongside any store Close wired below.
		taskSvc := service.NewTaskService(service.TaskServiceConfig{})
		d.TaskService = taskSvc
		d.cleanup = joinCleanup(d.cleanup, taskSvc.Close)
	}

	if d.BackupService == nil && d.hasCoreServices() && d.TaskService != nil {
		d.BackupService = unavailableBackupService{}
	}

	canOpenOwnedStore := d.canOpenConfiguredStore()
	if !canOpenOwnedStore {
		if d.EgressProfileService == nil && d.hasCoreServices() {
			d.EgressProfileService = unavailableEgressProfileService{}
		}
		if d.AlertService == nil && d.hasCoreServices() {
			d.AlertService = unavailableAlertService{}
		}
	}

	ownedComplete := !canOpenOwnedStore || (d.PluginService != nil && d.MarketplaceService != nil && d.ServiceService != nil)
	needsOwnedStore := !d.hasCoreServices() || d.TrafficService == nil || (canOpenOwnedStore && (d.EgressProfileService == nil || d.PluginService == nil || d.MarketplaceService == nil || d.ServiceService == nil))
	if !needsOwnedStore && d.TaskService != nil && d.BackupService != nil && d.EgressProfileService != nil && ownedComplete {
		return d, nil
	}
	if d.hasCoreServices() && d.TaskService != nil && d.BackupService != nil && d.EgressProfileService != nil && d.TrafficService == nil && !d.Config.TrafficStatsEnabled && ownedComplete {
		d.TrafficService = unavailableTrafficService{}
		return d, nil
	}

	var store *storage.GormStore
	if existing, ok := d.AuditStore.(*storage.GormStore); ok && existing != nil {
		store = existing
	} else {
		var err error
		store, err = openConfiguredStore(d.Config)
		if err != nil {
			return Dependencies{}, err
		}
		d.cleanup = joinCleanup(d.cleanup, store.Close)
	}
	initializing := true
	defer func() {
		if initializing && d.cleanup != nil {
			_ = d.cleanup()
		}
	}()
	if d.AccessManager == nil && store.SecurityStoreAvailable() {
		d.AccessManager = authz.NewManager(store, authz.Options{})
		if err := d.AccessManager.EnsureDefaults(context.Background()); err != nil {
			return Dependencies{}, fmt.Errorf("bootstrap access control: %w", err)
		}
	}
	if d.AuditStore == nil && store.SecurityStoreAvailable() {
		d.AuditStore = store
	}
	if d.SecretVault == nil && store.SecurityStoreAvailable() {
		if keyring, keyErr := secrets.KeyringFromConfig(d.Config.VaultMasterKey, d.Config.PanelToken); keyErr == nil {
			vault, vaultErr := secrets.NewVault(store, keyring)
			if vaultErr != nil {
				return Dependencies{}, fmt.Errorf("initialize secret vault: %w", vaultErr)
			}
			if _, migrateErr := vault.MigrateToCurrentKey(context.Background()); migrateErr != nil {
				return Dependencies{}, fmt.Errorf("migrate secret vault key: %w", migrateErr)
			}
			d.SecretVault = vault
		} else if !errors.Is(keyErr, secrets.ErrKeyNotConfigured) {
			return Dependencies{}, fmt.Errorf("load secret vault key: %w", keyErr)
		}
	}

	if d.SystemService == nil {
		d.SystemService = service.NewSystemService(d.Config)
	}
	if d.DatasetService == nil {
		d.DatasetService = service.NewDatasetService(d.Config, store)
		d.cleanup = joinCleanup(d.cleanup, d.DatasetService.Close)
	}
	if d.AgentService == nil {
		d.AgentService = service.NewAgentService(d.Config, store)
	}
	if d.VersionPolicyService == nil {
		d.VersionPolicyService = service.NewVersionPolicyService(store)
	}
	if d.EgressProfileService == nil {
		d.EgressProfileService = service.NewEgressProfileServiceWithConfig(d.Config, store)
	}
	if d.RelayListenerService == nil {
		d.RelayListenerService = service.NewRelayListenerService(d.Config, store)
	}
	if d.CertificateService == nil {
		d.CertificateService = service.NewCertificateService(d.Config, store)
	}
	if d.TaskService == nil {
		// withDefaults owns this TaskService; stop its background prune goroutine
		// on cleanup together with the store Close wired above.
		taskSvc := service.NewTaskService(service.TaskServiceConfig{})
		d.TaskService = taskSvc
		d.cleanup = joinCleanup(d.cleanup, taskSvc.Close)
	}
	if d.BackupService == nil {
		d.BackupService = service.NewBackupService(d.Config, store)
	}
	if d.TrafficService == nil {
		trafficCfg, err := service.NewTrafficServiceConfig(d.Config.TrafficStatsEnabled, d.Config.Timezone)
		if err != nil {
			return Dependencies{}, err
		}
		d.TrafficService = service.NewTrafficService(trafficCfg, store)
	}
	if d.AlertService == nil {
		alertSvc := service.NewAlertService(store, d.SecretVault, service.AlertServiceOptions{
			Timezone:     d.Config.Timezone,
			Agents:       d.AgentService,
			Certificates: d.CertificateService,
			PKI:          d.PKIService,
		})
		if emitterTarget, ok := d.TrafficService.(interface{ SetAlertEmitter(service.AlertEmitter) }); ok {
			emitterTarget.SetAlertEmitter(alertSvc)
		}
		if emitterTarget, ok := d.AgentService.(interface{ SetAlertEmitter(service.AlertEmitter) }); ok {
			emitterTarget.SetAlertEmitter(alertSvc)
		}
		if emitterTarget, ok := d.CertificateService.(interface{ SetAlertEmitter(service.AlertEmitter) }); ok {
			emitterTarget.SetAlertEmitter(alertSvc)
		}
		alertSvc.Start()
		d.AlertService = alertSvc
		d.cleanup = joinDependentCleanup(alertSvc.Close, d.cleanup)
	}
	if d.RevisionService == nil {
		if provider, ok := d.AgentService.(interface{ RevisionAPI() *service.RevisionAPI }); ok {
			d.RevisionService = provider.RevisionAPI()
		}
	}
	runtimeVersion, versionErr := plugins.NormalizeBuildVersion(d.Config.AppVersion)
	if versionErr != nil {
		return Dependencies{}, fmt.Errorf("initialize plugin compatibility: %w", versionErr)
	}
	if localBuild, ok := d.AgentService.(interface{ EnsureLocalAgentBuild(context.Context) error }); ok {
		if err := localBuild.EnsureLocalAgentBuild(context.Background()); err != nil {
			return Dependencies{}, fmt.Errorf("persist local agent build identity: %w", err)
		}
	}
	// Package validation enforces host compatibility here. Concrete Agent
	// compatibility is checked per target from durable Agent reports.
	validator := plugins.NewValidator(plugins.ValidatorOptions{HostVersion: runtimeVersion})
	sourceValidators := marketplacepkg.NewSourceValidatorFactory(plugins.ValidatorOptions{HostVersion: runtimeVersion})
	cacheRoot := filepath.Join(d.Config.DataDir, "plugins", "packages")
	if d.PluginService == nil {
		pluginService := service.NewPluginServiceWithValidator(store, validator, cacheRoot)
		pluginService.SetSecretVault(d.SecretVault)
		if err := pluginService.MigrateLegacyWriteOnlySecrets(context.Background()); err != nil {
			return Dependencies{}, fmt.Errorf("migrate legacy plugin writeOnly secrets: %w", err)
		}
		pluginService.ConfigureRevisionMutations(d.Config, store)
		if revisionAPI, ok := d.RevisionService.(*service.RevisionAPI); ok {
			reconciler, reconcileErr := service.NewPluginLifecycleReconciler(store, pluginService)
			if reconcileErr != nil {
				return Dependencies{}, fmt.Errorf("initialize plugin lifecycle reconciler: %w", reconcileErr)
			}
			if d.PluginRuntimeHost != nil {
				reconciler.SetControlPlaneRuntime(d.PluginRuntimeHost)
			}
			revisionAPI.SetPluginLifecycleReconciler(reconciler)
		}
		d.PluginService = pluginService
		d.PluginArtifactService = pluginService
		d.PluginSecretService = pluginService
	} else if d.PluginArtifactService == nil {
		if artifactService, ok := d.PluginService.(AgentPluginArtifactService); ok {
			d.PluginArtifactService = artifactService
		}
	}
	if d.PluginSecretService == nil {
		if secretService, ok := d.PluginService.(AgentPluginSecretService); ok {
			d.PluginSecretService = secretService
		}
	}
	if d.PluginCapabilityService == nil && d.PluginRuntimeHost != nil && d.AccessManager != nil {
		pluginService, ok := d.PluginService.(*service.PluginService)
		if !ok {
			return Dependencies{}, errors.New("plugin capability manager requires the production plugin service")
		}
		if err := store.EnsurePluginCapabilityDockerSocketBinding(context.Background(), authz.DefaultResourceGroup, storage.PluginCapabilityDockerSocketPath); err != nil {
			return Dependencies{}, fmt.Errorf("register local Docker capability endpoint: %w", err)
		}
		manager, managerErr := service.NewPluginCapabilityManager(store, d.AccessManager, d.PluginRuntimeHost, pluginService)
		if managerErr != nil {
			return Dependencies{}, fmt.Errorf("initialize plugin capability manager: %w", managerErr)
		}
		d.PluginCapabilityService = manager
		if tasks, ok := d.TaskService.(*service.TaskService); ok {
			manager.SetTaskService(tasks)
		}
		if rules, ok := d.HTTPEntries.(*service.ServiceHTTPRuleAPI); ok {
			manager.SetRuleService(rules)
		} else {
			manager.SetRuleService(service.NewServiceHTTPRuleAPI(d.Config, store))
		}
		manager.SetL4RuleService(service.NewServiceL4RuleAPI(d.Config, store))
		if sessions, ok := d.TaskService.(service.PluginHostChannelTaskDispatcher); ok {
			manager.SetChannelTaskDispatcher(sessions)
		}
		if pki, ok := d.PKIService.(service.AgentPKIController); ok {
			manager.SetChannelListenerProjector(pki.PrepareRelayListeners)
		}
		manager.SetTrafficSummaryProvider(d.TrafficService)
		manager.SetDatasetService(d.DatasetService)
		d.PluginRuntimeHost.SetCapabilityRevoker(manager)
		d.PluginRuntimeHost.SetHostResourceDispatcher(manager)
		if d.SecretVault != nil {
			manager.SetCoreResourceVault(d.SecretVault)
			d.SecretVault.SetPluginCapabilityTargetRevoker(manager)
		}
		if err := pluginService.RecoverControlPlaneRuntimes(context.Background(), d.PluginRuntimeHost); err != nil {
			log.Printf("[plugin-runtime] startup recovery failed: %v", err)
		}
	}
	if d.MarketplaceService == nil {
		cache, cacheErr := marketplacepkg.NewVerifiedCache(cacheRoot, validator, store)
		if cacheErr != nil {
			return Dependencies{}, fmt.Errorf("initialize plugin package cache: %w", cacheErr)
		}
		fetcher := marketplacepkg.GoGitFetcher{}
		if d.SecretVault != nil {
			fetcher.ResolveCredential = trustedMarketplaceCredentialResolver(d.SecretVault)
		}
		officialLockPath, lockPathErr := marketplacepkg.ResolveOfficialMarketLockPath(os.Getenv(marketplacepkg.OfficialMarketLockPathEnv))
		if lockPathErr != nil {
			return Dependencies{}, fmt.Errorf("resolve official marketplace lock: %w", lockPathErr)
		}
		manager, managerErr := marketplacepkg.NewManagerWithOfficialLock(filepath.Join(d.Config.DataDir, "marketplace"), fetcher, validator, cache, store, sourceValidators, officialLockPath)
		if managerErr != nil {
			return Dependencies{}, fmt.Errorf("initialize marketplace manager: %w", managerErr)
		}
		marketplaceService := service.NewMarketplaceServiceWithSourceValidators(store, manager, validator, cacheRoot, sourceValidators)
		d.MarketplaceService = marketplaceService
		scheduler, schedulerErr := service.NewMarketplaceSchedulerWithSourceTimeout(marketplaceService, trustedMarketplaceSchedulerContext(d.SecretVault), 30*time.Second, d.Config.MarketplaceRefreshTimeout)
		if schedulerErr != nil {
			return Dependencies{}, fmt.Errorf("initialize marketplace scheduler: %w", schedulerErr)
		}
		scheduler.Start(context.Background())
		// Stop the scheduler before closing the store it uses, and retain the
		// owned store when scheduler shutdown must be retried.
		d.cleanup = joinDependentCleanup(scheduler.Close, d.cleanup)
	}
	if d.HTTPEntries == nil {
		d.HTTPEntries = service.NewServiceHTTPRuleAPI(d.Config, store)
	}
	if d.ServiceService == nil {
		serviceCenter, reconciler := newOwnedServiceCenter(d, store)
		if serviceCenter != nil {
			d.ServiceService = serviceCenter
			reconciler.Start()
			d.cleanup = joinDependentCleanup(reconciler.Close, d.cleanup)
		}
	}
	if d.TelegramBotService == nil {
		var tgTasks service.TelegramTaskAPI
		if typed, ok := d.TaskService.(service.TelegramTaskAPI); ok {
			tgTasks = typed
		}
		var tgAlerts service.TelegramAlertAPI
		if typed, ok := d.AlertService.(service.TelegramAlertAPI); ok {
			tgAlerts = typed
		}
		tgSvc := service.NewTelegramBotService(store, d.SecretVault, service.TelegramBotServiceOptions{
			Timezone:      d.Config.Timezone,
			AccessManager: d.AccessManager,
			AuditStore:    d.AuditStore,
			Services:      d.ServiceService,
			Agents:        d.AgentService,
			Certificates:  d.CertificateService,
			Tasks:         tgTasks,
			Alerts:        tgAlerts,
			PanelToken:    d.Config.PanelToken,
		})
		if alertTarget, ok := d.AlertService.(interface {
			SetTelegramBotResolver(service.TelegramBotResolver)
		}); ok {
			alertTarget.SetTelegramBotResolver(tgSvc)
		}
		tgSvc.Start()
		d.TelegramBotService = tgSvc
		d.cleanup = joinDependentCleanup(tgSvc.Close, d.cleanup)
	} else if resolver, ok := d.TelegramBotService.(service.TelegramBotResolver); ok {
		if alertTarget, ok := d.AlertService.(interface {
			SetTelegramBotResolver(service.TelegramBotResolver)
		}); ok {
			alertTarget.SetTelegramBotResolver(resolver)
		}
	}

	initializing = false
	return d, nil
}

func trustedMarketplaceSchedulerContext(vault *secrets.Vault) func(context.Context, marketplacepkg.Source) (context.Context, error) {
	return func(ctx context.Context, source marketplacepkg.Source) (context.Context, error) {
		correlationID := fmt.Sprintf("marketplace-scheduler:%s:%d", source.ID, time.Now().UTC().UnixNano())
		actor := marketplacepkg.OperationActor{ActorID: "system.marketplace.scheduler", SessionID: "service", CorrelationID: correlationID}
		ctx = storage.WithQuotaActor(ctx, storage.QuotaActor{UserID: actor.ActorID, SessionID: actor.SessionID, CorrelationID: actor.CorrelationID, Bootstrap: true})
		if source.CredentialRef == "" {
			return ctx, nil
		}
		if vault == nil {
			return ctx, errors.New("marketplace scheduler credential vault is unavailable")
		}
		metadata, err := vault.Get(ctx, source.CredentialRef)
		if err != nil {
			return ctx, err
		}
		if metadata.Purpose != marketplacepkg.CredentialPurpose {
			return ctx, errors.New("marketplace scheduler credential has an invalid purpose")
		}
		return marketplacepkg.WithCredentialAuthorization(ctx, marketplacepkg.CredentialAuthorization{SecretID: source.CredentialRef, ResourceGroupID: metadata.ResourceGroupID, Actor: actor}), nil
	}
}

func trustedMarketplaceCredentialResolver(vault *secrets.Vault) marketplacepkg.CredentialResolver {
	return func(ctx context.Context, secretID string) (transport.AuthMethod, error) {
		metadata, err := vault.Get(ctx, secretID)
		if err != nil {
			return nil, err
		}
		if metadata.Purpose != marketplacepkg.CredentialPurpose {
			return nil, errors.New("marketplace credential has an invalid purpose")
		}
		authorization, ok := marketplacepkg.CredentialAuthorizationFromContext(ctx, secretID)
		if !ok || authorization.ResourceGroupID != metadata.ResourceGroupID {
			return nil, errors.New("marketplace credential authorization is missing or stale")
		}
		plaintext, err := vault.Resolve(ctx, secrets.OperationContext{ActorID: authorization.Actor.ActorID, SessionID: authorization.Actor.SessionID, CorrelationID: authorization.Actor.CorrelationID, ResourceGroupID: authorization.ResourceGroupID}, secretID)
		if err != nil {
			return nil, err
		}
		defer func() {
			for index := range plaintext {
				plaintext[index] = 0
			}
		}()
		return &githttp.BasicAuth{Username: "git", Password: string(plaintext)}, nil
	}
}

func (d Dependencies) hasCoreServices() bool {
	return d.SystemService != nil &&
		d.AgentService != nil &&
		d.VersionPolicyService != nil &&
		d.RelayListenerService != nil &&
		d.CertificateService != nil
}

func (d Dependencies) canOpenConfiguredStore() bool {
	driver := d.Config.DatabaseDriver
	if driver == "" {
		driver = "sqlite"
	}
	if d.Config.DatabaseDSN != "" {
		return true
	}
	return driver == "sqlite" && d.Config.DataDir != ""
}

func mapServiceError(err error) (int, map[string]any) {
	var trafficErr service.TrafficServiceError
	var referenceErr *service.ServiceReferenceError
	var tgInUseErr *service.TelegramBotInUseError
	if status := revision.HTTPStatus(err); status != http.StatusInternalServerError && status != 0 {
		return status, errorPayload(err.Error())
	}
	switch {
	case errors.As(err, &tgInUseErr):
		payload := errorPayloadCode("telegram_bot_in_use", tgInUseErr.Error())
		channels := tgInUseErr.Channels
		if channels == nil {
			channels = []service.AlertChannelReference{}
		}
		payload["channels"] = channels
		return http.StatusConflict, payload
	case errors.As(err, &referenceErr):
		// A resource still used by services: name them so the panel can
		// link to each service.
		payload := errorPayloadCode("resource_in_use", err.Error())
		services := referenceErr.Services
		if services == nil {
			services = []service.ServiceReference{}
		}
		payload["services"] = services
		if referenceErr.HiddenCount > 0 {
			payload["hidden_services_count"] = referenceErr.HiddenCount
		}
		return http.StatusBadRequest, payload
	case errors.Is(err, authz.ErrAuditUnavailable), errors.Is(err, secrets.ErrAuditUnavailable):
		return http.StatusServiceUnavailable, errorPayloadCode("audit_unavailable", "security audit persistence is unavailable")
	case errors.Is(err, storage.ErrQuotaExceeded):
		return http.StatusTooManyRequests, quotaErrorPayload(err)
	case errors.As(err, &trafficErr) && trafficErr.Code == service.ErrCodeTrafficStatsDisabled:
		return http.StatusNotFound, trafficStatsDisabledPayload()
	case errors.Is(err, service.ErrTrafficStatsDisabled):
		return http.StatusNotFound, trafficStatsDisabledPayload()
	case errors.Is(err, service.ErrAgentUnauthorized):
		return http.StatusUnauthorized, errorPayload("Unauthorized: missing agent token")
	case errors.Is(err, service.ErrPKIEnrollmentTokenRejected):
		return http.StatusUnauthorized, errorPayload("Unauthorized: invalid or expired enrollment token")
	case errors.Is(err, service.ErrPKILeaseNotHeld), errors.Is(err, service.ErrPKIEnrollmentAuthorityUnavailable),
		errors.Is(err, service.ErrPKIRuntimeUnavailable):
		return http.StatusServiceUnavailable, errorPayload("internal PKI signing is temporarily unavailable")
	case errors.Is(err, service.ErrPKIEpochStale):
		return http.StatusConflict, revisionErrorPayload(err.Error(), "pki_security_version_conflict")
	case errors.Is(err, service.ErrPKIEnrollmentTokenRequest), errors.Is(err, service.ErrPKIEnrollmentRequest),
		errors.Is(err, service.ErrPKIEnrollmentCSR), errors.Is(err, service.ErrPKIEnrollmentOwnerMismatch),
		errors.Is(err, service.ErrPKIEnrollmentPublicKeyReuse):
		return http.StatusBadRequest, errorPayload(err.Error())
	case errors.Is(err, service.ErrRevisionForbidden):
		return http.StatusForbidden, errorPayload(err.Error())
	case errors.Is(err, service.ErrRevisionNotFound), errors.Is(err, coordinator.ErrNotFound):
		return http.StatusNotFound, errorPayload(err.Error())
	case errors.Is(err, coordinator.ErrLeaseConflict):
		return http.StatusConflict, revisionErrorPayload(err.Error(), "revision_lease_conflict")
	case errors.Is(err, coordinator.ErrStateConflict):
		return http.StatusConflict, errorPayload(err.Error())
	case errors.Is(err, storage.ErrPluginGenerationStale), errors.Is(err, storage.ErrPluginGenerationConflict):
		return http.StatusConflict, revisionErrorPayload(err.Error(), "plugin_generation_conflict")
	case errors.Is(err, service.ErrPKIOperationNotFound):
		return http.StatusNotFound, errorPayload("PKI operation not found")
	case errors.Is(err, service.ErrPKILifecycleConflict):
		return http.StatusConflict, errorPayload(err.Error())
	case errors.Is(err, service.ErrConflict):
		return http.StatusConflict, errorPayload(err.Error())
	case errors.Is(err, service.ErrServiceNotFound):
		return http.StatusNotFound, errorPayloadCode("service_not_found", "service not found")
	case errors.Is(err, service.ErrAgentNotFound):
		return http.StatusNotFound, errorPayload("agent not found")
	case errors.Is(err, service.ErrRuleNotFound):
		return http.StatusNotFound, errorPayload("rule id not found")
	case errors.Is(err, service.ErrVersionPolicyNotFound):
		return http.StatusNotFound, errorPayload("version policy not found")
	case errors.Is(err, service.ErrEgressProfileNotFound):
		return http.StatusNotFound, errorPayload("egress profile not found")
	case errors.Is(err, service.ErrAlertChannelNotFound):
		return http.StatusNotFound, errorPayload("alert channel not found")
	case errors.Is(err, service.ErrAlertRuleNotFound):
		return http.StatusNotFound, errorPayload("alert rule not found")
	case errors.Is(err, service.ErrAlertDeliveryNotFound):
		return http.StatusNotFound, errorPayload("alert delivery not found")
	case errors.Is(err, service.ErrAlertChannelDisabled):
		return http.StatusConflict, errorPayload("alert channel is disabled")
	case errors.Is(err, service.ErrAlertVaultUnavailable):
		return http.StatusServiceUnavailable, errorPayload("alert secret vault is unavailable")
	case errors.Is(err, service.ErrTelegramBotNotFound):
		return http.StatusNotFound, errorPayloadCode("telegram_bot_not_found", "telegram bot not found")
	case errors.Is(err, service.ErrTelegramBindingNotFound):
		return http.StatusNotFound, errorPayloadCode("telegram_binding_not_found", "telegram binding not found")
	case errors.Is(err, service.ErrTelegramPairingNotFound):
		return http.StatusNotFound, errorPayloadCode("telegram_pairing_not_found", "telegram pairing code not found")
	case errors.Is(err, service.ErrTelegramVaultUnavailable):
		return http.StatusServiceUnavailable, errorPayloadCode("telegram_vault_unavailable", "telegram secret vault is unavailable")
	case errors.Is(err, service.ErrTelegramWebhookUnauthorized):
		return http.StatusUnauthorized, errorPayloadCode("telegram_webhook_unauthorized", "invalid telegram webhook secret token")
	case errors.Is(err, service.ErrTelegramWebhookNotActive):
		return http.StatusNotFound, errorPayloadCode("telegram_webhook_not_active", "telegram bot webhook mode is not active")
	case errors.Is(err, service.ErrTelegramForbidden):
		return http.StatusForbidden, errorPayloadCode("forbidden", err.Error())
	case errors.Is(err, service.ErrRelayListenerNotFound):
		return http.StatusNotFound, errorPayload("relay listener not found")
	case errors.Is(err, service.ErrCertificateNotFound):
		return http.StatusNotFound, errorPayload("certificate not found")
	case errors.Is(err, service.ErrTaskNotFound):
		return http.StatusNotFound, errorPayload("task not found")
	case errors.Is(err, service.ErrL4Unsupported):
		return http.StatusBadRequest, errorPayload("agent does not support L4 rules")
	case errors.Is(err, service.ErrInvalidArgument):
		return http.StatusBadRequest, errorPayload(err.Error())
	default:
		return http.StatusInternalServerError, errorPayload("internal server error")
	}
}

func revisionErrorPayload(message, code string) map[string]any {
	payload := errorPayload(message)
	payload["code"] = code
	return payload
}

func trafficStatsDisabledPayload() map[string]any {
	return map[string]any{
		"error": service.ErrTrafficStatsDisabled.Error(),
		"code":  service.ErrCodeTrafficStatsDisabled,
	}
}

// newOwnedServiceCenter wires the service center on the router-owned store
// (tests and setups without an injected ServiceService) together with its
// periodic reconciler. It returns nil when the agent or relay services
// cannot back it.
func newOwnedServiceCenter(d Dependencies, store *storage.GormStore) (*service.ServiceService, *service.ServiceReconciler) {
	relays, ok := d.RelayListenerService.(interface {
		List(context.Context, string) ([]service.RelayListener, error)
		Create(context.Context, string, service.RelayListenerInput) (service.RelayListener, error)
		Delete(context.Context, string, int) (service.RelayListener, error)
		AccessRelaySecurity(context.Context) (service.AccessRelaySecurity, error)
	})
	if !ok || d.AgentService == nil || d.CertificateService == nil {
		return nil, nil
	}
	var tasks *service.TaskService
	if typed, ok := d.TaskService.(*service.TaskService); ok {
		tasks = typed
	}
	serviceCenter := service.NewServiceService(d.Config, service.ServiceServiceDeps{
		Store:  store,
		Agents: d.AgentService,
		Relays: relays,
		Certs:  d.CertificateService,
		Tasks:  tasks,
	})
	return serviceCenter, service.NewServiceReconciler(serviceCenter, 0, nil)
}
