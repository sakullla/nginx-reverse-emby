package http

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	m "github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/mcpserver"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
)

type telegramMCPAdapter struct {
	server *m.Server
}

func newTelegramMCPAdapter(server *m.Server) service.TelegramMCPController {
	if server == nil {
		return nil
	}
	return &telegramMCPAdapter{server: server}
}

func (a *telegramMCPAdapter) Snapshot(ctx context.Context, actor authz.Actor) (service.TelegramMCPSnapshot, error) {
	if a == nil || a.server == nil {
		return service.TelegramMCPSnapshot{}, service.ErrTelegramForbidden
	}
	if !actor.Has(authz.PermissionSystemAdmin) {
		return service.TelegramMCPSnapshot{}, service.ErrTelegramForbidden
	}
	snap, err := a.server.AdminSnapshot(ctx, actor.ID, actor.Has(authz.PermissionAll))
	if err != nil {
		if errors.Is(err, m.ErrForbidden) {
			return service.TelegramMCPSnapshot{}, service.ErrTelegramForbidden
		}
		return service.TelegramMCPSnapshot{}, err
	}
	now := time.Now().UTC()
	clients := make([]service.TelegramMCPClientSummary, 0, len(snap.Clients))
	for _, client := range snap.Clients {
		clients = append(clients, telegramMCPClientSummaryFromMCP(client, now))
	}
	return service.TelegramMCPSnapshot{
		Enabled: snap.Enabled,
		Clients: clients,
	}, nil
}

func (a *telegramMCPAdapter) QueryAudit(ctx context.Context, actor authz.Actor, limit int) ([]service.TelegramMCPAuditEntry, error) {
	if a == nil || a.server == nil {
		return nil, service.ErrTelegramForbidden
	}
	if !actor.Has(authz.PermissionSystemAdmin) {
		return nil, service.ErrTelegramForbidden
	}
	rows, err := a.server.QueryAuditForActor(ctx, actor.ID, actor.Has(authz.PermissionAll), limit)
	if err != nil {
		if errors.Is(err, m.ErrForbidden) {
			return nil, service.ErrTelegramForbidden
		}
		return nil, err
	}
	entries := make([]service.TelegramMCPAuditEntry, 0, len(rows))
	for _, row := range rows {
		tool := strings.TrimSpace(row.Tool)
		if tool == "" {
			tool = strings.TrimSpace(row.Action)
		}
		entries = append(entries, service.TelegramMCPAuditEntry{
			ID:         row.ID,
			ClientID:   row.ClientID,
			ClientName: row.ClientName,
			Tool:       tool,
			Action:     row.Action,
			ServiceID:  row.ServiceID,
			Decision:   row.Decision,
			Reason:     row.Status,
			CreatedAt:  row.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	return entries, nil
}

func (a *telegramMCPAdapter) RevokeClient(ctx context.Context, actor authz.Actor, clientID string) (service.TelegramMCPClientSummary, error) {
	if a == nil || a.server == nil {
		return service.TelegramMCPClientSummary{}, service.ErrTelegramForbidden
	}
	if !actor.Has(authz.PermissionSystemAdmin) {
		return service.TelegramMCPClientSummary{}, service.ErrTelegramForbidden
	}
	revoked, err := a.server.RevokeClientByActor(ctx, actor.ID, actor.Has(authz.PermissionAll), strings.TrimSpace(clientID))
	if err != nil {
		switch {
		case errors.Is(err, m.ErrForbidden):
			return service.TelegramMCPClientSummary{}, service.ErrTelegramForbidden
		case errors.Is(err, m.ErrInvalid):
			return service.TelegramMCPClientSummary{}, service.ErrInvalidArgument
		default:
			return service.TelegramMCPClientSummary{}, err
		}
	}
	return telegramMCPClientSummaryFromMCP(revoked, time.Now().UTC()), nil
}

func telegramMCPClientSummaryFromMCP(client m.Client, now time.Time) service.TelegramMCPClientSummary {
	status := "active"
	switch {
	case client.RevokedAt != nil:
		status = "revoked"
	case client.ExpiresAt != nil && !client.ExpiresAt.After(now):
		status = "expired"
	}
	actions := slices.Clone(client.EffectiveActions)
	if len(actions) == 0 {
		actions = slices.Clone(client.Actions)
	}
	if actions == nil {
		actions = []string{}
	}
	groups := slices.Clone(client.ResourceGroups)
	if groups == nil {
		groups = []string{}
	}
	summary := service.TelegramMCPClientSummary{
		ID:             client.ID,
		Name:           client.Name,
		Status:         status,
		IssuerID:       client.IssuerID,
		Actions:        actions,
		ResourceGroups: groups,
	}
	if client.ExpiresAt != nil {
		summary.ExpiresAt = client.ExpiresAt.UTC().Format(time.RFC3339)
	}
	if client.LastUsedAt != nil {
		summary.LastUsedAt = client.LastUsedAt.UTC().Format(time.RFC3339)
	}
	if client.RevokedAt != nil {
		summary.RevokedAt = client.RevokedAt.UTC().Format(time.RFC3339)
	}
	return summary
}
