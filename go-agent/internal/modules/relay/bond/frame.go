// Package bond carries one ordered, full-duplex stream over independent,
// already authenticated reliable transports between adjacent relay nodes.
package bond

import (
	"encoding/binary"
	"errors"
	"io"
	"sync"
)

const (
	dataFrame = 1
	finFrame  = 2
	ackFrame  = 3

	headerSize  = 21
	payloadSize = 32 << 10
	window      = 256 // frames per direction, including unread application data
	MaxLanes    = 4
)

var errProtocol = errors.New("invalid relay bond frame")

var fullFrameBodies = sync.Pool{New: func() any { return new([payloadSize]byte) }}

type frame struct {
	kind        byte
	seq, offset uint64
	body        []byte
}

// For ACK, seq is the next frame needed at the receiver, and offset is
// the next frame the application will consume. Both counters are exclusive.
func encode(kind byte, seq, offset uint64, body []byte) []byte {
	b := make([]byte, headerSize+len(body))
	encodeHeader(b[:headerSize], kind, seq, offset, len(body))
	copy(b[headerSize:], body)
	return b
}

func encodeHeader(b []byte, kind byte, seq, offset uint64, length int) {
	b[0] = kind
	binary.BigEndian.PutUint64(b[1:9], seq)
	binary.BigEndian.PutUint64(b[9:17], offset)
	binary.BigEndian.PutUint32(b[17:21], uint32(length))
}

func readFrame(r io.Reader, h *[headerSize]byte) (frame, error) {
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return frame{}, err
	}
	f := frame{kind: h[0], seq: binary.BigEndian.Uint64(h[1:9]), offset: binary.BigEndian.Uint64(h[9:17])}
	n := binary.BigEndian.Uint32(h[17:21])
	switch f.kind {
	case dataFrame:
		if n == 0 || n > payloadSize {
			return frame{}, errProtocol
		}
		if n == payloadSize {
			f.body = fullFrameBodies.Get().(*[payloadSize]byte)[:]
		} else {
			f.body = make([]byte, n)
		}
		if _, err := io.ReadFull(r, f.body); err != nil {
			f.release()
			return frame{}, err
		}
	case ackFrame, finFrame:
		if n != 0 {
			return frame{}, errProtocol
		}
	default:
		return frame{}, errProtocol
	}
	return f, nil
}

// Only the reader or the receive window owns a frame body at any time.
func (f *frame) release() {
	if len(f.body) == payloadSize {
		fullFrameBodies.Put((*[payloadSize]byte)(f.body))
	}
	*f = frame{}
}
