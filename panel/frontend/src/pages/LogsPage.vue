<template>
  <div class="logs-page">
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
        {{ tab.label }}
      </button>
    </div>

    <!-- Active Panel -->
    <AccessLogsPanel
      v-if="activeTab === 'access'"
      ref="accessPanelRef"
      :agents="agents"
      :agents-error="agentsError"
      :agent-id="selectedAgentId"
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
      ref="runtimePanelRef"
      :agents="agents"
      :agents-error="agentsError"
      :agent-id="selectedAgentId"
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
import { computed, onBeforeUpdate, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import PageHeader from '../components/base/PageHeader.vue'
import {
  AccessLogsPanel,
  AuditLogsPanel,
  LogDetailDrawer,
  RuntimeLogsPanel,
  buildServiceLookupMap,
  isAgentOnline,
  positiveIntString,
  safeApiFn,
  serviceMatchesAgent
} from '../components/logs'
import * as panelApi from '../api'
import { useI18n } from '../i18n'

const { t } = useI18n()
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
  const raw = Array.isArray(route.query?.service_id) ? route.query.service_id[0] : route.query?.service_id
  return positiveIntString(raw)
})
const routeAgentId = computed(() => {
  const raw = Array.isArray(route.query?.agent_id) ? route.query.agent_id[0] : route.query?.agent_id
  return String(raw || '').trim()
})

const tabItems = computed(() => [
  { id: 'access', label: t('logs.tabAccess') },
  { id: 'runtime', label: t('logs.tabRuntime') },
  { id: 'audit', label: t('logs.tabAudit') }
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

// Shared agents & services lookup
const agents = ref([])
const agentsError = ref('')
const selectedAgentId = ref('')
const services = ref([])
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
  selectedAgentId.value = String(nextId || '')
}

function resolveServiceTargetAgentId(serviceId) {
  if (!serviceId || !agents.value.length) return ''
  const record = serviceMap.value.get(serviceId)
  const raw = record?.raw
  if (!raw) return ''
  const entryId = String(raw.entry_agent_id || '').trim()
  if (entryId) {
    const entryAgent = agents.value.find((a) => a.id === entryId)
    if (entryAgent) return entryAgent.id
  }
  const matchedNode = agents.value.find((a) => serviceMatchesAgent(raw, a.id))
  return matchedNode?.id || ''
}

function resolvePreferredAgentId() {
  if (!agents.value.length) return ''
  if (routeAgentId.value) {
    const matched = agents.value.find((a) => a.id === routeAgentId.value)
    if (matched) return matched.id
  }
  const serviceAgent = resolveServiceTargetAgentId(initialServiceId.value)
  if (serviceAgent) return serviceAgent
  const preferred =
    agents.value.find((a) => a.is_local) ||
    agents.value.find((a) => isAgentOnline(a)) ||
    agents.value[0]
  return preferred?.id || ''
}

watch(
  () => [routeAgentId.value, initialServiceId.value],
  ([nextRouteAgent, nextServiceId], [prevRouteAgent, prevServiceId]) => {
    if (!agents.value.length) return
    if (nextRouteAgent && nextRouteAgent !== prevRouteAgent) {
      const matched = agents.value.find((a) => a.id === nextRouteAgent)
      if (matched) {
        selectedAgentId.value = matched.id
        return
      }
    }
    if (nextServiceId && nextServiceId !== prevServiceId && !nextRouteAgent) {
      const targetAgent = resolveServiceTargetAgentId(nextServiceId)
      if (targetAgent) {
        selectedAgentId.value = targetAgent
      }
    }
  }
)

async function loadAgents({ selectInitial = true } = {}) {
  agentsError.value = ''
  try {
    const list = await panelApi.fetchAgents()
    agents.value = Array.isArray(list) ? list : []
    if (selectInitial && !selectedAgentId.value && agents.value.length > 0) {
      selectedAgentId.value = resolvePreferredAgentId()
    }
    return true
  } catch (err) {
    agentsError.value = err?.serverMessage || err?.message || t('logs.errorLoadAgents')
    handlePollPause()
    return false
  }
}

async function loadServicesLookup() {
  const fetchAllServicesFn = safeApiFn(panelApi, 'fetchAllServices')
  if (!fetchAllServicesFn) return
  try {
    const list = await fetchAllServicesFn()
    services.value = Array.isArray(list) ? list : []
  } catch {
    // Non-blocking: logs remain usable with #id fallback when service catalog lookup fails
  }
}

async function handleRetryAgents() {
  const prevId = selectedAgentId.value
  const ok = await loadAgents()
  if (ok && selectedAgentId.value && selectedAgentId.value === prevId) {
    activePanelRef()?.refresh?.()
  }
}

onMounted(async () => {
  const [agentsOk] = await Promise.all([
    loadAgents({ selectInitial: false }),
    loadServicesLookup()
  ])
  if (agentsOk && !selectedAgentId.value && agents.value.length > 0) {
    selectedAgentId.value = resolvePreferredAgentId()
  }
})

onUnmounted(() => {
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
