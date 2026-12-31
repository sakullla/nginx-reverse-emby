package service

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"net/url"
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
	AlertChannelTypeWebhook  = "webhook"
	AlertChannelTypeTelegram = "telegram"
	AlertChannelTypeSMTP     = "smtp"
	AlertChannelTypeBark     = "bark"

	AlertEventBackendUnhealthy      = "service.backend_unhealthy"
	AlertEventBackendRecovered      = "service.backend_recovered"
	AlertEventNodeOffline           = "node.offline"
	AlertEventNodeRecovered         = "node.recovered"
	AlertEventNodeCPUHigh           = "node.cpu_high"
	AlertEventNodeCPURecovered      = "node.cpu_recovered"
	AlertEventNodeMemoryHigh        = "node.memory_high"
	AlertEventNodeMemoryRecovered   = "node.memory_recovered"
	AlertEventNodeDiskHigh          = "node.disk_high"
	AlertEventNodeDiskRecovered     = "node.disk_recovered"
	AlertEventTrafficQuotaWarning   = "traffic.quota_warning"
	AlertEventTrafficQuotaBlocked   = "traffic.quota_blocked"
	AlertEventTrafficQuotaRecovered = "traffic.quota_recovered"
	AlertEventCertExpiring          = "cert.expiring"
	AlertEventCertRenewalFailed     = "cert.renewal_failed"
	AlertEventPKIAlert              = "pki.alert"
	AlertEventMCPServiceChanged     = "mcp.service_changed"
	AlertEventMCPClientRevoked      = "mcp.client_revoked"
	AlertEventMCPClientRotated      = "mcp.client_rotated"
	AlertEventTest                  = "alert.test"

	alertDefaultCooldownSeconds = 300
	alertMaxCooldownSeconds     = 86400
	alertQueueCapacity          = 256
	alertWorkerCount            = 2
	alertRequestTimeout         = 10 * time.Second
	alertMaxRetries             = 2
	alertDefaultRetryBaseDelay  = time.Second
	alertDefaultNodeInterval    = 30 * time.Second
	alertDefaultPKIInterval     = 60 * time.Second
	alertDefaultCertInterval    = 6 * time.Hour
	alertCertExpiryWindow       = 30 * 24 * time.Hour
	alertCertExpiryCooldown     = 24 * time.Hour
	alertMaxRedirects           = 3
	alertMaxResponseBodyRead    = 4096
	alertConfigSecretFieldsKey  = "_configured_secret_fields"
	alertMaxMuteDuration        = 30 * 24 * time.Hour
	alertMaxMuteReasonLen       = 200
	alertDefaultPageSize        = 50
	alertMaxPageSize            = 200
)

var (
	ErrAlertChannelNotFound  = errors.New("alert channel not found")
	ErrAlertRuleNotFound     = errors.New("alert rule not found")
	ErrAlertDeliveryNotFound = errors.New("alert delivery not found")
	ErrAlertChannelDisabled  = errors.New("alert channel is disabled")
	ErrAlertVaultUnavailable = errors.New("alert secret vault is unavailable")
)

var validAlertEventTypes = map[string]struct{}{
	AlertEventBackendUnhealthy: {}, AlertEventBackendRecovered: {},
	AlertEventNodeOffline:           {},
	AlertEventNodeRecovered:         {},
	AlertEventTrafficQuotaWarning:   {},
	AlertEventTrafficQuotaBlocked:   {},
	AlertEventTrafficQuotaRecovered: {},
	AlertEventCertExpiring:          {},
	AlertEventCertRenewalFailed:     {},
	AlertEventPKIAlert:              {},
	AlertEventMCPServiceChanged:     {},
	AlertEventMCPClientRevoked:      {},
	AlertEventMCPClientRotated:      {},
}

// AlertEmitter publishes non-blocking operational alert events.
type AlertEmitter interface {
	Emit(AlertEvent)
}

type AlertEvent struct {
	EventType        string         `json:"event_type"`
	Severity         string         `json:"severity"`
	TargetID         string         `json:"target_id"`
	DedupKey         string         `json:"dedup_key"`
	DedupOnce        bool           `json:"-"`
	CooldownOverride time.Duration  `json:"-"`
	RuleID           string         `json:"rule_id,omitempty"`
	RuleName         string         `json:"rule_name,omitempty"`
	Title            string         `json:"title"`
	Summary          string         `json:"summary"`
	Details          map[string]any `json:"details,omitempty"`
	OccurredAt       time.Time      `json:"occurred_at"`
	// Keep the original issuer identity for history when sending a named HTTP-01 notification.
	issuerSummary     string
	retryOfDeliveryID uint64
	// A retry retains its source in history without adding an old, possibly
	// restricted node to the outbound notification.
	retryAgentID string
}

type AlertChannelLastDelivery struct {
	TargetID          string `json:"target_id,omitempty"`
	AgentName         string `json:"agent_name,omitempty"`
	ID                uint64 `json:"id"`
	Status            string `json:"status"`
	EventType         string `json:"event_type"`
	Title             string `json:"title"`
	ErrorMessage      string `json:"error_message,omitempty"`
	CreatedAt         string `json:"created_at"`
	OccurredAt        string `json:"occurred_at,omitempty"`
	RetryOfDeliveryID uint64 `json:"retry_of_delivery_id,omitempty"`
}

type AlertChannel struct {
	ID              string                    `json:"id"`
	Name            string                    `json:"name"`
	Type            string                    `json:"type"`
	Enabled         bool                      `json:"enabled"`
	Events          []string                  `json:"events"`
	Config          map[string]any            `json:"config"`
	HasSecret       bool                      `json:"has_secret"`
	SecretFields    []string                  `json:"secret_fields"`
	CooldownSeconds int                       `json:"cooldown_seconds"`
	LastDelivery    *AlertChannelLastDelivery `json:"last_delivery,omitempty"`
	CreatedAt       string                    `json:"created_at"`
	UpdatedAt       string                    `json:"updated_at"`
}

type AlertChannelInput struct {
	Name            string            `json:"name"`
	Type            string            `json:"type"`
	Enabled         *bool             `json:"enabled,omitempty"`
	Events          []string          `json:"events"`
	Config          map[string]any    `json:"config"`
	Secrets         map[string]string `json:"secrets,omitempty"`
	ClearSecrets    []string          `json:"clear_secrets,omitempty"`
	CooldownSeconds *int              `json:"cooldown_seconds,omitempty"`
}

type AlertChannelTestInput struct {
	ChannelID string `json:"channel_id,omitempty"`
	AlertChannelInput
}

type AlertMuteState struct {
	Snapshot         string `json:"-"`
	Active           bool   `json:"active"`
	MutedUntil       string `json:"muted_until,omitempty"`
	Reason           string `json:"reason,omitempty"`
	RemainingSeconds int64  `json:"remaining_seconds"`
	UpdatedAt        string `json:"updated_at,omitempty"`
}

type AlertMuteInput struct {
	DurationSeconds int    `json:"duration_seconds,omitempty"`
	MutedUntil      string `json:"muted_until,omitempty"`
	Reason          string `json:"reason,omitempty"`
}

type AlertDelivery struct {
	issuerAgentID string
	// AgentID identifies the node that observed a backend transition. The
	// current service entry can change without invalidating the service ID.
	AgentID           string `json:"agent_id,omitempty"`
	AgentName         string `json:"agent_name,omitempty"`
	ID                uint64 `json:"id"`
	ChannelID         string `json:"channel_id"`
	ChannelName       string `json:"channel_name"`
	ChannelType       string `json:"channel_type"`
	RuleID            string `json:"rule_id,omitempty"`
	RuleName          string `json:"rule_name,omitempty"`
	EventType         string `json:"event_type"`
	TargetID          string `json:"target_id"`
	DedupKey          string `json:"dedup_key"`
	Severity          string `json:"severity"`
	Title             string `json:"title"`
	Summary           string `json:"summary"`
	Status            string `json:"status"`
	Attempts          int    `json:"attempts"`
	ErrorMessage      string `json:"error_message,omitempty"`
	CreatedAt         string `json:"created_at"`
	OccurredAt        string `json:"occurred_at,omitempty"`
	RetryOfDeliveryID uint64 `json:"retry_of_delivery_id,omitempty"`
	// AffectedServices lists the services the event concerns, resolved from
	// its target (node events: services on the agent; certificate events:
	// services whose HTTPS host the certificate covers). Data keys stay
	// agent/certificate IDs; this is a read-time projection.
	AffectedServices []ServiceReference `json:"affected_services,omitempty"`
}

type AlertDeliveryQuery struct {
	ChannelID string
	RuleID    string
	EventType string
	Status    string
	Query     string
	Since     *time.Time
	Until     *time.Time
	ServiceID int
	Page      int
	PageSize  int
	Limit     int
	Unbounded bool
}

type AlertDeliveryPage struct {
	Deliveries []AlertDelivery `json:"deliveries"`
	Total      int64           `json:"total"`
	Page       int             `json:"page"`
	PageSize   int             `json:"page_size"`
	HasMore    bool            `json:"has_more"`
}

type AlertStore interface {
	ListAlertChannels(context.Context) ([]storage.AlertChannelRow, error)
	GetAlertChannel(context.Context, string) (storage.AlertChannelRow, bool, error)
	SaveAlertChannel(context.Context, storage.AlertChannelRow) error
	DeleteAlertChannel(context.Context, string) (bool, error)
	ListAlertRules(context.Context) ([]storage.AlertRuleRow, error)
	GetAlertRule(context.Context, string) (storage.AlertRuleRow, bool, error)
	SaveAlertRule(context.Context, storage.AlertRuleRow) error
	DeleteAlertRule(context.Context, string) (bool, error)
	ListAlertRuleStates(context.Context, string) ([]storage.AlertRuleStateRow, error)
	SaveAlertRuleState(context.Context, storage.AlertRuleStateRow) error
	DeleteAlertRuleState(context.Context, string, string) error
	DeleteAlertRuleStatesByRule(context.Context, string) error
	SummarizeAlertRuleStates(context.Context) (map[string]storage.AlertRuleStateSummary, error)
	RecordAlertDelivery(context.Context, storage.AlertDeliveryRow) (storage.AlertDeliveryRow, error)
	GetAlertDelivery(context.Context, uint64) (storage.AlertDeliveryRow, bool, error)
	ListAlertDeliveries(context.Context, storage.AlertDeliveryQuery) ([]storage.AlertDeliveryRow, error)
	QueryAlertDeliveries(context.Context, storage.AlertDeliveryQuery) (storage.AlertDeliveryPage, error)
	LatestAlertDeliveriesByChannel(context.Context) (map[string]storage.AlertDeliveryRow, error)
	ClearAlertDeliveries(context.Context) (int64, error)
	HasRecentAlertDelivery(context.Context, string, string, time.Time) (bool, error)
	GetAlertMute(context.Context) (storage.AlertMuteRecord, bool, error)
	SaveAlertMute(context.Context, storage.AlertMuteRecord) error
	ClearAlertMute(context.Context) error
	ListAlertNodeStates(context.Context) ([]storage.AlertNodeStateRow, error)
	SaveAlertNodeState(context.Context, storage.AlertNodeStateRow) error
}

type AlertMonitorProvider interface {
	MonitorSnapshot(context.Context) (AgentMonitorSnapshot, error)
}

type AlertAgentLister interface {
	List(context.Context) ([]AgentSummary, error)
}

type AlertCertificateLister interface {
	List(context.Context, string) ([]ManagedCertificate, error)
}

type AlertPKIProvider interface {
	Alerts(context.Context) ([]PKIDerivedAlert, error)
}

// ResolvedTelegramBot carries the decrypted runtime credentials and outbound
// settings of a managed Telegram Bot for AlertService reuse.
type ResolvedTelegramBot struct {
	BotID       string
	Name        string
	BotUsername string
	Enabled     bool
	BotToken    string
	APIBaseURL  string
	ProxyURL    string
}

// TelegramInlineButton represents a Telegram InlineKeyboardButton.
type TelegramInlineButton struct {
	Text         string `json:"text"`
	CallbackData string `json:"callback_data,omitempty"`
	URL          string `json:"url,omitempty"`
}

// TelegramBotResolver lets AlertService reuse managed Telegram Bots and attach
// contextual inline buttons for whitelisted chats without circular dependency.
type TelegramBotResolver interface {
	ResolveBotForAlert(ctx context.Context, botID string) (ResolvedTelegramBot, error)
	BuildAlertInlineKeyboard(ctx context.Context, botID, chatID string, event AlertEvent) [][]TelegramInlineButton
}

// AlertChannelReference identifies an alert channel referencing a managed resource.
type AlertChannelReference struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
}

type AlertSMTPSender func(ctx context.Context, cfg smtpChannelConfig, password string, subject string, body string) error

type AlertServiceOptions struct {
	Agents              AlertAgentLister
	Monitor             AlertMonitorProvider
	Certificates        AlertCertificateLister
	PKI                 AlertPKIProvider
	TelegramBots        TelegramBotResolver
	HTTPClient          *http.Client
	SMTPSender          AlertSMTPSender
	AllowPrivateTargets bool
	Now                 func() time.Time
	Timezone            string
	RetryBaseDelay      time.Duration
	RequestTimeout      time.Duration
	NodePatrolInterval  time.Duration
	PKIPatrolInterval   time.Duration
	CertPatrolInterval  time.Duration
	Logger              *log.Logger
}

type AlertService struct {
	store               AlertStore
	vault               *secrets.Vault
	agents              AlertAgentLister
	monitor             AlertMonitorProvider
	certificates        AlertCertificateLister
	pki                 AlertPKIProvider
	telegramBots        TelegramBotResolver
	httpClient          *http.Client
	customHTTPClient    bool
	smtpSender          AlertSMTPSender
	allowPrivateTargets bool
	now                 func() time.Time
	displayClock        telegramClock
	retryBaseDelay      time.Duration
	requestTimeout      time.Duration
	nodePatrolInterval  time.Duration
	pkiPatrolInterval   time.Duration
	certPatrolInterval  time.Duration
	logger              *log.Logger

	queue    chan AlertEvent
	inflight sync.WaitGroup

	mu               sync.Mutex
	nodeCheckMu      sync.Mutex
	certCheckMu      sync.Mutex
	pkiCheckMu       sync.Mutex
	ruleCheckMu      sync.Mutex
	started          bool
	closed           bool
	stopCh           chan struct{}
	workersWG        sync.WaitGroup
	patrolWG         sync.WaitGroup
	cooldownMemo     map[string]time.Time
	inflightDedup    map[string]struct{}
	nodeBaselineInit bool
	nodeStatuses     map[string]string
	persistedNodes   map[string]string
	pkiAlertLevels   map[string]PKIAlertLevel
}

type smtpChannelConfig struct {
	Host         string
	Port         int
	Username     string
	From         string
	EnvelopeFrom string
	To           []string
	UseTLS       bool
	StartTLS     bool
}

func NewAlertService(store AlertStore, vault *secrets.Vault, opts AlertServiceOptions) *AlertService {
	now := opts.Now
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	retryBase := opts.RetryBaseDelay
	if retryBase <= 0 {
		retryBase = alertDefaultRetryBaseDelay
	}
	reqTimeout := opts.RequestTimeout
	if reqTimeout <= 0 {
		reqTimeout = alertRequestTimeout
	}
	nodeInterval := opts.NodePatrolInterval
	if nodeInterval <= 0 {
		nodeInterval = alertDefaultNodeInterval
	}
	pkiInterval := opts.PKIPatrolInterval
	if pkiInterval <= 0 {
		pkiInterval = alertDefaultPKIInterval
	}
	certInterval := opts.CertPatrolInterval
	if certInterval <= 0 {
		certInterval = alertDefaultCertInterval
	}
	logger := opts.Logger
	if logger == nil {
		logger = log.Default()
	}
	monitor := opts.Monitor
	if monitor == nil && opts.Agents != nil {
		if provider, ok := opts.Agents.(AlertMonitorProvider); ok {
			monitor = provider
		}
	}
	svc := &AlertService{
		store:               store,
		vault:               vault,
		agents:              opts.Agents,
		monitor:             monitor,
		certificates:        opts.Certificates,
		pki:                 opts.PKI,
		telegramBots:        opts.TelegramBots,
		smtpSender:          opts.SMTPSender,
		allowPrivateTargets: opts.AllowPrivateTargets,
		now:                 now,
		displayClock:        newTelegramClock(opts.Timezone),
		retryBaseDelay:      retryBase,
		requestTimeout:      reqTimeout,
		nodePatrolInterval:  nodeInterval,
		pkiPatrolInterval:   pkiInterval,
		certPatrolInterval:  certInterval,
		logger:              logger,
		queue:               make(chan AlertEvent, alertQueueCapacity),
		stopCh:              make(chan struct{}),
		cooldownMemo:        make(map[string]time.Time),
		inflightDedup:       make(map[string]struct{}),
		nodeStatuses:        make(map[string]string),
		persistedNodes:      make(map[string]string),
		pkiAlertLevels:      make(map[string]PKIAlertLevel),
	}
	if opts.HTTPClient != nil {
		svc.httpClient = opts.HTTPClient
		svc.customHTTPClient = true
	} else {
		svc.httpClient = svc.newHTTPClient()
	}
	if svc.smtpSender == nil {
		svc.smtpSender = defaultAlertSMTPSender
	}
	return svc
}

// Start launches the bounded async delivery workers and periodic background
// patrol goroutines. Calling Start multiple times is safe and idempotent.
func (s *AlertService) Start() {
	s.mu.Lock()
	if s.started || s.closed {
		s.mu.Unlock()
		return
	}
	s.started = true
	stopCh := s.stopCh
	s.mu.Unlock()

	for i := 0; i < alertWorkerCount; i++ {
		s.workersWG.Add(1)
		go func() {
			defer s.workersWG.Done()
			s.runWorker(stopCh)
		}()
	}

	if s.agents != nil || s.pki != nil || s.certificates != nil || s.monitor != nil {
		s.patrolWG.Add(1)
		go func() {
			defer s.patrolWG.Done()
			s.runPatrolLoop(stopCh)
		}()
	}
}

// Close stops background patrols and delivery workers gracefully.
func (s *AlertService) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	close(s.stopCh)
	started := s.started
	s.mu.Unlock()

	if started {
		s.patrolWG.Wait()
		s.workersWG.Wait()
	}
	return nil
}

// WaitIdle blocks until all currently queued alert events have finished
// processing or ctx is canceled. Intended for deterministic testing.
func (s *AlertService) WaitIdle(ctx context.Context) error {
	done := make(chan struct{})
	go func() {
		s.inflight.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func isHealthAlert(event AlertEvent) bool {
	return event.EventType == AlertEventBackendUnhealthy || event.EventType == AlertEventBackendRecovered
}

// Emit never waits for a channel to send. A health transition is generated
// only once, so queue rejection needs its own searchable delivery record.
func (s *AlertService) Emit(event AlertEvent) {
	if s == nil || s.store == nil {
		return
	}
	event.EventType = strings.TrimSpace(event.EventType)
	if event.EventType == "" {
		return
	}
	if strings.TrimSpace(event.Severity) == "" {
		event.Severity = "warning"
	}
	if event.OccurredAt.IsZero() {
		event.OccurredAt = s.now().UTC()
	} else {
		event.OccurredAt = event.OccurredAt.UTC()
	}
	if strings.TrimSpace(event.DedupKey) == "" {
		event.DedupKey = event.EventType + ":" + strings.TrimSpace(event.TargetID)
	}

	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	if !s.started {
		s.mu.Unlock()
		s.Start()
		s.mu.Lock()
		if s.closed {
			s.mu.Unlock()
			return
		}
	}
	s.inflight.Add(1)
	select {
	case s.queue <- event:
		s.mu.Unlock()
	default:
		s.mu.Unlock()
		defer s.inflight.Done()
		s.logger.Printf("[alerts] queue full; dropping event %s (%s)", event.EventType, event.TargetID)
		if isHealthAlert(event) {
			s.recordHealthQueueFailure(event)
		}
	}
}

func (s *AlertService) recordHealthQueueFailure(event AlertEvent) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	rows, err := s.store.ListAlertChannels(ctx)
	if err != nil {
		s.logger.Printf("[alerts] cannot record queue rejection for %s: %v", event.DedupKey, err)
		return
	}
	for _, row := range rows {
		if row.Enabled && channelSubscribesEvent(row, event.EventType) {
			s.recordDelivery(ctx, row, event, "failed", 1, "notification queue full; channel not contacted")
		}
	}
}

func (s *AlertService) runWorker(stopCh <-chan struct{}) {
	for {
		select {
		case <-stopCh:
			for {
				select {
				case <-s.queue:
					s.inflight.Done()
				default:
					return
				}
			}
		case event := <-s.queue:
			select {
			case <-stopCh:
				s.inflight.Done()
				continue
			default:
			}
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan struct{})
			go func() {
				select {
				case <-stopCh:
					cancel()
				case <-done:
				}
			}()
			s.dispatchEvent(ctx, event)
			close(done)
			cancel()
			s.inflight.Done()
		}
	}
}

func (s *AlertService) runPatrolLoop(stopCh <-chan struct{}) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		<-stopCh
		cancel()
	}()

	// Establish initial node baseline immediately on startup so cold-start
	// restarts never emit false offline/recovery alerts.
	if s.agents != nil {
		if err := s.CheckNodes(ctx); err != nil && ctx.Err() == nil {
			s.logger.Printf("[alerts] initial node baseline check failed: %v", err)
		}
	}
	// Run an initial certificate expiry scan on startup; the 24h durable
	// cooldown prevents duplicate notifications across restarts.
	if s.certificates != nil && ctx.Err() == nil {
		if err := s.CheckExpiringCertificates(ctx); err != nil && ctx.Err() == nil {
			s.logger.Printf("[alerts] initial certificate expiry check failed: %v", err)
		}
	}

	healthTicker := time.NewTicker(time.Second)
	defer healthTicker.Stop()
	nodeTicker := time.NewTicker(s.nodePatrolInterval)
	defer nodeTicker.Stop()
	pkiTicker := time.NewTicker(s.pkiPatrolInterval)
	defer pkiTicker.Stop()
	certTicker := time.NewTicker(s.certPatrolInterval)
	defer certTicker.Stop()

	for {
		select {
		case <-stopCh:
			return
		case <-healthTicker.C:
			s.checkLocalHealth(ctx)
		case <-nodeTicker.C:
			if s.agents != nil {
				if err := s.CheckNodes(ctx); err != nil && ctx.Err() == nil {
					s.logger.Printf("[alerts] node patrol check failed: %v", err)
				}
			}
			if ctx.Err() == nil {
				if err := s.CheckAlertRules(ctx); err != nil && ctx.Err() == nil {
					s.logger.Printf("[alerts] alert rule patrol check failed: %v", err)
				}
			}
		case <-pkiTicker.C:
			if s.pki != nil {
				if err := s.CheckPKIAlerts(ctx); err != nil && ctx.Err() == nil {
					s.logger.Printf("[alerts] pki patrol check failed: %v", err)
				}
			}
		case <-certTicker.C:
			if s.certificates != nil {
				if err := s.CheckExpiringCertificates(ctx); err != nil && ctx.Err() == nil {
					s.logger.Printf("[alerts] certificate expiry check failed: %v", err)
				}
			}
		}
	}
}

// CheckNodes inspects current agent statuses and emits node.offline /
// node.recovered on state transitions. The first call establishes a baseline
// snapshot without emitting alerts so cold starts do not cause false positives.
func (s *AlertService) CheckNodes(ctx context.Context) error {
	if s.agents == nil {
		return nil
	}
	s.nodeCheckMu.Lock()
	defer s.nodeCheckMu.Unlock()
	agents, err := s.agents.List(ctx)
	if err != nil {
		return err
	}
	now := s.now().UTC()
	var events []AlertEvent
	var toPersist []storage.AlertNodeStateRow

	s.mu.Lock()
	needLoadPersisted := !s.nodeBaselineInit
	s.mu.Unlock()
	var loadedPersisted map[string]string
	if needLoadPersisted && s.store != nil {
		if rows, loadErr := s.store.ListAlertNodeStates(ctx); loadErr == nil {
			loadedPersisted = make(map[string]string, len(rows))
			for _, row := range rows {
				loadedPersisted[row.AgentID] = row.Status
			}
		}
	}

	s.mu.Lock()
	firstPass := !s.nodeBaselineInit
	if firstPass && loadedPersisted != nil {
		for id, st := range loadedPersisted {
			s.persistedNodes[id] = st
		}
	}
	s.nodeBaselineInit = true
	seen := make(map[string]struct{}, len(agents))
	for _, agent := range agents {
		status := strings.ToLower(strings.TrimSpace(agent.Status))
		if status != "online" {
			status = "offline"
		}
		seen[agent.ID] = struct{}{}
		prev, existed := s.nodeStatuses[agent.ID]
		s.nodeStatuses[agent.ID] = status
		if persisted, ok := s.persistedNodes[agent.ID]; !ok || persisted != status {
			s.persistedNodes[agent.ID] = status
			toPersist = append(toPersist, storage.AlertNodeStateRow{
				AgentID:   agent.ID,
				Status:    status,
				UpdatedAt: now,
			})
		}
		if firstPass || !existed || prev == status {
			continue
		}
		name := NodeDisplayName(agent.ID, agent.Name)
		if prev == "online" && status == "offline" {
			events = append(events, AlertEvent{
				EventType:  AlertEventNodeOffline,
				Severity:   "critical",
				TargetID:   agent.ID,
				DedupKey:   fmt.Sprintf("%s:%s", AlertEventNodeOffline, agent.ID),
				Title:      fmt.Sprintf("节点离线: %s", name),
				Summary:    fmt.Sprintf("节点 %s 心跳超时，状态已转为离线。", name),
				Details:    map[string]any{"agent_id": agent.ID, "agent_name": name, "last_seen_at": agent.LastSeenAt},
				OccurredAt: now,
			})
		} else if prev == "offline" && status == "online" {
			events = append(events, AlertEvent{
				EventType:  AlertEventNodeRecovered,
				Severity:   "info",
				TargetID:   agent.ID,
				DedupKey:   fmt.Sprintf("%s:%s", AlertEventNodeRecovered, agent.ID),
				Title:      fmt.Sprintf("节点恢复在线: %s", name),
				Summary:    fmt.Sprintf("节点 %s 已恢复在线。", name),
				Details:    map[string]any{"agent_id": agent.ID, "agent_name": name, "last_seen_at": agent.LastSeenAt},
				OccurredAt: now,
			})
		}
	}
	for id := range s.nodeStatuses {
		if _, ok := seen[id]; !ok {
			delete(s.nodeStatuses, id)
		}
	}
	s.mu.Unlock()

	if s.store != nil && len(toPersist) > 0 {
		for _, row := range toPersist {
			_ = s.store.SaveAlertNodeState(ctx, row)
		}
	}

	for _, event := range events {
		s.Emit(event)
	}
	return nil
}

// CheckExpiringCertificates scans managed public certificates using the shared
// CertificateExpiresSoon helper and emits cert.expiring alerts.
func (s *AlertService) CheckExpiringCertificates(ctx context.Context) error {
	if s.certificates == nil {
		return nil
	}
	s.certCheckMu.Lock()
	defer s.certCheckMu.Unlock()
	certs, err := s.certificates.List(ctx, "")
	if err != nil {
		return err
	}
	now := s.now().UTC()
	threshold := now.Add(alertCertExpiryWindow)
	for _, cert := range certs {
		if !cert.Enabled {
			continue
		}
		if !CertificateExpiresSoon(cert, now, threshold) {
			continue
		}
		notAfter, parseErr := time.Parse(time.RFC3339, cert.NotAfter)
		daysLeft := 0
		if parseErr == nil {
			daysLeft = int(notAfter.Sub(now).Hours() / 24)
			if daysLeft < 0 {
				daysLeft = 0
			}
		}
		s.Emit(AlertEvent{
			EventType:        AlertEventCertExpiring,
			Severity:         "warning",
			TargetID:         strconv.Itoa(cert.ID),
			DedupKey:         fmt.Sprintf("%s:%d:%s", AlertEventCertExpiring, cert.ID, cert.NotAfter),
			CooldownOverride: alertCertExpiryCooldown,
			Title:            fmt.Sprintf("证书即将过期: %s", cert.Domain),
			Summary:          fmt.Sprintf("证书 %s (#%d) 将于 %s 过期（剩余约 %d 天）。", cert.Domain, cert.ID, cert.NotAfter, daysLeft),
			Details: map[string]any{
				"cert_id":   cert.ID,
				"domain":    cert.Domain,
				"not_after": cert.NotAfter,
				"days_left": daysLeft,
			},
			OccurredAt: now,
		})
	}
	return nil
}

// CheckPKIAlerts consumes DerivePKIAlerts output from the PKI service and
// dispatches notifications only when an alert is newly added or its severity
// escalates.
func (s *AlertService) CheckPKIAlerts(ctx context.Context) error {
	if s.pki == nil {
		return nil
	}
	s.pkiCheckMu.Lock()
	defer s.pkiCheckMu.Unlock()
	alerts, err := s.pki.Alerts(ctx)
	if err != nil {
		if errors.Is(err, ErrPKIRuntimeUnavailable) {
			return nil
		}
		return err
	}
	now := s.now().UTC()
	var events []AlertEvent

	s.mu.Lock()
	active := make(map[string]PKIAlertLevel, len(alerts))
	for _, alert := range alerts {
		active[alert.ID] = alert.Level
		prevLevel, existed := s.pkiAlertLevels[alert.ID]
		if existed && pkiAlertRank(alert.Level) <= pkiAlertRank(prevLevel) {
			continue
		}
		severity := "warning"
		if alert.Level == PKIAlertCritical || alert.Level == PKIAlertFailedClosed {
			severity = "critical"
		}
		reason := strings.TrimSpace(alert.Reason)
		if reason == "" {
			reason = alert.Kind
		}
		events = append(events, AlertEvent{
			EventType: AlertEventPKIAlert,
			Severity:  severity,
			TargetID:  alert.ObjectID,
			DedupKey:  fmt.Sprintf("%s:%s:%s", AlertEventPKIAlert, alert.ID, alert.Level),
			Title:     fmt.Sprintf("内部 PKI 异常 (%s): %s", alert.Level, alert.ObjectID),
			Summary:   fmt.Sprintf("PKI 对象 %s/%s 触发 %s 告警（级别 %s）：%s", alert.ObjectType, alert.ObjectID, alert.Kind, alert.Level, reason),
			Details: map[string]any{
				"alert_id":    alert.ID,
				"kind":        alert.Kind,
				"object_type": alert.ObjectType,
				"object_id":   alert.ObjectID,
				"level":       string(alert.Level),
				"reason":      reason,
			},
			OccurredAt: now,
		})
	}
	s.pkiAlertLevels = active
	s.mu.Unlock()

	for _, event := range events {
		s.Emit(event)
	}
	return nil
}

// SetTelegramBotResolver attaches or replaces the managed Telegram Bot resolver.
func (s *AlertService) SetTelegramBotResolver(resolver TelegramBotResolver) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.telegramBots = resolver
	s.mu.Unlock()
}

func (s *AlertService) getTelegramBotResolver() TelegramBotResolver {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.telegramBots
}

// ListTelegramBotReferences returns all alert channels referencing the given
// managed Telegram Bot ID.
func (s *AlertService) ListTelegramBotReferences(ctx context.Context, botID string) ([]AlertChannelReference, error) {
	botID = strings.TrimSpace(botID)
	if botID == "" || s == nil || s.store == nil {
		return []AlertChannelReference{}, nil
	}
	rows, err := s.store.ListAlertChannels(ctx)
	if err != nil {
		return nil, err
	}
	refs := make([]AlertChannelReference, 0)
	for _, row := range rows {
		if row.Type != AlertChannelTypeTelegram {
			continue
		}
		cfg := parseStoredChannelConfig(row.ConfigJSON)
		if strings.TrimSpace(stringConfigValue(cfg, "bot_id")) == botID {
			refs = append(refs, AlertChannelReference{
				ID:      row.ID,
				Name:    row.Name,
				Enabled: row.Enabled,
			})
		}
	}
	return refs, nil
}

// CountChannelsByTelegramBot returns the number of alert channels referencing
// each managed Telegram Bot ID.
func (s *AlertService) CountChannelsByTelegramBot(ctx context.Context) (map[string]int, error) {
	counts := map[string]int{}
	if s == nil || s.store == nil {
		return counts, nil
	}
	rows, err := s.store.ListAlertChannels(ctx)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if row.Type != AlertChannelTypeTelegram {
			continue
		}
		cfg := parseStoredChannelConfig(row.ConfigJSON)
		if botID := strings.TrimSpace(stringConfigValue(cfg, "bot_id")); botID != "" {
			counts[botID]++
		}
	}
	return counts, nil
}

// DetachTelegramBotChannels disables and detaches all alert channels referencing
// botID so forced deletion of a managed bot never leaves dangling active channels.
func (s *AlertService) DetachTelegramBotChannels(ctx context.Context, botID string) (int, error) {
	botID = strings.TrimSpace(botID)
	if botID == "" || s == nil || s.store == nil {
		return 0, nil
	}
	rows, err := s.store.ListAlertChannels(ctx)
	if err != nil {
		return 0, err
	}
	detached := 0
	now := s.now().UTC().Truncate(time.Microsecond)
	for _, row := range rows {
		if row.Type != AlertChannelTypeTelegram {
			continue
		}
		cfg := parseStoredChannelConfig(row.ConfigJSON)
		if strings.TrimSpace(stringConfigValue(cfg, "bot_id")) != botID {
			continue
		}
		delete(cfg, "bot_id")
		cfg["inline_actions"] = false
		encoded, err := json.Marshal(cfg)
		if err != nil {
			return detached, err
		}
		row.Enabled = false
		row.ConfigJSON = string(encoded)
		row.UpdatedAt = now
		if err := s.store.SaveAlertChannel(ctx, row); err != nil {
			return detached, err
		}
		detached++
	}
	return detached, nil
}

// ListChannels returns all configured alert channels with secrets redacted
// along with each channel's latest delivery health summary.
func (s *AlertService) ListChannels(ctx context.Context) ([]AlertChannel, error) {
	rows, err := s.store.ListAlertChannels(ctx)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return []AlertChannel{}, nil
	}
	latestByChannel, err := s.store.LatestAlertDeliveriesByChannel(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]AlertChannel, 0, len(rows))
	names := s.alertAgentNames(ctx)
	for _, row := range rows {
		ch := alertChannelFromRow(row)
		if latest, ok := latestByChannel[row.ID]; ok {
			ch.LastDelivery = alertChannelLastDeliveryFromRow(latest, names)
		}
		result = append(result, ch)
	}
	return result, nil
}

// GetChannel returns a single alert channel with secrets redacted along with
// its latest delivery health summary.
func (s *AlertService) GetChannel(ctx context.Context, id string) (AlertChannel, error) {
	row, found, err := s.store.GetAlertChannel(ctx, id)
	if err != nil {
		return AlertChannel{}, err
	}
	if !found {
		return AlertChannel{}, ErrAlertChannelNotFound
	}
	ch := alertChannelFromRow(row)
	if latest, err := s.store.ListAlertDeliveries(ctx, storage.AlertDeliveryQuery{ChannelID: row.ID, Limit: 1}); err == nil && len(latest) > 0 {
		ch.LastDelivery = alertChannelLastDeliveryFromRow(latest[0], s.alertAgentNames(ctx))
	}
	return ch, nil
}

// CreateChannel validates non-secret config, encrypts secrets into Secret
// Vault, and persists the new channel.
func (s *AlertService) CreateChannel(ctx context.Context, input AlertChannelInput) (AlertChannel, error) {
	channelID := randomAlertChannelID()
	row, err := s.prepareChannelRow(ctx, channelID, nil, input)
	if err != nil {
		return AlertChannel{}, err
	}
	if err := s.store.SaveAlertChannel(ctx, row); err != nil {
		return AlertChannel{}, err
	}
	return alertChannelFromRow(row), nil
}

// UpdateChannel updates an alert channel, rotating Vault secrets when new
// secrets are provided and preserving existing Vault secrets when omitted.
func (s *AlertService) UpdateChannel(ctx context.Context, id string, input AlertChannelInput) (AlertChannel, error) {
	existing, found, err := s.store.GetAlertChannel(ctx, id)
	if err != nil {
		return AlertChannel{}, err
	}
	if !found {
		return AlertChannel{}, ErrAlertChannelNotFound
	}
	row, err := s.prepareChannelRow(ctx, existing.ID, &existing, input)
	if err != nil {
		return AlertChannel{}, err
	}
	if err := s.store.SaveAlertChannel(ctx, row); err != nil {
		return AlertChannel{}, err
	}
	ch := alertChannelFromRow(row)
	if latest, err := s.store.ListAlertDeliveries(ctx, storage.AlertDeliveryQuery{ChannelID: row.ID, Limit: 1}); err == nil && len(latest) > 0 {
		ch.LastDelivery = alertChannelLastDeliveryFromRow(latest[0], s.alertAgentNames(ctx))
	}
	return ch, nil
}

// DeleteChannel removes an alert channel by ID.
func (s *AlertService) DeleteChannel(ctx context.Context, id string) error {
	deleted, err := s.store.DeleteAlertChannel(ctx, id)
	if err != nil {
		return err
	}
	if !deleted {
		return ErrAlertChannelNotFound
	}
	return nil
}

// TestChannel sends an immediate synchronous test notification through the
// specified channel and records the delivery outcome.
func (s *AlertService) TestChannel(ctx context.Context, id string) (AlertDelivery, error) {
	row, found, err := s.store.GetAlertChannel(ctx, id)
	if err != nil {
		return AlertDelivery{}, err
	}
	if !found {
		return AlertDelivery{}, ErrAlertChannelNotFound
	}
	now := s.now().UTC()
	event := AlertEvent{
		EventType:  AlertEventTest,
		Severity:   "info",
		TargetID:   row.ID,
		DedupKey:   fmt.Sprintf("%s:%s:%d", AlertEventTest, row.ID, now.UnixNano()),
		Title:      "NRE 告警测试通知",
		Summary:    fmt.Sprintf("这是一条来自 NRE 控制面的测试告警，用于验证渠道「%s」连通性。", row.Name),
		Details:    map[string]any{"channel_id": row.ID, "channel_name": row.Name, "test": true},
		OccurredAt: now,
	}
	return s.deliverToChannel(ctx, row, event, 0)
}

// TestChannelDraft validates a draft channel configuration (optionally merging
// stored Vault secrets from an existing channel_id while applying clear_secrets)
// and sends a single synchronous probe without mutating persisted channels,
// Vault secrets, or delivery history.
func (s *AlertService) TestChannelDraft(ctx context.Context, input AlertChannelTestInput) (AlertDelivery, error) {
	var existing *storage.AlertChannelRow
	channelID := strings.TrimSpace(input.ChannelID)
	if channelID != "" {
		row, found, err := s.store.GetAlertChannel(ctx, channelID)
		if err != nil {
			return AlertDelivery{}, err
		}
		if !found {
			return AlertDelivery{}, ErrAlertChannelNotFound
		}
		existing = &row
	}

	channelType := strings.ToLower(strings.TrimSpace(input.Type))
	if channelType == "" && existing != nil {
		channelType = existing.Type
	}
	if existing != nil && channelType != existing.Type {
		return AlertDelivery{}, fmt.Errorf("%w: alert channel type cannot be changed after creation", ErrInvalidArgument)
	}
	switch channelType {
	case AlertChannelTypeWebhook, AlertChannelTypeTelegram, AlertChannelTypeSMTP, AlertChannelTypeBark:
	default:
		return AlertDelivery{}, fmt.Errorf("%w: unsupported alert channel type %q", ErrInvalidArgument, channelType)
	}

	name := strings.TrimSpace(input.Name)
	if len(name) > 120 {
		return AlertDelivery{}, fmt.Errorf("%w: alert channel name is too long", ErrInvalidArgument)
	}
	if name == "" && existing != nil {
		name = existing.Name
	}
	if name == "" {
		name = channelType
	}

	sanitizedConfig, err := s.validateAndNormalizeChannelConfig(ctx, channelType, input.Config)
	if err != nil {
		return AlertDelivery{}, err
	}

	effectiveSecrets, err := s.resolveDraftSecrets(ctx, channelType, existing, input.Secrets, input.ClearSecrets)
	if err != nil {
		return AlertDelivery{}, err
	}
	defer func() {
		for k := range effectiveSecrets {
			delete(effectiveSecrets, k)
		}
	}()

	switch channelType {
	case AlertChannelTypeTelegram:
		if strings.TrimSpace(stringConfigValue(sanitizedConfig, "bot_id")) == "" && strings.TrimSpace(effectiveSecrets["bot_token"]) == "" {
			return AlertDelivery{}, fmt.Errorf("%w: telegram channel requires config.bot_id or secrets.bot_token", ErrInvalidArgument)
		}
	case AlertChannelTypeBark:
		if strings.TrimSpace(effectiveSecrets["device_key"]) == "" {
			return AlertDelivery{}, fmt.Errorf("%w: bark channel requires secrets.device_key", ErrInvalidArgument)
		}
	}

	configJSON, err := json.Marshal(sanitizedConfig)
	if err != nil {
		return AlertDelivery{}, err
	}
	draftRow := storage.AlertChannelRow{
		ID:         channelID,
		Name:       name,
		Type:       channelType,
		ConfigJSON: string(configJSON),
	}
	now := s.now().UTC()
	targetID := channelID
	if targetID == "" {
		targetID = "draft"
	}
	event := AlertEvent{
		EventType:  AlertEventTest,
		Severity:   "info",
		TargetID:   targetID,
		DedupKey:   fmt.Sprintf("%s:%s:%d", AlertEventTest, targetID, now.UnixNano()),
		Title:      "NRE 告警测试通知",
		Summary:    fmt.Sprintf("这是一条来自 NRE 控制面的草稿测试告警，用于验证渠道「%s」配置。", name),
		Details:    map[string]any{"channel_id": channelID, "channel_name": name, "test": true, "draft": true},
		OccurredAt: now,
	}

	attemptCtx, cancel := context.WithTimeout(ctx, s.requestTimeout)
	sendErr := s.sendOnce(attemptCtx, draftRow, effectiveSecrets, event)
	cancel()

	status := "sent"
	errMsg := ""
	if sendErr != nil {
		status = "failed"
		errMsg = redactSecretStrings(sendErr.Error(), effectiveSecrets)
	}
	return AlertDelivery{
		ChannelID:    channelID,
		ChannelName:  name,
		ChannelType:  channelType,
		EventType:    event.EventType,
		TargetID:     event.TargetID,
		DedupKey:     event.DedupKey,
		Severity:     event.Severity,
		Title:        event.Title,
		Summary:      event.Summary,
		Status:       status,
		Attempts:     1,
		ErrorMessage: errMsg,
		CreatedAt:    now.Format(time.RFC3339),
		OccurredAt:   event.OccurredAt.UTC().Format(time.RFC3339Nano),
	}, nil
}

// GetMute returns the current global temporary alert mute state. Expired mutes
// automatically report active=false.
func (s *AlertService) GetMute(ctx context.Context) (AlertMuteState, error) {
	record, found, err := s.store.GetAlertMute(ctx)
	if err != nil {
		return AlertMuteState{}, err
	}
	if !found {
		return AlertMuteState{Active: false, RemainingSeconds: 0}, nil
	}
	now := s.now().UTC()
	updatedAt := ""
	if !record.UpdatedAt.IsZero() {
		updatedAt = record.UpdatedAt.UTC().Format(time.RFC3339)
	}
	if !record.MutedUntil.After(now) {
		return AlertMuteState{
			Snapshot:         record.Snapshot,
			Active:           false,
			RemainingSeconds: 0,
			UpdatedAt:        updatedAt,
		}, nil
	}
	diff := record.MutedUntil.Sub(now)
	remaining := int64(diff / time.Second)
	if diff%time.Second > 0 {
		remaining++
	}
	if remaining < 1 {
		remaining = 1
	}
	return AlertMuteState{
		Active:           true,
		Snapshot:         record.Snapshot,
		MutedUntil:       record.MutedUntil.UTC().Format(time.RFC3339),
		Reason:           record.Reason,
		RemainingSeconds: remaining,
		UpdatedAt:        updatedAt,
	}, nil
}

// SetMute activates or updates global temporary alert muting persisted in the
// meta table. Past timestamps or durations exceeding 30 days are rejected.
func (s *AlertService) SetMute(ctx context.Context, input AlertMuteInput) (AlertMuteState, error) {
	now := s.now().UTC()
	var mutedUntil time.Time
	if rawUntil := strings.TrimSpace(input.MutedUntil); rawUntil != "" {
		parsed, err := parseAlertTimestamp(rawUntil)
		if err != nil {
			return AlertMuteState{}, fmt.Errorf("%w: muted_until must be a valid RFC3339 timestamp", ErrInvalidArgument)
		}
		mutedUntil = parsed.UTC()
	} else if input.DurationSeconds > 0 {
		if input.DurationSeconds > int(alertMaxMuteDuration/time.Second) {
			return AlertMuteState{}, fmt.Errorf("%w: mute duration cannot exceed 30 days", ErrInvalidArgument)
		}
		mutedUntil = now.Add(time.Duration(input.DurationSeconds) * time.Second)
	} else {
		return AlertMuteState{}, fmt.Errorf("%w: duration_seconds or muted_until is required", ErrInvalidArgument)
	}

	if !mutedUntil.After(now) {
		return AlertMuteState{}, fmt.Errorf("%w: muted_until must be in the future", ErrInvalidArgument)
	}
	if mutedUntil.Sub(now) > alertMaxMuteDuration {
		return AlertMuteState{}, fmt.Errorf("%w: mute duration cannot exceed 30 days", ErrInvalidArgument)
	}

	reason := truncateRunes(strings.TrimSpace(input.Reason), alertMaxMuteReasonLen)
	record := storage.AlertMuteRecord{
		MutedUntil: mutedUntil,
		Reason:     reason,
		UpdatedAt:  now,
	}
	if err := s.store.SaveAlertMute(ctx, record); err != nil {
		return AlertMuteState{}, err
	}
	diff := mutedUntil.Sub(now)
	remaining := int64(diff / time.Second)
	if diff%time.Second > 0 {
		remaining++
	}
	if remaining < 1 {
		remaining = 1
	}
	return AlertMuteState{
		Active:           true,
		MutedUntil:       mutedUntil.Format(time.RFC3339),
		Reason:           reason,
		RemainingSeconds: remaining,
		UpdatedAt:        now.Format(time.RFC3339),
	}, nil
}

// ClearMute immediately disables global temporary alert muting.
func (s *AlertService) ClearMute(ctx context.Context) (AlertMuteState, error) {
	if err := s.store.ClearAlertMute(ctx); err != nil {
		return AlertMuteState{}, err
	}
	return AlertMuteState{
		Active:           false,
		RemainingSeconds: 0,
		UpdatedAt:        s.now().UTC().Format(time.RFC3339),
	}, nil
}

// ListDeliveries queries bounded alert delivery history.
func (s *AlertService) ListDeliveries(ctx context.Context, query AlertDeliveryQuery) ([]AlertDelivery, error) {
	page, err := s.QueryDeliveries(ctx, query)
	if err != nil {
		return nil, err
	}
	return page.Deliveries, nil
}

// QueryDeliveries queries alert delivery history with search, time bounds,
// optional service_id filtering, and pagination metadata.
func (s *AlertService) QueryDeliveries(ctx context.Context, query AlertDeliveryQuery) (AlertDeliveryPage, error) {
	pageSize := query.PageSize
	if pageSize <= 0 {
		pageSize = query.Limit
	}
	if pageSize <= 0 {
		pageSize = alertDefaultPageSize
	}
	if pageSize > alertMaxPageSize {
		pageSize = alertMaxPageSize
	}
	page := query.Page
	if page <= 0 {
		page = 1
	}

	storeQuery := storage.AlertDeliveryQuery{
		ChannelID: query.ChannelID,
		RuleID:    query.RuleID,
		EventType: query.EventType,
		Status:    query.Status,
		Query:     query.Query,
		Since:     query.Since,
		Until:     query.Until,
	}

	if query.ServiceID > 0 || query.Unbounded {
		storeQuery.Unbounded = true
		storePage, err := s.store.QueryAlertDeliveries(ctx, storeQuery)
		if err != nil {
			return AlertDeliveryPage{}, err
		}
		items := make([]AlertDelivery, 0, len(storePage.Rows))
		for _, row := range storePage.Rows {
			items = append(items, alertDeliveryFromRow(row))
		}
		s.attachAffectedServices(ctx, items)
		if query.ServiceID > 0 {
			filtered := make([]AlertDelivery, 0, len(items))
			for _, item := range items {
				if alertDeliveryHasServiceID(item, query.ServiceID) {
					filtered = append(filtered, item)
				}
			}
			items = filtered
		}
		total := int64(len(items))
		if query.Unbounded {
			return AlertDeliveryPage{
				Deliveries: items,
				Total:      total,
				Page:       1,
				PageSize:   len(items),
				HasMore:    false,
			}, nil
		}
		start := (page - 1) * pageSize
		if start > len(items) {
			start = len(items)
		}
		end := start + pageSize
		if end > len(items) {
			end = len(items)
		}
		sliced := items[start:end]
		if sliced == nil {
			sliced = []AlertDelivery{}
		}
		return AlertDeliveryPage{
			Deliveries: sliced,
			Total:      total,
			Page:       page,
			PageSize:   pageSize,
			HasMore:    int64(end) < total,
		}, nil
	}

	storeQuery.Limit = pageSize
	storeQuery.Offset = (page - 1) * pageSize
	storePage, err := s.store.QueryAlertDeliveries(ctx, storeQuery)
	if err != nil {
		return AlertDeliveryPage{}, err
	}
	items := make([]AlertDelivery, 0, len(storePage.Rows))
	for _, row := range storePage.Rows {
		items = append(items, alertDeliveryFromRow(row))
	}
	s.attachAffectedServices(ctx, items)
	hasMore := int64(storeQuery.Offset+len(items)) < storePage.Total
	return AlertDeliveryPage{
		Deliveries: items,
		Total:      storePage.Total,
		Page:       page,
		PageSize:   pageSize,
		HasMore:    hasMore,
	}, nil
}

// GetDelivery fetches a single alert delivery by ID with affected services attached.
func (s *AlertService) GetDelivery(ctx context.Context, id uint64) (AlertDelivery, error) {
	row, found, err := s.store.GetAlertDelivery(ctx, id)
	if err != nil {
		return AlertDelivery{}, err
	}
	if !found {
		return AlertDelivery{}, ErrAlertDeliveryNotFound
	}
	items := []AlertDelivery{alertDeliveryFromRow(row)}
	s.attachAffectedServices(ctx, items)
	return items[0], nil
}

// RetryDelivery re-sends an existing delivery through its original channel
// synchronously (bypassing global mute) and records the new delivery outcome.
func (s *AlertService) RetryDelivery(ctx context.Context, id uint64) (AlertDelivery, error) {
	orig, found, err := s.store.GetAlertDelivery(ctx, id)
	if err != nil {
		return AlertDelivery{}, err
	}
	if !found {
		return AlertDelivery{}, ErrAlertDeliveryNotFound
	}
	chRow, chFound, err := s.store.GetAlertChannel(ctx, orig.ChannelID)
	if err != nil {
		return AlertDelivery{}, err
	}
	if !chFound {
		return AlertDelivery{}, ErrAlertChannelNotFound
	}
	if !chRow.Enabled {
		return AlertDelivery{}, ErrAlertChannelDisabled
	}

	event := AlertEvent{
		EventType: orig.EventType,
		Severity:  orig.Severity,
		TargetID:  orig.TargetID,
		DedupKey:  orig.DedupKey,
		RuleID:    orig.RuleID,
		RuleName:  orig.RuleName,
		Title:     orig.Title,
		Summary:   orig.Summary,
		Details: map[string]any{
			"retry_of_delivery_id": orig.ID,
			"channel_id":           chRow.ID,
			"channel_name":         chRow.Name,
		},
		retryOfDeliveryID: orig.ID,
		retryAgentID:      orig.EventAgentID,
	}
	if orig.OccurredAt != nil {
		event.OccurredAt = orig.OccurredAt.UTC()
	}
	delivery, err := s.deliverToChannel(ctx, chRow, s.labelAlertEvent(ctx, event), 0)
	if err != nil {
		return AlertDelivery{}, err
	}
	items := []AlertDelivery{delivery}
	s.attachAffectedServices(ctx, items)
	return items[0], nil
}

// alertCertificateRowLister reads certificate rows for affected-service
// resolution of certificate events.
type alertCertificateRowLister interface {
	ListManagedCertificates(context.Context) ([]storage.ManagedCertificateRow, error)
}

// attachAffectedServices resolves the services each delivery's event
// affects. Resolution is best effort: lookup failures leave the field empty.
func (s *AlertService) attachAffectedServices(ctx context.Context, deliveries []AlertDelivery) {
	if len(deliveries) == 0 {
		return
	}
	names := s.alertAgentNames(ctx)
	for i := range deliveries {
		d := &deliveries[i]
		// A deleted agent no longer has a reliable access binding. The name
		// lookup shares one inventory read across all events on this page.
		if d.AgentID != "" && names(d.AgentID) == "" {
			d.AgentID = ""
		}
		if nodeAlert(d.EventType) {
			d.AgentName = names(d.TargetID)
			d.Title, d.Summary = displayAlertAgent(d.Title, d.Summary, d.TargetID, d.AgentName)
		} else if d.EventType == AlertEventCertRenewalFailed {
			if id := certificateAlertAgent(d.Summary); id != "" {
				d.issuerAgentID = id
				d.Summary = certificateAlertSummary(d.Summary, id, names(id))
			}
		}
	}
	services, ok, err := listServicesIfSupported(ctx, s.store)
	if err != nil || !ok || len(services) == 0 {
		return
	}
	var certificateUsage map[string][]ServiceReference
	for index := range deliveries {
		delivery := &deliveries[index]
		target := strings.TrimSpace(delivery.TargetID)
		if target == "" {
			continue
		}
		switch {
		case delivery.EventType == AlertEventBackendUnhealthy || delivery.EventType == AlertEventBackendRecovered:
			dedupKey := delivery.DedupKey
			if rest, ok := strings.CutPrefix(dedupKey, "rule:"); ok {
				if _, afterRuleID, found := strings.Cut(rest, ":"); found {
					dedupKey = afterRuleID
				}
			}
			for _, svc := range services {
				generation, _, _ := strings.Cut(svc.ConfigVersion, ".")
				if strconv.Itoa(svc.ID) == target && generation != "" && strings.HasPrefix(dedupKey, delivery.EventType+":"+generation+":") {
					delivery.AffectedServices = []ServiceReference{serviceReferenceOf(svc)}
					break
				}
			}
		case delivery.EventType == AlertEventMCPServiceChanged:
			if svcID, convErr := strconv.Atoi(target); convErr == nil && svcID > 0 {
				for _, svc := range services {
					if svc.ID == svcID {
						delivery.AffectedServices = []ServiceReference{serviceReferenceOf(svc)}
						break
					}
				}
			}
		case strings.HasPrefix(delivery.EventType, "node."), strings.HasPrefix(delivery.EventType, "traffic."):
			if refs := servicesOnAgent(services, target); len(refs) > 0 {
				delivery.AffectedServices = refs
			}
		case strings.HasPrefix(delivery.EventType, "cert."):
			if certificateUsage == nil {
				certificateUsage = map[string][]ServiceReference{}
				if lister, ok := s.store.(alertCertificateRowLister); ok {
					for _, cert := range alertServiceCertificates(ctx, lister, services) {
						certificateUsage[strconv.Itoa(cert.ID)] = cert.UsedByServices
					}
				}
			}
			if refs := certificateUsage[target]; len(refs) > 0 {
				delivery.AffectedServices = refs
			}
		}
	}
}

// ClearDeliveries removes all stored alert delivery history rows and returns
// the number of deleted entries.
func (s *AlertService) ClearDeliveries(ctx context.Context) (int64, error) {
	if s == nil || s.store == nil {
		return 0, fmt.Errorf("alert store unavailable")
	}
	return s.store.ClearAlertDeliveries(ctx)
}

func (s *AlertService) prepareChannelRow(ctx context.Context, channelID string, existing *storage.AlertChannelRow, input AlertChannelInput) (storage.AlertChannelRow, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return storage.AlertChannelRow{}, fmt.Errorf("%w: alert channel name is required", ErrInvalidArgument)
	}
	if len(name) > 120 {
		return storage.AlertChannelRow{}, fmt.Errorf("%w: alert channel name is too long", ErrInvalidArgument)
	}
	channelType := strings.ToLower(strings.TrimSpace(input.Type))
	if channelType == "" && existing != nil {
		channelType = existing.Type
	}
	if existing != nil && channelType != existing.Type {
		return storage.AlertChannelRow{}, fmt.Errorf("%w: alert channel type cannot be changed after creation", ErrInvalidArgument)
	}
	switch channelType {
	case AlertChannelTypeWebhook, AlertChannelTypeTelegram, AlertChannelTypeSMTP, AlertChannelTypeBark:
	default:
		return storage.AlertChannelRow{}, fmt.Errorf("%w: unsupported alert channel type %q", ErrInvalidArgument, channelType)
	}

	enabled := true
	if existing != nil {
		enabled = existing.Enabled
	}
	if input.Enabled != nil {
		enabled = *input.Enabled
	}

	cooldown := alertDefaultCooldownSeconds
	if existing != nil {
		cooldown = existing.CooldownSeconds
	}
	if input.CooldownSeconds != nil {
		if *input.CooldownSeconds < 0 || *input.CooldownSeconds > alertMaxCooldownSeconds {
			return storage.AlertChannelRow{}, fmt.Errorf("%w: cooldown_seconds must be between 0 and %d", ErrInvalidArgument, alertMaxCooldownSeconds)
		}
		cooldown = *input.CooldownSeconds
	}

	events, err := normalizeAlertEvents(input.Events)
	if err != nil {
		return storage.AlertChannelRow{}, err
	}

	sanitizedConfig, err := s.validateAndNormalizeChannelConfig(ctx, channelType, input.Config)
	if err != nil {
		return storage.AlertChannelRow{}, err
	}

	secretRef, configuredSecretFields, err := s.syncChannelSecrets(ctx, channelID, channelType, sanitizedConfig, existing, input.Secrets, input.ClearSecrets)
	if err != nil {
		return storage.AlertChannelRow{}, err
	}

	storedConfig := make(map[string]any, len(sanitizedConfig)+1)
	for k, v := range sanitizedConfig {
		storedConfig[k] = v
	}
	if len(configuredSecretFields) > 0 {
		storedConfig[alertConfigSecretFieldsKey] = configuredSecretFields
	}
	eventsJSON, _ := json.Marshal(events)
	configJSON, _ := json.Marshal(storedConfig)
	now := s.now().UTC().Truncate(time.Microsecond)
	createdAt := now
	if existing != nil && !existing.CreatedAt.IsZero() {
		createdAt = existing.CreatedAt
	}
	return storage.AlertChannelRow{
		ID:              channelID,
		Name:            name,
		Type:            channelType,
		Enabled:         enabled,
		EventsJSON:      string(eventsJSON),
		ConfigJSON:      string(configJSON),
		SecretRef:       secretRef,
		CooldownSeconds: cooldown,
		CreatedAt:       createdAt,
		UpdatedAt:       now,
	}, nil
}

func (s *AlertService) syncChannelSecrets(
	ctx context.Context,
	channelID string,
	channelType string,
	sanitizedConfig map[string]any,
	existing *storage.AlertChannelRow,
	incoming map[string]string,
	clearKeys []string,
) (string, []string, error) {
	allowedKeys := allowedSecretFieldsForChannel(channelType)
	cleanedIncoming := make(map[string]string)
	for k, v := range incoming {
		key := strings.ToLower(strings.TrimSpace(k))
		if key == "" {
			continue
		}
		if _, ok := allowedKeys[key]; !ok {
			return "", nil, fmt.Errorf("%w: unsupported secret field %q for %s channel", ErrInvalidArgument, k, channelType)
		}
		trimmedVal := strings.TrimSpace(v)
		if trimmedVal != "" {
			cleanedIncoming[key] = trimmedVal
		}
	}
	clearSet := make(map[string]struct{}, len(clearKeys))
	for _, k := range clearKeys {
		key := strings.ToLower(strings.TrimSpace(k))
		if key == "" {
			continue
		}
		if _, ok := allowedKeys[key]; !ok {
			return "", nil, fmt.Errorf("%w: unsupported secret field %q for %s channel", ErrInvalidArgument, k, channelType)
		}
		clearSet[key] = struct{}{}
	}

	existingRef := ""
	existingFields := []string{}
	if existing != nil {
		existingRef = strings.TrimSpace(existing.SecretRef)
		existingFields = extractConfiguredSecretFields(existing.ConfigJSON)
	}

	if len(cleanedIncoming) == 0 && (len(clearSet) == 0 || existingRef == "") {
		if err := validateRequiredChannelSecrets(channelType, sanitizedConfig, existingFields); err != nil {
			return "", nil, err
		}
		return existingRef, existingFields, nil
	}
	if s.vault == nil {
		return "", nil, ErrAlertVaultUnavailable
	}

	merged := make(map[string]string)
	if existingRef != "" {
		resolved, err := s.resolveChannelSecrets(ctx, existingRef)
		if err != nil {
			return "", nil, err
		}
		for k, v := range resolved {
			if _, ok := allowedKeys[k]; ok && strings.TrimSpace(v) != "" {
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

	fieldNames := make([]string, 0, len(merged))
	for k := range merged {
		fieldNames = append(fieldNames, k)
	}
	sort.Strings(fieldNames)

	if err := validateRequiredChannelSecrets(channelType, sanitizedConfig, fieldNames); err != nil {
		return "", nil, err
	}

	op := alertVaultOperationContext(channelID)
	if len(merged) == 0 {
		if existingRef != "" {
			if _, err := s.vault.Rotate(ctx, op, existingRef, "{}"); err != nil {
				return "", nil, fmt.Errorf("clear alert channel secret: %w", err)
			}
		}
		return "", []string{}, nil
	}

	encoded, err := json.Marshal(merged)
	if err != nil {
		return "", nil, err
	}
	defer clearBytes(encoded)
	if existingRef != "" {
		if _, err := s.vault.Rotate(ctx, op, existingRef, string(encoded)); err != nil {
			return "", nil, fmt.Errorf("rotate alert channel secret: %w", err)
		}
		return existingRef, fieldNames, nil
	}
	meta, err := s.vault.Create(ctx, op, alertChannelSecretName(channelID), "alert.channel."+channelID, string(encoded))
	if err != nil {
		return "", nil, fmt.Errorf("create alert channel secret: %w", err)
	}
	return meta.ID, fieldNames, nil
}

func validateRequiredChannelSecrets(channelType string, sanitizedConfig map[string]any, configuredFields []string) error {
	switch channelType {
	case AlertChannelTypeTelegram:
		if strings.TrimSpace(stringConfigValue(sanitizedConfig, "bot_id")) == "" && !stringSliceContains(configuredFields, "bot_token") {
			return fmt.Errorf("%w: telegram channel requires config.bot_id or secrets.bot_token", ErrInvalidArgument)
		}
	case AlertChannelTypeBark:
		if !stringSliceContains(configuredFields, "device_key") {
			return fmt.Errorf("%w: bark channel requires secrets.device_key", ErrInvalidArgument)
		}
	}
	return nil
}

func alertChannelSecretName(channelID string) string {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("alert-channel-%s-%d", channelID, time.Now().UTC().UnixNano())
	}
	return "alert-channel-" + channelID + "-" + hex.EncodeToString(buf)
}

func (s *AlertService) resolveDraftSecrets(
	ctx context.Context,
	channelType string,
	existing *storage.AlertChannelRow,
	incoming map[string]string,
	clearKeys []string,
) (map[string]string, error) {
	allowedKeys := allowedSecretFieldsForChannel(channelType)
	cleanedIncoming := make(map[string]string)
	for k, v := range incoming {
		key := strings.ToLower(strings.TrimSpace(k))
		if key == "" {
			continue
		}
		if _, ok := allowedKeys[key]; !ok {
			return nil, fmt.Errorf("%w: unsupported secret field %q for %s channel", ErrInvalidArgument, k, channelType)
		}
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			cleanedIncoming[key] = trimmed
		}
	}
	clearSet := make(map[string]struct{}, len(clearKeys))
	for _, k := range clearKeys {
		key := strings.ToLower(strings.TrimSpace(k))
		if key == "" {
			continue
		}
		if _, ok := allowedKeys[key]; !ok {
			return nil, fmt.Errorf("%w: unsupported secret field %q for %s channel", ErrInvalidArgument, k, channelType)
		}
		clearSet[key] = struct{}{}
	}

	merged := make(map[string]string)
	if existing != nil && strings.TrimSpace(existing.SecretRef) != "" {
		resolved, err := s.resolveChannelSecrets(ctx, existing.SecretRef)
		if err != nil {
			return nil, err
		}
		for k, v := range resolved {
			if _, ok := allowedKeys[k]; ok && strings.TrimSpace(v) != "" {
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
	return merged, nil
}

func (s *AlertService) resolveChannelSecrets(ctx context.Context, secretRef string) (map[string]string, error) {
	secretRef = strings.TrimSpace(secretRef)
	if secretRef == "" {
		return map[string]string{}, nil
	}
	if s.vault == nil {
		return nil, ErrAlertVaultUnavailable
	}
	plaintext, err := s.vault.Resolve(ctx, alertVaultOperationContext(secretRef), secretRef)
	if err != nil {
		return nil, err
	}
	defer clearBytes(plaintext)
	out := map[string]string{}
	if err := json.Unmarshal(plaintext, &out); err != nil {
		return nil, fmt.Errorf("decode alert channel secret: %w", err)
	}
	return out, nil
}

func (s *AlertService) validateAndNormalizeChannelConfig(ctx context.Context, channelType string, raw map[string]any) (map[string]any, error) {
	if raw == nil {
		raw = map[string]any{}
	}
	switch channelType {
	case AlertChannelTypeWebhook:
		targetURL := strings.TrimSpace(stringConfigValue(raw, "url"))
		if targetURL == "" {
			return nil, fmt.Errorf("%w: webhook config.url is required", ErrInvalidArgument)
		}
		if err := s.validateOutboundURL(targetURL); err != nil {
			return nil, err
		}
		method := strings.ToUpper(strings.TrimSpace(stringConfigValue(raw, "method")))
		if method == "" {
			method = http.MethodPost
		}
		if method != http.MethodPost && method != http.MethodPut {
			return nil, fmt.Errorf("%w: webhook config.method must be POST or PUT", ErrInvalidArgument)
		}
		preset, err := validateWebhookPreset(stringConfigValue(raw, "preset"))
		if err != nil {
			return nil, err
		}
		out := map[string]any{
			"url":    targetURL,
			"method": method,
		}
		if preset != "" {
			out["preset"] = preset
		}
		if headers, ok := raw["headers"].(map[string]any); ok && len(headers) > 0 {
			cleanHeaders := make(map[string]string, len(headers))
			for k, v := range headers {
				hk := strings.TrimSpace(k)
				hv := strings.TrimSpace(fmt.Sprint(v))
				if hk == "" || hv == "" {
					continue
				}
				if strings.EqualFold(hk, "authorization") || strings.ContainsAny(hk, "\r\n") || strings.ContainsAny(hv, "\r\n") {
					return nil, fmt.Errorf("%w: invalid webhook header %q (use secrets.bearer_token for Authorization)", ErrInvalidArgument, hk)
				}
				cleanHeaders[hk] = hv
			}
			if len(cleanHeaders) > 0 {
				out["headers"] = cleanHeaders
			}
		}
		return out, nil

	case AlertChannelTypeTelegram:
		chatID := strings.TrimSpace(stringConfigValue(raw, "chat_id"))
		if chatID == "" {
			return nil, fmt.Errorf("%w: telegram config.chat_id is required", ErrInvalidArgument)
		}
		botID := strings.TrimSpace(stringConfigValue(raw, "bot_id"))
		if len(botID) > 64 {
			return nil, fmt.Errorf("%w: telegram config.bot_id is too long", ErrInvalidArgument)
		}
		if botID != "" {
			if resolver := s.getTelegramBotResolver(); resolver != nil {
				if _, err := resolver.ResolveBotForAlert(ctx, botID); err != nil {
					if errors.Is(err, ErrTelegramBotNotFound) {
						return nil, fmt.Errorf("%w: referenced telegram bot %q not found", ErrInvalidArgument, botID)
					}
					return nil, err
				}
			}
		}
		apiBase := strings.TrimRight(strings.TrimSpace(stringConfigValue(raw, "api_base_url")), "/")
		if apiBase == "" {
			apiBase = "https://api.telegram.org"
		}
		if err := s.validateOutboundURL(apiBase); err != nil {
			return nil, err
		}

		parseMode := strings.ToLower(strings.TrimSpace(stringConfigValue(raw, "parse_mode")))
		if parseMode == "" {
			parseMode = "html"
		}
		if parseMode != "html" && parseMode != "plain" {
			return nil, fmt.Errorf("%w: telegram config.parse_mode must be html or plain", ErrInvalidArgument)
		}

		threadID, hasThreadID, err := parsePositiveOptionalInt64(raw, "message_thread_id")
		if err != nil {
			return nil, fmt.Errorf("%w: telegram config.message_thread_id must be a positive integer", ErrInvalidArgument)
		}

		disableNotification := boolConfigValue(raw, "disable_notification", false)
		muteLowSeverity := boolConfigValue(raw, "mute_low_severity", false)
		disableWebPagePreview := boolConfigValue(raw, "disable_web_page_preview", true)
		inlineActions := boolConfigValue(raw, "inline_actions", false)
		if inlineActions && botID == "" {
			return nil, fmt.Errorf("%w: telegram config.inline_actions requires a managed bot (config.bot_id)", ErrInvalidArgument)
		}

		out := map[string]any{
			"chat_id":                  chatID,
			"api_base_url":             apiBase,
			"parse_mode":               parseMode,
			"disable_notification":     disableNotification,
			"mute_low_severity":        muteLowSeverity,
			"disable_web_page_preview": disableWebPagePreview,
			"inline_actions":           inlineActions,
		}
		if botID != "" {
			out["bot_id"] = botID
		}
		if hasThreadID {
			out["message_thread_id"] = threadID
		}
		return out, nil

	case AlertChannelTypeSMTP:
		smtpCfg, err := parseSMTPChannelConfig(raw)
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"host":     smtpCfg.Host,
			"port":     smtpCfg.Port,
			"username": smtpCfg.Username,
			"from":     smtpCfg.From,
			"to":       smtpCfg.To,
			"use_tls":  smtpCfg.UseTLS,
			"starttls": smtpCfg.StartTLS,
		}, nil

	case AlertChannelTypeBark:
		serverURL := strings.TrimRight(strings.TrimSpace(stringConfigValue(raw, "server_url")), "/")
		if serverURL == "" {
			serverURL = "https://api.day.app"
		}
		if err := s.validateOutboundURL(serverURL); err != nil {
			return nil, err
		}
		group := strings.TrimSpace(stringConfigValue(raw, "group"))
		if group == "" {
			group = "NRE"
		}
		out := map[string]any{
			"server_url": serverURL,
			"group":      group,
		}
		if sound := strings.TrimSpace(stringConfigValue(raw, "sound")); sound != "" {
			out["sound"] = sound
		}
		return out, nil

	default:
		return nil, fmt.Errorf("%w: unsupported channel type %q", ErrInvalidArgument, channelType)
	}
}

func (s *AlertService) validateOutboundURL(rawURL string) error {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return fmt.Errorf("%w: invalid outbound URL: %v", ErrInvalidArgument, err)
	}
	scheme := strings.ToLower(strings.TrimSpace(parsed.Scheme))
	if scheme != "https" && scheme != "http" {
		return fmt.Errorf("%w: outbound URL scheme must be http or https", ErrInvalidArgument)
	}
	host := strings.TrimSpace(parsed.Hostname())
	if host == "" {
		return fmt.Errorf("%w: outbound URL host is required", ErrInvalidArgument)
	}
	if s.allowPrivateTargets {
		return nil
	}
	return validatePublicAlertHost(host)
}

func validatePublicAlertHost(host string) error {
	lower := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	if lower == "" || lower == "localhost" || strings.HasSuffix(lower, ".localhost") ||
		strings.HasSuffix(lower, ".local") || strings.HasSuffix(lower, ".internal") ||
		lower == "metadata.google.internal" {
		return fmt.Errorf("%w: outbound URL target host %q is blocked by SSRF guard", ErrInvalidArgument, host)
	}
	if ip := net.ParseIP(lower); ip != nil {
		if isDisallowedAlertIP(ip) {
			return fmt.Errorf("%w: outbound URL target IP %q is blocked by SSRF guard", ErrInvalidArgument, host)
		}
	}
	return nil
}

func isDisallowedAlertIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if v4 := ip.To4(); v4 != nil {
		ip = v4
		// Block RFC 6598 CGNAT 100.64.0.0/10 and 0.0.0.0/8 explicitly.
		if v4[0] == 100 && v4[1] >= 64 && v4[1] <= 127 {
			return true
		}
		if v4[0] == 0 {
			return true
		}
	}
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() ||
		ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() || ip.IsUnspecified() {
		return true
	}
	return false
}

func (s *AlertService) newHTTPClient() *http.Client {
	client, _ := newOutboundHTTPClient(s.requestTimeout, s.allowPrivateTargets, "")
	return client
}

func validateOutboundHTTPURL(rawURL string, allowPrivateTargets bool) error {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return fmt.Errorf("%w: invalid outbound URL: %v", ErrInvalidArgument, err)
	}
	scheme := strings.ToLower(strings.TrimSpace(parsed.Scheme))
	if scheme != "https" && scheme != "http" {
		return fmt.Errorf("%w: outbound URL scheme must be http or https", ErrInvalidArgument)
	}
	host := strings.TrimSpace(parsed.Hostname())
	if host == "" {
		return fmt.Errorf("%w: outbound URL host is required", ErrInvalidArgument)
	}
	if allowPrivateTargets {
		return nil
	}
	return validatePublicAlertHost(host)
}

func validateOutboundProxyURL(rawProxyURL string, allowPrivateTargets bool) (*url.URL, error) {
	trimmed := strings.TrimSpace(rawProxyURL)
	if trimmed == "" {
		return nil, nil
	}
	if strings.ContainsAny(trimmed, "\r\n") {
		return nil, fmt.Errorf("%w: invalid proxy_url", ErrInvalidArgument)
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid proxy_url", ErrInvalidArgument)
	}
	scheme := strings.ToLower(strings.TrimSpace(parsed.Scheme))
	switch scheme {
	case "http", "https", "socks5", "socks5h":
	default:
		return nil, fmt.Errorf("%w: proxy_url scheme must be http, https, socks5, or socks5h", ErrInvalidArgument)
	}
	host := strings.TrimSpace(parsed.Hostname())
	if host == "" {
		return nil, fmt.Errorf("%w: proxy_url host is required", ErrInvalidArgument)
	}
	if !allowPrivateTargets {
		if err := validatePublicAlertHost(host); err != nil {
			return nil, fmt.Errorf("%w: proxy_url host %q is blocked by SSRF guard", ErrInvalidArgument, host)
		}
	}
	return parsed, nil
}

func newOutboundHTTPClient(timeout time.Duration, allowPrivateTargets bool, proxyURL string) (*http.Client, error) {
	proxyFunc := http.ProxyFromEnvironment
	if strings.TrimSpace(proxyURL) != "" {
		parsedProxy, err := validateOutboundProxyURL(proxyURL, allowPrivateTargets)
		if err != nil {
			return nil, err
		}
		proxyFunc = http.ProxyURL(parsedProxy)
	}
	dialer := &net.Dialer{
		Timeout:   5 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	transport := &http.Transport{
		Proxy:               proxyFunc,
		MaxIdleConns:        16,
		IdleConnTimeout:     60 * time.Second,
		TLSHandshakeTimeout: 5 * time.Second,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			if allowPrivateTargets {
				return dialer.DialContext(ctx, network, addr)
			}
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			if err := validatePublicAlertHost(host); err != nil {
				return nil, err
			}
			if ip := net.ParseIP(host); ip != nil {
				if isDisallowedAlertIP(ip) {
					return nil, fmt.Errorf("outbound target IP %s blocked by SSRF guard", ip.String())
				}
				return dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
			}
			ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
			if err != nil {
				return nil, err
			}
			if len(ips) == 0 {
				return nil, fmt.Errorf("no IP addresses resolved for %s", host)
			}
			for _, ipAddr := range ips {
				if isDisallowedAlertIP(ipAddr.IP) {
					return nil, fmt.Errorf("resolved IP %s for %s blocked by SSRF guard", ipAddr.IP.String(), host)
				}
			}
			var lastErr error
			for _, ipAddr := range ips {
				conn, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(ipAddr.IP.String(), port))
				if dialErr == nil {
					return conn, nil
				}
				lastErr = dialErr
			}
			return nil, lastErr
		},
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= alertMaxRedirects {
				return errors.New("too many redirects")
			}
			return validateOutboundHTTPURL(req.URL.String(), allowPrivateTargets)
		},
	}, nil
}

func (s *AlertService) dispatchEvent(ctx context.Context, event AlertEvent) {
	s.dispatchEventWithRules(ctx, event)
}

func (s *AlertService) tryAcquireCooldownSlot(ctx context.Context, row storage.AlertChannelRow, event AlertEvent) (bool, string) {
	cooldown := time.Duration(row.CooldownSeconds) * time.Second
	if event.CooldownOverride > cooldown {
		cooldown = event.CooldownOverride
	}
	return s.tryAcquireCooldownSlotWithDuration(ctx, row.ID, event, cooldown)
}

func (s *AlertService) tryAcquireCooldownSlotWithDuration(ctx context.Context, channelID string, event AlertEvent, cooldown time.Duration) (bool, string) {
	if event.EventType == AlertEventTest {
		return true, ""
	}
	dedupKey := strings.TrimSpace(event.DedupKey)
	if dedupKey == "" {
		return true, ""
	}
	now := s.now().UTC()
	memoKey := channelID + "\x00" + dedupKey

	enforceCooldown := event.DedupOnce || cooldown > 0
	if !enforceCooldown {
		return true, ""
	}

	s.mu.Lock()
	if _, busy := s.inflightDedup[memoKey]; busy {
		s.mu.Unlock()
		return false, ""
	}
	if event.DedupOnce {
		if _, exists := s.cooldownMemo[memoKey]; exists {
			s.mu.Unlock()
			return false, ""
		}
	} else {
		if lastSent, ok := s.cooldownMemo[memoKey]; ok && now.Sub(lastSent) < cooldown {
			s.mu.Unlock()
			return false, ""
		}
	}
	s.inflightDedup[memoKey] = struct{}{}
	s.mu.Unlock()

	var since time.Time
	if !event.DedupOnce {
		since = now.Add(-cooldown)
	}
	found, err := s.store.HasRecentAlertDelivery(ctx, channelID, dedupKey, since)
	if err == nil && found {
		s.mu.Lock()
		delete(s.inflightDedup, memoKey)
		if !isHealthAlert(event) {
			s.cooldownMemo[memoKey] = now
		}
		s.mu.Unlock()
		return false, ""
	}
	return true, memoKey
}

func (s *AlertService) releaseCooldownSlot(memoKey string, remember bool) {
	if memoKey == "" {
		return
	}
	s.mu.Lock()
	delete(s.inflightDedup, memoKey)
	if remember {
		s.cooldownMemo[memoKey] = s.now().UTC()
	}
	s.mu.Unlock()
}

func (s *AlertService) deliverToChannel(ctx context.Context, row storage.AlertChannelRow, event AlertEvent, maxRetries int) (AlertDelivery, error) {
	secretValues, secretErr := s.resolveChannelSecrets(ctx, row.SecretRef)
	defer func() {
		for k := range secretValues {
			delete(secretValues, k)
		}
	}()

	if expected, ok := ctx.Value(notificationSnapshotKey{}).(NotificationSnapshot); ok && (secretErr != nil || expected.Channel != notificationDigest(row, secretValues)) {
		return AlertDelivery{}, ErrConflict
	}
	var lastErr error
	attempts := 0
	if secretErr != nil {
		attempts = 1
		lastErr = secretErr
	} else {
		totalAttempts := 1 + maxRetries
		if totalAttempts < 1 {
			totalAttempts = 1
		}
		for attempt := 1; attempt <= totalAttempts; attempt++ {
			if ctx.Err() != nil {
				lastErr = ctx.Err()
				break
			}
			attempts = attempt
			attemptCtx, cancel := context.WithTimeout(ctx, s.requestTimeout)
			err := s.sendOnce(attemptCtx, row, secretValues, event)
			cancel()
			if errors.Is(err, ErrConflict) {
				return AlertDelivery{}, err
			}
			if err == nil {
				lastErr = nil
				break
			}
			lastErr = err
			if ctx.Err() != nil {
				break
			}
			if attempt < totalAttempts {
				delay := s.retryBaseDelay << uint(attempt-1)
				timer := time.NewTimer(delay)
				select {
				case <-ctx.Done():
					timer.Stop()
					lastErr = ctx.Err()
					attempt = totalAttempts
				case <-timer.C:
				}
			}
		}
	}

	status := "sent"
	errMsg := ""
	if lastErr != nil {
		status = "failed"
		errMsg = redactSecretStrings(lastErr.Error(), secretValues)
	}
	// If shutdown canceled an in-flight async delivery, return immediately
	// without stalling Close() on a canceled DB write.
	if ctx.Err() != nil && event.EventType != AlertEventTest {
		return alertDeliveryFromRow(s.deliveryRow(row, event, status, attempts, errMsg)), nil
	}

	return s.recordDelivery(ctx, row, event, status, attempts, errMsg), nil
}

func (s *AlertService) deliveryRow(row storage.AlertChannelRow, event AlertEvent, status string, attempts int, errMsg string) storage.AlertDeliveryRow {
	result := storage.AlertDeliveryRow{
		ChannelID:         row.ID,
		ChannelName:       row.Name,
		ChannelType:       row.Type,
		RuleID:            event.RuleID,
		RuleName:          event.RuleName,
		EventType:         event.EventType,
		TargetID:          event.TargetID,
		DedupKey:          event.DedupKey,
		Severity:          event.Severity,
		Title:             event.Title,
		Summary:           event.Summary,
		Status:            status,
		Attempts:          attempts,
		ErrorMessage:      errMsg,
		CreatedAt:         s.now().UTC(),
		RetryOfDeliveryID: event.retryOfDeliveryID,
	}
	if isHealthAlert(event) {
		if event.retryOfDeliveryID != 0 {
			result.EventAgentID = event.retryAgentID
		} else {
			result.EventAgentID, _ = event.Details["agent_id"].(string)
		}
	}
	if !event.OccurredAt.IsZero() {
		occurred := event.OccurredAt.UTC()
		result.OccurredAt = &occurred
	}
	return result
}

func (s *AlertService) recordDelivery(ctx context.Context, row storage.AlertChannelRow, event AlertEvent, status string, attempts int, errMsg string) AlertDelivery {
	event.restoreIssuerSummary()
	result := s.deliveryRow(row, event, status, attempts, errMsg)
	saved, saveErr := s.store.RecordAlertDelivery(ctx, result)
	if saveErr != nil {
		s.logger.Printf("[alerts] failed to record delivery for channel %s: %v", row.ID, saveErr)
		return alertDeliveryFromRow(result)
	}
	return alertDeliveryFromRow(saved)
}

func (s *AlertService) sendOnce(ctx context.Context, row storage.AlertChannelRow, secretValues map[string]string, event AlertEvent) error {
	cfg := parseStoredChannelConfig(row.ConfigJSON)
	switch row.Type {
	case AlertChannelTypeWebhook:
		return s.sendWebhook(ctx, cfg, secretValues, event)
	case AlertChannelTypeTelegram:
		return s.sendTelegram(ctx, cfg, secretValues, event)
	case AlertChannelTypeSMTP:
		return s.sendSMTP(ctx, cfg, secretValues, event)
	case AlertChannelTypeBark:
		return s.sendBark(ctx, cfg, secretValues, event)
	default:
		return fmt.Errorf("unsupported alert channel type %q", row.Type)
	}
}

func (s *AlertService) sendTelegram(ctx context.Context, cfg map[string]any, secretValues map[string]string, event AlertEvent) error {
	chatID := strings.TrimSpace(stringConfigValue(cfg, "chat_id"))
	if chatID == "" {
		return errors.New("telegram chat_id is not configured")
	}

	botID := strings.TrimSpace(stringConfigValue(cfg, "bot_id"))
	botToken := strings.TrimSpace(secretValues["bot_token"])
	apiBase := strings.TrimRight(strings.TrimSpace(stringConfigValue(cfg, "api_base_url")), "/")
	proxyURL := ""
	resolver := s.getTelegramBotResolver()

	if botID != "" {
		if resolver == nil {
			return errors.New("关联的 Telegram Bot 服务不可用 (managed telegram bot service is unavailable)")
		}
		resolved, err := resolver.ResolveBotForAlert(ctx, botID)
		if expected, ok := ctx.Value(notificationSnapshotKey{}).(NotificationSnapshot); ok && (err != nil || expected.Bot != notificationDigest(resolved)) {
			return ErrConflict
		}
		if err != nil {
			return fmt.Errorf("无法加载关联的 Telegram Bot: %w", err)
		}
		if !resolved.Enabled {
			return errors.New("关联的 Telegram Bot 已停用 (managed telegram bot is disabled)")
		}
		botToken = strings.TrimSpace(resolved.BotToken)
		if strings.TrimSpace(resolved.APIBaseURL) != "" {
			apiBase = strings.TrimRight(strings.TrimSpace(resolved.APIBaseURL), "/")
		}
		proxyURL = strings.TrimSpace(resolved.ProxyURL)
	}

	if botToken == "" {
		return errors.New("telegram bot_token is not configured")
	}
	if apiBase == "" {
		apiBase = "https://api.telegram.org"
	}
	if err := s.validateOutboundURL(apiBase); err != nil {
		return err
	}

	redactMap := map[string]string{"bot_token": botToken}
	if proxyURL != "" {
		redactMap["proxy_url"] = proxyURL
	}
	redactErr := func(err error) error {
		if err == nil {
			return nil
		}
		return errors.New(redactTelegramString(err.Error(), redactMap))
	}

	client := s.httpClient
	if proxyURL != "" && !s.customHTTPClient {
		proxiedClient, err := newOutboundHTTPClient(s.requestTimeout, s.allowPrivateTargets, proxyURL)
		if err != nil {
			return redactErr(err)
		}
		client = proxiedClient
	}

	parseMode := strings.ToLower(strings.TrimSpace(stringConfigValue(cfg, "parse_mode")))
	if parseMode == "" {
		parseMode = "html"
	}
	threadID, hasThreadID, _ := parsePositiveOptionalInt64(cfg, "message_thread_id")
	disableNotification := boolConfigValue(cfg, "disable_notification", false) ||
		(boolConfigValue(cfg, "mute_low_severity", false) && strings.EqualFold(strings.TrimSpace(event.Severity), "info"))
	disableWebPagePreview := boolConfigValue(cfg, "disable_web_page_preview", true)

	payload := map[string]any{
		"chat_id": chatID,
	}
	if hasThreadID && threadID > 0 {
		payload["message_thread_id"] = threadID
	}
	if disableNotification {
		payload["disable_notification"] = true
	}
	if disableWebPagePreview {
		payload["disable_web_page_preview"] = true
	}
	if botID != "" && boolConfigValue(cfg, "inline_actions", false) && resolver != nil {
		if keyboard := resolver.BuildAlertInlineKeyboard(ctx, botID, chatID, event); len(keyboard) > 0 {
			payload["reply_markup"] = map[string]any{
				"inline_keyboard": keyboard,
			}
		}
	}

	endpoint := fmt.Sprintf("%s/bot%s/sendMessage", apiBase, url.PathEscape(botToken))
	sendPayload := func(p map[string]any) (int, string, error) {
		body, err := json.Marshal(p)
		if err != nil {
			return 0, "", err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
		if err != nil {
			return 0, "", err
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			return 0, "", err
		}
		defer func() { _ = resp.Body.Close() }()
		_, err = readTelegramResponse(resp, botID == "" && apiBase != DefaultTelegramAPIBase)
		if err == nil {
			return resp.StatusCode, "", nil
		}
		var apiErr *telegramAPIError
		if errors.As(err, &apiErr) {
			msg := truncateRunes(redactTelegramString(apiErr.Description, redactMap), 512)
			return apiErr.ErrorCode, msg, fmt.Errorf("Telegram %d: %s", apiErr.ErrorCode, msg)
		}
		return resp.StatusCode, "", err
	}

	if parseMode == "html" {
		payload["parse_mode"] = "HTML"
		payload["text"] = s.displayClock.alert(event, true)
		statusCode, bodyMsg, err := sendPayload(payload)
		if err == nil {
			return nil
		}
		// Single-shot plain-text fallback strictly for Telegram 400 parse-entities errors.
		if statusCode == http.StatusBadRequest && strings.Contains(strings.ToLower(bodyMsg), "parse entities") {
			delete(payload, "parse_mode")
			payload["text"] = s.displayClock.alert(event, false)
			if _, _, fallbackErr := sendPayload(payload); fallbackErr != nil {
				return redactErr(fallbackErr)
			}
			return nil
		}
		return redactErr(err)
	}

	payload["text"] = s.displayClock.alert(event, false)
	if _, _, err := sendPayload(payload); err != nil {
		return redactErr(err)
	}
	return nil
}

func (s *AlertService) sendBark(ctx context.Context, cfg map[string]any, secretValues map[string]string, event AlertEvent) error {
	deviceKey := strings.TrimSpace(secretValues["device_key"])
	if deviceKey == "" {
		return errors.New("bark device_key is not configured")
	}
	serverURL := strings.TrimRight(strings.TrimSpace(stringConfigValue(cfg, "server_url")), "/")
	if serverURL == "" {
		serverURL = "https://api.day.app"
	}
	if err := s.validateOutboundURL(serverURL); err != nil {
		return err
	}
	payload := map[string]any{
		"device_key": deviceKey,
		"title":      event.Title,
		"body":       formatAlertBody(event),
	}
	if group := strings.TrimSpace(stringConfigValue(cfg, "group")); group != "" {
		payload["group"] = group
	}
	if sound := strings.TrimSpace(stringConfigValue(cfg, "sound")); sound != "" {
		payload["sound"] = sound
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, serverURL+"/push", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	return s.doHTTPAlertRequest(req)
}

func (s *AlertService) sendSMTP(ctx context.Context, cfg map[string]any, secretValues map[string]string, event AlertEvent) error {
	smtpCfg, err := parseSMTPChannelConfig(cfg)
	if err != nil {
		return err
	}
	subject := fmt.Sprintf("[NRE][%s] %s", strings.ToUpper(event.Severity), sanitizeHeaderLine(event.Title))
	body := formatAlertPlainText(event)
	return s.smtpSender(ctx, smtpCfg, secretValues["password"], subject, body)
}

func (s *AlertService) doHTTPAlertRequest(req *http.Request) error {
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() {
		_ = resp.Body.Close()
	}()
	snippet, _ := io.ReadAll(io.LimitReader(resp.Body, alertMaxResponseBodyRead))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(snippet))
		if msg != "" {
			return fmt.Errorf("HTTP %d: %s", resp.StatusCode, msg)
		}
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return nil
}

func defaultAlertSMTPSender(ctx context.Context, cfg smtpChannelConfig, password string, subject string, body string) error {
	addr := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	dialer := &net.Dialer{Timeout: alertRequestTimeout}
	var conn net.Conn
	var err error
	if cfg.UseTLS {
		tlsDialer := &tls.Dialer{
			NetDialer: dialer,
			Config:    &tls.Config{ServerName: cfg.Host, MinVersion: tls.VersionTLS12},
		}
		conn, err = tlsDialer.DialContext(ctx, "tcp", addr)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return err
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	client, err := smtp.NewClient(conn, cfg.Host)
	if err != nil {
		_ = conn.Close()
		return err
	}
	defer func() {
		_ = client.Close()
	}()

	if !cfg.UseTLS && cfg.StartTLS {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(&tls.Config{ServerName: cfg.Host, MinVersion: tls.VersionTLS12}); err != nil {
				return err
			}
		}
	}
	if cfg.Username != "" || password != "" {
		if err := client.Auth(smtp.PlainAuth("", cfg.Username, password, cfg.Host)); err != nil {
			return err
		}
	}
	envelopeFrom := strings.TrimSpace(cfg.EnvelopeFrom)
	if envelopeFrom == "" {
		if parsed, parseErr := mail.ParseAddress(cfg.From); parseErr == nil {
			envelopeFrom = parsed.Address
		} else {
			envelopeFrom = cfg.From
		}
	}
	if err := client.Mail(envelopeFrom); err != nil {
		return err
	}
	for _, recipient := range cfg.To {
		if err := client.Rcpt(recipient); err != nil {
			return err
		}
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	msg := buildSMTPMessage(cfg.From, cfg.To, subject, body)
	if _, err := writer.Write([]byte(msg)); err != nil {
		_ = writer.Close()
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}
	return client.Quit()
}

func buildSMTPMessage(from string, to []string, subject string, body string) string {
	encodedSubject := mime.QEncoding.Encode("utf-8", sanitizeHeaderLine(subject))
	var b strings.Builder
	b.WriteString("From: " + sanitizeHeaderLine(from) + "\r\n")
	b.WriteString("To: " + sanitizeHeaderLine(strings.Join(to, ", ")) + "\r\n")
	b.WriteString("Subject: " + encodedSubject + "\r\n")
	b.WriteString("Date: " + time.Now().UTC().Format(time.RFC1123Z) + "\r\n")
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/plain; charset=UTF-8\r\n")
	b.WriteString("\r\n")
	b.WriteString(body)
	b.WriteString("\r\n")
	return b.String()
}

func parseSMTPChannelConfig(raw map[string]any) (smtpChannelConfig, error) {
	host := strings.TrimSpace(stringConfigValue(raw, "host"))
	if host == "" || strings.ContainsAny(host, "\r\n ") {
		return smtpChannelConfig{}, fmt.Errorf("%w: smtp config.host is required", ErrInvalidArgument)
	}
	port := intConfigValue(raw, "port", 587)
	if port < 1 || port > 65535 {
		return smtpChannelConfig{}, fmt.Errorf("%w: smtp config.port must be between 1 and 65535", ErrInvalidArgument)
	}
	from := strings.TrimSpace(stringConfigValue(raw, "from"))
	if from == "" || strings.ContainsAny(from, "\r\n") {
		return smtpChannelConfig{}, fmt.Errorf("%w: smtp config.from is required", ErrInvalidArgument)
	}
	parsedFrom, err := mail.ParseAddress(from)
	if err != nil {
		return smtpChannelConfig{}, fmt.Errorf("%w: smtp config.from is invalid", ErrInvalidArgument)
	}
	to := stringSliceConfigValue(raw, "to")
	if len(to) == 0 {
		return smtpChannelConfig{}, fmt.Errorf("%w: smtp config.to requires at least one recipient", ErrInvalidArgument)
	}
	cleanTo := make([]string, 0, len(to))
	for _, recipient := range to {
		addr := strings.TrimSpace(recipient)
		if addr == "" {
			continue
		}
		if strings.ContainsAny(addr, "\r\n") {
			return smtpChannelConfig{}, fmt.Errorf("%w: smtp recipient is invalid", ErrInvalidArgument)
		}
		parsed, err := mail.ParseAddress(addr)
		if err != nil {
			return smtpChannelConfig{}, fmt.Errorf("%w: smtp recipient %q is invalid", ErrInvalidArgument, addr)
		}
		cleanTo = append(cleanTo, parsed.Address)
	}
	if len(cleanTo) == 0 {
		return smtpChannelConfig{}, fmt.Errorf("%w: smtp config.to requires at least one recipient", ErrInvalidArgument)
	}
	username := strings.TrimSpace(stringConfigValue(raw, "username"))
	useTLS := boolConfigValue(raw, "use_tls", port == 465)
	startTLS := boolConfigValue(raw, "starttls", !useTLS)
	return smtpChannelConfig{
		Host:         host,
		Port:         port,
		Username:     username,
		From:         from,
		EnvelopeFrom: parsedFrom.Address,
		To:           cleanTo,
		UseTLS:       useTLS,
		StartTLS:     startTLS,
	}, nil
}

func formatAlertPlainText(event AlertEvent) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("[%s] %s\n", strings.ToUpper(event.Severity), event.Title))
	if strings.TrimSpace(event.Summary) != "" {
		b.WriteString(event.Summary)
		b.WriteString("\n")
	}
	b.WriteString(fmt.Sprintf("事件类型: %s\n", event.EventType))
	if strings.TrimSpace(event.TargetID) != "" && !nodeAlert(event.EventType) {
		b.WriteString(fmt.Sprintf("目标对象: %s\n", event.TargetID))
	}
	if !event.OccurredAt.IsZero() {
		b.WriteString(fmt.Sprintf("触发时间: %s", event.OccurredAt.UTC().Format(time.RFC3339)))
	}
	return b.String()
}

func (c telegramClock) alert(event AlertEvent, rich bool) string {
	icon := "ℹ️"
	switch strings.ToLower(strings.TrimSpace(event.Severity)) {
	case "critical":
		icon = "🔴"
	case "warning":
		icon = "🟡"
	default:
		if strings.HasSuffix(event.EventType, "recovered") {
			icon = "🟢"
		}
	}

	// Prefer event-specific fields to duplicate summaries and raw errors.
	title, summary := event.Title, event.Summary
	target := strings.TrimSpace(event.TargetID)
	detail := func(key string) string {
		value, _ := event.Details[key].(string)
		return strings.TrimSpace(value)
	}
	switch event.EventType {
	case AlertEventTest:
		if name := detail("channel_name"); name != "" {
			summary = "渠道 · " + name
			if boolConfigValue(event.Details, "draft", false) {
				summary = "草稿 · " + name
			}
		}
	case AlertEventMCPServiceChanged:
		if name := detail("service_name"); name != "" && detail("client_name") != "" {
			title = "MCP 服务变更 · #" + target + " " + name
			summary = detail("client_name") + " · " + telegramOperation(detail("tool"))
		}
	case AlertEventMCPClientRevoked, AlertEventMCPClientRotated:
		if client := detail("client_name"); client != "" {
			summary = client
			if actor := detail("actor_id"); actor != "" {
				summary += " · 操作人 " + actor
			}
		}
	case AlertEventBackendUnhealthy, AlertEventBackendRecovered:
		if idx := intConfigValue(event.Details, "backend", -1); idx >= 0 {
			summary = fmt.Sprintf("服务 #%s · 后端 #%d", target, idx+1)
			if node := detail("agent_name"); node != "" && node != detail("agent_id") {
				summary += " · " + node
			}
			if started, ok := event.Details["started_at"].(time.Time); ok && event.EventType == AlertEventBackendRecovered && event.OccurredAt.After(started) {
				summary += " · 持续 " + event.OccurredAt.Sub(started).Round(time.Second).String()
			}
		}
	case AlertEventNodeOffline, AlertEventNodeRecovered:
		if detail("agent_name") != "" {
			summary = ""
			if seen := detail("last_seen_at"); seen != "" && event.EventType == AlertEventNodeOffline {
				summary = "上次心跳 " + c.timestamp(seen)
			}
		}
	case AlertEventCertExpiring:
		if expires := detail("not_after"); expires != "" {
			summary = "到期时间 " + c.timestamp(expires)
		}
	case AlertEventCertRenewalFailed:
		summary = "请查看证书详情中的失败原因并重试。"
		if name := detail("agent_name"); name != "" && name != detail("agent_id") {
			summary = "签发节点 " + name + " · " + summary
		}
	}
	if strings.TrimSpace(title) == "" {
		title = event.EventType
	}
	render := telegramLabel
	if rich {
		render = telegramText
	}
	heading := render(title, 160)
	if rich {
		heading = "<b>" + heading + "</b>"
	}
	lines := []string{icon + " " + heading}
	if strings.TrimSpace(summary) != "" && strings.TrimSpace(summary) != strings.TrimSpace(title) {
		lines = append(lines, render(summary, 400))
	}
	var footer []string
	if retry := stringConfigValue(event.Details, "retry_of_delivery_id"); retry != "" {
		footer = append(footer, "重发 #"+render(retry, 20))
	}
	if !event.OccurredAt.IsZero() {
		footer = append(footer, c.stamp(event.OccurredAt))
	}
	if len(footer) > 0 {
		lines = append(lines, strings.Join(footer, " · "))
	}
	return strings.Join(lines, "\n")
}

func parsePositiveOptionalInt64(cfg map[string]any, key string) (int64, bool, error) {
	raw, ok := cfg[key]
	if !ok || raw == nil {
		return 0, false, nil
	}
	switch v := raw.(type) {
	case int:
		if v == 0 {
			return 0, false, nil
		}
		if v < 0 {
			return 0, false, errors.New("must be positive")
		}
		return int64(v), true, nil
	case int64:
		if v == 0 {
			return 0, false, nil
		}
		if v < 0 {
			return 0, false, errors.New("must be positive")
		}
		return v, true, nil
	case float64:
		if v == 0 {
			return 0, false, nil
		}
		if v < 0 || v != float64(int64(v)) {
			return 0, false, errors.New("must be a positive integer")
		}
		return int64(v), true, nil
	case json.Number:
		parsed, err := v.Int64()
		if err != nil {
			return 0, false, err
		}
		if parsed == 0 {
			return 0, false, nil
		}
		if parsed < 0 {
			return 0, false, errors.New("must be positive")
		}
		return parsed, true, nil
	case string:
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			return 0, false, nil
		}
		parsed, err := strconv.ParseInt(trimmed, 10, 64)
		if err != nil || parsed <= 0 {
			return 0, false, errors.New("must be a positive integer")
		}
		return parsed, true, nil
	default:
		return 0, false, errors.New("must be a positive integer")
	}
}

func formatAlertBody(event AlertEvent) string {
	detail := event.EventType
	if !event.OccurredAt.IsZero() {
		detail += " · " + event.OccurredAt.UTC().Format(time.RFC3339)
	}
	if strings.TrimSpace(event.Summary) != "" {
		return fmt.Sprintf("%s\n(%s)", event.Summary, detail)
	}
	return detail
}

func normalizeAlertEvents(events []string) ([]string, error) {
	if len(events) == 0 {
		return []string{}, nil
	}
	seen := make(map[string]struct{}, len(events))
	out := make([]string, 0, len(events))
	for _, raw := range events {
		item := strings.TrimSpace(raw)
		if item == "" {
			continue
		}
		if item == "*" {
			return []string{}, nil
		}
		if _, ok := validAlertEventTypes[item]; !ok {
			return nil, fmt.Errorf("%w: unsupported alert event type %q", ErrInvalidArgument, item)
		}
		if _, dup := seen[item]; dup {
			continue
		}
		seen[item] = struct{}{}
		out = append(out, item)
	}
	sort.Strings(out)
	return out, nil
}

func channelSubscribesEvent(row storage.AlertChannelRow, eventType string) bool {
	if eventType == AlertEventTest {
		return true
	}
	var subscribed []string
	if err := json.Unmarshal([]byte(row.EventsJSON), &subscribed); err != nil {
		return false
	}
	if len(subscribed) == 0 {
		return true
	}
	for _, item := range subscribed {
		if item == "*" || item == eventType {
			return true
		}
	}
	return false
}

func allowedSecretFieldsForChannel(channelType string) map[string]struct{} {
	switch channelType {
	case AlertChannelTypeWebhook:
		return map[string]struct{}{"secret": {}, "bearer_token": {}}
	case AlertChannelTypeTelegram:
		return map[string]struct{}{"bot_token": {}}
	case AlertChannelTypeSMTP:
		return map[string]struct{}{"password": {}}
	case AlertChannelTypeBark:
		return map[string]struct{}{"device_key": {}}
	default:
		return map[string]struct{}{}
	}
}

func alertChannelFromRow(row storage.AlertChannelRow) AlertChannel {
	var events []string
	if err := json.Unmarshal([]byte(row.EventsJSON), &events); err != nil || events == nil {
		events = []string{}
	}
	cfg := parseStoredChannelConfig(row.ConfigJSON)
	secretFields := extractConfiguredSecretFields(row.ConfigJSON)
	delete(cfg, alertConfigSecretFieldsKey)
	return AlertChannel{
		ID:              row.ID,
		Name:            row.Name,
		Type:            row.Type,
		Enabled:         row.Enabled,
		Events:          events,
		Config:          cfg,
		HasSecret:       strings.TrimSpace(row.SecretRef) != "" || len(secretFields) > 0,
		SecretFields:    secretFields,
		CooldownSeconds: row.CooldownSeconds,
		CreatedAt:       row.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:       row.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func alertChannelLastDeliveryFromRow(row storage.AlertDeliveryRow, names func(string) string) *AlertChannelLastDelivery {
	last := &AlertChannelLastDelivery{
		ID:                row.ID,
		Status:            row.Status,
		EventType:         row.EventType,
		Title:             row.Title,
		ErrorMessage:      row.ErrorMessage,
		CreatedAt:         row.CreatedAt.UTC().Format(time.RFC3339),
		OccurredAt:        alertDeliveryEventTime(row),
		RetryOfDeliveryID: row.RetryOfDeliveryID,
	}
	if nodeAlert(row.EventType) {
		last.TargetID = row.TargetID
		last.AgentName = names(row.TargetID)
		last.Title, _ = displayAlertAgent(row.Title, "", last.TargetID, last.AgentName)
	} else if strings.HasPrefix(row.EventType, "cert.") {
		last.TargetID = row.TargetID
	}
	return last
}

func alertDeliveryHasServiceID(delivery AlertDelivery, serviceID int) bool {
	if serviceID <= 0 {
		return true
	}
	for _, ref := range delivery.AffectedServices {
		if ref.ID == serviceID {
			return true
		}
	}
	return false
}

func parseAlertTimestamp(raw string) (time.Time, error) {
	trimmed := strings.TrimSpace(raw)
	if t, err := time.Parse(time.RFC3339Nano, trimmed); err == nil {
		return t, nil
	}
	return time.Parse(time.RFC3339, trimmed)
}

func alertDeliveryEventTime(row storage.AlertDeliveryRow) string {
	if row.OccurredAt == nil || row.OccurredAt.IsZero() {
		return ""
	}
	return row.OccurredAt.UTC().Format(time.RFC3339Nano)
}

func alertDeliveryFromRow(row storage.AlertDeliveryRow) AlertDelivery {
	return AlertDelivery{
		AgentID:           row.EventAgentID,
		ID:                row.ID,
		ChannelID:         row.ChannelID,
		ChannelName:       row.ChannelName,
		ChannelType:       row.ChannelType,
		RuleID:            row.RuleID,
		RuleName:          row.RuleName,
		EventType:         row.EventType,
		TargetID:          row.TargetID,
		DedupKey:          row.DedupKey,
		Severity:          row.Severity,
		Title:             row.Title,
		Summary:           row.Summary,
		Status:            row.Status,
		Attempts:          row.Attempts,
		ErrorMessage:      row.ErrorMessage,
		CreatedAt:         row.CreatedAt.UTC().Format(time.RFC3339),
		OccurredAt:        alertDeliveryEventTime(row),
		RetryOfDeliveryID: row.RetryOfDeliveryID,
	}
}

func parseStoredChannelConfig(raw string) map[string]any {
	out := map[string]any{}
	if strings.TrimSpace(raw) == "" {
		return out
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return map[string]any{}
	}
	return out
}

func extractConfiguredSecretFields(configJSON string) []string {
	cfg := parseStoredChannelConfig(configJSON)
	raw, ok := cfg[alertConfigSecretFieldsKey]
	if !ok {
		return []string{}
	}
	items, ok := raw.([]any)
	if !ok {
		return []string{}
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		if str, ok := item.(string); ok && strings.TrimSpace(str) != "" {
			out = append(out, strings.TrimSpace(str))
		}
	}
	sort.Strings(out)
	return out
}

func alertVaultOperationContext(id string) secrets.OperationContext {
	return secrets.OperationContext{
		ActorID:         "system.alerts",
		SessionID:       "service",
		CorrelationID:   "alerts:" + id,
		ResourceGroupID: authz.DefaultResourceGroup,
	}
}

func redactSecretStrings(message string, secretValues map[string]string) string {
	redacted := message
	for _, secret := range secretValues {
		val := strings.TrimSpace(secret)
		if val == "" {
			continue
		}
		redacted = strings.ReplaceAll(redacted, val, "[REDACTED]")
		escaped := url.PathEscape(val)
		if escaped != val {
			redacted = strings.ReplaceAll(redacted, escaped, "[REDACTED]")
		}
	}
	return redacted
}

func clearBytes(buf []byte) {
	for i := range buf {
		buf[i] = 0
	}
}

func randomAlertChannelID() string {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("alch_%d", time.Now().UTC().UnixNano())
	}
	return "alch_" + hex.EncodeToString(buf)
}

func sanitizeHeaderLine(raw string) string {
	return strings.NewReplacer("\r", " ", "\n", " ").Replace(strings.TrimSpace(raw))
}

func stringConfigValue(cfg map[string]any, key string) string {
	raw, ok := cfg[key]
	if !ok || raw == nil {
		return ""
	}
	if str, ok := raw.(string); ok {
		return str
	}
	return fmt.Sprint(raw)
}

func intConfigValue(cfg map[string]any, key string, fallback int) int {
	raw, ok := cfg[key]
	if !ok || raw == nil {
		return fallback
	}
	switch v := raw.(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	case json.Number:
		if parsed, err := v.Int64(); err == nil {
			return int(parsed)
		}
	case string:
		if parsed, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			return parsed
		}
	}
	return fallback
}

func boolConfigValue(cfg map[string]any, key string, fallback bool) bool {
	raw, ok := cfg[key]
	if !ok || raw == nil {
		return fallback
	}
	if b, ok := raw.(bool); ok {
		return b
	}
	return fallback
}

func stringSliceConfigValue(cfg map[string]any, key string) []string {
	raw, ok := cfg[key]
	if !ok || raw == nil {
		return nil
	}
	switch v := raw.(type) {
	case []string:
		return append([]string(nil), v...)
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if str, ok := item.(string); ok && strings.TrimSpace(str) != "" {
				out = append(out, strings.TrimSpace(str))
			}
		}
		return out
	case string:
		parts := strings.Split(v, ",")
		out := make([]string, 0, len(parts))
		for _, part := range parts {
			if trimmed := strings.TrimSpace(part); trimmed != "" {
				out = append(out, trimmed)
			}
		}
		return out
	default:
		return nil
	}
}

func stringSliceContains(items []string, target string) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}
