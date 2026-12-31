package pluginsdk

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

type datasetBindingHostFunc func(context.Context, DatasetBindingAuthorization, DatasetBindingRequest) (DatasetBindingResponse, error)

func (fn datasetBindingHostFunc) ManageDatasetBinding(ctx context.Context, auth DatasetBindingAuthorization, request DatasetBindingRequest) (DatasetBindingResponse, error) {
	return fn(ctx, auth, request)
}

func bindingFixture() (DatasetBindingRequest, DatasetBindingAuthorization) {
	version := datasetTestVersion()
	spec := DatasetBindingSpec{VersionDigest: version.Digest, Classifications: datasetTestQuery().Classifications}
	request := DatasetBindingRequest{Action: DatasetBindingBind, OperationID: "operation", InstanceID: "execution", SourceID: version.SourceID, Targets: ExecutionTargetSelection{Mode: ExecutionTargetsEffective}, Spec: &spec}
	auth := DatasetBindingAuthorization{CallerPluginID: "plugin", CallerInstanceID: "management", CallerGeneration: "management-generation", ResourceGroupID: "group", TargetPluginID: "plugin", TargetInstanceID: "execution", TargetResourceGroupID: "group", DeclaredScopes: []string{string(CapabilityDatasetBind)}, GrantedScopes: []string{string(CapabilityDatasetBind)}, EffectiveAgentIDs: []string{"local", "remote"}, GrantedAgentIDs: []string{"local", "remote"}, SourceIDs: []string{version.SourceID}, Version: &version, Catalog: spec.Classifications}
	return request, auth
}

func bindingCall(request DatasetBindingRequest) HostRuntimeCall {
	payload, _ := json.Marshal(request)
	return HostRuntimeCall{Operation: HostRuntimeDatasetBinding, OperationID: request.OperationID, Payload: payload}
}

func bindingAck(auth DatasetBindingAuthorization, request DatasetBindingRequest) DatasetBindingResponse {
	response := DatasetBindingResponse{OperationID: request.OperationID, InstanceID: request.InstanceID, SourceID: request.SourceID, Revision: auth.Revision + 1, Targets: []DatasetBindingTargetStatus{}}
	if request.Spec != nil {
		response.Desired = &DatasetBindingRecord{InstanceID: request.InstanceID, SourceID: request.SourceID, Revision: response.Revision, Targets: request.Targets, Spec: *request.Spec}
	}
	targets, _ := ResolveExecutionTargets(request.Targets, auth.EffectiveAgentIDs, auth.GrantedAgentIDs)
	for _, id := range targets {
		status := DatasetBindingTargetStatus{AgentID: id, State: "pending", Desired: request.Spec}
		if auth.Current != nil {
			status.Applied = &auth.Current.Spec
			status.LastGood = &auth.Current.Spec
			status.Generation = "actual-old-generation"
			status.ConfigRevision = 7
		}
		response.Targets = append(response.Targets, status)
	}
	if request.InstanceUpdate != nil {
		response.InstanceRevision = auth.InstanceRevision + 1
		if request.InstanceUpdate.PolicyDefaults != nil {
			response.PolicyRevision = auth.PolicyRevision + 1
		}
	}
	return response
}

func TestDatasetBindingClientHostRoundtripAndDurableReplay(t *testing.T) {
	request, auth := bindingFixture()
	calls := 0
	host := datasetBindingHostFunc(func(ctx context.Context, a DatasetBindingAuthorization, r DatasetBindingRequest) (DatasetBindingResponse, error) {
		calls++
		return bindingAck(a, r), nil
	})
	client := managedTestClient(t, func(httpRequest *http.Request, call HostRuntimeCall) HostRuntimeResponse {
		response, err := CallDatasetBindingHost(httpRequest.Context(), host, auth, call)
		if err != nil {
			t.Error(err)
			return HostRuntimeResponse{Error: &RuntimeError{Code: ErrorInvalidArgument, Message: "binding denied"}}
		}
		encoded, _ := json.Marshal(response)
		return HostRuntimeResponse{Payload: encoded}
	})
	response, err := client.ManageDatasetBinding(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 || len(response.Targets) != 2 || response.Targets[0].AgentID != "local" || response.Targets[0].Applied != nil || response.Targets[0].State != "pending" {
		t.Fatal("desired binding was confused with node application")
	}
	digest, err := DatasetBindingRequestDigest(request)
	if err != nil {
		t.Fatal(err)
	}
	persisted, err := json.Marshal(DatasetBindingReplay{RequestDigest: digest, Response: response, ResolvedAgentIDs: auth.EffectiveAgentIDs})
	if err != nil {
		t.Fatal(err)
	}
	var replay DatasetBindingReplay
	if err := json.Unmarshal(persisted, &replay); err != nil {
		t.Fatal(err)
	}
	auth.Current = response.Desired
	auth.Revision = response.Revision
	auth.Replay = &replay
	// After restart the source has moved. A retry still describes the original targets.
	auth.Version, auth.Catalog = nil, nil
	auth.EffectiveAgentIDs = []string{"new-node"}
	auth.GrantedAgentIDs = []string{"local", "remote", "new-node"}
	second, err := client.ManageDatasetBinding(t.Context(), request)
	if err != nil || second.OperationID != request.OperationID || second.Revision != response.Revision || calls != 1 ||
		len(second.Targets) != 2 || second.Targets[0].AgentID != "local" || second.Targets[1].AgentID != "remote" {
		t.Fatalf("restart replay = %+v, calls = %d, err = %v", second, calls, err)
	}
	revoked := auth
	revoked.GrantedScopes = nil
	if _, err := CallDatasetBindingHost(t.Context(), host, revoked, bindingCall(request)); PolicySecurityCallStatus(err) != PolicyStatusPermissionDenied {
		t.Fatalf("replay after revocation = %v", err)
	}
	changed := request
	changed.Targets = ExecutionTargetSelection{Mode: ExecutionTargetsSubset, AgentIDs: []string{"local"}}
	if _, err := CallDatasetBindingHost(t.Context(), host, auth, bindingCall(changed)); err == nil {
		t.Fatal("operation ID accepted changed binding")
	}
	auth.Replay = nil
	auth.EffectiveAgentIDs = replay.ResolvedAgentIDs
	request.Action = DatasetBindingUnbind
	request.OperationID = "unbind"
	request.Spec = nil
	request.ExpectedRevision = auth.Revision + 1
	if _, err := CallDatasetBindingHost(t.Context(), host, auth, bindingCall(request)); err == nil || calls != 1 {
		t.Fatalf("unbind with mismatched revision, calls = %d, err = %v", calls, err)
	}
	request.ExpectedRevision = auth.Revision
	removed, err := CallDatasetBindingHost(t.Context(), host, auth, bindingCall(request))
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 || removed.Desired != nil || len(removed.Targets) != 2 || removed.Targets[0].Applied == nil || removed.Targets[0].State != "pending" {
		t.Fatal("removal claimed applied before node ACK")
	}
}
