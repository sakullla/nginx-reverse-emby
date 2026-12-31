package pluginsdk

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

type datasetResolveHostFunc func(context.Context, DatasetResolveBinding, DatasetResolveRequest) (DatasetReference, error)

func (fn datasetResolveHostFunc) ResolveDataset(ctx context.Context, binding DatasetResolveBinding, request DatasetResolveRequest) (DatasetReference, error) {
	return fn(ctx, binding, request)
}

func datasetResolveTestAuthorization(instance, generation string) DatasetResolveAuthorization {
	return DatasetResolveAuthorization{Binding: DatasetResolveBinding{InstanceID: instance, Generation: generation}, DeclaredScopes: []string{string(CapabilityDatasetQuery), string(CapabilityDatasetResolve)}, GrantedScopes: []string{string(CapabilityDatasetQuery), string(CapabilityDatasetResolve)}}
}

func datasetResolveTestReference(binding DatasetResolveBinding, version string) DatasetReference {
	return DatasetReference{Handle: strings.Repeat(version, 32), InstanceID: binding.InstanceID, Generation: binding.Generation, SourceID: "regions", VersionDigest: "sha256:" + strings.Repeat(version, 64)}
}

func TestDatasetResolveRPCUsesBoundGenerationsAndPreservesExplicitOpen(t *testing.T) {
	oldAuth := datasetResolveTestAuthorization("instance", "old-generation")
	newAuth := datasetResolveTestAuthorization("instance", "new-generation")
	oldRef := datasetResolveTestReference(oldAuth.Binding, "a")
	newRef := datasetResolveTestReference(newAuth.Binding, "b")
	bindings := map[DatasetResolveBinding]DatasetReference{oldAuth.Binding: oldRef, newAuth.Binding: newRef}
	var revoked atomic.Bool
	host := datasetResolveHostFunc(func(ctx context.Context, binding DatasetResolveBinding, request DatasetResolveRequest) (DatasetReference, error) {
		if _, ok := ctx.Deadline(); !ok {
			t.Error("resolve detached from its call budget")
		}
		if revoked.Load() {
			return DatasetReference{}, &RuntimeError{Code: ErrorPermissionDenied, Message: "generation revoked"}
		}
		ref, ok := bindings[binding]
		if !ok || ref.SourceID != request.SourceID {
			return DatasetReference{}, &RuntimeError{Code: ErrorUnavailable, Message: "source is not bound in this generation"}
		}
		return ref, nil
	})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var call HostRuntimeCall
		if json.NewDecoder(r.Body).Decode(&call) != nil || call.Operation != HostRuntimeDatasetResolve {
			http.Error(w, "invalid operation", 400)
			return
		}
		authorization := oldAuth
		if r.Header.Get(HeaderPluginHostCredential) == "new" {
			authorization = newAuth
		} else if r.Header.Get(HeaderPluginHostCredential) != "old" {
			http.Error(w, "unauthorized", 403)
			return
		}
		ref, err := CallDatasetResolveHost(r.Context(), host, authorization, call.Payload)
		if err != nil {
			var failure *RuntimeError
			if !errors.As(err, &failure) {
				failure = &RuntimeError{Code: ErrorInternal, Message: "resolve failed"}
			}
			_ = json.NewEncoder(w).Encode(HostRuntimeResponse{Error: failure})
			return
		}
		payload, _ := json.Marshal(ref)
		_ = json.NewEncoder(w).Encode(HostRuntimeResponse{Payload: payload})
	}))
	defer server.Close()
	newClient := func(credential string) *HostRuntimeClient {
		transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "tcp", server.Listener.Addr().String())
		}}
		t.Cleanup(transport.CloseIdleConnections)
		return &HostRuntimeClient{client: &http.Client{Transport: transport}, credential: credential}
	}
	oldClient, newClientValue := newClient("old"), newClient("new")
	request := DatasetResolveRequest{SourceID: "regions"}
	for i := 0; i < 2; i++ {
		old, err := oldClient.ResolveDataset(t.Context(), request)
		if err != nil || old != oldRef {
			t.Fatalf("old generation resolve: %+v %v", old, err)
		}
		fresh, err := newClientValue.ResolveDataset(t.Context(), request)
		if err != nil || fresh != newRef {
			t.Fatalf("new generation resolve: %+v %v", fresh, err)
		}
	}
	if ValidateDatasetResolvedReference(request, oldRef, newAuth.Binding) == nil {
		t.Fatal("old reference became valid in the new generation")
	}
	if _, err := oldClient.ResolveDataset(t.Context(), DatasetResolveRequest{SourceID: "unbound"}); err == nil {
		t.Fatal("missing source silently selected latest")
	}
	revoked.Store(true)
	if _, err := oldClient.ResolveDataset(t.Context(), request); err == nil {
		t.Fatal("revoked generation resolved a source")
	}
	if (DatasetOpenRequest{SourceID: "regions"}).Validate() == nil {
		t.Fatal("existing exact-digest open became implicit resolve")
	}
	if err := (DatasetOpenRequest{SourceID: "regions", VersionDigest: oldRef.VersionDigest}).Validate(); err != nil {
		t.Fatal("existing explicit open rejected", err)
	}
}
