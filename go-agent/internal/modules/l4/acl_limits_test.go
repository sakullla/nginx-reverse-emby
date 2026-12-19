package l4

import (
	"context"
	"io"
	"net"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
)

func TestValidateRuleTuningFailClosed(t *testing.T) {
	base := model.L4Rule{
		Protocol:   "tcp",
		ListenHost: "127.0.0.1",
		ListenPort: 0,
		Backends:   []model.L4Backend{{Host: "127.0.0.1", Port: 8080}},
	}
	valid := base
	valid.Tuning = model.L4Tuning{
		ProxyProtocol: model.L4ProxyProtocolTuning{Decode: true, TrustedPeers: []string{"127.0.0.1", "10.0.0.0/8"}},
		IPACL: &model.L4IPACL{
			AllowCIDRs: []string{"192.168.0.0/16", "2001:db8::1"},
			DenyCIDRs:  []string{"192.168.1.50/32"},
		},
		Limits: &model.L4Limits{MaxConnections: 100, IdleTimeoutSeconds: 60},
	}
	if err := ValidateRule(valid); err != nil {
		t.Fatalf("valid rule rejected: %v", err)
	}

	for _, mutate := range []func(*model.L4Rule){
		func(r *model.L4Rule) { r.Tuning.ProxyProtocol.TrustedPeers = []string{"bad-cidr"} },
		func(r *model.L4Rule) { r.Tuning.IPACL = &model.L4IPACL{AllowCIDRs: []string{"10.0.0.1/99"}} },
		func(r *model.L4Rule) { r.Tuning.IPACL = &model.L4IPACL{DenyCIDRs: []string{""}} },
		func(r *model.L4Rule) { r.Tuning.Limits = &model.L4Limits{MaxConnections: -1} },
		func(r *model.L4Rule) { r.Tuning.Limits = &model.L4Limits{MaxConnections: maxL4ConnectionsLimit + 1} },
		func(r *model.L4Rule) { r.Tuning.Limits = &model.L4Limits{IdleTimeoutSeconds: -1} },
		func(r *model.L4Rule) { r.Tuning.Limits = &model.L4Limits{IdleTimeoutSeconds: maxL4IdleTimeoutSeconds + 1} },
	} {
		candidate := base
		mutate(&candidate)
		if err := ValidateRule(candidate); err == nil {
			t.Fatalf("ValidateRule accepted invalid tuning: %+v", candidate.Tuning)
		}
	}
}

func TestAllowClientIPPrecedenceAndProxyProtocol(t *testing.T) {
	s := &Server{}
	rule := model.L4Rule{
		Tuning: model.L4Tuning{
			ProxyProtocol: model.L4ProxyProtocolTuning{
				Decode:       true,
				TrustedPeers: []string{"127.0.0.1/32"},
			},
			IPACL: &model.L4IPACL{
				AllowCIDRs: []string{"203.0.113.0/24"},
				DenyCIDRs:  []string{"203.0.113.42/32"},
			},
		},
	}
	trustedPeer := &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 50000}
	untrustedPeer := &net.TCPAddr{IP: net.ParseIP("198.51.100.10"), Port: 50000}

	// Trusted peer carrying allowed decoded IP -> allow
	if !s.allowClientIP(rule, trustedPeer, &proxyInfo{Source: &net.TCPAddr{IP: net.ParseIP("203.0.113.10"), Port: 1234}}) {
		t.Fatal("expected allowed decoded IP from trusted peer to pass")
	}
	// Trusted peer carrying denied decoded IP (even though inside allow CIDR) -> deny wins
	if s.allowClientIP(rule, trustedPeer, &proxyInfo{Source: &net.TCPAddr{IP: net.ParseIP("203.0.113.42"), Port: 1234}}) {
		t.Fatal("expected deny CIDR to take precedence over allow CIDR")
	}
	// Untrusted peer spoofing allowed decoded IP -> evaluated against physical IP -> deny
	if s.allowClientIP(rule, untrustedPeer, &proxyInfo{Source: &net.TCPAddr{IP: net.ParseIP("203.0.113.10"), Port: 1234}}) {
		t.Fatal("expected untrusted peer spoofed PROXY header to be rejected")
	}
	// Direct peer outside allow list -> deny
	if s.allowClientIP(rule, &net.TCPAddr{IP: net.ParseIP("198.51.100.20"), Port: 4444}, nil) {
		t.Fatal("expected peer outside allow CIDR to be rejected")
	}
}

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

func TestL4UDPACLAndIdleTimeout(t *testing.T) {
	backendPC, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer backendPC.Close()
	go func() {
		buf := make([]byte, 1024)
		for {
			n, addr, err := backendPC.ReadFrom(buf)
			if err != nil {
				return
			}
			_, _ = backendPC.WriteTo(buf[:n], addr)
		}
	}()
	backendPort := backendPC.LocalAddr().(*net.UDPAddr).Port

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv, err := NewServer(ctx, []model.L4Rule{{
		ID:         201,
		Protocol:   "udp",
		ListenHost: "127.0.0.1",
		ListenPort: 0,
		Backends:   []model.L4Backend{{Host: "127.0.0.1", Port: backendPort}},
		Tuning: model.L4Tuning{
			IPACL:  &model.L4IPACL{DenyCIDRs: []string{"127.0.0.1/32"}},
			Limits: &model.L4Limits{MaxConnections: 1, IdleTimeoutSeconds: 1},
		},
		Enabled: true,
	}}, nil, nil)
	if err != nil {
		t.Fatalf("NewServer udp denied: %v", err)
	}
	defer srv.Close()

	conn, err := net.Dial("udp", srv.udpConns[0].LocalAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_, _ = conn.Write([]byte("blocked"))
	_ = conn.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
	buf := make([]byte, 32)
	if n, err := conn.Read(buf); err == nil && n > 0 {
		t.Fatalf("denied UDP peer received %q", string(buf[:n]))
	}
	if srv.udpSessionCount() != 0 {
		t.Fatalf("denied UDP peer created %d sessions", srv.udpSessionCount())
	}
}
