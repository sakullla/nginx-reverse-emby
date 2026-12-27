package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

const (
	tgServiceQuery       = "svc_query"
	tgActServiceDiagnose = "svc_diag"
	tgActServiceRetry    = "svc_retry"
	tgActServiceEnable   = "svc_enable"
	tgActServiceDisable  = "svc_disable"
	tgActMuteSet         = "mute_set"
	tgActMuteClear       = "mute_clear"
	tgActMCPRevoke       = "mcp_revoke"
)

type telegramCallbackToken struct {
	MuteSnapshot    *string // nil for alert shortcuts, which never preview an existing mute
	MutedUntil      string
	DetailLink      string
	BotID           string
	ChatID          string
	Kind            string
	TargetID        string
	TargetLabel     string
	DurationSeconds int
	ExpiresAt       time.Time
}

type telegramConfirmToken struct {
	MuteSnapshot    string
	DetailLink      string
	Version         string
	BotID           string
	ChatID          string
	RequesterUserID string
	Kind            string
	TargetID        string
	TargetLabel     string
	DurationSeconds int
	ExpiresAt       time.Time
	Consumed        bool
}

func (s *TelegramBotService) issueActionToken(tok telegramCallbackToken, ttl time.Duration) string {
	now := s.now().UTC()
	tok.ExpiresAt = now.Add(ttl)
	id := randomTelegramToken(9) // 12 chars -> "a:<12>" = 14 bytes (<< 64 bytes)

	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.callbackTokens) >= telegramMaxCallbackTokens {
		for k, v := range s.callbackTokens {
			if !v.ExpiresAt.After(now) {
				delete(s.callbackTokens, k)
			}
		}
		if len(s.callbackTokens) >= telegramMaxCallbackTokens {
			// Evict arbitrary expired/oldest entries to stay bounded.
			removed := 0
			for k := range s.callbackTokens {
				delete(s.callbackTokens, k)
				removed++
				if removed >= 256 {
					break
				}
			}
		}
	}
	s.callbackTokens[id] = tok
	return id
}

// A new grant for the same chat must not revive earlier buttons or confirmations.
func (s *TelegramBotService) invalidateChatActions(botID, chatID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, tok := range s.callbackTokens {
		if tok.BotID == botID && tok.ChatID == chatID {
			delete(s.callbackTokens, id)
		}
	}
	for id, tok := range s.confirmTokens {
		if tok.BotID == botID && tok.ChatID == chatID {
			delete(s.confirmTokens, id)
		}
	}
}

func (s *TelegramBotService) lookupActionToken(id string) (telegramCallbackToken, bool) {
	now := s.now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	tok, ok := s.callbackTokens[id]
	if !ok {
		return telegramCallbackToken{}, false
	}
	if !tok.ExpiresAt.After(now) {
		delete(s.callbackTokens, id)
		return telegramCallbackToken{}, false
	}
	return tok, true
}

func (s *TelegramBotService) issueConfirmToken(tok telegramConfirmToken) string {
	now := s.now().UTC()
	tok.ExpiresAt = now.Add(telegramConfirmTTL)
	tok.Consumed = false
	id := randomTelegramToken(9) // "c:<12>" or "x:<12>" = 14 bytes

	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.confirmTokens) >= telegramMaxCallbackTokens {
		for k, v := range s.confirmTokens {
			if v.Consumed || !v.ExpiresAt.After(now) {
				delete(s.confirmTokens, k)
			}
		}
		if len(s.confirmTokens) >= telegramMaxCallbackTokens {
			return ""
		}
	}
	s.confirmTokens[id] = tok
	return id
}

func (s *TelegramBotService) consumeConfirmToken(id, botID, chatID, userID string) (telegramConfirmToken, string) {
	now := s.now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	tok, ok := s.confirmTokens[id]
	if !ok {
		return telegramConfirmToken{}, "not_found"
	}
	if tok.Consumed {
		delete(s.confirmTokens, id)
		return telegramConfirmToken{}, "replayed"
	}
	if !tok.ExpiresAt.After(now) {
		delete(s.confirmTokens, id)
		return telegramConfirmToken{}, "expired"
	}
	if tok.BotID != botID || tok.ChatID != chatID {
		return telegramConfirmToken{}, "chat_mismatch"
	}
	if tok.RequesterUserID != userID {
		return telegramConfirmToken{}, "requester_mismatch"
	}
	tok.Consumed = true
	delete(s.confirmTokens, id)
	return tok, ""
}

func (s *TelegramBotService) handleIncomingCallback(ctx context.Context, bot storage.TelegramBotRow, sec map[string]string, cb *telegramCallbackQuery) {
	if cb == nil || cb.Message == nil {
		return
	}
	started := s.now()
	chatID := strconv.FormatInt(cb.Message.Chat.ID, 10)
	userID := strconv.FormatInt(cb.From.ID, 10)
	username := strings.TrimSpace(cb.From.Username)
	msgID := cb.Message.MessageID
	data := strings.TrimSpace(cb.Data)
	// An alert is a permanent record. Open its controls in a new message
	// rather than replacing the event with a menu or a confirmation.
	if plain, fromAlert := strings.CutPrefix(data, "v:"); fromAlert {
		data = plain
		msgID = 0
	}

	answer := func(text string, alert bool) {
		_ = s.callAnswerCallbackQuery(ctx, bot.APIBaseURL, sec["bot_token"], sec["proxy_url"], cb.ID, text, alert)
	}

	bindingRow, found, err := s.store.GetTelegramBotBindingByChat(ctx, bot.ID, chatID)
	if err != nil || !found || !bindingRow.Enabled || cb.From.IsBot || bindingRow.ChatType != cb.Message.Chat.Type || !validTelegramIdentity(cb.Message.Chat.Type, chatID, userID) {
		s.auditTelegram(ctx, authz.Actor{ID: "telegram:" + userID, Username: username}, "telegram.bot.unauthorized", bot.ID, "denied", "not_whitelisted", map[string]any{
			"chat_id": maskTelegramID(chatID),
			"user_id": maskTelegramID(userID),
			"trigger": "callback",
		})
		answer("⛔ 当前会话未授权", true)
		return
	}

	binding := telegramBindingFromRow(bindingRow)
	access, accessErr := s.resolveBindingAccess(ctx, binding)
	if accessErr != nil || !access.CanRead {
		s.auditTelegram(ctx, authz.Actor{ID: "telegram:" + userID, Username: username}, "telegram.bot.callback", bot.ID, "denied", "issuer_forbidden", map[string]any{
			"chat_id": maskTelegramID(chatID),
			"user_id": maskTelegramID(userID),
		})
		answer("⛔ 授权已失效或权限不足", true)
		return
	}

	access.CanOperate = access.CanUserWrite(userID)
	access.CanRevokeMCP = access.CanOperate && access.CanRevokeMCP
	switch {
	case strings.HasPrefix(data, "n:"):
		answer("", false)
		card := s.handleNavigationCallback(ctx, bot, access, data)
		result, errClass := "succeeded", ""
		if err := s.editOrSendCard(ctx, bot, sec, chatID, msgID, card); err != nil {
			result, errClass = "failed", "telegram_send_failed"
		}
		// Ignore untrusted suffixes, including opaque search references.
		action, _, _ := strings.Cut(strings.TrimPrefix(data, "n:"), ":")
		s.auditTelegram(ctx, access.Actor, "telegram.bot.callback", bot.ID, result, errClass, map[string]any{
			"chat_id":     maskTelegramID(chatID),
			"user_id":     maskTelegramID(userID),
			"action":      "n:" + telegramLabel(action, 8),
			"duration_ms": s.now().Sub(started).Milliseconds(),
		})

	case strings.HasPrefix(data, "a:"):
		tokenID := strings.TrimPrefix(data, "a:")
		tok, ok := s.lookupActionToken(tokenID)
		if !ok || tok.BotID != bot.ID || tok.ChatID != chatID || tok.Kind == tgServiceQuery {
			answer("操作已过期，请刷新卡片重试。", true)
			return
		}
		if !access.CanUserWrite(userID) {
			s.auditTelegram(ctx, access.Actor, "telegram.bot.callback", bot.ID, "denied", "write_permission_denied", map[string]any{
				"chat_id": maskTelegramID(chatID),
				"user_id": maskTelegramID(userID),
				"action":  tok.Kind,
				"target":  tok.TargetID,
			})
			answer("⛔ 权限不足：仅授权的运维操作成员可执行此写操作。", true)
			return
		}
		if tok.Kind == tgActMCPRevoke && !access.CanRevokeMCP {
			s.auditTelegram(ctx, access.Actor, "telegram.bot.callback", bot.ID, "denied", "mcp_revoke_denied", map[string]any{
				"chat_id": maskTelegramID(chatID),
				"user_id": maskTelegramID(userID),
				"target":  tok.TargetID,
			})
			answer("⛔ 权限不足：撤销 MCP 客户端需要系统管理员权限。", true)
			return
		}
		if tok.Kind == tgActServiceDiagnose {
			s.startAsyncServiceDiagnose(ctx, bot, sec, access, cb.ID, chatID, userID, msgID, tok)
			return
		}
		var version string
		if tok.Kind == tgActServiceEnable || tok.Kind == tgActServiceDisable || tok.Kind == tgActServiceRetry {
			svcID, err := strconv.Atoi(tok.TargetID)
			if err != nil || svcID <= 0 || s.services == nil {
				answer("服务不可用", true)
				return
			}
			view, err := s.services.Get(ctx, svcID)
			if err != nil || !s.isServiceVisible(ctx, access, view) {
				answer("服务不存在或无权操作", true)
				return
			}
			if view.Status == ServiceStatusDeleting || view.Status == ServiceStatusDeleted {
				answer("服务正在删除或已删除，请刷新列表。", true)
				return
			}
			// A retry shortcut may be up to a day old. Confirm the current
			// name and bind the write to the version actually shown.
			version = view.Version
			tok.TargetLabel = view.Name
			if tok.DetailLink == "" {
				tok.DetailLink = serviceDetailLink(svcID, 1, "")
			}
		}
		var muteSnapshot string
		if tok.Kind == tgActMuteSet || tok.Kind == tgActMuteClear {
			alerts := s.getAlertAPI()
			if alerts == nil {
				answer("告警服务暂不可用。", true)
				return
			}
			mute, err := alerts.GetMute(ctx)
			if err != nil {
				answer("未能读取静默状态。", true)
				return
			}
			if tok.MuteSnapshot == nil && mute.Active {
				answer("已有全局静默，请通过 /mute 查看或调整。", true)
				return
			}
			if (tok.MuteSnapshot != nil && *tok.MuteSnapshot != mute.Snapshot) || (tok.Kind == tgActMuteClear && !mute.Active) {
				answer("静默状态已变更，请通过 /mute 查看最新状态。", true)
				return
			}
			muteSnapshot = mute.Snapshot
			tok.MutedUntil = mute.MutedUntil
		}
		confirmID := s.issueConfirmToken(telegramConfirmToken{
			MuteSnapshot:    muteSnapshot,
			DetailLink:      tok.DetailLink,
			Version:         version,
			BotID:           bot.ID,
			ChatID:          chatID,
			RequesterUserID: userID,
			Kind:            tok.Kind,
			TargetID:        tok.TargetID,
			TargetLabel:     tok.TargetLabel,
			DurationSeconds: tok.DurationSeconds,
		})
		if confirmID == "" {
			answer("待确认的操作过多，请稍后重试。", true)
			return
		}
		card := s.renderConfirmCard(tok, confirmID)
		answer("请在 60 秒内确认此操作", false)
		result, errClass := "succeeded", ""
		if err := s.editOrSendCard(ctx, bot, sec, chatID, msgID, card); err != nil {
			s.consumeConfirmToken(confirmID, bot.ID, chatID, userID)
			result, errClass = "failed", "telegram_send_failed"
		}
		s.auditTelegram(ctx, access.Actor, "telegram.bot.confirm_prompted", bot.ID, result, errClass, map[string]any{
			"chat_id": maskTelegramID(chatID),
			"user_id": maskTelegramID(userID),
			"action":  tok.Kind,
			"target":  tok.TargetID,
		})

	case strings.HasPrefix(data, "c:"):
		confirmID := strings.TrimPrefix(data, "c:")
		tok, reason := s.consumeConfirmToken(confirmID, bot.ID, chatID, userID)
		if reason != "" {
			s.auditTelegram(ctx, access.Actor, "telegram.bot.confirm_denied", bot.ID, "denied", reason, map[string]any{
				"chat_id": maskTelegramID(chatID),
				"user_id": maskTelegramID(userID),
				"reason":  reason,
			})
			switch reason {
			case "requester_mismatch":
				answer("⛔ 仅原发起人可确认此操作。", true)
			case "expired":
				answer("⏱️ 确认已超时（60 秒），请重新发起操作。", true)
			case "replayed":
				answer("⚠️ 该操作已处理，请勿重复点击。", true)
			default:
				answer("操作已处理或已过期，请重新发起。", true)
			}
			return
		}
		if !access.CanUserWrite(userID) || (tok.Kind == tgActMCPRevoke && !access.CanRevokeMCP) {
			s.auditTelegram(ctx, access.Actor, "telegram.bot.confirm_denied", bot.ID, "denied", "permission_denied", map[string]any{
				"chat_id": maskTelegramID(chatID),
				"user_id": maskTelegramID(userID),
				"action":  tok.Kind,
				"target":  tok.TargetID,
			})
			answer("⛔ 权限不足，已拒绝执行。", true)
			return
		}
		card, execErr := s.executeConfirmedAction(ctx, bot.ID, access, tok)
		if execErr != nil {
			s.auditTelegram(ctx, access.Actor, "telegram.bot.confirm_executed", bot.ID, "failed", "execution_failed", map[string]any{
				"chat_id":     maskTelegramID(chatID),
				"user_id":     maskTelegramID(userID),
				"action":      tok.Kind,
				"target":      tok.TargetID,
				"duration_ms": s.now().Sub(started).Milliseconds(),
			})
			answer("❌ 操作执行失败", false)
		} else {
			s.auditTelegram(ctx, access.Actor, "telegram.bot.confirm_executed", bot.ID, "succeeded", "", map[string]any{
				"chat_id":     maskTelegramID(chatID),
				"user_id":     maskTelegramID(userID),
				"action":      tok.Kind,
				"target":      tok.TargetID,
				"duration_ms": s.now().Sub(started).Milliseconds(),
			})
			answer("✅ 操作已执行", false)
		}
		_ = s.editOrSendCard(ctx, bot, sec, chatID, msgID, card)

	case strings.HasPrefix(data, "x:"):
		confirmID := strings.TrimPrefix(data, "x:")
		tok, reason := s.consumeConfirmToken(confirmID, bot.ID, chatID, userID)
		if reason != "" {
			if reason == "requester_mismatch" {
				answer("仅原发起人可取消此操作。", true)
			} else {
				answer("操作已处理或已过期。", true)
			}
			return
		}
		answer("已取消操作", false)
		s.auditTelegram(ctx, access.Actor, "telegram.bot.confirm_cancelled", bot.ID, "succeeded", "", map[string]any{
			"chat_id": maskTelegramID(chatID), "user_id": maskTelegramID(userID), "action": tok.Kind, "target": tok.TargetID,
		})
		_ = s.editOrSendCard(ctx, bot, sec, chatID, msgID, tok.back("↩️ 已取消操作 · "+telegramText(tok.TargetLabel, 64)))

	default:
		answer("不支持的操作", false)
	}
}

func (s *TelegramBotService) handleNavigationCallback(ctx context.Context, bot storage.TelegramBotRow, access telegramEffectiveAccess, data string) telegramCard {
	parts := strings.Split(data, ":")
	if len(parts) < 2 {
		return s.renderStatusCard(ctx, bot.ID, access)
	}
	page := 1
	if len(parts) >= 3 {
		if parsed, err := strconv.Atoi(parts[2]); err == nil && parsed > 0 && parsed <= math.MaxInt/telegramPageSize {
			page = parsed
		}
	}
	switch parts[1] {
	case "st":
		return s.renderStatusCard(ctx, bot.ID, access)
	case "hp":
		return s.renderHelpCard(bot, access)
	case "sv":
		filter := ""
		if len(parts) == 4 {
			filter = parts[3]
		}
		return s.renderServicesCard(ctx, bot.ID, access, page, filter)
	case "sd":
		if len(parts) < 3 {
			return telegramProblem("缺少服务编号。")
		}
		id, err := strconv.Atoi(parts[2])
		if err != nil || id <= 0 {
			return telegramProblem("无效的服务编号。")
		}
		origin := 1
		if len(parts) >= 4 {
			if n, err := strconv.Atoi(parts[3]); err == nil && n > 0 {
				origin = n
			}
		}
		filter := ""
		if len(parts) == 5 && (parts[4] == "attention" || len(parts[4]) == 12) {
			filter = parts[4]
		}
		return s.renderServiceDetailCard(ctx, bot.ID, access, id, origin, filter)
	case "nd":
		return s.renderNodesCard(ctx, access, page)
	case "ct":
		return s.renderCertsCard(ctx, access, page)
	case "al", "af":
		return s.renderAlertsCard(ctx, access, page, parts[1] == "af")
	case "mt":
		return s.renderMuteCard(ctx, bot.ID, access)
	case "mc":
		return s.renderMCPCard(ctx, bot.ID, access, page)
	case "ma":
		return s.renderMCPAuditCard(ctx, access, page)
	default:
		return s.renderStatusCard(ctx, bot.ID, access)
	}
}

func (s *TelegramBotService) renderConfirmCard(tok telegramCallbackToken, confirmID string) telegramCard {
	target := telegramText(tok.TargetLabel, 80)
	if tok.DetailLink != "" && strings.HasPrefix(tok.DetailLink, "n:sd:") {
		target = "#" + telegramText(tok.TargetID, 24) + " " + target
	}
	var action, impact string
	switch tok.Kind {
	case tgActServiceDisable:
		action = "停用服务"
		impact = "停止转发流量，现有连接可能中断。"
	case tgActServiceEnable:
		action = "启用服务"
		impact = "向目标节点下发配置，恢复转发。"
	case tgActServiceRetry:
		action = "重试应用"
		impact = "重新下发当前服务配置，可能触发证书重签。"
	case tgActMuteSet:
		action = "开启全局静默"
		if tok.MutedUntil != "" {
			action = "调整全局静默"
			target = "当前静默至 " + s.displayClock.timestamp(tok.MutedUntil) + "\n确认后改为从现在起 " + target
		}
		impact = "所有渠道暂停推送，告警仍会记录。"
	case tgActMuteClear:
		action = "解除全局静默"
		target = "当前静默至 " + s.displayClock.timestamp(tok.MutedUntil)
		impact = "所有渠道恢复推送后续告警。"
	case tgActMCPRevoke:
		action = "紧急撤销 MCP 客户端"
		target += "\n<code>" + telegramText(tok.TargetID, 64) + "</code>"
		impact = "访问令牌立即失效，无法撤销此操作。"
	}
	return telegramCard{
		Text:    fmt.Sprintf("⚠️ <b>%s</b>\n%s\n\n%s\n<i>仅原发起人可在 60 秒内确认。</i>", action, target, impact),
		Buttons: [][]TelegramInlineButton{{{Text: "↩️ 取消", CallbackData: "x:" + confirmID}, {Text: "✅ 确认执行", CallbackData: "c:" + confirmID}}},
	}
}

func (tok telegramConfirmToken) back(text string) telegramCard {
	link := tok.DetailLink
	switch tok.Kind {
	case tgActMuteSet, tgActMuteClear:
		return telegramBack(text, "🔇 静默设置", "n:mt")
	case tgActMCPRevoke:
		if link == "" {
			link = "n:mc:1"
		}
		return telegramBack(text, "🤖 返回 MCP", link)
	default:
		if link == "" {
			link = "n:sd:" + tok.TargetID
		}
		return telegramBack(text, "📋 返回服务详情", link)
	}
}

func (s *TelegramBotService) telegramMutationContext(ctx context.Context, botID string, access telegramEffectiveAccess) context.Context {
	actor := access.Actor
	userID := strings.TrimSpace(actor.ID)
	if userID == "" {
		userID = "telegram:" + strings.TrimSpace(botID)
	}
	ctx = storage.WithQuotaActor(ctx, storage.QuotaActor{
		UserID:        userID,
		SessionID:     actor.SessionID,
		CorrelationID: "telegram:" + strings.TrimSpace(botID),
		Bootstrap:     actor.Bootstrap,
	})
	ctx = WithServiceChangeSource(ctx, "telegram", strings.TrimSpace(botID))
	ctx = WithResourceAuthorizer(ctx, func(checkCtx context.Context, kind, id string) error {
		if !access.CanOperate {
			return authz.ErrForbidden
		}
		if s.accessManager != nil {
			groupID, err := s.accessManager.ResourceGroup(checkCtx, kind, id)
			if err != nil {
				return err
			}
			if !access.CanAccessGroup(groupID) {
				return authz.ErrForbidden
			}
			if !actor.Bootstrap {
				return s.accessManager.AuthorizeResource(checkCtx, actor, authz.PermissionResourceWrite, kind, id)
			}
			return nil
		}
		if access.RestrictGroups && !access.CanAccessGroup(authz.DefaultResourceGroup) {
			return authz.ErrForbidden
		}
		return nil
	})
	return ctx
}

func (s *TelegramBotService) executeConfirmedAction(ctx context.Context, botID string, access telegramEffectiveAccess, tok telegramConfirmToken) (telegramCard, error) {
	mutCtx := s.telegramMutationContext(ctx, botID, access)
	switch tok.Kind {
	case tgActServiceEnable, tgActServiceDisable, tgActServiceRetry:
		if s.services == nil {
			return telegramProblem("服务中心暂不可用。"), errors.New("service center unavailable")
		}
		id, err := strconv.Atoi(tok.TargetID)
		if err != nil || id <= 0 {
			return telegramProblem("无效的服务编号。"), ErrInvalidArgument
		}
		view, err := s.services.Get(mutCtx, id)
		if err != nil || !s.isServiceVisible(mutCtx, access, view) {
			return telegramProblem("服务不存在或无权操作。"), ErrTelegramForbidden
		}
		if view.Version != tok.Version || view.Status == ServiceStatusDeleting || view.Status == ServiceStatusDeleted {
			return tok.back("服务已变更，请查看最新状态再操作。"), ErrServiceVersionConflict
		}
		if tok.Version != "" {
			mutCtx = WithServiceVersion(mutCtx, tok.Version)
		}
		label := fmt.Sprintf("<b>#%d %s</b>", view.ID, telegramText(view.Name, 80))
		var result string
		if tok.Kind == tgActServiceRetry {
			_, err = s.services.Retry(mutCtx, id)
			result = "🔁 已触发服务 " + label + " 重新下发配置。"
		} else {
			enabled := tok.Kind == tgActServiceEnable
			_, err = s.services.Patch(mutCtx, id, ServicePatch{Enabled: &enabled})
			verb := "停用"
			if enabled {
				verb = "启用"
			}
			result = "✅ 已提交" + verb + "请求 · " + label
		}
		if err != nil {
			if errors.Is(err, ErrServiceVersionConflict) {
				return tok.back("服务已变更，请查看最新状态再操作。"), err
			}
			return tok.back("未能应用变更，请在面板查看服务状态。"), err
		}
		return tok.back(result), nil
	case tgActMuteSet, tgActMuteClear:
		alerts := s.getAlertAPI()
		if alerts == nil {
			return telegramProblem("告警服务暂不可用。"), errors.New("alert service unavailable")
		}
		mutCtx = storage.WithExpectedAlertMute(mutCtx, tok.MuteSnapshot)
		var state AlertMuteState
		var err error
		if tok.Kind == tgActMuteClear {
			_, err = alerts.ClearMute(mutCtx)
		} else {
			state, err = alerts.SetMute(mutCtx, AlertMuteInput{DurationSeconds: tok.DurationSeconds, Reason: "Telegram Bot 快捷静默"})
		}
		if errors.Is(err, storage.ErrAlertMuteChanged) {
			return tok.back("静默状态已变更，请查看最新状态再操作。"), err
		}
		if err != nil {
			return tok.back("更改静默失败，请核对当前状态。"), err
		}
		if tok.Kind == tgActMuteClear {
			return tok.back("🔊 已解除全局静默，恢复推送后续告警。"), nil
		}
		return tok.back("🔇 全局告警已静默至 " + s.displayClock.timestamp(state.MutedUntil)), nil
	case tgActMCPRevoke:
		ctrl := s.getMCPController()
		if ctrl == nil {
			return telegramProblem("MCP 暂不可用。"), errors.New("mcp unavailable")
		}
		revoked, err := ctrl.RevokeClient(ctx, access.Actor, tok.TargetID)
		if err != nil {
			return tok.back("撤销失败，请核对客户端状态与管理权限。"), err
		}
		return tok.back(fmt.Sprintf("✅ 已撤销 <b>%s</b> 的 MCP 访问权限，原令牌已失效。", telegramText(revoked.Name, 80))), nil
	default:
		return telegramProblem("不支持的操作。"), ErrInvalidArgument
	}
}

// --- Async Service Diagnostics (15s timeout, non-blocking callback ACK) ---

func (s *TelegramBotService) startAsyncServiceDiagnose(
	ctx context.Context,
	bot storage.TelegramBotRow,
	sec map[string]string,
	access telegramEffectiveAccess,
	callbackQueryID string,
	chatID string,
	userID string,
	msgID int64,
	tok telegramCallbackToken,
) {
	svcID, err := strconv.Atoi(tok.TargetID)
	if err != nil || svcID <= 0 || s.services == nil || s.tasks == nil {
		_ = s.callAnswerCallbackQuery(ctx, bot.APIBaseURL, sec["bot_token"], sec["proxy_url"], callbackQueryID, "诊断服务不可用", true)
		return
	}
	view, err := s.services.Get(ctx, svcID)
	if err != nil || !s.isServiceVisible(ctx, access, view) {
		_ = s.callAnswerCallbackQuery(ctx, bot.APIBaseURL, sec["bot_token"], sec["proxy_url"], callbackQueryID, "⛔ 服务不存在或无权诊断", true)
		return
	}
	taskReq, err := ServiceDiagnoseTask(view)
	if err != nil {
		_ = s.callAnswerCallbackQuery(ctx, bot.APIBaseURL, sec["bot_token"], sec["proxy_url"], callbackQueryID, "当前服务不支持诊断，请刷新详情。", true)
		return
	}

	// Immediately answer callback query to stop Telegram client spinner!
	_ = s.callAnswerCallbackQuery(ctx, bot.APIBaseURL, sec["bot_token"], sec["proxy_url"], callbackQueryID, "正在运行链路诊断…", false)

	taskReq.TTL = min(taskReq.TTL, s.diagnoseTimeout)
	progressText := fmt.Sprintf("🔎 <b>#%d %s</b> · 正在诊断，最长 %d 秒…", view.ID, telegramText(view.Name, 80), int(taskReq.TTL.Seconds()))
	threadID, _ := ctx.Value(telegramThreadKey{}).(int64)
	statusMsgID := msgID
	if statusMsgID <= 0 {
		payload := map[string]any{"chat_id": chatID, "text": progressText, "parse_mode": "HTML", "disable_web_page_preview": true}
		if threadID > 0 {
			payload["message_thread_id"] = threadID
		}
		if sentID, sendErr := s.callSendMessageReturningID(ctx, bot.APIBaseURL, sec["bot_token"], sec["proxy_url"], payload); sendErr == nil && sentID > 0 {
			statusMsgID = sentID
		}
	} else {
		_ = s.editOrSendCard(ctx, bot, sec, chatID, statusMsgID, telegramCard{Text: progressText})
	}

	secCopy := cloneStringMap(sec)
	if !s.spawnBackground(func() {
		defer clearStringMap(secCopy)

		started := s.now()
		diagCtx, cancel := context.WithTimeout(s.rootCtx, taskReq.TTL)
		defer cancel()

		task, dispatchErr := s.tasks.CreateAndDispatchContext(diagCtx, taskReq)
		var card telegramCard
		resultStatus := "succeeded"
		errClass := ""

		if dispatchErr != nil {
			resultStatus, errClass = "failed", "dispatch_failed"
			card.Text = fmt.Sprintf("❌ <b>#%d %s</b> · 诊断下发失败\n请检查入口节点是否在线。", view.ID, telegramText(view.Name, 80))
		} else {
			doneTask, waitErr := s.tasks.WaitForTask(diagCtx, task.ID)
			if waitErr != nil && (doneTask.State != "failed" || doneTask.Error == taskDeadlineExceededError || diagCtx.Err() != nil) {
				resultStatus, errClass = "failed", "diagnose_timeout"
				card.Text = fmt.Sprintf("❌ <b>#%d %s</b> · 诊断超时或中断\n请稍后重试。", view.ID, telegramText(view.Name, 80))
			} else {
				card = formatTelegramDiagnoseResult(view, doneTask)
				if doneTask.State != "completed" {
					resultStatus, errClass = "failed", "diagnose_failed"
				}
			}
		}
		link := tok.DetailLink
		if link == "" {
			link = serviceDetailLink(view.ID, 1, "")
		}
		card = telegramBack(card.Text, "📋 返回服务详情", link)
		replyCtx, replyCancel := context.WithTimeout(s.rootCtx, s.requestTimeout)
		if threadID > 0 {
			replyCtx = context.WithValue(replyCtx, telegramThreadKey{}, threadID)
		}
		if err := s.editOrSendCard(replyCtx, bot, secCopy, chatID, statusMsgID, card); err != nil {
			resultStatus, errClass = "failed", "telegram_send_failed"
		}
		replyCancel()

		s.auditTelegram(s.rootCtx, access.Actor, "telegram.bot.service_diagnosed", bot.ID, resultStatus, errClass, map[string]any{
			"chat_id":     maskTelegramID(chatID),
			"user_id":     maskTelegramID(userID),
			"service_id":  view.ID,
			"duration_ms": s.now().Sub(started).Milliseconds(),
		})
	}) {
		clearStringMap(secCopy)
	}
}

func formatTelegramDiagnoseResult(view ServiceView, task TaskRecord) telegramCard {
	var b strings.Builder
	fmt.Fprintf(&b, "🔎 <b>#%d %s</b> · 链路诊断\n", view.ID, telegramText(view.Name, 80))
	if task.State != "completed" {
		b.WriteString("❌ 诊断失败，请查看节点状态并重试。")
		return telegramCard{Text: b.String()}
	}
	// Modern agents send a summary object. Older ones used a short text and
	// top-level counters. Never expose samples, target URLs or raw errors.
	summary, structured := task.Result["summary"].(map[string]any)
	if !structured {
		summary = task.Result
		if text, ok := summary["summary"].(string); ok && strings.TrimSpace(text) != "" {
			b.WriteString(telegramText(text, 120) + "\n")
		}
	}
	succeeded := intConfigValue(summary, "succeeded", -1)
	failed := intConfigValue(summary, "failed", 0)
	if succeeded >= 0 && succeeded+failed > 0 {
		fmt.Fprintf(&b, "成功 %d · 失败 %d\n", succeeded, failed)
	} else if structured || len(task.Result) == 0 {
		b.WriteString("没有可用样本，请检查节点和后端配置。\n")
	} else if state, ok := summary["status"].(string); ok {
		b.WriteString(telegramServiceStatus(state) + "\n")
	}
	if succeeded != 0 {
		for _, key := range []string{"avg_latency_ms", "latency_ms"} {
			ms, err := strconv.ParseFloat(stringConfigValue(summary, key), 64)
			if err == nil && ms >= 0 && ms < 1e9 {
				label := "平均延迟"
				if key == "latency_ms" {
					label = "延迟"
				}
				fmt.Fprintf(&b, "%s %.1f ms", label, ms)
				break
			}
		}
	}
	return telegramCard{Text: strings.TrimSpace(b.String())}
}

// --- AlertService Inline Keyboard Integration (R3 + R5) ---

// BuildAlertInlineKeyboard implements TelegramBotResolver. It returns contextual
// inline buttons ONLY when botID is enabled and chatID is an active whitelisted
// binding on that bot.
func (s *TelegramBotService) BuildAlertInlineKeyboard(ctx context.Context, botID, chatID string, event AlertEvent) [][]TelegramInlineButton {
	if s == nil || s.store == nil {
		return nil
	}
	botRow, found, err := s.store.GetTelegramBot(ctx, botID)
	if err != nil || !found || !botRow.Enabled {
		return nil
	}
	bindingRow, found, err := s.store.GetTelegramBotBindingByChat(ctx, botID, chatID)
	if err != nil || !found || !bindingRow.Enabled {
		return nil
	}
	access, err := s.resolveBindingAccess(ctx, telegramBindingFromRow(bindingRow))
	if err != nil || !access.CanRead {
		return nil
	}
	nav := func(label, link string) TelegramInlineButton {
		return TelegramInlineButton{Text: label, CallbackData: "v:" + link}
	}
	action := func(label string, tok telegramCallbackToken) TelegramInlineButton {
		tok.BotID, tok.ChatID = botID, chatID
		return nav(label, "a:"+s.issueActionToken(tok, telegramAlertActionTTL))
	}
	id := extractAlertServiceID(event)
	var primary, secondary []TelegramInlineButton
	switch {
	case strings.HasPrefix(event.EventType, "mcp."):
		if id > 0 {
			primary = append(primary, nav("📋 查看该服务", serviceDetailLink(id, 1, "")))
		}
		if access.Actor.Has(authz.PermissionSystemAdmin) {
			primary = append(primary, nav("🤖 查看 MCP", "n:mc:1"))
		}
		clientID := strings.TrimSpace(stringConfigValue(event.Details, "client_id"))
		if access.CanRevokeMCP && clientID != "" && event.EventType != AlertEventMCPClientRevoked {
			name := strings.TrimSpace(stringConfigValue(event.Details, "client_name"))
			if name == "" {
				name = clientID
			}
			secondary = append(secondary, action("🚫 撤销该客户端", telegramCallbackToken{Kind: tgActMCPRevoke, TargetID: clientID, TargetLabel: name}))
		}
	case id > 0:
		primary = append(primary, nav("📋 查看服务", serviceDetailLink(id, 1, "")))
		if access.CanOperate {
			primary = append(primary, action("🔎 运行诊断", telegramCallbackToken{Kind: tgActServiceDiagnose, TargetID: strconv.Itoa(id)}))
			secondary = append(secondary, action("🔁 重试应用", telegramCallbackToken{Kind: tgActServiceRetry, TargetID: strconv.Itoa(id)}))
		}
	case strings.HasPrefix(event.EventType, "node.") || strings.HasPrefix(event.EventType, "traffic."):
		primary = append(primary, nav("🖥️ 查看节点", "n:nd:1"))
	case strings.HasPrefix(event.EventType, "cert."):
		primary = append(primary, nav("🔐 查看证书", "n:ct:1"))
	}
	if len(primary) == 0 {
		primary = append(primary, nav("📊 运行总览", "n:st"))
	}
	if access.CanOperate {
		mute := action("🔇 全局静默 1 小时", telegramCallbackToken{Kind: tgActMuteSet, TargetID: "3600", TargetLabel: "1 小时", DurationSeconds: 3600})
		if len(secondary) == 0 {
			primary = append(primary, mute)
		} else {
			secondary = append(secondary, mute)
		}
	}
	rows := [][]TelegramInlineButton{primary}
	if len(secondary) > 0 {
		rows = append(rows, secondary)
	}
	return rows
}

func extractAlertServiceID(event AlertEvent) int {
	if event.Details != nil {
		if id := intConfigValue(event.Details, "service_id", 0); id > 0 {
			return id
		}
	}
	if event.EventType == AlertEventBackendUnhealthy || event.EventType == AlertEventBackendRecovered || event.EventType == AlertEventMCPServiceChanged {
		if id, err := strconv.Atoi(strings.TrimSpace(event.TargetID)); err == nil && id > 0 {
			return id
		}
	}
	return 0
}
