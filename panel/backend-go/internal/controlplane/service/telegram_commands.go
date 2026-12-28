package service

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"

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
		{Command: "start", Description: "🤖 运维菜单"},
		{Command: "status", Description: "📊 运行总览"},
		{Command: "services", Description: "🌐 服务查询与操作 · 可附关键词"},
		{Command: "nodes", Description: "🖥️ 节点状态"},
		{Command: "certs", Description: "🔐 证书到期与签发"},
		{Command: "alerts", Description: "🔔 告警投递"},
		{Command: "mute", Description: "🔇 静默与恢复推送"},
		{Command: "mcp", Description: "🤖 MCP 客户端与审计"},
		{Command: "help", Description: "❓ 命令与权限"},
	}
}

// Keep new replies in the originating forum topic, including fallback sends
// when Telegram cannot edit an older message.
type telegramThreadKey struct{}

func telegramReplyContext(ctx context.Context, msg *telegramMessage) context.Context {
	if msg.IsTopicMessage && msg.ThreadID > 0 {
		return context.WithValue(ctx, telegramThreadKey{}, msg.ThreadID)
	}
	return ctx
}

func (s *TelegramBotService) processUpdate(ctx context.Context, bot storage.TelegramBotRow, sec map[string]string, upd telegramUpdate) {
	if cb := upd.CallbackQuery; cb != nil {
		if cb.Message == nil {
			return
		}
		s.touchRuntimeActivity(bot.ID)
		s.handleIncomingCallback(telegramReplyContext(ctx, cb.Message), bot, sec, cb)
		return
	}
	if msg := upd.Message; msg != nil {
		s.touchRuntimeActivity(bot.ID)
		s.handleIncomingMessage(telegramReplyContext(ctx, msg), bot, sec, msg)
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
	if isCmd {
		// A group bot can receive commands explicitly addressed to another bot.
		if _, dest, ok := strings.Cut(strings.Fields(msg.Text)[0], "@"); ok && (dest == "" || !strings.EqualFold(dest, bot.BotUsername)) {
			return
		}
		switch cmd {
		case "start", "help", "bind", "status", "services", "nodes", "certs", "alerts", "mute", "mcp":
		default:
			cmd = "unknown" // Never echo arbitrary user input in a reply or audit record.
		}
	}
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
		filter := ""
		if arg != "" {
			filter = s.issueActionToken(telegramCallbackToken{BotID: bot.ID, ChatID: chatID, Kind: tgServiceQuery, TargetLabel: arg}, telegramActionMenuTTL)
		}
		card = s.renderServicesCard(ctx, bot.ID, access, 1, filter)
	case "nodes":
		card = s.renderNodesCard(ctx, access, 1)
	case "certs":
		card = s.renderCertsCard(ctx, access, 1)
	case "alerts":
		card = s.renderAlertsCard(ctx, access, 1, false)
	case "mute":
		card = s.renderMuteCard(ctx, bot.ID, access)
	case "mcp":
		card = s.renderMCPCard(ctx, bot.ID, access, 1)
	default:
		card = telegramCard{
			Text: "未知命令，请用 /help 查看可用操作。",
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

func telegramAlertLinks(access telegramEffectiveAccess) []TelegramInlineButton {
	row := []TelegramInlineButton{{Text: "🔔 告警", CallbackData: "n:al:1"}}
	if access.Actor.Has(authz.PermissionSystemAdmin) {
		row = append(row, TelegramInlineButton{Text: "🤖 MCP", CallbackData: "n:mc:1"})
	}
	return row
}

func (s *TelegramBotService) renderStartCard(bot storage.TelegramBotRow, access telegramEffectiveAccess) telegramCard {
	role := "只读"
	if access.CanOperate {
		role = "运维"
	}
	return telegramCard{
		Text: fmt.Sprintf("🤖 <b>%s</b> · %s\n/services 关键词 搜索服务", telegramText(bot.Name, 64), role),
		Buttons: [][]TelegramInlineButton{
			{{Text: "📊 运行总览", CallbackData: "n:st"}, {Text: "🌐 服务列表", CallbackData: "n:sv:1"}},
			{{Text: "🖥️ 节点", CallbackData: "n:nd:1"}, {Text: "🔐 证书", CallbackData: "n:ct:1"}},
			telegramAlertLinks(access),
		},
	}
}

func (s *TelegramBotService) renderHelpCard(bot storage.TelegramBotRow, access telegramEffectiveAccess) telegramCard {
	role := "只读 · 可查询状态和投递记录"
	if access.CanOperate {
		role = "运维 · 可诊断、重试、启停服务和设置静默"
		if access.CanRevokeMCP {
			role += "，可撤销 MCP 客户端"
		}
		role += "。\n变更需原发起人在 60 秒内确认。"
	}
	text := fmt.Sprintf("❓ <b>%s</b>\n%s\n\n/status 运行总览\n/services 关键词 搜索服务\n/nodes 节点状态    /certs 证书到期\n/alerts 投递记录    /mute 全局静默", telegramText(bot.Name, 64), role)
	if access.Actor.Has(authz.PermissionSystemAdmin) {
		text += "\n/mcp 客户端与审计"
	}
	return telegramCard{
		Text:    text,
		Buttons: [][]TelegramInlineButton{{{Text: "📊 运行总览", CallbackData: "n:st"}, {Text: "🌐 服务列表", CallbackData: "n:sv:1"}}},
	}
}

func (s *TelegramBotService) renderStatusCard(ctx context.Context, botID string, access telegramEffectiveAccess) telegramCard {
	var b strings.Builder
	fmt.Fprintf(&b, "📊 <b>运行总览</b> · %s\n", s.displayClock.stamp(s.now()))
	var buttons [][]TelegramInlineButton
	if s.services != nil {
		// ListPage.Counts has only all/web/port/attention. Tally visible states
		// in the same pass, without requesting the whole service list.
		var active, disabled int
		res, err := s.services.ListPage(ctx, ServiceListQuery{Page: 1, PageSize: 1, Visible: func(v ServiceView) (bool, error) {
			if !s.isServiceVisible(ctx, access, v) {
				return false, nil
			}
			if !ServiceNeedsAttention(v) {
				switch v.Status {
				case ServiceStatusActive:
					active++
				case ServiceStatusDisabled:
					disabled++
				}
			}
			return true, nil
		}})
		if err != nil {
			b.WriteString("\n🌐 服务    暂不可用")
		} else {
			attention := res.Counts[ServiceStatusAttention]
			if active == res.Total {
				fmt.Fprintf(&b, "\n🌐 <b>服务</b>    正常 %d", active)
			} else {
				fmt.Fprintf(&b, "\n🌐 <b>服务 %d</b>    正常 %d", res.Total, active)
			}
			if attention > 0 {
				fmt.Fprintf(&b, " · 需关注 %d", attention)
				buttons = append(buttons, []TelegramInlineButton{{Text: fmt.Sprintf("⚠️ 查看 %d 个需关注的服务", attention), CallbackData: "n:sv:1:attention"}})
			}
			if disabled > 0 {
				fmt.Fprintf(&b, " · 停用 %d", disabled)
			}
			if pending := res.Total - active - disabled - attention; pending > 0 {
				fmt.Fprintf(&b, " · 处理中 %d", pending)
			}
		}
	}
	if s.agents != nil {
		agents, err := s.visibleAgents(ctx, access)
		if err != nil {
			b.WriteString("\n🖥️ 节点    暂不可用")
		} else {
			offline, syncIssues := 0, 0
			for _, ag := range agents {
				rank, _ := telegramNodeState(ag)
				if rank == 0 {
					offline++
				} else if rank < 3 {
					syncIssues++
				}
			}
			fmt.Fprintf(&b, "\n🖥️ <b>节点</b>    在线 %d", len(agents)-offline)
			if offline > 0 {
				fmt.Fprintf(&b, " · 离线 %d", offline)
			}
			if syncIssues > 0 {
				fmt.Fprintf(&b, " · 未同步 %d", syncIssues)
			}
		}
	}
	if s.certificates != nil {
		certs, err := s.visibleCertificates(ctx, access)
		if err != nil {
			b.WriteString("\n🔐 证书    暂不可用")
		} else {
			now := s.now().UTC()
			counts := map[int]int{}
			for _, cert := range certs {
				counts[telegramCertificateState(cert, now).rank]++
			}
			b.WriteString("\n🔐 <b>证书</b>")
			var labels []string
			if len(certs) == 0 {
				labels = append(labels, "暂无证书")
			}
			for i, label := range []string{"过期", "异常", "临期", "待核查", "有效", "停用"} {
				if counts[i] != 0 {
					labels = append(labels, fmt.Sprintf("%s %d", label, counts[i]))
				}
			}
			b.WriteString("    " + strings.Join(labels, " · "))
		}
	}
	if alerts := s.getAlertAPI(); alerts != nil {
		b.WriteString("\n🔔 <b>告警</b>    ")
		if mute, err := alerts.GetMute(ctx); err != nil {
			b.WriteString("静默状态未知")
		} else if mute.Active {
			b.WriteString("静默至 " + s.displayClock.timestamp(mute.MutedUntil))
		} else {
			b.WriteString("未静默")
		}
	}
	if ctrl := s.getMCPController(); ctrl != nil {
		if snap, err := ctrl.Snapshot(ctx, access.Actor); err == nil {
			active := 0
			for _, client := range snap.Clients {
				if client.Status == "active" && len(client.Actions) > 0 {
					active++
				}
			}
			if snap.Enabled {
				fmt.Fprintf(&b, "\n🤖 <b>MCP</b>    有效客户端 %d", active)
			} else {
				b.WriteString("\n🤖 <b>MCP</b>    已停用")
			}
		} else if !errors.Is(err, ErrTelegramForbidden) {
			b.WriteString("\n🤖 MCP    暂不可用")
		}
	}
	buttons = append(buttons,
		[]TelegramInlineButton{{Text: "🌐 服务", CallbackData: "n:sv:1"}, {Text: "🖥️ 节点", CallbackData: "n:nd:1"}, {Text: "🔐 证书", CallbackData: "n:ct:1"}},
		append(telegramAlertLinks(access), TelegramInlineButton{Text: "🔄 刷新", CallbackData: "n:st"}),
	)
	return telegramCard{Text: b.String(), Buttons: buttons}
}

// Search terms stay server-side. Only the short, chat-bound reference travels
// through Telegram's 64-byte callback_data and the navigation audit trail.
func serviceListLink(page int, filter string) string {
	link := "n:sv:" + strconv.Itoa(page)
	if filter != "" {
		link += ":" + filter
	}
	return link
}

func serviceDetailLink(id, page int, filter string) string {
	link := "n:sd:" + strconv.Itoa(id)
	if page > 1 || filter != "" {
		link += ":" + strings.TrimPrefix(serviceListLink(page, filter), "n:sv:")
	}
	return link
}

func (s *TelegramBotService) renderServicesCard(ctx context.Context, botID string, access telegramEffectiveAccess, page int, filter string) telegramCard {
	if s.services == nil {
		return telegramProblem("服务中心暂不可用。")
	}
	title := "🌐 服务列表"
	list := ServiceListQuery{Page: max(page, 1), PageSize: telegramPageSize, Visible: func(v ServiceView) (bool, error) { return s.isServiceVisible(ctx, access, v), nil }}
	switch filter {
	case "":
	case "attention":
		list.Status = ServiceStatusAttention
		title = "⚠️ 需关注的服务"
	default:
		tok, found := s.lookupActionToken(filter)
		if !found || tok.BotID != botID || tok.ChatID != access.Binding.ChatID || tok.Kind != tgServiceQuery {
			return telegramBack("⌛ 搜索已过期，请重新发送 /services 关键词。", "🌐 全部服务", "n:sv:1")
		}
		list.Q = tok.TargetLabel
		title = "🔎 搜索 · " + telegramText(list.Q, 32)
	}
	res, err := s.services.ListPage(ctx, list)
	if err != nil {
		return telegramProblem("未能读取服务列表，请稍后重试。")
	}
	current, pages, _, _ := telegramPage(res.Page, res.Total)
	if current != res.Page && res.Total > 0 {
		list.Page = current
		res, err = s.services.ListPage(ctx, list)
		if err != nil {
			return telegramProblem("未能读取服务列表，请稍后重试。")
		}
	}
	var b strings.Builder
	b.WriteString(telegramListHeading(title, res.Total, current, pages))
	var buttons [][]TelegramInlineButton
	if len(res.Items) == 0 {
		if list.Q != "" {
			b.WriteString("\n\n没有匹配结果，请换个关键词。")
		} else if filter == "attention" {
			b.WriteString("\n\n当前没有需关注的服务。")
		} else {
			b.WriteString("\n\n暂无可见服务。")
		}
	} else {
		if filter == "" {
			b.WriteString("\n/services 关键词 搜索服务")
		}
		var row []TelegramInlineButton
		for _, item := range res.Items {
			icon, state := telegramServiceState(item)
			fmt.Fprintf(&b, "\n\n%s <b>#%d %s</b> · %s", icon, item.ID, telegramText(item.Name, 42), state)
			if entry := telegramServiceEntryHint(item); entry != "" {
				fmt.Fprintf(&b, "\n<code>%s</code>", telegramText(entry, 80))
			}
			row = append(row, TelegramInlineButton{Text: fmt.Sprintf("#%d", item.ID), CallbackData: serviceDetailLink(item.ID, current, filter)})
		}
		buttons = append(buttons, row)
	}
	pager := telegramPager(current, pages, func(p int) string { return serviceListLink(p, filter) })
	if pages > 1 {
		buttons = append(buttons, pager)
		pager = nil
	}
	if filter != "" {
		pager = append(pager, TelegramInlineButton{Text: "🌐 全部服务", CallbackData: "n:sv:1"})
	} else if count := res.Counts[ServiceStatusAttention]; count > 0 {
		pager = append(pager, TelegramInlineButton{Text: fmt.Sprintf("⚠️ 需关注 %d", count), CallbackData: "n:sv:1:attention"})
	}
	buttons = append(buttons, append(pager, TelegramInlineButton{Text: "📊 返回总览", CallbackData: "n:st"}))
	return telegramCard{Text: b.String(), Buttons: buttons}
}

func (s *TelegramBotService) renderServiceDetailCard(ctx context.Context, botID string, access telegramEffectiveAccess, serviceID, page int, filter string) telegramCard {
	if s.services == nil {
		return telegramProblem("服务中心暂不可用。")
	}
	back := serviceListLink(page, filter)
	view, err := s.services.Get(ctx, serviceID)
	if err != nil || !s.isServiceVisible(ctx, access, view) {
		return telegramBack("⛔ 服务不存在或无权访问。", "⬅️ 返回列表", back)
	}
	nodeName := s.telegramNodeResolver(ctx, access, view.Nodes)
	var b strings.Builder
	icon, state := telegramServiceState(view)
	fmt.Fprintf(&b, "%s <b>#%d %s</b> · %s", icon, view.ID, telegramText(view.Name, 80), state)
	if len(view.Issues) > 0 {
		issue := view.Issues[0]
		b.WriteString("\n" + telegramIssue(issue, nodeName(issue.AgentID)))
		if len(view.Issues) > 1 {
			fmt.Fprintf(&b, "，另有 %d 项", len(view.Issues)-1)
		}
	}
	fmt.Fprintf(&b, "\n\n入口    <code>%s</code>\n入口节点    %s", telegramText(serviceEntryLabel(view), 120), telegramText(nodeName(view.EntryAgentID), 64))
	if view.ServiceAgentID != "" && view.ServiceAgentID != view.EntryAgentID {
		fmt.Fprintf(&b, "\n服务节点    %s", telegramText(nodeName(view.ServiceAgentID), 64))
	}
	if h := view.Health; h != nil {
		fmt.Fprintf(&b, "\n后端    健康 %d · 异常 %d", h.Healthy, h.Unhealthy)
		if h.Unknown > 0 {
			fmt.Fprintf(&b, " · 未知 %d", h.Unknown)
		}
	}
	if view.Certificate != nil && view.Certificate.State != "" {
		b.WriteString("\n证书    " + telegramServiceStatus(view.Certificate.State))
	}
	var buttons [][]TelegramInlineButton
	detail := serviceDetailLink(view.ID, page, filter)
	if access.CanOperate && view.Status != ServiceStatusDeleting && view.Status != ServiceStatusDeleted {
		action := func(label, kind string) TelegramInlineButton {
			id := s.issueActionToken(telegramCallbackToken{BotID: botID, ChatID: access.Binding.ChatID, Kind: kind, TargetID: strconv.Itoa(view.ID), TargetLabel: view.Name, DetailLink: detail}, telegramActionMenuTTL)
			return TelegramInlineButton{Text: label, CallbackData: "a:" + id}
		}
		var row []TelegramInlineButton
		if _, err := ServiceDiagnoseTask(view); err == nil && s.tasks != nil {
			row = append(row, action("🔎 运行诊断", tgActServiceDiagnose))
		}
		row = append(row, action("🔁 重试应用", tgActServiceRetry))
		if view.Enabled {
			row = append(row, action("⏸️ 停用服务", tgActServiceDisable))
		} else {
			row = append(row, action("▶️ 启用服务", tgActServiceEnable))
		}
		buttons = append(buttons, row)
	}
	buttons = append(buttons, []TelegramInlineButton{{Text: "⬅️ 返回列表", CallbackData: back}, {Text: "🔄 刷新", CallbackData: detail}})
	return telegramCard{Text: b.String(), Buttons: buttons}
}

func (s *TelegramBotService) renderNodesCard(ctx context.Context, access telegramEffectiveAccess, page int) telegramCard {
	if s.agents == nil {
		return telegramProblem("节点服务暂不可用。")
	}
	agents, err := s.visibleAgents(ctx, access)
	if err != nil {
		return telegramProblem("未能读取节点列表。")
	}
	sort.Slice(agents, func(i, j int) bool {
		left, _ := telegramNodeState(agents[i])
		right, _ := telegramNodeState(agents[j])
		if left != right {
			return left < right
		}
		if agents[i].Name != agents[j].Name {
			return agents[i].Name < agents[j].Name
		}
		return agents[i].ID < agents[j].ID
	})
	page, pages, start, end := telegramPage(page, len(agents))
	var b strings.Builder
	b.WriteString(telegramListHeading("🖥️ 节点", len(agents), page, pages))
	remote, aligned, pinned := 0, 0, 0
	commonDigest := ""
	for _, ag := range agents {
		if ag.IsLocal {
			continue
		}
		remote++
		digest := agentPackageDigestHex(ag.RuntimePackageSHA256)
		if remote == 1 {
			commonDigest = digest
		} else if digest != commonDigest {
			commonDigest = ""
		}
		if ag.DesiredVersion != "" {
			pinned++
		} else if ag.PackageSyncStatus == "aligned" {
			aligned++
		}
	}
	allAligned := remote > 0 && aligned == remote
	shared := commonDigest != "" && (allAligned || remote > 1)
	if allAligned {
		fmt.Fprintf(&b, "\n%d 个远程节点均与面板包一致", remote)
		if shared {
			fmt.Fprintf(&b, " · <code>%s</code>", commonDigest[:8])
		}
	} else if shared {
		fmt.Fprintf(&b, "\n%d 个远程节点 · 运行包 <code>%s</code>", remote, commonDigest[:8])
		if pinned > 0 {
			fmt.Fprintf(&b, " · %d 个已锁定", pinned)
		}
	}
	if len(agents) == 0 {
		b.WriteString("\n\n暂无可见节点。")
	}
	for _, ag := range agents[start:end] {
		_, state := telegramNodeState(ag)
		name := NodeDisplayName(ag.ID, ag.Name)
		fmt.Fprintf(&b, "\n%s    <b>%s</b>", state, telegramText(name, 54))
		named := ag.DesiredVersion != "" && !strings.HasPrefix(ag.DesiredVersion, "sha256:")
		if ag.IsLocal || !shared || (named && ag.PackageSyncStatus == "aligned" && strings.EqualFold(commonDigest, ag.DesiredPackageSHA256)) {
			b.WriteString(" · " + telegramNodeVersion(ag))
		}
		if ag.DesiredVersion != "" {
			if ag.PackageSyncStatus == "unavailable" {
				b.WriteString(" · 固定包不可用")
			} else {
				b.WriteString(" · 已锁定")
			}
		}
		if ag.PackageSyncStatus == "pending" {
			b.WriteString(" · 包待同步")
		}
		if ag.CurrentRevision < ag.DesiredRevision {
			fmt.Fprintf(&b, " · 同步 %d/%d", ag.CurrentRevision, ag.DesiredRevision)
		}
	}
	return telegramCard{Text: b.String(), Buttons: telegramListButtons("nd", page, pages)}
}

func (s *TelegramBotService) renderCertsCard(ctx context.Context, access telegramEffectiveAccess, page int) telegramCard {
	if s.certificates == nil {
		return telegramProblem("证书服务暂不可用。")
	}
	certs, err := s.visibleCertificates(ctx, access)
	if err != nil {
		return telegramProblem("未能读取证书列表。")
	}
	now := s.now().UTC()
	states := make(map[int]telegramCertState, len(certs))
	for _, cert := range certs {
		states[cert.ID] = telegramCertificateState(cert, now)
	}
	sort.Slice(certs, func(i, j int) bool {
		left, right := states[certs[i].ID], states[certs[j].ID]
		if left.rank != right.rank {
			return left.rank < right.rank
		}
		if !left.expiry.Equal(right.expiry) {
			return left.expiry.Before(right.expiry)
		}
		return certs[i].ID < certs[j].ID
	})
	page, pages, start, end := telegramPage(page, len(certs))
	var b strings.Builder
	b.WriteString(telegramListHeading("🔐 证书", len(certs), page, pages))
	if len(certs) == 0 {
		b.WriteString("\n\n暂无可见证书。")
	}
	for _, cert := range certs[start:end] {
		state := states[cert.ID]
		fmt.Fprintf(&b, "\n\n%s    <b>%s</b>\n%s", state.label, telegramText(cert.Domain, 96), state.remaining(s.displayClock.local(now)))
	}
	return telegramCard{Text: b.String(), Buttons: telegramListButtons("ct", page, pages)}
}

func (s *TelegramBotService) renderAlertsCard(ctx context.Context, access telegramEffectiveAccess, page int, failedOnly bool) telegramCard {
	alerts := s.getAlertAPI()
	if alerts == nil {
		return telegramProblem("告警服务暂不可用。")
	}
	scoped := access.RestrictGroups || !access.Actor.Has(authz.PermissionAll)
	query := AlertDeliveryQuery{Page: max(1, page), PageSize: telegramPageSize, Unbounded: scoped}
	title, kind := "🔔 告警投递", "al"
	toggle := TelegramInlineButton{Text: "🔴 仅看失败", CallbackData: "n:af:1"}
	if failedOnly {
		query.Status = "failed"
		title, kind = "🔴 投递失败", "af"
		toggle = TelegramInlineButton{Text: "📋 全部记录", CallbackData: "n:al:1"}
	}
	res, err := alerts.QueryDeliveries(ctx, query)
	if err != nil {
		return telegramProblem("未能读取告警投递记录。")
	}
	visible := res.Deliveries
	if scoped {
		visible = s.filterVisibleDeliveries(ctx, access, visible)
		res.Total = int64(len(visible))
	}
	current, pages, start, end := telegramPage(page, int(res.Total))
	if scoped {
		visible = visible[start:end]
	} else if current != query.Page && res.Total > 0 {
		query.Page = current
		res, err = alerts.QueryDeliveries(ctx, query)
		if err != nil {
			return telegramProblem("未能读取告警投递记录。")
		}
		visible = res.Deliveries
	}
	var b strings.Builder
	b.WriteString(telegramListHeading(title, int(res.Total), current, pages))
	if mute, err := alerts.GetMute(ctx); err != nil {
		b.WriteString("\n全局静默状态未知")
	} else if mute.Active {
		b.WriteString("\n🔇 全局静默至 " + s.displayClock.timestamp(mute.MutedUntil))
		if mute.Reason != "" {
			b.WriteString(" · " + telegramText(mute.Reason, 60))
		}
	} else {
		b.WriteString(" · 未静默")
	}
	if len(visible) == 0 {
		if failedOnly {
			b.WriteString("\n\n没有投递失败的记录。")
		} else {
			b.WriteString("\n\n暂无可见告警记录。")
		}
	}
	for _, item := range visible {
		status := map[string]string{"sent": "✅ 已发送", "failed": "🔴 失败", "suppressed": "🔕 已抑制"}[item.Status]
		if status == "" {
			status = "未知"
		}
		title := item.Title
		if item.EventType == AlertEventMCPServiceChanged {
			if op, ok := strings.CutPrefix(title, "MCP 服务变更："); ok {
				title = "MCP · " + telegramOperation(op)
			}
		}
		if nodeAlert(item.EventType) {
			title, _ = displayAlertAgent(title, "", item.TargetID, NodeDisplayName(item.TargetID, item.AgentName))
		}
		if !scoped && len(item.AffectedServices) == 1 && (item.EventType == AlertEventBackendUnhealthy || item.EventType == AlertEventBackendRecovered || item.EventType == AlertEventMCPServiceChanged) {
			service := item.AffectedServices[0]
			title += fmt.Sprintf(" · #%d %s", service.ID, service.Name)
		}
		fmt.Fprintf(&b, "\n\n<b>%s</b>\n%s", telegramText(title, 80), status)
		if !scoped && item.ChannelName != "" {
			b.WriteString(" · " + telegramText(item.ChannelName, 36))
		}
		b.WriteString(" · " + s.displayClock.timestamp(item.CreatedAt))
	}
	pager := telegramPager(current, pages, func(p int) string { return fmt.Sprintf("n:%s:%d", kind, p) })
	actions := []TelegramInlineButton{toggle}
	if access.CanOperate {
		actions = append(actions, TelegramInlineButton{Text: "🔇 静默设置", CallbackData: "n:mt"})
	}
	actions = append(actions, TelegramInlineButton{Text: "📊 返回总览", CallbackData: "n:st"})
	return telegramCard{Text: b.String(), Buttons: [][]TelegramInlineButton{pager, actions}}
}

func (s *TelegramBotService) renderMuteCard(ctx context.Context, botID string, access telegramEffectiveAccess) telegramCard {
	alerts := s.getAlertAPI()
	if alerts == nil {
		return telegramProblem("告警服务暂不可用。")
	}
	mute, err := alerts.GetMute(ctx)
	if err != nil {
		return telegramProblem("未能读取静默状态。")
	}
	var b strings.Builder
	b.WriteString("🔇 <b>全局告警静默</b>")
	if mute.Active {
		b.WriteString("\n已静默至 " + s.displayClock.timestamp(mute.MutedUntil))
		if mute.Reason != "" {
			b.WriteString("\n" + telegramText(mute.Reason, 100))
		}
	} else {
		b.WriteString(" · 未静默")
	}
	var buttons [][]TelegramInlineButton
	if access.CanOperate {
		makeButton := func(label, kind string, seconds int) TelegramInlineButton {
			tok := s.issueActionToken(telegramCallbackToken{
				BotID: botID, ChatID: access.Binding.ChatID, Kind: kind, TargetID: strconv.Itoa(seconds),
				TargetLabel: label, DurationSeconds: seconds, MuteSnapshot: &mute.Snapshot,
			}, telegramActionMenuTTL)
			return TelegramInlineButton{Text: label, CallbackData: "a:" + tok}
		}
		if mute.Active {
			buttons = append(buttons, []TelegramInlineButton{makeButton("🔊 解除静默", tgActMuteClear, 0)})
		}
		b.WriteString("\n从现在起暂停所有渠道推送，仍记录告警。")
		buttons = append(buttons,
			[]TelegramInlineButton{makeButton("30 分钟", tgActMuteSet, 1800), makeButton("1 小时", tgActMuteSet, 3600)},
			[]TelegramInlineButton{makeButton("4 小时", tgActMuteSet, 14400), makeButton("24 小时", tgActMuteSet, 86400)},
		)
	} else {
		b.WriteString("\n当前会话只读。")
	}
	buttons = append(buttons, []TelegramInlineButton{{Text: "🔔 告警记录", CallbackData: "n:al:1"}, {Text: "📊 返回总览", CallbackData: "n:st"}})
	return telegramCard{Text: b.String(), Buttons: buttons}
}

func (s *TelegramBotService) renderMCPCard(ctx context.Context, botID string, access telegramEffectiveAccess, page int) telegramCard {
	ctrl := s.getMCPController()
	if ctrl == nil {
		return telegramProblem("MCP 暂不可用。")
	}
	snap, err := ctrl.Snapshot(ctx, access.Actor)
	if err != nil {
		return telegramProblem("MCP 暂不可用或权限不足。")
	}
	// Keep revocable credentials reachable even when older grants dominate the list.
	clients := append([]TelegramMCPClientSummary(nil), snap.Clients...)
	sort.SliceStable(clients, func(i, j int) bool { return clients[i].Status == "active" && clients[j].Status != "active" })
	page, pages, start, end := telegramPage(page, len(clients))
	labels := map[string]int{}
	for _, client := range clients {
		labels[telegramLabel(client.Name, 34)]++
	}
	status := "已停用"
	if snap.Enabled {
		status = "已启用"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s · %s", telegramListHeading("🤖 MCP 客户端", len(snap.Clients), page, pages), status)
	var buttons [][]TelegramInlineButton
	if len(snap.Clients) == 0 {
		b.WriteString("\n\n暂无 MCP 客户端。")
	}
	for _, client := range clients[start:end] {
		name, buttonName := telegramText(client.Name, 64), telegramLabel(client.Name, 34)
		if labels[buttonName] > 1 {
			// The confirmation still shows the full ID. Distinguish identical
			// button labels without showing IDs for unambiguous clients.
			suffix := []rune(client.ID)
			suffix = suffix[max(0, len(suffix)-6):]
			name += " · " + telegramText(string(suffix), 6)
			buttonName += " · " + telegramLabel(string(suffix), 6)
		}
		label := "未知"
		switch client.Status {
		case "active":
			label = "🟢 有效"
			if len(client.Actions) == 0 {
				label = "⚪ 无可用权限"
			}
		case "revoked":
			label = "⚪ 已撤销"
		case "expired":
			label = "⚪ 已过期"
		}
		fmt.Fprintf(&b, "\n\n<b>%s</b> · %s", name, label)
		if client.Status == "active" {
			if client.LastUsedAt != "" {
				b.WriteString(" · 最近 " + s.displayClock.timestamp(client.LastUsedAt))
			} else {
				b.WriteString(" · 未使用")
			}
			if len(client.Actions) > 0 {
				b.WriteString("\n" + telegramClientActions(client.Actions))
			}
		}
		if access.CanRevokeMCP && client.Status == "active" {
			id := s.issueActionToken(telegramCallbackToken{BotID: botID, ChatID: access.Binding.ChatID, Kind: tgActMCPRevoke, TargetID: client.ID, TargetLabel: client.Name, DetailLink: "n:mc:" + strconv.Itoa(page)}, telegramActionMenuTTL)
			buttons = append(buttons, []TelegramInlineButton{{Text: "🚫 紧急撤销 " + buttonName, CallbackData: "a:" + id}})
		}
	}
	pager := telegramPager(page, pages, func(p int) string { return fmt.Sprintf("n:mc:%d", p) })
	if pages > 1 {
		buttons = append(buttons, pager)
		pager = nil
	}
	buttons = append(buttons, append(pager, TelegramInlineButton{Text: "📋 MCP 审计", CallbackData: "n:ma:1"}, TelegramInlineButton{Text: "📊 返回总览", CallbackData: "n:st"}))
	return telegramCard{Text: b.String(), Buttons: buttons}
}

func (s *TelegramBotService) renderMCPAuditCard(ctx context.Context, access telegramEffectiveAccess, page int) telegramCard {
	ctrl := s.getMCPController()
	if ctrl == nil {
		return telegramProblem("MCP 暂不可用。")
	}
	entries, err := ctrl.QueryAudit(ctx, access.Actor, 25)
	if err != nil {
		return telegramProblem("未能读取 MCP 审计记录或权限不足。")
	}
	page, pages, start, end := telegramPage(page, len(entries))
	var b strings.Builder
	b.WriteString(telegramListHeading("📋 近期 MCP 审计", len(entries), page, pages))
	if len(entries) == 0 {
		b.WriteString("\n\n暂无 MCP 审计记录。")
	}
	for _, item := range entries[start:end] {
		name := item.ClientName
		if name == "" {
			name = "系统"
			if item.ClientID != "" {
				name = "未命名客户端"
			}
		}
		state := map[string]string{"allowed": "🟢 放行", "denied": "🔴 拒绝", "error": "🔴 出错", "failed": "🔴 失败"}[item.Decision]
		if state == "" {
			state = telegramText(nonEmptyOrDash(item.Decision), 24)
		}
		if reason := map[string]string{"conflict": "配置冲突", "invalid_arguments": "参数有误", "unavailable": "服务不可用", "result_unknown": "结果待核实", "rate_limited": "达到限流", "permission_denied": "权限不足", "failed": "执行失败", "delivery_failed": "投递失败"}[item.Reason]; reason != "" {
			state = "🔴 " + reason
		}
		fmt.Fprintf(&b, "\n\n<b>%s</b> · %s", telegramText(nonEmptyOrDash(name), 48), telegramText(telegramOperation(item.Tool), 48))
		if item.ServiceID > 0 {
			fmt.Fprintf(&b, " #%d", item.ServiceID)
		}
		fmt.Fprintf(&b, "\n%s · %s", state, s.displayClock.timestamp(item.CreatedAt))
	}
	buttons := telegramListButtons("ma", page, pages)
	buttons[len(buttons)-1] = append(buttons[len(buttons)-1], TelegramInlineButton{Text: "🤖 返回 MCP", CallbackData: "n:mc:1"})
	return telegramCard{Text: b.String(), Buttons: buttons}
}

// --- Visibility & Formatting Helpers ---

// A visible service can reference a relay outside the chat's scope. Authorize
// each ID before using its snapshot name, and fetch missing names once per card.
func (s *TelegramBotService) telegramNodeResolver(ctx context.Context, access telegramEffectiveAccess, nodes []ServiceNodeState) func(string) string {
	names := make(map[string]string, len(nodes))
	for _, node := range nodes {
		if name := strings.TrimSpace(node.Name); name != "" && !strings.EqualFold(name, node.AgentID) {
			names[node.AgentID] = name
		}
	}
	loaded := false
	return func(id string) string {
		if id == "" {
			return "未命名节点"
		}
		if !s.canAccessResource(ctx, access, "agent", id) {
			return "受限节点"
		}
		if names[id] == "" && !loaded && s.agents != nil {
			loaded = true
			if agents, err := s.agents.List(ctx); err == nil {
				for _, ag := range agents {
					if names[ag.ID] == "" {
						names[ag.ID] = ag.Name
					}
				}
			}
		}
		return NodeDisplayName(id, names[id])
	}
}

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
	// A deleted resource can lose its group binding. Resolve the current
	// inventory once, and fail closed if its ownership cannot be verified.
	nodes := sync.OnceValue(func() map[string]bool {
		visible := map[string]bool{}
		if s.agents != nil {
			if agents, err := s.visibleAgents(ctx, access); err == nil {
				for _, agent := range agents {
					visible[agent.ID] = true
				}
			}
		}
		return visible
	})
	certificates := sync.OnceValue(func() map[string]bool {
		visible := map[string]bool{}
		if s.certificates != nil {
			if certs, err := s.visibleCertificates(ctx, access); err == nil {
				for _, cert := range certs {
					visible[strconv.Itoa(cert.ID)] = true
				}
			}
		}
		return visible
	})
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
		case nodeAlert(item.EventType):
			if item.TargetID == "" || !nodes()[item.TargetID] {
				continue
			}
		case strings.HasPrefix(item.EventType, "cert."):
			if !certificates()[item.TargetID] {
				continue
			}
			issuer, verified := item.CertificateIssuer()
			if !verified || (issuer != "" && !nodes()[issuer]) {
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
	if thread, ok := ctx.Value(telegramThreadKey{}).(int64); ok {
		payload["message_thread_id"] = thread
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
		u, err := url.Parse(strings.TrimSpace(view.Entry.FrontendURL))
		if err != nil || u.Hostname() == "" {
			return "Web"
		}
		return u.Scheme + "://" + u.Host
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
