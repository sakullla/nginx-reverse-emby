<template>
  <div class="logs-page">
    <ServiceReturnLink />
    <PageHeader :title="t('logs.title')" :description="t('logs.desc')">
      <template #actions>
        <button
          type="button"
          class="logs-auto-refresh"
          :class="{
            'logs-auto-refresh--active': autoRefreshEnabled,
            'logs-auto-refresh--paused': autoRefreshPaused && !autoRefreshEnabled
          }"
          :aria-pressed="autoRefreshEnabled ? 'true' : 'false'"
          data-testid="logs-auto-refresh-toggle"
          @click="toggleAutoRefresh"
        >
          <span class="logs-auto-refresh__dot" aria-hidden="true" />
          <span class="logs-auto-refresh__label">{{ autoRefreshLabel }}</span>
        </button>
      </template>
    </PageHeader>

    <BeginnerTip
      :title="t('logs.beginnerTip.title')"
      :description="t('logs.beginnerTip.desc')"
      :badge="true"
      icon="i-ph-magnifying-glass"
      tone="info"
      compact
      dismissible
      storage-key="nre:tip:logs"
    />

    <!-- Log category tabs (same look as BaseTabs) -->
    <div
      class="logs-tabs"
      role="tablist"
      :aria-label="t('logs.tabsAria')"
      @keydown="handleTabsKeydown"
    >
      <button
        v-for="(tab, index) in tabItems"
        :key="tab.id"
        :ref="(el) => setTabRef(el, index)"
        type="button"
        role="tab"
        class="logs-tabs__item"
        :class="{ 'logs-tabs__item--active': activeTab === tab.id }"
        :aria-selected="activeTab === tab.id ? 'true' : 'false'"
        :tabindex="activeTab === tab.id ? 0 : -1"
        :data-testid="`logs-tab-${tab.id}`"
        @click="selectTab(tab.id)"
      >
        <span :class="tab.icon" class="logs-tabs__icon" aria-hidden="true"></span>
        <span>{{ tab.label }}</span>
      </button>
    </div>

    <!-- Active Panel -->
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
      :agents="agents"
      :agents-error="agentsError"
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
      :agents="agents"
      :agents-error="agentsError"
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
      :service-map="serviceMap"
      :manage-drawer="false"
      @inspect="handleInspect"
      @poll-pause="handlePollPause"
    />

    <!-- Shared Log Detail Inspector Drawer -->
    <LogDetailDrawer
      v-model="detailOpen"
      :kind="detailKind"
      :entry="detailEntry"
      :service-label="detailServiceLabel"
      :agent-name="detailAgentName"
    />
  </div>
</template>

<script setup>
import { computed, inject, onBeforeUpdate, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import PageHeader from '../components/base/PageHeader.vue'
import BeginnerTip from '../components/base/BeginnerTip.vue'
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
  { id: 'access', icon: 'i-ph-globe', label: t('logs.tabAccess') },
  { id: 'runtime', icon: 'i-ph-terminal-window', label: t('logs.tabRuntime') },
  { id: 'audit', icon: 'i-ph-clock-counter-clockwise', label: t('logs.tabAudit') }
])

const tabRefs = ref([])
onBeforeUpdate(() => {
  tabRefs.value = []
})
function setTabRef(el, index) {
  if (el) tabRefs.value[index] = el
}

function handleTabsKeydown(event) {
  const keys = ['ArrowLeft', 'ArrowRight', 'Home', 'End']
  if (!keys.includes(event.key)) return
  const ids = tabItems.value.map((item) => item.id)
  const current = Math.max(0, ids.indexOf(activeTab.value))
  let next = current
  if (event.key === 'ArrowRight') next = (current + 1) % ids.length
  else if (event.key === 'ArrowLeft') next = (current - 1 + ids.length) % ids.length
  else if (event.key === 'Home') next = 0
  else if (event.key === 'End') next = ids.length - 1
  event.preventDefault()
  selectTab(ids[next])
  tabRefs.value[next]?.focus?.()
}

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

const autoRefreshLabel = computed(() => {
  if (autoRefreshEnabled.value) return t('logs.autoRefreshOn')
  if (autoRefreshPaused.value) return t('logs.autoRefreshPaused')
  return t('logs.autoRefresh')
})

// Shared detail drawer state
const detailOpen = ref(false)
const detailKind = ref('access')
const detailEntry = ref(null)
const detailServiceLabel = ref('')
const detailAgentName = ref('')

function handleInspect({ kind, entry, serviceLabel = '', agentName = '' }) {
  detailKind.value = kind
  detailEntry.value = entry
  detailServiceLabel.value = serviceLabel
  detailAgentName.value = agentName
  detailOpen.value = true
}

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
    runAutoRefreshTick()
  }
}

function activePanelRef() {
  if (activeTab.value === 'access') return accessPanelRef.value
  if (activeTab.value === 'runtime') return runtimePanelRef.value
  return auditPanelRef.value
}

function runAutoRefreshTick() {
  const panel = activePanelRef()
  if (!panel) return
  const isLoading = panel.loading?.value ?? panel.loading
  if (!isLoading) {
    panel.refresh({ fromPoll: true })
  }
}

function handlePollPause() {
  if (autoRefreshEnabled.value) {
    stopAutoRefresh({ paused: true })
  }
}

function selectTab(tab) {
  const next = normalizeTab(tab)
  activeTab.value = next
  router?.replace?.({ query: { ...route.query, tab: next } }).catch?.(() => {})
}

watch(
  () => route.query?.tab,
  (next) => {
    const normalized = normalizeTab(next)
    if (activeTab.value !== normalized) {
      activeTab.value = normalized
    }
  }
)

function handleAgentChange(nextId) {
  selectAgent(String(nextId || ''))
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
      next = found || { id, name: id, status: 'online', is_local: id === 'local' }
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
  const serviceId = initialServiceId.value
  const requestedNode = routeAgentId.value
  let missingTarget = 'logs.missingService'
  const linked = Boolean(route.query?.service_id || requestedNode)
  agentsError.value = ''
  targetError.value = ''
  deepLinkedService.value = null
  detailOpen.value = false
  if (linked) {
    selectAgent('')
    nodeServices.value = []
  }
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
    return selectAgent(preferred?.id || '', preferred)
  } catch (err) {
    if (request !== targetRequest) return false
    if (linked) targetError.value = [403, 404].includes(err?.response?.status ?? err?.status)
      ? t(missingTarget)
      : agentErrorMessage(err)
    else agentsError.value = agentErrorMessage(err)
    handlePollPause()
    return false
  }
}

watch([routeAgentId, () => route.query?.service_id], resolveInitialAgent)

async function handleRetryAgents() {
  const prevId = selectedAgentId.value
  const ok = await resolveInitialAgent()
  if (ok && !initialServiceId.value && !routeAgentId.value && selectedAgentId.value && selectedAgentId.value === prevId) {
    activePanelRef()?.refresh?.()
  }
}

onMounted(resolveInitialAgent)

onUnmounted(() => {
  targetRequest++
  clearAutoRefreshTimer()
})
</script>

<style scoped>
.logs-page {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
  min-width: 0;
}

.logs-page :deep(.page-header) {
  margin-bottom: 0;
}

/* Auto-refresh toggle button */
.logs-auto-refresh {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
  min-height: var(--control-height-md);
  padding: 0 var(--space-3-5, 0.875rem);
  border-radius: var(--radius-pill);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface);
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  cursor: pointer;
  white-space: nowrap;
  transition:
    background-color var(--duration-fast) var(--ease-default),
    border-color var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default);
}

.logs-auto-refresh:hover {
  background: var(--color-bg-hover);
  border-color: var(--color-border-strong);
  color: var(--color-text-primary);
}

.logs-auto-refresh:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.logs-auto-refresh__dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--color-text-muted);
  flex-shrink: 0;
}

.logs-auto-refresh--active {
  background: var(--color-success-50);
  border-color: transparent;
  color: var(--color-success-text, var(--color-success));
}

.logs-auto-refresh--active .logs-auto-refresh__dot {
  background: var(--color-success);
  box-shadow: 0 0 0 3px color-mix(in srgb, var(--color-success) 24%, transparent);
  animation: logs-pulse 1.6s ease-in-out infinite;
}

.logs-auto-refresh--paused {
  background: var(--color-warning-50);
  border-color: transparent;
  color: var(--color-warning-text, var(--color-warning));
}

.logs-auto-refresh--paused .logs-auto-refresh__dot {
  background: var(--color-warning);
}

@keyframes logs-pulse {
  0%, 100% {
    opacity: 1;
    transform: scale(1);
  }
  50% {
    opacity: 0.45;
    transform: scale(0.85);
  }
}

/* v2 Underline Tabs (matches BaseTabs visual language) */
.logs-tabs {
  display: flex;
  align-items: center;
  gap: var(--space-1);
  border-bottom: 1px solid var(--color-border-subtle);
  padding: 0;
  overflow-x: auto;
  scrollbar-width: none;
  max-width: 100%;
  box-sizing: border-box;
}

.logs-tabs::-webkit-scrollbar {
  display: none;
}

.logs-tabs__item {
  position: relative;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: var(--space-1-5);
  padding: var(--space-2-5) var(--space-3);
  border: 0;
  border-radius: var(--radius-sm) var(--radius-sm) 0 0;
  background: transparent;
  color: var(--color-text-tertiary);
  font: inherit;
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  white-space: nowrap;
  flex-shrink: 0;
  cursor: pointer;
  transition: color var(--duration-fast) var(--ease-default);
}

.logs-tabs__icon {
  font-size: 0.95rem;
  opacity: 0.85;
  flex-shrink: 0;
}

.logs-tabs__item--active .logs-tabs__icon {
  color: var(--color-primary);
  opacity: 1;
}

.logs-tabs__item:hover:not(.logs-tabs__item--active) {
  color: var(--color-text-primary);
}

.logs-tabs__item:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.logs-tabs__item--active {
  color: var(--color-text-primary);
}

.logs-tabs__item--active::after {
  content: '';
  position: absolute;
  bottom: 0;
  left: var(--space-2);
  right: var(--space-2);
  height: 2px;
  background: var(--color-primary);
  border-radius: var(--radius-full) var(--radius-full) 0 0;
}

@media (max-width: 640px) {
  /* Three equal tabs that wrap their labels instead of scrolling sideways. */
  .logs-tabs {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    overflow-x: visible;
  }

  .logs-tabs__item {
    min-width: 0;
    padding: var(--space-2) var(--space-1-5);
    font-size: var(--text-xs);
    line-height: 1.3;
    text-align: center;
    white-space: normal;
  }
}

@media (prefers-reduced-motion: reduce) {
  .logs-auto-refresh--active .logs-auto-refresh__dot {
    animation: none;
  }
}
</style>
