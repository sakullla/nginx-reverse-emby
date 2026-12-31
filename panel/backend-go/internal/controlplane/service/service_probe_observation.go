package service

import (
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

// Route selection needs to know whether the connection succeeded. For the
// panel, preserve that response while also reporting a server error. A
// configured monitor evaluates its own path, status and failure threshold.
func serviceProbeCheck(probe storage.ServiceProbe, monitored bool) ServiceCheck {
	check := ServiceCheck{
		Kind: ServiceCheckProbe, AgentID: probe.AgentID, Target: probe.Target,
		Mode: probe.Mode, PublishedRevision: probe.PublishedRevision,
		CheckedAt: probe.CheckedAt, Status: ServiceCheckUntested, Message: probe.Error,
	}
	switch probe.Status {
	case "connected":
		check.Status = ServiceCheckOK
	case "http_status":
		if probe.HTTPStatusCode >= 100 && probe.HTTPStatusCode <= 599 && probe.Mode == "http" {
			check.HTTPStatusCode = probe.HTTPStatusCode
			check.Message = fmt.Sprintf("HTTP %d", probe.HTTPStatusCode)
			check.Status = ServiceCheckOK
			if !monitored && probe.HTTPStatusCode >= 500 {
				check.Status = ServiceCheckFailed
			}
		}
	default:
		check.ReasonCode, _, _ = classifyBackendProbeError(probe.Status, probe.Error)
		if probe.Status == "network_error" && check.ReasonCode != "timeout" {
			check.Status = ServiceCheckFailed
		}
	}
	return check
}

// A one-off routing probe describes conditions at publication or retry.
// It can support a current diagnosis for five minutes. Periodic monitors
// use their own interval and timeout instead.
const serviceRouteProbeMaxAge = 5 * time.Minute

// Keep every observation for diagnosis. Only the newest evidence for each
// configured target on the selected path may affect status, issues or RTT.
func serviceProbeObservations(svc storage.Service, facts *serviceFacts, now time.Time) ([]ServiceCheck, []storage.ServiceProbe) {
	dial := svc.EntryAgentID
	switch serviceResolvedPathMode(svc) {
	case storage.ServicePathRelay:
		dial = strings.TrimSpace(svc.ServiceAgentID)
	case storage.ServicePathCustom:
		dial = "" // The final hop cannot be inferred from the entry node.
	}
	agent, found := facts.agent(dial)
	canObserve := svc.Enabled && !serviceIsDeleting(svc) && dial != "" && found && !serviceAgentOffline(agent)
	mode := "http"
	targets := make(map[string]bool, len(svc.Backends))
	for _, backend := range svc.Backends {
		if svc.Kind == storage.ServiceKindPort {
			mode = "tcp"
			if svc.Entry.Protocol != storage.ServiceProtocolUDP && svc.Entry.ListenMode != "proxy" && backend.Host != "" && backend.Port > 0 {
				targets[net.JoinHostPort(strings.Trim(backend.Host, "[]"), strconv.Itoa(backend.Port))] = true
			}
		} else if backend.PluginProvider == nil && backend.URL != "" {
			targets[backend.URL] = true
		}
	}
	type observation struct {
		index   int
		checked time.Time
	}
	latest := map[string]observation{}
	checks := make([]ServiceCheck, len(svc.State.Probes))
	for i, probe := range svc.State.Probes {
		checks[i] = serviceProbeCheck(probe, svc.Options.HealthCheck != nil)
		checks[i].Stale = true
		if !canObserve || probe.AgentID != dial || probe.Mode != mode || probe.Purpose != serviceProbePurposeBackend ||
			probe.HasListener || probe.RelayListenerID != 0 || !targets[probe.Target] ||
			probe.PublishedRevision <= 0 || probe.PublishedRevision != svc.Revision {
			continue
		}
		checked, err := time.Parse(time.RFC3339Nano, probe.CheckedAt)
		if probe.CheckedAt != "" && (err != nil || checked.IsZero() || checked.After(now.Add(time.Second))) {
			continue
		}
		if old, ok := latest[probe.Target]; ok && old.checked.After(checked) {
			continue
		}
		latest[probe.Target] = observation{index: i, checked: checked}
	}
	route := make([]storage.ServiceProbe, 0, len(latest))
	for i, probe := range svc.State.Probes {
		item, ok := latest[probe.Target]
		if !ok || item.index != i {
			continue
		}
		// Old records without timestamps may still carry a revision-bound
		// latency sample. They cannot establish current success or failure.
		checks[i].Stale = item.checked.IsZero()
		if !item.checked.IsZero() && now.Sub(item.checked) > serviceRouteProbeMaxAge {
			// Keep the explanation for the saved route, but do not use the
			// expired sample for current faults or latency recommendations.
			checks[i].Stale = true
			probe.LatencyMs = 0
		}
		if checks[i].Status != ServiceCheckUntested {
			route = append(route, probe)
		}
	}
	return checks, route
}

func failedServiceProbe(view ServiceView) *ServiceCheck {
	if view.Health != nil || view.Options.HealthCheck != nil {
		return nil
	}
	for i := range view.Checks {
		check := &view.Checks[i]
		if check.Kind == ServiceCheckProbe && !check.Stale && check.Status == ServiceCheckFailed {
			return check
		}
	}
	return nil
}
