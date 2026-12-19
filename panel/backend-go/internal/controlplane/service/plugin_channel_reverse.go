package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/pluginhost"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

// pluginHostChannelMaxRelayHops bounds the optional relay chain a reverse
// channel session may dial through.
const pluginHostChannelMaxRelayHops = 32

// pluginHostChannelListenerProjector attaches canonical tunnel PKI references
// to relay listener projections before they reach an agent.
type pluginHostChannelListenerProjector func(context.Context, string, []storage.RelayListener) ([]storage.RelayListener, error)

type pluginHostChannelAgentLookupStore interface {
	ListAgents(context.Context) ([]storage.AgentRow, error)
}

type pluginHostChannelListenerStore interface {
	ListRelayListeners(context.Context, string) ([]storage.RelayListenerRow, error)
}

func (manager *PluginCapabilityManager) pluginHostChannelAgentRow(ctx context.Context, agentID string) (storage.AgentRow, error) {
	store, ok := manager.store.(pluginHostChannelAgentLookupStore)
	if !ok {
		return storage.AgentRow{}, errPluginHostUnavailable
	}
	rows, err := store.ListAgents(ctx)
	if err != nil {
		return storage.AgentRow{}, err
	}
	for _, row := range rows {
		if row.ID == agentID {
			return row, nil
		}
	}
	return storage.AgentRow{}, errPluginHostInvalid
}

func (manager *PluginCapabilityManager) pluginHostChannelAgentHasCapability(row storage.AgentRow, want string) bool {
	caps := parseStringArray(row.CapabilitiesJSON)
	if len(caps) == 0 && strings.TrimSpace(row.CapabilitiesJSON) == "" &&
		manager != nil && manager.plugins != nil && manager.plugins.cfg.EnableLocalAgent &&
		strings.TrimSpace(row.ID) == strings.TrimSpace(manager.plugins.cfg.LocalAgentID) {
		caps = defaultLocalCapabilities
	}
	for _, capName := range caps {
		if strings.EqualFold(strings.TrimSpace(capName), want) {
			return true
		}
	}
	return false
}

func (manager *PluginCapabilityManager) pluginHostChannelReverse(ctx context.Context, candidate pluginhost.Candidate, raw json.RawMessage) (map[string]any, error) {
	var input pluginsdk.ChannelReverseRequest
	if decodePluginHostPayload(raw, &input) != nil || input.Validate() != nil {
		return nil, errPluginHostInvalid
	}
	sessions := pluginHostState(manager).channelTaskDispatcher()
	if sessions == nil {
		return nil, errPluginHostUnavailable
	}
	ctx = WithSystemMutationPrincipal(ctx, "plugin/"+candidate.Identity.PluginID)
	switch input.Action {
	case pluginsdk.ChannelReverseActionEnsure:
		return manager.pluginHostChannelEnsure(ctx, sessions, input)
	case pluginsdk.ChannelReverseActionStatus:
		return manager.pluginHostChannelLookup(ctx, sessions, input)
	case pluginsdk.ChannelReverseActionProbe:
		return manager.pluginHostChannelProbe(ctx, sessions, input)
	case pluginsdk.ChannelReverseActionTeardown:
		return manager.pluginHostChannelTeardown(ctx, sessions, input)
	default:
		return nil, errPluginHostInvalid
	}
}

// pluginHostChannelEnsure applies the session on both agents: the entry agent
// binds the tunnel ingress and loopback bridge first, then the exit agent
// dials out. The returned bridge endpoint is the L4 rule backend the caller
// may point at.
func (manager *PluginCapabilityManager) pluginHostChannelEnsure(ctx context.Context, sessions pluginHostChannelSessions, input pluginsdk.ChannelReverseRequest) (map[string]any, error) {
	entryID := strings.TrimSpace(input.EntryAgentID)
	exitID := strings.TrimSpace(input.ExitAgentID)
	entryRow, err := manager.pluginHostChannelAgentRow(ctx, entryID)
	if err != nil {
		return nil, err
	}
	exitRow, err := manager.pluginHostChannelAgentRow(ctx, exitID)
	if err != nil {
		return nil, err
	}
	exitSupportsV2 := manager.pluginHostChannelAgentHasCapability(exitRow, channelReverseV2Cap)
	requestedBackends := pluginHostChannelRequestedBackends(input)
	lbStrategy := strings.ToLower(strings.TrimSpace(input.LoadBalancingStrategy))
	requiresMultiBackend := len(requestedBackends) > 1 || lbStrategy != ""
	if requiresMultiBackend && !exitSupportsV2 {
		return nil, errPluginHostChannelMultiBackendUnsupported
	}
	hops, err := manager.pluginHostChannelRelayHops(ctx, input.RelayChain)
	if err != nil {
		return nil, err
	}

	sessionID := strings.TrimSpace(input.SessionRef)
	if sessionID == "" {
		sessionID = pluginHostChannelSessionID(entryID, exitID)
	} else if owners := pluginHostChannelSessionRefOwners(sessionID); len(owners) != 2 || owners[0] != entryID || owners[1] != exitID {
		// Teardown and status route by the owners encoded in the session ref,
		// so a custom ref that does not encode this session's owners would
		// create a session the caller can never release. Fail closed.
		return nil, errPluginHostInvalid
	}

	dialHost := pluginHostChannelDialHost(entryRow, exitRow)
	entryPayload := map[string]any{
		"session_id":     sessionID,
		"role":           "entry",
		"protocol":       input.Protocol,
		"entry_agent_id": entryID,
		"exit_agent_id":  exitID,
		"listen_host":    pluginHostChannelListenHost(dialHost),
	}
	entryStatus, err := sessions.DispatchAgentTask(ctx, entryID, TaskTypeChannelEnsure, entryPayload)
	if err != nil {
		if errors.Is(err, errTaskSessionUnavailable) {
			return nil, errPluginHostUnavailable
		}
		return nil, err
	}
	bridgeHost, bridgePort, err := pluginHostChannelHostPort(entryStatus["bridge_address"])
	if err != nil {
		return nil, errPluginHostInvalid
	}
	_, ingressPort, err := pluginHostChannelHostPort(entryStatus["ingress_address"])
	if err != nil {
		return nil, errPluginHostInvalid
	}

	var lastResult map[string]any
	if requiresMultiBackend {
		payload := map[string]any{
			"session_id":      sessionID,
			"role":            "exit",
			"protocol":        input.Protocol,
			"entry_agent_id":  entryID,
			"exit_agent_id":   exitID,
			"dial_address":    net.JoinHostPort(dialHost, strconv.Itoa(ingressPort)),
			"backend_address": requestedBackends[0],
			"backends":        requestedBackends,
		}
		if lbStrategy != "" {
			payload["load_balancing_strategy"] = lbStrategy
		}
		if len(hops) > 0 {
			payload["relay_chain"] = hops
		}
		result, dispatchErr := sessions.DispatchAgentTask(ctx, exitID, TaskTypeChannelEnsure, payload)
		if dispatchErr != nil {
			if errors.Is(dispatchErr, errTaskSessionUnavailable) {
				return nil, errPluginHostUnavailable
			}
			return nil, dispatchErr
		}
		lastResult = result
	} else {
		primaryHost := strings.TrimSpace(input.BackendHost)
		primaryPort := input.BackendPort
		if len(input.Backends) == 1 {
			primaryHost = strings.TrimSpace(input.Backends[0].Host)
			primaryPort = input.Backends[0].Port
		}
		candidates := pluginHostChannelBackendHosts(primaryHost, entryRow, exitRow)
		for index, backendHost := range candidates {
			payload := map[string]any{
				"session_id":      sessionID,
				"role":            "exit",
				"protocol":        input.Protocol,
				"entry_agent_id":  entryID,
				"exit_agent_id":   exitID,
				"dial_address":    net.JoinHostPort(dialHost, strconv.Itoa(ingressPort)),
				"backend_address": net.JoinHostPort(backendHost, strconv.Itoa(primaryPort)),
			}
			if len(hops) > 0 {
				payload["relay_chain"] = hops
			}
			result, dispatchErr := sessions.DispatchAgentTask(ctx, exitID, TaskTypeChannelEnsure, payload)
			if dispatchErr != nil {
				if errors.Is(dispatchErr, errTaskSessionUnavailable) {
					return nil, errPluginHostUnavailable
				}
				return nil, dispatchErr
			}
			lastResult = result
			if index < len(candidates)-1 && pluginHostChannelState(result) != pluginsdk.ChannelReverseStateOnline {
				continue
			}
			break
		}
	}

	result := pluginHostChannelResult(sessionID, lastResult)
	result["bridge_host"] = bridgeHost
	result["bridge_port"] = bridgePort
	return result, nil
}

func (manager *PluginCapabilityManager) pluginHostChannelLookup(ctx context.Context, sessions pluginHostChannelSessions, input pluginsdk.ChannelReverseRequest) (map[string]any, error) {
	sessionID := strings.TrimSpace(input.SessionRef)
	entryRow, exitRow, err := manager.pluginHostChannelSessionOwnerRows(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	entryID, exitID := entryRow.ID, exitRow.ID
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	lookupCtx, cancelLookup := context.WithCancel(ctx)
	defer cancelLookup()
	payload := map[string]any{"session_id": sessionID}
	type endResult struct {
		role   string
		status map[string]any
		err    error
	}
	results := make(chan endResult, 2)
	query := func(role, agentID string) {
		status, dispatchErr := sessions.DispatchAgentTask(lookupCtx, agentID, TaskTypeChannelStatus, payload)
		if dispatchErr != nil {
			if errors.Is(dispatchErr, errTaskSessionUnavailable) {
				dispatchErr = errPluginHostUnavailable
			}
			results <- endResult{role: role, err: dispatchErr}
			return
		}
		results <- endResult{role: role, status: status}
	}
	go query("entry", entryID)
	go query("exit", exitID)
	var entryStatus, exitStatus map[string]any
	for remaining := 2; remaining > 0; remaining-- {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case got := <-results:
			if got.err != nil {
				return nil, got.err
			}
			if got.role == "entry" {
				entryStatus = got.status
			} else {
				exitStatus = got.status
			}
		}
	}
	output := pluginHostChannelCombinedResult(sessionID, entryStatus, exitStatus)
	if input.IncludeTelemetry {
		entrySupportsV2 := manager.pluginHostChannelAgentHasCapability(entryRow, channelReverseV2Cap)
		exitSupportsV2 := manager.pluginHostChannelAgentHasCapability(exitRow, channelReverseV2Cap)
		output["capabilities"] = map[string]any{
			"telemetry":     entrySupportsV2 || exitSupportsV2,
			"probe":         exitSupportsV2,
			"multi_backend": exitSupportsV2,
		}
		if entrySupportsV2 || exitSupportsV2 {
			if telemetry := pluginHostChannelCombinedTelemetry(entryStatus, exitStatus); telemetry != nil {
				output["telemetry"] = telemetry
			}
		}
		if exitSupportsV2 {
			if health := pluginHostChannelExtractBackendHealth(exitStatus); health != nil {
				output["backend_health"] = health
			}
		}
	}
	return output, nil
}

func (manager *PluginCapabilityManager) pluginHostChannelProbe(ctx context.Context, sessions pluginHostChannelSessions, input pluginsdk.ChannelReverseRequest) (map[string]any, error) {
	sessionID := strings.TrimSpace(input.SessionRef)
	entryRow, exitRow, err := manager.pluginHostChannelSessionOwnerRows(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	entrySupportsV2 := manager.pluginHostChannelAgentHasCapability(entryRow, channelReverseV2Cap)
	exitSupportsV2 := manager.pluginHostChannelAgentHasCapability(exitRow, channelReverseV2Cap)
	if ctx == nil {
		ctx = context.Background()
	}
	probeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	capabilities := map[string]any{
		"telemetry":     entrySupportsV2 || exitSupportsV2,
		"probe":         exitSupportsV2,
		"multi_backend": exitSupportsV2,
	}

	if exitSupportsV2 {
		exitStatus, dispatchErr := sessions.DispatchAgentTask(probeCtx, exitRow.ID, TaskTypeChannelProbe, map[string]any{"session_id": sessionID})
		if dispatchErr != nil {
			if errors.Is(dispatchErr, errTaskSessionUnavailable) {
				return nil, errPluginHostUnavailable
			}
			return nil, dispatchErr
		}
		output := pluginHostChannelResult(sessionID, exitStatus)
		output["capabilities"] = capabilities
		if health := pluginHostChannelExtractBackendHealth(exitStatus); health != nil {
			health["supported"] = true
			output["backend_health"] = health
		} else {
			output["backend_health"] = map[string]any{
				"reachable":  false,
				"supported":  true,
				"error":      "probe returned no backend health details",
				"checked_at": time.Now().UTC().Format(time.RFC3339),
			}
		}
		if telemetry := pluginHostChannelCombinedTelemetry(nil, exitStatus); telemetry != nil {
			output["telemetry"] = telemetry
		}
		return output, nil
	}

	// Legacy exit agent fallback: try TCP probe_backend_reachability when a TCP
	// backend target was supplied; otherwise gracefully report probe unsupported.
	state := pluginsdk.ChannelReverseStateOffline
	if statusRes, statusErr := sessions.DispatchAgentTask(probeCtx, exitRow.ID, TaskTypeChannelStatus, map[string]any{"session_id": sessionID}); statusErr == nil {
		if pluginHostChannelState(statusRes) == pluginsdk.ChannelReverseStateOnline {
			state = pluginsdk.ChannelReverseStateOnline
		}
	}
	requestedBackends := pluginHostChannelRequestedBackends(input)
	protocol := strings.ToLower(strings.TrimSpace(input.Protocol))
	if (protocol == "" || protocol == pluginsdk.L4RuleProtocolTCP) && len(requestedBackends) > 0 {
		target := requestedBackends[0]
		probeResult, probeErr := sessions.DispatchAgentTask(probeCtx, exitRow.ID, TaskTypeProbeBackendReachability, map[string]any{
			"mode":   "tcp",
			"target": target,
		})
		if probeErr == nil {
			health := pluginHostChannelFallbackReachabilityHealth(probeResult, target)
			return map[string]any{
				"session_ref":    sessionID,
				"state":          state,
				"backend_health": health,
				"capabilities":   capabilities,
			}, nil
		}
	}

	return map[string]any{
		"session_ref": sessionID,
		"state":       state,
		"backend_health": map[string]any{
			"reachable":  false,
			"supported":  false,
			"error":      "exit agent does not support active channel probe",
			"checked_at": time.Now().UTC().Format(time.RFC3339),
		},
		"capabilities": capabilities,
	}, nil
}

func (manager *PluginCapabilityManager) pluginHostChannelTeardown(ctx context.Context, sessions pluginHostChannelSessions, input pluginsdk.ChannelReverseRequest) (map[string]any, error) {
	sessionID := strings.TrimSpace(input.SessionRef)
	entryID, exitID, err := manager.pluginHostChannelSessionOwners(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	payload := map[string]any{"session_id": sessionID}
	if _, err := sessions.DispatchAgentTask(ctx, entryID, TaskTypeChannelTeardown, payload); err != nil {
		if errors.Is(err, errTaskSessionUnavailable) {
			return nil, errPluginHostUnavailable
		}
		return nil, err
	}
	exitStatus, err := sessions.DispatchAgentTask(ctx, exitID, TaskTypeChannelTeardown, payload)
	if err != nil {
		if errors.Is(err, errTaskSessionUnavailable) {
			return nil, errPluginHostUnavailable
		}
		return nil, err
	}
	return pluginHostChannelResult(sessionID, exitStatus), nil
}

// pluginHostChannelSessionOwners resolves the agents a session ref was minted
// for. Teardown and status authority follows the session owners recorded in
// the host-minted ref.
func (manager *PluginCapabilityManager) pluginHostChannelSessionOwners(ctx context.Context, sessionRef string) (string, string, error) {
	entryRow, exitRow, err := manager.pluginHostChannelSessionOwnerRows(ctx, sessionRef)
	if err != nil {
		return "", "", err
	}
	return entryRow.ID, exitRow.ID, nil
}

func (manager *PluginCapabilityManager) pluginHostChannelSessionOwnerRows(ctx context.Context, sessionRef string) (storage.AgentRow, storage.AgentRow, error) {
	owners := pluginHostChannelSessionRefOwners(sessionRef)
	if len(owners) != 2 {
		return storage.AgentRow{}, storage.AgentRow{}, errPluginHostInvalid
	}
	entryRow, err := manager.pluginHostChannelAgentRow(ctx, owners[0])
	if err != nil {
		return storage.AgentRow{}, storage.AgentRow{}, err
	}
	exitRow, err := manager.pluginHostChannelAgentRow(ctx, owners[1])
	if err != nil {
		return storage.AgentRow{}, storage.AgentRow{}, err
	}
	return entryRow, exitRow, nil
}

func pluginHostChannelRequestedBackends(input pluginsdk.ChannelReverseRequest) []string {
	if len(input.Backends) > 0 {
		out := make([]string, 0, len(input.Backends))
		for _, b := range input.Backends {
			host := strings.TrimSpace(b.Host)
			if host != "" && b.Port > 0 && b.Port <= 65535 {
				out = append(out, net.JoinHostPort(host, strconv.Itoa(b.Port)))
			}
		}
		return out
	}
	host := strings.TrimSpace(input.BackendHost)
	if host != "" && input.BackendPort > 0 && input.BackendPort <= 65535 {
		return []string{net.JoinHostPort(host, strconv.Itoa(input.BackendPort))}
	}
	return nil
}

func pluginHostChannelCombinedTelemetry(entry, exit map[string]any) map[string]any {
	entryTel, hasEntry := pluginHostChannelMapField(entry, "telemetry")
	exitTel, hasExit := pluginHostChannelMapField(exit, "telemetry")
	if !hasEntry && !hasExit {
		return nil
	}
	primary := entryTel
	secondary := exitTel
	if !hasEntry {
		primary = exitTel
		secondary = nil
	}
	active := pluginHostChannelInt64Field(primary, "active_connections")
	bytesIn := pluginHostChannelInt64Field(primary, "bytes_in")
	bytesOut := pluginHostChannelInt64Field(primary, "bytes_out")
	lastActive := pluginHostChannelStringField(primary, "last_active_at")
	if lastActive == "" && secondary != nil {
		lastActive = pluginHostChannelStringField(secondary, "last_active_at")
	}
	// Exit side initiates keepalive pings so it has the authoritative RTT;
	// fall back to entry RTT if exit did not report one.
	rttMS := pluginHostChannelInt64Field(exitTel, "rtt_ms")
	if rttMS == 0 {
		rttMS = pluginHostChannelInt64Field(entryTel, "rtt_ms")
	}
	out := map[string]any{
		"active_connections": active,
		"bytes_in":           bytesIn,
		"bytes_out":          bytesOut,
	}
	if rttMS > 0 {
		out["rtt_ms"] = rttMS
	}
	if lastActive != "" {
		out["last_active_at"] = lastActive
	}
	return out
}

func pluginHostChannelExtractBackendHealth(status map[string]any) map[string]any {
	raw, ok := pluginHostChannelMapField(status, "backend_health")
	if !ok {
		return nil
	}
	reachable, _ := raw["reachable"].(bool)
	out := map[string]any{
		"reachable": reachable,
	}
	if latency := pluginHostChannelInt64Field(raw, "latency_ms"); latency > 0 {
		out["latency_ms"] = latency
	}
	if errText := sanitizeSingleLineHostText(pluginHostChannelStringField(raw, "error"), 512); errText != "" {
		out["error"] = errText
	}
	if checkedAt := pluginHostChannelStringField(raw, "checked_at"); checkedAt != "" {
		out["checked_at"] = checkedAt
	}
	if activeBackend := sanitizeSingleLineHostText(pluginHostChannelStringField(raw, "active_backend"), 259); activeBackend != "" {
		out["active_backend"] = activeBackend
	}
	return out
}

func pluginHostChannelFallbackReachabilityHealth(result map[string]any, target string) map[string]any {
	statusText := strings.ToLower(strings.TrimSpace(pluginHostChannelStringField(result, "status")))
	reachable := statusText == "reachable" || statusText == "ok" || statusText == "connected"
	if !reachable {
		if flag, ok := result["reachable"].(bool); ok {
			reachable = flag
		}
	}
	out := map[string]any{
		"reachable":  reachable,
		"supported":  true,
		"checked_at": time.Now().UTC().Format(time.RFC3339),
	}
	if latency := pluginHostChannelInt64Field(result, "latency_ms"); latency > 0 {
		out["latency_ms"] = latency
	}
	if reachable && target != "" {
		out["active_backend"] = sanitizeSingleLineHostText(target, 259)
	}
	if !reachable {
		errText := sanitizeSingleLineHostText(pluginHostChannelStringField(result, "error"), 512)
		if errText == "" {
			errText = "backend unreachable"
		}
		out["error"] = errText
	}
	return out
}

func pluginHostChannelMapField(source map[string]any, key string) (map[string]any, bool) {
	if source == nil {
		return nil, false
	}
	value, ok := source[key].(map[string]any)
	return value, ok && value != nil
}

func pluginHostChannelInt64Field(source map[string]any, key string) int64 {
	if source == nil {
		return 0
	}
	switch typed := source[key].(type) {
	case int64:
		if typed > 0 {
			return typed
		}
	case int:
		if typed > 0 {
			return int64(typed)
		}
	case float64:
		if typed > 0 {
			return int64(typed)
		}
	case json.Number:
		if parsed, err := typed.Int64(); err == nil && parsed > 0 {
			return parsed
		}
	}
	return 0
}

func pluginHostChannelStringField(source map[string]any, key string) string {
	if source == nil {
		return ""
	}
	value, _ := source[key].(string)
	return strings.TrimSpace(value)
}

func sanitizeSingleLineHostText(raw string, maxLen int) string {
	cleaned := strings.NewReplacer("\r", " ", "\n", " ", "\x00", "").Replace(strings.TrimSpace(raw))
	if maxLen > 0 && len(cleaned) > maxLen {
		cleaned = cleaned[:maxLen]
	}
	return cleaned
}

// pluginHostChannelRelayHops resolves the requested relay listener chain into
// agent wire hops. An empty chain keeps the direct dial.
func (manager *PluginCapabilityManager) pluginHostChannelRelayHops(ctx context.Context, relayChain []int) ([]map[string]any, error) {
	if len(relayChain) == 0 {
		return nil, nil
	}
	if len(relayChain) > pluginHostChannelMaxRelayHops {
		return nil, errPluginHostInvalid
	}
	store, ok := manager.store.(pluginHostChannelListenerStore)
	if !ok {
		return nil, errPluginHostUnavailable
	}
	rows, err := store.ListRelayListeners(ctx, "")
	if err != nil {
		return nil, err
	}
	byID := make(map[int]storage.RelayListenerRow, len(rows))
	for _, row := range rows {
		byID[row.ID] = row
	}
	listeners := make([]storage.RelayListener, 0, len(relayChain))
	for _, id := range relayChain {
		row, ok := byID[id]
		if !ok || !row.Enabled {
			return nil, errPluginHostInvalid
		}
		listeners = append(listeners, pluginHostChannelListenerFromRow(row))
	}
	prepared := listeners
	if project := pluginHostState(manager).channelListenerProjector(); project != nil {
		prepared, err = project(ctx, listeners[0].AgentID, listeners)
		if err != nil {
			return nil, errPluginHostInvalid
		}
	}
	hops := make([]map[string]any, 0, len(prepared))
	for _, listener := range prepared {
		if !listener.Enabled {
			return nil, errPluginHostInvalid
		}
		host := strings.TrimSpace(listener.PublicHost)
		if host == "" {
			host = strings.TrimSpace(listener.ListenHost)
		}
		port := listener.PublicPort
		if port <= 0 {
			port = listener.ListenPort
		}
		serverName := host
		if public := strings.TrimSpace(listener.PublicHost); public != "" {
			serverName = public
		}
		hops = append(hops, map[string]any{
			"address":     net.JoinHostPort(host, strconv.Itoa(port)),
			"server_name": serverName,
			"listener":    listener,
		})
	}
	return hops, nil
}

func pluginHostChannelListenerFromRow(row storage.RelayListenerRow) storage.RelayListener {
	return storage.RelayListener{
		ID: row.ID, AgentID: row.AgentID, Name: row.Name,
		ListenHost: strings.TrimSpace(row.ListenHost), BindHosts: pluginHostChannelStringSlice(row.BindHostsJSON),
		ListenPort: row.ListenPort, PublicHost: strings.TrimSpace(row.PublicHost), PublicPort: row.PublicPort,
		Enabled: true, TLSMode: strings.TrimSpace(row.TLSMode),
		TransportMode: strings.TrimSpace(row.TransportMode), AllowTransportFallback: row.AllowTransportFallback,
		RelayAcceleration: row.RelayAcceleration,
		ObfsMode:          strings.TrimSpace(row.ObfsMode), PinSet: pluginHostChannelRelayPins(row.PinSetJSON),
		TrustedCACertificateIDs: pluginHostChannelIntSlice(row.TrustedCACertificateIDs), AllowSelfSigned: row.AllowSelfSigned,
		Tags: pluginHostChannelStringSlice(row.TagsJSON), Revision: int64(row.Revision),
	}
}

func pluginHostChannelStringSlice(raw string) []string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	var values []string
	if err := json.Unmarshal([]byte(trimmed), &values); err != nil {
		return nil
	}
	return values
}

func pluginHostChannelIntSlice(raw string) []int {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	var values []int
	if err := json.Unmarshal([]byte(trimmed), &values); err != nil {
		return nil
	}
	return values
}

func pluginHostChannelRelayPins(raw string) []storage.RelayPin {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	var pins []storage.RelayPin
	if err := json.Unmarshal([]byte(trimmed), &pins); err != nil {
		return nil
	}
	return pins
}

// A proxy can make distinct agents appear to heartbeat from the same address.
// In that case use the entry agent's reported address to reach its ingress.
func pluginHostChannelDialHost(entryRow, exitRow storage.AgentRow) string {
	entryHost := strings.TrimSpace(entryRow.LastSeenIP)
	exitHost := strings.TrimSpace(exitRow.LastSeenIP)
	if ip := net.ParseIP(entryHost); ip.IsGlobalUnicast() && entryHost != exitHost {
		return entryHost
	}
	for _, reported := range []string{entryRow.LastSeenIPv4, entryRow.LastSeenIPv6} {
		if ip := net.ParseIP(strings.TrimSpace(reported)); ip.IsGlobalUnicast() {
			return ip.String()
		}
	}
	return "127.0.0.1"
}

// pluginHostChannelListenHost picks the entry ingress binding for one dial
// host. The binding must cover the address the exit dials: a loopback dial
// (co-located agents) binds that exact loopback address, while any other dial
// host asks the entry agent to bind all interfaces, so the ingress stays
// reachable across multi-homed and NAT topologies where the last-seen address
// is not a locally bound interface.
func pluginHostChannelListenHost(dialHost string) string {
	host := strings.TrimSpace(dialHost)
	if host == "" {
		return ""
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return host
	}
	return ""
}

// pluginHostChannelBackendHosts returns exit-side backend hosts in preference
// order. An explicit backend host from the caller is authoritative; the
// exit-agent address heuristics are only a fallback for empty requests.
func pluginHostChannelBackendHosts(backendHost string, entryRow, exitRow storage.AgentRow) []string {
	backendHost = strings.TrimSpace(backendHost)
	if backendHost != "" {
		return []string{backendHost}
	}
	exitHost := strings.TrimSpace(exitRow.LastSeenIP)
	entryHost := strings.TrimSpace(entryRow.LastSeenIP)
	if exitHost != "" && exitHost != entryHost {
		return []string{exitHost, "127.0.0.1"}
	}
	return []string{"127.0.0.1"}
}

func pluginHostChannelHostPort(value any) (string, int, error) {
	text, _ := value.(string)
	text = strings.TrimSpace(text)
	if text == "" {
		return "", 0, errPluginHostInvalid
	}
	host, portText, err := net.SplitHostPort(text)
	if err != nil {
		return "", 0, errPluginHostInvalid
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port <= 0 || port > 65535 || strings.TrimSpace(host) == "" {
		return "", 0, errPluginHostInvalid
	}
	return host, port, nil
}

func pluginHostChannelState(result map[string]any) string {
	if result == nil {
		return ""
	}
	state, _ := result["state"].(string)
	return strings.TrimSpace(state)
}

func pluginHostChannelCombinedResult(sessionID string, entry, exit map[string]any) map[string]any {
	entryState := pluginHostChannelState(entry)
	exitState := pluginHostChannelState(exit)
	state := pluginsdk.ChannelReverseStateOffline
	if entryState == pluginsdk.ChannelReverseStateOnline && exitState == pluginsdk.ChannelReverseStateOnline {
		state = pluginsdk.ChannelReverseStateOnline
	}
	output := map[string]any{
		"session_ref": sessionID,
		"state":       state,
	}
	if host, port, err := pluginHostChannelHostPort(entry["bridge_address"]); err == nil {
		output["bridge_host"] = host
		output["bridge_port"] = port
	}
	if state != pluginsdk.ChannelReverseStateOnline {
		lastError := pluginHostChannelLastError(entry)
		if lastError == "" || entryState == pluginsdk.ChannelReverseStateOnline {
			lastError = pluginHostChannelLastError(exit)
		}
		if lastError != "" {
			output["last_error"] = lastError
		}
	}
	return output
}

func pluginHostChannelResult(sessionID string, result map[string]any) map[string]any {
	state := pluginHostChannelState(result)
	if state != pluginsdk.ChannelReverseStateOnline {
		state = pluginsdk.ChannelReverseStateOffline
	}
	output := map[string]any{
		"session_ref": sessionID,
		"state":       state,
	}
	if lastError := pluginHostChannelLastError(result); lastError != "" {
		output["last_error"] = lastError
	}
	return output
}

func pluginHostChannelLastError(result map[string]any) string {
	if result == nil {
		return ""
	}
	lastError, _ := result["last_error"].(string)
	return strings.TrimSpace(lastError)
}

// pluginHostChannelSessionID mints a stable, owner-encoding session
// reference: "channel/<entry>/<exit>". Both identifiers are agent ids, which
// the SDK already constrains to policy-identity characters.
func pluginHostChannelSessionID(entryID, exitID string) string {
	return fmt.Sprintf("channel/%s/%s", strings.TrimSpace(entryID), strings.TrimSpace(exitID))
}

// pluginHostChannelSessionRefOwners decodes a host-minted session ref.
func pluginHostChannelSessionRefOwners(sessionRef string) []string {
	parts := strings.Split(strings.TrimSpace(sessionRef), "/")
	if len(parts) != 3 || parts[0] != "channel" {
		return nil
	}
	owners := make([]string, 0, 2)
	for _, part := range parts[1:] {
		if strings.TrimSpace(part) == "" {
			return nil
		}
		owners = append(owners, strings.TrimSpace(part))
	}
	return owners
}
