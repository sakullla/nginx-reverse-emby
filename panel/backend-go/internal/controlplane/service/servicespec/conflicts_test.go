package servicespec

import (
	"errors"
	"strings"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func port(id int, agentID, protocol, mode string, listenPort int) storage.Service {
	service := portService()
	service.ID = id
	service.EntryAgentID = agentID
	service.Entry = storage.ServiceEntryPoint{Protocol: protocol, ListenMode: mode, ListenHost: "0.0.0.0", ListenPort: listenPort}
	if mode == "proxy" {
		service.Backends = nil
	}
	return service
}

func expectConflict(t *testing.T, err error, contains string) {
	t.Helper()
	var conflict *ConflictError
	if !errors.Is(err, ErrConflict) || !errors.As(err, &conflict) || !strings.Contains(conflict.Message, contains) {
		t.Fatalf("err = %v, want conflict containing %q", err, contains)
	}
}

func TestCheckConflictsTCPUDPBidirectional(t *testing.T) {
	existingTCP := port(1, "edge-a", "tcp", "tcp", 5000)
	existingUDP := port(2, "edge-a", "udp", "tcp", 6000)
	existingDual := port(3, "edge-a", storage.ServiceProtocolTCPUDP, "tcp", 7000)
	existingDual.Entry.ListenPortEnd = 7010
	existingDual.State.SecondaryEntryID = 4

	others := []storage.Service{existingTCP, existingUDP, existingDual}

	// Candidate tcp_udp colliding with existing TCP port.
	candTCP := port(10, "edge-a", storage.ServiceProtocolTCPUDP, "tcp", 5000)
	expectConflict(t, CheckConflicts(candTCP, others, nil), "tcp:0.0.0.0:5000")

	// Candidate tcp_udp colliding with existing UDP port.
	candUDP := port(11, "edge-a", storage.ServiceProtocolTCPUDP, "tcp", 6000)
	expectConflict(t, CheckConflicts(candUDP, others, nil), "udp:0.0.0.0:6000")

	// Existing tcp_udp blocks new TCP in its range.
	newTCP := port(12, "edge-a", "tcp", "tcp", 7005)
	expectConflict(t, CheckConflicts(newTCP, others, nil), "conflicts with service #3")

	// Existing tcp_udp blocks new UDP in its range.
	newUDP := port(13, "edge-a", "udp", "tcp", 7005)
	expectConflict(t, CheckConflicts(newUDP, others, nil), "conflicts with service #3")

	// Candidate tcp_udp on port 8443 collides with QUIC (UDP) relay listener.
	quicListener := storage.RelayListenerRow{
		ID: 99, AgentID: "edge-a", Enabled: true, ListenHost: "0.0.0.0", ListenPort: 8443, TransportMode: "quic",
	}
	candQuic := port(14, "edge-a", storage.ServiceProtocolTCPUDP, "tcp", 8443)
	expectConflict(t, CheckConflicts(candQuic, others, []storage.RelayListenerRow{quicListener}), "relay listener 99")

	// Non-overlapping tcp_udp succeeds.
	okDual := port(15, "edge-a", storage.ServiceProtocolTCPUDP, "tcp", 9000)
	if err := CheckConflicts(okDual, others, []storage.RelayListenerRow{quicListener}); err != nil {
		t.Fatalf("non-overlapping tcp_udp failed conflict check: %v", err)
	}
}
