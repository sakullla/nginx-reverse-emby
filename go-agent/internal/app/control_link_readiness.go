package app

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	modulechannel "github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/channel"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/relay"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/relay/relayplan"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/relay/relayroute"
	pluginrpc "github.com/sakullla/nginx-reverse-emby/go-agent/internal/plugins/rpc"
	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/pkicrypto"
)

type relayMigrationReadiness struct {
	relay.StrictTransportProof
	Blocker string `json:"blocker,omitempty"`
}

// ControlMigrationReadiness measures the links required by the Agent's active
// runtime and any transit Relay edges projected by the authenticated master.
func (a *App) ControlMigrationReadiness(ctx context.Context, extraListeners ...model.RelayListener) (model.AgentControlMigrationReport, error) {
	var report model.AgentControlMigrationReport
	if a == nil || a.pkiStore == nil || a.runtime == nil {
		return report, errors.New("Agent runtime readiness is unavailable")
	}
	a.controlLinksMu.RLock()
	defer a.controlLinksMu.RUnlock()
	security, err := a.pkiStore.LoadSecuritySnapshot()
	if err != nil {
		return report, err
	}
	credential, err := a.pkiStore.LoadActiveCredential(remoteAgentPKIStorageIdentity)
	if err != nil {
		return report, err
	}
	if err := validateRemoteAgentCredentialOwner(credential, security, a.cfg.AgentID); err != nil {
		return report, err
	}
	identity, _ := a.runtime.ActiveGenerationIdentity()
	snapshot := a.runtime.ActiveSnapshot()
	generation, err := migrationGeneration(identity.ID, snapshot)
	if err != nil {
		return report, err
	}
	report = model.AgentControlMigrationReport{
		Version: pkicrypto.ControlMigrationVersion, Carrier: pkicrypto.ControlMigrationCarrierPOST,
		Mode: a.controlTransportMode(), Generation: generation, PKIDomainID: security.Snapshot.PKIDomainID,
		PKIEpoch: security.Snapshot.PKIEpoch, SecurityRevision: security.Snapshot.SecurityRevision,
		SignerGeneration: security.Snapshot.SignerGeneration, CertificateID: credential.Manifest.Credential.CertificateID,
		CAGeneration: credential.Manifest.Credential.CAGeneration,
	}
	if report.CAGeneration != report.SignerGeneration {
		return report, errors.New("Agent credential has not reached the active CA generation")
	}
	listeners, targets := requiredMigrationRelayListeners(snapshot, extraListeners)
	relayReadiness := make([]relayMigrationReadiness, 0, len(targets))
	for _, id := range targets {
		listener, found := listeners[id]
		transport := strings.TrimSpace(listener.TransportMode)
		if transport == "" {
			transport = relay.ListenerTransportModeTLSTCP
		}
		item := relayMigrationReadiness{StrictTransportProof: relay.StrictTransportProof{
			ListenerID: id, ListenerRevision: listener.Revision, Transport: transport,
		}}
		if !found {
			item.Blocker = "Relay listener is missing from the applied snapshot"
		}
		relayReadiness = append(relayReadiness, item)
		if transport == relay.ListenerTransportModeQUIC && listener.AllowTransportFallback {
			item.Transport = relay.ListenerTransportModeTLSTCP
			relayReadiness = append(relayReadiness, item)
		}
	}

	channels := make([]modulechannel.StrictSessionReadiness, 0)
	rpcs := make([]pluginrpc.StrictRPCReadiness, 0)
	var channelErr, rpcErr error
	var group sync.WaitGroup
	if a.channelManager != nil {
		group.Go(func() {
			channels, channelErr = a.channelManager.StrictReadiness(ctx, generation)
		})
	}
	if a.rpcHost != nil {
		group.Go(func() {
			rpcs, rpcErr = a.rpcHost.StrictRPCReadiness(ctx, generation, report.SecurityRevision)
		})
	}
	probeJobs := make(chan int)
	for range min(4, len(relayReadiness)) {
		group.Go(func() {
			for index := range probeJobs {
				item := &relayReadiness[index]
				listener := listeners[item.ListenerID]
				host, port := model.RelayListenerDialEndpoint(listener)
				serverName := strings.TrimSpace(listener.PublicHost)
				if serverName == "" {
					serverName = host
				}
				hop := relay.Hop{Address: net.JoinHostPort(host, strconv.Itoa(port)), ServerName: serverName, Listener: listener}
				probeCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
				proof, err := relay.ProbeStrictTransport(probeCtx, hop, item.Transport, generation, a.relayTunnelCredentials,
					relay.DialOptions{OutboundProxyURL: snapshot.AgentConfig.OutboundProxyURL})
				cancel()
				if err != nil {
					item.Blocker = err.Error()
					continue
				}
				item.StrictTransportProof = proof
			}
		})
	}
	for index := range relayReadiness {
		if relayReadiness[index].Blocker == "" {
			probeJobs <- index
		}
	}
	close(probeJobs)
	group.Wait()

	current, _ := a.runtime.ActiveGenerationIdentity()
	if identity != current {
		return report, errors.New("active runtime generation changed during migration probes")
	}
	after, err := a.pkiStore.LoadSecuritySnapshot()
	if err != nil || after.Hash != security.Hash {
		return report, errors.Join(err, errors.New("Agent security snapshot changed during migration probes"))
	}
	active, err := a.pkiStore.LoadActiveCredential(remoteAgentPKIStorageIdentity)
	if err != nil || active.Manifest.Credential.CertificateID != report.CertificateID {
		return report, errors.Join(err, errors.New("Agent credential changed during migration probes"))
	}
	report.Relay, _ = json.Marshal(relayReadiness)
	if channelErr == nil {
		if channels == nil {
			channels = []modulechannel.StrictSessionReadiness{}
		}
		report.Channel, _ = json.Marshal(channels)
	}
	if rpcErr == nil {
		if rpcs == nil {
			rpcs = []pluginrpc.StrictRPCReadiness{}
		}
		report.RPC, _ = json.Marshal(rpcs)
	}
	return report, errors.Join(ctx.Err(), channelErr, rpcErr)
}

func (a *App) controlTransportMode() pkicrypto.TransportMode {
	if a.controlTransportPolicy != nil {
		return a.controlTransportPolicy.Mode()
	}
	return a.cfg.ControlTransportMode
}

func (a *App) migrationGeneration() string {
	identity, _ := a.runtime.ActiveGenerationIdentity()
	if identity.ID != "" {
		return identity.ID
	}
	generation, _ := migrationGeneration("", a.runtime.ActiveSnapshot())
	return generation
}

func migrationGeneration(id string, snapshot model.Snapshot) (string, error) {
	if id != "" {
		return id, nil
	}
	if snapshot.Revision != 0 || len(snapshot.Rules)+len(snapshot.L4Rules)+len(snapshot.PluginGenerations) != 0 {
		return "", errors.New("Agent has no published runtime generation")
	}
	return "0", nil
}

func requiredMigrationRelayListeners(snapshot model.Snapshot, extra []model.RelayListener) (map[int]model.RelayListener, []int) {
	listeners := relayroute.ListenerMap(snapshot.RelayListeners)
	required := make(map[int]struct{})
	addFirstLayer := func(layers [][]int) {
		if normalized := relayplan.NormalizeLayers(nil, layers); len(normalized) != 0 {
			for _, id := range normalized[0] {
				required[id] = struct{}{}
			}
		}
	}
	for _, rule := range snapshot.Rules {
		if rule.Enabled {
			addFirstLayer(rule.RelayLayers)
		}
	}
	for _, rule := range snapshot.L4Rules {
		if rule.Enabled {
			addFirstLayer(rule.RelayLayers)
		}
	}
	for _, listener := range extra {
		listeners[listener.ID] = listener
		required[listener.ID] = struct{}{}
	}
	ids := make([]int, 0, len(required))
	for id := range required {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return listeners, ids
}

// ActivateStrictControlMigration applies the durable strict floor to the
// running controlled links. An unfinished process handoff can be retried.
func (a *App) ActivateStrictControlMigration(ctx context.Context) error {
	if a == nil || a.controlTransportPolicy == nil || a.controlTransportPolicy.Mode() != pkicrypto.TransportStrict {
		return errors.New("Agent strict transport has not been committed")
	}
	a.controlLinksMu.RLock()
	defer a.controlLinksMu.RUnlock()
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	var relayErr error
	if relayModule := a.bindRelayTunnelCredentialProvider(); relayModule != nil {
		relayErr = relayModule.ReconcileTunnelSecurity(ctx)
		if relayErr != nil {
			relayErr = errors.Join(relayErr, relayModule.FenceTunnelListeners(ctx, nil, relayErr.Error()))
		}
	}
	if a.rpcHost == nil {
		return relayErr
	}
	return errors.Join(relayErr, a.rpcHost.ActivateStrictRPC(ctx))
}
