package pluginhost

import (
	"context"
	"errors"
	"testing"
	"time"

	sdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

type rejectingHandshake struct {
	RPCClient
	attempts int
}

func (c *rejectingHandshake) Handshake(context.Context, sdk.RPCHandshakeRequest) (sdk.RPCHandshakeResponse, error) {
	c.attempts++
	return sdk.RPCHandshakeResponse{}, errors.New("guest rejected handshake")
}

func TestHandshakeDoesNotReplayRejectedLifecycleCall(t *testing.T) {
	client := &rejectingHandshake{}
	_, err := performControlHandshake(t.Context(), time.Second, make(chan struct{}), client, sdk.RPCHandshakeRequest{})
	if err == nil || client.attempts != 1 || errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("rejected handshake: %v (%d attempts)", err, client.attempts)
	}
}
