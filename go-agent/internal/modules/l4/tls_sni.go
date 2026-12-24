package l4

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/traffic"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/observability"
)

const (
	defaultTLSSNIPeekTimeout = 5 * time.Second
	maxTLSSNIPeekBytes       = 32 * 1024
	maxTLSRecordPayloadBytes = 16384
)

var errTLSSNIPeekLimitExceeded = errors.New("tls client hello exceeds peek limit")

// prefixConn wraps a net.Conn so reads first drain buffered prefix bytes before
// reading directly from the underlying connection.
type prefixConn struct {
	net.Conn
	reader io.Reader
}

func newPrefixConn(conn net.Conn, prefix []byte, tail io.Reader) *prefixConn {
	if tail == nil {
		tail = conn
	}
	return &prefixConn{
		Conn:   conn,
		reader: io.MultiReader(bytes.NewReader(prefix), tail),
	}
}

func (c *prefixConn) Read(p []byte) (int, error) {
	return c.reader.Read(p)
}

type sniWildcardRoute struct {
	suffix string // e.g. ".example.com"
	rule   model.L4Rule
}

type sniRouter struct {
	key                 string
	listenRule          model.L4Rule
	exact               map[string]model.L4Rule
	wildcards           []sniWildcardRoute
	defaultRule         *model.L4Rule
	decodeProxyProtocol bool
	singleTCP           bool
}

func buildSNIRouter(rules []model.L4Rule, requiresSingleTCP func(model.L4Rule) bool) (*sniRouter, error) {
	if len(rules) == 0 {
		return nil, errors.New("tls_sni router requires at least one rule")
	}
	router := &sniRouter{
		key:        l4BindingKey(rules[0]),
		listenRule: rules[0],
		exact:      make(map[string]model.L4Rule),
	}
	seenWildcards := make(map[string]struct{})
	for _, rule := range rules {
		if rule.Tuning.ProxyProtocol.Decode {
			router.decodeProxyProtocol = true
		}
		if requiresSingleTCP != nil && requiresSingleTCP(rule) {
			router.singleTCP = true
		}
		if rule.SNIDefault {
			if router.defaultRule != nil {
				return nil, fmt.Errorf("l4 tls_sni binding %s has duplicate sni_default rule", router.key)
			}
			copied := rule
			router.defaultRule = &copied
		}
		for _, rawHost := range rule.SNIHosts {
			host, err := normalizeL4SNIHost(rawHost)
			if err != nil {
				return nil, err
			}
			if strings.HasPrefix(host, "*.") {
				suffix := host[1:] // ".example.com"
				if _, dup := seenWildcards[suffix]; dup {
					return nil, fmt.Errorf("l4 tls_sni binding %s has duplicate wildcard sni host %q", router.key, host)
				}
				seenWildcards[suffix] = struct{}{}
				router.wildcards = append(router.wildcards, sniWildcardRoute{
					suffix: suffix,
					rule:   rule,
				})
				continue
			}
			if _, dup := router.exact[host]; dup {
				return nil, fmt.Errorf("l4 tls_sni binding %s has duplicate sni host %q", router.key, host)
			}
			router.exact[host] = rule
		}
	}
	return router, nil
}

func (r *sniRouter) match(rawSNI string) (model.L4Rule, bool) {
	if r == nil {
		return model.L4Rule{}, false
	}
	host := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(rawSNI), "."))
	if host != "" {
		if rule, ok := r.exact[host]; ok {
			return rule, true
		}
		if dot := strings.IndexByte(host, '.'); dot > 0 && dot < len(host)-1 {
			suffix := host[dot:]
			for _, wildcard := range r.wildcards {
				if wildcard.suffix == suffix {
					return wildcard.rule, true
				}
			}
		}
	}
	if r.defaultRule != nil {
		return *r.defaultRule, true
	}
	return model.L4Rule{}, false
}

// peekClientHelloSNI reads up to maxBytes from r to inspect a TLS ClientHello
// record (including multi-record fragmented ClientHello messages) and extract
// the RFC 6066 SNI host_name without terminating TLS. All bytes read from r are
// returned in peeked so callers can replay them verbatim to the upstream.
func peekClientHelloSNI(r io.Reader, maxBytes int) (string, []byte, bool, error) {
	if maxBytes <= 0 {
		maxBytes = maxTLSSNIPeekBytes
	}
	var rawBuf bytes.Buffer
	var handshakeBuf bytes.Buffer

	readExact := func(n int) ([]byte, error) {
		if n < 0 || rawBuf.Len()+n > maxBytes {
			return nil, errTLSSNIPeekLimitExceeded
		}
		buf := make([]byte, n)
		readN, err := io.ReadFull(r, buf)
		if readN > 0 {
			rawBuf.Write(buf[:readN])
		}
		if err != nil {
			return nil, err
		}
		return buf, nil
	}

	// Read first byte to distinguish TLS Handshake (0x16) from non-TLS traffic.
	firstByte, err := readExact(1)
	if err != nil {
		return "", rawBuf.Bytes(), false, err
	}
	if firstByte[0] != 0x16 {
		return "", rawBuf.Bytes(), false, nil
	}

	readRecordRest := func() ([]byte, bool, error) {
		restHdr, err := readExact(4)
		if err != nil {
			return nil, false, err
		}
		// TLS record legacy version major byte must be 0x03 (SSL 3.0 .. TLS 1.3).
		if restHdr[0] != 0x03 {
			return nil, false, nil
		}
		recLen := int(binary.BigEndian.Uint16(restHdr[2:4]))
		if recLen == 0 || recLen > maxTLSRecordPayloadBytes {
			return nil, false, nil
		}
		payload, err := readExact(recLen)
		if err != nil {
			return nil, false, err
		}
		return payload, true, nil
	}

	payload, ok, err := readRecordRest()
	if err != nil || !ok {
		return "", rawBuf.Bytes(), false, err
	}
	handshakeBuf.Write(payload)

	// Ensure we have at least the 4-byte Handshake header (type + uint24 length).
	for handshakeBuf.Len() < 4 {
		nextType, err := readExact(1)
		if err != nil {
			return "", rawBuf.Bytes(), false, err
		}
		if nextType[0] != 0x16 {
			return "", rawBuf.Bytes(), false, nil
		}
		nextPayload, ok, err := readRecordRest()
		if err != nil || !ok {
			return "", rawBuf.Bytes(), false, err
		}
		handshakeBuf.Write(nextPayload)
	}

	hsBytes := handshakeBuf.Bytes()
	if hsBytes[0] != 0x01 { // HandshakeType ClientHello
		return "", rawBuf.Bytes(), false, nil
	}
	helloLen := int(hsBytes[1])<<16 | int(hsBytes[2])<<8 | int(hsBytes[3])
	totalNeeded := 4 + helloLen
	if totalNeeded > maxBytes {
		return "", rawBuf.Bytes(), false, errTLSSNIPeekLimitExceeded
	}

	for handshakeBuf.Len() < totalNeeded {
		nextType, err := readExact(1)
		if err != nil {
			return "", rawBuf.Bytes(), false, err
		}
		if nextType[0] != 0x16 {
			return "", rawBuf.Bytes(), false, nil
		}
		nextPayload, ok, err := readRecordRest()
		if err != nil || !ok {
			return "", rawBuf.Bytes(), false, err
		}
		handshakeBuf.Write(nextPayload)
	}

	hello := handshakeBuf.Bytes()[4:totalNeeded]
	sni, valid := parseClientHelloSNI(hello)
	if !valid {
		return "", rawBuf.Bytes(), false, nil
	}
	return sni, rawBuf.Bytes(), true, nil
}

func parseClientHelloSNI(hello []byte) (string, bool) {
	// ClientVersion (2) + Random (32)
	const fixedHeaderLen = 2 + 32
	if len(hello) < fixedHeaderLen+1 {
		return "", false
	}
	off := fixedHeaderLen

	// SessionID (1-byte length + bytes)
	sessionIDLen := int(hello[off])
	off++
	if off+sessionIDLen > len(hello) {
		return "", false
	}
	off += sessionIDLen

	// CipherSuites (2-byte length + bytes)
	if off+2 > len(hello) {
		return "", false
	}
	cipherSuitesLen := int(binary.BigEndian.Uint16(hello[off : off+2]))
	off += 2
	if cipherSuitesLen < 2 || cipherSuitesLen%2 != 0 || off+cipherSuitesLen > len(hello) {
		return "", false
	}
	off += cipherSuitesLen

	// CompressionMethods (1-byte length + bytes)
	if off+1 > len(hello) {
		return "", false
	}
	compLen := int(hello[off])
	off++
	if compLen < 1 || off+compLen > len(hello) {
		return "", false
	}
	off += compLen

	// Extensions are optional.
	if off == len(hello) {
		return "", true
	}
	if off+2 > len(hello) {
		return "", false
	}
	extTotalLen := int(binary.BigEndian.Uint16(hello[off : off+2]))
	off += 2
	if off+extTotalLen > len(hello) {
		return "", false
	}
	extEnd := off + extTotalLen

	for off+4 <= extEnd {
		extType := binary.BigEndian.Uint16(hello[off : off+2])
		extLen := int(binary.BigEndian.Uint16(hello[off+2 : off+4]))
		off += 4
		if off+extLen > extEnd {
			return "", false
		}
		extData := hello[off : off+extLen]
		off += extLen

		if extType != 0x0000 { // server_name
			continue
		}
		if len(extData) < 2 {
			return "", false
		}
		listLen := int(binary.BigEndian.Uint16(extData[0:2]))
		if 2+listLen > len(extData) {
			return "", false
		}
		pos := 2
		listEnd := 2 + listLen
		for pos+3 <= listEnd {
			nameType := extData[pos]
			nameLen := int(binary.BigEndian.Uint16(extData[pos+1 : pos+3]))
			pos += 3
			if pos+nameLen > listEnd {
				return "", false
			}
			name := string(extData[pos : pos+nameLen])
			pos += nameLen
			if nameType == 0x00 { // host_name
				normalized, err := normalizeL4SNIHost(name)
				if err != nil {
					return "", true
				}
				return normalized, true
			}
		}
		return "", true
	}
	return "", true
}

func (s *Server) currentSNIPeekTimeout() time.Duration {
	s.runtimeOptionsMu.RLock()
	timeout := s.sniPeekTimeout
	s.runtimeOptionsMu.RUnlock()
	if timeout <= 0 {
		return defaultTLSSNIPeekTimeout
	}
	return timeout
}

func (s *Server) setSNIPeekTimeoutForTest(timeout time.Duration) {
	s.runtimeOptionsMu.Lock()
	s.sniPeekTimeout = timeout
	s.runtimeOptionsMu.Unlock()
}

func (s *Server) startSNITCPListener(router *sniRouter) error {
	addr := l4ListenAddress(router.listenRule)
	ln, err := s.listenTCPWithMode(router.singleTCP, addr)
	if err != nil {
		return err
	}
	s.startSNITCPListenerOn(ln, router)
	return nil
}

func (s *Server) startSNITCPListenerOn(ln net.Listener, router *sniRouter) {
	s.tcpListeners = append(s.tcpListeners, ln)

	s.wg.Add(1)
	go s.sniTCPAcceptLoop(ln, router)
}

func (s *Server) sniTCPAcceptLoop(ln net.Listener, router *sniRouter) {
	defer s.wg.Done()
	for {
		conn, err := ln.Accept()
		if err != nil {
			if s.ctx.Err() != nil {
				return
			}
			if !isTemporaryAcceptError(err) {
				return
			}
			time.Sleep(50 * time.Millisecond)
			continue
		}

		s.trackTCPConn(conn, 0)
		s.wg.Add(1)
		go func(c net.Conn) {
			defer s.wg.Done()
			s.handleSNITCPConnection(c, router)
		}(conn)
	}
}

func (s *Server) handleSNITCPConnection(client net.Conn, router *sniRouter) {
	tuneL4TCPConn(client)
	defer s.untrackTCPConn(client)
	defer client.Close()

	if state := s.currentTrafficBlockState(); state.Blocked {
		return
	}

	_ = client.SetReadDeadline(s.currentTime().Add(s.currentSNIPeekTimeout()))
	reader := bufio.NewReader(client)

	var downstreamProxyInfo *proxyInfo
	if router.decodeProxyProtocol {
		info, _, err := parseProxyHeader(reader)
		if err != nil {
			return
		}
		downstreamProxyInfo = info
	}

	sni, peeked, _, err := peekClientHelloSNI(reader, maxTLSSNIPeekBytes)
	_ = client.SetReadDeadline(time.Time{})
	if err != nil {
		return
	}

	rule, ok := router.match(sni)
	if !ok {
		return
	}

	// Re-track connection and register generation session under the matched rule ID.
	startedAt := time.Now()
	if rule.ID > 0 {
		observability.DefaultBusinessMetrics().ObserveL4Start(rule.ID, "tls_sni")
	}
	outcome := "ok"
	upstreamAddr := ""
	errMsg := ""
	var bytesIn, bytesOut int64
	defer func() {
		host := sni
		if host == "" {
			host = l4ListenAddress(rule)
		}
		recordL4Access("tls_sni", rule.ID, rule.AccessLogEnabled, client.RemoteAddr(), host, upstreamAddr, outcome, errMsg, bytesIn, bytesOut, time.Since(startedAt))
	}()

	s.trackTCPConn(client, rule.ID)
	sessionHandle, err := s.registerSession(rule.ID, "tcp", l4ConnectionSession{conn: client})
	if err != nil {
		outcome = "error"
		errMsg = err.Error()
		return
	}
	if sessionHandle != nil {
		defer sessionHandle.Finish()
	}

	if state := s.currentTrafficBlockState(); state.Blocked {
		outcome = "blocked"
		errMsg = state.Reason
		return
	}

	releaseLimit, allowed := s.tryAcquireRuleConnection(rule)
	if !allowed {
		outcome = "limited"
		errMsg = "max connections exceeded"
		return
	}
	defer releaseLimit()

	if !rule.Tuning.ProxyProtocol.Decode {
		downstreamProxyInfo = nil
	}

	prefixed := newPrefixConn(client, peeked, reader)
	bufSize := 4096
	if len(peeked) > bufSize {
		bufSize = len(peeked)
	}
	downstreamSource := bufio.NewReaderSize(prefixed, bufSize)
	if len(peeked) > 0 {
		if _, peekErr := downstreamSource.Peek(len(peeked)); peekErr != nil {
			outcome = "error"
			errMsg = peekErr.Error()
			return
		}
	}

	recorder := traffic.NewL4RuleRecorder(rule.ID)
	if sessionHandle != nil {
		recorder.OnTransfer(sessionHandle.RecordTransfer)
	}
	outcome, upstreamAddr, errMsg, bytesIn, bytesOut = s.forwardTCPConnection(client, downstreamSource, downstreamProxyInfo, rule, recorder)
}
