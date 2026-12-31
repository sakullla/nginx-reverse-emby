//go:build integration

package l4

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"strconv"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/generation"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/module"
)

func TestIntegrationL4GenerationTCPPublishPinsExistingConnection(t *testing.T) {
	t.Parallel()
	oldBackend := startL4GenerationTCPBackend(t, "old")
	newBackend := startL4GenerationTCPBackend(t, "new")
	frontendPort := pickFreeTCPPort(t)
	first := l4GenerationSnapshot(1, "tcp", frontendPort, oldBackend)
	second := l4GenerationSnapshot(2, "tcp", frontendPort, newBackend)

	registry := module.NewRegistry()
	mod := NewModule(Config{
		GenerationSelector:     registry,
		SessionRegistrar:       l4GenerationNoopRegistrar{},
		ExternalDrainLifecycle: true,
	})
	if err := registry.Register(mod); err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	firstCandidate := prepareL4GenerationCandidate(t, registry, model.Snapshot{}, first)
	if _, err := l4GenerationTCPExchange(frontendPort, "before-publish"); err == nil {
		t.Fatal("candidate accepted TCP traffic before publication")
	}
	firstView, _ := firstCandidate.Publish()
	defer firstView.Destroy(context.Background())

	oldConn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(frontendPort)), time.Second)
	if err != nil {
		t.Fatalf("dial first generation: %v", err)
	}
	defer oldConn.Close()
	if got, err := l4GenerationTCPExchangeConn(oldConn, "one"); err != nil || got != "old:one" {
		t.Fatalf("first exchange = %q, %v", got, err)
	}

	secondCandidate := prepareL4GenerationCandidate(t, registry, first, second)
	if got, err := l4GenerationTCPExchange(frontendPort, "candidate"); err != nil || got != "old:candidate" {
		t.Fatalf("unpublished candidate changed active TCP route: %q, %v", got, err)
	}
	secondView, retired := secondCandidate.Publish()
	defer secondView.Destroy(context.Background())
	if retired != firstView {
		t.Fatal("second publication did not retire the first generation")
	}

	if got, err := l4GenerationTCPExchangeConn(oldConn, "two"); err != nil || got != "old:two" {
		t.Fatalf("existing connection moved generations: %q, %v", got, err)
	}
	if got, err := l4GenerationTCPExchange(frontendPort, "fresh"); err != nil || got != "new:fresh" {
		t.Fatalf("new connection did not use active generation: %q, %v", got, err)
	}
}

func TestIntegrationL4GenerationUDPTuplePinsAndReselectsAfterIdle(t *testing.T) {
	t.Parallel()
	oldBackend := startL4GenerationUDPBackend(t, "old")
	newBackend := startL4GenerationUDPBackend(t, "new")
	frontendPort := pickFreeUDPPort(t)
	first := l4GenerationSnapshot(1, "udp", frontendPort, oldBackend)
	second := l4GenerationSnapshot(2, "udp", frontendPort, newBackend)

	registry := module.NewRegistry()
	mod := NewModule(Config{
		GenerationSelector:     registry,
		SessionRegistrar:       l4GenerationNoopRegistrar{},
		ExternalDrainLifecycle: true,
	})
	if err := registry.Register(mod); err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	firstCandidate := prepareL4GenerationCandidate(t, registry, model.Snapshot{}, first)
	firstView, _ := firstCandidate.Publish()
	defer firstView.Destroy(context.Background())
	firstSource := l4GenerationSource(t, firstView)
	firstSource.server.setUDPTimeoutsForTest(0, 15*time.Millisecond)

	frontend := &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: frontendPort}
	oldTuple, err := net.DialUDP("udp", nil, frontend)
	if err != nil {
		t.Fatalf("DialUDP(old tuple): %v", err)
	}
	defer oldTuple.Close()
	if got, err := l4GenerationUDPExchange(oldTuple, "one"); err != nil || got != "old:one" {
		t.Fatalf("first UDP exchange = %q, %v", got, err)
	}

	secondCandidate := prepareL4GenerationCandidate(t, registry, first, second)
	secondView, retired := secondCandidate.Publish()
	defer secondView.Destroy(context.Background())
	if retired != firstView {
		t.Fatal("second publication did not retire the first generation")
	}
	if got, err := l4GenerationUDPExchange(oldTuple, "two"); err != nil || got != "old:two" {
		t.Fatalf("existing UDP tuple moved generations: %q, %v", got, err)
	}

	newTuple, err := net.DialUDP("udp", nil, frontend)
	if err != nil {
		t.Fatalf("DialUDP(new tuple): %v", err)
	}
	defer newTuple.Close()
	if got, err := l4GenerationUDPExchange(newTuple, "fresh"); err != nil || got != "new:fresh" {
		t.Fatalf("new UDP tuple did not use active generation: %q, %v", got, err)
	}

	deadline := time.Now().Add(3 * time.Second)
	for {
		remaining := firstSource.server.udpSessionCount()
		if remaining == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("old UDP generation retained %d idle sessions", remaining)
		}
		time.Sleep(time.Millisecond)
	}
	if got, err := l4GenerationUDPExchange(oldTuple, "reselected"); err != nil || got != "new:reselected" {
		t.Fatalf("released UDP tuple did not reselect active generation: %q, %v", got, err)
	}
}

type l4GenerationNoopRegistrar struct{}

func (l4GenerationNoopRegistrar) RegisterSession(string, generation.EntityKey, string, generation.Session) (*generation.SessionHandle, error) {
	return nil, nil
}

func prepareL4GenerationCandidate(t *testing.T, registry *module.Registry, previous, next model.Snapshot) module.PreparedGeneration {
	t.Helper()
	generationContext, err := module.NewGenerationContext(previous, next)
	if err != nil {
		t.Fatalf("NewGenerationContext() error = %v", err)
	}
	candidate, err := registry.PrepareGeneration(context.Background(), generationContext)
	if err != nil {
		t.Fatalf("PrepareGeneration() error = %v", err)
	}
	if err := candidate.Ready(context.Background()); err != nil {
		_ = candidate.Destroy(context.Background())
		t.Fatalf("Ready() error = %v", err)
	}
	return candidate
}

func l4GenerationSnapshot(revision int64, protocol string, frontendPort, backendPort int) model.Snapshot {
	return model.Snapshot{Revision: revision, L4Rules: []model.L4Rule{{
		ID:         1,
		Enabled:    true,
		Protocol:   protocol,
		ListenHost: "127.0.0.1",
		ListenPort: frontendPort,
		Backends:   []model.L4Backend{{Host: "127.0.0.1", Port: backendPort}},
	}}}
}

func startL4GenerationTCPBackend(t *testing.T, label string) int {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen(TCP backend): %v", err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func(connection net.Conn) {
				defer connection.Close()
				reader := bufio.NewReader(connection)
				for {
					line, err := reader.ReadString('\n')
					if err != nil {
						return
					}
					_, _ = fmt.Fprintf(connection, "%s:%s", label, line)
				}
			}(conn)
		}
	}()
	return listener.Addr().(*net.TCPAddr).Port
}

func startL4GenerationUDPBackend(t *testing.T, label string) int {
	t.Helper()
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1")})
	if err != nil {
		t.Fatalf("ListenUDP(backend): %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	go func() {
		buffer := make([]byte, 64*1024)
		for {
			n, peer, err := conn.ReadFromUDP(buffer)
			if err != nil {
				return
			}
			payload := append([]byte(label+":"), buffer[:n]...)
			_, _ = conn.WriteToUDP(payload, peer)
		}
	}()
	return conn.LocalAddr().(*net.UDPAddr).Port
}

func l4GenerationTCPExchange(port int, payload string) (string, error) {
	conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), 500*time.Millisecond)
	if err != nil {
		return "", err
	}
	defer conn.Close()
	return l4GenerationTCPExchangeConn(conn, payload)
}

func l4GenerationTCPExchangeConn(conn net.Conn, payload string) (string, error) {
	if err := conn.SetDeadline(time.Now().Add(time.Second)); err != nil {
		return "", err
	}
	if _, err := io.WriteString(conn, payload+"\n"); err != nil {
		return "", err
	}
	line, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		return "", err
	}
	return line[:len(line)-1], nil
}

func l4GenerationUDPExchange(conn *net.UDPConn, payload string) (string, error) {
	if err := conn.SetDeadline(time.Now().Add(time.Second)); err != nil {
		return "", err
	}
	if _, err := conn.Write([]byte(payload)); err != nil {
		return "", err
	}
	buffer := make([]byte, 1024)
	n, err := conn.Read(buffer)
	if err != nil {
		return "", err
	}
	return string(buffer[:n]), nil
}

func l4GenerationSource(t *testing.T, view *module.GenerationView) l4DiagnosticsSource {
	t.Helper()
	provider, ok := view.Resolve(module.ProviderDiagnosticsL4Source)
	if !ok {
		t.Fatal("generation view has no L4 diagnostics provider")
	}
	source, ok := provider.(l4DiagnosticsSource)
	if !ok || source.server == nil {
		t.Fatalf("L4 diagnostics provider = %T", provider)
	}
	return source
}
