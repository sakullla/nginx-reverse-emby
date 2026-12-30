import { computed } from 'vue'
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
  serviceNodeName,
  serviceNodesRouteText,
  servicePathBadge
} from './servicePresenter.js'

export const serviceListItemProps = {
  service: { type: Object, required: true },
  entryAgents: { type: Array, default: () => [] },
  singleNode: { type: Boolean, default: false },
  // Services entering here directly do not repeat the node name in the list.
  defaultAgentId: { type: String, default: '' },
  trafficStatsEnabled: { type: Boolean, default: true },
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

  const entryAgentLabel = computed(() => serviceNodeName(props.service, props.service?.entry_agent_id, props.entryAgents) || '—')
  const nodesText = computed(() => serviceNodesRouteText(props.service, props.entryAgents))
  const nodesTitle = computed(() => (
    props.service?.entry_agent_id
      ? `${nodesText.value} · ${t('serviceCenter.filters.filterByNode', { node: entryAgentLabel.value })}`
      : nodesText.value
  ))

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
    return range ? `${t('serviceCenter.fields.cycleTraffic')}: ${range}` : t('serviceCenter.fields.cycleTraffic')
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

  function handleMenuSelect(item) {
    const id = typeof item === 'string' ? item : item?.id
    if (id) emit(id, props.service)
  }

  return {
    t, detailRoute, displayName, pathBadge, backendSegments, backendsSummary, backendTitle, notices, traffic,
    showRouteInfo, routeNotable, nodesText, nodesTitle, trafficTitle, menuItems, handleMenuSelect
  }
}
