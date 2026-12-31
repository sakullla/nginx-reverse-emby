package pluginsdk

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

type actionOperationMemoryStore struct {
	mu           sync.Mutex
	records      map[string]ActionOperationRecord
	failComplete int
}

func (store *actionOperationMemoryStore) ClaimActionOperation(_ context.Context, operationID, fingerprint, claimToken string, now, leaseExpiresAt time.Time) (ActionOperationRecord, bool, error) {
	store.mu.Lock()
	defer store.mu.Unlock()
	if store.records == nil {
		store.records = make(map[string]ActionOperationRecord)
	}
	if record, ok := store.records[operationID]; ok {
		if record.Fingerprint == fingerprint && record.State == ActionOperationPending && !record.LeaseExpiresAt.After(now) {
			record.ClaimToken, record.LeaseExpiresAt = claimToken, leaseExpiresAt
			store.records[operationID] = record
			return record, true, nil
		}
		return record, false, nil
	}
	record := ActionOperationRecord{OperationID: operationID, Fingerprint: fingerprint, State: ActionOperationPending, ClaimToken: claimToken, LeaseExpiresAt: leaseExpiresAt}
	store.records[operationID] = record
	return record, true, nil
}

func (store *actionOperationMemoryStore) CompleteActionOperation(_ context.Context, record ActionOperationRecord, claimToken string) error {
	store.mu.Lock()
	defer store.mu.Unlock()
	current, ok := store.records[record.OperationID]
	if !ok || current.State != ActionOperationPending || current.ClaimToken != claimToken {
		return errors.New("action claim owner changed")
	}
	if store.failComplete > 0 {
		store.failComplete--
		return errors.New("injected durable completion failure")
	}
	store.records[record.OperationID] = record
	return nil
}

func (store *actionOperationMemoryStore) GetActionOperation(_ context.Context, operationID string) (ActionOperationRecord, bool, error) {
	store.mu.Lock()
	defer store.mu.Unlock()
	record, ok := store.records[operationID]
	return record, ok, nil
}

type actionHandler struct {
	execute   func(context.Context, RPCActionRequest) error
	reconcile func(context.Context, RPCActionRequest) (RPCActionResponse, bool, error)
}

func (handler actionHandler) ExecuteAction(ctx context.Context, request RPCActionRequest) error {
	return handler.execute(ctx, request)
}

func (handler actionHandler) ReconcileAction(ctx context.Context, request RPCActionRequest) (RPCActionResponse, bool, error) {
	if handler.reconcile == nil {
		return RPCActionResponse{}, false, nil
	}
	return handler.reconcile(ctx, request)
}

func TestDurableActionExecutorTakesOverExpiredClaimAndReconcilesCommittedSideEffect(t *testing.T) {
	now := time.Unix(1000, 0).UTC()
	store := &actionOperationMemoryStore{failComplete: 1}
	executor := DurableActionExecutor{Store: store, Now: func() time.Time { return now }, Lease: time.Minute}
	request := RPCActionRequest{Generation: "generation-1", ActionID: "rotate", TargetKind: "secret", TargetID: "secret-1", OperationID: "operation-1"}
	query := RPCActionQueryRequest{Generation: request.Generation, OperationID: request.OperationID}
	if result, err := executor.Query(t.Context(), query); err != nil || !result.Missing {
		t.Fatalf("before claim: result=%+v error=%v", result, err)
	}
	sideEffect := false
	executeCalls := 0
	handler := actionHandler{
		execute: func(context.Context, RPCActionRequest) error { executeCalls++; sideEffect = true; return nil },
		reconcile: func(_ context.Context, request RPCActionRequest) (RPCActionResponse, bool, error) {
			if sideEffect {
				return RPCActionResponse{OperationID: request.OperationID, Accepted: true}, true, nil
			}
			return RPCActionResponse{}, false, nil
		},
	}
	if _, err := executor.Invoke(t.Context(), request, handler); err == nil || executeCalls != 1 {
		t.Fatalf("first invoke error=%v calls=%d", err, executeCalls)
	}
	if result, err := executor.Query(t.Context(), query); err != nil || !result.Pending {
		t.Fatalf("after failed commit: result=%+v error=%v", result, err)
	}
	if response, err := executor.Invoke(t.Context(), request, handler); err != nil || !response.Pending || executeCalls != 1 {
		t.Fatalf("live lease response=%+v error=%v calls=%d", response, err, executeCalls)
	}
	now = now.Add(2 * time.Minute)
	response, err := executor.Invoke(t.Context(), request, handler)
	if err != nil || !response.Accepted || executeCalls != 1 {
		t.Fatalf("takeover response=%+v error=%v calls=%d", response, err, executeCalls)
	}
	replayed, err := executor.Invoke(t.Context(), request, handler)
	if err != nil || !replayed.Accepted || replayed.OperationID != request.OperationID || executeCalls != 1 {
		t.Fatalf("replay response=%+v error=%v calls=%d", replayed, err, executeCalls)
	}
}
