package service

import (
	"context"
	"fmt"
	"net"
	"strings"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

const downloadRelayCapability = "panel_download_relay_v1"

// The picker, mutations and heartbeat all require a dialable endpoint on
// another node. A wildcard bind address alone cannot identify a remote relay.
func downloadRelayEndpoint(host string, port int) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	if port < 1 || port > 65535 || host == "" || strings.ContainsAny(host, "/\\@?# \t\r\n*") {
		return false
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsGlobalUnicast()
	}
	return !strings.Contains(host, ":") && strings.TrimSuffix(host, ".") != "localhost"
}

func downloadRelayEligible(listener RelayListener, agentID string) bool {
	return listener.Enabled && listener.ID > 0 && listener.ManagedByServiceID == nil &&
		listener.AgentID != "" && listener.AgentID != agentID &&
		downloadRelayEndpoint(relayListenerHost(listener), relayListenerPort(listener))
}

func (s *agentService) validateDownloadRelay(ctx context.Context, agentID string, id int) error {
	rows, err := s.store.ListRelayListeners(ctx, "")
	if err != nil {
		return err
	}
	for _, row := range rows {
		if row.ID != id || !relayListenerRowSupported(row) || !downloadRelayEligible(relayListenerFromRow(row), agentID) {
			continue
		}
		if err := authorizeReferencedResource(ctx, s.store, "relay_listener", fmt.Sprintf("%s:%d", row.AgentID, id)); err != nil {
			return err
		}
		return s.ensureAgentExists(ctx, row.AgentID)
	}
	return fmt.Errorf("%w: download relay must be an enabled, independent listener on another node with a reachable address", ErrInvalidArgument)
}

func readyDownloadRelay(listener *storage.RelayListener) *storage.RelayListener {
	if listener == nil || !listener.Enabled {
		return nil
	}
	port := listener.PublicPort
	if port == 0 {
		port = listener.ListenPort
	}
	if !downloadRelayEndpoint(listener.PublicHost, port) {
		return nil
	}
	if listener.TLSMode == "pki_mtls" && (listener.PKIIdentityState != storage.PKIIdentityStateActive ||
		listener.PKIIdentityID == "" || listener.PKICertificateID == "") {
		return nil
	}
	return listener
}

// Only newly imported endpoints may be linked. A partial archive or an ID
// collision must never redirect downloads to an unrelated existing listener.
func (s *backupService) restoreDownloadRelays(ctx context.Context, pending map[string]int, mapped map[int]int, imported map[int]struct{}) error {
	if len(pending) == 0 || len(imported) == 0 {
		return nil
	}
	rows, err := s.store.ListRelayListeners(ctx, "")
	if err != nil {
		return err
	}
	listeners := make(map[int]RelayListener, len(imported))
	for _, row := range rows {
		if _, ok := imported[row.ID]; ok {
			listeners[row.ID] = relayListenerFromRow(row)
		}
	}
	agents, err := s.store.ListAgents(ctx)
	if err != nil {
		return err
	}
	for _, agent := range agents {
		id, ok := pending[agent.ID]
		if !ok || agent.IsLocal || !downloadRelayEligible(listeners[mapped[id]], agent.ID) {
			continue
		}
		agent.DownloadRelayListenerID = mapped[id]
		if err := s.store.SaveAgent(ctx, agent); err != nil {
			return err
		}
	}
	return nil
}
