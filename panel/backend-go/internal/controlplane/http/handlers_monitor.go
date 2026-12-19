package http

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	agentembedded "github.com/sakullla/nginx-reverse-emby/go-agent/embedded"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/observability"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
)

const (
	defaultMonitorStreamRefreshInterval = 5 * time.Second
	defaultMonitorStreamMaxAge          = 60 * time.Second
)

func (d Dependencies) handleObservabilityMetrics(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return
	}
	if err := observability.Default().WritePrometheus(w); err != nil {
		return
	}
	if err := agentembedded.WriteObservabilityMetrics(w); err != nil {
		return
	}
	_ = observability.DefaultBusinessMetricsRegistry().WritePrometheus(w, d.Config.LocalAgentID, d.Config.EnableLocalAgent)
}

func (d Dependencies) handleAgentMonitorStream(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodHead {
		w.Header().Set("Content-Type", "application/x-ndjson")
		w.WriteHeader(http.StatusOK)
		return
	}
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSON(w, http.StatusInternalServerError, errorPayload("streaming unsupported"))
		return
	}

	updates, unsubscribe := d.AgentService.SubscribeMonitorUpdates(r.Context())
	defer unsubscribe()

	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)

	snapshot, err := d.AgentService.MonitorSnapshot(r.Context())
	if err != nil {
		writeMonitorStreamMessage(w, flusher, "error", map[string]any{"message": "monitor snapshot unavailable"})
		return
	}
	snapshot, err = d.filterMonitorSnapshot(r.Context(), snapshot)
	if err != nil {
		writeMonitorStreamMessage(w, flusher, "error", map[string]any{"message": "monitor authorization unavailable"})
		return
	}
	if !writeMonitorStreamMessage(w, flusher, "snapshot", snapshot) {
		return
	}

	refreshInterval := d.monitorStreamRefreshInterval()
	ticker := time.NewTicker(refreshInterval)
	defer ticker.Stop()
	maxAge := d.monitorStreamMaxAge()
	maxAgeTimer := time.NewTimer(maxAge)
	defer maxAgeTimer.Stop()
	previousSnapshot := snapshot

	for {
		select {
		case <-r.Context().Done():
			return
		case <-maxAgeTimer.C:
			return
		case <-ticker.C:
			snapshot, err := d.AgentService.MonitorSnapshot(r.Context())
			if err != nil {
				writeMonitorStreamMessage(w, flusher, "error", map[string]any{"message": "monitor snapshot unavailable"})
				return
			}
			snapshot, err = d.filterMonitorSnapshot(r.Context(), snapshot)
			if err != nil {
				writeMonitorStreamMessage(w, flusher, "error", map[string]any{"message": "monitor authorization unavailable"})
				return
			}
			snapshot = snapshotWithMonitorRates(snapshot, previousSnapshot)
			if !writeMonitorStreamMessage(w, flusher, "snapshot", snapshot) {
				return
			}
			previousSnapshot = snapshot
		case update, ok := <-updates:
			if !ok {
				return
			}
			visible, err := d.visibleResource(r.Context(), "agent", update.Agent.ID)
			if err != nil {
				writeMonitorStreamMessage(w, flusher, "error", map[string]any{"message": "monitor authorization unavailable"})
				return
			}
			if !visible {
				continue
			}
			if !writeMonitorStreamMessage(w, flusher, "update", update) {
				return
			}
		}
	}
}

func (d Dependencies) filterMonitorSnapshot(ctx context.Context, snapshot service.AgentMonitorSnapshot) (service.AgentMonitorSnapshot, error) {
	access, err := d.listAccess(ctx, len(snapshot.Agents), "agent")
	if err != nil {
		return service.AgentMonitorSnapshot{}, err
	}
	visibleAgents, err := filterVisible(access, snapshot.Agents, func(agent service.AgentMonitorAgent) (string, string) { return "agent", agent.ID })
	if err != nil {
		return service.AgentMonitorSnapshot{}, err
	}
	snapshot.Agents = visibleAgents
	return snapshot, nil
}

func (d Dependencies) monitorStreamRefreshInterval() time.Duration {
	if d.MonitorStreamRefreshInterval > 0 {
		return d.MonitorStreamRefreshInterval
	}
	return defaultMonitorStreamRefreshInterval
}

func (d Dependencies) monitorStreamMaxAge() time.Duration {
	if d.MonitorStreamMaxAge > 0 {
		return d.MonitorStreamMaxAge
	}
	return defaultMonitorStreamMaxAge
}

func snapshotWithMonitorRates(current, previous service.AgentMonitorSnapshot) service.AgentMonitorSnapshot {
	previousByID := make(map[string]service.AgentMonitorAgent, len(previous.Agents))
	for _, agent := range previous.Agents {
		if agent.ID != "" {
			previousByID[agent.ID] = agent
		}
	}
	for idx := range current.Agents {
		previousAgent, ok := previousByID[current.Agents[idx].ID]
		if !ok {
			continue
		}
		applyMonitorNetworkRates(&current.Agents[idx], previousAgent)
	}
	return current
}

func monitorSampleWindowSeconds(currentAt, previousAt string) float64 {
	currentTime, err := time.Parse(time.RFC3339, currentAt)
	if err != nil {
		return 0
	}
	previousTime, err := time.Parse(time.RFC3339, previousAt)
	if err != nil {
		return 0
	}
	return currentTime.Sub(previousTime).Seconds()
}

func applyMonitorNetworkRates(current *service.AgentMonitorAgent, previous service.AgentMonitorAgent) {
	if current == nil || current.Metrics.Network == nil || previous.Metrics.Network == nil {
		return
	}
	windowSeconds := monitorSampleWindowSeconds(current.LastSeenAt, previous.LastSeenAt)
	if windowSeconds <= 0 {
		return
	}
	network := current.Metrics.Network
	previousNetwork := previous.Metrics.Network
	recomputed := false
	counterReset := false
	if network.RXBytes != nil && previousNetwork.RXBytes != nil && *network.RXBytes < *previousNetwork.RXBytes {
		counterReset = true
	}
	if network.TXBytes != nil && previousNetwork.TXBytes != nil && *network.TXBytes < *previousNetwork.TXBytes {
		counterReset = true
	}
	if counterReset {
		clearMonitorNetworkRates(network, "counter_reset")
		return
	}
	if network.RXBytes != nil && previousNetwork.RXBytes != nil {
		rate := float64(*network.RXBytes-*previousNetwork.RXBytes) / windowSeconds
		network.RXBytesPerSecond = &rate
		recomputed = true
	}
	if network.TXBytes != nil && previousNetwork.TXBytes != nil {
		rate := float64(*network.TXBytes-*previousNetwork.TXBytes) / windowSeconds
		network.TXBytesPerSecond = &rate
		recomputed = true
	}
	if recomputed {
		window := windowSeconds
		network.RateWindowSeconds = &window
		network.RateCalculatedAt = current.LastSeenAt
		network.RateAvailable = true
		network.RateUnavailableWhy = ""
	}
}

func clearMonitorNetworkRates(network *service.AgentMonitorNetwork, reason string) {
	if network == nil {
		return
	}
	network.RXBytesPerSecond = nil
	network.TXBytesPerSecond = nil
	network.RateWindowSeconds = nil
	network.RateCalculatedAt = ""
	network.RateAvailable = false
	network.RateUnavailableWhy = reason
}

func writeMonitorStreamMessage(w http.ResponseWriter, flusher http.Flusher, messageType string, payload any) bool {
	data, err := json.Marshal(map[string]any{
		"type":    messageType,
		"payload": payload,
	})
	if err != nil {
		return false
	}
	if _, err := w.Write(append(data, '\n')); err != nil {
		return false
	}
	flusher.Flush()
	return true
}
