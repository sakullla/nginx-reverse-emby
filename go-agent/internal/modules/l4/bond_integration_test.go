//go:build integration

package l4

import (
	"bytes"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	nrehttp "github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/http"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/relay"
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
		if err != nil || !bytes.Equal(got, payload) || calls.Load() != 1 || nLanes.Load()-before != 2 {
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
		if err != nil || !bytes.Equal(got, payload) || accepts.Load() != 1 || nLanes.Load()-before != 2 {
			t.Fatalf("L4 got %d bytes, accepts=%d, lanes=%d, err=%v", len(got), accepts.Load(), nLanes.Load()-before, err)
		}
	})
}
