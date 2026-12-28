<template>
  <div class="logs-page">
    <ServiceReturnLink />
    <PageHeader :title="t('logs.title')" compact />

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
      <ErrorState
        v-if="targetError && activeTab !== 'audit'"
        data-testid="logs-target-error"
        :title="targetError"
        :retry-label="t('common.retry')"
        @retry="handleRetryAgents"
      />
      <AccessLogsPanel
        v-else-if="activeTab === 'access'"
        :key="JSON.stringify([routeAgentId, initialServiceId, route.query?.since, route.query?.until])"
        :initial-time="route.query"
        ref="accessPanelRef"
        :auto-refresh="autoRefreshState"
        @toggle-auto-refresh="toggleAutoRefresh"
        :agents="agents"
        :agents-error="agentsError"
        :resolving="resolvingAgent"
        :agent-id="selectedAgentId"
        node-picker
        :services="services"
        :service-map="serviceMap"
        :initial-service-id="initialServiceId"
        :manage-drawer="false"
        @update:agent-id="handleAgentChange"
        @retry-agents="handleRetryAgents"
        @inspect="handleInspect"
        @poll-pause="handlePollPause"
      />

      <RuntimeLogsPanel
        v-else-if="activeTab === 'runtime'"
        :key="routeAgentId"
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
        @poll-pause="handlePollPause"
      />

      <AuditLogsPanel
        v-else
        ref="auditPanelRef"
        :auto-refresh="autoRefreshState"
        @toggle-auto-refresh="toggleAutoRefresh"
        :service-map="serviceMap"
        :manage-drawer="false"
        @inspect="handleInspect"
        @poll-pause="handlePollPause"
      />
    </div>

    <LogDetailDrawer
      v-model="detailOpen"
      :kind="detailKind"
      :entry="detailEntry"
      :index="detailIndex"
      :total="detailEntries.length"
      :service-label="detailServiceLabel"
      :agent-name="detailAgentName"
      @prev="stepDetail(-1)"
      @next="stepDetail(1)"
    />
  </div>
</template>

<script setup>
import { computed, inject, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import PageHeader from '../components/base/PageHeader.vue'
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

const { t } = useI18n()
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
const initialServiceId = computed(() => {
  const raw = route.query?.service_id
  return typeof raw === 'string' && /^[1-9]\d*$/.test(raw) && Number.isSafeInteger(Number(raw)) ? raw : ''
})
const routeAgentId = computed(() => {
  const raw = Array.isArray(route.query?.agent_id) ? route.query.agent_id[0] : route.query?.agent_id
  return String(raw || '').trim()
})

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
  }
})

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

function selectTab(tab) {
  const next = normalizeTab(tab)
  if (activeTab.value !== next) detailOpen.value = false
  activeTab.value = next
  router?.replace?.({ query: { ...route.query, tab: next } }).catch?.(() => {})
}

watch(
  () => route.query?.tab,
  (next) => {
    const normalized = normalizeTab(next)
    if (activeTab.value !== normalized) {
      detailOpen.value = false
      activeTab.value = normalized
    }
  }
)

let requestedAgentId = ''
const resolvingAgent = ref(true)
async function handleAgentChange(nextId) {
  const id = String(nextId || '')
  if (id === selectedAgentId.value && !agentsError.value) return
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
let targetRequest = 0
async function resolveInitialAgent() {
  const request = ++targetRequest
  resolvingAgent.value = true
  requestedAgentId = ''
  const serviceId = initialServiceId.value
  const requestedNode = routeAgentId.value
  let missingTarget = 'logs.missingService'
  const linked = Boolean(route.query?.service_id || requestedNode)
  agentsError.value = ''
  targetError.value = ''
  deepLinkedService.value = null
  detailOpen.value = false
  selectAgent('')
  try {
    if (linked) {
      const service = serviceId ? await panelApi.fetchService(serviceId) : null
      if (request !== targetRequest) return false
      if (route.query?.service_id && (!service || String(service.id) !== serviceId)) {
        throw new Error(t('logs.missingService'))
      }
      missingTarget = 'logs.missingNode'
      const id = requestedNode || String(service?.entry_agent_id || '').trim()
      const nodes = id ? await fetchLogNodes(panelApi, [id], nodeLookup) : []
      if (request !== targetRequest) return false
      const found = nodes.find(node => node.id === id)
      if (!found) throw new Error(t('logs.missingNode'))
      deepLinkedService.value = service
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

watch([routeAgentId, () => route.query?.service_id], resolveInitialAgent)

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

.logs-page [role="tabpanel"] {
  margin-top: var(--space-5);
}
</style>
