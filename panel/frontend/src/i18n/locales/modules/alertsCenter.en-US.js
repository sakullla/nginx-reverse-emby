export default {
  routes: {
    notifications: 'Notifications'
  },
  nav: {
    notifications: 'Notifications'
  },
  quickNav: {
    notificationsDesc: 'Manage proactive alert channels and delivery history',
    logsDesc: 'Inspect proxy access, node runtime, and audit logs'
  },
  settings: {
    alerts: {
      pageTitle: 'Notification Center',
      statSent: 'Recent Sent',
      statFailed: 'Recent Failed',
      addChannelBtn: 'Add Channel',
      toggleEnableAria: 'Enable channel {name}',
      toggleDisableAria: 'Disable channel {name}',
      feedbackEnabled: 'Enabled notification channel "{name}"',
      feedbackDisabled: 'Disabled notification channel "{name}"',
      feedbackToggleFailed: 'Failed to toggle channel state',
      typeLockedHint: 'Channel type cannot be changed while editing; leave secret fields blank to keep credentials stored in Secret Vault.',
      cooldownPresetsLabel: 'Cooldown Presets',
      cooldownNone: 'No cooldown',
      cooldown1m: '1 min',
      cooldown5m: '5 min',
      cooldown15m: '15 min',
      cooldown1h: '1 hour',
      cooldownCustom: 'Custom',
      receiveAllEvents: 'Receive all alert events',
      receiveAllEventsDesc: 'Automatically subscribe to all node, traffic, and certificate anomaly events',
      selectGroupAll: 'Toggle group',
      eventGroups: {
        node: 'Node Health',
        traffic: 'Traffic Quotas',
        certPki: 'Certificates & PKI'
      },
      filterChannelAria: 'Filter by channel',
      filterEventAria: 'Filter by event',
      allChannels: 'All channels',
      allEventsFilter: 'All events',
      clearHistoryBtn: 'Clear History',
      clearingHistory: 'Clearing…',
      clearHistoryTitle: 'Clear Delivery History',
      clearHistoryMessage: 'Permanently delete all alert delivery history records (configured notification channels are not affected). This action cannot be undone.',
      clearHistoryConfirm: 'Confirm Clear',
      clearHistorySuccess: 'Cleared {deleted} delivery history record(s)',
      clearHistoryFailed: 'Failed to clear delivery history',
      detailDrawerTitle: 'Delivery Details',
      detailEvent: 'Alert Event',
      detailChannel: 'Channel',
      detailStatus: 'Delivery Status',
      detailAttempts: 'Attempts',
      detailTime: 'Triggered At',
      detailTitle: 'Notification Title',
      detailSummary: 'Summary',
      detailError: 'Error Diagnostics (Redacted)',
      copyError: 'Copy Error',
      copyDetail: 'Copy Details',
      copied: 'Copied',
      copyFailed: 'Copy failed',
      inspectDeliveryHint: 'Click to inspect details',
      cooldownNoCooldown: 'No cooldown',
      cooldownMinutes: 'Cooldown {minutes} min',
      cooldownHours: 'Cooldown {hours} hr',
      channelSectionBasic: 'Basic Settings',
      channelSectionConfig: 'Channel Configuration',
      channelSectionEvents: 'Event Subscriptions',
      customHeadersPreserved: '{count} custom header(s) preserved',
      filteredEmptyDeliveries: 'No delivery records match the current filters',
      resetFilters: 'Reset Filters',
      typeDescriptions: {
        webhook: 'Send JSON alerts to any HTTP endpoint with optional HMAC signing and Bearer auth',
        telegram: 'Push real-time ops alerts to a Telegram chat or group via Bot API',
        smtp: 'Deliver email alerts through your SMTP server with TLS / STARTTLS',
        bark: 'Send instant iOS push notifications via Bark server'
      },
      eventDescriptions: {
        'node.offline': 'Triggered when a node heartbeat times out',
        'node.recovered': 'Triggered when an offline node reconnects',
        'traffic.quota_warning': 'Triggered when traffic usage reaches warning threshold',
        'traffic.quota_blocked': 'Triggered when traffic exceeds quota and is blocked',
        'traffic.quota_recovered': 'Triggered when traffic quota block is lifted',
        'cert.expiring': 'Triggered when a managed certificate is nearing expiry',
        'cert.renewal_failed': 'Triggered when automatic certificate issuance or renewal fails',
        'pki.alert': 'Triggered on internal CA or node identity certificate anomalies'
      }
    }
  }
}
