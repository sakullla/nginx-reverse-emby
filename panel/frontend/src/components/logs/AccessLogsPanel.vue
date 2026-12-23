<template>
  <section
    class="logs-panel"
    :class="{ 'logs-panel--embedded': embedded }"
    data-testid="logs-panel-access"
  >
    <!-- Filter Toolbar -->
    <FilterToolbar
      class="logs-filter-toolbar"
      :search="accessFilter.q"
      :search-placeholder="t('logs.accessKeywordPlaceholder')"
      :search-label="t('logs.keywordLabel')"
      :chips="accessChips"
      :filter-title="t('logs.filtersTitle')"
      @update:search="handleAccessSearch"
      @remove-chip="removeAccessChip"
      @clear-all="resetAccessFilters"
    >
      <template #filters>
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

        <div class="logs-pill-group" role="group" :aria-label="t('logs.statusLabel')" data-testid="access-filter-status">
          <span class="logs-pill-group__label">{{ t('logs.statusLabel') }}</span>
          <div class="logs-pill-group__items">
            <button
              v-for="pill in accessStatusPills"
              :key="pill.key"
              type="button"
              class="logs-pill"
              :class="[
                pill.tone ? `logs-pill--${pill.tone}` : null,
                { 'logs-pill--active': accessFilter.statusClass === pill.value }
              ]"
              :aria-pressed="accessFilter.statusClass === pill.value ? 'true' : 'false'"
              :data-testid="`access-status-pill-${pill.key}`"
              @click="selectAccessStatus(pill.value)"
            >
              {{ pill.label }}
            </button>
          </div>
        </div>

        <div class="logs-pill-group" role="group" :aria-label="t('logs.timeRangeLabel')" data-testid="access-filter-time-range">
          <span class="logs-pill-group__label">{{ t('logs.timeRangeLabel') }}</span>
          <div class="logs-pill-group__items">
            <button
              v-for="pill in timeRangePills"
              :key="pill.key"
              type="button"
              class="logs-pill"
              :class="{ 'logs-pill--active': accessFilter.timeRange === pill.value }"
              :aria-pressed="accessFilter.timeRange === pill.value ? 'true' : 'false'"
              :data-testid="`access-time-pill-${pill.key}`"
              @click="selectAccessTimeRange(pill.value)"
            >
              {{ pill.label }}
            </button>
          </div>
        </div>

        <form v-if="accessFilter.timeRange === 'custom'" class="logs-custom-time" @submit.prevent="loadAccessLogs()">
          <label class="logs-filter-field">
            <span class="logs-field__label">{{ t('logs.startTime') }}</span>
            <input
              v-model="accessFilter.since"
              type="datetime-local"
              class="logs-text-input"
              data-testid="access-filter-since"
            />
          </label>
          <label class="logs-filter-field">
            <span class="logs-field__label">{{ t('logs.endTime') }}</span>
            <input
              v-model="accessFilter.until"
              type="datetime-local"
              class="logs-text-input"
              data-testid="access-filter-until"
            />
          </label>
          <BaseButton type="submit" variant="secondary" size="sm" :disabled="accessLoading">
            {{ t('logs.applyCustomTime') }}
          </BaseButton>
        </form>
      </template>

      <template #actions>
        <div v-if="showAgentSelector" class="logs-agent-select">
          <NodePicker
            v-if="useNodePicker"
            class="logs-agent-select__picker"
            kind="logs_node"
            :model-value="currentAgentId"
            :aria-label="t('logs.agentLabel')"
            :placeholder="t('logs.pickNode')"
            :clearable="false"
            :disabled="lockAgent"
            data-testid="access-filter-agent"
            @update:model-value="handleAgentChange"
          />
          <!-- A service's own nodes (Service detail): a short, fixed list. -->
          <BaseSelect
            v-else
            :model-value="currentAgentId"
            :options="serviceNodeOptions"
            :aria-label="t('logs.agentLabel')"
            :placeholder="t('logs.noAgents')"
            :disabled="!effectiveAgents.length || lockAgent"
            size="md"
            data-testid="access-filter-agent"
            @update:model-value="handleAgentChange"
          />
          <StatusPill
            v-if="selectedAgent"
            :status="selectedAgentOnline ? 'online' : 'offline'"
            :label="selectedAgentOnline ? t('common.online') : t('common.offline')"
            size="sm"
            data-testid="access-agent-status"
          />
        </div>
        <BaseButton
          v-if="hasAccessFilters"
          type="button"
          variant="ghost"
          :disabled="accessLoading"
          data-testid="access-reset-filters-btn"
          @click="resetAccessFilters"
        >
          {{ t('logs.resetFilters') }}
        </BaseButton>
        <BaseButton
          type="button"
          variant="secondary"
          :loading="accessLoading"
          :aria-label="t('common.refresh')"
          :title="t('common.refresh')"
          data-testid="access-refresh-btn"
          @click="loadAccessLogs()"
        >
          <span class="i-ph-arrow-clockwise" aria-hidden="true"></span>
        </BaseButton>
      </template>
    </FilterToolbar>

    <!-- Summary Metrics -->
    <dl class="logs-metrics" data-testid="logs-metrics-strip">
      <div class="logs-metric">
        <dt class="logs-metric__label">{{ t('logs.metricTotal') }}</dt>
        <dd class="logs-metric__value logs-mono">{{ filteredAccessEntries.length }}</dd>
      </div>
      <div class="logs-metric" :class="{ 'logs-metric--danger': accessErrorCount > 0 }">
        <dt class="logs-metric__label">{{ t('logs.metricErrors') }}</dt>
        <dd class="logs-metric__value logs-mono">{{ accessErrorCount }}</dd>
      </div>
      <div class="logs-metric">
        <dt class="logs-metric__label">{{ t('logs.metricAvgLatency') }}</dt>
        <dd class="logs-metric__value logs-mono">{{ accessAvgLatencyLabel }}</dd>
      </div>
      <div class="logs-metric">
        <dt class="logs-metric__label">{{ t('logs.metricTraffic') }}</dt>
        <dd class="logs-metric__value logs-mono">{{ accessTrafficSummary }}</dd>
      </div>
    </dl>

    <p v-if="accessEntries.length" class="logs-window-hint" data-testid="access-window-hint">
      {{ t('logs.windowHint', { count: LOG_WINDOW_LIMIT }) }}
    </p>

    <!-- Access Status Banners -->
    <BaseCallout
      v-if="accessOfflineNotice"
      tone="warning"
      live
      compact
      data-testid="logs-agent-offline"
    >
      <strong>{{ t('logs.offlinePrefix') }}</strong>{{ accessOfflineNotice }}
    </BaseCallout>

    <BaseCallout
      v-else-if="effectiveAccessError"
      tone="danger"
      live
      compact
      data-testid="logs-access-error"
    >
      <span>{{ effectiveAccessError }}</span>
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
      <strong>{{ t('logs.accessDisabledTitle') }}</strong>{{ t('logs.accessDisabledDesc') }}
    </BaseCallout>

    <BaseCallout
      v-if="accessTruncated && filteredAccessEntries.length > 0"
      tone="info"
      live
      compact
    >
      {{ t('logs.truncatedHint', { count: accessEntries.length }) }}
    </BaseCallout>

    <!-- Desktop Table -->
    <div class="logs-table-wrap">
      <table class="logs-table logs-table--access" data-testid="access-logs-table">
        <colgroup>
          <col class="logs-col--access-time" />
          <col class="logs-col--access-service" />
          <col class="logs-col--access-target" />
          <col class="logs-col--access-status" />
          <col class="logs-col--access-duration" />
          <col class="logs-col--access-traffic" />
        </colgroup>
        <thead>
          <tr>
            <th>{{ t('logs.colTimeClient') }}</th>
            <th>{{ t('logs.colProtoService') }}</th>
            <th>{{ t('logs.colRequestTarget') }}</th>
            <th>{{ t('logs.statusLabel') }}</th>
            <th>{{ t('logs.colDuration') }}</th>
            <th>{{ t('logs.colTraffic') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-if="accessLoading && !pagedAccessEntries.length">
            <td colspan="6" class="logs-empty">{{ t('logs.loadingLogs') }}</td>
          </tr>
          <tr v-else-if="!accessLoading && !pagedAccessEntries.length">
            <td colspan="6" class="logs-empty">
              <div class="logs-empty-state">
                <span class="logs-empty-state__icon" aria-hidden="true">
                  <span :class="hasAccessFilters ? 'i-ph-magnifying-glass' : 'i-ph-globe'"></span>
                </span>
                <span class="logs-empty-state__title">{{ hasAccessFilters ? t('logs.emptyAccessFiltered') : t('logs.emptyAccess') }}</span>
                <p class="logs-empty-state__hint">{{ hasAccessFilters ? t('logs.emptyFilteredHint') : t('logs.emptyAccessHint') }}</p>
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
            tabindex="0"
            :title="t('logs.inspectHint')"
            data-testid="access-log-row"
            @click="handleInspect(entry)"
            @keydown.enter="handleRowKeydown($event, entry)"
            @keydown.space="handleRowKeydown($event, entry)"
          >
            <td class="logs-time-stack">
              <div class="logs-mono logs-time-cell logs-ellipsis" :title="formatLogTime(entry.timestamp, locale)">
                {{ formatLogTime(entry.timestamp, locale) }}
              </div>
              <div class="logs-mono logs-subtext logs-ellipsis" :title="entry.client_ip || ''">
                {{ entry.client_ip || '—' }}
              </div>
            </td>
            <td class="logs-service-cell">
              <div class="logs-service-top">
                <BaseBadge tone="neutral" size="sm" mono>
                  {{ (entry.protocol || 'http').toUpperCase() }}
                </BaseBadge>
                <span v-if="getEntryServiceId(entry)" class="logs-service-id logs-mono">
                  #{{ getEntryServiceId(entry) }}
                </span>
                <span v-else class="logs-muted logs-mono">—</span>
              </div>
              <a
                v-if="getEntryServiceId(entry) && !lockedServiceId"
                class="logs-service-link"
                :href="resolveServiceHref(router, getEntryServiceId(entry))"
                :title="serviceLinkTooltip(entry)"
                data-testid="access-service-link"
                @click="handleServiceLinkClick($event, getEntryServiceId(entry))"
              >
                <span class="logs-service-link__name">{{ resolveServiceName(entry) || t('logs.serviceUnknown', { id: getEntryServiceId(entry) }) }}</span>
              </a>
              <div
                v-else-if="getEntryServiceId(entry) && resolveServiceName(entry)"
                class="logs-subtext logs-ellipsis"
                :title="serviceLinkTooltip(entry)"
              >
                {{ resolveServiceName(entry) }}
              </div>
            </td>
            <td class="logs-target">
              <div class="logs-target__main">
                <span v-if="entry.method" class="logs-method" :class="methodClass(entry.method)">
                  {{ entry.method }}
                </span>
                <span class="logs-mono logs-target__text" :title="formatAccessTarget(entry)">
                  {{ formatAccessTarget(entry) }}
                </span>
              </div>
              <div
                v-if="entry.upstream"
                class="logs-mono logs-target__upstream logs-ellipsis"
                :title="entry.upstream"
              >
                → {{ entry.upstream }}
              </div>
              <div v-if="entry.error" class="logs-target__err" :title="entry.error">{{ entry.error }}</div>
            </td>
            <td class="logs-nowrap">
              <BaseBadge :tone="accessStatusTone(entry)" size="sm" mono>
                {{ entry.status ? `${entry.status}` : (entry.outcome || 'ok') }}
              </BaseBadge>
            </td>
            <td class="logs-mono logs-nowrap logs-ellipsis" :class="latencyClass(entry.duration_ms)">
              {{ entry.duration_ms != null ? `${entry.duration_ms} ms` : '—' }}
            </td>
            <td class="logs-mono logs-traffic-cell">
              <template v-if="entry.bytes_in || entry.bytes_out">
                <div class="logs-traffic-line logs-ellipsis">↓ {{ formatBytes(entry.bytes_in || 0) }}</div>
                <div class="logs-traffic-line logs-subtext logs-ellipsis">↑ {{ formatBytes(entry.bytes_out || 0) }}</div>
              </template>
              <span v-else class="logs-muted">—</span>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <!-- Mobile Card List -->
    <div class="logs-card-list" data-testid="access-logs-cards">
      <div v-if="accessLoading && !pagedAccessEntries.length" class="logs-empty-card">
        {{ t('logs.loadingLogs') }}
      </div>
      <div v-else-if="!accessLoading && !pagedAccessEntries.length" class="logs-empty-card">
        <div class="logs-empty-state">
          <span class="logs-empty-state__icon" aria-hidden="true">
            <span :class="hasAccessFilters ? 'i-ph-magnifying-glass' : 'i-ph-globe'"></span>
          </span>
          <span class="logs-empty-state__title">{{ hasAccessFilters ? t('logs.emptyAccessFiltered') : t('logs.emptyAccess') }}</span>
          <p class="logs-empty-state__hint">{{ hasAccessFilters ? t('logs.emptyFilteredHint') : t('logs.emptyAccessHint') }}</p>
          <BaseButton
            v-if="hasAccessFilters"
            type="button"
            variant="secondary"
            size="sm"
            data-testid="access-card-empty-clear-filters-btn"
            @click="resetAccessFilters"
          >
            {{ t('logs.clearFiltersBtn') }}
          </BaseButton>
        </div>
      </div>
      <article
        v-for="(entry, idx) in pagedAccessEntries"
        :key="`card-${entry.timestamp}-${idx}`"
        class="logs-card"
        tabindex="0"
        data-testid="access-log-card"
        @click="handleInspect(entry)"
        @keydown.enter="handleRowKeydown($event, entry)"
        @keydown.space="handleRowKeydown($event, entry)"
      >
        <div class="logs-card__top">
          <div class="logs-card__badges">
            <BaseBadge :tone="accessStatusTone(entry)" size="sm" mono>
              {{ entry.status ? `${entry.status}` : (entry.outcome || 'ok') }}
            </BaseBadge>
            <span v-if="entry.method" class="logs-method" :class="methodClass(entry.method)">
              {{ entry.method }}
            </span>
            <BaseBadge tone="neutral" size="sm" mono>
              {{ (entry.protocol || 'http').toUpperCase() }}
            </BaseBadge>
          </div>
          <span class="logs-mono logs-card__time">{{ formatLogTime(entry.timestamp, locale) }}</span>
        </div>
        <div class="logs-card__main logs-mono">{{ formatAccessTarget(entry) }}</div>
        <div v-if="entry.upstream" class="logs-card__upstream logs-mono">→ {{ entry.upstream }}</div>
        <div v-if="entry.error" class="logs-target__err">{{ entry.error }}</div>
        <div class="logs-card__meta">
          <a
            v-if="getEntryServiceId(entry) && !lockedServiceId"
            class="logs-service-link"
            :href="resolveServiceHref(router, getEntryServiceId(entry))"
            :title="serviceLinkTooltip(entry)"
            data-testid="access-card-service-link"
            @click="handleServiceLinkClick($event, getEntryServiceId(entry))"
          >
            <span class="logs-service-link__name">
              {{ resolveServiceName(entry) ? `${resolveServiceName(entry)} (#${getEntryServiceId(entry)})` : `#${getEntryServiceId(entry)}` }}
            </span>
          </a>
          <span v-else-if="getEntryServiceId(entry)">
            {{ resolveServiceName(entry) ? `${resolveServiceName(entry)} (#${getEntryServiceId(entry)})` : `#${getEntryServiceId(entry)}` }}
          </span>
          <span v-if="entry.client_ip" class="logs-mono">{{ entry.client_ip }}</span>
          <span v-if="entry.duration_ms != null" class="logs-mono" :class="latencyClass(entry.duration_ms)">
            {{ entry.duration_ms }} ms
          </span>
          <span v-if="entry.bytes_in || entry.bytes_out" class="logs-mono">
            {{ formatBytePair(entry.bytes_in, entry.bytes_out) }}
          </span>
        </div>
      </article>
    </div>

    <!-- Access Pagination -->
    <div v-if="filteredAccessEntries.length > 0" class="logs-pagination" data-testid="access-pagination">
      <span class="logs-pagination__info">
        {{ t('logs.paginationSummary', { total: filteredAccessEntries.length, page: accessPage, totalPages: accessTotalPages }) }}
      </span>
      <div class="logs-pagination__controls">
        <div class="logs-pagination__size">
          <span>{{ t('logs.pageSizeLabel') }}</span>
          <BaseSelect
            :model-value="accessPageSize"
            :options="CLIENT_PAGE_SIZE_OPTIONS"
            size="sm"
            :aria-label="t('logs.pageSizeLabel')"
            :placeholder="String(accessPageSize)"
            data-testid="access-page-size"
            @update:model-value="handleAccessPageSizeChange"
          />
        </div>
        <BaseButton variant="secondary" size="sm" :disabled="accessPage <= 1" data-testid="access-first-btn" @click="accessPage = 1">
          {{ t('logs.firstPage') }}
        </BaseButton>
        <BaseButton variant="secondary" size="sm" :disabled="accessPage <= 1" data-testid="access-prev-btn" @click="accessPage = Math.max(1, accessPage - 1)">
          {{ t('logs.prevPage') }}
        </BaseButton>
        <BaseButton variant="secondary" size="sm" :disabled="accessPage >= accessTotalPages" data-testid="access-next-btn" @click="accessPage = Math.min(accessTotalPages, accessPage + 1)">
          {{ t('logs.nextPage') }}
        </BaseButton>
        <BaseButton variant="secondary" size="sm" :disabled="accessPage >= accessTotalPages" data-testid="access-last-btn" @click="accessPage = accessTotalPages">
          {{ t('logs.lastPage') }}
        </BaseButton>
      </div>
    </div>

    <!-- Built-in Drawer for standalone / embedded consumers (e.g., ServiceDetailPage) -->
    <LogDetailDrawer
      v-if="manageDrawer"
      v-model="localDrawerOpen"
      kind="access"
      :entry="localDrawerEntry"
      :service-label="localDrawerServiceLabel"
      :agent-name="detailAgentName"
    />
  </section>
</template>

<script setup>
import { localLogTime, serviceTimeContext } from '../service/detail/serviceContext.js'
import { computed, inject, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import BaseBadge from '../base/BaseBadge.vue'
import BaseButton from '../base/BaseButton.vue'
import BaseCallout from '../base/BaseCallout.vue'
import BaseSelect from '../base/BaseSelect.vue'
import NodePicker from '../pickers/NodePicker.vue'
import FilterToolbar from '../base/FilterToolbar.vue'
import StatusPill from '../base/StatusPill.vue'
import LogDetailDrawer from './LogDetailDrawer.vue'
import * as panelApi from '../../api'
import * as logsApi from '../../api/logs'
import { useI18n } from '../../i18n'
import {
  CLIENT_PAGE_SIZE_OPTIONS,
  accessStatusTone,
  buildServiceLookupMap,
  formatAccessTarget,
  formatBytePair,
  formatBytes,
  formatLogTime,
  formatServiceLabel,
  getEntryServiceId,
  isAccessErrorEntry,
  isAgentOnline,
  isAgentReachable,
  isInteractiveEventTarget,
  latencyClass,
  logFilterChip,
  methodClass,
  navigateToService,
  positiveIntString,
  resolveServiceHref,
  resolveTimeWindow,
  LOG_WINDOW_LIMIT,
  fetchLogNodes,
  resolvePreferredLogNode,
  serviceMatchesAgent
} from './logHelpers.js'

const { locale, t } = useI18n()
// Node lookups share the query cache with the NodePicker chip.
const logQueryClient = inject('VUE_QUERY_CLIENT', null)
const router = useRouter()

const props = defineProps({
  // Lock access logs to a single service (used by Service Detail → Logs tab).
  serviceId: { type: [String, Number], default: '' },
  // Optional service view for embedded Service Detail usage.
  service: { type: Object, default: null },
  // Agent list owned by parent (null means component can derive from service or fetch itself).
  agents: { type: Array, default: null },
  agentsError: { type: String, default: '' },
  // Controlled or initial agent ID.
  agentId: { type: String, default: '' },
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
  // When true, manages its own LogDetailDrawer; LogsPage passes false to share one drawer.
  manageDrawer: { type: Boolean, default: true },
  // Allow parent to pass an initial service_id filter (e.g. from URL query).
  initialTime: { type: Object, default: () => ({}) },
  initialServiceId: { type: [String, Number], default: '' }
})

const emit = defineEmits(['update:agentId', 'retry-agents', 'inspect', 'poll-pause'])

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
const selectedAgentOnline = computed(() => {
  if (!selectedAgent.value) return true
  return isAgentReachable(selectedAgent.value)
})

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
const initialWindow = serviceTimeContext(props.initialTime)
const accessFilter = reactive({
  protocol: '',
  statusClass: '',
  timeRange: initialWindow.since ? 'custom' : '',
  since: localLogTime(initialWindow.since),
  until: localLogTime(initialWindow.until),
  serviceId: normalizedInitialServiceId.value,
  q: ''
})

const accessEntries = ref([])
const accessTruncated = ref(false)
const accessPage = ref(1)
const accessPageSize = ref(50)
const accessLogEnabled = ref(true)
const accessLoading = ref(false)
const accessError = ref('')
const accessOfflineNotice = ref('')

// Standalone drawer state
const localDrawerOpen = ref(false)
const localDrawerEntry = ref(null)

const effectiveAgentsError = computed(() => props.agentsError || ownAgentsError.value)
const effectiveAccessError = computed(() => accessError.value || effectiveAgentsError.value)

const effectiveFilterServiceId = computed(() => lockedServiceId.value || String(accessFilter.serviceId || '').trim())

const hasAccessFilters = computed(() =>
  Boolean(
    (!lockedServiceId.value && accessFilter.protocol) ||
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

const accessStatusPills = computed(() => [
  { key: 'all', value: '', label: t('logs.statusAll') },
  { key: '2xx', value: '2xx', label: '2xx', tone: 'success' },
  { key: '3xx', value: '3xx', label: '3xx', tone: 'primary' },
  { key: '4xx', value: '4xx', label: '4xx', tone: 'warning' },
  { key: '5xx', value: '5xx', label: '5xx', tone: 'danger' },
  { key: 'errors', value: 'errors', label: t('logs.statusErrorsOnly'), tone: 'danger' }
])

const timeRangePills = computed(() => [
  { key: 'all', value: '', label: t('logs.timeShortAll') },
  { key: '15m', value: '15m', label: t('logs.timeShort15m') },
  { key: '1h', value: '1h', label: t('logs.timeShort1h') },
  { key: '6h', value: '6h', label: t('logs.timeShort6h') },
  { key: '24h', value: '24h', label: t('logs.timeShort24h') },
  { key: 'custom', value: 'custom', label: t('logs.timeShortCustom') }
])

const accessChips = computed(() => {
  const chips = []
  if (!lockedServiceId.value && accessFilter.protocol) {
    const option = protocolOptions.value.find((item) => item.value === accessFilter.protocol)
    chips.push(logFilterChip(t, 'protocol', t('logs.protocolLabel'), option?.label || accessFilter.protocol))
  }
  if (showServiceSelector.value && accessFilter.serviceId) {
    const option = accessServiceOptions.value.find((item) => item.value === accessFilter.serviceId)
    chips.push(logFilterChip(t, 'service', t('logs.serviceFilterLabel'), option?.label || `#${accessFilter.serviceId}`))
  }
  if (accessFilter.statusClass) {
    const pill = accessStatusPills.value.find((item) => item.value === accessFilter.statusClass)
    chips.push(logFilterChip(t, 'status', t('logs.statusLabel'), pill?.label || accessFilter.statusClass))
  }
  if (accessFilter.timeRange) {
    const pill = timeRangePills.value.find((item) => item.value === accessFilter.timeRange)
    chips.push(logFilterChip(t, 'time', t('logs.timeRangeLabel'), pill?.label || accessFilter.timeRange))
  }
  return chips
})

// Computed slices & metrics
const filteredAccessEntries = computed(() => {
  if (accessFilter.statusClass === 'errors') {
    return accessEntries.value.filter(isAccessErrorEntry)
  }
  return accessEntries.value
})

const accessTotalPages = computed(() => Math.max(1, Math.ceil(filteredAccessEntries.value.length / accessPageSize.value)))
const pagedAccessEntries = computed(() => {
  const start = (accessPage.value - 1) * accessPageSize.value
  return filteredAccessEntries.value.slice(start, start + accessPageSize.value)
})

const accessErrorCount = computed(() => filteredAccessEntries.value.filter(isAccessErrorEntry).length)

const accessAvgLatencyLabel = computed(() => {
  const durations = filteredAccessEntries.value
    .map((e) => Number(e?.duration_ms))
    .filter((n) => Number.isFinite(n) && n >= 0)
  if (!durations.length) return '—'
  const avg = Math.round(durations.reduce((acc, n) => acc + n, 0) / durations.length)
  return `${avg} ms`
})

const accessTrafficSummary = computed(() => {
  if (!filteredAccessEntries.value.length) return '—'
  let totalIn = 0
  let totalOut = 0
  for (const e of filteredAccessEntries.value) {
    totalIn += Number(e?.bytes_in || 0)
    totalOut += Number(e?.bytes_out || 0)
  }
  return formatBytePair(totalIn, totalOut)
})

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

const localDrawerServiceLabel = computed(() => {
  if (!localDrawerEntry.value) return ''
  return resolveServiceName(localDrawerEntry.value)
})

// Actions & Event handlers
function handleServiceLinkClick(event, serviceId) {
  navigateToService(router, event, serviceId)
}

function handleRowKeydown(event, entry) {
  if (isInteractiveEventTarget(event?.target)) return
  event?.preventDefault?.()
  handleInspect(entry)
}

function handleInspect(entry) {
  const serviceLabel = resolveServiceName(entry)
  if (props.manageDrawer) {
    localDrawerEntry.value = entry
    localDrawerOpen.value = true
  } else {
    emit('inspect', {
      kind: 'access',
      entry,
      serviceLabel,
      agentName: detailAgentName.value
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
    accessFilter.protocol = nextProto
    if (!lockedServiceId.value) {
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

function selectAccessTimeRange(nextVal) {
  accessFilter.timeRange = nextVal
  if (nextVal !== 'custom') {
    accessFilter.since = ''
    accessFilter.until = ''
    loadAccessLogs()
  }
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
  if (key === 'protocol') {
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
  accessFilter.protocol = ''
  accessFilter.statusClass = ''
  accessFilter.timeRange = ''
  accessFilter.since = ''
  accessFilter.until = ''
  if (!lockedServiceId.value) {
    accessFilter.serviceId = ''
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

async function loadAccessLogs({ fromPoll = false } = {}) {
  clearSearchTimer()
  const seq = ++accessRequestSeq
  accessLoading.value = true
  accessError.value = ''
  accessOfflineNotice.value = ''
  accessLogEnabled.value = true

  if (!currentAgentId.value) {
    accessEntries.value = []
    accessTruncated.value = false
    accessLoading.value = false
    if (effectiveAgentsError.value) emit('poll-pause')
    return
  }

  const selected = selectedAgent.value
  if (selected && !selected.is_local && !isAgentOnline(selected)) {
    accessEntries.value = []
    accessTruncated.value = false
    accessOfflineNotice.value = t('logs.errorAgentOfflineDetail', { name: selected.name || selected.id })
    accessLoading.value = false
    emit('poll-pause')
    return
  }

  try {
    const { since, until } = resolveTimeWindow(accessFilter)
    const apiStatusClass = accessFilter.statusClass === 'errors' ? '' : accessFilter.statusClass
    const res = await logsApi.fetchAgentAccessLogs(currentAgentId.value, {
      protocol: lockedServiceId.value ? '' : accessFilter.protocol,
      status_class: apiStatusClass,
      service_id: effectiveFilterServiceId.value,
      q: String(accessFilter.q || '').trim(),
      since,
      until,
      limit: LOG_WINDOW_LIMIT
    })
    if (seq !== accessRequestSeq) return
    accessEntries.value = res?.entries || []
    accessTruncated.value = Boolean(res?.truncated)
    if (!fromPoll) accessPage.value = 1
    else if (accessPage.value > accessTotalPages.value) accessPage.value = accessTotalPages.value
    accessLogEnabled.value = res?.enabled !== false
  } catch (err) {
    if (seq !== accessRequestSeq) return
    accessEntries.value = []
    accessTruncated.value = false
    if (err?.agent_offline || err?.code === 'agent_offline' || err?.response?.status === 503) {
      accessOfflineNotice.value = err?.serverMessage || t('logs.errorAgentOfflineFallback')
    } else {
      accessError.value = err?.serverMessage || err?.message || t('logs.errorQueryAccess')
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
      if (nextAgent) {
        loadAccessLogs()
      }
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

onBeforeUnmount(clearSearchTimer)

defineExpose({
  refresh: loadAccessLogs,
  resetFilters: resetAccessFilters,
  loading: accessLoading
})
</script>

<style scoped src="./logsPanel.css"></style>
