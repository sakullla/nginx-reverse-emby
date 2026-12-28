package service

import (
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/sanitize"
)

// Commands and alerts share the same formatting rules. Bound dynamic values
// before escaping so a long name cannot cut through a Telegram HTML entity.
var telegramCredentialRE = regexp.MustCompile(`(?i)nre_mcp_[a-z0-9_-]+|[0-9]{5,}:[a-z0-9_-]{20,}|bearer\s+\S+`)

func telegramLabel(raw string, limit int) string {
	text := strings.Join(strings.Fields(raw), " ")
	text = redactTelegramString(text, nil)
	text = telegramCredentialRE.ReplaceAllString(text, sanitize.Redacted)
	text = sanitize.Text(text, nil)
	if utf8.RuneCountInString(text) > limit {
		text = truncateRunes(text, limit-1) + "…"
	}
	return text
}

func telegramText(raw string, limit int) string {
	return html.EscapeString(telegramLabel(raw, limit))
}

// Telegram displays the panel time zone. Evaluate the offset at the event
// time so that daylight-saving changes do not shift historical deliveries.
type telegramClock struct{ zone *time.Location }

func newTelegramClock(name string) telegramClock {
	zone, err := time.LoadLocation(name)
	if err != nil {
		zone = time.UTC
	}
	return telegramClock{zone}
}

func (c telegramClock) local(t time.Time) time.Time {
	if c.zone == nil {
		return t.UTC()
	}
	return t.In(c.zone)
}

func (c telegramClock) stamp(t time.Time) string {
	t = c.local(t)
	_, offset := t.Zone()
	if offset == 0 {
		return t.Format("01-02 15:04 UTC")
	}
	return t.Format("01-02 15:04 -07:00")
}

func (c telegramClock) timestamp(value string) string {
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return "时间未知"
	}
	return c.stamp(parsed)
}

// Cards are assembled from independently balanced lines. Only drop whole
// lines when the escaped payload is unusually long.
func truncateTelegramHTML(text string) string {
	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) <= telegramMaxMessageRunes {
		return text
	}
	const suffix = "\n…"
	prefix := truncateRunes(text, telegramMaxMessageRunes-utf8.RuneCountInString(suffix))
	if cut := strings.LastIndexByte(prefix, '\n'); cut >= 0 {
		return prefix[:cut] + suffix
	}
	return "内容过长，请在面板查看详情。"
}

func telegramPage(page, total int) (current, pages, start, end int) {
	pages = max(1, (total+telegramPageSize-1)/telegramPageSize)
	current = min(max(page, 1), pages)
	start = (current - 1) * telegramPageSize
	end = min(total, start+telegramPageSize)
	return
}

func telegramPager(page, pages int, link func(int) string) []TelegramInlineButton {
	row := make([]TelegramInlineButton, 0, 3)
	if page > 1 {
		row = append(row, TelegramInlineButton{Text: "⬅️ 上一页", CallbackData: link(page - 1)})
	}
	row = append(row, TelegramInlineButton{Text: "🔄 刷新", CallbackData: link(page)})
	if page < pages {
		row = append(row, TelegramInlineButton{Text: "➡️ 下一页", CallbackData: link(page + 1)})
	}
	return row
}

func telegramListButtons(kind string, page, pages int) [][]TelegramInlineButton {
	pager := telegramPager(page, pages, func(p int) string { return "n:" + kind + ":" + strconv.Itoa(p) })
	home := TelegramInlineButton{Text: "📊 返回总览", CallbackData: "n:st"}
	if pages == 1 {
		return [][]TelegramInlineButton{{pager[0], home}}
	}
	return [][]TelegramInlineButton{pager, {home}}
}

func telegramListHeading(title string, total, page, pages int) string {
	heading := fmt.Sprintf("<b>%s</b> · %d", title, total)
	if pages > 1 {
		heading += fmt.Sprintf("    %d/%d 页", page, pages)
	}
	return heading
}

func telegramBack(text, label, link string) telegramCard {
	return telegramCard{Text: text, Buttons: [][]TelegramInlineButton{{{Text: label, CallbackData: link}}}}
}

func telegramProblem(text string) telegramCard {
	return telegramBack("⚠️ "+text, "📊 返回总览", "n:st")
}

func telegramServiceStatus(state string) string {
	switch state {
	case ServiceStatusActive, "healthy", "ready", "ok":
		return "正常"
	case ServiceStatusPending:
		return "等待中"
	case "issuing":
		return "签发中"
	case ServiceStatusAttention:
		return "需关注"
	case ServiceStatusDegraded:
		return "部分异常"
	case ServiceStatusFailed, "error", "unhealthy":
		return "失败"
	case ServiceStatusDisabled:
		return "停用"
	case ServiceStatusBlocked:
		return "受阻"
	case ServiceStatusDeleting:
		return "删除中"
	case ServiceStatusDeleted:
		return "已删除"
	case "stale":
		return "数据已过期"
	case "unknown", "":
		return "未知"
	default:
		return telegramText(state, 24)
	}
}

func telegramServiceState(view ServiceView) (string, string) {
	if view.Status == ServiceStatusActive && ServiceNeedsAttention(view) {
		return "🟡", "需关注"
	}
	return serviceStatusEmoji(view.Status), telegramServiceStatus(view.Status)
}

func telegramIssue(issue ServiceIssue, nodeName string) string {
	kind := map[string]string{
		ServiceCheckApply: "节点应用", ServiceCheckCertificate: "证书", ServiceCheckProbe: "后端探测", ServiceCheckPath: "转发路径", ServiceCheckCutover: "入口迁移", "backend_health": "后端健康",
	}[issue.Kind]
	if kind == "" {
		kind = telegramText(issue.Kind, 24)
	}
	if issue.Backend != nil {
		kind += fmt.Sprintf(" #%d", *issue.Backend+1)
	}
	text := kind + " · " + telegramServiceStatus(issue.State)
	if issue.AgentID != "" {
		text += " · " + telegramText(nodeName, 40)
	}
	return text
}

func telegramNodeVersion(ag AgentSummary) string {
	version := defaultString(ag.RuntimePackageVersion, strings.TrimSpace(ag.Version))
	if digest := agentPackageDigestHex(ag.RuntimePackageSHA256); digest != "" && !ag.IsLocal {
		if ag.PackageSyncStatus == "aligned" && ag.DesiredVersion != "" && !strings.HasPrefix(ag.DesiredVersion, "sha256:") &&
			strings.EqualFold(digest, strings.TrimSpace(ag.DesiredPackageSHA256)) {
			version = ag.DesiredVersion
		} else {
			return "包 <code>" + digest[:8] + "</code>"
		}
	}
	if version == "" {
		return "版本未上报"
	}
	if version[0] >= '0' && version[0] <= '9' {
		version = "v" + version
	}
	return telegramText(version, 32)
}

func telegramNodeState(ag AgentSummary) (rank int, label string) {
	switch AgentListStatus(ag) {
	case AgentListStatusOffline:
		return 0, "🔴 离线"
	case AgentListStatusFailed:
		return 1, "🔴 应用失败"
	case AgentListStatusPending:
		return 2, "🟡 待同步"
	}
	if ag.ConfigBlocked != "" {
		return 2, "🟡 需升级"
	}
	return 3, "🟢 在线"
}

type telegramCertState struct {
	rank   int
	label  string
	expiry time.Time
}

const (
	tgCertExpired = iota
	tgCertFailed
	tgCertExpiring
	tgCertUnknown
	tgCertReady
	tgCertDisabled
)

func telegramCertificateState(cert ManagedCertificate, now time.Time) telegramCertState {
	expiry, _ := time.Parse(time.RFC3339, cert.NotAfter)
	switch {
	case !cert.Enabled:
		return telegramCertState{tgCertDisabled, "⚪ 停用", expiry}
	case !expiry.IsZero() && !expiry.After(now):
		return telegramCertState{tgCertExpired, "🔴 已过期", expiry}
	case strings.EqualFold(cert.Status, "error") || strings.TrimSpace(cert.LastError) != "":
		return telegramCertState{tgCertFailed, "🔴 异常", expiry}
	case CertificateExpiresSoon(cert, now, now.Add(alertCertExpiryWindow)):
		return telegramCertState{tgCertExpiring, "🟡 临期", expiry}
	case expiry.IsZero():
		label := "待核查"
		if cert.Status == "issuing" || cert.Status == "pending" {
			label = telegramServiceStatus(cert.Status)
		}
		return telegramCertState{tgCertUnknown, "⚪ " + label, expiry}
	default:
		return telegramCertState{tgCertReady, "🟢 有效", expiry}
	}
}

func (state telegramCertState) remaining(now time.Time) string {
	if state.expiry.IsZero() {
		return "无到期时间"
	}
	remaining := state.expiry.Sub(now)
	date := state.expiry.In(now.Location()).Format("2006-01-02")
	switch {
	case remaining <= 0:
		return date
	case remaining < time.Hour:
		return fmt.Sprintf("剩余 %d 分钟", max(1, int(remaining.Minutes())))
	case remaining < 24*time.Hour:
		return fmt.Sprintf("剩余 %d 小时", int(remaining.Hours()))
	default:
		return fmt.Sprintf("%s · 剩余 %d 天", date, int(remaining.Hours()/24))
	}
}

// A service often takes its public address as its name. Avoid repeating
// the address in the list. Always retain it on the detail card.
func telegramServiceEntryHint(view ServiceView) string {
	entry := serviceEntryLabel(view)
	name := strings.TrimSpace(view.Name)
	if strings.EqualFold(name, entry) {
		return ""
	}
	scheme, host, ok := strings.Cut(entry, "://")
	if !ok {
		return entry
	}
	name = strings.TrimSuffix(name, "/")
	if prefix, rest, found := strings.Cut(name, "://"); found {
		if !strings.EqualFold(scheme, prefix) {
			return entry
		}
		name = rest
	}
	defaultPort := ""
	switch strings.ToLower(scheme) {
	case "http":
		defaultPort = ":80"
	case "https":
		defaultPort = ":443"
	}
	if strings.EqualFold(strings.TrimSuffix(name, defaultPort), strings.TrimSuffix(host, defaultPort)) {
		return ""
	}
	return entry
}

var telegramOperationNames = map[string]string{
	"issue": "签发客户端", "restrict": "收紧权限", "rotate": "轮换凭据", "revoke": "撤销客户端", "settings": "修改接入设置", "admin": "管理设置",
	"ops_overview": "运行巡检", "services_list": "查询服务", "service_get": "查看服务", "service_history": "服务历史", "service_logs": "服务日志",
	"nodes_list": "查询节点", "node_get": "查看节点", "certificates_list": "查询证书", "certificate_get": "查看证书",
	"alerts_list": "告警记录", "alert_channels_list": "通知渠道", "alert_mute_get": "静默状态", "telegram_bots_list": "查询机器人",
	"service_diagnose": "服务诊断", "diagnosis_get": "诊断结果", "telegram_bot_test": "检测机器人",
	"service_preview": "预览服务变更", "ops_preview": "预览运维操作", "operation_get": "查询回执",
	"service_create": "创建服务", "service_update": "修改服务", "service_enable": "启用服务", "service_disable": "停用服务", "service_retry": "重试下发", "service_delete": "删除服务",
	"service_migrate": "迁移入口", "cutover_complete": "完成切换", "cutover_cancel": "取消切换", "service_restore": "恢复配置",
	"node_retry": "重试节点同步", "certificate_create": "创建证书", "certificate_update": "修改证书签发方式", "certificate_renew": "续签证书", "alert_channel_test": "测试渠道", "alert_delivery_retry": "重发通知", "alert_mute_set": "全局静默", "alert_mute_clear": "解除静默", "telegram_bot_sync": "同步机器人",
}

func telegramOperation(tool string) string {
	if label := telegramOperationNames[tool]; label != "" {
		return label
	}
	return nonEmptyOrDash(tool)
}

func telegramClientActions(actions []string) string {
	labels := map[string]string{
		"read": "读取", "logs": "日志", "diagnose": "诊断", "preview": "预览",
		"create": "创建", "update": "修改", "enable": "启用", "disable": "停用",
		"retry": "重试", "cutover": "迁移", "restore": "恢复",
		"node_retry": "节点重试", "certificate_create": "创建证书", "certificate_update": "修改签发方式", "certificate_renew": "续签", "alert_send": "告警发送", "alert_mute": "静默", "telegram_sync": "命令同步",
	}
	// Collapse the full service preset only when every capability is present.
	remaining := map[string]bool{}
	for _, action := range actions {
		remaining[action] = true
	}
	preset := []string{"read", "logs", "diagnose", "preview", "create", "update", "enable", "disable", "retry", "cutover", "restore"}
	full := true
	for _, action := range preset {
		if !remaining[action] {
			full = false
			break
		}
	}
	result := make([]string, 0, len(actions))
	if full {
		result = append(result, "服务运维（含启停与迁移）")
		for _, action := range preset {
			delete(remaining, action)
		}
	}
	for _, action := range actions {
		if !remaining[action] {
			continue
		}
		name := labels[action]
		if name == "" {
			name = action
		}
		result = append(result, name)
	}
	if len(result) == 0 {
		return "无可用权限"
	}
	return telegramText(strings.Join(result, "、"), 150)
}
