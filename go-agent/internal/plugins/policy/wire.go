package policy

import (
	"fmt"
	"sync"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/plugins/internal/pluginwire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"
)

func PolicyEvaluateRequestFrameBytes(extensionPoint, requestID string, payload []byte) (int, error) {
	return evaluateFrameBytes(extensionPoint, requestID, payload, nil)
}

// PolicyWAFEvaluateRequestFrameBytes returns the complete worst-case frame
// emitted by the Agent's HTTP WAF adapter, including Host-authored normalized
// path, query, headers, trusted source, and body-window metadata.
func PolicyWAFEvaluateRequestFrameBytes(extensionPoint, requestID string, payload []byte) (int, error) {
	normalizedFrame, err := maxNormalizedHTTPFrame()
	if err != nil {
		return 0, err
	}
	return evaluateFrameBytes(extensionPoint, requestID, payload, normalizedFrame)
}

// Admission must marshal the complete deterministic request just as dispatch
// does. Reuse only the cleared scratch space for this synchronous size check.
var admissionFrames = sync.Pool{New: func() any { return new([]byte) }}

func evaluateFrameBytes(extensionPoint, requestID string, payload, normalized []byte) (int, error) {
	buffer := admissionFrames.Get().(*[]byte)
	encoded, err := pluginwire.AppendEvaluateRequest(*buffer, extensionPoint, requestID, payload, normalized)
	if err != nil {
		return 0, fmt.Errorf("marshal deterministic policy evaluate request: %w", err)
	}
	if cap(encoded) <= int(MaxPolicyInputBytes) {
		clear(encoded)
		*buffer = encoded[:0]
		admissionFrames.Put(buffer)
	}
	return len(encoded), nil
}

// This synthetic maximum projection is independent of user traffic,
// configuration and generation. It is never returned to a guest.
var maxNormalizedHTTPFrame = sync.OnceValues(func() ([]byte, error) {
	normalized, err := pluginwire.NewPolicyMessage("NormalizedHTTPResponse")
	if err != nil {
		return nil, err
	}
	setPolicyWireBytes(normalized, "path", make([]byte, MaxWAFHTTPFieldValueBytes))
	setPolicyWireBytes(normalized, "query", make([]byte, MaxWAFHTTPFieldValueBytes))
	setPolicyWireBytes(normalized, "headers", make([]byte, MaxWAFHTTPHeadersBytes))
	setPolicyWireBytes(normalized, "trusted_source", make([]byte, MaxWAFHTTPTrustedSourceBytes))
	normalized.Set(normalized.Descriptor().Fields().ByName("trusted_source_authenticated"), protoreflect.ValueOfBool(true))
	normalized.Set(normalized.Descriptor().Fields().ByName("body_window_complete"), protoreflect.ValueOfBool(true))
	normalized.Set(normalized.Descriptor().Fields().ByName("body_window_length"), protoreflect.ValueOfUint32(MaxWAFHTTPBodyWindowBytes))
	setPolicyWireBytes(normalized, "method", make([]byte, MaxWAFHTTPMethodBytes))
	normalizedFrame, err := (proto.MarshalOptions{Deterministic: true}).Marshal(normalized)
	if err != nil {
		return nil, fmt.Errorf("marshal deterministic normalized HTTP projection: %w", err)
	}
	return normalizedFrame, nil
})

func setPolicyWireBytes(message *dynamicpb.Message, name string, value []byte) {
	field := message.Descriptor().Fields().ByName(protoreflect.Name(name))
	message.Set(field, protoreflect.ValueOfBytes(value))
}
