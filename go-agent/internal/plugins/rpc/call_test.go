//go:build !integration

package rpc

import (
	"context"
	"encoding/json"

	"google.golang.org/grpc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"
)

type recordingPluginCallConn struct {
	method   string
	request  any
	response json.RawMessage
}

func (c *recordingPluginCallConn) Invoke(_ context.Context, method string, args, reply any, _ ...grpc.CallOption) error {
	c.method = method
	c.request = args
	message, ok := reply.(*dynamicpb.Message)
	if !ok {
		return errPluginCallConnUnsupported
	}
	payloadField := message.Descriptor().Fields().ByName("payload")
	message.Set(payloadField, protoreflect.ValueOfBytes(append([]byte(nil), c.response...)))
	return nil
}

func (c *recordingPluginCallConn) NewStream(context.Context, *grpc.StreamDesc, string, ...grpc.CallOption) (grpc.ClientStream, error) {
	return nil, errPluginCallConnUnsupported
}

var errPluginCallConnUnsupported = errString("plugin call test conn does not support streams")

type errString string

func (e errString) Error() string { return string(e) }
