// Package controltunnel carries opaque connections in ordinary HTTP POSTs.
// The carrier provides no authentication or confidentiality. Callers must use
// a mutually authenticated TLS connection before sending control credentials.
package controltunnel

import "time"

// Path is appended to the existing Agent API prefix.
const Path = "/agent-control/tunnel"

const (
	operationHeader = "X-Nre-Tunnel-Operation"
	sessionHeader   = "X-Nre-Tunnel-Session"
	sequenceHeader  = "X-Nre-Tunnel-Sequence"

	openOperation  = "open"
	readOperation  = "read"
	writeOperation = "write"
	closeOperation = "close"

	sessionBytes    = 24
	maxFragment     = 32 << 10
	defaultCapacity = 256
	openTimeout     = 10 * time.Second
	pollTimeout     = 12 * time.Second
	writeTimeout    = 20 * time.Second
	exchangeLimit   = 35 * time.Second
	handshakeIdle   = 35 * time.Second
	sessionIdle     = 90 * time.Second
)

type tunnelAddr string

func (a tunnelAddr) Network() string { return "http-post" }
func (a tunnelAddr) String() string  { return string(a) }
