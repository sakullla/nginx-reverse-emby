export const MODERN_VERSION = '2026-07-28'
export const LEGACY_VERSIONS = Object.freeze(['2025-11-25', '2025-06-18', '2025-03-26', '2024-11-05'])

export const SERVICE_ACTIONS = Object.freeze([
  'read',
  'logs',
  'diagnose',
  'preview',
  'create',
  'update',
  'enable',
  'disable',
  'retry',
  'cutover',
  'restore'
])

// Global operations require explicit opt-in. Never include these in a service-only grant.
export const OPS_ACTIONS = Object.freeze([
  'node_retry',
  'certificate_create',
  'certificate_update',
  'certificate_renew',
  'alert_send',
  'telegram_sync',
  'alert_mute'
])

// Deletion is a separate opt-in outside both service presets and select-all.
export const ACTION_KEYS = Object.freeze([...SERVICE_ACTIONS, 'delete', ...OPS_ACTIONS])

export const TOOL_NAMES = Object.freeze([
  'ops_overview', 'services', 'infrastructure', 'notifications',
  'diagnose', 'preview', 'apply', 'operation_get'
])
