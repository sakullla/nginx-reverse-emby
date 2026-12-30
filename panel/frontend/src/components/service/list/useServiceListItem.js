import { computed } from 'vue'
import { formatBytes } from '../../../utils/trafficStats.js'
import { useI18n } from '../../../i18n'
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
  serviceNeedsUpgradeNodes,
  serviceNodesRouteText,
  servicePathBadge
} from './servicePresenter.js'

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
  // Services entering here directly do not repeat the node name in the list.
  defaultAgentId: { type: String, default: '' },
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

export function useServiceListItem(props, emit) {
  const { t } = useI18n()
  const detailRoute = computed(() => ({ name: 'service-detail', params: { id: String(props.service.id) } }))
  const displayName = computed(() => serviceDisplayName(props.service, t))
  const pathBadge = computed(() => servicePathBadge(props.service, t))
  const backendLabels = computed(() => serviceBackendLabels(props.service, t))
  const backendSegments = computed(() => serviceBackendSegments(props.service, t))
  const backendsSummary = computed(() => backendSegments.value.map((segment) => segment.text).join(' · '))
  const canRetry = computed(() => serviceCanRetry(props.service))
  const attention = computed(() => serviceAttentionSummary(props.service, t))
  const traffic = computed(() => serviceCycleTraffic(props.service))

  const isSimpleDirect = computed(() => {
    const sameNode = !props.service?.service_agent_id || props.service.service_agent_id === props.service?.entry_agent_id
    return sameNode && !pathBadge.value.relay
  })

  // Single-node direct services hide the redundant node name and 直连 badge.
  const showRouteInfo = computed(() => !(props.singleNode && isSimpleDirect.value))
  // Worth a line of its own: another entry node, a second node or a Relay.
  const routeNotable = computed(() => showRouteInfo.value && (
    !isSimpleDirect.value || !props.defaultAgentId || props.service?.entry_agent_id !== props.defaultAgentId
  ))

  const nodesText = computed(() => serviceNodesRouteText(props.service, props.entryAgents))

  const upgradeNodeLink = computed(() => {
    const nodes = serviceNeedsUpgradeNodes(props.service)
    const targetId = nodes[0]?.agent_id || props.service?.entry_agent_id
    return targetId ? serviceAgentRoute(props.service, targetId) : '/agents'
  })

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

  const attentionRoute = computed(() => {
    const tab = attention.value?.action?.tab
    return tab ? { ...detailRoute.value, query: { tab } } : detailRoute.value
  })

  // Problems shown under the name, each with the step that fixes it. `to` is a
  // link; without it the action is emitted (retry, diagnose).
  const notices = computed(() => [
    attention.value && { id: 'attention', ...attention.value },
    { id: 'cert', ...serviceCertificateNotice(props.service, t) }
  ].filter((notice) => notice?.reason).map((notice) => ({ ...notice, to: noticeRoute(notice.action?.key) })))

  function noticeRoute(key) {
    if (key === 'upgrade') return upgradeNodeLink.value
    if (key === 'detail') return attentionRoute.value
    if (key === 'certificate') return serviceCertificateRoute(props.service)
    return null
  }

  const menuItems = computed(() => {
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
    items.push({ id: 'delete', label: t('serviceCenter.actions.delete'), danger: true, separatorBefore: true })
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
    if (id) emit(id, props.service)
  }

  return {
    t, detailRoute, displayName, pathBadge, backendSegments, backendsSummary, backendTitle, notices, traffic,
    showRouteInfo, routeNotable, trafficTitle, menuItems, handleMenuSelect,
    onItemClick, onRangeMouseDown, rememberSelectionModifier, toggleCheckbox
  }
}
