package mcpserver

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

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
		return map[string]any{"enabled": enabled, "actions": actions, "endpoint": "/mcp", "tools": toolCatalogSummary()}, err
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
		var rows []clientRow
		if err := db.Where("issuer_id = ?", actor).Order("created_at desc, id").Find(&rows).Error; err != nil {
			return nil, err
		}
		items := make([]Client, 0, len(rows))
		for _, row := range rows {
			client, err := row.client()
			if err != nil {
				return nil, err
			}
			client.EffectiveActions = []string{}
			if client.RevokedAt == nil && (client.ExpiresAt == nil || client.ExpiresAt.After(time.Now())) {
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
