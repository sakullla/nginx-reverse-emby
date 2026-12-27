// Package mcpserver provides the capability-limited MCP transport for NRE.
// Authentication for the panel's administration routes remains with the host.
package mcpserver

import (
	"context"
	"errors"
	"slices"
	"time"
)

const (
	Read              = "read"
	Logs              = "logs"
	Diagnose          = "diagnose"
	Preview           = "preview"
	Create            = "create"
	Update            = "update"
	Enable            = "enable"
	Disable           = "disable"
	Delete            = "delete"
	Retry             = "retry"
	Cutover           = "cutover"
	Restore           = "restore"
	NodeRetry         = "node_retry"
	CertificateCreate = "certificate_create"
	CertificateUpdate = "certificate_update"
	CertificateRenew  = "certificate_renew"
	AlertSend         = "alert_send"
	AlertMute         = "alert_mute"
	TelegramSync      = "telegram_sync"
)

var (
	ErrInvalid        = errors.New("invalid_arguments")
	ErrForbidden      = errors.New("permission_denied")
	ErrConflict       = errors.New("conflict")
	ErrLimited        = errors.New("rate_limited")
	ErrUnavailable    = errors.New("unavailable")
	ErrUnknown        = errors.New("result_unknown")
	ErrDeliveryFailed = errors.New("delivery_failed")
)

// Backend is the control-plane adapter. AllowedActions reloads the issuer
// (disabled users must return ErrForbidden). Authorize checks current object
// permissions, references, derived targets and quotas, including before replay.
// Execute must further filter list rows, totals and related resources before
// returning a projection. Mutations use call.ID as their domain idempotency
// key and invoke call.Check immediately before committing.
type Backend interface {
	AllowedActions(context.Context, Client) ([]string, error)
	Authorize(context.Context, Client, Call) error
	Execute(context.Context, Client, Call) (Result, error)
}

// ResourceScopeAll follows the issuer's live access. ResourceScopeSelected
// intersects nonempty node and service filters. Neither grants any action.
const (
	ResourceScopeAll      = "all"
	ResourceScopeSelected = "selected"
)

// Grant defines upper bounds. Explicit resource scopes and network allowlists
// are mutually exclusive so a restriction can never be silently ignored.
type Grant struct {
	ResourceScope     string     `json:"resource_scope,omitempty"`
	Name              string     `json:"name"`
	Actions           []string   `json:"actions"`
	ServiceIDs        []int      `json:"service_ids"`
	ResourceGroups    []string   `json:"resource_groups"`
	AgentIDs          []string   `json:"agent_ids"`
	Domains           []string   `json:"domains"`
	Ports             []string   `json:"ports"`
	Destinations      []string   `json:"destinations"`
	RequestsPerMinute int        `json:"requests_per_minute"`
	MaxDiagnostics    int        `json:"max_diagnostics"`
	ExpiresAt         *time.Time `json:"expires_at,omitempty"`
}

type Client struct {
	Grant
	Generations      map[int]string `json:"-"`
	EffectiveActions []string       `json:"effective_actions"`
	ID               string         `json:"id"`
	IssuerID         string         `json:"issuer_id"`
	CreatedAt        time.Time      `json:"created_at"`
	LastUsedAt       *time.Time     `json:"last_used_at,omitempty"`
	RevokedAt        *time.Time     `json:"revoked_at,omitempty"`
}

func (c Client) Allows(action string) bool { return slices.Contains(c.Actions, action) }
func (c Client) AllowsAgent(id string) bool {
	return plain(id, 128) && id != "*" && ((c.dynamicTargets() && len(c.AgentIDs) == 0) || slices.Contains(c.AgentIDs, id))
}
func (c Client) AllowsGroup(id string) bool { return slices.Contains(c.ResourceGroups, id) }
func (c Client) AllowsService(id int, group string) bool {
	return id > 0 && (c.dynamicTargets() || len(c.ServiceIDs) > 0 || len(c.ResourceGroups) > 0) &&
		(len(c.ServiceIDs) == 0 || slices.Contains(c.ServiceIDs, id)) &&
		(len(c.ResourceGroups) == 0 || c.AllowsGroup(group))
}

// Call contains only permitted request fields. ID is a server-generated
// receipt. OperationID and RequestID on operation_get are lookup arguments.
type Call struct {
	PlanToken       string `json:"plan_token,omitempty"`
	ReceiptAction   string `json:"-"`
	sourceReceiptID string
	credentialHash  string

	ID              string                      `json:"-"`
	Tool            string                      `json:"-"`
	Action          string                      `json:"-"`
	Check           func(context.Context) error `json:"-"`
	AfterFinish     func(func())                `json:"-"`
	ServiceID       int                         `json:"service_id,omitempty"`
	BotID           string                      `json:"bot_id,omitempty"`
	Operation       string                      `json:"operation,omitempty"`
	AgentID         string                      `json:"agent_id,omitempty"`
	Revision        int64                       `json:"revision,omitempty"`
	Domain          string                      `json:"domain,omitempty"`
	IssuerMode      string                      `json:"issuer_mode,omitempty"`
	CertificateID   int                         `json:"certificate_id,omitempty"`
	ChannelID       string                      `json:"channel_id,omitempty"`
	DeliveryID      uint64                      `json:"delivery_id,omitempty"`
	DurationSeconds int                         `json:"duration_seconds,omitempty"`
	Confirm         bool                        `json:"confirm,omitempty"`
	ChannelType     string                      `json:"channel_type,omitempty"`
	Mode            string                      `json:"mode,omitempty"`
	Version         string                      `json:"version,omitempty"`
	RequestID       string                      `json:"request_id,omitempty"`
	OperationID     string                      `json:"operation_id,omitempty"`
	TaskID          string                      `json:"task_id,omitempty"`
	HistoryID       string                      `json:"history_id,omitempty"`
	Query           string                      `json:"query,omitempty"`
	Tag             string                      `json:"tag,omitempty"`
	Kind            string                      `json:"kind,omitempty"`
	Status          string                      `json:"status,omitempty"`
	EventType       string                      `json:"event_type,omitempty"`
	Page            int                         `json:"page,omitempty"`
	PageSize        int                         `json:"page_size,omitempty"`
	From            *time.Time                  `json:"from,omitempty"`
	To              *time.Time                  `json:"to,omitempty"`
	Config          *ServiceConfig              `json:"config,omitempty"`
}

// Unspecified fields in updates keep existing values. No opaque options,
// secrets, arbitrary headers or raw HTTP requests enter this contract.
type ServiceConfig struct {
	Kind           string    `json:"kind,omitempty"`
	Name           *string   `json:"name,omitempty"`
	Tags           *[]string `json:"tags,omitempty"`
	EntryAgentID   string    `json:"entry_agent_id,omitempty"`
	ServiceAgentID string    `json:"service_agent_id,omitempty"`
	FrontendURL    string    `json:"frontend_url,omitempty"`
	Protocol       string    `json:"protocol,omitempty"`
	ListenPort     int       `json:"listen_port,omitempty"`
	ListenPortEnd  int       `json:"listen_port_end,omitempty"`
	Backends       []Target  `json:"backends,omitempty"`
	Strategy       string    `json:"strategy,omitempty"`
	PathMode       string    `json:"path_mode,omitempty"`
	CutoverMode    string    `json:"cutover_mode,omitempty"`
}

type Target struct {
	URL  string `json:"url,omitempty"`
	Host string `json:"host,omitempty"`
	Port int    `json:"port,omitempty"`
}

// Result is a safe projection, never a serialized service or raw log line.
// OperationID identifies the underlying revision and ReceiptID the tool call.
type Result struct {
	ReceiptID   string         `json:"receipt_id,omitempty"`
	OperationID string         `json:"operation_id,omitempty"`
	TaskID      string         `json:"task_id,omitempty"`
	ServiceID   int            `json:"service_id,omitempty"`
	Version     string         `json:"version,omitempty"`
	Status      string         `json:"status"`
	Summary     string         `json:"summary"`
	NextStep    string         `json:"next_step,omitempty"`
	Code        string         `json:"code,omitempty"`
	CheckedAt   time.Time      `json:"checked_at"`
	Replayed    bool           `json:"replayed,omitempty"`
	Data        map[string]any `json:"data,omitempty"`
}
