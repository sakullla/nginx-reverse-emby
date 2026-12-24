package service

import (
	"context"
	"errors"
	"fmt"
	"html"
	"strconv"
	"strings"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

const (
	tgActServiceDiagnose = "svc_diag"
	tgActServiceRetry    = "svc_retry"
	tgActServiceEnable   = "svc_enable"
	tgActServiceDisable  = "svc_disable"
	tgActMuteSet         = "mute_set"
	tgActMuteClear       = "mute_clear"
	tgActMCPRevoke       = "mcp_revoke"
)

type telegramCallbackToken struct {
	BotID           string
	ChatID          string
	Kind            string
	TargetID        string
	TargetLabel     string
	DurationSeconds int
	ExpiresAt       time.Time
}

type telegramConfirmToken struct {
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
		card := s.handleNavigationCallback(ctx, bot, access, data)
		answer("", false)
		_ = s.editOrSendCard(ctx, bot, sec, chatID, msgID, card)
		s.auditTelegram(ctx, access.Actor, "telegram.bot.callback", bot.ID, "succeeded", "", map[string]any{
			"chat_id":     maskTelegramID(chatID),
			"user_id":     maskTelegramID(userID),
			"action":      data,
			"duration_ms": s.now().Sub(started).Milliseconds(),
		})

	case strings.HasPrefix(data, "a:"):
		tokenID := strings.TrimPrefix(data, "a:")
		tok, ok := s.lookupActionToken(tokenID)
		if !ok || tok.BotID != bot.ID || tok.ChatID != chatID {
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
		// High-risk / mutating action -> issue 60s original-requester confirmation card.
		confirmID := s.issueConfirmToken(telegramConfirmToken{
			BotID:           bot.ID,
			ChatID:          chatID,
			RequesterUserID: userID,
			Kind:            tok.Kind,
			TargetID:        tok.TargetID,
			TargetLabel:     tok.TargetLabel,
			DurationSeconds: tok.DurationSeconds,
		})
		card := renderConfirmCard(tok, confirmID)
		answer("请在 60 秒内确认此操作", false)
		_ = s.editOrSendCard(ctx, bot, sec, chatID, msgID, card)
		s.auditTelegram(ctx, access.Actor, "telegram.bot.confirm_prompted", bot.ID, "succeeded", "", map[string]any{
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
				answer("❌ 无效或已失效的确认令牌。", true)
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
				"error":       redactTelegramString(execErr.Error(), sec),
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
		if reason == "requester_mismatch" {
			answer("⛔ 仅原发起人可取消此操作。", true)
			return
		}
		answer("已取消操作", false)
		_ = s.editOrSendCard(ctx, bot, sec, chatID, msgID, telegramCard{
			Text: fmt.Sprintf("❎ 已取消操作：%s", html.EscapeString(nonEmptyOrDash(tok.TargetLabel))),
			Buttons: [][]TelegramInlineButton{
				{{Text: "📊 返回总览", CallbackData: "n:st"}},
			},
		})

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
		if parsed, err := strconv.Atoi(parts[2]); err == nil && parsed > 0 {
			page = parsed
		}
	}
	switch parts[1] {
	case "st":
		return s.renderStatusCard(ctx, bot.ID, access)
	case "hp":
		return s.renderHelpCard(bot, access)
	case "sv":
		return s.renderServicesCard(ctx, bot.ID, access, page, "")
	case "sd":
		return s.renderServiceDetailCard(ctx, bot.ID, access, page)
	case "nd":
		return s.renderNodesCard(ctx, access, page)
	case "ct":
		return s.renderCertsCard(ctx, access, page)
	case "al":
		return s.renderAlertsCard(ctx, bot.ID, access, page)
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

func renderConfirmCard(tok telegramCallbackToken, confirmID string) telegramCard {
	actionDesc := tok.Kind
	impact := "该变更会立即同步至控制面并写入安全审计日志。"
	switch tok.Kind {
	case tgActServiceDisable:
		actionDesc = fmt.Sprintf("停用服务 #%s (%s)", tok.TargetID, tok.TargetLabel)
		impact = "停用后该服务的入口将停止转发流量，随时可重新启用。"
	case tgActServiceEnable:
		actionDesc = fmt.Sprintf("启用服务 #%s (%s)", tok.TargetID, tok.TargetLabel)
		impact = "启用后控制面将下发配置至目标节点恢复转发。"
	case tgActServiceRetry:
		actionDesc = fmt.Sprintf("重试应用服务 #%s (%s)", tok.TargetID, tok.TargetLabel)
		impact = "将触发控制面重新向受影响节点下发并应用当前服务配置。"
	case tgActMuteSet:
		actionDesc = fmt.Sprintf("开启全局告警静默（%s）", tok.TargetLabel)
		impact = "静默期间所有渠道将暂缓发送告警，静默记录仍会保存在告警历史中。"
	case tgActMuteClear:
		actionDesc = "立即解除全局告警静默"
		impact = "解除后控制面立即恢复正常告警投递。"
	case tgActMCPRevoke:
		actionDesc = fmt.Sprintf("紧急撤销 MCP 客户端 %s (%s)", tok.TargetLabel, tok.TargetID)
		impact = "撤销后该 MCP 客户端的 Bearer Token 立即永久失效，无法恢复。"
	}
	text := fmt.Sprintf(
		"⚠️ <b>高危操作二次确认</b>\n\n"+
			"<b>操作目标</b>：%s\n"+
			"<b>影响说明</b>：%s\n\n"+
			"<i>请在 60 秒内由原发起人点击确认，超时自动失效。</i>",
		html.EscapeString(actionDesc),
		html.EscapeString(impact),
	)
	return telegramCard{
		Text: text,
		Buttons: [][]TelegramInlineButton{
			{
				{Text: "✅ 确认执行", CallbackData: "c:" + confirmID},
				{Text: "❌ 取消", CallbackData: "x:" + confirmID},
			},
		},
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
	case tgActServiceEnable, tgActServiceDisable:
		if s.services == nil {
			return telegramCard{Text: "⚠️ 服务中心不可用。"}, errors.New("service center unavailable")
		}
		svcID, err := strconv.Atoi(tok.TargetID)
		if err != nil || svcID <= 0 {
			return telegramCard{Text: "❌ 无效的服务 ID。"}, ErrInvalidArgument
		}
		view, err := s.services.Get(mutCtx, svcID)
		if err != nil || !s.isServiceVisible(mutCtx, access, view) {
			return telegramCard{Text: "⛔ 服务不存在或无权操作。"}, ErrTelegramForbidden
		}
		enabled := tok.Kind == tgActServiceEnable
		if _, err := s.services.Patch(mutCtx, svcID, ServicePatch{Enabled: &enabled}); err != nil {
			return telegramCard{
				Text: fmt.Sprintf("❌ 更新服务 #%d 失败：%s", svcID, html.EscapeString(err.Error())),
				Buttons: [][]TelegramInlineButton{
					{{Text: "🔄 查看服务", CallbackData: fmt.Sprintf("n:sd:%d", svcID)}},
				},
			}, err
		}
		verb := "停用"
		if enabled {
			verb = "启用"
		}
		return telegramCard{
			Text: fmt.Sprintf("✅ 已%s服务 <b>#%d %s</b>。", verb, view.ID, html.EscapeString(view.Name)),
			Buttons: [][]TelegramInlineButton{
				{{Text: "📋 查看服务详情", CallbackData: fmt.Sprintf("n:sd:%d", view.ID)}, {Text: "📊 总览", CallbackData: "n:st"}},
			},
		}, nil

	case tgActServiceRetry:
		if s.services == nil {
			return telegramCard{Text: "⚠️ 服务中心不可用。"}, errors.New("service center unavailable")
		}
		svcID, err := strconv.Atoi(tok.TargetID)
		if err != nil || svcID <= 0 {
			return telegramCard{Text: "❌ 无效的服务 ID。"}, ErrInvalidArgument
		}
		view, err := s.services.Get(mutCtx, svcID)
		if err != nil || !s.isServiceVisible(mutCtx, access, view) {
			return telegramCard{Text: "⛔ 服务不存在或无权操作。"}, ErrTelegramForbidden
		}
		if _, err := s.services.Retry(mutCtx, svcID); err != nil {
			return telegramCard{
				Text: fmt.Sprintf("❌ 重试应用服务 #%d 失败：%s", svcID, html.EscapeString(err.Error())),
				Buttons: [][]TelegramInlineButton{
					{{Text: "📋 查看服务", CallbackData: fmt.Sprintf("n:sd:%d", svcID)}},
				},
			}, err
		}
		return telegramCard{
			Text: fmt.Sprintf("✅ 已触发服务 <b>#%d %s</b> 重新下发配置。", view.ID, html.EscapeString(view.Name)),
			Buttons: [][]TelegramInlineButton{
				{{Text: "📋 查看服务详情", CallbackData: fmt.Sprintf("n:sd:%d", view.ID)}, {Text: "📊 总览", CallbackData: "n:st"}},
			},
		}, nil

	case tgActMuteSet:
		alerts := s.getAlertAPI()
		if alerts == nil {
			return telegramCard{Text: "⚠️ 告警服务不可用。"}, errors.New("alert service unavailable")
		}
		state, err := alerts.SetMute(mutCtx, AlertMuteInput{
			DurationSeconds: tok.DurationSeconds,
			Reason:          "Telegram Bot 快捷静默",
		})
		if err != nil {
			return telegramCard{Text: fmt.Sprintf("❌ 设置告警静默失败：%s", html.EscapeString(err.Error()))}, err
		}
		return telegramCard{
			Text: fmt.Sprintf("🔇 已开启全局告警静默至 <code>%s</code>。", html.EscapeString(state.MutedUntil)),
			Buttons: [][]TelegramInlineButton{
				{{Text: "🔇 静默面板", CallbackData: "n:mt"}, {Text: "📊 总览", CallbackData: "n:st"}},
			},
		}, nil

	case tgActMuteClear:
		alerts := s.getAlertAPI()
		if alerts == nil {
			return telegramCard{Text: "⚠️ 告警服务不可用。"}, errors.New("alert service unavailable")
		}
		if _, err := alerts.ClearMute(mutCtx); err != nil {
			return telegramCard{Text: fmt.Sprintf("❌ 解除静默失败：%s", html.EscapeString(err.Error()))}, err
		}
		return telegramCard{
			Text: "🔊 已立即解除全局告警静默，告警投递恢复正常。",
			Buttons: [][]TelegramInlineButton{
				{{Text: "🔔 告警列表", CallbackData: "n:al:1"}, {Text: "📊 总览", CallbackData: "n:st"}},
			},
		}, nil

	case tgActMCPRevoke:
		mcpCtrl := s.getMCPController()
		if mcpCtrl == nil {
			return telegramCard{Text: "⚠️ MCP 服务不可用。"}, errors.New("mcp unavailable")
		}
		revoked, err := mcpCtrl.RevokeClient(ctx, access.Actor, tok.TargetID)
		if err != nil {
			return telegramCard{
				Text: fmt.Sprintf("❌ 撤销 MCP 客户端失败：%s", html.EscapeString(err.Error())),
				Buttons: [][]TelegramInlineButton{
					{{Text: "🤖 返回 MCP", CallbackData: "n:mc:1"}},
				},
			}, err
		}
		return telegramCard{
			Text: fmt.Sprintf("✅ 已紧急撤销 MCP 客户端 <b>%s</b> (<code>%s</code>)，其原有 Token 已立即失效。",
				html.EscapeString(nonEmptyOrDash(revoked.Name)), html.EscapeString(revoked.ID)),
			Buttons: [][]TelegramInlineButton{
				{{Text: "🤖 查看 MCP 列表", CallbackData: "n:mc:1"}, {Text: "📊 总览", CallbackData: "n:st"}},
			},
		}, nil

	default:
		return telegramCard{Text: "❌ 未知的操作类型。"}, ErrInvalidArgument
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
	taskReq, err := buildTelegramDiagnoseTask(view)
	if err != nil {
		_ = s.callAnswerCallbackQuery(ctx, bot.APIBaseURL, sec["bot_token"], sec["proxy_url"], callbackQueryID, "❌ "+err.Error(), true)
		return
	}

	// Immediately answer callback query to stop Telegram client spinner!
	_ = s.callAnswerCallbackQuery(ctx, bot.APIBaseURL, sec["bot_token"], sec["proxy_url"], callbackQueryID, "正在运行链路诊断…", false)

	progressText := fmt.Sprintf("🔍 正在对服务 <b>#%d %s</b> 执行链路诊断（最长 %d 秒）…",
		view.ID, html.EscapeString(view.Name), int(s.diagnoseTimeout.Seconds()))
	statusMsgID := msgID
	if statusMsgID <= 0 {
		if sentID, sendErr := s.callSendMessageReturningID(ctx, bot.APIBaseURL, sec["bot_token"], sec["proxy_url"], map[string]any{
			"chat_id":    chatID,
			"text":       progressText,
			"parse_mode": "HTML",
		}); sendErr == nil && sentID > 0 {
			statusMsgID = sentID
		}
	} else {
		_ = s.editOrSendCard(ctx, bot, sec, chatID, statusMsgID, telegramCard{Text: progressText})
	}

	secCopy := cloneStringMap(sec)
	if !s.spawnBackground(func() {
		defer clearStringMap(secCopy)

		started := s.now()
		diagCtx, cancel := context.WithTimeout(s.rootCtx, s.diagnoseTimeout)
		defer cancel()

		task, dispatchErr := s.tasks.CreateAndDispatchContext(diagCtx, taskReq)
		var card telegramCard
		resultStatus := "succeeded"
		errClass := ""

		if dispatchErr != nil {
			resultStatus = "failed"
			errClass = "dispatch_failed"
			card = telegramCard{
				Text: fmt.Sprintf("❌ <b>服务 #%d %s 诊断下发失败</b>\n原因：%s",
					view.ID, html.EscapeString(view.Name), html.EscapeString(dispatchErr.Error())),
				Buttons: [][]TelegramInlineButton{
					{{Text: "📋 返回服务详情", CallbackData: fmt.Sprintf("n:sd:%d", view.ID)}},
				},
			}
		} else {
			doneTask, waitErr := s.tasks.WaitForTask(diagCtx, task.ID)
			if waitErr != nil {
				resultStatus = "failed"
				errClass = "diagnose_timeout"
				card = telegramCard{
					Text: fmt.Sprintf("⏱️ <b>服务 #%d %s 诊断超时或中断</b>\n请稍后在面板或 Telegram 重试。",
						view.ID, html.EscapeString(view.Name)),
					Buttons: [][]TelegramInlineButton{
						{{Text: "📋 返回服务详情", CallbackData: fmt.Sprintf("n:sd:%d", view.ID)}},
					},
				}
			} else {
				card = formatTelegramDiagnoseResult(view, doneTask)
				if doneTask.State != "completed" {
					resultStatus = "failed"
					errClass = "diagnose_failed"
				}
			}
		}

		replyCtx, replyCancel := context.WithTimeout(s.rootCtx, s.requestTimeout)
		_ = s.editOrSendCard(replyCtx, bot, secCopy, chatID, statusMsgID, card)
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

func buildTelegramDiagnoseTask(view ServiceView) (TaskCreateRequest, error) {
	if !view.Enabled {
		return TaskCreateRequest{}, fmt.Errorf("%w: 服务已停用，无法执行诊断", ErrInvalidArgument)
	}
	if view.Status == ServiceStatusDeleting {
		return TaskCreateRequest{}, fmt.Errorf("%w: 服务正在删除中", ErrInvalidArgument)
	}
	switch view.Kind {
	case storage.ServiceKindWeb:
		return TaskCreateRequest{
			AgentID: view.EntryAgentID,
			Type:    TaskTypeDiagnoseHTTPRule,
			Payload: map[string]any{"service_id": view.ID, "kind": "http", "rule_id": view.ID, "rule_kind": "http"},
			TTL:     telegramDiagnoseTimeout,
		}, nil
	case storage.ServiceKindPort:
		protocol := strings.ToLower(strings.TrimSpace(view.Entry.Protocol))
		if protocol != storage.ServiceProtocolTCP && protocol != storage.ServiceProtocolTCPUDP {
			return TaskCreateRequest{}, fmt.Errorf("%w: 仅 TCP / TCP+UDP 端口服务支持主动诊断", ErrInvalidArgument)
		}
		return TaskCreateRequest{
			AgentID: view.EntryAgentID,
			Type:    TaskTypeDiagnoseL4TCPRule,
			Payload: map[string]any{"service_id": view.ID, "kind": "l4", "rule_id": view.ID, "rule_kind": "l4_tcp"},
			TTL:     telegramDiagnoseTimeout,
		}, nil
	default:
		return TaskCreateRequest{}, fmt.Errorf("%w: 未知服务类型", ErrInvalidArgument)
	}
}

func formatTelegramDiagnoseResult(view ServiceView, task TaskRecord) telegramCard {
	var b strings.Builder
	if task.State == "completed" {
		b.WriteString(fmt.Sprintf("🔍 <b>服务 #%d %s 链路诊断结果</b>\n\n", view.ID, html.EscapeString(view.Name)))
		if summary := strings.TrimSpace(stringConfigValue(task.Result, "summary")); summary != "" {
			b.WriteString(fmt.Sprintf("• <b>结论</b>：%s\n", html.EscapeString(summary)))
		}
		if status := strings.TrimSpace(stringConfigValue(task.Result, "status")); status != "" {
			b.WriteString(fmt.Sprintf("• <b>状态</b>：<code>%s</code>\n", html.EscapeString(status)))
		}
		if lat := intConfigValue(task.Result, "latency_ms", -1); lat >= 0 {
			b.WriteString(fmt.Sprintf("• <b>延迟</b>：<code>%d ms</code>\n", lat))
		} else if avgLat := intConfigValue(task.Result, "avg_latency_ms", -1); avgLat >= 0 {
			b.WriteString(fmt.Sprintf("• <b>平均延迟</b>：<code>%d ms</code>\n", avgLat))
		}
		if succeeded := intConfigValue(task.Result, "succeeded", -1); succeeded >= 0 {
			failed := intConfigValue(task.Result, "failed", 0)
			b.WriteString(fmt.Sprintf("• <b>探测结果</b>：成功 %d / 失败 %d\n", succeeded, failed))
		}
		if len(task.Result) == 0 {
			b.WriteString("• 诊断任务已完成，节点未返回额外异常。\n")
		}
	} else {
		b.WriteString(fmt.Sprintf("❌ <b>服务 #%d %s 链路诊断失败</b>\n\n", view.ID, html.EscapeString(view.Name)))
		b.WriteString(fmt.Sprintf("• <b>任务状态</b>：<code>%s</code>\n", html.EscapeString(task.State)))
		if strings.TrimSpace(task.Error) != "" {
			b.WriteString(fmt.Sprintf("• <b>错误</b>：%s\n", html.EscapeString(truncateRunes(task.Error, 300))))
		}
	}
	return telegramCard{
		Text: b.String(),
		Buttons: [][]TelegramInlineButton{
			{{Text: "📋 返回服务详情", CallbackData: fmt.Sprintf("n:sd:%d", view.ID)}, {Text: "📊 总览", CallbackData: "n:st"}},
		},
	}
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
	binding := telegramBindingFromRow(bindingRow)
	isOperator := binding.Role == TelegramRoleOperator

	mkMute1h := func() TelegramInlineButton {
		tok := s.issueActionToken(telegramCallbackToken{
			BotID:           botID,
			ChatID:          chatID,
			Kind:            tgActMuteSet,
			TargetID:        "3600",
			TargetLabel:     "1 小时",
			DurationSeconds: 3600,
		}, telegramAlertActionTTL)
		return TelegramInlineButton{Text: "🔇 静默 1 小时", CallbackData: "a:" + tok}
	}

	serviceID := extractAlertServiceID(event)
	switch {
	case strings.HasPrefix(event.EventType, "mcp."):
		row1 := make([]TelegramInlineButton, 0, 2)
		if serviceID > 0 {
			row1 = append(row1, TelegramInlineButton{Text: "📋 查看该服务", CallbackData: fmt.Sprintf("n:sd:%d", serviceID)})
		}
		row1 = append(row1, TelegramInlineButton{Text: "🤖 查看 MCP", CallbackData: "n:mc:1"})
		rows := [][]TelegramInlineButton{row1}
		if isOperator {
			row2 := make([]TelegramInlineButton, 0, 2)
			clientID := strings.TrimSpace(stringConfigValue(event.Details, "client_id"))
			clientName := strings.TrimSpace(stringConfigValue(event.Details, "client_name"))
			if clientName == "" {
				clientName = clientID
			}
			if clientID != "" && event.EventType != AlertEventMCPClientRevoked {
				revTok := s.issueActionToken(telegramCallbackToken{
					BotID:       botID,
					ChatID:      chatID,
					Kind:        tgActMCPRevoke,
					TargetID:    clientID,
					TargetLabel: clientName,
				}, telegramAlertActionTTL)
				row2 = append(row2, TelegramInlineButton{Text: "🚫 撤销该客户端", CallbackData: "a:" + revTok})
			}
			row2 = append(row2, mkMute1h())
			rows = append(rows, row2)
		}
		return rows

	case serviceID > 0:
		row1 := []TelegramInlineButton{
			{Text: "📋 查看服务", CallbackData: fmt.Sprintf("n:sd:%d", serviceID)},
		}
		rows := [][]TelegramInlineButton{}
		if isOperator {
			diagTok := s.issueActionToken(telegramCallbackToken{
				BotID:       botID,
				ChatID:      chatID,
				Kind:        tgActServiceDiagnose,
				TargetID:    strconv.Itoa(serviceID),
				TargetLabel: fmt.Sprintf("#%d", serviceID),
			}, telegramAlertActionTTL)
			retryTok := s.issueActionToken(telegramCallbackToken{
				BotID:       botID,
				ChatID:      chatID,
				Kind:        tgActServiceRetry,
				TargetID:    strconv.Itoa(serviceID),
				TargetLabel: fmt.Sprintf("#%d", serviceID),
			}, telegramAlertActionTTL)
			row1 = append(row1,
				TelegramInlineButton{Text: "🔍 运行诊断", CallbackData: "a:" + diagTok},
				TelegramInlineButton{Text: "🔁 重试应用", CallbackData: "a:" + retryTok},
			)
			rows = append(rows, row1, []TelegramInlineButton{mkMute1h()})
		} else {
			rows = append(rows, row1)
		}
		return rows

	default:
		row := []TelegramInlineButton{
			{Text: "📊 查看状态", CallbackData: "n:st"},
		}
		if isOperator {
			row = append(row, mkMute1h())
		}
		return [][]TelegramInlineButton{row}
	}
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
