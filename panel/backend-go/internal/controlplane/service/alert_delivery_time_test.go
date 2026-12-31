package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

type deliveryHistory struct {
	AlertStore
	channel  storage.AlertChannelRow
	rows     []storage.AlertDeliveryRow
	services []storage.Service
}

func (h *deliveryHistory) GetAlertChannel(context.Context, string) (storage.AlertChannelRow, bool, error) {
	return h.channel, true, nil
}

func (h *deliveryHistory) GetAlertDelivery(_ context.Context, id uint64) (storage.AlertDeliveryRow, bool, error) {
	return h.rows[id-1], true, nil
}

func (h *deliveryHistory) RecordAlertDelivery(_ context.Context, row storage.AlertDeliveryRow) (storage.AlertDeliveryRow, error) {
	row.ID = uint64(len(h.rows) + 1)
	h.rows = append(h.rows, row)
	return row, nil
}

func (h *deliveryHistory) ListServices(context.Context) ([]storage.Service, error) {
	return h.services, nil
}

type deliveryTransport struct {
	body   string
	status int
}

func (c *deliveryTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	defer req.Body.Close()
	body, err := io.ReadAll(req.Body)
	c.body = string(body)
	return &http.Response{StatusCode: c.status, Body: http.NoBody}, err
}

func TestAlertDeliveryEventTimeSurvivesRepeatedRetries(t *testing.T) {
	ctx := t.Context()
	occurred := time.Date(2026, 12, 31, 14, 32, 0, 0, time.FixedZone("UTC+8", 8*3600))
	now := occurred.Add(time.Minute)
	history := &deliveryHistory{channel: storage.AlertChannelRow{
		ID: "ops", Type: AlertChannelTypeWebhook, Enabled: true, ConfigJSON: `{"url":"https://example.invalid"}`,
	}}
	transport := &deliveryTransport{status: http.StatusBadGateway}
	s := NewAlertService(history, nil, AlertServiceOptions{
		Now: func() time.Time { return now }, AllowPrivateTargets: true,
		HTTPClient: &http.Client{Transport: transport},
	})
	defer s.Close()
	original := s.recordDelivery(ctx, history.channel, AlertEvent{
		EventType: AlertEventBackendUnhealthy, TargetID: "12", RuleID: "r", OccurredAt: occurred,
	}, "failed", 3, "timeout")
	for _, known := range []bool{true, false} {
		previous := original
		var wantTime string
		if known {
			wantTime = occurred.UTC().Format(time.RFC3339)
		} else {
			legacy, err := history.RecordAlertDelivery(ctx, storage.AlertDeliveryRow{
				ChannelID: "ops", EventType: AlertEventBackendUnhealthy, TargetID: "12", RuleID: "r",
				Status: "failed", CreatedAt: occurred,
			})
			if err != nil {
				t.Fatal(err)
			}
			previous = alertDeliveryFromRow(legacy)
		}
		for _, status := range []int{http.StatusBadGateway, http.StatusOK} {
			now = now.Add(time.Hour)
			transport.status = status
			retry, err := s.RetryDelivery(ctx, previous.ID)
			if err != nil || retry.ID == 0 || retry.Status != map[int]string{502: "failed", 200: "sent"}[status] {
				t.Fatalf("retry = %+v, err = %v", retry, err)
			}
			var body struct {
				OccurredAt string `json:"occurred_at"`
				Details    struct {
					RetryOf uint64 `json:"retry_of_delivery_id"`
				} `json:"details"`
			}
			if err := json.Unmarshal([]byte(transport.body), &body); err != nil ||
				body.OccurredAt != wantTime || body.Details.RetryOf != previous.ID {
				t.Errorf("webhook changed event time or retry parent: %s, err = %v", transport.body, err)
			}
			row := history.rows[retry.ID-1]
			for _, item := range []any{retry, alertDeliveryFromRow(row), alertChannelLastDeliveryFromRow(row, nil)} {
				data, err := json.Marshal(item)
				if err != nil {
					t.Fatal(err)
				}
				var projection struct {
					OccurredAt string `json:"occurred_at"`
					RetryOf    uint64 `json:"retry_of_delivery_id"`
					CreatedAt  string `json:"created_at"`
				}
				if err := json.Unmarshal(data, &projection); err != nil || projection.OccurredAt != wantTime ||
					projection.RetryOf != previous.ID || projection.CreatedAt != now.UTC().Format(time.RFC3339) {
					t.Errorf("delivery has wrong event time, retry parent or creation time: %s, err = %v", data, err)
				}
			}
			previous = retry
		}
	}
}

func TestLegacyAlertDeliveryDoesNotInventAnEventTime(t *testing.T) {
	transport := &deliveryTransport{status: http.StatusOK}
	s := NewAlertService(nil, nil, AlertServiceOptions{AllowPrivateTargets: true, HTTPClient: &http.Client{Transport: transport}})
	defer s.Close()
	event := AlertEvent{EventType: AlertEventBackendUnhealthy, Summary: "unhealthy"}
	for _, preset := range []string{WebhookPresetGeneric, WebhookPresetFeishu, WebhookPresetDingTalk, WebhookPresetWeCom, WebhookPresetDiscord, WebhookPresetSlack, WebhookPresetNtfy} {
		cfg := map[string]any{"url": "https://example.invalid", "preset": preset}
		if err := s.sendWebhook(t.Context(), cfg, nil, event); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(transport.body, "0001-01-01") {
			t.Errorf("%s includes a zero date: %s", preset, transport.body)
		}
	}
	for _, body := range []string{formatAlertBody(event), formatAlertPlainText(event), s.displayClock.alert(event, false)} {
		if strings.Contains(body, "0001-01-01") {
			t.Errorf("unexpected zero date in %s", body)
		}
	}
}

func TestAlertDeliveryRetainsEventAgentAcrossEntryChanges(t *testing.T) {
	ctx := t.Context()
	occurred := time.Date(2026, 12, 31, 14, 32, 0, 0, time.FixedZone("UTC+8", 8*3600))
	transport := &deliveryTransport{status: http.StatusOK}
	history := &deliveryHistory{
		channel: storage.AlertChannelRow{
			ID: "ops", Type: AlertChannelTypeWebhook, Enabled: true, ConfigJSON: `{"url":"https://example.invalid"}`,
		},
		services: []storage.Service{{ID: 12, ConfigVersion: "gen.1", EntryAgentID: "old-entry"}},
	}
	nodes := &stubAlertAgents{agents: []AgentSummary{{ID: "new-entry"}, {ID: "old-entry"}}}
	s := NewAlertService(history, nil, AlertServiceOptions{
		Now: func() time.Time { return occurred.Add(time.Hour) }, Agents: nodes, AllowPrivateTargets: true,
		HTTPClient: &http.Client{Transport: transport},
	})
	defer s.Close()
	transition := storage.ServiceHealthTransition{Generation: "gen", AgentID: "old-entry"}
	transition.EventID, transition.ServiceID, transition.StartedAt = "incident", 12, occurred
	for _, recovery := range []bool{false, true} {
		history.services[0].EntryAgentID = "old-entry"
		nodes.agents = []AgentSummary{{ID: "new-entry"}, {ID: "old-entry"}}
		if recovery {
			transition.RecoveredAt = occurred.Add(10 * time.Minute)
		}
		event := serviceHealthAlert(transition)
		event.DedupKey = "rule:ops:" + event.DedupKey
		first := s.recordDelivery(ctx, history.channel, event, "failed", 2, "timeout")
		history.services[0].ConfigVersion, history.services[0].EntryAgentID = "gen.2", "new-entry"
		check := func(d AlertDelivery, err error, agent string) {
			t.Helper()
			if err != nil || d.AgentID != agent || d.OccurredAt != event.OccurredAt.UTC().Format(time.RFC3339) ||
				len(d.AffectedServices) != 1 || d.AffectedServices[0].EntryAgentID != "new-entry" {
				t.Fatalf("event and live service mixed: %+v, err = %v", d, err)
			}
		}
		current, err := s.GetDelivery(ctx, first.ID)
		check(current, err, "old-entry")
		for range 2 {
			current, err = s.RetryDelivery(ctx, current.ID)
			check(current, err, "old-entry")
			if strings.Contains(transport.body, "old-entry") || strings.Contains(transport.body, "new-entry") {
				t.Fatalf("unexpected event metadata in resend: %s", transport.body)
			}
		}
		// Removing an agent makes the old link unavailable. Replaying the
		// event must still preserve the source record for historical accuracy.
		nodes.agents = nodes.agents[:1]
		current, err = s.RetryDelivery(ctx, current.ID)
		check(current, err, "")
		if history.rows[current.ID-1].EventAgentID != "old-entry" {
			t.Fatal("lost original source in storage")
		}
		// An intermediate-version delivery has a timestamp but no source.
		delete(event.Details, "agent_id")
		legacy := s.recordDelivery(ctx, history.channel, event, "failed", 1, "timeout")
		current, err = s.RetryDelivery(ctx, legacy.ID)
		check(current, err, "")
		if history.rows[current.ID-1].EventAgentID != "" {
			t.Fatal("legacy source inferred from current entry")
		}
	}
}
