// Package controltunnel carries opaque connections in ordinary HTTP POSTs.
// The carrier provides no authentication or confidentiality. Callers must use
// a mutually authenticated TLS connection before sending control credentials.
package controltunnel

import (
	"strconv"
	"strings"
	"time"
)

// Path is appended to the existing Agent API prefix.
const Path = "/agent-control/tunnel"

const (
	operationHeader   = "X-Nre-Tunnel-Operation"
	sessionHeader     = "X-Nre-Tunnel-Session"
	sequenceHeader    = "X-Nre-Tunnel-Sequence"
	maxFragmentHeader = "X-Nre-Tunnel-Max-Fragment"

	openOperation  = "open"
	readOperation  = "read"
	writeOperation = "write"
	closeOperation = "close"

	sessionBytes          = 24
	maxFragment           = 32 << 10
	maxNegotiatedFragment = 512 << 10
	defaultCapacity       = 256
	openTimeout           = 8 * time.Second
	pollTimeout           = 4 * time.Second
	readCoalesceTimeout   = 2 * time.Millisecond
	writeTimeout          = 18 * time.Second
	exchangeLimit         = 28 * time.Second
	handshakeIdle         = 28 * time.Second
	sessionIdle           = 90 * time.Second
)

func negotiatedFragmentLimit(raw string) int {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return maxFragment
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value <= maxFragment {
		return maxFragment
	}
	if value > maxNegotiatedFragment {
		return maxNegotiatedFragment
	}
	return value
}

type tunnelAddr string

func (a tunnelAddr) Network() string { return "http-post" }
func (a tunnelAddr) String() string  { return string(a) }
