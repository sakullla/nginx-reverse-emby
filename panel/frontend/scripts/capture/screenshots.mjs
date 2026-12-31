// Check layout at every checkpoint. Keep images where a reviewer can learn
// something new from another width, theme or translation.
const allLayouts = new Set([
  'dashboard', 'services-list', 'services-composer-ready', 'services-composer-preflight',
  'service-detail-overview', 'service-detail-diagnostics', 'agents', 'agent-detail',
  'notifications', 'logs-access', 'certs', 'settings'
])

// Compare the two extremes for actions that need to work on both touch and desktop.
const desktopAndPhone = new Set([
  'setup', 'login', 'search', 'dashboard-flow', 'dashboard-empty',
  'agents-join', 'agents-offline', 'agent-detail-traffic',
  'services-empty', 'services-quick-inspect', 'services-filter-panel', 'services-saved-views',
  'services-bulk-disable-impact', 'services-bulk-disable-failed', 'services-confirm-save-modal',
  'services-composer-empty', 'services-composer-conflict', 'services-composer-multiple-targets',
  'services-composer-published', 'services-composer-port-tcp-udp', 'services-composer-relay-hops',
  'service-detail-failed', 'service-detail-activity', 'service-detail-settings', 'service-disable-confirm',
  'service-versions', 'service-restore', 'guide-website', 'guide-game',
  'logs-runtime', 'logs-audit', 'logs-access-detail', 'notifications-delivery-detail',
  'certs-create', 'pki', 'relays', 'egress', 'plugins', 'marketplace', 'plugin-detail',
  'mcp-settings', 'telegram-settings'
])

// A single example per language is enough for secondary states. Use the
// narrower viewport for longer English labels, including confirmation dialogs.
const details = new Set([
  'login-error', 'setup-done', 'help-drawer-troubleshooting', 'dashboard-healthy',
  'dashboard-traffic-ranking', 'agents-join-windows', 'agents-upgrade', 'agents-sync-failed',
  'agent-detail-ddns', 'agent-detail-related', 'agent-detail-system',
  'services-attention', 'services-filtered-empty', 'services-workbench-edit',
  'services-composer-local-error', 'services-composer-port-range-error', 'services-composer-udp-coverage',
  'services-discard-confirm', 'service-delete-modal', 'service-overview-menu',
  'service-overview-waiting-cert', 'service-overview-cutover-parallel-failed', 'service-monitoring',
  'service-protection-web', 'notifications-create', 'notifications-channel-failure',
  'notifications-mute-dialog', 'logs-runtime-related', 'logs-audit-detail',
  'certs-details', 'certs-delete', 'relays-create', 'relays-details', 'relays-delete',
  'pki-restore-confirm', 'pki-identity-inspect', 'egress-services', 'egress-edit',
  'marketplace-install-error', 'marketplace-permissions', 'plugin-deploy', 'plugin-instance-publish',
  'settings-导入预览v1', 'mcp-connect-wizard', 'mcp-managed-grant', 'telegram-bot-drawer',
  'scale-overview', 'scale-flow', 'scale-services', 'scale-agents', 'scale-relays',
  'scale-node-picker-search', 'scale-node-picker-select-all', 'scale-relay-hops-picker'
])

const phoneOnly = new Set(['mobile-more', 'settings-sections'])
const desktopOnly = new Set(['sidebar-advanced'])

export const screenshotNames = [...allLayouts, ...desktopAndPhone, ...details, ...phoneOnly, ...desktopOnly]

export function keepScreenshot(name, { width, mode, english, focused }) {
  // Selecting one step is a targeted investigation, including intermediate states.
  if (focused || allLayouts.has(name)) return true
  const desktop = width >= 1024 && mode === 'light'
  const phone = width < 600 && mode === 'dark'
  if (desktopAndPhone.has(name)) return desktop || phone
  if (phoneOnly.has(name)) return phone
  if (desktopOnly.has(name)) return desktop
  return details.has(name) && (english ? phone : desktop)
}
