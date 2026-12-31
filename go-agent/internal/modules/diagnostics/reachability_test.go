//go:build !integration

package diagnostics

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/control"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/module"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/relay"
)

func TestProbeBackendReachabilityDoesNotPromoteHopWithoutDialEvidence(t *testing.T) {
	listener := reachableProbeListener(12)
	handler := newProbeHandler(t, "edge-1", model.Snapshot{RelayListeners: []model.RelayListener{listener}})
	handler.httpProber = NewHTTPProber(HTTPProberConfig{RelayProvider: newDiagnosticTLSMaterialProvider()})
	handler.probeHop = func(context.Context, relay.Hop, relay.TLSMaterialProvider) ([]relay.ProbeTiming, error) {
		return []relay.ProbeTiming{{To: "10.0.0.8:8096", LatencyMS: 4}}, nil
	}
	result, err := handler.HandleTask(context.Background(), control.TaskMessage{
		TaskType: control.TaskTypeProbeBackendReachability,
		RawPayload: map[string]any{
			"target_url":        "http://10.0.0.8:8096/emby",
			"relay_listener_id": "12",
		},
	})
	if err != nil {
		t.Fatalf("HandleTask() error = %v", err)
	}
	if result[control.ProbeResultStatus] != control.ProbeStatusUntested {
		t.Fatalf("status = %#v, want untested", result[control.ProbeResultStatus])
	}
	if result[control.ProbeResultError] != relayProbeNoDialEvidence {
		t.Fatalf("missing dial detail = %#v", result[control.ProbeResultError])
	}

	const trustFailure = "bind relay tunnel security: trust root is inactive"
	handler.probeHop = func(context.Context, relay.Hop, relay.TLSMaterialProvider) ([]relay.ProbeTiming, error) {
		return nil, errors.New(trustFailure)
	}
	result, err = handler.HandleTask(context.Background(), control.TaskMessage{
		TaskType: control.TaskTypeProbeBackendReachability,
		RawPayload: map[string]any{
			"target_url":        "http://10.0.0.8:8096/emby",
			"relay_listener_id": 12,
		},
	})
	if err != nil {
		t.Fatalf("HandleTask(trust) error = %v", err)
	}
	if result[control.ProbeResultStatus] != control.ProbeStatusUntested {
		t.Fatalf("trust failure status = %#v, want untested", result[control.ProbeResultStatus])
	}
	if result[control.ProbeResultError] != trustFailure {
		t.Fatalf("trust failure detail = %#v", result[control.ProbeResultError])
	}

	handler.probeHop = func(context.Context, relay.Hop, relay.TLSMaterialProvider) ([]relay.ProbeTiming, error) {
		return nil, &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connect: connection refused")}
	}
	result, err = handler.HandleTask(context.Background(), control.TaskMessage{
		TaskType: control.TaskTypeProbeBackendReachability,
		RawPayload: map[string]any{
			"target_url":        "http://10.0.0.8:8096/emby",
			"relay_listener_id": 12,
		},
	})
	if err != nil {
		t.Fatalf("HandleTask(dial) error = %v", err)
	}
	if result[control.ProbeResultStatus] != control.ProbeStatusNetworkError {
		t.Fatalf("dial failure status = %#v, want network_error", result[control.ProbeResultStatus])
	}
}

func TestModuleProbeUsesConfiguredExecutingNode(t *testing.T) {
	mod := NewModule()
	mod.SetNodeID(" edge-9 ")
	if err := mod.Apply(context.Background(), module.ApplyRequest{}); err != nil {
		t.Fatalf("Apply() error = %v", err)
	}
	probed := false
	handler, ok := mod.Handler().(*DiagnosticHandler)
	if !ok {
		t.Fatal("handler type mismatch")
	}
	handler.probeLiteral = func(context.Context, *url.URL, time.Duration) literalDialObservation {
		probed = true
		return literalDialObservation{statusCode: http.StatusForbidden, tcpConnected: true}
	}
	result, err := mod.HandleTask(context.Background(), control.TaskMessage{
		TaskType:   control.TaskTypeProbeBackendReachability,
		RawPayload: map[string]any{"target_url": "https://media.example/library"},
	})
	if err != nil {
		t.Fatalf("HandleTask() error = %v", err)
	}
	if !probed || result[control.ProbeResultAgentID] != "edge-9" || result[control.ProbeResultStatus] != control.ProbeStatusHTTPStatus {
		t.Fatalf("result = %#v, probed = %v", result, probed)
	}
}

func reachableProbeListener(id int) model.RelayListener {
	return model.RelayListener{
		ID:                      id,
		AgentID:                 "service-1",
		Name:                    "service-hop",
		ListenHost:              "127.0.0.1",
		ListenPort:              12202,
		PublicHost:              "192.0.2." + strconv.Itoa(id),
		PublicPort:              12202,
		Enabled:                 true,
		TLSMode:                 "pin_and_ca",
		PinSet:                  []model.RelayPin{{Type: "spki_sha256", Value: "pin-value"}},
		TrustedCACertificateIDs: []int{9},
	}
}
