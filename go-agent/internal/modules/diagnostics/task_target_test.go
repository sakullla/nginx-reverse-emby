//go:build !integration

package diagnostics

import (
	"context"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/control"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
)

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
