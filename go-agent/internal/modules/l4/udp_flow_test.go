package l4

import (
	"fmt"
	"net"
	"testing"
)

type flowTestListener struct {
	udpListener
	address net.Addr
}

func (l flowTestListener) LocalAddr() net.Addr { return l.address }

func BenchmarkUDPFlowLookup(b *testing.B) {
	for _, count := range []int{1, 1000, 10000} {
		b.Run(fmt.Sprint(count), func(b *testing.B) {
			listener := flowTestListener{address: &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 9000}}
			s := &Server{udpSessions: make(map[string]*udpSession, count)}
			peers := make([]*net.UDPAddr, count)
			for i := range peers {
				peers[i] = &net.UDPAddr{IP: net.IPv4(10, 0, byte(i>>8), byte(i)), Port: 20000 + i}
				s.udpSessions[udpSessionKey(listener, peers[i], "")] = &udpSession{}
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				s.udpMu.Lock()
				got := s.existingUDPSessionLocked(listener, peers[i%count], "")
				s.udpMu.Unlock()
				if got == nil {
					b.Fatal("session missing")
				}
			}
		})
	}
}
