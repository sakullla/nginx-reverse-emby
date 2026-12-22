package storage

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
)

// ServiceHistoryRow stores only a sanitized business snapshot. No historical
// credentials, audit payloads, client notes or runtime state are replayed.
type ServiceHistoryRow struct {
	Version           string `gorm:"primaryKey;size:96"`
	ServiceID         int    `gorm:"not null;index:idx_service_history,priority:1"`
	Generation        string `gorm:"not null;size:64;index:idx_service_history,priority:2"`
	Sequence          int64  `gorm:"not null;index:idx_service_history,priority:3"`
	Action            string
	Source            string
	Actor             string
	OperationID       string `gorm:"size:128;index"`
	CreatedAt         time.Time
	ConfigJSON        string `gorm:"type:text;not null" json:"-"`
	ProtectedDigest   string `gorm:"size:64" json:"-"`
	ChangedFieldsJSON string `gorm:"type:text"`
}

func (ServiceHistoryRow) TableName() string { return "service_history" }

// ServiceChangeReceipt records only an opaque request hash and a reference to
// the version it produced. Metadata writes do not enter the node revision log.
type ServiceChangeReceipt struct {
	KeyHash     string `gorm:"primaryKey;size:64"`
	Fingerprint string `gorm:"size:64;not null"`
	ServiceID   int    `gorm:"not null;index"`
	Version     string `gorm:"size:96;not null"`
	OperationID string `gorm:"size:128"`
	CreatedAt   time.Time
}

type ServiceChange struct {
	Action, Source, Actor, OperationID string
	KeyHash, Fingerprint               string
}

var ErrServiceHistoryUnavailable = errors.New("service history unavailable")

func historyURL(raw string) string {
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	u.User = nil
	u.RawQuery, u.Fragment, u.RawFragment, u.ForceQuery = "", "", "", false
	return u.String()
}

// ServiceHistoryConfig separates restorable fields from live-only fields.
// The digest is internal and used only to reject stale references. A caller
// cannot restore or silently remove an authorization policy by rolling back.
func ServiceHistoryConfig(s Service) (Service, string) {
	// Optional fields omitted during persistence reload as nil. Their digest
	// must stay stable when the exact same configuration is read back.
	if len(s.Options.CustomHeaders) == 0 {
		s.Options.CustomHeaders = nil
	}
	if len(s.Options.ResponseHeaders) == 0 {
		s.Options.ResponseHeaders = nil
	}
	if len(s.Options.LegacyUnmapped) == 0 {
		s.Options.LegacyUnmapped = nil
	}
	protected := map[string]any{
		"basic_auth": s.Options.BasicAuth, "proxy_auth": s.Entry.ProxyEntryAuth,
		"headers": s.Options.CustomHeaders, "response_headers": s.Options.ResponseHeaders,
		"user_agent": s.Options.UserAgent, "legacy": s.Options.LegacyUnmapped,
	}
	s.State = ServiceState{}
	s.EntryToken, s.UpdatedAt, s.CreatedAt, s.ConfigVersion, s.Revision = "", "", "", "", 0
	s.Options.BasicAuth, s.Entry.ProxyEntryAuth = nil, nil
	s.Options.CustomHeaders, s.Options.ResponseHeaders, s.Options.UserAgent, s.Options.LegacyUnmapped = nil, nil, "", nil
	if ref := s.PolicyRef; ref != nil && (len(ref.Overlay) > 0 || len(ref.StageModes) > 0) {
		protected["policy"] = ref
		s.PolicyRef = &PolicyRef{ID: ref.ID, LegacyPolicyID: ref.LegacyPolicyID}
	}
	if cleaned := historyURL(s.Entry.FrontendURL); cleaned != s.Entry.FrontendURL {
		protected["frontend"] = s.Entry.FrontendURL
		s.Entry.FrontendURL = cleaned
	}
	s.Backends = slices.Clone(s.Backends)
	for i, backend := range s.Backends {
		if cleaned := historyURL(backend.URL); cleaned != backend.URL {
			protected["backend_"+strconv.Itoa(i)] = backend.URL
			s.Backends[i].URL = cleaned
		}
	}
	data, err := json.Marshal(protected)
	if err != nil {
		return s, ""
	}
	sum := sha256.Sum256(data)
	return s, hex.EncodeToString(sum[:])
}

func ServiceHistoryFields(before, after Service) []string {
	// Only top-level field names are retained, never values. Ignore changes
	// produced solely by reconciliation, probes and node revisions.
	clean := func(s Service) map[string]json.RawMessage {
		s.CreatedAt, s.UpdatedAt, s.Revision = "", "", 0
		s.State = ServiceState{ClientCheck: s.State.ClientCheck}
		if len(s.Tags) == 0 {
			s.Tags = nil
		}
		if len(s.Backends) == 0 {
			s.Backends = nil
		}
		data, _ := json.Marshal(s)
		var fields map[string]json.RawMessage
		_ = json.Unmarshal(data, &fields)
		delete(fields, "id")
		return fields
	}
	a, b := clean(before), clean(after)
	result := []string{}
	for name, value := range b {
		if string(a[name]) != string(value) {
			if name == "state" {
				result = append(result, "client_check")
			} else {
				result = append(result, name)
			}
		}
		delete(a, name)
	}
	for name := range a {
		result = append(result, name)
	}
	if cutoverPhase(before) != cutoverPhase(after) {
		result = append(result, "cutover")
	}
	if (before.State.Deletion == nil) != (after.State.Deletion == nil) {
		result = append(result, "deletion")
	}
	sort.Strings(result)
	return result
}

func cutoverPhase(s Service) string {
	// Clearing the retirement progress marker only acknowledges node
	// application. The configuration changed when the old entry was retired.
	if s.State.Cutover == nil || s.State.Cutover.Previous == nil {
		return ""
	}
	return s.State.Cutover.Mode + ":" + s.State.Cutover.Phase
}

func serviceVersionParts(version string) (string, int64, error) {
	gen, seq, found := strings.Cut(version, ".")
	n, err := strconv.ParseInt(seq, 10, 64)
	if !found || err != nil || n < 1 || gen == "" {
		return "", 0, errors.New("invalid service configuration version")
	}
	return gen, n, nil
}

func historySnapshot(s Service, change ServiceChange, fields []string) (ServiceHistoryRow, error) {
	gen, seq, err := serviceVersionParts(s.ConfigVersion)
	if err != nil {
		return ServiceHistoryRow{}, err
	}
	config, digest := ServiceHistoryConfig(s)
	if digest == "" {
		return ServiceHistoryRow{}, errors.New("cannot encode protected configuration")
	}
	data, err := json.Marshal(config)
	if err != nil {
		return ServiceHistoryRow{}, err
	}
	names, _ := json.Marshal(fields)
	return ServiceHistoryRow{
		Version: s.ConfigVersion, ServiceID: s.ID, Generation: gen, Sequence: seq,
		Action: change.Action, Source: change.Source, Actor: change.Actor, OperationID: change.OperationID,
		ConfigJSON: string(data), ProtectedDigest: digest, ChangedFieldsJSON: string(names), CreatedAt: time.Now().UTC(),
	}, nil
}

// backfillServiceHistory runs after both schema bootstrap and legacy service
// conversion. A restart after either is safe, including shared databases.
func backfillServiceHistory(db *gorm.DB) error {
	var rows []ServiceRow
	return db.Where("config_version = ?", "").FindInBatches(&rows, 100, func(batch *gorm.DB, _ int) error {
		return batch.Transaction(func(tx *gorm.DB) error {
			for _, row := range rows {
				current, err := DecodeServiceRow(row)
				if err != nil {
					return err
				}
				current.ConfigVersion = rand.Text() + ".1"
				result := tx.Model(&ServiceRow{}).Where("id = ? AND config_version = ?", current.ID, "").Update("config_version", current.ConfigVersion)
				if result.Error != nil {
					return result.Error
				}
				if result.RowsAffected == 0 {
					continue
				}
				snapshot, err := historySnapshot(current, ServiceChange{Source: "system", Action: "service.baseline"}, []string{})
				if err != nil {
					return err
				}
				if err := tx.Create(&snapshot).Error; err != nil {
					return err
				}
			}
			return nil
		})
	}).Error
}

// CheckServiceRecovery verifies that the exact previous version is readable.
// Check again inside the mutation transaction after locking the service row.
func (s *GormStore) CheckServiceRecovery(ctx context.Context, current Service) error {
	return checkServiceRecovery(s.db.WithContext(ctx), current)
}

func checkServiceRecovery(tx *gorm.DB, current Service) error {
	var row ServiceHistoryRow
	result := tx.Where("service_id = ? AND version = ?", current.ID, current.ConfigVersion).Limit(1).Find(&row)
	if result.Error != nil {
		return ErrServiceHistoryUnavailable
	}
	safe, digest := ServiceHistoryConfig(current)
	var saved Service
	if result.RowsAffected == 0 || digest == "" || digest != row.ProtectedDigest ||
		json.Unmarshal([]byte(row.ConfigJSON), &saved) != nil || saved.ID != current.ID ||
		len(ServiceHistoryFields(safe, saved)) != 0 {
		return ErrServiceHistoryUnavailable
	}
	return nil
}

func recordServiceChange(tx *gorm.DB, previous Service, next *Service, change ServiceChange) error {
	gen, seq := "", int64(0)
	if previous.ID != 0 {
		var err error
		gen, seq, err = serviceVersionParts(previous.ConfigVersion)
		if err != nil {
			return err
		}
		next.ConfigVersion = previous.ConfigVersion
		if change.Action != "" {
			if err := checkServiceRecovery(tx, previous); err != nil {
				return err
			}
		}
	} else {
		// IDs can be reused by a migration or a service recreated after deletion.
		gen = rand.Text()
	}
	if change.Action == "" {
		change.Action = "service.update"
		if previous.ID == 0 {
			change.Action = "service.baseline"
		}
	}
	if change.Source == "" {
		change.Source = "system"
	}
	fields := ServiceHistoryFields(previous, *next)
	if previous.ID == 0 || len(fields) > 0 {
		next.ConfigVersion = gen + "." + strconv.FormatInt(seq+1, 10)
		snapshot, err := historySnapshot(*next, change, fields)
		if err != nil {
			return err
		}
		if err := tx.Create(&snapshot).Error; err != nil {
			return err
		}
	}
	if change.KeyHash != "" {
		record := ServiceChangeReceipt{KeyHash: change.KeyHash, Fingerprint: change.Fingerprint, ServiceID: next.ID, Version: next.ConfigVersion, OperationID: change.OperationID}
		if err := tx.Create(&record).Error; err != nil {
			return fmt.Errorf("save service mutation receipt: %w", err)
		}
	}
	return nil
}

func deleteServiceHistory(tx *gorm.DB, id int) error {
	if err := tx.Where("service_id = ?", id).Delete(&ServiceChangeReceipt{}).Error; err != nil {
		return err
	}
	return tx.Where("service_id = ?", id).Delete(&ServiceHistoryRow{}).Error
}

func (s *GormStore) ServiceChangeReceipt(ctx context.Context, keyHash string) (ServiceChangeReceipt, bool, error) {
	var receipt ServiceChangeReceipt
	result := s.db.WithContext(ctx).Where("key_hash = ?", keyHash).Limit(1).Find(&receipt)
	return receipt, result.RowsAffected > 0, result.Error
}

func (s *GormStore) ServiceHistory(ctx context.Context, service Service) ([]ServiceHistoryRow, error) {
	gen, seq, err := serviceVersionParts(service.ConfigVersion)
	if err != nil {
		return nil, err
	}
	var rows []ServiceHistoryRow
	err = s.db.WithContext(ctx).Where("service_id = ? AND generation = ? AND sequence <= ?", service.ID, gen, seq).Order("sequence DESC").Find(&rows).Error
	return rows, err
}

func (s *GormStore) ServiceHistoryVersion(ctx context.Context, service Service, version string) (ServiceHistoryRow, bool, error) {
	gen, _, err := serviceVersionParts(service.ConfigVersion)
	if err != nil {
		return ServiceHistoryRow{}, false, err
	}
	var row ServiceHistoryRow
	result := s.db.WithContext(ctx).Where("service_id = ? AND generation = ? AND version = ?", service.ID, gen, version).Limit(1).Find(&row)
	return row, result.RowsAffected > 0, result.Error
}

// ServiceChangeProgress reads only application evidence. It deliberately omits
// error messages and artifacts from the operation and agent revision tables.
func (s *GormStore) ServiceChangeProgress(ctx context.Context, ids []string) ([]OperationRow, []AgentRevisionRow, error) {
	var ops []OperationRow
	var nodes []AgentRevisionRow
	db := s.db.WithContext(ctx)
	for batch := range slices.Chunk(ids, 200) {
		var nextOps []OperationRow
		var nextNodes []AgentRevisionRow
		if err := db.Select("id", "status").Where("id IN ?", batch).Find(&nextOps).Error; err != nil {
			return nil, nil, err
		}
		if err := db.Select("operation_id", "agent_id", "revision", "state").Where("operation_id IN ?", batch).Order("agent_id").Find(&nextNodes).Error; err != nil {
			return nil, nil, err
		}
		ops = append(ops, nextOps...)
		nodes = append(nodes, nextNodes...)
	}
	return ops, nodes, nil
}
