package service

import (
	"context"
	"errors"
	"fmt"
	"html"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

const telegramPageSize = 5

type telegramCard struct {
	Text    string
	Buttons [][]TelegramInlineButton
}

func defaultTelegramCommands() []telegramBotCommand {
	return []telegramBotCommand{
		{Command: "start", Description: "打开控制台导航"},
		{Command: "help", Description: "查看可用命令与权限说明"},
		{Command: "status", Description: "查看服务/节点/证书/告警/MCP 总览"},
		{Command: "services", Description: "浏览与运维服务（支持 /services 关键词）"},
		{Command: "nodes", Description: "查看节点在线状态与同步概况"},
		{Command: "certs", Description: "查看证书状态与剩余有效期"},
		{Command: "alerts", Description: "查看近期告警投递与静默状态"},
		{Command: "mute", Description: "快捷设置或解除全局告警静默"},
		{Command: "mcp", Description: "查看 MCP 状态、审计与应急撤销客户端"},
	}
}

func (s *TelegramBotService) processUpdate(ctx context.Context, bot storage.TelegramBotRow, sec map[string]string, upd telegramUpdate) {
	if upd.CallbackQuery != nil {
		s.touchRuntimeActivity(bot.ID)
		s.handleIncomingCallback(ctx, bot, sec, upd.CallbackQuery)
		return
	}
	if upd.Message != nil {
		s.touchRuntimeActivity(bot.ID)
		s.handleIncomingMessage(ctx, bot, sec, upd.Message)
	}
}

func parseTelegramCommand(rawText string) (cmd string, arg string, ok bool) {
	trimmed := strings.TrimSpace(rawText)
	if !strings.HasPrefix(trimmed, "/") {
		return "", "", false
	}
	fields := strings.Fields(trimmed)
	if len(fields) == 0 {
		return "", "", false
	}
	token := strings.TrimPrefix(fields[0], "/")
	if at := strings.Index(token, "@"); at >= 0 {
		token = token[:at]
	}
	cmd = strings.ToLower(strings.TrimSpace(token))
	if cmd == "" {
		return "", "", false
	}
	if len(fields) > 1 {
		arg = strings.TrimSpace(strings.TrimPrefix(trimmed, fields[0]))
	}
	return cmd, arg, true
}

func (s *TelegramBotService) handleIncomingMessage(ctx context.Context, bot storage.TelegramBotRow, sec map[string]string, msg *telegramMessage) {
	if msg == nil {
		return
	}
	chatID := strconv.FormatInt(msg.Chat.ID, 10)
	userID := ""
	username := ""
	if msg.From != nil {
		userID = strconv.FormatInt(msg.From.ID, 10)
		username = strings.TrimSpace(msg.From.Username)
	}
	cmd, arg, isCmd := parseTelegramCommand(msg.Text)
	if !isCmd {
		// Non-command messages from unauthorized chats are handled silently/audited without leaking anything.
		bindingRow, found, err := s.store.GetTelegramBotBindingByChat(ctx, bot.ID, chatID)
		if err != nil || !found || !bindingRow.Enabled {
			s.handleUnauthorizedMessage(ctx, bot, sec, chatID, userID, "message")
		}
		return
	}

	if msg.From == nil || msg.From.IsBot || msg.SenderChat != nil || !validTelegramIdentity(msg.Chat.Type, chatID, userID) {
		s.handleUnauthorizedMessage(ctx, bot, sec, chatID, userID, "/"+cmd)
		return
	}
	if cmd == "bind" {
		s.handleBindCommand(ctx, bot, sec, msg, chatID, userID, username, arg)
		return
	}

	started := s.now()
	bindingRow, found, err := s.store.GetTelegramBotBindingByChat(ctx, bot.ID, chatID)
	if err != nil || !found || !bindingRow.Enabled || bindingRow.ChatType != msg.Chat.Type {
		s.handleUnauthorizedMessage(ctx, bot, sec, chatID, userID, "/"+cmd)
		return
	}
	binding := telegramBindingFromRow(bindingRow)
	access, accessErr := s.resolveBindingAccess(ctx, binding)
	if accessErr != nil || !access.CanRead {
		s.auditTelegram(ctx, authz.Actor{ID: "telegram:" + userID, Username: username}, "telegram.bot.command", bot.ID, "denied", "issuer_forbidden", map[string]any{
			"chat_id": maskTelegramID(chatID),
			"user_id": maskTelegramID(userID),
			"command": "/" + cmd,
		})
		_ = s.sendCard(ctx, bot, sec, chatID, telegramCard{
			Text: "⛔ 当前会话的授权已失效或签发管理员权限不足，请联系管理员在面板核查。",
		})
		return
	}

	access.CanOperate = access.CanUserWrite(userID)
	access.CanRevokeMCP = access.CanOperate && access.CanRevokeMCP
	var card telegramCard
	switch cmd {
	case "start":
		card = s.renderStartCard(bot, access)
	case "help":
		card = s.renderHelpCard(bot, access)
	case "status":
		card = s.renderStatusCard(ctx, bot.ID, access)
	case "services":
		card = s.renderServicesCard(ctx, bot.ID, access, 1, arg)
	case "nodes":
		card = s.renderNodesCard(ctx, access, 1)
	case "certs":
		card = s.renderCertsCard(ctx, access, 1)
	case "alerts":
		card = s.renderAlertsCard(ctx, bot.ID, access, 1)
	case "mute":
		card = s.renderMuteCard(ctx, bot.ID, access)
	case "mcp":
		card = s.renderMCPCard(ctx, bot.ID, access, 1)
	default:
		card = telegramCard{
			Text: fmt.Sprintf("未知命令 <code>/%s</code>，请发送 /help 查看可用命令。", html.EscapeString(cmd)),
			Buttons: [][]TelegramInlineButton{
				{{Text: "📊 状态总览", CallbackData: "n:st"}, {Text: "❓ 帮助", CallbackData: "n:hp"}},
			},
		}
	}

	sendErr := s.sendCard(ctx, bot, sec, chatID, card)
	result := "succeeded"
	errClass := ""
	if sendErr != nil {
		result = "failed"
		errClass = "telegram_send_failed"
	}
	s.auditTelegram(ctx, access.Actor, "telegram.bot.command", bot.ID, result, errClass, map[string]any{
		"chat_id":     maskTelegramID(chatID),
		"user_id":     maskTelegramID(userID),
		"role":        binding.Role,
		"command":     "/" + cmd,
		"duration_ms": s.now().Sub(started).Milliseconds(),
	})
}

func (s *TelegramBotService) handleBindCommand(
	ctx context.Context,
	bot storage.TelegramBotRow,
	sec map[string]string,
	msg *telegramMessage,
	chatID string,
	userID string,
	username string,
	rawCode string,
) {
	actor := authz.Actor{ID: "telegram:" + userID, Username: username}
	if !s.allowBindAttempt(bot.ID, chatID) {
		s.auditTelegram(ctx, actor, "telegram.bot.pairing_rate_limited", bot.ID, "denied", "rate_limited", map[string]any{
			"chat_id": maskTelegramID(chatID),
			"user_id": maskTelegramID(userID),
		})
		_ = s.sendCard(ctx, bot, sec, chatID, telegramCard{
			Text: "⏳ 配对尝试过于频繁，请稍后再试。",
		})
		return
	}

	code := strings.ToUpper(strings.TrimSpace(rawCode))
	if code == "" {
		_ = s.sendCard(ctx, bot, sec, chatID, telegramCard{
			Text: "请在命令后附上配对码，例如：<code>/bind ABCD2345</code>",
		})
		return
	}

	chatType := msg.Chat.Type
	now := s.now().UTC()
	_, ok, err := s.store.ClaimTelegramPairingCode(ctx, code, bot.ID, storage.TelegramPairingClaim{
		ChatID:    chatID,
		ChatType:  chatType,
		ChatTitle: msg.Chat.DisplayTitle(),
		UserID:    userID,
		Username:  username,
	}, now)
	if err != nil || !ok {
		s.auditTelegram(ctx, actor, "telegram.bot.pairing_denied", bot.ID, "denied", "invalid_or_expired_code", map[string]any{
			"chat_id": maskTelegramID(chatID),
			"user_id": maskTelegramID(userID),
		})
		_ = s.sendCard(ctx, bot, sec, chatID, telegramCard{
			Text: "❌ 配对码无效、已使用或已过期，请在面板重新生成配对码。",
		})
		return
	}

	s.auditTelegram(ctx, actor, "telegram.bot.pairing_claimed", bot.ID, "succeeded", "", map[string]any{
		"chat_id":   maskTelegramID(chatID),
		"chat_type": chatType,
		"user_id":   maskTelegramID(userID),
	})
	_ = s.sendCard(ctx, bot, sec, chatID, telegramCard{
		Text: "✅ 已收到配对请求！\n请回到面板的「系统设置 → Telegram Bot」，核对申请人并确认权限。",
	})
}

func (s *TelegramBotService) allowBindAttempt(botID, chatID string) bool {
	key := botID + ":" + chatID
	now := s.now().UTC()
	cutoff := now.Add(-telegramBindRateLimitWindow)

	s.mu.Lock()
	defer s.mu.Unlock()
	recent := s.bindAttempts[key]
	kept := recent[:0]
	for _, ts := range recent {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	if len(kept) >= telegramBindRateLimitMax {
		s.bindAttempts[key] = kept
		return false
	}
	kept = append(kept, now)
	s.bindAttempts[key] = kept
	return true
}

func (s *TelegramBotService) handleUnauthorizedMessage(ctx context.Context, bot storage.TelegramBotRow, sec map[string]string, chatID, userID, trigger string) {
	s.auditTelegram(ctx, authz.Actor{ID: "telegram:" + userID}, "telegram.bot.unauthorized", bot.ID, "denied", "not_whitelisted", map[string]any{
		"chat_id": maskTelegramID(chatID),
		"user_id": maskTelegramID(userID),
		"trigger": trigger,
	})
	if !bot.UnauthorizedReply {
		return
	}
	key := bot.ID + ":" + chatID
	now := s.now().UTC()
	s.mu.Lock()
	last, exists := s.unauthReplyMemo[key]
	if exists && now.Sub(last) < telegramUnauthorizedReplyTTL {
		s.mu.Unlock()
		return
	}
	s.unauthReplyMemo[key] = now
	s.mu.Unlock()

	_ = s.sendCard(ctx, bot, sec, chatID, telegramCard{
		Text: "⛔ 当前会话未授权，请联系管理员通过面板配对后使用。",
	})
}

// --- Card Renderers ---

func (s *TelegramBotService) renderStartCard(bot storage.TelegramBotRow, access telegramEffectiveAccess) telegramCard {
	roleLabel := "只读"
	if access.CanOperate {
		roleLabel = "运维"
	}
	text := fmt.Sprintf(
		"🤖 <b>%s</b>\n欢迎使用 NRE 控制面运维助手。\n本次请求的权限：<code>%s</code>\n\n点击下方按钮快速进入各项巡检与运维面板：",
		html.EscapeString(bot.Name),
		roleLabel,
	)
	return telegramCard{
		Text: text,
		Buttons: [][]TelegramInlineButton{
			{{Text: "📊 状态总览", CallbackData: "n:st"}, {Text: "🌐 服务列表", CallbackData: "n:sv:1"}},
			{{Text: "🖥️ 节点", CallbackData: "n:nd:1"}, {Text: "🔐 证书", CallbackData: "n:ct:1"}},
			{{Text: "🔔 告警", CallbackData: "n:al:1"}, {Text: "🤖 MCP 管控", CallbackData: "n:mc:1"}},
		},
	}
}

func (s *TelegramBotService) renderHelpCard(bot storage.TelegramBotRow, access telegramEffectiveAccess) telegramCard {
	roleDesc := "只读观察：可查看总览、服务、节点、证书、告警与 MCP 状态（不可执行写操作）。"
	if access.CanOperate {
		roleDesc = "运维：可以诊断、重试、启停服务及设置告警静默。"
		if access.CanRevokeMCP {
			roleDesc += "也可以撤销 MCP 客户端。"
		}
		roleDesc += "变更需要原发起人在 60 秒内确认。"
	}
	text := fmt.Sprintf(
		"❓ <b>%s 使用帮助</b>\n\n"+
			"<b>常用命令</b>\n"+
			"• /status — 系统运行总览\n"+
			"• /services [关键词] — 服务列表与运维\n"+
			"• /nodes — 节点在线与同步状态\n"+
			"• /certs — 证书有效期巡检\n"+
			"• /alerts — 近期告警与静默状态\n"+
			"• /mute — 快捷告警静默控制\n"+
			"• /mcp — MCP 客户端状态、审计与应急撤销\n\n"+
			"<b>当前权限说明</b>\n%s",
		html.EscapeString(bot.Name),
		html.EscapeString(roleDesc),
	)
	return telegramCard{
		Text: text,
		Buttons: [][]TelegramInlineButton{
			{{Text: "📊 状态总览", CallbackData: "n:st"}, {Text: "🌐 服务列表", CallbackData: "n:sv:1"}},
		},
	}
}

func (s *TelegramBotService) renderStatusCard(ctx context.Context, botID string, access telegramEffectiveAccess) telegramCard {
	var b strings.Builder
	b.WriteString("📊 <b>NRE 系统运行总览</b>\n\n")

	// Services summary
	if s.services != nil {
		page, err := s.services.ListPage(ctx, ServiceListQuery{
			Page:     1,
			PageSize: 1,
			Visible: func(v ServiceView) (bool, error) {
				return s.isServiceVisible(ctx, access, v), nil
			},
		})
		if err == nil {
			active := page.Counts[ServiceStatusActive]
			disabled := page.Counts[ServiceStatusDisabled]
			attention := page.Counts[ServiceStatusAttention]
			b.WriteString(fmt.Sprintf("🌐 <b>服务</b>：共 %d（🟢 正常 %d · ⚠️ 异常 %d · ⏸️ 停用 %d）\n", page.Total, active, attention, disabled))
		}
	}

	// Nodes summary
	if s.agents != nil {
		agents, err := s.visibleAgents(ctx, access)
		if err == nil {
			online := 0
			for _, ag := range agents {
				if strings.EqualFold(ag.Status, "online") {
					online++
				}
			}
			b.WriteString(fmt.Sprintf("🖥️ <b>节点</b>：共 %d（🟢 在线 %d · 🔴 离线 %d）\n", len(agents), online, len(agents)-online))
		}
	}

	// Certificates summary
	if s.certificates != nil {
		certs, err := s.visibleCertificates(ctx, access)
		if err == nil {
			now := s.now().UTC()
			threshold := now.Add(30 * 24 * time.Hour)
			expiring := 0
			errored := 0
			for _, cert := range certs {
				if strings.EqualFold(cert.Status, "error") || strings.TrimSpace(cert.LastError) != "" {
					errored++
				} else if cert.Enabled && CertificateExpiresSoon(cert, now, threshold) {
					expiring++
				}
			}
			b.WriteString(fmt.Sprintf("🔐 <b>证书</b>：共 %d（🟡 临期 %d · 🔴 异常 %d）\n", len(certs), expiring, errored))
		}
	}

	// Alert mute summary
	if alerts := s.getAlertAPI(); alerts != nil {
		if mute, err := alerts.GetMute(ctx); err == nil {
			if mute.Active {
				b.WriteString(fmt.Sprintf("🔇 <b>告警静默</b>：已开启（至 <code>%s</code>）\n", html.EscapeString(mute.MutedUntil)))
			} else {
				b.WriteString("🔔 <b>告警静默</b>：未静默（正常推送中）\n")
			}
		}
	}

	// MCP summary
	if mcpCtrl := s.getMCPController(); mcpCtrl != nil {
		if snap, err := mcpCtrl.Snapshot(ctx, access.Actor); err == nil {
			activeClients := 0
			for _, c := range snap.Clients {
				if strings.EqualFold(c.Status, "active") {
					activeClients++
				}
			}
			mcpState := "已停用"
			if snap.Enabled {
				mcpState = "已启用"
			}
			b.WriteString(fmt.Sprintf("🤖 <b>MCP</b>：%s（活跃客户端 %d / 共 %d）\n", mcpState, activeClients, len(snap.Clients)))
		}
	}

	b.WriteString(fmt.Sprintf("\n<i>更新时间：%s</i>", html.EscapeString(s.now().UTC().Format("2006-01-02 15:04:05 UTC"))))

	return telegramCard{
		Text: b.String(),
		Buttons: [][]TelegramInlineButton{
			{{Text: "🌐 服务", CallbackData: "n:sv:1"}, {Text: "🖥️ 节点", CallbackData: "n:nd:1"}, {Text: "🔐 证书", CallbackData: "n:ct:1"}},
			{{Text: "🔔 告警", CallbackData: "n:al:1"}, {Text: "🔇 静默", CallbackData: "n:mt"}, {Text: "🤖 MCP", CallbackData: "n:mc:1"}},
			{{Text: "🔄 刷新", CallbackData: "n:st"}},
		},
	}
}

func (s *TelegramBotService) renderServicesCard(ctx context.Context, botID string, access telegramEffectiveAccess, page int, query string) telegramCard {
	if s.services == nil {
		return telegramCard{Text: "⚠️ 服务中心当前不可用。"}
	}
	if page < 1 {
		page = 1
	}
	res, err := s.services.ListPage(ctx, ServiceListQuery{
		Page:     page,
		PageSize: telegramPageSize,
		Q:        strings.TrimSpace(query),
		Visible: func(v ServiceView) (bool, error) {
			return s.isServiceVisible(ctx, access, v), nil
		},
	})
	if err != nil {
		return telegramCard{Text: "❌ 获取服务列表失败，请稍后重试。"}
	}

	var b strings.Builder
	b.WriteString("🌐 <b>服务列表</b>")
	if strings.TrimSpace(query) != "" {
		b.WriteString(fmt.Sprintf("（筛选：<code>%s</code>）", html.EscapeString(strings.TrimSpace(query))))
	}
	totalPages := (res.Total + telegramPageSize - 1) / telegramPageSize
	if totalPages < 1 {
		totalPages = 1
	}
	b.WriteString(fmt.Sprintf(" · 第 %d/%d 页（共 %d 个）\n\n", res.Page, totalPages, res.Total))

	buttons := make([][]TelegramInlineButton, 0, len(res.Items)+2)
	if len(res.Items) == 0 {
		b.WriteString("暂无可见服务。")
	} else {
		for _, item := range res.Items {
			icon := serviceStatusEmoji(item.Status)
			entry := serviceEntryLabel(item)
			b.WriteString(fmt.Sprintf("%s <b>#%d %s</b> [%s]\n    <code>%s</code>\n",
				icon, item.ID, html.EscapeString(item.Name), html.EscapeString(item.Kind), html.EscapeString(entry)))
			buttons = append(buttons, []TelegramInlineButton{
				{
					Text:         truncateRunes(fmt.Sprintf("%s #%d %s", icon, item.ID, item.Name), 40),
					CallbackData: fmt.Sprintf("n:sd:%d", item.ID),
				},
			})
		}
	}

	navRow := make([]TelegramInlineButton, 0, 3)
	if res.Page > 1 {
		navRow = append(navRow, TelegramInlineButton{Text: "⬅️ 上一页", CallbackData: fmt.Sprintf("n:sv:%d", res.Page-1)})
	}
	navRow = append(navRow, TelegramInlineButton{Text: "🔄 刷新", CallbackData: fmt.Sprintf("n:sv:%d", res.Page)})
	if res.Page < totalPages {
		navRow = append(navRow, TelegramInlineButton{Text: "下一页 ➡️", CallbackData: fmt.Sprintf("n:sv:%d", res.Page+1)})
	}
	buttons = append(buttons, navRow)
	buttons = append(buttons, []TelegramInlineButton{{Text: "📊 返回总览", CallbackData: "n:st"}})

	return telegramCard{Text: b.String(), Buttons: buttons}
}

func (s *TelegramBotService) renderServiceDetailCard(ctx context.Context, botID string, access telegramEffectiveAccess, serviceID int) telegramCard {
	if s.services == nil {
		return telegramCard{Text: "⚠️ 服务中心当前不可用。"}
	}
	view, err := s.services.Get(ctx, serviceID)
	if err != nil {
		return telegramCard{
			Text: "❌ 未找到该服务或无权访问。",
			Buttons: [][]TelegramInlineButton{
				{{Text: "⬅️ 返回列表", CallbackData: "n:sv:1"}},
			},
		}
	}
	if !s.isServiceVisible(ctx, access, view) {
		return telegramCard{
			Text: "⛔ 无权访问该服务。",
			Buttons: [][]TelegramInlineButton{
				{{Text: "⬅️ 返回列表", CallbackData: "n:sv:1"}},
			},
		}
	}

	var b strings.Builder
	b.WriteString(fmt.Sprintf("%s <b>服务 #%d · %s</b>\n\n", serviceStatusEmoji(view.Status), view.ID, html.EscapeString(view.Name)))
	b.WriteString(fmt.Sprintf("• <b>状态</b>：<code>%s</code>（启用：%v）\n", html.EscapeString(view.Status), view.Enabled))
	b.WriteString(fmt.Sprintf("• <b>类型</b>：<code>%s</code>\n", html.EscapeString(view.Kind)))
	b.WriteString(fmt.Sprintf("• <b>入口</b>：<code>%s</code>\n", html.EscapeString(serviceEntryLabel(view))))
	b.WriteString(fmt.Sprintf("• <b>入口节点</b>：<code>%s</code>", html.EscapeString(view.EntryAgentID)))
	if view.ServiceAgentID != "" && view.ServiceAgentID != view.EntryAgentID {
		b.WriteString(fmt.Sprintf(" → <b>出口节点</b>：<code>%s</code>", html.EscapeString(view.ServiceAgentID)))
	}
	b.WriteString("\n")
	if view.Health != nil {
		b.WriteString(fmt.Sprintf("• <b>后端健康</b>：%s（健康 %d / 异常 %d / 未知 %d）\n",
			html.EscapeString(view.Health.State), view.Health.Healthy, view.Health.Unhealthy, view.Health.Unknown))
	}
	if view.Certificate != nil && strings.TrimSpace(view.Certificate.State) != "" {
		b.WriteString(fmt.Sprintf("• <b>证书状态</b>：<code>%s</code>\n", html.EscapeString(view.Certificate.State)))
	}
	if len(view.Issues) > 0 {
		issue := view.Issues[0]
		summary := issue.Kind
		if issue.State != "" {
			summary += " (" + issue.State + ")"
		}
		if issue.AgentID != "" {
			summary += " @" + issue.AgentID
		}
		b.WriteString(fmt.Sprintf("• <b>异常摘要</b>：%s\n", html.EscapeString(summary)))
	}

	buttons := make([][]TelegramInlineButton, 0, 3)
	if access.CanOperate {
		diagTok := s.issueActionToken(telegramCallbackToken{
			BotID:       botID,
			ChatID:      access.Binding.ChatID,
			Kind:        tgActServiceDiagnose,
			TargetID:    strconv.Itoa(view.ID),
			TargetLabel: view.Name,
		}, telegramActionMenuTTL)
		retryTok := s.issueActionToken(telegramCallbackToken{
			BotID:       botID,
			ChatID:      access.Binding.ChatID,
			Kind:        tgActServiceRetry,
			TargetID:    strconv.Itoa(view.ID),
			TargetLabel: view.Name,
		}, telegramActionMenuTTL)

		toggleKind := tgActServiceDisable
		toggleLabel := "⏸️ 停用服务"
		if !view.Enabled {
			toggleKind = tgActServiceEnable
			toggleLabel = "▶️ 启用服务"
		}
		toggleTok := s.issueActionToken(telegramCallbackToken{
			BotID:       botID,
			ChatID:      access.Binding.ChatID,
			Kind:        toggleKind,
			TargetID:    strconv.Itoa(view.ID),
			TargetLabel: view.Name,
		}, telegramActionMenuTTL)

		buttons = append(buttons, []TelegramInlineButton{
			{Text: "🔍 运行诊断", CallbackData: "a:" + diagTok},
			{Text: "🔁 重试应用", CallbackData: "a:" + retryTok},
		})
		buttons = append(buttons, []TelegramInlineButton{
			{Text: toggleLabel, CallbackData: "a:" + toggleTok},
		})
	}
	buttons = append(buttons, []TelegramInlineButton{
		{Text: "🔄 刷新", CallbackData: fmt.Sprintf("n:sd:%d", view.ID)},
		{Text: "⬅️ 返回列表", CallbackData: "n:sv:1"},
	})
	return telegramCard{Text: b.String(), Buttons: buttons}
}

func (s *TelegramBotService) renderNodesCard(ctx context.Context, access telegramEffectiveAccess, page int) telegramCard {
	if s.agents == nil {
		return telegramCard{Text: "⚠️ 节点服务当前不可用。"}
	}
	agents, err := s.visibleAgents(ctx, access)
	if err != nil {
		return telegramCard{Text: "❌ 获取节点列表失败。"}
	}
	sort.Slice(agents, func(i, j int) bool { return agents[i].ID < agents[j].ID })
	if page < 1 {
		page = 1
	}
	total := len(agents)
	totalPages := (total + telegramPageSize - 1) / telegramPageSize
	if totalPages < 1 {
		totalPages = 1
	}
	if page > totalPages {
		page = totalPages
	}
	start := (page - 1) * telegramPageSize
	end := min(total, start+telegramPageSize)

	var b strings.Builder
	b.WriteString(fmt.Sprintf("🖥️ <b>节点列表</b> · 第 %d/%d 页（共 %d 个）\n\n", page, totalPages, total))
	if total == 0 {
		b.WriteString("暂无可见节点。")
	} else {
		for _, ag := range agents[start:end] {
			icon := "🔴"
			if strings.EqualFold(ag.Status, "online") {
				icon = "🟢"
			}
			name := strings.TrimSpace(ag.Name)
			if name == "" {
				name = ag.ID
			}
			b.WriteString(fmt.Sprintf("%s <b>%s</b> (<code>%s</code>)\n    版本: <code>%s</code> · 同步: <code>%d/%d</code> (%s)\n",
				icon, html.EscapeString(name), html.EscapeString(ag.ID),
				html.EscapeString(nonEmptyOrDash(ag.Version)),
				ag.CurrentRevision, ag.DesiredRevision, html.EscapeString(nonEmptyOrDash(ag.LastApplyStatus))))
		}
	}

	navRow := make([]TelegramInlineButton, 0, 3)
	if page > 1 {
		navRow = append(navRow, TelegramInlineButton{Text: "⬅️ 上一页", CallbackData: fmt.Sprintf("n:nd:%d", page-1)})
	}
	navRow = append(navRow, TelegramInlineButton{Text: "🔄 刷新", CallbackData: fmt.Sprintf("n:nd:%d", page)})
	if page < totalPages {
		navRow = append(navRow, TelegramInlineButton{Text: "下一页 ➡️", CallbackData: fmt.Sprintf("n:nd:%d", page+1)})
	}
	return telegramCard{
		Text: b.String(),
		Buttons: [][]TelegramInlineButton{
			navRow,
			{{Text: "📊 返回总览", CallbackData: "n:st"}},
		},
	}
}

func (s *TelegramBotService) renderCertsCard(ctx context.Context, access telegramEffectiveAccess, page int) telegramCard {
	if s.certificates == nil {
		return telegramCard{Text: "⚠️ 证书服务当前不可用。"}
	}
	certs, err := s.visibleCertificates(ctx, access)
	if err != nil {
		return telegramCard{Text: "❌ 获取证书列表失败。"}
	}
	sort.Slice(certs, func(i, j int) bool { return certs[i].ID < certs[j].ID })
	if page < 1 {
		page = 1
	}
	total := len(certs)
	totalPages := (total + telegramPageSize - 1) / telegramPageSize
	if totalPages < 1 {
		totalPages = 1
	}
	if page > totalPages {
		page = totalPages
	}
	start := (page - 1) * telegramPageSize
	end := min(total, start+telegramPageSize)

	now := s.now().UTC()
	var b strings.Builder
	b.WriteString(fmt.Sprintf("🔐 <b>证书列表</b> · 第 %d/%d 页（共 %d 张）\n\n", page, totalPages, total))
	if total == 0 {
		b.WriteString("暂无可见证书。")
	} else {
		for _, cert := range certs[start:end] {
			icon := "🟢"
			if strings.EqualFold(cert.Status, "error") || strings.TrimSpace(cert.LastError) != "" {
				icon = "🔴"
			} else if CertificateExpiresSoon(cert, now, now.Add(30*24*time.Hour)) {
				icon = "🟡"
			}
			expiryText := "-"
			if strings.TrimSpace(cert.NotAfter) != "" {
				if parsed, err := time.Parse(time.RFC3339, cert.NotAfter); err == nil {
					days := int(parsed.Sub(now).Hours() / 24)
					expiryText = fmt.Sprintf("%s（剩余 %d 天）", parsed.UTC().Format("2006-01-02"), days)
				} else {
					expiryText = cert.NotAfter
				}
			}
			b.WriteString(fmt.Sprintf("%s <b>#%d %s</b>\n    状态: <code>%s</code> · 签发: <code>%s</code>\n    到期: <code>%s</code>\n",
				icon, cert.ID, html.EscapeString(cert.Domain),
				html.EscapeString(nonEmptyOrDash(cert.Status)),
				html.EscapeString(nonEmptyOrDash(cert.IssuerMode)),
				html.EscapeString(expiryText)))
		}
	}

	navRow := make([]TelegramInlineButton, 0, 3)
	if page > 1 {
		navRow = append(navRow, TelegramInlineButton{Text: "⬅️ 上一页", CallbackData: fmt.Sprintf("n:ct:%d", page-1)})
	}
	navRow = append(navRow, TelegramInlineButton{Text: "🔄 刷新", CallbackData: fmt.Sprintf("n:ct:%d", page)})
	if page < totalPages {
		navRow = append(navRow, TelegramInlineButton{Text: "下一页 ➡️", CallbackData: fmt.Sprintf("n:ct:%d", page+1)})
	}
	return telegramCard{
		Text: b.String(),
		Buttons: [][]TelegramInlineButton{
			navRow,
			{{Text: "📊 返回总览", CallbackData: "n:st"}},
		},
	}
}

func (s *TelegramBotService) renderAlertsCard(ctx context.Context, botID string, access telegramEffectiveAccess, page int) telegramCard {
	alerts := s.getAlertAPI()
	if alerts == nil {
		return telegramCard{Text: "⚠️ 告警服务当前不可用。"}
	}
	if page < 1 {
		page = 1
	}

	var b strings.Builder
	b.WriteString("🔔 <b>告警动态与静默状态</b>\n\n")
	if mute, err := alerts.GetMute(ctx); err == nil {
		if mute.Active {
			b.WriteString(fmt.Sprintf("🔇 当前已静默至 <code>%s</code>", html.EscapeString(mute.MutedUntil)))
			if mute.Reason != "" {
				b.WriteString(fmt.Sprintf("（%s）", html.EscapeString(mute.Reason)))
			}
			b.WriteString("\n\n")
		} else {
			b.WriteString("🔊 当前未开启全局静默。\n\n")
		}
	}

	filteringActive := access.RestrictGroups || !access.Actor.Has(authz.PermissionAll)
	res, err := alerts.QueryDeliveries(ctx, AlertDeliveryQuery{
		Page:      page,
		PageSize:  telegramPageSize,
		Unbounded: filteringActive,
	})
	if err != nil {
		b.WriteString("❌ 获取告警历史失败。")
		return telegramCard{Text: b.String()}
	}

	var visible []AlertDelivery
	var totalPages int
	var currentPage int
	var hasMore bool
	if filteringActive {
		allVisible := s.filterVisibleDeliveries(ctx, access, res.Deliveries)
		total := int64(len(allVisible))
		totalPages = int((total + telegramPageSize - 1) / telegramPageSize)
		if totalPages < 1 {
			totalPages = 1
		}
		currentPage = page
		if currentPage > totalPages {
			currentPage = totalPages
		}
		start := (currentPage - 1) * telegramPageSize
		if start > len(allVisible) {
			start = len(allVisible)
		}
		end := start + telegramPageSize
		if end > len(allVisible) {
			end = len(allVisible)
		}
		visible = allVisible[start:end]
		hasMore = int64(end) < total
	} else {
		visible = res.Deliveries
		currentPage = res.Page
		if currentPage < 1 {
			currentPage = page
		}
		totalPages = int((res.Total + telegramPageSize - 1) / telegramPageSize)
		if totalPages < 1 {
			totalPages = 1
		}
		hasMore = res.HasMore
	}

	b.WriteString(fmt.Sprintf("<b>近期投递</b>（第 %d/%d 页）\n", currentPage, totalPages))
	if len(visible) == 0 {
		b.WriteString("暂无可见告警记录。")
	} else {
		for _, item := range visible {
			icon := "✅"
			if item.Status == "failed" {
				icon = "❌"
			} else if item.Status == "suppressed" {
				icon = "🔇"
			}
			b.WriteString(fmt.Sprintf("%s <b>%s</b>\n    <code>%s</code> · %s\n",
				icon, html.EscapeString(truncateRunes(item.Title, 80)),
				html.EscapeString(item.EventType), html.EscapeString(item.CreatedAt)))
		}
	}

	navRow := make([]TelegramInlineButton, 0, 3)
	if currentPage > 1 {
		navRow = append(navRow, TelegramInlineButton{Text: "⬅️ 上一页", CallbackData: fmt.Sprintf("n:al:%d", currentPage-1)})
	}
	navRow = append(navRow, TelegramInlineButton{Text: "🔄 刷新", CallbackData: fmt.Sprintf("n:al:%d", currentPage)})
	if hasMore {
		navRow = append(navRow, TelegramInlineButton{Text: "下一页 ➡️", CallbackData: fmt.Sprintf("n:al:%d", currentPage+1)})
	}

	buttons := [][]TelegramInlineButton{navRow}
	row2 := []TelegramInlineButton{{Text: "📊 返回总览", CallbackData: "n:st"}}
	if access.CanOperate {
		row2 = append([]TelegramInlineButton{{Text: "🔇 静默设置", CallbackData: "n:mt"}}, row2...)
	}
	buttons = append(buttons, row2)
	return telegramCard{Text: b.String(), Buttons: buttons}
}

func (s *TelegramBotService) renderMuteCard(ctx context.Context, botID string, access telegramEffectiveAccess) telegramCard {
	alerts := s.getAlertAPI()
	if alerts == nil {
		return telegramCard{Text: "⚠️ 告警服务当前不可用。"}
	}
	mute, err := alerts.GetMute(ctx)
	if err != nil {
		return telegramCard{Text: "❌ 查询静默状态失败。"}
	}

	var b strings.Builder
	b.WriteString("🔇 <b>全局告警临时静默</b>\n\n")
	if mute.Active {
		b.WriteString(fmt.Sprintf("当前状态：<b>已静默</b>\n截止时间：<code>%s</code>\n", html.EscapeString(mute.MutedUntil)))
		if mute.Reason != "" {
			b.WriteString(fmt.Sprintf("备注：%s\n", html.EscapeString(mute.Reason)))
		}
	} else {
		b.WriteString("当前状态：<b>未静默</b>（正常发送告警）\n")
	}

	buttons := make([][]TelegramInlineButton, 0, 4)
	if access.CanOperate {
		b.WriteString("\n选择下方时长触发静默（需二次确认）：")
		mk := func(label string, secs int) TelegramInlineButton {
			tok := s.issueActionToken(telegramCallbackToken{
				BotID:           botID,
				ChatID:          access.Binding.ChatID,
				Kind:            tgActMuteSet,
				TargetID:        strconv.Itoa(secs),
				TargetLabel:     label,
				DurationSeconds: secs,
			}, telegramActionMenuTTL)
			return TelegramInlineButton{Text: label, CallbackData: "a:" + tok}
		}
		buttons = append(buttons, []TelegramInlineButton{
			mk("🔇 30 分钟", 1800),
			mk("🔇 1 小时", 3600),
		})
		buttons = append(buttons, []TelegramInlineButton{
			mk("🔇 4 小时", 14400),
			mk("🔇 24 小时", 86400),
		})
		if mute.Active {
			clearTok := s.issueActionToken(telegramCallbackToken{
				BotID:       botID,
				ChatID:      access.Binding.ChatID,
				Kind:        tgActMuteClear,
				TargetLabel: "立即解除全局告警静默",
			}, telegramActionMenuTTL)
			buttons = append(buttons, []TelegramInlineButton{
				{Text: "🔊 立即解除静默", CallbackData: "a:" + clearTok},
			})
		}
	} else {
		b.WriteString("\n<i>当前会话为只读角色，仅可查看静默状态。</i>")
	}
	buttons = append(buttons, []TelegramInlineButton{
		{Text: "🔔 告警列表", CallbackData: "n:al:1"},
		{Text: "📊 总览", CallbackData: "n:st"},
	})
	return telegramCard{Text: b.String(), Buttons: buttons}
}

func (s *TelegramBotService) renderMCPCard(ctx context.Context, botID string, access telegramEffectiveAccess, page int) telegramCard {
	mcpCtrl := s.getMCPController()
	if mcpCtrl == nil {
		return telegramCard{
			Text: "⚠️ MCP 服务当前未启用或不可用。",
			Buttons: [][]TelegramInlineButton{
				{{Text: "📊 返回总览", CallbackData: "n:st"}},
			},
		}
	}
	snap, err := mcpCtrl.Snapshot(ctx, access.Actor)
	if err != nil {
		return telegramCard{
			Text: "❌ 获取 MCP 状态失败或权限不足。",
			Buttons: [][]TelegramInlineButton{
				{{Text: "📊 返回总览", CallbackData: "n:st"}},
			},
		}
	}
	if page < 1 {
		page = 1
	}
	total := len(snap.Clients)
	totalPages := (total + telegramPageSize - 1) / telegramPageSize
	if totalPages < 1 {
		totalPages = 1
	}
	if page > totalPages {
		page = totalPages
	}
	start := (page - 1) * telegramPageSize
	end := min(total, start+telegramPageSize)

	statusStr := "已停用"
	if snap.Enabled {
		statusStr = "已启用"
	}
	var b strings.Builder
	b.WriteString(fmt.Sprintf("🤖 <b>MCP 安全管控台</b>\n全局状态：<b>%s</b> · 客户端共 %d 个（第 %d/%d 页）\n\n", statusStr, total, page, totalPages))

	buttons := make([][]TelegramInlineButton, 0, telegramPageSize+3)
	if total == 0 {
		b.WriteString("暂无 MCP 客户端。")
	} else {
		for _, client := range snap.Clients[start:end] {
			icon := "🟢"
			if !strings.EqualFold(client.Status, "active") {
				icon = "⚪"
			}
			actions := strings.Join(client.Actions, ",")
			if actions == "" {
				actions = "-"
			}
			b.WriteString(fmt.Sprintf("%s <b>%s</b> (<code>%s</code>)\n    状态: <code>%s</code> · 权限: <code>%s</code>\n",
				icon, html.EscapeString(client.Name), html.EscapeString(client.ID),
				html.EscapeString(client.Status), html.EscapeString(truncateRunes(actions, 60))))
			if client.LastUsedAt != "" {
				b.WriteString(fmt.Sprintf("    最近使用: <code>%s</code>\n", html.EscapeString(client.LastUsedAt)))
			}
			if access.CanRevokeMCP && strings.EqualFold(client.Status, "active") {
				tok := s.issueActionToken(telegramCallbackToken{
					BotID:       botID,
					ChatID:      access.Binding.ChatID,
					Kind:        tgActMCPRevoke,
					TargetID:    client.ID,
					TargetLabel: client.Name,
				}, telegramActionMenuTTL)
				buttons = append(buttons, []TelegramInlineButton{
					{
						Text:         truncateRunes("🚫 紧急撤销 "+client.Name, 40),
						CallbackData: "a:" + tok,
					},
				})
			}
		}
	}

	navRow := make([]TelegramInlineButton, 0, 3)
	if page > 1 {
		navRow = append(navRow, TelegramInlineButton{Text: "⬅️ 上一页", CallbackData: fmt.Sprintf("n:mc:%d", page-1)})
	}
	navRow = append(navRow, TelegramInlineButton{Text: "📜 MCP 审计", CallbackData: "n:ma:1"})
	if page < totalPages {
		navRow = append(navRow, TelegramInlineButton{Text: "下一页 ➡️", CallbackData: fmt.Sprintf("n:mc:%d", page+1)})
	}
	buttons = append(buttons, navRow)
	buttons = append(buttons, []TelegramInlineButton{
		{Text: "🔄 刷新", CallbackData: fmt.Sprintf("n:mc:%d", page)},
		{Text: "📊 返回总览", CallbackData: "n:st"},
	})
	return telegramCard{Text: b.String(), Buttons: buttons}
}

func (s *TelegramBotService) renderMCPAuditCard(ctx context.Context, access telegramEffectiveAccess, page int) telegramCard {
	mcpCtrl := s.getMCPController()
	if mcpCtrl == nil {
		return telegramCard{Text: "⚠️ MCP 服务当前不可用。"}
	}
	entries, err := mcpCtrl.QueryAudit(ctx, access.Actor, 25)
	if err != nil {
		return telegramCard{Text: "❌ 获取 MCP 审计失败或权限不足。"}
	}
	if page < 1 {
		page = 1
	}
	total := len(entries)
	totalPages := (total + telegramPageSize - 1) / telegramPageSize
	if totalPages < 1 {
		totalPages = 1
	}
	if page > totalPages {
		page = totalPages
	}
	start := (page - 1) * telegramPageSize
	end := min(total, start+telegramPageSize)

	var b strings.Builder
	b.WriteString(fmt.Sprintf("📜 <b>近期 MCP 调用审计</b> · 第 %d/%d 页\n\n", page, totalPages))
	if total == 0 {
		b.WriteString("暂无 MCP 审计记录。")
	} else {
		for _, item := range entries[start:end] {
			icon := "✅"
			if strings.EqualFold(item.Decision, "denied") || strings.EqualFold(item.Decision, "error") {
				icon = "❌"
			}
			clientLabel := nonEmptyOrDash(item.ClientName)
			if clientLabel == "-" {
				clientLabel = nonEmptyOrDash(item.ClientID)
			}
			b.WriteString(fmt.Sprintf("%s <b>%s</b> → <code>%s</code> (%s)\n    时间: <code>%s</code>\n",
				icon, html.EscapeString(clientLabel), html.EscapeString(nonEmptyOrDash(item.Tool)),
				html.EscapeString(item.Decision), html.EscapeString(item.CreatedAt)))
		}
	}

	navRow := make([]TelegramInlineButton, 0, 3)
	if page > 1 {
		navRow = append(navRow, TelegramInlineButton{Text: "⬅️ 上一页", CallbackData: fmt.Sprintf("n:ma:%d", page-1)})
	}
	navRow = append(navRow, TelegramInlineButton{Text: "🤖 返回 MCP", CallbackData: "n:mc:1"})
	if page < totalPages {
		navRow = append(navRow, TelegramInlineButton{Text: "下一页 ➡️", CallbackData: fmt.Sprintf("n:ma:%d", page+1)})
	}
	return telegramCard{
		Text: b.String(),
		Buttons: [][]TelegramInlineButton{
			navRow,
			{{Text: "📊 返回总览", CallbackData: "n:st"}},
		},
	}
}

// --- Visibility & Formatting Helpers ---

func (s *TelegramBotService) visibleAgents(ctx context.Context, access telegramEffectiveAccess) ([]AgentSummary, error) {
	all, err := s.agents.List(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]AgentSummary, 0, len(all))
	for _, ag := range all {
		if s.canAccessResource(ctx, access, "agent", ag.ID) {
			out = append(out, ag)
		}
	}
	return out, nil
}

func (s *TelegramBotService) visibleCertificates(ctx context.Context, access telegramEffectiveAccess) ([]ManagedCertificate, error) {
	all, err := s.certificates.List(ctx, "")
	if err != nil {
		return nil, err
	}
	out := make([]ManagedCertificate, 0, len(all))
	for _, cert := range all {
		if !s.canAccessResource(ctx, access, "certificate", strconv.Itoa(cert.ID)) {
			continue
		}
		targetOK := true
		for _, agID := range cert.TargetAgentIDs {
			if strings.TrimSpace(agID) != "" && !s.canAccessResource(ctx, access, "agent", agID) {
				targetOK = false
				break
			}
		}
		if targetOK {
			out = append(out, cert)
		}
	}
	return out, nil
}

func (s *TelegramBotService) filterVisibleDeliveries(ctx context.Context, access telegramEffectiveAccess, items []AlertDelivery) []AlertDelivery {
	if !access.RestrictGroups && access.Actor.Has(authz.PermissionAll) {
		return items
	}
	out := make([]AlertDelivery, 0, len(items))
	for _, item := range items {
		switch {
		case item.EventType == AlertEventBackendUnhealthy || item.EventType == AlertEventBackendRecovered || item.EventType == AlertEventMCPServiceChanged:
			if len(item.AffectedServices) == 0 {
				continue
			}
			visibleServices := make([]ServiceReference, 0, len(item.AffectedServices))
			for _, ref := range item.AffectedServices {
				kind := "http_rule"
				if ref.Kind == storage.ServiceKindPort {
					kind = "l4_rule"
				}
				if s.canAccessResource(ctx, access, kind, fmt.Sprintf("%s:%d", ref.EntryAgentID, ref.ID)) {
					visibleServices = append(visibleServices, ref)
				}
			}
			if len(visibleServices) == 0 {
				continue
			}
			item.AffectedServices = visibleServices
		case item.EventType == AlertEventMCPClientRevoked || item.EventType == AlertEventMCPClientRotated:
			if !access.Actor.Has(authz.PermissionSystemAdmin) {
				continue
			}
		case strings.HasPrefix(item.EventType, "node.") || strings.HasPrefix(item.EventType, "traffic."):
			if item.TargetID != "" && !s.canAccessResource(ctx, access, "agent", item.TargetID) {
				continue
			}
		case strings.HasPrefix(item.EventType, "cert."):
			if item.TargetID != "" && !s.canAccessResource(ctx, access, "certificate", item.TargetID) {
				continue
			}
		}
		out = append(out, item)
	}
	return out
}

func (s *TelegramBotService) sendCard(ctx context.Context, bot storage.TelegramBotRow, sec map[string]string, chatID string, card telegramCard) error {
	payload := map[string]any{
		"chat_id":                  chatID,
		"text":                     truncateTelegramHTML(card.Text),
		"parse_mode":               "HTML",
		"disable_web_page_preview": true,
	}
	if len(card.Buttons) > 0 {
		payload["reply_markup"] = map[string]any{
			"inline_keyboard": card.Buttons,
		}
	}
	return s.callSendMessage(ctx, bot.APIBaseURL, sec["bot_token"], sec["proxy_url"], payload)
}

func (s *TelegramBotService) editOrSendCard(ctx context.Context, bot storage.TelegramBotRow, sec map[string]string, chatID string, messageID int64, card telegramCard) error {
	text := truncateTelegramHTML(card.Text)
	if messageID > 0 {
		payload := map[string]any{
			"chat_id":                  chatID,
			"message_id":               messageID,
			"text":                     text,
			"parse_mode":               "HTML",
			"disable_web_page_preview": true,
		}
		if len(card.Buttons) > 0 {
			payload["reply_markup"] = map[string]any{
				"inline_keyboard": card.Buttons,
			}
		}
		err := s.callEditMessageText(ctx, bot.APIBaseURL, sec["bot_token"], sec["proxy_url"], payload)
		if err == nil {
			return nil
		}
		var apiErr *telegramAPIError
		if errors.As(err, &apiErr) && strings.Contains(strings.ToLower(apiErr.Description), "message is not modified") {
			return nil
		}
	}
	return s.sendCard(ctx, bot, sec, chatID, card)
}

func truncateTelegramHTML(text string) string {
	runes := []rune(text)
	if len(runes) <= telegramMaxMessageRunes {
		return text
	}
	return string(runes[:telegramMaxMessageRunes]) + "\n…（内容过长已截断）"
}

func serviceStatusEmoji(status string) string {
	switch status {
	case ServiceStatusActive:
		return "🟢"
	case ServiceStatusPending:
		return "🟡"
	case ServiceStatusDisabled:
		return "⏸️"
	case ServiceStatusDegraded, ServiceStatusFailed, ServiceStatusBlocked, ServiceStatusAttention:
		return "🔴"
	default:
		return "⚪"
	}
}

func serviceEntryLabel(view ServiceView) string {
	if view.Kind == storage.ServiceKindWeb && strings.TrimSpace(view.Entry.FrontendURL) != "" {
		return strings.TrimSpace(view.Entry.FrontendURL)
	}
	proto := strings.ToUpper(strings.TrimSpace(view.Entry.Protocol))
	if proto == "" {
		proto = "TCP"
	}
	if view.Entry.ListenPortEnd > view.Entry.ListenPort {
		return fmt.Sprintf("%s :%d-%d", proto, view.Entry.ListenPort, view.Entry.ListenPortEnd)
	}
	if view.Entry.ListenPort > 0 {
		return fmt.Sprintf("%s :%d", proto, view.Entry.ListenPort)
	}
	return proto
}

func nonEmptyOrDash(raw string) string {
	if trimmed := strings.TrimSpace(raw); trimmed != "" {
		return trimmed
	}
	return "-"
}
