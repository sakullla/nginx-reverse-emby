package storage

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	pluginPolicyEventDefaultLimit          = 100
	pluginPolicyEventMaxLimit              = 500
	pluginPolicyEventMaxBatch              = 128
	pluginPolicyEventRetentionPerPlugin    = 1500
	pluginPolicyEventRetentionAge          = DefaultLogRetentionAge
	pluginPolicyEventPathMaxBytes          = 512
	pluginPolicyEventSiteMaxBytes          = 256
	pluginPolicyEventMethodMaxBytes        = 16
	pluginPolicyEventTargetMaxBytes        = 32
	pluginPolicyEventCategoryMaxBytes      = 32
	pluginPolicyEventMatchedSampleMaxBytes = 160
	pluginPolicyEventRequestIDMaxBytes     = 64
	pluginPolicyEventRuleIDsMaxBytes       = 256
	pluginPolicyEventMatchedSampleScanMax  = 4096
)

const policyEventSecretKeyPattern = `(?:[a-z0-9_.-]*(?:password|passwd|passphrase|secret|token|api[_.-]?key|private[_.-]?key|session[_.-]?id|sessid|authorization|cookie|credential)[a-z0-9_.-]*|(?:[a-z0-9_.-]*[_.-])?(?:pwd|sid)(?:[_.-][a-z0-9_.-]*)?)`

var (
	policyEventJSONSecretPattern             = regexp.MustCompile(`(?i)("(?:` + policyEventSecretKeyPattern + `)"\s*:\s*)"(?:\\.|[^"\\\r\n])*\\?"?`)
	policyEventJSONSingleQuotedSecretPattern = regexp.MustCompile(`(?i)("(?:` + policyEventSecretKeyPattern + `)"\s*:\s*)'(?:\\.|[^'\\\r\n])*\\?'?`)
	policyEventHeaderSecretPattern           = regexp.MustCompile(`(?i)((?:^|[\r\n\s;])` + policyEventSecretKeyPattern + `[ \t]*:[ \t]*)([^\r\n]+)`)
	policyEventKVDoubleQuotedSecretPattern   = regexp.MustCompile(`(?i)((?:^|[^a-z0-9_.-])` + policyEventSecretKeyPattern + `\s*=\s*)"(?:\\.|[^"\\\r\n])*\\?"?`)
	policyEventKVSingleQuotedSecretPattern   = regexp.MustCompile(`(?i)((?:^|[^a-z0-9_.-])` + policyEventSecretKeyPattern + `\s*=\s*)'(?:\\.|[^'\\\r\n])*\\?'?`)
	policyEventKVSecretPattern               = regexp.MustCompile(`(?i)((?:^|[^a-z0-9_.-])` + policyEventSecretKeyPattern + `\s*=\s*)(?:(?:bearer|basic)(?:\s+|%20|\+))?(?:\[REDACTED\]|[^&\s;"',}\]]+)`)
	policyEventAuthSchemePattern             = regexp.MustCompile(`(?i)\b(bearer|basic)(?:\s+|%20|\+)(?:\[REDACTED\]|[^\s&;"',}\]]{3,})`)
	policyEventJWTPattern                    = regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{8,}(?:\.eyJ[A-Za-z0-9_-]*(?:\.[A-Za-z0-9_-]*)?|\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]+)`)
)

var (
	ErrInvalidPluginPolicyEventCursor = errors.New("plugin policy event cursor is invalid")
	ErrInvalidPluginPolicyEventQuery  = errors.New("plugin policy event query is invalid")
)

// RecordPluginPolicyEvents validates, sanitizes, persists (idempotently per
// agent_id + event_id), and enforces bounded rolling retention on
// plugin_policy_events.
func (s *GormStore) RecordPluginPolicyEvents(ctx context.Context, authenticatedAgentID string, reports []PluginPolicyEventReport) (int, error) {
	authenticatedAgentID = strings.TrimSpace(authenticatedAgentID)
	if authenticatedAgentID == "" {
		return 0, errors.New("plugin policy event agent identity is required")
	}
	if len(reports) == 0 {
		return 0, nil
	}
	if len(reports) > pluginPolicyEventMaxBatch {
		reports = reports[:pluginPolicyEventMaxBatch]
	}

	now := time.Now().UTC().Truncate(time.Microsecond)
	rows := make([]PluginPolicyEventRow, 0, len(reports))
	plugins := make(map[string]struct{})
	for index, report := range reports {
		row, ok := normalizePluginPolicyEventReport(authenticatedAgentID, report, now, index)
		if !ok {
			continue
		}
		rows = append(rows, row)
		plugins[row.PluginID] = struct{}{}
	}
	if len(rows) == 0 {
		return 0, nil
	}

	inserted := 0
	err := s.writeTransaction(ctx, func(tx *gorm.DB) error {
		result := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&rows)
		if result.Error != nil {
			return result.Error
		}
		inserted = int(result.RowsAffected)
		cutoff := now.Add(-ResolveLogRetentionAge())
		maxRows := ResolveLogMaxRows(pluginPolicyEventRetentionPerPlugin)
		for pluginID := range plugins {
			if err := prunePluginPolicyEventsTx(tx, pluginID, maxRows, cutoff); err != nil {
				return err
			}
		}
		return nil
	})
	return inserted, err
}

// PrunePluginPolicyEvents enforces bounded per-plugin count and age retention.
func (s *GormStore) PrunePluginPolicyEvents(ctx context.Context, maxPerPlugin int, maxAge time.Duration) error {
	if maxPerPlugin <= 0 {
		maxPerPlugin = pluginPolicyEventRetentionPerPlugin
	}
	var cutoff time.Time
	if maxAge > 0 {
		cutoff = time.Now().UTC().Truncate(time.Microsecond).Add(-maxAge)
	}
	return s.writeTransaction(ctx, func(tx *gorm.DB) error {
		var pluginIDs []string
		if err := tx.Model(&PluginPolicyEventRow{}).Distinct("plugin_id").Pluck("plugin_id", &pluginIDs).Error; err != nil {
			return err
		}
		for _, pluginID := range pluginIDs {
			if err := prunePluginPolicyEventsTx(tx, pluginID, maxPerPlugin, cutoff); err != nil {
				return err
			}
		}
		return nil
	})
}

func prunePluginPolicyEventsTx(tx *gorm.DB, pluginID string, maxPerPlugin int, cutoff time.Time) error {
	if !cutoff.IsZero() {
		if err := tx.Where("plugin_id = ? AND created_at < ?", pluginID, cutoff).Delete(&PluginPolicyEventRow{}).Error; err != nil {
			return err
		}
	}
	if maxPerPlugin > 0 {
		var stale []uint64
		if err := tx.Model(&PluginPolicyEventRow{}).
			Where("plugin_id = ?", pluginID).
			Order("created_at DESC, id DESC").
			Offset(maxPerPlugin).
			Pluck("id", &stale).Error; err != nil {
			return err
		}
		if len(stale) > 0 {
			if err := tx.Where("id IN ?", stale).Delete(&PluginPolicyEventRow{}).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

// ListPluginPolicyEvents queries dedicated plugin_policy_events with indexed
// filters and keyset cursor pagination ordered newest-first.
func (s *GormStore) ListPluginPolicyEvents(ctx context.Context, query PluginPolicyEventQuery) (PluginPolicyEventPage, error) {
	query.PluginID = strings.TrimSpace(query.PluginID)
	query.AgentID = strings.TrimSpace(query.AgentID)
	query.Code = strings.TrimSpace(query.Code)
	query.Path = strings.TrimSpace(query.Path)
	query.Disposition = strings.TrimSpace(query.Disposition)
	if query.PluginID == "" {
		return PluginPolicyEventPage{}, ErrInvalidPluginPolicyEventQuery
	}
	if query.Limit <= 0 {
		query.Limit = pluginPolicyEventDefaultLimit
	}
	if query.Limit > pluginPolicyEventMaxLimit {
		query.Limit = pluginPolicyEventMaxLimit
	}

	db := s.db.WithContext(ctx).Where("plugin_id = ?", query.PluginID)
	if query.AgentID != "" {
		db = db.Where("agent_id = ?", query.AgentID)
	}
	if query.Code != "" {
		db = db.Where("code = ?", query.Code)
	}
	if query.Path != "" {
		escaped := escapePolicyEventLike(query.Path)
		// '!' rather than a backslash: MySQL reads '\' as an open literal.
		db = db.Where("path LIKE ? ESCAPE '!'", "%"+escaped+"%")
	}
	if query.Disposition != "" {
		db = db.Where("(disposition = ? OR action = ?)", query.Disposition, query.Disposition)
	}
	if query.Since != nil && !query.Since.IsZero() {
		db = db.Where("created_at >= ?", query.Since.UTC())
	}
	if query.Until != nil && !query.Until.IsZero() {
		db = db.Where("created_at <= ?", query.Until.UTC())
	}
	if query.Cursor != "" {
		cursorTime, cursorID, err := decodePluginPolicyEventCursor(query.Cursor)
		if err != nil {
			return PluginPolicyEventPage{}, err
		}
		db = db.Where("(created_at < ? OR (created_at = ? AND id < ?))", cursorTime, cursorTime, cursorID)
	}

	var rows []PluginPolicyEventRow
	if err := db.Order("created_at DESC, id DESC").Limit(query.Limit + 1).Find(&rows).Error; err != nil {
		return PluginPolicyEventPage{}, err
	}
	nextCursor := ""
	if len(rows) > query.Limit {
		rows = rows[:query.Limit]
		last := rows[len(rows)-1]
		nextCursor = encodePluginPolicyEventCursor(last.CreatedAt.UTC(), last.ID)
	}
	return PluginPolicyEventPage{Rows: rows, NextCursor: nextCursor}, nil
}

func normalizePluginPolicyEventReport(agentID string, report PluginPolicyEventReport, fallbackNow time.Time, index int) (PluginPolicyEventRow, bool) {
	pluginID := sanitizePolicyEventToken(report.PluginID, 128)
	code := sanitizePolicyEventToken(report.Code, 64)
	action := sanitizePolicyEventAction(report.Action)
	if pluginID == "" || code == "" || action == "" {
		return PluginPolicyEventRow{}, false
	}
	disposition := sanitizePolicyEventAction(report.Disposition)
	if disposition == "" {
		disposition = action
	}
	createdAt := report.CreatedAt.UTC().Truncate(time.Microsecond)
	if createdAt.IsZero() {
		createdAt = fallbackNow
	}
	path := sanitizePolicyEventPath(report.Path)
	site := sanitizePolicyEventString(report.Site, pluginPolicyEventSiteMaxBytes)
	ruleID := sanitizePolicyEventString(report.RuleID, 128)
	if ruleID == "" && report.RuleIndex > 0 {
		ruleID = strconv.FormatUint(uint64(report.RuleIndex), 10)
	}
	eventID := sanitizePolicyEventToken(report.EventID, 128)
	if eventID == "" {
		sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%s|%s|%s|%s|%s|%d|%d|%d",
			agentID, pluginID, report.InstanceID, code, action, path, report.Sequence, createdAt.UnixNano(), index)))
		eventID = hex.EncodeToString(sum[:16])
	}
	return PluginPolicyEventRow{
		EventID:             eventID,
		PluginID:            pluginID,
		InstanceID:          sanitizePolicyEventToken(report.InstanceID, 128),
		AgentID:             agentID,
		GenerationID:        sanitizePolicyEventToken(report.GenerationID, 128),
		PolicyID:            sanitizePolicyEventToken(report.PolicyID, 128),
		EntryID:             sanitizePolicyEventToken(report.EntryID, 128),
		Site:                site,
		Path:                path,
		Method:              sanitizePolicyEventMethod(report.Method),
		Target:              sanitizePolicyEventString(report.Target, pluginPolicyEventTargetMaxBytes),
		Category:            sanitizePolicyEventString(report.Category, pluginPolicyEventCategoryMaxBytes),
		Score:               report.Score,
		MatchedSample:       SanitizePolicyEventMatchedSample(report.MatchedSample),
		RequestID:           sanitizePolicyEventString(report.RequestID, pluginPolicyEventRequestIDMaxBytes),
		SourceAddress:       sanitizePolicyEventString(report.SourceAddress, 64),
		Code:                code,
		Action:              action,
		Disposition:         disposition,
		Reason:              sanitizePolicyEventString(report.Reason, 128),
		DomainSource:        sanitizePolicyEventToken(report.DomainSource, 32),
		RuleID:              ruleID,
		RuleIDs:             sanitizePolicyEventString(report.RuleIDs, pluginPolicyEventRuleIDsMaxBytes),
		RuleIndex:           report.RuleIndex,
		Digest:              sanitizePolicyEventString(report.Digest, 128),
		DatasetIndex:        report.DatasetIndex,
		ClassificationIndex: report.ClassificationIndex,
		OutboundIndex:       report.OutboundIndex,
		CreatedAt:           createdAt,
	}, true
}

func sanitizePolicyEventAction(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "observe", "deny", "allow", "direct", "upstream":
		return strings.ToLower(strings.TrimSpace(value))
	default:
		return ""
	}
}

func sanitizePolicyEventToken(value string, maxBytes int) string {
	value = strings.TrimSpace(value)
	if value == "" || len(value) > maxBytes {
		return ""
	}
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || strings.ContainsRune("._:@+-/", r) {
			continue
		}
		return ""
	}
	return value
}

func sanitizePolicyEventPath(raw string) string {
	value := strings.TrimSpace(raw)
	if value == "" {
		return ""
	}
	if cut := strings.IndexAny(value, "?#"); cut >= 0 {
		value = value[:cut]
	}
	value = sanitizePolicyEventString(value, pluginPolicyEventPathMaxBytes)
	return value
}

func sanitizePolicyEventString(raw string, maxBytes int) string {
	value := strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, strings.TrimSpace(raw))
	return truncatePolicyEventUTF8(value, maxBytes)
}

func sanitizePolicyEventMethod(raw string) string {
	return strings.ToUpper(sanitizePolicyEventToken(raw, pluginPolicyEventMethodMaxBytes))
}

// SanitizePolicyEventMatchedSample strips control characters, redacts sensitive
// headers/tokens/credentials, and truncates to the bounded matched_sample column
// limit so credential plaintext is never persisted or projected.
func SanitizePolicyEventMatchedSample(raw string) string {
	value := strings.TrimSpace(raw)
	if value == "" {
		return ""
	}
	if len(value) > pluginPolicyEventMatchedSampleScanMax {
		value = truncatePolicyEventUTF8(value, pluginPolicyEventMatchedSampleScanMax)
	}
	value = strings.Map(func(r rune) rune {
		if r == '\r' || r == '\n' || r == '\t' {
			return r
		}
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, value)
	value = policyEventJSONSecretPattern.ReplaceAllString(value, `${1}"[REDACTED]"`)
	value = policyEventJSONSingleQuotedSecretPattern.ReplaceAllString(value, `${1}'[REDACTED]'`)
	value = redactPolicyEventHeaders(value)
	value = policyEventKVDoubleQuotedSecretPattern.ReplaceAllString(value, `${1}"[REDACTED]"`)
	value = policyEventKVSingleQuotedSecretPattern.ReplaceAllString(value, `${1}'[REDACTED]'`)
	value = policyEventKVSecretPattern.ReplaceAllString(value, `${1}[REDACTED]`)
	value = policyEventAuthSchemePattern.ReplaceAllString(value, `${1} [REDACTED]`)
	value = policyEventJWTPattern.ReplaceAllString(value, `[REDACTED]`)
	value = strings.Map(func(r rune) rune {
		if r == '\r' || r == '\n' || r == '\t' {
			return ' '
		}
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, value)
	value = strings.TrimSpace(value)
	return truncatePolicyEventUTF8(value, pluginPolicyEventMatchedSampleMaxBytes)
}

func redactPolicyEventHeaders(value string) string {
	const marker = "[REDACTED]"
	var out strings.Builder
	for len(value) > 0 {
		loc := policyEventHeaderSecretPattern.FindStringSubmatchIndex(value)
		if loc == nil {
			out.WriteString(value)
			break
		}
		out.WriteString(value[:loc[2]])
		out.WriteString(value[loc[2]:loc[3]])
		headerValue := value[loc[4]:loc[5]]
		if strings.HasPrefix(headerValue, marker) {
			out.WriteString(marker)
			value = value[loc[4]+len(marker):]
			continue
		}
		out.WriteString(marker)
		value = value[loc[1]:]
	}
	return out.String()
}

func truncatePolicyEventUTF8(value string, maxBytes int) string {
	if maxBytes <= 0 || len(value) <= maxBytes {
		return value
	}
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(value[cut]) {
		cut--
	}
	if cut == 0 {
		return ""
	}
	return value[:cut]
}

func escapePolicyEventLike(value string) string {
	replacer := strings.NewReplacer(`!`, `!!`, `%`, `!%`, `_`, `!_`)
	return replacer.Replace(value)
}

func encodePluginPolicyEventCursor(createdAt time.Time, id uint64) string {
	buf := make([]byte, 16)
	binary.BigEndian.PutUint64(buf[0:8], uint64(createdAt.UTC().UnixNano()))
	binary.BigEndian.PutUint64(buf[8:16], id)
	return base64.RawURLEncoding.EncodeToString(buf)
}

func decodePluginPolicyEventCursor(cursor string) (time.Time, uint64, error) {
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil || len(raw) != 16 {
		return time.Time{}, 0, ErrInvalidPluginPolicyEventCursor
	}
	nanos := int64(binary.BigEndian.Uint64(raw[0:8]))
	id := binary.BigEndian.Uint64(raw[8:16])
	if nanos <= 0 || id == 0 {
		return time.Time{}, 0, ErrInvalidPluginPolicyEventCursor
	}
	return time.Unix(0, nanos).UTC(), id, nil
}
