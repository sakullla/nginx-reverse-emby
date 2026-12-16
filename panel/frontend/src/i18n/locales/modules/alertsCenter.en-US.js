export default {
  routes: {
    notifications: 'Notifications'
  },
  nav: {
    notifications: 'Notifications'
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
      inspectDeliveryHint: 'Click to inspect details'
    }
  }
}
