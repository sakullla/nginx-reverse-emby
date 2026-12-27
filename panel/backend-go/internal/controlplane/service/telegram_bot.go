package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/secrets"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

const (
	TelegramModePolling = "polling"
	TelegramModeWebhook = "webhook"

	TelegramRoleReadonly = "readonly"
	TelegramRoleOperator = "operator"

	TelegramChatTypePrivate    = "private"
	TelegramChatTypeGroup      = "group"
	TelegramChatTypeSupergroup = "supergroup"

	TelegramPairingPending  = "pending"
	TelegramPairingClaimed  = "claimed"
	TelegramPairingApproved = "approved"
	TelegramPairingRejected = "rejected"
	TelegramPairingExpired  = "expired"

	DefaultTelegramAPIBase = "https://api.telegram.org"

	telegramPairingTTL             = 10 * time.Minute
	telegramPairingMaxActivePerBot = 5
	telegramBindRateLimitWindow    = time.Minute
	telegramBindRateLimitMax       = 5
	telegramUnauthorizedReplyTTL   = 5 * time.Minute
	telegramConfirmTTL             = 60 * time.Second
	telegramActionMenuTTL          = 30 * time.Minute
	telegramAlertActionTTL         = 24 * time.Hour
	telegramDiagnoseTimeout        = 5 * time.Minute
	telegramDefaultRequestTimeout  = 12 * time.Second
	telegramDefaultPollTimeoutSec  = 20
	telegramDefaultPollBackoffMin  = time.Second
	telegramDefaultPollBackoffMax  = 30 * time.Second
	telegramDefaultConflictBackoff = 30 * time.Second
	telegramMaxMessageRunes        = 3800
	telegramMaxCallbackTokens      = 2048
)

var (
	ErrTelegramBotNotFound         = errors.New("telegram bot not found")
	ErrTelegramBindingNotFound     = errors.New("telegram binding not found")
	ErrTelegramPairingNotFound     = errors.New("telegram pairing code not found")
	ErrTelegramVaultUnavailable    = errors.New("telegram secret vault is unavailable")
	ErrTelegramWebhookUnauthorized = errors.New("telegram webhook secret token is invalid")
	ErrTelegramWebhookNotActive    = errors.New("telegram bot webhook mode is not active")
	ErrTelegramForbidden           = errors.New("telegram operation forbidden")

	telegramWebhookSecretRe = regexp.MustCompile(`^[A-Za-z0-9_-]{16,256}$`)
	telegramBotPathTokenRe  = regexp.MustCompile(`(?i)/bot[0-9]+(?::|%3a)[A-Za-z0-9_-]+`)
	telegramURLUserInfoRe   = regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://)([^/\s@:]+):([^/\s@]+)@`)
)

// TelegramBotInUseError is returned when deleting a managed Telegram Bot that
// is still referenced by one or more alert channels without force=true.
type TelegramBotInUseError struct {
	BotID    string                  `json:"bot_id"`
	Channels []AlertChannelReference `json:"channels"`
}

func (e *TelegramBotInUseError) Error() string {
	return fmt.Sprintf("telegram bot %s is still referenced by %d alert channel(s)", e.BotID, len(e.Channels))
}

// TelegramStore defines persistence operations for Telegram Bots, bindings, and pairing codes.
type TelegramStore interface {
	ListTelegramBots(context.Context) ([]storage.TelegramBotRow, error)
	GetTelegramBot(context.Context, string) (storage.TelegramBotRow, bool, error)
	SaveTelegramBot(context.Context, storage.TelegramBotRow) error
	UpdateTelegramBotOffset(context.Context, string, int64) error
	UpdateTelegramBotIdentity(context.Context, string, int64, string, string) error
	DeleteTelegramBot(context.Context, string) (bool, error)
	ListTelegramBotBindings(context.Context, string) ([]storage.TelegramBotBindingRow, error)
	GetTelegramBotBinding(context.Context, string) (storage.TelegramBotBindingRow, bool, error)
	GetTelegramBotBindingByChat(context.Context, string, string) (storage.TelegramBotBindingRow, bool, error)
	SaveTelegramBotBinding(context.Context, storage.TelegramBotBindingRow, *storage.TelegramBotBindingRow) error
	DeleteTelegramBotBinding(context.Context, string) (bool, error)
	CountTelegramBotBindingsByBot(context.Context) (map[string]int, error)
	CreateTelegramPairingCode(context.Context, storage.TelegramPairingCodeRow) error
	GetTelegramPairingCode(context.Context, string) (storage.TelegramPairingCodeRow, bool, error)
	ListTelegramPairingCodes(context.Context, string) ([]storage.TelegramPairingCodeRow, error)
	CountActiveTelegramPairingCodes(context.Context, string, time.Time) (int64, error)
	CountClaimedTelegramPairingCodesByBot(context.Context, time.Time) (map[string]int, error)
	ClaimTelegramPairingCode(context.Context, string, string, storage.TelegramPairingClaim, time.Time) (storage.TelegramPairingCodeRow, bool, error)
	ApproveTelegramPairing(context.Context, string, storage.TelegramBotBindingRow, *storage.TelegramBotBindingRow, time.Time) (bool, error)
	UpdateTelegramPairingCodeStatus(context.Context, string, string, string) (bool, error)
	ExpireTelegramPairingCodes(context.Context, time.Time) (int64, error)
}

// TelegramAuditStore allows writing and querying audit events when AccessManager
// is not injected directly.
type TelegramAuditStore interface {
	AppendAuditEvent(context.Context, storage.AuditEventRow) error
}

// TelegramServiceAPI is the subset of ServiceService needed by Telegram interactive commands.
type TelegramServiceAPI interface {
	ListPage(context.Context, ServiceListQuery) (ServiceListPage, error)
	Get(context.Context, int) (ServiceView, error)
	Patch(context.Context, int, ServicePatch) (ServiceMutationResult, error)
	Retry(context.Context, int) (ServiceMutationResult, error)
}

// TelegramAgentAPI lists managed agents for /status and /nodes.
type TelegramAgentAPI interface {
	List(context.Context) ([]AgentSummary, error)
}

// TelegramCertificateAPI lists managed certificates for /status and /certs.
type TelegramCertificateAPI interface {
	List(context.Context, string) ([]ManagedCertificate, error)
}

// TelegramTaskAPI dispatches and awaits diagnostic tasks for /services -> diagnose.
type TelegramTaskAPI interface {
	CreateAndDispatchContext(context.Context, TaskCreateRequest) (TaskRecord, error)
	WaitForTask(context.Context, string) (TaskRecord, error)
}

// TelegramAlertAPI bridges TelegramBotService to AlertService for /alerts, /mute,
// and reference checks during Bot deletion.
type TelegramAlertAPI interface {
	QueryDeliveries(context.Context, AlertDeliveryQuery) (AlertDeliveryPage, error)
	GetMute(context.Context) (AlertMuteState, error)
	SetMute(context.Context, AlertMuteInput) (AlertMuteState, error)
	ClearMute(context.Context) (AlertMuteState, error)
	ListTelegramBotReferences(context.Context, string) ([]AlertChannelReference, error)
	CountChannelsByTelegramBot(context.Context) (map[string]int, error)
	DetachTelegramBotChannels(context.Context, string) (int, error)
}

// TelegramMCPClientSummary is a safe, zero-secret projection of an MCP client.
type TelegramMCPClientSummary struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Status         string   `json:"status"`
	IssuerID       string   `json:"issuer_id"`
	Actions        []string `json:"actions"`
	ResourceGroups []string `json:"resource_groups"`
	ExpiresAt      string   `json:"expires_at,omitempty"`
	LastUsedAt     string   `json:"last_used_at,omitempty"`
	RevokedAt      string   `json:"revoked_at,omitempty"`
}

// TelegramMCPAuditEntry is a safe projection of an MCP audit record.
type TelegramMCPAuditEntry struct {
	ID         string `json:"id"`
	ClientID   string `json:"client_id"`
	ClientName string `json:"client_name"`
	Tool       string `json:"tool"`
	Action     string `json:"action"`
	ServiceID  int    `json:"service_id,omitempty"`
	Decision   string `json:"decision"`
	Reason     string `json:"reason,omitempty"`
	CreatedAt  string `json:"created_at"`
}

// TelegramMCPSnapshot captures MCP global status and visible clients.
type TelegramMCPSnapshot struct {
	Enabled bool                       `json:"enabled"`
	Clients []TelegramMCPClientSummary `json:"clients"`
}

// TelegramMCPController decouples Telegram /mcp interactions from mcpserver.
type TelegramMCPController interface {
	Snapshot(ctx context.Context, actor authz.Actor) (TelegramMCPSnapshot, error)
	QueryAudit(ctx context.Context, actor authz.Actor, limit int) ([]TelegramMCPAuditEntry, error)
	RevokeClient(ctx context.Context, actor authz.Actor, clientID string) (TelegramMCPClientSummary, error)
}

type TelegramBotRuntimeStatus struct {
	State          string `json:"state"`
	ErrorCode      string `json:"error_code,omitempty"`
	LastError      string `json:"last_error,omitempty"`
	DiagnosticHint string `json:"diagnostic_hint,omitempty"`
	LastActivityAt string `json:"last_activity_at,omitempty"`
	LastPollAt     string `json:"last_poll_at,omitempty"`
	LastErrorAt    string `json:"last_error_at,omitempty"`
	WebhookActive  bool   `json:"webhook_active"`
	WebhookURL     string `json:"webhook_url,omitempty"`
}

type TelegramBot struct {
	ID                string                   `json:"id"`
	Name              string                   `json:"name"`
	Enabled           bool                     `json:"enabled"`
	Mode              string                   `json:"mode"`
	APIBaseURL        string                   `json:"api_base_url"`
	WebhookBaseURL    string                   `json:"webhook_base_url,omitempty"`
	ProxySummary      string                   `json:"proxy_summary,omitempty"`
	UnauthorizedReply bool                     `json:"unauthorized_reply"`
	HasBotToken       bool                     `json:"has_bot_token"`
	HasWebhookSecret  bool                     `json:"has_webhook_secret"`
	HasProxyURL       bool                     `json:"has_proxy_url"`
	SecretFields      []string                 `json:"secret_fields"`
	BotUserID         int64                    `json:"bot_user_id,omitempty"`
	BotUsername       string                   `json:"bot_username,omitempty"`
	BotDisplayName    string                   `json:"bot_display_name,omitempty"`
	IssuerID          string                   `json:"issuer_id,omitempty"`
	BindingCount      int                      `json:"binding_count"`
	PendingPairings   int                      `json:"pending_pairings"`
	AlertChannelCount int                      `json:"alert_channel_count"`
	Runtime           TelegramBotRuntimeStatus `json:"runtime"`
	CreatedAt         string                   `json:"created_at"`
	UpdatedAt         string                   `json:"updated_at"`
}

type TelegramOverview struct {
	TotalBots       int `json:"total_bots"`
	RunningBots     int `json:"running_bots"`
	ErrorBots       int `json:"error_bots"`
	TotalBindings   int `json:"total_bindings"`
	PendingPairings int `json:"pending_pairings"`
}

type TelegramBotInput struct {
	Name                string            `json:"name"`
	Enabled             *bool             `json:"enabled,omitempty"`
	Mode                string            `json:"mode,omitempty"`
	APIBaseURL          string            `json:"api_base_url,omitempty"`
	WebhookBaseURL      string            `json:"webhook_base_url,omitempty"`
	UnauthorizedReply   *bool             `json:"unauthorized_reply,omitempty"`
	Secrets             map[string]string `json:"secrets,omitempty"`
	ClearSecrets        []string          `json:"clear_secrets,omitempty"`
	RotateWebhookSecret bool              `json:"rotate_webhook_secret,omitempty"`
}

type TelegramBotVerifyInput struct {
	BotID        string            `json:"bot_id,omitempty"`
	APIBaseURL   string            `json:"api_base_url,omitempty"`
	Secrets      map[string]string `json:"secrets,omitempty"`
	ClearSecrets []string          `json:"clear_secrets,omitempty"`
}

type TelegramBotVerifyResult struct {
	OK             bool   `json:"ok"`
	BotUserID      int64  `json:"bot_user_id,omitempty"`
	BotUsername    string `json:"bot_username,omitempty"`
	BotDisplayName string `json:"bot_display_name,omitempty"`
	LatencyMS      int64  `json:"latency_ms"`
	Error          string `json:"error,omitempty"`
	Hint           string `json:"hint,omitempty"`
}

type TelegramBotBinding struct {
	Version        string   `json:"version"`
	ID             string   `json:"id"`
	BotID          string   `json:"bot_id"`
	ChatID         string   `json:"chat_id"`
	ChatType       string   `json:"chat_type"`
	ChatTitle      string   `json:"chat_title,omitempty"`
	AllowedUserIDs []string `json:"allowed_user_ids"`
	Role           string   `json:"role"`
	ResourceGroups []string `json:"resource_groups"`
	IssuerID       string   `json:"issuer_id,omitempty"`
	Enabled        bool     `json:"enabled"`
	CreatedAt      string   `json:"created_at"`
	UpdatedAt      string   `json:"updated_at"`
}

type TelegramBotBindingInput struct {
	BindingVersion string   `json:"binding_version,omitempty"`
	ChatID         string   `json:"chat_id"`
	ChatType       string   `json:"chat_type,omitempty"`
	ChatTitle      string   `json:"chat_title,omitempty"`
	AllowedUserIDs []string `json:"allowed_user_ids,omitempty"`
	Role           string   `json:"role,omitempty"`
	ResourceGroups []string `json:"resource_groups,omitempty"`
	Enabled        *bool    `json:"enabled,omitempty"`
}

type TelegramPairingCode struct {
	Code             string `json:"code"`
	BotID            string `json:"bot_id"`
	IssuerID         string `json:"issuer_id,omitempty"`
	Status           string `json:"status"`
	BindCommand      string `json:"bind_command"`
	ClaimedChatID    string `json:"claimed_chat_id,omitempty"`
	ClaimedChatType  string `json:"claimed_chat_type,omitempty"`
	ClaimedChatTitle string `json:"claimed_chat_title,omitempty"`
	ClaimedUserID    string `json:"claimed_user_id,omitempty"`
	ClaimedUsername  string `json:"claimed_username,omitempty"`
	ExpiresAt        string `json:"expires_at"`
	ClaimedAt        string `json:"claimed_at,omitempty"`
	CreatedAt        string `json:"created_at"`
}

type TelegramPairingApproveInput struct {
	BindingVersion string   `json:"binding_version,omitempty"`
	Role           string   `json:"role,omitempty"`
	ResourceGroups []string `json:"resource_groups,omitempty"`
	AllowedUserIDs []string `json:"allowed_user_ids,omitempty"`
	ChatTitle      string   `json:"chat_title,omitempty"`
}

type TelegramBotServiceOptions struct {
	AccessManager       *authz.Manager
	AuditStore          TelegramAuditStore
	Services            TelegramServiceAPI
	Agents              TelegramAgentAPI
	Certificates        TelegramCertificateAPI
	Tasks               TelegramTaskAPI
	Alerts              TelegramAlertAPI
	MCP                 TelegramMCPController
	PanelToken          string
	HTTPClient          *http.Client
	AllowPrivateTargets bool
	Now                 func() time.Time
	Timezone            string
	RequestTimeout      time.Duration
	PollTimeoutSeconds  int
	PollBackoffMin      time.Duration
	PollBackoffMax      time.Duration
	PollConflictBackoff time.Duration
	DiagnoseTimeout     time.Duration
	Logger              *log.Logger
}

type botWorkerHandle struct {
	cancel context.CancelFunc
	done   chan struct{}
}

type TelegramBotService struct {
	store               TelegramStore
	vault               *secrets.Vault
	accessManager       *authz.Manager
	auditStore          TelegramAuditStore
	services            TelegramServiceAPI
	agents              TelegramAgentAPI
	certificates        TelegramCertificateAPI
	tasks               TelegramTaskAPI
	alerts              TelegramAlertAPI
	mcp                 TelegramMCPController
	panelToken          string
	customHTTPClient    *http.Client
	allowPrivateTargets bool
	now                 func() time.Time
	displayClock        telegramClock
	requestTimeout      time.Duration
	pollTimeoutSec      int
	pollBackoffMin      time.Duration
	pollBackoffMax      time.Duration
	pollConflictBackoff time.Duration
	diagnoseTimeout     time.Duration
	logger              *log.Logger

	mu              sync.Mutex
	rootCtx         context.Context
	rootCancel      context.CancelFunc
	started         bool
	closed          bool
	workers         map[string]*botWorkerHandle
	runtimeStatus   map[string]TelegramBotRuntimeStatus
	wg              sync.WaitGroup
	bindAttempts    map[string][]time.Time
	unauthReplyMemo map[string]time.Time
	callbackTokens  map[string]telegramCallbackToken
	confirmTokens   map[string]telegramConfirmToken
}

func NewTelegramBotService(store TelegramStore, vault *secrets.Vault, opts TelegramBotServiceOptions) *TelegramBotService {
	now := opts.Now
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	reqTimeout := opts.RequestTimeout
	if reqTimeout <= 0 {
		reqTimeout = telegramDefaultRequestTimeout
	}
	pollTimeoutSec := opts.PollTimeoutSeconds
	if pollTimeoutSec <= 0 {
		pollTimeoutSec = telegramDefaultPollTimeoutSec
	}
	backoffMin := opts.PollBackoffMin
	if backoffMin <= 0 {
		backoffMin = telegramDefaultPollBackoffMin
	}
	backoffMax := opts.PollBackoffMax
	if backoffMax <= 0 {
		backoffMax = telegramDefaultPollBackoffMax
	}
	conflictBackoff := opts.PollConflictBackoff
	if conflictBackoff <= 0 {
		conflictBackoff = telegramDefaultConflictBackoff
	}
	diagTimeout := opts.DiagnoseTimeout
	if diagTimeout <= 0 {
		diagTimeout = telegramDiagnoseTimeout
	}
	logger := opts.Logger
	if logger == nil {
		logger = log.Default()
	}
	rootCtx, rootCancel := context.WithCancel(context.Background())
	return &TelegramBotService{
		store:               store,
		vault:               vault,
		accessManager:       opts.AccessManager,
		auditStore:          opts.AuditStore,
		services:            opts.Services,
		agents:              opts.Agents,
		certificates:        opts.Certificates,
		tasks:               opts.Tasks,
		alerts:              opts.Alerts,
		mcp:                 opts.MCP,
		panelToken:          strings.TrimSpace(opts.PanelToken),
		customHTTPClient:    opts.HTTPClient,
		allowPrivateTargets: opts.AllowPrivateTargets,
		now:                 now,
		displayClock:        newTelegramClock(opts.Timezone),
		requestTimeout:      reqTimeout,
		pollTimeoutSec:      pollTimeoutSec,
		pollBackoffMin:      backoffMin,
		pollBackoffMax:      backoffMax,
		pollConflictBackoff: conflictBackoff,
		diagnoseTimeout:     diagTimeout,
		logger:              logger,
		rootCtx:             rootCtx,
		rootCancel:          rootCancel,
		workers:             make(map[string]*botWorkerHandle),
		runtimeStatus:       make(map[string]TelegramBotRuntimeStatus),
		bindAttempts:        make(map[string][]time.Time),
		unauthReplyMemo:     make(map[string]time.Time),
		callbackTokens:      make(map[string]telegramCallbackToken),
		confirmTokens:       make(map[string]telegramConfirmToken),
	}
}

// SetMCPController attaches or replaces the decoupled MCP controller used by /mcp.
func (s *TelegramBotService) SetMCPController(ctrl TelegramMCPController) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.mcp = ctrl
	s.mu.Unlock()
}

func (s *TelegramBotService) getMCPController() TelegramMCPController {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mcp
}

// SetAlertAPI attaches or replaces the AlertService bridge.
func (s *TelegramBotService) SetAlertAPI(alerts TelegramAlertAPI) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.alerts = alerts
	s.mu.Unlock()
}

func (s *TelegramBotService) getAlertAPI() TelegramAlertAPI {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.alerts
}

// ListBots returns all managed Telegram Bots (zero plaintext secrets) along with
// aggregate runtime and authorization counts.
func (s *TelegramBotService) ListBots(ctx context.Context) ([]TelegramBot, TelegramOverview, error) {
	rows, err := s.store.ListTelegramBots(ctx)
	if err != nil {
		return nil, TelegramOverview{}, err
	}
	bindingCounts, err := s.store.CountTelegramBotBindingsByBot(ctx)
	if err != nil {
		return nil, TelegramOverview{}, err
	}
	pendingPairings, err := s.store.CountClaimedTelegramPairingCodesByBot(ctx, s.now().UTC())
	if err != nil {
		return nil, TelegramOverview{}, err
	}
	alertCounts := map[string]int{}
	if alerts := s.getAlertAPI(); alerts != nil {
		if counts, countErr := alerts.CountChannelsByTelegramBot(ctx); countErr == nil {
			alertCounts = counts
		}
	}

	overview := TelegramOverview{TotalBots: len(rows)}
	bots := make([]TelegramBot, 0, len(rows))
	for _, row := range rows {
		bot := s.botDTOFromRow(row, bindingCounts[row.ID], pendingPairings[row.ID], alertCounts[row.ID])
		bots = append(bots, bot)
		overview.TotalBindings += bot.BindingCount
		overview.PendingPairings += bot.PendingPairings
		if bot.Enabled && (bot.Runtime.State == "running" || bot.Runtime.State == "webhook_ready") {
			overview.RunningBots++
		}
		if bot.Runtime.State == "error" {
			overview.ErrorBots++
		}
	}
	return bots, overview, nil
}

// GetBot returns a single managed Telegram Bot with redacted metadata and runtime status.
func (s *TelegramBotService) GetBot(ctx context.Context, id string) (TelegramBot, error) {
	row, found, err := s.store.GetTelegramBot(ctx, id)
	if err != nil {
		return TelegramBot{}, err
	}
	if !found {
		return TelegramBot{}, ErrTelegramBotNotFound
	}
	bindingCounts, _ := s.store.CountTelegramBotBindingsByBot(ctx)
	pendingPairings, _ := s.store.CountClaimedTelegramPairingCodesByBot(ctx, s.now().UTC())
	alertCount := 0
	if alerts := s.getAlertAPI(); alerts != nil {
		if refs, err := alerts.ListTelegramBotReferences(ctx, row.ID); err == nil {
			alertCount = len(refs)
		}
	}
	return s.botDTOFromRow(row, bindingCounts[row.ID], pendingPairings[row.ID], alertCount), nil
}

// CreateBot validates config, encrypts credentials into Secret Vault, persists
// the new bot, and starts/syncs its runtime when enabled.
func (s *TelegramBotService) CreateBot(ctx context.Context, actor authz.Actor, input TelegramBotInput) (TelegramBot, error) {
	botID := randomTelegramID("tgbot")
	row, resolvedSecrets, err := s.prepareBotRow(ctx, botID, actor, nil, input)
	if err != nil {
		return TelegramBot{}, err
	}
	defer clearStringMap(resolvedSecrets)

	// Best-effort getMe to populate username/display name on creation if reachable.
	if me, err := s.callGetMe(ctx, row.APIBaseURL, resolvedSecrets["bot_token"], resolvedSecrets["proxy_url"]); err == nil {
		row.BotUserID = me.ID
		row.BotUsername = me.Username
		row.BotDisplayName = me.DisplayName()
	}

	if err := s.store.SaveTelegramBot(ctx, row); err != nil {
		return TelegramBot{}, err
	}
	s.reconcileBotRuntime(ctx, row, "", resolvedSecrets)
	return s.GetBot(ctx, row.ID)
}

// UpdateBot updates a managed Telegram Bot, rotating Vault secrets when supplied
// and preserving omitted secrets.
func (s *TelegramBotService) UpdateBot(ctx context.Context, actor authz.Actor, id string, input TelegramBotInput) (TelegramBot, error) {
	existing, found, err := s.store.GetTelegramBot(ctx, id)
	if err != nil {
		return TelegramBot{}, err
	}
	if !found {
		return TelegramBot{}, ErrTelegramBotNotFound
	}
	row, resolvedSecrets, err := s.prepareBotRow(ctx, existing.ID, actor, &existing, input)
	if err != nil {
		return TelegramBot{}, err
	}
	defer clearStringMap(resolvedSecrets)

	// Refresh identity if bot_token changed or identity is still empty.
	if row.BotUserID == 0 || strings.TrimSpace(input.Secrets["bot_token"]) != "" {
		if me, err := s.callGetMe(ctx, row.APIBaseURL, resolvedSecrets["bot_token"], resolvedSecrets["proxy_url"]); err == nil {
			row.BotUserID = me.ID
			row.BotUsername = me.Username
			row.BotDisplayName = me.DisplayName()
		}
	}

	if err := s.store.SaveTelegramBot(ctx, row); err != nil {
		return TelegramBot{}, err
	}
	s.reconcileBotRuntime(ctx, row, existing.Mode, resolvedSecrets)
	return s.GetBot(ctx, row.ID)
}

// ToggleBot quickly enables or disables a managed Telegram Bot.
func (s *TelegramBotService) ToggleBot(ctx context.Context, actor authz.Actor, id string, enabled *bool) (TelegramBot, error) {
	existing, found, err := s.store.GetTelegramBot(ctx, id)
	if err != nil {
		return TelegramBot{}, err
	}
	if !found {
		return TelegramBot{}, ErrTelegramBotNotFound
	}
	nextEnabled := !existing.Enabled
	if enabled != nil {
		nextEnabled = *enabled
	}
	if nextEnabled == existing.Enabled {
		return s.GetBot(ctx, existing.ID)
	}
	resolvedSecrets, err := s.resolveBotSecrets(ctx, existing.SecretRef)
	if err != nil {
		return TelegramBot{}, err
	}
	defer clearStringMap(resolvedSecrets)

	existing.Enabled = nextEnabled
	existing.UpdatedAt = s.now().UTC().Truncate(time.Microsecond)
	if err := s.store.SaveTelegramBot(ctx, existing); err != nil {
		return TelegramBot{}, err
	}
	s.reconcileBotRuntime(ctx, existing, existing.Mode, resolvedSecrets)
	return s.GetBot(ctx, existing.ID)
}

// DeleteBot removes a managed Telegram Bot. When referenced by alert channels
// and force is false, it returns *TelegramBotInUseError (HTTP 409) listing the
// affected channels. When force is true, referencing channels are detached and
// disabled before deleting the bot and clearing its Vault secret.
func (s *TelegramBotService) DeleteBot(ctx context.Context, actor authz.Actor, id string, force bool) error {
	existing, found, err := s.store.GetTelegramBot(ctx, id)
	if err != nil {
		return err
	}
	if !found {
		return ErrTelegramBotNotFound
	}
	if alerts := s.getAlertAPI(); alerts != nil {
		refs, err := alerts.ListTelegramBotReferences(ctx, existing.ID)
		if err != nil {
			return err
		}
		if len(refs) > 0 {
			if !force {
				return &TelegramBotInUseError{BotID: existing.ID, Channels: refs}
			}
			if _, err := alerts.DetachTelegramBotChannels(ctx, existing.ID); err != nil {
				return err
			}
		}
	}

	s.stopBotWorker(existing.ID)

	// Best-effort deleteWebhook when removing a webhook bot.
	if existing.Mode == TelegramModeWebhook && existing.SecretRef != "" && s.vault != nil {
		if sec, err := s.resolveBotSecrets(ctx, existing.SecretRef); err == nil {
			delCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			_ = s.callDeleteWebhook(delCtx, existing.APIBaseURL, sec["bot_token"], sec["proxy_url"])
			cancel()
			clearStringMap(sec)
		}
	}

	// Overwrite Vault secret with empty JSON before deleting DB row.
	if existing.SecretRef != "" && s.vault != nil {
		_, _ = s.vault.Rotate(ctx, telegramVaultOpCtx(existing.ID), existing.SecretRef, "{}")
	}

	deleted, err := s.store.DeleteTelegramBot(ctx, existing.ID)
	if err != nil {
		return err
	}
	if !deleted {
		return ErrTelegramBotNotFound
	}

	s.mu.Lock()
	delete(s.runtimeStatus, existing.ID)
	s.mu.Unlock()
	return nil
}

// VerifyBotDraft verifies bot_token + api_base_url + proxy_url via getMe before
// saving, optionally merging stored Vault credentials from an existing bot_id.
func (s *TelegramBotService) VerifyBotDraft(ctx context.Context, input TelegramBotVerifyInput) (TelegramBotVerifyResult, error) {
	var existing *storage.TelegramBotRow
	if botID := strings.TrimSpace(input.BotID); botID != "" {
		row, found, err := s.store.GetTelegramBot(ctx, botID)
		if err != nil {
			return TelegramBotVerifyResult{}, err
		}
		if !found {
			return TelegramBotVerifyResult{}, ErrTelegramBotNotFound
		}
		existing = &row
	}

	apiBase := strings.TrimRight(strings.TrimSpace(input.APIBaseURL), "/")
	if apiBase == "" && existing != nil {
		apiBase = existing.APIBaseURL
	}
	if apiBase == "" {
		apiBase = DefaultTelegramAPIBase
	}
	if err := validateOutboundHTTPURL(apiBase, s.allowPrivateTargets); err != nil {
		return TelegramBotVerifyResult{}, err
	}

	merged, err := s.resolveDraftBotSecrets(ctx, existing, input.Secrets, input.ClearSecrets)
	if err != nil {
		return TelegramBotVerifyResult{}, err
	}
	defer clearStringMap(merged)

	botToken := strings.TrimSpace(merged["bot_token"])
	if botToken == "" {
		return TelegramBotVerifyResult{}, fmt.Errorf("%w: bot_token is required", ErrInvalidArgument)
	}
	proxyURL := strings.TrimSpace(merged["proxy_url"])
	if proxyURL != "" {
		if _, err := validateOutboundProxyURL(proxyURL, s.allowPrivateTargets); err != nil {
			return TelegramBotVerifyResult{}, err
		}
	}

	started := s.now()
	me, callErr := s.callGetMe(ctx, apiBase, botToken, proxyURL)
	latencyMS := s.now().Sub(started).Milliseconds()
	if latencyMS < 0 {
		latencyMS = 0
	}
	if callErr != nil {
		_, hint := classifyTelegramError(callErr)
		return TelegramBotVerifyResult{
			OK:        false,
			LatencyMS: latencyMS,
			Error:     redactTelegramString(callErr.Error(), merged),
			Hint:      hint,
		}, nil
	}
	if existing != nil {
		_ = s.store.UpdateTelegramBotIdentity(ctx, existing.ID, me.ID, me.Username, me.DisplayName())
	}
	return TelegramBotVerifyResult{
		OK:             true,
		BotUserID:      me.ID,
		BotUsername:    me.Username,
		BotDisplayName: me.DisplayName(),
		LatencyMS:      latencyMS,
	}, nil
}

// TestBot runs a read-only getMe probe against a saved managed Telegram Bot.
func (s *TelegramBotService) TestBot(ctx context.Context, botID string) (TelegramBotVerifyResult, error) {
	return s.VerifyBotDraft(ctx, TelegramBotVerifyInput{BotID: botID})
}

// SyncBotCommands explicitly pushes defaultTelegramCommands via setMyCommands
// and refreshes webhook registration when in webhook mode.
func (s *TelegramBotService) SyncBotCommands(ctx context.Context, botID string) (TelegramBot, error) {
	row, found, err := s.store.GetTelegramBot(ctx, botID)
	if err != nil {
		return TelegramBot{}, err
	}
	if !found {
		return TelegramBot{}, ErrTelegramBotNotFound
	}
	sec, err := s.resolveBotSecrets(ctx, row.SecretRef)
	if err != nil {
		return TelegramBot{}, err
	}
	defer clearStringMap(sec)

	if expected, ok := ctx.Value(notificationSnapshotKey{}).(NotificationSnapshot); ok && expected.Bot != syncDigest(row, sec) {
		return TelegramBot{}, ErrConflict
	}
	if err := s.callSetMyCommands(ctx, row.APIBaseURL, sec["bot_token"], sec["proxy_url"]); err != nil {
		return TelegramBot{}, fmt.Errorf("sync commands failed: %s", redactTelegramString(err.Error(), sec))
	}
	if row.Mode == TelegramModePolling {
		if err := s.callDeleteWebhook(ctx, row.APIBaseURL, sec["bot_token"], sec["proxy_url"]); err != nil {
			return TelegramBot{}, fmt.Errorf("sync polling failed: %s", redactTelegramString(err.Error(), sec))
		}
	}
	if row.Enabled && row.Mode == TelegramModeWebhook {
		webhookURL := s.botWebhookURL(row)
		if err := s.callSetWebhook(ctx, row.APIBaseURL, sec["bot_token"], sec["proxy_url"], webhookURL, sec["webhook_secret"]); err != nil {
			s.setRuntimeError(row.ID, "webhook_error", redactTelegramString(err.Error(), sec), "同步 Webhook 失败，请检查公网 HTTPS 回调地址是否可达。")
			return TelegramBot{}, fmt.Errorf("sync webhook failed: %s", redactTelegramString(err.Error(), sec))
		}
		s.setRuntimeWebhookReady(row.ID, webhookURL)
	}
	if me, err := s.callGetMe(ctx, row.APIBaseURL, sec["bot_token"], sec["proxy_url"]); err == nil {
		_ = s.store.UpdateTelegramBotIdentity(ctx, row.ID, me.ID, me.Username, me.DisplayName())
	}
	return s.GetBot(ctx, row.ID)
}

// ResolveBotForAlert implements TelegramBotResolver so AlertService can reuse
// managed bot tokens, api_base_url, and proxy_url without duplicating secrets.
func (s *TelegramBotService) ResolveBotForAlert(ctx context.Context, botID string) (ResolvedTelegramBot, error) {
	row, found, err := s.store.GetTelegramBot(ctx, botID)
	if err != nil {
		return ResolvedTelegramBot{}, err
	}
	if !found {
		return ResolvedTelegramBot{}, ErrTelegramBotNotFound
	}
	sec, err := s.resolveBotSecrets(ctx, row.SecretRef)
	if err != nil {
		return ResolvedTelegramBot{}, err
	}
	defer clearStringMap(sec)

	return ResolvedTelegramBot{
		BotID:       row.ID,
		Name:        row.Name,
		BotUsername: row.BotUsername,
		Enabled:     row.Enabled,
		BotToken:    sec["bot_token"],
		APIBaseURL:  row.APIBaseURL,
		ProxyURL:    sec["proxy_url"],
	}, nil
}

// --- Bindings CRUD ---

func (s *TelegramBotService) ListBindings(ctx context.Context, botID string) ([]TelegramBotBinding, error) {
	if _, found, err := s.store.GetTelegramBot(ctx, botID); err != nil {
		return nil, err
	} else if !found {
		return nil, ErrTelegramBotNotFound
	}
	rows, err := s.store.ListTelegramBotBindings(ctx, botID)
	if err != nil {
		return nil, err
	}
	out := make([]TelegramBotBinding, 0, len(rows))
	for _, row := range rows {
		out = append(out, telegramBindingFromRow(row))
	}
	return out, nil
}

func telegramBindingError(err error) error {
	if errors.Is(err, storage.ErrTelegramBindingChanged) {
		return fmt.Errorf("%w: refresh the chat authorization before editing", ErrConflict)
	}
	return err
}

func (s *TelegramBotService) CreateBinding(ctx context.Context, actor authz.Actor, botID string, input TelegramBotBindingInput) (TelegramBotBinding, error) {
	if _, found, err := s.store.GetTelegramBot(ctx, botID); err != nil {
		return TelegramBotBinding{}, err
	} else if !found {
		return TelegramBotBinding{}, ErrTelegramBotNotFound
	}
	row, err := s.prepareBindingRow(actor, botID, nil, input)
	if err != nil {
		return TelegramBotBinding{}, err
	}
	if err := s.store.SaveTelegramBotBinding(ctx, row, nil); err != nil {
		return TelegramBotBinding{}, telegramBindingError(err)
	}
	s.invalidateChatActions(botID, row.ChatID)
	return telegramBindingFromRow(row), nil
}

func (s *TelegramBotService) UpdateBinding(ctx context.Context, actor authz.Actor, botID, bindingID string, input TelegramBotBindingInput) (TelegramBotBinding, error) {
	existing, found, err := s.store.GetTelegramBotBinding(ctx, bindingID)
	if err != nil {
		return TelegramBotBinding{}, err
	}
	if !found || existing.BotID != strings.TrimSpace(botID) {
		return TelegramBotBinding{}, ErrTelegramBindingNotFound
	}
	if input.BindingVersion != telegramBindingVersion(existing) {
		return TelegramBotBinding{}, ErrConflict
	}
	if strings.TrimSpace(input.ChatID) == "" {
		input.ChatID = existing.ChatID
	}
	if strings.TrimSpace(input.ChatID) != existing.ChatID {
		return TelegramBotBinding{}, fmt.Errorf("%w: chat ID cannot be changed", ErrInvalidArgument)
	}
	row, err := s.prepareBindingRow(actor, existing.BotID, &existing, input)
	if err != nil {
		return TelegramBotBinding{}, err
	}
	if err := s.store.SaveTelegramBotBinding(ctx, row, &existing); err != nil {
		return TelegramBotBinding{}, telegramBindingError(err)
	}
	s.invalidateChatActions(botID, row.ChatID)
	return telegramBindingFromRow(row), nil
}

func (s *TelegramBotService) DeleteBinding(ctx context.Context, botID, bindingID string) error {
	existing, found, err := s.store.GetTelegramBotBinding(ctx, bindingID)
	if err != nil {
		return err
	}
	if !found || existing.BotID != strings.TrimSpace(botID) {
		return ErrTelegramBindingNotFound
	}
	deleted, err := s.store.DeleteTelegramBotBinding(ctx, existing.ID)
	if err != nil {
		return err
	}
	if !deleted {
		return ErrTelegramBindingNotFound
	}
	s.invalidateChatActions(botID, existing.ChatID)
	return nil
}

// --- Pairing Codes ---

func (s *TelegramBotService) ListPairingCodes(ctx context.Context, botID string) ([]TelegramPairingCode, error) {
	if _, found, err := s.store.GetTelegramBot(ctx, botID); err != nil {
		return nil, err
	} else if !found {
		return nil, ErrTelegramBotNotFound
	}
	now := s.now().UTC()
	_, _ = s.store.ExpireTelegramPairingCodes(ctx, now)
	rows, err := s.store.ListTelegramPairingCodes(ctx, botID)
	if err != nil {
		return nil, err
	}
	out := make([]TelegramPairingCode, 0, len(rows))
	for _, row := range rows {
		out = append(out, telegramPairingFromRow(row, now))
	}
	return out, nil
}

func (s *TelegramBotService) CreatePairingCode(ctx context.Context, actor authz.Actor, botID string) (TelegramPairingCode, error) {
	if _, found, err := s.store.GetTelegramBot(ctx, botID); err != nil {
		return TelegramPairingCode{}, err
	} else if !found {
		return TelegramBotBindingErrorPairing(ErrTelegramBotNotFound)
	}
	now := s.now().UTC().Truncate(time.Microsecond)
	_, _ = s.store.ExpireTelegramPairingCodes(ctx, now)

	activeCount, err := s.store.CountActiveTelegramPairingCodes(ctx, botID, now)
	if err != nil {
		return TelegramPairingCode{}, err
	}
	if activeCount >= telegramPairingMaxActivePerBot {
		return TelegramPairingCode{}, fmt.Errorf("%w: too many active pairing codes for this bot (max %d)", ErrConflict, telegramPairingMaxActivePerBot)
	}

	code := randomTelegramPairingCode(8)
	row := storage.TelegramPairingCodeRow{
		Code:      code,
		BotID:     botID,
		IssuerID:  actorIssuerID(actor),
		Status:    TelegramPairingPending,
		ExpiresAt: now.Add(telegramPairingTTL),
		CreatedAt: now,
	}
	if err := s.store.CreateTelegramPairingCode(ctx, row); err != nil {
		return TelegramPairingCode{}, err
	}
	return telegramPairingFromRow(row, now), nil
}

func TelegramBotBindingErrorPairing(err error) (TelegramPairingCode, error) {
	return TelegramPairingCode{}, err
}

func (s *TelegramBotService) ApprovePairingCode(ctx context.Context, actor authz.Actor, botID, code string, input TelegramPairingApproveInput) (TelegramBotBinding, TelegramPairingCode, error) {
	code = strings.ToUpper(strings.TrimSpace(code))
	now := s.now().UTC()
	_, _ = s.store.ExpireTelegramPairingCodes(ctx, now)

	pair, found, err := s.store.GetTelegramPairingCode(ctx, code)
	if err != nil {
		return TelegramBotBinding{}, TelegramPairingCode{}, err
	}
	if !found || pair.BotID != strings.TrimSpace(botID) {
		return TelegramBotBinding{}, TelegramPairingCode{}, ErrTelegramPairingNotFound
	}
	if pair.Status != TelegramPairingClaimed || !pair.ExpiresAt.After(now) {
		return TelegramBotBinding{}, TelegramPairingCode{}, fmt.Errorf("%w: pairing code is not awaiting approval (status=%s)", ErrConflict, pair.Status)
	}
	if strings.TrimSpace(pair.ClaimedChatID) == "" {
		return TelegramBotBinding{}, TelegramPairingCode{}, fmt.Errorf("%w: pairing code has no claimed chat", ErrConflict)
	}

	role := strings.ToLower(strings.TrimSpace(input.Role))
	if role == "" {
		role = TelegramRoleReadonly
	}
	title := strings.TrimSpace(input.ChatTitle)
	if title == "" {
		title = pair.ClaimedChatTitle
	}
	if title == "" && pair.ClaimedUsername != "" {
		title = "@" + pair.ClaimedUsername
	}
	if !validTelegramIdentity(pair.ClaimedChatType, pair.ClaimedChatID, pair.ClaimedUserID) {
		return TelegramBotBinding{}, TelegramPairingCode{}, fmt.Errorf("%w: invalid pairing identity", ErrInvalidArgument)
	}
	// Retain the verified claimant on read-only groups for a later promotion.
	if pair.ClaimedChatType != TelegramChatTypePrivate && input.AllowedUserIDs == nil {
		input.AllowedUserIDs = []string{pair.ClaimedUserID}
	}
	enabled := true
	bindingInput := TelegramBotBindingInput{
		ChatID:         pair.ClaimedChatID,
		ChatType:       pair.ClaimedChatType,
		ChatTitle:      title,
		AllowedUserIDs: input.AllowedUserIDs,
		Role:           role,
		ResourceGroups: input.ResourceGroups,
		Enabled:        &enabled,
	}
	// Approval can change the role and members. Re-pairing a scoped chat
	// inherits the existing resource restriction unless explicitly supplied.
	var previous *storage.TelegramBotBindingRow
	if existing, found, err := s.store.GetTelegramBotBindingByChat(ctx, botID, pair.ClaimedChatID); err != nil {
		return TelegramBotBinding{}, TelegramPairingCode{}, err
	} else if found {
		if input.BindingVersion != telegramBindingVersion(existing) {
			return TelegramBotBinding{}, TelegramPairingCode{}, ErrConflict
		}
		previous = &existing
	} else if input.BindingVersion != "" {
		// The chat was revoked after the operator opened the approval screen.
		return TelegramBotBinding{}, TelegramPairingCode{}, ErrConflict
	}
	bindingRow, err := s.prepareBindingRow(actor, botID, previous, bindingInput)
	if err != nil {
		return TelegramBotBinding{}, TelegramPairingCode{}, err
	}

	ok, err := s.store.ApproveTelegramPairing(ctx, pair.Code, bindingRow, previous, s.now().UTC())
	if err != nil {
		return TelegramBotBinding{}, TelegramPairingCode{}, telegramBindingError(err)
	}
	if !ok {
		return TelegramBotBinding{}, TelegramPairingCode{}, fmt.Errorf("%w: pairing code already processed", ErrConflict)
	}
	s.invalidateChatActions(botID, bindingRow.ChatID)
	pair.Status = TelegramPairingApproved
	s.auditTelegram(ctx, actor, "telegram.bot.pairing_approved", botID, "succeeded", "", map[string]any{
		"chat_id":    maskTelegramID(pair.ClaimedChatID),
		"role":       bindingRow.Role,
		"binding_id": bindingRow.ID,
	})

	// Best-effort notify the Telegram chat that pairing was approved.
	if botRow, ok, _ := s.store.GetTelegramBot(ctx, botID); ok && botRow.Enabled {
		if sec, err := s.resolveBotSecrets(ctx, botRow.SecretRef); err == nil {
			roleLabel := "只读"
			if bindingRow.Role == TelegramRoleOperator {
				roleLabel = "运维"
				if bindingRow.ChatType != TelegramChatTypePrivate {
					roleLabel = "仅选定成员可运维，其余成员只读"
				}
			}
			msg := fmt.Sprintf("✅ 配对已核准！当前会话权限：<b>%s</b>。\n发送 /status 或 /help 开始使用。", roleLabel)
			sendCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			_ = s.callSendMessage(sendCtx, botRow.APIBaseURL, sec["bot_token"], sec["proxy_url"], map[string]any{
				"chat_id":    pair.ClaimedChatID,
				"text":       msg,
				"parse_mode": "HTML",
			})
			cancel()
			clearStringMap(sec)
		}
	}

	return telegramBindingFromRow(bindingRow), telegramPairingFromRow(pair, now), nil
}

func (s *TelegramBotService) RejectPairingCode(ctx context.Context, actor authz.Actor, botID, code string) (TelegramPairingCode, error) {
	code = strings.ToUpper(strings.TrimSpace(code))
	now := s.now().UTC()
	pair, found, err := s.store.GetTelegramPairingCode(ctx, code)
	if err != nil {
		return TelegramPairingCode{}, err
	}
	if !found || pair.BotID != strings.TrimSpace(botID) {
		return TelegramPairingCode{}, ErrTelegramPairingNotFound
	}
	if pair.Status != TelegramPairingPending && pair.Status != TelegramPairingClaimed {
		return TelegramPairingCode{}, fmt.Errorf("%w: pairing code cannot be rejected from status %s", ErrConflict, pair.Status)
	}
	ok, err := s.store.UpdateTelegramPairingCodeStatus(ctx, pair.Code, pair.Status, TelegramPairingRejected)
	if err != nil {
		return TelegramPairingCode{}, err
	}
	if !ok {
		return TelegramPairingCode{}, fmt.Errorf("%w: pairing code already processed", ErrConflict)
	}
	pair.Status = TelegramPairingRejected
	s.auditTelegram(ctx, actor, "telegram.bot.pairing_rejected", botID, "succeeded", "", map[string]any{
		"chat_id": maskTelegramID(pair.ClaimedChatID),
	})
	return telegramPairingFromRow(pair, now), nil
}

// --- Real-Time Authorization & Resource-Group Intersection ---

type telegramEffectiveAccess struct {
	Actor           authz.Actor
	Binding         TelegramBotBinding
	RestrictGroups  bool
	AllowedGroupSet map[string]struct{}
	CanRead         bool
	CanOperate      bool
	CanRevokeMCP    bool
}

func (a telegramEffectiveAccess) CanAccessGroup(groupID string) bool {
	if a.RestrictGroups {
		_, ok := a.AllowedGroupSet[groupID]
		return ok
	}
	return a.Actor.CanAccessGroup(groupID)
}

func validTelegramUserID(id string) bool {
	n, err := strconv.ParseInt(id, 10, 64)
	return err == nil && n > 0 && strconv.FormatInt(n, 10) == id
}

func validTelegramIdentity(kind, chatID, userID string) bool {
	if !validTelegramUserID(userID) {
		return false
	}
	switch kind {
	case TelegramChatTypePrivate:
		return chatID == userID
	case TelegramChatTypeGroup, TelegramChatTypeSupergroup:
		return strings.HasPrefix(chatID, "-") && validTelegramUserID(chatID[1:])
	}
	return false
}

func (a telegramEffectiveAccess) CanUserWrite(userID string) bool {
	if !a.CanOperate || !validTelegramIdentity(a.Binding.ChatType, a.Binding.ChatID, userID) {
		return false
	}
	return a.Binding.ChatType == TelegramChatTypePrivate || slices.Contains(a.Binding.AllowedUserIDs, userID)
}

func (s *TelegramBotService) resolveBindingAccess(ctx context.Context, binding TelegramBotBinding) (telegramEffectiveAccess, error) {
	if !binding.Enabled {
		return telegramEffectiveAccess{}, ErrTelegramForbidden
	}
	actor, err := s.resolveIssuerActor(ctx, binding.IssuerID)
	if err != nil {
		return telegramEffectiveAccess{}, ErrTelegramForbidden
	}

	canRead := actor.Has(authz.PermissionResourceRead)
	canOperate := binding.Role == TelegramRoleOperator && actor.Has(authz.PermissionResourceWrite)
	canRevokeMCP := canOperate && actor.Has(authz.PermissionSystemAdmin)

	eff := telegramEffectiveAccess{
		Actor:        actor,
		Binding:      binding,
		CanRead:      canRead,
		CanOperate:   canOperate,
		CanRevokeMCP: canRevokeMCP,
	}

	if len(binding.ResourceGroups) > 0 {
		eff.RestrictGroups = true
		eff.AllowedGroupSet = make(map[string]struct{}, len(binding.ResourceGroups))
		intersected := make([]string, 0, len(binding.ResourceGroups))
		for _, g := range binding.ResourceGroups {
			g = strings.TrimSpace(g)
			if g == "" {
				continue
			}
			if actor.CanAccessGroup(g) {
				eff.AllowedGroupSet[g] = struct{}{}
				intersected = append(intersected, g)
			}
		}
		eff.Actor.VisibleResourceGroups = intersected
	}
	return eff, nil
}

func (s *TelegramBotService) resolveIssuerActor(ctx context.Context, issuerID string) (authz.Actor, error) {
	issuerID = strings.TrimSpace(issuerID)
	if issuerID == "" || issuerID == authz.BootstrapActor().ID {
		if strings.EqualFold(strings.TrimSpace(os.Getenv("PANEL_BOOTSTRAP_TOKEN_ENABLED")), "false") {
			return authz.Actor{}, authz.ErrForbidden
		}
		if s.accessManager != nil && s.panelToken == "" {
			// When AccessManager is active without bootstrap panel token, still allow
			// bootstrap-issued bindings only if no explicit opt-out.
			return authz.BootstrapActor(), nil
		}
		return authz.BootstrapActor(), nil
	}
	if s.accessManager == nil {
		return authz.Actor{}, authz.ErrForbidden
	}
	return s.accessManager.ResolveIssuer(ctx, issuerID)
}

func (s *TelegramBotService) canAccessResource(ctx context.Context, access telegramEffectiveAccess, kind, id string) bool {
	if !access.CanRead {
		return false
	}
	if s.accessManager == nil {
		if access.RestrictGroups {
			return access.CanAccessGroup(authz.DefaultResourceGroup)
		}
		return true
	}
	groupID, err := s.accessManager.ResourceGroup(ctx, kind, id)
	if err != nil {
		return false
	}
	return access.CanAccessGroup(groupID)
}

func (s *TelegramBotService) isServiceVisible(ctx context.Context, access telegramEffectiveAccess, view ServiceView) bool {
	kind := "http_rule"
	if view.Kind == storage.ServiceKindPort {
		kind = "l4_rule"
	}
	if !s.canAccessResource(ctx, access, kind, fmt.Sprintf("%s:%d", view.EntryAgentID, view.ID)) {
		return false
	}
	if view.EntryAgentID != "" && !s.canAccessResource(ctx, access, "agent", view.EntryAgentID) {
		return false
	}
	if view.ServiceAgentID != "" && !s.canAccessResource(ctx, access, "agent", view.ServiceAgentID) {
		return false
	}
	return true
}

// --- Internal Preparation & Vault Helpers ---

func (s *TelegramBotService) prepareBotRow(
	ctx context.Context,
	botID string,
	actor authz.Actor,
	existing *storage.TelegramBotRow,
	input TelegramBotInput,
) (storage.TelegramBotRow, map[string]string, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return storage.TelegramBotRow{}, nil, fmt.Errorf("%w: telegram bot name is required", ErrInvalidArgument)
	}
	if len(name) > 120 {
		return storage.TelegramBotRow{}, nil, fmt.Errorf("%w: telegram bot name is too long", ErrInvalidArgument)
	}

	mode := strings.ToLower(strings.TrimSpace(input.Mode))
	if mode == "" && existing != nil {
		mode = existing.Mode
	}
	if mode == "" {
		mode = TelegramModePolling
	}
	if mode != TelegramModePolling && mode != TelegramModeWebhook {
		return storage.TelegramBotRow{}, nil, fmt.Errorf("%w: mode must be polling or webhook", ErrInvalidArgument)
	}

	enabled := true
	if existing != nil {
		enabled = existing.Enabled
	}
	if input.Enabled != nil {
		enabled = *input.Enabled
	}

	unauthorizedReply := false
	if existing != nil {
		unauthorizedReply = existing.UnauthorizedReply
	}
	if input.UnauthorizedReply != nil {
		unauthorizedReply = *input.UnauthorizedReply
	}

	apiBase := strings.TrimRight(strings.TrimSpace(input.APIBaseURL), "/")
	if apiBase == "" && existing != nil && existing.APIBaseURL != "" {
		apiBase = existing.APIBaseURL
	}
	if apiBase == "" {
		apiBase = DefaultTelegramAPIBase
	}
	if err := validateOutboundHTTPURL(apiBase, s.allowPrivateTargets); err != nil {
		return storage.TelegramBotRow{}, nil, err
	}

	webhookBase := strings.TrimRight(strings.TrimSpace(input.WebhookBaseURL), "/")
	if webhookBase == "" && existing != nil && mode == TelegramModeWebhook {
		webhookBase = existing.WebhookBaseURL
	}
	if mode == TelegramModeWebhook {
		if err := validateTelegramWebhookBaseURL(webhookBase); err != nil {
			return storage.TelegramBotRow{}, nil, err
		}
	}

	secretRef, configuredFields, mergedSecrets, err := s.syncBotSecrets(ctx, botID, mode, existing, input.Secrets, input.ClearSecrets, input.RotateWebhookSecret)
	if err != nil {
		return storage.TelegramBotRow{}, nil, err
	}

	proxySummary := summarizeProxyURL(mergedSecrets["proxy_url"])
	fieldsJSON, _ := json.Marshal(configuredFields)
	now := s.now().UTC().Truncate(time.Microsecond)
	createdAt := now
	issuerID := actorIssuerID(actor)
	var botUserID int64
	var botUsername, botDisplayName string
	var lastOffset int64
	if existing != nil {
		if !existing.CreatedAt.IsZero() {
			createdAt = existing.CreatedAt
		}
		if existing.IssuerID != "" {
			issuerID = existing.IssuerID
		}
		botUserID = existing.BotUserID
		botUsername = existing.BotUsername
		botDisplayName = existing.BotDisplayName
		lastOffset = existing.LastOffset
	}

	row := storage.TelegramBotRow{
		ID:                         botID,
		Name:                       name,
		Enabled:                    enabled,
		Mode:                       mode,
		APIBaseURL:                 apiBase,
		WebhookBaseURL:             webhookBase,
		ProxySummary:               proxySummary,
		UnauthorizedReply:          unauthorizedReply,
		SecretRef:                  secretRef,
		ConfiguredSecretFieldsJSON: string(fieldsJSON),
		BotUserID:                  botUserID,
		BotUsername:                botUsername,
		BotDisplayName:             botDisplayName,
		IssuerID:                   issuerID,
		LastOffset:                 lastOffset,
		CreatedAt:                  createdAt,
		UpdatedAt:                  now,
	}
	return row, mergedSecrets, nil
}

func (s *TelegramBotService) syncBotSecrets(
	ctx context.Context,
	botID string,
	mode string,
	existing *storage.TelegramBotRow,
	incoming map[string]string,
	clearKeys []string,
	rotateWebhookSecret bool,
) (string, []string, map[string]string, error) {
	if s.vault == nil {
		return "", nil, nil, ErrTelegramVaultUnavailable
	}
	allowed := map[string]struct{}{
		"bot_token":      {},
		"webhook_secret": {},
		"proxy_url":      {},
	}

	cleanedIncoming := make(map[string]string)
	for k, v := range incoming {
		key := strings.ToLower(strings.TrimSpace(k))
		if key == "" {
			continue
		}
		if _, ok := allowed[key]; !ok {
			return "", nil, nil, fmt.Errorf("%w: unsupported telegram bot secret field %q", ErrInvalidArgument, k)
		}
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			cleanedIncoming[key] = trimmed
		}
	}

	clearSet := make(map[string]struct{})
	for _, k := range clearKeys {
		key := strings.ToLower(strings.TrimSpace(k))
		if key == "" {
			continue
		}
		if _, ok := allowed[key]; !ok {
			return "", nil, nil, fmt.Errorf("%w: unsupported telegram bot secret field %q", ErrInvalidArgument, k)
		}
		if key == "bot_token" {
			return "", nil, nil, fmt.Errorf("%w: telegram bot_token cannot be cleared", ErrInvalidArgument)
		}
		clearSet[key] = struct{}{}
	}

	merged := make(map[string]string)
	existingRef := ""
	if existing != nil && strings.TrimSpace(existing.SecretRef) != "" {
		existingRef = strings.TrimSpace(existing.SecretRef)
		resolved, err := s.resolveBotSecrets(ctx, existingRef)
		if err != nil {
			return "", nil, nil, err
		}
		for k, v := range resolved {
			if _, ok := allowed[k]; ok && strings.TrimSpace(v) != "" {
				merged[k] = v
			}
		}
	}
	for k := range clearSet {
		delete(merged, k)
	}
	for k, v := range cleanedIncoming {
		merged[k] = v
	}

	if strings.TrimSpace(merged["bot_token"]) == "" {
		return "", nil, nil, fmt.Errorf("%w: telegram bot requires secrets.bot_token", ErrInvalidArgument)
	}
	if proxyURL := strings.TrimSpace(merged["proxy_url"]); proxyURL != "" {
		if _, err := validateOutboundProxyURL(proxyURL, s.allowPrivateTargets); err != nil {
			return "", nil, nil, err
		}
		merged["proxy_url"] = proxyURL
	}
	if mode == TelegramModeWebhook {
		if rotateWebhookSecret || strings.TrimSpace(merged["webhook_secret"]) == "" {
			merged["webhook_secret"] = randomTelegramWebhookSecret()
		} else if !telegramWebhookSecretRe.MatchString(merged["webhook_secret"]) {
			return "", nil, nil, fmt.Errorf("%w: webhook_secret must be 16-256 characters of [A-Za-z0-9_-]", ErrInvalidArgument)
		}
	} else if ws := strings.TrimSpace(merged["webhook_secret"]); ws != "" && !telegramWebhookSecretRe.MatchString(ws) {
		return "", nil, nil, fmt.Errorf("%w: webhook_secret must be 16-256 characters of [A-Za-z0-9_-]", ErrInvalidArgument)
	}

	fieldNames := make([]string, 0, len(merged))
	for k := range merged {
		fieldNames = append(fieldNames, k)
	}
	sort.Strings(fieldNames)

	encoded, err := json.Marshal(merged)
	if err != nil {
		return "", nil, nil, err
	}
	defer clearBytes(encoded)

	op := telegramVaultOpCtx(botID)
	if existingRef != "" {
		if _, err := s.vault.Rotate(ctx, op, existingRef, string(encoded)); err != nil {
			return "", nil, nil, fmt.Errorf("rotate telegram bot secret: %w", err)
		}
		return existingRef, fieldNames, merged, nil
	}
	meta, err := s.vault.Create(ctx, op, telegramBotSecretName(botID), "telegram.bot."+botID, string(encoded))
	if err != nil {
		return "", nil, nil, fmt.Errorf("create telegram bot secret: %w", err)
	}
	return meta.ID, fieldNames, merged, nil
}

func (s *TelegramBotService) resolveDraftBotSecrets(
	ctx context.Context,
	existing *storage.TelegramBotRow,
	incoming map[string]string,
	clearKeys []string,
) (map[string]string, error) {
	merged := make(map[string]string)
	if existing != nil && strings.TrimSpace(existing.SecretRef) != "" {
		resolved, err := s.resolveBotSecrets(ctx, existing.SecretRef)
		if err != nil {
			return nil, err
		}
		for k, v := range resolved {
			merged[k] = v
		}
	}
	for _, k := range clearKeys {
		delete(merged, strings.ToLower(strings.TrimSpace(k)))
	}
	for k, v := range incoming {
		key := strings.ToLower(strings.TrimSpace(k))
		if trimmed := strings.TrimSpace(v); key != "" && trimmed != "" {
			merged[key] = trimmed
		}
	}
	return merged, nil
}

func (s *TelegramBotService) resolveBotSecrets(ctx context.Context, secretRef string) (map[string]string, error) {
	secretRef = strings.TrimSpace(secretRef)
	if secretRef == "" {
		return map[string]string{}, nil
	}
	if s.vault == nil {
		return nil, ErrTelegramVaultUnavailable
	}
	plaintext, err := s.vault.Resolve(ctx, telegramVaultOpCtx(secretRef), secretRef)
	if err != nil {
		return nil, err
	}
	defer clearBytes(plaintext)
	out := map[string]string{}
	if err := json.Unmarshal(plaintext, &out); err != nil {
		return nil, fmt.Errorf("decode telegram bot secret: %w", err)
	}
	return out, nil
}

func (s *TelegramBotService) prepareBindingRow(
	actor authz.Actor,
	botID string,
	existing *storage.TelegramBotBindingRow,
	input TelegramBotBindingInput,
) (storage.TelegramBotBindingRow, error) {
	chatID := strings.TrimSpace(input.ChatID)
	if chatID == "" {
		return storage.TelegramBotBindingRow{}, fmt.Errorf("%w: chat_id is required", ErrInvalidArgument)
	}
	if len(chatID) > 64 {
		return storage.TelegramBotBindingRow{}, fmt.Errorf("%w: chat_id is too long", ErrInvalidArgument)
	}
	chatType := strings.ToLower(strings.TrimSpace(input.ChatType))
	if chatType == "" && existing != nil {
		chatType = existing.ChatType
	}
	if chatType == "" {
		if strings.HasPrefix(chatID, "-100") {
			chatType = TelegramChatTypeSupergroup
		} else if strings.HasPrefix(chatID, "-") {
			chatType = TelegramChatTypeGroup
		} else {
			chatType = TelegramChatTypePrivate
		}
	}
	switch chatType {
	case TelegramChatTypePrivate, TelegramChatTypeGroup, TelegramChatTypeSupergroup:
	default:
		return storage.TelegramBotBindingRow{}, fmt.Errorf("%w: unsupported chat_type %q", ErrInvalidArgument, chatType)
	}

	role := strings.ToLower(strings.TrimSpace(input.Role))
	if role == "" && existing != nil {
		role = existing.Role
	}
	if role == "" {
		role = TelegramRoleReadonly
	}
	if role != TelegramRoleReadonly && role != TelegramRoleOperator {
		return storage.TelegramBotBindingRow{}, fmt.Errorf("%w: role must be readonly or operator", ErrInvalidArgument)
	}
	if role == TelegramRoleOperator && !actor.Has(authz.PermissionResourceWrite) {
		return storage.TelegramBotBindingRow{}, fmt.Errorf("%w: issuer lacks resource.write to grant operator role", ErrTelegramForbidden)
	}

	// A chat inherits its issuer's live permissions even when the binding
	// has no explicit groups. A routine edit must never transfer ownership.
	issuer := actorIssuerID(actor)
	if existing != nil {
		if !actor.Has(authz.PermissionAll) && issuer != existing.IssuerID {
			return storage.TelegramBotBindingRow{}, ErrTelegramForbidden
		}
		issuer = existing.IssuerID
	}

	// The simplified editor omits resource scopes. Editing the role must not
	// widen access for chats with an existing server-side restriction.
	if existing != nil && input.ResourceGroups == nil && existing.ResourceGroupsJSON != "" {
		if err := json.Unmarshal([]byte(existing.ResourceGroupsJSON), &input.ResourceGroups); err != nil {
			return storage.TelegramBotBindingRow{}, fmt.Errorf("%w: invalid stored chat scope", ErrInvalidArgument)
		}
	}
	cleanGroups := normalizeStringList(input.ResourceGroups)
	for _, g := range cleanGroups {
		if !actor.CanAccessGroup(g) {
			return storage.TelegramBotBindingRow{}, fmt.Errorf("%w: issuer cannot grant access to resource group %q", ErrTelegramForbidden, g)
		}
	}

	cleanUsers := normalizeStringList(input.AllowedUserIDs)
	if chatType == TelegramChatTypePrivate {
		if !validTelegramUserID(chatID) {
			return storage.TelegramBotBindingRow{}, fmt.Errorf("%w: private chat requires a positive user ID", ErrInvalidArgument)
		}
		cleanUsers = nil
	} else {
		if !strings.HasPrefix(chatID, "-") || !validTelegramUserID(chatID[1:]) {
			return storage.TelegramBotBindingRow{}, fmt.Errorf("%w: group chat requires a negative chat ID", ErrInvalidArgument)
		}
		if role == TelegramRoleOperator && len(cleanUsers) == 0 {
			return storage.TelegramBotBindingRow{}, fmt.Errorf("%w: select at least one group operator", ErrInvalidArgument)
		}
		for _, id := range cleanUsers {
			if !validTelegramUserID(id) {
				return storage.TelegramBotBindingRow{}, fmt.Errorf("%w: invalid group operator ID", ErrInvalidArgument)
			}
		}
	}
	enabled := true
	if existing != nil {
		enabled = existing.Enabled
	}
	if input.Enabled != nil {
		enabled = *input.Enabled
	}

	now := s.now().UTC().Truncate(time.Microsecond)
	id := randomTelegramID("tgb")
	createdAt := now
	if existing != nil {
		id = existing.ID
		if !existing.CreatedAt.IsZero() {
			createdAt = existing.CreatedAt
		}
	}
	usersJSON, _ := json.Marshal(cleanUsers)
	groupsJSON, _ := json.Marshal(cleanGroups)
	return storage.TelegramBotBindingRow{
		ID:                 id,
		BotID:              botID,
		ChatID:             chatID,
		ChatType:           chatType,
		ChatTitle:          truncateRunes(strings.TrimSpace(input.ChatTitle), 200),
		AllowedUserIDsJSON: string(usersJSON),
		Role:               role,
		ResourceGroupsJSON: string(groupsJSON),
		IssuerID:           issuer,
		Enabled:            enabled,
		CreatedAt:          createdAt,
		UpdatedAt:          now,
	}, nil
}

func (s *TelegramBotService) botDTOFromRow(row storage.TelegramBotRow, bindingCount, pendingPairings, alertCount int) TelegramBot {
	fields := []string{}
	_ = json.Unmarshal([]byte(row.ConfiguredSecretFieldsJSON), &fields)
	if fields == nil {
		fields = []string{}
	}
	sort.Strings(fields)

	s.mu.Lock()
	rt, ok := s.runtimeStatus[row.ID]
	s.mu.Unlock()
	if !ok {
		if !row.Enabled {
			rt = TelegramBotRuntimeStatus{State: "stopped"}
		} else if row.Mode == TelegramModeWebhook {
			rt = TelegramBotRuntimeStatus{
				State:         "webhook_ready",
				WebhookActive: true,
				WebhookURL:    s.botWebhookURL(row),
			}
		} else {
			rt = TelegramBotRuntimeStatus{State: "stopped"}
		}
	}
	if row.Mode == TelegramModeWebhook && rt.WebhookURL == "" && row.WebhookBaseURL != "" {
		rt.WebhookURL = s.botWebhookURL(row)
	}

	return TelegramBot{
		ID:                row.ID,
		Name:              row.Name,
		Enabled:           row.Enabled,
		Mode:              row.Mode,
		APIBaseURL:        row.APIBaseURL,
		WebhookBaseURL:    row.WebhookBaseURL,
		ProxySummary:      row.ProxySummary,
		UnauthorizedReply: row.UnauthorizedReply,
		HasBotToken:       stringSliceContains(fields, "bot_token"),
		HasWebhookSecret:  stringSliceContains(fields, "webhook_secret"),
		HasProxyURL:       stringSliceContains(fields, "proxy_url"),
		SecretFields:      fields,
		BotUserID:         row.BotUserID,
		BotUsername:       row.BotUsername,
		BotDisplayName:    row.BotDisplayName,
		IssuerID:          row.IssuerID,
		BindingCount:      bindingCount,
		PendingPairings:   pendingPairings,
		AlertChannelCount: alertCount,
		Runtime:           rt,
		CreatedAt:         row.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:         row.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func (s *TelegramBotService) botWebhookURL(row storage.TelegramBotRow) string {
	base := strings.TrimRight(strings.TrimSpace(row.WebhookBaseURL), "/")
	if base == "" {
		return ""
	}
	return base + "/panel-api/telegram/webhook/" + url.PathEscape(row.ID)
}

// Use the complete grant the editor saw, including its immutable ID.
// Timestamps alone cannot distinguish rapid changes or a replaced binding.
func telegramBindingVersion(row storage.TelegramBotBindingRow) string {
	row.CreatedAt, row.UpdatedAt = row.CreatedAt.UTC(), row.UpdatedAt.UTC()
	data, _ := json.Marshal(row)
	sum := sha256.Sum256(data)
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func telegramBindingFromRow(row storage.TelegramBotBindingRow) TelegramBotBinding {
	var users []string
	if err := json.Unmarshal([]byte(row.AllowedUserIDsJSON), &users); err != nil || users == nil {
		users = []string{}
	}
	var groups []string
	if err := json.Unmarshal([]byte(row.ResourceGroupsJSON), &groups); err != nil || groups == nil {
		groups = []string{}
	}
	return TelegramBotBinding{
		Version:        telegramBindingVersion(row),
		ID:             row.ID,
		BotID:          row.BotID,
		ChatID:         row.ChatID,
		ChatType:       row.ChatType,
		ChatTitle:      row.ChatTitle,
		AllowedUserIDs: users,
		Role:           row.Role,
		ResourceGroups: groups,
		IssuerID:       row.IssuerID,
		Enabled:        row.Enabled,
		CreatedAt:      row.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:      row.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func telegramPairingFromRow(row storage.TelegramPairingCodeRow, now time.Time) TelegramPairingCode {
	status := row.Status
	if (status == TelegramPairingPending || status == TelegramPairingClaimed) && !row.ExpiresAt.After(now) {
		status = TelegramPairingExpired
	}
	out := TelegramPairingCode{
		Code:             row.Code,
		BotID:            row.BotID,
		IssuerID:         row.IssuerID,
		Status:           status,
		BindCommand:      "/bind " + row.Code,
		ClaimedChatID:    row.ClaimedChatID,
		ClaimedChatType:  row.ClaimedChatType,
		ClaimedChatTitle: row.ClaimedChatTitle,
		ClaimedUserID:    row.ClaimedUserID,
		ClaimedUsername:  row.ClaimedUsername,
		ExpiresAt:        row.ExpiresAt.UTC().Format(time.RFC3339),
		CreatedAt:        row.CreatedAt.UTC().Format(time.RFC3339),
	}
	if row.ClaimedAt != nil && !row.ClaimedAt.IsZero() {
		out.ClaimedAt = row.ClaimedAt.UTC().Format(time.RFC3339)
	}
	return out
}

func (s *TelegramBotService) auditTelegram(
	ctx context.Context,
	actor authz.Actor,
	action string,
	botID string,
	result string,
	errorClass string,
	metadata map[string]any,
) {
	if s == nil {
		return
	}
	if actor.ID == "" {
		actor = authz.Actor{ID: "telegram:system", Username: "telegram"}
	}
	if metadata == nil {
		metadata = map[string]any{}
	}
	if s.accessManager != nil {
		_ = s.accessManager.Audit(ctx, actor, action, "telegram_bot", botID, authz.DefaultResourceGroup, result, errorClass, metadata)
		return
	}
	if s.auditStore != nil {
		encoded, err := json.Marshal(metadata)
		if err != nil {
			encoded = []byte("{}")
		}
		_ = s.auditStore.AppendAuditEvent(ctx, storage.AuditEventRow{
			ActorID:         actor.ID,
			SessionID:       actor.SessionID,
			Action:          action,
			TargetKind:      "telegram_bot",
			TargetID:        botID,
			ResourceGroupID: authz.DefaultResourceGroup,
			Result:          result,
			ErrorClass:      errorClass,
			MetadataJSON:    string(encoded),
			CreatedAt:       s.now().UTC(),
		})
	}
}

func validateTelegramWebhookBaseURL(raw string) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return fmt.Errorf("%w: webhook mode requires an https:// webhook_base_url", ErrInvalidArgument)
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return fmt.Errorf("%w: invalid webhook_base_url: %v", ErrInvalidArgument, err)
	}
	if !strings.EqualFold(parsed.Scheme, "https") {
		return fmt.Errorf("%w: webhook_base_url must use https:// (use Long Polling if HTTPS is unavailable)", ErrInvalidArgument)
	}
	if strings.TrimSpace(parsed.Hostname()) == "" {
		return fmt.Errorf("%w: webhook_base_url host is required", ErrInvalidArgument)
	}
	if parsed.User != nil {
		return fmt.Errorf("%w: webhook_base_url must not contain credentials", ErrInvalidArgument)
	}
	return nil
}

func summarizeProxyURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Host == "" {
		return ""
	}
	return strings.ToLower(parsed.Scheme) + "://" + parsed.Host
}

func redactTelegramString(msg string, secretValues map[string]string) string {
	out := redactSecretStrings(msg, secretValues)
	out = telegramURLUserInfoRe.ReplaceAllString(out, "${1}[REDACTED]@")
	out = telegramBotPathTokenRe.ReplaceAllString(out, "/bot[REDACTED]")
	return out
}

func maskTelegramID(raw string) string {
	s := strings.TrimSpace(raw)
	if len(s) <= 4 {
		return s
	}
	return s[:2] + "***" + s[len(s)-2:]
}

func telegramVaultOpCtx(id string) secrets.OperationContext {
	return secrets.OperationContext{
		ActorID:         "system.telegram",
		SessionID:       "service",
		CorrelationID:   "telegram:" + id,
		ResourceGroupID: authz.DefaultResourceGroup,
	}
}

func telegramBotSecretName(botID string) string {
	buf := make([]byte, 6)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("telegram-bot-%s-%d", botID, time.Now().UTC().UnixNano())
	}
	return "telegram-bot-" + botID + "-" + hex.EncodeToString(buf)
}

func randomTelegramID(prefix string) string {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%s_%d", prefix, time.Now().UTC().UnixNano())
	}
	return prefix + "_" + hex.EncodeToString(buf)
}

func randomTelegramWebhookSecret() string {
	buf := make([]byte, 32)
	_, _ = rand.Read(buf)
	return base64.RawURLEncoding.EncodeToString(buf)
}

func randomTelegramPairingCode(length int) string {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	buf := make([]byte, length)
	_, _ = rand.Read(buf)
	out := make([]byte, length)
	for i := 0; i < length; i++ {
		out[i] = alphabet[int(buf[i])%len(alphabet)]
	}
	return string(out)
}

func randomTelegramToken(byteLen int) string {
	buf := make([]byte, byteLen)
	_, _ = rand.Read(buf)
	return base64.RawURLEncoding.EncodeToString(buf)
}

func actorIssuerID(actor authz.Actor) string {
	if actor.Bootstrap || strings.TrimSpace(actor.ID) == "" {
		return authz.BootstrapActor().ID
	}
	return strings.TrimSpace(actor.ID)
}

func normalizeStringList(items []string) []string {
	if len(items) == 0 {
		return []string{}
	}
	seen := make(map[string]struct{}, len(items))
	out := make([]string, 0, len(items))
	for _, raw := range items {
		val := strings.TrimSpace(raw)
		if val == "" {
			continue
		}
		if _, dup := seen[val]; dup {
			continue
		}
		seen[val] = struct{}{}
		out = append(out, val)
	}
	sort.Strings(out)
	return out
}

func clearStringMap(m map[string]string) {
	for k := range m {
		delete(m, k)
	}
}
