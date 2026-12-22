package service

import (
	"context"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

// InputForUpdate supplies the complete server-side configuration for a partial
// update. It must never be serialized or reconstructed from a redacted view.
func (s *ServiceService) InputForUpdate(ctx context.Context, id int) (ServiceInput, error) {
	current, _, err := s.loadService(ctx, id)
	if err != nil {
		return ServiceInput{}, err
	}
	return serviceInputFromService(current), nil
}

// MCPReceipt recovers the transaction result if the transport disconnected
// after commit and before it could persist its final envelope.
func (s *ServiceService) MCPReceipt(ctx context.Context, clientID, receiptID string) (storage.ServiceChangeReceipt, bool, error) {
	db, ok := s.store.(*storage.GormStore)
	if !ok {
		return storage.ServiceChangeReceipt{}, false, ErrServiceHistoryUnavailable
	}
	return db.ServiceChangeReceipt(ctx, serviceDigest([]string{"mcp:" + clientID, receiptID}))
}
