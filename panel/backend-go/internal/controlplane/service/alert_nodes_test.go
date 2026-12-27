package service

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func TestAlertHTTP01ShowsIssuingNodeName(t *testing.T) {
	s := &AlertService{agents: &stubAlertAgents{agents: []AgentSummary{{ID: "opaque-id", Name: "上海入口"}}}}
	e := AlertEvent{EventType: AlertEventCertRenewalFailed, TargetID: "12", Title: "签发失败", Summary: "节点 opaque-id 上的公网 HTTP-01 证书 example.test 签发失败", Details: map[string]any{"agent_id": "opaque-id"}}
	labeled := s.labelAlertEvent(t.Context(), e)
	deliveries := []AlertDelivery{{EventType: e.EventType, TargetID: e.TargetID, Summary: e.Summary}}
	s.attachAffectedServices(t.Context(), deliveries)
	for _, text := range []string{labeled.Summary, (telegramClock{}).alert(labeled, true), deliveries[0].Summary} {
		if strings.Contains(text, "opaque-id") || !strings.Contains(text, "上海入口") {
			t.Error(text)
		}
	}
	if labeled.TargetID != "12" || deliveries[0].TargetID != "12" {
		t.Fatal("certificate target changed")
	}
	if id, ok := deliveries[0].CertificateIssuer(); !ok || id != "opaque-id" {
		t.Fatal("issuer identity lost during projection")
	}
	data, err := json.Marshal(deliveries[0])
	if err != nil || strings.Contains(string(data), "opaque-id") {
		t.Fatalf("issuer exposed in JSON: %s, %v", data, err)
	}
}

func TestAlertCertificateIssuerRequiresRecognizedHistory(t *testing.T) {
	for _, tc := range []struct {
		summary  string
		verified bool
	}{
		{"证书 *.example.test (#12) 续签失败：timeout", true},
		{"证书 example.test (#12) 签发失败：timeout", true},
		{"证书 example.test (#13) 签发失败：timeout", false},
		{"签发节点 上海入口 · 公网 HTTP-01 证书 example.test (#12) 签发/续签失败：timeout", false},
		{"节点  上的公网 HTTP-01 证书 example.test", false},
		{"unrecognized historical failure", false},
	} {
		d := AlertDelivery{EventType: AlertEventCertRenewalFailed, TargetID: "12", Summary: tc.summary}
		if id, verified := d.CertificateIssuer(); id != "" || verified != tc.verified {
			t.Errorf("summary %q: got (%q, %v)", tc.summary, id, verified)
		}
	}
}

func TestAlertHTTP01HistoryPreservesIssuerOnSendRetryAndMute(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite delivery history")
	}
	ctx := t.Context()
	store, vault := newTestAlertStoreAndVault(t)
	received := make(chan string, 2)
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var event AlertEvent
		if err := json.NewDecoder(r.Body).Decode(&event); err != nil {
			t.Error(err)
		}
		received <- event.Summary
		w.WriteHeader(http.StatusOK)
	}))
	defer hook.Close()
	s := NewAlertService(store, vault, AlertServiceOptions{
		Agents:              &stubAlertAgents{agents: []AgentSummary{{ID: "issuer-b", Name: "原签发节点"}}},
		AllowPrivateTargets: true,
	})
	defer s.Close()
	_, err := s.CreateChannel(ctx, AlertChannelInput{
		Name: "Issuance", Type: AlertChannelTypeWebhook,
		Config: map[string]any{"url": hook.URL}, Events: []string{AlertEventCertRenewalFailed},
	})
	if err != nil {
		t.Fatal(err)
	}
	event := AlertEvent{
		EventType: AlertEventCertRenewalFailed, TargetID: "12", Title: "签发失败",
		Summary: "节点 issuer-b 上的公网 HTTP-01 证书 example.test (#12) 签发/续签失败：timeout",
		Details: map[string]any{"agent_id": "issuer-b"},
	}
	s.dispatchEvent(ctx, event)
	check := func(status string) uint64 {
		t.Helper()
		rows, err := store.ListAlertDeliveries(ctx, storage.AlertDeliveryQuery{Limit: 1})
		if err != nil || len(rows) != 1 || rows[0].Status != status || !strings.HasPrefix(rows[0].Summary, event.Summary) {
			t.Fatalf("lost issuer on %s: %+v, %v", status, rows, err)
		}
		item, err := s.GetDelivery(ctx, rows[0].ID)
		id, verified := item.CertificateIssuer()
		if err != nil || !verified || id != "issuer-b" || !strings.Contains(item.Summary, "原签发节点") || strings.Contains(item.Summary, id) {
			t.Fatalf("bad projected delivery: %+v, %v", item, err)
		}
		if status == "suppressed" && !strings.Contains(item.Summary, "maintenance") {
			t.Fatal("missing mute reason")
		}
		return item.ID
	}
	first := check("sent")
	if _, err := s.RetryDelivery(ctx, first); err != nil {
		t.Fatal(err)
	}
	if check("sent") == first || len(received) != 2 {
		t.Fatal("missing retry")
	}
	for range 2 {
		if summary := <-received; strings.Contains(summary, "issuer-b") || !strings.Contains(summary, "原签发节点") {
			t.Errorf("wrong outbound summary %q", summary)
		}
	}
	if err := store.SaveAlertMute(ctx, storage.AlertMuteRecord{MutedUntil: time.Now().Add(time.Hour), Reason: "maintenance"}); err != nil {
		t.Fatal(err)
	}
	s.dispatchEvent(ctx, event)
	check("suppressed")
}

func TestAlertNodeDisplayName(t *testing.T) {
	if NodeDisplayName("local", "local") != "本机节点" || NodeDisplayName("local", "总部") != "总部" || NodeDisplayName("generated-id", "generated-id") != "未命名节点" {
		t.Fatal("incorrect node label")
	}
}

func TestAlertAgentNamesInDeliveryAndNotification(t *testing.T) {
	const id = "12"
	const name = "东京入口"
	svc := &AlertService{agents: &stubAlertAgents{agents: []AgentSummary{{ID: id, Name: name}}}}
	event := AlertEvent{EventType: AlertEventTrafficQuotaWarning, TargetID: id, Title: "节点流量配额预警: 12", Summary: "节点 12 当前流量 12.5%", Details: map[string]any{"agent_id": id}}
	labeled := svc.labelAlertEvent(t.Context(), event)
	if event.Details["agent_name"] != nil || labeled.Details["agent_name"] != name || labeled.TargetID != id {
		t.Fatal("must preserve event identity without mutating the producer")
	}
	for _, body := range []string{formatAlertPlainText(labeled), (telegramClock{}).alert(labeled, true)} {
		if !strings.Contains(body, name) || strings.Contains(body, "节点 12") || strings.Contains(body, ": 12") || !strings.Contains(body, "12.5%") {
			t.Error(body)
		}
	}
	old := storage.AlertDeliveryRow{TargetID: id, EventType: AlertEventNodeOffline, Title: "节点离线: 12", Summary: "节点 东京入口 (12) 心跳超时"}
	latest := alertChannelLastDeliveryFromRow(old, svc.alertAgentNames(t.Context()))
	if latest.TargetID != id || latest.AgentName != name || strings.Contains(latest.Title, id) {
		t.Fatal("missing channel node name")
	}
	items := []AlertDelivery{alertDeliveryFromRow(old)}
	svc.attachAffectedServices(t.Context(), items)
	if items[0].AgentName != name || strings.Contains(items[0].Summary, id) || items[0].TargetID != id {
		t.Fatal("historical node name missing")
	}
	health := svc.labelAlertEvent(t.Context(), AlertEvent{EventType: AlertEventBackendUnhealthy, TargetID: "7", Title: "健康", Details: map[string]any{"agent_id": id, "backend": 0}})
	if body := (telegramClock{}).alert(health, true); !strings.Contains(body, name) || strings.Contains(body, " · "+id) {
		t.Fatal(body)
	}
}
