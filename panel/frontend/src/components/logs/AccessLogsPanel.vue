<template>
  <section
    class="logs-panel"
    :class="{ 'logs-panel--embedded': embedded }"
    data-testid="logs-panel-access"
  >
    <FilterToolbar
      ref="toolbar"
      compact
      class="logs-filter-toolbar"
      :before-done="() => timeFilter?.apply()"
      :search="accessFilter.q"
      :search-placeholder="t('logs.accessKeywordPlaceholder')"
      :search-label="t('logs.keywordLabel')"
      :chips="accessChips"
      :filter-title="t('logs.filtersTitle')"
      @update:search="handleAccessSearch"
      @remove-chip="removeAccessChip"
      @clear-all="resetAccessFilters"
    >
      <template #filters="{ close }">
        <div v-if="showAgentSelector && useNodePicker" class="logs-filter-field">
          <span class="logs-field__label">{{ t('logs.agentLabel') }}</span>
          <NodePicker
            ref="nodePickerRef"
            kind="logs_node"
            :model-value="currentAgentId"
            :aria-label="t('logs.agentLabel')"
            :placeholder="t('logs.pickNode')"
            :clearable="false"
            data-testid="access-filter-agent"
            @update:model-value="handleAgentChange"
          />
        </div>
        <div v-if="!lockedServiceId" class="logs-filter-field">
          <span class="logs-field__label">{{ t('logs.protocolLabel') }}</span>
          <BaseSelect
            :model-value="accessFilter.protocol"
            :options="protocolOptions"
            :aria-label="t('logs.protocolLabel')"
            :placeholder="t('logs.allProtocols')"
            :teleport="false"
            data-testid="access-filter-protocol"
            @update:model-value="handleAccessProtocolChange"
          />
        </div>

        <div v-if="showServiceSelector" class="logs-filter-field">
          <span class="logs-field__label">{{ t('logs.serviceFilterLabel') }}</span>
          <BaseSelect
            :model-value="accessFilter.serviceId"
            :options="accessServiceOptions"
            :aria-label="t('logs.serviceFilterLabel')"
            :placeholder="t('logs.allServices')"
            :teleport="false"
            data-testid="access-filter-service"
            @update:model-value="handleAccessServiceChange"
          />
        </div>

        <LogFilterChoices
          :label="t('logs.statusLabel')"
          :model-value="accessFilter.statusClass"
          :options="accessStatusPills"
          prefix="access-status-pill"
          group-id="access-filter-status"
          @update:model-value="selectAccessStatus"
        />
        <LogTimeFilter
          ref="timeFilter"
          kind="access"
          :filter="accessFilter"
          @change="selectAccessTimeRange"
          @done="close(true)"
        />
      </template>

      <template #actions>
        <!-- A service's own nodes (Service detail): a short, fixed list. -->
        <div v-if="showAgentSelector && !useNodePicker" class="logs-agent-select">
          <BaseSelect
            :model-value="currentAgentId"
            :options="serviceNodeOptions"
            :aria-label="t('logs.agentLabel')"
            :placeholder="t('logs.noAgents')"
            :disabled="!effectiveAgents.length || lockAgent"
            size="md"
            data-testid="access-filter-agent"
            @update:model-value="handleAgentChange"
          />
        </div>
        <BaseButton
          type="button"
          variant="ghost"
          class="log-refresh"
          :loading="accessLoading || resolving"
          :aria-label="t('common.refresh')"
          :title="t('common.refresh')"
          data-testid="access-refresh-btn"
          @click="accessOfflineNotice ? retryOffline() : handleRetry()"
        >
          <span class="i-ph-arrow-clockwise" aria-hidden="true"></span>
        </BaseButton>
      </template>
      <template #more>
        <ListMoreMenu :items="moreItems" @select="selectMore" />
      </template>
    </FilterToolbar>

    <!-- Access Status Banners -->
    <BaseCallout
      v-if="accessOfflineNotice && !agentsError"
      tone="warning"
      live
      compact
      data-testid="logs-agent-offline"
    >
      <span>{{ accessOfflineNotice }}</span>
      <span v-if="filteredAccessEntries.length"> {{ t('logs.stale') }} {{ formatLogTime(updatedAt, locale) }}</span>
      <template #actions>
        <BaseButton variant="secondary" size="sm" :loading="resolving" @click="retryOffline">
          {{ t('common.retry') }}
        </BaseButton>
      </template>
    </BaseCallout>

    <BaseCallout
      v-else-if="effectiveAccessError"
      tone="danger"
      live
      compact
      data-testid="logs-access-error"
    >
      <span>{{ effectiveAccessError }}</span>
      <span v-if="filteredAccessEntries.length"> {{ t('logs.stale') }} {{ formatLogTime(updatedAt, locale) }}</span>
      <template #actions>
        <BaseButton
          type="button"
          variant="secondary"
          size="sm"
          :disabled="accessLoading"
          data-testid="access-retry-btn"
          @click="handleRetry"
        >
          {{ t('common.retry') }}
        </BaseButton>
      </template>
    </BaseCallout>

    <BaseCallout
      v-else-if="accessLogEnabled === false"
      tone="warning"
      live
      compact
      data-testid="logs-access-disabled"
    >
      <strong>{{ t('logs.accessDisabledTitle') }}</strong> {{ t('logs.accessDisabledDesc') }}
    </BaseCallout>

    <LogSummary
      :updated-at="updatedAt"
      :show-node="showAgentSelector && useNodePicker"
      :node="detailAgentName"
      :total="accessEntries.length"
      :matched="slowOnly || accessFilter.statusClass === 'errors' ? filteredAccessEntries.length : null"
      :active="Boolean(accessFilter.statusClass) || slowOnly || responseOrder"
      :auto-refresh="autoRefresh"
      @pick-node="openNodePicker"
      @toggle-auto-refresh="emit('toggle-auto-refresh')"
    >
      <span
        v-if="(sample.http && !sessionsOnly) || apiStatusClass"
        class="logs-quick-status"
        role="group"
        :aria-label="t('logs.quickStatusAria')"
        data-testid="access-quick-status"
      >
        <button
          v-for="chip in quickStatusChips"
          :key="chip.value"
          type="button"
          class="logs-quick-chip"
          :data-range="chip.tone"
          :aria-pressed="accessFilter.statusClass === chip.value ? 'true' : 'false'"
          :data-testid="`access-quick-status-${chip.value}`"
          :title="accessFilter.statusClass === chip.value ? t('logs.clearStatusFilter') : t('logs.filterStatusRange', { range: chip.label })"
          @click="selectAccessStatus(accessFilter.statusClass === chip.value ? '' : chip.value)"
        >
          <StatusMark :tone="chip.tone" />
          <span>{{ chip.label }}</span>
          <b v-if="updatedAt && (!apiStatusClass || apiStatusClass === chip.value)">{{ sample.statuses[chip.value] }}</b>
        </button>
      </span>
      <button
        v-if="accessErrorCount || accessFilter.statusClass === 'errors'"
        type="button"
        data-tone="danger"
        :aria-pressed="accessFilter.statusClass === 'errors' ? 'true' : 'false'"
        :data-active="accessFilter.statusClass === 'errors' ? 'true' : undefined"
        data-testid="access-show-errors"
        :title="accessFilter.statusClass === 'errors' ? t('logs.clearErrorsFilter') : t('logs.statusErrorsOnly')"
        @click="selectAccessStatus(accessFilter.statusClass === 'errors' ? '' : 'errors')"
      >{{ t('logs.errorCount', { count: accessErrorCount }) }}</button>
      <button
        v-if="sample.slow || slowOnly"
        type="button"
        data-tone="warning"
        :aria-pressed="slowOnly"
        data-testid="access-slow-only"
        :title="t('logs.latencyScope', { count: sample.measured })"
        @click="toggleSlowOnly"
      >
        <span class="i-ph-timer" aria-hidden="true"></span>
        {{ t('logs.slowRequests') }}
        <b v-if="updatedAt">{{ sample.slow }}</b>
      </button>
      <button
        v-if="sample.measured || responseOrder"
        type="button"
        class="logs-order"
        :aria-pressed="responseOrder"
        data-testid="access-duration-order"
        :title="t('logs.latencyScope', { count: sample.measured })"
        @click="toggleResponseOrder"
      >
        <span :class="responseOrder ? 'i-ph-clock-counter-clockwise' : 'i-ph-sort-descending'" aria-hidden="true"></span>
        <span>{{ t(responseOrder ? 'logs.durationSortClear' : 'logs.durationSort') }}</span>
        <span v-if="sample.measured" class="logs-order__metric">
          {{ sample.p95 != null ? 'P95' : t('logs.maxDuration') }} {{ logDuration(sample.p95 ?? sample.max) }}
        </span>
      </button>
      <template v-if="accessTruncated" #hint>
        <span data-testid="access-window-hint">{{ t('logs.truncatedHint', { count: accessEntries.length }) }}</span>
      </template>
    </LogSummary>

    <div
      v-if="filteredAccessEntries.length || (!effectiveAccessError && !accessOfflineNotice && accessLogEnabled)"
      class="logs-table-wrap"
      tabindex="-1"
      :aria-busy="accessLoading"
    >
      <table class="logs-table logs-table--access" data-testid="access-logs-table">
        <colgroup>
          <col class="logs-col--access-time" />
          <col v-if="!lockedServiceId" class="logs-col--access-service" />
          <col class="logs-col--access-target" />
          <col class="logs-col--access-status" />
          <col class="logs-col--access-duration" />
        </colgroup>
        <thead>
          <tr>
            <th scope="col">{{ t('logs.colTime') }}</th>
            <th v-if="!lockedServiceId" scope="col">{{ t('logs.serviceFilterLabel') }}</th>
            <th scope="col">{{ t('logs.colRequest') }}</th>
            <th scope="col">{{ t('logs.statusLabel') }}</th>
            <th scope="col">{{ t('logs.colDuration') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-if="(accessLoading || resolving) && !pagedAccessEntries.length">
            <td :colspan="lockedServiceId ? 4 : 5" class="logs-empty">{{ t('logs.loadingLogs') }}</td>
          </tr>
          <tr v-else-if="!accessLoading && !pagedAccessEntries.length">
            <td :colspan="lockedServiceId ? 4 : 5" class="logs-empty">
              <div class="logs-empty-state">
                <span class="logs-empty-state__icon" aria-hidden="true">
                  <span :class="hasAccessFilters ? 'i-ph-magnifying-glass' : 'i-ph-globe'"></span>
                </span>
                <span class="logs-empty-state__title">{{ hasAccessFilters ? t('logs.emptyAccessFiltered') : t('logs.emptyAccess') }}</span>
                <p class="logs-empty-state__hint">{{ fixedWindow.until ? t('logs.emptyWindow') : t(hasAccessFilters ? 'logs.emptyFilteredHint' : 'logs.emptyAccessHint') }}</p>
                <BaseButton
                  v-if="hasAccessFilters"
                  type="button"
                  variant="secondary"
                  size="sm"
                  data-testid="access-empty-clear-filters-btn"
                  @click="resetAccessFilters"
                >
                  {{ t('logs.clearFiltersBtn') }}
                </BaseButton>
              </div>
            </td>
          </tr>
          <tr
            v-for="(entry, idx) in pagedAccessEntries"
            :key="`${entry.timestamp}-${idx}`"
            class="logs-row"
            :data-row-tone="accessStatusTone(entry)"
            tabindex="0"
            aria-haspopup="dialog"
            data-testid="access-log-row"
            @click="inspectRow($event, entry, idx)"
            @keydown.enter="inspectRow($event, entry, idx)"
            @keydown.space="inspectRow($event, entry, idx)"
          >
            <td class="logs-time-cell">
              <time :datetime="entry.timestamp" :title="formatLogTime(entry.timestamp, locale)">
                {{ shortLogTime(entry.timestamp) }}
              </time>
            </td>
            <td v-if="!lockedServiceId" class="logs-service-cell">
              <a
                v-if="getEntryServiceId(entry)"
                class="logs-service-link"
                :href="resolveServiceHref(router, getEntryServiceId(entry), fixedWindow, serviceLinkNode)"
                :title="serviceLinkTooltip(entry)"
                data-testid="access-service-link"
                @click="handleServiceLinkClick($event, getEntryServiceId(entry))"
              >{{ resolveServiceName(entry) || t('logs.serviceUnknown', { id: getEntryServiceId(entry) }) }}</a>
              <span v-else class="logs-unattributed">{{ t('logs.unattributed') }}</span>
            </td>
            <td class="logs-target">
              <div class="logs-target__row">
                <span
                  v-if="entry.method"
                  class="logs-method"
                  data-testid="access-method-badge"
                >{{ entry.method }}</span>
                <span
                  v-else-if="entry.protocol"
                  class="logs-method"
                  data-testid="access-protocol-badge"
                >{{ entry.protocol.toUpperCase() }}</span>
                <div class="logs-target__main logs-mono" :title="formatAccessTarget(entry)" data-testid="access-target-text">
                  <LogMatch :value="formatAccessTarget(entry)" :query="accessFilter.q" breakable />
                </div>
              </div>
              <div v-if="entry.error" class="logs-target__err" :title="entry.error">
                <LogMatch :value="entry.error" :query="accessFilter.q" />
              </div>
              <div v-if="fixedWindow.since && upstreamAddress(entry)" class="logs-target__upstream" data-testid="access-upstream">
                {{ t('logs.requestBackend') }}
                <span class="logs-mono">{{ upstreamAddress(entry) }}</span>
              </div>
              <div v-if="hiddenMatches.has(entry)" class="logs-target__match" data-testid="access-hidden-match">
                <span class="i-ph-magnifying-glass" aria-hidden="true"></span>
                {{ hiddenMatches.get(entry) }}
              </div>
            </td>
            <td class="logs-result logs-mono" :data-tone="accessStatusTone(entry)">
              <span
                class="logs-status-pill logs-mono"
                :data-tone="accessStatusTone(entry)"
                data-testid="access-status-badge"
              >{{ entry.status || entry.outcome || (entry.error ? t('common.failed') : '—') }}</span>
            </td>
            <td class="logs-duration">
              <span
                class="logs-duration-val"
                :class="latencyClass(httpDuration(entry))"
                :title="durationLabel(entry)"
                data-testid="access-duration-val"
              >{{ logDuration(entry.duration_ms) }}</span>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <LogPagination
      kind="access"
      :total="filteredAccessEntries.length"
      :page="accessPage"
      :page-size="accessPageSize"
      :busy="accessLoading"
      @size="handleAccessPageSizeChange"
      @page="accessPage = $event"
    />

    <LogDetailDrawer
      v-if="manageDrawer"
      v-model="localDrawerOpen"
      kind="access"
      :entry="localDrawerEntry"
      :keyword="accessFilter.q"
      :index="localDrawerIndex"
      :total="pagedAccessEntries.length"
      :service-label="localDrawerServiceLabel"
      :agent-name="detailAgentName"
      :link-window="fixedWindow"
      :agent-id="serviceLinkNode"
      @prev="stepLocalDrawer(-1)"
      @next="stepLocalDrawer(1)"
    />
  </section>
</template>

<script setup>
import { computed, inject, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { accessSample, httpDuration, isSlowRequest, logDuration, orderByResponseTime } from './logInsights.js'
import { useLogView } from './useLogView.js'
import { checkLogResponse, queryFailure, upstreamAddress } from './logScope.js'
import LogTimeFilter from './LogTimeFilter.vue'
import LogFilterChoices from './LogFilterChoices.vue'
import LogPagination from './LogPagination.vue'
import BaseButton from '../base/BaseButton.vue'
import BaseCallout from '../base/BaseCallout.vue'
import BaseSelect from '../base/BaseSelect.vue'
import StatusMark from '../base/StatusMark.vue'
import ListMoreMenu from '../common/ListMoreMenu.vue'
import LogMatch from './LogMatch.vue'
import LogSummary from './LogSummary.vue'
import NodePicker from '../pickers/NodePicker.vue'
import FilterToolbar from '../base/FilterToolbar.vue'
import LogDetailDrawer from './LogDetailDrawer.vue'
import * as panelApi from '../../api'
import * as logsApi from '../../api/logs'
import { useI18n } from '../../i18n'
import {
  accessStatusTone,
  autoRefreshItems,
  buildServiceLookupMap,
  formatAccessTarget,
  formatLogTime,
  shortLogTime,
  formatServiceLabel,
  getEntryServiceId,
  isAccessErrorEntry,
  isAgentOnline,
  isAgentReachable,
  shouldInspectRow,
  logTimeLabel,
  latencyClass,
  logFilterChip,
  navigateToService,
  positiveIntString,
  resolveServiceHref,
  LOG_WINDOW_LIMIT,
  fetchLogNodes,
  resolvePreferredLogNode,
  serviceMatchesAgent
} from './logHelpers.js'

const { locale, t } = useI18n()

// Node lookups share the query cache with the NodePicker chip.
const logQueryClient = inject('VUE_QUERY_CLIENT', null)
const router = useRouter()

const toolbar = ref(null)
const timeFilter = ref(null)
const nodePickerRef = ref(null)

async function openNodePicker() {
  await toolbar.value?.open?.()
  await nextTick()
  nodePickerRef.value?.open?.()
}

const props = defineProps({
  savedView: { type: Object, default: null },
  initialTime: { type: Object, default: () => ({}) },
  resolving: Boolean,
  // Lock access logs to a single service (used by Service Detail → Logs tab).
  serviceId: { type: [String, Number], default: '' },
  // Optional service view for embedded Service Detail usage.
  service: { type: Object, default: null },
  // Agent list owned by parent (null means component can derive from service or fetch itself).
  agents: { type: Array, default: null },
  agentsError: { type: String, default: '' },
  // Controlled or initial agent ID.
  agentId: { type: String, default: '' },
  linkedAgentId: { type: String, default: '' },
  // Hide or disable agent selector when locked to a specific node.
  lockAgent: { type: Boolean, default: false },
  // Pick from every node with NodePicker (Logs page). Without it a given
  // agents list (a service's own nodes) is offered as a short select.
  nodePicker: { type: Boolean, default: false },
  // Optional preloaded services list or lookup map from parent.
  services: { type: Array, default: null },
  serviceMap: { type: Object, default: null },
  // Embedded presentation (drops outer card chrome for tab containers).
  embedded: { type: Boolean, default: false },
  hideServiceFilter: { type: Boolean, default: false },
  // Auto-refresh state owned by the Logs page; empty when it is not offered.
  autoRefresh: { type: String, default: '' },
  // When true, manages its own LogDetailDrawer; LogsPage passes false to share one drawer.
  manageDrawer: { type: Boolean, default: true },
  // Allow parent to pass an initial service_id filter (e.g. from URL query).
  initialServiceId: { type: [String, Number], default: '' }
})

const emit = defineEmits(['update:agentId', 'retry-agents', 'inspect', 'invalidate-sample', 'poll-pause', 'toggle-auto-refresh'])

// Monotonic request guard
let accessRequestSeq = 0

// Internal fallback agents/services when mounted standalone (e.g. ServiceDetailPage)
const ownAgents = ref([])
const ownAgentsError = ref('')
const ownServices = ref([])
const internalAgentId = ref('')

const lockedServiceId = computed(() => positiveIntString(props.serviceId || props.service?.id))
const normalizedInitialServiceId = computed(() => positiveIntString(props.initialServiceId))

const derivedServiceAgents = computed(() => {
  if (!props.service) return []
  const seen = new Set()
  const list = []
  const nodes = Array.isArray(props.service.nodes) ? props.service.nodes : []
  for (const node of nodes) {
    const id = String(node?.agent_id || '').trim()
    if (!id || seen.has(id)) continue
    seen.add(id)
    list.push({
      id,
      name: node.name || id,
      is_local: id === 'local',
      status: node.online === false ? 'offline' : 'online'
    })
  }
  const entryId = String(props.service.entry_agent_id || '').trim()
  if (entryId && !seen.has(entryId)) {
    seen.add(entryId)
    list.push({ id: entryId, name: entryId, is_local: entryId === 'local', status: 'online' })
  }
  return list
})

const parentOwnsAgents = computed(() => props.agents !== null)
// Every node is searchable through NodePicker unless the choice is limited
// to a service's own nodes.
const useNodePicker = computed(() => props.nodePicker || (!parentOwnsAgents.value && !derivedServiceAgents.value.length))

const effectiveAgents = computed(() => {
  if (parentOwnsAgents.value) return Array.isArray(props.agents) ? props.agents : []
  if (derivedServiceAgents.value.length) return derivedServiceAgents.value
  return ownAgents.value
})

const currentAgentId = computed(() => {
  if (parentOwnsAgents.value) return String(props.agentId || '')
  const agents = effectiveAgents.value
  const isValid = (id) => Boolean(id) && (useNodePicker.value || !agents.length || agents.some((a) => a.id === id))
  if (isValid(internalAgentId.value)) return internalAgentId.value
  const propAgent = String(props.agentId || '').trim()
  if (isValid(propAgent)) return propAgent
  const entryAgent = String(props.service?.entry_agent_id || '').trim()
  if (isValid(entryAgent)) return entryAgent
  if (derivedServiceAgents.value.length) {
    const preferred =
      derivedServiceAgents.value.find((a) => isAgentOnline(a)) ||
      derivedServiceAgents.value[0]
    return preferred?.id || ''
  }
  const preferred =
    ownAgents.value.find((a) => a.is_local) ||
    ownAgents.value.find((a) => isAgentOnline(a)) ||
    ownAgents.value[0]
  return preferred?.id || ''
})

const selectedAgent = computed(() => effectiveAgents.value.find((a) => a.id === currentAgentId.value) || null)
const showAgentSelector = computed(() => {
  if (props.lockAgent) return false
  if (parentOwnsAgents.value) return true
  if (lockedServiceId.value) return effectiveAgents.value.length > 1
  return true
})

const showServiceSelector = computed(() => !lockedServiceId.value && !props.hideServiceFilter)

// Service lookup map
const effectiveServicesList = computed(() => {
  if (Array.isArray(props.services)) return props.services
  if (props.service) return [props.service]
  return ownServices.value
})

const effectiveServiceMap = computed(() => {
  if (props.serviceMap instanceof Map) {
    if (props.service && lockedServiceId.value && !props.serviceMap.has(lockedServiceId.value)) {
      const merged = new Map(props.serviceMap)
      const built = buildServiceLookupMap([props.service])
      for (const [k, v] of built.entries()) merged.set(k, v)
      return merged
    }
    return props.serviceMap
  }
  return buildServiceLookupMap(effectiveServicesList.value)
})

// Access Logs state
const {
  filter: accessFilter,
  page: accessPage,
  pageSize: accessPageSize,
  originalTime, timeWindow, captureView, fixedWindow
} = useLogView(props, {
  protocol: '',
  statusClass: '',
  serviceId: normalizedInitialServiceId.value
})

const slowOnly = ref(Boolean(props.savedView?.slowOnly))
const responseOrder = ref(Boolean(props.savedView?.responseOrder))
const accessEntries = ref([])
const accessTruncated = ref(false)
const accessLogEnabled = ref(true)
const accessLoading = ref(false)
const accessError = ref('')
const accessOfflineNotice = ref('')

// Standalone drawer state
const localDrawerOpen = ref(false)
const localDrawerIndex = ref(-1)

const effectiveAgentsError = computed(() => props.agentsError || ownAgentsError.value)
const effectiveAccessError = computed(() => accessError.value || effectiveAgentsError.value)

const effectiveFilterServiceId = computed(() => lockedServiceId.value || String(accessFilter.serviceId || '').trim())

const hasAccessFilters = computed(() =>
  Boolean(
    (!lockedServiceId.value && accessFilter.protocol) ||
    slowOnly.value ||
    accessFilter.statusClass ||
    accessFilter.timeRange ||
    (accessFilter.timeRange === 'custom' && (accessFilter.since || accessFilter.until)) ||
    (!lockedServiceId.value && accessFilter.serviceId) ||
    accessFilter.q
  )
)

const serviceNodeOptions = computed(() =>
  effectiveAgents.value.map((item) => ({
    value: item.id,
    label: `${item.name || item.id} (${isAgentReachable(item) ? t('common.online') : t('common.offline')})`
  }))
)

const protocolOptions = computed(() => [
  { value: '', label: t('logs.allProtocols') },
  { value: 'http', label: t('logs.httpProtocol') },
  { value: 'l4', label: t('logs.l4Protocol') }
])

const sessionsOnly = computed(() => accessFilter.protocol === 'l4' ||
  effectiveServiceMap.value.get(effectiveFilterServiceId.value)?.protocolGroup === 'l4')

const quickStatusChips = [
  { value: '2xx', label: '2xx', tone: 'success' },
  { value: '3xx', label: '3xx', tone: 'neutral' },
  { value: '4xx', label: '4xx', tone: 'warning' },
  { value: '5xx', label: '5xx', tone: 'danger' },
]

const accessStatusPills = computed(() => [
  { key: 'all', value: '', label: t('logs.statusAll') },
  ...(sessionsOnly.value ? [] : quickStatusChips.map(({ value }) => ({ key: value, value, label: value }))),
  { key: 'errors', value: 'errors', label: t('logs.statusErrorsOnly') }
])

const accessChips = computed(() => {
  const chips = []
  if (!lockedServiceId.value && accessFilter.protocol) {
    const option = protocolOptions.value.find((item) => item.value === accessFilter.protocol)
    chips.push(logFilterChip(t, 'protocol', t('logs.protocolLabel'), option?.label || accessFilter.protocol))
  }
  // The page already identifies the linked service above the tabs.
  if (showServiceSelector.value && accessFilter.serviceId &&
    (props.manageDrawer || accessFilter.serviceId !== normalizedInitialServiceId.value)) {
    const option = accessServiceOptions.value.find((item) => item.value === accessFilter.serviceId)
    chips.push(logFilterChip(t, 'service', t('logs.serviceFilterLabel'), option?.label || `#${accessFilter.serviceId}`))
  }
  if (accessFilter.statusClass) {
    const pill = accessStatusPills.value.find((item) => item.value === accessFilter.statusClass)
    chips.push(logFilterChip(t, 'status', t('logs.statusLabel'), pill?.label || accessFilter.statusClass))
  }
  if (slowOnly.value) {
    chips.push(logFilterChip(t, 'slow', 'HTTP', t('logs.slowRequests')))
  }
  if (accessFilter.timeRange && (props.manageDrawer || !originalTime.value || !props.initialTime?.since)) {
    chips.push(logFilterChip(t, 'time', t('logs.timeRangeLabel'), logTimeLabel(t, accessFilter)))
  }
  return chips
})

// The server can filter by status class. Error and duration filters operate
// on the same loaded window, so their counts remain comparable.
const apiStatusClass = computed(() => accessFilter.statusClass === 'errors' ? '' : accessFilter.statusClass)
const sample = computed(() => accessSample(accessEntries.value))
const filteredAccessEntries = computed(() => {
  let entries = accessEntries.value
  if (accessFilter.statusClass === 'errors') entries = entries.filter(isAccessErrorEntry)
  if (slowOnly.value) entries = entries.filter(isSlowRequest)
  return responseOrder.value ? orderByResponseTime(entries) : entries
})

function durationLabel(entry) {
  if (entry.duration_ms == null) return ''
  const label = httpDuration(entry) == null ? t('logs.sessionDuration') : t('logs.detailFieldDuration')
  return label + ' · ' + entry.duration_ms + ' ms'
}

function toggleSlowOnly() {
  slowOnly.value = !slowOnly.value
  accessPage.value = 1
}

function toggleResponseOrder() {
  responseOrder.value = !responseOrder.value
  accessPage.value = 1
}

const accessTotalPages = computed(() => Math.max(1, Math.ceil(filteredAccessEntries.value.length / accessPageSize.value)))
const pagedAccessEntries = computed(() => {
  const start = (accessPage.value - 1) * accessPageSize.value
  return filteredAccessEntries.value.slice(start, start + accessPageSize.value)
})

// Explain why a row matched without exposing fields normally reserved
// for inspection (for example a client address).
const hiddenMatches = computed(() => {
  const matches = new Map()
  const term = accessFilter.q.trim().toLowerCase()
  if (!term) return matches
  const fields = {
    client_ip: 'logs.detailFieldClientIp',
    upstream: 'logs.detailFieldUpstream',
    user_agent: 'logs.detailFieldUserAgent',
    outcome: 'logs.detailFieldOutcome',
    service_id: 'logs.detailFieldService'
  }
  const contains = value => String(value ?? '').toLowerCase().includes(term)
  for (const entry of pagedAccessEntries.value) {
    if ([entry.method, formatAccessTarget(entry), entry.error, entry.status, resolveServiceName(entry)].some(contains)) continue
    const key = Object.keys(fields).find(field => contains(entry[field]))
    if (key) matches.set(entry, t('logs.matchField', { field: t(fields[key]) }))
  }
  return matches
})

const accessErrorCount = computed(() => accessEntries.value.filter(isAccessErrorEntry).length)

// Service name resolution & dropdown options
function resolveServiceRecord(entry) {
  const id = getEntryServiceId(entry)
  if (!id) return null
  return effectiveServiceMap.value.get(id) || null
}

function resolveServiceName(entry) {
  const record = resolveServiceRecord(entry)
  if (record?.name) return record.name
  if (lockedServiceId.value && props.service && getEntryServiceId(entry) === lockedServiceId.value) {
    return formatServiceLabel(props.service)
  }
  return ''
}

function serviceLinkTooltip(entry) {
  const id = getEntryServiceId(entry)
  const name = resolveServiceName(entry)
  if (name) return `${name} (#${id}) · ${t('logs.openServiceHint')}`
  return `#${id} · ${t('logs.openServiceHint')}`
}

const accessServiceOptions = computed(() => {
  const options = [{ value: '', label: t('logs.allServices') }]
  const seen = new Set()
  const protoFilter = accessFilter.protocol
  const agentId = currentAgentId.value

  for (const record of effectiveServiceMap.value.values()) {
    if (agentId && !serviceMatchesAgent(record.raw, agentId)) continue
    if (protoFilter && record.protocolGroup !== protoFilter) continue
    if (seen.has(record.id)) continue
    seen.add(record.id)
    options.push({
      value: record.id,
      label: record.name ? `#${record.id} · ${record.name}` : `#${record.id}`
    })
  }

  for (const entry of accessEntries.value) {
    const id = getEntryServiceId(entry)
    if (!id || seen.has(id)) continue
    seen.add(id)
    const name = resolveServiceName(entry)
    options.push({
      value: id,
      label: name ? `#${id} · ${name}` : `#${id}`
    })
  }

  const activeServiceId = String(accessFilter.serviceId || '').trim()
  if (activeServiceId && !seen.has(activeServiceId)) {
    const record = effectiveServiceMap.value.get(activeServiceId)
    options.push({
      value: activeServiceId,
      label: record?.name ? `#${activeServiceId} · ${record.name}` : `#${activeServiceId}`
    })
  }

  return options
})

const detailAgentName = computed(() => {
  if (selectedAgent.value) return selectedAgent.value.name || selectedAgent.value.id
  return currentAgentId.value || ''
})

const localDrawerEntry = computed(() => (
  localDrawerIndex.value >= 0 ? pagedAccessEntries.value[localDrawerIndex.value] || null : null
))

const localDrawerServiceLabel = computed(() => {
  if (!localDrawerEntry.value) return ''
  return resolveServiceName(localDrawerEntry.value)
})

watch(localDrawerOpen, (open) => {
  if (!open) localDrawerIndex.value = -1
})

watch(pagedAccessEntries, (list) => {
  if (!localDrawerOpen.value) return
  if (!list.length) {
    localDrawerOpen.value = false
    localDrawerIndex.value = -1
  } else if (localDrawerIndex.value >= list.length) {
    localDrawerIndex.value = list.length - 1
  }
})

function stepLocalDrawer(delta) {
  const next = localDrawerIndex.value + delta
  if (next >= 0 && next < pagedAccessEntries.value.length) {
    localDrawerIndex.value = next
  }
}

// Actions & Event handlers
const moreItems = computed(() => autoRefreshItems(t, props.autoRefresh, !currentAgentId.value))

function selectMore() {
  emit('toggle-auto-refresh')
}

const serviceLinkNode = computed(() => (
  fixedWindow.value.since || currentAgentId.value === props.linkedAgentId ? currentAgentId.value : ''
))

function handleServiceLinkClick(event, serviceId) {
  navigateToService(router, event, serviceId, fixedWindow.value, serviceLinkNode.value)
}

function inspectRow(event, entry, idx) {
  if (shouldInspectRow(event)) handleInspect(entry, idx)
}

function handleInspect(entry, idx = -1) {
  const resolvedIdx = idx >= 0 ? idx : pagedAccessEntries.value.indexOf(entry)
  const serviceLabel = resolveServiceName(entry)
  if (props.manageDrawer) {
    localDrawerIndex.value = resolvedIdx >= 0 ? resolvedIdx : 0
    localDrawerOpen.value = true
  } else {
    emit('inspect', {
      kind: 'access',
      entry,
      index: resolvedIdx,
      entries: pagedAccessEntries.value,
      serviceLabel,
      agentName: detailAgentName.value,
      resolveServiceLabel: (item) => resolveServiceName(item)
    })
  }
}

function handleAgentChange(nextId) {
  const val = String(nextId || '')
  if (!lockedServiceId.value) {
    accessFilter.serviceId = ''
  }
  if (parentOwnsAgents.value) {
    emit('update:agentId', val)
  } else {
    internalAgentId.value = val
    if (useNodePicker.value && val && !ownAgents.value.some((a) => a.id === val)) resolveOwnNode(val)
  }
}

// Standalone with NodePicker: resolve the picked node's name and status.
let ownNodeRequest = 0
async function resolveOwnNode(id) {
  const request = ++ownNodeRequest
  try {
    const rows = await fetchLogNodes(panelApi, [id], { queryClient: logQueryClient })
    if (request === ownNodeRequest && rows.length) ownAgents.value = [...ownAgents.value.filter((a) => a.id !== id), ...rows]
  } catch {
    // The picker still works; only the status pill is missing.
  }
}

function handleAccessProtocolChange(nextVal) {
  const nextProto = String(nextVal || '')
  if (accessFilter.protocol !== nextProto) {
    slowOnly.value = false
    responseOrder.value = false
    accessFilter.protocol = nextProto
    if (!lockedServiceId.value && !normalizedInitialServiceId.value) {
      accessFilter.serviceId = ''
    }
  }
  loadAccessLogs()
}

function handleAccessServiceChange(nextVal) {
  accessFilter.serviceId = String(nextVal || '')
  loadAccessLogs()
}

function selectAccessStatus(nextVal) {
  accessFilter.statusClass = nextVal
  accessPage.value = 1
  loadAccessLogs()
}

function selectAccessTimeRange(timeRange, since = '', until = '') {
  Object.assign(accessFilter, { timeRange, since, until })
  loadAccessLogs()
}

let searchTimer = null

function clearSearchTimer() {
  if (searchTimer !== null) {
    clearTimeout(searchTimer)
    searchTimer = null
  }
}

// Keyword search applies after a short pause (or immediately when cleared).
function handleAccessSearch(value) {
  accessFilter.q = String(value || '').trim() ? String(value) : ''
  clearSearchTimer()
  if (!accessFilter.q) {
    loadAccessLogs()
    return
  }
  searchTimer = setTimeout(() => {
    searchTimer = null
    loadAccessLogs()
  }, 400)
}

function removeAccessChip(key) {
  if (key === 'slow') {
    if (slowOnly.value) toggleSlowOnly()
  } else if (key === 'protocol') {
    handleAccessProtocolChange('')
  } else if (key === 'service') {
    handleAccessServiceChange('')
  } else if (key === 'status') {
    selectAccessStatus('')
  } else if (key === 'time') {
    selectAccessTimeRange('')
  }
}

function handleAccessPageSizeChange(val) {
  accessPageSize.value = Number(val) || 50
  accessPage.value = 1
}

function resetAccessFilters() {
  slowOnly.value = false
  responseOrder.value = false
  accessFilter.protocol = ''
  accessFilter.statusClass = ''
  accessFilter.timeRange = ''
  accessFilter.since = ''
  accessFilter.until = ''
  if (!lockedServiceId.value) {
    accessFilter.serviceId = normalizedInitialServiceId.value
  }
  accessFilter.q = ''
  accessPage.value = 1
  loadAccessLogs()
}

async function handleRetry() {
  if (props.agentsError && parentOwnsAgents.value) {
    emit('retry-agents')
    return
  }
  if (!parentOwnsAgents.value && !currentAgentId.value) {
    await ensureStandaloneContext()
    if (currentAgentId.value) return
  }
  loadAccessLogs()
}

// Mounted alone (no agents, no service): open on the preferred node through
// /agents/options (no full node or service list; services show as #id).
async function ensureStandaloneContext() {
  if (!parentOwnsAgents.value && !currentAgentId.value && !derivedServiceAgents.value.length) {
    ownAgentsError.value = ''
    try {
      const preferred = await resolvePreferredLogNode(panelApi, { queryClient: logQueryClient })
      ownAgents.value = preferred ? [preferred] : []
    } catch (err) {
      ownAgentsError.value = err?.serverMessage || err?.message || t('logs.errorLoadAgents')
    }
  }
}

function retryOffline() {
  if (parentOwnsAgents.value && props.nodePicker && selectedAgent.value && !isAgentReachable(selectedAgent.value)) {
    emit('retry-agents', currentAgentId.value)
    return
  }
  loadAccessLogs({ retry: true })
}

const updatedAt = ref(0)
function clearSample() {
  emit('invalidate-sample')
  updatedAt.value = 0
  accessEntries.value = []
  accessTruncated.value = false
}

let lastQuery = ''
async function loadAccessLogs({ fromPoll = false, retry = false } = {}) {
  if (fromPoll && (searchTimer !== null || props.resolving)) return
  clearSearchTimer()
  const seq = ++accessRequestSeq
  // Port sessions have outcomes, but no HTTP class or response latency.
  if (sessionsOnly.value) {
    if (apiStatusClass.value) accessFilter.statusClass = ''
    slowOnly.value = false
    responseOrder.value = false
  }
  // Previous results are only useful while refreshing the same target and filters.
  const query = JSON.stringify([currentAgentId.value, lockedServiceId.value, accessFilter])
  if (query !== lastQuery) {
    clearSample()
    if (lastQuery) accessPage.value = 1
    lastQuery = query
  }
  accessLoading.value = true
  accessError.value = ''
  accessOfflineNotice.value = ''
  accessLogEnabled.value = true

  if (!currentAgentId.value) {
    clearSample()
    accessLoading.value = false
    if (effectiveAgentsError.value) emit('poll-pause')
    return
  }

  const selected = selectedAgent.value
  if (!retry && selected && !isAgentReachable(selected)) {
    clearSample()
    accessOfflineNotice.value = t('logs.errorAgentOfflineDetail', { name: selected.name || selected.id })
    accessLoading.value = false
    emit('poll-pause')
    return
  }

  try {
    const { since, until } = timeWindow()
    const serviceId = effectiveFilterServiceId.value
    const res = await logsApi.fetchAgentAccessLogs(currentAgentId.value, {
      protocol: lockedServiceId.value ? '' : accessFilter.protocol,
      status_class: apiStatusClass.value,
      service_id: serviceId,
      q: String(accessFilter.q || '').trim(),
      since,
      until,
      limit: LOG_WINDOW_LIMIT
    })
    if (seq !== accessRequestSeq) return
    checkLogResponse(res, {
      agentId: currentAgentId.value, ...fixedWindow.value,
      matches: serviceId ? entry => getEntryServiceId(entry) === serviceId : null
    })
    updatedAt.value = Date.now()
    accessEntries.value = Array.isArray(res?.entries) ? res.entries : []
    accessTruncated.value = Boolean(res?.truncated)
    if (accessPage.value > accessTotalPages.value) accessPage.value = accessTotalPages.value
    accessLogEnabled.value = res?.enabled !== false
  } catch (err) {
    if (seq !== accessRequestSeq) return
    if (err?.agent_offline || err?.code === 'agent_offline' || err?.response?.status === 503) {
      accessOfflineNotice.value = err?.serverMessage || t('logs.errorAgentOfflineFallback')
    } else {
      const failure = queryFailure(err, t, 'logs.errorQueryAccess')
      if (failure.discard) clearSample()
      accessError.value = failure.message
    }
    emit('poll-pause')
  } finally {
    if (seq === accessRequestSeq) {
      accessLoading.value = false
    }
  }
}

watch(
  lockedServiceId,
  () => {
    internalAgentId.value = ''
  },
  { flush: 'sync' }
)

watch(
  () => [currentAgentId.value, lockedServiceId.value, normalizedInitialServiceId.value],
  ([nextAgent, nextLockedService, nextInitialService], [prevAgent, prevLockedService, prevInitialService]) => {
    if (
      internalAgentId.value &&
      effectiveAgents.value.length > 0 &&
      !effectiveAgents.value.some((a) => a.id === internalAgentId.value)
    ) {
      internalAgentId.value = ''
    }

    const agentChanged = nextAgent !== prevAgent
    const lockedServiceChanged = nextLockedService !== prevLockedService
    const initialServiceChanged = nextInitialService !== prevInitialService

    if (!nextLockedService) {
      if (initialServiceChanged) {
        accessFilter.serviceId = nextInitialService
      } else if (prevAgent && agentChanged) {
        const activeId = String(accessFilter.serviceId || '').trim()
        const keepExplicitInitial = Boolean(nextInitialService) && activeId === nextInitialService
        if (!keepExplicitInitial) {
          accessFilter.serviceId = ''
        }
      }
    }

    if (agentChanged || lockedServiceChanged || (!nextLockedService && initialServiceChanged)) {
      if (prevAgent || lockedServiceChanged) {
        slowOnly.value = false
        responseOrder.value = false
      }
      localDrawerOpen.value = false
      loadAccessLogs()
    }
  }
)

onMounted(async () => {
  if (!parentOwnsAgents.value) {
    const hadAgent = Boolean(currentAgentId.value)
    await ensureStandaloneContext()
    if (hadAgent && currentAgentId.value) {
      loadAccessLogs()
    } else if (!currentAgentId.value && effectiveAgentsError.value) {
      emit('poll-pause')
    }
    return
  }
  if (currentAgentId.value) {
    loadAccessLogs()
  }
})

onBeforeUnmount(() => {
  accessRequestSeq++
  clearSearchTimer()
})

defineExpose({
  originalTime,
  serviceLinkNode,
  keyword: computed(() => accessFilter.q.trim()),
  captureView: () => ({ ...captureView(), slowOnly: slowOnly.value, responseOrder: responseOrder.value }),
  pollBlocked: computed(() => toolbar.value?.isOpen),
  refresh: loadAccessLogs,
  resetFilters: resetAccessFilters,
  loading: accessLoading
})
</script>

<style scoped src="./logsPanel.css"></style>
