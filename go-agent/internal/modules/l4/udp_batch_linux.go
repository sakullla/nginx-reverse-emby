//go:build linux

package l4

import (
	"net"
	"sync"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"golang.org/x/net/ipv4"
	"golang.org/x/net/ipv6"
)

const udpReadBatchSize = 32

type udpBatchReaderState struct {
	ipv4Msgs []ipv4.Message
	ipv6Msgs []ipv6.Message
	slab     []byte
}

var udpBatchStatePool = sync.Pool{
	New: func() any {
		slab := make([]byte, udpReadBatchSize*udpPacketBufferSize)
		v4 := make([]ipv4.Message, udpReadBatchSize)
		v6 := make([]ipv6.Message, udpReadBatchSize)
		for i := 0; i < udpReadBatchSize; i++ {
			off := i * udpPacketBufferSize
			chunk := slab[off : off+udpPacketBufferSize]
			v4[i].Buffers = [][]byte{chunk}
			v6[i].Buffers = [][]byte{chunk}
		}
		return &udpBatchReaderState{
			ipv4Msgs: v4,
			ipv6Msgs: v6,
			slab:     slab,
		}
	},
}

func (s *Server) runUDPReadLoop(conn udpListener, rule model.L4Rule) {
	udpConn, ok := conn.(*net.UDPConn)
	if !ok {
		s.runUDPSingleReadLoop(conn, rule)
		return
	}

	listenerAddr, hasListenerAddr := addrToAddrPort(conn.LocalAddr())
	localAddr, _ := conn.LocalAddr().(*net.UDPAddr)
	useIPv4 := localAddr != nil && localAddr.IP != nil && localAddr.IP.To4() != nil

	state := udpBatchStatePool.Get().(*udpBatchReaderState)
	defer udpBatchStatePool.Put(state)

	if useIPv4 {
		pc := ipv4.NewPacketConn(udpConn)
		msgs := state.ipv4Msgs
		for {
			n, err := pc.ReadBatch(msgs, 0)
			if err != nil {
				if s.ctx.Err() != nil {
					return
				}
				if isTemporaryAcceptError(err) {
					continue
				}
				return
			}
			for i := 0; i < n; i++ {
				peer, ok := msgs[i].Addr.(*net.UDPAddr)
				if !ok || peer == nil {
					continue
				}
				peerAP, _ := udpAddrToAddrPort(peer)
				payload := msgs[i].Buffers[0][:msgs[i].N]
				s.handleReceivedUDPPacket(conn, rule, listenerAddr, hasListenerAddr, peer, peerAP, payload, true)
			}
		}
	}

	pc := ipv6.NewPacketConn(udpConn)
	msgs := state.ipv6Msgs
	for {
		n, err := pc.ReadBatch(msgs, 0)
		if err != nil {
			if s.ctx.Err() != nil {
				return
			}
			if isTemporaryAcceptError(err) {
				continue
			}
			return
		}
		for i := 0; i < n; i++ {
			peer, ok := msgs[i].Addr.(*net.UDPAddr)
			if !ok || peer == nil {
				continue
			}
			peerAP, _ := udpAddrToAddrPort(peer)
			payload := msgs[i].Buffers[0][:msgs[i].N]
			s.handleReceivedUDPPacket(conn, rule, listenerAddr, hasListenerAddr, peer, peerAP, payload, true)
		}
	}
}
