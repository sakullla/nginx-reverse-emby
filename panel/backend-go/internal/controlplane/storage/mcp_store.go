package storage

import (
	"context"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/mcpserver"
)

// NewMCPServer keeps the database handle private to the storage layer.
func (s *GormStore) NewMCPServer(backend mcpserver.Backend) (*mcpserver.Server, error) {
	return mcpserver.New(s.db, backend)
}

type mcpCommitKey struct{}
type mcpCommit struct {
	client mcpserver.Client
	call   mcpserver.Call
	check  func(*GormStore, Service, Service) error
}

// WithMCPCommit binds a verified call to the service transaction. The
// callback re-reads resource bindings using that transaction's store.
func WithMCPCommit(ctx context.Context, c mcpserver.Client, call mcpserver.Call, check func(*GormStore, Service, Service) error) context.Context {
	return context.WithValue(ctx, mcpCommitKey{}, mcpCommit{c, call, check})
}

// AfterMCPCommit keeps follow-up observation writes separate from the
// already authorized and audited service transaction.
func AfterMCPCommit(ctx context.Context) context.Context {
	return context.WithValue(ctx, mcpCommitKey{}, nil)
}

func (s *GormStore) commitMCP(ctx context.Context, previous, next Service, change ServiceChange) error {
	guard, ok := ctx.Value(mcpCommitKey{}).(mcpCommit)
	if !ok || guard.check == nil || change.Source != "mcp" || change.Actor != guard.client.ID {
		return mcpserver.ErrForbidden
	}
	if err := guard.check(s, previous, next); err != nil {
		return err
	}
	return mcpserver.RecordCommit(s.db, guard.client, guard.call, next.ID, next.ConfigVersion, change.OperationID)
}
