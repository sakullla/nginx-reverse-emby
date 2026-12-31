<template>
  <div class="logs-page">
    <PageHeader :title="t(hasContext ? 'logs.relatedTitle' : 'logs.title')" compact inline-actions>
      <template #actions>
        <BaseButton
          v-if="changedScope"
          variant="ghost"
          size="sm"
          data-testid="logs-restore"
          @click="restoreInitial"
        >
          <span class="i-ph-arrow-counter-clockwise" aria-hidden="true"></span>
          {{ t('logs.restoreFilters') }}
        </BaseButton>
        <BaseButton
          v-if="canShowLatest"
          variant="secondary"
          size="sm"
          data-testid="logs-latest"
          @click="showLatest"
        >{{ t('logs.latest') }}</BaseButton>
      </template>
    </PageHeader>
    <ServiceReturnLink :agent-id="incident?.agentId" />
    <section v-if="!scopeError && (hasContext || fixedLabel)" class="logs-scope" data-testid="logs-scope">
      <div v-if="!resolvingAgent" class="logs-scope__target">
        <strong v-if="activeTab !== 'audit' && selectedNode">{{ selectedNode.name || selectedNode.id }}</strong>
        <span v-if="contextServiceName">{{ contextServiceName }}</span>
      </div>
      <div v-if="fixedLabel" class="logs-scope__time" role="status">
        <span class="i-ph-clock" aria-hidden="true"></span>
        <span data-testid="logs-window">{{ fixedLabel }}</span>
        <span>{{ t('logs.fixedWindow') }}</span>
      </div>
      <span v-else-if="latest" role="status">{{ t('logs.latestScope') }}</span>
      <span v-if="scopeNote && !resolvingAgent" class="logs-scope__note" data-testid="logs-scope-note">{{ scopeNote }}</span>
    </section>

    <BaseTabs
      :model-value="activeTab"
      :tabs="tabItems"
      :aria-label="t('logs.tabsAria')"
      page-navigation
      @update:model-value="selectTab"
    />
    <div
      :id="`tab-panel-${activeTab}`"
      role="tabpanel"
      :aria-label="tabItems.find(tab => tab.id === activeTab)?.label"
    >
      <div
        v-if="comparison"
        class="logs-comparison"
        role="region"
        :aria-label="t('logs.nearby')"
        data-testid="logs-comparison"
      >
        <span class="i-ph-clock-countdown" aria-hidden="true"></span>
        <strong>{{ t(activePanelRef()?.originalTime === false ? 'logs.nearbyChanged' : 'logs.nearbyOrigin', {
          tab: originTitle, time: comparison.timestamp
        }) }}</strong>
        <BaseButton variant="secondary" size="sm" data-testid="logs-comparison-back" @click="selectTab(comparison.origin)">
          <span class="i-ph-arrow-left" aria-hidden="true"></span>
          {{ t('logs.relatedBack', { tab: originTitle }) }}
        </BaseButton>
        <BaseButton
          variant="ghost"
          size="sm"
          class="logs-comparison__end"
          :aria-label="t('logs.endComparison')"
          :title="t('logs.endComparison')"
          data-testid="logs-comparison-end"
          @click="endComparison"
        >
          <span class="i-ph-x" aria-hidden="true"></span>
          <span>{{ t('logs.endComparison') }}</span>
        </BaseButton>
      </div>
      <ErrorState
        v-if="scopeError"
        data-testid="logs-target-error"
        :title="scopeError"
        :retry-label="t('common.retry')"
        @retry="handleRetryAgents"
      />
      <p v-else-if="resolvingAgent && (linkedTarget || manualNode) && !selectedAgentId" role="status">{{ t('logs.loadingLogs') }}</p>
      <div
        v-else-if="link.needsNode && !selectedAgentId && activeTab !== 'audit'"
        class="logs-node-choice"
        data-testid="logs-node-choice"
      >
        <NodePicker
          kind="logs_node"
          model-value=""
          data-testid="logs-incident-node"
          :aria-label="t('logs.agentLabel')"
          :placeholder="t('logs.pickNode')"
          :clearable="false"
          @update:model-value="handleAgentChange"
        />
        <span v-if="agentsError" role="alert">{{ agentsError }}</span>
      </div>
      <AccessLogsPanel
        v-else-if="activeTab === 'access'"
        :key="panelKey"
        :initial-time="initialTime"
        :saved-view="savedView"
        ref="accessPanelRef"
        :auto-refresh="autoRefreshState"
        @toggle-auto-refresh="toggleAutoRefresh"
        :agents="agents"
        :agents-error="agentsError"
        :resolving="resolvingAgent"
        :agent-id="selectedAgentId"
        :linked-agent-id="incident?.agentId"
        node-picker
        :services="services"
        :service-map="serviceMap"
        :initial-service-id="scopeServiceId"
        :manage-drawer="false"
        @update:agent-id="handleAgentChange"
        @retry-agents="handleRetryAgents"
        @inspect="handleInspect"
        @invalidate-sample="detailOpen = false"
        @poll-pause="handlePollPause"
      />

      <RuntimeLogsPanel
        v-else-if="activeTab === 'runtime'"
        :key="panelKey"
        :initial-time="initialTime"
        :saved-view="savedView"
        ref="runtimePanelRef"
        :auto-refresh="autoRefreshState"
        @toggle-auto-refresh="toggleAutoRefresh"
        :agents="agents"
        :agents-error="agentsError"
        :resolving="resolvingAgent"
        :agent-id="selectedAgentId"
        node-picker
        :manage-drawer="false"
        @update:agent-id="handleAgentChange"
        @retry-agents="handleRetryAgents"
        @inspect="handleInspect"
        @invalidate-sample="detailOpen = false"
        @poll-pause="handlePollPause"
      />

      <AuditLogsPanel
        v-else
        :key="panelKey"
        :initial-time="initialTime"
        :saved-view="savedView"
        ref="auditPanelRef"
        :auto-refresh="autoRefreshState"
        @toggle-auto-refresh="toggleAutoRefresh"
        :service-map="serviceMap"
        :initial-target="auditTarget"
        :incident="incident"
        :manage-drawer="false"
        @inspect="handleInspect"
        @invalidate-sample="detailOpen = false"
        @poll-pause="handlePollPause"
      />
    </div>

    <LogDetailDrawer
      v-model="detailOpen"
      :kind="detailKind"
      :entry="detailEntry"
      :keyword="activePanelRef()?.keyword"
      :index="detailIndex"
      :total="detailEntries.length"
      :service-label="detailServiceLabel"
      :agent-name="detailAgentName"
      :link-window="detailKind === 'audit' ? auditIncidentTime(detailEntry, incident, currentWindow) : currentWindow"
      :agent-id="detailKind === 'audit' ? auditIncidentNode(detailEntry, incident) : accessPanelRef?.serviceLinkNode"
      :related-tabs="relatedTabs"
      @related="showRelated"
      @prev="stepDetail(-1)"
      @next="stepDetail(1)"
    />
  </div>
</template>

<script setup>
import { computed, inject, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import PageHeader from '../components/base/PageHeader.vue'
import BaseButton from '../components/base/BaseButton.vue'
import NodePicker from '../components/pickers/NodePicker.vue'
import {
  auditIncidentNode, auditIncidentTime, auditResourceKinds, getEntryServiceId, isLegacyRuleAuditTarget, resolveAuditServiceId, shortLogTime
} from '../components/logs/logHelpers.js'
import { formatLogWindow, parseLogLink } from '../components/logs/logScope.js'
import BaseTabs from '../components/base/BaseTabs.vue'
import ErrorState from '../components/base/ErrorState.vue'
import ServiceReturnLink from '../components/common/ServiceReturnLink.vue'
import {
  AccessLogsPanel,
  AuditLogsPanel,
  LogDetailDrawer,
  RuntimeLogsPanel,
  buildServiceLookupMap,
  fetchLogNodes,
  resolvePreferredLogNode,
  safeApiFn
} from '../components/logs'
import * as panelApi from '../api'
import { useI18n } from '../i18n'

const { t, locale } = useI18n()
// Node lookups share the query cache with the NodePicker chips.
const queryClient = inject('VUE_QUERY_CLIENT', null)
const nodeLookup = { queryClient }
const route = useRoute()
const router = useRouter()

const VALID_TABS = new Set(['access', 'runtime', 'audit'])
const AUTO_REFRESH_INTERVAL_MS = 5000

function normalizeTab(raw) {
  const val = Array.isArray(raw) ? raw[0] : raw
  return VALID_TABS.has(val) ? val : 'access'
}

const activeTab = ref(normalizeTab(route.query?.tab))
const link = computed(() => parseLogLink(route.query))
const initialServiceId = computed(() => link.value.serviceId)
const routeAgentId = computed(() => link.value.agentId)
const linkedTarget = computed(() => Boolean(initialServiceId.value || routeAgentId.value || link.value.error))
const hasContext = computed(() => Boolean(linkedTarget.value || manualNode.value || link.value.window.since || comparison.value))

const tabItems = computed(() => [
  { id: 'access', testId: 'logs-tab-access', label: t('logs.tabAccess') },
  { id: 'runtime', testId: 'logs-tab-runtime', label: t('logs.tabRuntime') },
  { id: 'audit', testId: 'logs-tab-audit', label: t('logs.tabAudit') }
])

// Node and service lookups. Nodes are picked with NodePicker (server-side
// search); the page only resolves the selected node (name, status) through
// /agents/options?ids=. Service names come from one filtered /services page
// of the services passing through the selected node, not the full list.
const SERVICE_LOOKUP_PAGE_SIZE = 100
const selectedAgentId = ref('')
const selectedNode = ref(null)
const agents = computed(() => (selectedNode.value ? [selectedNode.value] : []))
const agentsError = ref('')
const nodeServices = ref([])
const deepLinkedService = ref(null)
const incident = ref(null)
const services = computed(() => {
  const list = [...nodeServices.value]
  const linked = deepLinkedService.value
  if (linked && !list.some((item) => String(item?.id) === String(linked.id))) list.push(linked)
  return list
})
const serviceMap = computed(() => buildServiceLookupMap(services.value))

// Panel refs for auto-refresh & retry coordination
const accessPanelRef = ref(null)
const runtimePanelRef = ref(null)
const auditPanelRef = ref(null)

// Auto-refresh polling state
const autoRefreshEnabled = ref(false)
const autoRefreshPaused = ref(false)
let autoRefreshTimer = null

const autoRefreshState = computed(() => {
  if (autoRefreshEnabled.value) return 'on'
  return autoRefreshPaused.value ? 'paused' : 'off'
})

// Shared detail drawer state
const detailOpen = ref(false)
const detailKind = ref('access')
const detailEntries = ref([])
const detailIndex = ref(-1)
const detailFallbackEntry = ref(null)
const detailFallbackServiceLabel = ref('')
const detailResolveServiceLabel = ref(null)
const detailAgentName = ref('')

const detailEntry = computed(() => (
  detailIndex.value >= 0 && detailEntries.value[detailIndex.value]
    ? detailEntries.value[detailIndex.value]
    : detailFallbackEntry.value
))

const detailServiceLabel = computed(() => {
  const item = detailEntry.value
  if (!item) return ''
  if (typeof detailResolveServiceLabel.value === 'function') {
    return detailResolveServiceLabel.value(item) || ''
  }
  return detailFallbackServiceLabel.value
})

function handleInspect({
  kind,
  entry,
  index = -1,
  entries = null,
  serviceLabel = '',
  agentName = '',
  resolveServiceLabel = null
}) {
  detailKind.value = kind
  if (Array.isArray(entries) && entries.length) {
    detailEntries.value = entries
    detailIndex.value = index >= 0 && index < entries.length ? index : Math.max(0, entries.indexOf(entry))
  } else {
    detailEntries.value = entry ? [entry] : []
    detailIndex.value = entry ? 0 : -1
  }
  detailFallbackEntry.value = entry
  detailFallbackServiceLabel.value = serviceLabel
  detailResolveServiceLabel.value = typeof resolveServiceLabel === 'function' ? resolveServiceLabel : null
  detailAgentName.value = agentName
  detailOpen.value = true
}

function stepDetail(delta) {
  const next = detailIndex.value + delta
  if (next >= 0 && next < detailEntries.value.length) {
    detailIndex.value = next
  }
}

watch(detailOpen, (open) => {
  if (!open) {
    detailIndex.value = -1
    detailEntries.value = []
    detailFallbackEntry.value = null
    detailFallbackServiceLabel.value = ''
    detailResolveServiceLabel.value = null
    detailAgentName.value = ''
  }
}, { flush: 'sync' })

function clearAutoRefreshTimer() {
  if (autoRefreshTimer !== null) {
    clearInterval(autoRefreshTimer)
    autoRefreshTimer = null
  }
}

function stopAutoRefresh({ paused = false } = {}) {
  clearAutoRefreshTimer()
  autoRefreshEnabled.value = false
  autoRefreshPaused.value = paused
}

function startAutoRefresh() {
  clearAutoRefreshTimer()
  autoRefreshEnabled.value = true
  autoRefreshPaused.value = false
  autoRefreshTimer = setInterval(() => {
    runAutoRefreshTick()
  }, AUTO_REFRESH_INTERVAL_MS)
}

function toggleAutoRefresh() {
  if (autoRefreshEnabled.value) {
    stopAutoRefresh({ paused: false })
  } else {
    startAutoRefresh()
    // Once the menu it was chosen from has closed.
    nextTick(runAutoRefreshTick)
  }
}

function activePanelRef() {
  if (activeTab.value === 'access') return accessPanelRef.value
  if (activeTab.value === 'runtime') return runtimePanelRef.value
  return auditPanelRef.value
}

function runAutoRefreshTick() {
  const panel = activePanelRef()
  if (!panel || panel.loading || panel.pollBlocked || detailOpen.value || document.hidden) return
  if (document.activeElement?.closest?.('.logs-panel input, .logs-row, [aria-expanded="true"]')) return
  const selection = window.getSelection?.()
  if (selection && !selection.isCollapsed) return
  panel.refresh({ fromPoll: true })
}

function handlePollPause() {
  if (autoRefreshEnabled.value) {
    stopAutoRefresh({ paused: true })
  }
}

// Inactive panels unmount, cancelling polls and pending requests. Keep only
// the controls needed to repeat their query when the user returns.
const savedViews = ref({})
const comparison = ref(null)
const manualNode = ref(false)
const latest = ref(false)
const viewRevision = ref(0)
const routeScope = computed(() => {
  // Vue Router uses null for a present key without a value. Distinguish
  // malformed links such as ?since from an absent time filter.
  const { agent_id, service_id, since, until, alert_at, alert_scope } = route.query || {}
  return JSON.stringify({ agent_id, service_id, since, until, alert_at, alert_scope })
})
const panelKey = computed(() => routeScope.value + '-' + viewRevision.value + (comparison.value ? '-related' : ''))
const savedView = computed(() => comparison.value ? null : savedViews.value[activeTab.value])
const initialTime = computed(() => comparison.value?.window || (latest.value ? {} : link.value.window))
const scopeServiceId = computed(() => comparison.value?.serviceId ??
  (manualNode.value && !link.value.needsNode ? '' : initialServiceId.value))
const auditTarget = computed(() => {
  if (comparison.value?.auditTarget) return comparison.value.auditTarget
  if (scopeServiceId.value) return { kind: 'service', id: scopeServiceId.value }
  const node = manualNode.value ? selectedAgentId.value : routeAgentId.value
  return node ? { kind: 'agent', id: node } : {}
})
const panelView = computed(() => activePanelRef()?.captureView?.())
const currentWindow = computed(() => panelView.value?.window || initialTime.value)
const fixedLabel = computed(() => formatLogWindow(currentWindow.value, locale.value))
const contextServiceName = computed(() => {
  const filter = panelView.value?.filter
  if (activeTab.value === 'audit') return ''
  const id = activeTab.value === 'access' ? filter?.serviceId ?? scopeServiceId.value : scopeServiceId.value
  return id ? serviceMap.value.get(id)?.name || t('logs.serviceUnknown', { id }) : ''
})
const scopeNote = computed(() => {
  if (link.value.needsNode && activeTab.value !== 'audit') {
    if (!selectedAgentId.value) return t('logs.chooseIncidentNode')
    if (activeTab.value === 'access') return t('logs.chosenIncidentNode')
  }
  if (activeTab.value === 'runtime') return t('logs.nodeScope')
  const filter = panelView.value?.filter
  if (activeTab.value === 'audit') {
    const id = filter?.targetId ?? auditTarget.value.id
    const kind = filter?.targetKind ?? auditTarget.value.kind
    if (!kind && !id) return t(comparison.value?.auditTarget ? 'logs.auditUntargetedScope' : 'logs.auditScope')
    if (!kind) return t('logs.auditIdScope', { id })
    const type = auditResourceKinds(t).find(option => option.value === kind)?.label || kind
    if (!id) return t('logs.auditKindScope', { type })
    if (kind === 'service') return t('logs.auditServiceScope', { id })
    if (kind === 'agent') return t('logs.auditNodeScope', { id })
    return t('logs.auditRuleScope', { type, id })
  }
  return contextServiceName.value ? '' : t('logs.accessNodeScope')
})
const changedScope = computed(() => {
  if (!hasContext.value || comparison.value || targetError.value) return false
  const view = panelView.value
  if (manualNode.value || latest.value) return true
  if (!view) return false
  const filter = view.filter
  const window = link.value.window
  return Boolean(view.window.since !== window.since || view.window.until !== window.until ||
    filter.q || filter.protocol || filter.level || filter.result || filter.statusClass ||
    (filter.timeRange && filter.timeRange !== 'custom') || view.source || view.slowOnly || view.responseOrder ||
    (activeTab.value === 'access' && filter.serviceId !== scopeServiceId.value) ||
    (activeTab.value === 'audit' && (filter.targetKind !== (auditTarget.value.kind || '') ||
      filter.targetId !== (auditTarget.value.id || ''))))
})
const canShowLatest = computed(() => hasContext.value && !scopeError.value && Boolean(fixedLabel.value) &&
  !comparison.value && Boolean(panelView.value))
const originTitle = computed(() => tabItems.value.find(tab => tab.id === comparison.value?.origin)?.label)
// Audit is panel-wide. Its selected record may be unrelated to the default
// log node, so only offer a cross-tab jump with a matching source.
const detailHasNode = computed(() => {
  const node = selectedAgentId.value
  if (!node || detailKind.value !== 'audit') return Boolean(node)
  const entry = detailEntry.value
  if (entry?.target_kind === 'agent') return entry.target_id === node
  const id = resolveAuditServiceId(entry)
  if (!id) return false
  if (isLegacyRuleAuditTarget(entry) && String(entry.target_id).includes(':')) {
    return entry.target_id === node + ':' + id
  }
  return auditIncidentNode(entry, incident.value) === node || serviceMap.value.get(id)?.raw?.entry_agent_id === node
})
const relatedTabs = computed(() => {
  const entry = detailEntry.value
  const untargeted = detailKind.value === 'audit' && !entry?.target_kind && !entry?.target_id
  return tabItems.value.filter(tab => tab.id === 'audit' || detailHasNode.value)
    .map(tab => tab.id === detailKind.value
      ? { ...tab, label: t(untargeted ? 'logs.nearbyAllAudit' : 'logs.sameTabContext') }
      : tab)
})

function switchPanel(next, context = null) {
  if (activeTab.value === next && !context && !comparison.value) return
  const current = activePanelRef()
  if (current && !comparison.value) {
    savedViews.value[activeTab.value] = current.captureView()
  }
  detailOpen.value = false
  if (context) viewRevision.value++
  comparison.value = context
  activeTab.value = next
}

function selectTab(tab, context = null) {
  const next = normalizeTab(tab)
  switchPanel(next, context)
  if (!link.value.error) router?.replace?.({ query: { ...link.value.query, tab: next } }).catch?.(() => {})
}

async function focusTab() {
  await nextTick()
  document.querySelector('.logs-page [role="tab"][aria-selected="true"]')?.focus({ preventScroll: true })
}

function showRelated(target, window) {
  if (!window || !detailEntry.value || !relatedTabs.value.some(tab => tab.id === target)) return
  const entry = detailEntry.value
  const timestamp = shortLogTime(detailKind.value === 'audit' ? entry.created_at : entry.timestamp)
  const serviceId = detailKind.value === 'access' ? getEntryServiceId(entry)
    : detailKind.value === 'audit' ? resolveAuditServiceId(entry) : scopeServiceId.value
  const context = { origin: comparison.value?.origin || activeTab.value, timestamp, window, serviceId }
  if (detailKind.value === 'audit' && target === 'audit') {
    // An incomplete target still belongs to this record. Never inherit the
    // service or node that happened to open the logs page.
    context.auditTarget = { kind: entry.target_kind || '', id: String(entry.target_id ?? '') }
  }
  selectTab(target, context)
  focusTab()
}

function endComparison() {
  comparison.value = null
  focusTab()
}

function showLatest() {
  // Keep the selected object and search, drop the fixed time and duration
  // sort. The original deep link stays intact for a one-click return.
  const view = panelView.value
  if (!view || !canShowLatest.value) return
  latest.value = true
  const filter = { ...view.filter, timeRange: '', since: '', until: '' }
  savedViews.value = { [activeTab.value]: { ...view, filter, page: 1, responseOrder: false, window: {} } }
  viewRevision.value++
  focusTab()
}

function restoreInitial() {
  savedViews.value = {}
  latest.value = false
  viewRevision.value++
  if (manualNode.value) resolveInitialAgent()
  focusTab()
}

watch([routeScope, () => route.query?.tab], ([scope, tab], [previousScope, previousTab]) => {
  if (scope !== previousScope) {
    savedViews.value = {}
    latest.value = false
    comparison.value = null
    detailOpen.value = false
    activeTab.value = normalizeTab(tab)
    resolveInitialAgent()
  } else if (tab !== previousTab && normalizeTab(tab) !== activeTab.value) switchPanel(normalizeTab(tab))
})

let requestedAgentId = ''
const resolvingAgent = ref(true)
async function handleAgentChange(nextId) {
  const id = String(nextId || '')
  if (id === selectedAgentId.value && !agentsError.value) return
  if (id !== selectedAgentId.value) {
    detailOpen.value = false
    savedViews.value = {}
    comparison.value = null
    manualNode.value = true
    if (!link.value.needsNode) deepLinkedService.value = null
  }
  const request = ++targetRequest
  resolvingAgent.value = true
  requestedAgentId = id
  agentsError.value = ''
  selectAgent('')
  await selectAgent(id)
  if (request === targetRequest) resolvingAgent.value = false
}

let nodeRequest = 0
let servicesRequest = 0

function agentErrorMessage(err) {
  return err?.serverMessage || err?.message || t('logs.errorLoadAgents')
}

// Selects a node once its row (name, status) is known, so the panels never
// query a node they would show as offline.
async function selectAgent(id, row = null) {
  const request = ++nodeRequest
  if (!id) {
    selectedNode.value = null
    selectedAgentId.value = ''
    return true
  }
  let next = row && row.id === id ? row : (selectedNode.value?.id === id ? selectedNode.value : null)
  if (!next) {
    try {
      const [found] = await fetchLogNodes(panelApi, [id], nodeLookup)
      if (request !== nodeRequest) return false
      if (!found || found.id !== id) throw new Error(t('logs.missingNode'))
      next = found
    } catch (err) {
      if (request !== nodeRequest) return false
      agentsError.value = agentErrorMessage(err)
      handlePollPause()
      return false
    }
  }
  selectedNode.value = next
  selectedAgentId.value = id
  return true
}

async function loadNodeServices(agentId) {
  const request = ++servicesRequest
  nodeServices.value = []
  const fetchServicesPage = safeApiFn(panelApi, 'fetchServicesPage')
  if (!agentId || !fetchServicesPage) {
    nodeServices.value = []
    return
  }
  try {
    const page = await fetchServicesPage({ viaAgentId: agentId, page: 1, pageSize: SERVICE_LOOKUP_PAGE_SIZE, sort: 'name' })
    if (request !== servicesRequest) return
    nodeServices.value = Array.isArray(page?.items) ? page.items : []
  } catch {
    // Non-blocking: logs remain usable with #id fallback when the lookup fails
    if (request === servicesRequest) nodeServices.value = []
  }
}

watch(selectedAgentId, (id) => {
  loadNodeServices(id)
})

// Never substitute the default node for a requested resource. Keep the
// previous node out of the child panels while a new target resolves.
const targetError = ref('')
const scopeError = computed(() => targetError.value ||
  (activeTab.value === 'audit' && !link.value.needsNode && manualNode.value && !selectedAgentId.value ? agentsError.value : ''))
let targetRequest = 0
async function resolveInitialAgent() {
  const request = ++targetRequest
  resolvingAgent.value = true
  requestedAgentId = ''
  manualNode.value = false
  const serviceId = initialServiceId.value
  const requestedNode = routeAgentId.value
  let missingTarget = 'logs.missingService'
  const linked = linkedTarget.value
  agentsError.value = ''
  targetError.value = ''
  deepLinkedService.value = null
  incident.value = null
  detailOpen.value = false
  selectAgent('')
  try {
    if (link.value.error) throw new Error(t(link.value.error))
    if (linked) {
      const service = serviceId ? await panelApi.fetchService(serviceId) : null
      if (request !== targetRequest) return false
      if (route.query?.service_id && (!service || String(service.id) !== serviceId)) {
        throw new Error(t('logs.missingService'))
      }
      // No node was recorded or the original can no longer be disclosed.
      // Access and runtime reads each dispatch a task to one node. Wait
      // for an explicit choice, keeping the service and time for audit.
      if (link.value.needsNode) {
        deepLinkedService.value = service
        incident.value = { serviceId, needsNode: true }
        return true
      }
      missingTarget = 'logs.missingNode'
      const id = requestedNode || String(service?.entry_agent_id || '').trim()
      const nodes = id ? await fetchLogNodes(panelApi, [id], nodeLookup) : []
      if (request !== targetRequest) return false
      const found = nodes.find(node => node.id === id)
      if (!found) throw new Error(t('logs.missingNode'))
      deepLinkedService.value = service
      if (service && requestedNode) incident.value = { serviceId, agentId: found.id }
      return selectAgent(found.id, found)
    }
    const preferred = await resolvePreferredLogNode(panelApi, nodeLookup)
    if (request !== targetRequest) return false
    if (!preferred) throw new Error(t('logs.noAgents'))
    return selectAgent(preferred.id, preferred)
  } catch (err) {
    if (request !== targetRequest) return false
    if (linked) targetError.value = [403, 404].includes(err?.response?.status ?? err?.status)
      ? t(missingTarget)
      : agentErrorMessage(err)
    else agentsError.value = agentErrorMessage(err)
    handlePollPause()
    return false
  } finally {
    if (request === targetRequest) resolvingAgent.value = false
  }
}

async function handleRetryAgents(offlineId) {
  if (offlineId && selectedAgentId.value === offlineId) {
    const request = ++nodeRequest
    resolvingAgent.value = true
    try {
      // A user-initiated reconnect must bypass the cached offline state.
      const [node] = await fetchLogNodes(panelApi, [offlineId])
      if (request !== nodeRequest) return
      if (!node || node.id !== offlineId) throw new Error(t('logs.missingNode'))
      selectedNode.value = node
      agentsError.value = ''
      await nextTick()
      if (request === nodeRequest && activeTab.value !== 'audit') activePanelRef()?.refresh?.()
    } catch (err) {
      if (request === nodeRequest) agentsError.value = agentErrorMessage(err)
    } finally {
      if (request === nodeRequest) resolvingAgent.value = false
    }
    return
  }
  if (requestedAgentId && agentsError.value) {
    handleAgentChange(requestedAgentId)
    return
  }
  await resolveInitialAgent()
}

onMounted(resolveInitialAgent)

onUnmounted(() => {
  targetRequest++
  nodeRequest++
  servicesRequest++
  clearAutoRefreshTimer()
})
</script>

<style scoped>
.logs-page {
  min-width: 0;
}

.logs-node-choice {
  display: grid;
  gap: var(--space-2);
  padding-block: var(--space-4);
  max-width: 24rem;
  overflow-wrap: anywhere;
}

.logs-scope {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-1);
  padding-block: var(--space-1) var(--space-4);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  overflow-wrap: anywhere;
}
.logs-scope__time, .logs-scope__target {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1) var(--space-3);
}
.logs-scope__target:empty { display: none; }
.logs-scope__target strong { color: var(--color-text-primary); font-size: 1.125rem; font-weight: var(--font-semibold); }
.logs-scope__time { font-variant-numeric: tabular-nums; gap: var(--space-1-5); }
.logs-scope__time > span:last-child { font-size: var(--text-xs); }
.logs-scope__time > [aria-hidden] { flex-shrink: 0; font-size: 1rem; }
.logs-scope__note { color: var(--color-text-secondary); }
@media (max-width: 640px) {
  .logs-page :deep(.page-header) { margin-bottom: var(--space-2); }
  .logs-page :deep(.page-header button) { min-height: 2.75rem; }
  .logs-scope { gap: var(--space-1-5); padding-bottom: var(--space-3); }
  .logs-scope__time { font-size: var(--text-xs); }
}

.logs-comparison {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
  padding: var(--space-2-5) var(--space-3);
  margin-bottom: var(--space-3);
  font-size: var(--text-xs);
  border-radius: var(--radius-lg);
  background: var(--color-primary-50);
  border: 1px solid var(--color-primary-200);
}

.logs-comparison > span { color: var(--color-primary); font-size: 1rem; }
.logs-comparison strong { flex: 1 1 14rem; font-weight: var(--font-medium); }

@media (max-width: 400px) {
  .logs-comparison__end { margin-inline-start: auto; }
  .logs-comparison__end > span:last-child { display: none; }
}

.logs-page [role="tabpanel"] {
  margin-top: var(--space-4);
}
</style>
