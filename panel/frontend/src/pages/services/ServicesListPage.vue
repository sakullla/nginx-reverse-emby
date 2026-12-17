<template>
  <div class="services-list-page" data-testid="services-list-page" :aria-busy="isLoading ? 'true' : undefined">
    <PageHeader :title="t('serviceShell.list.title')" :description="t('serviceShell.list.description')">
      <template #actions>
        <BaseButton
          v-if="items.length > 0"
          :variant="bulkMode ? 'secondary' : 'ghost'"
          size="md"
          data-testid="services-bulk-toggle"
          @click="toggleBulkMode"
        >
          {{ bulkMode ? t('serviceCenter.actions.exitBulk') : t('serviceCenter.actions.bulkMode') }}
        </BaseButton>
        <RouterLink class="btn btn--primary" :to="createLink" data-testid="services-create">
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" aria-hidden="true">
            <path d="M12 5v14M5 12h14" />
          </svg>
          {{ t('serviceShell.list.create') }}
        </RouterLink>
      </template>
    </PageHeader>

    <!-- Needs-upgrade cluster summary banner (R13) -->
    <BaseCallout
      v-if="upgradeBlockedAgents.length > 0"
      tone="warning"
      :title="t('serviceCenter.list.upgradeBannerTitle')"
      class="services-list-page__banner"
      data-testid="services-upgrade-banner"
    >
      {{ t('serviceCenter.list.upgradeBannerBody', { count: upgradeBlockedAgents.length }) }}
      <template #actions>
        <RouterLink class="btn btn--secondary btn--sm" to="/agents">
          {{ t('serviceCenter.needsUpgrade.viewGuide') }}
        </RouterLink>
      </template>
    </BaseCallout>

    <!-- Primary Toolbar: Kind Segmented + Layout Switch -->
    <div class="services-list-page__toolbar">
      <BaseSegmented
        :model-value="kind"
        :options="kindOptions"
        :aria-label="t('serviceShell.list.kindAria')"
        data-testid="services-kind"
        @update:model-value="setKind"
      />

      <div class="services-list-page__toolbar-right">
        <div
          class="services-list-page__view-toggle"
          role="group"
          :aria-label="t('serviceCenter.actions.viewModeAria')"
          data-testid="services-view-toggle"
        >
          <button
            type="button"
            class="services-list-page__view-btn"
            :class="{ 'services-list-page__view-btn--active': viewMode === 'cards' }"
            :aria-pressed="viewMode === 'cards' ? 'true' : 'false'"
            :title="t('serviceCenter.actions.viewCards')"
            data-testid="services-view-cards"
            @click="setViewMode('cards')"
          >
            {{ t('serviceCenter.actions.viewCards') }}
          </button>
          <button
            type="button"
            class="services-list-page__view-btn"
            :class="{ 'services-list-page__view-btn--active': viewMode === 'table' }"
            :aria-pressed="viewMode === 'table' ? 'true' : 'false'"
            :title="t('serviceCenter.actions.viewTable')"
            data-testid="services-view-table"
            @click="setViewMode('table')"
          >
            {{ t('serviceCenter.actions.viewTable') }}
          </button>
        </div>
      </div>
    </div>

    <!-- Filter Bar -->
    <div class="services-list-page__filters" data-testid="services-filters">
      <div class="services-list-page__search">
        <BaseInput
          :model-value="searchText"
          type="search"
          clearable
          :placeholder="t('serviceCenter.filters.searchPlaceholder')"
          :aria-label="t('serviceCenter.filters.searchAria')"
          data-testid="services-search-input"
          @update:model-value="handleSearchInput"
        />
      </div>

      <BaseSelect
        :model-value="agentFilter"
        :options="agentOptions"
        :aria-label="t('serviceCenter.filters.nodeAria')"
        data-testid="services-filter-agent"
        @update:model-value="setQueryFilter('agent_id', $event)"
      />

      <BaseSelect
        :model-value="statusFilter"
        :options="statusOptions"
        :aria-label="t('serviceCenter.filters.statusAria')"
        data-testid="services-filter-status"
        @update:model-value="setQueryFilter('status', $event)"
      />

      <BaseSelect
        v-if="tagOptions.length > 1 || tagFilter"
        :model-value="tagFilter"
        :options="tagOptions"
        :aria-label="t('serviceCenter.filters.tagAria')"
        data-testid="services-filter-tag"
        @update:model-value="setQueryFilter('tag', $event)"
      />

      <BaseSelect
        :model-value="sortKey"
        :options="sortOptions"
        :aria-label="t('serviceCenter.filters.sortAria')"
        data-testid="services-filter-sort"
        @update:model-value="setQueryFilter('sort', $event)"
      />

      <BaseButton
        v-if="hasActiveFilters"
        variant="ghost"
        size="sm"
        data-testid="services-clear-filters"
        @click="clearFilters"
      >
        {{ t('serviceCenter.actions.clearFilters') }}
      </BaseButton>
    </div>

    <!-- Error State -->
    <ErrorState
      v-if="isError"
      :title="t('serviceCenter.list.loadErrorTitle')"
      :message="loadErrorMessage"
      @retry="refetch"
    />

    <!-- Loading Skeleton -->
    <SkeletonList v-else-if="isLoading && !items.length" :rows="4" />

    <!-- True Empty State (no services at all — shows two scenario examples) -->
    <EmptyState
      v-else-if="!items.length && !hasActiveFilters"
      :title="t('serviceShell.list.emptyTitle')"
      :description="t('serviceShell.list.emptyDescription')"
      data-testid="services-empty"
    >
      <template #icon>
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" aria-hidden="true">
          <path d="M4 5h16v5H4z" />
          <path d="M4 14h16v5H4z" />
          <path d="M8 7.5h.01M8 16.5h.01" />
        </svg>
      </template>
      <template #action>
        <div class="services-list-page__examples">
          <RouterLink
            v-for="example in examples"
            :key="example.kind"
            class="services-list-page__example"
            :to="{ name: 'service-create', query: { kind: example.kind } }"
            :data-testid="`services-example-${example.kind}`"
          >
            <span class="services-list-page__example-title">{{ example.title }}</span>
            <span class="services-list-page__example-desc">{{ example.description }}</span>
          </RouterLink>
        </div>
      </template>
    </EmptyState>

    <!-- Filtered Empty State -->
    <EmptyState
      v-else-if="!items.length && hasActiveFilters"
      compact
      :title="t('serviceCenter.list.filteredEmptyTitle')"
      :description="t('serviceCenter.list.filteredEmptyDesc')"
      data-testid="services-filtered-empty"
    >
      <template #action>
        <BaseButton variant="secondary" size="sm" data-testid="services-empty-clear-btn" @click="clearFilters">
          {{ t('serviceCenter.actions.clearFilters') }}
        </BaseButton>
      </template>
    </EmptyState>

    <!-- Service Cards / Table -->
    <template v-else>
      <div
        v-if="viewMode === 'cards'"
        class="services-list-page__grid"
        data-testid="services-cards-grid"
      >
        <ServiceCard
          v-for="service in items"
          :key="service.id"
          :service="service"
          :agents="agents"
          :traffic-state="trafficStateFor(service)"
          :selectable="bulkMode"
          :selected="selectedIds.includes(service.id)"
          :toggling="togglingId === service.id"
          @toggle-select="toggleSelectId"
          @toggle-enabled="handleToggleEnabled"
          @edit="goToEdit"
          @diagnose="goToDiagnostics"
          @retry="handleRetryService"
          @delete="openSingleDelete"
          @select-tag="setQueryFilter('tag', $event)"
          @open-traffic="goToTraffic"
        />
      </div>

      <DataTable
        v-else
        :columns="tableColumns"
        :rows="items"
        row-key="id"
        label-key="name"
        :selectable="bulkMode"
        :selected="selectedIds"
        :sort="tableSortState"
        manual-sort
        row-clickable
        :aria-label="t('serviceCenter.list.tableAria')"
        data-testid="services-data-table"
        @update:selected="selectedIds = $event"
        @update:sort="handleTableSort"
        @row-click="goToDetail"
      >
        <template #cell-name="{ row }">
          <div class="svc-table-name">
            <BaseBadge :tone="row.kind === 'web' ? 'primary' : 'neutral'" size="sm">
              {{ serviceKindLabel(row, t) }}
            </BaseBadge>
            <RouterLink
              class="svc-table-name__link"
              :to="{ name: 'service-detail', params: { id: String(row.id) } }"
            >
              {{ serviceDisplayName(row, t) }}
            </RouterLink>
          </div>
        </template>

        <template #cell-entry="{ row }">
          <div class="svc-table-entry">
            <CopyField :value="serviceEntrySummary(row)" :label="t('serviceCenter.fields.entryAddress')" inline mono />
            <a
              v-if="row.kind === 'web' && safeHttpHref(row.entry?.frontend_url)"
              class="svc-table-open"
              :href="safeHttpHref(row.entry.frontend_url)"
              target="_blank"
              rel="noopener noreferrer"
              :title="t('serviceCenter.actions.openEntry')"
              @click.stop
            >↗</a>
          </div>
        </template>

        <template #cell-node="{ row }">
          <div class="svc-table-node">
            <span>{{ findAgentName(row.entry_agent_id, agents) || '—' }}</span>
            <BaseBadge :tone="servicePathInfo(row, t).tone" size="sm">
              {{ servicePathInfo(row, t).label }}
            </BaseBadge>
          </div>
        </template>

        <template #cell-status="{ row }">
          <ServiceStatusBadge :service="row" size="sm" />
        </template>

        <template #cell-traffic="{ row }">
          <template v-if="trafficStatsEnabled">
            <TrafficBar
              v-if="trafficStateFor(row)?.state === 'ready'"
              compact
              :accounted="trafficStateFor(row).bucket.accounted_bytes"
              :rx="trafficStateFor(row).bucket.rx_bytes"
              :tx="trafficStateFor(row).bucket.tx_bytes"
              :node-total="trafficStateFor(row).nodeTotal"
              @click="goToTraffic(row)"
            />
            <span v-else class="svc-table-muted">{{ t('serviceCenter.traffic.noData') }}</span>
          </template>
          <span v-else class="svc-table-muted">—</span>
        </template>

        <template #row-actions="{ row }">
          <div class="svc-table-actions">
            <BaseSwitch
              v-if="row.status !== 'deleting'"
              :model-value="row.enabled === true"
              size="sm"
              :disabled="togglingId === row.id"
              :aria-label="t('serviceCenter.actions.toggleEnabled', { name: serviceDisplayName(row, t) })"
              @update:model-value="handleToggleEnabled(row, $event)"
            />
            <BaseMenu
              :items="rowMenuItems(row)"
              variant="icon"
              :aria-label="t('serviceCenter.actions.more')"
              align="end"
              @select="(item) => handleRowAction(item, row)"
            />
          </div>
        </template>
      </DataTable>

      <!-- Bulk Action Bar -->
      <BulkActionBar
        v-if="bulkMode || selectedIds.length > 0"
        :count="selectedIds.length"
        :busy="batchMutation.isPending.value"
        :all-selected="allPageSelected"
        :indeterminate="somePageSelected && !allPageSelected"
        show-select-all
        @toggle-all="toggleSelectAllPage"
        @enable="runBatchAction('enable')"
        @disable="runBatchAction('disable')"
        @delete="openBatchDelete"
        @cancel="exitBulkMode"
      />

      <!-- Pagination -->
      <div class="services-list-page__pagination" data-testid="services-pagination">
        <span class="services-list-page__page-summary">
          {{ t('serviceCenter.list.summaryCount', { total, page, totalPages }) }}
        </span>
        <div class="services-list-page__page-controls">
          <BaseSelect
            :model-value="String(pageSize)"
            :options="pageSizeOptions"
            size="sm"
            :aria-label="t('serviceCenter.list.pageSizeAria')"
            data-testid="services-page-size"
            @update:model-value="setPageSize"
          />
          <BaseButton
            variant="secondary"
            size="sm"
            :disabled="page <= 1"
            data-testid="services-prev-page"
            @click="setPage(page - 1)"
          >
            {{ t('serviceCenter.list.prevPage') }}
          </BaseButton>
          <BaseButton
            variant="secondary"
            size="sm"
            :disabled="page >= totalPages"
            data-testid="services-next-page"
            @click="setPage(page + 1)"
          >
            {{ t('serviceCenter.list.nextPage') }}
          </BaseButton>
        </div>
      </div>
    </template>

    <!-- Single & Batch Delete Confirmation Modal (R9) -->
    <ServiceDeleteModal
      :services="deleteTargets"
      :agents="agents"
      :relay-listeners="relayListeners"
      :all-services="allServices"
      :submitting="deleteSubmitting"
      :error="deleteError"
      @cancel="closeDeleteModal"
      @confirm="confirmDelete"
    />
  </div>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { useQueries } from '@tanstack/vue-query'
import {
  BaseBadge,
  BaseButton,
  BaseCallout,
  BaseInput,
  BaseMenu,
  BaseSegmented,
  BaseSelect,
  BaseSwitch,
  CopyField,
  DataTable,
  EmptyState,
  ErrorState,
  PageHeader,
  SkeletonList
} from '../../components/base'
import BulkActionBar from '../../components/common/BulkActionBar.vue'
import TrafficBar from '../../components/traffic/TrafficBar.vue'
import {
  ServiceCard,
  ServiceDeleteModal,
  ServiceStatusBadge,
  findAgentName,
  resolveServiceTrafficState,
  safeHttpHref,
  serviceCanRetry,
  serviceDisplayName,
  serviceEntrySummary,
  serviceKindLabel,
  servicePathInfo
} from '../../components/service/list'
import {
  useAllServices,
  useBatchServices,
  useDeleteService,
  usePatchService,
  useRetryService,
  useServices
} from '../../hooks/useServices.js'
import { useAgents } from '../../hooks/useAgents.js'
import { useAllRelayListeners } from '../../hooks/useRelayListeners.js'
import { useSystemInfo } from '../../hooks/useSystemInfo.js'
import { fetchTrafficSummary } from '../../api'
import { SERVICE_STATUSES } from '../../api/serviceModel.js'
import { messageStore } from '../../stores/messages.js'
import { useI18n } from '../../i18n'

const KINDS = ['all', 'web', 'port']
const VIEW_MODE_KEY = 'nre_services_view_mode'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()

function queryString(key) {
  const raw = route.query?.[key]
  const value = Array.isArray(raw) ? raw[0] : raw
  return value == null ? '' : String(value).trim()
}

const kind = computed(() => {
  const raw = queryString('kind')
  return KINDS.includes(raw) ? raw : 'all'
})
const agentFilter = computed(() => queryString('agent_id') || queryString('agentId'))
const statusFilter = computed(() => queryString('status'))
const tagFilter = computed(() => queryString('tag'))
const qParam = computed(() => queryString('q'))
const sortKey = computed(() => queryString('sort') || 'id')
const page = computed(() => {
  const n = Number(queryString('page'))
  return Number.isInteger(n) && n > 0 ? n : 1
})
const pageSize = computed(() => {
  const n = Number(queryString('page_size'))
  return [20, 50, 100].includes(n) ? n : 20
})

const searchText = ref(qParam.value)
watch(qParam, (next) => {
  if (next !== searchText.value) searchText.value = next
})

const viewMode = ref((() => {
  try {
    return localStorage.getItem(VIEW_MODE_KEY) === 'table' ? 'table' : 'cards'
  } catch {
    return 'cards'
  }
})())

function setViewMode(next) {
  viewMode.value = next === 'table' ? 'table' : 'cards'
  try {
    localStorage.setItem(VIEW_MODE_KEY, viewMode.value)
  } catch {
    // ignore storage errors
  }
}

// Queries
const servicesQuery = useServices({
  kind: computed(() => (kind.value === 'all' ? '' : kind.value)),
  agentId: agentFilter,
  status: statusFilter,
  tag: tagFilter,
  q: qParam,
  page,
  pageSize,
  sort: sortKey
})
const allServicesQuery = useAllServices()
const agentsQuery = useAgents()
const systemInfoQuery = useSystemInfo()
const relayListenersQuery = useAllRelayListeners()

const listData = computed(() => servicesQuery.data.value || { items: [], total: 0, page: 1, page_size: 20, counts: { all: 0, web: 0, port: 0 } })
const items = computed(() => listData.value.items || [])
const allServices = computed(() => (Array.isArray(allServicesQuery.data.value) ? allServicesQuery.data.value : items.value))
const total = computed(() => Number(listData.value.total) || 0)
const counts = computed(() => listData.value.counts || { all: 0, web: 0, port: 0 })
const totalPages = computed(() => Math.max(1, Math.ceil(total.value / pageSize.value)))
const isLoading = computed(() => servicesQuery.isLoading.value)
const isError = computed(() => servicesQuery.isError.value)
const loadErrorMessage = computed(() => servicesQuery.error.value?.message || '')
const refetch = () => servicesQuery.refetch()

const agents = computed(() => (Array.isArray(agentsQuery.data.value) ? agentsQuery.data.value : []))
const relayListeners = computed(() => (Array.isArray(relayListenersQuery.data.value) ? relayListenersQuery.data.value : []))
const upgradeBlockedAgents = computed(() => agents.value.filter((a) => a?.config_blocked === 'needs_upgrade'))
const trafficStatsEnabled = computed(() => systemInfoQuery.data.value?.traffic_stats_enabled !== false)

// Fetch raw traffic summaries per distinct entry_agent_id on the visible page (only when enabled)
const visibleAgentIds = computed(() => {
  if (!trafficStatsEnabled.value) return []
  const ids = new Set()
  for (const service of items.value) {
    if (service?.entry_agent_id) ids.add(String(service.entry_agent_id))
  }
  return [...ids].sort()
})

const trafficQueries = useQueries({
  queries: computed(() => visibleAgentIds.value.map((id) => ({
    queryKey: ['traffic-summary', id],
    queryFn: () => fetchTrafficSummary(id),
    staleTime: 10_000
  })))
})

const trafficSummaryByAgent = computed(() => {
  const map = new Map()
  const results = trafficQueries.value || []
  visibleAgentIds.value.forEach((id, index) => {
    const data = results[index]?.data
    if (data) map.set(id, data)
  })
  return map
})

function trafficStateFor(service) {
  if (!trafficStatsEnabled.value) return { state: 'disabled', bucket: null, nodeTotal: 0 }
  const summary = trafficSummaryByAgent.value.get(String(service?.entry_agent_id || ''))
  return resolveServiceTrafficState(summary, service?.id, { enabled: true })
}

// Mutations
const patchMutation = usePatchService()
const retryMutation = useRetryService()
const deleteMutation = useDeleteService({ notify: false })
const batchMutation = useBatchServices()

const togglingId = ref(null)
const bulkMode = ref(false)
const selectedIds = ref([])
const deleteTargets = ref(null)
const deleteError = ref('')
const deleteSubmitting = ref(false)

watch(items, (nextItems) => {
  const valid = new Set(nextItems.map((item) => item.id))
  selectedIds.value = selectedIds.value.filter((id) => valid.has(id))
})

const hasActiveFilters = computed(() => Boolean(
  agentFilter.value || statusFilter.value || tagFilter.value || qParam.value
))

const kindOptions = computed(() => KINDS.map((value) => {
  const baseLabel = t(`serviceShell.kinds.${value}`)
  const count = counts.value[value]
  return {
    value,
    label: count > 0 ? `${baseLabel} (${count})` : baseLabel
  }
}))

const createLink = computed(() => (kind.value === 'all'
  ? { name: 'service-create' }
  : { name: 'service-create', query: { kind: kind.value } }))

const examples = computed(() => [
  { kind: 'web', title: t('serviceShell.list.exampleWebTitle'), description: t('serviceShell.list.exampleWebDesc') },
  { kind: 'port', title: t('serviceShell.list.examplePortTitle'), description: t('serviceShell.list.examplePortDesc') }
])

const agentOptions = computed(() => [
  { value: '', label: t('serviceCenter.filters.allNodes') },
  ...agents.value.map((agent) => ({
    value: agent.id,
    label: agent.name || agent.id
  }))
])

const statusOptions = computed(() => [
  { value: '', label: t('serviceCenter.filters.allStatuses') },
  ...SERVICE_STATUSES.map((value) => ({
    value,
    label: t(`serviceCenter.status.${value}`)
  }))
])

const tagOptions = computed(() => {
  const tags = new Set()
  if (tagFilter.value) tags.add(tagFilter.value)
  for (const item of items.value) {
    for (const tag of item.tags || []) tags.add(tag)
  }
  return [
    { value: '', label: t('serviceCenter.filters.allTags') },
    ...[...tags].sort().map((tag) => ({ value: tag, label: `#${tag}` }))
  ]
})

const sortOptions = computed(() => [
  { value: '-updated_at', label: t('serviceCenter.filters.sortUpdatedDesc') },
  { value: 'id', label: t('serviceCenter.filters.sortIdAsc') },
  { value: '-id', label: t('serviceCenter.filters.sortIdDesc') },
  { value: 'name', label: t('serviceCenter.filters.sortNameAsc') },
  { value: 'status', label: t('serviceCenter.filters.sortStatusAsc') }
])

const pageSizeOptions = [
  { value: '20', label: '20' },
  { value: '50', label: '50' },
  { value: '100', label: '100' }
]

const tableColumns = computed(() => {
  const cols = [
    { key: 'name', label: t('serviceCenter.fields.name'), sortable: true },
    { key: 'entry', label: t('serviceCenter.fields.entryAddress') },
    { key: 'node', label: t('serviceCenter.fields.entryNode'), hideBelow: 'lg' },
    { key: 'status', label: t('serviceCenter.fields.status'), sortable: true }
  ]
  if (trafficStatsEnabled.value) {
    cols.push({ key: 'traffic', label: t('serviceCenter.fields.traffic'), hideBelow: 'lg' })
  }
  return cols
})

const tableSortState = computed(() => {
  const raw = sortKey.value
  if (!raw) return null
  const desc = raw.startsWith('-')
  const key = raw.replace(/^-/, '')
  return { key, dir: desc ? 'desc' : 'asc' }
})

function updateQuery(patch, { resetPage = true } = {}) {
  const query = { ...route.query }
  for (const [k, v] of Object.entries(patch)) {
    if (v === '' || v == null) delete query[k]
    else query[k] = String(v)
  }
  if (resetPage) delete query.page
  delete query.agentId
  router.replace({ query })
}

function setKind(next) {
  const query = { ...route.query }
  if (next === 'all') delete query.kind
  else query.kind = next
  delete query.page
  router.replace({ query })
}

function setQueryFilter(key, value) {
  updateQuery({ [key]: value })
}

function handleSearchInput(value) {
  searchText.value = value
  updateQuery({ q: String(value || '').trim() })
}

function clearFilters() {
  searchText.value = ''
  updateQuery({ agent_id: '', status: '', tag: '', q: '' })
}

function setPage(next) {
  const target = Math.max(1, Math.min(totalPages.value, next))
  updateQuery({ page: target > 1 ? target : '' }, { resetPage: false })
}

function setPageSize(next) {
  const size = Number(next)
  updateQuery({ page_size: size === 20 ? '' : size })
}

function handleTableSort(next) {
  if (!next) {
    updateQuery({ sort: '' })
    return
  }
  updateQuery({ sort: next.dir === 'desc' ? `-${next.key}` : next.key })
}

// Navigation helpers
function goToDetail(service) {
  router.push({ name: 'service-detail', params: { id: String(service.id) } })
}

function goToEdit(service) {
  router.push({ name: 'service-detail', params: { id: String(service.id) }, query: { tab: 'settings' } })
}

function goToDiagnostics(service) {
  router.push({ name: 'service-detail', params: { id: String(service.id) }, query: { tab: 'diagnostics', run: '1' } })
}

function goToTraffic(service) {
  router.push({ name: 'service-detail', params: { id: String(service.id) }, query: { tab: 'traffic' } })
}

// Row actions
function rowMenuItems(service) {
  const list = [
    { id: 'edit', label: t('serviceCenter.actions.editSettings') },
    { id: 'diagnose', label: t('serviceCenter.actions.diagnose'), disabled: service.status === 'deleting' }
  ]
  if (serviceCanRetry(service)) {
    list.push({ id: 'retry', label: t('serviceCenter.actions.retry') })
  }
  list.push({ id: 'delete', label: t('serviceCenter.actions.delete'), danger: true, separatorBefore: true })
  return list
}

function handleRowAction(item, service) {
  const key = typeof item === 'string' ? item : item?.id
  if (key === 'edit') goToEdit(service)
  else if (key === 'diagnose') goToDiagnostics(service)
  else if (key === 'retry') handleRetryService(service)
  else if (key === 'delete') openSingleDelete(service)
}

async function handleToggleEnabled(service, enabled) {
  togglingId.value = service.id
  try {
    await patchMutation.mutateAsync({ id: service.id, patch: { enabled } })
  } finally {
    togglingId.value = null
  }
}

async function handleRetryService(service) {
  await retryMutation.mutateAsync(service.id)
}

// Bulk selection & actions
function toggleBulkMode() {
  bulkMode.value = !bulkMode.value
  if (!bulkMode.value) selectedIds.value = []
}

function exitBulkMode() {
  bulkMode.value = false
  selectedIds.value = []
}

function toggleSelectId(id) {
  if (selectedIds.value.includes(id)) {
    selectedIds.value = selectedIds.value.filter((item) => item !== id)
  } else {
    selectedIds.value = [...selectedIds.value, id]
  }
}

const allPageSelected = computed(() => items.value.length > 0 && items.value.every((item) => selectedIds.value.includes(item.id)))
const somePageSelected = computed(() => items.value.some((item) => selectedIds.value.includes(item.id)))

function toggleSelectAllPage() {
  if (allPageSelected.value) {
    selectedIds.value = []
  } else {
    selectedIds.value = items.value.map((item) => item.id)
  }
}

async function runBatchAction(action) {
  if (!selectedIds.value.length) return
  await batchMutation.mutateAsync({ action, ids: [...selectedIds.value] })
  exitBulkMode()
}

// Delete modal
function openSingleDelete(service) {
  deleteError.value = ''
  deleteTargets.value = [service]
}

function openBatchDelete() {
  const list = items.value.filter((item) => selectedIds.value.includes(item.id))
  if (!list.length) return
  deleteError.value = ''
  deleteTargets.value = list
}

function closeDeleteModal() {
  deleteTargets.value = null
  deleteError.value = ''
}

async function confirmDelete() {
  const list = Array.isArray(deleteTargets.value) ? deleteTargets.value : []
  if (!list.length) return
  deleteSubmitting.value = true
  deleteError.value = ''
  try {
    if (list.length === 1) {
      await deleteMutation.mutateAsync(list[0].id)
      if (bulkMode.value) exitBulkMode()
      messageStore.success(t('serviceCenter.delete.startedToast'))
    } else {
      await batchMutation.mutateAsync({ action: 'delete', ids: list.map((item) => item.id) })
      exitBulkMode()
    }
    closeDeleteModal()
  } catch (err) {
    deleteError.value = err?.message || t('common.requestFailed')
  } finally {
    deleteSubmitting.value = false
  }
}
</script>

<style scoped>
.services-list-page {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-4);
  min-width: 0;
}

.services-list-page__banner {
  min-width: 0;
}

.services-list-page__toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: var(--space-3);
}

.services-list-page__toolbar-right {
  display: flex;
  align-items: center;
  gap: var(--space-2);
}

.services-list-page__view-toggle {
  display: inline-flex;
  padding: 2px;
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
}

.services-list-page__view-btn {
  padding: 0.3rem var(--space-2-5);
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  cursor: pointer;
}

.services-list-page__view-btn--active {
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  box-shadow: var(--shadow-xs);
}

.services-list-page__filters {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-2);
  min-width: 0;
}

.services-list-page__search {
  flex: 1 1 15rem;
  min-width: 0;
}

.services-list-page__grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 22rem), 1fr));
  gap: var(--space-3);
  min-width: 0;
}

.services-list-page__examples {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 15rem));
  gap: var(--space-3);
}

.services-list-page__example {
  display: grid;
  gap: var(--space-1);
  padding: var(--space-4);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-card);
  background: var(--color-bg-surface);
  color: inherit;
  text-align: left;
  text-decoration: none;
  transition: border-color var(--duration-fast) var(--ease-default), box-shadow var(--duration-fast) var(--ease-default);
}

.services-list-page__example:hover {
  border-color: var(--color-primary-300);
  box-shadow: var(--shadow-sm);
}

.services-list-page__example-title {
  color: var(--color-text-primary);
  font-weight: var(--font-semibold);
}

.services-list-page__example-desc {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  line-height: 1.5;
}

.services-list-page__pagination {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: var(--space-3);
  padding-top: var(--space-2);
}

.services-list-page__page-summary {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.services-list-page__page-controls {
  display: flex;
  align-items: center;
  gap: var(--space-2);
}

.svc-table-name,
.svc-table-entry,
.svc-table-node,
.svc-table-actions {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  min-width: 0;
  max-width: 100%;
}

.svc-table-entry {
  max-width: min(100%, 16rem);
  overflow: hidden;
}

.svc-table-entry :deep(.copy-field) {
  min-width: 0;
  max-width: 100%;
}

@media (max-width: 1023px) {
  .svc-table-entry {
    max-width: min(100%, 11.5rem);
  }
}

@media (max-width: 720px) {
  .svc-table-entry {
    max-width: 13rem;
  }
}

.svc-table-name__link {
  color: var(--color-text-primary);
  font-weight: var(--font-semibold);
  text-decoration: none;
}

.svc-table-name__link:hover {
  color: var(--color-primary);
}

.svc-table-open {
  color: var(--color-primary);
  text-decoration: none;
  font-size: var(--text-xs);
}

.svc-table-muted {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

@media (max-width: 640px) {
  .services-list-page__examples {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
