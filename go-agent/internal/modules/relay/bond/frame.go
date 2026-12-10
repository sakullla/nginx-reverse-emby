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
	payloadSize = 256 << 10
	window      = 256 // 256 * 256 KiB = 64 MiB per direction, allocated lazily
	MaxLanes    = 4
)

var errProtocol = errors.New("invalid relay bond frame")

var (
	fullFrameBodies = sync.Pool{New: func() any { return new([payloadSize]byte) }}
	wireBuffers     = sync.Pool{New: func() any { return new([headerSize + payloadSize]byte) }}
)

type wireBuf struct {
	wire   []byte
	pooled *[headerSize + payloadSize]byte
	refs   int
}

func acquireWire(kind byte, seq, offset uint64, body []byte) *wireBuf {
	total := headerSize + len(body)
	var raw []byte
	var pooled *[headerSize + payloadSize]byte
	if total <= headerSize+payloadSize {
		pooled = wireBuffers.Get().(*[headerSize + payloadSize]byte)
		raw = pooled[:total]
	} else {
		raw = make([]byte, total)
	}
	encodeHeader(raw[:headerSize], kind, seq, offset, len(body))
	copy(raw[headerSize:], body)
	return &wireBuf{wire: raw, pooled: pooled, refs: 1}
}

func (b *wireBuf) release() {
	if b == nil || b.pooled == nil {
		return
	}
	wireBuffers.Put(b.pooled)
	b.pooled = nil
	b.wire = nil
}

type frame struct {
	kind        byte
	seq, offset uint64
	body        []byte
	pooled      *[payloadSize]byte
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
			p := fullFrameBodies.Get().(*[payloadSize]byte)
			f.body = p[:]
			f.pooled = p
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
	if f.pooled != nil {
		fullFrameBodies.Put(f.pooled)
	}
	*f = frame{}
}
