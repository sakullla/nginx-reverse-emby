import { computed } from 'vue'
import { formatBytes } from '../../../utils/trafficStats.js'
import { useI18n } from '../../../i18n'
import { useResourceAccess } from '../../../context/resourceAccess.js'
import {
  formatShortDate,
  serviceAgentRoute,
  serviceAttentionSummary,
  serviceBackendLabels,
  serviceBackendSegments,
  serviceCanRetry,
  serviceCertificateNotice,
  serviceCertificateRoute,
  serviceCycleTraffic,
  serviceDisplayName,
  serviceHeadline,
  serviceNeedsUpgradeNodes,
  serviceNodesRouteText,
  servicePathBadge,
  serviceWaitingNotice
} from './servicePresenter.js'
import { routeHasRelay, serviceRouteHops } from '../detail/serviceRoute.js'

const INTERACTIVE = 'a, button, input, select, textarea, label, summary, [role="button"], [role="menuitem"], [role="menu"], [role="switch"], .base-switch, .svc-row__actions, .svc-card__head-actions'

function isInteractiveTarget(event) {
  if (typeof event.composedPath === 'function') {
    for (const node of event.composedPath()) {
      if (node === event.currentTarget) break
      if (node instanceof Element && node.matches(INTERACTIVE)) return true
    }
  }
  return event.target instanceof Element && (
    !event.target.isConnected || Boolean(event.target.closest(INTERACTIVE))
  )
}

export const serviceListItemProps = {
  service: { type: Object, required: true },
  entryAgents: { type: Array, default: () => [] },
  singleNode: { type: Boolean, default: false },
  trafficStatsEnabled: { type: Boolean, default: true },
  trafficPeak: { type: Number, default: null },
  selectable: { type: Boolean, default: false },
  selected: { type: Boolean, default: false },
  toggling: { type: Boolean, default: false },
  retrying: { type: Boolean, default: false }
}

export const serviceListItemEvents = [
  'open',
  'inspect',
  'toggle-select',
  'toggle-enabled',
  'edit',
  'clone',
  'diagnose',
  'retry',
  'delete',
  'select-tag',
  'select-node',
  'select-via',
  'open-traffic'
]

/** Page that settles a notice of the service; null when the action runs in place. */
export function serviceNoticeRoute(service, action) {
  if (action?.key === 'upgrade') {
    const targetId = serviceNeedsUpgradeNodes(service)[0]?.agent_id || service.entry_agent_id
    return targetId ? serviceAgentRoute(service, targetId) : '/agents'
  }
  if (action?.key === 'issuance') {
    const cert = service.checks?.find(check => check?.kind === 'certificate_issuance' && check.status === 'failed' && !check.stale)
    return cert?.certificate_id ? serviceCertificateRoute({ ...service, certificate: cert }) : null
  }
  if (action?.key === 'certificate') return serviceCertificateRoute(service)
  if (action?.key !== 'detail') return null
  return { name: 'service-detail', params: { id: String(service.id) }, ...(action.tab ? { query: { tab: action.tab } } : {}) }
}

export function serviceToggleItem(service, t, busy = false) {
  const enabled = service?.enabled === true
  return {
    id: 'toggle-enabled',
    label: t(enabled ? 'serviceCenter.actionPreview.actions.disable' : 'serviceCenter.actionPreview.actions.enable'),
    iconClass: enabled ? 'i-ph-pause-circle' : 'i-ph-play-circle',
    danger: enabled, separatorBefore: true, disabled: busy
  }
}

export function useServiceListItem(props, emit) {
  const { t, locale } = useI18n()
  const { canWrite } = useResourceAccess()
  const headline = computed(() => serviceHeadline(props.service, t, locale.value))
  const detailRoute = computed(() => ({ name: 'service-detail', params: { id: String(props.service.id) } }))
  const displayName = computed(() => serviceDisplayName(props.service, t))
  const pathBadge = computed(() => servicePathBadge(props.service, t))
  const backendLabels = computed(() => serviceBackendLabels(props.service, t))
  const backendSegments = computed(() => serviceBackendSegments(props.service, t))
  const backendsSummary = computed(() => backendSegments.value.map((segment) => segment.text).join(' · '))
  const canRetry = computed(() => serviceCanRetry(props.service))
  const attention = computed(() => serviceAttentionSummary(props.service, t))
  const traffic = computed(() => serviceCycleTraffic(props.service))

  // Current route only, with the state of each hop.
  const routeHops = computed(() => serviceRouteHops(props.service, t))
  const backendHop = computed(() => routeHops.value.at(-1))
  const waiting = computed(() => serviceWaitingNotice(props.service, t))

  // Single-node direct services hide the redundant node name and 直连 badge.
  const showRouteInfo = computed(() => !(props.singleNode && !routeHasRelay(props.service)))

  const nodesText = computed(() => serviceNodesRouteText(props.service, props.entryAgents))

  const backendTitle = computed(() => {
    const labels = backendLabels.value
    const summary = labels.length > 1
      ? (backendsSummary.value.includes(labels[0]) ? labels.join(', ') : `${backendsSummary.value} (${labels.join(', ')})`)
      : backendsSummary.value
    const lines = [`${t('serviceCenter.fields.backends')}: ${summary}`]
    if (showRouteInfo.value) lines.push(`${t('serviceCenter.fields.entryNode')}: ${nodesText.value} · ${pathBadge.value.label}`)
    return lines.join('\n')
  })

  const trafficTitle = computed(() => {
    const range = [formatShortDate(traffic.value?.cycleStart), formatShortDate(traffic.value?.cycleEnd)].filter(Boolean).join(' – ')
    const period = [t('serviceCenter.fields.cycleTraffic'), range].filter(Boolean).join(' · ')
    return props.trafficPeak
      ? [period, t('serviceCenter.traffic.comparePage', { peak: formatBytes(props.trafficPeak) })].join('\n')
      : period
  })

  // Problems shown under the route, each with the step that fixes it, or the
  // node a change is waiting for. `to` is a link; without it the action is
  // emitted (retry, diagnose).
  const notices = computed(() => props.service.status === 'disabled' ? [] : [
    attention.value
      ? { id: 'attention', ...attention.value, reason: waiting.value?.reason || attention.value.reason }
      : waiting.value && { id: 'waiting', ...waiting.value },
    { id: 'cert', ...serviceCertificateNotice(props.service, t) }
  ].filter((notice) => notice?.reason && notice.reason !== headline.value.label).map((notice) => {
    const to = serviceNoticeRoute(props.service, notice.action)
    return canWrite.value || to ? { ...notice, to } : { ...notice, action: null }
  }))

  const menuItems = computed(() => {
    if (!canWrite.value) return [{ id: 'inspect', label: t('serviceCenter.actions.quickInspect') }]
    const deleting = props.service?.status === 'deleting'
    const items = [
      { id: 'inspect', label: t('serviceCenter.actions.quickInspect') },
      { id: 'edit', label: t('serviceCenter.actions.edit'), disabled: deleting },
      { id: 'clone', label: t('serviceCenter.actions.clone'), disabled: deleting },
      { id: 'diagnose', label: t('serviceCenter.actions.diagnose'), disabled: deleting }
    ]
    if (canRetry.value) {
      items.push({ id: 'retry', label: props.retrying ? t('serviceCenter.list.retrying') : t('serviceCenter.actions.retry'), disabled: props.retrying })
    }
    if (!deleting) {
      items.push(serviceToggleItem(props.service, t, props.toggling))
      items.push({ id: 'delete', label: t('serviceCenter.actions.delete'), danger: true })
    }
    return items
  })

  // Native checkbox change events omit the mouse/keyboard modifiers.
  let extendRange = false
  function rememberSelectionModifier(event) {
    extendRange = event.shiftKey
  }
  function toggleCheckbox() {
    emit('toggle-select', props.service.id, extendRange)
    extendRange = false
  }

  // Shift + click on a row normally extends the browser text selection
  // before click fires. Suppress only that gesture on non-interactive space.
  function onRangeMouseDown(event) {
    if (props.selectable && event.button === 0 && !event.metaKey && !event.ctrlKey && !event.altKey && !isInteractiveTarget(event)) {
      event.preventDefault()
    }
  }

  function onItemClick(event) {
    if (event.defaultPrevented) return
    if (event.button && event.button !== 0) return
    if (event.metaKey || event.ctrlKey || (event.shiftKey && !props.selectable) || event.altKey) return
    if (isInteractiveTarget(event)) return
    const selection = window.getSelection?.()
    if (selection && !selection.isCollapsed && (
      event.currentTarget?.contains?.(selection.anchorNode) ||
      event.currentTarget?.contains?.(selection.focusNode)
    )) return
    if (props.selectable) emit('toggle-select', props.service.id, event.shiftKey)
    else emit('open', props.service)
  }

  function handleMenuSelect(item) {
    const id = typeof item === 'string' ? item : item?.id
    if (!canWrite.value && id !== 'inspect') return
    if (id === 'toggle-enabled') emit(id, props.service, !props.service.enabled)
    else if (id) emit(id, props.service)
  }

  return {
    t, detailRoute, displayName, headline, pathBadge, backendSegments, backendsSummary, backendTitle, notices, traffic,
    showRouteInfo, routeHops, backendHop, trafficTitle, menuItems, handleMenuSelect,
    onItemClick, onRangeMouseDown, rememberSelectionModifier, toggleCheckbox
  }
}
