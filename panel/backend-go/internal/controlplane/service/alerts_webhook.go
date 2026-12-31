package service

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	WebhookPresetGeneric  = "generic"
	WebhookPresetFeishu   = "feishu"
	WebhookPresetDingTalk = "dingtalk"
	WebhookPresetWeCom    = "wecom"
	WebhookPresetDiscord  = "discord"
	WebhookPresetSlack    = "slack"
	WebhookPresetNtfy     = "ntfy"
)

func validateWebhookPreset(raw string) (string, error) {
	preset := strings.ToLower(strings.TrimSpace(raw))
	if preset == "" {
		return "", nil
	}
	switch preset {
	case WebhookPresetGeneric,
		WebhookPresetFeishu,
		WebhookPresetDingTalk,
		WebhookPresetWeCom,
		WebhookPresetDiscord,
		WebhookPresetSlack,
		WebhookPresetNtfy:
		return preset, nil
	default:
		return "", fmt.Errorf("%w: unsupported webhook preset %q", ErrInvalidArgument, raw)
	}
}

func (s *AlertService) sendWebhook(ctx context.Context, cfg map[string]any, secretValues map[string]string, event AlertEvent) error {
	targetURL := strings.TrimSpace(stringConfigValue(cfg, "url"))
	if err := s.validateOutboundURL(targetURL); err != nil {
		return err
	}
	method := strings.ToUpper(strings.TrimSpace(stringConfigValue(cfg, "method")))
	if method == "" {
		method = http.MethodPost
	}
	preset, err := validateWebhookPreset(stringConfigValue(cfg, "preset"))
	if err != nil {
		return err
	}
	if preset == "" {
		preset = WebhookPresetGeneric
	}

	reqURL := targetURL
	contentType := "application/json"
	presetHeaders := map[string]string{}
	extraRedactions := make(map[string]string)
	var genericSignature string
	var body []byte

	switch preset {
	case WebhookPresetGeneric:
		payload := map[string]any{
			"event_type": event.EventType,
			"severity":   event.Severity,
			"target_id":  event.TargetID,
			"dedup_key":  event.DedupKey,
			"title":      event.Title,
			"summary":    event.Summary,
			"details":    event.Details,
		}
		if !event.OccurredAt.IsZero() {
			payload["occurred_at"] = event.OccurredAt.UTC().Format(time.RFC3339)
		}
		body, err = json.Marshal(payload)
		if err != nil {
			return err
		}
		if signingSecret := strings.TrimSpace(secretValues["secret"]); signingSecret != "" {
			mac := hmac.New(sha256.New, []byte(signingSecret))
			_, _ = mac.Write(body)
			genericSignature = "sha256=" + hex.EncodeToString(mac.Sum(nil))
		}

	case WebhookPresetFeishu:
		payload := map[string]any{
			"msg_type": "interactive",
			"card": map[string]any{
				"config": map[string]any{"wide_screen_mode": true},
				"header": map[string]any{
					"template": feishuHeaderTemplate(event.Severity),
					"title": map[string]any{
						"tag":     "plain_text",
						"content": fmt.Sprintf("[%s] %s", strings.ToUpper(event.Severity), event.Title),
					},
				},
				"elements": []map[string]any{
					{
						"tag":     "markdown",
						"content": buildWebhookMarkdown(event),
					},
				},
			},
		}
		if signingSecret := strings.TrimSpace(secretValues["secret"]); signingSecret != "" {
			ts := strconv.FormatInt(s.now().UTC().Unix(), 10)
			sign := computeFeishuSignature(ts, signingSecret)
			payload["timestamp"] = ts
			payload["sign"] = sign
			extraRedactions["feishu_sign"] = sign
		}
		body, err = json.Marshal(payload)
		if err != nil {
			return err
		}

	case WebhookPresetDingTalk:
		title := fmt.Sprintf("[%s] %s", strings.ToUpper(event.Severity), event.Title)
		payload := map[string]any{
			"msgtype": "markdown",
			"markdown": map[string]any{
				"title": title,
				"text":  fmt.Sprintf("### %s\n\n%s", title, buildWebhookMarkdown(event)),
			},
		}
		body, err = json.Marshal(payload)
		if err != nil {
			return err
		}
		if signingSecret := strings.TrimSpace(secretValues["secret"]); signingSecret != "" {
			ts := strconv.FormatInt(s.now().UTC().UnixMilli(), 10)
			sign := computeDingTalkSignature(ts, signingSecret)
			parsed, parseErr := url.Parse(reqURL)
			if parseErr != nil {
				return parseErr
			}
			q := parsed.Query()
			q.Set("timestamp", ts)
			q.Set("sign", sign)
			parsed.RawQuery = q.Encode()
			reqURL = parsed.String()
			extraRedactions["dingtalk_sign"] = sign
			extraRedactions["dingtalk_sign_escaped"] = url.QueryEscape(sign)
		}

	case WebhookPresetWeCom:
		title := fmt.Sprintf("[%s] %s", strings.ToUpper(event.Severity), event.Title)
		payload := map[string]any{
			"msgtype": "markdown",
			"markdown": map[string]any{
				"content": fmt.Sprintf("## %s\n%s", title, buildWebhookMarkdown(event)),
			},
		}
		body, err = json.Marshal(payload)
		if err != nil {
			return err
		}

	case WebhookPresetDiscord:
		fields := []map[string]any{
			{"name": "Event", "value": event.EventType, "inline": true},
			{"name": "Severity", "value": strings.ToUpper(event.Severity), "inline": true},
		}
		if target := strings.TrimSpace(event.TargetID); target != "" {
			fields = append(fields, map[string]any{"name": "Target", "value": target, "inline": true})
		}
		embed := map[string]any{
			"title":       event.Title,
			"description": event.Summary,
			"color":       discordEmbedColor(event.Severity),
			"fields":      fields,
			"footer":      map[string]any{"text": "NRE Alert Center"},
		}
		if !event.OccurredAt.IsZero() {
			embed["timestamp"] = event.OccurredAt.UTC().Format(time.RFC3339)
		}
		body, err = json.Marshal(map[string]any{"embeds": []map[string]any{embed}})
		if err != nil {
			return err
		}

	case WebhookPresetSlack:
		headerText := truncateRunes(fmt.Sprintf("[%s] %s", strings.ToUpper(event.Severity), event.Title), 150)
		fallbackText := fmt.Sprintf("[%s] %s", strings.ToUpper(event.Severity), event.Title)
		if summary := strings.TrimSpace(event.Summary); summary != "" {
			fallbackText += " - " + summary
		}
		blocks := []map[string]any{
			{
				"type": "header",
				"text": map[string]any{
					"type": "plain_text",
					"text": headerText,
				},
			},
		}
		if summary := strings.TrimSpace(event.Summary); summary != "" {
			blocks = append(blocks, map[string]any{
				"type": "section",
				"text": map[string]any{
					"type": "mrkdwn",
					"text": summary,
				},
			})
		}
		fieldBlocks := []map[string]any{
			{"type": "mrkdwn", "text": fmt.Sprintf("*Event*\n`%s`", event.EventType)},
			{"type": "mrkdwn", "text": fmt.Sprintf("*Severity*\n%s", strings.ToUpper(event.Severity))},
		}
		if target := strings.TrimSpace(event.TargetID); target != "" {
			fieldBlocks = append(fieldBlocks, map[string]any{"type": "mrkdwn", "text": fmt.Sprintf("*Target*\n`%s`", target)})
		}
		if !event.OccurredAt.IsZero() {
			fieldBlocks = append(fieldBlocks, map[string]any{"type": "mrkdwn", "text": fmt.Sprintf("*Time*\n%s", event.OccurredAt.UTC().Format(time.RFC3339))})
		}
		blocks = append(blocks, map[string]any{
			"type":   "section",
			"fields": fieldBlocks,
		})
		body, err = json.Marshal(map[string]any{
			"text":   fallbackText,
			"blocks": blocks,
		})
		if err != nil {
			return err
		}

	case WebhookPresetNtfy:
		contentType = "text/plain; charset=utf-8"
		body = []byte(formatAlertPlainText(event))
		if title := sanitizeHeaderLine(event.Title); title != "" {
			presetHeaders["Title"] = title
		}
		presetHeaders["Priority"] = ntfyPriority(event.Severity)
		presetHeaders["Tags"] = ntfyTags(event.Severity)
	}

	req, err := http.NewRequestWithContext(ctx, method, reqURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("User-Agent", "NRE-AlertCenter/1.0")
	for k, v := range presetHeaders {
		if k != "" && v != "" {
			req.Header.Set(k, v)
		}
	}
	if headers, ok := cfg["headers"].(map[string]any); ok {
		for k, v := range headers {
			hk := strings.TrimSpace(k)
			hv := strings.TrimSpace(fmt.Sprint(v))
			if hk != "" && hv != "" && !strings.EqualFold(hk, "authorization") && !strings.ContainsAny(hk, "\r\n") && !strings.ContainsAny(hv, "\r\n") {
				req.Header.Set(hk, hv)
			}
		}
	}
	if bearer := strings.TrimSpace(secretValues["bearer_token"]); bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	if genericSignature != "" {
		req.Header.Set("X-NRE-Signature", genericSignature)
	}

	if err := s.doHTTPAlertRequest(req); err != nil {
		if len(extraRedactions) > 0 {
			return fmt.Errorf("%s", redactSecretStrings(err.Error(), extraRedactions))
		}
		return err
	}
	return nil
}

func computeFeishuSignature(timestamp, secret string) string {
	stringToSign := timestamp + "\n" + secret
	mac := hmac.New(sha256.New, []byte(stringToSign))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func computeDingTalkSignature(timestampMs, secret string) string {
	stringToSign := timestampMs + "\n" + secret
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(stringToSign))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func feishuHeaderTemplate(severity string) string {
	switch strings.ToLower(strings.TrimSpace(severity)) {
	case "critical", "error":
		return "red"
	case "warning":
		return "orange"
	default:
		return "green"
	}
}

func discordEmbedColor(severity string) int {
	switch strings.ToLower(strings.TrimSpace(severity)) {
	case "critical", "error":
		return 0xEF4444
	case "warning":
		return 0xF59E0B
	default:
		return 0x10B981
	}
}

func ntfyPriority(severity string) string {
	switch strings.ToLower(strings.TrimSpace(severity)) {
	case "critical", "error":
		return "urgent"
	case "warning":
		return "high"
	default:
		return "default"
	}
}

func ntfyTags(severity string) string {
	switch strings.ToLower(strings.TrimSpace(severity)) {
	case "critical", "error":
		return "rotating_light,nre"
	case "warning":
		return "warning,nre"
	default:
		return "white_check_mark,nre"
	}
}

func buildWebhookMarkdown(event AlertEvent) string {
	var b strings.Builder
	if summary := strings.TrimSpace(event.Summary); summary != "" {
		b.WriteString(summary)
		b.WriteString("\n\n")
	}
	b.WriteString(fmt.Sprintf("- **事件类型**: `%s`\n", event.EventType))
	if target := strings.TrimSpace(event.TargetID); target != "" {
		b.WriteString(fmt.Sprintf("- **目标对象**: `%s`\n", target))
	}
	b.WriteString(fmt.Sprintf("- **严重级别**: %s\n", strings.ToUpper(event.Severity)))
	if !event.OccurredAt.IsZero() {
		b.WriteString(fmt.Sprintf("- **触发时间**: %s", event.OccurredAt.UTC().Format(time.RFC3339)))
	}
	return b.String()
}

func truncateRunes(raw string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	runes := []rune(strings.TrimSpace(raw))
	if len(runes) <= maxRunes {
		return string(runes)
	}
	return string(runes[:maxRunes])
}
