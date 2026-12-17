<template>
  <div class="relay-page" :class="{ 'relay-page--bulk-active': bulkBarVisible }">
    <PageHeader
      :eyebrow="t('infra.relay.eyebrow')"
      :title="t('infra.relay.title')"
      :description="subtitleText"
      compact
      class="relay-page__header-v2"
    >
      <template #actions>
        <div class="relay-page__header-right">
          <a
            :title="t('infra.common.docs')"
            class="btn btn--secondary docs-link relay-page__docs-link"
            :href="DOC_LINKS.relay"
            target="_blank"
            rel="noopener"
          >
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
              <path d="M4 19.5A2.5 2.5 0 0 1 6.5 17H20" />
              <path d="M6.5 2H20v20H6.5A2.5 2.5 0 0 1 4 19.5v-15A2.5 2.5 0 0 1 6.5 2z" />
            </svg>
            <span class="btn-text">{{ t('infra.common.docs') }}</span>
          </a>
          <BaseButton
            v-if="canBulk"
            variant="secondary"
            class="relay-page__bulk-toggle"
            :class="{ 'is-active': bulkMode }"
            :aria-pressed="bulkMode ? 'true' : 'false'"
            :title="t('infra.common.bulkTitle')"
            data-testid="relay-bulk-toggle"
            @click="toggleBulkMode"
          >
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
              <rect x="3" y="3" width="7" height="7" rx="1.5"/><path d="m5 6.5 1.2 1.2L8.5 5"/>
              <line x1="13" y1="6.5" x2="21" y2="6.5"/>
              <rect x="3" y="14" width="7" height="7" rx="1.5"/>
              <line x1="13" y1="17.5" x2="21" y2="17.5"/>
            </svg>
            <span class="btn-text">{{ bulkMode ? t('infra.common.exitBulk') : t('infra.common.bulk') }}</span>
          </BaseButton>
          <BaseButton
            v-if="canCreate"
            variant="primary"
            :title="t('infra.relay.createBtn')"
            :aria-label="t('infra.relay.createBtn')"
            @click="startCreate"
          >
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" aria-hidden="true">
              <line x1="12" y1="5" x2="12" y2="19"/><line x1="5" y1="12" x2="19" y2="12"/>
            </svg>
            <span class="btn-text">{{ t('infra.relay.createBtn') }}</span>
          </BaseButton>
        </div>
      </template>
    </PageHeader>

    <BaseCallout
      tone="info"
      compact
      :title="t('infra.relay.autoManageBannerTitle')"
      class="relay-page__callout"
      data-testid="relay-auto-manage-callout"
    >
      <p>{{ t('infra.relay.autoManageBannerBody') }}</p>
    </BaseCallout>

    <OperationStatusList />

    <ResourceListFilterBar
      :agent-id="agentFilter || ALL_AGENTS_FILTER"
      :agent-baseline="ALL_AGENTS_FILTER"
      :agents="allAgents"
      :q="searchQuery"
      :search-placeholder="t('infra.relay.searchPlaceholder')"
      :filter-fields="filterFields"
      :filter-values="filterValues"
      @update:agent-id="handleAgentSelect"
      @update:q="searchQuery = $event"
      @update:filter="onFilterUpdate"
    >
      <template v-if="showViewToggle" #trailing>
        <ViewToggle v-model:view="view" />
      </template>
    </ResourceListFilterBar>

    <EmptyState
      v-if="!allAgents.length"
      :title="t('infra.common.noNodesTitle')"
      :description="t('infra.relay.noNodesDesc')"
    >
      <template #icon>
        <svg width="48" height="48" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5">
          <path d="M8 12h8"/><path d="M6 8h12"/><path d="M10 16h4"/><circle cx="4" cy="12" r="2"/><circle cx="20" cy="12" r="2"/>
        </svg>
      </template>
      <template #action>
        <RouterLink to="/agents" class="btn btn--primary">{{ t('infra.common.addNodeCta') }}</RouterLink>
      </template>
    </EmptyState>

    <SkeletonList v-else-if="isLoading" :variant="view === 'list' ? 'rows' : 'cards'" :count="view === 'list' ? 5 : 6" />

    <ErrorState
      v-else-if="showListError"
      :title="t('infra.relay.loadErrorTitle')"
      :message="listErrorMessage"
      :retrying="isListFetching"
      @retry="retryList"
    />

    <EmptyState
      v-else-if="showNoMatch"
      :title="t('infra.relay.noMatchTitle')"
      :description="activeFilterDescription"
    >
      <template #icon>
        <svg width="48" height="48" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5">
          <circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/>
        </svg>
      </template>
      <template #action>
        <BaseButton variant="secondary" data-testid="relay-clear-filters" @click="clearAllFilters">
          {{ t('infra.common.clearFilters') }}
        </BaseButton>
      </template>
    </EmptyState>

    <EmptyState
      v-else-if="hasAgentFilter && !listeners.length && !exactRelayMatch && !_crossSearching"
      :title="t('infra.relay.emptyTitle')"
      :description="!canCreate ? t('infra.common.allNodesSelectFirst') : ''"
    >
      <template #icon>
        <svg width="48" height="48" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5">
          <path d="M8 12h8"/><path d="M6 8h12"/><path d="M10 16h4"/><circle cx="4" cy="12" r="2"/><circle cx="20" cy="12" r="2"/>
        </svg>
      </template>
      <template v-if="canCreate" #action>
        <BaseButton variant="primary" @click="startCreate">{{ t('infra.relay.emptyCreateCta') }}</BaseButton>
      </template>
    </EmptyState>

    <div v-show="hasAgentFilter && displayListeners.length && view === 'card'" class="relay-grid">
      <RelayCard
        v-for="listener in displayListeners"
        :key="listenerKey(listener)"
        :listener="listener"
        :agent="selectedAgent"
        :traffic="trafficForListener(listener)"
        :agent-node-total="nodeTotalFor(listener)"
        :managed-by="serviceLinksByListener[listener.id]?.managedBy || null"
        :referenced-by="serviceLinksByListener[listener.id]?.referencedBy || []"
        :selectable="bulkMode"
        :selected="bulk.isSelected(listenerKey(listener))"
        @select="onSelectListener"
        @edit="startEdit"
        @toggle="toggleListener"
        @delete="startDelete"
        @traffic-click="openTrendModal"
      />
    </div>

    <RelayTable
      v-show="hasAgentFilter && displayListeners.length && view === 'list'"
      :listeners="displayListeners"
      :agent="selectedAgent"
      :service-links-by-listener="serviceLinksByListener"
      :selectable="bulkMode"
      :selected-keys="bulk.selectedIds.value"
      :all-selected="bulk.isAllSelected.value"
      :indeterminate="bulk.isIndeterminate.value"
      @select="onSelectListener"
      @select-all="bulk.toggleAll()"
      @edit="startEdit"
      @toggle="toggleListener"
      @delete="startDelete"
    />

    <ListPagination
      v-if="hasAgentFilter && listTotal > 0 && !exactRelayMatch"
      :page="page"
      :page-size="pageSize"
      :total="listTotal"
      @update:page="page = $event"
    />

    <BulkActionBar
      v-if="bulkBarVisible"
      :count="bulk.selectedCount.value"
      :busy="bulkBusy"
      :progress="bulkProgress"
      :show-select-all="true"
      :all-selected="bulk.isAllSelected.value"
      :indeterminate="bulk.isIndeterminate.value"
      :actions="bulkActions"
      @action="onBulkAction"
      @toggle-all="bulk.toggleAll()"
      @cancel="exitBulkMode"
    />

    <BaseModal
      :model-value="showAddForm || !!editingListener"
      :title="editingListener ? t('infra.relay.modalEditTitle') : t('infra.relay.modalCreateTitle')"
      :subtitle="formModalSubtitle"
      size="xl"
      :close-on-click-modal="false"
      :before-close="formGuard.guardBeforeClose"
      @update:model-value="handleFormModalUpdate"
    >
      <RelayListenerForm
        :initial-data="editingListener"
        :agent-id="formAgentId"
        @dirty-change="formDirty = $event"
        @success="closeForm"
        @cancel="requestCloseForm"
      />
    </BaseModal>

    <ConfirmDialog
      v-model="formGuard.confirmOpen.value"
      :title="t('infra.common.unsavedTitle')"
      :message="t('infra.common.unsavedMessage')"
      :confirm-text="t('infra.common.unsavedConfirm')"
      :cancel-text="t('infra.common.unsavedCancel')"
      tone="danger"
      data-test="relay-unsaved-confirm"
      @confirm="formGuard.confirmLeave()"
      @cancel="formGuard.cancelLeave()"
    />

    <DeleteConfirmDialog
      :show="!!deletingListener"
      :title="t('infra.relay.deleteTitle')"
      :message="t('infra.relay.deleteMessage')"
      :name="deletingListener?.name"
      :confirm-text="t('infra.common.confirmDelete')"
      :loading="deleteRelayListener.isPending?.value"
      :error="deleteError"
      @confirm="confirmDelete"
      @cancel="deletingListener = null"
    />

    <DeleteConfirmDialog
      :show="bulkDeleteOpen"
      :title="t('infra.relay.bulkDeleteTitle')"
      :message="t('infra.relay.bulkDeleteMessage', { count: bulk.selectedCount.value })"
      :confirm-text="t('infra.common.confirmDelete')"
      :loading="bulkBusy"
      :error="bulkDeleteError"
      @confirm="confirmBulkDelete"
      @cancel="closeBulkDelete"
    />

    <TrafficTrendModal
      v-model:visible="trendModal.visible"
      :agent-id="trendModal.agentId"
      :scope-type="trendModal.scopeType"
      :scope-id="trendModal.scopeId"
      :scope-label="trendModal.scopeLabel"
      :direction="trafficDirection"
    />

    <IdCandidateModal
      v-model:visible="candidateModalVisible"
      :id="candidateModalId"
      :candidates="candidateModalCandidates"
      @select="handleCandidateSelect"
    />

    <CreateAgentPicker
      :visible="showCreateAgentPicker"
      :agents="allAgents"
      @select="confirmCreateAgent"
      @cancel="showCreateAgentPicker = false"
    />
  </div>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { useAgent } from '../context/AgentContext'
import { useI18n } from '../i18n/index.js'
import { useAgents } from '../hooks/useAgents'
import { useRelayListenersList, useDeleteRelayListener, useUpdateRelayListener } from '../hooks/useRelayListeners'
import { invalidateResourceList } from '../hooks/useResourceListQuery'
import * as api from '../api'
import { exactIdItems, findAllMatchesInAgents, parseIdQuery, shouldStartCrossAgentIdSearch } from '../hooks/useIdSearch'
import { useTrafficSummaryForResources } from '../hooks/useTrafficSummaryForResources'
import IdCandidateModal from '../components/IdCandidateModal.vue'
import RelayListenerForm from '../components/RelayListenerForm.vue'
import DeleteConfirmDialog from '../components/DeleteConfirmDialog.vue'
import BaseButton from '../components/base/BaseButton.vue'
import BaseCallout from '../components/base/BaseCallout.vue'
import BaseModal from '../components/base/BaseModal.vue'
import ConfirmDialog from '../components/base/ConfirmDialog.vue'
import PageHeader from '../components/base/PageHeader.vue'
import ResourceListFilterBar from '../components/common/ResourceListFilterBar.vue'
import BulkActionBar from '../components/common/BulkActionBar.vue'
import { useUnsavedGuard } from '../composables/useUnsavedGuard'
import { useBulkSelection } from '../composables/useBulkSelection'
import { runBulk, summarizeBulk } from '../utils/runBulk.js'
import CreateAgentPicker from '../components/common/CreateAgentPicker.vue'
import RelayCard from '../components/relay/RelayCard.vue'
import ViewToggle from '../components/common/ViewToggle.vue'
import SkeletonList from '../components/base/SkeletonList.vue'
import EmptyState from '../components/base/EmptyState.vue'
import ErrorState from '../components/base/ErrorState.vue'
import ListPagination from '../components/common/ListPagination.vue'
import RelayTable from '../components/relay/RelayTable.vue'
import { useViewToggle } from '../composables/useViewToggle'
import { useListFilterUrl } from '../composables/useListFilterUrl'
import TrafficTrendModal from '../components/traffic/TrafficTrendModal.vue'
import OperationStatusList from '../components/operations/OperationStatusList.vue'
import { ALL_AGENTS_FILTER, isAllAgentsFilter, normalizeAgentFilter } from '../utils/agentFilter.js'
import { flattenAgentGroupedItems } from '../utils/flattenAgentGroupedItems.js'
import { resolveCreateAgentId, resolveMutationAgentId } from '../utils/resolveResourceAgent.js'
import { DOC_LINKS } from '../constants/docLinks'
import { messageStore } from '../stores/messages'
import { formatResourceInUseError, resolveListenerServiceLinks } from '../components/relay/serviceReferences.js'

const route = useRoute()
const router = useRouter()
const { locale, t } = useI18n()
const { view } = useViewToggle('relay')
const agentContext = useAgent()
const { selectedAgentId } = agentContext
const systemInfo = agentContext.systemInfo || ref(null)
const { data: agentsData } = useAgents()
const allAgents = computed(() => agentsData.value ?? [])

const registeredAgentIds = computed(() => new Set((agentsData.value || []).map((agent) => String(agent.id))))
const agentFilter = computed(() => {
  const raw = normalizeAgentFilter(route.query.agentId || selectedAgentId.value)
  if (!raw) return null
  if (isAllAgentsFilter(raw)) return raw
  return registeredAgentIds.value.has(String(raw)) ? raw : null
})
const agentId = computed(() => {
  const filter = agentFilter.value
  if (!filter || isAllAgentsFilter(filter)) return null
  return filter
})
const hasAgentFilter = computed(() => Boolean(agentFilter.value) && allAgents.value.length > 0)
const createResolve = computed(() => resolveCreateAgentId(
  agentFilter.value,
  allAgents.value,
  { systemInfo: systemInfo?.value }
))
const formAgentId = ref(agentId.value || '')
const showCreateAgentPicker = ref(false)
const canCreate = computed(() => (
  hasAgentFilter.value
  && (Boolean(createResolve.value.agentId) || createResolve.value.needsSelection)
))
const selectedAgent = computed(() => allAgents.value.find((a) => a.id === agentId.value) || null)
const formAgent = computed(() => allAgents.value.find((a) => String(a.id) === String(formAgentId.value)) || null)
const formModalSubtitle = computed(() => {
  const name = String(formAgent.value?.name || formAgentId.value || '').trim()
  return name ? t('infra.common.targetNodeSubtitle', { name }) : ''
})

const page = ref(1)
const pageSize = 20

function isPositiveIntString(value) {
  const num = Number(value)
  return Number.isInteger(num) && num > 0
}

const { values: urlFilters, setValue: setUrlFilter } = useListFilterUrl({
  route,
  router,
  schema: {
    search: { key: 'search', type: 'string', baseline: '' },
    enabled: { key: 'enabled', type: 'enum', values: ['true', 'false'], baseline: '' },
    sync: { key: 'sync', type: 'enum', values: ['applied', 'pending'], baseline: '' },
    ownership: { key: 'ownership', type: 'enum', values: ['managed', 'manual'], baseline: '' },
    tags: { key: 'tags', type: 'list', baseline: [] },
    certificate_id: { key: 'cert', type: 'string', baseline: '', validate: isPositiveIntString }
  }
})

const searchQuery = computed({
  get: () => urlFilters.search ?? '',
  set: (value) => setUrlFilter('search', value)
})
const listQ = computed(() => {
  const raw = searchQuery.value.trim()
  if (!raw) return ''
  if (/^#id=\S+$/.test(raw)) return ''
  return raw
})

const enabledStatusValue = computed(() => urlFilters.enabled ?? '')
const enabledFilter = computed(() => {
  if (enabledStatusValue.value === 'true') return true
  if (enabledStatusValue.value === 'false') return false
  return undefined
})
const syncValue = computed(() => urlFilters.sync ?? '')
const ownershipValue = computed(() => urlFilters.ownership ?? '')
const tagsValue = computed(() => (Array.isArray(urlFilters.tags) ? urlFilters.tags : []))
const certificateIdValue = computed(() => urlFilters.certificate_id ?? '')

const filterValues = computed(() => ({
  enabled: enabledStatusValue.value,
  ownership: ownershipValue.value,
  sync: syncValue.value,
  tags: tagsValue.value,
  certificate_id: certificateIdValue.value
}))

function onFilterUpdate({ key, value }) {
  setUrlFilter(key, value, { immediate: true })
}

const optionAgentIds = computed(() => allAgents.value.map((agent) => agent.id))

const { data: listenersForTags } = useQuery({
  queryKey: computed(() => ['relay-listener-tag-options', agentFilter.value || 'all']),
  enabled: hasAgentFilter,
  queryFn: () => (agentId.value
    ? api.fetchRelayListeners(agentId.value)
    : api.fetchAllAgentsRelayListeners(optionAgentIds.value))
})
const tagOptions = computed(() => {
  const collected = new Set(tagsValue.value)
  for (const listener of flattenAgentGroupedItems(listenersForTags.value, 'listeners')) {
    for (const tag of listener?.tags || []) collected.add(String(tag))
  }
  return [...collected].sort().map((tag) => ({ value: tag, label: tag }))
})

const { data: certsForOptions } = useQuery({
  queryKey: computed(() => ['cert-options', agentFilter.value || 'all']),
  enabled: hasAgentFilter,
  queryFn: () => (agentId.value
    ? api.fetchCertificates(agentId.value)
    : api.fetchAllAgentsCertificates(optionAgentIds.value))
})
const certificateOptions = computed(() => {
  const seen = new Set()
  const options = [{ value: '', label: t('infra.common.all') }]
  for (const cert of flattenAgentGroupedItems(certsForOptions.value, 'certificates')) {
    const id = String(cert?.id ?? '')
    if (!id || seen.has(id)) continue
    seen.add(id)
    options.push({ value: id, label: cert.domain || `#${id}` })
  }
  return options
})

const { data: servicesData } = useQuery({
  queryKey: ['services', 'all', 'relay-listener-refs'],
  enabled: hasAgentFilter,
  queryFn: async () => {
    if (typeof api.fetchAllServices !== 'function') return []
    try {
      const items = await api.fetchAllServices()
      return Array.isArray(items) ? items : []
    } catch {
      return []
    }
  }
})
const allServices = computed(() => (Array.isArray(servicesData.value) ? servicesData.value : []))

const filterFields = computed(() => [
  {
    key: 'enabled',
    label: t('infra.relay.filterEnabled'),
    type: 'chip',
    options: [
      { value: '', label: t('infra.common.all') },
      { value: 'true', label: t('infra.common.enabled') },
      { value: 'false', label: t('infra.common.disabled') }
    ]
  },
  {
    key: 'ownership',
    label: t('infra.relay.filterOwnership'),
    type: 'chip',
    options: [
      { value: '', label: t('infra.common.all') },
      { value: 'managed', label: t('infra.relay.filterOwnershipManaged') },
      { value: 'manual', label: t('infra.relay.filterOwnershipManual') }
    ]
  },
  { key: 'tags', label: t('infra.relay.filterTags'), type: 'multi', options: tagOptions.value },
  { key: 'certificate_id', label: t('infra.relay.filterCert'), type: 'select', options: certificateOptions.value },
  {
    key: 'sync',
    label: t('infra.relay.filterSync'),
    type: 'chip',
    options: [
      { value: '', label: t('infra.common.all') },
      { value: 'applied', label: t('infra.relay.filterSyncApplied') },
      { value: 'pending', label: t('infra.relay.filterSyncPending') }
    ]
  }
])

const hasActiveFilters = computed(() => (
  Boolean(listQ.value)
  || Boolean(String(searchQuery.value || '').trim())
  || enabledStatusValue.value !== ''
  || ownershipValue.value !== ''
  || syncValue.value !== ''
  || tagsValue.value.length > 0
  || certificateIdValue.value !== ''
))

watch(
  [agentFilter, listQ, enabledStatusValue, ownershipValue, syncValue, tagsValue, certificateIdValue],
  () => { page.value = 1 }
)

const listFilters = computed(() => ({
  tags: tagsValue.value,
  sync: syncValue.value || undefined,
  certificateId: certificateIdValue.value || undefined
}))

const {
  data: listenersPage,
  isLoading,
  isError: isListErrorRef,
  error: listErrorRef,
  isFetching: isListFetchingRef,
  refetch: refetchList
} = useRelayListenersList({
  agentFilter,
  page,
  pageSize,
  q: listQ,
  enabledFilter,
  filters: listFilters,
  enabled: hasAgentFilter
})
const deleteRelayListener = useDeleteRelayListener(agentId)
const updateRelayListener = useUpdateRelayListener(agentId)
const listeners = computed(() => listenersPage.value?.items ?? [])
const listTotal = computed(() => listenersPage.value?.total ?? 0)

const subtitleText = computed(() => {
  if (!hasAgentFilter.value) return t('infra.relay.subtitleNoAgents')
  return t('infra.relay.subtitleSummary', { total: listTotal.value, page: listeners.value.length })
})

const serviceLinksByListener = computed(() => {
  const map = {}
  const list = allServices.value
  for (const listener of listeners.value) {
    map[listener.id] = resolveListenerServiceLinks(listener, list)
  }
  if (exactRelayMatch.value?.record?.id != null && !map[exactRelayMatch.value.record.id]) {
    map[exactRelayMatch.value.record.id] = resolveListenerServiceLinks(exactRelayMatch.value.record, list)
  }
  return map
})

const _crossSearching = ref(false)
const lastCrossSearchKey = ref('')
const exactRelayMatch = ref(null)
const candidateModalVisible = ref(false)
const candidateModalCandidates = ref([])
const candidateModalId = ref('')

const displayListeners = computed(() => {
  const idQuery = parseIdQuery(searchQuery.value)
  let items = idQuery
    ? exactIdItems({
        search: searchQuery.value,
        pageItems: listeners.value,
        resolvedMatch: exactRelayMatch.value,
        agentFilter: agentFilter.value,
        enabled: enabledFilter.value
      })
    : listeners.value

  if (ownershipValue.value === 'managed') {
    items = items.filter((item) => Boolean(serviceLinksByListener.value[item.id]?.managedBy))
  } else if (ownershipValue.value === 'manual') {
    items = items.filter((item) => !serviceLinksByListener.value[item.id]?.managedBy)
  }
  return items
})

watch([searchQuery, agentFilter], ([search, filter]) => {
  const idQuery = parseIdQuery(search)
  const match = exactRelayMatch.value
  if (!idQuery) lastCrossSearchKey.value = ''
  if (idQuery && isAllAgentsFilter(filter)) {
    exactRelayMatch.value = null
    lastCrossSearchKey.value = ''
    return
  }
  if (!idQuery || !match || String(match.record?.id) !== idQuery.id ||
    (filter && !isAllAgentsFilter(filter) && String(filter) !== String(match.agentId))) {
    exactRelayMatch.value = null
  }
})

watch([displayListeners, isLoading, _crossSearching, allAgents, enabledFilter], ([result]) => {
  const idQuery = shouldStartCrossAgentIdSearch({
    search: searchQuery.value,
    currentMatches: result,
    isLoading: isLoading.value,
    isSearching: _crossSearching.value
  })
  if (!idQuery) return
  const agentIds = allAgents.value.map((agent) => agent.id)
  if (!agentIds.length) return
  const searchKey = `${idQuery.id}\u0000${agentIds.map(String).sort().join('\u0000')}\u0000enabled=${String(enabledFilter.value ?? '')}`
  if (lastCrossSearchKey.value === searchKey) return
  lastCrossSearchKey.value = searchKey
  _crossSearching.value = true
  candidateModalId.value = idQuery.id
  api.fetchAllAgentsRelayListeners(agentIds).then((allData) => {
    if (parseIdQuery(searchQuery.value)?.id !== idQuery.id) return
    const allMatches = findAllMatchesInAgents(
      { relayListeners: allData },
      idQuery.id,
      { enabled: enabledFilter.value }
    )
    if (allMatches.length === 1) {
      exactRelayMatch.value = allMatches[0]
      router.replace({ query: { ...route.query, agentId: allMatches[0].agentId, search: searchQuery.value } })
    } else if (allMatches.length > 1) {
      candidateModalCandidates.value = allMatches
      candidateModalVisible.value = true
    }
  }).finally(() => { _crossSearching.value = false })
})

function handleCandidateSelect(candidate) {
  exactRelayMatch.value = candidate
  router.replace({ query: { ...route.query, agentId: candidate.agentId, search: searchQuery.value } })
}

const isListError = computed(() => isListErrorRef?.value === true)
const isListFetching = computed(() => isListFetchingRef?.value === true)
const listErrorMessage = computed(() => {
  const error = listErrorRef?.value
  return String(error?.response?.data?.message || error?.message || '').trim() || t('infra.common.networkRetryHint')
})
const showListError = computed(() => (
  hasAgentFilter.value
  && isListError.value
  && !listeners.value.length
  && !isLoading.value
))
const showNoMatch = computed(() => (
  hasAgentFilter.value
  && hasActiveFilters.value
  && !isLoading.value
  && !_crossSearching.value
  && (
    (!listeners.value.length && !exactRelayMatch.value)
    || (listeners.value.length > 0 && !displayListeners.value.length)
  )
))
const showViewToggle = computed(() => (
  hasAgentFilter.value && (listTotal.value > 0 || Boolean(listQ.value) || Boolean(searchQuery.value))
))

function retryList() {
  refetchList?.()
}

watch(isListError, (failed) => {
  if (failed && listeners.value.length) messageStore.error(listErrorRef?.value, t('infra.relay.refreshErrorTitle'))
})

const activeFilterDescription = computed(() => {
  const parts = []
  const search = String(searchQuery.value || '').trim()
  const sep = locale.value === 'en-US' ? ', ' : '、'
  const colon = locale.value === 'en-US' ? ': ' : '：'
  const joiner = locale.value === 'en-US' ? '; ' : '；'
  if (search) parts.push(t('infra.common.searchCondition', { q: search }))
  for (const field of filterFields.value) {
    const value = filterValues.value[field.key]
    if (Array.isArray(value) ? !value.length : value === '' || value == null) continue
    const values = Array.isArray(value) ? value : [value]
    const labels = values.map((item) => field.options?.find((option) => String(option.value) === String(item))?.label || item)
    parts.push(`${field.label}${colon}${labels.join(sep)}`)
  }
  return parts.length ? t('infra.common.activeFiltersPrefix', { parts: parts.join(joiner) }) : ''
})

function clearAllFilters() {
  const keys = ['search', 'enabled', 'ownership', 'sync', 'tags', 'certificate_id']
  keys.forEach((key, index) => {
    setUrlFilter(key, key === 'tags' ? [] : '', { immediate: index === keys.length - 1 })
  })
}

const trafficStatsEnabled = computed(() => !!systemInfo.value && systemInfo.value.traffic_stats_enabled !== false)
const { nodeTotalFor, trafficFor: trafficForListener } = useTrafficSummaryForResources({
  agentId,
  items: displayListeners,
  trafficStatsEnabled,
  mapName: 'relay_listeners'
})

const showAddForm = ref(false)
const editingListener = ref(null)
const formDirty = ref(false)
const formGuard = useUnsavedGuard({ isDirty: formDirty })
const deletingListener = ref(null)
const deleteError = ref('')

const trendModal = ref({ visible: false, agentId: '', scopeType: '', scopeId: '', scopeLabel: '' })
const trafficDirection = ref('both')

function openTrendModal(listener) {
  const id = requireMutationAgent(listener, t('infra.relay.actionTraffic'))
  if (!id) return
  trendModal.value = {
    visible: true,
    agentId: id,
    scopeType: 'relay_listener',
    scopeId: String(listener.id),
    scopeLabel: t('infra.relay.trafficScopeLabel', { id: listener.id })
  }
}

function requireMutationAgent(resource, actionLabel) {
  const resolved = resolveMutationAgentId(resource, agentFilter.value, {
    fallbackAgentId: agentId.value,
  })
  if (!resolved.agentId) {
    messageStore.error(resolved.error || t('infra.common.missingNodeOwner', { action: actionLabel }))
    return null
  }
  return resolved.agentId
}

function startCreate() {
  const resolved = resolveCreateAgentId(agentFilter.value, allAgents.value, {
    systemInfo: systemInfo?.value,
  })
  if (resolved.agentId) {
    formAgentId.value = resolved.agentId
    formDirty.value = false
    showAddForm.value = true
    return
  }
  if (resolved.needsSelection) {
    showCreateAgentPicker.value = true
    return
  }
  messageStore.error(t('infra.common.selectNodeFirst'))
}

function confirmCreateAgent(agent) {
  const id = String(agent?.id || agent?.agent_id || '').trim()
  if (!id) {
    messageStore.error(t('infra.common.selectValidNode'))
    return
  }
  formAgentId.value = id
  formDirty.value = false
  showCreateAgentPicker.value = false
  showAddForm.value = true
}

function handleAgentSelect(id) {
  router.replace({ query: { ...route.query, agentId: id } })
}

function startEdit(listener) {
  const target = requireMutationAgent(listener, t('infra.relay.actionEdit'))
  if (!target) return
  formAgentId.value = target
  formDirty.value = false
  editingListener.value = listener
}

function startDelete(listener) {
  deletingListener.value = listener
  deleteError.value = ''
}

function closeForm() {
  showAddForm.value = false
  editingListener.value = null
  formDirty.value = false
  formGuard.reset()
}

function handleFormModalUpdate(nextOpen) {
  if (!nextOpen) closeForm()
}

function requestCloseForm() {
  formGuard.requestLeave(() => closeForm())
}

function toggleListener(listener) {
  const target = requireMutationAgent(listener, t('infra.relay.actionToggle'))
  if (!target) return
  updateRelayListener.mutate({ id: listener.id, enabled: !listener.enabled, agentId: target })
}

async function confirmDelete() {
  if (!deletingListener.value) return
  const target = requireMutationAgent(deletingListener.value, t('infra.relay.actionDelete'))
  if (!target) return
  try {
    await deleteRelayListener.mutateAsync({ id: deletingListener.value.id, agentId: target })
    deleteError.value = ''
    deletingListener.value = null
  } catch (err) {
    deleteError.value = formatResourceInUseError(err, t('infra.common.deleteFailed'), t)
  }
}

const queryClient = useQueryClient()
const bulkMode = ref(false)
const bulkBusy = ref(false)
const bulkProgress = ref(null)
const bulkDeleteOpen = ref(false)
const bulkDeleteError = ref('')
const bulkActions = computed(() => [
  { id: 'enable', label: t('infra.relay.bulkEnable'), variant: 'secondary' },
  { id: 'disable', label: t('infra.relay.bulkDisable'), variant: 'secondary' },
  { id: 'delete', label: t('infra.relay.bulkDelete'), variant: 'danger-soft' }
])

function listenerKey(listener) {
  return `${listener?.agent_id ?? ''}:${listener?.id ?? ''}`
}

const pageListenerKeys = computed(() => displayListeners.value.map(listenerKey))
const bulk = useBulkSelection(pageListenerKeys)
const canBulk = computed(() => hasAgentFilter.value && displayListeners.value.length > 0)
const bulkBarVisible = computed(() => bulkMode.value && canBulk.value)

function toggleBulkMode() {
  if (bulkMode.value) exitBulkMode()
  else bulkMode.value = true
}

function exitBulkMode() {
  if (bulkBusy.value) return
  bulkMode.value = false
  bulkDeleteOpen.value = false
  bulkDeleteError.value = ''
  bulk.clear()
}

function onSelectListener(listener) {
  if (!bulkMode.value) return
  bulk.toggle(listenerKey(listener))
}

watch([agentFilter, searchQuery, enabledStatusValue, ownershipValue, syncValue, tagsValue, certificateIdValue, page], () => {
  bulk.clear()
  bulkDeleteError.value = ''
})

watch(pageListenerKeys, (keys) => {
  if (bulkBusy.value || !bulk.hasSelection.value) return
  const visible = new Set(keys)
  const kept = bulk.selectedList.value.filter((key) => visible.has(key))
  if (kept.length !== bulk.selectedCount.value) bulk.setSelection(kept)
})

watch(canBulk, (available) => {
  if (!available && bulkMode.value && !bulkBusy.value) exitBulkMode()
})

function selectedListeners() {
  const byKey = new Map(displayListeners.value.map((listener) => [listenerKey(listener), listener]))
  return bulk.selectedList.value.map((key) => byKey.get(key)).filter(Boolean)
}

function bulkTarget(listener) {
  const resolved = resolveMutationAgentId(listener, agentFilter.value, { fallbackAgentId: agentId.value })
  if (!resolved.agentId) throw new Error(resolved.error || t('infra.common.missingNodeOwnerShort'))
  return resolved.agentId
}

async function executeBulk(items, task) {
  const byKey = new Map(items.map((listener) => [listenerKey(listener), listener]))
  bulkBusy.value = true
  bulkProgress.value = { done: 0, total: byKey.size }
  try {
    return await runBulk([...byKey.keys()], (key) => task(byKey.get(key)), {
      onProgress: (progress) => { bulkProgress.value = progress },
      onSettled: () => {
        invalidateResourceList(queryClient, 'relayListeners')
        queryClient.invalidateQueries({ queryKey: ['agents'] })
      }
    })
  } finally {
    bulkBusy.value = false
    bulkProgress.value = null
  }
}

function onBulkAction(actionId) {
  if (actionId === 'enable') runBulkToggle(true)
  else if (actionId === 'disable') runBulkToggle(false)
  else if (actionId === 'delete') openBulkDelete()
}

async function runBulkToggle(enabled) {
  const targets = selectedListeners()
  if (!targets.length || bulkBusy.value) return
  const result = await executeBulk(targets, (listener) => api.updateRelayListener(bulkTarget(listener), listener.id, { enabled }))
  bulk.setSelection(result.failed)
  const summary = summarizeBulk(result, enabled ? t('infra.relay.bulkEnable') : t('infra.relay.bulkDisable'))
  if (result.failed.length) {
    messageStore.error(summary, enabled ? t('infra.relay.bulkEnablePartialTitle') : t('infra.relay.bulkDisablePartialTitle'))
  } else {
    messageStore.success(summary)
  }
}

function openBulkDelete() {
  if (!bulk.selectedCount.value) return
  bulkDeleteError.value = ''
  bulkDeleteOpen.value = true
}

function closeBulkDelete() {
  if (bulkBusy.value) return
  bulkDeleteOpen.value = false
  bulkDeleteError.value = ''
}

async function confirmBulkDelete() {
  const targets = selectedListeners()
  if (!targets.length || bulkBusy.value) return
  bulkDeleteError.value = ''
  const result = await executeBulk(targets, (listener) => api.deleteRelayListener(bulkTarget(listener), listener.id))
  bulk.setSelection(result.failed)
  const summary = summarizeBulk(result, t('infra.relay.bulkDelete'))
  if (result.failed.length) {
    bulkDeleteError.value = summary
    return
  }
  bulkDeleteOpen.value = false
  messageStore.success(summary)
}
</script>

<style scoped>
.relay-page {
  max-width: none;
  margin: 0 auto;
  animation: fadeIn var(--duration-normal) var(--ease-default) both;
}

.relay-page--bulk-active {
  padding-bottom: 4.5rem;
}

.relay-page__header-v2 {
  margin-bottom: var(--space-3);
}

.relay-page__header-right {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  flex-wrap: wrap;
}

.relay-page__callout {
  margin-bottom: var(--space-4);
}

.relay-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(300px, 1fr));
  gap: 0.75rem;
}

@media (min-width: 1280px) {
  .relay-grid { grid-template-columns: repeat(auto-fill, minmax(340px, 1fr)); }
}

@media (max-width: 640px) {
  .relay-grid {
    grid-template-columns: 1fr;
  }
  .relay-page__header-right {
    width: 100%;
    justify-content: stretch;
  }
  .relay-page__header-right :deep(.btn),
  .relay-page__header-right .btn {
    flex: 1 1 auto;
    min-width: 0;
    justify-content: center;
  }
}

.relay-grid,
.relay-page :deep(.rule-table) {
  animation: viewToggleIn 200ms var(--ease-default) both;
}
@keyframes viewToggleIn {
  from { opacity: 0; transform: translateY(4px); }
  to { opacity: 1; transform: translateY(0); }
}
@media (prefers-reduced-motion: reduce) {
  .relay-grid,
  .relay-page :deep(.rule-table) {
    animation: none;
  }
}
@media (min-width: 1920px) {
  .relay-page { max-width: 1600px; }
}
@media (min-width: 2560px) {
  .relay-page { max-width: 2000px; }
}
</style>
