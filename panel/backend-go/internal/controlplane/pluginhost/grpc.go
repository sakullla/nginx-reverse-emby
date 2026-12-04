package pluginhost

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/pkicrypto"
	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
	"github.com/sakullla/nginx-reverse-emby/plugin-sdk/go/protoschema"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"
)

const rpcCookieMetadata = "x-nre-plugin-cookie"

type GRPCDialer struct{}

type rpcTransportPolicy struct {
	mode func() pkicrypto.TransportMode
}

func (endpoint Endpoint) checkTransportPolicy() error {
	if strings.EqualFold(endpoint.Network, "tcp") && endpoint.transportMode != pkicrypto.TransportStrict &&
		endpoint.transportPolicy != nil && endpoint.transportPolicy.mode() == pkicrypto.TransportStrict {
		return errors.New("strict transport policy retired the compatibility RPC connection")
	}
	return nil
}

func (GRPCDialer) Dial(_ context.Context, endpoint Endpoint, deadline time.Duration) (RPCClient, io.Closer, error) {
	if err := endpoint.checkTransportPolicy(); err != nil {
		return nil, nil, err
	}
	if strings.TrimSpace(endpoint.Cookie) == "" {
		return nil, nil, errors.New("control-plane plugin RPC cookie is required")
	}
	network := strings.ToLower(strings.TrimSpace(endpoint.Network))
	if network != "unix" && network != "tcp" {
		return nil, nil, errors.New("control-plane plugin RPC endpoint must be unix or loopback tcp")
	}
	if network == "tcp" {
		host, _, err := net.SplitHostPort(endpoint.Address)
		if err != nil {
			return nil, nil, err
		}
		ip := net.ParseIP(host)
		if host != "localhost" && (ip == nil || !ip.IsLoopback()) {
			return nil, nil, errors.New("control-plane plugin RPC endpoint must be loopback")
		}
		if endpoint.TLSConfig == nil || endpoint.TLSConfig.InsecureSkipVerify || strings.TrimSpace(endpoint.TLSConfig.ServerName) == "" || len(endpoint.TLSConfig.Certificates) == 0 || endpoint.TLSConfig.RootCAs == nil {
			return nil, nil, errors.New("control-plane plugin loopback RPC requires mutual TLS")
		}
	}
	transport := credentials.TransportCredentials(insecure.NewCredentials())
	if endpoint.TLSConfig != nil {
		config := endpoint.TLSConfig.Clone()
		if endpoint.transportMode == pkicrypto.TransportStrict {
			transport = pkicrypto.StrictPluginClientCredentials(config)
		} else {
			verify := config.VerifyConnection
			config.VerifyConnection = func(state tls.ConnectionState) error {
				if err := endpoint.checkTransportPolicy(); err != nil {
					return err
				}
				if verify != nil {
					return verify(state)
				}
				return nil
			}
			transport = credentials.NewTLS(config)
		}
	}
	conn, err := grpc.NewClient("passthrough:///nre-control-plane-plugin", grpc.WithTransportCredentials(transport), grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
		if err := endpoint.checkTransportPolicy(); err != nil {
			return nil, err
		}
		return (&net.Dialer{}).DialContext(ctx, network, endpoint.Address)
	}))
	if err != nil {
		return nil, nil, err
	}
	client, err := newDynamicRPCClient(conn, endpoint.Cookie, deadline)
	if err != nil {
		conn.Close()
		return nil, nil, err
	}
	client.strictTransport = network == "tcp" && endpoint.transportMode == pkicrypto.TransportStrict
	if network == "tcp" && endpoint.transportPolicy != nil && !client.strictTransport {
		client.transportCheck = endpoint.checkTransportPolicy
	}
	return client, conn, nil
}

func validateEndpoint(runtimeDirectory string, endpoint Endpoint) error {
	network := strings.ToLower(strings.TrimSpace(endpoint.Network))
	if network == "unix" {
		root, err := filepath.Abs(runtimeDirectory)
		if err != nil {
			return err
		}
		address, err := filepath.Abs(endpoint.Address)
		if err != nil {
			return err
		}
		parent := filepath.Dir(address)
		if runtime.GOOS == "linux" && strings.HasPrefix(parent, "/proc/self/fd/") {
			parent, err = filepath.EvalSymlinks(parent)
			if err != nil {
				return fmt.Errorf("resolve control-plane plugin inherited endpoint directory: %w", err)
			}
			address = filepath.Join(parent, filepath.Base(address))
		}
		rel, err := filepath.Rel(root, address)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return errors.New("control-plane plugin unix endpoint escapes runtime directory")
		}
		info, err := os.Stat(filepath.Dir(address))
		if err != nil {
			return err
		}
		if !info.IsDir() || (runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0) {
			return errors.New("control-plane plugin unix endpoint directory must be private")
		}
	}
	return nil
}

type dynamicRPCClient struct {
	conn            grpc.ClientConnInterface
	cookie          string
	deadline        time.Duration
	messages        map[string]protoreflect.MessageDescriptor
	strictTransport bool
	transportCheck  func() error
	handshakeProof  atomic.Pointer[rpcTLSProof]
}

func newDynamicRPCClient(conn grpc.ClientConnInterface, cookie string, deadline time.Duration) (*dynamicRPCClient, error) {
	if deadline <= 0 {
		deadline = 5 * time.Second
	}
	names := []string{"HandshakeRequest", "HandshakeResponse", "LifecycleRequest", "LifecycleResponse", "ActionRequest", "ActionPlanResponse", "ActionQueryRequest", "ActionResponse"}
	messages := map[string]protoreflect.MessageDescriptor{}
	for _, name := range names {
		descriptor, err := protoschema.Message(protoreflect.FullName("nre.plugin.rpc.v1." + name))
		if err != nil {
			return nil, err
		}
		messages[name] = descriptor
	}
	return &dynamicRPCClient{conn: conn, cookie: cookie, deadline: deadline, messages: messages}, nil
}
func (c *dynamicRPCClient) Handshake(ctx context.Context, request pluginsdk.RPCHandshakeRequest) (pluginsdk.RPCHandshakeResponse, error) {
	input := dynamicpb.NewMessage(c.messages["HandshakeRequest"])
	setRPCString(input, "abi", request.ABI)
	setRPCString(input, "plugin_id", request.PluginID)
	setRPCString(input, "plugin_version", request.PluginVersion)
	setRPCString(input, "package_digest", request.PackageDigest)
	setRPCString(input, "artifact_digest", request.ArtifactDigest)
	setRPCStrings(input, "granted_scopes", request.GrantedScopes)
	setRPCString(input, "generation", request.Generation)
	setRPCStrings(input, "required_features", request.RequiredFeatures)
	output := dynamicpb.NewMessage(c.messages["HandshakeResponse"])
	var options []grpc.CallOption
	var authenticated peer.Peer
	if c.strictTransport {
		options = append(options, grpc.Peer(&authenticated))
	}
	if err := c.invoke(ctx, "Handshake", input, output, options...); err != nil {
		return pluginsdk.RPCHandshakeResponse{}, err
	}
	if c.strictTransport {
		proof, err := strictRPCPeerProof(authenticated)
		if err != nil {
			return pluginsdk.RPCHandshakeResponse{}, err
		}
		c.handshakeProof.Store(proof)
	}
	return pluginsdk.RPCHandshakeResponse{ABI: getRPCString(output, "abi"), Capabilities: getRPCStrings(output, "capabilities"), Features: getRPCStrings(output, "features")}, nil
}
func (c *dynamicRPCClient) Prepare(ctx context.Context, r pluginsdk.LifecycleRequest) (pluginsdk.LifecycleResponse, error) {
	return c.lifecycle(ctx, "Prepare", r)
}
func (c *dynamicRPCClient) Activate(ctx context.Context, r pluginsdk.LifecycleRequest) (pluginsdk.LifecycleResponse, error) {
	return c.lifecycle(ctx, "Activate", r)
}
func (c *dynamicRPCClient) Stop(ctx context.Context, r pluginsdk.LifecycleRequest) (pluginsdk.LifecycleResponse, error) {
	return c.lifecycle(ctx, "Stop", r)
}
func (c *dynamicRPCClient) InvokeAction(ctx context.Context, request pluginsdk.RPCActionRequest) (pluginsdk.RPCActionResponse, error) {
	if err := request.Validate(); err != nil {
		return pluginsdk.RPCActionResponse{}, err
	}
	input := encodeRPCActionRequest(c.messages["ActionRequest"], request)
	output := dynamicpb.NewMessage(c.messages["ActionResponse"])
	if err := c.invoke(ctx, "InvokeAction", input, output); err != nil {
		return pluginsdk.RPCActionResponse{}, err
	}
	return decodeRPCActionResponse(output)
}

func (c *dynamicRPCClient) PlanAction(ctx context.Context, request pluginsdk.RPCActionRequest) (pluginsdk.RPCActionPlanResponse, error) {
	if err := request.Validate(); err != nil {
		return pluginsdk.RPCActionPlanResponse{}, err
	}
	input := encodeRPCActionRequest(c.messages["ActionRequest"], request)
	output := dynamicpb.NewMessage(c.messages["ActionPlanResponse"])
	if err := c.invoke(ctx, "PlanAction", input, output); err != nil {
		return pluginsdk.RPCActionPlanResponse{}, err
	}
	return decodeRPCActionPlanResponse(output)
}

func encodeRPCActionRequest(descriptor protoreflect.MessageDescriptor, request pluginsdk.RPCActionRequest) *dynamicpb.Message {
	input := dynamicpb.NewMessage(descriptor)
	setRPCString(input, "generation", request.Generation)
	setRPCString(input, "action_id", request.ActionID)
	setRPCString(input, "target_kind", request.TargetKind)
	setRPCString(input, "target_id", request.TargetID)
	setRPCString(input, "operation_id", request.OperationID)
	setRPCString(input, "resource_handle", request.ResourceHandle)
	resultsField := descriptor.Fields().ByName("resource_results")
	results := input.Mutable(resultsField).List()
	for _, result := range request.ResourceResults {
		wire := dynamicpb.NewMessage(resultsField.Message())
		setRPCString(wire, "request_id", result.RequestID)
		if result.Error == nil {
			wire.Set(wire.Descriptor().Fields().ByName("value"), protoreflect.ValueOfBytes(append([]byte(nil), result.Value...)))
		} else {
			failureField := wire.Descriptor().Fields().ByName("error")
			failure := dynamicpb.NewMessage(failureField.Message())
			failure.Set(failure.Descriptor().Fields().ByName("code"), protoreflect.ValueOfEnum(protoreflect.EnumNumber(result.Error.Code)))
			setRPCString(failure, "message", result.Error.Message)
			failure.Set(failure.Descriptor().Fields().ByName("retryable"), protoreflect.ValueOfBool(result.Error.Retryable))
			wire.Set(failureField, protoreflect.ValueOfMessage(failure))
		}
		results.Append(protoreflect.ValueOfMessage(wire))
	}
	return input
}

func decodeRPCActionPlanResponse(message *dynamicpb.Message) (pluginsdk.RPCActionPlanResponse, error) {
	result := pluginsdk.RPCActionPlanResponse{}
	errorField := message.Descriptor().Fields().ByName("error")
	if message.Has(errorField) {
		failure := message.Get(errorField).Message()
		result.Error = &pluginsdk.RuntimeError{Code: pluginsdk.ErrorCode(failure.Get(failure.Descriptor().Fields().ByName("code")).Enum()), Message: failure.Get(failure.Descriptor().Fields().ByName("message")).String(), Retryable: failure.Get(failure.Descriptor().Fields().ByName("retryable")).Bool()}
	}
	calls := message.Get(message.Descriptor().Fields().ByName("calls")).List()
	for index := 0; index < calls.Len(); index++ {
		call := calls.Get(index).Message()
		result.Calls = append(result.Calls, pluginsdk.RPCResourceCall{RequestID: call.Get(call.Descriptor().Fields().ByName("request_id")).String(), ResourceHandle: call.Get(call.Descriptor().Fields().ByName("resource_handle")).String(), Operation: pluginsdk.RPCResourceOperation(call.Get(call.Descriptor().Fields().ByName("operation")).Enum()), Input: append([]byte(nil), call.Get(call.Descriptor().Fields().ByName("input")).Bytes()...)})
	}
	if err := result.Validate(); err != nil {
		return pluginsdk.RPCActionPlanResponse{}, fmt.Errorf("control-plane plugin action plan response: %w", err)
	}
	return result, nil
}

func (c *dynamicRPCClient) QueryAction(ctx context.Context, request pluginsdk.RPCActionQueryRequest) (pluginsdk.RPCActionResponse, error) {
	if err := request.Validate(); err != nil {
		return pluginsdk.RPCActionResponse{}, err
	}
	input := dynamicpb.NewMessage(c.messages["ActionQueryRequest"])
	setRPCString(input, "generation", request.Generation)
	setRPCString(input, "operation_id", request.OperationID)
	output := dynamicpb.NewMessage(c.messages["ActionResponse"])
	if err := c.invoke(ctx, "QueryAction", input, output); err != nil {
		return pluginsdk.RPCActionResponse{}, err
	}
	return decodeRPCActionResponse(output)
}

func decodeRPCActionResponse(output *dynamicpb.Message) (pluginsdk.RPCActionResponse, error) {
	result := pluginsdk.RPCActionResponse{OperationID: getRPCString(output, "operation_id")}
	successField := output.Descriptor().Fields().ByName("success")
	errorField := output.Descriptor().Fields().ByName("error")
	pendingField := output.Descriptor().Fields().ByName("pending")
	missingField := output.Descriptor().Fields().ByName("missing")
	branches := 0
	for _, field := range []protoreflect.FieldDescriptor{successField, errorField, pendingField, missingField} {
		if output.Has(field) {
			branches++
		}
	}
	if branches != 1 {
		return pluginsdk.RPCActionResponse{}, errors.New("control-plane plugin action returned invalid result")
	}
	if output.Has(successField) {
		success := output.Get(successField).Message()
		result.Accepted = success.Get(success.Descriptor().Fields().ByName("accepted")).Bool()
	} else if output.Has(errorField) {
		failure := output.Get(errorField).Message()
		result.Error = &pluginsdk.RuntimeError{Code: pluginsdk.ErrorCode(failure.Get(failure.Descriptor().Fields().ByName("code")).Enum()), Message: failure.Get(failure.Descriptor().Fields().ByName("message")).String(), Retryable: failure.Get(failure.Descriptor().Fields().ByName("retryable")).Bool()}
	} else if output.Has(pendingField) {
		result.Pending = true
	} else {
		result.Missing = true
	}
	if err := result.Validate(); err != nil {
		return pluginsdk.RPCActionResponse{}, fmt.Errorf("control-plane plugin action response: %w", err)
	}
	return result, nil
}
func (c *dynamicRPCClient) lifecycle(ctx context.Context, method string, request pluginsdk.LifecycleRequest) (pluginsdk.LifecycleResponse, error) {
	input := dynamicpb.NewMessage(c.messages["LifecycleRequest"])
	setRPCString(input, "generation", request.Generation)
	input.Set(input.Descriptor().Fields().ByName("config"), protoreflect.ValueOfBytes(append([]byte(nil), request.Config...)))
	output := dynamicpb.NewMessage(c.messages["LifecycleResponse"])
	if err := c.invoke(ctx, method, input, output); err != nil {
		return pluginsdk.LifecycleResponse{}, err
	}
	successField := output.Descriptor().Fields().ByName("success")
	errorField := output.Descriptor().Fields().ByName("error")
	if output.Has(successField) == output.Has(errorField) {
		return pluginsdk.LifecycleResponse{}, errors.New("control-plane plugin lifecycle returned invalid result")
	}
	if output.Has(successField) {
		success := output.Get(successField).Message()
		return pluginsdk.LifecycleResponse{Success: &pluginsdk.LifecycleSuccess{Ready: success.Get(success.Descriptor().Fields().ByName("ready")).Bool()}}, nil
	}
	failure := output.Get(errorField).Message()
	return pluginsdk.LifecycleResponse{Error: &pluginsdk.RuntimeError{Code: pluginsdk.ErrorCode(failure.Get(failure.Descriptor().Fields().ByName("code")).Enum()), Message: failure.Get(failure.Descriptor().Fields().ByName("message")).String(), Retryable: failure.Get(failure.Descriptor().Fields().ByName("retryable")).Bool()}}, nil
}

func lifecycleResponseError(response pluginsdk.LifecycleResponse) error {
	if err := response.Validate(); err != nil {
		return err
	}
	if response.Error != nil {
		return response.Error
	}
	return nil
}

func (c *dynamicRPCClient) invoke(ctx context.Context, method string, input, output *dynamicpb.Message, options ...grpc.CallOption) error {
	if c.transportCheck != nil {
		if err := c.transportCheck(); err != nil {
			return err
		}
	}
	callCtx, cancel := context.WithTimeout(ctx, c.deadline)
	defer cancel()
	callCtx = metadata.AppendToOutgoingContext(callCtx, rpcCookieMetadata, c.cookie)
	if err := c.conn.Invoke(callCtx, "/nre.plugin.rpc.v1.PluginRuntime/"+method, input, output, options...); err != nil {
		return fmt.Errorf("control-plane plugin RPC %s: %w", strings.ToLower(method), err)
	}
	return nil
}
func setRPCString(m *dynamicpb.Message, name protoreflect.Name, value string) {
	m.Set(m.Descriptor().Fields().ByName(name), protoreflect.ValueOfString(value))
}
func setRPCStrings(m *dynamicpb.Message, name protoreflect.Name, values []string) {
	list := m.Mutable(m.Descriptor().Fields().ByName(name)).List()
	for _, value := range values {
		list.Append(protoreflect.ValueOfString(value))
	}
}
func getRPCString(m *dynamicpb.Message, name protoreflect.Name) string {
	return m.Get(m.Descriptor().Fields().ByName(name)).String()
}
func getRPCStrings(m *dynamicpb.Message, name protoreflect.Name) []string {
	list := m.Get(m.Descriptor().Fields().ByName(name)).List()
	values := make([]string, list.Len())
	for index := range values {
		values[index] = list.Get(index).String()
	}
	return values
}
