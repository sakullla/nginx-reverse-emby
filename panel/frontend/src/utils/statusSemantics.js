// Shared status vocabulary: one meaning, one colour and one shape across pages.
//
//   danger  (square)   affects access now: offline, failed, blocked by quota, expired
//   warning (triangle) needs planning: degraded, needs upgrade, change not delivered
//   info    (ring)     in progress and expected to finish by itself
//   success (dot)      normal
//   neutral (dash)     disabled, finished history or unknown
//
// Lifecycle states of services plus generic health states. Every id here has a
// label in `ui.status.*`.
export const STATUS_TONES = Object.freeze({
  active: 'success',
  online: 'success',
  success: 'success',
  healthy: 'success',
  pending: 'info',
  syncing: 'info',
  issuing: 'info',
  running: 'info',
  switching: 'info',
  deleting: 'info',
  info: 'info',
  degraded: 'warning',
  blocked: 'warning',
  sync_failed: 'warning',
  needs_upgrade: 'warning',
  expiring: 'warning',
  warning: 'warning',
  failed: 'danger',
  offline: 'danger',
  expired: 'danger',
  traffic_blocked: 'danger',
  danger: 'danger',
  disabled: 'neutral',
  unknown: 'neutral',
  neutral: 'neutral',
})

export const TONE_SHAPES = Object.freeze({
  danger: 'square',
  warning: 'triangle',
  info: 'ring',
  success: 'dot',
  neutral: 'dash',
})

// getAgentStatus() reports a rejected configuration as `failed`. The node still
// serves its previous configuration, so it is not an outage like a failed service.
const NODE_STATUS_IDS = Object.freeze({
  failed: 'sync_failed',
  pending: 'syncing',
})

function own(map, key) {
  return typeof key === 'string' && Object.hasOwn(map, key) ? map[key] : undefined
}

export function isKnownStatus(status) {
  return own(STATUS_TONES, status) !== undefined
}

/** Tone of a service, certificate or generic status; unknown ids are neutral. */
export function statusTone(status) {
  return own(STATUS_TONES, status) || 'neutral'
}

/** Map a node status (getAgentStatus) to the shared id, e.g. for StatusPill. */
export function nodeStatusId(status) {
  const id = own(NODE_STATUS_IDS, status) || status
  return isKnownStatus(id) ? id : 'unknown'
}

export function nodeStatusTone(status) {
  return statusTone(nodeStatusId(status))
}

/** Shape drawn by StatusMark for a tone; unknown tones use the neutral dash. */
export function toneShape(tone) {
  return own(TONE_SHAPES, tone) || TONE_SHAPES.neutral
}
