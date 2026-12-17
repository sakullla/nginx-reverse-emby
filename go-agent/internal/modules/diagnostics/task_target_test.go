//go:build !integration

package diagnostics

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/control"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
)

func TestDiagnosticTaskTargetAcceptsServiceAndLegacyFields(t *testing.T) {
	cases := []struct {
		name     string
		taskType string
		payload  map[string]any
		want     diagnosticTarget
	}{
		{"service http", TaskTypeDiagnoseService, map[string]any{"service_id": 7, "kind": "http"}, diagnosticTarget{kind: diagnosticKindHTTP, id: 7}},
		{"service l4", TaskTypeDiagnoseService, map[string]any{"service_id": float64(9), "kind": "L4"}, diagnosticTarget{kind: diagnosticKindL4, id: 9}},
		{"service id string", TaskTypeDiagnoseService, map[string]any{"service_id": " 11 ", "kind": "http"}, diagnosticTarget{kind: diagnosticKindHTTP, id: 11}},
		{"http task with service id", control.TaskTypeDiagnoseHTTPRule, map[string]any{"service_id": 7, "kind": "http"}, diagnosticTarget{kind: diagnosticKindHTTP, id: 7}},
		{"http task kind implied", control.TaskTypeDiagnoseHTTPRule, map[string]any{"service_id": 7}, diagnosticTarget{kind: diagnosticKindHTTP, id: 7}},
		{"l4 task with service id", control.TaskTypeDiagnoseL4TCPRule, map[string]any{"service_id": 9, "kind": "l4"}, diagnosticTarget{kind: diagnosticKindL4, id: 9}},
		{"legacy http rule", control.TaskTypeDiagnoseHTTPRule, map[string]any{"rule_id": 7, "rule_kind": "http"}, diagnosticTarget{kind: diagnosticKindHTTP, id: 7}},
		{"legacy l4 tcp rule", control.TaskTypeDiagnoseL4TCPRule, map[string]any{"rule_id": float64(9), "rule_kind": "l4_tcp"}, diagnosticTarget{kind: diagnosticKindL4, id: 9}},
		{"legacy rule id only", control.TaskTypeDiagnoseL4TCPRule, map[string]any{"rule_id": "9"}, diagnosticTarget{kind: diagnosticKindL4, id: 9}},
		{"legacy fields on service task", TaskTypeDiagnoseService, map[string]any{"rule_id": 5, "rule_kind": "l4_tcp"}, diagnosticTarget{kind: diagnosticKindL4, id: 5}},
		{"matching service and rule ids", TaskTypeDiagnoseService, map[string]any{"service_id": 5, "rule_id": 5, "kind": "http", "rule_kind": "http"}, diagnosticTarget{kind: diagnosticKindHTTP, id: 5}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := diagnosticTaskTarget(tc.taskType, tc.payload)
			if err != nil {
				t.Fatalf("diagnosticTaskTarget() error = %v", err)
			}
			if got != tc.want {
				t.Fatalf("target = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestDiagnosticTaskTargetRejectsAmbiguousPayloads(t *testing.T) {
	cases := []struct {
		name     string
		taskType string
		payload  map[string]any
		want     string
	}{
		{"missing id", TaskTypeDiagnoseService, map[string]any{"kind": "http"}, "service_id is required"},
		{"missing kind on service task", TaskTypeDiagnoseService, map[string]any{"service_id": 7}, "kind is required"},
		{"unknown kind", TaskTypeDiagnoseService, map[string]any{"service_id": 7, "kind": "udp"}, "unsupported kind"},
		{"kind type", TaskTypeDiagnoseService, map[string]any{"service_id": 7, "kind": 4}, "invalid kind type"},
		{"kind mismatches task", control.TaskTypeDiagnoseHTTPRule, map[string]any{"service_id": 7, "kind": "l4"}, "does not match task type"},
		{"legacy kind mismatches task", control.TaskTypeDiagnoseL4TCPRule, map[string]any{"rule_id": 7, "rule_kind": "http"}, "does not match task type"},
		{"kind conflicts with rule_kind", TaskTypeDiagnoseService, map[string]any{"service_id": 7, "kind": "http", "rule_kind": "l4_tcp"}, "conflicts with rule_kind"},
		{"ids conflict", TaskTypeDiagnoseService, map[string]any{"service_id": 7, "rule_id": 8, "kind": "http"}, "conflicts with rule_id"},
		{"non-positive id", TaskTypeDiagnoseService, map[string]any{"service_id": 0, "kind": "http"}, "invalid service_id"},
		{"fractional id", control.TaskTypeDiagnoseHTTPRule, map[string]any{"rule_id": 7.5}, "invalid rule_id"},
		{"unknown task", "diagnose_everything", map[string]any{"service_id": 7, "kind": "http"}, "unsupported task type"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := diagnosticTaskTarget(tc.taskType, tc.payload)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want containing %q", err, tc.want)
			}
		})
	}
}

func TestHandleTaskDiagnosesHTTPServiceByServiceID(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(backend.Close)

	snapshot := model.Snapshot{
		Revision: 3,
		Rules: []model.HTTPRule{
			{ID: 6, FrontendURL: "http://other.example", Backends: []model.HTTPBackend{{URL: "http://127.0.0.1:1"}}},
			{ID: 7, FrontendURL: "http://edge.example", Backends: []model.HTTPBackend{{URL: backend.URL}}},
		},
	}
	handler := newProbeHandler(t, "edge-1", snapshot)
	handler.httpProber = NewHTTPProber(HTTPProberConfig{Attempts: 1, Timeout: 2 * time.Second})

	for _, msg := range []control.TaskMessage{
		{TaskType: TaskTypeDiagnoseService, RawPayload: map[string]any{"service_id": float64(7), "kind": "http"}},
		{TaskType: control.TaskTypeDiagnoseHTTPRule, RawPayload: map[string]any{"service_id": 7, "kind": "http"}},
		{TaskType: control.TaskTypeDiagnoseHTTPRule, RawPayload: map[string]any{"rule_id": 7, "rule_kind": "http"}},
	} {
		result, err := handler.HandleTask(context.Background(), msg)
		if err != nil {
			t.Fatalf("HandleTask(%s %v) error = %v", msg.TaskType, msg.RawPayload, err)
		}
		if result["kind"] != "http" || result["service_id"] != 7 || result["rule_id"] != 7 {
			t.Fatalf("result identity = kind %#v service %#v rule %#v", result["kind"], result["service_id"], result["rule_id"])
		}
		summary, _ := result["summary"].(map[string]any)
		if summary["succeeded"] != 1 {
			t.Fatalf("summary = %#v", summary)
		}
	}

	if _, err := handler.HandleTask(context.Background(), control.TaskMessage{
		TaskType:   TaskTypeDiagnoseService,
		RawPayload: map[string]any{"service_id": 8, "kind": "http"},
	}); err == nil || !strings.Contains(err.Error(), "http rule 8 not found") {
		t.Fatalf("missing service error = %v", err)
	}
	assertSnapshotUnchanged(t, handler, snapshot)
}

func TestHandleTaskDiagnosesL4ServiceByServiceID(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen() error = %v", err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			_ = conn.Close()
		}
	}()
	host, portText, _ := net.SplitHostPort(listener.Addr().String())
	port, _ := strconv.Atoi(portText)

	snapshot := model.Snapshot{
		Revision: 4,
		L4Rules: []model.L4Rule{{
			ID:           9,
			Protocol:     "tcp",
			ListenHost:   "127.0.0.1",
			ListenPort:   18080,
			UpstreamHost: host,
			UpstreamPort: port,
			Backends:     []model.L4Backend{{Host: host, Port: port}},
		}},
	}
	handler := newProbeHandler(t, "edge-1", snapshot)
	handler.tcpProber = NewTCPProber(TCPProberConfig{Attempts: 1, Timeout: 2 * time.Second})

	for _, msg := range []control.TaskMessage{
		{TaskType: TaskTypeDiagnoseService, RawPayload: map[string]any{"service_id": 9, "kind": "l4"}},
		{TaskType: control.TaskTypeDiagnoseL4TCPRule, RawPayload: map[string]any{"rule_id": 9, "rule_kind": "l4_tcp"}},
	} {
		result, err := handler.HandleTask(context.Background(), msg)
		if err != nil {
			t.Fatalf("HandleTask(%s %v) error = %v", msg.TaskType, msg.RawPayload, err)
		}
		if result["service_id"] != 9 || result["rule_id"] != 9 {
			t.Fatalf("result identity = service %#v rule %#v", result["service_id"], result["rule_id"])
		}
		summary, _ := result["summary"].(map[string]any)
		if summary["succeeded"] != 1 {
			t.Fatalf("summary = %#v", summary)
		}
	}

	if _, err := handler.HandleTask(context.Background(), control.TaskMessage{
		TaskType:   control.TaskTypeDiagnoseL4TCPRule,
		RawPayload: map[string]any{"service_id": 9, "kind": "http"},
	}); err == nil || !strings.Contains(err.Error(), "does not match task type") {
		t.Fatalf("mismatched kind error = %v", err)
	}
}
