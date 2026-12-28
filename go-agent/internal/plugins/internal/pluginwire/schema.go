// Package pluginwire links the SDK's immutable protobuf descriptors once per
// agent. Message contents always belong to an individual call.
package pluginwire

import (
	"fmt"
	"sync"

	"github.com/sakullla/nginx-reverse-emby/plugin-sdk/go/protoschema"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"
)

var files = sync.OnceValues(protoschema.Files)

func messages(path string) (protoreflect.MessageDescriptors, error) {
	registry, err := files()
	if err != nil {
		return nil, err
	}
	file, err := registry.FindFileByPath(path)
	if err != nil {
		return nil, fmt.Errorf("find canonical protobuf file %q: %w", path, err)
	}
	return file.Messages(), nil
}

var policyMessages = sync.OnceValues(func() (protoreflect.MessageDescriptors, error) {
	return messages(protoschema.PolicyV1File)
})

func RPCMessages() (protoreflect.MessageDescriptors, error) {
	return messages(protoschema.RPCV1File)
}

func NewPolicyMessage(name protoreflect.Name) (*dynamicpb.Message, error) {
	types, err := policyMessages()
	if err != nil {
		return nil, err
	}
	descriptor := types.ByName(name)
	if descriptor == nil {
		return nil, fmt.Errorf("unknown policy message %q", name)
	}
	return dynamicpb.NewMessage(descriptor), nil
}

// AppendEvaluateRequest uses the same complete encoding for configuration
// admission and dispatch. Its inputs are borrowed only during MarshalAppend.
func AppendEvaluateRequest(dst []byte, extensionPoint, requestID string, payload, normalizedHTTP []byte) ([]byte, error) {
	message, err := NewPolicyMessage("EvaluateRequest")
	if err != nil {
		return nil, err
	}
	fields := message.Descriptor().Fields()
	message.Set(fields.ByName("extension_point"), protoreflect.ValueOfString(extensionPoint))
	message.Set(fields.ByName("request_id"), protoreflect.ValueOfString(requestID))
	if len(payload) > 0 {
		message.Set(fields.ByName("payload"), protoreflect.ValueOfBytes(payload))
	}
	if len(normalizedHTTP) > 0 {
		message.Set(fields.ByName("normalized_http"), protoreflect.ValueOfBytes(normalizedHTTP))
	}
	return (proto.MarshalOptions{Deterministic: true}).MarshalAppend(dst, message)
}
