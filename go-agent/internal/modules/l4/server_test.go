//go:build integration

package l4

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/relay"
)

func TestIntegrationUDPRelayOverTLSTCPUOT(t *testing.T) {
	t.Parallel()
	relayCert := mustIssueL4RelayCertificate(t, "relay.internal.test")
	relayPublicPort := pickFreeTCPPort(t)
	stopRelay := startL4UDPRelayServer(t, fmt.Sprintf("127.0.0.1:%d", relayPublicPort), relayCert)
	defer stopRelay()
	relayListenPort := pickFreeTCPPort(t)

	listenPort := pickFreeUDPPort(t)
	rule := model.L4Rule{
		Protocol:    "udp",
		ListenHost:  "127.0.0.1",
		ListenPort:  listenPort,
		Backends:    []model.L4Backend{{Host: "203.0.113.10", Port: 5300}},
		RelayLayers: [][]int{{51}},
	}

	srv, err := NewServer(context.Background(), []model.L4Rule{rule}, []model.RelayListener{{
		ID:         51,
		AgentID:    "remote-relay-agent",
		Name:       "relay-hop",
		ListenHost: "127.0.0.2",
		BindHosts:  []string{"127.0.0.2"},
		ListenPort: relayListenPort,
		PublicHost: "127.0.0.1",
		PublicPort: relayPublicPort,
		Enabled:    true,
		TLSMode:    "pin_only",
		PinSet: []model.RelayPin{{
			Type:  "sha256",
			Value: mustL4RelaySPKIPin(t, relayCert),
		}},
	}}, &testL4RelayProvider{})
	if err != nil {
		t.Fatalf("failed to start relay-backed udp server: %v", err)
	}
	defer srv.Close()

	client, err := net.DialUDP("udp", nil, &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: listenPort})
	if err != nil {
		t.Fatalf("dial udp proxy: %v", err)
	}
	defer client.Close()

	payload := []byte("udp-over-uot")
	if _, err := client.Write(payload); err != nil {
		t.Fatalf("write udp payload: %v", err)
	}

	reply := make([]byte, len(payload))
	if err := client.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatalf("set udp read deadline: %v", err)
	}
	n, err := client.Read(reply)
	if err != nil {
		t.Fatalf("read udp reply: %v", err)
	}
	if !bytes.Equal(payload, reply[:n]) {
		t.Fatalf("udp payload mismatch; got %q", reply[:n])
	}
}

func pickFreeTCPPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to reserve tcp port: %v", err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

func pickFreeUDPPort(t *testing.T) int {
	t.Helper()
	ln, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 0})
	if err != nil {
		t.Fatalf("failed to reserve udp port: %v", err)
	}
	defer ln.Close()
	return ln.LocalAddr().(*net.UDPAddr).Port
}

type testL4RelayProvider struct{}

func (p *testL4RelayProvider) ServerCertificate(_ context.Context, certificateID int) (*tls.Certificate, error) {
	return nil, fmt.Errorf("server certificate %d not available in l4 relay test provider", certificateID)
}

func (p *testL4RelayProvider) TrustedCAPool(_ context.Context, _ []int) (*x509.CertPool, error) {
	return x509.NewCertPool(), nil
}

type l4RelayTestRequest struct {
	Network      string      `json:"network"`
	Target       string      `json:"target"`
	Chain        []relay.Hop `json:"chain,omitempty"`
	TrafficClass model.TrafficClass
	InitialData  []byte `json:"initial_data,omitempty"`
}

type l4RelayTestOpenFrame struct {
	Kind        string         `json:"kind"`
	Target      string         `json:"target"`
	Chain       []relay.Hop    `json:"chain,omitempty"`
	Metadata    map[string]any `json:"metadata,omitempty"`
	InitialData []byte         `json:"initial_data,omitempty"`
}

type l4RelayTestMuxFrame struct {
	Version  byte
	Type     byte
	Flags    byte
	StreamID uint32
	Payload  []byte
}

type l4RelayTestMuxConn struct {
	conn     net.Conn
	streamID uint32
	readBuf  []byte
	readEOF  bool
}

func startL4UDPRelayServer(t *testing.T, address string, cert tls.Certificate) func() {
	t.Helper()

	ln, err := tls.Listen("tcp", address, &tls.Config{
		MinVersion:   tls.VersionTLS12,
		Certificates: []tls.Certificate{cert},
	})
	if err != nil {
		t.Fatalf("failed to start udp relay test server: %v", err)
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()

		relayConn, request, err := acceptL4RelayTestConn(conn, relay.RelayObfsModeOff)
		if err != nil {
			return
		}
		if request.Network != "udp" {
			return
		}
		if err := writeL4RelayTestResponse(relayConn, map[string]any{"ok": true}); err != nil {
			return
		}

		for {
			payload, err := relay.ReadUOTPacket(relayConn)
			if err != nil {
				return
			}
			if err := relay.WriteUOTPacket(relayConn, payload); err != nil {
				return
			}
		}
	}()

	return func() {
		_ = ln.Close()
		<-done
	}
}

func acceptL4RelayTestConn(conn net.Conn, obfsMode string) (net.Conn, l4RelayTestRequest, error) {
	framedConn := net.Conn(conn)
	if obfsMode == relay.RelayObfsModeEarlyWindowV2 {
		framedConn = relay.WrapConnWithEarlyWindowMask(framedConn)
	}

	request, streamID, err := readL4RelayTestRequest(framedConn)
	if err != nil {
		return nil, l4RelayTestRequest{}, err
	}
	return &l4RelayTestMuxConn{conn: framedConn, streamID: streamID}, request, nil
}

func readL4RelayTestRequest(conn net.Conn) (l4RelayTestRequest, uint32, error) {
	frame, err := readL4RelayTestFrame(conn)
	if err != nil {
		return l4RelayTestRequest{}, 0, err
	}
	if frame.Type != 1 {
		return l4RelayTestRequest{}, 0, fmt.Errorf("unexpected relay mux frame type %d", frame.Type)
	}

	var request l4RelayTestOpenFrame
	if err := json.Unmarshal(frame.Payload, &request); err != nil {
		return l4RelayTestRequest{}, 0, err
	}
	return l4RelayTestRequest{
		Network:      request.Kind,
		Target:       request.Target,
		Chain:        request.Chain,
		TrafficClass: relayTrafficClassFromTestMetadata(request.Metadata),
		InitialData:  append([]byte(nil), request.InitialData...),
	}, frame.StreamID, nil
}

func relayTrafficClassFromTestMetadata(metadata map[string]any) model.TrafficClass {
	if len(metadata) == 0 {
		return model.TrafficClassUnknown
	}
	raw, ok := metadata["traffic_class"]
	if !ok {
		return model.TrafficClassUnknown
	}
	value, ok := raw.(string)
	if !ok {
		return model.TrafficClassUnknown
	}
	return model.TrafficClass(value)
}

func writeL4RelayTestResponse(conn net.Conn, payload any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return writeL4RelayTestFrame(conn, l4RelayTestMuxFrame{
		Version:  1,
		Type:     2,
		StreamID: l4RelayTestConnStreamID(conn),
		Payload:  data,
	})
}

func readL4RelayTestFrame(conn net.Conn) (l4RelayTestMuxFrame, error) {
	var header [11]byte
	if _, err := io.ReadFull(conn, header[:]); err != nil {
		return l4RelayTestMuxFrame{}, err
	}

	size := uint32(header[7])<<24 | uint32(header[8])<<16 | uint32(header[9])<<8 | uint32(header[10])
	data := make([]byte, size)
	if _, err := io.ReadFull(conn, data); err != nil {
		return l4RelayTestMuxFrame{}, err
	}
	return l4RelayTestMuxFrame{
		Version:  header[0],
		Type:     header[1],
		Flags:    header[2],
		StreamID: uint32(header[3])<<24 | uint32(header[4])<<16 | uint32(header[5])<<8 | uint32(header[6]),
		Payload:  data,
	}, nil
}

func writeL4RelayTestFrame(conn net.Conn, frame l4RelayTestMuxFrame) error {
	wireConn := l4RelayTestWireConn(conn)
	var header [11]byte
	header[0] = frame.Version
	header[1] = frame.Type
	header[2] = frame.Flags
	header[3] = byte(frame.StreamID >> 24)
	header[4] = byte(frame.StreamID >> 16)
	header[5] = byte(frame.StreamID >> 8)
	header[6] = byte(frame.StreamID)
	size := uint32(len(frame.Payload))
	header[7] = byte(size >> 24)
	header[8] = byte(size >> 16)
	header[9] = byte(size >> 8)
	header[10] = byte(size)
	if _, err := wireConn.Write(header[:]); err != nil {
		return err
	}
	_, err := wireConn.Write(frame.Payload)
	return err
}

func l4RelayTestConnStreamID(conn net.Conn) uint32 {
	if muxConn, ok := conn.(*l4RelayTestMuxConn); ok {
		return muxConn.streamID
	}
	return 0
}

func l4RelayTestWireConn(conn net.Conn) net.Conn {
	if muxConn, ok := conn.(*l4RelayTestMuxConn); ok {
		return muxConn.conn
	}
	return conn
}

func (c *l4RelayTestMuxConn) Read(p []byte) (int, error) {
	for {
		if len(c.readBuf) > 0 {
			n := copy(p, c.readBuf)
			c.readBuf = c.readBuf[n:]
			return n, nil
		}
		if c.readEOF {
			return 0, io.EOF
		}

		frame, err := readL4RelayTestFrame(c.conn)
		if err != nil {
			return 0, err
		}
		if frame.StreamID != c.streamID {
			continue
		}

		switch frame.Type {
		case 3:
			c.readBuf = append(c.readBuf, frame.Payload...)
		case 4:
			c.readEOF = true
		case 5:
			return 0, io.ErrClosedPipe
		}
	}
}

func (c *l4RelayTestMuxConn) Write(p []byte) (int, error) {
	if err := writeL4RelayTestFrame(c.conn, l4RelayTestMuxFrame{
		Version:  1,
		Type:     3,
		StreamID: c.streamID,
		Payload:  append([]byte(nil), p...),
	}); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (c *l4RelayTestMuxConn) Close() error {
	return c.CloseWrite()
}

func (c *l4RelayTestMuxConn) LocalAddr() net.Addr {
	return c.conn.LocalAddr()
}

func (c *l4RelayTestMuxConn) RemoteAddr() net.Addr {
	return c.conn.RemoteAddr()
}

func (c *l4RelayTestMuxConn) SetDeadline(t time.Time) error {
	return c.conn.SetDeadline(t)
}

func (c *l4RelayTestMuxConn) SetReadDeadline(t time.Time) error {
	return c.conn.SetReadDeadline(t)
}

func (c *l4RelayTestMuxConn) SetWriteDeadline(t time.Time) error {
	return c.conn.SetWriteDeadline(t)
}

func (c *l4RelayTestMuxConn) CloseWrite() error {
	return writeL4RelayTestFrame(c.conn, l4RelayTestMuxFrame{
		Version:  1,
		Type:     4,
		StreamID: c.streamID,
	})
}

func mustIssueL4RelayCertificate(t *testing.T, host string) tls.Certificate {
	t.Helper()

	privateKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("failed to generate private key: %v", err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject: pkix.Name{
			CommonName: host,
		},
		DNSNames:    []string{host},
		NotBefore:   time.Now().Add(-time.Hour),
		NotAfter:    time.Now().Add(time.Hour),
		KeyUsage:    x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &privateKey.PublicKey, privateKey)
	if err != nil {
		t.Fatalf("failed to create certificate: %v", err)
	}
	return tls.Certificate{
		Certificate: [][]byte{der},
		PrivateKey:  privateKey,
		Leaf:        template,
	}
}

func mustL4RelaySPKIPin(t *testing.T, cert tls.Certificate) string {
	t.Helper()

	parsed, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		t.Fatalf("failed to parse certificate: %v", err)
	}
	sum := sha256.Sum256(parsed.RawSubjectPublicKeyInfo)
	return base64.StdEncoding.EncodeToString(sum[:])
}
