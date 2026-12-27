package mcpserver

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// These tables are kept separate from panel sessions and service snapshots.
// Neither the plaintext token nor tool input is persisted here.
type settingRow struct {
	ID      int `gorm:"primaryKey;autoIncrement:false"`
	Enabled bool
}

func (settingRow) TableName() string { return "mcp_settings" }

type clientRow struct {
	ID          string `gorm:"primaryKey;size:48"`
	IssuerID    string `gorm:"size:128;index"`
	Digest      string `gorm:"size:64;uniqueIndex"`
	Generations string `gorm:"type:text"`
	Scope       string `gorm:"type:text;not null"`
	CreatedAt   time.Time
	LastUsedAt  *time.Time
	RevokedAt   *time.Time
}

func (clientRow) TableName() string { return "mcp_clients" }

func (row clientRow) client() (Client, error) {
	c := Client{ID: row.ID, IssuerID: row.IssuerID, CreatedAt: row.CreatedAt, LastUsedAt: row.LastUsedAt, RevokedAt: row.RevokedAt}
	if row.Generations != "" {
		if err := json.Unmarshal([]byte(row.Generations), &c.Generations); err != nil {
			return Client{}, err
		}
	}
	err := json.Unmarshal([]byte(row.Scope), &c.Grant)
	return c, err
}

type auditRow struct {
	ID          string    `json:"id" gorm:"primaryKey;size:48"`
	CreatedAt   time.Time `json:"created_at" gorm:"index"`
	ActorID     string    `json:"actor_id" gorm:"size:128"`
	ClientID    string    `json:"client_id" gorm:"size:48;index"`
	ServiceID   int       `json:"service_id,omitempty" gorm:"index"`
	Tool        string    `json:"tool" gorm:"size:64"`
	Action      string    `json:"action" gorm:"size:32"`
	ReceiptID   string    `json:"receipt_id,omitempty" gorm:"size:48;index"`
	OperationID string    `json:"operation_id,omitempty" gorm:"size:128;index"`
	Decision    string    `json:"decision" gorm:"size:16"`
	Status      string    `json:"status" gorm:"size:64;index"`
	Fields      string    `json:"fields,omitempty" gorm:"type:text"`
	Before      string    `json:"before,omitempty" gorm:"size:128"`
	After       string    `json:"after,omitempty" gorm:"size:128"`

	// Link a progress query or replay to its original write without
	// conflating the two calls' audit identifiers.
	SourceReceiptID string `json:"source_receipt_id,omitempty" gorm:"size:48;index"`
}

func (auditRow) TableName() string { return "mcp_audit" }

type receiptRow struct {
	ID          string `gorm:"primaryKey;size:48"`
	ClientID    string `gorm:"size:48;uniqueIndex:mcp_request"`
	RequestHash string `gorm:"size:64;uniqueIndex:mcp_request"`
	InputHash   string `gorm:"size:64"`
	ServiceID   int
	Tool        string `gorm:"size:64"`
	OperationID string `gorm:"size:128;index"`
	ResultJSON  string `gorm:"type:text"`
	CreatedAt   time.Time
}

func (receiptRow) TableName() string { return "mcp_receipts" }

func digest(raw string) string {
	hash := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(hash[:])
}

func newID(prefix string) string { return prefix + rand.Text() }

func token() string {
	var b [32]byte
	_, _ = rand.Read(b[:])
	return "nre_mcp_" + base64.RawURLEncoding.EncodeToString(b[:])
}

func audit(tx *gorm.DB, a auditRow) error {
	a.ID = newID("evt_")
	return tx.Create(&a).Error
}

// LifecycleEvent reports committed MCP client lifecycle mutations (revoke/rotate)
// without exposing plaintext credentials.
type LifecycleEvent struct {
	Action     string    `json:"action"`
	ActorID    string    `json:"actor_id"`
	Client     Client    `json:"client"`
	OccurredAt time.Time `json:"occurred_at"`
}

type Server struct {
	db             *gorm.DB
	backend        Backend
	transport      http.Handler
	proxyTransport http.Handler
	mu             sync.Mutex
	limits         map[string]*usage
	// TrustedHTTPS may attest TLS termination by a configured trusted proxy.
	// A forwarded header alone is never sufficient.
	TrustedHTTPS func(*http.Request) bool
	// OnLifecycleEvent is invoked after a client revoke or rotate commits.
	// It receives only redacted metadata and never plaintext tokens.
	OnLifecycleEvent func(LifecycleEvent)
}

func New(db *gorm.DB, backend Backend) (*Server, error) {
	if db == nil || backend == nil {
		return nil, ErrUnavailable
	}
	if err := db.AutoMigrate(&settingRow{}, &clientRow{}, &receiptRow{}, &auditRow{}); err != nil {
		return nil, err
	}
	if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&settingRow{ID: 1}).Error; err != nil {
		return nil, err
	}
	s := &Server{db: db, backend: backend, limits: make(map[string]*usage)}
	s.transport = s.handler(false)
	s.proxyTransport = s.handler(true)
	return s, nil
}

func (s *Server) Enabled(ctx context.Context) (bool, error) {
	var row settingRow
	err := s.db.WithContext(ctx).First(&row, 1).Error
	return row.Enabled, err
}

func isSQLiteBusyErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "sqlite_busy") || strings.Contains(msg, "database is locked") || strings.Contains(msg, "database table is locked")
}

// writeTx retries SQLite deferred-transaction read->write upgrade conflicts
// (SQLITE_BUSY returned immediately without honoring busy_timeout).
func (s *Server) writeTx(ctx context.Context, fn func(tx *gorm.DB) error) error {
	var err error
	delay := 10 * time.Millisecond
	for attempt := 0; attempt < 6; attempt++ {
		err = s.db.WithContext(ctx).Transaction(fn)
		if err == nil || !isSQLiteBusyErr(err) || attempt == 5 {
			return err
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
		if delay < 200*time.Millisecond {
			delay *= 2
		}
	}
	return err
}

func (s *Server) SetEnabled(ctx context.Context, actor string, enabled bool) error {
	if actor == "" {
		return ErrForbidden
	}
	return s.writeTx(ctx, func(tx *gorm.DB) error {
		if err := tx.Model(&settingRow{}).Where("id = ?", 1).Update("enabled", enabled).Error; err != nil {
			return err
		}
		status := "disabled"
		if enabled {
			status = "enabled"
		}
		return audit(tx, auditRow{ActorID: actor, Action: "settings", Decision: "allowed", Status: status})
	})
}

type Issued struct {
	Client Client `json:"client"`
	Token  string `json:"token,omitempty"`
}

func (s *Server) bindGrant(ctx context.Context, actor string, g Grant) (string, error) {
	if binder, ok := s.backend.(interface {
		BindGrant(context.Context, string, Grant) (map[int]string, error)
	}); ok {
		pins, err := binder.BindGrant(ctx, actor, g)
		if err != nil {
			return "", err
		}
		data, err := json.Marshal(pins)
		return string(data), err
	}
	return "", nil
}

func (s *Server) Issue(ctx context.Context, actor string, grant Grant) (Issued, error) {
	if actor == "" {
		return Issued{}, ErrForbidden
	}
	if err := grant.normalize(time.Now()); err != nil {
		return Issued{}, err
	}
	pins, err := s.bindGrant(ctx, actor, grant)
	if err != nil {
		return Issued{}, err
	}
	scope, err := json.Marshal(grant)
	if err != nil {
		return Issued{}, err
	}
	secret := token()
	row := clientRow{Generations: pins, ID: newID("cli_"), IssuerID: actor, Digest: digest(secret), Scope: string(scope)}
	err = s.writeTx(ctx, func(tx *gorm.DB) error {
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
		return audit(tx, auditRow{ActorID: actor, ClientID: row.ID, Action: "issue", Decision: "allowed", Status: "issued", Fields: actionNames(grant)})
	})
	if err != nil {
		return Issued{}, err
	}
	client, err := row.client()
	return Issued{Client: client, Token: secret}, err
}

func (s *Server) change(ctx context.Context, actor, id, action string, next Grant) (Issued, error) {
	return s.changeClient(ctx, actor, false, id, action, next)
}

func (s *Server) changeClient(ctx context.Context, actor string, allowAnyIssuer bool, id, action string, next Grant) (Issued, error) {
	if actor == "" {
		return Issued{}, ErrForbidden
	}
	var pins string
	if action == "restrict" {
		if err := next.normalize(time.Now()); err != nil {
			return Issued{}, err
		}
		var err error
		pins, err = s.bindGrant(ctx, actor, next)
		if err != nil {
			return Issued{}, err
		}
	}
	var result Issued
	var occurredAt time.Time
	err := s.writeTx(ctx, func(tx *gorm.DB) error {
		result = Issued{}
		var row clientRow
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).Take(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) || row.RevokedAt != nil || err == nil && !allowAnyIssuer && row.IssuerID != actor {
			return ErrForbidden
		}
		if err != nil {
			return err
		}
		c, err := row.client()
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		occurredAt = now
		updates := map[string]any{}
		switch action {
		case "revoke":
			c.RevokedAt = &now
			updates["revoked_at"] = now
		case "rotate":
			if c.ExpiresAt != nil && !c.ExpiresAt.After(now) {
				return ErrForbidden
			}
			result.Token = token()
			updates["digest"] = digest(result.Token)
		case "restrict":
			if err := next.normalize(now); err != nil {
				return err
			}
			if !next.narrows(c.Grant) {
				return ErrForbidden
			}
			buf, err := json.Marshal(next)
			if err != nil {
				return err
			}
			if pins != "" {
				var nextPins map[int]string
				if json.Unmarshal([]byte(pins), &nextPins) != nil {
					return ErrUnavailable
				}
				for id, pin := range nextPins {
					if len(c.ServiceIDs) > 0 && c.Generations[id] != pin {
						return ErrForbidden
					}
				}
				updates["generations"] = pins
			}
			updates["scope"] = string(buf)
			c.Grant = next
		default:
			return ErrInvalid
		}
		q := tx.Model(&clientRow{}).Where("id = ? AND revoked_at IS NULL", id).Updates(updates)
		if q.Error != nil {
			return q.Error
		}
		if q.RowsAffected != 1 {
			return ErrConflict
		}
		result.Client = c
		return audit(tx, auditRow{ActorID: actor, ClientID: id, Action: action, Decision: "allowed", Status: "completed", Fields: actionNames(c.Grant)})
	})
	if err != nil {
		return Issued{}, err
	}
	if (action == "revoke" || action == "rotate") && s.OnLifecycleEvent != nil {
		s.OnLifecycleEvent(LifecycleEvent{
			Action:     action,
			ActorID:    actor,
			Client:     result.Client,
			OccurredAt: occurredAt,
		})
	}
	return result, nil
}

// RevokeIssuer can also be called by the panel at account-disable time.
// Re-enabling an account must not bring an old client back to life.
func (s *Server) RevokeIssuer(ctx context.Context, issuer string) error {
	return s.writeTx(ctx, func(tx *gorm.DB) error {
		rows := tx.Model(&clientRow{}).Where("issuer_id = ? AND revoked_at IS NULL", issuer).Update("revoked_at", time.Now().UTC())
		if rows.Error != nil || rows.RowsAffected == 0 {
			return rows.Error
		}
		return audit(tx, auditRow{ActorID: issuer, Action: "revoke_issuer", Decision: "allowed", Status: "revoked"})
	})
}

func (s *Server) authenticate(ctx context.Context, tokenHash string) (Client, error) {
	enabled, err := s.Enabled(ctx)
	if err != nil {
		return Client{}, ErrUnavailable
	}
	if !enabled {
		return Client{}, ErrForbidden
	}
	var row clientRow
	err = s.db.WithContext(ctx).Where("digest = ? AND revoked_at IS NULL", tokenHash).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Client{}, ErrForbidden
	}
	if err != nil {
		return Client{}, ErrUnavailable
	}
	client, err := row.client()
	if err != nil {
		return Client{}, ErrUnavailable
	}
	if client.ExpiresAt != nil && !client.ExpiresAt.After(time.Now()) {
		return Client{}, ErrForbidden
	}
	allowed, err := s.backend.AllowedActions(ctx, client)
	if errors.Is(err, ErrForbidden) {
		if err := s.RevokeIssuer(ctx, client.IssuerID); err != nil {
			return Client{}, ErrUnavailable
		}
		return Client{}, ErrForbidden
	}
	if err != nil {
		return Client{}, ErrUnavailable
	}
	client.Actions = intersection(client.Actions, allowed)
	if len(client.Actions) == 0 {
		return Client{}, ErrForbidden
	}
	return client, nil
}
