package pluginsdk

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func managedTestBinding() ManagedBinding {
	return ManagedBinding{InstanceID: "instance-a", Generation: "generation-1", EntryID: "entry-a"}
}

func managedTestHandle(kind, protocol string) ManagedNetworkHandle {
	return ManagedNetworkHandle{Binding: managedTestBinding(), Token: strings.Repeat("a", 32), Kind: kind, Protocol: protocol}
}

func managedTestRequest(action, kind, protocol string) ManagedNetworkRequest {
	handle := managedTestHandle(kind, protocol)
	return ManagedNetworkRequest{Action: action, Binding: handle.Binding, RequestID: "request-a", Handle: &handle, WaitMS: 1000}
}

// This goes through the actual HostRuntime HTTP JSON transport and the public
// server decoder/validator. Actual Host socket admission belongs to Host tests.
func managedTestClient(t *testing.T, call func(*http.Request, HostRuntimeCall) HostRuntimeResponse) *HostRuntimeClient {
	t.Helper()
	return &HostRuntimeClient{credential: "test-credential", client: &http.Client{Transport: hostRuntimeRoundTripFunc(func(request *http.Request) (*http.Response, error) {
		if request.Header.Get(HeaderPluginHostCredential) != "test-credential" {
			t.Error("missing transport authentication")
		}
		var wire HostRuntimeCall
		if err := json.NewDecoder(request.Body).Decode(&wire); err != nil {
			t.Fatal(err)
		}
		result := call(request, wire)
		encoded, err := json.Marshal(result)
		if err != nil {
			t.Fatal(err)
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(string(encoded)))}, nil
	})}}
}

func TestManagedNetworkListenDialAcceptAndCancel(t *testing.T) {
	for _, protocol := range []string{"tcp", "udp"} {
		request := ManagedNetworkRequest{Action: ManagedNetworkListen, Binding: managedTestBinding(), RequestID: "listen", Endpoint: &ManagedNetworkEndpoint{Host: "0.0.0.0", Port: 8388}, Protocol: protocol, MaxFlows: 64, IdleMS: 10000}
		listener := managedTestHandle("listener", protocol)
		if err := (ManagedNetworkResponse{Handle: &listener}).ValidateFor(request); err != nil {
			t.Fatal(err)
		}
		request = managedTestRequest(ManagedNetworkAccept, "listener", protocol)
		kind := "stream"
		if protocol == "udp" {
			kind = "datagram"
		}
		flow := managedTestHandle(kind, protocol)
		flow.Token = strings.Repeat("b", 32)
		source := &ManagedSourceMetadata{Peer: ManagedNetworkEndpoint{Host: "192.0.2.1", Port: 30000}, Source: ManagedNetworkEndpoint{Host: "192.0.2.1", Port: 30000}, Authority: "socket"}
		if err := (ManagedNetworkResponse{Handle: &flow, Source: source}).ValidateFor(request); err != nil {
			t.Fatal(err)
		}
		if (ManagedNetworkResponse{Handle: &flow}).ValidateFor(request) == nil {
			t.Fatal("source-free admission accepted")
		}
		source.Source.Host = "192.0.2.2"
		if source.Validate() == nil {
			t.Fatal("self-reported socket source accepted")
		}
		request = ManagedNetworkRequest{Action: ManagedNetworkDial, Binding: managedTestBinding(), RequestID: "dial", Endpoint: &ManagedNetworkEndpoint{Host: "example.com", Port: 443}, Protocol: protocol, WaitMS: 1000}
		if protocol == "udp" {
			request.IdleMS = 10000
		}
		if err := (ManagedNetworkResponse{Handle: &flow}).ValidateFor(request); err != nil {
			t.Fatal(err)
		}
		if ValidateManagedNetworkBinding(request, managedTestBinding(), nil, []string{PermissionManagedNetworkListen}) == nil {
			t.Fatal("listen grant authorized dial")
		}
	}
	request := ManagedNetworkRequest{Action: ManagedNetworkCancel, Binding: managedTestBinding(), RequestID: "cancel", TargetRequestID: "read"}
	if err := (ManagedNetworkResponse{Done: true}).ValidateFor(request); err != nil {
		t.Fatal(err)
	}
	request.TargetRequestID = request.RequestID
	if request.Validate() == nil {
		t.Fatal("self cancellation accepted")
	}
}
