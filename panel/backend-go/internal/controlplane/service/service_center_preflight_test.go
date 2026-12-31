package service

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func boolPtr(v bool) *bool { return &v }

type preflightTargets struct{ calls atomic.Int32 }

func (p *preflightTargets) Probe(ctx context.Context, agent string, payload map[string]any) (map[string]any, string, error) {
	p.calls.Add(1)
	switch payload["target_url"] {
	case "https://a":
		return map[string]any{"status": "http_status", "http_status_code": 200}, "", nil
	case "https://b":
		return map[string]any{"status": "http_status", "http_status_code": 503}, "", nil
	case "https://c":
		return nil, "", context.DeadlineExceeded
	case "https://auth":
		return map[string]any{"status": "http_status", "http_status_code": 401}, "", nil
	}
	return map[string]any{"status": "http_status"}, "", nil
}

func TestServiceCenterPreflightPerTarget(t *testing.T) {
	h := newServiceCenterHarness(t)
	p := &preflightTargets{}
	h.svc.probes = p
	input := ServicePreflightInput{Kind: "web", EntryAgentID: "edge-a", ServiceAgentID: "home", ExpectedHTTPStatus: 200, Backends: []storage.ServiceBackend{{URL: "https://a"}, {URL: "https://b"}, {URL: "https://c"}, {URL: "https://auth"}, {URL: "https://missing"}, {Kind: "plugin_provider"}}}
	res, err := h.svc.Preflight(context.Background(), input)
	if err != nil || len(res.Backends) != 6 || res.Backend == nil || res.Backend.HTTPStatusCode != 200 {
		t.Fatalf("preflight %#v %v", res, err)
	}
	for i, r := range res.Backends {
		if r.Index != i || r.AgentID != "home" || r.CheckedAt == "" {
			t.Fatalf("metadata[%d] %#v", i, r)
		}
	}
	rows := res.Backends
	if !rows[0].Checked || !rows[1].Checked || !rows[2].Checked || rows[4].Checked || rows[5].Checked {
		t.Fatalf("unexpected probe coverage %#v", rows)
	}
	if !rows[0].Reachable || !*rows[0].Healthy || !rows[1].Reachable || *rows[1].Healthy || rows[1].HTTPStatusCode != 503 || rows[2].ReasonCode != "timeout" || rows[2].Healthy != nil || rows[4].Reachable || rows[5].ReasonCode != "plugin_backend" {
		t.Fatalf("coverage %#v", rows)
	}
	idx := 3
	input.BackendIndex = &idx
	input.ExpectedHTTPStatus = 401
	input.Routing.PathMode = "direct"
	res, err = h.svc.Preflight(context.Background(), input)
	if err != nil || len(res.Backends) != 1 || res.Backend.Index != 3 || res.Backend.AgentID != "edge-a" || !*res.Backend.Healthy || p.calls.Load() != 6 {
		t.Fatalf("retry %#v %v", res, err)
	}
	input.ExpectedHTTPStatus = 0
	res, err = h.svc.Preflight(context.Background(), input)
	if err != nil || res.Backend.Healthy != nil || res.Backend.HTTPStatusCode != 401 {
		t.Fatalf("network fact %#v %v", res, err)
	}
	input.ExpectedHTTPStatus = 700
	if _, err = h.svc.Preflight(context.Background(), input); err == nil {
		t.Fatal("invalid HTTP status accepted")
	}
	input.ExpectedHTTPStatus = 0
	idx = 6
	if _, err = h.svc.Preflight(context.Background(), input); err == nil {
		t.Fatal("out-of-range backend accepted")
	}
	idx = 0
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	res, err = h.svc.Preflight(ctx, input)
	if err == nil && (res.Backend.Checked || res.Backend.Reachable || res.Backend.ReasonCode != "cancelled") {
		t.Fatalf("cancelled result %#v", res)
	}
	h.setOffline("edge-a", true)
	res, err = h.svc.Preflight(context.Background(), input)
	if err != nil || res.Backend.Checked || res.Backend.Reachable || res.Backend.ReasonCode != "agent_offline" || p.calls.Load() != 7 {
		t.Fatalf("offline %#v %v", res, err)
	}
}
