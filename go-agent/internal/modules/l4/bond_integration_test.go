//go:build integration

package l4

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/ingress"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	nrehttp "github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/http"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/relay"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/relay/bond"
)

func TestIntegrationBondHTTPAndL4SingleBusinessConnection(t *testing.T) {
	cert := mustIssueL4RelayCertificate(t, "relay.internal.test")
	provider := &relayAdmissionMaterial{certificate: cert}
	certID := 51
	l := model.RelayListener{ID: 51, Enabled: true, Name: "bond", AgentID: "agent", ListenHost: "127.0.0.1", ListenPort: pickFreeTCPPort(t), CertificateID: &certID, TLSMode: "pin_only", PinSet: []model.RelayPin{{Type: "sha256", Value: mustL4RelaySPKIPin(t, cert)}}, TransportMode: "tls_tcp", RelayAcceleration: true}
	r, err := relay.Start(t.Context(), []relay.Listener{l}, provider)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	physical, nLanes := relayAdmissionTCPListener(t, net.JoinHostPort("127.0.0.1", strconv.Itoa(l.ListenPort)))
	host, port, err := net.SplitHostPort(physical)
	if err != nil {
		t.Fatal(err)
	}
	l.PublicHost, l.PublicPort = host, mustRelayAdmissionPort(t, port)
	listeners := []model.RelayListener{l}
	payload := bytes.Repeat([]byte("ordered across both sockets"), 4096)
	t.Run("HTTP rule", func(t *testing.T) {
		var calls atomic.Int32
		origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { calls.Add(1); _, _ = w.Write(payload) }))
		defer origin.Close()
		url := fmt.Sprintf("http://127.0.0.1:%d", pickFreeTCPPort(t))
		rule := model.HTTPRule{ID: 7, Enabled: true, FrontendURL: url, Backends: []model.HTTPBackend{{URL: origin.URL}}, RelayLayers: [][]int{{l.ID}}}
		run, err := nrehttp.Start(t.Context(), []model.HTTPRule{rule}, listeners, nrehttp.Providers{Relay: provider})
		if err != nil {
			t.Fatal(err)
		}
		defer run.Close()
		before := nLanes.Load()
		client := http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
		response, err := client.Get(url)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		got, err := io.ReadAll(response.Body)
		waitBondConnections(t, bond.MaxLanes, func() int { return int(nLanes.Load() - before) })
		if err != nil || !bytes.Equal(got, payload) || calls.Load() != 1 || nLanes.Load()-before != bond.MaxLanes {
			t.Fatalf("HTTP got %d bytes, origin=%d, lanes=%d, err=%v", len(got), calls.Load(), nLanes.Load()-before, err)
		}
	})
	t.Run("L4 rule", func(t *testing.T) {
		origin, accepts := relayAdmissionTCPListener(t, "")
		host, port, err := net.SplitHostPort(origin)
		if err != nil {
			t.Fatal(err)
		}
		frontPort := pickFreeTCPPort(t)
		rule := model.L4Rule{ID: 8, Protocol: "tcp", ListenHost: "127.0.0.1", ListenPort: frontPort, Backends: []model.L4Backend{{Host: host, Port: mustRelayAdmissionPort(t, port)}}, RelayLayers: [][]int{{l.ID}}}
		run, err := NewServer(t.Context(), []model.L4Rule{rule}, listeners, provider)
		if err != nil {
			t.Fatal(err)
		}
		defer run.Close()
		before := nLanes.Load()
		conn, err := net.DialTimeout("tcp4", fmt.Sprintf("127.0.0.1:%d", frontPort), time.Second)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		if err := conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
			t.Fatal(err)
		}
		if _, err := conn.Write(payload); err != nil {
			t.Fatal(err)
		}
		if err := conn.(*net.TCPConn).CloseWrite(); err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(conn)
		waitBondConnections(t, bond.MaxLanes, func() int { return int(nLanes.Load() - before) })
		if err != nil || !bytes.Equal(got, payload) || accepts.Load() != 1 || nLanes.Load()-before != bond.MaxLanes {
			t.Fatalf("L4 got %d bytes, accepts=%d, lanes=%d, err=%v", len(got), accepts.Load(), nLanes.Load()-before, err)
		}
	})
}

// A physical TCP forwarder lets the test reset every lane of one selected
// segment without touching the media origin or either relay process.
// Additional lanes connect asynchronously, after the first lane can carry data.
func waitBondConnections(t *testing.T, want int, count func() int) {
	t.Helper()
	for until := time.Now().Add(3 * time.Second); count() < want && time.Now().Before(until); {
		time.Sleep(10 * time.Millisecond)
	}
	if got := count(); got != want {
		t.Fatalf("physical connections=%d, want %d", got, want)
	}
}

func bondFaultSegment(t *testing.T, target string) (int, func(int) int) {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var sockets []net.Conn
	acceptDone := make(chan struct{})
	var workers sync.WaitGroup
	go func() {
		defer close(acceptDone)
		for {
			client, err := ln.Accept()
			if err != nil {
				return
			}
			upstream, err := net.DialTimeout("tcp4", target, time.Second)
			if err != nil {
				_ = client.Close()
				continue
			}
			mu.Lock()
			sockets = append(sockets, client, upstream)
			mu.Unlock()
			workers.Add(1)
			go func() {
				defer workers.Done()
				defer upstream.Close()
				defer client.Close()
				done := make(chan struct{})
				go func() { _, _ = io.Copy(upstream, client); _ = upstream.(*net.TCPConn).CloseWrite(); close(done) }()
				_, _ = io.Copy(client, upstream)
				_ = client.(*net.TCPConn).CloseWrite()
				<-done
			}()
		}
	}()
	cut := func(want int) int {
		if want > 0 {
			waitBondConnections(t, want, func() int { mu.Lock(); defer mu.Unlock(); return len(sockets) / 2 })
		}
		mu.Lock()
		defer mu.Unlock()
		for _, c := range sockets {
			_ = c.(*net.TCPConn).SetLinger(0)
			_ = c.Close()
		}
		return len(sockets) / 2
	}
	t.Cleanup(func() { _ = ln.Close(); <-acceptDone; cut(0); workers.Wait() })
	return ln.Addr().(*net.TCPAddr).Port, cut
}

func TestIntegrationGenerationBondFailureAndHalfClose(t *testing.T) {
	for _, tc := range []struct {
		name         string
		segments     []bool
		cut, clean   bool
		ordinaryQUIC bool
	}{
		{"source-reset-direct-bond", []bool{true}, false, false, false},
		{"source-reset-bond-to-mux", []bool{true, false}, false, false, false},
		{"source-reset-mux-to-bond", []bool{false, true}, false, false, false},
		{"all-bond-lanes-lost-behind-mux", []bool{false, true}, true, false, false},
		{"ordinary-tunnel-lost-behind-bond", []bool{true, false}, true, false, false},
		{"client-half-close-mixed", []bool{false, true}, false, true, false},
		{"source-reset-over-ordinary-quic", []bool{false, true}, false, false, true},
		{"source-reset-from-ordinary-quic", []bool{true, false}, false, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Exercise peers offering MPTCP as well as ordinary TCP. In
			// particular, Linux must not turn a last-subflow RST into EOF.
			var originListen net.ListenConfig
			originListen.SetMultipathTCP(true)
			origin, err := originListen.Listen(t.Context(), "tcp4", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer origin.Close()
			release := make(chan struct{})
			var once sync.Once
			resume := func() { once.Do(func() { close(release) }) }
			defer resume()
			go func() {
				c, err := origin.Accept()
				if err != nil {
					return
				}
				defer c.Close()
				if tc.clean {
					b, err := io.ReadAll(c)
					if err == nil && string(b) == "request" {
						_, _ = c.Write([]byte("after FIN"))
					}
					return
				}
				_, _ = c.Write([]byte("first"))
				<-release
				_ = c.(*net.TCPConn).SetLinger(0)
			}()
			cert := mustIssueL4RelayCertificate(t, "bond.test")
			p := &relayAdmissionMaterial{certificate: cert}
			var listeners []model.RelayListener
			var layers [][]int
			var cut func(int) int
			for i, enabled := range tc.segments {
				id := 55 + i
				port := pickFreeTCPPort(t)
				mode := relay.ListenerTransportModeTLSTCP
				if tc.ordinaryQUIC && !enabled {
					mode = relay.ListenerTransportModeQUIC
					port = pickFreeUDPPort(t)
				}
				l := model.RelayListener{ID: id, AgentID: "edge", Name: "relay", ListenHost: "127.0.0.1", ListenPort: port, PublicHost: "127.0.0.1", PublicPort: port, Enabled: true, CertificateID: &id, TLSMode: "pin_only", PinSet: []model.RelayPin{{Type: "sha256", Value: mustL4RelaySPKIPin(t, cert)}}, TransportMode: mode, RelayAcceleration: enabled}
				if tc.cut && i == len(tc.segments)-1 {
					l.PublicPort, cut = bondFaultSegment(t, fmt.Sprintf("127.0.0.1:%d", port))
				}
				listeners = append(listeners, l)
				layers = append(layers, []int{id})
			}
			server, err := relay.Start(t.Context(), listeners, p)
			if err != nil {
				t.Fatal(err)
			}
			defer server.Close()
			frontPort := pickFreeTCPPort(t)
			rule := l4GenerationSnapshot(1, "tcp", frontPort, origin.Addr().(*net.TCPAddr).Port).L4Rules[0]
			rule.RelayLayers = layers
			manager := newL4IngressManager()
			front, err := newServerWithOptions(t.Context(), []model.L4Rule{rule}, listeners, p, serverOptions{generationID: "active", ingress: manager})
			if err != nil {
				t.Fatal(err)
			}
			defer front.Close()
			lease := front.ingressLeases[0]
			lease.binding.stream.SetSelector(func() *ingress.StreamEndpoint { return lease.stream })
			dialer := net.Dialer{Timeout: time.Second}
			dialer.SetMultipathTCP(true)
			c, err := dialer.DialContext(t.Context(), "tcp4", fmt.Sprintf("127.0.0.1:%d", frontPort))
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			_ = c.SetDeadline(time.Now().Add(4 * time.Second))
			if _, err := c.Write([]byte("request")); err != nil {
				t.Fatal(err)
			}
			if tc.clean {
				if err := c.(*net.TCPConn).CloseWrite(); err != nil {
					t.Fatal(err)
				}
				tail, err := io.ReadAll(c)
				if err != nil || string(tail) != "after FIN" {
					t.Fatalf("half-close response %q, %v", tail, err)
				}
				return
			}
			var prefix [5]byte
			if _, err := io.ReadFull(c, prefix[:]); err != nil || string(prefix[:]) != "first" {
				t.Fatalf("prefix %q, %v", prefix, err)
			}
			if cut != nil {
				want := 1
				if tc.segments[len(tc.segments)-1] {
					want = bond.MaxLanes
				}
				if n := cut(want); n != want {
					t.Fatalf("cut %d connections, want %d", n, want)
				}
			} else {
				resume()
			}
			tail, err := io.ReadAll(c)
			if err == nil || errors.Is(err, os.ErrDeadlineExceeded) || len(tail) != 0 {
				t.Fatalf("expected immediate abnormal termination after prefix; got %q, %v", tail, err)
			}
		})
	}
}
