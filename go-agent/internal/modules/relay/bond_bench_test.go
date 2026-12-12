//go:build bondbench

package relay

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/relay/bond"
)

// TestBondLongHaulBench compares one TCP business stream with and without
// relay acceleration. Run it inside a network namespace whose loopback
// delays traffic to and from NRE_BENCH_PORT with netem, for example:
//
//	ip link set lo mtu 1500
//	tc qdisc add dev lo root handle 1: prio bands 4 priomap 1 1 1 1 1 1 1 1 1 1 1 1 1 1 1 1
//	tc qdisc add dev lo parent 1:4 netem delay 750ms 20ms rate 20mbit limit 10000
//	tc filter add dev lo parent 1: protocol ip u32 match ip dport $PORT 0xffff flowid 1:4
//	tc filter add dev lo parent 1: protocol ip u32 match ip sport $PORT 0xffff flowid 1:4
func TestBondLongHaulBench(t *testing.T) {
	port, _ := strconv.Atoi(os.Getenv("NRE_BENCH_PORT"))
	if port == 0 {
		t.Skip("NRE_BENCH_PORT not set")
	}
	size := envInt("NRE_BENCH_BYTES", 2<<20)
	rounds := envInt("NRE_BENCH_ROUNDS", 3)
	bondLaneCount = envInt("NRE_BENCH_LANES", bondLaneCount)
	restore := ConfigureTimeouts(TimeoutConfig{DialTimeout: 20 * time.Second, HandshakeTimeout: 20 * time.Second, FrameTimeout: 20 * time.Second, IdleTimeout: 60 * time.Second})
	defer restore()
	p := testBondPKI(t)
	origin, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer origin.Close()
	payload := make([]byte, size)
	go func() {
		for {
			c, err := origin.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				var b [1]byte
				if _, err := io.ReadFull(c, b[:]); err != nil {
					return
				}
				_, _ = c.Write(payload)
			}()
		}
	}()
	for round := 0; round < rounds; round++ {
		for _, accel := range []bool{false, true} {
			l, h := bondTestListener(t, 71, ListenerTransportModeTLSTCP, accel)
			l.ListenPort, l.PublicPort = port, port
			h.Listener = l
			h.Address = net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
			s, err := Start(t.Context(), []Listener{l}, p)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 120*time.Second)
			start := time.Now()
			c, err := Dial(ctx, "tcp", origin.Addr().String(), []Hop{h}, p)
			if err != nil {
				t.Fatal(err)
			}
			dialed := time.Since(start)
			if _, err := c.Write([]byte{1}); err != nil {
				t.Fatal(err)
			}
			buf := make([]byte, 64<<10)
			var first time.Duration
			total := 0
			var marks []string
			next := size / 4
			for total < size {
				n, err := c.Read(buf)
				if n > 0 && first == 0 {
					first = time.Since(start)
				}
				total += n
				for total >= next && next <= size {
					marks = append(marks, time.Since(start).Round(10*time.Millisecond).String())
					next += size / 4
				}
				if err != nil {
					break
				}
			}
			elapsed := time.Since(start)
			extra := ""
			if b, ok := c.(interface{ Stats() bond.Stats }); ok {
				extra = fmt.Sprintf("replay=%d", b.Stats().ReplayBytes)
			}
			t.Logf("round=%d accel=%v dial=%v first=%v total=%v bytes=%d quarters=%v %s", round, accel, dialed.Round(time.Millisecond), first.Round(time.Millisecond), elapsed.Round(time.Millisecond), total, marks, extra)
			c.Close()
			cancel()
			s.Close()
			time.Sleep(500 * time.Millisecond)
		}
	}
}

func envInt(name string, fallback int) int {
	if v, err := strconv.Atoi(os.Getenv(name)); err == nil && v > 0 {
		return v
	}
	return fallback
}
