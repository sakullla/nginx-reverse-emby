//go:build linux && integration

package l4

import (
	"context"
	"fmt"
	"io"
	"net"
	"strconv"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/ingress"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/module"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/certs"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/relay"
)

func TestIntegrationBondReconfiguresOnlySelectedLinuxPort(t *testing.T) {
	t.Setenv("GODEBUG", "multipathtcp=1")
	target, _ := relayAdmissionTCPListener(t, "")
	_, text, err := net.SplitHostPort(target)
	if err != nil {
		t.Fatal(err)
	}
	backendPort := mustRelayAdmissionPort(t, text)
	certificate := mustIssueL4RelayCertificate(t, "edge.test")
	id := 55
	relayPort := pickFreeTCPPort(t)
	listener := model.RelayListener{ID: id, AgentID: "other", Enabled: true, Name: "other", ListenHost: "127.0.0.1", ListenPort: relayPort, PublicHost: "127.0.0.1", PublicPort: relayPort, CertificateID: &id, TLSMode: "pin_only", PinSet: []model.RelayPin{{Type: "sha256", Value: mustL4RelaySPKIPin(t, certificate)}}, TransportMode: "tls_tcp", RelayAcceleration: true}
	remote, err := relay.Start(t.Context(), []relay.Listener{listener}, &relayAdmissionMaterial{certificate: certificate})
	if err != nil {
		t.Fatal(err)
	}
	defer remote.Close()
	registry := module.NewRegistry()
	certificates, err := certs.NewManagedGenerationModule(t.TempDir(), registry)
	if err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(certificates); err != nil {
		t.Fatal(err)
	}
	owner := NewModule(Config{GenerationSelector: registry, SessionRegistrar: l4GenerationNoopRegistrar{}, ExternalDrainLifecycle: true})
	if err := registry.Register(owner); err != nil {
		t.Fatal(err)
	}
	owner.SetProcessStreamRegistry(ingress.NewProcessStreamRegistry())

	frontend, unchanged := pickFreeTCPPort(t), pickFreeTCPPort(t)
	snapshot := func(rev int64, active bool) model.Snapshot {
		s := l4GenerationSnapshot(rev, "tcp", frontend, backendPort)
		second := s.L4Rules[0]
		second.ID++
		second.ListenPort = unchanged
		s.L4Rules = append(s.L4Rules, second)
		s.RelayListeners = []model.RelayListener{listener}
		if active {
			s.L4Rules[0].RelayLayers = [][]int{{id}}
		}
		return s
	}
	prepare := func(a, b model.Snapshot) module.PreparedGeneration {
		c := prepareL4GenerationCandidate(t, registry, a, b)
		if err := c.(interface{ PreparePublication(context.Context) error }).PreparePublication(t.Context()); err != nil {
			_ = c.Destroy(t.Context())
			t.Fatal(err)
		}
		return c
	}
	dial := func(port int) *net.TCPConn {
		var dialer net.Dialer
		dialer.SetMultipathTCP(true)
		c, err := dialer.DialContext(t.Context(), "tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		return c.(*net.TCPConn)
	}
	mode := func(c *net.TCPConn) bool {
		ok, err := c.MultipathTCP()
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	exchange := func(c *net.TCPConn) {
		t.Helper()
		_ = c.SetDeadline(time.Now().Add(3 * time.Second))
		if _, err := fmt.Fprint(c, "ok"); err != nil {
			t.Fatal(err)
		}
		var b [2]byte
		if _, err := io.ReadFull(c, b[:]); err != nil || string(b[:]) != "ok" {
			t.Fatalf("exchange %q, %v", b, err)
		}
	}
	base := snapshot(1, false)
	first, _ := prepare(model.Snapshot{}, base).Publish()
	defer first.Destroy(t.Context())
	defaultMode := mode(dial(backendPort))
	old := dial(frontend)
	exchange(old)
	if mode(old) != defaultMode {
		t.Fatal("ordinary rule changed the system socket default")
	}
	on := snapshot(2, true)
	failed := prepare(base, on)
	exchange(old)
	if err := failed.Destroy(t.Context()); err != nil {
		t.Fatal(err)
	}
	if mode(dial(frontend)) != defaultMode {
		t.Fatal("discarded candidate changed active listener")
	}
	second, _ := prepare(base, on).Publish()
	defer second.Destroy(t.Context())
	fresh := dial(frontend)
	exchange(fresh)
	exchange(old)
	if mode(fresh) || mode(dial(unchanged)) != defaultMode {
		t.Fatal("single-open must affect only the selected port")
	}
	third, _ := prepare(on, snapshot(3, false)).Publish()
	defer third.Destroy(t.Context())
	restored := dial(frontend)
	exchange(restored)
	exchange(fresh)
	if mode(restored) != defaultMode || mode(dial(unchanged)) != defaultMode {
		t.Fatal("turning off acceleration failed to restore default")
	}
}
