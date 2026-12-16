export default {
  routes: {
    notifications: '通知中心'
  },
  nav: {
    notifications: '通知中心'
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
      inspectDeliveryHint: '点击查看完整详情'
    }
  }
}
