<template>
  <div class="services-list-page" data-testid="services-list-page" :aria-busy="isLoading ? 'true' : undefined">
    <PageHeader :title="t('serviceShell.list.title')" :description="t('serviceCenter.list.pageDescription')" compact>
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
        <BaseButton variant="primary" :to="createLink" data-testid="services-create">
          <span class="services-list-page__plus i-ph-plus-bold" aria-hidden="true"></span>
          {{ t('serviceShell.list.create') }}
        </BaseButton>
      </template>
    </PageHeader>

    <!-- Needs-upgrade notice: one thin line, dismissible for this session -->
    <div
      v-if="showUpgradeNotice"
      class="services-list-page__notice"
      role="status"
      data-testid="services-upgrade-banner"
    >
      <span class="services-list-page__notice-icon i-ph-arrow-circle-up" aria-hidden="true"></span>
      <span class="services-list-page__notice-text">
        {{ t('serviceCenter.list.upgradeNotice', { count: upgradeBlockedAgents.length }) }}
      </span>
      <RouterLink class="services-list-page__notice-link" to="/agents" data-testid="services-upgrade-link">
        {{ t('serviceCenter.needsUpgrade.viewGuide') }}
      </RouterLink>
      <button
        type="button"
        class="services-list-page__notice-close"
        :aria-label="t('serviceCenter.list.dismissNotice')"
        :title="t('serviceCenter.list.dismissNotice')"
        data-testid="services-upgrade-dismiss"
        @click="dismissUpgradeNotice"
      >
        <span class="i-ph-x" aria-hidden="true"></span>
      </button>
    </div>

    <!-- Search + type segments always visible; node/status/tag/sort under "Filter" -->
    <FilterToolbar
      v-if="!trulyEmpty"
      :search="searchText"
      :search-placeholder="t('serviceCenter.filters.searchPlaceholder')"
      :search-label="t('serviceCenter.filters.searchAria')"
      :segment="kind"
      :segments="kindOptions"
      :segment-label="t('serviceShell.list.kindAria')"
      :chips="activeChips"
      :filter-title="t('serviceCenter.filters.panelTitle')"
      data-testid="services-filters"
      @update:search="handleSearchInput"
      @update:segment="setKind"
      @remove-chip="removeChip"
      @clear-all="clearFilters"
    >
      <template #filters>
        <BaseField :label="t('serviceCenter.fields.entryNode')">
          <BaseSelect
            :model-value="agentFilter"
            :options="agentOptions"
            :teleport="false"
            :aria-label="t('serviceCenter.filters.nodeAria')"
            data-testid="services-filter-agent"
            @update:model-value="setQueryFilter('agent_id', $event)"
          />
        </BaseField>
        <BaseField :label="t('serviceCenter.fields.status')">
          <BaseSelect
            :model-value="statusFilter"
            :options="statusOptions"
            :teleport="false"
            :aria-label="t('serviceCenter.filters.statusAria')"
            data-testid="services-filter-status"
            @update:model-value="setQueryFilter('status', $event)"
          />
        </BaseField>
        <BaseField v-if="tagOptions.length > 1 || tagFilter" :label="t('serviceCenter.fields.tags')">
          <BaseSelect
            :model-value="tagFilter"
            :options="tagOptions"
            :teleport="false"
            :aria-label="t('serviceCenter.filters.tagAria')"
            data-testid="services-filter-tag"
            @update:model-value="setQueryFilter('tag', $event)"
          />
        </BaseField>
        <BaseField :label="t('serviceCenter.filters.sortLabel')">
          <BaseSelect
            :model-value="sortKey"
            :options="sortOptions"
            :teleport="false"
            :aria-label="t('serviceCenter.filters.sortAria')"
            data-testid="services-filter-sort"
            @update:model-value="setQueryFilter('sort', $event)"
          />
        </BaseField>
      </template>

      <template #actions>
        <div
          class="services-list-page__view-toggle"
          role="group"
          :aria-label="t('serviceCenter.actions.viewModeAria')"
          data-testid="services-view-toggle"
        >
          <button
            type="button"
            class="services-list-page__view-btn"
            :class="{ 'services-list-page__view-btn--active': viewMode === 'list' }"
            :aria-pressed="viewMode === 'list' ? 'true' : 'false'"
            :aria-label="t('serviceCenter.actions.viewList')"
            :title="t('serviceCenter.actions.viewList')"
            data-testid="services-view-list"
            @click="setViewMode('list')"
          >
            <span class="i-ph-list-bullets" aria-hidden="true"></span>
          </button>
          <button
            type="button"
            class="services-list-page__view-btn"
            :class="{ 'services-list-page__view-btn--active': viewMode === 'cards' }"
            :aria-pressed="viewMode === 'cards' ? 'true' : 'false'"
            :aria-label="t('serviceCenter.actions.viewCards')"
            :title="t('serviceCenter.actions.viewCards')"
            data-testid="services-view-cards"
            @click="setViewMode('cards')"
          >
            <span class="i-ph-squares-four" aria-hidden="true"></span>
          </button>
        </div>
      </template>
    </FilterToolbar>

    <!-- Error State -->
    <ErrorState
      v-if="isError"
      :title="t('serviceCenter.list.loadErrorTitle')"
      :message="loadErrorMessage"
      @retry="refetch"
    />

    <!-- Loading Skeleton -->
    <SkeletonList v-else-if="isLoading && !items.length" :rows="6" />

    <!-- True Empty State (no services at all — shows two scenario examples) -->
    <EmptyState
      v-else-if="trulyEmpty"
      illustration="services"
      :title="t('serviceShell.list.emptyTitle')"
      :description="t('serviceCenter.list.emptyDescription')"
      data-testid="services-empty"
    >
      <template #action>
        <div class="services-list-page__examples">
          <RouterLink
            v-for="example in examples"
            :key="example.kind"
            class="services-list-page__example"
            :to="{ name: 'service-create', query: { kind: example.kind } }"
            :data-testid="`services-example-${example.kind}`"
          >
            <span class="services-list-page__example-icon" :class="example.icon" aria-hidden="true"></span>
            <span class="services-list-page__example-text">
              <span class="services-list-page__example-title">{{ example.title }}</span>
              <span class="services-list-page__example-desc">{{ example.description }}</span>
            </span>
          </RouterLink>
        </div>
      </template>
    </EmptyState>

    <!-- Filtered Empty State -->
    <EmptyState
      v-else-if="!items.length"
      compact
      illustration="search"
      :title="t('serviceCenter.list.filteredEmptyTitle')"
      :description="t('serviceCenter.list.filteredEmptyDesc')"
      data-testid="services-filtered-empty"
    >
      <template #action>
        <BaseButton variant="secondary" size="sm" data-testid="services-empty-clear-btn" @click="clearAllConditions">
          {{ t('serviceCenter.actions.clearFilters') }}
        </BaseButton>
      </template>
    </EmptyState>

    <!-- Service list (compact rows) / cards -->
    <template v-else>
      <ResourceList
        v-if="viewMode === 'list'"
        :aria-label="t('serviceCenter.list.tableAria')"
        class="services-list-page__list"
        data-testid="services-data-table"
      >
        <ServiceListRow
          v-for="service in items"
          :key="service.id"
          :service="service"
          :agents="agents"
          :traffic-state="trafficStateFor(service)"
          :traffic-stats-enabled="trafficStatsEnabled"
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
      </ResourceList>

      <div
        v-else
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

      <!-- Bulk Action Bar (appears once bulk mode is on) -->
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

    <!-- Single & Batch Delete Confirmation Modal -->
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
  BaseButton,
  BaseField,
  BaseSelect,
  EmptyState,
  ErrorState,
  FilterToolbar,
  PageHeader,
  ResourceList,
  SkeletonList
} from '../../components/base'
import BulkActionBar from '../../components/common/BulkActionBar.vue'
import {
  ServiceCard,
  ServiceDeleteModal,
  ServiceListRow,
  findAgentName,
  resolveServiceTrafficState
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
const UPGRADE_NOTICE_KEY = 'nre_services_upgrade_notice_dismissed'
const DEFAULT_SORT = 'id'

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
const sortKey = computed(() => queryString('sort') || DEFAULT_SORT)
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

// 'list' (compact rows, default) or 'cards'. The former 'table' value maps to list.
function readViewMode() {
  try {
    return localStorage.getItem(VIEW_MODE_KEY) === 'cards' ? 'cards' : 'list'
  } catch {
    return 'list'
  }
}

const viewMode = ref(readViewMode())

function setViewMode(next) {
  viewMode.value = next === 'cards' ? 'cards' : 'list'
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

// Upgrade notice: dismissed per session for the current number of affected nodes.
function readDismissedNotice() {
  try {
    return sessionStorage.getItem(UPGRADE_NOTICE_KEY) || ''
  } catch {
    return ''
  }
}
const dismissedNotice = ref(readDismissedNotice())
const showUpgradeNotice = computed(() => (
  upgradeBlockedAgents.value.length > 0 && dismissedNotice.value !== String(upgradeBlockedAgents.value.length)
))

function dismissUpgradeNotice() {
  dismissedNotice.value = String(upgradeBlockedAgents.value.length)
  try {
    sessionStorage.setItem(UPGRADE_NOTICE_KEY, dismissedNotice.value)
  } catch {
    // ignore storage errors
  }
}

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

// No services at all (not just none matching the current type/filters).
const trulyEmpty = computed(() => (
  !isLoading.value &&
  !isError.value &&
  !items.value.length &&
  !hasActiveFilters.value &&
  (kind.value === 'all' || Number(counts.value.all) === 0)
))

const kindOptions = computed(() => KINDS.map((value) => {
  const count = Number(counts.value[value]) || 0
  return {
    value,
    label: t(`serviceShell.kinds.${value}`),
    count: count > 0 ? count : undefined
  }
}))

const createLink = computed(() => (kind.value === 'all'
  ? { name: 'service-create' }
  : { name: 'service-create', query: { kind: kind.value } }))

const examples = computed(() => [
  { kind: 'web', icon: 'i-ph-globe-simple', title: t('serviceShell.list.exampleWebTitle'), description: t('serviceShell.list.exampleWebDesc') },
  { kind: 'port', icon: 'i-ph-plugs-connected', title: t('serviceShell.list.examplePortTitle'), description: t('serviceShell.list.examplePortDesc') }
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
  for (const item of allServices.value) {
    for (const tag of item?.tags || []) tags.add(tag)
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

const activeChips = computed(() => {
  const chips = []
  if (agentFilter.value) {
    chips.push({ key: 'agent_id', label: `${t('serviceCenter.fields.entryNode')}: ${findAgentName(agentFilter.value, agents.value) || agentFilter.value}` })
  }
  if (statusFilter.value) {
    const key = `serviceCenter.status.${statusFilter.value}`
    const translated = t(key)
    chips.push({ key: 'status', label: `${t('serviceCenter.fields.status')}: ${translated === key ? statusFilter.value : translated}` })
  }
  if (tagFilter.value) {
    chips.push({ key: 'tag', label: `#${tagFilter.value}` })
  }
  if (sortKey.value !== DEFAULT_SORT) {
    const option = sortOptions.value.find((item) => item.value === sortKey.value)
    chips.push({ key: 'sort', label: `${t('serviceCenter.filters.sortLabel')}: ${option?.label || sortKey.value}` })
  }
  return chips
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
  updateQuery({ [key]: key === 'sort' && value === DEFAULT_SORT ? '' : value })
}

function removeChip(key) {
  updateQuery({ [key]: '' })
}

function handleSearchInput(value) {
  searchText.value = value
  updateQuery({ q: String(value || '').trim() })
}

function clearFilters() {
  searchText.value = ''
  updateQuery({ agent_id: '', status: '', tag: '', q: '', sort: '' })
}

function clearAllConditions() {
  searchText.value = ''
  updateQuery({ agent_id: '', status: '', tag: '', q: '', kind: '' })
}

function setPage(next) {
  const target = Math.max(1, Math.min(totalPages.value, next))
  updateQuery({ page: target > 1 ? target : '' }, { resetPage: false })
}

function setPageSize(next) {
  const size = Number(next)
  updateQuery({ page_size: size === 20 ? '' : size })
}

// Navigation helpers
function goToEdit(service) {
  router.push({ name: 'service-detail', params: { id: String(service.id) }, query: { tab: 'settings' } })
}

function goToDiagnostics(service) {
  router.push({ name: 'service-detail', params: { id: String(service.id) }, query: { tab: 'diagnostics', run: '1' } })
}

function goToTraffic(service) {
  router.push({ name: 'service-detail', params: { id: String(service.id) }, query: { tab: 'activity' } })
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
    deleteError.value = err?.message || t('common.failed')
  } finally {
    deleteSubmitting.value = false
  }
}
</script>

<style scoped>
.services-list-page {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-3);
  min-width: 0;
}

.services-list-page :deep(.page-header) {
  margin-bottom: var(--space-1);
}

.services-list-page__plus {
  width: 0.875rem;
  height: 0.875rem;
}

.services-list-page__notice {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
  min-height: 2.25rem;
  padding: var(--space-1) var(--space-1) var(--space-1) var(--space-3);
  border-radius: var(--radius-control);
  background: var(--color-warning-50);
  color: var(--color-warning-text);
  font-size: var(--text-sm);
}

.services-list-page__notice-icon {
  flex-shrink: 0;
  width: 1rem;
  height: 1rem;
}

.services-list-page__notice-text {
  flex: 1 1 auto;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.services-list-page__notice-link {
  flex-shrink: 0;
  color: inherit;
  font-weight: var(--font-semibold);
  text-decoration: underline;
  text-underline-offset: 2px;
}

.services-list-page__notice-close {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  width: 1.75rem;
  height: 1.75rem;
  padding: 0;
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: inherit;
  cursor: pointer;
}

.services-list-page__notice-close:hover {
  background: color-mix(in srgb, currentColor 12%, transparent);
}

.services-list-page__notice-close:focus-visible,
.services-list-page__view-btn:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.services-list-page__view-toggle {
  display: inline-flex;
  gap: 2px;
  padding: 2px;
  border-radius: var(--radius-control);
  background: var(--color-bg-subtle);
}

.services-list-page__view-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 2rem;
  height: calc(var(--control-height-md) - 4px);
  border: 0;
  border-radius: calc(var(--radius-control) - 2px);
  background: transparent;
  color: var(--color-text-tertiary);
  cursor: pointer;
}

.services-list-page__view-btn > span {
  width: 1rem;
  height: 1rem;
}

.services-list-page__view-btn--active {
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  box-shadow: var(--shadow-xs);
}

.services-list-page__list {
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
  grid-template-columns: repeat(2, minmax(0, 16rem));
  gap: var(--space-3);
}

.services-list-page__example {
  display: flex;
  align-items: flex-start;
  gap: var(--space-3);
  padding: var(--space-4);
  border-radius: var(--radius-card);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-surface);
  color: inherit;
  text-align: left;
  text-decoration: none;
  transition: box-shadow var(--duration-fast) var(--ease-default), transform var(--duration-fast) var(--ease-default);
}

.services-list-page__example:hover {
  box-shadow: var(--shadow-surface-hover);
}

.services-list-page__example:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.services-list-page__example-icon {
  flex-shrink: 0;
  width: 1.5rem;
  height: 1.5rem;
  color: var(--color-primary);
}

.services-list-page__example-text {
  display: grid;
  gap: var(--space-1);
  min-width: 0;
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
  padding-top: var(--space-1);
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

@media (max-width: 640px) {
  .services-list-page__examples {
    grid-template-columns: minmax(0, 1fr);
  }

  .services-list-page__notice-text {
    white-space: normal;
  }
}
</style>
