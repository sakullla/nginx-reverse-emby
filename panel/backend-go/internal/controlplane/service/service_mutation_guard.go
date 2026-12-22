package service

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"strings"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/revision"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

type serviceChangeKey struct{}
type serviceRestoreKey struct{}

func (s *ServiceService) bindServiceBatch(ctx context.Context, batch ServiceBatchInput) error {
	scope, key, requested := revision.MutationIdempotencyFromContext(ctx)
	db, ok := s.store.(*storage.GormStore)
	if !requested || !ok {
		return nil
	}
	fingerprint := serviceDigest([]any{"service.batch", batch, revision.MutationHTTPRequestFingerprintFromContext(ctx)})
	bound, err := db.BindServiceBatch(ctx, serviceDigest([]string{scope, key}), fingerprint)
	if err != nil {
		return err
	}
	if !bound {
		return newConflictError("idempotency key was already used with a different request")
	}
	return nil
}

func serviceBatchItemContext(ctx context.Context, id int, action string) context.Context {
	scope, key, ok := revision.MutationIdempotencyFromContext(ctx)
	if !ok {
		return withoutMutationIdempotency(ctx)
	}
	item, _ := revision.WithMutationContext(ctx, revision.MutationContextOptions{
		IdempotencyScope: scope,
		IdempotencyKey:   serviceDigest([]any{"services.batch", key, id}),
	})
	if action == ServiceBatchDelete {
		change, _ := ctx.Value(serviceChangeKey{}).(storage.ServiceChange)
		change.BatchDelete = true
		item = context.WithValue(item, serviceChangeKey{}, change)
	}
	return item
}

// WithServiceChangeSource attributes changes to a server-authenticated caller.
// Neither the actor nor the source is accepted from a service request body.
func WithServiceChangeSource(ctx context.Context, source, actor string) context.Context {
	return context.WithValue(ctx, serviceChangeKey{}, storage.ServiceChange{Source: strings.TrimSpace(source), Actor: strings.TrimSpace(actor)})
}

func serviceChange(ctx context.Context, action string, runtime bool) storage.ServiceChange {
	change, _ := ctx.Value(serviceChangeKey{}).(storage.ServiceChange)
	if change.Actor == "" {
		if actor, ok := storage.QuotaActorFromContext(ctx); ok {
			change.Actor = actor.UserID
		}
	}
	change.Action = action
	if version, ok := ctx.Value(serviceRestoreKey{}).(string); ok {
		change.Action = "service.restore"
		if version != ServiceUnpublishedVersion {
			change.RestoreVersion = version
		}
	}
	if runtime {
		change.OperationID = "op-" + rand.Text()
	} else {
		change.OperationID = "change-" + rand.Text()
	}
	return change
}

// startServiceChange keeps retry identity separate from the planned node
// revision. In particular a repeated edit of tags must work after restart
// even though no agent ever sees the edit.
func (s *ServiceService) startServiceChange(ctx context.Context, action string, id int, input any) (context.Context, *ServiceMutationResult, error) {
	db, ok := s.store.(*storage.GormStore)
	scope, key, requested := revision.MutationIdempotencyFromContext(ctx)
	if !ok || !requested {
		return ctx, nil, nil
	}
	change, _ := ctx.Value(serviceChangeKey{}).(storage.ServiceChange)
	change.KeyHash = serviceDigest([]string{scope, key})
	version, _ := ctx.Value(serviceVersionKey{}).(string)
	token, _ := ctx.Value(servicePlanKey{}).(string)
	restore, _ := ctx.Value(serviceRestoreKey{}).(string)
	if restore != "" {
		input = restore
	}
	change.Fingerprint = serviceDigest([]any{action, id, input, version, token, revision.MutationHTTPRequestFingerprintFromContext(ctx)})
	ctx = context.WithValue(ctx, serviceChangeKey{}, change)
	record, found, err := db.ServiceChangeReceipt(ctx, change.KeyHash)
	if err != nil || !found {
		return ctx, nil, err
	}
	if change.Fingerprint == "" || record.Fingerprint != change.Fingerprint {
		return ctx, nil, newConflictError("idempotency key was already used with a different request")
	}
	if change.BatchDelete && action == "service.delete" && record.ServiceID == 0 {
		// Never reconstruct an old response from a reusable numeric ID:
		// it may identify another service with different permissions.
		return ctx, &ServiceMutationResult{
			Replayed:  true,
			Operation: &ServiceOperation{ID: record.OperationID, Kind: action, Agents: []ServiceOperationAgent{}},
		}, nil
	}
	current, found, err := db.GetService(ctx, record.ServiceID)
	if err != nil {
		return ctx, nil, err
	}
	if !found {
		return ctx, nil, ErrServiceNotFound
	}
	if current.ConfigVersion != record.Version {
		row, found, err := db.ServiceHistoryVersion(ctx, current, record.Version)
		if err != nil {
			return ctx, nil, err
		}
		if !found {
			return ctx, nil, ErrServiceVersionConflict
		}
		current = storage.Service{}
		if err := json.Unmarshal([]byte(row.ConfigJSON), &current); err != nil {
			return ctx, nil, err
		}
		current.ConfigVersion = record.Version
	}
	result := &ServiceMutationResult{Service: ServiceView{Service: redactService(current), Version: record.Version}, ChangeID: record.OperationID, Replayed: true}
	if strings.HasPrefix(record.OperationID, "op-") {
		op, found, err := db.GetOperation(ctx, record.OperationID)
		if err != nil {
			return ctx, nil, err
		}
		if found {
			result.Operation = &ServiceOperation{ID: op.ID, Kind: op.Kind, Status: op.Status, NoOp: op.NoOp}
			nodes, err := db.ListOperationRevisions(ctx, op.ID)
			if err != nil {
				return ctx, nil, err
			}
			for _, node := range nodes {
				result.Operation.Agents = append(result.Operation.Agents, ServiceOperationAgent{AgentID: node.AgentID, DesiredRevision: node.Revision})
			}
		}
	}
	return ctx, result, nil
}

func (s *ServiceService) saveServiceMetadata(ctx context.Context, facts *serviceFacts, next, previous storage.Service) (ServiceMutationResult, error) {
	change := serviceChange(ctx, "service.metadata", false)
	if db, ok := s.store.(*storage.GormStore); ok {
		saved := []storage.Service{next}
		err := db.SecurityTransaction(ctx, func(tx *storage.GormStore) error {
			if _, err := tx.CheckServiceCurrent(ctx, previous); err != nil {
				return serviceConcurrentWriteError(err)
			}
			return tx.SaveServiceChanges(ctx, saved, change)
		})
		if err != nil {
			return ServiceMutationResult{}, err
		}
		next = saved[0]
	} else if err := s.saveServiceIfCurrent(ctx, next, previous); err != nil {
		return ServiceMutationResult{}, err
	}
	facts.replace(next)
	return ServiceMutationResult{Service: s.present(next, facts), ChangeID: change.OperationID}, nil
}
