package http

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	m "github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/mcpserver"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/revision"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

// Plans are short lived and deliberately invalidated on control-plane restart.
// The durable request receipt, not a plan, determines whether to replay a write.
var opsKey = []byte(rand.Text())

type opsPlan struct {
	target                      map[string]any
	muteSnapshot                string
	notification                service.NotificationSnapshot
	certificate                 service.ManagedCertificate
	state                       any
	impact                      string
	verifyTool, verifyOperation string
}

func (p opsPlan) seal(c m.Client, call m.Call, expires int64) (string, error) {
	mac := hmac.New(sha256.New, opsKey)
	if err := json.NewEncoder(mac).Encode([]any{c.ID, c.IssuerID, c.Grant, call.RequestID, call.Operation, p.target, p.state, p.muteSnapshot, expires}); err != nil {
		return "", m.ErrUnavailable
	}
	return strconv.FormatInt(expires, 10) + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nil
}

func (p opsPlan) valid(c m.Client, call m.Call, now time.Time) bool {
	raw, _, ok := strings.Cut(call.PlanToken, ".")
	expires, err := strconv.ParseInt(raw, 10, 64)
	if !ok || err != nil || expires <= now.Unix() {
		return false
	}
	expected, err := p.seal(c, call, expires)
	return err == nil && hmac.Equal([]byte(expected), []byte(call.PlanToken))
}

func (b *mcpBackend) runOperation(ctx context.Context, a authz.Actor, c m.Client, call m.Call) (m.Result, error) {
	preview := call.Tool == "ops_preview"
	if !preview {
		call.Operation = call.Tool
		if !call.Confirm || call.PlanToken == "" || call.Check == nil {
			return m.Result{}, m.ErrInvalid
		}
		// Serialise only competing operations on the same target. Both mute
		// operations share a lock so a stale clear cannot undo a new mute.
		key := fmt.Sprintf("%s:%s:%d:%s:%s:%d", call.Action, call.AgentID, call.CertificateID, call.ChannelID, call.BotID, call.DeliveryID)
		if _, busy := b.opsInFlight.LoadOrStore(key, struct{}{}); busy {
			return m.Result{}, m.ErrConflict
		}
		defer b.opsInFlight.Delete(key)
	}
	plan, err := b.prepareOperation(ctx, a, c, call)
	if err != nil {
		return m.Result{}, err
	}
	now := time.Now().UTC()
	if preview {
		expiry := now.Add(5 * time.Minute).Truncate(time.Second)
		token, err := plan.seal(c, call, expiry.Unix())
		if err != nil {
			return m.Result{}, err
		}
		return m.Result{Status: "valid", Summary: plan.impact, NextStep: "Proceed only with prior user authorization for this target and impact. Reuse request_id and target fields, pass the returned plan and confirm=true.", Data: map[string]any{
			"operation": call.Operation, "plan": plan.target, "impact": plan.impact, "plan_token": token, "expires_at": expiry, "next_tool": "apply", "next_operation": call.Operation, "verify_tool": plan.verifyTool, "verify_operation": plan.verifyOperation,
		}}, nil
	}
	if !plan.valid(c, call, now) {
		return m.Result{}, m.ErrConflict
	}
	if err := call.Check(ctx); err != nil {
		return m.Result{}, err
	}
	ctx = storage.WithQuotaActor(ctx, storage.QuotaActor{UserID: a.ID, Bootstrap: a.Bootstrap, CorrelationID: call.ID})
	ctx, _ = revision.WithMutationContext(ctx, revision.MutationContextOptions{IdempotencyScope: "mcp:" + c.ID, IdempotencyKey: call.ID})
	if call.Action == m.AlertMute {
		ctx = storage.WithExpectedAlertMute(ctx, plan.muteSnapshot)
	}
	if call.Action == m.TelegramSync || call.Action == m.AlertSend {
		ctx = service.WithExpectedNotification(ctx, plan.notification)
	}
	if call.Action == m.CertificateCreate {
		ctx = service.WithNewCertificateOnly(ctx)
	}
	if call.Action == m.CertificateUpdate || call.Action == m.CertificateRenew {
		call.AgentID, _ = plan.target["agent_id"].(string)
		ctx = service.WithExpectedCertificate(ctx, plan.certificate)
	}
	if call.Action == m.CertificateCreate || call.Action == m.CertificateUpdate || call.Action == m.CertificateRenew {
		ctx = service.WithResourceAuthorizer(ctx, func(ctx context.Context, kind, id string) error {
			if kind != "agent" || !c.AllowsAgent(id) {
				return m.ErrForbidden
			}
			_, err := b.group(ctx, a, c, kind, id)
			return err
		})
	}
	return b.applyOperation(ctx, call, plan)
}

func operationError(err error) error {
	switch {
	case errors.Is(err, service.ErrAlertChannelNotFound), errors.Is(err, service.ErrAlertDeliveryNotFound), errors.Is(err, service.ErrTelegramBotNotFound), errors.Is(err, service.ErrCertificateNotFound):
		return m.ErrForbidden
	case errors.Is(err, service.ErrAlertChannelDisabled), errors.Is(err, service.ErrRevisionNotFound), errors.Is(err, storage.ErrAlertMuteChanged):
		return m.ErrConflict
	default:
		return mcpError(err)
	}
}

func (b *mcpBackend) prepareOperation(ctx context.Context, a authz.Actor, c m.Client, call m.Call) (opsPlan, error) {
	var plan opsPlan
	if !a.Has(authz.PermissionAll) || c.ResourceScope != m.ResourceScopeAll {
		return plan, m.ErrForbidden
	}
	switch call.Operation {
	case "node_retry":
		if b.d.AgentService == nil || b.d.RevisionService == nil {
			return plan, m.ErrUnavailable
		}
		agents, _, err := b.visibleAgents(ctx, a, c, nil)
		if err != nil {
			return plan, err
		}
		for _, n := range agents {
			if n.ID != call.AgentID {
				continue
			}
			if int64(n.DesiredRevision) != call.Revision {
				return plan, m.ErrConflict
			}
			v, err := b.d.RevisionService.GetAgentRevisionStatus(ctx, n.ID, call.Revision)
			if err != nil {
				return plan, operationError(err)
			}
			if v.ApplyStatus != storage.AgentRevisionStateFailed || v.DesiredRevision != call.Revision || v.AppliedRevision >= call.Revision {
				return plan, m.ErrConflict
			}
			plan.target = map[string]any{"agent_id": n.ID, "name": service.NodeDisplayName(n.ID, n.Name), "revision": call.Revision, "status": v.ApplyStatus}
			plan.state = []any{v.OperationID, v.RetryCycle, v.AttemptCount, v.UpdatedAt}
			plan.impact = "Reapply this failed configuration to the entire node. Traffic on that node may be affected."
			plan.verifyTool, plan.verifyOperation = "infrastructure", "node"
			return plan, nil
		}
		return plan, m.ErrForbidden
	case m.CertificateCreate, m.CertificateUpdate:
		return b.prepareCertificateChange(ctx, a, c, call)
	case "certificate_renew":
		if b.d.CertificateService == nil {
			return plan, m.ErrUnavailable
		}
		certs, _, err := b.visibleCertificates(ctx, a, c, nil)
		if err != nil {
			return plan, err
		}
		for _, cert := range certs {
			if cert.ID != call.CertificateID {
				continue
			}
			if !cert.Enabled || cert.SelfSigned || cert.CertificateType != "acme" || (cert.IssuerMode != "master_cf_dns" && cert.IssuerMode != "local_http01") || cert.Status == "issuing" {
				return plan, m.ErrConflict
			}
			plan.target = map[string]any{"certificate_id": cert.ID, "domain": cert.Domain, "issuer_mode": cert.IssuerMode, "target_agent_ids": cert.TargetAgentIDs, "not_after": cert.NotAfter}
			names := b.agentLabels(ctx)
			plan.target["target_agent_names"] = names.labels(cert.TargetAgentIDs)
			plan.state = []any{cert.IssuanceSnapshot(), call.AgentID}
			plan.certificate = cert
			plan.impact = "Request a new ACME certificate and distribute it to the configured targets. This consumes issuer quota."
			if cert.IssuerMode == "local_http01" {
				if call.AgentID == "" && len(cert.TargetAgentIDs) != 1 {
					return plan, m.ErrInvalid
				}
				if call.AgentID != "" && !slices.Contains(cert.TargetAgentIDs, call.AgentID) {
					return plan, m.ErrForbidden
				}
				agentID := call.AgentID
				if agentID == "" {
					agentID = cert.TargetAgentIDs[0]
				}
				plan.target["agent_id"] = agentID
				plan.target["agent_name"] = names[agentID]
				r := cert.AgentReports[agentID]
				if r.Status == "issuing" {
					return plan, m.ErrConflict
				}
				plan.target["not_after"] = r.NotAfter
				plan.impact = "Request a new ACME certificate on the selected node. This consumes issuer quota."
			} else if call.AgentID != "" {
				return plan, m.ErrInvalid
			}
			plan.verifyTool, plan.verifyOperation = "infrastructure", "certificate"
			return plan, nil
		}
		return plan, m.ErrForbidden
	case "alert_channel_test", "alert_delivery_retry":
		if b.d.AlertService == nil {
			return plan, m.ErrUnavailable
		}
		id := call.ChannelID
		var delivery service.AlertDelivery
		if call.Operation == "alert_delivery_retry" {
			var err error
			delivery, err = b.d.AlertService.GetDelivery(ctx, call.DeliveryID)
			if err != nil {
				return plan, operationError(err)
			}
			if delivery.Status != "failed" {
				return plan, m.ErrConflict
			}
			id = delivery.ChannelID
		}
		checker, ok := b.d.AlertService.(interface {
			PreviewChannel(context.Context, string) (service.AlertChannel, service.NotificationSnapshot, error)
		})
		if !ok {
			return plan, m.ErrUnavailable
		}
		ch, snapshot, err := checker.PreviewChannel(ctx, id)
		if err != nil {
			return plan, operationError(err)
		}
		if !ch.Enabled {
			return plan, m.ErrConflict
		}
		plan.target = map[string]any{"channel_id": ch.ID, "channel_type": ch.Type, "name": ch.Name, "target_summary": redactAlertChannelTarget(ch)}
		plan.notification = snapshot
		plan.state = []any{snapshot, delivery.CreatedAt}
		plan.impact = "Send a real test notification to the saved destination."
		plan.verifyTool, plan.verifyOperation = "notifications", "channels"
		if call.Operation == "alert_delivery_retry" {
			plan.target["delivery_id"] = call.DeliveryID
			plan.target["event_type"] = delivery.EventType
			plan.impact = "Resend the failed notification to the current saved destination. A recipient may receive it twice."
		}
	case "alert_mute_set", "alert_mute_clear":
		if b.d.AlertService == nil {
			return plan, m.ErrUnavailable
		}
		s, err := b.d.AlertService.GetMute(ctx)
		if err != nil {
			return plan, operationError(err)
		}
		if s.Active != (call.Operation == "alert_mute_clear") {
			return plan, m.ErrConflict
		}
		plan.target = map[string]any{"muted": s.Active, "muted_until": s.MutedUntil}
		plan.muteSnapshot = s.Snapshot
		plan.verifyTool, plan.verifyOperation = "notifications", "mute"
		plan.impact = "Resume automatic notifications across the entire control plane."
		if call.Operation == "alert_mute_set" {
			plan.target["duration_seconds"] = call.DurationSeconds
			plan.impact = "Temporarily suppress automatic notifications for all channels. This can hide new incidents."
		}
	case "telegram_bot_sync":
		if b.d.TelegramBotService == nil {
			return plan, m.ErrUnavailable
		}
		checker, ok := b.d.TelegramBotService.(interface {
			PreviewBotSync(context.Context, string) (service.TelegramBot, service.NotificationSnapshot, error)
		})
		if !ok {
			return plan, m.ErrUnavailable
		}
		bot, snapshot, err := checker.PreviewBotSync(ctx, call.BotID)
		if err != nil {
			return plan, operationError(err)
		}
		if !bot.Enabled || !bot.HasBotToken {
			return plan, m.ErrConflict
		}
		plan.target = map[string]any{"bot_id": bot.ID, "bot_username": bot.BotUsername, "mode": bot.Mode, "name": bot.Name}
		plan.notification = snapshot
		plan.state = snapshot
		plan.impact = "Replace the Telegram command menu and refresh the configured webhook. Polling mode removes the webhook."
		plan.verifyTool, plan.verifyOperation = "notifications", "bots"
	default:
		return plan, m.ErrInvalid
	}
	return plan, nil
}

func (b *mcpBackend) prepareCertificateChange(ctx context.Context, a authz.Actor, c m.Client, call m.Call) (opsPlan, error) {
	var plan opsPlan
	if b.d.CertificateService == nil || b.d.AgentService == nil {
		return plan, m.ErrUnavailable
	}
	agents, _, err := b.visibleAgents(ctx, a, c, nil)
	if err != nil {
		return plan, err
	}
	index := slices.IndexFunc(agents, func(agent service.AgentSummary) bool { return agent.ID == call.AgentID })
	if index < 0 {
		return plan, m.ErrForbidden
	}
	agent := agents[index]
	name := service.NodeDisplayName(agent.ID, agent.Name)
	certs, _, err := b.visibleCertificates(ctx, a, c, nil)
	if err != nil {
		return plan, err
	}
	plan.target = map[string]any{"agent_id": call.AgentID, "agent_name": name, "issuer_mode": call.IssuerMode}
	plan.verifyTool, plan.verifyOperation = "infrastructure", "certificate"
	if call.Operation == m.CertificateCreate {
		for _, cert := range certs {
			if strings.EqualFold(cert.Domain, call.Domain) && slices.Contains(cert.TargetAgentIDs, call.AgentID) {
				return plan, m.ErrConflict
			}
		}
		plan.target["domain"] = call.Domain
		plan.impact = "Create an enabled HTTPS certificate on this node."
	} else {
		index := slices.IndexFunc(certs, func(cert service.ManagedCertificate) bool { return cert.ID == call.CertificateID })
		if index < 0 || !slices.Contains(certs[index].TargetAgentIDs, call.AgentID) {
			return plan, m.ErrForbidden
		}
		cert := certs[index]
		if len(cert.TargetAgentIDs) != 1 || !cert.Enabled || cert.Scope != "domain" || cert.Usage != "https" ||
			cert.CertificateType != "acme" || cert.SelfSigned || !m.CertificateHostname(cert.Domain) ||
			cert.Status == "issuing" || cert.AgentReports[call.AgentID].Status == "issuing" ||
			(cert.IssuerMode != "local_http01" && cert.IssuerMode != "master_cf_dns") || cert.IssuerMode == call.IssuerMode {
			return plan, m.ErrConflict
		}
		plan.certificate = cert
		plan.state = cert.IssuanceSnapshot()
		plan.target["certificate_id"] = cert.ID
		plan.target["domain"] = cert.Domain
		plan.target["previous_issuer_mode"] = cert.IssuerMode
		plan.impact = "Switch the issuance mode of this HTTPS certificate. Its domain and node stay unchanged."
	}
	capability := "local_acme"
	if call.IssuerMode == "master_cf_dns" {
		capability = "cert_install"
	}
	if !slices.Contains(agent.Capabilities, capability) {
		return plan, m.ErrConflict
	}
	plan.impact += " ACME issuance consumes issuer quota and can affect HTTPS on this node."
	if call.IssuerMode == "local_http01" {
		plan.impact += " The hostname must resolve to this node with public TCP port 80 accessible."
	} else {
		plan.impact += " The control plane needs configured DNS credentials for this domain."
	}
	return plan, nil
}

func (b *mcpBackend) applyOperation(ctx context.Context, call m.Call, plan opsPlan) (m.Result, error) {
	switch call.Operation {
	case "node_retry":
		v, err := b.d.RevisionService.Retry(ctx, call.AgentID, call.Revision)
		if err != nil {
			return m.Result{}, operationError(err)
		}
		return m.Result{Status: v.ApplyStatus, Summary: "Node retry submitted.", NextStep: "Verify applied_revision via infrastructure (node).", Data: map[string]any{"agent_id": call.AgentID, "agent_name": plan.target["name"], "desired_revision": call.Revision, "retry_cycle": v.RetryCycle}}, nil
	case m.CertificateCreate, m.CertificateUpdate:
		input := service.ManagedCertificateInput{IssuerMode: &call.IssuerMode}
		var cert service.ManagedCertificate
		var err error
		if call.Operation == m.CertificateCreate {
			input.Domain = &call.Domain
			cert, err = b.d.CertificateService.Create(ctx, call.AgentID, input)
		} else {
			cert, err = b.d.CertificateService.Update(ctx, call.AgentID, call.CertificateID, input)
		}
		if err != nil {
			return m.Result{}, operationError(err)
		}
		return m.Result{Status: "accepted", Summary: "Certificate configuration saved. Issuance and node application are asynchronous.", NextStep: "Verify the certificate and node via infrastructure.", Data: map[string]any{
			"certificate_id": cert.ID, "domain": cert.Domain, "issuer_mode": cert.IssuerMode,
			"agent_name": plan.target["agent_name"], "revision": cert.Revision,
		}}, nil
	case "certificate_renew":
		cert, err := b.d.CertificateService.Issue(ctx, call.AgentID, call.CertificateID)
		if err != nil {
			return m.Result{}, operationError(err)
		}
		return m.Result{Status: cert.Status, Summary: "Certificate issuance requested.", NextStep: "Check infrastructure (certificate) for the new expiry and issuance state.", Data: map[string]any{"certificate_id": cert.ID, "target_agent_names": plan.target["target_agent_names"], "not_after": cert.NotAfter}}, nil
	case "alert_channel_test", "alert_delivery_retry":
		var d service.AlertDelivery
		var err error
		if call.Operation == "alert_channel_test" {
			d, err = b.d.AlertService.TestChannel(ctx, call.ChannelID)
		} else {
			d, err = b.d.AlertService.RetryDelivery(ctx, call.DeliveryID)
		}
		if err != nil {
			return m.Result{}, operationError(err)
		}
		if d.Status != "sent" {
			return m.Result{}, m.ErrDeliveryFailed
		}
		return m.Result{Status: d.Status, Summary: "Notification delivery: " + d.Status + ".", NextStep: "Confirm receipt at the destination before considering another send.", Data: map[string]any{"delivery_id": d.ID, "channel_id": d.ChannelID, "attempts": d.Attempts}}, nil
	case "alert_mute_set", "alert_mute_clear":
		var s service.AlertMuteState
		var err error
		if call.Operation == "alert_mute_set" {
			s, err = b.d.AlertService.SetMute(ctx, service.AlertMuteInput{DurationSeconds: call.DurationSeconds, Reason: "MCP " + call.ID})
		} else {
			s, err = b.d.AlertService.ClearMute(ctx)
		}
		if err != nil {
			return m.Result{}, operationError(err)
		}
		return muteResult(s), nil
	case "telegram_bot_sync":
		bot, err := b.d.TelegramBotService.SyncBotCommands(ctx, call.BotID)
		if err != nil {
			return m.Result{}, operationError(err)
		}
		return m.Result{Status: "synced", Summary: "Telegram menu synchronized.", NextStep: "Check bot identity and runtime with notifications (bots) and, if authorized, diagnose (telegram).", Data: map[string]any{"bot_id": bot.ID, "mode": bot.Mode}}, nil
	}
	return m.Result{}, m.ErrInvalid
}
