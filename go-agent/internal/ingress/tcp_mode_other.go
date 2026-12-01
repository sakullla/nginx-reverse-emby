//go:build !linux

package ingress

import "context"

func (b *StreamBroker) PrepareTCPMode(context.Context, bool) (*TCPListenerChange, error) {
	return nil, nil
}
