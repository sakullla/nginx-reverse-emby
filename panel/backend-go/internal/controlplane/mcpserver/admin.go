package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

// AuditEntry is a read-only projection of an MCP audit record for control-plane
// consumers such as the Telegram /mcp workbench.
type AuditEntry struct {
	ID              string    `json:"id"`
	CreatedAt       time.Time `json:"created_at"`
	ActorID         string    `json:"actor_id"`
	ClientID        string    `json:"client_id"`
	ClientName      string    `json:"client_name,omitempty"`
	ServiceID       int       `json:"service_id,omitempty"`
	Tool            string    `json:"tool"`
	Action          string    `json:"action"`
	ReceiptID       string    `json:"receipt_id,omitempty"`
	OperationID     string    `json:"operation_id,omitempty"`
	Decision        string    `json:"decision"`
	Status          string    `json:"status"`
	Fields          string    `json:"fields,omitempty"`
	SourceReceiptID string    `json:"source_receipt_id,omitempty"`
}

// Snapshot summarizes global MCP enablement and visible clients for an actor.
type Snapshot struct {
	Enabled bool     `json:"enabled"`
	Clients []Client `json:"clients"`
}

func actionNames(grant Grant) string { return strings.Join(grant.Actions, ",") }

func intersection(a, b []string) []string {
	var out []string
	for _, x := range a {
		if slices.Contains(b, x) && !slices.Contains(out, x) {
			out = append(out, x)
		}
	}
	return out
}

func body(w http.ResponseWriter, r *http.Request, dst any) error {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	d.DisallowUnknownFields()
	if d.Decode(dst) != nil || d.Decode(new(any)) != io.EOF {
		return ErrInvalid
	}
	return nil
}

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// ServeAdmin must be mounted behind the panel's system administrator check.
// The host supplies the verified actor ID, never an ID from the request body.
func (s *Server) ServeAdmin(w http.ResponseWriter, r *http.Request, actorID string) {
	if actorID == "" {
		reply(w, 403, map[string]string{"error": "permission_denied"})
		return
	}
	out, err := s.admin(w, r, actorID)
	if err == nil {
		reply(w, 200, out)
		return
	}
	status := http.StatusServiceUnavailable
	switch {
	case errors.Is(err, ErrInvalid):
		status = 400
	case errors.Is(err, ErrForbidden):
		status = 403
	case errors.Is(err, ErrConflict):
		status = 409
	}
	code := errorCode(err)
	if status < 500 && r.Method != http.MethodGet {
		if audit(s.db.WithContext(r.Context()), auditRow{ActorID: actorID, Action: "admin", Decision: "denied", Status: code}) != nil {
			status, code = 503, "unavailable"
		}
	}
	reply(w, status, map[string]string{"error": code})
}

func (s *Server) admin(w http.ResponseWriter, r *http.Request, actor string) (any, error) {
	ctx := r.Context()
	db := s.db.WithContext(ctx)
	_, path, ok := strings.Cut(r.URL.Path, "/mcp/")
	if !ok {
		return nil, ErrInvalid
	}
	method := r.Method
	switch {
	case path == "settings" && method == http.MethodGet:
		enabled, err := s.Enabled(ctx)
		if err != nil {
			return nil, err
		}
		allowed, err := s.backend.AllowedActions(ctx, Client{IssuerID: actor})
		return map[string]any{"enabled": enabled, "actions": intersection(actions, allowed), "endpoint": "/mcp", "tools": toolCatalogSummary(), "protocol_versions": supportedVersions()}, err
	case path == "settings" && method == http.MethodPut:
		var input struct {
			Enabled *bool `json:"enabled"`
		}
		if body(w, r, &input) != nil || input.Enabled == nil {
			return nil, ErrInvalid
		}
		return input, s.SetEnabled(ctx, actor, *input.Enabled)
	case path == "clients" && method == http.MethodPost:
		var grant Grant
		if err := body(w, r, &grant); err != nil {
			return nil, err
		}
		return s.Issue(ctx, actor, grant)
	case path == "clients" && method == http.MethodGet:
		items, err := s.listClients(ctx, actor, false)
		if err != nil {
			return nil, err
		}
		return map[string]any{"items": items}, nil
	case strings.HasPrefix(path, "clients/"):
		id, suffix, extra := strings.Cut(strings.TrimPrefix(path, "clients/"), "/")
		if !strings.HasPrefix(id, "cli_") {
			return nil, ErrInvalid
		}
		if method == http.MethodPost && (suffix == "rotate" || suffix == "revoke") {
			return s.change(ctx, actor, id, suffix, Grant{})
		}
		if method == http.MethodPatch && !extra {
			var grant Grant
			if err := body(w, r, &grant); err != nil {
				return nil, err
			}
			return s.change(ctx, actor, id, "restrict", grant)
		}
	case path == "audit" && method == http.MethodGet:
		db = db.Where("actor_id = ?", actor)
		q := r.URL.Query()
		for _, key := range []string{"client_id", "status", "action", "receipt_id"} {
			if v := q.Get(key); v != "" {
				db = db.Where(key+" = ?", v)
			}
		}
		if v := q.Get("operation_id"); v != "" {
			db = db.Where("(operation_id = ? OR receipt_id = ? OR source_receipt_id = ?)", v, v, v)
		}
		if v := q.Get("service_id"); v != "" {
			id, err := strconv.Atoi(v)
			if err != nil || id <= 0 {
				return nil, ErrInvalid
			}
			db = db.Where("service_id = ?", id)
		}
		for key, condition := range map[string]string{"from": "created_at >= ?", "to": "created_at <= ?"} {
			if v := q.Get(key); v != "" {
				t, err := time.Parse(time.RFC3339, v)
				if err != nil {
					return nil, ErrInvalid
				}
				db = db.Where(condition, t)
			}
		}
		page, limit := 1, 50
		if q.Has("page") {
			page, _ = strconv.Atoi(q.Get("page"))
		}
		if q.Has("page_size") {
			limit, _ = strconv.Atoi(q.Get("page_size"))
		}
		if page < 1 || page > 1000000 || limit < 1 || limit > 100 {
			return nil, ErrInvalid
		}
		var total int64
		var rows []auditRow
		if err := db.Model(&auditRow{}).Count(&total).Error; err != nil {
			return nil, err
		}
		err := db.Order("created_at desc, id").Offset((page - 1) * limit).Limit(limit).Find(&rows).Error
		return map[string]any{"items": rows, "total": total, "page": page, "page_size": limit}, err
	}
	return nil, ErrInvalid
}

func (s *Server) listClients(ctx context.Context, actor string, allActors bool) ([]Client, error) {
	if actor == "" {
		return nil, ErrForbidden
	}
	q := s.db.WithContext(ctx)
	if !allActors {
		q = q.Where("issuer_id = ?", actor)
	}
	var rows []clientRow
	if err := q.Order("created_at desc, id").Find(&rows).Error; err != nil {
		return nil, err
	}
	items := make([]Client, 0, len(rows))
	now := time.Now()
	for _, row := range rows {
		client, err := row.client()
		if err != nil {
			return nil, err
		}
		client.EffectiveActions = []string{}
		if client.RevokedAt == nil && (client.ExpiresAt == nil || client.ExpiresAt.After(now)) {
			allowed, err := s.backend.AllowedActions(ctx, client)
			if err != nil && !errors.Is(err, ErrForbidden) {
				return nil, err
			}
			if err == nil {
				client.EffectiveActions = append(client.EffectiveActions, intersection(client.Actions, allowed)...)
			}
		}
		items = append(items, client)
	}
	return items, nil
}

// AdminSnapshot returns global MCP enablement and clients visible to actor.
// Wildcard administrators (allActors=true) see all clients; scoped
// administrators only see clients they issued.
func (s *Server) AdminSnapshot(ctx context.Context, actor string, allActors bool) (Snapshot, error) {
	if actor == "" {
		return Snapshot{}, ErrForbidden
	}
	enabled, err := s.Enabled(ctx)
	if err != nil {
		return Snapshot{}, err
	}
	clients, err := s.listClients(ctx, actor, allActors)
	if err != nil {
		return Snapshot{}, err
	}
	return Snapshot{Enabled: enabled, Clients: clients}, nil
}

// QueryAuditForActor returns recent MCP audit records visible to actor.
func (s *Server) QueryAuditForActor(ctx context.Context, actor string, allActors bool, limit int) ([]AuditEntry, error) {
	if actor == "" {
		return nil, ErrForbidden
	}
	if limit <= 0 {
		limit = 25
	}
	if limit > 100 {
		limit = 100
	}
	q := s.db.WithContext(ctx)
	if !allActors {
		q = q.Where("actor_id = ?", actor)
	}
	var rows []auditRow
	if err := q.Order("created_at desc, id").Limit(limit).Find(&rows).Error; err != nil {
		return nil, err
	}
	clientIDs := make([]string, 0, len(rows))
	seen := make(map[string]struct{}, len(rows))
	for _, row := range rows {
		if row.ClientID != "" {
			if _, ok := seen[row.ClientID]; !ok {
				seen[row.ClientID] = struct{}{}
				clientIDs = append(clientIDs, row.ClientID)
			}
		}
	}
	clientNames := make(map[string]string, len(clientIDs))
	if len(clientIDs) > 0 {
		var clients []clientRow
		if err := s.db.WithContext(ctx).Where("id IN ?", clientIDs).Find(&clients).Error; err == nil {
			for _, cr := range clients {
				if parsed, parseErr := cr.client(); parseErr == nil && parsed.Name != "" {
					clientNames[cr.ID] = parsed.Name
				}
			}
		}
	}
	out := make([]AuditEntry, 0, len(rows))
	for _, row := range rows {
		out = append(out, AuditEntry{
			ID:              row.ID,
			CreatedAt:       row.CreatedAt,
			ActorID:         row.ActorID,
			ClientID:        row.ClientID,
			ClientName:      clientNames[row.ClientID],
			ServiceID:       row.ServiceID,
			Tool:            row.Tool,
			Action:          row.Action,
			ReceiptID:       row.ReceiptID,
			OperationID:     row.OperationID,
			Decision:        row.Decision,
			Status:          row.Status,
			Fields:          row.Fields,
			SourceReceiptID: row.SourceReceiptID,
		})
	}
	return out, nil
}

// RevokeClientByActor revokes clientID on behalf of actor. Wildcard
// administrators (allActors=true) may revoke any active client; scoped
// administrators may only revoke clients they issued.
func (s *Server) RevokeClientByActor(ctx context.Context, actor string, allActors bool, clientID string) (Client, error) {
	if actor == "" {
		return Client{}, ErrForbidden
	}
	if !strings.HasPrefix(clientID, "cli_") {
		return Client{}, ErrInvalid
	}
	issued, err := s.changeClient(ctx, actor, allActors, clientID, "revoke", Grant{})
	if err != nil {
		return Client{}, err
	}
	return issued.Client, nil
}
