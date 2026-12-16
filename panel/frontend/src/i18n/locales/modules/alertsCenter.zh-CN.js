export default {
  routes: {
    notifications: '通知中心'
  },
  nav: {
    notifications: '通知中心'
  },
  quickNav: {
    notificationsDesc: '管理主动告警渠道与投递历史',
    logsDesc: '查看代理访问、节点运行与操作审计日志'
  },
  settings: {
    alerts: {
      pageTitle: '通知中心',
      statSent: '近期成功',
      statFailed: '近期失败',
      addChannelBtn: '添加通知渠道',
      toggleEnableAria: '启用渠道 {name}',
      toggleDisableAria: '停用渠道 {name}',
      feedbackEnabled: '已启用通知渠道「{name}」',
      feedbackDisabled: '已停用通知渠道「{name}」',
      feedbackToggleFailed: '切换渠道状态失败',
      typeLockedHint: '编辑模式不可更改渠道类型；密钥留空将保留已存储在 Secret Vault 中的凭据。',
      cooldownPresetsLabel: '冷却预设',
      cooldownNone: '不冷却',
      cooldown1m: '1 分钟',
      cooldown5m: '5 分钟',
      cooldown15m: '15 分钟',
      cooldown1h: '1 小时',
      cooldownCustom: '自定义',
      receiveAllEvents: '接收全部告警事件',
      receiveAllEventsDesc: '开启后自动订阅所有节点、流量与证书异常事件',
      selectGroupAll: '全选本组',
      eventGroups: {
        node: '节点状态',
        traffic: '流量配额',
        certPki: '证书与 PKI'
      },
      filterChannelAria: '按渠道筛选',
      filterEventAria: '按事件筛选',
      allChannels: '全部渠道',
      allEventsFilter: '全部事件',
      clearHistoryBtn: '清空历史',
      clearingHistory: '清空中…',
      clearHistoryTitle: '确认清空投递历史',
      clearHistoryMessage: '将永久删除所有告警投递历史记录（不影响已配置的通知渠道），此操作不可撤销。',
      clearHistoryConfirm: '确认清空',
      clearHistorySuccess: '已清空 {deleted} 条投递历史记录',
      clearHistoryFailed: '清空投递历史失败',
      detailDrawerTitle: '投递详情',
      detailEvent: '告警事件',
      detailChannel: '通知渠道',
      detailStatus: '投递状态',
      detailAttempts: '尝试次数',
      detailTime: '触发时间',
      detailTitle: '通知标题',
      detailSummary: '通知摘要',
      detailError: '错误诊断（已脱敏）',
      copyError: '复制错误',
      copyDetail: '复制详情',
      copied: '已复制',
      copyFailed: '复制失败',
      inspectDeliveryHint: '点击查看完整详情',
      cooldownNoCooldown: '无冷却',
      cooldownMinutes: '冷却 {minutes} 分钟',
      cooldownHours: '冷却 {hours} 小时',
      channelSectionBasic: '基础配置',
      channelSectionConfig: '渠道参数',
      channelSectionEvents: '告警事件订阅',
      customHeadersPreserved: '已保留 {count} 项自定义请求头',
      filteredEmptyDeliveries: '当前筛选条件下暂无投递记录',
      resetFilters: '重置筛选',
      typeDescriptions: {
        webhook: '向任意 HTTP 接口推送 JSON 告警，支持 HMAC 签名与 Bearer 鉴权',
        telegram: '通过 Telegram Bot 推送实时运维消息至个人或群组',
        smtp: '通过自建或企业邮箱服务器发送邮件告警通知',
        bark: '快速向 iOS 设备推送 Bark 强提醒通知'
      },
      eventDescriptions: {
        'node.offline': '节点心跳超时或失联时触发',
        'node.recovered': '离线节点重新恢复在线连接',
        'traffic.quota_warning': '流量使用达到预设预警阈值',
        'traffic.quota_blocked': '流量超额触发自动限流或阻断',
        'traffic.quota_recovered': '流量配额重置或解除阻断状态',
        'cert.expiring': '公网证书临近到期提醒',
        'cert.renewal_failed': 'ACME 证书自动签发或续签失败',
        'pki.alert': '内部 CA 或节点身份证书出现异常'
      }
    }
  }
}
