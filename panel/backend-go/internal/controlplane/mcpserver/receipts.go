package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// RecordCommit is called inside the service transaction. A racing grant
// change, key rotation or unavailable audit log aborts the entire mutation.
func RecordCommit(tx *gorm.DB, c Client, call Call, id int, version, operation string) error {
	var settings settingRow
	var row clientRow
	locked := tx.Clauses(clause.Locking{Strength: "SHARE"})
	if err := locked.First(&settings, 1).Error; err != nil {
		return ErrUnavailable
	}
	if !settings.Enabled {
		return ErrForbidden
	}
	err := tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("id = ? AND digest = ? AND revoked_at IS NULL", c.ID, call.credentialHash).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrForbidden
	}
	if err != nil {
		return ErrUnavailable
	}
	live, err := row.client()
	if err != nil {
		return ErrUnavailable
	}
	if live.IssuerID != c.IssuerID || !reflect.DeepEqual(live.Grant, c.Grant) || live.ExpiresAt != nil && !live.ExpiresAt.After(time.Now()) {
		return ErrForbidden
	}
	event := toolEvent(c, call)
	if call.ServiceID == id {
		event.Before = committedBefore(call.Version, version)
	}
	event.ServiceID, event.After, event.OperationID, event.Status = id, version, operation, "committed"
	return audit(tx, event)
}

// Only a committed mutation has a verified precondition. Build its previous
// version from the stored generation and sequence, never from arbitrary input.
// A retry or no-op can leave the sequence unchanged.
func committedBefore(supplied, stored string) string {
	gen, seq, ok := strings.Cut(stored, ".")
	n, err := strconv.ParseInt(seq, 10, 64)
	if !ok || gen == "" || identifier(stored) == "" || err != nil || n < 1 || strconv.FormatInt(n, 10) != seq {
		return ""
	}
	if supplied == stored {
		return stored
	}
	if previous := gen + "." + strconv.FormatInt(n-1, 10); n > 1 && supplied == previous {
		return previous
	}
	return ""
}

func toolEvent(c Client, call Call) auditRow {
	fields := make([]string, 0)
	if IsOperationsAction(call.Action) || call.Tool == "ops_preview" {
		if call.Operation != "" {
			fields = append(fields, identifier(call.Operation))
		}
		for name, value := range map[string]string{"agent_id": call.AgentID, "channel_id": call.ChannelID, "bot_id": call.BotID} {
			if value != "" {
				// The caller may have supplied a credential instead of an ID.
				fields = append(fields, name)
			}
		}
		if call.CertificateID > 0 {
			fields = append(fields, fmt.Sprintf("certificate_id:%d", call.CertificateID))
		}
		if call.Revision > 0 {
			fields = append(fields, fmt.Sprintf("revision:%d", call.Revision))
		}
		if call.DeliveryID > 0 {
			fields = append(fields, fmt.Sprintf("delivery_id:%d", call.DeliveryID))
		}
		if call.DurationSeconds > 0 {
			fields = append(fields, fmt.Sprintf("duration_seconds:%d", call.DurationSeconds))
		}
		slices.Sort(fields)
	}
	if call.Config != nil {
		data, _ := json.Marshal(call.Config)
		var obj map[string]any
		_ = json.Unmarshal(data, &obj)
		for key := range obj {
			fields = append(fields, key)
		}
		slices.Sort(fields)
	}
	a := auditRow{ActorID: c.IssuerID, ClientID: c.ID, Tool: call.Tool, Action: call.Action, ServiceID: call.ServiceID,
		ReceiptID: call.ID, Decision: "allowed", Status: "accepted", Fields: strings.Join(fields, ",")}
	if call.sourceReceiptID != "" {
		a.SourceReceiptID = call.sourceReceiptID
		if call.OperationID != call.sourceReceiptID {
			a.OperationID = call.OperationID
		}
	}
	return a
}

func (r receiptRow) result() (Result, error) {
	var result Result
	if r.ResultJSON == "" || json.Unmarshal([]byte(r.ResultJSON), &result) != nil {
		return Result{}, ErrUnknown
	}
	return result, nil
}

func requestInputHash(call Call) (string, error) {
	input, err := json.Marshal(call)
	if err != nil {
		return "", ErrInvalid
	}
	return digest(call.Tool + "\n" + string(input)), nil
}

// Reserve before any write. Unfinished reservations are never executed
// again, including after an unclean restart. operation_get can reconcile
// against the domain's durable mutation key (the receipt ID).
func (s *Server) reserve(ctx context.Context, c Client, call Call) (*receiptRow, error) {
	hash, err := requestInputHash(call)
	if err != nil {
		return nil, err
	}
	row := receiptRow{ID: call.ID, ClientID: c.ID, RequestHash: digest(call.RequestID), InputHash: hash, Tool: call.Tool, ServiceID: call.ServiceID}
	var previous *receiptRow
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		q := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row)
		if q.Error != nil {
			return q.Error
		}
		if q.RowsAffected != 0 {
			return audit(tx, toolEvent(c, call))
		}
		var existing receiptRow
		if err := tx.Where("client_id = ? AND request_hash = ?", c.ID, row.RequestHash).Take(&existing).Error; err != nil {
			return err
		}
		if existing.InputHash != row.InputHash {
			return ErrConflict
		}
		previous = &existing
		return nil
	})
	return previous, err
}

func (s *Server) lookup(ctx context.Context, c Client, call Call) (*receiptRow, error) {
	q := s.db.WithContext(ctx).Where("client_id = ?", c.ID)
	if call.RequestID != "" {
		q = q.Where("request_hash = ?", digest(call.RequestID))
	} else {
		q = q.Where("(id = ? OR operation_id = ?)", call.OperationID, call.OperationID)
	}
	var row receiptRow
	err := q.Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrForbidden
	}
	return &row, err
}

func (s *Server) replay(ctx context.Context, c Client, call Call, row *receiptRow) *mcp.CallToolResult {
	a := toolEvent(c, call)
	a.Status = "replayed"
	a.SourceReceiptID = row.ID
	a.OperationID = row.OperationID
	a.ServiceID = row.ServiceID
	if audit(s.db.WithContext(ctx), a) != nil {
		return response(failure(row.ID, ErrUnavailable))
	}
	result, err := row.result()
	if err != nil {
		result = failure(row.ID, ErrUnknown)
	}
	result.Replayed = true
	return response(result)
}

// Only the status envelope is durable. A replay must never disclose old
// projections of related objects that have since left the grant.
func receiptResult(result Result) string {
	result.Data = nil
	if result.Code == "" {
		result.Summary = "Recorded operation. Check the target's current state before taking further action."
		result.NextStep = ""
	}
	b, _ := json.Marshal(result)
	return string(b)
}

func (s *Server) finish(ctx context.Context, c Client, call Call, result Result, write bool, lookup *receiptRow) error {
	a := toolEvent(c, call)
	a.Status = result.Status
	if result.Code != "" {
		a.Status = result.Code
	}
	if result.Code == "permission_denied" {
		a.Decision = "denied"
	}
	if result.ServiceID > 0 {
		a.ServiceID = result.ServiceID
	}
	a.After = result.Version
	// Successful service writes return the committed version. Derive the
	// previous version just as for the in-transaction audit event.
	if write && result.Code == "" && call.ServiceID > 0 && result.ServiceID == call.ServiceID {
		a.Before = committedBefore(call.Version, result.Version)
	}
	if result.OperationID != "" {
		a.OperationID = result.OperationID
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Audit progress separately. Only fill in an unknown receipt, never
		// replace the original response or race a completing write.
		if lookup != nil && result.Code == "" {
			prior, err := lookup.result()
			if err != nil || prior.Code == ErrUnknown.Error() {
				updates := map[string]any{"result_json": receiptResult(result)}
				if lookup.OperationID == "" && result.OperationID != "" {
					updates["operation_id"] = result.OperationID
				}
				if lookup.ServiceID == 0 && result.ServiceID > 0 {
					updates["service_id"] = result.ServiceID
				}
				if err := tx.Model(&receiptRow{}).Where("id = ? AND client_id = ? AND result_json = ?", lookup.ID, c.ID, lookup.ResultJSON).Updates(updates).Error; err != nil {
					return err
				}
			}
		}
		if write {
			q := tx.Model(&receiptRow{}).Where("id = ? AND client_id = ?", result.ReceiptID, c.ID)
			updates := map[string]any{"result_json": receiptResult(result)}
			if result.OperationID != "" {
				updates["operation_id"] = result.OperationID
			}
			if a.ServiceID > 0 {
				updates["service_id"] = a.ServiceID
			}
			q = q.Updates(updates)
			if q.Error != nil {
				return q.Error
			}
			if q.RowsAffected != 1 {
				return ErrUnknown
			}
		}
		return audit(tx, a)
	})
}
