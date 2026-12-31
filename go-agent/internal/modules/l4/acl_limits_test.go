package l4

import (
	"context"
	"io"
	"net"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
)

func TestL4TCPACLMaxConnectionsAndIdleTimeout(t *testing.T) {
	backendLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer backendLn.Close()
	go func() {
		for {
			c, err := backendLn.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				_, _ = io.Copy(conn, conn)
			}(c)
		}
	}()
	backendAddr := backendLn.Addr().(*net.TCPAddr)

	// 1. Deny loopback via IP ACL
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	deniedSrv, err := NewServer(ctx, []model.L4Rule{{
		ID:         101,
		Protocol:   "tcp",
		ListenHost: "127.0.0.1",
		ListenPort: 0,
		Backends:   []model.L4Backend{{Host: "127.0.0.1", Port: backendAddr.Port}},
		Tuning: model.L4Tuning{
			IPACL: &model.L4IPACL{DenyCIDRs: []string{"127.0.0.0/8"}},
		},
		Enabled: true,
	}}, nil, nil)
	if err != nil {
		t.Fatalf("NewServer denied: %v", err)
	}
	defer deniedSrv.Close()
	c, err := net.DialTimeout("tcp", deniedSrv.tcpListeners[0].Addr().String(), time.Second)
	if err != nil {
		t.Fatalf("dial denied server: %v", err)
	}
	_, _ = c.Write([]byte("hello"))
	_ = c.SetReadDeadline(time.Now().Add(time.Second))
	buf := make([]byte, 16)
	if n, err := c.Read(buf); err == nil && n > 0 {
		t.Fatalf("denied client received %q, want connection closed", string(buf[:n]))
	}
	_ = c.Close()

	// 2. MaxConnections=1 + IdleTimeoutSeconds=1
	limitedSrv, err := NewServer(ctx, []model.L4Rule{{
		ID:         102,
		Protocol:   "tcp",
		ListenHost: "127.0.0.1",
		ListenPort: 0,
		Backends:   []model.L4Backend{{Host: "127.0.0.1", Port: backendAddr.Port}},
		Tuning: model.L4Tuning{
			IPACL:  &model.L4IPACL{AllowCIDRs: []string{"127.0.0.1/32"}},
			Limits: &model.L4Limits{MaxConnections: 1, IdleTimeoutSeconds: 1},
		},
		Enabled: true,
	}}, nil, nil)
	if err != nil {
		t.Fatalf("NewServer limited: %v", err)
	}
	defer limitedSrv.Close()
	addr := limitedSrv.tcpListeners[0].Addr().String()

	c1, err := net.DialTimeout("tcp", addr, time.Second)
	if err != nil {
		t.Fatalf("dial c1: %v", err)
	}
	defer c1.Close()
	if _, err := c1.Write([]byte("ping")); err != nil {
		t.Fatalf("write c1: %v", err)
	}
	_ = c1.SetReadDeadline(time.Now().Add(time.Second))
	if _, err := io.ReadFull(c1, buf[:4]); err != nil {
		t.Fatalf("read c1: %v", err)
	}

	// Second concurrent connection should be rejected due to MaxConnections=1
	c2, err := net.DialTimeout("tcp", addr, time.Second)
	if err != nil {
		t.Fatalf("dial c2: %v", err)
	}
	_, _ = c2.Write([]byte("ping"))
	_ = c2.SetReadDeadline(time.Now().Add(time.Second))
	if n, err := c2.Read(buf); err == nil && n > 0 {
		t.Fatalf("second connection bypassed max_connections=1 with %q", string(buf[:n]))
	}
	_ = c2.Close()

	// Wait for c1 to expire via idle_timeout_seconds=1
	_ = c1.SetReadDeadline(time.Now().Add(3 * time.Second))
	if n, err := c1.Read(buf[:1]); err == nil || n > 0 {
		t.Fatalf("expected idle connection to close after 1s, got n=%d err=%v", n, err)
	}
}
